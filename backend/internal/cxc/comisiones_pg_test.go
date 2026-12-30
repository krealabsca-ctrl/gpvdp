package cxc

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// comisionDe saca a una persona de la planilla por su nombre.
func comisionDe(t *testing.T, c ComisionesDelPeriodo, nombre string) ComisionDeVendedor {
	t.Helper()
	for _, v := range c.Vendedores {
		if v.Nombre == nombre {
			return v
		}
	}
	t.Fatalf("%q no está en la planilla", nombre)
	return ComisionDeVendedor{}
}

func TestLaPlanillaUsaLaReglaDeCadaQuienYNoUnaSola(t *testing.T) {
	// LA RAZÓN DE QUE ESTO VAYA VENDEDOR POR VENDEDOR: cada persona puede tener su propio
	// porcentaje —excepción suya, su categoría, o el valor de la empresa—. Una planilla que
	// aplicara un solo número a todos pagaría de menos a unos y de más a otros, y la cifra no
	// se podría explicar cuando alguien reclame.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)

	// ANA va con el valor de la empresa; BRUNO con una excepción suya al 80 %.
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	bruno := vendedorEnCatalogo(t, repo, empresaID, "BRUNO")
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cxc_vendedor SET participacion_pct = 80 WHERE id = $1::uuid`, bruno); err != nil {
		t.Fatalf("excepción de bruno: %v", err)
	}

	a := ventaDe(t, repo, empresaID, ana, "ANA", "CO1", "2026-11-05", "10000", "Pago en Oficina", canal)
	b := ventaDe(t, repo, empresaID, bruno, "BRUNO", "CO2", "2026-11-05", "10000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "10000")
	pagoDe(t, repo, empresaID, b, "2026-11-20", "10000")

	c, err := repo.ComisionesDelPeriodoDe(ctx, empresaID, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("planilla: %v", err)
	}

	va := comisionDe(t, c, "ANA")
	vb := comisionDe(t, c, "BRUNO")
	if !va.LeToca.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("a ANA le toca el 50 %% de ₡10.000 = ₡5.000; dio %s", va.LeToca)
	}
	if !vb.LeToca.Equal(decimal.RequireFromString("8000")) {
		t.Errorf("a BRUNO, con su excepción del 80 %%, ₡8.000; dio %s", vb.LeToca)
	}
	if vb.DeDondeSale != "una excepción suya" {
		t.Errorf("la planilla tiene que decir de dónde sale el porcentaje; dio %q", vb.DeDondeSale)
	}
	if !c.TotalLeToca.Equal(decimal.RequireFromString("13000")) {
		t.Errorf("el total son ₡13.000; dio %s", c.TotalLeToca)
	}
}

func TestLaPlanillaRespetaElTopeDeCuotas(t *testing.T) {
	// El tope es lo que separa «entró plata» de «se paga comisión». Un contrato que ya pagó sus
	// cuatro cuotas sigue entrando dinero y deja de generar comisión: por eso en noviembre 65
	// vendedores recibieron pagos y solo una parte generó planilla.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	// Cuota ₡5.000, tope 4 cuotas = ₡20.000. Paga ₡30.000 de una vez.
	a := ventaDe(t, repo, empresaID, ana, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "30000")

	c, err := repo.ComisionesDelPeriodoDe(ctx, empresaID, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("planilla: %v", err)
	}
	v := comisionDe(t, c, "ANA")
	if !v.Entro.Equal(decimal.RequireFromString("30000")) {
		t.Errorf("entraron ₡30.000; dio %s", v.Entro)
	}
	if !v.Reconocible.Equal(decimal.RequireFromString("20000")) {
		t.Errorf("solo ₡20.000 caben en las 4 cuotas; dio %s", v.Reconocible)
	}
	if !v.LeToca.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("el 50 %% de lo reconocible: ₡10.000, no la mitad de lo que entró; dio %s",
			v.LeToca)
	}
}

func TestElCanalDescuentaAntesDeRepartir(t *testing.T) {
	// «El canal solo descuenta»: lo que se lleva la forma de pago sale ANTES de aplicar el
	// porcentaje, no después. Un vendedor tiene derecho a saber cuál de las dos cosas le pasó.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	// Un canal que se lleva el 10 %.
	canal := canalCon(t, repo, empresaID, "Tarjeta", 1)
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cxc_forma_pago SET descuento_pct = 10 WHERE id = $1::uuid`, canal); err != nil {
		t.Fatalf("descuento del canal: %v", err)
	}
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	a := ventaDe(t, repo, empresaID, ana, "ANA", "CO1", "2026-11-05", "10000", "Tarjeta", canal)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "10000")

	c, err := repo.ComisionesDelPeriodoDe(ctx, empresaID, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("planilla: %v", err)
	}
	v := comisionDe(t, c, "ANA")
	if !v.Descontado.Equal(decimal.RequireFromString("1000")) {
		t.Errorf("el canal se lleva ₡1.000; dio %s", v.Descontado)
	}
	// 10.000 − 1.000 = 9.000, y de eso el 50 % = 4.500. NO el 50 % de 10.000 menos nada.
	if !v.LeToca.Equal(decimal.RequireFromString("4500")) {
		t.Errorf("el descuento va ANTES del porcentaje: ₡4.500; dio %s", v.LeToca)
	}
}

