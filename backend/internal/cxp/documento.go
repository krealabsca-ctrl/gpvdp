package cxp

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

var (
	// ErrDocumentoNoEncontrado indica que el documento no existe o no pertenece a la empresa.
	ErrDocumentoNoEncontrado = errors.New("cxp: documento no encontrado")
	// ErrDocumentoDuplicado indica que ya existe un documento con esa clave (Hacienda 4.4).
	ErrDocumentoDuplicado = errors.New("cxp: ya existe un documento con esa clave")
	// ErrTransicionInvalida indica que el documento no está en el estado requerido para la acción.
	ErrTransicionInvalida = errors.New("cxp: transición de estado no permitida")
	// ErrDocumentoBloqueadoParaPago indica que el documento no puede avanzar hacia el pago porque
	// está marcado como no pagable (una provisión que se reemplaza por la factura real, por ejemplo).
	// Existe para no responder «transición de estado no permitida», que manda a revisar el estado
	// cuando el estado está bien.
	ErrDocumentoBloqueadoParaPago = errors.New("cxp: este documento no puede pagarse por banco")
	// ErrYaAprobado indica que el usuario ya aprobó este documento.
	ErrYaAprobado = errors.New("cxp: el usuario ya aprobó este documento")
	// ErrCatalogoInvalido indica que el concepto/clasificación no existe en la empresa.
	ErrCatalogoInvalido = errors.New("cxp: concepto o clasificación no válidos")
	// ErrSinPermisoCartera indica que el usuario pidió la cartera abierta (la deuda total de la
	// empresa) sin tener cxp.cartera_abierta.
	ErrSinPermisoCartera = errors.New("cxp: no tiene permiso para ver la cartera abierta completa")
	// ErrDeptoRequerido indica que falta asignar el departamento antes de validar por área.
	ErrDeptoRequerido = errors.New("cxp: asigne el departamento antes de validar")
	// ErrNoEsValidador indica que el usuario no es validador (titular/suplente) del departamento del documento.
	ErrNoEsValidador = errors.New("cxp: no es validador de este departamento")
	// ErrRespaldoRequerido indica que falta adjuntar el respaldo para validar por área (regla dura).
	ErrRespaldoRequerido = errors.New("cxp: se requiere respaldo para validar")
	// ErrValidadorNoAprueba indica que quien validó el área no puede además aprobar la misma factura (segregación).
	ErrValidadorNoAprueba = errors.New("cxp: quien validó por el área no puede aprobar la misma factura")
	// ErrEscalamientoNoAplica indica que la factura no está trancada (hay validador y no está vencida): usar la validación normal.
	ErrEscalamientoNoAplica = errors.New("cxp: no procede escalamiento: el área tiene validador y la factura no está vencida")
	// ErrClaveRequerida indica que una factura electrónica (tipo CXP) debe traer la clave de Hacienda.
	ErrClaveRequerida = errors.New("cxp: la factura electrónica requiere la clave de Hacienda (50 dígitos)")
	// ErrMotivoAnticipoRequerido: la solicitud de anticipo exige motivo y respaldo (cotización/contrato).
	ErrMotivoAnticipoRequerido = errors.New("cxp: el anticipo requiere el motivo y su respaldo (cotización/contrato)")
	// ErrNoAprobadorContabilidad: la factura es «de Contabilidad» (se salta la validación de área)
	// y el usuario no tiene el permiso propio para aprobar esa excepción.
	ErrNoAprobadorContabilidad = errors.New("cxp: no tiene permiso para aprobar facturas de Contabilidad (se saltan la validación de área)")
	// ErrMotivoContabilidadRequerido: marcar UNA factura a mano exige decir por qué (queda en auditoría).
	ErrMotivoContabilidadRequerido = errors.New("cxp: indique el motivo para marcar la factura como de Contabilidad")
	// ErrContabilidadNoModificable: la factura ya salió del tramo donde la marca cambia algo.
	ErrContabilidadNoModificable = errors.New("cxp: la marca solo se cambia antes de aprobar la factura")
	// ErrMarcadorNoAprueba: quien marcó a mano la factura como «de Contabilidad» no puede además
	// aprobarla (misma segregación que validador≠aprobador). Si no, un solo usuario con los dos
	// permisos decide la excepción y la firma.
	ErrMarcadorNoAprueba = errors.New("cxp: quien marcó esta factura como de Contabilidad no puede además aprobarla: que la firme otra persona")
	// ErrNoEsDeContabilidad: se usó la vía de Contabilidad en una factura que NO está marcada. Es
	// un candado, no una molestia: sin él, cxp.aprobar_contabilidad aprobaría cualquier factura y
	// se convertiría en un cxp.aprobar sin la validación de área.
	ErrNoEsDeContabilidad = errors.New("cxp: esta factura no está marcada como de Contabilidad: aprobala por la vía normal")
	// ErrCorreoNoConfigurado: falta el servidor de correo saliente.
	//
	// Existe para no devolver «error interno» por una variable de entorno sin poner: el mensaje
	// dice qué falta y quién lo pone. Pasó en producción el 9 de setiembre de 2026.
	//
	// Desde la migración 0084 hay DOS lugares donde se arregla, y el mensaje nombra primero el que
	// el usuario sí puede tocar: la pantalla de Correo saliente (permiso admin.correo). Las cuatro
	// variables del servidor siguen valiendo como caída para las empresas que no configuraron el
	// suyo.
	ErrCorreoNoConfigurado = errors.New("cxp: el correo saliente no está configurado; configure el servidor de esta empresa en Configuración › Correo saliente, o pida que definan SMTP_ADDR, SMTP_FROM, SMTP_USER y SMTP_PASS en el servidor")
	// ErrParametroInvalido: la clave del umbral no existe o el valor no es un número >= 0.
	ErrParametroInvalido = errors.New("cxp: parámetro de validación no válido")
)

