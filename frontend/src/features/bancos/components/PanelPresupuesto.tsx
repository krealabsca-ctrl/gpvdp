/**
 * El panel para cargar el presupuesto por departamento.
 *
 * ── POR QUÉ VIVE ACÁ Y NO EN «Control y presupuesto» (15-dic-2026) ───────────────────────────
 *
 * Estaba adentro de `ControlPage.tsx`, al pie de la pantalla que la gerencia abre para ver cómo va
 * el gasto. Medido antes de moverlo: esa pantalla tenía 4.571 px de alto —4,8 pantallas de
 * scroll—, de los cuales las tres cajas de administración (ésta, gerencias y departamentos)
 * ocupaban 2.028 px, el 44 %. La tabla que la gerencia iba a ver ocupaba 73 px, el 1,6 %.
 *
 * Y eso con UN solo departamento presupuestado. Con los catorce de Valle de Paz y sus doce meses
 * la tabla de líneas pasa de 1 fila a 168, y la pantalla de lectura se habría vuelto ilegible por
 * culpa de un formulario que se toca una vez al año.
 *
 * Consultar y configurar son dos actos distintos, con dos frecuencias distintas y dos personas
 * distintas. El código no cambió: cambió de pantalla.
 */
import { useState } from "react";
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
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
import { etiquetaPeriodo, formatMonto, montoParaApi } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { useTienePermiso } from "@/features/auth/permisos";
import {
  useBorrarPresupuesto,
  useDepartamentosDeBancos,
  useGuardarPresupuestoEnRango,
  usePresupuesto,
} from "@/features/bancos/hooks";
import {
  avisoDeGuardado,
  rangoDelAlcance,
  type AlcancePresupuesto,
} from "@/features/bancos/presupuestoAlcance";
import { MatrizPresupuesto } from "@/features/bancos/components/MatrizPresupuesto";
function anioDeHoy(): string {
  return String(new Date().getFullYear());
}
/** El panel para cargar el presupuesto: el total del departamento y su desglose. */
export function PanelPresupuesto({ desde, hasta }: { desde: string; hasta: string }) {
  const toast = useToast();
  // Quien no puede cargar lee la matriz y la lista, pero no se le ofrece un formulario cuyo
  // botón el servidor le va a rechazar (mig 0138). El panel de metas de ingreso ya hacía esto;
  // el de gasto —el principal— mostraba el formulario a cualquiera que entrara.
  const puedeCargar = useTienePermiso()("bancos.cargar_presupuesto");
  const deptos = useDepartamentosDeBancos();
  const lineas = usePresupuesto(desde, hasta);
  const guardar = useGuardarPresupuestoEnRango();
  const borrar = useBorrarPresupuesto();
  const [deptoID, setDeptoID] = useState("");
  const [alcance, setAlcance] = useState<AlcancePresupuesto>("ANIO");
  const [anio, setAnio] = useState(anioDeHoy);
  // Los meses NO salen de PeriodoSelector: ese ofrece hasta el mes en curso, porque sirve para
  // consultar lo cargado. Un presupuesto se declara HACIA ADELANTE, así que acá va la entrada de
  // mes del navegador, que no tiene tope.
  const [mesDesde, setMesDesde] = useState(hasta);
  const [mesHasta, setMesHasta] = useState(hasta);
  const [monto, setMonto] = useState("");
  const [soloTotales, setSoloTotales] = useState(false);
  const [vista, setVista] = useState<"MATRIZ" | "LISTA">("MATRIZ");
  function enviar() {
    const rango = rangoDelAlcance(alcance, anio, mesDesde, mesHasta);
    if (!deptoID || monto.trim() === "" || !rango) {
      toast.error("Seleccione el departamento y el período, e indique el monto.");
      return;
    }
    guardar.mutate(
      { departamento_id: deptoID, ...rango, monto: montoParaApi(monto) },
      {
        onSuccess: (r) => {
          toast.success(avisoDeGuardado(r.meses, r.reemplazados));
          setMonto("");
        },
        onError: (err) => toast.error(mensajeError(err)),
      },
    );
  }
  const todas = lineas.data ?? [];
  const visibles = soloTotales ? todas.filter((l) => l.clasificacion_id === "") : todas;
  const cuantosSub = todas.filter((l) => l.clasificacion_id !== "").length;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Presupuesto por departamento</CardTitle>
        <p className="mt-1 text-xs text-content-muted">
          Un monto por departamento y por mes. El presupuesto no se descuenta ni se consume: se
          compara contra el gasto real que sale del banco. El <strong>desglose por partida</strong> se
          carga desde el detalle de cada departamento, en el control presupuestario.
        </p>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {!puedeCargar && (
          <p className="rounded-lg border border-border bg-surface-raised px-4 py-3 text-sm text-content-muted">
            Acá se ve el presupuesto cargado. Para declararlo o quitarlo hace falta el permiso
            <strong className="text-content"> Cargar el presupuesto</strong>.
          </p>
        )}
        {puedeCargar && (
        <div className="flex flex-wrap items-end gap-2">
          <Select
            label="Departamento"
            value={deptoID}
            onChange={(e) => setDeptoID(e.target.value)}
            options={[
              { value: "", label: "— elegir —" },
              ...(deptos.data ?? []).map((d) => ({ value: d.id, label: d.nombre })),
            ]}
            className="min-w-48"
          />
          <Select
            label="Aplica a"
            value={alcance}
            onChange={(e) => setAlcance(e.target.value as AlcancePresupuesto)}
            options={[
              { value: "ANIO", label: "Todo el año" },
              { value: "RANGO", label: "Un rango de meses" },
              { value: "MES", label: "Un solo mes" },
            ]}
            className="min-w-44"
          />
          {alcance === "ANIO" ? (
            <div className="w-28">
              <Input
                label="Año"
                id="presu-anio"
                inputMode="numeric"
                value={anio}
                onChange={(e) => setAnio(e.target.value)}
              />
            </div>
          ) : (
            <>
              <div className="w-44">
                <Input
                  label={alcance === "MES" ? "Mes" : "Desde"}
                  id="presu-desde"
                  type="month"
                  value={mesDesde}
                  onChange={(e) => setMesDesde(e.target.value)}
                />
              </div>
              {alcance === "RANGO" && (
                <div className="w-44">
                  <Input
                    label="Hasta"
                    id="presu-hasta"
                    type="month"
                    value={mesHasta}
                    onChange={(e) => setMesHasta(e.target.value)}
                  />
                </div>
              )}
            </>
          )}
          <div className="w-40">
            <Input
              label="Monto por mes"
              value={monto}
              onChange={(e) => setMonto(e.target.value)}
              inputMode="decimal"
              placeholder="2 000 000"
            />
          </div>
          <Button onClick={enviar} loading={guardar.isPending}>
            Guardar
          </Button>
        </div>
        )}
        {/* El monto es MENSUAL, no el total del período: decirlo acá evita el error de escribir el
            presupuesto anual completo en una casilla que lo va a repetir doce veces. */}
        {alcance !== "MES" && (
          <p className="-mt-2 text-xs text-content-muted">
            El monto es <strong>de cada mes</strong>: se escribe igual en todos los meses del
            período elegido
            {alcance === "ANIO" && /^\d{4}$/.test(anio) ? ` (enero a diciembre de ${anio})` : ""}.
            Los meses que ya tuvieran un monto se reemplazan, y el aviso dice cuántos.
          </p>
        )}
        {/* MATRIZ O LISTA. La matriz arranca elegida porque es la que contesta «¿qué me falta?»
            —en la lista lo que falta no aparece—; la lista sigue siendo la única que deja quitar
            una línea suelta. */}
        <div className="flex flex-wrap items-center gap-4">
          <div className="flex w-fit items-center gap-1 rounded-md border border-border p-0.5">
            {(
              [
                ["MATRIZ", "Matriz"],
                ["LISTA", "Lista"],
              ] as const
            ).map(([valor, texto]) => (
              <button
                key={valor}
                type="button"
                onClick={() => setVista(valor)}
                aria-pressed={vista === valor}
                className={
                  vista === valor
                    ? "rounded px-3 py-1 text-sm font-medium bg-accent/10 text-accent"
                    : "rounded px-3 py-1 text-sm text-content-muted hover:text-content"
                }
              >
                {texto}
              </button>
            ))}
          </div>
          {cuantosSub > 0 && (
            <label className="flex w-fit items-center gap-2 text-sm text-content-muted">
              <input
                type="checkbox"
                checked={soloTotales}
                onChange={(e) => setSoloTotales(e.target.checked)}
                className="h-4 w-4 rounded border-border"
              />
              Ver solo los totales por departamento (esconder los {cuantosSub} desglose(s) por
              partida)
            </label>
          )}
        </div>
        {vista === "MATRIZ" && (
          <MatrizPresupuesto
            lineas={visibles}
            desde={desde}
            hasta={hasta}
            areas={deptos.data ?? []}
          />
        )}
        {vista === "LISTA" && visibles.length > 0 && (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Departamento</TH>
                  <TH>Partida</TH>
                  <TH>Mes</TH>
                  <TH className="text-right">Monto</TH>
                  {puedeCargar && <TH className="text-right">Quitar</TH>}
                </TR>
              </THead>
              <TBody>
                {visibles.map((l) => (
                  <TR
                    key={`${l.departamento_id}-${l.periodo}-${l.clasificacion_id}`}
                    className={l.clasificacion_id !== "" ? "bg-surface-muted/50" : ""}
                  >
                    <TD className="font-medium text-content">{l.departamento}</TD>
                    <TD className="text-content-muted">
                      {l.clasificacion_id === "" ? (
                        <span className="text-xs uppercase tracking-wide">total del depto.</span>
                      ) : (
                        <>
                          {l.clasificacion}
                          <span className="block text-xs">{l.concepto}</span>
                        </>
                      )}
                    </TD>
                    <TD>{etiquetaPeriodo(l.periodo)}</TD>
                    <TD className="text-right font-medium tabular-nums">{formatMonto(l.monto)}</TD>
                    {puedeCargar && (
                    <TD className="text-right">
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          borrar.mutate(
                            {
                              departamento_id: l.departamento_id,
                              periodo: l.periodo,
                              clasificacion_id: l.clasificacion_id,
                            },
                            {
                              onSuccess: () => toast.success("Línea quitada."),
                              onError: (err) => toast.error(mensajeError(err)),
                            },
                          )
                        }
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
        )}
        {/* Solo en la lista: la matriz ya dice cuántas áreas tienen presupuesto y cuántos meses
            están sin nada, con más detalle que esta frase. */}
        {vista === "LISTA" && lineas.data && lineas.data.length === 0 && (
          <p className="text-sm text-content-muted">
            Todavía no hay presupuesto cargado para este rango.
          </p>
        )}
      </CardContent>
    </Card>
  );
}
