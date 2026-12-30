package cxc

// EL MOTOR DE MEDICIÓN CONFIGURABLE (mig 0154), contra una base de verdad.
//
// Lo que estas pruebas defienden, en una línea cada una: que una meta no se pueda inventar,
// que la cascada persona→equipo mande en ese orden, que lo que no acumula no se escale, que
// «menos es mejor» no salga al revés, y que nada de esto cruce de una empresa a otra.

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────── Helpers ───────────────────────────────

// decPtr: una cifra escrita como se escribe en pantalla, lista para pasar como meta.
func decPtr(s string) *decimal.Decimal {
	d, err := decimal.NewFromString(s)
	if err != nil {
		panic(err)
	}
	return &d
}

func indicadorPorClave(t *testing.T, repo *pgRepository, empresaID, clave string) Indicador {
	t.Helper()
	items, err := repo.IndicadoresDe(context.Background(), empresaID, false)
	if err != nil {
		t.Fatalf("indicadores: %v", err)
	}
	for _, i := range items {
		if i.Clave == clave {
			return i
		}
	}
	t.Fatalf("no existe el indicador %q", clave)
	return Indicador{}
}

// ponerMetaEquipo declara (o retira, con nil) la meta de un equipo.
func ponerMetaEquipo(t *testing.T, repo *pgRepository, empresaID, clave, catID string,
	valor *decimal.Decimal) {
	t.Helper()
	ind := indicadorPorClave(t, repo, empresaID, clave)
	if err := repo.GuardarMeta(context.Background(), empresaID, ind.ID, catID, "", valor); err != nil {
		t.Fatalf("guardar meta %q: %v", clave, err)
	}
}

// indicadorDe saca del reporte el indicador que se quiere mirar.
func indicadorDe(t *testing.T, v Vendedor, clave string) IndicadorEvaluado {
	t.Helper()
	for _, e := range v.Indicadores {
		if e.Clave == clave {
			return e
		}
	}
	t.Fatalf("el reporte de %q no trae el indicador %q", v.Nombre, clave)
	return IndicadorEvaluado{}
}

// ─────────────────────────────── Las pruebas ───────────────────────────────

func TestLosTresDeFabricaNacenEncendidos(t *testing.T) {
	// Son los mismos tres que la mig 0150 tenía como columnas. Si nacieran apagados, lo que la
	// empresa ve hoy cambiaría en silencio al aplicar la migración.
	repo, empresaID := baseConCategorias(t)
	items, err := repo.IndicadoresDe(context.Background(), empresaID, true)
	if err != nil {
		t.Fatalf("indicadores: %v", err)
	}
	quiero := map[string]string{
		"ventas_mes": "colocados", "cuota_mes": "cuota_colocada", "efectividad": "pct_arranque",
	}
	for clave, magnitud := range quiero {
		hallado := false
		for _, i := range items {
			if i.Clave != clave {
				continue
			}
			hallado = true
			if i.Magnitud != magnitud {
				t.Errorf("%q mide %q, tenía que medir %q", clave, i.Magnitud, magnitud)
			}
			if !i.DeFabrica {
				t.Errorf("%q tenía que venir marcado de fábrica", clave)
			}
		}
		if !hallado {
			t.Errorf("falta el indicador de fábrica %q", clave)
		}
	}
}

func TestUnIndicadorQueMideAlgoInventadoSeRechaza(t *testing.T) {
	// LA FRONTERA DEL MOTOR. Si una magnitud desconocida se guardara, la pantalla mostraría
	// una columna llena de rayas y nadie sabría que el indicador no mide nada.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()

	_, err := repo.CrearIndicador(ctx, empresaID, Indicador{
		Nombre: "Lo que sea", Magnitud: "simpatia_del_vendedor", Direccion: MasEsMejor,
	})
	if err == nil {
		t.Fatal("una magnitud que el sistema no sabe calcular tenía que rechazarse")
	}
	if !strings.Contains(err.Error(), "sepa medir") {
		t.Errorf("el mensaje tiene que decir que no se sabe medir eso, dijo: %v", err)
	}
}

