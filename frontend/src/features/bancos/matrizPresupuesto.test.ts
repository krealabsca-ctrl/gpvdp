import { describe, expect, it } from "vitest";

/**
 * La matriz del presupuesto.
 *
 * Lo que se prueba acá es que la matriz MUESTRE LO QUE FALTA. En la lista vertical un área sin
 * presupuesto no aparece y un mes sin monto tampoco: el hueco es invisible porque es un hueco, y
 * por eso «37 de 40 áreas sin presupuesto» era un dato que había que ir a buscar a la base en vez
 * de verlo en la pantalla donde se carga.
 *
 * Y que no cuente el mismo dinero dos veces: el total del departamento y el desglose de sus
 * partidas son dos vistas del mismo monto, no dos montos.
 */

import {
  MAX_COLUMNAS_MATRIZ,
  armarMatriz,
  mesesDelRango,
  montoDeCelda,
} from "@/features/bancos/matrizPresupuesto";
import type { PresupuestoLinea } from "@/api/bancos";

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

const AREAS = [
  { id: "d-ope", nombre: "Operaciones" },
  { id: "d-mer", nombre: "Mercadeo" },
  { id: "d-log", nombre: "Logística" },
];

describe("los meses del rango", () => {
  it("incluye las dos puntas", () => {
    expect(mesesDelRango("2026-01", "2026-03")).toEqual(["2026-01", "2026-02", "2026-03"]);
  });

  it("cruza el fin de año", () => {
    expect(mesesDelRango("2026-11", "2027-02")).toEqual([
      "2026-11",
      "2026-12",
      "2027-01",
      "2027-02",
    ]);
  });

  it("no arma en memoria una matriz de diez años", () => {
    // El rango lo escribe la persona: nada le impide pedir ciento veinte columnas.
    expect(mesesDelRango("2020-01", "2030-12").length).toBeLessThanOrEqual(
      MAX_COLUMNAS_MATRIZ + 1,
    );
  });

  it("un rango al revés no inventa meses", () => {
    expect(mesesDelRango("2026-06", "2026-01")).toEqual([]);
  });
});

describe("la matriz", () => {
  it("muestra las áreas que NO tienen presupuesto: eso es lo que la lista escondía", () => {
    const m = armarMatriz([linea({ periodo: "2026-01", monto: "1000000.00" })], "2026-01", "2026-03", AREAS);

    expect(m.filas).toHaveLength(3); // las tres del catálogo, no solo la que tiene monto
    expect(m.areasSinNada).toBe(2);
    const log = m.filas.find((f) => f.departamento === "Logística");
    expect(log?.montos).toEqual(["", "", ""]);
    expect(log?.mesesConMonto).toBe(0);
  });

  it("muestra los meses que nadie presupuestó", () => {
    const m = armarMatriz(
      [
        linea({ periodo: "2026-01", monto: "1000000.00" }),
        linea({ periodo: "2026-03", monto: "1000000.00" }),
      ],
      "2026-01",
      "2026-03",
      AREAS,
    );
    expect(m.mesesSinNada).toBe(1); // febrero, que en una lista simplemente no existiría
    expect(m.totalPorMes).toEqual(["1000000.00", "0.00", "1000000.00"]);
  });

  it("separa «no tiene nada» de «lo tiene a medias»", () => {
    // Un área presupuestada en enero y no en los otros dos meses es el caso que nadie busca: ni
    // sale en la lista de pendientes ni se nota entre las que sí tienen.
    const m = armarMatriz([linea({ periodo: "2026-01", monto: "500000.00" })], "2026-01", "2026-03", AREAS);
    expect(m.areasAMedias).toBe(1);
    expect(m.areasSinNada).toBe(2);
  });

  it("no cuenta dos veces el dinero de un desglose por partida", () => {
    const m = armarMatriz(
      [
        linea({ periodo: "2026-01", monto: "1000000.00" }),
        linea({
          periodo: "2026-01",
          monto: "400000.00",
          clasificacion_id: "c-comb",
          clasificacion: "Combustible",
          concepto: "Gastos",
        }),
      ],
      "2026-01",
      "2026-01",
      AREAS,
    );
    // El total del mes es el del departamento, no el del departamento MÁS su partida.
    expect(m.totalPorMes).toEqual(["1000000.00"]);
    expect(m.total).toBe("1000000.00");
    // Pero la partida tiene su propia fila, con su monto.
    const partida = m.filas.find((f) => f.clasificacionId === "c-comb");
    expect(partida?.montos).toEqual(["400000.00"]);
  });

  it("pone cada partida debajo del total de su área", () => {
    const m = armarMatriz(
      [
        linea({ periodo: "2026-01", monto: "1000000.00" }),
        linea({
          periodo: "2026-01",
          monto: "400000.00",
          clasificacion_id: "c-z",
          clasificacion: "Zapatos",
        }),
        linea({
          periodo: "2026-01",
          monto: "200000.00",
          clasificacion_id: "c-a",
          clasificacion: "Aceite",
        }),
      ],
      "2026-01",
      "2026-01",
      AREAS,
    );
    const ope = m.filas.filter((f) => f.departamento === "Operaciones");
    expect(ope.map((f) => f.clasificacion)).toEqual(["", "Aceite", "Zapatos"]);
  });

  it("suma el año sin arrastre de punto flotante", () => {
    // 0,1 + 0,2 en coma flotante da 0,30000000000000004; doce meses lo acumulan doce veces.
    const m = armarMatriz(
      [
        linea({ periodo: "2026-01", monto: "0.10" }),
        linea({ periodo: "2026-02", monto: "0.20" }),
      ],
      "2026-01",
      "2026-02",
      AREAS,
    );
    expect(m.filas.find((f) => f.departamento === "Operaciones")?.total).toBe("0.30");
    expect(m.total).toBe("0.30");
  });

  it("un área borrada del catálogo que todavía tiene presupuesto no desaparece de la vista", () => {
    const m = armarMatriz(
      [
        linea({
          departamento_id: "d-viejo",
          departamento: "Área desactivada",
          periodo: "2026-01",
          monto: "900000.00",
        }),
      ],
      "2026-01",
      "2026-01",
      AREAS,
    );
    expect(m.filas.some((f) => f.departamento === "Área desactivada")).toBe(true);
    expect(m.total).toBe("900000.00"); // y su plata sigue contando
  });

  it("una línea de un mes fuera del rango no se cuela en otra columna", () => {
    const m = armarMatriz(
      [
        linea({ periodo: "2026-01", monto: "100.00" }),
        linea({ periodo: "2025-12", monto: "999999.00" }),
      ],
      "2026-01",
      "2026-02",
      AREAS,
    );
    expect(m.totalPorMes).toEqual(["100.00", "0.00"]);
  });

  it("sin nada cargado, la matriz sigue teniendo sus filas y sus columnas", () => {
    const m = armarMatriz([], "2026-01", "2026-12", AREAS);
    expect(m.meses).toHaveLength(12);
    expect(m.filas).toHaveLength(3);
    expect(m.areasSinNada).toBe(3);
    expect(m.mesesSinNada).toBe(12);
    expect(m.total).toBe("0.00");
  });
});

describe("el monto de una celda", () => {
  it("esconde los decimales cuando no los hay", () => {
    expect(montoDeCelda("5875000.00")).toBe("5 875 000".replace(/ /g, " "));
  });

  it("pero nunca redondea un monto que sí los tiene", () => {
    expect(montoDeCelda("1234.56")).toContain("56");
  });
});
