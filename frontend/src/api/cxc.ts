/**
 * Cliente de Cuentas por Cobrar (fase 1: cartera y cargos).
 *
 * El modelo son PARTIDAS ABIERTAS: cada período de cada contrato es un cargo con su
 * vencimiento y su saldo. El saldo del contrato, los días de mora y el tramo NO se
 * guardan: los deriva el servidor de los cargos abiertos.
 */

import { apiFetch } from "@/api/client";

export interface ContratoCxc {
  id: string;
  numero: string;
  sede_id: string;
  sede: string;
  cliente_nombre: string;
  documento: string;
  telefonos: string;
  correos: string;
  servicio: string;
  tipo_servicio: string;
  modalidad: string;
  forma_pago: string;
  asociacion: string;
  dia_pago: number | null;
  cuota_vigente: string;
  fecha_inicial: string;
  fecha_primer_cobro: string;
  fecha_proximo_pago: string;
  tarjeta_vence: string;
  estado: string;
  /** Derivados de los cargos abiertos. */
  cargos_abiertos: number;
  saldo: string;
  dias_mora_max: number;
  tramo: string;
  revision_pendiente: boolean;
  revision_motivo: string;
  /** Del sistema de origen: informativos, para la corrida en paralelo. */
  score_origen: number | null;
  morosidad_origen: string;
  dias_vencidos_origen: number | null;
  saldo_origen: string | null;
  /** Quién cobra este contrato según el archivo (mig 0131). Vacío = sin asignar. */
  gestor_origen: string;
  /** Quién VENDIÓ el contrato, según el archivo (mig 0148). No es quien lo cobra, y no se
   *  asigna desde el sistema: la única fuente es el reporte maestro del origen, que trae la
   *  columna desde el 23-dic-2026. Vacío = cargado antes de esa fecha, o el archivo no la trajo. */
  vendedor_origen: string;
  /** A quién se lo asignó el supervisor (mig 0132). MANDA sobre el del archivo: el archivo
   *  propone, la asignación dispone. Vacío = todavía no tiene dueño. */
  gestor_id: string;
  gestor: string;
}

export interface CargoCxc {
  id: string;
  periodo: string;
  vence_en: string;
  monto: string;
  monto_aplicado: string;
  saldo: string;
  estado: string;
  origen: string;
  dias_mora: number;
  tramo: string;
  tramo_etiqueta: string;
}

export interface ResumenCartera {
  contratos: number;
  con_saldo: number;
  saldo: string;
  vencido: string;
  por_vencer: string;
  cargos_abiertos: number;
  /** Cuántos de los filtrados YA tienen gestor: con esto la pantalla avisa antes de pisar. */
  con_gestor: number;
}

export interface ListaContratosCxc {
  resumen: ResumenCartera;
  items: ContratoCxc[];
  total: number;
  page: number;
  page_size: number;
}

export interface FiltrosCartera {
  q?: string;
  sede_id?: string;
  modalidad_id?: string;
  forma_pago_id?: string;
  asociacion_id?: string;
  estado?: string;
  con_saldo?: boolean;
  /** La cartera de RECUPERACIÓN: solo los que ya tienen al menos una cuota vencida. */
  solo_vencido?: boolean;
  en_revision?: boolean;
  /** Los que no cuadran con el saldo del archivo del origen: la lista de lo que hay que mirar. */
  no_cuadra_origen?: boolean;
  /** La línea de producto, tal cual la nombra el archivo. */
  tipo_servicio?: string;
  /** El código del tramo de mora del catálogo. Deja fuera a los que no tienen cargos abiertos. */
  tramo?: string;
  /** Hasta cuándo está pagado. Se pueden usar sueltos o juntos. */
  proximo_pago_anio?: number;
  proximo_pago_mes?: number;
  /** La cartera de una persona. */
  gestor_id?: string;
  /** Los que todavía no tienen dueño: la lista de trabajo del supervisor. */
  sin_gestor?: boolean;
  orden?: string;
  page?: number;
  page_size?: number;
}

export interface ItemCatalogoCxc {
  id: string;
  nombre: string;
  contratos: number;
}

export interface TramoCxc {
  codigo: string;
  etiqueta: string;
  dias_min: number;
  dias_max: number;
  prob_recuperacion: string;
}

export interface CatalogosCxc {
  sedes: ItemCatalogoCxc[];
  modalidades: ItemCatalogoCxc[];
  formas_pago: ItemCatalogoCxc[];
  asociaciones: ItemCatalogoCxc[];
  tramos: TramoCxc[];
  /** Los distintos que trae la cartera cargada: no hay tabla de catálogo detrás. */
  tipos_servicio: ItemCatalogoCxc[];
  /** Los años que de verdad aparecen en «hasta cuándo está pagado». */
  anios_proximo_pago: { anio: number; contratos: number }[];
  /**
   * Cuántos contratos DE LOS FILTRADOS lleva cada gestor. No es lo mismo que `useGestores()`,
   * que mide la cartera completa de cada persona con su saldo y su recuperado para la pantalla
   * de Gestores: acá hace falta el conteo dentro de lo que se está viendo.
   */
  gestores: ItemCatalogoCxc[];
  /** Cuántos de los filtrados no tienen dueño: la opción «Sin asignar» del mismo selector. */
  sin_gestor: number;
}

/** Una fila del archivo ya interpretada, con los motivos por los que iría a cuarentena. */
export interface FilaContratoCxc {
  linea: number;
  numero: string;
  cliente: string;
  documento: string;
  sede_cruda: string;
  razon_social: string;
  plaza: string;
  modalidad: string;
  forma_pago: string;
  asociacion: string;
  dia_pago: number;
  cuota: string;
  primer_cobro: string;
  tarjeta_vence: string;
  motivos: string[];
}

export interface ResolucionCxc {
  sedes_nuevas: string[] | null;
  asociaciones_nuevas: string[] | null;
  modalidades_desconocidas: string[] | null;
  formas_pago_desconocidas: string[] | null;
  /** Gestores y vendedores que el archivo trae y el catálogo todavía no tiene. El servidor los
   *  mandaba desde la mig 0131/0148 y la pantalla no los pintaba: se creaban en silencio, que es
   *  justo lo que esta previsualización existe para evitar. */
  gestores_nuevos: string[] | null;
  vendedores_nuevos: string[] | null;
}

/** El reporte que se muestra ANTES de confirmar: nada entra en silencio. */
export interface ConciliacionCxc {
  filas: number;
  nuevos: number;
  actualizados: number;
  duplicados: number;
  cuarentena: number;
  sin_sede: number;
  resolucion: ResolucionCxc;
  muestra: FilaContratoCxc[];
  problemas: FilaContratoCxc[];
}

export interface PrevisualizacionCxc {
  importacion_id: string;
  reporte: ConciliacionCxc;
}

export interface AplicadoCxc {
  nuevos: number;
  actualizados: number;
}

/** Plan del generador de cargos: qué crearía ANTES de crearlo. */
export interface PlanCargos {
  desde: string;
  hasta: string;
  contratos: number;
  cargos: number;
  /** Contratos que no pueden generar, agrupados por motivo. */
  excluidos: Record<string, number> | null;
  /** Suma de `excluidos`, para no tener que sumar un mapa en pantalla. */
  excluidos_total: number;
  /** Contratos sanos a los que no les toca cobrar en el rango. No es un problema. */
  fuera_del_rango: number;
  /** Total de contratos activos: contra este cierran los tres números de arriba. */
  activos: number;
  /** De lo que se va a generar, cuánto NO tiene fecha de próximo pago: a esos contratos los
   *  gobierna solo el rango elegido, así que cada mes que se agregue les crea una cuota más. */
  sin_piso: number;
  cargos_sin_piso: number;
  sobre_el_tope: boolean;
  tope: number;
}

export interface GestorCxc {
  id: string;
  nombre: string;
  activo: boolean;
  /** Vacío = no entra al sistema. Recibe cartera igual, pero no puede verla él mismo. */
  usuario_id: string;
  usuario_nombre: string;
  contratos: number;
  saldo: string;
  vencido: string;
  /** Porcentaje de SU cartera que está vencida: con esto se comparan carteras de distinto tamaño. */
  pct_vencido: string;
  /** Días del cargo vencido más viejo que sigue sin pagarse. */
  mora_mas_vieja: number;
  recuperado: string;
  /** El recuperado comparable: qué parte de lo que estaba vencido entró en el período. */
  pct_recuperado: string;
  gestiones: number;
  contactos: number;
  pct_contactos: string;
  contactos_con_promesa: number;
  pct_promesas_obtenidas: string;
  exigibles: number;
  sin_gestionar: number;
  pct_sin_gestionar: string;
  datos_marcados: number;
  datos_cambiados: number;
  pct_datos_corregidos: string;
  cobros: number;
  /** Contratos DE SU CARTERA tocados en el período: mide la cartera, no quién registró. */
  gestionados: number;
  pct_cobertura: string;
  promesas: number;
  /** Las que ya se pueden juzgar: una promesa aún por vencer no es un incumplimiento. */
  promesas_juzgables: number;
  promesas_cumplidas: number;
  pct_promesas: string;
}

export interface GestoresCxc {
  items: GestorCxc[];
  /** Cuál de los gestores es quien mira la pantalla. Vacío = no es gestor. */
  mi_gestor_id: string;
  desde: string;
  hasta: string;
  /** Si la empresa registró algún cobro en el período. En falso, los ceros del recuperado hablan
   *  del dato que falta y no de los gestores. */
  hay_cobros: boolean;
  hay_gestiones: boolean;
  /** Metas puestas en Parámetros. Una clave AUSENTE = ese indicador se muestra sin juzgarse. */
  metas: Record<string, number>;
  /** A quién se puede vincular un gestor: los usuarios activos de la empresa. */
  candidatos: { id: string; nombre: string }[];
  /** Contratos sin dueño. Es la lista de trabajo del supervisor, no un número de adorno. */
  sin_asignar: number;
}

