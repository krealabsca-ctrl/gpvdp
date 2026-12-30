/**
 * Cliente tipado del módulo BANCOS (Fase 1).
 *
 * Node NO está disponible en este entorno, así que NO se corre `gen:api`
 * (openapi-typescript). Igual que se hizo con `auth.ts`, los tipos se
 * mirrorean A MANO desde `openapi/openapi-bancos.yaml` (fuente de verdad) y las
 * funciones usan `apiFetch` de `client.ts` (que ya inyecta el Bearer scopeado a
 * la empresa activa y maneja 401/refresh + ApiError).
 *
 * Convención de montos: el backend envía decimales como STRING (nunca float).
 * Aquí se conservan como string; el formateo a número vive en lib/format.ts.
 */

import { apiFetch } from "@/api/client";
import type { Moneda } from "@/lib/format";

// ---------------------------------------------------------------------------
// Tipos (mirror de components.schemas del OpenAPI)
// ---------------------------------------------------------------------------

export type EstadoClasificacion = "NO_IDENTIFICADO" | "AUTO" | "REVISADO";
export type Tipo = "DEBITO" | "CREDITO";
export type AplicaA = "DEBITO" | "CREDITO" | "MIXTO";
export type EstadoDuplicado = "NUEVO" | "DUPLICADO_REAL" | "REIMPORTACION";
export type FuenteTC = "BCCR" | "MANUAL";
export type EstadoTC = "PROVISIONAL" | "CONGELADO";

export interface CuentaBancaria {
  id: string;
  alias: string;
  banco: string;
  iban: string;
  moneda: Moneda;
  /** Una cuenta desactivada conserva su historia pero no aparece en el importador. */
  activo: boolean;
  /** Cuenta de fondos reservados: lo que se paga desde acá no entra en el flujo normal del cronograma. */
  es_reserva: boolean;
}

export interface BancoItem {
  id: string;
  nombre: string;
  activo: boolean;
}

/** Lo que cuelga de una cuenta. Decide si se puede eliminar o solo desactivar. */
export interface UsoDeCuenta {
  movimientos: number;
  importaciones: number;
  saldos: number;
  actas: number;
  partidas: number;
}

/** Campos a corregir de una cuenta. Lo que no se manda, no se toca. */
export interface CambioDeCuenta {
  alias?: string;
  iban?: string;
  moneda?: Moneda;
  banco_id?: string;
  /** La cuenta guarda fondos reservados: lo que sale de acá no entra en el flujo normal del cronograma. */
  es_reserva?: boolean;
}

/** Qué arrastró una fusión del catálogo. Se muestra al usuario: es irreversible. */
export interface ResumenFusion {
  origen: string;
  destino: string;
  movimientos: number;
  reglas: number;
  documentos_cxp: number;
  gastos_proveedor: number;
  vales_caja_chica: number;
  proveedores: number;
  clasificaciones: number;
  subclasificaciones: number;
}

export interface CuentaInput {
  banco_id: string;
  alias: string;
  iban?: string;
  moneda: Moneda;
}

export interface ResumenImportacion {
  leidas: number;
  nuevas: number;
  duplicados_reales: number;
  reimportacion: number;
  /** Líneas con problemas de integridad §19 que no se insertan. */
  invalidas: number;
}

export interface MovimientoPreview {
  natural_key: string;
  fecha: string;
  documento: string;
  descripcion: string;
  debito: string;
  credito: string;
  moneda: Moneda;
  indice_ocurrencia: number;
  estado_duplicado: EstadoDuplicado;
  /** Problemas de integridad §19 de esta línea (vacío = línea sana; no se importa si tiene). */
  advertencias: string[];
}

export interface PreviewResult {
  importacion_id: string;
  banco: string;
  iban_archivo: string;
  resumen: ResumenImportacion;
  movimientos: MovimientoPreview[];
  /** Avisos a nivel de archivo (líneas inválidas, cuenta USD sin TC). */
  advertencias: string[];
}

// --- Parámetros por empresa (Fase D) ---
export interface Parametros {
  tolerancia_traslado: string;
  tolerancia_traslado_pct: string;
  cierre_bloqueante: boolean;
}

// --- Sync BCCR (Fase D) ---
export interface ResultadoSync {
  fecha: string;
  indicador: string;
  valor: string;
  exito: boolean;
  omitido: boolean;
  mensaje: string;
}
export interface BCCRSyncLog {
  fecha: string;
  indicador: string;
  valor: string;
  exito: boolean;
  mensaje: string;
  creado_en: string;
}
export interface UltimoSync {
  sincronizado: boolean;
  log?: BCCRSyncLog;
}

export interface ConfirmarResult {
  importacion_id: string;
  insertados: number;
}

// --- Reversa de una CARGA entera (mig 0085) ---
//
// La unidad que se revierte es la importación, no la fecha: es la regla textual del Director
// Financiero («del día 20 hacia atrás todo está bien y el 21 agregué mal los bancos»). Revertir es
// `incluido = false` en los movimientos que trajo ESE archivo; nunca un borrado.

export type EstadoImportacion =
  | "CARGADA"
  | "PREVISUALIZADA"
  | "CONFIRMADA"
  | "CERRADA"
  | "REVERTIDA";

/**
 * Lo que YA se apoya en los movimientos de una carga y por eso impide sacarla de los libros.
 *
 * La pantalla NO re-deriva nada de acá: el servidor manda `razon_no_revertir` ya redactado con la
 * MISMA regla que aplica al revertir. Los conteos se muestran solo como detalle.
 */
export interface BloqueosReversa {
  cobros_cxc: number;
  planillas_cxc: number;
  avisos_sin_resolver: number;
  responsabilidades: number;
  /**
   * Movimientos que son el PAGO de una factura de CxP ya conciliada. No estaba en el contrato
   * original: lo agregó la revisión del backend al encontrar que revertir dejaba la factura
   * CONCILIADA contra plata que ya no estaba en los libros.
   */
  facturas_cxp: number;
  traslados_emparejados: number;
  /** Meses «YYYY-MM» ya cerrados donde cae algún movimiento de la carga. */
  periodos_cerrados: string[];
  /** Meses «YYYY-MM» con acta de conciliación FIRMADA de esa cuenta. */
  actas_firmadas: string[];
}

/** Una carga en el listado, con todo lo que hace falta para decidir sin abrir otra pantalla. */
export interface ImportacionItem {
  id: string;
  cuenta_bancaria_id: string;
  banco: string;
  /** "" si la cuenta no tiene alias. */
  cuenta_alias: string;
  /** Moneda de la CUENTA: los totales de abajo están en ella. */
  moneda: Moneda;
  nombre_archivo: string;
  estado: EstadoImportacion;
  creado_por: string;
  creado_por_nombre: string;
  creado_en: string;
  /** Cuántas filas trajo la carga (0 también se lista). */
  movimientos: number;
  /** Cuántas de esas NO suman hoy (por esta reversa o por cualquier otra corrección). */
  excluidos: number;
  clasificados: number;
  /** Suma de TODO lo que trajo el archivo, incluido lo ya excluido. Decimal-string. */
  total_debitos: string;
  total_creditos: string;
  /** Rango de fechas de sus movimientos; "" si la carga no trajo ninguno. */
  fecha_desde: string;
  fecha_hasta: string;
  revertida: boolean;
  revertida_en: string;
  revertida_por: string;
  revertida_por_nombre: string;
  motivo_reversa: string;
  bloqueos: BloqueosReversa;
  puede_revertir: boolean;
  /**
   * Falso incluso en una carga revertida cuando el mes se cerró o se firmó el acta DESPUÉS de la
   * reversa: devolver esa plata rompería el cierre. En ese caso `razon_no_revertir` explica el
   * bloqueo del DESHACER, no el de revertir.
   */
  puede_deshacer_reversa: boolean;
  /** Ya redactado por el servidor; "" cuando se puede revertir. Se muestra tal cual. */
  razon_no_revertir: string;
}

export interface ListaImportaciones {
  items: ImportacionItem[];
  /** Total REAL de la empresa (o de la cuenta filtrada), no el de la página. */
  total: number;
  page: number;
  page_size: number;
}

export interface FiltrosImportaciones {
  /** Vacío/ausente = todas las cuentas de la empresa. */
  cuenta_bancaria_id?: string;
  page?: number;
  page_size?: number;
}

// --- Cargar histórico (mig 0087) ---
//
// Un archivo con VARIAS cuentas y VARIOS meses que CREA los movimientos con su partida ya puesta.
// Es lo contrario de «Traer la clasificación desde Excel», que solo pinta la partida sobre lo que ya
// está cargado. Se sube, se mira el plan, y recién entonces se confirma.

/** Un nombre de cuenta que el archivo trae y que no existe (o no sirve) en la empresa. */
export interface CuentaNoResuelta {
  /** El texto tal cual venía en la celda: es lo que hay que ir a crear. */
  nombre_en_archivo: string;
  filas: number;
  /** Ubica el problema en el Excel sin contar filas a mano. */
  primera_linea: number;
  /** Distingue «no existe» de «está desactivada» y de «hay dos iguales»: se arreglan distinto. */
  motivo: string;
}

/** Una fila que no se pudo leer, con el texto original que no se entendió. */
export interface ErrorFilaHistorico {
  linea: number;
  motivo: string;
  texto: string;
}

/** Lo que el archivo trae para UNA cuenta. Montos como string decimal. */
export interface ResumenCuentaHistorico {
  cuenta_bancaria_id: string;
  cuenta: string;
  banco: string;
  moneda: Moneda;
  /** Las grafías con que el archivo nombró esta cuenta (el alias y su IBAN caen en la misma). */
  nombres_en_archivo: string[];
  filas: number;
  fecha_desde: string;
  fecha_hasta: string;
  /** Meses «YYYY-MM» que toca esta cuenta, ordenados. */
  meses: string[];
  /** De TODAS las filas del archivo para esta cuenta. */
  total_debitos: string;
  total_creditos: string;
  /**
   * Solo de lo que VA A ENTRAR (descontando lo que ya está). En una re-subida los dos pares dicen
   * cosas distintas, y el número que hay que mirar antes de confirmar es cuánta plata entra.
   */
  debitos_nuevos: string;
  creditos_nuevos: string;
  nuevas: number;
  /** Lo que NO se va a insertar porque esa huella ya cuenta plata en los libros. */
  ya_existen: number;
  /** El archivo no dice partida (celda vacía o «Sin clasificar»). */
  sin_partida: number;
  /** El archivo nombra una partida que no está en el catálogo: se cargan igual, sin partida. */
  partida_desconocida: number;
  /** Cuenta en dólares cuyo monto en colones queda provisional hasta registrar el TC del mes. */
  sin_tipo_cambio: number;
  /** Solo al confirmar. */
  importacion_id: string;
  insertados: number;
}

export interface TotalesHistorico {
  /** Filas de MOVIMIENTO: la decoración del reporte no cuenta acá. */
  filas: number;
  /** Banda de partida, «Subtotal …», «TOTAL · N» y el pie. NO son errores. */
  lineas_de_formato: number;
  nuevas: number;
  ya_existen: number;
  sin_partida: number;
  partida_desconocida: number;
  sin_cuenta: number;
  errores: number;
  total_debitos: string;
  total_creditos: string;
  fecha_desde: string;
  fecha_hasta: string;
}

/** Qué va a pasar (o qué pasó) con el archivo entero. */
export interface PlanHistorico {
  carga_id: string;
  nombre_archivo: string;
  /** Se lee UNA hoja; `hojas` son todas las del libro, porque callarlo esconde trabajo. */
  hoja: string;
  hojas: string[];
  totales: TotalesHistorico;
  cuentas: ResumenCuentaHistorico[];
  /** Lo que hay que crear antes de volver a subir. */
  cuentas_no_resueltas: CuentaNoResuelta[];
  /** Nombres de partida que el archivo trae y el catálogo no tiene. */
  partidas_faltantes: string[];
  errores: ErrorFilaHistorico[];
  /** La lista de errores se recortó; el contador de `totales` es el real. */
  errores_truncados: boolean;
  /** false = fue una previsualización y no se escribió nada. */
  aplicado: boolean;
  insertados: number;
  /** Una frase con lo que hay que mirar antes de confirmar (vacío = nada que advertir). */
  aviso: string;
}

// --- Sacar un movimiento de los libros (mig 0093) ---

/** Un movimiento fuera de los libros por decisión de alguien, con su rastro. */
export interface MovimientoExcluido {
  id: string;
  fecha: string;
  documento: string;
  debito: string;
  credito: string;
  descripcion: string;
  cuenta: string;
  banco: string;
  motivo: string;
  excluido_por: string;
  excluido_en: string;
  incluido: boolean;
}

export interface LadoDuplicado {
  id: string;
  documento: string;
  descripcion: string;
}

/**
 * Dos movimientos que podrían ser el mismo hecho cargado dos veces.
 *
 * Trae las SEÑALES, no un veredicto: el sistema propone y una persona decide. Está medido por qué
 * — la regla de «mismos cuatro dígitos» a secas devolvía 84 pares que eran comisiones legítimas.
 */
export interface ParDuplicado {
  fecha: string;
  monto: string;
  es_debito: boolean;
  cuenta: string;
  banco: string;
  a: LadoDuplicado;
  b: LadoDuplicado;
  /** Los últimos cuatro dígitos del consecutivo coinciden. */
  mismos_ultimos_4: boolean;
  /** El consecutivo cambió de largo: huella de un cambio de formato del banco. */
  largo_distinto: boolean;
  /** La descripción cambió. Dos movimientos legítimos iguales traen la MISMA. */
  descripcion_distinta: boolean;
  /** Cuántas de las tres se cumplen (0 a 3). Lo cuenta el servidor. */
  senales: number;
}

export interface RespuestaDuplicados {
  pares: ParDuplicado[];
  total: number;
  /** Cuántos cumplen las TRES señales: es el número por el que se pregunta al abrir. */
  con_las_tres: number;
}

// --- Reemisiones del banco (mig 0118) ---
//
// El banco manda OTRA VEZ el mismo hecho, otro día y con otra descripción, conservando el
// consecutivo. No lo agarra el detector de duplicados —ese busca el mismo día con consecutivos
// distintos, lo contrario— y los dos no pueden quedarse: el monto estaría dos veces en los libros.

/** Un lado del par, con lo que hace falta para decidir cuál dejar vigente. */
export interface LadoReemision {
  id: string;
  fecha: string;
  documento: string;
  descripcion: string;
  /** «Concepto › Clasificación» ya armado por el servidor, o vacío si no está clasificado. */
  clasificacion: string;
  estado_clasificacion: string;
  incluido: boolean;
}

/**
 * Un par que PODRÍA ser el mismo hecho reemitido.
 *
 * `dias_entre` es la señal que más separa el grano de la paja y por eso se muestra: las
 * recurrencias legítimas con el mismo consecutivo caen a 7, 14, 28 o 30 días; una reemisión del
 * banco cae al día siguiente.
 */
export interface CandidatoReemision {
  monto: string;
  es_debito: boolean;
  cuenta: string;
  banco: string;
  dias_entre: number;
  anterior: LadoReemision;
  posterior: LadoReemision;
}

/** Un enlace ya hecho: cuál cuenta y cuál salió de los libros. */
export interface Reemision {
  monto: string;
  es_debito: boolean;
  cuenta: string;
  banco: string;
  vigente: LadoReemision;
  reemplazado: LadoReemision;
  motivo: string;
  enlazado_por: string;
  enlazado_en: string;
  /** Los dos terminaron con la misma partida. NO dice que la heredó: también es cierto cuando ya venían iguales. */
  misma_clasificacion: boolean;
}

// --- Dividir un movimiento entre partidas (mig 0094) ---

/** Una de las caras de un movimiento repartido. */
export interface ParteMovimiento {
  id: string;
  /** Distingue el movimiento original de las partes que se le apartaron. */
  es_principal: boolean;
  monto: string;
  es_debito: boolean;
  concepto: string;
  clasificacion: string;
  motivo: string;
  incluido: boolean;
}

/**
 * El reparto de un movimiento: el hecho bancario (uno) y sus partes.
 *
 * `monto_antes_de_dividir` y `suma_de_las_partes` viajan JUNTOS para que la pantalla pueda MOSTRAR
 * la invariante en vez de prometerla: si alguna vez difieren, se ve.
 */
export interface DivisionMovimiento {
  movimiento_id: string;
  /**
   * «DIV-A3F2B1C4»: nombra al reparto. Es el MISMO que sale en la parrilla y en la columna
   * «Reparto» del .xlsx, y lo manda el servidor justamente para que no haya dos formatos.
   */
  codigo: string;
  /** El hecho bancario no se reparte: misma fecha, consecutivo y descripción en todas las partes. */
  fecha: string;
  documento: string;
  descripcion: string;
  partes: ParteMovimiento[];
  monto_antes_de_dividir: string;
  suma_de_las_partes: string;
  /** Lo calcula el servidor: las partes siguen sumando lo que trajo el banco. */
  cuadra: boolean;
}

export interface ResultadoReversa {
  importacion_id: string;
  estado: EstadoImportacion;
  /** Cuántos movimientos salieron de los libros AHORA. */
  excluidos: number;
  total_debitos: string;
  total_creditos: string;
  moneda: Moneda;
  motivo: string;
  revertida_en: string;
}

export interface ResultadoDeshacerReversa {
  importacion_id: string;
  estado: EstadoImportacion;
  /** Cuántos movimientos volvieron a los libros. */
  reincluidos: number;
  total_debitos: string;
  total_creditos: string;
  moneda: Moneda;
}

