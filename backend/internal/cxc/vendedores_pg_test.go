package cxc

// EL REPORTE DE VENDEDORES, contra base de verdad (23-dic-2026).
//
// Lo que se prueba acá no son fórmulas sueltas: es que la consulta diga lo que la Jefatura
// definió. «Una venta efectiva es aquella que pagó su primera cuota» — colocar no es vender—,
// y una venta demasiado reciente no se juzga todavía, porque el arranque puede tardar.

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// canalCon crea una forma de pago con su plazo de arranque y devuelve el id. Desde la mig 0149
// el plazo es del canal, no del reporte: una prueba que no declara canal está probando el caso
// «sin forma de pago», que es otro.
func canalCon(t *testing.T, repo *pgRepository, empresaID, nombre string, dias int) string {
	t.Helper()
	var id string
	if err := repo.pool.QueryRow(context.Background(),
		`INSERT INTO cxc_forma_pago (empresa_id, nombre, dias_arranque_esperado)
		 VALUES ($1::uuid, $2, $3)
		 ON CONFLICT (empresa_id, nombre)
		 DO UPDATE SET dias_arranque_esperado = EXCLUDED.dias_arranque_esperado
		 RETURNING id::text`, empresaID, nombre, dias).Scan(&id); err != nil {
		t.Fatalf("crear canal %s: %v", nombre, err)
	}
	return id
}

func TestElReporteDeVendedoresDistingueColocarDeVender(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación Solidarista", 90)

	// Tres contratos del mismo vendedor, colocados hace rato (ya se pueden juzgar) y uno de ayer.
	viejo := time.Now().AddDate(0, -6, 0).Format("2006-01-02")
	ayer := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "V1", Cliente: "Pagó", Cuota: decimal.RequireFromString("5000"),
			FechaInicial: viejo, VendedorOrigen: "ANA", FormaPago: "Descuento por Asociación Solidarista"},
		{Numero: "V2", Cliente: "No pagó nunca", Cuota: decimal.RequireFromString("3000"),
			FechaInicial: viejo, VendedorOrigen: "ANA", FormaPago: "Descuento por Asociación Solidarista"},
		{Numero: "V3", Cliente: "Vendido ayer", Cuota: decimal.RequireFromString("7000"),
			FechaInicial: ayer, VendedorOrigen: "ANA", FormaPago: "Descuento por Asociación Solidarista"},
		{Numero: "V4", Cliente: "De otro", Cuota: decimal.RequireFromString("9000"),
			FechaInicial: viejo, VendedorOrigen: "BEATRIZ", FormaPago: "Descuento por Asociación Solidarista"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{"Descuento por Asociación Solidarista": canal}, Asociaciones: map[string]string{},
		Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar contratos: %v", err)
	}

	// Solo V1 pagó.
	var contratoV1 string
	if err := repo.pool.QueryRow(ctx,
		`SELECT id::text FROM contrato_cxc WHERE empresa_id=$1::uuid AND numero='V1'`,
		empresaID).Scan(&contratoV1); err != nil {
		t.Fatalf("buscar V1: %v", err)
	}
	if _, err := repo.pool.Exec(ctx,
		`INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto)
		 VALUES ($1::uuid, $2::uuid, CURRENT_DATE, 5000)`,
		empresaID, contratoV1); err != nil {
		t.Fatalf("cobro: %v", err)
	}

	rep, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar vendedores: %v", err)
	}
	porNombre := map[string]Vendedor{}
	for _, v := range rep.Items {
		porNombre[v.Nombre] = v
	}

	ana, ok := porNombre["ANA"]
	if !ok {
		t.Fatalf("ANA no salió en el reporte")
	}
	if ana.Colocados != 3 {
		t.Errorf("colocados = %d, esperaba 3", ana.Colocados)
	}
	if !ana.CuotaColocada.Equal(decimal.RequireFromString("15000")) {
		t.Errorf("cuota colocada = %s, esperaba 15000", ana.CuotaColocada)
	}
	// LA REGLA: solo cuenta como venta el que pagó.
	if ana.Arrancaron != 1 {
		t.Errorf("arrancaron = %d, esperaba 1: colocar no es vender", ana.Arrancaron)
	}
	// El de ayer no se juzga: el arranque puede tardar hasta 90 días.
	if ana.EnEspera != 1 {
		t.Errorf("en espera = %d, esperaba 1 (el colocado ayer)", ana.EnEspera)
	}
	// Y por eso el porcentaje se calcula sobre 2, no sobre 3: 1 de 2 = 50 %.
	if ana.PctArranque != "50" {
		t.Errorf("pct arranque = %q, esperaba 50: el denominador son los que YA se pueden "+
			"juzgar, no todos los colocados", ana.PctArranque)
	}

	if _, ok := porNombre["BEATRIZ"]; !ok {
		t.Errorf("BEATRIZ no salió: cada vendedor es su propia fila")
	}
	if rep.ConVendedor != 4 {
		t.Errorf("contratos con vendedor = %d, esperaba 4", rep.ConVendedor)
	}
}

