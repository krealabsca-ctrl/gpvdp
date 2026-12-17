import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * QUE EL MES A MES QUEPA EN LA PANTALLA (16-dic-2026, reescrito el mismo día).
 *
 * Medido antes de tocar nada, en una ventana de 1024: «Mi presupuesto» pedía 905 px de tabla en
 * un contenedor de 590, y «Mi ingreso» 807 en los mismos 590. `TableContainer` tiene
 * `overflow-x-auto`, así que nada se rompía: un tercio de las columnas quedaba detrás de una
 * barra de arrastre horizontal, que es peor, porque nada avisa de que falta algo.
 *
 * ── EL MECANISMO CAMBIÓ ──────────────────────────────────────────────────────────────────────
 *
 * Primero se arregló cayendo columnas (`hidden xl:table-cell`) sobre la tabla vertical de doce
 * filas. Ese mismo día el usuario pidió lo que había pedido antes: los meses en COLUMNAS. Con la
 * matriz ya no hay columnas que caer —cada columna es un mes y todos valen lo mismo—, así que lo
 * que se prueba acá son las decisiones que hacen caber CATORCE columnas:
 *
 *  1. QUE LAS CELDAS DE MES VAYAN APRETADAS. `!px-2` y `text-xs`. Medido en la matriz de carga
 *     el 15-dic: con el padding normal, doce meses más el total daban 1.377 px en un contenedor
 *     de 1.217 y la columna del TOTAL —la que se busca— quedaba fuera. El `!` es obligatorio
 *     porque `cn` NO es tailwind-merge y el `px-3` de la primitiva ganaría igual.
 *  2. QUE LA MARCA DEL MES VAYA EN SU ENCABEZADO. «en curso» e «incompleto» cuelgan del nombre
 *     del mes, que ahora es una columna: puestas en la celda ensancharían las catorce.
 *  3. QUE LA PROYECCIÓN SIGA FUERA DE LA TABLA. «Al cierre del mes» traía un dato en doce filas
 *     —solo el mes en curso se proyecta— y costaba 145 px. El dato se dice en una línea debajo,
 *     que no le cobra ancho a ninguna columna.
 *  4. QUE NO SE PIERDA NADA AL PIVOTAR. El presupuesto, el disponible y los movimientos de cada
 *     mes siguen estando: pasaron de columnas a filas del pie.
 */

vi.mock("@/features/bancos/hooks", () => ({
  useMiPresupuesto: vi.fn(),
  useMiPresupuestoMeses: vi.fn(),
  usePoliticaPresupuesto: vi.fn(),
  useMisPartidasDeArea: vi.fn(),
  useMiIngreso: vi.fn(),
  useMiIngresoMeses: vi.fn(),
  useMiSerieDeIngreso: vi.fn(),
}));

import {
  useMiPresupuesto,
  useMiPresupuestoMeses,
  usePoliticaPresupuesto,
  useMisPartidasDeArea,
  useMiIngreso,
  useMiIngresoMeses,
  useMiSerieDeIngreso,
} from "@/features/bancos/hooks";
import type { MesDeMiArea, MesDeMiIngreso } from "@/api/bancos";
import { MiPresupuestoPage } from "@/features/bancos/pages/MiPresupuestoPage";
import { MiIngresoPage } from "@/features/bancos/pages/MiIngresoPage";

function envoltorio({ children }: { children: ReactNode }) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return (
    <MemoryRouter initialEntries={["/"]}>
      <QueryClientProvider client={qc}>{children}</QueryClientProvider>
    </MemoryRouter>
  );
}

/** Lo que devuelve un `useQuery` que ya trajo su dato. */
function conDato(data: unknown) {
  return { data, isPending: false, isError: false, error: null, refetch: vi.fn() } as never;
}
function vacio() {
  return { data: undefined, isPending: false, isError: false, error: null, refetch: vi.fn() } as never;
}

