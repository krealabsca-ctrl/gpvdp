package nomina

// El catálogo inicial de conceptos de nómina, contra el guardarraíl legal (18-nov-2026).
//
// ── POR QUÉ ESTE ARCHIVO ─────────────────────────────────────────────────────────────────────
//
// `ConceptosBase` decide qué entra y qué no entra a la base contributiva de la CCSS en CADA
// instalación nueva. Una bandera mal puesta acá no rompe nada, no falla ninguna prueba y no se
// ve en pantalla: simplemente sale menos dinero reportado, mes tras mes, en todas las empresas.
//
// El guardarraíl del proyecto es explícito: las comisiones y las bonificaciones habituales SON
// salario en Costa Rica, y el sistema no puede usarse para bajar la base por debajo de lo que la
// ley exige. Lo único que legítimamente queda afuera es lo que la ley excluye —y eso tiene que
// venir con su base legal escrita, que es además lo que el panel de RRHH exige para no levantar
// una alerta.

import (
	"strings"
	"testing"
)

// LO QUE LA LEY DICE QUE ES SALARIO, ESTÁ AFECTO Y BLOQUEADO.
//
// Si alguien pone en false cualquiera de estas banderas, esta prueba falla. Es la red que impide
// que una «optimización» de la planilla entre por el catálogo inicial.
func TestLoQueEsSalarioNoPuedeSalirDeLaBaseCCSS(t *testing.T) {
	// Los nombres salen del Código de Trabajo y de la jurisprudencia, no de una preferencia.
	debenSerSalario := []string{
		"Salario ordinario",
		"Horas extra",
		"Comisiones",
		"Bonificación habitual",
		"Vacaciones disfrutadas",
	}
	for _, nombre := range debenSerSalario {
		c, ok := conceptoBasePorNombre(nombre)
		if !ok {
			t.Errorf("falta %q en el catálogo inicial", nombre)
			continue
		}
		if !c.AfectaCCSS {
			t.Errorf("%q NO afecta la base CCSS: es salario por ley y tiene que cotizar", nombre)
		}
		if !c.AfectaRenta {
			t.Errorf("%q no afecta renta", nombre)
		}
		if !c.AfectaAguinaldo {
			t.Errorf("%q no entra al aguinaldo", nombre)
		}
		// DeSistema = la empresa no puede cambiarle las banderas desde la pantalla. Sin esto, el
		// guardarraíl se salta con dos clics.
		if !c.DeSistema {
			t.Errorf("%q es editable por la empresa: sus banderas tienen que estar bloqueadas", nombre)
		}
	}
}

// TODO LO QUE QUEDA FUERA DE LA BASE DEBE DECIR POR QUÉ.
//
// Es la diferencia entre «la ley lo excluye» y «lo sacamos». Un concepto no afecto sin base legal
// levanta alerta en el panel de RRHH, así que el catálogo inicial no puede nacer con una.
func TestTodoConceptoFueraDeLaBaseTraeSuBaseLegal(t *testing.T) {
	for _, c := range ConceptosBase {
		// Las DEDUCCIONES no afectan la base por definición: descuentan del neto, no son
		// remuneración. No se les pide base legal.
		if c.Tipo != ConceptoIngreso {
			continue
		}
		if c.AfectaCCSS {
			continue
		}
		if strings.TrimSpace(c.BaseLegal) == "" {
			t.Errorf("%q es un INGRESO que no cotiza y no dice por qué: sin base legal, sacar algo "+
				"de la base CCSS es subdeclarar", c.Nombre)
		}
	}
}

// LOS REEMBOLSOS QUEDAN FUERA, Y SU BASE LEGAL DICE DÓNDE ESTÁ EL LÍMITE.
//
// Un viático contra comprobantes restituye un gasto y no es salario. Un monto fijo mensual sin
// comprobantes SÍ lo es, y el texto tiene que decirlo: es lo único que separa el uso legítimo del
// que vacía la base.
func TestLosReembolsosExplicanSuLimite(t *testing.T) {
	for _, nombre := range []string{"Viáticos", "Reembolso de gastos"} {
		c, ok := conceptoBasePorNombre(nombre)
		if !ok {
			t.Errorf("falta %q", nombre)
			continue
		}
		if c.AfectaCCSS || c.AfectaRenta || c.AfectaAguinaldo {
			t.Errorf("%q afecta la base: un reembolso no remunera trabajo", nombre)
		}
		if !strings.Contains(strings.ToLower(c.BaseLegal), "comprobante") {
			t.Errorf("%q no dice que necesita comprobantes: sin esa condición, el concepto sirve "+
				"para sacar salario de la base con otro nombre. Base legal: %q", nombre, c.BaseLegal)
		}
	}
}

// LAS DEDUCCIONES CON PRELACIÓN LEGAL NO SE TOCAN desde la pantalla.
func TestLasDeduccionesJudicialesEstanBloqueadas(t *testing.T) {
	for _, nombre := range []string{"Pensión alimentaria", "Embargo judicial"} {
		c, ok := conceptoBasePorNombre(nombre)
		if !ok {
			t.Errorf("falta %q", nombre)
			continue
		}
		if !c.DeSistema {
			t.Errorf("%q es editable: una orden judicial no la ajusta la empresa", nombre)
		}
	}
}

func conceptoBasePorNombre(nombre string) (conceptoBase, bool) {
	for _, c := range ConceptosBase {
		if c.Nombre == nombre {
			return c, true
		}
	}
	return conceptoBase{}, false
}