// Si TODO lo que colocó es reciente, no hay porcentaje: un 0 % diría que fracasó quien todavía
// no ha tenido oportunidad de cobrar nada.
func TestUnVendedorTodoRecienteNoTienePorcentaje(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	// Canal de asociación: 90 días de espera, el caso que la Jefatura describió.
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación Solidarista", 90)
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "N1", Cliente: "Nuevo", Cuota: decimal.RequireFromString("5000"),
			FechaInicial: time.Now().Format("2006-01-02"), VendedorOrigen: "CARLOS",
			FormaPago: "Descuento por Asociación Solidarista"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{"Descuento por Asociación Solidarista": canal}, Asociaciones: map[string]string{},
		Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	rep, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if len(rep.Items) != 1 {
		t.Fatalf("esperaba 1 vendedor, hay %d", len(rep.Items))
	}
	if rep.Items[0].PctArranque != "" {
		t.Errorf("pct = %q, esperaba vacío: sin nadie a quien juzgar no hay porcentaje",
			rep.Items[0].PctArranque)
	}
	if rep.Items[0].EnEspera != 1 {
		t.Errorf("en espera = %d, esperaba 1", rep.Items[0].EnEspera)
	}
}

// EL PORCENTAJE NO PUEDE PASAR DEL 100 %.
//
// Se vio en datos de verdad el 23-dic-2026, en cuanto entró el maestro completo: un vendedor
// marcaba 140,8 %. La causa era de aritmética, no de datos: el numerador contaba TODOS los que
// pagaron —los recién colocados incluidos— y el denominador dejaba fuera a esos mismos. Un
// contrato de ayer que ya pagó sumaba arriba y no abajo.
//
// Importa más de lo que parece: ese número va a llevar plata. Un vendedor con 140 % de arranque
// cobraría por ventas que todavía no se pueden juzgar.
func TestElArranqueNuncaPasaDelCien(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación Solidarista", 90)

	viejo := time.Now().AddDate(0, -6, 0).Format("2006-01-02")
	ayer := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	// Uno viejo que NO pagó, y dos de ayer que SÍ. Con la fórmula vieja: 2 arrancados sobre 1
	// juzgable = 200 %.
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "P1", Cliente: "Viejo sin pagar", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: viejo, VendedorOrigen: "CARLA", FormaPago: "Descuento por Asociación Solidarista"},
		{Numero: "P2", Cliente: "De ayer, ya pagó", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: ayer, VendedorOrigen: "CARLA", FormaPago: "Descuento por Asociación Solidarista"},
		{Numero: "P3", Cliente: "De ayer, ya pagó", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: ayer, VendedorOrigen: "CARLA", FormaPago: "Descuento por Asociación Solidarista"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{"Descuento por Asociación Solidarista": canal}, Asociaciones: map[string]string{},
		Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	for _, n := range []string{"P2", "P3"} {
		var id string
		if err := repo.pool.QueryRow(ctx,
			`SELECT id::text FROM contrato_cxc WHERE empresa_id=$1::uuid AND numero=$2`,
			empresaID, n).Scan(&id); err != nil {
			t.Fatalf("buscar %s: %v", n, err)
		}
		if _, err := repo.pool.Exec(ctx,
			`INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto)
			 VALUES ($1::uuid, $2::uuid, CURRENT_DATE, 1000)`, empresaID, id); err != nil {
			t.Fatalf("cobro de %s: %v", n, err)
		}
	}

	rep, err := repo.ListarVendedores(ctx, empresaID,
		time.Now().AddDate(-1, 0, 0).Format("2006-01-02"),
		time.Now().Format("2006-01-02"), FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}

	var carla *Vendedor
	for i := range rep.Items {
		if rep.Items[i].Nombre == "CARLA" {
			carla = &rep.Items[i]
		}
	}
	if carla == nil {
		t.Fatal("CARLA no apareció en el reporte")
	}
	// Los dos de ayer SÍ se cuentan como arrancados: es verdad que pagaron, y esconderlo sería
	// otra mentira. Lo que no hacen es entrar en el porcentaje.
	if carla.Arrancaron != 2 {
		t.Errorf("arrancaron: esperaba 2, hubo %d", carla.Arrancaron)
	}
	if carla.EnEspera != 2 {
		t.Errorf("en espera: esperaba 2, hubo %d", carla.EnEspera)
	}
	// 0 arrancados entre los juzgables, sobre 1 juzgable = 0 %.
	if carla.PctArranque != "0" {
		t.Errorf("porcentaje: esperaba 0, hubo %q", carla.PctArranque)
	}
	if d, err := decimal.NewFromString(carla.PctArranque); err == nil {
		if d.GreaterThan(decimal.NewFromInt(100)) {
			t.Errorf("un arranque de %s %% es imposible: nadie arranca más contratos de los que tiene", carla.PctArranque)
		}
	}
}

