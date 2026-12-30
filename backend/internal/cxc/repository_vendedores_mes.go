package cxc

// EL MES A MES DEL VENDEDOR (23-dic-2026).
//
// La Jefatura lo pidió así: «el reporte se mide de varias formas, mensual, semestral, anual, eso
// es para la GG, pero mes a mes se mide la cantidad de ventas colocadas y la cantidad de ventas
// que se cobró de ese vendedor».
//
// Son DOS lecturas distintas de la misma realidad y por eso van en dos consultas:
//
//	El período (mensual / semestral / anual) es la foto para la Gerencia General: una fila por
//	vendedor con el acumulado del rango.
//
//	El mes a mes es la película: para un vendedor, cuántas ventas colocó cada mes y cuántas de
//	esas arrancaron a pagar. Es donde se ve si alguien viene mejorando o cayendo, cosa que el
//	acumulado del año esconde por completo.
//
// POR QUÉ LA VENTA SE CUENTA EN EL MES QUE SE COLOCÓ, y no en el que pagó: porque la pregunta
// es «de lo que vendí en marzo, cuánto resultó bueno». Contar el cobro en el mes del cobro
// mezclaría cosechas y haría imposible juzgar un mes de ventas.

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// MesDelVendedor es una cosecha: las ventas de un mes y qué pasó con ellas.
type MesDelVendedor struct {
	// Mes en formato AAAA-MM. La pantalla lo rotula.
	Mes string `json:"mes"`
	// Colocadas y su cuota: lo que vendió ese mes.
	Colocadas     int             `json:"colocadas"`
	CuotaColocada decimal.Decimal `json:"cuota_colocada"`
	// Cobradas: de esas ventas, cuántas registran algún cobro. La Jefatura: «la cantidad de
	// ventas que se cobró de ese vendedor».
	Cobradas  int             `json:"cobradas"`
	Recaudado decimal.Decimal `json:"recaudado"`
	// EnEspera: las de ese mes que todavía están dentro del plazo de su canal. Sin esta columna
	// el último mes siempre se vería pésimo, porque sus ventas aún no han tenido oportunidad.
	EnEspera int `json:"en_espera"`
}

// CorteDelVendedor: cuántas ventas colocó en un corte del negocio y cómo le pagaron.
//
// Se usa para la forma de pago y para el tipo de servicio. Son dos preguntas distintas que se
// contestan con la misma forma, y por eso comparten tipo: «de lo que vendió, cuánto va por cada
// canal» y «cuánto de cada producto».
type CorteDelVendedor struct {
	Nombre    string          `json:"nombre"`
	Colocadas int             `json:"colocadas"`
	Cuota     decimal.Decimal `json:"cuota"`
	Cobradas  int             `json:"cobradas"`
	Recaudado decimal.Decimal `json:"recaudado"`
	// EnEspera: las de este corte que siguen dentro del plazo de su canal. Sin la columna, un
	// canal lento —asociaciones, 90 días— parecería el peor de todos.
	EnEspera int `json:"en_espera"`
}

// HistorialVendedor es la película de una persona: su mes a mes y por dónde vende.
type HistorialVendedor struct {
	Nombre string           `json:"nombre"`
	Meses  []MesDelVendedor `json:"meses"`
	// PorFormaPago y PorTipoServicio: lo que no se ve en la fila y explica el resto. Un vendedor
	// con mal arranque puede estar colocando todo por un canal lento, y eso cambia el juicio.
	PorFormaPago    []CorteDelVendedor `json:"por_forma_pago"`
	PorTipoServicio []CorteDelVendedor `json:"por_tipo_servicio"`
	// ComoVa: qué pagaron las ventas del período y qué no. Ver
	// repository_como_va_lo_colocado.go: contesta «cuántas ventas no se cobran contra lo
	// colocado», en monto y en cantidad.
	ComoVa ComoVaLoColocado `json:"como_va"`
}