// Estados del documento CxP (flujo lineal).
const (
	EstRecibido = "RECIBIDO"
	EstRevisado = "REVISADO"
	// EstValidadoDepto: el área validó la conformidad (control operativo previo a la aprobación financiera).
	EstValidadoDepto = "VALIDADO_DEPTO"
	EstAprobado      = "APROBADO"
	EstProgramado    = "PROGRAMADO"
	EstPagado        = "PAGADO"
	EstConciliado    = "CONCILIADO"
	// Estados terminales fuera del flujo de pago (ciclo de revisión).
	EstDenegado  = "DENEGADO"
	EstAnulado   = "ANULADO"
	EstLiquidada = "LIQUIDADA" // viáticos/almuerzos ya pagados: se archivan sin pago
	EstRebotada  = "REBOTADA"  // el banco rechazó el pago dentro de un lote
)

// Tipos de factura (se marca al recibir; VIATICOS no genera pago).
// INTERNO: documento interno sin factura electrónica (liquidaciones, arreglos de pago,
// negociaciones internas) — no lleva clave de Hacienda; el sistema genera una referencia interna.
const (
	TipoCxP       = "CXP"
	TipoAnticipo  = "ANTICIPO"
	TipoViaticos  = "VIATICOS"
	TipoReintegro = "REINTEGRO"
	TipoInterno   = "INTERNO"
)

