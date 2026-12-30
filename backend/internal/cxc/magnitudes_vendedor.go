package cxc

// LAS MAGNITUDES: lo que el motor SABE medir de un vendedor en un período.
//
// Este archivo es la frontera entre «configurable» y «fórmula libre», y esa frontera es la
// decisión de diseño más importante de todo el motor de indicadores (mig 0154).
//
// Un indicador que alguien declara por pantalla no escribe aritmética: ESCOGE de esta lista.
// La lista no la puede tocar el usuario, y eso es lo que la hace segura — cada magnitud de acá
// sale de una cifra que el reporte de Vendedores ya calcula, ya se probó y ya cuadró contra los
// datos reales. Una casilla donde se escribe una fórmula libre es una casilla donde se escribe
// una fórmula equivocada, y el error sale en la planilla de comisiones de una persona.
//
// LO QUE SÍ PUEDE ARMAR EL USUARIO: cualquiera de estas trece sola, o una DIVIDIDA ENTRE otra
// para obtener un porcentaje propio («qué parte de lo que colocó ya se recaudó»). Eso cubre lo
// que el negocio ha pedido sin abrir la puerta a que el sistema calcule cosas que nadie probó.
//
// AGREGAR UNA MAGNITUD NUEVA sí es trabajo de programador, y debe serlo: significa que el
// reporte aprendió a calcular algo que antes no sabía. Se agrega acá y queda disponible para
// todas las empresas, sin migración y sin tocar ninguna pantalla.

import (
	"strings"

	"github.com/shopspring/decimal"
)

// Las unidades. Deciden cómo se dibuja el número, no cómo se calcula.
const (
	UnidadNumero     = "NUMERO"
	UnidadDinero     = "DINERO"
	UnidadPorcentaje = "PORCENTAJE"
	UnidadDias       = "DIAS"
)

// Hacia dónde es mejor. Un PMC de 20 días es mejor que uno de 60; 40 ventas son mejores que 20.
// Sin esta distinción, el cumplimiento de los indicadores de tiempo saldría al revés.
const (
	MasEsMejor   = "MAS_ES_MEJOR"
	MenosEsMejor = "MENOS_ES_MEJOR"
)

// Magnitud: una cifra del reporte, con lo que hace falta para medirla bien.
type Magnitud struct {
	Clave  string `json:"clave"`
	Nombre string `json:"nombre"`
	// Que: la explicación en una línea. Va al selector de la pantalla, porque elegir entre
	// «Recaudado» y «Recaudado total» sin leer qué los separa es elegir a ciegas.
	Que    string `json:"que"`
	Unidad string `json:"unidad"`
	// Acumula: si la cifra CRECE con el tiempo que se mire. Las que acumulan llevan meta
	// mensual y el motor la escala al período; las que no —un saldo, un promedio, un
	// porcentaje— se comparan tal cual.
	//
	// ESTE CAMPO EVITA UN DEFECTO CONOCIDO: en presupuesto, un área apareció con «658 % SE
	// PASÓ» porque se comparó el gasto de nueve meses contra el presupuesto de tres. Acá el
	// mismo descuido diría que todo el mundo cumple el 1.200 % en un reporte anual.
	Acumula bool `json:"acumula"`
	// Direccion: la que la pantalla PROPONE al crear el indicador. No manda: el usuario la
	// puede cambiar, porque en una razón depende de qué se divida entre qué.
	Direccion string `json:"direccion"`
	// Tope: el valor más alto que la magnitud puede alcanzar; 0 significa que no tiene techo.
	//
	// Solo sirve para una cosa, y es impedir una meta imposible: exigir «90 % de efectividad»
	// tiene sentido, exigir «120 %» no, porque no se pueden cobrar más ventas de las que se
	// colocaron. Un equipo con una meta inalcanzable aparece reprobado para siempre y nadie
	// sabe que la culpa es de la casilla.
	//
	// UNA RAZÓN NO HEREDA ESTE TOPE: lo recaudado puede superar lo colocado en el período si
	// alguien adelantó cuotas, y un 300 % ahí es un dato, no un error.
	Tope int `json:"tope"`
}

