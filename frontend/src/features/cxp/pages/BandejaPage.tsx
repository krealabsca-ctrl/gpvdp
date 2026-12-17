/**
 * CxP — Bandeja (/cxp/bandeja). LA superficie de trabajo del módulo (validada en maqueta).
 *
 * Una pantalla, seis fases (pestañas con conteo + monto). Todo se resuelve en la fila:
 *  · Recibidas: clasificar gasto en un campo (AUTO por memoria del proveedor), tipo, Revisar,
 *    ⋯ (viáticos→liquidar, denegar, anular).
 *  · Por aprobar: matriz por monto, aprobar individual o en lote.
 *  · Por pagar: agrupadas por vencimiento, pre-marcadas hasta el corte → Generar lote + macro.
 *  · En banco: por lote → Pagada ✓ / Rebotó ✗ / Reintentar.
 *  · Pagadas: adjuntar comprobante y enviarlo al proveedor.
 *  · Archivo: terminales (denegadas, anuladas, liquidadas).
 */

import { useEffect, useMemo, useRef, useState, type ChangeEvent } from "react";
import { createPortal } from "react-dom";
import { useNavigate, useSearchParams } from "react-router-dom";
import {
  Badge,
  Button,
  ConfirmDialog,
  EmptyState,
  ErrorState,
  Input,
  LoadingState,
  PageHeader,
  Paginador,
  Select,
  TBody,
  TD,
  TH,
  THead,
  Table,
  TableContainer,
  TR,
  useToast,
} from "@/components/ui";
import { cn } from "@/lib/cn";
import { formatFecha, formatMoneda, hoyCR, toNumber } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { copiarAlPortapapeles } from "@/lib/portapapeles";
import { useTienePermiso } from "@/features/auth/permisos";
import { ETIQUETA_ESTADO, ETIQUETA_TIPO, PERMISO_COMPROBANTE, TONO_ESTADO, esViaExpresa, motivoNoCortable, puedeAccion, sePuedeCortar, textoRequisitoAprobacion, totalesPorMoneda, seVaciaLaPestanaDeBanco } from "@/features/cxp/dominio";
import { fraseEnvioOK } from "@/features/cxp/comprobanteDominio";
import {
  useAdjuntarComprobante,
  useAsignarDepartamentoDoc,
  useBandeja,
  useClasificarDocumento,
  useClasificarMasivo,
  useAgregarAlLote,
  useCrearLote,
  useDescartarLote,
  useDepartamentos,
  useCerrarPorOtroMedio,
  useDevolverDoc,
  useDocumentos,
  useEnviarComprobante,
  useLotes,
  usePrioridadMasiva,
  usePrioridades,
  useTipoMasivo,
  useTodosProveedores,
  useTransicionMasiva,
  useValidarDepto,
  useValidarEscalado,
  useAprobarContabilidad,
  useMarcarDocContabilidad,
} from "@/features/cxp/hooks";
import { useClasificaciones } from "@/features/bancos/hooks";
import { GastoCombobox, type GastoElegido } from "@/features/cxp/components/GastoCombobox";
import { VisorComprobante } from "@/features/cxp/components/VisorComprobante";
import { ReporteLotePanel } from "@/features/cxp/components/ReporteLotePanel";
import { CortesEnBorradorPanel } from "@/features/cxp/components/CortesEnBorradorPanel";
import {
  cxpApi,
  etiquetaOrigenContabilidad,
  etiquetaMotivoValidacion,
  ETIQUETA_MEDIO_PAGO,
  type AccionMasiva,
  type Documento,
  type MedioPagoAlterno,
  type DocumentoFueraDelLote,
  type FiltrosDocumentos,
  type LotePago,
  type ModoPago,
  type TipoFactura,
} from "@/api/cxp";
import { ReenviarComprobante } from "@/features/cxp/components/ReenviarComprobante";
import { ExpedienteDelPago } from "@/features/cxp/components/ExpedienteDelPago";
import { EnviarComprobante } from "@/features/cxp/components/EnviarComprobante";
import { WhatsAppComprobante } from "@/features/cxp/components/WhatsAppComprobante";
import { ApiError } from "@/api/client";

/**
 * Lee la lista `fuera` del cuerpo de un error 422 sin confiar en su forma.
 *
 * `ApiError.body` es el JSON crudo del servidor tipado como `Record<string, unknown>`: un backend
 * más viejo —o un proxy que se coma el cuerpo— no trae el campo, y ahí el toast tiene que mostrar
 * el mensaje igual en vez de reventar la pantalla del corte.
 */
function leerFuera(body: Record<string, unknown> | null): DocumentoFueraDelLote[] {
  const fuera = body?.["fuera"];
  return Array.isArray(fuera) ? (fuera as DocumentoFueraDelLote[]) : [];
}

/**
 * Nombra a los proveedores que trabaron la macro, con el porqué de cada uno.
 *
 * El 422 IBAN_FALTANTE siempre trajo la lista en `faltantes` y el cliente la tiraba: el toast decía
 * «hay pagos sin cuenta IBAN» y no decía de quién, así que había que ir a buscarlos a mano entre
 * las facturas del lote. Y el motivo importa tanto como el nombre: una cuenta que FALTA se le pide
 * al proveedor, una MAL ESCRITA se corrige en la ficha.
 */
function detalleIBAN(err: unknown): string {
  if (!(err instanceof ApiError)) return "";
  const filas = err.body?.["faltantes"];
  if (!Array.isArray(filas) || filas.length === 0) return "";
  const texto = (filas as { proveedor?: string; motivo?: string }[])
    .slice(0, 3)
    .map((f) => `${f.proveedor ?? "proveedor sin nombre"}${f.motivo ? ` — ${f.motivo}` : ""}`)
    .join(" · ");
  return ` ${texto}${filas.length > 3 ? ` y ${filas.length - 3} más` : ""}`;
}

