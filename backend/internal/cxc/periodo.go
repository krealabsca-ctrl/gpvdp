// Package cxc implementa Cuentas por Cobrar sobre PARTIDAS ABIERTAS: cada período de
// cada contrato es un cargo con su vencimiento y su saldo, y los cobros se aplican
// contra cargos.
//
// Este archivo es el corazón del módulo y es lógica PURA (sin base de datos): la
// aritmética de períodos y el plan de cargos de un contrato. Si esto está bien, la
// meta del mes, la antigüedad y las modalidades no mensuales salen solas.
package cxc

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Formato de `periodo`, el identificador del cargo dentro del contrato:
//
//	"2026-07"      un ciclo que ocupa el mes (mensual, trimestral, semestral, anual)
//	"2026-07-1Q"   primera quincena
//	"2026-07-2Q"   segunda quincena
//
// Se eligió texto y no una fecha porque es EL MISMO lenguaje que ya usa el sistema de
// origen en el campo `Concepto` de sus pagos («M/JULIO», «1Q/JULIO», «2Q/SEPTIEMBRE»).
// Eso permite casar los cobros históricos con los cargos durante la migración.
const (
	SufijoPrimeraQuincena = "1Q"
	SufijoSegundaQuincena = "2Q"
)

// CargoPlan es un cargo que el generador propone crear. No toca la base: se
// previsualiza, se cuenta y después se confirma.
type CargoPlan struct {
	Periodo string          `json:"periodo"`
	VenceEn string          `json:"vence_en"` // YYYY-MM-DD
	Monto   decimal.Decimal `json:"monto"`
}

// ModalidadCiclo es lo que el generador necesita saber de la modalidad de cobro.
type ModalidadCiclo struct {
	Nombre string
	// MesesCiclo: 1 mensual · 3 trimestral · 6 semestral · 12 anual.
	MesesCiclo int
	// Quincenal: dos cargos por mes en vez de uno.
	Quincenal bool
}

// ContratoParaGenerar son los datos del contrato que el generador consume.
type ContratoParaGenerar struct {
	Numero string
	// FechaPrimerCobro ancla el ciclo. Sin ella no se puede generar nada: no se
	// inventa una fecha de arranque, la fila queda en cuarentena.
	FechaPrimerCobro time.Time
	// DiaPago: día del mes en que vence la cuota (columna «Dias de Pagos»).
	// 0 = no informado; se usa el día de FechaPrimerCobro.
	DiaPago int
	Cuota   decimal.Decimal
	// PlazoCreditoDias: días de crédito de la ASOCIACIÓN que cobra este contrato; 0 si cobra de
	// contado o si el contrato no va por asociación.
	//
	// Con plazo, la fecha de vencimiento NO sale del día de pago: sale del CIERRE DEL PERÍODO
	// cobrado más el plazo. La razón es cómo funciona el cobro por planilla: la asociación deduce
	// la cuota de sus afiliados durante el mes, cierra la planilla al final y recién entonces le
	// paga a la empresa. Exigirle el día 1 —que es el día de pago de 3.565 de los 4.004 contratos
	// de asociación— pondría esa cartera en mora casi todos los días del mes sin que nadie deba nada.
	PlazoCreditoDias int
}

// Errores del generador.
var (
	ErrSinFechaPrimerCobro = fmt.Errorf("cxc: el contrato no tiene fecha de primer cobro")
	ErrCuotaInvalida       = fmt.Errorf("cxc: la cuota debe ser mayor que cero")
	ErrModalidadInvalida   = fmt.Errorf("cxc: modalidad sin ciclo válido")
	ErrRangoInvalido       = fmt.Errorf("cxc: el rango de generación está al revés")
)

