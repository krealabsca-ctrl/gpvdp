/**
 * Lo que se prueba acá NO es el dibujo —eso lo hace recharts— sino lo que el gráfico DICE en
 * palabras: la frase de la brecha y la leyenda, que son las dos cosas que alguien lee y se
 * lleva a una junta. El reparto de la senda tiene sus propias pruebas en `sendaDelAnio.test.ts`.
 */

import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { CierreDelAnioChart } from "./CierreDelAnioChart";
import type { EscenarioOutlook, MesDelAnio } from "@/api/bancos";

function mes(p: Partial<MesDelAnio> & { periodo: string; estado: MesDelAnio["estado"] }): MesDelAnio {
  return { ingreso_real: "0.00", gasto_real: "0.00", ingreso_meta: "0.00", gasto_meta: "0.00", ...p };
}

function esc(resultado: string, calculable = true): EscenarioOutlook {
  return { nombre: "PLAN", ingreso: "0", gasto: "0", resultado, base: "", calculable };
}

const CON_FUTUROS: MesDelAnio[] = [
  mes({ periodo: "2026-01", estado: "CERRADO", ingreso_real: "1000.00", gasto_real: "400.00" }),
  mes({ periodo: "2026-02", estado: "EN_CURSO", ingreso_real: "500.00", gasto_real: "200.00", ingreso_proyectado: "1000.00", gasto_proyectado: "400.00" }),
  ...["03", "04"].map((m) => mes({ periodo: `2026-${m}`, estado: "FUTURO", ingreso_meta: "2000.00", gasto_meta: "500.00" })),
];

const TODO_CERRADO: MesDelAnio[] = ["01", "02", "03", "04"].map((m) =>
  mes({ periodo: `2026-${m}`, estado: "CERRADO", ingreso_real: "1000.00", gasto_real: "400.00" }),
);

describe("CierreDelAnioChart", () => {
  it("pone la brecha en palabras y dice de qué lado está", () => {
    render(<CierreDelAnioChart meses={CON_FUTUROS} plan={esc("10000.00")} ritmo={esc("5400.00")} />);
    expect(screen.getByText(/Entre un escenario y otro hay/)).toBeInTheDocument();
    expect(screen.getByText(/el plan promete más de lo que da el ritmo actual/)).toBeInTheDocument();
  });

  it("cuando el ritmo va por encima del plan lo dice al revés", () => {
    render(<CierreDelAnioChart meses={CON_FUTUROS} plan={esc("5400.00")} ritmo={esc("10000.00")} />);
    expect(screen.getByText(/el ritmo actual va por encima de lo planeado/)).toBeInTheDocument();
  });

  it("SIN MESES POR VENIR NO ANUNCIA LA BRECHA NI LAS SENDAS", () => {
    // En diciembre los dos escenarios valen lo mismo que lo real. La leyenda nombraría tres
    // líneas donde se ve una sola, y «hay ₡0,00 entre un escenario y otro» se lee como un dato.
    render(<CierreDelAnioChart meses={TODO_CERRADO} plan={esc("7200.00")} ritmo={esc("7200.00")} />);
    expect(screen.queryByText(/Entre un escenario y otro/)).not.toBeInTheDocument();
    expect(screen.queryByText("Si se cumple el plan")).not.toBeInTheDocument();
    expect(screen.queryByText("Si seguimos como vamos")).not.toBeInTheDocument();
    expect(screen.getByText("Lo que va")).toBeInTheDocument();
  });

  it("un escenario que no se puede calcular no sale en la leyenda", () => {
    render(<CierreDelAnioChart meses={CON_FUTUROS} plan={esc("0", false)} ritmo={esc("5400.00")} />);
    expect(screen.queryByText("Si se cumple el plan")).not.toBeInTheDocument();
    expect(screen.getByText("Si seguimos como vamos")).toBeInTheDocument();
    // Sin los dos destinos no hay brecha que anunciar.
    expect(screen.queryByText(/Entre un escenario y otro/)).not.toBeInTheDocument();
  });
});
