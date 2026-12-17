/**
 * El árbol de «Mi presupuesto»: mis áreas, sus conceptos y sus partidas, en tres niveles.
 *
 * ── POR QUÉ ESTE FORMATO, Y POR QUÉ ARRIBA (16-dic-2026) ────────────────────────────────────
 *
 * Pedido del usuario, señalando el árbol del Cuadre de Bancos: «en este formato es que quiero que
 * las personas que tienen presupuesto o ingresos puedan verlo, se ve más limpio y ordenado…
 * puede verse así si tiene varios departamentos y con la lista desplegable si desea ver a
 * profundidad lo que corresponde».
 *
 * Lo que había antes abría con la tabla de los doce meses —«Enero ₡0,00, Febrero ₡0,00»— que
 * ocupaba la pantalla entera y encima se desbordaba de lado, y el desglose por partida quedaba
 * dos pantallas más abajo. Es decir: lo que casi siempre está vacío iba primero y lo que explica
 * el gasto iba al final.
 *
 * El árbol invierte eso. Se abre y se ve el total de cada área; quien quiera saber en qué se fue
 * baja un nivel, y solo donde le interesa. La tabla mensual no se quitó —sigue debajo, con su
 * razón intacta: sin ella un área con presupuesto en tres meses y gasto en nueve mostraba «658 %,
 * SE PASÓ», que era falso—, pero deja de ser lo primero.
 *
 * ── LOS TRES NIVELES, Y POR QUÉ EL DEL MEDIO EXISTE ─────────────────────────────────────────
 *
 *	área         Finanzas, Logística — el usuario puede tener varias y hasta hoy la pantalla
 *	             obligaba a elegir UNA en un desplegable: nunca se veían juntas.
 *	 concepto    Gastos, Ingresos… — es la agrupación con la que el catálogo ya está armado, y la
 *	             misma que se ve en el Cuadre. Con un solo concepto se despliega solo, para no
 *	             cobrar un clic que no añade nada.
 *	  partida    Planilla, CCSS, Comisiones — acá está la respuesta a «¿en qué se fue?».
 *
 * ── LAS PARTIDAS SE PIDEN AL DESPLEGAR, NO ANTES ────────────────────────────────────────────
 *
 * Son un viaje por área (`/mi-presupuesto/partidas` pide un departamento). Pedirlas todas al
 * abrir serían N viajes para dibujar algo que casi nadie mira entero; pedirlas al desplegar es un
 * viaje y solo del área que se abrió. Una vez traídas quedan en caché: volver a cerrarla y
 * abrirla no cuesta nada.
 */

import { useState } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";

import { Badge, Spinner } from "@/components/ui";
import { cn } from "@/lib/cn";
import { formatMoneda, toNumber } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { useMisPartidasDeArea } from "@/features/bancos/hooks";
import type { FilaControl, GastoPartidaDimension, RangoDias } from "@/api/bancos";

/**
 * Las cuatro columnas de la derecha. Se fija acá y no en cada fila para que los tres niveles
 * queden en la misma rejilla: un número que no se alinea con el de arriba no se puede comparar,
 * y comparar es para lo que sirve el árbol.
 */
/**
 * Las columnas de la derecha. Medido el 16-dic-2026: las seis piden 746 px y el contenedor da
 * 591 en una ventana de 1024, así que «Disponible» se desbordaba y el nombre de la partida se
 * cortaba («Comisione…»). Se cae la única columna que se puede recalcular de cabeza —disponible
 * es presupuesto menos gastado— y vuelve sola cuando hay sitio. Las otras cinco no se tocan: el
 * consumo es el semáforo y el gasto es el dato.
 */
const GRID = cn(
  "grid items-center gap-3",
  "grid-cols-[minmax(130px,1fr)_3rem_7.5rem_7.5rem_4rem]",
  "xl:grid-cols-[minmax(150px,1fr)_3.5rem_8.5rem_8.5rem_8.5rem_4.5rem]",
);
/** La celda que se esconde en pantalla angosta. Va en el encabezado y en la fila, o se corren. */
const SOLO_ANCHO = "hidden xl:block";

/**
 * Las celdas de monto no se parten nunca.
 *
 * Medido el 16-dic-2026 en el área Operaciones: el disponible es −₡31 871 034,60 y la celda, de
 * 136 px, envolvía el signo a la línea de arriba. El texto era correcto —«-₡31 871 034,60»— y la
 * pantalla mostraba «₡31 871 034,60» con un guion suelto encima. Un área que se pasó 737 % decía
 * tener ₡31,8 M disponibles. El signo de un número es parte del número.
 */
const CELDA = "text-right tabular-nums whitespace-nowrap";

/** Un guion y no «₡0,00»: cero gastado y nada cargado no son lo mismo. */
function monto(v: string | undefined): string {
  if (!v || toNumber(v) === 0) return "—";
  return formatMoneda(v);
}

