package cxc

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// CÓMO VA LO QUE COLOCÓ: cuánto de esas ventas se está cobrando y cuánto no.
//
// Pedido por la Jefatura el 28-dic-2026: «ese saldo debería de operar en la sumatoria de los
// otros rubros: recaudado mes en curso tanto, 2, 3, 4 cuotas tanto, total aportado tanto, y la
// diferencia del mes en curso no cobrado, porque eso nos da en monto y número la cantidad de
// ventas que no se cobran contra lo colocado».
//
// LO QUE DISPARÓ EL PEDIDO: en noviembre una vendedora mostraba cuota colocada ₡155.100 y saldo
// ₡159.800, con ₡0 recaudado. El saldo era mayor que lo colocado y «algo no calzaba». No había
// error: sus 33 ventas ya habían generado 34 cargos —16 de noviembre y 18 de diciembre—, porque
// el saldo se mide A HOY y el resto de la fila mide el período. Dos relojes en la misma fila.
//
// ─────────────────────────────── EL DATO QUE CAMBIA LA LECTURA ───────────────────────────────
//
// De las 556 ventas de noviembre, con ₡2.759.800 de cuota colocada, solo ₡496.300 eran
// EXIGIBLES en noviembre: 101 cargos. Las otras 455 ventas entraron tan sobre el cierre que su
// primera cuota recién vence en diciembre.
//
// Por eso acá van las dos lecturas y no una:
//
//   · «No cobrado contra lo colocado» es lo que la Jefatura pidió, y mide el hueco entre lo
//     que se vendió y lo que entró.
//   · «No cobrado de lo exigible» es lo que de verdad se le puede reclamar a alguien en el
//     período. Sin esta, el reporte castiga al vendedor por ventas que todavía no vencen, que
//     es el mismo error que ya se corrigió en «% arrancó» usando solo los juzgables.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// TramoDeCuotas: cuántas ventas llevan pagadas N cuotas. El corte en 4 no es arbitrario: es el
// número de cuotas que se le reconocen al vendedor por arrastre (ver repository_arrastre.go),
// así que «4 o más» significa «esta venta ya terminó de pagarle».
type TramoDeCuotas struct {
	// Cuotas: 0, 1, 2, 3; y -1 para el tramo «4 o más».
	Cuotas   int             `json:"cuotas"`
	Etiqueta string          `json:"etiqueta"`
	Ventas   int             `json:"ventas"`
	Aportado decimal.Decimal `json:"aportado"`
}

// ComoVaLoColocado es el retrato de las ventas de un período: qué pagaron y qué no.
type ComoVaLoColocado struct {
	Ventas        int             `json:"ventas"`
	CuotaColocada decimal.Decimal `json:"cuota_colocada"`

	// RecaudadoEnPeriodo: lo que entró DENTRO del período por esas ventas.
	RecaudadoEnPeriodo decimal.Decimal `json:"recaudado_en_periodo"`
	// TotalAportado: lo que esas ventas llevan pagado hasta hoy, dentro y fuera del período.
	TotalAportado decimal.Decimal `json:"total_aportado"`

	// NoCobrado: la diferencia contra lo colocado, en monto y en ventas. Es la cifra que la
	// Jefatura pidió: «la cantidad de ventas que no se cobran contra lo colocado».
	NoCobrado       decimal.Decimal `json:"no_cobrado"`
	VentasSinCobrar int             `json:"ventas_sin_cobrar"`

	// Exigible y NoCobradoExigible: lo mismo, pero contando solo las cuotas que de verdad
	// vencían en el período. La diferencia entre las dos cifras es el tamaño de lo que todavía
	// no se le puede reclamar a nadie.
	Exigible          decimal.Decimal `json:"exigible"`
	NoCobradoExigible decimal.Decimal `json:"no_cobrado_exigible"`

	Tramos []TramoDeCuotas `json:"tramos"`
}

