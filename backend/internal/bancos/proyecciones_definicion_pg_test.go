package bancos

// Proyecciones: UNA definición de ingreso, y la meta medida contra un mes que sirva (26-nov-2026).
//
// Dos defectos que el usuario encontró mirando la pantalla, y que ningún doble puede demostrar
// porque los dos vivían en el SQL:
//
//  1. El desglose por línea usaba «todo crédito que no sea traslado» mientras el cierre y la meta
//     usaban la naturaleza declarada del concepto. El servicio reparte el cierre y la meta con
//     `monto / real_acumulado`: con el numerador en una definición y el denominador en otra, las
//     participaciones no suman 1 y la tabla se pasa de su propio total. En Valle de Paz, julio 2026
//     sumaba ₡687,8 M contra un cierre de ₡109,8 M —6,3 veces— con «Traslado de Fondos» y
//     «Overnight» encabezando el desglose DE INGRESO.
//
//  2. La meta salía del mes anterior sin preguntar si ese mes estaba clasificado. Con julio al
//     31,9 %, agosto aparecía ₡225,7 M «por encima de la meta» pintado en verde: no era
//     crecimiento, era la distancia entre un mes medido y uno sin medir.
//
// LO QUE ESTAS PRUEBAS PROTEGEN ES QUE LA PANTALLA NO SE CONTRADIGA A SÍ MISMA. Una tabla que suma
// más que su total y una meta en verde sobre un mes a medias no se ven como errores: se ven como
// buenas noticias, y así fue como estuvieron ahí sin que nadie las notara.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

const (
	empProy    = "a1a1a1a1-b1b1-4c1c-9d1d-e1e1e1e1e1e1"
	bancoProy  = "a2a2a2a2-b2b2-4c2c-9d2d-e2e2e2e2e2e2"
	cuentaProy = "a3a3a3a3-b3b3-4c3c-9d3d-e3e3e3e3e3e3"
	impProy    = "a4a4a4a4-b4b4-4c4c-9d4d-e4e4e4e4e4e4"
	conIngProy = "a5a5a5a5-b5b5-4c5c-9d5d-e5e5e5e5e5e5"
	conNeuProy = "a6a6a6a6-b6b6-4c6c-9d6d-e6e6e6e6e6e6"
	claDataPro = "a7a7a7a7-b7b7-4c7c-9d7d-e7e7e7e7e7e7"
	claAsocPro = "a8a8a8a8-b8b8-4c8c-9d8d-e8e8e8e8e8e8"
	claTrasPro = "a9a9a9a9-b9b9-4c9c-9d9d-e9e9e9e9e9e9"
)

var tablasProyeccion = []string{
	"empresa", "banco", "cuenta_bancaria", "importacion", "movimiento_bancario",
	"concepto", "clasificacion",
}

// baseDeProyeccion arma un esquema temporal con el catálogo y el mes en curso ya sembrados.
// Julio —el mes del que sale la meta— lo siembra cada prueba, porque es justo lo que cambia.
func baseDeProyeccion(t *testing.T) (*Service, *pgRepository) {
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
	esquema := fmt.Sprintf("prueba_proy_%d", time.Now().UnixNano())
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
	for _, tabla := range tablasProyeccion {
		if _, err := admin.Exec(ctx,
			fmt.Sprintf(`CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)`, esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}
	// El search_path se fija EN EL POOL, no con `ALTER ROLE`: esa variante envenena a todo paquete
	// que corra en paralelo contra la misma base.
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

	repo := &pgRepository{pool: pool}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("sembrar: %v\n%s", err, sql)
		}
	}
	exec(`INSERT INTO empresa (id, nombre) VALUES ($1::uuid,'Valle de Paz')`, empProy)
	exec(`INSERT INTO banco (id, empresa_id, nombre) VALUES ($1::uuid,$2::uuid,'BCR')`, bancoProy, empProy)
	exec(`INSERT INTO cuenta_bancaria (id, empresa_id, banco_id, moneda, alias)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'CRC','BCR Religiosa')`, cuentaProy, empProy, bancoProy)
	exec(`INSERT INTO importacion (id, empresa_id, cuenta_bancaria_id, source_file_hash,
	        nombre_archivo, estado)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'hash-proy','bcr_agosto.xlsx','CONFIRMADA')`,
		impProy, empProy, cuentaProy)

	// El catálogo: un concepto de INGRESO con dos partidas y uno NEUTRO (los traslados internos
	// que la definición vieja contaba como ingreso).
	exec(`INSERT INTO concepto (id, empresa_id, nombre, naturaleza, naturaleza_declarada)
	      VALUES ($1::uuid,$2::uuid,'Ingresos','INGRESO',true)`, conIngProy, empProy)
	exec(`INSERT INTO concepto (id, empresa_id, nombre, naturaleza, naturaleza_declarada)
	      VALUES ($1::uuid,$2::uuid,'Traslado de Fondos','NEUTRO',true)`, conNeuProy, empProy)
	exec(`INSERT INTO clasificacion (id, empresa_id, concepto_id, nombre)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'Datafonos')`, claDataPro, empProy, conIngProy)
	exec(`INSERT INTO clasificacion (id, empresa_id, concepto_id, nombre)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'Asociaciones')`, claAsocPro, empProy, conIngProy)
	exec(`INSERT INTO clasificacion (id, empresa_id, concepto_id, nombre)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'Traslado de Fondos')`, claTrasPro, empProy, conNeuProy)

	// AGOSTO, el mes en curso. Todo el día 31 para que no quede mes por delante y el cierre
	// proyectado sea el real: la prueba es sobre las definiciones, no sobre el método de ritmo.
	sembrarCreditoProy(t, repo, "2026-08-31", "ing-1", 60000, conIngProy, claDataPro)
	sembrarCreditoProy(t, repo, "2026-08-31", "ing-2", 40000, conIngProy, claAsocPro)
	sembrarCreditoProy(t, repo, "2026-08-31", "tras-1", 500000, conNeuProy, claTrasPro)
	sembrarCreditoProy(t, repo, "2026-08-31", "sin-1", 250000, "", "")

	return NewService(repo, nil, zap.NewNop(), false), repo
}

