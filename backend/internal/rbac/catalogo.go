// Package rbac implementa el control de acceso por permiso × rol × empresa ([T3]).
// El token sigue llevando solo el rol; la autorización resuelve rol→permisos por
// request con caché corto, de modo que editar la matriz surte efecto casi en vivo.
package rbac

// RolAdmin es el superusuario: SIEMPRE tiene todos los permisos (bypass de la matriz),
// para que nadie se auto-bloquee al editar. Decisión del usuario (2026-07-16).
const RolAdmin = "ADMIN"

// PermisoDef es una entrada del catálogo de permisos.
type PermisoDef struct {
	Codigo      string
	Modulo      string
	Nombre      string
	Descripcion string
	Critico     bool
}

// Catalogo es el catálogo COMPLETO de permisos, derivado de los endpoints reales.
// El orden define el orden de despliegue en la matriz.
var Catalogo = []PermisoDef{
	// Bancos
	// ── Lectura de Bancos: base + una por pantalla ───────────────────────────
	//
	// Antes `bancos.ver` abría de una sola vez las diez pantallas de lectura del módulo. Eso hacía
	// imposible lo que el negocio pidió el 2026-09-02: darle a la tesorera la captura de saldos sin
	// mostrarle el EBITDA, el presupuesto y las proyecciones de la empresa.
	//
	// Ahora `bancos.ver` es la ENTRADA: deja leer los catálogos de referencia (cuentas, conceptos,
	// clasificaciones, bancos, departamentos, parámetros y el estado del período), que toda pantalla
	// necesita y que no revelan cifras. Cada pantalla con cifras pide además su propio permiso.
	{"bancos.ver", "Bancos", "Entrar a Bancos (catálogos)", "Leer cuentas, conceptos, clasificaciones y el estado del período. NO alcanza para ver movimientos ni cifras: cada pantalla pide su propio permiso", false},
	{"bancos.ver_clasificar", "Bancos", "Ver la bandeja de clasificación", "Movimientos, reglas, patrones y traslados propuestos (lectura)", false},
	{"bancos.ver_dashboard", "Bancos", "Ver el dashboard y el cuadre", "KPIs del período, cuadre, serie mensual, calendario y resumen por cuenta", false},
	{"bancos.ver_analisis", "Reportes", "Ver análisis y tendencias", "Cada partida contra su propia historia", false},
	{"bancos.ver_control", "Presupuestos", "Ver control y presupuesto", "Gasto por departamento y sede contra el presupuesto", false},
	{"bancos.ver_proyecciones", "Presupuestos", "Ver proyecciones", "Escenarios de cierre de mes", false},
	// Gerencias y umbrales (mig 0130). Son dos permisos y no uno: armar el organigrama es trabajo
	// de administración, mientras que fijar a partir de qué porcentaje se da por excedida un área
	// es una decisión de Finanzas o del GG sobre toda la empresa.
	{"bancos.gerencias", "Presupuestos", "Administrar gerencias", "Crear gerencias y decidir qué departamentos suben a cada una", false},
	{"bancos.politica_presupuesto", "Presupuestos", "Fijar los umbrales del presupuesto", "A partir de qué porcentaje se avisa y a partir de cuál se da por excedida un área", false},
	// CARGAR EL PRESUPUESTO SE SEPARÓ DE `bancos.ajustes` (mig 0138, 15-dic-2026).
	//
	// Vivía bajo el permiso de los parámetros de conciliación, cuya etiqueta decía «Tolerancia de
	// traslado y parámetros» y no mencionaba el presupuesto. Quien repartía permisos no podía
	// saber lo que estaba dando: tildarlo para que alguien ajustara la tolerancia de traslado le
	// entregaba de paso el poder de reescribir el presupuesto del año de toda la empresa.
	//
	// `critico`: declarar cuánto puede gastar cada área durante un año es una política sobre toda
	// la empresa, del mismo tamaño que la política de caja o los parámetros de CxP. No es un
	// ajuste de operación.
	{"bancos.cargar_presupuesto", "Presupuestos", "Cargar el presupuesto", "Declarar y borrar el presupuesto de gasto por área y las metas de ingreso, por mes o por un año entero", true},
	{"bancos.ver_tc", "Tesorería", "Ver tipo de cambio", "Estado del TC del mes y última sincronización", false},
	{"bancos.ver_saldos", "Tesorería", "Ver saldos diarios", "Saldo por cuenta y día y el checklist de carga (tesorería)", false},
	{"bancos.ver_conciliacion", "Tesorería", "Ver actas de conciliación", "El acta mensual de cada cuenta y sus partidas en tránsito", false},
	// Consulta por SEGMENTO. No entra en LecturaBancosCompleta a propósito: no es una pantalla más
	// del módulo, es la única pantalla de los roles que no tienen el módulo. El permiso dice qué
	// pantalla; el alcance (rol × clasificación, mig 0077) dice cuáles filas.
	{"bancos.ver_mi_segmento", "Bancos", "Consultar mi segmento de bancos", "Ver SOLO los créditos de las partidas asignadas al rol, y avisar cuando alguno quedó mal segmentado. No abre ninguna otra pantalla de Bancos", false},
	// Alcance por USUARIO (mig 0124), no por rol: lo pidió así el Director Financiero. El permiso
	// solo no abre nada — sin filas en `departamento_validador` la pantalla no muestra una línea.
	{"bancos.ver_mi_presupuesto", "Presupuestos", "Ver el presupuesto de mi área", "El gasto del mes contra el presupuesto, SOLO de las áreas donde la persona está declarada como responsable. No da acceso a Bancos ni a los movimientos.", false},
	// Separado del de gasto: «en algunos casos aplica solo para gastos, en otras ingresos también».
	{"bancos.ver_mi_ingreso", "Presupuestos", "Ver el ingreso de mis partidas", "Lo que entró en las partidas de ingreso asignadas a la persona, contra la meta. No da acceso a Bancos ni a los movimientos.", false},
	{"bancos.importar", "Bancos", "Importar estados de cuenta", "Subir, previsualizar y confirmar archivos del banco", false},
	// Revertir una CARGA entera (mig 0085). Aparte de `bancos.importar` a propósito: importar es el
	// trabajo diario de la auxiliar, sacar millones de los libros no lo es. Decisión del Director
	// Financiero: la reversa la pueden hacer «solo el Admin o el Financiero».
	//
	// Va acá además de en la migración porque `EnsureDefaults` no reparte permisos nuevos a una
	// empresa que ya tiene matriz configurada: la migración lo da a las empresas que YA existen y
	// este catálogo es lo que hace que una empresa NUEVA nazca con él (DIRECTOR_FINANCIERO lo hereda
	// porque su matriz es `codigos()`; ADMIN, por el bypass).
	{"bancos.revertir_importacion", "Bancos", "Revertir una carga del banco", "Sacar de los libros TODOS los movimientos que trajo una importación equivocada (y volver a ponerlos), con motivo. No borra nada", true},
	// La misma autoridad a escala de UNA fila (mig 0093). Existe porque `incluido` tenía un solo
	// escritor —la reversa de la carga entera— y un duplicado suelto obligaba a tirar abajo la
	// importación completa.
	{"bancos.excluir_movimiento", "Bancos", "Sacar un movimiento de los libros", "Excluir un movimiento suelto —un duplicado del banco— sin revertir toda la carga, con motivo y reversible. No borra nada", true},
	// Dividir reparte la ATRIBUCIÓN de un movimiento sin tocar el hecho bancario (mig 0094). No se
	// cuelga de `bancos.clasificar`: clasificar es decir a qué partida va un movimiento; dividir es
	// decidir que son DOS hechos contables.
	{"bancos.dividir_movimiento", "Bancos", "Dividir un movimiento entre partidas", "Separar parte de un movimiento a otra clasificación (un proyecto especial dentro del recibo de luz). La suma de las partes siempre da lo que trajo el banco", true},
	{"bancos.clasificar", "Bancos", "Clasificar movimientos", "Clasificar y reclasificar (individual y masivo)", false},
	{"bancos.reglas", "Bancos", "Gestionar reglas del motor", "Crear, editar, pausar y eliminar reglas", false},
	{"bancos.catalogo", "Bancos", "Gestionar catálogo", "Conceptos, clasificaciones, bancos, cuentas y visibilidad CxP", false},
	{"bancos.tc_registrar", "Bancos", "Registrar / sincronizar TC", "Cargar cotización manual y disparar sync BCCR", false},
	{"bancos.tc_congelar", "Bancos", "Congelar tipo de cambio", "Fija el TC del mes (inmutable)", true},
	{"bancos.traslados", "Bancos", "Emparejar traslados", "Emparejar y desemparejar traslados y overnight", false},
	{"bancos.saldos", "Bancos", "Capturar saldos diarios", "Registrar el saldo de cada cuenta bancaria del día (tesorería)", false},
	{"bancos.conciliar", "Bancos", "Conciliar cuentas bancarias", "Registrar partidas en tránsito y FIRMAR el acta de conciliación del mes (habilita el cierre)", true},
	{"bancos.saldos_revisar", "Bancos", "Revisar y congelar saldos del día", "Dirección Financiera aprueba el saldo capturado; congelado, nadie lo edita sin descongelarlo", true},
	{"bancos.exportar", "Bancos", "Exportar reportes", "Descargar .xlsx de movimientos y cuadre", false},
	{"bancos.cerrar_periodo", "Bancos", "Cerrar período", "Cierra el mes contable", true},
	// Lo que queda después de la mig 0138: la tolerancia de traslado, y nada más. La etiqueta
	// vieja decía «Tolerancia de traslado y parámetros» mientras el permiso abría además la carga
	// del presupuesto del año; ahora dice exactamente lo que da.
	{"bancos.ajustes", "Bancos", "Editar la tolerancia de traslado", "Con cuánta diferencia entre sus dos patas el sistema da por emparejado un traslado. NO incluye cargar el presupuesto: eso es «Cargar el presupuesto»", false},
	// La política de caja es DECISIÓN, no lectura: declara cuánto se destina por semana a pagar
	// cartera atrasada, y es lo que produce la curva del flujo a 13 semanas. Ver esa curva cuesta
	// `bancos.ver_proyecciones`; mover el supuesto que la genera cuesta este, y por eso no entra
	// en LecturaBancosCompleta.
	{"bancos.politica_caja", "Bancos", "Definir la política de caja", "Cuánto se destina por semana a pagar cartera atrasada y cuál es el saldo mínimo operativo", true},
	// Cuentas por pagar
	{"cxp.ver", "Cuentas por pagar", "Ver CxP", "Bandeja y proveedores (lectura)", false},
	{"cxp.ver_todo", "Cuentas por pagar", "Ver todas las áreas", "Ve las facturas de TODOS los departamentos; sin este permiso el usuario solo ve las de su(s) área(s) asignada(s)", false},
	{"cxp.dashboard", "Cuentas por pagar", "Ver dashboard de CxP", "KPIs y tablero del proceso de cuentas por pagar", false},
	{"cxp.cartera_abierta", "Cuentas por pagar", "Ver la cartera abierta completa", "TODO lo que la empresa debe, sin importar la fase ni el departamento (dato sensible: es la deuda total)", true},
	{"cxp.gasto", "Cuentas por pagar", "Analizar el gasto por ítem", "Qué se compra, a qué precio y a cuántos proveedores, según el detalle (CABYS) del XML de cada factura", false},
	{"cxp.clasificar", "Cuentas por pagar", "Clasificar / priorizar facturas", "Segmentar gasto, tipo y prioridad", false},
	{"cxp.revisar", "Cuentas por pagar", "Revisar facturas", "Marcar como revisadas. Incluye liquidar viáticos (sin pago)", false},
	// Sacar una factura del flujo NO es revisarla, y antes estaba recortado por código de rol —lo
	// que dejaba fuera a todo rol a medida (mig 0079). `critico`: se deja de deber una factura.
	{"cxp.anular", "Cuentas por pagar", "Denegar y anular facturas", "Sacar la factura del flujo de pago, con motivo", true},
	// El resultado del banco sobre un lote ya enviado: rebotó o se reintenta.
	{"cxp.resultado_pago", "Cuentas por pagar", "Registrar el resultado del banco", "Marcar un pago como rebotado o reintentarlo", true},
	{"cxp.aprobar", "Cuentas por pagar", "Aprobar facturas", "Aprobación según matriz de montos", true},
	// CRÍTICO y SEPARADO de `cxp.tesoreria` a propósito (mig 0123): quien arma el corte no puede
	// aprobarlo. Esa separación es la razón de ser del paso; con un solo permiso para las dos
	// cosas, el control no existe. Va acá además de en la migración porque `EnsureDefaults` no
	// reparte permisos nuevos a una empresa que ya tiene su matriz configurada.
	{"cxp.aprobar_lote", "Cuentas por pagar", "Aprobar el corte de pago", "Revisar el cronograma de un corte y aprobarlo, devolverlo o sacarle facturas. Sin esta aprobación no se puede bajar el archivo del banco.", true},
	// CRÍTICO: levanta la única barrera que queda contra el doble pago de una factura que pudo
	// haberse pagado ya por caja chica. Exige motivo y queda registrado quién lo hizo.
	{"cxp.liberar_pago", "Cuentas por pagar", "Liberar una factura de contado para pagarla por banco", "El emisor la declaró de contado y nació bloqueada. Liberarla afirma que NO se pagó por caja chica ni tarjeta.", true},
	{"cxp.reabrir_lote", "Cuentas por pagar", "Reabrir un lote de pago ya cerrado", "El corte congela el contenido del lote. Reabrirlo afirma que ese corte no estaba terminado; exige motivo y queda registrado.", true},
	{"cxp.cobrar_saldo", "Cuentas por pagar", "Mandar a cobrar el saldo de una factura pagada en parte", "Devuelve al circuito de pago lo que quedó debiendo. Si la diferencia era una nota de crédito o una retención, volver a cobrarla le paga de más al proveedor.", true},
	{"cxp.tesoreria", "Cuentas por pagar", "Programar y pagar", "Programar, generar lote/macro, pagar y conciliar", true},
	{"cxp.comprobante", "Cuentas por pagar", "Gestionar comprobantes", "Adjuntar y enviar el comprobante al proveedor", false},
	{"cxp.proveedores", "Cuentas por pagar", "Gestionar proveedores", "Crear, editar y desactivar proveedores", false},
	{"cxp.importar", "Cuentas por pagar", "Importar facturación", "Cargar el Excel de facturación electrónica o los XML de los comprobantes", false},
	{"cxp.recepcion", "Cuentas por pagar", "Ver la recepción de facturas", "Bandeja de lo que llega por correo y la cola de errores de recepción; reintentar una recepción parqueada", false},
	{"cxp.anticipos", "Cuentas por pagar", "Aplicar anticipos", "Netear anticipos del proveedor contra la factura (y reversar antes del pago)", false},
	{"cxp.caja_ver", "Cuentas por pagar", "Ver caja chica", "Fondos de caja chica y sus vales (el custodio sin ver-todo solo ve su fondo)", false},
	{"cxp.caja_vale", "Cuentas por pagar", "Registrar vales de caja chica", "Registrar y anular vales del fondo (custodio o Contabilidad)", false},
	{"cxp.caja_reponer", "Cuentas por pagar", "Generar reposición de caja chica", "Agrupar los vales pendientes en el documento de reposición al custodio", false},
	{"cxp.caja_administrar", "Cuentas por pagar", "Administrar fondos de caja chica", "Constituir/editar fondos: montos, umbral, límite por vale y custodio", true},
	{"cxp.validar_depto", "Cuentas por pagar", "Validar facturas de su departamento", "El área confirma la conformidad de sus facturas antes del pago", false},
	{"cxp.validar_escalado", "Cuentas por pagar", "Validar por escalamiento", "Validar en lugar del área cuando no hay validador o la factura está vencida (queda como escalamiento)", true},
	{"cxp.aprobar_contabilidad", "Cuentas por pagar", "Aprobar facturas de Contabilidad", "Aprobar las facturas marcadas como de Contabilidad sin que pasen por la validación de área (la matriz de firmas por monto se sigue aplicando)", true},
	{"cxp.marcar_contabilidad", "Cuentas por pagar", "Marcar facturas como de Contabilidad", "Marcar (o desmarcar) una factura, un proveedor o un rubro como «de Contabilidad»: sus facturas no requieren validación de área", false},
	{"cxp.departamentos", "Cuentas por pagar", "Administrar departamentos", "Crear/editar departamentos y asignar validadores", false},
	// Contabilidad tiene que poder abrir un rubro de gasto nuevo cuando la factura que llegó no
	// encaja en ninguno. Sin esto quedaba trancada: el catálogo solo se escribía desde
	// `bancos.catalogo`, que abre TODO el catálogo bancario —cuentas, bancos, naturaleza—.
	//
	// El alcance es lo que hace decente el permiso: solo se ven y se tocan los conceptos marcados
	// visibles para CxP, y lo que se crea nace visible para CxP. Crear y renombrar nada más: apagar,
	// fusionar y declarar la naturaleza siguen siendo de Bancos, porque el catálogo es COMPARTIDO y
	// esas tres cambian la historia bancaria y el EBITDA.
	{"cxp.catalogo", "Cuentas por pagar", "Abrir rubros de gasto", "Crear y renombrar conceptos y clasificaciones de gasto visibles para CxP (no apaga, no fusiona, no declara naturaleza)", false},
	{"cxp.fuentes", "Cuentas por pagar", "Configurar los buzones de recepción", "Da de alta el correo de cada empresa y genera su credencial: define desde qué buzón el sistema acepta facturas", true},
	{"cxp.parametros", "Cuentas por pagar", "Configurar los umbrales de validación", "Define desde qué monto y en qué casos una factura requiere que el área confirme la conformidad (cambia cuánto gasto se paga sin revisión humana)", true},
	// Calendario de responsabilidades mensuales (lo que se paga todos los meses y no llega por
	// factura: alquileres, servicios, cargas sociales).
	//
	// Los cinco EXISTÍAN —la migración los sembró en `permiso` y el router los exige— pero nunca se
	// escribieron acá, y como la matriz de Seguridad se dibuja desde este catálogo y no desde la
	// tabla, no había dónde marcarlos: la función era inalcanzable para todo rol que no fuera ADMIN
	// (que saltea la matriz). Un permiso que el router pide y el catálogo no nombra es una función
	// construida y apagada. Hay una prueba que compara las dos listas (ver catalogo_router_test.go).
	{"cxp.responsabilidades.ver", "Cuentas por pagar", "Ver el calendario de responsabilidades", "Las obligaciones mensuales de TODAS las áreas y el estado del mes (lectura)", false},
	{"cxp.responsabilidades.ver_mias", "Cuentas por pagar", "Ver solo mis responsabilidades", "Únicamente las obligaciones asignadas al propio usuario, sin abrir el calendario completo", false},
	{"cxp.responsabilidades.declarar", "Cuentas por pagar", "Declarar responsabilidades", "Crear, editar y cambiar el estado de una obligación recurrente: define qué se va a pagar todos los meses", true},
	{"cxp.responsabilidades.abrir_mes", "Cuentas por pagar", "Abrir el mes", "Previsualizar y generar las obligaciones del período a partir de las responsabilidades declaradas", false},
	{"cxp.responsabilidades.cerrar", "Cuentas por pagar", "Cerrar y reabrir el período", "Cierra el mes de responsabilidades, y puede REABRIR uno ya cerrado", true},
	// Cuentas por cobrar — la cartera de 70 000+ contratos. El alcance de datos del
	// operador es su SEDE: sin cxc.ver_todas_sedes solo ve la cartera que le asignaron.
	{"cxc.ver", "Cuentas por cobrar", "Ver CxC", "Cola de cobro, contratos y cargos (lectura)", false},
	{"cxc.ver_todas_sedes", "Cuentas por cobrar", "Ver todas las sedes", "Ve la cartera de TODAS las sedes; sin este permiso solo la de su(s) sede(s) asignada(s)", false},
	{"cxc.gestionar", "Cuentas por cobrar", "Registrar gestión de cobro", "Llamadas, mensajes, resultados y promesas de pago", false},
	{"cxc.cobros", "Cuentas por cobrar", "Registrar cobros", "Capturar cobros y subir planillas de asociación", true},
	{"cxc.aplicar", "Cuentas por cobrar", "Aplicar y reversar cobros", "Aplicar a cargos por excepción, identificar depósitos y reversar (cheque devuelto, débito rechazado)", true},
	{"cxc.notas_credito", "Cuentas por cobrar", "Emitir notas de crédito", "Condonar, descontar o corregir un cargo (no edita el original: emite un documento)", true},
	{"cxc.arreglos", "Cuentas por cobrar", "Autorizar arreglos de pago", "Pactar plazos fuera de los estándar (1-3-6-9), quebrar un arreglo incumplido y anular uno mal pactado", false},
	{"cxc.preventivo", "Cuentas por cobrar", "Contacto preventivo", "Ver y gestionar la lista de contratos al día cuya cuota está por vencer (recordatorio antes del vencimiento)", false},
	{"cxc.importar", "Cuentas por cobrar", "Importar cartera y cobros", "Cargar los archivos del sistema de origen y confirmarlos", true},
	{"cxc.suspender", "Cuentas por cobrar", "Suspender el servicio por mora", "Cortar el servicio a un contrato que llegó al tope de cuotas vencidas, y reactivarlo", true},
	{"cxc.asignar_gestor", "Cuentas por cobrar", "Cambiarle el gestor a un contrato", "Asignar, reasignar o quitarle el gestor de cobro a contratos nombrados uno por uno, y mantener el catálogo de gestores. NO incluye repartir en lote", true},
	// Separado del anterior en la 0146: repartir lo filtrado mueve cientos de contratos de un
	// clic y el sistema no guarda el dueño anterior, así que no se puede devolver solo.
	{"cxc.repartir_cartera", "Cuentas por cobrar", "Repartir cartera en lote", "Pasarle a un gestor TODOS los contratos que un filtro está mostrando, de un solo clic, incluidos los que ya son de otra persona", true},
	{"cxc.exportar_cartera", "Cuentas por cobrar", "Descargar la cartera en un archivo", "Bajar a un archivo la cartera medida de un mes: una fila por contrato, con cliente, gestor, cuota, si era cobrable, el tramo en que arrancó el mes, lo que pagó y su saldo. El archivo sale del sistema y contiene datos personales de clientes: quien lo tenga puede llevarse la lista completa.", true},
	{"cxc.parametros", "Cuentas por cobrar", "Configurar parámetros de cobro", "Tramos, probabilidades, factores por forma de pago y sedes", true},
	// RRHH / Nómina — dato sensible (salarios): por defecto solo el DF; el resto se
	// concede rol por rol desde la matriz.
	{"rrhh.ver", "RRHH / Nómina", "Ver RRHH / Nómina", "Empleados, deducciones, parámetros y conceptos (lectura)", false},
	{"rrhh.empleados", "RRHH / Nómina", "Gestionar empleados", "Crear/editar fichas, salarios y deducciones recurrentes", false},
	{"rrhh.parametros", "RRHH / Nómina", "Configurar parámetros de nómina", "Cargas sociales, tramos de renta y conceptos (versionado por año)", true},
	{"rrhh.corrida", "RRHH / Nómina", "Correr y aprobar nómina", "Calcular, aprobar y pagar la corrida quincenal; generar el archivo de pago", true},
	{"rrhh.finiquito", "RRHH / Nómina", "Liquidar cese (finiquito)", "Calcular, aprobar y pagar liquidaciones de cese conforme al Código de Trabajo", true},
	{"rrhh.ausencias", "RRHH / Nómina", "Registrar incapacidades y vacaciones", "Anotar incapacidades CCSS/INS y el disfrute de vacaciones que alimentan la corrida", false},
	// Los dos permisos del autoservicio (mig 0092). Existen para que pedir o aprobar días libres
	// no obligue a dar `rrhh.ver`, que abre quince rutas e incluye salarios, deducciones,
	// finiquitos e incapacidades. Son independientes: quien los tenga NO necesita `rrhh.ver`.
	{"rrhh.vacaciones.mias", "RRHH / Nómina", "Pedir mis vacaciones", "Ver el saldo propio y solicitar días. No abre ninguna ficha, salario ni dato de otro empleado", false},
	{"rrhh.vacaciones.equipo", "RRHH / Nómina", "Aprobar vacaciones del equipo", "Ver el calendario y los días disponibles de su departamento y aprobar o rechazar. Sin salarios, deducciones, finiquitos ni incapacidades", false},
	// Inventario — cofres, urnas y suministros por sede.
	// ── Calculadora de precios ───────────────────────────────────────────────────────
	//
	// Ver y editar separados: consultar el costeo lo necesita cualquiera que cotice;
	// cambiarlo mueve el precio de todo lo que se vende.
	{"precios.ver", "Calculadora de precios", "Ver el costeo y los márgenes", "Catálogo de insumos, receta de cada plan, costo y margen (lectura)", false},
	{"precios.editar", "Calculadora de precios", "Editar insumos, costos y recetas", "Capturar costos, armar la receta de un plan y fijar precios", true},

	{"inventario.ver", "Inventario", "Ver inventario", "Existencias por sede, unidades, movimientos y rotación (lectura)", false},
	{"inventario.catalogo", "Inventario", "Gestionar el catálogo", "Categorías, artículos y los mínimos y máximos por sede", false},
	{"inventario.entrada", "Inventario", "Registrar entradas", "Dar de alta la mercadería que llega, con su costo y su factura", false},
	// El servicio prestado es el hecho que descarga el stock: lo registra quien atiende, no
	// necesariamente quien administra el catálogo. Por eso tiene su propio permiso.
	{"inventario.servicio", "Inventario", "Registrar servicios prestados", "Anotar el funeral realizado y qué consumió — es lo que descarga las existencias", false},
	{"inventario.traslado", "Inventario", "Trasladar entre sedes", "Enviar y recibir mercadería entre sedes", false},
	// Contar es trabajo de bodega: se anota lo que se ve. El cierre de la hoja es el que genera los
	// ajustes, con el motivo del conteo, así que no hace falta el permiso de ajuste para contar.
	{"inventario.conteo", "Inventario", "Contar y cerrar conteos", "Abrir hojas de conteo cíclico, anotar lo contado con su explicación y cerrarlas (el cierre ajusta las diferencias)", false},
	// Ajustar y dar de baja mueve el activo sin que haya habido una venta: es crítico.
	{"inventario.ajuste", "Inventario", "Ajustar y dar de baja", "Corregir existencias y dar de baja unidades dañadas o devueltas, siempre con motivo", true},
	// Facturar una consignada CREA una cuenta por pagar: es plata que se compromete, y quien anota
	// el funeral en el mostrador no es quien decide cuánto se le debe al proveedor. Por eso es un
	// permiso aparte de inventario.servicio y no está en los roles de piso.
	{"inventario.consignacion", "Inventario", "Facturar consignación", "Generar la cuenta por pagar de la mercadería consignada que se usó, y conciliarla con la factura real del proveedor", true},
	// Grupo — la ÚNICA vista que cruza empresas, y por eso su propio permiso.
	//
	// Todo el resto del sistema está aislado por empresa. Esta vista no otorga acceso a datos nuevos
	// —suma solo las empresas donde la persona YA puede leer bancos— pero sí permite ver el grupo
	// junto, y eso es una decisión del Director Financiero, no un default. Nace sin nadie más que
	// DIRECTOR_FINANCIERO (que tiene todos por `codigos()`): se asigna desde Configuración.
	{"grupo.ver", "Grupo", "Ver el consolidado del grupo", "Ver ingresos, gastos y EBITDA de las tres empresas en una sola pantalla (solo las empresas a las que ya tiene acceso)", true},
	// Los ratios del ciclo de efectivo. Permiso propio porque cruzan CxC y CxP y los mira
	// dirección, no quien opera esos módulos: colgarlos de `cxc.ver` o `cxp.ver` obligaría a dar
	// el detalle de un módulo entero para ver tres números agregados.
	{"ratios.ver", "Análisis financiero", "Ver los ratios del ciclo de efectivo", "DSO (días para cobrar), DPO (días para pagar) y el ciclo de conversión. Son agregados: no muestran el detalle de ninguna factura ni contrato", true},
	// Formatos de banco configurables (mig 0108). `critico`: define en qué columna del Excel viene
	// cada dato, y un formato con el débito y el crédito cambiados lee todos los archivos que
	// vengan después al revés —sin que nadie lo note hasta el cierre—. Va aparte de
	// `bancos.importar` porque importar es la tarea diaria y esto decide CÓMO se lee.
	{"bancos.formatos", "Bancos", "Configurar formatos de banco", "Enseñarle al sistema a leer el estado de cuenta de un banco que no viene de fábrica: en qué columna viene cada dato y cómo se reconoce el archivo", true},
	// Contabilidad · Fase 1 (mig 0109). `critico`: el plan de cuentas define dónde se registra
	// cada colón, y una cuenta mal clasificada mueve el resultado del período. No es un catálogo
	// de análisis como el de Bancos —ese se corrige y se vuelve a clasificar—: acá el error viaja
	// a todos los asientos que vengan después.
	{"conta.plan_cuentas", "Contabilidad", "Plan de cuentas", "Ver y mantener el catálogo contable: crear cuentas, moverlas en el árbol e importarlo desde Excel", true},
	// Contabilidad · Fase 2 (mig 0110). Va aparte del plan de cuentas porque son dos trabajos y
	// dos personas: armar el catálogo lo hace el contador una vez; decir a qué cuenta va cada
	// partida del ERP lo hace quien conoce la operación. `critico`: una partida mapeada a la
	// cuenta equivocada manda la plata a la línea equivocada de los estados financieros.
	{"conta.mapeo", "Contabilidad", "Mapeo contable", "Decir a qué cuenta contable corresponde cada clasificación del ERP, o declararla no contabilizable con su motivo", true},
	// Contabilidad · Fase 3A (mig 0111). Tres permisos porque son tres responsabilidades que no
	// tiene por qué juntar la misma persona: enlazar los bancos es configuración de una vez;
	// LEER los libros lo necesita hasta un auditor interno que no debe poder escribir nada; y
	// escribir un asiento a mano es la facultad más delicada del módulo, porque mueve plata entre
	// cuentas sin que ningún documento lo respalde. Por eso `conta.libros` NO es `critico` y los
	// otros dos sí.
	{"conta.bancos", "Contabilidad", "Cuentas bancarias contables", "Decir qué cuenta contable representa cada cuenta bancaria del ERP: es la contrapartida de todo asiento que toca el banco", true},
	{"conta.libros", "Contabilidad", "Libro diario y mayor", "Consultar los asientos y el movimiento de cada cuenta. Solo lectura", false},
	{"conta.asientos", "Contabilidad", "Asientos manuales", "Escribir y anular asientos a mano, sin documento que los respalde", true},
	// Contabilidad · Fase 3B (mig 0112). Aparte de `conta.asientos` porque son facultades de
	// distinto tamaño: una escribe UN asiento, esta escribe los de un mes entero y los revierte.
	{"conta.generar", "Contabilidad", "Generar asientos desde el banco", "Convertir los movimientos bancarios de un período en asientos, y revertir esa generación", true},
	// Contabilidad · Fase 4 (mig 0113). `critico`: cerrar un período congela los estados
	// financieros de un mes para toda la empresa y reabrirlo los descongela. No es tarea de
	// quien registra, sino de quien responde por el número. Incluye la carga de saldos iniciales
	// porque es la otra decisión que define desde dónde vale la contabilidad.
	{"conta.periodos", "Contabilidad", "Cerrar y reabrir períodos", "Cerrar el libro de un mes para que no entren más asientos, reabrirlo con un motivo registrado y cargar los saldos iniciales", true},
	// Administración
	{"admin.roles", "Administración", "Roles y permisos", "Configurar esta matriz y asignar roles a usuarios", true},
	// La identidad visual de la empresa. NO es crítico: cambiar un color o un logotipo no da
	// acceso a ninguna cifra y se deshace en un clic. Vivía bajo `bancos.ajustes`, que es el
	// permiso de los parámetros de conciliación; la marca se ve en todas las pantallas y no tiene
	// nada que ver con Bancos. Va acá además de en la migración 0127 porque `EnsureDefaults` no
	// reparte permisos nuevos a una empresa que ya tiene su matriz configurada.
	{"admin.marca", "Administración", "Marca de la empresa", "Cambiar el color y el logotipo con que se ve el sistema para esta empresa", false},
	{"admin.plantillas", "Administración", "Plantillas de notificaciones", "Editar el texto de los correos que el sistema envía (comprobante al proveedor, boleta de pago, vacaciones)", false},
	{"admin.feriados", "Administración", "Editar los feriados", "Agregar, quitar y corregir los días feriados del calendario. Mueve la fecha real de vencimiento de las responsabilidades que piden correrse al día hábil. Verlos no pide permiso.", false},
	// El SERVIDOR desde el que sale cada correo, al lado de quien decide el TEXTO de esos correos:
	// es la misma responsabilidad —la voz de la empresa hacia afuera— y hoy la tiene el Director
	// Financiero. `critico`: guarda la contraseña del buzón corporativo, no es tarea de operación,
	// así que no se le da a Tesorería ni al Auxiliar.
	//
	// Va acá y no solo en la migración 0084 porque `EnsureDefaults` no reparte permisos nuevos a una
	// empresa que ya tiene matriz configurada: la migración lo da a las empresas que YA existen, y
	// este catálogo es lo que hace que una empresa NUEVA nazca con él (DIRECTOR_FINANCIERO lo hereda
	// porque su matriz es `codigos()`).
	{"admin.correo", "Administración", "Correo saliente", "Configurar el servidor de correo desde el que cada empresa envía (servidor, remitente y contraseña) y probar la conexión", true},
	// Los errores del sistema (mig 0107). `critico`: lo que muestra son rutas internas, nombres de
	// tablas y fragmentos de SQL —el sistema descrito por dentro, que es lo que sirve para
	// atacarlo—. Por eso el mensaje de error nunca le llega crudo al usuario, y por eso esta
	// pantalla no se reparte con la operación.
	//
	// Va acá y no solo en la migración por lo mismo que `admin.correo`: la migración lo da a las
	// empresas que YA existen, y este catálogo es lo que hace que una empresa NUEVA nazca con él.
	{"admin.incidentes", "Administración", "Errores del sistema", "Ver los errores internos registrados y canjear la referencia que un usuario dicta por la causa exacta", true},
	// Las consultas lentas (mig 0120). `critico` por lo mismo que los incidentes: muestra el SQL
	// del sistema —nombres de tablas, columnas y cómo se cruzan—, que es el mapa de por dónde
	// atacarlo. NO muestra datos de ninguna empresa: PostgreSQL ya reemplazó los valores por $1,
	// $2 antes de contarlos, así que no hay montos ni cédulas ahí, pero la estructura sí está.
	{"admin.rendimiento", "Administración", "Consultas lentas", "Ver qué consultas se llevan el tiempo del servidor. Muestra la forma de las consultas; la normalización que oculta los valores no está garantizada al 100 %", true},
}

