/**
 * Pantalla — Control por departamento y presupuesto (/control).
 *
 * Contesta la pregunta del usuario (2026-08-20): «¿este departamento está gastando de más?».
 *
 * ── Las cuatro decisiones que se ven en la pantalla ──────────────────────────
 *
 *  1. **La atribución se hace en la PARTIDA, no movimiento por movimiento.** Desde la fila «sin
 *     asignar» se ve en qué partidas está ese gasto y se le pone el departamento ahí mismo: un
 *     selector cubre toda la historia de esa partida y todo su futuro. Es la diferencia entre
 *     configurar una vez y teclear 5.000 veces.
 *
 *  2. **El gasto sin dueño se muestra aparte y no se reparte.** Repartirlo entre los departamentos
 *     haría que cada uno pareciera más chico de lo que es, y esconderlo haría que los totales no
 *     cuadraran con el banco.
 *
 *  3. **Un mes a medio clasificar consume MENOS presupuesto del que consumió.** El semáforo va
 *     arriba: sin él, un departamento al 40 % de su presupuesto podría estar en realidad pasado, y
 *     la pantalla habría invitado a seguir gastando.
 *
 *  4. **El presupuesto del departamento y el desglose por partida son dos cosas distintas.** El
 *     total es lo aprobado; los subpresupuestos son cómo se piensa repartir. La pantalla muestra
 *     cuánto queda sin repartir y avisa cuando el desglose reparte MÁS de lo autorizado —un
 *     problema que el semáforo del consumo no puede ver, porque el gasto todavía no llegó—.
 *
 * El departamento dice QUIÉN gastó y la sede DÓNDE: son dos dimensiones independientes de la
 * partida, que dice QUÉ se gastó. Meter el lugar dentro del nombre de la partida —como pasó con las
 * 22 «Caja Chica - X»— multiplica el catálogo y hace imposible sumar por área.
 */
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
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
  PageHeader,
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
import { cn } from "@/lib/cn";
import {
  componerPeriodo,
  etiquetaPeriodo,
  formatMoneda,
  formatMonto,
  montoParaApi,
  partesPeriodo,
  toNumber,
} from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { usePeriodoActivo } from "@/app/PeriodoProvider";
import {
  useAsignarDimensionesPartida,
  useBorrarPresupuesto,
  useControl,
  useDepartamentosDeBancos,
  useGuardarPresupuesto,
  useGuardarPresupuestoEnRango,
  usePartidasDeDimension,
  usePresupuesto,
  useSedes,
} from "@/features/bancos/hooks";
import { PeriodoSelector } from "@/features/bancos/components/PeriodoSelector";
import {
  avisoDeGuardado,
  rangoDelAlcance,
  type AlcancePresupuesto,
} from "@/features/bancos/presupuestoAlcance";
import { AdminDepartamentos } from "@/features/bancos/components/AdminDepartamentos";
import { PresupuestoIngresoPanel } from "@/features/bancos/components/PresupuestoIngresoPanel";
import { PoliticaPresupuestoPanel } from "@/features/bancos/components/PoliticaPresupuestoPanel";
import { AdminGerencias } from "@/features/bancos/components/AdminGerencias";
import {
  AGRUPAR_POR,
  ETIQUETA_ESTADO,
  ETIQUETA_ESTADO_CORTA,
  FILTROS_ESTADO,
  TONO_ESTADO,
} from "@/features/bancos/presupuestoTextos";
import type {
  AgruparControlPor,
  FilaControl,
  GastoMes,
  GastoPartidaDimension,
  OrigenDimension,
} from "@/api/bancos";
const TRAMOS = [
  { meses: 1, label: "Este mes" },
  { meses: 3, label: "Trimestre" },
  { meses: 6, label: "Semestre" },
  { meses: 12, label: "12 meses" },
];
// Los rótulos de los estados viven en `presupuestoTextos`: los comparte con «Mi presupuesto»,
// que antes tenía su propia copia. Dos listas con los mismos valores no se notan mientras digan
// lo mismo; en cuanto una cambia, el jefe de área y el gerente leen la misma fila con dos
// palabras distintas y discuten sobre cuál es la buena.
/** Resta meses a un período YYYY-MM sin pasar por Date (que arrastra la zona horaria). */
function restarMeses(periodo: string, n: number): string {
  const { anio, mes } = partesPeriodo(periodo);
  const total = anio * 12 + (mes - 1) - n;
  return componerPeriodo(Math.floor(total / 12), (total % 12) + 1);
}
/** Compara ignorando tildes y mayúsculas: se busca «logistica» y aparece «Logística». */
function normalizar(s: string): string {
  return s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "");
}
export function ControlPage() {
  const { periodo } = usePeriodoActivo();
  const toast = useToast();
  const [hasta, setHasta] = useState(periodo);
  const [meses, setMeses] = useState(1);
  // Arranca en GERENCIA: es la lectura que pidió la Gerencia General, y la que responde «¿cómo
  // va cada gerencia?» antes de bajar al departamento. El detalle sigue a un clic.
  const [agruparPor, setAgruparPor] = useState<AgruparControlPor>("gerencia");
  const [abierta, setAbierta] = useState<string | null>(null);
  // Qué gerencias están desplegadas. Es un mapa y no un solo id: el GG compara dos gerencias
  // entre sí, y un acordeón que cierra la anterior al abrir la siguiente lo obliga a recordar
  // los números de la primera.
  const [expandidas, setExpandidas] = useState<Record<string, boolean>>({});
  // Filtros de la tabla principal.
  const [busca, setBusca] = useState("");
  const [estado, setEstado] = useState<string>("");
  const desde = useMemo(() => restarMeses(hasta, meses - 1), [hasta, meses]);
  const q = useControl(desde, hasta, agruparPor);
  const deptos = useDepartamentosDeBancos();
  const sedes = useSedes();
  const data = q.data;
  // Las partidas de la fila abierta. `abierta === ""` es la fila «sin asignar», que es donde se
  // arranca a atribuir: por eso se pide igual que cualquier otra.
  // Al detalle se entra por DEPARTAMENTO o por sede, nunca por gerencia: una gerencia no tiene
  // partidas propias, y pedirlas con su id devolvería las de toda la empresa.
  const dimDetalle = agruparPor === "gerencia" ? "departamento" : agruparPor;
  const detalle = usePartidasDeDimension(desde, hasta, dimDetalle, abierta ?? "", abierta !== null);
  // Blindaje: un arreglo vacío puede llegar como null desde el backend y `null.map()` rompe la
  // pantalla entera. El servidor ya manda `[]`, pero una pantalla no se cae por eso.
  const filas = data?.filas ?? [];
  const mesesSalud = data?.meses ?? [];
  const conPresupuesto = useMemo(() => filas.filter((f) => f.presupuesto !== "").length, [filas]);
  // El rótulo de la dimensión, en un solo lugar: estaba escrito a mano en seis sitios con un
  // ternario «departamento : sede», y agregar la gerencia habría dejado la mitad diciendo «sede».
  const dim = AGRUPAR_POR.find((o) => o.id === agruparPor) ?? AGRUPAR_POR[0]!;
  const etiquetaDimension = dim.label.toLowerCase();
  // El filtrado es del CLIENTE: son 14 departamentos, no 14.000, y filtrar en el servidor obligaría
  // a recargar el cruce con el presupuesto en cada tecla.
  const filasVisibles = useMemo(() => {
    const t = normalizar(busca.trim());
    return filas.filter(
      (f) =>
        (t === "" ||
          normalizar(agruparPor === "gerencia" ? f.gerencia : f.departamento).includes(t)) &&
        (estado === "" || f.estado === estado),
    );
  }, [filas, busca, estado, agruparPor]);
  const filtroActivo = busca.trim() !== "" || estado !== "";
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Control presupuestario"
        description="Ejecución del presupuesto por gerencia, departamento y sede."
        actions={
          <div className="flex flex-wrap items-end gap-2">
            <div className="flex items-end gap-1">
              {TRAMOS.map((t) => (
                <button
                  key={t.meses}
                  type="button"
                  onClick={() => setMeses(t.meses)}
                  className={cn(
                    "rounded-md border px-3 py-2 text-sm font-medium transition-colors",
                    meses === t.meses
                      ? "border-accent bg-accent text-white"
                      : "border-border bg-surface text-content-muted hover:text-content",
                  )}
                >
                  {t.label}
                </button>
              ))}
            </div>
            <PeriodoSelector label="Hasta" value={hasta} onChange={setHasta} id="control-hasta" />
          </div>
        }
      />
      {/* LAS DOS MITADES DE LA META, arriba del control de gasto. Es la pregunta de la que
          cuelga todo lo demás —«¿vamos a cerrar como dijimos?»— y el gasto solo contesta la
          mitad. Va fuera del `q` del gasto: cada una carga por su cuenta, así que un error en
          una no deja la otra en blanco. */}
      {/* EL CRITERIO, antes que los números. Un semáforo sin el criterio al lado es un color
          que nadie puede discutir: «rojo» no dice si es rojo desde el 90 % o desde el 100 %. */}
      <PoliticaPresupuestoPanel />
      <PresupuestoIngresoPanel desde={desde} hasta={hasta} />
      {q.isLoading && <LoadingState label="Cruzando el gasto con el presupuesto…" />}
      {q.isError && <ErrorState message={mensajeError(q.error)} onRetry={() => q.refetch()} />}
      {data && (
        <>
          {data.aviso && (
            <div className="rounded-lg border border-pendiente/40 bg-pendiente/10 px-4 py-3">
              <p className="text-sm font-medium text-content">
                Advertencias sobre la confiabilidad de estos datos
              </p>
              <p className="mt-0.5 text-sm text-content-muted">{data.aviso}</p>
            </div>
          )}
          {/* Semáforo de datos: el mismo criterio del análisis de partidas. */}
          <Card>
            <CardHeader>
              <CardTitle>
                Datos del rango · {etiquetaPeriodo(desde)} a {etiquetaPeriodo(hasta)}
              </CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
              <p className="text-sm text-content-muted">
                Un mes parcialmente clasificado muestra menos gasto del real, por lo que el consumo
                del presupuesto aparece menor de lo que es.
              </p>
              <div className="flex flex-wrap gap-2">
                {mesesSalud.map((m) => (
                  <div
                    key={m.periodo}
                    className={cn(
                      "flex min-w-32 flex-col gap-0.5 rounded-lg border px-3 py-2",
                      m.comparable
                        ? "border-positivo/40 bg-positivo/5"
                        : m.movs === 0
                          ? "border-border bg-surface-muted"
                          : "border-pendiente/50 bg-pendiente/10",
                    )}
                  >
                    <span className="text-sm font-medium text-content">
                      {etiquetaPeriodo(m.periodo)}
                    </span>
                    <span className="text-xs tabular-nums text-content-muted">
                      {m.movs === 0
                        ? "sin movimientos"
                        : `${m.movs.toLocaleString("es-CR")} movs · ${toNumber(m.pct_clasificado).toFixed(1)} % clasificado`}
                    </span>
                  </div>
                ))}
              </div>
            </CardContent>
          </Card>
          {/*
            Filtros.
            Alineados por ARRIBA (`items-start`) y con todos los labels de UNA línea: alinear por
            abajo hacía que un texto de ayuda de dos líneas empujara su campo hacia arriba y la
            barra quedara escalonada. Por lo mismo el grupo de botones lleva su propio label
            («Agrupar por»): sin él, era el único control sin encabezado y no calzaba con los otros.
            El campo «Avisar al consumir __ %» YA NO ESTÁ. Era un ajuste de pantalla que no se
            guardaba: cada quien lo movía y volvía a 90 al salir, así que dos personas miraban la
            misma empresa con criterios distintos sin saberlo. Ahora el criterio es de la empresa
            y se ve —y se cambia, con permiso— en «Criterio de evaluación», arriba.
          */}
          <Card>
            <CardContent className="flex flex-wrap items-start gap-4 pt-6">
              <div className="flex flex-col gap-1.5">
                <span className="text-sm font-medium text-content">Agrupar por</span>
                <div className="flex h-10 items-stretch gap-1">
                  {AGRUPAR_POR.map((o) => (
                    <button
                      key={o.id}
                      type="button"
                      onClick={() => {
                        setAgruparPor(o.id);
                        setAbierta(null);
                        setExpandidas({});
                      }}
                      className={cn(
                        "rounded-lg border px-3 text-sm font-medium shadow-sm transition-colors",
                        agruparPor === o.id
                          ? "border-accent bg-accent text-accent-fg"
                          : "border-border bg-surface-raised text-content-muted hover:text-content",
                      )}
                    >
                      {o.label}
                    </button>
                  ))}
                </div>
              </div>
              <div className="w-56">
                <Input
                  label={`Buscar ${etiquetaDimension}`}
                  value={busca}
                  onChange={(e) => setBusca(e.target.value)}
                  placeholder={
                    agruparPor === "gerencia"
                      ? "Operacional"
                      : agruparPor === "departamento"
                        ? "Logística"
                        : "Cartago"
                  }
                />
              </div>
              <div className="w-56">
                <Select
                  label="Estado"
                  value={estado}
                  onChange={(e) => setEstado(e.target.value)}
                  options={FILTROS_ESTADO.map((f) => ({ value: f.id, label: f.label }))}
                />
              </div>
            </CardContent>
          </Card>
          <div className="grid gap-4 sm:grid-cols-3">
            <Card>
              <CardContent className="pt-6">
                <p className="text-sm text-content-muted">Presupuestado</p>
                <p className="mt-1 text-2xl font-semibold tabular-nums text-content">
                  {conPresupuesto === 0 ? "—" : formatMoneda(data.total_presupuesto)}
                </p>
                <p className="mt-0.5 text-xs text-content-muted">
                  {conPresupuesto === 0
                    ? "Aún no se ha cargado ningún presupuesto"
                    : `${conPresupuesto} ${etiquetaDimension}(s) con monto definido`}
                </p>
              </CardContent>
            </Card>
            <Card>
              <CardContent className="pt-6">
                <p className="text-sm text-content-muted">Gasto del rango</p>
                <p className="mt-1 text-2xl font-semibold tabular-nums text-content">
                  {formatMoneda(data.total_gasto)}
                </p>
                <p className="mt-0.5 text-xs text-content-muted">
                  Incluye el gasto con y sin departamento asignado
                </p>
              </CardContent>
            </Card>
            <Card>
              <CardContent className="pt-6">
                <p className="text-sm text-content-muted">Sin asignar</p>
                <p
                  className={cn(
                    "mt-1 text-2xl font-semibold tabular-nums",
                    toNumber(data.sin_asignar) > 0 ? "text-negativo" : "text-content",
                  )}
                >
                  {formatMoneda(data.sin_asignar)}
                </p>
                <p className="mt-0.5 text-xs text-content-muted">
                  {data.sin_asignar_movs.toLocaleString("es-CR")} movimiento(s) sin departamento
                  asignado
                </p>
              </CardContent>
            </Card>
          </div>
          {/* La tabla */}
          <Card>
            <CardHeader>
              <CardTitle>
                {dim.titulo} · gasto contra
                presupuesto
              </CardTitle>
              {/* El «limpiar» vive acá y no en la barra de filtros: junto al aviso de que hay un
                  filtro puesto, y sin empujar los cuatro campos a una segunda línea. */}
              {filtroActivo && (
                <p className="mt-1 flex flex-wrap items-center gap-2 text-xs text-content-muted">
                  <span>
                    Mostrando {filasVisibles.length} de {filas.length}. Los totales corresponden al
                    rango completo, no al resultado filtrado.
                  </span>
                  <button
                    type="button"
                    onClick={() => {
                      setBusca("");
                      setEstado("");
                    }}
                    className="font-medium text-accent underline"
                  >
                    Limpiar filtros
                  </button>
                </p>
              )}
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
              {agruparPor === "sede" && (
                <p className="text-sm text-content-muted">
                  El presupuesto se define por <strong>departamento</strong>, no por sede. Aquí se
                  muestra el gasto real de cada lugar, sin comparación contra un presupuesto.
                </p>
              )}
              {filas.length === 0 && toNumber(data.sin_asignar) === 0 ? (
                <EmptyState message="No hay gasto registrado en el rango seleccionado." />
              ) : filasVisibles.length === 0 && filtroActivo ? (
                <EmptyState message={`Ningún ${etiquetaDimension} coincide con el filtro.`} />
              ) : (
                <TableContainer>
                  <Table>
                    <THead>
                      <TR>
                        <TH>{dim.label}</TH>
                        <TH className="text-right">Movs</TH>
                        <TH className="text-right">Presupuesto</TH>
                        <TH className="text-right">Gasto</TH>
                        <TH className="text-right">Disponible</TH>
                        <TH className="text-right">Consumido</TH>
                        <TH>Estado</TH>
                        {agruparPor === "departamento" && <TH>Desglose por partida</TH>}
                        {agruparPor === "gerencia" && <TH />}
                      </TR>
                    </THead>
                    <TBody>
                      {filasVisibles.map((f) => (
                        <FilaDeControl
                          key={claveDeFila(f)}
                          fila={f}
                          agruparPor={agruparPor}
                          expandida={expandidas[claveDeFila(f)] === true}
                          abierta={abierta}
                          onExpandir={() =>
                            setExpandidas((prev) => ({
                              ...prev,
                              [claveDeFila(f)]: !prev[claveDeFila(f)],
                            }))
                          }
                          onAbrirPartidas={(id) => setAbierta(abierta === id ? null : id)}
                        />
                      ))}
                      {toNumber(data.sin_asignar) > 0 && !filtroActivo && (
                        <TR className="bg-negativo/5">
                          <TD>
                            <button
                              type="button"
                              onClick={() => setAbierta(abierta === "" ? null : "")}
                              className="text-left font-medium text-accent underline"
                            >
                              (sin asignar)
                            </button>
                            <span className="block text-xs text-content-muted">
                              comience aquí: ábralo y asigne el departamento de cada partida
                            </span>
                          </TD>
                          <TD className="text-right tabular-nums text-content-muted">
                            {data.sin_asignar_movs}
                          </TD>
                          <TD className="text-right">—</TD>
                          <TD className="text-right font-medium tabular-nums text-negativo">
                            {formatMonto(data.sin_asignar)}
                          </TD>
                          <TD className="text-right">—</TD>
                          <TD className="text-right">—</TD>
                          <TD>
                            <Badge tone="negativo">falta atribuir</Badge>
                          </TD>
                          {agruparPor === "departamento" && <TD>—</TD>}
                        </TR>
                      )}
                    </TBody>
                  </Table>
                </TableContainer>
              )}
            </CardContent>
          </Card>
          {/* El detalle de la fila abierta: en qué partidas, y el selector que atribuye */}
          {abierta !== null && (
            <DetallePartidas
              esSinAsignar={abierta === ""}
              titulo={
                abierta === ""
                  ? "Gasto sin departamento: en qué partidas está"
                  : `En qué gastó ${filas.find((f) => f.departamento_id === abierta)?.departamento ?? ""}`
              }
              departamentoID={abierta}
              periodoParaSubpresupuesto={hasta}
              partidas={detalle.data}
              cargando={detalle.isLoading}
              error={detalle.isError ? mensajeError(detalle.error) : ""}
              onReintentar={() => detalle.refetch()}
              departamentos={deptos.data ?? []}
              sedes={sedes.data ?? []}
              onHecho={(m) => toast.success(m)}
              onError={(m) => toast.error(m)}
            />
          )}
          <PanelPresupuesto desde={desde} hasta={hasta} />
          {/* La configuración del organigrama va al pie: se toca una vez y después casi nunca,
              mientras que los números de arriba se leen todos los días. */}
          <AdminGerencias />
          <AdminDepartamentos />
        </>
      )}
    </div>
  );
}
/**
 * La celda que muestra si el presupuesto del departamento está repartido por partida.
 *
 * `sin_repartir` negativo es lo que hay que ver: el desglose asigna más de lo que el departamento
 * tiene autorizado, y eso NO lo detecta el semáforo del consumo (el gasto todavía no llegó).
 */
