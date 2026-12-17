package cxp

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// CrearLote crea un lote de pago para la fecha de corte y le asigna las facturas indicadas que
// estén PROGRAMADO y sin lote (tenant-safe). Devuelve el lote con número, cantidad y total.
//
// `modo` decide cuántas transferencias salen: una por factura (el de siempre) o una por proveedor
// que cubre todas sus facturas del lote (ver crearRemesas).
func (r *pgRepository) CrearLote(ctx context.Context, empresaID, fechaCorte, modo string, ids []string, usuarioID string) (LotePago, error) {
	if len(ids) == 0 {
		return LotePago{}, ErrSinDocumentos
	}
	if !ModoPagoValido(modo) {
		return LotePago{}, ErrModoPagoInvalido
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return LotePago{}, fmt.Errorf("cxp: begin lote: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var lote LotePago
	const insLote = `
		INSERT INTO lote_pago (empresa_id, numero, fecha_corte, creado_por, modo_pago)
		VALUES ($1::uuid,
		        (SELECT COALESCE(MAX(numero), 0) + 1 FROM lote_pago WHERE empresa_id = $1::uuid),
		        $2::date, $3::uuid, $4)
		RETURNING id::text, numero, to_char(fecha_corte, 'YYYY-MM-DD'), estado,
		          to_char(creado_en, 'YYYY-MM-DD"T"HH24:MI:SSOF'), modo_pago`
	if err := tx.QueryRow(ctx, insLote, empresaID, fechaCorte, usuarioID, modo).
		Scan(&lote.ID, &lote.Numero, &lote.FechaCorte, &lote.Estado, &lote.CreadoEn, &lote.ModoPago); err != nil {
		return LotePago{}, fmt.Errorf("cxp: crear lote: %w", err)
	}

	const asignar = `
		UPDATE documento_cxp SET lote_id = $3::uuid, actualizado_en = now()
		WHERE empresa_id = $1::uuid AND estado = 'PROGRAMADO' AND lote_id IS NULL AND id = ANY($2::uuid[])`
	tag, err := tx.Exec(ctx, asignar, empresaID, ids, lote.ID)
	if err != nil {
		return LotePago{}, fmt.Errorf("cxp: asignar lote: %w", err)
	}
	lote.Cantidad = int(tag.RowsAffected())

	// Lo que se pidió y NO entró. Este UPDATE filtra por estado y por «sin lote», y hasta el
	// 25-set-2026 lo que no calzaba desaparecía sin una palabra: el lote se creaba igual, con cero
	// facturas, y la macro se bajaba vacía. Así nació el lote #17.
	if lote.Cantidad < len(ids) {
		fuera, err := motivosFueraDelLote(ctx, tx, empresaID, ids, lote.ID)
		if err != nil {
			return LotePago{}, err
		}
		// Si no entró NINGUNA, no queda lote: un lote vacío no es un corte, es basura que después
		// hay que distinguir de los buenos. Se aborta y se dice, factura por factura, por qué.
		if lote.Cantidad == 0 {
			return LotePago{}, &LoteVacioError{Fuera: fuera}
		}
		// Parcial: el lote se crea con lo que sí entró —cortar 9 de 10 es trabajo hecho— pero la
		// décima viaja en la respuesta con su motivo, o se paga de menos sin que nadie se entere.
		lote.Fuera = fuera
	}

	// Un pago por proveedor: se agrupan las facturas que SÍ entraron y cada grupo recibe su
	// referencia. Va DENTRO de la transacción del lote porque un lote por proveedor sin sus remesas
	// es un lote que no se puede pagar: la macro no sabría qué escribir.
	if modo == ModoProveedor {
		if err := crearRemesas(ctx, tx, empresaID, lote.ID); err != nil {
			return LotePago{}, err
		}
	}

	// Total del lote = suma de NETOS (descontando anticipos aplicados): es lo que se va a pagar.
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(GREATEST(d.total_crc - COALESCE((SELECT SUM(aa.monto_crc) FROM anticipo_aplicacion aa WHERE aa.factura_id = d.id AND aa.activo), 0), 0)), 0)::text
		 FROM documento_cxp d WHERE d.lote_id = $1::uuid`,
		lote.ID).Scan(&lote.TotalCRC); err != nil {
		return LotePago{}, fmt.Errorf("cxp: total lote: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return LotePago{}, fmt.Errorf("cxp: commit lote: %w", err)
	}
	return lote, nil
}

// crearRemesas agrupa las facturas YA asignadas al lote: una remesa por proveedor.
//
// Se corre después del UPDATE de asignación y dentro de la misma transacción, así que agrupa lo que
// de verdad entró —no lo que se pidió—. Un proveedor cuya única factura quedó afuera no genera una
// remesa vacía.
//
// El uuid se genera en el SELECT y se usa para las dos cosas (la clave y el código), porque el
// código SE DERIVA del id: así no hay un segundo UPDATE que pueda quedar a medias y dejar remesas
// sin código, que es lo mismo que un pago sin referencia.
//
// El monto sale de netoAPagarSQL, la MISMA expresión que arma el archivo de pago y que verifica la
// conciliación. Si la remesa sumara por su cuenta, el día que cambie la regla del neto el banco
// debitaría una cifra y la conciliación esperaría otra.
func crearRemesas(ctx context.Context, tx pgx.Tx, empresaID, loteID string) error {
	const q = `
		WITH grupos AS (
			SELECT gen_random_uuid() AS id,
			       d.proveedor_id,
			       ROW_NUMBER() OVER (ORDER BY MIN(p.nombre), d.proveedor_id) AS numero,
			       SUM(` + netoAPagarSQL + `) AS monto
			FROM documento_cxp d
			JOIN proveedor p ON p.id = d.proveedor_id
			WHERE d.empresa_id = $1::uuid AND d.lote_id = $2::uuid
			  -- MISMA exclusión que el archivo de pago. Una factura bloqueada puede estar en el
			  -- lote (el UPDATE de asignación filtra por estado, no por el bloqueo) y la macro no
			  -- la paga; si la remesa la sumara, el banco debitaría menos de lo que dice la remesa
			  -- y la conciliación lo marcaría como monto distinto para siempre.
			  AND NOT d.bloqueado_para_pago
			GROUP BY d.proveedor_id
		), insertadas AS (
			INSERT INTO remesa_pago (id, empresa_id, lote_id, proveedor_id, numero, huella, monto_crc)
			SELECT g.id, $1::uuid, $2::uuid, g.proveedor_id, g.numero,
			       'CXPR-' || UPPER(LEFT(REPLACE(g.id::text, '-', ''), 12)), g.monto
			FROM grupos g
			RETURNING id, proveedor_id
		)
		UPDATE documento_cxp d
		   SET remesa_id = i.id, actualizado_en = now()
		  FROM insertadas i
		 WHERE d.empresa_id = $1::uuid AND d.lote_id = $2::uuid AND d.proveedor_id = i.proveedor_id
		   -- Y tampoco se marca la bloqueada: decir que la cubre una remesa que no la sumó sería
		   -- afirmar que se pagó algo que no se pagó.
		   AND NOT d.bloqueado_para_pago`
	if _, err := tx.Exec(ctx, q, empresaID, loteID); err != nil {
		return fmt.Errorf("cxp: crear remesas: %w", err)
	}
	return nil
}

// regenerarRemesas vuelve a agrupar las remesas de un corte EN BORRADOR (7-dic-2026).
//
// ── POR QUÉ HACE FALTA ───────────────────────────────────────────────────────────────────────
//
// En el modo PROVEEDOR el corte se paga por REMESAS, no por facturas: el papel, la macro y la
// conciliación salen todos de `remesa_pago`. Las remesas se arman UNA VEZ, al crear el lote.
//
// Sin esto, trabajar el borrador rompía el corte en silencio y en las dos direcciones:
//
//	· AGREGAR dejaba las facturas nuevas sin remesa ⇒ no salen en el papel NI EN LA MACRO. El
//	  corte diría que las paga y el banco no las pagaría. Visto el 7-dic: 10 facturas agregadas,
//	  el reporte seguía diciendo «0 facturas».
//	· QUITAR dejaba la remesa sumando una factura que ya no está ⇒ el banco debitaría de más.
//
// ── POR QUÉ SE BORRAN Y SE REHACEN, Y POR QUÉ NO CONTRADICE LA REGLA DE LA CASA ──────────────
//
// «Nunca borrado físico en tablas financieras» protege la HISTORIA: lo que pasó no se borra. Una
// remesa de un corte ABIERTO no es historia — es una propuesta de agrupación que nadie aprobó, que
// no se mandó al banco y que no pagó nada. Es exactamente lo que `crearRemesas` arma al nacer el
// lote, recalculado.
//
// Por eso esta función NO decide: quien la llama ya comprobó que el corte está ABIERTO, y el
// WHERE lo vuelve a exigir. Sobre un corte aprobado o cerrado no se ejecuta nunca: ahí la remesa
// SÍ es historia —hay una firma o un débito detrás— y rehacerla borraría el respaldo de un pago.
func regenerarRemesas(ctx context.Context, tx pgx.Tx, empresaID, loteID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE documento_cxp SET remesa_id = NULL, actualizado_en = now()
		 WHERE empresa_id = $1::uuid AND lote_id = $2::uuid`, empresaID, loteID); err != nil {
		return fmt.Errorf("cxp: soltar las remesas del borrador: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM remesa_pago r
		 WHERE r.empresa_id = $1::uuid AND r.lote_id = $2::uuid
		   AND EXISTS (SELECT 1 FROM lote_pago l
		                WHERE l.id = $2::uuid AND l.empresa_id = $1::uuid AND l.estado = 'ABIERTO')`,
		empresaID, loteID); err != nil {
		return fmt.Errorf("cxp: rehacer las remesas del borrador: %w", err)
	}
	return crearRemesas(ctx, tx, empresaID, loteID)
}

// motivosFueraDelLote dice, factura por factura, por qué una de las pedidas no entró al lote.
//
// Se corre DENTRO de la transacción y después del UPDATE, así que lee el estado ya actualizado: una
// factura recién asignada a ESTE lote no figura, y las que quedaron afuera traen la razón de verdad
// y no una reconstruida de memoria. Un id que no existe —o que es de otra empresa— cae en el
// `LEFT JOIN` y se reporta como inexistente: para esta empresa, no existe.
func motivosFueraDelLote(ctx context.Context, tx pgx.Tx, empresaID string, ids []string, loteID string) ([]DocumentoFueraDelLote, error) {
	const q = `
		SELECT pedido.id::text,
		       COALESCE(d.consecutivo, ''), COALESCE(p.nombre, ''), COALESCE(d.estado, ''),
		       CASE
		         WHEN d.id IS NULL THEN 'no existe en esta empresa'
		         WHEN d.bloqueado_para_pago
		           THEN 'está bloqueada para pago' ||
		                COALESCE(NULLIF(': ' || d.bloqueo_motivo, ': '), '')
		         WHEN d.lote_id IS NOT NULL
		           THEN 'ya está en el lote #' || COALESCE(lp.numero::text, '?')
		         WHEN d.estado <> 'PROGRAMADO'
		           THEN 'está en ' || d.estado || ': solo se puede cortar lo aprobado o lo ya programado'
		         ELSE 'no se pudo programar'
		       END
		FROM unnest($2::uuid[]) AS pedido(id)
		LEFT JOIN documento_cxp d ON d.id = pedido.id AND d.empresa_id = $1::uuid
		LEFT JOIN proveedor p ON p.id = d.proveedor_id
		LEFT JOIN lote_pago lp ON lp.id = d.lote_id
		WHERE d.lote_id IS DISTINCT FROM $3::uuid
		ORDER BY 3, 2`
	rows, err := tx.Query(ctx, q, empresaID, ids, loteID)
	if err != nil {
		return nil, fmt.Errorf("cxp: motivos fuera del lote: %w", err)
	}
	defer rows.Close()
	fuera := []DocumentoFueraDelLote{}
	for rows.Next() {
		var f DocumentoFueraDelLote
		if err := rows.Scan(&f.DocumentoID, &f.Consecutivo, &f.Proveedor, &f.Estado, &f.Motivo); err != nil {
			return nil, fmt.Errorf("cxp: scan motivo fuera del lote: %w", err)
		}
		fuera = append(fuera, f)
	}
	return fuera, rows.Err()
}

// ListarLotes lista los lotes de la empresa con cantidad y total (más reciente primero).
func (r *pgRepository) ListarLotes(ctx context.Context, empresaID string) ([]LotePago, error) {
	const q = `
		SELECT l.id::text, l.numero, to_char(l.fecha_corte, 'YYYY-MM-DD'), l.estado,
		       COUNT(d.id)::int,
		       COALESCE(SUM(GREATEST(d.total_crc - COALESCE((SELECT SUM(aa.monto_crc) FROM anticipo_aplicacion aa WHERE aa.factura_id = d.id AND aa.activo), 0), 0)), 0)::text,
		       to_char(l.creado_en, 'YYYY-MM-DD"T"HH24:MI:SSOF'),
		       COUNT(d.id) FILTER (WHERE d.estado IN ('PAGADO', 'CONCILIADO'))::int,
		       COUNT(d.id) FILTER (WHERE d.estado = 'REBOTADA')::int,
		       COUNT(d.id) FILTER (WHERE d.estado = 'PROGRAMADO')::int,
		       -- El corte (mig 0104). Van como texto vacío y no como NULL para que el cliente no
		       -- tenga que distinguir dos formas de «no está cerrado».
		       COALESCE(to_char(l.cerrado_en,   'YYYY-MM-DD"T"HH24:MI:SSOF'), ''),
		       -- El día en que el banco DEBITÓ, confirmado al cerrar (mig 0128). Distinto de
		       -- cerrado_en, que es cuándo se registró el cierre.
		       COALESCE(to_char(l.fecha_pago, 'YYYY-MM-DD'), ''),
		       COALESCE(to_char(l.reabierto_en, 'YYYY-MM-DD"T"HH24:MI:SSOF'), ''),
		       COALESCE(l.reapertura_motivo, ''),
		       -- La aprobación (mig 0123). Los nombres salen de tres LEFT JOIN y no de una
		       -- subconsulta por fila: son tres columnas sobre una tabla de decenas de lotes.
		       COALESCE(to_char(l.enviado_aprobacion_en, 'YYYY-MM-DD"T"HH24:MI:SSOF'), ''),
		       COALESCE(ue.nombre, ''),
		       COALESCE(to_char(l.aprobado_en, 'YYYY-MM-DD"T"HH24:MI:SSOF'), ''),
		       COALESCE(ua.nombre, ''),
		       COALESCE(to_char(l.devuelto_en, 'YYYY-MM-DD"T"HH24:MI:SSOF'), ''),
		       COALESCE(ud.nombre, ''),
		       COALESCE(l.devolucion_motivo, ''),
		       -- Lo excluido NO cuelga del lote (su lote_id ya es NULL), así que se cuenta por el
		       -- número del corte, que es lo que queda escrito en la factura.
		       (SELECT COUNT(*)::int FROM documento_cxp x
		         WHERE x.empresa_id = l.empresa_id AND x.excluido_lote_numero = l.numero
		           AND x.excluido_lote_en IS NOT NULL)
		FROM lote_pago l
		LEFT JOIN documento_cxp d ON d.lote_id = l.id
		LEFT JOIN usuario ue ON ue.id = l.enviado_aprobacion_por
		LEFT JOIN usuario ua ON ua.id = l.aprobado_por
		LEFT JOIN usuario ud ON ud.id = l.devuelto_por
		WHERE l.empresa_id = $1::uuid
		GROUP BY l.id, l.numero, l.fecha_corte, l.estado, l.creado_en, l.empresa_id,
		         l.cerrado_en, l.fecha_pago, l.reabierto_en, l.reapertura_motivo,
		         l.enviado_aprobacion_en, ue.nombre, l.aprobado_en, ua.nombre,
		         l.devuelto_en, ud.nombre, l.devolucion_motivo
		ORDER BY l.creado_en DESC`
	rows, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxp: listar lotes: %w", err)
	}
	defer rows.Close()
	out := make([]LotePago, 0)
	for rows.Next() {
		var l LotePago
		if err := rows.Scan(&l.ID, &l.Numero, &l.FechaCorte, &l.Estado, &l.Cantidad, &l.TotalCRC, &l.CreadoEn,
			&l.Pagadas, &l.Rebotadas, &l.Pendientes,
			&l.CerradoEn, &l.FechaPago, &l.ReabiertoEn, &l.ReaperturaMotivo,
			&l.EnviadoAprobacionEn, &l.EnviadoAprobacionPor,
			&l.AprobadoEn, &l.AprobadoPor,
			&l.DevueltoEn, &l.DevueltoPor, &l.DevolucionMotivo,
			&l.Excluidas); err != nil {
			return nil, fmt.Errorf("cxp: scan lote: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// DocumentosParaPagoPorLote devuelve las líneas de pago (para la macro) del lote.
//
// UNA LÍNEA = UNA TRANSFERENCIA, no una factura. En el modo por proveedor eso significa una línea
// por remesa, con el monto agrupado: es la razón de ser del modo. Si acá se devolviera una línea
// por factura, el lote diría «un pago por proveedor» y el banco haría cinco igual.
func (r *pgRepository) DocumentosParaPagoPorLote(ctx context.Context, empresaID, loteID string) ([]PagoRow, error) {
	modo, numero, err := r.modoYNumeroDeLote(ctx, empresaID, loteID)
	if err != nil {
		return nil, err
	}
	if modo == ModoProveedor {
		return r.pagosPorRemesa(ctx, empresaID, loteID, numero)
	}
	// El monto que va al banco es el NETO: total − retención − anticipos aplicados. Sin restar
	// los anticipos se le pagaría al proveedor el total de una factura ya neteada (doble pago).
	const q = `
		SELECT COALESCE(p.identificacion, ''), p.nombre, COALESCE(p.iban, ''), d.moneda,
		       GREATEST(d.total - d.retencion - COALESCE((SELECT SUM(aa.monto_crc) FROM anticipo_aplicacion aa WHERE aa.factura_id = d.id AND aa.activo), 0), 0)::text,
		       COALESCE(d.huella, ''), COALESCE(d.consecutivo, ''), d.id::text,
		       -- La nomenclatura interna («A8», «A9»): sale del catálogo de gasto de la factura.
		       ` + codigoPagoSQL + `,
		       p.id::text
		FROM documento_cxp d
		JOIN proveedor p ON p.id = d.proveedor_id
		LEFT JOIN concepto c ON c.id = d.concepto_id
		LEFT JOIN clasificacion cl ON cl.id = d.clasificacion_id
		WHERE d.empresa_id = $1::uuid AND d.lote_id = $2::uuid
		  AND NOT d.bloqueado_para_pago
		ORDER BY p.nombre`
	rows, err := r.pool.Query(ctx, q, empresaID, loteID)
	if err != nil {
		return nil, fmt.Errorf("cxp: documentos de lote: %w", err)
	}
	defer rows.Close()
	var out []PagoRow
	for rows.Next() {
		var pr PagoRow
		if err := rows.Scan(&pr.Cedula, &pr.Nombre, &pr.IBAN, &pr.Moneda, &pr.MontoNeto,
			&pr.Descripcion, &pr.Consecutivo, &pr.DocumentoID, &pr.CodigoPago, &pr.ProveedorID); err != nil {
			return nil, fmt.Errorf("cxp: scan pago lote: %w", err)
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

// modoYNumeroDeLote lee cómo se armó el lote y su número. El número hace falta para la referencia
// legible de la remesa («REM 0043-07»), que es lo que una persona busca en el estado de cuenta.
func (r *pgRepository) modoYNumeroDeLote(ctx context.Context, empresaID, loteID string) (string, int64, error) {
	var modo string
	var numero int64
	err := r.pool.QueryRow(ctx,
		`SELECT modo_pago, numero FROM lote_pago WHERE empresa_id = $1::uuid AND id = $2::uuid`,
		empresaID, loteID).Scan(&modo, &numero)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, ErrLoteNoEncontrado
	}
	if err != nil {
		return "", 0, fmt.Errorf("cxp: modo del lote: %w", err)
	}
	return modo, numero, nil
}

// pagosPorRemesa arma la macro de un lote agrupado: una línea por proveedor.
//
// La remesa SIN facturas vivas no se paga. Puede pasar si entre el corte y la bajada de la macro
// alguien anuló lo único que cubría: transferir igual sería mandar plata sin nada que la respalde.
func (r *pgRepository) pagosPorRemesa(ctx context.Context, empresaID, loteID string, numeroLote int64) ([]PagoRow, error) {
	const q = `
		SELECT COALESCE(p.identificacion, ''), p.nombre, COALESCE(p.iban, ''),
		       -- La moneda sale de las facturas que cubre. El modo agrupado exige que sean todas la
		       -- misma: un pago no puede salir mitad en colones y mitad en dólares.
		       MIN(d.moneda), r.monto_crc::text, r.huella, r.numero,
		       -- La nomenclatura de un pago AGRUPADO solo existe si todas las facturas que cubre
		       -- comparten el mismo código. Si mezcla A8 y A9, el pago no es ni una cosa ni la
		       -- otra y va sin código: etiquetarlo con el de la primera diría que ese débito es
		       -- todo comisiones cuando la mitad es planilla, que es justo lo que se quiere evitar.
		       CASE WHEN COUNT(DISTINCT ` + codigoPagoSQL + `) = 1
		            THEN MIN(` + codigoPagoSQL + `) ELSE '' END,
		       p.id::text,
		       -- Los consecutivos de TODAS las facturas que cubre la transferencia (8-dic-2026):
		       -- de acá salen los «FC000671 FC000672 +6» que el proveedor reconoce. Ordenados para
		       -- que el mismo corte baje siempre igual; si no, dos bajadas del mismo archivo
		       -- difieren y nadie sabe cuál subió al banco.
		       array_remove(array_agg(DISTINCT COALESCE(d.consecutivo, '')), '')
		FROM remesa_pago r
		JOIN proveedor p ON p.id = r.proveedor_id
		JOIN documento_cxp d ON d.remesa_id = r.id AND NOT d.bloqueado_para_pago
		LEFT JOIN concepto c ON c.id = d.concepto_id
		LEFT JOIN clasificacion cl ON cl.id = d.clasificacion_id
		WHERE r.empresa_id = $1::uuid AND r.lote_id = $2::uuid
		GROUP BY r.id, r.numero, r.huella, r.monto_crc, p.id, p.identificacion, p.nombre, p.iban
		HAVING COUNT(d.id) > 0
		ORDER BY r.numero`
	rows, err := r.pool.Query(ctx, q, empresaID, loteID)
	if err != nil {
		return nil, fmt.Errorf("cxp: pagos por remesa: %w", err)
	}
	defer rows.Close()
	var out []PagoRow
	for rows.Next() {
		var pr PagoRow
		var numero int
		if err := rows.Scan(&pr.Cedula, &pr.Nombre, &pr.IBAN, &pr.Moneda, &pr.MontoNeto,
			&pr.Descripcion, &numero, &pr.CodigoPago, &pr.ProveedorID, &pr.Consecutivos); err != nil {
			return nil, fmt.Errorf("cxp: scan pago por remesa: %w", err)
		}
		// La referencia legible reemplaza al «FC 000487» de una factura suelta: acá no hay UNA
		// factura que nombrar, y nombrar solo a la primera sería mentir sobre lo que cubre el pago.
		pr.Referencia = ReferenciaRemesa(numeroLote, numero)
		out = append(out, pr)
	}
	return out, rows.Err()
}

// ProgramarAprobados programa en bloque las facturas APROBADAS del corte (fecha de pago = corte)
// y les genera su huella. Se usa al crear el lote para que "aprobada" pueda ir directo al corte.
func (r *pgRepository) ProgramarAprobados(ctx context.Context, empresaID string, ids []string, fecha string) (int64, error) {
	const q = `
		UPDATE documento_cxp
		SET estado = 'PROGRAMADO', fecha_pago_programada = $3::date,
		    huella = 'CXP-' || UPPER(LEFT(REPLACE(id::text, '-', ''), 12)), actualizado_en = now()
		WHERE empresa_id = $1::uuid AND id = ANY($2::uuid[]) AND estado = 'APROBADO'
		  AND NOT bloqueado_para_pago`
	tag, err := r.pool.Exec(ctx, q, empresaID, ids, fecha)
	if err != nil {
		return 0, fmt.Errorf("cxp: programar aprobados: %w", err)
	}
	return tag.RowsAffected(), nil
}

// Reintentar saca una factura REBOTADA de su lote y la vuelve a PROGRAMADO (para un nuevo corte).
//
// LA GUARDA DEL LOTE CERRADO VA EN EL WHERE, no en una lectura previa (mig 0104). Leer el estado
// del lote y después actualizar deja una ventana entre las dos consultas: si alguien cierra el
// lote justo ahí, la factura sale igual de un lote cerrado y el corte deja de cuadrar con la
// macro que se subió al banco. Es la misma razón por la que la guarda de excluir un movimiento
// vive en su WHERE.
func (r *pgRepository) Reintentar(ctx context.Context, empresaID, id string) (int64, error) {
	const q = `UPDATE documento_cxp d SET estado = 'PROGRAMADO', lote_id = NULL, actualizado_en = now()
	           WHERE d.empresa_id = $1::uuid AND d.id = $2::uuid AND d.estado = 'REBOTADA'
	             AND NOT EXISTS (SELECT 1 FROM lote_pago l
	                             WHERE l.id = d.lote_id AND l.estado = 'CERRADO')`
	tag, err := r.pool.Exec(ctx, q, empresaID, id)
	if err != nil {
		return 0, fmt.Errorf("cxp: reintentar: %w", err)
	}
	return tag.RowsAffected(), nil
}

// LoteDeDocumentoEstaCerrado dice si la factura cuelga de un lote cerrado.
//
// Existe solo para EXPLICAR un reintento que no movió nada. La decisión ya la tomó el WHERE de
// arriba; esto contesta «¿por qué no se movió?», porque «0 filas» se ve igual cuando la factura no
// está rebotada que cuando su lote está cerrado, y son dos arreglos distintos.
func (r *pgRepository) LoteDeDocumentoEstaCerrado(ctx context.Context, empresaID, id string) (bool, error) {
	var cerrado bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM documento_cxp d
		               JOIN lote_pago l ON l.id = d.lote_id
		               WHERE d.empresa_id = $1::uuid AND d.id = $2::uuid AND l.estado = 'CERRADO')`,
		empresaID, id).Scan(&cerrado)
	if err != nil {
		return false, fmt.Errorf("cxp: lote del documento cerrado: %w", err)
	}
	return cerrado, nil
}

// CerrarLote da el corte: ABIERTO o APROBADO → CERRADO.
//
// El estado va en el WHERE para que cerrar dos veces no pise la fecha ni el autor del cierre
// bueno. Devuelve 0 filas si el lote ya estaba cerrado o no existe, y el servicio distingue cuál
// de las dos cosas fue.
//
// ── POR QUÉ TAMBIÉN DESDE APROBADO (16-dic-2026) ────────────────────────────────────────────
//
// La mig 0123 dibujó el flujo ABIERTO → EN_APROBACION → APROBADO → CERRADO, pero esta consulta
// se quedó pidiendo ABIERTO, que era el único estado que existía cuando se escribió (mig 0104).
// Resultado: el corte que SÍ recorrió el camino nuevo no se podía cerrar nunca. Y el mensaje
// mentía —0 filas y el lote existiendo se traduce a «lote no encontrado»—, así que quien lo
// intentara se quedaba buscando un corte que tenía delante.
//
// Es justo el estado desde el que hay que cerrar: aprobado es cuando sale la macro, y el cierre
// confirma el día en que el banco debitó lo que esa macro mandó.
//
// ABIERTO se conserva porque es como se cerraron los 66 que ya están cerrados: son de antes del
// paso de aprobación y seguirían sin poder terminarse. EN_APROBACION no entra a propósito —ese
// corte lo tiene la gerencia— ni DESCARTADO, que no se pagó.
func (r *pgRepository) CerrarLote(ctx context.Context, empresaID, loteID, usuarioID, fechaPago string) (int64, error) {
	// `fecha_pago` es el día en que el banco DEBITÓ, y la confirma quien cierra; `cerrado_en` es
	// cuándo se registró el cierre. Casi nunca son el mismo día —el banco aplica el viernes y
	// alguien cierra el lunes—, y confundirlas mete dos o tres días de error en cada factura.
	tag, err := r.pool.Exec(ctx, `
		UPDATE lote_pago
		SET estado = 'CERRADO', cerrado_por = $3::uuid, cerrado_en = now(),
		    fecha_pago = NULLIF($4, '')::date
		WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado IN ('ABIERTO', 'APROBADO')`,
		empresaID, loteID, usuarioID, fechaPago)
	if err != nil {
		return 0, fmt.Errorf("cxp: cerrar lote: %w", err)
	}
	return tag.RowsAffected(), nil
}

// ReabrirLote vuelve CERRADO → ABIERTO dejando el motivo.
//
// NO se borra `cerrado_en` ni `cerrado_por`: que el lote estuvo cerrado alguna vez es parte de lo
// que hay que poder reconstruir. Lo que el lote informa después de esto es «se cerró el día X y se
// reabrió el día Y porque Z».
//
// `fecha_pago` SÍ se borra, y es la diferencia (mig 0128): las otras dos cuentan lo que pasó, pero
// esa AFIRMA que el banco debitó tal día. Si el corte se reabre es porque algo de ese pago estaba
// mal, y dejarla puesta haría que la Recepción siguiera diciéndole a un proveedor «se le pagó el
// 15» mientras el corte vuelve a armarse. La huella del cierre anterior queda en la auditoría.
func (r *pgRepository) ReabrirLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE lote_pago
		SET estado = 'ABIERTO', reabierto_por = $3::uuid, reabierto_en = now(), reapertura_motivo = $4,
		    fecha_pago = NULL
		WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado = 'CERRADO'`,
		empresaID, loteID, usuarioID, motivo)
	if err != nil {
		return 0, fmt.Errorf("cxp: reabrir lote: %w", err)
	}
	return tag.RowsAffected(), nil
}

// DescartarLote bota un corte abierto y suelta sus facturas (mig 0129).
//
// LAS DOS ESCRITURAS VAN EN UNA TRANSACCIÓN, y es la razón de que esto no sea un Exec suelto: si
// se soltaran las facturas y después fallara el UPDATE del corte, quedaría un corte ABIERTO sin
// una sola factura adentro —y nadie sabría si se botó o si se armó vacío—. Al revés es peor: un
// corte DESCARTADO con las facturas todavía amarradas las deja fuera de la bandeja para siempre.
//
// El `estado = 'ABIERTO'` del WHERE es la guarda de verdad: el servicio ya miró el estado, pero
// entre esa consulta y este UPDATE alguien pudo mandar el corte a aprobación. Devuelve 0 y el
// servicio lo traduce.
func (r *pgRepository) DescartarLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("cxp: descartar lote: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE lote_pago
		   SET estado = 'DESCARTADO', descartado_por = $3::uuid, descartado_en = now(),
		       descarte_motivo = $4
		 WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado = 'ABIERTO'`,
		empresaID, loteID, usuarioID, motivo)
	if err != nil {
		return 0, fmt.Errorf("cxp: descartar lote: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, nil
	}

	// Las facturas vuelven enteras: se suelta el lote y nada más. No se les toca el estado —siguen
	// en PROGRAMADO— ni se les escribe la huella de exclusión, que cuenta otra historia.
	if _, err := tx.Exec(ctx, `
		UPDATE documento_cxp
		   SET lote_id = NULL, actualizado_en = now()
		 WHERE empresa_id = $1::uuid AND lote_id = $2::uuid`,
		empresaID, loteID); err != nil {
		return 0, fmt.Errorf("cxp: soltar las facturas del corte descartado: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("cxp: descartar lote: %w", err)
	}
	return tag.RowsAffected(), nil
}

// AgregarAlLote suma facturas a un corte ABIERTO (7-dic-2026).
//
// Reusa la MISMA guarda con que nace el corte —`estado = 'PROGRAMADO' AND lote_id IS NULL`—, y por
// eso agregar no le puede robar una factura a otro corte, ni siquiera a uno cerrado. Lo que no
// califica simplemente no entra, y el servicio compara cuántas pidió contra cuántas entraron.
//
// `estado = 'ABIERTO'` del lote va en el mismo WHERE con un EXISTS: leer el estado antes y escribir
// después deja la ventana por la que alguien manda el corte a aprobación justo en el medio.
func (r *pgRepository) AgregarAlLote(ctx context.Context, empresaID, loteID string, ids []string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("cxp: agregar facturas al corte: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE documento_cxp d
		   SET lote_id = $3::uuid, actualizado_en = now()
		 WHERE d.empresa_id = $1::uuid AND d.id = ANY($2::uuid[])
		   AND d.estado = 'PROGRAMADO' AND d.lote_id IS NULL
		   AND EXISTS (SELECT 1 FROM lote_pago l
		                WHERE l.id = $3::uuid AND l.empresa_id = $1::uuid AND l.estado = 'ABIERTO')`,
		empresaID, ids, loteID)
	if err != nil {
		return 0, fmt.Errorf("cxp: agregar facturas al corte: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, nil
	}
	// LAS REMESAS VAN EN LA MISMA TRANSACCIÓN: una factura agregada sin remesa no sale en la macro,
	// y el corte diría que la paga mientras el banco no la paga. Ver `regenerarRemesas`.
	if err := regenerarSiEsPorProveedor(ctx, tx, empresaID, loteID); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("cxp: agregar facturas al corte: %w", err)
	}
	return tag.RowsAffected(), nil
}

// regenerarSiEsPorProveedor rehace las remesas solo cuando el corte se paga agrupado. En el modo
// FACTURA no hay remesas que rehacer: cada factura es su propia transferencia.
func regenerarSiEsPorProveedor(ctx context.Context, tx pgx.Tx, empresaID, loteID string) error {
	var modo string
	if err := tx.QueryRow(ctx,
		`SELECT modo_pago FROM lote_pago WHERE empresa_id = $1::uuid AND id = $2::uuid`,
		empresaID, loteID).Scan(&modo); err != nil {
		return fmt.Errorf("cxp: modo de pago del corte: %w", err)
	}
	if modo != ModoProveedor {
		return nil
	}
	return regenerarRemesas(ctx, tx, empresaID, loteID)
}

// QuitarDelLote saca una factura de un corte ABIERTO, sin la huella de exclusión.
//
// La huella `excluido_lote_*` significa «la gerencia me sacó de un corte» y alimenta un informe de
// control; escribirla cuando tesorería ordena su propio borrador lo llenaría de hechos que no
// ocurrieron. La factura se queda en PROGRAMADO, lista para el próximo corte.
func (r *pgRepository) QuitarDelLote(ctx context.Context, empresaID, loteID, documentoID string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("cxp: quitar la factura del corte: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE documento_cxp d
		   SET lote_id = NULL, remesa_id = NULL, actualizado_en = now()
		 WHERE d.empresa_id = $1::uuid AND d.lote_id = $2::uuid AND d.id = $3::uuid
		   AND EXISTS (SELECT 1 FROM lote_pago l
		                WHERE l.id = $2::uuid AND l.empresa_id = $1::uuid AND l.estado = 'ABIERTO')`,
		empresaID, loteID, documentoID)
	if err != nil {
		return 0, fmt.Errorf("cxp: quitar la factura del corte: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, nil
	}
	// Sin esto la remesa del proveedor seguiría sumando la factura que acaba de salir, y el banco
	// debitaría de más. Ver `regenerarRemesas`.
	if err := regenerarSiEsPorProveedor(ctx, tx, empresaID, loteID); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("cxp: quitar la factura del corte: %w", err)
	}
	return tag.RowsAffected(), nil
}

// CambiarFechaDeCorte mueve la fecha del corte Y REPROGRAMA SUS FACTURAS, en una transacción.
//
// Las dos cosas van juntas porque son el mismo hecho: la fecha del corte es la fecha en que se
// paga. Cambiar solo la del lote dejaría el papel diciendo «corte del 11» con las facturas
// programadas para el 4 —y la Recepción le contaría al proveedor la vieja—.
func (r *pgRepository) CambiarFechaDeCorte(ctx context.Context, empresaID, loteID, fecha string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("cxp: cambiar la fecha del corte: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE lote_pago SET fecha_corte = $3::date
		 WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado = 'ABIERTO'`,
		empresaID, loteID, fecha)
	if err != nil {
		return 0, fmt.Errorf("cxp: cambiar la fecha del corte: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE documento_cxp SET fecha_pago_programada = $3::date, actualizado_en = now()
		 WHERE empresa_id = $1::uuid AND lote_id = $2::uuid`,
		empresaID, loteID, fecha); err != nil {
		return 0, fmt.Errorf("cxp: reprogramar las facturas del corte: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("cxp: cambiar la fecha del corte: %w", err)
	}
	return tag.RowsAffected(), nil
}

// LoteEstaCerrado explica un cierre/reapertura que no movió nada: distingue «no existe» de «ya
// estaba en ese estado».
func (r *pgRepository) LoteEstaCerrado(ctx context.Context, empresaID, loteID string) (existe, cerrado bool, err error) {
	var estado string
	err = r.pool.QueryRow(ctx,
		`SELECT estado FROM lote_pago WHERE empresa_id = $1::uuid AND id = $2::uuid`,
		empresaID, loteID).Scan(&estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("cxp: estado del lote: %w", err)
	}
	return true, estado == "CERRADO", nil
}
