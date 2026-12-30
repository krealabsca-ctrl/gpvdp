/**
 * Hooks de TanStack Query por recurso del módulo Bancos.
 *
 * Reglas (skill gpvdp-data-layer):
 *  - Estado de servidor SOLO aquí (Query), nunca en Context/estado local.
 *  - Query keys namespaced por empresa activa (queryKeys.bancos.*).
 *  - Invalidación explícita tras mutaciones (movimientos, cuadre, dashboard,
 *    propuestas, tipo de cambio, período — según lo que cambie).
 */

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { queryKeys } from "@/api/queryKeys";
import { formatosBancoApi, type FormatoBanco } from "@/api/formatosBanco";
import {
  bancosApi,
  type RangoDias,
  type AmbitoCatalogo,
  type AreaAsignada,
  type CambioDeCuenta,
  type MarcaDeEmpresa,
  type ClasificacionInput,
  type ConceptoInput,
  type NaturalezaConcepto,
  type CotizacionInput,
  type CuentaInput,
  type AgruparResumen,
  type AgruparControlPor,
  type FiltrosImportaciones,
  type FiltrosMovimientos,
  type MetodoProyeccion,
  type ReglaClasificacionInput,
  type ReglaUpdateInput,
} from "@/api/bancos";
import { useAuth } from "@/features/auth/AuthContext";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";
import { partesPeriodo } from "@/lib/format";

// ---------------------------------------------------------------------------
// Catálogos (cuentas / conceptos / clasificaciones). Cambian poco -> más stale.
// ---------------------------------------------------------------------------

// `incluirInactivas` solo lo pide el catálogo (para poder reactivar); el importador no.
export function useCuentas(incluirInactivas = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.cuentas(empresaId, incluirInactivas),
    queryFn: () => bancosApi.cuentas(incluirInactivas),
    staleTime: 5 * 60_000,
  });
}

export function useConceptos(ambito?: AmbitoCatalogo) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.conceptos(empresaId, ambito),
    queryFn: () => bancosApi.conceptos(ambito),
    staleTime: 5 * 60_000,
  });
}

// --- Administración de bancos y cuentas (catálogo) ---

export function useBancosCatalogo(incluirInactivos = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.bancosCatalogo(empresaId, incluirInactivos),
    queryFn: () => bancosApi.bancos(incluirInactivos),
    staleTime: 5 * 60_000,
  });
}

export function useCrearBanco() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (nombre: string) => bancosApi.crearBanco(nombre),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.bancosCatalogo(empresaId) });
    },
  });
}

export function useRenombrarBanco() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; nombre: string }) => bancosApi.renombrarBanco(vars.id, vars.nombre),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.bancosCatalogo(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.cuentas(empresaId) });
    },
  });
}

export function useCrearCuenta() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: CuentaInput) => bancosApi.crearCuenta(input),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.cuentas(empresaId) });
    },
  });
}

export function useClasificaciones(ambito?: AmbitoCatalogo) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.clasificaciones(empresaId, ambito),
    queryFn: () => bancosApi.clasificaciones(ambito),
    staleTime: 5 * 60_000,
  });
}

/** Reglas del motor de clasificación (ordenadas por prioridad desc). */
export function useReglas() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.reglas(empresaId),
    queryFn: () => bancosApi.reglas(),
    staleTime: 60_000,
  });
}

export function useCrearConcepto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ConceptoInput) => bancosApi.crearConcepto(input),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.conceptosRaiz(empresaId) });
    },
  });
}

/**
 * Declara si el concepto suma a ingresos, a gastos, o no entra al EBITDA.
 *
 * Mueve el EBITDA de TODOS los períodos, así que hay que invalidar el dashboard, la tendencia, el
 * calendario, el cuadre y las proyecciones — no solo el catálogo. Sin eso el usuario declara la
 * naturaleza, vuelve al dashboard y sigue viendo el número viejo. La serie y el calendario cuelgan
 * del prefijo ["bancos","dashboard",empresaId], así que esa clave los alcanza a los tres.
 */
export function useCambiarNaturaleza() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; naturaleza: NaturalezaConcepto }) =>
      bancosApi.cambiarNaturaleza(vars.id, vars.naturaleza),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.conceptosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuadre"] });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "proyeccion"] });
    },
  });
}

/** Muestra u oculta un concepto (y sus clasificaciones) en el clasificador de CxP. */
export function useCambiarVisibilidadCxP() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; visible: boolean }) =>
      bancosApi.cambiarVisibilidadCxP(vars.id, vars.visible),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.conceptosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
    },
  });
}

/**
 * El corte FINO de la visibilidad: ocultar una clasificación dentro de un concepto que sí es de CxP
 * (mig 0080).
 *
 * Invalida las clasificaciones de TODOS los ámbitos —la raíz, no la clave con `ambito`—: la lista
 * del catálogo y la del selector de gasto de CxP son la misma consulta con distinto filtro, y si
 * solo se refrescara una, el rubro seguiría ofreciéndose en la bandeja después de ocultarlo.
 */
export function useCambiarVisibilidadCxPClasificacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; visible: boolean }) =>
      bancosApi.cambiarVisibilidadCxPClasificacion(vars.id, vars.visible),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
    },
  });
}

export function useCrearClasificacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ClasificacionInput) => bancosApi.crearClasificacion(input),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
    },
  });
}

// --- Administración del catálogo (renombrar / eliminar) ---

function invalidarCatalogo(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.conceptosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
  // Los nombres aparecen en movimientos, cuadre y dashboard.
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuadre"] });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
}

export function useRenombrarConcepto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; nombre: string }) => bancosApi.renombrarConcepto(vars.id, vars.nombre),
    onSuccess: () => invalidarCatalogo(qc, empresaId),
  });
}

export function useEliminarConcepto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bancosApi.eliminarConcepto(id),
    onSuccess: () => invalidarCatalogo(qc, empresaId),
  });
}

export function useRenombrarClasificacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; nombre: string }) =>
      bancosApi.renombrarClasificacion(vars.id, vars.nombre),
    onSuccess: () => invalidarCatalogo(qc, empresaId),
  });
}

export function useReasignarConceptoClasificacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; conceptoId: string }) =>
      bancosApi.reasignarConceptoClasificacion(vars.id, vars.conceptoId),
    onSuccess: () => invalidarCatalogo(qc, empresaId),
  });
}

export function useEliminarClasificacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bancosApi.eliminarClasificacion(id),
    onSuccess: () => invalidarCatalogo(qc, empresaId),
  });
}

