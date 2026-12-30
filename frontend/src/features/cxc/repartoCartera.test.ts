import { describe, expect, it } from "vitest";
import { aQuienSeLeQuita, textoDelBoton } from "./repartoCartera";

describe("A quién se le quita la cartera", () => {
  it("con el filtro puesto en una persona, la nombra", () => {
    const r = aQuienSeLeQuita({ marcados: 0, conGestor: 9659, nombreDelFiltro: "Tatiana Yescas" });
    expect(r).toEqual({ cuantos: 9659, nombre: "Tatiana Yescas", esReasignar: true });
  });

  it("sin filtro de persona da el número, no un nombre inventado", () => {
    const r = aQuienSeLeQuita({ marcados: 0, conGestor: 300 });
    expect(r.cuantos).toBe(300);
    expect(r.nombre).toBe("");
    expect(r.esReasignar).toBe(true);
  });

  it("si nadie tiene dueño, no hay nada que advertir", () => {
    expect(aQuienSeLeQuita({ marcados: 0, conGestor: 0 }).esReasignar).toBe(false);
  });

  it("con contratos marcados a mano calla: el resumen mide el filtro, no la selección", () => {
    // Decir «4.311 ya tienen gestor» cuando el usuario marcó 2 sería un número que no
    // corresponde a lo que el botón va a mover.
    const r = aQuienSeLeQuita({ marcados: 2, conGestor: 4311, nombreDelFiltro: "Tatiana Yescas" });
    expect(r.cuantos).toBe(0);
    expect(r.esReasignar).toBe(false);
  });
});

describe("El texto del botón", () => {
  it("dice REASIGNAR cuando lo que se mueve ya es de alguien", () => {
    expect(textoDelBoton({ mutando: false, confirmando: false, marcados: 0, total: 9659, esReasignar: true }))
      .toBe("Reasignar 9\u00a0659 contratos");
  });

  it("dice ASIGNAR cuando los contratos no tienen dueño", () => {
    expect(textoDelBoton({ mutando: false, confirmando: false, marcados: 0, total: 4745, esReasignar: false }))
      .toBe("Asignar 4\u00a0745 contratos");
  });

  it("concuerda en singular", () => {
    expect(textoDelBoton({ mutando: false, confirmando: false, marcados: 1, total: 50, esReasignar: true }))
      .toBe("Reasignar 1 marcado");
    expect(textoDelBoton({ mutando: false, confirmando: false, marcados: 0, total: 1, esReasignar: false }))
      .toBe("Asignar 1 contrato");
  });

  it("al confirmar un lote grande repite el número, que es lo que se confirma", () => {
    expect(textoDelBoton({ mutando: false, confirmando: true, marcados: 0, total: 9659, esReasignar: true }))
      .toBe("Sí, pasarle los 9\u00a0659");
  });

  it("mientras trabaja lo dice con el mismo verbo", () => {
    expect(textoDelBoton({ mutando: true, confirmando: false, marcados: 0, total: 9659, esReasignar: true }))
      .toBe("Reasignando…");
  });
});
