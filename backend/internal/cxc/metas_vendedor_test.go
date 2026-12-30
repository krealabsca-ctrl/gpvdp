package cxc

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func diaDeMeta(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		t.Fatalf("fecha %q: %v", s, err)
	}
	return d
}

func TestLosMesesSeCuentanNoSeEstiman(t *testing.T) {
	// El defecto que esta función existe para evitar: comparar lo colocado en un año contra la
	// meta de un mes. Ya pasó en presupuesto («658 % SE PASÓ») y en el flujo de caja.
	casos := []struct {
		desde, hasta string
		quiero       int
		porque       string
	}{
		{"2026-11-01", "2026-11-30", 1, "un mes entero es un mes"},
		{"2026-01-01", "2026-12-31", 12, "un año son doce, no 365/30 = 12,17"},
		{"2026-01-15", "2026-03-20", 3, "meses tocados, no bloques de 30 días"},
		{"2026-11-15", "2026-11-16", 1, "un rango de un día sigue siendo parte de un mes"},
		{"2025-07-01", "2026-06-30", 12, "cruza el año"},
		{"2026-11-30", "2026-11-01", 1, "al revés no explota"},
	}
	for _, c := range casos {
		if got := MesesDelPeriodo(diaDeMeta(t, c.desde), diaDeMeta(t, c.hasta)); got != c.quiero {
			t.Errorf("de %s a %s: quiero %d meses, dio %d (%s)",
				c.desde, c.hasta, c.quiero, got, c.porque)
		}
	}
}

func TestLaMetaMensualSeEscalaAlPeriodo(t *testing.T) {
	cuarenta := decimal.NewFromInt(40)

	anual := MetaDelPeriodo(&cuarenta, 12)
	if anual == nil || !anual.Equal(decimal.NewFromInt(480)) {
		t.Fatalf("40 al mes por 12 meses son 480, dio %v", anual)
	}
	// Y un mes es la meta tal cual.
	mes := MetaDelPeriodo(&cuarenta, 1)
	if mes == nil || !mes.Equal(cuarenta) {
		t.Fatalf("un mes es la meta tal cual, dio %v", mes)
	}
}

func TestSinMetaNoSeInventaUnCero(t *testing.T) {
	// Lo que separa «informativo» de «reprobado»: si pasar por acá convirtiera el nil en cero,
	// todos los vendedores de una categoría sin metas aparecerían fallando.
	if MetaDelPeriodo(nil, 12) != nil {
		t.Error("una meta sin definir tiene que seguir sin definir después de escalarla")
	}
	if got := Cumplimiento(decimal.NewFromInt(100), nil); got != "" {
		t.Errorf("sin meta no hay cumplimiento que mostrar, dio %q", got)
	}
}

func TestCumplimientoContraUnaMetaDeCero(t *testing.T) {
	// Cero es una meta legítima: «a los brokers no les exijo colocación». Pero cumplir cero no
	// es un porcentaje —dividir entre cero no existe— y el sistema no puede inventar uno.
	cero := decimal.Zero
	if got := Cumplimiento(decimal.NewFromInt(5), &cero); got != "" {
		t.Errorf("contra una meta de cero no hay porcentaje, dio %q", got)
	}
}

func TestCumplimientoCuentaBien(t *testing.T) {
	meta := decimal.NewFromInt(480)
	if got := Cumplimiento(decimal.NewFromInt(240), &meta); got != "50" {
		t.Errorf("240 de 480 es 50 %%, dio %q", got)
	}
	// Pasarse de la meta se dice, no se recorta a 100: quien colocó el doble lo colocó.
	if got := Cumplimiento(decimal.NewFromInt(960), &meta); got != "200" {
		t.Errorf("960 de 480 es 200 %%, dio %q", got)
	}
}
