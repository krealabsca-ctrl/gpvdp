import { describe, expect, it } from "vitest";

import { cortesSugeridos, esQuincenal, finDeMes } from "./cortesDeComision";

describe("Los cortes en que se paga comisión", () => {
  it("una empresa que paga dos veces al mes ofrece quincenas", () => {
    // «En la coope se paga los 8 y 22»: el mes no sirve como unidad.
    expect(esQuincenal("8,22")).toBe(true);
    expect(esQuincenal("")).toBe(false);
    expect(esQuincenal(undefined)).toBe(false);
    // Un solo día de pago sigue siendo mensual: se paga una vez, aunque sea el día 8.
    expect(esQuincenal("8")).toBe(false);
  });

  it("la quincena parte el mes en 1-15 y 16-fin", () => {
    const cortes = cortesSugeridos(new Date(2026, 11, 28), true);
    expect(cortes[0]).toMatchObject({ desde: "2026-12-16", hasta: "2026-12-31" });
    expect(cortes[1]).toMatchObject({ desde: "2026-12-01", hasta: "2026-12-15" });
  });

  it("el corte mensual llega hasta el último día, no al 30 fijo", () => {
    // Febrero de un año bisiesto tiene 29: cortar en 28 dejaría un día de cobros sin pagar.
    expect(finDeMes(2028, 2)).toBe(29);
    expect(finDeMes(2026, 2)).toBe(28);
    const cortes = cortesSugeridos(new Date(2028, 1, 10), false);
    expect(cortes[0]).toMatchObject({ desde: "2028-02-01", hasta: "2028-02-29" });
  });

  it("al cruzar enero retrocede de año", () => {
    const cortes = cortesSugeridos(new Date(2027, 0, 15), false);
    expect(cortes.map((c) => c.desde)).toEqual(["2027-01-01", "2026-12-01", "2026-11-01"]);
  });

  it("ofrece tres meses y no más", () => {
    // Más atrás ya no se arma una planilla: se revisa historia, y para eso están las fechas.
    expect(cortesSugeridos(new Date(2026, 11, 28), false)).toHaveLength(3);
    expect(cortesSugeridos(new Date(2026, 11, 28), true)).toHaveLength(6);
  });
});
