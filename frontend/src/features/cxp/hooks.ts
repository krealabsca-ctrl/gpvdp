/**
 * Hooks de TanStack Query del módulo CxP.
 *
 * Reglas (skill gpvdp-data-layer):
 *  - Estado de servidor SOLO aquí (Query), namespaced por empresa activa.
 *  - Invalidación explícita tras cada mutación (listados + detalle afectado).
 */

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { queryKeys } from "@/api/queryKeys";
import {
  cxpApi,
  type MedioPagoAlterno,
  type TipoAdjunto,
  type AccionMasiva,
  type DepartamentoInput,
  type DocumentoInput,
  type FiltrosDocumentos,
  type FiltrosRecepcion,
  type FilaIBAN,
  type FondoInput,
  type ValeInput,
  type FiltrosProveedores,
  type ModoPago,
  type NivelCatalogo,
  type PrioridadInput,
  type ProveedorInput,
  type TipoFactura,
  type CierrePeriodo,
  type EstadoResponsabilidad,
  type FiltrosResponsabilidades,
  type ResponsabilidadInput,
  type FeriadoInput,
} from "@/api/cxp";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";

// ---------------------------------------------------------------------------
// Proveedores
// ---------------------------------------------------------------------------

export function useProveedores(filtros: FiltrosProveedores, page = 1, pageSize = 50) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.proveedores(empresaId, { ...filtros, page, pageSize }),
    queryFn: () => cxpApi.proveedores(filtros, page, pageSize),
    placeholderData: (prev) => prev, // búsqueda/paginación/filtros sin parpadeo
  });
}

/** Lista COMPLETA de proveedores (para poblar selects sin tope de página). */
export function useTodosProveedores() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.proveedoresTodos(empresaId),
    queryFn: () => cxpApi.todosProveedores(),
    // Cinco minutos, igual que los catálogos de Bancos (10-nov-2026). Esta lista son DOS
    // peticiones de 649 proveedores y se usa para llenar selectores: con un minuto, bastaba
    // navegar a otra pantalla y volver para volver a traerlos enteros. Quien crea o edita un
    // proveedor NO espera esos cinco minutos —`invalidarProveedores` refresca en el acto—, así
    // que lo único que esto alarga es el refresco de un cambio hecho por OTRA persona.
    staleTime: 5 * 60_000,
  });
}

export function useProveedor(id: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.proveedor(empresaId, id ?? ""),
    queryFn: () => cxpApi.proveedor(id!),
    enabled: !!id,
  });
}

export function useCrearProveedor() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ProveedorInput) => cxpApi.crearProveedor(input),
    onSuccess: () => {
      invalidarProveedores(qc, empresaId);
    },
  });
}

export function useActualizarProveedor() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; input: ProveedorInput }) =>
      cxpApi.actualizarProveedor(vars.id, vars.input),
    onSuccess: (_data, vars) => {
      invalidarProveedores(qc, empresaId);
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.proveedor(empresaId, vars.id) });
    },
  });
}

export function useDesactivarProveedor() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.desactivarProveedor(id),
    onSuccess: () => {
      invalidarProveedores(qc, empresaId);
    },
  });
}

// ---------------------------------------------------------------------------
// El convenio del proveedor, en lote (21-oct-2026)
// ---------------------------------------------------------------------------

/**
 * Proveedores que declaran «contado» en sus comprobantes.
 *
 * `soloPendientes` deja fuera a los que ya tienen las dos condiciones puestas: son los que no
 * tienen nada que hacer, y mezclarlos obliga a buscar los que sí entre los que no.
 */
export function useCandidatosConvenio(soloPendientes = true, habilitado = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.candidatosConvenio(empresaId, soloPendientes),
    queryFn: () => cxpApi.candidatosConvenio(soloPendientes),
    enabled: !!empresaId && habilitado,
  });
}

/**
 * Pone el convenio a varios proveedores de una vez.
 *
 * NO libera nada: liberar lo que ya está trancado es una decisión aparte, con su propio monto a la
 * vista y su propio motivo.
 */
export function useMarcarConvenioMasivo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { ids: string[]; convenio: "XML" | "PROVEEDOR"; pasarACredito?: boolean }) =>
      cxpApi.marcarConvenioMasivo(vars.ids, vars.convenio, vars.pasarACredito ?? true),
    onSuccess: () => {
      invalidarProveedores(qc, empresaId);
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.candidatosConvenioRaiz(empresaId) });
    },
  });
}

/**
 * Cuántas facturas y por cuánto se liberarían, para verlo ANTES de decidir.
 *
 * Va como mutación y no como query a propósito: es un POST (la lista de proveedores no cabe en la
 * URL) y la cifra se pide en el momento de decidir. Una cifra cacheada acá sería una cifra vieja
 * sosteniendo una firma.
 */
export function useBloqueadasDeProveedores() {
  return useMutation({
    mutationFn: (ids: string[]) => cxpApi.bloqueadasDeProveedores(ids),
  });
}

/**
 * Levanta el candado de todo lo bloqueado de esos proveedores.
 *
 * Invalida la raíz de CxP de la empresa: las facturas liberadas cambian de cara en la Bandeja, en
 * el tablero y en el panel de la ficha. Antes invalidaba `["cxp"]` a secas —las tres empresas—
 * porque el módulo arrastraba dos formas de clave y ese era el único prefijo que alcanzaba a las
 * dos; desde que la empresa va segunda en todas, la raíz basta.
 */
export function useLiberarDeProveedores() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (vars: { ids: string[]; motivo: string }) =>
      cxpApi.liberarDeProveedores(vars.ids, vars.motivo),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) });
    },
  });
}

// ---------------------------------------------------------------------------
// Departamentos (catálogo)
// ---------------------------------------------------------------------------

export function useDepartamentos(soloActivos = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.departamentos(empresaId, soloActivos),
    queryFn: () => cxpApi.departamentos(soloActivos),
    // Mismo criterio que los proveedores: es un catálogo, se invalida explícitamente al crearlo o
    // editarlo (`invalidarDepartamentos`), y los departamentos de una empresa no cambian solos.
    staleTime: 5 * 60_000,
  });
}

function invalidarDepartamentos(qc: QueryClient, empresaId: string) {
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.departamentos(empresaId, true) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.departamentos(empresaId, false) });
}

export function useCrearDepartamento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: DepartamentoInput) => cxpApi.crearDepartamento(input),
    onSuccess: () => invalidarDepartamentos(qc, empresaId),
  });
}

