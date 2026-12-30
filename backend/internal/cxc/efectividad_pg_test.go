package cxc

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// LA EFECTIVIDAD DEL GESTOR, con el ejemplo que dio la Jefatura de Cobros (22-dic-2026):
//
// «Si tengo 1000 contratos de cuota 1000, el 100 % de la meta es 1 000 000, y el gestor recuperó
// 900 000, entonces su efectividad es 90 %. Adicional, cantidad de contratos cobrados: si esos
// 900k correspondían a 700 contratos, la efectividad por contratos es 70 %.»
//
// Aquí van 10 contratos de ₡1.000 en vez de 1.000, con la misma proporción: 7 contratos pagan y
// entre ellos juntan ₡9.000, porque algunos deben más de una cuota y pagan de más.
func TestLaEfectividadSigueElEjemploDeLaJefatura(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	gestor := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")

	filas := make([]FilaContrato, 0, 10)
	for i := 0; i < 10; i++ {
		filas = append(filas, FilaContrato{
			Numero: numeroDe(i), Cliente: "Cliente", Cuota: decimal.RequireFromString("1000"),
		})
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	if _, err := repo.pool.Exec(ctx, `UPDATE contrato_cxc SET gestor_id = $2::uuid WHERE empresa_id = $1::uuid`,
		empresaID, gestor); err != nil {
		t.Fatalf("asignar: %v", err)
	}
	// 7 contratos pagan ₡9.000 entre todos: seis de ₡1.000 y uno de ₡3.000 (debía tres cuotas).
	montos := map[int]string{0: "1000", 1: "1000", 2: "1000", 3: "1000", 4: "1000", 5: "1000", 6: "3000"}
	for i, m := range montos {
		if _, err := repo.pool.Exec(ctx, `
			INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
			SELECT $1::uuid, id, DATE '2026-11-15', $3::numeric, 'APLICADO'
			  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = $2`,
			empresaID, numeroDe(i), m); err != nil {
			t.Fatalf("cobro de %s: %v", numeroDe(i), err)
		}
	}

	rep, err := repo.EfectividadDeGestores(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("efectividad: %v", err)
	}
	if len(rep.Items) != 1 {
		t.Fatalf("devolvió %d carteras, quería 1", len(rep.Items))
	}
	e := rep.Items[0]
	if e.ContratosCobrables != 10 || e.Meta != "10000.00" {
		t.Errorf("meta = %s sobre %d contratos, quería 10000.00 sobre 10", e.Meta, e.ContratosCobrables)
	}
	if e.Cobrado != "9000.00" {
		t.Errorf("cobrado = %s, quería 9000.00", e.Cobrado)
	}
	if e.EfectividadMonto != "90" {
		t.Errorf("efectividad por monto = %s%%, quería 90%%: es el ejemplo exacto de la Jefatura", e.EfectividadMonto)
	}
	if e.ContratosCobrados != 7 || e.EfectividadContratos != "70" {
		t.Errorf("efectividad por contratos = %s%% sobre %d cobrados, quería 70%% sobre 7",
			e.EfectividadContratos, e.ContratosCobrados)
	}
}

// UN CONTRATO CON VARIOS PAGOS EN EL MES CUENTA UNA VEZ.
//
// «Aplica la sumatoria de todos los pagos del listado en el mismo mes a ese cliente como pago.»
// Si el JOIN de cobros no se agregara antes de unir, el contrato se contaría tantas veces como
// pagos tenga y «contratos cobrables» crecería solo: 374 contratos de noviembre tienen más de
// un pago.
func TestVariosPagosDelMismoMesSonUnSoloContrato(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "CO950001", Cliente: "Paga en tres veces", Cuota: decimal.RequireFromString("9000")},
	}, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	for _, m := range []string{"3000", "3000", "3000"} {
		if _, err := repo.pool.Exec(ctx, `
			INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
			SELECT $1::uuid, id, DATE '2026-11-10', $2::numeric, 'APLICADO'
			  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = 'CO950001'`, empresaID, m); err != nil {
			t.Fatalf("cobro: %v", err)
		}
	}

	rep, err := repo.EfectividadDeGestores(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("efectividad: %v", err)
	}
	e := rep.Total
	if e.ContratosCobrables != 1 {
		t.Errorf("contó %d contratos cobrables y hay 1 con tres pagos", e.ContratosCobrables)
	}
	if e.ContratosCobrados != 1 {
		t.Errorf("contó %d contratos cobrados y es uno solo", e.ContratosCobrados)
	}
	if e.Cobrado != "9000.00" {
		t.Errorf("cobrado = %s, quería 9000.00: los tres pagos del mes se suman", e.Cobrado)
	}
}

// LOS CONTRATOS SIN CUOTA NO SE MIDEN, PERO SU DINERO SE DICE.
//
// En Coopeprofa son 2.450 contratos, y en noviembre entraron ₡5,8 M por ellos. Si entraran al
// numerador sin meta, la efectividad del gestor subiría por contratos que nadie le puso; si se
// escondieran, ₡5,8 M desaparecerían del reporte.
func TestLosContratosSinCuotaQuedanFueraDelCalculoPeroSeCuentan(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "CO960001", Cliente: "Con cuota", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO960002", Cliente: "Sin cuota", Cuota: decimal.Zero},
	}, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	for _, x := range []struct{ numero, monto string }{{"CO960001", "1000"}, {"CO960002", "5000"}} {
		if _, err := repo.pool.Exec(ctx, `
			INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
			SELECT $1::uuid, id, DATE '2026-11-10', $3::numeric, 'APLICADO'
			  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = $2`,
			empresaID, x.numero, x.monto); err != nil {
			t.Fatalf("cobro: %v", err)
		}
	}

	rep, err := repo.EfectividadDeGestores(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("efectividad: %v", err)
	}
	e := rep.Total
	if e.EfectividadMonto != "100" {
		t.Errorf("efectividad = %s%%, quería 100%%: los ₡5.000 sin meta no pueden inflarla", e.EfectividadMonto)
	}
	if e.NoMedibles != 1 || e.CobradoNoMedible != "5000.00" {
		t.Errorf("no medibles = %d por %s, quería 1 por 5000.00: el dinero existe y hay que decirlo",
			e.NoMedibles, e.CobradoNoMedible)
	}
}

// UNA CARTERA SIN CONTRATOS NO TIENE 0 % DE EFECTIVIDAD: NO TIENE EFECTIVIDAD.
//
// Un gestor recién creado, o uno al que le quitaron la cartera, saldría con 0 % y parecería el
// peor del mes. El vacío se dice vacío.
func TestSinCarteraElPorcentajeQuedaEnBlanco(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	rep, err := repo.EfectividadDeGestores(context.Background(), empresaID, "2026-11")
	if err != nil {
		t.Fatalf("efectividad: %v", err)
	}
	if rep.Total.EfectividadMonto != "" || rep.Total.EfectividadContratos != "" {
		t.Errorf("sin cartera devolvió %q y %q, quería vacío",
			rep.Total.EfectividadMonto, rep.Total.EfectividadContratos)
	}
}

func TestElPeriodoMalEscritoSeRechaza(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	for _, malo := range []string{"", "2026", "noviembre", "2026-13-01"} {
		if _, err := repo.EfectividadDeGestores(context.Background(), empresaID, malo); err == nil {
			t.Errorf("aceptó el período %q", malo)
		}
	}
}

func numeroDe(i int) string {
	return "CO94000" + string(rune('0'+i))
}
