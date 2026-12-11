package nomina

// Armado del estudio de costo de planilla. El porqué está en costo_planilla.go.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// mesesMaximoEstudio acota el rango. No es una preferencia: cada mes multiplica el recorrido del
// detalle de cada colilla, y cinco años ya cubren cualquier decisión de estructura de planilla.
const mesesMaximoEstudio = 60

// EstudioCostoPlanilla devuelve el costo cargado del rango [desde, hasta] ("YYYY-MM"), abierto
// por persona y por departamento, con los derechos que cada quien acumuló.
func (s *Service) EstudioCostoPlanilla(ctx context.Context, empresaID, desde, hasta string) (EstudioCostoPlanilla, error) {
	ini, fin, err := rangoDeMeses(desde, hasta)
	if err != nil {
		return EstudioCostoPlanilla{}, err
	}
	dIni, dFin := ini.Format("2006-01-02"), fin.Format("2006-01-02")

	// Los prefijos de los renglones de pensión y FCL se resuelven desde el CÓDIGO del
	// parámetro de CADA año del rango: una empresa puede haberle cambiado el nombre a una
	// carga de un año al otro, y un solo juego de prefijos dejaría de sumar el año viejo.
	//
	// Se pide por `s.Parametros` y NO por el repositorio: el repositorio devuelve
	// ErrParametrosNoEncontrados cuando la empresa todavía no guardó su año, y el servicio es
	// el que cae a los valores legales de referencia. Yendo directo al repositorio, esta
	// pantalla reventaría en toda empresa que no haya pasado por Parámetros —que hoy son
	// todas—.
	prefPension, prefFCL := map[string]bool{}, map[string]bool{}
	var pFin Parametros
	for anio := ini.Year(); anio <= fin.Year(); anio++ {
		p, err := s.Parametros(ctx, empresaID, anio)
		if err != nil {
			return EstudioCostoPlanilla{}, err
		}
		pFin = p
		for _, c := range p.Cargas {
			if codigoEstaEn(codigosPension, c.Codigo) {
				prefPension[c.Nombre+" (%"] = true
			}
			if codigoEstaEn(codigosFCL, c.Codigo) {
				prefFCL[c.Nombre+" (%"] = true
			}
		}
	}

	meses, err := s.repo.MesesConCorrida(ctx, empresaID, dIni, dFin)
	if err != nil {
		return EstudioCostoPlanilla{}, err
	}
	filas, err := s.repo.CostoPorPersona(ctx, empresaID, dIni, dFin, llaves(prefPension), llaves(prefFCL))
	if err != nil {
		return EstudioCostoPlanilla{}, err
	}
	cargas, err := s.repo.CargasDelRango(ctx, empresaID, dIni, dFin)
	if err != nil {
		return EstudioCostoPlanilla{}, err
	}

	// El saldo de vacaciones NO se recalcula acá: se pide a la misma consulta que usan RRHH, el
	// autoservicio y el finiquito. Los días de vacaciones son un derecho laboral y dos fórmulas
	// distintas darían dos verdades sobre lo mismo.
	diasMes, err := decimal.NewFromString(pFin.VacacionesDiasMes)
	if err != nil {
		return EstudioCostoPlanilla{}, fmt.Errorf("nomina: días de vacaciones por mes corruptos: %w", err)
	}
	saldos, err := s.repo.SaldosVacaciones(ctx, empresaID, diasMes)
	if err != nil {
		return EstudioCostoPlanilla{}, err
	}
	porEmpleado := make(map[string]SaldoVacaciones, len(saldos))
	for _, v := range saldos {
		porEmpleado[v.EmpleadoID] = v
	}

	est := EstudioCostoPlanilla{Desde: desde, Hasta: hasta, Meses: meses}
	identificaPension := len(prefPension) > 0

	// Acumuladores de la empresa y de cada departamento.
	totalCrudo := crudo{}
	porDepto := map[string]*crudo{}
	orden := make([]string, 0, 8)

	for _, f := range filas {
		c, err := crudoDeFila(f)
		if err != nil {
			return EstudioCostoPlanilla{}, err
		}
		totalCrudo.sumar(c)
		d, ok := porDepto[f.Departamento]
		if !ok {
			d = &crudo{}
			porDepto[f.Departamento] = d
			orden = append(orden, f.Departamento)
		}
		d.sumar(c)
		d.personas++

		v := porEmpleado[f.EmpleadoID]
		est.Personas = append(est.Personas, EstudioPersona{
			EstudioMontos:  c.montos(meses),
			EmpleadoID:     f.EmpleadoID,
			Nombre:         f.Nombre,
			Identificacion: f.Identificacion,
			Departamento:   f.Departamento,
			Puesto:         f.Puesto,
			SalarioBase:    f.SalarioBase,
			Derechos: DerechosAcumulados{
				AguinaldoProvisionado:     f.ProvAguinaldo,
				CesantiaProvisionada:      f.ProvCesantia,
				VacacionesDiasAcumulados:  odef(v.Acumulado),
				VacacionesDiasDisfrutados: odef(v.Disfrutado),
				VacacionesDiasPendientes:  odef(v.Pendiente),
				AportePension:             f.AportePension,
				AporteFCL:                 f.AporteFCL,
				Identificado:              identificaPension,
			},
		})
	}
	totalCrudo.personas = len(filas)
	est.Total = EstudioTotales{EstudioMontos: totalCrudo.montos(meses), Personas: len(filas)}

	for _, nombre := range orden {
		d := porDepto[nombre]
		est.Departamentos = append(est.Departamentos, EstudioDepartamento{
			EstudioMontos: d.montos(meses),
			Departamento:  nombre,
			Personas:      d.personas,
			PctDelCosto:   porcentaje(d.costoTotal(), totalCrudo.costoTotal()),
		})
	}

	bruto := totalCrudo.bruto
	for _, c := range cargas {
		monto, err := decimal.NewFromString(c.Monto)
		if err != nil {
			return EstudioCostoPlanilla{}, fmt.Errorf("nomina: carga %q corrupta: %w", c.Nombre, err)
		}
		est.Cargas = append(est.Cargas, EstudioCarga{
			Lado:        c.Lado,
			Nombre:      c.Nombre,
			Monto:       monto.StringFixed(2),
			PctDelBruto: porcentaje(monto, bruto),
		})
	}
	return est, nil
}

