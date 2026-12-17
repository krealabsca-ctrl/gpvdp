package bancos

// LA META DE INGRESO SE CONSTRUYE DESDE EL HISTÓRICO CARGADO (24-nov-2026).
//
// ── POR QUÉ NO ALCANZABA LA PROPUESTA QUE YA HABÍA ──────────────────────────────────────────
//
// La propuesta original toma el MISMO MES DEL AÑO ANTERIOR. Medido el 24-nov-2026, eso solo sirve
// en una de las tres empresas:
//
//	Memorial Pets  2025-01 → 2026-09   21 meses — sí tiene año anterior
//	Valle de Paz   2026-07 → 2026-09    3 meses — no lo tiene
//	Coopeprofa     2026-07 → 2026-09    3 meses — no lo tiene
//
// En las otras dos el botón contesta «cargá la meta a mano», y por eso había CERO metas de
// ingreso en las tres empresas. Esta propuesta usa todos los meses cargados del rango, así que
// funciona desde el primer mes.
//
// ── LA BASE SE ELIGE, Y LAS TRES SE MUESTRAN SIEMPRE ───────────────────────────────────────
//
// Decisión del Director Financiero (24-nov-2026): el PROMEDIO es la base por defecto, con la
// mediana y el peor mes a la vista para poder cambiarla.
//
// Por qué importa que estén las tres, medido sobre el ingreso mensual de la propia empresa:
//
//	Coopeprofa     3 meses   promedio ₡21,4 M   mediana ₡7,4 M   (+187,9 %)
//	Valle de Paz   3 meses   promedio ₡194,0 M  mediana ₡130,3 M  (+49,0 %)
//	Memorial Pets 21 meses   promedio ₡15,2 M   mediana ₡15,6 M   (−3,0 %)
//
// Con pocos meses el promedio NO es un promedio: es el mejor mes disfrazado —en Coopeprofa un mes
// de ₡50,7 M arrastra a los otros dos— y una meta construida sobre él sale CORTO todos los meses
// por construcción. Con 21 meses el problema se disuelve solo. Por eso la propuesta informa
// SIEMPRE sobre cuántos meses se calculó: es el dato que dice si el número se puede creer.
//
// ── QUÉ MESES ENTRAN, Y EN QUÉ SE APARTA DE «ANÁLISIS Y TENDENCIAS» ────────────────────────
//
// Los mismos datos (SeriePorPartida y SaludMeses), y la misma regla de dividir entre los meses
// COMPARABLES del rango —ceros incluidos—: una línea que cobra 3 de 21 meses tiene un promedio
// mensual de un tercio de lo que cobró, no de lo que cobró. Dividir entre los meses con ingreso
// prometería todos los meses lo que pasa tres veces al año.
//
// LA DIFERENCIA DELIBERADA: el análisis excluye el ÚLTIMO mes del promedio, porque ahí el
// promedio es la vara contra la que se juzga ese mes. Acá no se juzga nada, se proyecta, así que
// el último mes también cuenta. Sin esta nota las dos pantallas parecen discrepar.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// Las bases sobre las que se puede construir la meta.
const (
	// BaseMetaPromedio es el default (decisión del Director Financiero).
	BaseMetaPromedio = "promedio"
	// BaseMetaMediana: el mes típico. Inmune al mes extraordinario que infla el promedio.
	BaseMetaMediana = "mediana"
	// BaseMetaMinimo: el peor mes registrado, como piso literal.
	BaseMetaMinimo = "minimo"
	// BaseMetaAnioAnterior es la propuesta original: el mismo mes del año pasado.
	BaseMetaAnioAnterior = "anio_anterior"
)

// ErrBaseDeMetaInvalida: se pidió una base que no existe.
var ErrBaseDeMetaInvalida = errors.New(
	"bancos: la base de la meta tiene que ser promedio, mediana, minimo o anio_anterior")

// mesesParaConfiar es el mínimo de meses comparables para que una estadística signifique algo.
// Con uno solo, «promedio» es ese único dato con otro nombre. Es el mismo criterio que ya usa el
// análisis por partida.
const mesesParaConfiar = 2

