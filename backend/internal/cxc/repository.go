package cxc

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Repository abstrae el acceso a datos de CxC.
type Repository interface {
	// Catálogos
	Catalogos(ctx context.Context, empresaID string, f FiltrosContratos) (Catalogos, error)
	Parametros(ctx context.Context, empresaID string) (map[string]string, error)
	TramoDe(ctx context.Context, empresaID string, dias int) (Tramo, error)
	SedesDeUsuario(ctx context.Context, empresaID, usuarioID string) ([]string, error)

	// Importación de cartera
	ResolverCatalogo(ctx context.Context, empresaID string, filas []FilaContrato) (Resolucion, error)
	GuardarContratos(ctx context.Context, empresaID string, filas []FilaContrato, res Resolucion) (Aplicado, error)
	// NumerosExistentes dice cuáles de esos números de contrato ya están en la cartera:
	// es lo que separa «carga inicial» de «actualización diaria» en el reporte.
	NumerosExistentes(ctx context.Context, empresaID string, numeros []string) (map[string]bool, error)
	CrearImportacion(ctx context.Context, empresaID, tipo, archivo, usuarioID string, r Conciliacion) (string, error)
	ConfirmarImportacion(ctx context.Context, empresaID, id string) error

	// Contratos y cargos
	ListarContratos(ctx context.Context, empresaID string, f FiltrosContratos) (ListaContratos, error)
	ContratoPorNumero(ctx context.Context, empresaID, numero string) (Contrato, error)

	// Reparto de la cartera por persona (mig 0132)
	ListarGestores(ctx context.Context, empresaID, desde, hasta string, tolPromesa, diasSinGestionar int) ([]Gestor, int, error)
	ListarVendedores(ctx context.Context, empresaID, desde, hasta string, f FiltrosVendedores) (ReporteVendedores, error)
	HistorialDeVendedor(ctx context.Context, empresaID, nombre, desde, hasta string) (HistorialVendedor, error)

	// Las categorías de vendedor y sus metas (mig 0150). Meta vacía = informativo.
	ListarCategoriasVendedor(ctx context.Context, empresaID string) ([]CategoriaVendedor, error)
	CrearCategoriaVendedor(ctx context.Context, empresaID, nombre string, orden int) (string, error)
	AsignarCategoria(ctx context.Context, empresaID, vendedorID, catID string) error

	// El arrastre (mig 0151): lo que las ventas de meses anteriores le siguen pagando.
	ArrastreDeVendedor(ctx context.Context, empresaID, vendedorID, desde, hasta string, pct decimal.Decimal, cuotas int) (ArrastreDelVendedor, error)
	ReglaDelVendedor(ctx context.Context, empresaID, vendedorID string) (decimal.Decimal, int, string, error)
	GuardarReglaCategoria(ctx context.Context, empresaID, catID string, pct *decimal.Decimal, cuotas *int) error
	GuardarExcepcionVendedor(ctx context.Context, empresaID, vendedorID string, pct *decimal.Decimal) error

	// El motor de indicadores configurable (mig 0154).
	IndicadoresDe(ctx context.Context, empresaID string, soloActivos bool) ([]Indicador, error)
	CrearIndicador(ctx context.Context, empresaID string, i Indicador) (string, error)
	ActualizarIndicador(ctx context.Context, empresaID, id string, i Indicador) error
	BorrarIndicador(ctx context.Context, empresaID, id string) error
	MetasDeclaradasDe(ctx context.Context, empresaID string) (MetasDeclaradas, error)
	GuardarMeta(ctx context.Context, empresaID, indicadorID, categoriaID, vendedorID string, valor *decimal.Decimal) error

	// La salida del vendedor (mig 0154).
	MarcarSalidaVendedor(ctx context.Context, empresaID, vendedorID, fecha string) error
	ReactivarVendedor(ctx context.Context, empresaID, vendedorID string) error
	SalidaDelVendedor(ctx context.Context, empresaID, vendedorID string) (string, error)
	HastaEfectivoDe(ctx context.Context, empresaID, vendedorID, hasta string) (string, string, error)
	EfectividadDeGestores(ctx context.Context, empresaID, periodo string) (ReporteEfectividad, error)
	UltimoMesConPagos(ctx context.Context, empresaID string) (string, error)
	ConciliacionDelMes(ctx context.Context, empresaID, periodo string) (ConciliacionMes, error)
	UniversoDeContratos(ctx context.Context, empresaID, periodo string) (UniversoContratos, error)
	EfectividadPorTramo(ctx context.Context, empresaID, periodo string) ([]EfectividadTramo, error)
	RollRateDelMes(ctx context.Context, empresaID, periodo string) (ResumenRollRate, error)
	CarteraMedidaDelMes(ctx context.Context, empresaID, periodo, gestorID string) ([]FilaCarteraMedida, error)
	HayCobrosEnElPeriodo(ctx context.Context, empresaID, desde, hasta string) (bool, error)
	HayGestionesEnElPeriodo(ctx context.Context, empresaID, desde, hasta string) (bool, error)
	GuardarPlazoCredito(ctx context.Context, empresaID, asociacionID string, dias int) error
	GuardarEncargadoDeAsociacion(ctx context.Context, empresaID, asociacionID, gestorID string) (int, error)
	GuardarGestor(ctx context.Context, empresaID, id, nombre, usuarioID string, activo bool) (Gestor, error)
	AsignarGestorPorFiltro(ctx context.Context, empresaID string, f FiltrosContratos, gestorID, usuarioID string) (int, error)
	AsignarGestorAContratos(ctx context.Context, empresaID string, numeros []string, gestorID, usuarioID string) (int, error)
	GestorDelUsuario(ctx context.Context, empresaID, usuarioID string) (string, error)
	UsuariosDeLaEmpresa(ctx context.Context, empresaID string) ([]UsuarioRef, error)
	// CorregirContrato arregla los datos que dejaron al contrato fuera de la generación de cargos
	// y vuelve a DERIVAR la marca de revisión (nadie la desmarca a mano).
	CorregirContrato(ctx context.Context, empresaID, contratoID string, cambios map[string]any) (Contrato, error)
	// ModalidadExiste valida contra el catálogo de la empresa, que es editable.
	ModalidadExiste(ctx context.Context, empresaID, modalidadID string) (bool, error)
	CargosDeContrato(ctx context.Context, empresaID, contratoID string, soloAbiertos bool) ([]Cargo, error)
	// ContratosParaGenerar trae lo mínimo para correr el generador sobre toda la cartera.
	ContratosParaGenerar(ctx context.Context, empresaID string, sedeIDs []string) ([]ContratoGenerable, error)
	// InsertarCargos es idempotente: ON CONFLICT (contrato_id, periodo) DO NOTHING.
	InsertarCargos(ctx context.Context, empresaID string, cargos []CargoAInsertar) (int, error)
	// Rehacer los cargos generados cuando la cartera se corrige. El borrado solo saca lo que no
	// tiene pagos, notas ni factura: ver el guardarraíl en repository_regenerar.go.
	PlanDeRegeneracion(ctx context.Context, empresaID string) (RegeneracionPlan, error)
	BorrarCargosRegenerables(ctx context.Context, empresaID string) (int, error)

	// Cobros (fase 2). Registrar aplica en la MISMA transacción; reversar devuelve los
	// cargos a su saldo con la antigüedad original.
	RegistrarCobro(ctx context.Context, empresaID string, in CobroInput, usuarioID string) (CobroRegistrado, error)
	// RegistrarCobrosEnLote: el camino de la importación. Hace el mismo trabajo que
	// RegistrarCobro con unas once consultas por lote en vez de diez por fila.
	RegistrarCobrosEnLote(ctx context.Context, empresaID string, entradas []CobroInput, usuarioID string) (ResultadoLote, error)
	DiagnosticarSinIdentificar(ctx context.Context, empresaID string) (DiagnosticoSinIdentificar, error)
	ComoVaLoColocadoDe(ctx context.Context, empresaID, nombre, desde, hasta string) (ComoVaLoColocado, error)
	ComisionesDelPeriodoDe(ctx context.Context, empresaID, desde, hasta string) (ComisionesDelPeriodo, error)
	CatalogoDeVendedores(ctx context.Context, empresaID string) ([]VendedorDelCatalogo, error)
	VentasDelTramo(ctx context.Context, empresaID, nombre, desde, hasta string, cuotas, topeCuotas, tope int) ([]VentaDelTramo, error)
	ComisionesDeAsociaciones(ctx context.Context, empresaID string) ([]AsociacionConComision, error)
	ComisionesDeGestoresDe(ctx context.Context, empresaID, desde, hasta, pct string) (ComisionesDeGestores, error)
	ComisionDetalladaDe(ctx context.Context, empresaID, vendedorID, desde, hasta string, pct decimal.Decimal, cuotas int) (ComisionDetallada, error)
	PlanDeReaplicacion(ctx context.Context, empresaID string) (PlanReaplicacion, error)
	ReaplicarSaldoAFavor(ctx context.Context, empresaID string) (ReaplicacionHecha, error)
	GuardarComisionAsociacion(ctx context.Context, empresaID, asociacionID, comision string) error
	AsignarCategoriaEnLote(ctx context.Context, empresaID, catID string, vendedorIDs []string) (int, error)
	ReversarCobro(ctx context.Context, empresaID, cobroID, motivo, usuarioID string) error
	IdentificarCobro(ctx context.Context, empresaID, cobroID, numeroContrato, usuarioID string) (CobroRegistrado, error)
	ListarCobros(ctx context.Context, empresaID string, f FiltrosCobros) (ListaCobros, error)
	// PanoramaAsociaciones cruza los cargos que vencen contra los cobros que llegaron, por
	// asociación: es lo que separa «el cliente no pagó» de «la asociación no envió planilla».
	PanoramaAsociaciones(ctx context.Context, empresaID, periodo string, tolerancia decimal.Decimal) (PanoramaAsociaciones, error)

	// Gestión de cobro (fase 3). La cola se ordena por valor esperado y el cumplimiento de
	// las promesas se deriva de los cobros; de ahí los dos parámetros.
	ColaDeCobro(ctx context.Context, empresaID string, f FiltrosCola, p ParametrosCola) (ListaCola, error)
	CatalogosGestion(ctx context.Context, empresaID string) (CatalogosGestion, error)
	RegistrarGestion(ctx context.Context, empresaID string, in GestionInput, usuarioID string) (GestionRegistrada, error)
	GestionesDeContrato(ctx context.Context, empresaID, contratoID string, tolPromesa int) ([]GestionFila, error)

	// Planillas de asociación: el tercer contraste contra el depósito bancario. El monto NO
	// se captura: sale del movimiento que ya está en Bancos y que el operador vincula.
	AbrirPlanilla(ctx context.Context, empresaID, asociacionID, periodo, referencia, nota, usuarioID string) (string, error)
	VincularDeposito(ctx context.Context, empresaID, planillaID, movimientoID, usuarioID string) error
	DesvincularDeposito(ctx context.Context, empresaID, planillaID, movimientoID string) error
	CandidatosDeposito(ctx context.Context, empresaID, planillaID string, margenDias int) ([]CandidatoDeposito, error)
	PlanillaDeAsociacion(ctx context.Context, empresaID, asociacionID, periodo string, tolerancia decimal.Decimal) (PlanillaDetalle, error)
	DatosDePlanilla(ctx context.Context, empresaID, planillaID string) (asociacionID, periodo string, err error)

	// Notas de crédito: bajar deuda sin que entre plata. Se aplican con el MISMO motor FIFO
	// que los cobros, así que todo lo que deriva el saldo las toma en cuenta sin cambios.
	EmitirNotaCredito(ctx context.Context, empresaID string, in NotaCreditoInput, usuarioID string) (NotaCredito, error)
	AnularNotaCredito(ctx context.Context, empresaID, notaID, motivo, usuarioID string) error
	NotaCredito(ctx context.Context, empresaID, notaID string) (NotaCredito, error)
	ListarNotas(ctx context.Context, empresaID string, f FiltrosNotas) (ListaNotas, error)

	// Suspensión por mora: 18 MESES de mora, o su equivalencia en cuotas según la modalidad.
	// El contador se deriva de los cargos; el corte lo autoriza una persona, no el sistema.
	EstadoDeSuspension(ctx context.Context, empresaID, numero string, topeMeses int) (EstadoSuspension, error)
	Suspender(ctx context.Context, empresaID, numero, motivo, usuarioID string, topeMeses int) (EstadoSuspension, error)
	Reactivar(ctx context.Context, empresaID, numero, motivo, usuarioID string, topeMeses int) (EstadoSuspension, error)

	// Arreglos de pago: un plan ENCIMA de la deuda, sin reescribir los cargos. El cumplimiento
	// se deriva de los cobros; quebrarlo lo decide el supervisor de piso.
	PactarArreglo(ctx context.Context, empresaID string, in ArregloInput, esExcepcion bool, usuarioID string, topeMeses int) (Arreglo, error)
	ArregloPorID(ctx context.Context, empresaID, id string, tol int) (Arreglo, error)
	ListarArreglos(ctx context.Context, empresaID string, f FiltrosArreglos, tol int) (ListaArreglos, error)
	CerrarArreglo(ctx context.Context, empresaID, id, motivo, usuarioID string, quebrar bool, tol int) (Arreglo, error)

	// Contacto preventivo: el universo que la cola excluye a propósito.
	ListaPreventiva(ctx context.Context, empresaID string, f FiltrosPreventivo, dias, diasTarjeta int) (ListaPreventiva, error)

	// Configuración del módulo: parámetros, tramos, factores, sedes y la frontera de datos.
	// Sin esto todo eso solo se podía cambiar con un UPDATE a mano en la base.
	ConfigCxC(ctx context.Context, empresaID string) (ConfigCxC, error)
	GuardarParametros(ctx context.Context, empresaID string, valores map[string]string, usuarioID string) (int, error)
	ActualizarTramo(ctx context.Context, empresaID, codigo string, c CambioTramo) error
	ActualizarFormaPago(ctx context.Context, empresaID, id string, factor *string, activa *bool, descuento *string, diasArranque *int) error
	CrearSede(ctx context.Context, empresaID, nombre, razonSocial, plaza string) (SedeConfig, error)
	ActualizarSede(ctx context.Context, empresaID, id string, nombre *string, activa *bool) error
	AsignarSedes(ctx context.Context, empresaID, usuarioID string, sedeIDs []string) error
}

