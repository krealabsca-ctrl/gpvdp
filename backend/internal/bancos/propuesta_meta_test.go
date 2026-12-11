package bancos

// La meta de ingreso construida desde el histórico. Lo que se defiende acá es la cifra que alguien
// va a guardar: de qué meses sale, en qué sentido, y que la pantalla pueda ver que sale de pocos.

import (
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// serieDe arma una partida con un monto por mes. Los meses van en orden.
func serieDe(nat, id, nombre string, montos map[string]string) TendenciaPartida {
	p := TendenciaPartida{
		ClasificacionID: id, Clasificacion: nombre, Concepto: "Ingresos", Naturaleza: nat,
	}
	// El orden importa para la serie, así que se recorre una lista fija de meses.
	for _, mes := range []string{"2026-01", "2026-02", "2026-03", "2026-04", "2026-05", "2026-06"} {
		if m, ok := montos[mes]; ok {
			p.Serie = append(p.Serie, PuntoPartida{Periodo: mes, Monto: m})
		}
	}
	return p
}

func todosComparables(meses ...string) []SaludMes {
	out := make([]SaludMes, 0, len(meses))
	for _, p := range meses {
		out = append(out, SaludMes{Periodo: p, Movs: 10, PctClasificado: "100.0"})
	}
	return out
}

// EL CASO QUE MOTIVÓ TODO: con pocos meses, un mes extraordinario separa el promedio de la
// mediana. Son los números reales de Coopeprofa, a escala.
func TestLasTresBasesSalenDeLosMismosMeses(t *testing.T) {
	t.Parallel()
	salud := todosComparables("2026-01", "2026-02", "2026-03")
	partidas := []TendenciaPartida{
		serieDe(NaturalezaIngreso, "c1", "Asociaciones", map[string]string{
			"2026-01": "6000000", "2026-02": "7439862", "2026-03": "50765149",
		}),
	}
	p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-01", "2026-03",
		BaseMetaPromedio, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	if len(p.Items) != 1 {
		t.Fatalf("quiero 1 línea; dio %d", len(p.Items))
	}
	it := p.Items[0]
	// (6.000.000 + 7.439.862 + 50.765.149) / 3 = 21.401.670,33
	if it.Promedio != "21401670.33" {
		t.Errorf("promedio = %q", it.Promedio)
	}
	if it.Mediana != "7439862.00" {
		t.Errorf("mediana = %q", it.Mediana)
	}
	if it.Minimo != "6000000.00" {
		t.Errorf("mínimo = %q", it.Minimo)
	}
	// La meta sale de la base ELEGIDA. Si saliera de otra, el número guardado no sería el que se
	// vio en pantalla.
	if it.Meta != "21401670.00" {
		t.Errorf("con base promedio la meta es %q", it.Meta)
	}
	if it.Real != "64205011.00" {
		t.Errorf("el real del rango es %q", it.Real)
	}
}

func TestLaBaseElegidaManda(t *testing.T) {
	t.Parallel()
	salud := todosComparables("2026-01", "2026-02", "2026-03")
	partidas := []TendenciaPartida{
		serieDe(NaturalezaIngreso, "c1", "Asociaciones", map[string]string{
			"2026-01": "6000000", "2026-02": "7439862", "2026-03": "50765149",
		}),
	}
	casos := map[string]string{
		BaseMetaPromedio: "21401670.00",
		BaseMetaMediana:  "7439862.00",
		BaseMetaMinimo:   "6000000.00",
	}
	for base, quiero := range casos {
		p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-01", "2026-03",
			base, decimal.NewFromInt(1))
		if err != nil {
			t.Fatalf("%s: %v", base, err)
		}
		if p.Items[0].Meta != quiero {
			t.Errorf("con base %s la meta es %q; quiero %q", base, p.Items[0].Meta, quiero)
		}
		if p.Total != quiero {
			t.Errorf("con base %s el total es %q; quiero %q", base, p.Total, quiero)
		}
		// Las tres bases van SIEMPRE, se haya pedido la que se haya pedido: son lo que permite
		// cambiar de base en la pantalla sin volver a preguntar.
		if p.Items[0].Promedio == "" || p.Items[0].Mediana == "" || p.Items[0].Minimo == "" {
			t.Errorf("con base %s falta alguna de las tres: %+v", base, p.Items[0])
		}
	}
}

