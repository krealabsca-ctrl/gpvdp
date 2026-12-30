/**
 * Cliente tipado del módulo CxP (Fase 2 — Cuentas por Pagar).
 *
 * Igual que `bancos.ts`: Node no está en el host, así que los tipos se mirrorean
 * A MANO desde `docs/openapi-cxp.yaml` (fuente de verdad) y las funciones usan
 * `apiFetch` (Bearer scopeado a la empresa activa + 401/refresh + ApiError).
 *
 * Montos: el backend los envía como STRING decimal (nunca float). Se conservan
 * como string; el formateo vive en lib/format.ts.
 */

import { apiFetch } from "@/api/client";
import type { Moneda } from "@/lib/format";
// El catálogo de gasto es el MISMO de Bancos, con dos puertas: se reusan sus tipos a propósito,
// para que la forma del rubro no pueda divergir entre la puerta de Bancos y la de Contabilidad.
import type { ClasificacionCatalogo, ConceptoCatalogo } from "@/api/bancos";

// ---------------------------------------------------------------------------
// Tipos (mirror de components.schemas del OpenAPI CxP)
// ---------------------------------------------------------------------------

export type TipoIdentificacion = "FISICA" | "JURIDICA" | "DIMEX" | "NITE";

export type EstadoDocumento =
  | "RECIBIDO"
  | "REVISADO"
  | "VALIDADO_DEPTO"
  | "APROBADO"
  | "PROGRAMADO"
  | "PAGADO"
  | "CONCILIADO"
  // Terminales del ciclo de revisión (fuera del flujo de pago)
  | "DENEGADO"
  | "ANULADO"
  | "LIQUIDADA"
  | "REBOTADA";

/**
 * NOTA_CREDITO (mig 0106) es el documento que RESTA: lo emite el proveedor para rebajar lo que le
 * debemos. Vive acá y no en una tabla aparte porque llega con su clave de Hacienda, igual que una
 * factura, y así hereda el anti-duplicado por clave.
 */
export type TipoFactura = "CXP" | "ANTICIPO" | "VIATICOS" | "REINTEGRO" | "INTERNO" | "NOTA_CREDITO";

export interface Proveedor {
  id: string;
  nombre: string;
  tipo_identificacion: string;
  identificacion: string;
  email: string;
  telefono: string;
  iban: string;
  retencion_renta_pct: string;
  exento_iva: boolean;
  activo: boolean;
  /** Condiciones de crédito: CONTADO o CREDITO + plazo en días. */
  condicion_pago: "CONTADO" | "CREDITO";
  plazo_credito_dias: number;
  /** De dónde sale el vencimiento de sus facturas: «XML» (el comprobante) o «PROVEEDOR» (este plazo). */
  convenio_manda: "XML" | "PROVEEDOR";
  /** Gasto predeterminado (memoria AUTO): sus facturas nacen pre-clasificadas con esto. */
  gasto_concepto_id: string;
  gasto_clasificacion_id: string;
  gasto_subclasificacion_id: string;
  /** Departamento: área de la empresa que ordena el gasto (segmento adicional al gasto). */
  departamento: string;
  /**
   * Sus facturas son «de Contabilidad»: no requieren validación de área. Es la marca que captura
   * el «siempre» —se pone una vez y las facturas siguientes nacen así—, y es retroactiva sobre las
   * que todavía no se aprobaron, que son justamente las que quedaban trancadas.
   */
  es_contabilidad: boolean;
}

export interface ProveedorInput {
  nombre: string;
  tipo_identificacion?: string;
  identificacion?: string;
  email?: string;
  telefono?: string;
  iban?: string;
  retencion_renta_pct?: string;
  exento_iva?: boolean;
  condicion_pago?: string;
  plazo_credito_dias?: number;
  convenio_manda?: "XML" | "PROVEEDOR";
  gasto_concepto_id?: string;
  gasto_clasificacion_id?: string;
  gasto_subclasificacion_id?: string;
  departamento?: string;
}

/** Departamento (centro de costo) de la empresa — catálogo administrable. */
// --- El cronograma de pago (mig 0122) ---

/** Un proveedor con lo que se le va a pagar, y de qué cuenta sale. */
export interface LineaCronograma {
  proveedor_id: string;
  proveedor: string;
  moneda: string;
  monto: string;
  /** El monto llevado a colones con el tipo de cambio del cuadro. */
  monto_colonizado: string;
  cuenta: string;
  banco: string;
  /** Sale de una cuenta marcada como reserva: no es flujo normal. */
  es_reserva: boolean;
  /** Se paga igual, pero no entra en el cronograma que se comunica. */
  por_fuera: boolean;
}

/**
 * Las cuatro restas, en el orden en que las lee quien recibe el cuadro.
 *
 * Son el documento: lo que se comunica es el último número, y cada escalón cuadra con el anterior.
 * Van como texto porque es dinero.
 */
export interface TotalesCronograma {
  total_colones: string;
  total_dolares: string;
  dolares_colonizados: string;
  total_colonizado: string;
  reserva: string;
  flujo_normal: string;
  por_fuera: string;
  cronograma_total: string;
  cronograma_en_colones: string;
  tipo_cambio: string;
}

export interface Cronograma {
  lote_id: string;
  lote_numero: number;
  fecha_corte: string;
  lineas: LineaCronograma[];
  totales: TotalesCronograma;
  /** Cuántas líneas no tienen cuenta asignada. Van al flujo normal, y conviene decirlo. */
  sin_cuenta: number;
}

// --- El papel de respaldo del pago (mig 0117 + firmas) ---

/** Una línea del cuadro: un proveedor en una moneda. */
export interface FilaAvisoCorte {
  proveedor_id: string;
  proveedor: string;
  identificacion: string;
  moneda: string;
  /** Se propone del catálogo y se puede corregir. Vacío si el proveedor mezcla rubros. */
  concepto: string;
  /** Los consecutivos de las facturas, o lo que alguien haya escrito. */
  documentos: string;
  monto: string;
  cuenta: string;
  /** Si alguien corrigió el texto de esta fila. */
  editado: boolean;
  /** Cuántas transferencias cubre la fila (en el corte por factura puede ser más de una). */
  transferencias: number;
  /** El banco rechazaría esta línea: hay que arreglarlo ANTES de mandar el papel. */
  sin_cuenta: boolean;
}

export interface AvisoDeMonedaCorte {
  moneda: string;
  filas: FilaAvisoCorte[];
  /** La suma EN SU MONEDA. No hay total general: sumar colones con dólares no significa nada. */
  total: string;
  transferencias: number;
  sin_cuenta: number;
}

/**
 * Quién hizo cada paso del corte, según lo que registró el sistema.
 *
 * `nombre` vacío = ese paso NO se hizo en el sistema, y se muestra en blanco. Es la diferencia con
 * el Excel que este papel reemplaza, donde los cuatro nombres se tecleaban.
 */
export interface FirmaCorte {
  rol: string;
  nombre: string;
  fecha: string;
}

export interface AvisoDeCorte {
  lote_id: string;
  lote_numero: number;
  fecha_corte: string;
  monedas: AvisoDeMonedaCorte[];
  /** Las cuatro, siempre y en orden, aunque alguna esté vacía. */
  firmas: FirmaCorte[];
  /** Cuándo salió el dinero. Vacía mientras el corte no se cierre. */
  fecha_pago: string;
}

// --- Catálogo de prioridades de pago (mig 0121) ---

/** El tono de la insignia, de la paleta del sistema. No es un color libre: así sigue el tema. */
export type TonoPrioridad = "neutral" | "accent" | "positivo" | "negativo" | "pendiente";

/**
 * Una prioridad de pago del catálogo de la empresa.
 *
 * `orden` y `urgente` son cosas distintas a propósito: el primero manda en cómo se ordenan las
 * listas, el segundo en si cuenta como «se paga sí o sí». Derivar la segunda de la primera haría
 * que crear una prioridad nueva por encima dejara de contar la anterior en silencio.
 */
export interface Prioridad {
  id: string;
  /** Lo que queda escrito en la factura. Va en mayúsculas. */
  codigo: string;
  nombre: string;
  /** Mayor = más arriba en las listas. */
  orden: number;
  /** Cuenta en el tablero, el filtro de urgentes y la premarca del corte. */
  urgente: boolean;
  tono: TonoPrioridad;
  activa: boolean;
  /** En cuántas facturas está puesta. Si es > 0 no se puede eliminar, solo desactivar. */
  en_uso: number;
}

export interface PrioridadInput {
  codigo: string;
  nombre: string;
  orden: number;
  urgente: boolean;
  tono: TonoPrioridad;
  activa: boolean;
}

export interface Departamento {
  id: string;
  nombre: string;
  codigo: string;
  centro_costo: string;
  activo: boolean;
}

export interface DepartamentoInput {
  nombre: string;
  codigo?: string;
  centro_costo?: string;
}

/** Validador (titular/suplente) de un departamento. */
export interface Validador {
  usuario_id: string;
  nombre: string;
  email: string;
  rol: "TITULAR" | "SUPLENTE";
}

/** Usuario que opera la empresa (para el selector de validadores). */
export interface UsuarioRef {
  id: string;
  nombre: string;
  email: string;
}

/** Filtros del listado de proveedores (todos opcionales; vacío = sin filtrar). */
export interface FiltrosProveedores {
  q?: string;
  estado?: "activo" | "inactivo";
  iva?: "grava" | "exento";
  condicion?: "CONTADO" | "CREDITO";
  retencion?: "con" | "sin";
  iban?: "con" | "sin";
  gasto?: "con" | "sin";
  departamento?: string;
}

export interface ListaProveedores {
  items: Proveedor[];
  total: number;
  page: number;
  page_size: number;
}

export interface Documento {
  id: string;
  proveedor_id: string;
  /** Correo de la ficha del proveedor. Precarga el «Para» del reenvío; vacío en 643 de 649. */
  proveedor_email: string;
  /** Teléfono de la ficha. Precarga el número del envío por WhatsApp; vacío en los 649 de hoy. */
  proveedor_telefono: string;
  /**
   * CUÁNDO se pagó de verdad (aaaa-mm-dd), leído del evento de pago.
   *
   * Distinto de `fecha_pago_programada`, que es cuándo se PENSABA pagar: una factura programada
   * para el 15 se paga el 22, y esa diferencia es justo lo que se audita. Vacío = todavía no se
   * pagó, o se pagó antes de que hubiera bitácora (carga histórica).
   */
  pagado_en: string;
  proveedor: string;
  clave: string;
  consecutivo: string;
  tipo: TipoFactura;
  fecha_emision: string;
  moneda: Moneda;
  subtotal: string;
  iva: string;
  retencion: string;
  total: string;
  total_crc: string;
  estado: EstadoDocumento;
  fecha_pago_programada: string | null;
  fecha_vencimiento: string | null;
  huella: string;
  descripcion: string;
  concepto_id: string;
  concepto: string;
  clasificacion_id: string;
  clasificacion: string;
  subclasificacion_id: string;
  subclasificacion: string;
  lote_id: string;
  lote_numero: string;
  tiene_comprobante: boolean;
  /** La factura del PROVEEDOR está adjunta: la otra mitad del expediente (mig 0103). */
  tiene_factura: boolean;
  comprobante_enviado_en: string | null;
  /** La clasificación vino de la memoria del proveedor (pendiente de confirmar). */
  clasif_auto: boolean;
  /**
   * Prioridad interna de pago: el CÓDIGO del catálogo de la empresa, o "" si nadie la priorizó.
   *
   * Es `string` y no una lista cerrada desde la mig 0121: los códigos los crea el usuario, así que
   * enumerarlos acá volvería a necesitar un despliegue para agregar uno. Cómo se ve cada código
   * —nombre y color— lo dice el catálogo (`usePrioridades`).
   */
  prioridad: string;
  /** Motivo registrado al denegar/anular/liquidar/rebotar. */
  nota_revision: string;
  /** Validación por departamento (control operativo de área). */
  departamento_id: string;
  departamento: string;
  validado_depto_por: string;
  /** Nombre (o correo) de quien validó el área — para mostrar "validó X" en fases posteriores. */
  validado_depto_por_nombre: string;
  validado_depto_en: string | null;
  validacion_respaldo: string;
  /** Anticipos: suma aplicada (CRC) y neto a pagar/aprobar (total_crc − aplicados). */
  anticipos_aplicados: string;
  neto_crc: string;
  /** El proveedor tiene algún anticipo con saldo disponible (para marcar la fila en la Bandeja). */
  proveedor_anticipo_disponible: boolean;
  /**
   * Factura «de Contabilidad»: no requiere validación de área (honorarios contables, timbres,
   * comisiones bancarias, Hacienda, auditoría). `contabilidad_origen` dice DE DÓNDE sale la marca
   * —"" (no lo es), "FACTURA", "PROVEEDOR", "CLASIFICACION", "CONCEPTO"— y `es_contabilidad` se
   * deriva de él en el servidor, no se calcula aparte.
   */
  contabilidad_origen: OrigenContabilidad;
  es_contabilidad: boolean;
  /** Motivo escrito al marcarla a mano (obligatorio en ese caso). */
  contabilidad_motivo: string;
  /**
   * Validación por riesgo: la factura solo espera la conformidad del área si disparó un criterio
   * (monto, proveedor esporádico o desvío contra su propio histórico). El veredicto se CONGELA al
   * revisar —mover un umbral hoy no reabre lo que ya pasó—, por eso viaja en el documento y no se
   * recalcula en pantalla. `null` = documento anterior a la regla, todavía sin evaluar.
   */
  requiere_validacion: boolean | null;
  validacion_motivo: MotivoValidacion;
  /**
   * Bloqueada para pago: NO puede entrar a un lote ni al archivo del banco, aunque su estado sea
   * APROBADO. Lo usa el corte para no ofrecer lo que después va a rechazar (un viático, por
   * ejemplo, ya se desembolsó y se archiva con «liquidar»). El servidor lo reverifica igual.
   */
  bloqueado_para_pago: boolean;
  /** Por qué está bloqueada, escrito para leerse en la fila. */
  bloqueo_motivo: string;
  /**
   * La recepción de la que salió esta factura, si entró por el buzón y conserva su XML.
   * Vacío = entró por Excel o a mano: por ese camino el XML nunca llegó al ERP, así que NO HAY
   * comprobante que mostrar. Es lo que decide si la fila ofrece «Ver factura».
   */
  recepcion_id?: string;
  /**
   * El MOVIMIENTO BANCARIO con el que esta factura se pagó, cuando la conciliación por huella los
   * enlazó. Es la otra mitad de `pago_cxp` en Bancos: con los dos, el pago se sigue de punta a
   * punta sin salir de la pantalla.
   *
   * Ausente = todavía no hay enlace. Puede ser que el estado de cuenta no se haya importado, o que
   * el monto del banco no coincidiera con el neto (eso NO concilia a propósito: es un hallazgo).
   */
  pago_banco?: PagoBancoDelDocumento;
  /**
   * Con qué se pagó, cuando la factura se cerró por FUERA del banco: caja chica, viáticos,
   * tarjeta o efectivo (mig 0102).
   *
   * Ausente = no se cerró por esa vía. Es lo único que explica por qué una LIQUIDADA no tiene
   * movimiento bancario: sin esto se ve igual que un viático archivado.
   */
  medio_pago?: MedioPagoDelDocumento;
  /**
   * El pago AGRUPADO dentro del que se fue esta factura, cuando el lote se cortó por proveedor.
   * Ausente = se paga sola, y entonces su propia huella es la que viaja al banco.
   *
   * Es lo que hace que la pantalla y la macro digan lo mismo: en un pago agrupado la huella de la
   * factura no sale en ninguna parte del estado de cuenta —lo que sale es «REM 003501 CXPR…»— y
   * mostrarla ahí mandaba a buscar un código que el banco nunca devuelve.
   */
  remesa?: RemesaDelDocumento;
}

/** El pago agrupado visto desde la fila de una de sus facturas. */
export interface RemesaDelDocumento {
  id: string;
  /** Código interno del pago agrupado («CXPR-…»), el que vuelve del banco. */
  huella: string;
  /** La mitad legible («REM 003501»), la que una persona lee y busca. */
  referencia: string;
  /** Cuántas facturas cubre la transferencia, contando esta. Siempre ≥ 1. */
  facturas: number;
}

/**
 * Los cuatro medios por los que una factura puede haberse pagado sin pasar por el banco.
 * Espejan el CHECK de la migración 0102: el servidor rechaza cualquier otro.
 */
export type MedioPagoAlterno = "CAJA_CHICA" | "VIATICOS" | "TARJETA" | "EFECTIVO";

/** Cómo se cerró una factura que no salió por el banco. */
export interface MedioPagoDelDocumento {
  medio: MedioPagoAlterno;
  /** Por qué y cuándo se pagó. Obligatorio: es la única barrera contra el doble pago. */
  motivo: string;
  /** El vale del fondo fijo, cuando se ligó uno. Opcional por decisión del Director Financiero. */
  vale_id?: string;
  vale_detalle?: string;
  vale_monto?: string;
  registrado_en: string;
  registrado_por: string;
}

