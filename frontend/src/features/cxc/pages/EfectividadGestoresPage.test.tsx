import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

/**
 * LA PANTALLA DE EFECTIVIDAD, dibujada con datos con la forma exacta del backend.
 *
 * Lo que se cuida aquí no es la red: es que la pantalla NO invente. Un porcentaje vacío tiene
 * que verse vacío (una cartera sin contratos no rinde 0 %, no rinde nada), y el dinero de los
 * contratos sin cuota tiene que aparecer dicho, porque queda fuera de los porcentajes y si se
 * callara el total de la pantalla no cuadraría con el banco.
 */

vi.mock("@/features/cxc/hooks", () => ({ useEfectividadGestores: vi.fn() }));
// El permiso de descarga NO lo tiene nadie por omisión (mig 0147): el doble arranca en false y
// cada prueba que lo necesite lo enciende.
const puedeMock = vi.fn(() => false);
vi.mock("@/features/auth/permisos", () => ({ useTienePermiso: () => puedeMock }));

import { useEfectividadGestores } from "@/features/cxc/hooks";
import { ToastProvider } from "@/components/ui";
import { EfectividadGestoresPage } from "./EfectividadGestoresPage";
import type { ReporteEfectividad } from "@/api/cxc";

const REPORTE: ReporteEfectividad = {
  periodo: "2026-11",
  meses_con_pagos: ["2026-11"],
  items: [
    {
      gestor_id: "g1", gestor: "Tatiana Yescas",
      contratos_cobrables: 1000, meta: "1000000.00",
      contratos_cobrados: 700, cobrado: "900000.00",
      efectividad_monto: "90", efectividad_contratos: "70",
      no_medibles: 0, cobrado_no_medible: "0.00",
    },
    {
      gestor_id: "", gestor: "Sin asignar",
      contratos_cobrables: 0, meta: "0.00",
      contratos_cobrados: 0, cobrado: "0.00",
      efectividad_monto: "", efectividad_contratos: "",
      no_medibles: 2450, cobrado_no_medible: "5800000.00",
    },
  ],
  total: {
    gestor_id: "", gestor: "Toda la cartera",
    contratos_cobrables: 1000, meta: "1000000.00",
    contratos_cobrados: 700, cobrado: "900000.00",
    efectividad_monto: "90", efectividad_contratos: "70",
    no_medibles: 2450, cobrado_no_medible: "5800000.00",
  },
  conciliacion: {
    total_entro: "30442550.00",
    cobros: 5481,
    en_medicion: "900000.00",
    fuera_por_sin_cuota: "5800000.00",
    sin_identificar: "42500.00",
    cobros_sin_identificar: 7,
  },
  universo: {
    total: 3450, cobrables: 1000, no_cobrables: 2450,
    pagaron: 700, no_pagaron: 300, no_cobrables_que_pagaron: 830,
  },
  roll_rate: {
    mejoraron: 37,
    se_mantuvieron: 12053,
    empeoraron: 2314,
    sin_medir: 2211,
    detalle: [
      {
        desde_codigo: "AL_DIA", desde_etiqueta: "Al día", desde_orden: 2,
        hasta_codigo: "PREVENTIVO", hasta_etiqueta: "Preventivo 1-15", hasta_orden: 3,
        contratos: 520, movimiento: "empeoro",
      },
      {
        desde_codigo: "PREVENTIVO", desde_etiqueta: "Preventivo 1-15", desde_orden: 3,
        hasta_codigo: "AL_DIA", hasta_etiqueta: "Al día", hasta_orden: 2,
        contratos: 9, movimiento: "mejoro",
      },
      {
        desde_codigo: "LEGAL", desde_etiqueta: "Legal +180", desde_orden: 8,
        hasta_codigo: "LEGAL", hasta_etiqueta: "Legal +180", hasta_orden: 8,
        contratos: 3876, movimiento: "igual",
      },
    ],
  },
  por_tramo: [
    {
      es_total: true, gestor_id: "", codigo: "AL_DIA", etiqueta: "Al día", orden: 2,
      contratos_cobrables: 600, meta: "600000.00",
      contratos_cobrados: 500, cobrado: "500000.00",
      efectividad_monto: "83.3", efectividad_contratos: "83.3",
    },
    {
      es_total: true, gestor_id: "", codigo: "LEGAL", etiqueta: "Legal +180", orden: 8,
      contratos_cobrables: 400, meta: "400000.00",
      contratos_cobrados: 200, cobrado: "400000.00",
      efectividad_monto: "100", efectividad_contratos: "50",
    },
    {
      es_total: false, gestor_id: "g1", codigo: "AL_DIA", etiqueta: "Al día", orden: 2,
      contratos_cobrables: 600, meta: "600000.00",
      contratos_cobrados: 500, cobrado: "500000.00",
      efectividad_monto: "83.3", efectividad_contratos: "83.3",
    },
  ],
};

