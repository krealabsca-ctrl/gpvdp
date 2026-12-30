package cxc

// EL ARRASTRE: lo que las ventas de meses anteriores le siguen pagando al vendedor.
//
// Esta consulta invierte la pregunta del reporte de Vendedores. Allá se pregunta «qué colocó en
// el período»; acá, «qué dinero entró en el período, de las ventas que él colocó, venga de la
// cosecha que venga». Por eso una venta de enero aparece en febrero, marzo y abril.
//
// LA ARITMÉTICA QUE LO SOSTIENE, en una línea:
//
//	reconocible = min(entró en el período, tope − min(entró antes, tope))
//
// El tope es `cuotas × cuota del contrato`, EN DINERO. Lo de «antes» hay que mirarlo aunque no
// se vaya a mostrar: si el cliente ya agotó sus cuatro cuotas en enero, lo que pague en febrero
// no le paga nada a nadie, y una consulta que solo mirara el período lo reconocería dos veces.

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// Cosecha: las ventas de un mes y lo que esas ventas pagaron DENTRO del período consultado.
// Una cosecha de enero con dinero en abril es, literalmente, el arrastre.
type Cosecha struct {
	// Mes en que se colocaron esas ventas (AAAA-MM).
	Mes string `json:"mes"`
	// Contratos de esa cosecha que pagaron algo en el período.
	Contratos int `json:"contratos"`
	// Entró: todo lo que pagaron en el período, agotado el tope o no.
	Entro decimal.Decimal `json:"entro"`
	// Reconocible: la parte de lo que entró que todavía cabía dentro del tope de cuotas.
	Reconocible decimal.Decimal `json:"reconocible"`
	// Participacion: lo que le toca al vendedor de ese reconocible, ya descontado lo que la
	// empresa no reconoce por la forma de pago.
	Participacion decimal.Decimal `json:"participacion"`
	// Agotados: contratos de esta cosecha que YA completaron sus cuotas. Dejan de arrastrar, y
	// decirlo es la mitad de entender por qué una cosecha vieja paga cada vez menos.
	Agotados int `json:"agotados"`

	// INCIERTO: esta cosecha es ANTERIOR al primer cobro que el sistema tiene cargado, así que
	// no se sabe cuántas de sus cuatro cuotas ya se habían pagado antes.
	//
	// Esto NO es un detalle técnico, es la diferencia entre una cifra que se puede pagar y una
	// que no. Hoy los cobros cargados empiezan en noviembre de 2026: un contrato colocado en
	// setiembre de 2023 lleva tres años pagando, sus cuatro cuotas se agotaron hace mucho, y el
	// cálculo las ve intactas porque esos pagos no están en la base. Reconocerlas otra vez
	// sería pagar dos veces por la misma venta.
	Incierto bool `json:"incierto"`
}

// ArrastreDelVendedor: el período visto desde el dinero, no desde las ventas.
type ArrastreDelVendedor struct {
	Vendedor string `json:"vendedor"`
	// La regla con la que se calculó, para que la cifra se pueda explicar sin abrir el código.
	ParticipacionPct  string `json:"participacion_pct"`
	CuotasReconocidas int    `json:"cuotas_reconocidas"`
	// DeDondeSale: "excepción suya", "su categoría Premium" o "el valor de la empresa".
	DeDondeSale string `json:"de_donde_sale"`

	Entro         decimal.Decimal `json:"entro"`
	Reconocible   decimal.Decimal `json:"reconocible"`
	Participacion decimal.Decimal `json:"participacion"`
	// Descontado: lo que se restó por la forma de pago (IVA, comisión bancaria) antes de aplicar
	// el porcentaje. Va aparte porque es la diferencia entre «me pagaron menos» y «el canal se
	// lleva una parte», y un vendedor tiene derecho a saber cuál de las dos le pasó.
	Descontado decimal.Decimal `json:"descontado"`

	// DesdeCuandoHayCobros: la fecha del primer cobro cargado en la empresa. Antes de ella el
	// sistema no sabe qué se pagó, y lo que calcule sobre esas ventas es un techo, no una cifra.
	DesdeCuandoHayCobros string `json:"desde_cuando_hay_cobros"`
	// ParticipacionCierta: la parte de la participación que sale de ventas posteriores a esa
	// fecha, donde el historial de cobros SÍ está completo. Es la única que se puede pagar sin
	// revisar nada más.
	ParticipacionCierta decimal.Decimal `json:"participacion_cierta"`

	// FechaSalida: el día en que esta persona dejó la empresa, vacío si sigue activa. Cuando
	// trae valor, el período que se midió ya viene RECORTADO a esa fecha: lo que entre después
	// no es suyo (Jefatura, 29-dic-2026). Viaja con la cifra y no en una nota aparte para que
	// nadie vea «₡0» y crea que el vendedor no trabajó.
	FechaSalida string `json:"fecha_salida"`

	Cosechas []Cosecha `json:"cosechas"`
}