/**
 * La clave de una fila. Agrupando por gerencia no hay `departamento_id` —la fila ES la gerencia—,
 * y la fila de «sin gerencia» no tiene id de ninguna clase: se cae al nombre, que el servidor
 * garantiza único dentro de la empresa.
 */
function claveDeFila(f: FilaControl): string {
  return f.departamento_id !== "" ? f.departamento_id : f.gerencia_id !== "" ? f.gerencia_id : f.gerencia;
}
/**
 * Una fila del control, que sirve para los tres niveles: gerencia, departamento y departamento
 * dentro de una gerencia.
 *
 * Es UN componente y no tres porque las columnas son las mismas y los números se leen comparando
 * entre niveles: si la fila de la gerencia formateara el consumo distinto de la de su
 * departamento, nadie podría ver de un vistazo cuál de las dos arrastra a la otra.
 *
 * El clic hace cosas distintas según el nivel, y por una razón: una gerencia no tiene partidas
 * propias —su gasto está en sus departamentos—, así que al tocarla se despliegan sus áreas. Un
 * departamento sí las tiene, y al tocarlo se abre el detalle de sus partidas.
 */
function FilaDeControl({
  fila,
  agruparPor,
  expandida,
  abierta,
  onExpandir,
  onAbrirPartidas,
  esHijo = false,
}: {
  fila: FilaControl;
  agruparPor: AgruparControlPor;
  expandida: boolean;
  abierta: string | null;
  onExpandir: () => void;
  onAbrirPartidas: (id: string) => void;
  esHijo?: boolean;
}) {
  const esGerencia = agruparPor === "gerencia" && !esHijo;
  const hijos = fila.hijos ?? [];
  const nombre = esGerencia ? fila.gerencia : fila.departamento;
  return (
    <>
      <TR className={cn(esGerencia && "bg-surface-muted/40", esHijo && "bg-surface")}>
        <TD>
          <div className={cn("flex items-center gap-2", esHijo && "pl-6")}>
            {esGerencia ? (
              <button
                type="button"
                onClick={onExpandir}
                className="flex items-center gap-2 text-left font-semibold text-content"
                aria-expanded={expandida}
              >
                <span
                  className={cn(
                    "inline-block text-xs text-content-muted transition-transform",
                    expandida && "rotate-90",
                  )}
                  aria-hidden
                >
                  ▶
                </span>
                {nombre}
                <span className="text-xs font-normal text-content-muted">
                  ({hijos.length} departamento{hijos.length === 1 ? "" : "s"})
                </span>
              </button>
            ) : (
              <button
                type="button"
                onClick={() => onAbrirPartidas(fila.departamento_id)}
                className={cn(
                  "text-left underline",
                  esHijo ? "text-content" : "font-medium text-accent",
                  abierta === fila.departamento_id && "font-semibold text-accent",
                )}
              >
                {nombre}
              </button>
            )}
          </div>
        </TD>
        <TD className="text-right tabular-nums text-content-muted">{fila.movs}</TD>
        <TD className="text-right tabular-nums">
          {fila.presupuesto === "" ? "—" : formatMonto(fila.presupuesto)}
          {/* CUÁNTOS MESES CUBRE. Sin esto, un presupuesto de 3 meses se lee como si fuera el del
              rango entero, que es de donde salía el «658 %»: nueve meses de gasto entre tres de
              presupuesto. */}
          {fila.presupuesto !== "" && fila.meses_sin_presupuesto > 0 && (
            <span className="block text-[11px] font-normal text-content-muted">
              Cubre {fila.meses_con_presupuesto} de{" "}
              {fila.meses_con_presupuesto + fila.meses_sin_presupuesto} mes(es)
            </span>
          )}
        </TD>
        <TD className="text-right font-medium tabular-nums">
          {/* Con cobertura parcial se muestra el gasto COMPARABLE, que es el que se divide entre
              el presupuesto de la columna anterior; el total del rango va debajo para que no se
              pierda. */}
          {fila.presupuesto !== "" && fila.meses_sin_presupuesto > 0 ? (
            <>
              {formatMonto(fila.gasto_comparable)}
              <span className="block text-[11px] font-normal text-content-muted">
                {formatMonto(fila.gasto)} en todo el rango
              </span>
            </>
          ) : (
            formatMonto(fila.gasto)
          )}
        </TD>
        <TD
          className={cn(
            "text-right tabular-nums",
            fila.disponible !== "" && toNumber(fila.disponible) < 0
              ? "font-medium text-negativo"
              : "",
          )}
        >
          {fila.disponible === "" ? "—" : formatMonto(fila.disponible)}
        </TD>
        <TD className="text-right tabular-nums">
          {fila.consumido_pct === "" ? "—" : `${fila.consumido_pct} %`}
        </TD>
        <TD>
          <Badge tone={TONO_ESTADO[fila.estado] ?? "neutral"}>
            {ETIQUETA_ESTADO_CORTA[fila.estado] ?? fila.estado}
          </Badge>
        </TD>
        {agruparPor === "departamento" && (
          <TD>
            <CeldaDesglose fila={fila} />
          </TD>
        )}
        {agruparPor === "gerencia" && <TD />}
      </TR>
      {/* Los departamentos de la gerencia, desplegados. Llegaron en la MISMA respuesta que su
          madre: pedirlos aparte podría traer otro total y entonces ninguna de las dos lecturas
          sirve. */}
      {esGerencia &&
        expandida &&
        (hijos.length === 0 ? (
          <TR className="bg-surface">
            <TD colSpan={8}>
              <span className="pl-6 text-sm text-content-muted">
                Esta gerencia no tiene departamentos atribuidos.
              </span>
            </TD>
          </TR>
        ) : (
          hijos.map((h) => (
            <FilaDeControl
              key={claveDeFila(h)}
              fila={h}
              agruparPor={agruparPor}
              expandida={false}
              abierta={abierta}
              onExpandir={() => undefined}
              onAbrirPartidas={onAbrirPartidas}
              esHijo
            />
          ))
        ))}
    </>
  );
}
function CeldaDesglose({ fila }: { fila: FilaControl }) {
  if (fila.subpresupuestos === 0) {
    return (
      <span className="text-xs text-content-muted">
        {fila.presupuesto === "" ? "—" : "Sin desglosar"}
      </span>
    );
  }
  const sobra = toNumber(fila.sin_repartir);
  return (
    <div className="flex flex-col gap-0.5">
      <span className="text-xs text-content">
        {fila.subpresupuestos} partida(s) · {formatMonto(fila.suma_subpresupuestos)}
      </span>
      <span className={cn("text-xs tabular-nums", sobra < 0 ? "font-medium text-negativo" : "text-content-muted")}>
        {sobra < 0
          ? `reparte ${formatMonto(String(Math.abs(sobra)))} de más`
          : `queda ${formatMonto(fila.sin_repartir)} sin repartir`}
      </span>
    </div>
  );
}
/** El detalle de una fila: sus partidas, con filtro propio y el subpresupuesto de cada una. */
function DetallePartidas({
  esSinAsignar,
  titulo,
  departamentoID,
  periodoParaSubpresupuesto,
  partidas,
  cargando,
  error,
  onReintentar,
  departamentos,
  sedes,
  onHecho,
  onError,
}: {
  esSinAsignar: boolean;
  titulo: string;
  departamentoID: string;
  periodoParaSubpresupuesto: string;
  partidas: GastoPartidaDimension[] | undefined;
  cargando: boolean;
  error: string;
  onReintentar: () => void;
  departamentos: { id: string; nombre: string }[];
  sedes: { id: string; nombre: string }[];
  onHecho: (msg: string) => void;
  onError: (msg: string) => void;
}) {
  const [busca, setBusca] = useState("");
  const [estado, setEstado] = useState("");
  const lista = partidas ?? [];
  const visibles = useMemo(() => {
    const t = normalizar(busca.trim());
    return lista.filter(
      (p) =>
        (t === "" ||
          normalizar(p.clasificacion).includes(t) ||
          normalizar(p.concepto).includes(t)) &&
        (estado === "" || p.estado === estado),
    );
  }, [lista, busca, estado]);
  const filtroActivo = busca.trim() !== "" || estado !== "";
  return (
    <Card>
      <CardHeader>
        <CardTitle>{titulo}</CardTitle>
      </CardHeader>
      <CardContent>
        <p className="mb-3 text-sm text-content-muted">
          {esSinAsignar ? (
            <>
              Asigne el departamento (y la sede) de cada partida:{" "}
              <strong>queda atribuida toda su historia y todo su futuro</strong>, sin reclasificar ni
              volver a importar nada. Para la excepción de un movimiento puntual se usa la pantalla
              de{" "}
              <Link to="/clasificar" className="font-medium text-accent underline">
                Clasificar
              </Link>
              .
            </>
          ) : (
            "«De dónde salió» dice si la atribución la escribió alguien en el movimiento, si la heredó de la factura de CxP o si viene del default de la partida — que es donde hay que corregirla. En «Subpresupuesto» se le fija a cada partida cuánto puede gastar."
          )}
        </p>
        {lista.length > 8 && (
          <div className="mb-3 flex flex-wrap items-start gap-3">
            <div className="w-56">
              <Input
                label="Buscar partida"
                value={busca}
                onChange={(e) => setBusca(e.target.value)}
                placeholder="Combustible"
              />
            </div>
            {!esSinAsignar && (
              <div className="w-48">
                <Select
                  label="Estado"
                  value={estado}
                  onChange={(e) => setEstado(e.target.value)}
                  options={FILTROS_ESTADO.map((f) => ({ value: f.id, label: f.label }))}
                />
              </div>
            )}
            {/* El conteo se alinea con los campos por un label invisible: sin él quedaba pegado al
                borde de arriba, que es lo que hacía ver la barra torcida. El «quitar» va como enlace
                y no como botón para que no empuje los campos a una segunda línea. */}
            <div className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-transparent" aria-hidden="true">
                &nbsp;
              </span>
              <div className="flex h-10 items-center gap-2 text-sm text-content-muted">
                <span>
                  {filtroActivo
                    ? `${visibles.length} de ${lista.length}`
                    : `${lista.length} partidas`}
                </span>
                {filtroActivo && (
                  <button
                    type="button"
                    onClick={() => {
                      setBusca("");
                      setEstado("");
                    }}
                    className="font-medium text-accent underline"
                  >
                    quitar
                  </button>
                )}
              </div>
            </div>
          </div>
        )}
        {cargando && <LoadingState label="Buscando las partidas…" />}
        {error !== "" && <ErrorState message={error} onRetry={onReintentar} />}
        {partidas && lista.length === 0 && (
          <EmptyState message="No hay gasto en esta agrupación durante el rango." />
        )}
        {partidas && lista.length > 0 && visibles.length === 0 && (
          <EmptyState message="Ninguna partida calza con el filtro." />
        )}
        {visibles.length > 0 && (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Partida</TH>
                  <TH className="text-right">Movs</TH>
                  <TH className="text-right">Gasto</TH>
                  {/* «Cuándo»: el total del rango no distingue una partida que viene cayendo de una
                      que viene subiendo, y es lo primero que se pregunta al mirar un gasto. */}
                  <TH>Cuándo</TH>
                  {esSinAsignar ? (
                    <TH>Asignar a</TH>
                  ) : (
                    <>
                      <TH className="text-right">Subpresupuesto</TH>
                      <TH className="text-right">Disponible</TH>
                      <TH>Estado</TH>
                      <TH>De dónde salió</TH>
                    </>
                  )}
                </TR>
              </THead>
              <TBody>
                {visibles.map((p) => (
                  <TR key={`${p.clasificacion_id}-${p.concepto}-${p.clasificacion}-${p.origen}`}>
                    <TD>
                      <span className="font-medium text-content">{p.clasificacion}</span>
                      <span className="block text-xs text-content-muted">{p.concepto}</span>
                    </TD>
                    <TD className="text-right tabular-nums">{p.movs}</TD>
                    <TD className="text-right font-medium tabular-nums">{formatMonto(p.gasto)}</TD>
                    <TD>
                      <CuandoSeGasto meses={p.meses} pico={p.mes_pico ?? ""} />
                    </TD>
                    {esSinAsignar ? (
                      <TD>
                        <AsignarPartida
                          clasificacionID={p.clasificacion_id}
                          clasificacion={p.clasificacion}
                          departamentos={departamentos}
                          sedes={sedes}
                          departamentoActual={p.partida_departamento_id}
                          sedeActual={p.partida_sede_id}
                          origen={p.origen}
                          origenLegible={p.origen_legible}
                          movs={p.movs}
                          abiertoDeEntrada
                          onHecho={onHecho}
                          onError={onError}
                        />
                      </TD>
                    ) : (
                      <>
                        <TD className="text-right">
                          <SubpresupuestoDePartida
                            departamentoID={departamentoID}
                            partida={p}
                            periodo={periodoParaSubpresupuesto}
                            onHecho={onHecho}
                            onError={onError}
                          />
                        </TD>
                        <TD
                          className={cn(
                            "text-right tabular-nums",
                            p.disponible !== "" && toNumber(p.disponible) < 0
                              ? "font-medium text-negativo"
                              : "",
                          )}
                        >
                          {p.disponible === "" ? "—" : formatMonto(p.disponible)}
                        </TD>
                        <TD>
                          <Badge tone={TONO_ESTADO[p.estado] ?? "neutral"}>
                            {ETIQUETA_ESTADO[p.estado] ?? p.estado}
                          </Badge>
                        </TD>
                        <TD>
                          {/* La atribución tiene que poder CORREGIRSE acá, no solo fijarse una
                              vez. La operación cambia —un rubro pasa de un área a otra— y hasta
                              ahora el selector solo existía en «sin asignar», así que una partida
                              ya atribuida quedaba congelada aunque el endpoint siempre permitió
                              cambiarla. */}
                          <AsignarPartida
                            clasificacionID={p.clasificacion_id}
                            clasificacion={p.clasificacion}
                            departamentos={departamentos}
                            sedes={sedes}
                            departamentoActual={p.partida_departamento_id}
                            sedeActual={p.partida_sede_id}
                            origen={p.origen}
                            origenLegible={p.origen_legible}
                            movs={p.movs}
                            onHecho={onHecho}
                            onError={onError}
                          />
                        </TD>
                      </>
                    )}
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
        )}
      </CardContent>
    </Card>
  );
}
/**
 * El monto que esta partida puede gastar dentro del departamento.
 *
 * Se fija en el MES elegido arriba («Hasta»), no en todo el rango: un presupuesto es de un mes, y
 * repartir un rango de seis meses en una sola línea no diría en cuál de los seis se puede gastar.
 * El monto que se muestra sí es el del rango completo, porque es contra eso que se compara el gasto.
 */
/** «set 26» — el mes en la forma corta que cabe debajo de una barra. */
function mesCorto(periodo: string): string {
  const largo = etiquetaPeriodo(periodo); // «Setiembre 2026»
  const [nombre, anio] = largo.split(" ");
  if (!nombre || !anio) return periodo;
  return `${nombre.slice(0, 3).toLowerCase()} ${anio.slice(-2)}`;
}
/**
 * La forma del gasto de una partida a lo largo del rango.
 *
 * Es la respuesta a «¿y en qué mes?», que el total de la fila no podía dar: con el rango en un solo
 * número, una partida que viene CAYENDO (1,7 M → 1,1 M → 294 K) y una que viene SUBIENDO
 * (153 K → 247 K → 313 K) se ven exactamente igual, y son dos problemas opuestos.
 *
 * Barras y no columnas por mes: el rango llega a 12 meses y doce columnas más no caben en una tabla
 * que ya tiene siete. La barra se lee de un vistazo —dónde está el bulto— y el detalle exacto de
 * cada mes va en el `title`, que es donde se consulta un número puntual.
 *
 * La altura es relativa al mes MÁS ALTO de esa partida, no al de la tabla: lo que importa acá es
 * cómo se reparte ESTE gasto, no compararlo contra el de otra partida que puede ser mil veces mayor.
 */
function CuandoSeGasto({ meses, pico }: { meses: GastoMes[]; pico: string }) {
  if (!meses || meses.length === 0) return <span className="text-xs text-content-muted">—</span>;
  // Un solo mes: no hay forma que mostrar y una barra sola engaña (se vería siempre «llena»).
  if (meses.length === 1) {
    return <span className="whitespace-nowrap text-xs text-content-muted">{mesCorto(meses[0]!.periodo)}</span>;
  }
  const valores = meses.map((m) => Math.abs(toNumber(m.gasto)));
  const mayor = Math.max(...valores);
  const detalle = meses
    .map((m, i) => `${mesCorto(m.periodo)}: ${formatMonto(m.gasto)} (${m.movs} mov.)${valores[i] === mayor ? " ← el más alto" : ""}`)
    .join("\n");
  return (
    <div className="whitespace-nowrap" title={detalle}>
      <div className="flex h-7 items-end gap-[2px]">
        {meses.map((m, i) => {
          // Mínimo visible: un mes con poco gasto no puede verse igual que uno SIN gasto.
          const alto = mayor > 0 ? Math.max(3, Math.round((valores[i]! / mayor) * 26)) : 3;
          const esPico = m.periodo === pico;
          return (
            <span
              key={m.periodo}
              style={{ height: `${alto}px` }}
              className={cn("w-[6px] rounded-sm", esPico ? "bg-accent" : "bg-accent/30")}
            />
          );
        })}
      </div>
      <span className="mt-0.5 block text-[10.5px] text-content-muted">
        {pico ? `pico ${mesCorto(pico)}` : `${meses.length} meses`}
      </span>
    </div>
  );
}
function SubpresupuestoDePartida({
  departamentoID,
  partida,
  periodo,
  onHecho,
  onError,
}: {
  departamentoID: string;
  partida: GastoPartidaDimension;
  periodo: string;
  onHecho: (msg: string) => void;
  onError: (msg: string) => void;
}) {
  const guardar = useGuardarPresupuesto();
  const borrar = useBorrarPresupuesto();
  const [editando, setEditando] = useState(false);
  const [monto, setMonto] = useState("");
  // Sin partida (movimientos sin clasificar) no hay a qué ponerle un subpresupuesto.
  if (partida.clasificacion_id === "") {
    return <span className="text-xs text-content-muted">hay que clasificarlo primero</span>;
  }
  if (!editando) {
    return (
      <button
        type="button"
        onClick={() => {
          setMonto(partida.subpresupuesto === "" ? "" : partida.subpresupuesto);
          setEditando(true);
        }}
        className={cn(
          "tabular-nums underline",
          partida.subpresupuesto === "" ? "text-xs text-content-muted" : "font-medium text-accent",
        )}
      >
        {partida.subpresupuesto === "" ? "fijar" : formatMonto(partida.subpresupuesto)}
      </button>
    );
  }
  function enviar() {
    if (monto.trim() === "") {
      onError("Indique el monto o elimine el subpresupuesto.");
      return;
    }
    guardar.mutate(
      {
        departamento_id: departamentoID,
        clasificacion_id: partida.clasificacion_id,
        periodo,
        monto: montoParaApi(monto),
      },
      {
        onSuccess: () => {
          onHecho(`«${partida.clasificacion}» quedó con su tope en ${etiquetaPeriodo(periodo)}.`);
          setEditando(false);
        },
        onError: (err) => onError(mensajeError(err)),
      },
    );
  }
  return (
    <div className="flex items-center justify-end gap-1">
      <div className="w-28">
        <Input
          aria-label={`Subpresupuesto de ${partida.clasificacion}`}
          value={monto}
          onChange={(e) => setMonto(e.target.value)}
          inputMode="decimal"
          placeholder="500 000"
        />
      </div>
      <Button size="sm" onClick={enviar} loading={guardar.isPending}>
        OK
      </Button>
      {partida.subpresupuesto !== "" && (
        <Button
          size="sm"
          variant="ghost"
          loading={borrar.isPending}
          onClick={() =>
            borrar.mutate(
              {
                departamento_id: departamentoID,
                periodo,
                clasificacion_id: partida.clasificacion_id,
              },
              {
                onSuccess: () => {
                  onHecho(`«${partida.clasificacion}» quedó sin tope propio.`);
                  setEditando(false);
                },
                onError: (err) => onError(mensajeError(err)),
              },
            )
          }
        >
          Quitar
        </Button>
      )}
      <Button size="sm" variant="ghost" onClick={() => setEditando(false)}>
        Cancelar
      </Button>
    </div>
  );
}
/**
 * El selector que atribuye una partida.
 *
 * El id de la clasificación viene ahora en la respuesta del control. Antes se resolvía por
 * (concepto, nombre) contra el catálogo completo, que además fallaba con dos partidas homónimas en
 * conceptos distintos.
 */
function AsignarPartida({
  clasificacionID,
  clasificacion,
  departamentos,
  sedes,
  departamentoActual,
  sedeActual,
  origen,
  origenLegible,
  movs,
  abiertoDeEntrada = false,
  onHecho,
  onError,
}: {
  clasificacionID: string;
  clasificacion: string;
  departamentos: { id: string; nombre: string }[];
  sedes: { id: string; nombre: string }[];
  /** El default que HOY tiene la partida. Hace falta para precargar y para no borrar nada. */
  departamentoActual: string;
  sedeActual: string;
  origen: OrigenDimension;
  origenLegible: string;
  movs: number;
  /** En «sin asignar» el selector se muestra directo; en las demás tablas hay que pedirlo. */
  abiertoDeEntrada?: boolean;
  onHecho: (msg: string) => void;
  onError: (msg: string) => void;
}) {
  const asignar = useAsignarDimensionesPartida();
  const [editando, setEditando] = useState(abiertoDeEntrada);
  // Se precargan los DOS. El endpoint escribe `departamento_id` y `sede_id` juntos, así que
  // guardar con la sede vacía se la BORRARÍA a la partida sin que nadie lo haya pedido.
  const [deptoID, setDeptoID] = useState(departamentoActual);
  const [sedeID, setSedeID] = useState(sedeActual);
  // Sin partida no hay nada que atribuir: pasa con «(sin clasificar)», que es un movimiento sin
  // partida todavía. Ahí el trabajo es clasificarlo, no atribuirlo.
  if (clasificacionID === "") {
    return (
      <span className="text-xs text-content-muted">
        primero hay que clasificar este movimiento
      </span>
    );
  }
  if (!editando) {
    return (
      <div className="flex items-center gap-2">
        <span className="text-xs text-content-muted">{origenLegible}</span>
        <button
          type="button"
          className="text-xs text-accent underline"
          onClick={() => {
            setDeptoID(departamentoActual);
            setSedeID(sedeActual);
            setEditando(true);
          }}
        >
          cambiar
        </button>
      </div>
    );
  }
  function guardar(vaciar = false) {
    const depto = vaciar ? "" : deptoID;
    const sede = vaciar ? "" : sedeID;
    if (!vaciar && !depto && !sede) {
      onError("Seleccione un departamento o una sede. Para dejarla sin atribuir, use «Quitar».");
      return;
    }
    asignar.mutate(
      { clasificacionId: clasificacionID, departamento_id: depto, sede_id: sede },
      {
        onSuccess: (r) => {
          const n = r.movimientos_afectados.toLocaleString("es-CR");
          onHecho(
            vaciar
              ? `«${clasificacion}» quedó sin atribuir: ${n} movimiento(s) vuelven a «sin asignar».`
              : `«${clasificacion}» quedó atribuida: ${n} movimiento(s), incluida su historia.`,
          );
          if (!abiertoDeEntrada) setEditando(false);
        },
        onError: (err) => onError(mensajeError(err)),
      },
    );
  }
  const yaAtribuida = departamentoActual !== "" || sedeActual !== "";
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-end gap-2">
        <Select
          aria-label={`Departamento de ${clasificacion}`}
          value={deptoID}
          onChange={(e) => setDeptoID(e.target.value)}
          options={[
            { value: "", label: "— departamento —" },
            ...departamentos.map((d) => ({ value: d.id, label: d.nombre })),
          ]}
          className="min-w-40"
        />
        <Select
          aria-label={`Sede de ${clasificacion}`}
          value={sedeID}
          onChange={(e) => setSedeID(e.target.value)}
          options={[
            { value: "", label: "— sede —" },
            ...sedes.map((s) => ({ value: s.id, label: s.nombre })),
          ]}
          className="min-w-36"
        />
        <Button size="sm" onClick={() => guardar()} loading={asignar.isPending}>
          {yaAtribuida ? "Cambiar" : "Asignar"}
        </Button>
        {yaAtribuida && (
          <Button size="sm" variant="ghost" onClick={() => guardar(true)} loading={asignar.isPending}>
            Quitar
          </Button>
        )}
        {!abiertoDeEntrada && (
          <Button size="sm" variant="ghost" onClick={() => setEditando(false)}>
            Cancelar
          </Button>
        )}
      </div>
      {/* Cambiar el default de la PARTIDA no mueve los movimientos que tienen la atribución
          escrita encima. Decirlo acá evita el peor final: cambiar, ver que la fila sigue igual, y
          concluir que el sistema no guardó. */}
      {(origen === "MOVIMIENTO" || origen === "FACTURA") && (
        <span className="text-xs text-pendiente">
          {origen === "MOVIMIENTO"
            ? `Ojo: la atribución de estos ${movs} movimiento(s) está escrita en el movimiento, así que cambiar el default de la partida no los va a mover. Eso se corrige en Clasificar.`
            : `Ojo: estos ${movs} movimiento(s) heredan la atribución de su factura de CxP, así que cambiar el default de la partida no los va a mover.`}
        </span>
      )}
    </div>
  );
}
/** El año de hoy, para proponer el que se está presupuestando. */
function anioDeHoy(): string {
  return String(new Date().getFullYear());
}
/** El panel para cargar el presupuesto: el total del departamento y su desglose. */
function PanelPresupuesto({ desde, hasta }: { desde: string; hasta: string }) {
  const toast = useToast();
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
          carga desde el detalle de cada departamento, arriba.
        </p>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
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
        {cuantosSub > 0 && (
          <label className="flex w-fit items-center gap-2 text-sm text-content-muted">
            <input
              type="checkbox"
              checked={soloTotales}
              onChange={(e) => setSoloTotales(e.target.checked)}
              className="h-4 w-4 rounded border-border"
            />
            Ver solo los totales por departamento (esconder los {cuantosSub} desglose(s) por partida)
          </label>
        )}
        {visibles.length > 0 && (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Departamento</TH>
                  <TH>Partida</TH>
                  <TH>Mes</TH>
                  <TH className="text-right">Monto</TH>
                  <TH className="text-right">Quitar</TH>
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
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
        )}
        {lineas.data && lineas.data.length === 0 && (
          <p className="text-sm text-content-muted">
            Todavía no hay presupuesto cargado para este rango.
          </p>
        )}
      </CardContent>
    </Card>
  );
}