export interface MovimientoRow {
  id: string;
  fecha: string;
  documento: string;
  descripcion: string;
  /**
   * La referencia larga de Davivienda (la del SINPE), que el banco esconde DENTRO de la
   * descripción. La deriva el servidor con la misma función que el exportador, así el número que
   * el equipo cruza contra su recibo es el mismo en el .xlsx y en la pantalla.
   *
   * VACÍO en todo lo que no es Davivienda: BN, BAC, BCR, Banco Popular y Promerica no publican esa
   * referencia. Quien la muestre tiene que explicar el blanco, no dejarlo parecer una falla.
   */
  consecutivo_largo: string;
  banco: string;
  cuenta: string;
  debito: string;
  credito: string;
  moneda: Moneda;
  monto_crc: string;
  concepto_id: string | null;
  concepto: string;
  clasificacion_id: string | null;
  clasificacion: string;
  estado_clasificacion: EstadoClasificacion;
  confianza: string | null;
  es_traslado: boolean;
  /**
   * Falso cuando el movimiento quedó excluido del cuadre (típicamente una importación duplicada que
   * se revirtió). La fila SE SIGUE MOSTRANDO —es la convención del proyecto: el dinero filtra, las
   * filas se muestran y se marcan— pero su monto ya no suma. Hay que pintarlo en la fila: si solo se
   * avisa en general («N no suman»), nadie sabe CUÁL es y el monto se lee como plata que entró.
   */
  incluido: boolean;
  /**
   * No vacío = este movimiento tiene un aviso sin resolver (de quien sea: avisar otra vez daría
   * 409). Solo lo llena la consulta por segmento; en la hoja de trabajo llega vacío.
   *
   * Es el MOTIVO solo si `reporte_abierto_propio` es true (el aviso es de esta persona y no es un
   * faltante). Si es false, es un texto genérico del servidor: el motivo de otra persona no viaja.
   */
  reporte_abierto?: string;
  /** Distingue los dos casos de `reporte_abierto`. Ausente cuando no hay aviso abierto. */
  reporte_abierto_propio?: boolean;
  /**
   * El último aviso RESUELTO que hizo ESTA persona sobre el movimiento, sin contar faltantes (solo en
   * la consulta por segmento). Viene SOLO cuando no hay `reporte_abierto`: el abierto es lo vigente y
   * manda.
   */
  aviso_resuelto?: AvisoResuelto;
  /**
   * La FACTURA que este movimiento pagó, cuando la conciliación por huella los enlazó.
   *
   * Ausente = este débito no está enlazado a ninguna factura de CxP (la enorme mayoría: un pago de
   * planilla, una comisión, un traslado). Ausente NO significa «no se pudo»: significa que no hay
   * enlace, y la pantalla no debe sugerir otra cosa.
   */
  pago_cxp?: PagoCxPDeMovimiento;
  /**
   * Este pago YA estaba aplicado en el sistema ANTERIOR.
   *
   * No es lo mismo que `pago_cxp`: aquel dice qué factura del ERP cerró el movimiento, y esto dice
   * «alguien ya lo resolvió afuera» — más débil y más honesto, porque no inventa un enlace que
   * nadie verificó. El movimiento sigue visible: la plata salió del banco igual.
   */
  sello_externo?: SelloExterno;
  /**
   * Este movimiento participa de un REPARTO: o es el original al que se le apartó algo, o es una
   * de las partes apartadas.
   *
   * Ausente en casi todos. La relación existía desde la migración 0094 y ninguna lista la mostraba:
   * una parte se veía idéntica a un movimiento normal, y la única forma de enterarse era abrir el
   * panel de división de esa fila.
   */
  division?: DivisionDeMovimiento;
}

/** La huella de un reparto en una fila. Todas sus caras comparten `codigo`. */
export interface DivisionDeMovimiento {
  /** «DIV-A3F2B1C4». Lo comparten todas las caras del mismo reparto. */
  codigo: string;
  /** El movimiento original, para poder ir a él desde cualquier parte. */
  principal_id: string;
  /** true = a esta fila la apartaron de otra; false = a esta le apartaron algo. */
  es_parte: boolean;
  /** Cuántas caras vivas tiene el reparto, contando el principal. */
  partes: number;
  /** Lo que trajo el banco antes de repartirlo. */
  monto_original: string;
}

/** El sello «aplicado en el sistema anterior», con el renglón del reporte que lo explica. */
export interface SelloExterno {
  referencia: string;
  documento: string;
  tercero: string;
  /** YYYY-MM-DD, o "" si el reporte no traía fecha. */
  fecha_aplicado: string;
  /** Lo que el reporte decía; puede diferir del débito del banco. */
  monto_reportado: string;
}

/** Cuánto hay sellado y —lo que importa— cuánto queda sin explicar. */
export interface ResumenPagosExternos {
  sellados: number;
  monto_sellado: string;
  cargas: number;
  /** Débitos sin enlace al ERP y sin sello: el número que se quiere ver bajar. */
  pendientes: number;
  monto_pendiente: string;
}

/** El veredicto de una fila del reporte al cruzarla contra el banco. */
export interface ResultadoCruce {
  fila: {
    linea: number;
    referencia: string;
    documento: string;
    tercero: string;
    fecha: string;
    monto: string;
    nota: string;
    motivo?: string;
  };
  veredicto: "UNICO" | "VARIOS" | "SIN_MOVIMIENTO" | "ILEGIBLE";
  por?: "REFERENCIA" | "FECHA_Y_MONTO";
  movimiento_id?: string;
  candidatos: number;
  /** Calzó por referencia pero el monto no coincide. Se sella igual: es un hallazgo. */
  diferencia_monto?: string;
}

/** Lo que se muestra ANTES de confirmar la carga. */
export interface PrevisualizacionPagosExternos {
  filas: number;
  unicos: number;
  varios: number;
  sin_movimiento: number;
  ilegibles: number;
  con_diferencia: number;
  monto_a_marcar: string;
  /** Acotado a 500, y lo que NO calzó va primero: es lo único accionable. */
  detalle: ResultadoCruce[];
  antes: ResumenPagosExternos;
}

/** La factura que un movimiento bancario pagó, con lo mínimo para reconocerla en la fila. */
export interface PagoCxPDeMovimiento {
  documento_id: string;
  /**
   * El número de la factura, o la referencia del GRUPO («REM 002901») cuando el pago cubre varias
   * de un proveedor: ahí no hay una sola factura que nombrar, y mostrar la primera haría creer que
   * ese débito pagó solo esa.
   */
  consecutivo: string;
  proveedor: string;
  /** El código interno del pago («CXP-…» o «CXPR-…»), el mismo que viaja en el banco. */
  huella: string;
  /** Cuántas facturas cubre: 1 en un pago suelto, más en uno agrupado por proveedor. */
  facturas: number;
  /**
   * El TIPO DE GASTO de lo que se pagó, tal como está clasificado en CxP. Vacíos si la factura
   * todavía no se clasificó.
   *
   * En un pago AGRUPADO solo vienen con valor si TODAS las facturas comparten el mismo gasto: si
   * mezclan, no hay uno que describa el pago y mostrar cualquiera atribuiría la plata al rubro
   * equivocado.
   */
  concepto: string;
  clasificacion: string;
}

/** Cómo se cerró un aviso: la partida se corrigió, o estaba bien y se explica por qué. */
export type ResolucionAviso = "RECLASIFICADO" | "SIN_CAMBIO";

/** El último aviso resuelto de un movimiento, tal como lo ve la fila de «Mi partida». */
export interface AvisoResuelto {
  motivo: string;
  resolucion: ResolucionAviso;
  /** Puede venir vacía con RECLASIFICADO: la corrección se ve en la partida. */
  respuesta: string;
  /** RFC3339. */
  resuelto_en: string;
}

// --- Consulta por segmento (mig 0077) ---

/** Una partida que el rol consulta. */
export interface PartidaDelSegmento {
  clasificacion_id: string;
  clasificacion: string;
  concepto: string;
}

/** Una cuenta donde el segmento del rol recibe plata (para el filtro de la pantalla). */
export interface CuentaDelSegmento {
  id: string;
  banco: string;
  cuenta: string;
}

/** Hasta qué día está importada UNA cuenta del segmento (último día con movimientos incluidos). */
export interface CuentaCargadaHasta {
  id: string;
  banco: string;
  cuenta: string;
  /** YYYY-MM-DD. */
  cargado_hasta: string;
}

/**
 * Lo que ve el equipo de una partida: SOLO los créditos clasificados en las partidas de su alcance.
 *
 * Entre el 22 y el 23-set-2026 el endpoint tuvo una segunda vista, `sin_clasificar`, con los
 * créditos todavía sin partida de las cuentas del segmento («Todavía sin partida»). El Director
 * Financiero la mandó quitar, el servidor ahora la responde con un 400, y por eso este cliente no
 * manda `vista`: la única que hay es la de la partida.
 *
 * `sin_alcance` no es un error: es el estado de todo rol al que todavía no le marcaron partidas en
 * el catálogo, y la pantalla lo explica en vez de mostrar «algo falló».
 *
 * `cargado_hasta` es la fecha de la cuenta del segmento MÁS ATRASADA (22-set-2026): por cada cuenta,
 * el último día con movimientos incluidos; de esas fechas, la mínima. Hay que nombrar la cuenta
 * (`cargado_hasta_cuenta`): «BN Privado de Cartago está cargada hasta el 09/09». Es la MISMA fecha
 * que acompaña a NO_EXISTE en «Falta un movimiento», así el encabezado y el diálogo no se
 * contradicen. Vacío = el segmento no tiene ninguna cuenta.
 */
/** Un mes DISTINTO al consultado donde la misma búsqueda sí encuentra algo. */
export interface CoincidenciaEnOtroMes {
  /** YYYY-MM. */
  periodo: string;
  cuantos: number;
}

export interface MiSegmento {
  partidas: PartidaDelSegmento[];
  cuentas: CuentaDelSegmento[];
  movimientos: ListaMovimientos;
  /**
   * Dónde MÁS está lo que se buscó, fuera del filtro de fecha vigente.
   *
   * Existe porque buscar y no encontrar era ambiguo: «no hay ningún depósito de SOLIDARIS» y «no
   * hay ninguno EN ESTE MES» se veían igual —una lista vacía— y la segunda es la respuesta
   * correcta casi siempre. Ausente = la búsqueda no encuentra nada en ningún otro mes, y entonces
   * sí se puede afirmar que no existe.
   */
  otros_meses?: CoincidenciaEnOtroMes[];
  cargado_hasta: string;
  /** La cuenta cuya fecha es `cargado_hasta` (null sin cuentas). */
  cargado_hasta_cuenta: CuentaCargadaHasta | null;
  /**
   * Todas las cuentas del segmento, de la más atrasada a la más al día.
   *
   * NO se lista en la pantalla: el desplegable «hasta cuándo está cargada cada una de tus cuentas»
   * se quitó el 23-set-2026 («no es un tema de interés a los consultores»). Se usa solo para
   * redactar la línea de arriba de la tabla: con todas las cuentas al mismo día se dice «tus 8
   * cuentas», y solo si alguna atrasa se nombra a esa (ver miSegmentoTextos.ts).
   */
  carga_por_cuenta: CuentaCargadaHasta[];
  sin_alcance: boolean;
  /** Solo viene cuando `sin_alcance` es true. */
  aviso?: string;
}

/**
 * Un aviso que hizo ESTE usuario, tal como lo vio al avisar («Mis avisos»).
 *
 * Nunca trae la partida actual, ni la descripción, ni el id del movimiento: si lo reclasificaron a
 * otra partida, ya no es de su segmento y lo único que le toca saber es la respuesta.
 *
 *  · es_faltante=false: fecha, documento, monto (en la moneda de la cuenta), moneda, banco y cuenta
 *    son los del movimiento que vio; `referencia` viene "".
 *  · es_faltante=true: fecha y monto son lo que escribió y `referencia` la que escribió;
 *    documento, banco, cuenta y moneda vienen SIEMPRE "".
 */
export interface MiAviso {
  id: string;
  es_faltante: boolean;
  motivo: string;
  /** RFC3339. */
  creado_en: string;
  fecha: string;
  documento: string;
  monto: string;
  moneda: string;
  banco: string;
  cuenta: string;
  referencia: string;
  estado: "EN_REVISION" | "RESUELTO";
  resolucion: "" | ResolucionAviso;
  respuesta: string;
  /** RFC3339, o "" si sigue en revisión. */
  resuelto_en: string;
}

/**
 * Una página de «Mis avisos», con el total REAL. Orden: primero los EN_REVISION (el más nuevo
 * arriba), después los RESUELTO (el último respondido arriba).
 */
export interface ListaMisAvisos {
  items: MiAviso[];
  total: number;
  abiertos: number;
  resueltos: number;
  page: number;
  page_size: number;
  sin_alcance: boolean;
}

/** Un rol que puede consultar por segmento (los que ofrece la columna del catálogo). */
export interface RolDeConsulta {
  id: string;
  codigo: string;
  nombre: string;
  usuarios: number;
}

/** «Esta partida la consulta este rol»: una fila del alcance. */
export interface AsignacionConsulta {
  clasificacion_id: string;
  clasificacion: string;
  concepto_id: string;
  concepto: string;
  rol_id: string;
  rol_nombre: string;
}

export interface AlcanceConsulta {
  roles: RolDeConsulta[];
  asignaciones: AsignacionConsulta[];
}

/** El aviso del equipo: «este movimiento no es de mi partida». */
export interface ReporteSegmentacion {
  id: string;
  motivo: string;
  usuario: string;
  creado_en: string;
  movimiento_id: string;
  fecha: string;
  descripcion: string;
  monto_crc: string;
  banco: string;
  cuenta: string;
  concepto: string;
  clasificacion: string;
  resolucion: string;
  respuesta: string;
  resuelto_por: string;
  resuelto_en: string;
  pendiente: boolean;
  /** Aviso de FALTANTE: el equipo esperaba un movimiento y no lo vio. Puede no traer movimiento. */
  es_faltante: boolean;
  fecha_esperada: string;
  monto_esperado: string;
  referencia: string;
}

/**
 * Veredicto de buscar un movimiento que no aparece.
 *
 * Divulgación mínima: `movimientos` viene con datos SOLO con EN_MI_PARTIDA, que es lo que el usuario
 * ya ve en su lista. Con FUERA_DE_MI_PARTIDA —otra partida, o todavía sin partida— la respuesta es
 * que existe y nada más: ni descripción, ni cuenta, ni de quién es.
 *
 * Hubo un cuarto veredicto, TODAVIA_SIN_PARTIDA, que devolvía el movimiento completo cuando nadie lo
 * había clasificado en una cuenta del segmento: existió mientras existió la pestaña «Todavía sin
 * partida», y se quitó con ella el 23-set-2026.
 *
 * Precedencia si hay varios de esa fecha y ese monto: EN_MI_PARTIDA, FUERA_DE_MI_PARTIDA; NO_EXISTE
 * si no hay ninguno.
 */
export type VeredictoFaltante = "EN_MI_PARTIDA" | "FUERA_DE_MI_PARTIDA" | "NO_EXISTE";

export interface ResultadoFaltante {
  veredicto: VeredictoFaltante;
  /** Con datos SOLO en EN_MI_PARTIDA; vacío en los otros dos. */
  movimientos: MovimientoRow[];
  /**
   * Acompaña a NO_EXISTE: sin esto, «no hay ninguno» no distingue «no entró» de «no lo cargaron».
   * Es la MISMA fecha que `MiSegmento.cargado_hasta` (la cuenta del segmento más atrasada).
   */
  cargado_hasta: string;
  /** La cuenta de esa fecha. Solo con NO_EXISTE; en los otros veredictos viene null. */
  cargado_hasta_cuenta?: CuentaCargadaHasta | null;
}

/** Totales del filtro, EN COLONES (salen de `monto_crc`, no de débito/crédito). */
export interface TotalesMovimientos {
  total_debitos: string;
  total_creditos: string;
  diferencia: string;
  /** Movimientos en otra moneda todavía sin tipo de cambio: entran al total como CERO. */
  sin_tipo_cambio: number;
  /** Ese monto en su moneda original (no se puede sumar al total en colones). */
  monto_sin_convertir: string;
  /**
   * Cuántas filas del filtro están marcadas `incluido = false` (la reversa de una importación
   * duplicada). Las sumas de dinero NO las cuentan, pero `total` —el número del paginador— SÍ.
   * Sin mostrarlo, los dos números se contradicen en silencio.
   */
  excluidos: number;
}

export interface ListaMovimientos {
  totales: TotalesMovimientos;
  items: MovimientoRow[];
  total: number;
  page: number;
  page_size: number;
}

export interface FiltrosMovimientos {
  desde?: string;
  hasta?: string;
  periodo?: string;
  concepto_id?: string;
  clasificacion_id?: string;
  /**
   * Las versiones en PLURAL: «uno, varios o todos» (decisión del negocio para los reportes).
   * Vacío o ausente = sin restricción. Viajan como lista separada por comas.
   */
  periodos?: string[];
  conceptos?: string[];
  /** El nivel fino: hay cientos de clasificaciones, así que se eligen buscando, no en parrilla. */
  clasificaciones?: string[];
  /**
   * Rango de monto, en COLONES y en valor absoluto: un débito y un crédito del mismo tamaño son
   * «el mismo monto» para quien busca. Van como número pelado, sin separadores de miles ni signo
   * — el servidor rechaza cualquier otra cosa con un 400 antes de que toque la base.
   */
  monto_min?: string;
  monto_max?: string;
  /** Filtra el grupo completo de cuentas de un banco. */
  banco_id?: string;
  /** Afina a una sola cuenta (dentro del banco elegido, si hay uno). */
  cuenta_bancaria_id?: string;
  /** "CLASIFICADO" es un pseudo-estado: todo lo que ya tiene clasificación (AUTO o REVISADO). */
  estado_clasificacion?: EstadoClasificacion | "CLASIFICADO";
  tipo?: Tipo;
  /** "si" = solo traslados emparejados · "no" = solo lo que no es traslado. */
  traslado?: "si" | "no";
  q?: string;
  orden?: string;
  page?: number;
  page_size?: number;
}

