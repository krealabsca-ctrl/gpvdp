package cxp

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

type fakeRepo struct {
	// Facturas repetidas (mig 0140).
	repetidos          []GrupoRepetido
	idsDelGrupo        []string
	errDelGrupo        error
	revisadoLlamado    bool
	revisadoDocumentos int
	revisadoNota       string
	// Prioridades configurables (mig 0121). `codigosPrioridad` es lo que el servicio consulta para
	// no dejar marcar una factura con un código que no existe en el catálogo: esa validación
	// reemplazó al CHECK que la migración quitó de la base.
	// Las firmas del corte, para el papel de respaldo del pago.
	// El cronograma de pago (mig 0122).
	lineasCronograma []FilaCronogramaCruda
	// Con qué fecha de pago se cerró el lote (mig 0128).
	fechaPagoAlCerrar string
	// El aviso a la gerencia de que hay un corte esperando (7-dic-2026). `aprobadoresFake` es
	// quién tiene `cxp.aprobar_lote`; vacío imita lo que hoy devuelve la base de verdad.
	aprobadoresFake []UsuarioRef
	errAprobadores  error
	// Descartar el corte (mig 0129). `descartoLote` guarda el motivo con que llegó al repositorio;
	// `descarteNoMueveNada` imita la carrera —alguien mandó el corte a aprobar entre la consulta
	// del estado y el UPDATE—, que es el único camino por el que el UPDATE no toca ninguna fila.
	descartoLote        string
	descarteNoMueveNada bool
	estadoLoteFake      string
	lotesFake           []LotePago
	// Trabajar el borrador (7-dic-2026).
	agregadasAlLote   []string
	entranAlLote      int
	quitadaDelLote    string
	quitarNoMueveNada bool
	fechaDeCorteNueva string
	tcCronograma      decimal.Decimal
	cuentaAsignada    string
	marcoPorFuera     bool
	firmasDelLote     []Firma
	fechaPagoDelLote  string
	prioridades       []Prioridad
	codigosPrioridad  []string
	// Liberar el candado del contado, y dejar la ficha para que las próximas no nazcan trancadas
	// (4-nov-2026). `seConfiguroProveedor` deja ver si se tocó la ficha: no debe tocarse cuando
	// no se liberó nada.
	liberadas            []FacturaLiberada
	estadoBloqueo        map[string]bool
	configuroProveedor   bool
	seConfiguroProveedor bool
	// Marcado del convenio en lote: qué se le pidió al repositorio y qué devuelve.
	convenioPasarACredito bool
	convenioRecibido      string
	convenioIDs           []string
	resultadoConvenio     ResultadoConvenioMasivo
	// El aviso de pago: lo que el repositorio devuelve y con qué se lo llamó.
	datosAviso            map[string]DatosDelAviso
	textosAviso           map[string]TextoAviso
	textoAvisoGuardado    *TextoAviso
	proveedorDelTexto     string
	avisoProveedorEnCorte bool
	empresaDelAviso       string
	usuarioDelAviso       string
	errEncabezadoAviso    error
	// Remesas (pagos agrupados). `capRemesaCerrada` deja ver si se intentó cerrar y cuál.
	remesaPorHuella  Remesa
	errRemesa        error
	cerradas         int
	conceptoComun    string
	clasifComun      string
	capRemesaCerrada string
	remesasDeLote    []Remesa
	aviso            AvisoDePago
	errAviso         error
	lote             LotePago
	errLote          error
	rubros           []RubroConCodigo
	codigoPago       string
	errCodigo        error
	capCodigo        string
	capCodigoNivel   string
	capCodigoID      string

	// Medio de pago alterno (mig 0102): lo que el repositorio recibió, y lo que contesta.
	medioGuardado     *MedioPagoInput
	medioGuardadoPor  string
	medioEstabaEnLote bool
	multiRechaza      bool
	valesQueExisten   map[string]bool
	telefonoGuardado  string
	emailGuardado     string
	tipoGuardado      string
	tipoPedido        string

	creado      *ProveedorInput
	doc         Documento            // lo que devuelve DocumentoPorID por defecto (para probar guards)
	docs        map[string]Documento // por id (anticipos: factura y anticipo distintos)
	esValidador bool                 // lo que devuelve EsValidador
	// Scoping por área: qué devuelve DepartamentosDeUsuario y qué filtro se capturó.
	deptsDeUsuario  []string
	capListDepts    []string
	capListSet      bool
	capResumenDepts []string
	capResumenSet   bool
	// Huella Bancos↔CxP.
	docPorHuella Documento
	errPorHuella error
	netoAPagar   string
	capA         string // último estado destino pasado a CambiarEstado
	filasCambio  int64  // lo que devuelve CambiarEstado (0 = conflicto, por defecto)
	// Anticipos.
	saldoAnticipo  decimal.Decimal
	aplicarLlamado bool
	loteAplicado   int
	// Aprobación: qué roles ya aprobaron y a qué estado transicionó CambiarEstadoMulti.
	rolesAprobaciones []string
	capMultiA         string
	// Marca «de Contabilidad»: lo capturado y el modo «el UPDATE no tocó nada».
	contaMarcaDoc    *bool
	contaMotivoDoc   string
	contaFilasCero   bool
	contaSellado     bool
	contaSelloMotivo string
	// Validación por riesgo.
	motivoValidacion string
	parametros       []ParametroCxP
	paramGuardado    string
	paramFilasCero   bool
	efecto           EfectoValidacion
	// Carga de IBAN.
	provsPorCedula map[string]ProveedorIBAN
	ibanGuardado   map[string]string
	// Visor del comprobante: el XML que el repo dice tener guardado.
	xmlRecepcion []byte
	// Responsabilidades mensuales: lo que devuelve el repo y lo que el service le pasó.
	respLista         []Responsabilidad
	respActivas       []Responsabilidad
	periodos          []PeriodoResponsabilidad
	conFilaEnElMes    map[string]bool
	bancoHasta        string
	partidasDelRol    []string
	respCreada        *ResponsabilidadInput
	respEstado        string
	respMotivo        string
	respReabiertoPor  string
	bitacora          []LineaDeBitacora
	feriados          []Feriado
	aniosFeriados     []int
	capFeriado        *FeriadoInput
	capFeriadoBorrado string
	errCrearFeriado   error
	errBorrarFeriado  error
	// Los recordatorios (migración 0144). `reservados` recuerda qué turnos ya se apartaron, que es
	// lo que hace que el fake pueda demostrar la idempotencia sin base de datos.
	pendientesRecordar    []PendienteParaAvisar
	reservados            map[string]bool
	fallosAnotados        map[string]string
	recordatoriosHist     []RecordatorioEnviado
	empresasRecordatorios []string
	errReservar           error
	// La apertura automática (migración 0145).
	aperturas            []AperturaDelMes
	capAperturaPeriodo   string
	capAperturaCuantas   int
	empresasApertura     []string
	capAlcanceBitacora   *Alcance
	capFiltrosResp       FiltrosResponsabilidad
	capFiltrosRespSet    bool
	capFiltrosPeriodo    FiltrosPeriodo
	capFiltrosPeriodoSet bool
	capAbrirMes          []PeriodoNuevo
	capAbrirMesSet       bool
	// abrirMesCreadas: cuántas dice el repo que creó DE VERDAD (-1 = todas las que le pasaron).
	// Sirve para simular el segundo clic, donde el UNIQUE no deja crear nada.
	abrirMesCreadas int
	capCierre       *CierrePeriodo
	// Caja chica.
	fondo          FondoCajaChica
	valesElegibles []string
	valesTotal     decimal.Decimal
	valeCreado     bool
	// Comprobante: lo que el repo dice tener adjunto y lo que el service le mandó escribir en la
	// bitácora. `envios` es la lista de filas registradas — la prueba de que un envío FALLIDO
	// también deja constancia, que es justo lo que antes no pasaba.
	compEnvio    ComprobanteEnvio
	errCompEnvio error
	envios       []RegistroEnvio
	errRegistrar error
	reenvio      bool
	listaEnvios  []EnvioComprobante
}

func (f *fakeRepo) Crear(_ context.Context, _ string, p ProveedorInput) (Proveedor, error) {
	f.creado = &p
	return Proveedor{ID: "prov-1", Nombre: p.Nombre, RetencionRentaPct: p.RetencionRentaPct.String(), Activo: true}, nil
}
func (f *fakeRepo) Listar(context.Context, string, FiltrosProveedor, int, int) (ListaProveedores, error) {
	return ListaProveedores{Items: []Proveedor{}, Page: 1, PageSize: 100}, nil
}
func (f *fakeRepo) PorID(context.Context, string, string) (Proveedor, error) {
	return Proveedor{ID: "prov-1"}, nil
}
func (f *fakeRepo) Actualizar(context.Context, string, string, ProveedorInput) (Proveedor, error) {
	return Proveedor{ID: "prov-1"}, nil
}
func (f *fakeRepo) Desactivar(context.Context, string, string) error { return nil }

