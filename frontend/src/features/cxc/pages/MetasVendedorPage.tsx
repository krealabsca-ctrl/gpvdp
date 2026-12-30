import { useState } from "react";
import { Target } from "lucide-react";

import type { VendedorDelCatalogo } from "@/api/cxc";


import {
  Button,
  Card,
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
import { CatalogoDeIndicadores } from "@/features/cxc/components/CatalogoDeIndicadores";
import { MatrizDeMetas, ReglaDePagoPorEquipo } from "@/features/cxc/components/MatrizDeMetas";
import { MetasPorPersona } from "@/features/cxc/components/MetasPorPersona";
import {
  EditorDeSalida,
  SalidaDelVendedor,
} from "@/features/cxc/components/SalidaDelVendedor";
import {
  useActualizarFormaPago,
  useAsignarCategoriaEnLote,
  useCatalogoVendedores,
  useComisionesAsociaciones,
  useConfigCxc,
  useCategoriasVendedor,
  useCrearCategoriaVendedor,
  useGuardarComisionAsociacion,
  useGuardarReglaCategoria,
  useIndicadoresVendedor,
} from "@/features/cxc/hooks";
import { mensajeError } from "@/lib/apiError";
import { formatMoneda } from "@/lib/format";

/**
 * LAS METAS DEL VENDEDOR, declaradas por pantalla.
 *
 * La regla que ordena todo, heredada de las metas del gestor:
 *
 *   CASILLA VACÍA = el indicador es INFORMATIVO. Se muestra, no se juzga.
 *   CASILLA LLENA = el indicador EVALÚA. Se pinta contra su meta.
 *
 * Las cinco categorías nacen con las tres casillas vacías a propósito: la Jefatura eligió «ver
 * primero, medir después», y los números que Vendedores ya muestra —un vendedor con 68 % de
 * arranque y otro con 3,5 % sobre carteras del mismo tamaño— son la conversación que hay que
 * tener ANTES de ponerle una meta a nadie.
 */
export function MetasVendedorPage() {
  const q = useCategoriasVendedor();
  const ind = useIndicadoresVendedor();
  const catalogo = useCatalogoVendedores();
  const crear = useCrearCategoriaVendedor();
  const regla = useGuardarReglaCategoria();
  const [nueva, setNueva] = useState("");

  const items = q.data?.items ?? [];
  const indicadores = ind.data?.items ?? [];
  const magnitudes = ind.data?.magnitudes ?? [];
  const metas = ind.data?.metas ?? [];
  const encendidos = indicadores.filter((i) => i.activo).length;
  const juzgados = new Set(metas.map((m) => m.indicador_id)).size;

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Metas del vendedor"
        description="Qué se le exige a cada equipo. Una casilla vacía no juzga a nadie."
      />

      {/* EL ESTADO, EN UNA LÍNEA. Sin esto, una pantalla con todas las casillas vacías parece
          rota en vez de parecer lo que es: nadie ha decidido todavía qué exigir. */}
      <Card className="px-4 py-3 text-sm">
        {juzgados === 0 ? (
          <p>
            <b>Nadie tiene metas todavía</b>, así que la pantalla de Vendedores muestra los
            números sin juzgar a nadie. Es el estado de entrada: ver primero, medir después.
          </p>
        ) : (
          <p>
            {juzgados} de {encendidos}{" "}
            {encendidos === 1 ? "medición tiene" : "mediciones tienen"} una meta puesta. Las
            demás se muestran sin evaluar.
          </p>
        )}
      </Card>

      {ind.isPending || q.isPending ? (
        <LoadingState label="Cargando las mediciones…" />
      ) : ind.isError || q.isError ? (
        <ErrorState message={mensajeError(ind.error ?? q.error)} />
      ) : (
        <MatrizDeMetas
          indicadores={indicadores}
          categorias={items}
          metas={metas}
          magnitudes={magnitudes}
        />
      )}

      <p className="text-xs text-content-muted">
        Una casilla <b>vacía</b> deja la medición en informativa: se muestra y no se evalúa.
        Borrar lo escrito vuelve a apagarla. Las metas de cifras que se acumulan —ventas,
        plata— se declaran <b>por mes</b> y se escalan solas al período que se mire en
        Vendedores; las de porcentaje y las de días se comparan tal cual.
      </p>

      <Card className="flex flex-wrap items-end gap-2 px-4 py-3">
        <div className="flex flex-col gap-1">
          <label htmlFor="nueva-cat" className="text-xs font-medium text-content-muted">
            Agregar un equipo
          </label>
          <Input
            id="nueva-cat"
            value={nueva}
            onChange={(e) => setNueva(e.target.value)}
            placeholder="Nombre del equipo"
            style={{ width: "14rem" }}
          />
        </div>
        <Button
          variant="secondary"
          disabled={!nueva.trim() || crear.isPending}
          onClick={() => {
            crear.mutate(
              { nombre: nueva.trim(), orden: items.length + 1 },
              { onSuccess: () => setNueva("") },
            );
          }}
        >
          Agregar
        </Button>
        {crear.isError && <p className="text-xs text-danger">{mensajeError(crear.error)}</p>}
        <p className="w-full text-xs text-content-muted">
          Nace sin metas: no juzga a nadie hasta que usted decida qué exigirle.
        </p>
      </Card>

      {/* EL ORDEN DE LO QUE SIGUE NO ES CASUAL: primero qué se puede medir, después la
          excepción de una persona, después lo que se le paga a cada equipo, y de último
          repartir la gente. Al revés uno reparte antes de saber contra qué va a medir. */}
      <CatalogoDeIndicadores indicadores={indicadores} magnitudes={magnitudes} />

      <MetasPorPersona
        indicadores={indicadores}
        metas={metas}
        vendedores={catalogo.data?.items ?? []}
      />

      <ReglaDePagoPorEquipo
        categorias={items}
        guardando={regla.isPending}
        error={regla.error}
        onGuardar={(id, participacion, cuotas) => {
          regla.mutate({
            id,
            regla: { participacion_pct: participacion, cuotas_reconocidas: cuotas },
          });
        }}
      />

      <ComisionDelCanal />
      <ComisionPorAsociacion />
      <RepartirVendedores />
    </div>
  );
}

