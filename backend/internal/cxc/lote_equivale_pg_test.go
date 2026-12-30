package cxc

import (
	"context"
	"fmt"
	"testing"

	"github.com/shopspring/decimal"
)

// retrato es lo que quedó escrito tras una carga: la plata, su reparto y el estado de cada
// cargo. Si los dos caminos producen el mismo retrato, reparten igual.
type retrato struct {
	cobros       int
	montoTotal   string
	saldoAFavor  string
	aplicaciones []string
	cargos       []string
}

func retratoDe(t *testing.T, repo *pgRepository, empresaID string) retrato {
	t.Helper()
	ctx := context.Background()
	var r retrato
	if err := repo.pool.QueryRow(ctx, `
		SELECT count(*), COALESCE(sum(monto),0)::text, COALESCE(sum(saldo_a_favor),0)::text
		  FROM cobro_cxc WHERE empresa_id = $1::uuid`,
		empresaID).Scan(&r.cobros, &r.montoTotal, &r.saldoAFavor); err != nil {
		t.Fatalf("retrato de cobros: %v", err)
	}
	// Las aplicaciones se miran por CARGO y consecutivo, no por id de cobro: los ids son
	// distintos entre corridas y no dicen nada sobre el reparto.
	rows, err := repo.pool.Query(ctx, `
		SELECT k.consecutivo || ' → ' || g.periodo || ' ' || a.monto::text || ' parcial=' || a.parcial::text
		  FROM cobro_aplicacion a
		  JOIN cobro_cxc k ON k.id = a.cobro_id
		  JOIN cargo_cxc g ON g.id = a.cargo_id
		 WHERE a.empresa_id = $1::uuid ORDER BY 1`, empresaID)
	if err != nil {
		t.Fatalf("retrato de aplicaciones: %v", err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatalf("scan: %v", err)
		}
		r.aplicaciones = append(r.aplicaciones, s)
	}
	rows.Close()

	rows2, err := repo.pool.Query(ctx, `
		SELECT c.numero || ' ' || g.periodo || ' ' || g.monto_aplicado::text || ' ' || g.estado
		  FROM cargo_cxc g JOIN contrato_cxc c ON c.id = g.contrato_id
		 WHERE g.empresa_id = $1::uuid ORDER BY 1`, empresaID)
	if err != nil {
		t.Fatalf("retrato de cargos: %v", err)
	}
	for rows2.Next() {
		var s string
		if err := rows2.Scan(&s); err != nil {
			t.Fatalf("scan: %v", err)
		}
		r.cargos = append(r.cargos, s)
	}
	rows2.Close()
	return r
}

func mismoRetrato(t *testing.T, caso string, a, b retrato) {
	t.Helper()
	if a.cobros != b.cobros {
		t.Errorf("%s: cobros %d de a uno contra %d en lote", caso, a.cobros, b.cobros)
	}
	if a.montoTotal != b.montoTotal {
		t.Errorf("%s: monto %s contra %s", caso, a.montoTotal, b.montoTotal)
	}
	if a.saldoAFavor != b.saldoAFavor {
		t.Errorf("%s: saldo a favor %s contra %s — ESTO ES PLATA DEL CLIENTE",
			caso, a.saldoAFavor, b.saldoAFavor)
	}
	if len(a.aplicaciones) != len(b.aplicaciones) {
		t.Fatalf("%s: %d aplicaciones de a uno contra %d en lote\n  uno: %v\n  lote: %v",
			caso, len(a.aplicaciones), len(b.aplicaciones), a.aplicaciones, b.aplicaciones)
	}
	for i := range a.aplicaciones {
		if a.aplicaciones[i] != b.aplicaciones[i] {
			t.Errorf("%s: aplicación %d: %q contra %q", caso, i, a.aplicaciones[i], b.aplicaciones[i])
		}
	}
	for i := range a.cargos {
		if i < len(b.cargos) && a.cargos[i] != b.cargos[i] {
			t.Errorf("%s: cargo %d: %q contra %q", caso, i, a.cargos[i], b.cargos[i])
		}
	}
}

