import { describe, expect, it } from "vitest";
import {
  ETIQUETA_ESTADO,
  ETIQUETA_ESTADO_CORTA,
  FILTROS_ESTADO,
  TONO_ESTADO,
  textoDeLaPolitica,
  type EstadoPresupuesto,
} from "./presupuestoTextos";

const ESTADOS: EstadoPresupuesto[] = ["SIN_PRESUPUESTO", "EN_RANGO", "ALERTA", "EXCEDIDO"];

describe("el vocabulario del presupuesto", () => {
  it("cubre los cuatro estados en las tres tablas", () => {
    // Si el servidor agregara un estado y acá faltara, la pantalla mostraría un chip vacío. Esta
    // prueba no lo impide, pero sí impide que una de las tres tablas se quede atrás de las otras.
    for (const e of ESTADOS) {
      expect(ETIQUETA_ESTADO[e]).toBeTruthy();
      expect(ETIQUETA_ESTADO_CORTA[e]).toBeTruthy();
      expect(TONO_ESTADO[e]).toBeTruthy();
    }
  });

  it("no deja rótulos de taller", () => {
    // El motivo del cambio: la Gerencia General lee esto en reuniones. «Se pasó» además no dice
    // de qué se pasó, mientras que «presupuesto excedido» nombra contra qué.
    const todos = [...Object.values(ETIQUETA_ESTADO), ...Object.values(ETIQUETA_ESTADO_CORTA)]
      .join(" ")
      .toLowerCase();
    for (const prohibido of ["se pasó", "se pasaron", "cerca del tope", "ojo"]) {
      expect(todos).not.toContain(prohibido);
    }
  });

  it("el filtro ofrece los cuatro estados más «todos»", () => {
    expect(FILTROS_ESTADO).toHaveLength(ESTADOS.length + 1);
    expect(FILTROS_ESTADO[0]?.id).toBe("");
    // Lo que urge va primero: quien abre el filtro busca lo excedido, no lo que está en rango.
    expect(FILTROS_ESTADO[1]?.id).toBe("EXCEDIDO");
    for (const e of ESTADOS) {
      expect(FILTROS_ESTADO.some((f) => f.id === e)).toBe(true);
    }
  });

  it("dice cuando los umbrales son los de fábrica y no los que alguien decidió", () => {
    // Sin esta distinción, «80 %» se lee como una decisión de la empresa cuando nadie la tomó.
    expect(textoDeLaPolitica("80", "100", true)).toContain("aún no fijó");
    expect(textoDeLaPolitica("85", "110", false)).not.toContain("aún no fijó");
    expect(textoDeLaPolitica("85", "110", false)).toContain("85 %");
    expect(textoDeLaPolitica("85", "110", false)).toContain("110 %");
  });
});
