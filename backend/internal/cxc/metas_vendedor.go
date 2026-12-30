package cxc

// EL CUMPLIMIENTO DE LA META: lo colocado contra lo exigido (24-dic-2026).
//
// Acá vive la aritmética que convierte una meta MENSUAL en un juicio sobre un período que puede
// ser un mes, seis o un año entero. Está aparte del reporte porque es el pedazo que más fácil
// se equivoca, y ya se equivocó antes en este mismo ERP.

import (
	"time"

	"github.com/shopspring/decimal"
)

// MesesDelPeriodo cuenta los meses que cubre un rango. CUENTA, no estima.
//
// ESTA FUNCIÓN EXISTE POR UN DEFECTO REAL. En el módulo de presupuesto, un área apareció con
// «658 % SE PASÓ» porque se dividía el gasto de nueve meses entre el presupuesto de tres. Y en
// el flujo de caja, dividir días entre 28 o entre 30 infla todo rango largo. Con una meta
// mensual el riesgo es idéntico: comparar lo colocado en un año contra la meta de un mes diría
// que todo el mundo cumple el 1.200 %.
//
// Cuenta meses CALENDARIO tocados por el rango, no bloques de 30 días: del 15 de enero al 20 de
// marzo son tres meses tocados, y es lo que la Jefatura entiende por «tres meses».
//
// Nunca devuelve menos de 1: un rango de un solo día sigue siendo un pedazo de un mes, y dividir
// entre cero no es una opción.
func MesesDelPeriodo(desde, hasta time.Time) int {
	if hasta.Before(desde) {
		return 1
	}
	meses := int(hasta.Year()-desde.Year())*12 + int(hasta.Month()) - int(desde.Month()) + 1
	if meses < 1 {
		return 1
	}
	return meses
}

// MetaDelPeriodo escala una meta mensual al rango que se está mirando.
//
// Un nil entra y un nil sale: «sin meta» no se convierte en «meta de cero» por pasar por acá.
// Esa es la diferencia entre un indicador informativo y uno que reprueba a todo el mundo.
func MetaDelPeriodo(mensual *decimal.Decimal, meses int) *decimal.Decimal {
	if mensual == nil {
		return nil
	}
	if meses < 1 {
		meses = 1
	}
	total := mensual.Mul(decimal.NewFromInt(int64(meses)))
	return &total
}

// Cumplimiento: cuánto de la meta se logró, en porcentaje con un decimal.
//
// DEVUELVE VACÍO CUANDO NO HAY NADA QUE JUZGAR, y eso es la mitad del valor de esta función:
//
//   - meta nil  → la Jefatura no ha decidido qué exigir. Un «0 %» acá sería el sistema
//     inventando una meta de cero y reprobando a alguien contra ella.
//   - meta cero → no se le exige colocación a este equipo (un broker, por ejemplo). Cumplir
//     «cero» no es un porcentaje: cualquier número dividido entre cero no existe.
//
// Un vacío se dibuja como «—» y no colorea nada. Es lo que ya hace el resto del ERP y es la
// razón de que un «—» signifique siempre lo mismo: «esto no se juzga».
func Cumplimiento(logrado decimal.Decimal, meta *decimal.Decimal) string {
	if meta == nil || meta.IsZero() {
		return ""
	}
	return logrado.Div(*meta).Mul(decimal.NewFromInt(100)).Round(1).String()
}
