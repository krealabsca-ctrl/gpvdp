/**
 * Estado de servidor de CxC. Toda clave lleva la empresa activa: cambiar de empresa no
 * puede mostrar la cartera de otra.
 */

import { usePeriodoActivo } from "@/app/PeriodoProvider";
import { finDeMes } from "@/lib/format";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  arreglosApi,
  asociacionesApi,
  cobrosApi,
  colaApi,
  configCxcApi,
  cxcApi,
  notasApi,
  planillasApi,
  preventivoApi,
  suspensionApi,
  type NuevoArreglo,
  type NuevaNota,
  type PlanillaDetalle,
  type CambioTramo,
  type FiltrosCartera,
  type FiltrosVendedores,
  type FiltrosCobros,
  type FiltrosCola,
  type NuevaGestion,
  type NuevoCobro,
} from "@/api/cxc";
import { queryKeys } from "@/api/queryKeys";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";

/**
 * Los catálogos de la cartera, con el conteo de cada opción.
 *
 * `filtros` acota esos conteos a lo que se está viendo. Sin ellos, el selector contaba TODA la
 * empresa: con la cartera de una gestora a la vista ofrecía «Descuento por Asociación Solidarista
 * (4 748)» cuando ella tenía 3 (23-dic-2026). Van EN LA CLAVE porque cada combinación de filtros
 * es otra respuesta, no la misma con más datos.
 */
export function useCatalogosCxc(filtros?: FiltrosCartera) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.catalogos(empresaId, filtros),
    queryFn: () => cxcApi.catalogos(filtros),
    // Los catálogos cambian poco y los usan todas las pantallas del módulo.
    staleTime: 5 * 60 * 1000,
  });
}

export function useCartera(filtros: FiltrosCartera) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.contratos(empresaId, filtros),
    queryFn: () => cxcApi.contratos(filtros),
    placeholderData: (prev) => prev, // filtrar y paginar sin parpadeo
  });
}

export function useContrato(numero: string, soloAbiertos = false) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.contrato(empresaId, numero, soloAbiertos),
    queryFn: () => cxcApi.contrato(numero, soloAbiertos),
    enabled: numero !== "",
  });
}

/** El plan del generador: cuántos cargos crearía. `desde` vacío = no se consulta. */
export function usePlanCargos(desde: string, hasta: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.planCargos(empresaId, desde, hasta),
    queryFn: () => cxcApi.planCargos(desde, hasta),
    enabled: desde !== "",
    // Si el rango es inválido el servidor responde 422: no se reintenta.
    retry: false,
  });
}

export function usePrevisualizarContratos() {
  return useMutation({ mutationFn: (archivo: File) => cxcApi.previsualizarContratos(archivo) });
}

export function useConfirmarContratos() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ archivo, importacionId }: { archivo: File; importacionId: string }) =>
      cxcApi.confirmarContratos(archivo, importacionId),
    // Importar cambia la cartera Y los conteos de los catálogos (sedes y asociaciones
    // nuevas): se invalida el módulo completo.
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

/**
 * Corregir un contrato apartado.
 *
 * Invalida el módulo completo porque el arreglo cambia más de lo que se ve: el contrato sale de la
 * lista «en revisión», entra a la cola de cobro y al preventivo, y el plan de cargos deja de
 * contarlo como excluido. Invalidar solo la lista de contratos dejaría esos otros números viejos.
 */
export function useCorregirContrato() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      numero,
      ...cambios
    }: {
      numero: string;
      cuota?: string;
      dia_pago?: number;
      modalidad_id?: string;
      nota?: string;
    }) => cxcApi.corregirContrato(numero, cambios),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

export function useGenerarCargos() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ desde, hasta, total }: { desde: string; hasta: string; total: number }) =>
      cxcApi.generarCargos(desde, hasta, total),
    // Los cargos son la fuente del saldo derivado: al crearlos, toda la cartera cambia.
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

// ───────────────────────── Cobros (fase 2) ─────────────────────────

/**
 * Por qué el dinero que entró no tiene dueño.
 *
 * Va aparte de la lista de cobros porque contesta otra pregunta: la lista dice QUÉ cobros
 * quedaron sueltos; esto dice POR QUÉ, y sin el porqué la bandeja no se puede trabajar.
 */
