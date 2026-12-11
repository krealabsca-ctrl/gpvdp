package cxp

import (
	"encoding/csv"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gpvdp/erp/internal/httpx"
	"github.com/gpvdp/erp/internal/shared"
)

// ArchivoPago GET /v1/cxp/pagos/archivo?fecha=YYYY-MM-DD — CSV formato SINPE de los PROGRAMADOS.
func (h *Handler) ArchivoPago(c *gin.Context) {
	empresaID, _, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	rows, err := h.svc.ArchivoPago(c.Request.Context(), empresaID, c.Query("fecha"))
	if err != nil {
		h.responderError(c, err, "archivo-pago")
		return
	}
	escribirCSVPago(c, rows)
}

// escribirCSVPago serializa las líneas del archivo de pago (formato SINPE) al response.
//
// El nombre pasa por `shared.TextoParaBanco`: sin eso, un nombre con coma obliga al escritor de CSV
// a entrecomillar el campo (y hay bancos que no esperan comillas), y una tilde o una eñe pueden
// rebotar en la plataforma. Ver el comentario de esa función.
func escribirCSVPago(c *gin.Context, rows []PagoRow) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="pagos-cxp.csv"`)
	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{"Cedula", "Nombre", "IBAN", "Moneda", "MontoNeto", "Descripcion", "Consecutivo"})
	for _, r := range rows {
		_ = w.Write([]string{r.Cedula, shared.TextoParaBanco(r.Nombre), r.IBAN, r.Moneda,
			r.MontoNeto, r.Descripcion, r.Consecutivo})
	}
	w.Flush()
}

// escribirMacroTxt genera la macro de pago en el formato del banco (TXT, sin encabezado,
// separado por comas): IBAN, Nombre, Cédula, Monto, Descripción, Descripción, Descripción.
// La descripción se repite 3 veces según lo exige la macro.
// El nombre del archivo lleva la MONEDA (y el lote, cuando se conoce): los dos archivos de un lote
// mixto caen en la misma carpeta de descargas, y «macro-pagos.txt» dos veces es una trampa — se
// sube el de colones creyendo que es el de dólares y nadie lo nota hasta que el banco rebota.
// loteNumero 0 = el archivo no sale de un corte (pago suelto): conserva el nombre de siempre.
func escribirMacroTxt(c *gin.Context, rows []PagoRow, loteNumero int64) {
	nombre := "macro-pagos.txt"
	if len(rows) > 0 {
		m := strings.ToUpper(strings.TrimSpace(rows[0].Moneda))
		if m == "" {
			m = "CRC"
		}
		// Con número de lote el nombre lo arma `NombreMacro` («macro-lote-0043-CRC.txt»). Es la
		// misma razón que la moneda, un escalón más arriba: dos cortes del mismo día bajaban con
		// el mismo nombre, el navegador los dejaba como «(1)» y «(2)», y cuál era cuál se volvía
		// una adivinanza frente a una carga que mueve plata.
		if loteNumero > 0 {
			nombre = NombreMacro(loteNumero, m)
		} else {
			nombre = "macro-pagos-" + m + ".txt"
		}
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+nombre+`"`)
	var b strings.Builder
	for _, r := range rows {
		desc := descripcionDePago(r)
		// El nombre se limpia con la regla del banco: sin tildes, sin eñes y sin caracteres
		// especiales. Antes solo se cambiaban las comas, así que «PETRÓLEOS DELTA S.A.» viajaba con
		// la tilde y «X; S.A.» partía la línea en dos campos.
		campos := []string{r.IBAN, shared.TextoParaBanco(r.Nombre), r.Cedula, r.MontoNeto, desc, desc, desc}
		b.WriteString(strings.Join(campos, ","))
		b.WriteString("\r\n")
	}
	_, _ = c.Writer.WriteString(b.String())
}

