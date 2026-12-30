package cxp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/auth"
	"github.com/gpvdp/erp/internal/httpx"
	"github.com/gpvdp/erp/internal/shared"
)

// Handler expone los endpoints de CxP (bajo RequireEmpresa).
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler construye el handler de CxP.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

type proveedorRequest struct {
	Nombre             string `json:"nombre" validate:"required"`
	TipoIdentificacion string `json:"tipo_identificacion" validate:"omitempty,oneof=FISICA JURIDICA DIMEX NITE"`
	Identificacion     string `json:"identificacion"`
	Email              string `json:"email" validate:"omitempty,email"`
	Telefono           string `json:"telefono"`
	IBAN               string `json:"iban"`
	RetencionRentaPct  string `json:"retencion_renta_pct"`
	ExentoIVA          bool   `json:"exento_iva"`
	CondicionPago      string `json:"condicion_pago" validate:"omitempty,oneof=CONTADO CREDITO"`
	PlazoCreditoDias   int    `json:"plazo_credito_dias" validate:"gte=0,lte=365"`
	// ConvenioManda: de dónde sale el vencimiento de sus facturas. «XML» (default, el comprobante
	// manda) o «PROVEEDOR» (manda este plazo, aunque el XML traiga otro). Vacío conserva lo que
	// el proveedor ya tenía configurado.
	ConvenioManda string `json:"convenio_manda" validate:"omitempty,oneof=XML PROVEEDOR"`
	// Gasto predeterminado (alimenta el AUTO de sus facturas).
	GastoConceptoID         string `json:"gasto_concepto_id" validate:"omitempty,uuid"`
	GastoClasificacionID    string `json:"gasto_clasificacion_id" validate:"omitempty,uuid"`
	GastoSubclasificacionID string `json:"gasto_subclasificacion_id" validate:"omitempty,uuid"`
	// Departamento: área de la empresa (vocabulario controlado desde el frontend).
	Departamento string `json:"departamento" validate:"omitempty,max=40"`
}

func (req proveedorRequest) aInput() (ProveedorInput, error) {
	ret := decimal.Zero
	if s := req.RetencionRentaPct; s != "" {
		v, err := decimal.NewFromString(s)
		if err != nil {
			return ProveedorInput{}, err
		}
		ret = v
	}
	return ProveedorInput{
		Nombre:                  req.Nombre,
		TipoIdentificacion:      req.TipoIdentificacion,
		Identificacion:          req.Identificacion,
		Email:                   req.Email,
		Telefono:                req.Telefono,
		IBAN:                    req.IBAN,
		RetencionRentaPct:       ret,
		ExentoIVA:               req.ExentoIVA,
		CondicionPago:           req.CondicionPago,
		PlazoCreditoDias:        req.PlazoCreditoDias,
		ConvenioManda:           req.ConvenioManda,
		GastoConceptoID:         req.GastoConceptoID,
		GastoClasificacionID:    req.GastoClasificacionID,
		GastoSubclasificacionID: req.GastoSubclasificacionID,
		Departamento:            req.Departamento,
	}, nil
}

// CrearProveedor POST /v1/cxp/proveedores
func (h *Handler) CrearProveedor(c *gin.Context) {
	empresaID, usuarioID, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	in, ok := bindProveedor(c)
	if !ok {
		return
	}
	p, err := h.svc.Crear(c.Request.Context(), empresaID, in, usuarioID)
	if err != nil {
		h.responderError(c, err, "crear-proveedor")
		return
	}
	c.JSON(http.StatusCreated, p)
}

// ListarProveedores GET /v1/cxp/proveedores?q=&estado=&iva=&condicion=&retencion=&iban=&gasto=&departamento=&page=&page_size=
func (h *Handler) ListarProveedores(c *gin.Context) {
	empresaID, _, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	f := FiltrosProveedor{
		Q:            c.Query("q"),
		Estado:       c.Query("estado"),
		IVA:          c.Query("iva"),
		Condicion:    c.Query("condicion"),
		Retencion:    c.Query("retencion"),
		IBAN:         c.Query("iban"),
		Gasto:        c.Query("gasto"),
		Departamento: c.Query("departamento"),
	}
	lista, err := h.svc.Listar(c.Request.Context(), empresaID, f,
		atoiDefault(c.Query("page"), 1), atoiDefault(c.Query("page_size"), 100))
	if err != nil {
		h.responderError(c, err, "listar-proveedores")
		return
	}
	c.JSON(http.StatusOK, lista)
}