// ---------------------------------------------------------------------------
// Movimientos
// ---------------------------------------------------------------------------

export function useMovimientos(filtros: FiltrosMovimientos) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.movimientos(empresaId, filtros),
    queryFn: () => bancosApi.movimientos(filtros),
    placeholderData: (prev) => prev, // paginación/filtrado sin parpadeo (keepPreviousData v5)
  });
}

// ---------------------------------------------------------------------------
// Consulta por segmento (mig 0077)
// ---------------------------------------------------------------------------

/**
 * Los créditos de las partidas que consulta el rol del usuario.
 *
 * `retry: false` a propósito: si el rol no tiene alcance el backend responde 200 con
 * `sin_alcance`, así que un error acá es real (sesión, red o permiso) y reintentarlo solo demora
 * el mensaje.
 */
export function useMiSegmento(filtros: FiltrosMovimientos) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.miSegmento(empresaId, filtros),
    queryFn: () => bancosApi.miSegmento(filtros),
    // Sin parpadeo al paginar o filtrar: todas las respuestas de esta pantalla son la misma lista
    // —los créditos de la partida— con otro recorte, así que la anterior sirve de relleno.
    placeholderData: (prev) => prev,
    retry: false,
  });
}

/**
 * Los avisos que hizo el usuario («Mis avisos»). Mismo criterio que useMiSegmento: un rol sin
 * alcance responde 200 con `sin_alcance`, así que un error acá es real y no se reintenta.
 */
export function useMisAvisos(page: number, pageSize: number) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.misAvisos(empresaId, page, pageSize),
    queryFn: () => bancosApi.misAvisos(page, pageSize),
    placeholderData: (prev) => prev,
    retry: false,
  });
}

export function useReportarSegmentacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { movimientoId: string; motivo: string }) =>
      bancosApi.reportarSegmentacion(vars.movimientoId, vars.motivo),
    onSuccess: () => {
      // Su propia pantalla (para que la fila muestre el motivo) y la cola de quien clasifica.
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.miSegmentoRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.reportesSegmentacionRaiz(empresaId) });
    },
  });
}

/**
 * Busca un movimiento que no aparece. Es una MUTACIÓN aunque solo lea: cada consulta deja un
 * evento de auditoría, así que no puede correr sola al montar la pantalla ni quedar en caché.
 */
export function useBuscarFaltante() {
  return useMutation({
    mutationFn: (vars: { fecha: string; monto: string }) =>
      bancosApi.buscarFaltante(vars.fecha, vars.monto),
  });
}

export function useReportarFaltante() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { fecha: string; monto: string; referencia: string; motivo: string }) =>
      bancosApi.reportarFaltante(vars.fecha, vars.monto, vars.referencia, vars.motivo),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.reportesSegmentacionRaiz(empresaId) });
      // «Mis avisos» cuelga de la raíz de su pantalla: el faltante recién enviado tiene que aparecer.
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.miSegmentoRaiz(empresaId) });
    },
  });
}

/** Los roles elegibles y el alcance ya asignado (columna «quién la consulta» del catálogo). */
export function useAlcanceConsulta() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.alcanceConsulta(empresaId),
    queryFn: () => bancosApi.alcanceConsulta(),
    staleTime: 60_000,
  });
}

export function useGuardarConsultaDePartida() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { clasificacionId: string; rolIds: string[] }) =>
      bancosApi.guardarConsultaDePartida(vars.clasificacionId, vars.rolIds),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.alcanceConsulta(empresaId) });
      // Cambiar el alcance cambia lo que ve el equipo: si alguien lo tiene abierto, que se refresque.
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.miSegmentoRaiz(empresaId) });
    },
  });
}

export function useReportesSegmentacion(soloPendientes = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.reportesSegmentacion(empresaId, soloPendientes),
    queryFn: () => bancosApi.reportesSegmentacion(soloPendientes),
    staleTime: 30_000,
  });
}

export function useResolverReporte() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: {
      reporteId: string;
      resolucion: "RECLASIFICADO" | "SIN_CAMBIO";
      respuesta?: string;
    }) => bancosApi.resolverReporte(vars.reporteId, vars.resolucion, vars.respuesta ?? ""),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.reportesSegmentacionRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.miSegmentoRaiz(empresaId) });
    },
  });
}

/**
 * Resumen (cuántos y cuánto) de la selección activa de la hoja de trabajo.
 * Recibe los MISMOS filtros que useMovimientos: es el encabezado de esa misma lista.
 */
export function useResumenSeleccion(filtros: FiltrosMovimientos, agrupar: AgruparResumen) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.resumenSeleccion(empresaId, agrupar, filtros),
    queryFn: () => bancosApi.resumenSeleccion(filtros, agrupar),
    placeholderData: (prev) => prev, // al cambiar un filtro, no parpadea el encabezado
  });
}

/** Clasifica UN movimiento. Invalida movimientos + cuadre + dashboard. */
export function useClasificarMovimiento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { movimientoId: string; conceptoId: string; clasificacionId: string }) =>
      bancosApi.clasificar(vars.movimientoId, vars.conceptoId, vars.clasificacionId),
    onSuccess: () => invalidarClasificacion(qc, empresaId),
  });
}

// ---------------------------------------------------------------------------
// Reglas (clasificación por bloque)
// ---------------------------------------------------------------------------

export function useCrearRegla() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (regla: ReglaClasificacionInput) => bancosApi.crearRegla(regla),
    onSuccess: () => invalidarClasificacion(qc, empresaId),
  });
}

/**
 * Importa el diccionario del catálogo. Con aplicar=false solo previsualiza (no invalida nada);
 * al aplicar cambia catálogo Y clasificación (las reglas nuevas retro-aplican), así que se
 * refresca todo eso.
 */
export function useImportarDiccionario() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ archivo, aplicar }: { archivo: File; aplicar: boolean }) =>
      bancosApi.importarDiccionario(archivo, aplicar),
    onSuccess: (plan) => {
      if (!plan.aplicado) return;
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.conceptosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
      invalidarClasificacion(qc, empresaId);
    },
  });
}

/**
 * Patrones de los movimientos sin clasificar. Comparte prefijo de caché con el resumen de
 * clasificación, así que crear una regla (que invalida la clasificación) también los refresca.
 */
export function usePatrones(periodo?: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.patrones(empresaId, periodo),
    queryFn: () => bancosApi.patrones(periodo),
    staleTime: 60_000,
  });
}

