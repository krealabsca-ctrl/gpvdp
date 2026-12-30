package cxc

// EL ARRASTRE, contra base de verdad (24-dic-2026).
//
// Las pruebas de acá son el ejemplo que dio la Jefatura, puesto en números: Menganito cobrando
// cuota a cuota y Danol cobrando las cuatro de una vez. Si el motor está bien, los dos terminan
// con la misma participación total y el mes 5 no le paga a nadie.

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// ventaDe coloca un contrato de un vendedor y devuelve su id.
func ventaDe(t *testing.T, repo *pgRepository, empresaID, vendedorID, vendedor, numero,
	fecha, cuota, canal, canalID string) string {
	t.Helper()
	ctx := context.Background()
	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{{
		Numero: numero, Cliente: "Cliente " + numero,
		Cuota:        decimal.RequireFromString(cuota),
		FechaInicial: fecha, VendedorOrigen: vendedor, FormaPago: canal,
	}}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{canal: canalID},
		Asociaciones: map[string]string{},
		Vendedores:   map[string]string{vendedor: vendedorID},
	}); err != nil {
		t.Fatalf("colocar %s: %v", numero, err)
	}
	var id string
	if err := repo.pool.QueryRow(ctx,
		`SELECT id::text FROM contrato_cxc WHERE empresa_id=$1::uuid AND numero=$2`,
		empresaID, numero).Scan(&id); err != nil {
		t.Fatalf("buscar %s: %v", numero, err)
	}
	return id
}

// pagoDe registra un cobro en una fecha concreta.
func pagoDe(t *testing.T, repo *pgRepository, empresaID, contratoID, fecha, monto string) {
	t.Helper()
	if _, err := repo.pool.Exec(context.Background(),
		`INSERT INTO cobro_cxc (empresa_id, contrato_id, fecha_pago, monto)
		 VALUES ($1::uuid, $2::uuid, $3::date, $4::numeric)`,
		empresaID, contratoID, fecha, monto); err != nil {
		t.Fatalf("cobro de %s: %v", fecha, err)
	}
}

func TestElArrastreHaceQueUnaVentaDeEneroPagueEnAbril(t *testing.T) {
	// EL EJEMPLO DE LA JEFATURA, tal cual: «si menganito colocó una venta en enero y en enero le
	// pagó la primera cuota y así sucesivamente hasta abril, el 50 % es para la empresa y el
	// 50 % al vendedor, ya el mes 5 es para la empresa en su totalidad».
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "MENGANITO")

	c := ventaDe(t, repo, empresaID, vend, "MENGANITO", "MG1", "2026-01-10", "5000",
		"Pago en Oficina", canal)
	// Cuota a cuota, de enero a abril. Y una quinta en mayo, que ya no debe pagar nada.
	for _, m := range []string{"2026-01-15", "2026-02-15", "2026-03-15", "2026-04-15", "2026-05-15"} {
		pagoDe(t, repo, empresaID, c, m, "5000")
	}

	cincuenta := decimal.NewFromInt(50)

	// FEBRERO: la venta es de enero, pero sigue pagando. Eso es el arrastre.
	feb, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-02-01", "2026-02-28", cincuenta, 4)
	if err != nil {
		t.Fatalf("febrero: %v", err)
	}
	if len(feb.Cosechas) != 1 || feb.Cosechas[0].Mes != "2026-01" {
		t.Fatalf("en febrero tenía que pagar la cosecha de enero, dio %+v", feb.Cosechas)
	}
	if !feb.Participacion.Equal(decimal.RequireFromString("2500")) {
		t.Errorf("el 50 %% de ₡5.000 son ₡2.500, dio %s", feb.Participacion)
	}

	// MAYO: las cuatro cuotas se agotaron en abril. El quinto pago no le paga a nadie.
	may, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-05-01", "2026-05-31", cincuenta, 4)
	if err != nil {
		t.Fatalf("mayo: %v", err)
	}
	if !may.Entro.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("en mayo SÍ entró plata (₡5.000), dio %s — esconderla sería mentir sobre la cartera",
			may.Entro)
	}
	if !may.Participacion.IsZero() {
		t.Errorf("«ya el mes 5 es para la empresa en su totalidad»: la participación tenía que "+
			"ser cero y dio %s", may.Participacion)
	}
	if may.Cosechas[0].Agotados != 1 {
		t.Errorf("el contrato tenía que verse como agotado, dio %d", may.Cosechas[0].Agotados)
	}
}