/** El tono del porcentaje de consumo. Sin presupuesto no hay semáforo, y eso se dice con «—». */
/** Un disponible en contra va en rojo: el signo solo no basta para que salte a la vista. */
function tonoSaldo(v: string | undefined): string {
  return v && toNumber(v) < 0 ? "text-negativo" : "";
}

function tonoConsumo(pct: string | undefined): string {
  const n = toNumber(pct);
  if (!pct) return "text-content-muted";
  if (n >= 100) return "text-negativo";
  if (n >= 80) return "text-pendiente";
  return "text-positivo";
}

/**
 * El pie del área. Dice la gerencia y, cuando hace falta, POR QUÉ el gastado y el consumo no
 * cuadran entre sí.
 *
 * Medido el 16-dic-2026 con Operaciones: la fila muestra ₡48 115 442,42 gastados contra
 * ₡5 000 000 de presupuesto y un consumo de 737 %. Quien divida de cabeza saca 962 % y cree que
 * la pantalla miente. No miente: el presupuesto está cargado en UN mes y el 737 % compara solo
 * contra ese mes —que es lo correcto, y es la misma razón por la que existe la tabla mensual—,
 * pero la columna del gasto sí trae los doce. Dos reglas distintas en la misma fila sin decirlo
 * es cómo se pierde la confianza en un número que está bien.
 */
function pieDelArea(f: FilaControl): string | undefined {
  const partes: string[] = [];
  if (f.gerencia) partes.push(f.gerencia);
  if (f.presupuesto && toNumber(f.gasto_sin_presupuesto) > 0) {
    const meses = f.meses_sin_presupuesto;
    partes.push(
      `el consumo deja fuera ${formatMoneda(f.gasto_sin_presupuesto)} de ${meses} mes${
        meses === 1 ? "" : "es"
      } sin presupuesto cargado`,
    );
  }
  return partes.length > 0 ? partes.join(" · ") : undefined;
}

function Encabezado() {
  return (
    <div
      className={cn(
        GRID,
        "border-b px-3 py-2 text-xs uppercase tracking-wide text-content-muted",
      )}
    >
      <span>Área y partida</span>
      <span className="text-right">Movs</span>
      <span className="text-right">Presupuesto</span>
      <span className="text-right">Gastado</span>
      <span className={cn("text-right", SOLO_ANCHO)}>Disponible</span>
      <span className="text-right">Consumo</span>
    </div>
  );
}

/** Una fila de cualquier nivel. `nivel` solo sangra; los números van siempre en la misma columna. */
function Fila({
  nivel,
  abierta,
  onToggle,
  etiqueta,
  pie,
  movs,
  presupuesto,
  gastado,
  disponible,
  consumido,
  fuerte,
}: {
  nivel: 0 | 1 | 2;
  abierta?: boolean;
  onToggle?: () => void;
  etiqueta: string;
  pie?: string;
  movs?: number;
  presupuesto?: string;
  gastado?: string;
  disponible?: string;
  consumido?: string;
  fuerte?: boolean;
}) {
  const sangria = ["pl-3", "pl-8", "pl-14"][nivel];
  const contenido = (
    <>
      <span className={cn("flex min-w-0 items-center gap-1.5", sangria)}>
        {onToggle ? (
          abierta ? (
            <ChevronDown className="h-4 w-4 shrink-0" aria-hidden />
          ) : (
            <ChevronRight className="h-4 w-4 shrink-0" aria-hidden />
          )
        ) : (
          <span className="w-4 shrink-0" />
        )}
        <span className="min-w-0">
          <span className={cn("block truncate", fuerte && "font-medium")} title={etiqueta}>
            {etiqueta}
          </span>
          {/* El pie SE ENVUELVE, no se trunca: el aviso de los meses sin presupuesto no cabe en
              una línea y cortado a la mitad («el consumo deja fuera ₡11 244 40…») no avisa de
              nada. Crece solo la fila que lo necesita. */}
          {pie && <span className="block text-xs text-content-muted">{pie}</span>}
        </span>
      </span>
      <span className="text-right text-sm text-content-muted">{movs ?? "—"}</span>
      <span className={CELDA}>{monto(presupuesto)}</span>
      <span className={cn(CELDA, fuerte && "font-medium")}>{monto(gastado)}</span>
      <span className={cn(CELDA, SOLO_ANCHO, tonoSaldo(disponible))}>{monto(disponible)}</span>
      <span className={cn(CELDA, tonoConsumo(consumido))}>
        {consumido ? `${Math.round(toNumber(consumido))} %` : "—"}
      </span>
    </>
  );
  if (!onToggle) {
    return <div className={cn(GRID, "border-b px-3 py-2 last:border-0")}>{contenido}</div>;
  }
  return (
    <button
      type="button"
      onClick={onToggle}
      className={cn(GRID, "w-full border-b px-3 py-2 text-left hover:bg-surface-muted last:border-0")}
    >
      {contenido}
    </button>
  );
}

