package rbac

// Cargar el presupuesto tiene permiso propio (mig 0138).
//
// Lo que se prueba acá no es que el permiso exista —eso lo diría cualquier constante— sino que
// `bancos.ajustes` YA NO ABRE la escritura del presupuesto. Esa era la trampa: su etiqueta decía
// «Tolerancia de traslado y parámetros» mientras dejaba reescribir y borrar el presupuesto del
// año de toda la empresa, así que quien repartía accesos no podía saber lo que estaba dando.
//
// Se lee el ROUTER y no una lista escrita acá, por la misma razón que `catalogo_router_test.go`:
// la única fuente de verdad de qué abre un permiso son las rutas que lo piden.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rutasConPermiso devuelve las líneas del router que exigen ese permiso.
func rutasConPermiso(t *testing.T, permiso string) []string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "server", "router.go"))
	if err != nil {
		t.Fatalf("no se pudo leer el router: %v", err)
	}
	var out []string
	for _, linea := range strings.Split(string(src), "\n") {
		if !strings.Contains(linea, `P("`+permiso+`")`) {
			continue
		}
		if m := regexp.MustCompile(`"(/[^"]*)"`).FindStringSubmatch(linea); m != nil {
			metodo := "?"
			if mm := regexp.MustCompile(`scoped\.([A-Z]+)\(`).FindStringSubmatch(linea); mm != nil {
				metodo = mm[1]
			}
			out = append(out, metodo+" "+m[1])
		}
	}
	return out
}

func TestCargarPresupuestoEstaEnElCatalogo(t *testing.T) {
	var hallado *PermisoDef
	for i := range Catalogo {
		if Catalogo[i].Codigo == "bancos.cargar_presupuesto" {
			hallado = &Catalogo[i]
		}
	}
	if hallado == nil {
		t.Fatal("el permiso no está en el catálogo: la matriz de Seguridad se dibuja desde acá, así que no habría check que tildar")
	}
	if hallado.Modulo != "Presupuestos" {
		t.Errorf("va en el grupo Presupuestos junto a lo que gobierna, no en %q", hallado.Modulo)
	}
	// Declarar cuánto puede gastar cada área durante un año es una política sobre toda la
	// empresa, del mismo tamaño que la política de caja o los parámetros de CxP.
	if !hallado.Critico {
		t.Error("cargar el presupuesto tiene que marcarse como crítico")
	}
}

// LA PRUEBA QUE IMPORTA: el permiso de la tolerancia dejó de abrir el presupuesto.
func TestAjustesYaNoAbreElPresupuesto(t *testing.T) {
	for _, ruta := range rutasConPermiso(t, "bancos.ajustes") {
		if strings.Contains(ruta, "presupuesto") {
			t.Errorf("«%s» sigue colgando de bancos.ajustes, cuya etiqueta habla de la tolerancia de traslado", ruta)
		}
	}
}

func TestAjustesSoloCubreLaTolerancia(t *testing.T) {
	rutas := rutasConPermiso(t, "bancos.ajustes")
	if len(rutas) == 0 {
		t.Fatal("bancos.ajustes no protege ninguna ruta: o se quedó sin uso o la lectura del router se rompió")
	}
	for _, r := range rutas {
		if !strings.Contains(r, "tolerancia") {
			t.Errorf("bancos.ajustes abre «%s», que su etiqueta no nombra", r)
		}
	}
}

func TestLaEscrituraDelPresupuestoVaConSuPermiso(t *testing.T) {
	rutas := rutasConPermiso(t, "bancos.cargar_presupuesto")
	// Las cinco: gasto por mes, gasto por rango, borrar gasto, meta de ingreso y borrar meta.
	if len(rutas) != 5 {
		t.Errorf("se esperaban 5 rutas de escritura de presupuesto, hay %d: %v", len(rutas), rutas)
	}
	for _, r := range rutas {
		if !strings.Contains(r, "presupuesto") {
			t.Errorf("«%s» no es escritura de presupuesto y pide el permiso de cargarlo", r)
		}
		if strings.HasPrefix(r, "GET ") {
			t.Errorf("«%s» es de lectura: leer el presupuesto va con bancos.ver_control", r)
		}
	}
}

// Leer el presupuesto NO depende de poder cargarlo: un gerente que solo mira no tiene por qué
// recibir el poder de reescribirlo.
func TestLeerElPresupuestoSigueSiendoOtroPermiso(t *testing.T) {
	for _, r := range rutasConPermiso(t, "bancos.ver_control") {
		if !strings.HasPrefix(r, "GET ") {
			t.Errorf("«%s» escribe y va con el permiso de LEER el control", r)
		}
	}
}
