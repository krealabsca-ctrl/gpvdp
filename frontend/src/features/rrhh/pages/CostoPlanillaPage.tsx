/**
 * RRHH — Costo de planilla (/rrhh/costo-planilla).
 *
 * El dashboard da el costo del MES y de la empresa entera. Esta pantalla abre el mismo costo por
 * PERSONA y por DEPARTAMENTO sobre un rango de meses, con las cargas renglón por renglón: es lo
 * que hace falta para decidir sobre la estructura de la planilla en vez de sobre un mes suelto.
 *
 * LAS DOS TABLAS SON A PROPÓSITO. La de arriba dice lo que sale de la empresa; la de abajo, lo
 * que esa misma plata es del otro lado: aguinaldo y cesantía apartados, días de vacaciones
 * ganados y aporte a la pensión de cada quien. Un estudio de costo que solo muestra la primera
 * no está midiendo el costo, está midiendo la conveniencia — y por eso van juntas y no en
 * pantallas distintas.
 *
 * Guardarraíl: acá no hay base alternativa, ni comparación contra otro régimen, ni indicador de
 * «ahorro por no reportar». Lo que se mide es el costo real y completo sobre la base íntegra.
 */

import { useMemo, useState, type ReactNode } from "react";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
  ErrorState,
  EmptyState,
  LoadingState,
  PageHeader,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
  Badge,
} from "@/components/ui";
import { formatMoneda, toNumber } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { useCostoPlanilla } from "@/features/rrhh/hooks";
import type { EstudioCarga, EstudioMontos } from "@/api/rrhh";

/** Ventana por defecto: un año móvil. */
const MESES_POR_DEFECTO = 12;

/**
 * mesActual y mesesAntes normalizan al día 1 ANTES de restar. Restando sobre el día de hoy, un
 * 31 se desborda al mes siguiente (31 de marzo menos un mes es 3 de marzo) y la ventana saldría
 * corrida sin que se note.
 */
function mesActual(): string {
  const hoy = new Date();
  return `${hoy.getFullYear()}-${String(hoy.getMonth() + 1).padStart(2, "0")}`;
}