function montar(data: ReporteEfectividad = REPORTE) {
  vi.mocked(useEfectividadGestores).mockImplementation((() => ({
    data, isPending: false, isError: false, error: null, refetch: vi.fn(),
  })) as unknown as typeof useEfectividadGestores);
  return render(
    <MemoryRouter>
      <ToastProvider>
        <EfectividadGestoresPage />
      </ToastProvider>
    </MemoryRouter>,
  );
}

/** El <select> de los meses. La pantalla tiene otro —la cartera del desglose por tramo—, así que
 *  se lo busca por sus opciones y no por ser «el primero», que es un accidente del orden. */
function selectorDeMeses(): HTMLSelectElement {
  const todos = screen.getAllByRole("combobox") as HTMLSelectElement[];
  const sel = todos.find((s) => [...s.options].some((o) => /\d{4}/.test(o.textContent ?? "")));
  if (!sel) throw new Error("no encontré el selector de meses");
  return sel;
}

beforeEach(() => {
  vi.clearAllMocks();
  puedeMock.mockReturnValue(false);
});

describe("Efectividad del gestor", () => {
  it("enseña los dos porcentajes del ejemplo de la Jefatura", () => {
    montar();
    // Con coma, como se lee en Costa Rica: el backend manda «90» y la pantalla escribe «90,0 %».
    expect(screen.getAllByText("90,0 %").length).toBeGreaterThan(0);
    expect(screen.getAllByText("70,0 %").length).toBeGreaterThan(0);
  });

  it("una cartera sin contratos no dice 0 %", () => {
    montar();
    // La fila «Sin asignar» viene con porcentaje vacío: tiene que verse como un guion.
    // Se busca en la TABLA: «Sin asignar» es también una opción del selector de cartera.
    const celda = screen.getAllByText("Sin asignar").find((n) => n.closest("td"));
    const fila = celda?.closest("tr");
    expect(fila).not.toBeNull();
    expect(fila?.textContent).not.toMatch(/0\s%/);
    expect(fila?.textContent).toContain("—");
  });

  it("dice cuántos contratos no se pueden medir y cuánto entró por ellos", () => {
    montar();
    const aviso = screen.getByText(/2.450 contratos no se pueden medir/).closest("div");
    expect(aviso).not.toBeNull();
    expect(aviso?.textContent).toMatch(/5\s?800\s?000/);
  });

  it("sin pagos cargados lo dice en vez de enseñar ceros", () => {
    montar({
      ...REPORTE,
      meses_con_pagos: [],
      items: [],
      total: { ...REPORTE.total, cobrado: "0.00", efectividad_monto: "", efectividad_contratos: "", no_medibles: 0 },
    });
    expect(screen.getByText(/Todavía no hay pagos cargados/)).toBeInTheDocument();
  });

  it("el selector ofrece solo los meses que tienen pagos", () => {
    montar();
    // El de los meses, no el de la cartera por tramo: desde que hay dos, hay que nombrarlo.
    const opciones = [...selectorDeMeses().options].map((o) => o.textContent);
    expect(opciones).toHaveLength(1);
    expect(opciones[0]).toMatch(/Noviembre 2026/);
  });
});

