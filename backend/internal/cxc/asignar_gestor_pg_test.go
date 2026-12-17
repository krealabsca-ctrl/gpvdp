package cxc

// El reparto de la cartera entre gestores (mig 0132).
//
// Va contra Postgres porque lo que se prueba es SQL: el CASE del ON CONFLICT que decide si el
// archivo puede pisar una asignación, y el filtro del UPDATE en lote. Un doble no tiene ninguna
// de las dos cosas y daría verde siempre.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// baseDeGestores copia las tres tablas que hacen falta: los contratos, el catálogo de gestores
// y los cargos —estos últimos porque el filtro «solo vencido» sale de ellos—.
func baseDeGestores(t *testing.T) (*pgRepository, string) {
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
	esquema := fmt.Sprintf("prueba_gestor_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+esquema); err != nil {
		admin.Close()
		t.Fatalf("crear esquema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+esquema+" CASCADE")
		admin.Close()
	})
	for _, tabla := range []string{"contrato_cxc", "cxc_gestor", "cargo_cxc", "cobro_cxc", "usuario", "gestion_cxc", "promesa_pago_cxc", "cxc_asociacion", "cxc_resultado_gestion", "cxc_cambio_contacto"} {
		if _, err := admin.Exec(ctx, fmt.Sprintf(
			"CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)", esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}
	// `LIKE ... INCLUDING ALL` copia columnas, índices y CHECKs, pero NO los DISPARADORES (igual
	// que no copia las claves foráneas). Sin esto, el registro de cambios de contacto quedaría
	// mudo en las pruebas y las que esperan «no contó» pasarían por la razón equivocada: no
	// porque la regla funcione, sino porque nada se registra nunca.
	if _, err := admin.Exec(ctx, fmt.Sprintf(`
		CREATE TRIGGER trg_cxc_cambio_contacto
		    AFTER UPDATE ON %s.contrato_cxc
		    FOR EACH ROW
		    WHEN (OLD.telefonos IS DISTINCT FROM NEW.telefonos
		       OR OLD.correos   IS DISTINCT FROM NEW.correos)
		    EXECUTE FUNCTION cxc_registrar_cambio_contacto()`, esquema)); err != nil {
		t.Fatalf("disparador de cambios de contacto: %v", err)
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
	var empresaID string
	if err := pool.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&empresaID); err != nil {
		t.Fatalf("empresa: %v", err)
	}
	return &pgRepository{pool: pool}, empresaID
}

func gestorDePrueba(t *testing.T, r *pgRepository, empresaID, nombre string) string {
	t.Helper()
	g, err := r.GuardarGestor(context.Background(), empresaID, "", nombre, "", true)
	if err != nil {
		t.Fatalf("crear gestor %s: %v", nombre, err)
	}
	return g.ID
}

func gestorDelContrato(t *testing.T, r *pgRepository, empresaID, numero string) (string, string) {
	t.Helper()
	var id, origen string
	if err := r.pool.QueryRow(context.Background(),
		`SELECT COALESCE(gestor_id::text,''), gestor_origen FROM contrato_cxc
		  WHERE empresa_id = $1::uuid AND numero = $2`, empresaID, numero).Scan(&id, &origen); err != nil {
		t.Fatalf("leer %s: %v", numero, err)
	}
	return id, origen
}

// LO QUE ASIGNÓ UNA PERSONA, EL ARCHIVO NO LO PISA.
//
// Es la decisión de la Jefatura: «se reasigna solo si está mal segmentado y lo hace el
// supervisor». Si la importación de la semana siguiente devolviera el contrato al gestor del
// sistema viejo, el trabajo del supervisor se desharía solo y en silencio.
func TestElArchivoNoPisaLoQueAsignoUnaPersona(t *testing.T) {
	repo, empresaID := baseDeGestores(t)
	ctx := context.Background()
	delArchivo := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")
	elDelSupervisor := gestorDePrueba(t, repo, empresaID, "Marvin Rojas")
	supervisor := "11111111-1111-1111-1111-111111111111"

	// Primera carga: el archivo trae a Tatiana.
	fila := FilaContrato{Numero: "CO700001", Cliente: "CLIENTE", Cuota: decimal.RequireFromString("5000"),
		GestorOrigen: "Tatiana Yescas"}
	res := resolucionVacia()
	res.Gestores = map[string]string{"Tatiana Yescas": delArchivo}
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{fila}, res); err != nil {
		t.Fatalf("primera carga: %v", err)
	}
	if id, _ := gestorDelContrato(t, repo, empresaID, "CO700001"); id != delArchivo {
		t.Fatalf("el archivo tenía que asignar a Tatiana y el contrato quedó con %q", id)
	}

	// El supervisor lo reasigna.
	n, err := repo.AsignarGestorAContratos(ctx, empresaID, []string{"CO700001"}, elDelSupervisor, supervisor)
	if err != nil || n != 1 {
		t.Fatalf("reasignar: n=%d err=%v", n, err)
	}

	// Llega otro archivo que insiste con Tatiana.
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{fila}, res); err != nil {
		t.Fatalf("segunda carga: %v", err)
	}
	id, origen := gestorDelContrato(t, repo, empresaID, "CO700001")
	if id != elDelSupervisor {
		t.Error("la importación deshizo la reasignación del supervisor: su trabajo se borra solo")
	}
	// Pero el dato del archivo SÍ se actualiza: es lo que deja ver que el origen dice otra cosa.
	if origen != "Tatiana Yescas" {
		t.Errorf("gestor_origen = %q: se perdió lo que dice el sistema viejo y ya no se puede comparar", origen)
	}
}

