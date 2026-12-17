package cxc

import (
	"context"
	"strconv"
	"testing"
)

// Los indicadores por gestor, medidos contra Postgres de verdad.
//
// POR QUÉ ESTAS PRUEBAS Y NO UNA MIRADA A LA PANTALLA: ninguna de las tres empresas tiene un solo
// cobro cargado todavía, así que el «recuperado» sale en cero mire donde se mire. La única forma
// de comprobar que la cuenta está bien hecha es armar los datos acá.
func TestLosIndicadoresDeCadaGestor(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)

	// hoyCR y no time.Now().UTC(): la consulta cuenta los días con el calendario de Costa Rica
	// (UTC−6). Con UTC, entre las 18:00 y la medianoche de CR la prueba se corre "un día en el
	// futuro" y falla sola de madrugada.
	hoy := hoyCR()
	ayer := hoy.AddDate(0, 0, -1).Format("2006-01-02")
	hace100 := hoy.AddDate(0, 0, -100).Format("2006-01-02")
	manana := hoy.AddDate(0, 0, 30).Format("2006-01-02")

	// Dos gestores con carteras de TAMAÑO MUY DISTINTO, que es el caso que la Jefatura describió:
	// «hay gente que tiene 100 y otros 10 000 y está bien».
	grande := crearGestorDePrueba(t, repo, empresaID, "Cartera grande")
	chica := crearGestorDePrueba(t, repo, empresaID, "Cartera chica")

	// Grande: ₡1.000.000 de los cuales ₡250.000 vencidos (25 %), el más viejo de hace 100 días.
	c1 := contratoDePrueba(t, repo, empresaID, "G-1", grande)
	cargoDePrueba(t, repo, empresaID, c1, "2026-01", hace100, "250000", "0")
	cargoDePrueba(t, repo, empresaID, c1, "2026-02", manana, "750000", "0")
	// Chica: ₡100.000 de los cuales ₡50.000 vencidos (50 %), el más viejo de ayer.
	c2 := contratoDePrueba(t, repo, empresaID, "G-2", chica)
	cargoDePrueba(t, repo, empresaID, c2, "2026-01", ayer, "50000", "0")
	cargoDePrueba(t, repo, empresaID, c2, "2026-02", manana, "50000", "0")

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	hasta := hoy.Format("2006-01-02")
	// Tres cobros: uno dentro del período, uno FUERA, y uno REVERSADO. Solo el primero cuenta.
	cobroDePrueba(t, repo, empresaID, c1, hoy.AddDate(0, 0, -2).Format("2006-01-02"), "80000", "APLICADO")
	cobroDePrueba(t, repo, empresaID, c1, hoy.AddDate(0, 0, -60).Format("2006-01-02"), "999000", "APLICADO")
	cobroDePrueba(t, repo, empresaID, c1, hoy.AddDate(0, 0, -3).Format("2006-01-02"), "777000", "REVERSADO")

	items, sinAsignar, err := repo.ListarGestores(ctx, empresaID, desde, hasta, 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if sinAsignar != 0 {
		t.Errorf("sin asignar = %d, se esperaba 0", sinAsignar)
	}
	porNombre := map[string]Gestor{}
	for _, g := range items {
		porNombre[g.Nombre] = g
	}

	g := porNombre["Cartera grande"]
	for _, c := range []struct{ que, dio, esperado string }{
		{"saldo", g.Saldo, "1000000.00"},
		{"vencido", g.Vencido, "250000.00"},
		{"% vencido", g.PctVencido, "25.0"},
		{"recuperado", g.Recuperado, "80000.00"},
	} {
		if c.dio != c.esperado {
			t.Errorf("cartera grande, %s = %q, se esperaba %q", c.que, c.dio, c.esperado)
		}
	}
	if g.Cobros != 1 {
		t.Errorf("cobros = %d, se esperaba 1: el de fuera del período y el reversado NO cuentan", g.Cobros)
	}
	if g.MoraMasVieja != 100 {
		t.Errorf("mora más vieja = %d días, se esperaban 100", g.MoraMasVieja)
	}

	ch := porNombre["Cartera chica"]
	// EL PUNTO DE TODO ESTO: la cartera chica debe más del DOBLE en proporción aunque su monto
	// vencido sea cinco veces menor. Comparar por monto diría lo contrario, y por eso la
	// Jefatura pidió los indicadores en porcentaje.
	if ch.PctVencido != "50.0" {
		t.Errorf("cartera chica, %% vencido = %q, se esperaba %q", ch.PctVencido, "50.0")
	}
	// Comparar los montos como NÚMEROS: como texto, "50000.00" sale mayor que "250000.00".
	if comoNumero(t, ch.Vencido) >= comoNumero(t, g.Vencido) {
		t.Errorf("la prueba está mal armada: la cartera chica debía tener MENOS monto vencido")
	}
	if ch.MoraMasVieja != 1 {
		t.Errorf("mora más vieja de la chica = %d, se esperaba 1", ch.MoraMasVieja)
	}
	if ch.Recuperado != "0" && ch.Recuperado != "0.00" {
		t.Errorf("la cartera chica no recibió cobros: recuperado = %q", ch.Recuperado)
	}
}

