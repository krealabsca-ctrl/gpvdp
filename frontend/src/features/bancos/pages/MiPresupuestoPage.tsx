/**
 * «Mi presupuesto»: cómo va el gasto de mi área, sin entrar a Bancos (mig 0124).
 *
 * EL PEDIDO (Director Financiero, 16-nov-2026): «debo permitirle ver a los líderes, gerencias,
 * jefaturas cómo van sus gastos del mes, pero sin darle acceso al módulo de bancos… el tema de
 * los accesos no va tan ligado al perfil sino al usuario».
 *
 * ── POR QUÉ EL MES A MES ES LO PRINCIPAL Y NO UN DETALLE (17-nov-2026) ───────────────────────
 *
 * La primera versión mostraba UN total del rango. Con el área Logística —₡1.000.000 de
 * presupuesto mensual cargado solo en julio, agosto y setiembre— y el rango enero-noviembre, eso
 * daba «₡3.000.000 de presupuesto contra ₡19.747.452 gastados, 658 %, SE PASÓ».
 *
 * El 658 % no era un exceso: era dividir el gasto de NUEVE meses entre el presupuesto de TRES.
 * Mes contra su propio mes se ve lo que de verdad pasó: se pasó en julio (300 %) y en agosto
 * (186 %), y SE CORRIGIÓ en setiembre (90 %). Eso es lo que un jefe puede usar, y era justamente
 * lo que el número grande tapaba. Por eso la tabla mensual es la pantalla, no un panel que se
 * abre.
 *
 * ── LO QUE HAY QUE EXPLICAR, PORQUE SI NO EL NÚMERO SE LEE MAL ───────────────────────────────
 *
 *   · SIN PRESUPUESTO NO HAY SEMÁFORO. Medido el 17-nov-2026: de 14 áreas, solo 2 tienen monto
 *     cargado. Para casi todo el mundo esta pantalla abre sin nada contra qué comparar, y decirlo
 *     es la diferencia entre «falta cargarlo» y «la pantalla no sirve».
 *   · EL TOTAL MIRA MENOS MESES QUE EL RANGO cuando el presupuesto no lo cubre entero. Se dice,
 *     y el gasto que queda afuera se informa aparte en vez de desaparecer.
 *   · UN MES A MEDIO CLASIFICAR CONSUME MENOS DEL QUE CONSUMIÓ. El aviso viene del servidor.
 */
import { Fragment, useEffect, useState } from "react";