export function useActualizarDepartamento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; input: DepartamentoInput }) =>
      cxpApi.actualizarDepartamento(vars.id, vars.input),
    onSuccess: () => invalidarDepartamentos(qc, empresaId),
  });
}

export function useDesactivarDepartamento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.desactivarDepartamento(id),
    onSuccess: () => invalidarDepartamentos(qc, empresaId),
  });
}

export function useReactivarDepartamento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.reactivarDepartamento(id),
    onSuccess: () => invalidarDepartamentos(qc, empresaId),
  });
}

// ---------------------------------------------------------------------------
// Documentos
// ---------------------------------------------------------------------------

export function useDocumentos(filtros: FiltrosDocumentos) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.documentos(empresaId, filtros),
    queryFn: () => cxpApi.documentos(filtros),
    placeholderData: (prev) => prev,
  });
}

export function useDocumento(id: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.documento(empresaId, id ?? ""),
    queryFn: () => cxpApi.documento(id!),
    enabled: !!id,
  });
}

export function useCrearDocumento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: DocumentoInput) => cxpApi.crearDocumento(input),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.documentosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.dashboardRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.bandeja(empresaId) });
      // Un anticipo/abono recién creado debe aparecer en la billetera («en trámite»).
      void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "anticipos-empresa"] });
      void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "anticipos-disponibles"] });
    },
  });
}

// ---------------------------------------------------------------------------
// Transiciones de estado (revisar / aprobar / pagar / conciliar). Cada una
// afecta el detalle del documento y todos los listados.
// ---------------------------------------------------------------------------

function useTransicionDocumento(fn: (id: string) => Promise<unknown>) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => fn(id),
    onSuccess: (_data, id) => invalidarDocumento(qc, empresaId, id),
  });
}

export function useRevisarDocumento() {
  return useTransicionDocumento((id) => cxpApi.revisar(id));
}
export function useAprobarDocumento() {
  return useTransicionDocumento((id) => cxpApi.aprobar(id));
}
export function usePagarDocumento() {
  return useTransicionDocumento((id) => cxpApi.pagar(id));
}
export function useConciliarDocumento() {
  return useTransicionDocumento((id) => cxpApi.conciliar(id));
}

export function useProgramarDocumento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; fecha: string }) => cxpApi.programar(vars.id, vars.fecha),
    onSuccess: (_data, vars) => invalidarDocumento(qc, empresaId, vars.id),
  });
}

/**
 * Transición masiva del flujo (revisar/aprobar/programar/pagar/conciliar en lote).
 * Invalida los listados, el tablero, la Bandeja, los lotes y el detalle/historial de cada
 * documento tocado (si no, al abrir uno se ve el estado viejo).
 */
export function useTransicionMasiva() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { accion: AccionMasiva; ids: string[]; fecha?: string; nota?: string }) =>
      cxpApi.transicionMasiva(vars.accion, vars.ids, vars.fecha, vars.nota),
    onSuccess: (_data, vars) => {
      invalidarDocs(qc, empresaId, vars.ids);
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.lotes(empresaId) });
    },
  });
}

// ---------------------------------------------------------------------------
// Validación por departamento (asignar depto, validar, devolver)
// ---------------------------------------------------------------------------

/**
 * Invalida lo que cambia al mover documentos desde la Bandeja. Ojo: "documentos" (listados)
 * NO es prefijo de "documento" (detalle) ni de "historial", así que ambos van explícitos —
 * si no, al abrir el documento se veía el estado anterior y la línea de tiempo sin el
 * evento nuevo, que es literalmente «hago el seguimiento y no cambia».
 */
function invalidarDocs(qc: QueryClient, empresaId: string, ids: string[] = []) {
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.documentosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.dashboardRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.bandeja(empresaId) });
  for (const id of ids) {
    void qc.invalidateQueries({ queryKey: queryKeys.cxp.documento(empresaId, id) });
    void qc.invalidateQueries({ queryKey: queryKeys.cxp.historial(empresaId, id) });
  }
}

export function useAsignarDepartamentoDoc() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; departamentoId: string }) =>
      cxpApi.asignarDepartamentoDoc(vars.id, vars.departamentoId),
    onSuccess: (_data, vars) => invalidarDocs(qc, empresaId, [vars.id]),
  });
}

export function useValidarDepto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; respaldo: string; nota?: string }) =>
      cxpApi.validarDepto(vars.id, vars.respaldo, vars.nota),
    onSuccess: (_data, vars) => invalidarDocs(qc, empresaId, [vars.id]),
  });
}

/**
 * «Ya se pagó por otro medio» (mig 0102): la factura queda LIQUIDADA con el medio guardado.
 *
 * Invalida también la lista de LOTES, no solo el documento: cerrar una factura que estaba en un
 * corte le quita una línea a ese corte, y sin esta invalidación la pantalla del lote seguiría
 * mostrando el total viejo hasta que alguien recargara.
 */
export function useCerrarPorOtroMedio() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; medio: MedioPagoAlterno; motivo: string; valeId?: string }) =>
      cxpApi.cerrarPorOtroMedio(vars.id, vars.medio, vars.motivo, vars.valeId),
    onSuccess: (_data, vars) => {
      invalidarDocs(qc, empresaId, [vars.id]);
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.lotes(empresaId) });
    },
  });
}

export function useDevolverDoc() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; nota?: string }) => cxpApi.devolverDoc(vars.id, vars.nota),
    onSuccess: (_data, vars) => invalidarDocs(qc, empresaId, [vars.id]),
  });
}

export function useValidarEscalado() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; motivo: string; respaldo?: string }) =>
      cxpApi.validarEscalado(vars.id, vars.motivo, vars.respaldo),
    onSuccess: (_data, vars) => invalidarDocs(qc, empresaId, [vars.id]),
  });
}

// ---------------------------------------------------------------------------
// Cuentas IBAN de proveedores (carga masiva)
// ---------------------------------------------------------------------------

/** Los proveedores a los que todavía no se les puede transferir. */
export function useProveedoresSinIBAN() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.sinIBAN(empresaId),
    queryFn: () => cxpApi.proveedoresSinIBAN(),
    staleTime: 30_000,
  });
}

/** Previsualizar: dice qué va a pasar con cada fila SIN escribir nada. */
export function usePrevisualizarIBAN() {
  return useMutation({ mutationFn: (filas: FilaIBAN[]) => cxpApi.previsualizarIBAN(filas) });
}

/**
 * Cargar las cuentas. Invalida la lista de faltantes Y los proveedores: el IBAN se muestra en
 * la ficha, así que dejarla con el dato viejo haría dudar de si la carga funcionó.
 */
