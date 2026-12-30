package cxp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Repository abstrae el acceso a datos de proveedores.
type Repository interface {
	Crear(ctx context.Context, empresaID string, p ProveedorInput) (Proveedor, error)
	Listar(ctx context.Context, empresaID string, f FiltrosProveedor, page, pageSize int) (ListaProveedores, error)
	PorID(ctx context.Context, empresaID, id string) (Proveedor, error)
	Actualizar(ctx context.Context, empresaID, id string, p ProveedorInput) (Proveedor, error)
	Desactivar(ctx context.Context, empresaID, id string) error

	// Documentos CxP
	CrearDocumento(ctx context.Context, empresaID string, in DocumentoInput, totalCRC decimal.Decimal, tc *decimal.Decimal, usuarioID string) (Documento, error)
	ListarDocumentos(ctx context.Context, empresaID string, f FiltrosDocumentos) (ListaDocumentos, error)
	DocumentoPorID(ctx context.Context, empresaID, id string) (Documento, error)
	DocumentoPorClave(ctx context.Context, empresaID, clave string) (Documento, error)
	CambiarEstado(ctx context.Context, empresaID, id, de, a string) (int64, error)
	CambiarEstadoMulti(ctx context.Context, empresaID, id string, de []string, a string) (int64, error)
	Programar(ctx context.Context, empresaID, id, fecha, huella string) (int64, error)
	Clasificar(ctx context.Context, empresaID, id, conceptoID, clasificacionID, subclasificacionID string) (int64, error)
	AsignarTipo(ctx context.Context, empresaID, id, tipo string) (int64, error)
	GuardarGastoDefault(ctx context.Context, empresaID, proveedorID, conceptoID, clasificacionID, subclasificacionID string) error
	// ResumenBandeja: conteo/monto por fase. deptIDs nil = todas las áreas; no-nil (aun vacío)
	// = solo esos departamentos (scoping del validador de área).
	ResumenBandeja(ctx context.Context, empresaID string, deptIDs []string) ([]FaseBandeja, error)
	ProgramarAprobados(ctx context.Context, empresaID string, ids []string, fecha string) (int64, error)
	AsignarPrioridad(ctx context.Context, empresaID, id, prioridad string) (int64, error)
	GuardarNotaRevision(ctx context.Context, empresaID, id, nota string) error
	// GuardarMedioPago deja escrito con qué se pagó una factura que no salió por el banco, y la
	// saca del lote si estaba en uno (mig 0102). Devuelve si salió de un lote, para poder decirlo.
	GuardarMedioPago(ctx context.Context, empresaID, id string, in MedioPagoInput, usuarioID string) (bool, error)
	// ValeDeCajaChicaExiste verifica el vale antes de ligarlo: un id que no existe guardaría una
	// referencia muerta, y el expediente diría que hay respaldo donde no lo hay.
	ValeDeCajaChicaExiste(ctx context.Context, empresaID, valeID string) (bool, error)
	RegistrarGastoProveedor(ctx context.Context, empresaID, proveedorID, conceptoID, clasificacionID, subclasificacionID string) error
	AprenderCondicionPago(ctx context.Context, empresaID, proveedorID, condicion string, plazoDias int) error
	GastosDeProveedor(ctx context.Context, empresaID, proveedorID string) ([]GastoFrecuente, error)

	// Catálogo de gasto — 3er nivel (Subclasificación), exclusivo de CxP.
	ListarSubclasificaciones(ctx context.Context, empresaID, clasificacionID string) ([]Subclasificacion, error)
	CrearSubclasificacion(ctx context.Context, empresaID, clasificacionID, nombre string) (Subclasificacion, error)

	// Catálogo de departamentos (centros de costo) por empresa.
	// Prioridades de pago configurables (mig 0121). `CodigosDePrioridadValidos` reemplaza al CHECK
	// que la migración quitó: es lo que impide marcar una factura con un código inventado.
	Prioridades(ctx context.Context, empresaID string, soloActivas bool) ([]Prioridad, error)
	CrearPrioridad(ctx context.Context, empresaID string, in PrioridadInput) (Prioridad, error)
	ActualizarPrioridad(ctx context.Context, empresaID, id string, in PrioridadInput) (Prioridad, error)
	EliminarPrioridad(ctx context.Context, empresaID, id string) error
	CodigosDePrioridadValidos(ctx context.Context, empresaID string) ([]string, error)

	ListarDepartamentos(ctx context.Context, empresaID string, soloActivos bool) ([]Departamento, error)
	CrearDepartamento(ctx context.Context, empresaID string, in DepartamentoInput) (Departamento, error)
	ActualizarDepartamento(ctx context.Context, empresaID, id string, in DepartamentoInput) (Departamento, error)
	DesactivarDepartamento(ctx context.Context, empresaID, id string) error
	ReactivarDepartamento(ctx context.Context, empresaID, id string) error
	EnsureDepartamentos(ctx context.Context) error

	// Validación por departamento (control operativo de área).
	AsignarDepartamentoDoc(ctx context.Context, empresaID, docID, deptoID string) (int64, error)
	EsValidador(ctx context.Context, empresaID, deptoID, usuarioID string) (bool, error)
	// DepartamentosDeUsuario devuelve los IDs de departamento donde el usuario es validador
	// (titular o suplente) en la empresa. Slice no-nil (posiblemente vacío) para poder distinguir
	// "sin áreas" (no ve nada) de "ver todo" (nil).
	DepartamentosDeUsuario(ctx context.Context, empresaID, usuarioID string) ([]string, error)
	ValidarDeptoDoc(ctx context.Context, empresaID, docID, usuarioID, respaldo, nota string) (int64, error)

	// Marca «de Contabilidad» (facturas sin área operativa que las valide).
	MarcarDocumentoContabilidad(ctx context.Context, empresaID, docID string, valor *bool, motivo, usuarioID string) (int64, error)
	MarcarProveedorContabilidad(ctx context.Context, empresaID, proveedorID string, valor bool) (int64, error)
	MarcarConceptoContabilidad(ctx context.Context, empresaID, conceptoID string, valor bool) (int64, error)
	MarcarClasificacionContabilidad(ctx context.Context, empresaID, clasificacionID string, valor bool) (int64, error)
	MarcasContabilidad(ctx context.Context, empresaID string) (MarcasContabilidad, error)
	SellarContabilidad(ctx context.Context, empresaID, docID, motivo string) error

	// Validación de área POR RIESGO (0061/0062): el veredicto se calcula al revisar y se guarda.
	EvaluarValidacion(ctx context.Context, empresaID, docID string) (motivo string, err error)
	ParametrosValidacion(ctx context.Context, empresaID string) ([]ParametroCxP, error)
	EfectoValidacion(ctx context.Context, empresaID string) (EfectoValidacion, error)
	GuardarParametroValidacion(ctx context.Context, empresaID, clave, valor, usuarioID string) (int64, error)
	DevolverDoc(ctx context.Context, empresaID, docID, nota string) (int64, error)
	ListarValidadores(ctx context.Context, empresaID, deptoID string) ([]Validador, error)
	AsignarValidador(ctx context.Context, empresaID, deptoID, usuarioID, rol string) error
	QuitarValidador(ctx context.Context, empresaID, deptoID, usuarioID string) error
	UsuariosEmpresa(ctx context.Context, empresaID string) ([]UsuarioRef, error)
	RegistrarAprobacion(ctx context.Context, empresaID, docID, usuarioID, rol string) error
	RolesAprobaciones(ctx context.Context, empresaID, docID string) ([]string, error)

	// Caja chica (fondo fijo): fondos, vales y reposición.
	ListarFondos(ctx context.Context, empresaID, custodioID string) ([]FondoCajaChica, error)
	FondoPorID(ctx context.Context, empresaID, id string) (FondoCajaChica, error)
	CrearFondo(ctx context.Context, empresaID string, in FondoInput) (FondoCajaChica, error)
	ActualizarFondo(ctx context.Context, empresaID, id string, in FondoInput) (FondoCajaChica, error)
	DesactivarFondo(ctx context.Context, empresaID, id string) error
	ListarVales(ctx context.Context, empresaID, fondoID string) ([]ValeCajaChica, error)
	CrearVale(ctx context.Context, empresaID, fondoID string, in ValeInput, usuarioID string) (string, error)
	AnularVale(ctx context.Context, empresaID, fondoID, valeID string) error
	ValesElegiblesReposicion(ctx context.Context, empresaID, fondoID string) ([]string, decimal.Decimal, error)
	VincularValesAReposicion(ctx context.Context, empresaID, fondoID, docID string, valeIDs []string) (int64, error)

	// Anticipos (netting): billetera del proveedor, aplicar/reversar y neto de la factura.
	AnticiposDisponibles(ctx context.Context, empresaID, proveedorID string) ([]AnticipoSaldo, error)
	AnticiposEmpresa(ctx context.Context, empresaID string) ([]AnticipoSaldo, error)
	SaldoAnticipo(ctx context.Context, empresaID, anticipoID string) (decimal.Decimal, error)
	AplicarAnticipo(ctx context.Context, empresaID, anticipoID, facturaID string, monto decimal.Decimal, usuarioID string) (string, error)
	// AplicarAnticiposLote: varios anticipos a la misma factura, todo-o-nada (una transacción).
	AplicarAnticiposLote(ctx context.Context, empresaID, facturaID string, apps []AplicacionInput, usuarioID string) error
	ReversarAplicacion(ctx context.Context, empresaID, facturaID, aplicacionID, usuarioID string) error
	AplicacionesDeFactura(ctx context.Context, empresaID, facturaID string) ([]AplicacionAnticipo, error)

	// Pagos y conciliación (huella Bancos↔CxP)
	DocumentosParaPago(ctx context.Context, empresaID, fecha string) ([]PagoRow, error)

	// Facturas repetidas (mismo proveedor, monto y fecha): la lista, sus documentos vivos y la
	// constancia de que un grupo ya se revisó.
	Repetidos(ctx context.Context, empresaID string) ([]GrupoRepetido, error)
	DocumentosDelGrupo(ctx context.Context, empresaID, proveedorID, total, moneda, fecha string) ([]string, error)
	MarcarRepetidoRevisado(ctx context.Context, empresaID, proveedorID, total, moneda, fecha string, documentos int, nota, usuarioID string) error
	ProveedoresPorIdentificacion(ctx context.Context, empresaID string) (map[string]ProveedorIBAN, error)
	ActualizarIBANProveedor(ctx context.Context, empresaID, proveedorID, iban string) error
	DocumentosParaPagoPorIDs(ctx context.Context, empresaID string, ids []string) ([]PagoRow, error)
	DocumentoPorHuella(ctx context.Context, empresaID, huella string) (Documento, error)
	// NetoAPagar es lo que sale del banco por esa factura (mismo cálculo que el archivo de pago).
	NetoAPagar(ctx context.Context, empresaID, docID string) (string, error)

	// Importación de facturación (Excel)
	ClavesExistentes(ctx context.Context, empresaID string, claves []string) (map[string]bool, error)
	ProveedorIDPorIdentificacion(ctx context.Context, empresaID, identificacion string) (string, bool, error)

	// Trazabilidad y dashboard ejecutivo
	HistorialDocumento(ctx context.Context, empresaID, docID string) ([]EventoHistorial, error)
	// DashboardCxP: cartera a hoy + movimiento del período (YYYY-MM). deptIDs recorta al
	// área del usuario (nil = toda la empresa), igual que ResumenBandeja.
	DashboardCxP(ctx context.Context, empresaID, periodo string, deptIDs []string) (DashboardCxP, error)

	// Lotes de pago (corte)
	CrearLote(ctx context.Context, empresaID, fechaCorte, modo string, ids []string, usuarioID string) (LotePago, error)
	// --- Pagos agrupados por proveedor (remesas, mig 0088) ---
	RemesaPorHuella(ctx context.Context, empresaID, huella string) (Remesa, error)
	// CerrarRemesa lleva a CONCILIADO las facturas de la remesa. Devuelve cuántas movió y el gasto
	// COMÚN (concepto, clasificación), vacío si el pago mezcla gastos distintos.
	CerrarRemesa(ctx context.Context, empresaID, remesaID string) (int, string, string, error)
	RemesasDeLote(ctx context.Context, empresaID, loteID string) ([]Remesa, error)
	LotePorID(ctx context.Context, empresaID, loteID string) (LotePago, error)
	// --- Nomenclatura interna del pago (mig 0090) ---
	CatalogoConCodigos(ctx context.Context, empresaID string) ([]RubroConCodigo, error)
	AsignarCodigoPago(ctx context.Context, empresaID, nivel, id, codigo string) error
	CodigoPagoDeDocumento(ctx context.Context, empresaID, documentoID string) (string, error)
	AvisoDeRemesa(ctx context.Context, empresaID, remesaID string) (AvisoDePago, error)
	AvisoDeFactura(ctx context.Context, empresaID, documentoID string) (AvisoDePago, error)
	ListarLotes(ctx context.Context, empresaID string) ([]LotePago, error)
	DocumentosParaPagoPorLote(ctx context.Context, empresaID, loteID string) ([]PagoRow, error)
	Reintentar(ctx context.Context, empresaID, id string) (int64, error)

	// El corte del lote (mig 0104). Cerrar y reabrir devuelven cuántas filas movieron: 0 significa
	// «no existe» o «ya estaba así», y los dos `...EstaCerrado` existen para distinguirlas y poder
	// decir cuál de las dos fue.
	CerrarLote(ctx context.Context, empresaID, loteID, usuarioID, fechaPago string) (int64, error)
	ReabrirLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (int64, error)
	// DescartarLote bota un corte ABIERTO y suelta sus facturas, en una sola transacción (mig 0129).
	DescartarLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (int64, error)
	// Trabajar el borrador (7-dic-2026): los tres exigen el corte ABIERTO en su propio WHERE.
	AgregarAlLote(ctx context.Context, empresaID, loteID string, ids []string) (int64, error)
	QuitarDelLote(ctx context.Context, empresaID, loteID, documentoID string) (int64, error)
	CambiarFechaDeCorte(ctx context.Context, empresaID, loteID, fecha string) (int64, error)
	LoteEstaCerrado(ctx context.Context, empresaID, loteID string) (existe, cerrado bool, err error)
	LoteDeDocumentoEstaCerrado(ctx context.Context, empresaID, id string) (bool, error)

	// La aprobación del corte (mig 0123): el paso que faltaba entre armar el listado y pagar.
	// `EstadoDelLote` es lo que permite distinguir «no existe» de «estaba en otro estado» cuando
	// un UPDATE no mueve nada, y también es la guarda de la macro.
	// El calendario de pagos (16-nov-2026): qué se paga y cuándo, y qué venció esperando.
	ProgramadoPorFecha(ctx context.Context, empresaID string) ([]FilaProgramada, error)
	VencidoPorEstado(ctx context.Context, empresaID string) ([]FilaVencida, error)

	EstadoDelLote(ctx context.Context, empresaID, loteID string) (estado string, existe bool, err error)
	MandarAAprobar(ctx context.Context, empresaID, loteID, usuarioID string) (int64, error)
	AprobarLote(ctx context.Context, empresaID, loteID, usuarioID string) (int64, error)
	DevolverLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (int64, error)
	ExcluirDelLote(ctx context.Context, empresaID, loteID, documentoID, usuarioID, motivo string) (int64, error)
	ExcluidasDelLote(ctx context.Context, empresaID, loteID string) ([]FacturaExcluida, error)
	// QuienesApruebanCortes: a quién avisarle que hay un corte esperando (7-dic-2026). Sale del
	// PERMISO `cxp.aprobar_lote`, no de una lista de correos que se desactualiza sola.
	QuienesApruebanCortes(ctx context.Context, empresaID string) ([]UsuarioRef, error)

	// El arqueo de excepción (hallazgo 3.1): lo declarado pagado que el banco nunca debitó, y la
	// columna inversa. `soloLote` vacío = todas.
	// AbrirRemesa deshace lo que hizo CerrarRemesa: las facturas de un pago agrupado vuelven de
	// CONCILIADO a PAGADO cuando se desenlaza el débito que las cerró.
	AbrirRemesa(ctx context.Context, empresaID, remesaID string) (int, error)

	// Marcado masivo del convenio del proveedor (21-oct-2026): la regla que levanta el candado del
	// contado ya existía en el INSERT del documento y NADIE la tenía puesta (0 de 649).
	CandidatosConvenio(ctx context.Context, empresaID string, soloPendientes bool) ([]CandidatoConvenio, error)
	MarcarConvenioMasivo(ctx context.Context, empresaID string, ids []string, convenio string, pasarACredito bool) (ResultadoConvenioMasivo, error)

	// El aviso de pago (mig 0117).
	EncabezadoDelAviso(ctx context.Context, empresaID, usuarioID string) (string, string, error)
	DatosDeAvisoDelLote(ctx context.Context, empresaID, loteID string) (map[string]DatosDelAviso, error)
	// El cronograma de pago (mig 0122): las líneas con su cuenta de origen, el tipo de cambio que
	// escribió tesorería, y las dos decisiones que se toman al armarlo.
	LineasDelCronograma(ctx context.Context, empresaID, loteID string) ([]FilaCronogramaCruda, error)
	TCDelCronograma(ctx context.Context, empresaID, loteID string) (decimal.Decimal, error)
	GuardarTCDelCronograma(ctx context.Context, empresaID, loteID string, tc decimal.Decimal) error
	AsignarCuentaDePago(ctx context.Context, empresaID, loteID, proveedorID, cuentaID string) (int, error)
	MarcarPorFuera(ctx context.Context, empresaID, loteID, proveedorID string, porFuera bool, usuarioID string) (int, error)

	TextosDeAvisoDelLote(ctx context.Context, empresaID, loteID string) (map[string]TextoAviso, error)
	// FirmasDelLote deriva de la AUDITORÍA quién hizo cada paso del corte, para que el papel de
	// respaldo no dependa de nombres tecleados. Devuelve también la fecha de pago (el cierre).
	FirmasDelLote(ctx context.Context, empresaID, loteID string) ([]Firma, string, error)
	GuardarTextoDeAviso(ctx context.Context, empresaID, loteID, proveedorID string, t TextoAviso, usuarioID string) (bool, error)
	BloqueadasDeProveedores(ctx context.Context, empresaID string, ids []string) (int, string, error)
	LiberarDeProveedores(ctx context.Context, empresaID string, ids []string, motivo, usuarioID string) (int64, error)

	// El pago parcial (mig 0105): lo que el banco debitó cuando no alcanzó el neto. Las tres
	// invariantes se verifican dentro de la transacción, con el movimiento bloqueado.
	RegistrarPagoParcial(ctx context.Context, empresaID, documentoID, movimientoID string, monto decimal.Decimal, moneda, motivo, usuarioID string) (string, error)
	SaldoDeFactura(ctx context.Context, empresaID, documentoID string) (SaldoDeFactura, error)
	MandarACobrarElSaldo(ctx context.Context, empresaID, documentoID string) (int64, error)

	// La nota de crédito del proveedor (mig 0106): el documento que RESTA. Las dos sumas se
	// verifican dentro de la transacción, con la nota bloqueada.
	AplicarNotaCredito(ctx context.Context, empresaID, notaID, facturaID string, monto decimal.Decimal, usuarioID string) (string, error)
	NotasDeCreditoDisponibles(ctx context.Context, empresaID, proveedorID string) ([]NotaCreditoSaldo, error)
	NotasAplicadasAFactura(ctx context.Context, empresaID, facturaID string) ([]AplicacionNotaCredito, error)
	ReversarNotaCredito(ctx context.Context, empresaID, aplicacionID, usuarioID string) (int64, error)

	FacturasSinRespaldo(ctx context.Context, empresaID, hastaFecha, soloLote string) ([]FacturaSinRespaldo, error)
	ContarAunNoVencidas(ctx context.Context, empresaID, hastaFecha string) (int, error)
	CandidatosPara(ctx context.Context, empresaID, docID string, dias int) ([]MovimientoCandidato, error)
	DebitosSinFactura(ctx context.Context, empresaID, desde, hasta string) ([]DebitoSinFactura, int, error)

	// GuardarTelefonoProveedorDeDocumento deja el número de WhatsApp en la ficha del proveedor de
	// esa factura: se escribe al momento la primera vez y queda para la próxima.
	GuardarTelefonoProveedorDeDocumento(ctx context.Context, empresaID, docID, telefono string) error
	// GuardarEmailProveedorDeDocumento hace lo mismo con el correo que se escribe al reenviar.
	GuardarEmailProveedorDeDocumento(ctx context.Context, empresaID, docID, email string) error

	// Comprobante de pago (adjunto + envío)
	// `tipo` distingue los dos documentos del expediente (mig 0103): COMPROBANTE es el recibo del
	// banco y FACTURA el que emitió el proveedor. Son los dos papeles que hay que cruzar para
	// verificar un pago, y hasta la 0103 solo se podía guardar el segundo.
	GuardarComprobante(ctx context.Context, empresaID, docID, tipo, filename, mime string, contenido []byte, usuarioID string) error
	ObtenerComprobante(ctx context.Context, empresaID, docID, tipo string) (Comprobante, error)
	ObtenerComprobanteEnvio(ctx context.Context, empresaID, docID string) (ComprobanteEnvio, error)
	// RegistrarEnvio deja la fila de bitácora del intento y, solo si salió bien, mueve la marca de
	// enviado — las dos cosas en una transacción. Reemplazó a `MarcarComprobanteEnviado`, que
	// escribía la mitad de eso sin dejar rastro de la otra mitad.
	RegistrarEnvio(ctx context.Context, empresaID, docID string, reg RegistroEnvio) (reenvio bool, enviadoEn time.Time, err error)
	ListarEnvios(ctx context.Context, empresaID, docID string) ([]EnvioComprobante, error)

	// Comprobantes de una corrida entera (la carpeta que se baja del banco).
	//
	// DestinosPorHuella resuelve de un viaje los códigos leídos en los nombres de archivo: los de
	// factura contra `documento_cxp.huella` y los de remesa contra `remesa_pago.huella`, trayendo
	// en este último caso TODAS las facturas que el pago agrupado cubre.
	DestinosPorHuella(ctx context.Context, empresaID string, codigos []string) (map[string]HuellaDestino, error)
	// GuardarComprobantesCarpeta adjunta varios archivos en UNA transacción y vuelve a verificar,
	// documento por documento, que siga estando pagado: entre previsualizar y confirmar pasan
	// minutos y el estado pudo moverse.
	GuardarComprobantesCarpeta(ctx context.Context, empresaID string, items []ItemCarpeta, usuarioID string) (ResultadoCarpeta, error)
	// PagosSinComprobante es el control inverso: de las transferencias ya pagadas, cuáles todavía
	// no tienen recibo. Una fila por TRANSFERENCIA —la remesa cuenta una sola vez— porque es lo
	// que corresponde uno a uno con un archivo del banco.
	PagosSinComprobante(ctx context.Context, empresaID, loteID string, soloFaltantes bool) ([]PagoConRecibo, error)

	// Liberar el candado del contado (mig 0097), con su huella: quién, cuándo y por qué.
	LiberarParaPago(ctx context.Context, empresaID, proveedorID string, ids []string, motivo, usuarioID string) ([]FacturaLiberada, error)
	// ConfigurarProveedorSinCandado deja la ficha lista para que las PRÓXIMAS no nazcan
	// bloqueadas. Pone las DOS condiciones que exige la regla de la 0097; devuelve si cambió algo.
	ConfigurarProveedorSinCandado(ctx context.Context, empresaID, proveedorID string) (bool, error)
	FacturasDeContado(ctx context.Context, empresaID, proveedorID string) ([]FacturaDeContado, error)
	EstadoDeBloqueo(ctx context.Context, empresaID string, ids []string) (map[string]bool, error)

	// Detalle de factura: las líneas del XML (CABYS, cantidad, precio unitario) guardadas para
	// poder analizar QUÉ se compró, no solo cuánto se pagó.
	DocumentoDeClave(ctx context.Context, empresaID, clave string) (DocumentoBreve, error)
	GuardarDetalle(ctx context.Context, empresaID, documentoID string, lineas []LineaDetalle) error
	LineasDeDocumento(ctx context.Context, empresaID, documentoID string) ([]LineaGuardada, error)
	// Relleno del detalle desde los XML que YA están guardados en la base: el camino real de
	// las facturas es el buzón, no la carga manual.
	RecepcionesSinDetalle(ctx context.Context, empresaID string, limite int) ([]RecepcionConXML, error)
	ContarRecepcionesSinDetalle(ctx context.Context, empresaID string) (int, error)
	// Análisis de gasto: el detalle agrupado por CABYS. Devuelve además el total de TODOS los
	// ítems del filtro y cuántos son, porque la lista viene recortada.
	ItemsDeGasto(ctx context.Context, empresaID string, f FiltrosGasto) ([]ItemGasto, string, int, error)
	CoberturaDeGasto(ctx context.Context, empresaID string, f FiltrosGasto) (CoberturaGasto, error)
	ComprasDeItem(ctx context.Context, empresaID, cabys string, f FiltrosGasto) ([]CompraDeItem, error)

	// Recepción de facturas por buzón de correo (etapa 2 de la ingesta).
	CedulasDeEmpresa(ctx context.Context, empresaID string) ([]string, error)
	CrearFuente(ctx context.Context, empresaID string, in FuenteInput, tokenHash, usuarioID string) (FuenteRecepcion, error)
	ListarFuentes(ctx context.Context, empresaID string) ([]FuenteRecepcion, error)
	RotarTokenFuente(ctx context.Context, empresaID, fuenteID, tokenHash string) error
	CambiarEstadoFuente(ctx context.Context, empresaID, fuenteID string, activo bool) error
	// FuentePorTokenHash resuelve la empresa y el buzón a partir del digest del token.
	// Exige que la EMPRESA esté activa: sin ese filtro, desactivar una empresa no la haría
	// dejar de ser escribible, porque los repositories filtran por empresa_id y no por activo.
	FuentePorTokenHash(ctx context.Context, tokenHash string) (TokenMaquina, error)
	TocarFuente(ctx context.Context, fuenteID string) error
	// RecepcionPorLlave devuelve la recepción ya registrada con esa llave de idempotencia.
	RecepcionPorLlave(ctx context.Context, empresaID, llave string) (Recepcion, error)
	GuardarRecepcion(ctx context.Context, empresaID string, r RecepcionNueva) (string, error)
	ResolverRecepcion(ctx context.Context, empresaID, id, estado, motivo, documentoID string) error
	ListarRecepciones(ctx context.Context, empresaID string, f FiltrosRecepcion) ([]Recepcion, error)
	RecepcionPorID(ctx context.Context, empresaID, id string) (Recepcion, error)
	ArchivoDeRecepcion(ctx context.Context, empresaID, id, cual string) (ArchivoRecepcion, error)
	// XMLDeRecepcion: para el VISOR. Devuelve nil,nil si la recepción existe pero ya no conserva
	// el XML — caso legítimo que el visor explica, en vez de tratarlo como «no existe».
	XMLDeRecepcion(ctx context.Context, empresaID, id string) ([]byte, error)
	ResumenRecepcion(ctx context.Context, empresaID string) (ResumenRecepcion, error)
	// ClaveEnOtraEmpresa dice si esa clave ya entró en OTRA empresa del grupo, sin decir en cuál.
	ClaveEnOtraEmpresa(ctx context.Context, empresaID, clave string) (bool, error)
	// UsuarioTecnicoRecepcion es el usuario con el que la máquina firma lo que crea.
	UsuarioTecnicoRecepcion(ctx context.Context) (string, error)

	// Responsabilidades mensuales (migración 0082). Lo que se ESPERA, no lo que llegó.
	ListarResponsabilidades(ctx context.Context, empresaID string, f FiltrosResponsabilidad) ([]Responsabilidad, error)
	ResponsabilidadPorID(ctx context.Context, empresaID, id string) (Responsabilidad, error)
	ResponsabilidadesActivas(ctx context.Context, empresaID string) ([]Responsabilidad, error)
	CrearResponsabilidad(ctx context.Context, empresaID string, in ResponsabilidadInput, usuarioID string) (Responsabilidad, error)
	ActualizarResponsabilidad(ctx context.Context, empresaID, id string, in ResponsabilidadInput) (Responsabilidad, error)
	CambiarEstadoResponsabilidad(ctx context.Context, empresaID, id, estado, motivo string) error
	// AbrirMes es idempotente: se apoya en UNIQUE (responsabilidad_id, periodo) y devuelve cuántas
	// filas se crearon DE VERDAD, para que la pantalla no finja haber hecho algo.
	AbrirMes(ctx context.Context, empresaID string, filas []PeriodoNuevo) (int, error)
	ListarPeriodos(ctx context.Context, empresaID string, f FiltrosPeriodo) ([]PeriodoResponsabilidad, error)
	CerrarPeriodo(ctx context.Context, empresaID, id string, c CierrePeriodo, usuarioID string) error
	ReabrirPeriodo(ctx context.Context, empresaID, id, motivo, usuarioID string) error
	// BitacoraDelPeriodo lee la historia de UN mes. Recibe el alcance porque el detalle tiene que
	// comprobarlo igual que el listado: sin eso bastaría con adivinar un id para leer la historia
	// de una responsabilidad que no le toca.
	BitacoraDelPeriodo(ctx context.Context, empresaID, periodoID string, a Alcance) ([]LineaDeBitacora, error)

	// ── El calendario de días hábiles (migración 0143) ──
	//
	// Los feriados del país no llevan empresa y los ven todas; los propios de una empresa, solo
	// ella. AniosConFeriados es lo que impide que el cálculo invente: un año sin cargar NO es un
	// año sin feriados.
	ListarFeriados(ctx context.Context, empresaID, desde, hasta string) ([]Feriado, error)
	AniosConFeriados(ctx context.Context, empresaID string) ([]int, error)
	CrearFeriado(ctx context.Context, empresaID string, in FeriadoInput, usuarioID string) (string, error)
	EliminarFeriado(ctx context.Context, empresaID, id string) error

	// ── Los recordatorios (migración 0144) ──
	//
	// ReservarRecordatorio es el candado contra el correo repetido: devuelve ErrRecordatorioYaEnviado
	// cuando ese aviso ya salió hoy, que es el resultado normal —no un fallo— de las otras tres
	// pasadas del día.
	PendientesParaRecordar(ctx context.Context, empresaID string, desde, hasta time.Time) ([]PendienteParaAvisar, error)
	ReservarRecordatorio(ctx context.Context, empresaID, clase, usuarioID string, dia time.Time, cuantas int) (string, error)
	AnotarFalloRecordatorio(ctx context.Context, id, motivo string) error
	RecordatoriosEnviados(ctx context.Context, empresaID string, limite int) ([]RecordatorioEnviado, error)
	EmpresasConRecordatorios(ctx context.Context) ([]string, error)

	// ── La apertura automática del mes (migración 0145) ──
	AnotarAperturaDelMes(ctx context.Context, empresaID, periodo string, cuantas int) error
	AperturasAutomaticas(ctx context.Context, empresaID string, limite int) ([]AperturaDelMes, error)
	EmpresasConApertura(ctx context.Context) ([]string, error)
	IDsConFilaEnElMes(ctx context.Context, empresaID, periodo string) (map[string]bool, error)
	// UltimaFechaBanco: hasta dónde alcanzan los datos para poder afirmar que algo está vencido.
	UltimaFechaBanco(ctx context.Context, empresaID string) (string, error)
	// PartidasDelRol: el recorte fino de «ver solo las mías», reutilizando la misma tabla con la
	// que Bancos resuelve la consulta por segmento (migración 0077). Va por ROL, no por persona.
	PartidasDelRol(ctx context.Context, empresaID, usuarioID string) ([]string, error)
}

