package cxc

// La aritmética del motor de indicadores, sin base de datos.

import (
	"testing"

	"github.com/shopspring/decimal"
)

// num y meta: atajos para que cada prueba se lea como lo que afirma y no como aritmética.
func num(s string) decimal.Decimal   { return decimal.RequireFromString(s) }
func meta(s string) *decimal.Decimal { v := num(s); return &v }

func TestMenosEsMejorInvierteLaDivision(t *testing.T) {
	// EL DEFECTO QUE ESTO EVITA: sin invertir, el vendedor cuya cartera arranca en 20 días
	// contra una meta de 40 aparecería cumpliendo el 50 % —el peor de la empresa— cuando es el
	// mejor. Un indicador de tiempo mal orientado premia exactamente a quien hay que corregir.
	if got := CumplimientoDirigido(num("20"), meta("40"), MenosEsMejor); got != "200" {
		t.Errorf("20 días contra meta de 40 es 200 %%, dio %q", got)
	}
	if got := CumplimientoDirigido(num("80"), meta("40"), MenosEsMejor); got != "50" {
		t.Errorf("80 días contra meta de 40 es 50 %%, dio %q", got)
	}
	// Y con «más es mejor» la división va como siempre.
	if got := CumplimientoDirigido(num("20"), meta("40"), MasEsMejor); got != "50" {
		t.Errorf("20 de 40 es 50 %%, dio %q", got)
	}
}

func TestSinMetaNoSeJuzga(t *testing.T) {
	// La regla que ordena todo el motor, y la razón de que el cumplimiento sea texto y no un
	// número: un 0 % sería el sistema inventando una exigencia que nadie declaró.
	if got := CumplimientoDirigido(num("10"), nil, MasEsMejor); got != "" {
		t.Errorf("sin meta no hay juicio, dio %q", got)
	}
	// Meta cero: «a este equipo no se le exige nada». Dividir entre cero no existe.
	if got := CumplimientoDirigido(num("10"), meta("0"), MasEsMejor); got != "" {
		t.Errorf("una meta de cero no se juzga, dio %q", got)
	}
}

func TestCeroDiasConMenosEsMejorCumple(t *testing.T) {
	// Cero días de arranque es el mejor resultado posible, pero meta/0 no es un número.
	// Devolver vacío diría «no se juzga» sobre algo que sí se juzgó.
	if got := CumplimientoDirigido(num("0"), meta("40"), MenosEsMejor); got != "100" {
		t.Errorf("cero días cumple; quiero 100, dio %q", got)
	}
}

func TestUnaRazonEsPorcentajeYNoAcumula(t *testing.T) {
	// Plata entre plata no son colones, y un porcentaje no se multiplica por los meses.
	i := Indicador{Magnitud: "recaudado", Entre: "cuota_colocada", Direccion: MasEsMejor}
	if i.Unidad() != UnidadPorcentaje {
		t.Errorf("una razón se dibuja como porcentaje, dio %q", i.Unidad())
	}
	if i.Acumula() {
		t.Error("una razón no acumula: multiplicarla por los meses daría metas imposibles")
	}
	// Y la magnitud sola sí conserva lo suyo.
	sola := Indicador{Magnitud: "recaudado", Direccion: MasEsMejor}
	if sola.Unidad() != UnidadDinero || !sola.Acumula() {
		t.Errorf("recaudado solo es dinero y acumula, dio %q acumula=%v",
			sola.Unidad(), sola.Acumula())
	}
}

func TestUnDenominadorEnCeroNoEsCeroPorCiento(t *testing.T) {
	// «Qué parte de lo colocado se recaudó» sobre quien no colocó nada es una pregunta sin
	// respuesta. Un 0 % lo pondría último en una lista donde no debería aparecer.
	i := Indicador{Magnitud: "recaudado", Entre: "cuota_colocada", Direccion: MasEsMejor}
	v := Vendedor{Recaudado: num("5000"), CuotaColocada: decimal.Zero}
	if _, hay := ValorDelIndicador(i, v); hay {
		t.Error("sin denominador no hay porcentaje, y dijo que sí lo había")
	}
}

func TestUnPMCSinBaseNoEsCeroDias(t *testing.T) {
	// Un cero acá pintaría como el más rápido de la empresa a quien no tiene ni un cobro
	// visible.
	sinBase := Vendedor{PMCDias: "", PMCBase: 0}
	if _, hay := sinBase.ValorDe("pmc_dias"); hay {
		t.Error("sin base el PMC no existe, y dijo que sí")
	}
	conBase := Vendedor{PMCDias: "31", PMCBase: 4}
	v, hay := conBase.ValorDe("pmc_dias")
	if !hay || v.String() != "31" {
		t.Errorf("con base el PMC vale 31, dio %s (hay=%v)", v.String(), hay)
	}
}

