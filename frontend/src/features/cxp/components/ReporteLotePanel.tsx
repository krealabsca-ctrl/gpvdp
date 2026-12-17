/**
 * «Lo que se va a pagar» de un corte, para revisarlo ANTES de subir el archivo al banco.
 *
 * Muestra una tarjeta por TRANSFERENCIA —que no es lo mismo que una factura cuando el corte se
 * agrupó por proveedor— con el detalle de qué cubre: gasto, factura, vencimiento y montos.
 *
 * Dos cosas se dicen fuerte y arriba, porque son las que cambian lo que hay que hacer:
 *   · cuántas facturas salen en cuántas transferencias (el ahorro del modo agrupado);
 *   · cuántas transferencias van sin IBAN, que el banco rechaza y hay que arreglar ANTES de subir.
 */
import { useState } from "react";

import { Badge, Button, LoadingState, ErrorState } from "@/components/ui";
import { formatFecha, formatMoneda } from "@/lib/format";
import { AprobacionDelCortePanel } from "@/features/cxp/components/AprobacionDelCortePanel";
import { AvisoDeCortePanel } from "@/features/cxp/components/AvisoDeCortePanel";
import { CierreDelCortePanel } from "@/features/cxp/components/CierreDelCortePanel";
import { CronogramaPanel } from "@/features/cxp/components/CronogramaPanel";
import { mensajeError } from "@/lib/apiError";
import { cxpApi } from "@/api/cxp";
import {
  useCambiarFechaDeCorte,
  useExcluirDelLote,
  useLotes,
  useQuitarDelLote,
  useReporteLote,
} from "@/features/cxp/hooks";
import { useAuth } from "@/features/auth/AuthContext";
import { useTienePermiso } from "@/features/auth/permisos";
import { abrirReporteLoteImprimible } from "@/features/cxp/components/ReporteLoteImprimible";
import { monedaDe, totalesDelCorte } from "@/features/cxp/dominio";

