package cxp

// Remesa de pago: UN pago que cubre varias facturas del mismo proveedor dentro de un lote.
//
// El criterio se elige al cortar y queda en el lote (`modo_pago`), no se infiere: un corte por
// proveedor donde cada proveedor trajo una sola factura no produce agrupación visible y aun así se
// armó con ese criterio. La macro y el reporte tienen que saberlo para no cambiar de forma.

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gpvdp/erp/internal/shared"
)

var (
	// ErrModoPagoInvalido: el modo que llegó no es ninguno de los dos conocidos. No se trata como
	// «el de siempre» a propósito: el modo decide cuánta plata sale en cada transferencia.
	ErrModoPagoInvalido = errors.New("cxp: el modo de pago tiene que ser «FACTURA» o «PROVEEDOR»")
	// ErrRemesaNoEncontrada: no existe esa remesa en esta empresa.
	ErrRemesaNoEncontrada = errors.New("cxp: no se encontró la remesa")
	// ErrLoteNoEncontrado: no existe ese lote en esta empresa.
	ErrLoteNoEncontrado = errors.New("cxp: no se encontró el lote")
)

// Modos de pago de un lote.
const (
	// ModoFactura: una transferencia por factura, cada una con su propio código. El de siempre.
	ModoFactura = "FACTURA"
	// ModoProveedor: una transferencia por proveedor, que cubre todas sus facturas del lote.
	ModoProveedor = "PROVEEDOR"
)

// ModoPagoValido acota lo que puede llegar del cliente. Un modo desconocido NO se acepta como
// «el de siempre»: el modo decide cuánta plata sale en cada transferencia, así que un valor que no
// se entiende es un error, no un default.
func ModoPagoValido(m string) bool {
	return m == ModoFactura || m == ModoProveedor
}

// Remesa es un pago agrupado: lo que sale del banco en UNA transferencia.
type Remesa struct {
	ID     string `json:"id"`
	LoteID string `json:"lote_id"`
	// LoteNumero es la primera mitad de la referencia legible («REM 0029-01»). Viaja con la remesa
	// y no se pide aparte: sin él, el reporte de la conciliación mostraba «REM 0000-01» y nadie
	// podía cruzarlo contra el estado de cuenta, que trae el número de verdad.
	LoteNumero  int64  `json:"lote_numero"`
	ProveedorID string `json:"proveedor_id"`
	Proveedor   string `json:"proveedor"`
	// Numero es el consecutivo DENTRO del lote: la mitad legible de la referencia.
	Numero int `json:"numero"`
	// Huella es el código interno («CXPR-…»), lo que vuelve del banco y permite conciliar.
	Huella string `json:"huella"`
	// MontoCRC es lo que se mandó pagar: la suma de los netos al momento del corte. Se guarda y no
	// se recalcula, porque las facturas que cubre pueden cambiar de estado después.
	MontoCRC string `json:"monto_crc"`
	// Facturas es cuántas cubre (para la pantalla y el aviso de pago).
	Facturas int `json:"facturas"`
}

// ReferenciaRemesa arma la mitad legible de la descripción que viaja al banco: «REM 004307».
//
// Lleva el número del LOTE y el de la remesa dentro de él, no el id: es lo que una persona puede
// leer en el estado de cuenta y buscar en el sistema sin tenerlo delante. El código interno
// («CXPR-…») viaja aparte, al final, por la misma razón que en el pago por factura: si el banco
// truncara, se pierde el automatismo pero no el sentido del pago.
//
// SIN GUION ENTRE LOTE Y REMESA (19-oct-2026). Se emitía «REM 0043-07» y el banco lo devolvía como
// «REM 004307»: el guion no sobrevive al canal (ver ParaElBanco, con las dos mediciones). Mientras
// se emitió igual, el sistema mostraba una cadena y el estado de cuenta otra, así que copiar la
// referencia del banco y pegarla en el buscador no encontraba nada.
//
// Los anchos fijos —4 y 2— son los que dejan leer «004307» como lote 43, remesa 7 sin separador.
func ReferenciaRemesa(numeroLote int64, numeroRemesa int) string {
	return fmt.Sprintf("REM %04d%02d", numeroLote, numeroRemesa)
}

