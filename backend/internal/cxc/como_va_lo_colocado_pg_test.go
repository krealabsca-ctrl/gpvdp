package cxc

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

// tramoDe saca un tramo del retrato por su número de cuotas (-1 es «4 o más»).
func tramoDe(c ComoVaLoColocado, cuotas int) TramoDeCuotas {
	for _, t := range c.Tramos {
		if t.Cuotas == cuotas {
			return t
		}
	}
	return TramoDeCuotas{Cuotas: cuotas}
}

func TestLoNoCobradoSeDiceEnMontoYEnVentas(t *testing.T) {
	// EL PEDIDO DE LA JEFATURA, textual: «la diferencia del mes en curso no cobrado, porque eso
	// nos da en monto y número la cantidad de ventas que no se cobran contra lo colocado».
	//
	// Las dos cifras juntas, no una. Diez ventas sin cobrar de ₡5.000 y una de ₡50.000 dan el
	// mismo monto y son dos problemas distintos: uno es la cartera entera de alguien que no
	// arrancó, el otro es un caso.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	a := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "ANA", "CO2", "2026-11-06", "5000", "Pago en Oficina", canal)
	tarde := ventaDe(t, repo, empresaID, vend, "ANA", "CO3", "2026-11-07", "3000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "5000")
	// Esta pagó, pero en DICIEMBRE. Para el mes de noviembre sigue sin cobrarse, y es lo que
	// separa «no pagó en el mes» de «no pagó nunca»: si se cuentan las que nunca pagaron, esta
	// desaparece del conteo y el reporte de noviembre se ve mejor de lo que fue.
	pagoDe(t, repo, empresaID, tarde, "2026-12-10", "3000")

	c, err := repo.ComoVaLoColocadoDe(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("como va: %v", err)
	}
	if c.Ventas != 3 {
		t.Errorf("colocó 3 ventas; dio %d", c.Ventas)
	}
	if !c.CuotaColocada.Equal(decimal.RequireFromString("13000")) {
		t.Errorf("la cuota colocada es ₡13.000; dio %s", c.CuotaColocada)
	}
	if !c.RecaudadoEnPeriodo.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("entraron ₡5.000 en el período; dio %s", c.RecaudadoEnPeriodo)
	}
	if !c.NoCobrado.Equal(decimal.RequireFromString("8000")) {
		t.Errorf("quedan ₡8.000 sin cobrar contra lo colocado; dio %s", c.NoCobrado)
	}
	if c.VentasSinCobrar != 2 {
		t.Errorf("dos ventas no entraron en noviembre, aunque una pagó en diciembre; dio %d",
			c.VentasSinCobrar)
	}
	// Y el acumulado sí la cuenta: son dos relojes distintos y los dos tienen que estar.
	if !c.TotalAportado.Equal(decimal.RequireFromString("8000")) {
		t.Errorf("hasta hoy esas ventas llevan ₡8.000; dio %s", c.TotalAportado)
	}
}

func TestLasVentasSeAgrupanPorCuantasCuotasLlevanPagadas(t *testing.T) {
	// «2, 3, 4 cuotas tanto». El corte en 4 no es arbitrario: son las cuotas que se le
	// reconocen al vendedor por arrastre, así que «4 o más» quiere decir «esta venta ya
	// terminó de pagarle» y la empresa se queda con el resto.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	sin := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	una := ventaDe(t, repo, empresaID, vend, "ANA", "CO2", "2026-11-05", "5000", "Pago en Oficina", canal)
	dos := ventaDe(t, repo, empresaID, vend, "ANA", "CO3", "2026-11-05", "5000", "Pago en Oficina", canal)
	cinco := ventaDe(t, repo, empresaID, vend, "ANA", "CO4", "2026-11-05", "5000", "Pago en Oficina", canal)
	_ = sin

	pagoDe(t, repo, empresaID, una, "2026-11-20", "5000")
	pagoDe(t, repo, empresaID, dos, "2026-11-20", "10000")
	pagoDe(t, repo, empresaID, cinco, "2026-11-20", "25000")

	c, err := repo.ComoVaLoColocadoDe(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("como va: %v", err)
	}
	if tramoDe(c, 0).Ventas != 1 {
		t.Errorf("una venta sin pagar; dio %d", tramoDe(c, 0).Ventas)
	}
	if tramoDe(c, 1).Ventas != 1 {
		t.Errorf("una con una cuota; dio %d", tramoDe(c, 1).Ventas)
	}
	if tramoDe(c, 2).Ventas != 1 {
		t.Errorf("una con dos cuotas; dio %d", tramoDe(c, 2).Ventas)
	}
	if tramoDe(c, -1).Ventas != 1 {
		t.Errorf("la de cinco cuotas entra en «4 o más»; dio %d", tramoDe(c, -1).Ventas)
	}
	// Los tramos vacíos SE DIBUJAN. Que no haya ninguna venta con 3 cuotas es justamente lo
	// que hay que ver; si el tramo desaparece, se lee como «no aplica».
	if len(c.Tramos) != 5 {
		t.Errorf("van los cinco tramos siempre, vacíos incluidos; dio %d", len(c.Tramos))
	}
	if tramoDe(c, 3).Ventas != 0 {
		t.Errorf("ninguna llegó a 3 cuotas; dio %d", tramoDe(c, 3).Ventas)
	}
	// Y el total aportado es la suma de lo que aportó cada tramo.
	if !c.TotalAportado.Equal(decimal.RequireFromString("40000")) {
		t.Errorf("aportaron ₡40.000 en total; dio %s", c.TotalAportado)
	}
	suma := decimal.Zero
	for _, tr := range c.Tramos {
		suma = suma.Add(tr.Aportado)
	}
	if !suma.Equal(c.TotalAportado) {
		t.Errorf("los tramos tienen que sumar el total: %s contra %s", suma, c.TotalAportado)
	}
}

