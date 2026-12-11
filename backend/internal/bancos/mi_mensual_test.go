package bancos

// El mes a mes de «Mi presupuesto» y «Mi ingreso» (17-nov-2026).
//
// ESTAS PRUEBAS USAN EL CASO REAL que destapó el defecto: Logística de Memorial Pets, con
// ₡1.000.000 de presupuesto mensual cargado SOLO en julio, agosto y setiembre, y gasto en los
// nueve meses de 2026. La pantalla mostraba «658 %, SE PASÓ», que no era un exceso sino una
// división entre tres meses de presupuesto y nueve de gasto.

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// (`dec` ya vive en bancos_test.go.)

// El presupuesto real de Logística: tres meses, un millón cada uno.
func presupuestoLogistica() map[string]decimal.Decimal {
	return map[string]decimal.Decimal{
		"2026-07": dec("1000000.00"),
		"2026-08": dec("1000000.00"),
		"2026-09": dec("1000000.00"),
	}
}

// El gasto real de Logística en 2026, mes a mes.
func gastoLogistica() map[string]decimal.Decimal {
	return map[string]decimal.Decimal{
		"2026-01": dec("1470118.90"), "2026-02": dec("2170228.21"), "2026-03": dec("3435049.69"),
		"2026-04": dec("2115768.02"), "2026-05": dec("2152389.30"), "2026-06": dec("2642785.90"),
		"2026-07": dec("3002863.45"), "2026-08": dec("1857787.20"), "2026-09": dec("900462.00"),
	}
}

// umbrales80 es la política con la que corren estas pruebas: avisa al 80 %, da por excedido al
// 100 %. Antes era un umbral suelto de pantalla; ahora es lo que una empresa declara (mig 0130).
var umbrales80 = UmbralesDe(PoliticaPresupuesto{Aviso: "80", Critico: "100"})

// EL DEFECTO: el total NO puede comparar 3 meses de presupuesto contra 9 de gasto.
func TestElTotalComparaSoloLosMesesConPresupuesto(t *testing.T) {
	// Noviembre de 2026, el rango que el usuario tenía en pantalla.
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-01", "2026-11", presupuestoLogistica(), gastoLogistica(), nil, nil, umbrales80)

	if r.MesesComparables != 3 {
		t.Fatalf("meses comparables = %d; se esperaban 3 (jul, ago, set)", r.MesesComparables)
	}
	if r.PresupuestoComparable != "3000000.00" {
		t.Errorf("presupuesto = %s", r.PresupuestoComparable)
	}
	// 3.002.863,45 + 1.857.787,20 + 900.462,00 = 5.761.112,65 — SOLO esos tres meses.
	if r.GastoComparable != "5761112.65" {
		t.Errorf("gasto comparable = %s; se esperaba el de los 3 meses con presupuesto, no el de los 9",
			r.GastoComparable)
	}
	// 5.761.112,65 / 3.000.000 = 192,0 %. NO el 658 % que salía antes.
	if r.ConsumidoPct != "192.0" {
		t.Errorf("consumido = %s %%; se esperaba 192.0. El 658.2 %% salía de dividir el gasto de "+
			"NUEVE meses entre el presupuesto de TRES", r.ConsumidoPct)
	}
}

// Y EL GASTO DE LOS MESES SIN PRESUPUESTO NO DESAPARECE: se informa aparte.
func TestElGastoSinPresupuestoSeInformaAparte(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-01", "2026-11", presupuestoLogistica(), gastoLogistica(), nil, nil, umbrales80)

	// Enero a junio de 2026 (los 6 con gasto) + los 2 vacíos de octubre y noviembre.
	if r.MesesSinPresupuesto != 8 {
		t.Errorf("meses sin presupuesto = %d; se esperaban 8", r.MesesSinPresupuesto)
	}
	// 1.470.118,90 + 2.170.228,21 + 3.435.049,69 + 2.115.768,02 + 2.152.389,30 + 2.642.785,90
	if r.GastoSinPresupuesto != "13986340.02" {
		t.Errorf("gasto sin presupuesto = %s", r.GastoSinPresupuesto)
	}
	// Y la suma de las dos partes es el total que el usuario veía: 19.747.452,67.
	suma := dec(r.GastoComparable).Add(dec(r.GastoSinPresupuesto))
	if suma.StringFixed(2) != "19747452.67" {
		t.Errorf("las dos partes suman %s; tienen que dar el total del rango 19747452.67",
			suma.StringFixed(2))
	}
}

