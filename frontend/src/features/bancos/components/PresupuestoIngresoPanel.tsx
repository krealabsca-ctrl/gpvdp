/**
 * Presupuesto de INGRESO y resultado presupuestado (mig 0116).
 *
 * ── POR QUÉ ESTO VA ARRIBA DEL CONTROL DE GASTO ─────────────────────────────────────────────
 *
 * Porque es la pregunta de la que cuelga todo lo demás: «¿vamos a cerrar como dijimos?». El
 * control de gasto contesta la mitad —cuánto llevamos gastado— y con media meta no se puede
 * afirmar que se va bien.
 *
 * ── EL INGRESO SE LEE AL REVÉS QUE EL GASTO ─────────────────────────────────────────────────
 *
 * Consumir el 95 % del presupuesto de gasto es una alerta; llegar al 95 % de la meta de ingreso
 * es casi un logro. Los colores y los textos de esta sección NO se copian de la de gasto: un
 * semáforo heredado pintaría de rojo un mes bueno.
 */

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  ErrorState,
  Input,
  LoadingState,
  Select,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
  useToast,
} from "@/components/ui";
import { cn } from "@/lib/cn";
import { mensajeError } from "@/lib/apiError";
import { etiquetaPeriodo, formatMoneda, formatMonto } from "@/lib/format";
import { queryKeys } from "@/api/queryKeys";
import {
  presupuestoIngresoApi,
  type BaseDeMeta,
  type EstadoIngreso,
  type FilaIngreso,
  type PropuestaPorBase,
} from "@/api/bancos";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";
import { useTienePermiso } from "@/features/auth/permisos";

/** Cómo se pinta cada estado. Distinto del gasto a propósito: acá pasarse es bueno. */
const TONO: Record<EstadoIngreso, { clase: string; texto: string }> = {
  CUMPLIDO: { clase: "text-positivo", texto: "cumplida" },
  EN_CAMINO: { clase: "text-content", texto: "en camino" },
  CORTO: { clase: "text-negativo", texto: "corto" },
  SIN_META: { clase: "text-content-muted", texto: "sin meta" },
};

