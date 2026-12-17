package bancos

// El guardarraíl de empresa del recorte, contra PostgreSQL de verdad.
//
// La prueba del servicio usa un doble y comprueba que un ámbito sin nombre se rechaza; lo que
// hace que el nombre venga vacío para un área de OTRA empresa es el `empresa_id` del SQL, y eso
// solo se puede probar contra la base. Es la regla que no se negocia: datos de una empresa no se
// ven desde otra.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func pgParaAmbito(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gpvdp:gpvdp@localhost:5432/gpvdp?sslmode=disable"
	}
	esquema := fmt.Sprintf("prueba_ambito_%d", time.Now().UnixNano())

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Skipf("sin base de datos (%v)", err)
	}
	ctx := context.Background()
	admin, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Skipf("sin base de datos (%v)", err)
	}
	if err := admin.Ping(ctx); err != nil {
		admin.Close()
		t.Skipf("sin base de datos (%v)", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+esquema); err != nil {
		admin.Close()
		t.Skipf("sin permiso para crear esquema (%v)", err)
	}
	for _, tabla := range []string{"empresa", "gerencia", "departamento"} {
		if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)", esquema, tabla, tabla)); err != nil {
			admin.Exec(ctx, "DROP SCHEMA "+esquema+" CASCADE")
			admin.Close()
			t.Skipf("no se pudo copiar %s (%v)", tabla, err)
		}
	}
	admin.Close()

	cfg2, _ := pgxpool.ParseConfig(url)
	cfg2.ConnConfig.RuntimeParams["search_path"] = esquema
	pool, err := pgxpool.NewWithConfig(ctx, cfg2)
	if err != nil {
		t.Skipf("sin base de datos (%v)", err)
	}
	t.Cleanup(func() {
		pool.Close()
		limpia, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err == nil {
			limpia.Exec(context.Background(), "DROP SCHEMA "+esquema+" CASCADE")
			limpia.Close()
		}
	})
	return pool, esquema
}

func TestElNombreDelAmbitoNoCruzaEmpresas(t *testing.T) {
	pool, _ := pgParaAmbito(t)
	ctx := context.Background()
	repo := &pgRepository{pool: pool}

	const mia, otra = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"
	const depto, geren = "33333333-3333-3333-3333-333333333333", "44444444-4444-4444-4444-444444444444"

	for _, e := range []struct{ id, nombre string }{{mia, "La mía"}, {otra, "La otra"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO empresa (id, nombre) VALUES ($1::uuid, $2)`, e.id, e.nombre); err != nil {
			t.Skipf("no se pudo sembrar empresa (%v)", err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO gerencia (id, empresa_id, nombre) VALUES ($1::uuid, $2::uuid, 'Operacional')`, geren, otra); err != nil {
		t.Skipf("no se pudo sembrar gerencia (%v)", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO departamento (id, empresa_id, nombre) VALUES ($1::uuid, $2::uuid, 'Mercadeo')`, depto, otra); err != nil {
		t.Skipf("no se pudo sembrar departamento (%v)", err)
	}

	// Desde la empresa de al lado: el área existe, pero no para quien pregunta.
	n, err := repo.NombreDelAmbito(ctx, mia, AmbitoOutlook{DepartamentoID: depto})
	if err != nil {
		t.Fatalf("nombre del ámbito: %v", err)
	}
	if n != "" {
		t.Errorf("un área de otra empresa devolvió nombre %q: el outlook se armaría con su gasto", n)
	}
	n, err = repo.NombreDelAmbito(ctx, mia, AmbitoOutlook{GerenciaID: geren})
	if err != nil {
		t.Fatalf("nombre del ámbito: %v", err)
	}
	if n != "" {
		t.Errorf("una gerencia de otra empresa devolvió nombre %q", n)
	}

	// Desde su propia empresa sí tiene nombre: si no, la prueba de arriba pasaría por accidente.
	if n, err = repo.NombreDelAmbito(ctx, otra, AmbitoOutlook{DepartamentoID: depto}); err != nil || n != "Mercadeo" {
		t.Errorf("desde su empresa el área tiene que nombrarse: %q, %v", n, err)
	}
	if n, err = repo.NombreDelAmbito(ctx, otra, AmbitoOutlook{GerenciaID: geren}); err != nil || n != "Operacional" {
		t.Errorf("desde su empresa la gerencia tiene que nombrarse: %q, %v", n, err)
	}
}

func TestSinAmbitoNoHayNombre(t *testing.T) {
	pool, _ := pgParaAmbito(t)
	repo := &pgRepository{pool: pool}
	n, err := repo.NombreDelAmbito(context.Background(), "11111111-1111-1111-1111-111111111111", AmbitoOutlook{})
	if err != nil {
		t.Fatalf("nombre del ámbito sin recorte: %v", err)
	}
	if n != "" {
		t.Errorf("sin recorte no hay nombre, salió %q", n)
	}
}