// Resolucion son los identificadores del catálogo que hicieron falta para una
// importación, y los que hubo que crear. Se muestra en la previsualización: el usuario
// ve qué sedes y asociaciones nuevas van a nacer ANTES de confirmar.
type Resolucion struct {
	Sedes        map[string]string `json:"sedes"`        // nombre → id
	Modalidades  map[string]string `json:"modalidades"`  // nombre → id
	FormasPago   map[string]string `json:"formas_pago"`  // nombre → id
	Asociaciones map[string]string `json:"asociaciones"` // nombre → id
	// Gestores: quién cobra. Catálogo igual que los otros (mig 0132); el archivo lo alimenta
	// con la columna «Gestor» y el supervisor lo corrige después.
	Gestores map[string]string `json:"gestores"` // nombre → id
	// Vendedores: quién VENDIÓ, que no es quien cobra (mig 0148). Mismo trato que el gestor:
	// el archivo alimenta el catálogo y el nombre crudo queda igual en el contrato.
	Vendedores map[string]string `json:"vendedores"` // nombre → id
	// Nuevas: las entradas que NO existían y se crearían.
	SedesNuevas        []string `json:"sedes_nuevas"`
	AsociacionesNuevas []string `json:"asociaciones_nuevas"`
	ModalidadesNuevas  []string `json:"modalidades_desconocidas"`
	FormasPagoNuevas   []string `json:"formas_pago_desconocidas"`
	GestoresNuevos     []string `json:"gestores_nuevos"`
	VendedoresNuevos   []string `json:"vendedores_nuevos"`
}

