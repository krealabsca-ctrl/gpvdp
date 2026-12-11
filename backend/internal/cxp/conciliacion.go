package cxp

import (
	"regexp"
	"strings"
)

// reHuella reconoce la huella que CxP embebe en la descripción del pago (ver generarHuella).
//
// EL GUION ES OPCIONAL, y no por gusto. La macro emite «CXP-54A4281AE49A» —con guion, para que una
// persona pueda leerlo— pero el canal del banco lo borra: medido el 30 de setiembre de 2026 sobre
// un débito SINPE real de Valle de Paz, lo que vuelve en el estado de cuenta es
//
//	DEBITO MASIVO SINPE ( - 1060746795 Pagar Proveedores Nuevo FC 000487 CXP54A4281AE49A Lote 888607…
//
// Mientras el patrón exigió el guion, el barrido de conciliación no enganchó UN solo movimiento en
// toda la vida del sistema, y nadie se enteró: «ningún pago reconocido» se ve exactamente igual que
// «todavía no llegó el estado de cuenta». Es el filtro silencioso de siempre, esta vez de un
// carácter. Reconocer las dos formas es obligatorio; emitir con guion es solo cortesía.
var reHuella = regexp.MustCompile(`CXP-?([A-Z0-9]{12})`)

// reRemesa reconoce el código de una REMESA: un pago que cubre varias facturas del mismo proveedor.
//
// Mismo largo que el de factura (12) a propósito, y por eso el orden de lectura importa. Con el
// guion las dos formas son inconfundibles, pero el banco lo borra, así que hay que mirarlas sin él:
//
//	factura «CXP-R7K2M9P4XQ1B» → «CXPR7K2M9P4XQ1B» → como remesa daría CXPR + 11 → NO calza (pide 12)
//	remesa  «CXPR-7K2M9P4XQ1BT» → «CXPR7K2M9P4XQ1BT» → como factura daría CXP + R7K2M9P4XQ1B → SÍ calza
//
// O sea: una remesa puede leerse como factura, pero una factura nunca puede leerse como remesa. Por
// eso la remesa se prueba PRIMERO. Si se invirtiera, un pago agrupado iría a buscar una factura que
// no existe y el veredicto sería «sin documento»: el pago quedaría sin conciliar en silencio y las
// cinco facturas que cubre, abiertas. Hay una prueba que fija este orden.
var reRemesa = regexp.MustCompile(`CXPR-?([A-Z0-9]{12})`)

// extraerHuella busca el código de CxP dentro de la descripción de un movimiento bancario.
//
// Devuelve SIEMPRE la forma canónica («CXP-» o «CXPR-» + 12), que es como está guardada en
// `documento_cxp.huella` y `remesa_pago.huella`: quien la recibe la usa para buscar, no para
// mostrarla. El segundo valor dice si se encontró; para saber de cuál de los dos se trata está
// EsRemesa, porque el que concilia tiene que cerrar una factura o cinco según el caso.
func extraerHuella(descripcion string) (string, bool) {
	up := strings.ToUpper(descripcion)
	// La remesa primero: ver el comentario de reRemesa. No es preferencia, es corrección.
	if m := reRemesa.FindStringSubmatch(up); m != nil {
		return "CXPR-" + m[1], true
	}
	m := reHuella.FindStringSubmatch(up)
	if m == nil {
		return "", false
	}
	return "CXP-" + m[1], true
}

// EsRemesa dice si un código leído corresponde a un pago agrupado (varias facturas) y no a una
// factura suelta. Se pregunta por el código y no por el movimiento: es el código el que decide.
func EsRemesa(huella string) bool {
	return strings.HasPrefix(huella, "CXPR-")
}

// ParaElBanco deja un texto como el banco lo va a devolver: solo letras, dígitos y espacios.
//
// MEDIDO DOS VECES SOBRE DÉBITOS REALES. El 30 de setiembre de 2026, lo que se emitió como
// «CXP-54A4281AE49A» volvió en el estado de cuenta como «CXP54A4281AE49A». El 19 de octubre, lo que
// se emitió como «REM 0061-01 CXPR-1760CCFC2435» volvió como «REM 006101 CXPR1760CCFC2435»: los
// DOS guiones desaparecidos y los espacios intactos.
//
// Conclusión: el canal del banco se come los guiones y conserva los espacios. Mandar un carácter
// que no va a sobrevivir no es inofensivo —hace que lo que el sistema muestra y lo que el estado de
// cuenta trae sean dos cadenas distintas— y entonces quien copia una referencia del banco y la pega
// en el buscador no encuentra nada, que se ve igual que «ese pago no existe».
//
// Se aplica AL EMITIR, no al guardar: la forma canónica interna sigue siendo la de siempre
// («CXPR-…»), que es la que está en la base y la que devuelve extraerHuella.
func ParaElBanco(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == ' ':
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// ClaveDeBusqueda normaliza para COMPARAR: sin separadores de ningún tipo y en mayúsculas.
//
// Es más agresiva que ParaElBanco —también saca los espacios— porque acá no se emite nada: se
// compara. Con esto «REM 0043-07», «REM 004307» y «rem004307» son la misma llave, y da igual si lo
// que se pega vino de una macro vieja (con guion), del estado de cuenta (sin guion) o lo escribió
// alguien a mano.
//
// Hace falta aunque se deje de emitir el guion: los pagos YA enviados salieron con él y no se
// pueden reescribir.
func ClaveDeBusqueda(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToUpper(s) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// PagoRow es una línea del archivo de pago (formato SINPE: cédula, nombre, IBAN, monto neto).
type PagoRow struct {
	Cedula      string `json:"cedula"`
	Nombre      string `json:"nombre"`
	IBAN        string `json:"iban"`
	Moneda      string `json:"moneda"`
	MontoNeto   string `json:"monto_neto"`  // total − retención (lo que recibe el proveedor)
	Descripcion string `json:"descripcion"` // la huella, para conciliar contra el banco
	Consecutivo string `json:"consecutivo"`
	DocumentoID string `json:"documento_id"`
	// Proveedor identifica al beneficiario. No viaja al cliente ni al archivo del banco: está
	// para que el AVISO DE PAGO (ver aviso_pago.go) se arme desde estas mismas filas y no desde
	// una consulta propia, que es lo que haría que el papel y la transferencia pudieran diferir.
	// Agrupar por nombre en su lugar juntaría a dos proveedores homónimos en una sola línea.
	ProveedorID string `json:"-"`
	// Referencia es la mitad LEGIBLE de la descripción cuando el pago no corresponde a una sola
	// factura: «REM 0043-07». Vacía en el pago por factura, donde esa mitad se deriva del
	// consecutivo («FC 000487»). Ver descripcionDePago.
	Referencia string `json:"referencia,omitempty"`
	// CodigoPago es la nomenclatura interna («A8», «A9»): sale del catálogo de gasto de la factura
	// y va PRIMERO en la descripción. Vacío cuando el gasto no tiene código, o cuando un pago
	// agrupado mezcla rubros con códigos distintos.
	CodigoPago string `json:"codigo_pago,omitempty"`
	// Consecutivos son los de TODAS las facturas que cubre esta transferencia (8-dic-2026). Solo
	// lo llena el pago agrupado; en el pago por factura alcanza con `Consecutivo`.
	//
	// Es lo que le permite a la línea del banco decir «FC000671 FC000672 +6» en vez de «REM
	// 024801»: el proveedor necesita reconocer SUS facturas, no nuestro número de remesa. Ver
	// `detalle_banco.go`.
	Consecutivos []string `json:"-"`
}