export interface Contrato360 {
  contrato: ContratoCxc;
  cargos: CargoCxc[];
}


/** Una fila del reporte de vendedores: lo que colocó y qué pasó con eso (fase 1, mig 0148). */
export interface VendedorCxc {
  id: string;
  nombre: string;
  /** Contratos cuya fecha inicial cae en el período. */
  colocados: number;
  /** La suma de sus cuotas. La unidad que fijó la Jefatura: «el archivo trae la cuota, ese es
   *  el parámetro» — no el valor del plan, que el reporte maestro no trae. */
  cuota_colocada: string;
  /** De los colocados, cuántos registran algún cobro. ESTA es la venta efectiva: «una venta
   *  efectiva es aquella que pagó su primera cuota». */
  arrancaron: number;
  /** De los arrancados, los que ya se pueden juzgar: el numerador del porcentaje. Con
   *  `arrancaron` a secas el resultado pasaba del 100 % (se vio 140,8 % en datos reales). */
  arrancaron_juzgables: number;
  recaudado: string;
  /** Lo que esas mismas ventas llevan cobrado hasta hoy, dentro y fuera del período. */
  recaudado_total: string;
  /** Cuántos pagos entraron en el período. Pagos, no contratos: un quincenal trae dos al mes. */
  pagos_en_periodo: number;
  /** Colocados hace tan poco que todavía no se les puede exigir la primera cuota. */
  en_espera: number;
  /** Arrancaron sobre los que YA se pueden juzgar. Vacío = todos están en espera. */
  pct_arranque: string;
  saldo_vivo: string;
  /** PMC: días entre la venta y su primera cuota pagada. Vacío cuando no se puede medir. */
  pmc_dias: string;
  pmc_base: number;
  /** PMP: días entre una cuota pagada y la siguiente. Necesita al menos dos cobros. */
  pmp_dias: string;
  pmp_base: number;
  cuota_media: string;

  /** Vacío = este vendedor no pertenece a ningún equipo, así que no se le exige nada. */
  categoria: string;
  categoria_id: string;
  /** Todo lo que se le mide, ya evaluado. La empresa decide cuáles y cuántos (mig 0154). */
  indicadores: IndicadorEvaluado[];
  /** El resumen en dos números, para no crecer una columna por indicador. */
  metas_juzgadas: number;
  metas_logradas: number;
}

/** Una magnitud que el motor sabe medir. La lista la fija el sistema, no el usuario. */
export interface MagnitudVendedor {
  clave: string;
  nombre: string;
  que: string;
  unidad: "NUMERO" | "DINERO" | "PORCENTAJE" | "DIAS";
  /** Si la cifra crece con el tiempo que se mire: su meta es mensual y se escala. */
  acumula: boolean;
  direccion: "MAS_ES_MEJOR" | "MENOS_ES_MEJOR";
  /** 0 = sin techo. Impide una meta imposible, como «120 % de efectividad». */
  tope: number;
}

/** Una medición declarada por pantalla. */
export interface IndicadorVendedor {
  id: string;
  clave: string;
  nombre: string;
  descripcion: string;
  magnitud: string;
  /** Vacío = la magnitud a secas. Con valor, el indicador es magnitud/entre × 100. */
  entre: string;
  direccion: "MAS_ES_MEJOR" | "MENOS_ES_MEJOR";
  orden: number;
  activo: boolean;
  /** Vino con el sistema: se apaga, no se borra, para no perder sus metas. */
  de_fabrica: boolean;
}

/** Un indicador medido contra una persona y un período. */
export interface IndicadorEvaluado {
  id: string;
  clave: string;
  nombre: string;
  unidad: "NUMERO" | "DINERO" | "PORCENTAJE" | "DIAS";
  /** Vacío = no se pudo medir. Nunca cero: un cero diría que le fue pésimo. */
  valor: string;
  /** Ya escalada al período. Vacía = no se juzga. */
  meta: string;
  /** La meta tal como se declaró, antes de escalar. */
  meta_mensual: string;
  cumple: string;
  logrado: boolean;
  /** PERSONA, EQUIPO o vacío. */
  de_quien: string;
  direccion: "MAS_ES_MEJOR" | "MENOS_ES_MEJOR";
}

/** Una meta declarada: le toca a un equipo o a una persona, nunca a los dos. */
/**
 * Si una razón se lee como porcentaje o como un número con unidad propia.
 *
 * Plata entre plata o contratos entre contratos: porcentaje. Plata entre contratos: colones
 * por contrato, y multiplicarlo por cien daría «10 000 000 %». Esta es la misma regla que
 * aplica el motor en el servidor; vive acá para que la pantalla no prometa otra cosa.
 */
export function razonEsPorcentaje(
  magnitudes: MagnitudVendedor[],
  magnitud: string,
  entre: string,
): boolean {
  if (!entre) return false;
  const a = magnitudes.find((m) => m.clave === magnitud);
  const b = magnitudes.find((m) => m.clave === entre);
  if (!a || !b) return true;
  return a.unidad === b.unidad;
}

export interface MetaDeclarada {
  indicador_id: string;
  categoria_id: string;
  vendedor_id: string;
  valor: string;
}

/** Un corte del negocio dentro de lo que un vendedor colocó: por canal o por producto. */
/** Los cortes del reporte de vendedores. Son los mismos que ofrece la cartera, a propósito. */
export interface FiltrosVendedores {
  q?: string;
  forma_pago_id?: string;
  tipo_servicio?: string;
  asociacion_id?: string;
}

export interface CorteDelVendedor {
  nombre: string;
  colocadas: number;
  cuota: string;
  cobradas: number;
  recaudado: string;
  en_espera: number;
}

/** El pie de la tabla. EN BRUTO: sin descontar nada, porque los descuentos por forma de pago
 *  (IVA, comisión bancaria) todavía no están declarados en el sistema. */
/** Un equipo de vendedores con lo que se le exige. Meta nula = informativo, no se juzga. */
/** Las ventas de un mes y lo que esas ventas pagaron dentro del período. El arrastre. */
export interface Cosecha {
  mes: string;
  contratos: number;
  entro: string;
  reconocible: string;
  participacion: string;
  agotados: number;
  /** La cosecha es anterior al primer cobro cargado: no se sabe qué cuotas ya se pagaron. */
  incierto: boolean;
}

/** El período de un vendedor visto desde el dinero, no desde las ventas. */
export interface ArrastreDelVendedor {
  vendedor: string;
  participacion_pct: string;
  cuotas_reconocidas: number;
  /** "una excepción suya", "su categoría Premium" o "el valor de la empresa". */
  de_donde_sale: string;
  entro: string;
  reconocible: string;
  participacion: string;
  descontado: string;
  desde_cuando_hay_cobros: string;
  /** La parte que sale de ventas con historial de cobros completo. La única pagable sin revisar. */
  participacion_cierta: string;
  cosechas: Cosecha[];
}

export interface CategoriaVendedor {
  id: string;
  nombre: string;
  orden: number;
  /** Cuántos indicadores ENCENDIDOS juzgan a este equipo. Cero = es solo una etiqueta. */
  metas: number;
  /** NULL = use el de la empresa. Cero = a este equipo no se le reconoce nada. */
  participacion_pct: string | null;
  cuotas_reconocidas: number | null;
  activa: boolean;
  /** Cuántos vendedores tiene adentro. Una categoría con metas y sin nadie no mide nada. */
  vendedores: number;
}

export interface TotalesVendedores {
  vendedores: number;
  colocados: number;
  cuota_colocada: string;
  arrancaron: number;
  recaudado: string;
  /** Lo que esas mismas ventas llevan cobrado hasta hoy, dentro y fuera del período. */
  recaudado_total: string;
  /** Cuántos pagos entraron en el período. Pagos, no contratos: un quincenal trae dos al mes. */
  pagos_en_periodo: number;
  saldo_vivo: string;
  en_espera: number;
  pct_arranque: string;
  pmc_dias: string;
  pmp_dias: string;
}

export interface ReporteVendedores {
  items: VendedorCxc[];
  desde: string;
  hasta: string;
  /** Qué espera concede cada canal antes de juzgar una venta (mig 0149). Reemplaza al número
   *  único: el plazo cambia por forma de pago. */
  plazos: { forma_pago: string; dias: number; contratos: number }[];
  /** Cómo se llama el rango que se está mirando: «este mes», «últimos 6 meses», «este año». */
  rotulo: string;
  totales: TotalesVendedores;
  /** Los meses que de verdad tienen ventas. El selector sale de acá y no del calendario: uno
   *  armado con los últimos N meses ofrece vacíos y esconde los que importan. */
  meses_con_ventas: { mes: string; ventas: number }[];
  contratos_con_vendedor: number;
  contratos_sin_vendedor: number;
  hay_cobros: boolean;
  /** Vendedores distintos en TODA la cartera. El reporte muestra solo los del rango. */
  vendedores_en_cartera: number;
  /** El retrato del rango entero: colocado, cobrado y lo que falta. */
  como_va: ComoVaLoColocado;
}

/** Una cosecha: las ventas de un mes y qué pasó con ellas. */
export interface MesDelVendedor {
  mes: string;
  colocadas: number;
  cuota_colocada: string;
  cobradas: number;
  recaudado: string;
  en_espera: number;
}

