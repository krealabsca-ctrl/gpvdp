package cxc

import (
	"context"
	"testing"
	"time"
)

// La cobertura: qué parte de la cartera de cada quien se tocó en el período.
func TestLaCoberturaCuentaContratosTocadosNoGestiones(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	// hoyCR y no time.Now().UTC(): la consulta cuenta los días con el calendario de Costa Rica
	// (UTC−6). Con UTC, entre las 18:00 y la medianoche de CR la prueba se corre "un día en el
	// futuro" y falla sola de madrugada.
	hoy := hoyCR()
	ayer := hoy.AddDate(0, 0, -1)

	g := crearGestorDePrueba(t, repo, empresaID, "Con cuatro contratos")
	var contratos []string
	for _, n := range []string{"A-1", "A-2", "A-3", "A-4"} {
		contratos = append(contratos, contratoDePrueba(t, repo, empresaID, n, g))
	}
	// Dos contratos tocados, pero uno de ellos TRES veces: la cobertura cuenta contratos, no
	// llamadas. Llamar diez veces al mismo cliente no es haber trabajado diez contratos.
	gestionDePrueba(t, repo, empresaID, contratos[0], ayer)
	gestionDePrueba(t, repo, empresaID, contratos[0], ayer)
	gestionDePrueba(t, repo, empresaID, contratos[0], ayer)
	gestionDePrueba(t, repo, empresaID, contratos[1], ayer)
	// Y una gestión VIEJA, fuera del período, que no debe contar.
	gestionDePrueba(t, repo, empresaID, contratos[2], hoy.AddDate(0, 0, -90))

	desde := hoy.AddDate(0, 0, -7).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("se esperaba 1 gestor, hay %d", len(items))
	}
	if items[0].Gestionados != 2 {
		t.Errorf("gestionados = %d, se esperaban 2 contratos distintos (no 4 gestiones)", items[0].Gestionados)
	}
	if items[0].PctCobertura != "50.0" {
		t.Errorf("cobertura = %q, se esperaba %q (2 de 4)", items[0].PctCobertura, "50.0")
	}
}

// EL ERROR QUE ESTA PRUEBA EXISTE PARA IMPEDIR: que una promesa todavía por vencer entre al
// denominador y haga bajar el porcentaje de cumplimiento solo por haber prometido.
func TestLaPromesaQueNoHaVencidoNoCuentaComoIncumplida(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	// hoyCR y no time.Now().UTC(): la consulta cuenta los días con el calendario de Costa Rica
	// (UTC−6). Con UTC, entre las 18:00 y la medianoche de CR la prueba se corre "un día en el
	// futuro" y falla sola de madrugada.
	hoy := hoyCR()

	g := crearGestorDePrueba(t, repo, empresaID, "Con promesas")
	cumplio := contratoDePrueba(t, repo, empresaID, "P-1", g)
	fallo := contratoDePrueba(t, repo, empresaID, "P-2", g)
	porVencer := contratoDePrueba(t, repo, empresaID, "P-3", g)

	// Prometió ₡10.000 para hace 5 días y pagó: cumplida.
	promesaDePrueba(t, repo, empresaID, cumplio, hoy.AddDate(0, 0, -5), "10000", hoy.AddDate(0, 0, -8))
	cobroDePrueba(t, repo, empresaID, cumplio, hoy.AddDate(0, 0, -5).Format("2006-01-02"), "10000", "APLICADO")
	// Prometió para hace 5 días y no pagó: incumplida.
	promesaDePrueba(t, repo, empresaID, fallo, hoy.AddDate(0, 0, -5), "10000", hoy.AddDate(0, 0, -8))
	// Prometió para dentro de 10 días: TODAVÍA NO SE PUEDE JUZGAR.
	promesaDePrueba(t, repo, empresaID, porVencer, hoy.AddDate(0, 0, 10), "10000", hoy.AddDate(0, 0, -1))

	desde := hoy.AddDate(0, 0, -30).Format("2006-01-02")
	hasta := hoy.AddDate(0, 0, 30).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hasta, 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	it := items[0]
	if it.Promesas != 3 {
		t.Errorf("promesas = %d, se esperaban 3 (las tres del período)", it.Promesas)
	}
	if it.PromesasJuzgables != 2 {
		t.Errorf("juzgables = %d, se esperaban 2: la de dentro de 10 días todavía no se juzga", it.PromesasJuzgables)
	}
	if it.PromesasCumplidas != 1 {
		t.Errorf("cumplidas = %d, se esperaba 1", it.PromesasCumplidas)
	}
	// 1 de 2 = 50 %. Si la promesa por vencer entrara al denominador daría 33,3 % y el gestor
	// aparecería peor de lo que es por haber conseguido una promesa más.
	if it.PctPromesas != "50.0" {
		t.Errorf("%% de promesas = %q, se esperaba %q; con la vigente en el denominador daría 33.3",
			it.PctPromesas, "50.0")
	}
}

