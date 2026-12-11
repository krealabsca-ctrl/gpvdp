package nomina

// Consultas del estudio de costo de planilla. El porqué está en costo_planilla.go.
//
// Todas filtran por empresa_id y descartan las corridas ANULADAS, igual que el dashboard: una
// corrida anulada no costó nada y sumarla inventaría planilla que nunca salió.

import (
	"context"
	"fmt"
)

// lineasDelRangoSQL es el recorte común: las colillas vivas de los meses del rango.
//
// Se declara una sola vez y las tres consultas lo comparten para que no puedan divergir: si una
// contara las anuladas y otra no, los totales de la pantalla no cuadrarían entre sí y no habría
// forma de saber cuál de las dos miente.
const lineasDelRangoSQL = `
	SELECT cl.empleado_id, cl.nombre, cl.identificacion, cl.departamento, cl.puesto,
	       cl.salario_base, cl.bruto, cl.base_ccss, cl.ccss_obrero, cl.renta, cl.neto,
	       cl.patronal, cl.prov_aguinaldo, cl.prov_vacaciones, cl.prov_cesantia,
	       cl.tratamiento, cl.detalle, c.anio, c.mes
	  FROM corrida_linea cl JOIN corrida_nomina c ON c.id = cl.corrida_id
	 WHERE cl.empresa_id = $1::uuid AND c.estado <> 'ANULADA'
	   AND make_date(c.anio, c.mes, 1) BETWEEN $2::date AND $3::date`