// ComoVaLoColocadoDe arma el retrato para un vendedor en un rango. Con nombre vacío, para toda
// la cartera del rango.
func (r *pgRepository) ComoVaLoColocadoDe(
	ctx context.Context, empresaID, nombre, desde, hasta string,
) (ComoVaLoColocado, error) {
	var out ComoVaLoColocado
	out.Tramos = []TramoDeCuotas{}

	// Un solo recorrido: las ventas del rango con lo que pagaron dentro y fuera del período, y
	// lo que de ellas vencía en él.
	const q = `
		WITH venta AS (
			SELECT k.id, k.cuota_vigente
			  FROM contrato_cxc k
			  LEFT JOIN cxc_vendedor v ON v.id = k.vendedor_id
			 WHERE k.empresa_id = $1::uuid
			   AND k.fecha_inicial BETWEEN $3::date AND $4::date
			   AND ($2 = '' OR COALESCE(v.nombre, k.vendedor_origen) = $2)
		),
		plata AS (
			SELECT v.id, v.cuota_vigente,
			       COALESCE(sum(c.monto), 0)                                        AS total,
			       COALESCE(sum(c.monto) FILTER (
			           WHERE c.fecha_pago BETWEEN $3::date AND $4::date), 0)         AS en_periodo
			  FROM venta v
			  LEFT JOIN cobro_cxc c ON c.contrato_id = v.id AND c.empresa_id = $1::uuid
			 GROUP BY v.id, v.cuota_vigente
		)
		SELECT count(*),
		       COALESCE(sum(cuota_vigente), 0),
		       COALESCE(sum(en_periodo), 0),
		       COALESCE(sum(total), 0),
		       count(*) FILTER (WHERE en_periodo = 0),
		       -- Lo que de estas ventas vencía dentro del período. Puede ser mucho menor que la
		       -- cuota colocada: una venta del 28 no tiene nada que pagar ese mes.
		       COALESCE((SELECT sum(g.monto) FROM cargo_cxc g
		                  JOIN venta v2 ON v2.id = g.contrato_id
		                 WHERE g.empresa_id = $1::uuid
		                   AND g.periodo BETWEEN to_char($3::date, 'YYYY-MM')
		                                     AND to_char($4::date, 'YYYY-MM')), 0)
		  FROM plata`

	if err := r.pool.QueryRow(ctx, q, empresaID, nombre, desde, hasta).Scan(
		&out.Ventas, &out.CuotaColocada, &out.RecaudadoEnPeriodo, &out.TotalAportado,
		&out.VentasSinCobrar, &out.Exigible,
	); err != nil {
		return out, fmt.Errorf("cxc: cómo va lo colocado: %w", err)
	}

	out.NoCobrado = out.CuotaColocada.Sub(out.RecaudadoEnPeriodo)
	if out.NoCobrado.IsNegative() {
		// Se cobró más que una cuota por venta: adelantaron. No es deuda negativa.
		out.NoCobrado = decimal.Zero
	}
	out.NoCobradoExigible = out.Exigible.Sub(out.RecaudadoEnPeriodo)
	if out.NoCobradoExigible.IsNegative() {
		out.NoCobradoExigible = decimal.Zero
	}

	// Los tramos: cuántas cuotas lleva pagadas cada venta.
	const qt = `
		WITH venta AS (
			SELECT k.id, k.cuota_vigente
			  FROM contrato_cxc k
			  LEFT JOIN cxc_vendedor v ON v.id = k.vendedor_id
			 WHERE k.empresa_id = $1::uuid
			   AND k.fecha_inicial BETWEEN $3::date AND $4::date
			   AND ($2 = '' OR COALESCE(v.nombre, k.vendedor_origen) = $2)
		),
		plata AS (
			SELECT v.id, v.cuota_vigente, COALESCE(sum(c.monto), 0) AS total
			  FROM venta v
			  LEFT JOIN cobro_cxc c ON c.contrato_id = v.id AND c.empresa_id = $1::uuid
			 GROUP BY v.id, v.cuota_vigente
		)
		SELECT CASE
		         -- La cuota en cero no se puede dividir y no es culpa de nadie: hay 1.545
		         -- contratos así en la cartera. Van al tramo 0 para que el total cuadre.
		         WHEN cuota_vigente <= 0 THEN 0
		         WHEN floor(total / cuota_vigente) >= 4 THEN -1
		         ELSE floor(total / cuota_vigente)::int
		       END AS tramo,
		       count(*), COALESCE(sum(total), 0)
		  FROM plata
		 GROUP BY 1`

	filas, err := r.pool.Query(ctx, qt, empresaID, nombre, desde, hasta)
	if err != nil {
		return out, fmt.Errorf("cxc: tramos de cuotas: %w", err)
	}
	defer filas.Close()

	porTramo := map[int]TramoDeCuotas{}
	for filas.Next() {
		var t TramoDeCuotas
		if err := filas.Scan(&t.Cuotas, &t.Ventas, &t.Aportado); err != nil {
			return out, fmt.Errorf("cxc: leer tramo: %w", err)
		}
		if viejo, ok := porTramo[t.Cuotas]; ok {
			t.Ventas += viejo.Ventas
			t.Aportado = t.Aportado.Add(viejo.Aportado)
		}
		porTramo[t.Cuotas] = t
	}
	if err := filas.Err(); err != nil {
		return out, fmt.Errorf("cxc: recorrer tramos: %w", err)
	}

	// EN ORDEN FIJO Y COMPLETO, los tramos vacíos incluidos. Un tramo que falta se lee como
	// «no aplica» y lo que de verdad dice es «ninguna venta llegó hasta ahí», que es
	// justamente lo que hay que ver.
	for _, n := range []int{0, 1, 2, 3, -1} {
		t, ok := porTramo[n]
		if !ok {
			t = TramoDeCuotas{Cuotas: n, Ventas: 0, Aportado: decimal.Zero}
		}
		t.Cuotas = n
		t.Etiqueta = etiquetaDeTramo(n)
		out.Tramos = append(out.Tramos, t)
	}
	return out, nil
}