func (f *fakeRepo) CrearDocumento(context.Context, string, DocumentoInput, decimal.Decimal, *decimal.Decimal, string) (Documento, error) {
	return Documento{}, nil
}
func (f *fakeRepo) ListarDocumentos(_ context.Context, _ string, filtros FiltrosDocumentos) (ListaDocumentos, error) {
	f.capListDepts = filtros.DepartamentoIDs
	f.capListSet = true
	return ListaDocumentos{}, nil
}

// DocumentoPorClave busca por la llave anti-duplicado. El fake recorre los documentos sembrados:
// alcanza para probar la recuperación de un duplicado sin levantar una base.
func (f *fakeRepo) DocumentoPorClave(_ context.Context, _ string, clave string) (Documento, error) {
	for _, d := range f.docs {
		if d.Clave == clave {
			return d, nil
		}
	}
	if f.doc.Clave == clave {
		return f.doc, nil
	}
	return Documento{}, ErrDocumentoNoEncontrado
}

func (f *fakeRepo) DocumentoPorID(_ context.Context, _ string, id string) (Documento, error) {
	if d, ok := f.docs[id]; ok {
		return d, nil
	}
	return f.doc, nil
}
func (f *fakeRepo) AnticiposDisponibles(context.Context, string, string) ([]AnticipoSaldo, error) {
	return nil, nil
}
func (f *fakeRepo) ListarFondos(context.Context, string, string) ([]FondoCajaChica, error) {
	return nil, nil
}
func (f *fakeRepo) FondoPorID(context.Context, string, string) (FondoCajaChica, error) {
	return f.fondo, nil
}
func (f *fakeRepo) CrearFondo(_ context.Context, _ string, in FondoInput) (FondoCajaChica, error) {
	return FondoCajaChica{ID: "fondo-1", Nombre: in.Nombre, Activo: true}, nil
}
func (f *fakeRepo) ActualizarFondo(context.Context, string, string, FondoInput) (FondoCajaChica, error) {
	return f.fondo, nil
}
func (f *fakeRepo) DesactivarFondo(context.Context, string, string) error { return nil }
func (f *fakeRepo) ListarVales(context.Context, string, string) ([]ValeCajaChica, error) {
	return nil, nil
}
func (f *fakeRepo) CrearVale(context.Context, string, string, ValeInput, string) (string, error) {
	f.valeCreado = true
	return "vale-1", nil
}
func (f *fakeRepo) AnularVale(context.Context, string, string, string) error { return nil }
func (f *fakeRepo) ValesElegiblesReposicion(context.Context, string, string) ([]string, decimal.Decimal, error) {
	return f.valesElegibles, f.valesTotal, nil
}
func (f *fakeRepo) VincularValesAReposicion(context.Context, string, string, string, []string) (int64, error) {
	return int64(len(f.valesElegibles)), nil
}
func (f *fakeRepo) AnticiposEmpresa(context.Context, string) ([]AnticipoSaldo, error) {
	return nil, nil
}
func (f *fakeRepo) SaldoAnticipo(context.Context, string, string) (decimal.Decimal, error) {
	return f.saldoAnticipo, nil
}
func (f *fakeRepo) AplicarAnticipo(context.Context, string, string, string, decimal.Decimal, string) (string, error) {
	f.aplicarLlamado = true
	return "aa-1", nil
}
func (f *fakeRepo) AplicarAnticiposLote(_ context.Context, _ string, _ string, apps []AplicacionInput, _ string) error {
	f.aplicarLlamado = true
	f.loteAplicado = len(apps)
	return nil
}
func (f *fakeRepo) ReversarAplicacion(context.Context, string, string, string, string) error {
	return nil
}
func (f *fakeRepo) AplicacionesDeFactura(context.Context, string, string) ([]AplicacionAnticipo, error) {
	return nil, nil
}

// CambiarEstado devuelve filasCambio (0 por defecto, para los tests de conflicto) y anota el
// estado destino, que es lo que verifica la conciliación por huella.
func (f *fakeRepo) CambiarEstado(_ context.Context, _, _, _, a string) (int64, error) {
	f.capA = a
	return f.filasCambio, nil
}
func (f *fakeRepo) Programar(context.Context, string, string, string, string) (int64, error) {
	return 0, nil
}
func (f *fakeRepo) Clasificar(context.Context, string, string, string, string, string) (int64, error) {
	return 0, nil
}
func (f *fakeRepo) ListarSubclasificaciones(context.Context, string, string) ([]Subclasificacion, error) {
	return nil, nil
}
func (f *fakeRepo) CrearSubclasificacion(context.Context, string, string, string) (Subclasificacion, error) {
	return Subclasificacion{}, nil
}
func (f *fakeRepo) ListarDepartamentos(context.Context, string, bool) ([]Departamento, error) {
	return nil, nil
}
func (f *fakeRepo) CrearDepartamento(context.Context, string, DepartamentoInput) (Departamento, error) {
	return Departamento{}, nil
}
func (f *fakeRepo) ActualizarDepartamento(context.Context, string, string, DepartamentoInput) (Departamento, error) {
	return Departamento{}, nil
}
func (f *fakeRepo) DesactivarDepartamento(context.Context, string, string) error { return nil }
func (f *fakeRepo) ReactivarDepartamento(context.Context, string, string) error  { return nil }
func (f *fakeRepo) EnsureDepartamentos(context.Context) error                    { return nil }
func (f *fakeRepo) AsignarDepartamentoDoc(context.Context, string, string, string) (int64, error) {
	return 1, nil
}
func (f *fakeRepo) EsValidador(context.Context, string, string, string) (bool, error) {
	return f.esValidador, nil
}
func (f *fakeRepo) DepartamentosDeUsuario(context.Context, string, string) ([]string, error) {
	return f.deptsDeUsuario, nil
}
func (f *fakeRepo) ValidarDeptoDoc(context.Context, string, string, string, string, string) (int64, error) {
	return 1, nil
}
func (f *fakeRepo) DevolverDoc(context.Context, string, string, string) (int64, error) { return 1, nil }

// Marca «de Contabilidad». `contaMarcaDoc` guarda la última marca aplicada a un documento para
// poder afirmar CON QUÉ valor se llamó (que es la regla de los tres estados).
func (f *fakeRepo) MarcarDocumentoContabilidad(_ context.Context, _, _ string, valor *bool, motivo, _ string) (int64, error) {
	f.contaMarcaDoc = valor
	f.contaMotivoDoc = motivo
	if f.contaFilasCero {
		return 0, nil
	}
	return 1, nil
}
func (f *fakeRepo) MarcarProveedorContabilidad(context.Context, string, string, bool) (int64, error) {
	if f.contaFilasCero {
		return 0, nil
	}
	return 1, nil
}
func (f *fakeRepo) MarcarConceptoContabilidad(context.Context, string, string, bool) (int64, error) {
	if f.contaFilasCero {
		return 0, nil
	}
	return 1, nil
}
func (f *fakeRepo) MarcarClasificacionContabilidad(context.Context, string, string, bool) (int64, error) {
	if f.contaFilasCero {
		return 0, nil
	}
	return 1, nil
}
func (f *fakeRepo) MarcasContabilidad(context.Context, string) (MarcasContabilidad, error) {
	return MarcasContabilidad{}, nil
}

// EvaluarValidacion devuelve el motivo que se le ponga (por defecto "": no requiere validación).
func (f *fakeRepo) EvaluarValidacion(context.Context, string, string) (string, error) {
	return f.motivoValidacion, nil
}
func (f *fakeRepo) ParametrosValidacion(context.Context, string) ([]ParametroCxP, error) {
	return f.parametros, nil
}

// Carga de IBAN: el fake guarda lo que se le pidió actualizar, para poder afirmar QUÉ se guardó.
func (f *fakeRepo) ProveedoresPorIdentificacion(context.Context, string) (map[string]ProveedorIBAN, error) {
	return f.provsPorCedula, nil
}
func (f *fakeRepo) ActualizarIBANProveedor(_ context.Context, _, proveedorID, iban string) error {
	if f.ibanGuardado == nil {
		f.ibanGuardado = map[string]string{}
	}
	f.ibanGuardado[proveedorID] = iban
	return nil
}

func (f *fakeRepo) EfectoValidacion(context.Context, string) (EfectoValidacion, error) {
	return f.efecto, nil
}
func (f *fakeRepo) GuardarParametroValidacion(_ context.Context, _, clave, valor, _ string) (int64, error) {
	f.paramGuardado = clave + "=" + valor
	if f.paramFilasCero {
		return 0, nil
	}
	return 1, nil
}

// contaSellado registra si se congeló la marca heredada al aprobar (y con qué motivo).
func (f *fakeRepo) SellarContabilidad(_ context.Context, _, _, motivo string) error {
	f.contaSellado = true
	f.contaSelloMotivo = motivo
	return nil
}
func (f *fakeRepo) ListarValidadores(context.Context, string, string) ([]Validador, error) {
	return nil, nil
}
func (f *fakeRepo) AsignarValidador(context.Context, string, string, string, string) error {
	return nil
}
func (f *fakeRepo) QuitarValidador(context.Context, string, string, string) error { return nil }
func (f *fakeRepo) UsuariosEmpresa(context.Context, string) ([]UsuarioRef, error) {
	return nil, nil
}

