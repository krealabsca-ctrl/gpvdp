package bancos

// Endpoint de «Mi presupuesto». El porqué está en mi_presupuesto.go.

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gpvdp/erp/internal/httpx"
)

// ventanaDeDias lee el recorte por días del mes: `dia_desde` y `dia_hasta`.
//
// Se llama DESPUÉS de `rangoDeMeses` y se corta igual que él, con 400: una ventana inválida que se
// ignorara en silencio mostraría el mes entero mientras la pantalla dice que está filtrando, y esa
// es la peor forma de equivocarse acá —un número correcto bajo un rótulo que miente—.
func ventanaDeDias(c *gin.Context) (VentanaDeDias, bool) {
	v, err := LeerVentanaDeDias(c.Query("dia_desde"), c.Query("dia_hasta"))
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion,
			"el rango de días tiene que ser dos números del 1 al 31, y el primero no mayor que el segundo")
		return VentanaDeDias{}, false
	}
	return v, true
}

// MiPresupuesto GET /v1/bancos/mi-presupuesto (bancos.ver_mi_presupuesto)
//
// ENDPOINT PROPIO y no `/bancos/control` con un filtro: ese lo usan otras superficies con permiso
// de Finanzas, y meterle un recorte por alcance es cómo un día se le muestra a alguien lo que no
// debía. Es la misma decisión que tomó «Mi partida» con `/bancos/mi-segmento/movimientos`.
//
// El usuario sale del TOKEN, nunca de un parámetro: si el id de la persona viajara en el query,
// cualquiera podría pedir el presupuesto de otra.
func (h *Handler) MiPresupuesto(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	desde, hasta, ok := rangoDeMeses(c)
	if !ok {
		return
	}
	res, err := h.svc.MiPresupuestoDeArea(c.Request.Context(), claims.EmpresaID, claims.UsuarioID(),
		desde, hasta)
	if err != nil {
		h.responderError(c, err, "mi-presupuesto")
		return
	}
	c.JSON(http.StatusOK, res)
}

// MiIngreso GET /v1/bancos/mi-ingreso (bancos.ver_mi_ingreso)
//
// Permiso SEPARADO del de gasto: el usuario dijo que «en algunos casos aplica solo para gastos,
// en otras ingresos también». Con un permiso único no habría forma de dar uno sin el otro.
func (h *Handler) MiIngreso(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	desde, hasta, ok := rangoDeMeses(c)
	if !ok {
		return
	}
	res, err := h.svc.MiIngresoDePartidas(c.Request.Context(), claims.EmpresaID, claims.UsuarioID(), desde, hasta)
	if err != nil {
		h.responderError(c, err, "mi-ingreso")
		return
	}
	c.JSON(http.StatusOK, res)
}

// MisPartidasDeArea GET /v1/bancos/mi-presupuesto/partidas (bancos.ver_mi_presupuesto)
//
// El desglose del área: en qué partidas se fue el gasto y en qué meses. El área va en el query
// porque la persona ELIGE cuál mirar cuando tiene más de una; el servicio comprueba que sea suya.
func (h *Handler) MisPartidasDeArea(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	desde, hasta, ok := rangoDeMeses(c)
	if !ok {
		return
	}
	ventana, ok := ventanaDeDias(c)
	if !ok {
		return
	}
	res, err := h.svc.MisPartidasDeArea(c.Request.Context(), claims.EmpresaID, claims.UsuarioID(),
		desde, hasta, c.Query("departamento_id"), ventana)
	if err != nil {
		h.responderError(c, err, "mis-partidas-de-area")
		return
	}
	c.JSON(http.StatusOK, res)
}

// MiSerieDeIngreso GET /v1/bancos/mi-ingreso/serie (bancos.ver_mi_ingreso)
func (h *Handler) MiSerieDeIngreso(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	desde, hasta, ok := rangoDeMeses(c)
	if !ok {
		return
	}
	ventana, ok := ventanaDeDias(c)
	if !ok {
		return
	}
	res, err := h.svc.MiSerieDeIngreso(c.Request.Context(), claims.EmpresaID, claims.UsuarioID(), desde, hasta, ventana)
	if err != nil {
		h.responderError(c, err, "mi-serie-de-ingreso")
		return
	}
	c.JSON(http.StatusOK, res)
}

// MiPresupuestoMesAMes GET /v1/bancos/mi-presupuesto/meses (bancos.ver_mi_presupuesto)
//
// La tabla que hace que el número signifique algo: cada mes contra SU propio presupuesto. El
// agregado del rango no se puede comparar mientras el presupuesto no cubra el rango, y así fue
// como una cifra de 3 meses contra un gasto de 9 salía como «658 %, se pasó».
func (h *Handler) MiPresupuestoMesAMes(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	desde, hasta, ok := rangoDeMeses(c)
	if !ok {
		return
	}
	ventana, ok := ventanaDeDias(c)
	if !ok {
		return
	}
	res, err := h.svc.MiPresupuestoMesAMes(c.Request.Context(), claims.EmpresaID, claims.UsuarioID(),
		desde, hasta, c.Query("departamento_id"), ventana)
	if err != nil {
		h.responderError(c, err, "mi-presupuesto-meses")
		return
	}
	c.JSON(http.StatusOK, res)
}

// MiIngresoMesAMes GET /v1/bancos/mi-ingreso/meses (bancos.ver_mi_ingreso)
func (h *Handler) MiIngresoMesAMes(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	desde, hasta, ok := rangoDeMeses(c)
	if !ok {
		return
	}
	ventana, ok := ventanaDeDias(c)
	if !ok {
		return
	}
	res, err := h.svc.MiIngresoMesAMes(c.Request.Context(), claims.EmpresaID, claims.UsuarioID(), desde, hasta, ventana)
	if err != nil {
		h.responderError(c, err, "mi-ingreso-meses")
		return
	}
	c.JSON(http.StatusOK, res)
}

// Periodos GET /v1/bancos/periodos — qué meses tiene cargados la empresa.
//
// SIN PERMISO DE MÓDULO, como `/rbac/mis-permisos`: el selector de período está en la barra de
// TODAS las pantallas, también las de quien no tiene nada de Bancos —un jefe de área con solo
// «Mi presupuesto»—, y un 403 acá le dejaría la barra rota. Devuelve etiquetas «YYYY-MM» y nada
// más: ni montos, ni cuentas, ni partidas.
func (h *Handler) Periodos(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	res, err := h.svc.Periodos(c.Request.Context(), claims.EmpresaID)
	if err != nil {
		h.responderError(c, err, "periodos")
		return
	}
	c.JSON(http.StatusOK, res)
}
