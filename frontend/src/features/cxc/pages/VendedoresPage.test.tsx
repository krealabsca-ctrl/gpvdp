/**
 * La pantalla de vendedores, fase 1 (23-dic-2026).
 *
 * Lo que estas pruebas cuidan no es el dibujo: son las dos reglas que la Jefatura definió y que
 * una pantalla puede romper sin que nada falle.
 *   1. «Una venta efectiva es aquella que pagó su primera cuota»: colocar no es vender.
 *   2. Una venta demasiado reciente NO se juzga. Un 0 % sobre lo colocado ayer diría que alguien
 *      fracasó cuando todavía no ha tenido oportunidad de cobrar nada.
 * Y una tercera que es del dato y no del negocio: si casi ningún contrato trae vendedor, la
 * pantalla tiene que DECIRLO, porque si no parece que nadie vendió nada.
 */

import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import type { CorteDelVendedor, MesDelVendedor, ReporteVendedores } from "@/api/cxc";
import { useComisionesVendedores,
  useHistorialVendedor, useVendedores } from "@/features/cxc/hooks";
import { aniosDe, rotuloMes, VendedoresPage } from "./VendedoresPage";

vi.mock("@/features/cxc/hooks", () => ({
  useVendedores: vi.fn(),
  useComisionesVendedores: vi.fn(),
  useHistorialVendedor: vi.fn(),
  useVentasDelTramo: vi.fn(() => ({
    data: { items: VENTAS_DEL_TRAMO }, isPending: false, isError: false, error: null,
  })),
  useCategoriasVendedor: vi.fn(() => ({
    data: {
      items: [
        { id: "c1", nombre: "Premium", orden: 1, metas: 2,
          participacion_pct: null, cuotas_reconocidas: null, activa: true, vendedores: 3 },
        { id: "c2", nombre: "Junior", orden: 3, metas: 0,
          participacion_pct: null, cuotas_reconocidas: null, activa: true, vendedores: 0 },
      ],
    },
  })),
  useArrastre: vi.fn(() => ({
    data: arrastreSimulado,
    isPending: false, isError: false, error: null,
  })),
  useAsignarCategoriaVendedor: vi.fn(() => ({ mutate: vi.fn(), isPending: false, isError: false, error: null })),
  useCatalogosCxc: vi.fn(() => ({
    data: {
      formas_pago: [{ id: "fp1", nombre: "Débito Automático" }],
      tipos_servicio: [{ id: "PLANES", nombre: "PLANES COOPEPROFA" }],
      asociaciones: [{ id: "a1", nombre: "ASOCIACIÓN X" }],
    },
  })),
}));

const SIN_ARRASTRE = {
  vendedor: "ANA", participacion_pct: "50", cuotas_reconocidas: 4,
  de_donde_sale: "el valor de la empresa",
  entro: "0", reconocible: "0", participacion: "0", descontado: "0",
  desde_cuando_hay_cobros: "2026-11-01", participacion_cierta: "0",
  cosechas: [] as unknown[],
};

const COMO_VA_RANGO = {
  ventas: 556,
  cuota_colocada: "2759800.00",
  recaudado_en_periodo: "1451000.00",
  total_aportado: "2514905.00",
  no_cobrado: "1308800.00",
  ventas_sin_cobrar: 309,
  exigible: "496300.00",
  no_cobrado_exigible: "0.00",
  tramos: [],
};

const BASE: ReporteVendedores = {
  como_va: COMO_VA_RANGO,
  items: [
    {
      id: "v1", nombre: "ANA", colocados: 10, cuota_colocada: "50000.00",
      arrancaron: 6, arrancaron_juzgables: 6, recaudado: "30000.00", recaudado_total: "45000.00", pagos_en_periodo: 7, en_espera: 2, pct_arranque: "75",
      saldo_vivo: "20000.00", pmc_dias: "12", pmc_base: 6, pmp_dias: "30", pmp_base: 4,
      cuota_media: "5000.00",
    categoria: "",
    categoria_id: "",
    indicadores: [],
    metas_juzgadas: 0,
    metas_logradas: 0,
    },
    {
      id: "", nombre: "BEATRIZ", colocados: 4, cuota_colocada: "12000.00",
      arrancaron: 0, arrancaron_juzgables: 0, recaudado: "0.00", recaudado_total: "0.00", pagos_en_periodo: 3, en_espera: 4, pct_arranque: "",
      saldo_vivo: "0.00", pmc_dias: "", pmc_base: 0, pmp_dias: "", pmp_base: 0,
      cuota_media: "3000.00",
    categoria: "",
    categoria_id: "",
    indicadores: [],
    metas_juzgadas: 0,
    metas_logradas: 0,
    },
  ],
  desde: "2026-01-01",
  hasta: "2026-12-23",
  plazos: [{ forma_pago: "Débito Automático", dias: 1, contratos: 14 }],
  rotulo: "este año",
  totales: {
    vendedores: 2, colocados: 14, cuota_colocada: "62000.00", arrancaron: 6,
    recaudado: "30000.00",
    recaudado_total: "30000.00",
    pagos_en_periodo: 1, saldo_vivo: "20000.00", en_espera: 6,
    pct_arranque: "75", pmc_dias: "12", pmp_dias: "30",
  },
  meses_con_ventas: [
    { mes: "2026-11", ventas: 556 },
    { mes: "2026-10", ventas: 516 },
    { mes: "2025-12", ventas: 300 },
  ],
  contratos_con_vendedor: 14,
  contratos_sin_vendedor: 14390,
  hay_cobros: true,
  vendedores_en_cartera: 88,
};

