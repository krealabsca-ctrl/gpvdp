package cxp

// A QUIÉN SE LE AVISA QUE HAY UN CORTE ESPERANDO (7-dic-2026).
//
// La lista sale del PERMISO `cxp.aprobar_lote`, no de una lista de correos: una lista aparte se
// desactualiza el día que alguien cambia de puesto, y entonces el aviso le sigue llegando a quien
// ya no decide, o deja de llegarle a quien sí.
//
// Va contra Postgres de verdad porque lo que se protege ES el SQL: cuatro filtros encadenados
// (empresa del rol, empresa del usuario, cuenta viva, correo presente) que ninguna prueba con un
// repositorio falso puede ejercitar.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var tablasAprobadores = []string{"empresa", "usuario", "rol", "permiso", "rol_permiso", "usuario_empresa_rol"}

const (
	empAp = "e1e1e1e1-f1f1-4a1a-8b1b-c1c1c1c1c1c1"
	// La OTRA empresa de la misma instalación: Valle de Paz tiene tres.
	empAp2 = "e2e2e2e2-f2f2-4a2a-8b2b-c2c2c2c2c2c2"
	rolGF  = "e3e3e3e3-f3f3-4a3a-8b3b-c3c3c3c3c3c3"
	rolAux = "e4e4e4e4-f4f4-4a4a-8b4b-c4c4c4c4c4c4"
	permAp = "e5e5e5e5-f5f5-4a5a-8b5b-c5c5c5c5c5c5"
	rolAdm = "e6e6e6e6-f6f6-4a6a-8b6b-c6c6c6c6c6c6"
)

