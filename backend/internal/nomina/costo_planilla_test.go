package nomina

// El estudio de costo de planilla (26-nov-2026).
//
// Lo que estas pruebas protegen no es la suma —esa se ve— sino las tres decisiones que, si se
// rompen, devuelven un número creíble y equivocado: de qué se compone el costo, entre cuántos
// meses se divide, y cómo se identifican los renglones de pensión.

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
)

// ── Repositorio falso ────────────────────────────────────────────────────────────────────────

func (f *fakeRepo) CostoPorPersona(_ context.Context, _, _, _ string, prefPension, _ []string) ([]CostoPersonaFila, error) {
	f.prefPedidos = append([]string{}, prefPension...)
	return f.costoFilas, nil
}

func (f *fakeRepo) CargasDelRango(_ context.Context, _, _, _ string) ([]CargaFila, error) {
	return f.cargasRango, nil
}

func (f *fakeRepo) MesesConCorrida(_ context.Context, _, _, _ string) (int, error) {
	return f.mesesRango, nil
}

// repoConUnaPersona arma el caso mínimo: una persona, un rango, y los parámetros legales.
func repoConUnaPersona(t *testing.T, mesesConCorrida int) *fakeRepo {
	t.Helper()
	repo := newFakeRepo()
	repo.parametros[2026] = ParametrosDefault2026(2026)
	repo.empleados["emp-1"] = Empleado{ID: "emp-1", Nombre: "María Ramírez", Identificacion: "1-111",
		DepartamentoNombre: "Finanzas", SalarioBase: "500000.00", Activo: true}
	repo.mesesServicio = 24
	repo.mesesRango = mesesConCorrida
	repo.costoFilas = []CostoPersonaFila{{
		EmpleadoID: "emp-1", Nombre: "María Ramírez", Identificacion: "1-111",
		Departamento: "Finanzas", Puesto: "Analista", SalarioBase: "500000.00",
		Bruto: "6000000.00", BaseCCSS: "6000000.00", CCSSObrero: "653400.00", Renta: "0.00",
		Neto: "5346600.00", Patronal: "1663800.00",
		ProvAguinaldo: "499800.00", ProvVacaciones: "249600.00", ProvCesantia: "90000.00",
		AportePension: "711600.00", AporteFCL: "90000.00",
	}}
	return repo
}

// ── El costo es bruto + patronal + provisiones, y el promedio se divide entre los meses REALES ──

// Esta es la cifra de la que cuelga todo lo demás. Las provisiones entran al costo porque son
// derechos YA ganados: dejarlas afuera haría ver la planilla más barata de lo que es.
//
// Y el promedio mensual se divide entre los meses CON CORRIDA, no entre los del calendario.
// Falsificación: con 12 meses de calendario y 10 corridas, dividir entre 12 da 692.683,33 en vez
// de 831.220,00 — un 17 % de descuento inventado, que es exactamente el tipo de error que hace
// que un estudio concluya al revés.
func TestElCostoSumaPatronalYProvisionesYSePromediaSobreLosMesesConCorrida(t *testing.T) {
	repo := repoConUnaPersona(t, 10)
	svc := NewService(repo, nil, nil)

	est, err := svc.EstudioCostoPlanilla(context.Background(), "e1", "2026-01", "2026-12")
	if err != nil {
		t.Fatalf("estudio: %v", err)
	}
	// 6.000.000 + 1.663.800 + (499.800 + 249.600 + 90.000) = 8.503.200
	if est.Total.CostoTotal != "8503200.00" {
		t.Errorf("costo total = %s, quiere 8503200.00 (bruto + patronal + provisiones)", est.Total.CostoTotal)
	}
	if est.Total.Provisiones != "839400.00" {
		t.Errorf("provisiones = %s, quiere 839400.00", est.Total.Provisiones)
	}
	if est.Meses != 10 {
		t.Errorf("meses = %d, quiere 10 (los que tienen corrida, no los del calendario)", est.Meses)
	}
	if est.Total.PromedioMensual != "850320.00" {
		t.Errorf("promedio mensual = %s, quiere 850320.00 (8.503.200 ÷ 10 meses CON corrida)",
			est.Total.PromedioMensual)
	}
	// Por cada ₡100 de salario bruto, la planilla cuesta ₡141,72.
	if est.Total.CostoPor100 != "141.72" {
		t.Errorf("costo por 100 = %s, quiere 141.72", est.Total.CostoPor100)
	}
}

// ── Los renglones de pensión se buscan por CÓDIGO, no por nombre ─────────────────────────────

