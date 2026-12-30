package cxc

// QUÉ COLOCÓ CADA VENDEDOR Y CÓMO LE ESTÁ PAGANDO ESA CARTERA (fase 1, 23-dic-2026).
//
// «Ver primero, medir después», decidido por la Jefatura: esta pantalla NO tiene metas ni
// reconocimiento por cuota. Muestra los hechos, y de paso enseña si los datos alcanzan para el
// motor que viene. El acta completa está en docs/GPVDP_Medicion_Del_Vendedor.md.
//
// LA REGLA QUE ORDENA TODO, en palabras de la Jefatura: «como son ventas tipo suscripción, una
// venta efectiva es aquella que PAGÓ SU PRIMERA CUOTA». Colocar no es vender. Por eso la columna
// que importa acá no es cuántos contratos trajo, sino cuántos arrancaron a pagar.

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// Vendedor es una fila del reporte: lo que una persona colocó en el período y qué pasó con eso.
type Vendedor struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	// Colocados: contratos cuya fecha inicial cae en el período.
	Colocados int `json:"colocados"`
	// CuotaColocada: la suma de las cuotas de esos contratos. Es la unidad de medida que fijó la
	// Jefatura —«el archivo maestro trae la cuota, ese es el parámetro»—, no el valor del plan.
	CuotaColocada decimal.Decimal `json:"cuota_colocada"`
	// Arrancaron: de los colocados, cuántos registran al menos un cobro. ESTA es la venta
	// efectiva. Un contrato colocado que nunca pagó no es una venta, es una expectativa.
	Arrancaron int `json:"arrancaron"`

	// ArrancaronJuzgables: de los arrancados, los que YA se pueden juzgar. Es el numerador del
	// porcentaje. Si se usa Arrancaron a secas, un contrato recién colocado que ya pagó suma
	// arriba y no abajo, y el resultado pasa del 100 % (se vio en datos reales: 140,8 %).
	ArrancaronJuzgables int `json:"arrancaron_juzgables"`
	// Recaudado: lo que entró DENTRO DEL PERÍODO por los contratos que colocó en él. Es la
	// cifra que cuadra con el reporte de la Jefatura: ventas del mes cobradas en el mes.
	Recaudado decimal.Decimal `json:"recaudado"`
	// RecaudadoTotal: lo que esas mismas ventas llevan cobrado HASTA HOY, dentro y fuera del
	// período. Una venta de noviembre que siguió pagando en diciembre suma acá y no arriba.
	//
	// Las dos van juntas a propósito. Con una sola, el número cambia según quién lo mire y no
	// hay forma de saber cuál de las dos preguntas contestó.
	RecaudadoTotal decimal.Decimal `json:"recaudado_total"`
	// PagosEnPeriodo: cuántos pagos entraron en el período, no cuántos contratos pagaron. Un
	// contrato quincenal trae dos por mes.
	PagosEnPeriodo int `json:"pagos_en_periodo"`
	// EnEspera: colocados hace tan poco que todavía no se les puede exigir la primera cuota. El
	// plazo NO es uno solo: sale de la forma de pago de cada contrato (mig 0149), porque la
	// Jefatura corrigió que «hay formas de pagos que tienen sus excepciones, porque hay otros que
	// solo 1 día es». Un débito automático se cobra de una vez; una venta por descuento
	// solidarista espera la planilla de la asociación, y eso puede tardar un trimestre.
	EnEspera int `json:"en_espera"`
	// PctArranque: Arrancaron sobre los colocados QUE YA SE PUEDEN JUZGAR (colocados - en espera).
	// Dividir entre todos castigaría al vendedor por ventas que aún no vencen.
	PctArranque string `json:"pct_arranque"`
	// Cartera viva de lo que colocó: lo que sigue debiéndose hoy de esos contratos.
	SaldoVivo decimal.Decimal `json:"saldo_vivo"`

	// ─────────── PMC y PMP ───────────
	//
	// PMC (período medio de cobro): días entre la venta y su PRIMERA cuota pagada. Es el arranque,
	// contado como lo definió la Jefatura: «desde el momento que se colocó la venta».
	//
	// PMP (período medio de pago): días entre una cuota pagada y la siguiente. Dice si la cartera
	// que colocó sigue pagando con ritmo o se va espaciando.
	//
	// LOS DOS SE MIDEN SOLO DONDE EL DATO ALCANZA, y la base dice sobre cuántos contratos. Hoy
	// los cobros cargados son de un mes: si el PMC se calculara sobre una venta de enero cuyo
	// único cobro visible es de noviembre, diría «300 días» cuando lo cierto es que no se sabe
	// —los cobros de febrero a octubre no están cargados—. Por eso solo entran las ventas
	// colocadas DESPUÉS del primer cobro que el sistema tiene.
	PMCDias string `json:"pmc_dias"`
	PMCBase int    `json:"pmc_base"`
	PMPDias string `json:"pmp_dias"`
	PMPBase int    `json:"pmp_base"`
	// ─────────── Lo que se le exige (mig 0150) ───────────
	//
	// Categoria vacía = este vendedor NO SE JUZGA. Es el estado de entrada de los 88 nombres del
	// catálogo, y el correcto para los que no son personas: «COOPEPROFA COOPERATIVA
	// AUTOGESTIONARIA DE PROTECCION FAMILIAR» figura con 514 contratos y es, en realidad, las
	// ventas que el sistema de origen dejó sin vendedor.
	Categoria   string `json:"categoria"`
	CategoriaID string `json:"categoria_id"`
	// Indicadores: TODO lo que se le mide a esta persona, ya evaluado contra su meta. La
	// lista la decide la empresa por pantalla (mig 0154), no el código, así que puede venir
	// vacía —nadie declaró nada— o traer una docena.
	Indicadores []IndicadorEvaluado `json:"indicadores"`
	// El resumen en dos números, para que la tabla pueda decir «3 de 4» en una columna en vez
	// de crecer una columna por indicador: con el ancho útil de esta pantalla, media docena de
	// mediciones empujaría el nombre del vendedor fuera de la vista.
	MetasJuzgadas int `json:"metas_juzgadas"`
	MetasLogradas int `json:"metas_logradas"`

	// CuotaMedia: la cuota promedio de lo que colocó. Separa a quien trae muchas ventas chicas
	// de quien trae pocas grandes, sin que haga falta dividir a mano.
	CuotaMedia decimal.Decimal `json:"cuota_media"`
}

