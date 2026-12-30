package cxp

// EL CALENDARIO DE LOS RECORDATORIOS (17-dic-2026).
//
// Lo que estos casos protegen no es «que salga un correo»: es a QUIÉN le llega y CUÁNTOS son.
// Un módulo de avisos se muere de dos maneras, y las dos son silenciosas:
//
//   · manda de más —ocho correos por ocho obligaciones, o copia al suplente por algo que va en
//     fecha— y la gente arma una regla de bandeja que se lleva también el aviso que importaba;
//   · manda de menos —se olvida del suplente justo cuando el titular no está— y el módulo no
//     sirve para lo único que lo justifica.

import (
	"testing"
	"time"
)

// pendienteDe arma una fila con titular y suplente con correo.
func pendienteDe(t *testing.T, nombre, vence string) PendienteParaAvisar {
	t.Helper()
	return PendienteParaAvisar{
		PeriodoID: "per-" + nombre, Nombre: nombre, Contraparte: "Arrendante S.A.",
		VenceEn: fechaDePrueba(t, vence), MontoEsperado: "850000.00", Moneda: "CRC", MontoTipo: "FIJO",
		TitularID: "u-titular", TitularNombre: "Fernando", TitularEmail: "fernando@vdp.cr",
		SuplenteID: "u-suplente", SuplenteNombre: "Ana", SuplenteEmail: "ana@vdp.cr",
	}
}

func TestTresDiasAntesSoloLeLlegaAlTitular(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-10")
	avisos, _ := AvisosDelDia(hoy, []PendienteParaAvisar{pendienteDe(t, "Alquiler", "2026-11-13")}, false)

	if len(avisos) != 1 {
		t.Fatalf("se esperaba 1 aviso, salieron %d", len(avisos))
	}
	if avisos[0].Clase != RecPorVencer {
		t.Errorf("clase = %q, se esperaba %q", avisos[0].Clase, RecPorVencer)
	}
	if avisos[0].Email != "fernando@vdp.cr" {
		t.Errorf("le llegó a %q, tenía que llegarle al titular", avisos[0].Email)
	}
}

func TestElDiaDespuesLeLlegaAlTitularYAlSuplente(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-14")
	avisos, _ := AvisosDelDia(hoy, []PendienteParaAvisar{pendienteDe(t, "Alquiler", "2026-11-13")}, false)

	if len(avisos) != 2 {
		t.Fatalf("se esperaban 2 avisos (titular y suplente), salieron %d", len(avisos))
	}
	var suplente *AvisoDeRecordatorio
	for i := range avisos {
		if avisos[i].Clase != RecVencida {
			t.Fatalf("clase = %q, se esperaba %q", avisos[i].Clase, RecVencida)
		}
		if avisos[i].EsSuplente {
			suplente = &avisos[i]
		}
	}
	if suplente == nil {
		t.Fatal("el suplente no recibió el aviso; es justo para esto que existe")
	}
	// Al suplente hay que decirle DE QUIÉN es la obligación: sin eso recibe una lista de cosas
	// que no reconoce como suyas y la ignora.
	if suplente.Titular != "Fernando" {
		t.Errorf("el aviso al suplente no nombra al titular (Titular=%q)", suplente.Titular)
	}
}

func TestUnVencimientoLejanoNoGeneraNada(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-10")
	// A cinco días no toca: ni el aviso de tres ni el del día después.
	avisos, sin := AvisosDelDia(hoy, []PendienteParaAvisar{pendienteDe(t, "Póliza", "2026-11-15")}, false)
	if len(avisos) != 0 || len(sin) != 0 {
		t.Fatalf("no tenía que salir nada: %d avisos, %d sin correo", len(avisos), len(sin))
	}
}

func TestOchoObligacionesSonUnSoloCorreo(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-10")
	var pend []PendienteParaAvisar
	for _, n := range []string{"Alquiler", "Póliza", "Agua", "Luz", "Internet", "Seguridad", "Limpieza", "Contador"} {
		pend = append(pend, pendienteDe(t, n, "2026-11-13"))
	}
	avisos, _ := AvisosDelDia(hoy, pend, false)

	// ESTE es el caso que mata al módulo si sale mal. Ocho correos a la misma persona el mismo
	// día es lo que hace que al noveno los mande a una carpeta que no abre.
	if len(avisos) != 1 {
		t.Fatalf("ocho obligaciones produjeron %d correos; tenía que ser 1", len(avisos))
	}
	if len(avisos[0].Filas) != 8 {
		t.Errorf("el correo trae %d obligaciones, se esperaban 8", len(avisos[0].Filas))
	}
}

func TestDentroDelCorreoVencePrimeroVaPrimero(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-02")
	pend := []PendienteParaAvisar{
		pendienteDe(t, "Tarde", "2026-11-28"),
		pendienteDe(t, "Temprano", "2026-11-05"),
		pendienteDe(t, "Medio", "2026-11-15"),
	}
	avisos, _ := AvisosDelDia(hoy, pend, true) // el resumen las lleva todas

	// El mismo día pueden convivir el resumen y un aviso puntual —«Temprano» vence justo dentro
	// de tres días— y son dos correos distintos a propósito: uno es el panorama y el otro es
	// «esto se le viene encima».
	var resumen *AvisoDeRecordatorio
	for i := range avisos {
		if avisos[i].Clase == RecSemanal {
			resumen = &avisos[i]
		}
	}
	if resumen == nil {
		t.Fatalf("no salió el resumen: %+v", avisos)
	}
	if len(resumen.Filas) != 3 {
		t.Fatalf("el resumen trae %d obligaciones, se esperaban 3", len(resumen.Filas))
	}
	quiere := []string{"Temprano", "Medio", "Tarde"}
	for i, q := range quiere {
		if resumen.Filas[i].Nombre != q {
			t.Fatalf("fila %d = %q, se esperaba %q (el orden es el de atender)", i, resumen.Filas[i].Nombre, q)
		}
	}
}