// etiquetaDeTramo dice en palabras cuántas cuotas pagó. «4 o más» es el tramo donde la venta ya
// terminó de pagarle al vendedor: son las cuotas que se le reconocen por arrastre.
func etiquetaDeTramo(n int) string {
	switch n {
	case 0:
		return "Sin pagar todavía"
	case 1:
		return "1 cuota"
	case -1:
		return "4 cuotas o más"
	}
	return fmt.Sprintf("%d cuotas", n)
}

// ─────────────────────────── LAS VENTAS DE UN TRAMO, UNA POR UNA ───────────────────────────
//
// Pedido por la Jefatura el 28-dic-2026: «si quiero ver esto más detallado… identificar cuántas
// ventas fueron primera cuota, cuántas la segunda, cuántas la tercera y cuántas la cuarta,
// cuántas ya son parte del flujo».
//
// El conteo por tramo ya estaba; lo que faltaba era poder abrirlo. «29 ventas con 3 cuotas» no
// se puede trabajar: no se sabe a quién llamar ni qué revisar. La lista sí.
//
// «PARTE DEL FLUJO» es el tramo de 4 o más: esas ventas ya terminaron de pagarle al vendedor y
// lo que sigan pagando queda entero para la empresa. Es el único tramo que no se persigue.

// VentaDelTramo: un contrato con lo que lleva pagado, para poder revisarlo.
type VentaDelTramo struct {
	ContratoID string          `json:"contrato_id"`
	Numero     string          `json:"numero"`
	Cliente    string          `json:"cliente"`
	Cuota      decimal.Decimal `json:"cuota"`
	Aportado   decimal.Decimal `json:"aportado"`
	// CuotasPagadas: cuántas cuotas completas lleva. Va por fila porque dentro del tramo «4 o
	// más» hay ventas con 4 y ventas con 30, y la diferencia importa.
	CuotasPagadas int    `json:"cuotas_pagadas"`
	FechaInicial  string `json:"fecha_inicial"`
	UltimoPago    string `json:"ultimo_pago"`
	FormaPago     string `json:"forma_pago"`
	Vendedor      string `json:"vendedor"`
}

