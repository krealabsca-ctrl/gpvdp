/**
 * CxC — Vendedores (/cxc/vendedores). Qué colocó cada quien y cómo le está pagando esa cartera.
 *
 * FASE 1: VER, NO MEDIR. La Jefatura eligió empezar así —«ver primero, medir después»—, por eso
 * acá no hay metas, ni categorías, ni el reconocimiento del 50 % hasta la cuarta cuota. Esas
 * reglas están recogidas en docs/GPVDP_Medicion_Del_Vendedor.md y entran después.
 *
 * LA REGLA QUE ORDENA LA PANTALLA, en palabras de la Jefatura: «como son ventas tipo suscripción,
 * una venta efectiva es aquella que PAGÓ SU PRIMERA CUOTA». Por eso la columna que manda el orden
 * no es cuántos contratos trajo sino cuántos arrancaron a pagar: colocar no es vender.
 *
 * DOS LECTURAS, Y SON DISTINTAS:
 *   El PERÍODO (mensual / semestral / anual) es la foto para la Gerencia General.
 *   El MES A MES, que se abre al tocar una fila, es la película: ahí se ve si alguien viene
 *   mejorando o cayendo, cosa que el acumulado del año esconde por completo.
 *
 * Y UN AVISO QUE NO PUEDE FALTAR. La columna «Vendedor» llegó al reporte maestro el 23-dic-2026.
 * Todo lo cargado antes viene sin ella, así que la pantalla dice primero cuántos contratos traen
 * vendedor: sin ese número parecería que casi nadie vendió nada.
 */