/** Cómo se muestra cada medio. El servidor usa las mismas palabras en la línea de tiempo. */
export const ETIQUETA_MEDIO_PAGO: Record<MedioPagoAlterno, string> = {
  CAJA_CHICA: "caja chica",
  VIATICOS: "viáticos",
  TARJETA: "tarjeta",
  EFECTIVO: "efectivo",
};

/** El movimiento bancario que pagó una factura, con lo mínimo para reconocerlo. */
export interface PagoBancoDelDocumento {
  movimiento_id: string;
  fecha: string;
  /** Alias de la cuenta («BN Jardines Colones»), no el IBAN. */
  cuenta: string;
  banco: string;
  /** Lo que el banco debitó de verdad, que puede diferir del neto de la factura. */
  debito: string;
}

export type MotivoValidacion = "" | "MONTO" | "PROVEEDOR_NUEVO" | "DESVIO";

/** Por qué esta factura llegó a la cola del área (mismo texto que escribe la auditoría). */
export function etiquetaMotivoValidacion(motivo: MotivoValidacion): string {
  switch (motivo) {
    case "MONTO":
      return "supera el umbral de monto";
    case "PROVEEDOR_NUEVO":
      return "proveedor nuevo o esporádico";
    case "DESVIO":
      return "se aparta del histórico de este proveedor";
    default:
      return "";
  }
}

export type OrigenContabilidad = "" | "FACTURA" | "PROVEEDOR" | "CLASIFICACION" | "CONCEPTO";

/** Explica la marca en una frase (mismo texto que usa la auditoría del servidor). */
export function etiquetaOrigenContabilidad(origen: OrigenContabilidad): string {
  switch (origen) {
    case "FACTURA":
      return "marcada a mano en esta factura";
    case "PROVEEDOR":
      return "el proveedor está marcado como de Contabilidad";
    case "CLASIFICACION":
      return "la clasificación está marcada como de Contabilidad";
    case "CONCEPTO":
      return "el concepto está marcado como de Contabilidad";
    default:
      return "";
  }
}

/** Umbral configurable de la validación por riesgo. El valor viaja como texto: es un decimal. */
export interface ParametroCxP {
  clave: string;
  valor: string;
  descripcion: string;
}

/** Cuántas facturas —y cuánto dinero— trajo cada criterio de riesgo. */
export interface EfectoMotivoValidacion {
  motivo: MotivoValidacion;
  etiqueta: string;
  cantidad: number;
  monto: string;
}

/**
 * A cuánto gasto le está pidiendo confirmación la regla vigente, medido sobre las facturas YA
 * evaluadas. Es lo que convierte la pantalla de umbrales en una decisión y no en un formulario.
 */
export interface EfectoValidacion {
  total: number;
  total_monto: string;
  requieren: number;
  requieren_monto: string;
  por_motivo: EfectoMotivoValidacion[];
}

/** Una fila de la carga masiva de IBAN, con el veredicto que le puso el servidor. */
export interface FilaIBAN {
  fila: number;
  identificacion: string;
  nombre: string;
  iban: string;
  /** OK · SIN_CAMBIO · INVALIDO · NO_ENCONTRADO · DUPLICADO */
  estado: string;
  detalle: string;
  proveedor_id: string;
  /** Qué IBAN se está reemplazando: cambiar una cuenta a ciegas es lo que no se quiere. */
  iban_anterior: string;
}

export interface ResumenIBAN {
  filas: FilaIBAN[];
  a_cargar: number;
  sin_cambio: number;
  invalidos: number;
  no_hallados: number;
  duplicados: number;
}

/** Un proveedor al que todavía no se le puede transferir. */
export interface ProveedorSinIBAN {
  ID: string;
  Nombre: string;
  IBAN: string;
}

/** Una entrada marcada del catálogo o del maestro de proveedores. */
export interface MarcaContabilidad {
  id: string;
  nombre: string;
  /** Acompaña a la clasificación: el mismo nombre puede existir en dos conceptos. */
  concepto?: string;
  /**
   * Desactivar un proveedor o un rubro NO le quita la marca: la excepción sigue vigente para sus
   * facturas abiertas. Se listan igual, señalados, porque una excepción escondida no se audita.
   */
  activo: boolean;
}

/** El cuadro de lo que hoy está marcado como «de Contabilidad». */
export interface MarcasContabilidad {
  proveedores: MarcaContabilidad[];
  conceptos: MarcaContabilidad[];
  clasificaciones: MarcaContabilidad[];
}

/** Anticipo pagado del proveedor con saldo disponible (billetera). */
export interface AnticipoSaldo {
  id: string;
  consecutivo: string;
  fecha_pago: string;
  total_crc: string;
  aplicado: string;
  saldo: string;
  /** Solo en la billetera global (todos los proveedores). */
  proveedor_id?: string;
  proveedor?: string;
  /** Estado del documento anticipo: solo PAGADO/CONCILIADO son aplicables. */
  estado?: EstadoDocumento;
}

/** Fondo fijo de caja chica con su estado derivado. */
export interface FondoCajaChica {
  id: string;
  nombre: string;
  custodio_id: string;
  custodio: string;
  departamento_id: string;
  departamento: string;
  proveedor_id: string;
  proveedor: string;
  monto_asignado: string;
  umbral_pct: string;
  limite_vale: string;
  activo: boolean;
  /** Vales que aún no han sido repuestos (pendientes + en reposición sin pagar). */
  en_vales: string;
  disponible: string;
  /** Vales elegibles para una nueva reposición y su suma. */
  vales_pendientes: number;
  monto_pendiente: string;
}

export interface FondoInput {
  nombre: string;
  custodio_id?: string;
  departamento_id?: string;
  proveedor_id?: string;
  monto_asignado: string;
  umbral_pct?: string;
  limite_vale?: string;
}

/** Vale de caja chica con su estado derivado. */
export interface ValeCajaChica {
  id: string;
  fondo_id: string;
  fecha: string;
  detalle: string;
  monto_crc: string;
  concepto_id: string;
  concepto: string;
  clasificacion_id: string;
  clasificacion: string;
  /** FE = factura electrónica (deducible) · RECIBO = recibo manual (no deducible). */
  comprobante: "FE" | "RECIBO";
  registrado_por: string;
  reposicion_id: string;
  anulado: boolean;
  estado: "PENDIENTE" | "EN_REPOSICION" | "REPUESTO" | "ANULADO";
}

export interface ValeInput {
  fecha?: string;
  detalle: string;
  monto_crc: string;
  concepto_id: string;
  clasificacion_id: string;
  subclasificacion_id?: string;
  comprobante: "FE" | "RECIBO";
}

/** Anticipo aplicado (activo) a una factura. */
export interface AplicacionAnticipo {
  id: string;
  anticipo_id: string;
  anticipo_consecutivo: string;
  monto_crc: string;
  aplicado_por_nombre: string;
  aplicado_en: string;
}

/** Categoría usada históricamente con un proveedor (gastos frecuentes). */
export interface GastoFrecuente {
  concepto_id: string;
  concepto: string;
  clasificacion_id: string;
  clasificacion: string;
  subclasificacion_id: string;
  subclasificacion: string;
  usos: number;
}

/** Resumen de una fase de la Bandeja CxP. */
export interface FaseBandeja {
  /** Espejo de ResumenBandeja del backend: «val» es la validación por área. */
  fase: "rec" | "val" | "apr" | "pag" | "bco" | "pgd" | "arc";
  cantidad: number;
  monto: string;
}

/** Un débito del banco que PODRÍA ser el pago de una factura (mismo monto, fecha cercana). */
export interface MovimientoCandidato {
  movimiento_id: string;
  fecha: string;
  descripcion: string;
  monto_crc: string;
  cuenta: string;
  /** Días entre el débito y la fecha de pago. Negativo = el banco debitó antes. */
  dias_de_diferencia: number;
  /**
   * El débito calza ENTERO con el neto. Los que no, son el caso del pago parcial: el banco debitó
   * menos y la factura sigue debiendo el resto. Es un sí o un no, nunca un «parecido».
   */
  exacto: boolean;
}

/** Una factura declarada pagada que el banco nunca debitó. */
export interface FacturaSinRespaldo {
  documento_id: string;
  clave: string;
  consecutivo: string;
  proveedor: string;
  /** El código que debería venir en la descripción del débito, para buscarlo a mano. */
  huella: string;
  estado: string;
  moneda: string;
  neto_crc: string;
  fecha_pago: string;
  dias_sin_respaldo: number;
  lote_id?: string;
  lote_numero?: number;
  /** El pago salió agrupado: el código a buscar en el banco es el de la remesa, no el de la factura. */
  pagada_por_remesa: boolean;
  referencia_remesa?: string;
  candidatos: MovimientoCandidato[];
}

/** Plata que salió del banco y no está aplicada a ninguna factura ni remesa. */
export interface DebitoSinFactura {
  movimiento_id: string;
  fecha: string;
  descripcion: string;
  monto_crc: string;
  cuenta: string;
  clasificacion?: string;
}

/**
 * Un proveedor que declara «contado» en sus comprobantes, con lo necesario para decidir.
 *
 * La regla que levanta el candado pide DOS cosas: `convenio_manda = PROVEEDOR` y
 * `condicion_pago = CREDITO`. Las dos banderas vienen calculadas del servidor y no se derivan acá:
 * la regla vive en el INSERT del documento, y tenerla escrita en dos lenguajes es la forma de que
 * una de las dos se quede atrás.
 */
export interface CandidatoConvenio {
  proveedor_id: string;
  nombre: string;
  /** Lo que dice la FICHA. Si es CONTADO, marcar el convenio no levanta el candado. */
  condicion_pago: string;
  convenio_manda: string;
  /** Cuántas de sus facturas declararon contado: la medida de cuánto trabajo ahorra marcarlo. */
  facturas_contado: number;
  bloqueadas: number;
  monto_bloqueado: string;
  /** Tiene las dos condiciones: sus facturas nuevas ya no se bloquean. */
  ya_listo: boolean;
  /** Convenio marcado pero ficha en CONTADO: la regla NO se activa. */
  falta_credito: boolean;
}

export interface ResultadoConvenioMasivo {
  actualizados: number;
  /**
   * Quedaron con el convenio y la ficha en CONTADO: la regla no se les activa. Solo se llena
   * cuando se pidió NO pasarlos a crédito; si no, no queda nadie a medias.
   */
  sin_credito: string[];
  /**
   * Estaban en CONTADO y la ficha quedó en CRÉDITO para que la regla se active. Es un cambio en
   * la condición comercial del proveedor, así que se nombran en vez de contarlos.
   */
  pasados_a_credito: string[];
}

/** Un débito del banco aplicado a una factura por menos del neto (mig 0105). */
export interface PagoParcial {
  id: string;
  documento_id: string;
  movimiento_id: string;
  monto: string;
  moneda: string;
  motivo: string;
  aplicado_en: string;
  fecha: string;
  descripcion: string;
  cuenta: string;
}

/**
 * Cuánto lleva pagada una factura y cuánto le falta.
 *
 * Los tres números viajan juntos a propósito: mostrar solo el saldo no deja verificar la resta.
 */
export interface SaldoDeFactura {
  documento_id: string;
  /** Lo que se debía ANTES de los parciales. */
  neto: string;
  pagado: string;
  saldo: string;
  moneda: string;
  parciales: PagoParcial[];
}

/** Una nota de crédito del proveedor con lo que le queda sin aplicar (mig 0106). */
export interface NotaCreditoSaldo {
  id: string;
  clave: string;
  consecutivo: string;
  proveedor: string;
  proveedor_id: string;
  fecha_emision: string;
  moneda: string;
  total: string;
  aplicado: string;
  saldo: string;
}

/** Una rebaja viva de nota de crédito sobre una factura. */
export interface AplicacionNotaCredito {
  id: string;
  nota_id: string;
  factura_id: string;
  monto: string;
  consecutivo: string;
  clave: string;
  aplicado_en: string;
}

/**
 * Un grupo de facturas repetidas: mismo proveedor, mismo monto, mismo día.
 *
 * `clase` ordena la lista y dice CUÁNTA confianza hay, que no es lo mismo que cuánto dinero:
 *
 *   1 el proveedor emitió una nota de crédito por ese monto → es un hecho, no una sospecha
 *   2 sin nota, y este proveedor casi nunca repite un monto  → raro que coincida
 *   3 sin nota; repite montos a veces
 *   4 sin nota; tarifa fija: repetir es su forma normal de trabajar
 *
 * Solo la clase 1 es evidencia. Las otras tres ordenan, y la pantalla lo dice con esas palabras:
 * presentar una sospecha como un hallazgo es cómo se pierde la confianza en una alerta.
 */
export interface GrupoRepetido {
  proveedor_id: string;
  proveedor: string;
  total: string;
  moneda: string;
  fecha_emision: string;
  documentos: DocumentoRepetido[];
  clase: 1 | 2 | 3 | 4;
  nota_credito_id?: string;
  nota_credito?: string;
  /** Lo que se pagaría de más si salieran todas: el total del grupo menos una. */
  de_mas: string;
}

export interface DocumentoRepetido {
  id: string;
  consecutivo: string;
  estado: string;
  descripcion: string;
  bloqueado_para_pago: boolean;
}

/** La referencia a un grupo: la coincidencia, no sus documentos. */
export interface GrupoRef {
  proveedor_id: string;
  total: string;
  moneda: string;
  fecha_emision: string;
}

/** El arqueo de dos columnas (hallazgo 3.1 de la auditoría Bancos↔CxP). */
export interface ReporteExcepcion {
  /** Hasta qué fecha llega el estado de cuenta cargado. TODO el reporte se lee contra esto. */
  corte_banco: string;
  desde: string;
  hasta: string;
  sin_respaldo: FacturaSinRespaldo[];
  total_sin_respaldo: string;
  debitos_sin_factura: DebitoSinFactura[];
  total_debitos: string;
  /** Cuántos débitos hay DE VERDAD en el rango; la lista trae como mucho 500. */
  debitos_encontrados: number;
  /**
   * Declaradas pagadas cuya fecha el banco todavía no alcanzó. NO son excepciones: se cuentan
   * aparte para que «0 excepciones» no se lea como «todo cuadra» cuando falta cargar el banco.
   */
  aun_no_vencidas: number;
}

/** El mismo cálculo acotado a un lote: lo que se informa al cerrarlo. */
export interface RespaldoDelLote {
  lote_id: string;
  lote_numero: number;
  corte_banco: string;
  facturas: number;
  sin_respaldo: FacturaSinRespaldo[];
}

/** Lote/corte de pago. */
/** Un día de pago con lo que sale ese día. */
export interface TramoProgramado {
  fecha: string;
  dia: string;
  /** «atrasado», «esta semana», «la próxima semana», «más adelante». */
  cuando: string;
  facturas: number;
  total_crc: string;
  atrasado: boolean;
}

/** Lo vencido sin fecha de pago, agrupado por LO QUE FALTA HACERLE. */
export interface GrupoVencido {
  orden: number;
  situacion: string;
  /** La acción pendiente. Es lo que convierte el bloque en trabajo y no en un diagnóstico. */
  que_falta: string;
  estados: string[];
  facturas: number;
  total_crc: string;
}

/**
 * El calendario de pagos: las dos preguntas, contestadas por separado.
 *
 * `listo_para_pagar` va aparte del total vencido a propósito: medido en Valle de Paz, de ₡998 M
 * vencidos solo ₡3,9 M se pueden pagar hoy —el 98,6 % está en recepción sin revisar—. Mostrar un
 * solo número diría que hay ₡998 M por pagar, que no es cierto.
 */
export interface CalendarioPagos {
  hoy: string;
  programado: TramoProgramado[];
  vencido: GrupoVencido[];
  total_programado: string;
  total_vencido: string;
  listo_para_pagar: string;
}

/** Una factura que la gerencia sacó de un corte. Volvió a la bandeja, no fue denegada. */
export interface FacturaExcluida {
  documento_id: string;
  consecutivo: string;
  proveedor: string;
  monto_crc: string;
  motivo: string;
  excluido_por: string;
  excluido_en: string;
  lote_numero: number;
}

/**
 * Lo que devuelve agregar facturas a un corte: el lote ya actualizado y cuántas de las pedidas
 * entraron de verdad. Las dos cifras viajan juntas porque la diferencia ES el dato.
 */
export interface AgregadasAlLote {
  lote: LotePago;
  agregadas: number;
  pedidas: number;
}

/**
 * El corte mandado a la gerencia, y a cuántos se les avisó por correo (7-dic-2026).
 *
 * `avisados` puede ser 0 con el corte bien mandado: sale del permiso `cxp.aprobar_lote`, y si
 * ninguna cuenta activa lo tiene, no hay a quién escribirle.
 */
export interface RespuestaMandarAAprobar {
  lote: LotePago;
  avisados: number;
}

