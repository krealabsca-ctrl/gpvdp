package cxc

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// EL DETALLE QUE PERMITE CUADRAR EL REPORTE CONTRA UN EXCEL (Jefatura, 23-dic-2026).

// LA CONCILIACIÓN TIENE QUE CERRAR: todo lo que entró = lo medido + lo de contratos sin cuota +
// lo que no se pudo identificar. Esa tercera parte es la que faltaba y por la que el reporte no
// cuadraba con el extracto: en noviembre de 2026 eran ₡42.500 en siete cobros sin contrato.
func TestLaConciliacionDelMesCierra(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	filas := []FilaContrato{
		{Numero: "CO910001", Cliente: "CON CUOTA", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910002", Cliente: "SIN CUOTA", Cuota: decimal.Zero},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	// ₡800 por el que tiene cuota, ₡300 por el que no, y ₡120 que no son de ningún contrato.
	pagar := func(numero, monto string) {
		t.Helper()
		if _, err := repo.pool.Exec(ctx, `
			INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
			SELECT $1::uuid, id, DATE '2026-11-10', $3::numeric, 'APLICADO'
			  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = $2`,
			empresaID, numero, monto); err != nil {
			t.Fatalf("cobro de %s: %v", numero, err)
		}
	}
	pagar("CO910001", "800")
	pagar("CO910002", "300")
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
		VALUES ($1::uuid, NULL, DATE '2026-11-11', 120, 'APLICADO')`, empresaID); err != nil {
		t.Fatalf("cobro sin contrato: %v", err)
	}

	k, err := repo.ConciliacionDelMes(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("conciliación: %v", err)
	}
	if k.TotalEntro != "1220.00" {
		t.Errorf("todo lo que entró = %s, quería 1220.00", k.TotalEntro)
	}
	if k.EnMedicion != "800.00" {
		t.Errorf("en la medición = %s, quería 800.00", k.EnMedicion)
	}
	if k.FueraPorSinCuota != "300.00" {
		t.Errorf("fuera por sin cuota = %s, quería 300.00", k.FueraPorSinCuota)
	}
	if k.SinIdentificar != "120.00" || k.CobrosSinIdentificar != 1 {
		t.Errorf("sin identificar = %s en %d cobros, quería 120.00 en 1",
			k.SinIdentificar, k.CobrosSinIdentificar)
	}
	// LA PRUEBA DE FUEGO: los tres sumandos dan el total. Si esto falla, hay dinero del mes que
	// el reporte no está mostrando en ninguna parte, que es justo lo que pasaba.
	suma := decimal.RequireFromString(k.EnMedicion).
		Add(decimal.RequireFromString(k.FueraPorSinCuota)).
		Add(decimal.RequireFromString(k.SinIdentificar))
	if suma.String() != decimal.RequireFromString(k.TotalEntro).String() {
		t.Errorf("los sumandos dan %s y el total dice %s: hay dinero sin explicar", suma, k.TotalEntro)
	}
}

// EL UNIVERSO NO DEJA NADA AFUERA: cobrables + no cobrables = todos, y dentro de los cobrables,
// los que pagaron + los que no = los cobrables. La Jefatura lo pidió así: «mostrar la totalidad
// de los contratos, cuáles sí eran cobrables, cuáles no».
func TestElUniversoDeContratosNoDejaNadaAfuera(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	filas := []FilaContrato{
		{Numero: "CO910010", Cliente: "PAGA", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910011", Cliente: "NO PAGA", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910012", Cliente: "SIN CUOTA PERO PAGA", Cuota: decimal.Zero},
		{Numero: "CO910013", Cliente: "SIN CUOTA NI PAGO", Cuota: decimal.Zero},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	for _, n := range []string{"CO910010", "CO910012"} {
		if _, err := repo.pool.Exec(ctx, `
			INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
			SELECT $1::uuid, id, DATE '2026-11-10', 500, 'APLICADO'
			  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = $2`,
			empresaID, n); err != nil {
			t.Fatalf("cobro de %s: %v", n, err)
		}
	}

	u, err := repo.UniversoDeContratos(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("universo: %v", err)
	}
	if u.Total != 4 || u.Cobrables != 2 || u.NoCobrables != 2 {
		t.Fatalf("universo = %d (%d cobrables, %d no), quería 4 (2 y 2)", u.Total, u.Cobrables, u.NoCobrables)
	}
	if u.Cobrables+u.NoCobrables != u.Total {
		t.Errorf("cobrables + no cobrables = %d y el total dice %d", u.Cobrables+u.NoCobrables, u.Total)
	}
	if u.Pagaron != 1 || u.NoPagaron != 1 {
		t.Errorf("de los cobrables pagaron %d y no pagaron %d, quería 1 y 1", u.Pagaron, u.NoPagaron)
	}
	if u.Pagaron+u.NoPagaron != u.Cobrables {
		t.Errorf("pagaron + no pagaron = %d y los cobrables son %d", u.Pagaron+u.NoPagaron, u.Cobrables)
	}
	if u.NoCobrablesQuePagaron != 1 {
		t.Errorf("no cobrables que pagaron = %d, quería 1: son los que más confunden al cuadrar",
			u.NoCobrablesQuePagaron)
	}
}

// EL TRAMO SE MIDE AL EMPEZAR EL MES, NO HOY.
//
// Es la diferencia entre medir trabajo y medir el resultado del trabajo: quien paga sale de
// mora, así que con el tramo de hoy todo lo cobrado aparecería en «Al día» y los tramos
// profundos saldrían siempre en cero, como si nadie hubiera recuperado nunca nada difícil.
func TestElTramoSeMideAlEmpezarElMesYNoHoy(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	sembrarTramos(t, repo, empresaID)

	filas := []FilaContrato{{Numero: "CO910020", Cliente: "MOROSO QUE PAGÓ", Cuota: decimal.RequireFromString("1000")}}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	// Un cargo que venció mucho antes del mes medido: al 1 de noviembre llevaba 200 días.
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado)
		SELECT $1::uuid, id, '2026-04', DATE '2026-04-15', 1000, 1000, 'SALDADO'
		  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = 'CO910020'`, empresaID); err != nil {
		t.Fatalf("cargo: %v", err)
	}
	// Y lo pagó DENTRO del mes medido: hoy el cargo está saldado y el contrato está al día.
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
		SELECT $1::uuid, id, DATE '2026-11-20', 1000, 'APLICADO'
		  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = 'CO910020'`, empresaID); err != nil {
		t.Fatalf("cobro: %v", err)
	}

	tramos, err := repo.EfectividadPorTramo(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("por tramo: %v", err)
	}
	var donde string
	for _, tr := range tramos {
		if tr.EsTotal && tr.ContratosCobrables > 0 {
			donde = tr.Codigo
		}
	}
	// 200 días de mora al 1 de noviembre: Legal +180. Si se midiera con el estado de hoy
	// —cargo saldado, cero mora— caería en AL_DIA y el esfuerzo de cobrarlo desaparecería.
	if donde != "LEGAL" {
		t.Errorf("el contrato quedó en el tramo %q; al empezar el mes llevaba 200 días de mora, "+
			"así que va en LEGAL: medirlo con el estado de hoy borra el trabajo de cobrarlo", donde)
	}
}

// LA FILA DEL TOTAL NO ES LA DE «SIN ASIGNAR», aunque las dos vengan sin gestor. Mezclarlas
// hacía aparecer el mismo tramo dos veces en la pantalla.
func TestElTotalPorTramoNoSeConfundeConSinAsignar(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	gestor := gestorDePrueba(t, repo, empresaID, "Tatiana Yescas")
	sembrarTramos(t, repo, empresaID)

	filas := []FilaContrato{
		{Numero: "CO910030", Cliente: "CON DUEÑO", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910031", Cliente: "SIN DUEÑO", Cuota: decimal.RequireFromString("1000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	if _, err := repo.AsignarGestorAContratos(ctx, empresaID, []string{"CO910030"}, gestor,
		"11111111-1111-1111-1111-111111111111"); err != nil {
		t.Fatalf("asignar: %v", err)
	}

	tramos, err := repo.EfectividadPorTramo(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("por tramo: %v", err)
	}
	totales, sinDuenio := 0, 0
	for _, tr := range tramos {
		switch {
		case tr.EsTotal:
			totales += tr.ContratosCobrables
		case tr.GestorID == "":
			sinDuenio += tr.ContratosCobrables
		}
	}
	if totales != 2 {
		t.Errorf("las filas de total suman %d contratos, quería 2 (toda la cartera)", totales)
	}
	if sinDuenio != 1 {
		t.Errorf("las filas sin dueño suman %d, quería 1", sinDuenio)
	}
}

// LA DESCARGA TRAE TODOS LOS CONTRATOS, medidos y no medidos, y dice POR QUÉ uno no se midió.
// Es el archivo con el que la Jefatura revisa «cualquier pormenor».
func TestLaDescargaTraeLosQueNoSeMidenConSuRazon(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	filas := []FilaContrato{
		{Numero: "CO910040", Cliente: "CON CUOTA", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910041", Cliente: "SIN CUOTA", Cuota: decimal.Zero},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	lista, err := repo.CarteraMedidaDelMes(ctx, empresaID, "2026-11", "")
	if err != nil {
		t.Fatalf("cartera medida: %v", err)
	}
	if len(lista) != 2 {
		t.Fatalf("la descarga trajo %d filas, quería 2: los no medidos también van", len(lista))
	}
	for _, f := range lista {
		switch f.Numero {
		case "CO910040":
			if !f.Cobrable || f.PorQueNo != "" {
				t.Errorf("el contrato con cuota salió como no cobrable (%q)", f.PorQueNo)
			}
		case "CO910041":
			if f.Cobrable {
				t.Errorf("el contrato sin cuota salió como cobrable")
			}
			if f.PorQueNo == "" {
				t.Errorf("no dice por qué no se midió: el archivo es para entender, no para adivinar")
			}
		}
		if f.Gestor == "" {
			t.Errorf("%s salió con el gestor en blanco; va «Sin asignar»", f.Numero)
		}
	}
}

// UN CONTRATO SIN CUOTAS GENERADAS NO ESTÁ «AL DÍA»: no se sabe en qué está.
//
// Medido el 23-dic-2026: de los 5.495 contratos que la pantalla ponía en «Al día», 2.211 no
// tenían ni una cuota generada. Se veía como salud lo que era falta de información, y encima en
// el tramo que más dinero mueve.
func TestSinCuotasGeneradasNoEsEstarAlDia(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	sembrarTramos(t, repo, empresaID)

	filas := []FilaContrato{
		{Numero: "CO910050", Cliente: "CON CUOTAS", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910051", Cliente: "SIN CUOTAS", Cuota: decimal.RequireFromString("1000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	// Solo al primero se le generan cuotas; el segundo queda sin ninguna.
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado)
		SELECT $1::uuid, id, '2026-11', DATE '2026-11-20', 1000, 0, 'ABIERTO'
		  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = 'CO910050'`, empresaID); err != nil {
		t.Fatalf("cargo: %v", err)
	}

	tramos, err := repo.EfectividadPorTramo(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("por tramo: %v", err)
	}
	porCodigo := map[string]int{}
	for _, tr := range tramos {
		if tr.EsTotal {
			porCodigo[tr.Codigo] = tr.ContratosCobrables
		}
	}
	if porCodigo["AL_DIA"] != 1 {
		t.Errorf("«Al día» tiene %d contratos, quería 1: solo el que tiene cuotas generadas",
			porCodigo["AL_DIA"])
	}
	if porCodigo["SIN_CARGOS"] != 1 {
		t.Errorf("«Sin cuotas generadas» tiene %d, quería 1: el que no tiene cuotas va aparte "+
			"y no mezclado con los sanos", porCodigo["SIN_CARGOS"])
	}
}

