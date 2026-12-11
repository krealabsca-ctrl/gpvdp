package bancos

// «Control y presupuesto» de Finanzas: comparar lo comparable (18-nov-2026).
//
// MISMO DEFECTO que tenía «Mi presupuesto», en la pantalla que lo originó: el semáforo dividía el
// gasto de TODO el rango entre el presupuesto de los meses que lo tenían cargado. Con Logística
// —₡1.000.000 mensual en 3 de los 11 meses pedidos— eso daba «658,2 %, SE PASÓ», medido contra el
// sistema el 17-nov-2026.
//
// LO QUE NO PUEDE ROMPERSE AL ARREGLARLO: cuando el presupuesto cubre todos los meses con gasto,
// el resultado tiene que ser idéntico al de antes. El arreglo solo puede actuar donde había
// desajuste; si cambiara también el caso completo, estaría rompiendo lo que funcionaba.

import (
	"context"
	"testing"

	"go.uber.org/zap"
)

// Los 9 meses de gasto de Logística en 2026, abiertos por mes.
func gastoLogisticaPorMes() []GastoDimensionMes {
	return []GastoDimensionMes{
		{ID: "d-log", Periodo: "2026-01", Movs: 10, Gasto: "1470118.90"},
		{ID: "d-log", Periodo: "2026-02", Movs: 10, Gasto: "2170228.21"},
		{ID: "d-log", Periodo: "2026-03", Movs: 15, Gasto: "3435049.69"},
		{ID: "d-log", Periodo: "2026-04", Movs: 7, Gasto: "2115768.02"},
		{ID: "d-log", Periodo: "2026-05", Movs: 7, Gasto: "2152389.30"},
		{ID: "d-log", Periodo: "2026-06", Movs: 14, Gasto: "2642785.90"},
		{ID: "d-log", Periodo: "2026-07", Movs: 15, Gasto: "3002863.45"},
		{ID: "d-log", Periodo: "2026-08", Movs: 12, Gasto: "1857787.20"},
		{ID: "d-log", Periodo: "2026-09", Movs: 5, Gasto: "900462.00"},
	}
}

// El presupuesto real: ₡1.000.000 en julio, agosto y setiembre.
func presupuestoLogisticaLineas() []PresupuestoLinea {
	return []PresupuestoLinea{
		{DepartamentoID: "d-log", Departamento: "Logística", Periodo: "2026-07", Monto: "1000000.00"},
		{DepartamentoID: "d-log", Departamento: "Logística", Periodo: "2026-08", Monto: "1000000.00"},
		{DepartamentoID: "d-log", Departamento: "Logística", Periodo: "2026-09", Monto: "1000000.00"},
	}
}

func controlDeLogistica(t *testing.T) FilaControl {
	t.Helper()
	repo := &fakeRepo{
		gastoDim:    []GastoDimension{{ID: "d-log", Nombre: "Logística", Movs: 95, Gasto: "19747452.67"}},
		gastoDimMes: gastoLogisticaPorMes(),
		presupuesto: presupuestoLogisticaLineas(),
	}
	svc := NewService(repo, nil, zap.NewNop(), false)
	c, err := svc.ControlPresupuestario(context.Background(), "e1", "2026-01", "2026-11",
		AgruparPorDepartamento)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	for _, f := range c.Filas {
		if f.DepartamentoID == "d-log" {
			return f
		}
	}
	t.Fatal("no salió la fila de Logística")
	return FilaControl{}
}

// EL DEFECTO: el semáforo no puede dividir 9 meses de gasto entre 3 de presupuesto.
func TestElControlComparaSoloLosMesesConPresupuesto(t *testing.T) {
	f := controlDeLogistica(t)

	// 3.002.863,45 + 1.857.787,20 + 900.462,00 = 5.761.112,65
	if f.GastoComparable != "5761112.65" {
		t.Errorf("gasto comparable = %s; se esperaba el de los 3 meses con presupuesto", f.GastoComparable)
	}
	// 5.761.112,65 / 3.000.000 = 192,0 %. NO el 658,2 % que salía antes.
	if f.ConsumidoPct != "192.0" {
		t.Errorf("consumido = %s %%; se esperaba 192.0. El 658.2 %% salía de dividir el gasto de "+
			"NUEVE meses entre el presupuesto de TRES", f.ConsumidoPct)
	}
	// Disponible también sale de lo comparable: 3.000.000 − 5.761.112,65
	if f.Disponible != "-2761112.65" {
		t.Errorf("disponible = %s", f.Disponible)
	}
}

