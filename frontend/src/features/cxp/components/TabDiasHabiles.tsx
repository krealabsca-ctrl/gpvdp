/**
 * CxP — El calendario de días hábiles (migración 0143).
 *
 * POR QUÉ ESTA PANTALLA EXISTE. Hasta hoy el sistema no sabía qué es un feriado: una
 * responsabilidad que vencía «el 15» vencía el 15 aunque fuera domingo, y quien la tenía a cargo
 * se enteraba el lunes con la pantalla diciéndole VENCIDA. En 2027 hay doce feriados en Costa
 * Rica y CINCO de los nueve de pago obligatorio caen sábado o domingo.
 *
 * POR QUÉ SE EDITA Y NO SE CALCULA. La ley 9875 trasladaba los feriados al lunes y rigió solo de
 * 2020 a 2024; hoy no se trasladan y hay un proyecto sin aprobar que volvería a hacerlo. Semana
 * Santa se mueve con la Pascua. Una fórmula en el código obliga a un programador cada vez que el
 * país cambia de opinión; esta tabla la corrige quien administra el sistema, el mismo día.
 */

import { useState } from "react";
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  ErrorState,
  Input,
  LoadingState,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
  useToast,
} from "@/components/ui";
import { mensajeError } from "@/lib/apiError";
import { useCrearFeriado, useEliminarFeriado, useFeriados } from "@/features/cxp/hooks";
import type { Feriado } from "@/api/cxp";

/** Agrupa por año: un listado corrido de dos años es imposible de revisar. */
function porAnio(feriados: Feriado[]): Array<[string, Feriado[]]> {
  const mapa = new Map<string, Feriado[]>();
  for (const f of feriados) {
    const anio = f.fecha.slice(0, 4);
    const ya = mapa.get(anio);
    if (ya) ya.push(f);
    else mapa.set(anio, [f]);
  }
  return [...mapa.entries()].sort((a, b) => a[0].localeCompare(b[0]));
}

