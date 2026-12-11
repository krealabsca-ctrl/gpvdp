package bancos

// «Mi presupuesto», MES A MES: cada mes contra SU propio presupuesto.
//
// ── EL NÚMERO QUE MENTÍA ─────────────────────────────────────────────────────────────────────
//
// Medido el 17-nov-2026 con el área Logística de Memorial Pets, que fue como se descubrió: el
// presupuesto es de ₡1.000.000 POR MES y está cargado solo en julio, agosto y setiembre. Con el
// rango enero-noviembre, la pantalla sumaba ₡3.000.000 de presupuesto (3 meses) contra
// ₡19.747.452,67 de gasto (9 meses con movimiento) y mostraba **658 %, SE PASÓ**.
//
// El 658 % no es un exceso: es una división entre períodos distintos. Mes contra su propio mes:
//
//	jul-2026   ₡1.000.000   ₡3.002.863   se pasó
//	ago-2026   ₡1.000.000   ₡1.857.787   se pasó
//	set-2026   ₡1.000.000     ₡900.462   EN RANGO
//
// Se pasó dos meses y SE CORRIGIÓ en el tercero. Eso es lo que un jefe necesita ver y lo que el
// 658 % tapaba por completo. El defecto no era de presentación: el agregado del rango no se puede
// calcular mientras el presupuesto no cubra el rango.
//
// ── QUÉ SE COMPARA EN EL TOTAL (decisión del Director Financiero, 17-nov-2026) ───────────────
//
// El total compara SOLO los meses que tienen presupuesto: ₡3.000.000 contra el gasto de esos tres
// meses. Es la única cifra comparable. Los meses sin presupuesto no se esconden —su gasto se
// informa aparte— pero no entran al porcentaje. Rellenar los meses vacíos con el último monto
// cargado se descartó: inventaría un presupuesto que nadie autorizó.
//
// ── LA PROYECCIÓN DEL MES EN CURSO ───────────────────────────────────────────────────────────
//
// El mes corriente va a medias por definición, así que su «consumido» siempre se ve bajo y avisa
// tarde. Se proyecta a paridad de día con `aParidadDeMes`, la MISMA regla que ya usa el outlook
// del año: no es una predicción fina y supone que el resto del mes se parece a lo que va, pero
// avisa ANTES de pasarse en vez de después.
//
// ── EL OTRO MES QUE MIENTE: EL QUE ESTÁ A MEDIO CLASIFICAR (27-nov-2026) ─────────────────────
//
// Todo lo de arriba es sobre el DENOMINADOR —los meses sin presupuesto—. El numerador tenía el
// mismo agujero y nadie lo decía: el gasto de un área sale de la clasificación, así que un
// movimiento sin partida no tiene departamento y NO PUEDE APARECER ACÁ. En un mes a medio
// clasificar el área se lee como si hubiera gastado menos, el consumido sale bajo y el jefe
// concluye que le queda margen.
//
// Se avisa, NO se excluye: sacar el mes de la tabla le quitaría al jefe el único lugar donde ve
// que ese mes existe. Es la misma decisión que tomó el outlook del año.

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// MesDeMiArea es un mes del área: su presupuesto contra su gasto, comparables entre sí.
type MesDeMiArea struct {
	Periodo string `json:"periodo"`
	// Presupuesto vacío = NO SE CARGÓ para ese mes. Distinto de cero, que sería «este mes no
	// tiene presupuesto a propósito».
	Presupuesto string `json:"presupuesto"`
	Gasto       string `json:"gasto"`
	Movs        int    `json:"movs"`
	// Disponible y ConsumidoPct quedan vacíos sin presupuesto: un porcentaje sin denominador no
	// significa nada, y mostrarlo en cero se lee como «no gastaste».
	Disponible   string `json:"disponible"`
	ConsumidoPct string `json:"consumido_pct"`
	Estado       string `json:"estado"`
	// EnCurso marca el mes corriente: va a medias y no se puede juzgar como uno cerrado.
	EnCurso bool `json:"en_curso"`
	// AMedias marca el mes CERRADO que está cargado pero sin clasificar del todo. Su gasto sale
	// por debajo del real, así que su consumido no se puede leer igual que el de los demás.
	AMedias bool `json:"a_medias,omitempty"`
	// Proyectado y EstadoProyectado solo viajan en el mes en curso Y si tiene presupuesto.
	Proyectado       string `json:"proyectado,omitempty"`
	EstadoProyectado string `json:"estado_proyectado,omitempty"`
}

