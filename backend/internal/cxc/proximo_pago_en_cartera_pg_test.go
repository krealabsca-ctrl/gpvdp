package cxc

// La fecha de próximo pago tiene que VIAJAR hasta la pantalla de cartera (22-dic-2026).
//
// LO QUE PASÓ. Revisando Coopeprofa, el contrato CO17616 mostraba un saldo de ₡85.000 y el
// archivo del origen decía ₡96.000. La fila de la cartera solo enseñaba «primer cobro
// 30/07/2025», una fecha que no se mueve nunca, mientras que el número del que sale el saldo
// es OTRO: la fecha de próximo pago (30/08/2025), que el origen corre conforme el cliente
// paga y que el generador usa como piso. Sin verla en la fila, el saldo no se puede explicar
// ni contrastar contra el archivo.
//
// POR QUÉ CONTRA POSTGRES DE VERDAD. Lo que se rompió no es una regla: es que la columna no
// estaba en el SELECT ni en el scan. Un doble devuelve lo que el doble quiera; solo la
// consulta real prueba que la columna llega.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// Todo lo que la consulta de cartera toca: si falta una tabla, la consulta no corre.
var tablasCartera = []string{
	"contrato_cxc", "cargo_cxc", "cobro_cxc", "cobro_aplicacion",
	"nota_credito_cxc", "nota_credito_aplicacion",
	"cxc_sede", "cxc_modalidad", "cxc_forma_pago", "cxc_asociacion", "cxc_gestor",
	// El filtro de tramo lee los rangos del catálogo de la empresa, así que la tabla tiene que
	// estar en el esquema de prueba: sin ella el filtro no tendría contra qué comparar.
	"cxc_tramo",
	// El catálogo de vendedores y sus equipos: desde la mig 0150 el reporte los lee para decir
	// contra qué meta se juzga a cada quien.
	"cxc_vendedor", "cxc_categoria_vendedor",
	// El arrastre lee de acá el porcentaje y las cuotas de la empresa (mig 0151).
	"cxc_parametro",
	// El motor de medición configurable (mig 0154): el reporte lee de acá qué se le exige a
	// cada quien, así que sin estas dos no hay juicio que probar.
	"cxc_indicador_vendedor", "cxc_meta_vendedor",
}

func baseDeCartera(t *testing.T) (*pgRepository, string) {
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
	esquema := fmt.Sprintf("prueba_cartera_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+esquema); err != nil {
		admin.Close()
		t.Fatalf("crear esquema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+esquema+" CASCADE")
		admin.Close()
	})
	for _, tabla := range tablasCartera {
		if _, err := admin.Exec(ctx, fmt.Sprintf(
			"CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)", esquema, tabla, tabla)); err != nil {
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

	var empresaID string
	if err := pool.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&empresaID); err != nil {
		t.Fatalf("empresa: %v", err)
	}
	return &pgRepository{pool: pool}, empresaID
}

func TestLaCarteraTraeLaFechaDeProximoPago(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	// CO17616 es el caso real que destapó esto: primer cobro en julio, próximo pago en agosto.
	// El de al lado no trae piso, que es el otro estado que la pantalla tiene que poder decir.
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{
			Numero: "CO17616", Cliente: "Cliente con piso",
			Cuota:       decimal.RequireFromString("5000"),
			PrimerCobro: "2025-07-30", ProximoPago: "2025-08-30",
		},
		{
			Numero: "CO00002", Cliente: "Cliente sin piso",
			Cuota:       decimal.RequireFromString("5000"),
			PrimerCobro: "2025-07-30",
		},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}

	lista, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{PageSize: 50})
	if err != nil {
		t.Fatalf("listar cartera: %v", err)
	}
	porNumero := map[string]Contrato{}
	for _, c := range lista.Items {
		porNumero[c.Numero] = c
	}

	conPiso, ok := porNumero["CO17616"]
	if !ok {
		t.Fatalf("CO17616 no salió en la cartera")
	}
	if conPiso.ProximoPago != "2025-08-30" {
		t.Errorf("próximo pago = %q, quería 2025-08-30: sin esta fecha el saldo de la fila no se puede explicar", conPiso.ProximoPago)
	}
	if conPiso.PrimerCobro != "2025-07-30" {
		t.Errorf("primer cobro = %q, quería 2025-07-30: la fecha nueva no puede pisar la que ya estaba", conPiso.PrimerCobro)
	}

	sinPiso, ok := porNumero["CO00002"]
	if !ok {
		t.Fatalf("CO00002 no salió en la cartera")
	}
	if sinPiso.ProximoPago != "" {
		t.Errorf("próximo pago = %q, quería vacío: un contrato sin piso tiene que poder decirse como tal", sinPiso.ProximoPago)
	}
}