// Tiquete electrónico y nota de débito (16-dic-2026), los otros dos códigos que la clave de
// Hacienda distingue y el sistema trataba como facturas corrientes.
//
// ── EL TIQUETE: POR QUÉ NACE BLOQUEADO ──────────────────────────────────────────────────────
//
// Un tiquete electrónico es el comprobante de una venta en punto de venta: la compra de mostrador.
// Medido el 16-dic sobre datos reales, 31 vivos por ₡964.610,45 — Supermercados Unidos ₡204.975,
// Auto Mercado ₡194.818, China Mall ₡100.300, Megasuper, Cesar Pizza.
//
// Tres cosas medidas dicen que ese gasto ya salió por otra puerta y que volver a pagarlo sería
// pagarlo dos veces:
//
//	· Ninguno se ha pagado NUNCA por el sistema: 0 de 31 en siete meses, 0 anulados.
//	· Los 31 siguen en RECIBIDO sin avanzar un paso; el más viejo lleva 336 días. Una deuda real
//	  de ₡204.975 no espera 336 días sin que el proveedor reclame.
//	· Esos mismos proveedores emiten sobre todo FACTURAS —Supermercados Unidos, 187 facturas
//	  contra 1 tiquete—, así que el tiquete es la compra suelta de mostrador, no la relación de
//	  crédito que sí se paga por banco.
//
// Nada de eso es una PRUEBA de que ya se pagaron, y por eso el tiquete se bloquea en vez de
// anularse: queda vivo y visible en el expediente, el gasto sigue registrado y contado, pero no
// puede llegar al archivo del banco sin que una persona lo libere. Si alguno sí se debe, se
// libera y se paga. Es el mismo trato que el sistema ya le da a los viáticos y al «contado»
// declarado en el XML.
//
// ── LA NOTA DE DÉBITO: SE TIPIFICA, PERO NO SE BLOQUEA ──────────────────────────────────────
//
// Es lo contrario de la nota de crédito: el proveedor cobra MÁS sobre una factura que ya emitió.
// Así que sí es algo que se paga, y bloquearla sería dejar de pagarle lo que se le debe. Se marca
// nada más para que se vea qué es —un ajuste, no una compra nueva—. Son 2 vivas por ₡2.672,85.
//
// Decisión de la Jefatura del 16-dic-2026 para los dos casos.
const (
	TipoTiquete    = "TIQUETE"
	TipoNotaDebito = "NOTA_DEBITO"
)

// Los códigos del ANEXO 1 de la DGT-R-48-2016, en las posiciones 30-31 de la clave. Ojo con el
// orden, que es contraintuitivo: la nota de DÉBITO es 02 y la de CRÉDITO 03.
const (
	codigoHaciendaNotaDebito = "02"
	codigoHaciendaTiquete    = "04"
)

// esViaExpresa: documentos internos que gestiona Contabilidad (decisión del DF 2026-07-27,
// ampliada 2026-07-28: "hay facturas que no las validan los departamentos sino que fluyen en
// conta" — reintegros de caja chica, arreglos internos, anticipos). NO requieren validación de
// área: se aprueban directo con la matriz de firmas. Si un área igual los validó, también vale.
func esViaExpresa(tipo string) bool {
	return tipo == TipoAnticipo || tipo == TipoReintegro || tipo == TipoInterno
}

