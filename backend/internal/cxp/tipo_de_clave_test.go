package cxp

import (
	"strings"
	"testing"
)

// El código del tipo de comprobante vive en las posiciones 30-31 de la clave de Hacienda, y la
// tabla es CONTRAINTUITIVA: la nota de crédito es 03, no 02 (02 es la de débito).
//
// Esta prueba es el guardarraíl de esa tabla. Si alguien la "corrige" de memoria y la invierte, el
// efecto no es un error visible: el sistema empezaría a bloquear notas de DÉBITO —que el proveedor
// sí cobra— y a dejar pasar las de CRÉDITO como cuentas por pagar, que es justo el defecto que
// esto vino a arreglar (90 vivas por ₡64.979.819,54 al 15-dic-2026).
//
// La tabla sale del ANEXO 1 de Hacienda (DGT-R-48-2016), textual: «Factura electrónica 01 · Nota
// de débito electrónica 02 · Nota de crédito electrónica 03».
func TestTipoDeClaveDistingueLosTresQueNoSonFactura(t *testing.T) {
	// Una clave real de factura del expediente, para que las posiciones estén comprobadas contra
	// un comprobante que existió: 506·140926·003101635087·002·00001·[01]·0000215398·1·01008166
	const facturaReal = "50614092600310163508700200001010000215398101008166"

	// Las demás se arman cambiando SOLO el código, para que la única variable sea esa.
	con := func(cod string) string { return facturaReal[:29] + cod + facturaReal[31:] }

	casos := []struct {
		nombre string
		clave  string
		quiero string
	}{
		{"factura electrónica (01) es una cuenta por pagar normal", con("01"), ""},
		{"nota de DÉBITO (02): se tipifica, pero el proveedor SÍ la cobra", con("02"), TipoNotaDebito},
		{"nota de CRÉDITO (03) resta: se marca", con("03"), TipoNotaCredito},
		{"tiquete (04): compra de mostrador, se tipifica y nace bloqueado", con("04"), TipoTiquete},
		{"factura de compra (08)", con("08"), ""},
		{"factura de exportación (09)", con("09"), ""},
		{"la clave real del expediente, sin tocar", facturaReal, ""},
		{"con espacios alrededor igual se lee", "  " + con("03") + "  ", TipoNotaCredito},
		{"clave corta no decide nada", "506140926", ""},
		{"clave vacía no decide nada", "", ""},
		{"clave con letras no decide nada", "5061409260031016350870020000101000021539810100816X", ""},
		{"referencia interna (INT-...) no decide nada", "INT-a1b2c3d4e5", ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := tipoDeClave(c.clave); got != c.quiero {
				t.Errorf("tipoDeClave(%q) = %q, quería %q", c.clave, got, c.quiero)
			}
		})
	}
}

// Una nota de crédito nace bloqueada para pago. Es la defensa que impide que le paguemos al
// proveedor un dinero que él nos estaba rebajando: las consultas que arman el archivo del banco
// filtran por `NOT bloqueado_para_pago` y NO por tipo.
func TestNotaDeCreditoNaceBloqueadaParaPago(t *testing.T) {
	in := DocumentoInput{Tipo: TipoNotaCredito, Clave: "50614092600310163508700200001030000215398101008166"}
	aplicarReglasDeTipo(&in, TipoNotaCredito)
	if !in.BloqueadoParaPago {
		t.Fatal("la nota de crédito NO quedó bloqueada: podría salir en el archivo de pago del banco")
	}
	if in.BloqueoMotivo == "" {
		t.Error("quedó bloqueada sin motivo: quien la vea en la bandeja no sabe por qué")
	}

	// Y la factura corriente NO se bloquea, que es lo que haría inútil todo lo demás.
	normal := DocumentoInput{Tipo: TipoCxP}
	aplicarReglasDeTipo(&normal, TipoCxP)
	if normal.BloqueadoParaPago {
		t.Error("se bloqueó una factura normal: nadie podría pagar nada")
	}
}

// ── El tiquete y la nota de débito (16-dic-2026) ──────────────────────────────────────────────

func TestElTiqueteYLaNotaDeDebitoSeLeenDeLaClave(t *testing.T) {
	// Los tres códigos que el sistema distingue, y el 01 que debe seguir sin marcarse. El orden de
	// Hacienda es contraintuitivo (débito 02, crédito 03) y ya costó una medición invertida, así
	// que cada uno va escrito aparte y no derivado del anterior.
	const facturaReal = "50614092600310163508700200001010000215398101008166"
	con := func(cod string) string { return facturaReal[:29] + cod + facturaReal[31:] }
	casos := []struct {
		cod, quiero, porque string
	}{
		{"01", "", "la factura normal no se marca: es el caso corriente"},
		{"02", TipoNotaDebito, "nota de débito: se tipifica, pero SÍ se paga"},
		{"03", TipoNotaCredito, "nota de crédito: no se paga nunca"},
		{"04", TipoTiquete, "tiquete: compra de mostrador, nace bloqueado"},
		{"05", "", "un código que no existe no cambia el tipo de nada"},
	}
	for _, c := range casos {
		if got := tipoDeClave(con(c.cod)); got != c.quiero {
			t.Errorf("código %s dio %q, quería %q — %s", c.cod, got, c.quiero, c.porque)
		}
	}
}

func TestElTiqueteNaceBloqueadoYLaNotaDeDebitoNo(t *testing.T) {
	// La diferencia ENTRE LOS DOS es el punto: los dos se tipifican, pero solo uno se frena.
	//
	// El tiquete es compra de mostrador, casi siempre ya pagada por otra puerta: 31 vivos por
	// ₡964.610,45 y ninguno pagado por el sistema en 336 días.
	//
	// La nota de débito es el proveedor cobrando MÁS sobre una factura ya emitida. Bloquearla
	// sería dejar de pagarle lo que se le debe, así que tiene que salir suelta.
	in := DocumentoInput{}
	aplicarReglasDeTipo(&in, TipoTiquete)
	if !in.BloqueadoParaPago {
		t.Error("el tiquete NO quedó bloqueado: podría salir al banco un gasto ya pagado")
	}
	if !strings.Contains(in.BloqueoMotivo, "mostrador") {
		t.Errorf("el motivo no dice qué es: %q", in.BloqueoMotivo)
	}

	nd := DocumentoInput{}
	aplicarReglasDeTipo(&nd, TipoNotaDebito)
	if nd.BloqueadoParaPago {
		t.Errorf("la nota de débito quedó bloqueada (%q): se le dejaría de pagar al proveedor "+
			"lo que sí cobra", nd.BloqueoMotivo)
	}
}

func TestUnMotivoDeBloqueoQueYaExisteNoSePisa(t *testing.T) {
	// Un tiquete que ya venía bloqueado por otra razón conserva SU motivo: el que explica por qué
	// se frenó primero es el que sirve para desbloquearlo.
	in := DocumentoInput{BloqueadoParaPago: true, BloqueoMotivo: "en disputa con el proveedor"}
	aplicarReglasDeTipo(&in, TipoTiquete)
	if in.BloqueoMotivo != "en disputa con el proveedor" {
		t.Errorf("pisó el motivo original: %q", in.BloqueoMotivo)
	}
}
