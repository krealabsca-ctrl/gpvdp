package bancos

// LECTURA DE LA AUDITORÍA DEL PRESUPUESTO (15-dic-2026).
//
// El sistema venía grabando quién tocaba el presupuesto desde agosto y NADIE podía verlo: no había
// un solo endpoint ni pantalla que leyera `auditoria_evento`. Lo único que se mostraba de un monto
// era su estado actual, así que «¿quién bajó el presupuesto de Operaciones?» no tenía respuesta
// dentro del sistema aunque la respuesta estuviera guardada.

import (
	"context"
	"fmt"
)

// EventoAuditoriaCrudo es una fila de `auditoria_evento` con los nombres ya resueltos y el jsonb
// sin interpretar. La interpretación vive en el servicio, que es donde se puede probar sin base.
type EventoAuditoriaCrudo struct {
	TS            string
	Entidad       string
	Accion        string
	Usuario       string
	Area          string
	Partida       string
	ValorAnterior string
	ValorNuevo    string
}

// EventosDePresupuesto devuelve los movimientos del presupuesto, del más reciente al más viejo.
//
// Las DOS entidades del presupuesto en una sola lista —el gasto autorizado por departamento y la
// meta de ingreso— porque son las dos mitades de la misma decisión y verlas por separado obligaría
// a cruzar dos pantallas para reconstruir una sesión de trabajo.
//
// El id de la entidad significa cosas distintas según cuál sea: en el presupuesto de gasto es el
// DEPARTAMENTO, y en la meta de ingreso es la PARTIDA (el período viaja en el valor, porque no es
// un uuid y la columna sí lo es). De ahí los dos JOIN condicionados.
func (r *pgRepository) EventosDePresupuesto(ctx context.Context, empresaID, deptoID string, limite int) ([]EventoAuditoriaCrudo, error) {
	// El cast del filtro va envuelto en NULLIF para que un filtro vacío no intente convertir ''
	// a uuid: Postgres evalúa el cast aunque el OR de la izquierda ya sea verdadero.
	const q = `
		SELECT
		    to_char(a.ts AT TIME ZONE 'America/Costa_Rica', 'YYYY-MM-DD HH24:MI'),
		    a.entidad,
		    a.accion,
		    COALESCE(NULLIF(u.nombre, ''), u.email, ''),
		    COALESCE(d.nombre, ''),
		    COALESCE(c.nombre, ''),
		    COALESCE(a.valor_anterior::text, ''),
		    COALESCE(a.valor_nuevo::text, '')
		  FROM auditoria_evento a
		  LEFT JOIN usuario u ON u.id = a.usuario_id
		  LEFT JOIN departamento d
		         ON d.id = a.entidad_id AND a.entidad = 'presupuesto_departamento'
		  LEFT JOIN clasificacion c
		         ON c.id = COALESCE(
		                NULLIF(a.valor_nuevo->>'clasificacion_id', '')::uuid,
		                CASE WHEN a.entidad = 'presupuesto_ingreso' THEN a.entidad_id END)
		 WHERE a.empresa_id = $1::uuid
		   AND a.entidad IN ('presupuesto_departamento', 'presupuesto_ingreso')
		   AND (NULLIF($2, '')::uuid IS NULL OR a.entidad_id = NULLIF($2, '')::uuid)
		 ORDER BY a.ts DESC
		 LIMIT $3`

	rows, err := r.pool.Query(ctx, q, empresaID, deptoID, limite)
	if err != nil {
		return nil, fmt.Errorf("bancos: eventos de presupuesto: %w", err)
	}
	defer rows.Close()

	var out []EventoAuditoriaCrudo
	for rows.Next() {
		var e EventoAuditoriaCrudo
		if err := rows.Scan(&e.TS, &e.Entidad, &e.Accion, &e.Usuario, &e.Area, &e.Partida,
			&e.ValorAnterior, &e.ValorNuevo); err != nil {
			return nil, fmt.Errorf("bancos: scan de evento de presupuesto: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
