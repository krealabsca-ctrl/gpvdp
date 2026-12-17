/**
 * El mes a mes como MATRIZ: los meses en columnas (16-dic-2026).
 *
 * ── POR QUÉ ──────────────────────────────────────────────────────────────────────────────────
 *
 * «Mi presupuesto» y «Mi ingreso» mostraban los meses como FILAS: doce renglones, cada uno con su
 * presupuesto, su gastado y su estado. Medido en Valle de Paz el 16-dic-2026, de los doce meses
 * del año **diez están en ₡0,00**: la tabla ocupa una pantalla entera para decir que no pasó nada,
 * y los dos meses donde sí pasó algo quedan perdidos entre los diez vacíos.
 *
 * Con los meses en columnas el año entra en una línea. Lo que antes eran doce filas por partida
 * —o doce consultas de «¿y en marzo?»— es ahora una fila que se lee de izquierda a derecha, que
 * es como se lee un año.
 *
 * Es la misma decisión que se tomó el 15-dic para la matriz de carga ([[matrizPresupuesto.ts]]),
 * y por la misma razón de fondo: **en la lista vertical el hueco es invisible porque es un
 * hueco**. Acá el hueco se dibuja.
 *
 * ── LAS DOS CLASES DE FILA ───────────────────────────────────────────────────────────────────
 *
 * `detalle` es una partida: en qué se fue (o por dónde entró) la plata. `medida` es una línea del
 * seguimiento —Presupuesto, Gastado, Disponible— y va al pie, separada, porque no es una parte del
 * total sino otra lectura del mismo. Sumarlas daría el doble.
 *
 * Verificado contra el sistema antes de juntarlas en una tabla: las 5 partidas de Finanzas suman
 * ₡119.414.681,08, **mes por mes idéntico** al mes a mes del área. Si alguna vez dejaran de
 * cuadrar, la matriz lo mostraría en vez de esconderlo, que es el punto.
 *
 * ── EL DINERO SE SUMA EN CÉNTIMOS ENTEROS ────────────────────────────────────────────────────
 *
 * Doce meses de sumas en punto flotante acumulan el arrastre doce veces (0,1 + 0,2 ≠ 0,3).
 */
import { centimosAPlano, montoACentimos } from "@/lib/format";

export { MAX_COLUMNAS_MATRIZ } from "@/features/bancos/matrizPresupuesto";
import { montoDeCelda } from "@/features/bancos/matrizPresupuesto";

/** Un punto de una serie mensual. Es lo mínimo que la matriz necesita de cualquier origen. */
export interface PuntoDeMes {
  periodo: string;
  monto: string;
}

/** Una fila de la matriz. */
export interface FilaDeMatriz {
  clave: string;
  etiqueta: string;
  /** Segunda línea en letra chica: el concepto de la partida, o qué mira la medida. */
  sub?: string;
  /** Un monto por mes, en el orden del eje. "" = no hay dato (hueco), que no es lo mismo que 0. */
  montos: string[];
  total: string;
  /** `detalle` suma al total; `medida` es otra lectura del mismo monto y va al pie. */
  papel: "detalle" | "medida";
  /** Pinta en rojo los montos negativos: un disponible negativo es haberse pasado. */
  rojoSiNegativo?: boolean;
  /**
   * Cuántos movimientos trae esta partida en el rango.
   *
   * Venía de la columna «Movs.» de «En qué se fue» y «Por dónde entró», que se quitaron el
   * 17-dic por decir lo mismo que la matriz. Esto NO lo decía la matriz: ₡5 175 150 en un solo
   * movimiento y en cuarenta son dos cosas distintas, y es lo primero que se mira cuando un
   * monto sorprende. Va en la etiqueta y no en una columna: con catorce ya no sobra ancho.
   */
  movs?: number;
  /**
   * La meta de ESTA partida en el rango, si la hay.
   *
   * También venía de «Por dónde entró». La fila «Meta» del pie es la del conjunto; esta dice
   * cuál canal de cobro es el que va atrás. Hoy no hay ninguna declarada en el sistema, así que
   * la columna no se dibuja: aparece sola el día que Finanzas cargue metas de ingreso.
   */
  meta?: string;
  /** La fila cuenta movimientos, no plata. Se dice en la pantalla para que no se lea como monto. */
  esConteo?: boolean;
  /**
   * Pinta a favor —y con «+»— los montos positivos.
   *
   * EL INGRESO SE MIDE AL REVÉS QUE EL GASTO: pasarse de la meta es la buena noticia, y el signo
   * es lo que lo dice de un vistazo en una fila de doce celdas. En el gasto no aplica: que sobre
   * presupuesto no es un logro que haya que celebrar en verde.
   */
  favorSiPositivo?: boolean;
}