// CADA MES SE JUZGA CONTRA SU PROPIO MES. Es lo que el 658 % tapaba.
func TestCadaMesSeCompararContraSuPropioPresupuesto(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-07", "2026-09", presupuestoLogistica(), gastoLogistica(), nil, nil, umbrales80)

	esperado := map[string]struct {
		pct    string
		estado string
	}{
		"2026-07": {"300.3", CtrlExcedido}, // 3.002.863,45 / 1.000.000
		"2026-08": {"185.8", CtrlExcedido}, // 1.857.787,20 / 1.000.000
		"2026-09": {"90.0", CtrlAlerta},    // 900.462 / 1.000.000 — NO se pasó
	}
	if len(r.Meses) != 3 {
		t.Fatalf("meses = %d", len(r.Meses))
	}
	for _, m := range r.Meses {
		e, ok := esperado[m.Periodo]
		if !ok {
			t.Fatalf("mes inesperado %s", m.Periodo)
		}
		if m.ConsumidoPct != e.pct {
			t.Errorf("%s: consumido = %s; se esperaba %s", m.Periodo, m.ConsumidoPct, e.pct)
		}
		if m.Estado != e.estado {
			t.Errorf("%s: estado = %s; se esperaba %s", m.Periodo, m.Estado, e.estado)
		}
	}
	// LO QUE IMPORTA: setiembre NO se pasó. En la vista de rango eso era invisible.
	if r.Meses[2].Estado == CtrlExcedido {
		t.Error("setiembre sale como excedido y gastó 900.462 de un millón")
	}
}

// UN MES SIN PRESUPUESTO NO INVENTA PORCENTAJE.
//
// Un «0 %» se leería como «no gastaste», que es lo contrario de lo que pasa.
func TestUnMesSinPresupuestoNoInventaPorcentaje(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-01", "2026-01", presupuestoLogistica(), gastoLogistica(), nil, nil, umbrales80)

	m := r.Meses[0]
	if m.Gasto != "1470118.90" {
		t.Fatalf("gasto = %s", m.Gasto)
	}
	if m.Presupuesto != "" || m.ConsumidoPct != "" || m.Disponible != "" {
		t.Errorf("se inventaron cifras sin presupuesto: %+v", m)
	}
	if m.Estado != CtrlSinPresupuesto {
		t.Errorf("estado = %s", m.Estado)
	}
}

// LOS MESES VACÍOS APARECEN IGUAL: un mes que falta no se distingue de uno en cero.
func TestLosMesesSinNadaAparecenEnLaTabla(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-01", "2026-11", presupuestoLogistica(), gastoLogistica(), nil, nil, umbrales80)

	if len(r.Meses) != 11 {
		t.Fatalf("meses = %d; el rango tiene 11 y todos tienen que estar", len(r.Meses))
	}
	// Octubre no tiene ni gasto ni presupuesto, y aun así aparece.
	var oct *MesDeMiArea
	for i := range r.Meses {
		if r.Meses[i].Periodo == "2026-10" {
			oct = &r.Meses[i]
		}
	}
	if oct == nil {
		t.Fatal("falta octubre")
	}
	if oct.Gasto != "0.00" {
		t.Errorf("octubre: gasto = %s", oct.Gasto)
	}
}

// ── La proyección del mes en curso ───────────────────────────────────────────────────────────

// EL MES EN CURSO SE PROYECTA, para avisar ANTES de pasarse.
func TestElMesEnCursoSeProyectaAParidadDeDia(t *testing.T) {
	// Día 10 de un mes de 31: lleva ₡400.000 de ₡1.000.000 (40 %), parece cómodo.
	hoy := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	r := ConstruirMesesDeArea(hoy, "2026-07", "2026-07",
		map[string]decimal.Decimal{"2026-07": dec("1000000.00")},
		map[string]decimal.Decimal{"2026-07": dec("400000.00")},
		nil, nil, umbrales80)

	m := r.Meses[0]
	if !m.EnCurso {
		t.Fatal("julio tiene que estar marcado en curso")
	}
	// 400.000 × 31 / 10 = 1.240.000: va a pasarse.
	if m.Proyectado != "1240000.00" {
		t.Errorf("proyectado = %s; se esperaba 1240000.00", m.Proyectado)
	}
	// El consumido a hoy dice 40 % (tranquilo); la proyección dice que se pasa.
	if m.ConsumidoPct != "40.0" {
		t.Errorf("consumido = %s", m.ConsumidoPct)
	}
	if m.EstadoProyectado != CtrlExcedido {
		t.Errorf("estado proyectado = %s; al ritmo de hoy se pasa del presupuesto", m.EstadoProyectado)
	}
}