// FiltrosVendedores: por dónde se puede recortar el reporte. Son los mismos cortes que la
// cartera ya ofrece, porque la pregunta de fondo es la misma —«de este pedazo del negocio, quién
// vendió qué»— y dos vocabularios distintos para lo mismo confunden más de lo que ayudan.
type FiltrosVendedores struct {
	// Q: busca por nombre del vendedor. Con 88 nombres, ir a uno concreto cuesta.
	Q string
	// FormaPagoID, TipoServicio, AsociacionID: el pedazo del negocio que se quiere mirar.
	FormaPagoID  string
	TipoServicio string
	AsociacionID string
}

// TotalesVendedores: la suma de cada columna. Van SIN NETEAR —en bruto, antes de cualquier
// descuento por forma de pago (IVA, comisión bancaria), que todavía no está declarado—, y la
// pantalla lo dice con todas las letras para que nadie los lea como «lo que se le reconoce».
//
// Los períodos medios NO se suman: son promedios, y sumarlos no significa nada. Se promedian
// pesando por su base, que es la única forma de que el total diga lo mismo que las filas.
type TotalesVendedores struct {
	Vendedores     int             `json:"vendedores"`
	Colocados      int             `json:"colocados"`
	CuotaColocada  decimal.Decimal `json:"cuota_colocada"`
	Arrancaron     int             `json:"arrancaron"`
	Recaudado      decimal.Decimal `json:"recaudado"`
	RecaudadoTotal decimal.Decimal `json:"recaudado_total"`
	PagosEnPeriodo int             `json:"pagos_en_periodo"`
	SaldoVivo      decimal.Decimal `json:"saldo_vivo"`
	EnEspera       int             `json:"en_espera"`
	PctArranque    string          `json:"pct_arranque"`
	PMCDias        string          `json:"pmc_dias"`
	PMPDias        string          `json:"pmp_dias"`
}

