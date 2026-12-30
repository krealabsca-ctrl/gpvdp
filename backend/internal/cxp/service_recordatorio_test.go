package cxp

// LA CORRIDA DE LOS RECORDATORIOS (17-dic-2026).
//
// Acá se protege lo que ninguna prueba de aritmética puede ver: que el proceso se pueda llamar
// cuatro veces al día —como lo hace el ticker— y la gente reciba UN correo.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/shared"
)

// mailerDeRecordatorios guarda lo que se mandó y puede fallar a pedido.
type mailerDeRecordatorios struct {
	sobres []shared.Sobre
	falla  error
}

func (m *mailerDeRecordatorios) EnviarConAdjunto(_ context.Context, _ string, s shared.Sobre) (string, string, error) {
	if m.falla != nil {
		return "smtp.local", "pagos@vdp.cr", m.falla
	}
	m.sobres = append(m.sobres, s)
	return "smtp.local", "pagos@vdp.cr", nil
}

const empresaRec = "11111111-2222-4333-8444-555555555555"

// servicioQueRecuerda arma el servicio con lo pendiente ya cargado.
func servicioQueRecuerda(pend []PendienteParaAvisar, mailer *mailerDeRecordatorios) (*Service, *fakeRepo) {
	repo := &fakeRepo{pendientesRecordar: pend}
	s := NewService(repo, nil, zap.NewNop())
	if mailer != nil {
		s.SetMailer(mailer)
	}
	return s, repo
}

// unMartes es un día cualquiera que NO es de resumen, para aislar los avisos puntuales.
func unMartes(t *testing.T) time.Time {
	t.Helper()
	d := fechaDePrueba(t, "2026-11-10") // martes
	if d.Weekday() != time.Tuesday {
		t.Fatalf("la fecha de prueba no es martes: %s", d.Weekday())
	}
	// A las 14:00 de Costa Rica: dentro de la ventana de oficina y lejos del cambio de día.
	return time.Date(2026, 11, 10, 14, 0, 0, 0, ZonaCR)
}

func TestLaSegundaCorridaDelDiaNoMandaNada(t *testing.T) {
	mailer := &mailerDeRecordatorios{}
	svc, _ := servicioQueRecuerda([]PendienteParaAvisar{pendienteDe(t, "Alquiler", "2026-11-13")}, mailer)
	ahora := unMartes(t)

	primera, err := svc.CorrerRecordatorios(context.Background(), empresaRec, ahora)
	if err != nil {
		t.Fatalf("primera corrida: %v", err)
	}
	if primera.Enviados != 1 {
		t.Fatalf("la primera corrida mandó %d correos, se esperaba 1", primera.Enviados)
	}

	// Seis horas después el ticker vuelve a despertar. ESTE es el caso: sin el candado, el mismo
	// recordatorio sale cuatro veces al día.
	segunda, err := svc.CorrerRecordatorios(context.Background(), empresaRec, ahora.Add(6*time.Hour))
	if err != nil {
		t.Fatalf("segunda corrida: %v", err)
	}
	if segunda.Enviados != 0 || segunda.Omitidos != 1 {
		t.Fatalf("la segunda corrida mandó %d y omitió %d; tenía que mandar 0 y omitir 1",
			segunda.Enviados, segunda.Omitidos)
	}
	if len(mailer.sobres) != 1 {
		t.Fatalf("salieron %d correos en total; tenía que salir 1", len(mailer.sobres))
	}
}

func TestSiElCorreoFallaQuedaEscritoYNoSeReintentaEseDia(t *testing.T) {
	mailer := &mailerDeRecordatorios{falla: errors.New("conexión rechazada")}
	svc, repo := servicioQueRecuerda([]PendienteParaAvisar{pendienteDe(t, "Alquiler", "2026-11-13")}, mailer)
	ahora := unMartes(t)

	res, err := svc.CorrerRecordatorios(context.Background(), empresaRec, ahora)
	if err != nil {
		t.Fatalf("la corrida no puede fallar entera por un correo: %v", err)
	}
	if res.Fallidos != 1 {
		t.Fatalf("fallidos = %d, se esperaba 1", res.Fallidos)
	}
	// El motivo queda escrito: un fallo que no se anota es un aviso que desaparece sin rastro.
	if len(repo.fallosAnotados) != 1 {
		t.Fatalf("no se anotó el fallo: %+v", repo.fallosAnotados)
	}
	for _, motivo := range repo.fallosAnotados {
		if !strings.Contains(motivo, "conexión rechazada") {
			t.Errorf("el motivo guardado no dice qué pasó: %q", motivo)
		}
	}

	// Y la reserva NO se libera: seis horas después no se reintenta. Un servidor de correo mal
	// configurado produciría si no cuatro intentos diarios indefinidamente.
	segunda, _ := svc.CorrerRecordatorios(context.Background(), empresaRec, ahora.Add(6*time.Hour))
	if segunda.Fallidos != 0 || segunda.Omitidos != 1 {
		t.Fatalf("se reintentó el mismo día: fallidos=%d omitidos=%d", segunda.Fallidos, segunda.Omitidos)
	}
}

