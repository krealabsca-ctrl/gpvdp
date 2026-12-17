/**
 * Pantalla — Cargar presupuesto (/presupuesto/administrar).
 *
 * ── POR QUÉ EXISTE (15-dic-2026) ────────────────────────────────────────────────────────────
 *
 * Todo lo que hay acá estaba al pie de «Control presupuestario», la pantalla que una gerencia
 * abre para ver cómo va su gasto. Medido antes de separarlas, con UN solo departamento
 * presupuestado: la pantalla tenía 4.571 px de alto (4,8 pantallas de scroll), 98 controles
 * editables y 39 botones de eliminar o desactivar. La tabla de gerencias contra presupuesto
 * —aquello a lo que la gerencia entraba— ocupaba 73 px: el 1,6 %. Estas tres cajas ocupaban
 * 2.028 px: el 44 %.
 *
 * Son dos actos distintos. El control se lee todos los días y no escribe nada; esto se toca
 * cuando se arma el presupuesto del año o cuando cambia el organigrama, y escribe en tablas
 * financieras. Juntarlos obligaba al gerente a cruzar un campo minado de botones de borrar para
 * llegar a su número, y escondía la configuración detrás de cinco pantallas de scroll para quien
 * sí venía a configurar.
 *
 * ── EL RANGO ARRANCA EN EL AÑO ENTERO, NO EN EL MES ──────────────────────────────────────────
 *
 * En «Control» el rango nace en «este mes», que es la pregunta correcta para leer ejecución.
 * Acá la pregunta es otra —«¿qué tengo cargado?»—, y el presupuesto se arma por año: arrancar en
 * el mes en curso mostraba una tabla casi vacía y hacía creer que no había nada cargado.
 *
 * Y las entradas de mes son las del navegador, no `PeriodoSelector`: ése tiene tope en el mes en
 * curso porque sirve para consultar lo que ya pasó, y un presupuesto se declara hacia adelante.
 *
 * ── LOS PERMISOS ────────────────────────────────────────────────────────────────────────────
 *
 * Cargar el presupuesto tiene permiso PROPIO desde la mig 0138: `bancos.cargar_presupuesto`.
 * Antes dependía de `bancos.ajustes`, el permiso de la tolerancia de traslado, cuya etiqueta ni
 * mencionaba el presupuesto —así que quien repartía accesos entregaba sin saberlo el poder de
 * reescribir el año de toda la empresa—.
 *
 * La pantalla se le ofrece a quien puede CARGAR. Quien solo puede leer no pierde nada que
 * tuviera: nunca pudo guardar acá, el servidor le rechazaba el botón. Cada caja de adentro
 * sigue exigiendo además el suyo —gerencias y departamentos tienen los propios—.
 */
import { useState } from "react";
import { Link } from "react-router-dom";
import { Card, CardContent, Input, PageHeader } from "@/components/ui";
import { usePeriodoActivo } from "@/app/PeriodoProvider";
import { PanelPresupuesto } from "@/features/bancos/components/PanelPresupuesto";
import { AuditoriaPresupuestoPanel } from "@/features/bancos/components/AuditoriaPresupuestoPanel";
import { AdminGerencias } from "@/features/bancos/components/AdminGerencias";
import { AdminDepartamentos } from "@/features/bancos/components/AdminDepartamentos";
/** El año del período activo, para abrir mostrando el año entero y no el mes en curso. */
function anioDe(periodo: string): string {
  return periodo.slice(0, 4);
}
export function PresupuestoAdminPage() {
  const { periodo } = usePeriodoActivo();
  const [desde, setDesde] = useState(() => `${anioDe(periodo)}-01`);
  const [hasta, setHasta] = useState(() => `${anioDe(periodo)}-12`);
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Cargar presupuesto"
        description="Cargar los montos del año, y mantener las gerencias, los departamentos y las sedes."
        actions={
          <Link
            to="/control"
            className="rounded-md border border-border bg-surface px-3 py-2 text-sm font-medium text-content-muted transition-colors hover:text-content"
          >
            Ver el control presupuestario
          </Link>
        }
      />
      {/* El rango filtra la TABLA de lo cargado, no el formulario: el período en el que se
          escribe se elige adentro del formulario («Aplica a»), que no tiene tope hacia adelante. */}
      <Card>
        <CardContent className="flex flex-wrap items-end gap-3 pt-6">
          <div className="w-44">
            <Input
              label="Ver lo cargado desde"
              id="admin-presu-desde"
              type="month"
              value={desde}
              onChange={(e) => setDesde(e.target.value)}
            />
          </div>
          <div className="w-44">
            <Input
              label="Hasta"
              id="admin-presu-hasta"
              type="month"
              value={hasta}
              onChange={(e) => setHasta(e.target.value)}
            />
          </div>
          <p className="pb-2 text-xs text-content-muted">
            Solo cambia qué líneas se listan abajo. El período que se va a escribir se elige en el
            formulario.
          </p>
        </CardContent>
      </Card>
      <PanelPresupuesto desde={desde} hasta={hasta} />
      {/* El historial va PEGADO al formulario que lo alimenta: cada guardado de arriba aparece
          acá, así que quien carga ve de inmediato qué pisó. Puesto al final de la pantalla
          quedaría a cinco pantallas de scroll del acto que registra. */}
      <AuditoriaPresupuestoPanel />
      {/* El organigrama va después del dinero: se toca una vez y después casi nunca, mientras
          que el presupuesto se carga todos los años. */}
      <AdminGerencias />
      <AdminDepartamentos />
    </div>
  );
}
