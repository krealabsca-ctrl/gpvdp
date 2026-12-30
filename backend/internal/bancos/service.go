package bancos

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/shared"
)

// EstadoDuplicado clasifica cada línea del preview (RN-07/08).
type EstadoDuplicado string

const (
	DupNuevo    EstadoDuplicado = "NUEVO"
	DupReal     EstadoDuplicado = "DUPLICADO_REAL" // duplicada dentro del mismo archivo (BAC)
	DupReimport EstadoDuplicado = "REIMPORTACION"  // ya existe en la BD (idempotencia)
)

// Cuenta es la vista mínima de cuenta_bancaria que necesita el importador.
type Cuenta struct {
	ID      string
	BancoID string
	IBAN    string
	Moneda  string
	Alias   string
}

// CuentaListItem es una cuenta para el selector del importador / catálogo.
type CuentaListItem struct {
	ID     string `json:"id"`
	Alias  string `json:"alias"`
	Banco  string `json:"banco"`
	IBAN   string `json:"iban"`
	Moneda string `json:"moneda"`
	// Activo: una cuenta desactivada conserva sus movimientos y su historia, pero no
	// aparece en el importador ni en los filtros.
	Activo bool `json:"activo"`
	// EsReserva: la cuenta guarda fondos reservados (mig 0122). Lo que se paga desde acá sale
	// del banco igual, pero no entra en el flujo normal del cronograma de pago.
	EsReserva bool `json:"es_reserva"`
}

// MovimientoPreview es una línea normalizada + su clasificación de duplicado, para la UI.
// Advertencias lista los problemas de integridad §19 de ESTA línea (vacío = línea sana).
// Una línea con advertencias NO se inserta al confirmar (gate duro).
type MovimientoPreview struct {
	NaturalKey       string          `json:"natural_key"`
	Fecha            string          `json:"fecha"`
	Documento        string          `json:"documento"`
	Descripcion      string          `json:"descripcion"`
	Debito           string          `json:"debito"`
	Credito          string          `json:"credito"`
	Moneda           string          `json:"moneda"`
	IndiceOcurrencia int             `json:"indice_ocurrencia"`
	EstadoDuplicado  EstadoDuplicado `json:"estado_duplicado"`
	Advertencias     []string        `json:"advertencias"`
}

// problemasLinea aplica las validaciones §19 de una línea. Devuelve los problemas
// que la hacen inválida (no se persiste). Hoy: monto negativo, débito y crédito
// simultáneos >0 (salvo [T1], sin adaptador que lo produzca) y línea sin monto.
func problemasLinea(m MovimientoParsed) []string {
	w := []string{} // no-nil: al serializar debe ser [] (no null) para el contrato del frontend
	if m.Debito.IsNegative() || m.Credito.IsNegative() {
		w = append(w, "Monto negativo en débito o crédito")
		return w // sin monto válido, las demás reglas no aplican
	}
	if m.Debito.IsPositive() && m.Credito.IsPositive() {
		w = append(w, "Débito y crédito simultáneos (>0) en la misma línea")
	}
	if !m.Debito.IsPositive() && !m.Credito.IsPositive() {
		w = append(w, "Línea sin monto (débito y crédito en cero)")
	}
	return w
}

// monedaMismatch: el archivo declara una moneda y la cuenta otra (choque definitivo).
// Si el archivo no declara moneda, no bloquea (nada con qué contrastar).
func monedaMismatch(cuentaMoneda, archivoMoneda string) bool {
	return cuentaMoneda != "" && archivoMoneda != "" && cuentaMoneda != archivoMoneda
}

// Resumen son los totales del preview.
type Resumen struct {
	Leidas           int `json:"leidas"`
	Nuevas           int `json:"nuevas"`
	DuplicadosReales int `json:"duplicados_reales"`
	Reimportacion    int `json:"reimportacion"`
	// Invalidas: líneas con problemas de integridad §19 que NO se insertan
	// (no cuentan en Nuevas/DuplicadosReales/Reimportacion).
	Invalidas int `json:"invalidas"`
}

// PreviewResult es el resultado de subir/previsualizar un archivo.
// Advertencias son avisos a nivel de archivo (p. ej. cuenta USD sin TC del mes) — §19.
type PreviewResult struct {
	ImportacionID string              `json:"importacion_id"`
	Banco         Banco               `json:"banco"`
	IBANArchivo   string              `json:"iban_archivo"`
	Resumen       Resumen             `json:"resumen"`
	Movimientos   []MovimientoPreview `json:"movimientos"`
	Advertencias  []string            `json:"advertencias"`
}

// MovimientoParaInsertar es una línea lista para persistir en movimiento_bancario.
type MovimientoParaInsertar struct {
	NaturalKey       string
	Fecha            time.Time
	Documento        string
	Descripcion      string
	Debito           decimal.Decimal
	Credito          decimal.Decimal
	MontoOriginal    decimal.Decimal
	MontoCRC         decimal.Decimal
	TCAplicado       *decimal.Decimal
	IndiceOcurrencia int
}

