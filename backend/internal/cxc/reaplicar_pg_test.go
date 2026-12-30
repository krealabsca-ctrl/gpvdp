package cxc

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// REAPLICAR EL SALDO A FAVOR
//
// Un cobro se aplica contra los cargos que existen cuando entra. Si el cargo nace después, el
// pago se queda a favor para siempre y el contrato aparece moroso teniéndolo todo pagado.
// Medido en Coopeprofa (28-dic-2026): ₡254,8 M a favor de ₡308,8 M cobrados, y 756 contratos
// con plata a favor Y deuda a la vez.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// conSaldoAFavor deja un cobro con plata sin aplicar, que es el estado que se quiere arreglar.
func conSaldoAFavor(t *testing.T, r *pgRepository, empresaID, contratoID, fecha, monto, estado string) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(), `
		INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, saldo_a_favor, estado)
		VALUES ($1::uuid,$2::uuid,$3::date,$4::numeric,$4::numeric,$5) RETURNING id::text`,
		empresaID, contratoID, fecha, monto, estado).Scan(&id)
	if err != nil {
		t.Fatalf("crear cobro a favor: %v", err)
	}
	return id
}

func saldoDelCargo(t *testing.T, r *pgRepository, contratoID, periodo string) string {
	t.Helper()
	var s string
	if err := r.pool.QueryRow(context.Background(),
		`SELECT monto_aplicado::text FROM cargo_cxc WHERE contrato_id=$1::uuid AND periodo=$2`,
		contratoID, periodo).Scan(&s); err != nil {
		t.Fatalf("leer cargo %s: %v", periodo, err)
	}
	return s
}

func TestLaPlataAFavorSaldaElCargoMasViejoPrimero(t *testing.T) {
	// FIFO, la regla que confirmó la Jefatura. No se inventa acá: se reusa AplicarFIFO, el
	// mismo reparto que usa un cobro al entrar por la puerta normal.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)

	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	cargoDePrueba(t, repo, empresaID, k, "2026-02", "2026-02-15", "5000", "0")
	conSaldoAFavor(t, repo, empresaID, k, "2026-03-01", "7000", "APLICADO")

	hecho, err := repo.ReaplicarSaldoAFavor(ctx, empresaID)
	if err != nil {
		t.Fatalf("reaplicar: %v", err)
	}
	if hecho.Aplicado.String() != "7000" {
		t.Errorf("se aplican los 7000; dio %s", hecho.Aplicado.String())
	}
	// Enero se salda entero y febrero queda a medias: 5000 + 2000.
	if got := saldoDelCargo(t, repo, k, "2026-01"); got != "5000.00" {
		t.Errorf("enero queda saldado; dio %s", got)
	}
	if got := saldoDelCargo(t, repo, k, "2026-02"); got != "2000.00" {
		t.Errorf("febrero queda parcial en 2000; dio %s", got)
	}
}

func TestUnCobroReversadoNoVuelveALaCartera(t *testing.T) {
	// LO MÁS PELIGROSO DE TODO: un cobro reversado es plata que NO está. Aplicarla contra un
	// cargo sería dar por pagado algo que nadie pagó, y el contrato saldría de la cola de
	// cobro sin que entrara un colón.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)

	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	conSaldoAFavor(t, repo, empresaID, k, "2026-02-01", "5000", "REVERSADO")

	hecho, err := repo.ReaplicarSaldoAFavor(ctx, empresaID)
	if err != nil {
		t.Fatalf("reaplicar: %v", err)
	}
	if hecho.Aplicado.String() != "0" {
		t.Errorf("un cobro reversado no aplica nada; aplicó %s", hecho.Aplicado.String())
	}
	if got := saldoDelCargo(t, repo, k, "2026-01"); got != "0.00" {
		t.Errorf("y el cargo sigue sin pagar; dio %s", got)
	}
}

