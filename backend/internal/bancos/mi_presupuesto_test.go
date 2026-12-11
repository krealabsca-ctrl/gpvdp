package bancos

// «Mi presupuesto»: el recorte por área (mig 0124, 16-nov-2026).
//
// ESTA ES LA FUNCIÓN DE SEGURIDAD DE LA PANTALLA y por eso se prueba sin base: lo que tiene que
// resistir es que le entreguen un control con áreas ajenas adentro —que es exactamente lo que le
// llega, porque reusa el cálculo completo de Finanzas— y deje salir solo lo propio.
//
// El defecto que esto evita no da ningún error: un recorte que falla entrega la pantalla completa
// con el rótulo del área de quien la abrió, y nadie lo nota hasta que un jefe pregunta por qué ve
// el gasto de otra gerencia.
//
// Y LO SIN DUEÑO NO ES DE NADIE. Hoy son ₡127,5 M (el 37,9 % del gasto): repartirlo haría a cada
// área más grande de lo que es, y mostrárselo a un jefe sería mostrarle plata de toda la empresa.

import (
	"strings"
	"testing"
)

func controlDeMuestra() ControlPresupuestario {
	return ControlPresupuestario{
		Desde: "2026-10", Hasta: "2026-10",
		Filas: []FilaControl{
			{DepartamentoID: "d-ope", Departamento: "Operaciones", Presupuesto: "50000000.00",
				Gasto: "48115442.00", Estado: CtrlAlerta, Movs: 104},
			{DepartamentoID: "d-fin", Departamento: "Finanzas", Presupuesto: "",
				Gasto: "119414681.00", Estado: CtrlSinPresupuesto, Movs: 239},
			{DepartamentoID: "d-mer", Departamento: "Mercadeo", Presupuesto: "5000000.00",
				Gasto: "4199019.00", Estado: CtrlEnRango, Movs: 15},
			// La fila del gasto sin dueño: sin id, y no es de nadie.
			{DepartamentoID: "", Departamento: "(sin asignar)", Gasto: "127526463.00", Movs: 651},
		},
		TotalGasto: "299255605.00", SinAsignar: "127526463.00", SinAsignarMovs: 651,
		Meses: []SaludMes{{Periodo: "2026-10", PctClasificado: "94.0", Comparable: true}},
		Aviso: "",
	}
}

// SOLO SALEN LAS ÁREAS DE LA PERSONA.
func TestMiPresupuestoNoDejaPasarAreasAjenas(t *testing.T) {
	mp := RecortarAMisAreas(controlDeMuestra(), []AreaDelUsuario{
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})

	if len(mp.Filas) != 1 {
		t.Fatalf("filas = %d; se esperaba solo Mercadeo. Las ajenas: %+v", len(mp.Filas), mp.Filas)
	}
	if mp.Filas[0].Departamento != "Mercadeo" {
		t.Errorf("salió %q", mp.Filas[0].Departamento)
	}
	// Los totales son de SU área, no de la empresa: ₡4,2 M y no ₡299,2 M.
	if mp.TotalGasto != "4199019.00" {
		t.Errorf("total gasto = %s; se esperaba el de Mercadeo (4199019.00), no el de la empresa", mp.TotalGasto)
	}
	if mp.TotalPresupuesto != "5000000.00" {
		t.Errorf("total presupuesto = %s", mp.TotalPresupuesto)
	}
}

// EL GASTO SIN DUEÑO NO VIAJA, ni como fila ni dentro del total.
func TestMiPresupuestoNoMuestraElGastoSinDueno(t *testing.T) {
	// Incluso pidiendo TODAS las áreas reales, la fila sin id queda afuera.
	mp := RecortarAMisAreas(controlDeMuestra(), []AreaDelUsuario{
		{DepartamentoID: "d-ope", Departamento: "Operaciones", Rol: "TITULAR"},
		{DepartamentoID: "d-fin", Departamento: "Finanzas", Rol: "TITULAR"},
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})
	for _, f := range mp.Filas {
		if f.DepartamentoID == "" || strings.Contains(f.Departamento, "sin asignar") {
			t.Errorf("se coló el gasto sin dueño: %+v", f)
		}
	}
	// 48.115.442 + 119.414.681 + 4.199.019 = 171.729.142, SIN los 127,5 M sin dueño.
	if mp.TotalGasto != "171729142.00" {
		t.Errorf("total gasto = %s; se esperaba 171729142.00 (sin el gasto sin dueño)", mp.TotalGasto)
	}
}

// Un área SIN presupuesto se cuenta: es lo que va a ver casi todo el mundo al abrir.
func TestMiPresupuestoCuentaLasAreasSinPresupuesto(t *testing.T) {
	mp := RecortarAMisAreas(controlDeMuestra(), []AreaDelUsuario{
		{DepartamentoID: "d-fin", Departamento: "Finanzas", Rol: "TITULAR"},
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})
	if mp.SinPresupuesto != 1 {
		t.Errorf("sin_presupuesto = %d; Finanzas no tiene monto definido", mp.SinPresupuesto)
	}
	// Y el total de presupuesto solo suma lo que SÍ está definido.
	if mp.TotalPresupuesto != "5000000.00" {
		t.Errorf("total presupuesto = %s; Finanzas no aporta nada", mp.TotalPresupuesto)
	}
}

