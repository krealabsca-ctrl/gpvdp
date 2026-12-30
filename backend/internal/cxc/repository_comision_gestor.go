package cxc

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// LA COMISIÓN DEL GESTOR DE COBROS
//
// Regla confirmada por la Jefatura el 28-dic-2026: «un % de lo que recuperó». El porcentaje
// vive en el parámetro COMISION_GESTOR_PCT y nace vacío: sin él, el cuadro muestra lo
// recuperado por cada gestor y NO calcula plata. Eso es deliberado — una planilla con un
// porcentaje que nadie declaró es peor que una planilla vacía.
//
// ── LO QUE ESTE CÁLCULO NO PUEDE SABER ──────────────────────────────────────────────────────
// El gestor cuelga del CONTRATO, no del cobro: no existe historial de quién tenía cada contrato
// en cada fecha. Así que esto mide «lo que entró en la cartera que el gestor tiene HOY», no
// «lo que entró mientras la tenía». Si se reparte la cartera a mitad de período, la comisión
// de los períodos ya cerrados cambia de dueño. El cuadro lo dice en pantalla con todas sus
// letras; esconderlo sería lo grave.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// ComisionDeGestor es la fila de un gestor en el cuadro.
type ComisionDeGestor struct {
	GestorID string `json:"gestor_id"`
	Nombre   string `json:"nombre"`

	// Contratos que tiene asignados hoy.
	Contratos int `json:"contratos"`
	// Cobros y plata que entraron en esos contratos dentro del período.
	Cobros     int             `json:"cobros"`
	Recuperado decimal.Decimal `json:"recuperado"`
	// DelVencido: la parte de lo recuperado que correspondía a cargos ya vencidos cuando
	// empezó el período. Se muestra siempre aunque la comisión sea sobre el total: es la
	// diferencia entre cobrar y esperar a que caiga solo.
	DelVencido decimal.Decimal `json:"del_vencido"`

	// Pct es el porcentaje aplicado; vacío si no está declarado.
	Pct string `json:"pct"`
	// LeToca es lo que hay que pagarle. Cero mientras no haya porcentaje declarado.
	LeToca decimal.Decimal `json:"le_toca"`
}

// ComisionesDeGestores es el cuadro completo de un período.
type ComisionesDeGestores struct {
	Desde string `json:"desde"`
	Hasta string `json:"hasta"`
	// Pct declarado para la empresa; vacío = no se calcula.
	Pct      string             `json:"pct"`
	Gestores []ComisionDeGestor `json:"gestores"`

	TotalRecuperado decimal.Decimal `json:"total_recuperado"`
	TotalDelVencido decimal.Decimal `json:"total_del_vencido"`
	TotalLeToca     decimal.Decimal `json:"total_le_toca"`

	// SinGestor: plata que entró en contratos que no tienen gestor asignado. No comisiona a
	// nadie y por eso va aparte: si se sumara al total, el cuadro no cuadraría contra caja.
	SinGestor decimal.Decimal `json:"sin_gestor"`
}

