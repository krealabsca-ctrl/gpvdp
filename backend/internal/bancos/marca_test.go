package bancos

// La marca por empresa (mig 0126, 18-nov-2026).
//
// LO QUE MÁS IMPORTA ACÁ NO ES EL COLOR: es que el logotipo es un archivo que sube una persona y
// se sirve desde el mismo origen que la aplicación. Un .svg es XML y puede traer `<script>`; si
// se sirve sin candados, un logotipo malicioso ejecuta código con la sesión de quien lo abra.

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gpvdp/erp/internal/auth"
	"go.uber.org/zap"
)

// ponerClaimsDePrueba deja el contexto como lo dejaría el middleware de autenticación.
func ponerClaimsDePrueba(c *gin.Context) {
	auth.SetClaims(c, &auth.Claims{EmpresaID: "e1", Email: "prueba@gpvdp.local"})
}

// ── El color ─────────────────────────────────────────────────────────────────────────────────

func TestElColorDeMarcaAceptaLasFormasQueLaGenteEscribe(t *testing.T) {
	casos := map[string]string{
		"#0F6E4E":     "#0F6E4E",
		"0F6E4E":      "#0F6E4E", // sin almohadilla: se pega sola
		"#0f6e4e":     "#0F6E4E", // minúsculas: se normalizan
		"  #1B4F9C  ": "#1B4F9C",
	}
	for entrada, esperado := range casos {
		got, err := NormalizarColorMarca(entrada)
		if err != nil {
			t.Errorf("%q: err = %v", entrada, err)
			continue
		}
		if got != esperado {
			t.Errorf("%q → %q; se esperaba %q", entrada, got, esperado)
		}
	}
}

// VACÍO ES VÁLIDO: es la forma de QUITAR el color y volver al verde del grupo, no un formulario
// incompleto. Si se rechazara, no habría manera de deshacer un color puesto por error.
func TestElColorVacioQuitaLaMarca(t *testing.T) {
	got, err := NormalizarColorMarca("")
	if err != nil {
		t.Fatalf("err = %v; vacío significa «sin marca propia»", err)
	}
	if got != "" {
		t.Errorf("got = %q", got)
	}
}

func TestUnColorQueNoEsHexSeRechaza(t *testing.T) {
	for _, malo := range []string{"verde", "#GGG", "#12345", "#1234567", "rgb(1,2,3)"} {
		if _, err := NormalizarColorMarca(malo); err != ErrColorMarcaInvalido {
			t.Errorf("%q: err = %v; se esperaba ErrColorMarcaInvalido", malo, err)
		}
	}
}

// ── El archivo ───────────────────────────────────────────────────────────────────────────────

// EL TIPO SALE DEL NOMBRE, no de lo que declare quien sube.
func TestElTipoDelLogoSaleDeLaExtension(t *testing.T) {
	casos := map[string]string{
		"logo.png":  "image/png",
		"logo.PNG":  "image/png", // la caja no importa
		"logo.jpg":  "image/jpeg",
		"logo.jpeg": "image/jpeg",
		"logo.webp": "image/webp",
		"logo.svg":  "image/svg+xml",
	}
	for nombre, esperado := range casos {
		tipo, err := ValidarLogo(nombre, []byte("bytes"))
		if err != nil {
			t.Errorf("%s: err = %v", nombre, err)
			continue
		}
		if tipo != esperado {
			t.Errorf("%s → %s; se esperaba %s", nombre, tipo, esperado)
		}
	}
}

// UN EJECUTABLE DISFRAZADO SE RECHAZA. Es lo que alguien intenta subir a un campo de archivo.
func TestUnArchivoQueNoEsImagenSeRechaza(t *testing.T) {
	for _, nombre := range []string{"virus.exe", "script.js", "logo.html", "sinextension", "logo.gif"} {
		if _, err := ValidarLogo(nombre, []byte("x")); err != ErrLogoTipoInvalido {
			t.Errorf("%s: err = %v; se esperaba ErrLogoTipoInvalido", nombre, err)
		}
	}
}

// EL TOPE SE RESPETA: esto viaja en la base y se sirve en cada carga de la aplicación.
func TestUnLogoDemasiadoGrandeSeRechaza(t *testing.T) {
	if _, err := ValidarLogo("logo.png", make([]byte, LogoMaxBytes+1)); err != ErrLogoMuyGrande {
		t.Errorf("err = %v; se esperaba ErrLogoMuyGrande", err)
	}
	// Y justo en el límite SÍ pasa: un tope que rechaza su propio valor es un tope mal escrito.
	if _, err := ValidarLogo("logo.png", make([]byte, LogoMaxBytes)); err != nil {
		t.Errorf("err = %v; %d bytes exactos tienen que pasar", err, LogoMaxBytes)
	}
}

func TestUnArchivoVacioSeRechaza(t *testing.T) {
	if _, err := ValidarLogo("logo.png", nil); err != ErrLogoVacio {
		t.Errorf("err = %v", err)
	}
}