// CADA CANAL TIENE SU PROPIO PLAZO (mig 0149).
//
// La Jefatura lo corrigió el 23-dic-2026: «hay formas de pagos que tienen sus excepciones,
// porque hay otros que solo 1 día es». Un débito automático se cobra de una vez; una venta por
// descuento solidarista espera la planilla de la asociación, que puede tardar un trimestre.
//
// Con un plazo único, el vendedor de asociaciones aparecería fracasando durante tres meses por
// algo que no depende de él. Esta prueba fija justo eso: DOS contratos colocados el mismo día,
// con el mismo vendedor, uno de cada canal, se tratan distinto.
func TestCadaCanalTieneSuPlazoDeArranque(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	lento := canalCon(t, repo, empresaID, "Descuento por Asociación Solidarista", 90)
	rapido := canalCon(t, repo, empresaID, "Débito Automático", 1)

	// Los dos de hace 10 días: dentro del plazo de la asociación, fuera del plazo del débito.
	haceDiez := time.Now().AddDate(0, 0, -10).Format("2006-01-02")
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "C1", Cliente: "Por asociación", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: haceDiez, VendedorOrigen: "DORA",
			FormaPago: "Descuento por Asociación Solidarista"},
		{Numero: "C2", Cliente: "Por débito", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: haceDiez, VendedorOrigen: "DORA", FormaPago: "Débito Automático"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{
			"Descuento por Asociación Solidarista": lento,
			"Débito Automático":                    rapido,
		},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	rep, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	var dora *Vendedor
	for i := range rep.Items {
		if rep.Items[i].Nombre == "DORA" {
			dora = &rep.Items[i]
		}
	}
	if dora == nil {
		t.Fatal("DORA no apareció")
	}
	if dora.Colocados != 2 {
		t.Fatalf("colocados: esperaba 2, hubo %d", dora.Colocados)
	}
	// UNO en espera (el de asociación, que tiene 90 días) y UNO juzgable (el de débito, 1 día).
	// Si el plazo volviera a ser único, este número sería 0 o 2, nunca 1.
	if dora.EnEspera != 1 {
		t.Errorf("en espera: esperaba 1 —solo el de asociación—, hubo %d", dora.EnEspera)
	}

	// Y el reporte dice qué plazo aplicó a cada canal, para que la pantalla pueda explicarlo.
	plazos := map[string]int{}
	for _, p := range rep.Plazos {
		plazos[p.FormaPago] = p.Dias
	}
	if plazos["Descuento por Asociación Solidarista"] != 90 {
		t.Errorf("plazo de asociación: esperaba 90, hubo %d", plazos["Descuento por Asociación Solidarista"])
	}
	if plazos["Débito Automático"] != 1 {
		t.Errorf("plazo de débito: esperaba 1, hubo %d", plazos["Débito Automático"])
	}
}

