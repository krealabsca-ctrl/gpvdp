package cxc

import "testing"

// El sistema de origen exporta algunas columnas envueltas como fórmula de Excel —`="03784787"`—
// para que Excel no se coma el cero de la izquierda. Si el envoltorio no se quita, el dato se
// guarda CON el signo igual y las comillas.
//
// Se descubrió el 11-12-2026 subiendo el archivo real por la pantalla de Importar: las 22
// referencias de pago quedaron como `="2026121115283001159597548"`. Una referencia así no
// aparece cuando alguien busca el número, que es justo para lo que sirve.
func TestDesenvolverFormulaDeExcel(t *testing.T) {
	t.Parallel()
	casos := []struct{ crudo, quiero string }{
		// Lo que mandan los archivos reales.
		{`="03784787"`, "03784787"},                                   // cédula con cero a la izquierda
		{`="2026121115283001159597548"`, "2026121115283001159597548"}, // referencia SINPE
		{`= "123"`, `= "123"`},                                        // con espacio tras el igual: no es el patrón
		{`=""`, ""},
		// Lo que NO se toca.
		{"03784787", "03784787"},
		{"CO26865", "CO26865"},
		{"", ""},
		{`="sin cierre`, `="sin cierre`},
		{`"entrecomillado"`, `"entrecomillado"`},
		{"=SUMA(A1:A2)", "=SUMA(A1:A2)"},
	}
	for _, c := range casos {
		if got := desenvolverFormula(c.crudo); got != c.quiero {
			t.Errorf("desenvolverFormula(%q) = %q, se esperaba %q", c.crudo, got, c.quiero)
		}
	}
}

// El arreglo vive en `celda`, que es el único paso por el que entran las dos importaciones.
// Estas dos pruebas son las que lo exigen: si alguien lo mueve a un lector, la otra falla.
func TestCobrosDesenvuelvenReferenciaYCedula(t *testing.T) {
	t.Parallel()
	g := Grid{
		{"Cédula Cliente", "Contrato", "Consecutivo", "Valor", "Fecha de Pago", "Pago Referencia", "Concepto"},
		{`="03784787"`, "CO24226", "28839", "4700.00", "11-12-2026", `="2026121115283001161881297"`,
			"PAGO TOTAL - M/OCTUBRE - MEMORIAL 24/74700.00"},
	}
	filas, err := LeerCobros(Hoja{Valores: g}, ReglasCobros{})
	if err != nil {
		t.Fatalf("LeerCobros: %v", err)
	}
	f := filas[0]
	if f.Documento != "03784787" {
		t.Errorf("documento = %q, se esperaba 03784787 (con su cero a la izquierda y sin envoltorio)", f.Documento)
	}
	if f.Referencia != "2026121115283001161881297" {
		t.Errorf("referencia = %q, se esperaba el número pelado", f.Referencia)
	}
	// Y el período se sigue leyendo bien con el monto pegado al nombre del plan.
	if len(f.Aplicaciones) != 1 || f.Aplicaciones[0].Periodo != "2026-10" ||
		f.Aplicaciones[0].Monto.StringFixed(2) != "4700.00" {
		t.Errorf("aplicaciones = %+v, se esperaba 2026-10 por 4700.00", f.Aplicaciones)
	}
	if f.EnCuarentena() {
		t.Errorf("la fila quedó marcada sin motivo: %v", f.Motivos)
	}
}

func TestCarteraDesenvuelveDocumentoYContrato(t *testing.T) {
	t.Parallel()
	g := Grid{
		{"Contrato", "Cliente", "Documento", "Cuota Servicio", "Modalidad de Cobro", "Forma de Pago", "Contrato Fecha Primer Cobro"},
		{`="CO26865"`, "CLIENTE DE PRUEBA", `="03784787"`, "5000.00", "Mensual", "Débito Automático", "7/12/2026"},
	}
	filas, err := LeerContratos(Hoja{Valores: g}, ReglasImportacion{})
	if err != nil {
		t.Fatalf("LeerContratos: %v", err)
	}
	if filas[0].Numero != "CO26865" {
		t.Errorf("contrato = %q, se esperaba CO26865; con el envoltorio no empata con la cartera", filas[0].Numero)
	}
	if filas[0].Documento != "03784787" {
		t.Errorf("documento = %q, se esperaba 03784787", filas[0].Documento)
	}
}