// codigos devuelve todos los códigos de permiso del catálogo.
func codigos() []string {
	out := make([]string, len(Catalogo))
	for i, p := range Catalogo {
		out[i] = p.Codigo
	}
	return out
}

// LecturaBancosCompleta son los permisos de lectura de TODAS las pantallas de Bancos.
//
// Existe para que partir `bancos.ver` en uno por pantalla NO le quite acceso a nadie que hoy lo
// tenga: los roles que ya leían el módulo entero siguen leyéndolo entero. Lo nuevo es que ahora se
// PUEDEN destildar de a uno —que era justo lo que el negocio no podía hacer—.
//
// La misma lista la usa la migración 0074 para los roles CUSTOM, que no pasan por MatrizDefault y si
// no se quedarían sin nada.
var LecturaBancosCompleta = []string{
	"bancos.ver",
	"bancos.ver_clasificar",
	"bancos.ver_dashboard",
	"bancos.ver_analisis",
	"bancos.ver_control",
	"bancos.ver_proyecciones",
	"bancos.ver_tc",
	"bancos.ver_saldos",
	"bancos.ver_conciliacion",
}

// conLecturaBancos agrega la lectura completa de Bancos a los permisos de un rol, sin repetir.
func conLecturaBancos(permisos ...string) []string {
	visto := map[string]bool{}
	out := make([]string, 0, len(permisos)+len(LecturaBancosCompleta))
	for _, p := range append(append([]string{}, LecturaBancosCompleta...), permisos...) {
		if visto[p] {
			continue
		}
		visto[p] = true
		out = append(out, p)
	}
	return out
}

