package cxc

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// REAPLICAR EL SALDO A FAVOR
//
// Un cobro se aplica contra los cargos que EXISTEN EN EL MOMENTO en que entra. Lo que no calza
// queda como saldo a favor del cliente, y hasta hoy nada volvía a mirarlo: si el cargo nacía
// después —porque la generación no había corrido para ese período— el pago se quedaba a favor
// para siempre y el contrato aparecía moroso teniéndolo todo pagado.
//
// Medido en Coopeprofa el 28-dic-2026, después de generar 19.879 cargos: ₡254,8 M de ₡308,8 M
// cobrados estaban a favor, y 756 contratos tenían plata a favor Y deuda al mismo tiempo. El
// caso que lo mostró fue CO11779: 12 pagos por ₡60.000, dos cargos por ₡10.000, cero aplicado.
//
// NO SE INVENTA REGLA NUEVA: usa AplicarFIFO, el mismo reparto que usa un cobro al entrar
// (del cargo más viejo al más nuevo, confirmado por la Jefatura). Lo único que cambia es
// CUÁNDO se corre.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// PlanReaplicacion es lo que se haría, antes de tocar un centavo.
type PlanReaplicacion struct {
	// Contratos con plata a favor y cargos sin saldar a la vez.
	Contratos int `json:"contratos"`
	// AFavor: lo que esos contratos tienen sin aplicar.
	AFavor decimal.Decimal `json:"a_favor"`
	// Deuda: lo que esos mismos contratos deben.
	Deuda decimal.Decimal `json:"deuda"`
	// SeAplicaria: el menor de los dos por contrato, sumado. Es la cifra que importa: no se
	// puede aplicar más plata de la que hay, ni más de lo que se debe.
	SeAplicaria decimal.Decimal `json:"se_aplicaria"`
}

// PlanDeReaplicacion mide sin escribir.
func (r *pgRepository) PlanDeReaplicacion(ctx context.Context, empresaID string) (PlanReaplicacion, error) {
	const q = `
		WITH afavor AS (
			SELECT contrato_id, sum(saldo_a_favor) AS plata
			  FROM cobro_cxc
			 WHERE empresa_id = $1::uuid AND contrato_id IS NOT NULL
			   AND saldo_a_favor > 0
			   -- Un cobro reversado no es plata del cliente: devolverlo a los cargos sería
			   -- cobrar dos veces lo mismo.
			   AND estado <> 'REVERSADO'
			 GROUP BY 1
		),
		deuda AS (
			SELECT contrato_id, sum(monto - monto_aplicado) AS saldo
			  FROM cargo_cxc
			 WHERE empresa_id = $1::uuid AND monto > monto_aplicado
			   AND estado <> 'ANULADO'
			 GROUP BY 1
		)
		SELECT count(*), COALESCE(sum(a.plata), 0), COALESCE(sum(d.saldo), 0),
		       COALESCE(sum(least(a.plata, d.saldo)), 0)
		  FROM afavor a JOIN deuda d ON d.contrato_id = a.contrato_id`

	var p PlanReaplicacion
	if err := r.pool.QueryRow(ctx, q, empresaID).
		Scan(&p.Contratos, &p.AFavor, &p.Deuda, &p.SeAplicaria); err != nil {
		return PlanReaplicacion{}, fmt.Errorf("cxc: plan de reaplicación: %w", err)
	}
	return p, nil
}

// ReaplicacionHecha es el resultado de correrla.
type ReaplicacionHecha struct {
	Contratos int             `json:"contratos"`
	Cobros    int             `json:"cobros"`
	Cargos    int             `json:"cargos"`
	Aplicado  decimal.Decimal `json:"aplicado"`
}

