package cxp

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// Los recordatorios de las responsabilidades (migración 0144).

// Recordatorios devuelve si están encendidos y el historial de lo que salió.
func (h *Handler) Recordatorios(c *gin.Context) {
	empresaID, _, _, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	estado, err := h.svc.EstadoDeLosRecordatorios(c.Request.Context(), empresaID)
	if err != nil {
		h.responderError(c, err, "recordatorios")
		return
	}
	c.JSON(http.StatusOK, estado)
}

type encenderRecordatoriosReq struct {
	// Encendido llega como puntero para distinguir «no lo mandaron» de «apágalo». Sin eso, un
	// cliente que manda el objeto vacío apagaría los avisos sin pedirlo.
	Encendido *bool `json:"encendido"`
}

// EncenderRecordatorios prende o apaga los avisos de esta empresa.
func (h *Handler) EncenderRecordatorios(c *gin.Context) {
	empresaID, _, usuarioID, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	var req encenderRecordatoriosReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Encendido == nil {
		h.responderError(c, ErrParametroInvalido, "encender recordatorios")
		return
	}
	if err := h.svc.EncenderRecordatorios(c.Request.Context(), empresaID, *req.Encendido, usuarioID); err != nil {
		h.responderError(c, err, "encender recordatorios")
		return
	}
	c.JSON(http.StatusOK, gin.H{"encendido": *req.Encendido})
}

// CorrerRecordatorios manda ahora mismo los avisos que correspondan a hoy.
//
// Existe para PROBAR que el correo sale de verdad, sin esperar al proceso programado. No puede
// duplicar nada: si los avisos de hoy ya salieron, los cuenta como omitidos y no manda un solo
// correo más (ver ReservarRecordatorio). Y no fuerza nada: si hoy no toca aviso, no inventa uno.
func (h *Handler) CorrerRecordatorios(c *gin.Context) {
	empresaID, _, _, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	res, err := h.svc.CorrerRecordatorios(c.Request.Context(), empresaID, time.Now())
	if err != nil {
		h.responderError(c, err, "correr recordatorios")
		return
	}
	c.JSON(http.StatusOK, res)
}

// ── La apertura automática del mes (migración 0145) ──────────────────────────────────────────

// AperturaAutomatica devuelve si está encendida y qué meses abrió el sistema.
func (h *Handler) AperturaAutomatica(c *gin.Context) {
	empresaID, _, _, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	estado, err := h.svc.EstadoDeLaApertura(c.Request.Context(), empresaID)
	if err != nil {
		h.responderError(c, err, "apertura automática")
		return
	}
	c.JSON(http.StatusOK, estado)
}

// EncenderApertura prende o apaga la apertura automática.
func (h *Handler) EncenderApertura(c *gin.Context) {
	empresaID, _, usuarioID, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	var req encenderRecordatoriosReq
	if err := c.ShouldBindJSON(&req); err != nil || req.Encendido == nil {
		h.responderError(c, ErrParametroInvalido, "encender la apertura")
		return
	}
	if err := h.svc.EncenderApertura(c.Request.Context(), empresaID, *req.Encendido, usuarioID); err != nil {
		h.responderError(c, err, "encender la apertura")
		return
	}
	c.JSON(http.StatusOK, gin.H{"encendido": *req.Encendido})
}

// CorrerApertura abre ahora el mes en curso si falta.
//
// No puede crear nada de más: el mes se abre con el mismo camino del botón, y la base impide dos
// filas de la misma responsabilidad en el mismo mes.
func (h *Handler) CorrerApertura(c *gin.Context) {
	empresaID, _, _, ok := ctxResponsabilidad(c)
	if !ok {
		return
	}
	res, err := h.svc.AbrirElMesSolo(c.Request.Context(), empresaID, time.Now())
	if err != nil {
		h.responderError(c, err, "abrir el mes")
		return
	}
	c.JSON(http.StatusOK, res)
}