// Una línea que cobra 1 de 6 meses tiene un promedio mensual de un sexto de lo que cobró. Dividir
// entre los meses con ingreso prometería todos los meses lo que pasa una vez al semestre.
func TestElPromedioDivideEntreTodosLosMesesComparables(t *testing.T) {
	t.Parallel()
	salud := todosComparables("2026-01", "2026-02", "2026-03", "2026-04", "2026-05", "2026-06")
	partidas := []TendenciaPartida{
		serieDe(NaturalezaIngreso, "c1", "Aguinaldo de convenios", map[string]string{
			"2026-01": "0", "2026-02": "0", "2026-03": "0",
			"2026-04": "0", "2026-05": "0", "2026-06": "6000000",
		}),
	}
	p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-01", "2026-06",
		BaseMetaPromedio, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	it := p.Items[0]
	if it.Promedio != "1000000.00" {
		t.Errorf("promedio = %q; 6.000.000 entre SEIS meses es 1.000.000", it.Promedio)
	}
	if it.Meses != 6 || it.MesesConIngreso != 1 {
		t.Errorf("meses=%d con ingreso=%d; quiero 6 y 1", it.Meses, it.MesesConIngreso)
	}
	// Y la recurrencia avisa que «promedio mensual» no significa gran cosa acá.
	if it.Recurrencia != RecurrenciaEsporadica {
		t.Errorf("recurrencia = %q; cobrar 1 de 6 meses es esporádico", it.Recurrencia)
	}
}

// UN MES A MEDIO CLASIFICAR NO ENTRA. Si entrara, su ingreso saldría más bajo de lo real, bajaría
// la base y la meta quedaría más floja de lo que corresponde — y nadie lo notaría, porque una
// meta más baja se cumple.
func TestLosMesesIncompletosNoEntranEnLaBase(t *testing.T) {
	t.Parallel()
	// Marzo SÍ está en la salud del rango, pero con 31,9 % clasificado — el número real de Valle
	// de Paz en julio de 2026. El mes existe y aun así no puede servir de base.
	salud := append(todosComparables("2026-01", "2026-02"),
		SaludMes{Periodo: "2026-03", Movs: 8167, PctClasificado: "31.9"})
	partidas := []TendenciaPartida{
		serieDe(NaturalezaIngreso, "c1", "Datáfonos", map[string]string{
			"2026-01": "1000000", "2026-02": "1000000", "2026-03": "10",
		}),
	}
	p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-01", "2026-03",
		BaseMetaPromedio, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	it := p.Items[0]
	if it.Meses != 2 {
		t.Fatalf("se usaron %d meses; marzo está a medio clasificar y no debe entrar", it.Meses)
	}
	if it.Promedio != "1000000.00" {
		t.Errorf("promedio = %q; con marzo adentro daría 666.670 y la meta saldría floja", it.Promedio)
	}
	// Y lo descartado se DICE: explica una base más chica de lo esperado, y es accionable.
	if p.MesesDescartados != 1 {
		t.Errorf("meses descartados = %d; quiero 1", p.MesesDescartados)
	}
	if !strings.Contains(p.Aviso, "medio clasificar") {
		t.Errorf("el aviso debe explicar qué quedó afuera; dice %q", p.Aviso)
	}
}