export const iconoMetas = Target;

function RepartirVendedores() {
  const cats = useCategoriasVendedor();
  const catalogo = useCatalogoVendedores();
  const lote = useAsignarCategoriaEnLote();

  const [marcados, setMarcados] = useState<string[]>([]);
  const [destino, setDestino] = useState("");
  const [busca, setBusca] = useState("");
  const [soloSinEquipo, setSoloSinEquipo] = useState(false);
  const [soloConVentas, setSoloConVentas] = useState(false);
  const [verLosQueSeFueron, setVerLosQueSeFueron] = useState(false);

  const todos = catalogo.data?.items ?? [];
  const lista = todos.filter((v) => {
    if (busca && !v.nombre.toLowerCase().includes(busca.toLowerCase())) return false;
    if (soloSinEquipo && v.categoria_id !== "") return false;
    // «Con ventas en 2026» es el corte que separa a los 27 que importan de los 61 que no.
    if (soloConVentas && !(v.ultima_venta >= "2026-01-01")) return false;
    // LOS QUE SE FUERON SE ESCONDEN, PERO LA CASILLA DICE CUÁNTOS SON Y ESTÁ AL LADO. Un
    // filtro que los esconde SIN decirlo convierte la salida en un camino de ida: fue
    // exactamente lo que pasó con los departamentos inactivos.
    if (!verLosQueSeFueron && !v.activo) return false;
    return true;
  });

  const sinEquipo = todos.filter((v) => v.categoria_id === "").length;
  const seFueron = todos.filter((v) => !v.activo).length;
  const visiblesMarcados = lista.filter((v) => marcados.includes(v.id));
  const todosMarcados = lista.length > 0 && visiblesMarcados.length === lista.length;

  function alternar(id: string) {
    setMarcados((m) => (m.includes(id) ? m.filter((x) => x !== id) : [...m, id]));
  }

  return (
    <Card className="px-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">Repartir vendedores en equipos</h2>
          <p className="text-xs text-content-muted">
            {catalogo.isPending
              ? "Buscando el catálogo…"
              : `${todos.length} en el catálogo · ${sinEquipo} sin equipo` +
                (seFueron > 0 ? ` · ${seFueron} ya no están` : "")}
          </p>
        </div>
      </div>

      {catalogo.isError ? (
        <p className="mt-3 text-xs text-danger">{mensajeError(catalogo.error)}</p>
      ) : (
        <>
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <Input
              value={busca}
              onChange={(e) => setBusca(e.target.value)}
              placeholder="Buscar por nombre…"
              aria-label="Buscar vendedor"
              className="w-56"
            />
            <label className="flex items-center gap-1.5 text-xs text-content-muted">
              <input
                type="checkbox"
                checked={soloSinEquipo}
                onChange={(e) => setSoloSinEquipo(e.target.checked)}
              />
              Solo sin equipo
            </label>
            <label className="flex items-center gap-1.5 text-xs text-content-muted">
              <input
                type="checkbox"
                checked={soloConVentas}
                onChange={(e) => setSoloConVentas(e.target.checked)}
              />
              Solo con ventas en 2026
            </label>
            <label className="flex items-center gap-1.5 text-xs text-content-muted">
              <input
                type="checkbox"
                checked={verLosQueSeFueron}
                onChange={(e) => setVerLosQueSeFueron(e.target.checked)}
              />
              Ver a los que ya no están{seFueron > 0 ? " (" + seFueron + ")" : ""}
            </label>
          </div>

          {/* LA BARRA DE APLICAR. Dice cuántos se van a mover ANTES de mover nada: esto cambia
              la regla con que se le paga a la gente, y «aplicar» sin número es a ciegas. */}
          <div className="mt-3 flex flex-wrap items-center gap-2 rounded-lg border border-border bg-surface-raised px-3 py-2">
            <span className="text-xs font-medium">
              {marcados.length === 0
                ? "Marque a quién mover"
                : `${marcados.length} ${marcados.length === 1 ? "marcado" : "marcados"}`}
            </span>
            <select
              value={destino}
              onChange={(e) => setDestino(e.target.value)}
              aria-label="Equipo de destino"
              className="h-8 rounded-lg border border-border bg-surface px-2 text-xs"
            >
              <option value="">Sin equipo — no se le exige nada</option>
              {(cats.data?.items ?? []).map((c) => (
                <option key={c.id} value={c.id}>
                  {c.nombre}
                </option>
              ))}
            </select>
            <Button
              size="sm"
              disabled={marcados.length === 0 || lote.isPending}
              onClick={() => {
                lote.mutate(
                  { categoriaID: destino, vendedores: marcados },
                  { onSuccess: () => setMarcados([]) },
                );
              }}
            >
              {lote.isPending ? "Moviendo…" : "Aplicar"}
            </Button>
            {marcados.length > 0 && (
              <button
                type="button"
                onClick={() => setMarcados([])}
                className="text-xs text-content-muted underline"
              >
                Quitar la selección
              </button>
            )}
            {lote.isError && (
              <span className="text-xs text-danger">{mensajeError(lote.error)}</span>
            )}
            {lote.isSuccess && marcados.length === 0 && (
              <span className="text-xs text-content-muted">
                Movidos: {lote.data?.asignados ?? 0}
              </span>
            )}
          </div>

          {lista.length === 0 ? (
            <EmptyState message="Ningún vendedor calza con lo que buscó." />
          ) : (
            <TableContainer className="mt-3">
              <Table>
                <THead>
                  <TR>
                    <TH className="w-8">
                      <input
                        type="checkbox"
                        checked={todosMarcados}
                        aria-label="Marcar todos los que se ven"
                        onChange={(e) => {
                          const ids = lista.map((v) => v.id);
                          setMarcados((m) =>
                            e.target.checked
                              ? [...new Set([...m, ...ids])]
                              : m.filter((x) => !ids.includes(x)),
                          );
                        }}
                      />
                    </TH>
                    <TH>Vendedor</TH>
                    <TH>Equipo</TH>
                    <TH className="text-right">Ventas</TH>
                    <TH className="text-right">Última venta</TH>
                    <TH className="text-right">Sigue en la empresa</TH>
                  </TR>
                </THead>
                <TBody>
                  {lista.map((v) => (
                    <FilaDeReparto
                      key={v.id}
                      v={v}
                      marcado={marcados.includes(v.id)}
                      onAlternar={() => alternar(v.id)}
                    />
                  ))}
                </TBody>
              </Table>
            </TableContainer>
          )}
        </>
      )}
    </Card>
  );
}


