/**
 * El mes a mes con los meses en COLUMNAS, para «Mi presupuesto» y «Mi ingreso» (16-dic-2026).
 *
 * El porqué está en `matrizMesAMes.ts`. Acá vive el dibujo, que tiene dos reglas propias:
 *
 * **El ancho.** Doce meses más la etiqueta y el total son catorce columnas. Con el padding normal
 * de la tabla no caben —se midió en la matriz de carga: 1.377 px en un contenedor de 1.217, con
 * la columna del TOTAL escondida detrás de la barra de arrastre— así que las celdas de mes van
 * con `!px-2` y `text-xs`. El `!` es obligatorio porque `cn` NO es tailwind-merge y el `px-3` de
 * la primitiva ganaría igual.
 *
 * **El hueco se dibuja.** Una celda en blanco se lee como un error de la pantalla; un guion con
 * su `title` dice que ahí no hay dato, que es la información.
 */
import {
  TBody,
  TD,
  TH,
  THead,
  Table,
  TableContainer,
  TR,
} from "@/components/ui";
import { etiquetaPeriodo } from "@/lib/format";
import { montoConSigno, sumarMontos, totalPorMes, type FilaDeMatriz } from "@/features/bancos/matrizMesAMes";
import { cn } from "@/lib/cn";

/**
 * LAS DOS COLUMNAS QUE NO SE VAN (16-dic-2026).
 *
 * Medido con doce meses: la matriz pide 1.166 px. En una ventana de 1600 caben justos; en una de
 * 1024 el área útil es de 590 —la ventana menos los 434 px del menú y los márgenes— y la tabla
 * necesita 1.093. `TableContainer` la deja arrastrarse de lado, y ahí está la trampa que ya se
 * cobró esta pantalla una vez: **nada avisa de que falta algo**, y lo que queda escondido a la
 * derecha es justamente la columna del TOTAL, que es la que se busca.
 *
 * Por eso la primera columna y la del total se quedan fijas: se arrastran los MESES, que es lo
 * que sobra, y nunca se pierde de vista de qué partida es la fila ni en cuánto cerró. El fondo
 * tiene que ser OPACO —no `/60` ni `/40`— o los montos que pasan por debajo se leen encima.
 */
const ANCLA_IZQ = "sticky left-0 z-10 border-r border-border";
const ANCLA_DER = "sticky right-0 z-10 border-l border-border";

/** «ago 26»: el mes en la forma corta que cabe en una columna. */
export function mesCorto(periodo: string): string {
  const [nombre, anio] = etiquetaPeriodo(periodo).split(" ");
  if (!nombre || !anio) return periodo;
  return `${nombre.slice(0, 3).toLowerCase()} ${anio.slice(-2)}`;
}

/** Lo que hay que decir de un mes además de su nombre. */
export interface MarcaDeMes {
  periodo: string;
  enCurso?: boolean;
  aMedias?: boolean;
}

function CeldaMonto({
  monto,
  periodo,
  sinDato,
  rojoSiNegativo,
  favorSiPositivo,
  fuerte,
}: {
  monto: string;
  periodo: string;
  sinDato: string;
  rojoSiNegativo?: boolean;
  favorSiPositivo?: boolean;
  fuerte?: boolean;
}) {
  if (monto === "") {
    return (
      <TD className="!px-2 text-right text-xs text-content-muted">
        <span title={`${sinDato} en ${etiquetaPeriodo(periodo)}`}>–</span>
      </TD>
    );
  }
  const negativo = monto.trim().startsWith("-");
  const aFavor = favorSiPositivo && !negativo && Number(monto) !== 0;
  return (
    <TD
      className={cn(
        "!px-2 text-right text-xs tabular-nums",
        rojoSiNegativo && negativo && "text-negativo",
        aFavor && "text-positivo",
        !(rojoSiNegativo && negativo) && !aFavor && "text-content",
        fuerte && "font-semibold",
      )}
    >
      {/* EL SIGNO «+» ES EL DATO, no un adorno: en una fila de doce celdas es lo que distingue
          de un vistazo el mes que superó la meta del que se quedó corto. */}
      {(aFavor ? "+" : "") + montoConSigno(monto)}
    </TD>
  );
}

