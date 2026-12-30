package cxc

// LA SALIDA DEL VENDEDOR (mig 0154), contra una base de verdad.
//
// La regla que estas pruebas defienden es de PLATA: quien se fue comisiona lo que entró hasta
// su fecha de salida, ni un colón después (Jefatura, 29-dic-2026). Un error acá le paga de más
// a alguien que ya no trabaja en la empresa, o le quita a alguien lo que sí se ganó.

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// vendedorConVentaYDosPagos deja el escenario de todas estas pruebas: un pago antes del 15 de
// febrero y otro después, para que el corte se note.
func vendedorConVentaYDosPagos(t *testing.T) (*pgRepository, string, string) {
	t.Helper()
	repo, empresaID := baseConCategorias(t)
	canal := canalCon(t, repo, empresaID, "Pago en Oficina", 1)
	vend := vendedorEnCatalogo(t, repo, empresaID, "SE FUE")
	k := ventaDe(t, repo, empresaID, vend, "SE FUE", "SF1", "2026-01-05", "10000",
		"Pago en Oficina", canal)
	pagoDe(t, repo, empresaID, k, "2026-02-10", "10000")
	pagoDe(t, repo, empresaID, k, "2026-02-20", "10000")
	return repo, empresaID, vend
}

func arrastreDeFebrero(t *testing.T, repo *pgRepository, empresaID, vend string) ArrastreDelVendedor {
	t.Helper()
	a, err := repo.ArrastreDeVendedor(context.Background(), empresaID, vend,
		"2026-02-01", "2026-02-28", decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}
	return a
}

func TestLoQueEntraDespuesDeLaSalidaNoComisiona(t *testing.T) {
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)
	ctx := context.Background()

	// Con el vendedor activo entran los dos pagos.
	if a := arrastreDeFebrero(t, repo, empresaID, vend); a.Entro.String() != "20000" {
		t.Fatalf("antes de la salida entran los dos pagos (20000), dio %s", a.Entro.String())
	}

	// Se va el 15 de febrero: el pago del 20 ya no es suyo.
	if err := repo.MarcarSalidaVendedor(ctx, empresaID, vend, "2026-02-15"); err != nil {
		t.Fatalf("marcar salida: %v", err)
	}
	a := arrastreDeFebrero(t, repo, empresaID, vend)
	if a.Entro.String() != "10000" {
		t.Errorf("después de salir el 15 solo cuenta el pago del 10: quiero 10000, dio %s",
			a.Entro.String())
	}
	if a.Participacion.String() != "5000" {
		t.Errorf("el 50 %% de 10000 son 5000, dio %s", a.Participacion.String())
	}
	// Y LA FECHA VIAJA CON LA CIFRA. Sin ella, quien vea «₡5.000» donde ayer había ₡10.000
	// pensaría que el sistema perdió un pago.
	if a.FechaSalida != "2026-02-15" {
		t.Errorf("la cifra tiene que decir desde cuándo se recortó, dijo %q", a.FechaSalida)
	}
}

func TestLoQueEntroAntesDeIrseSigueSiendoSuyo(t *testing.T) {
	// EL OTRO LADO DE LA REGLA, y el que una implementación descuidada se come: no es «deja de
	// comisionar», es un corte con fecha. Lo de antes no se toca.
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)

	if err := repo.MarcarSalidaVendedor(context.Background(), empresaID, vend,
		"2026-02-15"); err != nil {
		t.Fatalf("marcar: %v", err)
	}
	a, err := repo.ArrastreDeVendedor(context.Background(), empresaID, vend,
		"2026-02-01", "2026-02-12", decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("arrastre: %v", err)
	}
	if a.Entro.String() != "10000" {
		t.Errorf("un período que termina antes de la salida no se toca: quiero 10000, dio %s",
			a.Entro.String())
	}
}

func TestQuienSalioAntesDelPeriodoNoCobraNada(t *testing.T) {
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)
	ctx := context.Background()

	if err := repo.MarcarSalidaVendedor(ctx, empresaID, vend, "2026-01-31"); err != nil {
		t.Fatalf("marcar: %v", err)
	}
	if a := arrastreDeFebrero(t, repo, empresaID, vend); !a.Entro.IsZero() {
		t.Errorf("salió en enero: en febrero no le toca nada, dio %s", a.Entro.String())
	}
	// Y NO APARECE EN LA PLANILLA. Una línea en cero por cada persona que se fue llenaría de
	// ruido el cuadro que se usa para pagar.
	cuadro, err := repo.ComisionesDelPeriodoDe(ctx, empresaID, "2026-02-01", "2026-02-28")
	if err != nil {
		t.Fatalf("cuadro: %v", err)
	}
	for _, v := range cuadro.Vendedores {
		if v.VendedorID == vend {
			t.Errorf("quien salió antes del período no va en la planilla, y salió con %s",
				v.LeToca.String())
		}
	}
}

