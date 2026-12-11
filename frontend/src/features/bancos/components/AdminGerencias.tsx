/**
 * El organigrama del presupuesto: qué gerencias hay y qué departamentos suben a cada una.
 *
 * ── Qué es una gerencia y por qué no reemplaza al departamento ───────────────
 *
 * La Gerencia General no lee por departamento. El departamento (Logística, Mercadeo, Servicio /
 * Sala) es con lo que trabaja quien clasifica una factura o registra un empleado; la gerencia
 * (Operacional, Ventas, Financiero) es con lo que se toman las decisiones de presupuesto. Son dos
 * niveles del mismo gasto, no dos nombres para lo mismo.
 *
 * Por eso la gerencia se agregó ENCIMA y no en lugar del departamento: los 14 departamentos ya los
 * usan las facturas de Cuentas por Pagar, los empleados y los fondos de caja chica. Cambiarlos
 * habría obligado a reclasificar esa historia.
 *
 * ── Lo que la pantalla tiene que dejar claro ─────────────────────────────────
 *
 *  1. **Un departamento sin gerencia no desaparece.** Su gasto se muestra aparte, en una fila
 *     propia del tablero. No se reparte ni se esconde: si se escondiera, el total de las gerencias
 *     sería menor que el gasto real sin que nada lo diga.
 *
 *  2. **Desactivar y eliminar no son lo mismo.** Se elimina solo una gerencia a la que no le sube
 *     ningún departamento. Con departamentos atribuidos, eliminarla los dejaría sin gerencia en
 *     silencio; el camino es desactivarla, o cambiarles la gerencia primero.
 */

import { useMemo, useState } from "react";
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ConfirmDialog,
  Input,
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
import { mensajeError } from "@/lib/apiError";
import { useTienePermiso } from "@/features/auth/permisos";
import {
  useAtribuirDepartamento,
  useCambiarActivoGerencia,
  useCrearGerencia,
  useDepartamentosDeBancos,
  useEliminarGerencia,
  useGerencias,
  useRenombrarGerencia,
} from "@/features/bancos/hooks";