func TestLaPlanillaDeUnaEmpresaNoSeVeDesdeOtra(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	a := ventaDe(t, repo, empresaID, ana, "ANA", "CO1", "2026-11-05", "10000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "10000")

	otra := "11111111-2222-3333-4444-555555555555"
	c, err := repo.ComisionesDelPeriodoDe(ctx, otra, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("planilla de la otra empresa: %v", err)
	}
	if len(c.Vendedores) != 0 || !c.TotalLeToca.IsZero() {
		t.Errorf("la planilla de una empresa no se ve desde otra; dio %d personas y %s",
			len(c.Vendedores), c.TotalLeToca)
	}
}

func TestQuienNoMovioDineroNoVaEnLaPlanilla(t *testing.T) {
	// Colocó en el período pero nadie le pagó: no hay nada que liquidarle. Una línea en cero
	// por persona convierte la planilla en ruido y esconde a los que sí tienen algo que cobrar.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	ventaDe(t, repo, empresaID, ana, "ANA", "CO1", "2026-11-05", "10000", "Pago en Oficina", canal)

	c, err := repo.ComisionesDelPeriodoDe(ctx, empresaID, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("planilla: %v", err)
	}
	for _, v := range c.Vendedores {
		if v.Nombre == "ANA" {
			t.Errorf("ANA no cobró nada: no va en la planilla (le toca %s)", v.LeToca)
		}
	}
}

func TestLaPlanillaSeparaLoPagableDeLoQueHayQueRevisar(t *testing.T) {
	// LA DIFERENCIA ENTRE UNA CIFRA Y UN PAGO.
	//
	// Una venta anterior al primer cobro que el sistema tiene cargado, y que tampoco trae
	// «hasta cuándo pagó», es un agujero: no se sabe cuántas de sus cuatro cuotas ya se habían
	// pagado antes de que existiera la base. Reconocerlas otra vez sería pagar dos veces la
	// misma venta.
	//
	// Por eso la planilla da DOS totales. Con «le toca» no se arma un pago; con «se puede
	// pagar», sí.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	// La vieja: colocada mucho antes del primer cobro cargado, sin «hasta cuándo pagó».
	vieja := ventaDe(t, repo, empresaID, ana, "ANA", "CO1", "2023-03-10", "10000",
		"Pago en Oficina", canal)
	if _, err := repo.pool.Exec(ctx,
		`UPDATE contrato_cxc SET fecha_proximo_pago = NULL WHERE id = $1::uuid`, vieja); err != nil {
		t.Fatalf("borrar el próximo pago: %v", err)
	}
	// La nueva: colocada dentro del período Y con «hasta cuándo pagó», que es como vienen los
	// 14.440 contratos de la cartera real. Con ese dato no hay nada que adivinar: se sabe
	// cuántas cuotas llevaba cubiertas, y la cifra se puede pagar.
	nueva := ventaDe(t, repo, empresaID, ana, "ANA", "CO2", "2026-11-05", "10000",
		"Pago en Oficina", canal)
	if _, err := repo.pool.Exec(ctx,
		`UPDATE contrato_cxc SET fecha_proximo_pago = '2026-12-05' WHERE id = $1::uuid`,
		nueva); err != nil {
		t.Fatalf("próximo pago de la nueva: %v", err)
	}

	// El primer cobro de la empresa es de noviembre: todo lo anterior es terreno desconocido.
	pagoDe(t, repo, empresaID, vieja, "2026-11-20", "10000")
	pagoDe(t, repo, empresaID, nueva, "2026-11-20", "10000")

	c, err := repo.ComisionesDelPeriodoDe(ctx, empresaID, "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("planilla: %v", err)
	}
	v := comisionDe(t, c, "ANA")

	if !v.LeToca.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("en total le tocarían ₡10.000 (₡5.000 por cada venta); dio %s", v.LeToca)
	}
	// LO QUE IMPORTA: solo la mitad se puede pagar sin revisar nada.
	if !v.LeTocaCierto.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("pagable sin revisar son ₡5.000, los de la venta nueva; dio %s", v.LeTocaCierto)
	}
	if !v.PorRevisar.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("y ₡5.000 quedan por revisar: la venta de 2023 pudo cobrar sus cuotas antes "+
			"de que la base existiera. Dio %s", v.PorRevisar)
	}
	if !c.TotalPorRevisar.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("el total por revisar son ₡5.000; dio %s", c.TotalPorRevisar)
	}
}