export interface LotePago {
  id: string;
  numero: number;
  fecha_corte: string;
  /** El día en que el banco DEBITÓ el corte, confirmado al cerrarlo (mig 0128). Vacía si sigue abierto. */
  fecha_pago?: string;
  estado: string;
  cantidad: number;
  total_crc: string;
  creado_en: string;
  pagadas: number;
  rebotadas: number;
  pendientes: number;
  /** El corte (mig 0104). Vacíos mientras el lote siga ABIERTO. */
  cerrado_en?: string;
  reabierto_en?: string;
  reapertura_motivo?: string;
  /**
   * La aprobación (mig 0123). El corte pasa ABIERTO → EN_APROBACION → APROBADO → CERRADO, y el
   * archivo del banco NO se puede bajar antes de APROBADO: ese es el control.
   *
   * Van con el NOMBRE de quien hizo cada paso, no solo la fecha: un corte que mueve millones y
   * dice «aprobado el viernes» sin decir por quién no sirve de respaldo.
   */
  enviado_aprobacion_en?: string;
  enviado_aprobacion_por?: string;
  aprobado_en?: string;
  aprobado_por?: string;
  devuelto_en?: string;
  devuelto_por?: string;
  devolucion_motivo?: string;
  /** Cuántas facturas sacó la gerencia de este corte. */
  excluidas: number;
  /**
   * Cómo se armó el corte: una transferencia por FACTURA (el de siempre) o una por PROVEEDOR,
   * cubriendo todas sus facturas del lote. Decide cuántas líneas tiene la macro.
   */
  modo_pago: ModoPago;
  /**
   * Las facturas que se pidieron cortar y NO entraron a este lote, con el porqué de cada una.
   * Ausente en el caso normal. Si viene, el corte salió más chico de lo que se pidió y hay que
   * decirlo: lo que no entró no se paga, y antes eso desaparecía sin una palabra.
   */
  fuera?: DocumentoFueraDelLote[];
}

/** Una factura que quedó fuera del lote, con su razón escrita para leerse en pantalla. */
export interface DocumentoFueraDelLote {
  documento_id: string;
  consecutivo: string;
  proveedor: string;
  estado: string;
  motivo: string;
}

/**
 * Cómo se parte el corte en transferencias.
 *
 * FACTURA: una por factura, cada una con su propio código. PROVEEDOR: una por proveedor, que cubre
 * todas sus facturas del lote (menos comisiones, menos líneas que cuadrar, y el proveedor recibe
 * un solo depósito). Medido sobre los 28 lotes reales: 9 tenían más de una factura del mismo
 * proveedor.
 */
export type ModoPago = "FACTURA" | "PROVEEDOR";

/** Un pago agrupado: lo que sale del banco en UNA transferencia. */
export interface Remesa {
  id: string;
  lote_id: string;
  proveedor_id: string;
  proveedor: string;
  /** Consecutivo dentro del lote: la mitad legible de la referencia («REM 004307»). */
  numero: number;
  /** Código interno («CXPR-…»), lo que vuelve del banco. */
  huella: string;
  monto_crc: string;
  /** Cuántas facturas cubre. */
  facturas: number;
}

/** Una factura dentro del aviso de pago. */
export interface LineaDeAviso {
  /**
   * NO se le muestra al proveedor: existe para que la pantalla del corte pueda sacar esta factura
   * del borrador (quitar) o excluirla (7-dic-2026). Los papeles que salen de acá eligen sus
   * columnas una por una, así que el campo no se publica.
   */
  documento_id: string;
  consecutivo: string;
  gasto: string;
  fecha_emision: string;
  fecha_vencimiento: string;
  /**
   * Moneda de la factura (CRC o USD).
   *
   * LOS TRES MONTOS DE ABAJO VAN EN ESTA MONEDA, no en colones. Se llaman `…_crc` por herencia
   * —toda la cartera era en colones cuando se escribieron— pero salen de `d.total` y del neto «en
   * la moneda de la factura», que es lo que el banco debita. Pintarlos con «CRC» fijo es lo que
   * hacía que una factura de USD 1 130,00 se leyera «₡1 130,00» en el papel del corte.
   */
  moneda: string;
  total_crc: string;
  anticipos_crc: string;
  neto_crc: string;
}

/**
 * El detalle de UNA transferencia: qué facturas cubre y por cuánto.
 *
 * Es lo que las entidades grandes llaman «aviso de pago» (remittance advice) y resuelve el problema
 * del pago agrupado: el banco lleva una referencia corta, y el detalle —que no cabe ahí— viaja por
 * este lado, para el proveedor y como respaldo de qué cubrió esa transferencia.
 */
export interface AvisoDePago {
  /** Lo que aparece en el banco: «REM 004307», o «FC 000487» si se pagó suelta. */
  referencia: string;
  huella: string;
  lote_numero: number;
  fecha_corte: string;
  proveedor: string;
  proveedor_id: string;
  /** Vacío = el proveedor no tiene cuenta registrada y el banco rechazaría la línea. */
  iban: string;
  lineas: LineaDeAviso[];
  /** Moneda de la transferencia, la de sus facturas. `total_crc` va EN ella. */
  moneda: string;
  total_crc: string;
}

/** Dónde vive un código: en el concepto (lo heredan sus clasificaciones) o en una clasificación. */
export type NivelCatalogo = "CONCEPTO" | "CLASIFICACION";

/**
 * Un rubro del catálogo con su nomenclatura de pago («A8», «A9»).
 *
 * El código se HEREDA del concepto: con 124 clasificaciones bajo «Gastos», cargar una por una sería
 * inviable y lo que hay que hacer a mano termina sin hacerse. La clasificación lleva el suyo solo
 * cuando necesita distinguirse de su concepto, y entonces manda sobre él.
 */
export interface RubroConCodigo {
  id: string;
  nombre: string;
  nivel: NivelCatalogo;
  /** El concepto padre cuando `nivel` es CLASIFICACION. */
  concepto: string;
  /** El código EFECTIVO: el propio, o el que hereda del concepto. */
  codigo: string;
  /** true = no tiene código propio y usa el del concepto. Borrarlo acá no haría nada. */
  heredado: boolean;
  /** Cuántas facturas usan este rubro: dice qué conviene codificar primero. */
  facturas: number;
}

/** «Lo que se va a pagar» de un corte: una entrada por transferencia, con su detalle. */
export interface ReporteLote {
  lote_id: string;
  lote_numero: number;
  fecha_corte: string;
  modo_pago: ModoPago;
  pagos: AvisoDePago[];
  /** Facturas cubiertas y transferencias que salen: la diferencia ES el ahorro del modo agrupado. */
  facturas: number;
  transferencias: number;
  /**
   * Uno por moneda, colones primero. Reemplaza al `total_crc` de antes, que sumaba colones con
   * dólares y rotulaba el resultado ₡: el banco debita las dos monedas con dos archivos
   * distintos, y en el corte no hay un tipo de cambio con el que convertirlas.
   */
  totales: TotalDelCorte[];
  /** Transferencias cuyo proveedor no tiene IBAN: el banco las rechaza. Hay que arreglarlo ANTES. */
  sin_iban: number;
}

/** Lo que un corte paga en UNA moneda. */
export interface TotalDelCorte {
  moneda: string;
  total: string;
}

/** 3er nivel del catálogo de gasto (cuelga de una Clasificación). Exclusivo de CxP. */
export interface Subclasificacion {
  id: string;
  clasificacion_id: string;
  nombre: string;
}

export interface DocumentoInput {
  proveedor_id: string;
  /** Vacío para documentos sin factura electrónica (el backend genera referencia interna). */
  clave: string;
  /** CXP (factura electrónica) · ANTICIPO · INTERNO · VIATICOS · REINTEGRO. Vacío = CXP. */
  tipo?: string;
  consecutivo?: string;
  fecha_emision: string;
  moneda: Moneda;
  subtotal?: string;
  iva?: string;
  retencion?: string;
  total: string;
  /** Requerido si moneda = USD. */
  tc?: string;
  descripcion?: string;
  fecha_vencimiento?: string;
}

export interface FiltrosDocumentos {
  estado?: EstadoDocumento;
  /** Varios estados separados por coma (pestañas de la Bandeja). */
  estados?: string;
  /** Búsqueda libre: proveedor, consecutivo o clave. */
  q?: string;
  proveedor_id?: string;
  concepto_id?: string;
  clasificacion_id?: string;
  monto_min?: string;
  monto_max?: string;
  /**
   * Rango de fechas (aaaa-mm-dd, inclusivo en las dos puntas). `campo_fecha` dice sobre CUÁL de las
   * tres fechas del documento se filtra; sin él, emisión. Mandar una fecha a medio teclear
   * («0002-08-01», lo que emite el navegador mientras se escribe el año) devuelve 400: el cliente
   * no las manda hasta que existen.
   */
  desde?: string;
  hasta?: string;
  /**
   * Sobre cuál fecha filtran `desde`/`hasta`.
   *
   * «pago» es la PROGRAMADA (cuándo se pensaba pagar) y «pagado» la REAL (cuándo salió el
   * dinero, leída del evento). Son dos filtros y no uno porque la diferencia entre ambas es justo
   * lo que se audita: una factura programada para el 15 se paga el 22.
   */
  campo_fecha?: "emision" | "vencimiento" | "pago" | "pagado";
  lote_id?: string;
  /** "sin" = sin lote asignado · "con" = con lote. */
  lote?: string;
  /** "vencimiento" => calendariza por fecha de vencimiento (archivo de pagos maestro). */
  orden?: string;
  /**
   * Tramo de antigüedad del tablero: "vencido" (todos) o una clave de tramo (v90, v61,
   * v31, v1, s7, s30, futuro, sin_fecha). Permite llegar del número a sus facturas.
   */
  vencimiento?: string;
  /**
   * Marca «de Contabilidad»: "si" = solo las que se saltan la validación de área, "no" = solo las
   * que la necesitan, ausente = todas. Es lo que hace encontrable el gasto de Contabilidad entre
   * miles de facturas.
   */
  contabilidad?: "si" | "no";
  /**
   * Prioridad de pago: un CÓDIGO del catálogo de la empresa, o uno de los tres valores especiales
   * —"urgentes" (las marcadas así en el catálogo), "con" (cualquiera priorizada), "sin" (ninguna)—.
   * Ausente = todas.
   *
   * Dejó de ser una lista cerrada con la mig 0121: antes eran "AA" · "A" · "AA_A", y un código
   * nuevo no habría estado ahí. "urgentes" reemplaza al viejo "AA" donde lo que se quería decir era
   * «lo que se paga sí o sí»: eso ahora lo declara el catálogo, así que sigue sirviendo aunque
   * mañana haya tres prioridades urgentes.
   *
   * Es lo que permite armar el corte «solo lo urgente». La prioridad se veía y ordenaba desde
   * siempre, pero no se podía filtrar: con miles de facturas abiertas, lo urgente había que
   * buscarlo a ojo.
   */
  prioridad?: string;
  /**
   * Validación por riesgo: "si" = solo las que esperan la conformidad del área, "no" = las que
   * fluyen derecho a aprobación. Es lo que separa la cola del validador del resto del ciclo.
   */
  requiere_validacion?: "si" | "no";
  /**
   * Cola de trabajo de la Bandeja (rec/val/apr/cnt/pag/bco/pgd/arc). El backend la resuelve con
   * la MISMA expresión que cuenta el encabezado, así que la pestaña y su número nunca discrepan.
   * Una fase ya no equivale a una lista de estados: «Por aprobar» junta lo que el área validó
   * con lo que nunca necesitó pasar por el área.
   */
  fase?: string;
  /**
   * true = solo la CARTERA VIVA (lo que todavía se debe, en cualquier etapa del flujo), con
   * la misma frontera que usa el tablero. Es lo que hace que el conteo de un tramo de
   * vencimiento y su listado traigan los mismos documentos.
   */
  abierta?: boolean;
  page?: number;
  page_size?: number;
}

export interface ListaDocumentos {
  items: Documento[];
  total: number;
  page: number;
  page_size: number;
}

/** Resultado de POST /cxp/conciliacion/match. `documento` solo viene si concilió. */
export interface ConciliarResult {
  conciliado: boolean;
  documento?: Documento;
}

// --- Trazabilidad y dashboard ejecutivo ---

/** Entrada de la línea de tiempo de un documento. */
export interface EventoHistorial {
  accion: string;
  usuario: string;
  fecha: string;
  /** Motivo/comentario del evento (p. ej. la nota de devolución), si lo hubo. */
  nota?: string;
}

export interface ConteoEstado {
  estado: EstadoDocumento;
  cantidad: number;
  monto: string;
}

/** KPIs ejecutivos del módulo CxP (montos como string decimal en CRC). */
/** Conteo de documentos con su monto (decimal como string). */
export interface Cubo {
  cantidad: number;
  monto: string;
}

/** Claves de los tramos de antigüedad, en el orden en que se presentan. */
export const TRAMOS_VENCIMIENTO = ["v90", "v61", "v31", "v1", "s7", "s30", "futuro", "sin_fecha"] as const;
export type TramoClave = (typeof TRAMOS_VENCIMIENTO)[number];

export interface TramoVencimiento {
  clave: TramoClave;
  vencido: boolean;
  cantidad: number;
  monto: string;
}

export interface ProveedorCartera {
  nombre: string;
  cantidad: number;
  monto: string;
  vencidos: number;
}

export interface PuntoMesCxp {
  periodo: string;
  cantidad: number;
  monto: string;
  en_curso: boolean;
}

/** Lo que se debe HOY (stock). No depende del período elegido. */
export interface CarteraCxp {
  /** Neto a pagar (total − retención − anticipos aplicados) y el bruto que lo explica. */
  abierta: Cubo;
  bruto: string;
  retencion: string;
  anticipos: string;
  vencido: Cubo;
  vence_semana: Cubo;
  rebotadas: Cubo;
  /**
   * La partida conciliatoria de tesorería: facturas que el sistema da por PAGADAS y que ningún
   * movimiento bancario confirmó (no llegaron a CONCILIADO). Es la diferencia entre «lo que
   * dijimos que pagamos» y «lo que el banco debitó».
   */
  por_confirmar: Cubo;
  /** Antigüedad del pago declarado más viejo que sigue sin confirmar, en días. */
  dias_sin_confirmar: number;
  prioridad_aa: Cubo;
  aa_vencidas: number;
  dias_mas_antigua: number;
  sin_departamento: Cubo;
  sin_clasificar: Cubo;
  tramos: TramoVencimiento[] | null;
  top_proveedores: ProveedorCartera[] | null;
}

/** Lo que pasó en el período elegido (flujo). */
export interface MovimientoCxp {
  recibidas: Cubo;
  pagadas: Cubo;
  ciclo_dias: string;
  /** Pagados sin evento de pago en la auditoría: no se pueden fechar (carga histórica). */
  pagadas_sin_evento: number;
  serie: PuntoMesCxp[] | null;
}

export interface DashboardCxp {
  periodo: string;
  /** Día de Costa Rica con el que se calculó la cartera. */
  hoy: string;
  cartera: CarteraCxp;
  /** Cola por fase, de la MISMA fuente que las pestañas de la Bandeja. */
  cola: FaseBandeja[] | null;
  movimiento: MovimientoCxp;
  por_estado: ConteoEstado[] | null;
  total_documentos: number;
  total_monto: string;
  proveedores_activos: number;
  /** true = el tablero está recortado a los departamentos del usuario (como su Bandeja). */
  alcance_limitado: boolean;
}

// --- Transición masiva del flujo ---

export type AccionMasiva =
  | "revisar"
  | "aprobar"
  | "programar"
  | "pagar"
  | "conciliar"
  | "denegar"
  | "anular"
  | "liquidar"
  | "rebotar"
  | "reintentar";

/** Resultado de la acción masiva sobre un documento. */
export interface ResultadoTransicion {
  id: string;
  ok: boolean;
  /** Estado resultante si ok (p. ej. tras aprobar puede seguir en REVISADO si falta 2ª firma). */
  estado?: EstadoDocumento;
  /** Motivo si falló. */
  error?: string;
}

/** Agregado de POST /cxp/documentos/transicion-masiva. */
export interface ResultadoMasivo {
  exitosos: number;
  fallidos: number;
  resultados: ResultadoTransicion[];
}

// --- Importador de facturación (Excel) ---

export type ImportEstado = "NUEVO" | "DUPLICADO";

/** Una factura leída del Excel de facturación o de un XML (montos como string decimal). */
export interface FilaImportada {
  clave: string;
  consecutivo: string;
  fecha_emision: string;
  proveedor: string;
  cedula: string;
  moneda: string;
  subtotal: string;
  iva: string;
  total: string;
  condicion: string;
  vencimiento: string;
  /** Tipo de cambio DE LA FACTURA. Solo en moneda extranjera. */
  tc: string;
  estado: ImportEstado;
  proveedor_nuevo: boolean;

  // ── Solo del camino XML ──
  /** Raíz del comprobante: FacturaElectronica, NotaCreditoElectronica, … */
  tipo_documento?: string;
  /** Cédula del receptor: a quién se le facturó. El Excel lo perdía por completo. */
  receptor?: string;
  receptor_nombre?: string;
  /** Por qué la aritmética del comprobante no cierra. Vacío o ausente = cierra. */
  descuadre?: string;
}

export interface ResumenImportacion {
  leidas: number;
  nuevas: number;
  duplicadas: number;
  proveedores_nuevos: number;
  /**
   * Traza de lectura: de dónde salieron las filas y qué se descartó.
   *
   * Existe para poder EXPLICAR un faltante. Antes, un archivo de 500 facturas del que se leían 85
   * se veía igual que un archivo de 85, porque las filas sin clave se descartaban en silencio.
   */
  hoja: string;
  hojas: string[];
  filas_hoja: number;
  sin_clave: number;
  sin_fecha: number;
  /**
   * Filas donde la columna de fecha del Excel no coincidía con la fecha que trae la clave numérica
   * (posiciones 4-9, `ddmmaa`) y se tomó la de la clave, que no admite dos lecturas.
   */
  fecha_corregida: number;