type pgRepository struct{ pool *pgxpool.Pool }

// NewRepository crea el repository de CxP respaldado por PostgreSQL.
func NewRepository(pool *pgxpool.Pool) Repository { return &pgRepository{pool: pool} }

const proveedorCols = `id::text, nombre, COALESCE(tipo_identificacion, ''), COALESCE(identificacion, ''),
	COALESCE(email, ''), COALESCE(telefono, ''), COALESCE(iban, ''), retencion_renta_pct::text, exento_iva, activo,
	condicion_pago, plazo_credito_dias, convenio_manda,
	COALESCE(gasto_concepto_id::text, ''), COALESCE(gasto_clasificacion_id::text, ''), COALESCE(gasto_subclasificacion_id::text, ''),
	COALESCE(departamento, ''), es_contabilidad`

type scanner interface{ Scan(dest ...any) error }

func scanProveedor(row scanner) (Proveedor, error) {
	var p Proveedor
	err := row.Scan(&p.ID, &p.Nombre, &p.TipoIdentificacion, &p.Identificacion, &p.Email,
		&p.Telefono, &p.IBAN, &p.RetencionRentaPct, &p.ExentoIVA, &p.Activo,
		&p.CondicionPago, &p.PlazoCreditoDias, &p.ConvenioManda,
		&p.GastoConceptoID, &p.GastoClasificacionID, &p.GastoSubclasificacionID,
		&p.Departamento, &p.EsContabilidad)
	return p, err
}

