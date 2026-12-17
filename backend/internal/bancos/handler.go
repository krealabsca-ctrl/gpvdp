package bancos

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/auth"
	"github.com/gpvdp/erp/internal/httpx"
)

// Handler expone los endpoints del importador (bajo RequireEmpresa).
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler construye el handler del importador.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Cuentas GET /v1/bancos/cuentas — cuentas de la empresa activa (selector del importador).
func (h *Handler) Cuentas(c *gin.Context) {
	claims, ok := auth.ClaimsFromContext(c)
	if !ok {
		httpx.Abort(c, http.StatusUnauthorized, httpx.CodeNoAutenticado, "no autenticado")
		return
	}
	list, err := h.svc.Cuentas(c.Request.Context(), claims.EmpresaID, c.Query("incluir_inactivas") == "true")
	if err != nil {
		h.responderError(c, err, "cuentas")
		return
	}
	if list == nil {
		list = []CuentaListItem{}
	}
	c.JSON(http.StatusOK, list)
}

// maxEstadoCuenta es el tope del archivo de estado de cuenta que se lee en memoria (24 MiB,
// igual al límite del borde en Caddy).
const maxEstadoCuenta = 24 << 20

// Subir POST /v1/bancos/importaciones — multipart (cuenta_bancaria_id + archivo). Parsea y previsualiza.
func (h *Handler) Subir(c *gin.Context) {
	claims, ok := auth.ClaimsFromContext(c)
	if !ok {
		httpx.Abort(c, http.StatusUnauthorized, httpx.CodeNoAutenticado, "no autenticado")
		return
	}
	cuentaID := c.PostForm("cuenta_bancaria_id")
	if cuentaID == "" {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "cuenta_bancaria_id requerido")
		return
	}
	fh, err := c.FormFile("archivo")
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "archivo requerido")
		return
	}
	if fh.Size > maxEstadoCuenta {
		httpx.Abort(c, http.StatusRequestEntityTooLarge, httpx.CodeValidacion, "el archivo excede 24 MB")
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "no se pudo leer el archivo")
		return
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxEstadoCuenta))
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "no se pudo leer el archivo")
		return
	}

	res, err := h.svc.Preview(c.Request.Context(), claims.EmpresaID, cuentaID, fh.Filename, data, claims.UsuarioID())
	if err != nil {
		h.responderError(c, err, "subir")
		return
	}
	c.JSON(http.StatusCreated, res)
}

// Preview GET /v1/bancos/importaciones/:id/preview — reconstruye la previsualización.
func (h *Handler) Preview(c *gin.Context) {
	claims, ok := auth.ClaimsFromContext(c)
	if !ok {
		httpx.Abort(c, http.StatusUnauthorized, httpx.CodeNoAutenticado, "no autenticado")
		return
	}
	res, err := h.svc.PreviewExistente(c.Request.Context(), claims.EmpresaID, c.Param("id"))
	if err != nil {
		h.responderError(c, err, "preview")
		return
	}
	c.JSON(http.StatusOK, res)
}

type confirmarRequest struct {
	// Excluir: natural_key de las líneas que el usuario decide NO incluir (duplicados reales).
	Excluir []string `json:"excluir"`
}

// Confirmar POST /v1/bancos/importaciones/:id/confirmar — persiste los movimientos.
func (h *Handler) Confirmar(c *gin.Context) {
	claims, ok := auth.ClaimsFromContext(c)
	if !ok {
		httpx.Abort(c, http.StatusUnauthorized, httpx.CodeNoAutenticado, "no autenticado")
		return
	}
	var req confirmarRequest
	_ = c.ShouldBindJSON(&req) // cuerpo opcional (sin exclusiones)

	n, err := h.svc.Confirmar(c.Request.Context(), claims.EmpresaID, c.Param("id"), req.Excluir, claims.UsuarioID())
	if err != nil {
		h.responderError(c, err, "confirmar")
		return
	}
	c.JSON(http.StatusOK, gin.H{"importacion_id": c.Param("id"), "insertados": n})
}