// Un gestor sin un solo contrato no puede romper la pantalla ni mostrar «NaN %».
func TestUnGestorSinCarteraNoRompeLosIndicadores(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	crearGestorDePrueba(t, repo, empresaID, "Recién contratada")

	items, _, err := repo.ListarGestores(ctx, empresaID, "2026-12-01", "2026-12-31", 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("se esperaba 1 gestor, hay %d", len(items))
	}
	g := items[0]
	if g.Contratos != 0 || g.PctVencido != "0" || g.MoraMasVieja != 0 {
		t.Errorf("gestor sin cartera: contratos=%d pct=%q mora=%d; se esperaba todo en cero",
			g.Contratos, g.PctVencido, g.MoraMasVieja)
	}
}

// El cero del recuperado tiene DOS causas distintas y la pantalla tiene que poder separarlas:
// que el gestor no cobrara nada, o que el sistema no tenga cobros cargados.
func TestSeDistingueNoCobroDeNoHayDatos(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	g := crearGestorDePrueba(t, repo, empresaID, "Alguien")
	c := contratoDePrueba(t, repo, empresaID, "X-1", g)

	hay, err := repo.HayCobrosEnElPeriodo(ctx, empresaID, "2026-12-01", "2026-12-31")
	if err != nil {
		t.Fatalf("hay cobros: %v", err)
	}
	if hay {
		t.Fatal("sin cobros cargados debía dar falso")
	}

	cobroDePrueba(t, repo, empresaID, c, "2026-12-15", "1000", "APLICADO")
	if hay, err = repo.HayCobrosEnElPeriodo(ctx, empresaID, "2026-12-01", "2026-12-31"); err != nil || !hay {
		t.Fatalf("con un cobro dentro del período debía dar verdadero (err=%v)", err)
	}
	// Y un cobro de OTRO mes no hace que el mes en blanco parezca con datos.
	if hay, err = repo.HayCobrosEnElPeriodo(ctx, empresaID, "2026-11-01", "2026-11-30"); err != nil || hay {
		t.Fatalf("el cobro de diciembre no debía contar para noviembre (err=%v)", err)
	}
}

// ---- utilitarios ----

func crearGestorDePrueba(t *testing.T, r *pgRepository, empresaID, nombre string) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(),
		`INSERT INTO cxc_gestor (empresa_id, nombre) VALUES ($1::uuid,$2) RETURNING id::text`,
		empresaID, nombre).Scan(&id)
	if err != nil {
		t.Fatalf("crear gestor %q: %v", nombre, err)
	}
	return id
}

func contratoDePrueba(t *testing.T, r *pgRepository, empresaID, numero, gestorID string) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(),
		`INSERT INTO contrato_cxc (empresa_id, numero, cliente_nombre, gestor_id)
		 VALUES ($1::uuid,$2,'Cliente de prueba',$3::uuid) RETURNING id::text`,
		empresaID, numero, gestorID).Scan(&id)
	if err != nil {
		t.Fatalf("crear contrato %q: %v", numero, err)
	}
	return id
}

func cargoDePrueba(t *testing.T, r *pgRepository, empresaID, contratoID, periodo, vence, monto, aplicado string) {
	t.Helper()
	_, err := r.pool.Exec(context.Background(),
		`INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado)
		 VALUES ($1::uuid,$2::uuid,$3,$4::date,$5::numeric,$6::numeric,'ABIERTO')`,
		empresaID, contratoID, periodo, vence, monto, aplicado)
	if err != nil {
		t.Fatalf("crear cargo %q: %v", periodo, err)
	}
}

func cobroDePrueba(t *testing.T, r *pgRepository, empresaID, contratoID, fecha, monto, estado string) {
	t.Helper()
	_, err := r.pool.Exec(context.Background(),
		`INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
		 VALUES ($1::uuid,$2::uuid,$3::date,$4::numeric,$5)`,
		empresaID, contratoID, fecha, monto, estado)
	if err != nil {
		t.Fatalf("crear cobro: %v", err)
	}
}

func comoNumero(t *testing.T, s string) float64 {
	t.Helper()
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("no es un número: %q", s)
	}
	return v
}
