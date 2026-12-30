package cxp

import (
	"errors"
	"fmt"
	"time"
)

// ── El calendario de días hábiles ───────────────────────────────────────────────────────────
//
// Dos preguntas distintas, que acá no se mezclan:
//
//   · ¿Es feriado?     → lo dice la tabla `feriado`, que edita una persona.
//   · ¿Es día hábil?   → no es sábado, no es domingo, y no es un feriado BANCARIO.
//
// Un feriado de pago no obligatorio (2 de agosto, 31 de agosto, 1 de diciembre) se muestra en el
// calendario pero no mueve ninguna fecha, porque los bancos abren. Esa diferencia se declara por
// feriado y se puede corregir sin tocar código.

// Convenciones de corrimiento. Cada responsabilidad declara la suya porque no hay una sola
// respuesta correcta: la CCSS y Hacienda se ADELANTAN (el plazo legal no se corre por el fin de
// semana), un alquiler se puede pagar el lunes sin consecuencia.
const (
	// ConvencionNinguna deja la fecha donde está. Igual se avisa que cae en día no hábil: no
	// mover la fecha no es razón para ocultarle a nadie que el banco va a estar cerrado.
	ConvencionNinguna = "NINGUNA"
	// ConvencionAnterior adelanta al último día hábil antes de la fecha.
	ConvencionAnterior = "ANTERIOR"
	// ConvencionSiguiente corre al primer día hábil después de la fecha.
	ConvencionSiguiente = "SIGUIENTE"
)

// ErrConvencionInvalida sale cuando llega una convención que no existe.
var ErrConvencionInvalida = errors.New("cxp: la convención de día hábil no existe")

// ConvencionValida dice si una convención se puede guardar.
func ConvencionValida(c string) bool {
	switch c {
	case ConvencionNinguna, ConvencionAnterior, ConvencionSiguiente:
		return true
	}
	return false
}

// Feriado es un día no laborable: del país (sin empresa) o de una empresa en particular.
type Feriado struct {
	ID string `json:"id"`
	// EmpresaID vacío = feriado del país, lo ven todas las empresas de la instalación.
	EmpresaID string `json:"empresa_id,omitempty"`
	Fecha     string `json:"fecha"`
	Nombre    string `json:"nombre"`
	// Bancario dice si ese día NO se puede mover plata. Solo los bancarios corren fechas.
	Bancario bool `json:"bancario"`
	// DelPais es lo mismo que EmpresaID vacío, en positivo, para que la pantalla no tenga que
	// razonar sobre un campo ausente.
	DelPais bool `json:"del_pais"`
	// DiaSemana viene resuelto desde acá ("domingo") porque calcularlo en el navegador lo corre
	// un día según la zona horaria del equipo.
	DiaSemana string `json:"dia_semana"`
}

// CalendarioHabil contesta si un día es hábil. Conoce SOLO los años que tiene cargados: para cualquier
// otro NO INVENTA. Esa es toda la gracia —un calendario que contesta «sí, hábil» para un año del
// que no sabe nada estaría afirmando que no hay feriados, y 2028 tiene doce.
type CalendarioHabil struct {
	// bancarios son las fechas ("2006-01-02") que cierran el banco, con su nombre.
	bancarios map[string]string
	// todos incluye además los feriados que no mueven fechas, para poder explicarlos.
	todos map[string]string
	anios map[int]bool
}

// NuevoCalendarioHabil arma el calendario a partir de los feriados cargados y de los años que se
// declararon cubiertos. Los años se pasan aparte y no se deducen de las fechas: un año puede
// estar cargado y no tener ningún feriado propio en la lista que se consulta.
func NuevoCalendarioHabil(feriados []Feriado, anios []int) CalendarioHabil {
	c := CalendarioHabil{
		bancarios: map[string]string{},
		todos:     map[string]string{},
		anios:     map[int]bool{},
	}
	for _, f := range feriados {
		c.todos[f.Fecha] = f.Nombre
		if f.Bancario {
			c.bancarios[f.Fecha] = f.Nombre
		}
	}
	for _, a := range anios {
		c.anios[a] = true
	}
	return c
}

// Cubre dice si el calendario sabe algo del año. Fuera de los años cubiertos ninguna fecha se
// corre y la pantalla lo tiene que decir.
func (c CalendarioHabil) Cubre(anio int) bool { return c.anios[anio] }

