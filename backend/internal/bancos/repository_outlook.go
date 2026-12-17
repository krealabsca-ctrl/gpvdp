package bancos

// Consultas del outlook anual. El porqué está en outlook.go.

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// ingresoYGastoPorMesSQL trae los dos netos de CADA mes del año.
//
// Por mes y no acumulado: el outlook necesita saber cuáles meses están cerrados para sacar el
// ritmo, y un total del año no permite distinguirlos. Usa `sqlIngresoNeto` y `sqlGastoNeto`, la
// definición única del módulo, para que esta pantalla no pueda discrepar del EBITDA del tablero.
//
// Los JOIN de dimensiones van SIEMPRE, se filtre o no por área: sin ellos la consulta tendría que
// escribirse dos veces y las dos versiones podrían discrepar sobre a quién le toca un gasto. El
// filtro es el que cambia, no la cuenta.
var ingresoYGastoPorMesSQL = `
	SELECT to_char(m.fecha, 'YYYY-MM') AS periodo,
	       ` + sqlIngresoNeto + `::text, ` + sqlGastoNeto + `::text
	FROM movimiento_bancario m
	` + joinConcepto + `
	` + joinClasifParaDimensiones + `
	` + joinDimensiones + `
	WHERE m.empresa_id = $1::uuid AND m.incluido
	  AND EXTRACT(YEAR FROM m.fecha)::int = $2
	  AND (NULLIF($3,'')::uuid IS NULL OR ` + sqlDepartamentoEfectivoID + ` = NULLIF($3,'')::uuid)
	  AND (NULLIF($4,'')::uuid IS NULL OR dep.gerencia_id = NULLIF($4,'')::uuid)
	GROUP BY 1`

// RealPorMesDelAnio trae ingreso y gasto netos de cada mes del año, opcionalmente recortados a un
// departamento o a una gerencia.
func (r *pgRepository) RealPorMesDelAnio(ctx context.Context, empresaID string, anio int, amb AmbitoOutlook) (map[string][2]decimal.Decimal, error) {
	rows, err := r.pool.Query(ctx, ingresoYGastoPorMesSQL, empresaID, anio, amb.DepartamentoID, amb.GerenciaID)
	if err != nil {
		return nil, fmt.Errorf("bancos: real por mes del año: %w", err)
	}
	defer rows.Close()

	out := map[string][2]decimal.Decimal{}
	for rows.Next() {
		var periodo, ing, gas string
		if err := rows.Scan(&periodo, &ing, &gas); err != nil {
			return nil, fmt.Errorf("bancos: scan real del mes: %w", err)
		}
		i, err1 := decimal.NewFromString(ing)
		g, err2 := decimal.NewFromString(gas)
		if err1 != nil || err2 != nil {
			continue
		}
		out[periodo] = [2]decimal.Decimal{i, g}
	}
	return out, rows.Err()
}

// metasPorMesDelAnioSQL junta las DOS mitades de la meta en una sola pasada.
//
// El ingreso sale de `presupuesto_ingreso` (total del mes: `clasificacion_id` NULO) y el gasto de
// los totales por departamento de `presupuesto_departamento`. En los dos casos se toma SOLO el
// total, nunca el desglose: son dos vistas del mismo dinero y sumarlas contaría doble.
//
// FULL OUTER JOIN y no INNER: un mes puede tener meta de gasto y no de ingreso, o al revés, y un
// INNER borraría justo los meses a medio presupuestar —que son los que hay que ver—.
//
// EL INGRESO NO SE RECORTA PORQUE NO SE PUEDE: `presupuesto_ingreso` no tiene departamento —la
// meta de ingreso se declara por partida de cobro, no por área—. Cuando hay ámbito, el ingreso
// presupuestado sale en cero y la pantalla deja de hablar de ingreso; lo que NO se hace es
// devolver el ingreso de toda la empresa junto al gasto de un área, que daría un área con
// superávit de la empresa entera.
const metasPorMesDelAnioSQL = `
	WITH ing AS (
		SELECT periodo, SUM(monto_crc) AS monto
		FROM presupuesto_ingreso
		WHERE empresa_id = $1::uuid AND clasificacion_id IS NULL
		  AND periodo LIKE $2 || '-%'
		  AND NULLIF($3,'') IS NULL AND NULLIF($4,'') IS NULL
		GROUP BY periodo
	), gas AS (
		SELECT p.periodo, SUM(p.monto_crc) AS monto
		FROM presupuesto_departamento p
		JOIN departamento d ON d.id = p.departamento_id
		WHERE p.empresa_id = $1::uuid AND p.clasificacion_id IS NULL
		  AND p.periodo LIKE $2 || '-%'
		  AND (NULLIF($3,'')::uuid IS NULL OR p.departamento_id = NULLIF($3,'')::uuid)
		  AND (NULLIF($4,'')::uuid IS NULL OR d.gerencia_id = NULLIF($4,'')::uuid)
		GROUP BY p.periodo
	)
	SELECT COALESCE(ing.periodo, gas.periodo),
	       COALESCE(ing.monto, 0)::text,
	       COALESCE(gas.monto, 0)::text
	FROM ing FULL OUTER JOIN gas ON gas.periodo = ing.periodo`

// MetasPorMesDelAnio trae la meta de ingreso y el presupuesto de gasto de cada mes.
func (r *pgRepository) MetasPorMesDelAnio(ctx context.Context, empresaID string, anio int, amb AmbitoOutlook) (map[string][2]decimal.Decimal, error) {
	rows, err := r.pool.Query(ctx, metasPorMesDelAnioSQL, empresaID, fmt.Sprintf("%04d", anio), amb.DepartamentoID, amb.GerenciaID)
	if err != nil {
		return nil, fmt.Errorf("bancos: metas por mes del año: %w", err)
	}
	defer rows.Close()

	out := map[string][2]decimal.Decimal{}
	for rows.Next() {
		var periodo, ing, gas string
		if err := rows.Scan(&periodo, &ing, &gas); err != nil {
			return nil, fmt.Errorf("bancos: scan meta del mes: %w", err)
		}
		i, err1 := decimal.NewFromString(ing)
		g, err2 := decimal.NewFromString(gas)
		if err1 != nil || err2 != nil {
			continue
		}
		out[periodo] = [2]decimal.Decimal{i, g}
	}
	return out, rows.Err()
}

// nombreDelAmbitoSQL trae el nombre del área o de la gerencia, para que la pantalla pueda decir
// qué está mirando. Un recorte sin nombre se lee como el total de la empresa.
const nombreDelAmbitoSQL = `
	SELECT COALESCE((SELECT nombre FROM departamento WHERE id = NULLIF($2,'')::uuid AND empresa_id = $1::uuid),
	                (SELECT nombre FROM gerencia     WHERE id = NULLIF($3,'')::uuid AND empresa_id = $1::uuid),
	                '')`

// NombreDelAmbito devuelve cómo se llama el recorte, o "" si no hay ninguno (o no es de esta empresa).
func (r *pgRepository) NombreDelAmbito(ctx context.Context, empresaID string, amb AmbitoOutlook) (string, error) {
	var nombre string
	err := r.pool.QueryRow(ctx, nombreDelAmbitoSQL, empresaID, amb.DepartamentoID, amb.GerenciaID).Scan(&nombre)
	if err != nil {
		return "", fmt.Errorf("bancos: nombre del ámbito: %w", err)
	}
	return nombre, nil
}