// UN MES CERRADO NO SE PROYECTA: ya se sabe en cuánto cerró.
func TestUnMesCerradoNoSeProyecta(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-07", "2026-08", presupuestoLogistica(), gastoLogistica(), nil, nil, umbrales80)

	for _, m := range r.Meses {
		if m.Proyectado != "" {
			t.Errorf("%s está cerrado y trae proyección %s", m.Periodo, m.Proyectado)
		}
		if m.EnCurso {
			t.Errorf("%s no es el mes en curso", m.Periodo)
		}
	}
}

// Y SIN PRESUPUESTO NO SE PROYECTA tampoco: no habría contra qué compararlo.
func TestElMesEnCursoSinPresupuestoNoSeProyecta(t *testing.T) {
	hoy := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	r := ConstruirMesesDeArea(hoy, "2026-07", "2026-07", nil,
		map[string]decimal.Decimal{"2026-07": dec("400000.00")}, nil, nil, umbrales80)

	if r.Meses[0].Proyectado != "" {
		t.Errorf("proyectó sin presupuesto: %s", r.Meses[0].Proyectado)
	}
}

// ── El aviso de cobertura ────────────────────────────────────────────────────────────────────

// EL AVISO EXPLICA por qué el total mira menos meses que el rango.
func TestAvisaQueElTotalMiraMenosMeses(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-01", "2026-11", presupuestoLogistica(), gastoLogistica(), nil, nil, umbrales80)
	if r.Aviso == "" {
		t.Fatal("sin aviso, el 192 % se lee como si fuera de los 11 meses elegidos")
	}
}

// SIN NINGÚN PRESUPUESTO, el aviso lo dice y el estado no juzga.
func TestSinNingunPresupuestoNoSeJuzga(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-01", "2026-03", nil, gastoLogistica(), nil, nil, umbrales80)

	if r.Estado != CtrlSinPresupuesto {
		t.Errorf("estado = %s; sin presupuesto no hay semáforo", r.Estado)
	}
	if r.ConsumidoPct != "" {
		t.Errorf("consumido = %s; sin presupuesto no hay porcentaje", r.ConsumidoPct)
	}
}

// ── La mitad de ingreso ──────────────────────────────────────────────────────────────────────

// POSITIVO ES BUENO: superar la meta es CUMPLIDO, no un exceso.
func TestElIngresoQueSuperaLaMetaEstaCumplido(t *testing.T) {
	r := ConstruirMesesDeIngreso(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-08", "2026-08",
		map[string]decimal.Decimal{"2026-08": dec("30000000.00")},
		map[string]decimal.Decimal{"2026-08": dec("34219014.99")}, nil, nil)

	m := r.Meses[0]
	if m.Estado != IngresoCumplido {
		t.Errorf("estado = %s; entró más que la meta", m.Estado)
	}
	// real − meta = +4.219.014,99
	if m.Diferencia != "4219014.99" {
		t.Errorf("diferencia = %s; se esperaba real − meta", m.Diferencia)
	}
}

// QUEDARSE CORTO es CORTO, al revés del gasto.
func TestElIngresoPorDebajoDeLaMetaEstaCorto(t *testing.T) {
	r := ConstruirMesesDeIngreso(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-09", "2026-09",
		map[string]decimal.Decimal{"2026-09": dec("40000000.00")},
		map[string]decimal.Decimal{"2026-09": dec("27782148.61")}, nil, nil)

	if r.Meses[0].Estado != IngresoCorto {
		t.Errorf("estado = %s; entró el 69 %% de la meta", r.Meses[0].Estado)
	}
	if r.Meses[0].Diferencia != "-12217851.39" {
		t.Errorf("diferencia = %s", r.Meses[0].Diferencia)
	}
}

// SIN META no se juzga, que es el estado de TODO el sistema hoy: cero metas cargadas.
func TestElIngresoSinMetaNoSeJuzga(t *testing.T) {
	r := ConstruirMesesDeIngreso(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-07", "2026-09", nil,
		map[string]decimal.Decimal{
			"2026-07": dec("33854122.75"), "2026-08": dec("34219014.99"), "2026-09": dec("27782148.61"),
		}, nil, nil)

	if r.MesesComparables != 0 || r.MesesSinMeta != 3 {
		t.Fatalf("comparables = %d, sin meta = %d", r.MesesComparables, r.MesesSinMeta)
	}
	// Lo que entró igual se ve: 33.854.122,75 + 34.219.014,99 + 27.782.148,61
	if r.RealSinMeta != "95855286.35" {
		t.Errorf("real sin meta = %s", r.RealSinMeta)
	}
	for _, m := range r.Meses {
		if m.CumplidoPct != "" {
			t.Errorf("%s inventó un porcentaje sin meta", m.Periodo)
		}
	}
	if r.Aviso == "" {
		t.Error("sin aviso, una columna de metas vacía parece una falla del sistema")
	}
}