export function AdminGerencias() {
  const qGerencias = useGerencias(false);
  const qDeptos = useDepartamentosDeBancos();
  const tienePermiso = useTienePermiso();
  const puedeEditar = tienePermiso("bancos.gerencias");
  const toast = useToast();

  const crear = useCrearGerencia();
  const renombrar = useRenombrarGerencia();
  const cambiarActivo = useCambiarActivoGerencia();
  const eliminar = useEliminarGerencia();
  const atribuir = useAtribuirDepartamento();

  const [nueva, setNueva] = useState("");
  const [editandoId, setEditandoId] = useState<string | null>(null);
  const [nombreEditado, setNombreEditado] = useState("");
  const [porEliminar, setPorEliminar] = useState<{ id: string; nombre: string } | null>(null);

  const gerencias = qGerencias.data?.gerencias ?? [];
  const departamentos = useMemo(() => qDeptos.data ?? [], [qDeptos.data]);
  const sinGerencia = departamentos.filter((d) => d.gerencia_id === "").length;

  function agregar() {
    const nombre = nueva.trim();
    if (nombre === "") {
      toast.error("Escriba el nombre de la gerencia.");
      return;
    }
    crear.mutate(
      { nombre },
      {
        onSuccess: () => {
          toast.success(`Gerencia «${nombre}» creada.`);
          setNueva("");
        },
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  }

  function guardarNombre(id: string) {
    const nombre = nombreEditado.trim();
    if (nombre === "") {
      toast.error("El nombre no puede quedar vacío.");
      return;
    }
    renombrar.mutate(
      { id, nombre },
      {
        onSuccess: () => {
          toast.success("Gerencia actualizada.");
          setEditandoId(null);
        },
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle>Gerencias</CardTitle>
          <p className="mt-1 text-sm text-content-muted">
            Agrupan los departamentos para la lectura de la Gerencia General. El presupuesto se
            sigue definiendo por departamento: el de una gerencia es la suma del de sus áreas.
          </p>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">
          {puedeEditar && (
            <div className="flex flex-wrap items-end gap-2">
              <div className="w-72">
                <Input
                  label="Nueva gerencia"
                  value={nueva}
                  onChange={(e) => setNueva(e.target.value)}
                  placeholder="Operacional"
                  onKeyDown={(e) => {
                    if (e.key === "Enter") agregar();
                  }}
                />
              </div>
              <Button onClick={agregar} disabled={crear.isPending}>
                {crear.isPending ? "Agregando…" : "Agregar"}
              </Button>
            </div>
          )}

          {gerencias.length === 0 ? (
            <p className="text-sm text-content-muted">
              Todavía no hay gerencias. Mientras no las haya, el tablero agrupa todo el gasto en una
              sola fila y la vista por gerencia no aporta nada.
            </p>
          ) : (
            <TableContainer>
              <Table>
                <THead>
                  <TR>
                    <TH>Gerencia</TH>
                    <TH className="text-right">Departamentos</TH>
                    <TH>Estado</TH>
                    {puedeEditar && <TH className="text-right">Acciones</TH>}
                  </TR>
                </THead>
                <TBody>
                  {gerencias.map((g) => (
                    <TR key={g.id}>
                      <TD>
                        {editandoId === g.id ? (
                          <div className="flex items-center gap-2">
                            <Input
                              value={nombreEditado}
                              onChange={(e) => setNombreEditado(e.target.value)}
                              onKeyDown={(e) => {
                                if (e.key === "Enter") guardarNombre(g.id);
                                if (e.key === "Escape") setEditandoId(null);
                              }}
                            />
                            <Button onClick={() => guardarNombre(g.id)}>Guardar</Button>
                            <Button variant="ghost" onClick={() => setEditandoId(null)}>
                              Cancelar
                            </Button>
                          </div>
                        ) : (
                          <span className="font-medium text-content">{g.nombre}</span>
                        )}
                      </TD>
                      <TD className="text-right tabular-nums">{g.departamentos}</TD>
                      <TD>
                        <Badge tone={g.activo ? "positivo" : "neutral"}>
                          {g.activo ? "Vigente" : "Inactiva"}
                        </Badge>
                      </TD>
                      {puedeEditar && (
                        <TD className="text-right">
                          <div className="flex justify-end gap-2">
                            {editandoId !== g.id && (
                              <Button
                                variant="ghost"
                                onClick={() => {
                                  setEditandoId(g.id);
                                  setNombreEditado(g.nombre);
                                }}
                              >
                                Renombrar
                              </Button>
                            )}
                            <Button
                              variant="ghost"
                              onClick={() =>
                                cambiarActivo.mutate(
                                  { id: g.id, activo: !g.activo },
                                  { onError: (e) => toast.error(mensajeError(e)) },
                                )
                              }
                            >
                              {g.activo ? "Desactivar" : "Reactivar"}
                            </Button>
                            {/* Eliminar solo se ofrece cuando no cuelga nada: con departamentos
                                atribuidos el servidor lo rechaza, y ofrecer un botón que siempre
                                falla enseña a desconfiar de los botones. */}
                            {g.departamentos === 0 && (
                              <Button
                                variant="ghost"
                                onClick={() => setPorEliminar({ id: g.id, nombre: g.nombre })}
                              >
                                Eliminar
                              </Button>
                            )}
                          </div>
                        </TD>
                      )}
                    </TR>
                  ))}
                </TBody>
              </Table>
            </TableContainer>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Departamentos por gerencia</CardTitle>
          <p className="mt-1 text-sm text-content-muted">
            {sinGerencia === 0
              ? "Todos los departamentos están atribuidos a una gerencia."
              : `${sinGerencia} de ${departamentos.length} departamentos no están atribuidos: su gasto aparece en una fila aparte del tablero.`}
          </p>
        </CardHeader>
        <CardContent>
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Departamento</TH>
                  <TH>Gerencia</TH>
                </TR>
              </THead>
              <TBody>
                {departamentos.map((d) => (
                  <TR key={d.id}>
                    <TD>
                      <span className="font-medium text-content">{d.nombre}</span>
                    </TD>
                    <TD>
                      {puedeEditar ? (
                        <div className="w-64">
                          <Select
                            value={d.gerencia_id}
                            onChange={(e) =>
                              atribuir.mutate(
                                { departamentoId: d.id, gerenciaId: e.target.value },
                                {
                                  onSuccess: () => toast.success(`${d.nombre} actualizado.`),
                                  onError: (err) => toast.error(mensajeError(err)),
                                },
                              )
                            }
                            options={[
                              { value: "", label: "— Sin atribuir —" },
                              ...gerencias
                                .filter((g) => g.activo || g.id === d.gerencia_id)
                                .map((g) => ({ value: g.id, label: g.nombre })),
                            ]}
                          />
                        </div>
                      ) : d.gerencia_id === "" ? (
                        <Badge tone="pendiente">Sin atribuir</Badge>
                      ) : (
                        <span className="text-content">{d.gerencia}</span>
                      )}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
        </CardContent>
      </Card>

      {porEliminar !== null && (
        <ConfirmDialog
          titulo={`Eliminar «»`}
          descripcion="No le sube ningún departamento, así que no se pierde ningún gasto."
          impacto={["La gerencia se elimina del catálogo", "No se puede deshacer"]}
          textoConfirmar="Eliminar"
          tono="peligro"
          pendiente={eliminar.isPending}
          onCancelar={() => setPorEliminar(null)}
          onConfirmar={() => {
            eliminar.mutate(porEliminar.id, {
              onSuccess: () => {
                toast.success("Gerencia eliminada.");
                setPorEliminar(null);
              },
              onError: (e) => {
                toast.error(mensajeError(e));
                setPorEliminar(null);
              },
            });
          }}
        />
      )}
    </div>
  );
}