// MagnitudesConocidas: el catálogo completo, en el orden en que tiene sentido leerlo —primero
// lo que colocó, después lo que se cobró, al final el ritmo.
var MagnitudesConocidas = []Magnitud{
	{"colocados", "Contratos colocados",
		"Cuántas ventas cerró en el período.",
		UnidadNumero, true, MasEsMejor, 0},
	{"cuota_colocada", "Cuota colocada",
		"La suma de las cuotas de esas ventas. Mide el tamaño de lo que trajo, no solo cuántas.",
		UnidadDinero, true, MasEsMejor, 0},
	{"cuota_media", "Cuota media",
		"La cuota promedio de lo que colocó. Separa a quien trae muchas ventas chicas de quien trae pocas grandes.",
		UnidadDinero, false, MasEsMejor, 0},
	{"arrancaron", "Ventas que arrancaron",
		"De lo que colocó, cuántas registran al menos un pago. Una venta que nunca pagó es una expectativa, no una venta.",
		UnidadNumero, true, MasEsMejor, 0},
	{"arrancaron_juzgables", "Ventas ya juzgables que arrancaron",
		"Las que arrancaron, contando solo las que ya pasaron su plazo de arranque. Es el numerador honesto de la efectividad.",
		UnidadNumero, true, MasEsMejor, 0},
	{"en_espera", "Ventas en espera",
		"Colocadas hace tan poco que todavía no se les puede exigir la primera cuota. No son un fracaso: son un plazo que corre.",
		UnidadNumero, false, MenosEsMejor, 0},
	{"pct_arranque", "Efectividad de arranque",
		"Qué porcentaje de lo colocado y ya juzgable arrancó a pagar.",
		UnidadPorcentaje, false, MasEsMejor, 100},
	{"recaudado", "Recaudado del período",
		"Lo que entró DENTRO del período por las ventas que colocó EN él. Es «ventas del mes cobradas en el mes».",
		UnidadDinero, true, MasEsMejor, 0},
	{"recaudado_total", "Recaudado total de esas ventas",
		"Lo que esas mismas ventas llevan cobrado hasta hoy, dentro y fuera del período.",
		UnidadDinero, true, MasEsMejor, 0},
	{"pagos_en_periodo", "Pagos recibidos",
		"Cuántos pagos entraron, no cuántos contratos pagaron: un contrato quincenal trae dos al mes.",
		UnidadNumero, true, MasEsMejor, 0},
	{"saldo_vivo", "Saldo vivo colocado",
		"Lo que sigue debiéndose hoy de las ventas que colocó. Es cartera por cobrar: si eso es bueno o malo lo decide la empresa, por eso la dirección se puede cambiar.",
		UnidadDinero, false, MasEsMejor, 0},
	{"pmc_dias", "Días en arrancar (PMC)",
		"Cuántos días pasan entre la venta y su primera cuota pagada.",
		UnidadDias, false, MenosEsMejor, 0},
	{"pmp_dias", "Días entre pagos (PMP)",
		"Cuántos días pasan entre una cuota pagada y la siguiente. Dice si la cartera que colocó sigue con ritmo.",
		UnidadDias, false, MenosEsMejor, 0},
}

// MagnitudPorClave la busca. El bool dice si existe: una magnitud inventada no se guarda.
func MagnitudPorClave(clave string) (Magnitud, bool) {
	for _, m := range MagnitudesConocidas {
		if m.Clave == clave {
			return m, true
		}
	}
	return Magnitud{}, false
}

// ValorDe saca una magnitud de una fila del reporte.
//
// EL SEGUNDO VALOR NO ES UN ADORNO: dice si LA CIFRA EXISTE, y hay tres magnitudes que pueden
// no existir aunque el vendedor sí. El PMC sobre un vendedor sin ningún cobro visible no es
// cero días, es «no se sabe», y un cero ahí lo pintaría como el más rápido de la empresa. Lo
// mismo con el PMP y con la efectividad de alguien cuyas ventas siguen todas en espera.
func (v Vendedor) ValorDe(clave string) (decimal.Decimal, bool) {
	switch clave {
	case "colocados":
		return decimal.NewFromInt(int64(v.Colocados)), true
	case "cuota_colocada":
		return v.CuotaColocada, true
	case "cuota_media":
		return v.CuotaMedia, true
	case "arrancaron":
		return decimal.NewFromInt(int64(v.Arrancaron)), true
	case "arrancaron_juzgables":
		return decimal.NewFromInt(int64(v.ArrancaronJuzgables)), true
	case "en_espera":
		return decimal.NewFromInt(int64(v.EnEspera)), true
	case "recaudado":
		return v.Recaudado, true
	case "recaudado_total":
		return v.RecaudadoTotal, true
	case "pagos_en_periodo":
		return decimal.NewFromInt(int64(v.PagosEnPeriodo)), true
	case "saldo_vivo":
		return v.SaldoVivo, true
	case "pct_arranque":
		return numeroDelTexto(v.PctArranque)
	case "pmc_dias":
		if v.PMCBase == 0 {
			return decimal.Zero, false
		}
		return numeroDelTexto(v.PMCDias)
	case "pmp_dias":
		if v.PMPBase == 0 {
			return decimal.Zero, false
		}
		return numeroDelTexto(v.PMPDias)
	}
	return decimal.Zero, false
}

// numeroDelTexto convierte los campos que el reporte entrega como texto. Vacío significa «no hay
// dato» en todo el ERP, y acá tiene que seguir significando lo mismo.
func numeroDelTexto(s string) (decimal.Decimal, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero, false
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, false
	}
	return d, true
}