func TestLoExigibleEsMenosQueLoColocadoCuandoLaVentaEntroSobreElCierre(t *testing.T) {
	// EL CASO QUE DESTAPÓ TODO. Una vendedora mostraba cuota colocada ₡155.100 y saldo ₡159.800
	// con ₡0 recaudado: el saldo salía MAYOR que lo colocado y «algo no calzaba».
	//
	// No había error. Sus 33 ventas de noviembre ya habían generado 34 cargos —16 de noviembre
	// y 18 de diciembre— porque el saldo se mide A HOY mientras el resto de la fila mide el
	// período. Y de las 556 ventas de noviembre, solo 101 tenían cuota que vencía ese mes:
	// ₡496.300 exigibles contra ₡2.759.800 colocados.
	//
	// Medir «lo no cobrado» solo contra lo colocado castiga al vendedor por ventas que todavía
	// no vencen. Por eso van las dos cifras.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	// Dos ventas: una temprana, con cuota que vence en noviembre; otra sobre el cierre.
	temprana := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-02", "5000",
		"Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "ANA", "CO2", "2026-11-28", "5000", "Pago en Oficina", canal)
	cargoDePrueba(t, repo, empresaID, temprana, "2026-11", "2026-11-15", "5000", "0")

	c, err := repo.ComoVaLoColocadoDe(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("como va: %v", err)
	}
	if !c.CuotaColocada.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("colocó ₡10.000 de cuota; dio %s", c.CuotaColocada)
	}
	if !c.Exigible.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("pero solo ₡5.000 vencían en noviembre; dio %s", c.Exigible)
	}
	if !c.NoCobrado.Equal(decimal.RequireFromString("10000")) {
		t.Errorf("contra lo colocado, no se cobró nada: ₡10.000; dio %s", c.NoCobrado)
	}
	if !c.NoCobradoExigible.Equal(decimal.RequireFromString("5000")) {
		t.Errorf("pero reclamable son ₡5.000: la otra venta no vencía. Dio %s",
			c.NoCobradoExigible)
	}
}

func TestQuienAdelantaCuotasNoProduceDeudaNegativa(t *testing.T) {
	// Un cliente que paga cuatro cuotas de una vez (el caso «Danol» del arrastre) deja lo
	// cobrado por encima de la cuota del mes. Eso no es deuda negativa: es cero.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	a := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "20000")

	c, err := repo.ComoVaLoColocadoDe(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("como va: %v", err)
	}
	if !c.NoCobrado.IsZero() {
		t.Errorf("adelantar no genera deuda negativa; dio %s", c.NoCobrado)
	}
	if c.VentasSinCobrar != 0 {
		t.Errorf("esa venta sí pagó; dio %d sin cobrar", c.VentasSinCobrar)
	}
	if tramoDe(c, -1).Ventas != 1 {
		t.Errorf("cuatro cuotas de una vez entran en «4 o más»; dio %d", tramoDe(c, -1).Ventas)
	}
}

func TestUnaCuotaEnCeroNoRompeElConteoDeTramos(t *testing.T) {
	// Hay 1.545 contratos con cuota en cero en la cartera real. Dividir entre cero tiraría la
	// consulta; dejarlos fuera haría que los tramos no sumaran el total de ventas, y entonces
	// el panel diría una cosa y la fila otra.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "0", "Pago en Oficina", canal)
	ventaDe(t, repo, empresaID, vend, "ANA", "CO2", "2026-11-05", "5000", "Pago en Oficina", canal)

	c, err := repo.ComoVaLoColocadoDe(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("como va: %v", err)
	}
	suma := 0
	for _, tr := range c.Tramos {
		suma += tr.Ventas
	}
	if suma != c.Ventas {
		t.Errorf("los tramos tienen que sumar las %d ventas; suman %d", c.Ventas, suma)
	}
}