// cargarDeLasDosFormas corre las mismas entradas por los dos caminos, en bases separadas, y
// devuelve los dos retratos.
func cargarDeLasDosFormas(t *testing.T, armar func(*pgRepository, string) []CobroInput) (retrato, retrato) {
	t.Helper()
	ctx := context.Background()

	repoA, empA := baseDeCartera(t)
	entradasA := armar(repoA, empA)
	for _, in := range entradasA {
		if _, err := repoA.RegistrarCobro(ctx, empA, in, ""); err != nil {
			t.Fatalf("de a uno: %v", err)
		}
	}

	repoB, empB := baseDeCartera(t)
	entradasB := armar(repoB, empB)
	if _, err := repoB.RegistrarCobrosEnLote(ctx, empB, entradasB, ""); err != nil {
		t.Fatalf("en lote: %v", err)
	}
	return retratoDe(t, repoA, empA), retratoDe(t, repoB, empB)
}

// conCartera deja contratos y cargos listos y devuelve los números de contrato.
func conCartera(t *testing.T, repo *pgRepository, empresaID string, contratos int, cargosPorContrato int) []string {
	t.Helper()
	ctx := context.Background()
	var canalID string
	if err := repo.pool.QueryRow(ctx,
		`INSERT INTO cxc_forma_pago (empresa_id, nombre) VALUES ($1::uuid, 'Pago en Oficina')
		 RETURNING id::text`, empresaID).Scan(&canalID); err != nil {
		t.Fatalf("canal: %v", err)
	}
	filas := []FilaContrato{}
	for i := 0; i < contratos; i++ {
		filas = append(filas, FilaContrato{
			Numero: fmt.Sprintf("EQ%03d", i), Cliente: fmt.Sprintf("Cliente %d", i),
			Cuota: decimal.NewFromInt(5000), FechaInicial: "2026-01-10",
			FormaPago: "Pago en Oficina",
		})
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Pago en Oficina": canalID},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("contratos: %v", err)
	}
	for m := 1; m <= cargosPorContrato; m++ {
		if _, err := repo.pool.Exec(ctx, fmt.Sprintf(`
			INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, estado)
			SELECT empresa_id, id, '2026-%02d', '2026-%02d-10'::date, 5000, 'ABIERTO'
			  FROM contrato_cxc WHERE empresa_id = $1::uuid`, m, m), empresaID); err != nil {
			t.Fatalf("cargos: %v", err)
		}
	}
	nums := []string{}
	for i := 0; i < contratos; i++ {
		nums = append(nums, fmt.Sprintf("EQ%03d", i))
	}
	return nums
}

func TestElLoteRepartreIgualQueElCaminoDeAUno(t *testing.T) {
	// LA PRUEBA QUE AUTORIZA EL CAMBIO. El camino nuevo es 153 veces más rápido, pero reparte
	// dinero: si no deja la base exactamente igual que el de siempre, la velocidad no sirve
	// de nada. Se comparan plata, reparto cargo por cargo y estado de cada cargo.
	uno, lote := cargarDeLasDosFormas(t, func(repo *pgRepository, emp string) []CobroInput {
		nums := conCartera(t, repo, emp, 20, 3)
		out := []CobroInput{}
		for i, n := range nums {
			// Montos variados a propósito: exacto, de menos, de más y partido.
			montos := []string{"5000", "3000", "17000", "7500"}
			out = append(out, CobroInput{
				Contrato: n, Consecutivo: fmt.Sprintf("E%04d", i),
				FechaPago: "2026-03-15", Monto: decimal.RequireFromString(montos[i%4]),
				FormaPago: "Pago en Oficina", Origen: "ARCHIVO",
			})
		}
		return out
	})
	mismoRetrato(t, "reparto variado", uno, lote)
}