// ComisionesDeGestoresDe arma el cuadro del período.
func (r *pgRepository) ComisionesDeGestoresDe(
	ctx context.Context, empresaID, desde, hasta, pct string,
) (ComisionesDeGestores, error) {
	out := ComisionesDeGestores{
		Desde: desde, Hasta: hasta, Pct: pct, Gestores: []ComisionDeGestor{},
		TotalRecuperado: decimal.Zero, TotalDelVencido: decimal.Zero,
		TotalLeToca: decimal.Zero, SinGestor: decimal.Zero,
	}

	// Se cuenta el cobro, no la aplicación: lo que comisiona es la plata que ENTRÓ en el
	// período. Un pago que queda a favor porque aún no hay cargo igual lo recuperó el gestor.
	const q = `
		WITH plata AS (
			SELECT k.gestor_id,
			       count(*)                     AS cobros,
			       sum(co.monto)                AS recuperado,
			       -- Del vencido: el cobro cubre cargos que ya habían vencido ANTES de que
			       -- empezara el período. Se mide contra el cargo más viejo sin saldar, que es
			       -- lo que el gestor tuvo que ir a perseguir.
			       sum(co.monto) FILTER (
			           WHERE EXISTS (
			               SELECT 1 FROM cargo_cxc g
			                WHERE g.contrato_id = k.id AND g.empresa_id = k.empresa_id
			                  AND g.vence_en < $2::date AND g.estado <> 'ANULADO')
			       ) AS del_vencido
			  FROM cobro_cxc co
			  JOIN contrato_cxc k ON k.id = co.contrato_id AND k.empresa_id = co.empresa_id
			 WHERE co.empresa_id = $1::uuid
			   AND co.fecha_pago BETWEEN $2::date AND $3::date
			   -- Un cobro reversado no es plata recuperada: comisionarlo sería pagar por un
			   -- pago que se deshizo.
			   AND co.estado <> 'REVERSADO'
			 GROUP BY 1
		),
		cartera AS (
			SELECT gestor_id, count(*) AS contratos
			  FROM contrato_cxc
			 WHERE empresa_id = $1::uuid AND gestor_id IS NOT NULL
			 GROUP BY 1
		)
		SELECT g.id::text, g.nombre,
		       COALESCE(c.contratos, 0),
		       COALESCE(p.cobros, 0),
		       COALESCE(p.recuperado, 0),
		       COALESCE(p.del_vencido, 0)
		  FROM cxc_gestor g
		  LEFT JOIN plata   p ON p.gestor_id = g.id
		  LEFT JOIN cartera c ON c.gestor_id = g.id
		 WHERE g.empresa_id = $1::uuid
		   -- Un gestor sin cartera y sin plata no va en la planilla: ocuparía una fila para
		   -- decir cero.
		   AND (COALESCE(c.contratos, 0) > 0 OR COALESCE(p.recuperado, 0) > 0)
		 ORDER BY COALESCE(p.recuperado, 0) DESC, g.nombre`

	filas, err := r.pool.Query(ctx, q, empresaID, desde, hasta)
	if err != nil {
		return out, fmt.Errorf("cxc: comisiones de gestores: %w", err)
	}
	defer filas.Close()

	porcentaje := decimal.Zero
	if pct != "" {
		if p, err := decimal.NewFromString(pct); err == nil {
			porcentaje = p.Div(decimal.NewFromInt(100))
		}
	}

	for filas.Next() {
		var g ComisionDeGestor
		if err := filas.Scan(&g.GestorID, &g.Nombre, &g.Contratos, &g.Cobros,
			&g.Recuperado, &g.DelVencido); err != nil {
			return out, err
		}
		g.Pct = pct
		// Sin porcentaje declarado el cuadro informa y no paga.
		g.LeToca = decimal.Zero
		if pct != "" {
			g.LeToca = g.Recuperado.Mul(porcentaje).Round(2)
		}
		out.Gestores = append(out.Gestores, g)
		out.TotalRecuperado = out.TotalRecuperado.Add(g.Recuperado)
		out.TotalDelVencido = out.TotalDelVencido.Add(g.DelVencido)
		out.TotalLeToca = out.TotalLeToca.Add(g.LeToca)
	}
	if err := filas.Err(); err != nil {
		return out, err
	}

	// La plata sin dueño se mide aparte y se muestra: si se callara, el cuadro parecería
	// cubrir toda la caja del período y no la cubre.
	if err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(sum(co.monto), 0)
		  FROM cobro_cxc co
		  LEFT JOIN contrato_cxc k ON k.id = co.contrato_id AND k.empresa_id = co.empresa_id
		 WHERE co.empresa_id = $1::uuid
		   AND co.fecha_pago BETWEEN $2::date AND $3::date
		   AND co.estado <> 'REVERSADO'
		   AND (k.id IS NULL OR k.gestor_id IS NULL)`,
		empresaID, desde, hasta).Scan(&out.SinGestor); err != nil {
		return out, fmt.Errorf("cxc: plata sin gestor: %w", err)
	}
	return out, nil
}
