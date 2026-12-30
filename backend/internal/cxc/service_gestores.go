package cxc

// El reparto de la cartera por PERSONA (mig 0132).
//
// Lo que decidió la Jefatura y acá se cumple:
//   · el gestor que trae el archivo se conserva, salvo que el supervisor lo cambie;
//   · solo el supervisor reasigna, y por eso asignar pide su propio permiso;
//   · asignar a cientos o miles tiene que ser rápido: va por FILTRO, no contrato por contrato;
//   · no hay tope de cartera por gestor —100 o 10.000 da igual—, así que acá no se valida ninguno.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// ErrSinGestorPropio: la persona conectada no es gestor en esta empresa, así que «mi cartera»
// no tiene nada que mostrarle. No es un error de permisos: es que nadie la vinculó todavía.
var ErrSinGestorPropio = errors.New("cxc: su usuario no está vinculado a ningún gestor")

// Gestores es el catálogo con la cartera de cada uno y cuántos contratos siguen sin dueño.
type Gestores struct {
	Items      []Gestor `json:"items"`
	SinAsignar int      `json:"sin_asignar"`
	// Candidatos: a quién se puede vincular un gestor. Van en la misma respuesta porque la
	// pantalla los necesita siempre y pedirlos aparte era un viaje de más.
	Candidatos []UsuarioRef `json:"candidatos"`
	// MiGestorID: cuál de estos gestores es quien está mirando la pantalla. Es lo que deja
	// abrir «mi cartera» sin que la persona tenga que buscarse a sí misma en una lista.
	MiGestorID string `json:"mi_gestor_id"`
	// Desde y Hasta: el rango con que se midió el recuperado, de vuelta tal cual. La pantalla
	// tiene que poder rotular la columna con el período exacto; un indicador sin su período
	// no se puede leer ni discutir.
	Desde string `json:"desde"`
	Hasta string `json:"hasta"`
	// HayCobros: si la EMPRESA registró algún cobro en el rango. Con esto en falso, los ceros de
	// la columna «recuperado» NO hablan de los gestores sino de que todavía no se han cargado
	// cobros, y la pantalla lo dice en vez de dejar que se lean como desempeño.
	HayCobros bool `json:"hay_cobros"`
	// HayGestiones: lo mismo para la actividad. En falso, «cobertura 0 %» habla de que nadie
	// registra gestiones todavía, no de que las carteras estén abandonadas.
	HayGestiones bool `json:"hay_gestiones"`
	// Metas: las que Cobranza puso en Parámetros. Una meta AUSENTE del mapa es un indicador
	// informativo —se muestra y no se juzga—; con valor, la pantalla lo pinta contra ella.
	//
	// Ese vacío ES la respuesta a «qué se le mide al gestor»: la lista de lo que evalúa la
	// define Cobranza llenando casillas, no el código ni una decisión tomada de antemano.
	Metas map[string]int `json:"metas"`
}

// Gestores arma el catálogo con los indicadores de cada quien, medidos sobre [desde, hasta].
//
// El rango lo manda la pantalla (su selector de período). Si no viene, se toma el mes en curso
// en hora de Costa Rica: es el período que la Jefatura mira a diario.
func (s *Service) Gestores(ctx context.Context, empresaID, usuarioID, desde, hasta string) (Gestores, error) {
	desde, hasta = mesPorDefecto(desde, hasta)
	// La ventana de abandono es la MISMA que usa la Cola de cobro: un contrato «sin gestionar» no
	// puede significar una cosa acá y otra allá.
	par := s.parametrosCola(ctx, empresaID)
	items, sinAsignar, err := s.repo.ListarGestores(ctx, empresaID, desde, hasta, par.TolPromesa, par.DiasSinGestionar)
	if err != nil {
		return Gestores{}, err
	}
	metas := s.metasDelGestor(ctx, empresaID)
	candidatos, err := s.repo.UsuariosDeLaEmpresa(ctx, empresaID)
	if err != nil {
		return Gestores{}, err
	}
	mio, err := s.repo.GestorDelUsuario(ctx, empresaID, usuarioID)
	if err != nil {
		return Gestores{}, err
	}
	hayCobros, err := s.repo.HayCobrosEnElPeriodo(ctx, empresaID, desde, hasta)
	if err != nil {
		return Gestores{}, err
	}
	hayGestiones, err := s.repo.HayGestionesEnElPeriodo(ctx, empresaID, desde, hasta)
	if err != nil {
		return Gestores{}, err
	}
	return Gestores{
		Items: items, SinAsignar: sinAsignar, Candidatos: candidatos, MiGestorID: mio,
		Desde: desde, Hasta: hasta, HayCobros: hayCobros, HayGestiones: hayGestiones,
		Metas: metas,
	}, nil
}