// Repository abstrae el acceso a datos del importador.
type Repository interface {
	ListarCuentas(ctx context.Context, empresaID string, incluirInactivas bool) ([]CuentaListItem, error)
	CuentaByID(ctx context.Context, empresaID, cuentaID string) (Cuenta, error)
	CrearImportacion(ctx context.Context, empresaID, cuentaID, hash, nombre string, banco Banco, archivo []byte, usuarioID string) (string, error)
	ImportacionArchivo(ctx context.Context, empresaID, importacionID string) (cuentaID string, archivo []byte, err error)
	NaturalKeysExistentes(ctx context.Context, empresaID string, keys []string) (map[string]bool, error)
	ConfirmarConMovimientos(ctx context.Context, empresaID, cuentaID, importacionID, moneda string, movs []MovimientoParaInsertar) (int, error)
	SetCuentaIBANSiVacio(ctx context.Context, empresaID, cuentaID, iban string) error

	// Formatos de banco configurables (mig 0108). El importador los prueba ANTES que los seis
	// que vienen en el código; con la tabla vacía se comporta exactamente como siempre.
	FormatosDeBanco(ctx context.Context, empresaID string, soloActivos bool) ([]FormatoBanco, error)
	GuardarFormatoBanco(ctx context.Context, empresaID string, f FormatoBanco, usuarioID string) (FormatoBanco, error)
	BorrarFormatoBanco(ctx context.Context, empresaID, id string) error

	// Revertir una CARGA entera (mig 0085). La unidad es la importación, no la fecha: es la única
	// forma de sacar de los libros lo que se cargó mal el 21 sin tocar lo que quedó bien el 20.
	// `EstadoDeReversa` devuelve ErrImportacionNoEncontrada para una carga de otra empresa.
	// Cargar HISTÓRICO (mig 0087): un archivo con VARIAS cuentas y VARIOS meses que crea los
	// movimientos con su partida puesta. `ConfirmarCargaHistorica` escribe una importación POR
	// CUENTA en UNA transacción, así cada cuenta se puede revertir sola.
	CuentasHistorico(ctx context.Context, empresaID string) ([]CuentaHistorica, error)
	CrearCargaHistorica(ctx context.Context, empresaID, nombre, hash string, archivo []byte, usuarioID string) (string, error)
	CargaHistorica(ctx context.Context, empresaID, cargaID string) (CargaHistoricaRow, error)
	BloqueosDeCargaHistorica(ctx context.Context, empresaID string, cuentas []string, anios, meses []int) (periodosCerrados, actasFirmadas []string, err error)
	ConfirmarCargaHistorica(ctx context.Context, empresaID, cargaID, nombreArchivo, hash, usuarioID string, lotes []LoteHistoricoCuenta) ([]ResultadoLoteHistorico, error)

	ListarImportaciones(ctx context.Context, empresaID string, f FiltrosImportaciones) (ListaImportaciones, error)
	EstadoDeReversa(ctx context.Context, empresaID, importacionID string) (EstadoDeReversa, error)
	RevertirImportacion(ctx context.Context, empresaID, importacionID, usuarioID, motivo string) (CambioDeReversa, error)
	DeshacerReversaImportacion(ctx context.Context, empresaID, importacionID string) (CambioDeReversa, error)

	// Excluir UN movimiento (mig 0093). `incluido` tenía un solo escritor —la reversa de una carga
	// entera—, así que un duplicado suelto obligaba a tirar abajo la importación completa. Estos
	// cuatro conviven con la reversa sin pisarla: ella solo toca lo incluido y solo devuelve lo que
	// marcó, y la exclusión a mano deja `excluido_por_reversa` en false.
	ExcluirMovimiento(ctx context.Context, empresaID, movID, motivo, usuarioID string) error
	IncluirMovimiento(ctx context.Context, empresaID, movID string) error
	ExcluidosAMano(ctx context.Context, empresaID string) ([]MovimientoExcluido, error)
	MovimientoParaExcluir(ctx context.Context, empresaID, movID string) (MovimientoExcluido, error)
	// DuplicadosSospechosos PROPONE pares; no excluye nada. El veredicto es de una persona.
	DuplicadosSospechosos(ctx context.Context, empresaID, desde, hasta string) ([]ParDuplicado, error)

	// Dividir un movimiento entre partidas (mig 0094). La invariante que sostienen entre los
	// cuatro: padre + hijos = lo que trajo el banco, siempre.
	DividirMovimiento(ctx context.Context, empresaID, movID string, in DivisionInput, usuarioID string) (string, error)
	DeshacerDivision(ctx context.Context, empresaID, parteID string) error
	PartesDeMovimiento(ctx context.Context, empresaID, movID string) (Division, error)
	MovimientoParaDividir(ctx context.Context, empresaID, movID string) (MovimientoDivisible, error)

	// Administración de bancos y cuentas (catálogo)
	ListarBancos(ctx context.Context, empresaID string, incluirInactivos bool) ([]BancoItem, error)
	CrearBanco(ctx context.Context, empresaID, nombre string) (BancoItem, error)
	RenombrarBanco(ctx context.Context, empresaID, bancoID, nombre string) error
	CrearCuenta(ctx context.Context, empresaID, bancoID, alias, iban, moneda string) (CuentaListItem, error)
	RenombrarCuenta(ctx context.Context, empresaID, cuentaID, alias string) error
	// Corregir lo creado por error. Eliminar es físico solo si no hay nada colgando; si hay,
	// devuelve el detalle y queda desactivar. La moneda y el IBAN solo se cambian si la
	// cuenta no tiene movimientos (cambiarlos reinterpretaría montos ya importados).
	ActualizarCuenta(ctx context.Context, empresaID, cuentaID string, c CambioDeCuenta) error
	UsoDeCuenta(ctx context.Context, empresaID, cuentaID string) (UsoDeCuenta, error)
	EliminarCuenta(ctx context.Context, empresaID, cuentaID string) error
	CambiarActivoCuenta(ctx context.Context, empresaID, cuentaID string, activo bool) error
	EliminarBanco(ctx context.Context, empresaID, bancoID string) error
	CambiarActivoBanco(ctx context.Context, empresaID, bancoID string, activo bool) error

	// Clasificación, catálogo y movimientos (Fase 1)
	ListarReglas(ctx context.Context, empresaID string) ([]Regla, error)
	ListarMovimientos(ctx context.Context, empresaID string, f FiltrosMovimientos) (ListaMovimientos, error)
	ResumenFiltro(ctx context.Context, empresaID string, f FiltrosMovimientos, agrupar string) ([]ResumenFiltroRow, error)
	MovimientosDeImportacion(ctx context.Context, empresaID, importacionID string) ([]MovParaClasificar, error)
	MovimientosNoIdentificados(ctx context.Context, empresaID string) ([]MovParaClasificar, error)
	AplicarClasificaciones(ctx context.Context, empresaID string, updates []MovClasifUpdate) (int, error)
	ReclasificarMovimiento(ctx context.Context, empresaID, movID, conceptoID, clasificacionID string) error
	CrearRegla(ctx context.Context, empresaID string, r NuevaRegla) (string, error)
	ActualizarRegla(ctx context.Context, empresaID, reglaID string, cambios CambiosRegla) error
	EliminarRegla(ctx context.Context, empresaID, reglaID string) error
	MovimientoClasif(ctx context.Context, empresaID, movID string) (MovClasifActual, error)
	ContarNoIdentificadosConPalabra(ctx context.Context, empresaID, palabra, aplicaA string) (int, error)
	ExisteReglaConPalabra(ctx context.Context, empresaID, palabra string) (bool, error)
	ClasificarMasivo(ctx context.Context, empresaID string, movIDs []string, conceptoID, clasificacionID string) (int, error)
	ResumenClasificacion(ctx context.Context, empresaID, periodo string) (ResumenClasif, error)
	ListarConceptos(ctx context.Context, empresaID string, soloCxP bool) ([]Concepto, error)
	ListarClasificaciones(ctx context.Context, empresaID string, soloCxP bool) ([]ClasificacionItem, error)
	CrearConcepto(ctx context.Context, empresaID, nombre string, visibleCxP bool) (Concepto, error)
	CrearClasificacion(ctx context.Context, empresaID, conceptoID, nombre, cuentaContable string) (ClasificacionItem, error)
	RenombrarConcepto(ctx context.Context, empresaID, conceptoID, nombre string) error
	CambiarVisibilidadCxP(ctx context.Context, empresaID, conceptoID string, visible bool) error
	// El corte fino de la visibilidad: una clasificación dentro de un concepto que sí es de CxP
	// (mig 0080).
	CambiarVisibilidadCxPClasificacion(ctx context.Context, empresaID, clasificacionID string, visible bool) error
	// Las guardas de alcance de la puerta de Contabilidad al catálogo (`cxp.catalogo`): ese permiso
	// solo alcanza para los rubros marcados visibles para CxP.
	ConceptoEsVisibleCxP(ctx context.Context, empresaID, conceptoID string) (bool, error)
	ClasificacionEsVisibleCxP(ctx context.Context, empresaID, clasificacionID string) (bool, error)

	// Consulta por SEGMENTO (mig 0077): el equipo de una partida ve solo sus créditos.
	// `AlcanceDeUsuario` devuelve vacío cuando el rol no tiene partidas, y eso significa
	// «ninguna»: quien lo llame tiene que cerrar, nunca abrir.
	AlcanceDeUsuario(ctx context.Context, empresaID, usuarioID string) ([]string, error)
	PartidasDelAlcance(ctx context.Context, empresaID string, ids []string) ([]PartidaDelSegmento, error)
	CuentasDelAlcance(ctx context.Context, empresaID string, ids []string) ([]CuentaDelSegmento, error)
	UltimaFechaCargada(ctx context.Context, empresaID string) (string, error)
	RolesDeConsulta(ctx context.Context, empresaID string) ([]RolDeConsulta, error)
	AsignacionesConsulta(ctx context.Context, empresaID string) ([]AsignacionConsulta, error)
	GuardarConsultaDePartida(ctx context.Context, empresaID, clasificacionID string, rolIDs []string) error
	MovimientoEnAlcance(ctx context.Context, empresaID, movID string, alcance []string) (bool, error)
	CrearReporteSegmentacion(ctx context.Context, empresaID, movID, usuarioID, motivo string) (string, error)
	// Buscar y avisar de un movimiento que NO aparece (mig 0078). `BuscarPorFechaYMonto` devuelve
	// completos los de la partida (lo que el usuario ya ve) y solo CUENTA los demás: la existencia es
	// todo lo que divulga.
	BuscarPorFechaYMonto(ctx context.Context, empresaID, fecha string, monto decimal.Decimal, alcance []string) (mios []MovimientoRow, fuera int, err error)
	EngancharFaltante(ctx context.Context, empresaID, fecha string, monto decimal.Decimal) (string, error)
	CrearReporteFaltante(ctx context.Context, empresaID, usuarioID, fecha string, monto decimal.Decimal, referencia, motivo, movimientoID string) (string, error)
	ListarReportesSegmentacion(ctx context.Context, empresaID string, soloPendientes bool) ([]ReporteSegmentacion, error)
	ResolverReporteSegmentacion(ctx context.Context, empresaID, reporteID, usuarioID, resolucion, respuesta string) error
	// El aviso abierto de cada movimiento; el motivo solo si es de `usuarioID` y no es un faltante.
	ReportesDeMovimientos(ctx context.Context, empresaID, usuarioID string, movIDs []string) (map[string]AvisoAbiertoDeFila, error)
	// «Mi partida» después del 22-set-2026: la respuesta de un aviso resuelto en la fila (solo los de
	// `usuarioID`, sin faltantes), los avisos del propio usuario aunque el movimiento ya no esté en su
	// alcance, y hasta cuándo está cargada cada cuenta del segmento (la más atrasada es el «cargado
	// hasta»).
	AvisosResueltosDeMovimientos(ctx context.Context, empresaID, usuarioID string, movIDs []string) (map[string]AvisoResuelto, error)
	MisAvisos(ctx context.Context, empresaID, usuarioID string, page, pageSize int) (ListaMisAvisos, error)
	CargaDeCuentasDelSegmento(ctx context.Context, empresaID string, alcance []string) ([]CuentaCargadaHasta, error)
	// CoincidenciasEnOtrosMeses: dónde más está lo que se buscó, fuera del filtro de fecha. Toma
	// el filtro COMPLETO (con su alcance) para no delatar partidas que el rol no puede ver.
	CoincidenciasEnOtrosMeses(ctx context.Context, empresaID string, f FiltrosMovimientos) ([]CoincidenciaEnOtroMes, error)
	// Sello «aplicado en el sistema anterior» (mig 0091): los débitos candidatos a explicarse con
	// un reporte externo, la escritura de las marcas y su reversa por carga.
	DebitosParaCruzar(ctx context.Context, empresaID string) ([]DebitoCandidato, error)
	SellarPagosExternos(ctx context.Context, empresaID, usuarioID string, sellos []SelloPagoExterno) (cargaID string, n int, err error)
	SellosDeMovimientos(ctx context.Context, empresaID string, movIDs []string) (map[string]SelloVisible, error)
	RevertirCargaDeSellos(ctx context.Context, empresaID, cargaID string) (int, error)
	ResumenSellos(ctx context.Context, empresaID string) (ResumenPagosExternos, error)
	// CambiarNaturaleza declara si el concepto es INGRESO, GASTO o NEUTRO y devuelve el valor viejo.
	CambiarNaturaleza(ctx context.Context, empresaID, conceptoID, naturaleza string) (anterior string, err error)
	EliminarConcepto(ctx context.Context, empresaID, conceptoID string) error
	RenombrarClasificacion(ctx context.Context, empresaID, clasificacionID, nombre string) error
	ReasignarConceptoClasificacion(ctx context.Context, empresaID, clasificacionID, nuevoConceptoID string) error
	EliminarClasificacion(ctx context.Context, empresaID, clasificacionID string) error
	// Fusionar: mover TODO lo que usa una entrada del catálogo a otra y borrar el origen.
	// Es la única forma de limpiar un duplicado que ya tiene movimientos encima.
	FusionarConceptos(ctx context.Context, empresaID, origenID, destinoID string) (ResumenFusion, error)
	FusionarClasificaciones(ctx context.Context, empresaID, origenID, destinoID string, permitirOtroConcepto bool) (ResumenFusion, error)

	// Tipo de cambio (Fase 1)
	UpsertCotizacion(ctx context.Context, empresaID, fecha string, valor decimal.Decimal, fuente string) error
	CotizacionesMes(ctx context.Context, empresaID string, anio, mes int) ([]Cotizacion, error)
	EstadoTCMes(ctx context.Context, empresaID string, anio, mes int) (estado string, valorCongelado *string, err error)
	AplicarProvisional(ctx context.Context, empresaID string, anio, mes int, tcAntes15, tcDesde15 decimal.Decimal) (int, error)
	CongelarTC(ctx context.Context, empresaID string, anio, mes int, valor decimal.Decimal) (int, error)

	// Cuadre y dashboard (Fase 1)
	Cuadre(ctx context.Context, empresaID, periodo string) ([]CuadreRow, error)
	CuadreArbol(ctx context.Context, empresaID, periodo string) ([]CuadreArbolRow, error)
	// TotalesPeriodo: ingreso y gasto SEGÚN LA NATURALEZA declarada del concepto, más lo que quedó
	// fuera del EBITDA por no estar declarado (ver naturaleza.go).
	TotalesPeriodo(ctx context.Context, empresaID, periodo string) (TotalesEbitda, error)
	// TotalesPeriodoHastaDia corta el período al día indicado (0 = mes entero). Es lo que permite
	// comparar un mes en curso contra el MISMO tramo del anterior en vez de contra un mes completo.
	TotalesPeriodoHastaDia(ctx context.Context, empresaID, periodo string, dia int) (TotalesEbitda, error)
	// UltimoDiaCargado dice hasta qué día del período hay movimientos: es lo que distingue «no
	// entró plata» de «todavía no se cargó el estado de cuenta».
	UltimoDiaCargado(ctx context.Context, empresaID, periodo string) (int, error)
	// ConceptosSinNaturaleza: cuántos conceptos EN USO siguen en NEUTRO (la acción pendiente).
	ConceptosSinNaturaleza(ctx context.Context, empresaID string) (int, error)

	// Análisis visual (Fase B)
	SerieMensual(ctx context.Context, empresaID, desde, hasta string) ([]SerieMensualPunto, error)
	// Análisis de partidas en el tiempo: tendencia y desvío contra su propio promedio.
	SaludMeses(ctx context.Context, empresaID, desde, hasta string) ([]SaludMes, error)
	// Clasificación en bloque desde Excel: hallar el movimiento por su tupla y asignar la partida
	// de cada fila (cada una con la suya, a diferencia del clasificar-masivo).
	BuscarMovimientosPorTupla(ctx context.Context, empresaID string, cuentas, fechas, debitos, creditos, documentos []string) ([]MovimientoCalzado, error)
	AplicarClasificacionesEnBloque(ctx context.Context, empresaID string, asigs []AsignacionClasif) (int, error)
	MovimientosPlantillaClasif(ctx context.Context, empresaID, desde, hasta string, soloSinClasificar bool, limite int) ([]MovimientosParaPlantilla, error)
	SeriePorPartida(ctx context.Context, empresaID, desde, hasta string, ventana VentanaDeDias) ([]TendenciaPartida, error)
	// CarteraPendiente: lo que se debe a proveedores, partido en vencido y por vencer. El flujo
	// proyectado lo informa APARTE de la proyección: es un stock que se arrastra, no un flujo
	// del mes que viene, y sumarlo haría que el próximo mes pareciera catastrófico.
	CarteraPendiente(ctx context.Context, empresaID string) (vencido, porVencer decimal.Decimal, err error)
	// SerieDiariaPorPartida: el día a día de unas partidas concretas dentro del rango de meses.
	SerieDiariaPorPartida(ctx context.Context, empresaID, desde, hasta string, clasificaciones []string) ([]SerieDiariaPartida, error)
	// Dimensiones del gasto (departamento y sede) y presupuesto por departamento.
	// El alcance de «Mi presupuesto» (mig 0124): de qué áreas es responsable la persona.
	AreasDelUsuario(ctx context.Context, empresaID, usuarioID string) ([]AreaDelUsuario, error)
	PartidasDeIngresoDelUsuario(ctx context.Context, empresaID, usuarioID string) ([]PartidaDelUsuario, error)
	PeriodosConMovimiento(ctx context.Context, empresaID string) ([]string, error)
	MarcaDeLaEmpresa(ctx context.Context, empresaID string) (MarcaDeEmpresa, error)
	LogoDeLaEmpresa(ctx context.Context, empresaID string) (LogoDeEmpresa, error)
	GuardarColorMarca(ctx context.Context, empresaID, color string) error
	GuardarLogo(ctx context.Context, empresaID, tipo, nombre string, contenido []byte) error
	BorrarLogo(ctx context.Context, empresaID string) error
	GastoPorDimensionYMes(ctx context.Context, empresaID, desde, hasta, agruparPor string) ([]GastoDimensionMes, error)
	UsuarioDeLaEmpresa(ctx context.Context, empresaID, usuarioID string) (string, string, bool, error)
	PermisosDeAlcanceDelUsuario(ctx context.Context, empresaID, usuarioID string) (bool, bool, error)
	GuardarAreasDelUsuario(ctx context.Context, empresaID, usuarioID string, areas []AreaAsignada) error
	GuardarPartidasDeIngresoDelUsuario(ctx context.Context, empresaID, usuarioID string, ids []string) error
	NaturalezasDeClasificaciones(ctx context.Context, empresaID string, ids []string) (map[string]string, error)
	ListarSedes(ctx context.Context, empresaID string, incluirInactivas bool) ([]Sede, error)
	CrearSede(ctx context.Context, empresaID, nombre, codigo string) (Sede, error)
	ActualizarSede(ctx context.Context, empresaID, sedeID, nombre, codigo string) error
	CambiarActivoSede(ctx context.Context, empresaID, sedeID string, activo bool) error
	DepartamentosActivos(ctx context.Context, empresaID string, incluirInactivos bool) ([]Departamento, error)
	CrearDepartamento(ctx context.Context, empresaID, nombre, codigo string) (Departamento, error)
	ActualizarDepartamento(ctx context.Context, empresaID, deptoID, nombre, codigo string) error
	CambiarActivoDepartamento(ctx context.Context, empresaID, deptoID string, activo bool) error
	UsoDeDepartamento(ctx context.Context, empresaID, deptoID string) (UsoDepartamento, error)
	EliminarDepartamento(ctx context.Context, empresaID, deptoID string) error

	// Gerencias: el nivel con el que lee la Gerencia General (migración 0130).
	GerenciasDeLaEmpresa(ctx context.Context, empresaID string, soloActivas bool) ([]Gerencia, error)
	CrearGerencia(ctx context.Context, empresaID, nombre, codigo string) (Gerencia, error)
	ActualizarGerencia(ctx context.Context, empresaID, gerenciaID, nombre, codigo string, orden int) error
	CambiarActivoGerencia(ctx context.Context, empresaID, gerenciaID string, activo bool) error
	DepartamentosDeGerencia(ctx context.Context, empresaID, gerenciaID string) (int, error)
	EliminarGerencia(ctx context.Context, empresaID, gerenciaID string) error
	AtribuirDepartamento(ctx context.Context, empresaID, deptoID, gerenciaID string) error
	PoliticaDePresupuesto(ctx context.Context, empresaID string) (PoliticaPresupuesto, error)
	GuardarPoliticaDePresupuesto(ctx context.Context, empresaID, aviso, critico, nota, usuarioID string) error
	GerenciaDeCadaDepartamento(ctx context.Context, empresaID string) (map[string]GerenciaBreve, error)
	UsoDeSede(ctx context.Context, empresaID, sedeID string) (UsoDepartamento, error)
	EliminarSede(ctx context.Context, empresaID, sedeID string) error
	AsignarDimensionesClasificacion(ctx context.Context, empresaID, clasifID, deptoID, sedeID string) (int, error)
	AsignarDimensionesMovimiento(ctx context.Context, empresaID, movID, deptoID, sedeID string) error
	GastoPorDimension(ctx context.Context, empresaID, desde, hasta, agruparPor string) ([]GastoDimension, error)
	PartidasDeDimension(ctx context.Context, empresaID, desde, hasta, agruparPor, dimID string, ventana VentanaDeDias) ([]GastoPartidaDimension, error)
	PresupuestoDelRango(ctx context.Context, empresaID, desde, hasta string) ([]PresupuestoLinea, error)
	// EventosDePresupuesto: la auditoría del presupuesto, del más reciente al más viejo. Es la
	// ÚNICA lectura de `auditoria_evento` que existe en una pantalla (15-dic-2026).
	EventosDePresupuesto(ctx context.Context, empresaID, deptoID string, limite int) ([]EventoAuditoriaCrudo, error)

	// Presupuesto de INGRESO (mig 0116): la otra mitad de la meta. Va en el mismo repositorio que
	// el de gasto porque el resultado presupuestado los resta, y leerlos de dos lugares distintos
	// sería la forma más fácil de que cada mitad use un criterio propio.
	MetasDeIngreso(ctx context.Context, empresaID, desde, hasta string) ([]MetaIngreso, error)
	GuardarMetaIngreso(ctx context.Context, empresaID, clasifID, periodo, monto, nota, usuarioID string) error
	BorrarMetaIngreso(ctx context.Context, empresaID, clasifID, periodo string) error
	IngresoRealPorLinea(ctx context.Context, empresaID, desde, hasta string) ([]FilaIngreso, error)
	IngresoYGastoReal(ctx context.Context, empresaID, desde, hasta string) (decimal.Decimal, decimal.Decimal, error)
	IngresoHistorico(ctx context.Context, empresaID, desde, hasta string) ([]FilaIngreso, error)
	NaturalezaDeClasificacion(ctx context.Context, empresaID, clasifID string) (string, error)

	// Outlook del año: la tercera columna. Por MES y no acumulado, porque el ritmo se saca de los
	// meses CERRADOS y un total del año no permite distinguirlos.
	RealPorMesDelAnio(ctx context.Context, empresaID string, anio int, amb AmbitoOutlook) (map[string][2]decimal.Decimal, error)
	MetasPorMesDelAnio(ctx context.Context, empresaID string, anio int, amb AmbitoOutlook) (map[string][2]decimal.Decimal, error)
	// NombreDelAmbito: cómo se llama el área o la gerencia del recorte; "" si no es de esta empresa.
	NombreDelAmbito(ctx context.Context, empresaID string, amb AmbitoOutlook) (string, error)
	GuardarPresupuesto(ctx context.Context, empresaID, deptoID, clasifID, periodo, monto, nota, usuarioID string) error
	// GuardarPresupuestoEnMeses escribe el mismo monto en varios meses y devuelve (creados, reemplazados).
	GuardarPresupuestoEnMeses(ctx context.Context, empresaID, deptoID, clasifID string, periodos []string, monto, nota, usuarioID string) (int, int, error)
	BorrarPresupuesto(ctx context.Context, empresaID, deptoID, clasifID, periodo string) error
	CalendarioDiario(ctx context.Context, empresaID, periodo string) ([]DiaCalendario, error)
	ResumenPorCuenta(ctx context.Context, empresaID, periodo string) ([]CuentaResumen, error)

	// Proyecciones (Fase C)
	SendaIngresos(ctx context.Context, empresaID, periodo string) ([]DiaMonto, error)
	SendasIngresosRango(ctx context.Context, empresaID string, periodos []string) ([]SendaMes, error)
	IngresosPorClasificacion(ctx context.Context, empresaID, periodo string) ([]LineaIngreso, error)
	// CreditoNoContadoDelMes: la plata que entró y NO cuenta como ingreso (sin clasificar, o en un
	// concepto que no es de ingreso). Es el aviso que acompaña al desglose por línea.
	CreditoNoContadoDelMes(ctx context.Context, empresaID, periodo string) (CreditoNoContado, error)
	GuardarEscenario(ctx context.Context, empresaID string, e EscenarioNuevo) (string, error)
	ListarEscenarios(ctx context.Context, empresaID, periodo string) ([]EscenarioGuardado, error)

	// Traslados/overnight y cierre de período (Fase 1)
	PropuestasTraslados(ctx context.Context, empresaID, periodo string, tolerancia decimal.Decimal) ([]PropuestaTraslado, error)
	MovimientoParaTraslado(ctx context.Context, empresaID, movID string) (MovTraslado, error)
	EmparejarTraslado(ctx context.Context, empresaID, debitoID, creditoID string) error
	DesemparejarTraslado(ctx context.Context, empresaID, movID string) error
	CerrarPeriodo(ctx context.Context, empresaID string, anio, mes, noIdentificados int, usuarioID string) error
	PeriodoCerrado(ctx context.Context, empresaID string, anio, mes int) (bool, error)

	// Reemisiones del banco (mig 0118): el mismo hecho que vuelve a entrar otro día con el mismo
	// consecutivo. El sistema propone candidatos; enlazar y deshacer son decisiones de una persona.
	CandidatosReemision(ctx context.Context, empresaID string, diasMax int) ([]CandidatoReemision, error)
	Reemisiones(ctx context.Context, empresaID string) ([]Reemision, error)
	DatosParaReemision(ctx context.Context, empresaID, vigenteID, salienteID string) (datosDeMovimiento, datosDeMovimiento, error)
	DependenciasDelMovimiento(ctx context.Context, empresaID, movID string) ([]DependenciaDeMovimiento, error)
	EnlazarReemision(ctx context.Context, empresaID, vigenteID, salienteID, motivo, motivoExclusion, usuarioID string, heredar bool) (bool, error)
	DeshacerReemision(ctx context.Context, empresaID, vigenteID string) error

	// Saldos diarios y checklist de carga (Tanda 1: tesorería)
	SaldosDelDia(ctx context.Context, empresaID, fecha string) ([]SaldoDelDia, string, error)
	SerieSaldos(ctx context.Context, empresaID, fecha string, dias int) ([]PuntoSaldo, error)
	GuardarSaldos(ctx context.Context, empresaID, fecha string, saldos []SaldoInput, usuarioID string) (int, error)
	CargaDelPeriodo(ctx context.Context, empresaID, periodo string) ([]CargaCuenta, error)

	// Huella Bancos↔CxP (barrido de pagos)
	MovimientosConHuella(ctx context.Context, empresaID, prefijo, importacionID string) ([]MovimientoConHuella, error)
	EnlazarPagoCxP(ctx context.Context, empresaID, movimientoID, documentoID, conceptoID, clasificacionID string) (bool, bool, error)
	// MovimientoEnlazable lee el débito que una persona eligió desde el arqueo de excepción y
	// comprueba, en el WHERE, que todavía se pueda enlazar (mig 0104).
	MovimientoEnlazable(ctx context.Context, empresaID, movimientoID string) (MovimientoEnlazable, error)
	// Deshacer el enlace: leer a qué apunta el movimiento y limpiarlo.
	EnlaceDelMovimiento(ctx context.Context, empresaID, movimientoID string) (EnlaceDelMovimiento, error)
	LimpiarEnlacePago(ctx context.Context, empresaID, movimientoID string) (int64, error)
	// EnlazarPagoRemesa: el movimiento pagó una REMESA (varias facturas de un proveedor), no una
	// factura suelta. Columnas distintas y excluyentes en la base (CHECK de la migración 0089).
	EnlazarPagoRemesa(ctx context.Context, empresaID, movimientoID, remesaID, conceptoID, clasificacionID string) (bool, bool, error)

	// Descubridor de patrones sin clasificar
	LineasSinClasificar(ctx context.Context, empresaID, periodo string) ([]LineaSinClasificar, error)
	DescripcionesEmpresa(ctx context.Context, empresaID string) ([]string, error)

	// Conciliación bancaria mensual (acta, partidas en tránsito y congelamiento del saldo)
	ActasDelMes(ctx context.Context, empresaID string, anio, mes int) ([]ActaConciliacion, error)
	PartidasDelMes(ctx context.Context, empresaID, cuentaID string, anio, mes int) ([]PartidaConciliacion, error)
	CrearPartida(ctx context.Context, empresaID string, in PartidaInput, signo int, usuarioID string) (string, error)
	AnularPartida(ctx context.Context, empresaID, partidaID, usuarioID string) error
	FirmarActa(ctx context.Context, empresaID, cuentaID string, anio, mes int, banco, libros, ajuste, usuarioID string) error
	RevisarSaldos(ctx context.Context, empresaID, fecha, usuarioID string, congelar bool) (int, error)

	// Parámetros por empresa (Fase D)
	ToleranciaTraslado(ctx context.Context, empresaID string) (decimal.Decimal, error)
	ActualizarTolerancia(ctx context.Context, empresaID string, pct decimal.Decimal) error

	// Análisis/exportación y proyecciones (Fase D — export)
	MovimientosParaExport(ctx context.Context, empresaID string, f FiltrosMovimientos) ([]MovimientoExport, error)
	// EncabezadoReporte trae la razón social y quién genera, para identificar el documento.
	EncabezadoReporte(ctx context.Context, empresaID, usuarioID string) (empresa, detalle, usuario string, err error)

	// Tipo de cambio — sync BCCR (Fase D)
	CotizacionExistente(ctx context.Context, empresaID, fecha string) (valor string, fuente string, existe bool, err error)
	UpsertCotizacionBCCR(ctx context.Context, empresaID, fecha string, valor decimal.Decimal) (escrito bool, err error)
	RegistrarSyncBCCR(ctx context.Context, l BCCRSyncLog) error
	UltimoSyncBCCR(ctx context.Context, empresaID string) (*BCCRSyncLog, error)
	EmpresasActivas(ctx context.Context) ([]string, error)
}

