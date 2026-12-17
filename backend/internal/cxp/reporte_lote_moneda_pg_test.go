package cxp

// «Lo que se va a pagar» dice en qué moneda se paga (16-dic-2026).
//
// ── LO QUE SE VIO ────────────────────────────────────────────────────────────────────────────
//
// Un corte de UNA factura mostraba «₡1 130,00» tres veces —encabezado, total de la transferencia
// y línea— y dos bloques más abajo, en la misma pantalla, el cronograma se negaba a armarse:
// «este corte tiene pagos en dólares; escriba el tipo de cambio con el que se colonizan». Las dos
// cosas no podían ser ciertas a la vez.
//
// La factura era en dólares. El reporte no leía la moneda en ninguna parte: las cifras salen de
// `d.total` y de `netoAPagarSQL` —que es el neto EN LA MONEDA DE LA FACTURA, lo que el banco de
// verdad debita— pero viajaban en campos llamados `…_crc` que la pantalla pintaba con ₡ fijo. Una
// factura de USD 1.130,00 se leía quinientas veces más barata en el papel que alguien firma.
//
// Y el total del corte se armaba sumando transferencia tras transferencia sin mirar la moneda de
// ninguna, así que un corte mixto publicaba colones más dólares como un solo número.
//
// Es el mismo arreglo que el Director Financiero pidió el 16-oct-2026 («las macros de dólares, a
// pesar de estar en dólares, muestran el tema en colones»); a esta pantalla no había llegado.

import (
	"context"
	"testing"
)

// facturaDelCorte agrega una factura al corte, en la moneda y por el monto que se le pidan.
// `totalCRC` es el colonizado, que es lo que NO debe salir en el papel cuando hay dólares.
func facturaDelCorte(t *testing.T, r *pgRepository, loteID, consecutivo, moneda, total, totalCRC string) {
	t.Helper()
	if _, err := r.pool.Exec(context.Background(), `
		INSERT INTO documento_cxp
			(empresa_id, proveedor_id, clave, consecutivo, fecha_emision, estado, moneda,
			 total, total_crc, retencion, lote_id)
		VALUES ($1::uuid, $2::uuid, 'c-' || gen_random_uuid(), $3, '2026-12-01', 'PROGRAMADO', $4,
		        $5::numeric, $6::numeric, 0, $7::uuid)`,
		empresaLote, provLote, consecutivo, moneda, total, totalCRC, loteID); err != nil {
		t.Fatalf("sembrar factura %s: %v", consecutivo, err)
	}
}

// TestElReporteDelCorteLlevaLaMonedaDeCadaFactura: la línea y la transferencia dicen su moneda, y
// el monto es el de la factura, no el colonizado.
func TestElReporteDelCorteLlevaLaMonedaDeCadaFactura(t *testing.T) {
	repo := baseDeLotes(t)
	svc := servicioDeLotes(t, repo)
	ctx := context.Background()

	var loteID string
	if err := repo.pool.QueryRow(ctx, `
		INSERT INTO lote_pago (empresa_id, numero, fecha_corte, estado, creado_por, modo_pago)
		VALUES ($1::uuid, 1, '2026-12-18', 'ABIERTO', $2::uuid, 'FACTURA')
		RETURNING id::text`, empresaLote, usuarioLote).Scan(&loteID); err != nil {
		t.Fatalf("sembrar corte: %v", err)
	}
	// USD 1.130,00, que a 565 son ₡638.450,00. Los dos números están en la factura; el papel tiene
	// que mostrar el primero.
	facturaDelCorte(t, repo, loteID, "001", "USD", "1130.00", "638450.00")

	rep, err := svc.ReporteDeLote(ctx, empresaLote, loteID)
	if err != nil {
		t.Fatalf("reporte del corte: %v", err)
	}
	if len(rep.Pagos) != 1 || len(rep.Pagos[0].Lineas) != 1 {
		t.Fatalf("el reporte trajo %d transferencia(s); se esperaba 1 con 1 línea", len(rep.Pagos))
	}
	linea := rep.Pagos[0].Lineas[0]
	if linea.Moneda != "USD" {
		t.Errorf("la línea dice moneda %q; sin esto la pantalla no tiene con qué rotular el monto", linea.Moneda)
	}
	if linea.TotalCRC != "1130.00" {
		t.Errorf("el total de la línea es %q; es el de la factura (1130.00), no el colonizado", linea.TotalCRC)
	}
	if rep.Pagos[0].Moneda != "USD" {
		t.Errorf("la transferencia dice moneda %q; sale de las facturas que cubre", rep.Pagos[0].Moneda)
	}
	if len(rep.Totales) != 1 || rep.Totales[0].Moneda != "USD" || rep.Totales[0].Total != "1130.00" {
		t.Errorf("los totales del corte son %+v; se esperaba una sola entrada USD 1130.00", rep.Totales)
	}
}

// TestUnCorteConDosMonedasNoSeSumaEnUnSoloNumero: colones y dólares salen del banco en dos
// archivos distintos y el corte no guarda un tipo de cambio con el que convertirlos. Sumarlos
// publica un número que no es ninguna de las dos cosas.
func TestUnCorteConDosMonedasNoSeSumaEnUnSoloNumero(t *testing.T) {
	repo := baseDeLotes(t)
	svc := servicioDeLotes(t, repo)
	ctx := context.Background()

	var loteID string
	if err := repo.pool.QueryRow(ctx, `
		INSERT INTO lote_pago (empresa_id, numero, fecha_corte, estado, creado_por, modo_pago)
		VALUES ($1::uuid, 1, '2026-12-18', 'ABIERTO', $2::uuid, 'FACTURA')
		RETURNING id::text`, empresaLote, usuarioLote).Scan(&loteID); err != nil {
		t.Fatalf("sembrar corte: %v", err)
	}
	facturaDelCorte(t, repo, loteID, "001", "CRC", "84500.00", "84500.00")
	facturaDelCorte(t, repo, loteID, "002", "USD", "120.00", "67800.00")

	rep, err := svc.ReporteDeLote(ctx, empresaLote, loteID)
	if err != nil {
		t.Fatalf("reporte del corte: %v", err)
	}
	if len(rep.Totales) != 2 {
		t.Fatalf("el corte mixto dio %d total(es): %+v; tenía que dar uno por moneda", len(rep.Totales), rep.Totales)
	}
	// Colones primero, igual que la macro y el aviso de pago.
	if rep.Totales[0].Moneda != "CRC" || rep.Totales[0].Total != "84500.00" {
		t.Errorf("el total en colones es %+v; se esperaba CRC 84500.00", rep.Totales[0])
	}
	if rep.Totales[1].Moneda != "USD" || rep.Totales[1].Total != "120.00" {
		t.Errorf("el total en dólares es %+v; se esperaba USD 120.00", rep.Totales[1])
	}
	// Y el texto que va al correo de la gerencia los nombra a los dos. «₡84 620,00» —la suma a
	// secas— era lo que se anunciaba antes, y es una cifra que el banco no iba a debitar nunca.
	// El separador de miles es un espacio DURO ( ), que es el que usa el formato de CR en
	// todo el sistema: escribirlo con un espacio normal haría fallar esta prueba sin que nada
	// esté mal.
	legible := TotalesLegibles(rep.Totales)
	if esperado := "₡84 500,00 + USD 120,00"; legible != esperado {
		t.Errorf("el total legible es %q; se esperaba %q", legible, esperado)
	}
}