func (r *pgRepository) Crear(ctx context.Context, empresaID string, in ProveedorInput) (Proveedor, error) {
	// El gasto predeterminado se valida contra la empresa (subconsultas): un id ajeno queda NULL.
	const q = `
		INSERT INTO proveedor (empresa_id, nombre, tipo_identificacion, identificacion, email, telefono, iban, retencion_renta_pct, exento_iva, condicion_pago, plazo_credito_dias,
			departamento, gasto_concepto_id, gasto_clasificacion_id, gasto_subclasificacion_id)
		VALUES ($1::uuid, $2, NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''), NULLIF($7, ''), $8, $9, COALESCE(NULLIF($10, ''), 'CONTADO'), $11,
			NULLIF($15, ''),
			(SELECT id FROM concepto WHERE id = NULLIF($12, '')::uuid AND empresa_id = $1::uuid AND visible_cxp),
			(SELECT id FROM clasificacion WHERE id = NULLIF($13, '')::uuid AND empresa_id = $1::uuid),
			(SELECT id FROM subclasificacion WHERE id = NULLIF($14, '')::uuid AND empresa_id = $1::uuid))
		RETURNING ` + proveedorCols
	p, err := scanProveedor(r.pool.QueryRow(ctx, q, empresaID, in.Nombre, in.TipoIdentificacion, in.Identificacion,
		in.Email, in.Telefono, in.IBAN, in.RetencionRentaPct, in.ExentoIVA, in.CondicionPago, in.PlazoCreditoDias,
		in.GastoConceptoID, in.GastoClasificacionID, in.GastoSubclasificacionID, in.Departamento))
	if esViolacionUnica(err) {
		return Proveedor{}, ErrProveedorDuplicado
	}
	if err != nil {
		return Proveedor{}, fmt.Errorf("cxp: crear proveedor: %w", err)
	}
	return p, nil
}