/** Edita prioridad / activo / palabras clave de una regla del motor. */
export function useActualizarRegla() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; input: ReglaUpdateInput }) =>
      bancosApi.actualizarRegla(vars.id, vars.input),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.reglas(empresaId) });
    },
  });
}

export function useEliminarRegla() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bancosApi.eliminarRegla(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.reglas(empresaId) });
    },
  });
}

/** Clasifica un bloque de movimientos seleccionados en un solo request. */
export function useClasificarMasivo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { movimientoIds: string[]; conceptoId: string; clasificacionId: string }) =>
      bancosApi.clasificarMasivo(vars.movimientoIds, vars.conceptoId, vars.clasificacionId),
    onSuccess: () => invalidarClasificacion(qc, empresaId),
  });
}

/** Conteos por estado para el KPI de auto-clasificación (meta ≥90%). */
export function useResumenClasificacion(periodo?: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.resumenClasif(empresaId, periodo),
    queryFn: () => bancosApi.resumenClasificacion(periodo),
  });
}

// ---------------------------------------------------------------------------
// Importaciones
// ---------------------------------------------------------------------------

export function useImportar() {
  return useMutation({
    mutationFn: (vars: { cuentaId: string; archivo: File }) =>
      bancosApi.importar(vars.cuentaId, vars.archivo),
  });
}

export function useConfirmarImportacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { importacionId: string; excluir: string[] }) =>
      bancosApi.confirmar(vars.importacionId, vars.excluir),
    onSuccess: () => {
      // Insertar movimientos afecta listados, cuadre y dashboard de la empresa.
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuadre"] });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
      // Y «Cargas hechas», que está en la misma pantalla: la carga recién confirmada tiene que
      // aparecer ahí, que es donde se revierte si resultó ser la cuenta equivocada.
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.importacionesRaiz(empresaId) });
    },
  });
}

// --- Cargas hechas y reversa de una carga (mig 0085) ---

/** El historial de cargas. `placeholderData` para paginar y filtrar sin parpadeo. */
export function useImportaciones(filtros: FiltrosImportaciones) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.importaciones(empresaId, filtros),
    queryFn: () => bancosApi.importaciones(filtros),
    placeholderData: (prev) => prev,
  });
}

/**
 * Revertir y deshacer mueven LA MISMA plata en sentidos opuestos, así que refrescan lo mismo.
 *
 * Sacar (o devolver) movimientos de los libros cambia el saldo de todas las pantallas que suman:
 * la hoja de trabajo y su resumen, el cuadre, el tablero, la tesorería (saldo diario y checklist),
 * la conciliación del mes, lo que falta clasificar y «Mi partida». Dejar cualquiera de esas con el
 * número viejo hace creer que la corrección no se aplicó.
 */
function invalidarTrasReversa(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.importacionesRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuadre"] });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.tesoreriaRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.conciliacionRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.resumenClasifRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.miSegmentoRaiz(empresaId) });
}

export function useRevertirImportacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { importacionId: string; motivo: string }) =>
      bancosApi.revertirImportacion(vars.importacionId, vars.motivo),
    onSuccess: () => invalidarTrasReversa(qc, empresaId),
  });
}

/**
 * Barrido de códigos internos Bancos↔CxP, a pedido sobre lo ya cargado.
 *
 * Invalida lo mismo que una reversa: conciliar mueve facturas a CONCILIADO y clasifica movimientos
 * que estaban en «No identificado», así que cambia el cuadre, el tablero y lo que falta clasificar.
 */
export function useConciliarCxP() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => bancosApi.conciliarCxP(),
    onSuccess: () => invalidarTrasReversa(qc, empresaId),
  });
}

export function useDeshacerReversaImportacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { importacionId: string; motivo: string }) =>
      bancosApi.deshacerReversaImportacion(vars.importacionId, vars.motivo),
    onSuccess: () => invalidarTrasReversa(qc, empresaId),
  });
}

/**
 * Cargar histórico: subir el archivo y ver el plan. NO escribe nada, así que no invalida nada.
 *
 * El plan vive en el estado de la pantalla y no en la caché: es de UN archivo que el usuario acaba
 * de elegir, y guardarlo por clave haría que al volver a entrar reapareciera el plan de un archivo
 * que ya no está en la mano.
 */
export function useSubirHistorico() {
  return useMutation({
    mutationFn: (archivo: File) => bancosApi.subirHistorico(archivo),
  });
}

/**
 * Confirmar la carga histórica: escribe una importación POR CUENTA y sus movimientos.
 *
 * Mete plata en los libros, así que refresca lo MISMO que la reversa —que la saca—: son la misma
 * lista de pantallas que suman. Y el listado de cargas, porque cada cuenta del archivo aparece ahí
 * como una carga propia que se puede revertir sola.
 */
export function useConfirmarHistorico() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (cargaId: string) => bancosApi.confirmarHistorico(cargaId),
    onSuccess: () => invalidarTrasReversa(qc, empresaId),
  });
}

// ---------------------------------------------------------------------------
// Cuadre / Dashboard
// ---------------------------------------------------------------------------

export function useCuadre(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.cuadre(empresaId, periodo),
    queryFn: () => bancosApi.cuadre(periodo),
  });
}

/** Cuadre jerárquico (Tipo → Concepto → Clasificación) del período. */
export function useCuadreArbol(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.cuadreArbol(empresaId, periodo),
    queryFn: () => bancosApi.cuadreArbol(periodo),
  });
}

export function useDashboard(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.dashboard(empresaId, periodo),
    queryFn: () => bancosApi.dashboard(periodo),
  });
}

// --- Análisis visual (Fase B) ---

/** Tendencia de los últimos 12 meses hasta el período activo (sin huecos). */
export function useSerieMensual(hasta: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.serieMensual(empresaId, hasta),
    queryFn: () => bancosApi.serieMensual(hasta, 12),
  });
}

// ---------------------------------------------------------------------------
// Dimensiones del gasto (departamento y sede) y control presupuestario
// ---------------------------------------------------------------------------

/** Las sedes de la empresa. */
export function useSedes(incluirInactivas = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.sedes(empresaId, incluirInactivas),
    queryFn: () => bancosApi.sedes(incluirInactivas),
    staleTime: 5 * 60_000,
  });
}

/**
 * Los departamentos de la empresa. Es el MISMO catálogo que administra CxP (una sola tabla): lo que
 * se crea o renombra acá se ve allá.
 */
