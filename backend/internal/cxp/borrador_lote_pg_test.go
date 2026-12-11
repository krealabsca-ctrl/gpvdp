package cxp

// TRABAJAR EL CORTE MIENTRAS ES BORRADOR (7-dic-2026).
//
// Va contra Postgres porque lo que se protege son las guardas del WHERE: que agregar no le robe
// una factura a otro corte, que los tres verbos exijan el corte ABIERTO sin una lectura previa, y
// que cambiar la fecha mueva el corte Y sus facturas o ninguna de las dos cosas.
//
// Reusa el armado de `descartar_lote_pg_test.go` (`baseDeDescarte`, `sembrarCorte`): es el mismo
// esquema temporal y las mismas tablas.

import (
	"context"
	"testing"
)

// sembrarSuelta crea una factura PROGRAMADA sin corte, lista para agregarse.
func sembrarSuelta(t *testing.T, r *pgRepository, consecutivo, estado string) string {
	t.Helper()
	var id string
	if err := r.pool.QueryRow(context.Background(), `
		INSERT INTO documento_cxp
			(empresa_id, proveedor_id, clave, consecutivo, fecha_emision, estado, moneda,
			 total, total_crc, retencion)
		VALUES ($1::uuid,$2::uuid,$3,$3,'2026-11-20',$4,'CRC',50000,50000,0)
		RETURNING id::text`, empDesc, provDesc, consecutivo, estado).Scan(&id); err != nil {
		t.Fatalf("sembrar factura suelta: %v", err)
	}
	return id
}

