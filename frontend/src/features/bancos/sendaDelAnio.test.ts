import { describe, expect, it } from "vitest";

import {
  armarSenda,
  barrasDelAnio,
  escalaDelEje,
  etiquetaDelMes,
  topeDeLaSenda,
  sePasa,
  topeDeLasBarras,
} from "./sendaDelAnio";
import type { EscenarioOutlook, MesDelAnio } from "@/api/bancos";

function mes(p: Partial<MesDelAnio> & { periodo: string; estado: MesDelAnio["estado"] }): MesDelAnio {
  return {
    ingreso_real: "0.00",
    gasto_real: "0.00",
    ingreso_meta: "0.00",
    gasto_meta: "0.00",
    ...p,
  };
}

function esc(resultado: string, calculable = true): EscenarioOutlook {
  return { nombre: "PLAN", ingreso: "0", gasto: "0", resultado, base: "", calculable };
}

/** Un año con tres meses cerrados, uno en curso y ocho por venir. */
function anioTipico(): MesDelAnio[] {
  return [
    mes({ periodo: "2026-01", estado: "CERRADO", ingreso_real: "1000.00", gasto_real: "400.00" }),
    mes({ periodo: "2026-02", estado: "CERRADO", ingreso_real: "1000.00", gasto_real: "400.00" }),
    mes({ periodo: "2026-03", estado: "CERRADO", ingreso_real: "1000.00", gasto_real: "400.00" }),
    mes({
      periodo: "2026-04",
      estado: "EN_CURSO",
      ingreso_real: "500.00",
      gasto_real: "200.00",
      ingreso_proyectado: "1000.00",
      gasto_proyectado: "400.00",
    }),
    ...["05", "06", "07", "08", "09", "10", "11", "12"].map((m) =>
      mes({ periodo: `2026-${m}`, estado: "FUTURO", ingreso_meta: "2000.00", gasto_meta: "500.00" }),
    ),
  ];
}

describe("etiquetaDelMes", () => {
  it("saca el mes del período", () => {
    expect(etiquetaDelMes("2026-01")).toBe("Ene");
    expect(etiquetaDelMes("2026-12")).toBe("Dic");
  });
});

