package cxc

import (
	"context"
	"github.com/shopspring/decimal"
	"testing"
)

// Nombrar al encargado de una asociación le pasa los contratos HUÉRFANOS de esa asociación, y
// solo esos: lo que el archivo o una persona ya asignó no se toca.
func TestElEncargadoAdoptaSoloLosContratosSinDuenio(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)

	encargado := crearGestorDePrueba(t, repo, empresaID, "Encargada de la asociación")
	otro := crearGestorDePrueba(t, repo, empresaID, "Otro gestor")
	aso := crearAsociacionDePrueba(t, repo, empresaID, "ASOPRUEBA")
	otraAso := crearAsociacionDePrueba(t, repo, empresaID, "OTRA")

	huerfano1 := contratoDeAsociacion(t, repo, empresaID, "E-1", aso, "")
	huerfano2 := contratoDeAsociacion(t, repo, empresaID, "E-2", aso, "")
	conDuenio := contratoDeAsociacion(t, repo, empresaID, "E-3", aso, otro)
	deOtraAso := contratoDeAsociacion(t, repo, empresaID, "E-4", otraAso, "")

	n, err := repo.GuardarEncargadoDeAsociacion(ctx, empresaID, aso, encargado)
	if err != nil {
		t.Fatalf("guardar encargado: %v", err)
	}
	if n != 2 {
		t.Errorf("adoptados = %d, se esperaban 2 (los huérfanos de ESA asociación)", n)
	}
	for _, c := range []string{huerfano1, huerfano2} {
		if g := gestorDe(t, repo, c); g != encargado {
			t.Errorf("el contrato huérfano debió quedar con la encargada; quedó con %q", g)
		}
	}
	if g := gestorDe(t, repo, conDuenio); g != otro {
		t.Error("un contrato que ya tenía gestor NO se le quita para dárselo al encargado")
	}
	if g := gestorDe(t, repo, deOtraAso); g != "" {
		t.Error("el encargado de una asociación no toca los contratos de otra")
	}
}

// Quitar el encargado no le arrebata la cartera: lo que ya se asignó, asignado queda.
func TestQuitarElEncargadoNoDesasignaLaCartera(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)

	encargado := crearGestorDePrueba(t, repo, empresaID, "Encargado")
	aso := crearAsociacionDePrueba(t, repo, empresaID, "ASOPRUEBA")
	c := contratoDeAsociacion(t, repo, empresaID, "E-9", aso, "")

	if _, err := repo.GuardarEncargadoDeAsociacion(ctx, empresaID, aso, encargado); err != nil {
		t.Fatalf("nombrar: %v", err)
	}
	if _, err := repo.GuardarEncargadoDeAsociacion(ctx, empresaID, aso, ""); err != nil {
		t.Fatalf("quitar: %v", err)
	}
	if g := gestorDe(t, repo, c); g != encargado {
		t.Errorf("el contrato debía conservar su gestor; quedó con %q", g)
	}
}

// Un gestor de OTRA empresa no se puede poner de encargado.
func TestElEncargadoTieneQueSerDeLaMismaEmpresa(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	ajeno := crearGestorDePrueba(t, repo, "11111111-1111-1111-1111-111111111111", "De otra empresa")
	aso := crearAsociacionDePrueba(t, repo, empresaID, "ASOPRUEBA")

	if _, err := repo.GuardarEncargadoDeAsociacion(ctx, empresaID, aso, ajeno); err == nil {
		t.Fatal("se esperaba un error: el gestor es de otra empresa")
	}
}

// ---- utilitarios ----

func crearAsociacionDePrueba(t *testing.T, r *pgRepository, empresaID, nombre string) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(),
		`INSERT INTO cxc_asociacion (empresa_id, nombre) VALUES ($1::uuid,$2) RETURNING id::text`,
		empresaID, nombre).Scan(&id)
	if err != nil {
		t.Fatalf("crear asociación %q: %v", nombre, err)
	}
	return id
}

func contratoDeAsociacion(t *testing.T, r *pgRepository, empresaID, numero, asociacionID, gestorID string) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(),
		`INSERT INTO contrato_cxc (empresa_id, numero, cliente_nombre, asociacion_id, gestor_id)
		 VALUES ($1::uuid,$2,'Cliente',$3::uuid,NULLIF($4,'')::uuid) RETURNING id::text`,
		empresaID, numero, asociacionID, gestorID).Scan(&id)
	if err != nil {
		t.Fatalf("crear contrato %q: %v", numero, err)
	}
	return id
}

