/**
 * La senda del año: el resultado acumulado mes a mes, y las DOS formas de terminarlo.
 *
 * ── POR QUÉ ESTO ES UN GRÁFICO Y NO DOS NÚMEROS ─────────────────────────────────────────────
 *
 * La pantalla existe para mostrar la BRECHA entre «si se cumple el plan» y «si seguimos como
 * vamos» — lo dice su propio encabezado. Hoy esa brecha son dos montos en dos tarjetas
 * separadas, y para verla hay que restarlos de cabeza. Dibujada es una tijera que se abre
 * desde hoy: el ancho de la tijera ES el riesgo del año, y se ve sin hacer ninguna cuenta.
 *
 * ── EL ÚLTIMO PUNTO DE CADA SENDA ES EL DEL SERVIDOR, NO UNO CALCULADO ACÁ ──────────────────
 *
 * El destino de cada escenario (`escenario.resultado`) lo calcula el backend con sus reglas:
 * qué mes entra en el promedio, cuál se descarta por venir vacío, cómo se lleva el mes en curso
 * a mes completo. Acá NO se vuelve a calcular ninguna de esas reglas: se toma el total del
 * servidor y se reparte en partes iguales entre los meses que faltan, que es exactamente lo que
 * el ritmo hace hoy. Así el número que alguien lee al final de la curva es el mismo que lee en
 * la tarjeta, por construcción y no por coincidencia; si algún día el servidor proyectara con
 * estacionalidad, el destino seguiría siendo el suyo y solo el camino sería una recta.
 */

import { toNumber } from "@/lib/format";
import type { EscenarioOutlook, MesDelAnio } from "@/api/bancos";

const MES_CORTO = ["Ene", "Feb", "Mar", "Abr", "May", "Jun", "Jul", "Ago", "Sep", "Oct", "Nov", "Dic"];

/** Un mes de la senda. `null` = esa línea no pasa por acá, y recharts la corta. */
export interface PuntoDelAnio {
  periodo: string;
  etiqueta: string;
  /** Acumulado de lo que de verdad pasó. Termina en el mes en curso. */
  real: number | null;
  /** Acumulado si los meses que faltan salen como se presupuestaron. */
  plan: number | null;
  /** Acumulado si los meses que faltan salen como vienen saliendo. */
  ritmo: number | null;
}

export interface SendaDelAnio {
  puntos: PuntoDelAnio[];
  /** Período donde las sendas se separan de lo real; "" si no hay nada por proyectar. */
  bifurca: string;
  /** La brecha entre los dos destinos, en colones. Es el dato que el gráfico existe para mostrar. */
  brecha: number;
  hayPlan: boolean;
  hayRitmo: boolean;
  /** La curva es de gasto acumulado, no de resultado: el recorte a un área no tiene ingreso. */
  soloGasto: boolean;
}

/**
 * Céntimos respetando el signo.
 *
 * NO se usa `montoACentimos` de `@/lib/format`: ese limpia todo lo que no sea dígito o separador
 * —incluido el menos— porque nació para campos de formulario, donde nadie teclea un negativo.
 * Acá el resultado de un mes es ingreso menos gasto y puede ser negativo de sobra; pasarlo por
 * aquella función dibujaría la curva del lado contrario sin avisar.
 */
function aCentimos(monto: string | null | undefined): number {
  return Math.round(toNumber(monto) * 100);
}

/** "2026-03" → "Mar". */
export function etiquetaDelMes(periodo: string): string {
  return MES_CORTO[Number(periodo.slice(5)) - 1] ?? periodo;
}

/**
 * Arma la senda del año a partir de los meses y los dos escenarios.
 *
 * Los meses cerrados y el mes en curso son hechos; el mes en curso entra YA PROYECTADO a mes
 * completo, igual que en los dos escenarios del servidor, para que la tijera se abra en un punto
 * y no haya un escalón artificial en medio de la curva.
 */