// Documento es la vista de un documento CxP hacia HTTP.
type Documento struct {
	ID          string `json:"id"`
	ProveedorID string `json:"proveedor_id"`
	// ProveedorEmail precarga el «Para» del reenvío del comprobante, que desde el 19-oct-2026 se
	// puede cambiar. Vacío en 643 de 649 proveedores: ahí el campo arranca en blanco y lo que se
	// escriba queda guardado en la ficha.
	ProveedorEmail string `json:"proveedor_email"`
	// ProveedorTelefono precarga el número del envío por WhatsApp. Vacío en los 649 de hoy.
	ProveedorTelefono string `json:"proveedor_telefono"`
	// PagadoEn es CUÁNDO salió el dinero (aaaa-mm-dd), del evento de pago. Vacío = todavía no se
	// pagó, o se pagó antes de que hubiera bitácora (carga histórica).
	PagadoEn            string  `json:"pagado_en"`
	Proveedor           string  `json:"proveedor"`
	Clave               string  `json:"clave"`
	Consecutivo         string  `json:"consecutivo"`
	Tipo                string  `json:"tipo"`
	FechaEmision        string  `json:"fecha_emision"`
	Moneda              string  `json:"moneda"`
	Subtotal            string  `json:"subtotal"`
	IVA                 string  `json:"iva"`
	Retencion           string  `json:"retencion"`
	Total               string  `json:"total"`
	TotalCRC            string  `json:"total_crc"`
	Estado              string  `json:"estado"`
	FechaPagoProgramada *string `json:"fecha_pago_programada"`
	FechaVencimiento    *string `json:"fecha_vencimiento"`
	Huella              string  `json:"huella"`
	Descripcion         string  `json:"descripcion"`
	// Clasificación de gasto (reusa el catálogo Concepto/Clasificación).
	ConceptoID         string `json:"concepto_id"`
	Concepto           string `json:"concepto"`
	ClasificacionID    string `json:"clasificacion_id"`
	Clasificacion      string `json:"clasificacion"`
	SubclasificacionID string `json:"subclasificacion_id"`
	Subclasificacion   string `json:"subclasificacion"`
	LoteID             string `json:"lote_id"`
	LoteNumero         string `json:"lote_numero"`
	TieneComprobante   bool   `json:"tiene_comprobante"`
	// TieneFactura: la factura del PROVEEDOR está adjunta (mig 0103). Es la otra mitad del
	// expediente: sin ella un pago se puede ver pero no verificar.
	TieneFactura       bool    `json:"tiene_factura"`
	ComprobanteEnviado *string `json:"comprobante_enviado_en"`
	// ClasifAuto: la clasificación vino de la memoria del proveedor (pendiente de confirmar).
	ClasifAuto bool `json:"clasif_auto"`
	// Prioridad interna de pago: "AA" (sí o sí) · "A" (puede esperar) · "" (normal).
	Prioridad string `json:"prioridad"`
	// NotaRevision: motivo registrado al denegar/anular/liquidar.
	NotaRevision string `json:"nota_revision"`
	// Validación por departamento (control operativo de área).
	DepartamentoID         string  `json:"departamento_id"`
	Departamento           string  `json:"departamento"`
	ValidadoDeptoPor       string  `json:"validado_depto_por"`
	ValidadoDeptoPorNombre string  `json:"validado_depto_por_nombre"`
	ValidadoDeptoEn        *string `json:"validado_depto_en"`
	ValidacionRespaldo     string  `json:"validacion_respaldo"`
	// Anticipos: suma aplicada (CRC, activos) y neto a pagar/aprobar (total_crc − aplicados).
	AnticiposAplicados string `json:"anticipos_aplicados"`
	NetoCRC            string `json:"neto_crc"`
	// ProveedorAnticipoDisponible: el proveedor tiene algún anticipo con saldo (para marcar la fila).
	ProveedorAnticipoDisponible bool `json:"proveedor_anticipo_disponible"`

	// --- Factura «de Contabilidad»: no requiere validación de área ---
	//
	// ContabilidadOrigen dice DE DÓNDE sale la marca, y es el único dato que viaja: "" (no es de
	// Contabilidad), "FACTURA" (marcada a mano), "PROVEEDOR", "CLASIFICACION" o "CONCEPTO".
	// EsContabilidad se deriva de él, no se consulta aparte: dos campos calculados por separado
	// terminan discrepando y entonces la pantalla dice una cosa y el candado hace otra.
	ContabilidadOrigen string `json:"contabilidad_origen"`
	EsContabilidad     bool   `json:"es_contabilidad"`
	// ContabilidadMotivo es el motivo escrito al marcarla a mano (obligatorio en ese caso).
	ContabilidadMotivo string `json:"contabilidad_motivo"`
	// RequiereValidacion: si el ÁREA tiene que confirmar la conformidad. nil = todavía no evaluado
	// (se evalúa al revisar). El motivo dice por qué: MONTO, PROVEEDOR_NUEVO o DESVIO.
	RequiereValidacion *bool  `json:"requiere_validacion"`
	ValidacionMotivo   string `json:"validacion_motivo"`

	// ContabilidadMarcadoPor es quién marcó ESTA factura a mano. Existe para la segregación de
	// funciones: quien decide que una factura se salta la validación de área no puede además
	// firmarla. Sin esto, un solo usuario con los dos permisos cierra el ciclo completo.
	ContabilidadMarcadoPor string `json:"contabilidad_marcado_por"`

	// BloqueadoParaPago: no se puede programar ni entrar al archivo del banco, aunque el estado lo
	// permitiría. Viaja al cliente para que la pantalla pueda EXPLICARLO: sin este campo, intentar
	// programarlo devolvía «transición de estado no permitida» y nadie entendía por qué.
	BloqueadoParaPago bool   `json:"bloqueado_para_pago"`
	BloqueoMotivo     string `json:"bloqueo_motivo"`
	// RecepcionID es la recepción de la que salió este documento, si entró por el buzón y todavía
	// conserva su XML. Vacío = entró por Excel o a mano, y entonces NO HAY factura que mostrar:
	// el XML nunca llegó al ERP por ese camino. Es lo que decide si la fila ofrece «Ver».
	RecepcionID string `json:"recepcion_id,omitempty"`
	// PagoBanco es el MOVIMIENTO BANCARIO con el que esta factura se pagó, cuando la conciliación
	// por huella los enlazó. Es la otra mitad de `PagoCxP` en Bancos: el enlace existía en la base
	// desde la migración 0043 y ninguna de las dos pantallas lo mostraba, así que «¿con cuál pago
	// se cerró esta factura?» solo se podía contestar leyendo SQL. Ausente = sin enlace todavía.
	PagoBanco *PagoBancoDelDocumento `json:"pago_banco,omitempty"`
	// MedioPago dice con qué se pagó una factura que se cerró por FUERA del banco: caja chica,
	// viáticos, tarjeta o efectivo (mig 0102). Ausente = no se cerró por esa vía. Es lo único que
	// explica por qué una LIQUIDADA no tiene movimiento bancario que la respalde.
	MedioPago *MedioPagoDelDocumento `json:"medio_pago,omitempty"`
	// Remesa es el pago agrupado dentro del que se fue esta factura, cuando el lote se cortó por
	// proveedor. Ausente = se paga sola y su propia huella es lo que viaja al banco.
	//
	// Existe porque la pantalla mostraba SIEMPRE la huella de la factura, y en un pago agrupado esa
	// huella no viaja a ningún lado: lo que sale en la macro —y lo único que vuelve en el estado de
	// cuenta— es «REM 0035-01 CXPR-…». Quien tenía el archivo del banco de un lado y la Bandeja del
	// otro veía dos códigos distintos para el mismo pago y no podía cruzarlos.
	Remesa *RemesaDelDocumento `json:"remesa,omitempty"`
}

