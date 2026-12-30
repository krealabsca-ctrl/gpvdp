package cxc

import (
	"context"
	"errors"
	"fmt"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// EL CATÁLOGO DE VENDEDORES, para repartirlos en equipos.
//
// Pedido por la Jefatura el 28-dic-2026, después de ver que solo 2 de 88 tenían equipo.
//
// ─────────────────────────── POR QUÉ NO BASTABA EL REPORTE ───────────────────────────
//
// El selector de equipo vivía DENTRO de la fila del reporte de Vendedores, y ese reporte solo
// lista a quien colocó dentro del período que se esté viendo. Con los números reales:
//
//	88  vendedores en el catálogo
//	27  colocaron algo en 2026
//	11  colocaron en noviembre
//	61  su última venta fue antes de 2026 (el más viejo, abril de 2017)
//
// A esos 61 no se llegaba por ninguna vía: no aparecen en ningún período reciente. Había que
// retroceder año por año hasta dar con cada uno. Por eso la lista sale del CATÁLOGO y no del
// reporte.
//
// Y por eso cada fila trae su última venta: con 61 inactivos, lo primero que hay que poder ver
// es a quién no vale la pena clasificar.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// VendedorDelCatalogo: una persona, su equipo y lo suficiente para decidir si clasificarla.
type VendedorDelCatalogo struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	// CategoriaID y CategoriaNombre: vacíos cuando no tiene equipo.
	CategoriaID     string `json:"categoria_id"`
	CategoriaNombre string `json:"categoria_nombre"`

	// Contratos: cuántas ventas tiene en total, de toda la historia.
	Contratos int `json:"contratos"`
	// UltimaVenta: AAAA-MM-DD, vacío si nunca colocó. Es lo que separa a quien hay que
	// clasificar de quien dejó de vender hace años.
	UltimaVenta string `json:"ultima_venta"`
	Activo      bool   `json:"activo"`
	// FechaSalida: el día en que dejó la empresa, vacío si sigue. No es solo un rótulo: es la
	// fecha hasta la que comisiona, así que la pantalla tiene que poder mostrarla donde se
	// decide reactivarlo.
	FechaSalida string `json:"fecha_salida"`
}

// CatalogoDeVendedores: todos, con o sin equipo, con o sin ventas recientes.
func (r *pgRepository) CatalogoDeVendedores(ctx context.Context, empresaID string) (
	[]VendedorDelCatalogo, error) {

	const q = `
		SELECT v.id,
		       v.nombre,
		       COALESCE(v.categoria_id::text, ''),
		       COALESCE(cat.nombre, ''),
		       COALESCE(k.contratos, 0)::int,
		       COALESCE(to_char(k.ultima, 'YYYY-MM-DD'), ''),
		       COALESCE(v.activo, true),
		       COALESCE(to_char(v.fecha_salida, 'YYYY-MM-DD'), '')
		  FROM cxc_vendedor v
		  LEFT JOIN cxc_categoria_vendedor cat
		         ON cat.id = v.categoria_id AND cat.empresa_id = v.empresa_id
		  LEFT JOIN LATERAL (
		      SELECT count(*) AS contratos, max(c.fecha_inicial) AS ultima
		        FROM contrato_cxc c
		       WHERE c.vendedor_id = v.id AND c.empresa_id = $1::uuid
		  ) k ON true
		 WHERE v.empresa_id = $1::uuid
		 ORDER BY v.nombre`

	filas, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: catálogo de vendedores: %w", err)
	}
	defer filas.Close()

	out := []VendedorDelCatalogo{}
	for filas.Next() {
		var v VendedorDelCatalogo
		if err := filas.Scan(&v.ID, &v.Nombre, &v.CategoriaID, &v.CategoriaNombre,
			&v.Contratos, &v.UltimaVenta, &v.Activo, &v.FechaSalida); err != nil {
			return nil, fmt.Errorf("cxc: leer vendedor del catálogo: %w", err)
		}
		out = append(out, v)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("cxc: recorrer el catálogo: %w", err)
	}
	return out, nil
}

// AsignarCategoriaEnLote mete a varias personas en un equipo de una sola pasada. Con catID
// vacío las saca del suyo.
//
// VA EN UNA SOLA SENTENCIA y no en un bucle de updates: o entran todos o no entra ninguno. Un
// lote a medias sobre la regla que reparte dinero dejaría a parte de la gente en un equipo y a
// parte en otro, sin forma de saber dónde se cortó.
func (r *pgRepository) AsignarCategoriaEnLote(ctx context.Context, empresaID, catID string,
	vendedorIDs []string) (int, error) {

	if len(vendedorIDs) == 0 {
		return 0, errors.New("no se marcó ningún vendedor")
	}

	// La categoría se valida ANTES de tocar a nadie: un uuid que no existe en esta empresa
	// dejaría a todo el lote apuntando a la nada.
	var cat any
	if catID != "" {
		var existe bool
		if err := r.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM cxc_categoria_vendedor
			                 WHERE id = $2::uuid AND empresa_id = $1::uuid)`,
			empresaID, catID).Scan(&existe); err != nil {
			return 0, fmt.Errorf("cxc: validar la categoría: %w", err)
		}
		if !existe {
			return 0, errors.New("esa categoría no existe en esta empresa")
		}
		cat = catID
	}

	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_vendedor SET categoria_id = $2::uuid, actualizado_en = now()
		 WHERE empresa_id = $1::uuid AND id = ANY($3::uuid[])`,
		empresaID, cat, vendedorIDs)
	if err != nil {
		return 0, fmt.Errorf("cxc: asignar categoría en lote: %w", err)
	}
	// El conteo es el de filas que DE VERDAD cambiaron en esta empresa: si llegaran ids de
	// otra, la pantalla tiene que poder decir «se movieron 3 de los 5 que marcó» en vez de
	// confirmar cinco.
	return int(ct.RowsAffected()), nil
}