/**
 * Presentación del detalle del reporte. Las dos tienen que funcionar:
 *  · "partida" — bandas Concepto › Clasificación con subtotal de cada una (vista de análisis).
 *  · "ninguno" — listado corrido por fecha, sin subtotales, con la partida en columnas y
 *    autofiltro (vista de trabajo: se ordena, se filtra y se hace tabla dinámica en Excel).
 */
export type AgruparReporte = "partida" | "ninguno";

/** Descarga cuyo nombre lo decide el servidor (Content-Disposition). */
export interface DescargaArchivo {
  blob: Blob;
  filename: string;
}

export interface ConceptoCatalogo {
  id: string;
  nombre: string;
  /** Si contabilidad lo ve desde el clasificador de gastos de CxP. */
  visible_cxp: boolean;
  /**
   * Qué es el concepto para el EBITDA. Lo declara el usuario: el dashboard suma como ingreso SOLO
   * lo que esté en INGRESO y como gasto solo lo que esté en GASTO. NEUTRO no entra (tesorería,
   * ahorro, reservas, aportes entre empresas). El default es NEUTRO para que un concepto nuevo no
   * se cuele al número sin que nadie lo haya decidido.
   */
  naturaleza: NaturalezaConcepto;
  /**
   * false = NADIE la declaró y el valor viene del default. Separa la decisión del silencio: sin
   * esto, «no entra al EBITDA a propósito» (Ahorro, Utilidades, Proyecto) y «falta decidir» son el
   * mismo dato, y la pantalla le informa al usuario una decisión que nadie tomó.
   */
  naturaleza_declarada: boolean;
}

export type NaturalezaConcepto = "INGRESO" | "GASTO" | "NEUTRO";

/** Qué hace cada naturaleza, en una frase (mismo texto que el backend). */
export function etiquetaNaturaleza(n: NaturalezaConcepto): string {
  switch (n) {
    case "INGRESO":
      return "Suma a los ingresos del EBITDA";
    case "GASTO":
      return "Suma a los gastos del EBITDA";
    default:
      return "No entra al EBITDA (tesorería, ahorro, reservas, aportes)";
  }
}

/** Estado de una fila del archivo de clasificación en bloque. */
export type EstadoClasifExcel =
  | "CLASIFICA"
  | "RECLASIFICA"
  | "SIN_CAMBIO"
  | "SIN_MOVIMIENTO"
  | "PARTIDA_DESCONOCIDA"
  | "CUENTA_DESCONOCIDA"
  | "FILA_INVALIDA"
  | "AMBIGUO"
  | "YA_CLASIFICADO"
  | "SIN_LLENAR";

/** Una fila del archivo: lo que traía y lo que el servidor resolvió. */
export interface FilaClasifExcel {
  linea: number;
  cuenta: string;
  fecha: string;
  documento: string;
  debito: string;
  credito: string;
  concepto: string;
  clasificacion: string;
  estado: EstadoClasifExcel;
  detalle: string;
  /** Descripción del MOVIMIENTO hallado: la prueba de que calzó con el correcto. */
  descripcion: string;
  /** Qué partida tenía antes (vacío = estaba sin clasificar). */
  partida_actual: string;
}

/** Qué va a pasar (o qué pasó) con el archivo entero. */
export interface PlanClasifExcel {
  filas: number;
  detalle: FilaClasifExcel[];
  /** true = la tabla se recortó; los contadores siguen siendo del total. */
  detalle_truncado: boolean;
  clasifica: number;
  reclasifica: number;
  sin_cambio: number;
  sin_movimiento: number;
  sin_partida: number;
  sin_cuenta: number;
  invalidas: number;
  ambiguas: number;
  protegidas: number;
  /** Filas de la plantilla que quedaron en blanco. No son un problema. */
  sin_llenar: number;
  /** false = fue una previsualización y no se escribió nada. */
  aplicado: boolean;
  clasificados: number;
  /** Hoja que se leyó y todas las del libro: se lee UNA sola. */
  hoja: string;
  hojas: string[];
  /** Qué hay que mirar antes de aplicar, en una frase (vacío = nada). */
  aviso: string;
}

/** Un lugar físico del negocio: sucursal, camposanto, plaza. */
export interface Sede {
  id: string;
  nombre: string;
  codigo: string;
  activo: boolean;
}

/** Un área de la empresa. Es UNA sola tabla, administrable desde Bancos y desde CxP. */
export interface DepartamentoRef {
  id: string;
  nombre: string;
  codigo: string;
  activo: boolean;
  /** A qué gerencia sube (mig 0130). Vacío = sin atribuir, que es un estado legítimo. */
  gerencia_id: string;
  gerencia: string;
}

/** De dónde salió la atribución de un gasto a un departamento. */
export type OrigenDimension = "MOVIMIENTO" | "FACTURA" | "PARTIDA" | "SIN_ASIGNAR";

/** Lo que se movió en una partida en UN día. Solo vienen los días CON movimiento. */
export interface DiaDePartida {
  fecha: string;
  monto: string;
  movs: number;
}

/** Una partida con su día a día dentro del rango. */
export interface SerieDiariaPartida {
  clasificacion_id: string;
  clasificacion: string;
  concepto: string;
  total: string;
  movs: number;
  dias: DiaDePartida[];
}

/**
 * El día a día de las partidas elegidas. Contesta CUÁNDO se movió la plata; el juicio de anomalía
 * sigue siendo mensual, porque el gasto diario es a saltos y un promedio diario no significa nada.
 */
export interface AnalisisDiario {
  desde: string;
  hasta: string;
  /** Días DISTINTOS con movimiento en el conjunto (dos partidas el mismo día cuentan una vez). */
  dias_con_movimiento: number;
  partidas: SerieDiariaPartida[];
}

/** En qué partida gastó un departamento (o sede), y de dónde salió esa atribución. */
export interface GastoPartidaDimension {
  /** Vacío = movimientos sin clasificar. Con valor sirve para asignar y para el subpresupuesto. */
  clasificacion_id: string;
  concepto: string;
  clasificacion: string;
  movs: number;
  gasto: string;
  origen: OrigenDimension;
  origen_legible: string;
  /** Monto autorizado para esta partida en el rango. Vacío = no se definió ninguno. */
  subpresupuesto: string;
  disponible: string;
  consumido_pct: string;
  estado: EstadoControl;
  /**
   * El default que HOY tiene escrito la partida. NO es el departamento de la fila: la fila
   * muestra el efectivo (que puede venir del movimiento o de la factura). Viajan los dos porque
   * el endpoint escribe departamento y sede JUNTOS: mandar uno con el otro vacío borraría el otro.
   */
  partida_departamento_id: string;
  partida_sede_id: string;
  /**
   * El gasto de la partida MES A MES, solo los meses con movimiento y en orden.
   *
   * El rango puede ser de hasta 12 meses y la fila traía un único total, así que «¿en qué partida
   * se fue la plata?» se contestaba y «¿en qué mes?» no: un trimestre donde una partida cayó de
   * 1,7 M a 294 K se veía igual de plano que uno parejo.
   */
  meses: GastoMes[];
  /** El mes que concentró más gasto. Vacío cuando el rango es de un solo mes. */
  mes_pico?: string;
}

/** Lo que una partida gastó en UN mes. */
export interface GastoMes {
  /** YYYY-MM. */
  periodo: string;
  movs: number;
  gasto: string;
}

/**
 * Qué hizo una declaración de presupuesto por rango.
 *
 * `reemplazados` viene aparte de `creados` porque es la sorpresa posible: quien carga el año
 * encima de un mes ya ajustado a mano lo pisa. El número no impide nada, lo pone a la vista.
 */
export interface ResumenPresupuestoGuardado {
  desde: string;
  hasta: string;
  meses: number;
  creados: number;
  reemplazados: number;
}

/** Estado de un departamento frente a su presupuesto. */
export type EstadoControl = "SIN_PRESUPUESTO" | "EN_RANGO" | "ALERTA" | "EXCEDIDO";

/** Un departamento con su presupuesto y su gasto real, ya comparados. */
/** Un área de la que la persona es responsable (mig 0124). */
export interface AreaDelUsuario {
  departamento_id: string;
  departamento: string;
  /** TITULAR o SUPLENTE: un suplente que ve el mismo número tiene que saber que lo ve como tal. */
  rol: string;
}

/**
 * «Mi presupuesto»: el control recortado a las áreas de quien lo abre.
 *
 * Los totales son de SUS áreas, no de la empresa, y el gasto sin dueño NO viaja: es plata de toda
 * la empresa y mostrársela a un jefe de área sería mostrarle lo ajeno.
 */
export interface MiPresupuesto {
  desde: string;
  hasta: string;
  areas: AreaDelUsuario[];
  filas: FilaControl[];
  total_presupuesto: string;
  total_gasto: string;
  meses: SaludMes[];
  aviso: string;
  /** Cuántas de sus áreas no tienen monto definido. Es lo primero que ve casi todo el mundo. */
  sin_presupuesto: number;
}

export interface FilaControl {
  departamento_id: string;
  departamento: string;
  /** A qué gerencia sube. Vacío = sin atribuir. Agrupando POR gerencia, es la fila misma. */
  gerencia_id: string;
  gerencia: string;
  /** Vacío = no se definió presupuesto: no hay contra qué comparar. */
  presupuesto: string;
  meses_con_presupuesto: number;
  /**
   * Gasto de los meses que SÍ tienen presupuesto: lo único comparable contra él.
   *
   * `gasto` es el del rango completo y no miente por sí solo; lo que mentía era dividirlo entre
   * un presupuesto que cubre menos meses. Con Logística —₡1 M mensual en 3 de 11 meses— eso daba
   * «658 %, se pasó», que no es un exceso sino una división entre períodos distintos. Cuando el
   * presupuesto cubre todo el rango con gasto, es idéntico a `gasto`.
   */
  gasto_comparable: string;
  /** Lo que queda FUERA de la comparación. Las dos partes suman `gasto`. */
  meses_sin_presupuesto: number;
  gasto_sin_presupuesto: string;
  gasto: string;
  movs: number;
  disponible: string;
  consumido_pct: string;
  estado: EstadoControl;
  /**
   * Los departamentos de adentro. Solo vienen agrupando por GERENCIA.
   *
   * El global y el detalle llegan juntos a propósito: una segunda vuelta al servidor para pedir
   * el detalle podría traer otro total, y entonces ninguna de las dos lecturas sirve.
   */
  hijos?: FilaControl[];
  /** Cuántas partidas de este departamento tienen monto propio definido. */
  subpresupuestos: number;
  /** Lo repartido por partida. Vacío si no hay ninguna. */
  suma_subpresupuestos: string;
  /** Presupuesto − suma de los subpresupuestos. NEGATIVO = el desglose reparte de más. */
  sin_repartir: string;
}

/** Cómo se puede agrupar el control. `gerencia` es la vista de la Gerencia General. */
export type AgruparControlPor = "departamento" | "sede" | "gerencia";

/**
 * Los dos umbrales con los que la empresa juzga su presupuesto (mig 0130).
 *
 * Los fija Finanzas o la Gerencia General y rigen para todas las áreas. Antes eran un campo de
 * pantalla con 90 % de default: cada quien lo movía y se perdía al salir, así que dos personas
 * leían la misma empresa con criterios distintos sin saberlo.
 */
export interface PoliticaPresupuesto {
  umbral_aviso: string;
  umbral_critico: string;
  nota: string;
  /** `true` = la empresa todavía no declaró la suya y se están leyendo los valores de fábrica. */
  por_defecto: boolean;
}

/** Una gerencia del catálogo, con cuántos departamentos le suben. */
export interface Gerencia {
  id: string;
  nombre: string;
  codigo: string;
  orden: number;
  activo: boolean;
  departamentos: number;
}

/** La respuesta completa del control presupuestario. */
export interface ControlPresupuestario {
  desde: string;
  hasta: string;
  agrupar_por: AgruparControlPor;
  umbral_alerta_pct: string;
  umbral_critico_pct: string;
  politica: PoliticaPresupuesto;
  filas: FilaControl[];
  total_presupuesto: string;
  total_gasto: string;
  /** El gasto sin dueño. Va aparte y NO se reparte entre los departamentos. */
  sin_asignar: string;
  sin_asignar_movs: number;
  meses: SaludMes[];
  aviso: string;
}

/** Un monto autorizado en un mes: del departamento completo o de una de sus partidas. */
/**
 * Un acto sobre el presupuesto, ya interpretado por el servidor.
 *
 * El jsonb crudo de `auditoria_evento` tiene varias formas —un mes trae `periodo` y una
 * declaración anual trae `desde`/`hasta`— y el servidor las resuelve antes de mandarlas: si la
 * pantalla también supiera leerlas, la misma regla viviría en dos lenguajes y una de las dos se
 * quedaría atrás.
 */
export interface MovimientoPresupuesto {
  /** Fecha y hora de Costa Rica, "YYYY-MM-DD HH:MM". */
  ts: string;
  usuario: string;
  accion: string;
  /** Sobre qué se actuó, en palabras: «Presupuesto del área», «Meta de ingreso». */
  que: string;
  /** Qué clase de acto fue: «Cargado», «Reemplazado», «Borrado», «Guardado». */
  movimiento: string;
  area: string;
  partida: string;
  /** "2026-03" o "2026-01 a 2026-12". */
  periodo: string;
  monto_anterior: string;
  monto_nuevo: string;
  detalle: string;
  nota: string;
  /**
   * Los eventos de antes del 15-dic-2026 no guardaban el valor anterior. Sin esta marca, el vacío
   * se leería como «no había presupuesto» y cada cambio viejo parecería un alta.
   */
  anterior_sin_registrar: boolean;
}

export interface PresupuestoLinea {
  departamento_id: string;
  departamento: string;
  periodo: string;
  monto: string;
  nota: string;
  /** Vacío = es el TOTAL del departamento. Con valor = subpresupuesto de esa partida. */
  clasificacion_id: string;
  clasificacion: string;
  concepto: string;
}

/** De qué cuelga una entrada del catálogo. Decide si se puede borrar o solo desactivar. */
export interface UsoCatalogo {
  uso: {
    facturas: number;
    empleados: number;
    fondos: number;
    validadores: number;
    partidas: number;
    movimientos: number;
    lineas_presupuesto: number;
  };
  total: number;
  detalle: string;
  se_puede_eliminar: boolean;
}

/** Ámbito del catálogo: "cxp" limita a lo visible para contabilidad. */
export type AmbitoCatalogo = "cxp" | undefined;

export interface ClasificacionCatalogo {
  id: string;
  concepto_id: string;
  concepto: string;
  nombre: string;
  /** Si Contabilidad la ve al clasificar gastos (mig 0080). El corte fino dentro del concepto. */
  visible_cxp: boolean;
  /**
   * Si el CONCEPTO padre es visible para CxP. Sirve para explicar por qué una clasificación
   * tildada igual no aparece: la está tapando su concepto.
   */
  visible_concepto: boolean;
}

export interface ConceptoInput {
  nombre: string;
  visible_cxp?: boolean;
}

export interface ClasificacionInput {
  concepto_id: string;
  nombre: string;
  cuenta_contable_futura?: string;
}

export interface ReglaClasificacionInput {
  nombre: string;
  aplica_a: AplicaA;
  concepto_id: string;
  clasificacion_id: string;
  prioridad?: number;
  palabras_clave: string[];
}

export interface ReglaResult {
  regla_id: string;
  clasificados: number;
}

export interface Regla {
  id: string;
  nombre: string;
  aplica_a: AplicaA;
  concepto_id: string;
  concepto: string;
  clasificacion_id: string;
  clasificacion: string;
  prioridad: number;
  palabras_clave: string[];
  activo: boolean;
  aciertos: number;
}

/** Edición parcial de una regla (solo lo presente se toca). */
export interface ReglaUpdateInput {
  prioridad?: number;
  activo?: boolean;
  agregar_palabras?: string[];
  quitar_palabras?: string[];
}

/** Propuesta de aprendizaje tras clasificar a mano un movimiento. */
export interface SugerenciaRegla {
  sugerible: boolean;
  motivo?: string;
  palabra_clave: string;
  aplica_a: AplicaA;
  concepto_id: string;
  concepto: string;
  clasificacion_id: string;
  clasificacion: string;
  similares: number;
  nombre_sugerido: string;
}

/** Conteos por estado para el KPI de auto-clasificación. */
export interface ResumenClasif {
  total: number;
  no_identificados: number;
  auto: number;
  revisados: number;
  traslados: number;
}

export interface CotizacionInput {
  fecha: string;
  valor: string;
  fuente: FuenteTC;
}

export interface Cotizacion {
  fecha: string;
  valor: string;
  fuente: FuenteTC;
}

export interface TipoCambioMes {
  anio: number;
  mes: number;
  estado: EstadoTC;
  valor_congelado: string | null;
  cotizaciones: Cotizacion[];
}

export interface CuadreConcepto {
  concepto_id: string;
  concepto: string;
  total_creditos: string;
  total_debitos: string;
}

export interface CuadreClasifNodo {
  clasificacion_id: string;
  clasificacion: string;
  debito: string;
  credito: string;
  movs: number;
}

export interface CuadreConceptoNodo {
  concepto_id: string;
  concepto: string;
  debito: string;
  credito: string;
  movs: number;
  clasificaciones: CuadreClasifNodo[];
}

/** Cómo se agrupan los dos niveles del desglose de la selección. */
export type AgruparResumen = "concepto" | "cuenta";

/**
 * Resumen de LO QUE ESTÁS VIENDO en la hoja de trabajo. Sale del mismo filtro que la
 * lista, así que sus números son siempre los de las filas en pantalla. Montos en CRC
 * (no se suman colones con dólares).
 */
