package cxc

// EL MOTOR DE INDICADORES: convierte «lo que se declaró» en «cómo le fue a esta persona».
//
// Acá vive la aritmética del juicio, aparte del reporte y aparte de la base, porque es el
// pedazo que más fácil se equivoca y porque así se puede probar sin levantar una tabla.

import (
	"github.com/shopspring/decimal"
)

// Indicador: una medición declarada por pantalla (tabla cxc_indicador_vendedor, mig 0154).
type Indicador struct {
	ID          string `json:"id"`
	Clave       string `json:"clave"`
	Nombre      string `json:"nombre"`
	Descripcion string `json:"descripcion"`
	Magnitud    string `json:"magnitud"`
	// Entre: vacío para una magnitud sola; con valor, el indicador es magnitud/entre × 100.
	Entre     string `json:"entre"`
	Direccion string `json:"direccion"`
	Orden     int    `json:"orden"`
	Activo    bool   `json:"activo"`
	DeFabrica bool   `json:"de_fabrica"`
}

// EsRazon: si el indicador divide una magnitud entre otra.
func (i Indicador) EsRazon() bool { return i.Entre != "" }

// EsPorcentaje: una razón es un porcentaje SOLO cuando arriba y abajo miden lo mismo.
//
// Plata entre plata no son colones y contratos entre contratos no son contratos: ahí el
// cociente por cien es la lectura correcta, y si la unidad se dedujera de la magnitud de
// arriba, «recaudado entre cuota colocada» saldría en pantalla como «₡87,30».
//
// Pero plata entre contratos SÍ tiene unidad propia —colones por contrato— y multiplicarla
// por cien da un número que no significa nada. Ahí el cociente se deja crudo. Permitir la
// división y luego mentir sobre lo que sale sería peor que no permitirla.
func (i Indicador) EsPorcentaje() bool {
	if !i.EsRazon() {
		return false
	}
	arriba, ok1 := MagnitudPorClave(i.Magnitud)
	abajo, ok2 := MagnitudPorClave(i.Entre)
	if !ok1 || !ok2 {
		return true
	}
	return arriba.Unidad == abajo.Unidad
}

// Unidad: cómo se dibuja.
func (i Indicador) Unidad() string {
	if i.EsPorcentaje() {
		return UnidadPorcentaje
	}
	if i.EsRazon() {
		// Colones por contrato, días por pago: un número a secas, sin símbolo que mienta.
		return UnidadNumero
	}
	if m, ok := MagnitudPorClave(i.Magnitud); ok {
		return m.Unidad
	}
	return UnidadNumero
}

// Acumula: si la meta mensual hay que escalarla al período.
//
// UNA RAZÓN NUNCA ACUMULA. «El 60 % de lo colocado se recaudó» en un trimestre sigue siendo
// 60 %, no 180 %. Multiplicar una meta de porcentaje por los meses del período es exactamente
// el error que dejó un área en «658 % SE PASÓ» en el módulo de presupuesto.
func (i Indicador) Acumula() bool {
	if i.EsRazon() {
		return false
	}
	if m, ok := MagnitudPorClave(i.Magnitud); ok {
		return m.Acumula
	}
	return false
}

// IndicadorEvaluado: el indicador ya medido contra una persona y un período. Es lo que viaja a
// la pantalla.
type IndicadorEvaluado struct {
	ID     string `json:"id"`
	Clave  string `json:"clave"`
	Nombre string `json:"nombre"`
	Unidad string `json:"unidad"`
	// Valor: lo logrado. VACÍO significa «no se pudo medir» —no hay base para el PMC, no hay
	// ventas juzgables para la efectividad— y nunca cero: un cero diría que le fue pésimo
	// cuando lo cierto es que no se sabe.
	Valor string `json:"valor"`
	// Meta: YA ESCALADA al período. Vacía = nadie declaró qué exigir, así que no se juzga.
	Meta string `json:"meta"`
	// MetaMensual: la meta tal como se declaró, antes de escalar. Viaja para que la pantalla
	// pueda decir «40/mes → 480 en el año» y nadie tenga que confiar en la multiplicación.
	MetaMensual string `json:"meta_mensual"`
	// Cumple: el porcentaje de cumplimiento. Vacío = no se juzga.
	Cumple string `json:"cumple"`
	// Logrado: si cumplió o no. Solo tiene sentido cuando hay meta.
	Logrado bool `json:"logrado"`
	// DeQuien: PERSONA si la meta es una excepción suya, EQUIPO si es la de su categoría,
	// vacío si no hay meta. Sin esto, nadie puede explicar por qué a dos personas del mismo
	// equipo se les exige distinto.
	DeQuien   string `json:"de_quien"`
	Direccion string `json:"direccion"`
}

// De dónde sale la meta.
const (
	MetaDeLaPersona = "PERSONA"
	MetaDelEquipo   = "EQUIPO"
)

// MetasDeclaradas: todas las metas de la empresa, listas para resolver la cascada sin volver a
// la base por cada vendedor. Las claves externas son el id del indicador.
type MetasDeclaradas struct {
	PorVendedor  map[string]map[string]decimal.Decimal
	PorCategoria map[string]map[string]decimal.Decimal
}