import { Fragment, useState } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";
import type { ComoVaLoColocado, CorteDelVendedor, FiltrosVendedores, VendedorCxc } from "@/api/cxc";
import {
  EmptyState,
  ErrorState,
  LoadingState,
  PageHeader,
  Input,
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
import { mensajeError } from "@/lib/apiError";
import { formatMoneda, toNumber } from "@/lib/format";
import {
  useArrastre,
  useAsignarCategoriaVendedor,
  useCatalogosCxc,
  useCategoriasVendedor,
  useComisionesVendedores,
  useVentasDelTramo,
  useHistorialVendedor,
  useVendedores,
} from "@/features/cxc/hooks";

export function VendedoresPage() {
  const [periodo, setPeriodo] = useState("anual");
  const [abierto, setAbierto] = useState("");
  const [filtros, setFiltros] = useState<FiltrosVendedores>({});
  const [verComisiones, setVerComisiones] = useState(false);
  const q = useVendedores(periodo, filtros);
  const cat = useCatalogosCxc();

  if (q.isPending) return <LoadingState label="Buscando lo que colocó cada vendedor" />;
  if (q.isError) return <ErrorState message={mensajeError(q.error)} onRetry={() => q.refetch()} />;
  if (!q.data) return <EmptyState message="No se pudo armar el reporte." />;

  const { items, contratos_con_vendedor: con, contratos_sin_vendedor: sin } = q.data;
  const total = con + sin;
  // Las barras se comparan ENTRE vendedores, no cada una consigo misma.
  const cuotaMayor = Math.max(...items.map((v) => toNumber(v.cuota_colocada)), 1);
  const tot = q.data.totales;
  // ¿Hay alguna meta puesta en todo el reporte? Mientras no la haya —el estado de entrada— la
  // columna de cumplimiento no se dibuja: una columna de guiones no informa, estorba.
  const hayMetas = items.some((v) => v.metas_juzgadas > 0);

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Vendedores"
        description={`Qué colocó cada quien entre el ${q.data.desde} y el ${q.data.hasta}, y cuánto de eso arrancó a pagar.`}
        actions={
          <Select
            value={periodo}
            onChange={(e) => setPeriodo(e.target.value)}
            aria-label="Período del reporte"
            title="Los relativos para la lectura rápida; los meses y años concretos para validar un período cerrado contra sus pagos."
            options={[
              { value: "mensual", label: "Este mes", grupo: "Relativos a hoy" },
              { value: "semestral", label: "Últimos 6 meses", grupo: "Relativos a hoy" },
              { value: "anual", label: "Este año", grupo: "Relativos a hoy" },
              // LOS MESES SALEN DE LAS VENTAS, no del calendario: uno armado con los últimos N
              // meses del almanaque ofrece vacíos y esconde los que importan. Con la cuenta de
              // ventas al lado se ve de un vistazo cuál tiene movimiento.
              //
              // SE MUESTRAN LOS 24 MÁS RECIENTES. La cartera de Coopeprofa arranca en 1983 y
              // tiene 98 meses con ventas: un desplegable de 98 líneas no se usa, se sufre.
              // Para ir más atrás están los años completos, que sí van todos.
              ...(q.data?.meses_con_ventas ?? []).slice(0, 24).map((m) => ({
                value: m.mes,
                label: `${rotuloMes(m.mes)} · ${m.ventas} ventas`,
                grupo: "Un mes concreto",
              })),
              ...aniosDe(q.data?.meses_con_ventas ?? []).map((a) => ({
                value: a,
                label: `Año ${a}`,
                grupo: "Un año completo",
              })),
            ]}
          />
        }
      />

      {/* LA COBERTURA DEL DATO, ANTES QUE NADA. Un reporte de ventas que mide 1 de 14.404
          contratos no está diciendo que se vendió poco: está diciendo que el dato falta. */}
      {sin > 0 && (
        <div
          className="rounded-lg border border-pendiente/40 bg-pendiente/5 px-4 py-2 text-sm"
          title="La columna «Vendedor» entró al reporte maestro el 23 de diciembre de 2026. Los contratos cargados antes de esa fecha no la traen, y no hay forma de deducirla: tiene que venir del archivo."
        >
          <b>{con.toLocaleString("es-CR")} de {total.toLocaleString("es-CR")} contratos traen vendedor.</b>{" "}
          Los demás se cargaron antes de que el archivo trajera esa columna, así que no aparecen acá.
        </div>
      )}

      {!q.data.hay_cobros && (
        <div className="rounded-lg border border-border bg-surface-raised px-4 py-2 text-sm">
          No hay cobros cargados, así que no se puede saber qué ventas arrancaron a pagar.{" "}
          <span className="text-content-muted">Los pagos entran por Cuentas por cobrar › Importar.</span>
        </div>
      )}

      {/* LOS FILTROS. Son los mismos cortes que la cartera ya ofrece, a propósito: la pregunta
          de fondo es la misma —«de este pedazo del negocio, quién vendió qué»— y dos
          vocabularios distintos para lo mismo confunden más de lo que ayudan. */}
      <div className="flex flex-wrap items-end gap-2">
        <Input
          value={filtros.q ?? ""}
          onChange={(e) => setFiltros({ ...filtros, q: e.target.value })}
          placeholder="Buscar vendedor…"
          aria-label="Buscar vendedor"
          className="w-56"
        />
        <Select
          value={filtros.forma_pago_id ?? ""}
          onChange={(e) => setFiltros({ ...filtros, forma_pago_id: e.target.value })}
          aria-label="Forma de pago"
          options={[
            { value: "", label: "Toda forma de pago" },
            ...(cat.data?.formas_pago ?? []).map((x) => ({ value: x.id, label: x.nombre })),
          ]}
        />
        <Select
          value={filtros.tipo_servicio ?? ""}
          onChange={(e) => setFiltros({ ...filtros, tipo_servicio: e.target.value })}
          aria-label="Tipo de servicio"
          options={[
            { value: "", label: "Todo servicio" },
            ...(cat.data?.tipos_servicio ?? []).map((x) => ({ value: x.nombre, label: x.nombre })),
          ]}
        />
        <Select
          value={filtros.asociacion_id ?? ""}
          onChange={(e) => setFiltros({ ...filtros, asociacion_id: e.target.value })}
          aria-label="Asociación"
          options={[
            { value: "", label: "Toda asociación" },
            ...(cat.data?.asociaciones ?? []).map((x) => ({ value: x.id, label: x.nombre })),
          ]}
        />
        {Object.values(filtros).some(Boolean) && (
          <button
            type="button"
            onClick={() => setFiltros({})}
            className="h-9 rounded-lg border border-border px-3 text-sm text-content-muted hover:bg-surface-raised"
          >
            Quitar filtros
          </button>
        )}
      </div>

      {/* EL MES DE UN VISTAZO. Pedido por la Jefatura: «si estoy viendo noviembre, ver el
          faltante del mes de noviembre». Va ARRIBA de la tabla y no como columna: la fila ya
          está al límite de ancho, y una columna más la esconde tras la barra de arrastre. */}
      <ElMesDeUnVistazo datos={q.data.como_va} />

      <PlanillaDelMes
        periodo={periodo}
        abierto={verComisiones}
        onAlternar={() => setVerComisiones((v) => !v)}
      />

      {items.length === 0 ? (
        <EmptyState message="Todavía ningún contrato con vendedor en este rango." />
      ) : (
        <>
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Vendedor</TH>
                  <TH className="text-right">Colocados</TH>
                  <TH className="text-right" title="Suma de las cuotas mensuales de lo que colocó">
                    Cuota
                  </TH>
                  <TH className="text-right">Arrancaron</TH>
                  <TH className="text-right" title="Arrancaron sobre los que ya se pueden juzgar">
                    % arrancó
                  </TH>
                  {/* LA META SOLO OCUPA ESPACIO CUANDO EXISTE. Mientras ninguna categoría tenga
                      metas puestas —el estado de entrada— esta columna no se dibuja: una
                      columna entera de guiones no informa, estorba. */}
                  {hayMetas && (
                    <TH
                      className="text-right"
                      title="Lo peor que cumple de todo lo que se le exige. Pase el puntero sobre la cifra para ver cada medición."
                    >
                      Meta
                    </TH>
                  )}
                  <TH
                    className="text-right"
                    style={{ paddingLeft: 8, paddingRight: 8 }}
                    title="Período medio de cobro: días entre la venta y su primera cuota pagada"
                  >
                    PMC
                  </TH>
                  <TH
                    className="text-right"
                    style={{ paddingLeft: 8, paddingRight: 8 }}
                    title="Período medio de pago: días entre una cuota pagada y la siguiente"
                  >
                    PMP
                  </TH>
                  <TH className="text-right" title="Lo que entró DENTRO del período elegido">
                    Recaudado
                  </TH>
                  <TH
                    className="text-right"
                    style={{ paddingLeft: 8, paddingRight: 8 }}
                    title="Cuántos pagos entraron en el período. Pagos, no contratos: un cobro quincenal trae dos al mes"
                  >
                    Pagos
                  </TH>
                  <TH
                    className="text-right"
                    title="La deuda viva de esos contratos HOY, no al cierre del período. Puede superar la cuota colocada: una venta de noviembre ya generó también la cuota de diciembre."
                  >
                    Saldo hoy
                  </TH>
                  <TH className="hidden 2xl:table-cell" style={{ width: "100%" }}>
                    Tamaño
                  </TH>
                </TR>
              </THead>
              {/* UNA LÍNEA POR CELDA: el «de cuántos», el detalle y la advertencia viven en el
                  `title`. Es la misma regla con la que se limpiaron Gestores y Efectividad. */}
              <TBody>
                {items.map((v) => (
                  <Fila
                    key={v.id || v.nombre}
                    hayMetas={hayMetas}
                    v={v}
                    mayor={cuotaMayor}
                    periodo={periodo}
                    abierto={abierto === v.nombre}
                    alAbrir={() => setAbierto(abierto === v.nombre ? "" : v.nombre)}
                  />
                ))}
              </TBody>
              {/* EL PIE. La Jefatura lo pidió «sin que esté neteado»: son las sumas en bruto,
                  antes de cualquier descuento por forma de pago —IVA, comisión bancaria—, que
                  todavía no está declarado. El rótulo lo dice para que nadie lo lea como «lo
                  que se le reconoce al vendedor».
                  Los períodos medios NO se suman: se promedian pesando por su base, porque un
                  promedio simple daría el mismo peso a quien colocó 800 y a quien colocó 2. */}
              <tfoot className="border-t-2 border-border bg-surface-raised font-semibold">
                <TR>
                  <TD title="Totales en bruto de lo que se está viendo, con los filtros aplicados">
                    Total · {tot.vendedores} {tot.vendedores === 1 ? "vendedor" : "vendedores"}
                  </TD>
                  <TD className="text-right tabular-nums">{tot.colocados.toLocaleString("es-CR")}</TD>
                  <TD className="text-right tabular-nums">{formatMoneda(tot.cuota_colocada)}</TD>
                  <TD className="text-right tabular-nums">{tot.arrancaron.toLocaleString("es-CR")}</TD>
                  <TD className="text-right tabular-nums" title="Sobre el total de los que ya se pueden juzgar">
                    {tot.pct_arranque ? `${tot.pct_arranque} %` : "—"}
                  </TD>
                  {hayMetas && <TD />}
                  <TD
                    className="text-right tabular-nums"
                    style={{ paddingLeft: 8, paddingRight: 8 }}
                    title="Promedio pesado por la cantidad de contratos de cada vendedor"
                  >
                    {tot.pmc_dias ? `${tot.pmc_dias} d` : "—"}
                  </TD>
                  <TD
                    className="text-right tabular-nums"
                    style={{ paddingLeft: 8, paddingRight: 8 }}
                    title="Promedio pesado por la cantidad de contratos de cada vendedor"
                  >
                    {tot.pmp_dias ? `${tot.pmp_dias} d` : "—"}
                  </TD>
                  <TD className="text-right tabular-nums">{formatMoneda(tot.recaudado)}</TD>
                  <TD className="text-right tabular-nums" style={{ paddingLeft: 8, paddingRight: 8 }}>
                    {tot.pagos_en_periodo.toLocaleString("es-CR")}
                  </TD>
                  <TD className="text-right tabular-nums">{formatMoneda(tot.saldo_vivo)}</TD>
                  <TD className="hidden 2xl:table-cell" />
                </TR>
              </tfoot>
            </Table>
          </TableContainer>

          <p className="-mt-1 text-xs text-content-muted">
            {q.data.vendedores_en_cartera > items.length && (
              <>
                Se ven <b>{items.length}</b> de {q.data.vendedores_en_cartera} vendedores: los
                demás no colocaron nada en este rango.{" "}
              </>
            )}
            Una venta cuenta como <b>arrancada</b> cuando entró su primera cuota: colocar no es
            vender. Toque una fila para ver su mes a mes y por dónde vende. Los totales van{" "}
            <b>en bruto</b>, antes de cualquier descuento por forma de pago.
          </p>

          {/* EL PLAZO NO ES UNO SOLO. Decirlo importa: sin esta línea, alguien podría creer que a
              todos se les mide con la misma vara, y el vendedor de asociaciones parecería peor
              por algo que no depende de él. */}
          {q.data.plazos.length > 0 && (
            <p className="-mt-2 text-xs text-content-muted">
              Antes de juzgar una venta se le da el plazo de su forma de pago:{" "}
              {q.data.plazos.map((p, i) => (
                <span key={p.forma_pago}>
                  {i > 0 && " · "}
                  <b>{p.dias}</b> {p.dias === 1 ? "día" : "días"} en {p.forma_pago.toLowerCase()}
                </span>
              ))}
              . Se cambia en Cuentas por cobrar › Parámetros.
            </p>
          )}
        </>
      )}
    </div>
  );
}

