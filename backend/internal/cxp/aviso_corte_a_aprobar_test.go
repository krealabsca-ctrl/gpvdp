package cxp

// EL AVISO A LA GERENCIA DE QUE HAY UN CORTE ESPERANDO (7-dic-2026).
//
// Lo que estos casos protegen es, antes que nada, que EL CORTE SIGA MANDÁNDOSE cuando el aviso no
// sale. El aviso corre después de la transición y es lo último que pasa; si pudiera tumbarla, una
// caída del servidor de correo se convertiría en una caída del proceso de pago.
//
// Y al revés: que cuando no sale, SE DIGA. Hoy la base no tiene ni un usuario activo con
// `cxp.aprobar_lote`, así que el primer «mandar a aprobar» de verdad le va a avisar a nadie.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/plantillas"
	"github.com/gpvdp/erp/internal/shared"
)

// mailerDelAviso falla para las direcciones que se le nombren y entrega las demás: así se puede
// probar el conteo PARCIAL, que es el único que no se puede imitar con un mailer que falla entero.
type mailerDelAviso struct {
	sobres    []shared.Sobre
	fallaPara map[string]bool
	falla     error
}

func (m *mailerDelAviso) EnviarConAdjunto(_ context.Context, _ string, sobre shared.Sobre) (string, string, error) {
	if m.falla != nil {
		return "", "", m.falla
	}
	if m.fallaPara[sobre.Para] {
		return "smtp.local", "pagos@valledepaz.cr", errors.New("buzón lleno")
	}
	m.sobres = append(m.sobres, sobre)
	return "smtp.local", "pagos@valledepaz.cr", nil
}

const loteDelAviso = "a0a0a0a0-b1b1-4c1c-8d1d-e1e1e1e1e1e1"

// servicioQueAvisa arma el servicio con un corte ya listo para mandar y a quién avisarle.
func servicioQueAvisa(destinos []UsuarioRef, mailer *mailerDelAviso) (*Service, *fakeRepo) {
	repo := &fakeRepo{
		aprobadoresFake: destinos,
		// `lotesFake` es de donde `lotePorID` saca el corte DESPUÉS de moverlo; sin esto el
		// servicio contesta «no se encontró el lote» y nunca se llega al aviso.
		lotesFake: []LotePago{{
			ID: loteDelAviso, Numero: 248, FechaCorte: "2026-12-11", Estado: LoteEnAprobacion,
			Cantidad: 32, TotalCRC: "15879378.90", ModoPago: ModoProveedor,
			EnviadoAprobacionPor: "Fernando Rodríguez",
		}},
	}
	s := NewService(repo, nil, zap.NewNop())
	s.SetMailer(mailer)
	return s, repo
}

func reporteDelCorte() ReporteLote {
	return ReporteLote{
		LoteID: loteDelAviso, LoteNumero: 248, FechaCorte: "2026-12-11",
		ModoPago: ModoProveedor, Facturas: 32, Transferencias: 24,
		Totales: []TotalDelCorte{{Moneda: "CRC", Total: "15879378.90"}},
	}
}

// ── EL TEXTO ────────────────────────────────────────────────────────────────────────────────

// NO QUEDA NINGUNA VARIABLE SIN LLENAR. Es la falla que no se ve al escribir la plantilla: se
// nombra `[TOTAL]` en el cuerpo y se olvida ponerlo en el mapa, y el correo sale con el corchete
// impreso. Se recorre el texto de fábrica entero, asunto incluido.
func TestElAvisoDelCorteNoDejaVariablesSinLlenar(t *testing.T) {
	tipo, ok := plantillas.TipoPorClave(plantillas.ClaveCxPCorteAAprobar)
	if !ok {
		t.Fatalf("la plantilla %s no está en el catálogo: no se puede editar desde Configuración", plantillas.ClaveCxPCorteAAprobar)
	}
	valores := ValoresDelCorteAAprobar(
		LotePago{Numero: 248, FechaCorte: "2026-12-11"}, reporteDelCorte(), "Fernando Rodríguez")
	// NOMBRE_EMPRESA y ANIO los pone el servicio de plantillas, no este mapa.
	valores["NOMBRE_EMPRESA"] = "Valle de Paz"
	valores["ANIO"] = "2026"

	for _, texto := range []string{tipo.AsuntoDefault, tipo.CuerpoDefault} {
		salida := plantillas.Render(texto, valores)
		if strings.Contains(salida, "[") {
			t.Errorf("quedó una variable sin llenar en el correo:\n%s", salida)
		}
	}
	// Y toda variable declarada tiene que servir para algo: una declarada y no usada le ofrece a
	// quien redacta un `[VARIABLE]` que al pegarla saldría vacía.
	cuerpoYAsunto := tipo.AsuntoDefault + "\n" + tipo.CuerpoDefault
	for _, v := range tipo.Variables {
		if !strings.Contains(cuerpoYAsunto, "["+v.Nombre+"]") {
			continue // puede estar solo a disposición de quien edite el texto
		}
		if _, hay := valores[v.Nombre]; !hay {
			t.Errorf("la plantilla usa [%s] y nadie lo llena", v.Nombre)
		}
	}
}