// EL ROLL RATE: si la cartera sanó o se deterioró. Mide algo que la efectividad no ve, porque
// se puede cobrar mucho y aun así terminar el mes peor que como se empezó.
func TestElRollRateDiceSiLaCarteraEmpeoroOMejoro(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	sembrarTramos(t, repo, empresaID)

	filas := []FilaContrato{
		{Numero: "CO910060", Cliente: "EMPEORA", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910061", Cliente: "MEJORA", Cuota: decimal.RequireFromString("1000")},
		{Numero: "CO910062", Cliente: "SIN CUOTAS", Cuota: decimal.RequireFromString("1000")},
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, resolucionVacia()); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	cargo := func(numero, periodo, vence, estado string, aplicado int) {
		t.Helper()
		if _, err := repo.pool.Exec(ctx, `
			INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, monto_aplicado, estado)
			SELECT $1::uuid, id, $3, $4::date, 1000, $5::numeric, $6
			  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = $2`,
			empresaID, numero, periodo, vence, aplicado, estado); err != nil {
			t.Fatalf("cargo de %s: %v", numero, err)
		}
	}
	// EMPEORA: al 1-nov está al día (su cuota todavía no vencía) y al 1-dic lleva 21 días de
	// atraso, que con los tramos sembrados es «Temprano 16-30».
	cargo("CO910060", "2026-11", "2026-11-10", "ABIERTO", 0)
	// MEJORA: al 1-nov arrastra 200 días desde abril —«Legal +180»— y lo paga dentro del mes,
	// así que al 1-dic ya no debe nada vencido y aparece al día.
	cargo("CO910061", "2026-04", "2026-04-15", "SALDADO", 1000)
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto, estado)
		SELECT $1::uuid, id, DATE '2026-11-10', 1000, 'APLICADO'
		  FROM contrato_cxc WHERE empresa_id = $1::uuid AND numero = 'CO910061'`, empresaID); err != nil {
		t.Fatalf("cobro: %v", err)
	}
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cobro_aplicacion (empresa_id, cobro_id, cargo_id, monto)
		SELECT $1::uuid, k.id, g.id, 1000
		  FROM cobro_cxc k JOIN contrato_cxc c ON c.id = k.contrato_id
		  JOIN cargo_cxc g ON g.contrato_id = c.id
		 WHERE k.empresa_id = $1::uuid AND c.numero = 'CO910061'`, empresaID); err != nil {
		t.Fatalf("aplicación: %v", err)
	}

	rr, err := repo.RollRateDelMes(ctx, empresaID, "2026-11")
	if err != nil {
		t.Fatalf("roll rate: %v", err)
	}
	if rr.Empeoraron != 1 {
		t.Errorf("empeoraron %d, quería 1: el que estaba al día y terminó atrasado", rr.Empeoraron)
	}
	if rr.Mejoraron != 1 {
		t.Errorf("mejoraron %d, quería 1: el moroso que pagó y quedó al día", rr.Mejoraron)
	}
	// EL CONTRATO SIN CUOTAS NO SE CUENTA COMO ESTABLE: no se sabe su tramo en ninguna de las
	// dos fechas, y darlo por estable sería inventar estabilidad.
	if rr.SinMedir != 1 {
		t.Errorf("sin medir %d, quería 1: el contrato sin cuotas generadas", rr.SinMedir)
	}
	if rr.SeMantuvieron != 0 {
		t.Errorf("se mantuvieron %d, quería 0", rr.SeMantuvieron)
	}
}