export function TabDiasHabiles({ puedeEditar }: { puedeEditar: boolean }) {
  const q = useFeriados();
  const crear = useCrearFeriado();
  const borrar = useEliminarFeriado();
  const toast = useToast();

  const [fecha, setFecha] = useState("");
  const [nombre, setNombre] = useState("");
  const [bancario, setBancario] = useState(true);
  const [soloEstaEmpresa, setSoloEstaEmpresa] = useState(false);

  if (q.isLoading) return <LoadingState label="Cargando el calendario…" />;
  if (q.isError) return <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />;

  const estado = q.data;
  if (!estado) return <EmptyState message="No se pudo leer el calendario." />;

  const agregar = () => {
    if (!fecha || !nombre.trim()) return;
    crear.mutate(
      { fecha, nombre: nombre.trim(), bancario, solo_esta_empresa: soloEstaEmpresa },
      {
        onSuccess: () => {
          toast.success("Feriado agregado");
          setFecha("");
          setNombre("");
          setBancario(true);
          setSoloEstaEmpresa(false);
        },
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  };

  const quitar = (f: Feriado) => {
    borrar.mutate(f.id, {
      onSuccess: () => toast.success("Feriado quitado"),
      onError: (e) => toast.error(mensajeError(e)),
    });
  };

  return (
    <div className="flex flex-col gap-4">
      <Card>
        <CardHeader>
          <CardTitle>Qué hace este calendario</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-2 text-sm text-content-muted">
          <p>
            Cuando una responsabilidad vence un sábado, un domingo o uno de estos días, el sistema
            puede adelantar la fecha al día hábil anterior o correrla al siguiente. Lo decide cada
            acuerdo por separado, en «Los acuerdos → Editar».
          </p>
          <p>
            Un feriado marcado <strong className="text-content">cierra bancos</strong> mueve fechas.
            Los de pago no obligatorio —2 de agosto, 31 de agosto, 1 de diciembre— vienen sin marcar
            porque los bancos abren; si en la práctica alguno cierra, basta con quitarlo y volver a
            agregarlo marcado.
          </p>
        </CardContent>
      </Card>

      {estado.falta_el_proximo_anio && (
        <div className="rounded-lg border border-pendiente/40 bg-pendiente/10 px-4 py-3 text-sm text-content">
          <strong>El calendario llega hasta {estado.hasta_anio}.</strong> Mientras no se carguen los
          feriados del año siguiente, ninguna fecha de ese año se va a correr: el sistema prefiere
          dejarla donde está antes que suponer que no hay feriados. El Ministerio de Trabajo publica
          la lista oficial cada año.
        </div>
      )}

      {puedeEditar && (
        <Card>
          <CardHeader>
            <CardTitle>Agregar un día</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
              <Input
                label="Fecha"
                type="date"
                value={fecha}
                onChange={(e) => setFecha(e.target.value)}
              />
              <div className="sm:col-span-2">
                <Input
                  label="Cómo se llama"
                  placeholder="Día de la Independencia"
                  value={nombre}
                  onChange={(e) => setNombre(e.target.value)}
                />
              </div>
            </div>
            <label className="flex items-center gap-2 text-sm text-content">
              <input
                type="checkbox"
                checked={bancario}
                onChange={(e) => setBancario(e.target.checked)}
                className="h-4 w-4 rounded border-border"
              />
              Ese día cierran los bancos (mueve las fechas de vencimiento)
            </label>
            <label className="flex items-center gap-2 text-sm text-content">
              <input
                type="checkbox"
                checked={soloEstaEmpresa}
                onChange={(e) => setSoloEstaEmpresa(e.target.checked)}
                className="h-4 w-4 rounded border-border"
              />
              Solo para esta empresa (un aniversario, un cierre por inventario)
            </label>
            <div>
              <Button onClick={agregar} disabled={!fecha || !nombre.trim() || crear.isPending}>
                {crear.isPending ? "Agregando…" : "Agregar al calendario"}
              </Button>
            </div>
          </CardContent>
        </Card>
      )}

      {estado.feriados.length === 0 ? (
        <EmptyState message="El calendario está vacío. Sin feriados cargados ninguna fecha de vencimiento se corre: todas se quedan tal como se declararon." />
      ) : (
        porAnio(estado.feriados).map(([anio, delAnio]) => (
          <Card key={anio}>
            <CardHeader>
              <CardTitle>
                {anio} · {delAnio.length} días
              </CardTitle>
            </CardHeader>
            <CardContent>
              <TableContainer>
                <Table>
                  <THead>
                    <TR>
                      <TH>Fecha</TH>
                      <TH>Día</TH>
                      <TH>Feriado</TH>
                      <TH>Alcance</TH>
                      <TH>Bancos</TH>
                      {puedeEditar && <TH> </TH>}
                    </TR>
                  </THead>
                  <TBody>
                    {delAnio.map((f) => (
                      <TR key={f.id}>
                        <TD className="tabular-nums">{f.fecha}</TD>
                        <TD className="capitalize text-content-muted">{f.dia_semana}</TD>
                        <TD>{f.nombre}</TD>
                        <TD>
                          <Badge tone={f.del_pais ? "neutral" : "accent"}>
                            {f.del_pais ? "Todo el país" : "Solo esta empresa"}
                          </Badge>
                        </TD>
                        <TD>
                          {f.bancario ? (
                            <Badge tone="negativo">Cierran</Badge>
                          ) : (
                            <span className="text-xs text-content-muted">Abren</span>
                          )}
                        </TD>
                        {puedeEditar && (
                          <TD>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => quitar(f)}
                              disabled={borrar.isPending}
                            >
                              Quitar
                            </Button>
                          </TD>
                        )}
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
            </CardContent>
          </Card>
        ))
      )}
    </div>
  );
}