// RemesaDelDocumento es lo mínimo para reconocer el pago agrupado desde la fila de una factura:
// cómo se llama en el estado de cuenta y con cuántas facturas comparte la transferencia.
type RemesaDelDocumento struct {
	ID string `json:"id"`
	// Huella es el código interno del pago agrupado («CXPR-…»), el que vuelve del banco.
	Huella string `json:"huella"`
	// Referencia es la mitad legible («REM 0035-01»), la que una persona lee y busca.
	Referencia string `json:"referencia"`
	// Facturas es cuántas cubre la transferencia, contando esta. Siempre ≥ 1.
	Facturas int `json:"facturas"`
}

// PagoBancoDelDocumento es el movimiento bancario que pagó una factura, con lo mínimo para
// reconocerlo: cuándo salió, de cuál cuenta y por cuánto.
type PagoBancoDelDocumento struct {
	MovimientoID string `json:"movimiento_id"`
	Fecha        string `json:"fecha"`
	// Cuenta es el alias de la cuenta bancaria («BN Jardines Colones»), no el IBAN.
	Cuenta string `json:"cuenta"`
	Banco  string `json:"banco"`
	// Debito es lo que el banco debitó de verdad, que puede diferir del neto de la factura: la
	// conciliación no empareja cuando difieren, pero un enlace hecho a mano sí puede traerlo.
	Debito string `json:"debito"`
}

// Orígenes posibles de la marca «de Contabilidad».
const (
	ContaOrigenFactura       = "FACTURA"
	ContaOrigenProveedor     = "PROVEEDOR"
	ContaOrigenClasificacion = "CLASIFICACION"
	ContaOrigenConcepto      = "CONCEPTO"
)