// Service orquesta la importación, clasificación, TC, cuadre, traslados y cierre.
type Service struct {
	repo             Repository
	audit            *shared.Audit
	log              *zap.Logger
	cierreBloqueante bool
	bccr             CotizacionFetcher // nil si BCCR no está configurado (fallback manual)
	conciliadorCxP   ConciliadorCxP    // nil si CxP no está conectado (no hay barrido de huellas)
}

// NewService construye el servicio del módulo Bancos.
func NewService(repo Repository, audit *shared.Audit, log *zap.Logger, cierreBloqueante bool) *Service {
	return &Service{repo: repo, audit: audit, log: log, cierreBloqueante: cierreBloqueante}
}

// SetBCCR inyecta el fetcher del BCCR (opcional). Sin él, el sync devuelve
// ErrBCCRNoConfigurado y el motor de TC sigue siendo 100% manual.
func (s *Service) SetBCCR(f CotizacionFetcher) { s.bccr = f }

// Cuentas lista las cuentas de la empresa activa (para el selector del importador).
func (s *Service) Cuentas(ctx context.Context, empresaID string, incluirInactivas bool) ([]CuentaListItem, error) {
	return s.repo.ListarCuentas(ctx, empresaID, incluirInactivas)
}

// Preview parsea y clasifica el archivo, y crea la importación (guarda el original, RN-06).
func (s *Service) Preview(ctx context.Context, empresaID, cuentaID, nombre string, archivo []byte, usuarioID string) (PreviewResult, error) {
	cuenta, err := s.repo.CuentaByID(ctx, empresaID, cuentaID)
	if err != nil {
		return PreviewResult{}, err
	}
	res, err := parseArchivo(archivo, s.adaptadoresConfigurados(ctx, empresaID))
	if err != nil {
		return PreviewResult{}, err
	}
	if ibanMismatch(cuenta.IBAN, res.IBAN) {
		return PreviewResult{}, ErrIBANNoCoincide
	}
	if monedaMismatch(cuenta.Moneda, res.MonedaArchivo) {
		return PreviewResult{}, ErrMonedaNoCoincide
	}
	resumen, movs, err := s.clasificar(ctx, empresaID, cuentaID, cuenta.Moneda, res)
	if err != nil {
		return PreviewResult{}, err
	}
	impID, err := s.repo.CrearImportacion(ctx, empresaID, cuentaID, sha256hex(archivo), nombre, res.Banco, archivo, usuarioID)
	if err != nil {
		return PreviewResult{}, err
	}
	return PreviewResult{
		ImportacionID: impID,
		Banco:         res.Banco,
		IBANArchivo:   res.IBAN,
		Resumen:       resumen,
		Movimientos:   movs,
		Advertencias:  advertenciasArchivo(cuenta.Moneda, movs),
	}, nil
}

