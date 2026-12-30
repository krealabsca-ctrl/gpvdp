package cxp

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gpvdp/erp/internal/httpx"
)

// El calendario de días hábiles (migración 0143).

// Feriados devuelve el calendario y hasta qué año llega.
func (h *Handler) Feriados(c *gin.Context) {
	empresaID, _, _, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	estado, err := h.svc.Feriados(c.Request.Context(), empresaID)
	if err != nil {
		h.responderError(c, err, "feriados")
		return
	}
	c.JSON(http.StatusOK, estado)
}

type feriadoReq struct {
	Fecha           string `json:"fecha" binding:"required"`
	Nombre          string `json:"nombre" binding:"required"`
	SoloEstaEmpresa bool   `json:"solo_esta_empresa"`
	// Bancario llega como puntero para distinguir «no lo mandaron» de «dijeron que no». Un
	// feriado nace cerrando el banco salvo que alguien diga lo contrario: equivocarse hacia
	// «cierra» adelanta un pago, y hacia «abre» lo deja llegando tarde.
	Bancario *bool `json:"bancario"`
}

// CrearFeriado agrega un día al calendario.
func (h *Handler) CrearFeriado(c *gin.Context) {
	empresaID, _, usuarioID, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	var req feriadoReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "hace falta la fecha y el nombre del feriado")
		return
	}
	bancario := true
	if req.Bancario != nil {
		bancario = *req.Bancario
	}
	id, err := h.svc.AgregarFeriado(c.Request.Context(), empresaID, FeriadoInput{
		Fecha:           req.Fecha,
		Nombre:          req.Nombre,
		SoloEstaEmpresa: req.SoloEstaEmpresa,
		Bancario:        bancario,
	}, usuarioID)
	if err != nil {
		h.responderError(c, err, "crear-feriado")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

// EliminarFeriado quita un día del calendario.
func (h *Handler) EliminarFeriado(c *gin.Context) {
	empresaID, _, _, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	if err := h.svc.QuitarFeriado(c.Request.Context(), empresaID, c.Param("id")); err != nil {
		h.responderError(c, err, "eliminar-feriado")
		return
	}
	c.Status(http.StatusNoContent)
}