export function PresupuestoIngresoPanel({ desde, hasta }: { desde: string; hasta: string }) {
  const empresaId = useEmpresaId();
  const puedeEditar = useTienePermiso()("bancos.cargar_presupuesto");
  const [abierto, setAbierto] = useState(false);

  const ctrlQ = useQuery({
    queryKey: queryKeys.bancos.controlIngreso(empresaId, desde, hasta),
    queryFn: () => presupuestoIngresoApi.control(desde, hasta),
  });
  const resQ = useQuery({
    queryKey: queryKeys.bancos.resultadoPresupuestado(empresaId, desde, hasta),
    queryFn: () => presupuestoIngresoApi.resultado(desde, hasta),
  });

  const ctrl = ctrlQ.data;
  const res = resQ.data;

  return (
    <div className="flex flex-col gap-4">
      {/* EL RESULTADO PRESUPUESTADO: lo que no se podía calcular con media meta. */}
      {resQ.isLoading ? (
        <LoadingState label="Cruzando las dos mitades de la meta…" />
      ) : resQ.isError ? (
        <ErrorState message={mensajeError(resQ.error)} onRetry={() => resQ.refetch()} />
      ) : res ? (
        <Card>
          <CardHeader>
            <CardTitle>
              Resultado presupuestado · {etiquetaPeriodo(desde)} a {etiquetaPeriodo(hasta)}
            </CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <Cifra titulo="Ingreso" meta={res.ingreso_meta} real={res.ingreso_real} masEsMejor />
              <Cifra titulo="Gasto" meta={res.gasto_meta} real={res.gasto_real} />
              <Cifra
                titulo="Resultado"
                meta={res.resultado_meta}
                real={res.resultado_real}
                masEsMejor
                fuerte
              />
              {/* SIN META NO HAY DESVÍO QUE LEER. Con todo en cero, «se cerró mejor de lo
                  planeado» es una afirmación sobre un plan que no existe — y es justo la frase
                  que alguien repite en una reunión. */}
              <div>
                <p className="text-xs text-content-muted">Desvío</p>
                <p
                  className={cn(
                    "text-xl font-semibold tabular-nums",
                    !res.completo
                      ? "text-content-muted"
                      : res.desvio.startsWith("-")
                        ? "text-negativo"
                        : "text-positivo",
                  )}
                >
                  {res.completo ? formatMoneda(res.desvio) : "—"}
                </p>
                <p className="text-xs text-content-muted">
                  {!res.completo
                    ? "requiere la meta de ingreso y la de gasto"
                    : res.desvio.startsWith("-")
                      ? "cierre por debajo de lo planeado"
                      : "cierre por encima de lo planeado"}
                </p>
              </div>
            </div>
            {res.aviso && <p className="text-sm text-pendiente">{res.aviso}</p>}
          </CardContent>
        </Card>
      ) : null}

      {/* EL CONTROL DE INGRESO: meta contra real, por línea. */}
      {ctrlQ.isLoading ? null : ctrlQ.isError ? (
        <ErrorState message={mensajeError(ctrlQ.error)} onRetry={() => ctrlQ.refetch()} />
      ) : ctrl ? (
        <Card>
          <CardHeader>
            <CardTitle>Meta de ingreso</CardTitle>
          </CardHeader>
          <CardContent className="flex flex-col gap-4">
            <div className="flex flex-wrap items-end gap-x-10 gap-y-3">
              <div>
                <p className="text-xs text-content-muted">Meta del rango</p>
                <p className="text-lg font-semibold tabular-nums text-content">
                  {formatMoneda(ctrl.meta_total)}
                </p>
                <p className="text-xs text-content-muted">
                  {ctrl.meses_con_meta} mes(es) con meta declarada
                </p>
              </div>
              <div>
                <p className="text-xs text-content-muted">Entró de verdad</p>
                <p className="text-lg font-semibold tabular-nums text-content">
                  {formatMoneda(ctrl.real_total)}
                </p>
              </div>
              {ctrl.cumplido_pct && (
                <div>
                  <p className="text-xs text-content-muted">Cumplimiento</p>
                  <p className={cn("text-lg font-semibold tabular-nums", TONO[ctrl.estado].clase)}>
                    {ctrl.cumplido_pct} %
                  </p>
                  <p className="text-xs text-content-muted">meta {TONO[ctrl.estado].texto}</p>
                </div>
              )}
              {puedeEditar && (
                <Button variant="secondary" className="ml-auto" onClick={() => setAbierto(!abierto)}>
                  {abierto ? "Cerrar" : "Cargar metas"}
                </Button>
              )}
            </div>

            {ctrl.aviso && <p className="text-sm text-pendiente">{ctrl.aviso}</p>}

            {abierto && puedeEditar && <CargarMetas desde={desde} hasta={hasta} />}

            {ctrl.lineas.length > 0 && <TablaLineas lineas={ctrl.lineas} />}
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

/** Meta contra real de una cifra, con su lectura. */
function Cifra({
  titulo,
  meta,
  real,
  masEsMejor,
  fuerte,
}: {
  titulo: string;
  meta: string;
  real: string;
  /** En ingreso y resultado, quedarse corto es malo. En gasto, pasarse. */
  masEsMejor?: boolean;
  fuerte?: boolean;
}) {
  const m = Number(meta);
  const r = Number(real);
  // Sin meta no se juzga: nadie dijo qué se esperaba.
  const hayMeta = m !== 0;
  const bien = masEsMejor ? r >= m : r <= m;
  return (
    <div>
      <p className="text-xs text-content-muted">{titulo}</p>
      <p
        className={cn(
          "font-semibold tabular-nums",
          fuerte ? "text-xl" : "text-lg",
          hayMeta ? (bien ? "text-positivo" : "text-negativo") : "text-content",
        )}
      >
        {formatMoneda(real)}
      </p>
      <p className="text-xs text-content-muted">
        {hayMeta ? `meta ${formatMoneda(meta)}` : "sin meta declarada"}
      </p>
    </div>
  );
}

/** El desglose por línea. */
function TablaLineas({ lineas }: { lineas: FilaIngreso[] }) {
  return (
    <TableContainer>
      <Table>
        <THead>
          <TR>
            <TH>Línea de ingreso</TH>
            <TH className="text-right">Meta</TH>
            <TH className="text-right">Entró</TH>
            <TH className="text-right">Diferencia</TH>
            <TH className="text-right">Cumplido</TH>
          </TR>
        </THead>
        <TBody>
          {lineas.map((l) => (
            <TR key={l.clasificacion_id}>
              <TD>
                <span className="text-content">{l.clasificacion}</span>
                {l.movs > 0 && (
                  <span className="ml-2 text-xs text-content-muted">{l.movs} mov.</span>
                )}
              </TD>
              <TD className="text-right tabular-nums text-content-muted">
                {l.meta ? formatMonto(l.meta) : "—"}
              </TD>
              <TD className="text-right tabular-nums text-content">{formatMonto(l.real)}</TD>
              <TD
                className={cn(
                  "text-right tabular-nums",
                  !l.diferencia
                    ? "text-content-muted"
                    : l.diferencia.startsWith("-")
                      ? "text-negativo"
                      : "text-positivo",
                )}
              >
                {l.diferencia ? formatMonto(l.diferencia) : "—"}
              </TD>
              <TD className="text-right">
                {l.cumplido_pct ? (
                  <Badge tone={l.estado === "CUMPLIDO" ? "positivo" : l.estado === "CORTO" ? "negativo" : "neutral"}>
                    {l.cumplido_pct} %
                  </Badge>
                ) : (
                  <span className="text-xs text-content-muted">sin meta</span>
                )}
              </TD>
            </TR>
          ))}
        </TBody>
      </Table>
    </TableContainer>
  );
}

/** Cómo se rotula cada base en la pantalla. */
const BASES: { valor: BaseDeMeta; etiqueta: string; ayuda: string }[] = [
  {
    valor: "promedio",
    etiqueta: "Promedio de los meses cargados",
    ayuda: "Lo que entró en promedio por mes. Con pocos meses, un mes extraordinario lo arrastra hacia arriba.",
  },
  {
    valor: "mediana",
    etiqueta: "Mediana (el mes típico)",
    ayuda: "La mitad de los meses quedó por encima y la mitad por debajo. No la mueve un mes excepcional.",
  },
  {
    valor: "minimo",
    etiqueta: "El peor mes (piso)",
    ayuda: "Lo menos que entró en un mes. Es la meta más conservadora: casi siempre se cumple.",
  },
  {
    valor: "anio_anterior",
    etiqueta: "El mismo mes del año pasado",
    ayuda: "Solo sirve donde hay un año de historia cargada. Si no la hay, el botón lo dice.",
  },
];

/**
 * Cargar la meta del mes y proponerla desde el histórico.
 *
 * LA META ES DE UN MES —el `hasta` del rango— pero la BASE sale de TODO el rango: «la meta de
 * setiembre, construida con el promedio de enero a setiembre». Declarar una sola cifra para seis
 * meses haría imposible después saber qué mes falló.
 *
 * LAS TRES BASES SE MUESTRAN SIEMPRE. Decisión del Director Financiero (24-nov-2026): el promedio
 * es el default, con la mediana y el peor mes al lado. Medido en Coopeprofa, el promedio de tres
 * meses queda 188 % por encima de la mediana porque un mes de ₡50,7 M arrastra a los otros dos;
 * ver el número al lado es lo que evita guardar una meta inalcanzable sin notarlo.
 */
function CargarMetas({ desde, hasta }: { desde: string; hasta: string }) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  const toast = useToast();
  const [monto, setMonto] = useState("");
  const [nota, setNota] = useState("");
  const [ajuste, setAjuste] = useState("0");
  const [base, setBase] = useState<BaseDeMeta>("promedio");
  const [prop, setProp] = useState<PropuestaPorBase | null>(null);

  const invalidar = () => qc.invalidateQueries({ queryKey: queryKeys.bancos.raiz(empresaId) });

  const guardar = useMutation({
    mutationFn: () => presupuestoIngresoApi.guardar({ periodo: hasta, monto, nota }),
    onSuccess: () => {
      toast.success(`Meta de ${etiquetaPeriodo(hasta)} guardada.`);
      setMonto("");
      void invalidar();
    },
    onError: (e) => toast.error(mensajeError(e)),
  });

  // Guardar el DESGLOSE: una meta por línea. Son ~15 líneas, así que van en paralelo; con
  // allSettled, si alguna falla se dice CUÁNTAS en vez de cantar un éxito a medias.
  const guardarDesglose = useMutation({
    mutationFn: async () => {
      const items = prop?.items ?? [];
      const r = await Promise.allSettled(
        items.map((i) =>
          presupuestoIngresoApi.guardar({
            periodo: hasta,
            monto: i.meta,
            nota: `${base} de ${prop?.meses_comparables ?? 0} mes(es)`,
            clasificacion_id: i.clasificacion_id,
          }),
        ),
      );
      return {
        ok: r.filter((x) => x.status === "fulfilled").length,
        fallaron: r.filter((x) => x.status === "rejected").length,
      };
    },
    onSuccess: ({ ok, fallaron }) => {
      if (fallaron > 0) {
        toast.error(`Se guardaron ${ok} línea(s) y fallaron ${fallaron}. Revise los datos y reintente.`);
      } else {
        toast.success(`Se guardó la meta de ${ok} línea(s) para ${etiquetaPeriodo(hasta)}.`);
      }
      void invalidar();
    },
    onError: (e) => toast.error(mensajeError(e)),
  });

  const propuesta = useMutation({
    mutationFn: () => presupuestoIngresoApi.propuestaPorBase(desde, hasta, base, ajuste),
    onSuccess: (p) => {
      setProp(p);
      // La propuesta se carga en el campo para que se REVISE; no se guarda sola. El número que
      // queda es el que alguien confirma.
      if (p.items.length > 0) {
        setMonto(String(Math.round(Number(p.total))));
        setNota(`${base} de ${p.meses_comparables} mes(es), ajuste ${ajuste} %`);
      }
      if (p.aviso) toast.error(p.aviso);
      else toast.success(`Propuesta cargada. Revisala antes de guardar.`);
    },
    onError: (e) => toast.error(mensajeError(e)),
  });

  const ayudaBase = BASES.find((b) => b.valor === base)?.ayuda ?? "";

  return (
    <div className="flex flex-col gap-3 rounded-lg border border-border bg-surface-muted/40 p-4">
      <p className="text-sm text-content-muted">
        La meta es del mes <b className="text-content">{etiquetaPeriodo(hasta)}</b>. Cargar el total
        alcanza para controlar el resultado; el desglose por línea es opcional.
      </p>

      <div className="flex flex-wrap items-end gap-3">
        <Input
          label="Meta del mes"
          id="meta-ingreso-monto"
          inputMode="decimal"
          value={monto}
          onChange={(e) => setMonto(e.target.value)}
          className="w-44"
        />
        <Input
          label="Nota"
          id="meta-ingreso-nota"
          value={nota}
          onChange={(e) => setNota(e.target.value)}
        />
        <Button loading={guardar.isPending} disabled={!monto} onClick={() => guardar.mutate()}>
          Guardar
        </Button>
      </div>

      <div className="flex flex-col gap-3 border-t border-border pt-3">
        <div className="flex flex-wrap items-end gap-3">
          <Select
            label="Construir la meta con"
            id="meta-ingreso-base"
            value={base}
            onChange={(e) => {
              setBase(e.target.value as BaseDeMeta);
              setProp(null);
            }}
            options={BASES.map((b) => ({ value: b.valor, label: b.etiqueta }))}
            className="min-w-64"
          />
          <Input
            label="Ajuste (%)"
            id="meta-ingreso-ajuste"
            inputMode="decimal"
            value={ajuste}
            onChange={(e) => setAjuste(e.target.value)}
            className="w-28"
          />
          <Button variant="secondary" loading={propuesta.isPending} onClick={() => propuesta.mutate()}>
            Proponer
          </Button>
        </div>
        <p className="text-xs text-content-muted">
          {ayudaBase} Mira de {etiquetaPeriodo(desde)} a {etiquetaPeriodo(hasta)} y llena el campo
          de arriba; no guarda nada.
        </p>
      </div>

      {prop && prop.items.length > 0 && <TablaPropuesta prop={prop} base={base} />}

      {prop && prop.items.length > 0 && (
        <div className="flex flex-wrap items-center gap-3 border-t border-border pt-3">
          <Button
            variant="secondary"
            loading={guardarDesglose.isPending}
            onClick={() => guardarDesglose.mutate()}
          >
            Guardar también el desglose ({prop.items.length} líneas)
          </Button>
          <p className="text-xs text-content-muted">
            El total y el desglose <b>no se suman entre sí</b>: son dos formas de declarar lo mismo
            y cada pantalla elige una. Guardar el desglose no reemplaza el total.
          </p>
        </div>
      )}
    </div>
  );
}

/**
 * La propuesta, línea por línea, con las TRES bases a la vista.
 *
 * La columna «meses» es la que dice si el número se puede creer: una meta calculada sobre 2 meses
 * y otra sobre 21 se ven idénticas —las dos son un monto— y la primera puede estar al triple.
 */
function TablaPropuesta({ prop, base }: { prop: PropuestaPorBase; base: BaseDeMeta }) {
  return (
    <div className="flex flex-col gap-2">
      <p className="text-xs text-content-muted">
        Base: <b className="text-content">{prop.meses_comparables} mes(es) completos</b> entre{" "}
        {etiquetaPeriodo(prop.desde)} y {etiquetaPeriodo(prop.hasta)}
        {prop.meses_descartados > 0 &&
          ` · ${prop.meses_descartados} mes(es) quedaron afuera por estar a medio clasificar`}
        .
      </p>
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Línea de ingreso</TH>
              <TH className="text-right">Promedio</TH>
              <TH className="text-right">Mediana</TH>
              <TH className="text-right">Peor mes</TH>
              <TH className="text-right">Meses</TH>
              <TH className="text-right">Meta propuesta</TH>
            </TR>
          </THead>
          <TBody>
            {prop.items.map((i) => (
              <TR key={i.clasificacion_id}>
                <TD>
                  <span className="text-content">{i.clasificacion}</span>
                  {!i.confiable && (
                    <span className="ml-2 text-xs text-pendiente">base de un solo mes</span>
                  )}
                </TD>
                <TD
                  className={cn(
                    "text-right tabular-nums",
                    base === "promedio" ? "font-semibold text-content" : "text-content-muted",
                  )}
                >
                  {formatMonto(i.promedio)}
                </TD>
                <TD
                  className={cn(
                    "text-right tabular-nums",
                    base === "mediana" ? "font-semibold text-content" : "text-content-muted",
                  )}
                >
                  {formatMonto(i.mediana)}
                </TD>
                <TD
                  className={cn(
                    "text-right tabular-nums",
                    base === "minimo" ? "font-semibold text-content" : "text-content-muted",
                  )}
                >
                  {formatMonto(i.minimo)}
                </TD>
                <TD className="text-right tabular-nums text-content-muted">
                  {i.meses_con_ingreso} de {i.meses}
                </TD>
                <TD className="text-right font-semibold tabular-nums text-content">
                  {formatMonto(i.meta)}
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </TableContainer>
    </div>
  );
}
