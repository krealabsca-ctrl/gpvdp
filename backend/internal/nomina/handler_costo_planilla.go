package nomina

// Endpoint del estudio de costo de planilla (lectura: rrhh.ver).
//
// Va con `rrhh.ver` y no con un permiso nuevo porque no abre nada que ese permiso no abriera ya:
// quien puede ver las fichas y las corridas ya ve estos salarios. Un permiso aparte daría la
// ilusión de un control que no existe.

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// mesesPorDefectoEstudio es la ventana que se muestra sin que nadie elija: un año móvil.
const mesesPorDefectoEstudio = 12

// EstudioCostoPlanilla GET /v1/rrhh/costo-planilla?desde=YYYY-MM&hasta=YYYY-MM (rrhh.ver)
func (h *Handler) EstudioCostoPlanilla(c *gin.Context) {
	empresaID, _, ok := ctxEmpresa(c)
	if !ok {
		return
	}
	// El mes se normaliza al día 1 ANTES de restar meses. Restar sobre el día de hoy hace que
	// un 31 se desborde al mes siguiente (31 de marzo menos un mes es 3 de marzo), y la
	// ventana saldría corrida un mes sin que se note.
	ahora := time.Now()
	mesActual := time.Date(ahora.Year(), ahora.Month(), 1, 0, 0, 0, 0, time.UTC)
	hasta := c.DefaultQuery("hasta", mesActual.Format("2006-01"))
	desde := c.DefaultQuery("desde", mesActual.AddDate(0, -(mesesPorDefectoEstudio-1), 0).Format("2006-01"))

	est, err := h.svc.EstudioCostoPlanilla(c.Request.Context(), empresaID, desde, hasta)
	if err != nil {
		h.responderError(c, err, "costo-planilla")
		return
	}
	c.JSON(http.StatusOK, est)
}
