/**
 * «Mi ingreso»: cuánto entró por mis partidas de cobro, sin entrar a Bancos (mig 0125).
 *
 * EL PEDIDO (Director Financiero, 16-nov-2026): «en algunos casos aplica solo para gastos, pero en
 * otras ingresos también… el tema de los accesos no va tan ligado al perfil sino al usuario».
 *
 * ── PANTALLA APARTE DE «MI PRESUPUESTO», NO UNA PESTAÑA ──────────────────────────────────────
 *
 * El gasto se mide por ÁREA (`departamento_validador`) y el ingreso por PARTIDA
 * (`usuario_clasificacion_consulta`): dos ejes y dos listas de alcance distintas. En una sola
 * pantalla convivirían «tenés a cargo: Mercadeo» y «tus partidas: Datáfonos», que no se leen
 * igual. Y los permisos son dos justamente para poder dar uno sin el otro.
 *
 * ── EL MES A MES ES LA PANTALLA (17-nov-2026) ────────────────────────────────────────────────
 *
 * Misma corrección que en la mitad de gasto: un total del rango no se puede comparar contra una
 * meta que no cubre el rango, y además esconde el ritmo. Con siete partidas y once meses, «₡133,9
 * M» no dice nada; el mes a mes muestra si el cobro viene subiendo o cayéndose.
 *
 * ── POSITIVO ES BUENO, AL REVÉS DEL GASTO ────────────────────────────────────────────────────
 *
 * Pasarse de la meta es lo que se busca. La diferencia a favor va en verde y la que falta en
 * rojo: exactamente al revés de «Mi presupuesto».
 *
 * ── SIN META NO HAY SEMÁFORO ─────────────────────────────────────────────────────────────────
 *
 * Medido el 17-nov-2026: CERO líneas de meta de ingreso cargadas. Para todo el mundo esta
 * pantalla abre hoy sin nada contra qué comparar, y decirlo es la diferencia entre «falta
 * cargarlo» y «la pantalla no sirve».
 */
import { Fragment, useState } from "react";

