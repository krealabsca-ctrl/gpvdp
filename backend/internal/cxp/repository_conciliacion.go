package cxp

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// netoAPagarSQL es LA definición de lo que sale del banco por una factura: total menos la
// retención menos los anticipos aplicados. La comparten el archivo de pago y la verificación de
// la huella, para que no puedan divergir.
// netoAPagarSQL es lo que de verdad se le transfiere al proveedor, EN LA MONEDA DE LA FACTURA.
//
// `d.total` y `d.retencion` están en la moneda de la factura; `aa.monto_crc`, como su nombre dice,
// en COLONES. Restarlos sin mirar la moneda era mezclar: a una factura de USD 1.000 con un
// anticipo de ₡100.000 aplicado le quedaba «1000 − 100000» y el GREATEST la dejaba en CERO. El
// proveedor habría recibido una transferencia por nada.
//
// Por eso la resta de anticipos se acota a las facturas en colones. No es una omisión: los
// anticipos SOLO existen en colones —las tres consultas que los listan filtran `moneda = 'CRC'`—,
// así que una factura en dólares no puede tener ninguno, y el service además lo impide al aplicar.
// El día que haya anticipos en dólares, esto tiene que pasar a comparar `aa.moneda = d.moneda`.
// netoAPagarSQL es lo que de verdad se le manda a pagar al banco: total − retención − anticipos.
//
// SIN el `AND d.moneda = 'CRC'` que llevaba hasta el 20-oct-2026 (hallazgo 3.8). Esa condición
// evitaba el error peor —restarle colones a una factura en dólares— pero dejaba otro: una factura
// en dólares con anticipo aplicado **se pagaba completa**, como si el anticipo no existiera. El
// propio comentario del código lo reconocía.
//
// Ya no hace falta, porque ahora la guarda está donde corresponde: `AplicarAnticipo` exige que el
// anticipo y la factura estén en la MISMA moneda, así que todo lo que hay en `anticipo_aplicacion`
// es comparable con el total de su factura por construcción.
//
// `monto_crc` conserva su nombre aunque ahora pueda llevar dólares: son 17 referencias en
// consultas para ganar claridad en un nombre, y el riesgo supera al beneficio. Queda dicho acá y
// en el servicio que el importe está en la moneda de la factura.
// Y resta los PAGOS PARCIALES (mig 0105). Esa resta es la que hace que el saldo sea, sin ninguna
// lógica extra, lo que sale al banco en el próximo corte: la macro usa esta misma expresión.
//
// También es lo que permite que el segundo débito concilie. El primero llegó por 60.000 contra un
// neto de 100.000 y dio MONTO_DIFERENTE; al registrarlo como parcial, el neto pasa a 40.000, y el
// débito que venga por 40.000 calza exacto. Sin esta resta habría que inventar una comparación
// aparte para el resto.
const netoAPagarSQL = `GREATEST(d.total - d.retencion
	- COALESCE((SELECT SUM(aa.monto_crc) FROM anticipo_aplicacion aa
	            WHERE aa.factura_id = d.id AND aa.activo), 0)
	- COALESCE((SELECT SUM(nc.monto) FROM cxp_nota_credito_aplicacion nc
	            WHERE nc.factura_id = d.id AND nc.activo), 0)
	- COALESCE((SELECT SUM(pp.monto) FROM pago_parcial pp
	            WHERE pp.documento_id = d.id AND pp.activo), 0), 0)`

// NetoAPagar devuelve el neto de un documento (mismo cálculo que el archivo de pago).
func (r *pgRepository) NetoAPagar(ctx context.Context, empresaID, docID string) (string, error) {
	const q = `SELECT ` + netoAPagarSQL + `::text FROM documento_cxp d
		WHERE d.empresa_id = $1::uuid AND d.id = $2::uuid`
	var neto string
	err := r.pool.QueryRow(ctx, q, empresaID, docID).Scan(&neto)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrDocumentoNoEncontrado
	}
	if err != nil {
		return "", fmt.Errorf("cxp: neto a pagar: %w", err)
	}
	return neto, nil
}

// condSinCorteEnBorradorSQL deja fuera del archivo del banco lo que está en un corte todavía sin
// aprobar (16-dic-2026).
//
// ── POR QUÉ NO ALCANZABA CON LA GUARDA DE `MacroLote` ───────────────────────────────────────
//
// La mig 0123 puso la llave en un solo lugar: `MacroLote` (`/cxp/lotes/:id/macro`) se niega si el
// corte no está aprobado. Pero el archivo del banco sale por TRES puertas, y las otras dos —el
// archivo por fecha y el archivo por lista de ids— arman las mismas líneas sin mirar el corte.
// Hoy ninguna pantalla las llama, así que la llave no se notaba abierta; eso no las cierra.
//
// La condición es estrecha a propósito: solo descarta la factura que YA ESTÁ en un corte que
// nadie aprobó. La que no tiene corte sigue pasando, que es justo para lo que existen esas dos
// puertas (el archivo suelto, antes de que haya corte).
const condSinCorteEnBorradorSQL = `
		  AND NOT EXISTS (SELECT 1 FROM lote_pago l
		                   WHERE l.id = d.lote_id AND l.estado NOT IN ('APROBADO', 'CERRADO'))`

