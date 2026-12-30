/**
 * CxC — Efectividad del gestor de cobros (/cxc/efectividad).
 *
 * LA FÓRMULA ES DE LA JEFATURA DE COBROS (22-dic-2026), literal:
 *
 *   «Cada contrato tiene una cuota; cantidad de contratos cobrables = sumatoria de esos
 *   contratos. Luego monto pagado / monto de la cartera cobrable. Si tengo 1000 contratos de
 *   cuota 1000, el 100 % de la meta es 1 000 000, y si el gestor recuperó 900 000 su
 *   efectividad es 90 %. Adicional, cantidad de contratos cobrados: si esos 900k correspondían
 *   a 700 contratos, la efectividad por contratos es 70 %.»
 *
 * Cuenta TODO el dinero que entró en el mes, «independientemente de si está adelantado,
 * atrasado o moroso». Los pagos del mismo contrato en el mes se suman y cuentan como uno.
 *
 * Lo que esta pantalla NO hace todavía: calcular comisiones. La regla no está definida; cuando
 * llegue, los montos base ya están aquí.
 */

import { useState } from "react";
import {
  Button,
  EmptyState,
  ErrorState,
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
import { cn } from "@/lib/cn";
import { etiquetaPeriodo, formatMoneda, toNumber } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { useEfectividadGestores } from "@/features/cxc/hooks";
import { cxcApi } from "@/api/cxc";
import type { EfectividadGestor } from "@/api/cxc";
import { descargarBlob } from "@/lib/csv";
import { useTienePermiso } from "@/features/auth/permisos";
import { useToast } from "@/components/ui/Toast";

/** El color del porcentaje. Sin dato no se pinta nada: el vacío no es un 0 %. */
function tonoPorcentaje(valor: string): string {
  if (!valor) return "text-content-muted";
  const n = toNumber(valor);
  if (n >= 90) return "text-positivo";
  if (n >= 70) return "text-pendiente";
  return "text-negativo";
}

function Porcentaje({ valor }: { valor: string }) {
  if (!valor) {
    // Sin cartera no hay efectividad. Un 0 % pondría de último a quien no tiene nada que cobrar.
    return <span className="text-content-muted" title="Esta cartera no tiene contratos con cuota: no hay contra qué medir.">—</span>;
  }
  // El backend manda el número con punto («40.8») porque es un decimal, no un texto para leer.
  // Aquí se escribe como se lee en Costa Rica: 40,8 %. El resto de la pantalla ya usa coma.
  const comoSeLee = toNumber(valor).toLocaleString("es-CR", {
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  });
  return <span className={cn("font-medium tabular-nums", tonoPorcentaje(valor))}>{comoSeLee} %</span>;
}

export function EfectividadGestoresPage() {
  // Vacío = el servidor decide (el mes en curso). Así la pantalla abre con algo.
  const [periodo, setPeriodo] = useState("");
  // Qué cartera se desglosa por tramo. Vacío = toda la empresa.
  const [gestorTramo, setGestorTramo] = useState("");
  const [descargando, setDescargando] = useState(false);
  const q = useEfectividadGestores(periodo);
  const puede = useTienePermiso();
  const toast = useToast();
  const puedeExportar = puede("cxc.exportar_cartera");

  if (q.isPending) return <LoadingState label="Midiendo el mes" />;
  if (q.isError) return <ErrorState message={mensajeError(q.error)} onRetry={() => q.refetch()} />;
  if (!q.data) return <EmptyState message="No se pudo medir el mes." />;

  const { items, total, meses_con_pagos: meses, conciliacion: conc, universo: uni } = q.data;
  const hayPagos = meses.length > 0;
  // El mayor manda el ancho de las barras: se comparan ENTRE carteras, no cada una consigo
  // misma. Mínimo 1 para no dividir entre cero en un mes sin cobros.
  const cobradoMayor = Math.max(...items.map((e) => toNumber(e.cobrado)), 1);
  const cobradoMayorTramo = Math.max(
    ...(q.data.por_tramo ?? []).map((x) => toNumber(x.cobrado)),
    1,
  );
  // El desglose por tramo de la cartera elegida. Las filas del total vienen marcadas con
  // `es_total`, que NO es lo mismo que venir sin gestor: «sin asignar» también viene sin él.
  const rr = q.data.roll_rate;
  // Los cinco deterioros más grandes: la lista completa son 26 combinaciones y lo que se
  // pregunta es por dónde se está cayendo la cartera, no la matriz entera.
  const peores = (rr?.detalle ?? [])
    .filter((m) => m.movimiento === "empeoro")
    .sort((a, b) => b.contratos - a.contratos)
    .slice(0, 5);
  const tramos = (q.data.por_tramo ?? [])
    .filter((x) => (gestorTramo === "" ? x.es_total : !x.es_total && x.gestor_id === gestorTramo))
    .sort((a, b) => a.orden - b.orden);

  async function descargar() {
    setDescargando(true);
    try {
      const blob = await cxcApi.descargarCarteraMedida(q.data!.periodo, gestorTramo);
      descargarBlob(`cartera-medida-${q.data!.periodo}.csv`, blob);
    } catch (e) {
      toast.error(mensajeError(e));
    } finally {
      setDescargando(false);
    }
  }

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Efectividad del gestor de cobros"
        description="Lo que entró en el mes contra lo que esa cartera debía traer. Cuenta todo el dinero del mes, esté adelantado, atrasado o moroso."
        actions={
          <Select
            label=""
            value={q.data.periodo}
            onChange={(e) => setPeriodo(e.target.value)}
            // EL MES MEDIDO SIEMPRE ESTÁ EN LA LISTA, tenga pagos o no. Un <select> cuyo valor
            // no existe entre sus opciones dibuja la primera: la pantalla llegó a medir
            // diciembre y a rotularlo «Noviembre 2026», que es la peor forma de equivocarse.
            options={(meses.includes(q.data.periodo) ? meses : [q.data.periodo, ...meses]).map((m) => ({
              value: m,
              label: etiquetaPeriodo(m) + (meses.includes(m) ? "" : " · sin pagos cargados"),
            }))}
            className="min-w-44"
          />
        }
      />

      {!hayPagos && (
        <div className="rounded-lg border border-border bg-surface-raised px-4 py-3 text-sm">
          Todavía no hay pagos cargados en esta empresa, así que no hay nada que medir.{" "}
          <span className="text-content-muted">
            Los pagos del sistema de origen entran por Cuentas por cobrar › Importar.
          </span>
        </div>
      )}

      {/* EL MES EN UN VISTAZO. El total va arriba y no al pie de la tabla: es el número que se
          pregunta primero, y con una fila por gestor el pie queda lejos. */}
      <div className="flex flex-wrap items-start gap-x-8 gap-y-3 rounded-xl border border-border bg-surface-raised px-4 py-3 shadow-card">
        <Dato titulo="Cobrado en el mes" valor={formatMoneda(total.cobrado)} nota="de contratos con cuota" />
        <Dato titulo="Meta del mes" valor={formatMoneda(total.meta)} nota={`${total.contratos_cobrables.toLocaleString("es-CR")} contratos cobrables`} />
        <div title="Lo cobrado entre la meta del mes">
          <div className="text-xs uppercase tracking-wide text-content-muted">Efectividad por monto</div>
          <div className="text-lg"><Porcentaje valor={total.efectividad_monto} /></div>
        </div>
        <div
          title={`${total.contratos_cobrados.toLocaleString("es-CR")} de ${total.contratos_cobrables.toLocaleString("es-CR")} contratos cobrables pagaron algo en el mes`}
        >
          <div className="text-xs uppercase tracking-wide text-content-muted">Efectividad por contratos</div>
          <div className="text-lg"><Porcentaje valor={total.efectividad_contratos} /></div>
        </div>
      </div>

      {/* LOS QUE NO SE PUEDEN MEDIR. Su dinero no entra al porcentaje —no tienen meta— pero
          existe, y callarlo haría que el total de la pantalla no cuadre con el banco. */}
      {total.no_medibles > 0 && (
        <div
          className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-4 py-2 text-sm"
          title="Sin cuota no hay meta, y sin meta no se puede juzgar a nadie. Se arregla poniéndoles la cuota en el archivo del origen."
        >
          <b>{total.no_medibles.toLocaleString("es-CR")} contratos no se pueden medir</b>: sin cuota
          declarada no hay meta. Entraron {formatMoneda(total.cobrado_no_medible)} por ellos, fuera
          de los porcentajes de arriba.
        </div>
      )}

      {/* ── DE DÓNDE SALE CADA COLÓN DEL MES ──────────────────────────────────────────────
          Pedido por la Jefatura el 23-dic-2026: estaba cuadrando contra su Excel y no le daba.
          Faltaban ₡42.500 en siete cobros que entraron SIN CONTRATO IDENTIFICADO: no son de
          ningún gestor, así que no aparecían en ninguna fila. Los tres sumandos tienen que dar
          el total, y el total tiene que dar el extracto del banco. */}
      <section className="space-y-2">
        <h2 className="text-sm font-semibold">De dónde sale cada colón del mes</h2>
        <div className="overflow-hidden rounded-xl border border-border shadow-card">
          <table className="w-full text-sm">
            <tbody>
              <LineaConciliacion
                texto="Todo lo que entró en el mes"
                nota={`${conc.cobros.toLocaleString("es-CR")} cobros cargados`}
                monto={conc.total_entro}
                fuerte
              />
              <LineaConciliacion
                texto="Entró por contratos con cuota"
                nota="es lo que se mide arriba"
                monto={conc.en_medicion}
                total={conc.total_entro}
                sangria
              />
              <LineaConciliacion
                texto="Entró por contratos sin cuota"
                nota="dinero real, pero sin meta contra la cual medirlo"
                monto={conc.fuera_por_sin_cuota}
                total={conc.total_entro}
                sangria
              />
              <LineaConciliacion
                texto="Entró sin contrato identificado"
                nota={
                  conc.cobros_sin_identificar > 0
                    ? `${conc.cobros_sin_identificar.toLocaleString("es-CR")} cobros que no se pegaron a ningún contrato: no son de ningún gestor`
                    : "ninguno"
                }
                monto={conc.sin_identificar}
                total={conc.total_entro}
                sangria
                alerta={conc.cobros_sin_identificar > 0}
              />
            </tbody>
          </table>
        </div>
        <p
          className="text-xs text-content-muted"
          title="Si el total no coincide con el reporte del origen, lo que falta son cobros que todavía no se han cargado."
        >
          Las tres líneas de abajo suman la de arriba.
        </p>
      </section>

      {/* ── LA CARTERA COMPLETA ───────────────────────────────────────────────────────────
          «Mostrar la totalidad de los contratos, cuáles sí eran cobrables, cuáles no». Lo que
          se mide es una parte del total, y esa parte se ve aquí entera. */}
      <section className="space-y-2">
        <h2 className="text-sm font-semibold">
          Los {uni.total.toLocaleString("es-CR")} contratos de la cartera
        </h2>
        <div className="grid gap-3 sm:grid-cols-2">
          {/* Cada línea es una línea: el «qué significa» va en el `title`, igual que en la
              parrilla de Gestores. La barra dice la proporción que los números no dicen. */}
          <div
            className="rounded-xl border border-border bg-surface-raised p-4 shadow-card"
            title="Tienen cuota declarada en el archivo del origen, así que hay meta contra la cual medirlos"
          >
            <div className="text-sm font-medium">
              {uni.cobrables.toLocaleString("es-CR")} se miden
            </div>
            <div className="mt-2 space-y-1 text-sm">
              <div className="flex justify-between">
                <span>Pagaron algo en el mes</span>
                <b className="tabular-nums">{uni.pagaron.toLocaleString("es-CR")}</b>
              </div>
              <div className="flex justify-between text-content-muted">
                <span>No pagaron nada</span>
                <b className="tabular-nums">{uni.no_pagaron.toLocaleString("es-CR")}</b>
              </div>
              <div
                className="h-2 overflow-hidden rounded-sm bg-surface-muted"
                title={`${uni.pagaron.toLocaleString("es-CR")} de ${uni.cobrables.toLocaleString("es-CR")} pagaron algo`}
              >
                <div
                  className="h-full bg-positivo"
                  style={{ width: `${(uni.pagaron / Math.max(uni.cobrables, 1)) * 100}%` }}
                />
              </div>
            </div>
          </div>
          <div
            className="rounded-xl border border-border bg-surface-raised p-4 shadow-card"
            title="Sin cuota declarada en el archivo del origen: entra plata por ellos, pero no mueve ningún porcentaje. Es la diferencia que aparece al cuadrar."
          >
            <div className="text-sm font-medium">
              {uni.no_cobrables.toLocaleString("es-CR")} no se miden
            </div>
            <div className="mt-2 space-y-1 text-sm">
              <div className="flex justify-between">
                <span>Pagaron igual</span>
                <b className="tabular-nums">{uni.no_cobrables_que_pagaron.toLocaleString("es-CR")}</b>
              </div>
              <div className="flex justify-between text-content-muted">
                <span>No pagaron nada</span>
                <b className="tabular-nums">
                  {(uni.no_cobrables - uni.no_cobrables_que_pagaron).toLocaleString("es-CR")}
                </b>
              </div>
              <div
                className="h-2 overflow-hidden rounded-sm bg-surface-muted"
                title={`${uni.no_cobrables_que_pagaron.toLocaleString("es-CR")} de ${uni.no_cobrables.toLocaleString("es-CR")} pagaron sin que nadie se los pudiera medir`}
              >
                <div
                  className="h-full bg-pendiente"
                  style={{
                    width: `${(uni.no_cobrables_que_pagaron / Math.max(uni.no_cobrables, 1)) * 100}%`,
                  }}
                />
              </div>
            </div>
          </div>
        </div>
      </section>

      {items.length === 0 ? (
        <EmptyState message="No hay contratos activos en esta empresa." />
      ) : (
        <TableContainer>
          <Table>
            <THead>
              <TR>
                <TH>Gestor</TH>
                <TH className="text-right" title="Contratos con cuota declarada: los que tienen meta contra la cual medirse">
                  Cobrables
                </TH>
                <TH className="text-right">Meta del mes</TH>
                <TH className="text-right" title="Contratos que pagaron algo en el mes">
                  Cobrados
                </TH>
                <TH className="text-right">Cobrado</TH>
                <TH className="text-right">Efect. monto</TH>
                <TH className="text-right">Efect. contratos</TH>
                <TH style={{ width: "100%" }}>Cuánto entró, comparado</TH>
              </TR>
            </THead>
            <TBody>
              {items.map((e) => (
                <Fila key={e.gestor_id || "sin"} e={e} mayor={cobradoMayor} />
              ))}
            </TBody>
          </Table>
        </TableContainer>
      )}
      {items.length > 0 && (
        <p className="-mt-1 text-xs text-content-muted">
          El largo de la barra compara lo que entró por cada cartera contra la que más trajo.
          {items.some((e) => e.no_medibles > 0) && (
            <> El <span className="font-medium">*</span> marca a quien tiene contratos sin cuota, que quedan fuera del cálculo.</>
          )}
        </p>
      )}

      {/* ── EN QUÉ TRAMO SE COBRÓ MEJOR ───────────────────────────────────────────────────
          «Si quisiera ver en qué tramo hubo mejor efectividad del gestor». El tramo se mide AL
          EMPEZAR EL MES y no hoy: quien paga sale de mora, así que con el estado de hoy todo lo
          cobrado aparecería en «Al día» y recuperar algo de 200 días no contaría para nada. */}
      {tramos.length > 0 && (
        <section className="space-y-2">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <div>
              <h2 className="text-sm font-semibold">En qué tramo se cobró mejor</h2>
              <p
                className="text-xs text-content-muted"
                title="Con el estado de hoy, todo lo cobrado aparecería como «al día» —quien paga sale de mora— y recuperar un atraso viejo no contaría para nada."
              >
                El tramo es el que tenía al empezar el mes, no el de hoy.
              </p>
            </div>
            <Select
              label="Cartera"
              value={gestorTramo}
              onChange={(e) => setGestorTramo(e.target.value)}
              options={[
                { value: "", label: "Toda la empresa" },
                ...items.map((g) => ({ value: g.gestor_id, label: g.gestor })),
              ]}
              className="min-w-48"
            />
          </div>
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  {/* «Tramo al empezar el mes» pedía 201 px y empujaba la tabla 54 px fuera
                      del hueco: se escondía tras la barra de arrastre, que es como no estar.
                      Lo que decía la cabecera lo dice la nota de arriba, entera. */}
                  <TH title="El tramo que tenía el contrato al empezar el mes">Tramo</TH>
                  <TH className="text-right" title="Contratos con cuota declarada: los que tienen meta contra la cual medirse">
                    Cobrables
                  </TH>
                  <TH className="text-right">Meta del mes</TH>
                  <TH className="text-right" title="Contratos que pagaron algo en el mes">
                    Cobrados
                  </TH>
                  <TH className="text-right">Cobrado</TH>
                  <TH className="text-right">Efect. monto</TH>
                  <TH className="text-right">Efect. contratos</TH>
                  {/* El sobrante del ancho informa, como en Gestores: dónde está la plata que
                      de verdad entró. El tramo con la mejor efectividad no siempre es el que
                      trajo más dinero, y las dos cosas se deciden distinto. */}
                  <TH style={{ width: "100%" }}>Cuánto entró, comparado</TH>
                </TR>
              </THead>
              <TBody>
                {tramos.map((t) => (
                  <TR key={t.codigo}>
                    <TD>{t.etiqueta}</TD>
                    <TD className="text-right tabular-nums">
                      {t.contratos_cobrables.toLocaleString("es-CR")}
                    </TD>
                    <TD className="text-right tabular-nums">{formatMoneda(t.meta)}</TD>
                    <TD className="text-right tabular-nums">
                      {t.contratos_cobrados.toLocaleString("es-CR")}
                    </TD>
                    <TD className="text-right tabular-nums">{formatMoneda(t.cobrado)}</TD>
                    <TD className="text-right"><Porcentaje valor={t.efectividad_monto} /></TD>
                    <TD className="text-right"><Porcentaje valor={t.efectividad_contratos} /></TD>
                    <TD>
                      {toNumber(t.cobrado) > 0 && (
                        <div
                          className="mr-2 h-2.5 rounded-sm bg-accent/70"
                          style={{
                            width: `${Math.max(toNumber(t.cobrado) / cobradoMayorTramo, 0.004) * 100}%`,
                          }}
                          title={`${formatMoneda(t.cobrado)} entraron por el tramo ${t.etiqueta}`}
                        />
                      )}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
          {/* UN TRAMO PROFUNDO PUEDE PASAR DEL 100 %, y hay que decirlo antes de que alguien lo
              lea como un error del sistema. En noviembre de 2026 una gestora sacó 308,6 % en
              Crítico 91-180: ocho contratos con meta de ₡38.400 que dejaron ₡118.500, porque un
              moroso que se pone al día paga varias cuotas de una y la meta solo cuenta una. */}
          <p
            className="text-xs text-content-muted"
            title="Quien venía debiendo varias cuotas y se pone al día paga todas de una vez, mientras la meta cuenta una sola cuota por contrato. Es recuperación de atraso, no un error de cálculo."
          >
            En los tramos de atraso el porcentaje puede pasar del 100 %.{" "}
            <span className="text-content-muted">
              El largo de la barra compara lo que entró por cada tramo contra el que más trajo.
            </span>
          </p>
        </section>
      )}


      {/* ── SI LA CARTERA SANÓ O SE DETERIORÓ (roll rate) ─────────────────────────────────
          El indicador que la efectividad no ve: se puede cobrar mucho y terminar el mes peor
          que como se empezó. En noviembre de 2026 entraron ₡24,6 M medidos y aun así 2.314
          contratos empeoraron de tramo contra 37 que mejoraron. */}
      {(rr.mejoraron + rr.se_mantuvieron + rr.empeoraron) > 0 && (
        <section className="space-y-2">
          <div>
            <h2 className="text-sm font-semibold">Cómo se movió la cartera en el mes</h2>
            <p
              className="text-xs text-content-muted"
              title="Cobrar bien y deteriorarse al mismo tiempo es posible: son dos preguntas distintas."
            >
              En qué tramo estaba cada contrato al empezar el mes y en cuál terminó.
            </p>
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <MovimientoDato
              titulo="Mejoraron"
              valor={rr.mejoraron}
              nota="salieron de su tramo hacia uno más sano"
              tono="text-ok"
            />
            <MovimientoDato
              titulo="Se mantuvieron"
              valor={rr.se_mantuvieron}
              nota="terminaron el mes en el mismo tramo"
              tono="text-content"
            />
            <MovimientoDato
              titulo="Empeoraron"
              valor={rr.empeoraron}
              nota="cayeron a un tramo de más atraso"
              tono="text-error"
            />
          </div>
          {rr.sin_medir > 0 && (
            <p
              className="text-xs text-content-muted"
              title="De ellos no se sabe el tramo ni al principio ni al final, y darlos por estables sería inventar estabilidad."
            >
              {rr.sin_medir.toLocaleString("es-CR")} contratos no entran: no tienen cuotas generadas.
            </p>
          )}
          {peores.length > 0 && (
            <div className="rounded-xl border border-border bg-surface-raised px-4 py-3 shadow-card">
              <div className="text-xs uppercase tracking-wide text-content-muted">
                Los deterioros más grandes
              </div>
              <ul className="mt-1 space-y-1 text-sm">
                {peores.map((m) => (
                  <li key={`${m.desde_codigo}-${m.hasta_codigo}`} className="flex justify-between gap-4">
                    <span>
                      {m.desde_etiqueta} <span className="text-content-muted">→</span>{" "}
                      {m.hasta_etiqueta}
                    </span>
                    <b className="tabular-nums">{m.contratos.toLocaleString("es-CR")}</b>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </section>
      )}

      {/* ── LLEVARSE LA CARTERA PARA REVISARLA ────────────────────────────────────────────
          «Debería haber una parte para descargar la cartera, pero solo con permisos, para
          determinar y revisar cualquier pormenor». El botón solo se dibuja con
          `cxc.exportar_cartera` (mig 0147), que nadie tiene por omisión: el archivo sale del
          sistema con nombre y cédula de los clientes. */}
      {puedeExportar && (
        <section className="rounded-xl border border-border bg-surface-raised px-4 py-3 shadow-card">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="text-sm font-medium">Revisar esto contrato por contrato</div>
              <p
                className="text-xs text-content-muted"
                title="Una fila por contrato con la cuota, si entró en la medición y por qué no, el tramo en que arrancó el mes, lo que pagó y su saldo."
              >
                Una fila por contrato. Se abre en Excel.
              </p>
            </div>
            <Button variant="secondary" onClick={descargar} disabled={descargando}>
              {descargando ? "Preparando…" : "Descargar la cartera medida"}
            </Button>
          </div>
          <p className="mt-2 text-xs text-content-muted">
            El archivo lleva nombre y cédula de los clientes y ya no está protegido por el
            sistema. Guárdelo donde corresponda y no lo reenvíe sin necesidad.
          </p>
        </section>
      )}
    </div>
  );
}

function Fila({ e, mayor }: { e: EfectividadGestor; mayor: number }) {
  // La fila de los que no tienen dueño va igual que las demás, pero apagada: es trabajo que
  // todavía no se le puede cobrar a nadie, no el rendimiento de una persona.
  const sinDuenio = !e.gestor_id;
  return (
    <TR className={cn(sinDuenio && "text-content-muted")}>
      {/* El «N sin cuota, fuera del cálculo» era un segundo renglón en cada fila. Va en el
          `title`: hace falta para entender el número, no para compararlo. */}
      <TD
        className="font-medium"
        title={
          e.no_medibles > 0
            ? `${e.no_medibles.toLocaleString("es-CR")} de sus contratos no tienen cuota declarada y quedan fuera del cálculo`
            : undefined
        }
      >
        {e.gestor}
        {e.no_medibles > 0 && <span className="ml-1 text-content-muted">*</span>}
      </TD>
      <TD className="text-right tabular-nums">{e.contratos_cobrables.toLocaleString("es-CR")}</TD>
      <TD className="text-right tabular-nums">{formatMoneda(e.meta)}</TD>
      <TD className="text-right tabular-nums">{e.contratos_cobrados.toLocaleString("es-CR")}</TD>
      <TD className="text-right tabular-nums">{formatMoneda(e.cobrado)}</TD>
      <TD className="text-right"><Porcentaje valor={e.efectividad_monto} /></TD>
      <TD className="text-right"><Porcentaje valor={e.efectividad_contratos} /></TD>
      {/* El sobrante del ancho, puesto a informar: cuánto entró por esta cartera comparado con
          la que más trajo. Con montos de ocho cifras alineados, eso no se ve de un vistazo. */}
      <TD style={{ width: "100%" }}>
        {toNumber(e.cobrado) > 0 && (
          <div
            className="mr-2 h-2.5 rounded-sm bg-accent/70"
            style={{ width: `${Math.max(toNumber(e.cobrado) / mayor, 0.004) * 100}%` }}
            title={`${formatMoneda(e.cobrado)} de los ${formatMoneda(String(mayor))} que trajo la cartera más productiva`}
          />
        )}
      </TD>
    </TR>
  );
}

/**
 * Una cifra del encabezado.
 *
 * La nota que la explica va en el `title` y no en un tercer renglón: con cuatro cifras seguidas,
 * tres líneas cada una son doce líneas de letra para cuatro números. Misma regla que la parrilla
 * de Gestores (23-dic-2026): lo que se compara es el número, el detalle está a un segundo.
 */
function Dato({ titulo, valor, nota }: { titulo: string; valor: string; nota: string }) {
  return (
    <div title={nota}>
      <div className="text-xs uppercase tracking-wide text-content-muted">{titulo}</div>
      <div className="text-lg font-semibold tabular-nums">{valor}</div>
    </div>
  );
}

/**
 * Una línea de la conciliación del mes. Las tres con sangría suman la de arriba, y eso se ve en
 * la sangría misma: una lista de cuatro cifras sueltas no dice cuál es el total de cuáles.
 *
 * La barra dice lo que cuatro montos alineados esconden: que uno de los sumandos es casi todo y
 * otro es un hilo. ₡24,5 M y ₡42.500 ocupan el mismo ancho escritos; en la barra, no.
 */
function LineaConciliacion({
  texto, nota, monto, total, fuerte, sangria, alerta,
}: {
  texto: string; nota: string; monto: string; total?: string;
  fuerte?: boolean; sangria?: boolean; alerta?: boolean;
}) {
  const parte = total ? toNumber(monto) / Math.max(toNumber(total), 1) : 0;
  return (
    <tr className={cn("border-b border-border last:border-0", fuerte && "bg-surface-raised")}>
      <td className={cn("px-4 py-2", sangria && "pl-10")} title={nota}>
        <span className={cn(fuerte && "font-semibold", alerta && "text-pendiente")}>{texto}</span>
      </td>
      <td className={cn("px-4 py-2 text-right tabular-nums", fuerte && "font-semibold")}>
        {formatMoneda(monto)}
      </td>
      <td className="w-1/2 px-4 py-2">
        {total && toNumber(monto) > 0 && (
          <div
            className={cn(
              "h-2 rounded-sm",
              alerta ? "bg-pendiente" : "bg-accent/70",
            )}
            // Un sumando diminuto deja un hilo visible en vez de desaparecer: que sea poco no
            // es lo mismo que que no exista, y acá lo poco es justo lo que no cuadraba.
            style={{ width: `${Math.max(parte, 0.004) * 100}%` }}
            title={`${(parte * 100).toLocaleString("es-CR", { maximumFractionDigits: 1 })} % de lo que entró`}
          />
        )}
      </td>
    </tr>
  );
}

/** Un número del movimiento de la cartera, con su color: verde sana, rojo se cae. */
function MovimientoDato({
  titulo, valor, nota, tono,
}: { titulo: string; valor: number; nota: string; tono: string }) {
  return (
    <div className="rounded-xl border border-border bg-surface-raised p-4 shadow-card" title={nota}>
      <div className="text-xs uppercase tracking-wide text-content-muted">{titulo}</div>
      <div className={cn("text-2xl font-semibold tabular-nums", tono)}>
        {valor.toLocaleString("es-CR")}
      </div>
    </div>
  );
}
