import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

/**
 * Costo de planilla — la tabla «lo que cuesta» tiene que caber (26-nov-2026).
 *
 * Con nueve columnas la fila se desbordaba y «Por ₡100» quedaba fuera de la primera vista, que es
 * justo la columna que la tarjeta declara comparable: la única que no se puede perder de vista.
 * Se doblaron dos columnas dentro de celdas que ya tenían sublínea.
 *
 * LO QUE ESTAS PRUEBAS PROTEGEN NO ES EL ANCHO, ES QUE NO SE HAYA PERDIDO NADA. Doblar una columna
 * y borrarla se ven igual en una captura de pantalla; acá se separan. El departamento y el salario
 * base siguen en la fila, y «Por ₡100» va antes de «Promedio/mes», que fue el cambio.
 */

vi.mock("@/features/rrhh/hooks", () => ({
  useCostoPlanilla: vi.fn(),
}));

import { useCostoPlanilla } from "@/features/rrhh/hooks";
import { CostoPlanillaPage } from "@/features/rrhh/pages/CostoPlanillaPage";
import type { EstudioCostoPlanilla, EstudioMontos, EstudioPersona } from "@/api/rrhh";

const montos: EstudioMontos = {
  bruto: "5400000.00",
  base_ccss: "5400000.00",
  patronal: "1448820.00",
  provisiones: "1035000.00",
  prov_aguinaldo: "450000.00",
  prov_vacaciones: "225000.00",
  prov_cesantia: "360000.00",
  costo_total: "7883820.00",
  ccss_obrero: "592380.00",
  renta: "0.00",
  neto: "4807620.00",
  costo_por_100: "145.99",
  promedio_mensual: "656985.00",
};

function persona(p: Partial<EstudioPersona> = {}): EstudioPersona {
  return {
    ...montos,
    empleado_id: "emp-1",
    nombre: "Richard Jesús Vargas Montoya",
    identificacion: "604500210",
    departamento: "Administración",
    puesto: "Asistente",
    salario_base: "450000.00",
    derechos: {
      aguinaldo_provisionado: "450000.00",
      cesantia_provisionada: "360000.00",
      vacaciones_dias_acumulados: "12.00",
      vacaciones_dias_disfrutados: "0.00",
      vacaciones_dias_pendientes: "12.00",
      aporte_pension: "500000.00",
      aporte_fcl: "81000.00",
      identificado: true,
    },
    ...p,
  };
}

function estudio(): EstudioCostoPlanilla {
  return {
    desde: "2025-12",
    hasta: "2026-11",
    meses: 12,
    total: { ...montos, personas: 1 },
    cargas: [{ lado: "PATRONAL", nombre: "SEM Patronal", monto: "500000.00", pct_del_bruto: "9.25" }],
    departamentos: [
      { ...montos, departamento: "Administración", personas: 1, pct_del_costo: "100.00" },
    ],
    personas: [persona()],
  };
}

function montar() {
  vi.mocked(useCostoPlanilla).mockReturnValue({
    data: estudio(),
    isLoading: false,
    isError: false,
    error: null,
  } as unknown as ReturnType<typeof useCostoPlanilla>);

  render(
    <MemoryRouter>
      <CostoPlanillaPage />
    </MemoryRouter>,
  );
}

/** La tabla «lo que cuesta» es la primera de las dos de persona; se la ubica por su encabezado. */
function tablaDeCosto(): HTMLTableElement {
  const encabezado = screen.getByRole("columnheader", { name: "Por ₡100" });
  return encabezado.closest("table") as HTMLTableElement;
}

beforeEach(() => vi.clearAllMocks());

describe("Costo de planilla — la tabla de costo por persona", () => {
  // Doblar una columna no puede ser borrarla: el departamento salió de su columna y tiene que
  // seguir leyéndose en la fila de la persona.
  it("el departamento sigue en la fila aunque ya no tenga columna propia", () => {
    montar();
    const tabla = tablaDeCosto();

    expect(
      within(tabla).queryByRole("columnheader", { name: "Departamento" }),
    ).not.toBeInTheDocument();
    expect(
      within(tabla).getByText(/Administración · Asistente · 604500210/),
    ).toBeInTheDocument();
  });

  // El salario base es lo PACTADO hoy, no una suma del rango. Si se perdiera, la tabla dejaría de
  // decir sobre qué sueldo se está calculando todo lo demás.
  it("el salario base sigue en la fila, rotulado como base", () => {
    montar();
    const tabla = tablaDeCosto();

    expect(
      within(tabla).queryByRole("columnheader", { name: "Salario base" }),
    ).not.toBeInTheDocument();
    // Se comparan los DÍGITOS y no el texto formateado: el símbolo y el separador de miles los
    // pone Intl con los datos de locale de donde corra la prueba (el contenedor separa con espacio
    // fino, el navegador con punto) y esta prueba es sobre el dato, no sobre la tipografía.
    const base = within(tabla).getByText(/^base /).textContent ?? "";
    expect(base.replace(/\D/g, "")).toBe("45000000");
  });

  // LA PRUEBA DEL CAMBIO. «Por ₡100» es la columna comparable entre personas; iba de última y se
  // salía de la vista. Tiene que quedar pegada al costo total, antes del promedio.
  it("«Por ₡100» va pegada al costo total y antes de «Promedio/mes»", () => {
    montar();
    const tabla = tablaDeCosto();

    const titulos = within(tabla)
      .getAllByRole("columnheader")
      .map((th) => th.textContent?.trim());

    expect(titulos).toEqual([
      "Persona",
      "Devengado",
      "Patronal",
      "Provisiones",
      "Costo total",
      "Por ₡100",
      "Promedio/mes",
    ]);
  });
});