// LineaPropuesta es una línea de ingreso con sus tres bases y la meta que resulta de la elegida.
//
// Los campos `meta` y `real` conservan el nombre que ya usaba la propuesta anterior para que la
// pantalla siga sumando el total igual; los demás son nuevos.
type LineaPropuesta struct {
	ClasificacionID string `json:"clasificacion_id"`
	Clasificacion   string `json:"clasificacion"`
	Concepto        string `json:"concepto"`

	// Meta: la base elegida, por el factor de ajuste. Es lo que se propone guardar.
	Meta string `json:"meta"`
	// Real: todo lo que entró por esta línea en el rango mirado.
	Real string `json:"real"`

	// Las TRES bases van siempre, se haya pedido la que se haya pedido: son lo que permite
	// cambiar de base sin volver a pedirle nada al servidor, y lo que deja ver de dónde sale el
	// número que se va a guardar.
	Promedio string `json:"promedio"`
	Mediana  string `json:"mediana"`
	Minimo   string `json:"minimo"`

	// Meses: sobre cuántos meses comparables se calcularon las tres.
	Meses int `json:"meses"`
	// MesesConIngreso: en cuántos de ellos esta línea cobró algo. No es lo mismo que Meses, y la
	// diferencia es justo lo que hace que un promedio mensual signifique o no signifique algo.
	MesesConIngreso int `json:"meses_con_ingreso"`
	// Recurrencia: FIJO, INTERMITENTE o ESPORADICO, con el mismo criterio del análisis.
	Recurrencia string `json:"recurrencia"`
	// Confiable: hay al menos dos meses comparables detrás.
	Confiable bool `json:"confiable"`
}

// PropuestaDeMetas es lo que contesta el botón: las líneas, el total y de dónde salió.
type PropuestaDeMetas struct {
	Base  string `json:"base"`
	Desde string `json:"desde"`
	Hasta string `json:"hasta"`
	// MesesComparables: cuántos meses del rango se pudieron usar. Un mes a medio clasificar NO
	// entra: arrastraría la base hacia abajo y la meta saldría más baja de lo que corresponde.
	MesesComparables int `json:"meses_comparables"`
	// MesesDescartados: los del rango que quedaron afuera por incompletos. Se dice en vez de
	// callarse, porque explica una base más chica de lo esperado.
	MesesDescartados int `json:"meses_descartados"`

	Items []LineaPropuesta `json:"items"`
	// Total: la suma de las metas propuestas. Es lo que se carga como meta del mes cuando no se
	// quiere desglosar por línea.
	Total string `json:"total"`
	Aviso string `json:"aviso,omitempty"`
}

// BaseDeMetaValida dice si el valor es una de las cuatro. El borde valida antes de calcular.
func BaseDeMetaValida(v string) bool {
	switch v {
	case BaseMetaPromedio, BaseMetaMediana, BaseMetaMinimo, BaseMetaAnioAnterior:
		return true
	default:
		return false
	}
}

// FactorDeAjuste convierte un porcentaje («8», «-5», «») en el multiplicador correspondiente.
//
// Un porcentaje ilegible NO es un error: vale 1, o sea «sin ajuste». Es el mismo criterio que ya
// tenía la propuesta anterior, y es el correcto — quedarse sin propuesta porque el campo del
// ajuste tiene una letra sería cambiar un problema chico por uno grande.
func FactorDeAjuste(ajustePct string) decimal.Decimal {
	uno := decimal.NewFromInt(1)
	p, err := decimal.NewFromString(strings.TrimSpace(ajustePct))
	if err != nil {
		return uno
	}
	return uno.Add(p.Div(decimal.NewFromInt(100)))
}