/**
 * El catálogo de departamentos. Por defecto SOLO LOS ACTIVOS, que es lo que debe ofrecer un
 * selector; la pantalla que administra el catálogo pide también los inactivos, porque si no, su
 * botón «Reactivar» no se dibuja nunca y desactivar queda sin vuelta (pasó en producción el
 * 23-dic-2026).
 */
export function useDepartamentosDeBancos(incluirInactivos = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.departamentosBancos(empresaId, incluirInactivos),
    queryFn: () => bancosApi.departamentosDeBancos(incluirInactivos),
    staleTime: 5 * 60_000,
  });
}

/**
 * De qué cuelga un departamento. Se pide ANTES de ofrecer el botón de eliminar para poder decir
 * «tiene 128 movimientos, solo se puede desactivar» en vez de dejar apretar y devolver un error.
 */
export function useUsoDeDepartamento(id: string, habilitado: boolean) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.bancos.departamentosBancosRaiz(empresaId), "uso", id],
    queryFn: () => bancosApi.usoDeDepartamento(id),
    enabled: habilitado && id !== "",
  });
}

/**
 * Invalidación del catálogo de departamentos.
 *
 * Toca el tablero completo además del catálogo: el nombre del departamento se muestra en el control
 * y en el presupuesto, y dejarlo con el viejo haría dudar de si el cambio se guardó.
 */
function useInvalidarDepartamentos() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return () => {
    void qc.invalidateQueries({ queryKey: queryKeys.bancos.departamentosBancosRaiz(empresaId) });
    void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    void qc.invalidateQueries({ queryKey: queryKeys.bancos.presupuestoRaiz(empresaId) });
    // El catálogo es compartido con CxP: sus pantallas también quedan viejas.
    void qc.invalidateQueries({ queryKey: ["cxp", empresaId] });
  };
}

export function useCrearDepartamento() {
  const invalidar = useInvalidarDepartamentos();
  return useMutation({
    mutationFn: (v: { nombre: string; codigo?: string }) =>
      bancosApi.crearDepartamento(v.nombre, v.codigo ?? ""),
    onSuccess: invalidar,
  });
}

export function useRenombrarDepartamento() {
  const invalidar = useInvalidarDepartamentos();
  return useMutation({
    mutationFn: (v: { id: string; nombre: string; codigo?: string }) =>
      bancosApi.renombrarDepartamento(v.id, v.nombre, v.codigo ?? ""),
    onSuccess: invalidar,
  });
}

export function useCambiarActivoDepartamento() {
  const invalidar = useInvalidarDepartamentos();
  return useMutation({
    mutationFn: (v: { id: string; activo: boolean }) =>
      bancosApi.cambiarActivoDepartamento(v.id, v.activo),
    onSuccess: invalidar,
  });
}

export function useEliminarDepartamento() {
  const invalidar = useInvalidarDepartamentos();
  return useMutation({
    mutationFn: (id: string) => bancosApi.eliminarDepartamento(id),
    onSuccess: invalidar,
  });
}

export function useCrearSede() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: { nombre: string; codigo?: string }) => bancosApi.crearSede(v.nombre, v.codigo ?? ""),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.sedesRaiz(empresaId) });
    },
  });
}

export function useRenombrarSede() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: { id: string; nombre: string; codigo?: string }) =>
      bancosApi.renombrarSede(v.id, v.nombre, v.codigo ?? ""),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.sedesRaiz(empresaId) });
      // El nombre de la sede se muestra en el control: dejarlo con el viejo haría dudar del cambio.
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    },
  });
}

export function useCambiarActivoSede() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: { id: string; activo: boolean }) => bancosApi.cambiarActivoSede(v.id, v.activo),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.sedesRaiz(empresaId) });
    },
  });
}

/**
 * Asigna el departamento y la sede POR DEFECTO de una partida.
 *
 * Invalida el tablero completo porque el efecto es retroactivo: con un clic cambia la atribución de
 * toda la historia de esa partida, y dejar la pantalla con los números viejos haría pensar que no
 * pasó nada.
 */
export function useAsignarDimensionesPartida() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: { clasificacionId: string; departamento_id: string; sede_id: string }) =>
      bancosApi.asignarDimensionesPartida(v.clasificacionId, {
        departamento_id: v.departamento_id,
        sede_id: v.sede_id,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
    },
  });
}

/** La excepción de un movimiento puntual. */
export function useAsignarDimensionesMovimiento() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: { movimientoId: string; departamento_id: string; sede_id: string }) =>
      bancosApi.asignarDimensionesMovimiento(v.movimientoId, {
        departamento_id: v.departamento_id,
        sede_id: v.sede_id,
      }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
    },
  });
}

/** El control presupuestario del rango. */
/**
 * «Mi presupuesto»: el control recortado a MIS áreas (mig 0124).
 *
 * La clave NO incluye el usuario: el alcance sale del token, y el token cambia al cambiar de
 * sesión, así que no hay forma de que la caché de una persona le llegue a otra.
 */
export function useMiPresupuesto(desde: string, hasta: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.bancos.raiz(empresaId), "mi-presupuesto", desde, hasta],
    queryFn: () => bancosApi.miPresupuesto(desde, hasta),
    enabled: desde !== "" && hasta !== "",
  });
}

/**
 * «Mi presupuesto», mitad de INGRESO: lo que entró en MIS partidas (mig 0125).
 *
 * `habilitado` sale del permiso: quien tiene solo la mitad de gasto no tiene que ver el 403 de
 * esta llamada en la consola ni un bloque de error en la pantalla.
 */
export function useMiIngreso(desde: string, hasta: string, habilitado = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.bancos.raiz(empresaId), "mi-ingreso", desde, hasta],
    queryFn: () => bancosApi.miIngreso(desde, hasta),
    enabled: habilitado && desde !== "" && hasta !== "",
  });
}

/**
 * Qué meses tiene cargados la empresa, para los selectores de período.
 *
 * Lo pide la barra superior, que está en TODAS las pantallas, así que conviene que cambie poco:
 * el calendario solo se mueve cuando alguien importa un estado de cuenta de un mes nuevo. Si la
 * llamada falla, los selectores caen al respaldo de 18 meses y el sistema sigue andando.
 */
export function usePeriodosDeLaEmpresa() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.bancos.raiz(empresaId), "periodos"],
    queryFn: () => bancosApi.periodos(),
    staleTime: 5 * 60 * 1000,
  });
}

