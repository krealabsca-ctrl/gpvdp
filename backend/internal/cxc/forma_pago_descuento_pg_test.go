package cxc

import (
	"context"
	"testing"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// LA COMISIÓN DEL CANAL: existía en la base y en el cálculo, y NO SE PODÍA ESCRIBIR.
//
// La Jefatura lo describió así: «al vendedor durante ese plazo el 50 % de lo pagado es para él
// y el otro para la empresa, solo que hay formas de pago que se le paga el neto por las
// comisiones bancarias o asociaciones».
//
// La segunda mitad de esa frase estaba a medias: la columna `descuento_pct` existía desde el
// día uno, el motor del arrastre la respeta, pero ninguna pantalla ni endpoint la escribía. Las
// cinco formas de pago de Coopeprofa estaban en 0,00 y no había cómo cambiarlas. Es el mismo
// patrón del campo de dueño en CxP: base y API lo tenían, y faltaba SOLO el formulario.
// ─────────────────────────────────────────────────────────────────────────────────────────────

func TestLaComisionDelCanalSeGuarda(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Tarjeta", 1)

	pct := "3.50"
	if err := repo.ActualizarFormaPago(ctx, empresaID, canal, nil, nil, &pct, nil); err != nil {
		t.Fatalf("guardar la comisión: %v", err)
	}

	var guardado string
	if err := repo.pool.QueryRow(ctx,
		`SELECT descuento_pct::text FROM cxc_forma_pago WHERE id = $1::uuid`, canal).
		Scan(&guardado); err != nil {
		t.Fatalf("releer: %v", err)
	}
	if guardado != "3.50" {
		t.Errorf("la comisión quedó en 3,50; dio %q", guardado)
	}
}

func TestLosDiasDeArranqueSeGuardanPorElMismoCamino(t *testing.T) {
	// Los 90 días de las asociaciones venían de una migración y tampoco había cómo cambiarlos.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación", 1)

	dias := 90
	if err := repo.ActualizarFormaPago(ctx, empresaID, canal, nil, nil, nil, &dias); err != nil {
		t.Fatalf("guardar los días: %v", err)
	}
	var n int
	if err := repo.pool.QueryRow(ctx,
		`SELECT dias_arranque_esperado FROM cxc_forma_pago WHERE id = $1::uuid`, canal).
		Scan(&n); err != nil {
		t.Fatalf("releer: %v", err)
	}
	if n != 90 {
		t.Errorf("quedaron 90 días; dio %d", n)
	}
}

func TestGuardarSoloLaComisionNoPisaLoDemas(t *testing.T) {
	// El UPDATE arma sus SET según lo que venga. Si mandara todas las columnas siempre, tocar
	// la comisión borraría los días de arranque de ese canal —y con ellos el plazo de 90 días
	// de las asociaciones, que es lo que evita marcar morosa a media cartera.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Asociación", 1)

	dias := 90
	if err := repo.ActualizarFormaPago(ctx, empresaID, canal, nil, nil, nil, &dias); err != nil {
		t.Fatalf("poner días: %v", err)
	}
	pct := "2"
	if err := repo.ActualizarFormaPago(ctx, empresaID, canal, nil, nil, &pct, nil); err != nil {
		t.Fatalf("poner comisión: %v", err)
	}

	var n int
	var d string
	if err := repo.pool.QueryRow(ctx,
		`SELECT dias_arranque_esperado, descuento_pct::text FROM cxc_forma_pago
		  WHERE id = $1::uuid`, canal).Scan(&n, &d); err != nil {
		t.Fatalf("releer: %v", err)
	}
	if n != 90 {
		t.Errorf("los 90 días tienen que seguir ahí; dio %d", n)
	}
	if d != "2.00" {
		t.Errorf("y la comisión en 2,00; dio %q", d)
	}
}

func TestLaComisionDeUnaEmpresaNoSeTocaDesdeOtra(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Tarjeta", 1)

	pct := "9"
	err := repo.ActualizarFormaPago(ctx, "11111111-2222-3333-4444-555555555555",
		canal, nil, nil, &pct, nil)
	if err == nil {
		t.Fatal("desde otra empresa no se toca esa forma de pago")
	}
	var guardado string
	if err := repo.pool.QueryRow(ctx,
		`SELECT descuento_pct::text FROM cxc_forma_pago WHERE id = $1::uuid`, canal).
		Scan(&guardado); err != nil {
		t.Fatalf("releer: %v", err)
	}
	if guardado != "0.00" {
		t.Errorf("y la comisión no cambió; dio %q", guardado)
	}
}