func TestVariosCobrosDelMismoContratoNoSobreAplicanUnCargo(t *testing.T) {
	// EL ERROR QUE SE PAGA CARO: si el segundo cobro viera el cargo con su saldo viejo, los
	// dos aplicarían sobre lo mismo y el cargo terminaría con más plata de la que vale. Un
	// cargo sobre-aplicado es la forma silenciosa de perder dinero en un CxC.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)

	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	conSaldoAFavor(t, repo, empresaID, k, "2026-02-01", "4000", "APLICADO")
	conSaldoAFavor(t, repo, empresaID, k, "2026-03-01", "4000", "APLICADO")

	if _, err := repo.ReaplicarSaldoAFavor(ctx, empresaID); err != nil {
		t.Fatalf("reaplicar: %v", err)
	}
	if got := saldoDelCargo(t, repo, k, "2026-01"); got != "5000.00" {
		t.Errorf("el cargo vale 5000 y no puede recibir más; dio %s", got)
	}
	// Y lo que sobró sigue a favor del cliente: 8000 - 5000 = 3000.
	var aFavor string
	if err := repo.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(saldo_a_favor),0)::text FROM cobro_cxc WHERE contrato_id=$1::uuid`, k).
		Scan(&aFavor); err != nil {
		t.Fatalf("leer saldo: %v", err)
	}
	if aFavor != "3000.00" {
		t.Errorf("sobran 3000 a favor; dio %s", aFavor)
	}
}

func TestCorrerlaDosVecesNoAplicaDeMas(t *testing.T) {
	// Se va a correr después de cada generación de cargos. Si no fuera idempotente, cada
	// corrida inflaría lo aplicado y la cartera diría que se cobró más de lo que entró.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)

	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	conSaldoAFavor(t, repo, empresaID, k, "2026-02-01", "5000", "APLICADO")

	if _, err := repo.ReaplicarSaldoAFavor(ctx, empresaID); err != nil {
		t.Fatalf("primera: %v", err)
	}
	// EL SALDO A FAVOR TIENE QUE BAJAR, no solo el cargo subir. Si quedara arriba, esos 5000
	// estarían contados dos veces: aplicados al cargo Y disponibles a favor del cliente.
	var aFavor string
	if err := repo.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(saldo_a_favor),0)::text FROM cobro_cxc WHERE contrato_id=$1::uuid`, k).
		Scan(&aFavor); err != nil {
		t.Fatalf("leer saldo: %v", err)
	}
	if aFavor != "0.00" {
		t.Errorf("tras aplicarlo, no queda plata a favor; dio %s", aFavor)
	}

	segunda, err := repo.ReaplicarSaldoAFavor(ctx, empresaID)
	if err != nil {
		t.Fatalf("segunda: %v", err)
	}
	if segunda.Aplicado.String() != "0" {
		t.Errorf("la segunda corrida no tiene nada que aplicar; aplicó %s", segunda.Aplicado.String())
	}
	if got := saldoDelCargo(t, repo, k, "2026-01"); got != "5000.00" {
		t.Errorf("y el cargo sigue en 5000; dio %s", got)
	}
}

func TestUnCargoAnuladoNoRecibePlata(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)

	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cargo_cxc SET estado='ANULADO' WHERE contrato_id=$1::uuid`, k); err != nil {
		t.Fatalf("anular: %v", err)
	}
	conSaldoAFavor(t, repo, empresaID, k, "2026-02-01", "5000", "APLICADO")

	hecho, err := repo.ReaplicarSaldoAFavor(ctx, empresaID)
	if err != nil {
		t.Fatalf("reaplicar: %v", err)
	}
	if hecho.Aplicado.String() != "0" {
		t.Errorf("un cargo anulado no recibe plata; aplicó %s", hecho.Aplicado.String())
	}
}

func TestLaPlataDeUnaEmpresaNoSaldaCargosDeOtra(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)
	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	conSaldoAFavor(t, repo, empresaID, k, "2026-02-01", "5000", "APLICADO")

	hecho, err := repo.ReaplicarSaldoAFavor(ctx, "11111111-2222-3333-4444-555555555555")
	if err != nil {
		t.Fatalf("reaplicar ajeno: %v", err)
	}
	if hecho.Aplicado.String() != "0" || hecho.Contratos != 0 {
		t.Errorf("desde otra empresa no se toca nada; dio %s en %d contratos",
			hecho.Aplicado.String(), hecho.Contratos)
	}
	if got := saldoDelCargo(t, repo, k, "2026-01"); got != "0.00" {
		t.Errorf("y el cargo quedó intacto; dio %s", got)
	}
}

func TestElPlanMideSinEscribir(t *testing.T) {
	// El plan es lo que se le enseña a quien va a confirmar. Si tocara la plata, confirmarlo
	// sería una formalidad sobre algo ya hecho.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)
	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	conSaldoAFavor(t, repo, empresaID, k, "2026-02-01", "8000", "APLICADO")

	plan, err := repo.PlanDeReaplicacion(ctx, empresaID)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if plan.Contratos != 1 {
		t.Errorf("un contrato con plata y deuda; dio %d", plan.Contratos)
	}
	// SE APLICARÍA EL MENOR DE LOS DOS: hay 8000 a favor pero solo se deben 5000.
	if plan.SeAplicaria.String() != "5000" {
		t.Errorf("se aplicarían 5000, no los 8000 que hay; dio %s", plan.SeAplicaria.String())
	}
	if got := saldoDelCargo(t, repo, k, "2026-01"); got != "0.00" {
		t.Errorf("y el plan no tocó el cargo; dio %s", got)
	}
}

func TestLaReaplicacionQuedaRegistradaCobroPorCobro(t *testing.T) {
	// Sin el renglón en cobro_aplicacion, la plata aparecería aplicada y nadie podría decir
	// qué pago saldó qué cargo. Eso es lo que se mira cuando un cliente reclama.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "5000", "Pago en Oficina", canal)
	cargoDePrueba(t, repo, empresaID, k, "2026-01", "2026-01-15", "5000", "0")
	cobroID := conSaldoAFavor(t, repo, empresaID, k, "2026-02-01", "5000", "APLICADO")

	if _, err := repo.ReaplicarSaldoAFavor(ctx, empresaID); err != nil {
		t.Fatalf("reaplicar: %v", err)
	}
	var n int
	var monto decimal.Decimal
	if err := repo.pool.QueryRow(ctx,
		`SELECT count(*), COALESCE(sum(monto),0) FROM cobro_aplicacion WHERE cobro_id=$1::uuid`,
		cobroID).Scan(&n, &monto); err != nil {
		t.Fatalf("leer aplicaciones: %v", err)
	}
	if n != 1 || monto.String() != "5000" {
		t.Errorf("queda un renglón de 5000; dio %d renglón(es) por %s", n, monto.String())
	}
}