// aprobadoresFake es a quién le llega el aviso del corte; `errAprobadores`, la falla al buscarlos.
func (f *fakeRepo) QuienesApruebanCortes(context.Context, string) ([]UsuarioRef, error) {
	return f.aprobadoresFake, f.errAprobadores
}
func (f *fakeRepo) CambiarEstadoMulti(_ context.Context, _ string, _ string, _ []string, a string) (int64, error) {
	f.capMultiA = a
	// `multiRechaza` simula la transición que no aplica (0 filas), que es como la base rechaza un
	// documento cuyo estado no está en la lista. Por defecto false: las pruebas que ya existían
	// siguen viendo el 1 de siempre.
	if f.multiRechaza {
		return 0, nil
	}
	return 1, nil
}
func (f *fakeRepo) AsignarTipo(context.Context, string, string, string) (int64, error) {
	return 0, nil
}
func (f *fakeRepo) GuardarGastoDefault(context.Context, string, string, string, string, string) error {
	return nil
}
func (f *fakeRepo) ResumenBandeja(_ context.Context, _ string, deptIDs []string) ([]FaseBandeja, error) {
	f.capResumenDepts = deptIDs
	f.capResumenSet = true
	return nil, nil
}
func (f *fakeRepo) ProgramarAprobados(context.Context, string, []string, string) (int64, error) {
	return 0, nil
}
func (f *fakeRepo) AsignarPrioridad(context.Context, string, string, string) (int64, error) {
	return 0, nil
}
func (f *fakeRepo) GuardarNotaRevision(context.Context, string, string, string) error { return nil }

// Guarda el teléfono que se escribió al momento del envío por WhatsApp.
func (f *fakeRepo) GuardarTelefonoProveedorDeDocumento(_ context.Context, _, _, telefono string) error {
	f.telefonoGuardado = telefono
	return nil
}

// Guarda el correo que se escribió en el «Para» al reenviar.
func (f *fakeRepo) GuardarEmailProveedorDeDocumento(_ context.Context, _, _, email string) error {
	f.emailGuardado = email
	return nil
}

// El medio de pago alterno (mig 0102). El fake GUARDA lo que recibe en vez de tragárselo: lo que
// hay que poder comprobar es que el medio y el motivo llegan al repositorio, y un stub que
// devuelve nil pasaría igual con el servicio sin escribir nada.
func (f *fakeRepo) GuardarMedioPago(_ context.Context, _, _ string, in MedioPagoInput, usuarioID string) (bool, error) {
	f.medioGuardado = &in
	f.medioGuardadoPor = usuarioID
	return f.medioEstabaEnLote, nil
}