// MesConVentas: un mes que de verdad tiene ventas, para el selector.
//
// POR QUÉ SALE DE LOS DATOS Y NO DEL RELOJ: un selector armado con los últimos N meses del
// calendario ofrece meses vacíos y esconde los que sí tienen movimiento. Ya pasó en este ERP
// —el selector inventaba 18 meses y escondía 5 reales—, y la cura fue justamente esta.
type MesConVentas struct {
	Mes    string `json:"mes"`
	Ventas int    `json:"ventas"`
}

// PlazoCanal: los días que una forma de pago concede antes de que su venta se pueda juzgar.
// Vive en cxc_forma_pago desde la mig 0149 y se edita; acá solo se lee para mostrarlo.
type PlazoCanal struct {
	FormaPago string `json:"forma_pago"`
	Dias      int    `json:"dias"`
	Contratos int    `json:"contratos"`
}

// ReporteVendedores es la pantalla entera.
type ReporteVendedores struct {
	Items []Vendedor `json:"items"`
	Desde string     `json:"desde"`
	Hasta string     `json:"hasta"`
	// Plazos: qué espera se le concede a cada canal antes de juzgar una venta. Reemplaza al
	// número único que tenía el reporte: la Jefatura corrigió que el plazo cambia por forma de
	// pago, y la pantalla tiene que poder decir cuál se aplicó.
	Plazos []PlazoCanal `json:"plazos"`
	// Rotulo: cómo se llama el rango que se está mirando («este mes», «últimos 6 meses», «este
	// año»). Lo arma el servicio para que la pantalla no lo invente a su manera.
	Rotulo string `json:"rotulo"`
	// Totales de lo que se está viendo, con los filtros aplicados.
	Totales TotalesVendedores `json:"totales"`
	// ComoVa: el retrato del rango entero —colocado, cobrado, lo que falta y lo que de verdad
	// vencía—. Contesta «si estoy viendo noviembre, ver el faltante de noviembre» sin tener que
	// abrir a nadie.
	ComoVa ComoVaLoColocado `json:"como_va"`
	// MesesConVentas: los meses que de verdad tienen ventas, para que el selector no ofrezca
	// vacíos ni esconda los que importan.
	MesesConVentas []MesConVentas `json:"meses_con_ventas"`
	// Cobertura del dato: cuántos contratos de la empresa traen vendedor. La columna llegó al
	// reporte maestro el 23-dic-2026, así que todo lo cargado antes viene sin ella. Sin este
	// número, la pantalla parecería decir que casi nadie vendió nada.
	ConVendedor int `json:"contratos_con_vendedor"`
	SinVendedor int `json:"contratos_sin_vendedor"`
	// HayCobros: si no hay un solo cobro cargado, las columnas de arranque y recaudo no miden
	// nada y la pantalla lo dice en vez de pintar ceros que parecen fracasos.
	HayCobros bool `json:"hay_cobros"`

	// VendedoresEnCartera: cuántos nombres distintos hay en TODA la cartera, sin filtro de fecha.
	// La cartera de Coopeprofa arranca en 1983: con el año corrido se ven 27 de 88 vendedores, y
	// sin este número la pantalla parecería estar perdiendo gente.
	VendedoresEnCartera int `json:"vendedores_en_cartera"`
}

