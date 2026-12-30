package cxc

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/shared"
)

// Errores de dominio.
var (
	ErrContratoNoEncontrado = errors.New("cxc: contrato no encontrado")
	ErrSinDesde             = errors.New("cxc: hay que indicar desde cuándo generar cargos")
	ErrRangoDemasiadoAmplio = errors.New("cxc: el rango pedido genera demasiados cargos; acótelo o confirme el total")
	ErrSinPermisoSedes      = errors.New("cxc: no tiene permiso para ver la cartera de todas las sedes")
)

// permisoTodasSedes: quien lo tiene ve la cartera completa; sin él, el operador solo ve
// los contratos de la(s) sede(s) que le asignaron. Mismo patrón que el scoping por
// departamento de CxP: se resuelve en el SERVICIO, no en la pantalla.
const permisoTodasSedes = "cxc.ver_todas_sedes"

// permisoArreglos: el permiso del supervisor de piso. Los plazos estándar (1-3-6-9) los pacta
// cualquier gestor; todo lo demás es excepción y pasa por acá.
const permisoArreglos = "cxc.arreglos"

// TopeCargosPorCorrida es el freno del generador. Con 70 000 contratos, generar desde el
// primer cobro de los más viejos son millones de filas: el generador PREVISUALIZA y, si
// el total pasa este tope, exige que el usuario confirme explícitamente el número.
const TopeCargosPorCorrida = 250_000

// PermisoChecker resuelve si (empresa, rol) tiene un permiso. Lo implementa rbac.Service;
// se declara acá como interfaz local para no acoplar CxC al paquete rbac.
type PermisoChecker interface {
	Tiene(ctx context.Context, empresaID, rolCodigo, permiso string) (bool, error)
}

// Contrato es el EJE del módulo (decisión del Director Financiero: el cliente es dato
// del contrato, sin unicidad de cédula).
type Contrato struct {
	ID           string `json:"id"`
	Numero       string `json:"numero"`
	SedeID       string `json:"sede_id"`
	Sede         string `json:"sede"`
	Cliente      string `json:"cliente_nombre"`
	Documento    string `json:"documento"`
	Telefonos    string `json:"telefonos"`
	Correos      string `json:"correos"`
	Servicio     string `json:"servicio"`
	TipoServicio string `json:"tipo_servicio"`
	Modalidad    string `json:"modalidad"`
	FormaPago    string `json:"forma_pago"`
	Asociacion   string `json:"asociacion"`
	DiaPago      *int   `json:"dia_pago"`
	Cuota        string `json:"cuota_vigente"`
	FechaInicial string `json:"fecha_inicial"`
	PrimerCobro  string `json:"fecha_primer_cobro"`
	// Hasta cuándo está pagado: el origen la mueve conforme el cliente paga, y es el PISO
	// desde el que se generan las cuotas. Va en la lista porque sin ella el saldo no se
	// puede contrastar contra el archivo del origen (22-dic-2026).
	ProximoPago  string `json:"fecha_proximo_pago"`
	TarjetaVence string `json:"tarjeta_vence"`
	Estado       string `json:"estado"`
	// Cargos y saldo DERIVADOS: no se guardan. El saldo de un contrato es la suma de
	// los saldos de sus cargos abiertos, siempre calculada.
	Cargos            int    `json:"cargos_abiertos"`
	Saldo             string `json:"saldo"`
	DiasMoraMax       int    `json:"dias_mora_max"`
	Tramo             string `json:"tramo"`
	RevisionPendiente bool   `json:"revision_pendiente"`
	RevisionMotivo    string `json:"revision_motivo"`
	// Del sistema de origen, para la corrida en paralelo. Informativos.
	ScoreOrigen        *int    `json:"score_origen"`
	MorosidadOrigen    string  `json:"morosidad_origen"`
	DiasVencidosOrigen *int    `json:"dias_vencidos_origen"`
	SaldoOrigen        *string `json:"saldo_origen"`
	// Quién cobra este contrato según el archivo (mig 0131). Nombre escrito a mano, no un
	// usuario del ERP: sirve para ver y agrupar la cartera, no para dar permisos.
	GestorOrigen   string `json:"gestor_origen"`
	VendedorOrigen string `json:"vendedor_origen"`
	// A quién le toca cobrarlo (mig 0132). GestorID vacío = sin asignar, que es la lista de
	// trabajo del supervisor.
	GestorID string `json:"gestor_id"`
	Gestor   string `json:"gestor"`
}