  // ── Solo cuando se subieron XML de comprobante (ausentes en el camino del Excel) ──
  /** Versiones del esquema de Hacienda que se encontraron: v4.2 / v4.3 / v4.4. */
  versiones?: string[];
  /** Comprobantes leídos que NO generan cuenta por pagar, por tipo (nota de crédito, tiquete…). */
  descartados?: Record<string, number>;
  /** Archivos que no se pudieron decodificar como XML. */
  xml_ilegibles?: number;
  /** El mismo comprobante venía dos veces en la misma entrega. */
  repetidas_en_archivo?: number;
  /** Comprobantes cuya aritmética no cierra (ver FilaImportada.descuadre). */
  descuadres?: number;
  /** Comprobantes que no dicen a quién se le facturó: no se puede cotejar la empresa. */
  sin_receptor?: number;
}


// ---------------------------------------------------------------------------
// Recepción de facturas por buzón de correo (migración 0081)
// ---------------------------------------------------------------------------

/**
 * Estados de una recepción. Nada se borra: lo que no se pudo procesar queda con su motivo.
 *
 * PARQUEADA es la cola de errores y es lo único reintentable. DESCARTADA es lo que
 * legítimamente no es una cuenta por pagar (nota de crédito, recibo de pago) y conserva el XML.
 */
export type EstadoRecepcion = "PENDIENTE" | "PROCESADA" | "DUPLICADA" | "PARQUEADA" | "DESCARTADA";

/**
 * En qué terminó la factura que entró por el correo (19-nov-2026).
 *
 * `SIN_DOCUMENTO` no es «pendiente»: esa recepción nunca fue una cuenta por pagar (nota de
 * crédito, recibo, repetida). Contarlas juntas mostraría 156 deudas que no existen.
 */
export interface ResumenDePago {
  estado: "SIN_DOCUMENTO" | "PENDIENTE" | "PROGRAMADO" | "PAGADO" | "ANULADO";
  /** «YYYY-MM-DD». Vacía si no hay ninguna que mostrar. */
  fecha?: string;
  /**
   * true = la fecha es la del CORTE (para cuándo se programó el pago), no la del débito del
   * banco. Hoy es el único dato que hay: los lotes quedan abiertos y ningún documento llegó a
   * conciliarse contra el movimiento bancario. La etiqueta de la pantalla cambia según esto,
   * para no hacer pasar una fecha por la otra.
   */
  fecha_es_del_corte?: boolean;
  /** El número del corte, para poder ir a buscarlo. */
  lote?: string;
  /** Solo cuando se pagó FUERA de un lote: ahí la fecha sí es la del pago. */
  medio?: string;
}

export interface Recepcion {
  id: string;
  fuente_id?: string;
  fuente_nombre?: string;
  clave?: string;
  tipo_documento?: string;
  version_schema?: string;
  /** La cédula del receptor que dice el XML: es lo que se coteja contra las de la empresa. */
  receptor?: string;
  message_id?: string;
  asunto?: string;
  remitente?: string;
  buzon?: string;
  estado: EstadoRecepcion;
  motivo?: string;
  documento_id?: string;
  consecutivo?: string;
  proveedor?: string;
  total?: string;
  moneda?: string;
  /** El IVA del documento. Texto, como todo el dinero. */
  total_impuesto?: string;
  /** En qué terminó la factura: si ya se pagó y cuándo (19-nov-2026). */
  pago: ResumenDePago;
  estado_documento?: string;
  intentos: number;
  tiene_xml: boolean;
  tiene_pdf: boolean;
  creado_en: string;
  procesado_en?: string;
}

export interface ResumenRecepcion {
  pendientes: number;
  procesadas: number;
  duplicadas: number;
  parqueadas: number;
  descartadas: number;
  ultima_en?: string;
  /**
   * Los buzones y los tipos que EXISTEN de verdad en la bandeja, para llenar los dos selectores.
   * Salen de los datos y no de una lista fija: ofrecer «NC» cuando nunca llegó una nota de crédito
   * hace perder el tiempo buscando lo que no hay.
   */
  buzones: string[];
  tipos: string[];
}

/** Filtros de la bandeja de recepción. Las fechas son de LLEGADA (aaaa-mm-dd). */
export interface FiltrosRecepcion {
  estado?: string;
  q?: string;
  desde?: string;
  hasta?: string;
  buzon?: string;
  tipo_documento?: string;
  limite?: number;
}

export interface BandejaRecepcion {
  resumen: ResumenRecepcion;
  recepciones: Recepcion[];
  /** Las cédulas contra las que se coteja. Vacío = el guardarraíl no puede funcionar. */
  cedulas: string[];
}

export interface ResultadoRecepcion {
  recepcion_id: string;
  estado: EstadoRecepcion;
  motivo?: string;
  repetido: boolean;
  clave?: string;
  documento_id?: string;
  consecutivo?: string;
}

/** Un buzón dado de alta para la empresa. La fuente ES la credencial. */
export interface FuenteRecepcion {
  id: string;
  nombre: string;
  correo: string;
  activo: boolean;
  /** El LATIDO: la última vez que el script llamó, aunque no trajera facturas. */
  ultimo_contacto?: string;
  creado_en: string;
  recibidas: number;
  parqueadas: number;
}

export interface FuentesResponse {
  fuentes: FuenteRecepcion[];
  cedulas: string[];
}

/** El token viaja UNA sola vez, al crear o al rotar: la base solo guarda su hash. */
export interface FuenteCreada {
  fuente: FuenteRecepcion;
  token: string;
}

/** Preview de la importación (POST /cxp/importaciones): no crea nada. */
export interface PreviewImportacion {
  resumen: ResumenImportacion;
  filas: FilaImportada[];
}

/** Resultado de confirmar (POST /cxp/importaciones/confirmar). */
export interface ResultadoImportacion {
  creados: number;
  omitidos_duplicados: number;
  proveedores_creados: number;
  /** El backend puede enviar null cuando no hubo errores; normalizar a [] al usar. */
  errores: string[] | null;
}

// ---------------------------------------------------------------------------
// Comprobante de pago: envío y bitácora (migración 0084)
// ---------------------------------------------------------------------------

/**
 * Por qué no salió el correo. Es la causa CLASIFICADA, no el texto del servidor: ni el host, ni el
 * usuario del buzón, ni el código SMTP cruzan hasta acá (esta bitácora la leen siete roles con
 * `cxp.ver`; el detalle técnico vive en `probado_error` del correo saliente, detrás de
 * `admin.correo`).
 *
 * `""` sale siempre —y SOLO— cuando `resultado === "OK"`: lo obliga un CHECK de la base, así que la
 * pareja se puede confiar sin defenderse de la combinación imposible.
 */
export type CategoriaErrorEnvio =
  | ""
  | "AUTENTICACION_RECHAZADA"
  | "HOST_INALCANZABLE"
  | "RELAY_DENEGADO"
  | "TLS_FALLIDO"
  | "TIEMPO_AGOTADO"
  | "CORREO_NO_CONFIGURADO"
  | "SECRETO_ILEGIBLE"
  | "OTRO";

/** Una fila de la bitácora: UN intento de envío, haya salido o no. */
export interface EnvioComprobante {
  id: string;
  enviado_en: string;
  destinatario: string;
  /** Copia (oculta) a quien aprobó el pago. `""` = salió sin copia porque no había aprobador con correo. */
  copia: string;
  remitente: string;
  origen: "EMPRESA" | "GLOBAL";
  archivo: string;
  resultado: "OK" | "ERROR";
  error_categoria: CategoriaErrorEnvio;
  /** Frase para el operador de CxP. `null` exactamente cuando `resultado === "OK"`. */
  error: string | null;
  enviado_por: string;
  /** DERIVADO: ya había un envío OK anterior. El primer OK es el envío; los siguientes, reenvíos. */
  reenvio: boolean;
  /** DERIVADO: lo que se mandó en esta fila es el PDF que está adjunto AHORA. */
  mismo_archivo: boolean;
}

/** Lo que devuelve el POST de enviar: la pantalla ya puede decir «se envió a X con copia a Y». */
/**
 * Lo que hace falta para abrir WhatsApp con el comprobante listo para adjuntar.
 *
 * No hay un «enviado»: WhatsApp no admite adjuntar por enlace, así que el sistema deja todo listo
 * —el chat abierto con el texto y el PDF descargado— y el envío lo termina una persona.
 */
/**
 * Los dos documentos del expediente de un pago (mig 0103).
 *
 * COMPROBANTE es el recibo del banco y FACTURA el que emitió el proveedor. Verificar un pago es
 * cruzarlos: con uno solo se puede ver el pago, no comprobarlo.
 */
export type TipoAdjunto = "COMPROBANTE" | "FACTURA";

export interface MensajeWhatsApp {
  /** Número normalizado con código de país, como lo pide wa.me. */
  telefono: string;
  /** El mensaje, idéntico al que iría por correo (misma plantilla). */
  texto: string;
  /** Nombre del comprobante que hay que arrastrar al chat. */
  archivo: string;
}

export interface ResultadoEnvioComprobante {
  ok: boolean;
  destinatario: string;
  copia: string;
  origen: "EMPRESA" | "GLOBAL";
  reenvio: boolean;
  enviado_en: string;
}

// --- La carpeta de comprobantes de una corrida ---

/** Veredicto de un archivo. Solo UNICO y REMESA se adjuntan. */
export type EstadoArchivoCarpeta =
  | "UNICO"
  | "REMESA"
  | "SIN_CODIGO"
  | "VARIOS_CODIGOS"
  | "DUPLICADO"
  | "NO_ENCONTRADO"
  | "NO_PAGADA";

export interface DestinoComprobante {
  documento_id: string;
  consecutivo: string;
  proveedor: string;
  total: string;
  moneda: string;
  /** Esa factura ya tenía recibo y este lo reemplaza (y borra la marca de «enviado»). */
  ya_tiene: boolean;
}

export interface ArchivoCruzado {
  nombre: string;
  estado: EstadoArchivoCarpeta;
  codigo?: string;
  /** Por qué no se puede adjuntar. Es lo único que permite arreglar la carpeta. */
  motivo?: string;
  destinos: DestinoComprobante[];
}

export interface ResumenCarpeta {
  archivos: number;
  se_adjuntan: number;
  /** Cuántas FACTURAS tocan. No es igual a `se_adjuntan`: un recibo de remesa cubre varias. */
  facturas: number;
  reemplazan: number;
  problemas: number;
}

export interface PreviewCarpeta {
  resumen: ResumenCarpeta;
  archivos: ArchivoCruzado[];
}

export interface ResultadoAdjuntarCarpeta {
  ok: boolean;
  adjuntados: number;
  facturas: number;
  /** Lo que la revalidación dejó afuera entre previsualizar y confirmar. */
  rechazados: string[];
  resumen: ResumenCarpeta;
  archivos: ArchivoCruzado[];
}

/** Una TRANSFERENCIA del banco y si ya tiene su recibo. La remesa cuenta una sola vez. */
export interface PagoConRecibo {
  codigo: string;
  referencia: string;
  es_remesa: boolean;
  proveedor: string;
  lote_id: string;
  lote_numero: number;
  facturas: number;
  monto_crc: string;
  /** Cuántas de sus facturas ya tienen recibo. Entre 0 y `facturas`: el caso intermedio existe. */
  con_recibo: number;
  nombre_sugerido: string;
}

export interface PagosConRecibo {
  pagos: PagoConRecibo[];
  transferencias: number;
  facturas: number;
  faltan: number;
}

// ---------------------------------------------------------------------------
// Endpoints
// ---------------------------------------------------------------------------

