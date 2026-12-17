/**
 * Quién tocó el presupuesto (15-dic-2026).
 *
 * ── POR QUÉ ESTA PANTALLA NO EXISTÍA ─────────────────────────────────────────────────────────
 *
 * El sistema venía grabando cada cambio de presupuesto desde agosto —quién, cuándo, qué monto y
 * con qué nota— en `auditoria_evento`, una tabla que ni siquiera admite UPDATE ni DELETE. Y no
 * había UNA sola pantalla ni endpoint que la leyera: para contestar «¿quién me bajó el
 * presupuesto de Operaciones?» había que entrar a la base de datos.
 *
 * Una auditoría que solo se puede consultar por SQL no cumple su función, que es que la pregunta
 * se conteste en el momento en que alguien la hace —en una reunión, discutiendo un número— y no
 * tres días después por correo.
 *
 * ── LO QUE ESTA PANTALLA TIENE PROHIBIDO AFIRMAR ─────────────────────────────────────────────
 *
 * Hasta hoy el valor ANTERIOR no se guardaba: la columna existía y nadie la escribía. Así que los
 * eventos viejos no pueden decir de cuánto a cuánto cambió el monto, y esta pantalla lo dice con
 * esas palabras en vez de mostrar un vacío. Si mostrara el vacío a secas, cada cambio viejo
 * parecería un alta —«Ana puso ₡1.000.000 donde no había nada»— cuando pudo haber sido un recorte
 * a la mitad. La marca `anterior_sin_registrar` es lo que separa «no había» de «no se registró».
 */
import { useState } from "react";
import {
  Badge,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  ErrorState,
  LoadingState,
  Select,
  TBody,
  TD,
  TH,
  THead,
  Table,
  TableContainer,
  TR,
} from "@/components/ui";
import { formatMonto } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import {
  useAuditoriaPresupuesto,
  useDepartamentosDeBancos,
} from "@/features/bancos/hooks";
import type { BadgeTone } from "@/components/ui";

/**
 * Cuántos movimientos puede pedir la pantalla. El servidor acota en 500 de todos modos.
 *
 * ARRANCA EN 10 Y NO EN 50. Medido con los 26 movimientos que había el 15-dic-2026, el panel
 * ocupaba 1.791 px: más que el formulario de cargar presupuesto (908 px) y la sección más alta de
 * la pantalla. Un historial que se consulta de vez en cuando no puede pesar el doble que el
 * formulario que se usa todos los años —es el mismo desbalance que nos hizo partir «Control»—, y
 * la tabla solo crece: es append-only.
 */
const CUANTOS = [10, 25, 50, 100, 200];

/**
 * El color dice si el acto QUITÓ algo. Reemplazar y borrar son los dos que hacen desaparecer un
 * monto autorizado, y son los que se buscan cuando alguien abre esta pantalla.
 */
const TONO: Record<string, BadgeTone> = {
  Cargado: "positivo",
  Reemplazado: "pendiente",
  Borrado: "negativo",
  Guardado: "neutral",
};