/**
 * El desglose de MI área. `departamentoId` vacío no pide nada: el servidor lo rechazaría igual
 * (un área vacía no vale como «todas»), pero no vale el viaje.
 */
export function useMisPartidasDeArea(
  desde: string,
  hasta: string,
  departamentoId: string,
  dia?: RangoDias,
) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [
      ...queryKeys.bancos.raiz(empresaId),
      "mi-presupuesto-partidas",
      desde,
      hasta,
      departamentoId,
      dia?.desde ?? "",
      dia?.hasta ?? "",
    ],
    queryFn: () => bancosApi.misPartidasDeArea(desde, hasta, departamentoId, dia),
    enabled: departamentoId !== "" && desde !== "" && hasta !== "",
  });
}

/**
 * La marca de la empresa activa: su color y si tiene logotipo.
 *
 * La pide el shell en cada carga para pintarse, así que conviene que cambie poco: la marca se
 * edita una vez cada mucho. Si la llamada falla, la aplicación usa el verde del grupo.
 */
export function useMarcaDeEmpresa() {
  // NO usa `useEmpresaId`: esa función LANZA cuando no hay empresa activa, y este hook lo llama
  // el logotipo, que también se dibuja en el LOGIN y en el selector de empresa —donde todavía no
  // hay ninguna—. Con `useEmpresaId` la pantalla de login se caía entera.
  const { empresaActiva } = useAuth();
  const empresaId = empresaActiva?.id ?? "";
  return useQuery({
    queryKey: [...queryKeys.bancos.raiz(empresaId), "marca"],
    queryFn: () => bancosApi.marca(),
    // Sin empresa no hay marca que pedir, y la llamada saldría sin token.
    enabled: empresaId !== "",
    staleTime: 10 * 60 * 1000,
  });
}

/**
 * El logotipo de la empresa, listo para un `<img src>`.
 *
 * ── POR QUÉ NO SE PONE LA URL DIRECTA ────────────────────────────────────────────────────────
 *
 * El endpoint exige el token y un `<img>` no manda encabezados: la URL cruda devuelve 401 y el
 * logotipo no aparece nunca. (Pasó: la primera versión usaba `src="/api/v1/..."` y además tenía
 * mal el prefijo —es `/v1`—, así que servía el HTML de la aplicación y el `onError` caía siempre
 * a la insignia. Se vio en pantalla, no en los tests.)
 *
 * Se baja con el cliente autenticado y se expone como object URL, que se LIBERA al cambiar o al
 * desmontar: sin eso, cada cambio de empresa deja un blob colgado en memoria.
 */
export function useLogoDeEmpresa() {
  const { empresaActiva } = useAuth();
  const { data: marca } = useMarcaDeEmpresa();
  const [url, setUrl] = useState("");

  const tiene = marca?.tiene_logo ?? false;
  // La marca de tiempo entra en la dependencia para que al reemplazar el logotipo se vuelva a
  // bajar: el contenido cambió aunque la empresa sea la misma.
  const version = marca?.actualizada_en ?? "";

  useEffect(() => {
    if (!tiene || !empresaActiva) {
      setUrl("");
      return;
    }
    let vivo = true;
    let creada = "";
    void bancosApi
      .logoMarca(version)
      .then((blob) => {
        if (!vivo) return;
        creada = URL.createObjectURL(blob);
        setUrl(creada);
      })
      .catch(() => {
        // Un logotipo que no se pudo bajar NO puede dejar la barra sin marca: se cae a la
        // insignia del grupo, igual que si no hubiera logotipo.
        if (vivo) setUrl("");
      });
    return () => {
      vivo = false;
      if (creada) URL.revokeObjectURL(creada);
    };
  }, [tiene, version, empresaActiva?.id]);

  return url;
}

/** Guarda el color o el logotipo. Las tres mutaciones devuelven la marca ya actualizada. */
export function useGuardarMarca() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  const clave = [...queryKeys.bancos.raiz(empresaId), "marca"];
  const alGuardar = (res: MarcaDeEmpresa) => qc.setQueryData(clave, res);

  return {
    color: useMutation({
      mutationFn: (v: string) => bancosApi.guardarColorMarca(v),
      onSuccess: alGuardar,
    }),
    subirLogo: useMutation({
      mutationFn: (f: File) => bancosApi.subirLogoMarca(f),
      onSuccess: alGuardar,
    }),
    quitarLogo: useMutation({
      mutationFn: () => bancosApi.quitarLogoMarca(),
      onSuccess: alGuardar,
    }),
  };
}

/** Mi área mes a mes: cada mes contra SU propio presupuesto. */
export function useMiPresupuestoMeses(
  desde: string,
  hasta: string,
  departamentoId: string,
  dia?: RangoDias,
) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [
      ...queryKeys.bancos.raiz(empresaId),
      "mi-presupuesto-meses",
      desde,
      hasta,
      departamentoId,
      dia?.desde ?? "",
      dia?.hasta ?? "",
    ],
    queryFn: () => bancosApi.miPresupuestoMeses(desde, hasta, departamentoId, dia),
    enabled: departamentoId !== "" && desde !== "" && hasta !== "",
  });
}

/** Mis partidas de ingreso mes a mes: cada mes contra SU propia meta. */
export function useMiIngresoMeses(desde: string, hasta: string, dia?: RangoDias) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [
      ...queryKeys.bancos.raiz(empresaId),
      "mi-ingreso-meses",
      desde,
      hasta,
      dia?.desde ?? "",
      dia?.hasta ?? "",
    ],
    queryFn: () => bancosApi.miIngresoMeses(desde, hasta, dia),
    enabled: desde !== "" && hasta !== "",
  });
}

/** El mes a mes de MIS partidas de ingreso. */
export function useMiSerieDeIngreso(
  desde: string,
  hasta: string,
  habilitado = true,
  dia?: RangoDias,
) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [
      ...queryKeys.bancos.raiz(empresaId),
      "mi-ingreso-serie",
      desde,
      hasta,
      dia?.desde ?? "",
      dia?.hasta ?? "",
    ],
    queryFn: () => bancosApi.miSerieDeIngreso(desde, hasta, dia),
    enabled: habilitado && desde !== "" && hasta !== "",
  });
}

/** «Qué ve» una persona: sus áreas de gasto y sus partidas de ingreso. */
export function useAlcanceDeUsuario(usuarioId: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.bancos.raiz(empresaId), "alcance-usuario", usuarioId],
    queryFn: () => bancosApi.alcanceDeUsuario(usuarioId),
    enabled: usuarioId !== "",
  });
}