function Fila({
  hayMetas,
  v,
  mayor,
  periodo,
  abierto,
  alAbrir,
}: {
  hayMetas: boolean;
  v: VendedorCxc;
  mayor: number;
  periodo: string;
  abierto: boolean;
  alAbrir: () => void;
}) {
  const juzgables = v.colocados - v.en_espera;
  return (
    <>
      <TR className="cursor-pointer hover:bg-surface-raised" onClick={alAbrir}>
        <TD className="font-medium">
          <span className="flex items-center gap-1">
            {abierto ? (
              <ChevronDown className="h-3.5 w-3.5 shrink-0 text-content-muted" />
            ) : (
              <ChevronRight className="h-3.5 w-3.5 shrink-0 text-content-muted" />
            )}
            {/* EL NOMBRE SE ACOTA. Entre los «vendedores» del archivo viene «COOPEPROFA
                COOPERATIVA AUTOGESTIONARIA DE PROTECCION FAMILIAR» —61 caracteres, que no es una
                persona sino la cooperativa—, y con él la columna se estiraba a 545 px y empujaba
                la tabla 236 px fuera del hueco. Una tabla así no se ve rota: se esconde tras la
                barra de arrastre. El nombre entero queda en el title. */}
            <span
              className="truncate"
              style={{ maxWidth: hayMetas ? "140px" : "185px" }}
              title={v.nombre}
            >
              {v.nombre}
            </span>
            {!v.id && (
              <span
                className="shrink-0 text-content-muted"
                title="Nombre tal como viene del archivo: todavía no está en el catálogo de vendedores"
              >
                *
              </span>
            )}
          </span>
        </TD>
        <TD
          className="text-right tabular-nums"
          title={
            v.en_espera > 0
              ? `${v.en_espera.toLocaleString("es-CR")} de ellos todavía están dentro del plazo que su forma de pago concede`
              : "Contratos cuya fecha inicial cae en el rango"
          }
        >
          {v.colocados.toLocaleString("es-CR")}
        </TD>
        <TD
          className="text-right tabular-nums"
          title={`La suma de las cuotas de lo que colocó · cuota media ${formatMoneda(v.cuota_media)}`}
        >
          {formatMoneda(v.cuota_colocada)}
        </TD>
        <TD
          className="text-right tabular-nums"
          title={`${v.arrancaron.toLocaleString("es-CR")} de sus contratos registran al menos un cobro`}
        >
          {v.arrancaron.toLocaleString("es-CR")}
        </TD>
        <TD
          className="text-right tabular-nums"
          title={
            juzgables > 0
              ? `${v.arrancaron_juzgables.toLocaleString("es-CR")} de ${juzgables.toLocaleString("es-CR")} contratos que ya se pueden juzgar`
              : "Todo lo que colocó sigue dentro de su plazo: no hay nada que juzgar todavía"
          }
        >
          {v.pct_arranque ? `${v.pct_arranque} %` : <span className="text-content-muted">—</span>}
        </TD>
        {hayMetas && (
          <TD className="text-right tabular-nums">
            <Cumplimiento v={v} />
          </TD>
        )}
        <PeriodoMedio
          dias={v.pmc_dias}
          base={v.pmc_base}
          que="días entre la venta y su primera cuota"
          falta="No hay ventas con su historia de cobros completa: el PMC sería una invención"
        />
        <PeriodoMedio
          dias={v.pmp_dias}
          base={v.pmp_base}
          que="días entre una cuota y la siguiente"
          falta="Ningún contrato suyo registra dos cobros: sin dos pagos no hay intervalo que medir"
        />
        <TD
          className="text-right tabular-nums"
          title={`Entró DENTRO del período. Esas mismas ventas llevan ${formatMoneda(
            v.recaudado_total,
          )} cobrados hasta hoy.`}
        >
          {formatMoneda(v.recaudado)}
        </TD>
        <TD
          className="text-right tabular-nums"
          style={{ paddingLeft: 8, paddingRight: 8 }}
          title="Pagos que entraron en el período. Un cobro quincenal trae dos al mes, así que no son contratos."
        >
          {v.pagos_en_periodo.toLocaleString("es-CR")}
        </TD>
        <TD
          className="text-right tabular-nums"
          title="La deuda viva de esos contratos HOY. Mide otro momento que el resto de la fila: toque la fila para ver cómo va lo colocado dentro del período."
        >
          {formatMoneda(v.saldo_vivo)}
        </TD>
        <TD className="hidden 2xl:table-cell">
          {toNumber(v.cuota_colocada) > 0 && (
            <div
              className="mr-2 h-2.5 rounded-sm bg-accent/70"
              style={{ width: `${Math.max(toNumber(v.cuota_colocada) / mayor, 0.004) * 100}%` }}
              title={`${formatMoneda(v.cuota_colocada)} en cuota colocada`}
            />
          )}
        </TD>
      </TR>
      {abierto && (
        <FilaHistorial
          nombre={v.nombre}
          periodo={periodo}
          vendedorID={v.id}
          categoriaID={v.categoria_id}
        />
      )}
    </>
  );
}

/**
 * Una celda de PMC o PMP. El vacío NO es un cero: cuando el dato no alcanza se dice por qué, en
 * vez de pintar un número que parecería medido.
 */
function PeriodoMedio({
  dias,
  base,
  que,
  falta,
}: {
  dias: string;
  base: number;
  que: string;
  falta: string;
}) {
  if (!dias) {
    return (
      <TD className="text-right text-content-muted" style={{ paddingLeft: 8, paddingRight: 8 }} title={falta}>
        —
      </TD>
    );
  }
  return (
    <TD
      className="text-right tabular-nums"
      style={{ paddingLeft: 8, paddingRight: 8 }}
      title={`${que} · medido sobre ${base.toLocaleString("es-CR")} ${base === 1 ? "contrato" : "contratos"}`}
    >
      {dias} d
    </TD>
  );
}

