/**
 * El presupuesto cargado, como matriz de áreas × meses (15-dic-2026).
 *
 * El porqué de la matriz está en `matrizPresupuesto.ts`: en la lista vertical lo que falta no
 * aparece, y lo que falta es casi todo (37 de 40 áreas sin presupuesto, medido el 24-nov).
 *
 * ── ES DE LECTURA ────────────────────────────────────────────────────────────────────────────
 *
 * No se edita celda por celda. El presupuesto se declara por RANGO —«Logística, todo el año,
 * ₡1 M por mes»—, que es un acto, y así queda en la auditoría: un evento que se entiende. Doce
 * celdas editables lo partirían en doce actos idénticos y enterrarían la decisión entre doce
 * líneas que dicen lo mismo. Para quitar una línea está la vista de lista, a un clic.
 */
import {
  Badge,
  TBody,
  TD,
  TH,
  THead,
  Table,
  TableContainer,
  TR,
} from "@/components/ui";
import { etiquetaPeriodo } from "@/lib/format";
import {
  MAX_COLUMNAS_MATRIZ,
  armarMatriz,
  montoDeCelda,
  type AreaDeMatriz,
} from "@/features/bancos/matrizPresupuesto";
import type { PresupuestoLinea } from "@/api/bancos";

/** «ene 26» — el mes en la forma corta que cabe en una columna de matriz. */
function mesCorto(periodo: string): string {
  const [nombre, anio] = etiquetaPeriodo(periodo).split(" ");
  if (!nombre || !anio) return periodo;
  return `${nombre.slice(0, 3).toLowerCase()} ${anio.slice(-2)}`;
}

export function MatrizPresupuesto({
  lineas,
  desde,
  hasta,
  areas,
}: {
  lineas: PresupuestoLinea[];
  desde: string;
  hasta: string;
  areas: AreaDeMatriz[];
}) {
  const m = armarMatriz(lineas, desde, hasta, areas);
  const totalesDeArea = m.filas.filter((f) => f.clasificacionId === "").length;
  const conPresupuesto = totalesDeArea - m.areasSinNada;
  const recortada = m.meses.length > MAX_COLUMNAS_MATRIZ;

  if (m.meses.length === 0) {
    return (
      <p className="text-sm text-content-muted">
        El mes inicial es posterior al final: no hay rango que mostrar.
      </p>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      {/* LA COBERTURA ES EL DATO, no un adorno: es la respuesta a «¿qué me falta por cargar?»,
          que es la pregunta de quien está en esta pantalla. */}
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <Badge tone={conPresupuesto === totalesDeArea ? "positivo" : "pendiente"}>
          {conPresupuesto} de {totalesDeArea} áreas con presupuesto
        </Badge>
        {m.areasAMedias > 0 && (
          <Badge tone="pendiente">
            {m.areasAMedias} {m.areasAMedias === 1 ? "área" : "áreas"} con el año a medias
          </Badge>
        )}
        {m.mesesSinNada > 0 && (
          <Badge tone="neutral">
            {m.mesesSinNada} {m.mesesSinNada === 1 ? "mes" : "meses"} sin nada cargado
          </Badge>
        )}
      </div>

      {recortada && (
        <p className="rounded-md bg-surface-muted px-3 py-2 text-xs text-content-muted">
          El rango pedido pasa de {MAX_COLUMNAS_MATRIZ} meses. La matriz muestra los primeros{" "}
          {MAX_COLUMNAS_MATRIZ}: achique el rango de arriba, o cambie a la lista para ver el resto.
        </p>
      )}

      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Área</TH>
              {/* Las columnas de mes van apretadas: con el padding normal de la tabla, doce
                  meses más el total medían 1.377 px en un contenedor de 1.217 y la columna del
                  TOTAL —la que se busca— quedaba fuera, detrás de un scroll horizontal. El `!` es
                  necesario porque `cn` no es tailwind-merge y `px-3` ganaría igual. */}
              {m.meses.map((p) => (
                <TH key={p} className="!px-2 text-right">
                  {mesCorto(p)}
                </TH>
              ))}
              <TH className="text-right">Total</TH>
            </TR>
          </THead>
          <TBody>
            {m.filas.map((f) => {
              const vacia = f.mesesConMonto === 0;
              const esPartida = f.clasificacionId !== "";
              return (
                <TR
                  key={`${f.departamentoId}-${f.clasificacionId}`}
                  className={esPartida ? "bg-surface-muted/50" : ""}
                >
                  <TD className={vacia ? "text-content-muted" : "font-medium text-content"}>
                    {/* El override va en un div adentro: `cn` no es tailwind-merge y la clase de
                        la celda no pisaría lo que trae la primitiva. */}
                    <div className="max-w-44 whitespace-normal">
                      {esPartida ? (
                        <>
                          <span className="pl-3">{f.clasificacion}</span>
                          <span className="block pl-3 text-xs text-content-muted">
                            {f.concepto}
                          </span>
                        </>
                      ) : (
                        f.departamento
                      )}
                      {vacia && !esPartida && (
                        <span className="block text-xs italic">sin presupuesto</span>
                      )}
                    </div>
                  </TD>
                  {f.montos.map((monto, i) => (
                    <TD
                      key={m.meses[i]}
                      className={
                        monto === ""
                          ? "!px-2 text-right text-xs text-content-muted"
                          : "!px-2 text-right text-xs tabular-nums text-content"
                      }
                    >
                      {monto === "" ? (
                        // El hueco se DIBUJA. Una celda en blanco se lee como un error de la
                        // pantalla; un guion dice que ahí no hay nada cargado, que es el dato.
                        <span title={`Sin presupuesto en ${etiquetaPeriodo(m.meses[i]!)}`}>–</span>
                      ) : (
                        montoDeCelda(monto)
                      )}
                    </TD>
                  ))}
                  <TD className="text-right font-semibold tabular-nums">
                    {f.mesesConMonto === 0 ? (
                      <span className="font-normal text-content-muted">–</span>
                    ) : (
                      montoDeCelda(f.total)
                    )}
                  </TD>
                </TR>
              );
            })}
            {/* El total suma SOLO los totales de área: con los desgloses contaría dos veces. */}
            <TR className="border-t-2 border-border bg-surface-muted/60">
              <TD className="font-semibold text-content">
                <div className="whitespace-normal">
                  Total del rango
                  <span className="block text-xs font-normal text-content-muted">
                    sin contar dos veces los desgloses
                  </span>
                </div>
              </TD>
              {m.totalPorMes.map((t, i) => (
                <TD key={m.meses[i]} className="!px-2 text-right text-xs font-semibold tabular-nums">
                  {montoDeCelda(t)}
                </TD>
              ))}
              <TD className="text-right font-semibold tabular-nums">{montoDeCelda(m.total)}</TD>
            </TR>
          </TBody>
        </Table>
      </TableContainer>

      <p className="text-xs text-content-muted">
        Montos en colones. El guion es un mes sin presupuesto cargado. Para quitar una línea,
        cambie a la vista de lista.
      </p>
    </div>
  );
}
