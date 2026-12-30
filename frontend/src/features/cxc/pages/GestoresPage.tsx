/**
 * CxC — Gestores (/cxc/gestores). Quién cobra qué.
 *
 * POR QUÉ EXISTE. El archivo del sistema de origen trae un NOMBRE en la columna «Gestor»
 * —«Tatiana Yescas»— y con eso basta para repartir la cartera y medirla. Pero no basta para que
 * esa persona ENTRE al sistema y vea lo suyo: para eso su gestor tiene que estar vinculado a un
 * usuario del ERP, y ese vínculo solo lo puede hacer alguien que conozca a la gente.
 *
 * Es decir: esta pantalla es la que convierte una lista de nombres en un reparto de trabajo.
 *
 * Lo que NO hace: crear usuarios. Vincular no da acceso a nada por sí solo —el usuario ya existía
 * y ya tenía sus permisos—; lo único que cambia es qué cartera ve como propia.
 */

import { useState } from "react";
import { UserCog, UserX } from "lucide-react";
import type { GestorCxc } from "@/api/cxc";
import {
  Button,
  Card,
  CardContent,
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
  useToast,
} from "@/components/ui";
import { useNavigate } from "react-router-dom";
import { cn } from "@/lib/cn";
import { formatMoneda } from "@/lib/format";
import { mensajeError } from "@/lib/apiError";
import { useTienePermiso } from "@/features/auth/permisos";
import { useGestores, useGuardarGestor } from "@/features/cxc/hooks";

/**
 * Pinta un indicador contra su meta — y SOLO si hay meta.
 *
 * Es la regla que contesta «qué se le mide al gestor»: Cobranza pone la meta en Parámetros y ese
 * indicador pasa a evaluarse; la borra y vuelve a ser informativo. Sin meta no se pinta nada,
 * porque un color es un juicio y el ERP no tiene criterio propio sobre si 40 % está bien.
 *
 * Antes el cumplimiento de promesas se pintaba de rojo bajo 50 % con el 50 escrito en el código:
 * un juicio de negocio que nadie había decidido y que no se podía cambiar sin un programador.
 */
// Un indicador contra su meta. Sin meta no se pinta: un color es un juicio, y el sistema no tiene
// criterio propio sobre si 40 % está bien.
//
// `techo` invierte la comparación para los indicadores donde MENOS es mejor, como la cartera sin
// gestionar: ahí la meta es el máximo tolerable y pasarse es lo que incumple. Sin esto, abandonar
// más cartera se pintaría de verde.
function contraMeta(valor: string, meta: number | undefined, techo = false) {
  const n = Number(valor);
  if (meta === undefined || Number.isNaN(n)) {
    return { clase: "text-content-muted", leyenda: null };
  }
  const cumple = techo ? n <= meta : n >= meta;
  return {
    clase: cumple ? "text-positivo" : "text-danger",
    leyenda: techo ? ` · tope ${meta} %` : ` · meta ${meta} %`,
  };
}

