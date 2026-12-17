import { describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";

/**
 * La matriz, dibujada.
 *
 * `matrizPresupuesto.test.ts` ya prueba los números. Acá se prueba lo que solo falla al dibujar:
 * que el HUECO SE VEA. Una celda en blanco se lee como un error de la pantalla —«no cargó»— y no
 * como lo que es: un mes que nadie presupuestó. Y es el dato por el que existe esta vista.
 */

import { MatrizPresupuesto } from "@/features/bancos/components/MatrizPresupuesto";
import type { PresupuestoLinea } from "@/api/bancos";

const AREAS = [
  { id: "d-ope", nombre: "Operaciones" },
  { id: "d-mer", nombre: "Mercadeo" },
];

function linea(p: Partial<PresupuestoLinea> & { periodo: string; monto: string }): PresupuestoLinea {
  return {
    departamento_id: "d-ope",
    departamento: "Operaciones",
    nota: "",
    clasificacion_id: "",
    clasificacion: "",
    concepto: "",
    ...p,
  };
}

/** La fila de la tabla cuyo primer campo contiene ese texto. */
function fila(texto: string): HTMLElement {
  const f = screen.getByText(texto).closest("tr");
  if (!f) throw new Error(`«${texto}» no está en una fila`);
  return f;
}

describe("la matriz dibujada", () => {
  it("dibuja el hueco en vez de dejar la celda en blanco", () => {
    render(
      <MatrizPresupuesto
        lineas={[linea({ periodo: "2026-01", monto: "1000000.00" })]}
        desde="2026-01"
        hasta="2026-03"
        areas={AREAS}
      />,
    );
    const ope = fila("Operaciones");
    const celdas = within(ope).getAllByRole("cell");
    // Área · enero · febrero · marzo · total
    expect(celdas).toHaveLength(5);
    expect(celdas[1]).toHaveTextContent("1 000 000");
    expect(celdas[2]?.textContent).toBe("–");
    expect(celdas[3]?.textContent).toBe("–");
  });

  it("el hueco dice de qué mes es, para quien no puede contar columnas", () => {
    render(
      <MatrizPresupuesto
        lineas={[linea({ periodo: "2026-01", monto: "1000000.00" })]}
        desde="2026-01"
        hasta="2026-02"
        areas={AREAS}
      />,
    );
    expect(screen.getAllByTitle("Sin presupuesto en Febrero 2026").length).toBeGreaterThan(0);
  });

  it("marca el área que no tiene nada cargado", () => {
    render(
      <MatrizPresupuesto
        lineas={[linea({ periodo: "2026-01", monto: "1000000.00" })]}
        desde="2026-01"
        hasta="2026-01"
        areas={AREAS}
      />,
    );
    expect(within(fila("Mercadeo")).getByText("sin presupuesto")).toBeInTheDocument();
    expect(screen.getByText("1 de 2 áreas con presupuesto")).toBeInTheDocument();
  });

  it("avisa cuando un área tiene el año a medias", () => {
    render(
      <MatrizPresupuesto
        lineas={[linea({ periodo: "2026-01", monto: "1000000.00" })]}
        desde="2026-01"
        hasta="2026-03"
        areas={AREAS}
      />,
    );
    expect(screen.getByText("1 área con el año a medias")).toBeInTheDocument();
    expect(screen.getByText("2 meses sin nada cargado")).toBeInTheDocument();
  });

  it("el total del rango no suma dos veces el desglose por partida", () => {
    render(
      <MatrizPresupuesto
        lineas={[
          linea({ periodo: "2026-01", monto: "1000000.00" }),
          linea({
            periodo: "2026-01",
            monto: "400000.00",
            clasificacion_id: "c1",
            clasificacion: "Combustible",
          }),
        ]}
        desde="2026-01"
        hasta="2026-01"
        areas={AREAS}
      />,
    );
    const total = fila("Total del rango");
    const celdas = within(total).getAllByRole("cell");
    // El mes y el total del rango: el millón del área, no el millón cuatrocientos.
    expect(celdas[1]).toHaveTextContent("1 000 000");
    expect(celdas[2]).toHaveTextContent("1 000 000");
    // Y la partida conserva su fila con su propio monto.
    expect(within(fila("Combustible")).getAllByRole("cell")[1]).toHaveTextContent("400 000");
  });

  it("un rango al revés lo dice en vez de dibujar una tabla sin columnas", () => {
    render(
      <MatrizPresupuesto lineas={[]} desde="2026-06" hasta="2026-01" areas={AREAS} />,
    );
    expect(screen.getByText(/mes inicial es posterior al final/)).toBeInTheDocument();
  });
});
