package bancos

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func controlDePrueba() ControlPresupuestario {
	return ControlPresupuestario{
		Desde: "2026-01", Hasta: "2026-03", AgruparPor: "gerencia",
		UmbralAlertaPct: "80", UmbralCriticoPct: "100",
		Meses: []SaludMes{{}, {}, {}},
		Filas: []FilaControl{
			{Gerencia: "Operación", Movs: 12, Presupuesto: "3000000", Gasto: "2400000",
				GastoComparable: "2400000", Disponible: "600000", ConsumidoPct: "80",
				Estado: "ALERTA", MesesConPresupuesto: 3},
			{Gerencia: "Administración", Movs: 4, Presupuesto: "1000000", Gasto: "1500000",
				GastoComparable: "1500000", Disponible: "-500000", ConsumidoPct: "150",
				Estado: "EXCEDIDO", MesesConPresupuesto: 3},
			{Gerencia: "Comercial", Movs: 7, Gasto: "900000", Estado: "SIN_PRESUPUESTO"},
		},
		SinAsignar: "250000", SinAsignarMovs: 3,
		Aviso: "Febrero está clasificado al 40 %: las áreas se leen con menos gasto del que tuvieron.",
	}
}

func metaDeControl() MetaReporte {
	return MetaReporte{Empresa: "Valle de Paz", Titulo: "Control presupuestario",
		Periodo: "Enero 2026 a Marzo 2026", GeneradoPor: "Ana", GeneradoEn: time.Now()}
}

// El filtro del archivo tiene que cortar igual que el de la pantalla: si no, el gerente baja un
// .xlsx con filas que no estaba mirando y lo lleva así a la reunión.
func TestFiltroDelExportCortaIgualQueLaPantalla(t *testing.T) {
	filas := controlDePrueba().Filas
	casos := []struct {
		nombre, busca, estado string
		quiere                []string
	}{
		{"sin filtro", "", "", []string{"Operación", "Administración", "Comercial"}},
		{"texto sin tildes ni mayúsculas", "OPERACION", "", []string{"Operación"}},
		{"texto parcial", "min", "", []string{"Administración"}},
		{"por estado", "", "EXCEDIDO", []string{"Administración"}},
		{"texto y estado a la vez", "a", "SIN_PRESUPUESTO", []string{"Comercial"}},
		{"nada coincide", "zzz", "", nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			got := filtrarFilasControl(filas, "gerencia", c.busca, c.estado)
			if len(got) != len(c.quiere) {
				t.Fatalf("%d filas, se esperaban %d", len(got), len(c.quiere))
			}
			for i, n := range c.quiere {
				if got[i].Gerencia != n {
					t.Errorf("fila %d: %q, se esperaba %q", i, got[i].Gerencia, n)
				}
			}
		})
	}
}

// El gasto sin dueño no se reparte ni se filtra: entra al pie cuando se baja la tabla completa, y
// se queda afuera cuando hay un filtro puesto, donde parecería una gerencia más de las buscadas.
func TestGastoSinAsignarSoloViajaSinFiltro(t *testing.T) {
	res := controlDePrueba()
	hoja := hojaControl(metaDeControl(), res, res.Filas, true)
	if n := len(hoja.Filas); n != 4 {
		t.Fatalf("con la tabla completa se esperaban 4 filas (3 gerencias + sin asignar), hubo %d", n)
	}
	ultima, _ := hoja.Filas[3].Valores[0].(string)
	if !strings.Contains(strings.ToLower(ultima), "sin gerencia") {
		t.Errorf("la última fila debía ser la del gasto sin atribuir, fue %q", ultima)
	}
	conFiltro := filtrarFilasControl(res.Filas, "gerencia", "operacion", "")
	hoja2 := hojaControl(metaDeControl(), res, conFiltro, false)
	if n := len(hoja2.Filas); n != 1 {
		t.Fatalf("con filtro se esperaba 1 fila y ninguna de «sin asignar», hubo %d", n)
	}
}