// ArrastreDeVendedor arma el período de una persona, cosecha por cosecha.
func (r *pgRepository) ArrastreDeVendedor(ctx context.Context, empresaID, vendedorID,
	desde, hasta string, pct decimal.Decimal, cuotas int) (ArrastreDelVendedor, error) {

	out := ArrastreDelVendedor{
		ParticipacionPct:  pct.String(),
		CuotasReconocidas: cuotas,
	}

	// EL CORTE POR SALIDA, antes de mirar un solo cobro. Va acá y no en quien llama porque esta
	// es la única puerta: el cuadro de comisiones, la planilla y la pantalla del vendedor pasan
	// todos por este punto. Si cada uno recortara por su cuenta, el día que uno se olvidara
	// pagaría de más a alguien que ya no trabaja acá.
	hasta, salida, err := r.HastaEfectivoDe(ctx, empresaID, vendedorID, hasta)
	if err != nil {
		return out, err
	}
	out.FechaSalida = salida

	// NOTA SOBRE EL ORDEN DE LOS CTEs: `antes` y `dentro` se calculan por separado a propósito.
	// Sumarlos en una sola pasada con FILTER daría el mismo total pero perdería la distinción
	// que hace todo el trabajo: lo de antes CONSUME tope, lo de dentro es lo que se paga.
	rows, err := r.pool.Query(ctx, `
		WITH mio AS (
			SELECT c.id, c.fecha_inicial,
			       -- Un contrato sin cuota no tiene tope que calcular: 1.545 de la cartera
			       -- vienen en cero. Se dejan fuera del reconocimiento, no del reporte.
			       c.cuota_vigente AS cuota,
			       c.cuota_vigente * $5::numeric AS tope,
			       -- LA COMISIÓN, EN CASCADA: manda la de la asociación, y solo si no la
			       -- tiene declarada cae a la de su forma de pago. Las 36 asociaciones
			       -- cobran distinto entre sí («varía por asociación», 28-dic-2026), así que
			       -- un único número por canal recortaría la comisión de unos vendedores e
			       -- inflaría la de otros.
			       --
			       -- COALESCE Y NO «> 0»: una asociación declarada en CERO no cobra nada, y
			       -- eso es una decisión, no un vacío. Si cayera al canal por ser cero, la
			       -- única forma de decir «esta no cobra» sería dejarla sin declarar, que es
			       -- justo lo contrario.
			       COALESCE(aso.comision_pct, fp.descuento_pct, 0) / 100 AS descuento,
			       COALESCE(fp.dias_arranque_esperado, 1) AS dias_arranque,
			       -- HASTA CUÁNDO PAGÓ. El archivo maestro la trae en los 14.440 contratos, y
			       -- con ella el tope consumido se sabe SIN cargar un solo archivo histórico:
			       -- un contrato de 2023 cuyo próximo pago es de 2027 lleva años pagando, así
			       -- que sus cuatro primeras cuotas se agotaron hace mucho aunque esos cobros
			       -- no estén en la base.
			       c.fecha_proximo_pago
			  FROM contrato_cxc c
			  LEFT JOIN cxc_forma_pago fp ON fp.id = c.forma_pago_id
			  -- El filtro de empresa va en el JOIN, no solo en el WHERE: sin él, un contrato
			  -- podría tomar la comisión de una asociación homónima de OTRA empresa.
			  LEFT JOIN cxc_asociacion aso
			         ON aso.id = c.asociacion_id AND aso.empresa_id = c.empresa_id
			 WHERE c.empresa_id = $1::uuid
			   AND c.vendedor_id = $2::uuid
			   AND c.cuota_vigente > 0
		),
		-- El primer cobro que el sistema tiene. Antes de esa fecha no se sabe qué se pagó.
		cobertura AS (
			SELECT min(fecha_pago) AS desde FROM cobro_cxc WHERE empresa_id = $1::uuid
		),
		antes AS (
			SELECT co.contrato_id, sum(co.monto) AS monto
			  FROM cobro_cxc co
			  JOIN mio ON mio.id = co.contrato_id
			 WHERE co.empresa_id = $1::uuid AND co.fecha_pago < $3::date
			 GROUP BY 1
		),
		dentro AS (
			SELECT co.contrato_id, sum(co.monto) AS monto
			  FROM cobro_cxc co
			  JOIN mio ON mio.id = co.contrato_id
			 WHERE co.empresa_id = $1::uuid
			   AND co.fecha_pago BETWEEN $3::date AND $4::date
			 GROUP BY 1
		),
		calculo AS (
			SELECT m.fecha_inicial,
			       COALESCE(d.monto, 0) AS entro,
			       -- LO YA GASTADO DEL TOPE, por los dos caminos, y gana el que diga más:
			       --
			       --   a) los cobros cargados anteriores al período — dato duro, pero solo
			       --      existe desde que empezaron a cargarse archivos;
			       --   b) lo que implica fecha_proximo_pago — cuántas cuotas había cubierto
			       --      el contrato al empezar el período, contando meses desde su fecha
			       --      inicial. Cubre los años que la base no tiene.
			       --
			       -- Se toma el MAYOR porque cada uno ve una parte: (a) no ve lo viejo y (b)
			       -- no ve el adelanto de quien paga cuatro cuotas de una vez. Quedarse con
			       -- el menor reconocería dos veces la misma venta.
			       least(greatest(COALESCE(a.monto, 0), cubierto_antes), m.tope) AS gastado,
			       m.tope,
			       m.descuento,
			       m.fecha_inicial + (m.dias_arranque || ' days')::interval AS pudo_pagar_desde,
			       m.fecha_proximo_pago,
			       -- Lo del período que todavía cabe. El greatest(…, 0) no es decorativo: sin
			       -- él, un contrato que ya se pasó del tope devolvería un reconocible
			       -- NEGATIVO y le restaría participación a las demás ventas del vendedor.
			       greatest(
			           least(
			               COALESCE(d.monto, 0),
			               m.tope - least(greatest(COALESCE(a.monto, 0), cubierto_antes), m.tope)
			           ),
			           0
			       ) AS reconocible
			  FROM mio m
			  LEFT JOIN antes a ON a.contrato_id = m.id
			  LEFT JOIN dentro d ON d.contrato_id = m.id
			  -- Las cuotas que el contrato ya tenía cubiertas al EMPEZAR el período, en dinero.
			  -- Los meses se cuentan hasta el menor entre su próximo pago y el inicio del
			  -- período: lo que pagó DENTRO del período no puede descontarse de su propio tope
			  -- antes de tiempo. El greatest(…, 0) deja en cero las ventas que ni existían.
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
		SELECT to_char(fecha_inicial, 'YYYY-MM') AS mes,
		       -- INCIERTA es la venta de la que no se sabe cuánto había pagado al empezar el
		       -- período: su primera cuota pudo vencer antes del primer cobro cargado Y el
		       -- contrato no trae hasta cuándo pagó. Con fecha_proximo_pago —que traen los
		       -- 14.440 de la cartera— no hay nada que adivinar, y la cifra se puede pagar.
		       bool_or(pudo_pagar_desde < (SELECT desde FROM cobertura)
		               AND fecha_proximo_pago IS NULL),
		       count(*) FILTER (WHERE entro > 0)::int,
		       COALESCE(sum(entro), 0),
		       COALESCE(sum(reconocible), 0),
		       -- La participación se calcula FILA POR FILA, no sobre el total de la cosecha:
		       -- cada contrato arrastra el descuento de SU forma de pago, y un promedio del
		       -- descuento daría una cifra que no cuadra con ningún contrato de verdad.
		       COALESCE(sum(reconocible * (1 - descuento)), 0),
		       -- Agotados: ya completaron el tope y dejan de arrastrar.
		       count(*) FILTER (WHERE gastado >= tope)::int
		  FROM calculo
		 WHERE entro > 0 OR gastado > 0
		 GROUP BY 1
		 ORDER BY 1 DESC`,
		empresaID, vendedorID, desde, hasta, cuotas)
	if err != nil {
		return out, fmt.Errorf("cxc: arrastre del vendedor: %w", err)
	}
	defer rows.Close()

	cien := decimal.NewFromInt(100)
	for rows.Next() {
		var c Cosecha
		var netoDeDescuento decimal.Decimal
		if err := rows.Scan(&c.Mes, &c.Incierto, &c.Contratos, &c.Entro, &c.Reconocible,
			&netoDeDescuento, &c.Agotados); err != nil {
			return out, fmt.Errorf("cxc: scan cosecha: %w", err)
		}
		c.Participacion = netoDeDescuento.Mul(pct).Div(cien).Round(2)

		out.Entro = out.Entro.Add(c.Entro)
		out.Reconocible = out.Reconocible.Add(c.Reconocible)
		out.Participacion = out.Participacion.Add(c.Participacion)
		out.Descontado = out.Descontado.Add(c.Reconocible.Sub(netoDeDescuento))
		if !c.Incierto {
			out.ParticipacionCierta = out.ParticipacionCierta.Add(c.Participacion)
		}
		out.Cosechas = append(out.Cosechas, c)
	}
	out.Descontado = out.Descontado.Round(2)
	if err := rows.Err(); err != nil {
		return out, err
	}

	// La fecha se busca aparte y no dentro del grupo: si el vendedor no tuvo movimiento, la
	// pantalla igual necesita poder decir desde cuándo hay cobros cargados.
	var desdeCobros *string
	if err := r.pool.QueryRow(ctx,
		`SELECT to_char(min(fecha_pago),'YYYY-MM-DD') FROM cobro_cxc WHERE empresa_id = $1::uuid`,
		empresaID).Scan(&desdeCobros); err != nil {
		return out, fmt.Errorf("cxc: primer cobro cargado: %w", err)
	}
	if desdeCobros != nil {
		out.DesdeCuandoHayCobros = *desdeCobros
	}
	return out, nil
}