func (h *Handler) responderError(c *gin.Context, err error, op string) {
	var enUso *CatalogoEnUsoError
	var noPermitido *CambioNoPermitidoError
	var fechasIlegibles *FechasIlegiblesError
	var reversaBloqueada *ReversaBloqueadaError
	var historicoBloqueado *HistoricoBloqueadoError
	var encabezado *ErrorDeEncabezado
	switch {
	case errors.Is(err, ErrCuentaNoEncontrada), errors.Is(err, ErrImportacionNoEncontrada),
		errors.Is(err, ErrMovimientoNoEncontrado), errors.Is(err, ErrConceptoNoEncontrado),
		errors.Is(err, ErrBancoNoEncontrado), errors.Is(err, ErrReglaNoEncontrada),
		errors.Is(err, ErrClasificacionNoEncontrada), errors.Is(err, ErrEmpresaNoEncontrada):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, err.Error())
	case errors.Is(err, ErrReglaSinPalabras):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, "la regla debe conservar al menos una palabra clave")
	case errors.Is(err, ErrToleranciaFueraDeRango):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, "la tolerancia de traslado debe estar entre 0% y 5%")
	case errors.Is(err, ErrBCCRNoConfigurado):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio,
			"la sincronización con el BCCR no está configurada; registre la cotización manualmente o configure las credenciales del BCCR")
	case errors.Is(err, ErrMonedaNoCoincide):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio,
			"la moneda del archivo no coincide con la de la cuenta seleccionada; elija la cuenta correcta")
	case errors.Is(err, ErrFechaInvalida):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "fecha inválida (se espera YYYY-MM-DD)")
	case errors.Is(err, ErrExportacionVacia):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, "no hay datos para exportar con ese filtro")
	// Excluir un movimiento suelto (mig 0093). Los dos primeros son CONFLICTO y no «no
	// encontrado»: el movimiento existe, lo que no corresponde es la acción sobre su estado
	// actual, y su frase entera dice qué hacer en su lugar.
	case errors.Is(err, ErrMovimientoNoExcluible), errors.Is(err, ErrMovimientoNoIncluible):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	// Enlazar a mano un débito con su factura (hallazgo 3.1). El movimiento que no se puede
	// enlazar es un CONFLICTO —existe, pero ya está tomado, excluido o no es un débito— y su
	// frase entera dice qué tendría que cumplir.
	case errors.Is(err, ErrMovimientoSinEnlace), errors.Is(err, ErrNadaQueReabrir):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	case errors.Is(err, ErrMovimientoNoEnlazable):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	case errors.Is(err, ErrMotivoEnlaceRequerido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	case errors.Is(err, ErrSinConciliadorCxP):
		httpx.Abort(c, http.StatusServiceUnavailable, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// `ErrExclusionConCxP` va con 422: el pedido está bien escrito y lo que no se cumple es la
	// regla —el movimiento es el pago de una factura, y sacarlo de los libros dejaría esa factura
	// conciliada contra plata que ya no está. Repartirlo SÍ se puede: no saca nada.
	case errors.Is(err, ErrMotivoExclusionRequerido), errors.Is(err, ErrRangoDuplicadosRequerido),
		errors.Is(err, ErrExclusionConCxP):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Enlazar dos movimientos reemitidos por el banco (mig 0118). «No encontrada» es 404; el resto
	// son 422 porque el pedido está bien escrito y lo que falla es la regla. Cada uno lleva su frase
	// entera: el arreglo es distinto según sea el período cerrado, un enlace previo o algo colgando,
	// y `ErrReemisionConDependencias` viene envuelto con la lista de qué hay que deshacer.
	case errors.Is(err, ErrReemisionNoEncontrada), errors.Is(err, ErrReemisionNoExiste):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrReemisionYaEnlazada), errors.Is(err, ErrReemisionFueraDeLibros):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	case errors.Is(err, ErrMotivoReemisionRequerido), errors.Is(err, ErrReemisionMismoMovimiento),
		errors.Is(err, ErrReemisionDistintaCuenta), errors.Is(err, ErrReemisionDistintoMonto),
		errors.Is(err, ErrReemisionPeriodoCerrado), errors.Is(err, ErrReemisionConDependencias):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Dividir un movimiento (mig 0094). Cada causa lleva su frase entera porque cada una tiene un
	// arreglo distinto —devolverlo a los libros, dividir el principal, bajar el monto—, y un «no se
	// puede» a secas obliga a adivinar cuál es.
	case errors.Is(err, ErrParteNoEncontrada):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrMovimientoNoDivisible), errors.Is(err, ErrParteNoDivisible),
		errors.Is(err, ErrMovimientoExcluidoNoSeDivide):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	case errors.Is(err, ErrMontoDivisionInvalido), errors.Is(err, ErrMontoDivisionExcede),
		errors.Is(err, ErrDivisionSinClasificacion):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Dimensiones y presupuesto.
	case errors.Is(err, ErrSedeNoEncontrada), errors.Is(err, ErrPresupuestoNoEncontrado),
		errors.Is(err, ErrDepartamentoNoEncontrado), errors.Is(err, ErrGerenciaNoEncontrada):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	// Los umbrales son una REGLA, no un dato mal escrito: «aviso 100, crítico 80» está bien
	// formado y lo que no se cumple es que el aviso tiene que llegar antes que el crítico.
	case errors.Is(err, ErrUmbralesInvalidos):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Presupuesto de INGRESO (mig 0116). Van con su texto completo porque cada uno dice QUÉ
	// corregir: un período mal escrito, un monto negativo o una partida que no es de ingreso se
	// arreglan de formas distintas, y «datos inválidos» obliga a adivinar cuál de las tres es.
	case errors.Is(err, ErrPeriodoMetaInvalido), errors.Is(err, ErrMetaIngresoInvalida),
		errors.Is(err, ErrBaseDeMetaInvalida):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	// Esta es de NEGOCIO y no de forma: el pedido está bien escrito y lo que no se cumple es que
	// una meta de ingreso solo va sobre una partida de ingreso.
	case errors.Is(err, ErrAnioInvalido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	// 404 y no 400: para esta empresa esa área no existe, y un 400 insinuaría que existe en otra.
	case errors.Is(err, ErrAmbitoDesconocido):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrLineaNoEsDeIngreso):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Consulta por segmento (mig 0077). `ErrFueraDeAlcance` es 404 y no 403 a propósito: para ese
	// rol el movimiento no existe, y un 403 confirmaría que existe.
	case errors.Is(err, ErrFueraDeAlcance), errors.Is(err, ErrReporteNoEncontrado),
		errors.Is(err, ErrRolDeConsultaNoEncontrado):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrMotivoRequerido), errors.Is(err, ErrResolucionInvalida),
		errors.Is(err, ErrRespuestaRequerida), errors.Is(err, ErrMontoInvalido),
		errors.Is(err, ErrVistaInvalida):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	case errors.Is(err, ErrReporteYaAbierto), errors.Is(err, ErrFaltanteYaAvisado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	// «Tu rol no tiene partidas» solo llega acá desde la búsqueda de faltantes: la pantalla lo
	// resuelve con su propio estado vacío, así que acá es 403 y no un 500.
	case errors.Is(err, ErrSinAlcance),
		// «Todavía no sos responsable de ninguna área» (mig 0124). Va acá porque es la MISMA
		// clase: el permiso está, lo que falta es el alcance. Sin esta línea salía como 500
		// «Error interno», que es justo lo que ve un jefe de área nuevo al que nadie le asignó
		// todavía su departamento — el caso más común de la pantalla, no el raro.
		errors.Is(err, ErrSinAlcanceDePresupuesto),
		// Y el de la mitad de ingreso (mig 0125), por exactamente lo mismo.
		errors.Is(err, ErrSinPartidasDeIngreso):
		httpx.Abort(c, http.StatusForbidden, httpx.CodeSinPermiso, sinPrefijoPaquete(err))
	// Alcance por persona, desde la ficha del usuario. «No es de esta empresa» es 404 y no 403 por
	// la misma razón que `ErrFueraDeAlcance`: para esta empresa esa persona no existe, y un 403
	// confirmaría que existe en otra.
	case errors.Is(err, ErrUsuarioFueraDeLaEmpresa),
		// «Esa área no es tuya»: 404 por lo mismo, un 403 confirmaría que el área existe.
		errors.Is(err, ErrAreaFueraDeMiAlcance):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrAreaDesconocida), errors.Is(err, ErrPartidaDesconocida),
		errors.Is(err, ErrRolDeAreaInvalido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	// De NEGOCIO: el pedido está bien escrito y lo que no se cumple es que «Mi ingreso» solo mide
	// partidas de ingreso. Sin esto, asignar una de gasto se aceptaría y la persona vería su
	// partida nombrada arriba con la tabla vacía debajo, sin explicación.
	case errors.Is(err, ErrPartidaNoEsDeIngreso):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Marca por empresa (mig 0126). Cada mensaje dice QUÉ corregir —el formato del color, el peso
	// o la extensión— porque se arreglan de formas distintas y «datos inválidos» obliga a adivinar.
	case errors.Is(err, ErrColorMarcaInvalido), errors.Is(err, ErrLogoVacio),
		errors.Is(err, ErrLogoMuyGrande), errors.Is(err, ErrLogoTipoInvalido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	// «Esta empresa no tiene logotipo» es 404 y no un error: la pantalla cae a la insignia del
	// grupo, que es el estado normal de cualquier empresa recién instalada.
	case errors.Is(err, ErrSinLogo):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrDimensionInvalida), errors.Is(err, ErrPresupuestoNegativo),
		errors.Is(err, ErrNombreRequerido), errors.Is(err, ErrRangoDePresupuestoInvalido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	// El tope de meses es una REGLA, no un dato mal escrito: «2026-01 a 2030-12» está bien formado
	// y aun así no se declara de una vez. El mensaje ya dice qué hacer («partí la carga por año»),
	// así que va entero.
	case errors.Is(err, ErrRangoDePresupuestoLargo):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Rechazos del archivo de clasificación en bloque. El mensaje ya viene redactado con qué hacer
	// («partilo por cuenta o por año», «se esperan al menos las columnas Fecha y Clasificación») y sin
	// este caso salía como 500 «error interno»: el usuario no podía distinguir un archivo rechazado de
	// una caída del servidor, y reintentaba el mismo archivo.
	case errors.Is(err, ErrClasifExcelSinEncabezado), errors.Is(err, ErrClasifExcelVacio),
		errors.Is(err, ErrClasifExcelDemasiadasFilas):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// El encabezado que no se reconoció, CON lo que el archivo traía (21-oct-2026). Es un error
	// TIPADO, no un centinela, porque su texto cambia con cada archivo: lleva adentro las primeras
	// filas y qué se entendió de cada una. Sin este caso saldría por el `default` como 500 y el
	// diagnóstico entero —que es el punto— no llegaría a la pantalla.
	case errors.As(err, &encabezado):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Lo mismo para el diccionario del catálogo: sus dos centinelas tampoco estaban mapeados.
	case errors.Is(err, ErrDiccionarioVacio), errors.Is(err, ErrDiccionarioSinEncabezado):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Reversa de una carga (mig 0085). Los tres centinelas y el error tipado van juntos acá porque
	// el modo de falla clásico de este paquete es justo el contrario: un centinela nuevo que el
	// switch no conoce sale como 500 «error interno», y el usuario no puede distinguir un rechazo
	// con explicación de una caída del servidor.
	case errors.Is(err, ErrMotivoReversaRequerido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	case errors.Is(err, ErrImportacionYaRevertida), errors.Is(err, ErrImportacionNoRevertida),
		errors.Is(err, ErrImportacionRevertidaNoSeConfirma):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	case errors.As(err, &reversaBloqueada):
		// El mensaje ya viene redactado con qué está en el medio, cuántos y qué deshacer primero.
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Cargar histórico (mig 0087). Van acá por lo de siempre en este paquete: un centinela que el
	// switch no conoce sale como 500 «error interno» y el usuario no puede distinguir un archivo
	// rechazado —con instrucciones de qué hacer— de una caída del servidor.
	case errors.Is(err, ErrCargaHistoricaNoEncontrada):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrCargaHistoricaYaConfirmada):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	case errors.Is(err, ErrHistoricoSinEncabezado), errors.Is(err, ErrHistoricoVacio),
		errors.Is(err, ErrHistoricoDemasiadasFilas), errors.Is(err, ErrHistoricoSinNadaQueCargar):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	// Archivo que no se puede abrir: es un ERROR DEL USUARIO (subió un .csv, un .xls o algo que no
	// es un libro), no una caída. Sale 400 con qué hacer, y el detalle de excelize se queda
	// envuelto en el error para el log en vez de irse a la pantalla.
	case errors.Is(err, ErrHistoricoArchivoIlegible):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(ErrHistoricoArchivoIlegible))
	case errors.As(err, &historicoBloqueado):
		// El mensaje ya nombra QUÉ mes y QUÉ cuenta: «no se puede cargar» a secas obligaría a
		// adivinar cuál de los veinticuatro meses del archivo es el que estorba.
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoPaquete(err))
	case errors.As(err, &enUso):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio,
			"No se puede eliminar: está en uso por "+enUso.Detalle+".")
	case errors.As(err, &noPermitido):
		// El motivo ya viene redactado completo (qué pasa y qué hacer en su lugar).
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, noPermitido.Motivo)
	case errors.Is(err, ErrFusionMismaEntrada), errors.Is(err, ErrFusionOtroConcepto):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, err.Error())
	case errors.Is(err, ErrCatalogoDuplicado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, "ya existe una entrada de catálogo con ese nombre")
	case errors.Is(err, ErrNoReconocido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, "formato de banco no reconocido")
	case errors.As(err, &fechasIlegibles):
		// El mensaje va completo: dice que NO es un mes sin movimientos y muestra la fecha que
		// no se entendió, que es el dato con el que se arregla el adaptador.
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, fechasIlegibles.Error())
	case errors.Is(err, ErrIBANNoCoincide):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio,
			"el IBAN del archivo no coincide con la cuenta seleccionada; elija la cuenta correcta antes de importar")
	case errors.Is(err, ErrClasificacionInvalida):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, "la clasificación no corresponde al concepto")
	case errors.Is(err, ErrCotizacionesIncompletas):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, "faltan cotizaciones del mes (día 1, 15 y último)")
	case errors.Is(err, ErrTCYaCongelado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, "el tipo de cambio del mes ya está congelado")
	case errors.Is(err, ErrPeriodoYaCerrado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, "el período ya está cerrado")
	case errors.Is(err, ErrTrasladoInvalido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, "par de traslado inválido (misma cuenta, no opuestos o fuera de tolerancia)")
	case errors.Is(err, ErrPartidaNoEncontrada):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado,
			"la partida no existe, ya fue anulada, o el acta de ese mes ya está firmada")
	case errors.Is(err, ErrPartidaInvalida), errors.Is(err, ErrSignoRequerido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, err.Error())
	case errors.Is(err, ErrActaNoCuadra), errors.Is(err, ErrSaldoDelMesFaltante):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, err.Error())
	case errors.Is(err, ErrConciliacionPendiente):
		// Detalle de cuáles cuentas faltan, para que el cierre diga qué hacer y no solo «no».
		var conc *ErrorConciliacion
		msg := "hay cuentas sin conciliar; el período no se puede cerrar hasta que todas cuadren y estén firmadas"
		if errors.As(err, &conc) {
			msg = "faltan " + strconv.Itoa(conc.Pendientes) + " acta(s) de conciliación sin firmar: " +
				strings.Join(conc.Cuentas, ", ")
		}
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, msg)
	case errors.Is(err, ErrSaldoCongelado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, err.Error())
	case errors.Is(err, ErrSaldoInvalido), errors.Is(err, ErrSinCuentas):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, err.Error())
	// Formatos de banco configurables (mig 0108). Los de validación van con su texto completo:
	// cada uno explica QUÉ falta, y es lo único que tiene quien está configurando columnas por
	// número. Un «datos inválidos» genérico acá deja a alguien probando a ciegas.
	case errors.Is(err, ErrFormatoSinNombre), errors.Is(err, ErrFormatoFechaDesconocida),
		errors.Is(err, ErrFormatoColumnaInvalida), errors.Is(err, ErrFormatoDebilParaDetectar),
		errors.Is(err, ErrFormatoSenalVacia):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoPaquete(err))
	case errors.Is(err, ErrFormatoNoEncontrado):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoPaquete(err))
	case errors.Is(err, ErrFormatoDuplicado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoPaquete(err))
	default:
		httpx.AbortInterno(c, h.log, "bancos "+op, err)
	}
}

// sinPrefijoPaquete quita el «bancos: » del texto del error antes de mandarlo a la pantalla.
//
// El prefijo es útil en los logs —dice de qué paquete salió— y ruido para quien lee el mensaje en la
// interfaz: lo que necesita es «no se encontró el encabezado…», no el nombre del módulo de Go.
func sinPrefijoPaquete(err error) string {
	return strings.TrimPrefix(err.Error(), "bancos: ")
}
