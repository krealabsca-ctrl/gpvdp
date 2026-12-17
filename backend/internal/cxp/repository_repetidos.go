package cxp

import (
	"context"
	"fmt"
)

// repetidosSQL arma la lista de grupos. Todo filtra por empresa (tenant-safe).
//
// Las cuatro partes, en orden:
//
//	g      los grupos vivos: mismo proveedor, monto, moneda y fecha, más de uno.
//	nc     las notas de crédito del proveedor que todavía no están anuladas.
//	par    cada NOTA se queda con UN grupo: el más cercano en fecha. El DISTINCT ON es lo que
//	       impide que una sola nota marque cinco meses de un proveedor que factura siempre igual.
//	perfil cuántos montos distintos usa el proveedor sobre cuántas facturas tiene: su forma normal
//	       de facturar, que es lo que separa «raro» de «todos los días».
//
// Los grupos ya revisados se esconden, salvo que hayan CRECIDO desde entonces (ver mig 0140).
const repetidosSQL = `
WITH g AS (
    SELECT d.empresa_id, d.proveedor_id, d.total, d.moneda, d.fecha_emision,
           count(*) AS n, sum(d.total_crc) AS monto
      FROM documento_cxp d
     WHERE d.empresa_id = $1::uuid AND d.tipo = 'CXP'
       AND d.estado NOT IN ('PAGADO', 'ANULADO')
     GROUP BY 1,2,3,4,5
    HAVING count(*) > 1
),
nc AS (
    SELECT id, proveedor_id, total, moneda, fecha_emision, COALESCE(consecutivo, '') AS consecutivo
      FROM documento_cxp
     WHERE empresa_id = $1::uuid AND tipo = 'NOTA_CREDITO' AND estado <> 'ANULADO'
),
-- Paso 1: cada NOTA se queda con UN grupo, el más cercano en fecha.
nota_a_grupo AS (
    SELECT DISTINCT ON (nc.id)
           nc.id AS nota_id, nc.consecutivo AS nota_consecutivo,
           g.proveedor_id, g.total, g.moneda, g.fecha_emision
      FROM nc
      JOIN g ON g.proveedor_id = nc.proveedor_id AND g.total = nc.total AND g.moneda = nc.moneda
            AND abs(g.fecha_emision - nc.fecha_emision) <= $2
     ORDER BY nc.id, abs(g.fecha_emision - nc.fecha_emision), g.fecha_emision
),
-- Paso 2: y cada GRUPO se queda con UNA nota. Hace falta porque el paso 1 solo impide que una
-- nota marque varios grupos, no que VARIAS notas caigan en el mismo. Y pasa: el BAC tiene dos
-- notas de crédito de ₡203,40 que apuntan al mismo grupo del 12 de enero. Sin este paso el LEFT
-- JOIN de abajo devuelve ese grupo DOS VECES, y dos filas idénticas en la pantalla son dos
-- anulaciones donde solo cabía una.
par AS (
    SELECT DISTINCT ON (proveedor_id, total, moneda, fecha_emision) *
      FROM nota_a_grupo
     ORDER BY proveedor_id, total, moneda, fecha_emision, nota_id
),
perfil AS (
    SELECT proveedor_id,
           count(*)::numeric AS facturas,
           count(DISTINCT total)::numeric AS montos
      FROM documento_cxp
     WHERE empresa_id = $1::uuid AND tipo = 'CXP' AND estado NOT IN ('PAGADO', 'ANULADO')
     GROUP BY 1
)
SELECT g.proveedor_id::text, COALESCE(p.nombre, ''), g.total::text, g.moneda,
       to_char(g.fecha_emision, 'YYYY-MM-DD'),
       CASE WHEN par.nota_id IS NOT NULL THEN 1
            WHEN pf.montos / pf.facturas >= 0.7 THEN 2
            WHEN pf.montos / pf.facturas >= 0.3 THEN 3
            ELSE 4 END AS clase,
       COALESCE(par.nota_id::text, ''), COALESCE(par.nota_consecutivo, ''),
       (g.monto - g.monto / g.n)::text AS de_mas
  FROM g
  LEFT JOIN proveedor p ON p.id = g.proveedor_id
  LEFT JOIN perfil pf ON pf.proveedor_id = g.proveedor_id
  LEFT JOIN par ON par.proveedor_id = g.proveedor_id AND par.total = g.total
                AND par.moneda = g.moneda AND par.fecha_emision = g.fecha_emision
 WHERE NOT EXISTS (
        SELECT 1 FROM cxp_repetido_revisado r
         WHERE r.empresa_id = g.empresa_id AND r.proveedor_id = g.proveedor_id
           AND r.total = g.total AND r.moneda = g.moneda AND r.fecha_emision = g.fecha_emision
           AND r.documentos >= g.n)
 ORDER BY clase, (g.monto - g.monto / g.n) DESC, p.nombre`

