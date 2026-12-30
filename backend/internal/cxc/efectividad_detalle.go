package cxc

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// EL DETALLE DETRÁS DE LA EFECTIVIDAD (Jefatura de Cobros, 23-dic-2026).
//
// Pedido así: «hay que profundizar en el detalle porque estaba tratando de cuadrar en el Excel
// a ver si coinciden los datos y me parece que no; había que mostrar la totalidad de los
// contratos, cuáles sí eran cobrables, cuáles no, y si quisiera ver en qué tramo hubo mejor
// efectividad del gestor».
//
// ── POR QUÉ NO CUADRABA ─────────────────────────────────────────────────────────────────────
// En noviembre de 2026 entraron ₡30.442.550. La pantalla mostraba ₡24.597.550 medidos y
// ₡5.802.500 de contratos sin cuota. Faltaban ₡42.500: SIETE COBROS QUE ENTRARON SIN CONTRATO
// IDENTIFICADO. No estaban mal sumados ni escondidos a propósito; es que no son de nadie
// todavía, así que no aparecían en ninguna de las dos cifras. Quien sume el reporte del banco
// contra la pantalla encuentra esa diferencia y no tiene cómo explicarla.
//
// La conciliación la cierra: TODO lo que entró = lo medido + lo de contratos sin cuota + lo que
// falta identificar. Tres sumandos y un total que tiene que dar el extracto.

// ConciliacionMes explica, peso por peso, todo el dinero que entró en el mes.
type ConciliacionMes struct {
	// TotalEntro: todos los cobros del mes que no están reversados. Es la cifra que debe
	// coincidir con el reporte del origen o del banco.
	TotalEntro string `json:"total_entro"`
	Cobros     int    `json:"cobros"`
	// EnMedicion: lo que entró por contratos CON cuota. Es el numerador de la efectividad.
	EnMedicion string `json:"en_medicion"`
	// FueraPorSinCuota: entró por contratos sin cuota declarada. Dinero real, sin meta contra
	// la cual medirlo.
	FueraPorSinCuota string `json:"fuera_por_sin_cuota"`
	// SinIdentificar: cobros que no se pudieron pegar a ningún contrato. No son de ningún
	// gestor, y por eso no están en ninguna fila del reporte.
	SinIdentificar       string `json:"sin_identificar"`
	CobrosSinIdentificar int    `json:"cobros_sin_identificar"`
}

// UniversoContratos es la totalidad de la cartera, partida en lo que se puede medir y lo que no.
type UniversoContratos struct {
	Total int `json:"total"`
	// Cobrables: con cuota declarada. NoCobrables: sin ella, el resto.
	Cobrables   int `json:"cobrables"`
	NoCobrables int `json:"no_cobrables"`
	// De los cobrables, cuántos pagaron algo en el mes y cuántos no. Pagaron + NoPagaron =
	// Cobrables, siempre: es la partición que la Jefatura pidió poder ver completa.
	Pagaron   int `json:"pagaron"`
	NoPagaron int `json:"no_pagaron"`
	// De los NO cobrables, cuántos pagaron igual. Son los que más confunden al cuadrar: entró
	// plata por ellos pero no mueven ningún porcentaje.
	NoCobrablesQuePagaron int `json:"no_cobrables_que_pagaron"`
}

// EfectividadTramo es lo que rindió un tramo de mora dentro de un mes.
//
// EL TRAMO SE MIDE AL EMPEZAR EL MES, no hoy. Es la diferencia entre un indicador útil y uno
// que se engaña solo: quien pagó salió de mora, así que con el tramo de hoy casi todo lo
// cobrado aparecería en «Al día» y los tramos profundos saldrían siempre en cero. Lo que se
// quiere saber es con qué cartera arrancó el gestor el mes y cuánto logró sacar de cada parte.
type EfectividadTramo struct {
	// EsTotal marca la fila del total de la empresa para ese tramo.
	//
	// NO se deduce de que el gestor venga vacío, aunque lo parezca: los contratos SIN gestor
	// también traen el gestor vacío, así que el total y «Sin asignar» salían como la misma
	// cosa y el tramo aparecía repetido. Se marca aquí, donde se sabe cuál es cuál.
	EsTotal              bool   `json:"es_total"`
	GestorID             string `json:"gestor_id"`
	Codigo               string `json:"codigo"`
	Etiqueta             string `json:"etiqueta"`
	Orden                int    `json:"orden"`
	ContratosCobrables   int    `json:"contratos_cobrables"`
	Meta                 string `json:"meta"`
	ContratosCobrados    int    `json:"contratos_cobrados"`
	Cobrado              string `json:"cobrado"`
	EfectividadMonto     string `json:"efectividad_monto"`
	EfectividadContratos string `json:"efectividad_contratos"`
}

