/**
 * Dominio del módulo CxP en el frontend: flujo de estados, etiquetas y tonos de
 * badge, y la matriz de aprobación por monto.
 *
 * IMPORTANTE: la matriz de aprobación y los roles habilitados son ESPEJO de
 * `backend/internal/cxp/aprobacion.go` y `internal/server/router.go`. El backend
 * es la autoridad (aquí solo se muestra/gatea la UI); si cambian allá, actualizar
 * aquí. No inventar reglas nuevas.
 */

import type { BadgeTone } from "@/components/ui";
import type { EstadoDocumento } from "@/api/cxp";
import type { Moneda } from "@/lib/format";
import { formatMoneda } from "@/lib/format";

/** Orden lineal del flujo del documento CxP. */
export const FLUJO_ESTADOS: EstadoDocumento[] = [
  "RECIBIDO",
  "REVISADO",
  "VALIDADO_DEPTO",
  "APROBADO",
  "PROGRAMADO",
  "PAGADO",
  "CONCILIADO",
];

export const ETIQUETA_ESTADO: Record<EstadoDocumento, string> = {
  RECIBIDO: "Recibido",
  REVISADO: "Por validar (área)",
  VALIDADO_DEPTO: "Validado por el área",
  APROBADO: "Aprobado",
  PROGRAMADO: "Programado",
  PAGADO: "Pagado",
  CONCILIADO: "Conciliado",
  DENEGADO: "Denegado",
  ANULADO: "Anulado",
  LIQUIDADA: "Liquidada (sin pago)",
  REBOTADA: "Rebotada",
};

export const TONO_ESTADO: Record<EstadoDocumento, BadgeTone> = {
  RECIBIDO: "neutral",
  REVISADO: "pendiente",
  VALIDADO_DEPTO: "accent",
  APROBADO: "accent",
  PROGRAMADO: "pendiente",
  PAGADO: "accent",
  CONCILIADO: "positivo",
  DENEGADO: "negativo",
  ANULADO: "negativo",
  LIQUIDADA: "neutral",
  REBOTADA: "negativo",
};

/** Estados fuera del flujo lineal de pago (se muestran como pestañas aparte en el Flujo). */
export const ESTADOS_TERMINALES: EstadoDocumento[] = ["REBOTADA", "DENEGADO", "ANULADO", "LIQUIDADA"];

/** Etiquetas de los tipos de factura. */
export const ETIQUETA_TIPO: Record<string, string> = {
  CXP: "CxP",
  ANTICIPO: "Anticipo",
  VIATICOS: "Viáticos",
  REINTEGRO: "Reintegro",
  INTERNO: "Interno",
};

export const TIPOS_FACTURA = ["CXP", "ANTICIPO", "VIATICOS", "REINTEGRO", "INTERNO"] as const;

/**
 * Vía expresa (espejo de esViaExpresa del backend): documentos internos que gestiona
 * Contabilidad — anticipos, reintegros de caja chica y documentos internos. No requieren
 * validación de área: se aprueban directo con la matriz de firmas.
 */
export function esViaExpresa(tipo: string): boolean {
  return tipo === "ANTICIPO" || tipo === "REINTEGRO" || tipo === "INTERNO";
}

/**
 * Se puede cortar = el servidor la va a dejar entrar al lote de pago.
 *
 * Una factura bloqueada para pago no entra NUNCA, por más aprobada que esté: es lo que hace
 * `ProgramarAprobados` (`AND NOT bloqueado_para_pago`) y lo que reporta `motivosFueraDelLote`.
 * El caso típico es un viático, que ya se desembolsó y se archiva con «liquidar».
 *
 * TAMPOCO ENTRA LA QUE YA ESTÁ EN UN CORTE (16-dic-2026). `CrearLote` y «agregar al corte» usan
 * los dos la misma guarda —`estado = 'PROGRAMADO' AND lote_id IS NULL`—, así que una factura con
 * corte se cae sola y vuelve en la lista de `fuera` con «ya está en el lote #44». Antes de hoy el
 * caso no se podía dar en esta pantalla, porque la pestaña pedía las facturas SIN lote; desde que
 * la del corte en borrador se trabaja acá, sí.
 *
 * Esto NO reemplaza la verificación del servidor —la pantalla nunca decide quién cobra—, sirve
 * para no ofrecer un tilde que después se va a rechazar: el 25 de setiembre de 2026 se marcaron
 * tres bloqueadas y el corte entero se abortó.
 */