export function useDiagnosticoSinIdentificar(activo: boolean) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.sinIdentificar(empresaId),
    queryFn: () => cobrosApi.diagnosticoSinIdentificar(),
    enabled: activo,
  });
}

export function useCobros(filtros: FiltrosCobros) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.cobros(empresaId, filtros),
    queryFn: () => cobrosApi.listar(filtros),
    placeholderData: (prev) => prev,
  });
}

/**
 * Las tres mutaciones de cobros invalidan el módulo COMPLETO, no solo la lista: aplicar,
 * reversar o identificar cambia el saldo de los cargos y por lo tanto la cartera entera.
 * Invalidar de menos dejaría la pantalla mostrando una deuda que ya se pagó.
 */
function useMutacionDeCobro<TVars, TData>(fn: (v: TVars) => Promise<TData>) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

export function useRegistrarCobro() {
  return useMutacionDeCobro((cobro: NuevoCobro) => cobrosApi.registrar(cobro));
}

export function useReversarCobro() {
  return useMutacionDeCobro(({ id, motivo }: { id: string; motivo: string }) => cobrosApi.reversar(id, motivo));
}

export function useIdentificarCobro() {
  return useMutacionDeCobro(({ id, contrato }: { id: string; contrato: string }) =>
    cobrosApi.identificar(id, contrato),
  );
}

export function usePrevisualizarCobros() {
  return useMutation({ mutationFn: (archivo: File) => cobrosApi.previsualizar(archivo) });
}

export function useConfirmarCobros() {
  return useMutacionDeCobro(({ archivo, importacionId }: { archivo: File; importacionId: string }) =>
    cobrosApi.confirmar(archivo, importacionId),
  );
}

/** Panorama del canal de asociaciones en un período. Se calcula vivo en el servidor. */
export function usePanoramaAsociaciones(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.asociaciones(empresaId, periodo),
    queryFn: () => asociacionesApi.panorama(periodo),
    placeholderData: (prev) => prev,
  });
}

// ───────────── Gestión de cobro (fase 3): la cola y lo que se hizo ─────────────

export function useCola(filtros: FiltrosCola) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.cola(empresaId, filtros),
    queryFn: () => colaApi.listar(filtros),
    placeholderData: (prev) => prev, // filtrar y paginar sin parpadeo
  });
}

export function useCatalogosGestion() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.catalogosGestion(empresaId),
    queryFn: () => colaApi.catalogosGestion(),
    staleTime: 5 * 60 * 1000,
  });
}

export function useGestiones(numero: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.gestiones(empresaId, numero),
    queryFn: () => colaApi.gestiones(numero),
    enabled: numero !== "",
  });
}

/**
 * Registrar una gestión mueve la cola: el contrato sale de «sin gestionar», aparece su
 * última gestión y, si prometió, su promesa. Se invalida el módulo completo por lo mismo
 * que los cobros: invalidar de menos deja la pantalla mintiendo.
 */
export function useRegistrarGestion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (g: NuevaGestion) => colaApi.registrar(g),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

// ─────────── Configuración del módulo (parámetros, tramos, sedes, frontera) ───────────

export function useConfigCxc() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.config(empresaId),
    queryFn: () => configCxcApi.cargar(),
  });
}

/**
 * Todo cambio de configuración invalida el módulo COMPLETO: la probabilidad de un tramo y
 * el factor de una forma de pago son los dos multiplicadores del valor esperado, así que
 * cambiarlos REORDENA la cola de cobro. Dejar la cola cacheada mostraría un orden que ya
 * no corresponde a los parámetros vigentes.
 */
function useMutacionDeConfig<TVars, TData>(fn: (v: TVars) => Promise<TData>) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

export function useGuardarParametrosCxc() {
  return useMutacionDeConfig((valores: Record<string, string>) => configCxcApi.guardarParametros(valores));
}

export function useActualizarTramo() {
  return useMutacionDeConfig(({ codigo, cambio }: { codigo: string; cambio: CambioTramo }) =>
    configCxcApi.actualizarTramo(codigo, cambio),
  );
}

export function useActualizarFormaPago() {
  return useMutacionDeConfig(
    ({
      id,
      cambio,
    }: {
      id: string;
      cambio: { factor_recuperacion?: string; descuento_pct?: string; dias_arranque_esperado?: number };
    }) => configCxcApi.actualizarFormaPago(id, cambio),
  );
}

