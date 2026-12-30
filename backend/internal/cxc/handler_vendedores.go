package cxc

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	"github.com/gpvdp/erp/internal/httpx"
)

// Vendedores: qué colocó cada vendedor y cómo le está pagando esa cartera.
//
// `periodo` acepta mensual, semestral o anual, y también un mes concreto (AAAA-MM) o un año
// (AAAA). Si vienen `desde` y `hasta` explícitos mandan ellos; sin nada, el año corrido.
//
// Los filtros son los mismos cortes que la cartera ya ofrece: forma de pago, tipo de servicio,
// asociación, y búsqueda por nombre del vendedor.
func (h *Handler) Vendedores(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	rep, err := h.svc.Vendedores(c.Request.Context(), empresaID,
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"), FiltrosVendedores{
			Q:            strings.TrimSpace(c.Query("q")),
			FormaPagoID:  c.Query("forma_pago_id"),
			TipoServicio: c.Query("tipo_servicio"),
			AsociacionID: c.Query("asociacion_id"),
		})
	if err != nil {
		h.error(c, err, "vendedores")
		return
	}
	if rep.Items == nil {
		rep.Items = []Vendedor{}
	}
	c.JSON(http.StatusOK, rep)
}

// HistorialVendedor: el mes a mes de una persona. Cuántas ventas colocó cada mes y cuántas de
// esas arrancaron a pagar — donde se ve si viene mejorando o cayendo, cosa que el acumulado del
// período esconde.
func (h *Handler) HistorialVendedor(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	hist, err := h.svc.HistorialVendedor(c.Request.Context(), empresaID,
		c.Query("nombre"), c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "historial del vendedor")
		return
	}
	if hist.Meses == nil {
		hist.Meses = []MesDelVendedor{}
	}
	c.JSON(http.StatusOK, hist)
}

// ─────────────────────────────── Las categorías y sus metas ───────────────────────────────

// CategoriasVendedor: GET. Los equipos con lo que se le exige a cada uno.
func (h *Handler) CategoriasVendedor(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	cats, err := h.svc.CategoriasVendedor(c.Request.Context(), empresaID)
	if err != nil {
		h.error(c, err, "categorías de vendedor")
		return
	}
	if cats == nil {
		cats = []CategoriaVendedor{}
	}
	c.JSON(http.StatusOK, gin.H{"items": cats})
}

// metaOpcional lee una casilla del cuerpo que puede venir vacía.
//
// UNA CADENA VACÍA ES «SIN META», no cero. Es la diferencia entre un indicador informativo y uno
// que reprueba a todo el mundo, y por eso no se puede usar el cero por defecto de Go acá: si la
// pantalla manda "" porque el usuario borró la casilla, lo que quiere es apagar el indicador.
func metaOpcional(campo, s string) (*decimal.Decimal, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		// VA TIPADO A PROPÓSITO. Con un error plano, el traductor de errores del handler no
		// lo reconocía y caía en el 500 genérico: el usuario veía «Error interno del sistema,
		// pase esta referencia a soporte» cuando el problema era un número mal escrito, y el
		// mensaje que lo explicaba —este mismo— se perdía por el camino. Un dato que el
		// usuario puede corregir nunca es una falla del servidor.
		return nil, &ErrParametroInvalido{Clave: campo, Motivo: "«" + s + "» no es un número"}
	}
	return &d, nil
}

// CrearCategoriaVendedor: POST. Un equipo que la Jefatura no había nombrado.
func (h *Handler) CrearCategoriaVendedor(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo struct {
		Nombre string `json:"nombre"`
		Orden  int    `json:"orden"`
	}
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "crear categoría")
		return
	}
	id, err := h.svc.CrearCategoria(c.Request.Context(), empresaID, cuerpo.Nombre, cuerpo.Orden)
	if err != nil {
		h.error(c, err, "crear categoría")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

// AsignarCategoriaVendedor: PUT. Mete o saca a una persona de un equipo.
func (h *Handler) AsignarCategoriaVendedor(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo struct {
		CategoriaID string `json:"categoria_id"`
	}
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "asignar categoría")
		return
	}
	if err := h.svc.AsignarCategoriaVendedor(c.Request.Context(), empresaID,
		c.Param("id"), cuerpo.CategoriaID); err != nil {
		h.error(c, err, "asignar categoría")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ─────────────────────────────── El arrastre ───────────────────────────────

// Arrastre: GET. El período de un vendedor visto desde el dinero.
func (h *Handler) Arrastre(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	a, err := h.svc.Arrastre(c.Request.Context(), empresaID, c.Param("id"),
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "arrastre del vendedor")
		return
	}
	if a.Cosechas == nil {
		a.Cosechas = []Cosecha{}
	}
	c.JSON(http.StatusOK, a)
}

