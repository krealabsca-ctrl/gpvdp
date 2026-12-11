package bancos

// EL PRESUPUESTO SE DECLARA POR RANGO, NO MES POR MES (24-nov-2026).
//
// ── POR QUÉ EXISTE ──────────────────────────────────────────────────────────────────────────
//
// Cargar el presupuesto de un año costaba una guardada por área y por mes. Medido el 24-nov-2026:
// 40 áreas en las tres empresas × 12 meses = 480 vueltas por un desplegable, y 37 de esas 40 áreas
// NO tenían presupuesto cargado. No faltaba la decisión: faltaba el tiempo de digitarla.
//
// Un presupuesto anual plano —el caso normal— pasa a ser UNA guardada por área. La estacionalidad
// se corrige después, mes por mes, por el camino que ya existía: esta operación no lo reemplaza
// ni lo estorba.
//
// ── POR QUÉ ES UNA OPERACIÓN APARTE Y NO UN PARÁMETRO DE LA DE SIEMPRE ──────────────────────
//
// `GuardarPresupuesto` escribe UN mes y devuelve 204. Esta escribe N y tiene que contestar cuántos
// pisó, que es información que la otra no tiene por qué cargar. Meterlas en el mismo endpoint
// obligaría a devolver dos formas distintas según el cuerpo del pedido, y a que el cliente adivine
// cuál le va a llegar. Son dos actos distintos: corregir un mes y declarar un año.
//
// ── EL TOPE NO ES DECORATIVO ────────────────────────────────────────────────────────────────
//
// Un rango mal escrito —2026-01 a 2099-12— escribiría 888 filas de un golpe en una tabla
// financiera. El tope de 36 meses deja pasar los dos o tres años que alguien presupuesta de
// verdad y corta el error de tecleo antes de que llegue a la base.

import (
	"errors"
	"fmt"
	"time"
)

// maxMesesPresupuesto acota cuántos meses escribe una sola declaración.
const maxMesesPresupuesto = 36

var (
	// ErrRangoDePresupuestoInvalido: las puntas no son AAAA-MM, o «desde» quedó después de «hasta».
	ErrRangoDePresupuestoInvalido = errors.New(
		"bancos: el rango tiene que ser AAAA-MM y «desde» no puede ser posterior a «hasta»")
	// ErrRangoDePresupuestoLargo: más meses de los que cabe declarar de una vez.
	ErrRangoDePresupuestoLargo = errors.New(
		"bancos: no se pueden declarar más de 36 meses de una vez: partí la carga por año")
)

// ResumenPresupuestoGuardado cuenta qué hizo la operación.
//
// REEMPLAZADOS SE INFORMA APARTE DE CREADOS PORQUE ES LA SORPRESA POSIBLE: quien carga el año
// completo encima de un mes que ya había ajustado a mano lo pisa sin enterarse. El número no
// impide nada —pisar es justamente lo que se pidió—, lo pone a la vista.
type ResumenPresupuestoGuardado struct {
	Desde        string `json:"desde"`
	Hasta        string `json:"hasta"`
	Meses        int    `json:"meses"`
	Creados      int    `json:"creados"`
	Reemplazados int    `json:"reemplazados"`
}

// MesesDelPresupuesto expande el rango a los meses que se van a escribir.
//
// Es PURA y exportada para poder falsificarla sola: el tope y el orden de las puntas son las dos
// cosas que, mal puestas, escriben de más en una tabla financiera.
func MesesDelPresupuesto(desde, hasta string) ([]string, error) {
	if !rePeriodo.MatchString(desde) || !rePeriodo.MatchString(hasta) {
		return nil, ErrRangoDePresupuestoInvalido
	}
	d, err1 := time.Parse("2006-01", desde)
	h, err2 := time.Parse("2006-01", hasta)
	if err1 != nil || err2 != nil || h.Before(d) {
		return nil, ErrRangoDePresupuestoInvalido
	}
	// EL TOPE SE MIDE CONTANDO, NO EXPANDIENDO. MesesEntreInclusive trunca su lista en 600 por
	// seguridad, así que preguntarle cuántos meses pidió alguien que escribió 2026-01 a 2099-12
	// contesta 600 y el mensaje de error mentiría sobre lo que la persona tecleó. MesesDelRango
	// cuenta sin construir nada y además evita armar una lista de 888 para tirarla.
	n := MesesDelRango(d, h)
	if n > maxMesesPresupuesto {
		return nil, fmt.Errorf("%w (pediste %d)", ErrRangoDePresupuestoLargo, n)
	}
	meses := MesesEntreInclusive(desde, hasta)
	if len(meses) == 0 {
		return nil, ErrRangoDePresupuestoInvalido
	}
	return meses, nil
}
