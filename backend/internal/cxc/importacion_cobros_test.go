package cxc

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestLeerCobrosDelArchivoReal(t *testing.T) {
	t.Parallel()
	g := gridDeTestdata(t, "pagos_muestra.csv")
	// 1 encabezado + 11 pagos.
	if len(g) != 12 {
		t.Fatalf("filas del grid = %d, se esperaban 12", len(g))
	}
	filas, err := LeerCobros(HojaDe(g), ReglasCobros{CobroMaximo: decimal.NewFromInt(1000000)})
	if err != nil {
		t.Fatalf("LeerCobros: %v", err)
	}
	if len(filas) != 11 {
		t.Fatalf("cobros = %d, se esperaban 11", len(filas))
	}

	porConsecutivo := map[string]FilaCobro{}
	for _, f := range filas {
		porConsecutivo[f.Consecutivo] = f
	}

	t.Run("las tres fechas se leen distintas y con su significado", func(t *testing.T) {
		f := porConsecutivo["3946983"]
		if f.FechaPago != "2026-07-01" {
			t.Errorf("fecha de pago (el período) = %q, se esperaba 2026-07-01", f.FechaPago)
		}
		if f.FechaBanco != "2026-07-30" {
			t.Errorf("fecha bancaria (cuándo entró la plata) = %q, se esperaba 2026-07-30", f.FechaBanco)
		}
		if f.FechaCreado != "2026-07-31" {
			t.Errorf("fecha de registro = %q, se esperaba 2026-07-31", f.FechaCreado)
		}
	})

	t.Run("la fecha bancaria doble toma la primera", func(t *testing.T) {
		// El dato real: «08/07/2026|11/07/2026» — la planilla llegó en dos transferencias.
		f := porConsecutivo["3258181"]
		if f.FechaBanco != "2026-07-08" {
			t.Errorf("fecha bancaria = %q, se esperaba 2026-07-08 (la primera de las dos)", f.FechaBanco)
		}
	})

	t.Run("el canal y la asociación se leen", func(t *testing.T) {
		f := porConsecutivo["3946983"]
		if f.FormaPago != "Descuento por Asociación Solidarista" {
			t.Errorf("forma de pago = %q", f.FormaPago)
		}
		if f.Asociacion != "REGION HUETAR BRUNCA" {
			t.Errorf("asociación = %q", f.Asociacion)
		}
		if f.Contrato != "CO83436" || f.Documento != "101230456" {
			t.Errorf("contrato/documento = %q / %q", f.Contrato, f.Documento)
		}
		if !f.Monto.Equal(decimal.RequireFromString("5000")) {
			t.Errorf("monto = %s", f.Monto)
		}
	})

	t.Run("el Concepto revela el PERÍODO que pagó cada cobro", func(t *testing.T) {
		casos := map[string]string{
			"3946983": "2026-07",    // M/JULIO
			"3929581": "2026-09-2Q", // 2Q/SEPTIEMBRE — pagado en julio, ADELANTADO
			"3145430": "2026-03-2Q", // 2Q/MARZO — pagado en julio, 4 meses tarde
			"3344392": "2026-08",    // M/AGOSTO — adelantado
		}
		for cons, periodo := range casos {
			f := porConsecutivo[cons]
			if len(f.Aplicaciones) != 1 {
				t.Errorf("%s: aplicaciones = %d (%+v)", cons, len(f.Aplicaciones), f.Aplicaciones)
				continue
			}
			if f.Aplicaciones[0].Periodo != periodo {
				t.Errorf("%s: período = %q, se esperaba %q", cons, f.Aplicaciones[0].Periodo, periodo)
			}
			if !f.Aplicaciones[0].Monto.Equal(f.Monto) {
				t.Errorf("%s: el detalle (%s) no suma el valor (%s)", cons, f.Aplicaciones[0].Monto, f.Monto)
			}
		}
	})

	t.Run("EL CASO CLAVE: un cobro partido en dos períodos, uno parcial", func(t *testing.T) {
		// «1Q/JULIO - Adepsa Zafiro2500.00, PAGO PARCIAL - 2Q/JULIO - … cuota250.00»
		f := porConsecutivo["3308788"]
		if len(f.Aplicaciones) != 2 {
			t.Fatalf("aplicaciones = %d, se esperaban 2: %+v", len(f.Aplicaciones), f.Aplicaciones)
		}
		a, b := f.Aplicaciones[0], f.Aplicaciones[1]
		if a.Periodo != "2026-07-1Q" || !a.Monto.Equal(decimal.RequireFromString("2500")) || a.Parcial {
			t.Errorf("primera aplicación = %+v", a)
		}
		if b.Periodo != "2026-07-2Q" || !b.Monto.Equal(decimal.RequireFromString("250")) || !b.Parcial {
			t.Errorf("segunda aplicación = %+v (se esperaba 2026-07-2Q · 250 · parcial)", b)
		}
		// Y las dos suman el valor del cobro: 2500 + 250 = 2750.
		if !a.Monto.Add(b.Monto).Equal(f.Monto) {
			t.Errorf("las aplicaciones suman %s y el valor es %s", a.Monto.Add(b.Monto), f.Monto)
		}
		if f.EnCuarentena() {
			t.Errorf("no debería estar en cuarentena: %v", f.Motivos)
		}
	})

	t.Run("ninguna fila del archivo real queda en cuarentena", func(t *testing.T) {
		for _, f := range filas {
			if f.EnCuarentena() {
				t.Errorf("consecutivo %s en cuarentena por %v", f.Consecutivo, f.Motivos)
			}
		}
	})

	t.Run("todos vienen Activos, no anulados", func(t *testing.T) {
		for _, f := range filas {
			if f.Anulado() {
				t.Errorf("consecutivo %s vino anulado", f.Consecutivo)
			}
		}
	})
}

