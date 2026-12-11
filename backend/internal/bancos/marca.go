package bancos

// La marca de cada empresa: su color y su logotipo (mig 0126).
//
// ── POR QUÉ EXISTE ───────────────────────────────────────────────────────────────────────────
//
// El «tema por empresa» decidía el color leyendo el NOMBRE en el frontend —tres colores escritos
// a mano para tres empresas conocidas— y una empresa nueva caía al verde de Valle de Paz. El
// logotipo era un SVG en código, el mismo para las tres. Poner una empresa con su marca exigía un
// programador.
//
// ── EL SVG ES EL CASO DELICADO ───────────────────────────────────────────────────────────────
//
// Un .svg es XML y puede traer `<script>` adentro. Servido desde el mismo origen que la
// aplicación, un logo malicioso ejecutaría código con la sesión de quien lo abra. Se acepta igual
// —casi todo logotipo de marca viene en SVG y rechazarlo obligaría a degradar la calidad— pero
// con tres candados, los tres necesarios:
//
//  1. se dibuja SIEMPRE dentro de un <img>, que no ejecuta scripts;
//  2. la respuesta lleva `Content-Security-Policy: default-src 'none'`, por si alguien abre la
//     URL directamente en una pestaña;
//  3. y `X-Content-Type-Options: nosniff`, para que el navegador no reinterprete el tipo.
//
// Quitar cualquiera de los tres deja el agujero abierto, así que están probados.

import (
	"errors"
	"regexp"
	"strings"
)

// LogoMaxBytes: 512 KB. Un PNG de 512 px pesa unos 50 KB, así que sobra para cualquier logotipo
// razonable. El tope existe porque esto viaja en la base y se sirve en cada carga de la
// aplicación: un archivo de 20 MB ahí adentro lo paga cada persona en cada pantalla.
const LogoMaxBytes = 512 * 1024

var (
	ErrColorMarcaInvalido = errors.New("bancos: el color de marca debe venir como #RRGGBB")
	ErrLogoVacio          = errors.New("bancos: el archivo del logotipo llegó vacío")
	ErrLogoMuyGrande      = errors.New("bancos: el logotipo no puede pasar de 512 KB")
	ErrLogoTipoInvalido   = errors.New("bancos: el logotipo tiene que ser PNG, JPG, WEBP o SVG")
	ErrSinLogo            = errors.New("bancos: esta empresa no tiene logotipo cargado")
)

// tiposDeLogo: los que el navegador dibuja en un <img> sin plugins.
//
// GIF queda afuera a propósito: un logotipo animado en la barra de todas las pantallas distrae
// todo el día, y nadie lo pide como marca.
var tiposDeLogo = map[string]string{
	"image/png":     ".png",
	"image/jpeg":    ".jpg",
	"image/webp":    ".webp",
	"image/svg+xml": ".svg",
}

var reHex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// MarcaDeEmpresa es lo que la pantalla necesita para pintarse.
type MarcaDeEmpresa struct {
	EmpresaID string `json:"empresa_id"`
	Empresa   string `json:"empresa"`
	// ColorMarca vacío = sin marca propia; la aplicación usa el verde del grupo.
	ColorMarca string `json:"color_marca"`
	TieneLogo  bool   `json:"tiene_logo"`
	LogoNombre string `json:"logo_nombre,omitempty"`
	LogoTipo   string `json:"logo_tipo,omitempty"`
	// ActualizadaEn sirve para romper la caché del navegador: el logotipo se pide por una URL
	// fija, así que sin esto un cambio de logo no se vería hasta vaciar la caché.
	ActualizadaEn string `json:"actualizada_en,omitempty"`
}

// LogoDeEmpresa son los bytes y su tipo, para servirlos.
type LogoDeEmpresa struct {
	Contenido []byte
	Tipo      string
	Nombre    string
}

// NormalizarColorMarca acepta «#RRGGBB» (con o sin #, en cualquier caja) y lo deja en mayúsculas.
//
// Vacío es válido y significa «sin marca propia»: es la forma de QUITAR el color y volver al
// verde del grupo, no un formulario incompleto.
func NormalizarColorMarca(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if !strings.HasPrefix(v, "#") {
		v = "#" + v
	}
	if !reHex.MatchString(v) {
		return "", ErrColorMarcaInvalido
	}
	return strings.ToUpper(v), nil
}

// ValidarLogo comprueba tipo y tamaño antes de que los bytes lleguen a la base.
//
// El tipo se toma del nombre del archivo y NO de lo que declara el navegador: el `Content-Type`
// de un multipart lo pone quien sube, así que creerle sería dejar que cualquiera declare
// «image/png» sobre lo que quiera.
func ValidarLogo(nombre string, contenido []byte) (string, error) {
	if len(contenido) == 0 {
		return "", ErrLogoVacio
	}
	if len(contenido) > LogoMaxBytes {
		return "", ErrLogoMuyGrande
	}
	ext := strings.ToLower(nombre)
	if i := strings.LastIndex(ext, "."); i >= 0 {
		ext = ext[i:]
	} else {
		ext = ""
	}
	for tipo, e := range tiposDeLogo {
		if e == ext || (ext == ".jpeg" && tipo == "image/jpeg") {
			return tipo, nil
		}
	}
	return "", ErrLogoTipoInvalido
}