export interface HistorialVendedor {
  nombre: string;
  meses: MesDelVendedor[];
  por_forma_pago: CorteDelVendedor[];
  por_tipo_servicio: CorteDelVendedor[];
  /** Qué pagaron las ventas del período y qué no. */
  como_va: ComoVaLoColocado;
}

export const cxcApi = {
  catalogos(filtros?: FiltrosCartera): Promise<CatalogosCxc> {
    return apiFetch<CatalogosCxc>("/cxc/catalogos", { method: "GET", query: { ...(filtros ?? {}) } });
  },
  contratos(filtros: FiltrosCartera): Promise<ListaContratosCxc> {
    return apiFetch<ListaContratosCxc>("/cxc/contratos", { method: "GET", query: { ...filtros } });
  },
  guardarEncargado(asociacionId: string, gestorId: string): Promise<{ adoptados: number }> {
    return apiFetch(`/cxc/asociaciones/${asociacionId}/encargado`, {
      method: "PUT",
      json: { gestor_id: gestorId },
    });
  },
  guardarPlazoCredito(asociacionId: string, dias: number): Promise<{ dias: number }> {
    return apiFetch(`/cxc/asociaciones/${asociacionId}/plazo-credito`, { method: "PUT", json: { dias } });
  },
  /** Efectividad de las carteras en un mes (YYYY-MM). */
  /**
   * Baja la cartera medida del mes a un archivo, contrato por contrato. Pide el permiso
   * `cxc.exportar_cartera`, que nadie tiene por omisión: el archivo sale del sistema con
   * nombre y cédula de los clientes.
   */
  descargarCarteraMedida(periodo: string, gestorId?: string): Promise<Blob> {
    return apiFetch<Blob>("/cxc/gestores/efectividad/export", {
      method: "GET",
      query: { periodo, gestor_id: gestorId || undefined },
      blob: true,
    });
  },
  efectividadGestores(periodo: string): Promise<ReporteEfectividad> {
    const q = new URLSearchParams({ periodo });
    return apiFetch<ReporteEfectividad>(`/cxc/gestores/efectividad?${q}`, { method: "GET" });
  },
  gestores(desde: string, hasta: string): Promise<GestoresCxc> {
    const q = new URLSearchParams({ desde, hasta });
    return apiFetch<GestoresCxc>(`/cxc/gestores?${q}`, { method: "GET" });
  },
  arrastre(vendedorID: string, periodo: string): Promise<ArrastreDelVendedor> {
    const p = new URLSearchParams({ periodo });
    return apiFetch(`/cxc/vendedores/${vendedorID}/arrastre?${p.toString()}`);
  },

  guardarReglaCategoria(
    id: string,
    regla: { participacion_pct: string; cuotas_reconocidas: string },
  ): Promise<{ ok: boolean }> {
    return apiFetch(`/cxc/categorias-vendedor/${id}/regla`, { method: "PUT", json: regla });
  },

  guardarExcepcionVendedor(id: string, participacionPct: string): Promise<{ ok: boolean }> {
    return apiFetch(`/cxc/vendedores/${id}/participacion`, {
      method: "PUT",
      json: { participacion_pct: participacionPct },
    });
  },

  categoriasVendedor(): Promise<{ items: CategoriaVendedor[] }> {
    return apiFetch("/cxc/categorias-vendedor");
  },

  /** El catálogo de indicadores, lo que el motor sabe medir, y las metas ya declaradas. */
  indicadores(): Promise<{
    items: IndicadorVendedor[];
    magnitudes: MagnitudVendedor[];
    metas: MetaDeclarada[];
  }> {
    return apiFetch("/cxc/indicadores");
  },
  crearIndicador(i: {
    nombre: string;
    descripcion: string;
    magnitud: string;
    entre: string;
    direccion: string;
  }): Promise<{ id: string }> {
    return apiFetch("/cxc/indicadores", { method: "POST", json: i });
  },
  actualizarIndicador(
    id: string,
    i: {
      nombre: string;
      descripcion: string;
      magnitud: string;
      entre: string;
      direccion: string;
      activo: boolean;
    },
  ): Promise<void> {
    return apiFetch(`/cxc/indicadores/${id}`, { method: "PUT", json: i });
  },
  borrarIndicador(id: string): Promise<void> {
    return apiFetch(`/cxc/indicadores/${id}`, { method: "DELETE" });
  },
  /** Declara o retira una meta. Un `valor` vacío la retira y apaga el juicio. */
  guardarMetaVendedor(m: {
    indicador_id: string;
    categoria_id: string;
    vendedor_id: string;
    valor: string;
  }): Promise<void> {
    return apiFetch("/cxc/metas-vendedor", { method: "PUT", json: m });
  },
  /** Saca a un vendedor de la operación. La fecha decide hasta cuándo comisiona. */
  marcarSalidaVendedor(id: string, fechaSalida: string): Promise<void> {
    return apiFetch(`/cxc/vendedores/${id}/salida`, {
      method: "PUT",
      json: { fecha_salida: fechaSalida },
    });
  },
  reactivarVendedor(id: string): Promise<void> {
    return apiFetch(`/cxc/vendedores/${id}/salida`, { method: "DELETE" });
  },

  crearCategoriaVendedor(nombre: string, orden: number): Promise<{ id: string }> {
    return apiFetch("/cxc/categorias-vendedor", {
      method: "POST",
      json: { nombre, orden },
    });
  },

  asignarCategoriaVendedor(vendedorID: string, categoriaID: string): Promise<{ ok: boolean }> {
    return apiFetch(`/cxc/vendedores/${vendedorID}/categoria`, {
      method: "PUT",
      json: { categoria_id: categoriaID },
    });
  },

  vendedores(periodo: string, f: FiltrosVendedores = {}): Promise<ReporteVendedores> {
    const q = new URLSearchParams({ periodo });
    for (const [k, v] of Object.entries(f)) if (v) q.set(k, v);
    return apiFetch<ReporteVendedores>(`/cxc/vendedores?${q}`, { method: "GET" });
  },
  /** Lo que habría que pagar del período, vendedor por vendedor. */
  comisionesVendedores(periodo: string): Promise<ComisionesDelPeriodo> {
    const q = new URLSearchParams({ periodo });
    return apiFetch<ComisionesDelPeriodo>(`/cxc/vendedores/comisiones?${q}`, { method: "GET" });
  },
  /** Todos los vendedores del catálogo, vendan o no. */
  descargarComisionesVendedores(desde: string, hasta: string): Promise<Blob> {
    return apiFetch<Blob>("/cxc/vendedores/comisiones/export", {
      method: "GET", query: { desde, hasta }, blob: true,
    });
  },

  descargarComisionesGestores(desde: string, hasta: string): Promise<Blob> {
    return apiFetch<Blob>("/cxc/gestores/comisiones/export", {
      method: "GET", query: { desde, hasta }, blob: true,
    });
  },

  comisionDetallada(vendedorId: string, desde: string, hasta: string): Promise<ComisionDetallada> {
    const q = new URLSearchParams({ desde, hasta }).toString();
    return apiFetch<ComisionDetallada>(`/cxc/vendedores/${vendedorId}/comision-detalle?${q}`, { method: "GET" });
  },

  descargarComisionDetallada(vendedorId: string, desde: string, hasta: string): Promise<Blob> {
    return apiFetch<Blob>(`/cxc/vendedores/${vendedorId}/comision-detalle/export`, {
      method: "GET", query: { desde, hasta }, blob: true,
    });
  },

  comisionesGestores(desde: string, hasta: string): Promise<ComisionesDeGestores> {
    const q = new URLSearchParams({ desde, hasta }).toString();
    return apiFetch<ComisionesDeGestores>(`/cxc/gestores/comisiones?${q}`, { method: "GET" });
  },

  /** El cuadro del vendedor por rango de fechas: Coopeprofa paga el 8 y el 22, no por mes. */
  comisionesVendedoresRango(desde: string, hasta: string): Promise<ComisionesDelPeriodo> {
    const q = new URLSearchParams({ desde, hasta }).toString();
    return apiFetch<ComisionesDelPeriodo>(`/cxc/vendedores/comisiones?${q}`, { method: "GET" });
  },

  comisionesAsociaciones(): Promise<{ items: AsociacionConComision[] }> {
    return apiFetch<{ items: AsociacionConComision[] }>("/cxc/asociaciones/comisiones", { method: "GET" });
  },
  guardarComisionAsociacion(id: string, comision: string): Promise<void> {
    return apiFetch<void>(`/cxc/asociaciones/${id}/comision`, {
      method: "PUT",
      json: { comision_pct: comision },
    });
  },
  catalogoVendedores(): Promise<{ items: VendedorDelCatalogo[] }> {
    return apiFetch<{ items: VendedorDelCatalogo[] }>("/cxc/vendedores/catalogo", { method: "GET" });
  },
  /** Mete a varias personas en un equipo de una pasada. Con categoriaId vacío, las saca. */
  asignarCategoriaEnLote(categoriaId: string, vendedores: string[]): Promise<{ asignados: number }> {
    return apiFetch<{ asignados: number }>("/cxc/vendedores/categoria-lote", {
      method: "PUT",
      json: { categoria_id: categoriaId, vendedores },
    });
  },
  /** Las ventas de un tramo. `cuotas: -1` trae el tramo «ya son parte del flujo». */
  ventasDelTramo(nombre: string, periodo: string, cuotas: number): Promise<{ items: VentaDelTramo[] }> {
    const q = new URLSearchParams({ periodo, cuotas: String(cuotas) });
    if (nombre) q.set("nombre", nombre);
    return apiFetch<{ items: VentaDelTramo[] }>(`/cxc/vendedores/tramo?${q}`, { method: "GET" });
  },
  historialVendedor(nombre: string, periodo: string): Promise<HistorialVendedor> {
    const q = new URLSearchParams({ nombre, periodo });
    return apiFetch<HistorialVendedor>(`/cxc/vendedores/historial?${q}`, { method: "GET" });
  },
  guardarGestor(g: { id?: string; nombre: string; usuario_id?: string; activo?: boolean }): Promise<GestorCxc> {
    return apiFetch<GestorCxc>("/cxc/gestores", { method: "POST", json: g });
  },
  /**
   * Reparte cartera. `por_filtro` aplica a TODO lo que calza con los filtros que la pantalla
   * acaba de mostrar con su conteo; sin él, solo a los contratos de la lista.
   */
  asignarGestor(
    filtros: FiltrosCartera,
    body: { gestor_id: string; contratos: string[] },
  ): Promise<{ asignados: number }> {
    return apiFetch<{ asignados: number }>("/cxc/contratos/asignar-gestor", {
      method: "POST",
      query: { ...filtros },
      json: body,
    });
  },
  /**
   * Repartir en lote: pasarle a un gestor TODO lo que el filtro muestra. Puerta y permiso
   * propios desde la mig 0146 (`cxc.repartir_cartera`): mueve cientos de contratos de un clic,
   * incluidos los que ya son de otra persona, y el dueño anterior no queda guardado.
   */
  repartirCartera(filtros: FiltrosCartera, gestor_id: string): Promise<{ asignados: number }> {
    return apiFetch<{ asignados: number }>("/cxc/contratos/repartir", {
      method: "POST",
      query: { ...filtros },
      json: { gestor_id },
    });
  },
  contrato(numero: string, soloAbiertos = false): Promise<Contrato360> {
    return apiFetch<Contrato360>(`/cxc/contratos/${encodeURIComponent(numero)}`, {
      method: "GET",
      query: { solo_abiertos: soloAbiertos },
    });
  },
  /**
   * Baja el machote del archivo de cartera: los encabezados que el lector reconoce, la ayuda de
   * cada columna y los valores válidos del catálogo de la empresa.
   *
   * Existe porque un archivo con los encabezados equivocados NO falla: entra con los campos vacíos
   * y cae en cuarentena en bloque.
   */
  plantillaContratos(): Promise<Blob> {
    return apiFetch<Blob>("/cxc/importaciones/contratos/plantilla", { method: "GET", blob: true });
  },
  /** Lee el archivo y devuelve el reporte SIN escribir en la cartera. */
  previsualizarContratos(archivo: File): Promise<PrevisualizacionCxc> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<PrevisualizacionCxc>("/cxc/importaciones/contratos/previsualizar", {
      method: "POST",
      raw: fd,
    });
  },
  /** Se manda el MISMO archivo: la fuente de verdad es el archivo, no un estado a medias. */
  confirmarContratos(archivo: File, importacionId: string): Promise<{ reporte: ConciliacionCxc; aplicado: AplicadoCxc }> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    fd.append("importacion_id", importacionId);
    return apiFetch<{ reporte: ConciliacionCxc; aplicado: AplicadoCxc }>(
      "/cxc/importaciones/contratos/confirmar",
      { method: "POST", raw: fd },
    );
  },
  planCargos(desde: string, hasta?: string): Promise<PlanCargos> {
    return apiFetch<PlanCargos>("/cxc/cargos/plan", { method: "GET", query: { desde, hasta } });
  },
  /** `total` es el número que el usuario vio en el plan: si cambió, el servidor aborta. */
  /**
   * PATCH de los datos que dejaron al contrato apartado.
   *
   * Solo se mandan los campos que se cambian: lo que no viaja queda como está. Si esto fuera un PUT,
   * corregir la modalidad pondría la cuota en cero y volvería a apartar el contrato.
   */
  corregirContrato(
    numero: string,
    cambios: { cuota?: string; dia_pago?: number; modalidad_id?: string; nota?: string },
  ): Promise<ContratoCxc> {
    return apiFetch<ContratoCxc>(`/cxc/contratos/${encodeURIComponent(numero)}`, {
      method: "PATCH",
      json: cambios,
    });
  },

  generarCargos(desde: string, hasta: string, total: number): Promise<{ plan: PlanCargos; creados: number }> {
    return apiFetch<{ plan: PlanCargos; creados: number }>("/cxc/cargos/generar", {
      method: "POST",
      json: { desde, hasta, total },
    });
  },

  /** Qué pasaría si se rehicieran los cargos. No toca nada. */
  planReaplicacion(): Promise<PlanReaplicacion> {
    return apiFetch<PlanReaplicacion>("/cxc/cobros/reaplicar/plan", { method: "GET" });
  },

  /**
   * Reparte contra los cargos pendientes la plata que quedó a favor.
   *
   * Pide confirmar el número de contratos del plan: si entre mirar y apretar entró un cobro,
   * el servidor contesta que el número cambió y no toca nada.
   */
  reaplicarSaldoAFavor(confirmarContratos: number): Promise<{ hecho: ReaplicacionHecha }> {
    return apiFetch<{ hecho: ReaplicacionHecha }>("/cxc/cobros/reaplicar", {
      method: "POST",
      json: { confirmar_contratos: confirmarContratos },
    });
  },

  planRegeneracion(): Promise<RegeneracionPlan> {
    return apiFetch<RegeneracionPlan>("/cxc/cargos/regenerar/plan", { method: "GET" });
  },

  /**
   * Borra los cargos que no tienen nada colgando y los rehace con la cartera de HOY.
   *
   * `confirmarBorrados` tiene que ser EXACTAMENTE el número del plan: si entre mirar y apretar
   * alguien registró un cobro, el servidor contesta 409 y no borra nada.
   */
  regenerarCargos(desde: string, hasta: string, confirmarBorrados: number): Promise<RegeneracionHecha> {
    return apiFetch<RegeneracionHecha>("/cxc/cargos/regenerar", {
      method: "POST",
      json: { desde, hasta, confirmar_borrados: confirmarBorrados },
    });
  },
};