// Aplicado es el resultado de escribir los contratos.
type Aplicado struct {
	Nuevos       int `json:"nuevos"`
	Actualizados int `json:"actualizados"`
}

// ContratoGenerable es lo que el generador necesita de cada contrato.
type ContratoGenerable struct {
	ID          string
	Numero      string
	PrimerCobro string
	// ProximoPago: hasta dónde está al día el cliente, según el archivo de cartera. Es el PISO
	// de la generación — no se crean cargos de períodos anteriores a esta fecha. "" = el archivo
	// no la traía y entonces manda la de primer cobro, como antes.
	ProximoPago string
	DiaPago     int
	Cuota       decimal.Decimal
	MesesCiclo  int
	Quincenal   bool
	// PlazoCreditoDias: el crédito de la asociación que cobra este contrato (0 = ninguna, o contado).
	// Sale del catálogo de asociaciones y no del contrato: el plazo lo concede la asociación.
	PlazoCreditoDias int
	// Motivo: por qué este contrato NO puede generar cargos ("" = sí puede).
	//
	// Lo resuelve el SQL y viaja en la fila en vez de filtrarse en el WHERE. Es a propósito: antes
	// la consulta descartaba los contratos malos y el mapa `Excluidos` del plan —que existe justo
	// para que «un contrato que nunca cobra no pase inadvertido»— llegaba SIEMPRE vacío. Con
	// 12.231 contratos cargados, 2.452 quedaban afuera y la vista previa decía «9.779 contratos»
	// sin una palabra sobre el resto.
	Motivo string
}

// CargoAInsertar es un cargo listo para escribirse.
type CargoAInsertar struct {
	ContratoID string
	Periodo    string
	VenceEn    string
	Monto      decimal.Decimal
	Origen     string
}

type pgRepository struct{ pool *pgxpool.Pool }

// NewRepository construye el repositorio PostgreSQL de CxC.
func NewRepository(pool *pgxpool.Pool) Repository { return &pgRepository{pool: pool} }

// ---- Catálogos ----