export interface ResumenSeleccion {
  agrupar: AgruparResumen;
  movs: number;
  total_debito: string;
  total_credito: string;
  neto: string;
  conceptos: CuadreConceptoNodo[];
  /**
   * Cuántos de esos `movs` están fuera de los libros (la reversa de una carga duplicada, o una
   * exclusión a mano) y por eso NO entran en los totales.
   *
   * `movs` los sigue contando porque la lista los sigue mostrando. Sin este número el encabezado
   * dice «3 movimientos · ₡75 000» sobre una lista de tres filas de ₡75 000 cada una, y las dos
   * cifras se contradicen en silencio: parece que el sistema perdió plata.
   */
  excluidos: number;
}

export interface CuadreArbol {
  periodo: string;
  total_debito: string;
  total_credito: string;
  movs: number;
  conceptos: CuadreConceptoNodo[];
}

/**
 * Hasta qué día se midió el período, y cuánto de eso tiene respaldo cargado.
 *
 * El corte es el día de HOY cuando el mes está en curso: el tablero muestra la realidad del
 * calendario para que un estado de cuenta atrasado se vea y se termine de cargar. Por eso hace
 * falta `dias_sin_cargar`: esos días entran a la comparación en cero, y sin decirlo un atraso de
 * carga se lee igual que una caída de ventas.
 */
export interface CorteDelPeriodo {
  /** Hasta qué día se sumó. 0 = el mes entero (mes ya cerrado). */
  dia: number;
  /** true = el mes no terminó, y entonces las comparaciones van a paridad de día. */
  en_curso: boolean;
  /** Día del último movimiento que hay cargado en el período. */
  ultimo_dia_cargado: number;
  /** `dia − ultimo_dia_cargado` cuando el banco va atrasado; 0 si está al día. */
  dias_sin_cargar: number;
}

/** Promedio de los meses ya transcurridos del año, cada uno al mismo tramo de día. */
export interface PromedioDelAnio {
  /** Sobre cuántos meses se promedió. 0 = enero, o ningún mes previo con datos. */
  meses: number;
  ingresos: string;
  gastos: string;
  ebitda: string;
}

export interface DashboardComparativo {
  periodo_anterior: string;
  ingresos: string;
  gastos: string;
  ebitda: string;
}

export interface DashboardData {
  periodo: string;
  /** SOLO los conceptos declarados como INGRESO (ver `naturaleza` del concepto). */
  ingresos: string;
  /** SOLO los conceptos declarados como GASTO. */
  gastos: string;
  ebitda: string;
  no_identificados: number;
  /** Cuánto quedó FUERA del EBITDA por conceptos en NEUTRO o sin clasificar (aviso, no error). */
  fuera_del_ebitda: string;
  movs_fuera_del_ebitda: number;
  /** Conceptos EN USO que todavía no declararon su naturaleza: la acción pendiente. */
  conceptos_sin_declarar: number;
  comparativo: DashboardComparativo;
  /**
   * Hasta qué día se midió el período. Cuando el mes está en curso, `comparativo` y
   * `promedio_anio` vienen cortados al MISMO día, así que las tres cifras miden tramos iguales.
   */
  corte: CorteDelPeriodo;
  /** Promedio de los meses previos del año, al mismo tramo. `meses: 0` = no hay con qué comparar. */
  promedio_anio: PromedioDelAnio;
}

/** Un mes de la tendencia (Fase B). Ingresos/gastos excluyen traslados emparejados. */
export interface SerieMensualPunto {
  periodo: string; // YYYY-MM
  ingresos: string;
  gastos: string;
  ebitda: string;
  movimientos: number;
  no_identificados: number;
}

/** Un mes de la serie de UNA partida (Concepto › Clasificación). */
export interface PuntoPartida {
  periodo: string; // YYYY-MM
  monto: string;
  movs: number;
}

/**
 * Salud de un mes: qué porcentaje tiene su partida asignada y si sirve para comparar.
 * Un mes a medio clasificar muestra menos gasto del que tuvo: compararlo inventa anomalías.
 */
export interface SaludMes {
  periodo: string;
  movs: number;
  pct_clasificado: string;
  comparable: boolean;
}

/** Una partida con su serie mensual, su promedio y cuánto se apartó el último mes. */
export interface TendenciaPartida {
  concepto_id: string;
  concepto: string;
  clasificacion_id: string;
  clasificacion: string;
  naturaleza: string;
  /** false = nadie declaró la naturaleza del concepto: no es «no entra», es «falta decidir». */
  naturaleza_declarada: boolean;
  serie: PuntoPartida[];
  total: string;
  promedio: string;
  ultimo: string;
  desvio_pct: string;
  /** Meses anteriores comparables sobre los que se calculó el promedio. */
  meses_con_dato: number;
  /** false = no hay historia suficiente y el desvío no significa nada. */
  confiable: boolean;

  /**
   * La MEDIANA de los mismos meses que el promedio, y el desvío contra ella.
   *
   * Un pago grande infla el promedio para siempre: medido en Memorial Pets, está entre 90 % y
   * 126 % por encima de la mediana en varias partidas, y a partir de ese mes cada mes normal
   * marca una caída que no ocurrió. No reemplaza al promedio: la pantalla deja elegir.
   */
  mediana: string;
  desvio_mediana_pct: string;

  /** En cuántos meses comparables esta partida tuvo movimiento. */
  meses_con_gasto: number;
  /**
   * FIJO · INTERMITENTE · ESPORADICO. Para una esporádica, «promedio mensual» no significa nada:
   * no hay ritmo del que apartarse. Son 72 de 96 en Memorial, y el 19,6 % del dinero.
   */
  recurrencia: string;

  /**
   * Total del MISMO rango del año anterior, solo si se pidió comparar.
   *
   * Contesta otra pregunta que el desvío: el desvío dice «se salió de su cauce» y esto dice
   * «cómo venimos contra el año pasado». Las dos pueden dar lecturas opuestas, y las dos son
   * ciertas.
   */
  total_anterior?: string;
  variacion_anual_pct?: string;
  /** La partida no existía el año pasado: no «creció infinito», no había con qué comparar. */
  sin_base_anterior?: boolean;
}

/** Lo que se espera de un mes que todavía no ocurrió. */
export interface MesProyectado {
  periodo: string;
  ingresos: string;
  gastos: string;
  neto: string;
  /** El índice estacional aplicado, o vacío si el mes no tenía respaldo para corregir. */
  indice_estacional?: string;
}

/**
 * Flujo de caja proyectado por PATRÓN histórico.
 *
 * No se proyecta por vencimientos porque no funcionaría: medido el 28-oct-2026, de la cartera
 * pendiente de Valle de Paz **₡936,9 M ya venció y solo ₡61,6 M vence a futuro**. Una proyección
 * por vencimiento pondría casi todo en «este mes» y nada después.
 */
export interface FlujoProyectado {
  desde_base: string;
  hasta_base: string;
  meses: MesProyectado[];
  partidas_proyectadas: number;
  /** Las que no tienen ritmo propio: entran como un bloque mensual, no partida por partida. */
  partidas_esporadicas: number;
  aporte_esporadicas: string;
  meses_comparables: number;
  con_estacionalidad: boolean;
  /** Lo que YA se debe. Se informa aparte: es un stock que se arrastra, no un flujo futuro. */
  cxp_vencido: string;
  cxp_por_vencer: string;
  aviso: string;
}

/** El peso de un mes del calendario frente a un mes cualquiera. */
export interface MesEstacional {
  /** 1 a 12. */
  mes: number;
  /**
   * Sobre cuántas observaciones. CON UNA SOLA NO HAY ESTACIONALIDAD: es el dato de ese mes.
   * Medido en Memorial el 28-oct-2026, solo 5 de los 12 meses tienen dos años cargados.
   */
  anios: number;
  /** 100 = un mes promedio. 141 = gasta un 41 % más que un mes cualquiera. */
  indice: string;
  promedio: string;
  /** false con menos de dos años: la pantalla lo muestra en gris y no opina. */
  confiable: boolean;
}

/** Análisis de partidas en el tiempo: la tendencia de cada gasto y qué se salió de su cauce. */
export interface AnalisisPartidas {
  desde: string;
  hasta: string;
  meses: SaludMes[];
  partidas: TendenciaPartida[];
  meses_comparables: number;
  /** Por qué el análisis puede no ser confiable (vacío si está bien). */
  aviso: string;

  /** Cuánto pesa cada mes del calendario frente a un mes cualquiera. */
  estacionalidad?: MesEstacional[];
  /** Cuántos meses del calendario tienen al menos dos años. Con pocos, no hay patrón. */
  meses_con_dos_anios?: number;

  /** Comparación contra el mismo rango del año anterior, si se pidió. */
  compara_anual?: boolean;
  desde_ant?: string;
  hasta_ant?: string;
  meses_comparables_ant?: number;
  /** Por qué la comparación anual puede mentir. Junta todos los reparos que apliquen. */
  aviso_anual?: string;

  /**
   * Los dos agujeros de la comparación, porque la lista de partidas sale del rango ACTUAL:
   *
   *  · `sin_base`: están este año y no el pasado. Parte del crecimiento puede ser que el mismo
   *    gasto antes se clasificaba con otro nombre.
   *  · `solo_ant`: estaban el año pasado y ya no. NO TIENEN FILA en la tabla, así que sumar la
   *    columna «año anterior» da menos que el año anterior de verdad.
   */
  partidas_sin_base?: number;
  monto_sin_base?: string;
  partidas_solo_ant?: number;
  monto_solo_ant?: string;
}

/** Un día del calendario de flujo (Fase B). */
export interface DiaCalendario {
  fecha: string; // YYYY-MM-DD
  creditos: string;
  debitos: string;
  neto: string;
  movimientos: number;
}

/** Totales del período por cuenta bancaria (Fase B). */
export interface CuentaResumen {
  cuenta_id: string;
  banco: string;
  alias: string;
  creditos: string;
  debitos: string;
  movimientos: number;
}

// --- Proyecciones (Fase C) ---

export type MetodoProyeccion = "RITMO" | "HISTORICO" | "PROMEDIO" | "COINCIDENCIA";

export interface PuntoSenda {
  dia: number;
  acumulado: string;
}

export interface LineaProyeccion {
  clasificacion_id: string;
  nombre: string;
  real: string;
  cierre: string;
  meta: string;
  brecha: string;
}

export interface ProyeccionResultado {
  periodo: string;
  dias_mes: number;
  dia_calculo: number;
  sin_datos: boolean;
  metodo: MetodoProyeccion;
  metodo_efectivo: MetodoProyeccion;
  mes_gemelo?: string;
  metodos_disponibles: MetodoProyeccion[];
  real_acumulado: string;
  cierre_proyectado: string;
  meta_pct: string;
  meta_monto: string;
  brecha: string;
  /** El período del que sale la meta (el mes anterior). */
  mes_meta?: string;
  /**
   * false cuando ese mes está tan a medio clasificar que compararse contra él engaña. Es la misma
   * regla que el análisis de partidas: un mes que no entra a un promedio tampoco puede ser la vara
   * de una meta. La cifra se sigue mostrando, pero rotulada.
   */
  meta_confiable: boolean;
  meta_pct_clasificado?: string;
  meta_umbral?: string;
  meta_mes_vacio?: boolean;
  /** Lo que entró y NO cuenta como ingreso. Aviso, no corrección: no cambia ninguna cifra. */
  no_contado: CreditoNoContado;
  senda_real: PuntoSenda[];
  senda_proyeccion: PuntoSenda[];
  por_linea: LineaProyeccion[];
}

export interface CreditoNoContado {
  sin_clasificar_monto: string;
  sin_clasificar_movs: number;
  no_ingreso_monto: string;
  no_ingreso_movs: number;
}

export interface EscenarioGuardado {
  id: string;
  periodo: string;
  metodo: MetodoProyeccion;
  metodo_efectivo: MetodoProyeccion;
  meta_pct: string;
  dia_calculo: number;
  real_acumulado: string;
  cierre_proyectado: string;
  meta_monto: string;
  real_cierre: string;
  creado_en: string;
}

/**
 * Veredicto de una propuesta de traslado (espejo de PuntuarTraslado en el backend):
 *  · PROBABLE — la descripción dice traslado, los números calzan y es el único candidato.
 *  · REVISAR  — calzan los números pero la descripción no lo respalda: lo confirma una persona.
 *  · AMBIGUO  — el mismo movimiento tiene varias parejas posibles; hay que elegir cuál.
 * Los descartados (cobros a clientes, montos recurrentes) no llegan al frontend.
 */
export type VeredictoTraslado = "PROBABLE" | "REVISAR" | "AMBIGUO";

export interface PropuestaTraslado {
  debito_id: string;
  credito_id: string;
  fecha_debito: string;
  fecha_credito: string;
  cuenta_debito: string;
  cuenta_credito: string;
  monto_debito: string;
  monto_credito: string;
  descripcion_debito: string;
  descripcion_credito: string;
  /** Puntaje y las razones que lo explican, para no emparejar a ciegas. */
  puntaje: number;
  veredicto: VeredictoTraslado;
  razones: string[] | null;
}

export interface PeriodoEstado {
  anio: number;
  mes: number;
  cerrado: boolean;
}

/**
 * El rango de DÍAS DEL MES de «Mi presupuesto» y «Mi ingreso» (8-dic-2026).
 *
 * Se aplica ADENTRO de cada mes del rango: «del 15 al 20» sobre enero-abril son cuatro tramos, no
 * uno corrido. El recorte lo hace el servidor, en el SQL; acá solo viaja.
 */
export interface RangoDias {
  desde: string;
  hasta: string;
}

/**
 * Las dos puntas del rango como van en la consulta, o NADA si está a medias o mal escrito.
 *
 * El servidor rechaza media ventana con un 400, y hace bien: «del 15 en adelante» no es lo que
 * alguien quiso decir al dejar un campo sin llenar. Pero el rechazo le rompería la pantalla a quien
 * apenas está escribiendo el primer número, así que el filtro NO SE MANDA hasta estar completo y
 * mientras tanto se sigue viendo el mes entero. La guarda va acá, en la capa que arma la consulta,
 * y no solo en el control: así ninguna pantalla nueva puede mandar media ventana por descuido.
 */
function diasEnLaConsulta(r?: RangoDias): { dia_desde?: string; dia_hasta?: string } {
  if (!r) return {};
  const d = Number(r.desde);
  const h = Number(r.hasta);
  const ok =
    r.desde !== "" &&
    r.hasta !== "" &&
    Number.isInteger(d) &&
    Number.isInteger(h) &&
    d >= 1 &&
    h <= 31 &&
    d <= h;
  return ok ? { dia_desde: r.desde, dia_hasta: r.hasta } : {};
}

// ---------------------------------------------------------------------------
// Endpoints
// ---------------------------------------------------------------------------

