package cxc

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// DE DÓNDE SALE LA COMISIÓN DE UN VENDEDOR, CONTRATO POR CONTRATO
//
// Pedido por la Jefatura el 28-dic-2026 sobre un caso concreto: «hagamos el ejercicio con ella,
// cómo hago para validar que las comisiones sean las correctas, tanto cuanto es para nuevas
// ventas cobradas y las que son ya de los otros siguientes meses».
//
// El cuadro de comisiones da un número por vendedor. Este detalle dice por qué ese número y no
// otro: cuánto entró en cada contrato, cuánto de eso cabía todavía en las cuotas que cuentan, y
// —lo que de verdad se quiere ver— cuánto ya es flujo de la empresa y no comisiona.
//
// Medido con KARLA DE LOS ANGELES ARCE BENAVIDES, diciembre 2026: de ₡1.935.000 que entraron en
// 295 contratos suyos, solo ₡584.500 comisionan. 189 contratos ya habían agotado sus cuatro
// cuotas: esos ₡1.323.500 son flujo.
//
// ── LA REGLA ES LA MISMA DEL MOTOR, A PROPÓSITO ─────────────────────────────────────────────
// Si este detalle calculara distinto que ArrastreDeVendedor, habría dos verdades y la pantalla
// de validación sería lo primero que hay que validar. Por eso una prueba compara la suma de
// este detalle contra el total del motor: si alguien toca uno de los dos, la prueba cae.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// Por qué un contrato cuenta, cuenta a medias, o no cuenta.
const (
	// VentaNueva: todo lo que entró cabe en las cuotas que cuentan.
	VentaNueva = "VENTA_NUEVA"
	// CruzaElTope: parte de lo que entró cabe y parte no.
	CruzaElTope = "CRUZA_EL_TOPE"
	// YaEsFlujo: el contrato ya agotó sus cuotas; lo que pague es de la empresa.
	YaEsFlujo = "YA_ES_FLUJO"
)

// FilaDeComision es un contrato dentro de la comisión de un vendedor.
type FilaDeComision struct {
	Numero       string `json:"numero"`
	Cliente      string `json:"cliente"`
	FechaInicial string `json:"fecha_inicial"`

	Cuota decimal.Decimal `json:"cuota"`
	// Tope: cuota × las cuotas que cuentan. Es todo lo que ese contrato puede comisionar en
	// su vida, sumando todos los períodos.
	Tope decimal.Decimal `json:"tope"`
	// YaLlevaba: cuánto del tope estaba consumido al EMPEZAR el período.
	YaLlevaba decimal.Decimal `json:"ya_llevaba"`
	// Entro: lo que pagó dentro del período.
	Entro decimal.Decimal `json:"entro"`
	// Cuenta: la parte de Entro que todavía cabía en el tope.
	Cuenta decimal.Decimal `json:"cuenta"`
	// LeToca: la mitad de Cuenta, menos lo que se lleva el canal o la asociación.
	LeToca decimal.Decimal `json:"le_toca"`

	PorQue string `json:"por_que"`
}

// ComisionDetallada es el desglose de un vendedor en un período.
type ComisionDetallada struct {
	VendedorID string `json:"vendedor_id"`
	Nombre     string `json:"nombre"`
	Desde      string `json:"desde"`
	Hasta      string `json:"hasta"`
	// FechaSalida: si esta persona dejó la empresa, el día en que lo hizo. El «hasta» de
	// arriba ya viene recortado a ella.
	FechaSalida string `json:"fecha_salida"`

	ParticipacionPct  string `json:"participacion_pct"`
	CuotasReconocidas int    `json:"cuotas_reconocidas"`

	Filas []FilaDeComision `json:"filas"`

	TotalEntro  decimal.Decimal `json:"total_entro"`
	TotalCuenta decimal.Decimal `json:"total_cuenta"`
	TotalLeToca decimal.Decimal `json:"total_le_toca"`
	// Lo que entró y NO comisiona, que es la cifra que explica la diferencia.
	TotalFlujo decimal.Decimal `json:"total_flujo"`
}