import {
  Badge,
  Card,
  CardContent,
  EmptyState,
  ErrorState,
  Input,
  LoadingState,
  PageHeader,
  Select,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui";
import type { GastoMes, GastoPartidaDimension, MesDeMiArea, RangoDias } from "@/api/bancos";
import {
  RangoDeDias,
  rangoCompleto,
  SIN_RANGO_DE_DIAS,
} from "@/features/bancos/components/RangoDeDias";
import {
  useMiPresupuesto,
  useMiPresupuestoMeses,
  useMisPartidasDeArea,
  usePoliticaPresupuesto,
} from "@/features/bancos/hooks";
import {
  ETIQUETA_ESTADO_CORTA,
  TONO_ESTADO,
  textoDeLaPolitica,
} from "@/features/bancos/presupuestoTextos";
import { mensajeError } from "@/lib/apiError";
import { etiquetaPeriodo, formatMoneda, toNumber } from "@/lib/format";

/** El mes actual como `YYYY-MM`. */
function mesActual(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
}

/** Arranca en enero del año en curso: el seguimiento se mira sobre el año, no sobre un mes. */
function eneroDeEsteAnio(): string {
  return `${new Date().getFullYear()}-01`;
}

// Los rótulos de los estados vienen de `presupuestoTextos`, el mismo módulo que usa el control
// de Finanzas. Acá había una copia con los mismos valores: mientras dicen lo mismo nadie lo nota,
// pero en cuanto una cambia, el jefe de área y el gerente financiero leen la misma fila con dos
// palabras distintas y discuten sobre cuál es la buena.

/**
 * Una fila de mes. Es la unidad de seguimiento: cada mes contra SU presupuesto.
 *
 * Con la ventana de días puesta la fila se encoge a mes · gastado. El presupuesto se autoriza por
 * MES COMPLETO, así que medirlo contra seis días daría «en rango» siempre, y con un rango de días
 * largo diría «se pasó» sin que nadie se haya pasado: es el mismo error del «658 %» que se
 * corrigió acá, un numerador que cubre otra cosa que el denominador. La proyección al cierre del
 * mes se cae por lo mismo: no se proyecta a fin de mes una ventana que ya puede estar cerrada.
 */
function FilaMes({ m, conVentana }: { m: MesDeMiArea; conVentana: boolean }) {
  const sinPresupuesto = m.estado === "SIN_PRESUPUESTO";
  if (conVentana) {
    return (
      <TR className={m.en_curso ? "bg-surface-muted/40" : undefined}>
        <TD className="whitespace-nowrap font-medium">
          {etiquetaPeriodo(m.periodo)}
          {m.en_curso && <span className="ml-2 text-xs text-content-muted">en curso</span>}
          {m.a_medias && (
            <span
              className="ml-2 text-xs text-pendiente"
              title="Mes cargado pero sin clasificar del todo: el gasto que se ve está por debajo del real."
            >
              incompleto
            </span>
          )}
        </TD>
        <TD className="text-right tabular-nums">{formatMoneda(m.gasto, "CRC")}</TD>
      </TR>
    );
  }
  return (
    <TR className={m.en_curso ? "bg-surface-muted/40" : undefined}>
      <TD className="whitespace-nowrap font-medium">
        {etiquetaPeriodo(m.periodo)}
        {m.en_curso && <span className="ml-2 text-xs text-content-muted">en curso</span>}
        {/* «incompleto» y no «sin clasificar»: lo que el jefe necesita saber es qué le pasa al
            NÚMERO que está mirando, no qué le falta a Bancos. El mecanismo va en el aviso de
            arriba, que nombra estos mismos meses. Marca corta a propósito: el TD de la primitiva
            trae `whitespace-nowrap` y una etiqueta larga estira la tabla. */}
        {m.a_medias && (
          <span
            className="ml-2 text-xs text-pendiente"
            title="Mes cargado pero sin clasificar del todo: el gasto que se ve está por debajo del real."
          >
            incompleto
          </span>
        )}
      </TD>
      <TD className="text-right tabular-nums">
        {sinPresupuesto ? (
          <span className="text-content-muted">—</span>
        ) : (
          formatMoneda(m.presupuesto, "CRC")
        )}
      </TD>
      <TD className="text-right tabular-nums">{formatMoneda(m.gasto, "CRC")}</TD>
      <TD className="text-right tabular-nums">
        {sinPresupuesto ? (
          <span className="text-content-muted">—</span>
        ) : (
          <span className={Number(m.disponible) < 0 ? "text-negativo" : ""}>
            {formatMoneda(m.disponible, "CRC")}
          </span>
        )}
      </TD>
      <TD>
        <Badge tone={TONO_ESTADO[m.estado] ?? "neutral"}>
          {ETIQUETA_ESTADO_CORTA[m.estado] ?? m.estado}
          {!sinPresupuesto && m.consumido_pct ? ` · ${m.consumido_pct} %` : ""}
        </Badge>
      </TD>
      {/* La proyección solo existe en el mes en curso: avisa ANTES de pasarse, no después. */}
      <TD className="text-right tabular-nums">
        {m.proyectado ? (
          <span className="whitespace-nowrap">
            {formatMoneda(m.proyectado, "CRC")}
            {m.estado_proyectado && (
              <span className="ml-2">
                <Badge tone={TONO_ESTADO[m.estado_proyectado] ?? "neutral"}>
                  {ETIQUETA_ESTADO_CORTA[m.estado_proyectado] ?? m.estado_proyectado}
                </Badge>
              </span>
            )}
          </span>
        ) : (
          <span className="text-content-muted">—</span>
        )}
      </TD>
    </TR>
  );
}

/**
 * El mes a mes de UNA partida, dentro del desglose del área.
 *
 * Pedido del Director Financiero (18-nov-2026): «por si quiero ver cuánto entró o cuánto se gastó
 * por ejemplo del Fondo, cuánto entró solo del Fondo por mes sobre el rango seleccionado».
 *
 * NO HAY LLAMADA NUEVA: la serie de cada partida ya viene en la misma respuesta del desglose
 * (`meses`), que es el mismo dato con el que se calcula el mes pico de la fila.
 */
function MesesDeLaPartida({ meses }: { meses: GastoMes[] }) {
  if (meses.length === 0) {
    return (
      <p className="py-2 text-sm text-content-muted">
        Esta partida no registra gasto en ningún mes del rango.
      </p>
    );
  }
  const tope = Math.max(...meses.map((m) => toNumber(m.gasto)));
  return (
    <div className="py-2 pl-4">
      <table className="w-full max-w-md text-sm">
        <tbody>
          {meses.map((m) => (
            <tr key={m.periodo}>
              <td className="py-1 pr-4 whitespace-nowrap text-content-muted">
                {etiquetaPeriodo(m.periodo)}
              </td>
              {/* La barra da la forma de un vistazo; el número al lado dice cuánto. Las dos
                  cosas: una barra sola obliga a pasar el mouse por cada mes. */}
              <td className="w-full px-2">
                <div
                  className="h-2 rounded bg-accent/60"
                  style={{ width: `${tope > 0 ? Math.max(2, (toNumber(m.gasto) / tope) * 100) : 2}%` }}
                />
              </td>
              <td className="py-1 pl-2 text-right tabular-nums whitespace-nowrap">
                {formatMoneda(m.gasto, "CRC")}
              </td>
              <td className="py-1 pl-3 text-right tabular-nums text-content-muted">{m.movs}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** El desglose por partida del área: en qué se fue, y en qué mes. */
function DesgloseDelArea({
  departamentoId,
  desde,
  hasta,
  dias,
}: {
  departamentoId: string;
  desde: string;
  hasta: string;
  dias: RangoDias;
}) {
  // La ventana viaja también acá: sin esto el desglose sumaría los meses enteros debajo de una
  // tabla recortada. Sus columnas no cambian porque nunca tuvo presupuesto —partida, gastado,
  // movs, mes más alto—, así que el recorte le entra sin más.
  const q = useMisPartidasDeArea(desde, hasta, departamentoId, dias);
  const [abierta, setAbierta] = useState("");

  if (q.isPending) return <LoadingState label="Cargando el detalle" />;
  if (q.isError) return <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />;

  const filas: GastoPartidaDimension[] = q.data ?? [];
  if (filas.length === 0) {
    return <EmptyState message="Esta área no registra gasto en el período." />;
  }

  return (
    <TableContainer>
      <Table>
        <THead>
          <TR>
            <TH>Partida</TH>
            <TH className="text-right">Gastado</TH>
            <TH className="text-right">Movs.</TH>
            <TH>Mes más alto</TH>
          </TR>
        </THead>
        <TBody>
          {filas.map((p) => {
            const clave = p.clasificacion_id || p.clasificacion;
            const estaAbierta = abierta === clave;
            return (
              <Fragment key={clave}>
                <TR>
                  <TD>
                    <button
                      type="button"
                      onClick={() => setAbierta(estaAbierta ? "" : clave)}
                      className="flex items-start gap-1.5 text-left"
                    >
                      <span aria-hidden className="pt-0.5 text-accent">
                        {estaAbierta ? "▾" : "▸"}
                      </span>
                      <span>
                        <span className="font-medium text-accent hover:underline">
                          {p.clasificacion}
                        </span>
                        <span className="block text-xs text-content-muted">{p.concepto}</span>
                      </span>
                    </button>
                  </TD>
                  <TD className="text-right tabular-nums">{formatMoneda(p.gasto, "CRC")}</TD>
                  <TD className="text-right tabular-nums text-content-muted">{p.movs}</TD>
                  <TD className="text-sm">
                    {p.mes_pico ? (
                      etiquetaPeriodo(p.mes_pico)
                    ) : (
                      <span className="text-content-muted">—</span>
                    )}
                  </TD>
                </TR>
                {estaAbierta && (
                  <TR>
                    <TD colSpan={4} className="bg-surface-muted/40">
                      <MesesDeLaPartida meses={p.meses ?? []} />
                    </TD>
                  </TR>
                )}
              </Fragment>
            );
          })}
        </TBody>
      </Table>
    </TableContainer>
  );
}

export function MiPresupuestoPage() {
  const [desde, setDesde] = useState(eneroDeEsteAnio());
  const [hasta, setHasta] = useState(mesActual());
  const [dias, setDias] = useState(SIN_RANGO_DE_DIAS);
  const conVentana = rangoCompleto(dias);
  const [area, setArea] = useState("");

  const q = useMiPresupuesto(desde, hasta);
  const politica = usePoliticaPresupuesto();
  const areas = q.data?.areas ?? [];

  // Con UNA sola área no hay nada que elegir: se abre directo en la suya, que es el caso de casi
  // todos. El selector aparece solo cuando de verdad hay más de una.
  useEffect(() => {
    if (areas.length > 0 && !areas.some((a) => a.departamento_id === area)) {
      setArea(areas[0]!.departamento_id);
    }
  }, [areas, area]);

  const mensual = useMiPresupuestoMeses(desde, hasta, area, dias);
  const m = mensual.data;

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Mi presupuesto"
        description="Ejecución mensual del presupuesto de su área."
      />

      {/* EL CRITERIO, visible también para el área. Antes el umbral era un campo que solo existía
          en la pantalla de Finanzas: el jefe de área veía un color sin saber desde qué porcentaje
          se encendía, y no tenía forma de discutirlo. */}
      {politica.data && (
        <p className="text-sm text-content-muted">
          {textoDeLaPolitica(
            politica.data.umbral_aviso,
            politica.data.umbral_critico,
            politica.data.por_defecto,
          )}{" "}
          Superar un umbral genera un aviso; no bloquea aprobaciones ni pagos.
        </p>
      )}

      <Card>
        <CardContent className="flex flex-wrap items-end gap-x-6 gap-y-3 pt-5">
          <Input label="Desde" type="month" value={desde} onChange={(e) => setDesde(e.target.value)} />
          <Input label="Hasta" type="month" value={hasta} onChange={(e) => setHasta(e.target.value)} />
          <RangoDeDias valor={dias} onChange={setDias} />
          {areas.length > 1 && (
            <Select
              label="Área"
              value={area}
              onChange={(e) => setArea(e.target.value)}
              options={areas.map((a) => ({
                value: a.departamento_id,
                label: a.rol === "SUPLENTE" ? `${a.departamento} (suplente)` : a.departamento,
              }))}
              className="min-w-48"
            />
          )}
        </CardContent>
      </Card>

      {q.isPending && <LoadingState label="Cargando el presupuesto del área" />}
      {q.isError && <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />}

      {/* Con una sola área se dice cuál es, porque el selector no está para decirlo. */}
      {q.data && areas.length === 1 && (
        <Card>
          <CardContent className="py-4 text-sm">
            <span className="text-content-muted">Tenés a cargo: </span>
            <b>{areas[0]!.departamento}</b>
            {areas[0]!.rol === "SUPLENTE" && (
              <span className="text-content-muted"> (suplente)</span>
            )}
          </CardContent>
        </Card>
      )}

      {q.data?.aviso && (
        <p className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-4 py-3 text-sm">
          {q.data.aviso}
        </p>
      )}

      {mensual.isPending && area !== "" && <LoadingState label="Cargando el mes a mes" />}
      {mensual.isError && (
        <ErrorState message={mensajeError(mensual.error)} onRetry={() => void mensual.refetch()} />
      )}

      {m && (
        <>
          {/* EL TOTAL COMPARABLE, con su cobertura dicha en la misma línea. */}
          <Card>
            <CardContent className="pt-5">
              {m.ventana ? (
                // Con la ventana puesta el total es LO QUE SE GASTÓ en esos días, y nada más: no
                // hay meses «con presupuesto» ni «sin presupuesto» porque no se consultó ninguno.
                <p className="text-sm">
                  <span className="text-content-muted">
                    Gastado del {m.ventana.desde} al {m.ventana.hasta} de cada mes:{" "}
                  </span>
                  <b className="tabular-nums">{formatMoneda(m.total, "CRC")}</b>
                  <span className="text-content-muted"> en {m.meses.length} mes(es) del rango</span>
                </p>
              ) : m.meses_comparables === 0 ? (
                <p className="text-sm">
                  <span className="text-content-muted">Gastado en el período: </span>
                  <b className="tabular-nums">{formatMoneda(m.gasto_sin_presupuesto, "CRC")}</b>
                  <span className="text-content-muted"> · sin presupuesto cargado</span>
                </p>
              ) : (
                <div className="flex flex-wrap items-baseline gap-x-6 gap-y-2 text-sm">
                  <span>
                    <span className="text-content-muted">
                      En los {m.meses_comparables} mes(es) con presupuesto:{" "}
                    </span>
                    <b className="tabular-nums">{formatMoneda(m.gasto_comparable, "CRC")}</b>
                    <span className="text-content-muted">
                      {" "}
                      de {formatMoneda(m.presupuesto_comparable, "CRC")}
                    </span>
                  </span>
                  <Badge tone={TONO_ESTADO[m.estado] ?? "neutral"}>
                    {ETIQUETA_ESTADO_CORTA[m.estado] ?? m.estado}
                    {m.consumido_pct ? ` · ${m.consumido_pct} %` : ""}
                  </Badge>
                  {m.meses_sin_presupuesto > 0 && (
                    <span className="text-content-muted">
                      Otros {m.meses_sin_presupuesto} mes(es) sin presupuesto:{" "}
                      {formatMoneda(m.gasto_sin_presupuesto, "CRC")}
                    </span>
                  )}
                </div>
              )}
            </CardContent>
          </Card>

          {m.aviso && (
            <p className="rounded-lg border border-border bg-surface-muted px-4 py-3 text-sm">
              {m.aviso}
            </p>
          )}

          {/* EN TONO DE PENDIENTE, y el de cobertura en gris: son dos clases de aviso. El de
              arriba explica qué mira el total —una decisión tomada—; este dice que el número está
              incompleto, que es trabajo de alguien. Pintarlos igual los haría leer igual. */}
          {m.aviso_clasificacion && (
            <p className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-4 py-3 text-sm">
              {m.aviso_clasificacion}
            </p>
          )}

          {/* LA TABLA MES A MES: la unidad de seguimiento. */}
          <Card>
            <CardContent className="pt-5">
              {m.meses.length === 0 ? (
                <EmptyState message="El rango elegido no tiene meses." />
              ) : (
                <TableContainer>
                  <Table>
                    <THead>
                      <TR>
                        <TH>Mes</TH>
                        {!conVentana && <TH className="text-right">Presupuesto</TH>}
                        <TH className="text-right">Gastado</TH>
                        {!conVentana && <TH className="text-right">Disponible</TH>}
                        {!conVentana && <TH>Estado</TH>}
                        {!conVentana && (
                          <TH className="text-right whitespace-nowrap">Al cierre del mes</TH>
                        )}
                      </TR>
                    </THead>
                    <TBody>
                      {m.meses.map((mes) => (
                        <Fragment key={mes.periodo}>
                          <FilaMes m={mes} conVentana={conVentana} />
                        </Fragment>
                      ))}
                    </TBody>
                  </Table>
                </TableContainer>
              )}
            </CardContent>
          </Card>

          {/* EN QUÉ SE FUE: el desglose por partida, debajo del seguimiento. */}
          <Card>
            <CardContent className="pt-5">
              <p className="mb-3 text-sm font-medium">En qué se fue</p>
              <DesgloseDelArea departamentoId={area} desde={desde} hasta={hasta} dias={dias} />
            </CardContent>
          </Card>
        </>
      )}
    </div>
  );
}