/**
 * Guarda las áreas o las partidas de una persona.
 *
 * Las dos mutaciones devuelven la ficha completa, así que se escribe directo en la caché en vez
 * de invalidar: el panel está abierto y un parpadeo mientras se recarga haría dudar de si guardó.
 */
export function useGuardarAlcanceDeUsuario(usuarioId: string) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  const clave = [...queryKeys.bancos.raiz(empresaId), "alcance-usuario", usuarioId];

  const areas = useMutation({
    mutationFn: (v: AreaAsignada[]) => bancosApi.guardarAreasDeUsuario(usuarioId, v),
    onSuccess: (res) => qc.setQueryData(clave, res),
  });
  const partidas = useMutation({
    mutationFn: (v: string[]) => bancosApi.guardarPartidasDeUsuario(usuarioId, v),
    onSuccess: (res) => qc.setQueryData(clave, res),
  });
  return { areas, partidas };
}

export function useControl(
  desde: string,
  hasta: string,
  agruparPor: AgruparControlPor,
) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.control(empresaId, desde, hasta, agruparPor),
    queryFn: () => bancosApi.control(desde, hasta, agruparPor),
  });
}

/** En qué partidas gastó una dimensión. `id` vacío = el gasto sin atribuir. */
export function usePartidasDeDimension(
  desde: string,
  hasta: string,
  agruparPor: "departamento" | "sede",
  id: string,
  habilitado: boolean,
) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.partidasDimension(empresaId, desde, hasta, agruparPor, id),
    queryFn: () => bancosApi.partidasDeDimension(desde, hasta, agruparPor, id),
    enabled: habilitado,
  });
}

export function usePresupuesto(desde: string, hasta: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.presupuesto(empresaId, desde, hasta),
    queryFn: () => bancosApi.presupuesto(desde, hasta),
  });
}

/** Quién tocó el presupuesto. `departamentoId` vacío trae los de toda la empresa. */
export function useAuditoriaPresupuesto(departamentoId: string, limite: number) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.auditoriaPresupuesto(empresaId, departamentoId, limite),
    queryFn: () => bancosApi.auditoriaPresupuesto(departamentoId, limite),
  });
}

export function useGuardarPresupuesto() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: {
      departamento_id: string;
      periodo: string;
      monto: string;
      nota?: string;
      clasificacion_id?: string;
    }) => bancosApi.guardarPresupuesto(v),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.presupuestoRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    },
  });
}

/** Declarar el mismo monto mensual en todo un rango (el año, normalmente). */
export function useGuardarPresupuestoEnRango() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: {
      departamento_id: string;
      desde: string;
      hasta: string;
      monto: string;
      nota?: string;
      clasificacion_id?: string;
    }) => bancosApi.guardarPresupuestoEnRango(v),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.presupuestoRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    },
  });
}

export function useBorrarPresupuesto() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: { departamento_id: string; periodo: string; clasificacion_id?: string }) =>
      bancosApi.borrarPresupuesto(v.departamento_id, v.periodo, v.clasificacion_id ?? ""),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.presupuestoRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    },
  });
}

/**
 * Traer la clasificación hecha en Excel. Una sola mutación para previsualizar y para aplicar: el
 * plan que se ve en pantalla es el mismo que se ejecuta.
 *
 * Al aplicar invalida los movimientos, el cuadre y el tablero de la empresa: la clasificación mueve
 * el EBITDA y dejar la pantalla con el número viejo haría dudar de si el archivo sirvió.
 */
export function useClasificarDesdeExcel() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: {
      archivo: File;
      cuentaBancariaId?: string;
      reemplazar?: boolean;
      aplicar?: boolean;
    }) => bancosApi.clasificarDesdeExcel(v.archivo, v),
    onSuccess: (plan) => {
      if (!plan.aplicado || plan.clasificados === 0) return;
      qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
      qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuadre"] });
      qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
      qc.invalidateQueries({ queryKey: queryKeys.bancos.resumenClasifRaiz(empresaId) });
    },
  });
}

/**
 * Análisis de partidas en el tiempo. El rango va explícito en la clave: pedir otro semestre
 * es otra consulta, no la misma con otros datos.
 */
/**
 * `habilitado` en false para no pedir un rango que el servidor va a rechazar —más de 24 meses, o
 * invertido—. Con el rango libre eso se puede teclear, y gastar la consulta solo sirve para
 * cambiar un mensaje claro de la pantalla por un error del servidor.
 */
export function useAnalisisPartidas(desde: string, hasta: string, comparar = false, habilitado = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.analisisPartidas(empresaId, desde, hasta, comparar),
    queryFn: () => bancosApi.analisisPartidas(desde, hasta, comparar),
    enabled: habilitado,
  });
}

/**
 * El flujo esperado de los próximos meses.
 *
 * El histórico va en la clave junto con el horizonte: cambiar cualquiera de los dos es otra
 * proyección, no la misma con más datos.
 */
export function useFlujoProyectado(desde: string, hasta: string, meses: number) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.flujoProyectado(empresaId, desde, hasta, meses),
    queryFn: () => bancosApi.flujoProyectado(desde, hasta, meses),
  });
}

/**
 * El día a día de las partidas seleccionadas.
 *
 * `enabled` con la selección vacía: sin partidas elegidas no hay pregunta que hacer, y pedirlo
 * igual traería el día a día de nada. El servidor también lo protege, pero la pantalla no debería
 * hacer el viaje.
 */
export function useAnalisisPartidasDiario(desde: string, hasta: string, clasificaciones: string[]) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.analisisPartidasDiario(empresaId, desde, hasta, clasificaciones),
    queryFn: () => bancosApi.analisisPartidasDiario(desde, hasta, clasificaciones),
    enabled: clasificaciones.length > 0,
  });
}

/** Totales por día del período (calendario de flujo). */
export function useCalendarioDiario(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.calendario(empresaId, periodo),
    queryFn: () => bancosApi.calendarioDiario(periodo),
  });
}

/** Créditos/débitos del período por cuenta bancaria. */
export function useResumenPorCuenta(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.cuentasResumen(empresaId, periodo),
    queryFn: () => bancosApi.resumenPorCuenta(periodo),
  });
}

// --- Proyecciones (Fase C) ---