// EtiquetaOrigenContabilidad explica la marca en una frase, para la pantalla y la auditoría.
func EtiquetaOrigenContabilidad(origen string) string {
	switch origen {
	case ContaOrigenFactura:
		return "marcada a mano en esta factura"
	case ContaOrigenProveedor:
		return "el proveedor está marcado como de Contabilidad"
	case ContaOrigenClasificacion:
		return "la clasificación está marcada como de Contabilidad"
	case ContaOrigenConcepto:
		return "el concepto está marcado como de Contabilidad"
	default:
		return ""
	}
}

// DocumentoInput son los datos para crear un documento (manual o desde el XML 4.4).
type DocumentoInput struct {
	ProveedorID  string
	Clave        string
	Consecutivo  string
	FechaEmision string // YYYY-MM-DD
	Moneda       string // CRC | USD
	Subtotal     decimal.Decimal
	IVA          decimal.Decimal
	Retencion    decimal.Decimal
	Total        decimal.Decimal
	TC           decimal.Decimal // requerido si moneda = USD
	Descripcion  string
	Vencimiento  string // YYYY-MM-DD o "" (para el archivo de pagos maestro)
	Tipo         string // "" => CXP por defecto
	// BloqueadoParaPago marca un documento que NO debe salir por el banco aunque su estado lo
	// permita. Lo usan las provisiones que otro módulo genera y que se reemplazan por la factura
	// REAL del proveedor en vez de pagarse: sin esto se podía pagar la provisión y después la
	// factura verdadera, o sea el mismo gasto dos veces. Ver la migración 0072.
	BloqueadoParaPago bool
	BloqueoMotivo     string
}

// FiltrosDocumentos filtra la hoja de documentos.
type FiltrosDocumentos struct {
	Estado      string
	Estados     []string // varios estados a la vez (pestañas de la Bandeja)
	Q           string   // búsqueda libre: proveedor, consecutivo o clave
	ProveedorID string
	// Filtros de la Bandeja: por categoría de gasto y por rango de monto (total_crc).
	ConceptoID      string
	ClasificacionID string
	MontoMin        string
	MontoMax        string
	// Rango de fechas de la Bandeja (YYYY-MM-DD, inclusivo en las dos puntas).
	//
	// `CampoFecha` dice SOBRE CUÁL fecha se filtra: "emision" (por defecto), "vencimiento" o
	// "pago" (la programada). Son las tres que la pantalla ya muestra y por las que ya ordena, y
	// preguntan cosas distintas: «qué facturó el proveedor en agosto» no es «qué se vence en
	// agosto» ni «qué se va a pagar en agosto». Un solo par de campos con un selector evita tres
	// pares de fechas en la barra, que nadie usaría bien.
	Desde      string
	Hasta      string
	CampoFecha string

	LoteID     string // filtra las facturas de un lote de pago
	LoteFiltro string // "sin" = sin lote asignado · "con" = con lote
	Orden      string // "vencimiento" => calendariza por fecha de vencimiento; default: emisión desc
	// Vencimiento: tramo de antigüedad del dashboard ("vencido" = todos los vencidos, o una
	// clave de tramo: v90, v61, v31, v1, s7, s30, futuro, sin_fecha). Hace navegable el
	// panel de vencimientos: del número se llega a las facturas que lo componen.
	Vencimiento string
	// Abierta limita a la CARTERA VIVA (lo que todavía se debe), con la misma frontera que
	// usa el tablero. Es lo que hace que el conteo de un tramo y su listado coincidan: sin
	// esto, el drill-down caía en una sola fase y perdía las facturas del mismo tramo que ya
	// habían avanzado en el flujo.
	Abierta bool
	// DepartamentoIDs: scoping por área del validador. nil = sin filtro (ve todo);
	// no-nil (aun vacío) = solo esos departamentos (vacío ⇒ no ve nada).
	DepartamentoIDs []string
	// Contabilidad filtra por la marca «de Contabilidad»: "si" = solo las que se saltan la
	// validación de área, "no" = solo las que la necesitan, "" = todas. Sin este filtro, las
	// facturas de Contabilidad quedan mezcladas entre miles y hay que buscarlas a ojo.
	Contabilidad string
	// RequiereValidacion filtra la cola del área: "si" = solo lo que un área debe confirmar,
	// "no" = lo que puede seguir sin esperarla, "" = todo.
	RequiereValidacion string
	// Fase filtra por la cola de trabajo de la Bandeja (rec/val/apr/cnt/pag/bco/pgd/arc), con la
	// misma expresión que cuenta el encabezado. Una fase ya no equivale a una lista de estados.
	Fase string
	// Prioridad filtra el corte de pago: "AA" (sí o sí), "A" (puede esperar), "AA_A" (las dos
	// priorizadas) o "sin" (las que nadie priorizó). "" = todas.
	//
	// Existe para poder armar un corte «solo las AA»: la prioridad era un dato que se veía y se
	// ordenaba, pero no se podía filtrar, así que para pagar solo lo urgente había que buscarlo a
	// ojo entre miles de filas.
	Prioridad string
	Page      int
	PageSize  int
}

