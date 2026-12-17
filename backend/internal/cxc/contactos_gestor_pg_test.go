package cxc

// Contactos efectivos, promesas obtenidas y cartera abandonada: los tres indicadores de 6.5 que
// YA se podían calcular con lo que el gestor registra hoy, sin pedirle que teclee nada nuevo.
//
// Lo que los hacía posibles ya estaba: el catálogo `cxc_resultado_gestion` trae las columnas
// `es_contacto` y `exige_promesa` desde el arranque, o sea que «qué cuenta como contacto» es una
// decisión que Cobranza ya tomó y que esta consulta se limita a leer. No se redefine acá.

import (
	"context"
	"testing"
	"time"
)

// De los intentos, cuántos llegaron a la persona; y de esos, cuántos terminaron en compromiso.
func TestContactosEfectivosYPromesasObtenidas(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()

	contesta := resultadoDePrueba(t, repo, empresaID, "CONTESTA", true)
	buzon := resultadoDePrueba(t, repo, empresaID, "BUZON", false)

	g := crearGestorDePrueba(t, repo, empresaID, "Quien llama")
	c := contratoDePrueba(t, repo, empresaID, "K-1", g)

	// Cinco intentos: dos llegaron a la persona, tres cayeron en buzón.
	gestionConResultado(t, repo, empresaID, c, contesta, hoy.AddDate(0, 0, -2))
	g2 := gestionConResultado(t, repo, empresaID, c, contesta, hoy.AddDate(0, 0, -3))
	gestionConResultado(t, repo, empresaID, c, buzon, hoy.AddDate(0, 0, -4))
	gestionConResultado(t, repo, empresaID, c, buzon, hoy.AddDate(0, 0, -5))
	gestionConResultado(t, repo, empresaID, c, buzon, hoy.AddDate(0, 0, -6))

	// De los DOS contactos, uno terminó en promesa.
	promesaDeGestion(t, repo, empresaID, g2, c, hoy.AddDate(0, 0, 5))

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	f := buscarGestor(t, items, "Quien llama")

	if f.Gestiones != 5 || f.Contactos != 2 {
		t.Fatalf("intentos=%d contactos=%d; se esperaba 5 y 2", f.Gestiones, f.Contactos)
	}
	if f.PctContactos != "40.0" {
		t.Errorf("contactos efectivos = %s %%, se esperaba 40.0 (2 de 5 intentos)", f.PctContactos)
	}
	// El denominador de «promesas obtenidas» son los CONTACTOS (2), no los intentos (5): a quien
	// no contestan no se le puede pedir un compromiso, y meterlo abajo mediría la suerte de
	// encontrar a la gente en vez de la habilidad de cerrar.
	if f.ContactosConPromesa != 1 {
		t.Fatalf("contactos con promesa = %d, se esperaba 1", f.ContactosConPromesa)
	}
	if f.PctPromesasObtenidas != "50.0" {
		t.Errorf("promesas obtenidas = %s %%, se esperaba 50.0 (1 de 2 CONTACTOS, no 1 de 5 intentos)",
			f.PctPromesasObtenidas)
	}
}

// Un resultado que no dice nada (sin fila en el catálogo) no se cuenta como contacto. Si se
// contara, cualquier gestión vieja o mal cargada inflaría el indicador.
func TestUnResultadoDesconocidoNoEsUnContacto(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()

	g := crearGestorDePrueba(t, repo, empresaID, "Con huérfanas")
	c := contratoDePrueba(t, repo, empresaID, "K-2", g)
	gestionDePrueba(t, repo, empresaID, c, hoy.AddDate(0, 0, -1)) // resultado inventado

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	f := buscarGestor(t, items, "Con huérfanas")
	if f.Gestiones != 1 {
		t.Fatalf("el intento tiene que contarse: gestiones=%d", f.Gestiones)
	}
	if f.Contactos != 0 || f.PctContactos != "0.0" {
		t.Errorf("contactos=%d (%s %%): un resultado que no está en el catálogo no es un contacto",
			f.Contactos, f.PctContactos)
	}
}