// Repetidos devuelve los grupos de facturas repetidas, los accionables primero.
func (r *pgRepository) Repetidos(ctx context.Context, empresaID string) ([]GrupoRepetido, error) {
	rows, err := r.pool.Query(ctx, repetidosSQL, empresaID, diasParaEmparejarNota)
	if err != nil {
		return nil, fmt.Errorf("cxp: repetidos: %w", err)
	}
	defer rows.Close()
	grupos := make([]GrupoRepetido, 0)
	for rows.Next() {
		var g GrupoRepetido
		if err := rows.Scan(&g.ProveedorID, &g.Proveedor, &g.Total, &g.Moneda, &g.FechaEmision,
			&g.Clase, &g.NotaCreditoID, &g.NotaCredito, &g.DeMas); err != nil {
			return nil, fmt.Errorf("cxp: scan repetido: %w", err)
		}
		grupos = append(grupos, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Las facturas de cada grupo, en una sola consulta: con una por grupo, 137 grupos son 137
	// viajes a la base cada vez que alguien abre la pantalla.
	if len(grupos) > 0 {
		if err := r.cargarDocumentosDeRepetidos(ctx, empresaID, grupos); err != nil {
			return nil, err
		}
	}
	return grupos, nil
}

// cargarDocumentosDeRepetidos llena las facturas de cada grupo con UNA consulta.
func (r *pgRepository) cargarDocumentosDeRepetidos(ctx context.Context, empresaID string, grupos []GrupoRepetido) error {
	const q = `
		SELECT d.proveedor_id::text, d.total::text, d.moneda, to_char(d.fecha_emision,'YYYY-MM-DD'),
		       d.id::text, COALESCE(d.consecutivo,''), d.estado, COALESCE(d.descripcion,''),
		       d.bloqueado_para_pago
		  FROM documento_cxp d
		 WHERE d.empresa_id = $1::uuid AND d.tipo = 'CXP' AND d.estado NOT IN ('PAGADO','ANULADO')
		   AND (d.proveedor_id, d.total, d.moneda, d.fecha_emision) IN (
		       SELECT proveedor_id, total, moneda, fecha_emision FROM documento_cxp
		        WHERE empresa_id = $1::uuid AND tipo = 'CXP' AND estado NOT IN ('PAGADO','ANULADO')
		        GROUP BY 1,2,3,4 HAVING count(*) > 1)
		 ORDER BY d.consecutivo`
	rows, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return fmt.Errorf("cxp: documentos de repetidos: %w", err)
	}
	defer rows.Close()
	porGrupo := map[string][]DocumentoRepetido{}
	for rows.Next() {
		var prov, total, moneda, fecha string
		var d DocumentoRepetido
		if err := rows.Scan(&prov, &total, &moneda, &fecha, &d.ID, &d.Consecutivo, &d.Estado,
			&d.Descripcion, &d.Bloqueado); err != nil {
			return fmt.Errorf("cxp: scan documento repetido: %w", err)
		}
		porGrupo[claveGrupo(prov, total, moneda, fecha)] = append(
			porGrupo[claveGrupo(prov, total, moneda, fecha)], d)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range grupos {
		grupos[i].Documentos = porGrupo[claveGrupo(
			grupos[i].ProveedorID, grupos[i].Total, grupos[i].Moneda, grupos[i].FechaEmision)]
	}
	return nil
}

// claveGrupo arma la clave con la que se reparten las facturas a su grupo. El total viaja como el
// texto que devuelve numeric, idéntico en las dos consultas, así que no hay que redondear nada.
func claveGrupo(proveedorID, total, moneda, fecha string) string {
	return proveedorID + "|" + total + "|" + moneda + "|" + fecha
}

// MarcarRepetidoRevisado deja constancia de que alguien miró el grupo y lo dio por bueno.
// Si el grupo crece después, vuelve a aparecer (la cantidad es parte de lo que se guarda).
func (r *pgRepository) MarcarRepetidoRevisado(ctx context.Context, empresaID, proveedorID, total, moneda, fecha string, documentos int, nota, usuarioID string) error {
	const q = `
		INSERT INTO cxp_repetido_revisado
		       (empresa_id, proveedor_id, total, moneda, fecha_emision, documentos, nota, revisado_por)
		VALUES ($1::uuid, $2::uuid, $3::numeric, $4, $5::date, $6, NULLIF($7,''), $8::uuid)
		ON CONFLICT (empresa_id, proveedor_id, total, moneda, fecha_emision)
		DO UPDATE SET documentos = EXCLUDED.documentos, nota = EXCLUDED.nota,
		              revisado_por = EXCLUDED.revisado_por, revisado_en = now()`
	_, err := r.pool.Exec(ctx, q, empresaID, proveedorID, total, moneda, fecha, documentos, nota, usuarioID)
	if err != nil {
		return fmt.Errorf("cxp: marcar repetido revisado: %w", err)
	}
	return nil
}

// DocumentosDelGrupo devuelve los ids vivos del grupo. Es el guardarraíl de la anulación: antes de
// anular se comprueba que el documento sea de ESE grupo y que no sea el último que queda.
func (r *pgRepository) DocumentosDelGrupo(ctx context.Context, empresaID, proveedorID, total, moneda, fecha string) ([]string, error) {
	const q = `
		SELECT id::text FROM documento_cxp
		 WHERE empresa_id = $1::uuid AND proveedor_id = $2::uuid AND tipo = 'CXP'
		   AND total = $3::numeric AND moneda = $4 AND fecha_emision = $5::date
		   AND estado NOT IN ('PAGADO','ANULADO')
		 ORDER BY consecutivo`
	rows, err := r.pool.Query(ctx, q, empresaID, proveedorID, total, moneda, fecha)
	if err != nil {
		return nil, fmt.Errorf("cxp: documentos del grupo: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
