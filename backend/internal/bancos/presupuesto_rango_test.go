package bancos

// Declarar el presupuesto por rango. Lo que estas pruebas defienden es que una sola operación no
// pueda escribir de más en una tabla financiera, y que lo que PISA se cuente.

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMesesDelPresupuesto(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre      string
		desde       string
		hasta       string
		quiero      int
		primero     string
		ultimo      string
		quieroError error
		// enElMensaje: un pedazo que el texto del error tiene que traer. El tope informa CUÁNTOS
		// meses se pidieron, y ese número sale de contar el rango —no de la lista truncada en 600
		// que arma MesesEntreInclusive—, así que es falsificable.
		enElMensaje string
	}{
		{nombre: "un solo mes", desde: "2027-03", hasta: "2027-03", quiero: 1, primero: "2027-03", ultimo: "2027-03"},
		{nombre: "el año completo", desde: "2027-01", hasta: "2027-12", quiero: 12, primero: "2027-01", ultimo: "2027-12"},
		{nombre: "cruza el fin de año", desde: "2026-11", hasta: "2027-02", quiero: 4, primero: "2026-11", ultimo: "2027-02"},
		{nombre: "el tope justo", desde: "2027-01", hasta: "2029-12", quiero: 36, primero: "2027-01", ultimo: "2029-12"},

		{nombre: "un mes más que el tope", desde: "2027-01", hasta: "2030-01", quieroError: ErrRangoDePresupuestoLargo},
		{nombre: "el error de tecleo que motiva el tope", desde: "2026-01", hasta: "2099-12", quieroError: ErrRangoDePresupuestoLargo},
		{nombre: "rango gigante: el mensaje dice el número REAL", desde: "2026-01", hasta: "2099-12",
			quieroError: ErrRangoDePresupuestoLargo, enElMensaje: "888"},
		{nombre: "al revés", desde: "2027-12", hasta: "2027-01", quieroError: ErrRangoDePresupuestoInvalido},
		{nombre: "no es un período", desde: "marzo", hasta: "2027-03", quieroError: ErrRangoDePresupuestoInvalido},
		{nombre: "mes de dos dígitos mal escrito", desde: "2027-3", hasta: "2027-05", quieroError: ErrRangoDePresupuestoInvalido},
		{nombre: "vacío", desde: "", hasta: "", quieroError: ErrRangoDePresupuestoInvalido},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			meses, err := MesesDelPresupuesto(c.desde, c.hasta)
			if c.quieroError != nil {
				if !errors.Is(err, c.quieroError) {
					t.Fatalf("quiero %v; dio %v (%d meses)", c.quieroError, err, len(meses))
				}
				if len(meses) != 0 {
					t.Errorf("con error no se devuelve ningún mes; devolvió %d", len(meses))
				}
				if c.enElMensaje != "" && !strings.Contains(err.Error(), c.enElMensaje) {
					t.Errorf("el mensaje debe traer %q para no mentir sobre lo que se pidió; dice %q",
						c.enElMensaje, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("no debió fallar: %v", err)
			}
			if len(meses) != c.quiero {
				t.Fatalf("quiero %d meses; dio %d (%v)", c.quiero, len(meses), meses)
			}
			if meses[0] != c.primero || meses[len(meses)-1] != c.ultimo {
				t.Errorf("las puntas son %q..%q; quiero %q..%q", meses[0], meses[len(meses)-1], c.primero, c.ultimo)
			}
		})
	}
}

// El monto se valida ANTES de escribir nada: un negativo no puede llegar a la base ni en un mes
// ni en doce.
func TestRangoNoEscribeConMontoInvalido(t *testing.T) {
	t.Parallel()
	for _, malo := range []string{"-1", "-0.01", "mil", ""} {
		repo := &fakeRepo{}
		svc := servicioControl(repo)
		_, err := svc.GuardarPresupuestoEnRango(context.Background(), "emp", "d1", "",
			"2027-01", "2027-12", malo, "", "u1")
		if !errors.Is(err, ErrPresupuestoNegativo) {
			t.Errorf("con monto %q quiero ErrPresupuestoNegativo; dio %v", malo, err)
		}
		if repo.presuMeses != nil {
			t.Errorf("con monto %q no se debió tocar el repositorio; recibió %v", malo, repo.presuMeses)
		}
	}
}