export function useCargarIBAN() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (filas: FilaIBAN[]) => cxpApi.cargarIBAN(filas),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.sinIBAN(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.proveedores(empresaId) });
    },
  });
}

// ---------------------------------------------------------------------------
// Umbrales de la validación por riesgo
// ---------------------------------------------------------------------------

export function useParametrosValidacion() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.parametrosValidacion(empresaId),
    queryFn: () => cxpApi.parametrosValidacion(),
    staleTime: 60_000,
  });
}

/**
 * Guardar un umbral NO recalcula las facturas ya revisadas: la regla se aplica de aquí en
 * adelante. Por eso solo se invalida el propio cuadro de parámetros y no los listados.
 */
export function useGuardarParametroValidacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { clave: string; valor: string }) =>
      cxpApi.guardarParametroValidacion(vars.clave, vars.valor),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: queryKeys.cxp.parametrosValidacion(empresaId) }),
  });
}

// ---------------------------------------------------------------------------
// Facturas «de Contabilidad» (no requieren validación de área)
// ---------------------------------------------------------------------------

export function useMarcasContabilidad() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.marcasContabilidad(empresaId),
    queryFn: () => cxpApi.marcasContabilidad(),
    staleTime: 60_000,
  });
}

/** Marca UNA factura (tres estados: true / false / null = heredar). */
export function useMarcarDocContabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; valor: boolean | null; motivo?: string }) =>
      cxpApi.marcarDocContabilidad(vars.id, vars.valor, vars.motivo),
    onSuccess: (_data, vars) => invalidarDocs(qc, empresaId, [vars.id]),
  });
}

export function useAprobarContabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.aprobarContabilidad(id),
    onSuccess: (_data, id) => invalidarDocumento(qc, empresaId, id),
  });
}

/**
 * Marcar un proveedor o un rubro cambia la marca EFECTIVA de todas sus facturas abiertas, así que
 * hay que invalidar los listados y los detalles, no solo el cuadro de marcas. Si solo se
 * invalidara el cuadro, la Bandeja seguiría mostrando el estado viejo.
 */
function invalidarMarcas(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.marcasContabilidad(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.documentosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.bandeja(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.proveedoresRaiz(empresaId) });
  // Los detalles abiertos: la clave `documento` no cuelga de `documentos`, así que no la alcanza
  // la invalidación de arriba.
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "documento"] });
}

export function useMarcarProveedorContabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; valor: boolean }) =>
      cxpApi.marcarProveedorContabilidad(vars.id, vars.valor),
    onSuccess: () => invalidarMarcas(qc, empresaId),
  });
}

export function useMarcarConceptoContabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; valor: boolean }) =>
      cxpApi.marcarConceptoContabilidad(vars.id, vars.valor),
    onSuccess: () => invalidarMarcas(qc, empresaId),
  });
}

export function useMarcarClasificacionContabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; valor: boolean }) =>
      cxpApi.marcarClasificacionContabilidad(vars.id, vars.valor),
    onSuccess: () => invalidarMarcas(qc, empresaId),
  });
}

// ---------------------------------------------------------------------------
// Anticipos (netting)
// ---------------------------------------------------------------------------

export function useAnticiposDisponibles(proveedorId: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "anticipos-disponibles", proveedorId ?? ""],
    queryFn: () => cxpApi.anticiposDisponibles(proveedorId!),
    enabled: !!proveedorId,
  });
}

export function useAnticiposEmpresa() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "anticipos-empresa"],
    queryFn: () => cxpApi.anticiposEmpresa(),
    staleTime: 30_000,
  });
}

export function useAplicacionesDocumento(id: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "aplicaciones", id ?? ""],
    queryFn: () => cxpApi.aplicacionesDocumento(id!),
    enabled: !!id,
  });
}

function invalidarAnticipos(qc: QueryClient, empresaId: string, facturaId: string) {
  invalidarDocs(qc, empresaId);
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.documento(empresaId, facturaId) });
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "aplicaciones", facturaId] });
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "anticipos-disponibles"] });
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "anticipos-empresa"] });
}

export function useAplicarAnticipo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; anticipoId: string; monto: string }) =>
      cxpApi.aplicarAnticipo(vars.id, vars.anticipoId, vars.monto),
    onSuccess: (_d, vars) => invalidarAnticipos(qc, empresaId, vars.id),
  });
}

export function useAplicarAnticiposLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; aplicaciones: { anticipo_id: string; monto: string }[] }) =>
      cxpApi.aplicarAnticiposLote(vars.id, vars.aplicaciones),
    onSuccess: (_d, vars) => invalidarAnticipos(qc, empresaId, vars.id),
  });
}

export function useReversarAnticipo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; aplicacionId: string }) => cxpApi.reversarAnticipo(vars.id, vars.aplicacionId),
    onSuccess: (_d, vars) => invalidarAnticipos(qc, empresaId, vars.id),
  });
}

// ---------------------------------------------------------------------------
// Caja chica (fondo fijo)
// ---------------------------------------------------------------------------

function invalidarCajas(qc: QueryClient, empresaId: string) {
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "cajas"] });
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "vales"] });
}

export function useFondosCaja() {
  const empresaId = useEmpresaId();
  return useQuery({ queryKey: ["cxp", empresaId, "cajas"], queryFn: () => cxpApi.fondosCaja() });
}

export function useValesCaja(fondoId: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "vales", fondoId ?? ""],
    queryFn: () => cxpApi.valesCaja(fondoId!),
    enabled: !!fondoId,
  });
}

export function useCrearFondo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: FondoInput) => cxpApi.crearFondo(input),
    onSuccess: () => invalidarCajas(qc, empresaId),
  });
}

export function useActualizarFondo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; input: FondoInput }) => cxpApi.actualizarFondo(vars.id, vars.input),
    onSuccess: () => invalidarCajas(qc, empresaId),
  });
}

export function useDesactivarFondo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.desactivarFondo(id),
    onSuccess: () => invalidarCajas(qc, empresaId),
  });
}

export function useCrearVale() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { fondoId: string; input: ValeInput }) => cxpApi.crearVale(vars.fondoId, vars.input),
    onSuccess: () => invalidarCajas(qc, empresaId),
  });
}

export function useAnularVale() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { fondoId: string; valeId: string }) => cxpApi.anularVale(vars.fondoId, vars.valeId),
    onSuccess: () => invalidarCajas(qc, empresaId),
  });
}

export function useGenerarReposicion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (fondoId: string) => cxpApi.generarReposicion(fondoId),
    onSuccess: () => {
      invalidarCajas(qc, empresaId);
      invalidarDocs(qc, empresaId); // la reposición entra a la Bandeja como documento nuevo
    },
  });
}