// EL FILTRO «NO CUADRAN CON EL ORIGEN» (Jefatura de Cobros, 22-dic-2026).
//
// La fila ya enseña los dos saldos, pero con 14.404 contratos en Coopeprofa encontrar los que
// difieren a ojo no es trabajo de nadie. El filtro los aísla.
//
// LO QUE ESTA PRUEBA CUIDA de verdad: que el contrato SIN saldo del origen no se cuele en la
// lista. Sin el otro número no hay nada que comparar, y meterlo ahí sería acusarlo de no cuadrar
// con algo que nadie dijo.
func TestElFiltroDejaSoloLosQueNoCuadranConElOrigen(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	dec := func(s string) *decimal.Decimal { d := decimal.RequireFromString(s); return &d }
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "DIFIERE", Cliente: "No cuadra", Cuota: decimal.RequireFromString("5000"),
			PrimerCobro: "2025-07-30", ProximoPago: "2025-08-30", SaldoOrigen: dec("96000")},
		{Numero: "CUADRA", Cliente: "Cuadra exacto", Cuota: decimal.RequireFromString("5000"),
			PrimerCobro: "2025-07-30", ProximoPago: "2025-08-30", SaldoOrigen: dec("10000")},
		{Numero: "SINORIGEN", Cliente: "Sin saldo del origen", Cuota: decimal.RequireFromString("5000"),
			PrimerCobro: "2025-07-30", ProximoPago: "2025-08-30"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}

	// Dos cuotas abiertas de ₡5.000 a cada uno: saldo calculado ₡10.000 para los tres. Así el
	// único que difiere es aquel cuyo archivo dice ₡96.000, y la diferencia no depende de
	// cuántos cargos genere el motor hoy.
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado, origen)
		SELECT $1::uuid, c.id, g.periodo, g.vence, 5000, 0, 'ABIERTO', 'GENERADO'
		FROM contrato_cxc c
		CROSS JOIN (VALUES ('2025-08', DATE '2025-08-30'), ('2025-09', DATE '2025-09-30')) AS g(periodo, vence)
		WHERE c.empresa_id = $1::uuid`, empresaID); err != nil {
		t.Fatalf("sembrar cargos: %v", err)
	}

	lista, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{PageSize: 50, NoCuadraConOrigen: true})
	if err != nil {
		t.Fatalf("listar con el filtro: %v", err)
	}
	var salieron []string
	for _, c := range lista.Items {
		salieron = append(salieron, c.Numero)
	}
	if len(salieron) != 1 || salieron[0] != "DIFIERE" {
		t.Errorf("el filtro devolvió %v, quería solo [DIFIERE]", salieron)
	}

	// Y sin el filtro siguen estando los tres: el filtro no esconde cartera.
	todos, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{PageSize: 50})
	if err != nil {
		t.Fatalf("listar sin el filtro: %v", err)
	}
	if len(todos.Items) != 3 {
		t.Errorf("sin el filtro salieron %d contratos, quería 3", len(todos.Items))
	}
}

// EL ENCABEZADO MIDE LO FILTRADO (22-dic-2026).
//
// Las tarjetas de arriba dicen «en el filtro» y «% de la selección», pero el resumen se calculaba
// ANTES de aplicar los filtros que miran el saldo derivado. Con «No cuadran con el origen»
// marcado, arriba se leía 14.404 contratos y ₡403,7 M mientras la lista traía 8.793.
//
// Dos números que se contradicen en la misma pantalla, y la etiqueta jurando que el de arriba
// era el del filtro. El de la lista era el bueno.
func TestElEncabezadoMideLoFiltrado(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	dec := func(s string) *decimal.Decimal { d := decimal.RequireFromString(s); return &d }
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "DIFIERE", Cliente: "No cuadra", Cuota: decimal.RequireFromString("5000"),
			PrimerCobro: "2025-07-30", ProximoPago: "2025-08-30", SaldoOrigen: dec("96000")},
		{Numero: "CUADRA", Cliente: "Cuadra exacto", Cuota: decimal.RequireFromString("5000"),
			PrimerCobro: "2025-07-30", ProximoPago: "2025-08-30", SaldoOrigen: dec("10000")},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado, origen)
		SELECT $1::uuid, c.id, g.periodo, g.vence, 5000, 0, 'ABIERTO', 'GENERADO'
		FROM contrato_cxc c
		CROSS JOIN (VALUES ('2025-08', DATE '2025-08-30'), ('2025-09', DATE '2025-09-30')) AS g(periodo, vence)
		WHERE c.empresa_id = $1::uuid`, empresaID); err != nil {
		t.Fatalf("sembrar cargos: %v", err)
	}

	lista, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{PageSize: 50, NoCuadraConOrigen: true})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	// Lo que dice el encabezado tiene que ser lo mismo que trae la lista.
	if lista.Resumen.Contratos != len(lista.Items) {
		t.Errorf("el encabezado dice %d contratos y la lista trae %d: la etiqueta promete «en el filtro»",
			lista.Resumen.Contratos, len(lista.Items))
	}
	if lista.Resumen.Contratos != 1 {
		t.Errorf("el encabezado dice %d, quería 1: solo DIFIERE pasa el filtro", lista.Resumen.Contratos)
	}
	// Un solo contrato con dos cuotas de ₡5.000: el saldo del encabezado es el suyo, no el de los dos.
	if lista.Resumen.Saldo != "10000" {
		t.Errorf("saldo del encabezado = %q, quería 10000: está sumando lo que el filtro dejó fuera", lista.Resumen.Saldo)
	}
}