// Un pago MENOR al prometido no es una promesa cumplida: es un abono.
func TestElPagoParcialNoCumpleLaPromesa(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	// hoyCR y no time.Now().UTC(): la consulta cuenta los días con el calendario de Costa Rica
	// (UTC−6). Con UTC, entre las 18:00 y la medianoche de CR la prueba se corre "un día en el
	// futuro" y falla sola de madrugada.
	hoy := hoyCR()

	g := crearGestorDePrueba(t, repo, empresaID, "Abono parcial")
	c := contratoDePrueba(t, repo, empresaID, "Q-1", g)
	promesaDePrueba(t, repo, empresaID, c, hoy.AddDate(0, 0, -5), "10000", hoy.AddDate(0, 0, -8))
	cobroDePrueba(t, repo, empresaID, c, hoy.AddDate(0, 0, -5).Format("2006-01-02"), "4000", "APLICADO")

	items, _, err := repo.ListarGestores(ctx, empresaID,
		hoy.AddDate(0, 0, -30).Format("2006-01-02"), hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if items[0].PromesasCumplidas != 0 {
		t.Errorf("cumplidas = %d: ₡4.000 contra ₡10.000 prometidos no es cumplir",
			items[0].PromesasCumplidas)
	}
	if items[0].PromesasJuzgables != 1 {
		t.Errorf("juzgables = %d, se esperaba 1", items[0].PromesasJuzgables)
	}
}

// La tolerancia es un parámetro de la empresa y tiene que MOVER el resultado, no quedar de adorno.
func TestLaToleranciaDeLaPromesaSeRespeta(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	// hoyCR y no time.Now().UTC(): la consulta cuenta los días con el calendario de Costa Rica
	// (UTC−6). Con UTC, entre las 18:00 y la medianoche de CR la prueba se corre "un día en el
	// futuro" y falla sola de madrugada.
	hoy := hoyCR()

	g := crearGestorDePrueba(t, repo, empresaID, "Pagó tarde")
	c := contratoDePrueba(t, repo, empresaID, "R-1", g)
	// Prometió para hace 5 días y pagó hace 3: tarde, pero dentro de una tolerancia de 3 días.
	promesaDePrueba(t, repo, empresaID, c, hoy.AddDate(0, 0, -5), "10000", hoy.AddDate(0, 0, -8))
	cobroDePrueba(t, repo, empresaID, c, hoy.AddDate(0, 0, -3).Format("2006-01-02"), "10000", "APLICADO")

	desde := hoy.AddDate(0, 0, -30).Format("2006-01-02")
	hasta := hoy.Format("2006-01-02")

	sinTolerancia, _, err := repo.ListarGestores(ctx, empresaID, desde, hasta, 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if sinTolerancia[0].PromesasCumplidas != 0 {
		t.Errorf("sin tolerancia, pagar dos días tarde NO cumple; cumplidas = %d",
			sinTolerancia[0].PromesasCumplidas)
	}
	conTolerancia, _, err := repo.ListarGestores(ctx, empresaID, desde, hasta, 3, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if conTolerancia[0].PromesasCumplidas != 1 {
		t.Errorf("con 3 días de tolerancia sí cumple; cumplidas = %d",
			conTolerancia[0].PromesasCumplidas)
	}
}

// ---- utilitarios ----

func gestionDePrueba(t *testing.T, r *pgRepository, empresaID, contratoID string, cuando time.Time) {
	t.Helper()
	_, err := r.pool.Exec(context.Background(),
		`INSERT INTO gestion_cxc (empresa_id, contrato_id, canal_id, resultado_id, gestionada_en)
		 VALUES ($1::uuid,$2::uuid,gen_random_uuid(),gen_random_uuid(),$3::timestamptz)`,
		empresaID, contratoID, cuando)
	if err != nil {
		t.Fatalf("crear gestión: %v", err)
	}
}

func promesaDePrueba(t *testing.T, r *pgRepository, empresaID, contratoID string, fecha time.Time, monto string, creada time.Time) {
	t.Helper()
	_, err := r.pool.Exec(context.Background(),
		`INSERT INTO promesa_pago_cxc (empresa_id, gestion_id, contrato_id, fecha_promesa, monto, creado_en)
		 VALUES ($1::uuid,gen_random_uuid(),$2::uuid,$3::date,$4::numeric,$5::timestamptz)`,
		empresaID, contratoID, fecha.Format("2006-01-02"), monto, creada)
	if err != nil {
		t.Fatalf("crear promesa: %v", err)
	}
}