func TestLeerAplicacionesDelConcepto(t *testing.T) {
	t.Parallel()
	d := decimal.RequireFromString
	casos := []struct {
		nombre   string
		concepto string
		fecha    string
		total    decimal.Decimal
		quiero   []AplicacionLeida
	}{
		{
			"mensual simple",
			"M/JULIO - Ice Corporacion Brunca Zafiro5000.00", "2026-07-15", d("5000"),
			[]AplicacionLeida{{Periodo: "2026-07", Monto: d("5000")}},
		},
		{
			"quincena adelantada",
			"2Q/SEPTIEMBRE - Adepsa SPFC Plan Gardenia2300.00", "2026-09-10", d("2300"),
			[]AplicacionLeida{{Periodo: "2026-09-2Q", Monto: d("2300")}},
		},
		{
			"dos períodos con parcial",
			"1Q/JULIO - Adepsa Zafiro2500.00, PAGO PARCIAL - 2Q/JULIO - Adepsa Zafiro. Se realizo un adelanto de cuota250.00", "2026-07-20", d("2750"),
			[]AplicacionLeida{
				{Periodo: "2026-07-1Q", Monto: d("2500")},
				{Periodo: "2026-07-2Q", Monto: d("250"), Parcial: true},
			},
		},
		{"sin fecha no adivina", "M/JULIO - algo5000.00", "", d("5000"), nil},
		{"sin período no inventa", "PAGO VARIOS 5000.00", "2026-07-15", d("5000"), nil},
		{"vacío", "", "2026-07-15", d("5000"), nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			got := LeerAplicacionesDelConcepto(c.concepto, c.fecha, c.total)
			if len(got) != len(c.quiero) {
				t.Fatalf("aplicaciones = %d, se esperaban %d: %+v", len(got), len(c.quiero), got)
			}
			for i := range c.quiero {
				if got[i].Periodo != c.quiero[i].Periodo || !got[i].Monto.Equal(c.quiero[i].Monto) ||
					got[i].Parcial != c.quiero[i].Parcial {
					t.Errorf("[%d] = %+v, se esperaba %+v", i, got[i], c.quiero[i])
				}
			}
		})
	}
}