// sembrarCorteModo crea un corte en el modo pedido y, si es por proveedor, con sus remesas: es la
// única forma de probar que agregar y quitar las mantienen al día.
func sembrarCorteModo(t *testing.T, r *pgRepository, empresaID, estado string, n int, modo string) string {
	t.Helper()
	lote := sembrarCorte(t, r, empresaID, estado, n)
	if modo != ModoProveedor {
		return lote
	}
	if _, err := r.pool.Exec(context.Background(),
		`UPDATE lote_pago SET modo_pago = $2 WHERE id = $1::uuid`, lote, ModoProveedor); err != nil {
		t.Fatalf("poner el modo del corte: %v", err)
	}
	tx, err := r.pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("tx: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := crearRemesas(context.Background(), tx, empresaID, lote); err != nil {
		t.Fatalf("sembrar remesas: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	return lote
}

func cuantasTiene(t *testing.T, r *pgRepository, loteID string) int {
	t.Helper()
	var n int
	if err := r.pool.QueryRow(context.Background(),
		`SELECT count(*)::int FROM documento_cxp WHERE lote_id = $1::uuid`, loteID).Scan(&n); err != nil {
		t.Fatalf("contar: %v", err)
	}
	return n
}

// SE PUEDE AGREGAR AL BORRADOR, que es lo que no existía.
func TestSePuedeAgregarUnaFacturaAlBorrador(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorte(t, repo, empDesc, "ABIERTO", 2)
	a := sembrarSuelta(t, repo, "SUELTA-1", "PROGRAMADO")
	b := sembrarSuelta(t, repo, "SUELTA-2", "PROGRAMADO")

	n, err := repo.AgregarAlLote(context.Background(), empDesc, lote, []string{a, b})
	if err != nil {
		t.Fatalf("agregar: %v", err)
	}
	if n != 2 {
		t.Fatalf("entraron %d; se esperaban 2", n)
	}
	if c := cuantasTiene(t, repo, lote); c != 4 {
		t.Errorf("el corte quedó con %d factura(s); se esperaban 4", c)
	}
}

// AGREGAR NO LE ROBA UNA FACTURA A OTRO CORTE, ni siquiera a uno cerrado. Es la misma guarda con
// la que nace el corte, y sin ella una factura podría pagarse dos veces.
func TestAgregarNoLeRobaFacturasAOtroCorte(t *testing.T) {
	repo := baseDeDescarte(t)
	destino := sembrarCorte(t, repo, empDesc, "ABIERTO", 0)
	ajeno := sembrarCorte(t, repo, empDesc, "CERRADO", 2)

	var ocupada string
	if err := repo.pool.QueryRow(context.Background(),
		`SELECT id::text FROM documento_cxp WHERE lote_id = $1::uuid LIMIT 1`, ajeno).Scan(&ocupada); err != nil {
		t.Fatalf("buscar una factura del otro corte: %v", err)
	}
	n, err := repo.AgregarAlLote(context.Background(), empDesc, destino, []string{ocupada})
	if err != nil {
		t.Fatalf("agregar: %v", err)
	}
	if n != 0 {
		t.Fatalf("se llevó una factura de un corte CERRADO al borrador")
	}
	if c := cuantasTiene(t, repo, ajeno); c != 2 {
		t.Errorf("el corte cerrado quedó con %d factura(s)", c)
	}
}

// Y NO ENTRA LO QUE NO ESTÁ PROGRAMADO: una factura recibida no se puede meter en un corte.
func TestAgregarNoEntraLoQueNoEstaProgramado(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorte(t, repo, empDesc, "ABIERTO", 0)
	recibida := sembrarSuelta(t, repo, "RECIBIDA-1", "RECIBIDO")

	n, err := repo.AgregarAlLote(context.Background(), empDesc, lote, []string{recibida})
	if err != nil {
		t.Fatalf("agregar: %v", err)
	}
	if n != 0 {
		t.Fatalf("entró una factura en RECIBIDO")
	}
}

// LOS TRES VERBOS EXIGEN EL CORTE ABIERTO, cada uno en su propio WHERE: el servicio ya miró el
// estado, pero entre esa consulta y la escritura alguien pudo mandar el corte a aprobación.
func TestElBorradorNoSeTocaSiYaSalioDeTesoreria(t *testing.T) {
	for _, estado := range []string{"EN_APROBACION", "APROBADO", "CERRADO", "DESCARTADO"} {
		t.Run(estado, func(t *testing.T) {
			repo := baseDeDescarte(t)
			lote := sembrarCorte(t, repo, empDesc, estado, 2)
			suelta := sembrarSuelta(t, repo, "SUELTA-"+estado, "PROGRAMADO")
			ctx := context.Background()

			if n, err := repo.AgregarAlLote(ctx, empDesc, lote, []string{suelta}); err != nil || n != 0 {
				t.Errorf("agregar a un corte %s: n=%d err=%v", estado, n, err)
			}
			var dentro string
			if err := repo.pool.QueryRow(ctx,
				`SELECT id::text FROM documento_cxp WHERE lote_id = $1::uuid LIMIT 1`, lote).Scan(&dentro); err != nil {
				t.Fatalf("buscar factura del corte: %v", err)
			}
			if n, err := repo.QuitarDelLote(ctx, empDesc, lote, dentro); err != nil || n != 0 {
				t.Errorf("quitar de un corte %s: n=%d err=%v", estado, n, err)
			}
			if n, err := repo.CambiarFechaDeCorte(ctx, empDesc, lote, "2026-12-25"); err != nil || n != 0 {
				t.Errorf("cambiar la fecha de un corte %s: n=%d err=%v", estado, n, err)
			}
			if c := cuantasTiene(t, repo, lote); c != 2 {
				t.Errorf("el corte %s quedó con %d factura(s)", estado, c)
			}
		})
	}
}

// QUITAR DEL BORRADOR NO ES EXCLUIR: la factura vuelve en PROGRAMADO y SIN la huella que alimenta
// el informe de lo que la gerencia sacó.
func TestQuitarDelBorradorNoDejaHuellaDeExclusion(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorte(t, repo, empDesc, "ABIERTO", 2)
	ctx := context.Background()
	var dentro string
	if err := repo.pool.QueryRow(ctx,
		`SELECT id::text FROM documento_cxp WHERE lote_id = $1::uuid LIMIT 1`, lote).Scan(&dentro); err != nil {
		t.Fatalf("buscar: %v", err)
	}
	if n, err := repo.QuitarDelLote(ctx, empDesc, lote, dentro); err != nil || n != 1 {
		t.Fatalf("quitar: n=%d err=%v", n, err)
	}
	var estado, lotePtr, huella string
	if err := repo.pool.QueryRow(ctx, `
		SELECT estado, COALESCE(lote_id::text,''), COALESCE(excluido_lote_numero::text,'')
		  FROM documento_cxp WHERE id = $1::uuid`, dentro).Scan(&estado, &lotePtr, &huella); err != nil {
		t.Fatalf("leer la factura: %v", err)
	}
	if estado != "PROGRAMADO" || lotePtr != "" {
		t.Errorf("la factura quedó %s con lote %q", estado, lotePtr)
	}
	if huella != "" {
		t.Errorf("quedó marcada como excluida por la gerencia (corte %s), y nadie la excluyó", huella)
	}
}

// CAMBIAR LA FECHA MUEVE EL CORTE Y SUS FACTURAS. Si solo se moviera el corte, el papel diría una
// fecha y la Recepción le contaría otra al proveedor.
func TestCambiarLaFechaReprogramaLasFacturas(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorte(t, repo, empDesc, "ABIERTO", 3)
	ctx := context.Background()

	if n, err := repo.CambiarFechaDeCorte(ctx, empDesc, lote, "2026-12-11"); err != nil || n != 1 {
		t.Fatalf("cambiar la fecha: n=%d err=%v", n, err)
	}
	var fechaLote string
	var desalineadas int
	if err := repo.pool.QueryRow(ctx, `
		SELECT to_char(l.fecha_corte,'YYYY-MM-DD'),
		       (SELECT count(*)::int FROM documento_cxp d
		         WHERE d.lote_id = l.id AND (d.fecha_pago_programada IS DISTINCT FROM l.fecha_corte))
		  FROM lote_pago l WHERE l.id = $1::uuid`, lote).Scan(&fechaLote, &desalineadas); err != nil {
		t.Fatalf("leer: %v", err)
	}
	if fechaLote != "2026-12-11" {
		t.Errorf("fecha del corte = %s", fechaLote)
	}
	if desalineadas != 0 {
		t.Errorf("%d factura(s) quedaron programadas para otro día que el corte", desalineadas)
	}
}

// LO QUE SE AGREGA TIENE QUE SALIR EN LA MACRO, NO SOLO ESTAR EN EL CORTE.
//
// En el modo PROVEEDOR el pago sale por REMESAS, y las remesas se arman al crear el lote. Sin
// regenerarlas, la factura agregada quedaba en el corte pero SIN remesa: no aparecía en el papel
// ni en el archivo del banco. El corte decía que la pagaba y el banco no la pagaba.
//
// Medido el 7-dic en pantalla antes de arreglarlo: 10 facturas agregadas a un corte y el reporte
// seguía diciendo «0 facturas».
func TestLoAgregadoEntraEnLaRemesaYNoSoloEnElCorte(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorteModo(t, repo, empDesc, "ABIERTO", 1, ModoProveedor)
	nueva := sembrarSuelta(t, repo, "SUELTA-REM", "PROGRAMADO")
	ctx := context.Background()

	if _, err := repo.AgregarAlLote(ctx, empDesc, lote, []string{nueva}); err != nil {
		t.Fatalf("agregar: %v", err)
	}
	var sinRemesa int
	if err := repo.pool.QueryRow(ctx, `
		SELECT count(*)::int FROM documento_cxp
		 WHERE lote_id = $1::uuid AND remesa_id IS NULL`, lote).Scan(&sinRemesa); err != nil {
		t.Fatalf("contar: %v", err)
	}
	if sinRemesa != 0 {
		t.Errorf("%d factura(s) del corte quedaron sin remesa: están en el corte y NO en la macro", sinRemesa)
	}
}

// Y AL QUITAR, LA REMESA DEJA DE SUMARLA. Si no, el banco debitaría de más.
func TestAlQuitarLaRemesaDejaDeSumarLaFactura(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorteModo(t, repo, empDesc, "ABIERTO", 2, ModoProveedor)
	ctx := context.Background()

	var antes string
	if err := repo.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(monto_crc),0)::text FROM remesa_pago WHERE lote_id = $1::uuid`, lote).Scan(&antes); err != nil {
		t.Fatalf("leer remesas: %v", err)
	}
	var dentro string
	if err := repo.pool.QueryRow(ctx,
		`SELECT id::text FROM documento_cxp WHERE lote_id = $1::uuid LIMIT 1`, lote).Scan(&dentro); err != nil {
		t.Fatalf("buscar: %v", err)
	}
	if _, err := repo.QuitarDelLote(ctx, empDesc, lote, dentro); err != nil {
		t.Fatalf("quitar: %v", err)
	}
	var despues string
	if err := repo.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(monto_crc),0)::text FROM remesa_pago WHERE lote_id = $1::uuid`, lote).Scan(&despues); err != nil {
		t.Fatalf("leer remesas: %v", err)
	}
	if antes == despues {
		t.Errorf("la remesa sigue sumando %s después de sacar una factura: el banco debitaría de más", despues)
	}
}

