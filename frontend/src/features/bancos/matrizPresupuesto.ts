/**
 * El presupuesto del año como MATRIZ de áreas × meses.
 *
 * ── POR QUÉ ─────────────────────────────────────────────────────────────────────────────────
 *
 * El presupuesto cargado se leía como una lista vertical: una fila por (área, partida, mes). Con
 * los catorce departamentos de Valle de Paz y sus doce meses son 168 filas, y con el desglose por
 * partida muchas más. En esa lista la pregunta de quien arma el presupuesto —«¿qué me falta por
 * cargar?»— no se puede contestar, porque LO QUE FALTA NO ESTÁ. Un área sin presupuesto no
 * aparece; un mes sin monto tampoco. El hueco es invisible justamente porque es un hueco.
 *
 * Medido el 24-nov-2026: 37 de 40 áreas sin presupuesto cargado. Eso no se ve en una lista; en
 * una matriz es una pared de celdas vacías.
 *
 * Por eso esta matriz incluye las filas y las columnas SIN NADA: las áreas del catálogo que no
 * tienen ningún monto, y los meses del rango que nadie presupuestó. Son el dato, no el relleno.
 *
 * ── EL DINERO SE SUMA EN CÉNTIMOS ENTEROS ───────────────────────────────────────────────────
 *
 * Los montos llegan como decimal-strings. Sumarlos como números de punto flotante arrastra error
 * (0,1 + 0,2 ≠ 0,3) y un total de doce meses lo acumula doce veces. Se suman en céntimos enteros
 * y se devuelve el decimal-string, que es el camino que el resto del sistema ya usa.
 */
import { componerPeriodo, montoACentimos, centimosAPlano, partesPeriodo } from "@/lib/format";
import type { PresupuestoLinea } from "@/api/bancos";

/**
 * Cuántos meses puede dibujar la matriz.
 *
 * El rango lo escribe la persona y nada le impide pedir diez años: ciento veinte columnas no se
 * leen, se scrollean. Por encima del tope la pantalla lo dice y ofrece la lista, en vez de dibujar
 * algo ilegible y dejar que lo descubra sola.
 */
export const MAX_COLUMNAS_MATRIZ = 24;

/** Un área del catálogo, lo mínimo que la matriz necesita para mostrar las que están vacías. */
export interface AreaDeMatriz {
  id: string;
  nombre: string;
}

export interface FilaMatriz {
  departamentoId: string;
  departamento: string;
  /** "" = el TOTAL del departamento. Con valor = subpresupuesto de esa partida. */
  clasificacionId: string;
  clasificacion: string;
  concepto: string;
  /** Un monto por mes, en el mismo orden que `meses`. "" donde no hay nada cargado. */
  montos: string[];
  /** Suma de los meses que sí tienen monto. */
  total: string;
  /** Cuántos meses del rango tienen monto. Es la cobertura de esa fila. */
  mesesConMonto: number;
}

export interface Matriz {
  /** Los meses del rango, "YYYY-MM", en orden. */
  meses: string[];
  filas: FilaMatriz[];
  /** Total de cada mes, sumando SOLO los totales de departamento. */
  totalPorMes: string[];
  total: string;
  /** Meses del rango en los que nadie presupuestó nada. */
  mesesSinNada: number;
  /** Áreas del catálogo sin un solo monto en el rango. */
  areasSinNada: number;
  /** Áreas con presupuesto en algunos meses y no en todos: el caso que nadie busca y existe. */
  areasAMedias: number;
}

/** Los meses de un rango "YYYY-MM", con las dos puntas incluidas. */
export function mesesDelRango(desde: string, hasta: string): string[] {
  const d = partesPeriodo(desde);
  const h = partesPeriodo(hasta);
  if (!Number.isFinite(d.anio) || !Number.isFinite(h.anio)) return [];
  const out: string[] = [];
  let anio = d.anio;
  let mes = d.mes;
  // El tope corta acá y no al dibujar: así nunca se arma en memoria una matriz de diez años.
  while ((anio < h.anio || (anio === h.anio && mes <= h.mes)) && out.length <= MAX_COLUMNAS_MATRIZ) {
    out.push(componerPeriodo(anio, mes));
    mes += 1;
    if (mes > 12) {
      mes = 1;
      anio += 1;
    }
  }
  return out;
}

/** Clave de una fila: el área, y la partida cuando es un subpresupuesto. */
function claveDeFila(deptoID: string, clasifID: string): string {
  return `${deptoID}|${clasifID}`;
}

