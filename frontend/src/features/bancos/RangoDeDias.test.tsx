import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * EL RANGO DE DÍAS DEL MES en «Mi ingreso» (8-dic-2026).
 *
 * Lo que se prueba acá es lo que NO SE VE, que es donde está la decisión:
 *
 *  1. QUE MEDIA VENTANA NO VIAJE. El servidor la rechaza con un 400, y hacerlo viajar le rompería
 *     la pantalla a quien apenas escribió el primer número.
 *  2. QUE CON LA VENTANA PUESTA DESAPAREZCAN META, DIFERENCIA, ESTADO Y «AL CIERRE DEL MES». La
 *     meta se declara por MES COMPLETO; contra seis días diría «no llegó» todos los meses. Es el
 *     mismo error del «658 %» que ya se corrigió en la mitad de gasto: un numerador que cubre otra
 *     cosa que el denominador.
 *  3. QUE «POR DÓNDE ENTRÓ» SE RECORTE TAMBIÉN. Sale de OTRO endpoint, que no sabe de ventanas: si
 *     se dejaba como estaba, el total del rango entero quedaba debajo de la tabla recortada, dos
 *     números del mismo dinero sin nada que dijera cuál es cuál.
 */

vi.mock("@/api/bancos", () => ({
  bancosApi: { miIngreso: vi.fn(), miIngresoMeses: vi.fn(), miSerieDeIngreso: vi.fn() },
}));
vi.mock("@/features/bancos/useEmpresaId", () => ({ useEmpresaId: () => "e1" }));

import { bancosApi, type MiIngreso, type MiIngresoMensual } from "@/api/bancos";
import { MiIngresoPage } from "@/features/bancos/pages/MiIngresoPage";