export function useCrearSede() {
  return useMutacionDeConfig(({ nombre, plaza }: { nombre: string; plaza?: string }) =>
    configCxcApi.crearSede(nombre, plaza),
  );
}

export function useActualizarSede() {
  return useMutacionDeConfig(({ id, cambio }: { id: string; cambio: { nombre?: string; activa?: boolean } }) =>
    configCxcApi.actualizarSede(id, cambio),
  );
}

export function useAsignarSedes() {
  return useMutacionDeConfig(({ usuarioId, sedeIds }: { usuarioId: string; sedeIds: string[] }) =>
    configCxcApi.asignarSedes(usuarioId, sedeIds),
  );
}

// ─────────── Planillas de asociación: conciliación contra el depósito ───────────

export function usePlanilla(asociacionId: string, periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.planilla(empresaId, asociacionId, periodo),
    queryFn: () => planillasApi.ficha(asociacionId, periodo),
    enabled: asociacionId !== "",
  });
}

/** Los candidatos salen de Bancos: se recalculan cuando cambia lo vinculado. */
export function useCandidatosDeposito(planillaId: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.candidatos(empresaId, planillaId),
    queryFn: () => planillasApi.candidatos(planillaId),
    enabled: planillaId !== "",
  });
}

/**
 * Vincular o desvincular cambia el panorama, la ficha y los candidatos. Se invalida el
 * módulo entero: el estado de la planilla lo derivan tres consultas distintas y ninguna
 * puede quedar mostrando el estado anterior.
 */
function useMutacionDePlanilla<TVars>(fn: (v: TVars) => Promise<PlanillaDetalle>) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

export function useAbrirPlanilla() {
  return useMutacionDePlanilla(
    ({ asociacionId, periodo, referencia, nota }: { asociacionId: string; periodo: string; referencia: string; nota?: string }) =>
      planillasApi.abrir(asociacionId, periodo, referencia, nota),
  );
}

export function useVincularDeposito() {
  return useMutacionDePlanilla(({ planillaId, movimientoId }: { planillaId: string; movimientoId: string }) =>
    planillasApi.vincular(planillaId, movimientoId),
  );
}

export function useDesvincularDeposito() {
  return useMutacionDePlanilla(({ planillaId, movimientoId }: { planillaId: string; movimientoId: string }) =>
    planillasApi.desvincular(planillaId, movimientoId),
  );
}

// ─────────── Notas de crédito ───────────

export function useNotasCredito(filtros: { contrato?: string; incluir_anuladas?: boolean }) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.notas(empresaId, filtros),
    queryFn: () => notasApi.listar(filtros),
  });
}

/**
 * Emitir o anular una nota cambia el SALDO de los cargos, así que mueve la cartera, la cola,
 * el valor esperado y el aging. Se invalida el módulo completo: es el mismo criterio que los
 * cobros, porque una nota es exactamente eso salvo que no entró plata.
 */
export function useEmitirNota() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (nota: NuevaNota) => notasApi.emitir(nota),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

export function useAnularNota() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, motivo }: { id: string; motivo: string }) => notasApi.anular(id, motivo),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

// ─────────── Suspensión por mora (18 meses o su equivalencia) ───────────

export function useEstadoSuspension(numero: string, activo = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.suspension(empresaId, numero),
    queryFn: () => suspensionApi.estado(numero),
    enabled: activo && numero !== "",
  });
}

/**
 * Suspender o reactivar cambia el ESTADO del contrato, y ese estado se ve en la cartera, en la
 * cola y en la ficha. Se invalida el módulo completo, igual que con los cobros y las notas.
 */
export function useSuspender() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ numero, motivo }: { numero: string; motivo: string }) =>
      suspensionApi.suspender(numero, motivo),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

export function useReactivar() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ numero, motivo }: { numero: string; motivo: string }) =>
      suspensionApi.reactivar(numero, motivo),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

// ─────────── Arreglos de pago ───────────

export function useArreglos(filtros: {
  contrato?: string;
  estado?: string;
  excepciones?: boolean;
  page?: number;
  page_size?: number;
}) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.arreglos(empresaId, filtros),
    queryFn: () => arreglosApi.listar(filtros),
  });
}

