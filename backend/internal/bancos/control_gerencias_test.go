package bancos

// El control agrupado por GERENCIA (migración 0130).
//
// Lo que estas pruebas protegen es una sola cosa: que el total de una gerencia sea exactamente la
// suma de sus departamentos. Es la propiedad por la que se eligió plegar en vez de consultar
// aparte, y la que hace que el GG pueda creerle a la pantalla.

import (
	"context"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// baseDeGerencias: dos gerencias con dos departamentos cada una, y uno sin atribuir.
func baseDeGerencias() *fakeRepo {
	return &fakeRepo{
		saludMeses: []SaludMes{{Periodo: "2026-08", Movs: 100, PctClasificado: "100.0"}},
		gastoDim: []GastoDimension{
			{ID: "d1", Nombre: "Logística", Movs: 3, Gasto: "300000.00"},
			{ID: "d2", Nombre: "Mantenimiento", Movs: 2, Gasto: "200000.00"},
			{ID: "d3", Nombre: "Ventas", Movs: 5, Gasto: "900000.00"},
			{ID: "d4", Nombre: "Mercadeo", Movs: 1, Gasto: "100000.00"},
			{ID: "d9", Nombre: "Tecnología", Movs: 4, Gasto: "400000.00"}, // sin gerencia
		},
		presupuesto: []PresupuestoLinea{
			{DepartamentoID: "d1", Departamento: "Logística", Periodo: "2026-08", Monto: "400000.00"},
			{DepartamentoID: "d2", Departamento: "Mantenimiento", Periodo: "2026-08", Monto: "600000.00"},
			{DepartamentoID: "d3", Departamento: "Ventas", Periodo: "2026-08", Monto: "1000000.00"},
			{DepartamentoID: "d4", Departamento: "Mercadeo", Periodo: "2026-08", Monto: "500000.00"},
			{DepartamentoID: "d9", Departamento: "Tecnología", Periodo: "2026-08", Monto: "800000.00"},
		},
		deQuienCuelga: map[string]GerenciaBreve{
			"d1": {ID: "g-op", Nombre: "Operacional"},
			"d2": {ID: "g-op", Nombre: "Operacional"},
			"d3": {ID: "g-ve", Nombre: "Ventas"},
			"d4": {ID: "g-ve", Nombre: "Ventas"},
			"d9": {}, // sin atribuir
		},
	}
}

func porGerencia(t *testing.T, repo *fakeRepo) (ControlPresupuestario, map[string]FilaControl) {
	t.Helper()
	got, err := servicioControl(repo).ControlPresupuestario(
		context.Background(), "emp", "2026-08", "2026-08", AgruparPorGerencia)
	if err != nil {
		t.Fatalf("ControlPresupuestario por gerencia: %v", err)
	}
	m := map[string]FilaControl{}
	for _, f := range got.Filas {
		m[f.Gerencia] = f
	}
	return got, m
}

// LA PROPIEDAD CENTRAL: cada gerencia vale la suma de sus departamentos, peso por peso.
func TestLaGerenciaValeLaSumaDeSusDepartamentos(t *testing.T) {
	t.Parallel()
	_, filas := porGerencia(t, baseDeGerencias())

	for _, f := range filas {
		sumaGasto, sumaPresu := decimal.Zero, decimal.Zero
		for _, h := range f.Hijos {
			sumaGasto = sumaGasto.Add(aDecimal(h.Gasto))
			sumaPresu = sumaPresu.Add(aDecimal(h.Presupuesto))
		}
		if f.Gasto != sumaGasto.StringFixed(2) {
			t.Errorf("%s: el gasto (%s) no es la suma de sus departamentos (%s)",
				f.Gerencia, f.Gasto, sumaGasto.StringFixed(2))
		}
		if f.Presupuesto != sumaPresu.StringFixed(2) {
			t.Errorf("%s: el presupuesto (%s) no es la suma de sus departamentos (%s)",
				f.Gerencia, f.Presupuesto, sumaPresu.StringFixed(2))
		}
	}

	// Y los números concretos, para que la prueba falle si cambia la aritmética y no solo la forma.
	if filas["Operacional"].Gasto != "500000.00" || filas["Operacional"].Presupuesto != "1000000.00" {
		t.Errorf("Operacional debía ser 500.000 de 1.000.000: %+v", filas["Operacional"])
	}
	if filas["Ventas"].Gasto != "1000000.00" || filas["Ventas"].Presupuesto != "1500000.00" {
		t.Errorf("Ventas debía ser 1.000.000 de 1.500.000: %+v", filas["Ventas"])
	}
}

// EL DEPARTAMENTO SIN GERENCIA NO DESAPARECE. Descartarlo haría que la suma de las gerencias fuera
// menor que el gasto real sin que nada lo diga: el GG leería ₡1,5 M donde hay ₡1,9 M.
func TestElDepartamentoSinGerenciaNoSePierde(t *testing.T) {
	t.Parallel()
	got, filas := porGerencia(t, baseDeGerencias())

	sin, hay := filas[RotuloSinGerencia]
	if !hay {
		t.Fatalf("falta la fila de departamentos sin gerencia; vinieron: %v", nombresDeFilas(got.Filas))
	}
	if sin.Gasto != "400000.00" {
		t.Errorf("la fila sin gerencia debía traer los ₡400.000 de Tecnología: %s", sin.Gasto)
	}
	if sin.GerenciaID != "" {
		t.Errorf("la fila sin gerencia no puede llevar un id de gerencia: %q", sin.GerenciaID)
	}
	// Va al final: es algo que configurar, no una gerencia más de la lista.
	if got.Filas[len(got.Filas)-1].Gerencia != RotuloSinGerencia {
		t.Errorf("la fila sin gerencia debe ir al final; el orden fue %v", nombresDeFilas(got.Filas))
	}

	// La suma de TODAS las filas tiene que dar el gasto total de la vista por departamento.
	total := decimal.Zero
	for _, f := range got.Filas {
		total = total.Add(aDecimal(f.Gasto))
	}
	if total.StringFixed(2) != got.TotalGasto {
		t.Errorf("la suma de las gerencias (%s) no da el total (%s): se perdió plata por el camino",
			total.StringFixed(2), got.TotalGasto)
	}
}

// El semáforo de la gerencia se calcula sobre SU total, no se hereda del peor hijo. Operacional
// tiene un departamento al 75 % y otro al 33 %: la gerencia va al 50 % y está en rango.
func TestElSemaforoDeLaGerenciaSaleDeSuPropioTotal(t *testing.T) {
	t.Parallel()
	_, filas := porGerencia(t, baseDeGerencias())

	op := filas["Operacional"]
	if op.ConsumidoPct != "50.0" {
		t.Errorf("Operacional gastó 500.000 de 1.000.000: debía ser 50,0 %%; fue %s", op.ConsumidoPct)
	}
	if op.Estado != CtrlEnRango {
		t.Errorf("al 50 %% la gerencia está en rango; quedó %s", op.Estado)
	}
	// Pero su departamento Logística SÍ está en alerta (300.000 de 400.000 = 75 %)... con la
	// política de fábrica (avisa al 80) todavía no lo está. Lo que importa es que el hijo conserve
	// su propio estado y no el de la madre.
	for _, h := range op.Hijos {
		if h.Departamento == "Logística" && h.ConsumidoPct != "75.0" {
			t.Errorf("el hijo debe conservar su propio porcentaje: %s", h.ConsumidoPct)
		}
	}
}

// Una gerencia sin un solo presupuesto no pinta semáforo: un 0 % se leería como «va perfecto».
func TestLaGerenciaSinPresupuestoNoPintaSemaforo(t *testing.T) {
	t.Parallel()
	repo := baseDeGerencias()
	repo.presupuesto = nil
	_, filas := porGerencia(t, repo)

	op := filas["Operacional"]
	if op.Estado != CtrlSinPresupuesto {
		t.Errorf("sin presupuesto el estado debe ser SIN_PRESUPUESTO; quedó %s", op.Estado)
	}
	if op.ConsumidoPct != "" || op.Presupuesto != "" || op.Disponible != "" {
		t.Errorf("sin presupuesto no se inventan porcentajes ni disponibles: %+v", op)
	}
	// El gasto sí se muestra: eso se gastó, con presupuesto o sin él.
	if op.Gasto != "500000.00" {
		t.Errorf("el gasto se muestra igual: %s", op.Gasto)
	}
}

// Los meses con presupuesto se toman del MÁXIMO de los hijos, no de la suma: dos departamentos que
// cubren los mismos 3 meses dan 3, no 6, y «6 de 3 meses» no significa nada.
func TestLosMesesDeLaGerenciaNoSeSuman(t *testing.T) {
	t.Parallel()
	hijos := []FilaControl{
		{Departamento: "A", MesesConPresupuesto: 3, Presupuesto: "100.00", Gasto: "50.00", GastoComparable: "50.00"},
		{Departamento: "B", MesesConPresupuesto: 3, Presupuesto: "100.00", Gasto: "50.00", GastoComparable: "50.00"},
	}
	g := sumarGerencia("g1", "Una", hijos, UmbralesDe(PoliticaPresupuesto{}))
	if g.MesesConPresupuesto != 3 {
		t.Errorf("dos departamentos sobre los mismos 3 meses dan 3, no %d", g.MesesConPresupuesto)
	}
}

func nombresDeFilas(filas []FilaControl) []string {
	out := make([]string, 0, len(filas))
	for _, f := range filas {
		out = append(out, f.Gerencia)
	}
	return out
}

// NO se entra al detalle «de una gerencia»: la consulta de partidas solo distingue sede de
// departamento, así que una gerencia caería en la rama de departamento y, con el id de una
// gerencia, no filtraría nada — devolviendo las partidas de TODA la empresa como si fueran suyas.
func TestNoSePuedeEntrarAlDetalleDeUnaGerencia(t *testing.T) {
	t.Parallel()
	_, err := servicioControl(baseDeGerencias()).PartidasDeDimension(
		context.Background(), "emp", "2026-08", "2026-08", AgruparPorGerencia, "g-op", VentanaDeDias{})
	if err != ErrDimensionInvalida {
		t.Fatalf("se esperaba ErrDimensionInvalida y vino: %v", err)
	}
}

// El hijo sin gerencia NO hereda el rótulo de la fila madre: «Departamentos sin gerencia asignada»
// no es el nombre de ninguna gerencia, y copiarlo al hijo lo haría parecer una.
func TestElHijoSinGerenciaNoHeredaElRotulo(t *testing.T) {
	t.Parallel()
	_, filas := porGerencia(t, baseDeGerencias())
	for _, h := range filas[RotuloSinGerencia].Hijos {
		if h.Gerencia != "" || h.GerenciaID != "" {
			t.Errorf("%s no tiene gerencia: debía venir vacía y vino %q/%q",
				h.Departamento, h.Gerencia, h.GerenciaID)
		}
	}
	// El hijo que SÍ tiene gerencia la conserva.
	for _, h := range filas["Operacional"].Hijos {
		if h.Gerencia != "Operacional" || h.GerenciaID != "g-op" {
			t.Errorf("%s debía conservar su gerencia: %q/%q", h.Departamento, h.Gerencia, h.GerenciaID)
		}
	}
}

// EL AVISO NOMBRA LOS DEPARTAMENTOS SIN GERENCIA. Quien lee solo las filas de gerencia ve un
// total menor que el de la empresa; sin esta frase, lo natural es concluir que se gastó menos, no
// que falta configurar el organigrama.
func TestElAvisoNombraLosDepartamentosSinGerencia(t *testing.T) {
	t.Parallel()
	got, _ := porGerencia(t, baseDeGerencias())
	if !strings.Contains(got.Aviso, "no están atribuidos a ninguna gerencia") {
		t.Fatalf("el aviso no menciona los departamentos sin gerencia: %q", got.Aviso)
	}
	// Dice CUÁNTOS: un aviso sin número obliga a ir a contarlos a mano.
	if !strings.Contains(got.Aviso, "1 departamento(s)") {
		t.Errorf("el aviso debía decir que es 1: %q", got.Aviso)
	}
}

// Con TODOS atribuidos, ese aviso no aparece: un aviso que sale siempre deja de leerse.
func TestSinDepartamentosSueltosNoHayAviso(t *testing.T) {
	t.Parallel()
	repo := baseDeGerencias()
	repo.deQuienCuelga["d9"] = GerenciaBreve{ID: "g-op", Nombre: "Operacional"}
	got, _ := porGerencia(t, repo)
	if strings.Contains(got.Aviso, "no están atribuidos a ninguna gerencia") {
		t.Fatalf("no debía avisar: %q", got.Aviso)
	}
}