// ── Los candados del SVG ─────────────────────────────────────────────────────────────────────

func handlerConLogo(t *testing.T, tipo string, contenido []byte) *httptest.ResponseRecorder {
	t.Helper()
	repo := &fakeRepo{logo: LogoDeEmpresa{Contenido: contenido, Tipo: tipo, Nombre: "logo.svg"}}
	h := NewHandler(NewService(repo, nil, zap.NewNop(), false), zap.NewNop())

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/bancos/marca/logo", nil)
	ponerClaimsDePrueba(c)
	h.LogoMarca(c)
	return w
}

// UN SVG SE SIRVE CON LOS TRES CANDADOS.
//
// Si alguno falta, un logotipo con `<script>` adentro ejecuta código en el navegador de quien
// abra esa URL, con su sesión abierta. Es la razón por la que estos encabezados están probados y
// no solo escritos.
func TestElLogoSeSirveConLosCandadosQueLeImpidenEjecutarse(t *testing.T) {
	svgMalicioso := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	w := handlerConLogo(t, "image/svg+xml", svgMalicioso)

	if w.Code != http.StatusOK {
		t.Fatalf("código = %d", w.Code)
	}
	csp := w.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP = %q; sin «default-src 'none'» un SVG abierto en una pestaña ejecuta su script", csp)
	}
	if !strings.Contains(csp, "sandbox") {
		t.Errorf("CSP = %q; falta «sandbox»", csp)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("nosniff = %q; sin esto el navegador puede reinterpretar el tipo declarado",
			w.Header().Get("X-Content-Type-Options"))
	}
	// Y el tipo se declara tal cual se guardó, no adivinado de los bytes.
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Errorf("Content-Type = %q", ct)
	}
}

// SIN LOGOTIPO devuelve 404, que la pantalla resuelve con la insignia del grupo. Es el estado
// normal de una instalación nueva, no una falla.
func TestSinLogotipoDevuelveNoEncontrado(t *testing.T) {
	repo := &fakeRepo{}
	h := NewHandler(NewService(repo, nil, zap.NewNop(), false), zap.NewNop())

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/bancos/marca/logo", nil)
	ponerClaimsDePrueba(c)
	h.LogoMarca(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("código = %d; se esperaba 404", w.Code)
	}
}

// ── El servicio ──────────────────────────────────────────────────────────────────────────────

// UN ARCHIVO RECHAZADO NO LLEGA A LA BASE.
func TestElLogoInvalidoNoSeGuarda(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo, nil, zap.NewNop(), false)

	if _, err := svc.GuardarLogoDeMarca(context.Background(), "e1", "virus.exe",
		[]byte("MZ")); err != ErrLogoTipoInvalido {
		t.Fatalf("err = %v", err)
	}
	if repo.logo.Contenido != nil {
		t.Errorf("se guardó igual: %d bytes", len(repo.logo.Contenido))
	}
}

// Y UN COLOR INVÁLIDO TAMPOCO.
func TestElColorInvalidoNoSeGuarda(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo, nil, zap.NewNop(), false)

	if _, err := svc.GuardarColorDeMarca(context.Background(), "e1", "verde"); err != ErrColorMarcaInvalido {
		t.Fatalf("err = %v", err)
	}
	if repo.colorGuardado != "" {
		t.Errorf("se guardó %q", repo.colorGuardado)
	}
}

// QUITAR EL LOGO lo deja sin nada, para volver a la insignia del grupo.
func TestQuitarElLogoLoBorra(t *testing.T) {
	repo := &fakeRepo{logo: LogoDeEmpresa{Contenido: []byte("png"), Tipo: "image/png"}}
	svc := NewService(repo, nil, zap.NewNop(), false)

	m, err := svc.QuitarLogoDeMarca(context.Background(), "e1")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if repo.logo.Contenido != nil || m.TieneLogo {
		t.Errorf("quedó logotipo: %+v", m)
	}
}

// El multipart de verdad, con el campo que la pantalla manda.
func TestSubirElLogoLeeElCampoArchivo(t *testing.T) {
	var cuerpo bytes.Buffer
	w := multipart.NewWriter(&cuerpo)
	parte, _ := w.CreateFormFile("archivo", "logo.png")
	_, _ = parte.Write([]byte("\x89PNG\r\n\x1a\n datos"))
	_ = w.Close()

	repo := &fakeRepo{}
	h := NewHandler(NewService(repo, nil, zap.NewNop(), false), zap.NewNop())
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/bancos/marca/logo", &cuerpo)
	c.Request.Header.Set("Content-Type", w.FormDataContentType())
	ponerClaimsDePrueba(c)
	h.SubirLogoMarca(c)

	if rec.Code != http.StatusOK {
		t.Fatalf("código = %d: %s", rec.Code, rec.Body.String())
	}
	if repo.logo.Tipo != "image/png" {
		t.Errorf("tipo guardado = %q", repo.logo.Tipo)
	}
}