// Cartera abandonada: el denominador son los contratos CON VENCIDO, no toda la cartera.
func TestSinGestionarSoloMiraLoExigible(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()
	ayer := hoy.AddDate(0, 0, -1).Format("2006-01-02")
	manana := hoy.AddDate(0, 0, 30).Format("2006-01-02")

	g := crearGestorDePrueba(t, repo, empresaID, "Con abandono")

	// Tres contratos VENCIDOS: uno tocado hace poco, dos abandonados.
	tocado := contratoDePrueba(t, repo, empresaID, "V-1", g)
	cargoDePrueba(t, repo, empresaID, tocado, "2026-01", ayer, "10000", "0")
	gestionDePrueba(t, repo, empresaID, tocado, hoy.AddDate(0, 0, -5))

	for _, n := range []string{"V-2", "V-3"} {
		c := contratoDePrueba(t, repo, empresaID, n, g)
		cargoDePrueba(t, repo, empresaID, c, "2026-01", ayer, "10000", "0")
	}
	// Y dos AL DÍA que nadie tocó: no deben contar ni arriba ni abajo. Si entraran al denominador,
	// el abandono se diluiría justo donde más cartera sana hay.
	for _, n := range []string{"S-1", "S-2"} {
		c := contratoDePrueba(t, repo, empresaID, n, g)
		cargoDePrueba(t, repo, empresaID, c, "2026-02", manana, "10000", "0")
	}

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	f := buscarGestor(t, items, "Con abandono")
	if f.Contratos != 5 {
		t.Fatalf("la cartera son 5 contratos, se leyeron %d", f.Contratos)
	}
	if f.Exigibles != 3 {
		t.Errorf("exigibles=%d, se esperaba 3: los dos al día no necesitan gestión", f.Exigibles)
	}
	if f.SinGestionar != 2 || f.PctSinGestionar != "66.7" {
		t.Errorf("sin gestionar = %d (%s %%), se esperaba 2 (66.7 %% de los 3 exigibles)",
			f.SinGestionar, f.PctSinGestionar)
	}
}

// La ventana de abandono la fija DIAS_SIN_GESTIONAR, el MISMO parámetro que usa la Cola de cobro.
// Una gestión de hace 10 días deja el contrato atendido con ventana de 30 y abandonado con una de 5.
func TestLaVentanaDeAbandonoEsLaDelParametro(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()
	ayer := hoy.AddDate(0, 0, -1).Format("2006-01-02")

	g := crearGestorDePrueba(t, repo, empresaID, "Ventana")
	c := contratoDePrueba(t, repo, empresaID, "W-1", g)
	cargoDePrueba(t, repo, empresaID, c, "2026-01", ayer, "10000", "0")
	gestionDePrueba(t, repo, empresaID, c, hoy.AddDate(0, 0, -10))

	desde := hoy.AddDate(0, 0, -40).Format("2006-01-02")
	hasta := hoy.Format("2006-01-02")

	ancha, _, err := repo.ListarGestores(ctx, empresaID, desde, hasta, 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if f := buscarGestor(t, ancha, "Ventana"); f.SinGestionar != 0 {
		t.Errorf("con ventana de 30 días una gestión de hace 10 lo deja atendido; sin gestionar=%d",
			f.SinGestionar)
	}
	angosta, _, err := repo.ListarGestores(ctx, empresaID, desde, hasta, 0, 5)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if f := buscarGestor(t, angosta, "Ventana"); f.SinGestionar != 1 {
		t.Errorf("con ventana de 5 días esa misma gestión ya no alcanza; sin gestionar=%d",
			f.SinGestionar)
	}
}

// --- helpers ---

func buscarGestor(t *testing.T, items []Gestor, nombre string) Gestor {
	t.Helper()
	for _, g := range items {
		if g.Nombre == nombre {
			return g
		}
	}
	t.Fatalf("no apareció el gestor %q", nombre)
	return Gestor{}
}

func resultadoDePrueba(t *testing.T, r *pgRepository, empresaID, codigo string, esContacto bool) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(),
		`INSERT INTO cxc_resultado_gestion (empresa_id, codigo, etiqueta, es_contacto, orden)
		 VALUES ($1::uuid,$2,$2,$3,1) RETURNING id::text`,
		empresaID, codigo, esContacto).Scan(&id)
	if err != nil {
		t.Fatalf("crear resultado: %v", err)
	}
	return id
}

func gestionConResultado(t *testing.T, r *pgRepository, empresaID, contratoID, resultadoID string, cuando time.Time) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(),
		`INSERT INTO gestion_cxc (empresa_id, contrato_id, canal_id, resultado_id, gestionada_en)
		 VALUES ($1::uuid,$2::uuid,gen_random_uuid(),$3::uuid,$4::timestamptz) RETURNING id::text`,
		empresaID, contratoID, resultadoID, cuando).Scan(&id)
	if err != nil {
		t.Fatalf("crear gestión: %v", err)
	}
	return id
}

func promesaDeGestion(t *testing.T, r *pgRepository, empresaID, gestionID, contratoID string, fecha time.Time) {
	t.Helper()
	_, err := r.pool.Exec(context.Background(),
		`INSERT INTO promesa_pago_cxc (empresa_id, gestion_id, contrato_id, fecha_promesa, monto)
		 VALUES ($1::uuid,$2::uuid,$3::uuid,$4::date,1000)`,
		empresaID, gestionID, contratoID, fecha.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("crear promesa: %v", err)
	}
}