/**
 * Pactar, quebrar o anular un arreglo no cambia ningún saldo —el arreglo no toca los cargos—,
 * pero sí cambia lo que la cola muestra y lo que el gestor debe hacer hoy: un arreglo al día es
 * razón para NO llamar, y uno quebrado manda el contrato a cartera morosa. Por eso se invalida
 * el módulo, no solo la lista de arreglos.
 */
function useMutacionDeArreglo<TVars, TData>(fn: (v: TVars) => Promise<TData>) {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

export function usePactarArreglo() {
  return useMutacionDeArreglo((a: NuevoArreglo) => arreglosApi.pactar(a));
}

export function useQuebrarArreglo() {
  return useMutacionDeArreglo(({ id, motivo }: { id: string; motivo: string }) =>
    arreglosApi.quebrar(id, motivo),
  );
}

export function useAnularArreglo() {
  return useMutacionDeArreglo(({ id, motivo }: { id: string; motivo: string }) =>
    arreglosApi.anular(id, motivo),
  );
}

// ─────────── Contacto preventivo ───────────

export function usePreventivo(filtros: {
  sede_id?: string;
  motivo?: string;
  q?: string;
  page?: number;
  page_size?: number;
}) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.preventivo(empresaId, filtros),
    queryFn: () => preventivoApi.listar(filtros),
  });
}

// ---- El reparto de la cartera por persona (mig 0132) ----

/** Quiénes cobran, con cuánta cartera tiene cada uno y cuántos contratos siguen sin dueño. */
/**
 * El reporte de vendedores. A diferencia de los gestores, NO se mide por el período activo del
 * ERP: una venta se juzga por cómo paga con el tiempo, y un mes deja fuera casi todo lo que hay
 * que mirar. El rango lo decide el servidor (el año corrido) salvo que la pantalla pida otro.
 */
export function useArrastre(vendedorID: string, periodo: string, activo = true) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.arrastre(empresaId, vendedorID, periodo),
    queryFn: () => cxcApi.arrastre(vendedorID, periodo),
    enabled: Boolean(empresaId) && Boolean(vendedorID) && activo,
  });
}

/**
 * Cambiar la regla cambia CUÁNTA PLATA se le reconoce a alguien, así que invalida el arrastre
 * entero además del catálogo. Una invalidación que no invalida no falla: miente, y acá mentiría
 * sobre dinero.
 */
export function useGuardarReglaCategoria() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: ({ id, regla }: {
      id: string;
      regla: { participacion_pct: string; cuotas_reconocidas: string };
    }) => cxcApi.guardarReglaCategoria(id, regla),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.categoriasVendedor(empresaId) });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "arrastre"] });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "vendedores"] });
    },
  });
}

export function useGuardarExcepcionVendedor() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: ({ id, pct }: { id: string; pct: string }) =>
      cxcApi.guardarExcepcionVendedor(id, pct),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "arrastre"] });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "vendedores"] });
    },
  });
}

export function useCategoriasVendedor() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.categoriasVendedor(empresaId),
    queryFn: () => cxcApi.categoriasVendedor(),
    enabled: Boolean(empresaId),
  });
}

export function useIndicadoresVendedor() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.indicadoresVendedor(empresaId),
    queryFn: () => cxcApi.indicadores(),
    enabled: Boolean(empresaId),
  });
}

/**
 * TODO LO QUE TOCA UNA REGLA DE MEDICIÓN INVALIDA TRES COSAS: el catálogo de indicadores, el
 * de categorías (que cuenta cuántas metas juzgan a cada equipo) y el reporte de Vendedores,
 * que es donde se ve el efecto.
 *
 * Si solo se refrescara el catálogo, la pantalla de Vendedores seguiría pintando contra la
 * meta vieja y nadie lo notaría. Una invalidación que no invalida no falla: miente.
 */
function usarInvalidarMedicion() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return () => {
    void qc.invalidateQueries({ queryKey: queryKeys.cxc.indicadoresVendedor(empresaId) });
    void qc.invalidateQueries({ queryKey: queryKeys.cxc.categoriasVendedor(empresaId) });
    void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "vendedores"] });
  };
}

export function useCrearIndicador() {
  const invalidar = usarInvalidarMedicion();
  return useMutation({
    mutationFn: (i: {
      nombre: string;
      descripcion: string;
      magnitud: string;
      entre: string;
      direccion: string;
    }) => cxcApi.crearIndicador(i),
    onSuccess: invalidar,
  });
}

