/**
 * Hasta dónde alcanza el monto que se declara en el presupuesto.
 *
 * ── POR QUÉ VIVE APARTE DE LA PANTALLA ──────────────────────────────────────────────────────
 *
 * Esto decide QUÉ MESES SE ESCRIBEN en una tabla financiera. Un año mal derivado no se ve: la
 * pantalla dice «guardado» igual, y el error aparece meses después como un presupuesto que cubre
 * un rango distinto del que alguien creyó declarar. Separado se puede falsificar solo.
 */

/** El año es el default: es como se presupuesta de verdad. Ver el panel en ControlPage. */
export type AlcancePresupuesto = "ANIO" | "RANGO" | "MES";

/** Un período «AAAA-MM» bien formado. */
const RE_PERIODO = /^\d{4}-(0[1-9]|1[0-2])$/;

/**
 * El rango que se va a escribir, o null si todavía no está completo.
 *
 * NULL NO ES UN ERROR: es «falta un dato». Quien llama distingue eso de un rango inválido; lo que
 * no puede pasar es que devuelva un rango a medias y se escriba sobre meses que nadie eligió.
 */
export function rangoDelAlcance(
  alcance: AlcancePresupuesto,
  anio: string,
  mesDesde: string,
  mesHasta: string,
): { desde: string; hasta: string } | null {
  if (alcance === "ANIO") {
    // Un año de cuatro dígitos y nada más: «26» daría «0026-01» y el servidor lo aceptaría.
    return /^\d{4}$/.test(anio.trim()) ? { desde: `${anio.trim()}-01`, hasta: `${anio.trim()}-12` } : null;
  }
  if (alcance === "MES") {
    return RE_PERIODO.test(mesDesde) ? { desde: mesDesde, hasta: mesDesde } : null;
  }
  if (!RE_PERIODO.test(mesDesde) || !RE_PERIODO.test(mesHasta)) return null;
  // Las puntas al revés NO se corrigen solas. Darlas vuelta en silencio escribiría un rango que
  // nadie pidió; el servidor las rechaza y la pantalla muestra por qué.
  return { desde: mesDesde, hasta: mesHasta };
}

/**
 * Qué decirle a quien acaba de guardar.
 *
 * LO QUE SE PISÓ SE DICE. Declarar el año encima de un mes ya ajustado a mano lo reemplaza —es lo
 * que se pidió— pero enterarse después es perder el ajuste sin saber que se perdió.
 */
export function avisoDeGuardado(meses: number, reemplazados: number): string {
  const base = `Presupuesto guardado en ${meses} mes(es).`;
  if (reemplazados <= 0) return base;
  return `${base} Se reemplazó el monto que ya tenían ${reemplazados} de ellos.`;
}