// Cargo es la partida abierta: el período de un contrato con su vencimiento y su saldo.
type Cargo struct {
	ID       string `json:"id"`
	Periodo  string `json:"periodo"`
	VenceEn  string `json:"vence_en"`
	Monto    string `json:"monto"`
	Aplicado string `json:"monto_aplicado"`
	Saldo    string `json:"saldo"`
	Estado   string `json:"estado"`
	Origen   string `json:"origen"`
	DiasMora int    `json:"dias_mora"`
	Tramo    string `json:"tramo"`
	Etiqueta string `json:"tramo_etiqueta"`
}

// FiltrosContratos son los filtros de la lista de cartera. Se resuelven en el SERVIDOR:
// con 70 000 contratos, filtrar en el navegador no es una opción.
type FiltrosContratos struct {
	Q            string
	SedeID       string
	ModalidadID  string
	FormaPagoID  string
	AsociacionID string
	Estado       string
	// ConSaldo: solo los que deben algo.
	ConSaldo bool
	// SoloVencido: la cartera de RECUPERACIÓN — los que ya tienen al menos una cuota vencida.
	// Distinto de ConSaldo: ése incluye al que debe una cuota que todavía no venció.
	SoloVencido bool
	// EnRevision: solo los que quedaron en cuarentena al importar.
	EnRevision bool
	// NoCuadraConOrigen: los contratos cuyo saldo calculado aquí NO coincide con el que traía
	// el archivo del sistema viejo. NO es una lista de errores: los dos números se arman con
	// reglas distintas (aquí, cuotas abiertas desde la fecha de próximo pago). Es la lista de
	// lo que hay que mirar, que sin filtro había que buscar contrato por contrato entre 14.404.
	// Deja fuera a los que no traen saldo del origen: sin el otro número no hay nada que comparar.
	NoCuadraConOrigen bool
	// TipoServicio: el texto tal cual viene del archivo («PLANES COOPEPROFA», «ESCAPADITAS»).
	// No hay catálogo detrás: son los distintos que trae la cartera cargada.
	TipoServicio string
	// TramoCodigo: el tramo de mora del catálogo (`cxc_tramo`), por código. Deja fuera a los
	// contratos sin cargos abiertos, que en la pantalla salen como «sin saldo» y no tienen
	// tramo: incluirlos metería a los 4.661 sin cuotas generadas dentro de «Al día».
	TramoCodigo string
	// Hasta cuándo está pagado, según `fecha_proximo_pago`. Año y mes se pueden usar sueltos o
	// juntos. Es la única medida de pago que hay: en el sistema NO hay cobros cargados todavía,
	// así que «último pago» no existe como hecho registrado (medido el 22-dic-2026: 0 cobros).
	ProximoPagoAnio int
	ProximoPagoMes  int
	Orden           string
	Page            int
	PageSize        int
	// GestorID: la cartera de una persona. SinGestor: la lista de trabajo del supervisor, los
	// que todavía no tienen dueño. Son excluyentes; si vienen los dos, manda SinGestor.
	GestorID  string
	SinGestor bool
	// SedeIDs lo inyecta el servicio según el permiso: nil = ve todo; no-nil = solo esas.
	SedeIDs []string
}

