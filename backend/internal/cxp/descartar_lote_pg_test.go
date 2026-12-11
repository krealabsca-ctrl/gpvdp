package cxp

// DESCARTAR UN CORTE (mig 0129, 3-dic-2026).
//
// Va contra Postgres de verdad porque lo que se protege es la TRANSACCIÓN: el corte se marca y las
// facturas se sueltan, o no pasa ninguna de las dos. Las dos mitades separadas dejan estados que
// nadie sabe leer —un corte abierto y vacío, o un corte descartado con las facturas amarradas para
// siempre fuera de la bandeja—.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// `remesa_pago` entra porque el corte por proveedor se paga POR REMESA: sin ella no se puede
// probar que agregar y quitar las mantienen al día (ver `borrador_lote_pg_test.go`).
// `anticipo_aplicacion` entra porque `netoAPagarSQL` —la MISMA expresión que arma el archivo de
// pago— la consulta para descontar los anticipos ya pagados. Sin ella, rehacer las remesas falla.
var tablasDescarte = []string{"empresa", "usuario", "proveedor", "documento_cxp", "lote_pago",
	"remesa_pago", "anticipo_aplicacion", "cxp_nota_credito_aplicacion", "pago_parcial"}

const (
	empDesc  = "d1d1d1d1-e1e1-4f1f-8a1a-b1b1b1b1b1b1"
	usrDesc  = "d2d2d2d2-e2e2-4f2f-8a2a-b2b2b2b2b2b2"
	provDesc = "d3d3d3d3-e3e3-4f3f-8a3a-b3b3b3b3b3b3"
	// La OTRA empresa: ningún descarte puede tocar su corte.
	empAjena = "d4d4d4d4-e4e4-4f4f-8a4a-b4b4b4b4b4b4"
)

