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
import { useEffect, useState } from "react";
import { ArbolDeMisAreas } from "@/features/bancos/components/ArbolDeMisAreas";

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
} from "@/components/ui";
import type { MesDeMiArea } from "@/api/bancos";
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
import { MatrizMesAMes } from "@/features/bancos/components/MatrizMesAMes";
import { filasDeMiPresupuesto } from "@/features/bancos/matrizMesAMes";
import { mensajeError } from "@/lib/apiError";
import { etiquetaPeriodo, formatMoneda } from "@/lib/format";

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
 * La proyección del mes en curso, DEBAJO de la tabla y ya no en una columna (16-dic-2026).
 *
 * «Al cierre del mes» era la columna que peor pagaba su ancho: 145 px para doce celdas de las que
 * once dicen «—», porque solo el mes en curso se proyecta. Sacarla es la mitad del desborde de
 * esta tabla, y el dato no se pierde: dicho en una línea —«al ritmo de hoy, diciembre cierra
 * en…»— ocupa cero ancho de columna y además se lee sin cruzar la fila con el dedo.
 *
 * Se lee siempre, en cualquier ventana. Antes, en una de 1024, vivía detrás de la barra de
 * arrastre: el aviso que sirve para no pasarse era justo el que no se veía.
 */
function ProyeccionDelMes({ meses }: { meses: MesDeMiArea[] }) {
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
          {ETIQUETA_ESTADO_CORTA[p.estado_proyectado] ?? p.estado_proyectado}
        </Badge>
      )}
    </div>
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

  // LA MISMA CONSULTA QUE EL ÁRBOL DE ARRIBA, no una nueva: TanStack Query la comparte por
  // clave, así que pedirla acá no cuesta una segunda vuelta al servidor. Verificado contra el
  // sistema el 16-dic-2026: las partidas suman, mes por mes, exactamente lo que el mes a mes
  // dice que gastó el área.
  const partidasQ = useMisPartidasDeArea(desde, hasta, area, dias);
  const filasDeLaMatriz = filasDeMiPresupuesto(m?.meses ?? [], partidasQ.data ?? [], conVentana);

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
            <span className="text-content-muted">Tiene a cargo: </span>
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

          {/*
            EL ÁRBOL VA PRIMERO (16-dic-2026). Pedido del usuario señalando el Cuadre de Bancos:
            «en este formato es que quiero que las personas que tienen presupuesto o ingresos
            puedan verlo, se ve más limpio y ordenado».

            Antes la pantalla abría con la tabla de los doce meses —casi siempre llena de ceros—
            y el desglose por partida quedaba dos pantallas abajo. El árbol muestra las áreas
            juntas (hasta hoy había que elegir UNA en el desplegable) y se baja a las partidas
            solo donde interesa. La tabla mensual no se quitó: sigue debajo, con su razón intacta.
          */}
          {(q.data?.filas?.length ?? 0) > 0 && (
            <Card>
              <CardContent className="pt-5">
                <p className="mb-1 text-sm font-medium">
                  {(q.data?.filas?.length ?? 0) === 1 ? "Mi área" : "Mis áreas"}
                </p>
                <p className="mb-3 text-xs text-content-muted">
                  Abra un área para ver en qué se fue. El rango es el de arriba.
                </p>
                <ArbolDeMisAreas
                  filas={q.data?.filas ?? []}
                  desde={desde}
                  hasta={hasta}
                  dia={conVentana ? dias : undefined}
                />
              </CardContent>
            </Card>
          )}

          {/*
            EL MES A MES, CON LOS MESES EN COLUMNAS (16-dic-2026). Pedido del usuario: «lo de
            presupuesto e ingreso quedó igual, no cambió la matriz a lo solicitado».

            Eran doce filas verticales de las que diez decían ₡0,00 —medido en Valle de Paz ese
            mismo día— y los dos meses donde sí pasó algo quedaban perdidos entre los vacíos. La
            unidad de seguimiento no cambió: cada mes sigue midiéndose contra SU presupuesto; lo
            que cambió es que el año entra en una línea.
          */}
          <Card>
            <CardContent className="pt-5">
              <p className="mb-3 text-sm font-medium">El año, mes a mes</p>
              {m.meses.length === 0 ? (
                <EmptyState message="El rango elegido no tiene meses." />
              ) : (
                <MatrizMesAMes
                  meses={m.meses.map((x) => ({
                    periodo: x.periodo,
                    enCurso: x.en_curso,
                    aMedias: x.a_medias,
                  }))}
                  filas={filasDeLaMatriz}
                  etiquetaPrimeraColumna="Partida"
                  sinDato="Sin gasto"
                  totalDelDetalle={{
                    etiqueta: "Gastado",
                    sub: "la suma de las partidas de arriba",
                  }}
                  nota="El presupuesto y el disponible son del área, no de cada partida."
                />
              )}
              {!conVentana && <ProyeccionDelMes meses={m.meses} />}
            </CardContent>
          </Card>

        </>
      )}
    </div>
  );
}
