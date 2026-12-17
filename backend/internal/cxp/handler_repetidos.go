package cxp

// Endpoints de las facturas repetidas. El porqué del diseño está en repetidos.go.

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gpvdp/erp/internal/httpx"
)

// RepetidosHandler GET /v1/cxp/repetidos
func (h *Handler) RepetidosHandler(c *gin.Context) {
	empresaID, _, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	grupos, err := h.svc.Repetidos(c.Request.Context(), empresaID)
	if err != nil {
		h.responderError(c, err, "repetidos")
		return
	}
	c.JSON(http.StatusOK, grupos)
}

// grupoRequest es la referencia al grupo: la coincidencia, no sus documentos.
type grupoRequest struct {
	ProveedorID  string `json:"proveedor_id" validate:"required,uuid"`
	Total        string `json:"total" validate:"required"`
	Moneda       string `json:"moneda" validate:"required,oneof=CRC USD"`
	FechaEmision string `json:"fecha_emision" validate:"required"`
	Nota         string `json:"nota"`
}

func (g grupoRequest) ref() GrupoRef {
	return GrupoRef{ProveedorID: g.ProveedorID, Total: g.Total, Moneda: g.Moneda, FechaEmision: g.FechaEmision}
}

type anularRepetidaRequest struct {
	grupoRequest
	DocumentoID string `json:"documento_id" validate:"required,uuid"`
}

// AnularRepetidaHandler POST /v1/cxp/repetidos/anular
func (h *Handler) AnularRepetidaHandler(c *gin.Context) {
	empresaID, usuarioID, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	var req anularRepetidaRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "cuerpo inválido")
		return
	}
	if err := httpx.Validate.Struct(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, err.Error())
		return
	}
	doc, err := h.svc.AnularRepetida(c.Request.Context(), empresaID, req.ref(), req.DocumentoID, req.Nota, usuarioID)
	if err != nil {
		h.responderError(c, err, "anular-repetida")
		return
	}
	c.JSON(http.StatusOK, doc)
}

// RevisarRepetidoHandler POST /v1/cxp/repetidos/revisado
func (h *Handler) RevisarRepetidoHandler(c *gin.Context) {
	empresaID, usuarioID, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	var req grupoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "cuerpo inválido")
		return
	}
	if err := httpx.Validate.Struct(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, err.Error())
		return
	}
	if err := h.svc.MarcarRepetidoRevisado(c.Request.Context(), empresaID, req.ref(), req.Nota, usuarioID); err != nil {
		h.responderError(c, err, "revisar-repetido")
		return
	}
	c.Status(http.StatusNoContent)
}