// ---------------------------------------------------------------------------
// Validadores de departamento
// ---------------------------------------------------------------------------

export function useValidadores(departamentoId: string | undefined) {
  // La empresa va en la clave aunque el departamento ya sea único: sin ella, cambiar de empresa
  // dejaba en pantalla los validadores de la anterior hasta que la caché caducara.
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "validadores", departamentoId ?? ""],
    queryFn: () => cxpApi.validadores(departamentoId!),
    enabled: !!departamentoId,
  });
}

export function useUsuariosEmpresa(enabled = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "usuarios"],
    queryFn: () => cxpApi.usuariosEmpresa(),
    enabled,
    staleTime: 60_000,
  });
}

export function useAsignarValidador() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (vars: { departamentoId: string; usuarioId: string; rol: "TITULAR" | "SUPLENTE" }) =>
      cxpApi.asignarValidador(vars.departamentoId, vars.usuarioId, vars.rol),
    onSuccess: (_d, vars) =>
      void qc.invalidateQueries({
        queryKey: ["cxp", empresaId, "validadores", vars.departamentoId],
      }),
  });
}

export function useQuitarValidador() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: (vars: { departamentoId: string; usuarioId: string }) =>
      cxpApi.quitarValidador(vars.departamentoId, vars.usuarioId),
    onSuccess: (_d, vars) =>
      void qc.invalidateQueries({
        queryKey: ["cxp", empresaId, "validadores", vars.departamentoId],
      }),
  });
}

// ---------------------------------------------------------------------------
// Lotes de pago (corte)
// ---------------------------------------------------------------------------

export function useLotes() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.lotes(empresaId),
    queryFn: () => cxpApi.lotes(),
    staleTime: 15_000,
  });
}

// ── La aprobación del corte (mig 0123) ──────────────────────────────────────────────────────
//
// Los cuatro invalidan la RAÍZ de CxP y no solo los lotes: aprobar o devolver cambia qué se puede
// hacer con el corte, y excluir una factura la devuelve a la Bandeja. Refrescar solo el listado
// de lotes dejaría la Bandeja mostrando una factura que ya no está en el corte.

/**
 * El calendario de pagos: qué sale y cuándo, y qué venció esperando (16-nov-2026).
 *
 * `staleTime` corto: la pantalla se mira mientras se programan pagos, así que tiene que reflejar
 * lo que acaba de cambiar sin obligar a recargar.
 */
export function useCalendarioDePagos() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.cxp.raiz(empresaId), "calendario"],
    queryFn: () => cxpApi.calendarioDePagos(),
    staleTime: 15_000,
  });
}

/** Qué sacó la gerencia de un corte. Deshabilitado sin lote, como el reporte. */
export function useExcluidasDelLote(loteId: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.cxp.lotes(empresaId), "excluidas", loteId],
    queryFn: () => cxpApi.excluidasDelLote(loteId),
    enabled: loteId !== "",
  });
}

export function useMandarLoteAAprobar() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (loteId: string) => cxpApi.mandarLoteAAprobar(loteId),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

export function useAprobarLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (loteId: string) => cxpApi.aprobarLote(loteId),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

export function useDevolverLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { loteId: string; motivo: string }) => cxpApi.devolverLote(v.loteId, v.motivo),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

export function useDescartarLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { loteId: string; motivo: string }) => cxpApi.descartarLote(v.loteId, v.motivo),
    // Invalida la raíz de CxP y no solo los lotes: las facturas del corte vuelven a «Por pagar»,
    // así que la bandeja cambia tanto como el listado de cortes.
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

/** Trabajar el borrador (7-dic-2026): los tres invalidan la raíz, porque mueven lote Y facturas. */
export function useAgregarAlLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { loteId: string; ids: string[] }) => cxpApi.agregarAlLote(v.loteId, v.ids),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

export function useQuitarDelLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { loteId: string; documentoId: string }) =>
      cxpApi.quitarDelLote(v.loteId, v.documentoId),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

export function useCambiarFechaDeCorte() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { loteId: string; fechaCorte: string }) =>
      cxpApi.cambiarFechaDeCorte(v.loteId, v.fechaCorte),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

export function useExcluirDelLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { loteId: string; documentoId: string; motivo: string }) =>
      cxpApi.excluirDelLote(v.loteId, v.documentoId, v.motivo),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) }),
  });
}

/**
 * «Lo que se va a pagar» de un corte, para revisarlo ANTES de subir el archivo al banco.
 *
 * Deshabilitado sin lote: con `loteId` vacío la consulta pediría /cxp/lotes//reporte, que no es
 * una ruta y vuelve como error de red en la pantalla.
 */
export function useReporteLote(loteId: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.cxp.lotes(empresaId), "reporte", loteId],
    queryFn: () => cxpApi.reporteLote(loteId),
    enabled: loteId !== "",
  });
}

/** El cronograma de pago: lo que se manda ANTES de pagar, con los bancos de donde sale el dinero. */
export function useCronograma(loteId: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.cxp.lotes(empresaId), "cronograma", loteId],
    queryFn: () => cxpApi.cronograma(loteId),
    enabled: loteId !== "",
  });
}

/**
 * Las tres decisiones que se toman al armar el cronograma: el tipo de cambio, de qué cuenta sale
 * cada pago, y qué se paga por fuera.
 *
 * Las tres invalidan SOLO el cronograma de este corte: las tres cambian la cascada, pero ninguna
 * toca la Bandeja ni el tablero, y recargarlos haría parpadear listas de cientos de filas mientras
 * alguien asigna una cuenta.
 */
export function useDecisionesDelCronograma(loteId: string) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  const clave = [...queryKeys.cxp.lotes(empresaId), "cronograma", loteId];
  const invalidar = () => void qc.invalidateQueries({ queryKey: clave });

  const tipoCambio = useMutation({
    mutationFn: (v: string) => cxpApi.guardarTCCronograma(loteId, v),
    onSuccess: invalidar,
  });
  const cuenta = useMutation({
    mutationFn: (v: { proveedorId: string; cuentaId: string }) =>
      cxpApi.asignarCuentaDePago(loteId, v.proveedorId, v.cuentaId),
    onSuccess: invalidar,
  });
  const porFuera = useMutation({
    mutationFn: (v: { proveedorId: string; porFuera: boolean }) =>
      cxpApi.marcarPorFuera(loteId, v.proveedorId, v.porFuera),
    onSuccess: invalidar,
  });
  return { tipoCambio, cuenta, porFuera };
}