// PlanDeCargos calcula los cargos de UN contrato entre `desde` y `hasta`, inclusive.
//
// Propiedades que importan:
//   - Es PURA y determinista: mismas entradas, mismo resultado. Se puede correr mil
//     veces y no cambia nada (la unicidad (contrato, periodo) hace el resto en la base).
//   - El ciclo se ancla en FechaPrimerCobro, no en enero: un contrato trimestral que
//     arrancó en febrero cobra en febrero, mayo, agosto y noviembre.
//   - `desde` recorta el arranque para no fabricar años de historia que nadie pidió;
//     nunca adelanta el ciclo.
//
// El MONTO de todos los cargos es la cuota vigente, porque es el único dato de monto
// que trae el sistema de origen. Para los cargos históricos eso es una aproximación:
// si un contrato cambió de cuota, los períodos viejos quedan con la de hoy. Es la razón
// por la que el importador deja el saldo del origen como informativo y la verdad de lo
// ya pagado llega en la fase 2, al aplicar los cobros.
func PlanDeCargos(c ContratoParaGenerar, m ModalidadCiclo, desde, hasta time.Time) ([]CargoPlan, error) {
	if c.FechaPrimerCobro.IsZero() {
		return nil, ErrSinFechaPrimerCobro
	}
	if c.Cuota.Sign() <= 0 {
		return nil, ErrCuotaInvalida
	}
	if m.MesesCiclo < 1 || m.MesesCiclo > 12 {
		return nil, ErrModalidadInvalida
	}
	if hasta.Before(desde) {
		return nil, ErrRangoInvalido
	}

	// El día de vencimiento sale de DiaPago; si no viene, del día del primer cobro.
	dia := c.DiaPago
	if dia < 1 || dia > 31 {
		dia = c.FechaPrimerCobro.Day()
	}

	out := make([]CargoPlan, 0, 16)
	// Se recorre el ciclo desde el primer cobro. Los períodos anteriores a `desde` se
	// saltan sin romper el paso del ciclo, para no desalinear un trimestral.
	ancla := primerDiaDelMes(c.FechaPrimerCobro)
	finMes := primerDiaDelMes(hasta)
	for mes := ancla; !mes.After(finMes); mes = mes.AddDate(0, m.MesesCiclo, 0) {
		if m.Quincenal {
			for _, q := range quincenasDelMes(mes, dia, c.Cuota, c.PlazoCreditoDias) {
				if dentro(q.VenceEn, desde, hasta) {
					out = append(out, q)
				}
			}
			continue
		}
		vence := conDiaValido(mes, dia)
		if c.PlazoCreditoDias > 0 {
			vence = finDelMes(mes).AddDate(0, 0, c.PlazoCreditoDias)
		}
		if dentro(fecha(vence), desde, hasta) {
			out = append(out, CargoPlan{
				Periodo: mes.Format("2006-01"),
				VenceEn: fecha(vence),
				Monto:   c.Cuota,
			})
		}
	}
	return out, nil
}

// quincenasDelMes arma los dos cargos de un mes quincenal.
//
// PENDIENTE DE CONFIRMAR con la jefatura de cobros: se derivan del `dia_pago` del
// contrato (1Q vence ese día, 2Q quince días después, topado al fin de mes) porque es
// el único dato de vencimiento que trae el origen. Si la operación usa días fijos
// (p. ej. 15 y último), se cambia acá y en un solo lugar.
// quincenasDelMes parte el mes en dos cargos. Con plazo de crédito cada quincena cuenta desde
// SU PROPIO cierre —el 15 y el último día del mes—, no desde el cierre del mes: si las dos
// contaran desde fin de mes, la primera quincena se cobraría quince días más tarde de lo pactado.
// Son 364 contratos, el 92 % de los quincenales de la empresa.
func quincenasDelMes(mes time.Time, dia int, cuota decimal.Decimal, plazo int) []CargoPlan {
	p := mes.Format("2006-01")
	v1 := conDiaValido(mes, dia)
	v2 := conDiaValido(mes, dia+15)
	if plazo > 0 {
		v1 = conDiaValido(mes, 15).AddDate(0, 0, plazo)
		v2 = finDelMes(mes).AddDate(0, 0, plazo)
	}
	// LA CUOTA DEL ARCHIVO ES MENSUAL, aunque el cobro sea quincenal. «Son dos cobros al mes,
	// pero la cuota viene mensual, esa es la diferencia» (Jefatura de Cobros, 22-dic-2026).
	//
	// Antes se cobraba la cuota ENTERA en cada quincena y la deuda de estos contratos salía al
	// doble. Medido contra el saldo que trae el sistema de origen: la razón era exactamente 2,00
	// en los quincenales y 1,00 en los mensuales. CO15319 mostraba 44 cuotas de ₡20.000 =
	// ₡880.000 donde el origen decía ₡430.000; partida en dos, la diferencia se cae a ₡10.000,
	// que es una quincena de desfase.
	//
	// La segunda lleva EL RESTO, no otra división: con una cuota impar, redondear las dos
	// mitades por separado perdería o inventaría un céntimo cada mes, y a 24 cargos por año eso
	// es una cuota que no cuadra con nada. Así las dos quincenas suman siempre el mes exacto.
	primera := cuota.Div(decimal.NewFromInt(2)).Round(2)
	segunda := cuota.Sub(primera)
	return []CargoPlan{
		{Periodo: p + "-" + SufijoPrimeraQuincena, VenceEn: fecha(v1), Monto: primera},
		{Periodo: p + "-" + SufijoSegundaQuincena, VenceEn: fecha(v2), Monto: segunda},
	}
}