/**
 * LO QUE SE LLEVA EL CANAL ANTES DE REPARTIR.
 *
 * La Jefatura lo dijo así: «al vendedor durante ese plazo el 50 % de lo pagado es para él y el
 * otro para la empresa, solo que hay formas de pago que se le paga el neto por las comisiones
 * bancarias o asociaciones».
 *
 * La primera mitad de esa regla ya estaba. La segunda existía en la base (`descuento_pct`) y el
 * motor del arrastre la respetaba, pero NINGUNA pantalla la escribía: las cinco formas de pago
 * estaban en 0,00 y no había cómo cambiarlas. Entraba a la cuenta un número que nadie podía
 * declarar.
 *
 * EL ORDEN IMPORTA Y POR ESO SE DIBUJA: primero el canal descuenta su comisión, y el porcentaje
 * del vendedor se aplica sobre lo que queda. Al revés le daría de más.
 */
/**
 * Una persona del catálogo, con el editor de salida en una fila propia debajo.
 *
 * El editor no va dentro de la celda porque ahí estira la tabla más allá de la ventana y el
 * botón de confirmar se esconde tras la barra de arrastre, sin que nada avise.
 */
function FilaDeReparto({
  v,
  marcado,
  onAlternar,
}: {
  v: VendedorDelCatalogo;
  marcado: boolean;
  onAlternar: () => void;
}) {
  const [pidiendoSalida, setPidiendoSalida] = useState(false);

  return (
    <>
      <TR>
        <TD>
          <input
            type="checkbox"
            checked={marcado}
            onChange={onAlternar}
            aria-label={`Marcar ${v.nombre}`}
          />
        </TD>
        <TD>{v.nombre}</TD>
        <TD className={v.categoria_id === "" ? "text-content-muted" : undefined}>
          {v.categoria_nombre || "Sin equipo"}
        </TD>
        <TD className="text-right tabular-nums">{v.contratos.toLocaleString("es-CR")}</TD>
        {/* La última venta es el dato que decide: quien no vende desde 2017 no necesita
            equipo, y sin esta columna se clasifica a ciegas. */}
        <TD className="text-right tabular-nums text-content-muted">
          {v.ultima_venta || "nunca"}
        </TD>
        <TD className="text-right">
          <SalidaDelVendedor v={v} pidiendo={pidiendoSalida} onPedir={setPidiendoSalida} />
        </TD>
      </TR>
      {pidiendoSalida && (
        <TR>
          <TD colSpan={6} className="bg-surface-raised">
            <EditorDeSalida v={v} onListo={() => setPidiendoSalida(false)} />
          </TD>
        </TR>
      )}
    </>
  );
}