export const bancosApi = {
  // --- Cuentas / catálogo ---
  /** `incluirInactivas` solo lo usa el catálogo: el importador nunca debe ver las apagadas. */
  cuentas(incluirInactivas = false): Promise<CuentaBancaria[]> {
    return apiFetch<CuentaBancaria[]>("/bancos/cuentas", {
      method: "GET",
      query: incluirInactivas ? { incluir_inactivas: true } : {},
    });
  },
  // --- Pagos que el sistema ANTERIOR ya tenía aplicados (mig 0091) ---
  //
  // Dos pasos, como el resto de los importadores: se sube, se ve qué va a pasar y recién ahí se
  // confirma. Marcar miles de movimientos como resueltos sin que nadie mire antes no se puede
  // deshacer leyendo la pantalla.
  resumenPagosExternos(): Promise<ResumenPagosExternos> {
    return apiFetch<ResumenPagosExternos>("/bancos/pagos-externos", { method: "GET" });
  },
  previsualizarPagosExternos(archivo: File): Promise<PrevisualizacionPagosExternos> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<PrevisualizacionPagosExternos>("/bancos/pagos-externos/previsualizar", {
      method: "POST",
      raw: fd,
    });
  },
  /** Se manda el MISMO archivo: la fuente de verdad es el archivo, no un estado a medias. */
  confirmarPagosExternos(
    archivo: File,
  ): Promise<{
    reporte: PrevisualizacionPagosExternos;
    carga_id: string;
    sellados: number;
    despues: ResumenPagosExternos;
  }> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch("/bancos/pagos-externos/confirmar", { method: "POST", raw: fd });
  },
  /** Quita las marcas de una carga entera, para deshacer una importación equivocada. */
  revertirPagosExternos(cargaID: string): Promise<{ quitados: number }> {
    return apiFetch<{ quitados: number }>(`/bancos/pagos-externos/${cargaID}/revertir`, {
      method: "POST",
    });
  },

  // --- Administración de bancos y cuentas (catálogo) ---
  bancos(incluirInactivos = false): Promise<BancoItem[]> {
    return apiFetch<BancoItem[]>("/bancos/catalogo/bancos", {
      method: "GET",
      query: incluirInactivos ? { incluir_inactivos: true } : {},
    });
  },
  crearBanco(nombre: string): Promise<BancoItem> {
    return apiFetch<BancoItem>("/bancos/catalogo/bancos", { method: "POST", json: { nombre } });
  },
  renombrarBanco(id: string, nombre: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/bancos/${id}`, { method: "PATCH", json: { nombre } });
  },
  eliminarBanco(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/bancos/${id}`, { method: "DELETE" });
  },
  cambiarActivoBanco(id: string, activo: boolean): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/bancos/${id}/activo`, { method: "POST", json: { activo } });
  },
  crearCuenta(input: CuentaInput): Promise<CuentaBancaria> {
    return apiFetch<CuentaBancaria>("/bancos/catalogo/cuentas", { method: "POST", json: input });
  },
  /** Alias y banco siempre; moneda e IBAN solo si la cuenta no tiene movimientos. */
  actualizarCuenta(id: string, cambio: CambioDeCuenta): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/cuentas/${id}`, { method: "PATCH", json: cambio });
  },
  usoDeCuenta(id: string): Promise<UsoDeCuenta> {
    return apiFetch<UsoDeCuenta>(`/bancos/catalogo/cuentas/${id}/uso`, { method: "GET" });
  },
  eliminarCuenta(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/cuentas/${id}`, { method: "DELETE" });
  },
  cambiarActivoCuenta(id: string, activo: boolean): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/cuentas/${id}/activo`, { method: "POST", json: { activo } });
  },
  /** Mueve TODO lo del concepto al destino y borra el origen. Irreversible. */
  fusionarConcepto(id: string, destinoId: string): Promise<ResumenFusion> {
    return apiFetch<ResumenFusion>(`/bancos/catalogo/conceptos/${id}/fusionar`, {
      method: "POST",
      json: { destino_id: destinoId },
    });
  },
  /** Si el destino vive en otro concepto, los movimientos cambian de concepto: hay que confirmarlo. */
  fusionarClasificacion(id: string, destinoId: string, confirmarCambioDeConcepto = false): Promise<ResumenFusion> {
    return apiFetch<ResumenFusion>(`/bancos/catalogo/clasificaciones/${id}/fusionar`, {
      method: "POST",
      json: { destino_id: destinoId, confirmar_cambio_de_concepto: confirmarCambioDeConcepto },
    });
  },
  conceptos(ambito?: AmbitoCatalogo): Promise<ConceptoCatalogo[]> {
    return apiFetch<ConceptoCatalogo[]>("/bancos/catalogo/conceptos", {
      method: "GET",
      query: ambito ? { ambito } : {},
    });
  },
  clasificaciones(ambito?: AmbitoCatalogo): Promise<ClasificacionCatalogo[]> {
    return apiFetch<ClasificacionCatalogo[]>("/bancos/catalogo/clasificaciones", {
      method: "GET",
      query: ambito ? { ambito } : {},
    });
  },
  cambiarVisibilidadCxP(id: string, visible: boolean): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/conceptos/${id}`, {
      method: "PATCH",
      json: { visible_cxp: visible },
    });
  },
  /** Oculta o muestra UNA clasificación para Contabilidad (el corte fino, mig 0080). */
  cambiarVisibilidadCxPClasificacion(id: string, visible: boolean): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/clasificaciones/${id}`, {
      method: "PATCH",
      json: { visible_cxp: visible },
    });
  },
  /** Declara si el concepto suma a ingresos, a gastos, o no entra al EBITDA. */
  cambiarNaturaleza(id: string, naturaleza: NaturalezaConcepto): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/conceptos/${id}`, {
      method: "PATCH",
      json: { naturaleza },
    });
  },
  crearConcepto(input: ConceptoInput): Promise<ConceptoCatalogo> {
    return apiFetch<ConceptoCatalogo>("/bancos/catalogo/conceptos", { method: "POST", json: input });
  },
  crearClasificacion(input: ClasificacionInput): Promise<ClasificacionCatalogo> {
    return apiFetch<ClasificacionCatalogo>("/bancos/catalogo/clasificaciones", {
      method: "POST",
      json: input,
    });
  },
  renombrarConcepto(id: string, nombre: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/conceptos/${id}`, { method: "PATCH", json: { nombre } });
  },
  /** Elimina un concepto SIN referencias (en uso → 422 con el detalle). */
  eliminarConcepto(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/conceptos/${id}`, { method: "DELETE" });
  },
  renombrarClasificacion(id: string, nombre: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/clasificaciones/${id}`, { method: "PATCH", json: { nombre } });
  },
  /** Mueve una clasificación (sin uso) a otro concepto (en uso → 422 con el detalle). */
  reasignarConceptoClasificacion(id: string, conceptoId: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/clasificaciones/${id}`, { method: "PATCH", json: { concepto_id: conceptoId } });
  },
  /** Elimina una clasificación SIN referencias (en uso → 422 con el detalle). */
  eliminarClasificacion(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/clasificaciones/${id}`, { method: "DELETE" });
  },

  // --- Importaciones ---
  /** multipart: sube el .xlsx y devuelve el PreviewResult. */
  importar(cuentaBancariaId: string, archivo: File): Promise<PreviewResult> {
    const fd = new FormData();
    fd.append("cuenta_bancaria_id", cuentaBancariaId);
    fd.append("archivo", archivo);
    return apiFetch<PreviewResult>("/bancos/importaciones", { method: "POST", raw: fd });
  },
  preview(importacionId: string): Promise<PreviewResult> {
    return apiFetch<PreviewResult>(`/bancos/importaciones/${importacionId}/preview`, {
      method: "GET",
    });
  },
  confirmar(importacionId: string, excluir: string[]): Promise<ConfirmarResult> {
    return apiFetch<ConfirmarResult>(`/bancos/importaciones/${importacionId}/confirmar`, {
      method: "POST",
      json: { excluir },
    });
  },

  // --- Cargar histórico (mig 0087) ---
  /** multipart: sube el .xlsx y devuelve el PLAN. No escribe nada todavía. */
  subirHistorico(archivo: File): Promise<PlanHistorico> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<PlanHistorico>("/bancos/importaciones/historico", { method: "POST", raw: fd });
  },
  /** Rearma la previsualización de una carga ya subida, sin volver a mandar el archivo. */
  previewHistorico(cargaId: string): Promise<PlanHistorico> {
    return apiFetch<PlanHistorico>(`/bancos/importaciones/historico/${cargaId}`, { method: "GET" });
  },
  /** Escribe: una importación POR CUENTA y sus movimientos, con la partida del archivo. */
  confirmarHistorico(cargaId: string): Promise<PlanHistorico> {
    return apiFetch<PlanHistorico>(`/bancos/importaciones/historico/${cargaId}/confirmar`, {
      method: "POST",
    });
  },

  // --- Cargas hechas y reversa de una carga (mig 0085) ---
  /** El historial de cargas de la empresa, la más reciente primero. */
  importaciones(filtros: FiltrosImportaciones): Promise<ListaImportaciones> {
    return apiFetch<ListaImportaciones>("/bancos/importaciones", {
      method: "GET",
      // Una cuenta vacía se omite: «sin filtro» es no mandar el parámetro, no mandarlo en blanco.
      query: {
        cuenta_bancaria_id: filtros.cuenta_bancaria_id || undefined,
        page: filtros.page,
        page_size: filtros.page_size,
      },
    });
  },
  // --- Sacar UN movimiento de los libros (mig 0093) ---
  //
  // La contraparte a escala de una fila de `revertirImportacion`. Existe porque hasta ahora, para
  // sacar un duplicado suelto, había que tirar abajo la carga entera.

  /** Saca UN movimiento de los libros. El motivo es obligatorio y queda en auditoría. */
  excluirMovimiento(movimientoId: string, motivo: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/bancos/movimientos/${movimientoId}/excluir`, {
      method: "POST",
      json: { motivo },
    });
  },
  /** Lo devuelve a los libros. Solo sirve para los excluidos a mano. */
  incluirMovimiento(movimientoId: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/bancos/movimientos/${movimientoId}/incluir`, { method: "POST" });
  },
  /** Lo que está fuera de los libros por decisión de alguien, con quién y por qué. */
  movimientosExcluidos(): Promise<{ items: MovimientoExcluido[]; total: number }> {
    return apiFetch<{ items: MovimientoExcluido[]; total: number }>("/bancos/movimientos/excluidos", {
      method: "GET",
    });
  },
  /**
   * Pares que PODRÍAN ser el mismo hecho cargado dos veces. No excluye nada: propone.
   *
   * `senales` (0 a 3) lo cuenta el servidor, para que la pantalla no invente su propio criterio.
   */
  duplicadosSospechosos(desde: string, hasta: string): Promise<RespuestaDuplicados> {
    return apiFetch<RespuestaDuplicados>("/bancos/movimientos/duplicados", {
      method: "GET",
      query: { desde, hasta },
    });
  },

  // --- Reemisiones del banco (mig 0118) ---

  /**
   * Pares que PODRÍAN ser el mismo hecho reemitido. No enlaza nada: propone.
   *
   * `dias_max` dice con qué ventana se buscó, para que la pantalla pueda explicarlo sin repetir el
   * número del servidor.
   */
  candidatosReemision(): Promise<{
    items: CandidatoReemision[];
    total: number;
    dias_max: number;
  }> {
    return apiFetch<{ items: CandidatoReemision[]; total: number; dias_max: number }>(
      "/bancos/movimientos/reemisiones/candidatos",
      { method: "GET" },
    );
  },
  /** Los enlaces ya hechos, el más reciente primero. */
  reemisiones(): Promise<{ items: Reemision[]; total: number }> {
    return apiFetch<{ items: Reemision[]; total: number }>("/bancos/movimientos/reemisiones", {
      method: "GET",
    });
  },
  /**
   * Declara que dos movimientos son el mismo hecho.
   *
   * `vigenteId` es el que SE QUEDA en los libros; `reemplazaA` el que sale. El orden importa y lo
   * decide quien llama: lo normal es dejar el más reciente —es el que el banco va a reportar— pero
   * no siempre.
   */
  enlazarReemision(
    vigenteId: string,
    reemplazaA: string,
    motivo: string,
  ): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/bancos/movimientos/${vigenteId}/reemplaza`, {
      method: "POST",
      json: { reemplaza_a: reemplazaA, motivo },
    });
  },
  /** Rompe el enlace y devuelve a los libros el que había salido. */
  deshacerReemision(vigenteId: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/bancos/movimientos/${vigenteId}/deshacer-reemplazo`, {
      method: "POST",
    });
  },

  // --- Dividir un movimiento entre partidas (mig 0094) ---

  /**
   * Aparta parte de un movimiento a otra clasificación.
   *
   * Devuelve el REPARTO COMPLETO, con `cuadra` calculado por el servidor: la invariante es del
   * dominio y dos implementaciones de la misma comprobación son dos oportunidades de que una diga
   * que cuadra cuando no.
   */
  dividirMovimiento(
    movimientoId: string,
    in_: { monto: string; concepto_id?: string; clasificacion_id: string; departamento_id?: string; sede_id?: string; motivo?: string },
  ): Promise<DivisionMovimiento> {
    return apiFetch<DivisionMovimiento>(`/bancos/movimientos/${movimientoId}/dividir`, {
      method: "POST",
      json: in_,
    });
  },
  /** Devuelve UNA parte a su movimiento principal. El id es el de la parte. */
  deshacerDivision(parteId: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/bancos/movimientos/${parteId}/deshacer-division`, {
      method: "POST",
    });
  },
  /** El reparto completo. Sirve con el id del principal o con el de cualquier parte. */
  partesDeMovimiento(movimientoId: string): Promise<DivisionMovimiento> {
    return apiFetch<DivisionMovimiento>(`/bancos/movimientos/${movimientoId}/partes`, { method: "GET" });
  },

  /** Saca de los libros TODOS los movimientos de una carga. El motivo es obligatorio. */
  revertirImportacion(importacionId: string, motivo: string): Promise<ResultadoReversa> {
    return apiFetch<ResultadoReversa>(`/bancos/importaciones/${importacionId}/revertir`, {
      method: "POST",
      json: { motivo },
    });
  },
  /** Vuelve a poner en los libros lo que ESA reversa excluyó. El motivo queda en auditoría. */
  deshacerReversaImportacion(
    importacionId: string,
    motivo: string,
  ): Promise<ResultadoDeshacerReversa> {
    return apiFetch<ResultadoDeshacerReversa>(
      `/bancos/importaciones/${importacionId}/deshacer-reversa`,
      { method: "POST", json: { motivo } },
    );
  },

  // --- Movimientos ---
  /** Resumen (cuántos y cuánto) de la selección activa: mismos filtros que la lista. */
  resumenSeleccion(filtros: FiltrosMovimientos, agrupar: AgruparResumen): Promise<ResumenSeleccion> {
    // page/page_size no aplican: el resumen es de TODO el filtro, no de la página.
    const { page: _p, page_size: _ps, ...resto } = filtros;
    return apiFetch<ResumenSeleccion>("/bancos/movimientos/resumen", {
      method: "GET",
      query: { ...resto, agrupar },
    });
  },
  movimientos(filtros: FiltrosMovimientos): Promise<ListaMovimientos> {
    return apiFetch<ListaMovimientos>("/bancos/movimientos", {
      method: "GET",
      query: { ...filtros },
    });
  },

  // --- Consulta por SEGMENTO (mig 0077) ---
  //
  // La puerta del equipo de una partida. Es un endpoint propio y no `/bancos/movimientos`: el
  // recorte por alcance lo aplica el servidor SIEMPRE, no es un filtro que se pueda quitar.
  /** Los créditos de las partidas que consulta el rol del usuario. */
  miSegmento(filtros: FiltrosMovimientos): Promise<MiSegmento> {
    return apiFetch<MiSegmento>("/bancos/mi-segmento/movimientos", {
      method: "GET",
      query: { ...filtros },
    });
  },
  /**
   * Los avisos que hizo QUIEN PREGUNTA (usuario y empresa salen del token), abiertos y resueltos,
   * aunque el movimiento ya no esté en su alcance.
   */
  misAvisos(page: number, pageSize: number): Promise<ListaMisAvisos> {
    return apiFetch<ListaMisAvisos>("/bancos/mi-segmento/mis-avisos", {
      method: "GET",
      query: { page, page_size: pageSize },
    });
  },
  /**
   * Avisa que un movimiento quedó mal segmentado —o, desde el bloque «todavía sin partida», que sí
   * es de la partida—. El motivo es obligatorio.
   */
  reportarSegmentacion(movimientoId: string, motivo: string): Promise<void> {
    return apiFetch<void>("/bancos/mi-segmento/reportes", {
      method: "POST",
      json: { movimiento_id: movimientoId, motivo },
    });
  },
  /**
   * Busca un movimiento que el equipo espera y no ve, por fecha y monto EXACTOS.
   *
   * POST aunque solo lea: cada consulta queda en auditoría, y así el monto no viaja en la URL.
   */
  buscarFaltante(fecha: string, monto: string): Promise<ResultadoFaltante> {
    return apiFetch<ResultadoFaltante>("/bancos/mi-segmento/buscar", {
      method: "POST",
      json: { fecha, monto },
    });
  },
  /** Avisa de un movimiento que no aparece. El servidor lo engancha si puede identificarlo. */
  reportarFaltante(fecha: string, monto: string, referencia: string, motivo: string): Promise<void> {
    return apiFetch<void>("/bancos/mi-segmento/faltantes", {
      method: "POST",
      json: { fecha, monto, referencia, motivo },
    });
  },
  /** Los roles elegibles y el alcance ya asignado (para la columna del catálogo). */
  alcanceConsulta(): Promise<AlcanceConsulta> {
    return apiFetch<AlcanceConsulta>("/bancos/catalogo/consulta", { method: "GET" });
  },
  /** Reemplaza los roles que consultan una partida. Lista vacía = ningún equipo la consulta. */
  guardarConsultaDePartida(clasificacionId: string, rolIds: string[]): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/clasificaciones/${clasificacionId}/consulta`, {
      method: "PUT",
      json: { rol_ids: rolIds },
    });
  },
  /** Los avisos de mala segmentación, para quien clasifica. */
  reportesSegmentacion(soloPendientes = true): Promise<{ reportes: ReporteSegmentacion[] }> {
    return apiFetch<{ reportes: ReporteSegmentacion[] }>("/bancos/reportes-segmentacion", {
      method: "GET",
      query: soloPendientes ? { pendientes: "1" } : {},
    });
  },
  /** Cierra un aviso. SIN_CAMBIO exige explicarle al equipo por qué la partida está bien. */
  resolverReporte(
    reporteId: string,
    resolucion: "RECLASIFICADO" | "SIN_CAMBIO",
    respuesta = "",
  ): Promise<void> {
    return apiFetch<void>(`/bancos/reportes-segmentacion/${reporteId}/resolver`, {
      method: "POST",
      json: { resolucion, respuesta },
    });
  },
  /** Trae TODOS los movimientos que cumplen el filtro, paginando hasta agotar (para exportar). */
  async todosMovimientos(filtros: FiltrosMovimientos): Promise<MovimientoRow[]> {
    const acc: MovimientoRow[] = [];
    const size = 500;
    let page = 1;
    for (;;) {
      const r = await bancosApi.movimientos({ ...filtros, page, page_size: size });
      acc.push(...r.items);
      if (r.items.length === 0 || acc.length >= r.total) break;
      page++;
    }
    return acc;
  },
  clasificar(
    movimientoId: string,
    conceptoId: string,
    clasificacionId: string,
  ): Promise<void> {
    return apiFetch<void>(`/bancos/movimientos/${movimientoId}/clasificacion`, {
      method: "PATCH",
      json: { concepto_id: conceptoId, clasificacion_id: clasificacionId },
    });
  },

  // --- Reglas (motor que aprende) ---
  reglas(): Promise<Regla[]> {
    return apiFetch<Regla[]>("/bancos/reglas", { method: "GET" });
  },
  crearRegla(regla: ReglaClasificacionInput): Promise<ReglaResult> {
    return apiFetch<ReglaResult>("/bancos/reglas", { method: "POST", json: regla });
  },
  actualizarRegla(id: string, input: ReglaUpdateInput): Promise<void> {
    return apiFetch<void>(`/bancos/reglas/${id}`, { method: "PATCH", json: input });
  },
  eliminarRegla(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/reglas/${id}`, { method: "DELETE" });
  },
  /** Propuesta de regla tras clasificar a mano (banner "¿Crear regla?"). */
  sugerenciaRegla(movimientoId: string): Promise<SugerenciaRegla> {
    return apiFetch<SugerenciaRegla>("/bancos/reglas/sugerencia", {
      method: "GET",
      query: { movimiento_id: movimientoId },
    });
  },
  /** Clasifica un bloque de movimientos en un solo golpe (quedan REVISADO). */
  clasificarMasivo(
    movimientoIds: string[],
    conceptoId: string,
    clasificacionId: string,
  ): Promise<{ clasificados: number }> {
    return apiFetch<{ clasificados: number }>("/bancos/movimientos/clasificar-masivo", {
      method: "POST",
      json: { movimiento_ids: movimientoIds, concepto_id: conceptoId, clasificacion_id: clasificacionId },
    });
  },
  /** Conteos por estado (KPI % auto-clasificado). Sin período = histórico completo. */
  resumenClasificacion(periodo?: string): Promise<ResumenClasif> {
    return apiFetch<ResumenClasif>("/bancos/clasificacion/resumen", {
      method: "GET",
      query: periodo ? { periodo } : {},
    });
  },

  // --- Tipo de cambio ---
  registrarCotizacion(cotizacion: CotizacionInput): Promise<void> {
    return apiFetch<void>("/bancos/cotizaciones", { method: "POST", json: cotizacion });
  },
  tipoCambio(anio: number, mes: number): Promise<TipoCambioMes> {
    return apiFetch<TipoCambioMes>(`/bancos/tipo-cambio/${anio}/${mes}`, { method: "GET" });
  },
  congelarTipoCambio(anio: number, mes: number): Promise<void> {
    return apiFetch<void>(`/bancos/tipo-cambio/${anio}/${mes}/congelar`, { method: "POST" });
  },
  sincronizarBCCR(fecha?: string): Promise<ResultadoSync> {
    return apiFetch<ResultadoSync>("/bancos/tipo-cambio/sync", {
      method: "POST",
      json: fecha ? { fecha } : {},
    });
  },
  ultimoSyncBCCR(): Promise<UltimoSync> {
    return apiFetch<UltimoSync>("/bancos/tipo-cambio/ultimo-sync", { method: "GET" });
  },

  // --- Parámetros por empresa (Fase D) ---
  parametros(): Promise<Parametros> {
    return apiFetch<Parametros>("/bancos/parametros", { method: "GET" });
  },
  actualizarTolerancia(toleranciaPct: string): Promise<void> {
    return apiFetch<void>("/bancos/parametros/tolerancia", {
      method: "PATCH",
      json: { tolerancia_pct: toleranciaPct },
    });
  },

  // --- Exportaciones .xlsx (Fase D) — devuelven el binario para descargar ---
  /**
   * Exporta con los MISMOS filtros de la hoja de trabajo, más las listas en plural. Las listas
   * van separadas por comas: el backend acepta esa forma y también el parámetro repetido.
   */
  /**
   * `agrupar` es PRESENTACIÓN, no filtro: "partida" saca bandas Concepto › Clasificación con
   * subtotales, "ninguno" saca el listado corrido por fecha (con la partida en columnas y
   * autofiltro). Por defecto agrupado, que es la forma ya aprobada.
   */
  exportarMovimientosXLSX(f: FiltrosMovimientos, agrupar: AgruparReporte = "partida"): Promise<DescargaArchivo> {
    return apiFetch<DescargaArchivo>("/bancos/exportaciones/movimientos", {
      method: "GET",
      query: { ...f, agrupar },
      // El nombre lo pone el SERVIDOR, que es el único que sabe si los meses pedidos son
      // contiguos («2026-01_a_2026-03») o sueltos («seleccion-3-periodos»). El cliente lo
      // reinventaba como primero_a_último y con huecos bajaba un archivo que anunciaba ocho
      // meses trayendo dos.
      blobConNombre: true,
    });
  },
  exportarCuadreXLSX(periodo: string): Promise<Blob> {
    return apiFetch<Blob>("/bancos/exportaciones/cuadre", {
      method: "GET",
      query: { periodo },
      blob: true,
    });
  },
  /**
   * El análisis de partidas en .xlsx, con el MISMO rango y filtro que la pantalla.
   *
   * El nombre lo pone el servidor, igual que en el detalle de movimientos: ahí vive el nombre de
   * la empresa y el rango efectivo.
   */
  exportarAnalisisXLSX(
    desde: string,
    hasta: string,
    grupo: string,
    comparar: boolean,
  ): Promise<DescargaArchivo> {
    return apiFetch<DescargaArchivo>("/bancos/analisis/partidas/export", {
      method: "GET",
      query: { desde, hasta, grupo, comparar: comparar ? "1" : undefined },
      blobConNombre: true,
    });
  },

  /**
   * El control presupuestario en .xlsx.
   *
   * `busca` y `estado` son los dos filtros que la tabla aplica en el cliente, y viajan al
   * servidor para que el archivo traiga exactamente las filas que se están mirando: un .xlsx que
   * no coincide con la pantalla de la que salió se descubre en la reunión, no antes.
   */
  exportarControlXLSX(
    desde: string,
    hasta: string,
    agruparPor: string,
    busca: string,
    estado: string,
  ): Promise<DescargaArchivo> {
    return apiFetch<DescargaArchivo>("/bancos/control/export", {
      method: "GET",
      query: {
        desde,
        hasta,
        agrupar_por: agruparPor,
        busca: busca.trim() || undefined,
        estado: estado || undefined,
      },
      blobConNombre: true,
    });
  },

  // --- Cuadre / dashboard ---
  cuadre(periodo: string): Promise<CuadreConcepto[]> {
    return apiFetch<CuadreConcepto[]>("/bancos/cuadre", { method: "GET", query: { periodo } });
  },
  cuadreArbol(periodo: string): Promise<CuadreArbol> {
    return apiFetch<CuadreArbol>("/bancos/cuadre/arbol", { method: "GET", query: { periodo } });
  },
  dashboard(periodo: string): Promise<DashboardData> {
    return apiFetch<DashboardData>("/bancos/dashboard", { method: "GET", query: { periodo } });
  },

  // --- Análisis visual (Fase B) ---
  serieMensual(hasta: string, meses = 12): Promise<SerieMensualPunto[]> {
    return apiFetch<SerieMensualPunto[]>("/bancos/analisis/serie-mensual", {
      method: "GET",
      query: { hasta, meses },
    });
  },
  /**
   * El día a día de unas partidas concretas. SIN clasificaciones el servidor devuelve vacío a
   * propósito: es una pregunta sobre partidas elegidas, no sobre las 168 del catálogo.
   */
  analisisPartidasDiario(
    desde: string,
    hasta: string,
    clasificaciones: string[],
  ): Promise<AnalisisDiario> {
    return apiFetch<AnalisisDiario>("/bancos/analisis/partidas/diario", {
      method: "GET",
      query: { desde, hasta, clasificaciones: clasificaciones.join(",") },
    });
  },
  /**
   * El flujo esperado de los próximos meses. `desde`/`hasta` acotan el HISTÓRICO del que sale el
   * patrón; `meses` cuántos se proyectan hacia adelante.
   */
  flujoProyectado(desde: string, hasta: string, meses: number): Promise<FlujoProyectado> {
    return apiFetch<FlujoProyectado>("/bancos/analisis/flujo", {
      method: "GET",
      query: { desde, hasta, meses: String(meses) },
    });
  },
  analisisPartidas(desde: string, hasta: string, comparar = false): Promise<AnalisisPartidas> {
    return apiFetch<AnalisisPartidas>("/bancos/analisis/partidas", {
      method: "GET",
      query: { desde, hasta, comparar: comparar ? "1" : undefined },
    });
  },
  calendarioDiario(periodo: string): Promise<DiaCalendario[]> {
    return apiFetch<DiaCalendario[]>("/bancos/analisis/calendario", {
      method: "GET",
      query: { periodo },
    });
  },
  resumenPorCuenta(periodo: string): Promise<CuentaResumen[]> {
    return apiFetch<CuentaResumen[]>("/bancos/analisis/cuentas", {
      method: "GET",
      query: { periodo },
    });
  },

  // --- Proyecciones (Fase C) ---
  proyeccion(periodo: string, metodo: MetodoProyeccion, metaPct: string): Promise<ProyeccionResultado> {
    return apiFetch<ProyeccionResultado>("/bancos/proyecciones", {
      method: "GET",
      query: { periodo, metodo, meta_pct: metaPct },
    });
  },
  guardarEscenario(
    periodo: string,
    metodo: MetodoProyeccion,
    metaPct: string,
  ): Promise<{ escenario_id: string; resultado: ProyeccionResultado }> {
    return apiFetch<{ escenario_id: string; resultado: ProyeccionResultado }>("/bancos/proyecciones", {
      method: "POST",
      json: { periodo, metodo, meta_crecimiento_pct: metaPct },
    });
  },
  escenarios(periodo?: string): Promise<EscenarioGuardado[]> {
    return apiFetch<EscenarioGuardado[]>("/bancos/proyecciones/escenarios", {
      method: "GET",
      query: periodo ? { periodo } : {},
    });
  },

  // --- Traslados ---
  propuestasTraslado(periodo: string): Promise<PropuestaTraslado[]> {
    return apiFetch<PropuestaTraslado[]>("/bancos/traslados/propuestas", {
      method: "GET",
      query: { periodo },
    });
  },
  emparejar(movimientoDebitoId: string, movimientoCreditoId: string): Promise<void> {
    return apiFetch<void>("/bancos/traslados/emparejar", {
      method: "POST",
      json: {
        movimiento_debito_id: movimientoDebitoId,
        movimiento_credito_id: movimientoCreditoId,
      },
    });
  },
  desemparejar(movimientoId: string): Promise<void> {
    return apiFetch<void>("/bancos/traslados/desemparejar", {
      method: "POST",
      json: { movimiento_id: movimientoId },
    });
  },

  // --- Períodos ---
  periodo(anio: number, mes: number): Promise<PeriodoEstado> {
    return apiFetch<PeriodoEstado>(`/bancos/periodos/${anio}/${mes}`, { method: "GET" });
  },
  cerrarPeriodo(anio: number, mes: number): Promise<void> {
    return apiFetch<void>(`/bancos/periodos/${anio}/${mes}/cerrar`, { method: "POST" });
  },

  // --- Diccionario del catálogo (Concepto › Clasificación + palabras clave) ---
  // --- Dimensiones del gasto (departamento y sede) y control presupuestario ---

  sedes(incluirInactivas = false): Promise<Sede[]> {
    return apiFetch<Sede[]>("/bancos/catalogo/sedes", {
      method: "GET",
      query: incluirInactivas ? { incluir_inactivas: "true" } : {},
    });
  },
  crearSede(nombre: string, codigo = ""): Promise<Sede> {
    return apiFetch<Sede>("/bancos/catalogo/sedes", { method: "POST", json: { nombre, codigo } });
  },
  renombrarSede(id: string, nombre: string, codigo = ""): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/sedes/${id}`, { method: "PATCH", json: { nombre, codigo } });
  },
  cambiarActivoSede(id: string, activo: boolean): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/sedes/${id}/activo`, { method: "POST", json: { activo } });
  },

  usoDeSede(id: string): Promise<UsoCatalogo> {
    return apiFetch<UsoCatalogo>(`/bancos/catalogo/sedes/${id}/uso`, { method: "GET" });
  },
  eliminarSede(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/sedes/${id}`, { method: "DELETE" });
  },

  /**
   * Los departamentos de la empresa. Es el MISMO catálogo que usa CxP (una sola tabla): editarlo
   * acá lo cambia allá, que es justamente lo que se quiere.
   */
  departamentosDeBancos(incluirInactivos = false): Promise<DepartamentoRef[]> {
    return apiFetch<DepartamentoRef[]>("/bancos/catalogo/departamentos", {
      method: "GET",
      query: incluirInactivos ? { incluir_inactivos: true } : {},
    });
  },
  crearDepartamento(nombre: string, codigo = ""): Promise<DepartamentoRef> {
    return apiFetch<DepartamentoRef>("/bancos/catalogo/departamentos", {
      method: "POST",
      json: { nombre, codigo },
    });
  },
  renombrarDepartamento(id: string, nombre: string, codigo = ""): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/departamentos/${id}`, {
      method: "PATCH",
      json: { nombre, codigo },
    });
  },
  cambiarActivoDepartamento(id: string, activo: boolean): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/departamentos/${id}/activo`, {
      method: "POST",
      json: { activo },
    });
  },
  usoDeDepartamento(id: string): Promise<UsoCatalogo> {
    return apiFetch<UsoCatalogo>(`/bancos/catalogo/departamentos/${id}/uso`, { method: "GET" });
  },
  eliminarDepartamento(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/departamentos/${id}`, { method: "DELETE" });
  },

  /**
   * Define el departamento y la sede POR DEFECTO de una partida. Devuelve cuántos movimientos
   * quedan atribuidos con ese solo cambio — incluida toda la historia, sin reprocesar nada.
   * Un id vacío QUITA la asignación.
   */
  asignarDimensionesPartida(
    clasificacionId: string,
    v: { departamento_id: string; sede_id: string },
  ): Promise<{ movimientos_afectados: number }> {
    return apiFetch<{ movimientos_afectados: number }>(
      `/bancos/clasificaciones/${clasificacionId}/dimensiones`,
      { method: "PATCH", json: v },
    );
  },

  /** La excepción: este movimiento no es del departamento de su partida. */
  asignarDimensionesMovimiento(
    movimientoId: string,
    v: { departamento_id: string; sede_id: string },
  ): Promise<void> {
    return apiFetch<void>(`/bancos/movimientos/${movimientoId}/dimensiones`, {
      method: "PATCH",
      json: v,
    });
  },

  /** El control recortado a MIS áreas. Endpoint propio: no es `/bancos/control` con un filtro. */
  miPresupuesto(desde: string, hasta: string): Promise<MiPresupuesto> {
    return apiFetch<MiPresupuesto>("/bancos/mi-presupuesto", {
      method: "GET",
      query: { desde, hasta },
    });
  },

  /** El ingreso recortado a MIS partidas (mig 0125). Permiso aparte del de gasto. */
  miIngreso(desde: string, hasta: string): Promise<MiIngreso> {
    return apiFetch<MiIngreso>("/bancos/mi-ingreso", {
      method: "GET",
      query: { desde, hasta },
    });
  },

  /** Qué meses tiene cargados la empresa. Sin permiso de módulo: lo usa la barra de todas las pantallas. */
  periodos(): Promise<PeriodosDeLaEmpresa> {
    return apiFetch<PeriodosDeLaEmpresa>("/bancos/periodos", { method: "GET" });
  },

  /** La marca de la empresa activa: su color y si tiene logotipo. */
  marca(): Promise<MarcaDeEmpresa> {
    return apiFetch<MarcaDeEmpresa>("/bancos/marca", { method: "GET" });
  },
  /**
   * Los bytes del logotipo, como blob.
   *
   * NO se puede poner la URL directa en un `<img src>`: el endpoint exige el token y una etiqueta
   * `<img>` no manda encabezados, así que devolvería 401. Se baja con el cliente autenticado y la
   * pantalla lo muestra con `URL.createObjectURL`.
   */
  logoMarca(version: string): Promise<Blob> {
    // La marca de tiempo de la última edición va en la URL, y no es decorativa: la respuesta trae
    // `Cache-Control: private, max-age=300`, así que con una URL fija el navegador sigue sirviendo
    // el logotipo ANTERIOR durante cinco minutos, incluso recargando la página. Quien acababa de
    // cargar su logo veía el viejo y volvía a cargarlo creyendo que no había servido. El campo
    // `actualizada_en` existía para esto desde la mig 0126, pero nunca se había llegado a usar.
    const v = version ? `?v=${encodeURIComponent(version)}` : "";
    return apiFetch<Blob>(`/bancos/marca/logo${v}`, { method: "GET", blob: true });
  },
  /** Guarda el color de marca. Vacío lo quita y la empresa vuelve al verde del grupo. */
  guardarColorMarca(color: string): Promise<MarcaDeEmpresa> {
    return apiFetch<MarcaDeEmpresa>("/bancos/marca/color", { method: "PUT", json: { color } });
  },
  /** Sube el logotipo (PNG, JPG, WEBP o SVG, hasta 512 KB). */
  subirLogoMarca(archivo: File): Promise<MarcaDeEmpresa> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<MarcaDeEmpresa>("/bancos/marca/logo", { method: "POST", raw: fd });
  },
  quitarLogoMarca(): Promise<MarcaDeEmpresa> {
    return apiFetch<MarcaDeEmpresa>("/bancos/marca/logo", { method: "DELETE" });
  },

  /** El desglose de MI área: en qué partidas se fue el gasto y en qué meses. */
  misPartidasDeArea(
    desde: string,
    hasta: string,
    departamentoId: string,
    dia?: RangoDias,
  ): Promise<GastoPartidaDimension[]> {
    return apiFetch<GastoPartidaDimension[]>("/bancos/mi-presupuesto/partidas", {
      method: "GET",
      query: { desde, hasta, departamento_id: departamentoId, ...diasEnLaConsulta(dia) },
    });
  },

  /** El mes a mes de MIS partidas de ingreso. */
  miSerieDeIngreso(
    desde: string,
    hasta: string,
    dia?: RangoDias,
  ): Promise<MiIngresoSerie> {
    return apiFetch<MiIngresoSerie>("/bancos/mi-ingreso/serie", {
      method: "GET",
      query: { desde, hasta, ...diasEnLaConsulta(dia) },
    });
  },

  /** Mi área mes a mes: cada mes contra SU propio presupuesto. */
  miPresupuestoMeses(
    desde: string,
    hasta: string,
    departamentoId: string,
    dia?: RangoDias,
  ): Promise<MiPresupuestoMensual> {
    return apiFetch<MiPresupuestoMensual>("/bancos/mi-presupuesto/meses", {
      method: "GET",
      query: { desde, hasta, departamento_id: departamentoId, ...diasEnLaConsulta(dia) },
    });
  },

  /** Mis partidas de ingreso mes a mes: cada mes contra SU propia meta. */
  miIngresoMeses(
    desde: string,
    hasta: string,
    dia?: RangoDias,
  ): Promise<MiIngresoMensual> {
    return apiFetch<MiIngresoMensual>("/bancos/mi-ingreso/meses", {
      method: "GET",
      query: { desde, hasta, ...diasEnLaConsulta(dia) },
    });
  },

  /** «Qué ve» una persona: sus áreas de gasto y sus partidas de ingreso. */
  alcanceDeUsuario(usuarioId: string): Promise<AlcanceDelUsuario> {
    return apiFetch<AlcanceDelUsuario>(`/bancos/usuarios/${usuarioId}/alcance`, { method: "GET" });
  },
  /** Reemplaza las áreas. OJO: también define quién valida las facturas del área en CxP. */
  guardarAreasDeUsuario(usuarioId: string, areas: AreaAsignada[]): Promise<AlcanceDelUsuario> {
    return apiFetch<AlcanceDelUsuario>(`/bancos/usuarios/${usuarioId}/alcance/areas`, {
      method: "PUT",
      json: { areas },
    });
  },
  /** Reemplaza las partidas de ingreso. Solo acepta partidas de naturaleza INGRESO. */
  guardarPartidasDeUsuario(usuarioId: string, clasificacionIds: string[]): Promise<AlcanceDelUsuario> {
    return apiFetch<AlcanceDelUsuario>(`/bancos/usuarios/${usuarioId}/alcance/partidas`, {
      method: "PUT",
      json: { clasificacion_ids: clasificacionIds },
    });
  },
  control(
    desde: string,
    hasta: string,
    agruparPor: AgruparControlPor,
  ): Promise<ControlPresupuestario> {
    // El umbral ya no viaja: el semáforo sale de la política de la empresa (mig 0130), que el
    // servidor lee solo y devuelve en la respuesta para que la pantalla pueda mostrarla.
    return apiFetch<ControlPresupuestario>("/bancos/control", {
      method: "GET",
      query: { desde, hasta, agrupar_por: agruparPor },
    });
  },

  // ── Gerencias y umbrales (mig 0130) ──────────────────────────────────────

  /** El catálogo de gerencias. `soloActivas` es lo que necesita un selector. */
  gerencias(soloActivas = false): Promise<{ gerencias: Gerencia[] }> {
    return apiFetch<{ gerencias: Gerencia[] }>("/bancos/gerencias", {
      method: "GET",
      query: soloActivas ? { activas: "1" } : {},
    });
  },
  crearGerencia(nombre: string, codigo = ""): Promise<Gerencia> {
    return apiFetch<Gerencia>("/bancos/gerencias", { method: "POST", json: { nombre, codigo } });
  },
  actualizarGerencia(id: string, nombre: string, codigo = "", orden = 0): Promise<void> {
    return apiFetch<void>(`/bancos/gerencias/${id}`, {
      method: "PATCH",
      json: { nombre, codigo, orden },
    });
  },
  cambiarActivoGerencia(id: string, activo: boolean): Promise<void> {
    return apiFetch<void>(`/bancos/gerencias/${id}/activo`, { method: "POST", json: { activo } });
  },
  eliminarGerencia(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/gerencias/${id}`, { method: "DELETE" });
  },
  /** Decide a qué gerencia sube un departamento. Vacío lo deja sin atribuir. */
  atribuirDepartamento(departamentoId: string, gerenciaId: string): Promise<void> {
    return apiFetch<void>(`/bancos/catalogo/departamentos/${departamentoId}/gerencia`, {
      method: "POST",
      json: { gerencia_id: gerenciaId },
    });
  },
  /** Los umbrales vigentes. Los lee cualquiera que vea el control: es contra qué se lo juzga. */
  politicaPresupuesto(): Promise<PoliticaPresupuesto> {
    return apiFetch<PoliticaPresupuesto>("/bancos/politica-presupuesto", { method: "GET" });
  },
  guardarPoliticaPresupuesto(
    umbralAviso: string,
    umbralCritico: string,
    nota: string,
  ): Promise<PoliticaPresupuesto> {
    return apiFetch<PoliticaPresupuesto>("/bancos/politica-presupuesto", {
      method: "PUT",
      json: { umbral_aviso: umbralAviso, umbral_critico: umbralCritico, nota },
    });
  },

  /** Las partidas de una dimensión. `id` vacío pide el gasto SIN atribuir. */
  partidasDeDimension(
    desde: string,
    hasta: string,
    agruparPor: "departamento" | "sede",
    id: string,
  ): Promise<GastoPartidaDimension[]> {
    return apiFetch<GastoPartidaDimension[]>("/bancos/control/partidas", {
      method: "GET",
      query: { desde, hasta, agrupar_por: agruparPor, ...(id ? { id } : {}) },
    });
  },

  presupuesto(desde: string, hasta: string): Promise<PresupuestoLinea[]> {
    return apiFetch<PresupuestoLinea[]>("/bancos/presupuesto", {
      method: "GET",
      query: { desde, hasta },
    });
  },
  /** Quién tocó el presupuesto. `departamentoId` vacío trae los de toda la empresa. */
  auditoriaPresupuesto(departamentoId: string, limite: number): Promise<MovimientoPresupuesto[]> {
    return apiFetch<MovimientoPresupuesto[]>("/bancos/presupuesto/auditoria", {
      method: "GET",
      query: { departamento_id: departamentoId || undefined, limite },
    });
  },
  /** Sin `clasificacion_id` fija el TOTAL del departamento; con él, el subpresupuesto de la partida. */
  guardarPresupuesto(v: {
    departamento_id: string;
    periodo: string;
    monto: string;
    nota?: string;
    clasificacion_id?: string;
  }): Promise<void> {
    return apiFetch<void>("/bancos/presupuesto", { method: "PUT", json: v });
  },
  /**
   * Declara el MISMO monto mensual en todos los meses del rango, en una sola operación.
   *
   * No reemplaza a `guardarPresupuesto`: ese sigue siendo el camino para corregir un mes suelto.
   * Devuelve el resumen porque la pantalla tiene que poder decir cuántos meses PISÓ.
   */
  guardarPresupuestoEnRango(v: {
    departamento_id: string;
    desde: string;
    hasta: string;
    monto: string;
    nota?: string;
    clasificacion_id?: string;
  }): Promise<ResumenPresupuestoGuardado> {
    return apiFetch<ResumenPresupuestoGuardado>("/bancos/presupuesto/rango", {
      method: "PUT",
      json: v,
    });
  },
  borrarPresupuesto(departamentoId: string, periodo: string, clasificacionId = ""): Promise<void> {
    return apiFetch<void>("/bancos/presupuesto", {
      method: "DELETE",
      query: {
        departamento_id: departamentoId,
        periodo,
        ...(clasificacionId ? { clasificacion_id: clasificacionId } : {}),
      },
    });
  },

  // --- Traer la clasificación hecha en Excel ---

  /** Baja la plantilla que se llena en Excel y se vuelve a subir. El nombre lo pone el servidor. */
  plantillaClasificacion(
    desde: string,
    hasta: string,
    soloSinClasificar = true,
  ): Promise<{ blob: Blob; filename: string }> {
    return apiFetch<{ blob: Blob; filename: string }>(
      "/bancos/movimientos/plantilla-clasificacion",
      {
        method: "GET",
        query: { desde, hasta, solo_sin_clasificar: soloSinClasificar ? "true" : "false" },
        blobConNombre: true,
      },
    );
  },

  /**
   * Sube el Excel con las partidas. Sin `aplicar` solo previsualiza: no escribe nada.
   * `reemplazar` cambia también lo que YA tenía otra partida; por defecto eso no se toca.
   */
  clasificarDesdeExcel(
    archivo: File,
    opts: { cuentaBancariaId?: string; reemplazar?: boolean; aplicar?: boolean } = {},
  ): Promise<PlanClasifExcel> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    if (opts.cuentaBancariaId) fd.append("cuenta_bancaria_id", opts.cuentaBancariaId);
    return apiFetch<PlanClasifExcel>("/bancos/movimientos/clasificar-excel", {
      method: "POST",
      raw: fd,
      query: {
        ...(opts.aplicar ? { aplicar: "true" } : {}),
        ...(opts.reemplazar ? { reemplazar: "true" } : {}),
      },
    });
  },

  exportarDiccionario(): Promise<Blob> {
    return apiFetch<Blob>("/bancos/catalogo/diccionario", { method: "GET", blob: true });
  },
  /** aplicar=false previsualiza; true escribe. El plan que se ve es el que se aplica. */
  importarDiccionario(archivo: File, aplicar: boolean): Promise<PlanDiccionario> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<PlanDiccionario>("/bancos/catalogo/diccionario", {
      method: "POST",
      raw: fd,
      query: aplicar ? { aplicar: "true" } : {},
    });
  },

  // --- Patrones sin clasificar ---
  patrones(periodo?: string): Promise<PatronSugerido[]> {
    return apiFetch<PatronSugerido[]>("/bancos/patrones", {
      method: "GET",
      query: periodo ? { periodo } : {},
    });
  },

  // --- Tesorería: saldo diario, checklist de carga y conciliación (Tanda 1) ---
  tesoreria(fecha?: string): Promise<Tesoreria> {
    return apiFetch<Tesoreria>("/bancos/tesoreria", { method: "GET", query: fecha ? { fecha } : {} });
  },
  guardarSaldos(fecha: string, saldos: SaldoInput[]): Promise<{ guardados: number }> {
    return apiFetch<{ guardados: number }>("/bancos/saldos", { method: "PUT", json: { fecha, saldos } });
  },
  carga(periodo?: string): Promise<CargaCuenta[]> {
    return apiFetch<CargaCuenta[]>("/bancos/carga", { method: "GET", query: periodo ? { periodo } : {} });
  },
  revisarSaldos(fecha: string, congelar: boolean, motivo?: string): Promise<{ cuentas: number; congelados: boolean }> {
    return apiFetch<{ cuentas: number; congelados: boolean }>("/bancos/saldos/revisar", {
      method: "POST",
      json: { fecha, congelar, motivo: motivo ?? "" },
    });
  },
  conciliacion(periodo: string): Promise<Conciliacion> {
    return apiFetch<Conciliacion>("/bancos/conciliacion", { method: "GET", query: { periodo } });
  },
  registrarPartida(input: PartidaInput): Promise<{ id: string }> {
    return apiFetch<{ id: string }>("/bancos/conciliacion/partidas", { method: "POST", json: input });
  },
  anularPartida(id: string): Promise<void> {
    return apiFetch<void>(`/bancos/conciliacion/partidas/${id}`, { method: "DELETE" });
  },
  firmarActa(cuentaId: string, periodo: string): Promise<void> {
    return apiFetch<void>("/bancos/conciliacion/firmar", {
      method: "POST",
      json: { cuenta_id: cuentaId, periodo },
    });
  },
  /**
   * Barre los movimientos que traen el código interno de CxP y empareja cada uno con su factura.
   *
   * Corre solo al confirmar una importación; esto lo REPITE sobre lo ya cargado. Hace falta porque
   * durante mucho tiempo el barrido automático no enganchaba nada (buscaba el código con guion y el
   * banco lo devuelve sin él), así que todo lo pagado hasta hoy quedó sin enlazar.
   */
  conciliarCxP(): Promise<ReporteConciliacionCxP> {
    return apiFetch<ReporteConciliacionCxP>("/bancos/conciliacion-cxp", { method: "POST" });
  },

  /**
   * Enlaza A MANO un débito con su factura, para lo que el barrido por huella no puede resolver:
   * el pago salió, pero la descripción del banco no trae el código.
   *
   * NO afloja el monto ni la moneda. Si el banco debitó otra cifra, el servidor contesta 422 con
   * las dos: eso es un pago parcial o una nota de crédito, y todavía no tienen camino.
   */
  enlazarPagoAMano(movimientoId: string, documentoId: string, motivo: string) {
    return apiFetch<{ Veredicto: string; DocumentoID: string; Consecutivo: string }>(
      "/bancos/conciliacion-cxp/enlazar",
      { method: "POST", json: { movimiento_id: movimientoId, documento_id: documentoId, motivo } },
    );
  },
  /**
   * Deshace una conciliación: la factura vuelve a PAGADO y reaparece en el arqueo.
   *
   * Existe porque enlazar era un camino de ida: dos facturas del mismo proveedor por el mismo
   * monto en la misma semana es corriente, y sin esto el par equivocado quedaba cerrado para
   * siempre.
   */
  desenlazarPago(movimientoId: string, motivo: string) {
    return apiFetch<{ facturas_reabiertas: number }>("/bancos/conciliacion-cxp/desenlazar", {
      method: "POST",
      json: { movimiento_id: movimientoId, motivo },
    });
  },
};