/** Los encabezados de la matriz, en orden. */
function encabezados(): string[] {
  return [...document.querySelectorAll("thead th")].map((th) => th.textContent?.trim() ?? "");
}

/** La fila del pie que se llama así, por su primera celda. */
function filaDelPie(etiqueta: string): Element {
  const fila = [...document.querySelectorAll("tbody tr")].find((tr) =>
    tr.querySelector("td")?.textContent?.startsWith(etiqueta),
  );
  if (!fila) throw new Error(`no hay fila «${etiqueta}»: ${[...document.querySelectorAll("tbody tr td:first-child")].map((td) => td.textContent).join(" | ")}`);
  return fila;
}

/** Las celdas de mes de una fila: todas menos la etiqueta y el total. */
function celdasDeMes(fila: Element): Element[] {
  const tds = [...fila.querySelectorAll("td")];
  return tds.slice(1, tds.length - 1);
}

function mesDelArea(over: Partial<MesDeMiArea>): MesDeMiArea {
  return {
    periodo: "2026-08",
    presupuesto: "5000000.00",
    gasto: "36871034.60",
    movs: 12,
    disponible: "-31871034.60",
    consumido_pct: "737.4",
    estado: "EXCEDIDO",
    en_curso: false,
    ...over,
  };
}

function mensualDelArea(meses: MesDeMiArea[]) {
  return {
    departamento_id: "d1",
    departamento: "Operaciones",
    desde: "2026-01",
    hasta: "2026-12",
    meses,
    meses_comparables: 1,
    presupuesto_comparable: "5000000.00",
    gasto_comparable: "36871034.60",
    consumido_pct: "737.4",
    estado: "EXCEDIDO",
    meses_sin_presupuesto: 0,
    gasto_sin_presupuesto: "0.00",
  };
}

function dibujarPresupuesto(meses: MesDeMiArea[]) {
  vi.mocked(useMiPresupuesto).mockReturnValue(
    conDato({
      desde: "2026-01",
      hasta: "2026-12",
      areas: [{ departamento_id: "d1", departamento: "Operaciones", rol: "TITULAR" }],
      // Sin filas el árbol de áreas no se dibuja: acá se mira la tabla mensual.
      filas: [],
      total_presupuesto: "5000000.00",
      total_gasto: "36871034.60",
      meses: [],
      aviso: "",
      sin_presupuesto: 0,
    }),
  );
  vi.mocked(usePoliticaPresupuesto).mockReturnValue(vacio());
  vi.mocked(useMiPresupuestoMeses).mockReturnValue(conDato(mensualDelArea(meses)));
  // «En qué se fue» vive al pie de la misma pantalla y pide sus partidas aparte.
  vi.mocked(useMisPartidasDeArea).mockReturnValue(conDato([]));
  render(<MiPresupuestoPage />, { wrapper: envoltorio });
}

function mesDelIngreso(over: Partial<MesDeMiIngreso>): MesDeMiIngreso {
  return {
    periodo: "2026-08",
    meta: "30000000.00",
    real: "34219014.99",
    movs: 500,
    diferencia: "4219014.99",
    cumplido_pct: "114.1",
    estado: "CUMPLIDO",
    en_curso: false,
    ...over,
  };
}

function dibujarIngreso(meses: MesDeMiIngreso[]) {
  vi.mocked(useMiIngreso).mockReturnValue(
    conDato({
      desde: "2026-01",
      hasta: "2026-12",
      partidas: [],
      lineas: [],
      meta_total: "30000000.00",
      real_total: "34219014.99",
      diferencia: "4219014.99",
      sin_meta: 0,
    }),
  );
  vi.mocked(useMiIngresoMeses).mockReturnValue(
    conDato({ desde: "2026-01", hasta: "2026-12", meses, meta_total: "30000000.00", real_total: "34219014.99" }),
  );
  vi.mocked(useMiSerieDeIngreso).mockReturnValue(vacio());
  render(<MiIngresoPage />, { wrapper: envoltorio });
}