// ───────────────────────── Cobros (fase 2) ─────────────────────────

export interface CobroFila {
  id: string;
  contrato: string;
  /** El número que traía el archivo. Si el contrato no está en la cartera, es la pista. */
  contrato_origen: string;
  cliente: string;
  consecutivo: string;
  fecha_pago: string;
  fecha_bancaria: string;
  monto: string;
  aplicado: string;
  saldo_a_favor: string;
  forma_pago: string;
  asociacion: string;
  referencia: string;
  concepto_origen: string;
  estado: "APLICADO" | "SIN_IDENTIFICAR" | "REVERSADO";
  origen: string;
  /** A qué períodos fue el cobro, ya resuelto por el servidor («2026-07 + 2026-08»). */
  periodos: string;
}

export interface ResumenCobros {
  cobros: number;
  monto: string;
  aplicado: string;
  saldo_a_favor: string;
  sin_identificar: number;
  reversados: number;
}

export interface ListaCobros {
  resumen: ResumenCobros;
  items: CobroFila[];
  total: number;
  page: number;
  page_size: number;
}

export interface FiltrosCobros {
  q?: string;
  contrato?: string;
  asociacion_id?: string;
  estado?: string;
  desde?: string;
  hasta?: string;
  sin_identificar?: boolean;
  page?: number;
  page_size?: number;
}

/** Una aplicación: qué parte del cobro fue a qué cargo. */
export interface AplicacionCobro {
  cargo_id: string;
  periodo: string;
  monto: string;
  parcial: boolean;
  estado_final: string;
}

export interface CobroRegistrado {
  id: string;
  contrato: string;
  consecutivo: string;
  monto: string;
  estado: string;
  aplicaciones: AplicacionCobro[];
  saldo_a_favor: string;
  /** true = el cobro ya existía y se devolvió el mismo (idempotencia). */
  repetido: boolean;
}

export interface NuevoCobro {
  contrato?: string;
  consecutivo?: string;
  fecha_pago: string;
  fecha_bancaria?: string;
  monto: string;
  forma_pago?: string;
  asociacion?: string;
  referencia?: string;
  concepto?: string;
  origen?: string;
  /** Cargos elegidos por el operador. Vacío = FIFO (más viejo primero). */
  destinos?: string[];
}

export interface ConciliacionCobros {
  filas: number;
  aplicables: number;
  sin_identificar: number;
  repetidos: number;
  anulados: number;
  cuarentena: number;
  monto: string;
  /** Cuántos traen el período en el campo Concepto del origen. */
  con_detalle: number;
  muestra: FilaCobroLeida[];
  problemas: FilaCobroLeida[];
}

export interface FilaCobroLeida {
  linea: number;
  contrato: string;
  cliente: string;
  consecutivo: string;
  forma_pago: string;
  asociacion: string;
  monto: string;
  fecha_pago: string;
  fecha_bancaria: string;
  fecha_registro: string;
  concepto: string;
  aplicaciones: { periodo: string; monto: string; parcial: boolean }[] | null;
  motivos: string[] | null;
}

export interface AplicadoCobros {
  registrados: number;
  repetidos: number;
  sin_identificar: number;
  aplicado: string;
  saldo_a_favor: string;
}