// crudo son los montos de un recorte mientras se suman (decimal, no texto).
type crudo struct {
	bruto, baseCCSS, patronal                   decimal.Decimal
	provAguinaldo, provVacaciones, provCesantia decimal.Decimal
	ccssObrero, renta, neto                     decimal.Decimal
	personas                                    int
}

func (c *crudo) sumar(o crudo) {
	c.bruto = c.bruto.Add(o.bruto)
	c.baseCCSS = c.baseCCSS.Add(o.baseCCSS)
	c.patronal = c.patronal.Add(o.patronal)
	c.provAguinaldo = c.provAguinaldo.Add(o.provAguinaldo)
	c.provVacaciones = c.provVacaciones.Add(o.provVacaciones)
	c.provCesantia = c.provCesantia.Add(o.provCesantia)
	c.ccssObrero = c.ccssObrero.Add(o.ccssObrero)
	c.renta = c.renta.Add(o.renta)
	c.neto = c.neto.Add(o.neto)
}

func (c crudo) provisiones() decimal.Decimal {
	return c.provAguinaldo.Add(c.provVacaciones).Add(c.provCesantia)
}

// costoTotal es lo que de verdad le cuesta la persona a la empresa: lo que devenga, más lo que
// la empresa aporta encima, más lo que aparta para derechos que ya se ganaron.
func (c crudo) costoTotal() decimal.Decimal {
	return c.bruto.Add(c.patronal).Add(c.provisiones())
}