// HistorialDeVendedor arma el mes a mes de un vendedor, por su nombre de origen (que es como
// viene del archivo y como se agrupa en el reporte).
func (r *pgRepository) HistorialDeVendedor(
	ctx context.Context, empresaID, nombre, desde, hasta string,
) (HistorialVendedor, error) {
	out := HistorialVendedor{
		Nombre: nombre, Meses: []MesDelVendedor{},
		PorFormaPago: []CorteDelVendedor{}, PorTipoServicio: []CorteDelVendedor{},
	}

	const q = `
		WITH colocado AS (
			SELECT c.id,
			       to_char(c.fecha_inicial, 'YYYY-MM') AS mes,
			       c.cuota_vigente,
			       c.fecha_inicial,
			       COALESCE(fp.dias_arranque_esperado, 1) AS dias_arranque
			FROM contrato_cxc c
			LEFT JOIN cxc_forma_pago fp ON fp.id = c.forma_pago_id
			WHERE c.empresa_id = $1::uuid
			  AND c.vendedor_origen = $2
			  AND c.fecha_inicial BETWEEN $3::date AND $4::date
		),
		pago AS (
			SELECT co.contrato_id, sum(co.monto) AS monto
			FROM cobro_cxc co
			JOIN colocado ON colocado.id = co.contrato_id
			WHERE co.empresa_id = $1::uuid
			GROUP BY co.contrato_id
		)
		SELECT col.mes,
		       count(*),
		       COALESCE(sum(col.cuota_vigente), 0),
		       count(*) FILTER (WHERE pago.monto IS NOT NULL),
		       COALESCE(sum(pago.monto), 0),
		       count(*) FILTER (WHERE col.fecha_inicial > CURRENT_DATE - (col.dias_arranque || ' days')::interval)
		FROM colocado col
		LEFT JOIN pago ON pago.contrato_id = col.id
		GROUP BY col.mes
		ORDER BY col.mes`

	rows, err := r.pool.Query(ctx, q, empresaID, nombre, desde, hasta)
	if err != nil {
		return HistorialVendedor{}, fmt.Errorf("cxc: historial del vendedor: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m MesDelVendedor
		if err := rows.Scan(&m.Mes, &m.Colocadas, &m.CuotaColocada,
			&m.Cobradas, &m.Recaudado, &m.EnEspera); err != nil {
			return HistorialVendedor{}, fmt.Errorf("cxc: scan mes: %w", err)
		}
		out.Meses = append(out.Meses, m)
	}
	if err := rows.Err(); err != nil {
		return HistorialVendedor{}, err
	}

	// POR DÓNDE VENDE. La misma consulta sirve para los dos cortes cambiando una expresión, así
	// que va parametrizada: dos SQL casi iguales se desincronizan al primer arreglo.
	var err2 error
	out.PorFormaPago, err2 = r.corteDelVendedor(ctx, empresaID, nombre, desde, hasta,
		"COALESCE(fp.nombre, 'Sin forma de pago declarada')")
	if err2 != nil {
		return HistorialVendedor{}, err2
	}
	out.PorTipoServicio, err2 = r.corteDelVendedor(ctx, empresaID, nombre, desde, hasta,
		"COALESCE(NULLIF(c.tipo_servicio, ''), 'Sin tipo de servicio')")
	if err2 != nil {
		return HistorialVendedor{}, err2
	}
	return out, nil
}

// corteDelVendedor agrupa lo que colocó por la expresión que se le pase. `porQue` NO viene del
// usuario: son dos literales de este archivo, y por eso se puede interpolar sin riesgo.
func (r *pgRepository) corteDelVendedor(
	ctx context.Context, empresaID, nombre, desde, hasta, porQue string,
) ([]CorteDelVendedor, error) {
	out := []CorteDelVendedor{}
	q := `
		WITH colocado AS (
			SELECT c.id,
			       ` + porQue + ` AS corte,
			       c.cuota_vigente,
			       c.fecha_inicial,
			       COALESCE(fp.dias_arranque_esperado, 1) AS dias_arranque
			FROM contrato_cxc c
			LEFT JOIN cxc_forma_pago fp ON fp.id = c.forma_pago_id
			WHERE c.empresa_id = $1::uuid
			  AND c.vendedor_origen = $2
			  AND c.fecha_inicial BETWEEN $3::date AND $4::date
		),
		pago AS (
			SELECT co.contrato_id, sum(co.monto) AS monto
			FROM cobro_cxc co
			JOIN colocado ON colocado.id = co.contrato_id
			WHERE co.empresa_id = $1::uuid
			GROUP BY co.contrato_id
		)
		SELECT col.corte,
		       count(*),
		       COALESCE(sum(col.cuota_vigente), 0),
		       count(*) FILTER (WHERE pago.monto IS NOT NULL),
		       COALESCE(sum(pago.monto), 0),
		       count(*) FILTER (WHERE col.fecha_inicial > CURRENT_DATE - (col.dias_arranque || ' days')::interval)
		FROM colocado col
		LEFT JOIN pago ON pago.contrato_id = col.id
		GROUP BY col.corte
		ORDER BY 2 DESC`

	rows, err := r.pool.Query(ctx, q, empresaID, nombre, desde, hasta)
	if err != nil {
		return nil, fmt.Errorf("cxc: corte del vendedor: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c CorteDelVendedor
		if err := rows.Scan(&c.Nombre, &c.Colocadas, &c.Cuota,
			&c.Cobradas, &c.Recaudado, &c.EnEspera); err != nil {
			return nil, fmt.Errorf("cxc: scan corte: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
