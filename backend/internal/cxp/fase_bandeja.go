package cxp

// Fase de la Bandeja: en QUÉ cola de trabajo está una factura.
//
// Una sola expresión, usada por el RESUMEN (los números del encabezado) y por el LISTADO (las
// filas). Mientras las dos consultas la compartan, el número de una pestaña y lo que se abre al
// hacerle clic no pueden discrepar: es el mismo CASE. Cuando estaban escritas por separado,
// discreparon —el encabezado contaba una factura en dos pestañas— y el validador terminaba
// abriendo trabajo que no le tocaba.
//
// El orden de los WHEN importa: cada documento cae en UNA sola fase, la primera que calza.
//
//	cnt  «de Contabilidad»: no depende de ningún área para avanzar, así que sale de la cola de
//	     área y forma su propia fila. Se evalúa PRIMERO por eso.
//	rec  recibida, sin revisar.
//	val  cola del ÁREA. Es la excepción, no el default: solo cae acá lo que disparó un criterio
//	     de riesgo al revisarse (monto, proveedor esporádico, desvío contra su histórico).
//	apr  lista para firma: o el área ya dio conformidad (VALIDADO_DEPTO), o la factura nunca
//	     necesitó pasar por el área. Las dos llegan al mismo lugar.
//
// `requiere_validacion` NULL (documento anterior a la regla, o que no se pudo evaluar) cuenta
// como que SÍ requiere validación: lo conservador es que alguien la mire, no que se pague sin
// que nadie la haya decidido.
//
// ── «EN BANCO» LO DECIDE EL CORTE, NO EL `lote_id` (16-dic-2026) ─────────────────────────────
//
// Hasta hoy bastaba con que la factura TUVIERA lote para contarla «En banco». Pero armar un corte
// no lo manda a ninguna parte: nace ABIERTO, es un borrador que se revisa, se le sacan facturas y
// hasta se descarta. La macro —lo único que mueve dinero— no sale hasta que la gerencia aprueba
// (mig 0123), así que entre armar el corte y aprobarlo la Bandeja estaba diciendo que dos
// facturas ya estaban en el banco mientras el corte seguía sobre el escritorio de tesorería.
//
// Medido el 16-dic-2026 en Valle de Paz: de las 6 facturas que la pestaña «En banco» mostraba, 3
// (₡102.500,00) eran de los cortes #44 y #45, los dos ABIERTOS y sin mandar a aprobar. Y la fila
// de cada una ofrecía «Pagada ✓» y «Rebotó ✗», que son las respuestas del BANCO a un archivo que
// nunca se le subió.
//
// Por eso la fase mira el estado del CORTE: APROBADO y CERRADO son los dos en que el archivo ya
// puede salir o ya salió; ABIERTO y EN_APROBACION siguen siendo trabajo de la casa y su factura
// se queda en «Por pagar», que es la pantalla donde el borrador se arma y se manda a aprobar
// (mig 0129). REBOTADA no se pregunta nada: la devolvió el banco, así que estuvo ahí.
//
// `lp` es el LEFT JOIN a `lote_pago` — ver `JoinLoteDeLaFaseSQL`.
const faseBandejaSQL = `CASE
		WHEN d.estado IN ('RECIBIDO', 'REVISADO', 'VALIDADO_DEPTO')
		     AND (` + contabilidadOrigenSQL + `) <> '' THEN 'cnt'
		WHEN d.estado = 'RECIBIDO' THEN 'rec'
		WHEN d.estado = 'REVISADO' AND COALESCE(d.requiere_validacion, true) THEN 'val'
		WHEN d.estado = 'VALIDADO_DEPTO' OR d.estado = 'REVISADO' THEN 'apr'
		WHEN d.estado = 'APROBADO'
		     OR (d.estado = 'PROGRAMADO'
		         AND COALESCE(lp.estado, '') NOT IN ('APROBADO', 'CERRADO')) THEN 'pag'
		WHEN d.estado = 'PROGRAMADO' OR d.estado = 'REBOTADA' THEN 'bco'
		WHEN d.estado IN ('PAGADO', 'CONCILIADO') THEN 'pgd'
		ELSE 'arc' END`

// JoinLoteDeLaFaseSQL es el cruce que `faseBandejaSQL` necesita para leer el estado del corte.
//
// VA SIEMPRE CON LA FÓRMULA, igual que `JoinsNetoSQL` con `NetoCRCSQL`: una consulta que use el
// CASE sin pegar este JOIN no compila en la base. El listado ya lo trae en `documentoFrom` con el
// mismo alias; el resumen del encabezado lo pega acá.
//
// LEFT y no JOIN: la enorme mayoría de las facturas no tiene corte, y un JOIN a secas las
// desaparecería del encabezado entero.
const JoinLoteDeLaFaseSQL = `
	LEFT JOIN lote_pago lp ON lp.id = d.lote_id`

// LotesQueYaVanAlBanco son los estados de corte en que el archivo del banco puede salir (y, si ya
// salió, en el que quedó). Es la MISMA pareja que guarda `MacroLote`: si alguna vez dejaran de
// serlo, la pestaña «En banco» y la puerta de la macro dirían cosas distintas sobre el mismo corte.
var LotesQueYaVanAlBanco = []string{LoteAprobado, LoteCerrado}

// fasesBandeja son las claves válidas del filtro `fase` (mismas que produce faseBandejaSQL).
var fasesBandeja = map[string]bool{
	"cnt": true, "rec": true, "val": true, "apr": true,
	"pag": true, "bco": true, "pgd": true, "arc": true,
}
