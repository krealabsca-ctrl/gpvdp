package cxp

// LOS RESPONSABLES DE UN ÁREA QUE YA NO TRABAJAN ACÁ (30-nov-2026).
//
// Una persona que sale no se borra —tiene eventos de auditoría colgando, y la auditoría es
// append-only—: se desactiva, y a veces se anonimiza su correo a `baja.<uuid>@invalid.local`. Su
// fila en `departamento_validador` queda.
//
// Medido ese día en la base de Valle de Paz: **Logística figuraba con 5 responsables y 4 eran
// cuentas muertas**, dos de ellas ya anonimizadas; el único vivo era el admin de la instalación.
// Quien administra las áreas veía el área cubierta.
//
// LO CARO NO ES LA LISTA. `EscalarValidacion` usa esta misma consulta para decidir si una factura
// está trancada (`sinValidador := len(vals) == 0`). Con los fantasmas adentro, un departamento sin
// UN SOLO validador vivo se veía cubierto: el escalamiento se rechazaba y la factura se quedaba
// esperando a vencerse para poder moverse.
//
// Va contra Postgres de verdad porque lo que se protege ES el SQL.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var tablasValidadores = []string{"empresa", "usuario", "departamento", "departamento_validador"}

const (
	empVV   = "c1c1c1c1-d1d1-4e1e-8f1f-a1a1a1a1a1a1"
	deptoVV = "c2c2c2c2-d2d2-4e2e-8f2f-a2a2a2a2a2a2"
	vivaVV  = "c3c3c3c3-d3d3-4e3e-8f3f-a3a3a3a3a3a3"
	bajaVV  = "c4c4c4c4-d4d4-4e4e-8f4f-a4a4a4a4a4a4"
	anonVV  = "c5c5c5c5-d5d5-4e5e-8f5f-a5a5a5a5a5a5"
)

func baseDeValidadores(t *testing.T) *pgRepository {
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
	esquema := fmt.Sprintf("prueba_valid_%d", time.Now().UnixNano())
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
	for _, tabla := range tablasValidadores {
		if _, err := admin.Exec(ctx,
			fmt.Sprintf(`CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)`, esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("dsn: %v", err)
	}
	// El pool ve SOLO el esquema temporal: una tabla olvidada falla en vez de leer la real.
	cfg.ConnConfig.RuntimeParams["search_path"] = esquema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, q := range []string{
		`INSERT INTO empresa (id, nombre) VALUES ('` + empVV + `', 'Valle de Paz')`,
		`INSERT INTO departamento (id, empresa_id, nombre, activo)
		 VALUES ('` + deptoVV + `', '` + empVV + `', 'Logística', true)`,
		// La que sigue trabajando acá.
		`INSERT INTO usuario (id, nombre, email, password_hash, activo)
		 VALUES ('` + vivaVV + `', 'Jefa de Logística', 'logistica.vv@prueba.local', 'x', true)`,
		// La que salió: desactivada, con su correo todavía legible.
		`INSERT INTO usuario (id, nombre, email, password_hash, activo)
		 VALUES ('` + bajaVV + `', 'Ex Jefe', 'exjefe.vv@prueba.local', 'x', false)`,
		// La que salió hace rato: ya anonimizada, como las dos de la base real.
		`INSERT INTO usuario (id, nombre, email, password_hash, activo)
		 VALUES ('` + anonVV + `', 'Usuario dado de baja', 'baja.` + anonVV + `@invalid.local', 'x', false)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("sembrar catálogo: %v", err)
		}
	}
	return &pgRepository{pool: pool}
}

func asignarVV(t *testing.T, r *pgRepository, usuarioID, rol string) {
	t.Helper()
	if _, err := r.pool.Exec(context.Background(),
		`INSERT INTO departamento_validador (departamento_id, usuario_id, rol) VALUES ($1::uuid, $2::uuid, $3)`,
		deptoVV, usuarioID, rol); err != nil {
		t.Fatalf("asignar validador: %v", err)
	}
}

// SOLO SALEN LAS CUENTAS VIVAS.
func TestLosValidadoresDadosDeBajaNoSeListan(t *testing.T) {
	repo := baseDeValidadores(t)
	asignarVV(t, repo, vivaVV, "TITULAR")
	asignarVV(t, repo, bajaVV, "TITULAR")
	asignarVV(t, repo, anonVV, "TITULAR")

	vals, err := repo.ListarValidadores(context.Background(), empVV, deptoVV)
	if err != nil {
		t.Fatalf("listar validadores: %v", err)
	}
	if len(vals) != 1 {
		t.Fatalf("salieron %d validadores; se esperaba 1. Así es como Logística figuraba con 5 y "+
			"4 eran cuentas muertas: %+v", len(vals), vals)
	}
	if vals[0].UsuarioID != vivaVV {
		t.Errorf("salió el validador equivocado: %+v", vals[0])
	}
	for _, v := range vals {
		if len(v.Email) >= 5 && v.Email[:5] == "baja." {
			t.Errorf("se listó una cuenta anonimizada: %s", v.Email)
		}
	}
}

// LO QUE DESTRANCA LA FACTURA: un área cuyo único responsable se fue está SIN validador, y eso es
// lo que `EscalarValidacion` necesita ver para dejar escalar.
func TestUnAreaSinNadieVivoQuedaSinValidador(t *testing.T) {
	repo := baseDeValidadores(t)
	asignarVV(t, repo, bajaVV, "TITULAR")
	asignarVV(t, repo, anonVV, "SUPLENTE")

	vals, err := repo.ListarValidadores(context.Background(), empVV, deptoVV)
	if err != nil {
		t.Fatalf("listar validadores: %v", err)
	}
	if len(vals) != 0 {
		t.Fatalf("el área quedó 'cubierta' por %d cuenta(s) muerta(s): el escalamiento se rechaza "+
			"y la factura espera a vencerse. %+v", len(vals), vals)
	}
}

// Y EL ORDEN NO SE PIERDE: el titular vivo va antes que el suplente vivo.
func TestElTitularVivoVaPrimero(t *testing.T) {
	repo := baseDeValidadores(t)
	if _, err := repo.pool.Exec(context.Background(),
		`INSERT INTO usuario (id, nombre, email, password_hash, activo)
		 VALUES ('c6c6c6c6-d6d6-4e6e-8f6f-a6a6a6a6a6a6', 'Aaa Suplente', 'sup.vv@prueba.local', 'x', true)`); err != nil {
		t.Fatalf("sembrar suplente: %v", err)
	}
	// El suplente se llama «Aaa» a propósito: por nombre iría primero, así que si el orden se
	// rompiera quedaría arriba del titular.
	asignarVV(t, repo, "c6c6c6c6-d6d6-4e6e-8f6f-a6a6a6a6a6a6", "SUPLENTE")
	asignarVV(t, repo, vivaVV, "TITULAR")
	asignarVV(t, repo, bajaVV, "TITULAR")

	vals, err := repo.ListarValidadores(context.Background(), empVV, deptoVV)
	if err != nil {
		t.Fatalf("listar validadores: %v", err)
	}
	if len(vals) != 2 || vals[0].Rol != "TITULAR" {
		t.Fatalf("el orden titular-primero se perdió: %+v", vals)
	}
}
