/**
 * Repartir la plata que quedó a favor.
 *
 * POR QUÉ HACE FALTA. Un cobro se aplica contra los cargos que EXISTEN cuando entra. Si el
 * cargo nace después —porque la generación no había corrido para ese período— el pago se queda
 * a favor para siempre: el cliente pagó, el sistema tiene la plata, y el contrato igual sale en
 * la cola de cobro. Un gestor lo llamaría a cobrarle algo que ya pagó.
 *
 * EL CASO QUE LO DESTAPÓ (28-dic-2026, Coopeprofa): después de generar 19.879 cargos, ₡254,8 M
 * de los ₡308,8 M cobrados seguían a favor, y 756 contratos tenían plata a favor Y deuda al
 * mismo tiempo. CO11779 había pagado 12 veces ₡60.000 contra dos cargos de ₡10.000, con cero
 * aplicado.
 *
 * NO INVENTA REGLA: reparte con el mismo FIFO que usa un cobro al entrar, del cargo más viejo
 * al más nuevo. Lo único que cambia es cuándo se corre.
 */
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { Button, ConfirmDialog, useToast } from "@/components/ui";
import { cxcApi } from "@/api/cxc";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";
import { mensajeError } from "@/lib/apiError";
import { formatMoneda } from "@/lib/format";

export function ReaplicarSaldoAFavor() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  const toast = useToast();
  const [confirmando, setConfirmando] = useState(false);

  const plan = useQuery({
    queryKey: ["cxc", empresaId, "reaplicar-plan"],
    queryFn: () => cxcApi.planReaplicacion(),
    enabled: !!empresaId,
  });

  const reaplicar = useMutation({
    mutationFn: () => cxcApi.reaplicarSaldoAFavor(plan.data?.contratos ?? -1),
    onSuccess: (r) => {
      toast.success(
        `${formatMoneda(r.hecho.aplicado)} aplicados en ${r.hecho.contratos.toLocaleString("es-CR")} contratos`,
      );
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId] });
      setConfirmando(false);
    },
    onError: (e) => {
      toast.error(mensajeError(e));
      setConfirmando(false);
      void plan.refetch();
    },
  });

  const p = plan.data;
  // Sin contratos con plata y deuda a la vez no hay nada que repartir, y el panel no se pinta.
  if (!p || p.contratos === 0) return null;

  return (
    <div className="mt-4 rounded-lg border border-border bg-surface-raised px-3 py-3">
      <p className="text-sm font-medium">Hay pagos que no se aplicaron a ninguna deuda</p>
      <p className="mt-0.5 text-xs text-content-muted">
        Un pago se reparte contra los cargos que existían cuando entró. Si el cargo se generó
        después, el pago quedó a favor y el contrato sigue saliendo en la cola de cobro.
      </p>

      <div className="mt-2 text-xs">
        <b>{p.contratos.toLocaleString("es-CR")}</b> contratos tienen plata a favor y deuda al
        mismo tiempo: {formatMoneda(p.a_favor)} a favor contra {formatMoneda(p.deuda)} que deben.
        {/* LA CIFRA QUE IMPORTA es la tercera, no las dos de arriba: no se puede aplicar más
            plata de la que hay, ni más de lo que se debe. */}{" "}
        Se aplicarían <b>{formatMoneda(p.se_aplicaria)}</b>.
      </div>

      <Button
        className="mt-3"
        variant="secondary"
        loading={reaplicar.isPending}
        onClick={() => setConfirmando(true)}
      >
        Aplicar {formatMoneda(p.se_aplicaria)}
      </Button>

      {confirmando && (
        <ConfirmDialog
          titulo="Aplicar los pagos que están a favor"
          descripcion={
            "Se reparten contra los cargos pendientes, del más viejo al más nuevo, igual que " +
            "cuando entra un pago nuevo. Esto no se puede deshacer."
          }
          impacto={[
            `Se aplican ${formatMoneda(p.se_aplicaria)} en ${p.contratos.toLocaleString("es-CR")} contratos`,
            "No entra ni sale plata: la que ya estaba cobrada pasa a saldar deuda",
            "Los pagos reversados no se tocan",
          ]}
          textoConfirmar="Aplicar"
          pendiente={reaplicar.isPending}
          onConfirmar={() => reaplicar.mutate()}
          onCancelar={() => setConfirmando(false)}
        />
      )}
    </div>
  );
}