// PreviewExistente reconstruye el preview de una importación ya cargada (re-parsea el original).
func (s *Service) PreviewExistente(ctx context.Context, empresaID, importacionID string) (PreviewResult, error) {
	cuentaID, archivo, err := s.repo.ImportacionArchivo(ctx, empresaID, importacionID)
	if err != nil {
		return PreviewResult{}, err
	}
	cuenta, err := s.repo.CuentaByID(ctx, empresaID, cuentaID)
	if err != nil {
		return PreviewResult{}, err
	}
	res, err := parseArchivo(archivo, s.adaptadoresConfigurados(ctx, empresaID))
	if err != nil {
		return PreviewResult{}, err
	}
	if ibanMismatch(cuenta.IBAN, res.IBAN) {
		return PreviewResult{}, ErrIBANNoCoincide
	}
	if monedaMismatch(cuenta.Moneda, res.MonedaArchivo) {
		return PreviewResult{}, ErrMonedaNoCoincide
	}
	resumen, movs, err := s.clasificar(ctx, empresaID, cuentaID, cuenta.Moneda, res)
	if err != nil {
		return PreviewResult{}, err
	}
	return PreviewResult{
		ImportacionID: importacionID,
		Banco:         res.Banco,
		IBANArchivo:   res.IBAN,
		Resumen:       resumen,
		Movimientos:   movs,
		Advertencias:  advertenciasArchivo(cuenta.Moneda, movs),
	}, nil
}