// ProveedorPorID GET /v1/cxp/proveedores/:id
func (h *Handler) ProveedorPorID(c *gin.Context) {
	empresaID, _, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	p, err := h.svc.PorID(c.Request.Context(), empresaID, c.Param("id"))
	if err != nil {
		h.responderError(c, err, "proveedor-por-id")
		return
	}
	c.JSON(http.StatusOK, p)
}

// ActualizarProveedor PATCH /v1/cxp/proveedores/:id
func (h *Handler) ActualizarProveedor(c *gin.Context) {
	empresaID, usuarioID, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	in, ok := bindProveedor(c)
	if !ok {
		return
	}
	p, err := h.svc.Actualizar(c.Request.Context(), empresaID, c.Param("id"), in, usuarioID)
	if err != nil {
		h.responderError(c, err, "actualizar-proveedor")
		return
	}
	c.JSON(http.StatusOK, p)
}

// DesactivarProveedor POST /v1/cxp/proveedores/:id/desactivar
func (h *Handler) DesactivarProveedor(c *gin.Context) {
	empresaID, usuarioID, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	if err := h.svc.Desactivar(c.Request.Context(), empresaID, c.Param("id"), usuarioID); err != nil {
		h.responderError(c, err, "desactivar-proveedor")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---- helpers ----

func ctxEmpresa(c *gin.Context) (empresaID, usuarioID string, ok bool) {
	claims, exists := auth.ClaimsFromContext(c)
	if !exists {
		httpx.Abort(c, http.StatusUnauthorized, httpx.CodeNoAutenticado, "no autenticado")
		return "", "", false
	}
	return claims.EmpresaID, claims.UsuarioID(), true
}

func bindProveedor(c *gin.Context) (ProveedorInput, bool) {
	var req proveedorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "cuerpo inválido")
		return ProveedorInput{}, false
	}
	if err := httpx.Validate.Struct(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, err.Error())
		return ProveedorInput{}, false
	}
	in, err := req.aInput()
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "retencion_renta_pct inválido")
		return ProveedorInput{}, false
	}
	return in, true
}