func baseDeDescarte(t *testing.T) *pgRepository {
	t.Helper()
	dsn := os.Getenv("GPVDP_TEST_DSN")
	if dsn == "" {
		dsn = "postgres://gpvdp:localdev@127.0.0.1:5432/gpvdp?sslmode=disable"
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("sin base de datos (%v)", err)
	}
	if err := admin.Ping(ctx); err != nil {
		admin.Close()
		t.Skipf("sin base de datos (%v)", err)
	}
	esquema := fmt.Sprintf("prueba_desc_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA `+esquema); err != nil {
		admin.Close()
		t.Fatalf("crear esquema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), `DROP SCHEMA `+esquema+` CASCADE`); err != nil {
			t.Errorf("borrar esquema: %v", err)
		}
		admin.Close()
	})
	for _, tabla := range tablasDescarte {
		if _, err := admin.Exec(ctx,
			fmt.Sprintf(`CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)`, esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("dsn: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = esquema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, q := range []string{
		`INSERT INTO empresa (id, nombre) VALUES ('` + empDesc + `', 'Valle de Paz')`,
		`INSERT INTO empresa (id, nombre) VALUES ('` + empAjena + `', 'Coopeprofa')`,
		`INSERT INTO usuario (id, nombre, email, password_hash)
		 VALUES ('` + usrDesc + `', 'Tesorería', 'teso.desc@prueba.local', 'x')`,
		`INSERT INTO proveedor (id, empresa_id, nombre)
		 VALUES ('` + provDesc + `', '` + empDesc + `', 'VOLCANO 506 S.A')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("sembrar catálogo: %v", err)
		}
	}
	return &pgRepository{pool: pool}
}

// sembrarCorte crea un lote en el estado dado con n facturas PROGRAMADAS adentro.
func sembrarCorte(t *testing.T, r *pgRepository, empresaID, estado string, n int) string {
	t.Helper()
	ctx := context.Background()
	var loteID string
	if err := r.pool.QueryRow(ctx, `
		INSERT INTO lote_pago (empresa_id, numero, fecha_corte, estado, creado_por, modo_pago)
		VALUES ($1::uuid, nextval(pg_get_serial_sequence('lote_pago','numero')), '2026-12-04', $2, $3::uuid, 'PROVEEDOR')
		RETURNING id::text`, empresaID, estado, usrDesc).Scan(&loteID); err != nil {
		// Si `numero` no es serial en este esquema, se numera a mano.
		if err2 := r.pool.QueryRow(ctx, `
			INSERT INTO lote_pago (empresa_id, numero, fecha_corte, estado, creado_por, modo_pago)
			VALUES ($1::uuid, (SELECT COALESCE(MAX(numero),0)+1 FROM lote_pago), '2026-12-04', $2, $3::uuid, 'PROVEEDOR')
			RETURNING id::text`, empresaID, estado, usrDesc).Scan(&loteID); err2 != nil {
			t.Fatalf("sembrar corte: %v / %v", err, err2)
		}
	}
	for i := 0; i < n; i++ {
		if _, err := r.pool.Exec(ctx, `
			INSERT INTO documento_cxp
				(empresa_id, proveedor_id, clave, consecutivo, fecha_emision, estado, moneda,
				 total, total_crc, retencion, lote_id)
			VALUES ($1::uuid,$2::uuid,$3,$3,'2026-11-20','PROGRAMADO','CRC',100000,100000,0,$4::uuid)`,
			empresaID, provDesc, fmt.Sprintf("F-%s-%d", loteID[:8], i), loteID); err != nil {
			t.Fatalf("sembrar factura: %v", err)
		}
	}
	return loteID
}

func estadoYFacturas(t *testing.T, r *pgRepository, loteID string) (string, int) {
	t.Helper()
	var estado string
	var n int
	if err := r.pool.QueryRow(context.Background(), `
		SELECT l.estado, (SELECT count(*) FROM documento_cxp d WHERE d.lote_id = l.id)::int
		  FROM lote_pago l WHERE l.id = $1::uuid`, loteID).Scan(&estado, &n); err != nil {
		t.Fatalf("leer el corte: %v", err)
	}
	return estado, n
}

// LAS DOS MITADES PASAN JUNTAS: el corte queda DESCARTADO y sus facturas sueltas.
func TestDescartarMarcaElCorteYSueltaSusFacturas(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorte(t, repo, empDesc, "ABIERTO", 3)

	n, err := repo.DescartarLote(context.Background(), empDesc, lote, usrDesc, "el corte salió con la fecha equivocada")
	if err != nil {
		t.Fatalf("descartar: %v", err)
	}
	if n != 1 {
		t.Fatalf("filas afectadas = %d; se esperaba 1", n)
	}
	estado, facturas := estadoYFacturas(t, repo, lote)
	if estado != "DESCARTADO" {
		t.Errorf("estado = %s", estado)
	}
	if facturas != 0 {
		t.Errorf("quedaron %d factura(s) amarradas al corte descartado: fuera de la bandeja para siempre", facturas)
	}
}

// Y LAS FACTURAS VUELVEN ENTERAS: siguen en PROGRAMADO y SIN la huella de exclusión, que cuenta
// otra historia —«la gerencia me sacó»— y llenaría el informe de control con 32 falsos positivos.
func TestLasFacturasDelCorteDescartadoVuelvenIntactas(t *testing.T) {
	repo := baseDeDescarte(t)
	lote := sembrarCorte(t, repo, empDesc, "ABIERTO", 2)

	if _, err := repo.DescartarLote(context.Background(), empDesc, lote, usrDesc,
		"se armó con el banco de origen equivocado"); err != nil {
		t.Fatalf("descartar: %v", err)
	}
	var programadas, conHuella int
	if err := repo.pool.QueryRow(context.Background(), `
		SELECT count(*) FILTER (WHERE estado = 'PROGRAMADO'),
		       count(*) FILTER (WHERE excluido_lote_en IS NOT NULL OR excluido_lote_numero IS NOT NULL)
		  FROM documento_cxp WHERE empresa_id = $1::uuid`, empDesc).Scan(&programadas, &conHuella); err != nil {
		t.Fatalf("contar: %v", err)
	}
	if programadas != 2 {
		t.Errorf("facturas en PROGRAMADO = %d; se esperaban 2: descartar el corte no castiga la factura", programadas)
	}
	if conHuella != 0 {
		t.Errorf("%d factura(s) quedaron marcadas como excluidas por la gerencia, y nadie las excluyó", conHuella)
	}
}

// NO SE DESCARTA LO QUE YA SALIÓ DE TESORERÍA. El UPDATE exige ABIERTO por su cuenta: entre la
// consulta del servicio y esta escritura, alguien pudo mandar el corte a aprobación.
func TestNoSeDescartaUnCorteQueYaSalioDeTesoreria(t *testing.T) {
	for _, estado := range []string{"EN_APROBACION", "APROBADO", "CERRADO"} {
		t.Run(estado, func(t *testing.T) {
			repo := baseDeDescarte(t)
			lote := sembrarCorte(t, repo, empDesc, estado, 2)

			n, err := repo.DescartarLote(context.Background(), empDesc, lote, usrDesc,
				"motivo suficientemente largo para pasar")
			if err != nil {
				t.Fatalf("descartar: %v", err)
			}
			if n != 0 {
				t.Fatalf("descartó un corte %s", estado)
			}
			e, facturas := estadoYFacturas(t, repo, lote)
			if e != estado {
				t.Errorf("el estado cambió a %s", e)
			}
			// LO QUE IMPORTA: tampoco se soltaron las facturas. Si el UPDATE del corte no movió
			// nada pero el de las facturas sí, el corte quedaría en aprobación y vacío.
			if facturas != 2 {
				t.Errorf("soltó %d factura(s) de un corte %s que no se descartó", 2-facturas, estado)
			}
		})
	}
}

// Y NO CRUZA EMPRESAS: el descarte de una no toca el corte de la otra.
func TestElDescarteNoTocaElCorteDeOtraEmpresa(t *testing.T) {
	repo := baseDeDescarte(t)
	ajeno := sembrarCorte(t, repo, empAjena, "ABIERTO", 2)

	n, err := repo.DescartarLote(context.Background(), empDesc, ajeno, usrDesc,
		"intento de descartar el corte de la otra empresa")
	if err != nil {
		t.Fatalf("descartar: %v", err)
	}
	if n != 0 {
		t.Fatalf("descartó el corte de otra empresa")
	}
	estado, facturas := estadoYFacturas(t, repo, ajeno)
	if estado != "ABIERTO" || facturas != 2 {
		t.Errorf("el corte ajeno quedó %s con %d factura(s)", estado, facturas)
	}
}