// Confirmar persiste los movimientos no excluidos y no reimportados; marca la importación confirmada.
func (s *Service) Confirmar(ctx context.Context, empresaID, importacionID string, excluir []string, usuarioID string) (int, error) {
	// Una carga REVERTIDA no se vuelve a confirmar: el UPDATE de estado chocaría contra el CHECK de
	// coherencia de la reversa (mig 0085) y el usuario vería un 500. Se avisa antes, y con el
	// camino correcto escrito.
	//
	// El error de esta consulta se IGNORA a propósito: si la carga no existe o es de otra empresa,
	// el `ImportacionArchivo` de la línea siguiente ya devuelve el 404 de siempre, y este freno no
	// tiene por qué cambiarle el modo de falla a nada que ya funcionaba.
	if est, err := s.repo.EstadoDeReversa(ctx, empresaID, importacionID); err == nil &&
		est.Estado == EstadoImportacionRevertida {
		return 0, ErrImportacionRevertidaNoSeConfirma
	}

	cuentaID, archivo, err := s.repo.ImportacionArchivo(ctx, empresaID, importacionID)
	if err != nil {
		return 0, err
	}
	cuenta, err := s.repo.CuentaByID(ctx, empresaID, cuentaID)
	if err != nil {
		return 0, err
	}
	res, err := parseArchivo(archivo, s.adaptadoresConfigurados(ctx, empresaID))
	if err != nil {
		return 0, err
	}
	if ibanMismatch(cuenta.IBAN, res.IBAN) {
		return 0, ErrIBANNoCoincide
	}
	if monedaMismatch(cuenta.Moneda, res.MonedaArchivo) {
		return 0, ErrMonedaNoCoincide
	}

	keys := naturalKeys(cuentaID, res)
	existing, err := s.repo.NaturalKeysExistentes(ctx, empresaID, keys)
	if err != nil {
		return 0, err
	}
	movs := seleccionarParaInsertar(cuentaID, cuenta.Moneda, res, existing, toSet(excluir))

	inserted, err := s.repo.ConfirmarConMovimientos(ctx, empresaID, cuentaID, importacionID, cuenta.Moneda, movs)
	if err != nil {
		return 0, err
	}

	// Conversión a colones de lo recién importado (cuentas en otra moneda). Va ACÁ y no solo al
	// registrar el tipo de cambio: si el TC del mes ya existe, el movimiento no puede quedar en
	// cero por haber entrado después. Best-effort: no bloquea el confirm.
	s.AplicarTCImportado(ctx, empresaID, cuenta.Moneda, movs)

	// Auto-clasificación de lo recién importado (best-effort; no bloquea el confirm).
	if n, err := s.clasificarImportacion(ctx, empresaID, importacionID); err != nil {
		s.log.Warn("auto-clasificación tras importar falló", zap.String("importacion", importacionID), zap.Error(err))
	} else if n > 0 {
		s.log.Info("auto-clasificados", zap.String("importacion", importacionID), zap.Int("n", n))
	}

	// Huella Bancos↔CxP: los pagos hechos por la macro se emparejan solos con su factura.
	s.conciliarCxPImportacion(ctx, empresaID, importacionID, usuarioID)

	// Memoria IBAN (best-effort): si la cuenta no tenía IBAN y el archivo trae uno, se guarda.
	if res.IBAN != "" && cuenta.IBAN == "" {
		if err := s.repo.SetCuentaIBANSiVacio(ctx, empresaID, cuentaID, res.IBAN); err != nil {
			s.log.Warn("no se pudo memorizar IBAN", zap.String("cuenta", cuentaID), zap.Error(err))
		}
	}

	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "importacion", EntidadID: &importacionID,
		Accion: "CONFIRMAR_IMPORTACION", UsuarioID: &usuarioID,
		ValorNuevo: map[string]int{"insertados": inserted},
	})
	return inserted, nil
}

