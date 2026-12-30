package cxc

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// DE DÓNDE SALE LA COMISIÓN, CONTRATO POR CONTRATO
//
// Pedido sobre un caso concreto: «hagamos el ejercicio con ella, cómo hago para validar que las
// comisiones sean las correctas». Medido con KARLA ARCE, diciembre 2026: de ₡1.935.000 que
// entraron en 295 contratos, solo ₡584.500 comisionan; 189 contratos ya habían agotado sus
// cuatro cuotas.
// ─────────────────────────────────────────────────────────────────────────────────────────────

func TestElDetalleSumaExactamenteLoQueDiceElCuadro(t *testing.T) {
	// ESTA ES LA PRUEBA QUE SOSTIENE TODO LO DEMÁS. Una pantalla hecha para validar un número
	// no puede calcularlo por su cuenta: si el detalle y el motor dieran distinto, habría dos
	// verdades y ninguna forma de saber cuál se paga. Atar las dos aquí significa que tocar
	// una sin la otra rompe la batería.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	v := vendedorEnCatalogo(t, repo, empresaID, "KARLA")

	// Tres contratos en las tres situaciones: uno nuevo, uno que ya agotó su tope, y uno que
	// lo cruza justo en este período.
	nuevo := ventaDe(t, repo, empresaID, v, "KARLA", "CO1", "2026-11-01", "10000", "Pago en Oficina", canal)
	viejo := ventaDe(t, repo, empresaID, v, "KARLA", "CO2", "2026-01-01", "10000", "Pago en Oficina", canal)
	cruza := ventaDe(t, repo, empresaID, v, "KARLA", "CO3", "2026-09-01", "10000", "Pago en Oficina", canal)

	pagoDe(t, repo, empresaID, nuevo, "2026-12-05", "10000")
	// El viejo ya pagó sus cuatro cuotas antes del período.
	pagoDe(t, repo, empresaID, viejo, "2026-06-05", "40000")
	pagoDe(t, repo, empresaID, viejo, "2026-12-05", "10000")
	// El que cruza llevaba 30.000 de 40.000 y ahora paga 20.000: solo 10.000 caben.
	pagoDe(t, repo, empresaID, cruza, "2026-10-05", "30000")
	pagoDe(t, repo, empresaID, cruza, "2026-12-05", "20000")

	pct := decimal.NewFromInt(50)
	detalle, err := repo.ComisionDetalladaDe(ctx, empresaID, v, "2026-12-01", "2026-12-31", pct, 4)
	if err != nil {
		t.Fatalf("detalle: %v", err)
	}
	arrastre, err := repo.ArrastreDeVendedor(ctx, empresaID, v, "2026-12-01", "2026-12-31", pct, 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}

	if !detalle.TotalEntro.Equal(arrastre.Entro) {
		t.Errorf("lo que entró tiene que ser el mismo número: detalle %s, cuadro %s",
			detalle.TotalEntro.String(), arrastre.Entro.String())
	}
	if !detalle.TotalCuenta.Equal(arrastre.Reconocible) {
		t.Errorf("lo reconocible tiene que ser el mismo número: detalle %s, cuadro %s",
			detalle.TotalCuenta.String(), arrastre.Reconocible.String())
	}
	if !detalle.TotalLeToca.Equal(arrastre.Participacion) {
		t.Errorf("y lo que se le paga también: detalle %s, cuadro %s",
			detalle.TotalLeToca.String(), arrastre.Participacion.String())
	}
}

