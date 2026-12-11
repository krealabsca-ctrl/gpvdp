package bancos

// «Mi ingreso», MES A MES. La mitad de ingreso de lo que explica mi_mensual.go.
//
// Mismo defecto de origen —un agregado del rango que no se puede comparar cuando la meta no cubre
// el rango— y misma decisión: el total mira solo los meses CON meta. Hoy no hay ni una meta de
// ingreso cargada en el sistema, así que en la práctica todo el mundo ve la columna de meta vacía
// y la tabla sirve igual para lo que más importa: ver el ritmo mes a mes.
//
// EL SIGNO VA AL REVÉS y no se decide acá: el estado sale de `estadoDeIngreso`, que ya sabe que
// llegar al 100 % es CUMPLIDO y que por debajo de 85 % es CORTO. Recalcularlo con la lógica del
// gasto invertiría el semáforo sin que nadie lo note, porque las cifras seguirían bien.
//
// EL MES A MEDIO CLASIFICAR también cae de este lado, por otro camino: en gasto lo sin clasificar
// se queda sin departamento, y acá se queda sin PARTIDA —que es justo el recorte de esta
// pantalla—. El efecto es el mismo y va en la misma dirección: lo que entró se ve MENOS, nunca
// más, y el cumplimiento sale corto por una razón que no es comercial.

import (
	"time"

	"github.com/shopspring/decimal"
)

// MesDeMiIngreso es un mes de las partidas de la persona: su meta contra lo que entró.
type MesDeMiIngreso struct {
	Periodo string `json:"periodo"`
	// Meta vacía = no se declaró para ese mes.
	Meta string `json:"meta"`
	Real string `json:"real"`
	Movs int    `json:"movs"`
	// Diferencia = real − meta. POSITIVO ES BUENO. Vacía sin meta.
	Diferencia  string `json:"diferencia"`
	CumplidoPct string `json:"cumplido_pct"`
	Estado      string `json:"estado"`
	EnCurso     bool   `json:"en_curso"`
	// AMedias marca el mes CERRADO cargado pero sin clasificar del todo: lo que entró sale por
	// debajo de lo real y su cumplimiento no se lee igual que el de los demás.
	AMedias bool `json:"a_medias,omitempty"`
	// Proyectado solo en el mes en curso Y con meta: sin meta no hay a qué compararlo.
	Proyectado       string `json:"proyectado,omitempty"`
	EstadoProyectado string `json:"estado_proyectado,omitempty"`
}

// MiIngresoMensual es el ingreso de la persona mes a mes.
type MiIngresoMensual struct {
	Desde string           `json:"desde"`
	Hasta string           `json:"hasta"`
	Meses []MesDeMiIngreso `json:"meses"`

	// El total COMPARABLE: solo los meses con meta declarada.
	MesesComparables int    `json:"meses_comparables"`
	MetaComparable   string `json:"meta_comparable"`
	RealComparable   string `json:"real_comparable"`
	CumplidoPct      string `json:"cumplido_pct"`
	Estado           string `json:"estado"`

	// Lo que queda fuera del total. En ingreso esto es casi todo, hoy.
	MesesSinMeta int    `json:"meses_sin_meta"`
	RealSinMeta  string `json:"real_sin_meta"`

	// MesesAMedias son los meses cerrados cargados pero a medio clasificar, nombrados. Igual que
	// en gasto: «comparables» acá significa «con meta», que es otra cosa.
	MesesAMedias []string `json:"meses_a_medias,omitempty"`

	Aviso              string `json:"aviso,omitempty"`
	AvisoClasificacion string `json:"aviso_clasificacion,omitempty"`

	// Ventana presente = la tabla muestra solo unos días de cada mes, y por eso NO hay meta ni
	// cumplimiento (ver `ventana_dias.go`). La pantalla la usa para esconder esas columnas: sin
	// este campo tendría que deducirlo de que todos los meses salieron «sin meta», que es otra cosa.
	Ventana *VentanaDeDias `json:"ventana,omitempty"`
	// Total es lo que entró en TODO lo que la tabla muestra, con ventana o sin ella. Existe para
	// que el encabezado no tenga que sumar `real_comparable` + `real_sin_meta` y arriesgarse a que
	// las dos mitades dejen de cubrir el total algún día.
	Total string `json:"total"`
}