/** Resultado del barrido de códigos internos Bancos↔CxP. */
export interface ReporteConciliacionCxP {
  /**
   * CANDIDATOS que trajo el pre-filtro: movimientos cuya descripción contiene «CXP» y que todavía
   * no estaban enlazados. No todos son pagos nuestros — ver `sin_huella`.
   */
  examinados: number;
  conciliados: number;
  /** El código calzó pero el banco debitó otra cifra: NO se concilia, es un hallazgo. */
  monto_diferente: number;
  /** Hay código pero ninguna factura pagable lo reclama (ya conciliada, anulada, de otra empresa). */
  sin_documento: number;
  /**
   * Candidatos que NO son pagos de CxP: el pre-filtro busca «CXP» a secas —el banco borra el guion
   * del código, así que uno más estricto no traería ninguno de los buenos— y eso arrastra
   * descripciones ajenas de otros bancos. No son un problema; se informan para que el total cuadre.
   */
  sin_huella: number;
  detalle: PagoConciliado[];
  /** false = CxP no está conectado. No es un error: no hay nada que barrer. */
  disponible: boolean;
}

/** Una línea del reporte del barrido. */
export interface PagoConciliado {
  movimiento_id: string;
  fecha: string;
  cuenta: string;
  huella: string;
  veredicto: "CONCILIADO" | "MONTO_DIFERENTE" | "SIN_DOCUMENTO" | "SIN_HUELLA";
  consecutivo: string;
  proveedor: string;
  monto_banco: string;
  monto_esperado: string;
  /** El movimiento además quedó clasificado con el gasto de la factura. */
  clasificado: boolean;
}

