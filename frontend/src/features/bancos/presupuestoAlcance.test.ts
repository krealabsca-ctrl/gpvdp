import { describe, expect, it } from "vitest";

import { avisoDeGuardado, rangoDelAlcance } from "@/features/bancos/presupuestoAlcance";

/**
 * Lo que se defiende acá es que una declaración de presupuesto no escriba sobre meses que nadie
 * eligió. El error no se ve en pantalla —dice «guardado» igual— y aparece meses después como un
 * presupuesto que cubre un rango distinto del que se creyó declarar.
 */
describe("rangoDelAlcance", () => {
  it("el año se abre de enero a diciembre", () => {
    expect(rangoDelAlcance("ANIO", "2027", "", "")).toEqual({
      desde: "2027-01",
      hasta: "2027-12",
    });
  });

  it("un año futuro es válido: el presupuesto se declara hacia adelante", () => {
    // Es justamente lo que PeriodoSelector no permite, porque ese sirve para consultar lo cargado.
    expect(rangoDelAlcance("ANIO", "2030", "", "")).toEqual({
      desde: "2030-01",
      hasta: "2030-12",
    });
  });

  it("un año a medio escribir no produce rango", () => {
    // Sin esto, «26» daría «0026-01» a «0026-12» y el servidor lo aceptaría sin chistar.
    for (const malo of ["", "2", "26", "202", "20277", "dos mil", "2027-01"]) {
      expect(rangoDelAlcance("ANIO", malo, "", "")).toBeNull();
    }
  });

  it("el año ignora los espacios de los costados", () => {
    expect(rangoDelAlcance("ANIO", " 2027 ", "", "")).toEqual({
      desde: "2027-01",
      hasta: "2027-12",
    });
  });

  it("un solo mes se declara contra sí mismo", () => {
    expect(rangoDelAlcance("MES", "", "2027-03", "2027-09")).toEqual({
      desde: "2027-03",
      hasta: "2027-03",
    });
  });

  it("en «un solo mes» el campo «hasta» no se cuela", () => {
    // Es el campo que queda con un valor viejo al cambiar de alcance: si se usara, se escribirían
    // siete meses cuando la persona pidió uno.
    const r = rangoDelAlcance("MES", "", "2027-03", "2027-09");
    expect(r?.hasta).toBe("2027-03");
  });

  it("el rango toma las dos puntas", () => {
    expect(rangoDelAlcance("RANGO", "", "2027-01", "2027-06")).toEqual({
      desde: "2027-01",
      hasta: "2027-06",
    });
  });

  it("el rango al revés NO se corrige solo", () => {
    // Darlo vuelta en silencio escribiría doce meses que nadie pidió. Se manda tal cual y el
    // servidor contesta qué está mal.
    expect(rangoDelAlcance("RANGO", "", "2027-12", "2027-01")).toEqual({
      desde: "2027-12",
      hasta: "2027-01",
    });
  });

  it("un período mal formado no produce rango", () => {
    for (const malo of ["", "2027", "2027-13", "2027-00", "2027-1", "marzo"]) {
      expect(rangoDelAlcance("MES", "", malo, "")).toBeNull();
      expect(rangoDelAlcance("RANGO", "", "2027-01", malo)).toBeNull();
    }
  });
});

describe("avisoDeGuardado", () => {
  it("sin nada pisado no menciona reemplazos", () => {
    const aviso = avisoDeGuardado(12, 0);
    expect(aviso).toContain("12");
    expect(aviso).not.toMatch(/reemplaz/i);
  });

  it("lo que se pisó se dice, con cuántos", () => {
    const aviso = avisoDeGuardado(12, 3);
    expect(aviso).toContain("12");
    expect(aviso).toMatch(/reemplaz/i);
    expect(aviso).toContain("3");
  });

  it("un mes solo también se informa", () => {
    expect(avisoDeGuardado(1, 1)).toMatch(/1 mes/);
  });
});