export const cobrosApi = {
  listar(filtros: FiltrosCobros): Promise<ListaCobros> {
    return apiFetch<ListaCobros>("/cxc/cobros", { method: "GET", query: { ...filtros } });
  },
  /** Por qué el dinero que entró no tiene dueño, agrupado por contrato. */
  diagnosticoSinIdentificar(): Promise<DiagnosticoSinIdentificar> {
    return apiFetch<DiagnosticoSinIdentificar>("/cxc/cobros/sin-identificar/diagnostico", {
      method: "GET",
    });
  },
  registrar(cobro: NuevoCobro): Promise<CobroRegistrado> {
    return apiFetch<CobroRegistrado>("/cxc/cobros", { method: "POST", json: cobro });
  },
  reversar(id: string, motivo: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/cxc/cobros/${id}/reversar`, { method: "POST", json: { motivo } });
  },
  identificar(id: string, contrato: string): Promise<CobroRegistrado> {
    return apiFetch<CobroRegistrado>(`/cxc/cobros/${id}/identificar`, { method: "POST", json: { contrato } });
  },
  previsualizar(archivo: File): Promise<{ importacion_id: string; reporte: ConciliacionCobros }> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    return apiFetch<{ importacion_id: string; reporte: ConciliacionCobros }>(
      "/cxc/importaciones/cobros/previsualizar",
      { method: "POST", raw: fd },
    );
  },
  confirmar(archivo: File, importacionId: string): Promise<{ reporte: ConciliacionCobros; aplicado: AplicadoCobros; fallas: string[] }> {
    const fd = new FormData();
    fd.append("archivo", archivo);
    fd.append("importacion_id", importacionId);
    return apiFetch<{ reporte: ConciliacionCobros; aplicado: AplicadoCobros; fallas: string[] }>(
      "/cxc/importaciones/cobros/confirmar",
      { method: "POST", raw: fd },
    );
  },
};

// ─────────────── Panorama de asociaciones (el canal dominante) ───────────────

export interface FilaAsociacion {
  asociacion_id: string;
  asociacion: string;
  patrono: string;
  contratos: number;
  /** Suma de los cargos que VENCEN en el período para los contratos de esa asociación. */
  esperado: string;
  cargos_del_periodo: number;
  cobrado: string;
  cobros: number;
  /** cobrado − esperado. Negativa = faltó plata. */
  diferencia: string;
  fechas_bancarias: string[];
  /** Tiene cargos del período pero NO llegó ningún cobro: no envió planilla. */
  sin_planilla: boolean;
  /** Lo que de verdad entró al banco: los movimientos VINCULADOS a la planilla. */
  depositado: string;
  /** depositado − cobrado. Si no es cero, es un hallazgo que hay que mirar. */
  diferencia_deposito: string;
  planilla_id: string;
  /** Días de crédito que esta asociación tiene pactados. */
  plazo_credito_dias: number;
  /** Contratos de esta asociación sin gestor: los que el encargado adoptaría al nombrarlo. */
  sin_duenio: number;
  /** Quién tiene encargada la asociación: las ventas nuevas sin gestor nacen a su nombre. */
  gestor_id: string;
  gestor: string;
  referencia: string;
  depositos: number;
  /** SIN_CARGOS · NO_ENVIO · SIN_DEPOSITO · CONCILIADA · CON_DIFERENCIA */
  estado: string;
}

export interface PanoramaAsociaciones {
  periodo: string;
  asociaciones: number;
  con_planilla: number;
  sin_planilla: number;
  esperado: string;
  cobrado: string;
  /** El esperado de las que no enviaron: plata que no entró por un tercero. */
  en_riesgo: string;
  contratos_en_riesgo: number;
  /** Total que de verdad entró al banco por este canal en el período. */
  depositado: string;
  conciliadas: number;
  sin_deposito: number;
  con_diferencia: number;
  filas: FilaAsociacion[];
  /** Cuántos cargos existen ya: mientras sean 0, cambiar un plazo corrige toda la cartera. */
  cargos_generados: number;
}

export const asociacionesApi = {
  panorama(periodo: string): Promise<PanoramaAsociaciones> {
    return apiFetch<PanoramaAsociaciones>("/cxc/asociaciones/panorama", { method: "GET", query: { periodo } });
  },
};

// ─────────────── Gestión de cobro (fase 3): la cola por valor esperado ───────────────

/**
 * Una fila de la cola. El orden lo decide `valor_esperado`:
 *
 *     vencido × probabilidad del tramo × factor de la forma de pago
 *
 * Ordenar por antigüedad pondría primero los casos MENOS recuperables (a los +180 días se
 * les recupera un 5 %); ordenar por valor esperado pone primero los que cambian el mes.
 */
export interface FilaCola {
  contrato_id: string;
  numero: string;
  cliente: string;
  documento: string;
  telefonos: string;
  correos: string;
  sede: string;
  forma_pago: string;
  asociacion: string;
  modalidad: string;
  saldo: string;
  /** La parte del saldo YA exigible. Es la base del valor esperado. */
  vencido: string;
  cargos_abiertos: number;
  dias_mora: number;
  tramo: string;
  tramo_etiqueta: string;
  /** Qué hacer y por dónde, según el tramo (viene del catálogo, no del código). */
  estrategia: string;
  canal_sugerido: string;
  valor_esperado: string;
  ultima_gestion: string;
  ultimo_resultado: string;
  dias_sin_gestion: number | null;
  gestiones: number;
  promesa_fecha: string;
  promesa_monto: string;
  /** La fecha prometida pasó (con su tolerancia) y no entró el pago. */
  promesa_incumplida: boolean;
  /** Prometió y la fecha todavía no llega: razón para NO llamar hoy. */
  promesa_vigente: boolean;
  tarjeta_vence: string;
  tarjeta_vencida: boolean;
  /** Domiciliado cuya tarjeta caduca pronto: renovarla es más barato que cobrar el rechazo. */
  tarjeta_por_vencer: boolean;
  /** Cuántas cuotas vencieron sin pagarse. Es el hecho que se le dice al cliente. */
  cuotas_vencidas: number;
  /**
   * Esas cuotas convertidas a MESES según la modalidad. Es la medida que decide la suspensión,
   * porque la regla son 18 meses «o su equivalencia»: 18 cuotas de un quincenal son 9 meses.
   */
  meses_mora: string;
  /** Llegó al tope de meses. NO se suspende solo: lo decide una persona. */
  para_suspender: boolean;
  /** Ya se le cortó el servicio, pero sigue debiendo y sigue en la cola. */
  suspendido: boolean;
  /** '' si no tiene arreglo, o AL_DIA | EN_MORA | CUMPLIDO | QUEBRADO | ANULADO. */
  arreglo_estado: string;
  /** Quebró su arreglo de pago o llegó al tope de meses de mora. */
  en_cartera_morosa: boolean;
}

export interface ResumenCola {
  contratos: number;
  saldo: string;
  vencido: string;
  valor_esperado: string;
  sin_gestionar: number;
  con_promesa_incumplida: number;
  con_promesa_vigente: number;
  tarjetas_vencidas: number;
  tarjetas_por_vencer: number;
  para_suspender: number;
  suspendidos: number;
  arreglo_al_dia: number;
  arreglo_en_mora: number;
  cartera_morosa: number;
  /** El universo que la cola deja fuera a propósito: deben, pero todavía no vence. */
  por_vencer_contratos: number;
  por_vencer_monto: string;
}

export interface ListaCola {
  resumen: ResumenCola;
  items: FilaCola[];
  total: number;
  page: number;
  page_size: number;
}

export interface FiltrosCola {
  q?: string;
  sede_id?: string;
  forma_pago_id?: string;
  asociacion_id?: string;
  tramo?: string;
  sin_gestionar?: boolean;
  promesa_incumplida?: boolean;
  tarjeta_vencida?: boolean;
  tarjeta_por_vencer?: boolean;
  para_suspender?: boolean;
  /** Cartera morosa: quebró el arreglo o llegó al tope de meses. */
  morosa?: boolean;
  /** AL_DIA | EN_MORA | CON | SIN. */
  arreglo?: string;
  orden?: string;
  page?: number;
  page_size?: number;
}

export interface ResultadoGestion {
  id: string;
  codigo: string;
  etiqueta: string;
  /** Un «no contesta» no es contacto: por eso la contactabilidad se puede medir. */
  es_contacto: boolean;
  /** Si es true, la gestión no se puede guardar sin fecha de promesa. */
  exige_promesa: boolean;
}

export interface CatalogosGestion {
  canales: { id: string; nombre: string }[];
  resultados: ResultadoGestion[];
}

export interface NuevaGestion {
  contrato: string;
  canal_id: string;
  resultado_id: string;
  notas?: string;
  promesa_fecha?: string;
  promesa_monto?: string;
}

export interface GestionRegistrada {
  id: string;
  contrato: string;
  resultado: string;
  es_contacto: boolean;
  /** La foto del saldo al momento de gestionar: no se puede reconstruir después. */
  saldo_al_gestionar: string;
  tramo_al_gestionar: string;
  promesa_id: string;
}

export interface GestionFila {
  id: string;
  fecha: string;
  canal: string;
  resultado: string;
  es_contacto: boolean;
  notas: string;
  usuario: string;
  saldo_entonces: string;
  tramo_entonces: string;
  dias_mora_entonces: number;
  promesa_fecha: string;
  promesa_monto: string;
  /** null mientras la fecha (más su tolerancia) no pasa: todavía no se puede juzgar. */
  promesa_cumplida: boolean | null;
}

export const colaApi = {
  listar(filtros: FiltrosCola): Promise<ListaCola> {
    return apiFetch<ListaCola>("/cxc/cola", { method: "GET", query: { ...filtros } });
  },
  catalogosGestion(): Promise<CatalogosGestion> {
    return apiFetch<CatalogosGestion>("/cxc/gestiones/catalogos", { method: "GET" });
  },
  registrar(g: NuevaGestion): Promise<GestionRegistrada> {
    return apiFetch<GestionRegistrada>("/cxc/gestiones", { method: "POST", json: g });
  },
  gestiones(numero: string): Promise<GestionFila[]> {
    return apiFetch<GestionFila[]>(`/cxc/contratos/${encodeURIComponent(numero)}/gestiones`, { method: "GET" });
  },
};

// ─────────── Configuración del módulo (parámetros, tramos, sedes, frontera) ───────────

/**
 * Un parámetro clave/valor. `editable` lo decide el SERVIDOR según si el motor lee esa
 * clave: un parámetro que nadie lee se muestra bloqueado con su motivo, para que la
 * pantalla no prometa un cambio que no ocurre.
 */
export interface ParametroCxc {
  clave: string;
  valor: string;
  descripcion: string;
  actualizado_en: string;
  actualizado_por: string;
  editable: boolean;
  /** Dónde lo usa el motor. Vacío si todavía no lo usa nadie. */
  leido_por: string;
  /** Qué falta para que sirva (solo en los bloqueados). */
  nota: string;
  tipo: "entero" | "monto" | "fecha_opcional" | "opciones" | "";
  opciones: string[] | null;
}

export interface TramoConfig {
  codigo: string;
  etiqueta: string;
  dias_min: number;
  dias_max: number;
  orden: number;
  prob_recuperacion: string;
  estrategia: string;
  canal_sugerido: string;
  /** Cuántos contratos caen HOY en este tramo: sin eso, cambiar la probabilidad es a ciegas. */
  contratos: number;
  vencido: string;
}

export interface FormaPagoConfig {
  id: string;
  nombre: string;
  factor_recuperacion: string;
  /** Lo que el canal se lleva antes de repartirle al vendedor, en porcentaje. */
  descuento_pct: string;
  dias_arranque_esperado: number;
  es_asociacion: boolean;
  es_domiciliado: boolean;
  activa: boolean;
  contratos: number;
}

export interface SedeConfig {
  id: string;
  nombre: string;
  razon_social: string;
  plaza: string;
  activa: boolean;
  contratos: number;
  usuarios: number;
}

export interface UsuarioSedes {
  usuario_id: string;
  nombre: string;
  email: string;
  rol: string;
  /** Su rol ve TODA la cartera: asignarle sedes no lo limita. */
  ve_todas_sedes: boolean;
  /** Sin cxc.ver no entra al módulo: asignarle sedes no sirve de nada. */
  puede_ver_cxc: boolean;
  sede_ids: string[];
}

export interface ConfigCxc {
  parametros: ParametroCxc[];
  tramos: TramoConfig[];
  formas_pago: FormaPagoConfig[];
  sedes: SedeConfig[];
  usuarios: UsuarioSedes[];
}

export interface CambioTramo {
  prob_recuperacion?: string;
  estrategia?: string;
  canal_sugerido?: string;
  dias_min?: number;
  dias_max?: number;
}

export const configCxcApi = {
  cargar(): Promise<ConfigCxc> {
    return apiFetch<ConfigCxc>("/cxc/parametros", { method: "GET" });
  },
  /** Upsert de las claves mandadas. Si una está mal, el servidor rechaza el lote completo. */
  guardarParametros(valores: Record<string, string>): Promise<{ cambiados: number }> {
    return apiFetch<{ cambiados: number }>("/cxc/parametros", { method: "PUT", json: { valores } });
  },
  actualizarTramo(codigo: string, cambio: CambioTramo): Promise<void> {
    return apiFetch<void>(`/cxc/tramos/${encodeURIComponent(codigo)}`, { method: "PATCH", json: cambio });
  },
  actualizarFormaPago(
    id: string,
    cambio: { factor_recuperacion?: string; descuento_pct?: string; dias_arranque_esperado?: number },
  ): Promise<void> {
    return apiFetch<void>(`/cxc/formas-pago/${id}`, { method: "PATCH", json: cambio });
  },
  crearSede(nombre: string, plaza?: string): Promise<SedeConfig> {
    return apiFetch<SedeConfig>("/cxc/sedes", { method: "POST", json: { nombre, plaza: plaza ?? "" } });
  },
  actualizarSede(id: string, cambio: { nombre?: string; activa?: boolean }): Promise<void> {
    return apiFetch<void>(`/cxc/sedes/${id}`, { method: "PATCH", json: cambio });
  },
  /** Lista COMPLETA de sedes del usuario: lo que no va, se le quita. */
  asignarSedes(usuarioId: string, sedeIds: string[]): Promise<{ sedes: number }> {
    return apiFetch<{ sedes: number }>(`/cxc/usuarios/${usuarioId}/sedes`, {
      method: "PUT",
      json: { sede_ids: sedeIds },
    });
  },
};

// ─────────── Planillas de asociación: conciliación contra el depósito ───────────

/** Un depósito bancario ya vinculado a una planilla. */
export interface MovimientoVinculado {
  id: string;
  fecha: string;
  descripcion: string;
  monto: string;
  cuenta: string;
  banco: string;
  /**
   * Falso cuando el movimiento quedó excluido del cuadre (típicamente una importación duplicada
   * que ya se revirtió). La fila SE SIGUE MOSTRANDO porque el vínculo lo hizo una persona y es la
   * evidencia de lo que pasó, pero su monto ya no suma en «Depositado». Hay que pintarlo: si la
   * fila se ve y el total no la incluye sin decir por qué, el operador vuelve a vincular otro
   * crédito para «arreglarlo» y recrea el error que la corrección acababa de deshacer.
   */
  incluido: boolean;
}

/**
 * Un crédito de Bancos que PODRÍA ser el depósito de esta planilla.
 *
 * El operador elige, el sistema no adivina: con los datos reales de la empresa la
 * descripción del banco casi nunca dice de qué asociación es («TEF DE:ASOCIACION
 * SOLIDARISTA»), así que emparejar solo por nombre daría por conciliada a la equivocada.
 */
export interface CandidatoDeposito extends MovimientoVinculado {
  clasificacion: string;
  /** El monto es igual a lo que falta por conciliar: la señal más fuerte. */
  calza_monto: boolean;
  /** La descripción menciona el nombre de la asociación. */
  nombra_la_asociacion: boolean;
  diferencia: string;
}

/** La planilla de una asociación en un período, con los TRES montos. */
export interface PlanillaDetalle {
  id: string;
  asociacion_id: string;
  asociacion: string;
  periodo: string;
  referencia: string;
  nota: string;
  esperado: string;
  registrado: string;
  depositado: string;
  estado: string;
  movimientos: MovimientoVinculado[];
  creado_en: string;
}

export const planillasApi = {
  ficha(asociacionId: string, periodo: string): Promise<PlanillaDetalle> {
    return apiFetch<PlanillaDetalle>(`/cxc/asociaciones/${asociacionId}/planilla`, {
      method: "GET",
      query: { periodo },
    });
  },
  /** Registra que llegó la planilla, con la referencia del comprobante del correo. */
  abrir(asociacionId: string, periodo: string, referencia: string, nota = ""): Promise<PlanillaDetalle> {
    return apiFetch<PlanillaDetalle>(`/cxc/asociaciones/${asociacionId}/planilla`, {
      method: "POST",
      json: { periodo, referencia, nota },
    });
  },
  candidatos(planillaId: string): Promise<CandidatoDeposito[]> {
    return apiFetch<CandidatoDeposito[]>(`/cxc/planillas/${planillaId}/candidatos`, { method: "GET" });
  },
  vincular(planillaId: string, movimientoId: string): Promise<PlanillaDetalle> {
    return apiFetch<PlanillaDetalle>(`/cxc/planillas/${planillaId}/depositos`, {
      method: "POST",
      json: { movimiento_id: movimientoId },
    });
  },
  desvincular(planillaId: string, movimientoId: string): Promise<PlanillaDetalle> {
    return apiFetch<PlanillaDetalle>(`/cxc/planillas/${planillaId}/depositos/${movimientoId}`, {
      method: "DELETE",
    });
  },
};

// ─────────── Notas de crédito: bajar deuda sin que entre plata ───────────

/**
 * Una nota de crédito. Las autoriza el supervisor de piso y NO tienen tope de monto, así que
 * el control es otro: motivo obligatorio con contenido, consecutivo propio, y anulación que
 * devuelve los cargos a su saldo en vez de borrar el documento.
 */
export interface NotaCredito {
  id: string;
  /** NC-000001, por empresa y sin huecos. */
  consecutivo: string;
  contrato: string;
  cliente: string;
  fecha: string;
  monto: string;
  motivo: string;
  estado: "APLICADA" | "ANULADA";
  aplicaciones: AplicacionCobro[];
  /** La parte que no encontró cargos abiertos: se informa, no se rechaza. */
  sin_aplicar: string;
  creada_por: string;
  creada_en: string;
  anulada_por: string;
  anulada_en: string;
  anulacion_motivo: string;
}

/** Con autorización sin tope, este resumen ES el control. */
export interface ResumenNotas {
  notas: number;
  monto: string;
  anuladas: number;
  /** Quién condonó cuánto: la pregunta de una auditoría. */
  por_usuario: { usuario: string; notas: number; monto: string }[];
}

export interface ListaNotas {
  resumen: ResumenNotas;
  items: NotaCredito[];
  total: number;
}

export interface NuevaNota {
  contrato: string;
  /** Si viene, la nota va a ESE cargo; si no, al más viejo (FIFO). */
  cargo_id?: string;
  fecha?: string;
  monto: string;
  motivo: string;
}

export const notasApi = {
  listar(filtros: { contrato?: string; desde?: string; hasta?: string; incluir_anuladas?: boolean }): Promise<ListaNotas> {
    return apiFetch<ListaNotas>("/cxc/notas-credito", { method: "GET", query: { ...filtros } });
  },
  emitir(nota: NuevaNota): Promise<NotaCredito> {
    return apiFetch<NotaCredito>("/cxc/notas-credito", { method: "POST", json: nota });
  },
  /** No borra: marca la nota y devuelve los cargos a su saldo con su antigüedad original. */
  anular(id: string, motivo: string): Promise<{ ok: boolean }> {
    return apiFetch<{ ok: boolean }>(`/cxc/notas-credito/${id}/anular`, { method: "POST", json: { motivo } });
  },
};

// ─── Suspensión por mora: 18 MESES, o su equivalencia según la modalidad ───

/**
 * Estado de la mora de un contrato. Las dos medidas van juntas a propósito: los MESES son la
 * regla («18 meses o su equivalencia») y las CUOTAS son el hecho concreto que el operador le
 * dice al cliente. Con un quincenal los dos números son distintos —18 cuotas son 9 meses— y
 * mostrar solo uno haría imposible explicar la decisión.
 */
export interface EstadoSuspension {
  contrato: string;
  estado: string;
  cuotas_vencidas: number;
  meses_mora: string;
  modalidad: string;
  /** Cuántos meses cubre una cuota de este contrato: 1 mensual, 0,5 quincenal, 12 anual. */
  meses_por_cuota: string;
  tope_meses: number;
  /** A cuántas cuotas de ESTE contrato equivale el tope. */
  cuotas_equivalentes: string;
  /** Llegó al tope. El sistema NO suspende solo: lo decide una persona con su motivo. */
  para_suspender: boolean;
  saldo: string;
  suspendido_en: string;
  suspendido_por: string;
  motivo_suspension: string;
  cuotas_al_suspender: number;
  meses_al_suspender: string;
}

export const suspensionApi = {
  estado(numero: string): Promise<EstadoSuspension> {
    return apiFetch<EstadoSuspension>(`/cxc/contratos/${encodeURIComponent(numero)}/suspension`, {
      method: "GET",
    });
  },
  suspender(numero: string, motivo: string): Promise<EstadoSuspension> {
    return apiFetch<EstadoSuspension>(`/cxc/contratos/${encodeURIComponent(numero)}/suspender`, {
      method: "POST",
      json: { motivo },
    });
  },
  reactivar(numero: string, motivo: string): Promise<EstadoSuspension> {
    return apiFetch<EstadoSuspension>(`/cxc/contratos/${encodeURIComponent(numero)}/reactivar`, {
      method: "POST",
      json: { motivo },
    });
  },
};

// ─────────────── Arreglos de pago: 1-3-6-9, y las excepciones ───────────────

/** Una cuota del plan. La 0 es la prima, si hubo. */
export interface CuotaArreglo {
  numero: number;
  vence_en: string;
  monto: string;
  vencida: boolean;
  /** El acumulado pagado alcanzó a cubrirla. Se deriva, no se marca. */
  cubierta: boolean;
}

/**
 * Un arreglo de pago. NO reescribe los cargos: es un plan ENCIMA de la deuda, así que la mora,
 * el tramo y la regla de los 18 meses no se borran por firmarlo. El cumplimiento se deriva de
 * los cobros y se mide acumulado.
 */
export interface Arreglo {
  id: string;
  consecutivo: string;
  contrato: string;
  cliente: string;
  sede: string;
  estado: "AL_DIA" | "EN_MORA" | "CUMPLIDO" | "QUEBRADO" | "ANULADO";
  monto_arreglo: string;
  prima: string;
  plazo_cuotas: number;
  /** El plazo no estaba entre los estándar: lo autorizó el supervisor de piso. */
  es_excepcion: boolean;
  pagado: string;
  /** Lo que a hoy debía haber pagado según el plan. */
  esperado_a_hoy: string;
  atraso: string;
  falta: string;
  cuotas_cubiertas: number;
  proxima_cuota: string;
  proximo_monto: string;
  saldo_al_pactar: string;
  vencido_al_pactar: string;
  meses_mora_al_pactar: string;
  cuotas: CuotaArreglo[];
  observaciones: string;
  autorizado_por: string;
  autorizacion_motivo: string;
  creado_por: string;
  creado_en: string;
  quebrado_por: string;
  quebrado_en: string;
  quebranto_motivo: string;
  anulado_por: string;
  anulado_en: string;
  anulacion_motivo: string;
}

export interface ResumenArreglos {
  arreglos: number;
  pactado: string;
  pagado: string;
  al_dia: number;
  en_mora: number;
  cumplidos: number;
  quebrados: number;
  anulados: number;
  /** Con autorización sin tope, el acumulado de excepciones ES el control. */
  excepciones: number;
  atraso_total: string;
}

/** Lo que la pantalla necesita para no ofrecer un plazo que el servidor va a rechazar. */
export interface PlazosDeArreglo {
  estandar: number[];
  maximo: number;
  puede_excepcion: boolean;
}

export interface ListaArreglos {
  resumen: ResumenArreglos;
  items: Arreglo[];
  total: number;
  plazos: PlazosDeArreglo;
}

export interface NuevoArreglo {
  contrato: string;
  /** Vacío = todo lo vencido, que es el caso normal. */
  monto?: string;
  prima?: string;
  prima_fecha?: string;
  plazo_cuotas: number;
  primera_cuota?: string;
  observaciones?: string;
  /** Obligatorio si el plazo no es estándar. */
  motivo_autorizacion?: string;
}

export const arreglosApi = {
  listar(filtros: {
    contrato?: string;
    estado?: string;
    excepciones?: boolean;
    page?: number;
    page_size?: number;
  }): Promise<ListaArreglos> {
    return apiFetch<ListaArreglos>("/cxc/arreglos", { method: "GET", query: { ...filtros } });
  },
  detalle(id: string): Promise<Arreglo> {
    return apiFetch<Arreglo>(`/cxc/arreglos/${id}`, { method: "GET" });
  },
  pactar(a: NuevoArreglo): Promise<Arreglo> {
    return apiFetch<Arreglo>("/cxc/arreglos", { method: "POST", json: a });
  },
  /** Declara el incumplimiento: el contrato pasa a cartera morosa. */
  quebrar(id: string, motivo: string): Promise<Arreglo> {
    return apiFetch<Arreglo>(`/cxc/arreglos/${id}/quebrar`, { method: "POST", json: { motivo } });
  },
  /** El arreglo que no debió existir. NO marca incumplimiento ni manda a cartera morosa. */
  anular(id: string, motivo: string): Promise<Arreglo> {
    return apiFetch<Arreglo>(`/cxc/arreglos/${id}/anular`, { method: "POST", json: { motivo } });
  },
};

// ───────── Contacto preventivo: avisar ANTES de que la cuota se venza ─────────

/**
 * Un contrato al que hay que avisarle antes del vencimiento. Es el universo que la cola de
 * cobro excluye a propósito, y son conjuntos disjuntos: ningún contrato sale en las dos, así
 * que nadie recibe dos llamadas contradictorias el mismo día.
 */
export interface FilaPreventiva {
  contrato_id: string;
  numero: string;
  cliente: string;
  documento: string;
  telefonos: string;
  correos: string;
  sede: string;
  forma_pago: string;
  asociacion: string;
  modalidad: string;
  saldo: string;
  proxima_cuota: string;
  proximo_monto: string;
  dias_para_vencer: number;
  /** POR_VENCER | TARJETA: dice qué hay que decirle al cliente. */
  motivo: string;
  tarjeta_vence: string;
  ultima_gestion: string;
  gestiones: number;
  /** A un domiciliado el aviso es distinto: que tenga fondos, no que pague. */
  domiciliado: boolean;
}

export interface ResumenPreventivo {
  contratos: number;
  monto: string;
  por_vencer: number;
  tarjetas: number;
  /** Sin teléfono ni correo: un aviso preventivo sin canal no se puede dar. */
  sin_contactar: number;
  /** La ventana en días que se está usando, para que la pantalla no la adivine. */
  dias: number;
}

export interface ListaPreventiva {
  resumen: ResumenPreventivo;
  items: FilaPreventiva[];
  total: number;
}

export const preventivoApi = {
  listar(filtros: {
    sede_id?: string;
    motivo?: string;
    q?: string;
    page?: number;
    page_size?: number;
  }): Promise<ListaPreventiva> {
    return apiFetch<ListaPreventiva>("/cxc/preventivo", { method: "GET", query: { ...filtros } });
  },
};

/** Qué se puede rehacer de los cargos y qué no. */
export interface RegeneracionPlan {
  total: number;
  /** Los que se pueden rehacer: sin pagos aplicados, sin notas de crédito y sin factura. */
  borrables: number;
  /** Los que NO se tocan porque algo cuelga de ellos. Si es > 0, la corrección queda a medias. */
  se_conservan: number;
  monto_borrable: string;
}

export interface RegeneracionHecha {
  borrados: number;
  creados: number;
  plan: PlanCargos;
}

/**
 * Lo que rindió una cartera en un mes. La fórmula es de la Jefatura de Cobros (22-dic-2026):
 * monto pagado / suma de las cuotas de los contratos cobrables, y contratos cobrados sobre
 * contratos cobrables. Cuenta todo el dinero del mes, esté adelantado, atrasado o moroso.
 */
export interface EfectividadGestor {
  /** Vacío con nombre «Sin asignar»: los contratos que todavía no tienen dueño. */
  gestor_id: string;
  gestor: string;
  contratos_cobrables: number;
  meta: string;
  contratos_cobrados: number;
  cobrado: string;
  /** Porcentaje con un decimal. VACÍO cuando no hay meta: sin cartera no hay efectividad. */
  efectividad_monto: string;
  efectividad_contratos: string;
  /** Contratos sin cuota declarada: no se pueden medir, y su dinero no entra al porcentaje. */
  no_medibles: number;
  cobrado_no_medible: string;
}

/** Todo el dinero que entró en el mes, partido en tres, para que la suma cierre contra el banco. */
export interface ConciliacionMes {
  total_entro: string;
  cobros: number;
  /** Lo que entró por contratos CON cuota: el numerador de la efectividad. */
  en_medicion: string;
  /** Entró por contratos sin cuota: dinero real, sin meta contra la cual medirlo. */
  fuera_por_sin_cuota: string;
  /** Cobros que no se pegaron a ningún contrato: no son de ningún gestor. */
  sin_identificar: string;
  cobros_sin_identificar: number;
}

/** La cartera completa, partida en lo que se puede medir y lo que no. */
export interface UniversoContratos {
  total: number;
  cobrables: number;
  no_cobrables: number;
  pagaron: number;
  no_pagaron: number;
  no_cobrables_que_pagaron: number;
}

/** Lo que rindió un tramo de mora. El tramo se mide AL EMPEZAR el mes, no hoy. */
export interface EfectividadTramo {
  /** La fila del total de la empresa. No se deduce del gestor vacío: «sin asignar» también lo trae. */
  es_total: boolean;
  gestor_id: string;
  codigo: string;
  etiqueta: string;
  orden: number;
  contratos_cobrables: number;
  meta: string;
  contratos_cobrados: number;
  cobrado: string;
  efectividad_monto: string;
  efectividad_contratos: string;
}

/** Un movimiento de tramo a tramo entre dos cortes. */
export interface MovimientoTramo {
  desde_codigo: string;
  desde_etiqueta: string;
  desde_orden: number;
  hasta_codigo: string;
  hasta_etiqueta: string;
  hasta_orden: number;
  contratos: number;
  /** "mejoro" | "igual" | "empeoro". Lo decide el servidor: la pantalla no reordena tramos. */
  movimiento: string;
}

/**
 * Si la cartera sanó o se deterioró de un mes al siguiente (roll rate).
 *
 * Mide algo que la efectividad no ve: se puede cobrar mucho y terminar el mes peor que como se
 * empezó. Los contratos sin cuotas generadas quedan en `sin_medir` y NO en «se mantuvieron»:
 * darlos por estables sería inventar estabilidad.
 */
export interface ResumenRollRate {
  mejoraron: number;
  se_mantuvieron: number;
  empeoraron: number;
  sin_medir: number;
  detalle: MovimientoTramo[];
}

export interface ReporteEfectividad {
  periodo: string;
  items: EfectividadGestor[];
  total: EfectividadGestor;
  /** Los meses que de verdad tienen pagos cargados: el selector ofrece eso y no un rango inventado. */
  meses_con_pagos: string[];
  conciliacion: ConciliacionMes;
  universo: UniversoContratos;
  por_tramo: EfectividadTramo[];
  roll_rate: ResumenRollRate;
}

// ─────────────────────────────────────────────────────────────────────────────────────────
// EL DINERO QUE ENTRÓ Y NO TIENE DUEÑO
// ─────────────────────────────────────────────────────────────────────────────────────────

/** Un contrato del archivo de pagos que la cartera no tiene. */
export interface ContratoSinDueno {
  numero: string;
  cobros: number;
  monto: string;
  desde: string;
  hasta: string;
  causa: string;
  /** Si los dos números contiguos están vivos: entonces es un hueco en la numeración. */
  vecinos_vivos: boolean;
  canal: string;
  asociacion: string;
}

export interface GrupoSinDueno {
  causa: string;
  etiqueta: string;
  contratos: number;
  cobros: number;
  monto: string;
}

export interface SerieCartera {
  prefijo: string;
  contratos: number;
  desde: string;
  hasta: string;
}

export interface DiagnosticoSinIdentificar {
  cobros: number;
  monto: string;
  contratos: number;
  con_vecinos_vivos: number;
  series: SerieCartera[];
  grupos: GrupoSinDueno[];
  lista: ContratoSinDueno[];
}

/** Cuántas cuotas lleva pagadas una venta. `cuotas: -1` es el tramo «4 o más». */
export interface TramoDeCuotas {
  cuotas: number;
  etiqueta: string;
  ventas: number;
  aportado: string;
}

/**
 * Cómo va lo que colocó: lo cobrado contra lo colocado, en monto y en cantidad de ventas.
 *
 * `exigible` es lo que de verdad vencía en el período, que puede ser mucho menos que la cuota
 * colocada: una venta del 28 no tiene nada que pagar ese mes.
 */
export interface ComoVaLoColocado {
  ventas: number;
  cuota_colocada: string;
  recaudado_en_periodo: string;
  total_aportado: string;
  no_cobrado: string;
  ventas_sin_cobrar: number;
  exigible: string;
  no_cobrado_exigible: string;
  tramos: TramoDeCuotas[];
}

/** Lo que le tocaría a una persona por el período, con la regla que se le aplicó. */
export interface ComisionDeVendedor {
  vendedor_id: string;
  nombre: string;
  participacion_pct: string;
  cuotas_reconocidas: number;
  de_donde_sale: string;
  entro: string;
  reconocible: string;
  descontado: string;
  le_toca: string;
  /** La parte que se puede pagar sin revisar nada más. */
  le_toca_cierto: string;
  por_revisar: string;
}

/**
 * La planilla del período.
 *
 * `total_cierto` es con lo que se arma un pago: deja fuera las ventas anteriores al primer
 * cobro cargado, donde el sistema no sabe cuántas cuotas ya se habían pagado.
 */
export interface ComisionesDelPeriodo {
  desde: string;
  hasta: string;
  vendedores: ComisionDeVendedor[];
  total_entro: string;
  total_reconocible: string;
  total_descontado: string;
  total_le_toca: string;
  total_cierto: string;
  total_por_revisar: string;
  desde_cuando_hay_cobros: string;
}

/** Una persona del catálogo de vendedores, con lo suficiente para decidir su equipo. */
export interface VendedorDelCatalogo {
  id: string;
  nombre: string;
  categoria_id: string;
  categoria_nombre: string;
  contratos: number;
  /** AAAA-MM-DD, vacío si nunca colocó. */
  ultima_venta: string;
  activo: boolean;
  /** El día en que dejó la empresa, vacío si sigue. Es la fecha hasta la que comisiona. */
  fecha_salida: string;
}

/** Un contrato de un tramo, con lo que lleva pagado. */
export interface VentaDelTramo {
  contrato_id: string;
  numero: string;
  cliente: string;
  cuota: string;
  aportado: string;
  cuotas_pagadas: number;
  fecha_inicial: string;
  ultimo_pago: string;
  forma_pago: string;
  vendedor: string;
}

/** Una asociación con lo que cobra por recaudar. */
export interface AsociacionConComision {
  id: string;
  nombre: string;
  /** Vacío = sin declarar: hereda la de su forma de pago. "0" = declarada, no cobra. */
  comision_pct: string;
  contratos: number;
  /** Lo que heredaría hoy si no tuviera la suya. Viene calculado del servidor. */
  hereda_de: string;
  activa: boolean;
}

/** Lo que se aplicaría al repartir la plata que quedó a favor. */
export interface PlanReaplicacion {
  contratos: number;
  a_favor: string;
  deuda: string;
  se_aplicaria: string;
}

export interface ReaplicacionHecha {
  contratos: number;
  cobros: number;
  cargos: number;
  aplicado: string;
}

/** Una fila del cuadro de comisiones del gestor de cobros. */
export interface ComisionDeGestor {
  gestor_id: string;
  nombre: string;
  contratos: number;
  cobros: number;
  recuperado: string;
  del_vencido: string;
  pct: string;
  le_toca: string;
}

export interface ComisionesDeGestores {
  desde: string;
  hasta: string;
  /** Vacío = no hay porcentaje declarado y el cuadro informa sin pagar. */
  pct: string;
  gestores: ComisionDeGestor[];
  total_recuperado: string;
  total_del_vencido: string;
  total_le_toca: string;
  /** Plata que entró en contratos sin gestor: no comisiona y va fuera del total. */
  sin_gestor: string;
}

/** Un contrato dentro de la comisión de un vendedor. */
export interface FilaDeComision {
  numero: string;
  cliente: string;
  fecha_inicial: string;
  cuota: string;
  /** Cuota × las cuotas que cuentan: todo lo que ese contrato puede comisionar en su vida. */
  tope: string;
  /** Cuánto del tope estaba consumido al empezar el período. */
  ya_llevaba: string;
  entro: string;
  cuenta: string;
  le_toca: string;
  /** VENTA_NUEVA · CRUZA_EL_TOPE · YA_ES_FLUJO */
  por_que: string;
}

export interface ComisionDetallada {
  vendedor_id: string;
  nombre: string;
  desde: string;
  hasta: string;
  participacion_pct: string;
  cuotas_reconocidas: number;
  filas: FilaDeComision[];
  total_entro: string;
  total_cuenta: string;
  total_le_toca: string;
  /** Lo que entró y NO comisiona: la cifra que explica la diferencia. */
  total_flujo: string;
}