export function armarSenda(
  meses: MesDelAnio[],
  plan: EscenarioOutlook,
  ritmo: EscenarioOutlook,
  soloGasto = false,
): SendaDelAnio {
  // Recortado a un área la curva es de GASTO ACUMULADO, no de resultado: un área no tiene
  // ingreso, así que «ingreso menos gasto» daría el gasto en negativo y el área se vería
  // hundiéndose durante todo el año por el solo hecho de operar.
  const valorDe = (ing: string, gas: string) =>
    soloGasto ? aCentimos(gas) : aCentimos(ing) - aCentimos(gas);
  const destinoDe = (e: EscenarioOutlook) => aCentimos(soloGasto ? e.gasto : e.resultado);
  const puntos: PuntoDelAnio[] = [];
  const futuros = meses.filter((m) => m.estado === "FUTURO");

  // La parte HECHA: lo cerrado más el mes en curso llevado a mes completo.
  let hecho = 0;
  let ultimoHecho = "";
  for (const m of meses) {
    if (m.estado === "FUTURO") continue;
    const ing = m.estado === "EN_CURSO" && m.ingreso_proyectado ? m.ingreso_proyectado : m.ingreso_real;
    const gas = m.estado === "EN_CURSO" && m.gasto_proyectado ? m.gasto_proyectado : m.gasto_real;
    hecho += valorDe(ing, gas);
    ultimoHecho = m.periodo;
  }

  // Lo que le falta a cada escenario para llegar a su destino, repartido en partes iguales.
  //
  // SIN MESES POR VENIR NO HAY SENDA QUE DIBUJAR, aunque los dos escenarios sean perfectamente
  // calculables: en diciembre los dos valen lo mismo que lo real y sus líneas caen encima de
  // ella. Dibujarlas igual deja una leyenda que nombra tres líneas donde se ve una sola, y una
  // brecha de cero anunciada como si fuera un hallazgo.
  const hayPlan = plan.calculable && futuros.length > 0;
  const hayRitmo = ritmo.calculable && futuros.length > 0;
  const faltaPlan = hayPlan ? destinoDe(plan) - hecho : 0;
  const faltaRitmo = hayRitmo ? destinoDe(ritmo) - hecho : 0;
  const n = futuros.length;

  let acum = 0;
  let acumPlan = 0;
  let acumRitmo = 0;
  let vistosFuturos = 0;

  for (const m of meses) {
    const punto: PuntoDelAnio = {
      periodo: m.periodo,
      etiqueta: etiquetaDelMes(m.periodo),
      real: null,
      plan: null,
      ritmo: null,
    };

    if (m.estado === "FUTURO") {
      vistosFuturos++;
      // El ÚLTIMO mes futuro recibe el resto entero, no su parte: así el final de la curva cae
      // exactamente en el total del servidor aunque la división no sea exacta.
      const parte = (falta: number) =>
        vistosFuturos === n ? falta - Math.trunc(falta / n) * (n - 1) : Math.trunc(falta / n);
      acumPlan += parte(faltaPlan);
      acumRitmo += parte(faltaRitmo);
      if (hayPlan) punto.plan = acumPlan / 100;
      if (hayRitmo) punto.ritmo = acumRitmo / 100;
    } else {
      const ing = m.estado === "EN_CURSO" && m.ingreso_proyectado ? m.ingreso_proyectado : m.ingreso_real;
      const gas = m.estado === "EN_CURSO" && m.gasto_proyectado ? m.gasto_proyectado : m.gasto_real;
      acum += valorDe(ing, gas);
      acumPlan = acum;
      acumRitmo = acum;
      punto.real = acum / 100;
      // El punto donde se bifurca pertenece a las TRES líneas: sin esto las dos sendas
      // arrancarían flotando en el aire un mes más adelante, desconectadas de lo real.
      if (m.periodo === ultimoHecho && n > 0) {
        if (hayPlan) punto.plan = acum / 100;
        if (hayRitmo) punto.ritmo = acum / 100;
      }
    }
    puntos.push(punto);
  }

  return {
    puntos,
    bifurca: n > 0 ? ultimoHecho : "",
    brecha: hayPlan && hayRitmo ? (destinoDe(plan) - destinoDe(ritmo)) / 100 : 0,
    soloGasto,
    hayPlan,
    hayRitmo,
  };
}