/**
 * EL SELECTOR NO PUEDE ROTULAR UN MES QUE NO ES EL MEDIDO (22-dic-2026).
 *
 * Pasó en pantalla: el reporte venía de diciembre (sin pagos) y la lista de opciones solo tenía
 * noviembre, así que el <select> dibujaba «Noviembre 2026» sobre cifras de diciembre. Un 0 % con
 * el nombre del mes equivocado es peor que no mostrar nada.
 */
describe("El mes que se está midiendo", () => {
  it("aparece en el selector aunque no tenga pagos, y se dice que no los tiene", () => {
    montar({
      ...REPORTE,
      periodo: "2026-12",
      meses_con_pagos: ["2026-11"],
      total: { ...REPORTE.total, cobrado: "0.00", contratos_cobrados: 0, efectividad_monto: "0", efectividad_contratos: "0" },
    });
    expect(selectorDeMeses().value).toBe("2026-12");
    expect(screen.getByRole("option", { name: /Diciembre 2026 · sin pagos cargados/ })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: /^Noviembre 2026$/ })).toBeInTheDocument();
  });
});

describe("El detalle para cuadrar contra el Excel", () => {
  it("dice el dinero que entró sin contrato identificado", () => {
    montar();
    // Era la diferencia que no dejaba cuadrar: ₡42.500 en siete cobros que no son de nadie.
    expect(screen.getByText(/sin contrato identificado/i)).toBeInTheDocument();
    expect(screen.getAllByText(/42\s?500,00/).length).toBeGreaterThan(0);
    expect(
      screen.getByTitle(/7 cobros que no se pegaron a ningún contrato/i),
    ).toBeInTheDocument();
  });

  it("las tres líneas de la conciliación suman el total que se muestra", () => {
    montar();
    // No es una comprobación de aritmética del backend: es que la pantalla enseñe LAS CUATRO
    // cifras. Mostrar el total y solo dos sumandos es justo lo que hacía antes.
    for (const monto of [/30\s?442\s?550,00/, /900\s?000,00/, /5\s?800\s?000,00/, /42\s?500,00/]) {
      expect(screen.getAllByText(monto).length).toBeGreaterThan(0);
    }
  });

  it("enseña la cartera completa partida en lo que se mide y lo que no", () => {
    montar();
    expect(screen.getByText(/Los 3\s?450 contratos de la cartera/)).toBeInTheDocument();
    expect(screen.getByText(/1\s?000 se miden/)).toBeInTheDocument();
    expect(screen.getByText(/2\s?450 no se miden/)).toBeInTheDocument();
    // Los que no se miden pero pagaron: la diferencia que más confunde al cuadrar.
    expect(screen.getByText(/830/)).toBeInTheDocument();
  });

  it("muestra el tramo con su efectividad y aclara que es el del inicio del mes", () => {
    montar();
    expect(screen.getByText("En qué tramo se cobró mejor")).toBeInTheDocument();
    expect(screen.getByText("Legal +180")).toBeInTheDocument();
    expect(screen.getByText(/al empezar el mes, no el de hoy/i)).toBeInTheDocument();
  });

  it("sin el permiso no dibuja el botón de descargar", () => {
    puedeMock.mockReturnValue(false);
    montar();
    expect(screen.queryByText(/Descargar la cartera medida/i)).not.toBeInTheDocument();
  });

  it("con el permiso ofrece la descarga y advierte que lleva datos personales", () => {
    puedeMock.mockReturnValue(true);
    montar();
    expect(screen.getByText(/Descargar la cartera medida/i)).toBeInTheDocument();
    expect(screen.getByText(/nombre y cédula de los clientes/i)).toBeInTheDocument();
  });
});

/**
 * UN PORCENTAJE MAYOR AL 100 % NO ES UN ERROR, y la pantalla tiene que decirlo.
 *
 * Visto el 23-dic-2026: una gestora sacó 308,6 % en Crítico 91-180 (ocho contratos con meta de
 * ₡38.400 que dejaron ₡118.500). Es correcto por la definición de la Jefatura —un moroso que se
 * pone al día paga varias cuotas y la meta cuenta una— pero un número que parece imposible sin
 * explicación hace dudar del reporte entero.
 */
