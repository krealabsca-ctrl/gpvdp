package bancos

// El semáforo del presupuesto sale de la política de la empresa (migración 0130).
//
// Antes el umbral era un campo de pantalla con 90 % de default: cada quien lo movía, se perdía al
// salir, y dos personas leían la misma empresa con criterios distintos sin saberlo. Estas pruebas
// fijan que el criterio es UNO y que viaja en la respuesta para poder mostrarlo.

import (
	"context"
	"testing"
)

func TestElSemaforoSaleDeLaPoliticaDeLaEmpresa(t *testing.T) {
	t.Parallel()
	repo := func(politica PoliticaPresupuesto) *fakeRepo {
		return &fakeRepo{
			politica:   politica,
			saludMeses: []SaludMes{{Periodo: "2026-08", Movs: 100, PctClasificado: "100.0"}},
			gastoDim: []GastoDimension{
				{ID: "d1", Nombre: "Casi", Movs: 1, Gasto: "800000.00"},    // 80 %
				{ID: "d2", Nombre: "Pasado", Movs: 1, Gasto: "1100000.00"}, // 110 %
			},
			presupuesto: []PresupuestoLinea{
				{DepartamentoID: "d1", Departamento: "Casi", Periodo: "2026-08", Monto: "1000000.00"},
				{DepartamentoID: "d2", Departamento: "Pasado", Periodo: "2026-08", Monto: "1000000.00"},
			},
		}
	}
	control := func(p PoliticaPresupuesto) map[string]FilaControl {
		t.Helper()
		got, err := servicioControl(repo(p)).ControlPresupuestario(
			context.Background(), "emp", "2026-08", "2026-08", AgruparPorDepartamento)
		if err != nil {
			t.Fatalf("ControlPresupuestario: %v", err)
		}
		porNombre := map[string]FilaControl{}
		for _, f := range got.Filas {
			porNombre[f.Departamento] = f
		}
		return porNombre
	}

	// Con la política de fábrica (avisa al 80), el que consumió 80 % YA está en alerta.
	deFabrica := control(PoliticaPresupuesto{})
	if deFabrica["Casi"].Estado != CtrlAlerta {
		t.Errorf("con aviso en 80, el 80 %% debe ser ALERTA; quedó %s", deFabrica["Casi"].Estado)
	}
	if deFabrica["Pasado"].Estado != CtrlExcedido || deFabrica["Pasado"].Disponible != "-100000.00" {
		t.Errorf("el que se pasó debe quedar EXCEDIDO con disponible negativo: %+v", deFabrica["Pasado"])
	}

	// La empresa que avisa recién al 90 lee el MISMO 80 % como en rango. El criterio no es del
	// usuario que mira la pantalla: es el que Finanzas o el GG declararon para toda la empresa.
	masHolgada := control(PoliticaPresupuesto{Aviso: "90", Critico: "100"})
	if masHolgada["Casi"].Estado != CtrlEnRango {
		t.Errorf("con aviso en 90, el 80 %% debe estar EN_RANGO; quedó %s", masHolgada["Casi"].Estado)
	}

	// Y la que da por perdida un área recién al 120 % no pinta en rojo al que va en 110. Esto es
	// lo que el umbral de pantalla NO podía expresar: el crítico estaba clavado en 100 %.
	muyHolgada := control(PoliticaPresupuesto{Aviso: "90", Critico: "120"})
	if muyHolgada["Pasado"].Estado != CtrlAlerta {
		t.Errorf("con crítico en 120, el 110 %% debe ser ALERTA y no EXCEDIDO; quedó %s", muyHolgada["Pasado"].Estado)
	}
}

func TestLosUmbralesAplicadosVuelvenEnLaRespuesta(t *testing.T) {
	t.Parallel()
	// Sin esto, la pantalla no puede decir contra qué porcentaje se está juzgando a nadie, y el
	// semáforo vuelve a ser un color sin criterio visible.
	got, err := servicioControl(&fakeRepo{politica: PoliticaPresupuesto{Aviso: "75", Critico: "95"}}).
		ControlPresupuestario(context.Background(), "emp", "2026-08", "2026-08", AgruparPorDepartamento)
	if err != nil {
		t.Fatalf("ControlPresupuestario: %v", err)
	}
	if got.UmbralAlertaPct != "75" || got.UmbralCriticoPct != "95" {
		t.Errorf("los umbrales aplicados deben volver para poder mostrarlos; volvieron %q y %q",
			got.UmbralAlertaPct, got.UmbralCriticoPct)
	}
	if got.Politica.Aviso != "75" {
		t.Errorf("la política entera debe volver, para poder decir si es la de fábrica: %+v", got.Politica)
	}
}