func (f *fakeRepo) ValeDeCajaChicaExiste(_ context.Context, _, valeID string) (bool, error) {
	return f.valesQueExisten[valeID], nil
}
func (f *fakeRepo) RegistrarGastoProveedor(context.Context, string, string, string, string, string) error {
	return nil
}
func (f *fakeRepo) AprenderCondicionPago(context.Context, string, string, string, int) error {
	return nil
}
func (f *fakeRepo) GastosDeProveedor(context.Context, string, string) ([]GastoFrecuente, error) {
	return nil, nil
}
func (f *fakeRepo) RegistrarAprobacion(context.Context, string, string, string, string) error {
	return nil
}
func (f *fakeRepo) RolesAprobaciones(context.Context, string, string) ([]string, error) {
	return f.rolesAprobaciones, nil
}
func (f *fakeRepo) DocumentosParaPago(context.Context, string, string) ([]PagoRow, error) {
	return nil, nil
}
func (f *fakeRepo) DocumentosParaPagoPorIDs(context.Context, string, []string) ([]PagoRow, error) {
	return nil, nil
}
func (f *fakeRepo) DocumentoPorHuella(context.Context, string, string) (Documento, error) {
	return f.docPorHuella, f.errPorHuella
}
func (f *fakeRepo) NetoAPagar(context.Context, string, string) (string, error) {
	return f.netoAPagar, nil
}
func (f *fakeRepo) ClavesExistentes(context.Context, string, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (f *fakeRepo) ProveedorIDPorIdentificacion(context.Context, string, string) (string, bool, error) {
	return "", false, nil
}
func (f *fakeRepo) HistorialDocumento(context.Context, string, string) ([]EventoHistorial, error) {
	return nil, nil
}
func (f *fakeRepo) DashboardCxP(_ context.Context, _, periodo string, deptIDs []string) (DashboardCxP, error) {
	// Devuelve lo recibido para poder afirmar que el servicio propaga período y alcance.
	return DashboardCxP{Periodo: periodo, AlcanceLimitado: deptIDs != nil}, nil
}
func (f *fakeRepo) CrearLote(_ context.Context, _, _, modo string, _ []string, _ string) (LotePago, error) {
	// El modo viaja de vuelta para que el service pueda verificarse: es lo que decide cuántas
	// transferencias salen, así que un fake que lo tirara escondería que no llegó.
	return LotePago{ModoPago: modo}, nil
}

// --- Remesas (pagos agrupados por proveedor) ---

// remesaPorHuella y errRemesa controlan qué encuentra el fake; cerradas/gastoComun, qué devuelve
// al cerrarla. capRemesaCerrada deja ver si de verdad se intentó cerrar.
func (f *fakeRepo) RemesaPorHuella(context.Context, string, string) (Remesa, error) {
	if f.errRemesa != nil {
		return Remesa{}, f.errRemesa
	}
	return f.remesaPorHuella, nil
}

func (f *fakeRepo) CerrarRemesa(_ context.Context, _, remesaID string) (int, string, string, error) {
	f.capRemesaCerrada = remesaID
	return f.cerradas, f.conceptoComun, f.clasifComun, nil
}

func (f *fakeRepo) RemesasDeLote(context.Context, string, string) ([]Remesa, error) {
	return f.remesasDeLote, nil
}

func (f *fakeRepo) LotePorID(context.Context, string, string) (LotePago, error) {
	return f.lote, f.errLote
}

// --- Nomenclatura interna del pago ---

func (f *fakeRepo) CatalogoConCodigos(context.Context, string) ([]RubroConCodigo, error) {
	return f.rubros, nil
}

// capCodigo guarda lo que se intentó escribir: así se puede verificar que al service le llegó
// NORMALIZADO (en mayúsculas y sin espacios) y no tal como lo tecleó la persona.
func (f *fakeRepo) AsignarCodigoPago(_ context.Context, _, nivel, id, codigo string) error {
	f.capCodigo = codigo
	f.capCodigoNivel = nivel
	f.capCodigoID = id
	return f.errCodigo
}

func (f *fakeRepo) CodigoPagoDeDocumento(context.Context, string, string) (string, error) {
	return f.codigoPago, nil
}

func (f *fakeRepo) AvisoDeRemesa(context.Context, string, string) (AvisoDePago, error) {
	return f.aviso, f.errAviso
}

func (f *fakeRepo) AvisoDeFactura(context.Context, string, string) (AvisoDePago, error) {
	return f.aviso, f.errAviso
}

func (f *fakeRepo) ListarLotes(context.Context, string) ([]LotePago, error) {
	// `lotesFake` deja que una prueba devuelva el lote que el servicio busca DESPUÉS de moverlo
	// —`lotePorID` reusa este listado—, sin cambiarle el vacío a las que ya existen.
	return f.lotesFake, nil
}

// El corte del lote y el arqueo de excepción (mig 0104). Dobles inertes: lo que estas funciones
// hacen se prueba contra PostgreSQL de verdad —son consultas, y un doble solo repetiría lo que yo
// creo que hacen—; acá existen para que el fake siga cumpliendo la interfaz.
// Guarda la fecha de pago con que lo cerraron: parte de lo que hay que probar es justamente que
// el servicio mande HOY cuando no vino ninguna, y la que vino cuando sí (mig 0128).
func (f *fakeRepo) CerrarLote(_ context.Context, _, _, _, fechaPago string) (int64, error) {
	f.fechaPagoAlCerrar = fechaPago
	return 1, nil
}
func (f *fakeRepo) ReabrirLote(context.Context, string, string, string, string) (int64, error) {
	return 1, nil
}

// Trabajar el borrador (7-dic-2026). Dobles inertes salvo por lo que las pruebas necesitan mirar:
// cuántas facturas se mandaron a agregar y con qué fecha se reprogramó.
func (f *fakeRepo) AgregarAlLote(_ context.Context, _, _ string, ids []string) (int64, error) {
	f.agregadasAlLote = ids
	return int64(f.entranAlLote), nil
}

func (f *fakeRepo) QuitarDelLote(_ context.Context, _, _, documentoID string) (int64, error) {
	f.quitadaDelLote = documentoID
	if f.quitarNoMueveNada {
		return 0, nil
	}
	return 1, nil
}

func (f *fakeRepo) CambiarFechaDeCorte(_ context.Context, _, _, fecha string) (int64, error) {
	f.fechaDeCorteNueva = fecha
	return 1, nil
}

// Descartar el corte (mig 0129). `descartoLote` guarda el motivo para poder afirmar que llegó
// hasta la base: sin eso, una prueba de «se descartó» pasaría aunque el servicio no llamara nunca
// al repositorio.
func (f *fakeRepo) DescartarLote(_ context.Context, _, _, _, motivo string) (int64, error) {
	f.descartoLote = motivo
	if f.descarteNoMueveNada {
		return 0, nil
	}
	return 1, nil
}
func (f *fakeRepo) LoteEstaCerrado(context.Context, string, string) (bool, bool, error) {
	return true, false, nil
}
func (f *fakeRepo) LoteDeDocumentoEstaCerrado(context.Context, string, string) (bool, error) {
	return false, nil
}

// La aprobación del corte (mig 0123). Igual que las de arriba: lo que estas funciones hacen se
// prueba contra PostgreSQL de verdad, acá solo cumplen la interfaz. `EstadoDelLote` devuelve
// APROBADO porque es el estado que deja pasar la macro, que es lo que varias pruebas de este
// archivo ejercitan.
func (f *fakeRepo) EstadoDelLote(context.Context, string, string) (string, bool, error) {
	// `estadoLoteFake` deja que una prueba elija el estado sin cambiarle el valor por defecto a
	// las que ya existen: vacío sigue siendo APROBADO. Lo usa el descarte (mig 0129), que tiene
	// que ver los otros cuatro estados.
	if f.estadoLoteFake != "" {
		return f.estadoLoteFake, true, nil
	}
	return LoteAprobado, true, nil
}
func (f *fakeRepo) MandarAAprobar(context.Context, string, string, string) (int64, error) {
	return 1, nil
}
func (f *fakeRepo) AprobarLote(context.Context, string, string, string) (int64, error) { return 1, nil }
func (f *fakeRepo) DevolverLote(context.Context, string, string, string, string) (int64, error) {
	return 1, nil
}
func (f *fakeRepo) ExcluirDelLote(context.Context, string, string, string, string, string) (int64, error) {
	return 1, nil
}
func (f *fakeRepo) ExcluidasDelLote(context.Context, string, string) ([]FacturaExcluida, error) {
	return nil, nil
}

// El calendario de pagos (16-nov-2026). Lo que arma el calendario a partir de estas dos filas se
// prueba con un doble propio en `calendario_test.go`, donde SÍ importa lo que devuelven; acá
// vacías, solo para cumplir la interfaz.
func (f *fakeRepo) ProgramadoPorFecha(context.Context, string) ([]FilaProgramada, error) {
	return nil, nil
}
func (f *fakeRepo) VencidoPorEstado(context.Context, string) ([]FilaVencida, error) {
	return nil, nil
}
func (f *fakeRepo) FacturasSinRespaldo(context.Context, string, string, string) ([]FacturaSinRespaldo, error) {
	return nil, nil
}
func (f *fakeRepo) ContarAunNoVencidas(context.Context, string, string) (int, error) { return 0, nil }
func (f *fakeRepo) CandidatosPara(context.Context, string, string, int) ([]MovimientoCandidato, error) {
	return nil, nil
}
func (f *fakeRepo) DebitosSinFactura(context.Context, string, string, string) ([]DebitoSinFactura, int, error) {
	return nil, 0, nil
}
func (f *fakeRepo) DocumentosParaPagoPorLote(context.Context, string, string) ([]PagoRow, error) {
	return nil, nil
}
func (f *fakeRepo) Reintentar(context.Context, string, string) (int64, error) {
	return 0, nil
}

// Guarda el TIPO recibido: es lo que hay que poder comprobar, porque adjuntar la factura y
// adjuntar el comprobante son la misma llamada con un parámetro distinto, y confundirlos haría que
// un documento pise al otro.
func (f *fakeRepo) GuardarComprobante(_ context.Context, _, _, tipo, _, _ string, _ []byte, _ string) error {
	f.tipoGuardado = tipo
	return nil
}
func (f *fakeRepo) ObtenerComprobante(_ context.Context, _, _, tipo string) (Comprobante, error) {
	f.tipoPedido = tipo
	return Comprobante{}, nil
}

// La carpeta de comprobantes. Estos tres están acá SOLO para que el fake siga cumpliendo la
// interfaz: el criterio del cruce se prueba sin base (es una función pura, ver
// comprobante_carpeta_test.go) y las consultas se prueban contra PostgreSQL de verdad
// (comprobante_carpeta_pg_test.go). Un repositorio probado detrás de un fake no está probado:
// `MIN(uuid)` —que en PostgreSQL no existe— pasó catorce suites y reventó contra la base.
func (f *fakeRepo) DestinosPorHuella(context.Context, string, []string) (map[string]HuellaDestino, error) {
	return map[string]HuellaDestino{}, nil
}
func (f *fakeRepo) GuardarComprobantesCarpeta(context.Context, string, []ItemCarpeta, string) (ResultadoCarpeta, error) {
	return ResultadoCarpeta{}, nil
}
func (f *fakeRepo) PagosSinComprobante(context.Context, string, string, bool) ([]PagoConRecibo, error) {
	return nil, nil
}

// Detalle de factura y análisis de gasto. El fake solo satisface la interfaz: estos métodos son
// casi todos SQL de agregación, y un fake que devuelva lo que se le pida no probaría ni el
// GROUP BY ni la conversión de moneda ni el NULL del tipo de cambio, que es justo donde se rompen.
// Se prueban en `gasto_pg_test.go` contra Postgres de verdad.
// Liberar el candado del contado. El fake solo satisface la interfaz: lo que hay que probar acá
// es que el UPDATE lleve la condición adentro y que la huella quede escrita, y eso no se ve
// detrás de un doble. Se prueba en `liberar_pg_test.go` contra Postgres de verdad.
func (f *fakeRepo) LiberarParaPago(context.Context, string, string, []string, string, string) ([]FacturaLiberada, error) {
	return f.liberadas, nil
}

// Devuelve lo que el test siembre en `configuroProveedor`, y anota que se llamó: liberar no
// debería tocar la ficha cuando no se liberó nada.
func (f *fakeRepo) ConfigurarProveedorSinCandado(context.Context, string, string) (bool, error) {
	f.seConfiguroProveedor = true
	return f.configuroProveedor, nil
}
func (f *fakeRepo) FacturasDeContado(context.Context, string, string) ([]FacturaDeContado, error) {
	return nil, nil
}
func (f *fakeRepo) EstadoDeBloqueo(context.Context, string, []string) (map[string]bool, error) {
	if f.estadoBloqueo != nil {
		return f.estadoBloqueo, nil
	}
	return map[string]bool{}, nil
}

func (f *fakeRepo) DocumentoDeClave(context.Context, string, string) (DocumentoBreve, error) {
	return DocumentoBreve{}, ErrDocumentoNoEncontrado
}
func (f *fakeRepo) GuardarDetalle(context.Context, string, string, []LineaDetalle) error { return nil }
func (f *fakeRepo) LineasDeDocumento(context.Context, string, string) ([]LineaGuardada, error) {
	return nil, nil
}
func (f *fakeRepo) RecepcionesSinDetalle(context.Context, string, int) ([]RecepcionConXML, error) {
	return nil, nil
}
func (f *fakeRepo) ContarRecepcionesSinDetalle(context.Context, string) (int, error) { return 0, nil }
func (f *fakeRepo) ItemsDeGasto(context.Context, string, FiltrosGasto) ([]ItemGasto, string, int, error) {
	return nil, "0", 0, nil
}
func (f *fakeRepo) CoberturaDeGasto(context.Context, string, FiltrosGasto) (CoberturaGasto, error) {
	return CoberturaGasto{}, nil
}
func (f *fakeRepo) ComprasDeItem(context.Context, string, string, FiltrosGasto) ([]CompraDeItem, error) {
	return nil, nil
}

// Comprobante: envío y bitácora. Lo que el fake captura se usa en comprobante_envio_test.go —
// ahí está el detalle de por qué cada campo importa.
func (f *fakeRepo) ObtenerComprobanteEnvio(context.Context, string, string) (ComprobanteEnvio, error) {
	return f.compEnvio, f.errCompEnvio
}
func (f *fakeRepo) RegistrarEnvio(_ context.Context, _, _ string, reg RegistroEnvio) (bool, time.Time, error) {
	f.envios = append(f.envios, reg)
	return f.reenvio, time.Date(2026, 9, 17, 11, 4, 0, 0, time.UTC), f.errRegistrar
}
func (f *fakeRepo) ListarEnvios(context.Context, string, string) ([]EnvioComprobante, error) {
	return f.listaEnvios, nil
}

// ── Recepción de facturas por buzón de correo (migración 0081) ──────────────
//
// Stubs: los tests de la recepción prueban las funciones PURAS (cotejarReceptor,
// llaveIdempotencia, el token) porque ahí vive el juicio. Lo que toca la base se prueba de punta a
// punta contra Postgres, no contra este fake.
//
// CedulasDeEmpresa devuelve una lista vacía a propósito: es el caso «no se puede cotejar», y que
// sea el default del fake obliga a que cualquier prueba que dependa del cotejo lo declare.
func (f *fakeRepo) CedulasDeEmpresa(context.Context, string) ([]string, error) {
	return []string{}, nil
}
func (f *fakeRepo) CrearFuente(context.Context, string, FuenteInput, string, string) (FuenteRecepcion, error) {
	return FuenteRecepcion{}, nil
}
func (f *fakeRepo) ListarFuentes(context.Context, string) ([]FuenteRecepcion, error) {
	return []FuenteRecepcion{}, nil
}
func (f *fakeRepo) RotarTokenFuente(context.Context, string, string, string) error  { return nil }
func (f *fakeRepo) CambiarEstadoFuente(context.Context, string, string, bool) error { return nil }
func (f *fakeRepo) FuentePorTokenHash(context.Context, string) (TokenMaquina, error) {
	return TokenMaquina{}, ErrTokenRecepcionInvalido
}
func (f *fakeRepo) TocarFuente(context.Context, string) error { return nil }
func (f *fakeRepo) RecepcionPorLlave(context.Context, string, string) (Recepcion, error) {
	return Recepcion{}, ErrRecepcionNoEncontrada
}
func (f *fakeRepo) GuardarRecepcion(context.Context, string, RecepcionNueva) (string, error) {
	return "rec-1", nil
}
func (f *fakeRepo) ResolverRecepcion(context.Context, string, string, string, string, string) error {
	return nil
}
func (f *fakeRepo) ListarRecepciones(context.Context, string, FiltrosRecepcion) ([]Recepcion, error) {
	return []Recepcion{}, nil
}
func (f *fakeRepo) RecepcionPorID(context.Context, string, string) (Recepcion, error) {
	return Recepcion{}, ErrRecepcionNoEncontrada
}
func (f *fakeRepo) ArchivoDeRecepcion(context.Context, string, string, string) (ArchivoRecepcion, error) {
	return ArchivoRecepcion{}, ErrRecepcionNoEncontrada
}
func (f *fakeRepo) ResumenRecepcion(context.Context, string) (ResumenRecepcion, error) {
	return ResumenRecepcion{}, nil
}
func (f *fakeRepo) ClaveEnOtraEmpresa(context.Context, string, string) (bool, error) {
	return false, nil
}
func (f *fakeRepo) UsuarioTecnicoRecepcion(context.Context) (string, error) {
	return "00000000-0000-0000-0000-000000000001", nil
}

func (f *fakeRepo) XMLDeRecepcion(_ context.Context, _, _ string) ([]byte, error) {
	return f.xmlRecepcion, nil
}

// ── Responsabilidades mensuales (migración 0082) ────────────────────────────────────────────────

func (f *fakeRepo) ListarResponsabilidades(_ context.Context, _ string, filtros FiltrosResponsabilidad) ([]Responsabilidad, error) {
	f.capFiltrosResp = filtros
	f.capFiltrosRespSet = true
	return f.respLista, nil
}

func (f *fakeRepo) ResponsabilidadPorID(_ context.Context, _, id string) (Responsabilidad, error) {
	for _, r := range f.respLista {
		if r.ID == id {
			return r, nil
		}
	}
	return Responsabilidad{}, ErrResponsabilidadNoEncontrada
}

func (f *fakeRepo) ResponsabilidadesActivas(_ context.Context, _ string) ([]Responsabilidad, error) {
	return f.respActivas, nil
}

func (f *fakeRepo) CrearResponsabilidad(_ context.Context, _ string, in ResponsabilidadInput, _ string) (Responsabilidad, error) {
	f.respCreada = &in
	return Responsabilidad{ID: "resp-1", Nombre: in.Nombre}, nil
}

func (f *fakeRepo) ActualizarResponsabilidad(_ context.Context, _, id string, in ResponsabilidadInput) (Responsabilidad, error) {
	f.respCreada = &in
	return Responsabilidad{ID: id, Nombre: in.Nombre}, nil
}

func (f *fakeRepo) CambiarEstadoResponsabilidad(_ context.Context, _, _, estado, motivo string) error {
	f.respEstado, f.respMotivo = estado, motivo
	return nil
}

func (f *fakeRepo) AbrirMes(_ context.Context, _ string, filas []PeriodoNuevo) (int, error) {
	f.capAbrirMes = filas
	f.capAbrirMesSet = true
	if f.abrirMesCreadas >= 0 {
		return f.abrirMesCreadas, nil
	}
	return len(filas), nil
}

func (f *fakeRepo) ListarPeriodos(_ context.Context, _ string, filtros FiltrosPeriodo) ([]PeriodoResponsabilidad, error) {
	f.capFiltrosPeriodo = filtros
	f.capFiltrosPeriodoSet = true
	return f.periodos, nil
}

func (f *fakeRepo) CerrarPeriodo(_ context.Context, _, _ string, c CierrePeriodo, _ string) error {
	f.capCierre = &c
	return nil
}

func (f *fakeRepo) ReabrirPeriodo(_ context.Context, _, _, motivo, usuarioID string) error {
	f.respMotivo = motivo
	f.respReabiertoPor = usuarioID
	return nil
}

func (f *fakeRepo) BitacoraDelPeriodo(_ context.Context, _, _ string, a Alcance) ([]LineaDeBitacora, error) {
	f.capAlcanceBitacora = &a
	return f.bitacora, nil
}

// El calendario de días hábiles. El fake nace SIN feriados y sin años cargados, que es el peor
// caso a propósito: así ninguna prueba vieja empieza a correr fechas sin haberlo pedido.
func (f *fakeRepo) ListarFeriados(_ context.Context, _, _, _ string) ([]Feriado, error) {
	return f.feriados, nil
}

func (f *fakeRepo) AniosConFeriados(_ context.Context, _ string) ([]int, error) {
	return f.aniosFeriados, nil
}

func (f *fakeRepo) CrearFeriado(_ context.Context, _ string, in FeriadoInput, _ string) (string, error) {
	f.capFeriado = &in
	if f.errCrearFeriado != nil {
		return "", f.errCrearFeriado
	}
	return "feriado-1", nil
}

func (f *fakeRepo) EliminarFeriado(_ context.Context, _, id string) error {
	f.capFeriadoBorrado = id
	return f.errBorrarFeriado
}

// La apertura automática del mes (migración 0145).
func (f *fakeRepo) AnotarAperturaDelMes(_ context.Context, _, periodo string, cuantas int) error {
	f.capAperturaPeriodo = periodo
	f.capAperturaCuantas = cuantas
	return nil
}

func (f *fakeRepo) AperturasAutomaticas(_ context.Context, _ string, _ int) ([]AperturaDelMes, error) {
	return f.aperturas, nil
}

func (f *fakeRepo) EmpresasConApertura(_ context.Context) ([]string, error) {
	return f.empresasApertura, nil
}

// Los recordatorios (migración 0144).
func (f *fakeRepo) PendientesParaRecordar(_ context.Context, _ string, _, _ time.Time) ([]PendienteParaAvisar, error) {
	return f.pendientesRecordar, nil
}

func (f *fakeRepo) ReservarRecordatorio(_ context.Context, _, clase, usuarioID string, dia time.Time, _ int) (string, error) {
	if f.errReservar != nil {
		return "", f.errReservar
	}
	if f.reservados == nil {
		f.reservados = map[string]bool{}
	}
	k := clase + "|" + usuarioID + "|" + dia.Format("2006-01-02")
	if f.reservados[k] {
		return "", ErrRecordatorioYaEnviado
	}
	f.reservados[k] = true
	return "rec-" + k, nil
}

func (f *fakeRepo) AnotarFalloRecordatorio(_ context.Context, id, motivo string) error {
	if f.fallosAnotados == nil {
		f.fallosAnotados = map[string]string{}
	}
	f.fallosAnotados[id] = motivo
	return nil
}

func (f *fakeRepo) RecordatoriosEnviados(_ context.Context, _ string, _ int) ([]RecordatorioEnviado, error) {
	return f.recordatoriosHist, nil
}

func (f *fakeRepo) EmpresasConRecordatorios(_ context.Context) ([]string, error) {
	return f.empresasRecordatorios, nil
}

func (f *fakeRepo) IDsConFilaEnElMes(_ context.Context, _, _ string) (map[string]bool, error) {
	if f.conFilaEnElMes == nil {
		return map[string]bool{}, nil
	}
	return f.conFilaEnElMes, nil
}

func (f *fakeRepo) UltimaFechaBanco(_ context.Context, _ string) (string, error) {
	return f.bancoHasta, nil
}

func (f *fakeRepo) PartidasDelRol(_ context.Context, _, _ string) ([]string, error) {
	return f.partidasDelRol, nil
}

// (El verificador de permisos de prueba es `permisosFalsos`, que ya vive en masivo_test.go.)

func TestCrearProveedor(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo, nil, zap.NewNop()) // audit nil => auditar() no-op

	p, err := svc.Crear(context.Background(), "emp", ProveedorInput{Nombre: "ACME S.A.", RetencionRentaPct: dec("2")}, "u1")
	if err != nil {
		t.Fatalf("Crear: %v", err)
	}
	if p.ID != "prov-1" || p.Nombre != "ACME S.A." {
		t.Fatalf("proveedor = %+v", p)
	}
	if repo.creado == nil || repo.creado.Nombre != "ACME S.A." || !repo.creado.RetencionRentaPct.Equal(dec("2")) {
		t.Errorf("el input no llegó al repo: %+v", repo.creado)
	}
}