// CostoPorPersona agrega el rango por empleado y le suma los aportes de pensión y FCL.
//
// Los aportes se identifican por PREFIJO de nombre («CCSS · IVM (»), que el servicio arma desde
// el CÓDIGO del parámetro. El renglón del detalle guarda el nombre con el porcentaje pegado al
// final, así que el prefijo es lo que sobrevive a un cambio de porcentaje a mitad de año: con el
// nombre completo, cambiar 5,58 % a 5,60 % dejaría de sumar el renglón nuevo sin que nadie lo note.
//
// Los aportes van en un CTE agregado y NO en una subconsulta por fila: esa fue exactamente la
// causa de la latencia de CxP y Bancos (591.798 bloques por recorrer el detalle una vez por
// empleado en vez de una vez en total).
func (r *pgRepository) CostoPorPersona(ctx context.Context, empresaID, desde, hasta string,
	prefijosPension, prefijosFCL []string) ([]CostoPersonaFila, error) {
	q := `
		WITH lineas AS (` + lineasDelRangoSQL + `
		), aportes AS (
			SELECT l.empleado_id,
			       COALESCE(SUM((d->>'monto')::numeric)
			           FILTER (WHERE d->>'nombre' LIKE ANY($4::text[])), 0) AS pension,
			       COALESCE(SUM((d->>'monto')::numeric)
			           FILTER (WHERE d->>'nombre' LIKE ANY($5::text[])), 0) AS fcl
			  FROM lineas l
			  CROSS JOIN LATERAL jsonb_array_elements(COALESCE(l.detalle, '[]'::jsonb)) d
			 GROUP BY l.empleado_id
		)
		SELECT l.empleado_id::text,
		       (ARRAY_AGG(l.nombre ORDER BY l.anio DESC, l.mes DESC))[1],
		       (ARRAY_AGG(l.identificacion ORDER BY l.anio DESC, l.mes DESC))[1],
		       COALESCE(NULLIF((ARRAY_AGG(l.departamento ORDER BY l.anio DESC, l.mes DESC))[1], ''),
		                'Sin departamento'),
		       COALESCE((ARRAY_AGG(l.puesto ORDER BY l.anio DESC, l.mes DESC))[1], ''),
		       (ARRAY_AGG(l.salario_base ORDER BY l.anio DESC, l.mes DESC))[1]::text,
		       COALESCE(SUM(l.bruto) FILTER (WHERE l.tratamiento <> 'ADELANTO'), 0)::text,
		       COALESCE(SUM(l.base_ccss), 0)::text,
		       COALESCE(SUM(l.ccss_obrero), 0)::text,
		       COALESCE(SUM(l.renta), 0)::text,
		       COALESCE(SUM(l.neto), 0)::text,
		       COALESCE(SUM(l.patronal), 0)::text,
		       COALESCE(SUM(l.prov_aguinaldo), 0)::text,
		       COALESCE(SUM(l.prov_vacaciones), 0)::text,
		       COALESCE(SUM(l.prov_cesantia), 0)::text,
		       COALESCE(MAX(a.pension), 0)::text,
		       COALESCE(MAX(a.fcl), 0)::text
		  FROM lineas l LEFT JOIN aportes a ON a.empleado_id = l.empleado_id
		 GROUP BY l.empleado_id
		 ORDER BY 2`
	rows, err := r.pool.Query(ctx, q, empresaID, desde, hasta, prefijosPension, prefijosFCL)
	if err != nil {
		return nil, fmt.Errorf("nomina: costo por persona: %w", err)
	}
	defer rows.Close()
	items := make([]CostoPersonaFila, 0, 32)
	for rows.Next() {
		var f CostoPersonaFila
		if err := rows.Scan(&f.EmpleadoID, &f.Nombre, &f.Identificacion, &f.Departamento, &f.Puesto,
			&f.SalarioBase, &f.Bruto, &f.BaseCCSS, &f.CCSSObrero, &f.Renta, &f.Neto, &f.Patronal,
			&f.ProvAguinaldo, &f.ProvVacaciones, &f.ProvCesantia,
			&f.AportePension, &f.AporteFCL); err != nil {
			return nil, fmt.Errorf("nomina: scan costo por persona: %w", err)
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

// CargasDelRango abre las cargas sociales del rango renglón por renglón, de los dos lados.
//
// El nombre ya trae el porcentaje adentro porque así lo guardó la colilla: lo que se muestra es
// lo que de verdad se cobró ese mes, no lo que el parámetro de hoy diría que se cobraría.
func (r *pgRepository) CargasDelRango(ctx context.Context, empresaID, desde, hasta string) ([]CargaFila, error) {
	q := `
		WITH lineas AS (` + lineasDelRangoSQL + `
		)
		SELECT CASE d->>'tipo' WHEN 'PATRONAL' THEN 'PATRONAL' ELSE 'OBRERO' END AS lado,
		       d->>'nombre',
		       SUM((d->>'monto')::numeric)::text
		  FROM lineas l
		  CROSS JOIN LATERAL jsonb_array_elements(COALESCE(l.detalle, '[]'::jsonb)) d
		 WHERE d->>'tipo' IN ('PATRONAL', 'CCSS')
		 GROUP BY 1, 2
		 ORDER BY 1, SUM((d->>'monto')::numeric) DESC`
	rows, err := r.pool.Query(ctx, q, empresaID, desde, hasta)
	if err != nil {
		return nil, fmt.Errorf("nomina: cargas del rango: %w", err)
	}
	defer rows.Close()
	items := make([]CargaFila, 0, 16)
	for rows.Next() {
		var c CargaFila
		if err := rows.Scan(&c.Lado, &c.Nombre, &c.Monto); err != nil {
			return nil, fmt.Errorf("nomina: scan carga del rango: %w", err)
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

// MesesConCorrida cuenta los meses del rango que DE VERDAD tienen planilla.
//
// Es el divisor de todo promedio de esta pantalla. Usar los meses del calendario repartiría el
// costo entre meses sin corrida y haría que cualquier rango largo se vea barato — el mismo
// defecto que ya se corrigió en el análisis de partidas.
func (r *pgRepository) MesesConCorrida(ctx context.Context, empresaID, desde, hasta string) (int, error) {
	const q = `
		SELECT COUNT(DISTINCT (c.anio, c.mes))
		  FROM corrida_nomina c
		 WHERE c.empresa_id = $1::uuid AND c.estado <> 'ANULADA'
		   AND make_date(c.anio, c.mes, 1) BETWEEN $2::date AND $3::date`
	var n int
	if err := r.pool.QueryRow(ctx, q, empresaID, desde, hasta).Scan(&n); err != nil {
		return 0, fmt.Errorf("nomina: meses con corrida: %w", err)
	}
	return n, nil
}
