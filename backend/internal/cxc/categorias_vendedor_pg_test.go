package cxc

// LAS CATEGORÍAS Y SUS METAS, contra base de verdad (24-dic-2026).
//
// Lo que se prueba acá no es que el CRUD funcione: es que «sin meta» y «sin categoría» signifiquen
// lo que la Jefatura decidió que significan —no se juzga— en vez de convertirse en un cero que
// reprueba a todo el mundo.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// sembrarCategorias replica lo que la mig 0150 hace en producción. El esquema de prueba copia
// las tablas vacías (CREATE TABLE … LIKE), así que las cinco categorías no vienen solas.
func sembrarCategorias(t *testing.T, repo *pgRepository, empresaID string) {
	t.Helper()
	if _, err := repo.pool.Exec(context.Background(), `
		INSERT INTO cxc_categoria_vendedor (empresa_id, nombre, orden)
		VALUES ($1::uuid,'Premium',1), ($1::uuid,'Senior',2), ($1::uuid,'Junior',3),
		       ($1::uuid,'Broker',4), ($1::uuid,'Corporativo',5)
		ON CONFLICT (empresa_id, nombre) DO NOTHING`, empresaID); err != nil {
		t.Fatalf("sembrar categorías: %v", err)
	}
}

// sembrarIndicadores pone los tres de fábrica que la mig 0154 siembra en producción. El
// esquema de prueba se arma copiando tablas vacías, así que lo que la migración INSERTA hay
// que repetirlo acá o las pruebas medirían contra un catálogo vacío.
func sembrarIndicadores(t *testing.T, repo *pgRepository, empresaID string) {
	t.Helper()
	if _, err := repo.pool.Exec(context.Background(), `
		INSERT INTO cxc_indicador_vendedor (empresa_id, clave, nombre, magnitud, direccion, orden, de_fabrica)
		VALUES ($1::uuid,'ventas_mes','Ventas / mes','colocados','MAS_ES_MEJOR',1,true),
		       ($1::uuid,'cuota_mes','Cuota / mes','cuota_colocada','MAS_ES_MEJOR',2,true),
		       ($1::uuid,'efectividad','Efectividad','pct_arranque','MAS_ES_MEJOR',3,true)
		ON CONFLICT (empresa_id, clave) DO NOTHING`, empresaID); err != nil {
		t.Fatalf("sembrar indicadores: %v", err)
	}
}

// baseConCategorias: una cartera de prueba con las cinco categorías y los tres indicadores de
// fábrica ya sembrados.
func baseConCategorias(t *testing.T) (*pgRepository, string) {
	t.Helper()
	repo, empresaID := baseDeCartera(t)
	sembrarCategorias(t, repo, empresaID)
	sembrarIndicadores(t, repo, empresaID)
	return repo, empresaID
}

// vendedorEnCatalogo crea el vendedor y devuelve su id, para pasarlo en la Resolución.
//
// HACE FALTA PORQUE LA CATEGORÍA CUELGA DEL CATÁLOGO, no del nombre que trae el archivo: un
// contrato con vendedor_origen pero sin vendedor_id se ve en el reporte y no se juzga, que es
// justo lo que debe pasar con un nombre que nadie reconoció todavía.
func vendedorEnCatalogo(t *testing.T, repo *pgRepository, empresaID, nombre string) string {
	t.Helper()
	var id string
	if err := repo.pool.QueryRow(context.Background(), `
		INSERT INTO cxc_vendedor (empresa_id, nombre) VALUES ($1::uuid, $2)
		ON CONFLICT (empresa_id, nombre) DO UPDATE SET nombre = EXCLUDED.nombre
		RETURNING id::text`, empresaID, nombre).Scan(&id); err != nil {
		t.Fatalf("crear vendedor %s: %v", nombre, err)
	}
	return id
}

// categoriaPorNombre busca una de las cinco sembradas por la mig 0150.
func categoriaPorNombre(t *testing.T, repo *pgRepository, empresaID, nombre string) CategoriaVendedor {
	t.Helper()
	cats, err := repo.ListarCategoriasVendedor(context.Background(), empresaID)
	if err != nil {
		t.Fatalf("listar categorías: %v", err)
	}
	for _, c := range cats {
		if c.Nombre == nombre {
			return c
		}
	}
	t.Fatalf("no hay categoría %q entre %d", nombre, len(cats))
	return CategoriaVendedor{}
}

func TestLasCategoriasNacenSinMetas(t *testing.T) {
	repo, empresaID := baseConCategorias(t)

	cats, err := repo.ListarCategoriasVendedor(context.Background(), empresaID)
	if err != nil {
		t.Fatalf("listar categorías: %v", err)
	}
	// Las cinco que la Jefatura nombró, en su orden, no alfabético.
	var nombres []string
	for _, c := range cats {
		nombres = append(nombres, c.Nombre)
	}
	quiero := "Premium, Senior, Junior, Broker, Corporativo"
	if got := strings.Join(nombres, ", "); got != quiero {
		t.Errorf("las categorías van en el orden de la escala\nquiero: %s\ndio:    %s", quiero, got)
	}
	// Y NINGUNA juzga todavía: «ver primero, medir después».
	for _, c := range cats {
		if c.TieneMeta() {
			t.Errorf("la categoría %s nació con meta puesta: el sistema no inventa metas", c.Nombre)
		}
	}
}