// sembrarTramos deja los tramos mínimos para probar el filtro: uno temprano y uno crítico.
// Los rangos son los del seed real, no inventados, para que la prueba falle si alguien los
// cambia sin pensarlo.
func sembrarTramos(t *testing.T, repo *pgRepository, empresaID string) {
	t.Helper()
	for _, x := range []struct {
		codigo, etiqueta string
		min, max, orden  int
	}{
		{"AL_DIA", "Al día", 0, 0, 2},
		{"TEMPRANO", "Temprano 16-30", 16, 30, 4},
		{"LEGAL", "Legal +180", 181, 999999, 8},
	} {
		if _, err := repo.pool.Exec(context.Background(), `
			INSERT INTO cxc_tramo (empresa_id, codigo, etiqueta, dias_min, dias_max, orden, prob_recuperacion)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, 0.5)`,
			empresaID, x.codigo, x.etiqueta, x.min, x.max, x.orden); err != nil {
			t.Fatalf("sembrar tramo %s: %v", x.codigo, err)
		}
	}
}

// EL FILTRO POR TIPO DE SERVICIO (Jefatura de Cobros, 22-dic-2026).
//
// «Para asignarlos bien desde acá hacen falta filtros como tipo de servicios». En Coopeprofa
// son tres valores sobre 14.404 contratos, y sin el filtro repartir por línea de producto
// obligaba a mirar contrato por contrato.
func TestElFiltroPorTipoDeServicio(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "CO900001", Cliente: "Plan", Cuota: decimal.RequireFromString("5000"), TipoServicio: "PLANES COOPEPROFA"},
		{Numero: "CO900002", Cliente: "Escapadita", Cuota: decimal.RequireFromString("5000"), TipoServicio: "ESCAPADITAS"},
		{Numero: "CO900003", Cliente: "Sin tipo", Cuota: decimal.RequireFromString("5000")},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}

	lista, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{TipoServicio: "ESCAPADITAS", PageSize: 50})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if lista.Total != 1 || lista.Items[0].Numero != "CO900002" {
		t.Errorf("devolvió %d contratos (%v) y solo uno es ESCAPADITAS", lista.Total, numeros(lista.Items))
	}
	// El que no trae tipo NO puede colarse: sin dato no hay nada que filtrar.
	for _, c := range lista.Items {
		if c.Numero == "CO900003" {
			t.Error("el contrato sin tipo de servicio entró en el filtro")
		}
	}
}

