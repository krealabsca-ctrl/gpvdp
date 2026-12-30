import { describe, expect, it } from "vitest";
import { esQuincenal, montoPorCobro } from "./cuotaQuincenal";

/**
 * «Son dos cobros al mes, pero la cuota viene mensual, esa es la diferencia» (Jefatura de
 * Cobros, 22-dic-2026). Antes de esto, CO15319 mostraba «₡20.000 · Quincenal» y el sistema le
 * cobraba ₡20.000 DOS veces al mes: ₡880.000 de deuda donde el origen decía ₡430.000.
 */
describe("Lo que lleva cada cobro", () => {
  it("un quincenal cobra la mitad de la cuota mensual", () => {
    expect(montoPorCobro("20000", "Quincenal")).toBe("10000.00");
  });

  it("todo lo demás cobra la cuota entera", () => {
    expect(montoPorCobro("20000", "Mensual")).toBe("20000");
    expect(montoPorCobro("20000", "Trimestral")).toBe("20000");
    expect(montoPorCobro("20000", null)).toBe("20000");
  });

  it("una cuota que no se parte en dos limpio se redondea a céntimos", () => {
    expect(montoPorCobro("5901", "Quincenal")).toBe("2950.50");
  });

  it("reconoce la modalidad sin pelearse con mayúsculas ni espacios", () => {
    expect(esQuincenal("QUINCENAL")).toBe(true);
    expect(esQuincenal(" quincenal ")).toBe(true);
    expect(esQuincenal("Mensual")).toBe(false);
    expect(esQuincenal(null)).toBe(false);
    expect(esQuincenal("")).toBe(false);
  });
});