// Y NO CRUZA EMPRESAS: ninguno de los tres toca el corte de otra.
func TestTrabajarElBorradorNoCruzaEmpresas(t *testing.T) {
	repo := baseDeDescarte(t)
	ajeno := sembrarCorte(t, repo, empAjena, "ABIERTO", 2)
	suelta := sembrarSuelta(t, repo, "SUELTA-AJENA", "PROGRAMADO")
	ctx := context.Background()

	if n, _ := repo.AgregarAlLote(ctx, empDesc, ajeno, []string{suelta}); n != 0 {
		t.Errorf("agregó al corte de otra empresa")
	}
	if n, _ := repo.CambiarFechaDeCorte(ctx, empDesc, ajeno, "2026-12-25"); n != 0 {
		t.Errorf("cambió la fecha del corte de otra empresa")
	}
	var dentro string
	if err := repo.pool.QueryRow(ctx,
		`SELECT id::text FROM documento_cxp WHERE lote_id = $1::uuid LIMIT 1`, ajeno).Scan(&dentro); err != nil {
		t.Fatalf("buscar: %v", err)
	}
	if n, _ := repo.QuitarDelLote(ctx, empDesc, ajeno, dentro); n != 0 {
		t.Errorf("quitó una factura del corte de otra empresa")
	}
	if c := cuantasTiene(t, repo, ajeno); c != 2 {
		t.Errorf("el corte ajeno quedó con %d factura(s)", c)
	}
}
