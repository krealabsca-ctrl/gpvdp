package bancos

// QUIÉN TOCÓ EL PRESUPUESTO (15-dic-2026).
//
// La auditoría del presupuesto estaba completa y era invisible: `auditoria_evento` guardaba desde
// agosto quién fijaba cada monto, con qué nota y cuándo, y no había forma de verlo desde el
// sistema. Un dato que nadie puede consultar no cumple la función de una auditoría —que es que la
// pregunta se conteste en el momento en que alguien la hace, no en una consulta a la base.
//
// El jsonb se interpreta ACÁ y no en la pantalla. Los eventos no tienen todos la misma forma: el
// de un mes trae `periodo` y el de una declaración anual trae `desde`/`hasta`, los más viejos no
// traen `clasificacion_id`, y ninguno de antes de hoy trae el valor anterior. Hacer que el
// frontend entienda esas variantes repartiría la misma regla en dos lenguajes, y una pantalla que
// se equivoca al leer un evento viejo diría una falsedad sobre quién hizo qué.

import (
	"context"
	"encoding/json"
	"sort"
)

// MovimientoPresupuesto es un acto sobre el presupuesto, ya legible.
type MovimientoPresupuesto struct {
	// Fecha y hora de Costa Rica, "YYYY-MM-DD HH:MM".
	TS string `json:"ts"`
	// Usuario: nombre, o el correo si no tiene nombre. Vacío si el evento no guardó quién.
	Usuario string `json:"usuario"`
	Accion  string `json:"accion"`
	// Que: sobre qué se actuó, en palabras («Presupuesto de gasto», «Meta de ingreso»).
	Que string `json:"que"`
	// Movimiento: qué clase de acto fue («Cargado», «Reemplazado», «Borrado»).
	Movimiento string `json:"movimiento"`
	Area       string `json:"area"`
	Partida    string `json:"partida"`
	// Periodo: "2026-03" o "2026-01 a 2026-12".
	Periodo       string `json:"periodo"`
	MontoAnterior string `json:"monto_anterior"`
	MontoNuevo    string `json:"monto_nuevo"`
	// Detalle: lo que no cabe en las columnas (cuántos meses se pisaron, por ejemplo).
	Detalle string `json:"detalle"`
	Nota    string `json:"nota"`
	// AnteriorSinRegistrar marca los eventos de antes del 15-dic-2026, cuando el valor anterior no
	// se guardaba. Sin esta marca, «vacío» se leería como «no había presupuesto», y entonces cada
	// cambio viejo parecería un alta: justo lo contrario de lo que pasó.
	AnteriorSinRegistrar bool `json:"anterior_sin_registrar"`
}

// LimiteAuditoriaPresupuesto es cuántos movimientos devuelve el endpoint por defecto.
const LimiteAuditoriaPresupuesto = 50

// topeAuditoriaPresupuesto frena una petición que pida la tabla entera.
const topeAuditoriaPresupuesto = 500

// queDelEvento traduce la acción a sobre qué se actuó.
var queDelEvento = map[string]string{
	"GUARDAR_PRESUPUESTO":          "Presupuesto del área",
	"GUARDAR_PRESUPUESTO_RANGO":    "Presupuesto del área",
	"BORRAR_PRESUPUESTO":           "Presupuesto del área",
	"GUARDAR_SUBPRESUPUESTO":       "Presupuesto de una partida",
	"GUARDAR_SUBPRESUPUESTO_RANGO": "Presupuesto de una partida",
	"BORRAR_SUBPRESUPUESTO":        "Presupuesto de una partida",
	"GUARDAR_META_INGRESO":         "Meta de ingreso",
	"BORRAR_META_INGRESO":          "Meta de ingreso",
}

// valorPresupuesto es la forma del jsonb de los eventos de presupuesto, en todas sus variantes.
type valorPresupuesto struct {
	Periodo string `json:"periodo"`
	Desde   string `json:"desde"`
	Hasta   string `json:"hasta"`
	Monto   string `json:"monto"`
	Nota    string `json:"nota"`
	// Meses, Creados y Reemplazados solo vienen en una declaración por rango.
	Meses        string `json:"meses"`
	Creados      string `json:"creados"`
	Reemplazados string `json:"reemplazados"`
	// MesesConMonto y Montos solo vienen en el valor ANTERIOR de una declaración por rango.
	MesesConMonto string            `json:"meses_con_monto"`
	Montos        map[string]string `json:"montos"`
}

// AuditoriaDePresupuesto lista los últimos movimientos del presupuesto.
//
// `deptoID` vacío trae los de toda la empresa. El límite se acota acá y no en el handler para que
// el tope valga también si mañana lo llama otra cosa.
func (s *Service) AuditoriaDePresupuesto(ctx context.Context, empresaID, deptoID string, limite int) ([]MovimientoPresupuesto, error) {
	if limite <= 0 {
		limite = LimiteAuditoriaPresupuesto
	}
	if limite > topeAuditoriaPresupuesto {
		limite = topeAuditoriaPresupuesto
	}
	crudos, err := s.repo.EventosDePresupuesto(ctx, empresaID, deptoID, limite)
	if err != nil {
		return nil, err
	}
	out := make([]MovimientoPresupuesto, 0, len(crudos))
	for _, c := range crudos {
		out = append(out, interpretarEvento(c))
	}
	return out, nil
}