// ConstruirPropuestaDeMetas arma la propuesta desde las series ya medidas.
//
// Es PURA: recibe las partidas, qué meses son comparables y cuántos son. Todo lo que decide la
// cifra que alguien va a guardar se puede falsificar sin base de datos.
func ConstruirPropuestaDeMetas(
	partidas []TendenciaPartida,
	salud []SaludMes,
	desde, hasta, base string,
	factor decimal.Decimal,
) (PropuestaDeMetas, error) {
	if !BaseDeMetaValida(base) || base == BaseMetaAnioAnterior {
		// anio_anterior no se arma acá: tiene su propio camino, que mira otro rango.
		return PropuestaDeMetas{}, ErrBaseDeMetaInvalida
	}
	// QUÉ MESES SIRVEN DE BASE SE DECIDE ACÁ, no en el servicio: es la regla que determina la
	// cifra, así que tiene que poder falsificarse sin base de datos. `usados` queda en orden
	// cronológico porque SaludMeses ya viene ordenado, y el aviso necesita poder NOMBRAR el mes.
	comparables := map[string]bool{}
	usados := make([]string, 0, len(salud))
	for i := range salud {
		if esComparable(salud[i]) {
			comparables[salud[i].Periodo] = true
			usados = append(usados, salud[i].Periodo)
		}
	}
	nComparables := len(usados)
	out := PropuestaDeMetas{
		Base: base, Desde: desde, Hasta: hasta,
		MesesComparables: nComparables,
		MesesDescartados: len(salud) - nComparables,
		Items:            []LineaPropuesta{},
	}
	total := decimal.Zero

	for i := range partidas {
		p := &partidas[i]
		// Solo INGRESO. Una meta de ingreso puesta sobre una partida de gasto haría que el
		// resultado presupuestado reste el mismo monto dos veces (ver mig 0116).
		if p.Naturaleza != NaturalezaIngreso {
			continue
		}
		montos := make([]decimal.Decimal, 0, len(p.Serie))
		suma := decimal.Zero
		conIngreso := 0
		for _, punto := range p.Serie {
			if !comparables[punto.Periodo] {
				continue
			}
			m, err := decimal.NewFromString(punto.Monto)
			if err != nil {
				return PropuestaDeMetas{}, fmt.Errorf(
					"bancos: monto de %s en %s: %w", p.Clasificacion, punto.Periodo, err)
			}
			montos = append(montos, m)
			suma = suma.Add(m)
			if !m.IsZero() {
				conIngreso++
			}
		}
		// Una línea sin un solo mes comparable no se propone: no hay desde qué.
		if len(montos) == 0 {
			continue
		}
		// UNA LÍNEA QUE NUNCA COBRÓ NO SE PROPONE. Aparece en la serie porque existió alguna vez
		// en el rango; proponerle meta cero ensuciaría la lista con decenas de ceros y escondería
		// las que sí importan.
		if conIngreso == 0 {
			continue
		}

		prom := suma.Div(decimal.NewFromInt(int64(len(montos))))
		med := mediana(montos)
		min := montos[0]
		for _, m := range montos[1:] {
			if m.LessThan(min) {
				min = m
			}
		}

		elegida := prom
		switch base {
		case BaseMetaMediana:
			elegida = med
		case BaseMetaMinimo:
			elegida = min
		}
		// Se redondea al colón: una meta con céntimos sugiere una precisión que no existe.
		meta := elegida.Mul(factor).Round(0)
		total = total.Add(meta)

		out.Items = append(out.Items, LineaPropuesta{
			ClasificacionID: p.ClasificacionID,
			Clasificacion:   p.Clasificacion,
			Concepto:        p.Concepto,
			Meta:            meta.StringFixed(2),
			Real:            suma.StringFixed(2),
			Promedio:        prom.StringFixed(2),
			Mediana:         med.StringFixed(2),
			Minimo:          min.StringFixed(2),
			Meses:           len(montos),
			MesesConIngreso: conIngreso,
			Recurrencia:     recurrenciaDe(conIngreso, nComparables),
			Confiable:       len(montos) >= mesesParaConfiar,
		})
	}

	out.Total = total.StringFixed(2)
	out.Aviso = avisoDeLaPropuesta(len(out.Items), usados, out.MesesDescartados, base, desde, hasta)
	return out, nil
}

// avisoDeLaPropuesta dice lo que el número no puede decir solo.
//
// NO ES DECORACIÓN. Una meta calculada sobre tres meses y otra sobre veintiuno se ven idénticas en
// pantalla —las dos son un monto— y la primera puede estar al triple de lo normal. El aviso es lo
// único que distingue las dos situaciones antes de que alguien guarde.
//
// `usados` SON LOS MESES QUE DE VERDAD ENTRARON, no las puntas del rango. Es la diferencia entre
// decir «sale de un solo mes (julio)» y «sale de un solo mes (agosto)» cuando julio es justamente
// el que se descartó por estar a medio clasificar: medido el 24-nov-2026 en Valle de Paz, el
// rango julio-setiembre deja UN mes utilizable y es agosto. Nombrar la punta del rango mandaría a
// revisar el mes equivocado.
func avisoDeLaPropuesta(items int, usados []string, descartados int, base, desde, hasta string) string {
	// Lo que quedó afuera se dice SIEMPRE que haya quedado algo afuera: explica una base más
	// chica de lo que la persona esperaba, y es accionable —esos meses se terminan de clasificar—.
	cola := ""
	if descartados > 0 {
		cola = fmt.Sprintf(" Quedaron afuera %d mes(es) del rango por estar a medio clasificar: "+
			"terminarlos de clasificar mejora la base.", descartados)
	}
	switch {
	case len(usados) == 0:
		return "No hay ningún mes completo entre " + desde + " y " + hasta +
			" (un mes a medio clasificar no sirve de base). Cargue la meta a mano." + cola
	case items == 0:
		return "No hay ingreso registrado entre " + desde + " y " + hasta +
			", así que no hay desde qué proponer. Cargue la meta a mano." + cola
	case len(usados) < mesesParaConfiar:
		return fmt.Sprintf(
			"Esta propuesta sale de UN solo mes (%s): no es un promedio todavía, es ese mes. "+
				"Revisala antes de guardarla.", usados[0]) + cola
	case base == BaseMetaPromedio && len(usados) < 6:
		return fmt.Sprintf(
			"Ojo: el promedio sale de %d meses. Con pocos meses un mes extraordinario lo arrastra "+
				"hacia arriba y la meta queda inalcanzable; vea la mediana al lado antes de guardar.",
			len(usados)) + cola
	default:
		// Sin nada que advertir sobre la base, lo descartado igual se informa si lo hubo.
		return strings.TrimSpace(cola)
	}
}