// PMC Y PMP: LOS DOS PERÍODOS MEDIOS QUE PIDIÓ LA JEFATURA (23-dic-2026).
//
//	PMC — días entre la venta y su PRIMERA cuota pagada. «Desde el momento que se colocó la
//	      venta», como ella lo definió. Mide el arranque.
//	PMP — días entre una cuota pagada y la siguiente. Dice si la cartera sigue pagando con
//	      ritmo o se va espaciando.
//
// Y LO QUE MÁS IMPORTA DE ESTA PRUEBA: los dos se miden SOLO donde el dato alcanza. Hoy los
// cobros cargados son de un mes; si el PMC se calculara sobre una venta de enero cuyo único
// cobro visible es de noviembre, diría «300 días» cuando lo cierto es que no se sabe, porque
// los cobros de febrero a octubre no están cargados. Un número inventado es peor que un vacío.
func TestPMCyPMPSoloSeMidenDondeElDatoAlcanza(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Débito Automático", 1)

	// ELENA tiene dos contratos: uno colocado ANTES del primer cobro que el sistema conoce
	// (su PMC no se puede saber) y otro colocado después (ese sí).
	viejo := time.Now().AddDate(0, 0, -200).Format("2006-01-02")
	reciente := time.Now().AddDate(0, 0, -40).Format("2006-01-02")
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "M1", Cliente: "Vendido hace 200 días", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: viejo, VendedorOrigen: "ELENA", FormaPago: "Débito Automático"},
		{Numero: "M2", Cliente: "Vendido hace 40 días", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: reciente, VendedorOrigen: "ELENA", FormaPago: "Débito Automático"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Débito Automático": canal},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	id := func(num string) string {
		var x string
		if err := repo.pool.QueryRow(ctx,
			`SELECT id::text FROM contrato_cxc WHERE empresa_id=$1::uuid AND numero=$2`,
			empresaID, num).Scan(&x); err != nil {
			t.Fatalf("buscar %s: %v", num, err)
		}
		return x
	}
	// La fecha se calcula en Go, igual que la del contrato. Si una viniera de CURRENT_DATE y la
	// otra del reloj de la máquina, la resta se correría un día cuando la base corre en otra
	// zona horaria —pasó al escribir esta prueba: daba 11 donde debía dar 10—.
	cobro := func(contrato string, diasAtras int) {
		if _, err := repo.pool.Exec(ctx,
			`INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto)
			 VALUES ($1::uuid, $2::uuid, $3::date, 1000)`,
			empresaID, contrato, time.Now().AddDate(0, 0, -diasAtras).Format("2006-01-02")); err != nil {
			t.Fatalf("cobro: %v", err)
		}
	}

	// El primer cobro que el sistema conoce es de hace 60 días: ahí arranca la cobertura. El
	// contrato viejo (200 días) quedó colocado ANTES de esa fecha, así que sobre él no se sabe
	// cuándo pagó por primera vez de verdad —los cobros anteriores no están cargados—.
	cobro(id("M1"), 60)
	// El reciente (40 días) pagó a los 10 días de la venta: 40 − 30 = 10. Y volvió a pagar a
	// los 15 días del primer pago.
	cobro(id("M2"), 30)
	cobro(id("M2"), 15)

	rep, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	var elena *Vendedor
	for i := range rep.Items {
		if rep.Items[i].Nombre == "ELENA" {
			elena = &rep.Items[i]
		}
	}
	if elena == nil {
		t.Fatal("ELENA no apareció")
	}

	// PMC sobre UN solo contrato: el reciente. El viejo queda fuera porque sobre él no se sabe.
	if elena.PMCBase != 1 {
		t.Errorf("base del PMC: esperaba 1 —solo el contrato posterior al primer cobro—, hubo %d",
			elena.PMCBase)
	}
	if elena.PMCDias != "10" {
		t.Errorf("PMC: esperaba 10 días (vendido hace 40, pagó hace 30), hubo %q", elena.PMCDias)
	}
	// PMP sobre el único contrato con dos cobros: 30 − 15 = 15 días entre uno y otro.
	if elena.PMPBase != 1 {
		t.Errorf("base del PMP: esperaba 1 —solo el que pagó dos veces—, hubo %d", elena.PMPBase)
	}
	if elena.PMPDias != "15" {
		t.Errorf("PMP: esperaba 15 días entre cuotas, hubo %q", elena.PMPDias)
	}
	// Y la cuota media, que separa a quien trae muchas ventas chicas de quien trae pocas grandes.
	if elena.CuotaMedia.String() != "1000" {
		t.Errorf("cuota media: esperaba 1000, hubo %s", elena.CuotaMedia)
	}
}