// ── El mes cargado pero A MEDIO CLASIFICAR (27-nov-2026) ─────────────────────────────────────
//
// Es el hermano del mes sin presupuesto y va por el otro lado de la división: el gasto de un área
// sale de la clasificación, así que lo que no tiene partida no tiene departamento y NO LLEGA a
// esta pantalla. El mes se ve con menos gasto del que tuvo y el consumido invita a seguir
// gastando. Medido en Valle de Paz: julio 2026 al 31,9 % y setiembre al 83,3 %.

// EL MES A MEDIAS SE MARCA Y SE NOMBRA, y el que está clasificado NO.
//
// Que agosto quede fuera es la mitad que importa: un aviso que marca todos los meses por las
// dudas no se lee a la segunda semana.
func TestElMesAMedioClasificarSeMarcaEnMiPresupuesto(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-07", "2026-09", presupuestoLogistica(), gastoLogistica(), nil,
		salud("2026-07", "31.9", "2026-08", "100.0", "2026-09", "83.3"),
		umbrales80)

	marcados := map[string]bool{}
	for _, m := range r.Meses {
		if m.AMedias {
			marcados[m.Periodo] = true
		}
	}
	if !marcados["2026-07"] || !marcados["2026-09"] {
		t.Errorf("julio (31,9 %%) y setiembre (83,3 %%) tienen que estar marcados; marcados = %v", marcados)
	}
	if marcados["2026-08"] {
		t.Error("agosto está clasificado al 100 % y quedó acusado: un aviso que marca todo no sirve")
	}
	if len(r.MesesAMedias) != 2 {
		t.Fatalf("meses a medias = %v; se esperaban julio y setiembre", r.MesesAMedias)
	}
	if r.AvisoClasificacion == "" {
		t.Fatal("sin aviso, un mes a medio clasificar se lee como un mes de bajo gasto")
	}
	// El MECANISMO va en la frase: sin él, «sin clasificar» suena a detalle interno de Bancos.
	for _, debe := range []string{"Julio", "Setiembre", "no tiene departamento", "por debajo"} {
		if !contieneTexto(r.AvisoClasificacion, debe) {
			t.Errorf("el aviso no dice %q: %s", debe, r.AvisoClasificacion)
		}
	}
	// Y NO se mezcla con el de cobertura: uno explica qué mira el total, el otro que falta dato.
	if contieneTexto(r.Aviso, "clasificar") {
		t.Errorf("los dos avisos se mezclaron en uno: %s", r.Aviso)
	}
}

// SIN SALUD MEDIDA NO SE ACUSA A NADIE: un período ausente es «no se midió», no «está mal».
func TestSinSaludMedidaNadieEstaAMedias(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-07", "2026-09", presupuestoLogistica(), gastoLogistica(), nil, nil,
		umbrales80)

	if len(r.MesesAMedias) != 0 || r.AvisoClasificacion != "" {
		t.Errorf("sin medir se acusó a %v: %s", r.MesesAMedias, r.AvisoClasificacion)
	}
	for _, m := range r.Meses {
		if m.AMedias {
			t.Errorf("%s quedó marcado sin que nadie midiera su salud", m.Periodo)
		}
	}
}

// EL MES EN CURSO NO SE ACUSA. Va a medias por definición —la clasificación corre detrás de la
// carga— y marcarlo todos los meses convertiría el aviso en ruido permanente.
func TestElMesEnCursoNoSeAcusaDeEstarAMedias(t *testing.T) {
	hoy := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	r := ConstruirMesesDeArea(hoy, "2026-07", "2026-07",
		map[string]decimal.Decimal{"2026-07": dec("1000000.00")},
		map[string]decimal.Decimal{"2026-07": dec("400000.00")},
		nil, salud("2026-07", "20.0"), umbrales80)

	if r.Meses[0].AMedias || r.AvisoClasificacion != "" {
		t.Errorf("julio está en curso y se acusó igual: %s", r.AvisoClasificacion)
	}
}

