package cxc

import (
	"testing"

	"github.com/shopspring/decimal"
)

// EL CASO QUE MOTIVÓ TODO ESTO: 3.565 contratos de asociación con día de pago 1. Sin crédito, la
// cuota de diciembre vence el 1-dic y la cartera queda en mora desde el día 2, aunque la
// asociación todavía ni ha cerrado la planilla del mes que está cobrando.
func TestLaCuotaDeAsociacionVenceAlCierreDelMesMasElPlazo(t *testing.T) {
	base := ContratoParaGenerar{
		Numero:           "CO-ASO",
		FechaPrimerCobro: dia("2026-12-01"),
		DiaPago:          1,
		Cuota:            decimal.NewFromInt(4000),
	}
	mensual := ModalidadCiclo{MesesCiclo: 1}

	sinCredito, err := PlanDeCargos(base, mensual, dia("2026-12-01"), dia("2027-02-28"))
	if err != nil {
		t.Fatalf("sin crédito: %v", err)
	}
	if sinCredito[0].VenceEn != "2026-12-01" {
		t.Errorf("sin crédito debía vencer el día de pago; dio %q", sinCredito[0].VenceEn)
	}

	conCredito := base
	conCredito.PlazoCreditoDias = 30
	cargos, err := PlanDeCargos(conCredito, mensual, dia("2026-12-01"), dia("2027-02-28"))
	if err != nil {
		t.Fatalf("con crédito: %v", err)
	}
	// Diciembre cierra el 31; más 30 días de crédito = 30 de enero.
	if cargos[0].Periodo != "2026-12" || cargos[0].VenceEn != "2027-01-30" {
		t.Errorf("cuota de %s vence %q; se esperaba 2026-12 venciendo 2027-01-30",
			cargos[0].Periodo, cargos[0].VenceEn)
	}
	// Y el depósito real que el propio sistema observó —días 8 a 11 del mes siguiente— tiene que
	// caer DENTRO del plazo. Si no, el arreglo no sirvió de nada.
	deposito := dia("2027-01-11")
	if !deposito.Before(dia(cargos[0].VenceEn)) {
		t.Errorf("el depósito del %s quedó fuera del plazo que vence %s",
			deposito.Format("2006-01-02"), cargos[0].VenceEn)
	}
}

// Cada quincena cuenta desde SU cierre. Si las dos contaran desde fin de mes, la primera se
// cobraría quince días tarde: son 364 contratos, el 92 % de los quincenales de la empresa.
func TestCadaQuincenaCuentaDesdeSuPropioCierre(t *testing.T) {
	c := ContratoParaGenerar{
		Numero:           "CO-QUIN",
		FechaPrimerCobro: dia("2026-12-01"),
		DiaPago:          1,
		Cuota:            decimal.NewFromInt(2000),
		PlazoCreditoDias: 30,
	}
	cargos, err := PlanDeCargos(c, ModalidadCiclo{MesesCiclo: 1, Quincenal: true},
		dia("2026-12-01"), dia("2027-03-31"))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	var q1, q2 string
	for _, g := range cargos {
		switch g.Periodo {
		case "2026-12-1Q":
			q1 = g.VenceEn
		case "2026-12-2Q":
			q2 = g.VenceEn
		}
	}
	if q1 != "2027-01-14" {
		t.Errorf("1Q de diciembre: cierra el 15 + 30 días = 2027-01-14; dio %q", q1)
	}
	if q2 != "2027-01-30" {
		t.Errorf("2Q de diciembre: cierra el 31 + 30 días = 2027-01-30; dio %q", q2)
	}
	if q1 == q2 {
		t.Error("las dos quincenas no pueden vencer el mismo día")
	}
}

// Plazo 0 = paga de contado: el contrato se comporta exactamente como antes del cambio.
func TestSinPlazoNadaCambia(t *testing.T) {
	c := ContratoParaGenerar{
		Numero:           "CO-DIR",
		FechaPrimerCobro: dia("2026-12-01"),
		DiaPago:          23,
		Cuota:            decimal.NewFromInt(5000),
	}
	cargos, err := PlanDeCargos(c, ModalidadCiclo{MesesCiclo: 1}, dia("2026-12-01"), dia("2026-12-31"))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(cargos) != 1 || cargos[0].VenceEn != "2026-12-23" {
		t.Errorf("un contrato directo debe seguir venciendo su día de pago; dio %+v", cargos)
	}
}

// Febrero: el cierre es el 28 (o 29), no el 30 ni el 31.
func TestElCierreDeFebreroEsElUltimoDiaReal(t *testing.T) {
	c := ContratoParaGenerar{
		Numero:           "CO-FEB",
		FechaPrimerCobro: dia("2027-02-01"),
		DiaPago:          1,
		Cuota:            decimal.NewFromInt(1000),
		PlazoCreditoDias: 30,
	}
	cargos, err := PlanDeCargos(c, ModalidadCiclo{MesesCiclo: 1}, dia("2027-02-01"), dia("2027-04-30"))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	// 2027 no es bisiesto: febrero cierra el 28, más 30 días = 30 de marzo.
	if cargos[0].VenceEn != "2027-03-30" {
		t.Errorf("febrero de 2027 cierra el 28 y vence el 2027-03-30; dio %q", cargos[0].VenceEn)
	}
}