// sqlMoraAlInicio reconstruye en cuántos días de mora venía cada contrato al arrancar el mes.
//
// Un cargo estaba vencido ese día si vencía antes y lo aplicado a él POR COBROS ANTERIORES a esa
// fecha no lo cubría. Mirar `monto_aplicado` de hoy sería mirar el futuro: diría que no estaba
// vencido porque se pagó después, que es justo el trabajo que se quiere medir.
const sqlMoraAlInicio = `
	abiertos_al_inicio AS (
		SELECT g.contrato_id, g.vence_en, g.monto,
		       COALESCE((
		           SELECT sum(a.monto) FROM cobro_aplicacion a
		           JOIN cobro_cxc k ON k.id = a.cobro_id
		           WHERE a.cargo_id = g.id AND k.fecha_pago < $3::date AND k.estado <> 'REVERSADO'
		       ), 0) AS pagado_antes
		  FROM cargo_cxc g
		 WHERE g.empresa_id = $1::uuid AND g.vence_en < $3::date
	),
	mora AS (
		SELECT contrato_id, ($3::date - min(vence_en))::int AS dias
		  FROM abiertos_al_inicio WHERE monto > pagado_antes GROUP BY contrato_id
	)`

// sqlPagosDelMes: lo que entró por cada contrato en el mes medido, agregado ANTES de unir para
// que un contrato con tres pagos no se cuente tres veces.
const sqlPagosDelMes = `
	pagos AS (
		SELECT contrato_id, sum(monto) AS pagado
		  FROM cobro_cxc
		 WHERE empresa_id = $1::uuid AND to_char(fecha_pago,'YYYY-MM') = $2
		   AND contrato_id IS NOT NULL AND estado <> 'REVERSADO'
		 GROUP BY contrato_id
	)`

// inicioDelPeriodo devuelve el primer día del mes "YYYY-MM".
func inicioDelPeriodo(periodo string) (time.Time, error) {
	t, err := time.Parse("2006-01", periodo)
	if err != nil {
		return time.Time{}, ErrPeriodoInvalido
	}
	return t, nil
}