export function sePuedeCortar(d: { bloqueado_para_pago?: boolean; lote_numero?: string }): boolean {
  return !d.bloqueado_para_pago && !d.lote_numero;
}

/**
 * Por qué esta factura no se puede marcar, en una frase. `null` si sí se puede.
 *
 * Va al `title` y al `aria-label` del tilde: un checkbox deshabilitado sin motivo es la versión
 * silenciosa del error que esto viene a evitar. Nombra al proveedor porque quien lee el
 * `aria-label` no está viendo la fila.
 */
export function motivoNoCortable(d: {
  proveedor?: string;
  bloqueado_para_pago?: boolean;
  bloqueo_motivo?: string;
  lote_numero?: string;
}): string | null {
  if (d.bloqueado_para_pago) {
    return `${d.proveedor ?? "Esta factura"} no se puede cortar: ${d.bloqueo_motivo || "está bloqueada para pago"}`;
  }
  if (d.lote_numero) {
    return `${d.proveedor ?? "Esta factura"} ya está en el corte #${d.lote_numero}; se paga desde ahí`;
  }
  return null;
}

// Umbrales (CRC) — espejo de aprobacion.go.
export const UMBRAL_UN_APROBADOR = 1_000_000;
export const UMBRAL_DOS_APROBADOR = 5_000_000;

/** Cuántas firmas exige el monto y si una debe ser de Gerencia (espejo de backend). */
export function requisitoAprobacion(totalCRC: number): {
  requeridos: number;
  requiereGerencia: boolean;
} {
  if (totalCRC <= UMBRAL_UN_APROBADOR) return { requeridos: 1, requiereGerencia: false };
  if (totalCRC <= UMBRAL_DOS_APROBADOR) return { requeridos: 2, requiereGerencia: false };
  return { requeridos: 2, requiereGerencia: true };
}

/** Texto legible de la regla de aprobación para un monto. */
export function textoRequisitoAprobacion(totalCRC: number): string {
  const { requeridos, requiereGerencia } = requisitoAprobacion(totalCRC);
  if (requiereGerencia) {
    return "2 aprobaciones, una de ellas de Gerencia General (mancomunada).";
  }
  return requeridos === 1 ? "1 aprobación." : "2 aprobaciones.";
}

/** Etiquetas legibles de las acciones de auditoría (línea de tiempo). */
export const ETIQUETA_ACCION: Record<string, string> = {
  CREAR_DOCUMENTO: "Documento creado",
  CLASIFICAR_DOCUMENTO: "Clasificado (gasto)",
  TIPO_DOCUMENTO: "Tipo asignado",
  ASIGNAR_DEPARTAMENTO: "Departamento asignado",
  REVISAR_DOCUMENTO: "Revisado",
  VALIDAR_DEPTO: "Validado por el área (+ respaldo)",
  VALIDAR_ESCALADO: "Validado por escalamiento (Dirección)",
  DEVOLVER_DOCUMENTO: "Devuelto a Contabilidad",
  APROBAR_DOCUMENTO: "Aprobación registrada",
  // Facturas «de Contabilidad»: la excepción tiene que leerse en el histórico, no salir en crudo.
  MARCAR_CONTABILIDAD: "Marca de Contabilidad cambiada",
  APROBAR_DOCUMENTO_CONTABILIDAD: "Aprobada como de Contabilidad (sin validación de área)",
  MARCAR_PROVEEDOR_CONTABILIDAD: "Proveedor marcado como de Contabilidad",
  DESMARCAR_PROVEEDOR_CONTABILIDAD: "Proveedor ya no es de Contabilidad",
  MARCAR_CONCEPTO_CONTABILIDAD: "Concepto marcado como de Contabilidad",
  DESMARCAR_CONCEPTO_CONTABILIDAD: "Concepto ya no es de Contabilidad",
  MARCAR_CLASIFICACION_CONTABILIDAD: "Clasificación marcada como de Contabilidad",
  DESMARCAR_CLASIFICACION_CONTABILIDAD: "Clasificación ya no es de Contabilidad",
  PROGRAMAR_DOCUMENTO: "Pago programado",
  PAGAR_DOCUMENTO: "Marcado como pagado",
  CONCILIAR_DOCUMENTO: "Conciliado",
  CONCILIAR_AUTO: "Conciliado (automático por banco)",
  DENEGAR_DOCUMENTO: "Denegado",
  ANULAR_DOCUMENTO: "Anulado",
  LIQUIDAR_DOCUMENTO: "Liquidado (sin pago)",
  REBOTAR_DOCUMENTO: "Rebotado (banco)",
  REINTENTAR_DOCUMENTO: "Reintentar (a programado)",
  CREAR_LOTE_PAGO: "Incluido en lote de pago",
  APLICAR_ANTICIPO: "Anticipo aplicado",
  REVERSAR_ANTICIPO: "Aplicación de anticipo reversada",
};