// LAS CIFRAS VAN COMO LAS LEE UNA PERSONA. Un correo que dice «15879378.90» y «2026-12-11» obliga
// a quien lo recibe a traducir dos veces antes de poder decidir.
func TestElAvisoDelCorteTraeLasCifrasParaLeer(t *testing.T) {
	valores := ValoresDelCorteAAprobar(
		LotePago{Numero: 248, FechaCorte: "2026-12-11"}, reporteDelCorte(), "Fernando Rodríguez")

	if valores["FECHA_CORTE"] != "11/12/2026" {
		t.Errorf("FECHA_CORTE = %q; se esperaba 11/12/2026", valores["FECHA_CORTE"])
	}
	if !strings.Contains(valores["TOTAL"], "₡") {
		t.Errorf("TOTAL = %q: sin el símbolo nadie sabe si son colones o dólares", valores["TOTAL"])
	}
	if strings.Contains(valores["TOTAL"], "15879378.90") {
		t.Errorf("TOTAL = %q: salió el número crudo de la base", valores["TOTAL"])
	}
	if valores["FACTURAS"] != "32" || valores["TRANSFERENCIAS"] != "24" {
		t.Errorf("facturas/transferencias = %s/%s; se esperaba 32/24",
			valores["FACTURAS"], valores["TRANSFERENCIAS"])
	}
	if valores["NUMERO_CORTE"] != "248" {
		t.Errorf("NUMERO_CORTE = %q", valores["NUMERO_CORTE"])
	}
}

// Una fecha que no parsea sale tal cual: un aviso con la fecha en otro formato se entiende; uno
// con la fecha en blanco, no.
func TestUnaFechaRaraNoBorraLaFechaDelAviso(t *testing.T) {
	for _, cruda := range []string{"", "11 de diciembre", "2026-12-11T00:00:00Z"} {
		if got := fechaLegible(cruda); got != cruda {
			t.Errorf("fechaLegible(%q) = %q; se esperaba que saliera igual", cruda, got)
		}
	}
}

// ── EL ENVÍO ────────────────────────────────────────────────────────────────────────────────

// EL CAMINO NORMAL: le llega a todos los que pueden aprobar, y se dice a cuántos.
func TestMandarElCorteALaGerenciaLeAvisaAQuienPuedeAprobar(t *testing.T) {
	mailer := &mailerDelAviso{}
	svc, _ := servicioQueAvisa([]UsuarioRef{
		{ID: "u1", Nombre: "Ana Rojas", Email: "ana@valledepazcr.com"},
		{ID: "u2", Nombre: "Luis Mora", Email: "luis@valledepazcr.com"},
	}, mailer)

	lote, avisados, err := svc.MandarLoteAAprobar(context.Background(), "emp", loteDelAviso, "u9")
	if err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if lote.Estado != LoteEnAprobacion {
		t.Errorf("el corte quedó en %s", lote.Estado)
	}
	if avisados != 2 {
		t.Fatalf("avisados = %d; se esperaba 2", avisados)
	}
	if len(mailer.sobres) != 2 {
		t.Fatalf("salieron %d correo(s)", len(mailer.sobres))
	}
	for _, s := range mailer.sobres {
		if s.Asunto == "" || s.Cuerpo == "" {
			t.Errorf("sobre vacío para %s", s.Para)
		}
		if !strings.Contains(s.Asunto, "248") {
			t.Errorf("el asunto no nombra el corte: %q", s.Asunto)
		}
		if !strings.Contains(s.Cuerpo, "Fernando Rodríguez") {
			t.Errorf("el cuerpo no dice quién lo mandó:\n%s", s.Cuerpo)
		}
	}
	if mailer.sobres[0].Para != "ana@valledepazcr.com" || mailer.sobres[1].Para != "luis@valledepazcr.com" {
		t.Errorf("destinatarios = %s, %s", mailer.sobres[0].Para, mailer.sobres[1].Para)
	}
}

// LO QUE VA A PASAR HOY: nadie activo tiene el permiso. El corte TIENE que quedar mandado igual,
// y el número tiene que decir que no se le avisó a nadie.
func TestElCorteSeMandaAunqueNoHayaAQuienAvisarle(t *testing.T) {
	mailer := &mailerDelAviso{}
	svc, _ := servicioQueAvisa(nil, mailer)

	lote, avisados, err := svc.MandarLoteAAprobar(context.Background(), "emp", loteDelAviso, "u9")
	if err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if lote.Estado != LoteEnAprobacion {
		t.Errorf("el corte NO quedó mandado por no haber a quién avisarle: %s", lote.Estado)
	}
	if avisados != 0 {
		t.Errorf("avisados = %d; no había a quién", avisados)
	}
	if len(mailer.sobres) != 0 {
		t.Errorf("salieron %d correo(s) sin destinatarios", len(mailer.sobres))
	}
}