// conDiaValido devuelve el día pedido del mes, topado al último día real.
// Un contrato que cobra el 31 vence el 28 de febrero, no el 3 de marzo: correr la
// fecha al mes siguiente movería el cargo de período.
func conDiaValido(mes time.Time, dia int) time.Time {
	ultimo := ultimoDiaDelMes(mes)
	if dia > ultimo {
		dia = ultimo
	}
	if dia < 1 {
		dia = 1
	}
	return time.Date(mes.Year(), mes.Month(), dia, 0, 0, 0, 0, time.UTC)
}

func ultimoDiaDelMes(mes time.Time) int {
	return primerDiaDelMes(mes).AddDate(0, 1, -1).Day()
}

func primerDiaDelMes(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func fecha(t time.Time) string { return t.Format("2006-01-02") }

func dentro(f string, desde, hasta time.Time) bool {
	return f >= fecha(desde) && f <= fecha(hasta)
}

// ---- Lectura del período que trae el sistema de origen ----

// mesesES traduce el nombre del mes como lo escribe el sistema de origen. Incluye
// «SEPT» además de «SET»/«SEP» porque los datos reales traen las tres formas
// («ago-26», «ene-26», «sept-26»): una abreviatura de cuatro letras que rompería un
// parser ingenuo.
var mesesES = map[string]time.Month{
	"ENERO": time.January, "ENE": time.January,
	"FEBRERO": time.February, "FEB": time.February,
	"MARZO": time.March, "MAR": time.March,
	"ABRIL": time.April, "ABR": time.April,
	"MAYO": time.May, "MAY": time.May,
	"JUNIO": time.June, "JUN": time.June,
	"JULIO": time.July, "JUL": time.July,
	"AGOSTO": time.August, "AGO": time.August,
	"SEPTIEMBRE": time.September, "SEPT": time.September, "SET": time.September, "SEP": time.September,
	"OCTUBRE": time.October, "OCT": time.October,
	"NOVIEMBRE": time.November, "NOV": time.November,
	"DICIEMBRE": time.December, "DIC": time.December,
}

// PeriodoDesdeConcepto lee el período que el sistema de origen escribe dentro del campo
// `Concepto` de sus pagos: «M/JULIO - Adepsa Zafiro5000.00», «1Q/JULIO - …»,
// «PAGO TOTAL - M/DICIEMBRE - MEMORIAL 24/7…».
//
// El token se BUSCA en la frase; no se asume que esté al principio. La primera versión
// tomaba como prefijo todo lo anterior a la primera barra, así que el día que el origen
// empezó a anteponer «PAGO TOTAL - » dejó de reconocer el período en el 100 % de los
// pagos —medido sobre el archivo real del 11-12-2026: 0 de 22— sin que nada fallara.
// Un lector que calza con el formato de hoy no avisa cuando el formato cambia; por eso
// ahora el reconocimiento es por token delimitado y no por posición.
//
// `fechaRef` es la fecha del pago (AAAA-MM-DD). El año NO viene en el concepto: se elige,
// entre el año anterior, el de la fecha del pago y el siguiente, el que deja el período
// MÁS CERCA de ese mes. Tomar siempre el año de la fecha del pago mandaba un pago de
// enero que salda «M/DICIEMBRE» a diciembre del año ENTRANTE, doce meses adelante, contra
// un cargo que no existe; y al revés, un adelanto de diciembre a «M/ENERO» caía once meses
// atrás. Empate: gana el pasado, porque en cobranza lo normal es pagar atrasado.
//
// Es la pieza que permite reconstruir la historia de cargos en la migración en vez de
// declarar un saldo inicial a ciegas.
func PeriodoDesdeConcepto(concepto string, fechaRef string) (string, bool) {
	anioRef, mesRef := anioDe(fechaRef), mesDe(fechaRef)
	if anioRef == 0 || mesRef == 0 {
		return "", false
	}
	prefijo, mes, ok := tokenDePeriodo(concepto)
	if !ok {
		return "", false
	}
	base := fmt.Sprintf("%04d-%02d", anioMasCercano(anioRef, mesRef, int(mes)), int(mes))
	if prefijo == "M" {
		return base, true
	}
	return base + "-" + prefijo, true
}

// tokenDePeriodo busca «M/MES», «1Q/MES» o «2Q/MES» en cualquier parte del texto. Devuelve
// el prefijo normalizado y el mes. Lo que está pegado a una barra pero no calza —«24/7» del
// nombre del plan, «X/JULIO»— se salta sin dar por buena la lectura.
func tokenDePeriodo(concepto string) (string, time.Month, bool) {
	t := strings.ToUpper(strings.TrimSpace(concepto))
	const separadores = " -–,.;:()"
	for i := 0; i < len(t); i++ {
		if t[i] != '/' {
			continue
		}
		// Hacia atrás hasta un separador: el prefijo.
		ini := strings.LastIndexAny(t[:i], separadores) + 1
		prefijo := t[ini:i]
		if prefijo != "M" && prefijo != SufijoPrimeraQuincena && prefijo != SufijoSegundaQuincena {
			continue
		}
		// Hacia adelante hasta un separador: el nombre del mes.
		resto := t[i+1:]
		if j := strings.IndexAny(resto, separadores); j >= 0 {
			resto = resto[:j]
		}
		if mes, ok := mesesES[resto]; ok {
			return prefijo, mes, true
		}
	}
	return "", 0, false
}

// anioMasCercano elige el año que deja `mes` lo más cerca posible del mes de referencia.
func anioMasCercano(anioRef, mesRef, mes int) int {
	mejor, mejorDist := anioRef, 1<<30
	for _, a := range []int{anioRef - 1, anioRef, anioRef + 1} {
		d := (a*12 + mes) - (anioRef*12 + mesRef)
		if d < 0 {
			d = -d
		}
		// `<` y no `<=`: el orden del recorrido deja ganar al año menor en los empates,
		// es decir al período PASADO.
		if d < mejorDist {
			mejor, mejorDist = a, d
		}
	}
	return mejor
}

// mesDe lee el mes de una fecha AAAA-MM-DD. 0 si no la puede leer.
func mesDe(fecha string) int {
	if len(fecha) < 7 || fecha[4] != '-' || !esDigito(fecha[5]) || !esDigito(fecha[6]) {
		return 0
	}
	m := int(fecha[5]-'0')*10 + int(fecha[6]-'0')
	if m < 1 || m > 12 {
		return 0
	}
	return m
}

// DiasMora son los días vencidos de un cargo a una fecha dada. Negativo = todavía no
// vence (el tramo ADELANTADO existe porque los datos reales traen días negativos).
func DiasMora(venceEn, hoy time.Time) int {
	return int(hoy.Sub(venceEn).Hours() / 24)
}

// finDelMes es el último día del mes de `t`: el cierre del período cobrado.
func finDelMes(t time.Time) time.Time {
	return primerDiaDelMes(t).AddDate(0, 1, -1)
}