func TestCadaContratoDicePorQueCuentaONo(t *testing.T) {
	// La columna del porqué es la pantalla entera: sin ella son tres cifras sin explicación,
	// que es justo lo que se quería dejar de tener.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	v := vendedorEnCatalogo(t, repo, empresaID, "KARLA")

	nuevo := ventaDe(t, repo, empresaID, v, "KARLA", "CO1", "2026-11-01", "10000", "Pago en Oficina", canal)
	viejo := ventaDe(t, repo, empresaID, v, "KARLA", "CO2", "2026-01-01", "10000", "Pago en Oficina", canal)
	cruza := ventaDe(t, repo, empresaID, v, "KARLA", "CO3", "2026-09-01", "10000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, nuevo, "2026-12-05", "10000")
	pagoDe(t, repo, empresaID, viejo, "2026-06-05", "40000")
	pagoDe(t, repo, empresaID, viejo, "2026-12-05", "10000")
	pagoDe(t, repo, empresaID, cruza, "2026-10-05", "30000")
	pagoDe(t, repo, empresaID, cruza, "2026-12-05", "20000")

	detalle, err := repo.ComisionDetalladaDe(ctx, empresaID, v, "2026-12-01", "2026-12-31",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("detalle: %v", err)
	}
	porNumero := map[string]FilaDeComision{}
	for _, f := range detalle.Filas {
		porNumero[f.Numero] = f
	}
	if got := porNumero["CO1"].PorQue; got != VentaNueva {
		t.Errorf("CO1 es venta nueva y todo cuenta; dijo %q", got)
	}
	if got := porNumero["CO2"].PorQue; got != YaEsFlujo {
		t.Errorf("CO2 agotó sus cuatro cuotas: ya es flujo; dijo %q", got)
	}
	if got := porNumero["CO3"].PorQue; got != CruzaElTope {
		t.Errorf("CO3 cruza el tope en este período; dijo %q", got)
	}
	// Y la cifra del que cruza es la mitad de lo que entró, no todo.
	if got := porNumero["CO3"].Cuenta.String(); got != "10000" {
		t.Errorf("de los 20000 de CO3 solo caben 10000; dio %s", got)
	}
}

func TestLoQueNoComisionaSeSumaAparte(t *testing.T) {
	// Sin esa cifra, quien reste los dos totales se queda sin saber qué fue de esa plata.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	v := vendedorEnCatalogo(t, repo, empresaID, "KARLA")
	viejo := ventaDe(t, repo, empresaID, v, "KARLA", "CO2", "2026-01-01", "10000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, viejo, "2026-06-05", "40000")
	pagoDe(t, repo, empresaID, viejo, "2026-12-05", "15000")

	detalle, err := repo.ComisionDetalladaDe(ctx, empresaID, v, "2026-12-01", "2026-12-31",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("detalle: %v", err)
	}
	if detalle.TotalFlujo.String() != "15000" {
		t.Errorf("los 15000 que entraron ya son flujo; dio %s", detalle.TotalFlujo.String())
	}
	if detalle.TotalLeToca.String() != "0" {
		t.Errorf("y no se le paga nada por ellos; dio %s", detalle.TotalLeToca.String())
	}
}

func TestUnContratoSinMovimientoNoEnsuciaElDetalle(t *testing.T) {
	// Un vendedor con 1.053 contratos tendría mil filas en cero entre las que sí importan.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	v := vendedorEnCatalogo(t, repo, empresaID, "KARLA")
	conPago := ventaDe(t, repo, empresaID, v, "KARLA", "CO1", "2026-11-01", "10000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, v, "KARLA", "CO9", "2026-11-01", "10000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, conPago, "2026-12-05", "10000")

	detalle, err := repo.ComisionDetalladaDe(ctx, empresaID, v, "2026-12-01", "2026-12-31",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("detalle: %v", err)
	}
	if len(detalle.Filas) != 1 || detalle.Filas[0].Numero != "CO1" {
		t.Errorf("solo el que pagó va en el detalle; dio %d filas", len(detalle.Filas))
	}
}

func TestElDetalleDeUnaEmpresaNoSeVeDesdeOtra(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	v := vendedorEnCatalogo(t, repo, empresaID, "KARLA")
	k := ventaDe(t, repo, empresaID, v, "KARLA", "CO1", "2026-11-01", "10000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, k, "2026-12-05", "10000")

	_, err := repo.ComisionDetalladaDe(ctx, "11111111-2222-3333-4444-555555555555", v,
		"2026-12-01", "2026-12-31", decimal.NewFromInt(50), 4)
	if err == nil {
		t.Fatal("desde otra empresa el vendedor no existe y el detalle tiene que fallar")
	}
}

func TestElDetalleDescuentaLoQueSeLlevaElCanal(t *testing.T) {
	// SIN ESTA PRUEBA, borrar el descuento del detalle pagaría de más y nada avisaría: el
	// cuadro seguiría dando bien y solo el detalle —la pantalla que se usa para validar—
	// mostraría una cifra inflada. Es el peor sitio donde puede fallar un número.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	// Un canal que se lleva el 3 %, como la asociación solidarista.
	canal := canalCon(t, repo, empresaID, "Deduccion Asociacion", 1)
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cxc_forma_pago SET descuento_pct = 3 WHERE empresa_id = $1::uuid AND id = $2::uuid`,
		empresaID, canal); err != nil {
		t.Fatalf("declarar el descuento: %v", err)
	}
	v := vendedorEnCatalogo(t, repo, empresaID, "KARLA")
	k := ventaDe(t, repo, empresaID, v, "KARLA", "CO1", "2026-11-01", "10000", "Deduccion Asociacion", canal)
	pagoDe(t, repo, empresaID, k, "2026-12-05", "10000")

	detalle, err := repo.ComisionDetalladaDe(ctx, empresaID, v, "2026-12-01", "2026-12-31",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("detalle: %v", err)
	}
	// 10.000 menos el 3 % son 9.700; la mitad, 4.850. Sin el descuento serían 5.000.
	if got := detalle.TotalLeToca.String(); got != "4850" {
		t.Errorf("el canal se lleva su 3 %% antes de partir: tocan 4850; dio %s", got)
	}

	// Y tiene que seguir dando lo mismo que el cuadro, que es lo que sostiene la pantalla.
	arrastre, err := repo.ArrastreDeVendedor(ctx, empresaID, v, "2026-12-01", "2026-12-31",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}
	if !detalle.TotalLeToca.Equal(arrastre.Participacion) {
		t.Errorf("detalle %s contra cuadro %s",
			detalle.TotalLeToca.String(), arrastre.Participacion.String())
	}
}