// ComisionDetalladaDe arma el desglose contrato por contrato.
func (r *pgRepository) ComisionDetalladaDe(
	ctx context.Context, empresaID, vendedorID, desde, hasta string, pct decimal.Decimal, cuotas int,
) (ComisionDetallada, error) {
	out := ComisionDetallada{
		VendedorID: vendedorID, Desde: desde, Hasta: hasta,
		ParticipacionPct: pct.String(), CuotasReconocidas: cuotas,
		Filas:       []FilaDeComision{},
		TotalEntro:  decimal.Zero,
		TotalCuenta: decimal.Zero,
		TotalLeToca: decimal.Zero,
		TotalFlujo:  decimal.Zero,
	}

	if err := r.pool.QueryRow(ctx,
		`SELECT nombre FROM cxc_vendedor WHERE empresa_id = $1::uuid AND id = $2::uuid`,
		empresaID, vendedorID).Scan(&out.Nombre); err != nil {
		return out, fmt.Errorf("cxc: vendedor del detalle: %w", err)
	}

	// EL MISMO CORTE POR SALIDA QUE EL ARRASTRE, y con la misma función, no con una copia de
	// la regla. El detalle existe para que el cuadro se pueda validar contra él: si uno de los
	// dos recortara y el otro no, el detalle diría que al vendedor le toca más de lo que la
	// planilla le paga, y nadie sabría cuál de los dos es el equivocado.
	hastaReal, salida, err := r.HastaEfectivoDe(ctx, empresaID, vendedorID, hasta)
	if err != nil {
		return out, err
	}
	hasta = hastaReal
	out.Hasta = hastaReal
	out.FechaSalida = salida

	// MISMA CUENTA QUE ArrastreDeVendedor, sin agrupar por mes: tope, lo ya gastado por el
	// mayor de los dos caminos, y lo que todavía cabe.
	const q = `
		WITH mio AS (
			SELECT c.id, c.numero, COALESCE(c.cliente_nombre, '') AS cliente,
			       c.fecha_inicial, c.cuota_vigente AS cuota,
			       c.cuota_vigente * $5::numeric AS tope,
			       COALESCE(aso.comision_pct, fp.descuento_pct, 0) / 100 AS descuento,
			       c.fecha_proximo_pago
			  FROM contrato_cxc c
			  LEFT JOIN cxc_forma_pago fp ON fp.id = c.forma_pago_id
			  LEFT JOIN cxc_asociacion aso
			         ON aso.id = c.asociacion_id AND aso.empresa_id = c.empresa_id
			 WHERE c.empresa_id = $1::uuid
			   AND c.vendedor_id = $2::uuid
			   AND c.cuota_vigente > 0
		),
		antes AS (
			SELECT co.contrato_id, sum(co.monto) AS monto
			  FROM cobro_cxc co JOIN mio ON mio.id = co.contrato_id
			 WHERE co.empresa_id = $1::uuid AND co.fecha_pago < $3::date
			 GROUP BY 1
		),
		dentro AS (
			SELECT co.contrato_id, sum(co.monto) AS monto
			  FROM cobro_cxc co JOIN mio ON mio.id = co.contrato_id
			 WHERE co.empresa_id = $1::uuid
			   AND co.fecha_pago BETWEEN $3::date AND $4::date
			 GROUP BY 1
		),
		calculo AS (
			SELECT m.numero, m.cliente, m.fecha_inicial, m.cuota, m.tope, m.descuento,
			       COALESCE(d.monto, 0) AS entro,
			       least(greatest(COALESCE(a.monto, 0), cub.cubierto_antes), m.tope) AS gastado
			  FROM mio m
			  LEFT JOIN antes a ON a.contrato_id = m.id
			  LEFT JOIN dentro d ON d.contrato_id = m.id
			  LEFT JOIN LATERAL (
			      SELECT CASE
			          WHEN m.fecha_proximo_pago IS NULL THEN 0::numeric
			          ELSE m.cuota * greatest(
			              (SELECT EXTRACT(year FROM age(f, m.fecha_inicial)) * 12
			                    + EXTRACT(month FROM age(f, m.fecha_inicial))
			                 FROM (SELECT least(m.fecha_proximo_pago, $3::date) AS f) AS x),
			              0)
			      END AS cubierto_antes
			  ) AS cub ON true
		)
		SELECT numero, cliente, to_char(fecha_inicial, 'YYYY-MM-DD'),
		       cuota, tope, gastado, entro,
		       greatest(least(entro, tope - gastado), 0) AS cuenta,
		       descuento
		  FROM calculo
		 -- Solo los que pagaron: un contrato sin movimiento en el período no explica nada y
		 -- metería miles de filas en cero entre las que sí importan.
		 WHERE entro > 0
		 ORDER BY greatest(least(entro, tope - gastado), 0) DESC, entro DESC, numero`

	filas, err := r.pool.Query(ctx, q, empresaID, vendedorID, desde, hasta, cuotas)
	if err != nil {
		return out, fmt.Errorf("cxc: detalle de comisión: %w", err)
	}
	defer filas.Close()

	mitad := pct.Div(decimal.NewFromInt(100))
	for filas.Next() {
		var f FilaDeComision
		var descuento decimal.Decimal
		if err := filas.Scan(&f.Numero, &f.Cliente, &f.FechaInicial, &f.Cuota, &f.Tope,
			&f.YaLlevaba, &f.Entro, &f.Cuenta, &descuento); err != nil {
			return out, err
		}
		// La participación sobre lo que cuenta, menos lo que se lleva el canal: el mismo
		// orden que usa el motor, porque el canal descuenta del bruto y no de la mitad.
		f.LeToca = f.Cuenta.Mul(decimal.NewFromInt(1).Sub(descuento)).Mul(mitad).Round(2)

		switch {
		case f.Cuenta.IsZero():
			f.PorQue = YaEsFlujo
		case f.Cuenta.Equal(f.Entro):
			f.PorQue = VentaNueva
		default:
			f.PorQue = CruzaElTope
		}

		out.Filas = append(out.Filas, f)
		out.TotalEntro = out.TotalEntro.Add(f.Entro)
		out.TotalCuenta = out.TotalCuenta.Add(f.Cuenta)
		out.TotalLeToca = out.TotalLeToca.Add(f.LeToca)
		out.TotalFlujo = out.TotalFlujo.Add(f.Entro.Sub(f.Cuenta))
	}
	return out, filas.Err()
}