/** Escenario de proyección calculado en el backend (no persiste). */
export function useProyeccion(periodo: string, metodo: MetodoProyeccion, metaPct: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.proyeccion(empresaId, periodo, metodo, metaPct),
    queryFn: () => bancosApi.proyeccion(periodo, metodo, metaPct),
    placeholderData: (prev) => prev, // cambiar método/meta sin parpadeo
  });
}

export function useGuardarEscenario() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { periodo: string; metodo: MetodoProyeccion; metaPct: string }) =>
      bancosApi.guardarEscenario(vars.periodo, vars.metodo, vars.metaPct),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.escenariosRaiz(empresaId) });
    },
  });
}

/** Escenarios guardados (con el real del período para medir precisión). */
export function useEscenarios(periodo?: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.escenarios(empresaId, periodo),
    queryFn: () => bancosApi.escenarios(periodo),
  });
}

// ---------------------------------------------------------------------------
// Período (estado + cierre)
// ---------------------------------------------------------------------------

export function usePeriodo(periodo: string) {
  const empresaId = useEmpresaId();
  const { anio, mes } = partesPeriodo(periodo);
  return useQuery({
    queryKey: queryKeys.bancos.periodo(empresaId, anio, mes),
    queryFn: () => bancosApi.periodo(anio, mes),
  });
}

export function useCerrarPeriodo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (periodo: string) => {
      const { anio, mes } = partesPeriodo(periodo);
      return bancosApi.cerrarPeriodo(anio, mes);
    },
    onSuccess: (_data, periodo) => {
      const { anio, mes } = partesPeriodo(periodo);
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.periodo(empresaId, anio, mes) });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    },
  });
}

// ---------------------------------------------------------------------------
// Traslados
// ---------------------------------------------------------------------------

export function usePropuestasTraslado(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.propuestas(empresaId, periodo),
    queryFn: () => bancosApi.propuestasTraslado(periodo),
  });
}

export function useEmparejarTraslado() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { debitoId: string; creditoId: string }) =>
      bancosApi.emparejar(vars.debitoId, vars.creditoId),
    onSuccess: () => invalidarTraslados(qc, empresaId),
  });
}

export function useDesemparejarTraslado() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (movimientoId: string) => bancosApi.desemparejar(movimientoId),
    onSuccess: () => invalidarTraslados(qc, empresaId),
  });
}

// ---------------------------------------------------------------------------
// Tipo de cambio
// ---------------------------------------------------------------------------

export function useTipoCambio(periodo: string) {
  const empresaId = useEmpresaId();
  const { anio, mes } = partesPeriodo(periodo);
  return useQuery({
    queryKey: queryKeys.bancos.tipoCambio(empresaId, anio, mes),
    queryFn: () => bancosApi.tipoCambio(anio, mes),
  });
}

export function useRegistrarCotizacion(periodo: string) {
  const empresaId = useEmpresaId();
  const { anio, mes } = partesPeriodo(periodo);
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (cotizacion: CotizacionInput) => bancosApi.registrarCotizacion(cotizacion),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.tipoCambio(empresaId, anio, mes) });
    },
  });
}

/** Parámetros de negocio de la empresa (tolerancia de traslado, etc.). */
export function useParametros() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.parametros(empresaId),
    queryFn: () => bancosApi.parametros(),
    staleTime: 5 * 60_000,
  });
}

export function useActualizarTolerancia() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (toleranciaPct: string) => bancosApi.actualizarTolerancia(toleranciaPct),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.parametros(empresaId) });
      // La tolerancia cambia qué pares de traslado se proponen.
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "propuestas"] });
    },
  });
}

/** Último resultado de sincronización con el BCCR (o sin sincronizar). */
export function useUltimoSyncBCCR() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.ultimoSync(empresaId),
    queryFn: () => bancosApi.ultimoSyncBCCR(),
  });
}

export function useSincronizarBCCR(periodo: string) {
  const empresaId = useEmpresaId();
  const { anio, mes } = partesPeriodo(periodo);
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (fecha?: string) => bancosApi.sincronizarBCCR(fecha),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.ultimoSync(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.tipoCambio(empresaId, anio, mes) });
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
    },
  });
}

export function useCongelarTipoCambio(periodo: string) {
  const empresaId = useEmpresaId();
  const { anio, mes } = partesPeriodo(periodo);
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => bancosApi.congelarTipoCambio(anio, mes),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.tipoCambio(empresaId, anio, mes) });
      // Congelar TC recalcula montos en CRC -> refrescar listados/cuadre/dashboard.
      void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuadre"] });
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    },
  });
}

// ---------------------------------------------------------------------------
// Invalidaciones compartidas
// ---------------------------------------------------------------------------

/** Clasificar (individual, masivo o por regla) afecta listados, cuadre, dashboard y KPI. */
function invalidarClasificacion(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuadre"] });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.resumenClasifRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.reglas(empresaId) }); // aciertos
  // Los avisos muestran la partida que el movimiento tiene HOY. Sin esta línea, clasificar desde
  // la fila de Reportados dejaba la celda con la partida VIEJA hasta recargar la página: el
  // cambio se había guardado, pero la pantalla decía que no. Va acá y no en el llamador porque
  // cualquier camino que reclasifique —la grilla, una regla, el Excel— puede tocar un movimiento
  // que alguien reportó.
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.reportesSegmentacionRaiz(empresaId) });
}

/** Emparejar/desemparejar afecta propuestas, movimientos y dashboard (EBITDA). */
function invalidarTraslados(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "propuestas"] });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.movimientosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
}

// ─────────── Corregir lo que se creó mal: bancos, cuentas y fusión del catálogo ───────────

/** Invalida las dos listas del catálogo de cuentas (con y sin inactivas). */
function invalidarCuentas(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "cuentas"] });
  void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "catalogo-bancos"] });
}

export function useEliminarBanco() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bancosApi.eliminarBanco(id),
    onSuccess: () => invalidarCuentas(qc, empresaId),
  });
}

export function useCambiarActivoBanco() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; activo: boolean }) => bancosApi.cambiarActivoBanco(vars.id, vars.activo),
    onSuccess: () => invalidarCuentas(qc, empresaId),
  });
}

export function useEliminarCuenta() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bancosApi.eliminarCuenta(id),
    onSuccess: () => invalidarCuentas(qc, empresaId),
  });
}

export function useCambiarActivoCuenta() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; activo: boolean }) => bancosApi.cambiarActivoCuenta(vars.id, vars.activo),
    onSuccess: () => invalidarCuentas(qc, empresaId),
  });
}

