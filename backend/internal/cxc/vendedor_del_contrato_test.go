package cxc

import "testing"

// EL VENDEDOR DEL CONTRATO (mig 0148).
//
// La Jefatura pidió el 23-dic-2026 medir al vendedor y avisó que «el reporte maestro ya trae el
// vendedor». Resultó literal: la columna `vendedor` viene en el archivo real desde el principio,
// en la posición 15, y el importador la leía y la tiraba —el mismo silencio que tuvo el gestor
// hasta la mig 0131, cuando 12.231 contratos entraron sin dueño—.
//
// Estas pruebas cuidan la entrada del dato. La MEDICIÓN —qué se le exige a un vendedor— es una
// decisión de negocio que todavía no está tomada, y no se inventa acá.

func TestElArchivoRealTraeLaColumnaDelVendedor(t *testing.T) {
	cols, _ := columnasContrato(Grid{encabezadoDelOrigen})
	if cols == nil {
		t.Fatal("no se reconoció el encabezado del archivo real")
	}
	if cols["vendedor"] < 0 {
		t.Fatal("la columna «vendedor» del archivo real no se reconoció: el dato entra vacío")
	}
}

// Los nombres con que distintas exportaciones llaman a lo mismo. Un alias que no calza no falla:
// deja la columna vacía y nadie se entera.
func TestElVendedorSeReconoceConSusOtrosNombres(t *testing.T) {
	for _, encabezado := range []string{"vendedor", "Vendedor", "asesor", "ASESOR DE VENTAS", "ejecutivo"} {
		cols, _ := columnasContrato(Grid{{"Contrato", "nombre", "documento", encabezado}})
		if cols == nil {
			t.Errorf("con %q no se reconoció el encabezado", encabezado)
			continue
		}
		if cols["vendedor"] != 3 {
			t.Errorf("%q no se leyó como vendedor (quedó en %d)", encabezado, cols["vendedor"])
		}
	}
}

// Un archivo SIN la columna no es un error: hasta que llegue el reporte actualizado, los
// contratos entran sin vendedor y eso es lo correcto. Lo que no puede pasar es que la fila caiga
// en cuarentena por un dato que nadie prometió.
func TestUnArchivoSinVendedorNoRompeNada(t *testing.T) {
	cols, _ := columnasContrato(Grid{{"Contrato", "nombre", "documento", "Gestor"}})
	if cols == nil {
		t.Fatal("un archivo sin columna de vendedor dejó de reconocerse")
	}
	// columnasContrato marca las ausentes con -1, y celda(fila, -1) devuelve "": el contrato
	// entra con el vendedor vacío en vez de tomar por vendedor lo que haya en la columna 0.
	if i := cols["vendedor"]; i >= 0 {
		t.Errorf("se inventó una columna de vendedor en %d donde el archivo no la trae", i)
	}
}
