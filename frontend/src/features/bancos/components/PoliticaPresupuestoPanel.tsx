/**
 * Los umbrales con los que la empresa juzga su presupuesto.
 *
 * ── Qué cambió y por qué ─────────────────────────────────────────────────────
 *
 * Antes esto era un campo suelto en la barra de filtros, «Avisar al consumir __ %», con 90 escrito
 * en el código. Cada quien lo movía, no se guardaba, y al salir de la pantalla volvía a 90. El
 * resultado es que dos personas podían mirar la misma empresa el mismo día con criterios distintos
 * sin que ninguna lo supiera: un umbral que no se guarda es una preferencia, no una política.
 *
 * Ahora son DOS umbrales, guardados por empresa, que fija Finanzas o la Gerencia General:
 *
 *  - **Aviso**: a partir de acá el área se marca «próximo al límite».
 *  - **Excedido**: a partir de acá se marca en rojo.
 *
 * Son dos y no uno porque el «excedido» estaba clavado en 100 %: una empresa que quiera dar por
 * perdida un área recién al 110 % no tenía forma de decirlo.
 *
 * ── Avisar, no bloquear ──────────────────────────────────────────────────────
 *
 * Pasar el umbral NO frena nada: no impide aprobar una factura en Cuentas por Pagar ni emitir un
 * pago. Se decidió así a propósito, y el panel lo dice, porque un semáforo en rojo que no frena
 * nada se interpreta solo si está escrito que no frena nada.
 */

import { useEffect, useState } from "react";
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  useToast,
} from "@/components/ui";
import { mensajeError } from "@/lib/apiError";
import { useTienePermiso } from "@/features/auth/permisos";
import { useGuardarPoliticaPresupuesto, usePoliticaPresupuesto } from "@/features/bancos/hooks";
import { textoDeLaPolitica } from "@/features/bancos/presupuestoTextos";