/**
 * Reparte una serie sobre el eje de meses.
 *
 * Las series del servidor traen **solo los meses con movimiento** (así viaja `GastoMes`, y así
 * `PuntoPartida`). Poner cero donde la serie calla sería inventar un dato: la partida no gastó
 * ₡0,00 en marzo, es que no hay registro de marzo. El hueco queda en "" y la pantalla lo dibuja
 * como guion.
 */
export function serieEnElEje(eje: string[], puntos: PuntoDeMes[]): string[] {
  const porPeriodo = new Map(puntos.map((p) => [p.periodo, p.monto]));
  return eje.map((m) => {
    const monto = porPeriodo.get(m);
    // EL CERO DE UNA PARTIDA TAMBIÉN ES UN HUECO. Los dos endpoints no hablan igual: el del
    // gasto manda solo los meses con movimiento, el del ingreso —que reusa el cálculo de
    // Análisis— manda los doce, con 0,00 donde no pasó nada. Dibujados distinto, la misma
    // realidad se leería de dos formas en dos pantallas hermanas; y seis columnas de «0» son
    // exactamente el ruido que la matriz vino a quitar.
    if (monto === undefined || montoACentimos(monto) === 0) return "";
    return monto;
  });
}

/**
 * Suma montos en céntimos enteros. Los huecos no suman, y **todo en hueco da hueco**.
 *
 * Esa última parte se vio en pantalla: la fila «Presupuesto» de un área sin nada cargado cerraba
 * el año con un **0** en la columna del total, debajo de doce guiones. El guion dice «no hay nada
 * cargado» y el cero dice «se autorizó que no gaste»: en la misma fila, una cosa desmentía a la
 * otra, y la que se lee es el total.
 */
export function sumarMontos(montos: string[]): string {
  if (montos.length > 0 && montos.every((m) => m === "")) return "";
  let centimos = 0;
  for (const m of montos) {
    if (m === "") continue;
    centimos += montoACentimos(m);
  }
  return centimosAPlano(centimos);
}

/**
 * El total de cada columna, sumando SOLO las filas de detalle.
 *
 * Con las medidas adentro contaría dos veces: «Gastado» es la suma de las partidas, no una
 * partida más.
 */
export function totalPorMes(filas: FilaDeMatriz[], columnas: number): string[] {
  const detalle = filas.filter((f) => f.papel === "detalle");
  return Array.from({ length: columnas }, (_, i) => {
    const col = detalle.map((f) => f.montos[i] ?? "");
    return col.every((m) => m === "") ? "" : sumarMontos(col);
  });
}

/** Ordena de mayor a menor por total. El que explica la plata va arriba. */
export function porMonto(filas: FilaDeMatriz[]): FilaDeMatriz[] {
  return [...filas].sort((a, b) => montoACentimos(b.total) - montoACentimos(a.total));
}

/**
 * Las filas de la matriz de «Mi presupuesto»: una por partida, y el seguimiento al pie.
 *
 * `conVentana` es el rango de días («del 15 al 20 de cada mes»). Con él puesto el servidor manda
 * los meses SIN presupuesto a propósito: el presupuesto se autoriza por mes completo y medirlo
 * contra seis días diría «en rango» siempre. Así que las medidas no se dibujan, igual que la
 * lista vertical escondía sus columnas.
 */