// sembrarCredito mete un crédito. Con concepto vacío queda SIN CLASIFICAR, que es el estado que
// hace que la plata entre al banco y no cuente como ingreso.
func sembrarCreditoProy(t *testing.T, r *pgRepository, fecha, doc string, monto float64, conceptoID, clasifID string) {
	t.Helper()
	var con, cla any
	if conceptoID != "" {
		con, cla = conceptoID, clasifID
	}
	_, err := r.pool.Exec(context.Background(), `
		INSERT INTO movimiento_bancario
			(empresa_id, cuenta_bancaria_id, importacion_id, fecha, documento, descripcion,
			 debito, credito, monto_crc, incluido, natural_key, concepto_id, clasificacion_id)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::date,$5,$5,0,$6::numeric,$6::numeric,true,
		        $4 || '|' || $5, $7::uuid, $8::uuid)`,
		empProy, cuentaProy, impProy, fecha, doc, monto, con, cla)
	if err != nil {
		t.Fatalf("sembrar crédito %s: %v", doc, err)
	}
}

// sembrarJulio arma el mes del que sale la meta: `conPartida` movimientos clasificados de ₡50.000
// y `sinPartida` sin clasificar de ₡1.000.000. El ingreso de julio son solo los primeros.
func sembrarJulio(t *testing.T, r *pgRepository, conPartida, sinPartida int) {
	t.Helper()
	for i := 0; i < conPartida; i++ {
		sembrarCreditoProy(t, r, "2026-07-15", fmt.Sprintf("jul-ok-%d", i), 50000, conIngProy, claDataPro)
	}
	for i := 0; i < sinPartida; i++ {
		sembrarCreditoProy(t, r, "2026-07-15", fmt.Sprintf("jul-sin-%d", i), 1000000, "", "")
	}
}

func TestElDesgloseDeIngresoSumaExactamenteSuPropioTotal(t *testing.T) {
	svc, repo := baseDeProyeccion(t)
	sembrarJulio(t, repo, 2, 0) // julio entero clasificado: acá se mide el desglose, no la meta
	ctx := context.Background()

	res, err := svc.CalcularProyeccion(ctx, empProy, "2026-08", MetodoRitmo, decimal.NewFromInt(6))
	if err != nil {
		t.Fatalf("calcular: %v", err)
	}

	// El ingreso de agosto son ₡100.000. Con la definición vieja habría sido ₡850.000: el traslado
	// de ₡500.000 y los ₡250.000 sin clasificar son plata que entró, pero no son ingreso.
	if res.RealAcumulado != "100000" {
		t.Errorf("real acumulado = %s, quiere 100000 (el traslado y lo sin clasificar NO son ingreso)", res.RealAcumulado)
	}

	// LA PRUEBA DEL PRIMER DEFECTO: las líneas tienen que sumar el total, no pasarse de él.
	sumaReal, sumaMeta, sumaCierre := decimal.Zero, decimal.Zero, decimal.Zero
	for _, l := range res.PorLinea {
		sumaReal = sumaReal.Add(decimalDe(t, l.Real))
		sumaMeta = sumaMeta.Add(decimalDe(t, l.Meta))
		sumaCierre = sumaCierre.Add(decimalDe(t, l.Cierre))
	}
	if !sumaReal.Equal(decimalDe(t, res.RealAcumulado)) {
		t.Errorf("las líneas suman %s y el real es %s: la tabla no cuadra con su encabezado", sumaReal, res.RealAcumulado)
	}
	if !sumaCierre.Equal(decimalDe(t, res.CierreProyectado)) {
		t.Errorf("cierre por línea = %s, cierre del encabezado = %s", sumaCierre, res.CierreProyectado)
	}
	if !sumaMeta.Equal(decimalDe(t, res.MetaMonto)) {
		t.Errorf("meta por línea = %s, meta del encabezado = %s", sumaMeta, res.MetaMonto)
	}

	// Y el traslado NO puede aparecer como línea de ingreso, que era lo que encabezaba el desglose.
	for _, l := range res.PorLinea {
		if l.Nombre == "Traslado de Fondos › Traslado de Fondos" {
			t.Errorf("el traslado aparece como línea de INGRESO: %+v", l)
		}
		if l.Nombre == "(sin clasificar)" {
			t.Errorf("lo sin clasificar aparece como línea de ingreso con %s", l.Real)
		}
	}
	if len(res.PorLinea) != 2 {
		t.Errorf("líneas = %d, quiere 2 (Datafonos y Asociaciones)", len(res.PorLinea))
	}
}

