package cxc

// El VENDEDOR tiene que viajar hasta la pantalla, igual que la fecha de próximo pago
// (23-dic-2026).
//
// LO QUE PASÓ. La mig 0148 le dio al contrato su columna `vendedor_origen`, el importador la
// llena y la base la guarda: se comprobó con el archivo real. Pero `Contrato.VendedorOrigen`
// se declaró con su etiqueta JSON y ahí quedó —ni el SELECT la pedía ni el scan la leía—, así
// que la API devolvía siempre vacío un dato que la base sí tenía. Un campo que no falla:
// miente, y la pantalla que lo pinte dirá «sin vendedor» sobre una cartera que sí lo trae.
//
// Es el mismo accidente que tuvo `fecha_proximo_pago` y por eso va al lado, con base de verdad:
// un repositorio falso devuelve lo que el falso quiera, y lo que hay que probar es la consulta.

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

func TestLaCarteraTraeElVendedor(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	// Uno con vendedor y otro sin él: el archivo del origen trae la columna desde el 23-dic-2026,
	// pero la cartera vieja entró sin ella y las dos cosas conviven.
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{
			Numero: "CO30001", Cliente: "Vendido por alguien",
			Cuota:          decimal.RequireFromString("4700"),
			VendedorOrigen: "BRITANNY OROZCO OROZCO",
		},
		{
			Numero: "CO30002", Cliente: "De la carga vieja",
			Cuota: decimal.RequireFromString("5000"),
		},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
		Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}

	lista, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{PageSize: 50})
	if err != nil {
		t.Fatalf("listar cartera: %v", err)
	}
	porNumero := map[string]Contrato{}
	for _, c := range lista.Items {
		porNumero[c.Numero] = c
	}

	conVendedor, ok := porNumero["CO30001"]
	if !ok {
		t.Fatalf("CO30001 no salió en la cartera")
	}
	if conVendedor.VendedorOrigen != "BRITANNY OROZCO OROZCO" {
		t.Errorf("el vendedor llegó como %q: la base lo guarda y la consulta no lo trae, "+
			"así que la pantalla dirá «sin vendedor» sobre una cartera que sí lo tiene",
			conVendedor.VendedorOrigen)
	}

	sinVendedor, ok := porNumero["CO30002"]
	if !ok {
		t.Fatalf("CO30002 no salió en la cartera")
	}
	// Vacío es un estado legítimo —no todo contrato trae vendedor— y tiene que llegar como
	// vacío, no como un error ni como el nombre de la fila de al lado.
	if sinVendedor.VendedorOrigen != "" {
		t.Errorf("un contrato sin vendedor llegó con %q", sinVendedor.VendedorOrigen)
	}
}
