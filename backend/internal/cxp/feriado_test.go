package cxp

import (
	"strings"
	"testing"
	"time"
)

// Los feriados reales de Costa Rica de 2026 y 2027, que es lo que la migración 0143 carga. Van
// escritos acá y no leídos de la base a propósito: lo que se prueba es la ARITMÉTICA, y una
// prueba que además necesita Postgres tarda cien veces más y falla por razones ajenas.
func calendarioDePrueba() CalendarioHabil {
	f := []Feriado{
		{Fecha: "2026-01-01", Nombre: "Año Nuevo", Bancario: true},
		{Fecha: "2026-04-02", Nombre: "Jueves Santo", Bancario: true},
		{Fecha: "2026-04-03", Nombre: "Viernes Santo", Bancario: true},
		{Fecha: "2026-08-02", Nombre: "Virgen de los Ángeles", Bancario: false},
		{Fecha: "2026-08-31", Nombre: "Día de la Persona Negra", Bancario: false},
		{Fecha: "2026-12-01", Nombre: "Abolición del Ejército", Bancario: false},
		{Fecha: "2026-12-25", Nombre: "Navidad", Bancario: true},
		{Fecha: "2027-03-25", Nombre: "Jueves Santo", Bancario: true},
		{Fecha: "2027-03-26", Nombre: "Viernes Santo", Bancario: true},
	}
	return NuevoCalendarioHabil(f, []int{2026, 2027})
}

func fechaDePrueba(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatalf("fecha de prueba mal escrita %q: %v", s, err)
	}
	return d
}

func TestUnDiaHabilNoSeMueve(t *testing.T) {
	c := calendarioDePrueba()
	for _, conv := range []string{ConvencionNinguna, ConvencionAnterior, ConvencionSiguiente} {
		r := c.Correr(fechaDePrueba(t, "2026-11-17"), conv) // martes común
		if r.Movida || !r.Efectiva.Equal(r.Nominal) {
			t.Fatalf("%s: un martes común se movió a %s", conv, r.Efectiva.Format("2006-01-02"))
		}
		if r.Motivo != "" {
			t.Fatalf("%s: un día hábil no necesita explicación, dijo %q", conv, r.Motivo)
		}
	}
}

func TestElDomingoSeAdelantaAlViernesYSeCorreAlLunes(t *testing.T) {
	c := calendarioDePrueba()
	domingo := fechaDePrueba(t, "2026-11-15")

	antes := c.Correr(domingo, ConvencionAnterior)
	if antes.Efectiva.Format("2006-01-02") != "2026-11-13" {
		t.Fatalf("ANTERIOR debía dar el viernes 13, dio %s", antes.Efectiva.Format("2006-01-02"))
	}
	if !antes.Movida || !strings.Contains(antes.Motivo, "domingo") {
		t.Fatalf("el motivo tiene que nombrar el domingo: %q", antes.Motivo)
	}

	despues := c.Correr(domingo, ConvencionSiguiente)
	if despues.Efectiva.Format("2006-01-02") != "2026-11-16" {
		t.Fatalf("SIGUIENTE debía dar el lunes 16, dio %s", despues.Efectiva.Format("2006-01-02"))
	}
}

// El caso que justifica todo el módulo: nadie lo resuelve de memoria.
//
// El sábado 27-mar-2027 tiene por delante el Viernes Santo 26 y el Jueves Santo 25. Adelantar
// significa saltar TRES días seguidos hasta el miércoles 24. Una regla de «un día antes» —que es
// lo que alguien escribiría a mano— daría el viernes 26, que es feriado y el banco está cerrado.
func TestElPuenteDeSemanaSantaSaltaTresDias(t *testing.T) {
	c := calendarioDePrueba()
	r := c.Correr(fechaDePrueba(t, "2027-03-27"), ConvencionAnterior)
	if r.Efectiva.Format("2006-01-02") != "2027-03-24" {
		t.Fatalf("debía saltar hasta el miércoles 24, dio %s", r.Efectiva.Format("2006-01-02"))
	}
	if !r.Movida {
		t.Fatal("una fecha que saltó tres días tiene que venir marcada como movida")
	}
}

func TestNavidadEnViernesTambienCorre(t *testing.T) {
	c := calendarioDePrueba()
	r := c.Correr(fechaDePrueba(t, "2026-12-25"), ConvencionAnterior)
	if r.Efectiva.Format("2006-01-02") != "2026-12-24" {
		t.Fatalf("debía adelantarse al jueves 24, dio %s", r.Efectiva.Format("2006-01-02"))
	}
	if !strings.Contains(r.Motivo, "Navidad") {
		t.Fatalf("el motivo tiene que nombrar el feriado: %q", r.Motivo)
	}
	sig := c.Correr(fechaDePrueba(t, "2026-12-25"), ConvencionSiguiente)
	if sig.Efectiva.Format("2006-01-02") != "2026-12-28" {
		t.Fatalf("hacia adelante debía saltar el fin de semana hasta el lunes 28, dio %s", sig.Efectiva.Format("2006-01-02"))
	}
}