// Campos de fecha por los que la Bandeja deja filtrar.
const (
	// FechaEmision es la del documento: «qué facturó el proveedor en agosto». Es la de siempre y
	// la que ordena la lista por defecto.
	FechaEmision = "emision"
	// FechaVencimiento: «qué se vence en agosto». Es por la que ordena la fase «Por pagar».
	FechaVencimiento = "vencimiento"
	// FechaPago es la fecha de pago PROGRAMADA: «qué quedó cortado para agosto».
	FechaPago = "pago"
	// FechaPagado es cuándo se pagó DE VERDAD: «qué salió del banco en agosto».
	//
	// Distinta de FechaPago, y la diferencia es justamente lo que se audita: una factura se
	// programa para el 15 y se paga el 22. Filtrar por la programada para responder «qué pagamos
	// en agosto» devuelve lo que se PENSABA pagar, no lo que se pagó.
	//
	// Sale del EVENTO de auditoría y no de `actualizado_en`, que se reescribe con cualquier
	// edición posterior (adjuntar el comprobante, reclasificar) y arrastraría la factura a otro
	// mes. Mismo criterio que el ciclo de pago del tablero.
	FechaPagado = "pagado"
)

// FechaISOValida dice si el texto es una fecha aaaa-mm-dd que existe en el calendario.
//
// El selector de fecha del navegador dispara en CADA tecla del año y rellena con ceros, así que
// tecleando «2026» el cliente llega a pedir «0002-08-01». Sin esta guarda ese texto llega al
// `::date` de Postgres: en un caso revienta con un 500 «error interno» y en otro («0202-08-01»)
// devuelve 200 con una lista vacía, que es peor, porque parece un filtro que funcionó. El piso de
// cuatro cifras corta las dos puntas. Misma regla que en Bancos.
func FechaISOValida(v string) bool {
	t, err := time.Parse("2006-01-02", v)
	return err == nil && t.Year() >= 1000 && t.Format("2006-01-02") == v
}

// columnaFecha traduce el campo pedido a una columna REAL, desde una whitelist.
//
// La columna se concatena al SQL —no puede ir como parámetro—, así que esto es lo único que separa
// un filtro de una inyección. Cualquier valor desconocido cae en emisión, que es el defecto de la
// pantalla: un campo mal escrito NO puede abrir otra columna ni tumbar la consulta.
func columnaFecha(campo string) string {
	switch campo {
	case FechaVencimiento:
		return "d.fecha_vencimiento"
	case FechaPago:
		return "d.fecha_pago_programada"
	case FechaPagado:
		// La del EVENTO, en día de Costa Rica. Un pago hecho a las 18:30 de acá es de ese día,
		// no del siguiente: el evento se guarda en UTC y sin convertir, los pagos de la tarde se
		// irían al día después y no calzarían con el estado de cuenta.
		return "(" + sqlFechaPagada + " AT TIME ZONE 'America/Costa_Rica')::date"
	default:
		return "d.fecha_emision"
	}
}