// Catalogos arma los selectores de la cartera CON EL CONTEO DENTRO DE LO QUE SE ESTÁ VIENDO.
//
// LO QUE ESTABA MAL (23-dic-2026, reportado por la Jefatura: «quería ver lo que tiene Yescas de
// su cartera pero los datos están predefinidos»): los conteos se calculaban sobre TODA la
// empresa, pasara lo que pasara con los filtros. Con la cartera de una gestora a la vista —8.197
// contratos— el selector ofrecía «Descuento por Asociación Solidarista (4 748)» cuando ella
// tenía 3. El número no era un adorno: era la respuesta a «¿qué tiene esta persona?», y estaba
// contestando otra pregunta.
//
// Cada dimensión se cuenta aplicando todos los filtros MENOS EL SUYO. Si se contara también el
// propio, al elegir «Débito Automático» las demás formas de pago mostrarían 0 y no se podría
// cambiar de opción sin borrar el filtro primero.
//
// Con los filtros vacíos devuelve exactamente lo de antes, que es lo que piden las otras
// pantallas (Cobros, Cola, Preventivo).
func (r *pgRepository) Catalogos(ctx context.Context, empresaID string, f FiltrosContratos) (Catalogos, error) {
	out := Catalogos{
		Sedes: []ItemCatalogo{}, Modalidades: []ItemCatalogo{},
		FormasPago: []ItemCatalogo{}, Asociaciones: []ItemCatalogo{}, Tramos: []Tramo{},
		TiposServicio: []ItemCatalogo{}, AniosProximoPago: []AnioConteo{},
		Gestores: []ItemCatalogo{},
	}
	// `sinLaPropia` devuelve los filtros con una dimensión anulada: la que se está contando.
	hoy := "(now() AT TIME ZONE 'America/Costa_Rica')::date"
	join := strings.ReplaceAll(saldoPorContrato, "$HOY", hoy)
	conteoDe := func(campo string, quitar func(*FiltrosContratos)) (string, []any) {
		g := f
		quitar(&g)
		where, args := condicionesContratos(empresaID, g)
		where, args = condicionesDeSaldo(where, g, args)
		return fmt.Sprintf(`SELECT c.%s::text AS k, count(*)::int AS n
			FROM contrato_cxc c%s WHERE %s GROUP BY 1`, campo, join, where), args
	}
	type spec struct {
		tabla   string
		columna string
		dest    *[]ItemCatalogo
		activo  string
		quitar  func(*FiltrosContratos)
	}
	for _, sp := range []spec{
		{"cxc_sede", "sede_id", &out.Sedes, "activa", func(g *FiltrosContratos) { g.SedeID = "" }},
		{"cxc_modalidad", "modalidad_id", &out.Modalidades, "activa", func(g *FiltrosContratos) { g.ModalidadID = "" }},
		{"cxc_forma_pago", "forma_pago_id", &out.FormasPago, "activa", func(g *FiltrosContratos) { g.FormaPagoID = "" }},
		{"cxc_asociacion", "asociacion_id", &out.Asociaciones, "activa", func(g *FiltrosContratos) { g.AsociacionID = "" }},
	} {
		sub, args := conteoDe(sp.columna, sp.quitar)
		q := fmt.Sprintf(`
			SELECT cat.id::text, cat.nombre, COALESCE(x.n, 0)
			FROM %s cat
			LEFT JOIN (%s) x ON x.k = cat.id::text
			WHERE cat.empresa_id = $1::uuid AND cat.%s = true
			ORDER BY cat.nombre`, sp.tabla, sub, sp.activo)
		rows, err := r.pool.Query(ctx, q, args...)
		if err != nil {
			return Catalogos{}, fmt.Errorf("cxc: catálogo %s: %w", sp.tabla, err)
		}
		for rows.Next() {
			var it ItemCatalogo
			if err := rows.Scan(&it.ID, &it.Nombre, &it.Contratos); err != nil {
				rows.Close()
				return Catalogos{}, fmt.Errorf("cxc: scan %s: %w", sp.tabla, err)
			}
			*sp.dest = append(*sp.dest, it)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return Catalogos{}, err
		}
	}
	// LOS TIPOS DE SERVICIO no son una tabla: son el texto que trae cada contrato del archivo.
	// Se listan los distintos que hay cargados, con su conteo DENTRO DEL FILTRO, para que el
	// selector ofrezca exactamente lo que existe y no una lista inventada.
	gTipos := f
	gTipos.TipoServicio = ""
	whereT, argsT := condicionesContratos(empresaID, gTipos)
	whereT, argsT = condicionesDeSaldo(whereT, gTipos, argsT)
	filas, err := r.pool.Query(ctx, `
		SELECT c.tipo_servicio, count(*)::int
		FROM contrato_cxc c`+join+`
		WHERE `+whereT+` AND COALESCE(c.tipo_servicio,'') <> ''
		GROUP BY c.tipo_servicio ORDER BY c.tipo_servicio`, argsT...)
	if err != nil {
		return Catalogos{}, fmt.Errorf("cxc: tipos de servicio: %w", err)
	}
	for filas.Next() {
		var it ItemCatalogo
		if err := filas.Scan(&it.Nombre, &it.Contratos); err != nil {
			filas.Close()
			return Catalogos{}, fmt.Errorf("cxc: scan tipo de servicio: %w", err)
		}
		// Sin tabla detrás no hay id: el propio nombre es la clave, y es lo que viaja al filtro.
		it.ID = it.Nombre
		out.TiposServicio = append(out.TiposServicio, it)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return Catalogos{}, err
	}

	// LOS AÑOS que de verdad aparecen en «hasta cuándo está pagado». Se listan los que hay y no
	// un rango armado desde el reloj: un selector con años vacíos esconde los que sí tienen
	// contratos y ofrece los que no (ya pasó en Bancos con el cap de meses). El mes se anula
	// junto con el año: los dos selectores trabajan en pareja, y contar los años «de marzo»
	// escondería los años que solo tienen otros meses.
	gAnios := f
	gAnios.ProximoPagoAnio, gAnios.ProximoPagoMes = 0, 0
	whereA, argsA := condicionesContratos(empresaID, gAnios)
	whereA, argsA = condicionesDeSaldo(whereA, gAnios, argsA)
	anios, err := r.pool.Query(ctx, `
		SELECT EXTRACT(year FROM c.fecha_proximo_pago)::int AS anio, count(*)::int
		FROM contrato_cxc c`+join+`
		WHERE `+whereA+` AND c.fecha_proximo_pago IS NOT NULL
		GROUP BY 1 ORDER BY 1`, argsA...)
	if err != nil {
		return Catalogos{}, fmt.Errorf("cxc: años de próximo pago: %w", err)
	}
	for anios.Next() {
		var a AnioConteo
		if err := anios.Scan(&a.Anio, &a.Contratos); err != nil {
			anios.Close()
			return Catalogos{}, fmt.Errorf("cxc: scan año: %w", err)
		}
		out.AniosProximoPago = append(out.AniosProximoPago, a)
	}
	anios.Close()
	if err := anios.Err(); err != nil {
		return Catalogos{}, err
	}

	// LOS GESTORES, con su conteo dentro del filtro. Se anulan las dos caras de la dimensión
	// —el gestor elegido y «sin asignar»—, porque son el mismo selector: si no, al tener a una
	// persona puesta las demás saldrían en 0 y no se podría pasar de una a otra.
	gGestor := f
	gGestor.GestorID, gGestor.SinGestor = "", false
	whereG, argsG := condicionesContratos(empresaID, gGestor)
	whereG, argsG = condicionesDeSaldo(whereG, gGestor, argsG)
	qg := `
		SELECT cat.id::text, cat.nombre, COALESCE(x.n, 0)
		FROM cxc_gestor cat
		LEFT JOIN (
			SELECT c.gestor_id::text AS k, count(*)::int AS n
			FROM contrato_cxc c` + join + `
			WHERE ` + whereG + ` AND c.gestor_id IS NOT NULL
			GROUP BY 1
		) x ON x.k = cat.id::text
		WHERE cat.empresa_id = $1::uuid
		ORDER BY cat.nombre`
	gs, err := r.pool.Query(ctx, qg, argsG...)
	if err != nil {
		return Catalogos{}, fmt.Errorf("cxc: gestores del catálogo: %w", err)
	}
	for gs.Next() {
		var it ItemCatalogo
		if err := gs.Scan(&it.ID, &it.Nombre, &it.Contratos); err != nil {
			gs.Close()
			return Catalogos{}, fmt.Errorf("cxc: scan gestor: %w", err)
		}
		out.Gestores = append(out.Gestores, it)
	}
	gs.Close()
	if err := gs.Err(); err != nil {
		return Catalogos{}, err
	}
	// Y «Sin asignar», que es una opción más del mismo selector.
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*)::int FROM contrato_cxc c`+join+`
		 WHERE `+whereG+` AND c.gestor_id IS NULL`, argsG...).Scan(&out.SinGestor); err != nil {
		return Catalogos{}, fmt.Errorf("cxc: sin gestor: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT codigo, etiqueta, dias_min, dias_max, prob_recuperacion
		FROM cxc_tramo WHERE empresa_id = $1::uuid ORDER BY orden`, empresaID)
	if err != nil {
		return Catalogos{}, fmt.Errorf("cxc: tramos: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t Tramo
		var prob decimal.Decimal
		if err := rows.Scan(&t.Codigo, &t.Etiqueta, &t.DiasMin, &t.DiasMax, &prob); err != nil {
			return Catalogos{}, fmt.Errorf("cxc: scan tramo: %w", err)
		}
		t.Prob = prob.String()
		out.Tramos = append(out.Tramos, t)
	}
	return out, rows.Err()
}