export const cxpApi = {
  // --- Proveedores ---
  proveedores(f: FiltrosProveedores = {}, page = 1, pageSize = 100): Promise<ListaProveedores> {
    return apiFetch<ListaProveedores>("/cxp/proveedores", {
      method: "GET",
      query: {
        q: f.q || undefined,
        estado: f.estado || undefined,
        iva: f.iva || undefined,
        condicion: f.condicion || undefined,
        retencion: f.retencion || undefined,
        iban: f.iban || undefined,
        gasto: f.gasto || undefined,
        departamento: f.departamento || undefined,
        page,
        page_size: pageSize,
      },
    });
  },
  /**
   * Trae TODOS los proveedores paginando hasta agotar el total. Se usa para poblar
   * los <select> (filtro de documentos, alta de documento) sin el tope silencioso de
   * una sola página: si hubiera >100 proveedores, el 101+ quedaría inseleccionable.
   */
  async todosProveedores(): Promise<Proveedor[]> {
    const acc: Proveedor[] = [];
    const size = 500; // tope máximo del backend por página
    let page = 1;
    for (;;) {
      const r = await cxpApi.proveedores({}, page, size);
      acc.push(...r.items);
      if (r.items.length === 0 || acc.length >= r.total) break;
      page++;
    }
    return acc;
  },
  proveedor(id: string): Promise<Proveedor> {
    return apiFetch<Proveedor>(`/cxp/proveedores/${id}`, { method: "GET" });
  },
  crearProveedor(input: ProveedorInput): Promise<Proveedor> {
    return apiFetch<Proveedor>("/cxp/proveedores", { method: "POST", json: input });
  },
  actualizarProveedor(id: string, input: ProveedorInput): Promise<Proveedor> {
    return apiFetch<Proveedor>(`/cxp/proveedores/${id}`, { method: "PATCH", json: input });
  },
  desactivarProveedor(id: string): Promise<void> {
    return apiFetch<void>(`/cxp/proveedores/${id}/desactivar`, { method: "POST" });
  },

  // --- Departamentos (catálogo) ---
  departamentos(soloActivos = false): Promise<Departamento[]> {
    return apiFetch<Departamento[]>("/cxp/departamentos", {
      method: "GET",
      query: { activos: soloActivos ? 1 : undefined },
    });
  },
  crearDepartamento(input: DepartamentoInput): Promise<Departamento> {
    return apiFetch<Departamento>("/cxp/departamentos", { method: "POST", json: input });
  },
  actualizarDepartamento(id: string, input: DepartamentoInput): Promise<Departamento> {
    return apiFetch<Departamento>(`/cxp/departamentos/${id}`, { method: "PATCH", json: input });
  },
  desactivarDepartamento(id: string): Promise<void> {
    return apiFetch<void>(`/cxp/departamentos/${id}/desactivar`, { method: "POST" });
  },
  /** El camino de vuelta: sin esto, desactivar deja el nombre ocupado para siempre. */
  reactivarDepartamento(id: string): Promise<void> {
    return apiFetch<void>(`/cxp/departamentos/${id}/reactivar`, { method: "POST" });
  },
  validadores(departamentoId: string): Promise<Validador[]> {
    return apiFetch<Validador[]>(`/cxp/departamentos/${departamentoId}/validadores`, { method: "GET" });
  },
  usuariosEmpresa(): Promise<UsuarioRef[]> {
    return apiFetch<UsuarioRef[]>("/cxp/usuarios", { method: "GET" });
  },
  asignarValidador(departamentoId: string, usuarioId: string, rol: "TITULAR" | "SUPLENTE"): Promise<void> {
    return apiFetch<void>(`/cxp/departamentos/${departamentoId}/validadores`, {
      method: "POST",
      json: { usuario_id: usuarioId, rol },
    });
  },
  quitarValidador(departamentoId: string, usuarioId: string): Promise<void> {
    return apiFetch<void>(`/cxp/departamentos/${departamentoId}/validadores/${usuarioId}`, { method: "DELETE" });
  },

  // --- Validación por departamento (transiciones del documento) ---
  asignarDepartamentoDoc(id: string, departamentoId: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/departamento`, {
      method: "PATCH",
      json: { departamento_id: departamentoId },
    });
  },
  validarDepto(id: string, respaldo: string, nota?: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/validar-depto`, {
      method: "POST",
      json: { respaldo, nota },
    });
  },
  validarEscalado(id: string, motivo: string, respaldo?: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/validar-escalado`, {
      method: "POST",
      json: { motivo, respaldo },
    });
  },

  // --- Facturas «de Contabilidad» (sin validación de área) ---
  /**
   * Marca UNA factura. `valor` tiene TRES estados y por eso se manda explícitamente:
   *   true  → es de Contabilidad (motivo obligatorio)
   *   false → la valida el área, aunque el proveedor o el rubro estén marcados
   *   null  → vuelve a heredar de proveedor/concepto/clasificación
   */
  marcarDocContabilidad(id: string, valor: boolean | null, motivo?: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/contabilidad`, {
      method: "PATCH",
      json: { es_contabilidad: valor, motivo: motivo ?? "" },
    });
  },
  /** Aprueba una factura marcada, saltándose la validación de área (la matriz de firmas sigue). */
  aprobarContabilidad(id: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/aprobar-contabilidad`, { method: "POST" });
  },
  marcarProveedorContabilidad(id: string, valor: boolean): Promise<void> {
    return apiFetch<void>(`/cxp/proveedores/${id}/contabilidad`, {
      method: "PATCH",
      json: { es_contabilidad: valor },
    });
  },
  marcarConceptoContabilidad(id: string, valor: boolean): Promise<void> {
    return apiFetch<void>(`/cxp/contabilidad/conceptos/${id}`, {
      method: "PATCH",
      json: { es_contabilidad: valor },
    });
  },
  marcarClasificacionContabilidad(id: string, valor: boolean): Promise<void> {
    return apiFetch<void>(`/cxp/contabilidad/clasificaciones/${id}`, {
      method: "PATCH",
      json: { es_contabilidad: valor },
    });
  },
  // --- Umbrales de la validación por riesgo ---
  // `efecto` puede faltar si la medición falló: los umbrales se muestran igual.
  parametrosValidacion(): Promise<{ parametros: ParametroCxP[]; efecto?: EfectoValidacion }> {
    return apiFetch<{ parametros: ParametroCxP[]; efecto?: EfectoValidacion }>("/cxp/parametros", {
      method: "GET",
    });
  },
  guardarParametroValidacion(clave: string, valor: string): Promise<void> {
    return apiFetch<void>(`/cxp/parametros/${clave}`, { method: "PUT", json: { valor } });
  },

  // --- Cuentas IBAN de proveedores (carga masiva) ---
  previsualizarIBAN(filas: FilaIBAN[]): Promise<ResumenIBAN> {
    return apiFetch<ResumenIBAN>("/cxp/proveedores/iban/preview", { method: "POST", json: { filas } });
  },
  cargarIBAN(filas: FilaIBAN[]): Promise<{ actualizados: number }> {
    return apiFetch<{ actualizados: number }>("/cxp/proveedores/iban", { method: "POST", json: { filas } });
  },
  proveedoresSinIBAN(): Promise<{ proveedores: ProveedorSinIBAN[]; total: number }> {
    return apiFetch<{ proveedores: ProveedorSinIBAN[]; total: number }>("/cxp/proveedores/sin-iban", { method: "GET" });
  },

  marcasContabilidad(): Promise<MarcasContabilidad> {
    return apiFetch<MarcasContabilidad>("/cxp/contabilidad/marcas", { method: "GET" });
  },
  devolverDoc(id: string, nota?: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/devolver`, { method: "POST", json: { nota } });
  },

  // --- Anticipos (netting) ---
  anticiposDisponibles(proveedorId: string): Promise<AnticipoSaldo[]> {
    return apiFetch<{ items: AnticipoSaldo[] }>(
      `/cxp/anticipos/disponibles?proveedor_id=${encodeURIComponent(proveedorId)}`,
      { method: "GET" },
    ).then((r) => r.items ?? []);
  },
  anticiposEmpresa(): Promise<AnticipoSaldo[]> {
    return apiFetch<{ items: AnticipoSaldo[] }>("/cxp/anticipos", { method: "GET" }).then((r) => r.items ?? []);
  },
  aplicacionesDocumento(id: string): Promise<AplicacionAnticipo[]> {
    return apiFetch<{ items: AplicacionAnticipo[] }>(`/cxp/documentos/${id}/anticipos`, { method: "GET" }).then(
      (r) => r.items ?? [],
    );
  },
  aplicarAnticipo(id: string, anticipoId: string, monto: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/anticipos`, {
      method: "POST",
      json: { anticipo_id: anticipoId, monto },
    });
  },
  /** Aplica varios anticipos a la misma factura en una sola operación (todo-o-nada). */
  aplicarAnticiposLote(id: string, aplicaciones: { anticipo_id: string; monto: string }[]): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/anticipos/lote`, {
      method: "POST",
      json: { aplicaciones },
    });
  },
  // --- Caja chica (fondo fijo) ---
  fondosCaja(): Promise<FondoCajaChica[]> {
    return apiFetch<{ items: FondoCajaChica[] }>("/cxp/cajas", { method: "GET" }).then((r) => r.items ?? []);
  },
  crearFondo(input: FondoInput): Promise<FondoCajaChica> {
    return apiFetch<FondoCajaChica>("/cxp/cajas", { method: "POST", json: input });
  },
  actualizarFondo(id: string, input: FondoInput): Promise<FondoCajaChica> {
    return apiFetch<FondoCajaChica>(`/cxp/cajas/${id}`, { method: "PATCH", json: input });
  },
  desactivarFondo(id: string): Promise<void> {
    return apiFetch<void>(`/cxp/cajas/${id}/desactivar`, { method: "POST" });
  },
  valesCaja(fondoId: string): Promise<ValeCajaChica[]> {
    return apiFetch<{ items: ValeCajaChica[] }>(`/cxp/cajas/${fondoId}/vales`, { method: "GET" }).then(
      (r) => r.items ?? [],
    );
  },
  crearVale(fondoId: string, input: ValeInput): Promise<{ id: string }> {
    return apiFetch<{ id: string }>(`/cxp/cajas/${fondoId}/vales`, { method: "POST", json: input });
  },
  anularVale(fondoId: string, valeId: string): Promise<void> {
    return apiFetch<void>(`/cxp/cajas/${fondoId}/vales/${valeId}/anular`, { method: "POST" });
  },
  generarReposicion(fondoId: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/cajas/${fondoId}/reposicion`, { method: "POST" });
  },

  reversarAnticipo(id: string, aplicacionId: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/anticipos/${aplicacionId}`, { method: "DELETE" });
  },

  // --- Documentos ---
  documentos(filtros: FiltrosDocumentos): Promise<ListaDocumentos> {
    return apiFetch<ListaDocumentos>("/cxp/documentos", { method: "GET", query: { ...filtros } });
  },
  documento(id: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}`, { method: "GET" });
  },
  crearDocumento(input: DocumentoInput): Promise<Documento> {
    return apiFetch<Documento>("/cxp/documentos", { method: "POST", json: input });
  },

  // --- Transiciones de estado ---
  revisar(id: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/revisar`, { method: "POST" });
  },
  aprobar(id: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/aprobar`, { method: "POST" });
  },
  programar(id: string, fechaPagoProgramada: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/programar`, {
      method: "POST",
      json: { fecha_pago_programada: fechaPagoProgramada },
    });
  },
  pagar(id: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/pagar`, { method: "POST" });
  },
  conciliar(id: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/conciliar`, { method: "POST" });
  },

  // --- Pagos (SINPE) y conciliación por huella ---
  /** Descarga el CSV de pago de los documentos PROGRAMADOS (opcionalmente hasta `fecha`). */
  descargarArchivoPago(fecha?: string): Promise<Blob> {
    return apiFetch<Blob>("/cxp/pagos/archivo", {
      method: "GET",
      query: { fecha: fecha || undefined },
      blob: true,
    });
  },
  /** Empareja un movimiento bancario (por su descripción, que contiene la huella) con un pago CxP. */
  conciliarMatch(descripcion: string, monto?: string, fecha?: string): Promise<ConciliarResult> {
    return apiFetch<ConciliarResult>("/cxp/conciliacion/match", {
      method: "POST",
      json: { descripcion, monto: monto || undefined, fecha: fecha || undefined },
    });
  },

  // --- Transición masiva del flujo ---
  /** Aplica una acción del flujo a un lote. `fecha` solo para "programar"; `nota` = motivo del archivo. */
  transicionMasiva(accion: AccionMasiva, ids: string[], fecha?: string, nota?: string): Promise<ResultadoMasivo> {
    return apiFetch<ResultadoMasivo>("/cxp/documentos/transicion-masiva", {
      method: "POST",
      json: { accion, ids, fecha_pago_programada: fecha || undefined, nota: nota || undefined },
    });
  },
  /**
   * Fija la prioridad interna de pago de un lote de facturas. `prioridad` es un CÓDIGO del
   * catálogo de la empresa, o "" para quitarla.
   *
   * El servidor valida el código contra ese catálogo (mig 0121) y, si no existe, responde
   * nombrando los que sí: es lo que el CHECK de la base nunca pudo decir.
   */
  prioridadMasiva(ids: string[], prioridad: string): Promise<ResultadoMasivo> {
    return apiFetch<ResultadoMasivo>("/cxp/documentos/prioridad-masiva", {
      method: "POST",
      json: { ids, prioridad: prioridad || undefined },
    });
  },

  // --- Catálogo de prioridades (mig 0121) ---

  /** Las prioridades de la empresa, de la más alta a la más baja. `activas` = solo las usables. */
  prioridades(activas = false): Promise<{ items: Prioridad[]; total: number }> {
    return apiFetch<{ items: Prioridad[]; total: number }>("/cxp/prioridades", {
      method: "GET",
      query: { activas: activas ? "1" : undefined },
    });
  },
  crearPrioridad(input: PrioridadInput): Promise<Prioridad> {
    return apiFetch<Prioridad>("/cxp/prioridades", { method: "POST", json: input });
  },
  actualizarPrioridad(id: string, input: PrioridadInput): Promise<Prioridad> {
    return apiFetch<Prioridad>(`/cxp/prioridades/${id}`, { method: "PATCH", json: input });
  },
  /** Solo borra si no cuelga ninguna factura; si cuelga, el servidor dice que se desactive. */
  eliminarPrioridad(id: string): Promise<void> {
    return apiFetch<void>(`/cxp/prioridades/${id}`, { method: "DELETE" });
  },
  /** Categorías frecuentes del proveedor (para clasificar rápido). */
  gastosProveedor(proveedorId: string): Promise<GastoFrecuente[]> {
    return apiFetch<GastoFrecuente[]>(`/cxp/proveedores/${proveedorId}/gastos`, { method: "GET" });
  },
  /** Descarga la macro (.txt) de los documentos PROGRAMADOS indicados por id (macro ad-hoc). */
  descargarArchivoPagoLote(ids: string[]): Promise<Blob> {
    return apiFetch<Blob>("/cxp/pagos/archivo", { method: "POST", json: { ids }, blob: true });
  },

  // --- Lotes de pago (corte) ---
  /**
   * Arma un lote de pago (corte) con las facturas seleccionadas.
   *
   * `modo` decide cuántas transferencias salen; omitirlo deja el de siempre (una por factura). Un
   * modo escrito mal NO cae en el default: el servidor lo rechaza, porque decide cuánta plata sale
   * en cada transferencia.
   */
  crearLote(fechaCorte: string, ids: string[], modo?: ModoPago): Promise<LotePago> {
    return apiFetch<LotePago>("/cxp/lotes", {
      method: "POST",
      json: { fecha_corte: fechaCorte, ids, modo_pago: modo ?? "FACTURA" },
    });
  },
  /** Lista los lotes de pago de la empresa. */
  lotes(): Promise<LotePago[]> {
    return apiFetch<LotePago[]>("/cxp/lotes", { method: "GET" });
  },

  // --- El arqueo de excepción y el corte del lote (mig 0104) ---

  /**
   * El arqueo: lo que declaramos pagado y el banco nunca debitó, contra los débitos que no están
   * aplicados a ninguna factura.
   *
   * `desde`/`hasta` acotan SOLO la columna de débitos. Las facturas sin respaldo nunca se acotan:
   * la más vieja es la más grave, y filtrarla por mes la escondería justo cuando más importa.
   */
  excepcion(desde?: string, hasta?: string): Promise<ReporteExcepcion> {
    return apiFetch<ReporteExcepcion>("/cxp/excepcion", {
      method: "GET",
      query: { desde: desde || undefined, hasta: hasta || undefined },
    });
  },
  // --- Facturas repetidas (mig 0140) ---

  /** Los grupos de facturas repetidas, los accionables primero. */
  repetidos(): Promise<GrupoRepetido[]> {
    return apiFetch<GrupoRepetido[]>("/cxp/repetidos", { method: "GET" });
  },

  /**
   * Anula UNA factura del grupo. El servidor comprueba que sea de ESE grupo y que no sea la
   * última viva: un id equivocado anularía la deuda de otro proveedor.
   */
  anularRepetida(grupo: GrupoRef, documentoId: string, nota: string): Promise<unknown> {
    return apiFetch("/cxp/repetidos/anular", {
      method: "POST",
      json: { ...grupo, documento_id: documentoId, nota },
    });
  },

  /** Da el grupo por bueno. Vuelve a aparecer si después le llega una factura más. */
  marcarRepetidoRevisado(grupo: GrupoRef, nota: string): Promise<unknown> {
    return apiFetch("/cxp/repetidos/revisado", { method: "POST", json: { ...grupo, nota } });
  },

  // --- El convenio del proveedor, en lote (21-oct-2026) ---

  /**
   * Proveedores que declaran «contado» en sus comprobantes, con cuántas facturas traen así.
   *
   * `pendientes` deja fuera a los que ya tienen las dos condiciones puestas: son los que no tienen
   * nada que hacer, y mezclarlos obliga a buscar los que sí entre los que no.
   */
  candidatosConvenio(soloPendientes = true): Promise<CandidatoConvenio[]> {
    return apiFetch<CandidatoConvenio[]>("/cxp/proveedores/candidatos-convenio", {
      method: "GET",
      query: { pendientes: soloPendientes ? "1" : undefined },
    });
  },
  /** Pone el convenio a varios proveedores. NO libera nada: eso es una decisión aparte. */
  marcarConvenioMasivo(
    proveedorIds: string[],
    convenio: "XML" | "PROVEEDOR",
    pasarACredito = true,
  ) {
    return apiFetch<ResultadoConvenioMasivo>("/cxp/proveedores/convenio-masivo", {
      method: "POST",
      json: { proveedor_ids: proveedorIds, convenio, pasar_a_credito: pasarACredito },
    });
  },
  /** Cuántas facturas y por cuánto se liberarían: se ve ANTES de decidir. */
  bloqueadasDeProveedores(proveedorIds: string[]) {
    return apiFetch<{ bloqueadas: number; monto_crc: string }>("/cxp/proveedores/bloqueadas", {
      method: "POST",
      json: { proveedor_ids: proveedorIds },
    });
  },
  /** Levanta el candado de todo lo bloqueado de esos proveedores. Exige motivo. */
  liberarDeProveedores(proveedorIds: string[], motivo: string) {
    return apiFetch<{ liberadas: number }>("/cxp/proveedores/liberar-masivo", {
      method: "POST",
      json: { proveedor_ids: proveedorIds, motivo },
    });
  },

  // --- Lo que baja el neto: notas de crédito y pagos parciales (migs 0105-0106) ---

  /** Cuánto lleva pagada una factura y cuánto le falta, con el detalle de cada débito. */
  saldoDeFactura(id: string): Promise<SaldoDeFactura> {
    return apiFetch<SaldoDeFactura>(`/cxp/documentos/${id}/saldo`, { method: "GET" });
  },
  /**
   * Registra lo que el banco debitó cuando no alcanzó el neto.
   *
   * No afloja la conciliación: el neto se encoge, así que el próximo débito por el resto calza
   * exacto. El saldo NO vuelve solo a la cola de pago.
   */
  registrarPagoParcial(id: string, movimientoId: string, monto: string, motivo: string): Promise<SaldoDeFactura> {
    return apiFetch<SaldoDeFactura>(`/cxp/documentos/${id}/pago-parcial`, {
      method: "POST",
      json: { movimiento_id: movimientoId, monto, motivo },
    });
  },
  /** Devuelve al circuito de pago lo que la factura quedó debiendo. Exige motivo. */
  cobrarSaldo(id: string, motivo: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/cobrar-saldo`, { method: "POST", json: { motivo } });
  },

  /** Notas de crédito del proveedor que todavía tienen saldo sin aplicar. */
  notasDeCredito(proveedorId?: string): Promise<NotaCreditoSaldo[]> {
    return apiFetch<NotaCreditoSaldo[]>("/cxp/notas-credito", {
      method: "GET",
      query: { proveedor_id: proveedorId || undefined },
    });
  },
  /** Las rebajas vivas sobre una factura. */
  notasDeFactura(id: string): Promise<AplicacionNotaCredito[]> {
    return apiFetch<AplicacionNotaCredito[]>(`/cxp/documentos/${id}/notas-credito`, { method: "GET" });
  },
  /** Aplica una nota de crédito a la factura. Solo antes de aprobar: lo que se aprueba es el neto. */
  aplicarNotaCredito(id: string, notaId: string, monto: string): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/nota-credito`, {
      method: "POST",
      json: { nota_id: notaId, monto },
    });
  },
  /** Deshace una aplicación: la factura vuelve a deber lo que la nota rebajaba. */
  reversarNotaCredito(aplicacionId: string): Promise<void> {
    return apiFetch<void>(`/cxp/notas-credito/aplicaciones/${aplicacionId}`, { method: "DELETE" });
  },

  /** El respaldo bancario de UN lote, para mirarlo antes de cerrarlo. */
  respaldoDelLote(loteId: string): Promise<RespaldoDelLote> {
    return apiFetch<RespaldoDelLote>(`/cxp/lotes/${loteId}/respaldo`, { method: "GET" });
  },
  /** Da el corte: congela el contenido del lote y devuelve qué le falta ver en el banco. */
  cerrarLote(
    loteId: string,
    /** El día en que el banco debitó, «AAAA-MM-DD». Vacío = hoy (mig 0128). */
    fechaPago = "",
  ): Promise<{ lote: LotePago; respaldo: RespaldoDelLote }> {
    return apiFetch(`/cxp/lotes/${loteId}/cerrar`, {
      method: "POST",
      json: { fecha_pago: fechaPago },
    });
  },
  /** Reabre un corte cerrado. El motivo es obligatorio: es la única huella de que se volvió a mover. */
  reabrirLote(loteId: string, motivo: string): Promise<LotePago> {
    return apiFetch<LotePago>(`/cxp/lotes/${loteId}/reabrir`, { method: "POST", json: { motivo } });
  },

  // ── La aprobación del corte (mig 0123) ──────────────────────────────────────────────────────
  //
  // El paso que faltaba entre armar el listado y pagar. Hasta acá la macro se bajaba de un corte
  // ABIERTO, sin que nadie lo aprobara: el archivo que mueve el dinero no tenía puerta.

  /**
   * Tesorería dice que el corte está listo para que lo miren, y el sistema le avisa a la gerencia.
   *
   * Devuelve a CUÁNTOS se les avisó, aparte del corte: «mandado» y «avisado» son dos cosas
   * distintas y pueden diferir —si nadie activo tiene `cxp.aprobar_lote`, no hay a quién
   * escribirle—. Ver `avisoDeCorteMandado` en el dominio.
   */
  mandarLoteAAprobar(loteId: string): Promise<RespuestaMandarAAprobar> {
    return apiFetch<RespuestaMandarAAprobar>(`/cxp/lotes/${loteId}/mandar-a-aprobar`, { method: "POST" });
  },
  /** La firma de la gerencia. A partir de acá se puede bajar el archivo del banco. */
  aprobarLote(loteId: string): Promise<LotePago> {
    return apiFetch<LotePago>(`/cxp/lotes/${loteId}/aprobar`, { method: "POST" });
  },
  /** Rechaza el corte ENTERO y lo manda de vuelta a tesorería, con qué hay que corregir. */
  devolverLote(loteId: string, motivo: string): Promise<LotePago> {
    return apiFetch<LotePago>(`/cxp/lotes/${loteId}/devolver`, { method: "POST", json: { motivo } });
  },
  /**
   * Bota un corte que todavía no salió de tesorería (mig 0129).
   *
   * Es el verbo de QUIEN ARMA el corte, al revés de devolver y excluir, que son la respuesta de la
   * gerencia. Las facturas vuelven a «Por pagar» enteras —siguen en PROGRAMADO— y el corte conserva
   * su número con el motivo: la secuencia no queda con un hueco sin explicar.
   */
  descartarLote(loteId: string, motivo: string): Promise<LotePago> {
    return apiFetch<LotePago>(`/cxp/lotes/${loteId}/descartar`, { method: "POST", json: { motivo } });
  },
  /**
   * Suma facturas a un corte ABIERTO (7-dic-2026).
   *
   * Devuelve CUÁNTAS entraron, que no siempre son todas: una factura que ya está en otro corte, o
   * que no está programada, no califica. La pantalla lo dice — un total que cambió menos de lo que
   * se pidió, sin explicación, se lee como un error del sistema.
   */
  agregarAlLote(loteId: string, ids: string[]): Promise<AgregadasAlLote> {
    return apiFetch<AgregadasAlLote>(`/cxp/lotes/${loteId}/agregar`, { method: "POST", json: { ids } });
  },
  /** Saca una factura del borrador. NO es excluir: no deja la huella del informe de la gerencia. */
  quitarDelLote(loteId: string, documentoId: string): Promise<LotePago> {
    return apiFetch<LotePago>(`/cxp/lotes/${loteId}/facturas/${documentoId}`, { method: "DELETE" });
  },
  /** Mueve la fecha del corte y REPROGRAMA sus facturas, para que no haya dos fechas del mismo pago. */
  cambiarFechaDeCorte(loteId: string, fechaCorte: string): Promise<LotePago> {
    return apiFetch<LotePago>(`/cxp/lotes/${loteId}/fecha-corte`, {
      method: "PUT",
      json: { fecha_corte: fechaCorte },
    });
  },
  /**
   * Saca UNA factura del corte. No la deniega: vuelve a la bandeja en PROGRAMADO, con su
   * aprobación y su validación de área intactas, lista para el próximo corte.
   */
  excluirDelLote(loteId: string, documentoId: string, motivo: string): Promise<FacturaExcluida> {
    return apiFetch<FacturaExcluida>(`/cxp/lotes/${loteId}/excluir/${documentoId}`, {
      method: "POST",
      json: { motivo },
    });
  },
  /** Qué sacó la gerencia de este corte, para comparar lo aprobado contra lo pagado. */
  excluidasDelLote(loteId: string): Promise<{ items: FacturaExcluida[] }> {
    return apiFetch<{ items: FacturaExcluida[] }>(`/cxp/lotes/${loteId}/excluidas`, { method: "GET" });
  },

  /** Qué se paga y cuándo, y qué venció esperando. */
  calendarioDePagos(): Promise<CalendarioPagos> {
    return apiFetch<CalendarioPagos>("/cxp/calendario", { method: "GET" });
  },
  /** Descarga la macro (.txt) de un lote. */
  /**
   * La macro del lote. `moneda` baja SOLO las líneas de esa moneda.
   *
   * Un lote mixto sin moneda responde 422 `MACRO_MIXTA` con qué hay de cada una: una
   * transferencia en dólares sale de una cuenta en dólares y el banco no acepta las dos en la
   * misma carga, así que bajar «la macro» a secas entregaría media y nadie lo notaría.
   */
  descargarMacroLote(loteId: string, moneda?: string): Promise<Blob> {
    return apiFetch<Blob>(`/cxp/lotes/${loteId}/macro`, {
      method: "GET",
      blob: true,
      query: moneda ? { moneda } : undefined,
    });
  },
  /** «Lo que se va a pagar»: una entrada por transferencia, con el detalle de sus facturas. */
  reporteLote(loteId: string): Promise<ReporteLote> {
    return apiFetch<ReporteLote>(`/cxp/lotes/${loteId}/reporte`, { method: "GET" });
  },
  /** El mismo reporte como planilla, una fila por factura (para filtrar y sumar en Excel). */
  descargarReporteLote(loteId: string): Promise<Blob> {
    return apiFetch<Blob>(`/cxp/lotes/${loteId}/reporte`, {
      method: "GET",
      query: { formato: "csv" },
      blob: true,
    });
  },

  // --- El papel de respaldo del pago (mig 0117 + firmas) ---

  // --- El cronograma de pago (mig 0122) ---

  /** El cuadro que se manda ANTES de pagar, con los bancos de donde salen los fondos. */
  cronograma(loteId: string): Promise<Cronograma> {
    return apiFetch<Cronograma>(`/cxp/lotes/${loteId}/cronograma`, { method: "GET" });
  },
  /** El tipo de cambio con el que se colonizan los dólares de ESTE cuadro. Lo escribe tesorería. */
  guardarTCCronograma(loteId: string, tipoCambio: string): Promise<void> {
    return apiFetch<void>(`/cxp/lotes/${loteId}/cronograma/tipo-cambio`, {
      method: "PUT",
      json: { tipo_cambio: tipoCambio },
    });
  },
  /** De qué cuenta sale lo que se le paga a un proveedor. Vacío quita la asignación. */
  asignarCuentaDePago(loteId: string, proveedorId: string, cuentaId: string): Promise<void> {
    return apiFetch<void>(`/cxp/lotes/${loteId}/cronograma/${proveedorId}/cuenta`, {
      method: "PUT",
      json: { cuenta_id: cuentaId },
    });
  },
  /** Saca (o devuelve) del cronograma lo que se le paga a un proveedor. */
  marcarPorFuera(loteId: string, proveedorId: string, porFuera: boolean): Promise<void> {
    return apiFetch<void>(`/cxp/lotes/${loteId}/cronograma/${proveedorId}/por-fuera`, {
      method: "PUT",
      json: { por_fuera: porFuera },
    });
  },

  /** El cuadro del corte, partido por moneda, con las firmas de quién hizo cada paso. */
  avisoDeCorte(loteId: string): Promise<AvisoDeCorte> {
    return apiFetch<AvisoDeCorte>(`/cxp/lotes/${loteId}/aviso`, { method: "GET" });
  },
  /** El .xlsx del cronograma: lo que se manda por correo ANTES de pagar, con la cascada adentro. */
  descargarCronogramaXLSX(loteId: string): Promise<Blob> {
    return apiFetch<Blob>(`/cxp/lotes/${loteId}/cronograma.xlsx`, { method: "GET", blob: true });
  },
  /** El .xlsx de UNA moneda: cada archivo corresponde a una, igual que la macro del banco. */
  descargarAvisoXLSX(loteId: string, moneda: string): Promise<Blob> {
    return apiFetch<Blob>(`/cxp/lotes/${loteId}/aviso.xlsx`, {
      method: "GET",
      query: { moneda },
      blob: true,
    });
  },
  /**
   * Corrige el concepto o la glosa de un proveedor en ese corte.
   *
   * Los campos que no se mandan NO se tocan: mandar solo el concepto no borra la glosa. Es lo que
   * deja guardar campo por campo al salir de cada casilla.
   */
  guardarTextoAviso(
    loteId: string,
    proveedorId: string,
    texto: { concepto?: string; documentos?: string },
  ): Promise<void> {
    return apiFetch<void>(`/cxp/lotes/${loteId}/aviso/${proveedorId}`, {
      method: "PUT",
      json: texto,
    });
  },

  // --- Nomenclatura interna del pago (A8, A9…) ---
  /** El catálogo de gasto con el código de cada rubro, incluidos los que todavía no tienen. */
  nomenclaturas(): Promise<RubroConCodigo[]> {
    return apiFetch<RubroConCodigo[]>("/cxp/nomenclaturas", { method: "GET" });
  },
  /** Pone el código de un rubro. Un `codigo` vacío lo quita. */
  asignarNomenclatura(nivel: NivelCatalogo, id: string, codigo: string): Promise<void> {
    return apiFetch<void>("/cxp/nomenclaturas", { method: "PUT", json: { nivel, id, codigo } });
  },

  // --- Comprobante de pago ---
  /** Adjunta el comprobante de pago (PDF) a una factura pagada/conciliada. */
  /**
   * Adjunta uno de los DOS documentos del expediente (mig 0103).
   *
   * Sin `tipo` es el COMPROBANTE del banco, que es lo que esta llamada significó siempre.
   */
  adjuntarComprobante(id: string, archivo: File, tipo?: TipoAdjunto): Promise<{ ok: boolean; filename: string }> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch(`/cxp/documentos/${id}/comprobante`, {
      method: "POST",
      raw: fd,
      query: tipo ? { tipo } : undefined,
    });
  },
  /** Descarga uno de los dos documentos adjuntos. Sin `tipo`, el comprobante del banco. */
  descargarComprobante(id: string, tipo?: TipoAdjunto): Promise<Blob> {
    return apiFetch<Blob>(`/cxp/documentos/${id}/comprobante`, {
      method: "GET",
      blob: true,
      query: tipo ? { tipo } : undefined,
    });
  },
  /**
   * Envía el comprobante al correo del proveedor. REENVIAR ES ESTA MISMA LLAMADA.
   *
   * Sin cuerpo: a quién le llega lo decide el dato (el correo del proveedor, con copia a quien
   * aprobó el pago), no quien aprieta el botón.
   */
  enviarComprobante(id: string, destino?: string): Promise<ResultadoEnvioComprobante> {
    return apiFetch<ResultadoEnvioComprobante>(`/cxp/documentos/${id}/comprobante/enviar`, {
      method: "POST",
      // Sin destino el servidor usa el correo de la ficha, que es el camino normal.
      json: destino ? { destino } : undefined,
    });
  },
  /**
   * El texto del comprobante para mandarlo por WhatsApp, con el número ya normalizado.
   *
   * NO ENVÍA NADA: el enlace wa.me solo admite texto, así que el PDF lo adjunta a mano quien
   * manda. El texto sale de la MISMA plantilla del correo — con dos armados, en seis meses dicen
   * cosas distintas.
   */
  mensajeWhatsApp(id: string, telefono: string): Promise<MensajeWhatsApp> {
    return apiFetch<MensajeWhatsApp>(`/cxp/documentos/${id}/comprobante/whatsapp`, {
      method: "GET",
      query: { telefono },
    });
  },
  /** La bitácora de envíos de ese comprobante, del más reciente al más viejo. */
  enviosComprobante(id: string): Promise<EnvioComprobante[]> {
    return apiFetch<EnvioComprobante[]>(`/cxp/documentos/${id}/comprobante/envios`, { method: "GET" });
  },

  // --- La carpeta entera de una corrida ---
  /**
   * Cruza los NOMBRES de los archivos contra la cartera, sin subir nada.
   *
   * Solo los nombres a propósito: el código de pago viaja en el nombre, así que para decidir no
   * hace falta el contenido. Cien nombres son unos kilobytes en vez de treinta megas, y quien
   * bautizó mal un archivo lo corrige antes de esperar la subida.
   */
  previsualizarCarpeta(nombres: string[]): Promise<PreviewCarpeta> {
    return apiFetch<PreviewCarpeta>("/cxp/comprobantes/carpeta/previsualizar", {
      method: "POST",
      json: { nombres },
    });
  },
  /**
   * Sube los archivos y los reparte. El servidor vuelve a cruzar: a qué factura va cada uno NO
   * viaja en la petición, porque entonces bastaría con cambiarlo para pegarle a una factura el
   * recibo de otra.
   */
  adjuntarCarpeta(archivos: File[]): Promise<ResultadoAdjuntarCarpeta> {
    const fd = new FormData();
    for (const a of archivos) fd.append("archivos", a);
    return apiFetch<ResultadoAdjuntarCarpeta>("/cxp/comprobantes/carpeta", { method: "POST", raw: fd });
  },
  /** El control inverso: de lo que ya se pagó, qué tiene recibo y qué no. */
  pagosConRecibo(opts: { lote?: string; soloFaltantes?: boolean } = {}): Promise<PagosConRecibo> {
    return apiFetch<PagosConRecibo>("/cxp/comprobantes/pagos", {
      method: "GET",
      query: { lote: opts.lote || undefined, faltantes: opts.soloFaltantes ? 1 : undefined },
    });
  },

  // --- Clasificación de gasto ---
  /** Asigna concepto/clasificación/subclasificación de gasto (pasar "" para dejar sin asignar). */
  clasificar(id: string, conceptoId: string, clasificacionId: string, subclasificacionId = ""): Promise<Documento> {
    return apiFetch<Documento>(`/cxp/documentos/${id}/clasificacion`, {
      method: "PATCH",
      json: {
        concepto_id: conceptoId || undefined,
        clasificacion_id: clasificacionId || undefined,
        subclasificacion_id: subclasificacionId || undefined,
      },
    });
  },
  /** Aplica la misma clasificación de gasto (3 niveles) a un lote de documentos. */
  clasificarMasivo(ids: string[], conceptoId: string, clasificacionId: string, subclasificacionId = ""): Promise<ResultadoMasivo> {
    return apiFetch<ResultadoMasivo>("/cxp/documentos/clasificar-masivo", {
      method: "POST",
      json: {
        ids,
        concepto_id: conceptoId || undefined,
        clasificacion_id: clasificacionId || undefined,
        subclasificacion_id: subclasificacionId || undefined,
      },
    });
  },
  /** Lista las subclasificaciones (3er nivel), opcionalmente de una clasificación. */
  subclasificaciones(clasificacionId?: string): Promise<Subclasificacion[]> {
    return apiFetch<Subclasificacion[]>("/cxp/catalogo/subclasificaciones", {
      method: "GET",
      query: { clasificacion_id: clasificacionId || undefined },
    });
  },
  /** Crea una subclasificación bajo una clasificación (idempotente por nombre). */
  crearSubclasificacion(clasificacionId: string, nombre: string): Promise<Subclasificacion> {
    return apiFetch<Subclasificacion>("/cxp/catalogo/subclasificaciones", {
      method: "POST",
      json: { clasificacion_id: clasificacionId, nombre },
    });
  },

  // --- Catálogo de gasto: la puerta de Contabilidad (permiso cxp.catalogo) ---
  //
  // El catálogo es UNO y vive en Bancos; estos endpoints son el otro acceso, con alcance recortado:
  // crear y renombrar, solo sobre lo visible para CxP. Apagar, fusionar y declarar la naturaleza
  // (el EBITDA) siguen siendo de `bancos.catalogo`. Lo creado acá nace visible para CxP.
  /** Abre un rubro de gasto nuevo. Nace visible para CxP: el backend no acepta otra cosa. */
  crearConceptoGasto(nombre: string): Promise<ConceptoCatalogo> {
    return apiFetch<ConceptoCatalogo>("/cxp/catalogo/conceptos", { method: "POST", json: { nombre } });
  },
  /** Renombra un rubro. 404 si no es de los visibles para CxP. */
  renombrarConceptoGasto(id: string, nombre: string): Promise<void> {
    return apiFetch<void>(`/cxp/catalogo/conceptos/${id}`, { method: "PATCH", json: { nombre } });
  },
  /** Cuelga una clasificación de un rubro visible para CxP. */
  crearClasificacionGasto(conceptoId: string, nombre: string): Promise<ClasificacionCatalogo> {
    return apiFetch<ClasificacionCatalogo>("/cxp/catalogo/clasificaciones", {
      method: "POST",
      json: { concepto_id: conceptoId, nombre },
    });
  },
  renombrarClasificacionGasto(id: string, nombre: string): Promise<void> {
    return apiFetch<void>(`/cxp/catalogo/clasificaciones/${id}`, { method: "PATCH", json: { nombre } });
  },
  /** Marca el tipo de factura (CXP/ANTICIPO/VIATICOS/REINTEGRO) de un lote. */
  tipoMasivo(ids: string[], tipo: TipoFactura): Promise<ResultadoMasivo> {
    return apiFetch<ResultadoMasivo>("/cxp/documentos/tipo-masivo", { method: "POST", json: { ids, tipo } });
  },

  // --- Trazabilidad y dashboard ---
  /** Línea de tiempo (auditoría) de un documento. */
  historial(id: string): Promise<{ eventos: EventoHistorial[] }> {
    return apiFetch<{ eventos: EventoHistorial[] }>(`/cxp/documentos/${id}/historial`, { method: "GET" });
  },
  /** KPIs ejecutivos del módulo CxP de la empresa activa. */
  /** Tablero de CxP. El período (selector global) manda sobre el MOVIMIENTO; la cartera es a hoy. */
  dashboard(periodo: string): Promise<DashboardCxp> {
    return apiFetch<DashboardCxp>("/cxp/dashboard", { method: "GET", query: { periodo } });
  },
  /** Resumen por fase de la Bandeja (conteo + monto por pestaña). */
  bandeja(): Promise<{ fases: FaseBandeja[] | null }> {
    return apiFetch<{ fases: FaseBandeja[] | null }>("/cxp/bandeja", { method: "GET" });
  },


  // --- Recepción de facturas por buzón de correo ---
  /** La bandeja de lo que llegó por correo, con el resumen y la cola de errores. */
  recepciones(filtros: FiltrosRecepcion = {}): Promise<BandejaRecepcion> {
    const p = new URLSearchParams();
    if (filtros.estado) p.set("estado", filtros.estado);
    if (filtros.q) p.set("q", filtros.q);
    if (filtros.desde) p.set("desde", filtros.desde);
    if (filtros.hasta) p.set("hasta", filtros.hasta);
    if (filtros.buzon) p.set("buzon", filtros.buzon);
    if (filtros.tipo_documento) p.set("tipo_documento", filtros.tipo_documento);
    if (filtros.limite) p.set("limite", String(filtros.limite));
    const qs = p.toString();
    return apiFetch<BandejaRecepcion>("/cxp/recepciones" + (qs ? "?" + qs : ""));
  },
  /** Reprocesa una recepción PARQUEADA con el XML que ya está guardado. */
  reintentarRecepcion(id: string): Promise<ResultadoRecepcion> {
    return apiFetch<ResultadoRecepcion>(`/cxp/recepciones/${id}/reintentar`, { method: "POST" });
  },
  /**
   * Descarga el XML o el PDF originales del comprobante recibido.
   *
   * Va por `apiFetch` con `blob` y no por un <a href>: la ruta exige el Bearer de la sesión, así
   * que un enlace directo daría 401.
   */
  descargarArchivoRecepcion(id: string, cual: "xml" | "pdf"): Promise<Blob> {
    return apiFetch<Blob>(`/cxp/recepciones/${id}/archivo?cual=${cual}`, { method: "GET", blob: true });
  },

  // --- Buzones de recepción (configuración) ---
  fuentes(): Promise<FuentesResponse> {
    return apiFetch<FuentesResponse>("/cxp/fuentes");
  },
  /** Da de alta un buzón. La respuesta trae el token EN CLARO: es la única vez que se puede ver. */
  crearFuente(nombre: string, correo: string): Promise<FuenteCreada> {
    return apiFetch<FuenteCreada>("/cxp/fuentes", { method: "POST", json: { nombre, correo } });
  },
  /** Nueva credencial: el token viejo deja de servir de inmediato. */
  rotarTokenFuente(id: string): Promise<{ token: string }> {
    return apiFetch<{ token: string }>(`/cxp/fuentes/${id}/rotar`, { method: "POST" });
  },
  cambiarEstadoFuente(id: string, activo: boolean): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/cxp/fuentes/${id}`, { method: "PATCH", json: { activo } });
  },

  // --- Importador de facturación (Excel) ---
  /** Sube el .xlsx y devuelve el preview (marca duplicados y proveedores nuevos). No crea nada. */
  previsualizarImportacion(archivo: File): Promise<PreviewImportacion> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<PreviewImportacion>("/cxp/importaciones", { method: "POST", raw: fd });
  },
  /** Confirma la importación: crea documentos nuevos y da de alta proveedores faltantes. */
  confirmarImportacion(archivo: File): Promise<ResultadoImportacion> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<ResultadoImportacion>("/cxp/importaciones/confirmar", { method: "POST", raw: fd });
  },

  // ── Responsabilidades mensuales (mig 0082) ──────────────────────────────────────────────────
  /** El VISOR: la factura ya interpretada desde el XML que guarda la recepción. */
  comprobanteRecepcion(id: string): Promise<VistaComprobante> {
    return apiFetch<VistaComprobante>(`/cxp/recepciones/${id}/comprobante`, { method: "GET" });
  },

  responsabilidades(filtros: FiltrosResponsabilidades = {}): Promise<Responsabilidad[]> {
    return apiFetch<Responsabilidad[]>("/cxp/responsabilidades", { method: "GET", query: { ...filtros } });
  },
  responsabilidad(id: string): Promise<Responsabilidad> {
    return apiFetch<Responsabilidad>(`/cxp/responsabilidades/${id}`, { method: "GET" });
  },
  crearResponsabilidad(input: ResponsabilidadInput): Promise<Responsabilidad> {
    return apiFetch<Responsabilidad>("/cxp/responsabilidades", { method: "POST", json: input });
  },
  actualizarResponsabilidad(id: string, input: ResponsabilidadInput): Promise<Responsabilidad> {
    return apiFetch<Responsabilidad>(`/cxp/responsabilidades/${id}`, { method: "PUT", json: input });
  },
  cambiarEstadoResponsabilidad(id: string, estado: EstadoResponsabilidad, motivo: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/cxp/responsabilidades/${id}/estado`, { method: "POST", json: { estado, motivo } });
  },
  /** La pantalla «El mes»: encabezado, filas con semáforo y lo que nadie abrió. */
  mesDeResponsabilidades(periodo: string): Promise<VistaDelMes> {
    return apiFetch<VistaDelMes>("/cxp/responsabilidades/mes", { method: "GET", query: { periodo } });
  },
  /** La lista corta: solo las que la persona lleva. No pide permiso de módulo. */
  misResponsabilidades(periodo: string): Promise<PeriodoResponsabilidad[]> {
    return apiFetch<PeriodoResponsabilidad[]>("/cxp/responsabilidades/mias", { method: "GET", query: { periodo } });
  },
  /** Qué va a hacer «Abrir el mes» ANTES de hacerlo, con lo que queda afuera explicado. */
  planDelMes(periodo: string): Promise<PlanDelMes> {
    return apiFetch<PlanDelMes>("/cxp/responsabilidades/mes/plan", { method: "GET", query: { periodo } });
  },
  /** `esperadas` es el total que la persona vio: si el plan cambió, el servidor se detiene. */
  abrirMes(periodo: string, esperadas: number): Promise<PlanDelMes> {
    return apiFetch<PlanDelMes>("/cxp/responsabilidades/mes/abrir", { method: "POST", json: { periodo, esperadas } });
  },
  cerrarPeriodo(id: string, cierre: CierrePeriodo): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/cxp/responsabilidades/periodos/${id}/cerrar`, { method: "POST", json: cierre });
  },
  reabrirPeriodo(id: string, motivo: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/cxp/responsabilidades/periodos/${id}/reabrir`, { method: "POST", json: { motivo } });
  },
  bitacoraDelPeriodo(id: string): Promise<LineaDeBitacora[]> {
    return apiFetch<LineaDeBitacora[]>(`/cxp/responsabilidades/periodos/${id}/bitacora`, { method: "GET" });
  },

  // ── El calendario de días hábiles (mig 0143) ──
  feriados(): Promise<EstadoDelCalendario> {
    return apiFetch<EstadoDelCalendario>("/cxp/feriados", { method: "GET" });
  },

  crearFeriado(input: FeriadoInput): Promise<{ id: string }> {
    return apiFetch<{ id: string }>("/cxp/feriados", { method: "POST", json: input });
  },

  eliminarFeriado(id: string): Promise<void> {
    return apiFetch<void>(`/cxp/feriados/${id}`, { method: "DELETE" });
  },

  // ── Los recordatorios por correo (mig 0144) ──
  recordatorios(): Promise<EstadoRecordatorios> {
    return apiFetch<EstadoRecordatorios>("/cxp/recordatorios", { method: "GET" });
  },

  encenderRecordatorios(encendido: boolean): Promise<{ encendido: boolean }> {
    return apiFetch<{ encendido: boolean }>("/cxp/recordatorios/encendido", {
      method: "PUT",
      json: { encendido },
    });
  },

  /** Manda ahora los avisos que correspondan a hoy. No puede duplicar: lo ya enviado se omite. */
  correrRecordatorios(): Promise<ResultadoRecordatorios> {
    return apiFetch<ResultadoRecordatorios>("/cxp/recordatorios/correr", { method: "POST" });
  },

  // ── La apertura automática del mes (mig 0145) ──
  aperturaAutomatica(): Promise<EstadoApertura> {
    return apiFetch<EstadoApertura>("/cxp/apertura-automatica", { method: "GET" });
  },

  encenderApertura(encendido: boolean): Promise<{ encendido: boolean }> {
    return apiFetch<{ encendido: boolean }>("/cxp/apertura-automatica/encendido", {
      method: "PUT",
      json: { encendido },
    });
  },

  /** Abre ahora el mes en curso si falta. No crea nada de más: la base impide filas repetidas. */
  correrApertura(): Promise<ResultadoApertura> {
    return apiFetch<ResultadoApertura>("/cxp/apertura-automatica/correr", { method: "POST" });
  },

  /**
   * Archiva una factura que ya se pagó por FUERA del banco (mig 0102).
   *
   * Queda en LIQUIDADA con el medio guardado, no en PAGADO: una factura en PAGADO entra en la
   * partida conciliatoria del tablero y esta nunca conciliaría, porque no hay débito con huella
   * que la respalde.
   *
   * Si la factura estaba en un corte, sale de él — y la respuesta lo dice, porque es un efecto
   * sobre el trabajo de otra persona.
   */
  cerrarPorOtroMedio(
    documentoId: string,
    medio: MedioPagoAlterno,
    motivo: string,
    valeId?: string,
  ): Promise<{ documento: Documento; salio_de_un_lote: boolean }> {
    return apiFetch<{ documento: Documento; salio_de_un_lote: boolean }>(
      `/cxp/documentos/${documentoId}/cerrar-otro-medio`,
      { method: "POST", json: { medio, motivo, vale_id: valeId ?? "" } },
    );
  },
};

