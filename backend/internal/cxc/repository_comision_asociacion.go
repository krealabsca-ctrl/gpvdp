package cxc

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// LA COMISIÓN QUE COBRA CADA ASOCIACIÓN
//
// Preguntada la Jefatura si las asociaciones cobran todas lo mismo (28-dic-2026): «varía por
// asociación».
//
// Antes el descuento vivía solo en la forma de pago: UN número para «Descuento por Asociación
// Solidarista» y sus 4.772 contratos repartidos en 36 asociaciones. Con comisiones distintas
// ese número no puede ser cierto para todas.
//
// LA CASCADA: manda la comisión de la asociación; sin declarar, cae a la de su forma de pago.
// Y sin declarar NO es lo mismo que declarada en cero —una asociación que no cobra nada es una
// decisión, no un vacío—, por eso la columna admite NULL.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// AsociacionConComision es una asociación con lo que cobra y lo que pesa.
type AsociacionConComision struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	// Comision vacío significa «sin declarar»: hereda la de su forma de pago. Es un string y
	// no un decimal para poder distinguir el vacío del cero.
	Comision  string `json:"comision_pct"`
	Contratos int    `json:"contratos"`
	// HeredaDe: qué comisión se le aplica hoy si no tiene la suya. Se manda calculada para que
	// la pantalla no tenga que repetir la cascada y arriesgarse a decir otra cosa.
	HeredaDe string `json:"hereda_de"`
	Activa   bool   `json:"activa"`
}

// ComisionesDeAsociaciones lista las asociaciones con su comisión y la que heredarían.
func (r *pgRepository) ComisionesDeAsociaciones(ctx context.Context, empresaID string) ([]AsociacionConComision, error) {
	const q = `
		SELECT a.id::text, a.nombre,
		       COALESCE(a.comision_pct::text, ''),
		       COALESCE(k.contratos, 0)::int,
		       -- Lo que heredaría: la comisión del canal que más usan sus contratos. Una
		       -- asociación sin contratos no hereda nada que se pueda nombrar.
		       COALESCE(k.hereda::text, ''),
		       COALESCE(a.activa, true)
		  FROM cxc_asociacion a
		  LEFT JOIN LATERAL (
		      SELECT count(*) AS contratos,
		             mode() WITHIN GROUP (ORDER BY COALESCE(fp.descuento_pct, 0)) AS hereda
		        FROM contrato_cxc c
		        LEFT JOIN cxc_forma_pago fp ON fp.id = c.forma_pago_id
		       WHERE c.asociacion_id = a.id AND c.empresa_id = $1::uuid
		  ) k ON true
		 WHERE a.empresa_id = $1::uuid
		 ORDER BY COALESCE(k.contratos, 0) DESC, a.nombre`

	filas, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: comisiones de asociaciones: %w", err)
	}
	defer filas.Close()

	out := []AsociacionConComision{}
	for filas.Next() {
		var a AsociacionConComision
		if err := filas.Scan(&a.ID, &a.Nombre, &a.Comision, &a.Contratos, &a.HeredaDe, &a.Activa); err != nil {
			return nil, fmt.Errorf("cxc: leer comisión de asociación: %w", err)
		}
		out = append(out, a)
	}
	return out, filas.Err()
}

// GuardarComisionAsociacion fija (o borra, con comision vacío) lo que cobra una asociación.
func (r *pgRepository) GuardarComisionAsociacion(ctx context.Context, empresaID, asociacionID, comision string) error {
	// EL VACÍO BORRA, NO PONE CERO. Quien limpia la casilla está diciendo «que vuelva a regirse
	// por su forma de pago», no «esta asociación no cobra nada»: son dos cosas distintas y la
	// segunda se escribe poniendo un 0.
	var valor any
	if comision == "" {
		valor = nil
	} else {
		d, err := decimal.NewFromString(comision)
		if err != nil || d.IsNegative() || d.GreaterThan(decimal.NewFromInt(100)) {
			return &ErrParametroInvalido{
				Clave: "comisión de la asociación", Motivo: "tiene que ser un porcentaje entre 0 y 100",
			}
		}
		valor = d.String()
	}

	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_asociacion
		   SET comision_pct = $3::numeric, actualizado_en = now()
		 WHERE empresa_id = $1::uuid AND id = $2::uuid`, empresaID, asociacionID, valor)
	if err != nil {
		return fmt.Errorf("cxc: guardar comisión de asociación: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrAsociacionNoEncontrada
	}
	return nil
}