// El plan se llama «MEMORIAL 24/7» y el monto va pegado sin separador, así que
// «…MEMORIAL 24/75000.00» se puede leer como 75 000,00 o como 5 000,00. La corrida más
// larga daba quince veces el monto real. El valor del pago es la única restricción dura
// que lo resuelve sin adivinar.
func TestConceptoConMontoPegadoAlNombreDelPlan(t *testing.T) {
	t.Parallel()
	d := decimal.RequireFromString
	casos := []struct {
		nombre   string
		concepto string
		total    decimal.Decimal
		quiero   []AplicacionLeida
	}{
		{
			"un período: el pago desambigua el corte",
			"PAGO TOTAL - M/NOVIEMBRE - MEMORIAL 24/75000.00", d("5000"),
			[]AplicacionLeida{{Periodo: "2026-11", Monto: d("5000")}},
		},
		{
			"otro monto, mismo corte ambiguo",
			"PAGO TOTAL - M/OCTUBRE - MEMORIAL 24/74700.00", d("4700"),
			[]AplicacionLeida{{Periodo: "2026-10", Monto: d("4700")}},
		},
		{
			"dos períodos ambiguos que suman el pago",
			"PAGO TOTAL - M/OCTUBRE - MEMORIAL 24/75000.00, PAGO TOTAL - M/NOVIEMBRE - MEMORIAL 24/75000.00", d("10000"),
			[]AplicacionLeida{
				{Periodo: "2026-10", Monto: d("5000")},
				{Periodo: "2026-11", Monto: d("5000")},
			},
		},
		{
			"uno ambiguo y otro no",
			"PAGO TOTAL - M/NOVIEMBRE - MEMORIAL 24/75000.00, PAGO TOTAL - M/DICIEMBRE - MEMORIAL 24/7. Se realizo un adelanto de cuota5000.00", d("10000"),
			[]AplicacionLeida{
				{Periodo: "2026-11", Monto: d("5000")},
				{Periodo: "2026-12", Monto: d("5000")},
			},
		},
		{
			"el nombre del plan no termina en dígito: no hay nada que desambiguar",
			"PAGO TOTAL - M/DICIEMBRE - PLAN Premium A. Se realizo un adelanto de cuota7800.00", d("7800"),
			[]AplicacionLeida{{Periodo: "2026-12", Monto: d("7800")}},
		},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			got := LeerAplicacionesDelConcepto(c.concepto, "2026-12-11", c.total)
			if len(got) != len(c.quiero) {
				t.Fatalf("aplicaciones = %d, se esperaban %d: %+v", len(got), len(c.quiero), got)
			}
			for i := range c.quiero {
				if got[i].Periodo != c.quiero[i].Periodo || !got[i].Monto.Equal(c.quiero[i].Monto) {
					t.Errorf("[%d] = %s %s, se esperaba %s %s", i,
						got[i].Periodo, got[i].Monto.StringFixed(2),
						c.quiero[i].Periodo, c.quiero[i].Monto.StringFixed(2))
				}
			}
		})
	}
}

