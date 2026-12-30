package cxc

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// EL DINERO QUE ENTRÓ Y NO TIENE DUEÑO: POR QUÉ.
//
// La bandeja de «sin identificar» ya existía y ya decía, cobro por cobro, «no está en la
// cartera». Lo que no decía era por qué, y sin eso la bandeja no se puede trabajar: el operador
// abre 660 líneas, intenta identificarlas una por una y fracasa las 660 veces, porque el
// contrato al que habría que enlazarlas NO EXISTE en la base.
//
// La causa la planteó la Jefatura: «probablemente sean contratos que se inactivaron, y en los
// nuevos listados no aparecieron debido a eso». El archivo maestro de cartera es una FOTO DEL
// PRESENTE: trae los contratos vivos el día que se exporta. Un contrato cancelado en febrero ya
// no sale en esa foto, pero sus pagos de enero y febrero sí vienen en el archivo de pagos.
//
// Medido sobre los 660 de Coopeprofa, la evidencia es contundente:
//
//   - 270 de 271 números caen DENTRO del rango de la cartera viva (CO8137 a CO27074).
//   - 183 tienen vivos a sus DOS vecinos inmediatos: son huecos en una numeración continua.
//   - El volumen decae de 143 cobros en enero a 7 en noviembre, que es justo lo que se espera
//     si la causa es «salir de la cartera»: cuanto más viejo el mes, más tiempo ha tenido un
//     contrato para irse.
//
// Por eso esta consulta no clasifica por lo que el cobro dice de sí mismo, sino por DÓNDE CAE
// SU NÚMERO respecto de la cartera que sí está. Es la única señal que queda cuando el contrato
// ya no existe.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// Causas posibles. Son dos y se distinguen solas; no hay una tercera que el sistema pueda
// afirmar sin inventar.
const (
	// CausaSalioDeLaCartera: el número cae dentro del rango de la cartera viva. El contrato
	// existió y ya no viene en el archivo.
	CausaSalioDeLaCartera = "SALIO_DE_LA_CARTERA"
	// CausaAjenaALaCartera: el número cae fuera del rango de su serie. No es un contrato de
	// esta cartera y el archivo de pagos lo trajo igual.
	CausaAjenaALaCartera = "AJENA_A_LA_CARTERA"
	// CausaSinNumero: el archivo no trajo número de contrato. NO es un contrato que salió: es
	// una fila incompleta en el origen, y se arregla pidiendo el dato, no buscando en la
	// cartera. En Coopeprofa son 25 cobros por ₡1.665.000 —el 31 % del dinero sin dueño— con
	// 25 referencias bancarias distintas: 25 pagos de 25 clientes, no uno.
	CausaSinNumero = "SIN_NUMERO"
)

// ContratoSinDueno es un contrato del archivo de pagos que la cartera no tiene.
type ContratoSinDueno struct {
	Numero string `json:"numero"`
	Cobros int    `json:"cobros"`
	// Monto: lo que ese contrato pagó y nadie está contando.
	Monto decimal.Decimal `json:"monto"`
	// Desde y Hasta: entre qué fechas pagó. Un contrato que dejó de pagar en marzo se fue en
	// marzo; uno que pagó hasta noviembre salió hace nada y es el más fácil de recuperar.
	Desde string `json:"desde"`
	Hasta string `json:"hasta"`
	Causa string `json:"causa"`
	// VecinosVivos: si los dos números contiguos están en la cartera. Cuando es así, el número
	// es un hueco en una numeración continua y la causa deja de ser una conjetura.
	VecinosVivos bool `json:"vecinos_vivos"`
	// Canal y Asociacion: por dónde entró la plata. Sirve para ir a preguntar al lugar
	// correcto: una asociación solidarista sabe a quién le sigue descontando.
	Canal      string `json:"canal"`
	Asociacion string `json:"asociacion"`
}

// GrupoSinDueno agrupa los contratos por causa, para que el encabezado diga de qué tamaño es
// cada problema antes de abrir la lista.
type GrupoSinDueno struct {
	Causa     string          `json:"causa"`
	Etiqueta  string          `json:"etiqueta"`
	Contratos int             `json:"contratos"`
	Cobros    int             `json:"cobros"`
	Monto     decimal.Decimal `json:"monto"`
}

