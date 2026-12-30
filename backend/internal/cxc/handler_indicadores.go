package cxc

// LOS ENDPOINTS DEL MOTOR DE MEDICIÓN (mig 0154): el catálogo de indicadores, sus metas y la
// salida del vendedor.

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// MetaDeclarada: una fila de la tabla de metas, aplanada para la pantalla.
type MetaDeclarada struct {
	IndicadorID string `json:"indicador_id"`
	CategoriaID string `json:"categoria_id"`
	VendedorID  string `json:"vendedor_id"`
	Valor       string `json:"valor"`
}

// Indicadores: GET. Todo lo que la pantalla de configuración necesita en un solo viaje.
//
// Las MAGNITUDES viajan con el catálogo y no en un endpoint aparte: son la lista de la que se
// escoge al crear un indicador, y pedirlas por separado haría que la pantalla pudiera dibujar
// el formulario antes de saber qué se puede medir.
func (h *Handler) Indicadores(c *gin.Context) {
	empresaID, _, _, ok := h.claims(c)
	if !ok {
		return
	}
	items, err := h.svc.Indicadores(c.Request.Context(), empresaID)
	if err != nil {
		h.error(c, err, "indicadores del vendedor")
		return
	}
	metas, err := h.svc.MetasDeclaradas(c.Request.Context(), empresaID)
	if err != nil {
		h.error(c, err, "metas del vendedor")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"items":      items,
		"magnitudes": MagnitudesConocidas,
		"metas":      metas,
	})
}

type cuerpoIndicador struct {
	Nombre      string `json:"nombre"`
	Descripcion string `json:"descripcion"`
	Magnitud    string `json:"magnitud"`
	Entre       string `json:"entre"`
	Direccion   string `json:"direccion"`
	Activo      *bool  `json:"activo"`
}

func (b cuerpoIndicador) aIndicador() Indicador {
	i := Indicador{
		Nombre:      b.Nombre,
		Descripcion: b.Descripcion,
		Magnitud:    strings.TrimSpace(b.Magnitud),
		Entre:       strings.TrimSpace(b.Entre),
		Direccion:   strings.TrimSpace(b.Direccion),
		Activo:      true,
	}
	if b.Activo != nil {
		i.Activo = *b.Activo
	}
	if i.Direccion == "" {
		i.Direccion = MasEsMejor
	}
	return i
}

// CrearIndicador: POST. Declara una medición nueva.
func (h *Handler) CrearIndicador(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo cuerpoIndicador
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "crear indicador")
		return
	}
	id, err := h.svc.CrearIndicador(c.Request.Context(), empresaID, usuarioID, cuerpo.aIndicador())
	if err != nil {
		h.error(c, err, "crear indicador")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

// ActualizarIndicador: PUT. Cambia qué mide, cómo se llama o si está encendido.
func (h *Handler) ActualizarIndicador(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo cuerpoIndicador
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "guardar indicador")
		return
	}
	if err := h.svc.ActualizarIndicador(c.Request.Context(), empresaID, usuarioID,
		c.Param("id"), cuerpo.aIndicador()); err != nil {
		h.error(c, err, "guardar indicador")
		return
	}
	c.Status(http.StatusNoContent)
}

// BorrarIndicador: DELETE. Los de fábrica se apagan, no se borran.
func (h *Handler) BorrarIndicador(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	if err := h.svc.BorrarIndicador(c.Request.Context(), empresaID, usuarioID,
		c.Param("id")); err != nil {
		h.error(c, err, "borrar indicador")
		return
	}
	c.Status(http.StatusNoContent)
}

// GuardarMetaVendedor: PUT. Declara —o retira— lo que se le exige a un equipo o a una persona.
//
// Un `valor` vacío RETIRA la meta, y es la forma de devolver un indicador a informativo. Es la
// misma convención que ya tenían las metas del gestor y las de la mig 0150: borrar lo escrito
// vuelve a apagarlo.
func (h *Handler) GuardarMetaVendedor(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo struct {
		IndicadorID string `json:"indicador_id"`
		CategoriaID string `json:"categoria_id"`
		VendedorID  string `json:"vendedor_id"`
		Valor       string `json:"valor"`
	}
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "guardar meta")
		return
	}
	valor, err := metaOpcional("meta", cuerpo.Valor)
	if err != nil {
		h.error(c, err, "guardar meta")
		return
	}
	if err := h.svc.GuardarMetaVendedor(c.Request.Context(), empresaID, usuarioID,
		cuerpo.IndicadorID, cuerpo.CategoriaID, cuerpo.VendedorID, valor); err != nil {
		h.error(c, err, "guardar meta")
		return
	}
	c.Status(http.StatusNoContent)
}

// MarcarSalida: PUT. Saca a un vendedor de la operación con la fecha en que se fue.
func (h *Handler) MarcarSalida(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	var cuerpo struct {
		Fecha string `json:"fecha_salida"`
	}
	if err := c.ShouldBindJSON(&cuerpo); err != nil {
		h.error(c, err, "salida del vendedor")
		return
	}
	if err := h.svc.MarcarSalidaVendedor(c.Request.Context(), empresaID, usuarioID,
		c.Param("id"), strings.TrimSpace(cuerpo.Fecha)); err != nil {
		h.error(c, err, "salida del vendedor")
		return
	}
	c.Status(http.StatusNoContent)
}

// ReactivarVendedor: DELETE sobre la salida. Lo devuelve a la operación.
func (h *Handler) ReactivarVendedor(c *gin.Context) {
	empresaID, _, usuarioID, ok := h.claims(c)
	if !ok {
		return
	}
	if err := h.svc.ReactivarVendedor(c.Request.Context(), empresaID, usuarioID,
		c.Param("id")); err != nil {
		h.error(c, err, "reactivar vendedor")
		return
	}
	c.Status(http.StatusNoContent)
}