func TestElDetalleYElCuadroRecortanIgual(t *testing.T) {
	// LA PRUEBA QUE ATA LAS DOS PUERTAS. El detalle existe para poder validar el cuadro: si
	// uno recortara por la salida y el otro no, diría que al vendedor le toca más de lo que la
	// planilla le paga, y no habría forma de saber cuál de los dos miente.
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)
	ctx := context.Background()

	if err := repo.MarcarSalidaVendedor(ctx, empresaID, vend, "2026-02-15"); err != nil {
		t.Fatalf("marcar: %v", err)
	}
	cuadro, err := repo.ComisionesDelPeriodoDe(ctx, empresaID, "2026-02-01", "2026-02-28")
	if err != nil {
		t.Fatalf("cuadro: %v", err)
	}
	var delCuadro decimal.Decimal
	for _, v := range cuadro.Vendedores {
		if v.VendedorID == vend {
			delCuadro = v.Entro
		}
	}
	det, err := repo.ComisionDetalladaDe(ctx, empresaID, vend, "2026-02-01", "2026-02-28",
		decimal.NewFromInt(50), 4)
	if err != nil {
		t.Fatalf("detalle: %v", err)
	}
	if !det.TotalEntro.Equal(delCuadro) {
		t.Errorf("el detalle dice %s y el cuadro %s: tienen que recortar por la misma fecha",
			det.TotalEntro.String(), delCuadro.String())
	}
	if det.TotalEntro.String() != "10000" {
		t.Errorf("los dos tienen que decir 10000 (el pago del 20 ya no es suyo), dieron %s",
			det.TotalEntro.String())
	}
	if det.FechaSalida != "2026-02-15" {
		t.Errorf("el detalle tiene que decir desde cuándo recortó, dijo %q", det.FechaSalida)
	}
}

func TestReactivarDevuelveLaComisionCompleta(t *testing.T) {
	// DESACTIVAR NO PUEDE SER DE UNA SOLA DIRECCIÓN. Ya pasó en este ERP con los
	// departamentos: el botón de reactivar existía y su lista filtraba a los inactivos, así
	// que no se dibujaba nunca.
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)
	ctx := context.Background()

	if err := repo.MarcarSalidaVendedor(ctx, empresaID, vend, "2026-02-15"); err != nil {
		t.Fatalf("marcar: %v", err)
	}
	if err := repo.ReactivarVendedor(ctx, empresaID, vend); err != nil {
		t.Fatalf("reactivar: %v", err)
	}
	a := arrastreDeFebrero(t, repo, empresaID, vend)
	if a.Entro.String() != "20000" {
		t.Errorf("reactivado vuelve a cobrar el mes entero: quiero 20000, dio %s", a.Entro.String())
	}
	if a.FechaSalida != "" {
		t.Errorf("reactivado no tiene fecha de salida, trajo %q", a.FechaSalida)
	}
	// Y vuelve a la lista de activos.
	cat, err := repo.CatalogoDeVendedores(ctx, empresaID)
	if err != nil {
		t.Fatalf("catálogo: %v", err)
	}
	for _, v := range cat {
		if v.ID == vend && !v.Activo {
			t.Error("quedó inactivo después de reactivarlo")
		}
	}
}

func TestUnaSalidaSinFechaSeRechaza(t *testing.T) {
	// SIN FECHA NO HAY REGLA. El motor tendría que elegir entre pagarle todo o no pagarle
	// nada, y las dos son decisiones de plata que nadie tomó.
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)
	if err := repo.MarcarSalidaVendedor(context.Background(), empresaID, vend, ""); err == nil {
		t.Error("marcar una salida sin fecha tenía que rechazarse")
	}
	// Y sigue activo: un rechazo no deja el estado a medias.
	if a := arrastreDeFebrero(t, repo, empresaID, vend); a.Entro.String() != "20000" {
		t.Errorf("el rechazo no tenía que tocar nada, y el arrastre dio %s", a.Entro.String())
	}
}

func TestUnaSalidaFuturaSeRechaza(t *testing.T) {
	// Dejaría a alguien marcado como ido mientras sigue vendiendo, con su comisión cortada en
	// una fecha que todavía no llegó.
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)
	manana := time.Now().AddDate(0, 0, 30).Format("2006-01-02")
	if err := repo.MarcarSalidaVendedor(context.Background(), empresaID, vend, manana); err == nil {
		t.Error("una salida futura tenía que rechazarse")
	}
}

func TestNoSeMarcaLaSalidaDeUnVendedorDeOtraEmpresa(t *testing.T) {
	repo, empresaID, vend := vendedorConVentaYDosPagos(t)
	const otra = "11111111-2222-3333-4444-555555555555"
	if err := repo.MarcarSalidaVendedor(context.Background(), otra, vend, "2026-02-15"); err == nil {
		t.Error("se marcó la salida de un vendedor desde otra empresa")
	}
	if a := arrastreDeFebrero(t, repo, empresaID, vend); a.Entro.String() != "20000" {
		t.Errorf("el intento ajeno le recortó la comisión: dio %s", a.Entro.String())
	}
	_ = empresaID
}
