/**
 * Los cortes en que se paga comisión.
 *
 * LA REGLA NO ES MENSUAL. La Jefatura, 28-dic-2026: «en toda otra empresa se hace una vez al
 * mes, pero en la coope se paga los 8 y 22». Por eso el cuadro va por RANGO de fechas y el mes
 * es apenas uno de los atajos: tratarlo como unidad obligaría a sumar y restar a mano dos veces
 * al mes, que es justo donde se cometen los errores que nadie detecta.
 */

/** Un corte con su nombre y su rango. */
export interface Corte {
  etiqueta: string;
  desde: string;
  hasta: string;
}

function dia(anio: number, mes: number, d: number): string {
  return `${anio}-${String(mes).padStart(2, "0")}-${String(d).padStart(2, "0")}`;
}

/** Último día del mes, contando bisiestos. */
export function finDeMes(anio: number, mes: number): number {
  return new Date(anio, mes, 0).getDate();
}

/**
 * Cortes que se le ofrecen a quien arma la planilla, del más reciente al más viejo.
 *
 * Se ofrecen las QUINCENAS, no los días de pago. El 8 y el 22 son cuándo se PAGA; lo que el
 * cuadro necesita saber es qué plata entró, y eso es un rango. Mezclar las dos cosas —ofrecer
 * «el pago del 8» sin decir qué fechas cubre— haría que dos personas entendieran cosas
 * distintas por el mismo botón.
 */
export function cortesSugeridos(hoy: Date, quincenal: boolean): Corte[] {
  const out: Corte[] = [];
  const anio = hoy.getFullYear();
  const mes = hoy.getMonth() + 1;

  // Se ofrecen este mes y los dos anteriores: más atrás ya no se está armando una planilla,
  // se está revisando historia, y para eso están las fechas libres.
  for (let atras = 0; atras < 3; atras++) {
    let m = mes - atras;
    let a = anio;
    while (m <= 0) {
      m += 12;
      a -= 1;
    }
    const fin = finDeMes(a, m);
    const nombre = new Date(a, m - 1, 1).toLocaleDateString("es-CR", {
      month: "long",
      year: "numeric",
    });
    if (quincenal) {
      out.push({ etiqueta: `2.ª quincena de ${nombre}`, desde: dia(a, m, 16), hasta: dia(a, m, fin) });
      out.push({ etiqueta: `1.ª quincena de ${nombre}`, desde: dia(a, m, 1), hasta: dia(a, m, 15) });
    } else {
      out.push({ etiqueta: nombre, desde: dia(a, m, 1), hasta: dia(a, m, fin) });
    }
  }
  return out;
}

/** Lee el parámetro DIAS_PAGO_COMISION: "8,22" quiere decir dos pagos al mes. */
export function esQuincenal(diasPago: string | undefined): boolean {
  if (!diasPago) return false;
  return diasPago.split(",").filter((d) => d.trim() !== "").length > 1;
}