func TestValidarDeptoGuards(t *testing.T) {
	ctx := context.Background()
	// No está REVISADO → transición inválida.
	svc := NewService(&fakeRepo{doc: Documento{ID: "d1", Estado: EstRecibido}}, nil, zap.NewNop())
	if _, err := svc.ValidarDepto(ctx, "emp", "d1", "u1", "remision.pdf", ""); err != ErrTransicionInvalida {
		t.Errorf("estado != REVISADO => %v, quiere ErrTransicionInvalida", err)
	}
	// REVISADO pero sin departamento → ErrDeptoRequerido.
	svc = NewService(&fakeRepo{doc: Documento{ID: "d1", Estado: EstRevisado}}, nil, zap.NewNop())
	if _, err := svc.ValidarDepto(ctx, "emp", "d1", "u1", "remision.pdf", ""); err != ErrDeptoRequerido {
		t.Errorf("sin depto => %v, quiere ErrDeptoRequerido", err)
	}
	// Con depto pero sin respaldo → ErrRespaldoRequerido.
	svc = NewService(&fakeRepo{doc: Documento{ID: "d1", Estado: EstRevisado, DepartamentoID: "dep1"}}, nil, zap.NewNop())
	if _, err := svc.ValidarDepto(ctx, "emp", "d1", "u1", "  ", ""); err != ErrRespaldoRequerido {
		t.Errorf("sin respaldo => %v, quiere ErrRespaldoRequerido", err)
	}
	// Con depto y respaldo pero el usuario NO es validador → ErrNoEsValidador.
	svc = NewService(&fakeRepo{doc: Documento{ID: "d1", Estado: EstRevisado, DepartamentoID: "dep1"}, esValidador: false}, nil, zap.NewNop())
	if _, err := svc.ValidarDepto(ctx, "emp", "d1", "u1", "remision.pdf", ""); err != ErrNoEsValidador {
		t.Errorf("no validador => %v, quiere ErrNoEsValidador", err)
	}
	// Todo en orden → sin error (fake ValidarDeptoDoc devuelve 1).
	svc = NewService(&fakeRepo{doc: Documento{ID: "d1", Estado: EstRevisado, DepartamentoID: "dep1"}, esValidador: true}, nil, zap.NewNop())
	if _, err := svc.ValidarDepto(ctx, "emp", "d1", "u1", "remision.pdf", "ok"); err != nil {
		t.Errorf("validación válida => error inesperado %v", err)
	}
}

