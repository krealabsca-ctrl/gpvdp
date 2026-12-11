package bancos

// Los endpoints de la marca. El porqué está en marca.go.

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gpvdp/erp/internal/httpx"
)

// Marca GET /v1/bancos/marca
//
// SIN PERMISO DE MÓDULO, como `/bancos/periodos`: la pide el shell en cada carga para pintarse, y
// un 403 acá dejaría sin color ni logotipo a quien solo tiene «Mi ingreso». No devuelve nada que
// no esté ya a la vista: el nombre de su propia empresa y un color.
func (h *Handler) Marca(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	res, err := h.svc.MarcaDeEmpresaActiva(c.Request.Context(), claims.EmpresaID)
	if err != nil {
		h.responderError(c, err, "marca")
		return
	}
	c.JSON(http.StatusOK, res)
}

// LogoMarca GET /v1/bancos/marca/logo — los bytes del logotipo.
//
// ── LOS TRES CANDADOS DEL SVG ────────────────────────────────────────────────────────────────
//
// Un .svg es XML y puede traer `<script>`. Como se sirve desde el mismo origen que la
// aplicación, un logotipo malicioso ejecutaría código con la sesión de quien lo abra:
//
//  1. la pantalla lo dibuja siempre dentro de un <img>, que no ejecuta scripts;
//  2. `Content-Security-Policy: default-src 'none'` corta el caso de abrir la URL directamente;
//  3. `X-Content-Type-Options: nosniff` impide que el navegador reinterprete el tipo declarado.
//
// Los tres hacen falta. Quitar cualquiera reabre el agujero, y por eso están probados.
func (h *Handler) LogoMarca(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	logo, err := h.svc.LogoDeEmpresaActiva(c.Request.Context(), claims.EmpresaID)
	if err != nil {
		h.responderError(c, err, "marca-logo")
		return
	}
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	c.Header("X-Content-Type-Options", "nosniff")
	// Privada y de vida corta: el logotipo cambia poco, pero cuando cambia tiene que verse. La
	// pantalla además le agrega a la URL la marca de tiempo de la última edición.
	c.Header("Cache-Control", "private, max-age=300")
	c.Data(http.StatusOK, logo.Tipo, logo.Contenido)
}

type colorMarcaReq struct {
	// Sin `required`: vacío es la forma de QUITAR el color y volver al verde del grupo.
	Color string `json:"color"`
}

// GuardarColorMarca PUT /v1/bancos/marca/color (bancos.ajustes)
func (h *Handler) GuardarColorMarca(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	var req colorMarcaReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion,
			"se esperaba el color en formato #RRGGBB")
		return
	}
	res, err := h.svc.GuardarColorDeMarca(c.Request.Context(), claims.EmpresaID, req.Color)
	if err != nil {
		h.responderError(c, err, "guardar-color-marca")
		return
	}
	c.JSON(http.StatusOK, res)
}

// SubirLogoMarca POST /v1/bancos/marca/logo (bancos.ajustes)
func (h *Handler) SubirLogoMarca(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	fh, err := c.FormFile("archivo")
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion,
			"hace falta el archivo del logotipo en el campo «archivo»")
		return
	}
	// El tope se comprueba ANTES de leer: sin esto, un archivo de 2 GB se cargaría entero en
	// memoria para recién después rechazarlo por grande.
	if fh.Size > LogoMaxBytes {
		h.responderError(c, ErrLogoMuyGrande, "subir-logo-marca")
		return
	}
	f, err := fh.Open()
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "no se pudo leer el archivo")
		return
	}
	defer func() { _ = f.Close() }()

	// LimitReader además del chequeo de `Size`: ese campo lo declara quien sube y puede mentir.
	contenido, err := io.ReadAll(io.LimitReader(f, LogoMaxBytes+1))
	if err != nil {
		httpx.Abort(c, http.StatusBadRequest, httpx.CodeValidacion, "no se pudo leer el archivo")
		return
	}
	res, err := h.svc.GuardarLogoDeMarca(c.Request.Context(), claims.EmpresaID, fh.Filename, contenido)
	if err != nil {
		h.responderError(c, err, "subir-logo-marca")
		return
	}
	c.JSON(http.StatusOK, res)
}

// QuitarLogoMarca DELETE /v1/bancos/marca/logo (bancos.ajustes)
func (h *Handler) QuitarLogoMarca(c *gin.Context) {
	claims, ok := claimsDe(c)
	if !ok {
		return
	}
	res, err := h.svc.QuitarLogoDeMarca(c.Request.Context(), claims.EmpresaID)
	if err != nil {
		h.responderError(c, err, "quitar-logo-marca")
		return
	}
	c.JSON(http.StatusOK, res)
}