func TestDanolCobraLasCuatroDeUnaVezYGanaLoMismo(t *testing.T) {
	// «Hay unos por ejemplo Danol que él cobra desde el momento de la venta las 4 cuotas,
	// entonces desde el mes 1 gana su participación».
	//
	// LO QUE ESTA PRUEBA DEFIENDE: que las dos formas de cobrar terminen en la MISMA
	// participación total. Si no, el sistema estaría premiando o castigando una forma de cobro
	// que el vendedor no siempre elige.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	danol := vendedorEnCatalogo(t, repo, empresaID, "DANOL")

	c := ventaDe(t, repo, empresaID, danol, "DANOL", "DN1", "2026-01-10", "5000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, c, "2026-01-12", "20000") // las cuatro de una vez

	cincuenta := decimal.NewFromInt(50)

	ene, err := repo.ArrastreDeVendedor(ctx, empresaID, danol, "2026-01-01", "2026-01-31", cincuenta, 4)
	if err != nil {
		t.Fatalf("enero: %v", err)
	}
	// Desde el mes 1 gana TODA su participación: el 50 % de las cuatro cuotas.
	if !ene.Participacion.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("cobrando las cuatro de una vez gana ₡10.000 en enero, dio %s", ene.Participacion)
	}

	// Y de febrero en adelante ya no arrastra nada, porque no queda tope.
	feb, err := repo.ArrastreDeVendedor(ctx, empresaID, danol, "2026-02-01", "2026-02-28", cincuenta, 4)
	if err != nil {
		t.Fatalf("febrero: %v", err)
	}
	if !feb.Participacion.IsZero() {
		t.Errorf("ya cobró sus cuatro cuotas: febrero no le paga nada, dio %s", feb.Participacion)
	}
}

func TestPasarseDelTopeNoPagaDeMas(t *testing.T) {
	// El cliente adelanta MÁS de las cuatro cuotas de una vez. Lo que excede el tope no se
	// reconoce, y —esto es lo que la prueba defiende— tampoco se vuelve un número negativo que
	// le reste participación a las otras ventas del mismo vendedor.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ADELANTADO")

	c := ventaDe(t, repo, empresaID, vend, "ADELANTADO", "AD1", "2026-01-10", "5000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, c, "2026-01-12", "60000") // doce cuotas de golpe

	cincuenta := decimal.NewFromInt(50)
	ene, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-01-01", "2026-01-31", cincuenta, 4)
	if err != nil {
		t.Fatalf("enero: %v", err)
	}
	if !ene.Entro.Equal(decimal.RequireFromString("60000")) {
		t.Errorf("entraron ₡60.000, dio %s", ene.Entro)
	}
	if !ene.Reconocible.Equal(decimal.RequireFromString("20000")) {
		t.Errorf("el tope son cuatro cuotas, ₡20.000, dio %s", ene.Reconocible)
	}
	if !ene.Participacion.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("el 50 %% del tope son ₡10.000, dio %s", ene.Participacion)
	}
}

func TestElCobroQuincenalNoAgotaLasCuotasALaMitad(t *testing.T) {
	// POR ESTO EL TOPE SE MIDE EN DINERO. La cuota del archivo es mensual aunque el cobro sea
	// quincenal: cada quincena trae media cuota. Si se contaran cobros, las cuatro cuotas se
	// agotarían en dos meses y el vendedor perdería la mitad de su arrastre.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación Solidarista", 90)
	vend := vendedorEnCatalogo(t, repo, empresaID, "QUINCENAL")

	c := ventaDe(t, repo, empresaID, vend, "QUINCENAL", "QN1", "2026-01-05", "5000",
		"Descuento por Asociación Solidarista", canal)
	// Ocho cobros de media cuota: cuatro meses de cobro quincenal.
	for _, f := range []string{
		"2026-01-15", "2026-01-30", "2026-02-15", "2026-02-28",
		"2026-03-15", "2026-03-30", "2026-04-15", "2026-04-30",
	} {
		pagoDe(t, repo, empresaID, c, f, "2500")
	}

	cincuenta := decimal.NewFromInt(50)
	// Marzo: si el tope se contara por cobros, ya estaría agotado (4 cobros antes de marzo).
	mar, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-03-01", "2026-03-31", cincuenta, 4)
	if err != nil {
		t.Fatalf("marzo: %v", err)
	}
	if !mar.Participacion.Equal(decimal.RequireFromString("2500")) {
		t.Errorf("en marzo entraron ₡5.000 (dos quincenas) y le tocan ₡2.500, dio %s — si dio "+
			"cero, el tope se está contando por cobros y no por dinero", mar.Participacion)
	}
	// Y el total de los cuatro meses: el 50 % de ₡20.000.
	todo, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-01-01", "2026-04-30", cincuenta, 4)
	if err != nil {
		t.Fatalf("todo: %v", err)
	}
	if !todo.Participacion.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("cuatro meses quincenales completan el tope: ₡10.000, dio %s", todo.Participacion)
	}
}