// ReaplicarSaldoAFavor reparte la plata que quedó a favor contra los cargos pendientes.
//
// VA CONTRATO POR CONTRATO Y CADA UNO EN SU TRANSACCIÓN. Hacerlo todo en una sola sobre 14.440
// contratos mantendría abiertos cientos de miles de bloqueos de fila, y si fallara al final se
// perdería el trabajo entero. Contrato a contrato, un fallo deja a los anteriores aplicados y
// dice en cuál se detuvo: la plata nunca queda a medio aplicar DENTRO de un contrato, que es la
// unidad donde el cuadre tiene que cerrar.
func (r *pgRepository) ReaplicarSaldoAFavor(ctx context.Context, empresaID string) (ReaplicacionHecha, error) {
	ids, err := r.contratosConPlataYDeuda(ctx, empresaID)
	if err != nil {
		return ReaplicacionHecha{}, err
	}

	hecho := ReaplicacionHecha{Aplicado: decimal.Zero}
	for _, contratoID := range ids {
		n, err := r.reaplicarUnContrato(ctx, empresaID, contratoID, &hecho)
		if err != nil {
			return hecho, fmt.Errorf("cxc: reaplicar contrato %s: %w", contratoID, err)
		}
		if n > 0 {
			hecho.Contratos++
		}
	}
	return hecho, nil
}

func (r *pgRepository) contratosConPlataYDeuda(ctx context.Context, empresaID string) ([]string, error) {
	const q = `
		SELECT DISTINCT c.contrato_id::text
		  FROM cobro_cxc c
		 WHERE c.empresa_id = $1::uuid AND c.contrato_id IS NOT NULL
		   AND c.saldo_a_favor > 0 AND c.estado <> 'REVERSADO'
		   AND EXISTS (
		       SELECT 1 FROM cargo_cxc g
		        WHERE g.contrato_id = c.contrato_id AND g.empresa_id = $1::uuid
		          AND g.monto > g.monto_aplicado AND g.estado <> 'ANULADO')
		 ORDER BY 1`
	filas, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: contratos por reaplicar: %w", err)
	}
	defer filas.Close()
	out := []string{}
	for filas.Next() {
		var id string
		if err := filas.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, filas.Err()
}

