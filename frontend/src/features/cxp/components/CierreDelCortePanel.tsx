/**
 * Cerrar el corte: confirmar en qué día el banco debitó (mig 0128).
 *
 * ── POR QUÉ EXISTE ───────────────────────────────────────────────────────────────────────────
 *
 * El endpoint de cerrar lote existía desde la mig 0104 y NINGUNA pantalla lo llamaba. El
 * resultado, medido el 19-nov-2026: los 22 lotes con pagos estaban en estado ABIERTO, así que el
 * sistema no sabía en qué fecha había salido la plata de ninguna factura. La Recepción tenía que
 * mostrar «corte del 13/07» —para cuándo se programó— en vez de la fecha real.
 *
 * ── LA FECHA SE CONFIRMA, NO SE INFIERE ──────────────────────────────────────────────────────
 *
 * El día del cierre no es el día del pago: el banco aplica el viernes y alguien cierra el lunes.
 * Por eso el campo viene con HOY propuesto —un clic cuando coincide— pero editable. Una fecha
 * futura se rechaza en el servidor: el banco no pudo debitar mañana.
 *
 * ── CERRAR NO SE BLOQUEA POR EL RESPALDO ─────────────────────────────────────────────────────
 *
 * Al cerrar, el servidor devuelve qué facturas del corte el banco todavía no debitó. Se informa
 * pero no se impide: el banco puede ir atrasado y el corte seguir bien dado. Es el único momento
 * en que alguien está mirando ese lote con intención de terminarlo, así que es cuando conviene
 * decirlo.
 */
import { useState } from "react";

import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Input, useToast } from "@/components/ui";
import type { LotePago, RespaldoDelLote } from "@/api/cxp";
import { cxpApi } from "@/api/cxp";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { mensajeError } from "@/lib/apiError";
import { formatFecha } from "@/lib/format";
import { queryKeys } from "@/api/queryKeys";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";

/** Hoy como «YYYY-MM-DD», que es lo que espera un <input type="date">. */
function hoyISO(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

export function CierreDelCortePanel({ lote }: { lote: LotePago }) {
  const toast = useToast();
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  const [fecha, setFecha] = useState(hoyISO());
  const [respaldo, setRespaldo] = useState<RespaldoDelLote | null>(null);

  const cerrar = useMutation({
    mutationFn: () => cxpApi.cerrarLote(lote.id, fecha),
    onSuccess: (res) => {
      setRespaldo(res.respaldo);
      toast.success("Corte cerrado.");
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) });
    },
    onError: (e) => toast.error(mensajeError(e)),
  });

  const cerrado = lote.estado === "CERRADO";
  // Los dos estados en que el archivo del banco pudo salir. Mismo par que guarda `MacroLote`.
  const aprobado = lote.estado === "APROBADO" || cerrado;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Cierre del corte</CardTitle>
        <p className="mt-1 text-sm text-content-muted">
          {cerrado
            ? "El corte está cerrado: su contenido quedó congelado."
            : "Se cierra cuando el banco ya aplicó el pago. Acá se confirma en qué día debitó."}
        </p>
      </CardHeader>

      <CardContent className="flex flex-col gap-4">
        {cerrado ? (
          <div className="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm">
            <Badge tone="positivo">cerrado</Badge>
            {lote.fecha_pago ? (
              <span>
                <span className="text-content-muted">El banco debitó el </span>
                <b>{formatFecha(lote.fecha_pago)}</b>
              </span>
            ) : (
              // Los 22 lotes que ya estaban cerrados antes de la mig 0128 no tienen esta fecha, y
              // nadie sabe hoy cuál fue: se dice en vez de rellenarla con la del corte.
              <span className="text-content-muted">
                Se cerró antes de que el sistema guardara la fecha de pago.
              </span>
            )}
          </div>
        ) : (
          <>
            {/* CERRAR ES AFIRMAR QUE EL BANCO DEBITÓ (16-dic-2026). Un corte sin aprobar no tiene
                cómo haber llegado al banco: la macro no se baja hasta que la gerencia lo apruebe
                (mig 0123). El botón NO se quita —en la base de producción no hay ni una cuenta
                activa con `cxp.aprobar_lote`, así que esconderlo dejaría cortes sin poder
                terminarse— pero se dice lo que se está afirmando antes de afirmarlo. */}
            {!aprobado && (
              <p className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-3 py-2 text-sm">
                ⚠ Este corte <b>todavía no está aprobado</b>, así que su archivo no se pudo bajar
                del sistema. Cerrarlo afirma que el banco ya debitó estas facturas. Si el pago no
                salió, lo que corresponde es mandarlo a aprobar.
              </p>
            )}
            <div className="flex flex-wrap items-end gap-3">
              <Input
                label="El banco debitó el"
                type="date"
                value={fecha}
                max={hoyISO()}
                onChange={(e) => setFecha(e.target.value)}
              />
              <Button onClick={() => cerrar.mutate()} loading={cerrar.isPending}>
                Cerrar el corte
              </Button>
              <span className="text-sm text-content-muted">
                Se programó para el {formatFecha(lote.fecha_corte)}.
              </span>
            </div>
          </>
        )}

        {/* Lo que el banco todavía no debitó, tal como lo devuelve el cierre. */}
        {respaldo && respaldo.sin_respaldo.length > 0 && (
          <div className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-3 py-2 text-sm">
            <p>
              El corte quedó cerrado, pero <b>{respaldo.sin_respaldo.length}</b> de sus{" "}
              {respaldo.facturas} facturas todavía no aparecen en el banco. No impide el cierre: el
              banco puede ir atrasado.
            </p>
            <ul className="mt-2 list-disc pl-5 text-content-muted">
              {respaldo.sin_respaldo.slice(0, 5).map((f) => (
                <li key={f.documento_id ?? f.consecutivo}>
                  {f.proveedor} · {f.consecutivo}
                </li>
              ))}
              {respaldo.sin_respaldo.length > 5 && (
                <li>y {respaldo.sin_respaldo.length - 5} más</li>
              )}
            </ul>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