func TestUnaPrimeraCuotaTardiaSigueContando(t *testing.T) {
	// EL CORTE ES POR CUOTAS, NO POR TIEMPO. Colocado en enero, primera cuota en junio. Cortar
	// a los cuatro meses dejaría casi sin participación a quien vende por asociación
	// solidarista, donde el arranque espera la planilla y puede tardar 90 días.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Descuento por Asociación Solidarista", 90)
	vend := vendedorEnCatalogo(t, repo, empresaID, "PACIENTE")

	c := ventaDe(t, repo, empresaID, vend, "PACIENTE", "PC1", "2026-01-10", "5000",
		"Descuento por Asociación Solidarista", canal)
	pagoDe(t, repo, empresaID, c, "2026-06-20", "5000")

	cincuenta := decimal.NewFromInt(50)
	jun, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-06-01", "2026-06-30", cincuenta, 4)
	if err != nil {
		t.Fatalf("junio: %v", err)
	}
	if !jun.Participacion.Equal(decimal.RequireFromString("2500")) {
		t.Errorf("una primera cuota tardía sigue contando: ₡2.500, dio %s", jun.Participacion)
	}
	if jun.Cosechas[0].Mes != "2026-01" {
		t.Errorf("la cosecha sigue siendo la de enero, dio %q", jun.Cosechas[0].Mes)
	}
}