func TestUnVendedorSinCategoriaNoSeJuzga(t *testing.T) {
	// El caso real que obligó a esto: «COOPEPROFA COOPERATIVA AUTOGESTIONARIA DE PROTECCION
	// FAMILIAR» figura con 514 contratos y no es una persona.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	viejo := time.Now().AddDate(0, -6, 0).Format("2006-01-02")

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "SC1", Cliente: "Uno", Cuota: decimal.RequireFromString("5000"),
			FechaInicial: viejo, VendedorOrigen: "COOPEPROFA", FormaPago: "Pago en Oficina"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Pago en Oficina": canal},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	// Aunque Premium tenga metas, este vendedor no pertenece a ninguna categoría.
	prem := categoriaPorNombre(t, repo, empresaID, "Premium")
	cuarenta := decimal.NewFromInt(40)
	ponerMetaEquipo(t, repo, empresaID, "ventas_mes", prem.ID, &cuarenta)

	rep, err := repo.ListarVendedores(ctx, empresaID, "2000-01-01", "2999-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	for _, v := range rep.Items {
		if v.Nombre != "COOPEPROFA" {
			continue
		}
		if v.Categoria != "" {
			t.Errorf("nació con categoría %q: tenía que nacer sin ninguna", v.Categoria)
		}
		ev := indicadorDe(t, v, "ventas_mes")
		if ev.Meta != "" || ev.Cumple != "" {
			t.Errorf("un vendedor sin categoría no se juzga, y trajo meta %q cumplimiento %q",
				ev.Meta, ev.Cumple)
		}
		return
	}
	t.Fatal("no apareció COOPEPROFA en el reporte: sin categoría se ve igual, solo que no se juzga")
}

func TestLaMetaMensualSeEscalaAlRangoDelReporte(t *testing.T) {
	// EL DEFECTO QUE ESTO EVITA: comparar lo colocado en doce meses contra la meta de un mes.
	// Con una meta de 2 ventas al mes y un año de rango, la meta del período son 24.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)

	vendedorID := vendedorEnCatalogo(t, repo, empresaID, "META TEST")

	// Doce contratos, uno por mes de 2026, del mismo vendedor.
	var filas []FilaContrato
	for m := 1; m <= 12; m++ {
		filas = append(filas, FilaContrato{
			Numero:         "ME" + strings.Repeat("0", 2-len(itoa(m))) + itoa(m),
			Cliente:        "Cliente",
			Cuota:          decimal.RequireFromString("10000"),
			FechaInicial:   "2026-" + dosDigitos(m) + "-05",
			VendedorOrigen: "META TEST",
			FormaPago:      "Pago en Oficina",
		})
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Pago en Oficina": canal},
		Asociaciones: map[string]string{},
		Vendedores:   map[string]string{"META TEST": vendedorID},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	// Al vendedor se le asigna Senior, con meta de 2 ventas al mes.
	sen := categoriaPorNombre(t, repo, empresaID, "Senior")
	dos := decimal.NewFromInt(2)
	ponerMetaEquipo(t, repo, empresaID, "ventas_mes", sen.ID, &dos)
	if err := repo.AsignarCategoria(ctx, empresaID, vendedorID, sen.ID); err != nil {
		t.Fatalf("asignar: %v", err)
	}

	// Un año entero: 2 al mes × 12 meses = 24. Colocó 12 → 50 %.
	rep, err := repo.ListarVendedores(ctx, empresaID, "2026-01-01", "2026-12-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	v := buscarVendedor(t, rep, "META TEST")
	if v.Categoria != "Senior" {
		t.Errorf("categoría: quiero Senior, dio %q", v.Categoria)
	}
	ev := indicadorDe(t, v, "ventas_mes")
	if ev.Meta != "24" {
		t.Errorf("2 al mes por 12 meses son 24, dio %q — si dice 2, la meta no se escaló y el "+
			"cumplimiento diría 600 %%", ev.Meta)
	}
	if ev.Cumple != "50" {
		t.Errorf("12 de 24 es 50 %%, dio %q", ev.Cumple)
	}

	// Y UN SOLO MES: la meta vuelve a ser 2, y con 1 contrato colocado da 50 % también.
	rep, err = repo.ListarVendedores(ctx, empresaID, "2026-03-01", "2026-03-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar marzo: %v", err)
	}
	v = buscarVendedor(t, rep, "META TEST")
	ev = indicadorDe(t, v, "ventas_mes")
	if ev.Meta != "2" {
		t.Errorf("en un mes la meta es la mensual tal cual, dio %q", ev.Meta)
	}
	if ev.Cumple != "50" {
		t.Errorf("1 de 2 es 50 %%, dio %q", ev.Cumple)
	}
}

func TestVaciarUnaMetaLaApaga(t *testing.T) {
	// «Ver primero, medir después»: apagar una meta tiene que costar lo mismo que ponerla.
	repo, empresaID := baseConCategorias(t)
	cat := categoriaPorNombre(t, repo, empresaID, "Junior")

	cincuenta := decimal.NewFromInt(50)
	ponerMetaEquipo(t, repo, empresaID, "efectividad", cat.ID, &cincuenta)
	if c := categoriaPorNombre(t, repo, empresaID, "Junior"); !c.TieneMeta() {
		t.Fatal("la meta no quedó puesta")
	}
	ponerMetaEquipo(t, repo, empresaID, "efectividad", cat.ID, nil)
	if c := categoriaPorNombre(t, repo, empresaID, "Junior"); c.TieneMeta() {
		t.Error("vaciar la casilla tiene que devolver la categoría a informativa")
	}
}

func TestUnaMetaImposibleSeRechaza(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	cat := categoriaPorNombre(t, repo, empresaID, "Broker")

	// No se puede cobrar más ventas de las que se colocaron.
	efec := indicadorPorClave(t, repo, empresaID, "efectividad")
	cientoVeinte := decimal.NewFromInt(120)
	if err := repo.GuardarMeta(ctx, empresaID, efec.ID, cat.ID, "", &cientoVeinte); err == nil {
		t.Error("una efectividad de 120 % no existe y tenía que rechazarse")
	}
	// Y una meta negativa no es una meta.
	ventas := indicadorPorClave(t, repo, empresaID, "ventas_mes")
	menos := decimal.NewFromInt(-5)
	if err := repo.GuardarMeta(ctx, empresaID, ventas.ID, cat.ID, "", &menos); err == nil {
		t.Error("una meta de ventas negativa tenía que rechazarse")
	}
}

func TestUnaCategoriaDeOtraEmpresaNoSeAsigna(t *testing.T) {
	// El guardarraíl del ERP entero: datos de una empresa no se tocan desde otra.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	var otra string
	if err := repo.pool.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&otra); err != nil {
		t.Fatalf("otra empresa: %v", err)
	}
	sembrarCategorias(t, repo, otra)
	cat := categoriaPorNombre(t, repo, otra, "Premium")

	vendedorID := vendedorEnCatalogo(t, repo, empresaID, "CRUZADO")
	if err := repo.AsignarCategoria(ctx, empresaID, vendedorID, cat.ID); err == nil {
		t.Error("se asignó una categoría de otra empresa: eso cruza datos entre empresas")
	}
}