func (c crudo) montos(meses int) EstudioMontos {
	costo := c.costoTotal()
	promedio := decimal.Zero
	if meses > 0 {
		promedio = costo.Div(decimal.NewFromInt(int64(meses)))
	}
	return EstudioMontos{
		Bruto:           c.bruto.StringFixed(2),
		BaseCCSS:        c.baseCCSS.StringFixed(2),
		Patronal:        c.patronal.StringFixed(2),
		Provisiones:     c.provisiones().StringFixed(2),
		ProvAguinaldo:   c.provAguinaldo.StringFixed(2),
		ProvVacaciones:  c.provVacaciones.StringFixed(2),
		ProvCesantia:    c.provCesantia.StringFixed(2),
		CostoTotal:      costo.StringFixed(2),
		CCSSObrero:      c.ccssObrero.StringFixed(2),
		Renta:           c.renta.StringFixed(2),
		Neto:            c.neto.StringFixed(2),
		CostoPor100:     porcentaje(costo, c.bruto),
		PromedioMensual: promedio.StringFixed(2),
	}
}

func crudoDeFila(f CostoPersonaFila) (crudo, error) {
	var c crudo
	for _, par := range []struct {
		dst *decimal.Decimal
		src string
		qué string
	}{
		{&c.bruto, f.Bruto, "bruto"},
		{&c.baseCCSS, f.BaseCCSS, "base CCSS"},
		{&c.patronal, f.Patronal, "patronal"},
		{&c.provAguinaldo, f.ProvAguinaldo, "provisión de aguinaldo"},
		{&c.provVacaciones, f.ProvVacaciones, "provisión de vacaciones"},
		{&c.provCesantia, f.ProvCesantia, "provisión de cesantía"},
		{&c.ccssObrero, f.CCSSObrero, "CCSS obrero"},
		{&c.renta, f.Renta, "renta"},
		{&c.neto, f.Neto, "neto"},
	} {
		d, err := decimal.NewFromString(par.src)
		if err != nil {
			return crudo{}, fmt.Errorf("nomina: %s de %s corrupto: %w", par.qué, f.Nombre, err)
		}
		*par.dst = d
	}
	return c, nil
}

// rangoDeMeses valida "YYYY-MM" y devuelve el primer día de cada mes. El `hasta` se lleva al
// primer día porque la consulta compara contra make_date(anio, mes, 1).
func rangoDeMeses(desde, hasta string) (time.Time, time.Time, error) {
	ini, err := time.Parse("2006-01", desde)
	if err != nil {
		return time.Time{}, time.Time{}, ErrMesInvalido
	}
	fin, err := time.Parse("2006-01", hasta)
	if err != nil {
		return time.Time{}, time.Time{}, ErrMesInvalido
	}
	if fin.Before(ini) || ini.Year() < 2024 || fin.Year() > 2100 {
		return time.Time{}, time.Time{}, ErrMesInvalido
	}
	if meses := int(fin.Sub(ini).Hours()/24/28) + 1; meses > mesesMaximoEstudio {
		return time.Time{}, time.Time{}, ErrMesInvalido
	}
	return ini, fin, nil
}

// porcentaje devuelve parte/total × 100 con dos decimales, y "0.00" si el total es cero: una
// división por cero acá saldría como pánico en medio de una pantalla de lectura.
func porcentaje(parte, total decimal.Decimal) string {
	if total.IsZero() {
		return "0.00"
	}
	return parte.Mul(decimal.NewFromInt(100)).Div(total).StringFixed(2)
}

func codigoEstaEn(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func llaves(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// odef devuelve "0.00" cuando no hay saldo de vacaciones para esa persona (por ejemplo, una
// ficha dada de baja que ya no sale en la consulta de saldos).
func odef(s string) string {
	if strings.TrimSpace(s) == "" {
		return "0.00"
	}
	return s
}