// sqlFechaPagada es CUÁNDO se pagó, leído del primer evento de pago del documento.
//
// No existe una columna con esto. `actualizado_en` se reescribe con cualquier edición posterior
// —adjuntar el comprobante, reclasificar— así que usarla pondría la factura en el mes equivocado.
// Es la misma fuente que el ciclo de pago del tablero, y por eso no pueden discrepar.
const sqlFechaPagada = `(SELECT MIN(a.ts) FROM auditoria_evento a
	WHERE a.empresa_id = d.empresa_id AND a.entidad = 'documento_cxp' AND a.entidad_id = d.id
	  AND a.accion IN ('PAGAR_DOCUMENTO', 'CONCILIAR_AUTO', 'CONCILIAR_DOCUMENTO'))`

// Valores ESPECIALES del filtro de prioridad. No son códigos: describen un conjunto.
//
// Antes de la mig 0121 el filtro era un mapa cerrado con los tres códigos que existían ('AA', 'A',
// 'AA_A'). Con las prioridades configurables eso dejó de servir: un código nuevo no estaría en el
// mapa y el filtro lo ignoraría en silencio, que es justo lo que el comentario de abajo previene.
//
// `FiltroPrioridadUrgentes` reemplaza al viejo 'AA' donde lo que se quería decir era «lo que se
// paga sí o sí»: eso ahora lo declara el catálogo con su bandera `urgente`, así que sigue
// funcionando aunque mañana haya tres prioridades urgentes en vez de una.
const (
	FiltroPrioridadSin      = "sin"
	FiltroPrioridadCon      = "con"
	FiltroPrioridadUrgentes = "urgentes"
)

// condicionPrioridad arma la condición del filtro y devuelve los parámetros que necesita.
//
// NUNCA interpola el valor recibido: un código que viene del cliente va como parámetro. Y un valor
// vacío no filtra nada —el criterio del proyecto es que un filtro que no se entiende se ignora,
// nunca que devuelva un subconjunto silencioso—.
//
// Devuelve la condición con un marcador `%d` por cada parámetro que agrega, para que quien la use
// numere los suyos: esta función no sabe cuántos argumentos lleva ya la consulta.
func condicionPrioridad(valor string) (plantilla string, params []any) {
	switch valor {
	case "":
		return "", nil
	case FiltroPrioridadSin:
		return "COALESCE(d.prioridad, '') = ''", nil
	case FiltroPrioridadCon:
		return "COALESCE(d.prioridad, '') <> ''", nil
	case FiltroPrioridadUrgentes:
		// Las urgentes salen del CATÁLOGO DE LA MISMA EMPRESA del documento: así el filtro sigue
		// la configuración de cada una, y nunca cruza la de otra.
		return `d.prioridad IN (SELECT pr.codigo FROM prioridad_cxp pr
		                         WHERE pr.empresa_id = d.empresa_id AND pr.urgente AND pr.activa)`, nil
	default:
		// Un código cualquiera. Va como parámetro, no interpolado.
		return "d.prioridad = $%d", []any{valor}
	}
}

// GastoFrecuente es una categoría usada históricamente con un proveedor.
type GastoFrecuente struct {
	ConceptoID         string `json:"concepto_id"`
	Concepto           string `json:"concepto"`
	ClasificacionID    string `json:"clasificacion_id"`
	Clasificacion      string `json:"clasificacion"`
	SubclasificacionID string `json:"subclasificacion_id"`
	Subclasificacion   string `json:"subclasificacion"`
	Usos               int    `json:"usos"`
}

// FaseBandeja es el resumen (conteo + monto) de una fase de la Bandeja CxP.
type FaseBandeja struct {
	Fase     string `json:"fase"` // rec | apr | pag | bco | pgd | arc
	Cantidad int    `json:"cantidad"`
	Monto    string `json:"monto"`
}

// ListaDocumentos es la respuesta paginada.
type ListaDocumentos struct {
	Items    []Documento `json:"items"`
	Total    int         `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}