/** Alias y banco siempre; moneda e IBAN solo si la cuenta no tiene movimientos. */
export function useActualizarCuenta() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; cambio: CambioDeCuenta }) =>
      bancosApi.actualizarCuenta(vars.id, vars.cambio),
    onSuccess: () => invalidarCuentas(qc, empresaId),
  });
}

/** Qué cuelga de la cuenta. Se pide al abrir la fila, para avisar antes de que choque. */
export function useUsoDeCuenta(cuentaId: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["bancos", empresaId, "cuenta-uso", cuentaId],
    queryFn: () => bancosApi.usoDeCuenta(cuentaId),
    enabled: cuentaId !== "",
  });
}

/**
 * Fusionar mueve movimientos, reglas, documentos de CxP, vales de caja chica y gastos de
 * proveedor. Toca TRES módulos, así que se invalida la caché completa: una invalidación
 * parcial dejaría alguna pantalla mostrando un concepto que ya no existe.
 */
export function useFusionarConcepto() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; destinoId: string }) =>
      bancosApi.fusionarConcepto(vars.id, vars.destinoId),
    onSuccess: () => void qc.invalidateQueries(),
  });
}

export function useFusionarClasificacion() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; destinoId: string; confirmarCambioDeConcepto?: boolean }) =>
      bancosApi.fusionarClasificacion(vars.id, vars.destinoId, vars.confirmarCambioDeConcepto ?? false),
    onSuccess: () => void qc.invalidateQueries(),
  });
}

// ---------------------------------------------------------------------------
// Formatos de banco configurables (mig 0108)
// ---------------------------------------------------------------------------

/** Los formatos configurados, los seis de fábrica y la lista cerrada de formatos de fecha. */
export function useFormatosBanco() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.formatos(empresaId),
    queryFn: () => formatosBancoApi.listar(),
  });
}

export function useGuardarFormatoBanco() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (f: Omit<FormatoBanco, "id"> & { id?: string }) => formatosBancoApi.guardar(f),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.bancos.formatos(empresaId) }),
  });
}

export function useBorrarFormatoBanco() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => formatosBancoApi.borrar(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.bancos.formatos(empresaId) }),
  });
}

/**
 * Corre el formato contra un archivo de verdad.
 *
 * Mutación y no query a propósito: no es un dato que se consulta, es una acción que se dispara
 * con un archivo que la persona acaba de elegir. Cachearla haría que al corregir una columna se
 * siguiera viendo el resultado anterior, que es lo contrario de lo que esta pantalla sirve.
 */
export function useProbarFormatoBanco() {
  return useMutation({
    mutationFn: (v: { formato: Partial<FormatoBanco>; archivo: File }) =>
      formatosBancoApi.probar(v.formato, v.archivo),
  });
}

// ── Gerencias y umbrales del presupuesto (mig 0130) ──────────────────────────

/**
 * El catálogo de gerencias de la empresa.
 *
 * `soloActivas` entra en la clave de caché: la pantalla que las administra pide todas y el
 * selector pide solo las vigentes. Sin ese eje, abrir una después de la otra mostraría la lista
 * de la primera.
 */
export function useGerencias(soloActivas = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.gerencias(empresaId, soloActivas),
    queryFn: () => bancosApi.gerencias(soloActivas),
  });
}

/**
 * Invalida todo lo que cambia al tocar una gerencia.
 *
 * No alcanza con la lista: atribuir un departamento cambia el CONTROL —de qué gerencia cuelga su
 * gasto—, así que el tablero del GG quedaría mostrando el reparto anterior hasta recargar.
 */
function useInvalidarGerencias() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return () => {
    void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "gerencias"] });
    void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
    // Por prefijo: la clave de departamentos lleva además `soloActivos`, y hay que alcanzar
    // las dos variantes.
    void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "departamentos"] });
  };
}

export function useCrearGerencia() {
  const invalidar = useInvalidarGerencias();
  return useMutation({
    mutationFn: (v: { nombre: string; codigo?: string }) =>
      bancosApi.crearGerencia(v.nombre, v.codigo ?? ""),
    onSuccess: invalidar,
  });
}

export function useRenombrarGerencia() {
  const invalidar = useInvalidarGerencias();
  return useMutation({
    mutationFn: (v: { id: string; nombre: string; codigo?: string; orden?: number }) =>
      bancosApi.actualizarGerencia(v.id, v.nombre, v.codigo ?? "", v.orden ?? 0),
    onSuccess: invalidar,
  });
}

export function useCambiarActivoGerencia() {
  const invalidar = useInvalidarGerencias();
  return useMutation({
    mutationFn: (v: { id: string; activo: boolean }) =>
      bancosApi.cambiarActivoGerencia(v.id, v.activo),
    onSuccess: invalidar,
  });
}

export function useEliminarGerencia() {
  const invalidar = useInvalidarGerencias();
  return useMutation({
    mutationFn: (id: string) => bancosApi.eliminarGerencia(id),
    onSuccess: invalidar,
  });
}

/** Decide a qué gerencia sube un departamento. Gerencia vacía lo deja sin atribuir. */
export function useAtribuirDepartamento() {
  const invalidar = useInvalidarGerencias();
  return useMutation({
    mutationFn: (v: { departamentoId: string; gerenciaId: string }) =>
      bancosApi.atribuirDepartamento(v.departamentoId, v.gerenciaId),
    onSuccess: invalidar,
  });
}

/** Los umbrales vigentes. Los lee cualquiera que vea el control: es contra qué se lo juzga. */
export function usePoliticaPresupuesto() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.bancos.politicaPresupuesto(empresaId),
    queryFn: () => bancosApi.politicaPresupuesto(),
  });
}

export function useGuardarPoliticaPresupuesto() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (v: { aviso: string; critico: string; nota: string }) =>
      bancosApi.guardarPoliticaPresupuesto(v.aviso, v.critico, v.nota),
    onSuccess: (res) => {
      qc.setQueryData(queryKeys.bancos.politicaPresupuesto(empresaId), res);
      // Cambiar los umbrales repinta TODOS los semáforos: el control, «Mi presupuesto» y el mes
      // a mes. Sin esto, la pantalla seguiría mostrando los colores del criterio anterior.
      void qc.invalidateQueries({ queryKey: ["bancos", empresaId, "dashboard"] });
      void qc.invalidateQueries({ queryKey: [...queryKeys.bancos.raiz(empresaId)] });
    },
  });
}