export function GestoresPage() {
  const navigate = useNavigate();
  // Qué gestor está cambiando de usuario. El selector ocupaba una columna fija de 248 px en
  // TODAS las filas para algo que se toca una vez al año; ahora se abre en la fila que se edita.
  const [editandoUsuario, setEditandoUsuario] = useState("");
  const toast = useToast();
  const puede = useTienePermiso();
  const gestoresQ = useGestores();
  const guardar = useGuardarGestor();
  const [nuevo, setNuevo] = useState("");

  const editable = puede("cxc.asignar_gestor");
  const data = gestoresQ.data;
  // Las metas que Cobranza puso en Parámetros. Una clave ausente deja el indicador informativo.
  const meta = (valor: string, clave: string, techo = false) =>
    contraMeta(valor, data?.metas?.[clave], techo);
  const items = data?.items ?? [];
  const candidatos = data?.candidatos ?? [];
  // QUÉ COLUMNAS TIENEN ALGO QUE DECIR. Una columna donde todas las filas dicen «sin medir» no
  // informa: ocupa ancho y obliga a arrastrar la tabla para leer las que sí traen datos.
  // El saldo más grande manda el ancho de las barras: así se comparan ENTRE SÍ y no cada una
  // contra sí misma. Mínimo 1 para no dividir entre cero cuando nadie tiene cartera.
  const saldoMayor = Math.max(...items.map((g) => Number(g.saldo) || 0), 1);
  const recuperadoMayor = Math.max(...items.map((g) => Number(g.recuperado) || 0), 1);
  const hayPromesas = items.some((g) => g.promesas > 0);
  const hayContactos = items.some((g) => g.contactos > 0);
  const hayDatos = items.some((g) => g.datos_marcados > 0);
  const hayTrabajo =
    Boolean(data?.hay_cobros) || Boolean(data?.hay_gestiones) || hayPromesas || hayContactos || hayDatos;

  const vincular = (id: string, nombre: string, usuarioId: string) => {
    guardar.mutate(
      { id, nombre, usuario_id: usuarioId },
      {
        onSuccess: () =>
          toast.success(
            usuarioId
              ? "Vinculado. Esa persona ya ve estos contratos en «Mi cartera»."
              : "Desvinculado. El gestor conserva su cartera, pero nadie la ve como propia.",
          ),
        onError: (e) => toast.error(mensajeError(e)),
      },
    );
  };

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Gestores de cobro"
        description="Quién cobra cada parte de la cartera. Vincular a un gestor con su usuario es lo que le permite entrar y ver lo suyo."
      />

      {gestoresQ.isPending ? (
        <LoadingState label="Cargando los gestores" />
      ) : gestoresQ.isError ? (
        <ErrorState message={mensajeError(gestoresQ.error)} onRetry={() => gestoresQ.refetch()} />
      ) : (
        <>
          {/* LOS QUE NO TIENEN DUEÑO, ARRIBA Y CON SU NÚMERO.
              Es la lista de trabajo del supervisor: el dato que dice cuánto falta por repartir.
              Lleva al filtro ya puesto, porque un número que no lleva a sus filas no sirve. */}
          {(data?.sin_asignar ?? 0) > 0 && (
            <Card>
              <CardContent className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <p className="text-sm font-medium">
                    {data?.sin_asignar.toLocaleString("es-CR")} contratos todavía no tienen gestor
                  </p>
                  <p className="text-xs text-content-muted">
                    Se reparten desde Cartera: filtre «Sin asignar» y páseselo a alguien con «Pasarle lo filtrado a».
                  </p>
                </div>
                <Button variant="secondary" onClick={() => navigate("/cxc/cartera")}>
                  Ir a repartirlos
                </Button>
              </CardContent>
            </Card>
          )}

          {/* EL CAMINO A LA REGLA, desde donde se lee el número. Las metas decidían el color
              de esta pantalla y solo se podían tocar en la parrilla técnica de parámetros, que
              nada acá nombraba (23-dic-2026). */}
          <div className="flex justify-end">
            <button
              type="button"
              className="text-xs text-accent hover:underline"
              onClick={() => navigate("/cxc/parametros?tab=medicion")}
            >
              Cómo se mide al gestor
            </button>
          </div>

          {items.length === 0 ? (
            <EmptyState
              message={
                "Todavía no hay gestores. Se crean solos al importar la cartera —de la columna «Gestor» del archivo— " +
                "o se agregan acá."
              }
            />
          ) : (
            <>
              <TableContainer>
                <Table>
                  <THead>
                    <TR>
                      <TH>Gestor</TH>
                      <TH className="text-right">Contratos</TH>
                      <TH className="text-right">Cartera</TH>
                      <TH className="text-right">Vencido</TH>
                      <TH className="text-right">
                        <div className="whitespace-normal">Mora más vieja</div>
                      </TH>
                      <TH className="text-right">
                        <div className="whitespace-normal">Sin gestionar</div>
                      </TH>
                      {/* LA COLUMNA QUE SE LLEVA EL SOBRANTE. Antes la tabla se encogía a su
                          ancho natural y dejaba media pantalla en blanco; el espacio ahora
                          muestra de un vistazo lo que las cifras obligan a comparar a mano:
                          quién lleva la cartera más grande y qué parte está vencida. */}
                      <TH style={{ width: "100%" }}>Tamaño y estado</TH>
                    </TR>
                  </THead>
                  {/* UNA LÍNEA POR CELDA.
                      Cada celda traía dos o tres renglones —monto, monto vencido, porcentaje—
                      y la parrilla se leía como un muro: «el exceso de letra hace que se vea
                      saturado, no limpio» (23-dic-2026). Lo que se compara entre filas es UN
                      número; el detalle que lo respalda vive en el `title` de la celda, a un
                      segundo de distancia, y deja la fila legible de un vistazo. */}
                  <TBody>
                    {items.map((g) => (
                      <TR key={g.id}>
                        <TD>
                          <div className="flex items-center gap-1.5">
                            {/* El nombre ES el camino a su cartera: un renglón aparte que
                                dijera «Ver y repartir su cartera» era una línea de letra en
                                cada fila para lo que el color del nombre ya anuncia. */}
                            <button
                              type="button"
                              className="font-medium text-accent hover:underline"
                              onClick={() => navigate(`/cxc/cartera?gestor_id=${g.id}`)}
                              title={`Ver y repartir los contratos de ${g.nombre}`}
                            >
                              {g.nombre}
                            </button>
                            <UsuarioDelGestor
                              g={g}
                              editable={editable}
                              editando={editandoUsuario === g.id}
                              abrir={() => setEditandoUsuario(g.id)}
                              cerrar={() => setEditandoUsuario("")}
                              candidatos={candidatos}
                              guardando={guardar.isPending}
                              vincular={vincular}
                            />
                          </div>
                        </TD>
                        <TD className="text-right tabular-nums">
                          {g.contratos.toLocaleString("es-CR")}
                        </TD>
                        <TD className="text-right tabular-nums">{formatMoneda(g.saldo)}</TD>
                        {/* El PORCENTAJE es lo que deja comparar a quien lleva 100 contratos con
                            quien lleva 10.000; el monto exacto está al lado, en «Cartera». */}
                        <TD
                          className={cn(
                            "text-right tabular-nums",
                            Number(g.pct_vencido) >= 50 ? "text-danger" : "",
                          )}
                          title={`${formatMoneda(g.vencido)} vencidos de ${formatMoneda(g.saldo)}`}
                        >
                          {g.pct_vencido} %
                        </TD>
                        <TD className="text-right tabular-nums">
                          {g.mora_mas_vieja > 0 ? (
                            `${g.mora_mas_vieja.toLocaleString("es-CR")} días`
                          ) : (
                            <span className="text-content-muted">—</span>
                          )}
                        </TD>
                        {/* Cartera abandonada: mira HOY y hacia atrás, no el período de arriba.
                            Y es un TECHO: acá menos es mejor, por eso el tercer argumento. */}
                        <TD
                          className={cn(
                            "text-right tabular-nums",
                            g.exigibles > 0 ? meta(g.pct_sin_gestionar, "sin_gestionar", true).clase : "",
                          )}
                          title={
                            g.exigibles > 0
                              ? `${g.sin_gestionar.toLocaleString("es-CR")} de ${g.exigibles.toLocaleString("es-CR")} contratos vencidos sin tocar${meta(g.pct_sin_gestionar, "sin_gestionar", true).leyenda}`
                              : "No tiene nada vencido"
                          }
                        >
                          {g.exigibles > 0 ? (
                            `${g.pct_sin_gestionar} %`
                          ) : (
                            <span className="text-content-muted">—</span>
                          )}
                        </TD>
                        {/* La barra entera es el saldo de este gestor COMPARADO con el del que
                            más lleva; la parte oscura, lo vencido dentro de ese saldo. Dos
                            preguntas que las cifras obligan a resolver de memoria —quién carga
                            más y quién carga peor— quedan en una sola mirada.
                            El color acompaña al número, nunca lo reemplaza: las cifras exactas
                            siguen en la columna «Cartera». */}
                        <TD>
                          <div
                            className="mr-2 h-2.5 overflow-hidden rounded-sm bg-positivo/25"
                            style={{
                              width: `${Math.max((Number(g.saldo) || 0) / saldoMayor, 0.02) * 100}%`,
                            }}
                            title={`${formatMoneda(g.saldo)} en cartera · ${g.pct_vencido} % vencido`}
                          >
                            <div
                              className="h-full bg-negativo/80"
                              style={{ width: `${Math.min(Number(g.pct_vencido) || 0, 100)}%` }}
                            />
                          </div>
                        </TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
              {/* Una barra sin leyenda es un adorno. Dice qué se está mirando y, sobre todo,
                  que se comparan ENTRE SÍ: la más larga es la cartera más grande, no el 100 %. */}
              <p className="flex flex-wrap items-center gap-x-3 gap-y-1 px-1 pt-2 text-xs text-content-muted">
                <span className="flex items-center gap-1">
                  <span className="inline-block h-2 w-4 rounded-sm bg-negativo/80" /> vencido
                </span>
                <span className="flex items-center gap-1">
                  <span className="inline-block h-2 w-4 rounded-sm bg-positivo/25" /> al día
                </span>
                <span>El largo de la barra compara el tamaño de una cartera contra la mayor.</span>
              </p>

              {/* ── EL TRABAJO DEL PERÍODO, EN SU PROPIA TABLA ────────────────────────────
                  Estas cinco columnas vivían pegadas a las de cartera: trece en total, 1.717 px
                  metidos en 639 visibles, y cinco de ellas repitiendo «sin medir» en cada fila
                  porque el período no tiene cobros ni gestiones cargadas (23-dic-2026).
                  Columnas que no miden nada no se dibujan en gris: no se dibujan. Lo que falta
                  se dice UNA vez, abajo, en una frase.
                  Separadas responden preguntas distintas: arriba, qué carga lleva cada quien;
                  acá, qué hizo con ella en el período de arriba. */}
              {hayTrabajo && (
                <div className="space-y-2 pt-2">
                  <h2 className="text-sm font-semibold">Qué hizo cada quien en el período</h2>
                  <TableContainer>
                    <Table>
                      <THead>
                        <TR>
                          <TH>Gestor</TH>
                          {data?.hay_cobros && <TH className="text-right">Recuperado</TH>}
                          {data?.hay_cobros && <TH className="text-right">% del vencido</TH>}
                          {data?.hay_gestiones && <TH className="text-right">Trabajado</TH>}
                          {hayPromesas && <TH className="text-right">Promesas</TH>}
                          {data?.hay_gestiones && <TH className="text-right">Contactos</TH>}
                          {hayContactos && <TH className="text-right">Cierre</TH>}
                          {hayDatos && <TH className="text-right">Datos</TH>}
                          {/* Igual que arriba: el sobrante se lo lleva lo que se puede mirar en
                              vez de leer. Acá compara cuánto entró por cada cartera, que con
                              montos de seis cifras no se ve de un vistazo. */}
                          {data?.hay_cobros && (
                            <TH style={{ width: "100%" }}>Cuánto entró, comparado</TH>
                          )}
                        </TR>
                      </THead>
                      {/* UNA LÍNEA POR CELDA, igual que la tabla de arriba: el número que se
                          compara entre filas, y el «X de Y» con su meta en el `title`. */}
                      <TBody>
                        {items.map((g) => (
                          <TR key={g.id}>
                            <TD className="font-medium">{g.nombre}</TD>
                            {data?.hay_cobros && (
                              <TD
                                className="text-right tabular-nums"
                                title={`${g.cobros.toLocaleString("es-CR")} ${g.cobros === 1 ? "cobro" : "cobros"} en el período`}
                              >
                                {formatMoneda(g.recuperado)}
                              </TD>
                            )}
                            {data?.hay_cobros && (
                              <TD
                                className={cn("text-right tabular-nums", meta(g.pct_recuperado, "recuperado").clase)}
                                title={`${g.pct_recuperado} % de lo que estaba vencido al empezar el período${meta(g.pct_recuperado, "recuperado").leyenda}`}
                              >
                                {g.pct_recuperado} %
                              </TD>
                            )}
                            {/* Cuánto de SU cartera se tocó. Contratos distintos, no llamadas:
                                llamar diez veces al mismo cliente no es trabajar diez. */}
                            {data?.hay_gestiones && (
                              <TD
                                className={cn("text-right tabular-nums", meta(g.pct_cobertura, "cobertura").clase)}
                                title={`${g.gestionados.toLocaleString("es-CR")} contratos tocados, ${g.pct_cobertura} % de su cartera${meta(g.pct_cobertura, "cobertura").leyenda}`}
                              >
                                {g.pct_cobertura} %
                              </TD>
                            )}
                            {/* El denominador son las promesas que YA se pueden juzgar: una
                                promesa para dentro de diez días no es un incumplimiento. */}
                            {hayPromesas && (
                              <TD
                                className={cn(
                                  "text-right tabular-nums",
                                  g.promesas_juzgables > 0 ? meta(g.pct_promesas, "promesas").clase : "",
                                )}
                                title={
                                  g.promesas_juzgables > 0
                                    ? `${g.promesas_cumplidas.toLocaleString("es-CR")} cumplidas de ${g.promesas_juzgables.toLocaleString("es-CR")} ya vencidas${meta(g.pct_promesas, "promesas").leyenda}`
                                    : "Sus promesas todavía no vencen: no se pueden juzgar"
                                }
                              >
                                {g.promesas_juzgables > 0 ? (
                                  `${g.pct_promesas} %`
                                ) : (
                                  <span className="text-content-muted">—</span>
                                )}
                              </TD>
                            )}
                            {/* De sus INTENTOS, cuántos llegaron a la persona. Qué cuenta como
                                contacto lo dice el catálogo de resultados, no esta pantalla. */}
                            {data?.hay_gestiones && (
                              <TD
                                className={cn(
                                  "text-right tabular-nums",
                                  g.gestiones > 0 ? meta(g.pct_contactos, "contactos").clase : "",
                                )}
                                title={
                                  g.gestiones > 0
                                    ? `${g.contactos.toLocaleString("es-CR")} contactos de ${g.gestiones.toLocaleString("es-CR")} intentos${meta(g.pct_contactos, "contactos").leyenda}`
                                    : "No registró intentos en el período"
                                }
                              >
                                {g.gestiones > 0 ? (
                                  `${g.pct_contactos} %`
                                ) : (
                                  <span className="text-content-muted">—</span>
                                )}
                              </TD>
                            )}
                            {/* Promesas obtenidas sobre los CONTACTOS y no sobre los intentos: a
                                quien no contesta no se le puede pedir un compromiso. */}
                            {hayContactos && (
                              <TD
                                className={cn(
                                  "text-right tabular-nums",
                                  g.contactos > 0 ? meta(g.pct_promesas_obtenidas, "promesas_obtenidas").clase : "",
                                )}
                                title={
                                  g.contactos > 0
                                    ? `${g.contactos_con_promesa.toLocaleString("es-CR")} de ${g.contactos.toLocaleString("es-CR")} contactos terminaron en promesa${meta(g.pct_promesas_obtenidas, "promesas_obtenidas").leyenda}`
                                    : "No llegó a hablar con nadie"
                                }
                              >
                                {g.contactos > 0 ? (
                                  `${g.pct_promesas_obtenidas} %`
                                ) : (
                                  <span className="text-content-muted">—</span>
                                )}
                              </TD>
                            )}
                            {/* «Cambió el dato» y NO «corregidos», a propósito: cuenta que el
                                teléfono o el correo cambiaron después de una gestión con dato
                                malo, sin comprobar que el dato nuevo sirva. */}
                            {hayDatos && (
                              <TD
                                className={cn(
                                  "text-right tabular-nums",
                                  g.datos_marcados > 0 ? meta(g.pct_datos_corregidos, "datos_corregidos").clase : "",
                                )}
                                title={
                                  g.datos_marcados > 0
                                    ? `${g.datos_cambiados.toLocaleString("es-CR")} de ${g.datos_marcados.toLocaleString("es-CR")} marcados con dato malo cambiaron de teléfono o correo${meta(g.pct_datos_corregidos, "datos_corregidos").leyenda}`
                                    : "No marcó ningún dato como malo"
                                }
                              >
                                {g.datos_marcados > 0 ? (
                                  `${g.pct_datos_corregidos} %`
                                ) : (
                                  <span className="text-content-muted">—</span>
                                )}
                              </TD>
                            )}
                            {data?.hay_cobros && (
                              <TD>
                                <div
                                  className="mr-2 h-2.5 overflow-hidden rounded-sm bg-accent/80"
                                  style={{
                                    width: `${Math.max((Number(g.recuperado) || 0) / recuperadoMayor, 0.02) * 100}%`,
                                  }}
                                  title={`${formatMoneda(g.recuperado)} en ${g.cobros.toLocaleString("es-CR")} cobros`}
                                />
                              </TD>
                            )}
                          </TR>
                        ))}
                      </TBody>
                    </Table>
                  </TableContainer>
                  {hayDatos && (
                    <p className="px-1 text-xs text-content-muted">
                      <strong className="font-medium">Datos:</strong> cuenta los contratos cuyo
                      teléfono o correo <em>cambió</em> después de una gestión marcada con dato
                      malo. No comprueba que el dato nuevo sirva, así que un número equivocado
                      sustituido por otro también cuenta. Y solo ve los cambios ocurridos de acá
                      en adelante: lo anterior al 14 de diciembre de 2026 no quedó registrado.
                    </p>
                  )}
                </div>
              )}
              {/* LO QUE FALTA SE DICE UNA VEZ Y ENTERO, en vez de repetir «sin medir» en cada
                  celda de cinco columnas. El «tampoco» solo aparece si de verdad hay una frase
                  antes: con cobros cargados y sin gestiones, decía «Tampoco hay gestiones» sin
                  que nada lo precediera. */}
              {(!data?.hay_cobros || !data?.hay_gestiones) && (
                <p className="px-1 pt-2 text-xs text-content-muted">
                  {!data?.hay_cobros &&
                    "En este período no hay cobros registrados, así que lo recuperado no se puede medir; se cargan en Cuentas por cobrar › Importar. "}
                  {!data?.hay_gestiones &&
                    (data?.hay_cobros
                      ? "No hay gestiones registradas en este período, así que no se puede medir cuánto se trabajó cada cartera. "
                      : "Tampoco hay gestiones registradas, así que no se puede medir cuánto se trabajó cada cartera. ")}
                  No es que no se cobrara ni que nadie trabajara: es que el dato no ha entrado.
                </p>
              )}
            </>
          )}

          {editable && (
            <Card>
              <CardContent className="flex flex-wrap items-end gap-3">
                <Input
                  label="Agregar un gestor"
                  placeholder="Nombre y apellidos"
                  value={nuevo}
                  onChange={(e) => setNuevo(e.target.value)}
                  className="min-w-64"
                />
                <Button
                  disabled={!nuevo.trim() || guardar.isPending}
                  onClick={() =>
                    guardar.mutate(
                      { nombre: nuevo.trim() },
                      {
                        onSuccess: () => {
                          setNuevo("");
                          toast.success("Gestor agregado. Ya se le puede pasar cartera desde Cartera.");
                        },
                        onError: (e) => toast.error(mensajeError(e)),
                      },
                    )
                  }
                >
                  Agregar
                </Button>
                <p className="pb-2 text-xs text-content-muted">
                  Escribirlo igual que en el archivo del sistema de origen hace que la próxima
                  importación le reconozca su cartera sola.
                </p>
              </CardContent>
            </Card>
          )}
        </>
      )}
    </div>
  );
}

/**
 * EL USUARIO CON EL QUE ENTRA UN GESTOR, reducido a un signo.
 *
 * Empezó siendo una columna fija de 248 px con un desplegable en cada fila, para una decisión
 * que se toma una vez cuando entra alguien al equipo. Después pasó a un renglón de texto bajo
 * el nombre —«Sin usuario · Cambiar»—, y seguía siendo una línea de letra por fila en una tabla
 * que ya se leía como un muro.
 *
 * Ahora es un ícono al lado del nombre, y SOLO aparece cuando hay algo que decir: que esa
 * persona no puede entrar a ver su cartera. Quien sí tiene usuario no gasta ni un píxel.
 * El nombre del usuario y la acción viven en el `title` y en el clic.
 */
function UsuarioDelGestor({
  g, editable, editando, abrir, cerrar, candidatos, guardando, vincular,
}: {
  g: GestorCxc;
  editable: boolean;
  editando: boolean;
  abrir: () => void;
  cerrar: () => void;
  candidatos: { id: string; nombre: string }[];
  guardando: boolean;
  vincular: (id: string, nombre: string, usuarioId: string) => void;
}) {
  if (editando) {
    return (
      <span className="flex items-center gap-2">
        <Select
          value={g.usuario_id}
          onChange={(e) => {
            vincular(g.id, g.nombre, e.target.value);
            cerrar();
          }}
          disabled={guardando}
          options={[
            { value: "", label: "Sin usuario — no puede entrar a verla" },
            ...candidatos.map((u) => ({ value: u.id, label: u.nombre })),
          ]}
          className="min-w-56"
          aria-label={`Usuario de ${g.nombre}`}
        />
        <button type="button" className="text-xs text-content-muted hover:underline" onClick={cerrar}>
          Cancelar
        </button>
      </span>
    );
  }

  const rotulo = g.usuario_nombre
    ? `Entra al sistema como ${g.usuario_nombre}`
    : `${g.nombre} no tiene usuario: no puede entrar a ver su cartera`;

  // Con usuario no se dibuja nada: lo normal no necesita anunciarse en cada fila.
  if (g.usuario_nombre && !editable) return null;

  if (!editable) {
    return <UserX className="h-3.5 w-3.5 shrink-0 text-warning" aria-label={rotulo} />;
  }
  return (
    <button
      type="button"
      onClick={abrir}
      title={`${rotulo}. Clic para cambiarlo.`}
      aria-label={rotulo}
      className="shrink-0 text-content-muted hover:text-accent"
    >
      {g.usuario_nombre ? (
        <UserCog className="h-3.5 w-3.5" />
      ) : (
        <UserX className="h-3.5 w-3.5 text-warning" />
      )}
    </button>
  );
}