let arrastreSimulado: unknown = SIN_ARRASTRE;

const COMISIONES = {
  desde: "2026-11-01",
  hasta: "2026-11-30",
  vendedores: [
    {
      vendedor_id: "v1", nombre: "DANOL GERMAN MUÑOZ HERNANDEZ",
      participacion_pct: "50", cuotas_reconocidas: 4, de_donde_sale: "el valor de la empresa",
      entro: "3609900.00", reconocible: "1234000.00", descontado: "0.00",
      le_toca: "617000.00", le_toca_cierto: "617000.00", por_revisar: "0.00",
    },
    {
      vendedor_id: "v2", nombre: "ANA SIN COMISION",
      participacion_pct: "50", cuotas_reconocidas: 4, de_donde_sale: "el valor de la empresa",
      entro: "29000.00", reconocible: "0.00", descontado: "0.00",
      le_toca: "0.00", le_toca_cierto: "0.00", por_revisar: "0.00",
    },
  ],
  total_entro: "30447050.00",
  total_reconocible: "6977600.00",
  total_descontado: "0.00",
  total_le_toca: "3488800.00",
  total_cierto: "3488800.00",
  total_por_revisar: "0.00",
  desde_cuando_hay_cobros: "2026-01-01",
};


const VENTAS_DEL_TRAMO = [
  {
    contrato_id: "k1", numero: "CO27072", cliente: "JUAN PÉREZ", cuota: "15000",
    aportado: "30000", cuotas_pagadas: 2, fecha_inicial: "2026-11-05",
    ultimo_pago: "2026-11-21", forma_pago: "Pago en Oficina", vendedor: "ANA",
  },
  {
    contrato_id: "k2", numero: "CO27073", cliente: "", cuota: "15000",
    aportado: "30000", cuotas_pagadas: 2, fecha_inicial: "2026-11-06",
    ultimo_pago: "", forma_pago: "", vendedor: "ANA",
  },
];

const COMO_VA = {
  ventas: 33,
  cuota_colocada: "155100.00",
  recaudado_en_periodo: "0.00",
  total_aportado: "0.00",
  no_cobrado: "155100.00",
  ventas_sin_cobrar: 33,
  exigible: "75200.00",
  no_cobrado_exigible: "75200.00",
  tramos: [
    { cuotas: 0, etiqueta: "Sin pagar todavía", ventas: 33, aportado: "0.00" },
    { cuotas: 1, etiqueta: "1 cuota", ventas: 0, aportado: "0.00" },
    { cuotas: 2, etiqueta: "2 cuotas", ventas: 0, aportado: "0.00" },
    { cuotas: 3, etiqueta: "3 cuotas", ventas: 0, aportado: "0.00" },
    { cuotas: -1, etiqueta: "4 cuotas o más", ventas: 0, aportado: "0.00" },
  ],
};

const COMO_VA_CON_TRAMOS = {
  ...COMO_VA,
  tramos: [
    { cuotas: 0, etiqueta: "Sin pagar todavía", ventas: 8, aportado: "0.00" },
    { cuotas: 1, etiqueta: "1 cuota", ventas: 5, aportado: "26100.00" },
    { cuotas: 2, etiqueta: "2 cuotas", ventas: 7, aportado: "66400.00" },
    { cuotas: 3, etiqueta: "3 cuotas", ventas: 29, aportado: "418200.00" },
    { cuotas: -1, etiqueta: "4 cuotas o más", ventas: 47, aportado: "1016900.00" },
  ],
};

function montar(
  data: ReporteVendedores = BASE,
  meses: MesDelVendedor[] = [],
  cortes: CorteDelVendedor[] = [],
  comoVa: typeof COMO_VA = COMO_VA,
) {
  vi.mocked(useVendedores).mockImplementation((() => ({
    data, isPending: false, isError: false, error: null, refetch: vi.fn(),
  })) as unknown as typeof useVendedores);
  vi.mocked(useComisionesVendedores).mockImplementation(((_p: string, activo: boolean) => ({
    data: activo ? COMISIONES : undefined,
    isPending: false, isError: false, error: null,
  })) as unknown as typeof useComisionesVendedores);
  vi.mocked(useHistorialVendedor).mockImplementation((() => ({
    data: {
      nombre: "ANA", meses, por_forma_pago: cortes, por_tipo_servicio: [],
      como_va: comoVa,
    },
    isPending: false, isError: false, error: null,
  })) as unknown as typeof useHistorialVendedor);
  return render(
    <MemoryRouter>
      <VendedoresPage />
    </MemoryRouter>,
  );
}

beforeEach(() => vi.clearAllMocks());

/** Un indicador ya evaluado, como lo manda el servidor. */
function medido(
  nombre: string,
  valor: string,
  meta: string,
  cumple: string,
  unidad: "NUMERO" | "DINERO" | "PORCENTAJE" | "DIAS" = "NUMERO",
) {
  return {
    id: "i-" + nombre,
    clave: nombre.toLowerCase(),
    nombre,
    unidad,
    valor,
    meta,
    meta_mensual: meta,
    cumple,
    logrado: Number(cumple) >= 100,
    de_quien: "EQUIPO",
    direccion: "MAS_ES_MEJOR" as const,
  };
}

