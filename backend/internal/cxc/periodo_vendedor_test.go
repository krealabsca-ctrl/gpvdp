package cxc

// LOS TRES PERÍODOS DEL REPORTE (23-dic-2026).
//
// La Jefatura: «el reporte se mide de varias formas, mensual, semestral, anual, eso es para la
// GG». Son nombres, no un selector de fechas libre, y a propósito: tres rótulos que todos
// entienden igual evitan que dos personas comparen rangos distintos creyendo que miran lo mismo.

import (
	"testing"
	"time"
)

func TestLosTresPeriodosDanElRangoQueDicen(t *testing.T) {
	// Un 15 de diciembre cualquiera, para que las cuentas se puedan seguir a mano.
	hoy := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)

	casos := []struct {
		periodo string
		desde   string
		rotulo  string
		porque  string
	}{
		{"mensual", "2026-12-01", "este mes", "del día 1 del mes en curso"},
		{"semestral", "2026-07-01", "últimos 6 meses", "seis meses contando el corriente: de julio a diciembre"},
		{"anual", "2026-01-01", "este año", "el año corrido"},
		{"", "2026-01-01", "este año", "sin período, el año corrido"},
		{"CUALQUIER COSA", "2026-01-01", "este año", "un valor desconocido no inventa un rango raro"},
		{"  Mensual  ", "2026-12-01", "este mes", "espacios y mayúsculas no cambian el período"},
	}
	for _, c := range casos {
		desde, hasta, rotulo := RangoDelPeriodo(c.periodo, hoy)
		if desde != c.desde {
			t.Errorf("%q: desde = %s, esperaba %s (%s)", c.periodo, desde, c.desde, c.porque)
		}
		if hasta != "2026-12-15" {
			t.Errorf("%q: hasta = %s, esperaba hoy", c.periodo, hasta)
		}
		if rotulo != c.rotulo {
			t.Errorf("%q: rótulo = %q, esperaba %q", c.periodo, rotulo, c.rotulo)
		}
	}
}

// EL SEMESTRE CRUZA EL AÑO sin romperse: en febrero, los últimos seis meses empiezan en
// septiembre del año anterior. Es el caso que más fácil se escribe mal.
func TestElSemestreCruzaElAnio(t *testing.T) {
	hoy := time.Date(2027, 2, 10, 0, 0, 0, 0, time.UTC)
	desde, _, _ := RangoDelPeriodo(PeriodoSemestral, hoy)
	if desde != "2026-09-01" {
		t.Errorf("desde = %s, esperaba 2026-09-01: seis meses desde febrero caen en septiembre", desde)
	}
}

// UN MES CONCRETO Y UN AÑO CONCRETO (24-dic-2026).
//
// La Jefatura lo pidió al ver que «este mes» caía en diciembre, el único mes sin cobros
// cargados: «qué sucede si quiero validar un mes en específico, o un rango de meses, o un año,
// por ejemplo con los pagos de noviembre que cargué podría ver cuántas de esas ventas ya se
// cobraron y que fueron colocadas en noviembre».
func TestUnMesConcretoDaElMesEntero(t *testing.T) {
	hoy := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)

	desde, hasta, rotulo := RangoDelPeriodo("2026-11", hoy)
	if desde != "2026-11-01" || hasta != "2026-11-30" {
		t.Errorf("noviembre: %s a %s, esperaba 2026-11-01 a 2026-11-30", desde, hasta)
	}
	// El rótulo en palabras: «2026-11» obliga a traducir mentalmente.
	if rotulo != "noviembre 2026" {
		t.Errorf("rótulo = %q, esperaba «noviembre 2026»", rotulo)
	}

	// Febrero de un año bisiesto termina el 29. Si el mes se armara sumando 30 días, acá se
	// vería.
	d2, h2, _ := RangoDelPeriodo("2024-02", hoy)
	if d2 != "2024-02-01" || h2 != "2024-02-29" {
		t.Errorf("febrero bisiesto: %s a %s, esperaba 2024-02-01 a 2024-02-29", d2, h2)
	}
	// Y uno no bisiesto, el 28.
	d3, h3, _ := RangoDelPeriodo("2026-02", hoy)
	if h3 != "2026-02-28" {
		t.Errorf("febrero normal: %s a %s, esperaba terminar el 28", d3, h3)
	}
}

func TestUnAnioConcretoDaElAnioEntero(t *testing.T) {
	hoy := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	desde, hasta, rotulo := RangoDelPeriodo("2025", hoy)
	if desde != "2025-01-01" || hasta != "2025-12-31" {
		t.Errorf("2025: %s a %s, esperaba el año entero", desde, hasta)
	}
	if rotulo != "año 2025" {
		t.Errorf("rótulo = %q, esperaba «año 2025»", rotulo)
	}
	// Un año PASADO llega hasta su 31 de diciembre, no hasta hoy: si se cortara en la fecha
	// actual, el año pasado se vería incompleto para siempre.
	if hasta == hoy.Format("2006-01-02") {
		t.Error("el año pasado se cortó en la fecha de hoy")
	}
}

// LO QUE NO SE ENTIENDE NO INVENTA UN RANGO. Cae al año corrido, que es la lectura de entrada,
// en vez de devolver algo vacío que se leería como «no hay ventas».
func TestUnPeriodoRaroCaeAlAnioCorrido(t *testing.T) {
	hoy := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for _, raro := range []string{"2026-13", "99999", "ayer", "2026-00", "-"} {
		desde, _, rotulo := RangoDelPeriodo(raro, hoy)
		if desde != "2026-01-01" || rotulo != "este año" {
			t.Errorf("%q: desde %s (%s), esperaba el año corrido", raro, desde, rotulo)
		}
	}
}