/** Las partidas de un área, agrupadas por concepto. Se piden al desplegar (ver cabecera). */
function PartidasDelArea({
  departamentoId,
  desde,
  hasta,
  dia,
}: {
  departamentoId: string;
  desde: string;
  hasta: string;
  dia?: RangoDias;
}) {
  const q = useMisPartidasDeArea(desde, hasta, departamentoId, dia);
  const [conceptosCerrados, setConceptosCerrados] = useState<string[]>([]);

  if (q.isLoading) {
    return (
      <div className="flex items-center gap-2 border-b px-3 py-3 pl-8 text-sm text-content-muted">
        <Spinner /> Buscando en qué se fue…
      </div>
    );
  }
  if (q.isError) {
    return (
      <p className="border-b px-3 py-3 pl-8 text-sm text-negativo">{mensajeError(q.error)}</p>
    );
  }
  const partidas = q.data ?? [];
  if (partidas.length === 0) {
    return (
      <p className="border-b px-3 py-3 pl-8 text-sm text-content-muted">
        Esta área no tiene movimientos clasificados en el rango.
      </p>
    );
  }

  // Agrupar por concepto, conservando el orden en que vienen (el servidor ya los manda por monto).
  const porConcepto = new Map<string, GastoPartidaDimension[]>();
  for (const p of partidas) {
    const k = p.concepto || "Sin concepto";
    porConcepto.set(k, [...(porConcepto.get(k) ?? []), p]);
  }
  // Con un solo concepto el nivel del medio no añade información: se muestra abierto y sin clic.
  const unSoloConcepto = porConcepto.size === 1;

  return (
    <>
      {[...porConcepto.entries()].map(([concepto, lista]) => {
        const cerrado = !unSoloConcepto && conceptosCerrados.includes(concepto);
        const gasto = lista.reduce((a, p) => a + toNumber(p.gasto), 0);
        const movs = lista.reduce((a, p) => a + p.movs, 0);
        return (
          <div key={concepto}>
            {!unSoloConcepto && (
              <Fila
                nivel={1}
                abierta={!cerrado}
                onToggle={() =>
                  setConceptosCerrados((c) =>
                    c.includes(concepto) ? c.filter((x) => x !== concepto) : [...c, concepto],
                  )
                }
                etiqueta={concepto}
                pie={`${lista.length} partida${lista.length === 1 ? "" : "s"}`}
                movs={movs}
                gastado={String(gasto)}
              />
            )}
            {!cerrado &&
              lista.map((p) => (
                <Fila
                  key={p.clasificacion_id || p.clasificacion}
                  nivel={unSoloConcepto ? 1 : 2}
                  etiqueta={p.clasificacion || "Sin clasificar"}
                  pie={p.subpresupuesto ? p.origen_legible : undefined}
                  movs={p.movs}
                  presupuesto={p.subpresupuesto}
                  gastado={p.gasto}
                  disponible={p.disponible}
                  consumido={p.consumido_pct}
                />
              ))}
          </div>
        );
      })}
    </>
  );
}

export function ArbolDeMisAreas({
  filas,
  desde,
  hasta,
  dia,
}: {
  filas: FilaControl[];
  desde: string;
  hasta: string;
  dia?: RangoDias;
}) {
  // Con una sola área se abre sola: obligar a un clic para ver lo único que hay es gratuito.
  const [abiertas, setAbiertas] = useState<string[]>(
    filas.length === 1 && filas[0] ? [filas[0].departamento_id] : [],
  );

  if (filas.length === 0) return null;

  return (
    <div className="overflow-hidden rounded-md border">
      <Encabezado />
      {filas.map((f) => {
        const abierta = abiertas.includes(f.departamento_id);
        return (
          <div key={f.departamento_id}>
            <Fila
              nivel={0}
              fuerte
              abierta={abierta}
              onToggle={() =>
                setAbiertas((a) =>
                  a.includes(f.departamento_id)
                    ? a.filter((x) => x !== f.departamento_id)
                    : [...a, f.departamento_id],
                )
              }
              etiqueta={f.departamento}
              pie={pieDelArea(f)}
              movs={f.movs}
              presupuesto={f.presupuesto}
              gastado={f.gasto}
              disponible={f.disponible}
              consumido={f.consumido_pct}
            />
            {abierta && (
              <PartidasDelArea
                departamentoId={f.departamento_id}
                desde={desde}
                hasta={hasta}
                dia={dia}
              />
            )}
          </div>
        );
      })}
      <p className="px-3 py-2 text-xs text-content-muted">
        Montos en colones. El guion es que no hay monto cargado, que no es lo mismo que cero. Sin
        presupuesto no hay consumo que calcular.
      </p>
    </div>
  );
}

/** El semáforo del área, para el encabezado. Se exporta porque la página lo usa aparte. */
export function BadgeDeConsumo({ estado }: { estado: string }) {
  if (estado === "SIN_PRESUPUESTO") return <Badge tone="neutral">sin presupuesto</Badge>;
  if (estado === "EXCEDIDO") return <Badge tone="negativo">se pasó</Badge>;
  if (estado === "EN_AVISO") return <Badge tone="pendiente">cerca del tope</Badge>;
  return <Badge tone="positivo">dentro del presupuesto</Badge>;
}