/** El papel de respaldo del corte: el cuadro por moneda y las firmas de quién hizo cada paso. */
export function useAvisoDeCorte(loteId: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.cxp.lotes(empresaId), "aviso", loteId],
    queryFn: () => cxpApi.avisoDeCorte(loteId),
    enabled: loteId !== "",
  });
}

/**
 * Corrige el concepto o la glosa de un proveedor en el corte.
 *
 * Invalida el aviso y no toda la rama de cortes: lo único que cambió es el texto de una fila de
 * este papel, y recargar la Bandeja entera por eso haría parpadear una lista de cien facturas
 * mientras alguien corrige una palabra.
 */
export function useGuardarTextoAviso(loteId: string) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { proveedorId: string; concepto?: string; documentos?: string }) =>
      cxpApi.guardarTextoAviso(loteId, vars.proveedorId, {
        concepto: vars.concepto,
        documentos: vars.documentos,
      }),
    onSuccess: () =>
      void qc.invalidateQueries({
        queryKey: [...queryKeys.cxp.lotes(empresaId), "aviso", loteId],
      }),
  });
}

/** El catálogo de gasto con la nomenclatura de pago de cada rubro. */
export function useNomenclaturas() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "nomenclaturas"],
    queryFn: () => cxpApi.nomenclaturas(),
  });
}

/**
 * Asigna o quita el código de un rubro.
 *
 * Invalida también los DOCUMENTOS: el código viaja en la descripción del pago, así que cambiarlo
 * cambia lo que va a salir en la próxima macro. Dejar la lista vieja haría creer que el cambio no
 * se aplicó justo donde importa.
 */
export function useAsignarNomenclatura() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { nivel: NivelCatalogo; id: string; codigo: string }) =>
      cxpApi.asignarNomenclatura(vars.nivel, vars.id, vars.codigo),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "nomenclaturas"] });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.documentosRaiz(empresaId) });
    },
  });
}

export function useCrearLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { fechaCorte: string; ids: string[]; modo?: ModoPago }) =>
      cxpApi.crearLote(vars.fechaCorte, vars.ids, vars.modo),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.lotes(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.documentosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.dashboardRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.bandeja(empresaId) });
    },
  });
}

// ---------------------------------------------------------------------------
// Comprobante de pago
// ---------------------------------------------------------------------------

export function useAdjuntarComprobante() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    // `tipo` opcional: sin él va el COMPROBANTE del banco, que es lo que esta llamada significó
    // siempre. Con «FACTURA» adjunta el documento del proveedor (mig 0103).
    mutationFn: (vars: { id: string; archivo: File; tipo?: TipoAdjunto }) =>
      cxpApi.adjuntarComprobante(vars.id, vars.archivo, vars.tipo),
    onSuccess: (_d, vars) => invalidarDocumento(qc, empresaId, vars.id),
  });
}

/**
 * Envía (o REENVÍA: es la misma llamada) el comprobante al proveedor.
 *
 * Invalida con `onSettled` y no con `onSuccess` a propósito: cuando el servidor de correo falla,
 * el usuario recibe un 422 **y** queda una fila `ERROR` en la bitácora. Invalidando solo en el
 * éxito, esa fila —que es justo la que hay que leer— no aparecía hasta recargar la pantalla.
 */
export function useEnviarComprobante() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    // `destino` opcional: vacío va al correo de la ficha. Con valor, el servidor manda ahí y —si
    // la ficha estaba sin correo— lo guarda para la próxima.
    mutationFn: (v: { id: string; destino?: string }) => cxpApi.enviarComprobante(v.id, v.destino),
    onSettled: (_d, _e, v) => invalidarDocumento(qc, empresaId, v.id),
  });
}

/**
 * La bitácora de envíos de un documento: a quién se mandó, con copia a quién, cuándo y si salió.
 *
 * Su clave cuelga del prefijo del documento, así que adjuntar, reemplazar o enviar ya la refrescan
 * sin acordarse de nada. Lista vacía = nunca se intentó (los envíos anteriores a la migración 0084
 * no se rellenaron: decir a qué dirección se mandaron sería inventarlo).
 */
export function useEnviosComprobante(id: string | undefined, habilitado = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.enviosComprobante(empresaId, id ?? ""),
    queryFn: () => cxpApi.enviosComprobante(id!),
    enabled: !!id && habilitado,
  });
}

// ---------------------------------------------------------------------------
// Importador de facturación (Excel)
// ---------------------------------------------------------------------------

/** Sube el Excel y trae el preview (sin crear nada). */
export function usePrevisualizarImportacion() {
  return useMutation({
    mutationFn: (archivo: File) => cxpApi.previsualizarImportacion(archivo),
  });
}

/**
 * Confirma la importación; invalida documentos, proveedores (pudo crear ambos), la Bandeja
 * y el tablero. El tablero va EXPLÍCITO: antes llegaba de rebote por invalidarProveedores,
 * así que un cambio ahí lo habría dejado sin refrescar sin que nada lo delatara.
 */
export function useConfirmarImportacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (archivo: File) => cxpApi.confirmarImportacion(archivo),
    onSuccess: () => {
      invalidarDocs(qc, empresaId);
      invalidarProveedores(qc, empresaId);
    },
  });
}

// ---------------------------------------------------------------------------
// Conciliación por huella (Bancos↔CxP)
// ---------------------------------------------------------------------------

export function useConciliarMatch() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { descripcion: string; monto?: string; fecha?: string }) =>
      cxpApi.conciliarMatch(vars.descripcion, vars.monto, vars.fecha),
    onSuccess: (res) => {
      if (!res.conciliado) return;
      // Último paso del seguimiento (pagado → conciliado): antes era la única transición
      // que NO refrescaba el tablero ni la Bandeja, y quedaban con datos viejos.
      if (res.documento) {
        invalidarDocumento(qc, empresaId, res.documento.id);
        return;
      }
      invalidarDocs(qc, empresaId);
    },
  });
}

// ---------------------------------------------------------------------------
// Clasificación de gasto (individual y en lote)
// ---------------------------------------------------------------------------

export function useClasificarDocumento() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; conceptoId: string; clasificacionId: string; subclasificacionId?: string }) =>
      cxpApi.clasificar(vars.id, vars.conceptoId, vars.clasificacionId, vars.subclasificacionId ?? ""),
    onSuccess: (_data, vars) => invalidarDocumento(qc, empresaId, vars.id),
  });
}