describe("armarSenda", () => {
  it("el mes en curso entra PROYECTADO, no como va", () => {
    // Abril va en 500−200=300 pero proyecta 1000−400=600. La parte hecha tiene que ser
    // 1800 (tres meses) + 600, no 1800 + 300: si no, la tijera arrancaría de un punto más bajo
    // que el que usan los dos escenarios y toda la curva quedaría corrida hacia abajo.
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    const abril = s.puntos.find((p) => p.periodo === "2026-04");
    expect(abril?.real).toBe(2400);
  });

  it("el último punto de cada senda es EXACTAMENTE el total del servidor", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    const dic = s.puntos[11];
    expect(dic?.plan).toBe(10000);
    expect(dic?.ritmo).toBe(5400);
  });

  it("cuadra aunque el reparto no sea exacto", () => {
    // 8 meses futuros y un resto que no divide: el último mes se lleva la diferencia, para que
    // el final de la curva no quede un céntimo por debajo del número de la tarjeta.
    const s = armarSenda(anioTipico(), esc("10000.07"), esc("5400.03"));
    expect(s.puntos[11]?.plan).toBeCloseTo(10000.07, 2);
    expect(s.puntos[11]?.ritmo).toBeCloseTo(5400.03, 2);
  });

  it("las dos sendas salen del MISMO punto que lo real", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    const abril = s.puntos.find((p) => p.periodo === "2026-04");
    expect(abril?.real).toBe(2400);
    expect(abril?.plan).toBe(2400);
    expect(abril?.ritmo).toBe(2400);
    expect(s.bifurca).toBe("2026-04");
  });

  it("antes de la bifurcación las sendas no existen", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    const marzo = s.puntos.find((p) => p.periodo === "2026-03");
    expect(marzo?.plan).toBeNull();
    expect(marzo?.ritmo).toBeNull();
    expect(marzo?.real).toBe(1800);
  });

  it("en los meses futuros no hay línea real", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    expect(s.puntos[11]?.real).toBeNull();
  });

  it("un escenario que no se puede calcular no dibuja nada", () => {
    // Sin meta declarada el PLAN no es calculable. Dibujarlo igual lo llevaría a su total de
    // cero y la pantalla mostraría un derrumbe que nadie proyectó.
    const s = armarSenda(anioTipico(), esc("0.00", false), esc("5400.00"));
    expect(s.hayPlan).toBe(false);
    expect(s.puntos.every((p) => p.plan === null)).toBe(true);
    expect(s.puntos[11]?.ritmo).toBe(5400);
  });

  it("la brecha es la distancia entre los dos destinos", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    expect(s.brecha).toBe(4600);
  });

  it("sin los dos escenarios no hay brecha que mostrar", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("0", false));
    expect(s.brecha).toBe(0);
  });

  it("UN RESULTADO NEGATIVO BAJA LA CURVA", () => {
    // El resultado de un mes es ingreso menos gasto y puede ser negativo. El parser de montos
    // de los formularios descarta el signo; si se usara acá, un año de pérdidas se dibujaría
    // como uno de ganancias.
    const meses = anioTipico().map((m) =>
      m.estado === "CERRADO" ? { ...m, ingreso_real: "400.00", gasto_real: "1000.00" } : m,
    );
    const s = armarSenda(meses, esc("-5000.00"), esc("-9000.00"));
    expect(s.puntos[2]?.real).toBe(-1800);
    expect(s.puntos[11]?.plan).toBe(-5000);
    expect(s.puntos[11]?.ritmo).toBe(-9000);
  });

  it("un año ya cerrado no tiene tijera", () => {
    const meses = anioTipico().map((m) => mes({ ...m, estado: "CERRADO", ingreso_real: "1000.00", gasto_real: "400.00" }));
    const s = armarSenda(meses, esc("7200.00"), esc("7200.00"));
    expect(s.bifurca).toBe("");
    expect(s.puntos.every((p) => p.plan === null && p.ritmo === null)).toBe(true);
    expect(s.puntos[11]?.real).toBe(7200);
  });

  it("un año entero por venir arranca en el primer mes", () => {
    const meses = anioTipico().map((m) =>
      mes({ periodo: m.periodo, estado: "FUTURO", ingreso_meta: "2000.00", gasto_meta: "500.00" }),
    );
    const s = armarSenda(meses, esc("18000.00"), esc("0", false));
    expect(s.puntos.every((p) => p.real === null)).toBe(true);
    expect(s.puntos[0]?.plan).toBe(1500);
    expect(s.puntos[11]?.plan).toBe(18000);
  });

  it("la senda tiene un punto por mes y en orden", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    expect(s.puntos).toHaveLength(12);
    expect(s.puntos.map((p) => p.etiqueta)).toEqual([
      "Ene", "Feb", "Mar", "Abr", "May", "Jun", "Jul", "Ago", "Sep", "Oct", "Nov", "Dic",
    ]);
  });
});

describe("escalaDelEje", () => {
  it("elige la unidad según el monto más grande", () => {
    expect(escalaDelEje(75_500_000)).toEqual({ divisor: 1e6, sufijo: " M" });
    expect(escalaDelEje(450_000)).toEqual({ divisor: 1e3, sufijo: " k" });
    expect(escalaDelEje(2_400_000_000)).toEqual({ divisor: 1e9, sufijo: " mm" });
  });

  it("MONTOS CHICOS NO DEJAN EL EJE ENTERO EN CERO", () => {
    // Fija en millones, una empresa que mueve miles veía «0 M» en cada marca del eje, que se
    // lee como un gráfico roto y no como una escala mal elegida.
    expect(escalaDelEje(850)).toEqual({ divisor: 1, sufijo: "" });
  });
});

describe("topeDeLaSenda", () => {
  it("mira las tres líneas, no solo la real", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    expect(topeDeLaSenda(s.puntos)).toBe(10000);
  });

  it("una pérdida grande también manda la escala", () => {
    const s = armarSenda(anioTipico(), esc("-99000.00"), esc("-9000.00"));
    expect(topeDeLaSenda(s.puntos)).toBe(99000);
  });
});