/** Nombre legible de una acción de auditoría (fallback: la acción cruda). */
export function etiquetaAccion(accion: string): string {
  return ETIQUETA_ACCION[accion] ?? accion;
}

// Roles habilitados por acción — espejo de router.go / masivo.go.
export type AccionDocumento =
  | "revisar"
  | "validar"
  | "escalar"
  | "devolver"
  | "aprobar"
  | "programar"
  | "pagar"
  | "conciliar"
  | "denegar"
  | "anular"
  | "liquidar"
  | "rebotar"
  | "reintentar";

// Permiso RBAC requerido por cada acción — ESPEJO EXACTO de los gates de router.go.
// Se usa con los permisos EFECTIVOS del usuario (no con el rol), para que funcione también
// con roles a medida (p. ej. un "Validador de área"). El backend reverifica igual.
const PERMISO_POR_ACCION: Record<AccionDocumento, string> = {
  revisar: "cxp.revisar",
  validar: "cxp.validar_depto",
  escalar: "cxp.validar_escalado",
  devolver: "cxp.validar_depto", // el validador que puede validar también puede devolver
  aprobar: "cxp.aprobar",
  programar: "cxp.tesoreria",
  pagar: "cxp.tesoreria",
  conciliar: "cxp.tesoreria",
  denegar: "cxp.revisar", // denegar/anular/liquidar viajan por transición (cxp.revisar)
  anular: "cxp.revisar",
  liquidar: "cxp.revisar",
  rebotar: "cxp.tesoreria",
  reintentar: "cxp.tesoreria",
};

/** true si el usuario (por sus permisos efectivos) puede ejecutar la acción. */
export function puedeAccion(tienePermiso: (permiso: string) => boolean, accion: AccionDocumento): boolean {
  return tienePermiso(PERMISO_POR_ACCION[accion]);
}

/**
 * Adjuntar, enviar y REENVIAR el comprobante de pago — espejo de `cxp.comprobante` en router.go.
 *
 * NO es una acción del flujo (no mueve el documento de estado), por eso no está en la matriz de
 * arriba. Y no es `cxp.tesoreria`: las dos pantallas gateaban estos botones con el permiso de
 * pagar, así que a un rol con `cxp.comprobante` y sin tesorería —justo el que existe para esto—
 * los botones ni le aparecían, mientras que a tesorería sí, y le respondían 403 al apretarlos.
 */
export const PERMISO_COMPROBANTE = "cxp.comprobante";

/** Acción de transición disponible desde un estado (null si es final o no aplica). */
export function accionSiguiente(
  estado: EstadoDocumento,
): { accion: AccionDocumento; label: string } | null {
  switch (estado) {
    case "RECIBIDO":
      return { accion: "revisar", label: "Revisar" };
    case "REVISADO":
      return { accion: "validar", label: "Validar (área)" };
    case "VALIDADO_DEPTO":
      return { accion: "aprobar", label: "Registrar aprobación" };
    case "APROBADO":
      return { accion: "programar", label: "Programar pago" };
    case "PROGRAMADO":
      return { accion: "pagar", label: "Marcar pagado" };
    case "PAGADO":
      return { accion: "conciliar", label: "Conciliar" };
    default:
      return null;
  }
}