// Y AL REVÉS: si nadie lo tocó a mano, el archivo manda y el gestor cambia cuando cambia allá.
func TestSinAsignacionManualElArchivoManda(t *testing.T) {
	repo, empresaID := baseDeGestores(t)
	ctx := context.Background()
	uno := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")
	otro := gestorDePrueba(t, repo, empresaID, "Marvin Rojas")

	fila := FilaContrato{Numero: "CO700002", Cliente: "CLIENTE", Cuota: decimal.RequireFromString("5000"),
		GestorOrigen: "Tatiana Yescas"}
	res := resolucionVacia()
	res.Gestores = map[string]string{"Tatiana Yescas": uno, "Marvin Rojas": otro}
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{fila}, res); err != nil {
		t.Fatalf("primera carga: %v", err)
	}
	fila.GestorOrigen = "Marvin Rojas"
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{fila}, res); err != nil {
		t.Fatalf("segunda carga: %v", err)
	}
	if id, _ := gestorDelContrato(t, repo, empresaID, "CO700002"); id != otro {
		t.Error("el archivo cambió de gestor y el contrato no lo siguió: conservar no es congelar")
	}
}

// DESASIGNAR TAMBIÉN SUELTA EL CANDADO. Si quitar el gestor dejara la marca de «lo asignó una
// persona», el contrato quedaría sin dueño Y bloqueado contra el archivo: el peor de los dos
// mundos, porque no lo arregla ni el supervisor ni la carga.
func TestDesasignarSueltaElCandadoContraElArchivo(t *testing.T) {
	repo, empresaID := baseDeGestores(t)
	ctx := context.Background()
	delArchivo := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")
	supervisor := "11111111-1111-1111-1111-111111111111"

	fila := FilaContrato{Numero: "CO700003", Cliente: "CLIENTE", Cuota: decimal.RequireFromString("5000"),
		GestorOrigen: "Tatiana Yescas"}
	res := resolucionVacia()
	res.Gestores = map[string]string{"Tatiana Yescas": delArchivo}
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{fila}, res); err != nil {
		t.Fatalf("primera carga: %v", err)
	}
	// El supervisor se lo quita a todos (lo deja sin dueño a propósito).
	if _, err := repo.AsignarGestorAContratos(ctx, empresaID, []string{"CO700003"}, "", supervisor); err != nil {
		t.Fatalf("desasignar: %v", err)
	}
	if id, _ := gestorDelContrato(t, repo, empresaID, "CO700003"); id != "" {
		t.Fatalf("no quedó sin gestor: %q", id)
	}
	// La siguiente carga tiene que poder volver a asignarlo.
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{fila}, res); err != nil {
		t.Fatalf("tercera carga: %v", err)
	}
	if id, _ := gestorDelContrato(t, repo, empresaID, "CO700003"); id != delArchivo {
		t.Error("el contrato quedó sin dueño y además bloqueado: ni el archivo ni nadie lo puede asignar")
	}
}

// EL LOTE RESPETA EL FILTRO QUE EL SUPERVISOR VE EN PANTALLA.
//
// «Solo vencido» no sale de la tabla de contratos sino de los cargos, y por eso vive aparte del
// resto de las condiciones. Si el UPDATE en lote se olvidara de esa parte, asignar «los vencidos»
// le cambiaría el dueño a la cartera ENTERA y nadie lo notaría hasta verla toda a nombre de una
// sola persona.
func TestAsignarPorFiltroRespetaSoloVencido(t *testing.T) {
	repo, empresaID := baseDeGestores(t)
	ctx := context.Background()
	gestor := gestorDePrueba(t, repo, empresaID, "Marvin Rojas")
	supervisor := "11111111-1111-1111-1111-111111111111"

	filas := []FilaContrato{
		{Numero: "CO700010", Cliente: "CON MORA", Cuota: decimal.RequireFromString("5000")},
		{Numero: "CO700011", Cliente: "AL DIA", Cuota: decimal.RequireFromString("5000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("cargar: %v", err)
	}
	// Un cargo VENCIDO para el primero y uno que todavía no vence para el segundo.
	for _, c := range []struct{ numero, vence string }{
		{"CO700010", "2020-01-01"},
		{"CO700011", "2099-01-01"},
	} {
		if _, err := repo.pool.Exec(ctx, `
			INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado)
			SELECT $1::uuid, id, '2020-01', $2::date, 5000, 0, 'ABIERTO'
			  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = $3`,
			empresaID, c.vence, c.numero); err != nil {
			t.Fatalf("cargo de %s: %v", c.numero, err)
		}
	}

	n, err := repo.AsignarGestorPorFiltro(ctx, empresaID, FiltrosContratos{SoloVencido: true}, gestor, supervisor)
	if err != nil {
		t.Fatalf("asignar por filtro: %v", err)
	}
	if n != 1 {
		t.Errorf("asignó %d contratos y el filtro mostraba 1: el filtro de la pantalla se ignoró", n)
	}
	if id, _ := gestorDelContrato(t, repo, empresaID, "CO700011"); id != "" {
		t.Error("el contrato al día quedó asignado: no estaba en el filtro que el supervisor vio")
	}
}
