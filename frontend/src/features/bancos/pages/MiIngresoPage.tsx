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
import { useState } from "react";

import {
  Badge,
  Card,
  CardContent,
  ErrorState,
  Input,
  LoadingState,
  PageHeader,
} from "@/components/ui";
import type { MesDeMiIngreso } from "@/api/bancos";
import {
  RangoDeDias,
  rangoCompleto,
  SIN_RANGO_DE_DIAS,
} from "@/features/bancos/components/RangoDeDias";
import { useMiIngreso, useMiIngresoMeses, useMiSerieDeIngreso } from "@/features/bancos/hooks";
import { MatrizMesAMes } from "@/features/bancos/components/MatrizMesAMes";
import { filasDeMiIngreso } from "@/features/bancos/matrizMesAMes";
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
 * La proyección del mes en curso, DEBAJO de la tabla y ya no en una columna (16-dic-2026).
 *
 * Mismo arreglo que en «Mi presupuesto»: la columna costaba 145 px para traer un dato en doce
 * filas —solo el mes en curso se proyecta— y era la mitad del desborde de esta tabla, que tiene
 * siete columnas. Dicho en una línea ocupa cero ancho y se lee sin cruzar la fila.
 */
function ProyeccionDelMes({ meses }: { meses: MesDeMiIngreso[] }) {
  const p = meses.find((x) => x.proyectado);
  if (!p) return null;
  return (
    <div className="mt-3 flex flex-wrap items-center gap-x-2 gap-y-1 text-sm">
      <span className="text-content-muted">
        Al ritmo de hoy, {etiquetaPeriodo(p.periodo)} cierra en
      </span>
      <b className="tabular-nums">{formatMoneda(p.proyectado, "CRC")}</b>
      {p.estado_proyectado && (
        <Badge tone={TONO_ESTADO[p.estado_proyectado] ?? "neutral"}>
          {ETIQUETA_ESTADO[p.estado_proyectado] ?? p.estado_proyectado}
        </Badge>
      )}
    </div>
  );
}

export function MiIngresoPage() {
  const [desde, setDesde] = useState(eneroDeEsteAnio());
  const [hasta, setHasta] = useState(mesActual());
  const [dias, setDias] = useState(SIN_RANGO_DE_DIAS);
  const conVentana = rangoCompleto(dias);

  const q = useMiIngreso(desde, hasta);
  const mensual = useMiIngresoMeses(desde, hasta, dias);
  // AHORA SE PIDE SIEMPRE (16-dic-2026). La serie por partida se pedía solo al abrir una fila
  // —reusa el cálculo de Análisis, que trae las 131 partidas de la empresa para recortar a las
  // propias, y no valía ese viaje para quien solo mira los totales—. Desde que el mes a mes es
  // una matriz de partidas × meses, esa serie ES la tabla: sin ella la pantalla principal queda
  // vacía esperando un clic que nadie sabe que tiene que dar.
  //
  // Con la ventana puesta ya se pedía siempre, porque pasa a ser la fuente de «Por dónde entró»:
  // el otro endpoint (`useMiIngreso`) devuelve los meses completos, y dejarlo ahí pondría el
  // total del rango entero debajo de una tabla recortada a seis días.
  const serieQ = useMiSerieDeIngreso(desde, hasta, true, dias);
  const mi = q.data;
  const m = mensual.data;

  // Las filas de la matriz: una por partida, y la meta al pie. La serie y el mes a mes salen de
  // dos endpoints distintos; la matriz los pone en la misma tabla, así que si alguna vez dejaran
  // de cuadrar se vería acá en vez de quedar escondido en dos pantallas separadas.
  // LA META POR PARTIDA ERA UNA COLUMNA DE «POR DÓNDE ENTRÓ», que se quitó el 17-dic por repetir
  // lo que dice la matriz. Esto no lo repetía: la fila «Meta» del pie es la del conjunto, y esta
  // dice cuál canal de cobro es el que va atrás. Viene del otro endpoint, que es el que consulta
  // el presupuesto de ingreso.
  const metasPorPartida = new Map(
    (mi?.lineas ?? [])
      .filter((x) => x.meta && toNumber(x.meta) !== 0)
      .map((x) => [x.clasificacion_id, x.meta] as const),
  );
  const filasDeLaMatriz = filasDeMiIngreso(
    m?.meses ?? [],
    serieQ.data?.partidas ?? [],
    conVentana,
    metasPorPartida,
  );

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

      {q.isPending && <LoadingState label="Cargando su ingreso" />}
      {q.isError && <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />}

      {mi && (
        <>
          {/* Las partidas a cargo van ARRIBA y siempre: «mi partida no aparece» y «mi partida no
              cobró» son dos cosas distintas, y sin esta línea no se pueden distinguir. */}
          <Card>
            <CardContent className="py-4 text-sm">
              <span className="text-content-muted">Sus partidas: </span>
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


              {/*
                EL MES A MES, CON LOS MESES EN COLUMNAS (16-dic-2026). Pedido del usuario: «lo de
                presupuesto e ingreso quedó igual, no cambió la matriz a lo solicitado».

                Eran doce filas verticales con una partida de ₡7 279 ocupando el mismo renglón
                que una de ₡250 M, y diez de los doce meses en ₡0,00. La unidad de seguimiento no
                cambió —cada mes sigue midiéndose contra SU meta—: lo que cambió es que el año
                entra en una línea y cada partida tiene la suya.
              */}
              <Card>
                <CardContent className="pt-5">
                  <p className="mb-3 text-sm font-medium">El año, mes a mes</p>
                  <MatrizMesAMes
                    meses={m.meses.map((x) => ({
                      periodo: x.periodo,
                      enCurso: x.en_curso,
                      aMedias: x.a_medias,
                    }))}
                    filas={filasDeLaMatriz}
                    etiquetaPrimeraColumna="Partida"
                    sinDato="Sin ingreso"
                    totalDelDetalle={{
                      etiqueta: "Ingresó",
                      sub: "la suma de las partidas de arriba",
                    }}
                    nota="La meta y la diferencia son del conjunto de sus partidas, no de cada una."
                  />
                  {!conVentana && <ProyeccionDelMes meses={m.meses} />}
                </CardContent>
              </Card>
            </>
          )}

        </>
      )}
    </div>
  );
}
