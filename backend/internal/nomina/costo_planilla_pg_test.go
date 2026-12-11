package nomina

// Las consultas del estudio de costo, contra PostgreSQL de verdad (26-nov-2026).
//
// El servicio se prueba con un repositorio falso, y eso cubre la aritmética. Lo que un doble NO
// puede probar es el SQL, que es donde viven las tres decisiones que importan acá: que la
// corrida ANULADA no cuente, que el ADELANTO no sume dos veces el mismo salario, y que el
// recorrido del `detalle` en JSON encuentre los renglones de pensión por prefijo.
//
// Corre en un esquema temporal: nunca escribe en public.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Las dos únicas tablas que tocan estas consultas.
var tablasDelCosto = []string{"corrida_nomina", "corrida_linea"}

const (
	empCosto = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	empAjena = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	emp1     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func baseDelCosto(t *testing.T) *pgRepository {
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
	esquema := fmt.Sprintf("prueba_costo_%d", time.Now().UnixNano())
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
	for _, tabla := range tablasDelCosto {
		if _, err := admin.Exec(ctx,
			fmt.Sprintf(`CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)`, esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("dsn: %v", err)
	}
	// El pool ve SOLO el esquema temporal: si faltara una tabla, la consulta falla en vez de
	// leer la planilla de verdad sin que nadie se entere.
	cfg.ConnConfig.RuntimeParams["search_path"] = esquema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return &pgRepository{pool: pool}
}

// corrida siembra una corrida y devuelve su id.
func corridaDePrueba(t *testing.T, r *pgRepository, empresa string, anio, mes int, tipo, estado string) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(), `
		INSERT INTO corrida_nomina (empresa_id, anio, mes, tipo, estado, fecha_pago, parametros,
			total_bruto, total_ccss_obrero, total_renta, total_deducciones, total_adelanto,
			total_neto, total_patronal, total_provisiones)
		VALUES ($1::uuid, $2, $3, $4, $5, make_date($2,$3,28), '{}'::jsonb, 0,0,0,0,0,0,0,0)
		RETURNING id::text`, empresa, anio, mes, tipo, estado).Scan(&id)
	if err != nil {
		t.Fatalf("sembrar corrida %d-%02d %s: %v", anio, mes, tipo, err)
	}
	return id
}

// colilla siembra una línea con su detalle (los renglones que el estudio recorre).
//
// `tratamiento` es de la LÍNEA (QUINCENA_1 | QUINCENA_2 | ADELANTO | MENSUAL) y no el tipo de la
// corrida: son dos vocabularios distintos y el CHECK de la tabla los separa.
func colillaDePrueba(t *testing.T, r *pgRepository, empresa, corridaID, empleadoID, nombre, depto,
	tratamiento, bruto, patronal string, detalle string) {
	t.Helper()
	_, err := r.pool.Exec(context.Background(), `
		INSERT INTO corrida_linea (empresa_id, corrida_id, empleado_id, nombre, identificacion, iban,
			departamento, puesto, salario_base, hijos, conyuge, bruto, base_ccss, base_renta,
			ccss_obrero, renta, deducciones, adelanto, neto, patronal,
			prov_aguinaldo, prov_vacaciones, prov_cesantia, detalle, tratamiento)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, '1-111', 'CR01', $5, 'Analista', 500000, 0, false,
			$6, $6, $6, 0, 0, 0, 0, $6, $7, 100, 50, 25, $8::jsonb, $9)`,
		empresa, corridaID, empleadoID, nombre, depto, bruto, patronal, detalle, tratamiento)
	if err != nil {
		t.Fatalf("sembrar colilla de %s: %v", nombre, err)
	}
}

const detalleConPension = `[
	{"tipo":"CCSS","nombre":"CCSS · IVM (Invalidez, Vejez y Muerte) (4.33%)","monto":"43.30"},
	{"tipo":"PATRONAL","nombre":"CCSS · IVM (5.58%)","monto":"55.80"},
	{"tipo":"PATRONAL","nombre":"Pensión Complementaria · ROP/OPC (2.00%)","monto":"20.00"},
	{"tipo":"PATRONAL","nombre":"Fondo de Capitalización Laboral · FCL (1.50%)","monto":"15.00"},
	{"tipo":"PATRONAL","nombre":"CCSS · SEM (Salud) (9.25%)","monto":"92.50"},
	{"tipo":"INGRESO","nombre":"Salario ordinario","monto":"1000.00"}
]`

var prefPensionPrueba = []string{
	"CCSS · IVM (Invalidez, Vejez y Muerte) (%",
	"CCSS · IVM (%",
	"Pensión Complementaria · ROP/OPC (%",
}

var prefFCLPrueba = []string{"Fondo de Capitalización Laboral · FCL (%"}

// LA CORRIDA ANULADA NO COSTÓ NADA. Sumarla inventaría planilla que nunca salió del banco, y es
// el error más fácil de cometer: la fila sigue ahí con todos sus montos.
//
// Y EL ADELANTO NO SE SUMA DOS VECES: en jornada mensual es un pago a cuenta del mismo salario
// que la liquidación ya devenga íntegro.
func TestElCostoIgnoraLaAnuladaYNoDuplicaElAdelanto(t *testing.T) {
	repo := baseDelCosto(t)
	ctx := context.Background()

	viva := corridaDePrueba(t, repo, empCosto, 2026, 3, "LIQUIDACION", "PAGADA")
	adel := corridaDePrueba(t, repo, empCosto, 2026, 3, "ADELANTO", "PAGADA")
	anulada := corridaDePrueba(t, repo, empCosto, 2026, 4, "LIQUIDACION", "ANULADA")

	colillaDePrueba(t, repo, empCosto, viva, emp1, "María", "Finanzas", "MENSUAL", "1000", "300", detalleConPension)
	colillaDePrueba(t, repo, empCosto, adel, emp1, "María", "Finanzas", "ADELANTO", "500", "0", `[]`)
	colillaDePrueba(t, repo, empCosto, anulada, emp1, "María", "Finanzas", "MENSUAL", "9999", "9999", detalleConPension)

	filas, err := repo.CostoPorPersona(ctx, empCosto, "2026-01-01", "2026-12-01", prefPensionPrueba, prefFCLPrueba)
	if err != nil {
		t.Fatalf("costo por persona: %v", err)
	}
	if len(filas) != 1 {
		t.Fatalf("salieron %d personas, se esperaba 1: %+v", len(filas), filas)
	}
	f := filas[0]
	if f.Bruto != "1000.00" {
		t.Errorf("bruto = %s, quiere 1000.00 (sin el adelanto y sin la corrida anulada)", f.Bruto)
	}
	if f.Patronal != "300.00" {
		t.Errorf("patronal = %s, quiere 300.00 (la anulada aportaría 9999)", f.Patronal)
	}
	// 43,30 (IVM obrero) + 55,80 (IVM patronal) + 20,00 (ROP) = 119,10. El FCL va aparte: no
	// es pensión, es cesantía adelantada.
	if f.AportePension != "119.10" {
		t.Errorf("aporte a pensión = %s, quiere 119.10 (IVM obrero + IVM patronal + ROP)", f.AportePension)
	}
	if f.AporteFCL != "15.00" {
		t.Errorf("FCL = %s, quiere 15.00", f.AporteFCL)
	}

	// Y el mes de la anulada NO cuenta como mes con planilla: si contara, todo promedio se
	// repartiría entre un mes de más y la planilla se vería más barata.
	meses, err := repo.MesesConCorrida(ctx, empCosto, "2026-01-01", "2026-12-01")
	if err != nil {
		t.Fatalf("meses con corrida: %v", err)
	}
	if meses != 1 {
		t.Errorf("meses con corrida = %d, quiere 1 (marzo; abril está anulado)", meses)
	}
}

// NINGUNA CIFRA DE OTRA EMPRESA. Es la regla del sistema entero y acá se comprueba sobre la
// consulta, no sobre el handler: un filtro que se cae en el SQL no lo salva el middleware.
func TestElCostoNoVeLaPlanillaDeOtraEmpresa(t *testing.T) {
	repo := baseDelCosto(t)
	ctx := context.Background()

	mia := corridaDePrueba(t, repo, empCosto, 2026, 5, "LIQUIDACION", "PAGADA")
	ajena := corridaDePrueba(t, repo, empAjena, 2026, 5, "LIQUIDACION", "PAGADA")
	colillaDePrueba(t, repo, empCosto, mia, emp1, "María", "Finanzas", "MENSUAL", "1000", "300", detalleConPension)
	colillaDePrueba(t, repo, empAjena, ajena, emp1, "Ajeno", "Ajeno", "MENSUAL", "7777", "7777", detalleConPension)

	filas, err := repo.CostoPorPersona(ctx, empCosto, "2026-01-01", "2026-12-01", prefPensionPrueba, prefFCLPrueba)
	if err != nil {
		t.Fatalf("costo por persona: %v", err)
	}
	for _, f := range filas {
		if f.Nombre == "Ajeno" || f.Bruto == "7777.00" {
			t.Fatalf("SE FILTRÓ LA PLANILLA DE OTRA EMPRESA: %+v", f)
		}
	}
	cargas, err := repo.CargasDelRango(ctx, empCosto, "2026-01-01", "2026-12-01")
	if err != nil {
		t.Fatalf("cargas del rango: %v", err)
	}
	for _, c := range cargas {
		if c.Monto == "7777.00" {
			t.Fatalf("SE FILTRÓ UNA CARGA DE OTRA EMPRESA: %+v", c)
		}
	}
}

// LAS CARGAS SE ABREN POR LADO. Quien lee la pantalla tiene que poder distinguir lo que paga la
// empresa de lo que se le descuenta a la persona: sumarlas en un solo total diría que la
// planilla cuesta más de lo que cuesta.
func TestLasCargasSeSeparanEntrePatronalYObrero(t *testing.T) {
	repo := baseDelCosto(t)
	ctx := context.Background()

	c := corridaDePrueba(t, repo, empCosto, 2026, 6, "LIQUIDACION", "PAGADA")
	colillaDePrueba(t, repo, empCosto, c, emp1, "María", "Finanzas", "MENSUAL", "1000", "300", detalleConPension)

	cargas, err := repo.CargasDelRango(ctx, empCosto, "2026-01-01", "2026-12-01")
	if err != nil {
		t.Fatalf("cargas del rango: %v", err)
	}
	porNombre := map[string]CargaFila{}
	for _, c := range cargas {
		porNombre[c.Nombre] = c
	}
	// El renglón obrero (tipo CCSS en el detalle) sale como OBRERO.
	obrero, ok := porNombre["CCSS · IVM (Invalidez, Vejez y Muerte) (4.33%)"]
	if !ok {
		t.Fatalf("falta el renglón obrero de IVM; salieron: %+v", cargas)
	}
	if obrero.Lado != "OBRERO" {
		t.Errorf("IVM obrero quedó del lado %q, quiere OBRERO", obrero.Lado)
	}
	patronal, ok := porNombre["CCSS · SEM (Salud) (9.25%)"]
	if !ok {
		t.Fatalf("falta el renglón patronal de SEM; salieron: %+v", cargas)
	}
	if patronal.Lado != "PATRONAL" {
		t.Errorf("SEM patronal quedó del lado %q, quiere PATRONAL", patronal.Lado)
	}
	// Y el renglón de INGRESO no es una carga: si entrara, el salario se contaría como carga.
	if _, hay := porNombre["Salario ordinario"]; hay {
		t.Error("el salario entró como carga social")
	}
}