// ReglaDelVendedor resuelve la cascada: gana el más específico.
//
//	excepción del vendedor  →  su categoría  →  el valor de la empresa
//
// Devuelve además DE DÓNDE salió, porque una cifra de dinero que no se puede explicar no sirve:
// el primer reclamo de un vendedor va a ser «¿por qué me pagaron este porcentaje?».
func (r *pgRepository) ReglaDelVendedor(ctx context.Context, empresaID, vendedorID string) (
	pct decimal.Decimal, cuotas int, deDonde string, err error) {

	var vendPct, catPct *decimal.Decimal
	var catCuotas *int
	var catNombre string
	var empPct, empCuotas string

	err = r.pool.QueryRow(ctx, `
		SELECT v.participacion_pct,
		       cat.participacion_pct,
		       cat.cuotas_reconocidas,
		       COALESCE(cat.nombre, ''),
		       COALESCE((SELECT valor FROM cxc_parametro
		                  WHERE empresa_id = $1::uuid AND clave = 'PARTICIPACION_VENDEDOR_PCT'), '50'),
		       COALESCE((SELECT valor FROM cxc_parametro
		                  WHERE empresa_id = $1::uuid AND clave = 'CUOTAS_RECONOCIDAS'), '4')
		  FROM cxc_vendedor v
		  LEFT JOIN cxc_categoria_vendedor cat
		         ON cat.id = v.categoria_id AND cat.activa
		 WHERE v.id = $2::uuid AND v.empresa_id = $1::uuid`,
		empresaID, vendedorID).Scan(&vendPct, &catPct, &catCuotas, &catNombre, &empPct, &empCuotas)
	if err != nil {
		return decimal.Zero, 0, "", fmt.Errorf("cxc: regla del vendedor: %w", err)
	}

	// El porcentaje: lo más específico gana.
	switch {
	case vendPct != nil:
		pct, deDonde = *vendPct, "una excepción suya"
	case catPct != nil:
		pct, deDonde = *catPct, "su categoría "+catNombre
	default:
		pct, err = decimal.NewFromString(empPct)
		if err != nil {
			// Un parámetro que alguien dejó ilegible no puede repartir plata al azar.
			return decimal.Zero, 0, "", fmt.Errorf(
				"cxc: el porcentaje de participación de la empresa no es un número: %q", empPct)
		}
		deDonde = "el valor de la empresa"
	}

	// Las cuotas no tienen excepción individual: son una regla del producto, no del trato con
	// una persona. Si alguna vez la necesitan, entra igual que el porcentaje.
	if catCuotas != nil {
		cuotas = *catCuotas
	} else {
		d, err := decimal.NewFromString(empCuotas)
		if err != nil {
			return decimal.Zero, 0, "", fmt.Errorf(
				"cxc: las cuotas reconocidas de la empresa no son un número: %q", empCuotas)
		}
		cuotas = int(d.IntPart())
	}
	return pct, cuotas, deDonde, nil
}