// GuardarReglaCategoria: PUT. El porcentaje y las cuotas de un equipo.
func (h *Handler) GuardarReglaCategoria(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo struct {
		ParticipacionPct  string `json:"participacion_pct"`
		CuotasReconocidas string `json:"cuotas_reconocidas"`
	}
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "regla de la categoría")
		return
	}
	pct, err := metaOpcional("participación", cuerpo.ParticipacionPct)
	if err != nil {
		h.error(c, err, "regla de la categoría")
		return
	}
	var cuotas *int
	if d, err := metaOpcional("cuotas reconocidas", cuerpo.CuotasReconocidas); err != nil {
		h.error(c, err, "regla de la categoría")
		return
	} else if d != nil {
		n := int(d.IntPart())
		cuotas = &n
	}
	if err := h.svc.GuardarReglaCategoria(c.Request.Context(), empresaID, c.Param("id"),
		pct, cuotas); err != nil {
		h.error(c, err, "regla de la categoría")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// GuardarExcepcionVendedor: PUT. El trato distinto de una persona.
func (h *Handler) GuardarExcepcionVendedor(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo struct {
		ParticipacionPct string `json:"participacion_pct"`
	}
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "excepción del vendedor")
		return
	}
	pct, err := metaOpcional("participación", cuerpo.ParticipacionPct)
	if err != nil {
		h.error(c, err, "excepción del vendedor")
		return
	}
	if err := h.svc.GuardarExcepcionVendedor(c.Request.Context(), empresaID,
		c.Param("id"), pct); err != nil {
		h.error(c, err, "excepción del vendedor")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ComisionesDelPeriodo: GET. Lo que habría que pagar del período, vendedor por vendedor.
func (h *Handler) ComisionesDelPeriodo(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	res, err := h.svc.ComisionesDelPeriodo(c.Request.Context(), empresaID,
		c.Query("desde"), c.Query("hasta"), c.Query("periodo"))
	if err != nil {
		h.error(c, err, "comisiones del período")
		return
	}
	c.JSON(http.StatusOK, res)
}

// CatalogoDeVendedores: GET. Todos los vendedores, para repartirlos en equipos.
func (h *Handler) CatalogoDeVendedores(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	lista, err := h.svc.CatalogoDeVendedores(c.Request.Context(), empresaID)
	if err != nil {
		h.error(c, err, "catálogo de vendedores")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": lista})
}

// AsignarCategoriaEnLote: PUT. Mete a varias personas en un equipo de una pasada.
func (h *Handler) AsignarCategoriaEnLote(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo struct {
		CategoriaID string   `json:"categoria_id"`
		Vendedores  []string `json:"vendedores"`
	}
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, &ErrParametroInvalido{Clave: "cuerpo", Motivo: "no se pudo leer"},
			"asignar equipo en lote")
		return
	}
	n, err := h.svc.AsignarCategoriaEnLote(c.Request.Context(), empresaID,
		cuerpo.CategoriaID, cuerpo.Vendedores)
	if err != nil {
		h.error(c, err, "asignar equipo en lote")
		return
	}
	c.JSON(http.StatusOK, gin.H{"asignados": n})
}

// VentasDelTramo: GET. Las ventas de un tramo del panel, una por una.
func (h *Handler) VentasDelTramo(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	cuotas, err := strconv.Atoi(c.DefaultQuery("cuotas", "0"))
	if err != nil {
		h.error(c, &ErrParametroInvalido{Clave: "cuotas", Motivo: "no es un número"},
			"ventas del tramo")
		return
	}
	tope, _ := strconv.Atoi(c.DefaultQuery("tope", "200"))
	lista, err := h.svc.VentasDelTramo(c.Request.Context(), empresaID,
		c.Query("nombre"), c.Query("desde"), c.Query("hasta"), c.Query("periodo"), cuotas, tope)
	if err != nil {
		h.error(c, err, "ventas del tramo")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": lista})
}

// ComisionesDeAsociaciones GET /v1/cxc/asociaciones/comisiones
func (h *Handler) ComisionesDeAsociaciones(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	lista, err := h.svc.ComisionesDeAsociaciones(c.Request.Context(), empresaID)
	if err != nil {
		h.error(c, err, "comisiones de asociaciones")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": lista})
}

// GuardarComisionAsociacion PUT /v1/cxc/asociaciones/:id/comision
func (h *Handler) GuardarComisionAsociacion(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in struct {
		// Puntero para distinguir «no vino el campo» de «vino vacío», que es lo que borra.
		Comision *string `json:"comision_pct"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Comision == nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "no se entendió la comisión")
		return
	}
	if err := h.svc.GuardarComisionAsociacion(c.Request.Context(), empresaID, usuarioID,
		c.Param("id"), strings.TrimSpace(*in.Comision)); err != nil {
		h.error(c, err, "guardar comisión de asociación")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
