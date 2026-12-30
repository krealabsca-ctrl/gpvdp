// Package server arma el router HTTP (Gin) y su middleware.
package server

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/auth"
	"github.com/gpvdp/erp/internal/bancos"
	"github.com/gpvdp/erp/internal/config"
	"github.com/gpvdp/erp/internal/conta"
	"github.com/gpvdp/erp/internal/correo"
	"github.com/gpvdp/erp/internal/cxc"
	"github.com/gpvdp/erp/internal/cxp"
	"github.com/gpvdp/erp/internal/flujocaja"
	"github.com/gpvdp/erp/internal/grupo"
	"github.com/gpvdp/erp/internal/inventario"
	"github.com/gpvdp/erp/internal/nomina"
	"github.com/gpvdp/erp/internal/plantillas"
	"github.com/gpvdp/erp/internal/precios"
	"github.com/gpvdp/erp/internal/ratios"
	"github.com/gpvdp/erp/internal/rbac"
	"github.com/gpvdp/erp/internal/sistema"
	"github.com/gpvdp/erp/internal/tenant"
)

// NewRouter construye el motor Gin. `perms` es el checker RBAC (permiso × rol × empresa).
func NewRouter(cfg config.Config, log *zap.Logger, authH *auth.Handler, bancosH *bancos.Handler, cxpH *cxp.Handler, cxcH *cxc.Handler, nominaH *nomina.Handler, rbacH *rbac.Handler, plantillasH *plantillas.Handler,
	correoH *correo.Handler, inventarioH *inventario.Handler, grupoH *grupo.Handler, preciosH *precios.Handler,
	sistemaH *sistema.Handler, rendimientoH *sistema.HandlerRendimiento,
	contaH *conta.Handler, flujoCajaH *flujocaja.Handler, ratiosH *ratios.Handler,
	perms tenant.PermisoChecker, estado EstadoDelSistema,
	registro RegistroDeIncidentes) *gin.Engine {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	// `incidentes` reemplaza a gin.Recovery(): atrapa el panic igual, pero además le responde al
	// usuario el contrato de error con su referencia —antes un panic daba 500 sin cuerpo, sin nada
	// que dictar— y deja todo 5xx escrito en la base. Ver incidentes.go.
	r.Use(incidentes(log, registro), requestLogger(log), cors(cfg.CORSOrigins))

	// P(permiso) exige ese permiso vía la matriz RBAC (deny-by-default; ADMIN bypass).
	P := func(permiso string) gin.HandlerFunc { return tenant.RequirePermiso(perms, permiso) }
	// PAlguno exige AL MENOS UNO de los permisos: para las rutas que sirven a más de una pantalla
	// (o a otro módulo). Ver el comentario de tenant.RequireAlgunPermiso.
	PAlguno := func(permisos ...string) gin.HandlerFunc {
		return tenant.RequireAlgunPermiso(perms, permisos...)
	}

	v1 := r.Group("/v1")
	v1.GET("/healthz", health)
	// `/healthz` dice si el PROCESO vive (lo usa Docker para reiniciar). `/readyz` dice si el
	// sistema SIRVE: base, esquema sin marca de error y al menos una empresa. Ver readyz.go.
	v1.GET("/readyz", readyz(estado))

	// Públicos
	v1.POST("/auth/login", rateLimit(10, time.Minute), authH.Login)
	v1.POST("/auth/refresh", rateLimit(30, time.Minute), authH.Refresh)

	// ── Puerta de MÁQUINA: recepción de facturas desde el buzón de cada empresa ──────────
	//
	// Cuelga de `v1` a propósito: NO pasa por RequireAuth (el token de recepción no es un JWT de
	// usuario) y NO usa P("..."), porque RequirePermiso lee un código de rol del token y esta
	// llamada no tiene usuario: con rol vacío daría 403 siempre y con empresa vacía daría 500.
	// El middleware `RequireTokenRecepcion` ES el autorizador de estas dos rutas, y la empresa
	// sale de la FILA del token, nunca del cuerpo.
	//
	// OJO al registrar rutas acá: los tres grupos (`v1`, `authed`, `scoped`) comparten prefijo
	// vacío, así que `v1.POST` y `scoped.POST` se ven casi iguales. Una ruta protegida colgada de
	// `v1` por error queda ABIERTA sin que nada avise.
	maquina := v1.Group("")
	maquina.Use(cxpH.RequireTokenRecepcion())
	maquina.POST("/cxp/recepcion", cxpH.Recepcion)
	maquina.POST("/cxp/recepcion/latido", cxpH.LatidoRecepcion)

	// Requieren access token
	authed := v1.Group("")
	authed.Use(tenant.RequireAuth(cfg.JWTSecret))
	{
		authed.POST("/auth/select-empresa", authH.SelectEmpresa)
		authed.POST("/auth/cambiar-password", authH.CambiarPassword)
		authed.GET("/me", authH.Me)
		authed.GET("/empresas", authH.Empresas)

		// Requieren empresa seleccionada (aislamiento por tenant).
		scoped := authed.Group("")
		scoped.Use(tenant.RequireEmpresa())
		{
			scoped.GET("/empresas/actual", authH.EmpresaActual)

			// ── Módulo Bancos ──
			// Qué meses tiene cargados la empresa. SIN permiso de módulo, como `/rbac/mis-permisos`:
			// el selector de período vive en la barra de TODAS las pantallas, también las de quien
			// no tiene nada de Bancos, y un 403 acá le rompe la barra. Devuelve etiquetas «YYYY-MM»
			// y nada más: ni montos, ni cuentas, ni partidas.
			scoped.GET("/bancos/periodos", bancosH.Periodos)

			// La marca de la empresa activa (mig 0126). Las dos lecturas van SIN permiso de
			// módulo, por lo mismo que los períodos: las pide el shell en cada carga para
			// pintarse, también para quien solo tiene «Mi ingreso».
			scoped.GET("/bancos/marca", bancosH.Marca)
			scoped.GET("/bancos/marca/logo", bancosH.LogoMarca)
			// Editarla pide `admin.marca` (Configuración › Marca) y no `bancos.ajustes`: la marca
			// se ve en TODAS las pantallas, no es un parámetro de conciliación (mig 0127).
			scoped.PUT("/bancos/marca/color", P("admin.marca"), bancosH.GuardarColorMarca)
			scoped.POST("/bancos/marca/logo", P("admin.marca"), bancosH.SubirLogoMarca)
			scoped.DELETE("/bancos/marca/logo", P("admin.marca"), bancosH.QuitarLogoMarca)

			// Lectura (bancos.ver)
			scoped.GET("/bancos/cuentas", P("bancos.ver"), bancosH.Cuentas)
			scoped.GET("/bancos/movimientos", PAlguno("bancos.ver_clasificar", "bancos.ver_dashboard", "bancos.exportar", "inventario.entrada"), bancosH.Movimientos)
			// Resumen de la selección activa: mismos filtros que la lista, agregados.
			scoped.GET("/bancos/movimientos/resumen", P("bancos.ver_clasificar"), bancosH.ResumenSeleccion)
			scoped.GET("/bancos/reglas", P("bancos.ver_clasificar"), bancosH.Reglas)
			scoped.GET("/bancos/reglas/sugerencia", P("bancos.ver_clasificar"), bancosH.SugerenciaRegla)
			scoped.GET("/bancos/clasificacion/resumen", P("bancos.ver_clasificar"), bancosH.ResumenClasificacion)
			// Dato de referencia COMPARTIDO: la bandeja de CxP lo lee para clasificar sus facturas
			// (GastoCombobox importa este mismo endpoint). Con solo `bancos.ver` un usuario de
			// Contabilidad sin acceso a Bancos no podía ni ver el catálogo de gasto.
			scoped.GET("/bancos/catalogo/conceptos", PAlguno("bancos.ver", "cxp.ver"), bancosH.Conceptos)
			scoped.GET("/bancos/catalogo/clasificaciones", PAlguno("bancos.ver", "cxp.ver"), bancosH.Clasificaciones)
			scoped.GET("/bancos/catalogo/bancos", P("bancos.ver"), bancosH.Bancos)
			// ── Consulta por SEGMENTO (mig 0077) ──
			// La puerta del equipo. Es propia y no `/bancos/movimientos` a propósito: ese listado lo
			// usan cuatro superficies y agregarle un recorte por alcance es como se le muestra a
			// alguien, un día, lo que no debía. Acá el recorte se aplica siempre.
			scoped.GET("/bancos/mi-segmento/movimientos", P("bancos.ver_mi_segmento"), bancosH.MiSegmento)
			// Avisar va con consultar: sin esto la pantalla solo sirve para mirar y el aviso vuelve
			// a irse por WhatsApp, que es donde se pierde.
			scoped.POST("/bancos/mi-segmento/reportes", P("bancos.ver_mi_segmento"), bancosH.ReportarSegmentacion)
			// Buscar un movimiento que NO aparece, y avisar si igual no está (mig 0078). La búsqueda
			// es POST porque audita cada consulta y para que el monto no viaje en la URL.
			scoped.POST("/bancos/mi-segmento/buscar", P("bancos.ver_mi_segmento"), bancosH.BuscarFaltante)
			scoped.POST("/bancos/mi-segmento/faltantes", P("bancos.ver_mi_segmento"), bancosH.ReportarFaltante)
			// Los avisos del propio usuario, con su respuesta, aunque la resolución haya sacado el
			// movimiento del alcance (22-set-2026). Persona y empresa salen del token.
			scoped.GET("/bancos/mi-segmento/mis-avisos", P("bancos.ver_mi_segmento"), bancosH.MisAvisos)
			// El alcance se administra desde el catálogo: quien segmenta es quien dice quién consulta.
			scoped.GET("/bancos/catalogo/consulta", P("bancos.catalogo"), bancosH.AlcanceConsulta)
			scoped.PUT("/bancos/catalogo/clasificaciones/:id/consulta", P("bancos.catalogo"), bancosH.GuardarConsultaDePartida)
			// La cola de avisos vive en Clasificar: un movimiento reportado es uno a reclasificar.
			scoped.GET("/bancos/reportes-segmentacion", PAlguno("bancos.ver_clasificar", "bancos.catalogo"), bancosH.ReportesSegmentacion)
			scoped.POST("/bancos/reportes-segmentacion/:id/resolver", P("bancos.clasificar"), bancosH.ResolverReporte)
			scoped.GET("/bancos/tipo-cambio/:anio/:mes", P("bancos.ver_tc"), bancosH.EstadoTC)
			scoped.GET("/bancos/tipo-cambio/ultimo-sync", P("bancos.ver_tc"), bancosH.UltimoSyncBCCR)
			scoped.GET("/bancos/parametros", P("bancos.ver"), bancosH.Parametros)
			scoped.GET("/bancos/cuadre", PAlguno("bancos.ver_dashboard", "bancos.exportar"), bancosH.Cuadre)
			scoped.GET("/bancos/cuadre/arbol", P("bancos.ver_dashboard"), bancosH.CuadreArbol)
			scoped.GET("/bancos/dashboard", P("bancos.ver_dashboard"), bancosH.Dashboard)
			scoped.GET("/bancos/analisis/serie-mensual", P("bancos.ver_dashboard"), bancosH.SerieMensual)
			scoped.GET("/bancos/analisis/calendario", P("bancos.ver_dashboard"), bancosH.CalendarioDiario)
			scoped.GET("/bancos/analisis/cuentas", P("bancos.ver_dashboard"), bancosH.ResumenPorCuenta)
			scoped.GET("/bancos/analisis/partidas", P("bancos.ver_analisis"), bancosH.AnalisisPartidas)
			// El día a día de unas partidas elegidas: CUÁNDO se movió, no si está mal.
			scoped.GET("/bancos/analisis/partidas/diario", P("bancos.ver_analisis"), bancosH.SerieDiariaPartidas)
			// El análisis en .xlsx. Mismo permiso que verlo: exportar no da acceso a nada que la
			// pantalla no muestre, y sin esto el análisis solo sale del sistema por captura.
			scoped.GET("/bancos/analisis/partidas/export", P("bancos.ver_analisis"), bancosH.ExportarAnalisis)
			// El flujo esperado de los próximos meses, estimado por el PATRÓN histórico: la
			// cartera de CxP está vencida al 99,9 %, así que proyectar por vencimiento no
			// proyectaría nada. Va con el permiso de PROYECCIONES y no con el de análisis
			// —aunque lea los mismos datos— porque es donde alguien lo busca: la pregunta
			// «¿cómo vengo?» y la pregunta «¿qué viene?» las hacen personas distintas.
			scoped.GET("/bancos/analisis/flujo", P("bancos.ver_proyecciones"), bancosH.FlujoProyectado)
			// Dimensiones del gasto (departamento y sede) y control presupuestario.
			scoped.GET("/bancos/catalogo/sedes", PAlguno("bancos.ver", "inventario.ver", "cxc.ver"), bancosH.Sedes)
			scoped.GET("/bancos/catalogo/departamentos", P("bancos.ver"), bancosH.Departamentos)
			// «Mi presupuesto» (mig 0124): el mismo control, recortado a las áreas de la persona,
			// para quien NO entra a Bancos. Endpoint PROPIO y no este con un filtro: el de abajo lo
			// usan otras superficies con permiso de Finanzas.
			scoped.GET("/bancos/mi-presupuesto", P("bancos.ver_mi_presupuesto"), bancosH.MiPresupuesto)
			// La mitad de INGRESO (mig 0125): por PARTIDA, porque las de ingreso son canales de
			// cobro y no áreas. Permiso aparte: hay quien ve solo gasto.
			scoped.GET("/bancos/mi-ingreso", P("bancos.ver_mi_ingreso"), bancosH.MiIngreso)
			// El detalle de las dos: «¿en qué se me fue?» y «¿en qué mes?». Reusan el cálculo de
			// Finanzas (Control y presupuesto / Análisis) recortado al alcance de la persona.
			scoped.GET("/bancos/mi-presupuesto/partidas", P("bancos.ver_mi_presupuesto"), bancosH.MisPartidasDeArea)
			scoped.GET("/bancos/mi-ingreso/serie", P("bancos.ver_mi_ingreso"), bancosH.MiSerieDeIngreso)
			// El mes a mes: cada mes contra SU propio presupuesto (o su meta). Es lo que hace que
			// el número signifique algo cuando el presupuesto no cubre todo el rango.
			scoped.GET("/bancos/mi-presupuesto/meses", P("bancos.ver_mi_presupuesto"), bancosH.MiPresupuestoMesAMes)
			scoped.GET("/bancos/mi-ingreso/meses", P("bancos.ver_mi_ingreso"), bancosH.MiIngresoMesAMes)
			// «Qué ve» una persona, desde su ficha en Usuarios. Mismo permiso que esa pantalla:
			// decir qué datos alcanza cada quien ES administrar usuarios. OJO: las áreas escriben
			// `departamento_validador`, la MISMA tabla con la que CxP decide quién valida las
			// facturas del departamento; la pantalla lo avisa.
			scoped.GET("/bancos/usuarios/:id/alcance", P("admin.roles"), bancosH.AlcanceDeUsuario)
			scoped.PUT("/bancos/usuarios/:id/alcance/areas", P("admin.roles"), bancosH.GuardarAreasDeUsuario)
			scoped.PUT("/bancos/usuarios/:id/alcance/partidas", P("admin.roles"), bancosH.GuardarPartidasDeUsuario)
			scoped.GET("/bancos/control", P("bancos.ver_control"), bancosH.ControlPresupuestario)
			scoped.GET("/bancos/control/export", P("bancos.ver_control"), bancosH.ExportarControl)
			scoped.GET("/bancos/control/partidas", P("bancos.ver_control"), bancosH.PartidasDeDimension)
			scoped.GET("/bancos/presupuesto", P("bancos.ver_control"), bancosH.Presupuesto)
			// Quién tocó el presupuesto (15-dic-2026). La auditoría se grababa desde agosto y
			// esta es la primera forma de leerla sin entrar a la base.
			scoped.GET("/bancos/presupuesto/auditoria", P("bancos.ver_control"), bancosH.AuditoriaDePresupuesto)
			scoped.GET("/bancos/catalogo/sedes/:id/uso", P("bancos.ver"), bancosH.UsoDeSede)
			scoped.GET("/bancos/catalogo/departamentos/:id/uso", P("bancos.ver"), bancosH.UsoDeDepartamento)
			scoped.POST("/bancos/catalogo/sedes", P("bancos.catalogo"), bancosH.CrearSede)
			scoped.PATCH("/bancos/catalogo/sedes/:id", P("bancos.catalogo"), bancosH.ActualizarSede)
			scoped.POST("/bancos/catalogo/sedes/:id/activo", P("bancos.catalogo"), bancosH.CambiarActivoSede)
			scoped.DELETE("/bancos/catalogo/sedes/:id", P("bancos.catalogo"), bancosH.EliminarSede)
			// El catálogo de departamentos es la MISMA tabla que administra CxP (mig 0026). Acá se
			// abre la segunda puerta, con el permiso de catálogo de Bancos.
			scoped.POST("/bancos/catalogo/departamentos", P("bancos.catalogo"), bancosH.CrearDepartamento)
			scoped.PATCH("/bancos/catalogo/departamentos/:id", P("bancos.catalogo"), bancosH.ActualizarDepartamento)
			scoped.POST("/bancos/catalogo/departamentos/:id/activo", P("bancos.catalogo"), bancosH.CambiarActivoDepartamento)
			scoped.DELETE("/bancos/catalogo/departamentos/:id", P("bancos.catalogo"), bancosH.EliminarDepartamento)

			// Gerencias: el nivel con el que lee la Gerencia General (migración 0130).
			//
			// Listarlas va con `bancos.ver` y no con `bancos.gerencias`: el selector de la pantalla
			// del jefe de área las necesita para mostrarle a cuál pertenece, y eso no es administrar.
			scoped.GET("/bancos/gerencias", P("bancos.ver"), bancosH.Gerencias)
			scoped.POST("/bancos/gerencias", P("bancos.gerencias"), bancosH.CrearGerencia)
			scoped.PATCH("/bancos/gerencias/:id", P("bancos.gerencias"), bancosH.ActualizarGerencia)
			scoped.POST("/bancos/gerencias/:id/activo", P("bancos.gerencias"), bancosH.CambiarActivoGerencia)
			scoped.DELETE("/bancos/gerencias/:id", P("bancos.gerencias"), bancosH.EliminarGerencia)
			scoped.POST("/bancos/catalogo/departamentos/:id/gerencia", P("bancos.gerencias"), bancosH.AtribuirDepartamento)

			// Los umbrales: leerlos lo puede todo el que ve el control —necesita saber contra qué
			// porcentaje se lo está juzgando—; fijarlos es una decisión de Finanzas o del GG.
			scoped.GET("/bancos/politica-presupuesto", P("bancos.ver_control"), bancosH.PoliticaPresupuesto)
			scoped.PUT("/bancos/politica-presupuesto", P("bancos.politica_presupuesto"), bancosH.GuardarPoliticaPresupuesto)
			scoped.PATCH("/bancos/clasificaciones/:id/dimensiones", P("bancos.catalogo"), bancosH.AsignarDimensionesPartida)
			scoped.PATCH("/bancos/movimientos/:id/dimensiones", P("bancos.clasificar"), bancosH.AsignarDimensionesMovimiento)
			// Escribir el presupuesto: permiso PROPIO desde la mig 0138. Vivía bajo `bancos.ajustes`
			// —el de la tolerancia de traslado—, cuya etiqueta ni mencionaba el presupuesto: quien
			// repartía accesos entregaba sin saberlo el poder de reescribir el año de toda la empresa.
			scoped.PUT("/bancos/presupuesto", P("bancos.cargar_presupuesto"), bancosH.GuardarPresupuesto)
			scoped.PUT("/bancos/presupuesto/rango", P("bancos.cargar_presupuesto"), bancosH.GuardarPresupuestoEnRango)
			scoped.DELETE("/bancos/presupuesto", P("bancos.cargar_presupuesto"), bancosH.BorrarPresupuesto)
			scoped.GET("/bancos/proyecciones", P("bancos.ver_proyecciones"), bancosH.Proyeccion)
			scoped.POST("/bancos/proyecciones", P("bancos.ver_proyecciones"), bancosH.GuardarEscenario)
			scoped.GET("/bancos/proyecciones/escenarios", P("bancos.ver_proyecciones"), bancosH.Escenarios)
			scoped.GET("/bancos/traslados/propuestas", P("bancos.ver_clasificar"), bancosH.PropuestasTraslados)
			// Tesorería: saldo diario por cuenta y checklist de carga del mes
			scoped.GET("/bancos/tesoreria", P("bancos.ver_saldos"), bancosH.Tesoreria)
			scoped.PUT("/bancos/saldos", P("bancos.saldos"), bancosH.GuardarSaldos)
			scoped.GET("/bancos/carga", P("bancos.ver_saldos"), bancosH.CargaDelPeriodo)
			// Conciliación bancaria mensual: acta por cuenta, partidas en tránsito y firma.
			// Quien captura el saldo no firma el acta ni congela el día (segregación).
			// Patrones: agrupa lo que quedó sin clasificar y propone la regla de cada grupo.
			scoped.GET("/bancos/patrones", P("bancos.ver_clasificar"), bancosH.Patrones)
			// Huella Bancos↔CxP: empareja los pagos del banco con su factura. Corre solo al
			// importar; el endpoint sirve para repetirlo sobre lo ya cargado.
			scoped.POST("/bancos/conciliacion-cxp", P("cxp.tesoreria"), bancosH.ConciliarCxP)
			// Enlazar a mano un débito con su factura, para lo que el barrido por huella no puede
			// resolver (hallazgo 3.1). Mismo permiso que el barrido: es la misma afirmación —este
			// movimiento es el pago de esta factura— hecha por una persona en vez de por el código.
			scoped.POST("/bancos/conciliacion-cxp/enlazar", P("cxp.tesoreria"), bancosH.EnlazarPagoAMano)
			// Y la vuelta: sin ella, emparejar el par equivocado dejaba la factura cerrada contra
			// plata ajena sin forma de deshacerlo. Mismo permiso: es la misma decisión.
			scoped.POST("/bancos/conciliacion-cxp/desenlazar", P("cxp.tesoreria"), bancosH.DesenlazarPago)
			scoped.GET("/bancos/conciliacion", P("bancos.ver_conciliacion"), bancosH.Conciliacion)
			scoped.POST("/bancos/conciliacion/partidas", P("bancos.conciliar"), bancosH.RegistrarPartida)
			scoped.DELETE("/bancos/conciliacion/partidas/:id", P("bancos.conciliar"), bancosH.AnularPartida)
			scoped.POST("/bancos/conciliacion/firmar", P("bancos.conciliar"), bancosH.FirmarActa)
			scoped.POST("/bancos/saldos/revisar", P("bancos.saldos_revisar"), bancosH.RevisarSaldos)
			scoped.GET("/bancos/periodos/:anio/:mes", P("bancos.ver"), bancosH.EstadoPeriodo)
			// Importar
			scoped.POST("/bancos/importaciones", P("bancos.importar"), bancosH.Subir)
			scoped.GET("/bancos/importaciones/:id/preview", P("bancos.importar"), bancosH.Preview)
			scoped.POST("/bancos/importaciones/:id/confirmar", P("bancos.importar"), bancosH.Confirmar)
			// Cargar HISTÓRICO (mig 0087): UN archivo con varias cuentas y varios meses. Es el mismo
			// permiso que importar —es la misma acción, cargar movimientos— y los mismos dos pasos.
			scoped.POST("/bancos/importaciones/historico", P("bancos.importar"), bancosH.SubirHistorico)

			// Formatos de banco configurables (mig 0108): enseñarle al sistema a leer un banco
			// que no viene de fábrica. Permiso PROPIO y no `bancos.importar`: importar es la
			// tarea diaria; definir en qué columna viene el débito afecta todo lo que se cargue
			// después, y un formato con los montos cambiados ensucia la contabilidad entera.
			scoped.GET("/bancos/formatos", P("bancos.formatos"), bancosH.FormatosDeBancoHandler)
			scoped.POST("/bancos/formatos", P("bancos.formatos"), bancosH.GuardarFormatoBancoHandler)
			scoped.DELETE("/bancos/formatos/:id", P("bancos.formatos"), bancosH.BorrarFormatoBancoHandler)
			// Probar NO guarda: corre el formato contra un archivo de verdad y devuelve lo que
			// entendió, para poder corregir las columnas antes de que el formato exista.
			scoped.POST("/bancos/formatos/probar", P("bancos.formatos"), bancosH.ProbarFormatoBancoHandler)

			// Pagos que el sistema ANTERIOR ya tenía aplicados (mig 0091). El movimiento queda
			// sellado y sigue visible; esto NO lo enlaza a una factura del ERP.
			//
			// Leer el resumen pide el permiso de la conciliación —es una cifra de cuadre, no de
			// importación—; cargar pide `bancos.importar`; y revertir una carga entera pide el
			// mismo permiso que revertir una carga de banco, porque las dos deshacen en bloque.
			scoped.GET("/bancos/pagos-externos", P("bancos.ver_conciliacion"), bancosH.ResumenPagosExternos)
			scoped.POST("/bancos/pagos-externos/previsualizar", P("bancos.importar"), bancosH.PrevisualizarPagosExternos)
			scoped.POST("/bancos/pagos-externos/confirmar", P("bancos.importar"), bancosH.ConfirmarPagosExternos)
			scoped.POST("/bancos/pagos-externos/:carga/revertir", P("bancos.revertir_importacion"), bancosH.RevertirPagosExternos)
			scoped.GET("/bancos/importaciones/historico/:id", P("bancos.importar"), bancosH.PreviewHistorico)
			scoped.POST("/bancos/importaciones/historico/:id/confirmar", P("bancos.importar"), bancosH.ConfirmarHistorico)
			// Revertir una CARGA entera (mig 0085): el historial de cargas lo ve quien importa, pero
			// sacar plata de los libros es del Admin o del Director Financiero, y por eso la reversa
			// tiene su propio permiso.
			scoped.GET("/bancos/importaciones", P("bancos.importar"), bancosH.Importaciones)
			scoped.POST("/bancos/importaciones/:id/revertir", P("bancos.revertir_importacion"), bancosH.RevertirImportacion)
			// Sacar UN movimiento de los libros (mig 0093), para el duplicado que el banco mete
			// cuando le cambia el formato al consecutivo. Hasta ahora la única salida era revertir
			// la carga entera, que en la práctica significaba no sacarlo.
			//
			// Excluir e incluir van con el mismo permiso —es la misma autoridad en las dos
			// direcciones—, pero LEER quién sacó qué va con el permiso de ver: plata fuera de los
			// libros que solo puede mirar quien la sacó no es auditable.
			scoped.POST("/bancos/movimientos/:id/excluir", P("bancos.excluir_movimiento"), bancosH.ExcluirMovimiento)
			scoped.POST("/bancos/movimientos/:id/incluir", P("bancos.excluir_movimiento"), bancosH.IncluirMovimiento)
			scoped.GET("/bancos/movimientos/excluidos", P("bancos.ver_clasificar"), bancosH.ExcluidosAMano)
			scoped.GET("/bancos/movimientos/duplicados", P("bancos.ver_clasificar"), bancosH.DuplicadosSospechosos)
			// Reemisiones del banco (mig 0118): el mismo hecho que vuelve a entrar otro día. Se LEE
			// con el permiso de ver —quien cierra el mes tiene que poder auditarlo— y se ESCRIBE con
			// el de excluir, porque enlazar saca plata de los libros.
			scoped.GET("/bancos/movimientos/reemisiones", P("bancos.ver_clasificar"), bancosH.Reemisiones)
			scoped.GET("/bancos/movimientos/reemisiones/candidatos", P("bancos.ver_clasificar"), bancosH.CandidatosReemision)
			scoped.POST("/bancos/movimientos/:id/reemplaza", P("bancos.excluir_movimiento"), bancosH.EnlazarReemision)
			scoped.POST("/bancos/movimientos/:id/deshacer-reemplazo", P("bancos.excluir_movimiento"), bancosH.DeshacerReemision)
			// Dividir un movimiento entre partidas (mig 0094): el recibo de luz que trae un
			// proyecto especial adentro. El hecho bancario queda intacto —misma fecha, mismo
			// consecutivo, misma descripción— y la suma de las partes da lo que trajo el banco.
			//
			// VER el reparto va con el permiso de leer: quien revisa una partida tiene que poder
			// saber que ese gasto es parte de un movimiento mayor.
			scoped.POST("/bancos/movimientos/:id/dividir", P("bancos.dividir_movimiento"), bancosH.DividirMovimiento)
			scoped.POST("/bancos/movimientos/:id/deshacer-division", P("bancos.dividir_movimiento"), bancosH.DeshacerDivision)
			scoped.GET("/bancos/movimientos/:id/partes", P("bancos.ver_clasificar"), bancosH.PartesDeMovimiento)
			scoped.POST("/bancos/importaciones/:id/deshacer-reversa", P("bancos.revertir_importacion"), bancosH.DeshacerReversaImportacion)
			// Clasificar
			scoped.PATCH("/bancos/movimientos/:id/clasificacion", P("bancos.clasificar"), bancosH.Reclasificar)
			scoped.POST("/bancos/movimientos/clasificar-masivo", P("bancos.clasificar"), bancosH.ClasificarMasivo)
			// Traer a bloque la clasificación hecha en Excel: la plantilla se baja, se llena y se sube.
			scoped.GET("/bancos/movimientos/plantilla-clasificacion", P("bancos.exportar"), bancosH.PlantillaClasificacion)
			scoped.POST("/bancos/movimientos/clasificar-excel", P("bancos.clasificar"), bancosH.ImportarClasificacionExcel)
			// Reglas del motor
			scoped.POST("/bancos/reglas", P("bancos.reglas"), bancosH.CrearRegla)
			scoped.PATCH("/bancos/reglas/:id", P("bancos.reglas"), bancosH.ActualizarRegla)
			scoped.DELETE("/bancos/reglas/:id", P("bancos.reglas"), bancosH.EliminarRegla)
			// Catálogo
			// Diccionario del catálogo: Concepto › Clasificación + palabras clave, portable.
			// Importar exige bancos.reglas porque una fila con palabras clave crea una regla.
			scoped.GET("/bancos/catalogo/diccionario", P("bancos.exportar"), bancosH.ExportarDiccionario)
			scoped.POST("/bancos/catalogo/diccionario", P("bancos.reglas"), bancosH.ImportarDiccionario)
			scoped.POST("/bancos/catalogo/conceptos", P("bancos.catalogo"), bancosH.CrearConcepto)
			scoped.PATCH("/bancos/catalogo/conceptos/:id", P("bancos.catalogo"), bancosH.RenombrarConcepto)
			scoped.DELETE("/bancos/catalogo/conceptos/:id", P("bancos.catalogo"), bancosH.EliminarConcepto)
			scoped.POST("/bancos/catalogo/clasificaciones", P("bancos.catalogo"), bancosH.CrearClasificacion)
			scoped.PATCH("/bancos/catalogo/clasificaciones/:id", P("bancos.catalogo"), bancosH.RenombrarClasificacion)
			scoped.DELETE("/bancos/catalogo/clasificaciones/:id", P("bancos.catalogo"), bancosH.EliminarClasificacion)
			scoped.POST("/bancos/catalogo/bancos", P("bancos.catalogo"), bancosH.CrearBanco)
			scoped.PATCH("/bancos/catalogo/bancos/:id", P("bancos.catalogo"), bancosH.RenombrarBanco)
			scoped.POST("/bancos/catalogo/cuentas", P("bancos.catalogo"), bancosH.CrearCuenta)
			scoped.PATCH("/bancos/catalogo/cuentas/:id", P("bancos.catalogo"), bancosH.ActualizarCuenta)
			// Corregir lo que se creó mal: eliminar si no tiene nada colgando, desactivar si
			// sí, y fusionar dos entradas del catálogo moviéndoles todo lo que las usa.
			scoped.DELETE("/bancos/catalogo/bancos/:id", P("bancos.catalogo"), bancosH.EliminarBanco)
			scoped.POST("/bancos/catalogo/bancos/:id/activo", P("bancos.catalogo"), bancosH.CambiarActivoBanco)
			scoped.GET("/bancos/catalogo/cuentas/:id/uso", P("bancos.ver"), bancosH.UsoDeCuenta)
			scoped.DELETE("/bancos/catalogo/cuentas/:id", P("bancos.catalogo"), bancosH.EliminarCuenta)
			scoped.POST("/bancos/catalogo/cuentas/:id/activo", P("bancos.catalogo"), bancosH.CambiarActivoCuenta)
			scoped.POST("/bancos/catalogo/conceptos/:id/fusionar", P("bancos.catalogo"), bancosH.FusionarConcepto)
			scoped.POST("/bancos/catalogo/clasificaciones/:id/fusionar", P("bancos.catalogo"), bancosH.FusionarClasificacion)
			// Tipo de cambio
			scoped.POST("/bancos/cotizaciones", P("bancos.tc_registrar"), bancosH.RegistrarCotizacion)
			scoped.POST("/bancos/tipo-cambio/sync", P("bancos.tc_registrar"), bancosH.SincronizarBCCR)
			scoped.POST("/bancos/tipo-cambio/:anio/:mes/congelar", P("bancos.tc_congelar"), bancosH.CongelarTC)
			// Ajustes
			scoped.PATCH("/bancos/parametros/tolerancia", P("bancos.ajustes"), bancosH.ActualizarTolerancia)
			// Exportar
			scoped.GET("/bancos/exportaciones/movimientos", P("bancos.exportar"), bancosH.ExportarMovimientos)
			scoped.GET("/bancos/exportaciones/cuadre", P("bancos.exportar"), bancosH.ExportarCuadre)
			// Traslados
			scoped.POST("/bancos/traslados/emparejar", P("bancos.traslados"), bancosH.EmparejarTraslado)
			scoped.POST("/bancos/traslados/desemparejar", P("bancos.traslados"), bancosH.DesemparejarTraslado)
			// Cerrar período
			scoped.POST("/bancos/periodos/:anio/:mes/cerrar", P("bancos.cerrar_periodo"), bancosH.CerrarPeriodo)

			// ── Módulo CxP ──
			// Lectura (cxp.ver)
			scoped.GET("/cxp/dashboard", P("cxp.dashboard"), cxpH.Dashboard)
			scoped.GET("/cxp/bandeja", P("cxp.ver"), cxpH.Bandeja)
			// Facturas repetidas (mig 0140): ver la lista es `cxp.ver`; anular una es anular, así que
			// pide el mismo permiso con el que se anula desde el expediente.
			scoped.GET("/cxp/repetidos", P("cxp.ver"), cxpH.RepetidosHandler)
			scoped.POST("/cxp/repetidos/anular", P("cxp.revisar"), cxpH.AnularRepetidaHandler)
			scoped.POST("/cxp/repetidos/revisado", P("cxp.revisar"), cxpH.RevisarRepetidoHandler)
			scoped.GET("/cxp/catalogo/subclasificaciones", P("cxp.ver"), cxpH.ListarSubclasificaciones)
			// ── La SEGUNDA PUERTA del catálogo de gasto: la de Contabilidad ──
			//
			// Mismo catálogo que Bancos (mismas tablas), otra puerta y otro permiso. Es el patrón que
			// ya usa el catálogo de departamentos, más abajo.
			//
			// Existe porque una factura de un gasto que no está en el catálogo no se puede clasificar
			// y queda trancada: el 2026-09-03 había 834 facturas sin clasificar esperando validación
			// de área, con solo 4 de 22 conceptos visibles para CxP. El handler fuerza el alcance —solo
			// rubros visibles para CxP— y lo creado nace visible para CxP.
			scoped.POST("/cxp/catalogo/conceptos", P("cxp.catalogo"), bancosH.CrearConceptoCxP)
			scoped.PATCH("/cxp/catalogo/conceptos/:id", P("cxp.catalogo"), bancosH.RenombrarConceptoCxP)
			scoped.POST("/cxp/catalogo/clasificaciones", P("cxp.catalogo"), bancosH.CrearClasificacionCxP)
			scoped.PATCH("/cxp/catalogo/clasificaciones/:id", P("cxp.catalogo"), bancosH.RenombrarClasificacionCxP)
			// Prioridades de pago configurables (mig 0121). Se LEEN con `cxp.ver` porque la Bandeja
			// necesita el catálogo para dibujar las insignias y el selector; se CONFIGURAN con
			// `cxp.catalogo`, igual que el resto del catálogo de CxP.
			scoped.GET("/cxp/prioridades", P("cxp.ver"), cxpH.ListarPrioridades)
			scoped.POST("/cxp/prioridades", P("cxp.catalogo"), cxpH.CrearPrioridad)
			scoped.PATCH("/cxp/prioridades/:id", P("cxp.catalogo"), cxpH.ActualizarPrioridad)
			scoped.DELETE("/cxp/prioridades/:id", P("cxp.catalogo"), cxpH.EliminarPrioridad)
			scoped.GET("/cxp/departamentos", P("cxp.ver"), cxpH.ListarDepartamentos)
			scoped.GET("/cxp/departamentos/:id/validadores", P("cxp.ver"), cxpH.ListarValidadores)
			scoped.GET("/cxp/usuarios", P("cxp.departamentos"), cxpH.ListarUsuarios)
			scoped.GET("/cxp/proveedores", P("cxp.ver"), cxpH.ListarProveedores)
			scoped.GET("/cxp/proveedores/:id", P("cxp.ver"), cxpH.ProveedorPorID)
			scoped.GET("/cxp/proveedores/:id/gastos", P("cxp.ver"), cxpH.GastosDeProveedor)
			// El candado del contado, desde la ficha del proveedor (mig 0097): ver qué quedó
			// trancado es lectura; levantarlo tiene permiso propio, porque es la última barrera
			// contra el doble pago de una factura que pudo haberse pagado por caja chica.
			scoped.GET("/cxp/proveedores/:id/bloqueadas", P("cxp.ver"), cxpH.FacturasDeContado)
			// El convenio del proveedor en LOTE (21-oct-2026). La regla que esquiva el candado del
			// contado existe desde la 0097 y estaba en 0 de 649 proveedores: no faltaba la función,
			// faltaba poder aplicarla sin entrar 649 veces y saber a cuáles conviene.
			scoped.GET("/cxp/proveedores/candidatos-convenio", P("cxp.ver"), cxpH.CandidatosConvenioHandler)
			scoped.POST("/cxp/proveedores/bloqueadas", P("cxp.ver"), cxpH.BloqueadasDeProveedoresHandler)
			scoped.GET("/cxp/documentos", P("cxp.ver"), cxpH.ListarDocumentos)
			scoped.GET("/cxp/documentos/:id", P("cxp.ver"), cxpH.DocumentoPorID)
			scoped.GET("/cxp/documentos/:id/historial", P("cxp.ver"), cxpH.HistorialDocumento)
			scoped.GET("/cxp/documentos/:id/comprobante", P("cxp.ver"), cxpH.DescargarComprobante)
			// La bitácora de envíos del comprobante NO estrena permiso: leer el historial de una
			// factura es leer su expediente. Un permiso por botón es lo que vuelve inusable la
			// matriz. OJO: por eso acá NO va el detalle técnico del fallo — cxp.ver lo tienen siete
			// roles y la configuración del correo, uno.
			scoped.GET("/cxp/documentos/:id/comprobante/envios", P("cxp.ver"), cxpH.EnviosComprobante)
			scoped.GET("/cxp/documentos/:id/anticipos", P("cxp.ver"), cxpH.AplicacionesDocumento)
			// El detalle de líneas es parte del expediente de la factura: no estrena permiso.
			scoped.GET("/cxp/documentos/:id/lineas", P("cxp.ver"), cxpH.LineasDeDocumento)

			// Análisis de gasto por ítem. La CARGA del detalle va con `cxp.importar` porque es
			// cargar documentos; la LECTURA con `cxp.gasto`, que es la pantalla nueva.
			scoped.POST("/cxp/detalle/xml", P("cxp.importar"), cxpH.CargarDetalleXML)
			// El relleno desde lo YA recibido: no sube archivos, lee los XML que el buzón dejó
			// guardados. Mismo permiso que la carga, porque es la misma operación por otra puerta.
			scoped.POST("/cxp/detalle/desde-recepcion", P("cxp.importar"), cxpH.RellenarDetalle)
			scoped.GET("/cxp/gasto", P("cxp.gasto"), cxpH.AnalisisGasto)
			scoped.GET("/cxp/gasto/:cabys", P("cxp.gasto"), cxpH.ComprasDeItem)
			scoped.GET("/cxp/anticipos/disponibles", P("cxp.ver"), cxpH.AnticiposDisponibles)
			scoped.GET("/cxp/anticipos", P("cxp.ver"), cxpH.AnticiposEmpresa)
			scoped.GET("/cxp/lotes", P("cxp.ver"), cxpH.ListarLotes)
			// Clasificar / priorizar
			scoped.POST("/cxp/catalogo/subclasificaciones", P("cxp.clasificar"), cxpH.CrearSubclasificacion)
			scoped.PATCH("/cxp/documentos/:id/clasificacion", P("cxp.clasificar"), cxpH.ClasificarDocumento)
			scoped.POST("/cxp/documentos/clasificar-masivo", P("cxp.clasificar"), cxpH.ClasificarMasivo)
			scoped.POST("/cxp/documentos/tipo-masivo", P("cxp.clasificar"), cxpH.TipoMasivo)
			scoped.POST("/cxp/documentos/prioridad-masiva", P("cxp.clasificar"), cxpH.PrioridadMasiva)
			// Revisar (incluye transiciones de gestión: denegar/anular/liquidar/rebotar)
			scoped.POST("/cxp/documentos/:id/revisar", P("cxp.revisar"), cxpH.RevisarDocumento)
			// «Ya se pagó por otro medio» (mig 0102). Va con `cxp.revisar`, el mismo permiso que
			// gobierna anular: es la acción que hoy se usa para estas facturas, y el cierre
			// honesto no puede pedir más permiso que el deshonesto o nadie lo usaría.
			scoped.POST("/cxp/documentos/:id/cerrar-otro-medio", P("cxp.revisar"), cxpH.CerrarPorOtroMedio)
			scoped.POST("/cxp/documentos/transicion-masiva", P("cxp.revisar"), cxpH.TransicionMasiva)
			scoped.PATCH("/cxp/documentos/:id/departamento", P("cxp.clasificar"), cxpH.AsignarDepartamentoDocumento)
			// Validación por departamento (control operativo de área, previo a la aprobación financiera)
			scoped.POST("/cxp/documentos/:id/validar-depto", P("cxp.validar_depto"), cxpH.ValidarDeptoDocumento)
			scoped.POST("/cxp/documentos/:id/validar-escalado", P("cxp.validar_escalado"), cxpH.ValidarEscaladoDocumento)
			scoped.POST("/cxp/documentos/:id/devolver", P("cxp.validar_depto"), cxpH.DevolverDocumento)
			// Anticipos (netting): aplicar / reversar contra la factura (antes del pago)
			scoped.POST("/cxp/documentos/:id/anticipos", P("cxp.anticipos"), cxpH.AplicarAnticipoDocumento)
			scoped.POST("/cxp/documentos/:id/anticipos/lote", P("cxp.anticipos"), cxpH.AplicarAnticiposLoteDocumento)
			scoped.DELETE("/cxp/documentos/:id/anticipos/:aplicacionId", P("cxp.anticipos"), cxpH.ReversarAnticipoDocumento)
			// Aprobar
			scoped.POST("/cxp/documentos/:id/aprobar", P("cxp.aprobar"), cxpH.AprobarDocumento)
			// Facturas «de Contabilidad»: las que no tienen área operativa que las valide
			// (honorarios contables, timbres, comisiones bancarias, Hacienda, auditoría). Vía
			// propia porque el Supervisor Financiero no tiene `cxp.aprobar` y el middleware lo
			// cortaría antes de llegar a la regla. El servicio verifica que la factura ESTÉ
			// marcada, así que este permiso no sirve para aprobar cualquier otra.
			scoped.POST("/cxp/documentos/:id/aprobar-contabilidad", P("cxp.aprobar_contabilidad"), cxpH.AprobarDocumentoContabilidad)
			scoped.PATCH("/cxp/documentos/:id/contabilidad", P("cxp.marcar_contabilidad"), cxpH.MarcarDocumentoContabilidad)
			scoped.PATCH("/cxp/proveedores/:id/contabilidad", P("cxp.marcar_contabilidad"), cxpH.MarcarProveedorContabilidad)
			scoped.PATCH("/cxp/contabilidad/conceptos/:id", P("cxp.marcar_contabilidad"), cxpH.MarcarConceptoContabilidad)
			scoped.PATCH("/cxp/contabilidad/clasificaciones/:id", P("cxp.marcar_contabilidad"), cxpH.MarcarClasificacionContabilidad)
			scoped.GET("/cxp/contabilidad/marcas", P("cxp.ver"), cxpH.MarcasContabilidad)
			// Umbrales de la validación por riesgo: mover uno cambia cuánto gasto se paga sin
			// revisión humana, así que va detrás de su propio permiso crítico.
			scoped.GET("/cxp/parametros", P("cxp.ver"), cxpH.ParametrosValidacion)
			scoped.PUT("/cxp/parametros/:clave", P("cxp.parametros"), cxpH.GuardarParametroValidacion)
			// Tesorería: programar / pagar / conciliar / archivo / lotes
			scoped.POST("/cxp/documentos/:id/programar", P("cxp.tesoreria"), cxpH.ProgramarDocumento)
			scoped.POST("/cxp/documentos/:id/pagar", P("cxp.tesoreria"), cxpH.PagarDocumento)
			scoped.POST("/cxp/documentos/:id/conciliar", P("cxp.tesoreria"), cxpH.ConciliarDocumento)
			scoped.GET("/cxp/pagos/archivo", P("cxp.tesoreria"), cxpH.ArchivoPago)
			scoped.POST("/cxp/pagos/archivo", P("cxp.tesoreria"), cxpH.ArchivoPagoLote)
			scoped.POST("/cxp/conciliacion/match", P("cxp.tesoreria"), cxpH.ConciliarMatch)
			scoped.POST("/cxp/lotes", P("cxp.tesoreria"), cxpH.CrearLote)
			scoped.GET("/cxp/lotes/:id/macro", P("cxp.tesoreria"), cxpH.MacroLote)
			// El reporte de «lo que se va a pagar» se LEE: permiso de ver, no de tesorería. Quien
			// revisa un corte antes de que se pague no siempre es quien lo sube al banco.
			scoped.GET("/cxp/lotes/:id/reporte", P("cxp.ver"), cxpH.ReporteLote)
			// El aviso de pago (mig 0117): el cuadro que se manda por correo al pagar. Verlo y
			// bajarlo cuesta `cxp.ver` —es el detalle del corte, que ya se puede ver—; corregir
			// su texto cuesta `cxp.tesoreria`, porque es lo que se le afirma al proveedor.
			// El cronograma de pago (mig 0122): lo que se manda ANTES de pagar, con los bancos de
			// donde salen los fondos. Verlo con `cxp.ver`; decidir cuenta, «por fuera» y tipo de
			// cambio son decisiones de tesorería.
			scoped.GET("/cxp/lotes/:id/cronograma", P("cxp.ver"), cxpH.CronogramaDeLote)
			scoped.GET("/cxp/lotes/:id/cronograma.xlsx", P("cxp.ver"), cxpH.CronogramaXLSX)
			scoped.PUT("/cxp/lotes/:id/cronograma/tipo-cambio", P("cxp.tesoreria"), cxpH.GuardarTCCronograma)
			scoped.PUT("/cxp/lotes/:id/cronograma/:proveedorId/cuenta", P("cxp.tesoreria"), cxpH.AsignarCuentaDePago)
			scoped.PUT("/cxp/lotes/:id/cronograma/:proveedorId/por-fuera", P("cxp.tesoreria"), cxpH.MarcarPorFuera)
			scoped.GET("/cxp/lotes/:id/aviso", P("cxp.ver"), cxpH.AvisoDeLoteHandler)
			scoped.GET("/cxp/lotes/:id/aviso.xlsx", P("cxp.ver"), cxpH.AvisoDeLoteXLSX)
			scoped.PUT("/cxp/lotes/:id/aviso/:proveedorId", P("cxp.tesoreria"), cxpH.GuardarTextoDeAvisoHandler)
			// El arqueo de excepción (hallazgo 3.1) y el corte del lote (3.3), mig 0104.
			//
			// LEER va con `cxp.ver`: es una cifra de cuadre y la primera que se pide en un arqueo,
			// así que tiene que alcanzarla quien audita, no solo quien paga.
			scoped.GET("/cxp/excepcion", P("cxp.ver"), cxpH.ReporteExcepcionHandler)
			// El pago parcial (mig 0105, hallazgo 3.5). Registrarlo va con `cxp.tesoreria` —es la
			// misma afirmación que conciliar, por un monto que no calza entero— y VOLVER A COBRAR
			// el resto lleva permiso propio: si la diferencia era una nota de crédito, cobrarla
			// otra vez le paga de más al proveedor.
			scoped.GET("/cxp/documentos/:id/saldo", P("cxp.ver"), cxpH.SaldoDeFacturaHandler)
			scoped.POST("/cxp/documentos/:id/pago-parcial", P("cxp.tesoreria"), cxpH.RegistrarPagoParcialHandler)
			scoped.POST("/cxp/documentos/:id/cobrar-saldo", P("cxp.cobrar_saldo"), cxpH.CobrarSaldoHandler)
			// La nota de crédito del proveedor (mig 0106, hallazgo 3.6). Va con `cxp.anticipos`,
			// el mismo permiso del otro neteo: las dos acciones mueven el NETO antes de aprobar y
			// separarlas obligaría a dar dos permisos para la misma facultad.
			scoped.GET("/cxp/notas-credito", P("cxp.ver"), cxpH.NotasDeCreditoHandler)
			scoped.GET("/cxp/documentos/:id/notas-credito", P("cxp.ver"), cxpH.NotasDeFacturaHandler)
			scoped.POST("/cxp/documentos/:id/nota-credito", P("cxp.anticipos"), cxpH.AplicarNotaCreditoHandler)
			scoped.DELETE("/cxp/notas-credito/aplicaciones/:id", P("cxp.anticipos"), cxpH.ReversarNotaCreditoHandler)
			scoped.GET("/cxp/lotes/:id/respaldo", P("cxp.ver"), cxpH.RespaldoDelLoteHandler)
			// CERRAR lo hace quien arma el lote y sube la macro: mismo permiso que crearlo.
			// Pedirle uno extra a la acción ordenada es la forma segura de que nadie la use.
			// El calendario de pagos (16-nov-2026): qué sale y en qué fecha, y qué venció
			// esperando. Se LEE, así que va con permiso de ver.
			scoped.GET("/cxp/calendario", P("cxp.ver"), cxpH.CalendarioDePagos)
			// La aprobación del corte (mig 0123): el paso que faltaba entre armar el listado y
			// pagar. Mandar a aprobar lo pide TESORERÍA; aprobar y devolver, la gerencia con su
			// permiso propio. Sin esa separación el control no existe.
			scoped.POST("/cxp/lotes/:id/mandar-a-aprobar", P("cxp.tesoreria"), cxpH.MandarLoteAAprobar)
			scoped.POST("/cxp/lotes/:id/aprobar", P("cxp.aprobar_lote"), cxpH.AprobarLote)
			scoped.POST("/cxp/lotes/:id/devolver", P("cxp.aprobar_lote"), cxpH.DevolverLote)
			scoped.POST("/cxp/lotes/:id/excluir/:documentoId", P("cxp.aprobar_lote"), cxpH.ExcluirFacturaDelLote)
			scoped.GET("/cxp/lotes/:id/excluidas", P("cxp.ver"), cxpH.ExcluidasDelLote)
			scoped.POST("/cxp/lotes/:id/cerrar", P("cxp.tesoreria"), cxpH.CerrarLoteHandler)
			// Botar un corte que todavía no salió de tesorería (mig 0129). Va con `cxp.tesoreria` y
			// no con `cxp.aprobar_lote`: excluir y devolver son la respuesta de la gerencia al corte
			// que le llegó; descartar es quien lo armó diciendo que no va.
			scoped.POST("/cxp/lotes/:id/descartar", P("cxp.tesoreria"), cxpH.DescartarLoteHandler)
			// Trabajar el borrador (7-dic-2026). Los tres son de quien ARMA el corte, así que van
			// con `cxp.tesoreria`: quitar del borrador NO es excluir —ese sigue siendo el verbo de
			// la gerencia, con su informe de control—, es ordenar lo propio antes de mandarlo.
			scoped.POST("/cxp/lotes/:id/agregar", P("cxp.tesoreria"), cxpH.AgregarAlLoteHandler)
			scoped.DELETE("/cxp/lotes/:id/facturas/:documentoId", P("cxp.tesoreria"), cxpH.QuitarDelLoteHandler)
			scoped.PUT("/cxp/lotes/:id/fecha-corte", P("cxp.tesoreria"), cxpH.CambiarFechaDeCorteHandler)
			// REABRIR sí lleva permiso propio: es levantar un control, no ejercerlo. Mismo
			// criterio que `cxp.liberar_pago`.
			scoped.POST("/cxp/lotes/:id/reabrir", P("cxp.reabrir_lote"), cxpH.ReabrirLoteHandler)
			scoped.GET("/cxp/lotes/:id/remesas", P("cxp.ver"), cxpH.RemesasLote)
			scoped.GET("/cxp/remesas/:id/aviso", P("cxp.ver"), cxpH.AvisoRemesa)
			// Nomenclatura interna del pago (A8, A9…). Se LEE con «ver» —cualquiera que lea el
			// estado de cuenta necesita la tabla de equivalencias— y se CAMBIA con el permiso del
			// catálogo: un código es un acuerdo de toda la empresa, no una preferencia de una
			// pantalla.
			scoped.GET("/cxp/nomenclaturas", P("cxp.ver"), cxpH.Nomenclaturas)
			scoped.PUT("/cxp/nomenclaturas", P("cxp.catalogo"), cxpH.AsignarNomenclatura)
			// Comprobantes
			scoped.POST("/cxp/documentos/:id/comprobante", P("cxp.comprobante"), cxpH.AdjuntarComprobante)
			scoped.POST("/cxp/documentos/:id/comprobante/enviar", P("cxp.comprobante"), cxpH.EnviarComprobante)
			// El texto del comprobante para WhatsApp. Mismo permiso que enviarlo por correo: es el
			// mismo acto —mandarle a un tercero el detalle de un pago— por otro canal.
			scoped.GET("/cxp/documentos/:id/comprobante/whatsapp", P("cxp.comprobante"), cxpH.MensajeWhatsAppComprobante)
			// La carpeta entera de una corrida. Mismo permiso que adjuntar de a uno: es la misma
			// escritura, cien veces. La previsualización también lo pide aunque solo lea, porque
			// la respuesta dice qué facturas existen con qué código, y eso es tanto como leer la
			// cartera por otra puerta.
			scoped.POST("/cxp/comprobantes/carpeta/previsualizar", P("cxp.comprobante"), cxpH.PrevisualizarCarpeta)
			scoped.POST("/cxp/comprobantes/carpeta", P("cxp.comprobante"), cxpH.AdjuntarCarpeta)
			// El control inverso —qué pagos todavía no tienen recibo— se LEE: lo consulta quien
			// revisa el expediente, no solo quien adjunta.
			scoped.GET("/cxp/comprobantes/pagos", P("cxp.ver"), cxpH.PagosConRecibo)
			// Proveedores
			scoped.POST("/cxp/proveedores", P("cxp.proveedores"), cxpH.CrearProveedor)
			scoped.PATCH("/cxp/proveedores/:id", P("cxp.proveedores"), cxpH.ActualizarProveedor)
			scoped.POST("/cxp/proveedores/:id/liberar", P("cxp.liberar_pago"), cxpH.LiberarParaPago)
			// Marcar el convenio NO libera nada: cambia lo que pasa con lo que entre de ahora en
			// adelante. Liberar lo ya bloqueado es otra decisión, con su propio permiso.
			scoped.POST("/cxp/proveedores/convenio-masivo", P("cxp.parametros"), cxpH.MarcarConvenioMasivoHandler)
			scoped.POST("/cxp/proveedores/liberar-masivo", P("cxp.liberar_pago"), cxpH.LiberarDeProveedoresHandler)
			scoped.POST("/cxp/proveedores/:id/desactivar", P("cxp.proveedores"), cxpH.DesactivarProveedor)
			// Departamentos (catálogo administrable)
			scoped.POST("/cxp/departamentos", P("cxp.departamentos"), cxpH.CrearDepartamento)
			scoped.PATCH("/cxp/departamentos/:id", P("cxp.departamentos"), cxpH.ActualizarDepartamento)
			scoped.POST("/cxp/departamentos/:id/desactivar", P("cxp.departamentos"), cxpH.DesactivarDepartamento)
			scoped.POST("/cxp/departamentos/:id/reactivar", P("cxp.departamentos"), cxpH.ReactivarDepartamento)
			scoped.POST("/cxp/departamentos/:id/validadores", P("cxp.departamentos"), cxpH.AsignarValidador)
			scoped.DELETE("/cxp/departamentos/:id/validadores/:usuarioId", P("cxp.departamentos"), cxpH.QuitarValidador)
			// Caja chica (fondo fijo): fondos, vales y reposición
			scoped.GET("/cxp/cajas", P("cxp.caja_ver"), cxpH.ListarFondos)
			scoped.POST("/cxp/cajas", P("cxp.caja_administrar"), cxpH.CrearFondo)
			scoped.PATCH("/cxp/cajas/:id", P("cxp.caja_administrar"), cxpH.ActualizarFondo)
			scoped.POST("/cxp/cajas/:id/desactivar", P("cxp.caja_administrar"), cxpH.DesactivarFondo)
			scoped.GET("/cxp/cajas/:id/vales", P("cxp.caja_ver"), cxpH.ListarVales)
			scoped.POST("/cxp/cajas/:id/vales", P("cxp.caja_vale"), cxpH.CrearVale)
			scoped.POST("/cxp/cajas/:id/vales/:valeId/anular", P("cxp.caja_vale"), cxpH.AnularVale)
			scoped.POST("/cxp/cajas/:id/reposicion", P("cxp.caja_reponer"), cxpH.GenerarReposicion)
			// Importar facturación (+ alta manual de documento)
			scoped.POST("/cxp/documentos", P("cxp.importar"), cxpH.CrearDocumento)
			// Carga masiva de IBAN: sin cuenta destino el banco rechaza la línea de la macro.
			scoped.GET("/cxp/proveedores/sin-iban", P("cxp.ver"), cxpH.ProveedoresSinIBAN)
			scoped.POST("/cxp/proveedores/iban/preview", P("cxp.proveedores"), cxpH.PrevisualizarIBAN)
			scoped.POST("/cxp/proveedores/iban", P("cxp.proveedores"), cxpH.CargarIBAN)
			scoped.POST("/cxp/importaciones", P("cxp.importar"), cxpH.SubirImportacion)
			scoped.POST("/cxp/importaciones/confirmar", P("cxp.importar"), cxpH.ConfirmarImportacion)

			// Bandeja de recepción: lo que llegó por correo y la cola de errores.
			scoped.GET("/cxp/recepciones", P("cxp.recepcion"), cxpH.Recepciones)
			scoped.POST("/cxp/recepciones/:id/reintentar", P("cxp.recepcion"), cxpH.ReintentarRecepcion)
			scoped.GET("/cxp/recepciones/:id/archivo", P("cxp.recepcion"), cxpH.ArchivoRecepcion)
			// El VISOR: la factura interpretada, para poder VER qué se compró. Mismo permiso que
			// el resto de la recepción: es la misma lectura, por otra puerta.
			scoped.GET("/cxp/recepciones/:id/comprobante", P("cxp.recepcion"), cxpH.ComprobanteRecepcion)
			// Buzones de recepción: crear una fuente crea una CREDENCIAL y decide de qué empresa
			// son las facturas que entran, así que va con quien configura, no con quien opera.
			scoped.GET("/cxp/fuentes", P("cxp.fuentes"), cxpH.Fuentes)
			scoped.POST("/cxp/fuentes", P("cxp.fuentes"), cxpH.CrearFuente)
			scoped.POST("/cxp/fuentes/:id/rotar", P("cxp.fuentes"), cxpH.RotarTokenFuente)
			scoped.PATCH("/cxp/fuentes/:id", P("cxp.fuentes"), cxpH.CambiarEstadoFuente)

			// ── Responsabilidades mensuales (mig 0082): lo que se ESPERA, no lo que llegó ──
			//
			// El alcance de lo que cada quien VE lo resuelve el service (partidas del rol +
			// aquello de lo que es titular). Acá el permiso solo dice si puede abrir la puerta:
			// leer pide cualquiera de los dos permisos de lectura, porque el recorte fino va
			// adentro y no en la ruta.
			lectura := PAlguno("cxp.responsabilidades.ver", "cxp.responsabilidades.ver_mias")
			scoped.GET("/cxp/responsabilidades", lectura, cxpH.Responsabilidades)
			scoped.GET("/cxp/responsabilidades/mes", lectura, cxpH.MesDeResponsabilidades)
			// «Mis responsabilidades» no pide permiso de módulo: lo que te asignaron, lo ves.
			// Negarle a alguien la lista de lo que él mismo tiene que cumplir no protege nada.
			scoped.GET("/cxp/responsabilidades/mias", cxpH.MisResponsabilidades)
			scoped.GET("/cxp/responsabilidades/:id", lectura, cxpH.ResponsabilidadPorID)

			// Declarar es PERMISO CRÍTICO: define a qué se compromete la empresa todos los meses.
			// Va separado de abrir el mes, que es rutina: juntarlos le daría a quien opera la
			// rutina el poder de comprometer plata.
			scoped.POST("/cxp/responsabilidades", P("cxp.responsabilidades.declarar"), cxpH.CrearResponsabilidad)
			scoped.PUT("/cxp/responsabilidades/:id", P("cxp.responsabilidades.declarar"), cxpH.ActualizarResponsabilidad)
			scoped.POST("/cxp/responsabilidades/:id/estado", P("cxp.responsabilidades.declarar"), cxpH.CambiarEstadoResponsabilidad)

			// Abrir el mes: primero se ve el plan, después se confirma el total.
			scoped.GET("/cxp/responsabilidades/mes/plan", P("cxp.responsabilidades.abrir_mes"), cxpH.PrevisualizarMes)
			scoped.POST("/cxp/responsabilidades/mes/abrir", P("cxp.responsabilidades.abrir_mes"), cxpH.AbrirMes)

			scoped.POST("/cxp/responsabilidades/periodos/:id/cerrar", P("cxp.responsabilidades.cerrar"), cxpH.CerrarPeriodo)
			scoped.POST("/cxp/responsabilidades/periodos/:id/reabrir", P("cxp.responsabilidades.cerrar"), cxpH.ReabrirPeriodo)
			// La bitácora es LECTURA: quien puede ver el mes puede ver por qué una fila cambió de
			// manos. El alcance lo recorta el service, igual que en el listado.
			scoped.GET("/cxp/responsabilidades/periodos/:id/bitacora", lectura, cxpH.BitacoraDelPeriodo)

			// El calendario de días hábiles (mig 0143). VERLO no pide permiso: el 25 de diciembre
			// no es información de nadie, y la pantalla lo necesita para explicar por qué un
			// vencimiento no cayó donde decía el acuerdo. Editarlo sí, porque mover un feriado
			// mueve fechas de toda la instalación.
			scoped.GET("/cxp/feriados", cxpH.Feriados)
			scoped.POST("/cxp/feriados", P("admin.feriados"), cxpH.CrearFeriado)
			scoped.DELETE("/cxp/feriados/:id", P("admin.feriados"), cxpH.EliminarFeriado)

			// Los recordatorios (migración 0144). Verlos es parte de ver CxP; encenderlos y
			// dispararlos a mano mueve correos a nombre de la empresa, así que van con el permiso
			// de parámetros, que es el mismo con el que se tocan los umbrales de validación.
			scoped.GET("/cxp/recordatorios", P("cxp.ver"), cxpH.Recordatorios)
			scoped.PUT("/cxp/recordatorios/encendido", P("cxp.parametros"), cxpH.EncenderRecordatorios)
			scoped.POST("/cxp/recordatorios/correr", P("cxp.parametros"), cxpH.CorrerRecordatorios)

			// La apertura automática del mes (migración 0145). Abrir el mes a mano ya pide
			// `cxp.responsabilidades.declarar`; encender que lo haga solo es un parámetro.
			scoped.GET("/cxp/apertura-automatica", P("cxp.ver"), cxpH.AperturaAutomatica)
			scoped.PUT("/cxp/apertura-automatica/encendido", P("cxp.parametros"), cxpH.EncenderApertura)
			scoped.POST("/cxp/apertura-automatica/correr", P("cxp.parametros"), cxpH.CorrerApertura)

			// ── Módulo RRHH / Nómina ──
			// Dashboard del mes (costo real, ciclo, alertas)
			scoped.GET("/rrhh/dashboard", P("rrhh.ver"), nominaH.DashboardRRHH)
			// Estudio de costo de planilla: el mismo costo, por persona y sobre un rango
			scoped.GET("/rrhh/costo-planilla", P("rrhh.ver"), nominaH.EstudioCostoPlanilla)
			// Empleados y deducciones recurrentes
			scoped.GET("/rrhh/empleados", P("rrhh.ver"), nominaH.ListarEmpleados)
			scoped.GET("/rrhh/empleados/:id", P("rrhh.ver"), nominaH.EmpleadoPorID)
			scoped.POST("/rrhh/empleados", P("rrhh.empleados"), nominaH.CrearEmpleado)
			scoped.PATCH("/rrhh/empleados/:id", P("rrhh.empleados"), nominaH.ActualizarEmpleado)
			scoped.POST("/rrhh/empleados/:id/desactivar", P("rrhh.empleados"), nominaH.DesactivarEmpleado)
			scoped.GET("/rrhh/empleados/:id/deducciones", P("rrhh.ver"), nominaH.ListarDeducciones)
			scoped.POST("/rrhh/empleados/:id/deducciones", P("rrhh.empleados"), nominaH.CrearDeduccion)
			scoped.PATCH("/rrhh/empleados/:id/deducciones/:dedId", P("rrhh.empleados"), nominaH.ActualizarDeduccion)
			scoped.POST("/rrhh/empleados/:id/deducciones/:dedId/desactivar", P("rrhh.empleados"), nominaH.DesactivarDeduccion)
			// Corrida quincenal (Etapa 2): adelanto día 15 + liquidación día 30
			scoped.GET("/rrhh/corridas", P("rrhh.ver"), nominaH.ListarCorridas)
			scoped.GET("/rrhh/corridas/:id", P("rrhh.ver"), nominaH.CorridaPorID)
			scoped.POST("/rrhh/corridas", P("rrhh.corrida"), nominaH.CrearCorrida)
			scoped.PUT("/rrhh/corridas/:id/novedades", P("rrhh.corrida"), nominaH.GuardarNovedades)
			scoped.POST("/rrhh/corridas/:id/recalcular", P("rrhh.corrida"), nominaH.RecalcularCorrida)
			scoped.POST("/rrhh/corridas/:id/aprobar", P("rrhh.corrida"), nominaH.AprobarCorrida)
			scoped.POST("/rrhh/corridas/:id/pagar", P("rrhh.corrida"), nominaH.PagarCorrida)
			scoped.POST("/rrhh/corridas/:id/anular", P("rrhh.corrida"), nominaH.AnularCorrida)
			// Notificaciones a los colaboradores (texto editable en Configuración → Notificaciones).
			scoped.POST("/rrhh/corridas/:id/boletas", P("rrhh.corrida"), nominaH.EnviarBoletas)
			scoped.POST("/rrhh/vacaciones/:id/aviso", P("rrhh.ausencias"), nominaH.EnviarAvisoVacaciones)
			// Exportaciones de la corrida (archivo SINPE con consecutivo; planilla CCSS)
			scoped.GET("/rrhh/corridas/:id/archivo-pago", P("rrhh.corrida"), nominaH.ArchivoPago)
			scoped.GET("/rrhh/corridas/:id/planilla-ccss", P("rrhh.ver"), nominaH.PlanillaCCSS)
			// Finiquito / liquidación de cese (Etapa 3, permiso crítico propio)
			scoped.GET("/rrhh/finiquitos", P("rrhh.ver"), nominaH.ListarFiniquitos)
			scoped.GET("/rrhh/finiquitos/:id", P("rrhh.ver"), nominaH.FiniquitoPorID)
			scoped.POST("/rrhh/finiquitos", P("rrhh.finiquito"), nominaH.CrearFiniquito)
			scoped.PATCH("/rrhh/finiquitos/:id", P("rrhh.finiquito"), nominaH.ActualizarFiniquito)
			scoped.POST("/rrhh/finiquitos/:id/aprobar", P("rrhh.finiquito"), nominaH.AprobarFiniquito)
			scoped.POST("/rrhh/finiquitos/:id/pagar", P("rrhh.finiquito"), nominaH.PagarFiniquito)
			scoped.POST("/rrhh/finiquitos/:id/anular", P("rrhh.finiquito"), nominaH.AnularFiniquito)
			// Incapacidades y vacaciones (Etapa 4)
			scoped.GET("/rrhh/incapacidades", P("rrhh.ver"), nominaH.ListarIncapacidades)
			scoped.POST("/rrhh/incapacidades", P("rrhh.ausencias"), nominaH.RegistrarIncapacidad)
			scoped.POST("/rrhh/incapacidades/:id/anular", P("rrhh.ausencias"), nominaH.AnularIncapacidad)
			scoped.GET("/rrhh/vacaciones/saldos", P("rrhh.ver"), nominaH.SaldosVacaciones)
			scoped.GET("/rrhh/vacaciones", P("rrhh.ver"), nominaH.ListarVacaciones)
			scoped.POST("/rrhh/vacaciones", P("rrhh.ausencias"), nominaH.RegistrarVacacion)
			scoped.POST("/rrhh/vacaciones/:id/anular", P("rrhh.ausencias"), nominaH.AnularVacacion)
			// Confirmar es el paso de RRHH: convierte la reserva aprobada en disfrute, que es lo
			// único que cuenta contra el saldo gozado y lo que va al finiquito.
			scoped.POST("/rrhh/vacaciones/:id/confirmar", P("rrhh.ausencias"), nominaH.ConfirmarVacacion)

			// ---- Autoservicio de vacaciones (mig 0092) ----
			//
			// Estas seis rutas son la razón de ser de los permisos nuevos: con `rrhh.vacaciones.mias`
			// o `rrhh.vacaciones.equipo` NO se abre ninguna de las quince de `rrhh.ver`, así que
			// quien pide o aprueba días libres no ve un salario, una deducción, un finiquito ni una
			// incapacidad. Ninguna recibe a qué empleado corresponde: el alcance lo resuelve el
			// servidor desde el usuario autenticado.
			scoped.GET("/rrhh/vacaciones/mias", P("rrhh.vacaciones.mias"), nominaH.MisVacaciones)
			scoped.POST("/rrhh/vacaciones/mias", P("rrhh.vacaciones.mias"), nominaH.PedirVacaciones)
			scoped.POST("/rrhh/vacaciones/mias/:id/cancelar", P("rrhh.vacaciones.mias"), nominaH.CancelarMiSolicitud)
			scoped.GET("/rrhh/vacaciones/equipo", P("rrhh.vacaciones.equipo"), nominaH.VacacionesDelEquipo)
			scoped.POST("/rrhh/vacaciones/equipo/:id/resolver", P("rrhh.vacaciones.equipo"), nominaH.ResolverSolicitud)

			// Nombrar jefaturas y ligar una ficha a su usuario cambian QUIÉN puede aprobarle días
			// a quién: van con el permiso de gestionar empleados, no con el de pedir vacaciones.
			scoped.GET("/rrhh/jefaturas", P("rrhh.empleados"), nominaH.Jefaturas)
			scoped.POST("/rrhh/jefaturas", P("rrhh.empleados"), nominaH.AsignarJefatura)
			scoped.DELETE("/rrhh/jefaturas", P("rrhh.empleados"), nominaH.QuitarJefatura)
			scoped.PUT("/rrhh/empleados/:id/usuario", P("rrhh.empleados"), nominaH.LigarUsuario)
			// Reportes
			scoped.GET("/rrhh/reportes/provisiones", P("rrhh.ver"), nominaH.Provisiones)
			// Parámetros del año y conceptos (guardarraíl CCSS en el servicio)
			scoped.GET("/rrhh/parametros/:anio", P("rrhh.ver"), nominaH.Parametros)
			scoped.PUT("/rrhh/parametros/:anio", P("rrhh.parametros"), nominaH.GuardarParametros)
			scoped.GET("/rrhh/conceptos", P("rrhh.ver"), nominaH.ListarConceptos)
			scoped.POST("/rrhh/conceptos", P("rrhh.parametros"), nominaH.CrearConcepto)
			scoped.PATCH("/rrhh/conceptos/:id", P("rrhh.parametros"), nominaH.ActualizarConcepto)
			scoped.POST("/rrhh/conceptos/:id/desactivar", P("rrhh.parametros"), nominaH.DesactivarConcepto)

			// Permisos efectivos del propio usuario (sin gate: cada quien ve su alcance).
			// Plantillas de correo de las notificaciones (CxP y RRHH). El texto es configuración.
			scoped.GET("/plantillas", P("admin.plantillas"), plantillasH.Listar)
			scoped.PUT("/plantillas/:clave", P("admin.plantillas"), plantillasH.Guardar)
			scoped.DELETE("/plantillas/:clave", P("admin.plantillas"), plantillasH.Restablecer)
			scoped.POST("/plantillas/:clave/vista-previa", P("admin.plantillas"), plantillasH.VistaPrevia)
			// Correo saliente por empresa (mig 0084): DESDE QUÉ BUZÓN sale lo que las plantillas de
			// arriba escriben. Va con el mismo perfil de responsabilidad que el texto —la voz de la
			// empresa hacia afuera— y por eso el permiso nuevo se otorgó a quien ya tenía
			// admin.plantillas. No hay DELETE: apagar (`activo:false`) devuelve la empresa al correo
			// global sin destruir la credencial guardada.
			scoped.GET("/correo-saliente", P("admin.correo"), correoH.Obtener)
			scoped.PUT("/correo-saliente", P("admin.correo"), correoH.Guardar)
			scoped.POST("/correo-saliente/probar", P("admin.correo"), correoH.Probar)
			scoped.GET("/rbac/mis-permisos", rbacH.MisPermisos)

			// Los errores del sistema (mig 0107). Lo que el usuario dicta por teléfono —«me dio
			// error, referencia 3F8A2C»— se canjea acá por la causa exacta. La empresa sale del
			// token: no hay forma de preguntar por los errores de otra.
			scoped.GET("/sistema/incidentes", P("admin.incidentes"), sistemaH.Incidentes)
			scoped.GET("/sistema/incidentes/resumen", P("admin.incidentes"), sistemaH.ResumenIncidentes)
			// Las consultas lentas del motor (mig 0120). Mismo nivel de reserva que los errores
			// del sistema: muestra el SQL del ERP, no datos de las empresas.
			scoped.GET("/sistema/rendimiento/consultas", P("admin.rendimiento"), rendimientoH.ConsultasLentas)
			scoped.POST("/sistema/rendimiento/reiniciar", P("admin.rendimiento"), rendimientoH.ReiniciarContadores)

			// ── Contabilidad · Fase 1: el plan de cuentas (mig 0109) ──────────────
			//
			// NINGÚN otro módulo lee estas tablas todavía. El plan de cuentas se carga y se
			// mantiene acá; contabilizar es la Fase 3 y no existe. Permiso propio: una cuenta
			// mal clasificada mueve el resultado del período, así que no se reparte con la
			// operación diaria.
			scoped.GET("/conta/cuentas", P("conta.plan_cuentas"), contaH.Plan)
			scoped.POST("/conta/cuentas", P("conta.plan_cuentas"), contaH.CrearCuenta)
			scoped.PATCH("/conta/cuentas/:id", P("conta.plan_cuentas"), contaH.ActualizarCuenta)
			scoped.DELETE("/conta/cuentas/:id", P("conta.plan_cuentas"), contaH.BorrarCuenta)
			// Previsualizar NO escribe: dice qué pasaría con ese archivo. Un plan mal cargado
			// se arrastra a todos los asientos que vengan después.
			scoped.POST("/conta/cuentas/previsualizar", P("conta.plan_cuentas"), contaH.PrevisualizarPlan)
			scoped.POST("/conta/cuentas/importar", P("conta.plan_cuentas"), contaH.ImportarPlan)

			// ── Contabilidad · Fase 2: el mapeo partida → cuenta (mig 0110) ───────
			//
			// SIGUE SIN CONTABILIZAR NADA: esto construye la equivalencia y mide cuánto
			// falta. Permiso aparte del plan de cuentas porque son dos trabajos distintos:
			// armar el catálogo lo hace el contador una vez; mapear las 332 partidas con
			// movimiento lo hace quien conoce la operación.
			scoped.GET("/conta/mapeo", P("conta.mapeo"), contaH.Mapeo)
			// El mapeo en Excel: quien sabe a qué cuenta va cada partida es el contador, y sin
			// esto no había forma de sacarle la lista para que la llene.
			scoped.GET("/conta/mapeo.xlsx", P("conta.mapeo"), contaH.ExportarMapeoXLSX)
			scoped.POST("/conta/mapeo.xlsx", P("conta.mapeo"), contaH.ImportarMapeoXLSX)
			scoped.POST("/conta/mapeo", P("conta.mapeo"), contaH.Decidir)
			scoped.DELETE("/conta/mapeo/:id", P("conta.mapeo"), contaH.Deshacer)

			// ── Contabilidad · Fase 3A: el asiento y la contrapartida bancaria (mig 0111) ──
			//
			// TAMPOCO GENERA ASIENTOS: crea el lugar donde van a vivir, con partida doble
			// imposible de violar, y cierra el hueco que tenía el mapeo —la cuenta contable
			// del banco, que es la otra mitad de todo asiento que toca el banco—. Quién
			// genera cada asiento lo decide la matriz de reglas (A3), que no está tomada.
			//
			// Tres permisos y no uno porque son tres responsabilidades: enlazar bancos se
			// hace una vez; leer los libros lo necesita hasta un auditor que no debe poder
			// escribir; y escribir un asiento a mano permite mover plata sin documento que
			// lo respalde.
			scoped.GET("/conta/bancos", P("conta.bancos"), contaH.Bancos)
			scoped.PUT("/conta/bancos/:id", P("conta.bancos"), contaH.EnlazarBanco)
			scoped.DELETE("/conta/bancos/:id", P("conta.bancos"), contaH.DesenlazarBanco)
			scoped.POST("/conta/bancos/aceptar-sugerencias", P("conta.bancos"), contaH.AceptarSugerencias)

			scoped.GET("/conta/diario", P("conta.libros"), contaH.Diario)
			scoped.GET("/conta/mayor", P("conta.libros"), contaH.MayorDeCuenta)
			scoped.GET("/conta/asientos/:id", P("conta.libros"), contaH.VerAsiento)

			scoped.POST("/conta/asientos", P("conta.asientos"), contaH.CrearAsiento)
			scoped.POST("/conta/asientos/:id/anular", P("conta.asientos"), contaH.AnularAsiento)

			// ── Contabilidad · Fase 3B: generar asientos desde el banco ────────────────
			//
			// POR CAJA, que es como opera la empresa: el gasto nace cuando sale la plata.
			// No cumple NIIF y está dicho en la pantalla; el devengo es la migración
			// siguiente y el modelo ya la admite sin rehacer nada.
			//
			// Permiso propio: generar toca miles de asientos de una vez, y es una
			// facultad distinta de escribir uno a mano.
			scoped.GET("/conta/generar", P("conta.generar"), contaH.PrevisualizarGeneracion)
			scoped.POST("/conta/generar", P("conta.generar"), contaH.Generar)
			scoped.POST("/conta/generar/revertir", P("conta.generar"), contaH.RevertirGeneracion)

			// ── Contabilidad · Fase 4: apertura, balance y cierre (mig 0113) ───────────
			//
			// El balance y los períodos se LEEN con el permiso de libros —un auditor
			// interno los necesita y no debe poder escribir—; cerrar, reabrir y cargar
			// los saldos iniciales exigen `conta.periodos`, porque congelan o descongelan
			// los estados financieros de un mes para toda la empresa.
			scoped.GET("/conta/balance", P("conta.libros"), contaH.Balance)
			scoped.GET("/conta/periodos", P("conta.libros"), contaH.Periodos)
			scoped.POST("/conta/periodos/cerrar", P("conta.periodos"), contaH.CerrarPeriodo)
			scoped.POST("/conta/periodos/reabrir", P("conta.periodos"), contaH.ReabrirPeriodo)
			scoped.POST("/conta/apertura/previsualizar", P("conta.periodos"), contaH.PrevisualizarApertura)
			scoped.POST("/conta/apertura", P("conta.periodos"), contaH.CargarApertura)

			// ── Administración RBAC (permiso admin.roles) ──
			scoped.GET("/rbac/permisos", P("admin.roles"), rbacH.Permisos)
			// ── Inventario: cofres, urnas y suministros por sede ──────────────────
			// Ver es un permiso; mover el inventario son varios, porque quien registra un
			// servicio en el mostrador no es quien administra el catálogo ni quien ajusta.
			scoped.GET("/inventario/categorias", P("inventario.ver"), inventarioH.Categorias)
			scoped.GET("/inventario/articulos", P("inventario.ver"), inventarioH.Articulos)
			scoped.GET("/inventario/articulos/:id/niveles", P("inventario.ver"), inventarioH.NivelesDeArticulo)
			scoped.GET("/inventario/existencias", P("inventario.ver"), inventarioH.Existencias)
			scoped.GET("/inventario/unidades", P("inventario.ver"), inventarioH.Unidades)
			scoped.GET("/inventario/movimientos", P("inventario.ver"), inventarioH.Movimientos)
			scoped.GET("/inventario/servicios", P("inventario.ver"), inventarioH.Servicios)
			// El detalle va DESPUÉS de la lista: Gin resuelve por orden de registro y un `:id`
			// registrado antes se tragaría cualquier ruta hermana.
			scoped.GET("/inventario/servicios/:id", P("inventario.ver"), inventarioH.Servicio)
			scoped.GET("/inventario/unidades/:numero", P("inventario.ver"), inventarioH.Unidad)
			scoped.GET("/inventario/traslados", P("inventario.ver"), inventarioH.Traslados)
			// Conteo cíclico (Fase 2): «plan» va ANTES de «:id» para que Gin no lo lea como un id.
			scoped.GET("/inventario/conteos/plan", P("inventario.ver"), inventarioH.PlanDeConteo)
			scoped.GET("/inventario/conteos", P("inventario.ver"), inventarioH.Conteos)
			scoped.GET("/inventario/conteos/:id", P("inventario.ver"), inventarioH.Conteo)
			scoped.POST("/inventario/conteos", P("inventario.conteo"), inventarioH.AbrirConteo)
			scoped.PUT("/inventario/conteos/:id/lineas/:linea", P("inventario.conteo"), inventarioH.GuardarLineaConteo)
			scoped.POST("/inventario/conteos/:id/cerrar", P("inventario.conteo"), inventarioH.CerrarConteo)
			scoped.POST("/inventario/conteos/:id/anular", P("inventario.conteo"), inventarioH.AnularConteo)
			scoped.GET("/inventario/reposicion", P("inventario.ver"), inventarioH.Reposicion)
			scoped.GET("/inventario/rotacion", P("inventario.ver"), inventarioH.Rotacion)
			// Consignación (Fase 3). Ver la cola es lectura de inventario; facturar CREA una cuenta
			// por pagar, así que tiene su propio permiso: no es lo mismo saber qué se le debe al
			// proveedor que comprometer la plata.
			// ── Grupo: la ÚNICA vista que cruza empresas ─────────────────────────
			//
			// Vive en el mismo grupo autenticado y con empresa activa que todo lo demás:
			// el token sigue llevando UNA empresa. Lo que cambia es que el servicio
			// resuelve, desde las MEMBRESÍAS del usuario, cuáles otras puede sumar — y
			// solo aquellas donde ya tiene bancos.ver. No hay parámetro que amplíe eso.
			scoped.GET("/grupo/resumen", P("grupo.ver"), grupoH.Resumen)

			// ── Flujo de caja a 13 semanas (mig 0114) ────────────────────────────
			//
			// VER y DECIDIR son permisos distintos, y acá la diferencia pesa: la
			// política declara cuánto se destina por semana a pagar atrasos, y es
			// ella la que produce la curva. Un gerente mira la proyección sin poder
			// mover el supuesto que la genera.
			scoped.GET("/flujo-caja", P("bancos.ver_proyecciones"), flujoCajaH.Flujo)
			scoped.GET("/flujo-caja/politica", P("bancos.ver_proyecciones"), flujoCajaH.Politica)
			scoped.PUT("/flujo-caja/politica", P("bancos.politica_caja"), flujoCajaH.GuardarPolitica)

			// ── Ratios del ciclo de efectivo (mig 0115) ──────────────────────────
			//
			// Permiso propio: cruzan CxC y CxP, y los mira dirección. Colgarlos de
			// `cxc.ver` o `cxp.ver` obligaría a dar el detalle de un módulo entero
			// para ver tres números agregados.
			scoped.GET("/ratios/ciclo", P("ratios.ver"), ratiosH.Ciclo)
			// Los drivers: el negocio por lo que lo mueve (contratos, tipo de servicio,
			// modalidad, sede) en vez de por partida contable.
			scoped.GET("/ratios/drivers", P("ratios.ver"), ratiosH.Drivers)

			// ── Presupuesto de INGRESO (mig 0116) ────────────────────────────────
			//
			// Mismos permisos que el presupuesto de gasto: son las dos mitades de
			// una sola decisión —cuánto esperamos que entre y cuánto autorizamos
			// gastar—, y partirla obligaría a mantener dos listas para un acto.
			scoped.GET("/bancos/presupuesto-ingreso", P("bancos.ver_control"), bancosH.MetasDeIngreso)
			scoped.PUT("/bancos/presupuesto-ingreso", P("bancos.cargar_presupuesto"), bancosH.GuardarMetaIngreso)
			scoped.DELETE("/bancos/presupuesto-ingreso", P("bancos.cargar_presupuesto"), bancosH.BorrarMetaIngreso)
			scoped.GET("/bancos/presupuesto-ingreso/propuesta", P("bancos.ver_control"), bancosH.PropuestaDeMeta)
			scoped.GET("/bancos/control-ingreso", P("bancos.ver_control"), bancosH.ControlDeIngreso)
			// El resultado presupuestado cruza las dos mitades: es lo que no se
			// podía calcular mientras solo existía la meta de gasto.
			scoped.GET("/bancos/resultado-presupuestado", P("bancos.ver_control"), bancosH.ResultadoPresupuestado)
			// El outlook: la tercera columna. Misma pregunta a doce meses.
			scoped.GET("/bancos/outlook", P("bancos.ver_control"), bancosH.Outlook)

			// ── Calculadora de precios ───────────────────────────────────────────
			//
			// Ver y editar son permisos distintos a propósito: el costeo lo consulta
			// cualquiera que cotice, pero cambiarlo mueve el precio de todo lo que se
			// vende.
			scoped.GET("/precios/insumos", P("precios.ver"), preciosH.Insumos)
			scoped.POST("/precios/insumos", P("precios.editar"), preciosH.CrearInsumo)
			scoped.PATCH("/precios/insumos/:id", P("precios.editar"), preciosH.ActualizarInsumo)
			scoped.DELETE("/precios/insumos/:id", P("precios.editar"), preciosH.EliminarInsumo)
			scoped.GET("/precios/insumos/:id/costos", P("precios.ver"), preciosH.HistorialDeCosto)
			scoped.POST("/precios/insumos/:id/costos", P("precios.editar"), preciosH.CapturarCosto)
			// El importador: analizar y planear NO escriben, pero igual exigen `precios.editar`
			// porque suben un archivo con la estructura de costos de la empresa.
			scoped.POST("/precios/importar/analizar", P("precios.editar"), preciosH.AnalizarImportacion)
			scoped.POST("/precios/importar/plan", P("precios.editar"), preciosH.PlanearImportacion)
			scoped.POST("/precios/importar", P("precios.editar"), preciosH.Importar)
			scoped.POST("/precios/importar/recetas/analizar", P("precios.editar"), preciosH.AnalizarRecetas)
			scoped.POST("/precios/importar/recetas", P("precios.editar"), preciosH.ImportarRecetas)
			// Costeo por actividad: el reparto de indirectos por driver.
			scoped.GET("/precios/drivers", P("precios.ver"), preciosH.Drivers)
			scoped.POST("/precios/drivers", P("precios.editar"), preciosH.CrearDriver)
			scoped.DELETE("/precios/drivers/:id", P("precios.editar"), preciosH.EliminarDriver)
			scoped.POST("/precios/drivers/:id/base", P("precios.editar"), preciosH.FijarBase)
			scoped.GET("/precios/repartos", P("precios.ver"), preciosH.Repartos)
			scoped.POST("/precios/repartos", P("precios.editar"), preciosH.FijarReparto)
			scoped.DELETE("/precios/repartos/:id", P("precios.editar"), preciosH.QuitarReparto)
			scoped.GET("/precios/repartir", P("precios.ver"), preciosH.Repartir)
			// Políticas de comisión: cuánto se le paga a quién por vender qué.
			scoped.GET("/precios/comisiones", P("precios.ver"), preciosH.Politicas)
			scoped.POST("/precios/comisiones", P("precios.editar"), preciosH.CrearPolitica)
			scoped.PATCH("/precios/comisiones/:id", P("precios.editar"), preciosH.ActualizarPolitica)
			scoped.DELETE("/precios/comisiones/:id", P("precios.editar"), preciosH.EliminarPolitica)
			scoped.GET("/precios/vendedores", P("precios.ver"), preciosH.Vendedores)
			scoped.GET("/precios/planes", P("precios.ver"), preciosH.Planes)
			scoped.POST("/precios/planes", P("precios.editar"), preciosH.CrearPlan)
			scoped.PATCH("/precios/planes/:id", P("precios.editar"), preciosH.ActualizarPlan)
			scoped.GET("/precios/planes/:id/costeo", P("precios.ver"), preciosH.Costear)
			scoped.GET("/precios/planes/:id/drivers", P("precios.ver"), preciosH.ConsumosDelPlan)
			scoped.POST("/precios/planes/:id/drivers", P("precios.editar"), preciosH.FijarConsumo)
			scoped.DELETE("/precios/planes/:id/drivers/:driverID", P("precios.editar"), preciosH.QuitarConsumo)
			scoped.GET("/precios/planes/:id/absorcion", P("precios.ver"), preciosH.Absorcion)
			scoped.GET("/precios/planes/:id/comision", P("precios.ver"), preciosH.ComisionDelPlan)
			// El simulador no escribe nada, pero pide precios.ver igual que el resto del costeo.
			scoped.POST("/precios/planes/:id/simular", P("precios.ver"), preciosH.Simular)
			scoped.POST("/precios/planes/:id/receta", P("precios.editar"), preciosH.AgregarALaReceta)
			scoped.PATCH("/precios/receta/:lineaID", P("precios.editar"), preciosH.CambiarCantidad)
			scoped.DELETE("/precios/receta/:lineaID", P("precios.editar"), preciosH.QuitarDeLaReceta)

			scoped.GET("/inventario/consignacion", P("inventario.ver"), inventarioH.Consignadas)
			scoped.GET("/inventario/consignacion/:unidadId/candidatas", P("inventario.ver"), inventarioH.CandidatasConciliacion)
			scoped.POST("/inventario/consignacion/:unidadId/facturar", P("inventario.consignacion"), inventarioH.FacturarConsignada)
			scoped.POST("/inventario/consignacion/:unidadId/conciliar", P("inventario.consignacion"), inventarioH.ConciliarConsignada)
			scoped.POST("/inventario/categorias", P("inventario.catalogo"), inventarioH.CrearCategoria)
			scoped.PATCH("/inventario/categorias/:id", P("inventario.catalogo"), inventarioH.ActualizarCategoria)
			scoped.POST("/inventario/articulos", P("inventario.catalogo"), inventarioH.CrearArticulo)
			scoped.PATCH("/inventario/articulos/:id", P("inventario.catalogo"), inventarioH.ActualizarArticulo)
			scoped.PUT("/inventario/articulos/:id/nivel", P("inventario.catalogo"), inventarioH.FijarNivel)
			scoped.POST("/inventario/entradas", P("inventario.entrada"), inventarioH.RegistrarEntrada)
			// El servicio prestado: es lo que descarga las existencias.
			scoped.POST("/inventario/servicios", P("inventario.servicio"), inventarioH.RegistrarServicio)
			scoped.POST("/inventario/traslados", P("inventario.traslado"), inventarioH.CrearTraslado)
			scoped.POST("/inventario/traslados/:id/recibir", P("inventario.traslado"), inventarioH.RecibirTraslado)
			// Ajustar y dar de baja mueve el activo sin que haya habido una venta: permiso propio.
			scoped.POST("/inventario/ajustes", P("inventario.ajuste"), inventarioH.RegistrarAjuste)

			scoped.GET("/rbac/roles", P("admin.roles"), rbacH.Roles)
			scoped.GET("/rbac/matriz", P("admin.roles"), rbacH.Matriz)
			scoped.PUT("/rbac/roles/:codigo/permisos", P("admin.roles"), rbacH.SetPermisos)
			scoped.POST("/rbac/roles", P("admin.roles"), rbacH.CrearRol)
			// Traer a esta empresa un rol a medida que ya existe en otra (con sus permisos).
			// `traibles` va ANTES de cualquier `/rbac/roles/:algo` para que Gin no lo tome como
			// parámetro de ruta.
			scoped.GET("/rbac/roles/traibles", P("admin.roles"), rbacH.RolesTraibles)
			scoped.POST("/rbac/roles/traer", P("admin.roles"), rbacH.TraerRol)
			// Usuarios (Administración) — gestión por empresa activa.
			scoped.GET("/rbac/usuarios", P("admin.roles"), rbacH.ListarUsuarios)
			scoped.POST("/rbac/usuarios", P("admin.roles"), rbacH.CrearUsuario)
			scoped.PATCH("/rbac/usuarios/:id", P("admin.roles"), rbacH.ActualizarUsuario)
			scoped.POST("/rbac/usuarios/:id/reset-password", P("admin.roles"), rbacH.ResetPassword)
			scoped.DELETE("/rbac/usuarios/:id/acceso", P("admin.roles"), rbacH.QuitarAcceso)
			scoped.POST("/rbac/permisos/aplicar-faltantes", P("admin.roles"), rbacH.AplicarPermisosFaltantes)
			// ── Cuentas por cobrar (fase 1: cartera y cargos) ──
			// El alcance por SEDE lo aplica el servicio: sin cxc.ver_todas_sedes, el
			// operador solo ve la cartera que le asignaron, aunque arme la URL a mano.
			scoped.GET("/cxc/catalogos", P("cxc.ver"), cxcH.Catalogos)
			scoped.GET("/cxc/contratos", P("cxc.ver"), cxcH.Contratos)
			// El reparto de la cartera por persona (mig 0132). Ver quién cobra qué va con
			// «cxc.ver»; MOVER cartera ajena es del supervisor y pide su propio permiso.
			scoped.GET("/cxc/gestores", P("cxc.ver"), cxcH.Gestores)
			scoped.GET("/cxc/vendedores", P("cxc.ver"), cxcH.Vendedores)
			scoped.GET("/cxc/vendedores/historial", P("cxc.ver"), cxcH.HistorialVendedor)
			scoped.GET("/cxc/vendedores/comisiones", P("cxc.ver"), cxcH.ComisionesDelPeriodo)
			// Las categorías de vendedor y sus metas. Leerlas es parte de ver el reporte;
			// cambiarlas es configurar cómo se mide a la gente, y eso va con el permiso de
			// parámetros, igual que las metas del gestor.
			scoped.GET("/cxc/categorias-vendedor", P("cxc.ver"), cxcH.CategoriasVendedor)
			scoped.POST("/cxc/categorias-vendedor", P("cxc.parametros"), cxcH.CrearCategoriaVendedor)
			scoped.PUT("/cxc/vendedores/:id/categoria", P("cxc.parametros"), cxcH.AsignarCategoriaVendedor)
			scoped.GET("/cxc/vendedores/catalogo", P("cxc.ver"), cxcH.CatalogoDeVendedores)
			scoped.GET("/cxc/vendedores/tramo", P("cxc.ver"), cxcH.VentasDelTramo)
			// El cuadro de comisiones y su archivo. El archivo lleva el permiso de exportar
			// porque saca del sistema cuánto gana cada persona.
			scoped.GET("/cxc/gestores/comisiones", P("cxc.ver"), cxcH.ComisionesDeGestores)
			// De dónde sale la comisión de un vendedor, contrato por contrato.
			scoped.GET("/cxc/vendedores/:id/comision-detalle", P("cxc.ver"), cxcH.ComisionDetallada)
			scoped.GET("/cxc/vendedores/:id/comision-detalle/export", P("cxc.exportar_cartera"), cxcH.DescargarComisionDetallada)
			scoped.GET("/cxc/vendedores/comisiones/export", P("cxc.exportar_cartera"), cxcH.DescargarComisionesVendedores)
			scoped.GET("/cxc/gestores/comisiones/export", P("cxc.exportar_cartera"), cxcH.DescargarComisionesGestores)
			scoped.PUT("/cxc/vendedores/categoria-lote", P("cxc.parametros"), cxcH.AsignarCategoriaEnLote)
			// El arrastre reparte plata: verlo va con el permiso de ver, cambiar la regla con
			// el de parámetros. Son dos cosas distintas y conviene que lo sigan siendo.
			scoped.GET("/cxc/vendedores/:id/arrastre", P("cxc.ver"), cxcH.Arrastre)
			scoped.PUT("/cxc/vendedores/:id/participacion", P("cxc.parametros"), cxcH.GuardarExcepcionVendedor)
			scoped.PUT("/cxc/categorias-vendedor/:id/regla", P("cxc.parametros"), cxcH.GuardarReglaCategoria)

			// El motor de medición configurable (mig 0154): el catálogo de indicadores, sus
			// metas por equipo o por persona, y la salida del vendedor.
			scoped.GET("/cxc/indicadores", P("cxc.ver"), cxcH.Indicadores)
			scoped.POST("/cxc/indicadores", P("cxc.parametros"), cxcH.CrearIndicador)
			scoped.PUT("/cxc/indicadores/:id", P("cxc.parametros"), cxcH.ActualizarIndicador)
			scoped.DELETE("/cxc/indicadores/:id", P("cxc.parametros"), cxcH.BorrarIndicador)
			scoped.PUT("/cxc/metas-vendedor", P("cxc.parametros"), cxcH.GuardarMetaVendedor)
			scoped.PUT("/cxc/vendedores/:id/salida", P("cxc.parametros"), cxcH.MarcarSalida)
			scoped.DELETE("/cxc/vendedores/:id/salida", P("cxc.parametros"), cxcH.ReactivarVendedor)
			scoped.GET("/cxc/gestores/efectividad", P("cxc.ver"), cxcH.EfectividadGestores)
			// La descarga NO va con `cxc.ver`: el archivo sale del sistema con nombre y cédula de
			// miles de clientes, así que lleva permiso propio y nadie lo tiene por omisión (mig 0147).
			scoped.GET("/cxc/gestores/efectividad/export", P("cxc.exportar_cartera"), cxcH.DescargarCarteraMedida)
			scoped.POST("/cxc/gestores", P("cxc.asignar_gestor"), cxcH.GuardarGestor)
			scoped.POST("/cxc/contratos/asignar-gestor", P("cxc.asignar_gestor"), cxcH.AsignarGestor)
			scoped.POST("/cxc/contratos/repartir", P("cxc.repartir_cartera"), cxcH.RepartirCartera)
			// «Mi cartera» no necesita permiso aparte: es la de uno mismo, recortada por el
			// vínculo gestor ⇢ usuario.
			scoped.GET("/cxc/mi-cartera", P("cxc.ver"), cxcH.MiCartera)
			// El plazo lo fija quien reparte y mide la cartera, no cualquiera que la vea.
			scoped.PUT("/cxc/asociaciones/:id/plazo-credito", P("cxc.asignar_gestor"), cxcH.GuardarPlazoCredito)
			scoped.PUT("/cxc/asociaciones/:id/encargado", P("cxc.asignar_gestor"), cxcH.GuardarEncargado)
			scoped.GET("/cxc/contratos/:numero", P("cxc.ver"), cxcH.Contrato)
			// Corregir lo que el archivo del origen trajo incompleto. Va con `cxc.importar` —el
			// permiso de quien carga la cartera— porque es arreglar lo que la carga dejó a medias,
			// no operar la cobranza.
			scoped.PATCH("/cxc/contratos/:numero", P("cxc.importar"), cxcH.CorregirContrato)
			scoped.GET("/cxc/cargos/plan", P("cxc.ver"), cxcH.PlanCargos)
			scoped.POST("/cxc/cargos/generar", P("cxc.importar"), cxcH.GenerarCargos)
			// Rehacer los cargos cuando la cartera se corrige. Mismo permiso que generarlos: es
			// la misma responsabilidad —armar la cartera— y el borrado solo saca lo que no tiene
			// pagos ni notas ni factura, así que no puede destruir un cobro.
			scoped.GET("/cxc/cargos/regenerar/plan", P("cxc.ver"), cxcH.PlanRegeneracion)
			scoped.POST("/cxc/cargos/regenerar", P("cxc.importar"), cxcH.RegenerarCargos)
			// El machote del archivo de cartera: se baja, se llena y se sube por el mismo camino.
			scoped.GET("/cxc/importaciones/contratos/plantilla", P("cxc.importar"), cxcH.PlantillaCartera)
			scoped.POST("/cxc/importaciones/contratos/previsualizar", P("cxc.importar"), cxcH.PrevisualizarImportacion)
			scoped.POST("/cxc/importaciones/contratos/confirmar", P("cxc.importar"), cxcH.ConfirmarImportacion)
			// Cobros (fase 2): archivo, API idempotente, reversa e identificación.
			scoped.GET("/cxc/cobros", P("cxc.ver"), cxcH.Cobros)
			scoped.GET("/cxc/asociaciones/panorama", P("cxc.ver"), cxcH.PanoramaAsociaciones)
			scoped.GET("/cxc/asociaciones/comisiones", P("cxc.ver"), cxcH.ComisionesDeAsociaciones)
			scoped.PUT("/cxc/asociaciones/:id/comision", P("cxc.parametros"), cxcH.GuardarComisionAsociacion)
			scoped.POST("/cxc/cobros", P("cxc.cobros"), cxcH.RegistrarCobro)
			scoped.POST("/cxc/cobros/:id/reversar", P("cxc.aplicar"), cxcH.ReversarCobro)
			scoped.POST("/cxc/cobros/:id/identificar", P("cxc.aplicar"), cxcH.IdentificarCobro)
			// Reaplicar la plata que quedó a favor. Mismo permiso que aplicar un cobro: es
			// exactamente eso, hecho en lote sobre lo que ya entró.
			scoped.GET("/cxc/cobros/reaplicar/plan", P("cxc.ver"), cxcH.PlanReaplicacion)
			scoped.POST("/cxc/cobros/reaplicar", P("cxc.aplicar"), cxcH.ReaplicarSaldoAFavor)
			scoped.GET("/cxc/cobros/sin-identificar/diagnostico", P("cxc.ver"), cxcH.DiagnosticoSinIdentificar)
			scoped.POST("/cxc/importaciones/cobros/previsualizar", P("cxc.importar"), cxcH.PrevisualizarCobros)
			scoped.POST("/cxc/importaciones/cobros/confirmar", P("cxc.cobros"), cxcH.ConfirmarCobros)
			// Gestión de cobro (fase 3): la cola por valor esperado y lo que se hizo con
			// cada contrato. Ver la cola es cxc.ver; anotar una gestión es cxc.gestionar.
			scoped.GET("/cxc/cola", P("cxc.ver"), cxcH.Cola)
			scoped.GET("/cxc/gestiones/catalogos", P("cxc.ver"), cxcH.CatalogosGestion)
			scoped.GET("/cxc/contratos/:numero/gestiones", P("cxc.ver"), cxcH.Gestiones)
			scoped.POST("/cxc/gestiones", P("cxc.gestionar"), cxcH.RegistrarGestion)
			// Configuración del módulo. Ver requiere cxc.ver (el operador necesita entender
			// por qué su cola está ordenada así); cambiar requiere cxc.parametros.
			scoped.GET("/cxc/parametros", P("cxc.ver"), cxcH.Config)
			scoped.PUT("/cxc/parametros", P("cxc.parametros"), cxcH.GuardarParametros)
			scoped.PATCH("/cxc/tramos/:codigo", P("cxc.parametros"), cxcH.ActualizarTramo)
			scoped.PATCH("/cxc/formas-pago/:id", P("cxc.parametros"), cxcH.ActualizarFormaPago)
			scoped.POST("/cxc/sedes", P("cxc.parametros"), cxcH.CrearSede)
			scoped.PATCH("/cxc/sedes/:id", P("cxc.parametros"), cxcH.ActualizarSede)
			// La frontera de datos: qué sede ve cada usuario. Sin esto, un operador sin
			// cxc.ver_todas_sedes veía la cola vacía y nadie podía arreglarlo.
			scoped.PUT("/cxc/usuarios/:id/sedes", P("cxc.parametros"), cxcH.AsignarSedes)
			// Planillas de asociación: el tercer contraste contra el depósito que ya está en
			// Bancos. Vincular es conciliación de dinero, así que va con cxc.aplicar.
			scoped.GET("/cxc/asociaciones/:id/planilla", P("cxc.ver"), cxcH.PlanillaAsociacion)
			scoped.POST("/cxc/asociaciones/:id/planilla", P("cxc.cobros"), cxcH.AbrirPlanilla)
			scoped.GET("/cxc/planillas/:id/candidatos", P("cxc.ver"), cxcH.CandidatosDeposito)
			scoped.POST("/cxc/planillas/:id/depositos", P("cxc.aplicar"), cxcH.VincularDeposito)
			scoped.DELETE("/cxc/planillas/:id/depositos/:movimiento", P("cxc.aplicar"), cxcH.DesvincularDeposito)
			// Notas de crédito: bajar deuda sin que entre plata. Las autoriza el supervisor de
			// piso (rol SUPERVISOR_PISO) y no tienen tope; el control es el motivo y el rastro.
			scoped.GET("/cxc/notas-credito", P("cxc.ver"), cxcH.Notas)
			scoped.POST("/cxc/notas-credito", P("cxc.notas_credito"), cxcH.EmitirNota)
			scoped.POST("/cxc/notas-credito/:id/anular", P("cxc.notas_credito"), cxcH.AnularNota)
			// Suspensión por mora: 18 MESES de mora, o su equivalencia en cuotas según la
			// modalidad. El sistema dice cuándo se puede; cortar el servicio lo decide una
			// persona con cxc.suspender.
			scoped.GET("/cxc/contratos/:numero/suspension", P("cxc.ver"), cxcH.EstadoSuspension)
			scoped.POST("/cxc/contratos/:numero/suspender", P("cxc.suspender"), cxcH.Suspender)
			scoped.POST("/cxc/contratos/:numero/reactivar", P("cxc.suspender"), cxcH.Reactivar)
			// Arreglos de pago. Pactar un plazo ESTÁNDAR (1-3-6-9) es parte de gestionar; los
			// plazos de excepción los autoriza el supervisor de piso y eso lo valida el
			// servicio con cxc.arreglos, porque es una regla de negocio y no una ruta.
			// Quebrar o anular sí exige cxc.arreglos: son decisiones del supervisor.
			scoped.GET("/cxc/arreglos", P("cxc.ver"), cxcH.Arreglos)
			scoped.GET("/cxc/arreglos/:id", P("cxc.ver"), cxcH.Arreglo)
			scoped.POST("/cxc/arreglos", P("cxc.gestionar"), cxcH.PactarArreglo)
			scoped.POST("/cxc/arreglos/:id/quebrar", P("cxc.arreglos"), cxcH.QuebrarArreglo)
			scoped.POST("/cxc/arreglos/:id/anular", P("cxc.arreglos"), cxcH.AnularArreglo)
			// Contacto preventivo: el universo que la cola excluye a propósito. Permiso propio,
			// como pidió el negocio: llamar a quien todavía no debe es otra actividad.
			scoped.GET("/cxc/preventivo", P("cxc.preventivo"), cxcH.Preventivo)
		}
	}

	return r
}

func health(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }

// cors habilita CORS solo para los orígenes permitidos (dev: el frontend Vite).
func cors(origins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(origins))
	for _, o := range origins {
		allowed[o] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if _, ok := allowed[origin]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			// Sin esto el navegador OCULTA Content-Disposition al JavaScript (no es una cabecera
			// de respuesta «simple»), y toda descarga que nombra el archivo en el servidor —los
			// reportes de Bancos, el archivo SINPE y la planilla CCSS, que llevan el consecutivo
			// de bitácora— caía al nombre de respaldo del cliente sin avisar.
			c.Header("Access-Control-Expose-Headers", "Content-Disposition")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// requestLogger registra cada petición con zap.
func requestLogger(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info("http",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("dur", time.Since(start)),
		)
	}
}