/**
 * Arma la matriz a partir de las líneas cargadas y del catálogo de áreas.
 *
 * `areas` es lo que permite mostrar lo que FALTA: sin él, la matriz tendría filas solo para lo
 * que ya existe y volvería a esconder el 90 % del trabajo pendiente. Un área que ya no está en el
 * catálogo pero sí tiene presupuesto cargado aparece igual —el dinero no puede desaparecer de la
 * vista porque alguien desactivó un departamento—.
 */
export function armarMatriz(
  lineas: PresupuestoLinea[],
  desde: string,
  hasta: string,
  areas: AreaDeMatriz[],
): Matriz {
  const meses = mesesDelRango(desde, hasta);
  const indiceDelMes = new Map(meses.map((m, i) => [m, i]));

  const filas = new Map<string, FilaMatriz>();
  const nueva = (
    deptoID: string,
    depto: string,
    clasifID = "",
    clasif = "",
    concepto = "",
  ): FilaMatriz => ({
    departamentoId: deptoID,
    departamento: depto,
    clasificacionId: clasifID,
    clasificacion: clasif,
    concepto,
    montos: meses.map(() => ""),
    total: "0.00",
    mesesConMonto: 0,
  });

  // Primero el catálogo, para que las áreas vacías tengan su fila y su lugar en el orden.
  for (const a of areas) {
    filas.set(claveDeFila(a.id, ""), nueva(a.id, a.nombre));
  }

  for (const l of lineas) {
    const i = indiceDelMes.get(l.periodo);
    if (i === undefined) continue; // fuera del rango dibujado (rango recortado por el tope)
    const clave = claveDeFila(l.departamento_id, l.clasificacion_id);
    let fila = filas.get(clave);
    if (!fila) {
      fila = nueva(
        l.departamento_id,
        l.departamento,
        l.clasificacion_id,
        l.clasificacion,
        l.concepto,
      );
      filas.set(clave, fila);
    }
    fila.montos[i] = l.monto;
  }

  // Totales por fila, en céntimos.
  for (const fila of filas.values()) {
    let centimos = 0;
    let conMonto = 0;
    for (const m of fila.montos) {
      if (m === "") continue;
      centimos += montoACentimos(m);
      conMonto += 1;
    }
    fila.total = centimosAPlano(centimos);
    fila.mesesConMonto = conMonto;
  }

  const ordenadas = [...filas.values()].sort(comparar);

  // EL TOTAL POR MES SUMA SOLO LOS TOTALES DE DEPARTAMENTO. Sumar también los subpresupuestos
  // contaría el mismo dinero dos veces: son dos vistas de lo mismo, no dos montos.
  const totalPorMes = meses.map((_, i) => {
    let centimos = 0;
    for (const f of ordenadas) {
      if (f.clasificacionId !== "" || f.montos[i] === "") continue;
      centimos += montoACentimos(f.montos[i]!);
    }
    return centimosAPlano(centimos);
  });
  const total = centimosAPlano(totalPorMes.reduce((acc, m) => acc + montoACentimos(m), 0));

  const totalesDeArea = ordenadas.filter((f) => f.clasificacionId === "");
  return {
    meses,
    filas: ordenadas,
    totalPorMes,
    total,
    mesesSinNada: totalPorMes.filter((m) => montoACentimos(m) === 0).length,
    areasSinNada: totalesDeArea.filter((f) => f.mesesConMonto === 0).length,
    areasAMedias: totalesDeArea.filter(
      (f) => f.mesesConMonto > 0 && f.mesesConMonto < meses.length,
    ).length,
  };
}

/** Las áreas en orden alfabético, y las partidas de cada una justo debajo de su total. */
function comparar(a: FilaMatriz, b: FilaMatriz): number {
  if (a.departamento !== b.departamento) {
    return a.departamento.localeCompare(b.departamento, "es");
  }
  if (a.clasificacionId === "") return -1;
  if (b.clasificacionId === "") return 1;
  return a.clasificacion.localeCompare(b.clasificacion, "es");
}

/**
 * El monto como va en una celda de la matriz: sin los decimales cuando no los tiene.
 *
 * Doce columnas de «5 875 000,00» son doce veces un «,00» que no dice nada y que empuja la tabla
 * a un scroll horizontal. Los céntimos se muestran SOLO cuando existen: redondearlos siempre
 * sería mentir sobre el monto autorizado, y mostrarlos siempre hace la matriz ilegible.
 */
export function montoDeCelda(monto: string): string {
  const centimos = montoACentimos(monto);
  const enteros = Math.trunc(centimos / 100);
  if (centimos % 100 === 0) {
    return new Intl.NumberFormat("es-CR", { maximumFractionDigits: 0 }).format(enteros);
  }
  return new Intl.NumberFormat("es-CR", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(centimos / 100);
}