beforeEach(() => vi.clearAllMocks());

describe("«Mi presupuesto»: el mes a mes cabe", () => {
  it("los meses son COLUMNAS: una por mes, más la partida y el total", () => {
    dibujarPresupuesto([mesDelArea({}), mesDelArea({ periodo: "2026-09" })]);

    expect(encabezados()).toEqual(["Partida", "ago 26", "set 26", "Total"]);
  });

  it("las celdas de mes van apretadas, que es lo que hace caber doce columnas", () => {
    dibujarPresupuesto([mesDelArea({})]);

    for (const td of celdasDeMes(filaDelPie("Presupuesto"))) {
      // El `!` es parte del dato: sin él `cn` no pisa el px-3 de la primitiva.
      expect(td.className, "una celda de mes sin el padding apretado").toContain("!px-2");
      expect(td.className).toContain("text-xs");
    }
  });

  it("no se pierde nada al pivotar: presupuesto, disponible y movimientos siguen estando", () => {
    dibujarPresupuesto([mesDelArea({})]);

    // Eran columnas de la tabla vertical; ahora son filas del pie. El dato es el mismo.
    expect(celdasDeMes(filaDelPie("Presupuesto"))[0]!.textContent).toContain("5");
    expect(filaDelPie("Disponible")).toBeTruthy();
    expect(celdasDeMes(filaDelPie("Movimientos"))[0]!.textContent).toBe("12");
  });

  it("el disponible negativo se pinta en contra: ES haberse pasado", () => {
    dibujarPresupuesto([mesDelArea({})]);

    expect(celdasDeMes(filaDelPie("Disponible"))[0]!.className).toContain("text-negativo");
  });

  /**
   * LA MARCA DEL MES, EN SU ENCABEZADO. El ancho de una columna lo fija su celda más ancha, y
   * «Diciembre 2026 en curso» pedía 203 px cuando el nombre del mes pide unos 127. Con la matriz
   * el nombre del mes ES la columna, así que la marca va arriba o no va.
   */
  it("la marca «en curso» cuelga del encabezado del mes, no de las celdas", () => {
    dibujarPresupuesto([mesDelArea({ periodo: "2026-12", en_curso: true })]);

    const th = [...document.querySelectorAll("thead th")][1]!;
    expect(th.textContent).toContain("dic 26");
    expect(th.textContent).toContain("en curso");
  });

  it("el mes a medio clasificar se marca, y distinto del que no ha cerrado", () => {
    dibujarPresupuesto([mesDelArea({ periodo: "2026-07", a_medias: true })]);

    const th = [...document.querySelectorAll("thead th")][1]!;
    expect(th.textContent).toContain("incompl.");
    // El primer [title] del encabezado es el nombre largo del mes; el de la marca es el otro.
    const titulos = [...th.querySelectorAll("[title]")].map((e) => e.getAttribute("title") ?? "");
    expect(titulos.join(" · ")).toContain("sin clasificar");
  });

  it("la proyección del mes en curso se lee FUERA de la tabla", () => {
    dibujarPresupuesto([
      mesDelArea({}),
      mesDelArea({
        periodo: "2026-12",
        en_curso: true,
        // Un monto que no se parece a ningún otro de la fila, para que no pase por casualidad.
        proyectado: "48115442.42",
        estado_proyectado: "EXCEDIDO",
      }),
    ]);

    const monto = screen.getByText(/48.?115.?442/);
    expect(monto.closest("table")).toBeNull();
    expect(screen.getByText(/Al ritmo de hoy/)).toBeTruthy();
  });

  it("sin proyección no se inventa la línea", () => {
    dibujarPresupuesto([mesDelArea({})]);
    expect(screen.queryByText(/Al ritmo de hoy/)).toBeNull();
  });
});