// La empresa puede renombrar una carga desde Parámetros. Si el estudio buscara el texto
// «CCSS · IVM», una empresa que la llame «Pensión IVM» vería ₡0 de aporte a pensión sin que
// nada falle — un cero que parece un dato.
//
// Falsificación: cambiar el armado para que use un literal en vez de `c.Nombre` del parámetro
// hace que este test encuentre el prefijo viejo y falle.
func TestLosRenglonesDePensionSeBuscanPorCodigoYNoPorNombre(t *testing.T) {
	repo := repoConUnaPersona(t, 12)
	p := ParametrosDefault2026(2026)
	for i := range p.Cargas {
		switch p.Cargas[i].Codigo {
		case "IVM_PAT":
			p.Cargas[i].Nombre = "Pensión IVM — nombre propio de la empresa"
		case "IVM_OBR":
			p.Cargas[i].Nombre = "Pensión IVM obrera"
		case "ROP":
			p.Cargas[i].Nombre = "Complementaria"
		}
	}
	repo.parametros[2026] = p
	svc := NewService(repo, nil, nil)

	est, err := svc.EstudioCostoPlanilla(context.Background(), "e1", "2026-01", "2026-12")
	if err != nil {
		t.Fatalf("estudio: %v", err)
	}
	quiere := map[string]bool{
		"Pensión IVM — nombre propio de la empresa (%": false,
		"Pensión IVM obrera (%":                        false,
		"Complementaria (%":                            false,
	}
	for _, p := range repo.prefPedidos {
		if _, ok := quiere[p]; ok {
			quiere[p] = true
		}
	}
	for pref, hallado := range quiere {
		if !hallado {
			t.Errorf("no se pidió el prefijo %q: el aporte a pensión de esa empresa saldría en cero", pref)
		}
	}
	// Y el prefijo termina en " (%" porque el renglón guarda el porcentaje pegado al nombre:
	// con el nombre entero, cambiar 5,58 % a 5,60 % dejaría de sumar sin avisar.
	for _, p := range repo.prefPedidos {
		if !strings.HasSuffix(p, " (%") {
			t.Errorf("el prefijo %q no termina en \" (%%\": no calzaría si cambia el porcentaje", p)
		}
	}
	if !est.Personas[0].Derechos.Identificado {
		t.Error("se marcó como NO identificado habiendo códigos de pensión en los parámetros")
	}
}

// Si no se pudo resolver ningún renglón de pensión, hay que DECIRLO. Un ₡0 silencioso en la
// columna de aporte a pensión se lee como «esta persona no aporta», que es una afirmación
// distinta de «no lo pudimos identificar».
func TestSinCodigosDePensionElAporteSeMarcaNoIdentificado(t *testing.T) {
	repo := repoConUnaPersona(t, 12)
	p := ParametrosDefault2026(2026)
	cargas := make([]Carga, 0, len(p.Cargas))
	for _, c := range p.Cargas {
		if c.Codigo == "IVM_OBR" || c.Codigo == "IVM_PAT" || c.Codigo == "ROP" {
			continue
		}
		cargas = append(cargas, c)
	}
	p.Cargas = cargas
	repo.parametros[2026] = p
	svc := NewService(repo, nil, nil)

	est, err := svc.EstudioCostoPlanilla(context.Background(), "e1", "2026-01", "2026-12")
	if err != nil {
		t.Fatalf("estudio: %v", err)
	}
	if est.Personas[0].Derechos.Identificado {
		t.Error("se dio por identificado el aporte a pensión sin ningún código que lo componga")
	}
}

// ── Los derechos salen de la MISMA consulta de saldo que usa el resto del sistema ────────────

// El saldo de vacaciones es un derecho laboral: si el estudio lo recalculara por su cuenta,
// habría dos verdades sobre los mismos días. Acá se comprueba que el número viene del saldo
// (24 meses × 1 día) y no de la provisión de vacaciones de la colilla.
func TestLosDiasDeVacacionesVienenDelSaldoYNoDeLaProvision(t *testing.T) {
	repo := repoConUnaPersona(t, 12)
	svc := NewService(repo, nil, nil)

	est, err := svc.EstudioCostoPlanilla(context.Background(), "e1", "2026-01", "2026-12")
	if err != nil {
		t.Fatalf("estudio: %v", err)
	}
	d := est.Personas[0].Derechos
	if d.VacacionesDiasAcumulados != "24.00" {
		t.Errorf("días acumulados = %s, quiere 24.00 (24 meses × 1 día del parámetro)",
			d.VacacionesDiasAcumulados)
	}
	if d.VacacionesDiasPendientes != "24.00" {
		t.Errorf("días pendientes = %s, quiere 24.00", d.VacacionesDiasPendientes)
	}
	// Y lo provisionado se reporta como provisionado, no como liquidación legal.
	if d.AguinaldoProvisionado != "499800.00" || d.CesantiaProvisionada != "90000.00" {
		t.Errorf("provisiones del derecho = %s / %s, quiere 499800.00 / 90000.00",
			d.AguinaldoProvisionado, d.CesantiaProvisionada)
	}
}