// EL DEFECTO QUE ENCONTRÓ LA PRUEBA CONTRA DATOS REALES (24-nov-2026): con un solo mes utilizable
// el aviso nombraba la PUNTA DEL RANGO en vez del mes que de verdad entró.
//
// Medido en Valle de Paz: el rango julio-setiembre de 2026 deja UN mes utilizable —agosto, 100 %
// clasificado— porque julio está al 31,9 % y setiembre al 83,3 %. El aviso decía «sale de un solo
// mes (2026-07)», o sea nombraba justo el mes DESCARTADO, y mandaba a revisar el dato equivocado.
func TestElAvisoNombraElMesQueDeVerdadEntro(t *testing.T) {
	t.Parallel()
	salud := []SaludMes{
		{Periodo: "2026-07", Movs: 8167, PctClasificado: "31.9"},  // descartado
		{Periodo: "2026-08", Movs: 8219, PctClasificado: "100.0"}, // el único bueno
		{Periodo: "2026-09", Movs: 3696, PctClasificado: "83.3"},  // descartado
	}
	partidas := []TendenciaPartida{{
		ClasificacionID: "c1", Clasificacion: "Asociaciones", Concepto: "Ingresos",
		Naturaleza: NaturalezaIngreso,
		Serie: []PuntoPartida{
			{Periodo: "2026-07", Monto: "1"},
			{Periodo: "2026-08", Monto: "5000000"},
			{Periodo: "2026-09", Monto: "2"},
		},
	}}
	p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-07", "2026-09",
		BaseMetaPromedio, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	if p.MesesComparables != 1 || p.MesesDescartados != 2 {
		t.Fatalf("comparables=%d descartados=%d; quiero 1 y 2", p.MesesComparables, p.MesesDescartados)
	}
	if !strings.Contains(p.Aviso, "2026-08") {
		t.Errorf("el aviso tiene que nombrar AGOSTO, el mes que entró; dice %q", p.Aviso)
	}
	if strings.Contains(p.Aviso, "2026-07") {
		t.Errorf("el aviso NO puede nombrar julio: es el mes que se descartó; dice %q", p.Aviso)
	}
	// Y la base es la de agosto solo, no el promedio de los tres.
	if p.Items[0].Promedio != "5000000.00" {
		t.Errorf("la base sale solo de agosto; dio %q", p.Items[0].Promedio)
	}
}

// Una meta de ingreso sobre una partida de GASTO haría que el resultado presupuestado reste el
// mismo monto dos veces (mig 0116).
func TestSoloSeProponenPartidasDeIngreso(t *testing.T) {
	t.Parallel()
	salud := todosComparables("2026-01", "2026-02")
	partidas := []TendenciaPartida{
		serieDe(NaturalezaGasto, "g1", "Combustible", map[string]string{"2026-01": "500000", "2026-02": "500000"}),
		serieDe(NaturalezaNeutro, "n1", "Traslado", map[string]string{"2026-01": "900000", "2026-02": "900000"}),
		serieDe(NaturalezaIngreso, "c1", "Datáfonos", map[string]string{"2026-01": "1000000", "2026-02": "1000000"}),
	}
	p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-01", "2026-02",
		BaseMetaPromedio, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	if len(p.Items) != 1 {
		t.Fatalf("quiero solo la de ingreso; dio %d líneas", len(p.Items))
	}
	if p.Items[0].Clasificacion != "Datáfonos" {
		t.Errorf("se propuso %q", p.Items[0].Clasificacion)
	}
}

// Una línea que existió en el rango pero nunca cobró ensuciaría la lista con ceros.
func TestNoSeProponenLineasQueNuncaCobraron(t *testing.T) {
	t.Parallel()
	salud := todosComparables("2026-01", "2026-02")
	partidas := []TendenciaPartida{
		serieDe(NaturalezaIngreso, "c0", "Canal cerrado", map[string]string{"2026-01": "0", "2026-02": "0"}),
		serieDe(NaturalezaIngreso, "c1", "Datáfonos", map[string]string{"2026-01": "1000000", "2026-02": "1000000"}),
	}
	p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-01", "2026-02",
		BaseMetaPromedio, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	if len(p.Items) != 1 || p.Items[0].ClasificacionID != "c1" {
		t.Fatalf("la línea que nunca cobró no se propone; dio %+v", p.Items)
	}
}

func TestElAjusteSeAplicaSobreLaBase(t *testing.T) {
	t.Parallel()
	salud := todosComparables("2026-01", "2026-02")
	partidas := []TendenciaPartida{
		serieDe(NaturalezaIngreso, "c1", "Datáfonos", map[string]string{"2026-01": "1000000", "2026-02": "1000000"}),
	}
	p, err := ConstruirPropuestaDeMetas(partidas, salud, "2026-01", "2026-02",
		BaseMetaPromedio, FactorDeAjuste("8"))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	if p.Items[0].Meta != "1080000.00" {
		t.Errorf("con +8 %% la meta es %q; quiero 1.080.000", p.Items[0].Meta)
	}
	// El promedio NO se toca: es el dato, el ajuste es la decisión.
	if p.Items[0].Promedio != "1000000.00" {
		t.Errorf("el ajuste no debe modificar el promedio; quedó en %q", p.Items[0].Promedio)
	}
}

