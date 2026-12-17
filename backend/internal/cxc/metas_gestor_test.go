package cxc

// Las metas del gestor: una meta VACÍA deja el indicador informativo, con valor lo hace evaluar.
//
// Esa distinción es la respuesta a «¿qué se le mide al gestor?» (pregunta C del diagnóstico):
// la lista de lo que evalúa la define Cobranza llenando casillas en Parámetros, no el código.
// Por eso el vacío tiene que SIGNIFICAR algo y no colarse como un cero: un cero es una meta de
// cero por ciento, que es otra cosa.

import "testing"

func TestLaMetaVaciaNoEntraYElCeroSi(t *testing.T) {
	for _, c := range []struct {
		valor    string
		esperado int
		hay      bool
		porque   string
	}{
		{"70", 70, true, "una meta puesta evalúa"},
		{"0", 0, true, "cero es una meta de cero por ciento, no una meta ausente"},
		{"", 0, false, "vacío = el indicador se muestra pero no se juzga"},
		{"   ", 0, false, "solo espacios es igual que vacío"},
		{"ochenta", 0, false, "lo que no es número no se inventa como meta"},
	} {
		got, hay := metaDe(c.valor)
		if hay != c.hay {
			t.Errorf("valor %q: presente=%v, se esperaba %v (%s)", c.valor, hay, c.hay, c.porque)
			continue
		}
		if hay && got != c.esperado {
			t.Errorf("valor %q: meta=%d, se esperaba %d", c.valor, got, c.esperado)
		}
	}
}

// La validación del parámetro: el rango 0-100 y el vacío como respuesta legítima.
func TestLaMetaSeValidaComoPorcentajeOVacia(t *testing.T) {
	for _, c := range []struct {
		valor string
		ok    bool
	}{
		{"0", true}, {"70", true}, {"100", true},
		{"", true},   // vacío es válido: significa «no evaluar»
		{"  ", true}, // y los espacios también
		{"101", false}, {"-1", false}, {"150", false}, {"ochenta", false},
	} {
		err := validarParametro("META_COBERTURA_GESTION", c.valor)
		if c.ok && err != nil {
			t.Errorf("valor %q debió aceptarse: %v", c.valor, err)
		}
		if !c.ok && err == nil {
			t.Errorf("valor %q debió rechazarse", c.valor)
		}
	}
}

// Las tres metas tienen que estar DESBLOQUEADAS en la pantalla de Parámetros. Una meta que nadie
// lee sale bloqueada y no se puede editar, que es justo lo contrario de «configurable por
// pantalla»: sin esto, la decisión 8 de la Jefatura no se cumple.
func TestLasMetasSePuedenEditarEnLaPantalla(t *testing.T) {
	for _, clave := range []string{
		"META_COBERTURA_GESTION", "META_CUMPLIMIENTO_PROMESAS", "META_RECUPERADO",
	} {
		r, conocido := reglasParametros[clave]
		if !conocido {
			t.Errorf("%s no está en reglasParametros: la pantalla la mostraría como clave desconocida", clave)
			continue
		}
		if r.leidoPor == "" {
			t.Errorf("%s no declara quién la lee, así que saldría BLOQUEADA y no se podría editar", clave)
		}
		if r.tipo != "porcentaje_opcional" {
			t.Errorf("%s es %q: debería ser porcentaje_opcional para admitir el vacío", clave, r.tipo)
		}
	}
}
