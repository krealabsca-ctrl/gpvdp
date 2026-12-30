/**
 * CxP — La historia de un mes de una responsabilidad (migración 0142).
 *
 * Vive aparte porque lo usan las DOS pantallas: la lista completa de Contabilidad y «Lo mío del
 * mes». Quien más necesita enterarse de que su mes fue reabierto es justamente el titular, y
 * mandarlo a otra pantalla a averiguar por qué sería pedirle que se dé por enterado a ciegas.
 */

import { createPortal } from "react-dom";
import { Badge, Button, EmptyState, ErrorState, LoadingState } from "@/components/ui";
import { etiquetaPeriodo } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { useBitacoraDelPeriodo } from "@/features/cxp/hooks";
import type { LineaDeBitacora, PeriodoResponsabilidad } from "@/api/cxp";

// ---------------------------------------------------------------------------
// La historia de un mes (mig 0142)
// ---------------------------------------------------------------------------
//
// Hasta la 0142 esto no se podía mostrar: el motivo de una reapertura se guardaba en una columna
// que la pantalla solo lee cuando el estado es NO_APLICA —y un mes reabierto queda PENDIENTE—, y
// cada reapertura pisaba el texto de la anterior. El diálogo prometía «queda registrado quién lo
// reabrió y por qué» y el porqué no lo podía leer nadie.

/** Qué dice cada línea, en palabras de alguien que no sabe cómo se llaman los estados adentro. */
function frasesDeLaLinea(l: LineaDeBitacora): { titulo: string; tono: "positivo" | "neutral" | "pendiente" } {
  switch (l.accion) {
    case "CUMPLIDA": {
      const con =
        l.cumplida_con === "FACTURA"
          ? " con una factura"
          : l.cumplida_con === "MOVIMIENTO"
            ? " con un débito del banco"
            : l.cumplida_con === "ACUSE"
              ? " con un acuse adjunto"
              : "";
      return { titulo: `Se dio por cumplida${con}`, tono: "positivo" };
    }
    case "NO_APLICA":
      return { titulo: "Se marcó que este mes no aplicaba", tono: "neutral" };
    default:
      return { titulo: "Se reabrió: volvió a quedar pendiente", tono: "pendiente" };
  }
}

export function PanelDeBitacora(props: { fila: PeriodoResponsabilidad; onCerrar: () => void }) {
  const q = useBitacoraDelPeriodo(props.fila.id);
  const lineas = q.data ?? [];

  return createPortal(
    <div
      className="fixed inset-0 z-[95] flex items-center justify-center bg-black/40 p-4"
      onMouseDown={(e) => e.target === e.currentTarget && props.onCerrar()}
      role="dialog"
      aria-modal="true"
    >
      <div className="flex w-full max-w-2xl flex-col gap-4 rounded-xl border border-border bg-surface-raised p-5 shadow-lifted">
        <div>
          <h2 className="text-lg font-semibold text-content">Historia de {props.fila.nombre}</h2>
          <div className="mt-1 text-sm text-content-muted">
            {etiquetaPeriodo(props.fila.periodo)} · cada vez que este mes cambió de manos. No se pisa ni se borra.
          </div>
        </div>

        {q.isPending ? (
          <LoadingState label="Cargando la historia" />
        ) : q.isError ? (
          <ErrorState message={mensajeError(q.error)} onRetry={() => q.refetch()} />
        ) : lineas.length === 0 ? (
          <EmptyState message="Este mes todavía no tiene historia.">
            {/* Lo de antes del 17-dic-2026 no se puede reconstruir: su motivo nunca se guardó en
                ningún lugar legible. Decirlo es mejor que dejar pensando que se perdió algo. */}
            <p className="max-w-lg text-sm text-content-muted">
              Lo que haya pasado antes del 17 de diciembre de 2026 no quedó escrito: hasta esa fecha el sistema
              guardaba la acción pero no el porqué.
            </p>
          </EmptyState>
        ) : (
          <ol className="flex max-h-[55vh] flex-col gap-3 overflow-y-auto pr-1">
            {lineas.map((l) => {
              const { titulo, tono } = frasesDeLaLinea(l);
              return (
                <li key={l.id} className="rounded-lg border border-border bg-surface-muted px-3 py-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone={tono}>{l.accion === "REABIERTA" ? "Reabierta" : l.accion === "CUMPLIDA" ? "Cumplida" : "No aplica"}</Badge>
                    <span className="text-sm font-medium text-content">{titulo}</span>
                  </div>
                  <p className="mt-1 text-xs text-content-muted">
                    {/* Quién, siempre: una corrección sin nombre no es una traza. */}
                    {l.usuario_nombre || "alguien que ya no está en el sistema"} · {l.cuando}
                  </p>
                  {l.motivo && <p className="mt-1 text-sm text-content">«{l.motivo}»</p>}
                </li>
              );
            })}
          </ol>
        )}

        <div className="flex justify-end">
          <Button variant="secondary" onClick={props.onCerrar}>
            Cerrar
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}
