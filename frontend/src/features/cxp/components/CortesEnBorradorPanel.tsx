/**
 * Los cortes que todavía no salieron de tesorería, EN LA PANTALLA DONDE SE ARMAN (mig 0129).
 *
 * ── POR QUÉ ACÁ Y NO EN «EN BANCO» ───────────────────────────────────────────────────────────
 *
 * El papel que la gerencia mira —la relación de pagos, el respaldo, el cronograma— y el panel de
 * aprobación ya existían desde la mig 0123, y NINGUNO exige que el corte esté aprobado: la única
 * puerta con llave es la macro del banco. Pero el botón que los abre estaba cableado solo en «En
 * banco», así que para ver el borrador había que armar el corte y salir de esta pestaña.
 *
 * El resultado, medido el 3-dic-2026 en Valle de Paz: **41 cortes ABIERTOS y cero en aprobación,
 * aprobado o cerrado**. Nadie recorría el camino; se armaba el corte, se bajaba la macro y listo.
 * Y cuando la gerencia rechazaba un pago, se armaba otro corte y el anterior quedaba ahí.
 *
 * Con el corte a la vista desde acá, el borrador se revisa y se manda a aprobar sin pasar cerca
 * del archivo del banco, que es el orden que el flujo siempre quiso tener.
 *
 * ── Y POR QUÉ APARECE «DESCARTAR» ────────────────────────────────────────────────────────────
 *
 * Porque sin él, mirar sale caro: cada corte que se arma para verlo queda abierto para siempre.
 * Es el verbo que le faltaba a quien ARMA el corte —la gerencia ya tenía excluir y devolver—.
 */
import { Badge, Button } from "@/components/ui";
import type { BadgeTone } from "@/components/ui";
import type { LotePago } from "@/api/cxp";
import { formatFecha, formatMoneda } from "@/lib/format";

/** Los dos estados en que el corte todavía es un borrador: lo tiene tesorería o lo tiene la gerencia. */
const EN_BORRADOR = ["ABIERTO", "EN_APROBACION"];

/**
 * CUÁNTOS SE LISTAN. El resto se cuenta y se deja en «En banco», que es donde está la lista
 * completa de cortes.
 *
 * No es un número de adorno: la primera vez que esta franja se dibujó contra los datos reales
 * mostró **41 cortes** y tapó la pantalla que más se usa del módulo. El que importa es el que se
 * acaba de armar; los viejos son justamente el problema que el descarte viene a resolver, y para
 * eso no hace falta verlos todos de una.
 */
const MAXIMO_A_LISTAR = 3;

const TONO: Record<string, BadgeTone> = {
  ABIERTO: "neutral",
  EN_APROBACION: "pendiente",
};

const ETIQUETA: Record<string, string> = {
  ABIERTO: "borrador",
  EN_APROBACION: "con la gerencia",
};

export function CortesEnBorradorPanel(props: {
  lotes: LotePago[];
  onVer: (loteId: string, numero: string) => void;
  onDescartar: (lote: LotePago) => void;
  /** Sin `cxp.tesoreria` no se descarta ni se agrega; los botones ni se dibujan. */
  puedeDescartar: boolean;
  /**
   * Cuántas facturas hay marcadas abajo, para poder sumarlas a un borrador que ya existe
   * (7-dic-2026). Antes la única salida era generar OTRO corte: el borrador no se podía trabajar.
   */
  seleccionadas: number;
  onAgregar: (lote: LotePago) => void;
  agregando: boolean;
}) {
  // Del más nuevo al más viejo: el que acaba de armarse es el que se va a mirar.
  const borradores = props.lotes
    .filter((l) => EN_BORRADOR.includes(l.estado))
    .sort((a, b) => b.numero - a.numero);
  // SIN BORRADORES NO HAY PANEL. Una franja que dice «no hay cortes en borrador» ocupa el lugar
  // de la lista en la pantalla que más se mira, y no informa nada que no se vea.
  if (borradores.length === 0) return null;
  const alaVista = borradores.slice(0, MAXIMO_A_LISTAR);
  const resto = borradores.length - alaVista.length;

  return (
    <div className="flex flex-col gap-2 rounded-lg border border-accent/30 bg-accent/5 px-3 py-2.5">
      <p className="text-sm font-medium text-content">
        {borradores.length === 1
          ? "Hay un corte armado sin mandar al banco"
          : `Hay ${borradores.length} cortes armados sin mandar al banco`}
      </p>
      {/* El porqué en una línea: quien abre esta pantalla por primera vez no sabe que el papel se
          puede ver antes, que es justamente lo que nadie estaba haciendo. */}
      <p className="text-xs text-content-muted">
        Ábralo para ver la relación de pagos y el respaldo, y mándeselo a la gerencia. El archivo
        del banco sale después de que lo aprueben, y hasta entonces estas facturas siguen acá, en{" "}
        <b className="text-content">Por pagar</b>.
      </p>
      <ul className="flex flex-col gap-1.5">
        {alaVista.map((l) => (
          <li
            key={l.id}
            className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-md border border-border bg-surface-raised px-3 py-2 text-sm"
          >
            <b className="text-content">Lote #{l.numero}</b>
            <Badge tone={TONO[l.estado] ?? "neutral"}>{ETIQUETA[l.estado] ?? l.estado}</Badge>
            <span className="text-content-muted">
              corte del {formatFecha(l.fecha_corte)} · {l.cantidad} factura(s) ·{" "}
              <b className="text-content tabular-nums">{formatMoneda(l.total_crc, "CRC")}</b>
            </span>
            <span className="ml-auto flex shrink-0 items-center gap-2">
              {/* SUMAR LO MARCADO A ESTE BORRADOR. Solo aparece si hay algo marcado y el corte
                  sigue en tesorería: con el corte ya en la gerencia, agregarle facturas le
                  cambiaría por debajo el papel que está revisando. */}
              {props.puedeDescartar && props.seleccionadas > 0 && l.estado === "ABIERTO" && (
                <Button
                  size="sm"
                  variant="secondary"
                  loading={props.agregando}
                  onClick={() => props.onAgregar(l)}
                >
                  Agregar {props.seleccionadas} marcada(s)
                </Button>
              )}
              <Button size="sm" variant="primary" onClick={() => props.onVer(l.id, String(l.numero))}>
                Ver el corte
              </Button>
              {/* Descartar SOLO mientras lo tenga tesorería. Si ya se mandó a la gerencia, la
                  gerencia lo devuelve: botarlo por debajo le borraría la pantalla de las manos. */}
              {props.puedeDescartar && l.estado === "ABIERTO" && (
                <Button size="sm" variant="ghost" onClick={() => props.onDescartar(l)}>
                  Descartar
                </Button>
              )}
            </span>
          </li>
        ))}
      </ul>
      {/* Los viejos se cuentan y se nombra dónde están. Decir «41» sin decir dónde mirarlos deja
          a alguien buscando una pantalla que no existe. */}
      {resto > 0 && (
        <p className="text-xs text-content-muted">
          Y {resto} corte(s) más sin cerrar, de otras semanas: la lista completa está en{" "}
          <b className="text-content">En banco</b>, bajo «Cortes y macros».
        </p>
      )}
    </div>
  );
}