// ListarVendedores arma el reporte. Un solo viaje a la base: con 14.404 contratos, una
// subconsulta por fila es lo que ya costó caro en CxP y en Bancos.
func (r *pgRepository) ListarVendedores(
	ctx context.Context, empresaID, desde, hasta string, f FiltrosVendedores,
) (ReporteVendedores, error) {
	out := ReporteVendedores{Items: []Vendedor{}, Desde: desde, Hasta: hasta, Plazos: []PlazoCanal{}}
	out.MesesConVentas = []MesConVentas{}

	// EL RECORTE, en un solo lugar. Los parámetros van del $5 en adelante y siempre en el mismo
	// orden, para que las dos consultas que lo usan no puedan desalinearse.
	recorte := ""
	args := []any{empresaID, desde, hasta}
	if f.FormaPagoID != "" {
		args = append(args, f.FormaPagoID)
		recorte += fmt.Sprintf(" AND c.forma_pago_id = $%d::uuid", len(args))
	}
	if f.TipoServicio != "" {
		args = append(args, f.TipoServicio)
		recorte += fmt.Sprintf(" AND c.tipo_servicio = $%d", len(args))
	}
	if f.AsociacionID != "" {
		args = append(args, f.AsociacionID)
		recorte += fmt.Sprintf(" AND c.asociacion_id = $%d::uuid", len(args))
	}
	if f.Q != "" {
		args = append(args, "%"+f.Q+"%")
		recorte += fmt.Sprintf(" AND c.vendedor_origen ILIKE $%d", len(args))
	}

	// Cobertura del dato y si hay cobros: dos cifras que cambian cómo se lee todo lo demás.
	const qCobertura = `
		SELECT count(*) FILTER (WHERE vendedor_origen <> ''),
		       count(*) FILTER (WHERE vendedor_origen = ''),
		       EXISTS (SELECT 1 FROM cobro_cxc WHERE empresa_id = $1::uuid),
		       count(DISTINCT vendedor_origen) FILTER (WHERE vendedor_origen <> '')
		FROM contrato_cxc WHERE empresa_id = $1::uuid`
	if err := r.pool.QueryRow(ctx, qCobertura, empresaID).Scan(
		&out.ConVendedor, &out.SinVendedor, &out.HayCobros, &out.VendedoresEnCartera); err != nil {
		return ReporteVendedores{}, fmt.Errorf("cxc: cobertura de vendedor: %w", err)
	}

	// Los plazos vigentes, con cuántos contratos del período caen en cada canal: así la pantalla
	// puede decir «1 día en depósito, 90 en asociaciones» en vez de un número suelto.
	// Lleva el recorte, así que es variable y no constante.
	qPlazos := `
		SELECT fp.nombre, fp.dias_arranque_esperado, count(c.id)::int
		FROM cxc_forma_pago fp
		LEFT JOIN contrato_cxc c ON c.forma_pago_id = fp.id
		                        AND c.empresa_id = $1::uuid
		                        AND c.vendedor_origen <> ''
		                        AND c.fecha_inicial BETWEEN $2::date AND $3::date` + recorte + `
		WHERE fp.empresa_id = $1::uuid AND fp.activa
		GROUP BY fp.nombre, fp.dias_arranque_esperado
		HAVING count(c.id) > 0
		ORDER BY 3 DESC`
	filasP, err := r.pool.Query(ctx, qPlazos, args...)
	if err != nil {
		return ReporteVendedores{}, fmt.Errorf("cxc: plazos por canal: %w", err)
	}
	for filasP.Next() {
		var pc PlazoCanal
		if err := filasP.Scan(&pc.FormaPago, &pc.Dias, &pc.Contratos); err != nil {
			filasP.Close()
			return ReporteVendedores{}, fmt.Errorf("cxc: scan plazo: %w", err)
		}
		out.Plazos = append(out.Plazos, pc)
	}
	filasP.Close()
	if err := filasP.Err(); err != nil {
		return ReporteVendedores{}, fmt.Errorf("cxc: plazos por canal: %w", err)
	}

	q := `
		WITH colocado AS (
			SELECT c.id, c.vendedor_origen, c.vendedor_id, c.cuota_vigente, c.fecha_inicial,
			       -- EL PLAZO SALE DE LA FORMA DE PAGO DEL CONTRATO, no de un número global
			       -- (mig 0149). Sin forma de pago declarada se usa el más exigente, 1 día:
			       -- esperar de más esconde el problema; esperar de menos lo muestra y se corrige.
			       COALESCE(fp.dias_arranque_esperado, 1) AS dias_arranque
			FROM contrato_cxc c
			LEFT JOIN cxc_forma_pago fp ON fp.id = c.forma_pago_id
			WHERE c.empresa_id = $1::uuid
			  AND c.vendedor_origen <> ''
			  AND c.fecha_inicial BETWEEN $2::date AND $3::date` + recorte + `
		),
		-- DESDE CUÁNDO HAY COBROS. Sin esto, el PMC de una venta vieja mentiría: contaría los
		-- meses en que el sistema simplemente no tenía los pagos cargados.
		cobertura AS (
			SELECT min(fecha_pago) AS desde FROM cobro_cxc WHERE empresa_id = $1::uuid
		),
		pago AS (
			SELECT co.contrato_id,
			       sum(co.monto)    AS monto,
			       min(co.fecha_pago) AS primero,
			       max(co.fecha_pago) AS ultimo,
			       count(*)         AS veces
			FROM cobro_cxc co
			JOIN colocado ON colocado.id = co.contrato_id
			WHERE co.empresa_id = $1::uuid
			GROUP BY co.contrato_id
		),
		-- LO COBRADO DENTRO DEL PERÍODO, que es otra cosa que lo cobrado en total.
		--
		-- El reporte que la Jefatura usa de referencia (su tabla dinámica de noviembre) mide
		-- esto: de las ventas colocadas en el mes, cuánto entró EN EL MES. Sumando todos los
		-- cobros del contrato, las mismas ventas de noviembre daban ₡752.005 para un vendedor
		-- donde su reporte decía ₡437.000 — la diferencia era lo que esas ventas siguieron
		-- pagando en diciembre. Las dos cifras son ciertas y miden cosas distintas; mezclarlas
		-- es lo que no se puede.
		pago_periodo AS (
			SELECT co.contrato_id,
			       sum(co.monto) AS monto,
			       count(*)      AS veces
			FROM cobro_cxc co
			JOIN colocado ON colocado.id = co.contrato_id
			WHERE co.empresa_id = $1::uuid
			  AND co.fecha_pago BETWEEN $2::date AND $3::date
			GROUP BY co.contrato_id
		),
		saldo AS (
			-- El saldo se calcula igual que en la consulta de cartera (monto menos aplicado):
			-- cargo_cxc no tiene columna de saldo, y una fórmula propia acá daría otra cifra
			-- para lo mismo en dos pantallas.
			SELECT g.contrato_id, sum(g.monto - g.monto_aplicado) AS saldo
			FROM cargo_cxc g
			JOIN colocado ON colocado.id = g.contrato_id
			WHERE g.empresa_id = $1::uuid AND g.monto > g.monto_aplicado
			GROUP BY g.contrato_id
		)
		SELECT COALESCE(col.vendedor_id::text, ''),
		       col.vendedor_origen,
		       COALESCE(cat.nombre, ''),
		       COALESCE(cat.id::text, ''),
		       count(*),
		       COALESCE(sum(col.cuota_vigente), 0),
		       count(*) FILTER (WHERE pago.monto IS NOT NULL),
		       -- Arrancados que además ya se pueden juzgar: la pareja coherente del denominador.
		       count(*) FILTER (WHERE pago.monto IS NOT NULL
		                          AND col.fecha_inicial <= CURRENT_DATE - (col.dias_arranque || ' days')::interval),
		       -- Recaudado: SOLO lo que entró dentro del período. El acumulado de siempre va
		       -- en la columna de al lado.
		       COALESCE(sum(pp.monto), 0),
		       COALESCE(sum(pago.monto), 0),
		       -- Cuántos pagos entraron en el período. Pedido de la Jefatura: «agregar en el
		       -- reporte cantidad de pagos basado en el flujo de pagos cargados». Son pagos,
		       -- no contratos: un contrato quincenal trae dos por mes.
		       COALESCE(sum(pp.veces), 0)::int,
		       -- En espera: todavía dentro del plazo que su propia forma de pago concede.
		       count(*) FILTER (WHERE col.fecha_inicial > CURRENT_DATE - (col.dias_arranque || ' days')::interval),
		       COALESCE(sum(saldo.saldo), 0),
		       -- PMC: días de la venta a su primera cuota. Solo ventas posteriores al primer
		       -- cobro cargado; sobre las demás no se sabe y un número sería una invención.
		       COALESCE(round(avg(pago.primero - col.fecha_inicial)
		           FILTER (WHERE pago.primero IS NOT NULL
		                     AND col.fecha_inicial >= (SELECT desde FROM cobertura)))::text, ''),
		       count(*) FILTER (WHERE pago.primero IS NOT NULL
		                          AND col.fecha_inicial >= (SELECT desde FROM cobertura)),
		       -- PMP: días entre una cuota y la siguiente. Necesita al menos dos cobros; con uno
		       -- solo no hay intervalo que medir.
		       COALESCE(round(avg((pago.ultimo - pago.primero)::numeric / NULLIF(pago.veces - 1, 0))
		           FILTER (WHERE pago.veces > 1))::text, ''),
		       count(*) FILTER (WHERE pago.veces > 1)
		FROM colocado col
		LEFT JOIN pago ON pago.contrato_id = col.id
		LEFT JOIN pago_periodo pp ON pp.contrato_id = col.id
		LEFT JOIN saldo ON saldo.contrato_id = col.id
		-- La categoría cuelga del vendedor del CATÁLOGO, no del nombre que trae el archivo: un
		-- vendedor que el catálogo todavía no reconoce no tiene a qué equipo pertenecer.
		LEFT JOIN cxc_vendedor ven ON ven.id = col.vendedor_id
		LEFT JOIN cxc_categoria_vendedor cat
		       ON cat.id = ven.categoria_id AND cat.empresa_id = $1::uuid AND cat.activa
		GROUP BY 1, 2, 3, 4
		ORDER BY 6 DESC, 2`

	// Los meses que cubre el rango, para escalar las metas mensuales. SE CUENTAN, no se estiman
	// dividiendo días: ya hubo un «658 % SE PASÓ» en presupuesto por comparar nueve meses de
	// gasto contra tres de presupuesto.
	meses := 1
	if d, err := time.Parse("2006-01-02", desde); err == nil {
		if h, err := time.Parse("2006-01-02", hasta); err == nil {
			meses = MesesDelPeriodo(d, h)
		}
	}

	// El catálogo y las metas se leen UNA vez, no por fila: con 88 personas y varios
	// indicadores activos, resolver la cascada contra la base en cada celda serían cientos de
	// viajes para contestar algo que cabe en dos consultas.
	indicadores, err := r.IndicadoresDe(ctx, empresaID, true)
	if err != nil {
		return ReporteVendedores{}, err
	}
	metas, err := r.MetasDeclaradasDe(ctx, empresaID)
	if err != nil {
		return ReporteVendedores{}, err
	}

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return ReporteVendedores{}, fmt.Errorf("cxc: listar vendedores: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var v Vendedor
		if err := rows.Scan(&v.ID, &v.Nombre, &v.Categoria, &v.CategoriaID,
			&v.Colocados, &v.CuotaColocada,
			&v.Arrancaron, &v.ArrancaronJuzgables, &v.Recaudado, &v.RecaudadoTotal,
			&v.PagosEnPeriodo, &v.EnEspera,
			&v.SaldoVivo, &v.PMCDias, &v.PMCBase, &v.PMPDias, &v.PMPBase); err != nil {
			return ReporteVendedores{}, fmt.Errorf("cxc: scan vendedor: %w", err)
		}
		// El denominador son los que YA se pueden juzgar. Si todos están en espera, no hay
		// porcentaje: un 0 % diría que fracasó quien todavía no ha tenido oportunidad.
		// La cuota media sale acá y no en SQL: con decimal el redondeo es el mismo que en el
		// resto del ERP, y en la consulta habría que repetir el COALESCE de la suma.
		if v.Colocados > 0 {
			v.CuotaMedia = v.CuotaColocada.Div(decimal.NewFromInt(int64(v.Colocados))).Round(2)
		}
		juzgables := v.Colocados - v.EnEspera
		if juzgables > 0 {
			v.PctArranque = decimal.NewFromInt(int64(v.ArrancaronJuzgables)).
				Div(decimal.NewFromInt(int64(juzgables))).
				Mul(decimal.NewFromInt(100)).
				Round(1).String()
		}
		// EL JUICIO, contra los indicadores que la empresa declaró (mig 0154).
		//
		// Antes acá había tres bloques escritos a mano, uno por meta. Ahora es un recorrido:
		// agregar una medición nueva no toca este archivo. Lo que no cambió es la regla que
		// importa —sin meta no se juzga— y por eso Evaluar devuelve el indicador con su valor
		// y el cumplimiento vacío en vez de un cero.
		v.Indicadores = make([]IndicadorEvaluado, 0, len(indicadores))
		for _, ind := range indicadores {
			meta, deQuien := metas.Para(ind.ID, v.ID, v.CategoriaID)
			ev := Evaluar(ind, v, meta, deQuien, meses)
			v.Indicadores = append(v.Indicadores, ev)
			if ev.Cumple != "" {
				v.MetasJuzgadas++
				if ev.Logrado {
					v.MetasLogradas++
				}
			}
		}

		out.Items = append(out.Items, v)
	}
	if err := rows.Err(); err != nil {
		return ReporteVendedores{}, err
	}

	out.Totales = sumarVendedores(out.Items)

	// LOS MESES QUE DE VERDAD TIENEN VENTAS. Salen de la cartera entera, no del rango elegido:
	// el selector tiene que poder llevar a un mes que ahora mismo no se está mirando.
	const qMeses = `
		SELECT to_char(fecha_inicial, 'YYYY-MM') AS mes, count(*)::int
		FROM contrato_cxc
		WHERE empresa_id = $1::uuid AND vendedor_origen <> ''
		GROUP BY 1
		ORDER BY 1 DESC`
	fm, err := r.pool.Query(ctx, qMeses, empresaID)
	if err != nil {
		return ReporteVendedores{}, fmt.Errorf("cxc: meses con ventas: %w", err)
	}
	defer fm.Close()
	for fm.Next() {
		var m MesConVentas
		if err := fm.Scan(&m.Mes, &m.Ventas); err != nil {
			return ReporteVendedores{}, fmt.Errorf("cxc: scan mes con ventas: %w", err)
		}
		out.MesesConVentas = append(out.MesesConVentas, m)
	}
	return out, fm.Err()
}

