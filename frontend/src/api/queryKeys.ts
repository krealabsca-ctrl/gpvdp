/**
 * Fábrica central de query keys para TanStack Query.
 *
 * Regla del proyecto (gpvdp-data-layer): las keys de datos de empresa van
 * SIEMPRE namespaced por empresa activa, para que cambiar de empresa segregue
 * la caché y nunca se mezclen datos entre empresas.
 *
 * `me` y `empresas` son a nivel de usuario (no de empresa), así que no llevan
 * empresaId.
 */
export const queryKeys = {
  // Nivel usuario.
  me: () => ["me"] as const,
  empresas: () => ["empresas"] as const,

  /**
   * Vista consolidada del grupo. Cruza empresas, así que el dato NO depende de la empresa activa
   * —depende del usuario y del período—. Igual lleva empresaId, y por dos razones: el permiso
   * `grupo.ver` se concede por empresa (cambiar de empresa puede quitar el acceso), y la regla del
   * proyecto es que ninguna clave de datos viva fuera del namespace de la empresa activa.
   */
  grupo: {
    resumen: (empresaId: string, periodo: string) => ["grupo", empresaId, "resumen", periodo] as const,
    raiz: (empresaId: string) => ["grupo", empresaId] as const,
  },

  /**
   * Ratios del ciclo de efectivo. Cruzan CxC y CxP, así que tienen su propia raíz: invalidar
   * «bancos» no tiene por qué recalcularlos, y cobrar una factura de CxC sí.
   */
  ratios: {
    raiz: (empresaId: string) => ["ratios", empresaId] as const,
    ciclo: (empresaId: string, meses: number) => ["ratios", empresaId, "ciclo", meses] as const,
    drivers: (empresaId: string, dimension: string, meses: number) =>
      ["ratios", empresaId, "drivers", dimension, meses] as const,
  },

  /**
   * Flujo de caja a 13 semanas. Cruza bancos, CxP, CxC y nómina, así que no vive bajo ninguno:
   * tiene su propia raíz. La política va aparte del flujo porque se invalidan juntas pero se
   * piden por separado —la pantalla de política no necesita recalcular trece semanas—.
   */
  flujoCaja: {
    raiz: (empresaId: string) => ["flujoCaja", empresaId] as const,
    flujo: (empresaId: string, moneda: string) =>
      ["flujoCaja", empresaId, "flujo", moneda] as const,
    politica: (empresaId: string, moneda: string) =>
      ["flujoCaja", empresaId, "politica", moneda] as const,
  },

  // Nivel empresa — módulo Bancos (Fase 1). Todas namespaced por empresaId.
  bancos: {
    /** Raíz para invalidación amplia (invalida todo el módulo de la empresa). */
    raiz: (empresaId: string) => ["bancos", empresaId] as const,

    cuentas: (empresaId: string, incluirInactivas = false) =>
      ["bancos", empresaId, "cuentas", incluirInactivas] as const,
    /** Formatos de banco configurables (mig 0108). */
    formatos: (empresaId: string) => ["bancos", empresaId, "formatos"] as const,
    conceptos: (empresaId: string, ambito?: string) =>
      ["bancos", empresaId, "conceptos", ambito ?? "todos"] as const,
    conceptosRaiz: (empresaId: string) => ["bancos", empresaId, "conceptos"] as const,
    clasificaciones: (empresaId: string, ambito?: string) =>
      ["bancos", empresaId, "clasificaciones", ambito ?? "todos"] as const,
    clasificacionesRaiz: (empresaId: string) =>
      ["bancos", empresaId, "clasificaciones"] as const,
    reglas: (empresaId: string) => ["bancos", empresaId, "reglas"] as const,

    // Consulta por segmento (mig 0077). El alcance cuelga del prefijo del catálogo a propósito:
    // marcar quién consulta una partida es editar el catálogo, y así una invalidación del catálogo
    // refresca las dos cosas sin tener que acordarse.
    alcanceConsulta: (empresaId: string) => ["bancos", empresaId, "catalogo-consulta"] as const,
    /**
     * La familia de «Mi partida» lleva la empresa SEGUNDA (`["bancos", empresaId, "mi-segmento", …]`,
     * la regla del proyecto): así `raiz` la invalida por prefijo, y `miSegmentoRaiz` sigue siendo
     * prefijo de la vista y de «Mis avisos». Se movieron las tres juntas a propósito: si solo
     * «Mis avisos» cambiara de orden, dejaría de colgar de `miSegmentoRaiz` y avisar ya no la
     * refrescaría.
     *
     * `filtros` lleva la vista, la página y el tamaño: cada combinación es otra consulta.
     */
    miSegmento: (empresaId: string, filtros?: unknown) =>
      ["bancos", empresaId, "mi-segmento", filtros ?? null] as const,
    /**
     * «Mis avisos» cuelga de la MISMA raíz a propósito: avisar (o que resuelvan un aviso) ya
     * invalida `miSegmentoRaiz`, y así la lista de avisos se refresca junto con la fila.
     */
    misAvisos: (empresaId: string, page: number, pageSize: number) =>
      ["bancos", empresaId, "mi-segmento", "mis-avisos", page, pageSize] as const,
    miSegmentoRaiz: (empresaId: string) => ["bancos", empresaId, "mi-segmento"] as const,
    reportesSegmentacion: (empresaId: string, soloPendientes: boolean) =>
      ["bancos", empresaId, "reportes-segmentacion", soloPendientes] as const,
    reportesSegmentacionRaiz: (empresaId: string) =>
      ["bancos", empresaId, "reportes-segmentacion"] as const,
    bancosCatalogo: (empresaId: string, incluirInactivos = false) =>
      ["bancos", empresaId, "catalogo-bancos", incluirInactivos] as const,

    movimientos: (empresaId: string, filtros?: unknown) =>
      ["bancos", empresaId, "movimientos", filtros ?? null] as const,
    /**
     * Resumen de la selección: cuelga del MISMO prefijo que los movimientos a propósito,
     * para que cualquier invalidación de la hoja de trabajo (clasificar, reclasificar,
     * emparejar) refresque también el encabezado sin tener que acordarse de hacerlo.
     */
    resumenSeleccion: (empresaId: string, agrupar: string, filtros?: unknown) =>
      ["bancos", empresaId, "movimientos", "resumen", agrupar, filtros ?? null] as const,
    /** Prefijo para invalidar TODOS los listados de movimientos sin importar filtros. */
    movimientosRaiz: (empresaId: string) =>
      ["bancos", empresaId, "movimientos"] as const,

    cuadre: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "cuadre", periodo] as const,
    // Comparte el prefijo ["bancos","cuadre",empresaId] para que las invalidaciones
    // del cuadre lo refresquen sin cambios extra.
    cuadreArbol: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "cuadre", "arbol", periodo] as const,
    dashboard: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "dashboard", periodo] as const,

    propuestas: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "propuestas", periodo] as const,

    resumenClasif: (empresaId: string, periodo?: string) =>
      ["bancos", empresaId, "resumen-clasif", periodo ?? "todo"] as const,

    // Patrones: comparten prefijo con el resumen de clasificación para invalidarse juntos
    // cuando se crea una regla (crear una regla cambia lo que queda sin clasificar).
    patrones: (empresaId: string, periodo?: string) =>
      ["bancos", empresaId, "resumen-clasif", "patrones", periodo ?? "todo"] as const,

    // Tesorería (Tanda 1): saldo diario, checklist de carga y conciliación mensual.
    tesoreria: (empresaId: string, fecha: string) =>
      ["bancos", empresaId, "tesoreria", fecha] as const,
    /** Prefijo para invalidar la tesorería de cualquier fecha tras capturar o congelar. */
    tesoreriaRaiz: (empresaId: string) => ["bancos", empresaId, "tesoreria"] as const,
    carga: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "carga", periodo] as const,
    conciliacion: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "conciliacion", periodo] as const,
    conciliacionRaiz: (empresaId: string) => ["bancos", empresaId, "conciliacion"] as const,

    // Proyecciones (Fase C).
    proyeccion: (empresaId: string, periodo: string, metodo: string, metaPct: string) =>
      ["bancos", empresaId, "proyeccion", periodo, metodo, metaPct] as const,
    escenarios: (empresaId: string, periodo?: string) =>
      ["bancos", empresaId, "escenarios", periodo ?? "todos"] as const,
    /** El flujo esperado de los próximos meses, estimado por patrón histórico. */
    flujoProyectado: (empresaId: string, desde: string, hasta: string, meses: number) =>
      ["bancos", empresaId, "flujo-proyectado", desde, hasta, meses] as const,
    escenariosRaiz: (empresaId: string) => ["bancos", empresaId, "escenarios"] as const,

    // Análisis visual (Fase B) — comparten prefijo con dashboard para invalidación.
    serieMensual: (empresaId: string, hasta: string) =>
      ["bancos", empresaId, "dashboard", "serie", hasta] as const,
    calendario: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "dashboard", "calendario", periodo] as const,
    /** Control presupuestario: comparte prefijo con dashboard para invalidarse junto. */
    control: (empresaId: string, desde: string, hasta: string, agruparPor: string) =>
      ["bancos", empresaId, "dashboard", "control", desde, hasta, agruparPor] as const,
    /** El catálogo de gerencias y los umbrales de la empresa (mig 0130). */
    gerencias: (empresaId: string, soloActivas: boolean) =>
      ["bancos", empresaId, "gerencias", soloActivas] as const,
    politicaPresupuesto: (empresaId: string) =>
      ["bancos", empresaId, "politica-presupuesto"] as const,
    partidasDimension: (empresaId: string, desde: string, hasta: string, agruparPor: string, id: string) =>
      ["bancos", empresaId, "dashboard", "control-partidas", desde, hasta, agruparPor, id] as const,
    presupuesto: (empresaId: string, desde: string, hasta: string) =>
      ["bancos", empresaId, "presupuesto", desde, hasta] as const,
    presupuestoRaiz: (empresaId: string) => ["bancos", empresaId, "presupuesto"] as const,
    /**
     * Quién tocó el presupuesto (15-dic-2026). Cuelga de `presupuestoRaiz` a propósito: guardar o
     * borrar un monto ya invalida esa raíz, así que el historial se refresca solo con el mismo
     * acto que lo alimenta. Una clave aparte se quedaría mostrando una lista vieja justo después
     * del cambio que la persona acaba de hacer.
     */
    auditoriaPresupuesto: (empresaId: string, departamentoId: string, limite: number) =>
      ["bancos", empresaId, "presupuesto", "auditoria", departamentoId, limite] as const,
    /**
     * Presupuesto de INGRESO (mig 0116). Cuelgan de «bancos» y no de «presupuesto» a propósito:
     * guardar una meta de ingreso invalida la raíz del módulo, y con ella el control de gasto y
     * el resultado presupuestado, que son las tres vistas del mismo cambio.
     */
    controlIngreso: (empresaId: string, desde: string, hasta: string) =>
      ["bancos", empresaId, "control-ingreso", desde, hasta] as const,
    resultadoPresupuestado: (empresaId: string, desde: string, hasta: string) =>
      ["bancos", empresaId, "resultado-presupuestado", desde, hasta] as const,
    /**
     * Outlook del año: la tercera columna. Por año, no por rango.
     *
     * El recorte va EN LA CLAVE: sin él, pedir el gasto de Mercadeo devolvería lo que quedó en
     * caché del total de la empresa, con el nombre del área encima.
     */
    outlook: (empresaId: string, anio: number, departamentoId = "", gerenciaId = "") =>
      ["bancos", empresaId, "outlook", anio, departamentoId, gerenciaId] as const,
    sedes: (empresaId: string, incluirInactivas: boolean) =>
      ["bancos", empresaId, "catalogo", "sedes", incluirInactivas] as const,
    sedesRaiz: (empresaId: string) => ["bancos", empresaId, "catalogo", "sedes"] as const,
    departamentosBancos: (empresaId: string, incluirInactivos = false) =>
      ["bancos", empresaId, "catalogo", "departamentos", incluirInactivos] as const,
    departamentosBancosRaiz: (empresaId: string) =>
      ["bancos", empresaId, "catalogo", "departamentos"] as const,
    /** Análisis de partidas en el tiempo: cambia con el rango. */
    // `comparar` va EN LA CLAVE: con la comparación anual la respuesta trae columnas que sin
    // ella no existen, así que son dos consultas distintas y no la misma con más datos.
    analisisPartidas: (empresaId: string, desde: string, hasta: string, comparar: boolean) =>
      ["bancos", empresaId, "dashboard", "partidas", desde, hasta, comparar] as const,
    /**
     * Día a día por partida. Las clasificaciones van EN LA CLAVE: cambiar la selección es otra
     * consulta, no la misma con otros datos, y sin esto la pantalla mostraría la serie anterior.
     */
    analisisPartidasDiario: (empresaId: string, desde: string, hasta: string, clasifs: string[]) =>
      ["bancos", empresaId, "analisis-partidas-diario", desde, hasta, clasifs.join(",")] as const,
    cuentasResumen: (empresaId: string, periodo: string) =>
      ["bancos", empresaId, "dashboard", "cuentas", periodo] as const,
    /** Prefijo para invalidar el resumen sin importar el período. */
    resumenClasifRaiz: (empresaId: string) =>
      ["bancos", empresaId, "resumen-clasif"] as const,

    tipoCambio: (empresaId: string, anio: number, mes: number) =>
      ["bancos", empresaId, "tipo-cambio", anio, mes] as const,

    periodo: (empresaId: string, anio: number, mes: number) =>
      ["bancos", empresaId, "periodo", anio, mes] as const,

    preview: (empresaId: string, importacionId: string) =>
      ["bancos", empresaId, "preview", importacionId] as const,

    /**
     * «Cargas hechas» (mig 0085). La empresa va SEGUNDA, como en «Mi partida»: así
     * `importacionesRaiz` invalida el listado con CUALQUIER filtro y página por coincidencia de
     * prefijo, que es lo que hace falta después de revertir o de deshacer —la fila cambia de estado
     * y el botón cambia de sentido, y dejarla con el estado viejo invita a apretar dos veces—.
     */
    importaciones: (empresaId: string, filtros?: unknown) =>
      ["bancos", empresaId, "importaciones", filtros ?? null] as const,
    importacionesRaiz: (empresaId: string) => ["bancos", empresaId, "importaciones"] as const,

    // Fase D
    parametros: (empresaId: string) => ["bancos", empresaId, "parametros"] as const,
    ultimoSync: (empresaId: string) => ["bancos", empresaId, "ultimo-sync"] as const,
  },

  // Nivel empresa — módulo CxP (Fase 2). Todas namespaced por empresaId.
  cxc: {
    /**
     * La empresa va SEGUNDA en todas las claves de CxC, no tercera: TanStack Query calza
     * por PREFIJO, así que solo con este orden `raiz` invalida de verdad el módulo entero.
     * Con la empresa en tercer lugar, `["cxc", empresaId]` no calzaba con
     * `["cxc","cobros",empresaId,…]` y las invalidaciones no hacían nada — el saldo seguía
     * mostrando la deuda vieja después de aplicar un cobro.
     */
    raiz: (empresaId: string) => ["cxc", empresaId] as const,

    catalogos: (empresaId: string, filtros?: unknown) =>
      ["cxc", empresaId, "catalogos", filtros ?? {}] as const,
    catalogosRaiz: (empresaId: string) => ["cxc", empresaId, "catalogos"] as const,
    gestores: (empresaId: string, periodo: string) =>
      ["cxc", empresaId, "gestores", periodo] as const,
    arrastre: (empresaId: string | undefined, vendedorID: string, periodo: string) =>
      ["cxc", empresaId, "arrastre", vendedorID, periodo] as const,
    categoriasVendedor: (empresaId: string | undefined) =>
      ["cxc", empresaId, "categorias-vendedor"] as const,
    indicadoresVendedor: (empresaId: string | undefined) =>
      ["cxc", empresaId, "indicadores-vendedor"] as const,
    vendedores: (empresaId: string, periodo: string, f: unknown) =>
      ["cxc", empresaId, "vendedores", periodo, f] as const,
    ventasDelTramo: (empresaId: string, nombre: string, periodo: string, cuotas: number) =>
      ["cxc", empresaId, "vendedores", "tramo", nombre, periodo, cuotas] as const,
    comisionesAsociaciones: (empresaId: string) =>
      ["cxc", empresaId, "asociaciones", "comisiones"] as const,
    catalogoVendedores: (empresaId: string) =>
      ["cxc", empresaId, "vendedores", "catalogo"] as const,
    comisionesVendedores: (empresaId: string, periodo: string) =>
      ["cxc", empresaId, "vendedores", "comisiones", periodo] as const,
    vendedorHistorial: (empresaId: string, nombre: string, periodo: string) =>
      ["cxc", empresaId, "vendedor-historial", nombre, periodo] as const,
    contratos: (empresaId: string, filtros?: unknown) =>
      ["cxc", empresaId, "contratos", filtros ?? null] as const,
    contrato: (empresaId: string, numero: string, soloAbiertos: boolean) =>
      ["cxc", empresaId, "contrato", numero, soloAbiertos] as const,
    planCargos: (empresaId: string, desde: string, hasta: string) =>
      ["cxc", empresaId, "plan-cargos", desde, hasta] as const,
    cobros: (empresaId: string, filtros?: unknown) =>
      ["cxc", empresaId, "cobros", filtros ?? null] as const,
    sinIdentificar: (empresaId: string) => ["cxc", empresaId, "sin-identificar"] as const,
    asociaciones: (empresaId: string, periodo: string) =>
      ["cxc", empresaId, "asociaciones", periodo] as const,
    cola: (empresaId: string, filtros?: unknown) =>
      ["cxc", empresaId, "cola", filtros ?? null] as const,
    catalogosGestion: (empresaId: string) => ["cxc", empresaId, "catalogos-gestion"] as const,
    gestiones: (empresaId: string, numero: string) => ["cxc", empresaId, "gestiones", numero] as const,
    config: (empresaId: string) => ["cxc", empresaId, "config"] as const,
    planilla: (empresaId: string, asociacionId: string, periodo: string) =>
      ["cxc", empresaId, "planilla", asociacionId, periodo] as const,
    candidatos: (empresaId: string, planillaId: string) =>
      ["cxc", empresaId, "planilla-candidatos", planillaId] as const,
    notas: (empresaId: string, filtros?: unknown) =>
      ["cxc", empresaId, "notas-credito", filtros ?? null] as const,
    suspension: (empresaId: string, numero: string) =>
      ["cxc", empresaId, "suspension", numero] as const,
    arreglos: (empresaId: string, filtros?: unknown) =>
      ["cxc", empresaId, "arreglos", filtros ?? null] as const,
    preventivo: (empresaId: string, filtros?: unknown) =>
      ["cxc", empresaId, "preventivo", filtros ?? null] as const,
  },

  cxp: {
    /**
     * La empresa va SEGUNDA en todas las claves de CxP, igual que en CxC. TanStack Query calza
     * por PREFIJO: con el recurso en segundo lugar, `["cxp", empresaId]` no calzaba con
     * `["cxp","lotes",empresaId]` y las 12 mutaciones que invalidaban esta raíz **no refrescaban
     * nada**. Se veía al aprobar un corte: el lote seguía diciendo «esperando a la gerencia»
     * hasta que alguien apretaba F5 (reportado el 18-dic-2026 desde el servidor de la oficina).
     * El módulo arrastró dos convenciones un tiempo y se parcheó invalidando `["cxp"]` a secas
     * —todas las empresas—; ya no hace falta. `queryKeys.test.ts` lo fija para los dos módulos.
     */
    raiz: (empresaId: string) => ["cxp", empresaId] as const,

    proveedores: (empresaId: string, filtros?: unknown) =>
      ["cxp", empresaId, "proveedores", filtros ?? null] as const,
    /** Prefijo para invalidar TODOS los listados paginados de proveedores. */
    proveedoresRaiz: (empresaId: string) => ["cxp", empresaId, "proveedores"] as const,
    /** Lista completa de proveedores (para selects). */
    proveedoresTodos: (empresaId: string) => ["cxp", empresaId, "proveedores-todos"] as const,
    proveedor: (empresaId: string, id: string) =>
      ["cxp", empresaId, "proveedor", id] as const,
    /** Proveedores que declaran «contado» en sus comprobantes (marcado del convenio en lote). */
    candidatosConvenio: (empresaId: string, soloPendientes: boolean) =>
      ["cxp", empresaId, "candidatos-convenio", soloPendientes] as const,
    candidatosConvenioRaiz: (empresaId: string) =>
      ["cxp", empresaId, "candidatos-convenio"] as const,
    departamentos: (empresaId: string, soloActivos: boolean) =>
      ["cxp", empresaId, "departamentos", soloActivos] as const,

    // El arqueo de excepción (hallazgo 3.1): lo declarado pagado que el banco no debitó.
    arqueo: (empresaId: string) => ["cxp", empresaId, "arqueo"] as const,

    repetidos: (empresaId: string) => ["cxp", empresaId, "repetidos"] as const,

    documentos: (empresaId: string, filtros?: unknown) =>
      ["cxp", empresaId, "documentos", filtros ?? null] as const,
    /** Prefijo para invalidar TODOS los listados de documentos (cualquier filtro). */
    documentosRaiz: (empresaId: string) => ["cxp", empresaId, "documentos"] as const,
    documento: (empresaId: string, id: string) =>
      ["cxp", empresaId, "documento", id] as const,
    /**
     * Bitácora de envíos del comprobante (mig 0084). Cuelga del prefijo del DOCUMENTO a propósito:
     * adjuntar, reemplazar o enviar ya invalidan `documento`, y con esta clave debajo la bitácora
     * se refresca sola. Sin eso, después de un envío fallido la pantalla seguiría mostrando la
     * lista vieja —sin la fila del error, que es justo la que hay que leer—.
     */
    enviosComprobante: (empresaId: string, id: string) =>
      ["cxp", empresaId, "documento", id, "comprobante-envios"] as const,
    historial: (empresaId: string, id: string) =>
      ["cxp", empresaId, "historial", id] as const,
    /** El período va en la clave: cambiar el selector global refetchea el tablero. */
    dashboard: (empresaId: string, periodo: string) =>
      ["cxp", empresaId, "dashboard", periodo] as const,
    /** Prefijo para invalidar el tablero de CUALQUIER período tras una mutación. */
    dashboardRaiz: (empresaId: string) => ["cxp", empresaId, "dashboard"] as const,
    bandeja: (empresaId: string) => ["cxp", empresaId, "bandeja"] as const,

    /**
     * Recepción de facturas por buzón (mig 0081). El filtro va al final, así que
     * `recepcionesRaiz` invalida la bandeja con CUALQUIER filtro por coincidencia de prefijo.
     */
    recepciones: (empresaId: string, filtros?: unknown) =>
      ["cxp", empresaId, "recepciones", filtros ?? null] as const,
    recepcionesRaiz: (empresaId: string) => ["cxp", empresaId, "recepciones"] as const,
    fuentes: (empresaId: string) => ["cxp", empresaId, "fuentes"] as const,
    /** El visor de un comprobante. El XML es inmutable, así que esto no caduca. */
    comprobanteRecepcion: (empresaId: string, id: string) =>
      ["cxp", empresaId, "recepcion-comprobante", id] as const,
    subclasificaciones: (empresaId: string, clasificacionId: string) =>
      ["cxp", empresaId, "subclasificaciones", clasificacionId] as const,
    subclasificacionesRaiz: (empresaId: string) => ["cxp", empresaId, "subclasificaciones"] as const,
    lotes: (empresaId: string) => ["cxp", empresaId, "lotes"] as const,
    /** Cuadro de lo marcado como «de Contabilidad» (proveedores, conceptos, clasificaciones). */
    marcasContabilidad: (empresaId: string) => ["cxp", empresaId, "marcas-contabilidad"] as const,
    /** Umbrales de la validación por riesgo (desde qué monto/desvío el área tiene que confirmar). */
    /** Proveedores sin cuenta IBAN: la lista de quién no se puede pagar todavía. */
    sinIBAN: (empresaId: string) => ["cxp", empresaId, "sin-iban"] as const,
    parametrosValidacion: (empresaId: string) => ["cxp", empresaId, "parametros-validacion"] as const,
    /**
     * Responsabilidades mensuales (mig 0082). Como en recepciones, el filtro/período va AL FINAL
     * para que la clave raíz invalide todas las variantes por coincidencia de prefijo: cerrar un
     * mes tiene que refrescar la lista del mes, el resumen y «las mías» de una sola vez.
     */
    responsabilidades: (empresaId: string, filtros?: unknown) =>
      ["cxp", empresaId, "responsabilidades", filtros ?? null] as const,
    responsabilidadesRaiz: (empresaId: string) => ["cxp", empresaId, "responsabilidades"] as const,
    responsabilidad: (empresaId: string, id: string) => ["cxp", empresaId, "responsabilidad", id] as const,
    mesResponsabilidades: (empresaId: string, periodo: string) =>
      ["cxp", empresaId, "responsabilidades-mes", periodo] as const,
    mesResponsabilidadesRaiz: (empresaId: string) => ["cxp", empresaId, "responsabilidades-mes"] as const,
    misResponsabilidades: (empresaId: string, periodo: string) =>
      ["cxp", empresaId, "responsabilidades-mias", periodo] as const,
    misResponsabilidadesRaiz: (empresaId: string) => ["cxp", empresaId, "responsabilidades-mias"] as const,
    planDelMes: (empresaId: string, periodo: string) =>
      ["cxp", empresaId, "responsabilidades-plan", periodo] as const,
    planDelMesRaiz: (empresaId: string) => ["cxp", empresaId, "responsabilidades-plan"] as const,
    bitacoraPeriodo: (empresaId: string, id: string) =>
      ["cxp", empresaId, "responsabilidades-bitacora", id] as const,
    bitacoraPeriodoRaiz: (empresaId: string) => ["cxp", empresaId, "responsabilidades-bitacora"] as const,
    /**
     * El calendario de días hábiles (mig 0143). Lleva empresa aunque los feriados del país no la
     * tengan: la respuesta MEZCLA los nacionales con los propios de la empresa, así que cambiar
     * de empresa cambia la lista.
     */
    feriados: (empresaId: string) => ["cxp", empresaId, "feriados"] as const,
    recordatorios: (empresaId: string) => ["cxp", empresaId, "recordatorios"] as const,
    aperturaAutomatica: (empresaId: string) => ["cxp", empresaId, "apertura-automatica"] as const,
  },

  /**
   * Configuración administrativa de la empresa (módulo Configuración).
   *
   * La empresa va SEGUNDA: `configRaiz` invalida por prefijo todo lo del módulo, que es lo que hace
   * falta cuando una pantalla de acá cambia algo que otra muestra.
   */
  // Nivel empresa — módulo Contabilidad (mig 0109, Fase 1).
  conta: {
    raiz: (empresaId: string) => ["conta", empresaId] as const,
    /** El plan de cuentas, como árbol. */
    plan: (empresaId: string, soloActivas: boolean) =>
      ["conta", empresaId, "plan", soloActivas] as const,
    /** La lista plana, que es lo que necesita un selector de cuenta. */
    cuentasPlanas: (empresaId: string) => ["conta", empresaId, "cuentas-planas"] as const,
    /**
     * El mapeo partida → cuenta (mig 0110, Fase 2), con su cobertura.
     *
     * Cuelga de la misma raíz que el plan a propósito: borrar o apagar una cuenta cambia lo que
     * el mapeo puede mostrar, y `conta.raiz` invalida las dos cosas de una vez.
     */
    mapeo: (empresaId: string, pendientes: boolean, conMovimientos: boolean) =>
      ["conta", empresaId, "mapeo", pendientes, conMovimientos] as const,
    /** El enlace cuenta bancaria → cuenta contable (mig 0111), con su cobertura. */
    bancos: (empresaId: string) => ["conta", empresaId, "bancos"] as const,
    /** El libro diario. El filtro entero va en la clave: cada rango es otra consulta. */
    diario: (empresaId: string, filtro: Record<string, string | number>) =>
      ["conta", empresaId, "diario", filtro] as const,
    asiento: (empresaId: string, id: string) => ["conta", empresaId, "asiento", id] as const,
    /** El mayor de una cuenta en un rango. */
    mayor: (empresaId: string, cuentaId: string, desde: string, hasta: string) =>
      ["conta", empresaId, "mayor", cuentaId, desde, hasta] as const,
    /** Qué pasaría al generar los asientos de un período. */
    generacion: (empresaId: string, periodo: string) =>
      ["conta", empresaId, "generacion", periodo] as const,
    /** El balance de comprobación de un rango. */
    balance: (empresaId: string, desde: string, hasta: string) =>
      ["conta", empresaId, "balance", desde, hasta] as const,
    /** Los meses con su estado de cierre. */
    periodos: (empresaId: string) => ["conta", empresaId, "periodos"] as const,
  },

  config: {
    raiz: (empresaId: string) => ["config", empresaId] as const,
    /** Desde qué buzón manda esta empresa (mig 0084). */
    correoSaliente: (empresaId: string) => ["config", empresaId, "correo-saliente"] as const,
    /** Los errores internos registrados (mig 0107). */
    incidentes: (empresaId: string, filtros?: unknown) =>
      ["config", empresaId, "incidentes", filtros ?? null] as const,
    resumenIncidentes: (empresaId: string) => ["config", empresaId, "incidentes-resumen"] as const,
  },

  // Nivel empresa — módulo RRHH / Nómina (Fase 3).
  rrhh: {
    /** Raíz para invalidación amplia del módulo RRHH de la empresa. */
    raiz: (empresaId: string) => ["rrhh", empresaId] as const,

    dashboard: (empresaId: string, anio: number, mes: number) =>
      ["rrhh", empresaId, "dashboard", anio, mes] as const,
    /** Estudio de costo de planilla: el rango va en la clave, no la empresa sola. */
    costoPlanilla: (empresaId: string, desde: string, hasta: string) =>
      ["rrhh", empresaId, "costo-planilla", desde, hasta] as const,
    empleados: (empresaId: string, filtros?: unknown) =>
      ["rrhh", empresaId, "empleados", filtros ?? null] as const,
    /** Prefijo para invalidar TODOS los listados de empleados (cualquier filtro). */
    empleadosRaiz: (empresaId: string) => ["rrhh", empresaId, "empleados"] as const,
    empleado: (empresaId: string, id: string) => ["rrhh", empresaId, "empleado", id] as const,
    deducciones: (empresaId: string, empleadoId: string) =>
      ["rrhh", empresaId, "deducciones", empleadoId] as const,
    parametros: (empresaId: string, anio: number) =>
      ["rrhh", empresaId, "parametros", anio] as const,
    conceptos: (empresaId: string) => ["rrhh", empresaId, "conceptos"] as const,
    corridas: (empresaId: string, anio: number) => ["rrhh", empresaId, "corridas", anio] as const,
    /** Prefijo para invalidar los listados de corridas de todos los años. */
    corridasRaiz: (empresaId: string) => ["rrhh", empresaId, "corridas"] as const,
    corrida: (empresaId: string, id: string) => ["rrhh", empresaId, "corrida", id] as const,
    finiquitos: (empresaId: string) => ["rrhh", empresaId, "finiquitos"] as const,
    finiquito: (empresaId: string, id: string) => ["rrhh", empresaId, "finiquito", id] as const,
    provisiones: (empresaId: string, anio: number) => ["rrhh", empresaId, "provisiones", anio] as const,
    incapacidades: (empresaId: string, anio: number, mes: number) =>
      ["rrhh", empresaId, "incapacidades", anio, mes] as const,
    /** Prefijo para invalidar los listados de incapacidades de cualquier período. */
    incapacidadesRaiz: (empresaId: string) => ["rrhh", empresaId, "incapacidades"] as const,
    saldosVacaciones: (empresaId: string, anio: number) =>
      ["rrhh", empresaId, "saldos-vacaciones", anio] as const,
    saldosVacacionesRaiz: (empresaId: string) => ["rrhh", empresaId, "saldos-vacaciones"] as const,
    vacaciones: (empresaId: string, empleadoId?: string) =>
      ["rrhh", empresaId, "vacaciones", empleadoId ?? "todas"] as const,
    vacacionesRaiz: (empresaId: string) => ["rrhh", empresaId, "vacaciones"] as const,
  },

  /**
   * Inventario. La empresa va SIEMPRE en tercera posición, después del módulo y el recurso, para
   * que la clave raíz de cada recurso invalide por prefijo.
   *
   * `existenciasRaiz` es el prefijo que hay que invalidar tras CUALQUIER movimiento: una entrada,
   * un servicio, un traslado o un ajuste cambian lo que hay, y dejar la pantalla con el número
   * viejo hace pensar que la operación no se guardó.
   */
  precios: {
    insumos: (empresaId: string, filtro: string) =>
      ["precios", "insumos", empresaId, filtro] as const,
    insumosRaiz: (empresaId: string) => ["precios", "insumos", empresaId] as const,
    historial: (empresaId: string, insumoId: string) =>
      ["precios", "historial", empresaId, insumoId] as const,
    historialRaiz: (empresaId: string) => ["precios", "historial", empresaId] as const,
    planes: (empresaId: string) => ["precios", "planes", empresaId] as const,
    planesRaiz: (empresaId: string) => ["precios", "planes", empresaId] as const,
    costeo: (empresaId: string, planId: string, fecha: string) =>
      ["precios", "costeo", empresaId, planId, fecha] as const,
    costeoRaiz: (empresaId: string) => ["precios", "costeo", empresaId] as const,
    drivers: (empresaId: string, periodo: string) =>
      ["precios", "drivers", empresaId, periodo] as const,
    driversRaiz: (empresaId: string) => ["precios", "drivers", empresaId] as const,
    reparto: (empresaId: string, desde: string, hasta: string) =>
      ["precios", "reparto", empresaId, desde, hasta] as const,
    repartoRaiz: (empresaId: string) => ["precios", "reparto", empresaId] as const,
    absorcion: (empresaId: string, planId: string, desde: string, hasta: string) =>
      ["precios", "absorcion", empresaId, planId, desde, hasta] as const,
    absorcionRaiz: (empresaId: string) => ["precios", "absorcion", empresaId] as const,
    comisiones: (empresaId: string) => ["precios", "comisiones", empresaId] as const,
    comisionesRaiz: (empresaId: string) => ["precios", "comisiones", empresaId] as const,
    vendedores: (empresaId: string) => ["precios", "vendedores", empresaId] as const,
    comisionDelPlan: (empresaId: string, planId: string, vendedor: string, fecha: string) =>
      ["precios", "comisionPlan", empresaId, planId, vendedor, fecha] as const,
  },
  inventario: {
    categorias: (empresaId: string, incluirInactivas: boolean) =>
      ["inventario", "categorias", empresaId, incluirInactivas] as const,
    categoriasRaiz: (empresaId: string) => ["inventario", "categorias", empresaId] as const,
    articulos: (empresaId: string, filtro: string) =>
      ["inventario", "articulos", empresaId, filtro] as const,
    articulosRaiz: (empresaId: string) => ["inventario", "articulos", empresaId] as const,
    niveles: (empresaId: string, articuloId: string) =>
      ["inventario", "niveles", empresaId, articuloId] as const,
    nivelesRaiz: (empresaId: string) => ["inventario", "niveles", empresaId] as const,
    existencias: (empresaId: string, filtro: string) =>
      ["inventario", "existencias", empresaId, filtro] as const,
    existenciasRaiz: (empresaId: string) => ["inventario", "existencias", empresaId] as const,
    unidades: (empresaId: string, filtro: string) =>
      ["inventario", "unidades", empresaId, filtro] as const,
    unidadesRaiz: (empresaId: string) => ["inventario", "unidades", empresaId] as const,
    movimientos: (empresaId: string, filtro: string) =>
      ["inventario", "movimientos", empresaId, filtro] as const,
    movimientosRaiz: (empresaId: string) => ["inventario", "movimientos", empresaId] as const,
    servicios: (empresaId: string, desde: string, hasta: string) =>
      ["inventario", "servicios", empresaId, desde, hasta] as const,
    serviciosRaiz: (empresaId: string) => ["inventario", "servicios", empresaId] as const,
    traslados: (empresaId: string, estado: string) =>
      ["inventario", "traslados", empresaId, estado] as const,
    trasladosRaiz: (empresaId: string) => ["inventario", "traslados", empresaId] as const,
    reposicion: (empresaId: string, sedeId: string, semanas: number) =>
      ["inventario", "reposicion", empresaId, sedeId, semanas] as const,
    reposicionRaiz: (empresaId: string) => ["inventario", "reposicion", empresaId] as const,
    rotacion: (empresaId: string, desde: string, hasta: string) =>
      ["inventario", "rotacion", empresaId, desde, hasta] as const,
    rotacionRaiz: (empresaId: string) => ["inventario", "rotacion", empresaId] as const,
    conteos: (empresaId: string, estado: string, sedeId: string) =>
      ["inventario", "conteos", empresaId, estado, sedeId] as const,
    conteosRaiz: (empresaId: string) => ["inventario", "conteos", empresaId] as const,
    conteo: (empresaId: string, id: string) => ["inventario", "conteo", empresaId, id] as const,
    conteoRaiz: (empresaId: string) => ["inventario", "conteo", empresaId] as const,
    planConteo: (empresaId: string) => ["inventario", "plan-conteo", empresaId] as const,
    consignacion: (empresaId: string, filtro: unknown) =>
      ["inventario", "consignacion", empresaId, filtro] as const,
    consignacionRaiz: (empresaId: string) => ["inventario", "consignacion", empresaId] as const,
    candidatasConciliacion: (empresaId: string, unidadId: string) =>
      ["inventario", "consignacion-candidatas", empresaId, unidadId] as const,
  },
} as const;
