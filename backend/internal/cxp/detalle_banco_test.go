package cxp

// EL DETALLE QUE EL PROVEEDOR LEE EN SU ESTADO DE CUENTA (8-dic-2026).
//
// Lo que estos casos protegen, por orden de qué tan caro es perderlo:
//
//  1. QUE LA HUELLA SOBREVIVA SIEMPRE. Es la llave del emparejamiento automático Bancos↔CxP sobre
//     ~4.500 facturas. Si se cae, nadie se entera hasta que la conciliación deja de calzar.
//  2. QUE NUNCA SE PASE DEL PRESUPUESTO. Un campo más largo de lo que el banco acepta no es un
//     detalle feo: es un archivo de pago rebotado, o truncado en silencio.
//  3. QUE EL PROVEEDOR VEA SU FACTURA, que es el pedido que originó todo esto.
//  4. QUE EL «+N» NO MIENTA. Un pago de 8 facturas que se lee como el pago de 2 es peor que el
//     «REM 024801» de antes: antes no decía nada, ahora diría algo falso.

import (
	"strconv"
	"strings"
	"testing"
)

const huellaRem = "CXPR4B929A5AEC54" // 16, como las de la base real

// consecutivosDe arma n consecutivos de Hacienda que terminan en 1, 2, 3…
func consecutivosDe(n int) []string {
	out := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, "001000010100000"+strconv.Itoa(100000 + i)[1:])
	}
	return out
}

// ── EL PEDIDO ───────────────────────────────────────────────────────────────────────────────

// UNA FACTURA: el proveedor ve su código primero y la huella al final.
func TestElDetalleDeUnaFacturaNombraLaFactura(t *testing.T) {
	got := DetalleParaElBanco("", []string{"00100001010000000487"}, "", "CXP-54A4281AE49A")
	if got != "FC000487 CXP54A4281AE49A" {
		t.Fatalf("detalle = %q", got)
	}
}

// VARIAS FACTURAS: es el caso de la queja. Antes decía «REM 024801» y nada más.
func TestElDetalleDeUnPagoAgrupadoNombraLasFacturas(t *testing.T) {
	got := DetalleParaElBanco("", consecutivosDe(2), "REM 024801", huellaRem)
	if !strings.HasPrefix(got, "FC000001 FC000002") {
		t.Errorf("detalle = %q: el proveedor no ve sus facturas", got)
	}
	if strings.Contains(got, "REM") {
		t.Errorf("detalle = %q: el número de remesa es NUESTRO, no le dice nada al proveedor", got)
	}
	if !strings.HasSuffix(got, huellaRem) {
		t.Errorf("detalle = %q: sin la huella al final el pago no se concilia solo", got)
	}
}

// ── LOS DOS LÍMITES ─────────────────────────────────────────────────────────────────────────

// NUNCA SE PASA DEL PRESUPUESTO, con cualquier cantidad de facturas.
//
// Se recorre de 1 a 30 porque el peor caso REAL es de 8, y el peor caso real de hoy no es el
// techo de mañana: un corte mensual de un proveedor con entregas semanales llega a 20 sin
// esfuerzo.
func TestElDetalleNuncaPasaDelPresupuesto(t *testing.T) {
	for n := 1; n <= 30; n++ {
		for _, cod := range []string{"", "A9"} {
			got := DetalleParaElBanco(cod, consecutivosDe(n), "REM 024801", huellaRem)
			if len(got) > MaxDetalleBanco {
				t.Errorf("con %d factura(s) y código %q: %q mide %d, el tope es %d",
					n, cod, got, len(got), MaxDetalleBanco)
			}
		}
	}
}

// Y LA HUELLA ENTRA SIEMPRE, por muchas facturas que haya.
func TestLaHuellaSobreviveACualquierCantidadDeFacturas(t *testing.T) {
	for n := 1; n <= 30; n++ {
		got := DetalleParaElBanco("A9", consecutivosDe(n), "REM 024801", huellaRem)
		if !strings.HasSuffix(got, huellaRem) {
			t.Fatalf("con %d facturas la huella se perdió: %q", n, got)
		}
		// Y tiene que poder volver a leerse: de eso depende la conciliación, no de que esté.
		//
		// Se compara contra `ParaElBanco(h)` y no contra `h` a secas porque `extraerHuella`
		// devuelve la forma CANÓNICA que guarda la base («CXPR-4B929A5AEC54»), mientras que lo que
		// viaja sale sin guion —el banco lo borra igual—. Las dos son la misma huella.
		if h, ok := extraerHuella(got); !ok || ParaElBanco(h) != huellaRem {
			t.Fatalf("con %d facturas la huella no se puede releer de %q: (%q, %v)", n, got, h, ok)
		}
	}
}