// MiPresupuestoMensual es el área mes a mes, con el único total que se puede comparar.
type MiPresupuestoMensual struct {
	DepartamentoID string        `json:"departamento_id"`
	Departamento   string        `json:"departamento"`
	Desde          string        `json:"desde"`
	Hasta          string        `json:"hasta"`
	Meses          []MesDeMiArea `json:"meses"`

	// ── El total COMPARABLE: solo los meses con presupuesto ──
	MesesComparables      int    `json:"meses_comparables"`
	PresupuestoComparable string `json:"presupuesto_comparable"`
	GastoComparable       string `json:"gasto_comparable"`
	ConsumidoPct          string `json:"consumido_pct"`
	Estado                string `json:"estado"`

	// ── Lo que queda FUERA del total, para que no desaparezca ──
	MesesSinPresupuesto int    `json:"meses_sin_presupuesto"`
	GastoSinPresupuesto string `json:"gasto_sin_presupuesto"`

	// MesesAMedias son los meses cerrados que están cargados pero a medio clasificar, NOMBRADOS:
	// un aviso que no dice cuáles son no se puede convertir en trabajo.
	//
	// OJO con la trampa de lectura de este archivo: «comparables» acá significa «con presupuesto»,
	// que es otra cosa. Un mes puede tener presupuesto y estar a medias, y al revés.
	MesesAMedias []string `json:"meses_a_medias,omitempty"`

	// Ventana presente = la tabla muestra solo unos días de cada mes, y por eso NO hay presupuesto
	// ni consumido (ver `ventana_dias.go`). La pantalla la usa para esconder esas columnas: sin
	// este campo tendría que deducirlo de que todos los meses salieron «sin presupuesto», que es
	// otra cosa —y que de hecho sería mentira, porque presupuesto hay—.
	Ventana *VentanaDeDias `json:"ventana,omitempty"`
	// Total es lo gastado en TODO lo que la tabla muestra, con ventana o sin ella. Existe para que
	// el encabezado no tenga que sumar `gasto_comparable` + `gasto_sin_presupuesto` y arriesgarse a
	// que las dos mitades dejen de cubrir el total algún día.
	Total string `json:"total"`

	Aviso string `json:"aviso,omitempty"`
	// AvisoClasificacion va aparte del otro a propósito: `Aviso` explica QUÉ MIRA el total —una
	// decisión—, y este dice que el dato está incompleto —un problema con dueño—. Juntarlos en una
	// frase haría que lo segundo se leyera como más de lo primero.
	AvisoClasificacion string `json:"aviso_clasificacion,omitempty"`
}

// MesesEntreInclusive devuelve los períodos «YYYY-MM» de desde a hasta, ambos incluidos.
//
// Se generan TODOS, también los que no tienen ni gasto ni presupuesto: un mes que falta en la
// tabla no se distingue de uno en cero, y «no cargué nada» es justamente lo que hay que ver.
func MesesEntreInclusive(desde, hasta string) []string {
	d, err1 := time.Parse("2006-01", desde)
	h, err2 := time.Parse("2006-01", hasta)
	if err1 != nil || err2 != nil || h.Before(d) {
		return nil
	}
	out := make([]string, 0, 24)
	for t := d; !t.After(h); t = t.AddDate(0, 1, 0) {
		out = append(out, t.Format("2006-01"))
		// Tope de seguridad: un rango corrupto no puede colgar el servidor.
		if len(out) >= 600 {
			break
		}
	}
	return out
}

