package cxc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
)

// EFECTIVIDAD DEL GESTOR DE COBROS (Jefatura de Cobros, 22-dic-2026).
//
// La definición es suya, literal: «cada contrato tiene una cuota; cantidad de contratos
// cobrables = sumatoria de esos contratos. Luego monto pagado / monto de la cartera cobrable.
// Por ejemplo, si tengo 1000 contratos de cuota 1000, el 100 % de la meta es 1 000 000, y si el
// gestor recuperó 900 000 su efectividad es 90 %». Y la segunda medida: «cantidad de contratos
// cobrados… si esos 900k correspondían a 700 contratos, la efectividad por contratos es 70 %».
//
// Cuenta TODO el dinero que entró en el mes, «independientemente de si está adelantado, atrasado
// o moroso»: el numerador no pregunta a qué cuota se aplicó.
//
// ── POR QUÉ LA META NO SON LOS CARGOS DEL MES ───────────────────────────────────────────────
// La primera versión usaba como meta la suma de los cargos que vencen en el mes, que parece lo
// natural. Medido contra noviembre de 2026 daba 9,7 % de efectividad cuando habían entrado
// ₡30,4 M: de los 5.003 contratos que pagaron, 1.817 ya NO tenían cuota de noviembre porque el
// archivo de cartera es del 22 de diciembre y su «fecha de próximo pago» ya se había movido con
// ese mismo pago. El denominador se encogía justo por los que sí pagaron, así que el indicador
// castigaba al gestor por cobrar. La meta son los contratos vigentes por su cuota, que no se
// mueve cuando alguien paga.
//
// Los contratos SIN cuota no entran ni arriba ni abajo: no se puede juzgar a nadie contra una
// meta que no existe. Se devuelven aparte, contados, para que nadie los dé por perdidos.

// ErrPeriodoInvalido: el mes no vino como YYYY-MM. Se devuelve como validación y no como fallo
// del servidor porque lo manda la pantalla, y una URL a mano puede traer cualquier cosa.
var ErrPeriodoInvalido = errors.New("cxc: el período va como YYYY-MM")

// EfectividadGestor es lo que rindió una cartera en un mes.
type EfectividadGestor struct {
	// GestorID vacío con Gestor «Sin asignar» es la fila de los contratos sin dueño. Va en la
	// lista y no escondida: es trabajo que no se le puede cobrar a nadie todavía.
	GestorID string `json:"gestor_id"`
	Gestor   string `json:"gestor"`
	// Cobrables: contratos vigentes con cuota declarada. Meta: la suma de esas cuotas.
	ContratosCobrables int    `json:"contratos_cobrables"`
	Meta               string `json:"meta"`
	// Cobrados: de cuántos entró dinero en el mes, con cualquier monto.
	ContratosCobrados int    `json:"contratos_cobrados"`
	Cobrado           string `json:"cobrado"`
	// Los dos porcentajes, ya calculados aquí: si los hiciera la pantalla, dos pantallas
	// podrían redondear distinto y el mismo gestor tendría dos notas.
	EfectividadMonto     string `json:"efectividad_monto"`
	EfectividadContratos string `json:"efectividad_contratos"`
	// NoMedibles: contratos de esta cartera sin cuota declarada. Quedan fuera del cálculo.
	NoMedibles int `json:"no_medibles"`
	// CobradoNoMedible: dinero que entró por esos contratos. No suma a la efectividad porque no
	// tiene meta contra la cual compararse, pero existe y se dice.
	CobradoNoMedible string `json:"cobrado_no_medible"`
}

// ReporteEfectividad es el mes completo: una fila por gestor y el total de la empresa.
type ReporteEfectividad struct {
	Periodo string              `json:"periodo"`
	Items   []EfectividadGestor `json:"items"`
	Total   EfectividadGestor   `json:"total"`
	// MesesConPagos: los meses que de verdad tienen cobros cargados, para que el selector
	// ofrezca eso y no una lista armada desde el reloj. Un selector inventado esconde los meses
	// que sí existen y ofrece los que no (ya pasó con el cap de meses de Bancos).
	MesesConPagos []string `json:"meses_con_pagos"`
	// Conciliacion: todo el dinero del mes, para que la suma cierre contra el extracto.
	Conciliacion ConciliacionMes `json:"conciliacion"`
	// Universo: la cartera completa, partida en lo que se puede medir y lo que no.
	Universo UniversoContratos `json:"universo"`
	// PorTramo: qué rindió cada tramo de mora. Las filas sin gestor_id son el total.
	PorTramo []EfectividadTramo `json:"por_tramo"`
	// RollRate: si la cartera sanó o se deterioró de un mes al siguiente. Mide algo que la
	// efectividad no ve: se puede cobrar mucho y terminar el mes peor que como se empezó.
	RollRate ResumenRollRate `json:"roll_rate"`
}

// porcentaje devuelve parte/total en porcentaje con un decimal. Sin total devuelve "" y no
// "0,0": un gestor sin cartera no tiene 0 % de efectividad, no tiene efectividad.
func porcentaje(parte, total decimal.Decimal) string {
	if total.IsZero() {
		return ""
	}
	return parte.Mul(decimal.NewFromInt(100)).Div(total).Round(1).String()
}