// SIN DOS COBROS NO HAY PMP, Y SIN COBROS NO HAY PMC. El vacío es la respuesta honesta: con un
// solo pago no existe un intervalo que medir, y poner 0 diría «paga todos los días».
func TestSinDatosSuficientesLosPeriodosMediosQuedanVacios(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Débito Automático", 1)

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "S1", Cliente: "Nunca pagó", Cuota: decimal.RequireFromString("2000"),
			FechaInicial:   time.Now().AddDate(0, 0, -50).Format("2006-01-02"),
			VendedorOrigen: "FABIO", FormaPago: "Débito Automático"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Débito Automático": canal},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	rep, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	var fabio *Vendedor
	for i := range rep.Items {
		if rep.Items[i].Nombre == "FABIO" {
			fabio = &rep.Items[i]
		}
	}
	if fabio == nil {
		t.Fatal("FABIO no apareció")
	}
	if fabio.PMCDias != "" || fabio.PMCBase != 0 {
		t.Errorf("PMC: esperaba vacío sin cobros, hubo %q sobre %d", fabio.PMCDias, fabio.PMCBase)
	}
	if fabio.PMPDias != "" || fabio.PMPBase != 0 {
		t.Errorf("PMP: esperaba vacío sin cobros, hubo %q sobre %d", fabio.PMPDias, fabio.PMPBase)
	}
}

// EL MES A MES: LA COSECHA, NO EL CALENDARIO DE PAGOS.
//
// La Jefatura: «mes a mes se mide la cantidad de ventas colocadas y la cantidad de ventas que se
// cobró de ese vendedor».
//
// La decisión que esta prueba fija: una venta se cuenta en el mes que SE COLOCÓ, aunque haya
// pagado meses después. La pregunta que el reporte contesta es «de lo que vendí en marzo, cuánto
// resultó bueno»; contar el cobro en el mes del cobro mezclaría cosechas y haría imposible
// juzgar un mes de ventas.
func TestElMesAMesCuentaLaVentaEnElMesQueSeColoco(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Débito Automático", 1)

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "H1", Cliente: "De marzo, pagó en junio", Cuota: decimal.RequireFromString("4000"),
			FechaInicial: "2026-03-10", VendedorOrigen: "GLORIA", FormaPago: "Débito Automático"},
		{Numero: "H2", Cliente: "De marzo, nunca pagó", Cuota: decimal.RequireFromString("6000"),
			FechaInicial: "2026-03-20", VendedorOrigen: "GLORIA", FormaPago: "Débito Automático"},
		{Numero: "H3", Cliente: "De abril, pagó", Cuota: decimal.RequireFromString("5000"),
			FechaInicial: "2026-04-05", VendedorOrigen: "GLORIA", FormaPago: "Débito Automático"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Débito Automático": canal},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	for _, x := range []struct{ num, fecha string }{{"H1", "2026-06-15"}, {"H3", "2026-05-02"}} {
		var id string
		if err := repo.pool.QueryRow(ctx,
			`SELECT id::text FROM contrato_cxc WHERE empresa_id=$1::uuid AND numero=$2`,
			empresaID, x.num).Scan(&id); err != nil {
			t.Fatalf("buscar %s: %v", x.num, err)
		}
		if _, err := repo.pool.Exec(ctx,
			`INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto)
			 VALUES ($1::uuid, $2::uuid, $3::date, 1000)`, empresaID, id, x.fecha); err != nil {
			t.Fatalf("cobro de %s: %v", x.num, err)
		}
	}

	hist, err := repo.HistorialDeVendedor(ctx, empresaID, "GLORIA", "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatalf("historial: %v", err)
	}
	porMes := map[string]MesDelVendedor{}
	for _, m := range hist.Meses {
		porMes[m.Mes] = m
	}

	// H1 pagó en JUNIO pero se vendió en MARZO: cuenta en marzo. Si apareciera un mes de junio
	// con una venta, la cosecha estaría mezclada.
	if _, hayJunio := porMes["2026-06"]; hayJunio {
		t.Error("apareció un mes de junio: el cobro de junio se está contando como venta de junio")
	}
	marzo := porMes["2026-03"]
	if marzo.Colocadas != 2 {
		t.Errorf("marzo colocadas: esperaba 2, hubo %d", marzo.Colocadas)
	}
	if marzo.Cobradas != 1 {
		t.Errorf("marzo cobradas: esperaba 1 —solo H1 pagó—, hubo %d", marzo.Cobradas)
	}
	if marzo.CuotaColocada.String() != "10000" {
		t.Errorf("marzo cuota: esperaba 10000, hubo %s", marzo.CuotaColocada)
	}
	abril := porMes["2026-04"]
	if abril.Colocadas != 1 || abril.Cobradas != 1 {
		t.Errorf("abril: esperaba 1 colocada y 1 cobrada, hubo %d y %d", abril.Colocadas, abril.Cobradas)
	}
	// Solo los meses con ventas: un mes sin nada no ocupa una fila vacía.
	if len(hist.Meses) != 2 {
		t.Errorf("meses: esperaba 2 (marzo y abril), hubo %d", len(hist.Meses))
	}
}