export function useActualizarIndicador() {
  const invalidar = usarInvalidarMedicion();
  return useMutation({
    mutationFn: ({
      id,
      ...i
    }: {
      id: string;
      nombre: string;
      descripcion: string;
      magnitud: string;
      entre: string;
      direccion: string;
      activo: boolean;
    }) => cxcApi.actualizarIndicador(id, i),
    onSuccess: invalidar,
  });
}

export function useBorrarIndicador() {
  const invalidar = usarInvalidarMedicion();
  return useMutation({
    mutationFn: (id: string) => cxcApi.borrarIndicador(id),
    onSuccess: invalidar,
  });
}

export function useGuardarMetaVendedor() {
  const invalidar = usarInvalidarMedicion();
  return useMutation({
    mutationFn: (m: {
      indicador_id: string;
      categoria_id: string;
      vendedor_id: string;
      valor: string;
    }) => cxcApi.guardarMetaVendedor(m),
    onSuccess: invalidar,
  });
}

/**
 * La salida de un vendedor mueve PLATA: lo que entre después de su fecha deja de comisionarle.
 * Por eso invalida también las comisiones y el arrastre, no solo el catálogo donde se marcó.
 */
export function useMarcarSalidaVendedor() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  const invalidar = usarInvalidarMedicion();
  return useMutation({
    mutationFn: ({ id, fechaSalida }: { id: string; fechaSalida: string }) =>
      cxcApi.marcarSalidaVendedor(id, fechaSalida),
    onSuccess: () => {
      invalidar();
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.catalogoVendedores(empresaId) });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "arrastre"] });
    },
  });
}

export function useReactivarVendedor() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  const invalidar = usarInvalidarMedicion();
  return useMutation({
    mutationFn: (id: string) => cxcApi.reactivarVendedor(id),
    onSuccess: () => {
      invalidar();
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.catalogoVendedores(empresaId) });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "arrastre"] });
    },
  });
}

export function useCrearCategoriaVendedor() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: ({ nombre, orden }: { nombre: string; orden: number }) =>
      cxcApi.crearCategoriaVendedor(nombre, orden),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.categoriasVendedor(empresaId) });
    },
  });
}

export function useAsignarCategoriaVendedor() {
  const qc = useQueryClient();
  const empresaId = useEmpresaId();
  return useMutation({
    mutationFn: ({ vendedorID, categoriaID }: { vendedorID: string; categoriaID: string }) =>
      cxcApi.asignarCategoriaVendedor(vendedorID, categoriaID),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.categoriasVendedor(empresaId) });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "vendedores"] });
    },
  });
}

export function useVendedores(periodo = "anual", filtros: FiltrosVendedores = {}) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.vendedores(empresaId, periodo, filtros),
    queryFn: () => cxcApi.vendedores(periodo, filtros),
  });
}

/** El mes a mes de una persona. Solo se pide cuando alguien abre su fila. */
/**
 * Lo que habría que pagar del período.
 *
 * SOLO pide cuando el panel está abierto (`activo`): detrás van 65 cálculos de arrastre, uno
 * por vendedor con movimiento, y nadie tiene la planilla a la vista todo el tiempo.
 */
/**
 * Las ventas de un tramo del panel.
 *
 * SOLO pide cuando el tramo está abierto: son cinco tramos por vendedor y nadie los abre todos.
 */
export function useVentasDelTramo(nombre: string, periodo: string, cuotas: number, activo: boolean) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.ventasDelTramo(empresaId, nombre, periodo, cuotas),
    queryFn: () => cxcApi.ventasDelTramo(nombre, periodo, cuotas),
    enabled: activo,
  });
}

/** Lo que cobra cada asociación por recaudar. */
export function useComisionesAsociaciones() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.comisionesAsociaciones(empresaId),
    queryFn: () => cxcApi.comisionesAsociaciones(),
  });
}

/**
 * Guarda lo que cobra una asociación.
 *
 * INVALIDA TAMBIÉN LAS COMISIONES Y EL REPORTE: este número entra al cálculo de lo que se le
 * paga al vendedor, así que dejar la planilla con el valor viejo sería mostrar una cifra que
 * ya no es cierta sin que nada lo avise.
 */
export function useGuardarComisionAsociacion() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, comision }: { id: string; comision: string }) =>
      cxcApi.guardarComisionAsociacion(id, comision),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.comisionesAsociaciones(empresaId) });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "vendedores"] });
    },
  });
}