export function useClasificarMasivo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: {
      ids: string[];
      conceptoId: string;
      clasificacionId: string;
      subclasificacionId?: string;
    }) => cxpApi.clasificarMasivo(vars.ids, vars.conceptoId, vars.clasificacionId, vars.subclasificacionId ?? ""),
    onSuccess: (_data, vars) => invalidarDocs(qc, empresaId, vars.ids),
  });
}

/** Subclasificaciones (3er nivel) de una clasificación. */
export function useSubclasificaciones(clasificacionId: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.subclasificaciones(empresaId, clasificacionId ?? ""),
    queryFn: () => cxpApi.subclasificaciones(clasificacionId),
    enabled: !!clasificacionId,
    staleTime: 60_000,
  });
}

export function useCrearSubclasificacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { clasificacionId: string; nombre: string }) =>
      cxpApi.crearSubclasificacion(vars.clasificacionId, vars.nombre),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.subclasificacionesRaiz(empresaId) });
    },
  });
}

// ---------------------------------------------------------------------------
// Catálogo de gasto — la puerta de Contabilidad (cxp.catalogo)
// ---------------------------------------------------------------------------
//
// Las claves que se invalidan son las de BANCOS a propósito: el catálogo es uno y lo leen los dos
// módulos (el clasificador de gasto de CxP lee `bancos.conceptos`/`clasificaciones` con ámbito
// «cxp»). Invalidar una clave de CxP dejaría el selector mostrando el catálogo viejo justo después
// de abrir el rubro, que es cuando se lo va a usar.

function invalidarCatalogoGasto(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.conceptosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.bancos.clasificacionesRaiz(empresaId) });
}

export function useCrearConceptoGasto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (nombre: string) => cxpApi.crearConceptoGasto(nombre),
    onSuccess: () => invalidarCatalogoGasto(qc, empresaId),
  });
}

export function useRenombrarConceptoGasto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; nombre: string }) => cxpApi.renombrarConceptoGasto(vars.id, vars.nombre),
    onSuccess: () => invalidarCatalogoGasto(qc, empresaId),
  });
}

export function useCrearClasificacionGasto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { conceptoId: string; nombre: string }) =>
      cxpApi.crearClasificacionGasto(vars.conceptoId, vars.nombre),
    onSuccess: () => invalidarCatalogoGasto(qc, empresaId),
  });
}

export function useRenombrarClasificacionGasto() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; nombre: string }) =>
      cxpApi.renombrarClasificacionGasto(vars.id, vars.nombre),
    onSuccess: () => invalidarCatalogoGasto(qc, empresaId),
  });
}

export function usePrioridadMasiva() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    // `prioridad` es un CÓDIGO del catálogo (mig 0121), no una lista cerrada: enumerarla acá
    // volvería a necesitar un despliegue para agregar una prioridad nueva.
    mutationFn: (vars: { ids: string[]; prioridad: string }) =>
      cxpApi.prioridadMasiva(vars.ids, vars.prioridad),
    // Las prioridades urgentes salen en el tablero (compromiso ineludible del corte): refrescarlo.
    onSuccess: (_data, vars) => invalidarDocs(qc, empresaId, vars.ids),
  });
}

/**
 * El catálogo de prioridades de la empresa (mig 0121).
 *
 * Lo usa la Bandeja para dibujar las insignias y el selector, así que va con `cxp.ver` y no con el
 * permiso de configurarlo. Cinco minutos de frescura como el resto de los catálogos: cambiarlo
 * invalida la clave en el acto, y las prioridades de una empresa no cambian solas.
 */
export function usePrioridades(soloActivas = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.cxp.raiz(empresaId), "prioridades", soloActivas],
    queryFn: () => cxpApi.prioridades(soloActivas),
    staleTime: 5 * 60_000,
  });
}

function invalidarPrioridades(qc: QueryClient, empresaId: string) {
  void qc.invalidateQueries({ queryKey: [...queryKeys.cxp.raiz(empresaId), "prioridades"] });
  // El tablero cuenta las urgentes, y la Bandeja las ordena: las dos cambian si se toca el
  // catálogo, aunque no se haya movido ninguna factura.
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.raiz(empresaId) });
}

export function useCrearPrioridad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: PrioridadInput) => cxpApi.crearPrioridad(input),
    onSuccess: () => invalidarPrioridades(qc, empresaId),
  });
}

export function useActualizarPrioridad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; input: PrioridadInput }) =>
      cxpApi.actualizarPrioridad(vars.id, vars.input),
    onSuccess: () => invalidarPrioridades(qc, empresaId),
  });
}

export function useEliminarPrioridad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.eliminarPrioridad(id),
    onSuccess: () => invalidarPrioridades(qc, empresaId),
  });
}

/** Categorías frecuentes de un proveedor (para el clasificador). */
export function useGastosProveedor(proveedorId: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "gastos-proveedor", proveedorId ?? ""] as const,
    queryFn: () => cxpApi.gastosProveedor(proveedorId!),
    enabled: !!proveedorId,
    staleTime: 30_000,
  });
}

export function useTipoMasivo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { ids: string[]; tipo: TipoFactura }) => cxpApi.tipoMasivo(vars.ids, vars.tipo),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.documentosRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.dashboardRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.bandeja(empresaId) });
    },
  });
}

// ---------------------------------------------------------------------------
// Trazabilidad y dashboard ejecutivo
// ---------------------------------------------------------------------------

export function useHistorialDocumento(id: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.historial(empresaId, id ?? ""),
    queryFn: () => cxpApi.historial(id!),
    enabled: !!id,
  });
}

/**
 * Tablero de CxP del período indicado (el del selector global de la barra). El período va
 * en la clave: cambiarlo dispara el refetch, que antes no ocurría nunca.
 *
 * Frescura: se marca viejo a los 15 s y se refresca al volver a la pestaña, porque el
 * proceso lo mueven varias personas a la vez y el tablero decide pagos.
 */
export function useDashboardCxp(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.dashboard(empresaId, periodo),
    queryFn: () => cxpApi.dashboard(periodo),
    staleTime: 15_000,
    refetchOnWindowFocus: true,
    placeholderData: (prev) => prev,
  });
}

/** Resumen por fase de la Bandeja (pestañas con conteo + monto). */
export function useBandeja() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.bandeja(empresaId),
    queryFn: () => cxpApi.bandeja(),
    staleTime: 10_000,
  });
}

/** Todas las subclasificaciones de la empresa (para armar rutas completas del gasto). */
export function useSubclasificacionesTodas() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.subclasificaciones(empresaId, "todas"),
    queryFn: () => cxpApi.subclasificaciones(),
    staleTime: 60_000,
  });
}