func (r *pgRepository) Parametros(ctx context.Context, empresaID string) (map[string]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT clave, valor FROM cxc_parametro WHERE empresa_id = $1::uuid`, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: parámetros: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (r *pgRepository) TramoDe(ctx context.Context, empresaID string, dias int) (Tramo, error) {
	var t Tramo
	var prob decimal.Decimal
	err := r.pool.QueryRow(ctx, `
		SELECT codigo, etiqueta, dias_min, dias_max, prob_recuperacion
		FROM cxc_tramo
		WHERE empresa_id = $1::uuid AND $2::int BETWEEN dias_min AND dias_max
		LIMIT 1`, empresaID, dias).Scan(&t.Codigo, &t.Etiqueta, &t.DiasMin, &t.DiasMax, &prob)
	if err != nil {
		return Tramo{}, fmt.Errorf("cxc: tramo de %d días: %w", dias, err)
	}
	t.Prob = prob.String()
	return t, nil
}

func (r *pgRepository) SedesDeUsuario(ctx context.Context, empresaID, usuarioID string) ([]string, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT sede_id::text FROM cxc_usuario_sede WHERE empresa_id = $1::uuid AND usuario_id = $2::uuid`,
		empresaID, usuarioID)
	if err != nil {
		return nil, fmt.Errorf("cxc: sedes del usuario: %w", err)
	}
	defer rows.Close()
	// Se devuelve una lista NO nil aunque esté vacía: vacía significa «no ve nada», que
	// es distinto de nil («ve todo»). Confundirlas filtraría la cartera completa.
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ---- Importación ----