func TestSinCorreoNoSeMandaPeroSeDice(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-10")
	p := pendienteDe(t, "Alquiler", "2026-11-13")
	p.TitularEmail = "" // la ficha no tiene correo, o la persona está inactiva
	avisos, sin := AvisosDelDia(hoy, []PendienteParaAvisar{p}, false)

	if len(avisos) != 0 {
		t.Fatalf("no había a dónde mandarlo y salieron %d avisos", len(avisos))
	}
	// Que no salga NO puede ser silencioso: un recordatorio que nunca se manda es
	// indistinguible de uno que no hacía falta.
	if len(sin) != 1 || sin[0].Nombre != "Fernando" || sin[0].Cuantas != 1 {
		t.Fatalf("no quedó constancia de quién se quedó sin aviso: %+v", sin)
	}
}

func TestSinTitularNoSeInventaDestinatario(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-10")
	p := pendienteDe(t, "Alquiler", "2026-11-13")
	p.TitularID, p.TitularNombre, p.TitularEmail = "", "", ""
	avisos, sin := AvisosDelDia(hoy, []PendienteParaAvisar{p}, false)

	// Una responsabilidad sin dueño es un problema que denuncia la PANTALLA. Mandarle el aviso a
	// alguien «por si acaso» convierte a esa persona en responsable sin que nadie lo decidiera.
	if len(avisos) != 0 || len(sin) != 0 {
		t.Fatalf("sin titular no se le escribe a nadie: %d avisos, %d sin correo", len(avisos), len(sin))
	}
}

func TestElResumenSoloSaleElDiaDelResumen(t *testing.T) {
	hoy := fechaDePrueba(t, "2026-11-18")
	pend := []PendienteParaAvisar{pendienteDe(t, "Alquiler", "2026-11-28")}

	if avisos, _ := AvisosDelDia(hoy, pend, false); len(avisos) != 0 {
		t.Fatalf("no era día de resumen y salieron %d avisos", len(avisos))
	}
	avisos, _ := AvisosDelDia(hoy, pend, true)
	if len(avisos) != 1 || avisos[0].Clase != RecSemanal {
		t.Fatalf("el resumen no salió: %+v", avisos)
	}
}

// ── El día del resumen ───────────────────────────────────────────────────────────────────────

func TestElResumenSaleElLunes(t *testing.T) {
	cal := calendarioDePrueba()
	if !EsDiaDeResumenSemanal(cal, fechaDePrueba(t, "2026-11-16")) { // lunes hábil
		t.Error("el lunes hábil tenía que ser día de resumen")
	}
	if EsDiaDeResumenSemanal(cal, fechaDePrueba(t, "2026-11-17")) { // martes
		t.Error("el martes no es día de resumen: ya salió el lunes")
	}
}

func TestSiElLunesEsFeriadoElResumenSaleElMartes(t *testing.T) {
	// El 2 de agosto de 2027 cae lunes. Se arma un calendario propio porque el compartido no
	// tiene ningún feriado en lunes, y este es el caso que justifica mirar el calendario en vez
	// de mandar «los lunes»: el resumen llegaría a una oficina cerrada.
	cal := NuevoCalendarioHabil([]Feriado{
		{Fecha: "2027-08-02", Nombre: "Virgen de los Ángeles", Bancario: true},
	}, []int{2027})
	lunes := fechaDePrueba(t, "2027-08-02")
	if lunes.Weekday() != time.Monday {
		t.Fatalf("la fecha de prueba no es lunes: %s", lunes.Weekday())
	}
	if EsDiaDeResumenSemanal(cal, lunes) {
		t.Error("un lunes feriado no puede ser día de resumen: la oficina está cerrada")
	}
	if !EsDiaDeResumenSemanal(cal, lunes.AddDate(0, 0, 1)) {
		t.Error("si el lunes es feriado, el resumen tiene que salir el martes")
	}
}

func TestSinCalendarioDelAnioElResumenSeCaeAlLunes(t *testing.T) {
	cal := calendarioDePrueba()
	// 2031 no está cargado: no se puede saber si ese lunes es feriado, así que se usa lo único
	// que se sabe sin inventar nada —que es lunes—.
	lunes2031 := fechaDePrueba(t, "2031-01-06")
	if lunes2031.Weekday() != time.Monday {
		t.Fatalf("la fecha de prueba no es lunes: %s", lunes2031.Weekday())
	}
	if !EsDiaDeResumenSemanal(cal, lunes2031) {
		t.Error("sin calendario del año, el resumen sale el lunes")
	}
	if EsDiaDeResumenSemanal(cal, lunes2031.AddDate(0, 0, 1)) {
		t.Error("sin calendario del año, el martes no es día de resumen")
	}
}

func TestElDomingoPerteneceAsuPropiaSemana(t *testing.T) {
	// Go numera el domingo como 0, así que una resta ingenua lo pone a -1 días de «su» lunes y
	// lo manda a la semana que viene. 2026-11-22 es domingo.
	if d := diasDesdeElLunes(fechaDePrueba(t, "2026-11-22")); d != 6 {
		t.Errorf("el domingo está a %d días de su lunes, se esperaba 6", d)
	}
	if d := diasDesdeElLunes(fechaDePrueba(t, "2026-11-16")); d != 0 {
		t.Errorf("el lunes está a %d días de sí mismo, se esperaba 0", d)
	}
}