// DiagnosticoSinIdentificar es la respuesta entera.
type DiagnosticoSinIdentificar struct {
	Cobros    int             `json:"cobros"`
	Monto     decimal.Decimal `json:"monto"`
	Contratos int             `json:"contratos"`
	// ConVecinosVivos: cuántos contratos son huecos en la numeración. Es el dato que convierte
	// la hipótesis en evidencia, así que va arriba y no escondido en la lista.
	ConVecinosVivos int `json:"con_vecinos_vivos"`
	// Series: entre qué números va cada serie de la cartera, para que la comparación sea
	// verificable por quien lee la pantalla.
	//
	// VA POR SERIE Y NO EN UN SOLO RANGO. La cartera tiene dos numeraciones que no se tocan
	// —CO de 8137 a 27074 y OP- de 336 a 9201— más algún caso suelto. Con un rango único la
	// comparación daba 130 a 27074 y entonces casi cualquier número caía «dentro»: la prueba
	// perdía su fuerza justo donde tenía que tenerla.
	Series     []SerieCartera     `json:"series"`
	Grupos     []GrupoSinDueno    `json:"grupos"`
	Contratos_ []ContratoSinDueno `json:"lista"`
}

// SerieCartera es una numeración de contratos y hasta dónde llega.
type SerieCartera struct {
	Prefijo   string `json:"prefijo"`
	Contratos int    `json:"contratos"`
	Desde     string `json:"desde"`
	Hasta     string `json:"hasta"`
}