// LOS FILTROS, LOS TOTALES Y EL DESGLOSE POR CANAL (24-dic-2026).
//
// La Jefatura: «sería bueno colocar el total de cada rubro abajo sin que esté neteado, y
// filtros», y «al abrir el vendedor lo ideal es que muestre otros datos que no se ven si no se
// abre, como cantidad de ventas por método de pago».
func TestFiltrosTotalesYDesglosePorCanal(t *testing.T) {
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()
	lento := canalCon(t, repo, empresaID, "Descuento por Asociación Solidarista", 90)
	rapido := canalCon(t, repo, empresaID, "Débito Automático", 1)

	viejo := time.Now().AddDate(0, 0, -150).Format("2006-01-02")
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "F1", Cliente: "A", Cuota: decimal.RequireFromString("1000"),
			FechaInicial: viejo, VendedorOrigen: "HILDA", FormaPago: "Débito Automático",
			TipoServicio: "PLANES"},
		{Numero: "F2", Cliente: "B", Cuota: decimal.RequireFromString("2000"),
			FechaInicial: viejo, VendedorOrigen: "HILDA",
			FormaPago: "Descuento por Asociación Solidarista", TipoServicio: "ESCAPADITAS"},
		{Numero: "F3", Cliente: "C", Cuota: decimal.RequireFromString("3000"),
			FechaInicial: viejo, VendedorOrigen: "IVAN", FormaPago: "Débito Automático",
			TipoServicio: "PLANES"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago: map[string]string{
			"Débito Automático":                    rapido,
			"Descuento por Asociación Solidarista": lento,
		},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	// ── Sin filtro: los totales suman las dos filas ────────────────────────────────────────
	rep, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if rep.Totales.Vendedores != 2 {
		t.Errorf("vendedores: esperaba 2, hubo %d", rep.Totales.Vendedores)
	}
	if rep.Totales.Colocados != 3 {
		t.Errorf("colocados: esperaba 3, hubo %d", rep.Totales.Colocados)
	}
	// EN BRUTO: 1000 + 2000 + 3000, sin descontar nada.
	if rep.Totales.CuotaColocada.String() != "6000" {
		t.Errorf("cuota total: esperaba 6000, hubo %s", rep.Totales.CuotaColocada)
	}
	// Y el total tiene que sumar exactamente lo que muestran las filas: un pie que no cuadra
	// con sus propias líneas destruye la confianza en toda la pantalla.
	suma := 0
	for _, v := range rep.Items {
		suma += v.Colocados
	}
	if suma != rep.Totales.Colocados {
		t.Errorf("el total (%d) no suma lo que muestran las filas (%d)", rep.Totales.Colocados, suma)
	}

	// ── Filtro por forma de pago ───────────────────────────────────────────────────────────
	soloDebito, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31",
		FiltrosVendedores{FormaPagoID: rapido})
	if err != nil {
		t.Fatalf("filtrar por canal: %v", err)
	}
	if soloDebito.Totales.Colocados != 2 {
		t.Errorf("solo débito: esperaba 2 contratos, hubo %d", soloDebito.Totales.Colocados)
	}
	// Y los plazos del pie también se recortan: si no, diría «90 días en asociaciones» cuando
	// las asociaciones quedaron fuera del filtro.
	for _, p := range soloDebito.Plazos {
		if p.FormaPago != "Débito Automático" {
			t.Errorf("el pie menciona %q, que el filtro dejó fuera", p.FormaPago)
		}
	}

	// ── Filtro por tipo de servicio y por nombre ───────────────────────────────────────────
	soloEsc, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31",
		FiltrosVendedores{TipoServicio: "ESCAPADITAS"})
	if err != nil {
		t.Fatalf("filtrar por servicio: %v", err)
	}
	if soloEsc.Totales.Colocados != 1 {
		t.Errorf("solo escapaditas: esperaba 1, hubo %d", soloEsc.Totales.Colocados)
	}
	porNombre, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31",
		FiltrosVendedores{Q: "hil"})
	if err != nil {
		t.Fatalf("buscar: %v", err)
	}
	if porNombre.Totales.Vendedores != 1 || porNombre.Items[0].Nombre != "HILDA" {
		t.Errorf("buscar «hil»: esperaba solo a HILDA, hubo %d", porNombre.Totales.Vendedores)
	}

	// ── El desglose por canal al abrir ─────────────────────────────────────────────────────
	hist, err := repo.HistorialDeVendedor(ctx, empresaID, "HILDA", "2000-01-01", "2999-12-31")
	if err != nil {
		t.Fatalf("historial: %v", err)
	}
	if len(hist.PorFormaPago) != 2 {
		t.Fatalf("formas de pago de HILDA: esperaba 2, hubo %d", len(hist.PorFormaPago))
	}
	// Ordenado por cantidad: con una cada uno, al menos tienen que estar los dos nombres.
	canales := map[string]int{}
	for _, c := range hist.PorFormaPago {
		canales[c.Nombre] = c.Colocadas
	}
	if canales["Débito Automático"] != 1 || canales["Descuento por Asociación Solidarista"] != 1 {
		t.Errorf("desglose por canal: %v", canales)
	}
	servicios := map[string]int{}
	for _, c := range hist.PorTipoServicio {
		servicios[c.Nombre] = c.Colocadas
	}
	if servicios["PLANES"] != 1 || servicios["ESCAPADITAS"] != 1 {
		t.Errorf("desglose por servicio: %v", servicios)
	}
}