// DocumentosParaPago devuelve los documentos PROGRAMADOS listos para el archivo de pago.
// fecha "" = todos los programados; con fecha, solo los con pago programado hasta esa fecha.
func (r *pgRepository) DocumentosParaPago(ctx context.Context, empresaID, fecha string) ([]PagoRow, error) {
	const q = `
		SELECT COALESCE(p.identificacion, ''), p.nombre, COALESCE(p.iban, ''), d.moneda,
		       ` + netoAPagarSQL + `::text,
		       COALESCE(d.huella, ''), COALESCE(d.consecutivo, ''), d.id::text
		FROM documento_cxp d
		JOIN proveedor p ON p.id = d.proveedor_id
		-- Defensa en profundidad: aunque Programar ya lo impide, el archivo que va al banco no incluye
		-- lo bloqueado. Es la última puerta antes de que salga plata.
		WHERE d.empresa_id = $1::uuid AND d.estado = 'PROGRAMADO'
		  AND NOT d.bloqueado_para_pago` + condSinCorteEnBorradorSQL + `
		  AND (NULLIF($2, '')::date IS NULL OR d.fecha_pago_programada <= NULLIF($2, '')::date)
		ORDER BY p.nombre`
	rows, err := r.pool.Query(ctx, q, empresaID, fecha)
	if err != nil {
		return nil, fmt.Errorf("cxp: documentos para pago: %w", err)
	}
	defer rows.Close()
	var out []PagoRow
	for rows.Next() {
		var pr PagoRow
		if err := rows.Scan(&pr.Cedula, &pr.Nombre, &pr.IBAN, &pr.Moneda, &pr.MontoNeto,
			&pr.Descripcion, &pr.Consecutivo, &pr.DocumentoID); err != nil {
			return nil, fmt.Errorf("cxp: scan pago: %w", err)
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

// DocumentosParaPagoPorIDs devuelve las líneas de pago de los documentos indicados que
// estén PROGRAMADO (los demás ids se ignoran). Filtra por empresa (tenant-safe).
func (r *pgRepository) DocumentosParaPagoPorIDs(ctx context.Context, empresaID string, ids []string) ([]PagoRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	const q = `
		SELECT COALESCE(p.identificacion, ''), p.nombre, COALESCE(p.iban, ''), d.moneda,
		       ` + netoAPagarSQL + `::text,
		       COALESCE(d.huella, ''), COALESCE(d.consecutivo, ''), d.id::text
		FROM documento_cxp d
		JOIN proveedor p ON p.id = d.proveedor_id
		-- Defensa en profundidad: aunque Programar ya lo impide, el archivo que va al banco no incluye
		-- lo bloqueado. Es la última puerta antes de que salga plata.
		WHERE d.empresa_id = $1::uuid AND d.estado = 'PROGRAMADO'
		  AND NOT d.bloqueado_para_pago` + condSinCorteEnBorradorSQL + `
		  AND d.id = ANY($2::uuid[])
		ORDER BY p.nombre`
	rows, err := r.pool.Query(ctx, q, empresaID, ids)
	if err != nil {
		return nil, fmt.Errorf("cxp: documentos para pago por ids: %w", err)
	}
	defer rows.Close()
	var out []PagoRow
	for rows.Next() {
		var pr PagoRow
		if err := rows.Scan(&pr.Cedula, &pr.Nombre, &pr.IBAN, &pr.Moneda, &pr.MontoNeto,
			&pr.Descripcion, &pr.Consecutivo, &pr.DocumentoID); err != nil {
			return nil, fmt.Errorf("cxp: scan pago por id: %w", err)
		}
		out = append(out, pr)
	}
	return out, rows.Err()
}

// DocumentoPorHuella busca un documento por su huella, solo si está PROGRAMADO o PAGADO.
func (r *pgRepository) DocumentoPorHuella(ctx context.Context, empresaID, huella string) (Documento, error) {
	const q = `SELECT ` + documentoCols + ` ` + documentoFrom + `
		WHERE d.empresa_id = $1::uuid AND d.huella = $2 AND d.estado IN ('PROGRAMADO', 'PAGADO')`
	d, err := scanDocumento(r.pool.QueryRow(ctx, q, empresaID, huella))
	if errors.Is(err, pgx.ErrNoRows) {
		return Documento{}, ErrDocumentoNoEncontrado
	}
	if err != nil {
		return Documento{}, fmt.Errorf("cxp: documento por huella: %w", err)
	}
	return d, nil
}
