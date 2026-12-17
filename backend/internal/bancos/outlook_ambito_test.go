package bancos

// El outlook recortado a un área o a una gerencia. Lo que se prueba acá no es el filtro —eso es
// SQL— sino las tres cosas que cambian de significado al recortar: que el ingreso deja de existir
// (no que valga cero), que un mes sin gasto del área no es un mes sin cargar, y que los avisos
// dejan de hablar de resultado para hablar de gasto.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func cargados(periodos ...string) map[string]bool {
	m := map[string]bool{}
	for _, p := range periodos {
		m[p] = true
	}
	return m
}

func TestUnAreaNoTieneIngreso(t *testing.T) {
	hoy := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	reales := map[string][2]decimal.Decimal{
		"2026-01": par("0", "500"),
		"2026-02": par("0", "500"),
		"2026-03": par("0", "500"),
	}
	rec := &RecorteOutlook{Nombre: "Mercadeo", MesCargado: cargados("2026-01", "2026-02", "2026-03")}
	o := ConstruirOutlook(hoy, 2026, reales, map[string][2]decimal.Decimal{}, nil, rec)

	if !o.SoloGasto {
		t.Error("un outlook de área tiene que declararse de solo gasto: si no, la pantalla resta cero menos el gasto y el área cierra en pérdida por lo que gastó")
	}
	if o.Ambito != "Mercadeo" {
		t.Errorf("el recorte tiene que decir qué se está mirando, no %q", o.Ambito)
	}
}

func TestElTotalDeLaEmpresaNoSeDeclaraDeSoloGasto(t *testing.T) {
	hoy := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	o := ConstruirOutlook(hoy, 2026, map[string][2]decimal.Decimal{"2026-01": par("1000", "400")},
		map[string][2]decimal.Decimal{}, nil, nil)
	if o.SoloGasto || o.Ambito != "" {
		t.Errorf("sin recorte el outlook es el de siempre: solo_gasto=%v ambito=%q", o.SoloGasto, o.Ambito)
	}
}

// LA PRUEBA QUE IMPORTA. Un área puede pasar un mes sin gastar, y eso es un hecho del negocio.
// Tratarlo como «mes sin cargar» lo saca del promedio y el ritmo del área sale inflado.
func TestUnMesSinGastoDelAreaNoEsUnMesSinCargar(t *testing.T) {
	hoy := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	// El área gastó 900 en enero y nada en febrero y marzo. La empresa sí movió los tres meses.
	reales := map[string][2]decimal.Decimal{"2026-01": par("0", "900")}
	rec := &RecorteOutlook{Nombre: "Mercadeo", MesCargado: cargados("2026-01", "2026-02", "2026-03")}
	o := ConstruirOutlook(hoy, 2026, reales, map[string][2]decimal.Decimal{}, nil, rec)

	if o.MesesCerradosSinDatos != 0 {
		t.Errorf("la empresa cargó los tres meses, así que ninguno está sin datos; salieron %d", o.MesesCerradosSinDatos)
	}
	// El ritmo tiene que dividir entre TRES meses (300 por mes × 8 futuros = 2400), no entre uno.
	// Dividiendo entre uno daría 900 × 8 = 7200: el área se vería proyectada al triple.
	gasto, err := decimal.NewFromString(o.Ritmo.Gasto)
	if err != nil {
		t.Fatalf("gasto del ritmo ilegible: %v", err)
	}
	// base = 900 cerrado + 0 del mes en curso; futuro = (900/3) × 8 = 2400.
	if !gasto.Equal(decimal.NewFromInt(3300)) {
		t.Errorf("el ritmo del área se calculó sobre los meses equivocados: %s (se esperaba 3300)", gasto)
	}
}

func TestUnMesQueNadieCargoSiEsUnMesSinDatos(t *testing.T) {
	hoy := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	reales := map[string][2]decimal.Decimal{"2026-01": par("0", "900")}
	// La empresa solo tiene cargado enero: febrero y marzo no existen para nadie.
	rec := &RecorteOutlook{Nombre: "Mercadeo", MesCargado: cargados("2026-01")}
	o := ConstruirOutlook(hoy, 2026, reales, map[string][2]decimal.Decimal{}, nil, rec)

	if o.MesesCerradosSinDatos != 2 {
		t.Errorf("febrero y marzo no los cargó nadie: tendrían que contarse como sin datos, salieron %d", o.MesesCerradosSinDatos)
	}
}