// mesPorDefecto completa el rango cuando la pantalla no lo manda: del día 1 al último del mes
// en curso en Costa Rica. Nunca devuelve vacío, porque una fecha vacía en la consulta haría que
// el recuperado saliera en cero sin que nadie se entere de por qué.
func mesPorDefecto(desde, hasta string) (string, string) {
	hoy := hoyCR()
	if desde == "" {
		desde = time.Date(hoy.Year(), hoy.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	if hasta == "" {
		hasta = time.Date(hoy.Year(), hoy.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	return desde, hasta
}

func (s *Service) GuardarGestor(ctx context.Context, empresaID, id, nombre, usuarioID string, activo bool) (Gestor, error) {
	return s.repo.GuardarGestor(ctx, empresaID, id, strings.TrimSpace(nombre), usuarioID, activo)
}

// AsignacionPedida es lo que manda la pantalla: a quién, y sobre qué. Si trae contratos, manda
// esa lista; si no, manda el filtro que el supervisor tiene a la vista.
type AsignacionPedida struct {
	GestorID  string           `json:"gestor_id"`
	Contratos []string         `json:"contratos"`
	Filtro    FiltrosContratos `json:"-"`
}

// AsignarGestor reparte cartera. Devuelve cuántos contratos cambiaron de dueño de verdad.
//
// EL ALCANCE POR SEDE TAMBIÉN APLICA ACÁ. Un supervisor que solo ve dos sedes no puede asignar
// la cartera de una tercera: sin esto, el permiso de asignar sería una puerta de atrás para
// tocar contratos que esa persona no puede ni ver.
func (s *Service) AsignarGestor(ctx context.Context, empresaID, rol, usuarioID string, p AsignacionPedida) (int, error) {
	if len(p.Contratos) > 0 {
		return s.repo.AsignarGestorAContratos(ctx, empresaID, p.Contratos, p.GestorID, usuarioID)
	}
	sedes, err := s.sedesVisibles(ctx, empresaID, rol, usuarioID)
	if err != nil {
		return 0, err
	}
	f := p.Filtro
	f.SedeIDs = sedes
	return s.repo.AsignarGestorPorFiltro(ctx, empresaID, f, p.GestorID, usuarioID)
}

// MiCartera es la lista del gestor conectado. Se resuelve por el vínculo gestor ⇢ usuario, que
// es opcional: si nadie lo hizo, la persona no tiene cartera propia y hay que decírselo, no
// devolverle la de todos.
func (s *Service) MiCartera(ctx context.Context, empresaID, rol, usuarioID string, f FiltrosContratos) (ListaContratos, error) {
	gestorID, err := s.repo.GestorDelUsuario(ctx, empresaID, usuarioID)
	if err != nil {
		return ListaContratos{}, err
	}
	if gestorID == "" {
		return ListaContratos{}, ErrSinGestorPropio
	}
	f.GestorID = gestorID
	f.SinGestor = false
	return s.ListarContratos(ctx, empresaID, rol, usuarioID, f)
}

// ErrPlazoCreditoInvalido: los días de crédito pedidos no son un plazo posible.
var ErrPlazoCreditoInvalido = errors.New("cxc: el plazo de crédito va de 0 a 180 días")

// GuardarPlazoCredito ajusta el crédito de una asociación.
//
// El tope de 180 días está también en un CHECK de la base. Acá se valida igual para que el
// usuario reciba un mensaje legible en vez de un error de restricción.
func (s *Service) GuardarPlazoCredito(ctx context.Context, empresaID, usuarioID, asociacionID string, dias int) error {
	if dias < 0 || dias > 180 {
		return ErrPlazoCreditoInvalido
	}
	if err := s.repo.GuardarPlazoCredito(ctx, empresaID, asociacionID, dias); err != nil {
		return err
	}
	// Queda en auditoría porque el plazo decide a partir de qué día se le exige a una cartera
	// entera: si mañana una asociación aparece en mora, hay que poder ver quién le movió el
	// crédito y cuándo. La fila solo guarda el valor de hoy.
	s.auditar(ctx, empresaID, "PLAZO_CREDITO_ASOCIACION_CXC", usuarioID, map[string]any{
		"asociacion_id": asociacionID,
		"dias":          dias,
	})
	return nil
}

// GuardarEncargadoDeAsociacion nombra al gestor de una asociación; devuelve cuántos contratos
// huérfanos pasaron a su nombre.
func (s *Service) GuardarEncargadoDeAsociacion(ctx context.Context, empresaID, usuarioID, asociacionID, gestorID string) (int, error) {
	n, err := s.repo.GuardarEncargadoDeAsociacion(ctx, empresaID, asociacionID, gestorID)
	if err != nil {
		return 0, err
	}
	// `adoptados` va en el evento: nombrar un encargado puede reasignar miles de contratos de un
	// clic, y el número es lo único que explica después por qué una cartera cambió de dueño.
	s.auditar(ctx, empresaID, "ENCARGADO_ASOCIACION_CXC", usuarioID, map[string]any{
		"asociacion_id": asociacionID,
		"gestor_id":     gestorID,
		"adoptados":     n,
	})
	return n, nil
}

// ClavesDeMeta: qué parámetro del catálogo alimenta cada indicador del gestor.
//
// Está afuera de la función y exportado porque la pantalla «Medición del gestor» ofrece
// exactamente estas siete y ninguna más. Una meta que se pueda poner y que el motor no lea es
// peor que no tenerla: la Jefatura la configura creyendo que mide y no mide nada. Una prueba
// cuenta las claves para que agregar un indicador obligue a pasar por la pantalla.
var ClavesDeMeta = map[string]string{
	"META_COBERTURA_GESTION":     "cobertura",
	"META_CUMPLIMIENTO_PROMESAS": "promesas",
	"META_RECUPERADO":            "recuperado",
	"META_CONTACTOS_EFECTIVOS":   "contactos",
	"META_PROMESAS_OBTENIDAS":    "promesas_obtenidas",
	"META_SIN_GESTIONAR":         "sin_gestionar",
	"META_DATOS_CORREGIDOS":      "datos_corregidos",
}

// metasDelGestor lee del catálogo de parámetros las metas que Cobranza haya puesto.
//
// Una clave vacía NO entra al mapa: ausente significa «este indicador no se evalúa», y es la
// forma de decirlo. Un cero sí entraría, y sería una meta de 0 % — otra cosa.
//
// Si los parámetros no se pueden leer se devuelve un mapa vacío en vez de un error: que falte una
// meta deja la pantalla informativa, mientras que tumbarla entera por eso dejaría a Cobranza sin
// sus indicadores por un problema de configuración.
func (s *Service) metasDelGestor(ctx context.Context, empresaID string) map[string]int {
	metas := map[string]int{}
	p, err := s.repo.Parametros(ctx, empresaID)
	if err != nil {
		return metas
	}
	for clave, destino := range ClavesDeMeta {
		if n, hay := metaDe(p[clave]); hay {
			metas[destino] = n
		}
	}
	return metas
}

// metaDe lee una meta del catálogo: devuelve el valor y SI HAY meta.
//
// Vacío devuelve `false`, y eso significa «este indicador no se evalúa». Un cero devuelve `true`:
// una meta de cero por ciento es una meta, no una meta ausente. Confundir las dos cosas haría
// que borrar una meta se leyera como exigir cero.
func metaDe(valor string) (int, bool) {
	v := strings.TrimSpace(valor)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false
	}
	return n, true
}

// EfectividadDeGestores: qué rindió cada cartera en un mes, con el detalle que permite cuadrar
// el reporte contra el Excel de la Jefatura: la conciliación de TODO el dinero del mes, el
// universo completo de contratos partido en cobrables y no cobrables, y el desglose por tramo
// de mora. Las cuatro piezas salen de la misma definición y del mismo mes, así que se arman
// juntas: pedirlas por separado desde la pantalla abriría la puerta a mostrar un total de un
// mes y un desglose de otro.
func (s *Service) EfectividadDeGestores(ctx context.Context, empresaID, periodo string) (ReporteEfectividad, error) {
	rep, err := s.repo.EfectividadDeGestores(ctx, empresaID, periodo)
	if err != nil {
		return ReporteEfectividad{}, err
	}
	if rep.Conciliacion, err = s.repo.ConciliacionDelMes(ctx, empresaID, periodo); err != nil {
		return ReporteEfectividad{}, err
	}
	if rep.Universo, err = s.repo.UniversoDeContratos(ctx, empresaID, periodo); err != nil {
		return ReporteEfectividad{}, err
	}
	if rep.PorTramo, err = s.repo.EfectividadPorTramo(ctx, empresaID, periodo); err != nil {
		return ReporteEfectividad{}, err
	}
	if rep.RollRate, err = s.repo.RollRateDelMes(ctx, empresaID, periodo); err != nil {
		return ReporteEfectividad{}, err
	}
	return rep, nil
}

// UltimoMesConPagos: el mes más reciente con cobros cargados, o "" si no hay ninguno.
func (s *Service) UltimoMesConPagos(ctx context.Context, empresaID string) (string, error) {
	return s.repo.UltimoMesConPagos(ctx, empresaID)
}

// CarteraMedidaDelMes: la cartera del mes contrato por contrato, para descargarla. Pasa derecho
// al repositorio: no hay regla que aplicar, es la misma medición abierta en filas.
func (s *Service) CarteraMedidaDelMes(ctx context.Context, empresaID, periodo, gestorID string) ([]FilaCarteraMedida, error) {
	return s.repo.CarteraMedidaDelMes(ctx, empresaID, periodo, gestorID)
}
