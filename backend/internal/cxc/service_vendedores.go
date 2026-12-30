package cxc

// EL REPORTE DE VENDEDORES, fase 1 (23-dic-2026): ver antes de medir.
//
// No hay metas ni reconocimiento por cuota todavía: la Jefatura eligió empezar por la pantalla
// que muestra qué colocó cada quien y cómo le está pagando esa cartera. Las reglas que faltan
// —meta por categoría, 50 % hasta 4 cuotas, descuentos por forma de pago— están recogidas en
// docs/GPVDP_Medicion_Del_Vendedor.md y entran después, sin tocar esto.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// PeriodosDelReporte: las tres formas en que la Jefatura pidió que se pueda leer («mensual,
// semestral, anual, eso es para la GG»). El año corrido es el de entrada porque una venta se
// juzga por cómo paga con el tiempo; el mes sirve para la foto corta.
//
// NO ES UN SELECTOR DE FECHAS LIBRE a propósito: tres nombres que todos entienden igual evitan
// que dos personas comparen rangos distintos creyendo que miran lo mismo.
const (
	PeriodoMensual   = "mensual"
	PeriodoSemestral = "semestral"
	PeriodoAnual     = "anual"
)

// RangoDelPeriodo traduce lo que pide la pantalla a fechas y a un rótulo.
//
// Entiende cuatro formas, y las dos últimas son las que pidió la Jefatura cuando vio que «este
// mes» caía en diciembre, el único mes sin cobros cargados:
//
//	mensual | semestral | anual — relativos a hoy, para la lectura rápida
//	AAAA-MM                     — UN MES CONCRETO: «con los pagos de noviembre que cargué podría
//	                              ver cuántas de esas ventas ya se cobraron»
//	AAAA                        — un año entero, incluso uno pasado
//
// Un rango libre (desde/hasta) entra por otro lado: ahí mandan las fechas y esto no se llama.
//
// Lo que NO hace: inventar un rango cuando no entiende. Cae al año corrido, que es el de
// entrada, en vez de devolver algo vacío que parecería «no hay ventas».
func RangoDelPeriodo(periodo string, hoy time.Time) (desde, hasta, rotulo string) {
	hasta = hoy.Format("2006-01-02")
	p := strings.ToLower(strings.TrimSpace(periodo))

	// Un mes concreto: AAAA-MM.
	if m, err := time.Parse("2006-01", p); err == nil {
		fin := m.AddDate(0, 1, -1)
		return m.Format("2006-01-02"), fin.Format("2006-01-02"), rotuloDeMes(m)
	}
	// Un año concreto: AAAA.
	if a, err := time.Parse("2006", p); err == nil {
		return a.Format("2006-01-02"),
			a.AddDate(1, 0, -1).Format("2006-01-02"),
			"año " + a.Format("2006")
	}

	switch p {
	case PeriodoMensual:
		d := time.Date(hoy.Year(), hoy.Month(), 1, 0, 0, 0, 0, time.UTC)
		return d.Format("2006-01-02"), hasta, "este mes"
	case PeriodoSemestral:
		// Seis meses hacia atrás contando el corriente: si hoy es diciembre, desde julio.
		d := time.Date(hoy.Year(), hoy.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -5, 0)
		return d.Format("2006-01-02"), hasta, "últimos 6 meses"
	default:
		d := time.Date(hoy.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		return d.Format("2006-01-02"), hasta, "este año"
	}
}

var mesesEnPalabras = [...]string{
	"enero", "febrero", "marzo", "abril", "mayo", "junio",
	"julio", "agosto", "setiembre", "octubre", "noviembre", "diciembre",
}

// rotuloDeMes: «noviembre 2026». El AAAA-MM crudo obliga a traducir mentalmente.
func rotuloDeMes(m time.Time) string {
	return mesesEnPalabras[int(m.Month())-1] + " " + m.Format("2006")
}

// Vendedores arma el reporte. Si vienen fechas explícitas mandan ellas; si no, el período; y sin
// nada, el año corrido.
func (s *Service) Vendedores(ctx context.Context, empresaID, desde, hasta, periodo string, f FiltrosVendedores) (ReporteVendedores, error) {
	rotulo := ""
	if desde == "" || hasta == "" {
		desde, hasta, rotulo = RangoDelPeriodo(periodo, time.Now())
	} else {
		// Un rango que el usuario escribió: el rótulo lo dicen las fechas mismas.
		rotulo = "del " + desde + " al " + hasta
	}
	rep, err := s.repo.ListarVendedores(ctx, empresaID, desde, hasta, f)
	if err != nil {
		return ReporteVendedores{}, err
	}
	rep.Rotulo = rotulo
	// El retrato del rango, con nombre vacío: toda la cartera del período, no un vendedor.
	// Si falla, el reporte igual se entrega: es un bloque de contexto, no la fila de nadie.
	if comoVa, errCV := s.repo.ComoVaLoColocadoDe(ctx, empresaID, "", rep.Desde, rep.Hasta); errCV == nil {
		rep.ComoVa = comoVa
	}
	return rep, nil
}

// HistorialVendedor: la película de una persona, mes a mes. El rango es el mismo que el del
// reporte, para que al entrar desde una fila se siga mirando lo mismo.
func (s *Service) HistorialVendedor(ctx context.Context, empresaID, nombre, desde, hasta, periodo string) (HistorialVendedor, error) {
	if strings.TrimSpace(nombre) == "" {
		return HistorialVendedor{}, errors.New("falta el nombre del vendedor")
	}
	if desde == "" || hasta == "" {
		desde, hasta, _ = RangoDelPeriodo(periodo, time.Now())
	}
	hist, err := s.repo.HistorialDeVendedor(ctx, empresaID, nombre, desde, hasta)
	if err != nil {
		return hist, err
	}
	// VA EN LA MISMA RESPUESTA y no en otra llamada: es el mismo detalle que se abre al tocar
	// la fila, y partirlo en dos peticiones deja medio panel dibujado mientras llega la otra.
	comoVa, err := s.repo.ComoVaLoColocadoDe(ctx, empresaID, nombre, desde, hasta)
	if err != nil {
		return hist, err
	}
	hist.ComoVa = comoVa
	return hist, nil
}

// ─────────────────────────────── Las categorías y sus metas ───────────────────────────────

// CategoriasVendedor devuelve los equipos de vendedores con lo que se le exige a cada uno.
func (s *Service) CategoriasVendedor(ctx context.Context, empresaID string) ([]CategoriaVendedor, error) {
	return s.repo.ListarCategoriasVendedor(ctx, empresaID)
}

// CrearCategoria agrega un equipo. Nace sin metas: no juzga a nadie hasta que se decida qué
// se le exige.
func (s *Service) CrearCategoria(ctx context.Context, empresaID, nombre string, orden int) (string, error) {
	return s.repo.CrearCategoriaVendedor(ctx, empresaID, nombre, orden)
}

// AsignarCategoriaVendedor mete (o saca) a una persona de un equipo. Con catID vacío queda sin
// categoría, que es el estado honesto para quien no debe ser juzgado.
func (s *Service) AsignarCategoriaVendedor(ctx context.Context, empresaID, vendedorID, catID string) error {
	if strings.TrimSpace(vendedorID) == "" {
		return errors.New("falta el vendedor")
	}
	return s.repo.AsignarCategoria(ctx, empresaID, vendedorID, catID)
}

// ─────────────────────────────── El arrastre ───────────────────────────────

// Arrastre: el período de un vendedor visto desde el DINERO, no desde las ventas.
//
// Aquí se resuelve primero la regla que le aplica a esa persona —el porcentaje y las cuotas— y
// después se calcula. Ese orden importa: la cifra tiene que poder explicarse («50 %, de el
// valor de la empresa»), y si la regla se resolviera dentro de la consulta se perdería de dónde
// salió.
func (s *Service) Arrastre(ctx context.Context, empresaID, vendedorID, desde, hasta,
	periodo string) (ArrastreDelVendedor, error) {

	if strings.TrimSpace(vendedorID) == "" {
		return ArrastreDelVendedor{}, errors.New("falta el vendedor")
	}
	if desde == "" || hasta == "" {
		desde, hasta, _ = RangoDelPeriodo(periodo, time.Now())
	}

	pct, cuotas, deDonde, err := s.repo.ReglaDelVendedor(ctx, empresaID, vendedorID)
	if err != nil {
		return ArrastreDelVendedor{}, err
	}
	out, err := s.repo.ArrastreDeVendedor(ctx, empresaID, vendedorID, desde, hasta, pct, cuotas)
	if err != nil {
		return ArrastreDelVendedor{}, err
	}
	out.DeDondeSale = deDonde
	return out, nil
}

// GuardarReglaCategoria pone el porcentaje y las cuotas de un equipo. Un nil los devuelve al
// valor de la empresa, que es distinto de ponerles cero.
func (s *Service) GuardarReglaCategoria(ctx context.Context, empresaID, catID string,
	pct *decimal.Decimal, cuotas *int) error {
	if strings.TrimSpace(catID) == "" {
		return errors.New("falta la categoría")
	}
	return s.repo.GuardarReglaCategoria(ctx, empresaID, catID, pct, cuotas)
}

// GuardarExcepcionVendedor: el trato distinto de una persona. Un nil la devuelve a su categoría.
func (s *Service) GuardarExcepcionVendedor(ctx context.Context, empresaID, vendedorID string,
	pct *decimal.Decimal) error {
	if strings.TrimSpace(vendedorID) == "" {
		return errors.New("falta el vendedor")
	}
	return s.repo.GuardarExcepcionVendedor(ctx, empresaID, vendedorID, pct)
}

// ComisionesDelPeriodo: lo que habría que pagar por el rango, con la misma regla del arrastre.
func (s *Service) ComisionesDelPeriodo(ctx context.Context, empresaID, desde, hasta, periodo string) (
	ComisionesDelPeriodo, error) {
	if desde == "" || hasta == "" {
		desde, hasta, _ = RangoDelPeriodo(periodo, time.Now())
	}
	return s.repo.ComisionesDelPeriodoDe(ctx, empresaID, desde, hasta)
}

// CatalogoDeVendedores: todos los del catálogo, con o sin equipo y con o sin ventas recientes.
func (s *Service) CatalogoDeVendedores(ctx context.Context, empresaID string) (
	[]VendedorDelCatalogo, error) {
	return s.repo.CatalogoDeVendedores(ctx, empresaID)
}

// AsignarCategoriaEnLote mete a varias personas en un equipo de una pasada. Con catID vacío
// las saca del suyo, que es el estado honesto para quien no debe ser juzgado.
func (s *Service) AsignarCategoriaEnLote(ctx context.Context, empresaID, catID string,
	vendedorIDs []string) (int, error) {
	limpios := make([]string, 0, len(vendedorIDs))
	for _, v := range vendedorIDs {
		if t := strings.TrimSpace(v); t != "" {
			limpios = append(limpios, t)
		}
	}
	if len(limpios) == 0 {
		return 0, errors.New("no se marcó ningún vendedor")
	}
	return s.repo.AsignarCategoriaEnLote(ctx, empresaID, catID, limpios)
}

// VentasDelTramo abre un tramo del panel: las ventas que llevan pagadas N cuotas.
//
// EL TOPE SE RESUELVE ACÁ, con la misma cascada del arrastre, para que «parte del flujo»
// signifique lo mismo en la lista y en el panel. Un 4 escrito en la consulta se desincronizaría
// el día que alguien cambie las cuotas reconocidas de la empresa.
func (s *Service) VentasDelTramo(ctx context.Context, empresaID, nombre, desde, hasta,
	periodo string, cuotas, tope int) ([]VentaDelTramo, error) {
	if desde == "" || hasta == "" {
		desde, hasta, _ = RangoDelPeriodo(periodo, time.Now())
	}
	topeCuotas := s.cuotasDeLaEmpresa(ctx, empresaID)
	return s.repo.VentasDelTramo(ctx, empresaID, nombre, desde, hasta, cuotas, topeCuotas, tope)
}

// cuotasDeLaEmpresa lee cuántas cuotas se le reconocen al vendedor. Si el parámetro falta o
// está ilegible devuelve 4, que es el valor con el que nació la regla: un cero acá mandaría
// todas las ventas al tramo «parte del flujo» y la pantalla diría que nadie cobra comisión.
func (s *Service) cuotasDeLaEmpresa(ctx context.Context, empresaID string) int {
	ps, err := s.repo.Parametros(ctx, empresaID)
	if err != nil {
		return 4
	}
	n, err := strconv.Atoi(strings.TrimSpace(ps["CUOTAS_RECONOCIDAS"]))
	if err != nil || n <= 0 {
		return 4
	}
	return n
}

// ComisionesDeAsociaciones lista lo que cobra cada asociación por recaudar.
func (s *Service) ComisionesDeAsociaciones(ctx context.Context, empresaID string) ([]AsociacionConComision, error) {
	return s.repo.ComisionesDeAsociaciones(ctx, empresaID)
}

// GuardarComisionAsociacion fija lo que cobra una asociación. Con comision vacío la borra, y
// esa asociación vuelve a regirse por el descuento de su forma de pago.
//
// SE AUDITA porque mueve dinero de gente real: cambiar este número cambia lo que se le paga al
// vendedor en la siguiente planilla, y hay que poder decir quién lo cambió.
func (s *Service) GuardarComisionAsociacion(ctx context.Context, empresaID, usuarioID, asociacionID, comision string) error {
	if err := s.repo.GuardarComisionAsociacion(ctx, empresaID, asociacionID, comision); err != nil {
		return err
	}
	s.auditar(ctx, empresaID, "GUARDAR_COMISION_ASOCIACION", usuarioID, map[string]any{
		"asociacion": asociacionID, "comision": comision,
	})
	return nil
}

// ComisionesDeGestores arma el cuadro de pago de los gestores de cobros.
//
// El porcentaje sale del parámetro COMISION_GESTOR_PCT y NO se inventa: si está vacío, el
// cuadro muestra lo que recuperó cada gestor y deja la columna de plata en cero. Es la misma
// decisión que se tomó con las metas en la migración 0135 — se informa sin evaluar.
func (s *Service) ComisionesDeGestores(ctx context.Context, empresaID, desde, hasta, periodo string) (ComisionesDeGestores, error) {
	// Mismo trato que la planilla del vendedor: si no viene rango, se usa el mes. Coopeprofa
	// paga los días 8 y 22, así que el rango es el camino normal y el mes el atajo.
	if desde == "" || hasta == "" {
		desde, hasta, _ = RangoDelPeriodo(periodo, time.Now())
	}
	pct := ""
	if ps, err := s.repo.Parametros(ctx, empresaID); err == nil {
		pct = strings.TrimSpace(ps["COMISION_GESTOR_PCT"])
	}
	return s.repo.ComisionesDeGestoresDe(ctx, empresaID, desde, hasta, pct)
}

// ComisionDetallada explica de dónde sale la comisión de un vendedor, contrato por contrato.
//
// Usa LA MISMA regla del vendedor que el cuadro —participación y cuotas que cuentan salen de
// ReglaDelVendedor—, porque una pantalla hecha para validar un número no puede calcularlo por
// su cuenta: si diera distinto, habría dos verdades y ninguna forma de saber cuál vale.
func (s *Service) ComisionDetallada(ctx context.Context, empresaID, vendedorID, desde, hasta, periodo string) (ComisionDetallada, error) {
	if strings.TrimSpace(vendedorID) == "" {
		return ComisionDetallada{}, errors.New("falta el vendedor")
	}
	if desde == "" || hasta == "" {
		desde, hasta, _ = RangoDelPeriodo(periodo, time.Now())
	}
	pct, cuotas, _, err := s.repo.ReglaDelVendedor(ctx, empresaID, vendedorID)
	if err != nil {
		return ComisionDetallada{}, err
	}
	return s.repo.ComisionDetalladaDe(ctx, empresaID, vendedorID, desde, hasta, pct, cuotas)
}