// El cierre de la hoja suma TODA columna numérica. Sumar los porcentajes de consumo de ocho
// gerencias, o sus meses con presupuesto, da un número que no significa nada y que alguien va a
// leer como si significara algo.
func TestConsumidoYCoberturaNoSeSumanAlPie(t *testing.T) {
	res := controlDePrueba()
	hoja := hojaControl(metaDeControl(), res, res.Filas, true)
	for _, c := range hoja.Cols {
		if c.Titulo == "Consumido" || c.Titulo == "Meses con presupuesto" {
			if esColumnaNumerica(c.Tipo) {
				t.Errorf("la columna %q es de tipo %q y el pie la sumaría", c.Titulo, c.Tipo)
			}
		}
	}
	if !esColumnaNumerica("monto") {
		t.Fatal("la prueba no mide nada si esColumnaNumerica dejó de reconocer los montos")
	}
}

// Sin presupuesto cargado, «3 de 3 meses» sería mentira: la cobertura se muestra como «—», igual
// que el consumo.
func TestFilaSinPresupuestoNoDeclaraCobertura(t *testing.T) {
	res := controlDePrueba()
	hoja := hojaControl(metaDeControl(), res, res.Filas, false)
	fila := hoja.Filas[2].Valores // Comercial, sin presupuesto
	if fila[6] != "—" {
		t.Errorf("consumido: %v, se esperaba «—»", fila[6])
	}
	if fila[8] != "—" {
		t.Errorf("cobertura: %v, se esperaba «—»", fila[8])
	}
	if fila[7] != "Sin presupuesto" {
		t.Errorf("estado: %v", fila[7])
	}
	if hoja.Filas[0].Valores[6] != "80 %" {
		t.Errorf("con presupuesto el consumo debía salir con su signo: %v", hoja.Filas[0].Valores[6])
	}
	if hoja.Filas[0].Valores[8] != "3 de 3" {
		t.Errorf("cobertura de la primera fila: %v", hoja.Filas[0].Valores[8])
	}
}