// ConstruirMesesDeIngreso arma la tabla mes a mes. Es PURA: recibe todo medido.
//
// `salud` es la clasificación del mes en toda la empresa: lo que no tiene partida no está en
// ninguna, así que es exactamente lo que no puede llegar a esta pantalla. Un período ausente del
// mapa significa «no se midió», no «está mal».
func ConstruirMesesDeIngreso(
	hoy time.Time,
	desde, hasta string,
	metas map[string]decimal.Decimal,
	reales map[string]decimal.Decimal,
	movs map[string]int,
	salud map[string]SaludMes,
) MiIngresoMensual {
	res := MiIngresoMensual{Desde: desde, Hasta: hasta}
	mesEnCurso := hoy.Format("2006-01")
	diaDeHoy, diasMes := hoy.Day(), diasDelMes(hoy)

	var metaComp, realComp, realSin decimal.Decimal

	for _, p := range MesesEntreInclusive(desde, hasta) {
		real := reales[p]
		fila := MesDeMiIngreso{
			Periodo: p,
			Real:    real.StringFixed(2),
			Movs:    movs[p],
			EnCurso: p == mesEnCurso,
			Estado:  IngresoSinMeta,
		}

		// Antes del corte por meta: el mes sin meta también informa lo que entró, y eso está
		// igual de incompleto. El mes EN CURSO no se juzga (ver mi_mensual.go).
		if sm, ok := salud[p]; ok && !fila.EnCurso && sm.Movs > 0 && !esComparable(sm) {
			fila.AMedias = true
			res.MesesAMedias = append(res.MesesAMedias, p)
		}

		meta, tiene := metas[p]
		if !tiene || !meta.IsPositive() {
			realSin = realSin.Add(real)
			res.MesesSinMeta++
			res.Meses = append(res.Meses, fila)
			continue
		}

		fila.Meta = meta.StringFixed(2)
		fila.Diferencia = real.Sub(meta).StringFixed(2)
		fila.Estado, fila.CumplidoPct = estadoDeIngreso(meta, real)

		if fila.EnCurso {
			proy := aParidadDeMes(real, diaDeHoy, diasMes)
			fila.Proyectado = proy.StringFixed(2)
			fila.EstadoProyectado, _ = estadoDeIngreso(meta, proy)
		}

		metaComp = metaComp.Add(meta)
		realComp = realComp.Add(real)
		res.MesesComparables++
		res.Meses = append(res.Meses, fila)
	}

	res.MetaComparable = metaComp.StringFixed(2)
	res.RealComparable = realComp.StringFixed(2)
	res.RealSinMeta = realSin.StringFixed(2)
	res.Total = realComp.Add(realSin).StringFixed(2)
	if res.MesesComparables > 0 {
		res.Estado, res.CumplidoPct = estadoDeIngreso(metaComp, realComp)
	} else {
		res.Estado = IngresoSinMeta
	}
	res.Aviso = avisoDeCoberturaIngreso(res)
	res.AvisoClasificacion = avisoDeMesesAMediasIngreso(res.MesesAMedias)
	return res
}

// avisoDeMesesAMediasIngreso es el gemelo de `avisoDeMesesAMedias`, con el mecanismo del lado del
// ingreso: lo que todavía no tiene partida no está en ninguna, y las partidas son el recorte de
// esta pantalla.
func avisoDeMesesAMediasIngreso(meses []string) string {
	if len(meses) == 0 {
		return ""
	}
	return frasePrefijoAMedias(meses) + " Lo que todavía no tiene partida no está en ninguna, así " +
		"que no se incluye en esta vista: en " + eseMes(len(meses)) + " el ingreso se muestra por debajo " +
		"del real y el cumplimiento aparece menor de lo que fue."
}

func avisoDeCoberturaIngreso(r MiIngresoMensual) string {
	total := r.MesesComparables + r.MesesSinMeta
	switch {
	case total == 0:
		return ""
	case r.MesesComparables == 0:
		return "Ninguno de los meses de este rango tiene meta declarada: se muestra lo que entró, " +
			"sin nada contra qué compararlo. La declara Finanzas en el presupuesto de ingreso."
	case r.MesesSinMeta > 0:
		return "El porcentaje compara solo los meses CON meta declarada. Los otros meses del rango " +
			"tuvieron ingreso pero no tienen contra qué medirse, así que van aparte."
	}
	return ""
}