// clasificar arma el resumen y marca cada línea (nuevo / duplicado real / reimportación).
func (s *Service) clasificar(ctx context.Context, empresaID, cuentaID, moneda string, res ParseResult) (Resumen, []MovimientoPreview, error) {
	baseCount := make(map[string]int, len(res.Movimientos))
	keys := naturalKeys(cuentaID, res)
	for _, m := range res.Movimientos {
		baseCount[baseTuple(m)]++
	}
	existing, err := s.repo.NaturalKeysExistentes(ctx, empresaID, keys)
	if err != nil {
		return Resumen{}, nil, err
	}

	out := make([]MovimientoPreview, 0, len(res.Movimientos))
	var resumen Resumen
	for i, m := range res.Movimientos {
		nk := keys[i]
		problemas := problemasLinea(m)
		estado := DupNuevo
		switch {
		case existing[nk]:
			estado = DupReimport
		case baseCount[baseTuple(m)] > 1:
			estado = DupReal
		}
		// Las inválidas (§19) no cuentan en los buckets de inserción: van a Invalidas
		// para que la banda de resumen cuadre con lo que Confirmar realmente inserta.
		switch {
		case len(problemas) > 0:
			resumen.Invalidas++
		case estado == DupReimport:
			resumen.Reimportacion++
		case estado == DupReal:
			resumen.DuplicadosReales++
		default:
			resumen.Nuevas++
		}
		out = append(out, MovimientoPreview{
			NaturalKey:       nk,
			Fecha:            m.Fecha.Format("2006-01-02"),
			Documento:        m.Documento,
			Descripcion:      m.Descripcion,
			Debito:           m.Debito.String(),
			Credito:          m.Credito.String(),
			Moneda:           moneda,
			IndiceOcurrencia: m.IndiceOcurrencia,
			EstadoDuplicado:  estado,
			Advertencias:     problemas,
		})
	}
	resumen.Leidas = len(res.Movimientos)
	return resumen, out, nil
}