export function PoliticaPresupuestoPanel({ compacto = false }: { compacto?: boolean }) {
  const q = usePoliticaPresupuesto();
  const guardar = useGuardarPoliticaPresupuesto();
  const tienePermiso = useTienePermiso();
  const puedeFijar = tienePermiso("bancos.politica_presupuesto");
  const toast = useToast();

  const [editando, setEditando] = useState(false);
  const [aviso, setAviso] = useState("");
  const [critico, setCritico] = useState("");
  const [nota, setNota] = useState("");

  // Los campos arrancan con lo que está vigente, no vacíos: ajustar «80» a «85» no debería
  // obligar a volver a escribir los dos números.
  useEffect(() => {
    if (q.data) {
      setAviso(q.data.umbral_aviso);
      setCritico(q.data.umbral_critico);
      setNota(q.data.nota);
    }
  }, [q.data]);

  if (!q.data) return null;
  const p = q.data;

  // ── LA VERSIÓN DE UNA LÍNEA (15-dic-2026) ────────────────────────────────────────────────
  //
  // La caja entera mide 311 px y vivía arriba del todo, a más de 2.000 px de la tabla cuyo color
  // explica. El argumento para ponerla primero sigue siendo bueno —«rojo» no dice nada si no se
  // sabe si es rojo desde el 90 % o desde el 100 %—, pero se cumple mejor así: el criterio viaja
  // PEGADO al semáforo, dentro del encabezado de la tabla, en una línea.
  //
  // Lo que se puede cambiar no se duplica: esta versión solo lee. La caja completa, con el botón
  // para fijar los umbrales, sigue existiendo una sola vez, al pie de la misma pantalla.
  if (compacto) {
    return (
      <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
        <span className="flex items-center gap-2">
          <Badge tone="pendiente">Próximo al límite</Badge>
          <span className="text-sm tabular-nums text-content-muted">
            desde {p.umbral_aviso} %
          </span>
        </span>
        <span className="flex items-center gap-2">
          <Badge tone="negativo">Presupuesto excedido</Badge>
          <span className="text-sm tabular-nums text-content-muted">
            desde {p.umbral_critico} %
          </span>
        </span>
      </div>
    );
  }

  function cancelar() {
    setAviso(p.umbral_aviso);
    setCritico(p.umbral_critico);
    setNota(p.nota);
    setEditando(false);
  }

  function enviar() {
    const a = Number(aviso);
    const c = Number(critico);
    // Se valida acá para dar la frase completa sin un viaje al servidor. El servidor y la base
    // validan igual: esto es comodidad, no la garantía.
    if (!Number.isFinite(a) || !Number.isFinite(c) || a < 1 || c < 1 || a > 1000 || c > 1000) {
      toast.error("Los umbrales deben ser números entre 1 y 1000.");
      return;
    }
    if (a > c) {
      toast.error("El umbral de aviso no puede ser mayor que el de excedido: avisaría después.");
      return;
    }
    guardar.mutate(
      { aviso: aviso.trim(), critico: critico.trim(), nota: nota.trim() },
      {
        onSuccess: () => {
          toast.success("Umbrales actualizados para toda la empresa.");
          setEditando(false);
        },
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  }

  return (
    <Card>
      <CardHeader className="flex flex-row items-start justify-between gap-4">
        <div>
          <CardTitle>Criterio de evaluación</CardTitle>
          <p className="mt-1 text-sm text-content-muted">
            {textoDeLaPolitica(p.umbral_aviso, p.umbral_critico, p.por_defecto)}
          </p>
        </div>
        {puedeFijar && !editando && (
          <Button variant="secondary" onClick={() => setEditando(true)}>
            Modificar umbrales
          </Button>
        )}
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {!editando && (
          <div className="flex flex-wrap items-center gap-6">
            <div className="flex items-center gap-2">
              <Badge tone="pendiente">Próximo al límite</Badge>
              <span className="text-sm tabular-nums text-content">
                desde {p.umbral_aviso} % de consumo
              </span>
            </div>
            <div className="flex items-center gap-2">
              <Badge tone="negativo">Presupuesto excedido</Badge>
              <span className="text-sm tabular-nums text-content">
                desde {p.umbral_critico} % de consumo
              </span>
            </div>
          </div>
        )}

        {editando && (
          <div className="flex flex-col gap-4">
            <div className="flex flex-wrap items-start gap-4">
              <div className="w-48">
                <Input
                  label="Aviso (%)"
                  value={aviso}
                  onChange={(e) => setAviso(e.target.value)}
                  inputMode="decimal"
                  hint="Se marca «próximo al límite»"
                />
              </div>
              <div className="w-48">
                <Input
                  label="Excedido (%)"
                  value={critico}
                  onChange={(e) => setCritico(e.target.value)}
                  inputMode="decimal"
                  hint="Se marca en rojo"
                />
              </div>
              <div className="w-80">
                <Input
                  label="Nota (opcional)"
                  value={nota}
                  onChange={(e) => setNota(e.target.value)}
                  placeholder="Acuerdo de Gerencia del 10 de diciembre"
                  hint="Queda registrada junto con los umbrales"
                />
              </div>
            </div>
            <div className="flex gap-2">
              <Button onClick={enviar} disabled={guardar.isPending}>
                {guardar.isPending ? "Guardando…" : "Guardar umbrales"}
              </Button>
              <Button variant="ghost" onClick={cancelar} disabled={guardar.isPending}>
                Cancelar
              </Button>
            </div>
          </div>
        )}

        {p.nota !== "" && !editando && (
          <p className="text-sm text-content-muted">Nota: {p.nota}</p>
        )}

        <p className="text-xs text-content-muted">
          Superar un umbral genera un aviso visible; no bloquea la aprobación de facturas ni la
          emisión de pagos.
          {!puedeFijar && " Los definen la Dirección Financiera y la Gerencia General."}
        </p>
      </CardContent>
    </Card>
  );
}