func TestSinMailerSeAnotaQueElCorreoNoEstaConfigurado(t *testing.T) {
	svc, repo := servicioQueRecuerda([]PendienteParaAvisar{pendienteDe(t, "Alquiler", "2026-11-13")}, nil)

	res, err := svc.CorrerRecordatorios(context.Background(), empresaRec, unMartes(t))
	if err != nil {
		t.Fatalf("sin correo configurado la corrida no puede fallar: %v", err)
	}
	if res.Fallidos != 1 {
		t.Fatalf("fallidos = %d, se esperaba 1", res.Fallidos)
	}
	hallado := false
	for _, m := range repo.fallosAnotados {
		if strings.Contains(m, "no está configurado") {
			hallado = true
		}
	}
	if !hallado {
		t.Errorf("no se dijo que falta configurar el correo: %+v", repo.fallosAnotados)
	}
}

func TestElCorreoTraeLaListaConFechaYMonto(t *testing.T) {
	mailer := &mailerDeRecordatorios{}
	svc, _ := servicioQueRecuerda([]PendienteParaAvisar{pendienteDe(t, "Alquiler Oficina", "2026-11-13")}, mailer)

	if _, err := svc.CorrerRecordatorios(context.Background(), empresaRec, unMartes(t)); err != nil {
		t.Fatalf("corrida: %v", err)
	}
	if len(mailer.sobres) != 1 {
		t.Fatalf("salieron %d correos, se esperaba 1", len(mailer.sobres))
	}
	cuerpo := mailer.sobres[0].Cuerpo
	for _, quiere := range []string{"Alquiler Oficina", "13/11/2026", "Fernando"} {
		if !strings.Contains(cuerpo, quiere) {
			t.Errorf("el correo no dice %q:\n%s", quiere, cuerpo)
		}
	}
	if !strings.Contains(mailer.sobres[0].Asunto, "3 días") {
		t.Errorf("el asunto no dice de qué aviso se trata: %q", mailer.sobres[0].Asunto)
	}
}

func TestUnMontoVariableSeAnunciaComoAproximado(t *testing.T) {
	p := pendienteDe(t, "Electricidad", "2026-11-13")
	p.MontoTipo = "VARIABLE"
	a := AvisoDeRecordatorio{Clase: RecPorVencer, Nombre: "Fernando", Filas: []PendienteParaAvisar{p}}

	// Sin el «aprox.» alguien transfiere la cifra del correo en vez de mirar la factura.
	if lista := ValoresDelRecordatorio(a)["LISTA"]; !strings.Contains(lista, "aprox.") {
		t.Errorf("un monto variable se anunció como exacto: %q", lista)
	}
	p.MontoTipo = "FIJO"
	a.Filas = []PendienteParaAvisar{p}
	if lista := ValoresDelRecordatorio(a)["LISTA"]; strings.Contains(lista, "aprox.") {
		t.Errorf("un monto fijo no lleva «aprox.»: %q", lista)
	}
}

func TestLaNotaDelSuplenteSoloApareceParaElSuplente(t *testing.T) {
	filas := []PendienteParaAvisar{pendienteDe(t, "Alquiler", "2026-11-13")}

	delTitular := ValoresDelRecordatorio(AvisoDeRecordatorio{
		Clase: RecVencida, Nombre: "Fernando", Filas: filas})
	if delTitular["NOTA_SUPLENTE"] != "" {
		t.Errorf("al titular se le dijo que es suplente: %q", delTitular["NOTA_SUPLENTE"])
	}

	delSuplente := ValoresDelRecordatorio(AvisoDeRecordatorio{
		Clase: RecVencida, Nombre: "Ana", EsSuplente: true, Titular: "Fernando", Filas: filas})
	if !strings.Contains(delSuplente["NOTA_SUPLENTE"], "Fernando") {
		t.Errorf("al suplente no se le dijo de quién es la obligación: %q", delSuplente["NOTA_SUPLENTE"])
	}
	// Y el verbo cambia: «venció», no «vence».
	if !strings.Contains(delSuplente["LISTA"], "venció el") {
		t.Errorf("el aviso de vencida habla en presente: %q", delSuplente["LISTA"])
	}
}

func TestElDiaSeMidePorLaHoraDeCostaRica(t *testing.T) {
	// 05:00 UTC del 11 de noviembre es todavía el 10 en San José. Si el día se tomara del reloj
	// del servidor, el aviso de «vence en 3 días» se correría un día entero según dónde esté
	// instalado.
	enUTC := time.Date(2026, 11, 11, 5, 0, 0, 0, time.UTC)
	if hoy := HoyEnCR(enUTC); hoy.Format("2006-01-02") != "2026-11-10" {
		t.Errorf("HoyEnCR = %s, se esperaba 2026-11-10", hoy.Format("2006-01-02"))
	}
}