// fakePerms simula el checker RBAC: solo responde al permiso cxp.ver_todo.
type fakePerms struct{ verTodo bool }

func (p fakePerms) Tiene(_ context.Context, _, _, permiso string) (bool, error) {
	if permiso == permisoVerTodo {
		return p.verTodo, nil
	}
	return false, nil
}

// El validador de área (sin cxp.ver_todo) solo ve las facturas de su(s) departamento(s);
// quien tiene cxp.ver_todo (o sin checker) ve todo (filtro nil).
func TestScopingPorAreaEnBandejaYListado(t *testing.T) {
	ctx := context.Background()

	// (1) Con cxp.ver_todo => sin filtro (nil) tanto en bandeja como en listado.
	repo := &fakeRepo{deptsDeUsuario: []string{"depA"}}
	svc := NewService(repo, nil, zap.NewNop())
	svc.SetPermisos(fakePerms{verTodo: true})
	if _, err := svc.Bandeja(ctx, "emp", "SUPERVISOR_FINANCIERO", "u1"); err != nil {
		t.Fatalf("Bandeja ver_todo: %v", err)
	}
	if !repo.capResumenSet || repo.capResumenDepts != nil {
		t.Errorf("ver_todo: resumen debe recibir deptIDs nil, recibió %#v", repo.capResumenDepts)
	}
	if _, err := svc.ListarDocumentos(ctx, "emp", "SUPERVISOR_FINANCIERO", "u1", FiltrosDocumentos{}); err != nil {
		t.Fatalf("Listar ver_todo: %v", err)
	}
	if !repo.capListSet || repo.capListDepts != nil {
		t.Errorf("ver_todo: listado debe recibir deptIDs nil, recibió %#v", repo.capListDepts)
	}

	// (2) Sin cxp.ver_todo (validador de área) => filtra a sus departamentos.
	repo2 := &fakeRepo{deptsDeUsuario: []string{"depA", "depB"}}
	svc2 := NewService(repo2, nil, zap.NewNop())
	svc2.SetPermisos(fakePerms{verTodo: false})
	if _, err := svc2.Bandeja(ctx, "emp", "CUSTOM_VALIDADOR", "u1"); err != nil {
		t.Fatalf("Bandeja validador: %v", err)
	}
	if len(repo2.capResumenDepts) != 2 || repo2.capResumenDepts[0] != "depA" {
		t.Errorf("validador: resumen debe filtrar a [depA depB], recibió %#v", repo2.capResumenDepts)
	}

	// (3) Validador SIN áreas asignadas => filtro no-nil pero vacío (no ve nada; ≠ ver todo).
	repo3 := &fakeRepo{deptsDeUsuario: []string{}}
	svc3 := NewService(repo3, nil, zap.NewNop())
	svc3.SetPermisos(fakePerms{verTodo: false})
	if _, err := svc3.ListarDocumentos(ctx, "emp", "CUSTOM_VALIDADOR", "u1", FiltrosDocumentos{}); err != nil {
		t.Fatalf("Listar validador sin áreas: %v", err)
	}
	if repo3.capListDepts == nil || len(repo3.capListDepts) != 0 {
		t.Errorf("validador sin áreas: filtro debe ser no-nil y vacío, recibió %#v", repo3.capListDepts)
	}
}

func TestAplicarAnticipoGuards(t *testing.T) {
	ctx := context.Background()
	base := func() *fakeRepo {
		return &fakeRepo{
			saldoAnticipo: dec("500000"),
			docs: map[string]Documento{
				"fact": {ID: "fact", Tipo: TipoCxP, Estado: EstRevisado, ProveedorID: "prov-1", Moneda: "CRC", TotalCRC: "1200000.00", NetoCRC: "1200000.00"},
				"ant":  {ID: "ant", Tipo: TipoAnticipo, Estado: EstPagado, ProveedorID: "prov-1", Moneda: "CRC", TotalCRC: "500000.00", NetoCRC: "500000.00"},
			},
		}
	}
	// Feliz: aplica ₡400.000 (≤ saldo y ≤ neto) → llama al repo.
	repo := base()
	svc := NewService(repo, nil, zap.NewNop())
	if _, err := svc.AplicarAnticipo(ctx, "emp", "fact", "ant", "400000", "u1"); err != nil {
		t.Fatalf("aplicación válida => %v", err)
	}
	if !repo.aplicarLlamado {
		t.Error("no se llamó al repo en la aplicación válida")
	}
	// El documento destino no es factura sino un anticipo → ErrFacturaNoNeteable.
	repo = base()
	repo.docs["fact"] = Documento{ID: "fact", Tipo: TipoAnticipo, Estado: EstRecibido, ProveedorID: "prov-1", Moneda: "CRC", NetoCRC: "1000.00"}
	if _, err := NewService(repo, nil, zap.NewNop()).AplicarAnticipo(ctx, "emp", "fact", "ant", "1000", "u1"); err != ErrFacturaNoNeteable {
		t.Errorf("factura=anticipo => %v, quiere ErrFacturaNoNeteable", err)
	}
	// El "anticipo" no es de tipo ANTICIPO → ErrNoEsAnticipo.
	repo = base()
	repo.docs["ant"] = Documento{ID: "ant", Tipo: TipoCxP, Estado: EstPagado, ProveedorID: "prov-1", Moneda: "CRC"}
	if _, err := NewService(repo, nil, zap.NewNop()).AplicarAnticipo(ctx, "emp", "fact", "ant", "1000", "u1"); err != ErrNoEsAnticipo {
		t.Errorf("no es anticipo => %v, quiere ErrNoEsAnticipo", err)
	}
	// Proveedor distinto → ErrProveedorDistinto.
	repo = base()
	repo.docs["ant"] = Documento{ID: "ant", Tipo: TipoAnticipo, Estado: EstPagado, ProveedorID: "prov-2", Moneda: "CRC", NetoCRC: "500000.00"}
	if _, err := NewService(repo, nil, zap.NewNop()).AplicarAnticipo(ctx, "emp", "fact", "ant", "1000", "u1"); err != ErrProveedorDistinto {
		t.Errorf("proveedor distinto => %v, quiere ErrProveedorDistinto", err)
	}
	// Moneda USD → ErrMonedaNoNeteable.
	repo = base()
	repo.docs["fact"] = Documento{ID: "fact", Tipo: TipoCxP, Estado: EstRevisado, ProveedorID: "prov-1", Moneda: "USD", NetoCRC: "1200000.00"}
	if _, err := NewService(repo, nil, zap.NewNop()).AplicarAnticipo(ctx, "emp", "fact", "ant", "1000", "u1"); err != ErrMonedaNoNeteable {
		t.Errorf("moneda USD => %v, quiere ErrMonedaNoNeteable", err)
	}
	// Monto mayor al saldo del anticipo → ErrMontoAplicacionInvalido.
	repo = base()
	if _, err := NewService(repo, nil, zap.NewNop()).AplicarAnticipo(ctx, "emp", "fact", "ant", "600000", "u1"); err != ErrMontoAplicacionInvalido {
		t.Errorf("monto>saldo => %v, quiere ErrMontoAplicacionInvalido", err)
	}
}