describe("barrasDelAnio", () => {
  it("EL MES POR VENIR NO TIENE BARRA", () => {
    // Una barra en cero junto a once con monto se lee como un mes malo. Y los meses por venir
    // son ocho de doce en abril: el gráfico diría que el año se derrumbó.
    const b = barrasDelAnio(anioTipico(), "INGRESO");
    expect(b[11]?.real).toBeNull();
    expect(b[0]?.real).toBe(1000);
  });

  it("la meta sin declarar NO es una meta de cero", () => {
    const b = barrasDelAnio(anioTipico(), "INGRESO");
    expect(b[0]?.meta).toBeNull();
    expect(b[11]?.meta).toBe(2000);
  });

  it("separa ingreso de gasto", () => {
    expect(barrasDelAnio(anioTipico(), "GASTO")[0]?.real).toBe(400);
    expect(barrasDelAnio(anioTipico(), "GASTO")[11]?.meta).toBe(500);
  });

  it("el mes en curso va marcado y lleva su proyección", () => {
    const b = barrasDelAnio(anioTipico(), "INGRESO");
    const abril = b.find((x) => x.periodo === "2026-04");
    expect(abril?.enCurso).toBe(true);
    expect(abril?.real).toBe(500);
    expect(abril?.proyectado).toBe(1000);
    expect(b[0]?.enCurso).toBe(false);
    expect(b[0]?.proyectado).toBeNull();
  });

  it("la escala de las barras mira también la meta", () => {
    // El gasto real puede ser chico y el presupuesto enorme: con la escala puesta solo en lo
    // real, la línea del presupuesto se saldría del gráfico.
    expect(topeDeLasBarras(barrasDelAnio(anioTipico(), "INGRESO"))).toBe(2000);
  });
});

describe("sin meses por venir no hay senda", () => {
  it("un año cerrado no anuncia escenarios que no se dibujan", () => {
    // En diciembre los dos escenarios valen lo mismo que lo real y sus líneas caen encima de
    // ella: la leyenda nombraría tres líneas donde se ve una, y la brecha de cero se anunciaría
    // como un hallazgo.
    const meses = anioTipico().map((m) =>
      mes({ ...m, estado: "CERRADO", ingreso_real: "1000.00", gasto_real: "400.00" }),
    );
    const s = armarSenda(meses, esc("7200.00"), esc("7200.00"));
    expect(s.hayPlan).toBe(false);
    expect(s.hayRitmo).toBe(false);
  });
});

describe("recortada a un área la curva es de gasto", () => {
  function escGasto(gasto: string): EscenarioOutlook {
    return { nombre: "PLAN", ingreso: "0.00", gasto, resultado: `-${gasto}`, base: "", calculable: true };
  }

  it("UN ÁREA NO SE HUNDE DURANTE TODO EL AÑO POR OPERAR", () => {
    // Sin ingreso, «ingreso menos gasto» da el gasto en negativo: la curva del área bajaría mes
    // a mes y se leería como un año de pérdidas crecientes, cuando es un área gastando normal.
    const meses = anioTipico().map((m) => ({ ...m, ingreso_real: "0.00", ingreso_meta: "0.00" }));
    const s = armarSenda(meses, escGasto("4000.00"), escGasto("3600.00"), true);
    expect(s.soloGasto).toBe(true);
    expect(s.puntos[2]?.real).toBe(1200);
    expect(s.puntos[11]?.plan).toBe(4000);
    expect(s.puntos[11]?.ritmo).toBe(3600);
  });

  it("el destino sale del gasto del escenario, no de su resultado", () => {
    const meses = anioTipico().map((m) => ({ ...m, ingreso_real: "0.00", ingreso_meta: "0.00" }));
    const s = armarSenda(meses, escGasto("4000.00"), escGasto("3600.00"), true);
    // El resultado de esos escenarios es −4000 y −3600: si se usara, la curva iría al revés.
    expect(s.puntos[11]?.plan).toBeGreaterThan(0);
    expect(s.brecha).toBe(400);
  });

  it("sin recorte sigue siendo la curva del resultado", () => {
    const s = armarSenda(anioTipico(), esc("10000.00"), esc("5400.00"));
    expect(s.soloGasto).toBe(false);
    expect(s.puntos[11]?.plan).toBe(10000);
  });
});

describe("sePasa", () => {
  it("se pasa cuando el gasto proyectado supera el presupuesto", () => {
    expect(sePasa("1200.00", "1000.00")).toBe(true);
    expect(sePasa("900.00", "1000.00")).toBe(false);
  });

  it("SIN PRESUPUESTO DECLARADO NADIE SE PASA", () => {
    // Doce de catorce áreas de Valle de Paz no tienen presupuesto cargado. Tratar el cero como
    // techo las pintaría todas de rojo y el rojo dejaría de significar algo.
    expect(sePasa("1200.00", "0.00")).toBe(false);
    expect(sePasa("1200.00", undefined)).toBe(false);
  });

  it("gastar exactamente el presupuesto no es pasarse", () => {
    expect(sePasa("1000.00", "1000.00")).toBe(false);
  });
});