// ResolverCatalogo mira qué nombres del archivo ya existen en el catálogo de la empresa
// y cuáles habría que crear. NO escribe nada: es para la previsualización.
func (r *pgRepository) ResolverCatalogo(ctx context.Context, empresaID string, filas []FilaContrato) (Resolucion, error) {
	res := Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
		Gestores: map[string]string{}, Vendedores: map[string]string{},
	}
	// Nombres distintos que trae el archivo.
	sedes, modalidades, formas, asociaciones := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	gestores := map[string]bool{}
	vendedores := map[string]bool{}
	for _, f := range filas {
		if n := nombreSede(f); n != "" {
			sedes[n] = true
		}
		if f.Modalidad != "" {
			modalidades[f.Modalidad] = true
		}
		if f.FormaPago != "" {
			formas[f.FormaPago] = true
		}
		if f.Asociacion != "" {
			asociaciones[f.Asociacion] = true
		}
		if f.GestorOrigen != "" {
			gestores[f.GestorOrigen] = true
		}
		if f.VendedorOrigen != "" {
			vendedores[f.VendedorOrigen] = true
		}
	}
	cargar := func(tabla string, nombres map[string]bool, dest map[string]string, nuevas *[]string) error {
		if len(nombres) == 0 {
			return nil
		}
		lista := claves(nombres)
		q := fmt.Sprintf(`SELECT nombre, id::text FROM %s WHERE empresa_id = $1::uuid AND lower(nombre) = ANY($2::text[])`, tabla)
		enMinuscula := make([]string, len(lista))
		for i, n := range lista {
			enMinuscula[i] = strings.ToLower(n)
		}
		rows, err := r.pool.Query(ctx, q, empresaID, enMinuscula)
		if err != nil {
			return fmt.Errorf("cxc: resolver %s: %w", tabla, err)
		}
		defer rows.Close()
		encontrados := map[string]string{}
		for rows.Next() {
			var nombre, id string
			if err := rows.Scan(&nombre, &id); err != nil {
				return err
			}
			encontrados[strings.ToLower(nombre)] = id
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, n := range lista {
			if id, ok := encontrados[strings.ToLower(n)]; ok {
				dest[n] = id
			} else {
				*nuevas = append(*nuevas, n)
			}
		}
		return nil
	}
	if err := cargar("cxc_sede", sedes, res.Sedes, &res.SedesNuevas); err != nil {
		return Resolucion{}, err
	}
	if err := cargar("cxc_modalidad", modalidades, res.Modalidades, &res.ModalidadesNuevas); err != nil {
		return Resolucion{}, err
	}
	if err := cargar("cxc_forma_pago", formas, res.FormasPago, &res.FormasPagoNuevas); err != nil {
		return Resolucion{}, err
	}
	if err := cargar("cxc_asociacion", asociaciones, res.Asociaciones, &res.AsociacionesNuevas); err != nil {
		return Resolucion{}, err
	}
	if err := cargar("cxc_gestor", gestores, res.Gestores, &res.GestoresNuevos); err != nil {
		return Resolucion{}, err
	}
	if err := cargar("cxc_vendedor", vendedores, res.Vendedores, &res.VendedoresNuevos); err != nil {
		return Resolucion{}, err
	}
	return res, nil
}