func baseDeAprobadores(t *testing.T) *pgRepository {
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
	esquema := fmt.Sprintf("prueba_aprob_%d", time.Now().UnixNano())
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
	for _, tabla := range tablasAprobadores {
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
		`INSERT INTO empresa (id, nombre) VALUES ('` + empAp + `', 'Valle de Paz')`,
		`INSERT INTO empresa (id, nombre) VALUES ('` + empAp2 + `', 'Memorial Pets')`,
		`INSERT INTO rol (id, codigo, nombre) VALUES ('` + rolGF + `', 'GERENCIA_GENERAL', 'Gerencia General')`,
		`INSERT INTO rol (id, codigo, nombre) VALUES ('` + rolAux + `', 'AUXILIAR_FINANCIERO', 'Auxiliar Financiero')`,
		// ADMIN NO lleva fila en `rol_permiso` a propósito: así es en la base de verdad, porque
		// `rbac.SetPermisosDeRol` se niega a editarle la matriz. Su poder sale del bypass.
		`INSERT INTO rol (id, codigo, nombre) VALUES ('` + rolAdm + `', 'ADMIN', 'Administrador')`,
		`INSERT INTO permiso (id, codigo, modulo, nombre)
		 VALUES ('` + permAp + `', 'cxp.aprobar_lote', 'cxp', 'Aprobar el corte de pago')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("sembrar catálogo: %v", err)
		}
	}
	return &pgRepository{pool: pool}
}

// darPermiso le da `cxp.aprobar_lote` a un rol EN UNA EMPRESA. El permiso del rol es por empresa:
// el mismo rol base puede aprobar en Valle de Paz y no en Memorial Pets.
func darPermiso(t *testing.T, r *pgRepository, empresaID, rolID string) {
	t.Helper()
	if _, err := r.pool.Exec(context.Background(),
		`INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id) VALUES ($1::uuid, $2::uuid, $3::uuid)`,
		empresaID, rolID, permAp); err != nil {
		t.Fatalf("dar permiso: %v", err)
	}
}

// sembrarUsuario crea la cuenta y la mete en una empresa con un rol.
func sembrarAprobador(t *testing.T, r *pgRepository, id, nombre, email string, activo bool, empresaID, rolID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO usuario (id, nombre, email, password_hash, activo) VALUES ($1::uuid,$2,$3,'x',$4)`,
		id, nombre, email, activo); err != nil {
		t.Fatalf("sembrar usuario %s: %v", nombre, err)
	}
	if empresaID == "" {
		return
	}
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO usuario_empresa_rol (empresa_id, usuario_id, rol_id) VALUES ($1::uuid,$2::uuid,$3::uuid)`,
		empresaID, id, rolID); err != nil {
		t.Fatalf("asignar rol a %s: %v", nombre, err)
	}
}

func correosDe(t *testing.T, r *pgRepository, empresaID string) []string {
	t.Helper()
	us, err := r.QuienesApruebanCortes(context.Background(), empresaID)
	if err != nil {
		t.Fatalf("quiénes aprueban: %v", err)
	}
	out := make([]string, 0, len(us))
	for _, u := range us {
		out = append(out, u.Email)
	}
	return out
}

// EL CAMINO NORMAL, Y LOS CUATRO QUE NO DEBEN SALIR, EN UNA SOLA SIEMBRA: así se ve que los
// filtros conviven, que es justo lo que no se puede probar uno por uno.
func TestSoloSeLeAvisaAQuienPuedeAprobarEnEstaEmpresa(t *testing.T) {
	repo := baseDeAprobadores(t)
	darPermiso(t, repo, empAp, rolGF)
	darPermiso(t, repo, empAp2, rolGF) // el mismo rol también aprueba en la otra empresa

	// SÍ: rol con el permiso, cuenta viva, correo presente.
	sembrarAprobador(t, repo, "aa000001-0000-4000-8000-000000000001",
		"Ana Rojas", "ana@valledepazcr.com", true, empAp, rolGF)
	// NO: se fue de la empresa. Su fila en `usuario_empresa_rol` queda; la cuenta se desactiva.
	sembrarAprobador(t, repo, "aa000002-0000-4000-8000-000000000002",
		"Ex Gerente", "exgerente@valledepazcr.com", false, empAp, rolGF)
	// NO: cuenta viva y con el permiso, pero SIN CORREO. No hay a dónde mandarle nada, y un
	// destinatario en blanco hace fallar el envío.
	sembrarAprobador(t, repo, "aa000003-0000-4000-8000-000000000003",
		"Gerente Sin Correo", "   ", true, empAp, rolGF)
	// NO: está en esta empresa, pero su rol no aprueba cortes.
	sembrarAprobador(t, repo, "aa000004-0000-4000-8000-000000000004",
		"Auxiliar", "aux@valledepazcr.com", true, empAp, rolAux)
	// NO: aprueba cortes, pero los de la OTRA empresa.
	sembrarAprobador(t, repo, "aa000005-0000-4000-8000-000000000005",
		"Gerente de Memorial", "gerente@memorialpets.cr", true, empAp2, rolGF)

	got := correosDe(t, repo, empAp)
	if len(got) != 1 || got[0] != "ana@valledepazcr.com" {
		t.Fatalf("destinatarios = %v; se esperaba solo ana@valledepazcr.com", got)
	}
	// Y la otra empresa recibe los suyos, no los de acá: el aislamiento va en los dos sentidos.
	otros := correosDe(t, repo, empAp2)
	if len(otros) != 1 || otros[0] != "gerente@memorialpets.cr" {
		t.Fatalf("destinatarios de Memorial Pets = %v", otros)
	}
}

// EL PERMISO DEL ROL ES POR EMPRESA, y esto es lo que se rompería sin que se note: el rol
// GERENCIA_GENERAL es el MISMO registro para las tres empresas, y `rol_permiso` es quien dice en
// cuál aprueba. Si el join no amarrara `rp.empresa_id = uer.empresa_id`, a quien lo tiene en
// Memorial Pets le llegarían los cortes de Valle de Paz —con sus montos y sus proveedores—.
func TestElPermisoDeOtraEmpresaNoHaceAprobadorEnEsta(t *testing.T) {
	repo := baseDeAprobadores(t)
	darPermiso(t, repo, empAp2, rolGF) // el rol aprueba SOLO en Memorial Pets
	sembrarAprobador(t, repo, "bb000001-0000-4000-8000-000000000001",
		"Gerente con el rol", "gerente@valledepazcr.com", true, empAp, rolGF)

	if got := correosDe(t, repo, empAp); len(got) != 0 {
		t.Fatalf("le avisaría del corte de Valle de Paz a quien solo aprueba en Memorial Pets: %v", got)
	}
}

// SIN NADIE CON EL PERMISO LA LISTA VIENE VACÍA, NO NULA. Es el estado real de la base hoy: cero
// usuarios activos con `cxp.aprobar_lote`. El `range` sobre nil funciona, pero una lista vacía que
// viaja a JSON como `null` es el defecto que ya tumbó la pantalla del corte una vez.
func TestSinAprobadoresLaListaVieneVaciaYNoNula(t *testing.T) {
	repo := baseDeAprobadores(t)
	sembrarAprobador(t, repo, "cc000001-0000-4000-8000-000000000001",
		"Auxiliar", "aux@valledepazcr.com", true, empAp, rolAux)

	us, err := repo.QuienesApruebanCortes(context.Background(), empAp)
	if err != nil {
		t.Fatalf("quiénes aprueban: %v", err)
	}
	if us == nil {
		t.Fatal("la lista vino nula")
	}
	if len(us) != 0 {
		t.Fatalf("salieron %d aprobador(es): %+v", len(us), us)
	}
}

// ── EL ADMIN (8-dic-2026) ───────────────────────────────────────────────────────────────────

// AL ADMIN SE LE AVISA, AUNQUE NO TENGA FILA EN `rol_permiso`.
//
// `rbac.Tiene` le devuelve true a ADMIN por bypass, así que PUEDE aprobar. Y `SetPermisosDeRol`
// se niega a darle el permiso explícito (`ErrRolBaseProtegido`), así que no hay forma de que
// aparezca en `rol_permiso`. Si esta consulta lo dejara afuera, el admin aprobaría cortes de los
// que nunca se entera — que es exactamente lo que pasaba: cero destinatarios en toda la base.
func TestAlAdminSeLeAvisaPorSuBypass(t *testing.T) {
	repo := baseDeAprobadores(t)
	// Ojo: NADIE tiene el permiso por rol. Solo está el admin.
	sembrarAprobador(t, repo, "ad000001-0000-4000-8000-000000000001",
		"Administrador GPVDP", "finanzas@valledepazcr.com", true, empAp, rolAdm)

	got := correosDe(t, repo, empAp)
	if len(got) != 1 || got[0] != "finanzas@valledepazcr.com" {
		t.Fatalf("destinatarios = %v; el admin puede aprobar y no se enteraría", got)
	}
}

// PERO EL BYPASS NO SE SALTA LOS OTROS FILTROS: un admin dado de baja, o el admin de OTRA empresa,
// tampoco reciben. El OR agrega una forma de calificar, no una excepción a todo lo demás.
func TestElBypassDelAdminNoSeSaltaLosDemasFiltros(t *testing.T) {
	repo := baseDeAprobadores(t)
	// Admin de esta empresa, pero dado de baja.
	sembrarAprobador(t, repo, "ad000002-0000-4000-8000-000000000002",
		"Ex Admin", "exadmin@valledepazcr.com", false, empAp, rolAdm)
	// Admin vivo, pero de la otra empresa.
	sembrarAprobador(t, repo, "ad000003-0000-4000-8000-000000000003",
		"Admin de Memorial", "admin@memorialpets.cr", true, empAp2, rolAdm)

	if got := correosDe(t, repo, empAp); len(got) != 0 {
		t.Fatalf("destinatarios = %v; ninguno de los dos debía recibir el corte de Valle de Paz", got)
	}
}

// Y NO SE DUPLICA si además tuviera el permiso por rol: con el join viejo contra `rol_permiso`
// la misma persona podía salir dos veces y recibir dos correos del mismo corte.
func TestNadieRecibeDosVecesElMismoAviso(t *testing.T) {
	repo := baseDeAprobadores(t)
	darPermiso(t, repo, empAp, rolAdm) // caso imposible por pantalla, barato de cubrir acá
	sembrarAprobador(t, repo, "ad000004-0000-4000-8000-000000000004",
		"Administrador GPVDP", "finanzas@valledepazcr.com", true, empAp, rolAdm)

	if got := correosDe(t, repo, empAp); len(got) != 1 {
		t.Fatalf("destinatarios = %v; se esperaba uno solo", got)
	}
}

// EL NOMBRE VIAJA CON EL CORREO: el log de «no se le pudo avisar a X» y cualquier pantalla que
// liste a quién se le escribió necesitan decir quién es, no solo una dirección.
func TestElAprobadorTraeNombreYCorreo(t *testing.T) {
	repo := baseDeAprobadores(t)
	darPermiso(t, repo, empAp, rolGF)
	sembrarAprobador(t, repo, "dd000001-0000-4000-8000-000000000001",
		"Ana Rojas", "ana@valledepazcr.com", true, empAp, rolGF)

	us, err := repo.QuienesApruebanCortes(context.Background(), empAp)
	if err != nil {
		t.Fatalf("quiénes aprueban: %v", err)
	}
	if len(us) != 1 {
		t.Fatalf("salieron %d", len(us))
	}
	if us[0].Nombre != "Ana Rojas" || us[0].ID == "" {
		t.Errorf("aprobador incompleto: %+v", us[0])
	}
}