// DiagnosticarSinIdentificar arma el retrato del dinero sin dueño.
func (r *pgRepository) DiagnosticarSinIdentificar(
	ctx context.Context, empresaID string,
) (DiagnosticoSinIdentificar, error) {
	var d DiagnosticoSinIdentificar

	const q = `
		WITH viva AS (
			-- La cartera que sí está, partida en PREFIJO y NÚMERO. El prefijo identifica la
			-- serie (CO, OP-); el número es la posición dentro de ella.
			SELECT regexp_replace(numero, '[0-9].*$', '', 'g')              AS pre,
			       NULLIF(regexp_replace(numero, '\D', '', 'g'), '')::bigint AS num
			  FROM contrato_cxc
			 WHERE empresa_id = $1::uuid
		),
		rango AS (
			-- Un rango POR SERIE. Ver el comentario de Series en el tipo: con un rango único
			-- las dos numeraciones se mezclaban y casi todo caía «dentro».
			SELECT pre, min(num) AS lo, max(num) AS hi
			  FROM viva WHERE num IS NOT NULL GROUP BY pre
		),
		huerfano AS (
			SELECT COALESCE(k.contrato_origen, '')                           AS numero,
			       regexp_replace(COALESCE(k.contrato_origen, ''), '[0-9].*$', '', 'g') AS pre,
			       NULLIF(regexp_replace(COALESCE(k.contrato_origen, ''), '\D', '', 'g'), '')::bigint AS num,
			       count(*)          AS cobros,
			       sum(k.monto)      AS monto,
			       min(k.fecha_pago) AS desde,
			       max(k.fecha_pago) AS hasta,
			       (array_agg(COALESCE(f.nombre, '') ORDER BY k.fecha_pago DESC))[1] AS canal,
			       (array_agg(COALESCE(a.nombre, '') ORDER BY k.fecha_pago DESC))[1] AS asociacion
			  FROM cobro_cxc k
			  LEFT JOIN cxc_forma_pago f ON f.id = k.forma_pago_id
			  LEFT JOIN cxc_asociacion a ON a.id = k.asociacion_id
			 WHERE k.empresa_id = $1::uuid AND k.contrato_id IS NULL
			 GROUP BY 1, 2, 3
		)
		SELECT h.numero, h.cobros, h.monto, h.desde::text, h.hasta::text,
		       CASE
		         WHEN h.numero = '' OR h.num IS NULL THEN 'SIN_NUMERO'
		         -- Dentro del rango de su serie, O pegado a un contrato vivo de ella.
		         --
		         -- LO SEGUNDO ES POR LOS BORDES. CO8136 quedaba fuera por UNO: la serie viva
		         -- empieza en CO8137 justamente porque él se fue, así que la regla del rango
		         -- lo expulsaba por la misma razón que lo explica. Tener de vecino inmediato a
		         -- un contrato vivo es la misma evidencia que estar en medio, no un margen
		         -- inventado para que el número quede mejor.
		         WHEN EXISTS (SELECT 1 FROM rango g
		                       WHERE g.pre = h.pre AND h.num BETWEEN g.lo AND g.hi)
		           OR EXISTS (SELECT 1 FROM viva v
		                       WHERE v.pre = h.pre AND v.num IN (h.num - 1, h.num + 1))
		           THEN 'SALIO_DE_LA_CARTERA'
		         ELSE 'AJENA_A_LA_CARTERA'
		       END AS causa,
		       (h.num IS NOT NULL
		        AND EXISTS (SELECT 1 FROM viva v WHERE v.pre = h.pre AND v.num = h.num - 1)
		        AND EXISTS (SELECT 1 FROM viva v WHERE v.pre = h.pre AND v.num = h.num + 1)) AS vecinos,
		       h.canal, h.asociacion
		  FROM huerfano h
		 ORDER BY h.monto DESC, h.numero`
	filas, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return d, fmt.Errorf("cxc: diagnóstico sin identificar: %w", err)
	}
	defer filas.Close()

	porCausa := map[string]*GrupoSinDueno{}
	for filas.Next() {
		var c ContratoSinDueno
		if err := filas.Scan(&c.Numero, &c.Cobros, &c.Monto, &c.Desde, &c.Hasta,
			&c.Causa, &c.VecinosVivos, &c.Canal, &c.Asociacion); err != nil {
			return d, fmt.Errorf("cxc: leer sin identificar: %w", err)
		}
		d.Contratos_ = append(d.Contratos_, c)
		d.Cobros += c.Cobros
		d.Monto = d.Monto.Add(c.Monto)
		d.Contratos++
		if c.VecinosVivos {
			d.ConVecinosVivos++
		}
		g, ok := porCausa[c.Causa]
		if !ok {
			g = &GrupoSinDueno{Causa: c.Causa, Etiqueta: etiquetaDeCausa(c.Causa)}
			porCausa[c.Causa] = g
		}
		g.Contratos++
		g.Cobros += c.Cobros
		g.Monto = g.Monto.Add(c.Monto)
	}
	if err := filas.Err(); err != nil {
		return d, fmt.Errorf("cxc: recorrer sin identificar: %w", err)
	}

	// En orden fijo, el grupo grande primero: la pantalla no debe cambiar de forma entre cargas.
	for _, causa := range []string{CausaSalioDeLaCartera, CausaSinNumero, CausaAjenaALaCartera} {
		if g, ok := porCausa[causa]; ok {
			d.Grupos = append(d.Grupos, *g)
		}
	}

	// Las series de la cartera, para que quien lea pueda comprobar la comparación por su cuenta.
	sf, err := r.pool.Query(ctx, `
		SELECT pre, count(*)::int, min(num)::text, max(num)::text
		  FROM (SELECT regexp_replace(numero, '[0-9].*$', '', 'g') AS pre,
		               NULLIF(regexp_replace(numero, '\D', '', 'g'), '')::bigint AS num
		          FROM contrato_cxc WHERE empresa_id = $1::uuid) x
		 WHERE num IS NOT NULL
		 GROUP BY pre ORDER BY count(*) DESC`, empresaID)
	if err != nil {
		return d, fmt.Errorf("cxc: series de la cartera: %w", err)
	}
	defer sf.Close()
	for sf.Next() {
		var s SerieCartera
		if err := sf.Scan(&s.Prefijo, &s.Contratos, &s.Desde, &s.Hasta); err != nil {
			return d, fmt.Errorf("cxc: leer serie: %w", err)
		}
		d.Series = append(d.Series, s)
	}
	if err := sf.Err(); err != nil {
		return d, fmt.Errorf("cxc: recorrer series: %w", err)
	}
	if d.Series == nil {
		d.Series = []SerieCartera{}
	}
	if d.Contratos_ == nil {
		d.Contratos_ = []ContratoSinDueno{}
	}
	if d.Grupos == nil {
		d.Grupos = []GrupoSinDueno{}
	}
	return d, nil
}

// etiquetaDeCausa dice en palabras lo que la causa significa. El texto vive acá y no en la
// pantalla porque también viaja al archivo que se exporta, y los dos tienen que decir lo mismo.
func etiquetaDeCausa(c string) string {
	switch c {
	case CausaSalioDeLaCartera:
		return "El contrato salió de la cartera"
	case CausaSinNumero:
		return "El archivo no trajo el número de contrato"
	case CausaAjenaALaCartera:
		return "No es un contrato de esta cartera"
	}
	return c
}