// UN MES VACÍO NO ES UN MES A MEDIO CLASIFICAR. Son dos problemas distintos con dueños distintos:
// el primero es de quien carga el estado de cuenta, el segundo de quien clasifica.
func TestElMesVacioNoEsUnMesAMedioClasificar(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-10", "2026-10", nil, nil, nil,
		map[string]SaludMes{"2026-10": {Periodo: "2026-10", Movs: 0, PctClasificado: "0.0"}},
		umbrales80)

	if r.Meses[0].AMedias {
		t.Error("octubre no tiene ni un movimiento: está vacío, no a medio clasificar")
	}
}

// EL MES SIN PRESUPUESTO TAMBIÉN SE MARCA: su gasto se informa aparte y está igual de incompleto.
func TestElMesSinPresupuestoTambienSeMarcaSiEstaAMedias(t *testing.T) {
	r := ConstruirMesesDeArea(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-01", "2026-01", nil, gastoLogistica(), nil,
		salud("2026-01", "40.0"), umbrales80)

	if !r.Meses[0].AMedias {
		t.Error("enero no tiene presupuesto pero sí gasto, y ese gasto está incompleto igual")
	}
}

// EL AVISO CONCUERDA EN NÚMERO. «Julio y Setiembre está(n) cargado(s)» es un machote, y esto lo
// lee un jefe de área, a veces en voz alta.
func TestElAvisoDeMesesAMediasDelAreaConcuerda(t *testing.T) {
	uno := avisoDeMesesAMedias([]string{"2026-07"})
	dos := avisoDeMesesAMedias([]string{"2026-07", "2026-09"})

	if !contieneTexto(uno, "Julio está cargado") || !contieneTexto(uno, "en ese mes") {
		t.Errorf("con un solo mes tiene que ir en singular: %s", uno)
	}
	if !contieneTexto(dos, "Julio y Setiembre están cargados") || !contieneTexto(dos, "en esos meses") {
		t.Errorf("con dos meses tiene que ir en plural: %s", dos)
	}
	for _, a := range []string{uno, dos} {
		if contieneTexto(a, "(") {
			t.Errorf("quedó un paréntesis de machote: %s", a)
		}
	}
	if avisoDeMesesAMedias(nil) != "" {
		t.Error("sin meses no hay aviso")
	}
}

// EL AÑO VA EN EL NOMBRE cuando el rango cruza de un año a otro: acá las dos puntas las elige el
// usuario, y «Julio y Julio» es un aviso sobre el que no se puede trabajar.
func TestElAvisoNombraElAnioCuandoElRangoCruza(t *testing.T) {
	cruza := avisoDeMesesAMedias([]string{"2025-07", "2026-07"})
	if !contieneTexto(cruza, "Julio 2025 y Julio 2026") {
		t.Errorf("dos julios de años distintos salieron sin año: %s", cruza)
	}
	// Y dentro de un mismo año NO se repite el año en cada mes: estorba.
	mismo := avisoDeMesesAMedias([]string{"2026-07", "2026-09"})
	if contieneTexto(mismo, "2026") {
		t.Errorf("el año estorba cuando todos los meses son del mismo: %s", mismo)
	}
}

// LA MITAD DE INGRESO: mismo defecto, otro camino. Lo que no tiene partida no está en ninguna.
func TestElMesAMedioClasificarSeMarcaEnMiIngreso(t *testing.T) {
	r := ConstruirMesesDeIngreso(time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC),
		"2026-07", "2026-09", nil,
		map[string]decimal.Decimal{
			"2026-07": dec("33854122.75"), "2026-08": dec("34219014.99"), "2026-09": dec("27782148.61"),
		}, nil,
		salud("2026-07", "31.9", "2026-08", "100.0", "2026-09", "83.3"))

	if len(r.MesesAMedias) != 2 {
		t.Fatalf("meses a medias = %v; se esperaban julio y setiembre", r.MesesAMedias)
	}
	if r.AvisoClasificacion == "" {
		t.Fatal("sin aviso, el cumplimiento se lee como un problema comercial y es dato que falta")
	}
	// El mecanismo de ingreso NO es el de gasto: acá lo que falta es la PARTIDA, no el depto.
	if !contieneTexto(r.AvisoClasificacion, "no está en ninguna") {
		t.Errorf("el aviso de ingreso no explica su propio mecanismo: %s", r.AvisoClasificacion)
	}
	if contieneTexto(r.AvisoClasificacion, "departamento") {
		t.Errorf("se copió el aviso del gasto: los canales de cobro no tienen departamento. %s",
			r.AvisoClasificacion)
	}
	if !contieneTexto(r.AvisoClasificacion, "cumplimiento aparece menor") {
		t.Errorf("el efecto tiene que ir en la dirección del ingreso: %s", r.AvisoClasificacion)
	}
}