import {
  Badge,
  Card,
  CardContent,
  EmptyState,
  ErrorState,
  Input,
  LoadingState,
  PageHeader,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui";
import type { FilaIngreso, MesDeMiIngreso, PuntoPartida } from "@/api/bancos";
import {
  RangoDeDias,
  rangoCompleto,
  SIN_RANGO_DE_DIAS,
} from "@/features/bancos/components/RangoDeDias";
import { useMiIngreso, useMiIngresoMeses, useMiSerieDeIngreso } from "@/features/bancos/hooks";
import { mensajeError } from "@/lib/apiError";
import { etiquetaPeriodo, formatMoneda, toNumber } from "@/lib/format";

/** El mes actual como `YYYY-MM`. */
function mesActual(): string {
  const d = new Date();
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
}

/** Arranca en enero del año en curso: el seguimiento se mira sobre el año. */
function eneroDeEsteAnio(): string {
  return `${new Date().getFullYear()}-01`;
}

const TONO_ESTADO: Record<string, "positivo" | "pendiente" | "negativo" | "neutral"> = {
  CUMPLIDO: "positivo",
  EN_CAMINO: "pendiente",
  CORTO: "negativo",
  SIN_META: "neutral",
};

const ETIQUETA_ESTADO: Record<string, string> = {
  CUMPLIDO: "cumplida",
  EN_CAMINO: "en camino",
  CORTO: "por debajo",
  SIN_META: "sin meta",
};

/**
 * Una fila de mes: lo que entró contra la meta de ESE mes.
 *
 * Con la ventana de días puesta la fila se encoge a mes · ingresó · movs. La meta se declara por
 * MES COMPLETO, así que medirla contra seis días daría «no llegó» todos los meses: el mismo error
 * del «658 %» que ya se corrigió acá, un numerador que cubre otra cosa que el denominador. Lo
 * mismo con «al cierre del mes»: proyectar a fin de mes una ventana que puede estar cerrada no
 * significa nada.
 */
function FilaMes({ m, conVentana }: { m: MesDeMiIngreso; conVentana: boolean }) {
  const sinMeta = m.estado === "SIN_META";
  if (conVentana) {
    return (
      <TR className={m.en_curso ? "bg-surface-muted/40" : undefined}>
        <TD className="whitespace-nowrap font-medium">
          {etiquetaPeriodo(m.periodo)}
          {m.en_curso && <span className="ml-2 text-xs text-content-muted">en curso</span>}
          {m.a_medias && (
            <span
              className="ml-2 text-xs text-pendiente"
              title="Mes cargado pero sin clasificar del todo: lo que entró está por debajo de lo real."
            >
              incompleto
            </span>
          )}
        </TD>
        <TD className="text-right tabular-nums">{formatMoneda(m.real, "CRC")}</TD>
        <TD className="text-right tabular-nums text-content-muted">{m.movs}</TD>
      </TR>
    );
  }
  return (
    <TR className={m.en_curso ? "bg-surface-muted/40" : undefined}>
      <TD className="whitespace-nowrap font-medium">
        {etiquetaPeriodo(m.periodo)}
        {m.en_curso && <span className="ml-2 text-xs text-content-muted">en curso</span>}
        {/* Misma marca que en «Mi presupuesto»: dice qué le pasa al número, no qué le falta a
            Bancos. El mecanismo va en el aviso de arriba. */}
        {m.a_medias && (
          <span
            className="ml-2 text-xs text-pendiente"
            title="Mes cargado pero sin clasificar del todo: lo que entró está por debajo de lo real."
          >
            incompleto
          </span>
        )}
      </TD>
      <TD className="text-right tabular-nums">
        {sinMeta ? <span className="text-content-muted">—</span> : formatMoneda(m.meta, "CRC")}
      </TD>
      <TD className="text-right tabular-nums">{formatMoneda(m.real, "CRC")}</TD>
      <TD className="text-right tabular-nums">
        {sinMeta ? (
          <span className="text-content-muted">—</span>
        ) : (
          // POSITIVO ES BUENO: superar la meta va en verde, quedarse corto en rojo.
          <span className={Number(m.diferencia) < 0 ? "text-negativo" : "text-positivo"}>
            {Number(m.diferencia) > 0 ? "+" : ""}
            {formatMoneda(m.diferencia, "CRC")}
          </span>
        )}
      </TD>
      <TD className="text-right tabular-nums text-content-muted">{m.movs}</TD>
      <TD>
        <Badge tone={TONO_ESTADO[m.estado] ?? "neutral"}>
          {ETIQUETA_ESTADO[m.estado] ?? m.estado}
          {!sinMeta && m.cumplido_pct ? ` · ${m.cumplido_pct} %` : ""}
        </Badge>
      </TD>
      <TD className="text-right tabular-nums">
        {m.proyectado ? (
          <span className="whitespace-nowrap">
            {formatMoneda(m.proyectado, "CRC")}
            {m.estado_proyectado && (
              <span className="ml-2">
                <Badge tone={TONO_ESTADO[m.estado_proyectado] ?? "neutral"}>
                  {ETIQUETA_ESTADO[m.estado_proyectado] ?? m.estado_proyectado}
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
 * El mes a mes de UNA partida, dentro de «Por dónde entró».
 *
 * Pedido del Director Financiero (18-nov-2026): «por si quiero ver cuánto entró… por ejemplo del
 * Fondo, cuánto entró solo del Fondo por mes sobre el rango seleccionado».
 *
 * La serie se pide UNA VEZ para todas las partidas y se reparte acá: quien tiene este permiso
 * maneja dos o tres canales de cobro, y una llamada por partida convertiría abrir cada fila en un
 * viaje nuevo.
 */
function MesesDeLaPartida({ serie }: { serie: PuntoPartida[] }) {
  if (serie.length === 0) {
    return (
      <p className="py-2 text-sm text-content-muted">
        Esta partida no registra ingreso en ningún mes del rango.
      </p>
    );
  }
  const tope = Math.max(...serie.map((p) => toNumber(p.monto)));
  return (
    <div className="py-2 pl-4">
      <table className="w-full max-w-md text-sm">
        <tbody>
          {serie.map((p) => (
            <tr key={p.periodo}>
              <td className="py-1 pr-4 whitespace-nowrap text-content-muted">
                {etiquetaPeriodo(p.periodo)}
              </td>
              {/* La barra da la forma de un vistazo; el número al lado dice cuánto. */}
              <td className="w-full px-2">
                <div
                  className="h-2 rounded bg-positivo/60"
                  style={{ width: `${tope > 0 ? Math.max(2, (toNumber(p.monto) / tope) * 100) : 2}%` }}
                />
              </td>
              <td className="py-1 pl-2 text-right tabular-nums whitespace-nowrap">
                {formatMoneda(p.monto, "CRC")}
              </td>
              <td className="py-1 pl-3 text-right tabular-nums text-content-muted">{p.movs}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Una fila de partida: cuánto aportó cada canal de cobro en todo el rango. Se abre a su mes a mes. */
function FilaPartida({
  f,
  abierta,
  onAlternar,
  serie,
  cargando,
}: {
  f: FilaIngreso;
  abierta: boolean;
  onAlternar: () => void;
  serie: PuntoPartida[];
  cargando: boolean;
}) {
  const sinMeta = f.estado === "SIN_META";
  return (
    <Fragment>
      <TR>
        <TD>
          <button
            type="button"
            onClick={onAlternar}
            className="flex items-center gap-1.5 font-medium text-accent hover:underline"
          >
            <span aria-hidden>{abierta ? "▾" : "▸"}</span>
            {f.clasificacion}
          </button>
        </TD>
        <TD className="text-right tabular-nums">
          {sinMeta ? <span className="text-content-muted">—</span> : formatMoneda(f.meta, "CRC")}
        </TD>
        <TD className="text-right tabular-nums">{formatMoneda(f.real, "CRC")}</TD>
        <TD className="text-right tabular-nums text-content-muted">{f.movs}</TD>
        <TD>
          <Badge tone={TONO_ESTADO[f.estado] ?? "neutral"}>
            {ETIQUETA_ESTADO[f.estado] ?? f.estado}
            {!sinMeta && f.cumplido_pct ? ` · ${f.cumplido_pct} %` : ""}
          </Badge>
        </TD>
      </TR>
      {abierta && (
        <TR>
          <TD colSpan={5} className="bg-surface-muted/40">
            {cargando ? (
              <LoadingState label="Cargando el mes a mes" />
            ) : (
              <MesesDeLaPartida serie={serie} />
            )}
          </TD>
        </TR>
      )}
    </Fragment>
  );
}

export function MiIngresoPage() {
  const [desde, setDesde] = useState(eneroDeEsteAnio());
  const [hasta, setHasta] = useState(mesActual());
  const [dias, setDias] = useState(SIN_RANGO_DE_DIAS);
  const conVentana = rangoCompleto(dias);

  // Una partida abierta a la vez en «Por dónde entró».
  const [abierta, setAbierta] = useState("");

  const q = useMiIngreso(desde, hasta);
  const mensual = useMiIngresoMeses(desde, hasta, dias);
  // La serie por partida se pide SOLO cuando alguien abre una fila, y una sola vez para todas:
  // reusa el cálculo de Análisis, que trae las 131 partidas de la empresa para recortar a las
  // propias, y no vale ese viaje para quien solo mira los totales.
  //
  // CON LA VENTANA PUESTA SE PIDE SIEMPRE, porque pasa a ser la fuente de «Por dónde entró»: el
  // otro endpoint (`useMiIngreso`) devuelve los meses completos, y dejarlo ahí pondría el total
  // del rango entero debajo de una tabla recortada a seis días. Dos números del mismo dinero en la
  // misma pantalla, sin nada que diga cuál es cuál.
  const serieQ = useMiSerieDeIngreso(desde, hasta, abierta !== "" || conVentana, dias);
  const mi = q.data;
  const m = mensual.data;

  // «Por dónde entró» con la ventana puesta: cada partida con lo que entró EN LA VENTANA, sacado
  // de la serie, que es la que trae el recorte. Sin meta ni estado, por lo mismo que la tabla.
  const porPartidaEnVentana = (serieQ.data?.partidas ?? [])
    .map((p) => ({
      id: p.clasificacion_id,
      nombre: p.clasificacion,
      total: p.total,
      movs: p.serie.reduce((suma, punto) => suma + punto.movs, 0),
    }))
    .filter((p) => toNumber(p.total) !== 0);

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Mi ingreso"
        description="Ingreso mensual de sus partidas, contra la meta declarada."
      />

      <Card>
        <CardContent className="flex flex-wrap items-end gap-x-6 gap-y-3 pt-5">
          <Input label="Desde" type="month" value={desde} onChange={(e) => setDesde(e.target.value)} />
          <Input label="Hasta" type="month" value={hasta} onChange={(e) => setHasta(e.target.value)} />
          <RangoDeDias valor={dias} onChange={setDias} />
        </CardContent>
      </Card>

      {q.isPending && <LoadingState label="Cargando tu ingreso" />}
      {q.isError && <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />}

      {mi && (
        <>
          {/* Las partidas a cargo van ARRIBA y siempre: «mi partida no aparece» y «mi partida no
              cobró» son dos cosas distintas, y sin esta línea no se pueden distinguir. */}
          <Card>
            <CardContent className="py-4 text-sm">
              <span className="text-content-muted">Tus partidas: </span>
              {mi.partidas.map((p, i) => (
                <span key={p.clasificacion_id}>
                  {i > 0 && ", "}
                  <b>{p.clasificacion}</b>
                </span>
              ))}
            </CardContent>
          </Card>

          {m && (
            <>
              {/* El total COMPARABLE, con su cobertura en la misma línea. */}
              <Card>
                <CardContent className="pt-5">
                  {m.ventana ? (
                    // Con la ventana puesta el total es LO QUE ENTRÓ en esos días, y nada más: no
                    // hay meses «con meta» ni «sin meta» porque no se consultó ninguna meta.
                    <p className="text-sm">
                      <span className="text-content-muted">
                        Entró del {m.ventana.desde} al {m.ventana.hasta} de cada mes:{" "}
                      </span>
                      <b className="tabular-nums">{formatMoneda(m.total, "CRC")}</b>
                      <span className="text-content-muted">
                        {" "}
                        en {m.meses.length} mes(es) del rango
                      </span>
                    </p>
                  ) : m.meses_comparables === 0 ? (
                    <p className="text-sm">
                      <span className="text-content-muted">Entró en el período: </span>
                      <b className="tabular-nums">{formatMoneda(m.real_sin_meta, "CRC")}</b>
                      <span className="text-content-muted"> · sin meta declarada</span>
                    </p>
                  ) : (
                    <div className="flex flex-wrap items-baseline gap-x-6 gap-y-2 text-sm">
                      <span>
                        <span className="text-content-muted">
                          En los {m.meses_comparables} mes(es) con meta:{" "}
                        </span>
                        <b className="tabular-nums">{formatMoneda(m.real_comparable, "CRC")}</b>
                        <span className="text-content-muted">
                          {" "}
                          de {formatMoneda(m.meta_comparable, "CRC")}
                        </span>
                      </span>
                      <Badge tone={TONO_ESTADO[m.estado] ?? "neutral"}>
                        {ETIQUETA_ESTADO[m.estado] ?? m.estado}
                        {m.cumplido_pct ? ` · ${m.cumplido_pct} %` : ""}
                      </Badge>
                      {m.meses_sin_meta > 0 && (
                        <span className="text-content-muted">
                          Otros {m.meses_sin_meta} mes(es) sin meta:{" "}
                          {formatMoneda(m.real_sin_meta, "CRC")}
                        </span>
                      )}
                    </div>
                  )}
                </CardContent>
              </Card>

              {m.aviso && (
                <p className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-4 py-3 text-sm">
                  {m.aviso}
                </p>
              )}

              {/* Aparte del de cobertura: uno dice qué mira el total, este que falta dato. */}
              {m.aviso_clasificacion && (
                <p className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-4 py-3 text-sm">
                  {m.aviso_clasificacion}
                </p>
              )}

              {/* LA TABLA MES A MES: la unidad de seguimiento. */}
              <Card>
                <CardContent className="pt-5">
                  <TableContainer>
                    <Table>
                      <THead>
                        <TR>
                          <TH>Mes</TH>
                          {!conVentana && <TH className="text-right">Meta</TH>}
                          <TH className="text-right">Ingresó</TH>
                          {!conVentana && <TH className="text-right">Diferencia</TH>}
                          <TH className="text-right">Movs.</TH>
                          {!conVentana && <TH>Estado</TH>}
                          {!conVentana && (
                            <TH className="text-right whitespace-nowrap">Al cierre del mes</TH>
                          )}
                        </TR>
                      </THead>
                      <TBody>
                        {m.meses.map((mes) => (
                          <FilaMes key={mes.periodo} m={mes} conVentana={conVentana} />
                        ))}
                      </TBody>
                    </Table>
                  </TableContainer>
                </CardContent>
              </Card>
            </>
          )}

          {/* POR DÓNDE ENTRÓ: cada canal de cobro en todo el rango. */}
          <Card>
            <CardContent className="pt-5">
              <p className="mb-3 text-sm font-medium">Por dónde entró</p>
              {conVentana ? (
                // Armado desde la SERIE, que es la consulta recortada. El otro endpoint sigue
                // trayendo los meses enteros y acá pondría un total que no cuadra con la tabla de
                // arriba. Sin meta ni estado, por lo mismo: no se consultó ninguna.
                serieQ.isPending ? (
                  <LoadingState label="Cargando el detalle" />
                ) : porPartidaEnVentana.length === 0 ? (
                  <EmptyState
                    message={`Tus partidas no registran ingreso del ${dias.desde} al ${dias.hasta} de ningún mes del rango.`}
                  />
                ) : (
                  <TableContainer>
                    <Table>
                      <THead>
                        <TR>
                          <TH>Partida</TH>
                          <TH className="text-right">Ingresó</TH>
                          <TH className="text-right">Movs.</TH>
                        </TR>
                      </THead>
                      <TBody>
                        {porPartidaEnVentana.map((p) => (
                          <TR key={p.id}>
                            <TD className="font-medium">{p.nombre}</TD>
                            <TD className="text-right tabular-nums">
                              {formatMoneda(p.total, "CRC")}
                            </TD>
                            <TD className="text-right tabular-nums text-content-muted">{p.movs}</TD>
                          </TR>
                        ))}
                      </TBody>
                    </Table>
                  </TableContainer>
                )
              ) : mi.lineas.length === 0 ? (
                <EmptyState message="Tus partidas no registran ingreso en este período." />
              ) : (
                <TableContainer>
                  <Table>
                    <THead>
                      <TR>
                        <TH>Partida</TH>
                        <TH className="text-right">Meta</TH>
                        <TH className="text-right">Ingresó</TH>
                        <TH className="text-right">Movs.</TH>
                        <TH>Estado</TH>
                      </TR>
                    </THead>
                    <TBody>
                      {mi.lineas.map((f) => (
                        <FilaPartida
                          key={f.clasificacion_id}
                          f={f}
                          abierta={abierta === f.clasificacion_id}
                          onAlternar={() =>
                            setAbierta(abierta === f.clasificacion_id ? "" : f.clasificacion_id)
                          }
                          cargando={serieQ.isPending}
                          serie={
                            serieQ.data?.partidas.find(
                              (p) => p.clasificacion_id === f.clasificacion_id,
                            )?.serie ?? []
                          }
                        />
                      ))}
                    </TBody>
                  </Table>
                </TableContainer>
              )}
              {!conVentana && mi.lineas.length > 1 && (
                <p className="mt-3 text-right text-sm">
                  <span className="text-content-muted">Total de tus partidas: </span>
                  <b className="tabular-nums">{formatMoneda(mi.real_total, "CRC")}</b>
                </p>
              )}
            </CardContent>
          </Card>
        </>
      )}
    </div>
  );
}