func TestConMetaYSinValorSeMuestraLaMetaPeroNoSeReprueba(t *testing.T) {
	// No se puede reprobar a alguien por un número que el sistema no pudo calcular. Pero la
	// meta sí se muestra: el usuario tiene que ver qué se le está exigiendo.
	i := Indicador{Clave: "pmc", Magnitud: "pmc_dias", Direccion: MenosEsMejor}
	ev := Evaluar(i, Vendedor{PMCBase: 0}, meta("45"), MetaDelEquipo, 1)
	if ev.Valor != "" {
		t.Errorf("sin base no hay valor, dio %q", ev.Valor)
	}
	if ev.Meta != "45" {
		t.Errorf("la meta se muestra igual, dio %q", ev.Meta)
	}
	if ev.Cumple != "" || ev.Logrado {
		t.Errorf("sin valor no hay juicio: cumple=%q logrado=%v", ev.Cumple, ev.Logrado)
	}
}

func TestLaMetaMensualSoloSeEscalaSiAcumula(t *testing.T) {
	colocados := Indicador{Magnitud: "colocados", Direccion: MasEsMejor}
	ev := Evaluar(colocados, Vendedor{Colocados: 24}, meta("2"), MetaDelEquipo, 12)
	if ev.Meta != "24" {
		t.Errorf("2 al mes por 12 meses son 24, dio %q", ev.Meta)
	}
	if ev.MetaMensual != "2" {
		t.Errorf("la mensual viaja sin escalar para poder explicarla, dio %q", ev.MetaMensual)
	}
	if !ev.Logrado {
		t.Error("24 de 24 es cumplir")
	}

	// La efectividad es un porcentaje: en doce meses sigue siendo 50, no 600.
	efec := Indicador{Magnitud: "pct_arranque", Direccion: MasEsMejor}
	ev = Evaluar(efec, Vendedor{PctArranque: "60"}, meta("50"), MetaDelEquipo, 12)
	if ev.Meta != "50" {
		t.Errorf("un porcentaje no se escala, dio %q", ev.Meta)
	}
}

func TestLaCascadaBuscaPrimeroALaPersona(t *testing.T) {
	m := MetasDeclaradas{
		PorVendedor:  map[string]map[string]decimal.Decimal{"i1": {"v1": num("2")}},
		PorCategoria: map[string]map[string]decimal.Decimal{"i1": {"c1": num("10")}},
	}
	if v, de := m.Para("i1", "v1", "c1"); v == nil || v.String() != "2" || de != MetaDeLaPersona {
		t.Errorf("manda la de la persona; dio %v / %q", v, de)
	}
	if v, de := m.Para("i1", "otro", "c1"); v == nil || v.String() != "10" || de != MetaDelEquipo {
		t.Errorf("sin excepción manda el equipo; dio %v / %q", v, de)
	}
	if v, de := m.Para("i1", "otro", "otra"); v != nil || de != "" {
		t.Errorf("sin ninguna de las dos no se juzga; dio %v / %q", v, de)
	}
}

func TestLaClaveSaleDelNombreYNoChoca(t *testing.T) {
	if got := ClaveDesde("Días en arrancar", nil); got != "dias_en_arrancar" {
		t.Errorf("acentos y espacios: quiero dias_en_arrancar, dio %q", got)
	}
	if got := ClaveDesde("Recaudo", []string{"recaudo"}); got != "recaudo_2" {
		t.Errorf("un nombre repetido se desempata en vez de rechazarse, dio %q", got)
	}
	// Un nombre que no deja ni una letra útil no puede dar una clave vacía.
	if got := ClaveDesde("¿?", nil); got == "" {
		t.Error("la clave nunca queda vacía")
	}
}

func TestPlataEntreContratosNoEsPorcentaje(t *testing.T) {
	// EL NÚMERO FALSO QUE CASI SE CUELA: dividir ₡1.000.000 entre 10 contratos da ₡100.000 por
	// contrato. Multiplicarlo por cien —como se hace con una razón de verdad— daría 10.000.000
	// y la pantalla lo rotularía «10 000 000 %». Un motor que deja construir eso es peor que
	// uno que no deja dividir.
	i := Indicador{Magnitud: "recaudado", Entre: "colocados", Direccion: MasEsMejor}
	if i.EsPorcentaje() {
		t.Fatal("plata entre contratos no es un porcentaje")
	}
	if i.Unidad() != UnidadNumero {
		t.Fatalf("unidad = %s, se esperaba un número a secas", i.Unidad())
	}
	v := Vendedor{Recaudado: num("1000000"), Colocados: 10}
	got, ok := ValorDelIndicador(i, v)
	if !ok {
		t.Fatal("la cifra existe: hay recaudo y hay contratos")
	}
	if got.String() != "100000" {
		t.Fatalf("valor = %s, se esperaba 100000 (colones por contrato)", got)
	}
}

func TestPlataEntrePlataSiEsPorcentaje(t *testing.T) {
	// Y el caso que sí lo es: lo que entró contra lo que se colocó son dos montos, y su
	// cociente por cien es la lectura que la Jefatura espera leer.
	i := Indicador{Magnitud: "recaudado", Entre: "cuota_colocada", Direccion: MasEsMejor}
	if !i.EsPorcentaje() {
		t.Fatal("plata entre plata sí es un porcentaje")
	}
	v := Vendedor{Recaudado: num("25000"), CuotaColocada: num("100000")}
	got, _ := ValorDelIndicador(i, v)
	if got.String() != "25" {
		t.Fatalf("valor = %s, se esperaba 25 (por ciento)", got)
	}
}