// EfectividadDeGestores arma el reporte de un mes (periodo "YYYY-MM").
func (r *pgRepository) EfectividadDeGestores(ctx context.Context, empresaID, periodo string) (ReporteEfectividad, error) {
	if _, err := time.Parse("2006-01", periodo); err != nil {
		return ReporteEfectividad{}, ErrPeriodoInvalido
	}
	// Una sola pasada: cada contrato vigente, con su cuota y lo que entró por él en el mes.
	// El LEFT JOIN de cobros va agregado por contrato ANTES de unir, para que un contrato con
	// tres pagos no se cuente tres veces en «contratos cobrables».
	q := `
		WITH pagos AS (
			SELECT contrato_id, sum(monto) AS pagado
			FROM cobro_cxc
			WHERE empresa_id = $1::uuid
			  AND to_char(fecha_pago,'YYYY-MM') = $2
			  AND contrato_id IS NOT NULL
			  AND estado <> 'REVERSADO'
			GROUP BY contrato_id
		)
		SELECT COALESCE(c.gestor_id::text,''), COALESCE(g.nombre,''),
		       count(*) FILTER (WHERE c.cuota_vigente > 0)                         AS cobrables,
		       COALESCE(sum(c.cuota_vigente) FILTER (WHERE c.cuota_vigente > 0),0)  AS meta,
		       count(*) FILTER (WHERE c.cuota_vigente > 0 AND p.pagado > 0)         AS cobrados,
		       COALESCE(sum(p.pagado) FILTER (WHERE c.cuota_vigente > 0),0)         AS cobrado,
		       count(*) FILTER (WHERE c.cuota_vigente <= 0)                         AS no_medibles,
		       COALESCE(sum(p.pagado) FILTER (WHERE c.cuota_vigente <= 0),0)        AS cobrado_no_medible
		FROM contrato_cxc c
		LEFT JOIN cxc_gestor g ON g.id = c.gestor_id
		LEFT JOIN pagos p ON p.contrato_id = c.id
		WHERE c.empresa_id = $1::uuid AND c.estado = 'ACTIVO'
		GROUP BY 1, 2
		ORDER BY 4 DESC`
	rows, err := r.pool.Query(ctx, q, empresaID, periodo)
	if err != nil {
		return ReporteEfectividad{}, fmt.Errorf("cxc: efectividad de gestores: %w", err)
	}
	defer rows.Close()

	out := ReporteEfectividad{Periodo: periodo, Items: []EfectividadGestor{}, MesesConPagos: []string{}}
	var metaTotal, cobradoTotal, noMedibleTotal decimal.Decimal
	for rows.Next() {
		var e EfectividadGestor
		var meta, cobrado, noMedible decimal.Decimal
		if err := rows.Scan(&e.GestorID, &e.Gestor, &e.ContratosCobrables, &meta,
			&e.ContratosCobrados, &cobrado, &e.NoMedibles, &noMedible); err != nil {
			return ReporteEfectividad{}, fmt.Errorf("cxc: scan efectividad: %w", err)
		}
		if e.Gestor == "" {
			e.Gestor = "Sin asignar"
		}
		e.Meta, e.Cobrado, e.CobradoNoMedible = meta.StringFixed(2), cobrado.StringFixed(2), noMedible.StringFixed(2)
		e.EfectividadMonto = porcentaje(cobrado, meta)
		e.EfectividadContratos = porcentaje(decimal.NewFromInt(int64(e.ContratosCobrados)),
			decimal.NewFromInt(int64(e.ContratosCobrables)))

		out.Total.ContratosCobrables += e.ContratosCobrables
		out.Total.ContratosCobrados += e.ContratosCobrados
		out.Total.NoMedibles += e.NoMedibles
		metaTotal = metaTotal.Add(meta)
		cobradoTotal = cobradoTotal.Add(cobrado)
		noMedibleTotal = noMedibleTotal.Add(noMedible)
		out.Items = append(out.Items, e)
	}
	if err := rows.Err(); err != nil {
		return ReporteEfectividad{}, err
	}
	meses, err := r.pool.Query(ctx, `
		SELECT DISTINCT to_char(fecha_pago,'YYYY-MM') AS mes
		FROM cobro_cxc WHERE empresa_id = $1::uuid AND estado <> 'REVERSADO'
		ORDER BY mes DESC`, empresaID)
	if err != nil {
		return ReporteEfectividad{}, fmt.Errorf("cxc: meses con pagos: %w", err)
	}
	defer meses.Close()
	for meses.Next() {
		var m string
		if err := meses.Scan(&m); err != nil {
			return ReporteEfectividad{}, fmt.Errorf("cxc: scan mes: %w", err)
		}
		out.MesesConPagos = append(out.MesesConPagos, m)
	}
	if err := meses.Err(); err != nil {
		return ReporteEfectividad{}, err
	}

	out.Total.Gestor = "Toda la cartera"
	out.Total.Meta, out.Total.Cobrado = metaTotal.StringFixed(2), cobradoTotal.StringFixed(2)
	out.Total.CobradoNoMedible = noMedibleTotal.StringFixed(2)
	out.Total.EfectividadMonto = porcentaje(cobradoTotal, metaTotal)
	out.Total.EfectividadContratos = porcentaje(decimal.NewFromInt(int64(out.Total.ContratosCobrados)),
		decimal.NewFromInt(int64(out.Total.ContratosCobrables)))
	return out, nil
}

// UltimoMesConPagos devuelve el mes más reciente con cobros cargados ("" si no hay ninguno).
// Es lo que la pantalla abre por defecto: el mes en curso puede no tener nada cargado todavía y
// mostraría un cero que no es un cero, sino un «no hay datos».
func (r *pgRepository) UltimoMesConPagos(ctx context.Context, empresaID string) (string, error) {
	var mes *string
	err := r.pool.QueryRow(ctx, `
		SELECT max(to_char(fecha_pago,'YYYY-MM'))
		FROM cobro_cxc WHERE empresa_id = $1::uuid AND estado <> 'REVERSADO'`, empresaID).Scan(&mes)
	if err != nil {
		return "", fmt.Errorf("cxc: último mes con pagos: %w", err)
	}
	if mes == nil {
		return "", nil
	}
	return *mes, nil
}