function envoltorio({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return (
    <MemoryRouter initialEntries={["/mi-ingreso"]}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </MemoryRouter>
  );
}

function resumen(): MiIngreso {
  return {
    desde: "2026-01",
    hasta: "2026-11",
    partidas: [{ clasificacion_id: "c-dat", clasificacion: "Datafonos", concepto: "Ingresos" }],
    lineas: [
      {
        clasificacion_id: "c-dat",
        clasificacion: "Datafonos",
        concepto: "Ingresos",
        meta: "",
        // EL TOTAL DEL RANGO ENTERO. Si la pantalla lo deja puesto con la ventana activa, esta
        // cifra aparece debajo de la tabla recortada: por eso vale casi cien millones y la de la
        // ventana vale cinco, para que la confusión sea visible en la prueba.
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
  };
}

/** La respuesta SIN ventana: trae meta y cumplimiento. */
function mensualNormal(): MiIngresoMensual {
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
  };
}

/** La respuesta CON ventana: el servidor no consultó meta, así que no manda ninguna. */
function mensualConVentana(): MiIngresoMensual {
  return {
    desde: "2026-01",
    hasta: "2026-11",
    meses: [
      {
        periodo: "2026-08",
        meta: "",
        real: "5120000.00",
        movs: 73,
        diferencia: "",
        cumplido_pct: "",
        estado: "SIN_META",
        en_curso: true,
        // Viene proyección en la respuesta A PROPÓSITO: con la ventana puesta la pantalla la
        // tiene que callar igual. Proyectar a fin de mes una ventana que ya puede estar cerrada
        // no significa nada, y si el servidor la manda igual, el que decide es la pantalla.
        proyectado: "9000000.00",
        estado_proyectado: "SIN_META",
      },
    ],
    meses_comparables: 0,
    meta_comparable: "0.00",
    real_comparable: "0.00",
    cumplido_pct: "",
    estado: "SIN_META",
    meses_sin_meta: 1,
    real_sin_meta: "5120000.00",
    total: "5120000.00",
    ventana: { desde: 15, hasta: 20 },
    aviso:
      "Estás viendo solo del 15 al 20 de cada mes. La meta se declara por mes completo, así que " +
      "no hay contra qué comparar esos días: se muestra lo que entró, sin cumplimiento. Quite el " +
      "rango de días para volver a verlo.",
  };
}

/** La serie SIN recortar: el mismo canal de cobro con el total del rango entero. */
function serieDelRangoEntero() {
  return {
    desde: "2026-01",
    hasta: "2026-11",
    partidas: [
      {
        clasificacion_id: "c-dat",
        clasificacion: "Datafonos",
        total: "95855286.35",
        serie: [{ periodo: "2026-08", monto: "95855286.35", movs: 1397 }],
      },
    ],
  } as never;
}

function serieConVentana() {
  return {
    desde: "2026-01",
    hasta: "2026-11",
    partidas: [
      {
        clasificacion_id: "c-dat",
        clasificacion: "Datafonos",
        total: "5120000.00",
        serie: [{ periodo: "2026-08", monto: "5120000.00", movs: 73 }],
      },
    ],
  } as never;
}

/**
 * Si la pantalla está RECORTADA, mirando el dibujo y no el argumento.
 *
 * La guarda de «esto no viaja» vive en la capa de API, que acá está mockeada: se prueba aparte, en
 * `src/api/rangoDias.test.ts`. Lo que le toca a la pantalla es no dibujarse como recortada cuando
 * el rango está a medias o mal escrito, que es lo que se mide con esto.
 */
function estaRecortada() {
  return screen.queryAllByText("Meta").length === 0;
}

/**
 * Deja la pantalla con la ventana del 15 al 20 PUESTA DESDE EL CONTROL.
 *
 * Se escribe en los campos en vez de montar con la respuesta ya recortada a propósito: la pantalla
 * decide qué columnas dibuja por lo que tiene puesto el control, y montarla con un estado que
 * nadie puede alcanzar escribiendo probaría un camino que no existe.
 */
async function conLaVentanaPuesta() {
  render(<MiIngresoPage />, { wrapper: envoltorio });
  await screen.findAllByText("Meta");
  vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualConVentana());
  await userEvent.type(screen.getByLabelText("Día desde"), "15");
  await userEvent.type(screen.getByLabelText("Día hasta"), "20");
  // Las DOS tablas pierden la meta: la mensual y la de «Por dónde entró».
  await waitFor(() => expect(screen.queryAllByText("Meta")).toHaveLength(0));
}

describe("El rango de días en «Mi ingreso»", () => {
  // MEDIA VENTANA NO VIAJA: el servidor la rechazaría, y además no es lo que nadie quiso decir.
  it("con un solo día puesto sigue pidiendo el mes entero y lo avisa", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    render(<MiIngresoPage />, { wrapper: envoltorio });
    await screen.findAllByText(/114,1 %|114.1 %/);

    await userEvent.type(screen.getByLabelText("Día desde"), "15");

    await screen.findByText(/Ponga los dos días para filtrar/);
    // Y la meta sigue ahí: la tabla NO se recortó.
    expect(screen.getAllByText("Meta").length).toBeGreaterThan(0);
    expect(estaRecortada()).toBe(false);
  });

  // EL RANGO AL REVÉS TAMPOCO VIAJA. «Del 28 al 3» sería un tramo que cruza de un mes al otro:
  // otra cosa, y nadie la pidió.
  it("con el rango al revés avisa y no filtra", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    render(<MiIngresoPage />, { wrapper: envoltorio });
    await screen.findAllByText(/114,1 %|114.1 %/);

    await userEvent.type(screen.getByLabelText("Día desde"), "28");
    await userEvent.type(screen.getByLabelText("Día hasta"), "3");

    await screen.findByText(/El primer día no puede ser mayor que el segundo/);
    expect(estaRecortada()).toBe(false);
  });

  // CON LA VENTANA COMPLETA: viaja, y las columnas de meta se van.
  it("con las dos puntas filtra y esconde meta, diferencia, estado y la proyección", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue(serieConVentana());
    await conLaVentanaPuesta();

    // Las columnas que no se pueden sostener desaparecen…
    expect(screen.queryByText("Diferencia")).toBeNull();
    expect(screen.queryByText("Estado")).toBeNull();
    // La proyección ya no es una columna sino una línea debajo de la tabla (16-dic-2026): se
    // calla por la misma razón por la que se callaba la columna.
    expect(screen.queryByText(/Al ritmo de hoy/)).toBeNull();
    // …y las que sí, se quedan: esconder la meta no es esconder el dato.
    expect(screen.getAllByText("Ingresó").length).toBeGreaterThan(0);
    expect(screen.getAllByText(/5\D120\D000/).length).toBeGreaterThan(0);

    // Y la pantalla quedó recortada.
    expect(estaRecortada()).toBe(true);
  });

  // EL AVISO EXPLICA POR QUÉ NO HAY META. Sin él, la columna ausente se lee como «nadie declaró
  // meta», que acá sería falso: meta hay, lo que no hay es contra qué comparar seis días.
  it("muestra el aviso del servidor cuando la ventana está puesta", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue(serieConVentana());
    await conLaVentanaPuesta();

    await screen.findByText(/La meta se declara por mes completo/);
    await screen.findByText(/Entró del 15 al 20 de cada mes/);
  });

  /**
   * LA MATRIZ SE RECORTA TAMBIÉN, y por eso sale de la serie y no del otro endpoint.
   *
   * Hasta el 17-dic esto se medía sobre «Por dónde entró», la tabla que estaba debajo. Se quitó
   * por repetir lo que dice la matriz, y la medición se mudó a la matriz sin cambiar de
   * pregunta: con la ventana puesta, ninguna cifra del rango entero puede quedarse en pantalla.
   * Los dos endpoints valen a propósito ₡95,8 M y ₡5,1 M, para que la confusión se vea.
   */
  it("no deja el total del rango entero debajo de la tabla recortada", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue(serieDelRangoEntero());
    // Antes de poner la ventana, el total del rango entero SÍ está: así la prueba distingue
    // «desapareció porque la ventana lo recortó» de «nunca estuvo».
    render(<MiIngresoPage />, { wrapper: envoltorio });
    // Sale DOS veces: la celda del mes y el total de la fila, que con un solo mes valen igual.
    await screen.findAllByText(/95\D855\D286/);

    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualConVentana());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue(serieConVentana());
    await userEvent.type(screen.getByLabelText("Día desde"), "15");
    await userEvent.type(screen.getByLabelText("Día hasta"), "20");

    // Lo que entró EN LA VENTANA, sacado de la serie…
    await waitFor(() => expect(screen.getAllByText(/5\D120\D000/).length).toBeGreaterThan(0));
    // …y NO los ₡95,8 M del rango entero, que es lo que sigue trayendo `miIngreso`.
    expect(screen.queryAllByText(/95\D855\D286/)).toHaveLength(0);
  });

  /**
   * LOS MOVIMIENTOS NO SE PIERDEN CON LA VENTANA PUESTA.
   *
   * Con la ventana, la meta y la diferencia no se dibujan —la meta se autoriza por MES COMPLETO
   * y medirla contra seis días diría «no llegó» siempre—, así que lo que queda es lo que entró y
   * cuántos movimientos lo trajeron. Esa cuenta es justo la que dice cuánto cabe en esos días.
   *
   * Antes era una columna que podía esconderse en pantalla angosta; desde que el mes a mes es
   * una matriz, es una fila del pie. El dato es el mismo y la prueba cuida lo mismo: que esté.
   */
  it("con la ventana puesta los movimientos se quedan", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue(serieConVentana());
    await conLaVentanaPuesta();

    const filaMovs = [...document.querySelectorAll("tbody tr")].find((tr) =>
      tr.querySelector("td")?.textContent?.startsWith("Movimientos"),
    );
    expect(filaMovs, "la fila de movimientos desapareció con la ventana puesta").toBeTruthy();
    // Y la meta SÍ se calla, que es la otra mitad de la decisión.
    const filaMeta = [...document.querySelectorAll("tbody tr")].find((tr) =>
      tr.querySelector("td")?.textContent?.startsWith("Meta"),
    );
    expect(filaMeta, "con la ventana puesta no se mide contra la meta").toBeFalsy();
  });

  // QUITARLO VUELVE TODO A SU LUGAR: un apagado que se quedara pegado rompería el uso de siempre.
  it("al quitar el rango vuelven la meta y el cumplimiento", async () => {
    vi.mocked(bancosApi.miIngreso).mockResolvedValue(resumen());
    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    vi.mocked(bancosApi.miSerieDeIngreso).mockResolvedValue(serieConVentana());
    await conLaVentanaPuesta();
    await screen.findByText(/Entró del 15 al 20 de cada mes/);

    vi.mocked(bancosApi.miIngresoMeses).mockResolvedValue(mensualNormal());
    await userEvent.click(screen.getByRole("button", { name: "Quitar" }));

    await screen.findAllByText("Meta");
    expect(screen.getByText("Diferencia")).toBeTruthy();
    expect(estaRecortada()).toBe(false);
  });
});