// Feriado devuelve el nombre del feriado de esa fecha, o "" si no lo es.
func (c CalendarioHabil) Feriado(t time.Time) string { return c.todos[t.Format("2006-01-02")] }

// EsHabil: ni sábado, ni domingo, ni feriado bancario.
func (c CalendarioHabil) EsHabil(t time.Time) bool {
	switch t.Weekday() {
	case time.Saturday, time.Sunday:
		return false
	}
	_, esFeriado := c.bancarios[t.Format("2006-01-02")]
	return !esFeriado
}

// PorQueNoEsHabil explica en palabras por qué un día no se puede usar, o "" si sí se puede.
func (c CalendarioHabil) PorQueNoEsHabil(t time.Time) string {
	switch t.Weekday() {
	case time.Saturday:
		return "cae sábado"
	case time.Sunday:
		return "cae domingo"
	}
	if nombre, ok := c.bancarios[t.Format("2006-01-02")]; ok {
		return "es feriado: " + nombre
	}
	return ""
}

// topeDeBusqueda frena la búsqueda del día hábil. Existe por un caso real y no por teoría: si
// alguien carga una semana entera como feriado por error, sin tope esto da vueltas hasta el
// próximo siglo. Dieciséis días cubren cualquier puente que la ley pueda armar; más allá, la
// fecha se queda donde estaba y el aviso lo dice.
const topeDeBusqueda = 16

// CorrimientoDeFecha es el resultado de aplicar una convención.
type CorrimientoDeFecha struct {
	// Nominal es el día que se declaró; Efectiva, el día al que se corrió. Son iguales cuando no
	// hubo nada que correr.
	Nominal   time.Time
	Efectiva  time.Time
	Movida    bool
	Motivo    string
	Cubierto  bool
	SinSalida bool
}

// Correr aplica la convención de una responsabilidad a la fecha en que le toca vencer.
//
// Nunca falla ni se queda pensando: si el año no está cargado, o si no aparece un día hábil
// dentro del tope, devuelve la fecha tal cual y DICE POR QUÉ. Mover una fecha de pago a ciegas
// es peor que no moverla.
func (c CalendarioHabil) Correr(fecha time.Time, convencion string) CorrimientoDeFecha {
	r := CorrimientoDeFecha{Nominal: fecha, Efectiva: fecha, Cubierto: c.Cubre(fecha.Year())}

	if !r.Cubierto {
		r.Motivo = fmt.Sprintf("no hay feriados cargados de %d, así que la fecha se deja como se declaró", fecha.Year())
		return r
	}
	porQue := c.PorQueNoEsHabil(fecha)
	if porQue == "" {
		return r
	}
	if convencion != ConvencionAnterior && convencion != ConvencionSiguiente {
		r.Motivo = porQue + ", y este acuerdo pidió no correr la fecha"
		return r
	}

	paso := 1
	if convencion == ConvencionAnterior {
		paso = -1
	}
	for i := 1; i <= topeDeBusqueda; i++ {
		cand := fecha.AddDate(0, 0, paso*i)
		if !c.Cubre(cand.Year()) {
			// Cruzar a un año sin cargar (un 1 de enero, un 31 de diciembre) sería adivinar.
			r.Motivo = porQue + fmt.Sprintf(", pero no hay feriados cargados de %d para saber a qué día correrla", cand.Year())
			r.SinSalida = true
			return r
		}
		if c.EsHabil(cand) {
			r.Efectiva = cand
			r.Movida = true
			if convencion == ConvencionAnterior {
				r.Motivo = porQue + ", se adelanta al " + enPalabras(cand)
			} else {
				r.Motivo = porQue + ", se corre al " + enPalabras(cand)
			}
			return r
		}
	}
	r.Motivo = porQue + ", y no apareció ningún día hábil cerca"
	r.SinSalida = true
	return r
}

// enPalabras nombra una fecha como se diría en voz alta: «viernes 13/11/2026». El día de la
// semana es la mitad del mensaje —el punto de correr una fecha es justamente que el día cambió—
// y lo traduce NombreDelDia, que ya existe para el calendario de pagos.
func enPalabras(t time.Time) string {
	return fmt.Sprintf("%s %s", NombreDelDia(t), t.Format("02/01/2006"))
}