// UNA CAÍDA DEL CORREO NO ES UNA CAÍDA DEL PROCESO DE PAGO. El corte ya cambió de estado cuando
// esto corre: devolver error dejaría a quien lo mandó creyendo que no se mandó.
func TestElCorteSeMandaAunqueElCorreoEsteCaido(t *testing.T) {
	mailer := &mailerDelAviso{falla: errors.New("connection refused")}
	svc, _ := servicioQueAvisa([]UsuarioRef{{ID: "u1", Nombre: "Ana", Email: "ana@valledepazcr.com"}}, mailer)

	lote, avisados, err := svc.MandarLoteAAprobar(context.Background(), "emp", loteDelAviso, "u9")
	if err != nil {
		t.Fatalf("el correo caído tumbó el envío del corte: %v", err)
	}
	if lote.Estado != LoteEnAprobacion {
		t.Errorf("el corte quedó en %s", lote.Estado)
	}
	if avisados != 0 {
		t.Errorf("avisados = %d; ningún correo salió", avisados)
	}
}

// Y SI NO SE PUEDE BUSCAR A QUIÉN AVISARLE, tampoco: el corte sale mandado con 0 avisados.
func TestUnaFallaBuscandoAprobadoresNoTumbaElEnvioDelCorte(t *testing.T) {
	mailer := &mailerDelAviso{}
	svc, repo := servicioQueAvisa(nil, mailer)
	repo.errAprobadores = errors.New("la base no contesta")

	lote, avisados, err := svc.MandarLoteAAprobar(context.Background(), "emp", loteDelAviso, "u9")
	if err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if lote.Estado != LoteEnAprobacion || avisados != 0 {
		t.Errorf("lote %s, avisados %d", lote.Estado, avisados)
	}
}

// SE CUENTAN LOS QUE SALIERON, NO LOS QUE SE INTENTARON. Con dos destinatarios y uno que rebota,
// decir «2» sería peor que no decir nada: tesorería daría por avisado a quien no se enteró.
// EL QUE REBOTA VA PRIMERO A PROPÓSITO. Con el que falla de último, cambiar el `continue` por un
// `break` no se nota —no queda nadie después— y la prueba pasa igual. Puesto primero, un `break`
// deja sin aviso a quien venía atrás y el conteo cae a 0: es la única forma de que este caso
// pruebe las dos cosas, el conteo Y que la cola siga.
func TestSeCuentanSoloLosAvisosQueSalieron(t *testing.T) {
	mailer := &mailerDelAviso{fallaPara: map[string]bool{"luis@valledepazcr.com": true}}
	svc, _ := servicioQueAvisa([]UsuarioRef{
		{ID: "u2", Nombre: "Luis Mora", Email: "luis@valledepazcr.com"},
		{ID: "u1", Nombre: "Ana Rojas", Email: "ana@valledepazcr.com"},
	}, mailer)

	_, avisados, err := svc.MandarLoteAAprobar(context.Background(), "emp", loteDelAviso, "u9")
	if err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if avisados != 1 {
		t.Fatalf("avisados = %d; de los dos, uno rebotó y al otro le tenía que llegar", avisados)
	}
	if len(mailer.sobres) != 1 || mailer.sobres[0].Para != "ana@valledepazcr.com" {
		t.Errorf("sobres entregados = %+v", mailer.sobres)
	}
}

// EL REPORTE ES PARA LAS CIFRAS, NO UNA CONDICIÓN. Si no se puede armar, el aviso sale igual: un
// correo sin el total es peor que uno completo, y mucho mejor que ninguno.
func TestElAvisoSaleAunqueNoSePuedaArmarElDetalleDelCorte(t *testing.T) {
	mailer := &mailerDelAviso{}
	svc, repo := servicioQueAvisa([]UsuarioRef{{ID: "u1", Nombre: "Ana", Email: "ana@valledepazcr.com"}}, mailer)
	repo.errLote = errors.New("la base no contesta") // rompe ReporteDeLote, no lotePorID

	_, avisados, err := svc.MandarLoteAAprobar(context.Background(), "emp", loteDelAviso, "u9")
	if err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if avisados != 1 {
		t.Fatalf("avisados = %d; el detalle falló pero el aviso tenía que salir", avisados)
	}
	if !strings.Contains(mailer.sobres[0].Asunto, "248") {
		t.Errorf("el asunto perdió el número del corte: %q", mailer.sobres[0].Asunto)
	}
}

// SIN MAILER CONFIGURADO no se avisa y no se rompe nada: es como corre la batería y como puede
// correr una instalación que todavía no configuró su buzón.
func TestSinMailerElCorteSeMandaIgual(t *testing.T) {
	repo := &fakeRepo{
		aprobadoresFake: []UsuarioRef{{ID: "u1", Nombre: "Ana", Email: "ana@valledepazcr.com"}},
		lotesFake:       []LotePago{{ID: loteDelAviso, Numero: 248, Estado: LoteEnAprobacion}},
	}
	svc := NewService(repo, nil, zap.NewNop())

	lote, avisados, err := svc.MandarLoteAAprobar(context.Background(), "emp", loteDelAviso, "u9")
	if err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if lote.Estado != LoteEnAprobacion || avisados != 0 {
		t.Errorf("lote %s, avisados %d", lote.Estado, avisados)
	}
}