function invalidarProveedores(qc: QueryClient, empresaId: string): void {
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.proveedoresRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.proveedoresTodos(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.dashboardRaiz(empresaId) });
}

function invalidarDocumento(qc: QueryClient, empresaId: string, id: string): void {
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.documentosRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.documento(empresaId, id) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.historial(empresaId, id) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.dashboardRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.bandeja(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.lotes(empresaId) });
}

// ---------------------------------------------------------------------------
// Recepción de facturas por buzón de correo (migración 0081)
// ---------------------------------------------------------------------------

/** La bandeja de lo que llegó por correo, con su resumen y la cola de errores. */
export function useRecepciones(filtros: FiltrosRecepcion = {}) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.recepciones(empresaId, filtros),
    queryFn: () => cxpApi.recepciones(filtros),
    placeholderData: (prev) => prev,
  });
}

/**
 * Reprocesa una recepción parqueada.
 *
 * Invalida la bandeja de recepción Y los documentos: un reintento exitoso CREA una factura, así
 * que dejar los documentos sin refrescar mostraría una recepción «procesada» cuya factura no
 * aparece en la Bandeja hasta recargar.
 */
export function useReintentarRecepcion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.reintentarRecepcion(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.recepcionesRaiz(empresaId) });
      invalidarDocs(qc, empresaId);
      invalidarProveedores(qc, empresaId);
    },
  });
}

/** Los buzones de la empresa. Nunca trae el token: solo su latido y sus contadores. */
export function useFuentes() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.fuentes(empresaId),
    queryFn: () => cxpApi.fuentes(),
  });
}

/** Da de alta un buzón. La respuesta trae el token en claro UNA sola vez. */
export function useCrearFuente() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { nombre: string; correo: string }) =>
      cxpApi.crearFuente(vars.nombre, vars.correo),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.fuentes(empresaId) }),
  });
}

export function useRotarTokenFuente() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.rotarTokenFuente(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.fuentes(empresaId) }),
  });
}

export function useCambiarEstadoFuente() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; activo: boolean }) =>
      cxpApi.cambiarEstadoFuente(vars.id, vars.activo),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxp.fuentes(empresaId) }),
  });
}

// ---------------------------------------------------------------------------
// Responsabilidades mensuales (mig 0082)
// ---------------------------------------------------------------------------
//
// Todo lo demás del módulo consulta LO QUE LLEGÓ; esto consulta LO QUE SE ESPERA.
//
// Una nota de invalidación que importa: cerrar o reabrir un mes cambia TRES vistas a la vez —el
// listado del mes, el resumen del encabezado y «mis responsabilidades»—, así que se invalidan las
// tres claves raíz. Refrescar solo la lista dejaría el encabezado diciendo «3 vencidas» debajo de
// una tabla donde ya no hay ninguna, y ese desajuste es lo que hace que nadie le crea al tablero.

/** Invalidación compartida por todo lo que toca un mes. */
function invalidarResponsabilidades(qc: QueryClient, empresaId: string) {
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.responsabilidadesRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.mesResponsabilidadesRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.misResponsabilidadesRaiz(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.planDelMesRaiz(empresaId) });
  // La cuarta vista del mismo hecho: cerrar o reabrir ESCRIBE una línea de bitácora, así que un
  // panel abierto con la historia vieja mostraría una corrección que ya no es la última.
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.bitacoraPeriodoRaiz(empresaId) });
}

/** Los acuerdos declarados. El servidor recorta según lo que la persona pueda ver. */
export function useResponsabilidades(filtros: FiltrosResponsabilidades = {}) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.responsabilidades(empresaId, filtros),
    queryFn: () => cxpApi.responsabilidades(filtros),
    placeholderData: (prev) => prev,
  });
}

export function useResponsabilidad(id: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.responsabilidad(empresaId, id ?? ""),
    queryFn: () => cxpApi.responsabilidad(id!),
    enabled: !!id,
  });
}

/** La pantalla «El mes»: resumen, filas con semáforo y lo que nadie abrió. */
export function useMesDeResponsabilidades(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.mesResponsabilidades(empresaId, periodo),
    queryFn: () => cxpApi.mesDeResponsabilidades(periodo),
    placeholderData: (prev) => prev,
  });
}

/** La lista corta de cada quien. No pide permiso: lo que te asignaron, lo ves. */
export function useMisResponsabilidades(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.misResponsabilidades(empresaId, periodo),
    queryFn: () => cxpApi.misResponsabilidades(periodo),
  });
}

/**
 * Qué va a hacer «Abrir el mes» antes de hacerlo.
 *
 * `enabled` para que el plan se pida SOLO cuando el diálogo está abierto: calcularlo de fondo en
 * cada render haría que el número que la persona confirma pudiera ser de hace diez minutos.
 */
export function usePlanDelMes(periodo: string, activo: boolean) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.planDelMes(empresaId, periodo),
    queryFn: () => cxpApi.planDelMes(periodo),
    enabled: activo && !!periodo,
    staleTime: 0,
  });
}

export function useCrearResponsabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ResponsabilidadInput) => cxpApi.crearResponsabilidad(input),
    onSuccess: () => invalidarResponsabilidades(qc, empresaId),
  });
}

export function useActualizarResponsabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; input: ResponsabilidadInput }) =>
      cxpApi.actualizarResponsabilidad(vars.id, vars.input),
    onSuccess: (_d, vars) => {
      invalidarResponsabilidades(qc, empresaId);
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.responsabilidad(empresaId, vars.id) });
    },
  });
}

/** Suspender saca la responsabilidad del calendario: por eso el motivo es obligatorio. */
export function useCambiarEstadoResponsabilidad() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; estado: EstadoResponsabilidad; motivo: string }) =>
      cxpApi.cambiarEstadoResponsabilidad(vars.id, vars.estado, vars.motivo),
    onSuccess: () => invalidarResponsabilidades(qc, empresaId),
  });
}

/** `esperadas` es el total que la persona vio: si el plan cambió, el servidor se detiene. */
export function useAbrirMes() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { periodo: string; esperadas: number }) =>
      cxpApi.abrirMes(vars.periodo, vars.esperadas),
    onSuccess: () => invalidarResponsabilidades(qc, empresaId),
  });
}

export function useCerrarPeriodo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; cierre: CierrePeriodo }) =>
      cxpApi.cerrarPeriodo(vars.id, vars.cierre),
    onSuccess: () => invalidarResponsabilidades(qc, empresaId),
  });
}

/**
 * La historia de un mes: cada cierre y cada reapertura, con su motivo, quién y cuándo.
 *
 * `enabled` por el id: solo se pide cuando el panel está abierto. Pedirla con cada fila del mes
 * sería una consulta por fila para algo que casi nunca se mira.
 */