func TestElAvisoDeLaBrechaHablaDeGastoEnUnArea(t *testing.T) {
	hoy := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	// Gasta 900 por mes cerrado; el presupuesto de los meses que faltan es mucho menor.
	reales := map[string][2]decimal.Decimal{
		"2026-01": par("0", "900"), "2026-02": par("0", "900"), "2026-03": par("0", "900"),
	}
	metas := map[string][2]decimal.Decimal{}
	for _, p := range []string{"2026-05", "2026-06", "2026-07", "2026-08", "2026-09", "2026-10", "2026-11", "2026-12"} {
		metas[p] = par("0", "100")
	}
	rec := &RecorteOutlook{Nombre: "Mercadeo", MesCargado: cargados("2026-01", "2026-02", "2026-03")}
	o := ConstruirOutlook(hoy, 2026, reales, metas, nil, rec)

	var brecha string
	for _, a := range o.Avisos {
		if strings.Contains(a, "Al ritmo actual") {
			brecha = a
		}
	}
	// Con el texto del total, el área que MÁS se pasa sería la más felicitada («la meta quedó corta»).
	if !strings.Contains(brecha, "gastando MÁS de lo presupuestado") {
		t.Errorf("el área se va a pasar del presupuesto y el aviso no lo dice: %q", brecha)
	}
	if strings.Contains(brecha, "la meta quedó corta") {
		t.Errorf("el aviso del total felicita al área que más se pasa: %q", brecha)
	}
}

func TestElAvisoDelTotalNoCambia(t *testing.T) {
	hoy := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	reales := map[string][2]decimal.Decimal{
		"2026-01": par("1000", "100"), "2026-02": par("1000", "100"), "2026-03": par("1000", "100"),
	}
	metas := map[string][2]decimal.Decimal{}
	for _, p := range []string{"2026-05", "2026-06", "2026-07", "2026-08", "2026-09", "2026-10", "2026-11", "2026-12"} {
		metas[p] = par("100", "0")
	}
	o := ConstruirOutlook(hoy, 2026, reales, metas, nil, nil)
	var brecha string
	for _, a := range o.Avisos {
		if strings.Contains(a, "Al ritmo actual") {
			brecha = a
		}
	}
	if !strings.Contains(brecha, "POR ENCIMA del plan") {
		t.Errorf("sin recorte el aviso sigue hablando de cierre: %q", brecha)
	}
}

// ── El servicio ─────────────────────────────────────────────────────────────────────────────

func TestElServicioPideLosNumerosDelAreaYLosDeLaEmpresa(t *testing.T) {
	repo := &fakeRepo{
		nombreAmbito:     "Mercadeo",
		realPorMes:       map[string][2]decimal.Decimal{"2026-01": par("5000", "2000")},
		realPorMesAmbito: map[string][2]decimal.Decimal{"2026-01": par("0", "900")},
	}
	svc := NewService(repo, nil, nil, false)

	o, err := svc.Outlook(context.Background(), "e1", 2026, AmbitoOutlook{DepartamentoID: "d1"})
	if err != nil {
		t.Fatalf("outlook de área: %v", err)
	}
	if !o.SoloGasto || o.Ambito != "Mercadeo" {
		t.Errorf("el recorte no llegó a la respuesta: solo_gasto=%v ambito=%q", o.SoloGasto, o.Ambito)
	}
	// Dos pasadas: la del área y la de la empresa entera. La segunda es la única forma de saber
	// qué meses están cargados; sin ella el ritmo del área sale inflado.
	if len(repo.ambitosPedidos) != 2 {
		t.Fatalf("se esperaban dos consultas de reales (área y empresa), hubo %d", len(repo.ambitosPedidos))
	}
	if !repo.ambitosPedidos[0].Hay() || repo.ambitosPedidos[1].Hay() {
		t.Errorf("la primera consulta va recortada y la segunda no: %+v", repo.ambitosPedidos)
	}
}

func TestSinRecorteElServicioConsultaUnaSolaVez(t *testing.T) {
	repo := &fakeRepo{realPorMes: map[string][2]decimal.Decimal{"2026-01": par("5000", "2000")}}
	svc := NewService(repo, nil, nil, false)

	if _, err := svc.Outlook(context.Background(), "e1", 2026, AmbitoOutlook{}); err != nil {
		t.Fatalf("outlook: %v", err)
	}
	if len(repo.ambitosPedidos) != 1 {
		t.Errorf("sin recorte sobra la segunda pasada: %d consultas", len(repo.ambitosPedidos))
	}
}

// UN RECORTE QUE NO EXISTE SE RECHAZA. Si cayera al total, un jefe de área vería el gasto de
// todas las demás creyendo que mira el suyo.
func TestUnAreaDeOtraEmpresaSeRechaza(t *testing.T) {
	repo := &fakeRepo{nombreAmbito: "", realPorMes: map[string][2]decimal.Decimal{}}
	svc := NewService(repo, nil, nil, false)

	_, err := svc.Outlook(context.Background(), "e1", 2026, AmbitoOutlook{DepartamentoID: "de-otra-empresa"})
	if !errors.Is(err, ErrAmbitoDesconocido) {
		t.Errorf("un área que no es de la empresa tiene que rechazarse, no caer al total: %v", err)
	}
}