describe("Los tramos que pasan del 100 %", () => {
  it("explica por qué puede pasar del 100 % en los tramos de atraso", () => {
    montar();
    expect(screen.getByText(/puede pasar del 100 %/)).toBeInTheDocument();
    expect(screen.getByTitle(/no un error de cálculo/)).toBeInTheDocument();
  });
});

/**
 * EL ROLL RATE responde una pregunta que la efectividad no responde: se puede cobrar mucho y
 * terminar el mes con la cartera peor que como se empezó.
 */
describe("Cómo se movió la cartera", () => {
  it("enseña los tres movimientos del mes", () => {
    montar();
    expect(screen.getByText("Cómo se movió la cartera en el mes")).toBeInTheDocument();
    expect(screen.getByText("37")).toBeInTheDocument();
    expect(screen.getByText(/2\s?314/)).toBeInTheDocument();
    expect(screen.getByText(/12\s?053/)).toBeInTheDocument();
  });

  it("los contratos sin cuotas no se cuentan como estables", () => {
    montar();
    // Darlos por estables sería inventar estabilidad: se dicen aparte y con su razón.
    expect(screen.getByText(/2\s?211 contratos no entran/)).toBeInTheDocument();
    expect(screen.getByTitle(/darlos por estables sería inventar estabilidad/)).toBeInTheDocument();
  });

  it("destaca por dónde se está cayendo la cartera", () => {
    montar();
    // El rótulo es su propio <div>: el panel es el padre, donde está la lista.
    const deterioros = screen.getByText("Los deterioros más grandes").parentElement;
    expect(deterioros?.textContent).toContain("520");
    // El que mejoró NO va en esa lista, aunque también sea un movimiento.
    expect(deterioros?.textContent).not.toContain("9");
  });
});

/**
 * LAS BARRAS DE LA DERECHA.
 *
 * El ancho sobrante de cada tabla se lo lleva una barra en vez de quedar en blanco (23-dic-2026,
 * el mismo tratamiento que la parrilla de Gestores). Una barra promete una proporción, así que
 * hay dos formas de que mienta y las dos se fijan aquí.
 */
describe("Las barras que comparan", () => {
  it("se comparan ENTRE carteras, no cada una consigo misma", () => {
    const base = {
      contratos_cobrables: 1000, meta: "1000000.00",
      contratos_cobrados: 700, efectividad_monto: "90", efectividad_contratos: "70",
      no_medibles: 0, cobrado_no_medible: "0.00",
    };
    montar({
      ...REPORTE,
      items: [
        { ...base, gestor_id: "g1", gestor: "Tatiana Yescas", cobrado: "900000.00" },
        { ...base, gestor_id: "g2", gestor: "Morosidad", cobrado: "225000.00" },
      ],
    });
    // Si cada barra se midiera contra sí misma, las dos llegarían al final y no dirían nada.
    const barras = [...document.querySelectorAll('td [title*="que trajo la cartera"]')];
    expect(barras.length).toBe(2);
    const anchos = barras.map((b) => parseFloat((b as HTMLElement).style.width));
    expect(Math.max(...anchos)).toBe(100);
    // La cuarta parte del dinero es la cuarta parte de la barra.
    expect(Math.min(...anchos)).toBeCloseTo(25, 0);
  });

  it("una cartera que no cobró nada no dibuja barra", () => {
    montar();
    // El mínimo del 0,4 % existe para que un monto chico no desaparezca; sobre un cero pintaría
    // una barra donde no entró plata, que es justo lo contrario de lo que la barra promete.
    const fila = screen.getAllByText("Sin asignar").find((n) => n.closest("tr"))?.closest("tr");
    expect(fila).toBeTruthy();
    expect(fila?.querySelector('[title*="que trajo la cartera"]')).toBeNull();
  });

  it("un sumando diminuto de la conciliación sí deja su hilo visible", () => {
    montar();
    // ₡42.500 contra ₡30,4 M es el 0,1 %: sin un mínimo no se vería, y es justo el dinero que
    // no dejaba cuadrar contra el Excel de la Jefatura.
    const hilo = document.querySelector('[title*="% de lo que entró"]') as HTMLElement | null;
    expect(hilo).not.toBeNull();
  });
});