// ConstruirMesesDeArea arma la tabla mes a mes. Es PURA: recibe todo medido.
//
// `presupuestos` y `gastos` van por período «YYYY-MM». `hoy` decide cuál es el mes en curso, que
// es el único que se proyecta.
//
// `salud` es la clasificación del mes EN TODA LA EMPRESA, y así tiene que ser: lo que no tiene
// partida no tiene departamento, así que el pozo de lo sin clasificar de la empresa es
// exactamente el pozo de lo que no puede llegar a esta pantalla. Un período AUSENTE del mapa
// significa «no se midió», no «está mal»: con `salud` en nil la tabla se comporta como antes.
func ConstruirMesesDeArea(
	hoy time.Time,
	desde, hasta string,
	presupuestos map[string]decimal.Decimal,
	gastos map[string]decimal.Decimal,
	movs map[string]int,
	salud map[string]SaludMes,
	u Umbrales,
) MiPresupuestoMensual {
	res := MiPresupuestoMensual{Desde: desde, Hasta: hasta}
	mesEnCurso := hoy.Format("2006-01")
	diaDeHoy, diasMes := hoy.Day(), diasDelMes(hoy)

	var presupComp, gastoComp, gastoSin decimal.Decimal

	for _, p := range MesesEntreInclusive(desde, hasta) {
		gasto := gastos[p]
		fila := MesDeMiArea{
			Periodo: p,
			Gasto:   gasto.StringFixed(2),
			Movs:    movs[p],
			EnCurso: p == mesEnCurso,
			Estado:  CtrlSinPresupuesto,
		}

		// Se marca ANTES del corte por presupuesto: el mes sin presupuesto también informa su
		// gasto —aparte— y ese gasto está igual de incompleto.
		//
		// El mes EN CURSO no se juzga. Va a medias por definición —la clasificación corre detrás
		// de la carga— y marcarlo todos los meses convertiría el aviso en ruido justo donde la
		// pantalla ya dice «en curso» y proyecta.
		if sm, ok := salud[p]; ok && !fila.EnCurso && sm.Movs > 0 && !esComparable(sm) {
			fila.AMedias = true
			res.MesesAMedias = append(res.MesesAMedias, p)
		}

		presup, tiene := presupuestos[p]
		if !tiene {
			// Sin presupuesto: el gasto se informa pero NO entra al porcentaje.
			gastoSin = gastoSin.Add(gasto)
			res.MesesSinPresupuesto++
			res.Meses = append(res.Meses, fila)
			continue
		}

		fila.Presupuesto = presup.StringFixed(2)
		fila.Disponible = presup.Sub(gasto).StringFixed(2)
		pct := porcentaje(gasto, presup)
		fila.ConsumidoPct = pct.StringFixed(1)
		fila.Estado = estadoDeConsumo(pct, u)

		// El mes en curso va a medias: su consumido se ve bajo y avisaría tarde.
		if fila.EnCurso {
			proy := aParidadDeMes(gasto, diaDeHoy, diasMes)
			fila.Proyectado = proy.StringFixed(2)
			fila.EstadoProyectado = estadoDeConsumo(porcentaje(proy, presup), u)
		}

		presupComp = presupComp.Add(presup)
		gastoComp = gastoComp.Add(gasto)
		res.MesesComparables++
		res.Meses = append(res.Meses, fila)
	}

	res.PresupuestoComparable = presupComp.StringFixed(2)
	res.GastoComparable = gastoComp.StringFixed(2)
	res.GastoSinPresupuesto = gastoSin.StringFixed(2)
	res.Total = gastoComp.Add(gastoSin).StringFixed(2)
	if res.MesesComparables > 0 {
		pct := porcentaje(gastoComp, presupComp)
		res.ConsumidoPct = pct.StringFixed(1)
		res.Estado = estadoDeConsumo(pct, u)
	} else {
		res.Estado = CtrlSinPresupuesto
	}
	res.Aviso = avisoDeCobertura(res)
	res.AvisoClasificacion = avisoDeMesesAMedias(res.MesesAMedias)
	return res
}