func TestLoQueEntroYNoEsIngresoSeAvisaEnVezDeDesaparecer(t *testing.T) {
	svc, repo := baseDeProyeccion(t)
	sembrarJulio(t, repo, 2, 0)

	res, err := svc.CalcularProyeccion(context.Background(), empProy, "2026-08", MetodoRitmo, decimal.NewFromInt(6))
	if err != nil {
		t.Fatalf("calcular: %v", err)
	}

	// Sacar el traslado y lo sin clasificar de la tabla sin decir nada sería el otro error: un mes
	// sin clasificar se leería como un mes flojo. Los dos montos tienen que poder nombrarse.
	if res.NoContado.SinClasificarMonto != "250000.00" || res.NoContado.SinClasificarMovs != 1 {
		t.Errorf("sin clasificar = %s en %d movs, quiere 250000.00 en 1",
			res.NoContado.SinClasificarMonto, res.NoContado.SinClasificarMovs)
	}
	if res.NoContado.NoIngresoMonto != "500000.00" || res.NoContado.NoIngresoMovs != 1 {
		t.Errorf("no-ingreso = %s en %d movs, quiere 500000.00 en 1",
			res.NoContado.NoIngresoMonto, res.NoContado.NoIngresoMovs)
	}
}

func TestLaMetaAvisaCuandoElMesAnteriorEstaAMedioClasificar(t *testing.T) {
	svc, repo := baseDeProyeccion(t)
	// Julio: 2 de 10 movimientos con partida = 20 %, muy por debajo del 90 % que el módulo exige.
	sembrarJulio(t, repo, 2, 8)

	res, err := svc.CalcularProyeccion(context.Background(), empProy, "2026-08", MetodoRitmo, decimal.NewFromInt(6))
	if err != nil {
		t.Fatalf("calcular: %v", err)
	}

	// La cifra SE SIGUE MOSTRANDO: taparla dejaría la pantalla sin explicar nada. Lo que cambia es
	// que queda rotulada, y con eso la brecha deja de pintarse como un logro.
	if res.MetaMonto != "106000" {
		t.Errorf("meta = %s, quiere 106000 (₡100.000 de julio +6 %%)", res.MetaMonto)
	}
	if res.MesMeta != "2026-07" {
		t.Errorf("mes de la meta = %q, quiere 2026-07", res.MesMeta)
	}
	if res.MetaConfiable {
		t.Error("la meta sale de un mes 20 % clasificado y vino marcada como confiable")
	}
	if res.MetaPctClasificado != "20.0" {
		t.Errorf("pct clasificado = %q, quiere 20.0", res.MetaPctClasificado)
	}
	if res.MetaUmbral != "90" {
		t.Errorf("umbral = %q, quiere 90", res.MetaUmbral)
	}
}

// La falsificación: con el mismo código, un mes anterior bien clasificado NO puede disparar el
// aviso. Sin esto, marcar todo como no confiable pasaría las pruebas de arriba.
func TestLaMetaNoAvisaCuandoElMesAnteriorEstaClasificado(t *testing.T) {
	svc, repo := baseDeProyeccion(t)
	sembrarJulio(t, repo, 10, 0) // 100 % clasificado

	res, err := svc.CalcularProyeccion(context.Background(), empProy, "2026-08", MetodoRitmo, decimal.NewFromInt(6))
	if err != nil {
		t.Fatalf("calcular: %v", err)
	}
	if !res.MetaConfiable {
		t.Errorf("julio está 100 %% clasificado y la meta vino marcada: pct=%q", res.MetaPctClasificado)
	}
	// ₡500.000 de julio (10 × ₡50.000) +6 %.
	if res.MetaMonto != "530000" {
		t.Errorf("meta = %s, quiere 530000", res.MetaMonto)
	}
}

func decimalDe(t *testing.T, v string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(v)
	if err != nil {
		t.Fatalf("monto %q: %v", v, err)
	}
	return d
}