export function useBitacoraDelPeriodo(id: string | null) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.bitacoraPeriodo(empresaId, id ?? ""),
    queryFn: () => cxpApi.bitacoraDelPeriodo(id!),
    enabled: !!id,
  });
}

// ── El calendario de días hábiles (mig 0143) ──────────────────────────────────────────────────

/** Los feriados y hasta qué año llega el calendario. Verlos no pide permiso. */
export function useFeriados() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.feriados(empresaId),
    queryFn: () => cxpApi.feriados(),
  });
}

/**
 * Agregar o quitar un feriado invalida TAMBIÉN el plan del mes: la previsualización calcula las
 * fechas corridas con el calendario, así que un feriado nuevo cambia lo que ese plan promete. Lo
 * que no cambia es ningún mes ya abierto —su fecha quedó escrita— y eso es a propósito.
 */
function invalidarCalendario(qc: QueryClient, empresaId: string) {
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.feriados(empresaId) });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.planDelMesRaiz(empresaId) });
}

export function useCrearFeriado() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: FeriadoInput) => cxpApi.crearFeriado(input),
    onSuccess: () => invalidarCalendario(qc, empresaId),
  });
}

export function useEliminarFeriado() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => cxpApi.eliminarFeriado(id),
    onSuccess: () => invalidarCalendario(qc, empresaId),
  });
}

export function useReabrirPeriodo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (vars: { id: string; motivo: string }) => cxpApi.reabrirPeriodo(vars.id, vars.motivo),
    onSuccess: () => invalidarResponsabilidades(qc, empresaId),
  });
}

/**
 * El visor: la factura interpretada desde el XML de la recepción.
 *
 * `enabled` para que solo se pida cuando el visor está abierto, y `staleTime` infinito porque el
 * XML guardado NO CAMBIA NUNCA: volver a pedirlo sería gasto puro.
 */
export function useComprobanteRecepcion(id: string | null) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.comprobanteRecepcion(empresaId, id ?? ""),
    queryFn: () => cxpApi.comprobanteRecepcion(id!),
    enabled: !!id,
    staleTime: Infinity,
  });
}

// ── Lo que baja el neto: notas de crédito y pagos parciales (migs 0105-0106) ───────────────

/**
 * Invalida todo lo que cambia cuando el neto de una factura se mueve.
 *
 * Son más claves de las que parece: el neto aparece en el detalle, en TODO listado de la Bandeja,
 * en el saldo y —si la factura entró a un corte— en el total del lote. Dejar una afuera hace que
 * dos pantallas muestren cifras distintas para la misma factura, que es peor que no mostrar nada.
 */
function invalidarNeto(qc: QueryClient, empresaId: string, facturaId: string) {
  invalidarDocs(qc, empresaId);
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.documento(empresaId, facturaId) });
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "saldo", facturaId] });
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "notas-factura", facturaId] });
  void qc.invalidateQueries({ queryKey: ["cxp", empresaId, "notas-disponibles"] });
  void qc.invalidateQueries({ queryKey: queryKeys.cxp.arqueo(empresaId) });
}

export function useSaldoDeFactura(facturaId: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "saldo", facturaId ?? ""],
    queryFn: () => cxpApi.saldoDeFactura(facturaId!),
    enabled: !!facturaId,
  });
}

export function useNotasDeCreditoDisponibles(proveedorId: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "notas-disponibles", proveedorId ?? ""],
    queryFn: () => cxpApi.notasDeCredito(proveedorId!),
    enabled: !!proveedorId,
  });
}

export function useNotasDeFactura(facturaId: string | undefined) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: ["cxp", empresaId, "notas-factura", facturaId ?? ""],
    queryFn: () => cxpApi.notasDeFactura(facturaId!),
    enabled: !!facturaId,
  });
}

export function useAplicarNotaCredito() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; notaId: string; monto: string }) =>
      cxpApi.aplicarNotaCredito(v.id, v.notaId, v.monto),
    onSuccess: (_d, v) => invalidarNeto(qc, empresaId, v.id),
  });
}

export function useReversarNotaCredito() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; aplicacionId: string }) => cxpApi.reversarNotaCredito(v.aplicacionId),
    onSuccess: (_d, v) => invalidarNeto(qc, empresaId, v.id),
  });
}

export function useRegistrarPagoParcial() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; movimientoId: string; monto: string; motivo: string }) =>
      cxpApi.registrarPagoParcial(v.id, v.movimientoId, v.monto, v.motivo),
    onSuccess: (_d, v) => invalidarNeto(qc, empresaId, v.id),
  });
}

export function useCobrarSaldo() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; motivo: string }) => cxpApi.cobrarSaldo(v.id, v.motivo),
    onSuccess: (_d, v) => invalidarNeto(qc, empresaId, v.id),
  });
}

// ---------------------------------------------------------------------------
// Los recordatorios por correo (mig 0144)
// ---------------------------------------------------------------------------

export function useRecordatorios() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.recordatorios(empresaId),
    queryFn: () => cxpApi.recordatorios(),
  });
}

export function useEncenderRecordatorios() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (encendido: boolean) => cxpApi.encenderRecordatorios(encendido),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKeys.cxp.recordatorios(empresaId) }),
  });
}

/**
 * Correr los avisos a mano invalida el historial: lo que acaba de salir tiene que aparecer en la
 * tabla, que es la única prueba de que el correo se mandó de verdad.
 */
export function useCorrerRecordatorios() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => cxpApi.correrRecordatorios(),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKeys.cxp.recordatorios(empresaId) }),
  });
}

// ---------------------------------------------------------------------------
// La apertura automática del mes (mig 0145)
// ---------------------------------------------------------------------------

export function useAperturaAutomatica() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxp.aperturaAutomatica(empresaId),
    queryFn: () => cxpApi.aperturaAutomatica(),
  });
}

export function useEncenderApertura() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (encendido: boolean) => cxpApi.encenderApertura(encendido),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: queryKeys.cxp.aperturaAutomatica(empresaId) }),
  });
}

/**
 * Abrir el mes a mano invalida TAMBIÉN la vista del mes y el plan: las filas que acaban de
 * nacer tienen que aparecer sin que nadie recargue, o parecería que no pasó nada.
 */
export function useCorrerApertura() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => cxpApi.correrApertura(),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.aperturaAutomatica(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.mesResponsabilidadesRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.misResponsabilidadesRaiz(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxp.planDelMesRaiz(empresaId) });
    },
  });
}
