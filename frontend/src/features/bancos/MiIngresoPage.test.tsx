import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * «Mi ingreso» (mig 0125, rehecha el 17-nov-2026 con el mes a mes como pantalla).
 *
 * LO QUE ESTA PANTALLA SE COPIÓ DE «MI PRESUPUESTO» Y NO PUEDE HEREDAR: el signo. En el gasto,
 * pasarse es malo; acá superar la meta es el objetivo. Un copiar/pegar que arrastre la clase roja
 * pinta un logro como un problema y nadie lo nota, porque la cifra está bien.
 *
 * Y LO QUE NO PUEDE VOLVER: un total que divide lo de todos los meses entre la meta de unos
 * pocos. Eso fue lo que produjo el «658 %» en la mitad de gasto.
 */

vi.mock("@/api/bancos", () => ({
  bancosApi: { miIngreso: vi.fn(), miIngresoMeses: vi.fn(), miSerieDeIngreso: vi.fn() },
}));
vi.mock("@/features/bancos/useEmpresaId", () => ({ useEmpresaId: () => "e1" }));

import { bancosApi, type MiIngreso, type MiIngresoMensual } from "@/api/bancos";
import { MiIngresoPage } from "@/features/bancos/pages/MiIngresoPage";

function envoltorio({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  // El router hace falta por el botón «?» del encabezado.
  return (
    <MemoryRouter initialEntries={["/mi-ingreso"]}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </MemoryRouter>
  );
}

function resumen(p: Partial<MiIngreso> = {}): MiIngreso {
  return {
    desde: "2026-01",
    hasta: "2026-11",
    partidas: [
      { clasificacion_id: "c-dat", clasificacion: "Datafonos", concepto: "Ingresos" },
      { clasificacion_id: "c-cja", clasificacion: "Caja de Ingresos", concepto: "Ingresos" },
    ],
    lineas: [
      {
        clasificacion_id: "c-dat",
        clasificacion: "Datafonos",
        concepto: "Ingresos",
        meta: "",
        real: "95855286.35",
        movs: 1397,
        diferencia: "",
        cumplido_pct: "",
        estado: "SIN_META",
      },
    ],
    meta_total: "0.00",
    real_total: "95855286.35",
    diferencia: "95855286.35",
    sin_meta: 1,
    ...p,
  };
}

function mensual(p: Partial<MiIngresoMensual> = {}): MiIngresoMensual {
  return {
    desde: "2026-01",
    hasta: "2026-11",
    meses: [
      {
        periodo: "2026-08",
        meta: "30000000.00",
        real: "34219014.99",
        movs: 500,
        diferencia: "4219014.99",
        cumplido_pct: "114.1",
        estado: "CUMPLIDO",
        en_curso: false,
      },
    ],
    meses_comparables: 1,
    meta_comparable: "30000000.00",
    real_comparable: "34219014.99",
    cumplido_pct: "114.1",
    estado: "CUMPLIDO",
    meses_sin_meta: 0,
    real_sin_meta: "0.00",
    total: "34219014.99",
    ...p,
  };
}

describe("MiIngresoPage", () => {
  // SUPERAR LA META VA EN VERDE. Al revés del gasto, de donde salió esta pantalla.
  it("pinta a favor la diferencia positiva", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensual());
    render(<MiIngresoPage />, { wrapper: envoltorio });

    const celda = await screen.findByText(/^\+/);
    expect(celda.className).toContain("text-positivo");
    expect(celda.className).not.toContain("text-negativo");
  });

  // Y QUEDARSE CORTO VA EN ROJO.
  it("pinta en contra la diferencia negativa", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(
      mensual({
        meses: [
          {
            periodo: "2026-09",
            meta: "40000000.00",
            real: "27782148.61",
            movs: 497,
            diferencia: "-12217851.39",
            cumplido_pct: "69.5",
            estado: "CORTO",
            en_curso: false,
          },
        ],
        estado: "CORTO",
        cumplido_pct: "69.5",
      }),
    );
    render(<MiIngresoPage />, { wrapper: envoltorio });

    // El separador de miles de es-CR es un espacio duro, no un punto.
    const celda = await screen.findByText(/^-\D*12\D217\D851/);
    expect(celda.className).toContain("text-negativo");
  });

  // EL TOTAL DICE SOBRE CUÁNTOS MESES SE CALCULA.
  //
  // Es la corrección de fondo: sin esta frase, un porcentaje de 3 meses se lee como si fuera de
  // los 11 que la persona eligió, y ese malentendido fue el que produjo el «658 %».
  it("dice cuántos meses cubre el total", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(
      mensual({
        meses_comparables: 3,
        meses_sin_meta: 8,
        real_sin_meta: "61636271.36",
        aviso: "El porcentaje compara solo los meses CON meta declarada.",
      }),
    );
    render(<MiIngresoPage />, { wrapper: envoltorio });

    await screen.findByText(/En los 3 mes\(es\) con meta/);
    // Y el ingreso que queda afuera NO desaparece.
    await screen.findByText(/Otros 8 mes\(es\) sin meta/);
  });

  // SIN NINGUNA META no se juzga y se dice por qué: es el estado de todo el sistema hoy.
  it("no inventa porcentaje cuando ningún mes tiene meta", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(
      mensual({
        meses: [
          {
            periodo: "2026-08",
            meta: "",
            real: "34219014.99",
            movs: 500,
            diferencia: "",
            cumplido_pct: "",
            estado: "SIN_META",
            en_curso: false,
          },
        ],
        meses_comparables: 0,
        meta_comparable: "0.00",
        real_comparable: "0.00",
        cumplido_pct: "",
        estado: "SIN_META",
        meses_sin_meta: 1,
        real_sin_meta: "34219014.99",
        aviso: "Ninguno de los meses de este rango tiene meta declarada.",
      }),
    );
    render(<MiIngresoPage />, { wrapper: envoltorio });

    await screen.findByText(/sin meta declarada/);
    // Ni un porcentaje ni un «+0,00» inventados.
    expect(screen.queryByText(/%/)).toBeNull();
    expect(screen.queryByText(/^\+/)).toBeNull();
  });

  // LAS PARTIDAS A CARGO SE NOMBRAN AUNQUE NO HAYAN COBRADO.
  // «Caja de Ingresos» no tiene línea y aun así tiene que aparecer: si no, su jefe no puede
  // distinguir «no me la asignaron» de «no entró nada».
  it("nombra las partidas que no registraron ingreso", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensual());
    render(<MiIngresoPage />, { wrapper: envoltorio });

    await screen.findByText("Caja de Ingresos");
  });

  // LA PROYECCIÓN SOLO EXISTE EN EL MES EN CURSO.
  it("muestra el cierre proyectado del mes en curso", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(
      mensual({
        meses: [
          {
            periodo: "2026-11",
            meta: "30000000.00",
            real: "10000000.00",
            movs: 120,
            diferencia: "-20000000.00",
            cumplido_pct: "33.3",
            estado: "CORTO",
            en_curso: true,
            // Un monto que no se parece a ninguna otra celda de la fila, para que el test no
            // pueda pasar por casualidad matcheando la diferencia o el real.
            proyectado: "22500000.00",
            estado_proyectado: "CORTO",
          },
        ],
      }),
    );
    render(<MiIngresoPage />, { wrapper: envoltorio });

    await screen.findByText("en curso");
    // El proyectado viaja aparte del real: 22,5 M proyectados contra 10 M a la fecha.
    await screen.findByText(/22\D500\D000/);
  });

  // NO MUESTRA MOVIMIENTOS BANCARIOS: la persona está justamente afuera de ese módulo.
  it("pide solo agregados, no la lista de movimientos", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensual());
    render(<MiIngresoPage />, { wrapper: envoltorio });

    await waitFor(() => expect(bancosApi.miIngreso).toHaveBeenCalled());
    expect(Object.keys(bancosApi).sort()).toEqual([
      "miIngreso",
      "miIngresoMeses",
      "miSerieDeIngreso",
    ]);
  });

  // ── El mes a mes de UNA partida (18-nov-2026) ──────────────────────────────────────────────
  //
  // «Por si quiero ver cuánto entró… por ejemplo del Fondo, cuánto entró SOLO del Fondo por mes
  // sobre el rango seleccionado.»

  // LA SERIE NO SE PIDE HASTA QUE SE ABRE UNA PARTIDA.
  //
  // Reusa el cálculo de Análisis, que trae las 131 partidas de la empresa para recortar a las
  // propias. Pedirla al entrar sería un viaje que la mayoría no usa.
  it("no pide la serie por partida al entrar", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensual());
    render(<MiIngresoPage />, { wrapper: envoltorio });

    await screen.findByRole("button", { name: /Datafonos/ });
    expect(bancosApi.miSerieDeIngreso).not.toHaveBeenCalled();
  });

  // Y AL ABRIR MUESTRA LOS MESES DE *ESA* PARTIDA, no los de otra.
  //
  // CON DOS PARTIDAS A PROPÓSITO: con una sola, «la primera de la lista» y «la que se abrió» son
  // la misma, y la prueba pasa aunque la búsqueda por id no exista. Se descubrió justamente así
  // —la primera versión de este test no detectó esa mutación—, que es el defecto que advierte
  // [[gpvdp-revision-adversarial]].
  it("abre el mes a mes de LA partida abierta, no el de otra", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(
      resumen({
        lineas: [
          {
            clasificacion_id: "c-fondo",
            clasificacion: "Fondo Mutual",
            concepto: "Ingresos",
            meta: "",
            real: "9770000.00",
            movs: 16,
            diferencia: "",
            cumplido_pct: "",
            estado: "SIN_META",
          },
          {
            clasificacion_id: "c-dat",
            clasificacion: "Datafonos",
            concepto: "Ingresos",
            meta: "",
            real: "51335936.69",
            movs: 227,
            diferencia: "",
            cumplido_pct: "",
            estado: "SIN_META",
          },
        ],
      }),
    );
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensual());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue({
      desde: "2026-01",
      hasta: "2026-11",
      partidas: [
        // El Fondo va PRIMERO: si la pantalla tomara «la primera», saldrían estos meses.
        {
          concepto_id: "co-1",
          concepto: "Ingresos",
          clasificacion_id: "c-fondo",
          clasificacion: "Fondo Mutual",
          naturaleza: "INGRESO",
          naturaleza_declarada: true,
          serie: [{ periodo: "2026-03", monto: "1111111.11", movs: 8 }],
          total: "1111111.11",
          promedio: "1111111.11",
          ultimo: "1111111.11",
          desvio_pct: "0.0",
          meses_con_dato: 1,
          confiable: false,
        },
        {
          concepto_id: "co-1",
          concepto: "Ingresos",
          clasificacion_id: "c-dat",
          clasificacion: "Datafonos",
          naturaleza: "INGRESO",
          naturaleza_declarada: true,
          serie: [{ periodo: "2026-07", monto: "33854122.75", movs: 400 }],
          total: "33854122.75",
          promedio: "33854122.75",
          ultimo: "33854122.75",
          desvio_pct: "0.0",
          meses_con_dato: 1,
          confiable: false,
        },
      ],
    } as never);
    render(<MiIngresoPage />, { wrapper: envoltorio });

    // Se abre DATÁFONOS, que es la segunda de la serie.
    await userEvent.click(await screen.findByRole("button", { name: /Datafonos/ }));
    await waitFor(() => expect(bancosApi.miSerieDeIngreso).toHaveBeenCalled());

    // El monto va ESCRITO, no solo como barra: una barra sola obliga a pasar el mouse por cada
    // mes, que es lo que hacía inservible la versión anterior.
    await screen.findByText(/33\D854\D122/);
    // Y NO se ve el del Fondo.
    expect(screen.queryByText(/1\D111\D111/)).toBeNull();
  });

  // Y ABRIR EL FONDO muestra el del Fondo: el caso que el usuario nombró.
  it("abre el mes a mes del Fondo Mutual", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(
      resumen({
        lineas: [
          {
            clasificacion_id: "c-fondo",
            clasificacion: "Fondo Mutual",
            concepto: "Ingresos",
            meta: "",
            real: "9770000.00",
            movs: 16,
            diferencia: "",
            cumplido_pct: "",
            estado: "SIN_META",
          },
        ],
      }),
    );
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensual());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue({
      desde: "2026-01",
      hasta: "2026-11",
      partidas: [
        {
          concepto_id: "co-1",
          concepto: "Ingresos",
          clasificacion_id: "c-fondo",
          clasificacion: "Fondo Mutual",
          naturaleza: "INGRESO",
          naturaleza_declarada: true,
          serie: [
            { periodo: "2026-03", monto: "4885000.00", movs: 8 },
            { periodo: "2026-06", monto: "4885000.00", movs: 8 },
          ],
          total: "9770000.00",
          promedio: "4885000.00",
          ultimo: "4885000.00",
          desvio_pct: "0.0",
          meses_con_dato: 2,
          confiable: false,
        },
      ],
    } as never);
    render(<MiIngresoPage />, { wrapper: envoltorio });

    await userEvent.click(await screen.findByRole("button", { name: /Fondo Mutual/ }));
    await waitFor(() => expect(bancosApi.miSerieDeIngreso).toHaveBeenCalled());

    // Los dos meses en que de verdad entró, cada uno con su monto y su nombre de mes.
    expect((await screen.findAllByText(/4\D885\D000/)).length).toBe(2);
    await screen.findByText("Marzo 2026");
    await screen.findByText("Junio 2026");
  });
});