func gestorDe(t *testing.T, r *pgRepository, contratoID string) string {
	t.Helper()
	var g string
	if err := r.pool.QueryRow(context.Background(),
		`SELECT COALESCE(gestor_id::text,'') FROM contrato_cxc WHERE id = $1::uuid`,
		contratoID).Scan(&g); err != nil {
		t.Fatalf("leer gestor: %v", err)
	}
	return g
}

// LA REGLA DEL NEGOCIO: una venta nueva que entra por una asociación nace a nombre del encargado
// de esa asociación. Y si el archivo SÍ nombra un gestor, manda el archivo.
func TestLaVentaNuevaDeAsociacionNaceConSuEncargado(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)

	encargada := crearGestorDePrueba(t, repo, empresaID, "Encargada")
	otra := crearGestorDePrueba(t, repo, empresaID, "La del archivo")
	aso := crearAsociacionDePrueba(t, repo, empresaID, "ASOPRUEBA")
	if _, err := repo.GuardarEncargadoDeAsociacion(ctx, empresaID, aso, encargada); err != nil {
		t.Fatalf("nombrar encargada: %v", err)
	}

	res := resolucionVacia()
	res.Asociaciones["ASOPRUEBA"] = aso
	res.Gestores = map[string]string{"La del archivo": otra}

	filas := []FilaContrato{
		{Numero: "V-1", Cliente: "Sin gestor en el archivo", Asociacion: "ASOPRUEBA",
			Cuota: decimal.RequireFromString("4000"), PrimerCobro: "2026-12-01"},
		{Numero: "V-2", Cliente: "Con gestor en el archivo", Asociacion: "ASOPRUEBA",
			GestorOrigen: "La del archivo",
			Cuota:        decimal.RequireFromString("4000"), PrimerCobro: "2026-12-01"},
		{Numero: "V-3", Cliente: "Sin asociación", Cuota: decimal.RequireFromString("4000"),
			PrimerCobro: "2026-12-01"},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, res); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}

	for _, c := range []struct{ numero, esperado, porque string }{
		{"V-1", encargada, "sin gestor en el archivo, queda con la encargada de su asociación"},
		{"V-2", otra, "el archivo nombra un gestor y el archivo manda"},
		{"V-3", "", "sin asociación no hay encargado que lo adopte"},
	} {
		if g := gestorDePorNumero(t, repo, empresaID, c.numero); g != c.esperado {
			t.Errorf("%s: %s — quedó con %q", c.numero, c.porque, g)
		}
	}
}

func gestorDePorNumero(t *testing.T, r *pgRepository, empresaID, numero string) string {
	t.Helper()
	var g string
	if err := r.pool.QueryRow(context.Background(),
		`SELECT COALESCE(gestor_id::text,'') FROM contrato_cxc WHERE empresa_id=$1::uuid AND numero=$2`,
		empresaID, numero).Scan(&g); err != nil {
		t.Fatalf("leer gestor de %s: %v", numero, err)
	}
	return g
}

// El conteo que la pantalla muestra en la fila ANTES de nombrar a nadie tiene que ser el mismo
// número que el encargado adopta después. Si no lo fuera, el aviso estaría mintiendo.
func TestLoQueDiceLaFilaEsLoQueElEncargadoAdopta(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)

	otro := crearGestorDePrueba(t, repo, empresaID, "Ya tiene dueño")
	encargado := crearGestorDePrueba(t, repo, empresaID, "Encargado")
	aso := crearAsociacionDePrueba(t, repo, empresaID, "ASOPRUEBA")

	contratoDeAsociacion(t, repo, empresaID, "F-1", aso, "")
	contratoDeAsociacion(t, repo, empresaID, "F-2", aso, "")
	contratoDeAsociacion(t, repo, empresaID, "F-3", aso, otro)

	var sinDuenio int
	err := repo.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE gestor_id IS NULL)::int
		  FROM contrato_cxc WHERE empresa_id = $1::uuid AND asociacion_id = $2::uuid`,
		empresaID, aso).Scan(&sinDuenio)
	if err != nil {
		t.Fatalf("contar sin dueño: %v", err)
	}

	adoptados, err := repo.GuardarEncargadoDeAsociacion(ctx, empresaID, aso, encargado)
	if err != nil {
		t.Fatalf("nombrar encargado: %v", err)
	}
	if adoptados != sinDuenio {
		t.Errorf("la fila anunciaba %d sin dueño y se adoptaron %d: el aviso mentiría",
			sinDuenio, adoptados)
	}
	if adoptados != 2 {
		t.Errorf("adoptados = %d, se esperaban 2", adoptados)
	}
}