// Cuando el valor del pago NO respalda ninguna lectura, no se corrige en silencio: queda la
// lectura directa y el importador marca la fila. Antes que adivinar un monto, que lo mire
// una persona.
func TestConceptoAmbiguoSinRespaldoQuedaMarcado(t *testing.T) {
	t.Parallel()
	d := decimal.RequireFromString
	// El concepto dice un corte ambiguo y el pago fue de 9 000: ni 75 000 ni 5 000 cuadran.
	got := LeerAplicacionesDelConcepto("PAGO TOTAL - M/NOVIEMBRE - MEMORIAL 24/75000.00", "2026-12-11", d("9000"))
	if len(got) != 1 {
		t.Fatalf("aplicaciones = %d, se esperaba 1: %+v", len(got), got)
	}
	if !got[0].Monto.Equal(d("75000")) {
		t.Errorf("monto = %s, se esperaba la lectura directa 75000.00 para que el descuadre se note", got[0].Monto)
	}
	// Y el importador tiene que avisarlo: es el guardarraíl que impide que entre un monto
	// inventado.
	g := Grid{
		{"Contrato", "Consecutivo", "Valor", "Fecha de Pago", "Concepto"},
		{"CO1", "9001", "9000.00", "11-12-2026", "PAGO TOTAL - M/NOVIEMBRE - MEMORIAL 24/75000.00"},
	}
	filas, err := LeerCobros(Hoja{Valores: g}, ReglasCobros{})
	if err != nil {
		t.Fatalf("LeerCobros: %v", err)
	}
	if !filas[0].EnCuarentena() {
		t.Fatal("la fila con detalle que no cuadra tenía que quedar marcada")
	}
}
func TestLeerCobrosCuarentena(t *testing.T) {
	t.Parallel()
	g := Grid{
		{"Contrato", "Consecutivo", "Valor", "Fecha de Pago", "Concepto", "Estado"},
		{"CO1", "1", "999999999.00", "1/7/2026", "M/JULIO - x5000.00", "Activo"}, // monto absurdo
		{"CO2", "2", "0.00", "1/7/2026", "", "Activo"},                           // cero
		{"CO3", "3", "no es monto", "1/7/2026", "", "Activo"},                    // ilegible
		{"", "4", "5000.00", "1/7/2026", "", "Activo"},                           // sin contrato
		{"CO5", "5", "5000.00", "", "", "Activo"},                                // sin fecha
		{"CO6", "6", "5000.00", "1/7/2026", "M/JULIO - x2000.00", "Activo"},      // el detalle no cuadra
		{"CO7", "7", "5000.00", "1/7/2026", "M/JULIO - x5000.00", "Activo"},      // bueno
	}
	filas, err := LeerCobros(HojaDe(g), ReglasCobros{CobroMaximo: decimal.NewFromInt(1000000)})
	if err != nil {
		t.Fatalf("LeerCobros: %v", err)
	}
	if len(filas) != 7 {
		t.Fatalf("filas = %d, se esperaban 7 (ninguna se descarta en silencio)", len(filas))
	}
	quiero := map[string]bool{"1": true, "2": true, "3": true, "4": true, "5": true, "6": true, "7": false}
	for _, f := range filas {
		if f.EnCuarentena() != quiero[f.Consecutivo] {
			t.Errorf("consecutivo %s: cuarentena=%v (motivos %v), se esperaba %v",
				f.Consecutivo, f.EnCuarentena(), f.Motivos, quiero[f.Consecutivo])
		}
	}
}

func TestMontoAlFinal(t *testing.T) {
	t.Parallel()
	casos := map[string]string{
		"Zafiro5000.00":                         "5000",
		"Plan Plus2750.00":                      "2750",
		"Se realizo un adelanto de cuota250.00": "250",
		"SD Majestic12000.00":                   "12000",
		"algo1.084.200,50":                      "1084200.5",
	}
	for in, quiero := range casos {
		got, ok := montoAlFinal(in)
		if !ok || !got.Equal(decimal.RequireFromString(quiero)) {
			t.Errorf("montoAlFinal(%q) = (%s,%v), se esperaba %s", in, got, ok, quiero)
		}
	}
	// Ambiguo: dos separadores que no forman un monto válido. Debe RECHAZARSE, no adivinar.
	for _, in := range []string{"sin numero", "", "Plan Gardenia", "Zafiro2.5000.00", "cuota."} {
		if _, ok := montoAlFinal(in); ok {
			t.Errorf("montoAlFinal(%q) debería fallar", in)
		}
	}
}
