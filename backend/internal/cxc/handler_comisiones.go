package cxc

import (
	"encoding/csv"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// EL CUADRO DE COMISIONES, Y SU ARCHIVO
//
// Pedido por la Jefatura el 28-dic-2026: «el cuadro de comisiones de cuánto le corresponde
// pagar a cada vendedor y gestor de cobros, y que también tenga el exportable».
//
// ── POR QUÉ POR RANGO DE FECHAS Y NO POR MES ────────────────────────────────────────────────
// «En toda otra empresa se hace una vez al mes, pero en la coope se paga los 8 y 22». El mes
// no sirve como unidad: en Coopeprofa hay dos pagos de comisión por mes. Por eso todo va por
// rango —desde/hasta— y el mes queda como atajo, no como estructura.
//
// ── POR QUÉ PUNTO Y COMA Y BOM ──────────────────────────────────────────────────────────────
// Igual que la cartera medida: el archivo lo abre una persona con doble clic en Excel, en una
// máquina en español. Sin BOM los acentos salen rotos; con coma, Excel en español mete la fila
// entera en la primera columna.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// ComisionesDeGestores GET /v1/cxc/gestores/comisiones?desde=&hasta=
func (h *Handler) ComisionesDeGestores(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	cuadro, err := h.svc.ComisionesDeGestores(c.Request.Context(), empresaID,
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "comisiones de gestores")
		return
	}
	c.JSON(http.StatusOK, cuadro)
}

// ComisionDetallada GET /v1/cxc/vendedores/:id/comision-detalle?desde=&hasta=
func (h *Handler) ComisionDetallada(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	d, err := h.svc.ComisionDetallada(c.Request.Context(), empresaID, c.Param("id"),
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "detalle de comisión")
		return
	}
	c.JSON(http.StatusOK, d)
}

// DescargarComisionDetallada GET /v1/cxc/vendedores/:id/comision-detalle/export
func (h *Handler) DescargarComisionDetallada(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	d, err := h.svc.ComisionDetallada(c.Request.Context(), empresaID, c.Param("id"),
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "exportar detalle de comisión")
		return
	}

	abrirCSV(c, "comision-"+d.Nombre+"-"+d.Desde+"-a-"+d.Hasta+".csv")
	w := csv.NewWriter(c.Writer)
	w.Comma = ';'
	_ = w.Write([]string{
		"Contrato", "Cliente", "Vendido el", "Cuota", "Tope de la venta",
		"Ya llevaba al empezar", "Entro en el periodo", "Cuenta para comision",
		"Le toca", "Por que",
	})
	for _, f := range d.Filas {
		_ = w.Write([]string{
			f.Numero, f.Cliente, f.FechaInicial, f.Cuota.String(), f.Tope.String(),
			f.YaLlevaba.String(), f.Entro.String(), f.Cuenta.String(),
			f.LeToca.String(), enPalabras(f.PorQue),
		})
	}
	_ = w.Write([]string{})
	_ = w.Write([]string{
		"TOTAL", "", "", "", "", "", d.TotalEntro.String(), d.TotalCuenta.String(),
		d.TotalLeToca.String(), "",
	})
	// La cifra que explica la diferencia va en el archivo: sin ella, quien reste los dos
	// totales se queda sin saber qué fue de esa plata.
	_ = w.Write([]string{
		"De lo que entro, ya es flujo de la empresa", "", "", "", "", "",
		d.TotalFlujo.String(), "0", "0", "",
	})
	w.Flush()
}

// enPalabras traduce el motivo para quien abre el archivo, que no conoce las claves.
func enPalabras(porQue string) string {
	switch porQue {
	case VentaNueva:
		return "Venta nueva: todo cuenta"
	case CruzaElTope:
		return "Cruza el tope: cuenta una parte"
	case YaEsFlujo:
		return "Ya es flujo: agoto sus cuotas"
	}
	return porQue
}

// DescargarComisionesVendedores GET /v1/cxc/vendedores/comisiones/export
func (h *Handler) DescargarComisionesVendedores(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	cuadro, err := h.svc.ComisionesDelPeriodo(c.Request.Context(), empresaID,
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "exportar comisiones de vendedores")
		return
	}

	abrirCSV(c, "comisiones-vendedores-"+cuadro.Desde+"-a-"+cuadro.Hasta+".csv")
	w := csv.NewWriter(c.Writer)
	w.Comma = ';'
	_ = w.Write([]string{
		"Vendedor", "Participacion %", "Cuotas que cuentan", "De donde sale el %",
		"Entro en el periodo", "Reconocible", "Descontado por el canal", "LE TOCA",
		"Cierto", "Por revisar",
	})
	for _, v := range cuadro.Vendedores {
		_ = w.Write([]string{
			v.Nombre, v.ParticipacionPct, fmt.Sprint(v.CuotasReconocidas), v.DeDondeSale,
			v.Entro.String(), v.Reconocible.String(), v.Descontado.String(), v.LeToca.String(),
			v.LeTocaCierto.String(), v.PorRevisar.String(),
		})
	}
	// El total va EN EL ARCHIVO: quien lo abre va a sumar la columna, y si su suma no da lo
	// mismo que la pantalla no sabría a cuál creerle.
	_ = w.Write([]string{})
	_ = w.Write([]string{
		"TOTAL", "", "", "",
		cuadro.TotalEntro.String(), cuadro.TotalReconocible.String(),
		cuadro.TotalDescontado.String(), cuadro.TotalLeToca.String(),
		cuadro.TotalCierto.String(), cuadro.TotalPorRevisar.String(),
	})
	w.Flush()
}

// DescargarComisionesGestores GET /v1/cxc/gestores/comisiones/export
func (h *Handler) DescargarComisionesGestores(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	cuadro, err := h.svc.ComisionesDeGestores(c.Request.Context(), empresaID,
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "exportar comisiones de gestores")
		return
	}

	abrirCSV(c, "comisiones-gestores-"+cuadro.Desde+"-a-"+cuadro.Hasta+".csv")
	w := csv.NewWriter(c.Writer)
	w.Comma = ';'
	pct := cuadro.Pct
	if pct == "" {
		pct = "sin declarar"
	}
	_ = w.Write([]string{
		"Gestor", "Contratos a su cargo", "Cobros del periodo", "Recupero",
		"De eso, vencido", "Comision %", "LE TOCA",
	})
	for _, g := range cuadro.Gestores {
		_ = w.Write([]string{
			g.Nombre, fmt.Sprint(g.Contratos), fmt.Sprint(g.Cobros),
			g.Recuperado.String(), g.DelVencido.String(), pct, g.LeToca.String(),
		})
	}
	_ = w.Write([]string{})
	_ = w.Write([]string{
		"TOTAL", "", "", cuadro.TotalRecuperado.String(),
		cuadro.TotalDelVencido.String(), pct, cuadro.TotalLeToca.String(),
	})
	// La plata sin dueño va en el archivo y FUERA del total: quien cuadre esto contra caja
	// tiene que poder ver por qué la suma de los gestores no da el total cobrado.
	if !cuadro.SinGestor.IsZero() {
		_ = w.Write([]string{
			"Entro en contratos sin gestor asignado (no comisiona)", "", "",
			cuadro.SinGestor.String(), "", "", "0",
		})
	}
	w.Flush()
}

// abrirCSV deja listo el encabezado para que Excel en español abra el archivo bien.
func abrirCSV(c *gin.Context, nombre string) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+nombre+`"`)
	_, _ = c.Writer.WriteString("\ufeff")
	_, _ = c.Writer.WriteString("sep=;\n")
}