// reaplicarUnContrato hace el trabajo de un contrato dentro de una transacción.
func (r *pgRepository) reaplicarUnContrato(
	ctx context.Context, empresaID, contratoID string, hecho *ReaplicacionHecha,
) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// LOS CARGOS SE LEEN CON FOR UPDATE: entre leer y escribir puede entrar un cobro nuevo por
	// la puerta normal y aplicar contra el mismo cargo. Sin el bloqueo, los dos escribirían
	// sobre el mismo saldo y el cargo terminaría sobre-aplicado.
	cargos, err := leerCargosPendientes(ctx, tx, empresaID, contratoID)
	if err != nil {
		return 0, err
	}
	if len(cargos) == 0 {
		return 0, tx.Commit(ctx)
	}

	cobros, err := leerCobrosConSaldo(ctx, tx, empresaID, contratoID)
	if err != nil {
		return 0, err
	}

	aplicadosEnEsteContrato := 0
	for _, cb := range cobros {
		// Se vuelve a filtrar en cada vuelta: el cobro anterior pudo saldar cargos, y
		// AplicarFIFO sobre un cargo ya saldado no haría nada pero sí ensuciaría el conteo.
		res, err := AplicarFIFO(cb.saldo, cargos)
		if err != nil {
			// Un saldo en cero o negativo no es un error del lote: es un cobro que no tiene
			// nada que repartir. Se salta y se sigue con el próximo.
			continue
		}
		if len(res.Aplicaciones) == 0 {
			continue
		}
		for _, a := range res.Aplicaciones {
			if _, err := tx.Exec(ctx, `
				INSERT INTO cobro_aplicacion (empresa_id, cobro_id, cargo_id, monto, parcial)
				VALUES ($1::uuid, $2::uuid, $3::uuid, $4::numeric, $5)`,
				empresaID, cb.id, a.CargoID, a.Monto.String(), a.Parcial); err != nil {
				return 0, fmt.Errorf("registrar la aplicación: %w", err)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE cargo_cxc
				   SET monto_aplicado = monto_aplicado + $3::numeric,
				       estado = CASE
				           WHEN monto_aplicado + $3::numeric >= monto THEN 'SALDADO'
				           WHEN monto_aplicado + $3::numeric > 0 THEN 'PARCIAL'
				           ELSE 'ABIERTO' END,
				       actualizado_en = now()
				 WHERE empresa_id = $1::uuid AND id = $2::uuid`,
				empresaID, a.CargoID, a.Monto.String()); err != nil {
				return 0, fmt.Errorf("actualizar el cargo: %w", err)
			}
			// El espejo en memoria se mueve con la base: si no, el siguiente cobro del mismo
			// contrato volvería a ver el cargo con su saldo viejo y lo sobre-aplicaría.
			for i := range cargos {
				if cargos[i].ID == a.CargoID {
					cargos[i].Aplicado = cargos[i].Aplicado.Add(a.Monto)
					break
				}
			}
			hecho.Cargos++
		}
		if _, err := tx.Exec(ctx, `
			UPDATE cobro_cxc SET saldo_a_favor = $3::numeric, actualizado_en = now()
			 WHERE empresa_id = $1::uuid AND id = $2::uuid`,
			empresaID, cb.id, res.SaldoAFavor.String()); err != nil {
			return 0, fmt.Errorf("actualizar el saldo a favor: %w", err)
		}
		hecho.Cobros++
		hecho.Aplicado = hecho.Aplicado.Add(res.Aplicado)
		aplicadosEnEsteContrato++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("confirmar: %w", err)
	}
	return aplicadosEnEsteContrato, nil
}

type cobroConSaldo struct {
	id    string
	saldo decimal.Decimal
}

func leerCargosPendientes(ctx context.Context, tx pgx.Tx, empresaID, contratoID string) ([]CargoParaAplicar, error) {
	filas, err := tx.Query(ctx, `
		SELECT id::text, periodo, COALESCE(to_char(vence_en,'YYYY-MM-DD'),''), monto, monto_aplicado
		  FROM cargo_cxc
		 WHERE empresa_id = $1::uuid AND contrato_id = $2::uuid
		   AND monto > monto_aplicado AND estado <> 'ANULADO'
		 ORDER BY vence_en, periodo, id
		   FOR UPDATE`, empresaID, contratoID)
	if err != nil {
		return nil, fmt.Errorf("leer cargos: %w", err)
	}
	defer filas.Close()
	out := []CargoParaAplicar{}
	for filas.Next() {
		var c CargoParaAplicar
		if err := filas.Scan(&c.ID, &c.Periodo, &c.VenceEn, &c.Monto, &c.Aplicado); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, filas.Err()
}

func leerCobrosConSaldo(ctx context.Context, tx pgx.Tx, empresaID, contratoID string) ([]cobroConSaldo, error) {
	// LOS COBROS TAMBIÉN EN ORDEN: el más viejo primero. Importa para la trazabilidad —el pago
	// de enero debe quedar contra el cargo de enero— aunque el total aplicado sea el mismo.
	filas, err := tx.Query(ctx, `
		SELECT id::text, saldo_a_favor
		  FROM cobro_cxc
		 WHERE empresa_id = $1::uuid AND contrato_id = $2::uuid
		   AND saldo_a_favor > 0 AND estado <> 'REVERSADO'
		 ORDER BY fecha_pago, consecutivo, id
		   FOR UPDATE`, empresaID, contratoID)
	if err != nil {
		return nil, fmt.Errorf("leer cobros: %w", err)
	}
	defer filas.Close()
	out := []cobroConSaldo{}
	for filas.Next() {
		var c cobroConSaldo
		if err := filas.Scan(&c.id, &c.saldo); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, filas.Err()
}