// ── EL «+N» NO MIENTE ───────────────────────────────────────────────────────────────────────

// Lo que no se muestra se DECLARA, y la suma cierra: mostradas + N = las que cubre el débito.
func TestElDetalleDeclaraLasFacturasQueNoMuestra(t *testing.T) {
	for _, n := range []int{2, 3, 8, 20} {
		got := DetalleParaElBanco("", consecutivosDe(n), "REM 024801", huellaRem)
		mostradas := strings.Count(got, "FC")
		sobran := 0
		if i := strings.Index(got, "+"); i >= 0 {
			resto := got[i+1:]
			if j := strings.IndexByte(resto, ' '); j >= 0 {
				resto = resto[:j]
			}
			sobran, _ = strconv.Atoi(resto)
		}
		if mostradas+sobran != n {
			t.Errorf("con %d facturas el detalle %q declara %d mostradas + %d = %d",
				n, got, mostradas, sobran, mostradas+sobran)
		}
	}
}

// EL PEOR CASO QUE EXISTE EN LA BASE, con sus datos de verdad: la remesa de FRANCELA FALLAS
// VARGAS, 8 facturas en un solo débito (medida el 8-dic-2026, lote 37).
//
// Va con los consecutivos y la huella REALES y no con datos inventados porque es el caso que
// originó el pedido: es la línea que el proveedor iba a recibir diciendo solo «REM 024801».
func TestElPeorCasoRealSonOchoFacturas(t *testing.T) {
	reales := []string{
		"00100001010000000671", "00100001010000000672", "00100001010000000675",
		"00100001010000000677", "00100001010000000678", "00100001010000000679",
		"00100001010000000680", "00100001030000000022",
	}
	got := DetalleParaElBanco("", reales, "REM 024801", "CXPR-FC460B0EBC5C")
	t.Logf("8 facturas de FRANCELA FALLAS VARGAS → %q (%d caracteres)", got, len(got))

	if got != "FC000671 FC000672 +6 CXPRFC460B0EBC5C" {
		t.Fatalf("detalle = %q", got)
	}
	if len(got) > MaxDetalleBanco {
		t.Fatalf("mide %d, el tope es %d", len(got), MaxDetalleBanco)
	}
}

// ── EL ORDEN EN QUE SE CEDE LUGAR ───────────────────────────────────────────────────────────

// PRIMERO SE CEDE EL CÓDIGO INTERNO, NO LA FACTURA. «A9» es nomenclatura nuestra —lo que el
// proveedor justamente no entiende—; el FC es el motivo del cambio.
func TestCuandoNoCabenLosDosSeCedeElCodigoInterno(t *testing.T) {
	// Una huella larga deja lugar para una sola cosa más.
	larga := strings.Repeat("X", MaxDetalleBanco-10)
	got := DetalleParaElBanco("A9", []string{"00100001010000000487"}, "", larga)
	if strings.HasPrefix(got, "A9") {
		t.Errorf("detalle = %q: se quedó el código interno y se fue la factura", got)
	}
	if !strings.Contains(got, "FC000487") {
		t.Errorf("detalle = %q: se perdió el código de la factura", got)
	}
}

// Y SI NO CABE NI UNA FACTURA, manda la huella: lo único que no se puede perder.
func TestSinLugarParaNadaSobreviveLaHuella(t *testing.T) {
	casi := strings.Repeat("X", MaxDetalleBanco)
	got := DetalleParaElBanco("A9", []string{"00100001010000000487"}, "", casi)
	if got != casi {
		t.Errorf("detalle = %q; se esperaba solo la huella", got)
	}
}

// ── LOS CASOS SIN CÓDIGO ────────────────────────────────────────────────────────────────────