// Un .xlsx se abre semanas después y sin la pantalla al lado. El criterio del semáforo y la
// advertencia de confiabilidad tienen que viajar DENTRO del archivo.
func TestElLibroLlevaElCriterioYLaAdvertencia(t *testing.T) {
	res := controlDePrueba()
	avisos := []string{
		"Criterio del semáforo: «Próximo al límite» desde el 80 % de consumo, «Presupuesto excedido» desde el 100 %.",
		res.Aviso,
	}
	meta := metaDeControl()
	meta.Avisos = avisos
	buf, err := ConstruirLibro([]HojaReporte{hojaControl(meta, res, res.Filas, true)})
	if err != nil {
		t.Fatalf("ConstruirLibro: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(buf))
	if err != nil {
		t.Fatalf("abrir el libro: %v", err)
	}
	defer func() { _ = f.Close() }()
	filas, err := f.GetRows("Control")
	if err != nil {
		t.Fatalf("leer la hoja: %v", err)
	}
	todo := ""
	for _, r := range filas {
		todo += strings.Join(r, " ") + "\n"
	}
	for _, quiere := range []string{"desde el 80 %", "desde el 100 %", "clasificado al 40 %", "Operación", "Administración"} {
		if !strings.Contains(todo, quiere) {
			t.Errorf("el archivo no trae %q", quiere)
		}
	}
}

// Las etiquetas de estado existen dos veces: acá y en la pantalla. Esta prueba lee el archivo de
// la pantalla y compara, para que cambiar una sin la otra no pase callado —que es como el gerente
// y el jefe de área terminan discutiendo la misma fila con dos palabras distintas—.
func TestEtiquetasDeEstadoCoincidenConLaPantalla(t *testing.T) {
	const ruta = "../../../frontend/src/features/bancos/presupuestoTextos.ts"
	b, err := os.ReadFile(ruta)
	if err != nil {
		t.Skipf("no está el frontend en este árbol (%v): la comparación se salta", err)
	}
	bloque := string(b)
	if i := strings.Index(bloque, "ETIQUETA_ESTADO_CORTA"); i > 0 {
		bloque = bloque[:i] // solo la lista larga, que es la que usa el archivo
	}
	re := regexp.MustCompile(`(\w+):\s*"([^"]+)"`)
	enLaPantalla := map[string]string{}
	for _, m := range re.FindAllStringSubmatch(bloque, -1) {
		enLaPantalla[m[1]] = m[2]
	}
	if len(enLaPantalla) == 0 {
		t.Fatal("no se pudo leer ninguna etiqueta del archivo de la pantalla: la prueba no mide nada")
	}
	for codigo, enElArchivo := range etiquetaEstadoPresupuesto {
		pantalla, ok := enLaPantalla[codigo]
		if !ok {
			t.Errorf("%s no está en la pantalla", codigo)
			continue
		}
		if pantalla != enElArchivo {
			t.Errorf("%s: la pantalla dice %q y el .xlsx %q", codigo, pantalla, enElArchivo)
		}
	}
}

// El pie del reporte decía «TOTAL · 5 movimiento(s)» con 2.318 movimientos en la columna de al
// lado: contaba FILAS y las llamaba movimientos. En el estado de cuenta cada fila sí es un
// movimiento —por eso ese sigue siendo el valor por defecto—, pero acá cada fila es una gerencia.
func TestElTotalNombraLoQueEsCadaFila(t *testing.T) {
	res := controlDePrueba()
	hoja := hojaControl(metaDeControl(), res, res.Filas, true)
	if hoja.UnidadDeFila != "gerencia" {
		t.Fatalf("UnidadDeFila: %q, se esperaba «gerencia»", hoja.UnidadDeFila)
	}
	texto := textoDelLibro(t, []HojaReporte{hoja}, "Control")
	if !strings.Contains(texto, "4 gerencia(s)") {
		t.Errorf("el pie no nombra las gerencias; dice: %s", lineaDelTotal(texto))
	}
	if strings.Contains(texto, "movimiento(s)") {
		t.Errorf("el pie sigue diciendo movimientos: %s", lineaDelTotal(texto))
	}
	// Sin la palabra, el motor tiene que seguir diciendo lo de siempre: los reportes que ya
	// existen (movimientos, cuadre) no cambian de texto por este agregado.
	hoja.UnidadDeFila = ""
	if viejo := textoDelLibro(t, []HojaReporte{hoja}, "Control"); !strings.Contains(viejo, "movimiento(s)") {
		t.Errorf("sin UnidadDeFila el pie debía seguir diciendo «movimiento(s)»: %s", lineaDelTotal(viejo))
	}
}

// Dos renglones casi homónimos en un archivo que se abre sin la pantalla al lado se leen como si
// fueran el mismo: «Departamentos sin gerencia asignada» son departamentos reales con su
// presupuesto, y el gasto sin dueño no es ninguno de ellos.
func TestLaFilaSinDuenoNoSeConfundeConLosDepartamentosSinGerencia(t *testing.T) {
	res := controlDePrueba()
	res.Filas = append(res.Filas, FilaControl{
		Gerencia: "Departamentos sin gerencia asignada", Movs: 9, Gasto: "100000",
		Estado: "SIN_PRESUPUESTO",
	})
	hoja := hojaControl(metaDeControl(), res, res.Filas, true)
	ultima, _ := hoja.Filas[len(hoja.Filas)-1].Valores[0].(string)
	if ultima != "Gasto sin gerencia" {
		t.Fatalf("la fila del gasto sin dueño se llama %q", ultima)
	}
	for i, f := range hoja.Filas[:len(hoja.Filas)-1] {
		if n, _ := f.Valores[0].(string); n == ultima {
			t.Errorf("la fila %d tiene el mismo nombre que la del gasto sin dueño: %q", i, n)
		}
	}
}

func textoDelLibro(t *testing.T, hojas []HojaReporte, nombre string) string {
	t.Helper()
	buf, err := ConstruirLibro(hojas)
	if err != nil {
		t.Fatalf("ConstruirLibro: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(buf))
	if err != nil {
		t.Fatalf("abrir el libro: %v", err)
	}
	defer func() { _ = f.Close() }()
	filas, err := f.GetRows(nombre)
	if err != nil {
		t.Fatalf("leer la hoja: %v", err)
	}
	var sb strings.Builder
	for _, r := range filas {
		sb.WriteString(strings.Join(r, " | ") + "\n")
	}
	return sb.String()
}

func lineaDelTotal(texto string) string {
	for _, l := range strings.Split(texto, "\n") {
		if strings.HasPrefix(l, "TOTAL") {
			return l
		}
	}
	return "(sin fila de total)"
}