export function AuditoriaPresupuestoPanel() {
  const deptos = useDepartamentosDeBancos();
  const [deptoID, setDeptoID] = useState("");
  const [cuantos, setCuantos] = useState(10);
  const q = useAuditoriaPresupuesto(deptoID, cuantos);

  const movs = q.data ?? [];
  const hayViejos = movs.some((m) => m.anterior_sin_registrar);

  return (
    <Card>
      <CardHeader>
        <CardTitle>Quién tocó el presupuesto</CardTitle>
        <p className="mt-1 text-sm text-content-muted">
          Cada carga, reemplazo y borrado de un monto autorizado o de una meta de ingreso, del más
          reciente al más viejo. El registro no se puede editar ni borrar.
        </p>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="flex flex-wrap items-end gap-3">
          <div className="w-72">
            <Select
              label="Área"
              id="auditoria-depto"
              value={deptoID}
              onChange={(e) => setDeptoID(e.target.value)}
              options={[
                { value: "", label: "Todas las áreas" },
                ...(deptos.data ?? []).map((d) => ({ value: d.id, label: d.nombre })),
              ]}
            />
          </div>
          <div className="w-44">
            <Select
              label="Cuántos ver"
              id="auditoria-cuantos"
              value={String(cuantos)}
              onChange={(e) => setCuantos(Number(e.target.value))}
              options={CUANTOS.map((n) => ({ value: String(n), label: `Últimos ${n}` }))}
            />
          </div>
        </div>

        {/* El aviso va UNA vez arriba y no repetido en cada fila: es una condición del período, no
            una propiedad de cada movimiento. */}
        {hayViejos && (
          <p className="rounded-md bg-surface-muted px-3 py-2 text-xs text-content-muted">
            El monto <strong>anterior</strong> se empezó a guardar el 15 de diciembre de 2026. En
            los movimientos de antes de esa fecha consta quién, cuándo y con qué monto quedó, pero
            no contra qué monto se cambió: por eso aparecen como «Guardado» y no como «Cargado» o
            «Reemplazado».
          </p>
        )}

        {q.isLoading && <LoadingState />}
        {q.isError && <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />}
        {q.isSuccess && movs.length === 0 && (
          <EmptyState
            message={
              deptoID === ""
                ? "Todavía nadie ha cargado ni cambiado un presupuesto en esta empresa."
                : "Esa área no tiene movimientos de presupuesto."
            }
          />
        )}

        {movs.length > 0 && (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Cuándo</TH>
                  <TH>Quién</TH>
                  <TH>Qué pasó</TH>
                  <TH>Sobre qué</TH>
                  <TH>Período</TH>
                  <TH className="text-right">Antes</TH>
                  <TH className="text-right">Después</TH>
                </TR>
              </THead>
              <TBody>
                {movs.map((m, i) => (
                  <TR key={`${m.ts}-${m.accion}-${m.area}-${m.periodo}-${i}`}>
                    <TD className="tabular-nums text-content-muted">{m.ts}</TD>
                    <TD className="font-medium text-content">
                      {m.usuario || <span className="text-content-muted">sin registrar</span>}
                    </TD>
                    <TD>
                      <Badge tone={TONO[m.movimiento] ?? "neutral"}>{m.movimiento}</Badge>
                    </TD>
                    <TD>
                      {/* El override del ancho va en un div adentro: `cn` no es tailwind-merge y
                          la clase de la celda no pisaría el `whitespace-nowrap` de la primitiva. */}
                      <div className="max-w-xs whitespace-normal">
                        <span className="text-content">{m.que}</span>
                        {(m.area || m.partida) && (
                          <span className="block text-xs text-content-muted">
                            {[m.area, m.partida].filter(Boolean).join(" · ")}
                          </span>
                        )}
                        {m.detalle && (
                          <span className="block text-xs text-content-muted">{m.detalle}</span>
                        )}
                        {m.nota && (
                          <span className="block text-xs italic text-content-muted">«{m.nota}»</span>
                        )}
                      </div>
                    </TD>
                    <TD className="tabular-nums text-content-muted">{m.periodo || "—"}</TD>
                    <TD className="text-right tabular-nums">
                      {m.anterior_sin_registrar ? (
                        <span
                          className="text-xs text-content-muted"
                          title="Este movimiento es de antes del 15 de diciembre de 2026, cuando el monto anterior no se guardaba."
                        >
                          no se registró
                        </span>
                      ) : m.monto_anterior ? (
                        formatMonto(m.monto_anterior)
                      ) : (
                        <span className="text-xs text-content-muted" title="No había monto cargado antes de este movimiento.">
                          sin monto
                        </span>
                      )}
                    </TD>
                    <TD className="text-right font-medium tabular-nums">
                      {m.monto_nuevo ? (
                        formatMonto(m.monto_nuevo)
                      ) : (
                        <span className="text-xs text-content-muted">—</span>
                      )}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
        )}

        {/* Si la lista llegó al tope pedido es que hay más atrás. Decirlo evita que alguien
            concluya «este cambio no quedó registrado» cuando lo que pasa es que no entró en los
            últimos diez. No se muestra un total porque contarlo costaría una consulta más sobre
            una tabla que solo crece. */}
        {movs.length === cuantos && (
          <p className="text-xs text-content-muted">
            Se están viendo los últimos {cuantos}. Hay más movimientos atrás: elija un número más
            alto en «Cuántos ver».
          </p>
        )}
      </CardContent>
    </Card>
  );
}