// Aplicar varios anticipos a la vez: la suma no puede exceder el neto de la factura, ni
// repetirse el mismo anticipo en el lote.
func TestAplicarAnticiposLoteGuards(t *testing.T) {
	ctx := context.Background()
	base := func() *fakeRepo {
		return &fakeRepo{
			saldoAnticipo: dec("500000"),
			docs: map[string]Documento{
				"fact": {ID: "fact", Tipo: TipoCxP, Estado: EstRevisado, ProveedorID: "p1", Moneda: "CRC", TotalCRC: "600000.00", NetoCRC: "600000.00"},
				"a1":   {ID: "a1", Tipo: TipoAnticipo, Estado: EstPagado, ProveedorID: "p1", Moneda: "CRC", TotalCRC: "500000.00", NetoCRC: "500000.00"},
				"a2":   {ID: "a2", Tipo: TipoAnticipo, Estado: EstPagado, ProveedorID: "p1", Moneda: "CRC", TotalCRC: "500000.00", NetoCRC: "500000.00"},
			},
		}
	}
	// Dos anticipos que suman 550.000 ≤ neto 600.000 → OK, un solo lote.
	repo := base()
	svc := NewService(repo, nil, zap.NewNop())
	if _, err := svc.AplicarAnticiposLote(ctx, "emp", "fact",
		[]AplicacionInput{{AnticipoID: "a1", Monto: dec("300000")}, {AnticipoID: "a2", Monto: dec("250000")}}, "u1"); err != nil {
		t.Fatalf("lote válido => %v", err)
	}
	if repo.loteAplicado != 2 {
		t.Errorf("se esperaban 2 líneas aplicadas, hubo %d", repo.loteAplicado)
	}
	// La suma (700.000) excede el neto (600.000) → rechazo, sin aplicar nada.
	repo = base()
	if _, err := NewService(repo, nil, zap.NewNop()).AplicarAnticiposLote(ctx, "emp", "fact",
		[]AplicacionInput{{AnticipoID: "a1", Monto: dec("400000")}, {AnticipoID: "a2", Monto: dec("300000")}}, "u1"); err != ErrMontoAplicacionInvalido {
		t.Errorf("suma > neto => %v, quiere ErrMontoAplicacionInvalido", err)
	}
	if repo.loteAplicado != 0 {
		t.Error("no debió aplicarse ninguna línea si el lote es inválido")
	}
	// El mismo anticipo repetido en el lote → rechazo.
	repo = base()
	if _, err := NewService(repo, nil, zap.NewNop()).AplicarAnticiposLote(ctx, "emp", "fact",
		[]AplicacionInput{{AnticipoID: "a1", Monto: dec("100000")}, {AnticipoID: "a1", Monto: dec("100000")}}, "u1"); err != ErrMontoAplicacionInvalido {
		t.Errorf("anticipo repetido => %v, quiere ErrMontoAplicacionInvalido", err)
	}
	// Lote vacío → rechazo.
	if _, err := NewService(base(), nil, zap.NewNop()).AplicarAnticiposLote(ctx, "emp", "fact", nil, "u1"); err != ErrMontoAplicacionInvalido {
		t.Errorf("lote vacío => %v, quiere ErrMontoAplicacionInvalido", err)
	}
}

// Vía expresa: los documentos internos de Contabilidad (ANTICIPO, REINTEGRO de caja chica,
// INTERNO) aprueban directo desde RECIBIDO/REVISADO/VALIDADO_DEPTO — sin exigir validación de
// área — con la matriz de firmas; una factura normal sigue exigiendo VALIDADO_DEPTO.
func TestAprobarViaExpresa(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepo{
		docs: map[string]Documento{
			"ant": {ID: "ant", Tipo: TipoAnticipo, Estado: EstRecibido, TotalCRC: "500000.00", NetoCRC: "500000.00"},
			// El caso real del atasco: la reposición de caja chica trabada en «Por validar (área)».
			"rei": {ID: "rei", Tipo: TipoReintegro, Estado: EstRevisado, TotalCRC: "150000.00", NetoCRC: "150000.00"},
			"int": {ID: "int", Tipo: TipoInterno, Estado: EstRecibido, TotalCRC: "250000.00", NetoCRC: "250000.00"},
			"fac": {ID: "fac", Tipo: TipoCxP, Estado: EstRevisado, TotalCRC: "500000.00", NetoCRC: "500000.00"},
		},
		rolesAprobaciones: []string{"DIRECTOR_FINANCIERO"}, // ≤₡1M ⇒ 1 firma completa la matriz
	}
	svc := NewService(repo, nil, zap.NewNop())
	for _, id := range []string{"ant", "rei", "int"} {
		repo.capMultiA = ""
		if _, err := svc.Aprobar(ctx, "emp", id, "u1", "DIRECTOR_FINANCIERO"); err != nil {
			t.Fatalf("%s debería aprobar directo (vía expresa): %v", id, err)
		}
		if repo.capMultiA != EstAprobado {
			t.Errorf("%s: debió transicionar a APROBADO vía CambiarEstadoMulti, fue %q", id, repo.capMultiA)
		}
	}
	if _, err := svc.Aprobar(ctx, "emp", "fac", "u1", "DIRECTOR_FINANCIERO"); err != ErrTransicionInvalida {
		t.Errorf("factura normal en REVISADO => %v, quiere ErrTransicionInvalida (sigue exigiendo validación de área)", err)
	}
}

// La solicitud de anticipo exige motivo/respaldo (sustituye a la validación de área que no recorre).
func TestCrearAnticipoExigeMotivo(t *testing.T) {
	svc := NewService(&fakeRepo{}, nil, zap.NewNop())
	_, err := svc.CrearDocumento(context.Background(), "emp",
		DocumentoInput{ProveedorID: "p1", Tipo: TipoAnticipo, Moneda: "CRC", Total: dec("100000")}, "u1")
	if err != ErrMotivoAnticipoRequerido {
		t.Errorf("anticipo sin motivo => %v, quiere ErrMotivoAnticipoRequerido", err)
	}
}

// Guardas de la maqueta de caja chica: límite por vale, fondo suficiente, detalle y gasto.
func TestCrearValeGuards(t *testing.T) {
	ctx := context.Background()
	fondoOK := FondoCajaChica{ID: "f1", Nombre: "Sede Central", Activo: true, CustodioID: "u1",
		MontoAsignado: "200000.00", LimiteVale: "40000.00", Disponible: "50000.00"}
	valeOK := ValeInput{Detalle: "taxi trámite", MontoCRC: dec("15000"), ConceptoID: "c1", ClasificacionID: "cl1", Comprobante: "RECIBO"}

	// Feliz: dentro del límite y del disponible.
	repo := &fakeRepo{fondo: fondoOK}
	if _, err := NewService(repo, nil, zap.NewNop()).CrearVale(ctx, "emp", "f1", valeOK, "ROL", "u1"); err != nil {
		t.Fatalf("vale válido => %v", err)
	}
	if !repo.valeCreado {
		t.Error("no llegó al repo el vale válido")
	}
	// Sobre el límite por vale → bloqueado (va por CxP normal).
	v := valeOK
	v.MontoCRC = dec("45000")
	if _, err := NewService(&fakeRepo{fondo: fondoOK}, nil, zap.NewNop()).CrearVale(ctx, "emp", "f1", v, "ROL", "u1"); err != ErrValeSobreLimite {
		t.Errorf("vale > límite => %v, quiere ErrValeSobreLimite", err)
	}
	// El fondo no alcanza (disponible 50.000, vale 60.000; sin límite para aislar la guarda).
	fSinLimite := fondoOK
	fSinLimite.LimiteVale = "0.00"
	v.MontoCRC = dec("60000")
	if _, err := NewService(&fakeRepo{fondo: fSinLimite}, nil, zap.NewNop()).CrearVale(ctx, "emp", "f1", v, "ROL", "u1"); err != ErrFondoInsuficiente {
		t.Errorf("vale > disponible => %v, quiere ErrFondoInsuficiente", err)
	}
	// Sin detalle / sin gasto.
	v = valeOK
	v.Detalle = "  "
	if _, err := NewService(&fakeRepo{fondo: fondoOK}, nil, zap.NewNop()).CrearVale(ctx, "emp", "f1", v, "ROL", "u1"); err != ErrValeDetalleRequerido {
		t.Errorf("sin detalle => %v, quiere ErrValeDetalleRequerido", err)
	}
	v = valeOK
	v.ClasificacionID = ""
	if _, err := NewService(&fakeRepo{fondo: fondoOK}, nil, zap.NewNop()).CrearVale(ctx, "emp", "f1", v, "ROL", "u1"); err != ErrValeGastoRequerido {
		t.Errorf("sin gasto => %v, quiere ErrValeGastoRequerido", err)
	}
	// Fondo desactivado.
	fInactivo := fondoOK
	fInactivo.Activo = false
	if _, err := NewService(&fakeRepo{fondo: fInactivo}, nil, zap.NewNop()).CrearVale(ctx, "emp", "f1", valeOK, "ROL", "u1"); err != ErrFondoInactivo {
		t.Errorf("fondo inactivo => %v, quiere ErrFondoInactivo", err)
	}
}