// clavePagoFC lee al revés lo que escribió la macro: de «FC000487» —o del «FC 000487» que emitía
// hasta el 7-dic y que sigue impreso en los estados de cuenta viejos—, que es lo que la persona
// copia, saca los «000487» con los que se puede volver a la factura.
// Devuelve "" cuando la búsqueda no tiene esa forma.
//
// Solo con el prefijo FC a propósito. Unos dígitos sueltos ya los encuentra el ILIKE sobre el
// consecutivo; lo que no encontraba NADA era justo el texto completo, porque «FC » no vive en
// ningún campo de la factura: lo agrega la macro al salir. Quien tenía el estado de cuenta delante
// copiaba lo que veía y la Bandeja le respondía igual que si la factura no existiera.
func clavePagoFC(q string) string {
	t := strings.ToUpper(strings.TrimSpace(q))
	if !strings.HasPrefix(t, "FC") {
		return ""
	}
	n := soloDigitos(t[2:])
	// Lo que queda entre «FC» y los dígitos tiene que ser separación, no otro texto: así «FACTURA
	// 12» no se lee como un código de pago.
	if n == "" || len(n) > 6 || strings.Trim(soloLetras(t[2:]), " ") != "" {
		return ""
	}
	for len(n) < 6 {
		n = "0" + n
	}
	return n
}

// soloLetras deja las letras de un texto; sirve para comprobar que no hay nada más que el código.
func soloLetras(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// descripcionDePago arma lo que viaja al banco para UNA transferencia, sea de una factura o de una
// remesa. Las dos formas terminan igual —códigos de factura adelante y huella al final— porque la
// conciliación lee la huella y no le importa qué hay delante:
//
//	A8 FC000487 CXP54A4281AE49A           (una factura, rubro con nomenclatura)
//	FC000487 CXP54A4281AE49A              (la misma, si su gasto todavía no tiene código)
//	A9 FC000671 FC000672 +6 CXPR7K2M9P4X  (varias facturas de un proveedor, mismo rubro)
//	A9 REM 0043-07 CXPR7K2M9P4XQ1BT       (varias, ninguna con consecutivo: facturas internas)
//
// EL CAMBIO DEL 8-DIC fue la tercera línea: antes decía «REM 0043-07» y el proveedor no tenía cómo
// saber qué facturas suyas se estaban pagando. El porqué, la medición que descartó quitar la
// huella y el presupuesto de caracteres están en `detalle_banco.go`.
//
// `Consecutivos` lo llena el pago agrupado (una remesa cubre varias facturas). En el pago por
// factura viene vacío y se usa el consecutivo de la fila, que es el único que hay.
func descripcionDePago(r PagoRow) string {
	cons := r.Consecutivos
	if len(cons) == 0 {
		cons = []string{r.Consecutivo}
	}
	return DetalleParaElBanco(r.CodigoPago, cons, r.Referencia, r.Descripcion)
}

func soloDigitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type conciliarMatchRequest struct {
	Descripcion string `json:"descripcion" validate:"required"`
	Monto       string `json:"monto"` // opcional (la huella es la llave; monto/fecha reservados para validación extra)
	Fecha       string `json:"fecha"`
}

// ConciliarMatch POST /v1/cxp/conciliacion/match — empareja un movimiento bancario con un pago CxP por huella.
func (h *Handler) ConciliarMatch(c *gin.Context) {
	empresaID, usuarioID, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	var req conciliarMatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "cuerpo inválido")
		return
	}
	if err := httpx.Validate.Struct(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, err.Error())
		return
	}
	doc, conciliado, err := h.svc.Conciliar(c.Request.Context(), empresaID, req.Descripcion, usuarioID)
	if err != nil {
		h.responderError(c, err, "conciliar-match")
		return
	}
	if !conciliado {
		c.JSON(http.StatusOK, gin.H{"conciliado": false})
		return
	}
	c.JSON(http.StatusOK, gin.H{"conciliado": true, "documento": doc})
}