// EL GASTO TOTAL NO SE TOCA: por sí solo no miente, y perderlo sería peor.
func TestElControlConservaElGastoTotalDelRango(t *testing.T) {
	f := controlDeLogistica(t)

	if f.Gasto != "19747452.67" {
		t.Errorf("gasto = %s; el total del rango tiene que seguir estando completo", f.Gasto)
	}
	// Y las dos partes suman el total: nada se pierde por el camino.
	suma := dec(f.GastoComparable).Add(dec(f.GastoSinPresupuesto))
	if suma.StringFixed(2) != "19747452.67" {
		t.Errorf("comparable + sin presupuesto = %s; tiene que dar el total 19747452.67",
			suma.StringFixed(2))
	}
	if f.MesesSinPresupuesto != 6 {
		t.Errorf("meses sin presupuesto = %d; se esperaban 6 (enero a junio con gasto)",
			f.MesesSinPresupuesto)
	}
}

// NO SE ROMPE EL CASO COMPLETO: con presupuesto en todos los meses con gasto, el resultado es el
// mismo de siempre y `GastoComparable` es el gasto entero.
func TestElControlNoCambiaCuandoElPresupuestoCubreTodo(t *testing.T) {
	repo := &fakeRepo{
		gastoDim: []GastoDimension{{ID: "d-m", Nombre: "Mercadeo", Movs: 20, Gasto: "3000000.00"}},
		gastoDimMes: []GastoDimensionMes{
			{ID: "d-m", Periodo: "2026-08", Movs: 10, Gasto: "1000000.00"},
			{ID: "d-m", Periodo: "2026-09", Movs: 10, Gasto: "2000000.00"},
		},
		presupuesto: []PresupuestoLinea{
			{DepartamentoID: "d-m", Departamento: "Mercadeo", Periodo: "2026-08", Monto: "2000000.00"},
			{DepartamentoID: "d-m", Departamento: "Mercadeo", Periodo: "2026-09", Monto: "2000000.00"},
		},
	}
	svc := NewService(repo, nil, zap.NewNop(), false)
	c, err := svc.ControlPresupuestario(context.Background(), "e1", "2026-08", "2026-09",
		AgruparPorDepartamento)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	f := c.Filas[0]

	if f.GastoComparable != f.Gasto {
		t.Errorf("comparable = %s y gasto = %s; con cobertura completa son el mismo",
			f.GastoComparable, f.Gasto)
	}
	if f.MesesSinPresupuesto != 0 || f.GastoSinPresupuesto != "0.00" {
		t.Errorf("quedó gasto afuera con cobertura completa: %d mes(es), %s",
			f.MesesSinPresupuesto, f.GastoSinPresupuesto)
	}
	// 3.000.000 / 4.000.000 = 75 %, el mismo número que antes del cambio.
	if f.ConsumidoPct != "75.0" {
		t.Errorf("consumido = %s %%; se esperaba 75.0", f.ConsumidoPct)
	}
	if f.Estado != CtrlEnRango {
		t.Errorf("estado = %s", f.Estado)
	}
}

// SIN DETALLE MENSUAL se conserva el total: es el comportamiento anterior, no un cero silencioso.
//
// Protege de que un fallo en la consulta nueva deje todos los consumos en cero y las pantallas
// en verde, que es la forma más peligrosa de romperse.
func TestSinDetalleMensualElControlConservaElTotal(t *testing.T) {
	repo := &fakeRepo{
		gastoDim:    []GastoDimension{{ID: "d-log", Nombre: "Logística", Movs: 95, Gasto: "19747452.67"}},
		gastoDimMes: nil, // la consulta mensual no trajo nada
		presupuesto: presupuestoLogisticaLineas(),
	}
	svc := NewService(repo, nil, zap.NewNop(), false)
	c, err := svc.ControlPresupuestario(context.Background(), "e1", "2026-01", "2026-11",
		AgruparPorDepartamento)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	f := c.Filas[0]

	if f.GastoComparable != "19747452.67" {
		t.Errorf("comparable = %s; sin detalle mensual se conserva el total, no se pone en cero",
			f.GastoComparable)
	}
	if f.Estado != CtrlExcedido {
		t.Errorf("estado = %s; con 19,7 M contra 3 M sigue excedido", f.Estado)
	}
}

// EL AVISO DICE que el presupuesto no cubre el rango.
func TestElControlAvisaQueElPresupuestoNoCubreElRango(t *testing.T) {
	repo := &fakeRepo{
		gastoDim:    []GastoDimension{{ID: "d-log", Nombre: "Logística", Movs: 95, Gasto: "19747452.67"}},
		gastoDimMes: gastoLogisticaPorMes(),
		presupuesto: presupuestoLogisticaLineas(),
	}
	svc := NewService(repo, nil, zap.NewNop(), false)
	c, err := svc.ControlPresupuestario(context.Background(), "e1", "2026-01", "2026-11",
		AgruparPorDepartamento)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if c.Aviso == "" {
		t.Fatal("sin aviso, el 192 % se lee como si fuera de los 11 meses elegidos")
	}
}