// ── Responsabilidades mensuales: tipos ─────────────────────────────────────────────────────────
//
// Todo el resto del módulo describe LO QUE LLEGÓ. Esto describe LO QUE SE ESPERA, que es lo que
// permite ver un olvido: hoy, olvidar significa no crear la factura, y no crear la factura
// significa que la obligación nunca existió para el sistema.

export type EstadoResponsabilidad = "ACTIVA" | "SUSPENDIDA" | "FINALIZADA";
export type TipoResponsabilidad = "PAGO" | "TRAMITE";
export type Periodicidad = "MENSUAL" | "BIMENSUAL" | "TRIMESTRAL" | "SEMESTRAL" | "ANUAL";
export type MontoTipo = "FIJO" | "VARIABLE";
export type RespaldoTipo = "CONTRATO" | "ACTA" | "CORREO" | "VERBAL" | "NINGUNO";
export type EstadoPeriodo = "PENDIENTE" | "CUMPLIDA" | "NO_APLICA";
export type PruebaCumplimiento = "FACTURA" | "MOVIMIENTO" | "ACUSE";

/**
 * El semáforo lo calcula el servidor al leer; nunca se guarda. SIN_DATO es la guarda de
 * honestidad: cuando el banco no está importado hasta el día de vencimiento, el sistema no puede
 * afirmar que algo está vencido, así que no lo afirma.
 */