// ListaContratos es la respuesta paginada con el resumen de LO FILTRADO (mismo patrón
// que la hoja de trabajo de Bancos: el encabezado mide lo que se está viendo).
type ListaContratos struct {
	Resumen  ResumenCartera `json:"resumen"`
	Items    []Contrato     `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

// ResumenCartera son los totales del filtro activo.
type ResumenCartera struct {
	Contratos int    `json:"contratos"`
	ConSaldo  int    `json:"con_saldo"`
	Saldo     string `json:"saldo"`
	Vencido   string `json:"vencido"`
	PorVencer string `json:"por_vencer"`
	Cargos    int    `json:"cargos_abiertos"`
	// ConGestor: cuántos de los filtrados YA tienen dueño. Es lo que la pantalla necesita para
	// avisar antes de repartir: el sistema no guarda el gestor anterior, así que pisar a 4.311
	// personas no se deshace. Sin este número el aviso tendría que mentir o callarse.
	ConGestor int `json:"con_gestor"`
}

// Catalogos alimenta los selectores de la pantalla en una sola llamada.
type Catalogos struct {
	Sedes        []ItemCatalogo `json:"sedes"`
	Modalidades  []ItemCatalogo `json:"modalidades"`
	FormasPago   []ItemCatalogo `json:"formas_pago"`
	Asociaciones []ItemCatalogo `json:"asociaciones"`
	Tramos       []Tramo        `json:"tramos"`
	// TiposServicio: los distintos que trae la cartera cargada, no una tabla de catálogo.
	TiposServicio []ItemCatalogo `json:"tipos_servicio"`
	// AniosProximoPago: los años con contratos, para no inventar un rango de años vacío en el
	// selector (el mismo problema del cap de meses de Bancos).
	AniosProximoPago []AnioConteo `json:"anios_proximo_pago"`
	// Gestores: cuántos contratos DE LOS FILTRADOS lleva cada uno. No sale de `/cxc/gestores`,
	// que mide la cartera completa de cada persona con su saldo y su recuperado para la pantalla
	// de Gestores: acá hace falta el conteo dentro de lo que se está viendo, como el resto de
	// los selectores. Van todos, activos o no: un gestor dado de baja que todavía lleva
	// contratos tiene que poder encontrarse para quitárselos.
	Gestores []ItemCatalogo `json:"gestores"`
	// SinGestor: cuántos de los filtrados no tienen dueño. Es la opción «Sin asignar» del mismo
	// selector, y es la lista de trabajo del supervisor.
	SinGestor int `json:"sin_gestor"`
}

// AnioConteo es un año con cuántos contratos caen en él.
type AnioConteo struct {
	Anio      int `json:"anio"`
	Contratos int `json:"contratos"`
}

type ItemCatalogo struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	// Contratos: cuántos contratos usan esta entrada (para que el selector diga algo).
	Contratos int `json:"contratos"`
}

// Tramo es un tramo de mora con su probabilidad de recuperación.
type Tramo struct {
	Codigo   string `json:"codigo"`
	Etiqueta string `json:"etiqueta"`
	DiasMin  int    `json:"dias_min"`
	DiasMax  int    `json:"dias_max"`
	Prob     string `json:"prob_recuperacion"`
}

// Service orquesta las reglas de CxC.
type Service struct {
	repo  Repository
	audit *shared.Audit
	log   *zap.Logger
	// perms es opcional: sin él no hay scoping por sede (se ve todo). En producción lo
	// inyecta main.go con el servicio de RBAC.
	perms PermisoChecker
}

// NewService construye el servicio de CxC.
func NewService(repo Repository, audit *shared.Audit, log *zap.Logger) *Service {
	return &Service{repo: repo, audit: audit, log: log}
}

// SetPermisos inyecta el verificador RBAC para el scoping por sede.
func (s *Service) SetPermisos(p PermisoChecker) { s.perms = p }

// sedesVisibles decide el alcance de datos del usuario:
//   - nil  => ve TODAS las sedes (tiene cxc.ver_todas_sedes, o no hay checker);
//   - no-nil (posiblemente vacío) => solo esas sedes.
//
// Vive en el servicio para que ninguna consulta pueda pedir una sede ajena, aunque
// alguien arme la URL a mano.
func (s *Service) sedesVisibles(ctx context.Context, empresaID, rol, usuarioID string) ([]string, error) {
	if s.perms == nil {
		return nil, nil
	}
	todas, err := s.perms.Tiene(ctx, empresaID, rol, permisoTodasSedes)
	if err != nil {
		return nil, err
	}
	if todas {
		return nil, nil
	}
	return s.repo.SedesDeUsuario(ctx, empresaID, usuarioID)
}