/** El mes a mes: la cosecha de cada mes y qué pasó con ella. */
function FilaHistorial({
  nombre,
  periodo,
  vendedorID,
  categoriaID,
}: {
  nombre: string;
  periodo: string;
  vendedorID: string;
  categoriaID: string;
}) {
  const h = useHistorialVendedor(nombre, periodo);
  const mayor = Math.max(...(h.data?.meses ?? []).map((m) => m.colocadas), 1);
  return (
    <TR>
      <TD colSpan={11} className="bg-surface-raised px-6 py-3">
        {/* A QUÉ EQUIPO PERTENECE. Va acá y no en la tabla porque es un dato que se cambia de
            vez en cuando, no uno que se lee de corrido: una columna de desplegables en 88 filas
            llenaría la pantalla de controles que nadie toca. */}
        <EquipoDelVendedor vendedorID={vendedorID} categoriaID={categoriaID} />
        {h.isPending ? (
          <p className="text-xs text-content-muted">Buscando su mes a mes…</p>
        ) : h.isError ? (
          <p className="text-xs text-danger">{mensajeError(h.error)}</p>
        ) : !h.data ? (
          <p className="text-xs text-content-muted">No colocó nada en este rango.</p>
        ) : (
          <div className="flex flex-col gap-1">
            {h.data.meses.length === 0 ? (
              <p className="text-xs text-content-muted">No colocó nada en este rango.</p>
            ) : (
              <>
            <p className="text-xs font-semibold uppercase tracking-wide text-content-muted">
              Mes a mes de {nombre}
            </p>
            <table className="text-xs">
              <thead>
                <tr className="text-content-muted">
                  <th className="pr-6 text-left font-medium">Mes</th>
                  <th className="pr-6 text-right font-medium">Colocadas</th>
                  <th className="pr-6 text-right font-medium">Cobradas</th>
                  <th className="pr-6 text-right font-medium">Cuota</th>
                  <th className="pr-6 text-right font-medium">Recaudado</th>
                  <th className="w-64 text-left font-medium">Colocadas vs cobradas</th>
                </tr>
              </thead>
              <tbody>
                {h.data.meses.map((m) => (
                  <tr key={m.mes}>
                    <td className="whitespace-nowrap pr-6 py-0.5">{rotuloMes(m.mes)}</td>
                    <td className="pr-6 text-right tabular-nums">{m.colocadas}</td>
                    <td
                      className="pr-6 text-right tabular-nums"
                      title={
                        m.en_espera > 0
                          ? `${m.en_espera} de ese mes todavía están dentro de su plazo`
                          : undefined
                      }
                    >
                      {m.cobradas}
                      {m.en_espera > 0 && <span className="text-content-muted">*</span>}
                    </td>
                    <td className="pr-6 text-right tabular-nums">{formatMoneda(m.cuota_colocada)}</td>
                    <td className="pr-6 text-right tabular-nums">{formatMoneda(m.recaudado)}</td>
                    <td>
                      {/* Dos barras sobre la misma escala: la de abajo es lo que arrancó a pagar.
                          El hueco entre ambas ES el dato. */}
                      <div className="flex flex-col gap-px py-1">
                        <div
                          className="h-1.5 rounded-sm bg-accent/50"
                          style={{ width: `${(m.colocadas / mayor) * 100}%` }}
                          title={`${m.colocadas} colocadas`}
                        />
                        <div
                          className="h-1.5 rounded-sm bg-positivo"
                          style={{ width: `${(m.cobradas / mayor) * 100}%` }}
                          title={`${m.cobradas} arrancaron a pagar`}
                        />
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
              </>
            )}
            {/* POR DÓNDE VENDE. Lo pidió la Jefatura: «al abrir el vendedor lo ideal es que
                muestre otros datos que no se ven si no se abre, como cantidad de ventas por
                método de pago». Explica el resto de la fila: un vendedor con mal arranque puede
                estar colocando todo por un canal lento, y eso cambia el juicio. */}
            <div className="mt-3 flex flex-wrap gap-8">
              <Corte titulo="Por forma de pago" filas={h.data.por_forma_pago} />
              <Corte titulo="Por tipo de servicio" filas={h.data.por_tipo_servicio} />
            </div>

            {/* CÓMO VA LO QUE COLOCÓ. Lo pidió la Jefatura: «la diferencia del mes en curso
                no cobrado, porque eso nos da en monto y número la cantidad de ventas que no se
                cobran contra lo colocado». */}
            <ComoVa datos={h.data.como_va} nombre={nombre} periodo={periodo} />

            {/* EL ARRASTRE. Es la única parte de esta pantalla que mira el DINERO QUE ENTRÓ en
                lugar de las ventas colocadas, y por eso va aparte y rotulado: una venta de
                enero sigue pagando en febrero, marzo y abril. */}
            <Arrastre vendedorID={vendedorID} periodo={periodo} />
          </div>
        )}
      </TD>
    </TR>
  );
}

/**
 * Un corte del negocio dentro de lo que una persona colocó. Misma forma que el mes a mes —una
 * línea por celda, barra proporcional, el detalle en el title— para que el panel se lea como
 * una sola cosa y no como tres tablas pegadas.
 */
function Corte({ titulo, filas }: { titulo: string; filas: CorteDelVendedor[] }) {
  if (filas.length === 0) return null;
  const mayor = Math.max(...filas.map((f) => f.colocadas), 1);
  return (
    <div className="flex flex-col gap-1">
      <p className="text-xs font-semibold uppercase tracking-wide text-content-muted">{titulo}</p>
      <table className="text-xs">
        <thead>
          <tr className="text-content-muted">
            <th className="pr-6 text-left font-medium">&nbsp;</th>
            <th className="pr-6 text-right font-medium">Ventas</th>
            <th className="pr-6 text-right font-medium">Cobradas</th>
            <th className="pr-6 text-right font-medium">Cuota</th>
            <th className="w-40 text-left font-medium">&nbsp;</th>
          </tr>
        </thead>
        <tbody>
          {filas.map((f) => (
            <tr key={f.nombre}>
              <td className="whitespace-nowrap pr-6 py-0.5">
                <span className="block truncate" style={{ maxWidth: "220px" }} title={f.nombre}>
                  {f.nombre}
                </span>
              </td>
              <td className="pr-6 text-right tabular-nums">{f.colocadas}</td>
              <td
                className="pr-6 text-right tabular-nums"
                title={
                  f.en_espera > 0
                    ? `${f.en_espera} siguen dentro del plazo de este canal`
                    : undefined
                }
              >
                {f.cobradas}
                {f.en_espera > 0 && <span className="text-content-muted">*</span>}
              </td>
              <td className="pr-6 text-right tabular-nums">{formatMoneda(f.cuota)}</td>
              <td>
                <div className="flex flex-col gap-px py-1">
                  <div
                    className="h-1.5 rounded-sm bg-accent/50"
                    style={{ width: `${(f.colocadas / mayor) * 100}%` }}
                    title={`${f.colocadas} colocadas`}
                  />
                  <div
                    className="h-1.5 rounded-sm bg-positivo"
                    style={{ width: `${(f.cobradas / mayor) * 100}%` }}
                    title={`${f.cobradas} arrancaron a pagar`}
                  />
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const MESES = [
  "enero", "febrero", "marzo", "abril", "mayo", "junio",
  "julio", "agosto", "setiembre", "octubre", "noviembre", "diciembre",
];

/** «2026-03» → «marzo 2026». El AAAA-MM crudo obliga a traducir mentalmente cada fila. */
export function rotuloMes(mes: string): string {
  const [anio, mm] = mes.split("-");
  const i = Number(mm) - 1;
  return i >= 0 && i < 12 ? `${MESES[i]} ${anio}` : mes;
}

/** Los años que de verdad tienen ventas, sacados de los meses. Igual que con los meses: un
 *  selector armado con el calendario ofrece años vacíos. */
export function aniosDe(meses: { mes: string }[]): string[] {
  return [...new Set(meses.map((m) => m.mes.slice(0, 4)))].sort().reverse();
}

/**
 * El cumplimiento contra la meta de su categoría.
 *
 * SE MUESTRA LA PEOR DE LAS QUE TENGAN META, no un promedio: promediar «cumplió 200 % de ventas»
 * con «cumplió 20 % de efectividad» daría 110 % y escondería que coloca mucho y cobra poco, que
 * es exactamente lo que esta pantalla existe para ver. El detalle completo va en el tooltip.
 *
 * Sin categoría o sin metas, un «—» en gris: este vendedor no se juzga.
 */
function Cumplimiento({ v }: { v: VendedorCxc }) {
  // SOLO LOS QUE DE VERDAD SE JUZGAN. Un indicador sin meta, o con meta pero sin valor que
  // medir, trae el cumplimiento vacío: incluirlo como cero reprobaría a alguien por una
  // casilla que nadie llenó.
  const partes = v.indicadores
    .filter((e) => e.cumple !== "")
    .map((e) => ({ que: e.nombre, pct: Number(e.cumple), meta: rotuloDeMeta(e) }));

  if (partes.length === 0) {
    return (
      <span
        className="text-content-muted"
        title={
          v.categoria
            ? `${v.categoria} no tiene metas puestas: se muestra, no se evalúa`
            : "Sin equipo: no se le exige nada"
        }
      >
        —
      </span>
    );
  }

  const peor = partes.reduce((a, b) => (b.pct < a.pct ? b : a));
  const color =
    peor.pct >= 100 ? "text-success" : peor.pct >= 80 ? "text-warning" : "text-danger";
  return (
    <span
      className={color}
      title={
        `${v.categoria || "sin equipo"} · cumple ${v.metas_logradas} de ${v.metas_juzgadas} · ` +
        partes.map((x) => `${x.que}: ${x.pct} % de ${x.meta}`).join(" · ")
      }
    >
      {peor.pct} %
    </span>
  );
}

/**
 * La meta, escrita en su unidad.
 *
 * Sin esto, «la meta es 450000» y «la meta es 90» se leen igual y no se sabe si son colones,
 * contratos o por ciento. La unidad la decide el indicador, no quien escribió la casilla.
 */
export function rotuloDeMeta(e: {
  meta: string;
  unidad: string;
  nombre: string;
}): string {
  switch (e.unidad) {
    case "DINERO":
      return formatMoneda(e.meta);
    case "PORCENTAJE":
      return `${e.meta} %`;
    case "DIAS":
      return `${e.meta} días`;
    default:
      // Una razón con unidad propia —colones por contrato, pagos por venta— no lleva símbolo,
      // pero sí separador: «50000» y «50 000» no se leen igual de rápido.
      return new Intl.NumberFormat("es-CR").format(Number(e.meta) || 0);
  }
}

/**
 * El equipo al que pertenece una persona, y por lo tanto contra qué meta se la juzga.
 *
 * «SIN CATEGORÍA» NO ES UN ERROR NI UN DESCUIDO: es el estado de entrada de los 88 nombres del
 * catálogo, y el correcto para los que no son personas —«COOPEPROFA COOPERATIVA AUTOGESTIONARIA
 * DE PROTECCION FAMILIAR» figura con 514 contratos y son, en realidad, las ventas que el sistema
 * de origen dejó sin vendedor—. Por eso es la primera opción de la lista y no un hueco.
 */
function EquipoDelVendedor({
  vendedorID,
  categoriaID,
}: {
  vendedorID: string;
  categoriaID: string;
}) {
  const cats = useCategoriasVendedor();
  const asignar = useAsignarCategoriaVendedor();

  // Sin id de catálogo no hay a quién asignarle nada: el nombre viene del archivo y todavía no
  // se reconoció. Decirlo es mejor que ofrecer un control que no haría nada.
  if (!vendedorID) {
    return (
      <p className="mb-3 text-xs text-content-muted">
        Este nombre viene del archivo y aún no está en el catálogo, así que no se le puede
        asignar equipo.
      </p>
    );
  }

  return (
    <div className="mb-3 flex items-center gap-2">
      <span className="text-xs font-semibold uppercase tracking-wide text-content-muted">
        Equipo
      </span>
      <Select
        value={categoriaID}
        disabled={asignar.isPending}
        onChange={(e) => asignar.mutate({ vendedorID, categoriaID: e.target.value })}
        aria-label="Equipo del vendedor"
        options={[
          { value: "", label: "Sin categoría — no se le exige nada" },
          ...(cats.data?.items ?? []).map((c) => ({
            value: c.id,
            label: c.nombre + (metaDe(c) ? ` · ${metaDe(c)}` : " · sin metas"),
          })),
        ]}
      />
      {asignar.isError && (
        <span className="text-xs text-danger">{mensajeError(asignar.error)}</span>
      )}
    </div>
  );
}

/** Resume en pocas palabras qué exige una categoría, para elegir sabiendo qué se activa. */
export function metaDe(c: { metas: number }): string {
  if (c.metas === 0) return "";
  return c.metas === 1 ? "1 meta" : `${c.metas} metas`;
}

/**
 * EL ARRASTRE: lo que las ventas de meses anteriores le siguen pagando a esta persona.
 *
 * La Jefatura, 24-dic-2026: «como a ellos se les paga por arrastre, el vendedor tiene que ver
 * en esa medición hasta que el cliente pague efectivamente su 4ta cuota». Una venta de enero
 * aparece acá en febrero, marzo y abril, y deja de aparecer cuando el cliente completó sus
 * cuotas reconocidas.
 *
 * LO QUE ENTRÓ Y LO QUE SE RECONOCE VAN EN COLUMNAS DISTINTAS, siempre. Mostrar solo lo
 * reconocible escondería la plata que la empresa sí cobró, y mostrar solo lo que entró haría
 * parecer que al vendedor le tocaba más de lo que le toca. Las dos juntas explican la tercera.
 */
function Arrastre({ vendedorID, periodo }: { vendedorID: string; periodo: string }) {
  const q = useArrastre(vendedorID, periodo, Boolean(vendedorID));

  if (!vendedorID) return null;
  if (q.isPending) {
    return <p className="mt-3 text-xs text-content-muted">Calculando su arrastre…</p>;
  }
  if (q.isError) {
    return <p className="mt-3 text-xs text-danger">{mensajeError(q.error)}</p>;
  }
  if (!q.data || q.data.cosechas.length === 0) {
    return (
      <p className="mt-3 text-xs text-content-muted">
        Ninguna de sus ventas recibió pagos en este período.
      </p>
    );
  }

  const a = q.data;
  const mayor = Math.max(...a.cosechas.map((c) => toNumber(c.entro)), 1);

  return (
    <div className="mt-3 flex flex-col gap-1">
      <p className="text-xs font-semibold uppercase tracking-wide text-content-muted">
        Arrastre · lo que entró en este período, sea de la venta de cuando sea
      </p>
      <table className="text-xs">
        <thead>
          <tr className="text-content-muted">
            <th
              className="pr-6 text-left font-medium"
              title="El mes en que se VENDIÓ. No es el mes del pago: lo que pagaron está en las columnas de la derecha, y todo cayó dentro del período elegido arriba."
            >
              Venta colocada en
            </th>
            <th className="pr-6 text-right font-medium">Contratos</th>
            <th
              className="pr-6 text-right font-medium"
              title="Lo que esas ventas pagaron DENTRO del período elegido arriba"
            >
              Entró en el período
            </th>
            <th
              className="pr-6 text-right font-medium"
              title={`La parte que todavía cabía dentro de las ${a.cuotas_reconocidas} cuotas reconocidas`}
            >
              Reconocible
            </th>
            <th
              className="pr-6 text-right font-medium"
              title={`El ${a.participacion_pct} % de lo reconocible, según ${a.de_donde_sale}`}
            >
              Le toca
            </th>
            <th className="w-40 text-left font-medium">&nbsp;</th>
          </tr>
        </thead>
        <tbody>
          {a.cosechas.map((c) => (
            <tr key={c.mes}>
              <td className="whitespace-nowrap pr-6 py-0.5">
                {rotuloMes(c.mes)}
                {c.incierto && (
                  <span
                    className="text-warning"
                    title="Colocada antes del primer cobro cargado: no se sabe cuántas de sus cuotas ya se habían pagado"
                  >
                    {" "}
                    ?
                  </span>
                )}
              </td>
              <td className="pr-6 text-right tabular-nums">
                {c.contratos}
                {/* Los agotados dejan de arrastrar, y decirlo es la mitad de entender por qué
                    una cosecha vieja paga cada vez menos. */}
                {c.agotados > 0 && (
                  <span
                    className="text-content-muted"
                    title={`${c.agotados} ya completaron sus cuotas y dejaron de arrastrar`}
                  >
                    {" "}
                    ({c.agotados} ⌁)
                  </span>
                )}
              </td>
              <td className="pr-6 text-right tabular-nums">{formatMoneda(c.entro)}</td>
              <td className="pr-6 text-right tabular-nums">{formatMoneda(c.reconocible)}</td>
              <td className="pr-6 text-right font-medium tabular-nums">
                {formatMoneda(c.participacion)}
              </td>
              <td>
                <div className="flex flex-col gap-px py-1">
                  <div
                    className="h-1.5 rounded-sm bg-accent/50"
                    style={{ width: `${(toNumber(c.entro) / mayor) * 100}%` }}
                    title={`Entró ${formatMoneda(c.entro)}`}
                  />
                  {toNumber(c.reconocible) > 0 && (
                    <div
                      className="h-1.5 rounded-sm bg-positivo"
                      style={{ width: `${(toNumber(c.reconocible) / mayor) * 100}%` }}
                      title={`Reconocible ${formatMoneda(c.reconocible)}`}
                    />
                  )}
                </div>
              </td>
            </tr>
          ))}
          <tr className="border-t border-border font-semibold">
            <td className="pr-6 py-1">Total</td>
            <td />
            <td className="pr-6 text-right tabular-nums">{formatMoneda(a.entro)}</td>
            <td className="pr-6 text-right tabular-nums">{formatMoneda(a.reconocible)}</td>
            <td className="pr-6 text-right tabular-nums">{formatMoneda(a.participacion)}</td>
            <td />
          </tr>
        </tbody>
      </table>
      {/* EL AVISO QUE SALVA LA CIFRA. Con datos reales esta pantalla mostró ₡3,6 M para un
          vendedor, y adentro venían contratos de 2023 cuyas cuatro cuotas se pagaron hace tres
          años: el cálculo las veía intactas porque esos cobros no están cargados. Pagar eso
          sería pagar dos veces la misma venta. No se esconde el total —eso sería mentir sobre
          la cartera—: se dice cuánto de él se puede pagar sin revisar nada. */}
      {toNumber(a.participacion) > toNumber(a.participacion_cierta) && (
        <p className="rounded-lg border border-warning/40 bg-warning/10 px-3 py-2 text-xs">
          <b>De estos {formatMoneda(a.participacion)}, solo{" "}
          {formatMoneda(a.participacion_cierta)} salen de ventas con el historial completo.</b>{" "}
          Las cosechas marcadas con <b>?</b> se colocaron antes del{" "}
          {a.desde_cuando_hay_cobros} —el primer cobro cargado— y su contrato no dice hasta
          cuándo pagó, así que su tope aparece intacto aunque se haya agotado hace años.
          Llenarles la fecha del próximo pago, o cargar los cobros de esos meses, corrige la
          cifra sola.
        </p>
      )}
      <p className="text-xs text-content-muted">
        Se le reconoce el <b>{a.participacion_pct} %</b> de las primeras{" "}
        <b>{a.cuotas_reconocidas} cuotas</b> de cada venta, según {a.de_donde_sale}. El tope se
        mide en dinero, así que un cobro quincenal o un abono parcial no gastan una cuota entera.{" "}
        Lo que cada venta ya había consumido sale de su <b>fecha de próximo pago</b> —la que trae
        el archivo maestro— o de los cobros cargados de meses anteriores, lo que diga más: por
        eso una venta vieja que sigue pagando no le suma nada al vendedor, aunque sus cobros de
        entonces no estén en el sistema.
        {toNumber(a.descontado) > 0 && (
          <>
            {" "}
            Antes de aplicarlo se descontaron <b>{formatMoneda(a.descontado)}</b> que la empresa
            no reconoce por la forma de pago.
          </>
        )}
      </p>
    </div>
  );
}


/**
 * CÓMO VA LO QUE COLOCÓ: lo cobrado contra lo colocado, en monto y en ventas.
 *
 * LO QUE LO DISPARÓ: en noviembre una vendedora mostraba cuota colocada ₡155.100 y saldo
 * ₡159.800 con ₡0 recaudado —el saldo salía MAYOR que lo colocado— y «algo no calzaba». No
 * había error: el saldo se mide A HOY y el resto de la fila mide el período, así que sus 33
 * ventas ya traían 34 cargos (16 de noviembre y 18 de diciembre). Dos relojes en una fila.
 *
 * Este panel pone todo en el mismo reloj y cierra la cuenta: lo colocado, lo que entró, lo que
 * falta, y cuántas cuotas lleva pagada cada venta.
 */
function ComoVa({
  datos,
  nombre,
  periodo,
}: {
  datos: ComoVaLoColocado;
  nombre: string;
  periodo: string;
}) {
  // Qué tramo está abierto. Uno a la vez: abrir cinco listas de contratos dentro de un panel
  // que ya vive dentro de una fila deja la pantalla imposible de leer.
  const [abierto, setAbierto] = useState<number | null>(null);

  if (!datos || datos.ventas === 0) return null;

  // La diferencia entre lo colocado y lo exigible es el tamaño de lo que todavía no vence: sin
  // decirlo, «no cobrado» parece deuda y en buena parte es calendario.
  const noVencido = toNumber(datos.cuota_colocada) - toNumber(datos.exigible);

  return (
    <div className="mt-4 border-t border-border pt-3">
      <p className="text-xs font-semibold uppercase tracking-wide text-content-muted">
        Cómo va lo que colocó en este período
      </p>

      <div className="mt-2 flex flex-wrap gap-x-10 gap-y-2 text-xs">
        <Dato que="Colocado" monto={datos.cuota_colocada} nota={`${datos.ventas} ventas · cuota del mes`} />
        <Dato que="Recaudado en el mes" monto={datos.recaudado_en_periodo} />
        <Dato
          que="No cobrado"
          monto={datos.no_cobrado}
          nota={`${datos.ventas_sin_cobrar} ${datos.ventas_sin_cobrar === 1 ? "venta" : "ventas"} sin pagar`}
          alerta={toNumber(datos.no_cobrado) > 0}
        />
        <Dato
          que="Total aportado"
          monto={datos.total_aportado}
          nota="desde la venta, hasta hoy"
        />
      </div>

      {/* LO EXIGIBLE. Sin esta línea el panel castiga al vendedor por ventas que todavía no
          vencen: de las 556 de noviembre, solo 101 tenían cuota que pagar ese mes. */}
      {noVencido > 0 && (
        <p className="mt-2 text-xs leading-relaxed text-content-muted">
          De lo colocado, solo <strong className="text-content">{formatMoneda(datos.exigible)}</strong>{" "}
          vencía dentro del período: el resto son ventas que entraron sobre el cierre y su primera
          cuota cae después. Reclamable de verdad:{" "}
          <strong className="text-content">{formatMoneda(datos.no_cobrado_exigible)}</strong>.
        </p>
      )}

      {/* CUÁNTAS CUOTAS LLEVA CADA VENTA. El corte en 4 no es arbitrario: son las que se le
          reconocen al vendedor por arrastre, así que «4 o más» es «esta venta ya terminó de
          pagarle». */}
      <table className="mt-3 text-xs">
        <thead>
          <tr className="text-content-muted">
            <th className="pr-6 text-left font-medium">Cuotas pagadas</th>
            <th className="pr-6 text-right font-medium">Ventas</th>
            <th className="pr-6 text-right font-medium">Aportado</th>
            <th className="w-48 text-left font-medium">Peso</th>
          </tr>
        </thead>
        <tbody>
          {datos.tramos.map((tr) => (
            <Fragment key={tr.cuotas}>
              <tr
                className={cn(tr.ventas > 0 && "cursor-pointer hover:bg-surface-raised")}
                onClick={() => tr.ventas > 0 && setAbierto(abierto === tr.cuotas ? null : tr.cuotas)}
              >
                <td className="pr-6 py-0.5">
                  {tr.ventas > 0 && (
                    <span className="mr-1 text-content-muted">
                      {abierto === tr.cuotas ? "−" : "+"}
                    </span>
                  )}
                  {tr.etiqueta}
                  {/* «4 o más» es el único tramo que no se persigue: esas ventas ya terminaron
                      de pagarle al vendedor y lo que sigan pagando queda para la empresa. */}
                  {tr.cuotas === -1 && tr.ventas > 0 && (
                    <span className="ml-2 text-[11px] text-content-muted">
                      ya son flujo de la empresa
                    </span>
                  )}
                </td>
                <td className="pr-6 py-0.5 text-right tabular-nums">{tr.ventas.toLocaleString("es-CR")}</td>
                <td className="pr-6 py-0.5 text-right tabular-nums">{formatMoneda(tr.aportado)}</td>
                <td className="py-0.5">
                  {tr.ventas > 0 && (
                    <span
                      className={cn(
                        "block h-2 rounded-sm",
                        tr.cuotas === 0 ? "bg-pendiente/50" : "bg-accent/40",
                      )}
                      style={{ width: `${Math.max(2, (tr.ventas / datos.ventas) * 100)}%` }}
                    />
                  )}
                </td>
              </tr>
              {abierto === tr.cuotas && (
                <tr>
                  <td colSpan={4} className="pb-2">
                    <VentasDelTramo
                      nombre={nombre}
                      periodo={periodo}
                      cuotas={tr.cuotas}
                      etiqueta={tr.etiqueta}
                    />
                  </td>
                </tr>
              )}
            </Fragment>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** Una cifra del panel, con su rótulo y su nota. */
function Dato({
  que,
  monto,
  nota,
  alerta,
}: {
  que: string;
  monto: string;
  nota?: string;
  alerta?: boolean;
}) {
  return (
    <div>
      <p className="text-content-muted">{que}</p>
      <p className={cn("tabular-nums font-semibold", alerta ? "text-pendiente" : "text-content")}>
        {formatMoneda(monto)}
      </p>
      {nota && <p className="text-[11px] text-content-muted">{nota}</p>}
    </div>
  );
}


/**
 * EL MES DE UN VISTAZO: lo colocado, lo cobrado y lo que falta, del rango que se está viendo.
 *
 * Va encima de la tabla y no como columna porque la fila ya está al límite de ancho: una
 * columna más se esconde tras la barra de arrastre y nadie avisa.
 */
function ElMesDeUnVistazo({ datos }: { datos: ComoVaLoColocado }) {
  if (!datos || datos.ventas === 0) return null;

  const faltaExigible = toNumber(datos.no_cobrado_exigible);
  const noVencido = toNumber(datos.cuota_colocada) - toNumber(datos.exigible);

  return (
    <div className="rounded-lg border border-border bg-surface-raised px-4 py-3">
      <div className="flex flex-wrap gap-x-10 gap-y-2 text-xs">
        <Dato que="Colocado" monto={datos.cuota_colocada} nota={`${datos.ventas.toLocaleString("es-CR")} ventas · cuota del mes`} />
        <Dato que="Recaudado" monto={datos.recaudado_en_periodo} />
        <Dato
          que="Falta del mes"
          monto={datos.no_cobrado_exigible}
          nota={
            faltaExigible > 0
              ? "de lo que vencía en el período"
              : "se cobró todo lo que vencía, y más"
          }
          alerta={faltaExigible > 0}
        />
        <Dato
          que="No cobrado de lo colocado"
          monto={datos.no_cobrado}
          nota={`${datos.ventas_sin_cobrar.toLocaleString("es-CR")} ventas sin pagar`}
        />
        <Dato que="Total aportado" monto={datos.total_aportado} nota="desde la venta, hasta hoy" />
      </div>
      {noVencido > 0 && (
        <p className="mt-2 text-xs text-content-muted">
          Las dos cifras del medio miden cosas distintas: de lo colocado, solo{" "}
          <strong className="text-content">{formatMoneda(datos.exigible)}</strong> vencía dentro
          del período. El resto son ventas que entraron sobre el cierre y su primera cuota cae
          después, así que no se le puede reclamar a nadie todavía.
        </p>
      )}
    </div>
  );
}

/**
 * LA PLANILLA DEL MES: lo que habría que pagar por el período, con la regla de cada quien.
 *
 * Pedido por la Jefatura: «si tuviera que pagar comisiones de noviembre bajo la lógica que le
 * mencioné, cuánto pagaría».
 *
 * NACE CERRADA: detrás van tantos cálculos de arrastre como vendedores con movimiento (65 en
 * noviembre), y nadie necesita la planilla cada vez que abre el reporte.
 */
function PlanillaDelMes({
  periodo,
  abierto,
  onAlternar,
}: {
  periodo: string;
  abierto: boolean;
  onAlternar: () => void;
}) {
  const q = useComisionesVendedores(periodo, abierto);

  return (
    <div className="rounded-lg border border-border">
      <button
        type="button"
        onClick={onAlternar}
        className="flex w-full items-center gap-2 px-4 py-2 text-left text-xs font-semibold uppercase tracking-wide text-content-muted hover:bg-surface-raised"
      >
        {abierto ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
        Si tuviera que pagar comisiones de este período
      </button>

      {abierto && (
        <div className="border-t border-border px-4 py-3">
          <p className="mb-3 text-xs leading-relaxed text-content-muted">
            Esto mide el <strong className="text-content">dinero que entró en el período</strong>,
            venga de la venta de cuando sea — no las ventas colocadas en él. Por eso alguien que
            arriba aparece sin recaudar puede cobrar acá: le están pagando ventas de meses
            anteriores.
          </p>
          {q.isPending ? (
            <p className="text-xs text-content-muted">Calculando lo que le toca a cada quien…</p>
          ) : q.isError ? (
            <p className="text-xs text-danger">{mensajeError(q.error)}</p>
          ) : !q.data || q.data.vendedores.length === 0 ? (
            <p className="text-xs text-content-muted">
              Nadie movió dinero en este período: no hay nada que pagar.
            </p>
          ) : (
            <>
              <div className="flex flex-wrap gap-x-10 gap-y-2 text-xs">
                <Dato que="Entró en el período" monto={q.data.total_entro} />
                <Dato
                  que="Reconocible"
                  monto={q.data.total_reconocible}
                  nota="lo que cabía dentro del tope de cuotas"
                />
                <Dato
                  que="Se pagaría"
                  monto={q.data.total_cierto}
                  nota={`a ${q.data.vendedores.filter((v) => toNumber(v.le_toca) > 0).length} personas`}
                  alerta={false}
                />
                {toNumber(q.data.total_por_revisar) > 0 && (
                  <Dato
                    que="Por revisar antes de pagar"
                    monto={q.data.total_por_revisar}
                    nota="ventas anteriores al primer cobro cargado"
                    alerta
                  />
                )}
              </div>

              {/* DE DÓNDE SALE LA CIFRA. El primer reclamo de un vendedor va a ser «¿por qué
                  me pagaron este porcentaje?», y la pantalla tiene que poder contestarlo. */}
              <p className="mt-2 text-xs text-content-muted">
                Se reconocen las primeras <strong className="text-content">{q.data.vendedores[0]?.cuotas_reconocidas ?? 4} cuotas</strong>{" "}
                de cada venta, al <strong className="text-content">{q.data.vendedores[0]?.participacion_pct ?? "50"} %</strong>{" "}
                ({q.data.vendedores[0]?.de_donde_sale ?? "el valor de la empresa"}), descontando lo
                que se lleve el canal de cobro. Los cobros cargados empiezan el{" "}
                {q.data.desde_cuando_hay_cobros || "—"}.
              </p>

              <table className="mt-3 w-full text-xs">
                <thead>
                  <tr className="text-content-muted">
                    <th className="pr-6 text-left font-medium">Vendedor</th>
                    <th className="pr-4 text-right font-medium">Regla</th>
                    <th className="pr-6 text-right font-medium">Entró</th>
                    <th className="pr-6 text-right font-medium">Reconocible</th>
                    <th className="text-right font-medium">Se le pagaría</th>
                  </tr>
                </thead>
                <tbody>
                  {q.data.vendedores
                    .filter((v) => toNumber(v.le_toca) > 0)
                    .sort((a, b) => toNumber(b.le_toca_cierto) - toNumber(a.le_toca_cierto))
                    .map((v) => (
                      <tr key={v.vendedor_id} className="border-t border-border/40">
                        <td className="py-1 pr-6">{v.nombre}</td>
                        <td className="py-1 pr-4 text-right tabular-nums text-content-muted" title={v.de_donde_sale}>
                          {v.participacion_pct} % · {v.cuotas_reconocidas}c
                        </td>
                        <td className="py-1 pr-6 text-right tabular-nums">{formatMoneda(v.entro)}</td>
                        <td className="py-1 pr-6 text-right tabular-nums">{formatMoneda(v.reconocible)}</td>
                        <td className="py-1 text-right tabular-nums font-semibold">
                          {formatMoneda(v.le_toca_cierto)}
                        </td>
                      </tr>
                    ))}
                </tbody>
              </table>

              {/* LOS QUE COBRARON Y NO GENERAN COMISIÓN. Decirlo en una línea evita la
                  pregunta obvia: entró plata de sus ventas, pero esas ventas ya agotaron sus
                  cuatro cuotas hace rato. */}
              {q.data.vendedores.filter((v) => toNumber(v.le_toca) === 0).length > 0 && (
                <p className="mt-2 text-xs text-content-muted">
                  Otras{" "}
                  {q.data.vendedores.filter((v) => toNumber(v.le_toca) === 0).length} personas
                  recibieron pagos de sus ventas en el período pero no generan comisión: esas
                  ventas ya completaron las cuotas que se les reconocen.
                </p>
              )}
            </>
          )}
        </div>
      )}
    </div>
  );
}


/**
 * LAS VENTAS DE UN TRAMO, una por una.
 *
 * El conteo por tramo ya estaba, pero «29 ventas con 3 cuotas» no se puede trabajar: no dice a
 * quién llamar ni qué revisar. La lista sí.
 */
function VentasDelTramo({
  nombre,
  periodo,
  cuotas,
  etiqueta,
}: {
  nombre: string;
  periodo: string;
  cuotas: number;
  etiqueta: string;
}) {
  const q = useVentasDelTramo(nombre, periodo, cuotas, true);

  if (q.isPending) return <p className="text-xs text-content-muted">Buscando esas ventas…</p>;
  if (q.isError) return <p className="text-xs text-danger">{mensajeError(q.error)}</p>;

  const items = q.data?.items ?? [];
  if (items.length === 0) {
    return <p className="text-xs text-content-muted">Ninguna venta en «{etiqueta}».</p>;
  }

  return (
    <div className="rounded-lg border border-border bg-surface-raised px-3 py-2">
      <table className="w-full text-xs">
        <thead>
          <tr className="text-content-muted">
            <th className="pr-4 text-left font-medium">Contrato</th>
            <th className="pr-4 text-left font-medium">Cliente</th>
            <th className="pr-4 text-left font-medium">Forma de pago</th>
            <th className="pr-4 text-right font-medium">Cuota</th>
            <th className="pr-4 text-right font-medium">Aportado</th>
            <th className="pr-4 text-right font-medium">Cuotas</th>
            <th className="text-right font-medium">Último pago</th>
          </tr>
        </thead>
        <tbody>
          {items.map((v) => (
            <tr key={v.contrato_id} className="border-t border-border/40">
              <td className="py-0.5 pr-4 tabular-nums">{v.numero}</td>
              <td className="py-0.5 pr-4">{v.cliente || "—"}</td>
              <td className="py-0.5 pr-4 text-content-muted">{v.forma_pago || "—"}</td>
              <td className="py-0.5 pr-4 text-right tabular-nums">{formatMoneda(v.cuota)}</td>
              <td className="py-0.5 pr-4 text-right tabular-nums">{formatMoneda(v.aportado)}</td>
              {/* DENTRO del tramo «4 o más» hay ventas con 4 y ventas con 30. El tramo las
                  junta para contar; esta columna las distingue para trabajar. */}
              <td className="py-0.5 pr-4 text-right tabular-nums">{v.cuotas_pagadas}</td>
              <td className="py-0.5 text-right tabular-nums text-content-muted">
                {v.ultimo_pago || "nunca"}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {items.length >= 200 && (
        <p className="mt-1 text-[11px] text-content-muted">
          Se muestran las 200 de mayor aporte.
        </p>
      )}
    </div>
  );
}