func (r *pgRepository) Listar(ctx context.Context, empresaID string, f FiltrosProveedor, page, pageSize int) (ListaProveedores, error) {
	conds := []string{"empresa_id = $1::uuid"}
	args := []any{empresaID}
	// addArg agrega un parámetro y devuelve su índice ($N) para incrustar en la condición.
	addArg := func(v any) int { args = append(args, v); return len(args) }

	if f.Q != "" {
		n := addArg("%" + f.Q + "%")
		conds = append(conds, fmt.Sprintf("(nombre ILIKE $%d OR identificacion ILIKE $%d)", n, n))
	}
	switch f.Estado {
	case "activo":
		conds = append(conds, "activo = true")
	case "inactivo":
		conds = append(conds, "activo = false")
	}
	switch f.IVA {
	case "grava":
		conds = append(conds, "exento_iva = false")
	case "exento":
		conds = append(conds, "exento_iva = true")
	}
	if f.Condicion == "CONTADO" || f.Condicion == "CREDITO" {
		conds = append(conds, fmt.Sprintf("condicion_pago = $%d", addArg(f.Condicion)))
	}
	switch f.Retencion {
	case "con":
		conds = append(conds, "retencion_renta_pct > 0")
	case "sin":
		conds = append(conds, "retencion_renta_pct = 0")
	}
	switch f.IBAN {
	case "con":
		conds = append(conds, "iban IS NOT NULL AND iban <> ''")
	case "sin":
		conds = append(conds, "(iban IS NULL OR iban = '')")
	}
	switch f.Gasto {
	case "con":
		conds = append(conds, "gasto_concepto_id IS NOT NULL")
	case "sin":
		conds = append(conds, "gasto_concepto_id IS NULL")
	}
	if f.Departamento != "" {
		conds = append(conds, fmt.Sprintf("departamento = $%d", addArg(f.Departamento)))
	}
	where := strings.Join(conds, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM proveedor WHERE "+where, args...).Scan(&total); err != nil {
		return ListaProveedores{}, fmt.Errorf("cxp: contar proveedores: %w", err)
	}
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 100
	}
	if page <= 0 {
		page = 1
	}
	args = append(args, pageSize, (page-1)*pageSize)
	listQ := "SELECT " + proveedorCols + " FROM proveedor WHERE " + where +
		fmt.Sprintf(" ORDER BY nombre LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := r.pool.Query(ctx, listQ, args...)
	if err != nil {
		return ListaProveedores{}, fmt.Errorf("cxp: listar proveedores: %w", err)
	}
	defer rows.Close()
	items := make([]Proveedor, 0, pageSize)
	for rows.Next() {
		p, err := scanProveedor(rows)
		if err != nil {
			return ListaProveedores{}, fmt.Errorf("cxp: scan proveedor: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return ListaProveedores{}, fmt.Errorf("cxp: iterar proveedores: %w", err)
	}
	return ListaProveedores{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (r *pgRepository) PorID(ctx context.Context, empresaID, id string) (Proveedor, error) {
	const q = `SELECT ` + proveedorCols + ` FROM proveedor WHERE empresa_id = $1::uuid AND id = $2::uuid`
	p, err := scanProveedor(r.pool.QueryRow(ctx, q, empresaID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Proveedor{}, ErrProveedorNoEncontrado
	}
	if err != nil {
		return Proveedor{}, fmt.Errorf("cxp: proveedor por id: %w", err)
	}
	return p, nil
}

func (r *pgRepository) Actualizar(ctx context.Context, empresaID, id string, in ProveedorInput) (Proveedor, error) {
	const q = `
		UPDATE proveedor
		SET nombre = $3, tipo_identificacion = NULLIF($4, ''), identificacion = NULLIF($5, ''),
		    email = NULLIF($6, ''), telefono = NULLIF($7, ''), iban = NULLIF($8, ''),
		    retencion_renta_pct = $9, exento_iva = $10,
		    condicion_pago = COALESCE(NULLIF($11, ''), 'CONTADO'), plazo_credito_dias = $12,
		    -- Vacío conserva lo que ya estaba: una edición que no toca este campo no puede
		    -- devolverle el proveedor al plazo del XML sin que nadie lo pida (mig 0095).
		    convenio_manda = COALESCE(NULLIF($17, ''), convenio_manda),
		    gasto_concepto_id = (SELECT c.id FROM concepto c WHERE c.id = NULLIF($13, '')::uuid AND c.empresa_id = $1::uuid AND c.visible_cxp),
		    gasto_clasificacion_id = (SELECT cl.id FROM clasificacion cl WHERE cl.id = NULLIF($14, '')::uuid AND cl.empresa_id = $1::uuid),
		    gasto_subclasificacion_id = (SELECT sc.id FROM subclasificacion sc WHERE sc.id = NULLIF($15, '')::uuid AND sc.empresa_id = $1::uuid),
		    departamento = NULLIF($16, ''),
		    actualizado_en = now()
		WHERE empresa_id = $1::uuid AND id = $2::uuid
		RETURNING ` + proveedorCols
	// $17 es `convenio_manda` y va AL FINAL de la lista aunque en el SQL aparezca en el medio: el
	// número del placeholder manda, no el orden en que se lee la sentencia. Que faltara este
	// argumento dejó la edición de proveedores rota entera —pgx rechaza la consulta con
	// «expected 17 arguments, got 16» antes de tocar la base—, así que no fallaba solo el campo
	// nuevo: no se podía guardar ningún cambio de ningún proveedor.
	p, err := scanProveedor(r.pool.QueryRow(ctx, q, empresaID, id, in.Nombre, in.TipoIdentificacion, in.Identificacion,
		in.Email, in.Telefono, in.IBAN, in.RetencionRentaPct, in.ExentoIVA, in.CondicionPago, in.PlazoCreditoDias,
		in.GastoConceptoID, in.GastoClasificacionID, in.GastoSubclasificacionID, in.Departamento, in.ConvenioManda))
	if errors.Is(err, pgx.ErrNoRows) {
		return Proveedor{}, ErrProveedorNoEncontrado
	}
	if esViolacionUnica(err) {
		return Proveedor{}, ErrProveedorDuplicado
	}
	if err != nil {
		return Proveedor{}, fmt.Errorf("cxp: actualizar proveedor: %w", err)
	}
	return p, nil
}

func (r *pgRepository) Desactivar(ctx context.Context, empresaID, id string) error {
	const q = `UPDATE proveedor SET activo = false, actualizado_en = now() WHERE empresa_id = $1::uuid AND id = $2::uuid`
	tag, err := r.pool.Exec(ctx, q, empresaID, id)
	if err != nil {
		return fmt.Errorf("cxp: desactivar proveedor: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrProveedorNoEncontrado
	}
	return nil
}

func esViolacionUnica(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