export type Semaforo =
  | "CUMPLIDA"
  | "NO_APLICA"
  | "SIN_DATO"
  | "VENCIDA"
  | "POR_VENCER"
  | "AL_DIA"
  | "SIN_ABRIR";

export interface FiltrosResponsabilidades {
  estado?: EstadoResponsabilidad;
  tipo?: TipoResponsabilidad;
  q?: string;
}

export interface Responsabilidad {
  id: string;
  nombre: string;
  /** Texto libre: el arrendante de palabra no está en el maestro de proveedores. */
  contraparte: string;
  proveedor_id?: string;
  proveedor_nombre?: string;
  tipo: TipoResponsabilidad;
  periodicidad: Periodicidad;
  dia_vencimiento: number;
  mes_ancla?: number;
  moneda: "CRC" | "USD";
  /** Dinero como texto: un número en coma flotante pierde centavos en el camino. */
  monto_esperado: string;
  monto_tipo: MontoTipo;
  respaldo_tipo: RespaldoTipo;
  respaldo_archivo?: string;
  espera_factura: boolean;
  deducible: boolean;
  clasificacion_id?: string;
  clasificacion_nombre?: string;
  departamento_id?: string;
  departamento_nombre?: string;
  estado: EstadoResponsabilidad;
  motivo_estado?: string;
  notas?: string;
  titular_id?: string;
  titular_nombre?: string;
  suplente_id?: string;
  suplente_nombre?: string;
  /**
   * Qué hacer cuando el vencimiento cae sábado, domingo o feriado (mig 0143).
   *
   * Va por acuerdo y no por sistema porque no hay una sola respuesta correcta: la CCSS se
   * adelanta porque el plazo legal no se corre por el fin de semana, un alquiler se puede pagar
   * el lunes. Lo declarado antes de la 0143 quedó en NINGUNA y no cambió de fecha.
   */
  convencion_dia_habil: ConvencionDiaHabil;
  creado_en: string;
}

export type ConvencionDiaHabil = "NINGUNA" | "ANTERIOR" | "SIGUIENTE";

export interface ResponsabilidadInput {
  nombre: string;
  contraparte: string;
  proveedor_id?: string;
  tipo?: TipoResponsabilidad;
  periodicidad?: Periodicidad;
  dia_vencimiento: number;
  mes_ancla?: number;
  moneda?: "CRC" | "USD";
  monto_esperado?: string;
  monto_tipo?: MontoTipo;
  respaldo_tipo?: RespaldoTipo;
  respaldo_archivo?: string;
  espera_factura?: boolean;
  deducible?: boolean;
  clasificacion_id?: string;
  departamento_id?: string;
  notas?: string;
  titular_id?: string;
  suplente_id?: string;
  convencion_dia_habil?: ConvencionDiaHabil;
}

export interface PeriodoResponsabilidad {
  id: string;
  responsabilidad_id: string;
  nombre: string;
  contraparte: string;
  periodo: string;
  vence_en: string;
  /**
   * El día tal como se declaró, antes de correrlo al día hábil (mig 0143). Viaja al lado de
   * `vence_en` para poder explicar una fecha que no es la que alguien escribió; cuando no hubo
   * corrimiento, las dos son iguales.
   */
  vence_nominal: string;
  monto_esperado: string;
  moneda: "CRC" | "USD";
  monto_tipo: MontoTipo;
  estado: EstadoPeriodo;
  cumplida_con?: PruebaCumplimiento;
  documento_id?: string;
  movimiento_id?: string;
  acuse_archivo?: string;
  motivo?: string;
  respaldo_tipo?: RespaldoTipo;
  deducible: boolean;
  titular_nombre?: string;
  suplente_nombre?: string;
  cerrado_por_nombre?: string;
  cerrado_en?: string;
  semaforo: Semaforo;
  /**
   * Cuántas veces este mes se cerró y se volvió a abrir (mig 0142).
   *
   * Es lo que hace que la fila se vea DISTINTA de una que nunca se cerró. Antes un mes con un ida
   * y vuelta encima era indistinguible de uno intacto, y la corrección quedaba invisible.
   */
  veces_reabierto: number;
  /** Positivo cuando ya venció. Lo calcula el servidor: la zona horaria del navegador lo corre un día. */
  dias_de_atraso: number;
}

/**
 * Una vez que el mes cambió de manos (mig 0142). No se pisa ni se borra: corregir un cierre
 * agrega una línea, no altera la anterior.
 */
export interface LineaDeBitacora {
  id: string;
  accion: "CUMPLIDA" | "NO_APLICA" | "REABIERTA";
  cumplida_con?: PruebaCumplimiento;
  motivo?: string;
  usuario_nombre?: string;
  /** `YYYY-MM-DD HH:MM` en el reloj de Costa Rica: dos reaperturas del mismo día se distinguen por la hora. */
  cuando: string;
}