export function ReporteLotePanel({
  loteId,
  numero,
  onCerrar,
}: {
  loteId: string;
  numero: string;
  onCerrar: () => void;
}) {
  const q = useReporteLote(loteId);
  // El lote sale del listado que la pantalla ya tiene cargado: el panel de aprobación necesita su
  // ESTADO y sus firmas, y pedir el mismo lote por separado sería una consulta de más por cada
  // corte que alguien abre.
  const lotesQ = useLotes();
  const lote = lotesQ.data?.find((l) => l.id === loteId);

  // ── SACAR UNA FACTURA DEL CORTE: DOS VERBOS, SEGÚN QUIÉN LO TENGA (7-dic-2026) ─────────────
  //
  // Esta es la ÚNICA pantalla donde se ven las facturas de un corte, y hasta hoy no se podía
  // operar sobre ninguna. El endpoint de excluir existe desde la mig 0123 y su hook también,
  // pero **nadie lo llamaba**: la gerencia podía aprobar y devolver, y no sacar una factura.
  //
  //   · ABIERTO  → lo tiene tesorería: QUITAR. Es ordenar el borrador, no deja huella de
  //                control y no pide motivo.
  //   · EN_APROBACION → lo tiene la gerencia: EXCLUIR, con motivo, y queda en el informe.
  //
  // Aprobado o cerrado no se toca: ahí hay una firma o un pago.
  const tienePermiso = useTienePermiso();
  const quitar = useQuitarDelLote();
  const excluir = useExcluirDelLote();
  const fecha = useCambiarFechaDeCorte();
  const [sacando, setSacando] = useState<{ id: string; consecutivo: string } | null>(null);
  const esBorrador = lote?.estado === "ABIERTO";
  const enAprobacion = lote?.estado === "EN_APROBACION";
  const puedeQuitar = esBorrador && tienePermiso("cxp.tesoreria");
  const puedeExcluir = enAprobacion && tienePermiso("cxp.aprobar_lote");

  /** Quitar del borrador: sin motivo y sin confirmación, porque es reversible —se vuelve a agregar—. */
  function sacarDelBorrador(documentoId: string) {
    setAviso("");
    quitar.mutate(
      { loteId, documentoId },
      { onError: (err) => setAviso("No se pudo quitar: " + mensajeError(err)) },
    );
  }

  /** Excluir: la respuesta de la gerencia, con motivo, y queda en el informe de control. */
  function excluirConMotivo(documentoId: string, motivo: string) {
    setAviso("");
    excluir.mutate(
      { loteId, documentoId, motivo },
      {
        onSuccess: () => setSacando(null),
        onError: (err) => setAviso("No se pudo excluir: " + mensajeError(err)),
      },
    );
  }
  const { empresaActiva } = useAuth();
  const [bajando, setBajando] = useState(false);
  // Un solo aviso para las dos acciones del encabezado (bajar la planilla, abrir el documento):
  // nunca pasan a la vez y cada una escribe su mensaje completo.
  const [aviso, setAviso] = useState("");

  function imprimir() {
    if (!q.data) return;
    setAviso("");
    // El navegador puede bloquear la ventana: decirlo, porque si no el botón parece no hacer nada.
    if (!abrirReporteLoteImprimible(q.data, empresaActiva?.nombre ?? "")) {
      setAviso("El navegador bloqueó la ventana; permitile abrir ventanas emergentes a este sitio.");
    }
  }

  async function descargar() {
    setBajando(true);
    setAviso("");
    try {
      const blob = await cxpApi.descargarReporteLote(loteId);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `lote-${numero}-por-pagar.csv`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch (err) {
      // Decir «descargado» cuando no se descargó es peor que no descargarlo.
      setAviso("No se pudo descargar la planilla: " + mensajeError(err));
    } finally {
      setBajando(false);
    }
  }

  const r = q.data;
  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 p-4">
      <div className="mt-8 w-full max-w-4xl rounded-xl border border-border bg-surface-raised shadow-lifted">
        <div className="flex items-center justify-between gap-4 border-b border-border px-5 py-3">
          <div>
            <h2 className="text-base font-semibold text-content">Lote #{numero} — lo que se va a pagar</h2>
            {r && (
              <p className="flex flex-wrap items-center gap-x-1 text-sm text-content-muted">
                {/* LA FECHA SE PUEDE CORREGIR MIENTRAS SEA BORRADOR (7-dic-2026). Antes no se
                    podía: equivocarse de viernes obligaba a rehacer el corte entero. Cambiarla
                    REPROGRAMA las facturas, o el papel diría una fecha y la Recepción otra. */}
                {puedeQuitar ? (
                  <>
                    Corte del{" "}
                    <input
                      type="date"
                      value={r.fecha_corte}
                      disabled={fecha.isPending}
                      onChange={(e) =>
                        e.target.value &&
                        fecha.mutate(
                          { loteId, fechaCorte: e.target.value },
                          { onError: (err) => setAviso("No se pudo mover la fecha: " + mensajeError(err)) },
                        )
                      }
                      className="rounded border border-border bg-surface px-1.5 py-0.5 text-sm text-content"
                      title="Mover la fecha del corte reprograma sus facturas"
                    />
                  </>
                ) : (
                  <>Corte del {formatFecha(r.fecha_corte)}</>
                )}{" "}
                ·{" "}
                <b className="text-content">{r.facturas} factura(s)</b> en{" "}
                <b className="text-content">{r.transferencias} transferencia(s)</b> ·{" "}
                {totalesDelCorte(r.totales)}
              </p>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {/* Primero el documento: es el que se firma. La planilla queda para cruzar números. */}
            <Button size="sm" variant="primary" onClick={imprimir} disabled={!r}>
              Imprimir / PDF
            </Button>
            <Button size="sm" variant="secondary" onClick={() => void descargar()} loading={bajando} disabled={!r}>
              Planilla (.csv)
            </Button>
            <Button size="sm" variant="ghost" onClick={onCerrar}>
              Cerrar
            </Button>
          </div>
        </div>

        <div className="max-h-[70vh] overflow-y-auto px-5 py-4">
          {q.isPending ? (
            <LoadingState label="Armando el detalle del corte…" />
          ) : q.isError || !r ? (
            <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />
          ) : (
            <div className="flex flex-col gap-4">
              {aviso && <p className="text-sm text-negativo">{aviso}</p>}
              {r.sin_iban > 0 && (
                <p className="rounded-lg border border-negativo/40 bg-negativo/5 px-3 py-2 text-sm text-negativo">
                  ⚠ {r.sin_iban} transferencia(s) sin cuenta IBAN. El banco las rechaza: cargue el IBAN
                  de esos proveedores antes de subir el archivo.
                </p>
              )}
              {r.pagos.map((p) => (
                <div key={p.huella || p.referencia} className="rounded-lg border border-border">
                  <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-border bg-surface-muted/60 px-3 py-2">
                    <div>
                      <span className="font-medium text-content">{p.proveedor}</span>{" "}
                      <span className="font-mono text-xs text-content-muted">{p.referencia}</span>
                      {p.lineas.length > 1 && (
                        <Badge tone="accent" className="ml-2">
                          {p.lineas.length} facturas en un pago
                        </Badge>
                      )}
                      {!p.iban && (
                        <Badge tone="negativo" className="ml-2">
                          sin IBAN
                        </Badge>
                      )}
                    </div>
                    <span className="font-semibold tabular-nums text-content">
                      {formatMoneda(p.total_crc, monedaDe(p.moneda))}
                    </span>
                  </div>
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="text-left text-[11px] uppercase tracking-wider text-content-muted">
                        <th className="px-3 py-1.5 font-semibold">Factura</th>
                        <th className="px-3 py-1.5 font-semibold">Gasto</th>
                        <th className="px-3 py-1.5 font-semibold">Vence</th>
                        <th className="px-3 py-1.5 text-right font-semibold">Total</th>
                        <th className="px-3 py-1.5 text-right font-semibold">Neto</th>
                        {(puedeQuitar || puedeExcluir) && <th className="px-3 py-1.5" />}
                      </tr>
                    </thead>
                    <tbody>
                      {p.lineas.map((l) => (
                        <tr key={l.consecutivo} className="border-t border-border/60">
                          <td className="px-3 py-1.5 font-mono text-[11px]">{l.consecutivo || "—"}</td>
                          <td className="px-3 py-1.5">{l.gasto || "—"}</td>
                          <td className="px-3 py-1.5 tabular-nums">
                            {l.fecha_vencimiento ? formatFecha(l.fecha_vencimiento) : "—"}
                          </td>
                          {/* EN LA MONEDA DE LA FACTURA. Con «CRC» fijo, una factura de USD
                              1.130,00 se leía «₡1 130,00» —quinientas veces menos— en el papel
                              que la gerencia firma, mientras el cronograma de abajo pedía el tipo
                              de cambio «porque este corte tiene pagos en dólares». */}
                          <td className="px-3 py-1.5 text-right tabular-nums">
                            {formatMoneda(l.total_crc, monedaDe(l.moneda))}
                          </td>
                          <td className="px-3 py-1.5 text-right tabular-nums">
                            {formatMoneda(l.neto_crc, monedaDe(l.moneda))}
                          </td>
                          {(puedeQuitar || puedeExcluir) && (
                            <td className="px-3 py-1.5 text-right">
                              <Button
                                size="sm"
                                variant="ghost"
                                onClick={() =>
                                  puedeQuitar
                                    ? sacarDelBorrador(l.documento_id)
                                    : setSacando({ id: l.documento_id, consecutivo: l.consecutivo })
                                }
                                loading={quitar.isPending || excluir.isPending}
                              >
                                {puedeQuitar ? "Quitar" : "Excluir"}
                              </Button>
                            </td>
                          )}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ))}
              {/* El código interno de cada pago, junto, para poder buscarlo en el estado de cuenta.
                  Va al final y en pequeño: sirve al conciliar, no al revisar. */}
              <p className="text-xs text-content-muted">
                Códigos internos de este corte:{" "}
                <span className="font-mono">{r.pagos.map((p) => p.huella).filter(Boolean).join(" · ") || "—"}</span>
                . En el banco pueden aparecer sin el guion.
              </p>
            </div>
          )}

          {/* El cronograma va ANTES del respaldo: uno se manda para avisar lo que se va a pagar
              y el otro cuando ya se pagó, y ese es el orden en que se usan. */}
          {/* La aprobación va ARRIBA del cronograma: es lo que decide si este corte se puede
              pagar, y el cronograma es justamente el documento que la gerencia mira para
              decidirlo. Abajo se leería después de haber bajado media pantalla. */}
          {lote && <AprobacionDelCortePanel lote={lote} />}

          {/* El motivo de la exclusión. Va acá adentro y no en un diálogo global porque solo tiene
              sentido con una factura elegida de ESTE corte. */}
          {sacando && (
            <MotivoDeExclusion
              consecutivo={sacando.consecutivo}
              pendiente={excluir.isPending}
              onCancelar={() => setSacando(null)}
              onConfirmar={(motivo) => excluirConMotivo(sacando.id, motivo)}
            />
          )}
          <CronogramaPanel loteId={loteId} />
          {/* El cierre va DESPUÉS del cronograma: es el último paso, cuando el banco ya aplicó. */}
          {lote && <CierreDelCortePanel lote={lote} />}

          {/* El respaldo del pago va DENTRO del panel del corte y no en una pantalla aparte: es
              el mismo corte visto de otra forma, y quien lo necesita ya está acá mirándolo. */}
          <AvisoDeCortePanel loteId={loteId} />
        </div>
      </div>
    </div>
  );
}

/**
 * El motivo con que la gerencia saca una factura del corte.
 *
 * EXCLUIR PIDE MOTIVO Y QUITAR NO, y la diferencia no es de forma: la factura vuelve a la bandeja
 * y alguien la va a volver a cortar la semana entrante. Sin el motivo la mete en el mismo corte y
 * la gerencia la vuelve a sacar — el viaje perdido que esta frase evita.
 */
function MotivoDeExclusion({
  consecutivo,
  pendiente,
  onConfirmar,
  onCancelar,
}: {
  consecutivo: string;
  pendiente: boolean;
  onConfirmar: (motivo: string) => void;
  onCancelar: () => void;
}) {
  const [motivo, setMotivo] = useState("");
  return (
    <div className="rounded-lg border border-pendiente/40 bg-pendiente/5 p-3">
      <p className="mb-1 text-sm font-medium text-content">
        Sacar del corte la factura {consecutivo || "(sin consecutivo)"}
      </p>
      <p className="mb-2 text-xs text-content-muted">
        Vuelve a «Por pagar» con su aprobación intacta, lista para el próximo corte. No se deniega.
      </p>
      <textarea
        value={motivo}
        onChange={(e) => setMotivo(e.target.value)}
        autoFocus
        placeholder="Por qué sale de este corte (ej. «el área pidió revisar el monto antes de pagarla»)"
        className="mb-2 min-h-20 w-full rounded-lg border border-border bg-surface px-3 py-2 text-sm text-content placeholder:text-content-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
      />
      <div className="flex justify-end gap-2">
        <Button size="sm" variant="secondary" onClick={onCancelar}>
          Cancelar
        </Button>
        <Button size="sm" loading={pendiente} onClick={() => onConfirmar(motivo.trim())}>
          Excluir del corte
        </Button>
      </div>
    </div>
  );
}