func TestUnTramoSeAbreYMuestraSusVentas(t *testing.T) {
	// «Si quiero ver esto más detallado»: el conteo por tramo ya estaba, pero «29 ventas con 3
	// cuotas» no se puede trabajar —no se sabe a quién llamar ni qué revisar—. La lista sí.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	dos := ventaDe(t, repo, empresaID, vend, "ANA", "CO2", "2026-11-05", "5000", "Pago en Oficina", canal)
	otraDos := ventaDe(t, repo, empresaID, vend, "ANA", "CO3", "2026-11-05", "5000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, dos, "2026-11-20", "10000")
	pagoDe(t, repo, empresaID, otraDos, "2026-11-21", "12000")

	lista, err := repo.VentasDelTramo(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30", 2, 4, 200)
	if err != nil {
		t.Fatalf("tramo: %v", err)
	}
	if len(lista) != 2 {
		t.Fatalf("dos ventas llevan 2 cuotas; dio %d", len(lista))
	}
	// Ordenadas por lo aportado: la de ₡12.000 primero.
	if lista[0].Numero != "CO3" {
		t.Errorf("manda la que más aportó; dio %q", lista[0].Numero)
	}
	if lista[0].CuotasPagadas != 2 {
		t.Errorf("CO3 lleva 2 cuotas; dio %d", lista[0].CuotasPagadas)
	}
	if lista[0].UltimoPago != "2026-11-21" {
		t.Errorf("su último pago es del 21; dio %q", lista[0].UltimoPago)
	}
	// Y la que no pagó nada NO está en este tramo.
	for _, v := range lista {
		if v.Numero == "CO1" {
			t.Errorf("CO1 no pagó nada: no va en el tramo de 2 cuotas")
		}
	}
}

func TestElTramoDelFlujoJuntaATodasLasQueYaPasaronElTope(t *testing.T) {
	// «Cuántas ya son parte del flujo»: las que completaron las cuotas que se le reconocen al
	// vendedor. Lo que sigan pagando queda entero para la empresa.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")

	cuatro := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	treinta := ventaDe(t, repo, empresaID, vend, "ANA", "CO2", "2026-11-05", "5000", "Pago en Oficina", canal)
	tres := ventaDe(t, repo, empresaID, vend, "ANA", "CO3", "2026-11-05", "5000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, cuatro, "2026-11-20", "20000")
	pagoDe(t, repo, empresaID, treinta, "2026-11-20", "150000")
	pagoDe(t, repo, empresaID, tres, "2026-11-20", "15000")

	lista, err := repo.VentasDelTramo(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30", -1, 4, 200)
	if err != nil {
		t.Fatalf("tramo: %v", err)
	}
	if len(lista) != 2 {
		t.Fatalf("dos pasaron el tope de 4; dio %d", len(lista))
	}
	// DENTRO del tramo, cada venta dice cuántas lleva: una con 4 y otra con 30 son cosas
	// distintas, y el tramo solo las junta para contar.
	porNumero := map[string]int{}
	for _, v := range lista {
		porNumero[v.Numero] = v.CuotasPagadas
	}
	if porNumero["CO1"] != 4 || porNumero["CO2"] != 30 {
		t.Errorf("CO1 lleva 4 y CO2 lleva 30; dio %d y %d", porNumero["CO1"], porNumero["CO2"])
	}
}

func TestElTopeDelFlujoSaleDeLaReglaYNoDeUnCuatroFijo(t *testing.T) {
	// Si la empresa reconoce 6 cuotas, una venta con 5 TODAVÍA paga comisión y no es «parte
	// del flujo». Un 4 escrito en la consulta diría lo contrario, y la lista contradiría al
	// panel que la abrió.
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	cinco := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, cinco, "2026-11-20", "25000")

	conSeis, err := repo.VentasDelTramo(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30", -1, 6, 200)
	if err != nil {
		t.Fatalf("tramo con tope 6: %v", err)
	}
	if len(conSeis) != 0 {
		t.Errorf("con 6 cuotas reconocidas, una venta de 5 todavía paga comisión; dio %d",
			len(conSeis))
	}
	conCuatro, err := repo.VentasDelTramo(ctx, empresaID, "ANA", "2026-11-01", "2026-11-30", -1, 4, 200)
	if err != nil {
		t.Fatalf("tramo con tope 4: %v", err)
	}
	if len(conCuatro) != 1 {
		t.Errorf("con 4, la misma venta ya es flujo; dio %d", len(conCuatro))
	}
}

func TestElTramoDeUnaEmpresaNoSeVeDesdeOtra(t *testing.T) {
	repo, empresaID := baseConCategorias(t)
	ctx := context.Background()
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "ANA")
	a := ventaDe(t, repo, empresaID, vend, "ANA", "CO1", "2026-11-05", "5000", "Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, a, "2026-11-20", "10000")

	// SE PIDE EL TRAMO 0, no el 2. Con el tramo 2 la prueba pasaría aunque el filtro de
	// empresa de los CONTRATOS faltara: los cobros se filtran aparte, así que desde la otra
	// empresa el contrato se vería con cero pagos y caería en el tramo 0. Pidiendo el 0, el
	// contrato ajeno aparece si el filtro no está.
	lista, err := repo.VentasDelTramo(ctx, "11111111-2222-3333-4444-555555555555", "",
		"2026-11-01", "2026-11-30", 0, 4, 200)
	if err != nil {
		t.Fatalf("tramo ajeno: %v", err)
	}
	if len(lista) != 0 {
		t.Errorf("las ventas de una empresa no se ven desde otra; dio %d", len(lista))
	}
}