describe("La pantalla de vendedores", () => {
  it("avisa cuántos contratos traen vendedor antes de mostrar nada", () => {
    montar();
    // 14 de 14.404 no significa que se vendió poco: significa que el dato falta. Sin este
    // aviso, el reporte entero se lee al revés.
    expect(screen.getByText(/14 de 14.404 contratos traen vendedor/)).toBeInTheDocument();
  });

  it("no avisa nada cuando todos los contratos traen vendedor", () => {
    montar({ ...BASE, contratos_con_vendedor: 14404, contratos_sin_vendedor: 0 });
    expect(screen.queryByText(/contratos traen vendedor/)).not.toBeInTheDocument();
  });

  it("separa lo colocado de lo que arrancó a pagar", () => {
    montar();
    const fila = screen.getByText("ANA").closest("tr");
    // Colocó 10, pero vendió 6: las dos cifras tienen que estar, y distintas.
    expect(fila?.textContent).toContain("10");
    expect(fila?.textContent).toContain("6");
    expect(fila?.textContent).toContain("75 %");
  });

  it("no inventa un porcentaje para quien todavía no se puede juzgar", () => {
    montar();
    // BEATRIZ colocó 4 y los 4 son recientes. Un 0 % diría que fracasó; la verdad es que
    // todavía no le toca.
    const fila = screen.getByText("BEATRIZ").closest("tr");
    expect(fila?.textContent).toContain("—");
    expect(fila?.textContent).not.toContain("0 %");
  });

  it("dice en el tooltip cuántos siguen dentro de su plazo", () => {
    montar();
    expect(screen.getByTitle(/2 de ellos todavía están dentro del plazo/)).toBeInTheDocument();
  });

  it("marca al vendedor que todavía no está en el catálogo", () => {
    montar();
    // BEATRIZ viene sin id: es un nombre suelto del archivo, y sobre un nombre suelto no se
    // puede colgar una meta ni una categoría.
    expect(screen.getByTitle(/todavía no está en el catálogo/)).toBeInTheDocument();
  });

  it("sin cobros cargados lo dice, en vez de pintar ceros que parecen fracasos", () => {
    montar({ ...BASE, hay_cobros: false });
    expect(screen.getByText(/no se puede saber qué ventas arrancaron a pagar/)).toBeInTheDocument();
  });

  it("las barras se comparan entre vendedores, no cada una consigo misma", () => {
    montar();
    const barras = [...document.querySelectorAll('td [title*="en cuota colocada"]')];
    expect(barras.length).toBe(2);
    const anchos = barras.map((b) => parseFloat((b as HTMLElement).style.width));
    expect(Math.max(...anchos)).toBe(100);
    // 12.000 contra 50.000 es el 24 %.
    expect(Math.min(...anchos)).toBeCloseTo(24, 0);
  });

  it("acota el nombre largo y deja el entero en el tooltip", () => {
    // «COOPEPROFA COOPERATIVA AUTOGESTIONARIA DE PROTECCION FAMILIAR» son 61 caracteres y viene
    // de verdad en el archivo. Sin recorte estiraba la columna a 545 px y empujaba la tabla
    // fuera del hueco, donde no se ve rota: se esconde tras la barra de arrastre.
    const largo = "COOPEPROFA COOPERATIVA AUTOGESTIONARIA DE PROTECCION FAMILIAR";
    montar({ ...BASE, items: [{ ...BASE.items[0]!, nombre: largo }] });
    const celda = screen.getByTitle(largo);
    expect(celda).toBeInTheDocument();
    expect(celda.className).toContain("truncate");
    // El valor exacto importa: con 10 columnas la tabla solo entra si el nombre está acotado,
    // y un cambio accidental acá la saca del hueco sin que nada se vea roto.
    expect(celda.style.maxWidth).toBe("185px");
  });

  it("la marca de «no está en el catálogo» no se corta con el nombre", () => {
    const largo = "COOPEPROFA COOPERATIVA AUTOGESTIONARIA DE PROTECCION FAMILIAR";
    montar({ ...BASE, items: [{ ...BASE.items[0]!, id: "", nombre: largo }] });
    const marca = screen.getByTitle(/todavía no está en el catálogo/);
    // Fuera del span recortado: si estuviera dentro, desaparecería justo en los nombres largos,
    // que son los que más necesitan la advertencia.
    expect(marca.closest("[title='" + largo + "']")).toBeNull();
    expect(marca.className).toContain("shrink-0");
  });

  it("dice cuántos vendedores se ven de los que hay en la cartera", () => {
    // La cartera de Coopeprofa arranca en 1983: con el año corrido se ven 27 de 88. Sin esta
    // línea la pantalla parece estar perdiendo gente.
    montar();
    expect(screen.getByText(/de 88 vendedores/)).toBeInTheDocument();
  });

  it("no dice nada cuando se ven todos", () => {
    montar({ ...BASE, vendedores_en_cartera: 2 });
    expect(screen.queryByText(/de 2 vendedores/)).not.toBeInTheDocument();
  });

  it("muestra el PMC y el PMP con la base en el tooltip", () => {
    montar();
    const fila = screen.getByText("ANA").closest("tr");
    expect(fila?.textContent).toContain("12 d");
    expect(fila?.textContent).toContain("30 d");
    expect(screen.getByTitle(/medido sobre 6 contratos/)).toBeInTheDocument();
  });

  it("cuando el dato no alcanza dice por qué, en vez de poner un cero", () => {
    // Un 0 en el PMP diría «paga todos los días». El vacío con su razón es la verdad.
    montar();
    expect(screen.getByTitle(/sin dos pagos no hay intervalo que medir/i)).toBeInTheDocument();
    expect(screen.getByTitle(/el PMC sería una invención/)).toBeInTheDocument();
  });

  it("deja elegir entre los tres períodos que pidió la Jefatura", () => {
    montar();
    const sel = screen.getByLabelText("Período del reporte");
    expect(sel).toBeInTheDocument();
    expect(sel.textContent).toContain("Este mes");
    expect(sel.textContent).toContain("Últimos 6 meses");
    expect(sel.textContent).toContain("Este año");
  });

  it("dice qué plazo se le dio a cada forma de pago", () => {
    // Sin esta línea alguien podría creer que a todos se les mide con la misma vara, y el
    // vendedor de asociaciones parecería peor por algo que no depende de él.
    montar();
    expect(screen.getByText(/en débito automático/i)).toBeInTheDocument();
  });

  it("al abrir una fila muestra su mes a mes con los meses en palabras", () => {
    montar(BASE, [
      { mes: "2026-03", colocadas: 12, cuota_colocada: "60000", cobradas: 7, recaudado: "21000", en_espera: 0 },
      { mes: "2026-04", colocadas: 8, cuota_colocada: "40000", cobradas: 2, recaudado: "6000", en_espera: 3 },
    ]);
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText(/Mes a mes de ANA/)).toBeInTheDocument();
    // «2026-03» obliga a traducir mentalmente cada fila.
    expect(screen.getByText("marzo 2026")).toBeInTheDocument();
    expect(screen.getByText("abril 2026")).toBeInTheDocument();
    expect(screen.getByTitle("12 colocadas")).toBeInTheDocument();
    expect(screen.getByTitle("7 arrancaron a pagar")).toBeInTheDocument();
  });

  it("el mes a mes avisa cuáles del mes siguen dentro de su plazo", () => {
    montar(BASE, [
      { mes: "2026-12", colocadas: 8, cuota_colocada: "40000", cobradas: 2, recaudado: "6000", en_espera: 3 },
    ]);
    fireEvent.click(screen.getByText("ANA"));
    // Sin este aviso el último mes siempre se vería pésimo: sus ventas aún no han tenido
    // oportunidad de pagar.
    expect(screen.getByTitle(/3 de ese mes todavía están dentro de su plazo/)).toBeInTheDocument();
  });

  it("ofrece los meses que de verdad tienen ventas, con su cuenta", () => {
    // Un selector armado con el calendario ofrece meses vacíos y esconde los que importan: ya
    // pasó en este ERP, con 18 meses inventados y 5 reales escondidos.
    montar();
    const sel = screen.getByLabelText("Período del reporte");
    expect(sel.textContent).toContain("noviembre 2026 · 556 ventas");
    expect(sel.textContent).toContain("octubre 2026 · 516 ventas");
    // Y los años salen de esos mismos meses.
    expect(sel.textContent).toContain("Año 2026");
    expect(sel.textContent).toContain("Año 2025");
  });

  it("no ofrece 98 meses: muestra los 24 más recientes y deja el resto a los años", () => {
    // La cartera de Coopeprofa arranca en 1983. Un desplegable de 98 líneas no se usa, se sufre.
    const muchos = Array.from({ length: 40 }, (_, i) => ({
      mes: `20${String(26 - Math.floor(i / 12)).padStart(2, "0")}-${String((i % 12) + 1).padStart(2, "0")}`,
      ventas: 10,
    }));
    montar({ ...BASE, meses_con_ventas: muchos });
    const sel = screen.getByLabelText("Período del reporte") as HTMLSelectElement;
    const meses = [...sel.options].filter((o) => o.textContent?.includes("ventas"));
    expect(meses.length).toBe(24);
  });

  it("solo ofrece años que tienen ventas", () => {
    expect(aniosDe([{ mes: "2026-11" }, { mes: "2026-01" }, { mes: "2024-07" }]))
      .toEqual(["2026", "2024"]);
    expect(aniosDe([])).toEqual([]);
  });

  it("muestra los totales en bruto al pie", () => {
    montar();
    const pie = document.querySelector("tfoot");
    expect(pie?.textContent).toContain("Total · 2 vendedores");
    expect(pie?.textContent).toContain("14");
    expect(pie?.textContent).toContain("75 %");
    // Y dice que van en bruto: leerlos como «lo que se le reconoce» sería un error caro.
    expect(screen.getByText(/en bruto/)).toBeInTheDocument();
  });

  it("los filtros son los mismos cortes que ofrece la cartera", () => {
    montar();
    expect(screen.getByLabelText("Buscar vendedor")).toBeInTheDocument();
    expect(screen.getByLabelText("Forma de pago")).toBeInTheDocument();
    expect(screen.getByLabelText("Tipo de servicio")).toBeInTheDocument();
    expect(screen.getByLabelText("Asociación")).toBeInTheDocument();
  });

  it("el botón de quitar filtros aparece solo cuando hay alguno puesto", () => {
    montar();
    expect(screen.queryByText("Quitar filtros")).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Buscar vendedor"), { target: { value: "ana" } });
    expect(screen.getByText("Quitar filtros")).toBeInTheDocument();
  });

  it("al abrir muestra por dónde vende, no solo el mes a mes", () => {
    // Lo pidió la Jefatura: un vendedor con mal arranque puede estar colocando todo por un
    // canal lento, y eso cambia el juicio.
    montar(BASE, [], [
      { nombre: "Débito Automático", colocadas: 40, cuota: "200000", cobradas: 31, recaudado: "90000", en_espera: 0 },
      { nombre: "Descuento por Asociación Solidarista", colocadas: 11, cuota: "56700", cobradas: 0, recaudado: "0", en_espera: 11 },
    ]);
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText("Por forma de pago")).toBeInTheDocument();
    // Dentro del panel, no en el filtro de arriba, que lista el mismo canal.
    const panel = screen.getByText("Por forma de pago").closest("div");
    expect(panel?.textContent).toContain("Débito Automático");
    expect(screen.getByTitle("40 colocadas")).toBeInTheDocument();
    expect(screen.getByTitle("31 arrancaron a pagar")).toBeInTheDocument();
    // El canal lento avisa cuántas siguen dentro de su plazo: sin eso parecería el peor.
    expect(screen.getByTitle(/11 siguen dentro del plazo de este canal/)).toBeInTheDocument();
  });

  it("un corte sin filas no dibuja una tabla vacía", () => {
    montar(BASE, [], []);
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.queryByText("Por forma de pago")).not.toBeInTheDocument();
  });

  it("sin metas puestas no dibuja la columna de cumplimiento", () => {
    // Una columna entera de guiones no informa, estorba. Y es el estado de entrada: las cinco
    // categorías nacen vacías.
    montar();
    expect(screen.queryByText("Meta")).not.toBeInTheDocument();
  });

  it("muestra el cumplimiento cuando la categoría tiene meta", () => {
    montar({
      ...BASE,
      items: [
        { ...BASE.items[0]!, categoria: "Premium", categoria_id: "c1",
          indicadores: [medido("Ventas / mes", "240", "480", "50")],
          metas_juzgadas: 1, metas_logradas: 0 },
        BASE.items[1]!,
      ],
    });
    expect(screen.getByText("Meta")).toBeInTheDocument();
    expect(screen.getByText("50 %")).toBeInTheDocument();
  });

  it("entre dos metas muestra la PEOR, no el promedio", () => {
    // Promediar «200 % de ventas» con «20 % de efectividad» daría 110 % y escondería que coloca
    // mucho y cobra poco, que es justo lo que esta pantalla existe para ver.
    montar({
      ...BASE,
      items: [
        { ...BASE.items[0]!, categoria: "Premium", categoria_id: "c1",
          indicadores: [
            medido("Ventas / mes", "20", "10", "200"),
            medido("Efectividad", "14", "70", "20", "PORCENTAJE"),
          ],
          metas_juzgadas: 2, metas_logradas: 1 },
      ],
    });
    expect(screen.getByText("20 %")).toBeInTheDocument();
    expect(screen.queryByText("110 %")).not.toBeInTheDocument();
    // Y el detalle completo queda en el tooltip, para no perderlo.
    expect(screen.getByTitle(/Ventas \/ mes: 200 % de 10/)).toBeInTheDocument();
  });

  it("un vendedor sin categoría dice por qué no se le exige nada", () => {
    // El caso de «COOPEPROFA», que figura con 514 contratos y no es una persona.
    montar({
      ...BASE,
      items: [
        { ...BASE.items[0]!, categoria: "Premium", categoria_id: "c1",
          indicadores: [medido("Ventas / mes", "240", "480", "50")],
          metas_juzgadas: 1, metas_logradas: 0 },
        { ...BASE.items[1]!, categoria: "", categoria_id: "" },
      ],
    });
    expect(screen.getByTitle("Sin equipo: no se le exige nada")).toBeInTheDocument();
  });

  it("una categoría sin metas lo dice en el tooltip, no finge un cero", () => {
    montar({
      ...BASE,
      items: [
        { ...BASE.items[0]!, categoria: "Premium", categoria_id: "c1",
          indicadores: [medido("Ventas / mes", "240", "480", "50")],
          metas_juzgadas: 1, metas_logradas: 0 },
        { ...BASE.items[1]!, categoria: "Junior", categoria_id: "c2" },
      ],
    });
    expect(
      screen.getByTitle("Junior no tiene metas puestas: se muestra, no se evalúa"),
    ).toBeInTheDocument();
  });

  it("al abrir ofrece cambiarle el equipo, con lo que cada uno exige", () => {
    montar();
    fireEvent.click(screen.getByText("ANA"));
    const sel = screen.getByLabelText("Equipo del vendedor");
    expect(sel.textContent).toContain("Sin categoría — no se le exige nada");
    // El resumen es un CONTEO y no la lista: con el motor configurable un equipo puede tener
    // una docena de metas, y escribirlas todas dentro de una opción de desplegable la haría
    // ilegible justo donde hay que elegir rápido.
    expect(sel.textContent).toContain("Premium · 2 metas");
    // Y una sin metas lo dice: elegirla no activa ninguna medición.
    expect(sel.textContent).toContain("Junior · sin metas");
  });

  it("el arrastre muestra que una venta de enero sigue pagando en abril", () => {
    // El ejemplo de la Jefatura: «como a ellos se les paga por arrastre, el vendedor tiene que
    // ver en esa medición hasta que el cliente pague efectivamente su 4ta cuota».
    arrastreSimulado = {
      vendedor: "ANA",
      participacion_pct: "50",
      cuotas_reconocidas: 4,
      de_donde_sale: "el valor de la empresa",
      entro: "40000", reconocible: "30000", participacion: "15000", descontado: "0",
      desde_cuando_hay_cobros: "2026-01-01", participacion_cierta: "15000",
      cosechas: [
        { mes: "2026-01", contratos: 4, entro: "20000", reconocible: "15000",
          participacion: "7500", agotados: 1, incierto: false },
        { mes: "2026-02", contratos: 4, entro: "20000", reconocible: "15000",
          participacion: "7500", agotados: 0, incierto: false },
      ],
    };
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText(/Arrastre · lo que entró en este período/)).toBeInTheDocument();
    expect(screen.getByText("enero 2026")).toBeInTheDocument();
    // Y dice con qué regla se calculó: una cifra de dinero que no se puede explicar no sirve.
    expect(screen.getByText(/según el valor de la empresa/)).toBeInTheDocument();
    // Y de dónde sale lo que cada venta ya había consumido, que es la pregunta que sigue.
    expect(screen.getByText("fecha de próximo pago")).toBeInTheDocument();
    arrastreSimulado = SIN_ARRASTRE;
  });

  it("lo que entró y lo que se reconoce van en columnas distintas", () => {
    // Mostrar solo lo reconocible escondería la plata que la empresa sí cobró; mostrar solo lo
    // que entró haría parecer que al vendedor le tocaba más de lo que le toca.
    arrastreSimulado = {
      vendedor: "ANA", participacion_pct: "50", cuotas_reconocidas: 4,
      de_donde_sale: "su categoría Premium",
      entro: "60000", reconocible: "20000", participacion: "10000", descontado: "0",
      desde_cuando_hay_cobros: "2026-01-01", participacion_cierta: "10000",
      cosechas: [
        { mes: "2026-01", contratos: 1, entro: "60000", reconocible: "20000",
          participacion: "10000", agotados: 0, incierto: false },
      ],
    };
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText("Entró en el período")).toBeInTheDocument();
    expect(screen.getByText("Reconocible")).toBeInTheDocument();
    expect(screen.getByText("Le toca")).toBeInTheDocument();
    arrastreSimulado = SIN_ARRASTRE;
  });

  it("marca las cosechas que ya dejaron de arrastrar", () => {
    arrastreSimulado = {
      vendedor: "ANA", participacion_pct: "50", cuotas_reconocidas: 4,
      de_donde_sale: "el valor de la empresa",
      entro: "5000", reconocible: "0", participacion: "0", descontado: "0",
      desde_cuando_hay_cobros: "2026-01-01", participacion_cierta: "0",
      cosechas: [
        { mes: "2026-01", contratos: 1, entro: "5000", reconocible: "0",
          participacion: "0", agotados: 3, incierto: false },
      ],
    };
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(
      screen.getByTitle("3 ya completaron sus cuotas y dejaron de arrastrar"),
    ).toBeInTheDocument();
    arrastreSimulado = SIN_ARRASTRE;
  });

  it("dice aparte lo que se llevó el canal, no lo esconde en el total", () => {
    // Es la diferencia entre «me pagaron menos» y «el canal se lleva una parte», y un vendedor
    // tiene derecho a saber cuál de las dos le pasó.
    arrastreSimulado = {
      vendedor: "ANA", participacion_pct: "50", cuotas_reconocidas: 4,
      de_donde_sale: "el valor de la empresa",
      entro: "5000", reconocible: "5000", participacion: "2250", descontado: "500",
      desde_cuando_hay_cobros: "2026-01-01", participacion_cierta: "2250",
      cosechas: [
        { mes: "2026-01", contratos: 1, entro: "5000", reconocible: "5000",
          participacion: "2250", agotados: 0, incierto: false },
      ],
    };
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText(/que la empresa no reconoce por la forma de pago/)).toBeInTheDocument();
    arrastreSimulado = SIN_ARRASTRE;
  });

  it("sin pagos en el período lo dice, en vez de una tabla vacía", () => {
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(
      screen.getByText("Ninguna de sus ventas recibió pagos en este período."),
    ).toBeInTheDocument();
  });

  it("avisa cuánto del arrastre NO se puede pagar sin revisar", () => {
    // El defecto hallado con datos reales: ₡3,6 M que incluían contratos de 2023 cuyas cuatro
    // cuotas se pagaron hace años, invisibles porque esos cobros no están cargados.
    arrastreSimulado = {
      vendedor: "ANA", participacion_pct: "50", cuotas_reconocidas: 4,
      de_donde_sale: "el valor de la empresa",
      entro: "100000", reconocible: "100000", participacion: "50000", descontado: "0",
      desde_cuando_hay_cobros: "2026-11-01", participacion_cierta: "5000",
      cosechas: [
        { mes: "2023-09", contratos: 20, entro: "90000", reconocible: "90000",
          participacion: "45000", agotados: 0, incierto: true },
        { mes: "2026-11", contratos: 2, entro: "10000", reconocible: "10000",
          participacion: "5000", agotados: 0, incierto: false },
      ],
    };
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText(/solo ₡5 000,00 salen de ventas con el historial completo/))
      .toBeInTheDocument();
    // Y la cosecha dudosa se marca, para no tener que adivinar cuál es.
    expect(screen.getAllByTitle(/no se sabe cuántas de sus cuotas ya se habían pagado/).length)
      .toBe(1);
    arrastreSimulado = SIN_ARRASTRE;
  });

  it("muestra cuántos pagos entraron en el período", () => {
    // Pedido de la Jefatura: «agregar en el reporte cantidad de pagos basado en el flujo de
    // pagos cargados». Son pagos, no contratos: la cartera cobra quincenal.
    montar();
    expect(screen.getByText("Pagos")).toBeInTheDocument();
    expect(screen.getByText("7")).toBeInTheDocument();
  });

  it("la columna del arrastre dice VENTA, no pago", () => {
    // EL MALENTENDIDO QUE ESTO EVITA, reportado tal cual: «dice que en el 2025 tiene pagos
    // cuando yo solo cargué pagos del 2026». «Cosecha: noviembre 2025» se lee como un pago de
    // 2025; son fechas de venta, y lo que pagaron cayó todo dentro del período elegido.
    arrastreSimulado = {
      vendedor: "ANA", participacion_pct: "50", cuotas_reconocidas: 4,
      de_donde_sale: "el valor de la empresa",
      entro: "5000", reconocible: "5000", participacion: "2500", descontado: "0",
      desde_cuando_hay_cobros: "2026-01-01", participacion_cierta: "2500",
      cosechas: [
        { mes: "2025-11", contratos: 1, entro: "5000", reconocible: "5000",
          participacion: "2500", agotados: 0, incierto: false },
      ],
    };
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText("Venta colocada en")).toBeInTheDocument();
    expect(screen.queryByText("Cosecha")).not.toBeInTheDocument();
    // Y la columna del dinero dice de qué período habla.
    expect(screen.getByText("Entró en el período")).toBeInTheDocument();
    arrastreSimulado = SIN_ARRASTRE;
  });

  it("muestra el faltante del mes sin abrir a nadie", () => {
    // Pedido textual: «si estoy viendo noviembre, ver el faltante del mes de noviembre». Va
    // ARRIBA de la tabla y no como columna: la fila ya está al límite de ancho y una columna
    // más se esconde tras la barra de arrastre.
    montar();
    expect(screen.getByText("Falta del mes")).toBeInTheDocument();
    expect(screen.getByText("Colocado")).toBeInTheDocument();
  });

  it("la planilla nace cerrada y no pide nada hasta que se abre", () => {
    // Detrás van tantos cálculos de arrastre como vendedores con movimiento (65 en noviembre).
    // Si el panel pidiera al abrir la pantalla, el reporte cargaría eso cada vez sin que nadie
    // lo mire.
    montar();
    expect(screen.getByText(/Si tuviera que pagar comisiones/i)).toBeInTheDocument();
    expect(screen.queryByText("Se pagaría")).not.toBeInTheDocument();
  });

  it("al abrirla dice cuánto se pagaría y con qué regla", () => {
    montar();
    fireEvent.click(screen.getByText(/Si tuviera que pagar comisiones/i));
    expect(screen.getByText("Se pagaría")).toBeInTheDocument();
    expect(screen.getByText("₡3 488 800,00")).toBeInTheDocument();
    // La regla va a la vista: el primer reclamo de un vendedor será «¿por qué este porcentaje?».
    expect(screen.getByText(/el valor de la empresa/)).toBeInTheDocument();
    expect(screen.getByText(/4 cuotas/)).toBeInTheDocument();
  });

  it("deja fuera de la lista a quien no genera comisión, pero lo cuenta", () => {
    // Entró plata de sus ventas y aun así no le toca nada: esas ventas ya agotaron sus cuotas.
    // Una fila en cero por persona convierte la planilla en ruido; no decirlo deja la pregunta.
    montar();
    fireEvent.click(screen.getByText(/Si tuviera que pagar comisiones/i));
    expect(screen.getByText("DANOL GERMAN MUÑOZ HERNANDEZ")).toBeInTheDocument();
    expect(screen.queryByText("ANA SIN COMISION")).not.toBeInTheDocument();
    expect(screen.getByText(/no generan comisión/)).toBeInTheDocument();
  });

  it("el saldo dice que mide HOY, no el período", () => {
    // LO QUE DISPARÓ ESTO: una vendedora con cuota colocada ₡155.100 y saldo ₡159.800 con ₡0
    // recaudado. El saldo salía mayor que lo colocado y parecía un error de cuentas. No lo
    // era: el saldo mide la deuda viva HOY y sus ventas de noviembre ya habían generado la
    // cuota de diciembre. Una columna que mide otro momento tiene que decirlo en el rótulo.
    montar();
    expect(screen.getByText("Saldo hoy")).toBeInTheDocument();
  });

  it("dice cuántas ventas no se cobraron, en monto y en cantidad", () => {
    // Pedido textual: «la diferencia del mes en curso no cobrado, porque eso nos da en monto y
    // número la cantidad de ventas que no se cobran contra lo colocado». Las dos cifras: diez
    // ventas de ₡5.000 sin cobrar y una de ₡50.000 dan el mismo monto y son otra cosa.
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText(/Cómo va lo que colocó/)).toBeInTheDocument();
    expect(screen.getByText("No cobrado")).toBeInTheDocument();
    expect(screen.getByText(/33 ventas sin pagar/)).toBeInTheDocument();
  });

  it("separa lo que todavía no vencía de lo que sí se puede reclamar", () => {
    // Sin esta línea el panel castiga al vendedor por ventas que entraron sobre el cierre: de
    // las 556 de noviembre, solo 101 tenían cuota que pagar ese mes.
    montar();
    fireEvent.click(screen.getByText("ANA"));
    // La frase sale DOS veces a propósito: una para el mes completo, arriba, y otra para la
    // persona que se abrió. Son dos cifras distintas y las dos hacen falta.
    expect(screen.getAllByText(/vencía dentro del período/).length).toBeGreaterThanOrEqual(2);
    expect(screen.getByText(/Reclamable de verdad/)).toBeInTheDocument();
  });

  it("dibuja los tramos de cuotas vacíos también", () => {
    // Que ninguna venta haya llegado a 3 cuotas es justamente lo que hay que ver. Si el tramo
    // desaparece, se lee como «no aplica».
    montar();
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText("Sin pagar todavía")).toBeInTheDocument();
    expect(screen.getByText("3 cuotas")).toBeInTheDocument();
    expect(screen.getByText("4 cuotas o más")).toBeInTheDocument();
  });

  it("explica que colocar no es vender, con todas las letras", () => {
    montar();
    // Es la regla del negocio: si se borra, nadie sabe por qué «Colocados» y «Arrancaron»
    // son dos números distintos.
    expect(screen.getByText(/colocar no es vender/)).toBeInTheDocument();
  });
});