// ── Una empresa sin planilla no puede tumbar la pantalla ─────────────────────────────────────

// Es el estado normal de una empresa nueva, y los porcentajes dividen entre el bruto. Sin la
// guarda, entrar a la pantalla antes de la primera corrida sería un pánico.
func TestUnaEmpresaSinCorridasDevuelveCerosYNoRevienta(t *testing.T) {
	repo := newFakeRepo()
	repo.parametros[2026] = ParametrosDefault2026(2026)
	svc := NewService(repo, nil, nil)

	est, err := svc.EstudioCostoPlanilla(context.Background(), "e1", "2026-01", "2026-12")
	if err != nil {
		t.Fatalf("estudio sin corridas: %v", err)
	}
	if est.Total.CostoTotal != "0.00" || est.Total.CostoPor100 != "0.00" {
		t.Errorf("totales = %s / %s, quiere 0.00 / 0.00", est.Total.CostoTotal, est.Total.CostoPor100)
	}
	if est.Total.PromedioMensual != "0.00" {
		t.Errorf("promedio = %s, quiere 0.00 (no se divide entre cero meses)", est.Total.PromedioMensual)
	}
	if len(est.Personas) != 0 {
		t.Errorf("salieron %d personas de una empresa sin planilla", len(est.Personas))
	}
}

// ── El rango se valida ───────────────────────────────────────────────────────────────────────

// Un rango al revés devolvería silenciosamente cero filas, que se lee como «no hay costo».
// Y uno enorme recorre el detalle de cada colilla de cada mes.
func TestElRangoInvalidoSeRechaza(t *testing.T) {
	repo := repoConUnaPersona(t, 12)
	svc := NewService(repo, nil, nil)

	casos := []struct {
		nombre       string
		desde, hasta string
	}{
		{"al revés", "2026-12", "2026-01"},
		{"formato que no es YYYY-MM", "2026-01-01", "2026-12"},
		{"más largo que el tope", "2024-01", "2030-12"},
		{"antes de que el sistema exista", "2019-01", "2019-12"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if _, err := svc.EstudioCostoPlanilla(context.Background(), "e1", c.desde, c.hasta); !errors.Is(err, ErrMesInvalido) {
				t.Errorf("err = %v, quiere ErrMesInvalido", err)
			}
		})
	}
}

// ── El departamento pesa lo que pesa ─────────────────────────────────────────────────────────

// Con dos departamentos, el porcentaje de cada uno tiene que sumar 100: es la cifra con la que
// alguien decide dónde mirar primero.
func TestElPesoDeCadaDepartamentoSumaCien(t *testing.T) {
	repo := repoConUnaPersona(t, 12)
	repo.costoFilas = append(repo.costoFilas, CostoPersonaFila{
		EmpleadoID: "emp-2", Nombre: "Ana Soto", Identificacion: "2-222",
		Departamento: "Operaciones", Puesto: "Jefa", SalarioBase: "1000000.00",
		Bruto: "2000000.00", BaseCCSS: "2000000.00", CCSSObrero: "217800.00", Renta: "0.00",
		Neto: "1782200.00", Patronal: "554600.00",
		ProvAguinaldo: "166600.00", ProvVacaciones: "83200.00", ProvCesantia: "30000.00",
		AportePension: "237200.00", AporteFCL: "30000.00",
	})
	svc := NewService(repo, nil, nil)

	est, err := svc.EstudioCostoPlanilla(context.Background(), "e1", "2026-01", "2026-12")
	if err != nil {
		t.Fatalf("estudio: %v", err)
	}
	if len(est.Departamentos) != 2 {
		t.Fatalf("salieron %d departamentos, se esperaban 2", len(est.Departamentos))
	}
	suma := 0.0
	for _, d := range est.Departamentos {
		pct, err := strconv.ParseFloat(d.PctDelCosto, 64)
		if err != nil {
			t.Fatalf("porcentaje ilegible %q: %v", d.PctDelCosto, err)
		}
		suma += pct
		if d.Personas != 1 {
			t.Errorf("%s tiene %d personas, quiere 1", d.Departamento, d.Personas)
		}
	}
	if suma < 99.99 || suma > 100.01 {
		t.Errorf("los departamentos suman %.2f %%, quiere 100", suma)
	}
}
