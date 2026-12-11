package bancos

// LA VENTANA DE DÍAS: lo que se acepta, y LO QUE SE APAGA CUANDO SE PONE (8-dic-2026).
//
// El recorte en sí se prueba contra la base (`ventana_dias_pg_test.go`), porque vive en el SQL.
// Acá va lo que se puede decidir sin base, que es lo que más fácil se rompe después:
//
//  1. QUE UNA VENTANA A MEDIO ESCRIBIR NO PASE. Mostrar el mes entero bajo un rótulo que dice
//     «del 15 al 20» es peor que no tener el filtro: el número está bien y la lectura mal.
//  2. QUE LA META SE APAGUE. Es LA decisión de este cambio: la meta y el presupuesto se declaran
//     por MES COMPLETO, y medirlos contra seis días daría «no llegó» todos los meses. Es el mismo
//     error del «658 % SE PASÓ» que ya se corrigió una vez acá —un numerador que cubre otra cosa
//     que el denominador—, y por eso tiene prueba propia.

import (
	"context"
	"strings"
	"testing"

	"go.uber.org/zap"
)

// ── LO QUE SE ACEPTA ────────────────────────────────────────────────────────────────────────

func TestLoQueSeAceptaComoVentanaDeDias(t *testing.T) {
	casos := []struct {
		nombre, desde, hasta string
		quiere               VentanaDeDias
		falla                bool
	}{
		{nombre: "del 15 al 20", desde: "15", hasta: "20", quiere: VentanaDeDias{15, 20}},
		{nombre: "un solo día", desde: "7", hasta: "7", quiere: VentanaDeDias{7, 7}},
		{nombre: "el mes entero sigue siendo una ventana", desde: "1", hasta: "31", quiere: VentanaDeDias{1, 31}},
		// Las dos vacías es el caso NORMAL: la pantalla sin el filtro puesto.
		{nombre: "sin filtro", desde: "", hasta: "", quiere: VentanaDeDias{}},
		{nombre: "con espacios", desde: " 27 ", hasta: " 31 ", quiere: VentanaDeDias{27, 31}},

		// UNA SOLA PUNTA ES UN ERROR, no «del 15 en adelante»: casi siempre es un campo que se
		// quedó sin llenar, y adivinar la otra punta mostraría un número que nadie pidió.
		{nombre: "solo desde", desde: "15", hasta: "", falla: true},
		{nombre: "solo hasta", desde: "", hasta: "20", falla: true},

		{nombre: "día 0", desde: "0", hasta: "20", falla: true},
		{nombre: "día 32", desde: "15", hasta: "32", falla: true},
		{nombre: "negativo", desde: "-3", hasta: "20", falla: true},
		{nombre: "no es número", desde: "quince", hasta: "20", falla: true},
		// Dar la vuelta al mes («del 28 al 3») sería otra cosa —tramos de dos meses distintos— y
		// nadie lo pidió. Rechazarlo deja la puerta abierta a construirlo bien si hace falta.
		{nombre: "al revés", desde: "28", hasta: "3", falla: true},
	}
	for _, c := range casos {
		got, err := LeerVentanaDeDias(c.desde, c.hasta)
		if c.falla {
			if err == nil {
				t.Errorf("%s: se aceptó (%+v) y tenía que fallar", c.nombre, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.nombre, err)
			continue
		}
		if got != c.quiere {
			t.Errorf("%s: %+v, quiere %+v", c.nombre, got, c.quiere)
		}
	}
}

// El rótulo es lo que lee la persona en el aviso, y concuerda con un solo día.
func TestElRotuloDeLaVentana(t *testing.T) {
	if got := (VentanaDeDias{15, 20}).Rotulo(); got != "del 15 al 20 de cada mes" {
		t.Errorf("rótulo = %q", got)
	}
	if got := (VentanaDeDias{7, 7}).Rotulo(); got != "el 7 de cada mes" {
		t.Errorf("rótulo de un día = %q", got)
	}
	if got := (VentanaDeDias{}).Rotulo(); got != "" {
		t.Errorf("sin ventana el rótulo tiene que ser vacío, dio %q", got)
	}
}

// ── LO QUE SE APAGA ─────────────────────────────────────────────────────────────────────────

// LA META NO SE CONSULTA SIQUIERA, y la tabla sale sin nada contra qué comparar.
//
// Se mide por el resultado y no por «no se llamó al repositorio»: lo que importa es que la
// pantalla no muestre un cumplimiento calculado contra un mes entero.
func TestConVentanaDeDiasNoHayMetaNiCumplimiento(t *testing.T) {
	repo := &fakeRepo{
		partidasDeIngresoDelUsuario: []PartidaDelUsuario{{ClasificacionID: "c1", Clasificacion: "Datafonos"}},
		seriePartidas: []TendenciaPartida{{
			ClasificacionID: "c1", Clasificacion: "Datafonos",
			Serie: []PuntoPartida{{Periodo: "2026-01", Monto: "500000.00", Movs: 3}},
		}},
		// Meta declarada y GENEROSA: si se colara, el mes saldría muy por debajo de ella, que es
		// exactamente la lectura falsa que este cambio evita.
		metasIngreso: []MetaIngreso{{ClasificacionID: "c1", Periodo: "2026-01", Monto: "9000000.00"}},
	}
	svc := NewService(repo, nil, zap.NewNop(), false)

	res, err := svc.MiIngresoMesAMes(context.Background(), "e1", "u1", "2026-01", "2026-01",
		VentanaDeDias{Desde: 15, Hasta: 20})
	if err != nil {
		t.Fatalf("mes a mes: %v", err)
	}

	// La ventana llegó hasta la consulta: sin esto el recorte no existe, por más que la pantalla
	// esconda columnas.
	if repo.pidioVentana != (VentanaDeDias{Desde: 15, Hasta: 20}) {
		t.Errorf("al repositorio le llegó %+v", repo.pidioVentana)
	}
	// Y no hay meta ni cumplimiento en ninguna parte.
	if res.MesesComparables != 0 || res.CumplidoPct != "" {
		t.Errorf("salió un cumplimiento: comparables=%d pct=%q", res.MesesComparables, res.CumplidoPct)
	}
	for _, m := range res.Meses {
		if m.Meta != "" {
			t.Errorf("%s trae meta %q: se está comparando el mes entero contra unos días",
				m.Periodo, m.Meta)
		}
	}
	// Lo que entró SÍ se informa: esconder la meta no es esconder el dato.
	if res.Total != "500000.00" {
		t.Errorf("total = %q, quiere 500000.00", res.Total)
	}
	// Y la pantalla recibe la ventana, que es como sabe qué columnas esconder.
	if res.Ventana == nil || *res.Ventana != (VentanaDeDias{Desde: 15, Hasta: 20}) {
		t.Errorf("la respuesta no declara la ventana: %+v", res.Ventana)
	}
	// El aviso explica POR QUÉ no hay meta. Sin él, la columna vacía se lee como «nadie declaró
	// meta», que es otra cosa —y acá sería falso: meta hay—.
	if !strings.Contains(res.Aviso, "del 15 al 20 de cada mes") || !strings.Contains(res.Aviso, "mes completo") {
		t.Errorf("aviso = %q", res.Aviso)
	}
}

// SIN VENTANA, LA META SIGUE SALIENDO. Es la otra mitad: un apagado que se quedara pegado rompería
// la pantalla para el uso normal, que es el de todos los días.
func TestSinVentanaLaMetaSigueSaliendo(t *testing.T) {
	repo := &fakeRepo{
		partidasDeIngresoDelUsuario: []PartidaDelUsuario{{ClasificacionID: "c1", Clasificacion: "Datafonos"}},
		seriePartidas: []TendenciaPartida{{
			ClasificacionID: "c1", Clasificacion: "Datafonos",
			Serie: []PuntoPartida{{Periodo: "2026-01", Monto: "500000.00", Movs: 3}},
		}},
		metasIngreso: []MetaIngreso{{ClasificacionID: "c1", Periodo: "2026-01", Monto: "400000.00"}},
	}
	svc := NewService(repo, nil, zap.NewNop(), false)

	res, err := svc.MiIngresoMesAMes(context.Background(), "e1", "u1", "2026-01", "2026-01", VentanaDeDias{})
	if err != nil {
		t.Fatalf("mes a mes: %v", err)
	}
	if res.Ventana != nil {
		t.Errorf("sin filtro la respuesta no tiene que declarar ventana: %+v", res.Ventana)
	}
	if res.MesesComparables != 1 {
		t.Fatalf("meses comparables = %d, quiere 1", res.MesesComparables)
	}
	if res.MetaComparable != "400000.00" {
		t.Errorf("meta = %q, quiere 400000.00", res.MetaComparable)
	}
	if res.Total != "500000.00" {
		t.Errorf("total = %q, quiere 500000.00", res.Total)
	}
}

// El mismo apagado del lado del GASTO, que es la otra pantalla.
func TestConVentanaDeDiasElGastoNoTraePresupuesto(t *testing.T) {
	repo := &fakeRepo{
		areasDelUsuario: []AreaDelUsuario{{DepartamentoID: "d1", Departamento: "Logística"}},
		partidasDim: []GastoPartidaDimension{{
			ClasificacionID: "c1", Clasificacion: "Combustible",
			Gasto: "300000.00", Subpresupuesto: "0.00",
			Meses: []GastoMes{{Periodo: "2026-01", Gasto: "300000.00", Movs: 2}},
		}},
		presupuesto: []PresupuestoLinea{{DepartamentoID: "d1", Periodo: "2026-01", Monto: "1000000.00"}},
	}
	svc := NewService(repo, nil, zap.NewNop(), false)

	res, err := svc.MiPresupuestoMesAMes(context.Background(), "e1", "u1", "2026-01", "2026-01",
		"d1", VentanaDeDias{Desde: 15, Hasta: 20})
	if err != nil {
		t.Fatalf("mes a mes: %v", err)
	}
	if repo.pidioVentana != (VentanaDeDias{Desde: 15, Hasta: 20}) {
		t.Errorf("al repositorio le llegó %+v", repo.pidioVentana)
	}
	for _, m := range res.Meses {
		if m.Presupuesto != "" || m.ConsumidoPct != "" {
			t.Errorf("%s trae presupuesto %q y consumido %q: seis días contra el mes entero",
				m.Periodo, m.Presupuesto, m.ConsumidoPct)
		}
	}
	if res.Total != "300000.00" {
		t.Errorf("total = %q, quiere 300000.00", res.Total)
	}
	if !strings.Contains(res.Aviso, "del 15 al 20 de cada mes") {
		t.Errorf("aviso = %q", res.Aviso)
	}
}