// sumarVendedores arma el pie de la tabla.
//
// EN BRUTO, SIN NETEAR: son las sumas tal cual, antes de cualquier descuento por forma de pago
// —IVA, comisión bancaria— que todavía no está declarado en el sistema.
//
// Los dos períodos medios no se suman: se promedian PESANDO POR SU BASE. Un promedio simple
// daría el mismo peso al vendedor que colocó 800 contratos y al que colocó 2, y el total diría
// algo que ninguna fila dice.
func sumarVendedores(items []Vendedor) TotalesVendedores {
	tot := TotalesVendedores{Vendedores: len(items)}
	pmcSuma, pmcBase := decimal.Zero, 0
	pmpSuma, pmpBase := decimal.Zero, 0
	arrancaronJuzgables := 0

	for _, v := range items {
		tot.Colocados += v.Colocados
		tot.CuotaColocada = tot.CuotaColocada.Add(v.CuotaColocada)
		tot.Arrancaron += v.Arrancaron
		tot.Recaudado = tot.Recaudado.Add(v.Recaudado)
		tot.RecaudadoTotal = tot.RecaudadoTotal.Add(v.RecaudadoTotal)
		tot.PagosEnPeriodo += v.PagosEnPeriodo
		tot.SaldoVivo = tot.SaldoVivo.Add(v.SaldoVivo)
		tot.EnEspera += v.EnEspera
		arrancaronJuzgables += v.ArrancaronJuzgables

		if d, err := decimal.NewFromString(v.PMCDias); err == nil && v.PMCBase > 0 {
			pmcSuma = pmcSuma.Add(d.Mul(decimal.NewFromInt(int64(v.PMCBase))))
			pmcBase += v.PMCBase
		}
		if d, err := decimal.NewFromString(v.PMPDias); err == nil && v.PMPBase > 0 {
			pmpSuma = pmpSuma.Add(d.Mul(decimal.NewFromInt(int64(v.PMPBase))))
			pmpBase += v.PMPBase
		}
	}

	if juzgables := tot.Colocados - tot.EnEspera; juzgables > 0 {
		tot.PctArranque = decimal.NewFromInt(int64(arrancaronJuzgables)).
			Div(decimal.NewFromInt(int64(juzgables))).
			Mul(decimal.NewFromInt(100)).Round(1).String()
	}
	if pmcBase > 0 {
		tot.PMCDias = pmcSuma.Div(decimal.NewFromInt(int64(pmcBase))).Round(0).String()
	}
	if pmpBase > 0 {
		tot.PMPDias = pmpSuma.Div(decimal.NewFromInt(int64(pmpBase))).Round(0).String()
	}
	return tot
}
