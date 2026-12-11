/**
 * Formateadores de dominio (montos, fechas, períodos) para el módulo Bancos.
 *
 * Los montos del backend llegan como STRING decimal (nunca float, ver CLAUDE.md).
 * Aquí se convierten a número SOLO para presentación; no se hace aritmética de
 * negocio en el cliente. Para alinear columnas usar siempre `tabular-nums`.
 */

const CRC = new Intl.NumberFormat("es-CR", {
  style: "currency",
  currency: "CRC",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

const USD = new Intl.NumberFormat("es-CR", {
  style: "currency",
  currency: "USD",
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

const PLAIN = new Intl.NumberFormat("es-CR", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
});

/**
 * El tipo de cambio: al menos 2 decimales, hasta 6.
 *
 * Los dos extremos importan. El TC del mes es el PROMEDIO de tres cotizaciones y casi nunca es
 * exacto —456,673333—, así que recortarlo a dos o cuatro decimales descuadra cada monto en dólares
 * del mes: por eso el máximo es 6 (mig 0119). Y el mínimo es 2 porque el backend manda el valor sin
 * ceros de relleno, así que un TC de 452,60 llega como «452.6» y un tipo de cambio con un solo
 * decimal se lee como un error de carga.
 */
const TIPO_CAMBIO = new Intl.NumberFormat("es-CR", {
  minimumFractionDigits: 2,
  maximumFractionDigits: 6,
});

export type Moneda = "CRC" | "USD";

/** Formatea un tipo de cambio conservando sus decimales significativos (2 a 6). */
export function formatTipoCambio(value: string | null | undefined): string {
  if (value === null || value === undefined || value === "") return "—";
  const n = Number(value);
  if (!Number.isFinite(n)) return "—";
  return TIPO_CAMBIO.format(n);
}

/** Convierte un decimal-string del backend a número; "" / null -> 0. */
export function toNumber(value: string | null | undefined): number {
  if (value === null || value === undefined || value === "") return 0;
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
}

/** Formatea un monto (string decimal) con símbolo de moneda. */
export function formatMoneda(value: string | null | undefined, moneda: Moneda = "CRC"): string {
  const n = toNumber(value);
  return moneda === "USD" ? USD.format(n) : CRC.format(n);
}

/** Formatea un monto sin símbolo (para columnas de tabla con cabecera de moneda). */
export function formatMonto(value: string | null | undefined): string {
  return PLAIN.format(toNumber(value));
}

/**
 * Montos que ESCRIBE una persona (campos de formulario). Se trabaja en céntimos enteros para
 * que no aparezca el arrastre del punto flotante, y se separa el valor legible (con separador
 * de miles) del valor que viaja a la API (decimal plano, como espera el backend).
 */

/**
 * Parsea un monto tecleado a céntimos. Tolera los formatos que una persona escribe de verdad:
 * "1 234,56" (es-CR, incluido el espacio duro que produce Intl), "1.234,56", "1234.56", "450000".
 * El último separador cuenta como decimal SOLO si le siguen 1 o 2 dígitos; si no, es de miles
 * (así "480.000" son cuatrocientos ochenta mil, no 480).
 */
export function montoACentimos(texto: string | null | undefined): number {
  const limpio = String(texto ?? "").replace(/[^\d.,]/g, "");
  if (!limpio) return 0;
  const sep = Math.max(limpio.lastIndexOf(","), limpio.lastIndexOf("."));
  let entero = limpio;
  let decimales = "";
  if (sep >= 0) {
    const cola = limpio.slice(sep + 1);
    if (/^\d{1,2}$/.test(cola)) {
      entero = limpio.slice(0, sep);
      decimales = cola;
    }
  }
  entero = entero.replace(/[.,]/g, "");
  const n = Number(`${entero || "0"}.${(decimales || "0").padEnd(2, "0")}`);
  return Number.isFinite(n) ? Math.round(n * 100) : 0;
}

/** Céntimos → decimal plano para la API ("39823009" → "398230.09"). Nunca localizado. */
export function centimosAPlano(centimos: number): string {
  return (centimos / 100).toFixed(2);
}

/** Céntimos → texto legible para mostrar en el campo ("39823009" → "398 230,09"). */
export function centimosALegible(centimos: number): string {
  return PLAIN.format(centimos / 100);
}

/** Normaliza lo que escribió la persona al decimal plano que espera la API ("" → ""). */
export function montoParaApi(texto: string | null | undefined): string {
  const t = String(texto ?? "").trim();
  return t === "" ? "" : centimosAPlano(montoACentimos(t));
}

/** Reformatea lo que escribió la persona a texto legible; deja vacío si estaba vacío. */
export function montoLegible(texto: string | null | undefined): string {
  const t = String(texto ?? "").trim();
  return t === "" ? "" : centimosALegible(montoACentimos(t));
}

/**
 * Parsea un TIMESTAMP del backend a Date; null si no se entiende.
 *
 * ── POR QUÉ NO ALCANZA CON `new Date(iso)` ─────────────────────────────────
 *
 * El backend formatea los timestamps con `to_char(..., 'YYYY-MM-DD"T"HH24:MI:SSOF')` (17 endpoints
 * hoy), y el patrón `OF` de Postgres emite el desfase SIN minutos cuando son cero: «+00», «-06».
 * Eso NO es ISO 8601 válido y `new Date()` devuelve **NaN**:
 *
 *     new Date("2026-09-10T18:50:23+00")     -> NaN
 *     new Date("2026-09-10T18:50:23+00:00")  -> ok
 *
 * El síntoma es traicionero porque no es un error: la pantalla muestra «nunca» o el texto crudo,
 * como si el dato no existiera. Acá se completan los minutos del desfase antes de parsear.
 */
export function aFechaHora(iso: string | null | undefined): Date | null {
  const s = String(iso ?? "").trim();
  if (!s) return null;
  // «+00» / «-06» al final -> «+00:00» / «-06:00». Con minutos ya presentes o con «Z», no toca nada.
  const normalizado = s.replace(/([+-]\d{2})$/, "$1:00");
  const d = new Date(normalizado);
  return Number.isNaN(d.getTime()) ? null : d;
}

/** Formatea un timestamp del backend a fecha y hora local (es-CR). "" si no se entiende. */
export function formatFechaHora(iso: string | null | undefined): string {
  const d = aFechaHora(iso);
  if (!d) return "";
  return d.toLocaleString("es-CR", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/** Formatea una fecha ISO (YYYY-MM-DD) a formato local corto, sin zona horaria. */
export function formatFecha(iso: string | null | undefined): string {
  if (!iso) return "—";
  // Parseo manual para evitar corrimientos por zona horaria (YYYY-MM-DD).
  const [y, m, d] = iso.split("T")[0]!.split("-");
  if (!y || !m || !d) return iso;
  return `${d}/${m}/${y}`;
}

/** Formatea un porcentaje (0.87 -> "87%"). Acepta string o número. */
export function formatPct(value: string | number | null | undefined): string {
  if (value === null || value === undefined || value === "") return "—";
  const n = typeof value === "string" ? Number(value) : value;
  if (!Number.isFinite(n)) return "—";
  // Confianza suele venir en 0..1; si viene 0..100 se respeta el número tal cual > 1.
  const pct = n <= 1 ? n * 100 : n;
  return `${Math.round(pct)}%`;
}

/**
 * Día de operación de Costa Rica en formato YYYY-MM-DD.
 *
 * El negocio opera en CR (UTC−6, sin horario de verano), así que el día hábil NO es el del
 * navegador ni el UTC: después de las 18:00 CR el UTC ya cambió de día y un vencimiento se
 * leería con un día de más. El backend usa la misma referencia
 * (`(now() AT TIME ZONE 'America/Costa_Rica')::date`), y así las dos capas coinciden.
 */
export function hoyCR(): string {
  return new Date(Date.now() - 6 * 60 * 60 * 1000).toISOString().slice(0, 10);
}

/** Período actual en formato YYYY-MM (mes en curso). */
export function periodoActual(): string {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, "0");
  return `${y}-${m}`;
}

/** Descompone "YYYY-MM" en { anio, mes } numéricos. */
export function partesPeriodo(periodo: string): { anio: number; mes: number } {
  const [y, m] = periodo.split("-");
  return { anio: Number(y), mes: Number(m) };
}

/** Compone { anio, mes } a "YYYY-MM". */
export function componerPeriodo(anio: number, mes: number): string {
  return `${anio}-${String(mes).padStart(2, "0")}`;
}

/**
 * Genera una lista de períodos YYYY-MM hacia atrás desde el actual.
 *
 * ES EL RESPALDO, NO LA LISTA BUENA. Inventa meses sin mirar la base, así que esconde los que
 * quedan fuera de la ventana y ofrece los que no existen. Se usa solo mientras el calendario real
 * de la empresa todavía no llegó, o cuando la empresa no tiene nada cargado. La lista de verdad la
 * arma `periodosDelSelector` con lo que devuelve `GET /bancos/periodos`.
 */
export function periodosRecientes(cantidad = 18): string[] {
  const out: string[] = [];
  const now = new Date();
  for (let i = 0; i < cantidad; i++) {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    out.push(componerPeriodo(d.getFullYear(), d.getMonth() + 1));
  }
  return out;
}

/** El mes de hoy como «YYYY-MM». */
export function mesDeHoy(): string {
  const d = new Date();
  return componerPeriodo(d.getFullYear(), d.getMonth() + 1);
}

/** Cuántos meses hay de `a` a `b`, ambos incluidos. Negativo si `b` es anterior. */
function mesesEntreInclusive(a: string, b: string): number {
  const [a1, m1] = a.split("-").map(Number);
  const [a2, m2] = b.split("-").map(Number);
  if (!a1 || !m1 || !a2 || !m2) return 0;
  return (a2 - a1) * 12 + (m2 - m1) + 1;
}

/**
 * La lista del selector de período de la barra: un rango CONTINUO desde el primer mes con dato
 * hasta hoy, del más reciente al más viejo.
 *
 * ── POR QUÉ CONTINUO Y NO «LOS MESES CON MOVIMIENTO» ────────────────────────────────────────
 *
 * Este selector gobierna 16 pantallas, y varias trabajan justamente sobre meses que todavía no
 * tienen movimiento: cargar el tipo de cambio del mes que arranca, cerrar un período contable,
 * mirar la nómina. Limitarlo a los meses con movimiento haría imposible cargar el tipo de cambio
 * de un mes nuevo. Los huecos se conservan solo donde importan: en Exportar.
 *
 * Y LLEGA HASTA HOY AUNQUE NO HAYA DATO, por lo mismo: el mes en curso casi nunca está cargado
 * todavía y es el que más se mira. Si la empresa tiene algo cargado MÁS ADELANTE que hoy, el
 * rango se estira hasta ahí en vez de esconderlo.
 */
export function periodosDelSelector(primero: string, ultimo: string, mesActual: string): string[] {
  // Sin calendario —empresa nueva, o la respuesta todavía en camino— se usa el respaldo.
  if (!primero || !mesActual) return periodosRecientes();
  const fin = ultimo > mesActual ? ultimo : mesActual;
  const n = mesesEntreInclusive(primero, fin);
  // Un rango imposible (fechas corruptas, un movimiento con año 1900) cae al respaldo conocido en
  // vez de truncarse a la mitad en silencio: 600 meses son 50 años.
  if (n <= 0 || n > 600) return periodosRecientes();

  const [anio, mes] = primero.split("-").map(Number);
  if (!anio || !mes) return periodosRecientes();
  const out: string[] = [];
  for (let i = 0; i < n; i++) {
    const d = new Date(anio, mes - 1 + i, 1);
    out.push(componerPeriodo(d.getFullYear(), d.getMonth() + 1));
  }
  return out.reverse();
}

/**
 * LOS NOMBRES DE LOS MESES DEL SISTEMA. Índice 0 = enero, así que se lee `MESES[mes - 1]`.
 *
 * **«Setiembre» y no «Septiembre»**: es la forma corriente en Costa Rica y la que el backend ya
 * usaba en los avisos y en los encabezados de los reportes. Hasta el 27-nov-2026 acá decía
 * «Septiembre», y un aviso del servidor —«Julio y Setiembre están cargados pero sin clasificar del
 * todo»— quedaba a dos centímetros de la fila «Septiembre 2026» de la misma tabla.
 *
 * **ESTÁ EXPORTADO PORQUE HABÍA SEIS COPIAS.** Análisis, Cierre contable, Responsabilidades,
 * Ausencias, Corridas y el Dashboard de RRHH tenían cada uno la suya, y para el 27-nov-2026 TRES
 * decían «Setiembre» y TRES «Septiembre»: la misma app mostraba las dos formas según la pantalla
 * que se abriera. Una lista repetida no se mantiene; se separa. Si hace falta el nombre de un mes,
 * se importa de acá.
 */
export const MESES = [
  "Enero",
  "Febrero",
  "Marzo",
  "Abril",
  "Mayo",
  "Junio",
  "Julio",
  "Agosto",
  "Setiembre",
  "Octubre",
  "Noviembre",
  "Diciembre",
];
/**
 * «2026-09» → «Setiembre 2026». Es LA etiqueta de período del sistema.
 *
 * Hasta el 30-nov-2026 había una segunda en `cxp/dominioResponsabilidad`, y la de allá manejaba
 * mejor la basura: con un período ilegible devolvía el texto tal cual, mientras que esta lo
 * repetía con el año pegado —«2026-ZZ» salía **«2026-ZZ 2026»**— o, sin guión, con un NaN
 * —«basura» salía **«basura NaN»**—. Al quedarse una sola se absorbió la buena: unificar no
 * puede costar una regresión.
 */
export function etiquetaPeriodo(periodo: string): string {
  const { anio, mes } = partesPeriodo(periodo);
  const nombre = MESES[mes - 1];
  if (!nombre || !Number.isFinite(anio)) return periodo;
  return `${nombre} ${anio}`;
}

/**
 * Último día de un período «YYYY-MM», en ISO. Sirve para convertir un mes en un rango cerrado.
 *
 * `new Date(anio, mes, 0)` da el último día del mes ANTERIOR al índice, y como `mes` ya viene en
 * base 1, eso es exactamente el último del mes pedido — incluidos febrero y los bisiestos, sin
 * tabla de 30/31 que mantener. Se arma con partes locales y no con `toISOString()`, que convierte
 * a UTC y en Costa Rica (−06) devolvería el día anterior.
 */
export function finDeMes(periodo: string): string {
  const { anio, mes } = partesPeriodo(periodo);
  const dia = new Date(anio, mes, 0).getDate();
  return `${String(anio).padStart(4, "0")}-${String(mes).padStart(2, "0")}-${String(dia).padStart(2, "0")}`;
}


/**
 * Normaliza texto para buscar y comparar: minúsculas y sin tildes ("Depósito" ≡ "deposito").
 * Lo usan los filtros del catálogo y de la bandeja: nadie escribe las tildes al buscar.
 */
export function sinTildes(s: string): string {
  return s.toLowerCase().normalize("NFD").replace(/[̀-ͯ]/g, "");
}