// --- Diccionario del catálogo ---

export interface AccionDiccionario {
  linea: number;
  concepto: string;
  clasificacion: string;
  crear_concepto: boolean;
  crear_clasificacion: boolean;
  crear_regla: boolean;
  palabras: string;
  aplica_a: string;
  /** Vacío = la fila se puede aplicar; con texto = se omite y dice por qué. */
  problema: string;
}

export interface AccionDiccionarioNaturaleza {
  /** El concepto no tenía naturaleza declarada y esta fila la declara. */
  declarar_naturaleza: boolean;
  naturaleza: string;
  /** La fila trae otra naturaleza que la ya declarada: se avisa, no se cambia. */
  aviso_naturaleza: string;
}

export interface PlanDiccionario {
  filas: number;
  acciones: AccionDiccionario[];
  conceptos_nuevos: number;
  clasificaciones_nuevas: number;
  reglas_nuevas: number;
  /** Conceptos cuya naturaleza NADIE había declarado y el archivo declara. */
  naturalezas_declaradas: number;
  /** Filas cuya naturaleza discrepa de la ya declarada: se avisan y NO se cambian. */
  naturalezas_en_conflicto: number;
  sin_cambios: number;
  omitidas: number;
  /** Movimientos que las reglas creadas dejaron clasificados (solo al aplicar). */
  clasificados: number;
  /** false = fue una previsualización. */
  aplicado: boolean;
}

// --- Patrones sin clasificar ---

/** Por qué un grupo no trae palabra clave propuesta. */
export type MotivoPatron = "" | "SOLO_REFERENCIAS" | "SIN_PALABRA_SEGURA";

export interface PatronSugerido {
  /** Palabra clave propuesta. Vacía cuando no hay una segura (ver `motivo`). */
  patron: string;
  motivo: MotivoPatron;
  /** El otro candidato (más corto o más específico), por si se prefiere. */
  alterna: string;
  aplica_a: AplicaA;
  movimientos: number;
  creditos: number;
  debitos: number;
  monto: string;
  ejemplos: string[];
  /** El patrón arrastra un año: dejaría de calzar cuando cambie. */
  aviso_anio: boolean;
  /** Movimientos de la empresa que contienen el patrón (los ya clasificados incluidos). */
  alcance: number;
  /** De esos, cuántos son de otra forma. Cero es lo esperado. */
  ajenos: number;
}

// --- Tesorería (Tanda 1) ---

/** Veredicto del cuadre de un saldo capturado contra los movimientos cargados. */
export type Cuadre = "CUADRA" | "DIFIERE" | "SIN_CAPTURA" | "SIN_ANTERIOR";

/** Antigüedad de la carga de estados de cuenta de una cuenta. */
export type EstadoCarga = "AL_DIA" | "ATRASADA" | "REZAGADA" | "SIN_CARGA";

export interface SaldoDelDia {
  cuenta_id: string;
  alias: string;
  banco: string;
  moneda: string;
  saldo_anterior: string;
  fecha_anterior: string;
  entradas_dia: string;
  salidas_dia: string;
  saldo_esperado: string;
  saldo: string;
  nota: string;
  capturado_en: string;
  congelado: boolean;
  revisado_en: string;
  diferencia: string;
  cuadre: Cuadre;
  ultimo_movimiento: string;
  dias_sin_cargar: number;
}

export interface TotalMoneda {
  moneda: string;
  monto: string;
  cuentas: number;
  capturadas: number;
}

export interface TotalBanco {
  banco: string;
  monto_crc: string;
  monto_usd: string;
  cuentas: number;
  sin_capturar: number;
}

export interface PuntoSaldo {
  fecha: string;
  monto_crc: string;
  capturadas: number;
  es_hoy: boolean;
}

export interface Tesoreria {
  fecha: string;
  hoy: string;
  saldos: SaldoDelDia[];
  totales: TotalMoneda[];
  bancos: TotalBanco[];
  serie: PuntoSaldo[];
  cuentas: number;
  sin_capturar: number;
  no_cuadran: number;
  atrasadas: number;
  rezagadas: number;
  congeladas: number;
  dia_revisado: boolean;
}

export interface SaldoInput {
  cuenta_id: string;
  saldo: string;
  nota?: string;
}

export interface CargaCuenta {
  cuenta_id: string;
  alias: string;
  banco: string;
  moneda: string;
  movimientos: number;
  ultimo_movimiento: string;
  dias_sin_cargar: number;
  estado: EstadoCarga;
}

