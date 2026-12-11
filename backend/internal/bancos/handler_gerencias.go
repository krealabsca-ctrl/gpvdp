package bancos

// Endpoints de gerencias y de la política de umbrales del presupuesto.

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gpvdp/erp/internal/httpx"
)

type gerenciaRequest struct {
	Nombre string `json:"nombre"`
	Codigo string `json:"codigo"`
	Orden  int    `json:"orden"`
}

type atribuirRequest struct {
	// Vacío = dejar el departamento sin gerencia. Es un valor legítimo, no un campo faltante.
	GerenciaID string `json:"gerencia_id"`
}

type politicaRequest struct {
	Aviso   string `json:"umbral_aviso"`
	Critico string `json:"umbral_critico"`
	Nota    string `json:"nota"`
}

// Gerencias lista el catálogo. Con `?activas=1` solo las vigentes, que es lo que necesita un
// selector; sin el parámetro vienen todas, que es lo que necesita la pantalla que las administra.
func (h *Handler) Gerencias(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	gs, err := h.svc.Gerencias(c.Request.Context(), claims.EmpresaID, c.Query("activas") == "1")
	if err != nil {
		h.responderError(c, err, "listar-gerencias")
		return
	}
	c.JSON(http.StatusOK, gin.H{"gerencias": gs})
}

// CrearGerencia agrega una gerencia al catálogo.
func (h *Handler) CrearGerencia(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	var req gerenciaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "el nombre de la gerencia es obligatorio")
		return
	}
	g, err := h.svc.CrearGerencia(c.Request.Context(), claims.EmpresaID, req.Nombre, req.Codigo, claims.UsuarioID())
	if err != nil {
		h.responderError(c, err, "crear-gerencia")
		return
	}
	c.JSON(http.StatusCreated, g)
}

// ActualizarGerencia la renombra o la reordena.
func (h *Handler) ActualizarGerencia(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	var req gerenciaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "el nombre de la gerencia es obligatorio")
		return
	}
	if err := h.svc.ActualizarGerencia(c.Request.Context(), claims.EmpresaID, c.Param("id"),
		req.Nombre, req.Codigo, req.Orden, claims.UsuarioID()); err != nil {
		h.responderError(c, err, "actualizar-gerencia")
		return
	}
	c.Status(http.StatusNoContent)
}

// CambiarActivoGerencia la da de baja o la revive.
func (h *Handler) CambiarActivoGerencia(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	var req struct {
		Activo bool `json:"activo"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "falta decir si queda activa")
		return
	}
	if err := h.svc.CambiarActivoGerencia(c.Request.Context(), claims.EmpresaID, c.Param("id"),
		req.Activo, claims.UsuarioID()); err != nil {
		h.responderError(c, err, "cambiar-activo-gerencia")
		return
	}
	c.Status(http.StatusNoContent)
}

// EliminarGerencia borra una a la que no le sube ningún departamento.
func (h *Handler) EliminarGerencia(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	if err := h.svc.EliminarGerencia(c.Request.Context(), claims.EmpresaID, c.Param("id"), claims.UsuarioID()); err != nil {
		h.responderError(c, err, "eliminar-gerencia")
		return
	}
	c.Status(http.StatusNoContent)
}

// AtribuirDepartamento decide a qué gerencia sube un departamento.
func (h *Handler) AtribuirDepartamento(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	var req atribuirRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "no se pudo leer la gerencia")
		return
	}
	if err := h.svc.AtribuirDepartamento(c.Request.Context(), claims.EmpresaID, c.Param("id"),
		req.GerenciaID, claims.UsuarioID()); err != nil {
		h.responderError(c, err, "atribuir-departamento")
		return
	}
	c.Status(http.StatusNoContent)
}

// PoliticaPresupuesto devuelve los umbrales vigentes. No exige el permiso de fijarlos: la pantalla
// de cualquier jefe de área necesita saber contra qué porcentaje se la está juzgando.
func (h *Handler) PoliticaPresupuesto(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	p, err := h.svc.PoliticaDePresupuesto(c.Request.Context(), claims.EmpresaID)
	if err != nil {
		h.responderError(c, err, "leer-politica-presupuesto")
		return
	}
	c.JSON(http.StatusOK, p)
}

// GuardarPoliticaPresupuesto fija los umbrales de la empresa.
func (h *Handler) GuardarPoliticaPresupuesto(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	var req politicaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "no se pudieron leer los umbrales")
		return
	}
	p, err := h.svc.GuardarPoliticaDePresupuesto(c.Request.Context(), claims.EmpresaID,
		req.Aviso, req.Critico, req.Nota, claims.UsuarioID())
	if err != nil {
		h.responderError(c, err, "guardar-politica-presupuesto")
		return
	}
	c.JSON(http.StatusOK, p)
}