// ── Totales de un corte o de un lote, por moneda ────────────────────────────────────────────

/** Un total en su moneda, con el equivalente en colones cuando no es colones. */
export interface TotalPorMoneda {
  /**
   * `documento_cxp.moneda` es NOT NULL con CHECK (CRC|USD), así que solo pueden salir esas dos.
   * Lo que no sea USD se cuenta como colones: es el mismo criterio de `SepararPorMoneda` en el
   * backend, para que la pantalla y el archivo que va al banco no puedan discrepar.
   */
  moneda: Moneda;
  /** La suma en la moneda de las facturas. */
  total: number;
  /** La misma suma en colones. Igual a `total` cuando la moneda ya es CRC. */
  totalCRC: number;
}

/**
 * Agrupa por moneda lo que se va a pagar, con colones primero.
 *
 * EL PROBLEMA QUE RESUELVE (Director Financiero, 16-oct-2026): «las macros de dólares, a pesar de
 * estar en dólares, muestran el tema en colones».
 *
 * La barra del corte y el encabezado del lote sumaban `total_crc` y lo rotulaban ₡ siempre, así
 * que una factura de USD 384,20 se anunciaba como «₡174 015,71». La fila sí lo mostraba bien, y
 * esa contradicción dentro de la misma pantalla es peor que cualquiera de las dos solas: el
 * archivo que se sube al banco va en dólares, y el número que se leyó antes de subirlo estaba en
 * colones.
 *
 * Colones primero porque es la moneda de casi toda la operación; el resto, alfabético. Una factura
 * sin moneda declarada cuenta como colones: así nacieron las que vinieron por Excel, y tratarlas
 * como desconocidas las dejaría fuera de los dos grupos. Mismo criterio que `SepararPorMoneda` en
 * el backend, para que la pantalla y el archivo no puedan discrepar.
 */
export function totalesPorMoneda(
  docs: { moneda?: string; total?: string; total_crc?: string }[],
): TotalPorMoneda[] {
  const porMoneda = new Map<Moneda, TotalPorMoneda>();
  for (const d of docs) {
    const m: Moneda = (d.moneda ?? "").trim().toUpperCase() === "USD" ? "USD" : "CRC";
    const acc = porMoneda.get(m) ?? { moneda: m, total: 0, totalCRC: 0 };
    acc.total += Number(d.total ?? 0) || 0;
    acc.totalCRC += Number(d.total_crc ?? 0) || 0;
    porMoneda.set(m, acc);
  }
  return [...porMoneda.values()].sort((a, b) => {
    if (a.moneda === "CRC") return -1;
    if (b.moneda === "CRC") return 1;
    return a.moneda.localeCompare(b.moneda);
  });
}

/**
 * La moneda de una factura o de un pago, como la trata todo el módulo.
 *
 * Lo que no sea USD es colones: es el MISMO criterio de `SepararPorMoneda` en el backend, para
 * que la pantalla y el archivo que va al banco no puedan discrepar. Un campo vacío es colones
 * —así nacieron las 4.542 facturas que existen— y no una moneda desconocida.
 */
export function monedaDe(m: string | null | undefined): Moneda {
  return (m ?? "").trim().toUpperCase() === "USD" ? "USD" : "CRC";
}

/**
 * El total de un corte, con una entrada por moneda: «₡84 500,00 + $120,00».
 *
 * EL CASO QUE ARREGLA (16-dic-2026): el encabezado de «lo que se va a pagar» decía
 * `formatMoneda(total_crc, "CRC")` sobre una suma que el servidor hacía sin mirar la moneda de
 * cada transferencia. Con un corte en dólares anunciaba un número en colones que el banco nunca
 * iba a debitar, y la misma pantalla pedía dos líneas más abajo el tipo de cambio «porque este
 * corte tiene pagos en dólares».
 *
 * El «+» dice que son DOS salidas y no una suma: el banco las debita con dos archivos, y en el
 * corte no hay un tipo de cambio con el que convertirlas (el del cronograma lo escribe tesorería
 * para comunicar el flujo, se guarda aparte y puede no ser el de la factura).
 */
