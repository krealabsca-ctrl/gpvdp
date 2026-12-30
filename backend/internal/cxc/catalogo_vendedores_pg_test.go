package cxc

import (
	"context"
	"testing"
)

// delCatalogo saca a una persona de la lista por su nombre.
func delCatalogo(t *testing.T, lista []VendedorDelCatalogo, nombre string) VendedorDelCatalogo {
	t.Helper()
	for _, v := range lista {
		if v.Nombre == nombre {
			return v
		}
	}
	t.Fatalf("%q no está en el catálogo", nombre)
	return VendedorDelCatalogo{}
}

func TestElCatalogoTraeTambienAQuienNoVendeHaceAnios(t *testing.T) {
	// LA RAZÓN DE QUE ESTA LISTA EXISTA. El selector de equipo vivía dentro de la fila del
	// reporte, y el reporte solo lista a quien colocó en el período que se esté viendo. De los
	// 88 vendedores reales, 61 no venden desde antes de 2026 —el más viejo, desde abril de
	// 2017— y a esos no se llegaba por ninguna vía.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)

	activa := vendedorEnCatalogo(t, repo, empresaID, "ANA LA QUE VENDE")
	vieja := vendedorEnCatalogo(t, repo, empresaID, "BERTA LA DE ANTES")
	vendedorEnCatalogo(t, repo, empresaID, "CARLOS SIN VENTAS")

	ventaDe(t, repo, empresaID, activa, "ANA LA QUE VENDE", "CO1", "2026-11-05", "5000",
		"Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vieja, "BERTA LA DE ANTES", "CO2", "2017-04-07", "5000",
		"Pago en Oficina", canal)

	lista, err := repo.CatalogoDeVendedores(ctx, empresaID)
	if err != nil {
		t.Fatalf("catálogo: %v", err)
	}
	if len(lista) != 3 {
		t.Fatalf("van los tres, vendan o no; dio %d", len(lista))
	}

	// La que dejó de vender hace años TIENE que estar, y su última venta tiene que verse: es
	// lo único que permite decidir a quién no vale la pena clasificar.
	b := delCatalogo(t, lista, "BERTA LA DE ANTES")
	if b.UltimaVenta != "2017-04-07" {
		t.Errorf("la última venta de Berta es de 2017; dio %q", b.UltimaVenta)
	}
	if b.Contratos != 1 {
		t.Errorf("Berta tiene 1 contrato; dio %d", b.Contratos)
	}
	// Y quien nunca colocó sale con la fecha vacía, no con una inventada.
	c := delCatalogo(t, lista, "CARLOS SIN VENTAS")
	if c.UltimaVenta != "" || c.Contratos != 0 {
		t.Errorf("quien nunca vendió va en blanco; dio %q / %d", c.UltimaVenta, c.Contratos)
	}
}

func TestElLoteMueveAVariosDeUnaVez(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	bruno := vendedorEnCatalogo(t, repo, empresaID, "BRUNO")
	carla := vendedorEnCatalogo(t, repo, empresaID, "CARLA")
	cat := categoriaPorNombre(t, repo, empresaID, "Premium").ID

	n, err := repo.AsignarCategoriaEnLote(ctx, empresaID, cat, []string{ana, bruno})
	if err != nil {
		t.Fatalf("lote: %v", err)
	}
	if n != 2 {
		t.Errorf("se marcaron dos; dio %d", n)
	}

	lista, err := repo.CatalogoDeVendedores(ctx, empresaID)
	if err != nil {
		t.Fatalf("catálogo: %v", err)
	}
	if delCatalogo(t, lista, "ANA").CategoriaNombre != "Premium" {
		t.Errorf("ANA quedó en Premium; dio %q", delCatalogo(t, lista, "ANA").CategoriaNombre)
	}
	if delCatalogo(t, lista, "BRUNO").CategoriaNombre != "Premium" {
		t.Errorf("BRUNO quedó en Premium")
	}
	// Y a quien NO se marcó no se le toca: un lote que arrastra de más es peor que uno que no
	// funciona, porque nadie lo nota hasta que se paga.
	if delCatalogo(t, lista, "CARLA").CategoriaID != "" {
		t.Errorf("CARLA no se marcó y quedó sin equipo; dio %q",
			delCatalogo(t, lista, "CARLA").CategoriaNombre)
	}
	_ = carla
}

func TestElLoteSacaDelEquipoConCategoriaVacia(t *testing.T) {
	// Sacar a alguien de su equipo es tan necesario como meterlo: sin categoría no se le
	// exige nada, que es el estado honesto para quien no debe ser juzgado.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	cat := categoriaPorNombre(t, repo, empresaID, "Premium").ID

	if _, err := repo.AsignarCategoriaEnLote(ctx, empresaID, cat, []string{ana}); err != nil {
		t.Fatalf("meter: %v", err)
	}
	if _, err := repo.AsignarCategoriaEnLote(ctx, empresaID, "", []string{ana}); err != nil {
		t.Fatalf("sacar: %v", err)
	}
	lista, _ := repo.CatalogoDeVendedores(ctx, empresaID)
	if delCatalogo(t, lista, "ANA").CategoriaID != "" {
		t.Errorf("con categoría vacía queda sin equipo; dio %q",
			delCatalogo(t, lista, "ANA").CategoriaID)
	}
}

func TestElLoteNoMueveGenteDeOtraEmpresa(t *testing.T) {
	// El id de otra empresa no es un error de tipeo: es la puerta por la que se reparte el
	// dinero de alguien más. El UPDATE filtra por empresa y el conteo dice cuántos se
	// movieron DE VERDAD, para que la pantalla no confirme lo que no pasó.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	cat := categoriaPorNombre(t, repo, empresaID, "Premium").ID
	ajeno := "11111111-2222-3333-4444-555555555555"

	n, err := repo.AsignarCategoriaEnLote(ctx, empresaID, cat, []string{ana, ajeno})
	if err != nil {
		t.Fatalf("lote: %v", err)
	}
	if n != 1 {
		t.Errorf("solo uno es de esta empresa: se movió 1, no %d", n)
	}
}

func TestUnEquipoQueNoExisteNoDejaAlLoteApuntandoALaNada(t *testing.T) {
	// La categoría se valida ANTES de tocar a nadie. Si no, el lote entero quedaría apuntando
	// a un equipo inexistente y la comisión de toda esa gente cambiaría sin aviso.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	ana := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	_, err := repo.AsignarCategoriaEnLote(ctx, empresaID,
		"99999999-8888-7777-6666-555555555555", []string{ana})
	if err == nil {
		t.Fatal("una categoría que no existe tiene que rebotar")
	}
	lista, _ := repo.CatalogoDeVendedores(ctx, empresaID)
	if delCatalogo(t, lista, "ANA").CategoriaID != "" {
		t.Errorf("y ANA no debe haberse movido; quedó en %q",
			delCatalogo(t, lista, "ANA").CategoriaNombre)
	}
}

func TestUnLoteVacioNoSeConfundeConSacarATodos(t *testing.T) {
	// Sin esta guarda, un «aplicar» sin nada marcado correría un UPDATE sobre la lista vacía y
	// devolvería 0 sin decir nada. Peor: una lista vacía con categoría vacía se parece
	// demasiado a «sacar a todos del equipo».
	repo, empresaID := baseConCategorias(t)
	if _, err := repo.AsignarCategoriaEnLote(context.Background(), empresaID, "", nil); err == nil {
		t.Fatal("un lote sin nadie marcado tiene que rebotar")
	}
}