// EL PROMEDIO DEL PIE SE PESA POR SU BASE. Un promedio simple daría el mismo peso al vendedor
// que colocó 800 contratos y al que colocó 2, y el total diría algo que ninguna fila dice.
func TestElPeriodoMedioDelPieSePesaPorSuBase(t *testing.T) {
	tot := sumarVendedores([]Vendedor{
		{PMCDias: "10", PMCBase: 90, Colocados: 90},
		{PMCDias: "100", PMCBase: 10, Colocados: 10},
	})
	// Ponderado: (10×90 + 100×10) / 100 = 19. Un promedio simple daría 55.
	if tot.PMCDias != "19" {
		t.Errorf("PMC del pie = %q, esperaba 19 (ponderado); 55 sería el promedio simple", tot.PMCDias)
	}
}

// SIN FILAS NO HAY TOTALES INVENTADOS: todo en cero y los promedios vacíos.
func TestElPieDeUnaTablaVaciaNoInventaNada(t *testing.T) {
	tot := sumarVendedores(nil)
	if tot.Vendedores != 0 || tot.Colocados != 0 {
		t.Errorf("esperaba todo en cero, hubo %d vendedores y %d colocados", tot.Vendedores, tot.Colocados)
	}
	if tot.PMCDias != "" || tot.PMPDias != "" || tot.PctArranque != "" {
		t.Errorf("esperaba promedios vacíos, hubo PMC=%q PMP=%q pct=%q",
			tot.PMCDias, tot.PMPDias, tot.PctArranque)
	}
}

