package cxc

import (
	"context"
	"testing"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// LA COMISIÓN DEL GESTOR
//
// Regla confirmada por la Jefatura el 28-dic-2026: «un % de lo que recuperó». El porcentaje
// vive en COMISION_GESTOR_PCT y nace vacío.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// conGestor deja un contrato a cargo de alguien.
func conGestor(t *testing.T, r *pgRepository, contratoID, gestorID string) {
	t.Helper()
	if _, err := r.pool.Exec(context.Background(),
		`UPDATE contrato_cxc SET gestor_id = $2::uuid WHERE id = $1::uuid`,
		contratoID, gestorID); err != nil {
		t.Fatalf("asignar gestor: %v", err)
	}
}

func TestAlGestorLeTocaElPorcentajeDeLoQueRecupero(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "50000", "Pago en Oficina", canal)
	g := gestorDePrueba(t, repo, empresaID, "LUIS")
	conGestor(t, repo, k, g)
	pagoDe(t, repo, empresaID, k, "2026-02-10", "80000")

	cuadro, err := repo.ComisionesDeGestoresDe(ctx, empresaID, "2026-02-01", "2026-02-15", "3")
	if err != nil {
		t.Fatalf("cuadro: %v", err)
	}
	if len(cuadro.Gestores) != 1 {
		t.Fatalf("un gestor en el cuadro; dio %d", len(cuadro.Gestores))
	}
	if cuadro.Gestores[0].Recuperado.String() != "80000" {
		t.Errorf("recuperó 80000; dio %s", cuadro.Gestores[0].Recuperado.String())
	}
	// 3 % de 80.000 = 2.400.
	if cuadro.Gestores[0].LeToca.String() != "2400" {
		t.Errorf("le tocan 2400; dio %s", cuadro.Gestores[0].LeToca.String())
	}
}

func TestSinPorcentajeDeclaradoElCuadroInformaYNoPaga(t *testing.T) {
	// Un porcentaje inventado por omisión produciría una planilla con cifras que nadie declaró
	// y que alguien podría llegar a pagar. Misma decisión que las metas: se informa sin evaluar.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "50000", "Pago en Oficina", canal)
	conGestor(t, repo, k, gestorDePrueba(t, repo, empresaID, "LUIS"))
	pagoDe(t, repo, empresaID, k, "2026-02-10", "80000")

	cuadro, err := repo.ComisionesDeGestoresDe(ctx, empresaID, "2026-02-01", "2026-02-15", "")
	if err != nil {
		t.Fatalf("cuadro: %v", err)
	}
	if cuadro.Gestores[0].Recuperado.String() != "80000" {
		t.Errorf("lo recuperado SÍ se muestra; dio %s", cuadro.Gestores[0].Recuperado.String())
	}
	if cuadro.TotalLeToca.String() != "0" {
		t.Errorf("pero no se paga nada; dio %s", cuadro.TotalLeToca.String())
	}
}

func TestUnCobroReversadoNoComisiona(t *testing.T) {
	// Pagar comisión por un pago que se deshizo es plata que sale dos veces: la del pago que
	// se devolvió y la del premio por haberlo conseguido.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "50000", "Pago en Oficina", canal)
	conGestor(t, repo, k, gestorDePrueba(t, repo, empresaID, "LUIS"))
	pagoDe(t, repo, empresaID, k, "2026-02-10", "80000")
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cobro_cxc SET estado='REVERSADO' WHERE contrato_id=$1::uuid`, k); err != nil {
		t.Fatalf("reversar: %v", err)
	}

	cuadro, err := repo.ComisionesDeGestoresDe(ctx, empresaID, "2026-02-01", "2026-02-15", "3")
	if err != nil {
		t.Fatalf("cuadro: %v", err)
	}
	if cuadro.TotalRecuperado.String() != "0" || cuadro.TotalLeToca.String() != "0" {
		t.Errorf("un pago reversado no recupera ni comisiona; dio %s recuperado y %s de comisión",
			cuadro.TotalRecuperado.String(), cuadro.TotalLeToca.String())
	}
}

func TestLoQueEntraFueraDelRangoNoCuenta(t *testing.T) {
	// Coopeprofa paga el 8 y el 22: el rango ES la unidad de pago. Si se colara un cobro de
	// otra quincena, se pagaría dos veces la misma plata.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "50000", "Pago en Oficina", canal)
	conGestor(t, repo, k, gestorDePrueba(t, repo, empresaID, "LUIS"))
	pagoDe(t, repo, empresaID, k, "2026-02-10", "80000") // primera quincena
	pagoDe(t, repo, empresaID, k, "2026-02-20", "50000") // segunda

	cuadro, err := repo.ComisionesDeGestoresDe(ctx, empresaID, "2026-02-01", "2026-02-15", "3")
	if err != nil {
		t.Fatalf("cuadro: %v", err)
	}
	if cuadro.TotalRecuperado.String() != "80000" {
		t.Errorf("solo la primera quincena; dio %s", cuadro.TotalRecuperado.String())
	}
}

func TestLaPlataSinGestorSeMuestraYNoSeSumaAlTotal(t *testing.T) {
	// Si se sumara, el cuadro parecería cubrir toda la caja del período. Si se callara, nadie
	// podría explicar por qué la suma de los gestores no da lo cobrado.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	conDueno := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "50000", "Pago en Oficina", canal)
	huerfano := ventaDe(t, repo, empresaID, vend, "ANA", "CO2", "2026-01-05", "50000", "Pago en Oficina", canal)
	conGestor(t, repo, conDueno, gestorDePrueba(t, repo, empresaID, "LUIS"))
	pagoDe(t, repo, empresaID, conDueno, "2026-02-10", "80000")
	pagoDe(t, repo, empresaID, huerfano, "2026-02-10", "25000")

	cuadro, err := repo.ComisionesDeGestoresDe(ctx, empresaID, "2026-02-01", "2026-02-15", "3")
	if err != nil {
		t.Fatalf("cuadro: %v", err)
	}
	if cuadro.TotalRecuperado.String() != "80000" {
		t.Errorf("el total es solo lo que tiene dueño; dio %s", cuadro.TotalRecuperado.String())
	}
	if cuadro.SinGestor.String() != "25000" {
		t.Errorf("y los 25000 huérfanos se muestran aparte; dio %s", cuadro.SinGestor.String())
	}
}

func TestLaCarteraDeUnaEmpresaNoComisionaEnOtra(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	k := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-01-05", "50000", "Pago en Oficina", canal)
	conGestor(t, repo, k, gestorDePrueba(t, repo, empresaID, "LUIS"))
	pagoDe(t, repo, empresaID, k, "2026-02-10", "80000")

	cuadro, err := repo.ComisionesDeGestoresDe(ctx,
		"11111111-2222-3333-4444-555555555555", "2026-02-01", "2026-02-15", "3")
	if err != nil {
		t.Fatalf("cuadro ajeno: %v", err)
	}
	if len(cuadro.Gestores) != 0 || cuadro.TotalRecuperado.String() != "0" {
		t.Errorf("desde otra empresa no se ve nada; dio %d gestores y %s",
			len(cuadro.Gestores), cuadro.TotalRecuperado.String())
	}
}