// La reposición exige proveedor interno (custodio) y vales pendientes.
func TestGenerarReposicionGuards(t *testing.T) {
	ctx := context.Background()
	base := FondoCajaChica{ID: "f1", Nombre: "Sede Central", Activo: true, CustodioID: "u1",
		MontoAsignado: "200000.00", Disponible: "50000.00"}

	// Sin proveedor interno → 422 con mensaje claro.
	if _, err := NewService(&fakeRepo{fondo: base}, nil, zap.NewNop()).GenerarReposicion(ctx, "emp", "f1", "ROL", "u1"); err != ErrFondoSinProveedor {
		t.Errorf("sin proveedor => %v, quiere ErrFondoSinProveedor", err)
	}
	// Con proveedor pero sin vales pendientes.
	conProv := base
	conProv.ProveedorID = "prov-1"
	if _, err := NewService(&fakeRepo{fondo: conProv}, nil, zap.NewNop()).GenerarReposicion(ctx, "emp", "f1", "ROL", "u1"); err != ErrSinValesPendientes {
		t.Errorf("sin vales => %v, quiere ErrSinValesPendientes", err)
	}
	// Feliz: 2 vales por ₡60.000 → crea el documento de reposición sin error.
	repo := &fakeRepo{fondo: conProv, valesElegibles: []string{"v1", "v2"}, valesTotal: dec("60000")}
	if _, err := NewService(repo, nil, zap.NewNop()).GenerarReposicion(ctx, "emp", "f1", "ROL", "u1"); err != nil {
		t.Fatalf("reposición válida => %v", err)
	}
}

func TestAprobarSegregacion(t *testing.T) {
	ctx := context.Background()
	// Aprobar antes de validar el área → transición inválida.
	svc := NewService(&fakeRepo{doc: Documento{ID: "d1", Estado: EstRevisado, TotalCRC: "100"}}, nil, zap.NewNop())
	if _, err := svc.Aprobar(ctx, "emp", "d1", "u1", "DIRECTOR_FINANCIERO"); err != ErrTransicionInvalida {
		t.Errorf("aprobar sin validar => %v, quiere ErrTransicionInvalida", err)
	}
	// Quien validó no puede aprobar la misma factura (segregación de funciones).
	svc = NewService(&fakeRepo{doc: Documento{ID: "d1", Estado: EstValidadoDepto, ValidadoDeptoPor: "u1", TotalCRC: "100"}}, nil, zap.NewNop())
	if _, err := svc.Aprobar(ctx, "emp", "d1", "u1", "DIRECTOR_FINANCIERO"); err != ErrValidadorNoAprueba {
		t.Errorf("validador aprueba => %v, quiere ErrValidadorNoAprueba", err)
	}
}

func TestProveedorRequestAInput(t *testing.T) {
	// porcentaje válido
	in, err := proveedorRequest{Nombre: "X", RetencionRentaPct: "2.5"}.aInput()
	if err != nil || !in.RetencionRentaPct.Equal(dec("2.5")) {
		t.Errorf("2.5 => %s, err=%v", in.RetencionRentaPct, err)
	}
	// vacío => 0
	in, err = proveedorRequest{Nombre: "X"}.aInput()
	if err != nil || !in.RetencionRentaPct.IsZero() {
		t.Errorf("vacío => %s, err=%v", in.RetencionRentaPct, err)
	}
	// inválido => error
	if _, err := (proveedorRequest{Nombre: "X", RetencionRentaPct: "abc"}).aInput(); err == nil {
		t.Error("retención inválida debería dar error")
	}
}

func (f *fakeRepo) AbrirRemesa(context.Context, string, string) (int, error) { return 0, nil }

// El pago parcial (mig 0105). Dobles inertes: las tres invariantes se verifican dentro de una
// transacción con el movimiento bloqueado, y eso solo se puede probar contra PostgreSQL de verdad.
func (f *fakeRepo) RegistrarPagoParcial(context.Context, string, string, string, decimal.Decimal, string, string, string) (string, error) {
	return "", nil
}
func (f *fakeRepo) SaldoDeFactura(context.Context, string, string) (SaldoDeFactura, error) {
	return SaldoDeFactura{Saldo: "0", Pagado: "0", Neto: "0"}, nil
}
func (f *fakeRepo) MandarACobrarElSaldo(context.Context, string, string) (int64, error) {
	return 0, nil
}

// La nota de crédito (mig 0106). Dobles inertes: las dos sumas se verifican dentro de una
// transacción con la nota bloqueada, y eso solo se prueba contra PostgreSQL de verdad.
func (f *fakeRepo) AplicarNotaCredito(context.Context, string, string, string, decimal.Decimal, string) (string, error) {
	return "", nil
}
func (f *fakeRepo) NotasDeCreditoDisponibles(context.Context, string, string) ([]NotaCreditoSaldo, error) {
	return nil, nil
}
func (f *fakeRepo) NotasAplicadasAFactura(context.Context, string, string) ([]AplicacionNotaCredito, error) {
	return nil, nil
}
func (f *fakeRepo) ReversarNotaCredito(context.Context, string, string, string) (int64, error) {
	return 1, nil
}

// Marcado masivo del convenio (21-oct-2026). Dobles inertes: son consultas y se prueban contra
// PostgreSQL de verdad.
func (f *fakeRepo) CandidatosConvenio(context.Context, string, bool) ([]CandidatoConvenio, error) {
	return nil, nil
}

// ── El aviso de pago (mig 0117) ────────────────────────────────────────────────────────────
//
// `textoAvisoGuardado` deja ver con QUÉ se llamó al repositorio: lo que importa de guardar el
// texto es que no pise con NULL el campo que el pedido no traía.

func (f *fakeRepo) EncabezadoDelAviso(context.Context, string, string) (string, string, error) {
	return f.empresaDelAviso, f.usuarioDelAviso, f.errEncabezadoAviso
}
func (f *fakeRepo) DatosDeAvisoDelLote(context.Context, string, string) (map[string]DatosDelAviso, error) {
	return f.datosAviso, nil
}
func (f *fakeRepo) TextosDeAvisoDelLote(context.Context, string, string) (map[string]TextoAviso, error) {
	return f.textosAviso, nil
}
func (f *fakeRepo) GuardarTextoDeAviso(_ context.Context, _, _, proveedorID string, t TextoAviso, _ string) (bool, error) {
	f.textoAvisoGuardado = &t
	f.proveedorDelTexto = proveedorID
	return f.avisoProveedorEnCorte, nil
}

func (f *fakeRepo) MarcarConvenioMasivo(_ context.Context, _ string, ids []string, convenio string, pasarACredito bool) (ResultadoConvenioMasivo, error) {
	f.convenioPasarACredito = pasarACredito
	f.convenioRecibido = convenio
	f.convenioIDs = ids
	return f.resultadoConvenio, nil
}
func (f *fakeRepo) BloqueadasDeProveedores(context.Context, string, []string) (int, string, error) {
	return 0, "0", nil
}
func (f *fakeRepo) LiberarDeProveedores(context.Context, string, []string, string, string) (int64, error) {
	return 0, nil
}

// ── Facturas repetidas (mig 0140) ─────────────────────────────────────────────────────────────
// El fake guarda lo que le pidieron para que las pruebas de los guardarraíles puedan comprobar
// que la anulación NO llegó a pasar cuando el guardarraíl la frenó.

func (f *fakeRepo) Repetidos(context.Context, string) ([]GrupoRepetido, error) {
	return f.repetidos, nil
}

func (f *fakeRepo) DocumentosDelGrupo(context.Context, string, string, string, string, string) ([]string, error) {
	return f.idsDelGrupo, f.errDelGrupo
}

func (f *fakeRepo) MarcarRepetidoRevisado(_ context.Context, _, _, _, _, _ string, documentos int, nota, _ string) error {
	f.revisadoDocumentos = documentos
	f.revisadoNota = nota
	f.revisadoLlamado = true
	return nil
}
