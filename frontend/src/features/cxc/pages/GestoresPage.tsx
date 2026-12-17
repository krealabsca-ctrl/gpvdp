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
                    Se reparten desde Cartera: filtre «Sin asignar» y pasale lo filtrado a alguien.
                  </p>
                </div>
                <Button variant="secondary" onClick={() => navigate("/cxc/cartera")}>
                  Ir a repartirlos
                </Button>
              </CardContent>
            </Card>
          )}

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
                      <TH>Entra al sistema como</TH>
                      <TH className="text-right">Contratos</TH>
                      <TH className="text-right">Saldo</TH>
                      <TH className="text-right">Vencido</TH>
                      <TH className="text-right">Mora más vieja</TH>
                      <TH className="text-right">{data?.hay_cobros ? "Recuperado" : "Recuperado *"}</TH>
                      <TH className="text-right">Trabajado</TH>
                      <TH className="text-right">Promesas</TH>
                      <TH className="text-right">Contactos</TH>
                      <TH className="text-right">Cierre</TH>
                      <TH className="text-right">Sin gestionar</TH>
                      <TH className="text-right">Datos</TH>
                    </TR>
                  </THead>
                  <TBody>
                    {items.map((g) => (
                      <TR key={g.id}>
                        <TD>{g.nombre}</TD>
                        <TD>
                          {editable ? (
                            <Select
                              value={g.usuario_id}
                              onChange={(e) => vincular(g.id, g.nombre, e.target.value)}
                              disabled={guardar.isPending}
                              options={[
                                { value: "", label: "Sin usuario — no puede entrar a verla" },
                                ...candidatos.map((u) => ({ value: u.id, label: u.nombre })),
                              ]}
                              className="min-w-56"
                            />
                          ) : (
                            <span className="text-xs text-content-muted">
                              {g.usuario_nombre || "Sin usuario"}
                            </span>
                          )}
                        </TD>
                        <TD className="text-right tabular-nums">
                          {g.contratos.toLocaleString("es-CR")}
                        </TD>
                        <TD className="text-right tabular-nums">{formatMoneda(g.saldo)}</TD>
                        {/* El monto vencido no mide a nadie por sí solo: al lado va SU porcentaje,
                            que es lo que deja comparar a quien lleva 100 contratos con quien lleva
                            10.000. El color acompaña al número, nunca lo reemplaza. */}
                        <TD className="text-right tabular-nums">
                          <div>{formatMoneda(g.vencido)}</div>
                          <div
                            className={cn(
                              "text-xs",
                              Number(g.pct_vencido) >= 50 ? "text-danger" : "text-content-muted",
                            )}
                          >
                            {g.pct_vencido} % de su cartera
                          </div>
                        </TD>
                        <TD className="text-right tabular-nums">
                          {g.mora_mas_vieja > 0 ? (
                            `${g.mora_mas_vieja.toLocaleString("es-CR")} días`
                          ) : (
                            <span className="text-content-muted">—</span>
                          )}
                        </TD>
                        {/* UN CERO ACÁ TIENE DOS CAUSAS QUE NO SE PUEDEN CONFUNDIR: que no cobrara
                            nada, o que el sistema no tenga cobros cargados. Lo segundo no es
                            desempeño de nadie, así que no se dibuja como un ₡0,00. */}
                        <TD className="text-right tabular-nums">
                          {data?.hay_cobros ? (
                            <>
                              <div>{formatMoneda(g.recuperado)}</div>
                              <div className={cn("text-xs", meta(g.pct_recuperado, "recuperado").clase)}>
                                {g.pct_recuperado} % de lo vencido
                                {meta(g.pct_recuperado, "recuperado").leyenda}
                              </div>
                              <div className="text-xs text-content-muted">
                                {g.cobros.toLocaleString("es-CR")}{" "}
                                {g.cobros === 1 ? "cobro" : "cobros"}
                              </div>
                            </>
                          ) : (
                            <span className="text-content-muted">sin medir</span>
                          )}
                        </TD>
                        {/* Cuánto de SU cartera se tocó. Contratos distintos, no llamadas: llamar
                            diez veces al mismo cliente no es haber trabajado diez contratos. */}
                        <TD className="text-right tabular-nums">
                          {data?.hay_gestiones ? (
                            <>
                              <div>{g.gestionados.toLocaleString("es-CR")}</div>
                              <div className={cn("text-xs", meta(g.pct_cobertura, "cobertura").clase)}>
                                {g.pct_cobertura} % de su cartera
                                {meta(g.pct_cobertura, "cobertura").leyenda}
                              </div>
                            </>
                          ) : (
                            <span className="text-content-muted">sin medir</span>
                          )}
                        </TD>
                        {/* El denominador son las promesas que YA se pueden juzgar. Una promesa
                            para dentro de diez días no es un incumplimiento, y meterla acá haría
                            que el porcentaje bajara solo por haber conseguido una promesa más. */}
                        <TD className="text-right tabular-nums">
                          {g.promesas_juzgables > 0 ? (
                            <>
                              <div>
                                {g.promesas_cumplidas.toLocaleString("es-CR")} de{" "}
                                {g.promesas_juzgables.toLocaleString("es-CR")}
                              </div>
                              <div className={cn("text-xs", meta(g.pct_promesas, "promesas").clase)}>
                                {g.pct_promesas} % cumplidas
                                {meta(g.pct_promesas, "promesas").leyenda}
                              </div>
                            </>
                          ) : (
                            <span className="text-content-muted">
                              {g.promesas > 0 ? "aún por vencer" : "—"}
                            </span>
                          )}
                        </TD>
                        {/* Contactos efectivos: de sus INTENTOS, cuántos llegaron a la persona.
                            Qué cuenta como contacto lo dice el catálogo de resultados, no esta
                            pantalla. */}
                        <TD className="text-right tabular-nums">
                          {g.gestiones > 0 ? (
                            <>
                              <div>
                                {g.contactos.toLocaleString("es-CR")} de{" "}
                                {g.gestiones.toLocaleString("es-CR")}
                              </div>
                              <div className={cn("text-xs", meta(g.pct_contactos, "contactos").clase)}>
                                {g.pct_contactos} % llegó
                                {meta(g.pct_contactos, "contactos").leyenda}
                              </div>
                            </>
                          ) : (
                            <span className="text-content-muted">sin medir</span>
                          )}
                        </TD>
                        {/* Promesas obtenidas, sobre los CONTACTOS y no sobre los intentos: a quien
                            no contestan no se le puede pedir un compromiso. */}
                        <TD className="text-right tabular-nums">
                          {g.contactos > 0 ? (
                            <>
                              <div>
                                {g.contactos_con_promesa.toLocaleString("es-CR")} de{" "}
                                {g.contactos.toLocaleString("es-CR")}
                              </div>
                              <div
                                className={cn(
                                  "text-xs",
                                  meta(g.pct_promesas_obtenidas, "promesas_obtenidas").clase,
                                )}
                              >
                                {g.pct_promesas_obtenidas} % cerró
                                {meta(g.pct_promesas_obtenidas, "promesas_obtenidas").leyenda}
                              </div>
                            </>
                          ) : (
                            <span className="text-content-muted">sin contactos</span>
                          )}
                        </TD>
                        {/* Cartera abandonada: mira HOY y hacia atrás, no el período de arriba. Y
                            es un TECHO: acá menos es mejor, por eso el tercer argumento. */}
                        <TD className="text-right tabular-nums">
                          {g.exigibles > 0 ? (
                            <>
                              <div>
                                {g.sin_gestionar.toLocaleString("es-CR")} de{" "}
                                {g.exigibles.toLocaleString("es-CR")}
                              </div>
                              <div
                                className={cn(
                                  "text-xs",
                                  meta(g.pct_sin_gestionar, "sin_gestionar", true).clase,
                                )}
                              >
                                {g.pct_sin_gestionar} % sin tocar
                                {meta(g.pct_sin_gestionar, "sin_gestionar", true).leyenda}
                              </div>
                            </>
                          ) : (
                            <span className="text-content-muted">nada vencido</span>
                          )}
                        </TD>
                        {/* Datos corregidos. El rótulo dice «cambió el dato» y NO «corregidos»
                            a propósito: esto cuenta que el teléfono o el correo cambiaron después
                            de una gestión con dato malo, sin comprobar que el dato nuevo sirva.
                            La Jefatura eligió esta medición sabiéndolo, y quien lea el número
                            tiene que saberlo también. */}
                        <TD className="text-right tabular-nums">
                          {g.datos_marcados > 0 ? (
                            <>
                              <div>
                                {g.datos_cambiados.toLocaleString("es-CR")} de{" "}
                                {g.datos_marcados.toLocaleString("es-CR")}
                              </div>
                              <div
                                className={cn(
                                  "text-xs",
                                  meta(g.pct_datos_corregidos, "datos_corregidos").clase,
                                )}
                              >
                                {g.pct_datos_corregidos} % cambió el dato
                                {meta(g.pct_datos_corregidos, "datos_corregidos").leyenda}
                              </div>
                            </>
                          ) : (
                            <span className="text-content-muted">sin datos malos</span>
                          )}
                        </TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
              {(!data?.hay_cobros || !data?.hay_gestiones) && (
                <p className="px-1 pt-2 text-xs text-content-muted">
                  {!data?.hay_cobros &&
                    "* En este período no hay cobros registrados, así que lo recuperado no se puede medir; se cargan en Cuentas por cobrar › Importar. "}
                  {!data?.hay_gestiones &&
                    "Tampoco hay gestiones registradas, así que no se puede medir cuánto se trabajó cada cartera. "}
                  No es que no se cobrara ni que nadie trabajara: es que el dato no ha entrado.
                </p>
              )}
              {/* Qué mide «Datos», dicho donde se lee el número y no solo en el documento: la
                  Jefatura eligió medirlo solo, sin pedirle al cobrador que declare nada, y el
                  precio de esa decisión es que cuenta cualquier cambio de dato. */}
              <p className="px-1 pt-2 text-xs text-content-muted">
                <strong className="font-medium">Datos:</strong> cuenta los contratos cuyo teléfono
                o correo <em>cambió</em> después de una gestión marcada con dato malo. No comprueba
                que el dato nuevo sirva, así que un número equivocado sustituido por otro también
                cuenta. Y solo ve los cambios ocurridos de acá en adelante: lo anterior al 14 de
                diciembre de 2026 no quedó registrado.
              </p>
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