// referenciaRemesaSQL es la MISMA referencia, armada en SQL para los listados que la muestran sin
// pasar por Go. Espera un alias de lote («lrem») y uno de remesa («rcxp»).
//
// Está pegada a ReferenciaRemesa a propósito: son dos escrituras del mismo formato y tienen que
// coincidir carácter por carácter, porque lo que emite la macro sale de la función y lo que la
// pantalla muestra sale de acá. Si se separaran, la Bandeja mostraría «REM 35-1» y el estado de
// cuenta «REM 0035-01», y volveríamos al problema que esto vino a arreglar. Hay una prueba que
// compara las dos salidas número por número (ver remesa_en_la_bandeja_test.go).
//
// `lpad` con `greatest` y no `to_char(n, 'FM0000')`: el formato de to_char tiene ancho FIJO y
// devuelve «####» cuando el número no cabe, mientras que el %04d de Go crece. Con to_char, el lote
// 10000 habría mostrado «REM ####-01» en la pantalla —y ninguna búsqueda por referencia habría
// calzado— sin que nada fallara. El greatest es lo que evita la otra cara de lpad, que TRUNCA por
// la izquierda cuando el texto ya es más largo que el ancho pedido.
const referenciaRemesaSQL = `('REM ' ||
	lpad(lrem.numero::text, greatest(4, length(lrem.numero::text)), '0') ||
	lpad(rcxp.numero::text, greatest(2, length(rcxp.numero::text)), '0'))`

// LineaDeAviso es una factura dentro del aviso de pago que se le manda al proveedor.
type LineaDeAviso struct {
	// DocumentoID NO se le muestra al proveedor: va para que la pantalla del corte pueda sacar
	// esta factura del borrador o excluirla (7-dic-2026). Sin él, la única vista donde se ven las
	// facturas del corte no podía operar sobre ninguna, y por eso el verbo de excluir —que existe
	// desde la mig 0123— no tenía botón en ningún lado.
	//
	// Los papeles que salen de acá (el correo al proveedor, el .xlsx) eligen sus columnas una por
	// una, así que agregar el campo no lo publica.
	DocumentoID string `json:"documento_id"`
	Consecutivo string `json:"consecutivo"`
	// Gasto es la ruta del catálogo («Servicios · Mantenimiento»), para que el proveedor y el
	// área reconozcan contra qué se aplicó el pago.
	Gasto            string `json:"gasto"`
	FechaEmision     string `json:"fecha_emision"`
	FechaVencimiento string `json:"fecha_vencimiento"`
	// Moneda de la factura: CRC o USD.
	//
	// ── LOS TRES CAMPOS DE ABAJO VAN EN ESTA MONEDA, NO EN COLONES (16-dic-2026) ─────────────
	//
	// Se llaman `…CRC` por herencia —toda la cartera era en colones cuando se escribieron— pero
	// salen de `d.total` y de `netoAPagarSQL`, que es «lo que de verdad se le transfiere al
	// proveedor, EN LA MONEDA DE LA FACTURA». La macro ya lo entendía así: baja un archivo por
	// moneda y manda los dólares en dólares.
	//
	// Lo que no lo entendía era el papel. «Lo que se va a pagar» pintaba las tres cifras con ₡
	// fijo, así que una factura de USD 1.130,00 se leía «₡1 130,00» —quinientas veces menos— y el
	// cronograma de la misma pantalla, que sí mira la moneda, pedía a renglón seguido el tipo de
	// cambio «porque este corte tiene pagos en dólares». Esa contradicción adentro de un papel
	// que la gerencia firma es el defecto; sin este campo, la pantalla no tenía con qué rotular.
	//
	// Es el mismo arreglo que el Director Financiero pidió el 16-oct-2026 para la barra del corte
	// y el encabezado del lote; a esta pantalla no había llegado.
	Moneda   string `json:"moneda"`
	TotalCRC string `json:"total_crc"`
	// AnticiposCRC es lo que se descontó por anticipos ya pagados; NetoCRC es lo que se transfiere.
	AnticiposCRC string `json:"anticipos_crc"`
	NetoCRC      string `json:"neto_crc"`
}

