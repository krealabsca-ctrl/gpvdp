package cxp

// En qué terminó cada factura que entró por el correo (19-nov-2026).
//
// ── POR QUÉ ──────────────────────────────────────────────────────────────────────────────────
//
// La Recepción contaba si el XML entró o no —«registrada», «ya estaba», «sin pago»— y ahí se
// cortaba. Para saber si esa factura ya se pagó había que anotarse el consecutivo e irla a buscar
// a la Bandeja, factura por factura. Es la pregunta que se hace mirando esta pantalla, así que la
// respuesta tiene que estar en esta pantalla.
//
// ── LA FECHA NO ES LA DEL DÉBITO, Y ESO SE DICE ──────────────────────────────────────────────
//
// Lo único que hay hoy es la fecha de CORTE del lote: cuándo se programó pagar. Medido el
// 19-nov-2026, los 22 lotes que tienen documentos pagados están en estado ABIERTO y con
// `cerrado_en` vacío, así que no existe una fecha de cierre; y ningún documento llegó a
// CONCILIADO, que es el estado en que el pago se cruza contra el movimiento del banco y recién
// ahí se sabe cuándo salió la plata de verdad.
//
// Entonces la etiqueta dice «corte del …» en vez de «pagada el …». Un día de diferencia entre lo
// programado y lo debitado es normal; hacer pasar una fecha por la otra en una pantalla que se
// usa para responderle a un proveedor no lo es.

import "strings"

// Estados de pago que resume la Recepción. Son del PAGO, no del documento: varios estados del
// documento caen en el mismo renglón porque para esta pregunta significan lo mismo.
const (
	// PagoSinDocumento: el XML entró pero no se volvió cuenta por pagar (nota de crédito,
	// recibo, repetida). No hay nada que pagar.
	PagoSinDocumento = "SIN_DOCUMENTO"
	// PagoPendiente: es una cuenta por pagar y todavía no se pagó.
	PagoPendiente = "PENDIENTE"
	// PagoProgramado: entró a un corte y tiene fecha, pero el dinero no ha salido.
	PagoProgramado = "PROGRAMADO"
	// PagoHecho: se pagó.
	PagoHecho = "PAGADO"
	// PagoAnulado: la factura se anuló o se denegó; no se va a pagar.
	PagoAnulado = "ANULADO"
)

// ResumenDePago es lo que la parrilla muestra en la columna «Pago».
type ResumenDePago struct {
	Estado string `json:"estado"`
	// Fecha «YYYY-MM-DD». Vacía si no hay ninguna que mostrar.
	Fecha string `json:"fecha,omitempty"`
	// FechaEsDelCorte distingue la fecha PROGRAMADA del corte de la fecha en que el pago se hizo
	// por otro medio, que sí es real. La pantalla rotula distinto según esto; sin el campo, las
	// dos se leerían como «pagada el …».
	FechaEsDelCorte bool `json:"fecha_es_del_corte,omitempty"`
	// Lote: el número del corte, para poder ir a buscarlo.
	Lote string `json:"lote,omitempty"`
	// Medio: «TRANSFERENCIA», «CAJA_CHICA»… solo cuando se pagó fuera de un lote.
	Medio string `json:"medio,omitempty"`
}

// ResumirPago traduce el estado del documento a lo que esta pantalla necesita responder.
//
// Sin documento asociado NO es «pendiente»: es que esa recepción nunca fue una cuenta por pagar.
// Mezclarlas haría ver 156 notas de crédito y recibos como facturas sin pagar.
// `fechaPagoLote` es el día en que el banco debitó, que solo existe cuando el corte se cerró
// (mig 0128). Mientras no esté, se cae a `fechaCorte` —para cuándo se programó— y se marca como
// tal: son dos cosas distintas y hacerlas pasar por la misma mete días de error en la respuesta
// que se le da a un proveedor.
func ResumirPago(estadoDoc, fechaPagoLote, fechaCorte, numeroLote, medioPago, medioPagoEn string) ResumenDePago {
	if strings.TrimSpace(estadoDoc) == "" {
		return ResumenDePago{Estado: PagoSinDocumento}
	}

	switch estadoDoc {
	case "ANULADO", "DENEGADO":
		return ResumenDePago{Estado: PagoAnulado}

	case "PAGADO", "CONCILIADO", "LIQUIDADA":
		r := ResumenDePago{Estado: PagoHecho, Lote: numeroLote}
		// Pagada FUERA del lote: esa fecha sí es la del pago, no la de un corte programado.
		if medioPago != "" {
			r.Medio = medioPago
			r.Fecha = medioPagoEn
			return r
		}
		// El corte CERRADO trae el día en que el banco debitó: esa es la fecha buena y se
		// rotula «pagada el». Mientras el corte siga abierto no existe, y lo único que hay es
		// para cuándo se programó.
		if fechaPagoLote != "" {
			r.Fecha = fechaPagoLote
			return r
		}
		r.Fecha = fechaCorte
		r.FechaEsDelCorte = fechaCorte != ""
		return r

	case "PROGRAMADO", "APROBADO":
		// Tiene corte asignado pero el dinero no salió. Se separa de «pagada» a propósito: para
		// un proveedor que llama a preguntar, «programada para el viernes» y «ya se pagó» son
		// respuestas distintas.
		return ResumenDePago{
			Estado: PagoProgramado, Fecha: fechaCorte, FechaEsDelCorte: fechaCorte != "",
			Lote: numeroLote,
		}

	default:
		// RECIBIDO, REVISADO, VALIDADO_DEPTO: es cuenta por pagar y sigue su curso.
		return ResumenDePago{Estado: PagoPendiente}
	}
}