export interface ResumenDelMes {
  periodo: string;
  /** Activas que tocan este mes y NO tienen fila: el número que delata que nadie abrió el mes. */
  sin_abrir: number;
  pendiente: number;
  por_vencer: number;
  vencida: number;
  sin_dato: number;
  cumplida: number;
  no_aplica: number;
  monto_esperado: string;
  monto_vencido: string;
  /** Hasta cuándo alcanzan los datos del banco. Sin esto, «SIN DATO» parece un error del sistema. */
  banco_hasta?: string;
}

export interface VistaDelMes {
  resumen: ResumenDelMes;
  filas: PeriodoResponsabilidad[];
  sin_abrir: Responsabilidad[];
}

export interface MotivoAfuera {
  razon: string;
  cuantas: number;
  nombres: string[];
}

export interface PlanDelMes {
  periodo: string;
  va_a_crear: number;
  ya_estaban: number;
  monto_esperado: string;
  /** Lo que queda afuera, agrupado por razón: «38 de 41» sin explicar las 3 no le sirve a nadie. */
  afuera: MotivoAfuera[];
  /** Las fechas que NO quedan donde dice el acuerdo. Se avisan ANTES de escribirlas. */
  corridas: FechaCorrida[];
  /** Las que caen en día no hábil y NO se mueven: el acuerdo lo pidió, o faltan feriados del año. */
  avisos_de_calendario: FechaCorrida[];
}

export interface FechaCorrida {
  nombre: string;
  declara: string;
  queda: string;
  motivo: string;
}

/** Un día no laborable: del país (lo ven las tres empresas) o propio de una (mig 0143). */
export interface Feriado {
  id: string;
  empresa_id?: string;
  fecha: string;
  nombre: string;
  /** Si NO se puede mover plata ese día. Solo los bancarios corren fechas de vencimiento. */
  bancario: boolean;
  del_pais: boolean;
  /** Resuelto en el servidor: calcularlo acá lo corre un día según la zona horaria del equipo. */
  dia_semana: string;
}

export interface EstadoDelCalendario {
  feriados: Feriado[];
  anios: number[];
  hasta_anio: number;
  /**
   * El año que viene no tiene feriados cargados. Importa porque sin ese aviso el primer enero
   * sin calendario pasa inadvertido y las fechas dejan de correrse EN SILENCIO.
   */
  falta_el_proximo_anio: boolean;
}

/** Las tres clases de aviso que el sistema manda (mig 0144). */
export type ClaseRecordatorio = "SEMANAL" | "POR_VENCER" | "VENCIDA";

export interface RecordatorioEnviado {
  id: string;
  clase: ClaseRecordatorio;
  usuario: string;
  email?: string;
  dia: string;
  cuantas: number;
  /** Vacío = salió bien. Con texto = se intentó y falló; ese día ya no se reintenta. */
  error?: string;
  enviado_en: string;
}

export interface EstadoRecordatorios {
  encendido: boolean;
  historial: RecordatorioEnviado[];
}

/** A quién le tocaba un aviso y no se le pudo mandar porque su ficha no tiene correo. */
export interface SinCorreoRecordatorio {
  clase: ClaseRecordatorio;
  usuario_id: string;
  nombre: string;
  cuantas: number;
}

export interface ResultadoRecordatorios {
  dia: string;
  enviados: number;
  /** Ya habían salido hoy. No es un fallo: es el candado contra el correo repetido. */
  omitidos: number;
  fallidos: number;
  sin_correo: SinCorreoRecordatorio[];
  /** Hoy es el primer día hábil de la semana, así que tocaba el resumen. */
  resumen: boolean;
}

/** Una vez que el SISTEMA abrió un mes (mig 0145). */
export interface AperturaDelMes {
  periodo: string;
  cuantas: number;
  abierto_en: string;
}

export interface EstadoApertura {
  encendido: boolean;
  historial: AperturaDelMes[];
}

export interface ResultadoApertura {
  periodo: string;
  creadas: number;
  /** El mes ya tenía todas sus filas. No es un fallo: es el caso normal. */
  ya_estaba: boolean;
  apagada: boolean;
}

export interface FeriadoInput {
  fecha: string;
  nombre: string;
  solo_esta_empresa?: boolean;
  bancario?: boolean;
}

export interface CierrePeriodo {
  estado: Exclude<EstadoPeriodo, "PENDIENTE">;
  cumplida_con?: PruebaCumplimiento;
  documento_id?: string;
  movimiento_id?: string;
  acuse_archivo?: string;
  motivo?: string;
}

// ── EL VISOR DEL COMPROBANTE ───────────────────────────────────────────────────────────────────
//
// La factura ya interpretada, para poder VER qué se compró. Se arma en el servidor a partir del
// XML que la recepción guarda: parsearlo en el navegador perdería el ISO-8859-1 en que emite
// Hacienda (convirtiendo «SEÑOR» en basura sin avisar) y mostraría solo el primero cuando el
// archivo trae varios comprobantes pegados.
//
// TODO monto viaja como STRING tal como vino del XML. Cadena vacía significa EL ELEMENTO NO VINO,
// y es distinto de "0": no usar toNumber() para decidir si mostrar un campo, porque devuelve 0
// para los dos casos.

/** COMPROBANTE = se puede pintar · DESCONOCIDO = no es un comprobante · SIN_XML = ya no se conserva. */
export type ModoVisor = "COMPROBANTE" | "DESCONOCIDO" | "SIN_XML";

export interface ImpuestoComprobante {
  codigo: string;
  /** El PORCENTAJE, tomado del propio XML. Vacío si el comprobante no lo declara. */
  tarifa: string;
  /** El código de catálogo, CRUDO: no hay tabla oficial para traducirlo sin inventar. */
  codigo_tarifa: string;
  monto: string;
}

export interface DescuentoComprobante {
  monto: string;
  codigo: string;
  /** Tal como lo escribió el emisor en el XML ("Descuento al cliente"). */
  naturaleza: string;
}

export interface LineaComprobante {
  numero: string;
  detalle: string;
  cabys: string;
  /** El código del proveedor: es el que sirve para cotejar contra inventario. */
  codigo_comercial: string;
  cantidad: string;
  unidad_medida: string;
  precio_unitario: string;
  monto_total: string;
  descuentos: DescuentoComprobante[];
  subtotal: string;
  base_imponible: string;
  /** Repetible: así es como UNA línea lleva más de una tarifa. */
  impuestos: ImpuestoComprobante[];
  monto_total_linea: string;
}

export interface ParteComprobante {
  nombre: string;
  nombre_comercial?: string;
  tipo_identificacion?: string;
  identificacion: string;
}

export interface MedioPagoComprobante {
  tipo: string;
  monto: string;
}

export interface Comprobante {
  tipo: string;
  tipo_nombre: string;
  version: string;
  clave: string;
  /** 50 dígitos exactos. Si es false, NO cortar la clave por posiciones fijas. */
  clave_valida: boolean;
  consecutivo: string;
  fecha_emision: string;
  condicion_venta: string;
  /** Vacía cuando el código no está entre los confirmados: ahí se muestra el código crudo. */
  condicion_venta_etiqueta: string;
  plazo_credito: string;
  emisor: ParteComprobante;
  /** null en un tiquete electrónico, que normalmente no trae receptor. */
  receptor: ParteComprobante | null;
  moneda: string;
  tipo_cambio: string;
  lineas: LineaComprobante[];
  /** El desglose por tarifa: LA respuesta a los «varios IVAs». */
  desglose: ImpuestoComprobante[];
  medios_pago: MedioPagoComprobante[];
  total_venta: string;
  total_descuentos: string;
  total_venta_neta: string;
  total_impuesto: string;
  total_otros_cargos: string;
  total_iva_devuelto: string;
  total_comprobante: string;
  total_gravado: string;
  total_exento: string;
  total_exonerado: string;
  /** Vacío = los números del comprobante cuadran. No se corrigió nada. */
  descuadre: string;
}

export interface VistaComprobante {
  modo: ModoVisor;
  /** Lo que el visor NO pudo leer, en palabras. Nunca null. */
  avisos: string[];
  /** Cuántos comprobantes MÁS traía el mismo archivo (normal: 0). */
  otros_en_el_archivo: number;
  comprobante: Comprobante | null;
}

// ─────────────────────────────────────────────────────────────────────────────
// Análisis de gasto por ítem (CABYS) — 9-oct-2026
//
// Todo el detalle de qué se compra vive en el XML de Hacienda, línea por línea. El parser ya lo
// leía y el visor lo mostraba de a una factura; lo que faltaba era guardarlo para poder mirarlo
// a través de todas. Estos tipos son el espejo de `internal/cxp/gasto.go`.
// ─────────────────────────────────────────────────────────────────────────────

/** Un ítem del gasto: un código CABYS con todo lo que se le compró. */
export interface ItemGasto {
  cabys: string;
  /** La descripción que MÁS usaron los proveedores para este código, no una etiqueta del sistema. */
  descripcion: string;
  descripciones: number;
  gasto_crc: string;
  lineas: number;
  facturas: number;
  proveedores: number;
  unidad: string;
  /** Con más de una unidad de medida, los precios vienen vacíos: no se pueden comparar. */
  unidades: number;
  cantidad: string;
  precio_min: string;
  precio_max: string;
  precio_ultimo: string;
  /** (máx − mín) / mín × 100. Vacío cuando no hay con qué comparar. */
  variacion_pct: string;
  ultima_compra: string;
  /** Líneas de facturas en otra moneda SIN tipo de cambio: no entraron en el monto. */
  sin_convertir: number;
}

/** Una compra concreta de un ítem. */
export interface CompraDeItem {
  fecha: string;
  proveedor: string;
  proveedor_id: string;
  documento_id: string;
  consecutivo: string;
  detalle: string;
  moneda: string;
  cantidad: string;
  unidad: string;
  precio_unitario: string;
  total: string;
}

/**
 * Sobre QUÉ PARTE del gasto se está hablando.
 *
 * Es lo primero que se pinta y no una nota al pie: una lista hecha con el 2 % de las facturas es
 * verdadera y a la vez engañosa si nadie dice que es el 2 %.
 */
export interface CoberturaGasto {
  facturas: number;
  facturas_con_detalle: number;
  monto_total: string;
  monto_con_detalle: string;
  porcentaje_monto: string;
  /** Facturas que entraron por el buzón, con su XML ya guardado, y sin detalle: se rellenan sin subir nada. */
  pendientes_de_relleno: number;
  lineas_sin_cabys: number;
  lineas_sin_convertir: number;
}

export interface AnalisisGasto {
  cobertura: CoberturaGasto;
  items: ItemGasto[];
  /** La suma de TODOS los ítems del filtro, no solo de los que se devuelven. */
  total: string;
  items_total: number;
}

/** Una línea de factura ya guardada. */
export interface LineaFactura {
  linea: number;
  numero_linea: string;
  cabys: string;
  codigo_comercial: string;
  detalle: string;
  unidad_medida: string;
  cantidad: string;
  precio_unitario: string;
  descuento: string;
  impuesto: string;
  total: string;
}

/** Un XML que no terminó en ninguna factura, con el motivo en palabras. */
export interface XMLSinDestino {
  nombre: string;
  clave?: string;
  motivo: string;
}

export interface FacturaConDetalle {
  documento_id: string;
  consecutivo: string;
  proveedor: string;
  clave: string;
  lineas: number;
  reemplazo: boolean;
}

export interface ResultadoDetalleCarga {
  archivos: number;
  comprobantes: number;
  facturas: number;
  lineas: number;
  reemplazos: number;
  cargadas: FacturaConDetalle[];
  /** Facturas que existen en Hacienda y NO en el sistema. Es el hallazgo, no el descarte. */
  sin_factura: XMLSinDestino[];
  problemas: XMLSinDestino[];
}

export interface FiltrosGasto {
  desde?: string;
  hasta?: string;
  proveedor_id?: string;
  q?: string;
  limite?: number;
}

export const gastoApi = {
  /** La lista de todo lo que se compra, por CABYS, con la cobertura adelante. */
  analisis(f: FiltrosGasto = {}): Promise<AnalisisGasto> {
    return apiFetch<AnalisisGasto>("/cxp/gasto", {
      method: "GET",
      query: {
        desde: f.desde || undefined,
        hasta: f.hasta || undefined,
        proveedor_id: f.proveedor_id || undefined,
        q: f.q || undefined,
        limite: f.limite || undefined,
      },
    });
  },
  /** Cada compra de un ítem, de la más reciente a la más vieja. */
  compras(cabys: string, f: FiltrosGasto = {}): Promise<{ compras: CompraDeItem[] }> {
    return apiFetch<{ compras: CompraDeItem[] }>(`/cxp/gasto/${encodeURIComponent(cabys)}`, {
      method: "GET",
      query: {
        desde: f.desde || undefined,
        hasta: f.hasta || undefined,
        proveedor_id: f.proveedor_id || undefined,
        q: f.q || undefined,
      },
    });
  },
  /** Cuántas facturas ya recibidas se pueden rellenar, y el parte de una corrida. */
  rellenarDesdeRecepcion(): Promise<ResultadoRelleno> {
    return apiFetch<ResultadoRelleno>("/cxp/detalle/desde-recepcion", { method: "POST" });
  },
  /** El detalle guardado de UNA factura. */
  lineasDeDocumento(id: string): Promise<{ lineas: LineaFactura[] }> {
    return apiFetch<{ lineas: LineaFactura[] }>(`/cxp/documentos/${id}/lineas`, { method: "GET" });
  },
  /**
   * Sube los XML y reparte el detalle. El emparejamiento lo hace el SERVIDOR por la clave que
   * viene DENTRO de cada archivo: a qué factura va cada uno no viaja en la petición, porque
   * entonces bastaría con cambiarlo para colgarle a una factura el detalle de otra.
   */
  cargarXML(archivos: File[]): Promise<ResultadoDetalleCarga> {
    const fd = new FormData();
    for (const a of archivos) fd.append("archivos", a);
    return apiFetch<ResultadoDetalleCarga>("/cxp/detalle/xml", { method: "POST", raw: fd });
  },
};

// ─────────────────────────────────────────────────────────────────────────────
// El candado del contado y su llave (mig 0097)
//
// Una factura que el comprobante declara «contado» nace bloqueada para pago: suele estar ya
// pagada por caja chica, y pagarla otra vez por banco saca el gasto dos veces. Cuando el emisor
// se equivocó —escribe «contado» por costumbre pero el convenio es a crédito— hay que poder
// levantarlo, dejando constancia de quién lo hizo y por qué.
// ─────────────────────────────────────────────────────────────────────────────

/** Una factura trancada por el candado del contado. */
export interface FacturaDeContado {
  documento_id: string;
  consecutivo: string;
  fecha_emision: string;
  total: string;
  moneda: string;
  /** Por qué quedó trancada (el motivo que escribió el importador). */
  motivo: string;
}

export interface FacturaLiberada {
  documento_id: string;
  consecutivo: string;
  proveedor: string;
  total: string;
  moneda: string;
}

export interface ResultadoLiberacion {
  liberadas: FacturaLiberada[];
  /** id → por qué no se pudo. Vacío si entraron todas. */
  no_se_pudo: Record<string, string>;
  /**
   * La ficha quedó lista para que las PRÓXIMAS facturas de ese proveedor no nazcan bloqueadas.
   *
   * Se informa siempre que se haya pedido, porque gobierna todas sus facturas futuras y no solo
   * las que se acaban de liberar.
   */
  proveedor_configurado: boolean;
  /** Qué quedó configurado, en palabras, para el mensaje de confirmación. */
  que_se_configuro?: string;
}

export const candadoApi = {
  /** Lo que quedó trancado para un proveedor. Se consulta al abrir su ficha. */
  bloqueadas(proveedorId: string): Promise<{ facturas: FacturaDeContado[] }> {
    return apiFetch<{ facturas: FacturaDeContado[] }>(`/cxp/proveedores/${proveedorId}/bloqueadas`, {
      method: "GET",
    });
  },
  /**
   * Levanta el candado de las facturas elegidas. El motivo es obligatorio y queda guardado en
   * cada una: es lo único que permite reconstruir, meses después, quién autorizó pagarlas por
   * banco y con qué argumento.
   */
  liberar(
    proveedorId: string,
    documentoIds: string[],
    motivo: string,
    /**
     * Dejar la ficha lista para que las PRÓXIMAS no nazcan bloqueadas. Va en true por defecto:
     * si se llegó a liberar facturas de un proveedor es porque su condición declarada está mal,
     * y eso no cambia de una factura a otra.
     */
    configurarProveedor = true,
  ): Promise<ResultadoLiberacion> {
    return apiFetch<ResultadoLiberacion>(`/cxp/proveedores/${proveedorId}/liberar`, {
      method: "POST",
      json: {
        documento_ids: documentoIds,
        motivo,
        configurar_proveedor: configurarProveedor,
      },
    });
  },
};

/**
 * El parte de una corrida de relleno del detalle desde los XML ya recibidos.
 *
 * `ilegibles` y `sin_lineas` se cuentan aparte de `faltan` a propósito: no son «todavía no se
 * procesaron» sino «no hay nada que sacarles», y si se mezclaran el contador nunca bajaría a cero
 * y parecería que el relleno no avanza.
 */
export interface ResultadoRelleno {
  procesadas: number;
  facturas: number;
  lineas: number;
  ilegibles: number;
  sin_lineas: number;
  /** Cuántas quedan para la próxima corrida. 0 = terminó. */
  faltan: number;
}