function ComisionDelCanal() {
  const config = useConfigCxc();
  const actualizar = useActualizarFormaPago();
  const [editando, setEditando] = useState<string | null>(null);
  const [valor, setValor] = useState("");

  const formas = config.data?.formas_pago ?? [];
  if (config.isPending) return <LoadingState label="Cargando las formas de pago" />;
  if (formas.length === 0) return null;

  const guardar = (id: string) => {
    actualizar.mutate(
      { id, cambio: { descuento_pct: valor.trim() === "" ? "0" : valor.trim() } },
      { onSuccess: () => setEditando(null) },
    );
  };

  const conComision = formas.filter((f) => Number(f.descuento_pct) > 0).length;

  return (
    <Card className="mt-6">
      <div className="mb-3">
        <h2 className="text-sm font-semibold text-content">Lo que se lleva el canal</h2>
        <p className="text-xs text-content-muted">
          La comisión del banco o de la asociación sale ANTES de repartir: el porcentaje del
          vendedor se aplica sobre lo que queda.
        </p>
      </div>

      {conComision === 0 && (
        <p className="mb-3 rounded-lg bg-surface-raised px-3 py-2 text-xs text-content-muted">
          Ninguna forma de pago descuenta nada todavía, así que hoy el vendedor recibe su
          porcentaje sobre el monto completo.
        </p>
      )}

      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-border text-xs uppercase text-content-muted">
            <th className="py-2 text-left font-medium">Forma de pago</th>
            <th className="py-2 text-right font-medium">Contratos</th>
            <th className="py-2 text-right font-medium">Comisión</th>
            <th className="py-2 text-right font-medium">De ₡100.000 el vendedor recibe</th>
            <th className="py-2" />
          </tr>
        </thead>
        <tbody>
          {formas.map((f) => {
            const pct = Number(f.descuento_pct) || 0;
            // EL EJEMPLO ES EL CONTROL: un porcentaje suelto no dice nada, pero «de ₡100.000
            // recibe ₡48.250» se verifica de un vistazo y delata un número mal puesto.
            const queda = ((100000 * (100 - pct)) / 100) * 0.5;
            return (
              <tr key={f.id} className="border-b border-border/40">
                <td className="py-2">
                  {f.nombre}
                  {f.es_asociacion && (
                    <span className="ml-2 text-[11px] text-content-muted">
                      solo donde la asociación no tenga la suya
                    </span>
                  )}
                </td>
                <td className="py-2 text-right tabular-nums text-content-muted">
                  {f.contratos.toLocaleString("es-CR")}
                </td>
                <td className="py-2 text-right">
                  {editando === f.id ? (
                    <Input
                      value={valor}
                      onChange={(e) => setValor(e.target.value)}
                      className="ml-auto w-20 text-right"
                      autoFocus
                      aria-label={`Comisión de ${f.nombre}`}
                    />
                  ) : (
                    <span className="tabular-nums">
                      {pct > 0 ? `${pct.toLocaleString("es-CR")} %` : "—"}
                    </span>
                  )}
                </td>
                <td className="py-2 text-right tabular-nums text-content-muted">
                  {formatMoneda(String(queda))}
                </td>
                <td className="py-2 text-right">
                  {editando === f.id ? (
                    <div className="flex justify-end gap-1">
                      <Button size="sm" loading={actualizar.isPending} onClick={() => guardar(f.id)}>
                        Guardar
                      </Button>
                      <Button size="sm" variant="ghost" onClick={() => setEditando(null)}>
                        Cancelar
                      </Button>
                    </div>
                  ) : (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        setEditando(f.id);
                        setValor(pct > 0 ? String(pct) : "");
                      }}
                    >
                      Cambiar
                    </Button>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>

      {actualizar.isError && (
        <p className="mt-3 text-xs text-danger">{mensajeError(actualizar.error)}</p>
      )}

      <p className="mt-3 text-xs text-content-muted">
        La columna de la derecha usa el 50 % de la empresa como ejemplo. Si un equipo tiene su
        propio porcentaje arriba, manda ese.
      </p>
    </Card>
  );
}


/**
 * LO QUE COBRA CADA ASOCIACIÓN.
 *
 * «Varía por asociación» (Jefatura, 28-dic-2026). Hasta acá el descuento vivía en la forma de
 * pago: UN número para «Descuento por Asociación Solidarista» y sus 4.772 contratos repartidos
 * en 36 asociaciones. Con comisiones distintas ese número recorta la comisión de unos
 * vendedores e infla la de otros.
 *
 * LA CASCADA, Y POR QUÉ SE DIBUJA: manda la de la asociación; sin declarar, cae a la de su
 * forma de pago. Que una casilla vacía NO signifique cero es la distinción que hace falta: «no
 * cobra nada» es una decisión y «no se ha declarado» es un vacío, y se ven distinto.
 */
function ComisionPorAsociacion() {
  const q = useComisionesAsociaciones();
  const guardar = useGuardarComisionAsociacion();
  const [editando, setEditando] = useState<string | null>(null);
  const [valor, setValor] = useState("");
  const [busca, setBusca] = useState("");

  if (q.isPending) return <LoadingState label="Cargando las asociaciones" />;
  if (q.isError) return <ErrorState message={mensajeError(q.error)} />;

  const todas = q.data?.items ?? [];
  if (todas.length === 0) return null;

  const filtradas = busca.trim()
    ? todas.filter((a) => a.nombre.toLowerCase().includes(busca.trim().toLowerCase()))
    : todas;
  const declaradas = todas.filter((a) => a.comision_pct !== "").length;

  return (
    <Card className="mt-6">
      <div className="mb-3">
        <h2 className="text-sm font-semibold text-content">Lo que cobra cada asociación</h2>
        <p className="text-xs text-content-muted">
          Manda sobre la comisión de la forma de pago. Una casilla vacía no es cero: significa
          que esa asociación se rige por su canal.
        </p>
      </div>

      <p className="mb-3 text-xs text-content-muted">
        {declaradas} de {todas.length} asociaciones tienen comisión propia.
      </p>

      <Input
        value={busca}
        onChange={(e) => setBusca(e.target.value)}
        placeholder="Buscar asociación…"
        className="mb-3 max-w-xs"
        aria-label="Buscar asociación"
      />

      <table className="w-full text-sm">
        <thead>
          <tr className="border-b border-border text-xs uppercase text-content-muted">
            <th className="py-2 text-left font-medium">Asociación</th>
            <th className="py-2 text-right font-medium">Contratos</th>
            <th className="py-2 text-right font-medium">Comisión</th>
            <th className="py-2" />
          </tr>
        </thead>
        <tbody>
          {filtradas.map((a) => (
            <tr key={a.id} className="border-b border-border/40">
              <td className="py-2">{a.nombre}</td>
              {/* ORDENADAS POR CONTRATOS desde el servidor: con 36 asociaciones, la que mueve
                  2.184 y la que mueve 3 no merecen el mismo lugar en la lista. */}
              <td className="py-2 text-right tabular-nums text-content-muted">
                {a.contratos.toLocaleString("es-CR")}
              </td>
              <td className="py-2 text-right">
                {editando === a.id ? (
                  <Input
                    value={valor}
                    onChange={(e) => setValor(e.target.value)}
                    className="ml-auto w-20 text-right"
                    autoFocus
                    aria-label={`Comisión de ${a.nombre}`}
                  />
                ) : a.comision_pct !== "" ? (
                  <span className="tabular-nums">{Number(a.comision_pct)} %</span>
                ) : (
                  <span
                    className="text-xs text-content-muted"
                    title="Sin comisión propia: se rige por la de su forma de pago."
                  >
                    {a.hereda_de !== "" && Number(a.hereda_de) > 0
                      ? `${Number(a.hereda_de)} % de su canal`
                      : "no se le descuenta"}
                  </span>
                )}
              </td>
              <td className="py-2 text-right">
                {editando === a.id ? (
                  <div className="flex justify-end gap-1">
                    <Button
                      size="sm"
                      loading={guardar.isPending}
                      onClick={() =>
                        guardar.mutate(
                          { id: a.id, comision: valor.trim() },
                          { onSuccess: () => setEditando(null) },
                        )
                      }
                    >
                      Guardar
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => setEditando(null)}>
                      Cancelar
                    </Button>
                  </div>
                ) : (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => {
                      setEditando(a.id);
                      setValor(a.comision_pct);
                    }}
                  >
                    Cambiar
                  </Button>
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      {filtradas.length === 0 && (
        <p className="py-3 text-xs text-content-muted">Ninguna asociación se llama así.</p>
      )}

      {guardar.isError && (
        <p className="mt-3 text-xs text-danger">{mensajeError(guardar.error)}</p>
      )}

      <p className="mt-3 text-xs text-content-muted">
        Borrar lo escrito devuelve la asociación a la comisión de su forma de pago. Para decir
        que no cobra nada, escriba 0.
      </p>
    </Card>
  );
}
