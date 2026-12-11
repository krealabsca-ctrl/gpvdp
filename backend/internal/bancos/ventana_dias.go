package bancos

// LA VENTANA DE DÍAS DEL MES (8-dic-2026).
//
// ── EL PEDIDO ────────────────────────────────────────────────────────────────────────────────
//
// «A pesar de estar viendo un rango de meses, también ahora puedo agregar un rango de días… me
// dice por ejemplo cómo estuve en gastos del 15 al 20 de cada mes, o bien cuántos ingresos
// entraron del 27 al 31 en los últimos meses.»
//
// No es un tercer rango de fechas: es una ventana que se aplica DENTRO de cada mes del rango. Con
// meses enero-diciembre y la ventana 15-20, cada fila de la tabla trae solo lo que pasó entre el
// 15 y el 20 de ESE mes, y hay doce filas igual.
//
// ── POR QUÉ EL FILTRO BAJA HASTA EL SQL ──────────────────────────────────────────────────────
//
// Las dos pantallas reusan el cálculo de Finanzas, que ya devuelve la serie AGREGADA POR MES: a
// esa altura el día se perdió. Recortar después es imposible, y pedir el gasto por otro camino
// daría un segundo número para la misma pregunta —justamente lo que estas pantallas evitan—. Por
// eso la ventana viaja como un parámetro más de las mismas consultas, y quien no la usa pasa la
// ventana vacía.
//
// ── EL 31 EN FEBRERO NO NECESITA CUENTAS ─────────────────────────────────────────────────────
//
// «Del 27 al 31» en un mes de 30 días trae el 27, 28, 29 y 30, y en febrero el 27 y el 28: el
// predicado compara contra el día que el movimiento TIENE, y los días que no existen no tienen
// movimientos. No hay que recortar la ventana contra el largo de cada mes.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrVentanaDeDiasInvalida: lo que llegó no es una ventana de días que se pueda aplicar.
var ErrVentanaDeDiasInvalida = errors.New(
	"bancos: el rango de días tiene que ser dos números del 1 al 31, y el primero no puede ser mayor que el segundo")

// VentanaDeDias es un tramo de días DEL MES, aplicado dentro de cada mes del rango.
//
// El cero vale «todos los días»: así el campo se puede agregar a una consulta sin que quien no lo
// usa tenga que decir nada, y la ventana apagada es el valor por defecto del tipo.
type VentanaDeDias struct {
	Desde int `json:"desde"`
	Hasta int `json:"hasta"`
}

// Activa dice si hay que recortar. Una ventana del 1 al 31 ES activa aunque no recorte nada: la
// persona la puso, y la pantalla tiene que seguir diciendo que la tiene puesta.
func (v VentanaDeDias) Activa() bool {
	return v.Desde >= 1 && v.Hasta >= 1
}

// Rotulo describe la ventana en palabras, para los avisos y los títulos: «del 15 al 20 de cada
// mes», o «el 15 de cada mes» cuando es un solo día.
func (v VentanaDeDias) Rotulo() string {
	switch {
	case !v.Activa():
		return ""
	case v.Desde == v.Hasta:
		return fmt.Sprintf("el %d de cada mes", v.Desde)
	}
	return fmt.Sprintf("del %d al %d de cada mes", v.Desde, v.Hasta)
}

// SQL devuelve el predicado y sus argumentos, numerados a partir de `siguiente`.
//
// Los días viajan como PARÁMETROS y no interpolados en el texto, aunque ya estén validados a 1-31:
// el valor viene del cliente, y la regla del proyecto es que lo que concatena SQL salga siempre de
// un literal del paquete.
//
// La posición se calcula porque no todas las consultas llegan acá con la misma cantidad de
// argumentos —`PartidasDeDimension` manda un cuarto solo cuando filtra por dimensión—, y un $4
// fijo rompería la otra.
func (v VentanaDeDias) SQL(siguiente int, columna string) (string, []any) {
	if !v.Activa() {
		return "", nil
	}
	return fmt.Sprintf(" AND EXTRACT(DAY FROM %s) BETWEEN $%d AND $%d", columna, siguiente, siguiente+1),
		[]any{v.Desde, v.Hasta}
}

// LeerVentanaDeDias interpreta los dos valores que llegan del query.
//
// Las dos vacías = sin ventana, que es el caso normal. UNA sola vacía es un error y no «desde el 15
// en adelante»: una ventana a medio escribir casi siempre es un campo que se quedó sin llenar, y
// adivinar la otra punta mostraría un número que nadie pidió.
//
// `desde > hasta` también es un error y no una ventana que da la vuelta al mes («del 28 al 3»).
// Eso sería otra cosa —tramos de dos meses distintos— y nadie lo pidió; rechazarlo deja la puerta
// abierta a construirlo bien si alguna vez hace falta.
func LeerVentanaDeDias(desde, hasta string) (VentanaDeDias, error) {
	desde, hasta = strings.TrimSpace(desde), strings.TrimSpace(hasta)
	if desde == "" && hasta == "" {
		return VentanaDeDias{}, nil
	}
	if desde == "" || hasta == "" {
		return VentanaDeDias{}, ErrVentanaDeDiasInvalida
	}
	d, err1 := strconv.Atoi(desde)
	h, err2 := strconv.Atoi(hasta)
	if err1 != nil || err2 != nil {
		return VentanaDeDias{}, ErrVentanaDeDiasInvalida
	}
	if d < 1 || d > 31 || h < 1 || h > 31 || d > h {
		return VentanaDeDias{}, ErrVentanaDeDiasInvalida
	}
	return VentanaDeDias{Desde: d, Hasta: h}, nil
}

// AvisoDeVentana explica por qué desaparecieron el presupuesto y el cumplimiento.
//
// ES LA PIEZA QUE EVITA EL DEFECTO, no un adorno. El presupuesto y la meta se declaran POR MES
// COMPLETO; comparar seis días contra el mes entero daría «no llegó» todos los meses, que es el
// mismo error del «658 % SE PASÓ» —un agregado contra un denominador que no cubre lo mismo—.
//
// Prorratear la meta por cantidad de días se descartó con el usuario (8-dic-2026): supondría que
// la plata entra pareja todos los días, y no es así —la planilla cae el 15 y el 30, los cobros se
// concentran a fin de mes—. Fabricaría una comparación que no existe.
func AvisoDeVentana(v VentanaDeDias, esIngreso bool) string {
	if !v.Activa() {
		return ""
	}
	cual := "El presupuesto"
	if esIngreso {
		cual = "La meta"
	}
	return "Estás viendo solo " + v.Rotulo() + ". " + cual + " se declara por mes completo, así que " +
		"no hay contra qué comparar esos días: se muestra lo que " + verbo(esIngreso) + ", sin " +
		"cumplimiento. Quitá el rango de días para volver a verlo."
}

// verbo concuerda el aviso con la pantalla que lo muestra.
func verbo(esIngreso bool) string {
	if esIngreso {
		return "entró"
	}
	return "se gastó"
}