func TestElCanalDescuentaPeroNoCambiaElPorcentaje(t *testing.T) {
	// La decisión de la Jefatura: «el porcentaje lo da la persona; el canal solo descuenta».
	// Con 10 % de descuento, el 50 % se aplica sobre ₡4.500, no sobre ₡5.000.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Débito Automático", 1)
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cxc_forma_pago SET descuento_pct = 10 WHERE id = $1::uuid`, canal); err != nil {
		t.Fatalf("descuento: %v", err)
	}
	vend := vendedorEnCatalogo(t, repo, empresaID, "CON DESCUENTO")

	c := ventaDe(t, repo, empresaID, vend, "CON DESCUENTO", "CD1", "2026-01-10", "5000",
		"Débito Automático", canal)
	pagoDe(t, repo, empresaID, c, "2026-01-20", "5000")

	cincuenta := decimal.NewFromInt(50)
	ene, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-01-01", "2026-01-31", cincuenta, 4)
	if err != nil {
		t.Fatalf("enero: %v", err)
	}
	if !ene.Participacion.Equal(decimal.RequireFromString("2250")) {
		t.Errorf("el 50 %% de ₡4.500 (tras el 10 %% del canal) son ₡2.250, dio %s", ene.Participacion)
	}
	if !ene.Descontado.Equal(decimal.RequireFromString("500")) {
		t.Errorf("el canal se llevó ₡500 y hay que poder verlo aparte, dio %s", ene.Descontado)
	}
}

func TestLaCascadaDelPorcentajeGanaElMasEspecifico(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	vend := vendedorEnCatalogo(t, repo, empresaID, "CASCADA")

	// 1. Sin nada puesto: el valor de la empresa.
	sembrarParametros(t, repo, empresaID)
	pct, cuotas, deDonde, err := repo.ReglaDelVendedor(ctx, empresaID, vend)
	if err != nil {
		t.Fatalf("regla: %v", err)
	}
	if !pct.Equal(decimal.NewFromInt(50)) || cuotas != 4 || deDonde != "el valor de la empresa" {
		t.Errorf("sin nada puesto manda la empresa: 50/4, dio %s/%d de %q", pct, cuotas, deDonde)
	}

	// 2. Con categoría: la categoría manda sobre la empresa.
	cat := categoriaPorNombre(t, repo, empresaID, "Premium")
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cxc_categoria_vendedor SET participacion_pct = 60, cuotas_reconocidas = 6
		  WHERE id = $1::uuid`, cat.ID); err != nil {
		t.Fatalf("meta de categoría: %v", err)
	}
	if err := repo.AsignarCategoria(ctx, empresaID, vend, cat.ID); err != nil {
		t.Fatalf("asignar: %v", err)
	}
	pct, cuotas, deDonde, err = repo.ReglaDelVendedor(ctx, empresaID, vend)
	if err != nil {
		t.Fatalf("regla 2: %v", err)
	}
	if !pct.Equal(decimal.NewFromInt(60)) || cuotas != 6 || deDonde != "su categoría Premium" {
		t.Errorf("la categoría manda sobre la empresa: 60/6, dio %s/%d de %q", pct, cuotas, deDonde)
	}

	// 3. Con excepción suya: gana sobre su categoría.
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cxc_vendedor SET participacion_pct = 75 WHERE id = $1::uuid`, vend); err != nil {
		t.Fatalf("excepción: %v", err)
	}
	pct, cuotas, deDonde, err = repo.ReglaDelVendedor(ctx, empresaID, vend)
	if err != nil {
		t.Fatalf("regla 3: %v", err)
	}
	if !pct.Equal(decimal.NewFromInt(75)) || deDonde != "una excepción suya" {
		t.Errorf("la excepción gana sobre la categoría: 75, dio %s de %q", pct, deDonde)
	}
	// Pero las cuotas siguen siendo las de su categoría: no hay excepción individual de cuotas.
	if cuotas != 6 {
		t.Errorf("las cuotas siguen siendo las de la categoría (6), dio %d", cuotas)
	}
}

func TestCeroEsUnPorcentajeLegitimoNoUnVacio(t *testing.T) {
	// «A este equipo no se le reconoce nada» es una decisión que alguien puede tomar, y tiene
	// que sobrevivir a la cascada en vez de caerse al valor de la empresa.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	sembrarParametros(t, repo, empresaID)
	vend := vendedorEnCatalogo(t, repo, empresaID, "SIN PARTICIPACION")
	cat := categoriaPorNombre(t, repo, empresaID, "Broker")
	if _, err := repo.pool.Exec(ctx,
		`UPDATE cxc_categoria_vendedor SET participacion_pct = 0 WHERE id = $1::uuid`, cat.ID); err != nil {
		t.Fatalf("cero: %v", err)
	}
	if err := repo.AsignarCategoria(ctx, empresaID, vend, cat.ID); err != nil {
		t.Fatalf("asignar: %v", err)
	}
	pct, _, deDonde, err := repo.ReglaDelVendedor(ctx, empresaID, vend)
	if err != nil {
		t.Fatalf("regla: %v", err)
	}
	if !pct.IsZero() || deDonde != "su categoría Broker" {
		t.Errorf("un cero declarado es una regla, no un vacío: dio %s de %q", pct, deDonde)
	}
}

// sembrarParametros replica lo que la mig 0151 hace en producción.
func sembrarParametros(t *testing.T, repo *pgRepository, empresaID string) {
	t.Helper()
	if _, err := repo.pool.Exec(context.Background(), `
		INSERT INTO cxc_parametro (empresa_id, clave, valor, descripcion)
		VALUES ($1::uuid,'PARTICIPACION_VENDEDOR_PCT','50',''),
		       ($1::uuid,'CUOTAS_RECONOCIDAS','4','')
		ON CONFLICT DO NOTHING`, empresaID); err != nil {
		t.Fatalf("sembrar parámetros: %v", err)
	}
}

func TestLoQueSeColocoAntesDelPrimerCobroCargadoSeMarcaComoIncierto(t *testing.T) {
	// EL DEFECTO QUE ESTO EVITA, hallado con datos reales: el reporte mostraba ₡3,6 M de
	// participación para un vendedor, y adentro venían contratos de setiembre de 2023 cuyas
	// cuatro cuotas se pagaron hace tres años. El cálculo las veía intactas porque esos cobros
	// no están cargados —el sistema solo tiene noviembre de 2026—, así que las reconocía otra
	// vez. Pagar eso sería pagar dos veces por la misma venta.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "HISTORICO")

	// Una venta vieja (antes del primer cobro cargado) y una nueva.
	vieja := ventaDe(t, repo, empresaID, vend, "HISTORICO", "HV1", "2023-09-10", "5000",
		"Pago en Oficina", canal)
	// La nueva se coloca DESPUÉS de que el sistema ya tiene cobros: de ella se sabe todo.
	nueva := ventaDe(t, repo, empresaID, vend, "HISTORICO", "HV2", "2026-11-10", "5000",
		"Pago en Oficina", canal)

	// Los únicos cobros cargados son de noviembre de 2026.
	pagoDe(t, repo, empresaID, vieja, "2026-11-02", "5000")
	pagoDe(t, repo, empresaID, nueva, "2026-11-25", "5000")

	cincuenta := decimal.NewFromInt(50)
	a, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-11-01", "2026-11-30", cincuenta, 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}

	if a.DesdeCuandoHayCobros != "2026-11-02" {
		t.Errorf("la pantalla tiene que poder decir desde cuándo hay cobros, dio %q",
			a.DesdeCuandoHayCobros)
	}

	porMes := map[string]Cosecha{}
	for _, c := range a.Cosechas {
		porMes[c.Mes] = c
	}
	if !porMes["2023-09"].Incierto {
		t.Error("una venta de 2023 con cobros cargados solo desde 2026 es INCIERTA: no se sabe " +
			"cuántas de sus cuatro cuotas ya se habían pagado")
	}
	if porMes["2026-11"].Incierto {
		t.Error("una venta posterior al primer cobro cargado sí tiene historial completo")
	}

	// El total sigue incluyendo todo —esconderlo sería mentir sobre la cartera— pero la parte
	// que se puede pagar sin revisar nada se dice aparte.
	if !a.Participacion.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("el total son ₡5.000 (50 %% de ₡10.000), dio %s", a.Participacion)
	}
	if !a.ParticipacionCierta.Equal(decimal.RequireFromString("2500")) {
		t.Errorf("solo ₡2.500 salen de ventas con historial completo, dio %s",
			a.ParticipacionCierta)
	}
}

func TestCargarLosCobrosViejosApagaElArrastreDeUnaVentaYaAgotada(t *testing.T) {
	// LA PROMESA QUE LA PANTALLA LE HACE AL USUARIO: «cargar los cobros anteriores corrige la
	// cifra sola». Esta prueba es esa promesa, comprobada.
	//
	// Un contrato de setiembre de 2023 que ya pagó sus cuatro cuotas en 2023 NO debe darle
	// participación a nadie por lo que pague en 2026. Mientras esos cobros no estén cargados el
	// cálculo lo ve con el tope intacto; en cuanto entran, se apaga solo, sin tocar una línea
	// de configuración.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ARRASTRE VIEJO")
	cincuenta := decimal.NewFromInt(50)

	c := ventaDe(t, repo, empresaID, vend, "ARRASTRE VIEJO", "AV1", "2023-09-10", "5000",
		"Pago en Oficina", canal)

	// ── ANTES: lo único cargado es el pago de 2026. ──────────────────────────────────────────
	pagoDe(t, repo, empresaID, c, "2026-11-20", "5000")

	antes, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-01-01", "2026-12-31",
		cincuenta, 4)
	if err != nil {
		t.Fatalf("arrastre antes: %v", err)
	}
	if !antes.Participacion.Equal(decimal.RequireFromString("2500")) {
		t.Fatalf("sin el histórico el tope se ve intacto y reconoce ₡2.500; dio %s",
			antes.Participacion)
	}
	if !antes.ParticipacionCierta.IsZero() {
		t.Errorf("y NADA de eso es pagable: la venta es de 2023 y no se sabe qué pagó. Dio %s",
			antes.ParticipacionCierta)
	}

	// ── DESPUÉS: entran los cuatro cobros de 2023 que faltaban. ──────────────────────────────
	for _, f := range []string{"2023-10-05", "2023-11-05", "2023-12-05", "2024-01-05"} {
		pagoDe(t, repo, empresaID, c, f, "5000")
	}

	despues, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-01-01", "2026-12-31",
		cincuenta, 4)
	if err != nil {
		t.Fatalf("arrastre después: %v", err)
	}
	if !despues.Participacion.IsZero() {
		t.Errorf("con sus cuatro cuotas pagadas en 2023, lo de 2026 NO le paga a nadie; dio %s",
			despues.Participacion)
	}

	// Y el dinero no desaparece del reporte: entró, solo que ya no es reconocible. Esconderlo
	// haría imposible cuadrar contra el banco.
	if !despues.Entro.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("el dinero que entró se sigue viendo (₡5.000); dio %s", despues.Entro)
	}
}

// hastaCuandoPago graba la fecha del próximo pago, que es como el archivo maestro dice hasta
// dónde llegó el cliente.
func hastaCuandoPago(t *testing.T, repo *pgRepository, contratoID, proximo string) {
	t.Helper()
	if _, err := repo.pool.Exec(context.Background(),
		`UPDATE contrato_cxc SET fecha_proximo_pago = $2::date WHERE id = $1::uuid`,
		contratoID, proximo); err != nil {
		t.Fatalf("fecha de próximo pago: %v", err)
	}
}

func TestElProximoPagoDiceElTopeConsumidoSinCargarElHistorico(t *testing.T) {
	// EL HALLAZGO que le ahorra al usuario conseguir años de archivos: el archivo maestro YA
	// trae hasta cuándo pagó cada contrato, en los 14.440 de la cartera. Con esa sola fecha se
	// sabe cuántas cuotas lleva cubiertas, así que una venta de 2023 que sigue pagando en 2027
	// tiene su tope agotado aunque la base no tenga ni uno de esos cobros.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "PROXIMO PAGO")
	cincuenta := decimal.NewFromInt(50)

	// Colocado en 2023 y al día: su próximo pago es de 2027, o sea que lleva años pagando.
	viejo := ventaDe(t, repo, empresaID, vend, "PROXIMO PAGO", "PP1", "2023-09-10", "5000",
		"Pago en Oficina", canal)
	hastaCuandoPago(t, repo, viejo, "2027-01-10")

	// Colocado en noviembre de 2026: apenas va por su primera cuota.
	nuevo := ventaDe(t, repo, empresaID, vend, "PROXIMO PAGO", "PP2", "2026-11-05", "5000",
		"Pago en Oficina", canal)
	hastaCuandoPago(t, repo, nuevo, "2026-12-05")

	// Los dos pagan lo mismo dentro del período, y ninguno tiene cobros viejos cargados.
	pagoDe(t, repo, empresaID, viejo, "2026-11-20", "5000")
	pagoDe(t, repo, empresaID, nuevo, "2026-11-25", "5000")

	a, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-11-01", "2026-11-30",
		cincuenta, 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}

	porMes := map[string]Cosecha{}
	for _, c := range a.Cosechas {
		porMes[c.Mes] = c
	}
	if !porMes["2023-09"].Reconocible.IsZero() {
		t.Errorf("la venta de 2023 lleva tres años pagando: su tope se agotó hace mucho, "+
			"reconocible debe ser 0 y dio %s", porMes["2023-09"].Reconocible)
	}
	if !porMes["2026-11"].Reconocible.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("la venta de noviembre va por su primera cuota y SÍ arrastra; dio %s",
			porMes["2026-11"].Reconocible)
	}

	// Y lo mejor: con la fecha en mano ya no hay nada que adivinar, así que la cifra se puede
	// pagar entera. Ese era el punto de todo esto.
	if !a.Participacion.Equal(decimal.RequireFromString("2500")) {
		t.Errorf("le toca ₡2.500 (la mitad de la venta nueva); dio %s", a.Participacion)
	}
	if !a.ParticipacionCierta.Equal(a.Participacion) {
		t.Errorf("nada queda en duda cuando el contrato dice hasta cuándo pagó: %s de %s",
			a.ParticipacionCierta, a.Participacion)
	}
	for _, c := range a.Cosechas {
		if c.Incierto {
			t.Errorf("la cosecha %s no tiene por qué quedar en duda", c.Mes)
		}
	}
}

func TestLoPagadoDentroDelPeriodoNoSeDescuentaDeSuPropioTope(t *testing.T) {
	// La trampa fina: si los meses se contaran hasta el próximo pago sin mirar el período, una
	// venta de noviembre con próximo pago en marzo parecería tener cuatro cuotas ya cubiertas
	// ANTES de empezar noviembre —cuando en realidad las pagó dentro del período— y el vendedor
	// perdería su participación por haber vendido bien.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ADELANTADO")

	c := ventaDe(t, repo, empresaID, vend, "ADELANTADO", "AD1", "2026-11-05", "5000",
		"Pago en Oficina", canal)
	hastaCuandoPago(t, repo, c, "2027-03-05") // pagó cuatro cuotas de una vez, en noviembre
	pagoDe(t, repo, empresaID, c, "2026-11-20", "20000")

	a, err := repo.ArrastreDeVendedor(ctx, empresaID, vend, "2026-11-01", "2026-11-30",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}
	if !a.Participacion.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("es el caso de Danol: cobra las cuatro de una vez y gana lo mismo (₡10.000); "+
			"dio %s", a.Participacion)
	}
}
