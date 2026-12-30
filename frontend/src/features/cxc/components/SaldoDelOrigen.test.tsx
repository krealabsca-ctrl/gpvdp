import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";

/**
 * DE DÓNDE SALE ESTO (Jefatura de Cobros, 22-dic-2026). Revisando Coopeprofa, el contrato CO17616
 * mostraba ₡85.000 y el archivo del origen decía ₡96.000. Para enterarse había que abrir el
 * contrato uno por uno: el saldo del origen ya se guardaba, pero la lista no lo enseñaba.
 *
 * Lo que se prueba aquí es que los dos números se vean JUNTOS y que la diferencia se note sin
 * gritar: no es una falla del sistema, es que el origen arma su saldo con otra regla.
 */

import { SaldoDelOrigen } from "./SaldoDelOrigen";

describe("El saldo del origen, al lado del calculado", () => {
  it("enseña el del origen cuando no coincide con el calculado", () => {
    // El caso real: 17 cuotas de ₡5.000 contra los ₡96.000 del archivo.
    render(<SaldoDelOrigen saldoOrigen="96000" saldo="85000" />);
    expect(screen.getByText(/96\s?000/)).toBeInTheDocument();
  });

  it("la diferencia se SEÑALA, no se pinta como error", () => {
    const { container } = render(<SaldoDelOrigen saldoOrigen="96000" saldo="85000" />);
    const linea = container.querySelector("span");
    // Rojo es «algo está mal». Aquí lo que pasa es que hay dos reglas distintas, y eso se mira.
    expect(linea?.className).not.toContain("text-negativo");
    expect(linea?.className).toContain("text-accent");
    expect(linea?.getAttribute("title")).toContain("no se arman igual");
  });

  it("cuando cuadra, no llama la atención", () => {
    const { container } = render(<SaldoDelOrigen saldoOrigen="85000" saldo="85000" />);
    const linea = container.querySelector("span");
    expect(linea?.className).toContain("text-content-muted");
    expect(linea?.getAttribute("title")).toContain("Coincide");
  });

  it("un colón de diferencia es redondeo, no desacuerdo", () => {
    const { container } = render(<SaldoDelOrigen saldoOrigen="85000.40" saldo="85000" />);
    expect(container.querySelector("span")?.className).toContain("text-content-muted");
  });

  it("sin dato del origen no dibuja una línea vacía", () => {
    const { container } = render(<SaldoDelOrigen saldoOrigen={null} saldo="85000" />);
    expect(container.innerHTML).toBe("");
  });

  it("un contrato que el origen da por saldado también se ve", () => {
    // Que el origen diga ₡0 y este sistema ₡85.000 es justo lo que hay que poder mirar.
    render(<SaldoDelOrigen saldoOrigen="0" saldo="85000" />);
    expect(screen.getByText(/origen/)).toBeInTheDocument();
  });
});