// Un rango que el servicio rechaza tampoco llega al repositorio: el tope tiene que cortar ANTES
// de la base, no confiar en que la base aguante.
func TestRangoLargoNoLlegaAlRepositorio(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{}
	svc := servicioControl(repo)
	_, err := svc.GuardarPresupuestoEnRango(context.Background(), "emp", "d1", "",
		"2026-01", "2099-12", "1000000", "", "u1")
	if !errors.Is(err, ErrRangoDePresupuestoLargo) {
		t.Fatalf("quiero ErrRangoDePresupuestoLargo; dio %v", err)
	}
	if repo.presuMeses != nil {
		t.Errorf("no se debió tocar el repositorio; recibió %d meses", len(repo.presuMeses))
	}
}

// El caso que motiva todo: declarar un año en una sola operación.
func TestRangoDeclaraElAnioCompleto(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{presuCreados: 9, presuReemplazados: 3}
	svc := servicioControl(repo)

	res, err := svc.GuardarPresupuestoEnRango(context.Background(), "emp", "d1", "",
		"2027-01", "2027-12", "1000000", "presupuesto 2027", "u1")
	if err != nil {
		t.Fatalf("GuardarPresupuestoEnRango: %v", err)
	}
	if len(repo.presuMeses) != 12 {
		t.Fatalf("el repositorio debió recibir 12 meses; recibió %d (%v)", len(repo.presuMeses), repo.presuMeses)
	}
	if repo.presuMeses[0] != "2027-01" || repo.presuMeses[11] != "2027-12" {
		t.Errorf("los meses van de %q a %q", repo.presuMeses[0], repo.presuMeses[11])
	}
	if repo.presuGuardado[2] != "1000000.00" {
		t.Errorf("el monto llegó como %q; se escribe con dos decimales", repo.presuGuardado[2])
	}
	if res.Meses != 12 {
		t.Errorf("el resumen dice %d meses; son 12", res.Meses)
	}
	// LO QUE SE PISÓ SE CUENTA. Sin esto, quien carga el año encima de un mes ya ajustado a mano
	// no se entera de que lo perdió.
	if res.Creados != 9 || res.Reemplazados != 3 {
		t.Errorf("el resumen dice creados=%d reemplazados=%d; quiero 9 y 3", res.Creados, res.Reemplazados)
	}
	if res.Desde != "2027-01" || res.Hasta != "2027-12" {
		t.Errorf("el resumen informa el rango %q..%q", res.Desde, res.Hasta)
	}
}

// El subpresupuesto por partida viaja por el mismo camino: si la partida se perdiera, el monto se
// escribiría como TOTAL del departamento y el control sumaría dos veces el mismo colón.
func TestRangoLlevaLaPartidaAlRepositorio(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{}
	svc := servicioControl(repo)
	if _, err := svc.GuardarPresupuestoEnRango(context.Background(), "emp", "d1", "cl-9",
		"2027-01", "2027-06", "500000", "", "u1"); err != nil {
		t.Fatalf("GuardarPresupuestoEnRango: %v", err)
	}
	if repo.presuClasifID != "cl-9" {
		t.Errorf("el repositorio recibió clasificacion_id = %q; quiero «cl-9»", repo.presuClasifID)
	}
	if len(repo.presuMeses) != 6 {
		t.Errorf("quiero 6 meses; recibió %d", len(repo.presuMeses))
	}
}

// Un monto en CERO es una declaración legítima —«esta área no gasta este mes»— y no puede
// confundirse con no haber declarado nada. Es la misma regla que ya rige la carga de un mes.
func TestRangoAceptaCero(t *testing.T) {
	t.Parallel()
	repo := &fakeRepo{}
	svc := servicioControl(repo)
	if _, err := svc.GuardarPresupuestoEnRango(context.Background(), "emp", "d1", "",
		"2027-01", "2027-03", "0", "sin asignación este trimestre", "u1"); err != nil {
		t.Fatalf("el cero es legítimo: %v", err)
	}
	if repo.presuGuardado[2] != "0.00" {
		t.Errorf("el cero llegó como %q", repo.presuGuardado[2])
	}
	if len(repo.presuMeses) != 3 {
		t.Errorf("quiero 3 meses; recibió %d", len(repo.presuMeses))
	}
}