// MatrizDefault son las concesiones por defecto de los roles base no-ADMIN.
// ADMIN no aparece: tiene bypass (todo). Validado con el usuario a partir de la maqueta.
//
// Todo rol que deba existir en TODAS las empresas tiene que estar acá: esta matriz es la que
// siembra una empresa nueva y la que recorre `aplicar-faltantes`. Un rol creado solo en una
// migración queda congelado con los permisos de ese día.
var MatrizDefault = map[string][]string{
	// Director Financiero: acceso total (incluye administrar la matriz).
	"DIRECTOR_FINANCIERO": codigos(),
	// Supervisor: operación de Bancos y CxP, sin congelar TC, ajustes ni aprobar/pagar.
	"SUPERVISOR_FINANCIERO": conLecturaBancos(
		"bancos.importar", "bancos.clasificar", "bancos.reglas", "bancos.catalogo",
		"bancos.tc_registrar", "bancos.traslados", "bancos.saldos", "bancos.conciliar", "bancos.exportar", "bancos.cerrar_periodo",
		"cxp.ver", "cxp.ver_todo", "cxp.dashboard", "cxp.gasto", "cxp.cartera_abierta", "cxp.clasificar", "cxp.revisar", "cxp.validar_depto", "cxp.tesoreria", "cxp.comprobante", "cxp.importar", "cxp.recepcion", "cxp.anticipos",
		// Denegar y anular: es lo que ya podía hacer cuando la autorización iba por código de rol
		// (mig 0079). Se le mantiene tal cual para que el cambio no le quite nada a nadie.
		"cxp.anular",
		// Facturas de Contabilidad: el Supervisor las marca y las aprueba. Sigue SIN "cxp.aprobar"
		// general —no firma el gasto de las áreas— pero sí resuelve el gasto que no tiene área que
		// lo valide (honorarios contables, timbres, comisiones bancarias, Hacienda).
		"cxp.marcar_contabilidad", "cxp.aprobar_contabilidad", "cxp.catalogo",
		"cxp.caja_ver", "cxp.caja_vale", "cxp.caja_reponer",
		"cxc.ver", "cxc.ver_todas_sedes", "cxc.gestionar", "cxc.cobros", "cxc.aplicar", "cxc.arreglos", "cxc.preventivo", "cxc.suspender", "cxc.importar", "cxc.asignar_gestor", "cxc.repartir_cartera",
		// Inventario: opera todo menos el ajuste, que mueve activo sin que haya habido una venta.
		"inventario.ver", "inventario.catalogo", "inventario.entrada", "inventario.servicio", "inventario.traslado", "inventario.conteo",
		// Facturar la consignación sí: es el mismo trabajo que ya hace con las facturas de
		// proveedor (revisar, clasificar, tesorería), y el monto no lo elige él —lo dice el costo
		// con el que la unidad entró a la bodega—.
		"inventario.consignacion",
	),
	// Auxiliar: captura y clasificación; sin aprobaciones, congelamiento ni cierre.
	// Incluye el saldo diario: es trabajo de captura de tesorería, no una decisión.
	"AUXILIAR_FINANCIERO": conLecturaBancos(
		"bancos.importar", "bancos.clasificar", "bancos.tc_registrar", "bancos.saldos",
		// Revisa: marcar una factura como revisada es el trabajo diario del auxiliar de
		// contabilidad —clasificarla y darla por buena para que siga—. No firma ni paga:
		// aprobar y tesorería siguen fuera de este rol. Decisión del usuario (2026-08-14).
		"cxp.ver", "cxp.ver_todo", "cxp.dashboard", "cxp.gasto", "cxp.clasificar", "cxp.revisar", "cxp.comprobante", "cxp.proveedores", "cxp.importar", "cxp.recepcion", "cxp.anticipos",
		// Marca pero NO aprueba: marcar es parte de segmentar la factura, aprobar es firmar.
		// Y abre rubros de gasto: es quien clasifica, así que es quien se topa con el gasto que
		// todavía no existe en el catálogo.
		"cxp.marcar_contabilidad", "cxp.catalogo",
		"cxp.caja_ver", "cxp.caja_vale", "cxp.caja_reponer",
		"cxc.ver", "cxc.gestionar", "cxc.cobros", "cxc.preventivo",
		// Inventario: la captura del día a día. El catálogo y los ajustes no son de este rol.
		"inventario.ver", "inventario.entrada", "inventario.servicio", "inventario.traslado", "inventario.conteo",
	),
	// Gerencia General: lectura + validación de área + escalamiento + aprobación (firma mancomunada).
	"GERENCIA_GENERAL": conLecturaBancos("cxp.ver", "cxp.ver_todo", "cxp.dashboard", "cxp.gasto", "cxp.validar_depto", "cxp.validar_escalado", "cxp.aprobar", "cxp.liberar_pago", "cxp.reabrir_lote", "cxp.cobrar_saldo", "cxp.aprobar_contabilidad", "cxp.parametros", "cxp.fuentes", "cxp.caja_ver", "cxc.ver", "cxc.ver_todas_sedes", "inventario.ver", "precios.ver", "precios.editar"),
	// Auditor Interno: solo lectura.
	"AUDITOR_INTERNO": conLecturaBancos("cxp.ver", "cxp.ver_todo", "cxp.dashboard", "cxp.gasto", "cxp.caja_ver", "cxc.ver", "cxc.ver_todas_sedes", "inventario.ver", "precios.ver"),
	// Supervisor de Piso: la autoridad de la operación de cobro. Es un cargo real que el
	// negocio nombró como quien autoriza las excepciones — notas de crédito sin tope, arreglos
	// a plazo largo y el corte del servicio por mora.
	//
	// Estaba SOLO en la migración 0054 y no acá, y eso era un hueco: una empresa nueva nacía
	// con el rol pero sin ningún permiso, y `aplicar-faltantes` nunca se lo iba a dar porque
	// solo recorre esta matriz. Ahora se mantiene por el mismo camino que los demás.
	// Sin `cxc.ver_todas_sedes` a propósito: «supervisor de PISO» nombra a la autoridad de una
	// plaza, así que su alcance de datos son la(s) sede(s) que le asignen. Si el negocio quiere
	// que vea toda la cartera, se marca desde la pantalla; no es el default.
	"SUPERVISOR_PISO": {
		"cxc.ver", "cxc.gestionar", "cxc.preventivo",
		"cxc.notas_credito", "cxc.arreglos", "cxc.suspender",
		// Es la autoridad de una plaza: registra lo que su sede recibe, usa y manda, y cuenta su bodega.
		"inventario.ver", "inventario.entrada", "inventario.servicio", "inventario.traslado", "inventario.conteo",
	},
}

// PermisosRolNuevo son los permisos con que nace un rol a medida (lo mínimo: entrar).
//
// Sigue siendo deliberadamente MÍNIMO: desde que la lectura de Bancos se partió por pantalla,
// `bancos.ver` solo deja leer los catálogos de referencia. Un rol nuevo nace pudiendo entrar y nada
// más, y quien lo crea tilda las pantallas que necesita. Es lo contrario de antes, cuando un rol
// nuevo veía de entrada el EBITDA, el presupuesto y las proyecciones de la empresa.
var PermisosRolNuevo = []string{"bancos.ver", "cxp.ver"}
