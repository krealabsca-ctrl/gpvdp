package cxc

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// huerfanoDe registra un cobro que llegó con un número de contrato que la cartera no tiene.
func huerfanoDe(t *testing.T, repo *pgRepository, empresaID, numero, fecha, monto string) {
	t.Helper()
	if _, err := repo.pool.Exec(context.Background(),
		`INSERT INTO cobro_cxc (empresa_id, contrato_id, contrato_origen, fecha_pago, monto)
		 VALUES ($1::uuid, NULL, $2, $3::date, $4::numeric)`,
		empresaID, numero, fecha, monto); err != nil {
		t.Fatalf("cobro huérfano %s: %v", numero, err)
	}
}

func TestElDineroSinDuenoSeAgrupaPorContratoYNoPorCobro(t *testing.T) {
	// POR QUÉ IMPORTA: la bandeja mostraba 660 líneas sueltas donde había 273 contratos. Nadie
	// trabaja 660 líneas de una en una, y además ninguna se puede identificar: el contrato al
	// que habría que enlazarlas no existe.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "V")

	// La cartera viva: CO100 y CO102. Deja un hueco en CO101.
	ventaDe(t, repo, empresaID, vend, "V", "CO100", "2026-01-10", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "V", "CO102", "2026-01-10", "5000", "Pago en Oficina", canal)

	// Tres cobros del mismo contrato ausente, en tres meses.
	huerfanoDe(t, repo, empresaID, "CO101", "2026-01-20", "5000")
	huerfanoDe(t, repo, empresaID, "CO101", "2026-02-20", "5000")
	huerfanoDe(t, repo, empresaID, "CO101", "2026-03-20", "4000")

	d, err := repo.DiagnosticarSinIdentificar(ctx, empresaID)
	if err != nil {
		t.Fatalf("diagnosticar: %v", err)
	}
	if d.Cobros != 3 {
		t.Errorf("entraron 3 cobros; dio %d", d.Cobros)
	}
	if d.Contratos != 1 {
		t.Errorf("pero son de UN contrato; dio %d", d.Contratos)
	}
	if !d.Monto.Equal(decimal.RequireFromString("14000")) {
		t.Errorf("el monto es la suma de los tres: ₡14.000; dio %s", d.Monto)
	}
	if len(d.Contratos_) != 1 {
		t.Fatalf("la lista trae un contrato; trae %d", len(d.Contratos_))
	}
	c := d.Contratos_[0]
	if c.Desde != "2026-01-20" || c.Hasta != "2026-03-20" {
		t.Errorf("entre qué fechas pagó dice cuándo se fue: dio %s a %s", c.Desde, c.Hasta)
	}
	if c.Cobros != 3 {
		t.Errorf("el contrato trae sus 3 cobros; dio %d", c.Cobros)
	}
}

func TestUnHuecoEnLaNumeracionSeDistingueDeUnNumeroAjeno(t *testing.T) {
	// LA EVIDENCIA. La Jefatura planteó que son «contratos que se inactivaron, y en los nuevos
	// listados no aparecieron debido a eso». Cuando el contrato ya no existe, la única señal que
	// queda es DÓNDE CAE SU NÚMERO: dentro del rango de la cartera viva significa que existió;
	// con sus dos vecinos vivos, es un hueco en una numeración continua y deja de ser conjetura.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "V")

	ventaDe(t, repo, empresaID, vend, "V", "CO200", "2026-01-10", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "V", "CO202", "2026-01-10", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "V", "CO280", "2026-01-10", "5000", "Pago en Oficina", canal)

	huerfanoDe(t, repo, empresaID, "CO201", "2026-02-10", "5000") // hueco: vecinos 200 y 202
	huerfanoDe(t, repo, empresaID, "CO250", "2026-02-10", "5000") // dentro del rango, sin vecinos
	huerfanoDe(t, repo, empresaID, "CO9999", "2026-02-10", "5000")

	d, err := repo.DiagnosticarSinIdentificar(ctx, empresaID)
	if err != nil {
		t.Fatalf("diagnosticar: %v", err)
	}
	if len(d.Series) != 1 || d.Series[0].Desde != "200" || d.Series[0].Hasta != "280" {
		t.Errorf("la cartera tiene una serie CO de 200 a 280; dio %+v", d.Series)
	}
	if d.ConVecinosVivos != 1 {
		t.Errorf("solo CO201 es un hueco con sus dos vecinos vivos; dio %d", d.ConVecinosVivos)
	}

	causas := map[string]string{}
	vecinos := map[string]bool{}
	for _, c := range d.Contratos_ {
		causas[c.Numero] = c.Causa
		vecinos[c.Numero] = c.VecinosVivos
	}
	if !vecinos["CO201"] {
		t.Error("CO201 tiene vivos a CO200 y CO202: es un hueco en la numeración")
	}
	if vecinos["CO250"] {
		t.Error("CO250 no tiene vecinos contiguos vivos y no debe marcarse como hueco")
	}
	if vecinos["CO9999"] {
		t.Error("CO9999 está fuera de la cartera entera")
	}
	if causas["CO201"] != CausaSalioDeLaCartera {
		t.Errorf("CO201 cae dentro del rango: salió de la cartera; dio %s", causas["CO201"])
	}
	if causas["CO250"] != CausaSalioDeLaCartera {
		t.Errorf("CO250 también cae dentro del rango; dio %s", causas["CO250"])
	}
	if causas["CO9999"] != CausaAjenaALaCartera {
		t.Errorf("CO9999 cae FUERA del rango: no es de esta cartera; dio %s", causas["CO9999"])
	}

	// Y el agrupado cuenta lo mismo que las filas.
	porCausa := map[string]GrupoSinDueno{}
	for _, g := range d.Grupos {
		porCausa[g.Causa] = g
	}
	if porCausa[CausaSalioDeLaCartera].Contratos != 2 {
		t.Errorf("dos salieron de la cartera; dio %d", porCausa[CausaSalioDeLaCartera].Contratos)
	}
	if porCausa[CausaAjenaALaCartera].Contratos != 1 {
		t.Errorf("uno es ajeno; dio %d", porCausa[CausaAjenaALaCartera].Contratos)
	}
}

