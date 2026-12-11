package cxp

// «¿Esta factura ya se pagó?» en la pantalla de Recepción (19-nov-2026).
//
// LO QUE NO PUEDE PASAR: que la fecha del CORTE se lea como la fecha del pago. Son distintas y
// hoy la segunda no existe —los 22 lotes con pagos están ABIERTOS, sin fecha de cierre, y ningún
// documento llegó a CONCILIADO—. Esta pantalla se usa para responderle a un proveedor que llama,
// así que decir «se pagó el 23» cuando lo que hay es «se cortó para el 23» es exactamente el
// error que no se puede cometer.

import (
	"testing"
	"time"
)

// SIN DOCUMENTO NO ES «PENDIENTE»: esa recepción nunca fue una cuenta por pagar.
//
// Son 156 notas de crédito, recibos y repetidas. Contarlas como facturas sin pagar llenaría la
// pantalla de deuda que no existe.
func TestUnaRecepcionSinDocumentoNoEsUnaFacturaPendiente(t *testing.T) {
	r := ResumirPago("", "", "", "", "", "")
	if r.Estado != PagoSinDocumento {
		t.Errorf("estado = %q; una nota de crédito o un recibo no son una cuenta por pagar", r.Estado)
	}
	if r.Fecha != "" {
		t.Errorf("fecha = %q", r.Fecha)
	}
}

// PAGADA POR LOTE: la fecha viaja MARCADA como del corte.
func TestLaFechaDelLoteSeMarcaComoDelCorte(t *testing.T) {
	r := ResumirPago("PAGADO", "", "2026-07-23", "8", "", "")

	if r.Estado != PagoHecho {
		t.Fatalf("estado = %q", r.Estado)
	}
	if r.Fecha != "2026-07-23" {
		t.Errorf("fecha = %q", r.Fecha)
	}
	if !r.FechaEsDelCorte {
		t.Error("la fecha NO viene marcada como del corte: la pantalla la rotularía «pagada el», " +
			"y lo que hay es la fecha para la que se programó el pago, no la del débito")
	}
	if r.Lote != "8" {
		t.Errorf("lote = %q; sin el número no se puede ir a buscar el corte", r.Lote)
	}
}

// PAGADA POR OTRO MEDIO: esa fecha SÍ es la del pago, y no se marca como corte.
//
// Es la diferencia que justifica el campo: una transferencia suelta o una salida de caja chica
// tienen fecha real.
func TestLaFechaDeUnPagoPorOtroMedioNoEsDelCorte(t *testing.T) {
	r := ResumirPago("PAGADO", "", "2026-07-23", "8", "TRANSFERENCIA", "2026-07-25")

	if r.Fecha != "2026-07-25" {
		t.Errorf("fecha = %q; se esperaba la del pago real, no la del corte", r.Fecha)
	}
	if r.FechaEsDelCorte {
		t.Error("se marcó como del corte una fecha de pago real")
	}
	if r.Medio != "TRANSFERENCIA" {
		t.Errorf("medio = %q", r.Medio)
	}
}

// PROGRAMADA NO ES PAGADA. Para quien llama a preguntar son dos respuestas distintas.
func TestUnaFacturaProgramadaNoFiguraComoPagada(t *testing.T) {
	r := ResumirPago("PROGRAMADO", "", "2026-11-21", "40", "", "")

	if r.Estado == PagoHecho {
		t.Fatal("una factura programada figura como pagada: el dinero todavía no salió")
	}
	if r.Estado != PagoProgramado {
		t.Errorf("estado = %q", r.Estado)
	}
	// Y su fecha también es del corte: es para cuándo está programada.
	if r.Fecha != "2026-11-21" || !r.FechaEsDelCorte {
		t.Errorf("fecha = %q (del corte: %v)", r.Fecha, r.FechaEsDelCorte)
	}
}

// LO ANULADO Y LO DENEGADO NO SE VA A PAGAR, y no es lo mismo que «pendiente».
func TestLoAnuladoNoQuedaComoPendiente(t *testing.T) {
	for _, estado := range []string{"ANULADO", "DENEGADO"} {
		if r := ResumirPago(estado, "", "", "", "", ""); r.Estado != PagoAnulado {
			t.Errorf("%s → %q; se esperaba ANULADO", estado, r.Estado)
		}
	}
}

// LO QUE SIGUE SU CURSO ES PENDIENTE, sin fecha inventada.
func TestLoQueSigueSuCursoEsPendiente(t *testing.T) {
	for _, estado := range []string{"RECIBIDO", "REVISADO", "VALIDADO_DEPTO"} {
		r := ResumirPago(estado, "", "", "", "", "")
		if r.Estado != PagoPendiente {
			t.Errorf("%s → %q; se esperaba PENDIENTE", estado, r.Estado)
		}
		if r.Fecha != "" {
			t.Errorf("%s trae fecha %q y no se ha pagado", estado, r.Fecha)
		}
	}
}

// UN ESTADO QUE TODAVÍA NO EXISTE cae en «pendiente», no en «pagada».
//
// Si mañana alguien agrega un estado al documento y olvida este archivo, el error tiene que ser
// mostrar de menos, no dar por pagada una factura que no lo está.
func TestUnEstadoDesconocidoNoSeDaPorPagado(t *testing.T) {
	if r := ResumirPago("UN_ESTADO_NUEVO", "", "2026-07-23", "8", "", ""); r.Estado == PagoHecho {
		t.Error("un estado desconocido se dio por pagado")
	}
}