export function filasDeMiPresupuesto(
  meses: {
    periodo: string;
    presupuesto: string;
    gasto: string;
    movs: number;
    disponible: string;
    estado: string;
  }[],
  partidas: {
    clasificacion_id: string;
    clasificacion: string;
    concepto: string;
    origen?: string;
    movs?: number;
    gasto: string;
    meses?: { periodo: string; gasto: string }[];
  }[],
  conVentana: boolean,
): FilaDeMatriz[] {
  const eje = meses.map((m) => m.periodo);
  const filas: FilaDeMatriz[] = porMonto(
    partidas.map((p) => ({
      // LA CLAVE LLEVA TAMBIÉN CONCEPTO Y ORIGEN. El servidor agrupa el gasto por esos tres
      // (ver `PartidasDeDimension`), así que una misma partida puede volver en dos filas: una
      // con el departamento escrito a mano en el movimiento y otra heredado de la partida. Con
      // la clave corta las dos filas valdrían lo mismo y React dibujaría una sola.
      clave: [p.clasificacion_id || p.clasificacion, p.concepto, p.origen ?? ""].join("|"),
      etiqueta: p.clasificacion,
      sub: p.concepto,
      movs: p.movs,
      montos: serieEnElEje(
        eje,
        (p.meses ?? []).map((x) => ({ periodo: x.periodo, monto: x.gasto })),
      ),
      // EL TOTAL ES LA SUMA DE LO QUE SE VE, no el que trae el endpoint. Los dos coinciden hoy
      // —verificado contra el sistema: las 5 partidas de Finanzas suman ₡119.414.681,08, mes por
      // mes— pero son dos cálculos distintos, y en una matriz la fila tiene que cerrar sola: si
      // el total no es la suma de sus celdas, el lector no sabe a cuál de los dos creerle.
      total: sumarMontos(
        serieEnElEje(eje, (p.meses ?? []).map((x) => ({ periodo: x.periodo, monto: x.gasto }))),
      ),
      papel: "detalle" as const,
    })),
  );
  if (conVentana) return [...filas, filaDeMovimientos(meses)];

  // Un mes sin presupuesto deja la celda en HUECO, no en cero: nadie autorizó ₡0,00, es que
  // nadie autorizó nada. Es la misma distinción que la lista vertical hacía con su guion.
  const sinPresupuesto = (i: number) => meses[i]!.estado === "SIN_PRESUPUESTO";
  const presupuesto = meses.map((m, i) => (sinPresupuesto(i) ? "" : m.presupuesto));
  const disponible = meses.map((m, i) => (sinPresupuesto(i) ? "" : m.disponible));
  filas.push({
    clave: "medida-presupuesto",
    etiqueta: "Presupuesto",
    sub: "del área, por mes",
    montos: presupuesto,
    total: sumarMontos(presupuesto),
    papel: "medida",
  });
  filas.push({
    clave: "medida-disponible",
    etiqueta: "Disponible",
    sub: "presupuesto − gastado",
    montos: disponible,
    total: sumarMontos(disponible),
    papel: "medida",
    rojoSiNegativo: true,
  });
  filas.push(filaDeMovimientos(meses));
  return filas;
}

/**
 * Las filas de la matriz de «Mi ingreso»: una por partida, y la meta al pie.
 *
 * El ingreso se mide AL REVÉS que el gasto: la diferencia positiva es buena. Por eso la fila que
 * se pinta en rojo es la que queda POR DEBAJO de la meta.
 */
