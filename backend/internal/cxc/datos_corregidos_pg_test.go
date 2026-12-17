package cxc

// «Datos corregidos», el último indicador de 6.5. La Jefatura decidió el 14-dic que se midiera
// solo, sin pedirle al cobrador que declare nada.
//
// LO QUE MIDE Y LO QUE NO: que el teléfono o el correo CAMBIÓ después de una gestión marcada con
// dato malo. No que el dato nuevo sirva. Eso se eligió a sabiendas, y la pantalla lo rotula así.

import (
	"context"
	"testing"
	"time"
)

// El camino completo: marcar el dato como malo, cambiar el teléfono, y que cuente.
func TestElDatoCambiadoDespuesDeMarcarloCuenta(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()

	malo := resultadoConDatoMalo(t, repo, empresaID, "ERRADO")

	g := crearGestorDePrueba(t, repo, empresaID, "Depurador")
	arreglado := contratoDePrueba(t, repo, empresaID, "D-1", g)
	quedoIgual := contratoDePrueba(t, repo, empresaID, "D-2", g)

	gestionConResultado(t, repo, empresaID, arreglado, malo, hoy.AddDate(0, 0, -5))
	gestionConResultado(t, repo, empresaID, quedoIgual, malo, hoy.AddDate(0, 0, -5))

	// Solo a uno le cambian el teléfono. El disparador lo registra solo: nadie llama a nada.
	cambiarTelefono(t, repo, arreglado, "8888-0000")

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	f := buscarGestor(t, items, "Depurador")
	if f.DatosMarcados != 2 {
		t.Fatalf("datos marcados como malos = %d, se esperaba 2", f.DatosMarcados)
	}
	if f.DatosCambiados != 1 || f.PctDatosCorregidos != "50.0" {
		t.Errorf("cambiados = %d (%s %%), se esperaba 1 (50.0 %%)",
			f.DatosCambiados, f.PctDatosCorregidos)
	}
}

// El orden importa: un teléfono cambiado ANTES de la gestión no es una corrección de esa gestión.
// Sin esto, cualquier contrato tocado alguna vez contaría como arreglado para siempre.
func TestUnCambioAnteriorALaGestionNoCuenta(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()

	malo := resultadoConDatoMalo(t, repo, empresaID, "ERRADO")
	g := crearGestorDePrueba(t, repo, empresaID, "Orden")
	c := contratoDePrueba(t, repo, empresaID, "D-3", g)

	// Primero cambia el teléfono; DESPUÉS el gestor topa con un dato malo.
	cambiarTelefonoEn(t, repo, c, "8888-1111", hoy.AddDate(0, 0, -5))
	gestionConResultado(t, repo, empresaID, c, malo, hoy.AddDate(0, 0, -1))

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	f := buscarGestor(t, items, "Orden")
	if f.DatosMarcados != 1 {
		t.Fatalf("marcados = %d, se esperaba 1", f.DatosMarcados)
	}
	if f.DatosCambiados != 0 {
		t.Errorf("cambiados = %d: un cambio ANTERIOR a la gestión no arregla lo que la gestión encontró",
			f.DatosCambiados)
	}
}

// Una gestión normal (sin dato malo) no entra al denominador: el indicador habla de los datos que
// el gestor encontró malos, no de todas sus llamadas.
func TestSoloLasGestionesConDatoMaloEntranAlDenominador(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()

	bueno := resultadoDePrueba(t, repo, empresaID, "CONTESTA", true)
	g := crearGestorDePrueba(t, repo, empresaID, "Normal")
	c := contratoDePrueba(t, repo, empresaID, "D-4", g)
	gestionConResultado(t, repo, empresaID, c, bueno, hoy.AddDate(0, 0, -2))
	cambiarTelefono(t, repo, c, "8888-2222")

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if f := buscarGestor(t, items, "Normal"); f.DatosMarcados != 0 || f.DatosCambiados != 0 {
		t.Errorf("marcados=%d cambiados=%d; una gestión sin dato malo no debería contar",
			f.DatosMarcados, f.DatosCambiados)
	}
}

// El disparador no debe escribir cuando el valor NO cambia. Una importación que vuelve a traer el
// mismo teléfono reescribe la fila entera; si eso contara, bastaría reimportar para «corregir»
// toda la cartera.
func TestReescribirElMismoTelefonoNoEsUnCambio(t *testing.T) {
	ctx := context.Background()
	repo, empresaID := baseDeGestores(t)
	hoy := hoyCR()

	malo := resultadoConDatoMalo(t, repo, empresaID, "ERRADO")
	g := crearGestorDePrueba(t, repo, empresaID, "Reimporta")
	c := contratoDePrueba(t, repo, empresaID, "D-5", g)
	cambiarTelefonoEn(t, repo, c, "8888-3333", hoy.AddDate(0, 0, -5))
	gestionConResultado(t, repo, empresaID, c, malo, hoy.AddDate(0, 0, -1))

	// La «reimportación»: el mismo valor otra vez.
	cambiarTelefono(t, repo, c, "8888-3333")

	desde := hoy.AddDate(0, 0, -10).Format("2006-01-02")
	items, _, err := repo.ListarGestores(ctx, empresaID, desde, hoy.Format("2006-01-02"), 0, 30)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if f := buscarGestor(t, items, "Reimporta"); f.DatosCambiados != 0 {
		t.Errorf("cambiados=%d: reescribir el MISMO teléfono no es corregir nada", f.DatosCambiados)
	}
}

// --- helpers ---

func resultadoConDatoMalo(t *testing.T, r *pgRepository, empresaID, codigo string) string {
	t.Helper()
	var id string
	err := r.pool.QueryRow(context.Background(),
		`INSERT INTO cxc_resultado_gestion (empresa_id, codigo, etiqueta, es_contacto, dato_malo, orden)
		 VALUES ($1::uuid,$2,$2,false,true,1) RETURNING id::text`,
		empresaID, codigo).Scan(&id)
	if err != nil {
		t.Fatalf("crear resultado: %v", err)
	}
	return id
}

func cambiarTelefono(t *testing.T, r *pgRepository, contratoID, telefono string) {
	t.Helper()
	if _, err := r.pool.Exec(context.Background(),
		`UPDATE contrato_cxc SET telefonos = $2 WHERE id = $1::uuid`, contratoID, telefono); err != nil {
		t.Fatalf("cambiar teléfono: %v", err)
	}
}

// cambiarTelefonoEn cambia el teléfono y FECHA el cambio.
//
// Hace falta porque el disparador sella `cambiado_en` con now(), mientras las gestiones de prueba
// se fechan a la medianoche de hoy: sin fijar la hora, un cambio hecho «antes» en el código queda
// registrado después, y la prueba mediría el reloj en vez de la regla.
func cambiarTelefonoEn(t *testing.T, r *pgRepository, contratoID, telefono string, cuando time.Time) {
	t.Helper()
	cambiarTelefono(t, r, contratoID, telefono)
	if _, err := r.pool.Exec(context.Background(),
		`UPDATE cxc_cambio_contacto SET cambiado_en = $2::timestamptz
		  WHERE contrato_id = $1::uuid AND cambiado_en > now() - interval '1 minute'`,
		contratoID, cuando); err != nil {
		t.Fatalf("fechar el cambio: %v", err)
	}
}