// --- Conciliación bancaria mensual ---

/** Tipos de partida en tránsito. El signo lo fija el tipo, salvo OTRA. */
export type TipoPartida =
  | "DEPOSITO_NO_ACREDITADO"
  | "TRANSFERENCIA_NO_PRESENTADA"
  | "CARGO_BANCO_NO_REGISTRADO"
  | "ABONO_BANCO_NO_REGISTRADO"
  | "OTRA";

export interface PartidaConciliacion {
  id: string;
  cuenta_id: string;
  tipo: TipoPartida;
  descripcion: string;
  monto: string;
  signo: number;
  registrado_en: string;
  registrado_por: string;
}

export interface PartidaInput {
  cuenta_id: string;
  periodo: string;
  tipo: TipoPartida;
  descripcion: string;
  monto: string;
  /** Solo se usa (y se exige) cuando el tipo es OTRA. */
  signo?: number;
}

export interface ActaConciliacion {
  cuenta_id: string;
  alias: string;
  banco: string;
  moneda: string;
  anio: number;
  mes: number;
  saldo_banco: string;
  fecha_banco: string;
  saldo_libros: string;
  saldo_inicial: string;
  fecha_inicial: string;
  entradas_mes: string;
  salidas_mes: string;
  ajuste_partidas: string;
  partidas: PartidaConciliacion[];
  diferencia_sin_explicar: string;
  cuadra: boolean;
  firmado_en: string;
  firmado_por: string;
  impedimento: "" | "SIN_SALDO_BANCO" | "SIN_SALDO_INICIAL";
}

export interface Conciliacion {
  anio: number;
  mes: number;
  periodo: string;
  cerrado: boolean;
  actas: ActaConciliacion[];
  cuentas: number;
  firmadas: number;
  cuadran: number;
  con_diferencia: number;
  incompletas: number;
  puede_cerrar: boolean;
}

// ── Presupuesto de INGRESO (mig 0116) ───────────────────────────────────────────────────────
//
// La otra mitad de la meta. Sin ella se controla cuánto se gasta sin saber contra qué: no hay
// resultado presupuestado, ni margen, ni EBITDA presupuestado.

/** Una meta cargada. `clasificacion_id` vacío = el TOTAL del mes. */
export interface MetaIngreso {
  periodo: string;
  monto: string;
  nota: string;
  clasificacion_id: string;
  clasificacion: string;
  concepto: string;
}

/** Estado del cumplimiento. NO son los del gasto: acá pasarse es la buena noticia. */
export type EstadoIngreso = "SIN_META" | "CUMPLIDO" | "EN_CAMINO" | "CORTO";

/** Una línea del control: meta contra real. */
export interface FilaIngreso {
  clasificacion_id: string;
  clasificacion: string;
  concepto: string;
  meta: string;
  real: string;
  movs: number;
  /** real − meta. POSITIVO ES BUENO acá, al revés del gasto. */
  diferencia: string;
  cumplido_pct: string;
  estado: EstadoIngreso;
}

/** El cruce completo del rango. */
export interface ControlIngreso {
  desde: string;
  hasta: string;
  meta_total: string;
  meses_con_meta: number;
  real_total: string;
  diferencia: string;
  cumplido_pct: string;
  estado: EstadoIngreso;
  lineas: FilaIngreso[];
  suma_de_lineas: string;
  sin_repartir: string;
  lineas_sin_meta: number;
  aviso?: string;
}

/**
 * La marca de una empresa: su color y su logotipo (mig 0126).
 *
 * Antes el color salía de leer el NOMBRE de la empresa en el frontend —tres colores escritos a
 * mano para tres empresas conocidas— y el logotipo era un SVG en código, el mismo para todas.
 */
export interface MarcaDeEmpresa {
  empresa_id: string;
  empresa: string;
  /** «#RRGGBB». Vacío = sin marca propia: se usa el verde del grupo. */
  color_marca: string;
  tiene_logo: boolean;
  logo_nombre?: string;
  logo_tipo?: string;
  /**
   * Marca de tiempo de la última edición. Va en la URL del logotipo para romper la caché del
   * navegador: sin esto, cambiar el logo no se vería hasta vaciarla a mano.
   */
  actualizada_en?: string;
}

/**
 * Qué meses tiene cargados la empresa, para que los selectores dejen de inventarlos.
 *
 * `con_movimiento` puede tener huecos, y el hueco es información: ese mes no se cargó. No se
 * rellena, porque ofrecer un mes vacío en Exportar da un Excel vacío.
 */
export interface PeriodosDeLaEmpresa {
  con_movimiento: string[];
  /** Extremos. Vacíos si la empresa no tiene nada cargado todavía. */
  primero: string;
  ultimo: string;
}

/**
 * Un mes del área: su presupuesto contra su gasto, comparables entre sí.
 *
 * ESTO ES LO QUE ARREGLA EL NÚMERO. El agregado del rango dividía el gasto de todos los meses
 * entre el presupuesto de los pocos que lo tenían cargado: con 3 meses de ₡1 M y 9 meses de
 * gasto, salía «658 %, se pasó». Mes contra su propio mes, se ve que se pasó en julio y agosto y
 * que SE CORRIGIÓ en setiembre.
 */
export interface MesDeMiArea {
  periodo: string;
  /** Vacío = no se cargó presupuesto para ese mes. Distinto de cero. */
  presupuesto: string;
  gasto: string;
  movs: number;
  /** Vacíos sin presupuesto: un porcentaje sin denominador no significa nada. */
  disponible: string;
  consumido_pct: string;
  estado: EstadoControl;
  /** El mes corriente va a medias y no se juzga como uno cerrado. */
  en_curso: boolean;
  /**
   * Mes CERRADO cargado pero sin clasificar del todo: lo que no tiene partida no tiene
   * departamento, así que su gasto sale por debajo del real y el consumido se ve bajo.
   */
  a_medias?: boolean;
  /** Solo en el mes en curso y con presupuesto: a dónde llega al ritmo de hoy. */
  proyectado?: string;
  estado_proyectado?: EstadoControl;
}

/** Mi área mes a mes, con el único total que se puede comparar. */
export interface MiPresupuestoMensual {
  departamento_id: string;
  departamento: string;
  desde: string;
  hasta: string;
  meses: MesDeMiArea[];
  /** El total compara SOLO los meses con presupuesto cargado. */
  meses_comparables: number;
  presupuesto_comparable: string;
  gasto_comparable: string;
  consumido_pct: string;
  estado: EstadoControl;
  /** Lo que queda fuera del total, para que no desaparezca. */
  meses_sin_presupuesto: number;
  gasto_sin_presupuesto: string;
  /** Los meses cerrados a medio clasificar, NOMBRADOS. «Comparables» acá es «con presupuesto». */
  meses_a_medias?: string[];
  aviso?: string;
  /** Va aparte: `aviso` dice qué MIRA el total; este, que falta dato. */
  aviso_clasificacion?: string;

  /**
   * El rango de días que se aplicó, si se pidió uno. Presente = los meses traen SOLO esos días y
   * vienen SIN presupuesto: es lo que le dice a la pantalla qué columnas esconder.
   */
  ventana?: VentanaDeDias;
  /** Todo lo gastado en el rango (con la ventana aplicada, si la hay). */
  total: string;
}

/** El rango de días aplicado, tal como lo devuelve el servidor. */
export interface VentanaDeDias {
  desde: number;
  hasta: number;
}

/** Un mes de las partidas de la persona: su meta contra lo que entró. */
export interface MesDeMiIngreso {
  periodo: string;
  meta: string;
  real: string;
  movs: number;
  /** real − meta. POSITIVO ES BUENO. */
  diferencia: string;
  cumplido_pct: string;
  estado: EstadoIngreso;
  en_curso: boolean;
  /** Mes cerrado a medio clasificar: lo que entró sale por debajo y el cumplido se ve corto. */
  a_medias?: boolean;
  proyectado?: string;
  estado_proyectado?: EstadoIngreso;
}

/** Mis partidas de ingreso mes a mes. */
export interface MiIngresoMensual {
  desde: string;
  hasta: string;
  meses: MesDeMiIngreso[];
  meses_comparables: number;
  meta_comparable: string;
  real_comparable: string;
  cumplido_pct: string;
  estado: EstadoIngreso;
  meses_sin_meta: number;
  real_sin_meta: string;
  /** Los meses cerrados a medio clasificar, nombrados. «Comparables» acá es «con meta». */
  meses_a_medias?: string[];
  aviso?: string;
  aviso_clasificacion?: string;

  /** El rango de días aplicado, si se pidió uno. Presente = los meses vienen SIN meta. */
  ventana?: VentanaDeDias;
  /** Todo lo que entró en el rango (con la ventana aplicada, si la hay). */
  total: string;
}

/** El mes a mes de las partidas de la persona. Reusa el cálculo de Análisis y tendencias. */
export interface MiIngresoSerie {
  desde: string;
  hasta: string;
  partidas: TendenciaPartida[];
}

/** Un área que se le asigna a una persona. Sin rol se guarda como TITULAR. */
export interface AreaAsignada {
  departamento_id: string;
  rol: "TITULAR" | "SUPLENTE";
}

/**
 * «Qué ve» una persona, en un solo lugar.
 *
 * El permiso dice qué PANTALLA abre; esto dice qué DATOS alcanza. Por eso vienen los dos
 * permisos: asignar el alcance y olvidar el permiso deja a alguien mirando un 403 sin saber por
 * qué, y es el error que se comete la primera vez.
 */
export interface AlcanceDelUsuario {
  usuario_id: string;
  nombre: string;
  email: string;
  /** Gobierna «Mi presupuesto» Y la validación de facturas del área en CxP. */
  areas: AreaDelUsuario[];
  /** Gobierna «Mi ingreso». Solo partidas de naturaleza INGRESO. */
  partidas: PartidaDelUsuario[];
  puede_ver_presupuesto: boolean;
  puede_ver_ingreso: boolean;
}

/** Una partida de ingreso asignada a la persona (mig 0125). */
export interface PartidaDelUsuario {
  clasificacion_id: string;
  clasificacion: string;
  concepto: string;
}

/**
 * «Mi presupuesto», mitad de INGRESO: lo que entró en MIS partidas.
 *
 * El eje es la partida y no el departamento porque las partidas de ingreso son canales de cobro
 * —Datáfonos, Depósito de Clientes, Cobrador Limón—, no áreas, y ninguna tiene departamento.
 *
 * Los totales son de SUS partidas y el ingreso sin clasificar NO viaja: es justo el que alguien
 * busca cuando espera un depósito.
 */
export interface MiIngreso {
  desde: string;
  hasta: string;
  /** Van siempre, aunque la partida no haya facturado: «no aparece» ≠ «no facturó». */
  partidas: PartidaDelUsuario[];
  lineas: FilaIngreso[];
  meta_total: string;
  real_total: string;
  /** real − meta. POSITIVO ES BUENO, al revés del gasto. */
  diferencia: string;
  sin_meta: number;
  aviso?: string;
}

/** Las dos mitades de la meta contra las dos de lo real. */
export interface ResultadoPresupuestado {
  desde: string;
  hasta: string;
  ingreso_meta: string;
  ingreso_real: string;
  gasto_meta: string;
  gasto_real: string;
  resultado_meta: string;
  resultado_real: string;
  /** real − meta. Positivo: se cerró mejor de lo planeado. */
  desvio: string;
  /** Hay meta de los DOS lados. Sin eso el resultado presupuestado no existe. */
  completo: boolean;
  aviso?: string;
}

/** Lo que se propone desde el histórico, con el rango que se miró. */
export interface PropuestaDeMeta {
  items: FilaIngreso[];
  desde_base: string;
  hasta_base: string;
  aviso?: string;
}

/** Sobre qué se construye la meta. «promedio» es el default. */
export type BaseDeMeta = "promedio" | "mediana" | "minimo" | "anio_anterior";

/** Una línea de ingreso con sus tres bases y la meta que sale de la elegida. */
export interface LineaPropuesta {
  clasificacion_id: string;
  clasificacion: string;
  concepto: string;
  /** La base elegida por el ajuste: es lo que se propone guardar. */
  meta: string;
  /** Todo lo que entró por esta línea en el rango mirado. */
  real: string;
  /** Las tres van siempre, para poder cambiar de base sin volver a preguntar. */
  promedio: string;
  mediana: string;
  minimo: string;
  /** Sobre cuántos meses comparables se calcularon. */
  meses: number;
  /** En cuántos de ellos esta línea cobró. La diferencia es lo que hace que un promedio
   *  mensual signifique algo o no. */
  meses_con_ingreso: number;
  recurrencia: string;
  confiable: boolean;
}

/**
 * La propuesta construida desde el histórico cargado.
 *
 * `meses_comparables` NO es el largo del rango: un mes a medio clasificar no sirve de base y queda
 * afuera. Es el número que dice si la cifra se puede creer.
 */
export interface PropuestaPorBase {
  base: BaseDeMeta;
  desde: string;
  hasta: string;
  meses_comparables: number;
  meses_descartados: number;
  items: LineaPropuesta[];
  /** La suma de las metas propuestas: lo que se carga como meta del mes sin desglosar. */
  total: string;
  aviso?: string;
}

export const presupuestoIngresoApi = {
  metas: (desde: string, hasta: string) =>
    apiFetch<{ items: MetaIngreso[] }>("/bancos/presupuesto-ingreso", { query: { desde, hasta } }),
  guardar: (m: { periodo: string; monto: string; nota?: string; clasificacion_id?: string }) =>
    apiFetch<void>("/bancos/presupuesto-ingreso", { method: "PUT", json: m }),
  borrar: (periodo: string, clasificacionId?: string) =>
    apiFetch<void>("/bancos/presupuesto-ingreso", {
      method: "DELETE",
      query: { periodo, clasificacion_id: clasificacionId },
    }),
  control: (desde: string, hasta: string) =>
    apiFetch<ControlIngreso>("/bancos/control-ingreso", { query: { desde, hasta } }),
  resultado: (desde: string, hasta: string) =>
    apiFetch<ResultadoPresupuestado>("/bancos/resultado-presupuestado", { query: { desde, hasta } }),
  /** La propuesta original: el mismo mes del año anterior. Solo sirve donde hay un año cargado. */
  propuesta: (desde: string, hasta: string, ajustePct: string) =>
    apiFetch<PropuestaDeMeta>("/bancos/presupuesto-ingreso/propuesta", {
      query: { desde, hasta, ajuste_pct: ajustePct, base: "anio_anterior" },
    }),
  /**
   * La propuesta desde el histórico CARGADO, con la base elegida.
   *
   * Funciona desde el primer mes, que es lo que la de «año anterior» no puede: dos de las tres
   * empresas no tienen año anterior y por eso había cero metas cargadas.
   */
  propuestaPorBase: (desde: string, hasta: string, base: BaseDeMeta, ajustePct: string) =>
    apiFetch<PropuestaPorBase>("/bancos/presupuesto-ingreso/propuesta", {
      query: { desde, hasta, base, ajuste_pct: ajustePct },
    }),
};

// ── Outlook del año (la tercera columna) ────────────────────────────────────────────────────

/** Un mes del año: lo que pasó, lo que se presupuestó, y si ya cerró. */
export interface MesDelAnio {
  periodo: string;
  ingreso_real: string;
  gasto_real: string;
  ingreso_meta: string;
  gasto_meta: string;
  estado: "CERRADO" | "EN_CURSO" | "FUTURO";
  /** Solo en el mes EN CURSO: lo que daría el mes completo a paridad de día. */
  ingreso_proyectado?: string;
  gasto_proyectado?: string;
}

/** Una forma de completar el año. */
export interface EscenarioOutlook {
  nombre: "PLAN" | "RITMO";
  ingreso: string;
  gasto: string;
  resultado: string;
  /** De dónde salió lo proyectado, para que el número se pueda discutir. */
  base: string;
  calculable: boolean;
  aviso?: string;
}

/** El año entero: lo que pasó, lo presupuestado y cómo cierra. */
export interface OutlookAnual {
  anio: number;
  /** Nombre del área o la gerencia que se está mirando; ausente = toda la empresa. */
  ambito?: string;
  /**
   * El ingreso de esta respuesta NO EXISTE, no vale cero: el presupuesto de ingreso no tiene
   * departamento y ningún movimiento de ingreso trae área.
   */
  solo_gasto: boolean;
  meses: MesDelAnio[];
  ingreso_ytd: string;
  gasto_ytd: string;
  resultado_ytd: string;
  ingreso_presupuesto: string;
  gasto_presupuesto: string;
  resultado_presupuesto: string;
  plan: EscenarioOutlook;
  ritmo: EscenarioOutlook;
  meses_cerrados: number;
  /** Cerraron sin un solo movimiento: no promedian en el ritmo y se avisan (suele faltar el estado de cuenta). */
  meses_cerrados_sin_datos: number;
  /**
   * Cerraron CON movimiento pero a medio clasificar: sí promedian en el ritmo, con su ingreso y su
   * gasto medidos por debajo. A diferencia del mes vacío no se ve que falte nada, por eso van
   * nombrados en `avisos`.
   */
  meses_cerrados_a_medias?: string[];
  meses_futuros: number;
  mes_en_curso: string;
  avance_del_mes: string;
  avisos: string[];
}

/** Recorte del outlook a un pedazo de la empresa. Vacío = toda la empresa. */
export interface AmbitoOutlook {
  departamentoId?: string;
  gerenciaId?: string;
}

/** Trae el cierre proyectado del año, opcionalmente recortado a un área o una gerencia. */
export function getOutlook(anio: number, amb: AmbitoOutlook = {}): Promise<OutlookAnual> {
  return apiFetch<OutlookAnual>("/bancos/outlook", {
    query: { anio, departamento_id: amb.departamentoId ?? "", gerencia_id: amb.gerenciaId ?? "" },
  });
}