// porcentaje de gasto sobre presupuesto. Sin presupuesto devuelve cero: quien llama ya decidió
// que no se muestra.
func porcentaje(gasto, presupuesto decimal.Decimal) decimal.Decimal {
	if !presupuesto.IsPositive() {
		return decimal.Zero
	}
	return gasto.Mul(decimal.NewFromInt(100)).Div(presupuesto).Round(1)
}

// avisoDeCobertura explica por qué el total mira menos meses que el rango.
//
// Es el aviso que faltaba: sin él, el «192 %» de tres meses se lee como si fuera de los once que
// la persona eligió, y ese malentendido es exactamente el que produjo el 658 %.
func avisoDeCobertura(r MiPresupuestoMensual) string {
	total := r.MesesComparables + r.MesesSinPresupuesto
	switch {
	case total == 0:
		return ""
	case r.MesesComparables == 0:
		return "Ninguno de los meses de este rango tiene presupuesto cargado: se muestra lo gastado, " +
			"sin nada contra qué compararlo. Lo carga quien administra el presupuesto en Bancos."
	case r.MesesSinPresupuesto > 0:
		return "El porcentaje compara solo los meses CON presupuesto cargado. Los otros meses del " +
			"rango tienen gasto pero no tienen contra qué medirse, así que van aparte."
	}
	return ""
}

// avisoDeMesesAMedias nombra los meses cargados que todavía están a medio clasificar.
//
// Dice el MECANISMO y no solo el hecho, porque sin él la frase se lee como un detalle técnico de
// Bancos: lo que no tiene partida no tiene departamento, y lo que no tiene departamento no es de
// nadie. El efecto va en la dirección correcta —el gasto se ve MENOS, nunca más—, que es lo que
// convierte el aviso en una decisión: no es que gastaste poco, es que falta cargar.
func avisoDeMesesAMedias(meses []string) string {
	if len(meses) == 0 {
		return ""
	}
	return frasePrefijoAMedias(meses) + " Un movimiento sin partida no tiene departamento, así que " +
		"no se incluye en esta vista: en " + eseMes(len(meses)) + " el gasto del área se muestra por " +
		"debajo del real y el consumo aparece menor de lo que fue."
}

// frasePrefijoAMedias nombra los meses y CONCUERDA EN NÚMERO: «Julio está cargado…» o «Julio y
// Setiembre están cargados…».
//
// El «está(n) cargado(s)» de machote se descartó: el número de meses se sabe, y este aviso lo lee
// un jefe de área —a veces en voz alta, en una reunión— que no tiene por qué resolver paréntesis.
func frasePrefijoAMedias(meses []string) string {
	estan, cargados := "está", "cargado"
	if len(meses) > 1 {
		estan, cargados = "están", "cargados"
	}
	return fmt.Sprintf("%s %s %s pero no están clasificados en su totalidad.", nombrarMesesDelRango(meses), estan, cargados)
}

// eseMes concuerda la segunda mitad de la frase con la primera.
func eseMes(n int) string {
	if n > 1 {
		return "esos meses"
	}
	return "ese mes"
}

// nombrarMesesDelRango nombra los meses como `nombrarMeses`, pero AGREGA EL AÑO cuando la lista
// cruza de un año a otro.
//
// El outlook no lo necesita —mira un año a la vez—, pero acá las dos puntas del rango las elige el
// usuario y puede pedir dos años: «Julio y Julio» es un aviso posible y no se puede trabajar
// sobre él.
func nombrarMesesDelRango(periodos []string) string {
	anios := make(map[int]bool, 2)
	for _, p := range periodos {
		a, _ := partesDePeriodo(p)
		anios[a] = true
	}
	if len(anios) <= 1 {
		return nombrarMeses(periodos)
	}
	conAnio := make([]string, 0, len(periodos))
	for _, p := range periodos {
		a, m := partesDePeriodo(p)
		if m >= 1 && m <= 12 {
			conAnio = append(conAnio, fmt.Sprintf("%s %d", mesesEnEspanol[m], a))
			continue
		}
		conAnio = append(conAnio, p)
	}
	return unirConY(conAnio)
}