// advertenciasArchivo arma los avisos a nivel de archivo (§19): líneas inválidas que
// no se importarán y la marca provisional de una cuenta USD sin TC del mes congelado.
func advertenciasArchivo(cuentaMoneda string, movs []MovimientoPreview) []string {
	w := []string{} // no-nil: al serializar debe ser [] (no null) para el contrato del frontend
	invalidas := 0
	for _, m := range movs {
		if len(m.Advertencias) > 0 {
			invalidas++
		}
	}
	if invalidas > 0 {
		w = append(w, fmt.Sprintf("%d línea(s) con problemas de integridad no se importarán (débito/crédito simultáneos o sin monto).", invalidas))
	}
	if cuentaMoneda == "USD" {
		w = append(w, "Cuenta en USD: los montos en colones quedan provisionales hasta registrar o congelar el tipo de cambio del mes.")
	}
	return w
}

// seleccionarParaInsertar filtra reimportaciones y exclusiones, y calcula montos (función pura, testeable).
func seleccionarParaInsertar(cuentaID, moneda string, res ParseResult, existing, excluir map[string]bool) []MovimientoParaInsertar {
	out := make([]MovimientoParaInsertar, 0, len(res.Movimientos))
	for _, m := range res.Movimientos {
		nk := naturalKey(cuentaID, m)
		if existing[nk] || excluir[nk] {
			continue
		}
		// Gate §19: no se persisten líneas inválidas (débito⊕crédito, sin monto).
		if len(problemasLinea(m)) > 0 {
			continue
		}
		monto := m.Debito.Add(m.Credito) // válido: exactamente uno es > 0
		montoCRC := decimal.Zero
		if moneda == "CRC" {
			montoCRC = monto // USD queda pendiente hasta el motor de TC (Fase 1)
		}
		out = append(out, MovimientoParaInsertar{
			NaturalKey:       nk,
			Fecha:            m.Fecha,
			Documento:        m.Documento,
			Descripcion:      m.Descripcion,
			Debito:           m.Debito,
			Credito:          m.Credito,
			MontoOriginal:    monto,
			MontoCRC:         montoCRC,
			IndiceOcurrencia: m.IndiceOcurrencia,
		})
	}
	return out
}

