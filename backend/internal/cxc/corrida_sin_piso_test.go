package cxc

// Cuánto de una corrida depende SOLO del rango elegido.
//
// El piso de cada contrato es su fecha de próximo pago: nada anterior se le cobra, así que
// ampliar el rango hacia atrás no le inventa deuda. Al que no la trae lo gobierna únicamente el
// rango, y cada mes que se agregue le crea una cuota más sin evidencia de que la deba.
//
// Medido contra las dos carteras reales (11-dic): en Valle de Paz 22.142 de 23.144 contratos
// traen piso; en Coopeprofa NINGUNO de los 12.231. Por eso pedir el año en vez del mes pasa de
// 9.803 cargos a 99.074 —unos ₡452 millones— sin que el tope salte: 99.074 cabe debajo de él.
//
// Se prueba sin base: `resumirPlan` es una función pura sobre los contratos y el rango.

import "testing"

func TestLaCorridaDiceCuantoDependeSoloDelRango(t *testing.T) {
	// Tres contratos iguales salvo el piso: dos lo traen, uno no.
	contratos := []ContratoGenerable{
		contratoMensual("2026-01-15", "2026-12-15"),
		contratoMensual("2026-01-15", "2026-12-15"),
		contratoMensual("2026-01-15", ""),
	}
	plan := resumirPlan(contratos, dia("2026-01-01"), dia("2026-12-31"))

	if plan.SinPiso != 1 {
		t.Errorf("sin_piso = %d, se esperaba 1", plan.SinPiso)
	}
	// Los dos con piso generan diciembre y nada más; el que no lo trae, los doce meses.
	if plan.CargosSinPiso != 12 {
		t.Errorf("cargos_sin_piso = %d, se esperaban 12 (el rango entero)", plan.CargosSinPiso)
	}
	if plan.Cargos != 14 {
		t.Errorf("cargos = %d, se esperaban 14 (1+1 con piso, 12 sin piso)", plan.Cargos)
	}
}

// El que SÍ trae piso no cuenta como sin piso aunque su piso sea viejo: ahí la deuda es real.
func TestUnPisoViejoNoEsFaltaDePiso(t *testing.T) {
	plan := resumirPlan(
		[]ContratoGenerable{contratoMensual("2026-01-15", "2026-03-15")},
		dia("2026-01-01"), dia("2026-12-31"))

	if plan.SinPiso != 0 {
		t.Errorf("sin_piso = %d, se esperaba 0: el contrato trae piso, aunque sea viejo", plan.SinPiso)
	}
	if plan.CargosSinPiso != 0 {
		t.Errorf("cargos_sin_piso = %d, se esperaba 0", plan.CargosSinPiso)
	}
	if plan.Cargos == 0 {
		t.Error("se esperaban cargos: un piso viejo SÍ genera deuda real")
	}
}

// Achicar el rango achica lo que cuelga del rango. Es la comprobación que vuelve accionable el
// aviso: si el número no bajara al acortar, no serviría de nada mostrarlo.
func TestAcortarElRangoBajaLoQueCuelgaDelRango(t *testing.T) {
	sinPiso := []ContratoGenerable{contratoMensual("2026-01-15", "")}

	anio := resumirPlan(sinPiso, dia("2026-01-01"), dia("2026-12-31"))
	mes := resumirPlan(sinPiso, dia("2026-12-01"), dia("2026-12-31"))

	if anio.CargosSinPiso <= mes.CargosSinPiso {
		t.Errorf("el año (%d) debería colgar más del rango que el mes (%d)",
			anio.CargosSinPiso, mes.CargosSinPiso)
	}
	if mes.CargosSinPiso != 1 {
		t.Errorf("un mes = %d cargos sin piso, se esperaba 1", mes.CargosSinPiso)
	}
}

// Un contrato excluido o fuera del rango no cuenta como «sin piso»: no va a generar nada.
func TestLoQueNoGeneraNoCuentaComoSinPiso(t *testing.T) {
	futuro := contratoMensual("2027-06-15", "")
	plan := resumirPlan([]ContratoGenerable{futuro}, dia("2026-01-01"), dia("2026-12-31"))

	if plan.FueraDelRango != 1 {
		t.Fatalf("fuera_del_rango = %d, se esperaba 1", plan.FueraDelRango)
	}
	if plan.SinPiso != 0 {
		t.Errorf("sin_piso = %d, se esperaba 0: no genera nada, así que nada cuelga del rango", plan.SinPiso)
	}
}
