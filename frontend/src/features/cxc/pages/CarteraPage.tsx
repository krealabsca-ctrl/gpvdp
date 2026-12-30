/**
 * CxC — Cartera (/cxc/cartera). La pantalla de trabajo del módulo.
 *
 * Dos cosas heredadas de lo que ya funciona en el ERP:
 *   · El encabezado mide LO FILTRADO (contratos · saldo · vencido · por vencer), no el
 *     universo: es el patrón que aprobamos en la hoja de trabajo de Bancos.
 *   · Los filtros se resuelven en el SERVIDOR. Con 70 000 contratos, filtrar en el
 *     navegador no es una opción.
 *
 * El saldo, los días de mora y el tramo no son columnas guardadas: los deriva el
 * servidor de los cargos abiertos de cada contrato.
 */

import { useEffect, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import {
  Badge,
  Button,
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
import type { BadgeTone } from "@/components/ui";
import { cn } from "@/lib/cn";
import { formatFecha, formatMoneda, MESES, toNumber } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { aQuienSeLeQuita, textoDelBoton } from "@/features/cxc/repartoCartera";
import {
  useAsignarGestor,
  useCartera,
  useCatalogosCxc,
  useGestores,
  useRepartirCartera,
} from "@/features/cxc/hooks";
import { useTienePermiso } from "@/features/auth/permisos";
import { CorregirContratoDialog } from "@/features/cxc/components/CorregirContratoDialog";
import { SaldoDelOrigen } from "@/features/cxc/components/SaldoDelOrigen";
import { esQuincenal } from "@/features/cxc/cuotaQuincenal";
import {
  alternar,
  laPaginaEstaMarcada,
  marcarLaPagina,
  quitarLaPagina,
} from "@/features/cxc/seleccionContratos";
import type { ContratoCxc } from "@/api/cxc";

const PAGE_SIZE = 50;

/** Tono del tramo según cuánto pesa la mora. El código del tramo lo manda el servidor. */
function tonoTramo(dias: number, cargos: number): BadgeTone {
  if (cargos === 0) return "neutral";
  if (dias <= 0) return "positivo";
  if (dias <= 30) return "pendiente";
  return "negativo";
}

function etiquetaMora(c: ContratoCxc): string {
  if (c.cargos_abiertos === 0) return "sin saldo";
  if (c.dias_mora_max <= 0) return "al día";
  return `${c.dias_mora_max} días`;
}

export function CarteraPage() {
  const navigate = useNavigate();
  // `?en_revision=1` deja entrar directo a los contratos apartados. Es el mismo patrón del
  // `?abierta=true` del tablero de CxP: cada número de otra pantalla tiene que poder traer sus
  // filas, si no el aviso «2.451 no pueden generar» es un dato que no lleva a ninguna parte.
  const [params] = useSearchParams();

  const [qInput, setQInput] = useState("");
  const [q, setQ] = useState("");
  const [sedeId, setSedeId] = useState("");
  const [modalidadId, setModalidadId] = useState("");
  const [formaPagoId, setFormaPagoId] = useState("");
  const [asociacionId, setAsociacionId] = useState("");
  const [conSaldo, setConSaldo] = useState(false);
  const [soloVencido, setSoloVencido] = useState(false);
  const [enRevision, setEnRevision] = useState(params.get("en_revision") === "1");
  const [noCuadra, setNoCuadra] = useState(params.get("no_cuadra_origen") === "1");
  // Contrato que se está corrigiendo (null = diálogo cerrado).
  const [corrigiendo, setCorrigiendo] = useState<ContratoCxc | null>(null);
  // Filtro por dueño: "" = todos, "sin" = los que no tienen, o el id de un gestor.
  // Puede llegar puesto desde Gestores («Ver y repartir su cartera»): sin esto, quien quiere
  // reasignar parte de la cartera de alguien tiene que acordarse de que el filtro existe y
  // buscarlo entre los once de la fila.
  const [gestorFiltro, setGestorFiltro] = useState(params.get("gestor_id") ?? "");
  const [tipoServicio, setTipoServicio] = useState("");
  const [tramo, setTramo] = useState("");
  // Año y mes de «hasta cuándo está pagado». Van como texto porque salen de un <select>; al
  // armar el filtro se convierten, y lo vacío queda fuera.
  const [ppAnio, setPpAnio] = useState("");
  const [ppMes, setPpMes] = useState("");
  // «Mi cartera» es ESTA pantalla con el filtro puesto en uno mismo, no una pantalla aparte:
  // así se conservan la búsqueda, los filtros y el orden que ya existen acá. El id propio llega
  // con el catálogo de gestores, así que la persona no tiene que buscarse en una lista.
  const quiereLaMia = params.get("mio") === "1";
  // A quién se le pasa lo filtrado. Vive aparte del filtro: uno dice QUÉ se ve, el otro A QUIÉN va.
  const [gestorDestino, setGestorDestino] = useState("");
  // Segundo clic para los lotes grandes.
  const [confirmando, setConfirmando] = useState(false);
  // Los contratos marcados a mano, por NÚMERO. Se vacían al cambiar de filtro o de página
  // (abajo): el botón habla de «los marcados» y asignar lo que no está a la vista es
  // exactamente el error que nadie detecta.
  const [marcados, setMarcados] = useState<string[]>([]);
  // Cuántos se pidieron en la última asignación. Hace falta para poder decir «N ya eran de esa
  // persona»: después de asignar, las marcas se limpian y el conteo del botón ya no sirve.
  const [pedidos, setPedidos] = useState(0);
  const [orden, setOrden] = useState("");
  const [page, setPage] = useState(1);

  useEffect(() => {
    const t = setTimeout(() => setQ(qInput.trim()), 300);
    return () => clearTimeout(t);
  }, [qInput]);
  useEffect(() => {
    setPage(1);
    setMarcados([]);
  }, [q, sedeId, modalidadId, formaPagoId, asociacionId, conSaldo, soloVencido, enRevision, noCuadra, gestorFiltro, orden, tipoServicio, tramo, ppAnio, ppMes]);
  useEffect(() => {
    setMarcados([]);
  }, [page]);

  // UN solo objeto de filtros: el mismo que mide el encabezado y el que trae las filas.
  const filtros = {
    ...(q ? { q } : {}),
    ...(sedeId ? { sede_id: sedeId } : {}),
    ...(modalidadId ? { modalidad_id: modalidadId } : {}),
    ...(formaPagoId ? { forma_pago_id: formaPagoId } : {}),
    ...(asociacionId ? { asociacion_id: asociacionId } : {}),
    ...(conSaldo ? { con_saldo: true } : {}),
    ...(soloVencido ? { solo_vencido: true } : {}),
    ...(enRevision ? { en_revision: true } : {}),
    ...(noCuadra ? { no_cuadra_origen: true } : {}),
    ...(gestorFiltro === "sin" ? { sin_gestor: true } : gestorFiltro ? { gestor_id: gestorFiltro } : {}),
    ...(tipoServicio ? { tipo_servicio: tipoServicio } : {}),
    ...(tramo ? { tramo } : {}),
    ...(ppAnio ? { proximo_pago_anio: Number(ppAnio) } : {}),
    ...(ppMes ? { proximo_pago_mes: Number(ppMes) } : {}),
    ...(orden ? { orden } : {}),
  };
  // LOS CONTEOS DE LOS SELECTORES SE PIDEN CON LOS MISMOS FILTROS que la lista. Sin esto, el
  // desplegable contaba toda la empresa: con la cartera de una gestora a la vista ofrecía
  // «Descuento por Asociación Solidarista (4 748)» cuando ella tenía 3 (23-dic-2026).
  const catalogos = useCatalogosCxc(filtros);
  const carteraQ = useCartera({ ...filtros, page, page_size: PAGE_SIZE });
  const gestoresQ = useGestores();
  const asignar = useAsignarGestor();
  const repartir = useRepartirCartera();
  const puede = useTienePermiso();
  const miGestor = gestoresQ.data?.mi_gestor_id ?? "";
  useEffect(() => {
    if (quiereLaMia && miGestor) setGestorFiltro(miGestor);
  }, [quiereLaMia, miGestor]);

  const cat = catalogos.data;
  const items = carteraQ.data?.items ?? [];
  const total = carteraQ.data?.total ?? 0;
  const r = carteraQ.data?.resumen;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  // DOS PERMISOS, NO UNO (mig 0146). Marcar contratos y pasárselos a alguien es trabajo de
  // supervisión; pasarle de un clic TODO lo que el filtro muestra mueve cientos de contratos
  // —los de otros gestores incluidos— y el sistema no guarda el dueño anterior.
  const puedeAsignar = puede("cxc.asignar_gestor");
  const puedeRepartir = puede("cxc.repartir_cartera");
  const numerosDeLaPagina = items.map((c) => c.numero);
  // Cuántos contratos toca el botón: los marcados mandan sobre el filtro.
  const aAsignar = marcados.length > 0 ? marcados.length : total;
  // Quién va a perder contratos, y cómo se llama el botón. Las dos decisiones viven en
  // features/cxc/repartoCartera.ts, con sus pruebas: pisar a un gestor no se deshace, así que
  // el aviso y el verbo no pueden depender de que nadie toque este JSX.
  const quita = aQuienSeLeQuita({
    marcados: marcados.length,
    conGestor: r?.con_gestor ?? 0,
    nombreDelFiltro:
      gestorFiltro && gestorFiltro !== "sin"
        ? (gestoresQ.data?.items ?? []).find((g) => g.id === gestorFiltro)?.nombre
        : "",
  });
  const yaTienenDuenio = quita.cuantos;
  const duenioFiltrado = quita.nombre;
  const esReasignar = quita.esReasignar;
  const mutando = asignar.isPending || repartir.isPending;
  const ultima = marcados.length > 0 ? asignar : repartir;
  const opciones = (lista: { id: string; nombre: string; contratos: number }[] | undefined, todos: string) => [
    { value: "", label: todos },
    ...(lista ?? []).map((x) => ({
      value: x.id,
      label: x.contratos > 0 ? `${x.nombre} (${x.contratos.toLocaleString("es-CR")})` : x.nombre,
    })),
  ];

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Cartera por cobrar"
        description="Cada período de cada contrato es un cargo con su vencimiento. El saldo y la mora se derivan de los cargos abiertos."
        actions={
          <Button variant="secondary" onClick={() => navigate("/cxc/importar")}>
            Importar cartera
          </Button>
        }
      />

      {/* Resumen de LO FILTRADO: si cambia un filtro, estas cifras se mueven con la lista. */}
      <div className="flex flex-wrap items-start gap-x-8 gap-y-3 rounded-xl border border-border bg-surface-raised px-4 py-3 shadow-card">
        <Cifra etiqueta="Contratos" valor={r ? r.contratos.toLocaleString("es-CR") : "—"} nota="en el filtro" />
        <Cifra
          etiqueta="Con saldo"
          valor={r ? r.con_saldo.toLocaleString("es-CR") : "—"}
          nota={r && r.contratos > 0 ? `${Math.round((r.con_saldo / r.contratos) * 100)} % de la selección` : undefined}
        />
        <Cifra etiqueta="Saldo" valor={r ? formatMoneda(r.saldo) : "—"} tono="negativo" nota="todo lo que deben" />
        <Cifra etiqueta="Vencido" valor={r ? formatMoneda(r.vencido) : "—"} tono="negativo" nota="ya exigible" />
        <Cifra etiqueta="Por vencer" valor={r ? formatMoneda(r.por_vencer) : "—"} nota="todavía no vence" />
        <Cifra etiqueta="Cargos abiertos" valor={r ? r.cargos_abiertos.toLocaleString("es-CR") : "—"} nota="partidas sin saldar" />
        {carteraQ.isFetching && <span className="ml-auto self-center text-xs text-accent">actualizando…</span>}
      </div>

      {/* Filtros */}
      <div className="flex flex-wrap items-end gap-3">
        <Input
          label="Buscar"
          value={qInput}
          onChange={(e) => setQInput(e.target.value)}
          placeholder="Contrato, cédula o cliente…"
          className="min-w-56"
        />
        <Select label="Sede" value={sedeId} onChange={(e) => setSedeId(e.target.value)} options={opciones(cat?.sedes, "Todas las sedes")} className="min-w-48" />
        <Select label="Modalidad" value={modalidadId} onChange={(e) => setModalidadId(e.target.value)} options={opciones(cat?.modalidades, "Todas")} className="min-w-40" />
        <Select label="Forma de pago" value={formaPagoId} onChange={(e) => setFormaPagoId(e.target.value)} options={opciones(cat?.formas_pago, "Todas")} className="min-w-48" />
        <Select label="Asociación" value={asociacionId} onChange={(e) => setAsociacionId(e.target.value)} options={opciones(cat?.asociaciones, "Todas")} className="min-w-40" />
        {/* TIPO DE SERVICIO, TRAMO Y HASTA CUÁNDO PAGÓ (22-dic-2026). Pedidos para poder
            repartir la cartera con criterio: «para asignarlos bien desde acá hacen falta
            filtros como tipo de servicios, años y meses del último pago, o tramos». */}
        <Select
          label="Tipo de servicio"
          value={tipoServicio}
          onChange={(e) => setTipoServicio(e.target.value)}
          options={[
            { value: "", label: "Todos" },
            ...(cat?.tipos_servicio ?? []).map((x) => ({
              value: x.id,
              label: `${x.nombre} (${x.contratos.toLocaleString("es-CR")})`,
            })),
          ]}
          className="min-w-48"
        />
        <Select
          label="Tramo de mora"
          value={tramo}
          onChange={(e) => setTramo(e.target.value)}
          options={[
            { value: "", label: "Todos" },
            ...(cat?.tramos ?? []).map((t) => ({ value: t.codigo, label: t.etiqueta })),
          ]}
          className="min-w-44"
          title="Deja fuera a los contratos sin cargos abiertos: esos no tienen tramo, salen como «sin saldo»."
        />
        {/* El nombre del dato es el del archivo («Fecha Próximo Pago»), que es como lo llama
            quien lo usa. No se rotula «último pago» porque el sistema no tiene cobros cargados:
            decir eso sería prometer un dato que no existe. */}
        <Select
          label="Próximo pago: año"
          value={ppAnio}
          onChange={(e) => setPpAnio(e.target.value)}
          options={[
            { value: "", label: "Todos" },
            ...(cat?.anios_proximo_pago ?? []).map((a) => ({
              value: String(a.anio),
              label: `${a.anio} (${a.contratos.toLocaleString("es-CR")})`,
            })),
          ]}
          className="min-w-40"
          title="Hasta cuándo está cubierto el contrato, según la fecha de próximo pago del archivo."
        />
        <Select
          label="Mes"
          value={ppMes}
          onChange={(e) => setPpMes(e.target.value)}
          options={[
            { value: "", label: "Todos" },
            ...MESES.map((nombre, i) => ({ value: String(i + 1), label: nombre })),
          ]}
          className="min-w-36"
        />
        <Select
          label="Gestor"
          value={gestorFiltro}
          onChange={(e) => setGestorFiltro(e.target.value)}
          options={[
            { value: "", label: "Todos" },
            // «Sin asignar» va PRIMERO y con su número: es la lista de trabajo del supervisor,
            // no una opción más del menú.
            //
            // LOS NÚMEROS SALEN DEL CATÁLOGO FILTRADO, no de `/cxc/gestores`, que mide la
            // cartera completa de cada persona para su propia pantalla. Con otro filtro puesto
            // —un tipo de servicio, un tramo— ese número contestaba por toda la cartera y no
            // por lo que se está viendo (23-dic-2026).
            {
              value: "sin",
              label: cat
                ? `Sin asignar (${cat.sin_gestor.toLocaleString("es-CR")})`
                : "Sin asignar",
            },
            ...(cat?.gestores ?? []).map((g) => ({
              value: g.id,
              label: `${g.nombre} (${g.contratos.toLocaleString("es-CR")})`,
            })),
          ]}
          className="min-w-44"
        />
        <Select
          label="Ordenar por"
          value={orden}
          onChange={(e) => setOrden(e.target.value)}
          options={[
            { value: "", label: "Saldo: mayor a menor" },
            { value: "mora_desc", label: "Mora: más viejo primero" },
            { value: "numero", label: "Número de contrato" },
            { value: "cliente", label: "Cliente" },
          ]}
          className="min-w-48"
        />
        <label className="flex items-center gap-2 pb-2 text-xs text-content-muted">
          <input type="checkbox" checked={conSaldo} onChange={(e) => setConSaldo(e.target.checked)} className="h-3.5 w-3.5 rounded border-border accent-accent" />
          Solo con saldo
        </label>
        {/* LA CARTERA DE RECUPERACIÓN: solo lo que YA venció.
            «Todo lo que tiene fecha de próximo pago en noviembre ya no es parte de la cartera
            actual de recuperación, pero lo anterior sí» (13-oct-2026). «Solo con saldo» no sirve
            para eso: incluye al que debe la cuota que vence la semana que viene, y a ése no se
            le llama. */}
        <label className="flex items-center gap-2 pb-2 text-xs text-content-muted" title="Los que ya tienen al menos una cuota vencida. Deja fuera a los que deben una cuota que todavía no vence.">
          <input type="checkbox" checked={soloVencido} onChange={(e) => setSoloVencido(e.target.checked)} className="h-3.5 w-3.5 rounded border-border accent-accent" />
          Solo en mora
        </label>
        <label className="flex items-center gap-2 pb-2 text-xs text-content-muted">
          <input type="checkbox" checked={enRevision} onChange={(e) => setEnRevision(e.target.checked)} className="h-3.5 w-3.5 rounded border-border accent-accent" />
          Solo en revisión
        </label>
        {/* LOS QUE NO CUADRAN CON EL ORIGEN (Jefatura de Cobros, 22-dic-2026). La fila ya enseña
            los dos saldos, pero buscarlos a ojo entre 14.404 contratos no es trabajo de nadie.
            No dice «con error» a propósito: los dos números se arman con reglas distintas y lo
            que hay aquí es una lista para mirar, no una lista de fallas. */}
        <label
          className="flex items-center gap-2 pb-2 text-xs text-content-muted"
          title="Los contratos cuyo saldo no coincide con el que traía el archivo del sistema de origen. Deja fuera a los que no traen saldo del origen: sin el otro número no hay con qué comparar."
        >
          <input type="checkbox" checked={noCuadra} onChange={(e) => setNoCuadra(e.target.checked)} className="h-3.5 w-3.5 rounded border-border accent-accent" />
          No cuadran con el origen
        </label>
      </div>

      {/* REPARTIR LA CARTERA (mig 0132).
          Va por FILTRO y no contrato por contrato porque así lo pidió la Jefatura: «hay que
          asignarlos, lo cual debe ser una forma rápida y sencilla cuando son cientos o miles».
          El número del botón es el MISMO que mide el encabezado, y por eso está a la vista: lo
          que se reparte es exactamente lo que la pantalla está mostrando. */}
      {/* Pidió «mi cartera» y nadie lo vinculó todavía. Decirlo con todas las letras y con el
          camino: un filtro vacío sin explicación parece que la cartera no existe. */}
      {quiereLaMia && !miGestor && !gestoresQ.isPending && (
        <div className="rounded-lg border border-border bg-surface-raised px-4 py-3 text-sm">
          Su usuario todavía no está vinculado a ningún gestor de cobro, así que esta pantalla le
          muestra la cartera completa y no la suya.{" "}
          <span className="text-content-muted">
            El supervisor hace el vínculo en Cuentas por cobrar › Gestores.
          </span>
        </div>
      )}

      {/* EL RECUADRO SOLO SALE SI SE PUEDE HACER ALGO CON ÉL. Quien marca contratos necesita
          `cxc.asignar_gestor`; quien se lleva todo lo filtrado de un clic, `cxc.repartir_cartera`
          (mig 0146). Con el primero y sin el segundo, el recuadro aparece pero el botón de lote
          no: así se ve qué falta, en vez de desaparecer la pantalla entera. */}
      {(puedeAsignar || puedeRepartir) && total > 0 && (
        <div className="flex flex-col gap-2 rounded-lg border border-border bg-surface-raised px-4 py-3">
          {/* A QUIÉN SE LE QUITA. Esto es lo que no se puede deshacer, así que va escrito antes
              del botón y con el número exacto, no después de haberlo pulsado. */}
          {esReasignar && (
            <div className="text-xs">
              <b>
                {yaTienenDuenio === 1
                  ? "1 de estos contratos ya tiene gestor"
                  : `${yaTienenDuenio.toLocaleString("es-CR")} de estos contratos ya tienen gestor`}
                {duenioFiltrado ? `: ${duenioFiltrado}` : ""}
              </b>{" "}
              <span className="text-content-muted">
                Al pasarlos, dejan de ser suyos. El sistema no guarda el gestor anterior, así que
                esto no se devuelve solo.
              </span>
            </div>
          )}
          <div className="flex flex-wrap items-end gap-3">
            <Select
              label={
                marcados.length > 0
                  ? esReasignar
                    ? "Reasignar los marcados a"
                    : "Pasarle los marcados a"
                  : esReasignar
                    ? "Reasignar lo filtrado a"
                    : "Pasarle lo filtrado a"
              }
              value={gestorDestino}
              onChange={(e) => {
                setGestorDestino(e.target.value);
                setConfirmando(false);
              }}
              options={[
                { value: "", label: "Elija un gestor" },
                ...(gestoresQ.data?.items ?? [])
                  .filter((g) => g.activo)
                  .map((g) => ({ value: g.id, label: g.nombre })),
              ]}
              className="min-w-56"
            />
            <Button
              variant={confirmando ? "primary" : "secondary"}
              disabled={!gestorDestino || mutando || (marcados.length === 0 && !puedeRepartir)}
              onClick={() => {
                // Más de 500 pide un segundo clic. No es burocracia: con un filtro mal puesto,
                // un clic le cambia el dueño a toda la cartera y no hay forma de saber cuál tenía
                // cada contrato antes.
                if (aAsignar > 500 && !confirmando) {
                  setConfirmando(true);
                  return;
                }
                setConfirmando(false);
                setPedidos(aAsignar);
                // Marcados a mano o todo el filtro: nunca las dos cosas, y cada camino va por su
                // puerta. Si hay marcas, mandan ellas, porque es lo último que el usuario tocó y
                // lo que el botón nombra.
                if (marcados.length > 0) {
                  asignar.mutate(
                    { filtros, gestor_id: gestorDestino, contratos: marcados },
                    { onSuccess: () => setMarcados([]) },
                  );
                } else {
                  repartir.mutate({ filtros, gestor_id: gestorDestino });
                }
              }}
            >
              {textoDelBoton({ mutando, confirmando, marcados: marcados.length, total, esReasignar })}
            </Button>
            {marcados.length > 0 && (
              <Button variant="ghost" onClick={() => setMarcados([])} disabled={mutando}>
                Quitar las marcas
              </Button>
            )}
            {/* Tiene el permiso de uno por uno pero no el de lote: decirlo donde se intenta, y
                con el camino que sí le queda. Un botón apagado sin explicación es un misterio. */}
            {!puedeRepartir && marcados.length === 0 && (
              <span className="pb-2 text-xs text-content-muted">
                Para mover los {total.toLocaleString("es-CR")} de un golpe hace falta el permiso
                «Repartir cartera en lote». Marque contratos para pasarlos de a uno.
              </span>
            )}
            {ultima.isSuccess && !mutando && (
              <span className="pb-2 text-xs text-content-muted">
                {/* «1 cambiaron» chirría, y con la selección a mano asignar uno solo es lo
                    normal. */}
                {ultima.data.asignados === 1
                  ? "1 cambió de dueño"
                  : `${ultima.data.asignados.toLocaleString("es-CR")} cambiaron de dueño`}
                {ultima.data.asignados < pedidos &&
                  ` · ${(pedidos - ultima.data.asignados).toLocaleString("es-CR")} ya eran de esa persona`}
              </span>
            )}
            {ultima.isError && <span className="pb-2 text-xs text-negativo">{mensajeError(ultima.error)}</span>}
          </div>
        </div>
      )}

      {carteraQ.isPending ? (
        <LoadingState label="Cargando la cartera" />
      ) : carteraQ.isError ? (
        <ErrorState message={mensajeError(carteraQ.error)} onRetry={() => carteraQ.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState
          message={
            total === 0 && !q && !conSaldo && !enRevision && !noCuadra
              ? "Todavía no hay cartera cargada. Empiece por «Importar cartera»."
              : "Ningún contrato coincide con estos filtros."
          }
        />
      ) : (
        <>
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  {/* La casilla de marcar. Solo para quien puede repartir: a los demás les
                      quitaría ancho sin servirles de nada. */}
                  {puedeAsignar && (
                    <TH className="w-8">
                      <input
                        type="checkbox"
                        checked={laPaginaEstaMarcada(marcados, numerosDeLaPagina)}
                        onChange={(e) =>
                          setMarcados(
                            e.target.checked
                              ? marcarLaPagina(marcados, numerosDeLaPagina)
                              : quitarLaPagina(marcados, numerosDeLaPagina),
                          )
                        }
                        className="h-3.5 w-3.5 rounded border-border accent-accent"
                        title="Marcar los de esta página"
                      />
                    </TH>
                  )}
                  <TH>Contrato</TH>
                  <TH>Cliente</TH>
                  <TH>Sede</TH>
                  <TH>Modalidad · forma de pago</TH>
                  <TH className="text-right">Cuota</TH>
                  <TH className="text-right">Cargos</TH>
                  <TH className="text-right">Saldo</TH>
                  <TH>Mora</TH>
                  <TH>Gestor</TH>
                  <TH className="text-right">Origen</TH>
                </TR>
              </THead>
              <TBody>
                {items.map((c) => (
                  <TR
                    key={c.id}
                    className="cursor-pointer"
                    onClick={() => navigate(`/cxc/contratos/${encodeURIComponent(c.numero)}`)}
                  >
                    {/* El clic en la casilla NO debe abrir el contrato: la fila entera navega, y
                        sin frenar aquí marcar uno sacaría al usuario de la lista. */}
                    {puedeAsignar && (
                      <TD onClick={(e) => e.stopPropagation()}>
                        <input
                          type="checkbox"
                          checked={marcados.includes(c.numero)}
                          onChange={() => setMarcados(alternar(marcados, c.numero))}
                          className="h-3.5 w-3.5 rounded border-border accent-accent"
                          aria-label={"Marcar el contrato " + c.numero}
                        />
                      </TD>
                    )}
                    <TD>
                      <span className="font-medium">{c.numero}</span>
                      {c.revision_pendiente && (
                        <>
                          <Badge tone="pendiente" className="ml-2">
                            revisar
                          </Badge>
                          {/* El contrato apartado tiene que poder ARREGLARSE desde acá. Antes solo
                              se podía mirar: quedaba fuera de la cobranza sin ninguna salida que no
                              fuera corregir el archivo del origen y reimportar. `stopPropagation`
                              porque la fila entera navega al detalle. */}
                          <button
                            type="button"
                            className="ml-2 text-[11px] text-accent underline"
                            onClick={(e) => {
                              e.stopPropagation();
                              setCorrigiendo(c);
                            }}
                          >
                            corregir
                          </button>
                        </>
                      )}
                      {c.fecha_primer_cobro && (
                        <span className="block text-[11px] text-content-muted">
                          primer cobro {formatFecha(c.fecha_primer_cobro)}
                        </span>
                      )}
                      {/* El primer cobro no se mueve nunca; el próximo pago sí, conforme el cliente
                          paga, y es el PISO desde el que se generan las cuotas. Sin verlo en la fila
                          no se puede entender de dónde sale el saldo ni contrastarlo contra el
                          archivo del origen. Cuando falta se dice, porque un contrato sin piso
                          acumula deuda desde su primer cobro (22-dic-2026). */}
                      <span className="block text-[11px] text-content-muted">
                        {c.fecha_proximo_pago ? (
                          <>próximo pago {formatFecha(c.fecha_proximo_pago)}</>
                        ) : (
                          <span className="text-negativo">sin fecha de próximo pago</span>
                        )}
                      </span>
                    </TD>
                    <TD className="max-w-[15rem]">
                      <span className="block truncate">{c.cliente_nombre || "—"}</span>
                      <span className="block text-[11px] text-content-muted">{c.documento}</span>
                    </TD>
                    <TD className="max-w-[11rem] truncate text-xs">{c.sede || "—"}</TD>
                    <TD className="text-xs">
                      {c.modalidad || "—"}
                      <span className="block text-[11px] text-content-muted">
                        {c.forma_pago || "—"}
                        {c.asociacion && ` · ${c.asociacion}`}
                      </span>
                    </TD>
                    {/* En un quincenal esta cuota es la del MES y cada cobro lleva la mitad. No cabe
                        decirlo en la celda —la parrilla ya se sale del ancho—, así que va en el título. */}
                    <TD
                      className="text-right tabular-nums"
                      title={esQuincenal(c.modalidad) ? "Cuota del mes. Cada quincena se le cobra la mitad." : undefined}
                    >
                      {formatMoneda(c.cuota_vigente)}
                    </TD>
                    <TD className="text-right tabular-nums">{c.cargos_abiertos || "—"}</TD>
                    <TD className={cn("text-right font-medium tabular-nums", toNumber(c.saldo) > 0 && "text-negativo")}>
                      {toNumber(c.saldo) > 0 ? formatMoneda(c.saldo) : "—"}
                      <SaldoDelOrigen saldoOrigen={c.saldo_origen} saldo={c.saldo} />
                    </TD>
                    <TD>
                      <Badge tone={tonoTramo(c.dias_mora_max, c.cargos_abiertos)}>{etiquetaMora(c)}</Badge>
                    </TD>
                    {/* QUIÉN LO COBRA. Manda el gestor asignado, no el del archivo: durante
                        meses esta columna mostró solo el del origen y el supervisor asignaba sin
                        ver el cambio (22-dic-2026). El del archivo se queda abajo cuando no
                        coinciden, que es justo el dato que interesa en la corrida en paralelo. */}
                    <TD className="max-w-[11rem] text-xs">
                      {c.gestor ? (
                        <span className="block truncate" title={c.gestor}>
                          {c.gestor}
                        </span>
                      ) : (
                        <span className="text-content-muted">Sin asignar</span>
                      )}
                      {c.gestor_origen && c.gestor_origen !== c.gestor && (
                        <span
                          className="block truncate text-[11px] text-content-muted"
                          title={"En el archivo del origen aparece a nombre de " + c.gestor_origen}
                        >
                          archivo: {c.gestor_origen}
                        </span>
                      )}
                    </TD>
                    {/* El dato del sistema viejo, para poder comparar durante la corrida en
                        paralelo. No manda: el tramo lo calcula el ERP con la mora real. */}
                    <TD className="text-right text-[11px] text-content-muted">
                      {c.dias_vencidos_origen !== null ? `${c.dias_vencidos_origen} d` : "—"}
                      {c.score_origen !== null && <span className="block">score {c.score_origen}</span>}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>

          <div className="flex items-center justify-between text-sm text-content-muted">
            <span>
              {items.length} de {total.toLocaleString("es-CR")} contratos
            </span>
            {totalPages > 1 && (
              <div className="flex items-center gap-2">
                <Button size="sm" variant="secondary" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                  Anterior
                </Button>
                <span className="tabular-nums">
                  {page} / {totalPages}
                </span>
                <Button size="sm" variant="secondary" disabled={page >= totalPages} onClick={() => setPage((p) => p + 1)}>
                  Siguiente
                </Button>
              </div>
            )}
          </div>
        </>
      )}

      {corrigiendo && (
        <CorregirContratoDialog
          contrato={corrigiendo}
          catalogos={catalogos.data}
          onCerrar={() => setCorrigiendo(null)}
        />
      )}
    </div>
  );
}

function Cifra({
  etiqueta,
  valor,
  nota,
  tono,
}: {
  etiqueta: string;
  valor: string;
  nota?: string;
  tono?: "negativo" | "positivo";
}) {
  return (
    <div className="min-w-[8.5rem]">
      <p className="text-[10.5px] font-semibold uppercase tracking-wide text-content-muted">{etiqueta}</p>
      <p
        className={cn(
          "text-lg font-semibold tabular-nums",
          tono === "negativo" ? "text-negativo" : tono === "positivo" ? "text-positivo" : "text-content",
        )}
      >
        {valor}
      </p>
      {nota && <p className="text-[10.5px] text-content-muted">{nota}</p>}
    </div>
  );
}