// GuardarContratos escribe la cartera en UNA transacción: o entra el archivo completo o
// no entra nada. A medio importar 70 000 contratos, dejar la mitad sería peor que fallar.
//
// Las sedes y asociaciones que no existían se CREAN (son nombres del negocio, no
// catálogos cerrados). Las modalidades y formas de pago desconocidas NO se crean: son
// las que gobiernan el ciclo de cobro y el factor de recuperación, así que la fila queda
// en revisión y alguien decide a qué modalidad equivale.
func (r *pgRepository) GuardarContratos(ctx context.Context, empresaID string, filas []FilaContrato, res Resolucion) (Aplicado, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Aplicado{}, fmt.Errorf("cxc: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	crear := func(tabla, nombre string, extra map[string]any) (string, error) {
		cols := []string{"empresa_id", "nombre"}
		vals := []any{empresaID, nombre}
		ph := []string{"$1::uuid", "$2"}
		for k, v := range extra {
			cols = append(cols, k)
			vals = append(vals, v)
			ph = append(ph, fmt.Sprintf("$%d", len(vals)))
		}
		q := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)
			ON CONFLICT (empresa_id, nombre) DO UPDATE SET nombre = EXCLUDED.nombre
			RETURNING id::text`, tabla, strings.Join(cols, ", "), strings.Join(ph, ", "))
		var id string
		if err := tx.QueryRow(ctx, q, vals...).Scan(&id); err != nil {
			return "", fmt.Errorf("cxc: crear %s %q: %w", tabla, nombre, err)
		}
		return id, nil
	}

	// Sedes nuevas: se crean con su razón social y plaza ya separadas.
	for _, n := range res.SedesNuevas {
		var razon, plaza string
		for _, f := range filas {
			if nombreSede(f) == n {
				razon, plaza = f.RazonSocial, f.Plaza
				break
			}
		}
		id, err := crear("cxc_sede", n, map[string]any{"razon_social": razon, "plaza": plaza})
		if err != nil {
			return Aplicado{}, err
		}
		res.Sedes[n] = id
	}
	for _, n := range res.AsociacionesNuevas {
		id, err := crear("cxc_asociacion", n, nil)
		if err != nil {
			return Aplicado{}, err
		}
		res.Asociaciones[n] = id
	}
	// Un gestor nuevo es SOLO UN NOMBRE: no trae cuenta ni permisos, así que crearlo no le da
	// acceso a nadie. Por eso puede nacer del archivo, igual que una sede.
	for _, n := range res.GestoresNuevos {
		id, err := crear("cxc_gestor", n, nil)
		if err != nil {
			return Aplicado{}, err
		}
		res.Gestores[n] = id
	}
	// Un vendedor nuevo es SOLO UN NOMBRE, igual que un gestor: no trae cuenta ni permisos.
	for _, n := range res.VendedoresNuevos {
		id, err := crear("cxc_vendedor", n, nil)
		if err != nil {
			return Aplicado{}, err
		}
		res.Vendedores[n] = id
	}

	var out Aplicado
	const upsert = `
		INSERT INTO contrato_cxc (
			empresa_id, numero, sede_id, cliente_nombre, documento, telefonos, correos,
			servicio, tipo_servicio, modalidad_id, forma_pago_id, asociacion_id,
			dia_pago, cuota_vigente, fecha_inicial, fecha_primer_cobro, tarjeta_vence,
			score_origen, estado_origen, morosidad_origen, dias_vencidos_origen, saldo_origen,
			revision_pendiente, revision_motivo, fecha_proximo_pago, gestor_origen, gestor_id,
			vendedor_origen, vendedor_id
		) VALUES (
			$1::uuid, $2, NULLIF($3,'')::uuid, $4, $5, $6, $7,
			$8, $9, NULLIF($10,'')::uuid, NULLIF($11,'')::uuid, NULLIF($12,'')::uuid,
			NULLIF($13,'')::smallint, $14::numeric, NULLIF($15,'')::date, NULLIF($16,'')::date, NULLIF($17,'')::date,
			NULLIF($18,'')::int, $19, $20, NULLIF($21,'')::int, NULLIF($22,'')::numeric,
			$23, $24, NULLIF($25,'')::date, $26,
			-- EL GESTOR DE UN CONTRATO NUEVO: manda el archivo ($27); si viene sin gestor y el
			-- contrato entra por una asociación, queda a nombre del encargado de esa asociación.
			-- Es la regla del negocio para las ventas nuevas de asociación, y evita que cada una
			-- nazca sin dueño. Solo aplica al INSERT: en el UPDATE de abajo manda lo que ya había.
			COALESCE(
				NULLIF($27,'')::uuid,
				(SELECT a.gestor_id FROM cxc_asociacion a WHERE a.id = NULLIF($12,'')::uuid)
			),
			-- El vendedor NO hereda de la asociación: a diferencia del cobro, que se reparte
			-- por cartera, una venta la hizo una persona concreta o no la hizo nadie.
			-- Inventarle un vendedor a un contrato sería atribuirle a alguien una venta
			-- que quizá no hizo.
			$28, NULLIF($29,'')::uuid
		)
		ON CONFLICT (empresa_id, numero) DO UPDATE SET
			-- UN CAMPO QUE EL ARCHIVO NO TRAE NO BORRA EL QUE YA HABÍA.
			--
			-- El archivo de cartera se reimporta todas las semanas y no siempre llega completo:
			-- a veces es un recorte con las columnas que cambiaron. Con «= EXCLUDED» a secas,
			-- una columna ausente llegaba vacía y PISABA el dato bueno. Medido antes del
			-- arreglo: 12.231 teléfonos y 11.513 correos se habrían borrado con un archivo que
			-- no los trajera.
			--
			-- NULLIF del vacío lo convierte en NULL y el COALESCE conserva lo anterior. Un
			-- dato se cambia escribiéndolo distinto, nunca dejándolo en blanco.
			sede_id = COALESCE(EXCLUDED.sede_id, contrato_cxc.sede_id),
			cliente_nombre = COALESCE(NULLIF(EXCLUDED.cliente_nombre,''), contrato_cxc.cliente_nombre),
			documento = COALESCE(NULLIF(EXCLUDED.documento,''), contrato_cxc.documento),
			telefonos = COALESCE(NULLIF(EXCLUDED.telefonos,''), contrato_cxc.telefonos),
			correos = COALESCE(NULLIF(EXCLUDED.correos,''), contrato_cxc.correos),
			servicio = COALESCE(NULLIF(EXCLUDED.servicio,''), contrato_cxc.servicio),
			tipo_servicio = COALESCE(NULLIF(EXCLUDED.tipo_servicio,''), contrato_cxc.tipo_servicio),
			modalidad_id = COALESCE(EXCLUDED.modalidad_id, contrato_cxc.modalidad_id),
			forma_pago_id = COALESCE(EXCLUDED.forma_pago_id, contrato_cxc.forma_pago_id),
			asociacion_id = COALESCE(EXCLUDED.asociacion_id, contrato_cxc.asociacion_id),
			dia_pago = COALESCE(EXCLUDED.dia_pago, contrato_cxc.dia_pago),
			-- LA CUOTA EN CERO NO PISA UNA CUOTA BUENA.
			--
			-- El lector deja la cuota en 0 cuando no la entiende o viene negativa, y la marca
			-- con su motivo. Si ese 0 llegara a la tabla, el contrato dejaría de generar cargos
			-- para siempre: la deuda no se vería mal, se volvería INVISIBLE. Son 32.900
			-- contratos con cuota buena hoy, y cualquiera podría quedar en cero por una celda
			-- mal escrita en una reimportación.
			cuota_vigente = CASE WHEN EXCLUDED.cuota_vigente > 0
			                     THEN EXCLUDED.cuota_vigente ELSE contrato_cxc.cuota_vigente END,
			fecha_inicial = COALESCE(EXCLUDED.fecha_inicial, contrato_cxc.fecha_inicial),
			-- La fecha de primer cobro NO se sobreescribe con nulo: es el ancla del ciclo
			-- de cargos y perderla desalinearía todos los períodos del contrato.
			fecha_primer_cobro = COALESCE(EXCLUDED.fecha_primer_cobro, contrato_cxc.fecha_primer_cobro),
			-- El archivo nuevo manda cuando la TRAE: es el que dice hasta dónde pagó el cliente
			-- hoy, y esa fecha avanza con cada pago. Pero si el archivo no la trae, se conserva
			-- la que había: borrarla devolvería al contrato toda la deuda que ya había pagado,
			-- que es justo el problema de ₡1.042 millones que esta columna vino a arreglar.
			fecha_proximo_pago = COALESCE(EXCLUDED.fecha_proximo_pago, contrato_cxc.fecha_proximo_pago),
			tarjeta_vence = COALESCE(EXCLUDED.tarjeta_vence, contrato_cxc.tarjeta_vence),
			-- Las fotos del origen (riesgo, morosidad, saldo) también se conservan si el archivo
			-- no las trae: son el punto de comparación contra lo que calcula el sistema, y un
			-- recorte sin esas columnas dejaría a la cartera sin con qué contrastarse.
			score_origen = COALESCE(EXCLUDED.score_origen, contrato_cxc.score_origen),
			estado_origen = COALESCE(NULLIF(EXCLUDED.estado_origen,''), contrato_cxc.estado_origen),
			morosidad_origen = COALESCE(NULLIF(EXCLUDED.morosidad_origen,''), contrato_cxc.morosidad_origen),
			dias_vencidos_origen = COALESCE(EXCLUDED.dias_vencidos_origen, contrato_cxc.dias_vencidos_origen),
			saldo_origen = COALESCE(EXCLUDED.saldo_origen, contrato_cxc.saldo_origen),
			-- El gestor se CONSERVA si el archivo no lo trae: es la decisión de la Jefatura —una vez
			-- cargado se mantiene— y un recorte sin esa columna dejaría la cartera sin dueño otra vez.
			gestor_origen = COALESCE(NULLIF(EXCLUDED.gestor_origen,''), contrato_cxc.gestor_origen),
			-- LO QUE ASIGNÓ UNA PERSONA, EL ARCHIVO NO LO TOCA.
			--
			-- Decisión de la Jefatura: la reasignación la hace el supervisor y la importación no
			-- la pisa. La columna gestor_asignado_por con valor significa que alguien lo decidió a mano,
			-- y entonces este contrato ya no se mueve por archivo. Si nadie lo tocó, manda el
			-- archivo: el gestor entra, y cambia cuando cambia allá.
			--
			-- La columna gestor_origen SÍ se sigue actualizando arriba aunque la asignación esté
			-- congelada: es lo que deja ver que el sistema viejo dice otra cosa que el supervisor.
			gestor_id = CASE
				WHEN contrato_cxc.gestor_asignado_por IS NOT NULL THEN contrato_cxc.gestor_id
				ELSE COALESCE(EXCLUDED.gestor_id, contrato_cxc.gestor_id)
			END,
			-- Igual que el resto: lo que el archivo no trae no borra lo que ya estaba. Acá no hay
			-- excepción por asignación a mano como en gestor_id, porque todavía no existe
			-- ninguna pantalla para reasignar un vendedor: el archivo es la única fuente.
			vendedor_origen = COALESCE(NULLIF(EXCLUDED.vendedor_origen,''), contrato_cxc.vendedor_origen),
			vendedor_id = COALESCE(EXCLUDED.vendedor_id, contrato_cxc.vendedor_id),
			revision_pendiente = EXCLUDED.revision_pendiente,
			revision_motivo = EXCLUDED.revision_motivo,
			actualizado_en = now()
		RETURNING (xmax = 0) AS insertado`

	for _, f := range filas {
		motivos := strings.Join(f.Motivos, " · ")
		// Una modalidad desconocida deja el contrato sin ciclo: no se le pueden generar
		// cargos, así que entra marcado aunque el resto del dato esté perfecto.
		modID := res.Modalidades[f.Modalidad]
		if f.Modalidad != "" && modID == "" {
			motivos = agregarMotivo(motivos, "modalidad desconocida: "+f.Modalidad)
		}
		formaID := res.FormasPago[f.FormaPago]
		if f.FormaPago != "" && formaID == "" {
			motivos = agregarMotivo(motivos, "forma de pago desconocida: "+f.FormaPago)
		}
		// UNA CUOTA NEGATIVA NO PUEDE TUMBAR EL ARCHIVO ENTERO.
		//
		// `contrato_cxc.cuota_vigente` tiene CHECK (>= 0) —y con razón: una cuota negativa
		// generaría cargos negativos—. El lector ya marcaba la fila con «cuota en cero o
		// negativa», pero la pasaba igual al upsert, y como esto corre DENTRO de una
		// transacción, un solo contrato así abortaba la importación completa: 23.144 contratos
		// sin entrar por culpa de uno. Así salió el incidente 87CA1C (contrato CO139774).
		//
		// Entra en CERO, no se descarta: el contrato existe y su deuda existe, y hacerlo
		// desaparecer del sistema es peor que registrarlo marcado. Cero acá significa «sin cuota
		// válida» —no un dato inventado— y el motivo conserva el valor original para poder
		// corregirlo. Como `motivos` queda no vacío, el contrato nace con `revision_pendiente`
		// y nadie le genera cargos sin mirarlo antes.
		cuota := f.Cuota
		if cuota.Sign() < 0 {
			motivos = agregarMotivo(motivos,
				"cuota negativa en el archivo ("+f.Cuota.String()+"): entra en cero hasta que se corrija")
			cuota = decimal.Zero
		}
		var insertado bool
		err := tx.QueryRow(ctx, upsert,
			empresaID, f.Numero, res.Sedes[nombreSede(f)], f.Cliente, f.Documento, f.Telefonos, f.Correos,
			f.Servicio, f.TipoServicio, modID, formaID, res.Asociaciones[f.Asociacion],
			textoODefecto(f.DiaPago), cuota.String(), f.FechaInicial, f.PrimerCobro, f.TarjetaVence,
			punteroInt(f.ScoreOrigen), f.EstadoOrigen, f.MorosidadOrigen, punteroInt(f.DiasVencidosOrigen),
			punteroDecimal(f.SaldoOrigen), motivos != "", motivos, f.ProximoPago, f.GestorOrigen,
			res.Gestores[f.GestorOrigen],
			f.VendedorOrigen, res.Vendedores[f.VendedorOrigen],
		).Scan(&insertado)
		if err != nil {
			return Aplicado{}, fmt.Errorf("cxc: guardar contrato %s: %w", f.Numero, err)
		}
		if insertado {
			out.Nuevos++
		} else {
			out.Actualizados++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Aplicado{}, fmt.Errorf("cxc: commit: %w", err)
	}
	return out, nil
}

func (r *pgRepository) CrearImportacion(ctx context.Context, empresaID, tipo, archivo, usuarioID string, c Conciliacion) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO cxc_importacion (empresa_id, tipo, archivo, estado, filas, nuevos, actualizados, duplicados, cuarentena, reporte, creado_por)
		VALUES ($1::uuid, $2, $3, 'PREVISUALIZADA', $4, $5, $6, $7, $8, $9, NULLIF($10,'')::uuid)
		RETURNING id::text`,
		empresaID, tipo, archivo, c.Filas, c.Nuevos, c.Actualizados, c.Duplicados, c.Cuarentena, c, usuarioID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("cxc: registrar importación: %w", err)
	}
	return id, nil
}