// AvisoDePago es el detalle de UNA transferencia: qué facturas cubre y por cuánto.
//
// Es el documento que las entidades grandes llaman «remittance advice» y que resuelve el problema
// real del pago agrupado: el banco lleva una referencia corta, y el detalle —que no cabe ahí— viaja
// por este lado. Sirve para dos cosas distintas: mandárselo al proveedor para que sepa qué le
// pagaron, y conservarlo como respaldo de qué cubrió esa transferencia.
type AvisoDePago struct {
	// Referencia es lo que aparece en el banco, sin la huella (que va en el campo de al lado):
	// «FC000487» si se pagó suelta, «FC000671 FC000672 +6» si la transferencia cubre varias, y
	// «REM 0043-07» solo cuando ninguna de esas facturas tiene consecutivo.
	Referencia string `json:"referencia"`
	// Huella es el código interno del pago, el que permite buscarlo en el estado de cuenta.
	Huella      string `json:"huella"`
	LoteNumero  int64  `json:"lote_numero"`
	FechaCorte  string `json:"fecha_corte"`
	Proveedor   string `json:"proveedor"`
	ProveedorID string `json:"proveedor_id"`
	// IBAN es la cuenta a la que se transfirió, para que el proveedor pueda verificarlo.
	IBAN   string         `json:"iban"`
	Lineas []LineaDeAviso `json:"lineas"`
	// Moneda de la transferencia, tomada de las facturas que cubre. Una transferencia no sale
	// mitad en colones y mitad en dólares, así que es la de sus líneas. Ver `LineaDeAviso.Moneda`.
	Moneda string `json:"moneda"`
	// TotalCRC es lo que salió del banco en esa transferencia, EN `Moneda`. Se compara contra la
	// suma de los netos de las líneas: si no cuadra, el aviso estaría mintiendo y eso se detecta
	// al armarlo.
	TotalCRC string `json:"total_crc"`
}

// TotalDelCorte es lo que un corte paga en UNA moneda.
//
// El corte se totaliza por moneda y no en un solo número porque sumar colones con dólares no da
// nada: ni el banco los debita juntos —la macro baja un archivo por moneda— ni hay en el corte un
// tipo de cambio con el que convertirlos. El del cronograma lo escribe tesorería para OTRA cosa
// (comunicar el flujo), se guarda aparte y puede no ser el de la factura.
type TotalDelCorte struct {
	Moneda string `json:"moneda"`
	Total  string `json:"total"`
}

// TotalesLegibles arma «₡84 500,00 + USD 120,00» para un papel o un correo.
//
// Con una sola moneda —que es el caso de hoy en las tres empresas— se lee exactamente igual que
// antes. Con dos, el «+» dice que son dos salidas distintas y no una suma: el banco las debita
// con dos archivos, y escribirlas como un número solo es lo que esto viene a evitar.
func TotalesLegibles(totales []TotalDelCorte) string {
	if len(totales) == 0 {
		return shared.MontoConMoneda("0", "CRC")
	}
	partes := make([]string, 0, len(totales))
	for _, t := range totales {
		partes = append(partes, shared.MontoConMoneda(t.Total, t.Moneda))
	}
	return strings.Join(partes, " + ")
}

// ReporteLote es «lo que se va a pagar» de un corte: una entrada por TRANSFERENCIA, con el detalle
// de las facturas que cubre.
//
// Está armado como una lista de avisos y no como una tabla plana a propósito: así la pantalla, el
// archivo descargable y el correo al proveedor leen la misma estructura, y el total del reporte no
// puede diferir del de la macro porque sale de las mismas filas.
type ReporteLote struct {
	LoteID     string `json:"lote_id"`
	LoteNumero int64  `json:"lote_numero"`
	FechaCorte string `json:"fecha_corte"`
	ModoPago   string `json:"modo_pago"`
	// Pagos: uno por transferencia. En el modo por factura hay tantos como facturas.
	Pagos []AvisoDePago `json:"pagos"`
	// Facturas es el total de facturas cubiertas; Transferencias, cuántas salen al banco. La
	// diferencia entre los dos números ES el ahorro del modo agrupado, y por eso se muestran juntos.
	Facturas       int `json:"facturas"`
	Transferencias int `json:"transferencias"`
	// Totales: uno por moneda, colones primero. Reemplaza al `total_crc` de antes, que sumaba
	// colones con dólares y rotulaba el resultado ₡ — ver `LineaDeAviso.Moneda`.
	Totales []TotalDelCorte `json:"totales"`
	// SinIBAN son las transferencias cuyo proveedor no tiene cuenta registrada: el banco las
	// rechaza. Se cuentan aparte porque es lo único del reporte que hay que arreglar ANTES de subir
	// el archivo, no después.
	SinIBAN int `json:"sin_iban"`
}