// VentasDelTramo lista las ventas de un rango que llevan pagadas N cuotas. Con cuotas = -1,
// las del tramo «4 o más». Con nombre vacío, las de toda la cartera.
func (r *pgRepository) VentasDelTramo(
	ctx context.Context, empresaID, nombre, desde, hasta string,
	cuotas, topeCuotas, tope int,
) ([]VentaDelTramo, error) {

	// EL TOPE NO ES DECORATIVO: el tramo «4 o más» de noviembre trae 47 ventas en un vendedor,
	// pero sobre toda la cartera de un año puede traer miles. Una lista que se abre dentro de
	// un panel no puede devolverlas todas.
	if tope <= 0 || tope > 500 {
		tope = 200
	}
	// El tope de cuotas reconocidas define desde dónde una venta «ya es parte del flujo». Sale
	// de la regla de la empresa, no de un 4 escrito acá: si mañana se reconocen 6, este tramo
	// tiene que moverse con ella.
	if topeCuotas <= 0 {
		topeCuotas = 4
	}

	const q = `
		WITH venta AS (
			SELECT k.id, k.numero, k.cliente_nombre AS cliente, k.cuota_vigente, k.fecha_inicial,
			       COALESCE(f.nombre, '')                        AS forma_pago,
			       COALESCE(v.nombre, k.vendedor_origen, '')     AS vendedor
			  FROM contrato_cxc k
			  LEFT JOIN cxc_vendedor v   ON v.id = k.vendedor_id
			  LEFT JOIN cxc_forma_pago f ON f.id = k.forma_pago_id
			 WHERE k.empresa_id = $1::uuid
			   AND k.fecha_inicial BETWEEN $3::date AND $4::date
			   AND ($2 = '' OR COALESCE(v.nombre, k.vendedor_origen) = $2)
		),
		plata AS (
			SELECT v.*,
			       COALESCE(sum(c.monto), 0)                       AS total,
			       to_char(max(c.fecha_pago), 'YYYY-MM-DD')        AS ultimo
			  FROM venta v
			  LEFT JOIN cobro_cxc c ON c.contrato_id = v.id AND c.empresa_id = $1::uuid
			 GROUP BY v.id, v.numero, v.cliente, v.cuota_vigente, v.fecha_inicial,
			          v.forma_pago, v.vendedor
		),
		conTramo AS (
			SELECT p.*,
			       CASE
			         WHEN p.cuota_vigente <= 0 THEN 0
			         ELSE floor(p.total / p.cuota_vigente)::int
			       END AS llevan
			  FROM plata p
		)
		SELECT id, numero, COALESCE(cliente, ''), cuota_vigente, total, llevan,
		       to_char(fecha_inicial, 'YYYY-MM-DD'), COALESCE(ultimo, ''), forma_pago, vendedor
		  FROM conTramo
		 WHERE CASE WHEN $5::int < 0 THEN llevan >= $6::int ELSE llevan = $5::int END
		 ORDER BY total DESC, numero
		 LIMIT $7::int`

	filas, err := r.pool.Query(ctx, q, empresaID, nombre, desde, hasta, cuotas, topeCuotas, tope)
	if err != nil {
		return nil, fmt.Errorf("cxc: ventas del tramo: %w", err)
	}
	defer filas.Close()

	out := []VentaDelTramo{}
	for filas.Next() {
		var v VentaDelTramo
		if err := filas.Scan(&v.ContratoID, &v.Numero, &v.Cliente, &v.Cuota, &v.Aportado,
			&v.CuotasPagadas, &v.FechaInicial, &v.UltimoPago, &v.FormaPago, &v.Vendedor); err != nil {
			return nil, fmt.Errorf("cxc: leer venta del tramo: %w", err)
		}
		out = append(out, v)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("cxc: recorrer el tramo: %w", err)
	}
	return out, nil
}