/** Descarga un blob con el nombre dado. */
function descargar(blob: Blob, nombre: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = nombre;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

/**
 * Baja la macro del lote, UNA POR MONEDA.
 *
 * Una transferencia en dólares sale de una cuenta en dólares y el banco no acepta las dos cosas en
 * la misma carga, así que un lote mixto son dos archivos. El servidor se niega a entregar «la
 * macro» a secas de un lote mixto (422 MACRO_MIXTA) justamente para que nadie se lleve media
 * creyendo que son todas las líneas; acá se leen las monedas que contestó y se bajan las dos, cada
 * una con su nombre.
 */
async function bajarMacro(
  loteId: string,
  numero: string | number,
  toast: { success: (m: string) => void; error: (m: string) => void },
) {
  const unArchivo = async (moneda?: string) => {
    const blob = await cxpApi.descargarMacroLote(loteId, moneda);
    descargar(blob, `macro-lote-${numero}${moneda ? `-${moneda}` : ""}.txt`);
  };
  try {
    await unArchivo();
  } catch (err) {
    const monedas = monedasDelError(err);
    if (monedas.length === 0) {
      toast.error(mensajeError(err) + detalleIBAN(err));
      return;
    }
    // Lote mixto: se baja un archivo por moneda y se dice cuántos son, porque el navegador los
    // deja caer sin ceremonia y es fácil creer que bajó uno solo.
    try {
      for (const m of monedas) await unArchivo(m);
      toast.success(
        `Este lote tiene ${monedas.length} monedas: se bajaron ${monedas.length} archivos (${monedas.join(", ")}). ` +
          `Cada uno se sube desde la cuenta de SU moneda.`,
      );
    } catch (err2) {
      toast.error(mensajeError(err2) + detalleIBAN(err2));
    }
  }
}

/** Las monedas que el 422 MACRO_MIXTA enumeró, o vacío si el error es otro. */
function monedasDelError(err: unknown): string[] {
  if (!(err instanceof ApiError) || err.body?.["code"] !== "MACRO_MIXTA") return [];
  const filas = err.body?.["monedas"];
  if (!Array.isArray(filas)) return [];
  return (filas as { moneda?: string }[]).map((f) => f.moneda ?? "").filter(Boolean);
}

type FaseKey = "rec" | "val" | "apr" | "cnt" | "pag" | "bco" | "pgd" | "arc" | "abi";

const FASE_KEYS: FaseKey[] = ["rec", "val", "apr", "cnt", "pag", "bco", "pgd", "arc", "abi"];

/** Valida la pestaña que llega por URL (?fase=) antes de usarla como estado. */
function esFaseKey(v: string | null): v is FaseKey {
  return !!v && (FASE_KEYS as string[]).includes(v);
}

/** ¿El usuario puede ver esta pestaña? Los permisos viven en FASES (fuente única). */
function puedeVerFase(k: FaseKey, tiene: (p: string) => boolean): boolean {
  const f = FASES.find((x) => x.k === k);
  return !f?.permisos || f.permisos.some((p) => tiene(p));
}

/** Tramos de vencimiento admitidos (espejo de condVencimiento del backend) y su etiqueta. */
const ETIQUETA_VENCIMIENTO: Record<string, string> = {
  vencido: "Solo vencidas",
  v90: "Vencidas +90 días",
  v61: "Vencidas 61 a 90 días",
  v31: "Vencidas 31 a 60 días",
  v1: "Vencidas 1 a 30 días",
  s7: "Vencen en 7 días",
  s30: "Vencen en 30 días",
  futuro: "Vencen en más de 30 días",
  sin_fecha: "Sin fecha de vencimiento",
};

/** Descarta cualquier valor que no sea un tramo conocido (?vencimiento=). */
function normalizarVencimiento(v: string | null): string {
  return v && ETIQUETA_VENCIMIENTO[v] ? v : "";
}

// `permisos`: la pestaña se muestra si el usuario tiene ALGUNO (undefined = siempre, para
// todo usuario con cxp.ver). Así un validador de área (cxp.ver + cxp.validar_depto) solo ve
// «Por validar», «Pagadas» y «Archivo» (estas dos, filtradas a su departamento en el backend);
// las fases de conta/tesorería/aprobación quedan ocultas. El backend reverifica igual.
//
// Se exporta para poder probar la tabla sin montar la página entera: lo que hay que fijar es que
// las pestañas del ciclo de pago pidan por FASE, no una lista de estados que el backend ya no
// usa para decidir la cola.
export const FASES: {
  k: FaseKey;
  label: string;
  estados: string;
  permisos?: string[];
  abierta?: boolean;
  contabilidad?: "si" | "no";
  /**
   * Las cuatro colas del ciclo de aprobación se piden por FASE, no por lista de estados: el
   * backend las resuelve con la misma expresión que cuenta el encabezado, así que el número de
   * la pestaña y las filas que se abren al hacerle clic son siempre los mismos documentos.
   * `estados` sigue describiendo qué estados puede contener la fase (alimenta el selector).
   */
  usaFase?: boolean;
}[] = [
  // Lo marcado como «de Contabilidad» NO espera validación de área, así que sale de estas colas y
  // forma la suya. Dejarlo acá llevaba al validador a abrir una factura que no le tocaba y chocar
  // con «no sos validador de este departamento».
  { k: "rec", label: "📥 Recibidas", estados: "RECIBIDO", usaFase: true, permisos: ["cxp.clasificar", "cxp.revisar"] },
  // La cola del área es la EXCEPCIÓN, no el default: solo llegan las facturas que dispararon un
  // criterio de riesgo al revisarse (monto, proveedor esporádico, desvío contra su histórico).
  { k: "val", label: "🏭 Por validar (área)", estados: "REVISADO", usaFase: true, permisos: ["cxp.validar_depto"] },
  // «Por aprobar» junta dos caminos: lo que el área ya validó (VALIDADO_DEPTO) y lo que nunca
  // necesitó pasar por el área (REVISADO sin riesgo). Por eso no se puede pedir por estado.
  { k: "apr", label: "✍️ Por aprobar", estados: "REVISADO,VALIDADO_DEPTO", usaFase: true, permisos: ["cxp.aprobar"] },
  // «De Contabilidad»: el gasto que NO tiene área operativa que lo valide (honorarios contables,
  // timbres, comisiones bancarias, Hacienda, auditoría). Es una cola de trabajo, no una fase:
  // cruza RECIBIDO/REVISADO/VALIDADO_DEPTO porque esas facturas no dependen del área para avanzar.
  // Sin esta pestaña quedarían perdidas entre miles y habría que buscarlas a ojo.
  {
    k: "cnt",
    label: "🧾 De Contabilidad",
    estados: "RECIBIDO,REVISADO,VALIDADO_DEPTO",
    usaFase: true,
    permisos: ["cxp.aprobar_contabilidad", "cxp.marcar_contabilidad"],
  },
  // ── «POR PAGAR» Y «EN BANCO» TAMBIÉN SE PIDEN POR FASE (16-dic-2026) ──────────────────────
  //
  // Pedían `lote: sin` / `lote: con`, que era equivalente a la fase mientras tener corte y estar
  // en el banco fueran lo mismo. Dejaron de serlo: un corte recién armado está ABIERTO, es un
  // borrador que todavía se revisa, se le sacan facturas y hasta se descarta. Ahora la frontera
  // es el ESTADO DEL CORTE, y eso solo lo sabe la fórmula del backend; si estas dos pestañas
  // siguieran preguntando por `lote`, el número del encabezado y las filas discreparían.
  { k: "pag", label: "📅 Por pagar", estados: "APROBADO,PROGRAMADO", usaFase: true, permisos: ["cxp.tesoreria"] },
  { k: "bco", label: "🏦 En banco", estados: "PROGRAMADO,REBOTADA", usaFase: true, permisos: ["cxp.tesoreria"] },
  { k: "pgd", label: "✅ Pagadas", estados: "PAGADO,CONCILIADO" },
  { k: "arc", label: "🗂 Archivo", estados: "DENEGADO,ANULADO,LIQUIDADA" },
  // Cartera abierta: NO es una fase del flujo, es la POBLACIÓN que cuenta el tablero (todo
  // lo que todavía se debe, en cualquier etapa). Existe para que al hacer clic en «+90 días»
  // salgan exactamente las facturas que el tablero contó, y no las de una sola etapa.
  // Permiso propio: es la DEUDA TOTAL de la empresa, dato sensible que no corresponde a todo
  // el que pueda leer CxP. El backend reverifica el filtro `abierta` con el mismo permiso.
  { k: "abi", label: "💰 Cartera abierta", estados: "", abierta: true, permisos: ["cxp.cartera_abierta"] },
];

// Día de operación de Costa Rica (no el UTC del navegador): es el mismo con el que el
// tablero calcula el vencimiento, así que las dos pantallas nunca discrepan sobre qué está
// vencido ni sobre cuál es el próximo corte de pago.
const HOY = hoyCR();
const TIPOS: TipoFactura[] = ["CXP", "ANTICIPO", "VIATICOS", "REINTEGRO"];

/** Próximo viernes (o el mismo día si ya es viernes) — política de pago semanal a proveedores. */
function proximoViernes(desde: string): string {
  const [y, m, d] = desde.split("-").map(Number);
  const dt = new Date(y!, m! - 1, d!);
  dt.setDate(dt.getDate() + ((5 - dt.getDay() + 7) % 7)); // 5 = viernes
  const mm = String(dt.getMonth() + 1).padStart(2, "0");
  const dd = String(dt.getDate()).padStart(2, "0");
  return `${dt.getFullYear()}-${mm}-${dd}`;
}
const VIERNES = proximoViernes(HOY);

function prioridad(doc: Documento, hoy: string = HOY): { label: string; cls: string } {
  if (!doc.fecha_vencimiento) return { label: "Sin fecha", cls: "text-content-muted" };
  const d = Math.round((Date.parse(doc.fecha_vencimiento) - Date.parse(hoy)) / 86_400_000);
  if (d < 0) return { label: `Vencida ${Math.abs(d)}d`, cls: "font-semibold text-negativo" };
  if (d === 0) return { label: "Vence hoy", cls: "font-semibold text-negativo" };
  if (d <= 7) return { label: `En ${d}d`, cls: "font-medium text-pendiente" };
  return { label: `En ${d}d`, cls: "text-content-muted" };
}
function gastoRuta(d: Documento): string {
  if (d.subclasificacion) return `${d.clasificacion} › ${d.subclasificacion}`;
  return d.clasificacion || d.concepto || "";
}
function limpiarError(msg: string): string {
  return msg.replace(/^cxp:\s*/i, "");
}

export function BandejaPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const tiene = useTienePermiso();

  const bandeja = useBandeja();
  // La pestaña y el tramo de vencimiento se pueden fijar por URL: así el tablero enlaza a
  // «+90 días» o «por aprobar» y aterrizás en las facturas exactas de ese número.
  const [params, setParams] = useSearchParams();
  // Una fase pedida por URL solo se acepta si el usuario PUEDE verla: un enlace viejo (o
  // compartido) a una pestaña gateada no debe aterrizar en un 403, sino en la bandeja normal.
  const faseURLCruda = params.get("fase");
  const faseURL = esFaseKey(faseURLCruda) && puedeVerFase(faseURLCruda, tiene) ? faseURLCruda : null;
  const [fase, setFase] = useState<FaseKey>(faseURL ?? "rec");
  const [vencFiltro, setVencFiltro] = useState(() => normalizarVencimiento(params.get("vencimiento")));
  // Prioridad: lo que permite armar el corte «solo las AA». Es un filtro de VISTA —cambia lo que
  // se ve y por lo tanto lo que se puede marcar—, no un candado del lote.
  const [prioFiltro, setPrioFiltro] = useState("");
  // La recepción cuyo comprobante se está mirando. null = el visor está cerrado.
  const [viendoComprobante, setViendoComprobante] = useState<string | null>(null);
  /** El lote cuyo detalle de pago se está mirando (null = ninguno). */
  const [viendoReporte, setViendoReporte] = useState<{ loteId: string; numero: string } | null>(null);
  // El corte que se está por botar (mig 0129). Guarda el lote entero y no solo el id: el diálogo
  // nombra el número, y pedir «¿seguro?» sin decir de cuál de los cortes se habla es cómo se bota
  // el equivocado.
  const [descartando, setDescartando] = useState<LotePago | null>(null);
  // Paginado. Antes la Bandeja pedía 200 fijas y no ofrecía pasar de página: con 4.471 facturas
  // abiertas eso mostraba el 4,5 % y el resto era inalcanzable.
  const [pagina, setPagina] = useState(1);
  /**
   * Orden del listado. Lo resuelve el SERVIDOR, no la pantalla: con miles de documentos, reordenar
   * las 100 filas visibles entre ellas no es ordenar la lista — es reacomodar una muestra y
   * llamarla resultado. El valor sale de una lista cerrada del backend; uno desconocido cae en el
   * default en vez de fallar.
   */
  const [orden, setOrden] = useState("vencimiento");
  const [porPagina, setPorPagina] = useState(100);
  const [sel, setSel] = useState<Set<string>>(new Set());
  const preselRef = useRef(false);
  // Con la pestaña pedida por URL, el auto-enfoque ya está resuelto desde el primer render.
  const focoRef = useRef(faseURL !== null);

  // Si llega otra combinación desde el tablero con la Bandeja ya abierta, se aplica.
  // focoRef se marca para que el auto-enfoque de «primera fase con trabajo» no pise la
  // pestaña que pidió el enlace.
  useEffect(() => {
    const f = params.get("fase");
    if (esFaseKey(f) && puedeVerFase(f, tiene)) {
      setFase(f);
      focoRef.current = true;
    }
    setVencFiltro(normalizarVencimiento(params.get("vencimiento")));
  }, [params]);

  // Filtros (aplican a la pestaña activa): búsqueda libre, proveedor, gasto, monto y estado.
  const [qInput, setQInput] = useState("");
  const [q, setQ] = useState("");
  const [provFiltro, setProvFiltro] = useState("");
  const [gastoFiltro, setGastoFiltro] = useState(""); // clasificacion_id
  const [montoMinIn, setMontoMinIn] = useState("");
  const [montoMaxIn, setMontoMaxIn] = useState("");
  const [montoMin, setMontoMin] = useState("");
  const [montoMax, setMontoMax] = useState("");
  const [estadoFiltro, setEstadoFiltro] = useState("");
  // Rango de fechas. `campoFecha` dice SOBRE CUÁL fecha se filtra: emisión, vencimiento o la fecha
  // de pago programada. Son preguntas distintas —«qué facturó el proveedor en agosto» no es «qué se
  // vence en agosto»— y un solo par de campos con un selector evita tres pares en la barra.
  const [desde, setDesde] = useState("");
  const [hasta, setHasta] = useState("");
  const [campoFecha, setCampoFecha] = useState<"emision" | "vencimiento" | "pago" | "pagado">(
    "emision",
  );
  // El selector de fecha del navegador dispara en CADA tecla del año, así que tecleando «2026» la
  // pantalla llegaría a pedir «0002-08-01». No se manda hasta que la fecha existe de verdad.
  const fechaLista = (v: string) => (/^[1-9]\d{3}-\d{2}-\d{2}$/.test(v) ? v : undefined);
  const proveedoresQ = useTodosProveedores();
  const clasificacionesQ = useClasificaciones("cxp");
  useEffect(() => {
    const t = setTimeout(() => {
      setQ(qInput.trim());
      setMontoMin(montoMinIn.trim());
      setMontoMax(montoMaxIn.trim());
    }, 300);
    return () => clearTimeout(t);
  }, [qInput, montoMinIn, montoMaxIn]);
  const hayFiltros = !!(
    q ||
    provFiltro ||
    gastoFiltro ||
    montoMin ||
    montoMax ||
    estadoFiltro ||
    vencFiltro ||
    prioFiltro ||
    desde ||
    hasta
  );
  function limpiarFiltros() {
    setQInput("");
    setProvFiltro("");
    setGastoFiltro("");
    setMontoMinIn("");
    setMontoMaxIn("");
    setEstadoFiltro("");
    setDesde("");
    setHasta("");
    quitarVencimiento();
  }

  /** Quita el tramo de vencimiento y lo saca de la URL (para que no reaparezca al recargar). */
  function quitarVencimiento() {
    setVencFiltro("");
    setPrioFiltro("");
    if (params.has("vencimiento")) {
      const p = new URLSearchParams(params);
      p.delete("vencimiento");
      setParams(p, { replace: true });
    }
  }

  /**
   * Cambio de pestaña a mano: escribe la fase en la URL (así lo que se ve y lo que dice la
   * dirección no se contradicen) y suelta el tramo de vencimiento, que pertenece al enlace
   * del tablero y no tiene sentido arrastrarlo a otra población.
   */
  function cambiarFase(k: FaseKey) {
    setFase(k);
    focoRef.current = true;
    setParams(new URLSearchParams({ fase: k }), { replace: true });
  }

  // Diálogo de motivo (contrapartida del archivo: denegar/anular/liquidar/rebotar).
  const [motivo, setMotivo] = useState<{ accion: AccionMasiva; ids: string[]; titulo: string; ok: string } | null>(null);
  // «Ya se pagó por otro medio» (mig 0102): la salida honesta para una factura de contado que ya
  // se pagó con caja chica, viáticos, tarjeta o efectivo. Antes solo se podía anular.
  const [medioPago, setMedioPago] = useState<Documento | null>(null);
  const cerrarOtroMedio = useCerrarPorOtroMedio();
  // Diálogos de la validación por departamento.
  const [validar, setValidar] = useState<Documento | null>(null);
  const [escalar, setEscalar] = useState<Documento | null>(null);
  const [devolver, setDevolver] = useState<{ id: string; titulo: string } | null>(null);
  const departamentosQ = useDepartamentos(true);
  const asignarDepM = useAsignarDepartamentoDoc();
  const validarM = useValidarDepto();
  const escalarM = useValidarEscalado();
  const devolverM = useDevolverDoc();

  // Facturas «de Contabilidad»: aprobar por la vía propia (el permiso es otro) y quitar la marca.
  const aprobarContaM = useAprobarContabilidad();
  const quitarMarcaM = useMarcarDocContabilidad();
  const puedeAprobarConta = tiene("cxp.aprobar_contabilidad");
  const puedeMarcarConta = tiene("cxp.marcar_contabilidad");
  function aprobarDeContabilidad(id: string) {
    aprobarContaM.mutate(id, {
      onSuccess: (d) =>
        toast.success(
          d.estado === "APROBADO"
            ? "Aprobada sin validación de área → Por pagar"
            : "Firma registrada: falta(n) firma(s) para completar la matriz.",
        ),
      onError: (e) => toast.error(limpiarError(mensajeError(e))),
    });
  }

  const conf = FASES.find((f) => f.k === fase)!;
  const docsQ = useDocumentos({
    // Con `usaFase`, la cola la define el backend; `estados` solo se manda si el usuario eligió
    // uno a mano dentro de la pestaña (es un filtro ADICIONAL sobre la fase, no la fase misma).
    fase: conf.usaFase ? conf.k : undefined,
    estados: conf.usaFase ? estadoFiltro || undefined : estadoFiltro || conf.estados,
    abierta: conf.abierta,
    contabilidad: conf.contabilidad,
    q: q || undefined,
    proveedor_id: provFiltro || undefined,
    clasificacion_id: gastoFiltro || undefined,
    monto_min: montoMin || undefined,
    monto_max: montoMax || undefined,
    desde: fechaLista(desde),
    hasta: fechaLista(hasta),
    campo_fecha: desde || hasta ? campoFecha : undefined,
    vencimiento: vencFiltro || undefined,
    prioridad: (prioFiltro || undefined) as FiltrosDocumentos["prioridad"],
    orden,
    page: pagina,
    page_size: porPagina,
  });
  const items = useMemo(() => docsQ.data?.items ?? [], [docsQ.data]);

  // Mutaciones compartidas
  const trans = useTransicionMasiva();
  const clasifDoc = useClasificarDocumento();
  const clasifMasiva = useClasificarMasivo();
  const tipoM = useTipoMasivo();
  const prioM = usePrioridadMasiva();
  // El catálogo de prioridades (mig 0121): alimenta el filtro de arriba y el ciclo del chip.
  const prioridadesQ = usePrioridades();
  const crearLote = useCrearLote();
  const descartarLote = useDescartarLote();
  const agregarAlLote = useAgregarAlLote();

  /**
   * Suma lo marcado a un borrador que ya existe (7-dic-2026).
   *
   * DICE CUÁNTAS ENTRARON, no «listo». De 12 marcadas pueden entrar 9 —las otras ya están en otro
   * corte o no están programadas— y un total que cambió menos de lo que se pidió, sin explicación,
   * se lee como un error del sistema.
   */
  function agregarLoMarcadoAlCorte(lote: LotePago) {
    const ids = [...sel];
    agregarAlLote.mutate(
      { loteId: lote.id, ids },
      {
        onSuccess: (r) => {
          setSel(new Set());
          toast.success(
            r.agregadas === r.pedidas
              ? `${r.agregadas} factura(s) agregadas al lote #${lote.numero}`
              : `${r.agregadas} de ${r.pedidas} entraron al lote #${lote.numero}; las otras ya están en otro corte o no están programadas`,
          );
        },
        onError: (err) => toast.error(mensajeError(err)),
      },
    );
  }
  const adjuntar = useAdjuntarComprobante();
  const enviar = useEnviarComprobante();
  // QUÉ fila está trabajando, no «hay algo en curso»: con un solo booleano, adjuntar un
  // comprobante ponía a girar el botón de las 50 filas de la página.
  const [adjuntandoId, setAdjuntandoId] = useState<string | null>(null);
  const [enviandoId, setEnviandoId] = useState<string | null>(null);
  const lotesQ = useLotes();

  // La selección se limpia al cambiar de filtro Y al cambiar de página.
  //
  // Lo de la página no es cosmético: la barra del corte suma `total_crc` de los documentos
  // VISIBLES que están marcados. Si una marca sobreviviera a un cambio de página, el lote saldría
  // con facturas que la barra no está sumando, y el «₡ del corte» mentiría hacia abajo justo en el
  // paso que genera el archivo del banco. Un corte se arma en una página; si no cabe, se sube a
  // 200 por página o se afina el filtro de prioridad.
  useEffect(() => {
    setSel(new Set());
    preselRef.current = false;
  }, [fase, q, provFiltro, gastoFiltro, montoMin, montoMax, estadoFiltro, vencFiltro, prioFiltro, pagina, porPagina]);

  // Al cambiar un filtro se vuelve a la primera página: seguir en la página 7 de un filtro nuevo
  // muestra una lista vacía que se lee como «no hay nada».
  useEffect(() => {
    setPagina(1);
  }, [fase, q, provFiltro, gastoFiltro, montoMin, montoMax, estadoFiltro, vencFiltro, prioFiltro, porPagina, orden]);
  // El filtro de estado es por pestaña: al cambiar de fase se limpia.
  useEffect(() => {
    setEstadoFiltro("");
  }, [fase]);

  // El resumen ya trae la fase «cnt»: el backend saca las de Contabilidad de las colas de área y
  // las cuenta aparte, con la MISMA expresión que usa el filtro de la lista. Así la pestaña y su
  // contador no pueden discrepar, y ningún documento se cuenta dos veces en el encabezado.
  const resumen = useMemo(() => {
    const m = new Map<string, { cantidad: number; monto: string }>();
    (bandeja.data?.fases ?? []).forEach((f) => m.set(f.fase, { cantidad: f.cantidad, monto: f.monto }));
    return m;
  }, [bandeja.data]);

  // Pestañas visibles según permisos (un validador de área ve solo un subconjunto).
  const fasesVisibles = FASES.filter((f) => !f.permisos || f.permisos.some((p) => tiene(p)));
  const visibleKeys = fasesVisibles.map((f) => f.k).join(",");

  // Si la pestaña activa dejó de ser visible (p. ej. tras cargar permisos), saltar a la primera visible.
  useEffect(() => {
    const primeraVisible = fasesVisibles[0];
    if (primeraVisible && !fasesVisibles.some((f) => f.k === fase)) {
      setFase(primeraVisible.k);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [visibleKeys, fase]);

  // Al abrir la Bandeja, enfocar la primera fase VISIBLE con trabajo pendiente — salvo que
  // la pestaña venga pedida por URL (enlace del tablero), que manda.
  useEffect(() => {
    if (focoRef.current || !bandeja.data) return;
    const primera = fasesVisibles.find((f) => f.k !== "arc" && (resumen.get(f.k)?.cantidad ?? 0) > 0);
    if (primera) setFase(primera.k);
    focoRef.current = true;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bandeja.data, resumen]);

  // --- helpers de acciones ---
  function toggle(id: string) {
    setSel((p) => {
      const n = new Set(p);
      if (n.has(id)) n.delete(id);
      else n.add(id);
      return n;
    });
  }
  function toggleTodos() {
    setSel((p) => (items.every((d) => p.has(d.id)) ? new Set() : new Set(items.map((d) => d.id))));
  }

  function accion(ids: string[], acc: AccionMasiva, ok: string, fecha?: string, nota?: string) {
    trans.mutate(
      { accion: acc, ids, fecha, nota },
      {
        onSuccess: (res) => {
          setSel(new Set());
          setMotivo(null);
          if (res.fallidos === 0) toast.success(ok.replace("{n}", String(res.exitosos)));
          else {
            const err = res.resultados.find((r) => !r.ok);
            toast.info(`${res.exitosos} ok · ${res.fallidos} con error: ${limpiarError(err?.error ?? "")}`);
          }
        },
        onError: (err) => toast.error(mensajeError(err)),
      },
    );
  }

  /** Acciones de archivo: piden motivo antes de ejecutar (queda como contrapartida). */
  function pedirMotivo(accionArc: AccionMasiva, ids: string[], titulo: string, ok: string) {
    setMotivo({ accion: accionArc, ids, titulo, ok });
  }

  /**
   * Hace rotar la prioridad de una factura con un clic: sin prioridad → la más baja → … → la más
   * alta → sin prioridad.
   *
   * EL CICLO SALE DEL CATÁLOGO (mig 0121), no de una lista escrita acá. Con los códigos fijos, una
   * prioridad creada después no entraba en la rotación: existía en el catálogo y era imposible
   * ponérsela a una factura desde la lista, que es donde se prioriza.
   *
   * De menor a mayor orden para que el clic repetido vaya «subiendo» la urgencia, que es como se
   * lee el gesto.
   */
  function cambiarPrioridad(doc: Documento) {
    const activas = [...(prioridadesQ.data?.items ?? [])]
      .filter((p) => p.activa)
      .sort((a, b) => a.orden - b.orden);
    const ciclo = ["", ...activas.map((p) => p.codigo)];
    const sig = ciclo[(ciclo.indexOf(doc.prioridad) + 1) % ciclo.length]!;
    const elegida = activas.find((p) => p.codigo === sig);
    prioM.mutate(
      { ids: [doc.id], prioridad: sig },
      {
        // El nombre del catálogo explica qué significa el código: «AA» solo no dice si se paga ya
        // o si puede esperar.
        onSuccess: () =>
          toast.success(elegida ? `Prioridad ${elegida.codigo} — ${elegida.nombre}` : "Prioridad normal"),
        onError: (err) => toast.error(mensajeError(err)),
      },
    );
  }

  function elegirGasto(doc: Documento, g: GastoElegido) {
    clasifDoc.mutate(
      { id: doc.id, conceptoId: g.conceptoId, clasificacionId: g.clasificacionId, subclasificacionId: g.subclasificacionId },
      {
        onSuccess: () => toast.success(`${g.ruta} — quedará como predeterminada de ${doc.proveedor.split(" ")[0]}`),
        onError: (err) => toast.error(mensajeError(err)),
      },
    );
  }

  function revisar(doc: Documento) {
    // La reposición de caja chica (REINTEGRO) no exige clasificación: el gasto vive en los vales.
    if (!doc.concepto_id && doc.tipo !== "REINTEGRO") return toast.error("⚠ Primero clasifique el gasto");
    if (doc.tipo === "VIATICOS")
      return pedirMotivo("liquidar", [doc.id], `Liquidar viáticos — ${doc.proveedor}`, "Viáticos → Liquidada (sin pago)");
    accion([doc.id], "revisar", "Revisada → Por validar (área)");
  }

  function ciclarTipo(doc: Documento) {
    const sig = TIPOS[(TIPOS.indexOf(doc.tipo) + 1) % TIPOS.length]!;
    tipoM.mutate(
      { ids: [doc.id], tipo: sig },
      {
        onSuccess: () => {
          if (sig === "VIATICOS") toast.info("Viáticos: al revisar se liquida sin pago");
        },
        onError: (err) => toast.error(mensajeError(err)),
      },
    );
  }

  const puedeRevisar = puedeAccion(tiene, "revisar");
  const puedeValidar = puedeAccion(tiene, "validar");
  const puedeEscalar = puedeAccion(tiene, "escalar");
  const puedeAprobar = puedeAccion(tiene, "aprobar");
  const puedePagar = puedeAccion(tiene, "pagar");
  const puedeRevision = puedeAccion(tiene, "denegar");
  const puedeAnticipos = tiene("cxp.anticipos");
  // Adjuntar/enviar/reenviar el comprobante NO es tesorería: el backend lo exige con
  // `cxp.comprobante`. Con `puedePagar` los botones no le salían al Auxiliar Financiero —que sí
  // tiene ese permiso— y sí a quien solo tiene tesorería, que se comía un 403 al apretarlos.
  const puedeComprobante = tiene(PERMISO_COMPROBANTE);
  const irAAnticipos = (docId: string) => navigate(`/cxp/documentos/${docId}#anticipos`);

  // Guardia proactiva (estándar SAP/Oracle): si el proveedor tiene anticipos con saldo sin
  // aplicar, avisar ANTES de aprobar — aprobar sin aplicar deja la factura por su monto completo.
  const [guardAprobar, setGuardAprobar] = useState<{ ids: string[]; provs: string[] } | null>(null);
  function aprobarConGuardia(ids: string[]) {
    const ok = ids.length === 1 ? "Aprobada → Por pagar" : "{n} aprobadas → Por pagar";
    const conAnticipo = items.filter(
      (d) => ids.includes(d.id) && d.proveedor_anticipo_disponible && d.tipo !== "ANTICIPO",
    );
    if (conAnticipo.length) {
      setGuardAprobar({ ids, provs: [...new Set(conAnticipo.map((d) => d.proveedor))] });
    } else {
      accion(ids, "aprobar", ok);
    }
  }

  // --- validación por departamento ---
  function asignarDepto(doc: Documento, deptoId: string) {
    asignarDepM.mutate(
      { id: doc.id, departamentoId: deptoId },
      { onSuccess: () => toast.success("Departamento asignado"), onError: (e) => toast.error(mensajeError(e)) },
    );
  }
  function confirmarValidar(respaldo: string, nota: string) {
    if (!validar) return;
    validarM.mutate(
      { id: validar.id, respaldo, nota: nota || undefined },
      {
        onSuccess: () => {
          setValidar(null);
          toast.success("Validada → Por aprobar");
        },
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  }
  function confirmarEscalar(motivo: string, respaldo: string) {
    if (!escalar) return;
    escalarM.mutate(
      { id: escalar.id, motivo, respaldo: respaldo || undefined },
      {
        onSuccess: () => {
          setEscalar(null);
          toast.success("Validada por escalamiento → Por aprobar");
        },
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  }
  function confirmarDevolver(nota: string) {
    if (!devolver) return;
    devolverM.mutate(
      { id: devolver.id, nota: nota || undefined },
      {
        onSuccess: () => {
          setDevolver(null);
          toast.success("Devuelta a Contabilidad (Recibidas)");
        },
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  }

  return (
    <div className="flex flex-col gap-5 pb-20">
      <PageHeader
        title="Cuentas por pagar — Bandeja"
        description="Cada pestaña es una fase del trabajo. Todo se resuelve en la fila."
        actions={
          tiene("cxp.importar") ? (
            <div className="flex gap-2">
              <Button variant="secondary" onClick={() => navigate("/cxp/importar")}>
                Importar facturación
              </Button>
              <Button variant="secondary" onClick={() => navigate("/cxp/documentos/nuevo")}>
                Nuevo documento
              </Button>
            </div>
          ) : undefined
        }
      />

      {/* Pestañas de fase */}
      <div className="flex flex-wrap gap-2">
        {fasesVisibles.map((f) => {
          const r = resumen.get(f.k);
          const on = fase === f.k;
          return (
            <button
              key={f.k}
              type="button"
              onClick={() => cambiarFase(f.k)}
              className={cn(
                "flex min-w-32 flex-col items-start gap-0.5 rounded-lg border px-3 py-2 text-left transition-colors",
                on ? "border-accent bg-accent/5" : "border-border bg-surface-raised hover:bg-surface-muted",
              )}
            >
              <span className={cn("text-xs font-semibold", on ? "text-accent" : "text-content-muted")}>{f.label}</span>
              {/* La cartera abierta cruza varias etapas: el resumen por fase no la cuenta, así
                  que va «—» y el total real se muestra sobre la tabla. Una fase del flujo sin
                  trabajo sí es un cero de verdad y se imprime como cero. */}
              <span className="text-lg font-semibold leading-none tabular-nums text-content">
                {f.abierta ? "—" : (r?.cantidad ?? 0)}
              </span>
              <span className="text-[10.5px] tabular-nums text-content-muted">
                {f.abierta ? "todo lo que se debe" : formatMoneda(r?.monto ?? "0", "CRC")}
              </span>
            </button>
          );
        })}
      </div>

      {/* Filtros (aplican a la pestaña activa) */}
      <div className="flex flex-wrap items-end gap-3">
        <Input
          label="Buscar"
          value={qInput}
          onChange={(e) => setQInput(e.target.value)}
          // Los códigos de pago entran acá a propósito: el camino más frecuente es al revés del que
          // se ve, de un débito del estado de cuenta hacia la factura que lo explica. Se puede pegar
          // lo copiado del banco tal cual, con guion o sin él.
          placeholder="Proveedor, consecutivo, clave o código de pago…"
          className="min-w-64"
        />
        <Select
          label="Proveedor"
          value={provFiltro}
          onChange={(e) => setProvFiltro(e.target.value)}
          options={[{ value: "", label: "Todos" }, ...(proveedoresQ.data ?? []).map((p) => ({ value: p.id, label: p.nombre }))]}
          className="min-w-48"
        />
        <Select
          label="Gasto"
          value={gastoFiltro}
          onChange={(e) => setGastoFiltro(e.target.value)}
          options={[
            { value: "", label: "Todos" },
            ...(clasificacionesQ.data ?? []).map((c) => ({ value: c.id, label: `${c.concepto} › ${c.nombre}` })),
          ]}
          className="min-w-48"
        />
        <Select
          label="Prioridad"
          value={prioFiltro}
          onChange={(e) => setPrioFiltro(e.target.value)}
          // Las opciones salen del CATÁLOGO (mig 0121): con la lista escrita a mano, una prioridad
          // nueva no se podía filtrar aunque existiera. «Urgentes» reemplaza al viejo «AA» porque
          // lo que se quiere decir es «lo que se paga sí o sí», y eso ahora lo declara el catálogo
          // —sigue sirviendo aunque mañana haya tres prioridades urgentes—.
          options={[
            { value: "", label: "Todas" },
            { value: "urgentes", label: "Urgentes — se pagan sí o sí" },
            ...(prioridadesQ.data?.items ?? [])
              .filter((p) => p.activa)
              .map((p) => ({ value: p.codigo, label: `${p.codigo} — ${p.nombre}` })),
            { value: "con", label: "Cualquiera priorizada" },
            { value: "sin", label: "Sin prioridad" },
          ]}
          className="min-w-44"
        />
        <Input label="Monto ≥" value={montoMinIn} onChange={(e) => setMontoMinIn(e.target.value)} placeholder="0" inputMode="decimal" className="max-w-28" />
        <Input label="Monto ≤" value={montoMaxIn} onChange={(e) => setMontoMaxIn(e.target.value)} placeholder="—" inputMode="decimal" className="max-w-28" />
        {/* El selector va ANTES de las fechas a propósito: primero se decide qué fecha se está
            preguntando y después se escribe el rango. Al revés, uno llena las fechas y recién ahí
            descubre que estaba filtrando por la columna que no era. */}
        <Select
          label="Fecha de"
          value={campoFecha}
          onChange={(e) => setCampoFecha(e.target.value as typeof campoFecha)}
          options={[
            { value: "emision", label: "Emisión" },
            { value: "vencimiento", label: "Vencimiento" },
            { value: "pago", label: "Pago programado" },
            // «Pagado» es cuándo salió el dinero; «Pago programado» cuándo se pensaba pagar. La
            // diferencia es justo lo que se audita, así que son dos filtros y no uno.
            { value: "pagado", label: "Pagado (real)" },
          ]}
          className="min-w-40"
        />
        <Input label="Desde" type="date" value={desde} onChange={(e) => setDesde(e.target.value)} className="w-36" />
        <Input label="Hasta" type="date" value={hasta} onChange={(e) => setHasta(e.target.value)} className="w-36" />
        {conf.estados.includes(",") && (
          <Select
            label="Estado"
            value={estadoFiltro}
            onChange={(e) => setEstadoFiltro(e.target.value)}
            options={[
              { value: "", label: "Todos" },
              ...conf.estados.split(",").map((e) => ({ value: e, label: ETIQUETA_ESTADO[e as Documento["estado"]] ?? e })),
            ]}
            className="min-w-40"
          />
        )}
        {/*
          ORDENAR, EN LA BARRA Y NO EN LOS ENCABEZADOS.

          Los encabezados ordenables (`THOrden`) existen desde hace rato, pero solo en UNA de las
          nueve pestañas: `onOrden` se le pasaba únicamente a «Por pagar». En las otras ocho
          —Recibidas, Por validar, Por aprobar, De Contabilidad, En banco, Pagadas, Cartera
          abierta, Archivo— el servidor ya sabía ordenar por proveedor o por vencimiento y la
          pantalla no tenía por dónde pedírselo.

          Se resuelve acá y no copiando los encabezados a ocho tablas distintas: cada una tiene sus
          propias columnas, así que serían ocho cambios con ocho formas de equivocarse. Un solo
          control en la barra sirve a todas, y los encabezados de «Por pagar» siguen funcionando
          porque escriben el MISMO estado.

          El orden lo resuelve el SERVIDOR. Con 4.542 facturas y 100 por página, reordenar las
          filas visibles entre ellas no es ordenar la lista: es reacomodar una muestra.
        */}
        <Select
          label="Ordenar por"
          value={orden}
          onChange={(e) => setOrden(e.target.value)}
          options={[
            // El default de la Bandeja: la política del corte (AA primero, después lo que vence
            // antes). Se nombra para que se entienda por qué la lista empieza así.
            { value: "vencimiento", label: "Prioridad y vencimiento" },
            { value: "proveedor", label: "Proveedor (A→Z)" },
            { value: "proveedor_desc", label: "Proveedor (Z→A)" },
            { value: "vence", label: "Vencimiento (lo que vence antes)" },
            { value: "vence_desc", label: "Vencimiento (lo que vence después)" },
            { value: "monto_desc", label: "Monto (mayor primero)" },
            { value: "monto", label: "Monto (menor primero)" },
            { value: "emision_desc", label: "Emisión (lo más nuevo)" },
            { value: "emision", label: "Emisión (lo más viejo)" },
            { value: "departamento", label: "Departamento" },
            { value: "gasto", label: "Tipo de gasto" },
          ]}
          className="min-w-48"
        />
        {vencFiltro && (
          <button
            type="button"
            onClick={quitarVencimiento}
            title="Quitar el filtro de vencimiento"
            className="mb-0.5 inline-flex items-center gap-1.5 rounded-full border border-accent/50 bg-accent/5 px-3 py-1.5 text-xs font-semibold text-accent hover:bg-accent/10"
          >
            {ETIQUETA_VENCIMIENTO[vencFiltro]}
            <span aria-hidden>×</span>
          </button>
        )}
        {hayFiltros && (
          <Button variant="ghost" size="sm" onClick={limpiarFiltros}>
            Limpiar filtros
          </Button>
        )}
      </div>

      {/* Diálogo de motivo (contrapartida del archivo) */}
      {motivo && (
        <MotivoDialog
          titulo={motivo.titulo}
          pendiente={trans.isPending}
          onCancelar={() => setMotivo(null)}
          onConfirmar={(nota) => accion(motivo.ids, motivo.accion, motivo.ok, undefined, nota)}
        />
      )}

      {/* Botar un corte que todavía no salió de tesorería (mig 0129). Pide motivo como devolver y
          reabrir: el número del corte queda en la secuencia y alguien va a preguntar por el hueco. */}
      {descartando && (
        <MotivoDialog
          titulo={`Descartar el lote #${descartando.numero} (${descartando.cantidad} factura(s)) — vuelven a Por pagar`}
          ejemplo="Motivo… (ej. «se armó con la fecha de corte equivocada»)"
          pendiente={descartarLote.isPending}
          onCancelar={() => setDescartando(null)}
          onConfirmar={(nota) =>
            descartarLote.mutate(
              { loteId: descartando.id, motivo: nota },
              {
                onSuccess: () => {
                  setDescartando(null);
                  toast.success("Corte descartado — sus facturas volvieron a Por pagar");
                },
                onError: (err) => toast.error(mensajeError(err)),
              },
            )
          }
        />
      )}

      {/* «Ya se pagó por otro medio»: la salida honesta que antes no existía (mig 0102) */}
      {medioPago && (
        <MedioPagoDialog
          doc={medioPago}
          pendiente={cerrarOtroMedio.isPending}
          onCancelar={() => setMedioPago(null)}
          onConfirmar={(medio, mot, valeId) =>
            cerrarOtroMedio.mutate(
              { id: medioPago.id, medio, motivo: mot, valeId },
              {
                onSuccess: (res) => {
                  setMedioPago(null);
                  toast.success(
                    `Archivada como pagada por ${ETIQUETA_MEDIO_PAGO[medio]}` +
                      (res.salio_de_un_lote ? " · salió del corte en el que estaba" : ""),
                  );
                },
                onError: (err) => toast.error(mensajeError(err)),
              },
            )
          }
        />
      )}

      {/* Diálogo de validación de área (checklist de conformidad + respaldo obligatorio) */}
      {validar && (
        <ValidarDialog
          doc={validar}
          pendiente={validarM.isPending}
          onCancelar={() => setValidar(null)}
          onConfirmar={confirmarValidar}
        />
      )}

      {/* Diálogo de escalamiento (Dirección valida cuando el área está trancada) */}
      {escalar && (
        <EscalarDialog
          doc={escalar}
          pendiente={escalarM.isPending}
          onCancelar={() => setEscalar(null)}
          onConfirmar={confirmarEscalar}
        />
      )}

      {/* Diálogo de devolución a Contabilidad */}
      {devolver && (
        <MotivoDialog
          titulo={devolver.titulo}
          pendiente={devolverM.isPending}
          onCancelar={() => setDevolver(null)}
          onConfirmar={confirmarDevolver}
        />
      )}

      {/* Guardia proactiva: proveedor con anticipos sin aplicar al momento de aprobar */}
      {guardAprobar && (
        <ConfirmDialog
          titulo="Hay anticipos sin aplicar"
          descripcion={`${guardAprobar.provs.join(", ")} ${guardAprobar.provs.length === 1 ? "tiene" : "tienen"} anticipos con saldo disponible. Si aprueba sin aplicarlos, la factura sigue por su monto completo y el anticipo queda como saldo sin usar.`}
          impacto={["Para netear: abra el expediente de la factura (⋯ → 🔗 Aplicar anticipo) y vuelva a aprobar por el neto."]}
          textoConfirmar="Aprobar igual"
          tono="peligro"
          pendiente={trans.isPending}
          onConfirmar={() => {
            const ids = guardAprobar.ids;
            setGuardAprobar(null);
            accion(ids, "aprobar", ids.length === 1 ? "Aprobada → Por pagar" : "{n} aprobadas → Por pagar");
          }}
          onCancelar={() => setGuardAprobar(null)}
        />
      )}

      {/* Paginado. Antes acá decía «Mostrando 200 de 4.471 — afine los filtros para ver el resto»:
          decía la verdad pero era un callejón sin salida, porque no existía forma de ver el resto.
          Ahora el total sigue a la vista (para que cuadre con el tablero) y además se camina. */}
      {docsQ.data && docsQ.data.total > 0 && (
        <Paginador
          total={docsQ.data.total}
          pagina={pagina}
          porPagina={porPagina}
          enPantalla={items.length}
          onPagina={setPagina}
          onPorPagina={setPorPagina}
          etiqueta={docsQ.data.total === 1 ? "factura" : "facturas"}
        />
      )}

      {docsQ.isPending ? (
        <LoadingState label="Cargando facturas" />
      ) : docsQ.isError ? (
        <ErrorState message={mensajeError(docsQ.error)} onRetry={() => docsQ.refetch()} />
      ) : seVaciaLaPestanaDeBanco({
          fase,
          items: items.length,
          lotes: lotesQ.data?.length ?? 0,
          // Los cortes que todavía están en tesorería o con la gerencia retienen «Por pagar»: es
          // la única puerta al borrador, y la lista queda vacía justo al terminar de armarlo.
          borradores: (lotesQ.data ?? []).filter(
            (l) => l.estado === "ABIERTO" || l.estado === "EN_APROBACION",
          ).length,
          hayFiltros,
        }) ? (
        <EmptyState message={hayFiltros ? "Sin resultados con estos filtros." : fase === "rec" ? "Nada pendiente. Importe facturación para empezar." : "Nada pendiente en esta fase ✓"} />
      ) : fase === "rec" ? (
        <TabRecibidas
          items={items}
          sel={sel}
          onToggle={toggle}
          onToggleTodos={toggleTodos}
          onGasto={elegirGasto}
          onRevisar={revisar}
          onTipo={ciclarTipo}
          onBulkGasto={(g) => {
            const ids = [...sel];
            clasifMasiva.mutate(
              { ids, conceptoId: g.conceptoId, clasificacionId: g.clasificacionId, subclasificacionId: g.subclasificacionId },
              {
                onSuccess: (res) => {
                  setSel(new Set());
                  toast.success(`${res.exitosos} clasificadas: ${g.ruta}`);
                },
                onError: (err) => toast.error(mensajeError(err)),
              },
            );
          }}
          onBulkRevisar={() => {
            const docs = items.filter((d) => sel.has(d.id));
            const sinGasto = docs.filter((d) => !d.concepto_id).length;
            if (sinGasto) return toast.error(`⚠ ${sinGasto} sin gasto — clasificalas primero`);
            const viat = docs.filter((d) => d.tipo === "VIATICOS").map((d) => d.id);
            const norm = docs.filter((d) => d.tipo !== "VIATICOS").map((d) => d.id);
            if (viat.length) pedirMotivo("liquidar", viat, `Liquidar ${viat.length} viáticos`, "{n} viáticos liquidados");
            if (norm.length) accion(norm, "revisar", "{n} revisadas → Por aprobar");
          }}
          onBulkViaticos={() => {
            const ids = [...sel];
            tipoM.mutate(
              { ids, tipo: "VIATICOS" },
              {
                onSuccess: () => {
                  setSel(new Set());
                  // Marcar el tipo NO las archiva: quedan como viáticos y después se liquidan.
                  // Decirlo evita que alguien las dé por cerradas y las deje ahí.
                  toast.success(
                    `${ids.length} marcada(s) como viáticos — no se pagan por banco; archivalas con «Liquidar»`,
                  );
                },
                onError: (err) => toast.error(mensajeError(err)),
              },
            );
          }}
          onBulkLiquidar={() =>
            pedirMotivo("liquidar", [...sel], `Liquidar ${sel.size} factura(s)`, "{n} liquidadas")
          }
          onBulkAnular={() => pedirMotivo("anular", [...sel], `Anular ${sel.size} factura(s)`, "{n} anuladas")}
          onAccionFila={(id, acc, ok) =>
            acc === "denegar" || acc === "anular" || acc === "liquidar"
              ? pedirMotivo(acc, [id], tituloMotivo(acc), ok)
              : accion([id], acc, ok)
          }
          onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante}
          puedeRevisar={puedeRevisar}
          puedeRevision={puedeRevision}
          puedeAnticipos={puedeAnticipos}
          onAplicarAnticipo={irAAnticipos}
          puedeAprobar={puedeAprobar}
          onAprobarAnticipo={(id) => accion([id], "aprobar", "Anticipo aprobado → Por pagar")}
          pendiente={trans.isPending || tipoM.isPending}
        />
      ) : fase === "val" ? (
        <TabValidar
          items={items}
          departamentos={departamentosQ.data ?? []}
          onAsignarDepto={asignarDepto}
          onValidar={(d) => setValidar(d)}
          onEscalar={(d) => setEscalar(d)}
          onDevolver={(d) => setDevolver({ id: d.id, titulo: `Devolver a Contabilidad — ${d.proveedor}` })}
          onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante}
          puedeValidar={puedeValidar}
          puedeEscalar={puedeEscalar}
          puedeAnticipos={puedeAnticipos}
          onAplicarAnticipo={irAAnticipos}
          puedeAprobar={puedeAprobar}
          onAprobarDirecto={(id) => accion([id], "aprobar", "Aprobada (documento interno) → Por pagar")}
          asignandoDepto={asignarDepM.isPending}
        />
      ) : fase === "apr" ? (
        <TabAprobar
          items={items}
          sel={sel}
          onToggle={toggle}
          onToggleTodos={toggleTodos}
          onAprobar={(id) => aprobarConGuardia([id])}
          onBulk={() => aprobarConGuardia([...sel])}
          onPrioridad={cambiarPrioridad}
          onAccionFila={(id, acc, ok) =>
            acc === "anular" ? pedirMotivo(acc, [id], "Anular factura", ok) : accion([id], acc, ok)
          }
          onCerrarOtroMedio={setMedioPago}
          onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante}
          puedeAprobar={puedeAprobar}
          puedeRevision={puedeRevision}
          puedeAnticipos={puedeAnticipos}
          onAplicarAnticipo={irAAnticipos}
          pendiente={trans.isPending}
        />
      ) : fase === "cnt" ? (
        <TabContabilidad
          items={items}
          totalFiltro={docsQ.data?.total ?? items.length}
          montoTotal={resumen.get("cnt")?.monto ?? ""}
          onAprobar={aprobarDeContabilidad}
          onQuitarMarca={(d) => {
            // Si la marca es HEREDADA (proveedor o rubro), poner `null` la deja igual: seguiría
            // heredándola y el aviso de éxito mentiría. Para sacar ESTA factura hay que forzar
            // `false`. Solo cuando la marca es de la factura misma se vuelve a heredar.
            const heredada = d.contabilidad_origen !== "FACTURA";
            quitarMarcaM.mutate(
              { id: d.id, valor: heredada ? false : null },
              {
                onSuccess: () =>
                  toast.success(
                    heredada
                      ? "Esta factura la valida el área (el proveedor/rubro sigue marcado)."
                      : "Marca quitada: vuelve a heredar del proveedor/rubro.",
                  ),
                onError: (e) => toast.error(limpiarError(mensajeError(e))),
              },
            );
          }}
          onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante}
          onGasto={elegirGasto}
          onAccionFila={(id, acc, ok) => pedirMotivo(acc, [id], tituloMotivo(acc), ok)}
          puedeAprobar={puedeAprobarConta}
          puedeMarcar={puedeMarcarConta}
          puedeClasificar={tiene("cxp.clasificar")}
          puedeRevision={puedeRevision}
          pendiente={aprobarContaM.isPending || quitarMarcaM.isPending}
        />
      ) : fase === "pag" ? (
        <TabPagar
          items={items}
          sel={sel}
          preselRef={preselRef}
          setSel={setSel}
          onToggle={toggle}
          orden={orden}
          onOrden={setOrden}
          crearLote={(fecha, modo) => {
            const ids = [...sel];
            crearLote.mutate(
              { fechaCorte: fecha, ids, modo },
              {
                onSuccess: async (lote) => {
                  setSel(new Set());
                  // El corte pudo salir MÁS CHICO de lo que se pidió: lo que no entró no se paga, y
                  // callarlo es lo que dejó pasar el lote #17. Se avisa antes de hablar de la macro.
                  const fuera = lote.fuera ?? [];
                  if (fuera.length > 0) {
                    toast.error(
                      `${fuera.length} factura(s) NO entraron al lote #${lote.numero}: ` +
                        fuera
                          .slice(0, 3)
                          .map((f) => `${f.proveedor || f.consecutivo} (${f.motivo})`)
                          .join(" · ") +
                        (fuera.length > 3 ? ` y ${fuera.length - 3} más` : ""),
                    );
                  }
                  // EL CORTE NACE EN BORRADOR Y NO BAJA NINGÚN ARCHIVO (8-dic-2026).
                  //
                  // Hasta acá esto creaba el lote y en el mismo gesto pedía la macro. Desde la mig
                  // 0123 la macro está trancada hasta que la gerencia apruebe, así que esa bajada
                  // FALLABA SIEMPRE: el corte quedaba bien hecho y el usuario se llevaba un
                  // «la macro no se pudo generar». Un botón que promete un archivo que no puede
                  // salir enseña a ignorar los errores.
                  //
                  // Ahora el borrador es el producto del botón: se revisa, se le agrega o se le
                  // saca, y recién después se manda a la gerencia. La macro sale del corte
                  // aprobado, en «En banco».
                  //
                  // `cantidad` son FACTURAS. En el modo agrupado no son lo mismo que las
                  // transferencias, y decir «3 pagos» cuando sale una sola haría cuadrar mal el banco.
                  toast.success(
                    `Lote #${lote.numero} en borrador: ${lote.cantidad} factura(s)` +
                      (lote.modo_pago === "PROVEEDOR" ? ", agrupadas por proveedor" : "") +
                      `. Revíselo acá arriba y mandalo a la gerencia; la macro sale cuando lo aprueben.`,
                  );
                  // Se QUEDA en «Por pagar»: es donde está la franja del borrador, y donde se
                  // marcan las facturas que todavía falten por meterle.
                },
                // El 422 LOTE_VACIO trae la lista factura por factura en `fuera`, y hasta ahora el
                // cliente la tiraba: el toast decía «ninguna de las 3 se puede cortar» y nadie sabía
                // cuál ni por qué. El mensaje del servidor ya resume los motivos; acá se le agregan
                // los nombres, que es lo que el usuario está mirando en la pantalla.
                onError: (err) => {
                  const fuera = err instanceof ApiError ? leerFuera(err.body) : [];
                  toast.error(
                    mensajeError(err) +
                      (fuera.length > 0
                        ? ` — ${fuera
                            .slice(0, 3)
                            .map((f) => f.proveedor || f.consecutivo)
                            .join(", ")}${fuera.length > 3 ? ` y ${fuera.length - 3} más` : ""}`
                        : ""),
                  );
                },
              },
            );
          }}
          onPrioridad={cambiarPrioridad}
          onAccionFila={(id, acc, ok) =>
            acc === "anular" ? pedirMotivo(acc, [id], "Anular factura", ok) : accion([id], acc, ok)
          }
          onCerrarOtroMedio={setMedioPago}
          onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante}
          lotes={lotesQ.data ?? []}
          onVerCorte={(loteId, numero) => setViendoReporte({ loteId, numero })}
          onDescartarCorte={setDescartando}
          onAgregarAlCorte={agregarLoMarcadoAlCorte}
          agregandoAlCorte={agregarAlLote.isPending}
          puedePagar={puedePagar}
          puedeRevision={puedeRevision}
          creando={crearLote.isPending}
        />
      ) : fase === "bco" ? (
        <TabBanco
          items={items}
          lotes={lotesQ.data ?? []}
          onPagada={(id) => accion([id], "pagar", "Pagada ✓ — adjunte el comprobante en Pagadas")}
          onRebota={(id) => pedirMotivo("rebotar", [id], "Motivo del rebote (banco)", "Rebotada — puede reintentarla en otro corte")}
          onReintentar={(id) => accion([id], "reintentar", "De vuelta en Por pagar")}
          onReporte={(loteId, numero) => setViendoReporte({ loteId, numero })}
          onMacro={async (loteId, numero) => {
            await bajarMacro(loteId, numero, toast);
          }}
          puedePagar={puedePagar}
          pendiente={trans.isPending}
        />
      ) : fase === "pgd" ? (
        <TabPagadas
          items={items}
          onAdjuntar={(id, archivo) => {
            // Reemplazar el adjunto deja la factura como NO ENVIADA (el proveedor no tiene el PDF
            // nuevo): se dice acá, porque si no el badge «Enviado ✓» desaparece sin explicación.
            const reemplazo = items.find((d) => d.id === id)?.comprobante_enviado_en;
            setAdjuntandoId(id);
            adjuntar.mutate(
              { id, archivo },
              {
                onSuccess: () =>
                  toast.success(
                    reemplazo
                      ? "Comprobante reemplazado: la factura vuelve a quedar como no enviada"
                      : "Comprobante adjuntado",
                  ),
                onError: (e) => toast.error(mensajeError(e)),
                onSettled: () => setAdjuntandoId(null),
              },
            );
          }}
          onEnviar={(id, destino) => {
            setEnviandoId(id);
            enviar.mutate({ id, destino }, {
              onSuccess: (r) => toast.success(fraseEnvioOK(r)),
              // El fallo del correo QUEDA REGISTRADO en la bitácora del documento: el mensaje del
              // servidor ya viene escrito para el operador, así que se muestra tal cual.
              onError: (e) => toast.error(limpiarError(mensajeError(e))),
              onSettled: () => setEnviandoId(null),
            });
          }}
          onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante}
          puede={puedeComprobante}
          adjuntandoId={adjuntandoId}
          enviandoId={enviandoId}
        />
      ) : fase === "abi" ? (
        <TabCarteraAbierta items={items} hoy={HOY} onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante} />
      ) : (
        <TabArchivo items={items} onVer={(id) => navigate(`/cxp/documentos/${id}`)}
          onVerComprobante={setViendoComprobante} />
      )}

      {/* El visor de la factura. Es el MISMO componente de CxP › Recepción: una sola
          implementación para las dos puertas, así no pueden divergir. Solo se monta cuando hay una
          recepción elegida, para no pedir el XML de fondo. */}
      {viendoComprobante && (
        <VisorComprobante recepcionId={viendoComprobante} onCerrar={() => setViendoComprobante(null)} />
      )}
      {/* Qué cubre cada transferencia del lote. Solo se monta cuando se pide: el reporte recorre
          las facturas del corte y no tiene por qué cargarse de fondo. */}
      {viendoReporte && (
        <ReporteLotePanel
          loteId={viendoReporte.loteId}
          numero={viendoReporte.numero}
          onCerrar={() => setViendoReporte(null)}
        />
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Diálogo de motivo (contrapartida al denegar/anular/liquidar/rebotar)
// ---------------------------------------------------------------------------
function MotivoDialog({
  titulo,
  pendiente,
  onConfirmar,
  onCancelar,
  ejemplo,
}: {
  titulo: string;
  pendiente: boolean;
  onConfirmar: (nota: string) => void;
  onCancelar: () => void;
  /**
   * El ejemplo del recuadro. Por defecto habla de caja chica, que es el caso que lo estrenó; con
   * otras acciones ese ejemplo desorienta —al descartar un corte no viene a cuento un almuerzo—,
   * y un ejemplo fuera de lugar enseña a ignorar el campo.
   */
  ejemplo?: string;
}) {
  const [nota, setNota] = useState("");
  return createPortal(
    <div className="fixed inset-0 z-[95] flex items-center justify-center bg-black/40 p-4" onMouseDown={(e) => e.target === e.currentTarget && onCancelar()}>
      <div className="w-full max-w-md rounded-xl border border-border bg-surface-raised p-5 shadow-lifted">
        <h2 className="mb-1 text-base font-semibold text-content">{titulo}</h2>
        <p className="mb-3 text-xs text-content-muted">
          El motivo queda en el expediente y en el Archivo (quién, cuándo y por qué).
        </p>
        <textarea
          value={nota}
          onChange={(e) => setNota(e.target.value)}
          autoFocus
          placeholder={ejemplo ?? "Motivo / detalle… (ej. «almuerzo atención familia Rojas, pagado con caja chica»)"}
          className="mb-3 min-h-24 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-content placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        />
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancelar}>
            Cancelar
          </Button>
          <Button onClick={() => onConfirmar(nota.trim())} loading={pendiente}>
            Confirmar
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

/**
 * «Ya se pagó por otro medio» (mig 0102).
 *
 * Existe porque la única salida que había para una factura de contado ya pagada era ANULARLA, y
 * anular dice «esta factura no existió» cuando el dinero salió de verdad: el gasto desaparece de
 * los libros y el proveedor queda sin su cuenta saldada.
 *
 * El motivo es obligatorio (20 caracteres) por la misma razón que al liberar: el vale de caja
 * chica no lleva la clave del comprobante, así que esta frase es lo único que permite reconstruir
 * un doble pago meses después.
 */
function MedioPagoDialog({
  doc,
  pendiente,
  onConfirmar,
  onCancelar,
}: {
  doc: Documento;
  pendiente: boolean;
  onConfirmar: (medio: MedioPagoAlterno, motivo: string, valeId: string) => void;
  onCancelar: () => void;
}) {
  const [medio, setMedio] = useState<MedioPagoAlterno>("CAJA_CHICA");
  const [motivo, setMotivo] = useState("");
  const [valeId, setValeId] = useState("");
  const faltan = 20 - motivo.trim().length;
  const listo = faltan <= 0;

  return createPortal(
    <div
      className="fixed inset-0 z-[95] flex items-center justify-center bg-black/40 p-4"
      onMouseDown={(e) => e.target === e.currentTarget && onCancelar()}
    >
      <div className="w-full max-w-lg rounded-xl border border-border bg-surface-raised p-5 shadow-lifted">
        <h2 className="mb-1 text-base font-semibold text-content">Ya se pagó por otro medio</h2>
        <p className="mb-4 text-xs text-content-muted">
          {doc.proveedor} · {doc.consecutivo || "sin consecutivo"} ·{" "}
          {formatMoneda(doc.total, doc.moneda)}
        </p>

        <p className="mb-2 text-xs font-medium uppercase tracking-wide text-content-muted">Con qué se pagó</p>
        <div className="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-4">
          {(Object.keys(ETIQUETA_MEDIO_PAGO) as MedioPagoAlterno[]).map((m) => (
            <button
              key={m}
              type="button"
              onClick={() => {
                setMedio(m);
                // El vale es del fondo fijo: con otro medio no aplica, y dejarlo escrito haría
                // que el servidor rechace el envío por una casilla que ya no se ve.
                if (m !== "CAJA_CHICA") setValeId("");
              }}
              className={cn(
                "rounded-lg border px-3 py-2 text-sm capitalize transition-colors",
                medio === m
                  ? "border-accent bg-accent/10 font-medium text-accent"
                  : "border-border text-content hover:border-accent/50",
              )}
            >
              {ETIQUETA_MEDIO_PAGO[m]}
            </button>
          ))}
        </div>

        <label className="mb-1 block text-xs font-medium uppercase tracking-wide text-content-muted">
          Cómo y cuándo se pagó
        </label>
        <textarea
          value={motivo}
          onChange={(e) => setMotivo(e.target.value)}
          autoFocus
          placeholder="ej. «vale 214 del fondo de Cartago, pagado el 3 de setiembre»"
          className="min-h-20 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-content placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        />
        <p className="mb-3 mt-1 text-[11px] text-content-muted">
          {listo
            ? "Queda en el expediente con su nombre y la fecha."
            : `Faltan ${faltan} caracteres — es lo único que permite reconstruir un doble pago meses después.`}
        </p>

        {medio === "CAJA_CHICA" && (
          <div className="mb-4">
            <label className="mb-1 block text-xs font-medium uppercase tracking-wide text-content-muted">
              Vale del fondo <span className="normal-case text-content-muted">(opcional)</span>
            </label>
            <input
              value={valeId}
              onChange={(e) => setValeId(e.target.value)}
              placeholder="id del vale, si ya está cargado"
              className="w-full rounded-lg border border-border bg-surface px-3 py-2 font-mono text-xs text-content placeholder:font-sans placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
            />
          </div>
        )}

        {doc.lote_id && (
          <p className="mb-3 rounded-lg border border-pendiente/40 bg-pendiente/5 px-3 py-2 text-xs text-pendiente">
            Esta factura está en el corte #{doc.lote_numero || "—"}. Al cerrarla sale de ese corte,
            así que la macro va a llevar una línea menos.
          </p>
        )}

        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancelar}>
            Cancelar
          </Button>
          <Button disabled={!listo} onClick={() => onConfirmar(medio, motivo.trim(), valeId.trim())} loading={pendiente}>
            Archivar como pagada
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

/**
 * El total de un corte o de un lote, en LA MONEDA EN QUE SE VA A PAGAR.
 *
 * Antes se sumaba `total_crc` y se rotulaba ₡ siempre, así que un corte de USD 384,20 se anunciaba
 * como «₡174 015,71» — mientras la fila de abajo, en la misma pantalla, decía «USD 384,20». El
 * archivo que se sube al banco va en dólares; el número que se lee antes de subirlo tiene que ir
 * en dólares también.
 *
 * Cuando la moneda no es colones se muestra el equivalente al lado: el monto en colones sigue
 * haciendo falta para cuadrar contra el presupuesto, solo que ya no es el titular.
 */
function TotalEnSuMoneda({ docs }: { docs: { moneda?: string; total?: string; total_crc?: string }[] }) {
  const grupos = totalesPorMoneda(docs);
  if (grupos.length === 0) return <>{formatMoneda("0", "CRC")}</>;
  return (
    <>
      {grupos.map((g, i) => (
        <span key={g.moneda}>
          {i > 0 && <span className="text-content-muted"> + </span>}
          {formatMoneda(String(g.total), g.moneda)}
          {g.moneda !== "CRC" && (
            <span className="ml-1 text-xs font-normal text-content-muted">
              = {formatMoneda(String(g.totalCRC), "CRC")}
            </span>
          )}
        </span>
      ))}
    </>
  );
}

// Chip de prioridad interna: un clic la hace subir por el catálogo y vuelve a «sin prioridad».
function PrioChip({ doc, onCiclar }: { doc: Documento; onCiclar?: (d: Documento) => void }) {
  // El catálogo se pide con el hook y no por prop: ya está en caché —lo pide la página— así que
  // las cientos de filas de la tabla lo leen de ahí sin un solo viaje de más, y el componente no
  // obliga a enhebrar la misma lista por tres niveles de props.
  const prioridades = usePrioridades(true).data?.items ?? [];
  // El color sale del CATÁLOGO (mig 0121): con los dos códigos escritos acá, una prioridad nueva
  // salía siempre gris, indistinguible de «sin prioridad» en la columna que dice qué se paga antes.
  const estilos: Record<string, string> = {
    negativo: "bg-negativo/15 text-negativo",
    pendiente: "bg-pendiente/15 text-pendiente",
    positivo: "bg-positivo/15 text-positivo",
    accent: "bg-accent/15 text-accent",
    neutral: "bg-surface-muted text-content-muted",
  };
  const delCatalogo = prioridades.find((p) => p.codigo === doc.prioridad);
  const estilo = delCatalogo
    ? (estilos[delCatalogo.tono] ?? estilos.neutral!)
    : "bg-surface-muted text-content-muted";
  const label = doc.prioridad || "—";
  if (!onCiclar) return <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-bold", estilo)}>{label}</span>;
  return (
    <button
      type="button"
      onClick={() => onCiclar(doc)}
      title="Prioridad interna: AA se paga sí o sí · A puede esperar · — normal"
      className={cn("rounded-full border border-dashed border-transparent px-2 py-0.5 text-[10px] font-bold hover:border-border", estilo)}
    >
      {label}
    </button>
  );
}

// ---------------------------------------------------------------------------
// Menú ⋯ por fila (portal con posición fija: no lo recorta la tabla)
// ---------------------------------------------------------------------------
interface MenuItem {
  label: string;
  onClick: () => void;
  tono?: "neg";
}

function Dots({ items }: { items: MenuItem[] }) {
  const [pos, setPos] = useState<{ x: number; y: number } | null>(null);
  useEffect(() => {
    if (!pos) return;
    const cerrar = () => setPos(null);
    document.addEventListener("mousedown", cerrar);
    document.addEventListener("scroll", cerrar, true);
    return () => {
      document.removeEventListener("mousedown", cerrar);
      document.removeEventListener("scroll", cerrar, true);
    };
  }, [pos]);
  return (
    <>
      <button
        type="button"
        title="Más acciones"
        onClick={(e) => {
          const r = e.currentTarget.getBoundingClientRect();
          setPos({ x: Math.min(r.right - 240, window.innerWidth - 250), y: r.bottom + 4 });
        }}
        className="rounded-md border border-transparent px-2 py-1 font-bold tracking-widest text-content-muted hover:border-border"
      >
        ⋯
      </button>
      {pos &&
        createPortal(
          <div
            style={{ position: "fixed", left: Math.max(8, pos.x), top: pos.y, zIndex: 90 }}
            className="w-60 overflow-hidden rounded-xl border border-border bg-surface-raised py-1 shadow-lifted"
            onMouseDown={(e) => e.stopPropagation()}
          >
            {items.map((it) => (
              <button
                key={it.label}
                type="button"
                onClick={() => {
                  setPos(null);
                  it.onClick();
                }}
                className={cn("block w-full px-3 py-2 text-left text-sm hover:bg-surface-muted", it.tono === "neg" && "text-negativo")}
              >
                {it.label}
              </button>
            ))}
          </div>,
          document.body,
        )}
    </>
  );
}

/**
 * Título del diálogo que pide el motivo. Una sola definición: el mismo diálogo se abre ahora desde
 * dos colas distintas (Recibidas y De Contabilidad) y no puede llamarse distinto según de dónde
 * venga — es la misma acción y la misma contrapartida.
 */
function tituloMotivo(acc: AccionMasiva): string {
  switch (acc) {
    case "denegar":
      return "Denegar factura";
    case "anular":
      return "Anular factura";
    case "liquidar":
      return "Liquidar viáticos (sin pago)";
    default:
      return "Motivo";
  }
}

/**
 * Cómo se llama el orden vigente, para rotular la lista cuando deja de agruparse por vencimiento.
 * Sin rótulo, la tabla pierde sus tres tramos y no queda nada que diga por qué.
 */
function etiquetaOrden(orden: string): string {
  const base = orden.replace(/_desc$/, "");
  const dir = orden.endsWith("_desc") ? " (de mayor a menor)" : "";
  const nombres: Record<string, string> = {
    proveedor: "Ordenadas por proveedor",
    departamento: "Ordenadas por departamento",
    gasto: "Ordenadas por tipo de gasto",
    prioridad: "Ordenadas por prioridad",
    vence: "Ordenadas por vencimiento",
    monto: "Ordenadas por monto",
    emision: "Ordenadas por fecha de emisión",
  };
  return (nombres[base] ?? "Todas") + dir;
}

/**
 * Encabezado que ordena. El primer clic ordena ascendente; el segundo, descendente.
 *
 * `clave` es la del catálogo del servidor («proveedor», «monto», «prioridad»…), y la variante
 * descendente es la misma con el sufijo `_desc`. La flecha no es decoración: sin ella, dos clics
 * seguidos se ven igual y nadie sabe en qué sentido quedó.
 */
function THOrden({
  clave,
  orden,
  onOrden,
  children,
  className,
}: {
  clave: string;
  orden: string;
  onOrden: (o: string) => void;
  children: React.ReactNode;
  className?: string;
}) {
  const activo = orden === clave || orden === `${clave}_desc`;
  const desc = orden === `${clave}_desc`;
  return (
    <TH className={className}>
      <button
        type="button"
        onClick={() => onOrden(desc ? clave : activo ? `${clave}_desc` : clave)}
        className={cn(
          "inline-flex items-center gap-1 hover:text-content",
          activo ? "font-bold text-content" : "text-content-muted",
        )}
        title={`Ordenar por ${String(children)}`}
      >
        {children}
        <span aria-hidden className={cn("text-[9px]", !activo && "opacity-30")}>
          {activo ? (desc ? "▼" : "▲") : "▲"}
        </span>
      </button>
    </TH>
  );
}

// ---------------------------------------------------------------------------
// Celdas compartidas
// ---------------------------------------------------------------------------

/**
 * El código con el que ESTE pago sale en el estado de cuenta, para copiarlo de un clic.
 *
 * ── POR QUÉ ES UN BOTÓN Y NO TEXTO ─────────────────────────────────────────────────────────────
 *
 * El código son 12 caracteres hexadecimales en letra chica, y transcribirlos a ojo falla: entre
 * «CXP-12B8CF71477D» y «CXP-1288CF71477D» hay un carácter de diferencia y las dos se leen igual en
 * pantalla. Quien escribe el código mal no recibe «te equivocaste»: recibe CERO resultados, que es
 * indistinguible de «esa factura no existe». Copiarlo es la única forma de que el cruce funcione
 * siempre, así que el código se copia, no se lee.
 *
 * Cuál código: el de la REMESA si la factura se pagó agrupada, porque es el que viaja al banco; el
 * propio si se pagó sola. Es la misma regla de CeldaPagoBanco.
 */
function CodigoDePago({ d, className }: { d: Documento; className?: string }) {
  const [copiado, setCopiado] = useState(false);
  const codigo = d.remesa ? d.remesa.huella : d.huella;
  if (!codigo) return null;
  const referencia = d.remesa ? d.remesa.referencia : d.consecutivo ? `FC ${d.consecutivo.slice(-6)}` : "";
  // Lo que se copia es lo mismo que la macro mandó al banco: la referencia legible y el código.
  const aCopiar = [referencia, codigo].filter(Boolean).join(" ");
  return (
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        void copiarAlPortapapeles(aCopiar).then((ok) => {
          if (!ok) return;
          setCopiado(true);
          window.setTimeout(() => setCopiado(false), 1500);
        });
      }}
      title={`Copiar «${aCopiar}» para buscarlo en el estado de cuenta. El banco devuelve el código sin el guion (${codigo.replace("-", "")}).`}
      className={cn(
        "group inline-flex max-w-full items-center gap-1 rounded font-mono text-[11px] text-content-muted hover:text-accent",
        className,
      )}
    >
      <span className="truncate">{copiado ? "copiado ✓" : codigo}</span>
      {!copiado && <span className="opacity-0 transition-opacity group-hover:opacity-100">⧉</span>}
    </button>
  );
}

/**
 * Código interno del pago: lo que permite seguirlo de punta a punta.
 *
 * Dos datos distintos y los dos hacen falta. `FC 000093` son los últimos 6 dígitos del consecutivo
 * y es lo que el PROVEEDOR ve en su estado de cuenta; la huella `CXP-…` es lo que el sistema usa
 * para conciliar, y solo existe desde que la factura se programa. Una factura todavía aprobada no
 * tiene huella, y eso no es una falla: se dice, en vez de dejar un blanco que parezca un error.
 */
function CeldaCodigoInterno({ d }: { d: Documento }) {
  const fc = d.consecutivo ? `FC ${d.consecutivo.slice(-6)}` : "";
  return (
    <TD className="whitespace-nowrap font-mono text-[11px]">
      {fc ? <span className="block text-content">{fc}</span> : <span className="block text-content-muted">—</span>}
      {d.huella ? (
        <CodigoDePago d={d} className="block" />
      ) : (
        <span className="block text-[10px] text-content-muted">se asigna al cortar</span>
      )}
    </TD>
  );
}

function CeldaProveedor({
  d,
  onTipo,
  mostrarDepto,
  sinConsecutivo,
}: {
  d: Documento;
  onTipo?: (d: Documento) => void;
  /** Muestra el departamento (centro de costo) bajo el proveedor — seguimiento tras la validación. */
  mostrarDepto?: boolean;
  /** La tabla ya tiene columna «Código»: no repetir el consecutivo bajo el nombre. */
  sinConsecutivo?: boolean;
}) {
  const devuelta = d.estado === "RECIBIDO" && !!d.nota_revision;
  const anticipoDisp =
    d.proveedor_anticipo_disponible &&
    d.tipo !== "ANTICIPO" &&
    (d.estado === "RECIBIDO" || d.estado === "REVISADO" || d.estado === "VALIDADO_DEPTO");
  return (
    <TD>
      <div className="flex items-center gap-2">
        <span className="font-semibold text-content">{d.proveedor}</span>
        {onTipo ? (
          <button
            type="button"
            onClick={() => onTipo(d)}
            title="Clic: cambiar tipo"
            className={cn(
              "rounded-full border border-dashed border-transparent px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide hover:border-border",
              d.tipo === "CXP" ? "bg-surface-muted text-content-muted" : "bg-pendiente/15 text-pendiente",
            )}
          >
            {ETIQUETA_TIPO[d.tipo] ?? d.tipo}
          </button>
        ) : (
          d.tipo !== "CXP" && (
            <span className="rounded-full bg-surface-muted px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-content-muted">
              {ETIQUETA_TIPO[d.tipo] ?? d.tipo}
            </span>
          )
        )}
        {devuelta && (
          <span
            title={`Devuelta a Contabilidad: ${d.nota_revision}`}
            className="rounded-full bg-pendiente/15 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-pendiente"
          >
            ↩ Devuelta
          </span>
        )}
        {anticipoDisp && (
          <span
            title="Este proveedor tiene un anticipo con saldo. Abra el expediente para aplicarlo."
            className="rounded-full bg-accent/15 px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-accent"
          >
            🔗 anticipo
          </span>
        )}
      </div>
      {/* El consecutivo va acá en las pestañas que NO tienen columna propia para él. Donde sí la
          hay («Por pagar»), repetirlo en la misma fila es ruido justo donde se pidió claridad. */}
      {!sinConsecutivo && (
        <div className="font-mono text-[11px] text-content-muted">{d.consecutivo || d.clave.slice(0, 14) + "…"}</div>
      )}
      {/* El código de pago, en TODA pestaña donde la factura ya tiene uno.
          Vivía solo en «Por pagar» y «Pagadas», y faltaba justo en «En banco» —la pestaña donde se
          acaba de subir la macro y donde se cruza contra el estado de cuenta— y en «Cartera
          abierta». Va acá, pegado al consecutivo, y no como columna propia: así aparece en todas sin
          ensanchar ninguna tabla, y calla solo cuando la factura todavía no tiene código. */}
      <CodigoDePago d={d} className="mt-0.5" />
      {mostrarDepto && d.departamento && (
        <div className="mt-0.5 text-[11px] text-content-muted">🏢 {d.departamento}</div>
      )}
    </TD>
  );
}
function CeldaVence({ d }: { d: Documento }) {
  const p = prioridad(d);
  return (
    <TD className="whitespace-nowrap tabular-nums">
      {d.fecha_vencimiento ? formatFecha(d.fecha_vencimiento) : "—"}
      <span className={cn("block text-[11px]", p.cls)}>{p.label}</span>
    </TD>
  );
}
/**
 * Monto: EN LA MONEDA DE LA FACTURA.
 *
 * Hasta el 9-oct-2026 esta celda pintaba `total_crc` con «CRC» fijo, así que una factura en dólares
 * se veía convertida a colones y nada lo decía: «las facturas que entran en dólares se están
 * convirtiendo en colones, y eso está mal — en la operativa diaria las facturas de dólares se pagan
 * en dólares». El detalle de la factura siempre lo mostró bien; era la lista, que es donde se
 * trabaja todos los días, la que mentía.
 *
 * El equivalente en colones no se pierde: va debajo, en chico, y SOLO cuando la factura no es en
 * colones. Para una factura en colones sería el mismo número dos veces.
 */
function CeldaMonto({ d }: { d: Documento }) {
  const moneda = d.moneda || "CRC";
  const esExtranjera = moneda !== "CRC";
  // Los anticipos solo netean entre colones (ErrMonedaNoNeteable), así que el neto siempre es
  // CRC y solo aparece en facturas en colones.
  if (toNumber(d.anticipos_aplicados) > 0) {
    return (
      <TD className="text-right tabular-nums">
        <span className="block font-medium">{formatMoneda(d.neto_crc, "CRC")}</span>
        <span
          className="block text-[10.5px] text-content-muted"
          title={`Total ${formatMoneda(d.total_crc, "CRC")} − anticipos ${formatMoneda(d.anticipos_aplicados, "CRC")}`}
        >
          🔗 neto · de {formatMoneda(d.total_crc, "CRC")}
        </span>
      </TD>
    );
  }
  return (
    <TD className="text-right tabular-nums">
      <span className={cn("block", esExtranjera && "font-medium text-accent")}>
        {formatMoneda(d.total, moneda)}
      </span>
      {esExtranjera && (
        <span
          className="block text-[10.5px] text-content-muted"
          title="Equivalente en colones con el tipo de cambio de la factura. Se paga en la moneda de arriba."
        >
          ≈ {formatMoneda(d.total_crc, "CRC")}
        </span>
      )}
    </TD>
  );
}

/**
 * Celda «Pago»: el código con el que este pago sale en el estado de cuenta y, si ya se conció, el
 * movimiento del banco.
 *
 * El código se muestra SIEMPRE que exista, conciliado o no: es el texto que viaja dentro de la
 * descripción del pago, así que es con lo que se busca a mano mientras el enlace no está. Ojo con
 * una trampa real: el banco devuelve la huella SIN el guion («CXP54A4281AE49A»), de modo que
 * buscarla tal cual no siempre calza. Por eso la celda ofrece las dos formas en el `title`.
 *
 * CUÁL código es la decisión que importa. Cuando la factura va dentro de un pago agrupado, su
 * propia huella NO viaja a ninguna parte: lo que sale en la macro, y lo único que vuelve del banco,
 * es el de la remesa («REM 0035-01 CXPR-…»). Mostrar la huella de la factura ahí era darle a quien
 * cuadra un código que el estado de cuenta jamás iba a traer —y encima recomendárselo para buscar—.
 * Así que manda el de la remesa, y la huella propia queda en el `title`, que es donde sirve: para
 * reconocer la factura por dentro, no para cruzarla contra el banco.
 */
function CeldaPagoBanco({ d }: { d: Documento }) {
  const p = d.pago_banco;
  const r = d.remesa;
  const codigo = r ? r.huella : d.huella;
  return (
    <TD className="whitespace-nowrap text-sm">
      {p ? (
        <span className="block">
          {formatFecha(p.fecha)} · {p.cuenta || p.banco || "—"}
        </span>
      ) : d.pagado_en ? (
        /* CUÁNDO se marcó pagada, cuando el banco todavía no la confirmó.
           Son dos fechas distintas y la de arriba es la buena: la del MOVIMIENTO es la del
           estado de cuenta. Esta es la que el sistema registró, y mientras no haya movimiento
           es lo único que hay — decir solo «sin enlazar al banco» escondía que la factura sí
           tiene una fecha de pago declarada (19-oct-2026). */
        <span className="block">
          {formatFecha(d.pagado_en)}
          <span className="ml-1 text-[10.5px] text-content-muted">· sin enlazar al banco</span>
        </span>
      ) : (
        <span className="block text-content-muted">Sin enlazar al banco</span>
      )}
      {r ? (
        <span
          className="block text-[10.5px] text-content-muted"
          title={`Pago agrupado: una sola transferencia cubre ${r.facturas} ${r.facturas === 1 ? "factura" : "facturas"} de este proveedor. La huella propia de esta factura (${d.huella || "—"}) no viaja al banco.`}
        >
          {r.referencia} · {r.facturas} {r.facturas === 1 ? "factura" : "facturas"}
        </span>
      ) : null}
      {codigo ? (
        <CodigoDePago d={d} className="block" />
      ) : (
        <span className="block text-[10.5px] text-content-muted">sin código todavía</span>
      )}
    </TD>
  );
}

// ---------------------------------------------------------------------------
// Pestaña: Recibidas
// ---------------------------------------------------------------------------
function TabRecibidas(props: {
  items: Documento[];
  sel: Set<string>;
  onToggle: (id: string) => void;
  onToggleTodos: () => void;
  onGasto: (d: Documento, g: GastoElegido) => void;
  onRevisar: (d: Documento) => void;
  onTipo: (d: Documento) => void;
  onBulkGasto: (g: GastoElegido) => void;
  onBulkRevisar: () => void;
  /** Cambia el TIPO de las seleccionadas a VIATICOS (no las liquida: eso es el paso siguiente). */
  onBulkViaticos: () => void;
  /** Archiva las seleccionadas como ya desembolsadas. Pide motivo. */
  onBulkLiquidar: () => void;
  /** Anula las seleccionadas. Pide motivo: queda como contrapartida. */
  onBulkAnular: () => void;
  onAccionFila: (id: string, acc: AccionMasiva, ok: string) => void;
  onVer: (id: string) => void;
  onVerComprobante: (recepcionId: string) => void;
  puedeRevisar: boolean;
  puedeRevision: boolean;
  puedeAnticipos?: boolean;
  onAplicarAnticipo?: (id: string) => void;
  /** Vía expresa: el ANTICIPO se aprueba directo desde Recibidas (matriz de firmas). */
  puedeAprobar?: boolean;
  onAprobarAnticipo?: (id: string) => void;
  pendiente: boolean;
}) {
  const { items, sel } = props;
  const autos = items.filter((d) => d.clasif_auto).length;
  const todos = items.length > 0 && items.every((d) => sel.has(d.id));
  return (
    <div className="flex flex-col gap-3">
      {autos > 0 && (
        <div className="flex items-center gap-2 rounded-lg border border-pendiente/30 bg-pendiente/10 px-3 py-2 text-sm text-content">
          ✨ <b>{autos} pre-clasificadas (AUTO)</b> por memoria del proveedor — revise y confirme.
        </div>
      )}
      {sel.size > 0 && (
        <div className="sticky top-2 z-30 flex flex-wrap items-center gap-2 rounded-lg border border-accent bg-surface-raised px-3 py-2 shadow-card">
          <Badge tone="accent">{sel.size} seleccionadas</Badge>
          <GastoCombobox actual="" onElegir={props.onBulkGasto} />
          {props.puedeRevisar && (
            <Button size="sm" onClick={props.onBulkRevisar} loading={props.pendiente}>
              Revisar todas ✓
            </Button>
          )}
          {/* Lo que antes solo se podía hacer de a una, factura por factura, desde el menú de la
              fila. Con un buzón que recibe decenas por día, marcar veinte viáticos de a uno es
              media mañana. Las tres piden confirmación o motivo, así que nada se dispara de un
              clic distraído. */}
          {props.puedeRevisar && (
            <Button size="sm" variant="secondary" onClick={props.onBulkViaticos} loading={props.pendiente}>
              Marcar como viáticos
            </Button>
          )}
          {props.puedeRevision && (
            <>
              <Button size="sm" variant="secondary" onClick={props.onBulkLiquidar} loading={props.pendiente}>
                Liquidar
              </Button>
              <Button size="sm" variant="ghost" onClick={props.onBulkAnular} loading={props.pendiente}>
                Anular
              </Button>
            </>
          )}
        </div>
      )}
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH className="w-9">
                <input type="checkbox" checked={todos} onChange={props.onToggleTodos} aria-label="Seleccionar todas" className="h-4 w-4 rounded accent-accent" />
              </TH>
              <TH>Proveedor</TH>
              <TH>Gasto (segmentación)</TH>
              <TH>Vence</TH>
              <TH className="text-right">Monto</TH>
              <TH className="text-right">Acción</TH>
            </TR>
          </THead>
          <TBody>
            {items.map((d) => (
              <TR key={d.id} className={cn(sel.has(d.id) && "bg-accent/5")}>
                <TD>
                  <input type="checkbox" checked={sel.has(d.id)} onChange={() => props.onToggle(d.id)} aria-label={`Seleccionar ${d.proveedor}`} className="h-4 w-4 rounded accent-accent" />
                </TD>
                <CeldaProveedor d={d} onTipo={props.onTipo} />
                <TD>
                  {d.tipo === "ANTICIPO" ? (
                    <span className="text-xs text-content-muted" title="El anticipo es saldo a favor (activo); el gasto se clasifica una sola vez, en la factura final.">
                      — se clasifica en la factura final
                    </span>
                  ) : (
                    <GastoCombobox actual={gastoRuta(d)} auto={d.clasif_auto} proveedorId={d.proveedor_id} onElegir={(g) => props.onGasto(d, g)} />
                  )}
                </TD>
                <CeldaVence d={d} />
                <CeldaMonto d={d} />
                <TD>
                  <div className="flex items-center justify-end gap-1.5">
                    {esViaExpresa(d.tipo) && props.puedeAprobar && props.onAprobarAnticipo ? (
                      <Button size="sm" onClick={() => props.onAprobarAnticipo!(d.id)} loading={props.pendiente}>
                        Aprobar ✓
                      </Button>
                    ) : props.puedeRevisar && !esViaExpresa(d.tipo) ? (
                      <Button size="sm" onClick={() => props.onRevisar(d)} loading={props.pendiente}>
                        {d.tipo === "VIATICOS" ? "Liquidar ✓" : "Revisar ✓"}
                      </Button>
                    ) : null}
                    <Dots
                      items={[
                        ...(props.puedeRevision
                          ? [
                              { label: "🍽 Marcar viáticos y liquidar", onClick: () => { props.onAccionFila(d.id, "liquidar", "Liquidada como viáticos (sin pago)"); } },
                              { label: "Denegar factura", tono: "neg" as const, onClick: () => props.onAccionFila(d.id, "denegar", "Denegada") },
                              { label: "Anular", tono: "neg" as const, onClick: () => props.onAccionFila(d.id, "anular", "Anulada") },
                            ]
                          : []),
                        ...(props.puedeAnticipos && d.proveedor_anticipo_disponible && props.onAplicarAnticipo
                          ? [{ label: "🔗 Aplicar anticipo", onClick: () => props.onAplicarAnticipo!(d.id) }]
                          : []),
                        // Opcional: si un reintegro/interno SÍ amerita validación del área, se enruta.
                        ...((d.tipo === "REINTEGRO" || d.tipo === "INTERNO") && props.puedeRevisar
                          ? [{ label: "🏭 Enviar a validación de área", onClick: () => props.onRevisar(d) }]
                          : []),
                        // «Ver factura» solo aparece si la factura entró por el buzón y conserva su XML.
                          // Las que entraron por Excel no tienen comprobante guardado en ninguna
                          // parte, así que ofrecerlo daría una pantalla vacía.
                          ...(d.recepcion_id
                            ? [{ label: "Ver factura", onClick: () => props.onVerComprobante(d.recepcion_id!) }]
                            : []),
                          { label: "Ver expediente", onClick: () => props.onVer(d.id) },
                      ]}
                    />
                  </div>
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </TableContainer>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Pestaña: Por validar (área) — el dueño del departamento valida la conformidad
// ---------------------------------------------------------------------------
function TabValidar(props: {
  items: Documento[];
  departamentos: { id: string; nombre: string }[];
  onAsignarDepto: (d: Documento, deptoId: string) => void;
  onValidar: (d: Documento) => void;
  onEscalar: (d: Documento) => void;
  onDevolver: (d: Documento) => void;
  onVer: (id: string) => void;
  onVerComprobante: (recepcionId: string) => void;
  puedeValidar: boolean;
  puedeEscalar: boolean;
  puedeAnticipos?: boolean;
  onAplicarAnticipo?: (id: string) => void;
  /** Vía expresa: Reintegro/Interno/Anticipo se aprueban directo (Conta), sin validación de área. */
  puedeAprobar?: boolean;
  onAprobarDirecto?: (id: string) => void;
  asignandoDepto: boolean;
}) {
  const enRiesgo = props.items.filter((d) => (d.fecha_vencimiento ?? "9999") <= VIERNES).length;
  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-start gap-2 rounded-lg border border-brand-gold/40 bg-brand-gold/10 px-3 py-2 text-sm text-content">
        🏭 <span><b>Validación del área.</b> El dueño del departamento confirma que la factura corresponde a lo solicitado/recibido y adjunta el respaldo. Acá solo llega lo que <b>disparó un criterio de riesgo</b> —la columna «Por qué» dice cuál—; el resto del gasto sigue derecho a aprobación. Sin validación de área, estas facturas no pasan a aprobación ni al pago.</span>
      </div>
      <div className="flex items-start gap-2 rounded-lg border border-border bg-surface-raised px-3 py-2 text-sm text-content-muted">
        ⏱ <span>Próximo corte de pago: <b className="text-content">viernes {formatFecha(VIERNES)}</b>. {enRiesgo > 0 ? <><b className="text-pendiente">{enRiesgo} factura(s)</b> vencen para el corte y siguen sin validar — validalas a tiempo para que entren en la corrida.</> : "Todo lo que vence para el corte ya está validado ✓"}</span>
      </div>
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Proveedor</TH>
              <TH>Gasto</TH>
              <TH>Por qué</TH>
              <TH>Departamento</TH>
              <TH>Vence</TH>
              <TH className="text-right">Monto</TH>
              <TH className="text-right">Acción</TH>
            </TR>
          </THead>
          <TBody>
            {props.items.map((d) => (
              <TR key={d.id}>
                <CeldaProveedor d={d} />
                <TD className="text-sm">{gastoRuta(d) || "—"}</TD>
                <CeldaMotivoValidacion d={d} />
                <TD>
                  <Select
                    aria-label="Departamento"
                    value={d.departamento_id}
                    onChange={(e) => props.onAsignarDepto(d, e.target.value)}
                    disabled={props.asignandoDepto}
                    options={[
                      { value: "", label: "— Asignar —" },
                      ...props.departamentos.map((x) => ({ value: x.id, label: x.nombre })),
                    ]}
                    className="min-w-40"
                  />
                </TD>
                <CeldaVence d={d} />
                <CeldaMonto d={d} />
                <TD>
                  <div className="flex items-center justify-end gap-1.5">
                    {esViaExpresa(d.tipo) && props.puedeAprobar && props.onAprobarDirecto && (
                      <Button
                        size="sm"
                        title="Documento interno de Contabilidad: no requiere validación de área"
                        onClick={() => props.onAprobarDirecto!(d.id)}
                      >
                        Aprobar ✓
                      </Button>
                    )}
                    {props.puedeValidar && (
                      <Button
                        size="sm"
                        variant={esViaExpresa(d.tipo) ? "secondary" : undefined}
                        disabled={!d.departamento_id}
                        onClick={() => props.onValidar(d)}
                      >
                        Validar ✓
                      </Button>
                    )}
                    <Dots
                      items={[
                        ...(props.puedeEscalar
                          ? [{ label: "⤴ Validar por escalamiento (Dirección)", onClick: () => props.onEscalar(d) }]
                          : []),
                        ...(props.puedeValidar
                          ? [{ label: "↩ Devolver a Contabilidad", tono: "neg" as const, onClick: () => props.onDevolver(d) }]
                          : []),
                        ...(props.puedeAnticipos && d.proveedor_anticipo_disponible && props.onAplicarAnticipo
                          ? [{ label: "🔗 Aplicar anticipo", onClick: () => props.onAplicarAnticipo!(d.id) }]
                          : []),
                        // «Ver factura» solo aparece si la factura entró por el buzón y conserva su XML.
                          // Las que entraron por Excel no tienen comprobante guardado en ninguna
                          // parte, así que ofrecerlo daría una pantalla vacía.
                          ...(d.recepcion_id
                            ? [{ label: "Ver factura", onClick: () => props.onVerComprobante(d.recepcion_id!) }]
                            : []),
                          { label: "Ver expediente", onClick: () => props.onVer(d.id) },
                      ]}
                    />
                  </div>
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </TableContainer>
    </div>
  );
}

// Diálogo de validación de área: checklist de conformidad (3 preguntas) + respaldo obligatorio.
function ValidarDialog({
  doc,
  pendiente,
  onConfirmar,
  onCancelar,
}: {
  doc: Documento;
  pendiente: boolean;
  onConfirmar: (respaldo: string, nota: string) => void;
  onCancelar: () => void;
}) {
  const [ck, setCk] = useState([false, false, false]);
  const [respaldo, setRespaldo] = useState("");
  const [nota, setNota] = useState("");
  const preguntas = [
    "¿Mi área lo solicitó / recibió?",
    "¿El precio y la cantidad corresponden a lo pactado?",
    "¿El bien / servicio quedó conforme?",
  ];
  const listo = ck.every(Boolean) && respaldo.trim().length > 0;
  return createPortal(
    <div className="fixed inset-0 z-[95] flex items-center justify-center bg-black/40 p-4" onMouseDown={(e) => e.target === e.currentTarget && onCancelar()}>
      <div className="w-full max-w-md rounded-xl border border-border bg-surface-raised p-5 shadow-lifted">
        <h2 className="mb-1 text-base font-semibold text-content">Validar — {doc.proveedor}</h2>
        <p className="mb-3 text-xs text-content-muted">
          {gastoRuta(doc) || "Gasto sin clasificar"} · {formatMoneda(doc.total, doc.moneda || "CRC")} · {doc.departamento || "sin departamento"}
        </p>
        <div className="mb-3 flex flex-col gap-1.5">
          {preguntas.map((q, i) => (
            <label key={i} className="flex items-start gap-2 rounded-lg border border-border px-3 py-2 text-sm text-content hover:bg-surface-muted">
              <input
                type="checkbox"
                checked={ck[i]}
                onChange={(e) => setCk((p) => p.map((v, j) => (j === i ? e.target.checked : v)))}
                className="mt-0.5 h-4 w-4 rounded accent-accent"
              />
              <span>{q}</span>
            </label>
          ))}
        </div>
        <label className="mb-1 block text-xs font-medium text-content">Respaldo (obligatorio)</label>
        <input
          value={respaldo}
          onChange={(e) => setRespaldo(e.target.value)}
          placeholder="Cotización, remisión firmada, correo/WhatsApp, foto de recepción…"
          className="mb-3 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-content placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        />
        <textarea
          value={nota}
          onChange={(e) => setNota(e.target.value)}
          placeholder="Nota (opcional)"
          className="mb-3 min-h-16 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-content placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        />
        <p className="mb-3 text-[11px] text-content-muted">
          Al validar queda como responsable de la conformidad. No podrá además aprobar esta factura en Finanzas (segregación de funciones).
        </p>
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancelar}>
            Cancelar
          </Button>
          <Button disabled={!listo} loading={pendiente} onClick={() => onConfirmar(respaldo.trim(), nota.trim())}>
            Validar y enviar a Finanzas
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

// Diálogo de escalamiento: Dirección/Gerencia valida cuando el área está trancada.
// Motivo obligatorio (queda en auditoría como escalamiento); respaldo opcional.
function EscalarDialog({
  doc,
  pendiente,
  onConfirmar,
  onCancelar,
}: {
  doc: Documento;
  pendiente: boolean;
  onConfirmar: (motivo: string, respaldo: string) => void;
  onCancelar: () => void;
}) {
  const [motivo, setMotivo] = useState("");
  const [respaldo, setRespaldo] = useState("");
  return createPortal(
    <div className="fixed inset-0 z-[95] flex items-center justify-center bg-black/40 p-4" onMouseDown={(e) => e.target === e.currentTarget && onCancelar()}>
      <div className="w-full max-w-md rounded-xl border border-border bg-surface-raised p-5 shadow-lifted">
        <h2 className="mb-1 text-base font-semibold text-content">Validar por escalamiento — {doc.proveedor}</h2>
        <p className="mb-3 text-xs text-content-muted">
          {gastoRuta(doc) || "Gasto sin clasificar"} · {formatMoneda(doc.total, doc.moneda || "CRC")} · {doc.departamento || "sin departamento"}
        </p>
        <div className="mb-3 rounded-lg border border-pendiente/40 bg-pendiente/10 px-3 py-2 text-[12.5px] text-content">
          ⚠ Solo procede si el área <b>no tiene validador asignado</b> o la factura <b>ya está vencida</b>. Queda registrado como <b>escalamiento</b> a su nombre (no podrá además aprobarla).
        </div>
        <label className="mb-1 block text-xs font-medium text-content">Motivo del escalamiento (obligatorio)</label>
        <textarea
          value={motivo}
          onChange={(e) => setMotivo(e.target.value)}
          autoFocus
          placeholder="Ej. «Jefe de Logística de vacaciones sin suplente; factura vence hoy»"
          className="mb-3 min-h-20 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-content placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        />
        <label className="mb-1 block text-xs font-medium text-content">Respaldo (opcional)</label>
        <input
          value={respaldo}
          onChange={(e) => setRespaldo(e.target.value)}
          placeholder="Documento de respaldo si lo hay…"
          className="mb-4 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-content placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
        />
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onCancelar}>
            Cancelar
          </Button>
          <Button disabled={!motivo.trim()} loading={pendiente} onClick={() => onConfirmar(motivo.trim(), respaldo.trim())}>
            Validar por escalamiento
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

// ---------------------------------------------------------------------------
// Pestaña: Por aprobar
// ---------------------------------------------------------------------------
/**
 * Cola «De Contabilidad»: el gasto que no tiene área operativa que lo valide (honorarios
 * contables, timbres, comisiones bancarias, Hacienda, auditoría).
 *
 * Cada fila dice POR QUÉ está acá —marcada a mano, por el proveedor o por el rubro—: sin eso la
 * excepción se vuelve invisible y nadie puede auditarla. Se aprueba desde cualquier estado previo,
 * pero la matriz de firmas por monto se sigue aplicando: lo que se salta es la validación de área.
 */
function TabContabilidad(props: {
  items: Documento[];
  /** Total del filtro completo (el servidor lo cuenta); `items` es solo la página cargada. */
  totalFiltro: number;
  /** Monto de TODA la cola, del resumen del servidor (no de la página cargada). */
  montoTotal: string;
  onAprobar: (id: string) => void;
  onQuitarMarca: (d: Documento) => void;
  onVer: (id: string) => void;
  onVerComprobante: (recepcionId: string) => void;
  /** Asigna el gasto sin salir de la cola: muchas llegan sin clasificar por su propia vía. */
  onGasto: (d: Documento, g: GastoElegido) => void;
  /** Denegar / anular. Las dos piden motivo antes de ejecutarse. */
  onAccionFila: (id: string, acc: AccionMasiva, ok: string) => void;
  puedeAprobar: boolean;
  puedeMarcar: boolean;
  puedeClasificar: boolean;
  puedeRevision: boolean;
  pendiente: boolean;
}) {
  const { items, totalFiltro, montoTotal } = props;
  return (
    <div className="flex flex-col gap-3">
      <div className="rounded-xl border border-border bg-surface-muted px-4 py-3 text-sm">
        <b>{totalFiltro.toLocaleString("es-CR")}</b> factura{totalFiltro === 1 ? "" : "s"} de
        Contabilidad
        {montoTotal ? ` · ${formatMoneda(montoTotal, "CRC")}` : ""}
        {items.length < totalFiltro ? ` (se muestran ${items.length})` : ""} · se aprueban{" "}
        <b>sin validación de área</b>, con la misma matriz de firmas por monto.
      </div>
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Proveedor</TH>
              <TH>Gasto</TH>
              <TH>Por qué es de Contabilidad</TH>
              <TH>Estado</TH>
              <TH>Vence</TH>
              <TH className="text-right">Monto</TH>
              <TH>Firmas</TH>
              <TH className="text-right">Acción</TH>
            </TR>
          </THead>
          <TBody>
            {items.map((d) => (
              <TR key={d.id}>
                <CeldaProveedor d={d} />
                {/* El gasto se puede ASIGNAR acá. Estas facturas llegan por una vía que se salta
                    la validación de área, así que muchas entran sin clasificar y antes había que
                    salir a la pestaña Recibidas a buscarlas de a una para ponerles el gasto. */}
                <TD>
                  {props.puedeClasificar ? (
                    <GastoCombobox actual={gastoRuta(d)} onElegir={(g) => props.onGasto(d, g)} />
                  ) : (
                    <span className="text-sm">{gastoRuta(d) || "—"}</span>
                  )}
                </TD>
                <TD className="text-xs">
                  <MarcaContabilidadChip d={d} />
                </TD>
                <TD className="text-xs text-content-muted">{d.estado}</TD>
                <CeldaVence d={d} />
                <CeldaMonto d={d} />
                {/* Las firmas se miden sobre el NETO (total − anticipos aplicados), que es lo que
                    evalúa el backend. Sobre el total bruto pediría más firmas de las que exige. */}
                <TD className="text-xs text-content-muted">{textoRequisitoAprobacion(toNumber(d.neto_crc))}</TD>
                <TD>
                  <div className="flex items-center justify-end gap-1.5">
                    {props.puedeAprobar && (
                      <Button size="sm" onClick={() => props.onAprobar(d.id)} loading={props.pendiente}>
                        Aprobar
                      </Button>
                    )}
                    <Dots
                      items={[
                        { label: "Ver factura", onClick: () => props.onVer(d.id) },
                        ...(props.puedeMarcar
                          ? [
                              {
                                label:
                                  d.contabilidad_origen === "FACTURA"
                                    ? "Quitar la marca"
                                    : "Que la valide el área",
                                onClick: () => props.onQuitarMarca(d),
                              },
                            ]
                          : []),
                        // Denegar y anular faltaban: una factura de Contabilidad que no corresponde
                        // pagar no tenía salida desde acá, y había que ir a buscarla a otra
                        // pestaña. Las dos piden motivo, que queda como contrapartida.
                        ...(props.puedeRevision
                          ? [
                              {
                                label: "Denegar",
                                tono: "neg" as const,
                                onClick: () => props.onAccionFila(d.id, "denegar", "Denegada"),
                              },
                              {
                                label: "Anular",
                                tono: "neg" as const,
                                onClick: () => props.onAccionFila(d.id, "anular", "Anulada"),
                              },
                            ]
                          : []),
                      ]}
                    />
                  </div>
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </TableContainer>
    </div>
  );
}

/**
 * Por qué esta factura llegó a la cola del área. Sin esto el validador recibe trabajo sin saber
 * qué se le está pidiendo mirar: el criterio que la trajo es justamente lo que tiene que revisar.
 * Un guion significa que se marcó antes de la regla y no quedó constancia del criterio.
 */
function CeldaMotivoValidacion({ d }: { d: Documento }) {
  const etiqueta = etiquetaMotivoValidacion(d.validacion_motivo);
  if (!etiqueta) return <TD className="text-sm text-content-muted">—</TD>;
  const corta =
    d.validacion_motivo === "MONTO"
      ? "monto alto"
      : d.validacion_motivo === "PROVEEDOR_NUEVO"
        ? "proveedor nuevo"
        : "fuera de su histórico";
  return (
    <TD className="text-sm">
      <span title={etiqueta}>
        <Badge tone="pendiente">{corta}</Badge>
      </span>
    </TD>
  );
}

/** Chip que explica de dónde sale la marca. El «por qué» es lo que hace auditable la excepción. */
function MarcaContabilidadChip({ d }: { d: Documento }) {
  if (!d.es_contabilidad) return <span className="text-content-muted">—</span>;
  const etiqueta =
    d.contabilidad_origen === "FACTURA"
      ? "marcada a mano"
      : d.contabilidad_origen === "PROVEEDOR"
        ? "por el proveedor"
        : d.contabilidad_origen === "CLASIFICACION"
          ? "por la clasificación"
          : "por el concepto";
  return (
    <span title={etiquetaOrigenContabilidad(d.contabilidad_origen)}>
      <Badge tone="accent">🧾 {etiqueta}</Badge>
      {d.contabilidad_motivo && (
        <span className="mt-0.5 block text-content-muted">{d.contabilidad_motivo}</span>
      )}
    </span>
  );
}

function TabAprobar(props: {
  items: Documento[];
  sel: Set<string>;
  onToggle: (id: string) => void;
  onToggleTodos: () => void;
  onAprobar: (id: string) => void;
  onBulk: () => void;
  onPrioridad: (d: Documento) => void;
  onAccionFila: (id: string, acc: AccionMasiva, ok: string) => void;
  /** «Ya se pagó por otro medio» (mig 0102): abre el diálogo para esta factura. */
  onCerrarOtroMedio?: (d: Documento) => void;
  onVer: (id: string) => void;
  onVerComprobante: (recepcionId: string) => void;
  puedeAprobar: boolean;
  puedeRevision: boolean;
  puedeAnticipos?: boolean;
  onAplicarAnticipo?: (id: string) => void;
  pendiente: boolean;
}) {
  const { items, sel } = props;
  const todos = items.length > 0 && items.every((d) => sel.has(d.id));
  return (
    <div className="flex flex-col gap-3">
      {sel.size > 0 && props.puedeAprobar && (
        <div className="sticky top-2 z-30 flex flex-wrap items-center gap-2 rounded-lg border border-accent bg-surface-raised px-3 py-2 shadow-card">
          <Badge tone="accent">
            {sel.size} · {formatMoneda(String(items.filter((d) => sel.has(d.id)).reduce((a, d) => a + toNumber(d.total_crc), 0)), "CRC")}
          </Badge>
          <Button size="sm" onClick={props.onBulk} loading={props.pendiente}>
            Aprobar todas ✓
          </Button>
        </div>
      )}
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH className="w-9">
                <input type="checkbox" checked={todos} onChange={props.onToggleTodos} aria-label="Seleccionar todas" className="h-4 w-4 rounded accent-accent" />
              </TH>
              <TH>Proveedor</TH>
              <TH>Gasto</TH>
              <TH>Área / validó</TH>
              <TH>Prio</TH>
              <TH>Vence</TH>
              <TH className="text-right">Monto</TH>
              <TH>Firmas</TH>
              <TH className="text-right">Acción</TH>
            </TR>
          </THead>
          <TBody>
            {items.map((d) => (
              <TR key={d.id} className={cn(sel.has(d.id) && "bg-accent/5")}>
                <TD>
                  <input type="checkbox" checked={sel.has(d.id)} onChange={() => props.onToggle(d.id)} aria-label={`Seleccionar ${d.proveedor}`} className="h-4 w-4 rounded accent-accent" />
                </TD>
                <CeldaProveedor d={d} />
                <TD className="text-sm">{gastoRuta(d) || "—"}</TD>
                <TD className="text-xs">
                  {d.departamento ? <div className="text-content">🏢 {d.departamento}</div> : <span className="text-content-muted">— sin área —</span>}
                  {d.validado_depto_por_nombre && (
                    <div className="text-content-muted">
                      ✓ {d.validado_depto_por_nombre}
                      {d.validado_depto_en ? ` · ${formatFecha(d.validado_depto_en)}` : ""}
                    </div>
                  )}
                </TD>
                <TD>
                  <PrioChip doc={d} onCiclar={props.onPrioridad} />
                </TD>
                <CeldaVence d={d} />
                <CeldaMonto d={d} />
                <TD className="text-xs text-content-muted">{textoRequisitoAprobacion(toNumber(d.total_crc))}</TD>
                <TD>
                  <div className="flex items-center justify-end gap-1.5">
                    {props.puedeAprobar && (
                      <Button size="sm" onClick={() => props.onAprobar(d.id)} loading={props.pendiente}>
                        Aprobar
                      </Button>
                    )}
                    <Dots
                      items={[
                        // Igual que en «Por pagar»: la salida honesta antes que anular.
                        ...(props.puedeRevision && props.onCerrarOtroMedio
                          ? [{ label: "💵 Ya se pagó por otro medio…", onClick: () => props.onCerrarOtroMedio!(d) }]
                          : []),
                        ...(props.puedeRevision ? [{ label: "Anular", tono: "neg" as const, onClick: () => props.onAccionFila(d.id, "anular", "Anulada") }] : []),
                        ...(props.puedeAnticipos && d.proveedor_anticipo_disponible && props.onAplicarAnticipo
                          ? [{ label: "🔗 Aplicar anticipo", onClick: () => props.onAplicarAnticipo!(d.id) }]
                          : []),
                        // «Ver factura» solo aparece si la factura entró por el buzón y conserva su XML.
                          // Las que entraron por Excel no tienen comprobante guardado en ninguna
                          // parte, así que ofrecerlo daría una pantalla vacía.
                          ...(d.recepcion_id
                            ? [{ label: "Ver factura", onClick: () => props.onVerComprobante(d.recepcion_id!) }]
                            : []),
                          { label: "Ver expediente", onClick: () => props.onVer(d.id) },
                      ]}
                    />
                  </div>
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </TableContainer>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Pestaña: Por pagar (corte + lote + macro)
// ---------------------------------------------------------------------------
function TabPagar(props: {
  items: Documento[];
  sel: Set<string>;
  preselRef: { current: boolean };
  setSel: (s: Set<string>) => void;
  onToggle: (id: string) => void;
  crearLote: (fecha: string, modo: ModoPago) => void;
  /** Orden vigente y cómo cambiarlo. Lo resuelve el servidor sobre TODO el conjunto filtrado. */
  orden: string;
  onOrden: (o: string) => void;
  onPrioridad: (d: Documento) => void;
  onAccionFila: (id: string, acc: AccionMasiva, ok: string) => void;
  onVer: (id: string) => void;
  /** «Ya se pagó por otro medio» (mig 0102): abre el diálogo para esta factura. */
  onCerrarOtroMedio?: (d: Documento) => void;
  onVerComprobante: (recepcionId: string) => void;
  /** Los cortes ya armados que todavía no salieron al banco (mig 0129). */
  lotes: LotePago[];
  onVerCorte: (loteId: string, numero: string) => void;
  onDescartarCorte: (lote: LotePago) => void;
  /** Suma lo marcado a un borrador que ya existe, en vez de generar otro corte (7-dic-2026). */
  onAgregarAlCorte: (lote: LotePago) => void;
  agregandoAlCorte: boolean;
  puedePagar: boolean;
  puedeRevision: boolean;
  creando: boolean;
}) {
  const { items, sel } = props;
  const [corte, setCorte] = useState(VIERNES); // política: corrida semanal los viernes
  // Arranca en el modo de siempre: agrupar es una decisión, no un default silencioso.
  const [modo, setModo] = useState<ModoPago>("FACTURA");

  // ── LA PANTALLA YA NO MARCA NADA POR SU CUENTA ──────────────────────────
  //
  // Hasta el 11 de setiembre de 2026 acá había un efecto que pre-marcaba todo lo que fuera AA,
  // ANTICIPO o venciera antes del corte. Medido: 4.467 de 4.471 facturas abiertas están vencidas
  // (99,9 %), así que esa regla equivalía a «marcar todo» — y se volvía a disparar cada vez que se
  // tocaba un filtro, porque `preselRef` se reinicia con cada cambio de filtro. El efecto era que
  // filtrabas por un proveedor para mirarlo y la pantalla te lo marcaba entero.
  //
  // Decisión del Director Financiero: la lista abre DESTILDADA y la selección la hace la persona,
  // con el filtro de prioridad y el botón «Marcar las N visibles» para armar el corte rápido.
  // Nada entra al archivo del banco sin que alguien lo haya tildado a propósito.

  // Los tres tramos por vencimiento solo tienen sentido cuando la lista ESTÁ ordenada por
  // vencimiento. Si se pidió ordenar por proveedor o por monto, agrupar por fecha parte la lista
  // en tres y el orden pedido se ve roto: cada tramo queda ordenado por dentro y la columna que se
  // clicó parece no haber hecho nada. Con otro orden se muestra una sola lista, como se pidió.
  const porVencimiento = props.orden === "vencimiento" || props.orden === "vencimiento_desc";
  const grupos: [string, Documento[]][] = porVencimiento
    ? [
        ["Vencidas", items.filter((d) => (d.fecha_vencimiento ?? "") < HOY)],
        ["Hasta el corte", items.filter((d) => (d.fecha_vencimiento ?? "") >= HOY && (d.fecha_vencimiento ?? "9999") <= corte)],
        ["Después del corte", items.filter((d) => (d.fecha_vencimiento ?? "9999") > corte)],
      ]
    : [[etiquetaOrden(props.orden), items]];
  const selDocs = items.filter((d) => sel.has(d.id));
  // Cuántas transferencias saldrían si se agrupa: es el número que hace valer la pena el modo.
  const proveedoresMarcados = new Set(selDocs.map((d) => d.proveedor_id)).size;

  // Cortables = las que el servidor va a aceptar. Una factura bloqueada para pago se sigue VIENDO
  // acá —es plata que se debe y esconderla sería peor— pero no se puede marcar: el 25 de setiembre
  // de 2026 se marcaron tres bloqueadas, el corte se abortó entero y el mensaje no decía por qué.
  const cortables = items.filter(sePuedeCortar);
  // Los dos motivos van por separado: «bloqueada» es un problema que alguien tiene que resolver,
  // «ya cortada» es trabajo hecho. Contarlos juntos diría que hay tres facturas trancadas cuando
  // dos están esperando la firma de la gerencia en el corte de al lado.
  const bloqueadas = items.filter((d) => d.bloqueado_para_pago).length;
  const yaCortadas = items.length - cortables.length - bloqueadas;

  return (
    <div className="flex flex-col gap-3">
      {/* LO PRIMERO: el corte que ya está armado. Va arriba de todo porque es lo que hay que
          atender antes de armar otro — y porque el papel que la gerencia revisa se abre desde
          acá, sin pasar por «En banco» ni cerca del archivo del banco (mig 0129). */}
      <CortesEnBorradorPanel
        lotes={props.lotes}
        onVer={props.onVerCorte}
        onDescartar={props.onDescartarCorte}
        puedeDescartar={props.puedePagar}
        seleccionadas={sel.size}
        onAgregar={props.onAgregarAlCorte}
        agregando={props.agregandoAlCorte}
      />

      <div className="flex items-center gap-2 rounded-lg border border-border bg-surface-raised px-3 py-2 text-sm text-content-muted">
        {/* Este texto decía «Para un anticipo o pago a solicitud…», y confundía: en el resto del
            módulo ANTICIPO es un TIPO de factura (con su propio circuito y su neteo), no «pagar
            antes». Acá se explica en dos pasos concretos y sin esa palabra. */}
        📅 <span>
          <b className="text-content">Pago semanal:</b> el dinero sale el viernes{" "}
          <b className="text-content">{formatFecha(VIERNES)}</b>. La lista abre{" "}
          <b className="text-content">sin nada marcado</b>: marque lo que va a pagar en este corte y
          genere el lote.
          <br />
          <b className="text-content">¿Solo las urgentes?</b> Filtre por prioridad{" "}
          <b className="text-content">AA</b> arriba y use «Marcar las visibles»: el lote y la macro
          salen solo con esas.
        </span>
      </div>

      {/* Selección explícita. Reemplaza a la premarca automática: el botón dice CUÁNTAS va a
          marcar, así que nadie tilda 4.400 facturas sin darse cuenta. */}
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Button
          size="sm"
          variant="secondary"
          disabled={cortables.length === 0}
          onClick={() => props.setSel(new Set(cortables.map((d) => d.id)))}
        >
          Marcar las {cortables.length} visibles
        </Button>
        <Button size="sm" variant="ghost" disabled={sel.size === 0} onClick={() => props.setSel(new Set())}>
          Desmarcar todo
        </Button>
        <span className="text-content-muted">
          {sel.size === 0
            ? "Nada marcado todavía."
            : `${sel.size} marcada(s) de ${cortables.length} que se pueden cortar.`}
        </span>
        {bloqueadas > 0 && (
          <span className="text-negativo">
            🔒 {bloqueadas} no se pagan por banco y no se pueden marcar (vea el motivo en su fila).
          </span>
        )}
        {yaCortadas > 0 && (
          <span className="text-pendiente">
            📋 {yaCortadas} ya están en un corte armado y se pagan desde ahí.
          </span>
        )}
      </div>
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH className="w-9"></TH>
              <THOrden clave="proveedor" orden={props.orden} onOrden={props.onOrden}>
                Proveedor
              </THOrden>
              <THOrden clave="departamento" orden={props.orden} onOrden={props.onOrden}>
                Departamento
              </THOrden>
              {/* Código = el consecutivo de la factura electrónica. Código interno = lo que viaja
                  al banco y con lo que después se concilia. Son dos cosas distintas y por eso van
                  en dos columnas: cruzarlas es justo lo que costaba seguir un pago. */}
              <TH>Código</TH>
              <TH>Código interno</TH>
              <THOrden clave="gasto" orden={props.orden} onOrden={props.onOrden}>
                Tipo de gasto
              </THOrden>
              <THOrden clave="prioridad" orden={props.orden} onOrden={props.onOrden}>
                Prio
              </THOrden>
              <THOrden clave="vence" orden={props.orden} onOrden={props.onOrden}>
                Vence
              </THOrden>
              <THOrden clave="monto" orden={props.orden} onOrden={props.onOrden} className="text-right">
                Monto
              </THOrden>
              <TH></TH>
            </TR>
          </THead>
          <TBody>
            {grupos.map(([titulo, g]) =>
              g.length === 0 ? null : (
                [
                  <TR key={titulo}>
                    {/* 10 columnas: tilde · proveedor · departamento · código · código interno ·
                        gasto · prioridad · vence · monto · acciones. */}
                    <TD colSpan={10} className="bg-surface-muted/60 py-1.5 text-[11px] font-bold uppercase tracking-wider text-content-muted">
                      {titulo} ({g.length})
                    </TD>
                  </TR>,
                  ...g.map((d) => (
                    <TR key={d.id} className={cn(sel.has(d.id) && "bg-accent/5", !sePuedeCortar(d) && "opacity-70")}>
                      <TD>
                        {/* Bloqueada, o ya cortada = el servidor NUNCA la va a dejar entrar a OTRO
                            lote. Ofrecer el tilde es prometer un pago que se va a caer: se
                            deshabilita acá y el motivo se lee en la fila, no en un toast después
                            de dar «Generar». */}
                        <input
                          type="checkbox"
                          checked={sel.has(d.id)}
                          disabled={!sePuedeCortar(d)}
                          onChange={() => props.onToggle(d.id)}
                          aria-label={motivoNoCortable(d) ?? `Incluir ${d.proveedor}`}
                          title={motivoNoCortable(d) ?? undefined}
                          className="h-4 w-4 rounded accent-accent disabled:cursor-not-allowed disabled:opacity-40"
                        />
                      </TD>
                      {/* El departamento tiene columna propia: dentro del proveedor no se podía
                          ordenar ni leer en diagonal, que es como se revisa un corte. */}
                      <CeldaProveedor d={d} sinConsecutivo />
                      <TD className="whitespace-nowrap text-sm">{d.departamento || "—"}</TD>
                      <TD className="whitespace-nowrap font-mono text-[11px] text-content-muted">
                        {d.consecutivo || "—"}
                      </TD>
                      <CeldaCodigoInterno d={d} />
                      <TD className="text-sm">
                        {gastoRuta(d) || "—"}
                        {d.bloqueado_para_pago && (
                          <span className="mt-0.5 block text-xs font-medium text-negativo">
                            🔒 No se paga por banco — {d.bloqueo_motivo}
                          </span>
                        )}
                        {/* YA ESTÁ CORTADA. Desde que el corte en borrador se trabaja en esta
                            pestaña, su factura se ve acá y hay que poder distinguirla de una
                            suelta: si no, se marca para un corte nuevo y el servidor la rechaza
                            con «ya está en el lote #44» recién al dar «Generar». */}
                        {!d.bloqueado_para_pago && d.lote_numero && (
                          <span className="mt-0.5 block text-xs font-medium text-pendiente">
                            📋 Ya está en el corte #{d.lote_numero} — se paga desde ahí
                          </span>
                        )}
                      </TD>
                      <TD>
                        <PrioChip doc={d} onCiclar={props.onPrioridad} />
                      </TD>
                      <CeldaVence d={d} />
                      <CeldaMonto d={d} />
                      <TD>
                        <div className="flex justify-end">
                          <Dots
                            items={[
                              // La salida HONESTA va primera, antes que anular: es la que
                              // corresponde cuando la factura sí se pagó, y es la que faltaba.
                              // Mientras anular fue lo único ofrecido acá, se usó para cerrar
                              // facturas pagadas por caja chica — y eso borra el gasto de los
                              // libros y deja al proveedor sin su cuenta saldada.
                              ...(props.puedeRevision && props.onCerrarOtroMedio
                                ? [{ label: "💵 Ya se pagó por otro medio…", onClick: () => props.onCerrarOtroMedio!(d) }]
                                : []),
                              ...(props.puedeRevision ? [{ label: "Anular", tono: "neg" as const, onClick: () => props.onAccionFila(d.id, "anular", "Anulada") }] : []),
                              // «Ver factura» solo aparece si la factura entró por el buzón y conserva su XML.
                          // Las que entraron por Excel no tienen comprobante guardado en ninguna
                          // parte, así que ofrecerlo daría una pantalla vacía.
                          ...(d.recepcion_id
                            ? [{ label: "Ver factura", onClick: () => props.onVerComprobante(d.recepcion_id!) }]
                            : []),
                          { label: "Ver expediente", onClick: () => props.onVer(d.id) },
                            ]}
                          />
                        </div>
                      </TD>
                    </TR>
                  )),
                ]
              ),
            )}
          </TBody>
        </Table>
      </TableContainer>

      {/* Barra del corte */}
      <div className="sticky bottom-2 z-30 flex flex-wrap items-end gap-4 rounded-xl border-2 border-accent bg-surface-raised px-4 py-3 shadow-lifted">
        <div>
          <p className="text-[11px] font-bold uppercase tracking-wider text-content-muted">Corte de pago</p>
          <p className="text-lg font-semibold tabular-nums text-content">
            {sel.size} facturas · <TotalEnSuMoneda docs={selDocs} />
          </p>
        </div>
        <Input label="Fecha de corte" type="date" value={corte} onChange={(e) => setCorte(e.target.value)} className="max-w-40" />
        {/* CÓMO se parte el corte en transferencias. Se elige acá y no en una preferencia porque
            cambia de corte a corte: agrupar conviene cuando hay varias facturas del mismo
            proveedor, y el selector dice CUÁNTAS transferencias van a salir con lo que hay
            marcado, que es el número que decide. */}
        <div>
          <label className="block text-[11px] font-bold uppercase tracking-wider text-content-muted" htmlFor="modo-pago">
            Cómo pagar
          </label>
          <select
            id="modo-pago"
            value={modo}
            onChange={(e) => setModo(e.target.value as ModoPago)}
            className="mt-1 rounded-lg border border-border bg-surface px-2 py-1.5 text-sm text-content"
          >
            <option value="FACTURA">Una transferencia por factura</option>
            <option value="PROVEEDOR">Una por proveedor (agrupa)</option>
          </select>
        </div>
        <p className="self-center text-xs text-content-muted">
          {sel.size === 0
            ? "—"
            : modo === "PROVEEDOR"
              ? `${sel.size} factura(s) → ${proveedoresMarcados} transferencia(s)`
              : `${sel.size} transferencia(s)`}
        </p>
        {/* EL BOTÓN ARMA UN BORRADOR, NO EL ARCHIVO DEL BANCO (8-dic-2026).
            Antes decía «Generar lote + macro (.txt)» y la macro no salía nunca: está trancada
            hasta que la gerencia apruebe el corte. Decía lo que no podía cumplir. */}
        {props.puedePagar ? (
          <div className="ml-auto flex flex-col items-end gap-1">
            <Button onClick={() => props.crearLote(corte, modo)} loading={props.creando} disabled={sel.size === 0 || !corte}>
              Borrador de lote →
            </Button>
            <span className="text-[11px] text-content-muted">Se revisa, se manda a la gerencia, y ahí sale la macro.</span>
          </div>
        ) : (
          <span className="ml-auto self-center text-xs text-content-muted">El corte lo genera Tesorería/Dirección.</span>
        )}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Pestaña: En banco
// ---------------------------------------------------------------------------
function TabBanco(props: {
  items: Documento[];
  lotes: LotePago[];
  onPagada: (id: string) => void;
  onRebota: (id: string) => void;
  onReintentar: (id: string) => void;
  onMacro: (loteId: string, numero: string) => void;
  /** Abre el detalle de qué cubre cada transferencia del lote (y permite bajarlo como planilla). */
  onReporte: (loteId: string, numero: string) => void;
  puedePagar: boolean;
  pendiente: boolean;
}) {
  const lotes = useMemo(() => {
    const m = new Map<string, Documento[]>();
    props.items.forEach((d) => {
      const k = d.lote_numero || "—";
      m.set(k, [...(m.get(k) ?? []), d]);
    });
    return [...m.entries()].sort((a, b) => Number(b[0]) - Number(a[0]));
  }, [props.items]);

  // Sin facturas pendientes la pestaña NO se vacía: el histórico de cortes vive acá, y es justo
  // después de pagar cuando se vuelve a necesitar la macro (para respaldar, o para rehacer un
  // envío). Antes esta pestaña se reemplazaba entera por «Nada pendiente en esta fase ✓» y los
  // cortes ya pagados se quedaban sin ninguna puerta en la aplicación.
  const sinPendientes = props.items.length === 0;

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2 rounded-lg border border-border bg-surface-raised px-3 py-2 text-sm text-content-muted">
        {sinPendientes ? (
          <span>
            ✓ No queda ninguna factura esperando al banco. Los cortes ya pagados están abajo, con
            su macro y su reporte.
          </span>
        ) : (
          <span>
            🏦 Estos cortes están <b className="text-content">aprobados</b>: la macro ya se puede
            subir al banco. Cuando el banco procese, marque{" "}
            <b className="text-content">Pagada</b> o <b className="text-content">Rebotó</b> por
            línea.
          </span>
        )}
      </div>
      {/* La tabla de pendientes se omite cuando no hay ninguno: una tabla con encabezados y cero
          filas se lee como un error de carga. */}
      {!sinPendientes && (
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Proveedor</TH>
              <TH>Estado</TH>
              <TH className="text-right">Monto</TH>
              <TH className="text-right">Resultado del banco</TH>
            </TR>
          </THead>
          <TBody>
            {lotes.map(([numero, docs]) => [
              <TR key={"l" + numero}>
                <TD colSpan={4} className="bg-surface-muted/60 py-1.5">
                  <div className="flex items-center gap-3">
                    <span className="text-[11px] font-bold uppercase tracking-wider text-content-muted">
                      {/* FACTURAS, no «pagos»: cuando el corte se agrupó por proveedor, varias de
                          estas salieron en una sola transferencia. El detalle está en el reporte. */}
                      Lote #{numero} · {docs.length} factura(s) · <TotalEnSuMoneda docs={docs} />
                    </span>
                    {docs[0] && (
                      <>
                        <Button size="sm" variant="ghost" onClick={() => props.onMacro(docs[0]!.lote_id, numero)}>
                          ⬇ Macro
                        </Button>
                        <Button size="sm" variant="ghost" onClick={() => props.onReporte(docs[0]!.lote_id, numero)}>
                          📄 Qué se paga
                        </Button>
                      </>
                    )}
                  </div>
                </TD>
              </TR>,
              ...docs.map((d) => (
                <TR key={d.id}>
                  <CeldaProveedor d={d} mostrarDepto />
                  <TD>
                    <Badge tone={d.estado === "REBOTADA" ? "negativo" : "pendiente"}>
                      {d.estado === "REBOTADA" ? "Rebotada" : "En banco"}
                    </Badge>
                  </TD>
                  <CeldaMonto d={d} />
                  <TD>
                    <div className="flex items-center justify-end gap-1.5">
                      {props.puedePagar && d.estado !== "REBOTADA" && (
                        <>
                          <Button size="sm" onClick={() => props.onPagada(d.id)} loading={props.pendiente}>
                            Pagada ✓
                          </Button>
                          <Button size="sm" variant="secondary" className="text-negativo" onClick={() => props.onRebota(d.id)} loading={props.pendiente}>
                            Rebotó ✗
                          </Button>
                        </>
                      )}
                      {props.puedePagar && d.estado === "REBOTADA" && (
                        <Button size="sm" variant="secondary" onClick={() => props.onReintentar(d.id)} loading={props.pendiente}>
                          ↩ Reintentar en próximo corte
                        </Button>
                      )}
                    </div>
                  </TD>
                </TR>
              )),
            ])}
          </TBody>
        </Table>
      </TableContainer>
      )}

      {/* Histórico de cortes. Se abre SOLO cuando no hay nada pendiente: ahí deja de ser historia
          y pasa a ser lo único que hay en la pestaña — es el momento en que alguien viene a buscar
          la macro de un corte que ya pagó. Con trabajo activo sigue cerrado para no taparlo. */}
      {props.lotes.length > 0 && (
        <details
          open={sinPendientes}
          className="rounded-lg border border-border bg-surface-raised px-4 py-3"
        >
          <summary className="cursor-pointer text-sm font-semibold text-content-muted">
            🗄 Cortes y macros ({props.lotes.length})
          </summary>
          <div className="mt-3 overflow-x-auto">
            <table className="w-full min-w-[560px] border-collapse text-sm">
              <thead>
                <tr className="text-left text-[10.5px] uppercase tracking-wider text-content-muted">
                  <th className="pb-1.5">Lote</th>
                  <th className="pb-1.5">Corte</th>
                  <th className="pb-1.5 text-right">Facturas</th>
                  <th className="pb-1.5 text-right">Monto</th>
                  <th className="pb-1.5">Resultado</th>
                  <th className="pb-1.5"></th>
                </tr>
              </thead>
              <tbody>
                {props.lotes.map((l) => (
                  <tr key={l.id} className="border-t border-border">
                    <td className="py-1.5 font-semibold tabular-nums">#{l.numero}</td>
                    <td className="py-1.5 tabular-nums">{formatFecha(l.fecha_corte)}</td>
                    <td className="py-1.5 text-right tabular-nums">{l.cantidad}</td>
                    <td className="py-1.5 text-right tabular-nums">{formatMoneda(l.total_crc, "CRC")}</td>
                    <td className="py-1.5">
                      <span className="text-positivo">{l.pagadas} pagadas</span>
                      {l.rebotadas > 0 && <span className="text-negativo"> · {l.rebotadas} rebotadas</span>}
                      {l.pendientes > 0 && <span className="text-pendiente"> · {l.pendientes} en banco</span>}
                    </td>
                    <td className="py-1.5 text-right">
                      {/* El documento también acá. Un lote del histórico es justo el que alguien va
                          a querer respaldar o volver a firmar, y hasta ahora solo se podía bajar la
                          macro —el archivo del banco—, que no es un documento que se lea. */}
                      <Button size="sm" variant="ghost" onClick={() => props.onReporte(l.id, String(l.numero))}>
                        📄 Qué se paga
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => props.onMacro(l.id, String(l.numero))}>
                        ⬇ Macro
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Pestaña: Pagadas (comprobante + envío)
// ---------------------------------------------------------------------------
function TabPagadas(props: {
  items: Documento[];
  onAdjuntar: (id: string, archivo: File) => void;
  /** `destino` vacío = al correo de la ficha; con valor, a esa dirección. */
  onEnviar: (id: string, destino?: string) => void;
  onVer: (id: string) => void;
  onVerComprobante: (recepcionId: string) => void;
  /** `cxp.comprobante` — el permiso que exige el backend para adjuntar, enviar y reenviar. */
  puede: boolean;
  adjuntandoId: string | null;
  enviandoId: string | null;
}) {
  const fileRef = useRef<HTMLInputElement>(null);
  const navigate = useNavigate();
  const [paraId, setParaId] = useState<string | null>(null);
  /** El documento cuyo REENVÍO se está confirmando (null = no hay diálogo abierto). */
  const [reenviando, setReenviando] = useState<Documento | null>(null);
  // El envío por WhatsApp: el diálogo pide el número y el PDF se adjunta a mano (el enlace wa.me
  // no admite archivos).
  const [porWhatsApp, setPorWhatsApp] = useState<Documento | null>(null);

  function onFile(e: ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0];
    if (f && paraId) props.onAdjuntar(paraId, f);
    if (fileRef.current) fileRef.current.value = "";
    setParaId(null);
  }


  return (
    <div className="flex flex-col gap-3">
      <input ref={fileRef} type="file" accept="application/pdf,.pdf" onChange={onFile} className="sr-only" aria-label="Comprobante de pago (PDF)" />
      {/* DOS CAMINOS, Y EL DE A UNO NO ES EL NORMAL.
          Acá se adjunta UN recibo a UNA factura, que sirve para el que llegó tarde o hay que
          reemplazar. Lo habitual es volver del banco con la corrida entera —cien pagos, cien
          recibos—, y para eso está «Comprobantes», que los reparte solos leyendo el código del
          nombre. Esa pantalla existe desde el 7-oct y vive en el menú, pero quien tiene los cien
          archivos en la mano está mirando ESTA fila, no el menú: sin el enlace acá, la función
          rápida no se encuentra justo cuando hace falta. */}
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border border-border bg-surface-raised px-3 py-2 text-sm text-content-muted">
        <span>
          📎 Adjunte el comprobante del banco y envialo — el proveedor recibe su respaldo por
          correo. Si ya salió, se puede reenviar; el detalle de cada envío está en «Ver».
        </span>
        <span className="text-content-muted">
          ¿Tiene la carpeta de una corrida entera?{" "}
          <button
            type="button"
            className="font-medium text-accent underline underline-offset-2"
            onClick={() => navigate("/cxp/comprobantes")}
          >
            Subilos todos de una vez
          </button>{" "}
          — se reparten solos por el código del nombre.
        </span>
      </div>
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Proveedor</TH>
              <TH>Gasto</TH>
              <TH className="text-right">Monto</TH>
              {/* Con qué movimiento se cerró y cuál es su código interno: sin esto, una factura
                  «pagada» no dice de cuál cuenta salió el dinero ni cómo encontrarlo en el banco. */}
              <TH>Pago</TH>
              {/* «Documentos» y no «Comprobante»: la columna ahora lleva los DOS papeles del
                  expediente, y el nombre viejo escondía justo el que se acababa de agregar. */}
              <TH>Documentos</TH>
              <TH className="text-right">Acción</TH>
            </TR>
          </THead>
          <TBody>
            {props.items.map((d) => (
              <TR key={d.id}>
                <CeldaProveedor d={d} mostrarDepto />
                <TD className="text-sm">{gastoRuta(d) || "—"}</TD>
                <CeldaMonto d={d} />
                <CeldaPagoBanco d={d} />
                {/* EL EXPEDIENTE: los dos papeles como estado y acción a la vez. Reemplaza a la
                    insignia «Adjunto/Pendiente», que decía si había comprobante pero no dejaba
                    abrirlo ni mencionaba la factura — la otra mitad de lo que hay que cruzar para
                    verificar un pago. La hora del último envío se movió junto al botón de enviar,
                    que es donde decide algo. */}
                <TD>
                  <ExpedienteDelPago
                    doc={d}
                    puedeAdjuntar={props.puede}
                    compacto
                  />
                </TD>
                {/* UN control de envío, no dos botones sueltos. Correo y WhatsApp son la misma
                    decisión —mandarle el comprobante al proveedor— por canales distintos; el
                    primario es el correo porque deja rastro solo en la bitácora, mientras que por
                    WhatsApp el envío lo termina una persona y eso no se puede registrar.
                    Sin comprobante no hay nada que mandar, así que el control no aparece. */}
                <TD>
                  <div className="flex items-center justify-end gap-1.5">
                    {props.puede && d.tiene_comprobante && (
                      <EnviarComprobante
                        doc={d}
                        pendiente={props.enviandoId === d.id}
                        onCorreo={() =>
                          d.comprobante_enviado_en ? setReenviando(d) : props.onEnviar(d.id)
                        }
                        onWhatsApp={() => setPorWhatsApp(d)}
                      />
                    )}
                    <Button size="sm" variant="ghost" onClick={() => props.onVer(d.id)}>
                      Ver
                    </Button>
                  </div>
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </TableContainer>

      {porWhatsApp && (
        <WhatsAppComprobante
          documentoId={porWhatsApp.id}
          proveedor={porWhatsApp.proveedor}
          telefonoFicha={porWhatsApp.proveedor_telefono}
          onCerrar={() => setPorWhatsApp(null)}
        />
      )}

      {reenviando && (
        <ReenviarComprobante
          doc={reenviando}
          pendiente={props.enviandoId === reenviando.id}
          onEnviar={(destino) => {
            props.onEnviar(reenviando.id, destino);
            setReenviando(null);
          }}
          onCerrar={() => setReenviando(null)}
        />
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// Pestaña: Archivo
// ---------------------------------------------------------------------------
/**
 * Cartera abierta: la MISMA población que cuenta el tablero (todo lo que se debe, en
 * cualquier etapa). Es de solo lectura a propósito — las acciones viven en la fase que le
 * corresponde a cada documento; acá se viene a ver y a decidir qué pagar.
 */
function TabCarteraAbierta({
  items,
  hoy,
  onVer,
}: {
  items: Documento[];
  hoy: string;
  onVer: (id: string) => void;
  onVerComprobante: (recepcionId: string) => void;
}) {
  return (
    <TableContainer>
      <Table>
        <THead>
          <TR>
            <TH>Proveedor</TH>
            <TH>Etapa</TH>
            <TH>Vence</TH>
            <TH>Prioridad</TH>
            <TH className="text-right">Monto</TH>
            <TH className="text-right"></TH>
          </TR>
        </THead>
        <TBody>
          {items.map((d) => {
            const p = prioridad(d, hoy);
            return (
              <TR key={d.id}>
                <CeldaProveedor d={d} mostrarDepto />
                <TD>
                  <Badge tone={TONO_ESTADO[d.estado]}>{ETIQUETA_ESTADO[d.estado]}</Badge>
                </TD>
                <TD className="text-xs">
                  <span className={p.cls}>{p.label}</span>
                  <span className="block text-[10.5px] text-content-muted">
                    {d.fecha_vencimiento ? formatFecha(d.fecha_vencimiento) : "sin fecha"}
                  </span>
                </TD>
                <TD className="text-xs">
                  {d.prioridad ? (
                    <PrioChip doc={d} />
                  ) : (
                    <span className="text-content-muted">—</span>
                  )}
                </TD>
                <CeldaMonto d={d} />
                <TD className="text-right">
                  <Button size="sm" variant="ghost" onClick={() => onVer(d.id)}>
                    Ver
                  </Button>
                </TD>
              </TR>
            );
          })}
        </TBody>
      </Table>
    </TableContainer>
  );
}

function TabArchivo({
  items,
  onVer,
  onVerComprobante,
}: {
  items: Documento[];
  onVer: (id: string) => void;
  onVerComprobante: (recepcionId: string) => void;
}) {
  return (
    <TableContainer>
      <Table>
        <THead>
          <TR>
            <TH>Proveedor</TH>
            <TH>Tipo</TH>
            <TH>Resultado</TH>
            <TH>Motivo</TH>
            <TH className="text-right">Monto</TH>
            <TH className="text-right"></TH>
          </TR>
        </THead>
        <TBody>
          {items.map((d) => (
            <TR key={d.id}>
              <CeldaProveedor d={d} mostrarDepto />
              <TD>
                <span className="rounded-full bg-surface-muted px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide text-content-muted">
                  {ETIQUETA_TIPO[d.tipo] ?? d.tipo}
                </span>
              </TD>
              <TD>
                <Badge tone={TONO_ESTADO[d.estado]}>{ETIQUETA_ESTADO[d.estado]}</Badge>
              </TD>
              <TD className="max-w-72 text-sm text-content-muted">
                <span className="line-clamp-2" title={d.nota_revision}>{d.nota_revision || "—"}</span>
              </TD>
              <CeldaMonto d={d} />
              <TD className="text-right">
                {/* «Factura» solo si entró por el buzón y conserva su XML: las de Excel no tienen
                    comprobante guardado y el botón daría una pantalla vacía. */}
                {d.recepcion_id && (
                  <Button size="sm" variant="ghost" onClick={() => onVerComprobante(d.recepcion_id!)}>
                    Factura
                  </Button>
                )}
                <Button size="sm" variant="ghost" onClick={() => onVer(d.id)}>
                  Ver
                </Button>
              </TD>
            </TR>
          ))}
        </TBody>
      </Table>
    </TableContainer>
  );
}
