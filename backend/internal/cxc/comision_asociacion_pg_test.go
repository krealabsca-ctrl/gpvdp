package cxc

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// «VARÍA POR ASOCIACIÓN» (Jefatura, 28-dic-2026).
//
// Antes el descuento vivía solo en la forma de pago: UN número para «Descuento por Asociación
// Solidarista», compartido por 36 asociaciones y 4.772 contratos. Con comisiones distintas ese
// número recortaría la comisión de unos vendedores e inflaría la de otros.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// ventaPorAsociacion coloca una venta que entra por una asociación concreta.
func ventaPorAsociacion(t *testing.T, repo *pgRepository, empresaID, vendedorID, vendedor,
	numero, fecha, cuota, canal, canalID, asociacion, asociacionID string) string {
	t.Helper()
	ctx := context.Background()
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{{
		Numero: numero, Cliente: "Cliente " + numero,
		Cuota:        decimal.RequireFromString(cuota),
		FechaInicial: fecha, VendedorOrigen: vendedor, FormaPago: canal,
		Asociacion: asociacion,
	}}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{canal: canalID},
		Asociaciones: map[string]string{asociacion: asociacionID},
		Vendedores:   map[string]string{vendedor: vendedorID},
	}); err != nil {
		t.Fatalf("colocar %s: %v", numero, err)
	}
	var id string
	if err := repo.pool.QueryRow(ctx,
		`SELECT id::text FROM contrato_cxc WHERE empresa_id=$1::uuid AND numero=$2`,
		empresaID, numero).Scan(&id); err != nil {
		t.Fatalf("buscar %s: %v", numero, err)
	}
	return id
}

// asociacionDePrueba crea una asociación y, si se le pasa comisión, se la declara.
func asociacionDePrueba(t *testing.T, repo *pgRepository, empresaID, nombre, comision string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	if err := repo.pool.QueryRow(ctx, `
		INSERT INTO cxc_asociacion (empresa_id, nombre, activa)
		VALUES ($1::uuid, $2, true) RETURNING id::text`, empresaID, nombre).Scan(&id); err != nil {
		t.Fatalf("crear asociación %s: %v", nombre, err)
	}
	if comision != "" {
		if err := repo.GuardarComisionAsociacion(ctx, empresaID, id, comision); err != nil {
			t.Fatalf("comisión de %s: %v", nombre, err)
		}
	}
	return id
}

func TestCadaAsociacionDescuentaLoSuyo(t *testing.T) {
	// EL CORAZÓN DEL CAMBIO: dos ventas iguales, del mismo vendedor, por el mismo canal, que
	// pagan lo mismo. Si la comisión siguiera viviendo en el canal recibirían el mismo trato;
	// como cada asociación cobra lo suyo, no.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	cara := asociacionDePrueba(t, repo, empresaID, "COOPELESCA", "10")
	barata := asociacionDePrueba(t, repo, empresaID, "ASOIREX", "2")

	a := ventaPorAsociacion(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "10000",
		"Descuento por Asociación", canal, "COOPELESCA", cara)
	b := ventaPorAsociacion(t, repo, empresaID, vend, "ANA", "CO2", "2026-11-05", "10000",
		"Descuento por Asociación", canal, "ASOIREX", barata)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "10000")
	pagoDe(t, repo, empresaID, b, "2026-11-20", "10000")

	arr, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-11-01", "2026-11-30",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}

	// ₡10.000 al 10 % deja ₡9.000; al 2 %, ₡9.800. Juntos reconocen ₡18.800, y al vendedor le
	// toca la mitad: ₡9.400. Con un único descuento de canal (0 %) habrían sido ₡10.000.
	if got := arr.Participacion.String(); got != "9400" {
		t.Errorf("cada asociación descuenta lo suyo: esperaba 9400, dio %s", got)
	}
	if got := arr.Descontado.String(); got != "1200" {
		t.Errorf("descontado 1000 + 200 = 1200; dio %s", got)
	}
}

func TestSinComisionDeclaradaCaeALaDelCanal(t *testing.T) {
	// LA CASCADA. Una asociación sin comisión propia no deja al contrato sin descuento: sigue
	// rigiéndose por su forma de pago, que es como funcionaba todo hasta hoy.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación", 1)
	pct := "5"
	if err := repo.ActualizarFormaPago(ctx, empresaID, canal, nil, nil, &pct, nil); err != nil {
		t.Fatalf("descuento del canal: %v", err)
	}
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	sinDeclarar := asociacionDePrueba(t, repo, empresaID, "NUEVA", "")

	a := ventaPorAsociacion(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "10000",
		"Descuento por Asociación", canal, "NUEVA", sinDeclarar)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "10000")

	arr, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-11-01", "2026-11-30",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}
	// 5 % del canal: quedan ₡9.500 y al vendedor ₡4.750.
	if got := arr.Participacion.String(); got != "4750" {
		t.Errorf("sin declarar hereda el 5 %% del canal: esperaba 4750, dio %s", got)
	}
}