function mesesAntes(n: number): string {
  const hoy = new Date();
  const d = new Date(hoy.getFullYear(), hoy.getMonth() - n, 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
}

/** Porcentaje con dos decimales: la carga patronal real es 26,83 % y redondear a 27 % engaña. */
function pct(valor: string): string {
  const n = toNumber(valor);
  if (!Number.isFinite(n)) return "—";
  return `${n.toLocaleString("es-CR", { minimumFractionDigits: 2, maximumFractionDigits: 2 })} %`;
}

/** Días con dos decimales (el saldo de vacaciones se acumula por fracción de mes). */
function dias(valor: string): string {
  const n = toNumber(valor);
  if (!Number.isFinite(n)) return "—";
  return n.toLocaleString("es-CR", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

/**
 * Encabezado de columna que puede quebrar en dos líneas.
 *
 * Los rótulos de los derechos son frases —«Aguinaldo apartado», «Aporte a su pensión»— y en una
 * sola línea piden 170 px cuando la cifra de abajo ocupa 114: el ancho de la tabla lo terminaba
 * mandando el texto del encabezado y no el dato. Acortar los rótulos sería la otra salida, pero
 * «Aguinaldo» a secas no dice que es lo APARTADO en el rango y no la liquidación.
 *
 * El quiebre va en un `span` adentro y no en el `TH`: `cn` concatena sin tailwind-merge, así que
 * una clase pasada por `className` no le gana al `whitespace-nowrap` de la primitiva.
 */
function THQuiebra({ children }: { children: ReactNode }) {
  return (
    <TH className="text-right">
      <span className="whitespace-normal">{children}</span>
    </TH>
  );
}

function Cifra({ rotulo, valor, nota }: { rotulo: string; valor: string; nota?: string }) {
  return (
    <div className="flex flex-col gap-1">
      <span className="text-xs uppercase tracking-wide text-muted-foreground">{rotulo}</span>
      <span className="text-2xl font-semibold tabular-nums">{valor}</span>
      {nota ? <span className="text-xs text-muted-foreground">{nota}</span> : null}
    </div>
  );
}

export function CostoPlanillaPage() {
  const [desde, setDesde] = useState(() => mesesAntes(MESES_POR_DEFECTO - 1));
  const [hasta, setHasta] = useState(() => mesActual());
  const { data, isLoading, isError, error } = useCostoPlanilla(desde, hasta);

  const { patronales, obreras } = useMemo(() => {
    const cargas = data?.cargas ?? [];
    return {
      patronales: cargas.filter((c: EstudioCarga) => c.lado === "PATRONAL"),
      obreras: cargas.filter((c: EstudioCarga) => c.lado === "OBRERO"),
    };
  }, [data]);

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Costo de planilla"
        description="El costo cargado por persona y por departamento, y los derechos que cada quien acumula."
      />

      <Card>
        <CardContent className="flex flex-wrap items-end gap-4 pt-6">
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-muted-foreground">Desde</span>
            <input
              type="month"
              value={desde}
              onChange={(e) => setDesde(e.target.value)}
              className="h-9 rounded-md border border-input bg-background px-3 text-sm"
            />
          </label>
          <label className="flex flex-col gap-1 text-sm">
            <span className="text-muted-foreground">Hasta</span>
            <input
              type="month"
              value={hasta}
              onChange={(e) => setHasta(e.target.value)}
              className="h-9 rounded-md border border-input bg-background px-3 text-sm"
            />
          </label>
          {data ? (
            <p className="text-sm text-muted-foreground">
              {data.meses === 0
                ? "No hay ninguna corrida en ese rango."
                : `${data.meses} ${data.meses === 1 ? "mes" : "meses"} con planilla en el rango. Los promedios se dividen entre eso, no entre los meses del calendario.`}
            </p>
          ) : null}
        </CardContent>
      </Card>

      {isLoading && !data ? <LoadingState /> : null}
      {isError ? <ErrorState message={mensajeError(error)} /> : null}

      {data && data.meses === 0 ? (
        <EmptyState message="Sin planilla en ese rango: elegí meses que tengan corrida, porque el costo sale de las colillas y no de las fichas." />
      ) : null}

      {data && data.meses > 0 ? (
        <>
          <Card>
            <CardHeader>
              <CardTitle>Lo que cuesta</CardTitle>
              <CardDescription>
                Costo total = salario devengado + cargas patronales + provisiones. Las provisiones
                entran porque son derechos ya ganados: dejarlas afuera haría ver la planilla más
                barata de lo que es.
              </CardDescription>
            </CardHeader>
            <CardContent className="grid grid-cols-2 gap-6 lg:grid-cols-4">
              <Cifra
                rotulo="Costo total del rango"
                valor={formatMoneda(data.total.costo_total)}
                nota={`${data.total.personas} ${data.total.personas === 1 ? "persona" : "personas"}`}
              />
              <Cifra
                rotulo="Promedio mensual"
                valor={formatMoneda(data.total.promedio_mensual)}
                nota={`÷ ${data.meses} ${data.meses === 1 ? "mes" : "meses"} con planilla`}
              />
              <Cifra
                rotulo="Por cada ₡100 de salario"
                valor={pct(data.total.costo_por_100).replace(" %", "")}
                nota="colones de costo total"
              />
              <Cifra rotulo="Base CCSS del rango" valor={formatMoneda(data.total.base_ccss)} />
            </CardContent>
            <CardContent className="grid grid-cols-2 gap-6 border-t pt-6 lg:grid-cols-4">
              <Cifra rotulo="Salario devengado" valor={formatMoneda(data.total.bruto)} />
              <Cifra rotulo="Cargas patronales" valor={formatMoneda(data.total.patronal)} />
              <Cifra
                rotulo="Provisiones"
                valor={formatMoneda(data.total.provisiones)}
                nota={`Aguinaldo ${formatMoneda(data.total.prov_aguinaldo)} · Vacaciones ${formatMoneda(
                  data.total.prov_vacaciones,
                )} · Cesantía ${formatMoneda(data.total.prov_cesantia)}`}
              />
              <Cifra
                rotulo="Neto depositado"
                valor={formatMoneda(data.total.neto)}
                nota={`CCSS obrero ${formatMoneda(data.total.ccss_obrero)} · Renta ${formatMoneda(data.total.renta)}`}
              />
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>A dónde va cada carga</CardTitle>
              <CardDescription>
                Tal como se calculó cada mes: el porcentaje viene pegado al renglón de la colilla,
                no del parámetro de hoy. Si alguien cambió un porcentaje a mitad de año, acá se ven
                los dos renglones.
              </CardDescription>
            </CardHeader>
            <CardContent className="grid gap-6 lg:grid-cols-2">
              <div>
                <h3 className="mb-2 text-sm font-medium">Las paga la empresa</h3>
                <TablaCargas filas={patronales} />
              </div>
              <div>
                <h3 className="mb-2 text-sm font-medium">Se le descuentan a la persona</h3>
                <TablaCargas filas={obreras} />
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Por departamento</CardTitle>
              <CardDescription>
                El peso de cada área sobre el costo total: es la cifra con la que se decide dónde
                mirar primero.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <TableContainer>
                <Table>
                  <THead>
                    <TR>
                      <TH>Departamento</TH>
                      <TH className="text-right">Personas</TH>
                      <TH className="text-right">Salario</TH>
                      <TH className="text-right">Patronal</TH>
                      <TH className="text-right">Provisiones</TH>
                      <TH className="text-right">Costo total</TH>
                      <TH className="text-right">% del costo</TH>
                    </TR>
                  </THead>
                  <TBody>
                    {data.departamentos.map((d) => (
                      <TR key={d.departamento}>
                        <TD>{d.departamento}</TD>
                        <TD className="text-right tabular-nums">{d.personas}</TD>
                        <TD className="text-right tabular-nums">{formatMoneda(d.bruto)}</TD>
                        <TD className="text-right tabular-nums">{formatMoneda(d.patronal)}</TD>
                        <TD className="text-right tabular-nums">{formatMoneda(d.provisiones)}</TD>
                        <TD className="text-right font-medium tabular-nums">
                          {formatMoneda(d.costo_total)}
                        </TD>
                        <TD className="text-right tabular-nums">{pct(d.pct_del_costo)}</TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Por persona — lo que cuesta</CardTitle>
              <CardDescription>
                «Por ₡100» es la columna comparable entre personas: el monto absoluto solo dice
                quién gana más, y por eso va pegada al costo total y no al final de la fila. El
                departamento y el salario base van bajo el nombre y bajo el devengado: son el dato
                de quién es la persona y cuánto tiene pactado, no renglones del costo del rango.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <TableContainer>
                <Table>
                  <THead>
                    <TR>
                      <TH>Persona</TH>
                      <TH className="text-right">Devengado</TH>
                      <TH className="text-right">Patronal</TH>
                      <TH className="text-right">Provisiones</TH>
                      <TH className="text-right">Costo total</TH>
                      <TH className="text-right">Por ₡100</TH>
                      <TH className="text-right">Promedio/mes</TH>
                    </TR>
                  </THead>
                  <TBody>
                    {data.personas.map((p) => (
                      <TR key={p.empleado_id}>
                        {/* El ancho y el quiebre van en los DIV, no en el TD: `cn` concatena sin
                            tailwind-merge, así que un `whitespace-normal` puesto en el TD queda
                            conviviendo con el `whitespace-nowrap` de la primitiva y pierde — el
                            texto se sale de la celda en vez de quebrar.
                            Acotado a 14rem porque sin eso un puesto largo —«Director de Gestiones
                            Financieras»— estira la columna 100 px y empuja «Por ₡100» fuera de la
                            pantalla en una laptop de 1280. El ancho de la tabla no puede depender
                            de cuán largo sea el nombre de un puesto. */}
                        <TD>
                          <div className="max-w-[14rem] font-medium whitespace-normal">
                            {p.nombre}
                          </div>
                          <div className="max-w-[14rem] text-xs whitespace-normal text-muted-foreground">
                            {p.departamento} · {p.puesto || "Sin puesto"} · {p.identificacion}
                          </div>
                        </TD>
                        <TD className="text-right tabular-nums">
                          {formatMoneda(p.bruto)}
                          {/* El salario base NO es una suma del rango como el resto de la fila:
                              es el de la colilla más reciente, o sea lo pactado hoy. Va rotulado
                              para que nadie lo lea como «lo que se le pagó». */}
                          <div className="text-xs font-normal text-muted-foreground">
                            base {formatMoneda(p.salario_base)}
                          </div>
                        </TD>
                        <TD className="text-right tabular-nums">{formatMoneda(p.patronal)}</TD>
                        <TD className="text-right tabular-nums">{formatMoneda(p.provisiones)}</TD>
                        <TD className="text-right font-medium tabular-nums">
                          {formatMoneda(p.costo_total)}
                        </TD>
                        <TD className="text-right tabular-nums">
                          {pct(p.costo_por_100).replace(" %", "")}
                        </TD>
                        <TD className="text-right tabular-nums">
                          {formatMoneda(p.promedio_mensual)}
                        </TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle>Por persona — lo que esa misma plata es del otro lado</CardTitle>
              <CardDescription>
                Cada colón de la tabla de arriba es un derecho de alguien. Los días de vacaciones
                salen del saldo por antigüedad (el mismo que usan el autoservicio y el finiquito);
                el aguinaldo y la cesantía son lo PROVISIONADO en el rango, no la liquidación
                legal, que la calcula el finiquito con la escala del Código de Trabajo.
              </CardDescription>
            </CardHeader>
            <CardContent>
              <TableContainer>
                <Table>
                  <THead>
                    <TR>
                      <TH>Persona</TH>
                      <THQuiebra>Aguinaldo apartado</THQuiebra>
                      <THQuiebra>Cesantía apartada</THQuiebra>
                      <THQuiebra>Vacaciones ganadas</THQuiebra>
                      <THQuiebra>Días pendientes</THQuiebra>
                      <THQuiebra>Aporte a su pensión</THQuiebra>
                      <THQuiebra>FCL</THQuiebra>
                    </TR>
                  </THead>
                  <TBody>
                    {data.personas.map((p) => (
                      <TR key={p.empleado_id}>
                        <TD className="font-medium">{p.nombre}</TD>
                        <TD className="text-right tabular-nums">
                          {formatMoneda(p.derechos.aguinaldo_provisionado)}
                        </TD>
                        <TD className="text-right tabular-nums">
                          {formatMoneda(p.derechos.cesantia_provisionada)}
                        </TD>
                        <TD className="text-right tabular-nums">
                          {dias(p.derechos.vacaciones_dias_acumulados)} d
                          <div className="text-xs text-muted-foreground">
                            disfrutados {dias(p.derechos.vacaciones_dias_disfrutados)} d
                          </div>
                        </TD>
                        <TD className="text-right tabular-nums">
                          {dias(p.derechos.vacaciones_dias_pendientes)} d
                        </TD>
                        <TD className="text-right tabular-nums">
                          {p.derechos.identificado ? (
                            formatMoneda(p.derechos.aporte_pension)
                          ) : (
                            <Badge tone="neutral">no identificado</Badge>
                          )}
                        </TD>
                        <TD className="text-right tabular-nums">
                          {p.derechos.identificado ? (
                            formatMoneda(p.derechos.aporte_fcl)
                          ) : (
                            <Badge tone="neutral">no identificado</Badge>
                          )}
                        </TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
            </CardContent>
          </Card>
        </>
      ) : null}
    </div>
  );
}

function TablaCargas({ filas }: { filas: EstudioCarga[] }) {
  if (filas.length === 0) {
    return <p className="text-sm text-muted-foreground">Sin renglones en el rango.</p>;
  }
  return (
    <TableContainer>
      <Table>
        <THead>
          <TR>
            <TH>Renglón</TH>
            <TH className="text-right">Monto</TH>
            <TH className="text-right">% del salario</TH>
          </TR>
        </THead>
        <TBody>
          {filas.map((c) => (
            <TR key={`${c.lado}-${c.nombre}`}>
              {/* El renglón quiebra línea; las dos columnas de cifras no. Estas dos tablas van
                  lado a lado en media pantalla, así que el nombre más largo —«CCSS · SEM
                  (Enfermedad y Maternidad) (5.5%)», 338 px— desbordaba el contenedor por 3 px y
                  aparecía una barra de scroll por un pelo. El nombre lo escribe la empresa en
                  Parámetros: el ancho de la tabla no puede depender de cuán largo lo ponga.
                  El quiebre va en el DIV porque `cn` no pisa el `whitespace-nowrap` del TD. */}
              <TD>
                <div className="whitespace-normal">{c.nombre}</div>
              </TD>
              <TD className="text-right tabular-nums">{formatMoneda(c.monto)}</TD>
              <TD className="text-right tabular-nums">{pct(c.pct_del_bruto)}</TD>
            </TR>
          ))}
        </TBody>
      </Table>
    </TableContainer>
  );
}

/** `EstudioMontos` se usa por sus campos en las tablas; el import explícito evita el any. */
export type { EstudioMontos };
