import { createBrowserRouter, Navigate } from "react-router-dom";
import { PublicOnlyRoute } from "@/routes/PublicOnlyRoute";
import { ProtectedRoute } from "@/routes/ProtectedRoute";
import { LoginPage } from "@/features/auth/LoginPage";
import { SelectEmpresaPage } from "@/features/auth/SelectEmpresaPage";
import { AppShell } from "@/components/shell/AppShell";
import { NotFoundPage } from "@/routes/NotFoundPage";
// Módulo Bancos (Fase 1 + Bandeja de clasificación Fase A)
import { DashboardPage } from "@/features/bancos/pages/DashboardPage";
import { ImportadorPage } from "@/features/bancos/pages/ImportadorPage";
import { FormatosBancoPage } from "@/features/bancos/pages/FormatosBancoPage";
import { DuplicadosPage } from "@/features/bancos/pages/DuplicadosPage";
import { PagosExternosPage } from "@/features/bancos/pages/PagosExternosPage";
import { ClasificarPage } from "@/features/bancos/pages/ClasificarPage";
import { CatalogoPage } from "@/features/bancos/pages/CatalogoPage";
import { MiSegmentoPage } from "@/features/bancos/pages/MiSegmentoPage";
import { MarcaPage } from "@/features/bancos/pages/MarcaPage";
import { MiIngresoPage } from "@/features/bancos/pages/MiIngresoPage";
import { MiPresupuestoPage } from "@/features/bancos/pages/MiPresupuestoPage";
import { TipoCambioPage } from "@/features/bancos/pages/TipoCambioPage";
import { ExportarPage } from "@/features/bancos/pages/ExportarPage";
import { ProyeccionesPage } from "@/features/bancos/pages/ProyeccionesPage";
import { FlujoCajaPage } from "@/features/flujocaja/pages/FlujoCajaPage";
import { RatiosPage } from "@/features/ratios/pages/RatiosPage";
import { DriversPage } from "@/features/ratios/pages/DriversPage";
import { OutlookPage } from "@/features/bancos/pages/OutlookPage";
import { AnalisisPage } from "@/features/bancos/pages/AnalisisPage";
import { ControlPage } from "@/features/bancos/pages/ControlPage";
import { PresupuestoAdminPage } from "@/features/bancos/pages/PresupuestoAdminPage";
import { SaldosDiariosPage } from "@/features/bancos/pages/SaldosDiariosPage";
import { ConciliacionPage } from "@/features/bancos/pages/ConciliacionPage";
import { AjustesPage } from "@/features/bancos/pages/AjustesPage";
import { SeguridadPage } from "@/features/bancos/pages/SeguridadPage";
import { UsuariosPage } from "@/features/bancos/pages/UsuariosPage";
import { NotificacionesPage } from "@/features/config/pages/NotificacionesPage";
import { CorreoSalientePage } from "@/features/config/pages/CorreoSalientePage";
import { IncidentesPage } from "@/features/config/pages/IncidentesPage";
import { ConsultasLentasPage } from "@/features/config/pages/ConsultasLentasPage";
import { AyudaPage } from "@/features/ayuda/pages/AyudaPage";
import { PlanDeCuentasPage } from "@/features/conta/pages/PlanDeCuentasPage";
import { MapeoContablePage } from "@/features/conta/pages/MapeoContablePage";
import { BancosContablesPage } from "@/features/conta/pages/BancosContablesPage";
import { LibrosPage } from "@/features/conta/pages/LibrosPage";
import { GenerarAsientosPage } from "@/features/conta/pages/GenerarAsientosPage";
import { CierrePage } from "@/features/conta/pages/CierrePage";
import { ChangePasswordPage } from "@/features/auth/ChangePasswordPage";
// Módulo CxP (Fase 2) — la Bandeja es la superficie de trabajo única.
import { BandejaPage } from "@/features/cxp/pages/BandejaPage";
import { ProveedoresPage } from "@/features/cxp/pages/ProveedoresPage";
import { DepartamentosPage } from "@/features/cxp/pages/DepartamentosPage";
import { ContabilidadPage } from "@/features/cxp/pages/ContabilidadPage";
import { ValidacionRiesgoPage } from "@/features/cxp/pages/ValidacionRiesgoPage";
import { CatalogoGastoPage } from "@/features/cxp/pages/CatalogoGastoPage";
import { AnticiposPage } from "@/features/cxp/pages/AnticiposPage";
import { CajaChicaPage } from "@/features/cxp/pages/CajaChicaPage";
import { NuevoDocumentoPage } from "@/features/cxp/pages/NuevoDocumentoPage";
import { DocumentoDetailPage } from "@/features/cxp/pages/DocumentoDetailPage";
import { ImportarPage } from "@/features/cxp/pages/ImportarPage";
import { RecepcionPage } from "@/features/cxp/pages/RecepcionPage";
import { ComprobantesPage } from "@/features/cxp/pages/ComprobantesPage";
import { GastoPage } from "@/features/cxp/pages/GastoPage";
import { FuentesRecepcionPage } from "@/features/cxp/pages/FuentesRecepcionPage";
import { DashboardCxpPage } from "@/features/cxp/pages/DashboardCxpPage";
import { ArqueoPage } from "@/features/cxp/pages/ArqueoPage";
import { RepetidosPage } from "@/features/cxp/pages/RepetidosPage";
import { ResponsabilidadesPage } from "@/features/cxp/pages/ResponsabilidadesPage";
import { MisResponsabilidadesPage } from "@/features/cxp/pages/MisResponsabilidadesPage";
// Módulo CxC (fase 1) — cartera sobre partidas abiertas.
import { CarteraPage } from "@/features/cxc/pages/CarteraPage";
import { EfectividadGestoresPage } from "@/features/cxc/pages/EfectividadGestoresPage";
import { GestoresPage } from "@/features/cxc/pages/GestoresPage";
import { MetasVendedorPage } from "@/features/cxc/pages/MetasVendedorPage";
import { ComisionesCxcPage } from "@/features/cxc/pages/ComisionesCxcPage";
import { VendedoresPage } from "@/features/cxc/pages/VendedoresPage";
import { ColaPage } from "@/features/cxc/pages/ColaPage";
import { ParametrosCxcPage } from "@/features/cxc/pages/ParametrosCxcPage";
import { ContratoCxcPage } from "@/features/cxc/pages/ContratoCxcPage";
import { ImportarCxcPage } from "@/features/cxc/pages/ImportarCxcPage";
import { CobrosPage } from "@/features/cxc/pages/CobrosPage";
import { AsociacionesPage } from "@/features/cxc/pages/AsociacionesPage";
import { PreventivoPage } from "@/features/cxc/pages/PreventivoPage";
import { ArreglosPage } from "@/features/cxc/pages/ArreglosPage";
// Módulo RRHH / Nómina (Fase 3 — Etapas 1 y 2)
import { EmpleadosPage } from "@/features/rrhh/pages/EmpleadosPage";
import { ParametrosNominaPage } from "@/features/rrhh/pages/ParametrosNominaPage";
import { CorridasPage } from "@/features/rrhh/pages/CorridasPage";
import { FiniquitosPage } from "@/features/rrhh/pages/FiniquitosPage";
import { AusenciasPage } from "@/features/rrhh/pages/AusenciasPage";
import { MisVacacionesPage } from "@/features/rrhh/pages/MisVacacionesPage";
import { VacacionesEquipoPage } from "@/features/rrhh/pages/VacacionesEquipoPage";
import { DashboardRRHHPage } from "@/features/rrhh/pages/DashboardRRHHPage";
import { CostoPlanillaPage } from "@/features/rrhh/pages/CostoPlanillaPage";
import { ExistenciasPage } from "@/features/inventario/pages/ExistenciasPage";
import { EntradasPage } from "@/features/inventario/pages/EntradasPage";
import { ServiciosPage } from "@/features/inventario/pages/ServiciosPage";
import { TrasladosPage } from "@/features/inventario/pages/TrasladosPage";
import { ReposicionPage } from "@/features/inventario/pages/ReposicionPage";
import { RotacionPage } from "@/features/inventario/pages/RotacionPage";
import { CatalogoInvPage } from "@/features/inventario/pages/CatalogoInvPage";
import { CosteoPage } from "@/features/precios/pages/CosteoPage";
import { InsumosPage } from "@/features/precios/pages/InsumosPage";
import { ImportarPreciosPage } from "@/features/precios/pages/ImportarPage";
import { RepartoPage } from "@/features/precios/pages/RepartoPage";
import { ComisionesPage } from "@/features/precios/pages/ComisionesPage";
import { SimuladorPage } from "@/features/precios/pages/SimuladorPage";
import { ConteoPage } from "@/features/inventario/pages/ConteoPage";
import { ConsignacionPage } from "@/features/inventario/pages/ConsignacionPage";
// Vista consolidada del grupo: la única que cruza empresas, y solo lee.
import { ConsolidadoPage } from "@/features/grupo/pages/ConsolidadoPage";

