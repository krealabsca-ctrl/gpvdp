package cxp

// Descartar un corte (mig 0129, 3-dic-2026).
//
// ── POR QUÉ FALTABA ──────────────────────────────────────────────────────────────────────────
//
// La mig 0123 le puso puerta a la macro —el archivo del banco sale cuando la gerencia aprueba— y
// le dio a la gerencia dos verbos: EXCLUIR una factura y DEVOLVER el corte. Pero tesorería se
// quedó sin el suyo: no había forma de decir «este corte no va».
//
// El costo se medía solo: el 3-dic-2026, Valle de Paz tenía **41 cortes ABIERTOS y cero en
// aprobación, aprobado o cerrado**. Armar un corte para mirarlo —que es exactamente lo que hay que
// hacer antes de mandárselo a la gerencia— dejaba un corte abierto para siempre. Con eso, «probar»
// salía caro y nadie probaba: se armaba el corte, se bajaba la macro y listo.
//
// ── LAS TRES REGLAS ──────────────────────────────────────────────────────────────────────────
//
//  1. SOLO DESDE ABIERTO. Si ya se mandó a la gerencia, la gerencia lo devuelve y recién entonces
//     se bota: descartar por debajo un corte que alguien está revisando le borra la pantalla de
//     las manos. Aprobado o cerrado, menos todavía — ahí hay una firma o un pago.
//  2. EXIGE MOTIVO, como devolver y como reabrir. El número queda en la secuencia y alguien va a
//     preguntar qué pasó con el 248.
//  3. NO BORRA NADA. El corte conserva su número, su fecha y su autor; lo único que se suelta son
//     las facturas. Un número que desaparece obliga a explicar el hueco cada vez que se audita la
//     numeración.
//
// ── Y LAS FACTURAS NO SE CASTIGAN ────────────────────────────────────────────────────────────
//
// Vuelven a «Por pagar» enteras: se les quita el `lote_id` y nada más. Siguen en PROGRAMADO con su
// aprobación y su validación de área intactas, igual que al excluir.
//
// NO se les escribe la huella `excluido_lote_*`. Esa dice «la gerencia me sacó de un corte», y es
// otra historia: acá el corte entero se botó antes de ser una propuesta. Escribirla haría que las
// 32 facturas aparecieran en «lo que la gerencia excluyó», que es un informe de control y no un
// registro de borradores.

import (
	"errors"
	"strings"
)

var (
	// ErrLoteNoSeDescartaAprobado: se quiso botar un corte que ya salió de tesorería. El estado
	// dice quién lo tiene: en aprobación lo tiene la gerencia y lo devuelve ella; aprobado o
	// cerrado ya hay una firma o un pago detrás.
	ErrLoteNoSeDescartaAprobado = errors.New("cxp: solo se descarta un corte abierto; si ya se mandó a aprobar, la gerencia tiene que devolverlo primero")

	// ErrMotivoDescarteRequerido: botar un corte sin decir por qué. El número queda en la
	// secuencia, así que el hueco se explica ahora o no se explica nunca.
	ErrMotivoDescarteRequerido = errors.New("cxp: para descartar un corte hay que decir por qué")
)

// LoteDescartado: el corte se botó antes de mandarlo a nadie. Sus facturas volvieron a la bandeja.
const LoteDescartado = "DESCARTADO"

// motivoDescarteMinimo comparte el mínimo con los otros motivos del módulo: dos reglas distintas
// para lo mismo son dos reglas que alguien tiene que recordar.
const motivoDescarteMinimo = motivoLiberacionMinimo

// MotivoDescarteValido exige un motivo con sustancia.
func MotivoDescarteValido(motivo string) bool {
	return len([]rune(strings.TrimSpace(motivo))) >= motivoDescarteMinimo
}