// ConciliacionDelMes cierra la suma del dinero del mes.
func (r *pgRepository) ConciliacionDelMes(ctx context.Context, empresaID, periodo string) (ConciliacionMes, error) {
	if _, err := inicioDelPeriodo(periodo); err != nil {
		return ConciliacionMes{}, err
	}
	var out ConciliacionMes
	var total, medido, sinCuota, sinID decimal.Decimal
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(sum(k.monto),0),
		       count(*)::int,
		       COALESCE(sum(k.monto) FILTER (WHERE c.id IS NOT NULL AND c.cuota_vigente > 0),0),
		       COALESCE(sum(k.monto) FILTER (WHERE c.id IS NOT NULL AND c.cuota_vigente <= 0),0),
		       COALESCE(sum(k.monto) FILTER (WHERE k.contrato_id IS NULL),0),
		       count(*) FILTER (WHERE k.contrato_id IS NULL)::int
		  FROM cobro_cxc k
		  LEFT JOIN contrato_cxc c ON c.id = k.contrato_id AND c.estado = 'ACTIVO'
		 WHERE k.empresa_id = $1::uuid AND to_char(k.fecha_pago,'YYYY-MM') = $2
		   AND k.estado <> 'REVERSADO'`, empresaID, periodo).
		Scan(&total, &out.Cobros, &medido, &sinCuota, &sinID, &out.CobrosSinIdentificar)
	if err != nil {
		return ConciliacionMes{}, fmt.Errorf("cxc: conciliación del mes: %w", err)
	}
	out.TotalEntro, out.EnMedicion = total.StringFixed(2), medido.StringFixed(2)
	out.FueraPorSinCuota, out.SinIdentificar = sinCuota.StringFixed(2), sinID.StringFixed(2)
	return out, nil
}

// UniversoDeContratos parte la cartera completa en cobrables y no cobrables, y dentro de cada
// parte dice cuántos pagaron. Nada queda fuera: Cobrables + NoCobrables = Total.
func (r *pgRepository) UniversoDeContratos(ctx context.Context, empresaID, periodo string) (UniversoContratos, error) {
	if _, err := inicioDelPeriodo(periodo); err != nil {
		return UniversoContratos{}, err
	}
	var u UniversoContratos
	err := r.pool.QueryRow(ctx, `
		WITH `+sqlPagosDelMes+`
		SELECT count(*)::int,
		       count(*) FILTER (WHERE c.cuota_vigente > 0)::int,
		       count(*) FILTER (WHERE c.cuota_vigente <= 0)::int,
		       count(*) FILTER (WHERE c.cuota_vigente > 0 AND p.pagado > 0)::int,
		       count(*) FILTER (WHERE c.cuota_vigente > 0 AND COALESCE(p.pagado,0) = 0)::int,
		       count(*) FILTER (WHERE c.cuota_vigente <= 0 AND p.pagado > 0)::int
		  FROM contrato_cxc c LEFT JOIN pagos p ON p.contrato_id = c.id
		 WHERE c.empresa_id = $1::uuid AND c.estado = 'ACTIVO'`, empresaID, periodo).
		Scan(&u.Total, &u.Cobrables, &u.NoCobrables, &u.Pagaron, &u.NoPagaron, &u.NoCobrablesQuePagaron)
	if err != nil {
		return UniversoContratos{}, fmt.Errorf("cxc: universo de contratos: %w", err)
	}
	return u, nil
}

// EfectividadPorTramo: qué rindió cada tramo de mora, en total y por gestor.
//
// Devuelve las dos cosas en una sola pasada —las filas con GestorID vacío son el total de la
// empresa— porque son la misma consulta con otro agrupamiento, y partirla en dos consultas
// abriría la puerta a que el total y el desglose no cuadren entre sí.
func (r *pgRepository) EfectividadPorTramo(ctx context.Context, empresaID, periodo string) ([]EfectividadTramo, error) {
	ini, err := inicioDelPeriodo(periodo)
	if err != nil {
		return nil, err
	}
	q := `
		WITH ` + sqlMoraAlInicio + `,` + sqlPagosDelMes + `,
		con_cargos AS (
			SELECT DISTINCT contrato_id FROM cargo_cxc WHERE empresa_id = $1::uuid
		),
		base AS (
			SELECT COALESCE(c.gestor_id::text,'') AS gestor_id,
			       -- UN CONTRATO SIN CUOTAS GENERADAS NO ESTÁ AL DÍA: no se sabe en qué está.
			       -- Metidos en «Al día» inflaban ese tramo con 2.211 contratos de los 5.495
			       -- (23-dic-2026) y hacían leer como salud lo que es falta de información.
			       CASE WHEN cc.contrato_id IS NULL THEN 'SIN_CARGOS' ELSE t.codigo END AS codigo,
			       CASE WHEN cc.contrato_id IS NULL THEN 'Sin cuotas generadas' ELSE t.etiqueta END AS etiqueta,
			       CASE WHEN cc.contrato_id IS NULL THEN 99 ELSE t.orden END AS orden,
			       c.cuota_vigente AS cuota, COALESCE(p.pagado,0) AS pagado
			  FROM contrato_cxc c
			  LEFT JOIN mora m ON m.contrato_id = c.id
			  LEFT JOIN pagos p ON p.contrato_id = c.id
			  LEFT JOIN con_cargos cc ON cc.contrato_id = c.id
			  LEFT JOIN cxc_tramo t ON t.empresa_id = c.empresa_id
			                       AND COALESCE(m.dias,0) BETWEEN t.dias_min AND t.dias_max
			 WHERE c.empresa_id = $1::uuid AND c.estado = 'ACTIVO' AND c.cuota_vigente > 0
			   AND (cc.contrato_id IS NULL OR t.codigo IS NOT NULL)
		)
		SELECT gestor_id, codigo, etiqueta, orden,
		       count(*)::int, sum(cuota),
		       count(*) FILTER (WHERE pagado > 0)::int, sum(pagado)
		  FROM base GROUP BY GROUPING SETS ((gestor_id, codigo, etiqueta, orden), (codigo, etiqueta, orden))
		 ORDER BY orden, gestor_id`
	rows, err := r.pool.Query(ctx, q, empresaID, periodo, ini)
	if err != nil {
		return nil, fmt.Errorf("cxc: efectividad por tramo: %w", err)
	}
	defer rows.Close()
	out := []EfectividadTramo{}
	for rows.Next() {
		var e EfectividadTramo
		var gestor *string
		var meta, cobrado decimal.Decimal
		if err := rows.Scan(&gestor, &e.Codigo, &e.Etiqueta, &e.Orden,
			&e.ContratosCobrables, &meta, &e.ContratosCobrados, &cobrado); err != nil {
			return nil, fmt.Errorf("cxc: scan tramo: %w", err)
		}
		// GROUPING SETS deja el gestor en NULL justo en la fila del total. Un gestor vacío
		// ('') es otra cosa: los contratos que no tienen dueño.
		e.EsTotal = gestor == nil
		if gestor != nil {
			e.GestorID = *gestor
		}
		e.Meta, e.Cobrado = meta.StringFixed(2), cobrado.StringFixed(2)
		e.EfectividadMonto = porcentaje(cobrado, meta)
		e.EfectividadContratos = porcentaje(
			decimal.NewFromInt(int64(e.ContratosCobrados)), decimal.NewFromInt(int64(e.ContratosCobrables)))
		out = append(out, e)
	}
	return out, rows.Err()
}

// FilaCarteraMedida es un contrato visto por el reporte de efectividad: lo que la pantalla
// cuenta, pero contrato por contrato, para poder revisarlo fuera del sistema.
//
// Lleva LA RAZÓN por la que un contrato no se midió, escrita en palabras y no como un código:
// quien abre el archivo para cuadrar un número no tiene por qué saber qué significa
// `cuota_vigente <= 0`.
type FilaCarteraMedida struct {
	Numero         string
	Cliente        string
	Identificacion string
	Gestor         string
	Asociacion     string
	TipoServicio   string
	Cuota          string
	Cobrable       bool
	PorQueNo       string
	TramoInicio    string
	DiasMoraInicio int
	PagadoEnElMes  string
	Cobros         int
	SaldoHoy       string
}

// CarteraMedidaDelMes devuelve una fila por contrato, con lo medido y lo no medido. `gestorID`
// vacío trae la empresa entera; con valor, solo esa cartera.
func (r *pgRepository) CarteraMedidaDelMes(ctx context.Context, empresaID, periodo, gestorID string) ([]FilaCarteraMedida, error) {
	ini, err := inicioDelPeriodo(periodo)
	if err != nil {
		return nil, err
	}
	q := `
		WITH ` + sqlMoraAlInicio + `,
		pagos AS (
			SELECT contrato_id, sum(monto) AS pagado, count(*)::int AS cobros
			  FROM cobro_cxc
			 WHERE empresa_id = $1::uuid AND to_char(fecha_pago,'YYYY-MM') = $2
			   AND contrato_id IS NOT NULL AND estado <> 'REVERSADO'
			 GROUP BY contrato_id
		),
		saldo AS (
			SELECT contrato_id, sum(monto - monto_aplicado) AS saldo
			  FROM cargo_cxc
			 WHERE empresa_id = $1::uuid AND estado IN ('ABIERTO','PARCIAL')
			 GROUP BY contrato_id
		)
		SELECT c.numero, c.cliente_nombre, COALESCE(c.documento,''),
		       COALESCE(g.nombre,''), COALESCE(a.nombre,''), COALESCE(c.tipo_servicio,''),
		       c.cuota_vigente, COALESCE(t.etiqueta,''), COALESCE(m.dias,0),
		       COALESCE(p.pagado,0), COALESCE(p.cobros,0), COALESCE(s.saldo,0)
		  FROM contrato_cxc c
		  LEFT JOIN cxc_gestor g ON g.id = c.gestor_id
		  LEFT JOIN cxc_asociacion a ON a.id = c.asociacion_id
		  LEFT JOIN mora m ON m.contrato_id = c.id
		  LEFT JOIN pagos p ON p.contrato_id = c.id
		  LEFT JOIN saldo s ON s.contrato_id = c.id
		  LEFT JOIN cxc_tramo t ON t.empresa_id = c.empresa_id
		                       AND COALESCE(m.dias,0) BETWEEN t.dias_min AND t.dias_max
		 WHERE c.empresa_id = $1::uuid AND c.estado = 'ACTIVO'`
	args := []any{empresaID, periodo, ini}
	if gestorID != "" {
		q += ` AND c.gestor_id = $4::uuid`
		args = append(args, gestorID)
	}
	q += ` ORDER BY COALESCE(g.nombre,'~'), c.numero`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("cxc: cartera medida: %w", err)
	}
	defer rows.Close()
	out := []FilaCarteraMedida{}
	for rows.Next() {
		var f FilaCarteraMedida
		var cuota, pagado, saldo decimal.Decimal
		if err := rows.Scan(&f.Numero, &f.Cliente, &f.Identificacion, &f.Gestor, &f.Asociacion,
			&f.TipoServicio, &cuota, &f.TramoInicio, &f.DiasMoraInicio,
			&pagado, &f.Cobros, &saldo); err != nil {
			return nil, fmt.Errorf("cxc: scan cartera medida: %w", err)
		}
		f.Cuota, f.PagadoEnElMes, f.SaldoHoy = cuota.StringFixed(2), pagado.StringFixed(2), saldo.StringFixed(2)
		f.Cobrable = cuota.GreaterThan(decimal.Zero)
		if !f.Cobrable {
			f.PorQueNo = "sin cuota declarada en el archivo del origen"
		}
		if f.Gestor == "" {
			f.Gestor = "Sin asignar"
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ── CÓMO SE MOVIÓ LA CARTERA (roll rate) ────────────────────────────────────────────────────
//
// Pedido por la Jefatura el 23-dic-2026 junto con «cualquier dato experto de cobranza necesario
// en los grandes y profesionales sistemas de cobranza». De los estándares de la industria este
// es el que esta base soporta hoy sin inventar nada: cuántos contratos empeoraron de tramo,
// cuántos mejoraron y cuántos siguieron igual, de un mes al siguiente.
//
// MIDE ALGO QUE LA EFECTIVIDAD NO VE. La efectividad dice cuánta plata entró; el roll rate dice
// si la cartera está sanando o pudriéndose. Se puede cobrar mucho y estar peor que el mes
// pasado: en noviembre de 2026 entraron ₡24,6 M medidos y aun así 2.314 contratos empeoraron de
// tramo contra 37 que mejoraron.
//
// LOS CONTRATOS SIN CUOTAS GENERADAS QUEDAN FUERA, no en «se mantuvo»: de ellos no se sabe el
// tramo ni al principio ni al final, así que contarlos como estables sería inventar estabilidad.

// MovimientoTramo es cuántos contratos pasaron de un tramo a otro entre dos cortes.
type MovimientoTramo struct {
	DesdeCodigo   string `json:"desde_codigo"`
	DesdeEtiqueta string `json:"desde_etiqueta"`
	DesdeOrden    int    `json:"desde_orden"`
	HastaCodigo   string `json:"hasta_codigo"`
	HastaEtiqueta string `json:"hasta_etiqueta"`
	HastaOrden    int    `json:"hasta_orden"`
	Contratos     int    `json:"contratos"`
	// Movimiento: "mejoro", "igual" o "empeoro". Lo decide el servidor y no la pantalla: dos
	// pantallas podrían ordenar los tramos distinto y pintar de verde un deterioro.
	Movimiento string `json:"movimiento"`
}

// ResumenRollRate es el movimiento del mes en tres números, más lo que no se pudo medir.
type ResumenRollRate struct {
	Mejoraron     int `json:"mejoraron"`
	SeMantuvieron int `json:"se_mantuvieron"`
	Empeoraron    int `json:"empeoraron"`
	// SinMedir: contratos sin cuotas generadas. No se sabe su tramo, así que no se cuentan ni
	// como estables ni como deteriorados.
	SinMedir int               `json:"sin_medir"`
	Detalle  []MovimientoTramo `json:"detalle"`
}

// RollRateDelMes compara el tramo al empezar el mes contra el tramo al empezar el siguiente.
func (r *pgRepository) RollRateDelMes(ctx context.Context, empresaID, periodo string) (ResumenRollRate, error) {
	ini, err := inicioDelPeriodo(periodo)
	if err != nil {
		return ResumenRollRate{}, err
	}
	fin := ini.AddDate(0, 1, 0)
	// La misma reconstrucción de `sqlMoraAlInicio`, en dos fechas. Se escribe con $3 y $4 porque
	// las dos mitades son idénticas salvo el corte: una sola definición de «estaba vencido».
	moraEn := func(param string) string {
		return `
		SELECT g.contrato_id, (` + param + `::date - min(g.vence_en))::int AS dias
		  FROM cargo_cxc g
		 WHERE g.empresa_id = $1::uuid AND g.vence_en < ` + param + `::date
		   AND g.monto > COALESCE((
		       SELECT sum(a.monto) FROM cobro_aplicacion a
		       JOIN cobro_cxc k ON k.id = a.cobro_id
		       WHERE a.cargo_id = g.id AND k.fecha_pago < ` + param + `::date AND k.estado <> 'REVERSADO'
		   ), 0)
		 GROUP BY g.contrato_id`
	}
	q := `
		WITH antes AS (` + moraEn("$2") + `),
		despues AS (` + moraEn("$3") + `),
		con_cargos AS (SELECT DISTINCT contrato_id FROM cargo_cxc WHERE empresa_id = $1::uuid)
		SELECT ta.codigo, ta.etiqueta, ta.orden, tb.codigo, tb.etiqueta, tb.orden, count(*)::int
		  FROM contrato_cxc c
		  JOIN con_cargos cc ON cc.contrato_id = c.id
		  LEFT JOIN antes a ON a.contrato_id = c.id
		  LEFT JOIN despues b ON b.contrato_id = c.id
		  JOIN cxc_tramo ta ON ta.empresa_id = c.empresa_id
		                   AND COALESCE(a.dias,0) BETWEEN ta.dias_min AND ta.dias_max
		  JOIN cxc_tramo tb ON tb.empresa_id = c.empresa_id
		                   AND COALESCE(b.dias,0) BETWEEN tb.dias_min AND tb.dias_max
		 WHERE c.empresa_id = $1::uuid AND c.estado = 'ACTIVO'
		 GROUP BY ta.codigo, ta.etiqueta, ta.orden, tb.codigo, tb.etiqueta, tb.orden
		 ORDER BY ta.orden, tb.orden`
	rows, err := r.pool.Query(ctx, q, empresaID, ini, fin)
	if err != nil {
		return ResumenRollRate{}, fmt.Errorf("cxc: roll rate: %w", err)
	}
	defer rows.Close()
	out := ResumenRollRate{Detalle: []MovimientoTramo{}}
	for rows.Next() {
		var m MovimientoTramo
		if err := rows.Scan(&m.DesdeCodigo, &m.DesdeEtiqueta, &m.DesdeOrden,
			&m.HastaCodigo, &m.HastaEtiqueta, &m.HastaOrden, &m.Contratos); err != nil {
			return ResumenRollRate{}, fmt.Errorf("cxc: scan roll rate: %w", err)
		}
		switch {
		case m.HastaOrden < m.DesdeOrden:
			m.Movimiento = "mejoro"
			out.Mejoraron += m.Contratos
		case m.HastaOrden > m.DesdeOrden:
			m.Movimiento = "empeoro"
			out.Empeoraron += m.Contratos
		default:
			m.Movimiento = "igual"
			out.SeMantuvieron += m.Contratos
		}
		out.Detalle = append(out.Detalle, m)
	}
	if err := rows.Err(); err != nil {
		return ResumenRollRate{}, err
	}
	// Los que no se pudieron medir, dichos y no escondidos.
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*)::int FROM contrato_cxc c
		 WHERE c.empresa_id = $1::uuid AND c.estado = 'ACTIVO'
		   AND NOT EXISTS (SELECT 1 FROM cargo_cxc g WHERE g.contrato_id = c.id)`,
		empresaID).Scan(&out.SinMedir); err != nil {
		return ResumenRollRate{}, fmt.Errorf("cxc: contratos sin cuotas: %w", err)
	}
	return out, nil
}