func (h *Handler) responderError(c *gin.Context, err error, op string) {
	// El servidor de correo rechazó el envío. Ya viene clasificado y SIN el texto crudo del
	// servidor (internal/shared/smtp.go); acá solo se le pone el estado. Sin este caso, todo fallo
	// de SMTP saldría por el `default` como 500 «error interno» y el usuario no leería el motivo.
	var errSMTP *shared.ErrorSMTP
	switch {
	case errors.As(err, &errSMTP):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, errSMTP.Error())
	case errors.Is(err, ErrProveedorNoEncontrado), errors.Is(err, ErrDocumentoNoEncontrado), errors.Is(err, ErrComprobanteNoEncontrado), errors.Is(err, ErrDepartamentoNoEncontrado), errors.Is(err, ErrAplicacionNoEncontrada),
		errors.Is(err, ErrFondoNoEncontrado), errors.Is(err, ErrValeNoEncontrado):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoCxP(err))
	case errors.Is(err, ErrFuenteNoEncontrada), errors.Is(err, ErrRecepcionNoEncontrada),
		errors.Is(err, ErrRemesaNoEncontrada), errors.Is(err, ErrLoteNoEncontrado):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoCxP(err))
	// El aviso de pago (mig 0117). El proveedor ajeno al corte es un NO ENCONTRADO dentro de ese
	// corte —existe, pero no ahí—, y el texto largo una regla de negocio con su medida adentro.
	// El catálogo de prioridades (mig 0121). «No encontrada» es 404 y el resto son reglas: el
	// pedido está bien escrito y lo que no se cumple es una condición que la pantalla puede
	// explicar. `ErrPrioridadNoEncontrada` llega envuelto con la lista de códigos válidos cuando
	// alguien marca una factura con uno que no existe, así que su frase entera importa.
	case errors.Is(err, ErrPrioridadNoEncontrada):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoCxP(err))
	case errors.Is(err, ErrCodigoPrioridadRepetido), errors.Is(err, ErrPrioridadEnUso):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	case errors.Is(err, ErrCodigoPrioridadRequerido), errors.Is(err, ErrNombrePrioridadRequerido),
		errors.Is(err, ErrTonoPrioridadInvalido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// El tipo de cambio del cronograma (mig 0122). Los dos son 422 y su frase entera importa: una
	// dice que hay dólares sin colonizar y la otra que el número no sirve, y el arreglo es
	// distinto —escribirlo, o escribirlo bien—.
	case errors.Is(err, ErrTCCronogramaRequerido), errors.Is(err, ErrTCCronogramaInvalido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// Las facturas repetidas (mig 0140). El grupo que ya no existe es 404 porque alguien lo
	// resolvió mientras la pantalla lo mostraba —no es culpa de quien hizo clic—; los otros dos
	// son guardarraíles y su frase entera dice qué hacer en su lugar.
	case errors.Is(err, ErrGrupoRepetidoNoExiste):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoCxP(err))
	case errors.Is(err, ErrDocumentoNoEsDelGrupo), errors.Is(err, ErrUltimaDelGrupo):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrProveedorNoEstaEnElCorte):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoCxP(err))
	case errors.Is(err, ErrTextoDeAvisoLargo):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrFuenteDuplicada), errors.Is(err, ErrCodigoPagoDuplicado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	// El corte del lote (mig 0104). Son conflictos de ESTADO, no errores de datos: el lote existe
	// y la petición está bien escrita; lo que pasa es que el lote ya está como se pedía, o al
	// revés. 409 y el texto del centinela, que dice qué hacer.
	case errors.Is(err, ErrLoteYaCerrado), errors.Is(err, ErrLoteNoEstaCerrado),
		errors.Is(err, ErrLoteCerradoNoSeToca),
		// La aprobación del corte (mig 0123). Son la misma clase: el corte existe y la petición
		// está bien, lo que no calza es EN QUÉ PUNTO está. Pasa cuando dos personas miran el
		// mismo corte y una lo mueve mientras la otra decide, que es el caso normal un viernes.
		errors.Is(err, ErrLoteNoEstaAbierto), errors.Is(err, ErrLoteNoEstaEnAprobacion),
		errors.Is(err, ErrLoteSinAprobar), errors.Is(err, ErrLoteNoSeTocaAprobado),
		errors.Is(err, ErrFacturaNoEstaEnElLote),
		// Descartar (mig 0129) y trabajar el borrador (7-dic): misma clase. El corte existe y el
		// permiso está; lo que no calza es que ya salió de tesorería.
		errors.Is(err, ErrLoteNoSeDescartaAprobado), errors.Is(err, ErrLoteNoEsBorrador),
		errors.Is(err, ErrFacturaNoEstaEnElBorrador):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	// El pago parcial (mig 0105). CONFLICTO los dos que son de estado —el movimiento ya está
	// aplicado, la factura no está en el punto del flujo donde un débito tiene sentido— y REGLA DE
	// NEGOCIO los de monto, que llevan su frase entera porque cada uno tiene un arreglo distinto.
	case errors.Is(err, ErrMovimientoYaAplicado), errors.Is(err, ErrParcialFacturaNoPagable),
		errors.Is(err, ErrSinSaldoQueCobrar):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	case errors.Is(err, ErrParcialMontoInvalido), errors.Is(err, ErrParcialExcedeFactura),
		errors.Is(err, ErrParcialExcedeMovimiento):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// La nota de crédito (mig 0106). Todas son REGLA DE NEGOCIO salvo la ventana del flujo, que es
	// un conflicto de estado: el documento está bien, lo que no corresponde es el momento. Cada una
	// lleva su frase entera porque cada una tiene un arreglo distinto, y la de la factura ya
	// aprobada nombra el camino que sí queda (registrar el pago parcial).
	case errors.Is(err, ErrNotaFacturaNoNeteable):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	case errors.Is(err, ErrNoEsNotaCredito), errors.Is(err, ErrNotaSobreNota),
		errors.Is(err, ErrNotaProveedorDistinto), errors.Is(err, ErrNotaMonedaDistinta),
		errors.Is(err, ErrNotaMontoInvalido), errors.Is(err, ErrNotaExcedeFactura),
		errors.Is(err, ErrNotaExcedeSuSaldo):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrMotivoReaperturaRequerido), errors.Is(err, ErrEnlaceMotivoRequerido),
		errors.Is(err, ErrMotivoDesenlaceRequerido), errors.Is(err, ErrParcialMotivoRequerido),
		errors.Is(err, ErrMotivoCobroRequerido),
		// Los dos de la mig 0123: van con los otros motivos porque son la misma regla —una huella
		// que alguien va a leer meses después no se llena con «ok»—.
		errors.Is(err, ErrMotivoDevolucionRequerido), errors.Is(err, ErrMotivoExclusionRequerido),
		errors.Is(err, ErrMotivoDescarteRequerido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// La fecha con que se cierra el corte (mig 0128). Son 400 y no 422: lo que está mal es la
	// FORMA del dato —no es una fecha, o es de mañana—, no una regla de negocio incumplida. Cada
	// mensaje dice cuál de las dos cosas pasó, que se arreglan distinto.
	case errors.Is(err, ErrFechaDePagoFutura), errors.Is(err, ErrFechaDePagoInvalida),
		// La fecha del corte (7-dic) va acá por lo mismo: lo que está mal es la FORMA del dato.
		errors.Is(err, ErrFechaDeCorteInvalida):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoCxP(err))
	// Agregar sin que entre ninguna: el corte está bien y el permiso también; lo que no califica
	// son las facturas pedidas. Es regla de negocio, y la frase dice qué condición les falta.
	case errors.Is(err, ErrSinFacturasQueAgregar):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrRecepcionNoReintentable):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrTokenRecepcionInvalido):
		httpx.Abort(c, http.StatusUnauthorized, httpx.CodeNoAutenticado, sinPrefijoCxP(err))
	case errors.Is(err, ErrFondoDuplicado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	case errors.Is(err, ErrNoEsCustodio), errors.Is(err, ErrSinPermisoCartera):
		httpx.Abort(c, http.StatusForbidden, httpx.CodeSinPermiso, sinPrefijoCxP(err))
	case errors.Is(err, ErrValeSobreLimite), errors.Is(err, ErrFondoInsuficiente), errors.Is(err, ErrFondoSinProveedor),
		errors.Is(err, ErrSinValesPendientes), errors.Is(err, ErrValeYaEnReposicion), errors.Is(err, ErrFondoInactivo),
		errors.Is(err, ErrValeGastoRequerido), errors.Is(err, ErrValeDetalleRequerido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrDocNoPagado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	// La carpeta de comprobantes. «Vacía» es un pedido mal armado (400); «nada que adjuntar» es un
	// pedido correcto con una carpeta que no sirve (422) — y ese segundo caso lo contesta el
	// handler con el cruce adjunto, porque el detalle de por qué es lo único que permite
	// arreglarla. Acá quedan los dos igual para que ninguna otra ruta los deje salir como 500.
	case errors.Is(err, ErrCarpetaVacia):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoCxP(err))
	case errors.Is(err, ErrNadaQueAdjuntar):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// ErrSinDestinatario lo devuelve el transporte cuando la dirección queda vacía al limpiarla
	// (un correo de proveedor de solo espacios pasa el `!= ""` del service). Sin este caso saldría
	// como 500 «error interno» sobre algo que sí se puede explicar.
	// `ErrTelefonoInvalido` va con ellos: es el mismo hecho —no hay a quién mandarle— por el otro
	// canal, y su frase dice qué escribir.
	case errors.Is(err, ErrProveedorSinEmail), errors.Is(err, shared.ErrSinDestinatario),
		errors.Is(err, ErrTelefonoInvalido), errors.Is(err, ErrEmailDestinoInvalido),
		errors.Is(err, ErrTipoAdjuntoInvalido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrProveedorDuplicado), errors.Is(err, ErrDocumentoDuplicado), errors.Is(err, ErrDepartamentoDuplicado),
		errors.Is(err, ErrDepartamentoInactivoConEseNombre):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	case errors.Is(err, ErrTransicionInvalida), errors.Is(err, ErrYaAprobado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	// Bloqueado para pago es una regla de negocio, no un conflicto de estado: el pedido está bien
	// formado y el estado es correcto, lo que no corresponde es pagarlo por banco.
	case errors.Is(err, ErrDocumentoBloqueadoParaPago):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// ErrSinComprobantes estaba declarado y sin traducir: subir un archivo legible pero sin
	// comprobantes devolvía 500 «error interno» en vez de decir qué le faltaba al archivo. Lo
	// encontró TestTodoCentinelaTieneTraduccionHTTP, no un usuario.
	case errors.Is(err, ErrArchivoVacio), errors.Is(err, ErrFormatoImportacion),
		errors.Is(err, ErrSinComprobantes),
		errors.Is(err, ErrAccionInvalida), errors.Is(err, ErrFechaPagoRequerida), errors.Is(err, ErrSinDocumentos),
		errors.Is(err, ErrPeriodoInvalido), errors.Is(err, ErrModoPagoInvalido),
		errors.Is(err, ErrCodigoPagoInvalido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoCxP(err))
	case errors.Is(err, ErrRolNoAutorizado), errors.Is(err, ErrNoEsValidador), errors.Is(err, ErrValidadorNoAprueba),
		errors.Is(err, ErrNoAprobadorContabilidad), errors.Is(err, ErrMarcadorNoAprueba):
		httpx.Abort(c, http.StatusForbidden, httpx.CodeSinPermiso, sinPrefijoCxP(err))
	case errors.Is(err, ErrCatalogoInvalido):
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoCxP(err))
	case errors.Is(err, ErrDeptoRequerido), errors.Is(err, ErrRespaldoRequerido), errors.Is(err, ErrEscalamientoNoAplica),
		errors.Is(err, ErrClaveRequerida), errors.Is(err, ErrMotivoAnticipoRequerido),
		errors.Is(err, ErrMotivoContabilidadRequerido), errors.Is(err, ErrContabilidadNoModificable),
		errors.Is(err, ErrNoEsDeContabilidad), errors.Is(err, ErrParametroInvalido),
		// Falta configurar el correo saliente. Es 422 y no 500 a propósito: el sistema está bien,
		// falta un dato del servidor, y el mensaje dice cuál.
		errors.Is(err, ErrCorreoNoConfigurado),
		// Correo por empresa (mig 0084): la contraseña del buzón está guardada y no se puede leer.
		// Los dos son 422 y los dos dicen qué hacer; ninguno cae silenciosamente al correo global,
		// que sería mandarle a los proveedores de una empresa desde el buzón de otra.
		errors.Is(err, ErrCifradoNoDisponible), errors.Is(err, ErrSecretoCorreoIlegible):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrNoEsAnticipo), errors.Is(err, ErrAnticipoNoPagado), errors.Is(err, ErrProveedorDistinto),
		errors.Is(err, ErrMonedaNoNeteable), errors.Is(err, ErrFacturaNoNeteable), errors.Is(err, ErrMontoAplicacionInvalido),
		errors.Is(err, ErrReversaNoPermitida):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// Responsabilidades mensuales (migración 0082).
	case errors.Is(err, ErrResponsabilidadNoEncontrada), errors.Is(err, ErrPeriodoNoEncontrado):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoCxP(err))
	case errors.Is(err, ErrPeriodoYaCerrado):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	// ErrPruebaYaUsada es 409: esa factura o ese débito YA cerró otra responsabilidad, y dejar
	// pasar el segundo haría que un solo pago apagara dos alarmas.
	case errors.Is(err, ErrPruebaYaUsada):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	// Liberar el candado del contado (mig 0097). El motivo es 422 —el pedido está bien formado,
	// le falta la explicación que exige la regla— y «no está bloqueada» es 409, porque el estado
	// de la factura no es el que el pedido supone. Los dos tienen que llegar con su texto a la
	// pantalla: salir como «error interno» es justo lo que esta semana obligó a adivinar.
	case errors.Is(err, ErrMotivoLiberacionRequerido):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrSinProveedores), errors.Is(err, ErrDemasiadosProveedores),
		errors.Is(err, ErrConvenioInvalido):
		// El convenio marcado en lote (21-oct-2026). Los tres son 400 y no 422: lo que está mal es el
		// pedido mismo —venir sin proveedores, traer más de los que se aceptan de una vez, o un
		// convenio que no es ninguno de los dos valores—, no una regla que el pedido no cumple.
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, sinPrefijoCxP(err))
	case errors.Is(err, ErrNoEstaBloqueada):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	// «Ya se pagó por otro medio» (mig 0102). Mismo criterio: lo que le falta al pedido es 422; el
	// vale que no existe es 404, porque se pidió un recurso que no está.
	// El vale inexistente ya lo traduce el bloque de caja chica (es el mismo ErrValeNoEncontrado).
	case errors.Is(err, ErrMedioPagoInvalido), errors.Is(err, ErrMotivoMedioPagoRequerido),
		errors.Is(err, ErrValeSoloCajaChica):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	case errors.Is(err, ErrMotivoObligatorio), errors.Is(err, ErrPruebaObligatoria),
		errors.Is(err, ErrSinComprobanteNoDeducible), errors.Is(err, ErrRespaldoSinArchivo),
		errors.Is(err, ErrPeriodicidadInvalida), errors.Is(err, ErrMismoTitularYSuplente):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	// El calendario de días hábiles (mig 0143). Repetir una fecha es un conflicto —el feriado ya
	// está y no hay nada que arreglar—, mientras que el nombre vacío y la fecha ilegible son
	// errores del formulario.
	case errors.Is(err, ErrFeriadoNoEncontrado):
		httpx.Abort(c, http.StatusNotFound, httpx.CodeNoEncontrado, sinPrefijoCxP(err))
	// ErrRecordatorioYaEnviado no es una falla: es el candado contra el correo repetido. Llega
	// acá solo si alguna vez se deja de consumir en el servicio, y entonces 409 dice exactamente
	// lo que pasó —ese aviso ya salió hoy— en vez de un «error interno».
	case errors.Is(err, ErrRecordatorioYaEnviado):
		c.JSON(http.StatusConflict, gin.H{"error": "ese recordatorio ya salió hoy"})
	case errors.Is(err, ErrFeriadoRepetido):
		httpx.Abort(c, http.StatusConflict, httpx.CodeConflicto, sinPrefijoCxP(err))
	case errors.Is(err, ErrFeriadoSinNombre), errors.Is(err, ErrFeriadoFechaInvalida),
		errors.Is(err, ErrConvencionInvalida):
		httpx.Abort(c, http.StatusUnprocessableEntity, httpx.CodeReglaNegocio, sinPrefijoCxP(err))
	default:
		// Red de seguridad: id UUID inválido (22P02) o fecha inválida (22007/22008) → 400, no 500.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "22P02" || pgErr.Code == "22007" || pgErr.Code == "22008") {
			httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "dato inválido (id o fecha con formato incorrecto)")
			return
		}
		// La causa real se guarda en el log con una REFERENCIA que el usuario también ve. Sin
		// ella, un «error interno» pelado obliga a adivinar: el motivo existe, pero está en una
		// línea de log que nadie sabe cuál es (ver internal/httpx/interno.go).
		httpx.AbortInterno(c, h.log, "cxp "+op, err)
	}
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// sinPrefijoCxP quita el «cxp: » con que se declaran los errores de dominio.
//
// El prefijo existe para que un error que viaja por los logs diga de qué módulo salió. En la
// PANTALLA no aporta nada: quien lee «cxp: decí por qué esta factura sí se paga por banco» ya
// sabe que está en Cuentas por pagar, y el prefijo solo le da aspecto de error técnico a un
// mensaje escrito para él. Bancos, Grupo e Inventario ya lo hacían; CxP era el que faltaba.
func sinPrefijoCxP(err error) string {
	return strings.TrimPrefix(err.Error(), "cxp: ")
}