/**
 * Definición de rutas.
 *
 *  /login                -> solo NO autenticados.
 *  /seleccionar-empresa  -> autenticado; la propia página resuelve redirecciones.
 *  /                     -> shell protegido (requiere sesión + empresa activa).
 *                           Contiene el módulo Bancos (Fase 1).
 */
export const router = createBrowserRouter([
  {
    element: <PublicOnlyRoute />,
    children: [{ path: "/login", element: <LoginPage /> }],
  },
  {
    // La página gestiona internamente los estados (sin sesión / con empresa).
    path: "/seleccionar-empresa",
    element: <SelectEmpresaPage />,
  },
  {
    // Cambio de contraseña obligatorio (contraseña temporal / primer ingreso).
    path: "/cambiar-password",
    element: <ChangePasswordPage />,
  },
  {
    element: <ProtectedRoute />,
    children: [
      {
        element: <AppShell />,
        children: [
          { index: true, element: <DashboardPage /> },
          { path: "importador", element: <ImportadorPage /> },
          // Enseñarle al sistema a leer un banco que no viene de fábrica (mig 0108).
          { path: "formatos", element: <FormatosBancoPage /> },
          { path: "pagos-externos", element: <PagosExternosPage /> },
          // Sacar de los libros un movimiento que el banco cargó dos veces (mig 0093).
          { path: "duplicados", element: <DuplicadosPage /> },
          { path: "clasificar", element: <ClasificarPage /> },
          // Rutas viejas → Clasificar (Movimientos y Revisar se fundieron en la Bandeja).
          { path: "movimientos", element: <Navigate to="/clasificar" replace /> },
          { path: "revisar", element: <Navigate to="/clasificar" replace /> },
          { path: "catalogo", element: <CatalogoPage /> },
          { path: "mi-segmento", element: <MiSegmentoPage /> },
          { path: "mi-presupuesto", element: <MiPresupuestoPage /> },
          { path: "mi-ingreso", element: <MiIngresoPage /> },
          { path: "tipo-cambio", element: <TipoCambioPage /> },
          { path: "exportar", element: <ExportarPage /> },
          { path: "analisis", element: <AnalisisPage /> },
          { path: "control", element: <ControlPage /> },
          { path: "presupuesto/administrar", element: <PresupuestoAdminPage /> },
          { path: "proyecciones", element: <ProyeccionesPage /> },
          { path: "flujo-caja", element: <FlujoCajaPage /> },
          { path: "ratios", element: <RatiosPage /> },
          { path: "drivers", element: <DriversPage /> },
          { path: "outlook", element: <OutlookPage /> },
          { path: "saldos-diarios", element: <SaldosDiariosPage /> },
          // Ruta vieja (se llamó «tesoreria» un día): el nombre chocaba con el módulo futuro.
          { path: "tesoreria", element: <Navigate to="/saldos-diarios" replace /> },
          { path: "conciliacion", element: <ConciliacionPage /> },
          { path: "ajustes", element: <AjustesPage /> },
          { path: "seguridad", element: <SeguridadPage /> },
          { path: "usuarios", element: <UsuariosPage /> },
          { path: "marca", element: <MarcaPage /> },
          { path: "notificaciones", element: <NotificacionesPage /> },
          { path: "correo-saliente", element: <CorreoSalientePage /> },
          // Donde se canjea la referencia que un usuario dicta por la causa exacta (mig 0107).
          { path: "incidentes", element: <IncidentesPage /> },
          { path: "consultas-lentas", element: <ConsultasLentasPage /> },
          // El manual, adentro del sistema. Sin permiso: la ayuda la ve todo el mundo.
          { path: "ayuda", element: <AyudaPage /> },
          // Contabilidad · Fase 1: el plan de cuentas (mig 0109). Todavía no contabiliza nada.
          { path: "conta/plan", element: <PlanDeCuentasPage /> },
          { path: "conta/mapeo", element: <MapeoContablePage /> },
          { path: "conta/bancos", element: <BancosContablesPage /> },
          { path: "conta/libros", element: <LibrosPage /> },
          { path: "conta/generar", element: <GenerarAsientosPage /> },
          { path: "conta/cierre", element: <CierrePage /> },
          // Módulo CxP (Fase 2) — Bandeja única + páginas de apoyo.
          { path: "cxp/bandeja", element: <BandejaPage /> },
          { path: "cxp/dashboard", element: <DashboardCxpPage /> },
          { path: "cxp/arqueo", element: <ArqueoPage /> },
          { path: "cxp/repetidos", element: <RepetidosPage /> },
          { path: "cxp/importar", element: <ImportarPage /> },
          { path: "cxp/recepcion", element: <RecepcionPage /> },
          // Responsabilidades mensuales (mig 0082): lo que se ESPERA, no lo que llegó.
          { path: "cxp/responsabilidades", element: <ResponsabilidadesPage /> },
          { path: "cxp/mis-responsabilidades", element: <MisResponsabilidadesPage /> },
          { path: "cxp/fuentes", element: <FuentesRecepcionPage /> },
          // Los recibos del banco de una corrida entera: se sueltan los cien archivos y cada uno
          // se pega solo a su factura leyendo el código del nombre.
          { path: "cxp/comprobantes", element: <ComprobantesPage /> },
          { path: "cxp/gasto", element: <GastoPage /> },
          { path: "cxp/proveedores", element: <ProveedoresPage /> },
          { path: "cxp/anticipos", element: <AnticiposPage /> },
          { path: "cxp/cajas", element: <CajaChicaPage /> },
          { path: "cxp/departamentos", element: <DepartamentosPage /> },
          { path: "cxp/catalogo", element: <CatalogoGastoPage /> },
          { path: "cxp/contabilidad", element: <ContabilidadPage /> },
          { path: "cxp/validacion", element: <ValidacionRiesgoPage /> },
          { path: "cxp/documentos/nuevo", element: <NuevoDocumentoPage /> },
          { path: "cxp/documentos/:id", element: <DocumentoDetailPage /> },
          // Rutas viejas → Bandeja (Flujo/Documentos/Tesorería/Lotes/Pagos se fundieron en ella).
          { path: "cxp/flujo", element: <Navigate to="/cxp/bandeja" replace /> },
          { path: "cxp/documentos", element: <Navigate to="/cxp/bandeja" replace /> },
          { path: "cxp/tesoreria", element: <Navigate to="/cxp/bandeja" replace /> },
          { path: "cxp/lotes", element: <Navigate to="/cxp/bandeja" replace /> },
          { path: "cxp/pagos", element: <Navigate to="/cxp/bandeja" replace /> },
          // Módulo CxC (fase 1) — cartera y cargos.
          { path: "cxc/cola", element: <ColaPage /> },
          { path: "cxc/preventivo", element: <PreventivoPage /> },
          { path: "cxc/arreglos", element: <ArreglosPage /> },
          { path: "cxc/cartera", element: <CarteraPage /> },
          { path: "cxc/gestores", element: <GestoresPage /> },
          { path: "cxc/vendedores", element: <VendedoresPage /> },
          { path: "cxc/metas-vendedor", element: <MetasVendedorPage /> },
          { path: "cxc/comisiones", element: <ComisionesCxcPage /> },
          { path: "cxc/efectividad", element: <EfectividadGestoresPage /> },
          { path: "cxc/cobros", element: <CobrosPage /> },
          { path: "cxc/asociaciones", element: <AsociacionesPage /> },
          { path: "cxc/importar", element: <ImportarCxcPage /> },
          { path: "cxc/parametros", element: <ParametrosCxcPage /> },
          { path: "cxc/contratos/:numero", element: <ContratoCxcPage /> },
          { path: "cxc", element: <Navigate to="/cxc/cartera" replace /> },
          // Módulo RRHH / Nómina (Fase 3 — Etapas 1 y 2).
          { path: "rrhh", element: <DashboardRRHHPage /> },
          { path: "rrhh/costo-planilla", element: <CostoPlanillaPage /> },
          { path: "rrhh/empleados", element: <EmpleadosPage /> },
          { path: "rrhh/corridas", element: <CorridasPage /> },
          { path: "rrhh/ausencias", element: <AusenciasPage /> },
          // Autoservicio de vacaciones (mig 0092): ninguna de las dos abre las quince rutas de
          // `rrhh.ver`, así que pedir o aprobar días no cuesta ver salarios ni incapacidades.
          { path: "rrhh/mis-vacaciones", element: <MisVacacionesPage /> },
          { path: "rrhh/vacaciones-equipo", element: <VacacionesEquipoPage /> },
          { path: "rrhh/finiquitos", element: <FiniquitosPage /> },
          { path: "rrhh/parametros", element: <ParametrosNominaPage /> },
          // Módulo Inventario (Fase 1): cofres, urnas y suministros por sede.
          { path: "inventario", element: <ExistenciasPage /> },
          { path: "inventario/entradas", element: <EntradasPage /> },
          { path: "inventario/servicios", element: <ServiciosPage /> },
          { path: "inventario/traslados", element: <TrasladosPage /> },
          { path: "inventario/conteo", element: <ConteoPage /> },
          { path: "inventario/consignacion", element: <ConsignacionPage /> },
          { path: "inventario/reposicion", element: <ReposicionPage /> },
          { path: "inventario/rotacion", element: <RotacionPage /> },
          { path: "inventario/catalogo", element: <CatalogoInvPage /> },
          // Calculadora de precios: costeo anclado al costo real de CxP.
          { path: "precios", element: <CosteoPage /> },
          { path: "precios/insumos", element: <InsumosPage /> },
          { path: "precios/importar", element: <ImportarPreciosPage /> },
          { path: "precios/reparto", element: <RepartoPage /> },
          { path: "precios/comisiones", element: <ComisionesPage /> },
          { path: "precios/simulador", element: <SimuladorPage /> },
          // Grupo: vista consolidada (gated por grupo.ver desde el registro de navegación).
          { path: "grupo", element: <ConsolidadoPage /> },
        ],
      },
    ],
  },
  { path: "/404", element: <NotFoundPage /> },
  { path: "*", element: <Navigate to="/404" replace /> },
]);