// interpretarEvento arma la fila legible a partir de una fila cruda.
func interpretarEvento(c EventoAuditoriaCrudo) MovimientoPresupuesto {
	nuevo := leerValor(c.ValorNuevo)
	anterior := leerValor(c.ValorAnterior)

	m := MovimientoPresupuesto{
		TS: c.TS, Usuario: c.Usuario, Accion: c.Accion,
		Area: c.Area, Partida: c.Partida,
		Que:                  queDelEvento[c.Accion],
		Nota:                 nuevo.Nota,
		MontoNuevo:           nuevo.Monto,
		AnteriorSinRegistrar: c.ValorAnterior == "",
	}
	if m.Que == "" {
		m.Que = c.Accion
	}
	// El área de una meta de ingreso no existe: el ingreso se mide por PARTIDA, porque los canales
	// de cobro no cuelgan de un departamento. Dejarla vacía es más honesto que repetir la partida.
	m.Periodo = periodoDelEvento(nuevo)
	m.MontoAnterior, m.Detalle = anteriorLegible(anterior, c.ValorAnterior != "")
	if d := detalleDelRango(nuevo); d != "" {
		m.Detalle = unir(d, m.Detalle)
	}
	m.Movimiento = movimientoDelEvento(c.Accion, anterior, c.ValorAnterior != "")
	return m
}

// leerValor deserializa el jsonb; un valor ausente o ilegible devuelve la struct vacía.
func leerValor(s string) valorPresupuesto {
	var v valorPresupuesto
	if s == "" {
		return v
	}
	_ = json.Unmarshal([]byte(s), &v)
	return v
}

// periodoDelEvento devuelve el mes, o el rango cuando el acto cubrió varios.
func periodoDelEvento(v valorPresupuesto) string {
	if v.Periodo != "" {
		return v.Periodo
	}
	if v.Desde != "" && v.Hasta != "" {
		return v.Desde + " a " + v.Hasta
	}
	return ""
}

// anteriorLegible resume lo que había antes: el monto si era uno solo, y si no, cuántos meses
// tenían presupuesto y que no valían lo mismo.
//
// Devuelve también un detalle porque un rango puede haber pisado meses con montos distintos, y
// poner uno de ellos en la columna del monto anterior afirmaría algo falso sobre los otros.
func anteriorLegible(v valorPresupuesto, registrado bool) (string, string) {
	if !registrado {
		return "", ""
	}
	if len(v.Montos) == 0 {
		// Un mes solo (o una declaración que no pisó nada: monto vacío).
		return v.Monto, ""
	}
	montos := make([]string, 0, len(v.Montos))
	periodos := make([]string, 0, len(v.Montos))
	for p, monto := range v.Montos {
		periodos = append(periodos, p)
		montos = append(montos, monto)
	}
	sort.Strings(periodos)
	if todosIguales(montos) {
		return montos[0], "pisó " + itoa(len(montos)) + " " + plural(len(montos), "mes", "meses")
	}
	return "", "pisó " + itoa(len(montos)) + " meses con montos distintos (" +
		periodos[0] + " a " + periodos[len(periodos)-1] + ")"
}

// detalleDelRango cuenta qué hizo una declaración de varios meses.
func detalleDelRango(v valorPresupuesto) string {
	if v.Meses == "" {
		return ""
	}
	d := v.Meses + " " + plural(atoiDefault(v.Meses, 0), "mes", "meses")
	if v.Creados != "" || v.Reemplazados != "" {
		d += " · " + v.Creados + " nuevos, " + v.Reemplazados + " reemplazados"
	}
	return d
}

// movimientoDelEvento dice en una palabra qué clase de acto fue.
//
// «Cargado» y «Reemplazado» se distinguen por el valor anterior, así que los eventos de antes del
// 15-dic-2026 no se pueden clasificar: se quedan en «Guardado», que es lo único que consta.
func movimientoDelEvento(accion string, anterior valorPresupuesto, registrado bool) string {
	switch accion {
	case "BORRAR_PRESUPUESTO", "BORRAR_SUBPRESUPUESTO", "BORRAR_META_INGRESO":
		return "Borrado"
	}
	if !registrado {
		return "Guardado"
	}
	if anterior.Monto != "" || len(anterior.Montos) > 0 {
		return "Reemplazado"
	}
	return "Cargado"
}

func todosIguales(xs []string) bool {
	for _, x := range xs {
		if x != xs[0] {
			return false
		}
	}
	return true
}

func plural(n int, uno, varios string) string {
	if n == 1 {
		return uno
	}
	return varios
}

func unir(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " · " + b
}