/**
 * El total de una fila, donde el VACÍO no es cero.
 *
 * Lo tenían las filas del pie y no las del detalle, y se vio el 17-dic con una partida sin
 * ingreso en todo el rango: doce guiones y un **0** al final. El guion dice «acá no pasó nada» y
 * el cero dice «se midió y dio cero»; en la misma fila una cosa desmiente a la otra, y la que se
 * lee es el total. Mismo defecto que ya había cerrado `sumarMontos` del lado del cálculo.
 */
function TotalDeFila({ total, rojoSiNegativo }: { total: string; rojoSiNegativo?: boolean }) {
  if (total === "") return <span className="font-normal text-content-muted">–</span>;
  return (
    <span className={cn(rojoSiNegativo && total.trim().startsWith("-") && "text-negativo")}>
      {montoConSigno(total)}
    </span>
  );
}

export function MatrizMesAMes({
  meses,
  filas,
  etiquetaPrimeraColumna,
  sinDato,
  totalDelDetalle,
  nota,
}: {
  meses: MarcaDeMes[];
  filas: FilaDeMatriz[];
  /** Cómo se llama lo que ocupa las filas de detalle: «Partida». */
  etiquetaPrimeraColumna: string;
  /** Qué significa el guion: «Sin gasto», «Sin ingreso». Se completa con el mes. */
  sinDato: string;
  /** Cómo se rotula la fila que suma el detalle. Vacío = no se dibuja. */
  totalDelDetalle?: { etiqueta: string; sub?: string };
  nota?: string;
}) {
  const detalle = filas.filter((f) => f.papel === "detalle");
  const medidas = filas.filter((f) => f.papel === "medida");
  const porMes = totalPorMes(filas, meses.length);
  // LA COLUMNA DE META APARECE SOLA. Con catorce columnas no sobra ancho para una que hoy
  // estaría entera en guiones: en todo el sistema no hay ni una meta de ingreso declarada. El
  // día que Finanzas cargue el presupuesto de ingreso, se dibuja sin que nadie toque nada.
  const hayMetas = detalle.some((f) => f.meta !== undefined && f.meta !== "");

  return (
    <div className="flex flex-col gap-3">
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH className={cn(ANCLA_IZQ, "z-20 bg-surface-muted")}>{etiquetaPrimeraColumna}</TH>
              {meses.map((m) => (
                <TH key={m.periodo} className="!px-2 text-right">
                  <span title={etiquetaPeriodo(m.periodo)}>{mesCorto(m.periodo)}</span>
                  {/* El mes incompleto se marca EN SU COLUMNA. En la lista vertical la marca
                      iba pegada al nombre del mes; acá la columna es el mes, así que es el
                      mismo lugar. Sin esto, un mes a medio clasificar se lee como un mes flojo. */}
                  {(m.enCurso || m.aMedias) && (
                    <span
                      className={cn(
                        "block text-[10px] font-normal",
                        m.aMedias ? "text-pendiente" : "text-content-muted",
                      )}
                      title={
                        m.aMedias
                          ? "Mes cargado pero sin clasificar del todo: lo que se ve está por debajo de lo real."
                          : "El mes todavía no cierra."
                      }
                    >
                      {m.aMedias ? "incompl." : "en curso"}
                    </span>
                  )}
                </TH>
              ))}
              {hayMetas && <TH className="!px-2 text-right">Meta</TH>}
              <TH className={cn(ANCLA_DER, "z-20 bg-surface-muted text-right")}>Total</TH>
            </TR>
          </THead>
          <TBody>
            {detalle.map((f) => (
              <TR key={f.clave}>
                <TD className={cn(ANCLA_IZQ, "bg-surface")}>
                  {/* El override va en un div adentro: `cn` no es tailwind-merge y la clase de
                      la celda no pisaría el `whitespace-nowrap` de la primitiva. */}
                  <div className="max-w-56 whitespace-normal font-medium">
                    {f.etiqueta}
                    {(f.sub || f.movs !== undefined) && (
                      <span className="block text-xs font-normal text-content-muted">
                        {/* EL CONTEO VA PEGADO AL NOMBRE, no en una columna: con catorce ya no
                            sobra ancho. ₡5 175 150 en un movimiento y en cuarenta son dos cosas
                            distintas, y es lo primero que se mira cuando un monto sorprende. */}
                        {[f.sub, f.movs === undefined ? "" : `${f.movs.toLocaleString("es-CR")} mov.`]
                          .filter(Boolean)
                          .join(" · ")}
                      </span>
                    )}
                  </div>
                </TD>
                {meses.map((m, i) => (
                  <CeldaMonto
                    key={m.periodo}
                    monto={f.montos[i] ?? ""}
                    periodo={m.periodo}
                    sinDato={sinDato}
                    rojoSiNegativo={f.rojoSiNegativo}
                    favorSiPositivo={f.favorSiPositivo}
                  />
                ))}
                {hayMetas && (
                  <TD className="!px-2 text-right text-xs tabular-nums text-content-muted">
                    {f.meta ? (
                      montoConSigno(f.meta)
                    ) : (
                      <span title={`${f.etiqueta} no tiene meta declarada`}>–</span>
                    )}
                  </TD>
                )}
                <TD className={cn(ANCLA_DER, "bg-surface text-right font-semibold tabular-nums")}>
                  <TotalDeFila total={f.total} />
                </TD>
              </TR>
            ))}

            {detalle.length > 0 && totalDelDetalle && (
              <TR className="border-t-2 border-border bg-surface-muted/60">
                <TD className={cn(ANCLA_IZQ, "bg-surface-muted font-semibold text-content")}>
                  <div className="whitespace-normal">
                    {totalDelDetalle.etiqueta}
                    {totalDelDetalle.sub && (
                      <span className="block text-xs font-normal text-content-muted">
                        {totalDelDetalle.sub}
                      </span>
                    )}
                  </div>
                </TD>
                {meses.map((m, i) => (
                  <CeldaMonto
                    key={m.periodo}
                    monto={porMes[i] ?? ""}
                    periodo={m.periodo}
                    sinDato={sinDato}
                    fuerte
                  />
                ))}
                {/* La fila del pie no tiene meta propia, pero SÍ tiene que ocupar la columna:
                    una celda de menos corre toda la fila y los montos quedan bajo otro rótulo. */}
                {hayMetas && <TD className="!px-2" />}
                <TD className={cn(ANCLA_DER, "bg-surface-muted text-right font-semibold tabular-nums")}>
                  <TotalDeFila total={sumarMontos(detalle.map((f) => f.total))} />
                </TD>
              </TR>
            )}

            {/* LAS MEDIDAS VAN AL PIE Y SEPARADAS. No son una parte más del total: son otra
                lectura del mismo monto, y mezclarlas con el detalle invita a sumarlas. */}
            {medidas.map((f, idx) => (
              <TR
                key={f.clave}
                className={cn(
                  "bg-surface-muted/40",
                  idx === 0 && detalle.length > 0 && "border-t-2 border-border",
                )}
              >
                <TD className={cn(ANCLA_IZQ, "bg-surface-muted font-medium text-content")}>
                  <div className="whitespace-normal">
                    {f.etiqueta}
                    {f.sub && (
                      <span className="block text-xs font-normal text-content-muted">{f.sub}</span>
                    )}
                  </div>
                </TD>
                {meses.map((m, i) => (
                  <CeldaMonto
                    key={m.periodo}
                    monto={f.montos[i] ?? ""}
                    periodo={m.periodo}
                    sinDato={f.etiqueta}
                    rojoSiNegativo={f.rojoSiNegativo}
                    favorSiPositivo={f.favorSiPositivo}
                  />
                ))}
                {hayMetas && <TD className="!px-2" />}
                <TD className={cn(ANCLA_DER, "bg-surface-muted text-right font-semibold tabular-nums")}>
                  <TotalDeFila total={f.total} rojoSiNegativo={f.rojoSiNegativo} />
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </TableContainer>

      <p className="text-xs text-content-muted">
        Montos en colones, los meses en columnas. El guion es un mes sin movimiento; en las filas
        del pie que no son plata, que no hay monto declarado. Si los meses no caben, la tabla se
        arrastra de lado: la partida y el total se quedan fijos.{nota ? ` ${nota}` : ""}
      </p>
    </div>
  );
}