func TestUnaAsociacionDeclaradaEnCeroNoHereda(t *testing.T) {
	// LA DISTINCIÓN QUE OBLIGÓ A ADMITIR NULL: «no cobra nada» es una decisión y «no se ha
	// declarado» es un vacío. Si el cero cayera al canal, la única forma de decir que una
	// asociación no cobra sería dejarla sin declarar, que significa justo lo contrario.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación", 1)
	pct := "5"
	if err := repo.ActualizarFormaPago(ctx, empresaID, canal, nil, nil, &pct, nil); err != nil {
		t.Fatalf("descuento del canal: %v", err)
	}
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	gratis := asociacionDePrueba(t, repo, empresaID, "NO COBRA", "0")

	a := ventaPorAsociacion(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "10000",
		"Descuento por Asociación", canal, "NO COBRA", gratis)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "10000")

	arr, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-11-01", "2026-11-30",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}
	if got := arr.Participacion.String(); got != "5000" {
		t.Errorf("declarada en cero no hereda el 5 %% del canal: esperaba 5000, dio %s", got)
	}
}

func TestBorrarLaComisionDevuelveLaAsociacionAlCanal(t *testing.T) {
	// Limpiar la casilla tiene que volver a NULL, no escribir un cero: son dos cosas
	// distintas y la pantalla ofrece las dos.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	aso := asociacionDePrueba(t, repo, empresaID, "COOPELESCA", "7")

	if err := repo.GuardarComisionAsociacion(ctx, empresaID, aso, ""); err != nil {
		t.Fatalf("borrar: %v", err)
	}
	var nulo bool
	if err := repo.pool.QueryRow(ctx,
		`SELECT comision_pct IS NULL FROM cxc_asociacion WHERE id = $1::uuid`, aso).
		Scan(&nulo); err != nil {
		t.Fatalf("releer: %v", err)
	}
	if !nulo {
		t.Error("borrar la comisión la deja sin declarar, no en cero")
	}
}

func TestUnaComisionImposibleNoSeGuarda(t *testing.T) {
	// Un 150 % dejaría lo reconocible en negativo y le restaría comisión al vendedor por sus
	// OTRAS ventas del período.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	aso := asociacionDePrueba(t, repo, empresaID, "COOPELESCA", "")

	// SE EXIGE EL ERROR EXPLICATIVO, no uno cualquiera: el CHECK de la tabla también rechaza
	// un 150 %, pero llega al usuario como «error interno» en vez de decirle qué pasó.
	var invalido *ErrParametroInvalido
	if err := repo.GuardarComisionAsociacion(ctx, empresaID, aso, "150"); !errors.As(err, &invalido) {
		t.Errorf("un 150 %% se rechaza con un mensaje que lo explique; dio %v", err)
	}
	if err := repo.GuardarComisionAsociacion(ctx, empresaID, aso, "-3"); !errors.As(err, &invalido) {
		t.Errorf("y una comisión negativa también; dio %v", err)
	}
	// Y el 100 % sí, porque esa asociación se lo llevaría todo: es extremo, no imposible.
	if err := repo.GuardarComisionAsociacion(ctx, empresaID, aso, "100"); err != nil {
		t.Errorf("el 100 %% es legítimo: %v", err)
	}
}

func TestLaComisionDeUnaAsociacionAjenaNoSeToca(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	aso := asociacionDePrueba(t, repo, empresaID, "COOPELESCA", "")

	err := repo.GuardarComisionAsociacion(ctx, "11111111-2222-3333-4444-555555555555", aso, "9")
	if !errors.Is(err, ErrAsociacionNoEncontrada) {
		t.Fatalf("desde otra empresa esa asociación no existe; dio %v", err)
	}
	var nulo bool
	if err := repo.pool.QueryRow(ctx,
		`SELECT comision_pct IS NULL FROM cxc_asociacion WHERE id = $1::uuid`, aso).
		Scan(&nulo); err != nil {
		t.Fatalf("releer: %v", err)
	}
	if !nulo {
		t.Error("y su comisión no cambió")
	}
}

func TestLaListaOrdenaPorLoQuePesaYDiceQueHeredaria(t *testing.T) {
	// Con 36 asociaciones, la que tiene 2.184 contratos y la que tiene 3 no merecen el mismo
	// lugar en la lista: primero va lo que mueve dinero.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación", 1)
	pct := "4"
	if err := repo.ActualizarFormaPago(ctx, empresaID, canal, nil, nil, &pct, nil); err != nil {
		t.Fatalf("descuento del canal: %v", err)
	}
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	grande := asociacionDePrueba(t, repo, empresaID, "COOPELESCA", "")
	asociacionDePrueba(t, repo, empresaID, "CHICA", "")
	for _, n := range []string{"CO1", "CO2", "CO3"} {
		ventaPorAsociacion(t, repo, empresaID, vend, "ANA", n, "2026-11-05", "10000",
			"Descuento por Asociación", canal, "COOPELESCA", grande)
	}

	lista, err := repo.ComisionesDeAsociaciones(ctx, empresaID)
	if err != nil {
		t.Fatalf("lista: %v", err)
	}
	if len(lista) < 2 {
		t.Fatalf("dos asociaciones; dio %d", len(lista))
	}
	if lista[0].Nombre != "COOPELESCA" {
		t.Errorf("manda la que más contratos tiene; dio %q", lista[0].Nombre)
	}
	if lista[0].Contratos != 3 {
		t.Errorf("COOPELESCA tiene 3 contratos; dio %d", lista[0].Contratos)
	}
	// Y dice qué heredaría hoy, para que la pantalla no tenga que repetir la cascada.
	if lista[0].HeredaDe != "4.00" {
		t.Errorf("heredaría el 4 %% de su canal; dio %q", lista[0].HeredaDe)
	}
	if lista[0].Comision != "" {
		t.Errorf("y no tiene comisión propia; dio %q", lista[0].Comision)
	}
}
