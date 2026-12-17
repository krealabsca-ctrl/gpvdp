package shared

// UN EVENTO DE AUDITORÍA NO SE PIERDE POR SU id (15-dic-2026).
//
// `auditoria_evento.entidad_id` es de tipo uuid. Un llamador que le pasara una clave de negocio
// —«2026-01» para un período, «CRC» para una moneda— hacía fallar el INSERT ENTERO; y como
// Registrar es best-effort (loguea y sigue, para no tumbar la operación que audita), el evento
// desaparecía sin que nadie se enterara. Así se perdieron TODOS los de `presupuesto_ingreso` y
// `politica_caja`: cero filas de esas dos entidades en una base con cientos de eventos.
//
// Esto no se puede probar con un doble: el que rechaza la cadena es PostgreSQL, no Go. Un falso
// pool aceptaría cualquier texto y la prueba pasaría mientras en producción no se guarda nada.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

func baseDeAuditoriaShared(t *testing.T) *pgxpool.Pool {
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
	esquema := fmt.Sprintf("prueba_audshared_%d", time.Now().UnixNano())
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
	for _, tabla := range []string{"empresa", "usuario", "auditoria_evento"} {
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
	return pool
}

// UNA CLAVE QUE NO ES UUID YA NO SE LLEVA EL EVENTO POR DELANTE.
//
// Entre perder el evento entero y perder el id, se pierde el id: la acción, el usuario, la fecha y
// el valor son la mayor parte de lo que una auditoría necesita, y la clave de negocio suele venir
// también adentro del valor.
func TestUnIDQueNoEsUUIDNoTiraElEvento(t *testing.T) {
	pool := baseDeAuditoriaShared(t)
	ctx := context.Background()
	audit := NewAudit(pool, zap.NewNop())

	empresa := "b1b1b1b1-c1c1-4d1d-8e1e-f1f1f1f1f1f1"
	if _, err := pool.Exec(ctx, `INSERT INTO empresa (id, nombre) VALUES ($1::uuid, 'Prueba')`, empresa); err != nil {
		t.Fatalf("sembrar empresa: %v", err)
	}

	for _, clave := range []string{"2026-01", "CRC", "2026-01|abc", "no-es-un-uuid-pero-mide-36ch!!!!!!!!"} {
		id := clave
		audit.Registrar(ctx, Evento{
			EmpresaID: &empresa, Entidad: "prueba", EntidadID: &id, Accion: "ACTO",
			ValorNuevo: map[string]string{"clave": clave},
		})
	}

	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM auditoria_evento WHERE entidad = 'prueba'`).Scan(&n); err != nil {
		t.Fatalf("contar: %v", err)
	}
	if n != 4 {
		t.Fatalf("se guardaron %d de 4 eventos: una clave que no es uuid sigue tirando el evento", n)
	}

	// Y el dato no se perdió: la clave viaja en el valor, que es donde se puede leer.
	var valor string
	if err := pool.QueryRow(ctx,
		`SELECT valor_nuevo->>'clave' FROM auditoria_evento WHERE entidad = 'prueba' ORDER BY ts LIMIT 1`).
		Scan(&valor); err != nil {
		t.Fatalf("leer el valor: %v", err)
	}
	if valor != "2026-01" {
		t.Errorf("la clave se perdió: %q", valor)
	}
}

// UN UUID DE VERDAD SIGUE GUARDÁNDOSE EN SU COLUMNA: el guardarraíl no puede tragarse los ids
// buenos, o la auditoría dejaría de poder filtrarse por entidad.
func TestUnUUIDValidoSiSeGuarda(t *testing.T) {
	pool := baseDeAuditoriaShared(t)
	ctx := context.Background()
	audit := NewAudit(pool, zap.NewNop())

	empresa := "b2b2b2b2-c2c2-4d2d-8e2e-f2f2f2f2f2f2"
	if _, err := pool.Exec(ctx, `INSERT INTO empresa (id, nombre) VALUES ($1::uuid, 'Prueba')`, empresa); err != nil {
		t.Fatalf("sembrar empresa: %v", err)
	}
	id := "b3b3b3b3-c3c3-4d3d-8e3e-f3f3f3f3f3f3"
	audit.Registrar(ctx, Evento{
		EmpresaID: &empresa, Entidad: "prueba", EntidadID: &id, Accion: "ACTO",
		ValorAnterior: map[string]string{"monto": "100"},
		ValorNuevo:    map[string]string{"monto": "200"},
	})

	var guardado, antes, despues string
	if err := pool.QueryRow(ctx,
		`SELECT entidad_id::text, valor_anterior->>'monto', valor_nuevo->>'monto'
		   FROM auditoria_evento WHERE entidad = 'prueba'`).Scan(&guardado, &antes, &despues); err != nil {
		t.Fatalf("leer: %v", err)
	}
	if guardado != id {
		t.Errorf("entidad_id = %q, se esperaba %q", guardado, id)
	}
	// Y el valor ANTERIOR llega a su columna: es la mitad de la respuesta a «quién movió esto».
	if antes != "100" || despues != "200" {
		t.Errorf("de %q a %q; se esperaba de 100 a 200", antes, despues)
	}
}

// Un valor anterior ausente se guarda como NULL y no como el texto «null»: esa diferencia es la
// que distingue «no se registró» de «no había nada», y de ella cuelga lo que la pantalla afirma.
func TestSinValorAnteriorLaColumnaQuedaNula(t *testing.T) {
	pool := baseDeAuditoriaShared(t)
	ctx := context.Background()
	audit := NewAudit(pool, zap.NewNop())

	empresa := "b4b4b4b4-c4c4-4d4d-8e4e-f4f4f4f4f4f4"
	if _, err := pool.Exec(ctx, `INSERT INTO empresa (id, nombre) VALUES ($1::uuid, 'Prueba')`, empresa); err != nil {
		t.Fatalf("sembrar empresa: %v", err)
	}
	audit.Registrar(ctx, Evento{
		EmpresaID: &empresa, Entidad: "prueba", Accion: "ACTO",
		ValorNuevo: map[string]string{"monto": "200"},
	})

	var nulo bool
	if err := pool.QueryRow(ctx,
		`SELECT valor_anterior IS NULL FROM auditoria_evento WHERE entidad = 'prueba'`).Scan(&nulo); err != nil {
		t.Fatalf("leer: %v", err)
	}
	if !nulo {
		t.Error("el valor anterior ausente tiene que quedar NULL en la columna")
	}
}