// Para resuelve la cascada que la Jefatura eligió el 29-dic-2026: EQUIPO, CON EXCEPCIONES.
//
//	meta de la persona  →  meta de su equipo  →  sin meta (no se juzga)
//
// Es la misma forma que ya tiene la participación (mig 0151) y eso es deliberado: quien
// entendió una entiende la otra.
func (m MetasDeclaradas) Para(indicadorID, vendedorID, categoriaID string) (*decimal.Decimal, string) {
	if porInd, ok := m.PorVendedor[indicadorID]; ok && vendedorID != "" {
		if v, ok := porInd[vendedorID]; ok {
			return &v, MetaDeLaPersona
		}
	}
	if porInd, ok := m.PorCategoria[indicadorID]; ok && categoriaID != "" {
		if v, ok := porInd[categoriaID]; ok {
			return &v, MetaDelEquipo
		}
	}
	return nil, ""
}

// ValorDelIndicador calcula lo logrado. El bool dice si la cifra existe.
//
// EL DENOMINADOR CERO NO ES CERO POR CIENTO. «Qué parte de lo colocado se recaudó» sobre un
// vendedor que no colocó nada no es 0 %: es una pregunta sin respuesta. Un 0 % ahí lo pondría
// último en una lista donde ni siquiera debería aparecer.
func ValorDelIndicador(i Indicador, v Vendedor) (decimal.Decimal, bool) {
	arriba, ok := v.ValorDe(i.Magnitud)
	if !ok {
		return decimal.Zero, false
	}
	if !i.EsRazon() {
		return arriba, true
	}
	abajo, ok := v.ValorDe(i.Entre)
	if !ok || abajo.IsZero() {
		return decimal.Zero, false
	}
	if i.EsPorcentaje() {
		return arriba.Div(abajo).Mul(decimal.NewFromInt(100)).Round(1), true
	}
	return arriba.Div(abajo).Round(2), true
}

// CumplimientoDirigido: cuánto de la meta se logró, respetando hacia dónde es mejor.
//
// CON «MENOS ES MEJOR» LA DIVISIÓN SE INVIERTE, y es lo que hace que un PMC de 20 días contra
// una meta de 40 diga «200 %» y no «50 %». Sin esta inversión, el vendedor más rápido de la
// empresa aparecería como el que peor cumple, que es exactamente al revés.
//
// Devuelve vacío cuando no hay nada que juzgar:
//   - meta nil  → nadie decidió qué exigir. Un 0 % acá sería el sistema inventando una meta.
//   - meta cero → no se le exige nada a este equipo. Dividir entre cero no existe.
//
// EL CASO DEL CERO LOGRADO CON «MENOS ES MEJOR» se trata aparte: cero días de PMC es el mejor
// resultado posible, pero meta/0 no es un número. Se devuelve 100 % —cumplió— en vez de vacío.
// Es un piso honesto: nunca afirma más de lo que se puede dividir, y nunca dice «no se juzga»
// sobre algo que sí se juzgó. La contrapartida, asumida: quien llega a cero empata con quien
// llega justo a la meta.
func CumplimientoDirigido(logrado decimal.Decimal, meta *decimal.Decimal, direccion string) string {
	if meta == nil || meta.IsZero() {
		return ""
	}
	cien := decimal.NewFromInt(100)
	if direccion == MenosEsMejor {
		if logrado.IsZero() {
			return cien.String()
		}
		return meta.Div(logrado).Mul(cien).Round(1).String()
	}
	return logrado.Div(*meta).Mul(cien).Round(1).String()
}

// Evaluar mide un indicador contra una persona.
//
// `meses` es la cantidad de meses calendario que cubre el período (MesesDelPeriodo). Solo
// escala a los indicadores que acumulan.
func Evaluar(i Indicador, v Vendedor, meta *decimal.Decimal, deQuien string, meses int) IndicadorEvaluado {
	out := IndicadorEvaluado{
		ID:        i.ID,
		Clave:     i.Clave,
		Nombre:    i.Nombre,
		Unidad:    i.Unidad(),
		Direccion: i.Direccion,
	}

	valor, hay := ValorDelIndicador(i, v)
	if hay {
		out.Valor = valor.String()
	}

	if meta == nil {
		return out
	}
	out.MetaMensual = meta.String()

	escalada := meta
	if i.Acumula() {
		escalada = MetaDelPeriodo(meta, meses)
	}
	out.Meta = escalada.String()
	out.DeQuien = deQuien

	// SIN VALOR NO HAY JUICIO, aunque la meta exista. La meta se muestra —para que se vea qué
	// se le exige— pero el cumplimiento queda vacío: no se puede reprobar a alguien por un
	// número que el sistema no pudo calcular.
	if !hay {
		return out
	}

	out.Cumple = CumplimientoDirigido(valor, escalada, i.Direccion)
	if i.Direccion == MenosEsMejor {
		out.Logrado = valor.LessThanOrEqual(*escalada)
	} else {
		out.Logrado = valor.GreaterThanOrEqual(*escalada)
	}
	return out
}