func TestFactorDeAjuste(t *testing.T) {
	t.Parallel()
	casos := map[string]string{
		"0": "1", "8": "1.08", "-5": "0.95", " 10 ": "1.1",
		// Un porcentaje ilegible vale «sin ajuste»: quedarse sin propuesta porque el campo tiene
		// una letra sería cambiar un problema chico por uno grande.
		"": "1", "ocho": "1", "%%": "1",
	}
	for entrada, quiero := range casos {
		if got := FactorDeAjuste(entrada); !got.Equal(decimal.RequireFromString(quiero)) {
			t.Errorf("FactorDeAjuste(%q) = %s; quiero %s", entrada, got, quiero)
		}
	}
}

// El aviso es lo ÚNICO que distingue una meta calculada sobre 3 meses de una calculada sobre 21:
// en pantalla las dos son un monto.
func TestElAvisoDiceCuandoLaBaseEsFlaca(t *testing.T) {
	t.Parallel()
	unaLinea := func(montos map[string]string) []TendenciaPartida {
		return []TendenciaPartida{serieDe(NaturalezaIngreso, "c1", "Datáfonos", montos)}
	}
	casos := []struct {
		nombre    string
		meses     []string
		montos    map[string]string
		base      string
		enElAviso string
		sinAviso  bool
	}{
		{
			nombre: "un solo mes no es un promedio",
			meses:  []string{"2026-01"}, montos: map[string]string{"2026-01": "1000000"},
			base: BaseMetaPromedio, enElAviso: "UN solo mes",
		},
		{
			nombre: "con tres meses el promedio avisa",
			meses:  []string{"2026-01", "2026-02", "2026-03"},
			montos: map[string]string{"2026-01": "1000000", "2026-02": "1000000", "2026-03": "1000000"},
			base:   BaseMetaPromedio, enElAviso: "mediana",
		},
		{
			nombre: "con la mediana elegida no se repite el sermón",
			meses:  []string{"2026-01", "2026-02", "2026-03"},
			montos: map[string]string{"2026-01": "1000000", "2026-02": "1000000", "2026-03": "1000000"},
			base:   BaseMetaMediana, sinAviso: true,
		},
		{
			nombre: "con seis meses el promedio ya no avisa",
			meses:  []string{"2026-01", "2026-02", "2026-03", "2026-04", "2026-05", "2026-06"},
			montos: map[string]string{
				"2026-01": "1000000", "2026-02": "1000000", "2026-03": "1000000",
				"2026-04": "1000000", "2026-05": "1000000", "2026-06": "1000000",
			},
			base: BaseMetaPromedio, sinAviso: true,
		},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			salud := todosComparables(c.meses...)
			p, err := ConstruirPropuestaDeMetas(unaLinea(c.montos), salud,
				c.meses[0], c.meses[len(c.meses)-1], c.base, decimal.NewFromInt(1))
			if err != nil {
				t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
			}
			if c.sinAviso {
				if p.Aviso != "" {
					t.Errorf("no debía avisar; dijo %q", p.Aviso)
				}
				return
			}
			if !strings.Contains(p.Aviso, c.enElAviso) {
				t.Errorf("el aviso debe mencionar %q; dice %q", c.enElAviso, p.Aviso)
			}
		})
	}
}

// Sin un mes completo NO se propone en silencio: el botón parecería roto, que fue exactamente el
// defecto de la propuesta anterior.
func TestSinMesesComparablesLoDice(t *testing.T) {
	t.Parallel()
	p, err := ConstruirPropuestaDeMetas(nil, nil, "2026-01", "2026-03",
		BaseMetaPromedio, decimal.NewFromInt(1))
	if err != nil {
		t.Fatalf("ConstruirPropuestaDeMetas: %v", err)
	}
	if p.Aviso == "" {
		t.Fatal("una propuesta vacía no se devuelve muda")
	}
	if p.Total != "0.00" {
		t.Errorf("total = %q", p.Total)
	}
	if p.Items == nil {
		t.Error("items debe ser una lista vacía y no null: la pantalla la recorre")
	}
}

func TestBaseInvalida(t *testing.T) {
	t.Parallel()
	for _, base := range []string{"", "PROMEDIO", "media", "anio_anterior"} {
		_, err := ConstruirPropuestaDeMetas(nil, nil, "2026-01", "2026-01",
			base, decimal.NewFromInt(1))
		if !errors.Is(err, ErrBaseDeMetaInvalida) {
			t.Errorf("base %q: quiero ErrBaseDeMetaInvalida; dio %v", base, err)
		}
	}
}