// Un feriado de pago NO obligatorio no cierra el banco, así que no mueve nada. El 31-ago-2026 cae
// lunes: si moviera, se notaría.
func TestUnFeriadoQueNoEsBancarioNoMueveLaFecha(t *testing.T) {
	c := calendarioDePrueba()
	r := c.Correr(fechaDePrueba(t, "2026-08-31"), ConvencionAnterior)
	if r.Movida {
		t.Fatalf("el Día de la Persona Negra no cierra bancos y movió la fecha a %s", r.Efectiva.Format("2006-01-02"))
	}
	if c.Feriado(fechaDePrueba(t, "2026-08-31")) == "" {
		t.Fatal("pero sigue siendo feriado y el calendario lo tiene que poder nombrar")
	}
}

// NINGUNA no mueve la fecha, pero NO se calla: que el acuerdo pida no correrse no es razón para
// ocultar que ese día el banco está cerrado.
func TestSinConvencionLaFechaSeQuedaPeroSeAvisa(t *testing.T) {
	c := calendarioDePrueba()
	r := c.Correr(fechaDePrueba(t, "2026-11-15"), ConvencionNinguna)
	if r.Movida {
		t.Fatal("NINGUNA no puede mover la fecha")
	}
	if !strings.Contains(r.Motivo, "domingo") {
		t.Fatalf("y aun así tiene que avisar: %q", r.Motivo)
	}
}

// El guardarraíl: un año sin feriados cargados NO se trata como un año sin feriados. 2028 tiene
// doce y el sistema no los conoce.
func TestUnAnioSinCargarNoSeAdivina(t *testing.T) {
	c := calendarioDePrueba()
	r := c.Correr(fechaDePrueba(t, "2028-01-02"), ConvencionAnterior) // domingo
	if r.Movida {
		t.Fatal("no se puede correr una fecha de un año que no está cargado")
	}
	if r.Cubierto {
		t.Fatal("y tiene que venir marcado como no cubierto")
	}
	if !strings.Contains(r.Motivo, "2028") {
		t.Fatalf("el aviso tiene que decir de qué año faltan feriados: %q", r.Motivo)
	}
}

// Y tampoco se cruza a un año sin cargar buscando el día hábil: el 1-ene-2028 podría ser feriado
// (lo es) y correr una fecha hasta ahí sería adivinar.
func TestNoSeCruzaAUnAnioSinCargarBuscandoDiaHabil(t *testing.T) {
	// Calendario que solo sabe de 2027, con el 31-dic (viernes) marcado feriado a mano.
	c := NuevoCalendarioHabil([]Feriado{{Fecha: "2027-12-31", Nombre: "inventado para la prueba", Bancario: true}}, []int{2027})
	r := c.Correr(fechaDePrueba(t, "2027-12-31"), ConvencionSiguiente)
	if r.Movida {
		t.Fatalf("se corrió a %s, que está en un año sin cargar", r.Efectiva.Format("2006-01-02"))
	}
	if !r.SinSalida {
		t.Fatal("tiene que quedar marcado como sin salida para que la pantalla lo diga")
	}
	if !strings.Contains(r.Motivo, "2028") {
		t.Fatalf("y el motivo tiene que nombrar el año que falta: %q", r.Motivo)
	}
}

// Si alguien carga un mes entero como feriado por error, el cálculo tiene que rendirse, no dar
// vueltas. Sin tope esto no termina nunca.
func TestSiNoHayNingunDiaHabilCercaSeRinde(t *testing.T) {
	var f []Feriado
	for d := fechaDePrueba(t, "2026-01-01"); d.Year() == 2026; d = d.AddDate(0, 0, 1) {
		f = append(f, Feriado{Fecha: d.Format("2006-01-02"), Nombre: "todo el año", Bancario: true})
	}
	c := NuevoCalendarioHabil(f, []int{2026})
	r := c.Correr(fechaDePrueba(t, "2026-06-15"), ConvencionSiguiente)
	if r.Movida {
		t.Fatal("no había ningún día hábil y aun así movió la fecha")
	}
	if !r.SinSalida {
		t.Fatal("rendirse tiene que quedar dicho")
	}
}

func TestLaConvencionSeValida(t *testing.T) {
	for _, ok := range []string{ConvencionNinguna, ConvencionAnterior, ConvencionSiguiente} {
		if !ConvencionValida(ok) {
			t.Fatalf("%q tiene que ser válida", ok)
		}
	}
	for _, malo := range []string{"", "anterior", "SIGUIENTE_MISMO_MES", "LUNES"} {
		if ConvencionValida(malo) {
			t.Fatalf("%q no puede pasar", malo)
		}
	}
}