func TestDosCobrosDelMismoContratoEnElMismoArchivo(t *testing.T) {
	// El caso que un lote puede arruinar: el segundo cobro tiene que ver el saldo que dejó el
	// primero. Si el lote leyera los cargos una vez y aplicara los dos contra el saldo
	// original, pagaría dos veces el mismo cargo.
	uno, lote := cargarDeLasDosFormas(t, func(repo *pgRepository, emp string) []CobroInput {
		nums := conCartera(t, repo, emp, 1, 4)
		return []CobroInput{
			{Contrato: nums[0], Consecutivo: "A1", FechaPago: "2026-03-01",
				Monto: decimal.NewFromInt(6000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO"},
			{Contrato: nums[0], Consecutivo: "A2", FechaPago: "2026-03-02",
				Monto: decimal.NewFromInt(6000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO"},
			{Contrato: nums[0], Consecutivo: "A3", FechaPago: "2026-03-03",
				Monto: decimal.NewFromInt(9000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO"},
		}
	})
	mismoRetrato(t, "tres cobros al mismo contrato", uno, lote)
}

func TestElCobroSinContratoEntraIgualPorLosDosCaminos(t *testing.T) {
	// La plata que llegó no se descarta porque su contrato no esté en la cartera: entra a
	// «sin identificar» para que alguien la resuelva.
	uno, lote := cargarDeLasDosFormas(t, func(repo *pgRepository, emp string) []CobroInput {
		nums := conCartera(t, repo, emp, 2, 1)
		return []CobroInput{
			{Contrato: nums[0], Consecutivo: "S1", FechaPago: "2026-03-01",
				Monto: decimal.NewFromInt(5000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO"},
			{Contrato: "NO-EXISTE", Consecutivo: "S2", FechaPago: "2026-03-02",
				Monto: decimal.NewFromInt(4000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO"},
			{Contrato: "", Consecutivo: "S3", FechaPago: "2026-03-03",
				Monto: decimal.NewFromInt(3000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO"},
		}
	})
	mismoRetrato(t, "cobros sin contrato", uno, lote)
}

func TestReimportarElMismoArchivoNoDuplicaEnLote(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	nums := conCartera(t, repo, empresaID, 3, 2)
	entradas := []CobroInput{}
	for i, n := range nums {
		entradas = append(entradas, CobroInput{
			Contrato: n, Consecutivo: fmt.Sprintf("D%03d", i), FechaPago: "2026-03-10",
			Monto: decimal.NewFromInt(5000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO",
			IdempotencyKey: fmt.Sprintf("dup-%d", i),
		})
	}
	primera, err := repo.RegistrarCobrosEnLote(ctx, empresaID, entradas, "")
	if err != nil {
		t.Fatalf("primera carga: %v", err)
	}
	if primera.Registrados != 3 {
		t.Fatalf("la primera registra 3, dio %d", primera.Registrados)
	}
	antes := retratoDe(t, repo, empresaID)

	segunda, err := repo.RegistrarCobrosEnLote(ctx, empresaID, entradas, "")
	if err != nil {
		t.Fatalf("segunda carga: %v", err)
	}
	if segunda.Registrados != 0 || segunda.Repetidos != 3 {
		t.Errorf("la segunda no registra nada y marca 3 repetidos; dio %d y %d",
			segunda.Registrados, segunda.Repetidos)
	}
	mismoRetrato(t, "reimportar", antes, retratoDe(t, repo, empresaID))
}

func TestElArchivoQueTraeLaMismaFilaDosVeces(t *testing.T) {
	// Un archivo con la fila repetida es cosa corriente. La segunda NO puede entrar como cobro
	// nuevo: sería plata duplicada que nadie recibió.
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	nums := conCartera(t, repo, empresaID, 1, 2)
	fila := CobroInput{
		Contrato: nums[0], Consecutivo: "REPE", FechaPago: "2026-03-10",
		Monto: decimal.NewFromInt(5000), FormaPago: "Pago en Oficina", Origen: "ARCHIVO",
	}
	res, err := repo.RegistrarCobrosEnLote(ctx, empresaID, []CobroInput{fila, fila}, "")
	if err != nil {
		t.Fatalf("lote: %v", err)
	}
	if res.Registrados != 1 || res.Repetidos != 1 {
		t.Errorf("entra una y la otra se marca repetida; dio %d registradas y %d repetidas",
			res.Registrados, res.Repetidos)
	}
	var n int
	if err := repo.pool.QueryRow(ctx,
		`SELECT count(*) FROM cobro_cxc WHERE empresa_id=$1::uuid`, empresaID).Scan(&n); err != nil {
		t.Fatalf("contar: %v", err)
	}
	if n != 1 {
		t.Errorf("tiene que quedar UN cobro, hay %d", n)
	}
}