export function useCatalogoVendedores() {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.catalogoVendedores(empresaId),
    queryFn: () => cxcApi.catalogoVendedores(),
  });
}

/**
 * Reparte equipo a varias personas de una pasada.
 *
 * INVALIDA TAMBIÉN las categorías y el reporte: el conteo de «personas» por equipo y la regla
 * con que se calcula la comisión cambian con esto, y una lista que no se entera miente sin
 * fallar.
 */
export function useAsignarCategoriaEnLote() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { categoriaID: string; vendedores: string[] }) =>
      cxcApi.asignarCategoriaEnLote(v.categoriaID, v.vendedores),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.catalogoVendedores(empresaId) });
      void qc.invalidateQueries({ queryKey: queryKeys.cxc.categoriasVendedor(empresaId) });
      void qc.invalidateQueries({ queryKey: ["cxc", empresaId, "vendedores"] });
    },
  });
}

export function useComisionesVendedores(periodo: string, activo: boolean) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.comisionesVendedores(empresaId, periodo),
    queryFn: () => cxcApi.comisionesVendedores(periodo),
    enabled: activo,
  });
}

export function useHistorialVendedor(nombre: string, periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: queryKeys.cxc.vendedorHistorial(empresaId, nombre, periodo),
    queryFn: () => cxcApi.historialVendedor(nombre, periodo),
    enabled: nombre !== "",
  });
}

export function useGestores() {
  const empresaId = useEmpresaId();
  const { periodo } = usePeriodoActivo();
  // El rango sale del período activo acá adentro, no en cada pantalla: así el recuperado siempre
  // se mide sobre el mismo mes que el resto del ERP está mostrando.
  const desde = `${periodo}-01`;
  return useQuery({
    queryKey: queryKeys.cxc.gestores(empresaId, periodo),
    queryFn: () => cxcApi.gestores(desde, finDeMes(periodo)),
    staleTime: 60 * 1000,
  });
}

/**
 * Reparte cartera. Invalida el módulo entero porque un contrato que cambia de dueño también
 * cambia «mi cartera», la cola y los conteos de cada gestor: dejar alguno viejo sería mostrarle
 * a alguien una cartera que ya no es suya.
 */
export function useAsignarGestor() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({
      filtros,
      ...body
    }: {
      filtros: FiltrosCartera;
      gestor_id: string;
      contratos: string[];
    }) => cxcApi.asignarGestor(filtros, body),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

/**
 * Repartir en lote lo que el filtro muestra. Separado de useAsignarGestor porque es otro
 * permiso (`cxc.repartir_cartera`, mig 0146) y otra puerta del servidor: mover cientos de
 * contratos de un clic no es lo mismo que cambiarle el gestor a uno.
 */
export function useRepartirCartera() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ filtros, gestor_id }: { filtros: FiltrosCartera; gestor_id: string }) =>
      cxcApi.repartirCartera(filtros, gestor_id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

/** Crear, renombrar o vincular un gestor con su usuario del ERP. */
export function useGuardarGestor() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (g: { id?: string; nombre: string; usuario_id?: string; activo?: boolean }) =>
      cxcApi.guardarGestor(g),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

/** Los días de crédito de una asociación: lo que corre DESDE EL CIERRE del período cobrado. */
export function useGuardarPlazoCredito() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ asociacionId, dias }: { asociacionId: string; dias: number }) =>
      cxcApi.guardarPlazoCredito(asociacionId, dias),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

/** Nombrar al encargado de una asociación; devuelve cuántos contratos huérfanos adoptó. */
export function useGuardarEncargado() {
  const empresaId = useEmpresaId();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ asociacionId, gestorId }: { asociacionId: string; gestorId: string }) =>
      cxcApi.guardarEncargado(asociacionId, gestorId),
    onSuccess: () => void qc.invalidateQueries({ queryKey: queryKeys.cxc.raiz(empresaId) }),
  });
}

/** Efectividad de cada gestor en un mes. El período manda: cambia, cambia la consulta. */
export function useEfectividadGestores(periodo: string) {
  const empresaId = useEmpresaId();
  return useQuery({
    queryKey: [...queryKeys.cxc.raiz(empresaId), "efectividad-gestores", periodo],
    queryFn: () => cxcApi.efectividadGestores(periodo),
  });
}
