package cxc

// El reparto de la cartera: catálogo de gestores, asignación y «mi cartera».

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gpvdp/erp/internal/httpx"
)

// filtrosDeQuery arma el filtro de la cartera desde la URL.
//
// UNA SOLA FUNCIÓN, y no una copia por endpoint: el listado y la asignación en lote TIENEN que
// entender la misma URL. Si la asignación leyera un parámetro de menos, el supervisor vería 340
// contratos en pantalla y le cambiaría el dueño a 12.231.
func filtrosDeQuery(c *gin.Context) FiltrosContratos {
	return FiltrosContratos{
		Q:            c.Query("q"),
		SedeID:       c.Query("sede_id"),
		ModalidadID:  c.Query("modalidad_id"),
		FormaPagoID:  c.Query("forma_pago_id"),
		AsociacionID: c.Query("asociacion_id"),
		Estado:       c.Query("estado"),
		ConSaldo:     c.Query("con_saldo") == "true",
		SoloVencido:  c.Query("solo_vencido") == "true",
		EnRevision:   c.Query("en_revision") == "true",
		GestorID:     c.Query("gestor_id"),
		SinGestor:    c.Query("sin_gestor") == "true",
		Orden:        c.Query("orden"),
		Page:         atoiDefault(c.Query("page"), 1),
		PageSize:     atoiDefault(c.Query("page_size"), 50),
	}
}

// Gestores GET /v1/cxc/gestores — quiénes cobran, con cuánta cartera tiene cada uno.
func (h *Handler) Gestores(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	g, err := h.svc.Gestores(c.Request.Context(), empresaID, usuarioID, c.Query("desde"), c.Query("hasta"))
	if err != nil {
		h.error(c, err, "gestores")
		return
	}
	if g.Items == nil {
		g.Items = []Gestor{}
	}
	c.JSON(http.StatusOK, g)
}

type gestorRequest struct {
	ID        string `json:"id"`
	Nombre    string `json:"nombre"`
	UsuarioID string `json:"usuario_id"`
	Activo    *bool  `json:"activo"`
}

// GuardarGestor POST /v1/cxc/gestores (cxc.asignar_gestor) — crea, renombra, activa o vincula
// al gestor con un usuario del ERP. Ese vínculo es lo que le habilita «mi cartera».
func (h *Handler) GuardarGestor(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	var in gestorRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "el nombre del gestor es obligatorio")
		return
	}
	activo := true
	if in.Activo != nil {
		activo = *in.Activo
	}
	g, err := h.svc.GuardarGestor(c.Request.Context(), empresaID, in.ID, in.Nombre, in.UsuarioID, activo)
	if err != nil {
		h.error(c, err, "guardar-gestor")
		return
	}
	c.JSON(http.StatusOK, g)
}

type asignarRequest struct {
	GestorID  string   `json:"gestor_id"`
	Contratos []string `json:"contratos"`
	// PorFiltro: aplicar a TODO lo que calza con los parámetros de la URL. Se pide explícito
	// para que repartir miles de contratos nunca sea algo que pasó por descuido.
	PorFiltro bool `json:"por_filtro"`
}

// AsignarGestor POST /v1/cxc/contratos/asignar-gestor (cxc.asignar_gestor).
//
// Dos caminos: una lista de contratos marcados, o todo lo que calza con el filtro de la URL —el
// mismo que la pantalla acaba de mostrar con su conteo—. Devuelve cuántos cambiaron de dueño.
func (h *Handler) AsignarGestor(c *gin.Context) {
	empresaID, rol, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in asignarRequest
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "falta decir a quién y sobre qué contratos")
		return
	}
	if len(in.Contratos) == 0 && !in.PorFiltro {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion,
			"elija contratos o pida explícitamente aplicar al filtro completo")
		return
	}
	if in.GestorID == "" && in.PorFiltro {
		// Desasignar en masa borraría el trabajo del supervisor sin que nadie lo pidiera así.
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion,
			"para quitarle el gestor a varios contratos, seleccionalos: por filtro hay que decir a quién pasan")
		return
	}
	p := AsignacionPedida{GestorID: in.GestorID, Contratos: in.Contratos, Filtro: filtrosDeQuery(c)}
	n, err := h.svc.AsignarGestor(c.Request.Context(), empresaID, rol, usuarioID, p)
	if err != nil {
		if errors.Is(err, ErrGestorNoEncontrado) {
			httpx.Abort(c, http.StatusNotFound, httpx.CodeValidacion, "ese gestor no existe en esta empresa")
			return
		}
		h.error(c, err, "asignar-gestor")
		return
	}
	c.JSON(http.StatusOK, gin.H{"asignados": n})
}

// MiCartera GET /v1/cxc/mi-cartera — lo que le toca cobrar a quien está conectado.
func (h *Handler) MiCartera(c *gin.Context) {
	empresaID, rol, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	lista, err := h.svc.MiCartera(c.Request.Context(), empresaID, rol, usuarioID, filtrosDeQuery(c))
	if err != nil {
		if errors.Is(err, ErrSinGestorPropio) {
			// 200 con la lista vacía y el motivo: no es un fallo, es que a esa persona nadie la
			// vinculó todavía. Un 403 la mandaría a pedir permisos que no son el problema.
			c.JSON(http.StatusOK, gin.H{
				"items": []Contrato{}, "total": 0, "sin_gestor_propio": true,
				"motivo": "su usuario todavía no está vinculado a un gestor de cobro. " +
					"El supervisor lo hace en Cuentas por cobrar › Gestores.",
			})
			return
		}
		h.error(c, err, "mi-cartera")
		return
	}
	if lista.Items == nil {
		lista.Items = []Contrato{}
	}
	c.JSON(http.StatusOK, lista)
}

// GuardarPlazoCredito PUT /v1/cxc/asociaciones/:id/plazo-credito
func (h *Handler) GuardarPlazoCredito(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in struct {
		Dias int `json:"dias"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeReglaNegocio, "no se entendió el plazo")
		return
	}
	if err := h.svc.GuardarPlazoCredito(c.Request.Context(), empresaID, usuarioID, c.Param("id"), in.Dias); err != nil {
		h.error(c, err, "guardar-plazo-credito")
		return
	}
	c.JSON(http.StatusOK, gin.H{"dias": in.Dias})
}

// GuardarEncargado PUT /v1/cxc/asociaciones/:id/encargado
func (h *Handler) GuardarEncargado(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var in struct {
		GestorID string `json:"gestor_id"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeReglaNegocio, "no se entendió el gestor")
		return
	}
	n, err := h.svc.GuardarEncargadoDeAsociacion(c.Request.Context(), empresaID, usuarioID, c.Param("id"), in.GestorID)
	if err != nil {
		h.error(c, err, "guardar-encargado")
		return
	}
	// `adoptados` se devuelve para que la pantalla pueda decir cuántos contratos se movieron:
	// nombrar un encargado puede reasignar miles de una vez y eso no puede pasar en silencio.
	c.JSON(http.StatusOK, gin.H{"gestor_id": in.GestorID, "adoptados": n})
}