// EL FILTRO POR TRAMO DE MORA.
//
// Lo que de verdad cuida: que un contrato SIN cargos abiertos no caiga en «Al día». En la
// pantalla ese contrato dice «sin saldo», y meterlo en «Al día» pondría a los miles que todavía
// no generan cuotas dentro del tramo de los que están pagando puntual.
func TestElFiltroPorTramoDejaFueraALosQueNoTienenCargos(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	sembrarTramos(t, repo, empresaID)

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "CO910001", Cliente: "Mora vieja", Cuota: decimal.RequireFromString("5000")},
		{Numero: "CO910002", Cliente: "Sin cargos", Cuota: decimal.RequireFromString("5000")},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}
	// Un cargo vencido hace años: cae en LEGAL (+180 días).
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado)
		SELECT $1::uuid, id, '2020-01', DATE '2020-01-01', 5000, 0, 'ABIERTO'
		  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = 'CO910001'`, empresaID); err != nil {
		t.Fatalf("sembrar cargo: %v", err)
	}

	legal, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{TramoCodigo: "LEGAL", PageSize: 50})
	if err != nil {
		t.Fatalf("listar legal: %v", err)
	}
	if legal.Total != 1 || legal.Items[0].Numero != "CO910001" {
		t.Errorf("tramo LEGAL devolvió %d (%v), quería solo CO910001", legal.Total, numeros(legal.Items))
	}

	alDia, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{TramoCodigo: "AL_DIA", PageSize: 50})
	if err != nil {
		t.Fatalf("listar al día: %v", err)
	}
	if alDia.Total != 0 {
		t.Errorf("«Al día» devolvió %d contratos (%v): el que no tiene cargos no está al día, está sin saldo",
			alDia.Total, numeros(alDia.Items))
	}
}

// EL FILTRO POR HASTA CUÁNDO ESTÁ PAGADO, con año y mes sueltos o juntos.
func TestElFiltroPorAnioYMesDeProximoPago(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "CO920001", Cliente: "Agosto 2025", Cuota: decimal.RequireFromString("5000"), ProximoPago: "2025-08-30"},
		{Numero: "CO920002", Cliente: "Marzo 2025", Cuota: decimal.RequireFromString("5000"), ProximoPago: "2025-03-15"},
		{Numero: "CO920003", Cliente: "Agosto 2026", Cuota: decimal.RequireFromString("5000"), ProximoPago: "2026-08-30"},
		{Numero: "CO920004", Cliente: "Sin fecha", Cuota: decimal.RequireFromString("5000")},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{}, Asociaciones: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}

	casos := []struct {
		nombre string
		f      FiltrosContratos
		quiere []string
	}{
		{"solo el año", FiltrosContratos{ProximoPagoAnio: 2025, PageSize: 50}, []string{"CO920001", "CO920002"}},
		{"solo el mes", FiltrosContratos{ProximoPagoMes: 8, PageSize: 50}, []string{"CO920001", "CO920003"}},
		{"año y mes juntos", FiltrosContratos{ProximoPagoAnio: 2025, ProximoPagoMes: 8, PageSize: 50}, []string{"CO920001"}},
	}
	for _, caso := range casos {
		lista, err := repo.ListarContratos(ctx, empresaID, caso.f)
		if err != nil {
			t.Fatalf("%s: %v", caso.nombre, err)
		}
		if got := numeros(lista.Items); !mismosNumeros(got, caso.quiere) {
			t.Errorf("%s: devolvió %v, quería %v", caso.nombre, got, caso.quiere)
		}
		// El que no trae fecha nunca entra: no se puede decir hasta cuándo pagó.
		for _, c := range lista.Items {
			if c.Numero == "CO920004" {
				t.Errorf("%s: el contrato sin fecha de próximo pago se coló", caso.nombre)
			}
		}
	}
}

func numeros(items []Contrato) []string {
	out := make([]string, 0, len(items))
	for _, c := range items {
		out = append(out, c.Numero)
	}
	return out
}

func mismosNumeros(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	vistos := map[string]bool{}
	for _, x := range a {
		vistos[x] = true
	}
	for _, x := range b {
		if !vistos[x] {
			return false
		}
	}
	return true
}

// El resumen de la cartera dice cuántos de los filtrados YA tienen dueño. Es el número con el
// que la pantalla avisa antes de pisar, y pisar no se deshace: el gestor anterior no se guarda.
func TestElResumenDiceCuantosYaTienenDuenio(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	gestor := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")
	supervisor := "11111111-1111-1111-1111-111111111111"

	filas := []FilaContrato{
		{Numero: "CO800020", Cliente: "UNO", TipoServicio: "ESCAPADITAS", Cuota: decimal.RequireFromString("5000")},
		{Numero: "CO800021", Cliente: "DOS", TipoServicio: "PLANES", Cuota: decimal.RequireFromString("5000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("cargar: %v", err)
	}
	if _, err := repo.AsignarGestorAContratos(ctx, empresaID, []string{"CO800020"}, gestor, supervisor); err != nil {
		t.Fatalf("asignar uno: %v", err)
	}

	lista, err := repo.ListarContratos(ctx, empresaID, FiltrosContratos{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if lista.Resumen.Contratos != 2 || lista.Resumen.ConGestor != 1 {
		t.Fatalf("resumen: %d contratos y %d con dueño; se esperaba 2 y 1",
			lista.Resumen.Contratos, lista.Resumen.ConGestor)
	}

	// Y filtrando por ese gestor, TODOS los que se ven ya tienen dueño: ahí la pantalla dice
	// «reasignar», no «asignar».
	lista, err = repo.ListarContratos(ctx, empresaID, FiltrosContratos{GestorID: gestor})
	if err != nil {
		t.Fatalf("listar filtrado: %v", err)
	}
	if lista.Resumen.Contratos != 1 || lista.Resumen.ConGestor != 1 {
		t.Fatalf("filtrado por gestor: %d contratos y %d con dueño; se esperaba 1 y 1",
			lista.Resumen.Contratos, lista.Resumen.ConGestor)
	}
}

// LOS CONTEOS DE LOS SELECTORES CUENTAN LO QUE SE ESTÁ VIENDO, no toda la empresa.
//
// Reportado por la Jefatura el 23-dic-2026: «quería ver lo que tiene Yescas de su cartera pero
// los datos están predefinidos». Con la cartera de una gestora filtrada —8.197 contratos— el
// selector ofrecía «Descuento por Asociación Solidarista (4 748)» cuando ella tenía 3. El número
// contestaba una pregunta distinta de la que el usuario estaba haciendo.
func TestLosConteosDelSelectorSiguenAlFiltro(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	gestor := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")
	supervisor := "11111111-1111-1111-1111-111111111111"

	filas := []FilaContrato{
		{Numero: "CO900010", Cliente: "UNO", TipoServicio: "ESCAPADITAS", Cuota: d("5000")},
		{Numero: "CO900011", Cliente: "DOS", TipoServicio: "ESCAPADITAS", Cuota: d("5000")},
		{Numero: "CO900012", Cliente: "TRES", TipoServicio: "PLANES", Cuota: d("5000")},
		{Numero: "CO900013", Cliente: "CUATRO", TipoServicio: "PLANES", Cuota: d("5000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("cargar: %v", err)
	}
	// Solo uno de los ESCAPADITAS es de la gestora.
	if _, err := repo.AsignarGestorAContratos(ctx, empresaID, []string{"CO900010"}, gestor, supervisor); err != nil {
		t.Fatalf("asignar: %v", err)
	}

	// SIN filtro: el selector cuenta toda la empresa, como siempre.
	cat, err := repo.Catalogos(ctx, empresaID, FiltrosContratos{})
	if err != nil {
		t.Fatalf("catálogos: %v", err)
	}
	if n := conteoDeTipo(cat, "ESCAPADITAS"); n != 2 {
		t.Fatalf("sin filtro, ESCAPADITAS debía contar 2 y contó %d", n)
	}

	// CON la cartera de la gestora puesta: solo lo de ella.
	cat, err = repo.Catalogos(ctx, empresaID, FiltrosContratos{GestorID: gestor})
	if err != nil {
		t.Fatalf("catálogos filtrados: %v", err)
	}
	if n := conteoDeTipo(cat, "ESCAPADITAS"); n != 1 {
		t.Fatalf("con la cartera de la gestora, ESCAPADITAS debía contar 1 y contó %d", n)
	}
	if n := conteoDeTipo(cat, "PLANES"); n != 0 {
		t.Fatalf("la gestora no tiene PLANES; el selector contó %d", n)
	}
}

// Y la dimensión que YA está elegida sigue mostrando a sus compañeras: si se contara también su
// propio filtro, las demás opciones saldrían en 0 y no se podría cambiar de una a otra sin antes
// borrar el filtro.
func TestLaDimensionElegidaNoApagaASusCompaneras(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	filas := []FilaContrato{
		{Numero: "CO900020", Cliente: "UNO", TipoServicio: "ESCAPADITAS", Cuota: d("5000")},
		{Numero: "CO900021", Cliente: "DOS", TipoServicio: "PLANES", Cuota: d("5000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("cargar: %v", err)
	}

	cat, err := repo.Catalogos(ctx, empresaID, FiltrosContratos{TipoServicio: "ESCAPADITAS"})
	if err != nil {
		t.Fatalf("catálogos: %v", err)
	}
	if n := conteoDeTipo(cat, "PLANES"); n != 1 {
		t.Fatalf("con ESCAPADITAS elegido, PLANES debía seguir mostrando 1 y mostró %d", n)
	}
}

func conteoDeTipo(c Catalogos, nombre string) int {
	for _, it := range c.TiposServicio {
		if it.Nombre == nombre {
			return it.Contratos
		}
	}
	return 0
}

// EL NÚMERO QUE ACOMPAÑA A CADA GESTOR TAMBIÉN SIGUE AL FILTRO. Era la última pieza que
// contestaba por toda la cartera: con un tipo de servicio puesto, el selector seguía diciendo
// «Tatiana Yescas (8 197)» aunque dentro de ese tipo llevara 205 (23-dic-2026).
func TestElNumeroDelGestorSigueAlFiltro(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	gestor := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")
	supervisor := "11111111-1111-1111-1111-111111111111"

	filas := []FilaContrato{
		{Numero: "CO900030", Cliente: "UNO", TipoServicio: "ESCAPADITAS", Cuota: d("5000")},
		{Numero: "CO900031", Cliente: "DOS", TipoServicio: "PLANES", Cuota: d("5000")},
		{Numero: "CO900032", Cliente: "TRES", TipoServicio: "PLANES", Cuota: d("5000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("cargar: %v", err)
	}
	// Los tres son de ella; uno solo es ESCAPADITAS.
	if _, err := repo.AsignarGestorAContratos(ctx, empresaID,
		[]string{"CO900030", "CO900031", "CO900032"}, gestor, supervisor); err != nil {
		t.Fatalf("asignar: %v", err)
	}

	cat, err := repo.Catalogos(ctx, empresaID, FiltrosContratos{})
	if err != nil {
		t.Fatalf("catálogos: %v", err)
	}
	if n := conteoDeGestor(cat, "Tatiana Yescas"); n != 3 {
		t.Fatalf("sin filtro debía llevar 3 y llevó %d", n)
	}

	cat, err = repo.Catalogos(ctx, empresaID, FiltrosContratos{TipoServicio: "ESCAPADITAS"})
	if err != nil {
		t.Fatalf("catálogos filtrados: %v", err)
	}
	if n := conteoDeGestor(cat, "Tatiana Yescas"); n != 1 {
		t.Fatalf("dentro de ESCAPADITAS debía llevar 1 y llevó %d", n)
	}
	// Y los que NO tienen dueño se cuentan dentro del mismo filtro.
	if cat.SinGestor != 0 {
		t.Fatalf("todos los ESCAPADITAS tienen dueño; «sin asignar» dijo %d", cat.SinGestor)
	}

	// Con la gestora ya elegida, «sin asignar» no puede apagarse: es la otra cara del selector.
	cat, err = repo.Catalogos(ctx, empresaID, FiltrosContratos{GestorID: gestor})
	if err != nil {
		t.Fatalf("catálogos con gestora: %v", err)
	}
	if n := conteoDeGestor(cat, "Tatiana Yescas"); n != 3 {
		t.Fatalf("con ella elegida debía seguir mostrando 3 y mostró %d", n)
	}
}

func conteoDeGestor(c Catalogos, nombre string) int {
	for _, it := range c.Gestores {
		if it.Nombre == nombre {
			return it.Contratos
		}
	}
	return -1
}