func TestLoCobradoEnElPeriodoNoEsLoCobradoEnTotal(t *testing.T) {
	// EL RECLAMO DE LA JEFATURA, textual: «entre el mismo reporte hay que diferenciar para no
	// mezclar». Su tabla dinámica de noviembre daba ₡437.000 para un vendedor donde el sistema
	// decía ₡752.005. Las dos cifras eran ciertas: ella medía las ventas del mes cobradas EN EL
	// MES, y el sistema sumaba todo lo que esas ventas llevaban cobrado, diciembre incluido.
	//
	// Un número que cambia según quién lo mire, sin que el reporte diga cuál de las dos
	// preguntas contestó, no se puede usar para pagarle a nadie.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "PERIODO")

	c := ventaDe(t, repo, empresaID, vend, "PERIODO", "PE1", "2026-11-05", "5000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, c, "2026-11-20", "5000") // dentro del mes
	pagoDe(t, repo, empresaID, c, "2026-12-20", "5000") // el mes siguiente
	pagoDe(t, repo, empresaID, c, "2026-12-28", "3000") // y otro más

	rep, err := repo.ListarVendedores(ctx, empresaID, "2026-11-01", "2026-11-30",
		FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if len(rep.Items) != 1 {
		t.Fatalf("se esperaba un vendedor, hay %d", len(rep.Items))
	}
	v := rep.Items[0]

	if !v.Recaudado.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("en noviembre entraron ₡5.000 y eso es lo que tiene que decir la columna del "+
			"período; dio %s", v.Recaudado)
	}
	if !v.RecaudadoTotal.Equal(decimal.RequireFromString("13000")) {
		t.Errorf("esas ventas llevan ₡13.000 cobrados en total, y esa cifra tampoco se pierde; "+
			"dio %s", v.RecaudadoTotal)
	}

	// Y la cantidad de pagos, que es lo que la Jefatura pidió ver: «cantidad de pagos basado en
	// el flujo de pagos cargados». Uno en noviembre, no tres.
	if v.PagosEnPeriodo != 1 {
		t.Errorf("en noviembre entró UN pago; dio %d", v.PagosEnPeriodo)
	}

	// El total de la tabla cuenta lo mismo que las filas: si no, el pie contradice al cuerpo.
	if !rep.Totales.Recaudado.Equal(v.Recaudado) ||
		!rep.Totales.RecaudadoTotal.Equal(v.RecaudadoTotal) ||
		rep.Totales.PagosEnPeriodo != v.PagosEnPeriodo {
		t.Errorf("el pie no suma lo mismo que la fila: %s/%s/%d contra %s/%s/%d",
			rep.Totales.Recaudado, rep.Totales.RecaudadoTotal, rep.Totales.PagosEnPeriodo,
			v.Recaudado, v.RecaudadoTotal, v.PagosEnPeriodo)
	}
}

func TestUnContratoQuincenalTraeDosPagosEnElMes(t *testing.T) {
	// «Cantidad de pagos» cuenta PAGOS, no contratos que pagaron: la cartera de Coopeprofa
	// cobra quincenal, así que un solo contrato trae dos entradas al mes. Contando contratos,
	// el número no diría nada sobre el flujo de caja.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "QUINCENAL")

	c := ventaDe(t, repo, empresaID, vend, "QUINCENAL", "QP1", "2026-11-01", "5000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, c, "2026-11-15", "2500")
	pagoDe(t, repo, empresaID, c, "2026-11-30", "2500")

	rep, err := repo.ListarVendedores(ctx, empresaID, "2026-11-01", "2026-11-30",
		FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if rep.Items[0].PagosEnPeriodo != 2 {
		t.Errorf("un contrato quincenal trae DOS pagos en el mes; dio %d",
			rep.Items[0].PagosEnPeriodo)
	}
	if rep.Items[0].Colocados != 1 {
		t.Errorf("pero sigue siendo UN contrato colocado; dio %d", rep.Items[0].Colocados)
	}
}
