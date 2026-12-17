package cxc

import "testing"

// La columna «Gestor» del archivo de cartera —quién cobra ese contrato— se leía y se tiraba: no
// estaba en `aliasContrato`. Medido sobre el extracto del 7-dic-2026: 3 de 5 contratos traían
// gestor y los 5 entraban sin dueño. La mig 0131 le dio columna; esto exige que llegue.
func TestElGestorDelArchivoSeLee(t *testing.T) {
	t.Parallel()
	enc := []string{"Contrato", "Cliente", "Cuota Servicio", "Modalidad de Cobro", "Gestor"}
	casos := []struct {
		nombre string
		valor  string
		quiero string
	}{
		{"nombre escrito a mano, que es como viene", "Tatiana Yescas", "Tatiana Yescas"},
		{"sin gestor: queda vacío, no inventa", "", ""},
		{"con espacios de más", "  Tatiana Yescas  ", "Tatiana Yescas"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			g := Grid{enc, {"CO26861", "CLIENTE DE PRUEBA", "5000.00", "Mensual", c.valor}}
			filas, err := LeerContratos(Hoja{Valores: g}, ReglasImportacion{})
			if err != nil {
				t.Fatalf("LeerContratos: %v", err)
			}
			if filas[0].GestorOrigen != c.quiero {
				t.Errorf("gestor = %q, se esperaba %q", filas[0].GestorOrigen, c.quiero)
			}
		})
	}
}

// Los alias que se escriben con tilde o con guion bajo NO pueden calzar nunca, porque el
// encabezado se normaliza antes de buscarlo. Ya pasó con quince alias muertos en esta misma
// tabla; que no vuelva a pasar con los del gestor.
func TestLosAliasDelGestorEstanNormalizados(t *testing.T) {
	t.Parallel()
	for _, a := range aliasContrato["gestor"] {
		if a != normalizarEncabezado(a) {
			t.Errorf("el alias %q no calza nunca: normalizado es %q", a, normalizarEncabezado(a))
		}
	}
}