describe("El rótulo del mes", () => {
  it("traduce AAAA-MM a palabras", () => {
    expect(rotuloMes("2026-01")).toBe("enero 2026");
    expect(rotuloMes("2026-09")).toBe("setiembre 2026");
    expect(rotuloMes("2026-12")).toBe("diciembre 2026");
  });

  it("deja pasar lo que no entiende, en vez de inventar un mes", () => {
    expect(rotuloMes("2026-13")).toBe("2026-13");
    expect(rotuloMes("rarito")).toBe("rarito");
  });
});


describe("Abrir un tramo", () => {
  // «Si quiero ver esto más detallado»: el conteo por tramo ya estaba, pero «29 ventas con 3
  // cuotas» no se puede trabajar —no dice a quién llamar ni qué revisar—. La lista sí.

  it("el tramo se abre y lista sus ventas", () => {
    montar(BASE, [], [], COMO_VA_CON_TRAMOS);
    fireEvent.click(screen.getByText("ANA"));

    // Cerrado, el contrato no está.
    expect(screen.queryByText("CO27072")).not.toBeInTheDocument();

    fireEvent.click(screen.getByText("2 cuotas"));
    expect(screen.getByText("CO27072")).toBeInTheDocument();
    expect(screen.getByText("JUAN PÉREZ")).toBeInTheDocument();
  });

  it("vuelve a cerrarse al tocarlo otra vez", () => {
    montar(BASE, [], [], COMO_VA_CON_TRAMOS);
    fireEvent.click(screen.getByText("ANA"));
    fireEvent.click(screen.getByText("2 cuotas"));
    expect(screen.getByText("CO27072")).toBeInTheDocument();
    fireEvent.click(screen.getByText("2 cuotas"));
    expect(screen.queryByText("CO27072")).not.toBeInTheDocument();
  });

  it("marca el tramo que ya es flujo de la empresa", () => {
    // Es el único tramo que no se persigue: esas ventas terminaron de pagarle al vendedor y lo
    // que sigan pagando queda entero para la empresa.
    montar(BASE, [], [], COMO_VA_CON_TRAMOS);
    fireEvent.click(screen.getByText("ANA"));
    expect(screen.getByText("ya son flujo de la empresa")).toBeInTheDocument();
  });

  it("un contrato sin pagos dice «nunca», no una fecha vacía", () => {
    montar(BASE, [], [], COMO_VA_CON_TRAMOS);
    fireEvent.click(screen.getByText("ANA"));
    fireEvent.click(screen.getByText("2 cuotas"));
    expect(screen.getByText("nunca")).toBeInTheDocument();
  });

  it("dice cuántas cuotas lleva cada venta, no solo el tramo", async () => {
    // DENTRO del tramo «4 o más» hay ventas con 4 y ventas con 30. El tramo las junta para
    // contar; la columna las distingue para trabajar.
    const { useVentasDelTramo: hook } = await import("@/features/cxc/hooks");
    vi.mocked(hook).mockReturnValueOnce({
      data: {
        items: [
          { ...VENTAS_DEL_TRAMO[0], cuotas_pagadas: 4 },
          { ...VENTAS_DEL_TRAMO[1], numero: "CO99", cuotas_pagadas: 30 },
        ],
      },
      isPending: false, isError: false, error: null,
    } as unknown as ReturnType<typeof hook>);

    montar(BASE, [], [], COMO_VA_CON_TRAMOS);
    fireEvent.click(screen.getByText("ANA"));
    fireEvent.click(screen.getByText("4 cuotas o más"));
    expect(screen.getByText("30")).toBeInTheDocument();
  });

  it("un tramo vacío lo dice en vez de quedarse en blanco", async () => {
    const { useVentasDelTramo: hook } = await import("@/features/cxc/hooks");
    vi.mocked(hook).mockReturnValueOnce({
      data: { items: [] }, isPending: false, isError: false, error: null,
    } as unknown as ReturnType<typeof hook>);

    montar(BASE, [], [], COMO_VA_CON_TRAMOS);
    fireEvent.click(screen.getByText("ANA"));
    fireEvent.click(screen.getByText("2 cuotas"));
    expect(screen.getByText(/Ninguna venta en/)).toBeInTheDocument();
  });
});