func TestSinDineroHuerfanoElDiagnosticoNoInventaGrupos(t *testing.T) {
	// Una cartera sana no debe producir una pantalla con secciones vacías que parezcan un
	// problema. Cero es cero y se dice en blanco, no con grupos de monto 0.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "V")
	c := ventaDe(t, repo, empresaID, vend, "V", "CO400", "2026-01-10", "5000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, c, "2026-01-20", "5000")

	d, err := repo.DiagnosticarSinIdentificar(ctx, empresaID)
	if err != nil {
		t.Fatalf("diagnosticar: %v", err)
	}
	if d.Cobros != 0 || d.Contratos != 0 || len(d.Grupos) != 0 || len(d.Contratos_) != 0 {
		t.Errorf("sin huérfanos no hay nada que mostrar; dio %d cobros, %d contratos, %d grupos",
			d.Cobros, d.Contratos, len(d.Grupos))
	}
	if !d.Monto.IsZero() {
		t.Errorf("y el monto es cero; dio %s", d.Monto)
	}
}

func TestElDineroSinDuenoDeUnaEmpresaNoSeVeDesdeOtra(t *testing.T) {
	// La regla de siempre: los datos de una empresa no se ven desde otra. Un número de contrato
	// repetido entre empresas es normal, así que la consulta tiene que filtrar por empresa en
	// los cobros Y en la cartera con la que los compara.
	repo, empresaA := baseConCategorias(t)
	ctx := context.Background()
	const empresaB = "11111111-2222-3333-4444-555555555555"

	huerfanoDe(t, repo, empresaA, "CO500", "2026-02-10", "7000")

	d, err := repo.DiagnosticarSinIdentificar(ctx, empresaB)
	if err != nil {
		t.Fatalf("diagnosticar: %v", err)
	}
	if d.Cobros != 0 || len(d.Contratos_) != 0 {
		t.Errorf("la empresa B no ve el dinero huérfano de la A; dio %d cobros", d.Cobros)
	}
}

func TestCadaSerieSeComparaConLaSuya(t *testing.T) {
	// POR QUÉ IMPORTA. La cartera real tiene DOS numeraciones que no se tocan: CO va de 8137 a
	// 27074 y OP- de 336 a 9201. Con un rango único la comparación daba «130 a 27074» y
	// entonces casi cualquier número caía dentro: la prueba de que el contrato existió perdía
	// toda su fuerza. Un OP-500 tiene que medirse contra la serie OP, no contra la CO.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "V")

	ventaDe(t, repo, empresaID, vend, "V", "CO9000", "2026-01-10", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "V", "CO9500", "2026-01-10", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "V", "OP-100", "2026-01-10", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "V", "OP-200", "2026-01-10", "5000", "Pago en Oficina", canal)

	huerfanoDe(t, repo, empresaID, "OP-150", "2026-02-10", "5000") // dentro de la serie OP
	huerfanoDe(t, repo, empresaID, "OP-900", "2026-02-10", "5000") // fuera de OP, dentro de CO

	d, err := repo.DiagnosticarSinIdentificar(ctx, empresaID)
	if err != nil {
		t.Fatalf("diagnosticar: %v", err)
	}
	causas := map[string]string{}
	for _, c := range d.Contratos_ {
		causas[c.Numero] = c.Causa
	}
	if causas["OP-150"] != CausaSalioDeLaCartera {
		t.Errorf("OP-150 cae dentro de la serie OP (100-200); dio %s", causas["OP-150"])
	}
	if causas["OP-900"] != CausaAjenaALaCartera {
		t.Errorf("OP-900 está fuera de la serie OP; que 900 caiga en el rango de CO no lo "+
			"convierte en un contrato de esta cartera. Dio %s", causas["OP-900"])
	}
	if len(d.Series) != 2 {
		t.Errorf("la cartera tiene dos series, CO y OP-; dio %+v", d.Series)
	}
}

func TestUnCobroSinNumeroNoEsUnContratoQueSalio(t *testing.T) {
	// EL CASO MÁS CARO DE COOPEPROFA: 25 cobros por ₡1.665.000 —el 31 % del dinero sin dueño—
	// llegaron SIN número de contrato, con 25 referencias bancarias distintas. Son 25 pagos de
	// 25 clientes, no un contrato con 25 cuotas.
	//
	// Mezclarlos con los que salieron de la cartera manda a buscar en el lugar equivocado: esto
	// no se resuelve mirando la cartera, se resuelve pidiéndole el dato al origen.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "V")
	ventaDe(t, repo, empresaID, vend, "V", "CO700", "2026-01-10", "5000", "Pago en Oficina", canal)

	huerfanoDe(t, repo, empresaID, "", "2026-02-10", "9000")
	huerfanoDe(t, repo, empresaID, "", "2026-03-10", "8000")

	d, err := repo.DiagnosticarSinIdentificar(ctx, empresaID)
	if err != nil {
		t.Fatalf("diagnosticar: %v", err)
	}
	if len(d.Contratos_) != 1 || d.Contratos_[0].Causa != CausaSinNumero {
		t.Fatalf("un cobro sin número tiene su propia causa; dio %+v", d.Contratos_)
	}
	if d.Contratos_[0].VecinosVivos {
		t.Error("sin número no hay vecinos que mirar")
	}
	if !d.Monto.Equal(decimal.RequireFromString("17000")) {
		t.Errorf("el dinero igual se cuenta: ₡17.000; dio %s", d.Monto)
	}
	// Y no se cuela en el grupo de los que salieron de la cartera, que es donde mandaría a
	// buscar a quien lo trabaje.
	for _, g := range d.Grupos {
		if g.Causa == CausaSalioDeLaCartera {
			t.Errorf("ningún contrato salió de la cartera acá; el grupo trae %d", g.Contratos)
		}
	}
}

func TestElContratoDelBordeNoSeExpulsaPorUno(t *testing.T) {
	// EL CASO QUE LA REGLA DEL RANGO SE COMÍA. En Coopeprofa la serie CO viva empieza en
	// CO8137, y CO8136 —11 cobros por ₡55.000— quedaba clasificado como «no es de esta
	// cartera». Pero la serie empieza en 8137 JUSTAMENTE PORQUE CO8136 se fue: la regla lo
	// expulsaba por la misma razón que lo explica.
	//
	// Tener de vecino inmediato a un contrato vivo es la misma evidencia que estar en medio de
	// dos. Lo que no se hace es inventar un margen de tolerancia para que el número quede mejor.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "V")

	ventaDe(t, repo, empresaID, vend, "V", "CO8137", "2026-01-10", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "V", "CO8200", "2026-01-10", "5000", "Pago en Oficina", canal)

	huerfanoDe(t, repo, empresaID, "CO8136", "2026-02-10", "5000") // justo antes del mínimo
	huerfanoDe(t, repo, empresaID, "CO8201", "2026-02-10", "5000") // justo después del máximo
	huerfanoDe(t, repo, empresaID, "CO8900", "2026-02-10", "5000") // lejos de todo

	d, err := repo.DiagnosticarSinIdentificar(ctx, empresaID)
	if err != nil {
		t.Fatalf("diagnosticar: %v", err)
	}
	causas := map[string]string{}
	for _, c := range d.Contratos_ {
		causas[c.Numero] = c.Causa
	}
	if causas["CO8136"] != CausaSalioDeLaCartera {
		t.Errorf("CO8136 está pegado a CO8137: salió de la cartera; dio %s", causas["CO8136"])
	}
	if causas["CO8201"] != CausaSalioDeLaCartera {
		t.Errorf("CO8201 está pegado a CO8200: salió de la cartera; dio %s", causas["CO8201"])
	}
	if causas["CO8900"] != CausaAjenaALaCartera {
		t.Errorf("CO8900 no toca ningún contrato vivo y queda fuera del rango: la regla NO se "+
			"estira hasta él. Dio %s", causas["CO8900"])
	}
	// Y ninguno de los tres es «hueco»: eso exige los DOS vecinos vivos y sigue siendo más
	// estricto que la causa.
	for _, c := range d.Contratos_ {
		if c.VecinosVivos {
			t.Errorf("%s no tiene sus dos vecinos vivos", c.Numero)
		}
	}
}