func TestUnIndicadorPropioSeCreaYMide(t *testing.T) {
	// EL PEDIDO ENTERO EN UNA PRUEBA: declarar una medición que no existía, sin tocar código.
	// Acá se exige recaudar, que es una de las nueve magnitudes que antes se veían y no se
	// podían juzgar.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vendedorID := vendedorEnCatalogo(t, repo, empresaID, "RECAUDA")

	k := ventaDe(t, repo, empresaID, vendedorID, "RECAUDA", "RC1", "2026-03-05", "10000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, k, "2026-03-20", "10000")

	id, err := repo.CrearIndicador(ctx, empresaID, Indicador{
		Nombre: "Recaudo del mes", Magnitud: "recaudado", Direccion: MasEsMejor,
	})
	if err != nil {
		t.Fatalf("crear indicador: %v", err)
	}

	cat := categoriaPorNombre(t, repo, empresaID, "Premium")
	if err := repo.AsignarCategoria(ctx, empresaID, vendedorID, cat.ID); err != nil {
		t.Fatalf("asignar: %v", err)
	}
	meta := decimal.NewFromInt(20000)
	if err := repo.GuardarMeta(ctx, empresaID, id, cat.ID, "", &meta); err != nil {
		t.Fatalf("meta: %v", err)
	}

	rep, err := repo.ListarVendedores(ctx, empresaID, "2026-03-01", "2026-03-31", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	v := buscarVendedor(t, rep, "RECAUDA")
	ev := indicadorDe(t, v, "recaudo_del_mes")
	if ev.Valor != "10000" {
		t.Errorf("recaudó ₡10.000, el indicador dice %q", ev.Valor)
	}
	if ev.Meta != "20000" {
		t.Errorf("la meta del mes es 20000, dio %q", ev.Meta)
	}
	if ev.Cumple != "50" {
		t.Errorf("10.000 de 20.000 es 50 %%, dio %q", ev.Cumple)
	}
	if ev.Logrado {
		t.Error("no llegó a la meta y quedó marcado como logrado")
	}
}

func TestLaMetaDeLaPersonaLePasaPorEncimaALaDelEquipo(t *testing.T) {
	// «Equipo, con excepciones» (Jefatura, 29-dic-2026). Sin esto, quien tiene un trato propio
	// obligaría a inventar un equipo de una sola persona.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vendedorID := vendedorEnCatalogo(t, repo, empresaID, "EXCEPCION")

	if _, err := repo.GuardarContratos(ctx, empresaID, []FilaContrato{
		{Numero: "EX1", Cliente: "Uno", Cuota: decimal.RequireFromString("5000"),
			FechaInicial: "2026-04-05", VendedorOrigen: "EXCEPCION", FormaPago: "Pago en Oficina"},
		{Numero: "EX2", Cliente: "Dos", Cuota: decimal.RequireFromString("5000"),
			FechaInicial: "2026-04-06", VendedorOrigen: "EXCEPCION", FormaPago: "Pago en Oficina"},
	}, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Pago en Oficina": canal},
		Asociaciones: map[string]string{},
		Vendedores:   map[string]string{"EXCEPCION": vendedorID},
	}); err != nil {
		t.Fatalf("guardar: %v", err)
	}

	cat := categoriaPorNombre(t, repo, empresaID, "Senior")
	if err := repo.AsignarCategoria(ctx, empresaID, vendedorID, cat.ID); err != nil {
		t.Fatalf("asignar: %v", err)
	}
	ind := indicadorPorClave(t, repo, empresaID, "ventas_mes")

	// El equipo exige 10; a esta persona se le exigen 2.
	diez := decimal.NewFromInt(10)
	if err := repo.GuardarMeta(ctx, empresaID, ind.ID, cat.ID, "", &diez); err != nil {
		t.Fatalf("meta equipo: %v", err)
	}
	dos := decimal.NewFromInt(2)
	if err := repo.GuardarMeta(ctx, empresaID, ind.ID, "", vendedorID, &dos); err != nil {
		t.Fatalf("meta persona: %v", err)
	}

	rep, err := repo.ListarVendedores(ctx, empresaID, "2026-04-01", "2026-04-30", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	ev := indicadorDe(t, buscarVendedor(t, rep, "EXCEPCION"), "ventas_mes")
	if ev.Meta != "2" {
		t.Errorf("manda la meta de la persona (2), dio %q — con la del equipo diría 10", ev.Meta)
	}
	if ev.DeQuien != MetaDeLaPersona {
		t.Errorf("tiene que decir que la meta es suya y no del equipo, dijo %q", ev.DeQuien)
	}
	if ev.Cumple != "100" {
		t.Errorf("colocó 2 de 2: 100 %%, dio %q", ev.Cumple)
	}

	// Y al retirar la excepción, vuelve a mandar la del equipo. Si no volviera, apagar un trato
	// especial dejaría a la persona sin medir en vez de devolverla a su equipo.
	if err := repo.GuardarMeta(ctx, empresaID, ind.ID, "", vendedorID, nil); err != nil {
		t.Fatalf("retirar: %v", err)
	}
	rep, _ = repo.ListarVendedores(ctx, empresaID, "2026-04-01", "2026-04-30", FiltrosVendedores{})
	ev = indicadorDe(t, buscarVendedor(t, rep, "EXCEPCION"), "ventas_mes")
	if ev.Meta != "10" || ev.DeQuien != MetaDelEquipo {
		t.Errorf("al quitar la excepción manda el equipo: quiero 10/EQUIPO, dio %q/%q",
			ev.Meta, ev.DeQuien)
	}
}

func TestUnaRazonNoSeEscalaConElPeriodo(t *testing.T) {
	// EL DEFECTO QUE ESTO EVITA es el mismo del «658 % SE PASÓ» de presupuesto, al revés: si
	// un porcentaje se multiplicara por los meses, una meta de 50 % en un trimestre se
	// convertiría en 150 % y nadie podría cumplirla nunca.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vendedorID := vendedorEnCatalogo(t, repo, empresaID, "RAZON")

	// Cuatro ventas, dos pagadas: la razón da 50 % mire el período que mire.
	ks := map[int]string{}
	for i := 1; i <= 4; i++ {
		ks[i] = ventaDe(t, repo, empresaID, vendedorID, "RAZON", "RZ"+itoa(i),
			"2026-0"+itoa(i)+"-05", "10000", "Pago en Oficina", canal)
	}
	pagoDe(t, repo, empresaID, ks[1], "2026-01-20", "10000")
	pagoDe(t, repo, empresaID, ks[2], "2026-02-20", "10000")

	id, err := repo.CrearIndicador(ctx, empresaID, Indicador{
		Nombre: "Parte que arrancó", Magnitud: "arrancaron", Entre: "colocados",
		Direccion: MasEsMejor,
	})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	cat := categoriaPorNombre(t, repo, empresaID, "Premium")
	if err := repo.AsignarCategoria(ctx, empresaID, vendedorID, cat.ID); err != nil {
		t.Fatalf("asignar: %v", err)
	}
	meta := decimal.NewFromInt(50)
	if err := repo.GuardarMeta(ctx, empresaID, id, cat.ID, "", &meta); err != nil {
		t.Fatalf("meta: %v", err)
	}

	// Cuatro meses de rango. La meta sigue siendo 50, no 200.
	rep, err := repo.ListarVendedores(ctx, empresaID, "2026-01-01", "2026-04-30", FiltrosVendedores{})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	ev := indicadorDe(t, buscarVendedor(t, rep, "RAZON"), "parte_que_arranco")
	if ev.Meta != "50" {
		t.Errorf("un porcentaje no se escala: quiero meta 50 en cuatro meses, dio %q", ev.Meta)
	}
	if ev.Valor != "50" {
		t.Errorf("2 de 4 arrancaron: 50 %%, dio %q", ev.Valor)
	}
	if ev.Unidad != UnidadPorcentaje {
		t.Errorf("una razón se dibuja como porcentaje, dio %q", ev.Unidad)
	}
}

func TestLaMetaNoPuedePasarDelTopeDeSuMagnitud(t *testing.T) {
	// Una efectividad de 120 % deja al equipo reprobado para siempre: no se pueden cobrar más
	// ventas de las que se colocaron.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	cat := categoriaPorNombre(t, repo, empresaID, "Broker")
	efec := indicadorPorClave(t, repo, empresaID, "efectividad")

	exceso := decimal.NewFromInt(120)
	if err := repo.GuardarMeta(ctx, empresaID, efec.ID, cat.ID, "", &exceso); err == nil {
		t.Error("una efectividad de 120 % tenía que rechazarse")
	}
	// Y el tope no se le aplica a una razón: lo recaudado puede pasar de lo colocado si
	// alguien adelantó cuotas, y exigir 150 % ahí es legítimo.
	id, err := repo.CrearIndicador(ctx, empresaID, Indicador{
		Nombre: "Recaudo sobre lo colocado", Magnitud: "recaudado", Entre: "cuota_colocada",
		Direccion: MasEsMejor,
	})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	ciento_cincuenta := decimal.NewFromInt(150)
	if err := repo.GuardarMeta(ctx, empresaID, id, cat.ID, "", &ciento_cincuenta); err != nil {
		t.Errorf("una razón no tiene tope de 100 y se rechazó: %v", err)
	}
}

func TestUnIndicadorDeFabricaNoSeBorraPeroSeApaga(t *testing.T) {
	// Borrarlo se llevaría sus metas por delante sin que nadie lo pida. Apagarlo logra lo
	// mismo que se quería y es reversible.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	ind := indicadorPorClave(t, repo, empresaID, "ventas_mes")

	if err := repo.BorrarIndicador(ctx, empresaID, ind.ID); err == nil {
		t.Error("un indicador de fábrica no se borra")
	}

	ind.Activo = false
	if err := repo.ActualizarIndicador(ctx, empresaID, ind.ID, ind); err != nil {
		t.Fatalf("apagar: %v", err)
	}
	activos, err := repo.IndicadoresDe(ctx, empresaID, true)
	if err != nil {
		t.Fatalf("activos: %v", err)
	}
	for _, i := range activos {
		if i.Clave == "ventas_mes" {
			t.Error("quedó encendido después de apagarlo")
		}
	}
	// Y LA LISTA COMPLETA LO SIGUE TRAYENDO: si no, apagarlo sería un camino de ida y no
	// habría forma de volver a encenderlo. Ese defecto ya se cometió con los departamentos.
	todos, err := repo.IndicadoresDe(ctx, empresaID, false)
	if err != nil {
		t.Fatalf("todos: %v", err)
	}
	vuelve := false
	for _, i := range todos {
		if i.Clave == "ventas_mes" {
			vuelve = true
		}
	}
	if !vuelve {
		t.Error("un indicador apagado tiene que seguir en la lista de configuración, o nadie puede reencenderlo")
	}
}

func TestLosIndicadoresNoCruzanDeEmpresa(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	// Una empresa que no es esta. El mismo uuid fijo que usan las demás pruebas de aislamiento.
	const otra = "11111111-2222-3333-4444-555555555555"

	id, err := repo.CrearIndicador(ctx, empresaID, Indicador{
		Nombre: "Mío", Magnitud: "colocados", Direccion: MasEsMejor,
	})
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	items, err := repo.IndicadoresDe(ctx, otra, false)
	if err != nil {
		t.Fatalf("listar en la otra: %v", err)
	}
	for _, i := range items {
		if i.ID == id {
			t.Fatal("un indicador se vio desde otra empresa")
		}
	}
	// Y no se puede colgar una meta de un indicador ajeno.
	cat := categoriaPorNombre(t, repo, empresaID, "Premium")
	uno := decimal.NewFromInt(1)
	if err := repo.GuardarMeta(ctx, otra, id, cat.ID, "", &uno); err == nil {
		t.Error("se guardó una meta desde otra empresa sobre un indicador ajeno")
	}
}

func TestDividirAlgoEntreSiMismoSeRechaza(t *testing.T) {
	// Daría 100 % siempre: en pantalla parecería un cumplimiento perfecto permanente.
	repo, empresaID := baseConCategorias(t)
	_, err := repo.CrearIndicador(context.Background(), empresaID, Indicador{
		Nombre: "Nada", Magnitud: "colocados", Entre: "colocados", Direccion: MasEsMejor,
	})
	if err == nil {
		t.Fatal("dividir una magnitud entre sí misma tenía que rechazarse")
	}
}

func TestUnaMetaEnCeroNoEsLoMismoQueSinMeta(t *testing.T) {
	// SABOTAJE: a un bróker la empresa puede decidir no exigirle colocación. Eso es «cero», una
	// decisión, y tiene que poder declararse. Lo que NO puede pasar es que ese cero se lea como
	// «no se le puso meta» y el sistema caiga a la del equipo: sería exigirle justo lo que se
	// acordó no exigirle.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	cat := categoriaPorNombre(t, repo, empresaID, "Broker")
	ind := indicadorPorClave(t, repo, empresaID, "ventas_mes")
	v := vendedorEnCatalogo(t, repo, empresaID, "BROKER QUE NO COLOCA")

	ponerMetaEquipo(t, repo, empresaID, "ventas_mes", cat.ID, decPtr("40"))
	if err := repo.GuardarMeta(ctx, empresaID, ind.ID, "", v, decPtr("0")); err != nil {
		t.Fatalf("declarar cero para una persona: %v", err)
	}

	metas, err := repo.MetasDeclaradasDe(ctx, empresaID)
	if err != nil {
		t.Fatalf("leer metas: %v", err)
	}
	meta, deQuien := metas.Para(ind.ID, v, cat.ID)
	if meta == nil {
		t.Fatal("el cero de la persona se perdió: no se distingue «no le exijo nada» de «no decidí»")
	}
	if !meta.IsZero() {
		t.Fatalf("meta = %s, se esperaba 0: la del equipo pisó la de la persona", meta)
	}
	if deQuien != MetaDeLaPersona {
		t.Fatalf("deQuien = %s, se esperaba la de la persona", deQuien)
	}

	// Y con meta cero no se juzga: dividir entre cero no es un cumplimiento, es una división
	// imposible. La meta se muestra; la columna de cumplimiento queda vacía.
	e := Evaluar(ind, Vendedor{Colocados: 7}, meta, deQuien, 1)
	if e.Cumple != "" {
		t.Fatalf("cumple = %q, se esperaba vacío: con meta cero no hay porcentaje que calcular", e.Cumple)
	}
	if e.Meta != "0" {
		t.Fatalf("meta mostrada = %q, se esperaba 0: hay que poder ver que no se le exige nada", e.Meta)
	}
}

func TestDosNombresQueSeVuelvenLaMismaClave(t *testing.T) {
	// SABOTAJE: «Recaudo / mes» y «Recaudo - mes» dan la misma clave una vez quitados los
	// símbolos. Si la segunda chocara contra el índice único, el usuario vería un error de base
	// de datos por haber escrito un nombre legítimo.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()

	for _, nombre := range []string{"Recaudo / mes", "Recaudo - mes", "%%%", "###"} {
		if _, err := repo.CrearIndicador(ctx, empresaID, Indicador{
			Nombre: nombre, Magnitud: "recaudado", Direccion: MasEsMejor,
		}); err != nil {
			t.Fatalf("crear %q: %v", nombre, err)
		}
	}

	lista, err := repo.IndicadoresDe(ctx, empresaID, false)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	vistas := map[string]bool{}
	for _, i := range lista {
		if vistas[i.Clave] {
			t.Fatalf("la clave %q quedó repetida", i.Clave)
		}
		vistas[i.Clave] = true
	}
	if len(lista) != 7 {
		t.Fatalf("hay %d indicadores, se esperaban 7 (3 de fábrica + 4 creados)", len(lista))
	}
}