// CONCILIADO Y LIQUIDADA TAMBIÉN SON PAGADAS.
//
// `CONCILIADO` es el pago ya cruzado contra el banco —hoy no lo usa ningún documento, pero el
// estado existe en las consultas de CxP— y `LIQUIDADA` es la caja chica repuesta.
func TestConciliadoYLiquidadaCuentanComoPagadas(t *testing.T) {
	for _, estado := range []string{"CONCILIADO", "LIQUIDADA"} {
		if r := ResumirPago(estado, "", "2026-07-23", "8", "", ""); r.Estado != PagoHecho {
			t.Errorf("%s → %q; se esperaba PAGADO", estado, r.Estado)
		}
	}
}

// ── La fecha REAL del pago, cuando el corte ya se cerró (mig 0128) ──────────────────────────
//
// Al cerrar el lote se confirma en qué día debitó el banco. Esa fecha reemplaza a la del corte y
// se rotula «pagada el», no «corte del»: es la diferencia que el usuario pidió.

func TestLaFechaDelCorteCerradoEsLaDelPagoYNoSeMarcaComoCorte(t *testing.T) {
	// Se programó para el 23 y el banco debitó el 25.
	r := ResumirPago("PAGADO", "2026-07-25", "2026-07-23", "8", "", "")

	if r.Fecha != "2026-07-25" {
		t.Errorf("fecha = %q; con el corte cerrado manda el día en que debitó el banco", r.Fecha)
	}
	if r.FechaEsDelCorte {
		t.Error("se marcó como «del corte» una fecha de pago real: la pantalla la rotularía " +
			"«corte del 25» cuando el banco debitó ese día")
	}
	if r.Lote != "8" {
		t.Errorf("lote = %q", r.Lote)
	}
}

// MIENTRAS EL CORTE SIGA ABIERTO no hay fecha real, y se cae a la del corte MARCADA.
func TestSinCorteCerradoSeCaeALaFechaDelCorte(t *testing.T) {
	r := ResumirPago("PAGADO", "", "2026-07-23", "8", "", "")

	if r.Fecha != "2026-07-23" || !r.FechaEsDelCorte {
		t.Errorf("fecha = %q (del corte: %v); sin cierre, lo único que hay es para cuándo se "+
			"programó", r.Fecha, r.FechaEsDelCorte)
	}
}

// EL PAGO POR OTRO MEDIO GANA sobre la fecha del lote: esa factura no salió en el corte.
func TestElPagoPorOtroMedioGanaSobreLaFechaDelLote(t *testing.T) {
	r := ResumirPago("PAGADO", "2026-07-25", "2026-07-23", "8", "TRANSFERENCIA", "2026-07-28")

	if r.Fecha != "2026-07-28" {
		t.Errorf("fecha = %q; se pagó por fuera del lote el 28", r.Fecha)
	}
	if r.FechaEsDelCorte {
		t.Error("se marcó como del corte")
	}
}

// ── La fecha que se acepta al cerrar ────────────────────────────────────────────────────────

func TestSinFechaElCierreUsaHoy(t *testing.T) {
	hoy := time.Date(2026, 11, 19, 15, 30, 0, 0, time.UTC)
	got, err := NormalizarFechaDePago("", hoy)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if got != "2026-11-19" {
		t.Errorf("got = %q; el caso normal es cerrar el mismo día", got)
	}
}

// UNA FECHA FUTURA SE RECHAZA: el banco no debitó todavía, y la factura informaría un pago que
// no ocurrió a quien llame a preguntar.
func TestUnaFechaDePagoFuturaSeRechaza(t *testing.T) {
	hoy := time.Date(2026, 11, 19, 15, 30, 0, 0, time.UTC)
	if _, err := NormalizarFechaDePago("2026-11-20", hoy); err != ErrFechaDePagoFutura {
		t.Errorf("err = %v; se esperaba ErrFechaDePagoFutura", err)
	}
}

// HOY MISMO SÍ PASA, aunque el reloj marque las 3 de la tarde: lo que importa es el DÍA.
func TestLaFechaDeHoyPasaAunqueSeaDeTarde(t *testing.T) {
	hoy := time.Date(2026, 11, 19, 15, 30, 0, 0, time.UTC)
	if _, err := NormalizarFechaDePago("2026-11-19", hoy); err != nil {
		t.Errorf("err = %v; el pago de hoy tiene que poder registrarse", err)
	}
}

// UNA FECHA VIEJA SÍ PASA: un corte puede cerrarse semanas después y su fecha sigue siendo la que
// fue. No hay piso a propósito.
func TestUnaFechaDePagoViejaSeAcepta(t *testing.T) {
	hoy := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	got, err := NormalizarFechaDePago("2026-07-23", hoy)
	if err != nil {
		t.Fatalf("err = %v; cerrar tarde un corte viejo es normal", err)
	}
	if got != "2026-07-23" {
		t.Errorf("got = %q", got)
	}
}

func TestUnaFechaDePagoQueNoEsFechaSeRechaza(t *testing.T) {
	hoy := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	for _, malo := range []string{"23/07/2026", "ayer", "2026-13-01"} {
		if _, err := NormalizarFechaDePago(malo, hoy); err != ErrFechaDePagoInvalida {
			t.Errorf("%q: err = %v", malo, err)
		}
	}
}