export function filasDeMiIngreso(
  meses: {
    periodo: string;
    meta: string;
    real: string;
    movs: number;
    diferencia: string;
    estado: string;
  }[],
  partidas: {
    clasificacion_id: string;
    clasificacion: string;
    concepto: string;
    total: string;
    serie?: { periodo: string; monto: string; movs?: number }[];
  }[],
  conVentana: boolean,
  /** La meta de cada partida en el rango, por id. Vacío = no hay ninguna declarada. */
  metas: Map<string, string> = new Map(),
): FilaDeMatriz[] {
  const eje = meses.map((m) => m.periodo);
  const filas: FilaDeMatriz[] = porMonto(
    partidas.map((p) => ({
      clave: p.clasificacion_id,
      etiqueta: p.clasificacion,
      sub: p.concepto,
      movs: (p.serie ?? []).reduce((suma, punto) => suma + (punto.movs ?? 0), 0),
      // Con la ventana de días puesta no se mide contra la meta, por lo mismo que la fila del
      // pie: se autoriza por MES COMPLETO.
      meta: conVentana ? undefined : metas.get(p.clasificacion_id) || undefined,
      montos: serieEnElEje(eje, p.serie ?? []),
      // Acá NO es un adorno: el `total` que trae la serie del ingreso viene en cero —es un
      // cálculo de tendencia, no la suma del rango— y la columna del total de cada partida
      // cerraba el año en 0 con tres montos de nueve cifras a la izquierda.
      total: sumarMontos(serieEnElEje(eje, p.serie ?? [])),
      papel: "detalle" as const,
    })),
  );
  if (conVentana) return [...filas, filaDeMovimientos(meses)];

  const sinMeta = (i: number) => meses[i]!.estado === "SIN_META";
  const meta = meses.map((m, i) => (sinMeta(i) ? "" : m.meta));
  const diferencia = meses.map((m, i) => (sinMeta(i) ? "" : m.diferencia));
  filas.push({
    clave: "medida-meta",
    etiqueta: "Meta",
    sub: "de sus partidas, por mes",
    montos: meta,
    total: sumarMontos(meta),
    papel: "medida",
  });
  filas.push({
    clave: "medida-diferencia",
    etiqueta: "Diferencia",
    sub: "ingresó − meta",
    montos: diferencia,
    total: sumarMontos(diferencia),
    papel: "medida",
    rojoSiNegativo: true,
    favorSiPositivo: true,
  });
  filas.push(filaDeMovimientos(meses));
  return filas;
}

/**
 * Cuántos movimientos trae cada mes.
 *
 * Es la única columna del mes a mes vertical que NO es plata, y la que decía si un mes flojo es
 * flojo de verdad o es que todavía no entró nada: un mes con ₡0,00 y 0 movimientos está vacío;
 * uno con ₡0,00 y 40 movimientos tiene un problema de clasificación. Va al final y rotulada,
 * porque entre filas de dinero un número suelto se lee como dinero.
 *
 * Se dibuja también con la ventana de días puesta: ahí es justo lo que dice cuánto cabe en esos
 * días.
 */
function filaDeMovimientos(meses: { movs: number }[]): FilaDeMatriz {
  const montos = meses.map((m) => String(m.movs));
  return {
    clave: "medida-movs",
    etiqueta: "Movimientos",
    sub: "cantidad, no monto",
    montos,
    total: sumarMontos(montos),
    papel: "medida",
    esConteo: true,
  };
}

/**
 * El monto de una celda CON SU SIGNO.
 *
 * `montoDeCelda` se escribió para la matriz de carga, donde ningún monto puede ser negativo, y
 * descansa en `montoACentimos`, que limpia el texto con `replace(/[^\d.,]/g, "")`: **se come el
 * menos**. Acá hay dos filas que viven de ser negativas —el disponible de un área que se pasó, la
 * diferencia de un mes que no llegó a la meta—, y una celda roja que dice «12 217 851,39» sin el
 * signo afirma lo contrario de lo que pasó.
 *
 * Es el mismo defecto que el 16-dic dejó a un área pasada 737 % diciendo que tenía ₡31,8 M
 * disponibles, ahí porque el «−» se envolvía a otra línea. El signo no es decoración.
 */
export function montoConSigno(monto: string): string {
  const negativo = monto.trim().startsWith("-");
  const cuerpo = montoDeCelda(negativo ? monto.trim().slice(1) : monto);
  return negativo ? `-${cuerpo}` : cuerpo;
}