func itoa(n int) string { return decimal.NewFromInt(int64(n)).String() }

func dosDigitos(n int) string {
	s := itoa(n)
	if len(s) == 1 {
		return "0" + s
	}
	return s
}

func buscarVendedor(t *testing.T, rep ReporteVendedores, nombre string) Vendedor {
	t.Helper()
	for _, v := range rep.Items {
		if v.Nombre == nombre {
			return v
		}
	}
	t.Fatalf("no apareció %q en el reporte", nombre)
	return Vendedor{}
}

func TestLaReglaDePagoVuelveEnLaListaDeCategorias(t *testing.T) {
	// EL DEFECTO: la consulta no traía `participacion_pct` ni `cuotas_reconocidas`, así que la
	// pantalla las recibía vacías, escribía «undefined» en la casilla de cuotas y lo mandaba
	// de vuelta al guardar. El servidor respondía «Error interno del sistema, pase esta
	// referencia a soporte» sobre un dato que el usuario podía corregir en dos segundos.
	//
	// Un campo que se guarda y no se devuelve es peor que un campo que no existe: la pantalla
	// cree tenerlo.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	cat := categoriaPorNombre(t, repo, empresaID, "Premium").ID

	sesenta := decimal.RequireFromString("60")
	seis := 6
	if err := repo.GuardarReglaCategoria(ctx, empresaID, cat, &sesenta, &seis); err != nil {
		t.Fatalf("guardar regla: %v", err)
	}

	cats, err := repo.ListarCategoriasVendedor(ctx, empresaID)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	var premium *CategoriaVendedor
	for i := range cats {
		if cats[i].Nombre == "Premium" {
			premium = &cats[i]
		}
	}
	if premium == nil {
		t.Fatal("no apareció Premium")
	}
	if premium.ParticipacionPct == nil || !premium.ParticipacionPct.Equal(sesenta) {
		t.Errorf("la participación guardada tiene que volver en la lista; dio %v",
			premium.ParticipacionPct)
	}
	if premium.CuotasReconocidas == nil || *premium.CuotasReconocidas != 6 {
		t.Errorf("las cuotas guardadas tienen que volver en la lista; dio %v",
			premium.CuotasReconocidas)
	}

	// Y lo que nunca se puso vuelve NULO, no cero: «use el valor de la empresa» y «no se le
	// reconoce nada» son cosas distintas.
	for _, c := range cats {
		if c.Nombre != "Premium" && c.ParticipacionPct != nil {
			t.Errorf("%s no tiene regla propia y debe volver nula, dio %v",
				c.Nombre, c.ParticipacionPct)
		}
	}
}
