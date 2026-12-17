package cxp

// Facturas repetidas: el mismo proveedor, el mismo monto y el mismo día, más de una vez.
//
// ── LO QUE ESTO NO ES ───────────────────────────────────────────────────────────────────────
//
// NO es un detector de duplicados. Es una lista para que una persona mire, y el orden en que la
// mira es casi todo el valor. La diferencia importa porque la coincidencia sola NO es evidencia
// de nada: medido el 16-dic-2026 sobre 137 grupos vivos (319 documentos, ₡56.424.627,01 de más si
// se pagaran todos), la mayoría son legítimos.
//
// El caso que lo explica: FUNERALES ROCA ETERNA tiene 85 facturas vivas con solo 4 montos
// distintos y consecutivos correlativos (001175, 001176, 001177 el mismo día). Es tarifa fija, un
// servicio por factura. Trece de los 137 grupos son suyos y ninguno es un error. Un detector que
// los grite todos por igual enseña a ignorarlo, y entonces el que sí importa pasa de largo con el
// resto — la misma lección del arqueo de excepción ([[gpvdp-arqueo-de-excepcion]]).
//
// ── LA EVIDENCIA DE VERDAD: QUE EL PROVEEDOR LO HAYA RECONOCIDO ─────────────────────────────
//
// Lo que separa un error de una coincidencia no se deduce de los montos: lo dice el proveedor.
// Cuando factura dos veces lo mismo, emite una NOTA DE CRÉDITO por ese monto para anular una —y
// casi siempre el mismo día—. Esa nota es un hecho, no una inferencia.
//
// Medido: 16 grupos tienen una nota así, y concentran ₡36.090.372,83, el 64 % del dinero en el
// 12 % de los grupos. El mayor es SANCHEZ GOMEZ INGENIERIA: dos facturas de ₡30.815.004,74 el
// 14 de julio y la nota de crédito del mismo día.
//
// La nota se empareja con UN SOLO grupo —el más cercano en fecha, dentro de 60 días— y no con
// todos los del mismo monto. Sin esa restricción la señal infla: GOS Servicios Integrales factura
// ₡1.068.029,67 varias veces todos los meses, y su única nota de crédito marcaba cinco meses
// distintos como si cada uno fuera un duplicado.
//
// ── LAS OTRAS TRES CLASES SON SOSPECHA, Y SE DICE QUE LO SON ────────────────────────────────
//
// Debajo de la evidencia, el orden lo da cuánto se aparta el grupo de la forma de facturar de ESE
// proveedor, medida como cuántos montos distintos usa sobre cuántas facturas tiene:
//
//	≥ 0,7  casi nunca repite un monto  → que coincida es raro          (13 grupos, ₡1.556.767,35)
//	≥ 0,3  repite a veces                                              (55 grupos, ₡2.199.697,09)
//	<  0,3 tarifa fija: repetir es su forma normal de trabajar         (53 grupos, ₡16.577.789,74)
//
// Ninguna de esas tres es evidencia de nada y la pantalla no las presenta como tal. Ordenan.

import "errors"

// Clases de un grupo repetido, de más a menos accionable. El número ordena la lista.
const (
	// RepetidoConNota: el proveedor emitió una nota de crédito por ese monto, cerca en fecha.
	// Es el único caso con un hecho detrás, y el único que se puede resolver sin preguntarle a
	// nadie: se aplica la nota a una de las facturas y queda en cero.
	RepetidoConNota = 1
	// RepetidoProveedorRaro: sin nota, pero este proveedor casi nunca repite un monto.
	RepetidoProveedorRaro = 2
	// RepetidoProveedorMixto: sin nota; repite montos a veces.
	RepetidoProveedorMixto = 3
	// RepetidoTarifaFija: sin nota; este proveedor repite montos por diseño. Casi siempre es
	// normal, y por eso va al final: que esté en la lista no dice que esté mal.
	RepetidoTarifaFija = 4
)

// diasParaEmparejarNota es la ventana para dar por relacionada una nota de crédito con un grupo.
//
// 60 días es holgado a propósito: la nota puede tardar en llegar, y lo que de verdad acota la
// señal no es la ventana sino que cada nota se use UNA sola vez (ver el repositorio). Medido, 11
// de los 16 grupos con nota la tienen a 0 días; la más lejana está a 6.
const diasParaEmparejarNota = 60

var (
	// ErrGrupoRepetidoNoExiste: se quiso resolver un grupo que ya no está repetido (alguien anuló
	// una de las facturas mientras tanto, o se pagaron). No es un error del usuario.
	ErrGrupoRepetidoNoExiste = errors.New("cxp: ese grupo ya no tiene facturas repetidas; se refrescó la lista")
	// ErrDocumentoNoEsDelGrupo: el documento que se quiso anular no pertenece al grupo indicado.
	// Es el guardarraíl contra anular una factura ajena por un id mal copiado.
	ErrDocumentoNoEsDelGrupo = errors.New("cxp: esa factura no es parte de ese grupo de repetidas")
	// ErrUltimaDelGrupo: no se anula la única que queda. Anular TODAS las facturas de un grupo
	// deja al proveedor sin cobrar lo que sí entregó: el repetido es que sobre una, no que sobren
	// todas.
	ErrUltimaDelGrupo = errors.New("cxp: no se puede anular la última factura del grupo; si ninguna va, anúlelas desde el expediente una por una")
)

// GrupoRepetido es un conjunto de facturas que coinciden en proveedor, monto y fecha.
type GrupoRepetido struct {
	ProveedorID  string              `json:"proveedor_id"`
	Proveedor    string              `json:"proveedor"`
	Total        string              `json:"total"`
	Moneda       string              `json:"moneda"`
	FechaEmision string              `json:"fecha_emision"`
	Documentos   []DocumentoRepetido `json:"documentos"`
	// Clase es una de las constantes Repetido*; ordena la lista.
	Clase int `json:"clase"`
	// NotaCredito, cuando la hay, es la que respalda que una de estas facturas sobra.
	NotaCreditoID string `json:"nota_credito_id,omitempty"`
	NotaCredito   string `json:"nota_credito,omitempty"`
	// DeMas es lo que se pagaría de más si salieran todas: el total menos una.
	DeMas string `json:"de_mas"`
}

// DocumentoRepetido es una de las facturas del grupo, con lo justo para decidir.
type DocumentoRepetido struct {
	ID          string `json:"id"`
	Consecutivo string `json:"consecutivo"`
	Estado      string `json:"estado"`
	Descripcion string `json:"descripcion"`
	Bloqueado   bool   `json:"bloqueado_para_pago"`
}