/**
 * Escala del eje vertical, elegida por el monto más grande del gráfico.
 *
 * Fija en millones se veía bien en Valle de Paz y dejaba el eje entero en «0 M» en una empresa
 * que mueve cientos de miles —y un eje todo en cero se lee como un gráfico roto, no como una
 * escala mal elegida—.
 */
export function escalaDelEje(maximoAbsoluto: number): { divisor: number; sufijo: string } {
  if (maximoAbsoluto >= 1e9) return { divisor: 1e9, sufijo: " mm" };
  if (maximoAbsoluto >= 1e6) return { divisor: 1e6, sufijo: " M" };
  if (maximoAbsoluto >= 1e3) return { divisor: 1e3, sufijo: " k" };
  return { divisor: 1, sufijo: "" };
}

/** El valor absoluto más grande de la senda, para elegir la escala. */
export function topeDeLaSenda(puntos: PuntoDelAnio[]): number {
  let max = 0;
  for (const p of puntos) {
    for (const v of [p.real, p.plan, p.ritmo]) {
      if (v !== null && Math.abs(v) > max) max = Math.abs(v);
    }
  }
  return max;
}

/** Un mes en el gráfico de barras: lo que pasó y lo que se había prometido. */
export interface BarraDelMes {
  periodo: string;
  etiqueta: string;
  /** `null` en los meses por venir: una barra en cero se lee como un mes malo, no como uno que no llegó. */
  real: number | null;
  /** `null` cuando no se declaró meta: si no, la línea se desploma al suelo en los meses sin presupuesto. */
  meta: number | null;
  /** Solo el mes en curso: a cuánto llegaría completo. */
  proyectado: number | null;
  enCurso: boolean;
}

/** Los doce meses del año para el gráfico de barras de una de las dos series. */
export function barrasDelAnio(meses: MesDelAnio[], serie: "INGRESO" | "GASTO"): BarraDelMes[] {
  return meses.map((m) => {
    const real = serie === "INGRESO" ? m.ingreso_real : m.gasto_real;
    const meta = serie === "INGRESO" ? m.ingreso_meta : m.gasto_meta;
    const proy = serie === "INGRESO" ? m.ingreso_proyectado : m.gasto_proyectado;
    const metaN = toNumber(meta);
    return {
      periodo: m.periodo,
      etiqueta: etiquetaDelMes(m.periodo),
      real: m.estado === "FUTURO" ? null : toNumber(real),
      meta: metaN === 0 ? null : metaN,
      proyectado: proy ? toNumber(proy) : null,
      enCurso: m.estado === "EN_CURSO",
    };
  });
}

/** El valor absoluto más grande de las barras, para elegir la escala. */
export function topeDeLasBarras(barras: BarraDelMes[]): number {
  let max = 0;
  for (const b of barras) {
    for (const v of [b.real, b.meta, b.proyectado]) {
      if (v !== null && Math.abs(v) > max) max = Math.abs(v);
    }
  }
  return max;
}

/**
 * Si el gasto proyectado se pasa del presupuesto.
 *
 * SIN PRESUPUESTO DECLARADO NO SE PASA NADIE. Un área sin presupuesto no está excedida: no tiene
 * con qué compararse. Tratar el cero como un techo pintaría de rojo a todas las áreas sin
 * presupuesto cargado —doce de catorce en Valle de Paz— y el rojo dejaría de significar algo.
 */
export function sePasa(gasto: string, presupuesto: string | undefined): boolean {
  const techo = toNumber(presupuesto);
  return techo > 0 && toNumber(gasto) > techo;
}