func (r *pgRepository) ConfirmarImportacion(ctx context.Context, empresaID, id string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE cxc_importacion SET estado = 'CONFIRMADA', confirmado_en = now()
		WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado = 'PREVISUALIZADA'`, empresaID, id)
	if err != nil {
		return fmt.Errorf("cxc: confirmar importación: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrImportacionAjena
	}
	return nil
}

// ---- Helpers de escritura ----

// nombreSede es el nombre con el que vive la sede en el catálogo. Se usa el campo crudo
// del archivo para que dos plazas de razones sociales distintas no se pisen.
func nombreSede(f FilaContrato) string { return f.SedeCruda }

func agregarMotivo(actual, nuevo string) string {
	if actual == "" {
		return nuevo
	}
	return actual + " · " + nuevo
}

func textoODefecto(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprint(n)
}

func punteroInt(p *int) string {
	if p == nil {
		return ""
	}
	return fmt.Sprint(*p)
}

func punteroDecimal(p *decimal.Decimal) string {
	if p == nil {
		return ""
	}
	return p.String()
}

func claves(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

var _ = pgx.ErrNoRows

func (r *pgRepository) NumerosExistentes(ctx context.Context, empresaID string, numeros []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(numeros) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT numero FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = ANY($2::text[])`,
		empresaID, numeros)
	if err != nil {
		return nil, fmt.Errorf("cxc: números existentes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}