// Las áreas viajan SIEMPRE, aunque no tengan gasto: «no aparece» y «no gastó» son distintos.
func TestMiPresupuestoNombraMisAreasAunqueNoTenganGasto(t *testing.T) {
	mp := RecortarAMisAreas(controlDeMuestra(), []AreaDelUsuario{
		{DepartamentoID: "d-tec", Departamento: "Tecnología", Rol: "SUPLENTE"},
	})
	if len(mp.Filas) != 0 {
		t.Errorf("filas = %d; Tecnología no tiene gasto en el control", len(mp.Filas))
	}
	if len(mp.Areas) != 1 || mp.Areas[0].Departamento != "Tecnología" {
		t.Errorf("las áreas no viajaron: %+v", mp.Areas)
	}
	// El rol viaja: un suplente tiene que saber que lo está viendo como suplente.
	if mp.Areas[0].Rol != "SUPLENTE" {
		t.Errorf("rol = %q", mp.Areas[0].Rol)
	}
	if mp.TotalGasto != "0.00" {
		t.Errorf("total gasto = %s; sin filas tiene que ser 0,00 y no vacío", mp.TotalGasto)
	}
}

// La salud de clasificación SÍ viaja: no revela movimientos y sin ella un mes a medio clasificar
// se lee como un mes de bajo gasto.
func TestMiPresupuestoConservaLaSaludDelMes(t *testing.T) {
	mp := RecortarAMisAreas(controlDeMuestra(), []AreaDelUsuario{
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})
	if len(mp.Meses) != 1 || mp.Meses[0].PctClasificado != "94.0" {
		t.Errorf("la salud del mes no viajó: %+v", mp.Meses)
	}
}

// ── El aviso NO se hereda del control de Finanzas (27-nov-2026) ─────────────────────────────

// LA PROSA DE FINANZAS NO PASA. Reusar el cálculo no autoriza a reusar la frase: el jefe de área
// leía «651 movimiento(s) de gasto no tienen departamento asignado» —plata de toda la empresa— y
// «2 mes(es) del rango están a medio clasificar», que el mes a mes ya dice nombrando los meses.
func TestMiPresupuestoNoCopiaLaProsaDeFinanzas(t *testing.T) {
	ctrl := controlDeMuestra()
	ctrl.Aviso = "2 mes(es) del rango están a medio clasificar: el gasto que se ve es MENOR que el " +
		"real · 651 movimiento(s) de gasto no tienen departamento asignado: esa plata no se le " +
		"cobra a nadie."

	mp := RecortarAMisAreas(ctrl, []AreaDelUsuario{
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})

	for _, ajeno := range []string{"651", "mes(es)", "medio clasificar", "no se le cobra a nadie"} {
		if strings.Contains(mp.Aviso, ajeno) {
			t.Errorf("se coló la prosa de Finanzas (%q) en una pantalla recortada: %s", ajeno, mp.Aviso)
		}
	}
}

// LO QUE SÍ SE DICE: un desglose por partida que reparte más de lo autorizado al área. Es un
// problema del PRESUPUESTO, no del gasto: mirando el consumo no se descubre nunca.
func TestMiPresupuestoAvisaDelSubpresupuestoSobregirado(t *testing.T) {
	ctrl := controlDeMuestra()
	for i := range ctrl.Filas {
		if ctrl.Filas[i].DepartamentoID == "d-mer" {
			ctrl.Filas[i].SinRepartir = "-1200000.00"
		}
	}

	mp := RecortarAMisAreas(ctrl, []AreaDelUsuario{
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})

	if !strings.Contains(mp.Aviso, "En una de tus áreas") {
		t.Errorf("con un área sobregirada tiene que ir en singular: %q", mp.Aviso)
	}
	if !strings.Contains(mp.Aviso, "promete plata que el total no tiene") {
		t.Errorf("el aviso no dice qué está mal: %q", mp.Aviso)
	}
}

// Y EL SOBREGIRO DE UN ÁREA AJENA NO ME AVISA: el aviso se cuenta sobre MIS filas, no sobre las
// del control completo. Contarlo sobre `ctrl` sería la misma fuga por otra puerta.
func TestElSobregiroDeOtraAreaNoMeAvisa(t *testing.T) {
	ctrl := controlDeMuestra()
	for i := range ctrl.Filas {
		if ctrl.Filas[i].DepartamentoID == "d-ope" {
			ctrl.Filas[i].SinRepartir = "-9000000.00"
		}
	}

	mp := RecortarAMisAreas(ctrl, []AreaDelUsuario{
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})

	if mp.Aviso != "" {
		t.Errorf("Operaciones no es suya y aun así se le avisó: %q", mp.Aviso)
	}
}

// SIN NADA QUE DECIR, NO SE DICE NADA. Un aviso que aparece siempre deja de leerse.
func TestMiPresupuestoSinProblemasNoAvisa(t *testing.T) {
	mp := RecortarAMisAreas(controlDeMuestra(), []AreaDelUsuario{
		{DepartamentoID: "d-mer", Departamento: "Mercadeo", Rol: "TITULAR"},
	})
	if mp.Aviso != "" {
		t.Errorf("aviso = %q; no hay nada que avisar", mp.Aviso)
	}
}

// Con un alcance vacío NO sale ni una fila. Es la segunda guarda: el servicio ya corta antes, pero
// si alguien reordena eso, acá no pasa nada igual.
func TestMiPresupuestoConAlcanceVacioNoDevuelveNada(t *testing.T) {
	mp := RecortarAMisAreas(controlDeMuestra(), nil)
	if len(mp.Filas) != 0 {
		t.Fatalf("con alcance vacío salieron %d fila(s): el recorte se abrió en vez de cerrarse", len(mp.Filas))
	}
	if mp.TotalGasto != "0.00" {
		t.Errorf("total gasto = %s con alcance vacío", mp.TotalGasto)
	}
	// Y las listas van vacías, no nulas: un nil de Go se serializa como `null` y rompe la pantalla.
	if mp.Filas == nil || mp.Meses == nil {
		t.Error("las listas vinieron nulas")
	}
}
