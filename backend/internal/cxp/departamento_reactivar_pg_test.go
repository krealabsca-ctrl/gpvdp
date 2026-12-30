package cxp

// DESACTIVAR UN DEPARTAMENTO NO PUEDE SER UNA PUERTA DE UNA SOLA DIRECCIÓN.
//
// Lo que pasó en producción el 23-dic-2026: la empresa desactivó sus departamentos para «crearlos
// nuevos y ordenados», y se quedó sin salida. El nombre es único por empresa SIN mirar el estado,
// así que crear «Ingenieria» de nuevo rebotaba con «ya existe» sobre algo que ya no se veía en la
// lista de activos; y la pantalla de Catálogos no ofrecía nada para volver a activarlo.
//
// Va contra Postgres porque lo que se prueba es el índice único y qué pasa al chocar con él: un
// doble no tiene el índice y daría verde siempre.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func baseDeDepartamentos(t *testing.T) (*pgRepository, string) {
	t.Helper()
	ctx := context.Background()
	dsn := os.Getenv("GPVDP_TEST_DSN")
	if dsn == "" {
		dsn = "postgres://gpvdp:localdev@127.0.0.1:5432/gpvdp?sslmode=disable"
	}
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("sin base de datos (%v)", err)
	}
	if err := admin.Ping(ctx); err != nil {
		admin.Close()
		t.Skipf("sin base de datos (%v)", err)
	}
	esquema := fmt.Sprintf("prueba_depto_%d", time.Now().UnixNano())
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
	// INCLUDING ALL copia el índice único (empresa_id, nombre), que es el que hace de trampa.
	for _, tabla := range []string{"empresa", "departamento"} {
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

	empresaID := "d1d1d1d1-e1e1-4f1f-8a1a-b1b1b1b1b1b1"
	if _, err := pool.Exec(ctx,
		`INSERT INTO empresa (id, nombre) VALUES ($1::uuid, 'Valle de Paz')`, empresaID); err != nil {
		t.Fatalf("sembrar empresa: %v", err)
	}
	return &pgRepository{pool: pool}, empresaID
}

func TestUnDepartamentoDesactivadoSePuedeVolverAActivar(t *testing.T) {
	repo, empresaID := baseDeDepartamentos(t)
	ctx := context.Background()

	d, err := repo.CrearDepartamento(ctx, empresaID, DepartamentoInput{Nombre: "Ingenieria", Codigo: "ING"})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	if err := repo.DesactivarDepartamento(ctx, empresaID, d.ID); err != nil {
		t.Fatalf("desactivar: %v", err)
	}
	if err := repo.ReactivarDepartamento(ctx, empresaID, d.ID); err != nil {
		t.Fatalf("reactivar: %v", err)
	}

	lista, err := repo.ListarDepartamentos(ctx, empresaID, true)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if len(lista) != 1 || !lista[0].Activo {
		t.Fatalf("el departamento no volvió a estar activo: %+v", lista)
	}
}

func TestCrearUnoQueExisteInactivoDiceQueSeReactive(t *testing.T) {
	repo, empresaID := baseDeDepartamentos(t)
	ctx := context.Background()

	d, err := repo.CrearDepartamento(ctx, empresaID, DepartamentoInput{Nombre: "Legal", Codigo: "LEG"})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	if err := repo.DesactivarDepartamento(ctx, empresaID, d.ID); err != nil {
		t.Fatalf("desactivar: %v", err)
	}

	// El usuario cree que lo quitó de en medio y lo vuelve a crear «ordenado».
	_, err = repo.CrearDepartamento(ctx, empresaID, DepartamentoInput{Nombre: "Legal", Codigo: "LEG-01"})
	if !errors.Is(err, ErrDepartamentoInactivoConEseNombre) {
		t.Fatalf("se esperaba el aviso de que está inactivo, llegó: %v", err)
	}
}

func TestCrearUnoQueExisteACTIVOSigueDiciendoDuplicado(t *testing.T) {
	repo, empresaID := baseDeDepartamentos(t)
	ctx := context.Background()

	if _, err := repo.CrearDepartamento(ctx, empresaID, DepartamentoInput{Nombre: "Cobros"}); err != nil {
		t.Fatalf("crear: %v", err)
	}
	// Este caso NO cambia: el que está a la vista en la lista ya ocupa el nombre, y mandar a
	// «reactivarlo» sería un consejo falso.
	_, err := repo.CrearDepartamento(ctx, empresaID, DepartamentoInput{Nombre: "Cobros"})
	if !errors.Is(err, ErrDepartamentoDuplicado) {
		t.Fatalf("se esperaba duplicado, llegó: %v", err)
	}
}
