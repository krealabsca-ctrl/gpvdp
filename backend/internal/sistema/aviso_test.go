package sistema

// El aviso por correo de las caídas (2-dic-2026).
//
// Todo acá corre con un RELOJ FALSO: una alarma que se probara durmiendo diez minutos no se
// probaría nunca. Lo que se protege son las tres decisiones —el panic siempre avisa, la racha
// avisa, y después de avisar hay silencio— y la regla de privacidad del correo.

import (
	"strings"
	"testing"
	"time"
)

// correoMandado guarda lo que salió, para poder mirarlo.
type correoMandado struct {
	asunto string
	cuerpo string
}

// avisoDePrueba arma un avisador con reloj manejable y un buzón de mentira.
func avisoDePrueba(t *testing.T) (*Aviso, *[]correoMandado, *time.Time) {
	t.Helper()
	reloj := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	var salieron []correoMandado
	a := NewAviso("soporte@valledepazcr.com", func(asunto, cuerpo string) error {
		salieron = append(salieron, correoMandado{asunto, cuerpo})
		return nil
	}, nil)
	a.ahora = func() time.Time { return reloj }
	return a, &salieron, &reloj
}

func errorInterno() Incidente {
	return Incidente{Referencia: "3F8A2C", Metodo: "GET", Ruta: "/v1/bancos/movimientos",
		Detalle: "pq: relation \"movimiento_bancario\" does not exist", Traza: "goroutine 1 [running]..."}
}

func unPanic() Incidente {
	in := errorInterno()
	in.Panico = true
	in.Referencia = "B10C44"
	return in
}

// UN PANIC AVISA SIEMPRE, desde el primero. No es «un error»: es el proceso rompiéndose.
func TestUnPanicAvisaSiempre(t *testing.T) {
	a, salieron, _ := avisoDePrueba(t)
	a.Considerar(unPanic())

	if len(*salieron) != 1 {
		t.Fatalf("salieron %d correos; un panic tiene que avisar solo", len(*salieron))
	}
	if !strings.Contains((*salieron)[0].asunto, "panic") {
		t.Errorf("el asunto no dice qué pasó: %q", (*salieron)[0].asunto)
	}
}

// UN ERROR SUELTO NO AVISA. Con 8 incidentes en 5 semanas, avisar por cada uno sería enseñarle a
// la gente a archivar el correo sin leerlo.
func TestUnErrorSueltoNoAvisa(t *testing.T) {
	a, salieron, _ := avisoDePrueba(t)
	a.Considerar(errorInterno())

	if len(*salieron) != 0 {
		t.Fatalf("un error suelto mandó correo: %+v", *salieron)
	}
}

// LA RACHA: cuatro no, el quinto sí.
func TestElQuintoErrorDeLaRachaAvisa(t *testing.T) {
	a, salieron, reloj := avisoDePrueba(t)
	for i := 0; i < 4; i++ {
		a.Considerar(errorInterno())
		*reloj = reloj.Add(time.Minute)
	}
	if len(*salieron) != 0 {
		t.Fatalf("avisó antes de tiempo, con 4 errores: %+v", *salieron)
	}
	a.Considerar(errorInterno())
	if len(*salieron) != 1 {
		t.Fatalf("el quinto error en 10 minutos tenía que avisar; salieron %d", len(*salieron))
	}
	if !strings.Contains((*salieron)[0].asunto, "5 errores en 10 minutos") {
		t.Errorf("el asunto no dice la racha: %q", (*salieron)[0].asunto)
	}
}

// LA VENTANA SE MIDE DE VERDAD: cuatro errores, media hora de calma y cuatro más NO son una racha.
// Sin esta regla, un sistema sano acumularía errores sueltos durante días hasta disparar sola.
func TestLosErroresViejosSalenDeLaVentana(t *testing.T) {
	a, salieron, reloj := avisoDePrueba(t)
	for i := 0; i < 4; i++ {
		a.Considerar(errorInterno())
		*reloj = reloj.Add(time.Minute)
	}
	*reloj = reloj.Add(30 * time.Minute) // pasa un rato largo
	for i := 0; i < 4; i++ {
		a.Considerar(errorInterno())
		*reloj = reloj.Add(time.Minute)
	}
	if len(*salieron) != 0 {
		t.Fatalf("ocho errores repartidos en una hora no son una racha, y avisó: %+v", *salieron)
	}
}

// DESPUÉS DE AVISAR, MEDIA HORA DE SILENCIO. Un bucle de panic manda un correo por vuelta y
// entierra la bandeja de quien tiene que reaccionar.
func TestDespuesDeAvisarSeCalla(t *testing.T) {
	a, salieron, reloj := avisoDePrueba(t)
	a.Considerar(unPanic())
	if len(*salieron) != 1 {
		t.Fatalf("el primer panic no avisó")
	}
	// Veinte panics seguidos en los siguientes diez minutos: ni uno más.
	for i := 0; i < 20; i++ {
		*reloj = reloj.Add(30 * time.Second)
		a.Considerar(unPanic())
	}
	if len(*salieron) != 1 {
		t.Fatalf("un bucle de panic mandó %d correos; tenía que mandar 1", len(*salieron))
	}
	// Pasada la media hora, vuelve a avisar: el problema sigue y ya es otra noticia.
	*reloj = reloj.Add(31 * time.Minute)
	a.Considerar(unPanic())
	if len(*salieron) != 2 {
		t.Fatalf("pasado el silencio tenía que volver a avisar; salieron %d", len(*salieron))
	}
}

// EL CORREO NO LLEVA EL DETALLE NI LA TRAZA. Es la regla con la que nació el paquete: ahí adentro
// hay montos, cédulas y nombres de proveedores, y eso no sale del servidor del cliente.
func TestElCorreoNoLlevaElDetalleNiLaTraza(t *testing.T) {
	a, salieron, _ := avisoDePrueba(t)
	in := unPanic()
	in.Detalle = "pq: duplicate key value violates unique constraint — proveedor VOLCANO 506 S.A, cédula 3-101-123456"
	in.Traza = "goroutine 1 [running]: github.com/gpvdp/erp/internal/cxp.(*Service).Pagar(0xc000, monto=4500000)"
	a.Considerar(in)

	if len(*salieron) != 1 {
		t.Fatalf("no salió el correo")
	}
	todo := (*salieron)[0].asunto + "\n" + (*salieron)[0].cuerpo
	for _, prohibido := range []string{"VOLCANO", "3-101-123456", "goroutine", "4500000", "duplicate key"} {
		if strings.Contains(todo, prohibido) {
			t.Errorf("el correo se llevó %q afuera del servidor:\n%s", prohibido, todo)
		}
	}
	// Y sí lleva lo único que hace falta para encontrarlo adentro.
	if !strings.Contains(todo, "B10C44") {
		t.Errorf("el correo no trae la referencia, que es para lo que sirve:\n%s", todo)
	}
}

// SIN DIRECCIÓN NO MANDA NADA: es el estado de una instalación recién puesta.
func TestSinDireccionNoManda(t *testing.T) {
	var salieron int
	a := NewAviso("", func(string, string) error { salieron++; return nil }, nil)
	a.Considerar(unPanic())
	if salieron != 0 {
		t.Errorf("mandó %d correos sin tener a quién", salieron)
	}
}

// Y UN AVISADOR NIL NO REVIENTA: el servicio lo llama sin saber si está configurado.
func TestUnAvisadorNilNoRevienta(t *testing.T) {
	var a *Aviso
	a.Considerar(unPanic())
}