describe("«Mi ingreso»: el mes a mes cabe", () => {
  it("los meses son COLUMNAS también acá", () => {
    dibujarIngreso([mesDelIngreso({}), mesDelIngreso({ periodo: "2026-09" })]);

    expect(encabezados()).toEqual(["Partida", "ago 26", "set 26", "Total"]);
  });

  it("no se pierde nada: meta, diferencia y movimientos pasaron a filas del pie", () => {
    dibujarIngreso([mesDelIngreso({})]);

    expect(filaDelPie("Meta")).toBeTruthy();
    expect(filaDelPie("Diferencia")).toBeTruthy();
    expect(celdasDeMes(filaDelPie("Movimientos"))[0]!.textContent).toBe("500");
  });

  /**
   * EL INGRESO SE MIDE AL REVÉS QUE EL GASTO: quedarse CORTO es lo malo, pasarse es bueno. La
   * diferencia positiva no se pinta en rojo.
   */
  it("la diferencia solo se pinta en contra cuando quedó por debajo de la meta", () => {
    dibujarIngreso([mesDelIngreso({})]);
    expect(celdasDeMes(filaDelPie("Diferencia"))[0]!.className).not.toContain("text-negativo");

    vi.clearAllMocks();
    document.body.innerHTML = "";
    dibujarIngreso([mesDelIngreso({ diferencia: "-4219014.99", estado: "CORTO" })]);
    expect(celdasDeMes(filaDelPie("Diferencia"))[0]!.className).toContain("text-negativo");
  });

  it("la proyección del mes en curso se lee FUERA de la tabla", () => {
    dibujarIngreso([
      mesDelIngreso({}),
      mesDelIngreso({
        periodo: "2026-12",
        en_curso: true,
        proyectado: "22500000.00",
        estado_proyectado: "CORTO",
      }),
    ]);

    const monto = screen.getByText(/22.?500.?000/);
    expect(monto.closest("table")).toBeNull();
  });
});

/**
 * LAS DOS COLUMNAS QUE NO SE VAN.
 *
 * Medido el 16-dic-2026 con los doce meses: la matriz pide 1.166 px. En una ventana de 1600
 * caben justos; en una de 1024 el área útil es de 590 y la tabla necesita 1.093, así que se
 * arrastra de lado. Es exactamente la trampa que ya se cobró esta pantalla una vez —nada avisa
 * de que falta algo— y lo que queda escondido a la derecha es la columna del TOTAL.
 *
 * Anclar la etiqueta y el total es lo que hace que arrastrar sea leer y no perderse: se van los
 * MESES, que es lo que sobra. El fondo opaco es parte del arreglo: con `/60` los montos que
 * pasan por debajo se leen encima de la etiqueta.
 */
describe("la matriz se puede arrastrar sin perder el hilo", () => {
  it("la etiqueta y el total se quedan fijos, con fondo opaco", () => {
    dibujarPresupuesto([mesDelArea({})]);

    const ths = [...document.querySelectorAll("thead th")];
    const primera = ths[0]!;
    const ultima = ths[ths.length - 1]!;
    expect(primera.className).toContain("sticky");
    expect(primera.className).toContain("left-0");
    expect(ultima.className).toContain("sticky");
    expect(ultima.className).toContain("right-0");
    // Opaco: sin esto los montos se leen por debajo al arrastrar.
    expect(primera.className).not.toMatch(/bg-surface-muted\/\d/);
  });

  it("y también en las filas, no solo en el encabezado", () => {
    dibujarPresupuesto([mesDelArea({})]);

    for (const fila of document.querySelectorAll("tbody tr")) {
      const tds = [...fila.querySelectorAll("td")];
      expect(tds[0]!.className, "la etiqueta de la fila se va al arrastrar").toContain("sticky");
      expect(tds[tds.length - 1]!.className, "el total de la fila se va al arrastrar").toContain(
        "sticky",
      );
    }
  });

  it("el lector se entera de que la tabla se arrastra", () => {
    dibujarPresupuesto([mesDelArea({})]);
    expect(screen.getByText(/se arrastra de lado/)).toBeTruthy();
  });
});