export function totalesDelCorte(totales: { moneda: string; total: string }[] | undefined): string {
  if (!totales || totales.length === 0) return formatMoneda("0", "CRC");
  return totales.map((t) => formatMoneda(t.total, monedaDe(t.moneda))).join(" + ");
}

/**
 * Si la pestaña de la Bandeja se reemplaza por el estado vacío.
 *
 * EL CASO QUE ESTO ARREGLA (19-oct-2026): «En banco» tiene contenido PROPIO además de la lista de
 * facturas —el histórico de cortes, con la macro de cada uno— y el estado vacío la reemplazaba
 * entera. Al marcar la última factura como pagada, 64 cortes de producción se quedaban sin ninguna
 * puerta en la aplicación, con la pantalla diciendo «Nada pendiente en esta fase ✓».
 *
 * Pasa justo cuando más se necesita: la macro se vuelve a bajar DESPUÉS de pagar.
 *
 * Con FILTROS puestos gana «sin resultados»: ahí la causa del vacío es el filtro, y mostrar el
 * histórico haría creer que no se aplicó.
 *
 * ── EL MISMO DEFECTO, OTRA PESTAÑA (7-dic-2026) ───────────────────────────────────────────────
 *
 * «Por pagar» también tiene contenido propio desde que el corte en borrador se ve y se trabaja
 * desde ahí. Y el vacío llega CON CERTEZA: al agregar la última factura marcada al borrador, la
 * lista queda en cero —las facturas pasaron al corte— y la pestaña se reemplazaba justo cuando
 * acababa de armarse el corte. El borrador se quedaba sin ninguna puerta: ni para verlo, ni para
 * mandarlo a aprobar, ni para descartarlo.
 *
 * Por eso `borradores` va aparte de `lotes`: en «Por pagar» solo retienen la pestaña los cortes
 * que todavía están en tesorería o en la gerencia, no los 40 ya pagados.
 */
export function seVaciaLaPestanaDeBanco(p: {
  fase: string;
  items: number;
  lotes: number;
  hayFiltros: boolean;
  borradores?: number;
}): boolean {
  if (p.items > 0) return false;
  if (p.hayFiltros) return true;
  if (p.fase === "bco" && p.lotes > 0) return false;
  if (p.fase === "pag" && (p.borradores ?? 0) > 0) return false;
  return true;
}

/**
 * Qué se le dice a tesorería después de mandar el corte a la gerencia (7-dic-2026).
 *
 * «Mandado» y «avisado» son DOS COSAS DISTINTAS, y hoy difieren casi siempre: el aviso le llega a
 * quien tenga el permiso `cxp.aprobar_lote`, y en la base de producción no hay NI UNA cuenta
 * activa que lo tenga —solo el admin, por bypass, que no cuenta—. Un «listo» mudo dejaría a
 * tesorería creyendo que la gerencia ya sabe, esperando una respuesta que nadie pidió.
 *
 * Por eso el caso de cero no es un error —el corte sí quedó mandado— pero tampoco un éxito a
 * secas: dice qué falta y dónde se arregla, que es en Usuarios, no acá.
 */
export function avisoDeCorteMandado(avisados: number): { texto: string; tono: "success" | "info" } {
  if (avisados <= 0) {
    return {
      tono: "info",
      texto:
        "El corte quedó esperando a la gerencia, pero no se le avisó a nadie: ninguna cuenta " +
        "activa tiene el permiso para aprobar cortes. Se asigna en Configuración › Usuarios.",
    };
  }
  const personas = avisados === 1 ? "1 persona" : `${avisados} personas`;
  return { tono: "success", texto: `El corte quedó esperando a la gerencia. Se le avisó por correo a ${personas}.` };
}