// SIN CONSECUTIVO NO HAY FC, y entonces queda lo de antes. Pasa con las facturas internas, que no
// tienen comprobante electrónico (en la Bandeja se ven con el código en «—»).
func TestSinConsecutivoQuedaLaReferenciaDeAntes(t *testing.T) {
	got := DetalleParaElBanco("A9", []string{"", "  "}, "REM 004307", "CXPR-7K2M9P4XQ1BT")
	if got != "A9 REM 004307 CXPR7K2M9P4XQ1BT" {
		t.Fatalf("detalle = %q", got)
	}
}

// Dos facturas que terminan en los mismos 6 dígitos ocupan UN código, no dos: el campo lista
// códigos, y repetirlo gasta lugar para decir lo mismo.
func TestLosCodigosRepetidosNoOcupanDosVeces(t *testing.T) {
	got := DetalleParaElBanco("", []string{"00100001010000000487", "00300007010000000487"}, "", huellaRem)
	if got != "FC000487 "+huellaRem {
		t.Fatalf("detalle = %q", got)
	}
}

// ── LOS DOS PAPELES DEL MISMO PAGO ──────────────────────────────────────────────────────────

// EL ORDEN NO DEPENDE DE QUIÉN LLAMA. La macro trae los consecutivos de un `array_agg(DISTINCT …)`
// —ascendente— y el aviso al proveedor los trae ordenados por vencimiento. Cuando no caben todos,
// los que se muestran son los PRIMEROS: si cada uno ordenara a su manera, los dos papeles del mismo
// débito nombrarían facturas distintas y el proveedor no cruzaría nada.
func TestElOrdenDeLosCodigosNoDependeDeComoLleguen(t *testing.T) {
	porVencimiento := []string{
		"00100001010000000680", "00100001030000000022", "00100001010000000671",
		"00100001010000000679", "00100001010000000672",
	}
	porConsecutivo := []string{
		"00100001010000000671", "00100001010000000672", "00100001010000000679",
		"00100001010000000680", "00100001030000000022",
	}
	a := DetalleParaElBanco("", porVencimiento, "REM 024801", huellaRem)
	b := DetalleParaElBanco("", porConsecutivo, "REM 024801", huellaRem)
	if a != b {
		t.Fatalf("el mismo pago se lee %q por un lado y %q por el otro", a, b)
	}
	if a != "FC000671 FC000672 +3 "+huellaRem {
		t.Errorf("detalle = %q", a)
	}
}

// EL AVISO ES EL MISMO RENGLÓN SIN LA HUELLA, que muestra en su propio campo. Se recorta del
// resultado y no se arma aparte: sin la huella entran el doble de códigos y el «+N» sería otro.
func TestElAvisoEsElRenglonDelBancoSinLaHuella(t *testing.T) {
	cons := consecutivosDe(8)
	banco := DetalleParaElBanco("", cons, "REM 024801", huellaRem)
	aviso := DetalleSinHuella("", cons, "REM 024801", huellaRem)

	if aviso+" "+huellaRem != banco {
		t.Errorf("el aviso dice %q y el banco dice %q", aviso, banco)
	}
	if strings.Contains(aviso, huellaRem) {
		t.Errorf("el aviso %q repite la huella, que ya muestra en su propio campo", aviso)
	}
	// Y nombra las MISMAS facturas: no se aprovecha el lugar que deja la huella para listar más.
	if aviso != "FC000001 FC000002 +6" {
		t.Errorf("aviso = %q", aviso)
	}
}

// ── LO QUE SE LEE AL REVÉS ──────────────────────────────────────────────────────────────────

// EL FORMATO COMPACTO SE SIGUE BUSCANDO. Quien copia «FC000671» del estado de cuenta y lo pega en
// la Bandeja tiene que encontrar su factura, igual que con el «FC 000671» de antes.
func TestElCodigoCompactoSeSigueBuscandoEnLaBandeja(t *testing.T) {
	for _, q := range []string{"FC000671", "FC 000671", "fc000671", "  FC000671  "} {
		if got := clavePagoFC(q); got != "000671" {
			t.Errorf("clavePagoFC(%q) = %q; se esperaba 000671", q, got)
		}
	}
}