// parseArchivo lee el archivo con el primer adaptador que lo reconozca.
//
// `extras` son los formatos configurados de la empresa (mig 0108) y se prueban ANTES que los seis
// del código. Con `extras` vacío —el estado de toda instalación hasta que alguien configure el
// primero— esto es exactamente lo que hacía antes.
func parseArchivo(archivo []byte, extras []Adapter) (ParseResult, error) {
	// Se lee con `gridDeArchivoConHojas` y no con `CargarGrid` —que hace lo mismo— para saber QUÉ
	// hoja se leyó y cuáles había. Elegir la hoja equivocada del libro es la causa más común del
	// rechazo, y es la única que se descarta sin abrir el Excel. Con la preferida vacía toma la
	// primera, igual que antes.
	g, hoja, hojas, err := gridDeArchivoConHojas(archivo, "")
	if err != nil {
		return ParseResult{}, err
	}
	a, err := DetectarCon(g, extras)
	if err != nil {
		// NO se devuelve `ErrNoReconocido` pelado (22-oct-2026). Así salía «formato de banco no
		// reconocido» y nada más: el usuario no sabía qué se había leído, ni en qué fila, ni que
		// desde la mig 0108 un banco nuevo se agrega desde una pantalla. El lugar donde alguien
		// descubre que necesita «Formatos de banco» es justamente este rechazo.
		//
		// `Base` conserva ErrNoReconocido para que `errors.Is` lo siga encontrando: lo único que
		// cambia es cuánto dice el mensaje.
		diag := DiagnosticarEncabezado(g, hoja, nil)
		diag.Hojas = hojas
		diag.Base = ErrNoReconocido
		diag.Salida = "Si es un banco que el sistema todavía no conoce, agregalo en Bancos › Formatos de banco"
		return ParseResult{}, diag
	}
	return a.Parsea(g)
}

func naturalKeys(cuentaID string, res ParseResult) []string {
	keys := make([]string, len(res.Movimientos))
	for i, m := range res.Movimientos {
		keys[i] = naturalKey(cuentaID, m)
	}
	return keys
}

// naturalKey = hash(cuenta, fecha, débito, crédito, documento, indice_ocurrencia) — RN-08.
// La descripción NO entra (algunos bancos la cambian entre descargas).
func naturalKey(cuentaID string, m MovimientoParsed) string {
	base := strings.Join([]string{
		cuentaID,
		m.Fecha.Format("2006-01-02"),
		m.Debito.String(),
		m.Credito.String(),
		m.Documento,
		strconv.Itoa(m.IndiceOcurrencia),
	}, "|")
	return sha256hex([]byte(base))
}

func baseTuple(m MovimientoParsed) string {
	return strings.Join([]string{
		m.Fecha.Format("2006-01-02"), m.Debito.String(), m.Credito.String(), m.Documento,
	}, "|")
}

func sha256hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func toSet(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, it := range items {
		set[it] = true
	}
	return set
}

// ibanMismatch indica un choque DEFINITIVO de IBAN: ambos presentes y distintos.
// Si el archivo no trae IBAN (p. ej. BN) o la cuenta aún no tiene IBAN memorizado,
// NO bloquea (no hay con qué contrastar). Compara normalizado (sin espacios ni guiones).
func ibanMismatch(cuentaIBAN, archivoIBAN string) bool {
	a := normIBAN(cuentaIBAN)
	b := normIBAN(archivoIBAN)
	return a != "" && b != "" && a != b
}

func normIBAN(s string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(s))
}
