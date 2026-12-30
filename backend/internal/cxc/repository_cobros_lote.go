package cxc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────
// CARGA DE COBROS EN LOTE
//
// POR QUÉ EXISTE. `RegistrarCobro` registra UN cobro y hace bien su trabajo: abre su
// transacción, busca el contrato, resuelve los catálogos, lee los cargos con FOR UPDATE,
// aplica y cierra. Son unos diez viajes a la base por cobro, y para el cobro que alguien
// digita a mano eso es exactamente lo correcto.
//
// Importando un archivo esos diez viajes se multiplican por cada fila. Medido: 53.880 pagos
// de un año tardaron 3 m 51 s, con medio millón de viajes de ida y vuelta. Valle de Paz mueve
// mucho más volumen que Coopeprofa —se pidió que aguante cien veces eso, unos cinco millones
// de filas—, y a ese ritmo serían más de treinta horas. No es una molestia: es la diferencia
// entre que la carga sea posible o no lo sea.
//
// Este camino hace el MISMO trabajo con unas once consultas POR LOTE en vez de por fila:
// resuelve contratos, catálogos, duplicados y cargos de un golpe, aplica en memoria con la
// misma función que el camino de a uno (`AplicarFIFO`, para que las dos puertas repartan la
// plata igual) y escribe con tres sentencias masivas.
//
// Lo que NO cambia, y por eso se puede confiar en él:
//   - la plata se reparte con `AplicarFIFO`, la misma función, no una copia;
//   - un cobro sin contrato entra igual, a «sin identificar», porque el dinero llegó;
//   - reimportar no duplica: se mira la llave de idempotencia y el par (contrato, consecutivo)
//     contra lo que ya está Y contra lo que viene en el mismo archivo;
//   - todo el lote va en una transacción: o entra entero o no entra nada.
// ─────────────────────────────────────────────────────────────────────────────────────────

// TamanoDeLote: cuántos cobros van en cada transacción. Más grande es más rápido, pero una
// transacción enorme bloquea cargos por más tiempo y hace crecer el deshacer de Postgres. Mil
// es el punto donde la ganancia se aplana en las mediciones.
const TamanoDeLote = 1000

// ResultadoLote resume lo que entró. Son los mismos conteos que el camino de a uno devuelve
// por cobro, sumados.
type ResultadoLote struct {
	Registrados    int
	Repetidos      int
	SinIdentificar int
	Aplicado       decimal.Decimal
	SaldoAFavor    decimal.Decimal
	Fallas         []string
}

// nuevoUUID genera el id en Go en vez de dejárselo a la base.
//
// No es capricho: para escribir las aplicaciones en masa hay que saber el id de cada cobro
// ANTES de insertarlo, y la alternativa —insertar y leer los ids de vuelta— obliga a confiar
// en que el orden del RETURNING calza con el de entrada. Generándolos acá el emparejamiento
// es explícito.
func nuevoUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("cxc: sin aleatoriedad para generar uuid: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // versión 4
	b[8] = (b[8] & 0x3f) | 0x80 // variante RFC 4122
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// RegistrarCobrosEnLote escribe muchos cobros partiendo la carga en transacciones de
// TamanoDeLote. Cada lote entra entero o no entra: si uno falla, los anteriores quedan
// escritos y el error dice cuál fue, porque obligar a repetir una carga de horas por una fila
// mala sería peor que dejar entrar lo bueno.
func (r *pgRepository) RegistrarCobrosEnLote(ctx context.Context, empresaID string,
	entradas []CobroInput, usuarioID string) (ResultadoLote, error) {
	out := ResultadoLote{Aplicado: decimal.Zero, SaldoAFavor: decimal.Zero, Fallas: []string{}}

	// Las llaves ya vistas EN ESTE ARCHIVO. Un archivo que trae la misma fila dos veces es
	// cosa corriente, y sin esto la segunda entraría como cobro nuevo: plata duplicada.
	vistas := map[string]bool{}

	for inicio := 0; inicio < len(entradas); inicio += TamanoDeLote {
		fin := inicio + TamanoDeLote
		if fin > len(entradas) {
			fin = len(entradas)
		}
		parcial, err := r.unLote(ctx, empresaID, entradas[inicio:fin], usuarioID, vistas)
		out.Registrados += parcial.Registrados
		out.Repetidos += parcial.Repetidos
		out.SinIdentificar += parcial.SinIdentificar
		out.Aplicado = out.Aplicado.Add(parcial.Aplicado)
		out.SaldoAFavor = out.SaldoAFavor.Add(parcial.SaldoAFavor)
		out.Fallas = append(out.Fallas, parcial.Fallas...)
		if err != nil {
			return out, fmt.Errorf("cxc: lote que empieza en la fila %d: %w", inicio+1, err)
		}
	}
	return out, nil
}

// filaCobro es un cobro ya resuelto, listo para escribirse.
type filaCobro struct {
	id           string
	contratoID   string
	consecutivo  string
	in           CobroInput
	formaID      string
	asocID       string
	estado       string
	saldoAFavor  decimal.Decimal
	aplicaciones []Aplicacion
}

func (r *pgRepository) unLote(ctx context.Context, empresaID string, entradas []CobroInput,
	usuarioID string, vistas map[string]bool) (ResultadoLote, error) {
	out := ResultadoLote{Aplicado: decimal.Zero, SaldoAFavor: decimal.Zero, Fallas: []string{}}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return out, fmt.Errorf("cxc: begin lote: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// ── 1. Catálogos enteros, de un golpe. Son decenas de filas, no millones.
	formas, err := catalogoPorNombre(ctx, tx, "cxc_forma_pago", empresaID)
	if err != nil {
		return out, err
	}
	asociaciones, err := catalogoPorNombre(ctx, tx, "cxc_asociacion", empresaID)
	if err != nil {
		return out, err
	}

	// ── 2. Las asociaciones que el archivo nombra y el catálogo no tiene se crean de una vez.
	// Igual que en el camino de a uno: es un nombre del negocio, no una regla. (La forma de
	// pago NO se crea: gobierna el factor de recuperación y tiene que pasar por revisión.)
	faltantes := []string{}
	yaPedida := map[string]bool{}
	for _, in := range entradas {
		n := strings.TrimSpace(in.Asociacion)
		if n == "" || yaPedida[strings.ToLower(n)] {
			continue
		}
		yaPedida[strings.ToLower(n)] = true
		if _, hay := asociaciones[strings.ToLower(n)]; !hay {
			faltantes = append(faltantes, n)
		}
	}
	if len(faltantes) > 0 {
		rows, err := tx.Query(ctx, `
			INSERT INTO cxc_asociacion (empresa_id, nombre)
			SELECT $1::uuid, n FROM unnest($2::text[]) AS n
			ON CONFLICT (empresa_id, nombre) DO UPDATE SET nombre = EXCLUDED.nombre
			RETURNING lower(nombre), id::text`, empresaID, faltantes)
		if err != nil {
			return out, fmt.Errorf("cxc: crear asociaciones del lote: %w", err)
		}
		for rows.Next() {
			var n, id string
			if err := rows.Scan(&n, &id); err != nil {
				rows.Close()
				return out, fmt.Errorf("cxc: leer asociaciones creadas: %w", err)
			}
			asociaciones[n] = id
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, fmt.Errorf("cxc: crear asociaciones del lote: %w", err)
		}
	}

	// ── 3. Los contratos del lote, por número, de un golpe.
	numeros := unicos(entradas, func(in CobroInput) string { return in.Contrato })
	contratos := map[string]string{}
	if len(numeros) > 0 {
		rows, err := tx.Query(ctx, `
			SELECT numero, id::text FROM contrato_cxc
			 WHERE empresa_id = $1::uuid AND numero = ANY($2::text[])`, empresaID, numeros)
		if err != nil {
			return out, fmt.Errorf("cxc: contratos del lote: %w", err)
		}
		for rows.Next() {
			var num, id string
			if err := rows.Scan(&num, &id); err != nil {
				rows.Close()
				return out, fmt.Errorf("cxc: leer contratos: %w", err)
			}
			contratos[num] = id
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, fmt.Errorf("cxc: contratos del lote: %w", err)
		}
	}

	// ── 4. Lo que YA estaba: llaves de idempotencia y pares (contrato, consecutivo).
	yaEstan, err := cobrosYaRegistrados(ctx, tx, empresaID, entradas, contratos)
	if err != nil {
		return out, err
	}

	// ── 5. Los cargos abiertos de todos los contratos del lote, de un golpe y con FOR UPDATE.
	ids := valoresDe(contratos)
	cargos := map[string][]CargoParaAplicar{}
	if len(ids) > 0 {
		rows, err := tx.Query(ctx, `
			SELECT contrato_id::text, id::text, periodo, to_char(vence_en,'YYYY-MM-DD'),
			       monto, monto_aplicado
			  FROM cargo_cxc
			 WHERE empresa_id = $1::uuid AND contrato_id = ANY($2::uuid[])
			   AND estado IN ('ABIERTO','PARCIAL') AND monto > monto_aplicado
			 ORDER BY contrato_id, vence_en, periodo
			 FOR UPDATE`, empresaID, ids)
		if err != nil {
			return out, fmt.Errorf("cxc: cargos del lote: %w", err)
		}
		for rows.Next() {
			var cid string
			var c CargoParaAplicar
			if err := rows.Scan(&cid, &c.ID, &c.Periodo, &c.VenceEn, &c.Monto, &c.Aplicado); err != nil {
				rows.Close()
				return out, fmt.Errorf("cxc: leer cargos: %w", err)
			}
			cargos[cid] = append(cargos[cid], c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, fmt.Errorf("cxc: cargos del lote: %w", err)
		}
	}

	// ── 6. El reparto, en memoria. Secuencial a propósito: dos cobros del mismo contrato en
	// el mismo archivo tienen que ver el saldo que dejó el anterior, igual que si hubieran
	// entrado de a uno.
	filas := make([]filaCobro, 0, len(entradas))
	for _, in := range entradas {
		if in.Monto.Sign() <= 0 {
			out.Fallas = append(out.Fallas,
				fmt.Sprintf("consecutivo %s: monto en cero o negativo", in.Consecutivo))
			continue
		}
		llave := llaveDelCobro(in)
		if vistas[llave] || yaEstan[llave] {
			out.Repetidos++
			continue
		}
		vistas[llave] = true

		f := filaCobro{
			id: nuevoUUID(), in: in, consecutivo: in.Consecutivo,
			estado: CobroSinIdentificar, saldoAFavor: in.Monto,
			formaID: formas[strings.ToLower(strings.TrimSpace(in.FormaPago))],
			asocID:  asociaciones[strings.ToLower(strings.TrimSpace(in.Asociacion))],
		}
		if cid, hay := contratos[in.Contrato]; hay && in.Contrato != "" {
			f.contratoID = cid
			f.estado = CobroAplicado
			res, err := AplicarFIFO(in.Monto, cargos[cid])
			if err != nil {
				out.Fallas = append(out.Fallas,
					fmt.Sprintf("consecutivo %s: %v", in.Consecutivo, err))
				continue
			}
			f.aplicaciones = res.Aplicaciones
			f.saldoAFavor = res.SaldoAFavor
			cargos[cid] = descontarEnMemoria(cargos[cid], res.Aplicaciones)
			out.Aplicado = out.Aplicado.Add(res.Aplicado)
		} else {
			out.SinIdentificar++
		}
		out.SaldoAFavor = out.SaldoAFavor.Add(f.saldoAFavor)
		out.Registrados++
		filas = append(filas, f)
	}

	// ── 7. Tres sentencias masivas y listo.
	if err := escribirCobros(ctx, tx, empresaID, usuarioID, filas); err != nil {
		return out, err
	}
	if err := escribirAplicaciones(ctx, tx, empresaID, filas); err != nil {
		return out, err
	}
	if err := tx.Commit(ctx); err != nil {
		return out, fmt.Errorf("cxc: commit del lote: %w", err)
	}
	return out, nil
}

// descontarEnMemoria deja los cargos como quedarían en la base tras aplicar, sin ir a la base.
func descontarEnMemoria(cargos []CargoParaAplicar, aps []Aplicacion) []CargoParaAplicar {
	if len(aps) == 0 {
		return cargos
	}
	porID := map[string]decimal.Decimal{}
	for _, a := range aps {
		porID[a.CargoID] = porID[a.CargoID].Add(a.Monto)
	}
	fuera := make([]CargoParaAplicar, 0, len(cargos))
	for _, c := range cargos {
		if m, hay := porID[c.ID]; hay {
			c.Aplicado = c.Aplicado.Add(m)
		}
		// Un cargo saldado ya no recibe nada: dejarlo en la lista haría que el siguiente cobro
		// lo recorra para nada.
		if c.Saldo().Sign() > 0 {
			fuera = append(fuera, c)
		}
	}
	return fuera
}

// llaveDelCobro: cómo se reconoce un cobro que ya entró. La llave del archivo si la trae; si
// no, el par (contrato, consecutivo), que es lo que identifica un recibo en el origen.
func llaveDelCobro(in CobroInput) string {
	if in.IdempotencyKey != "" {
		return "k:" + in.IdempotencyKey
	}
	return "c:" + in.Contrato + "|" + in.Consecutivo
}

func catalogoPorNombre(ctx context.Context, tx pgx.Tx, tabla, empresaID string) (map[string]string, error) {
	rows, err := tx.Query(ctx,
		fmt.Sprintf(`SELECT lower(nombre), id::text FROM %s WHERE empresa_id = $1::uuid`, tabla),
		empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: catálogo %s: %w", tabla, err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var n, id string
		if err := rows.Scan(&n, &id); err != nil {
			return nil, fmt.Errorf("cxc: leer catálogo %s: %w", tabla, err)
		}
		out[n] = id
	}
	return out, rows.Err()
}

// cobrosYaRegistrados mira de un golpe qué llaves del lote ya están en la base.
func cobrosYaRegistrados(ctx context.Context, tx pgx.Tx, empresaID string,
	entradas []CobroInput, contratos map[string]string) (map[string]bool, error) {
	out := map[string]bool{}

	llaves := unicos(entradas, func(in CobroInput) string { return in.IdempotencyKey })
	if len(llaves) > 0 {
		// EL CRUCE VA AL REVÉS Y A PROPÓSITO: se recorren las llaves del archivo y se busca
		// cada una por índice, en vez de recorrer la tabla filtrando por un arreglo.
		//
		// Con `= ANY($arreglo)` Postgres no sabe cuántas llaves trae el parámetro, así que
		// escanea la tabla entera: medido sobre 53.881 cobros reales, 533 ms por lote — y eso
		// CRECE con la tabla, de modo que una carga de millones se vuelve cuadrática. Así
		// escrito son 2,6 ms y no crece.
		//
		// Las dos condiciones del WHERE no son decorativas: el índice es PARCIAL
		// (`WHERE idempotency_key IS NOT NULL AND <> ''`) y sin repetir su condición Postgres
		// no puede usarlo. Quitarlas devuelve el escaneo completo sin avisar.
		rows, err := tx.Query(ctx, `
			SELECT k.idempotency_key
			  FROM unnest($2::text[]) AS x(llave)
			  JOIN cobro_cxc k ON k.empresa_id = $1::uuid AND k.idempotency_key = x.llave
			 WHERE k.idempotency_key IS NOT NULL AND k.idempotency_key <> ''`,
			empresaID, llaves)
		if err != nil {
			return nil, fmt.Errorf("cxc: llaves ya usadas: %w", err)
		}
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				rows.Close()
				return nil, fmt.Errorf("cxc: leer llaves: %w", err)
			}
			out["k:"+k] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("cxc: llaves ya usadas: %w", err)
		}
	}

	// El par (contrato, consecutivo): un archivo sin llave propia se reconoce por el recibo.
	ids, consecutivos := []string{}, []string{}
	for _, in := range entradas {
		// Solo las que NO traen llave propia. El archivo del origen siempre la trae, así que
		// en una importación esta consulta no corre: y es la cara, porque cruza con la
		// cartera. Medido: con 60.000 filas el ritmo caía de 8.700 a 2.200 por segundo.
		if in.Consecutivo == "" || in.IdempotencyKey != "" {
			continue
		}
		if cid, hay := contratos[in.Contrato]; hay {
			ids = append(ids, cid)
			consecutivos = append(consecutivos, in.Consecutivo)
		}
	}
	if len(ids) > 0 {
		// Igual que arriba: se recorren los pares del archivo buscando por índice. El índice
		// también es parcial, así que su condición se repite en el WHERE.
		rows, err := tx.Query(ctx, `
			SELECT c.numero, k.consecutivo
			  FROM unnest($2::uuid[], $3::text[]) AS x(contrato, consecutivo)
			  JOIN cobro_cxc k ON k.empresa_id = $1::uuid
			                  AND k.contrato_id = x.contrato
			                  AND k.consecutivo = x.consecutivo
			  JOIN contrato_cxc c ON c.id = k.contrato_id
			 WHERE k.contrato_id IS NOT NULL AND k.consecutivo <> ''`,
			empresaID, ids, consecutivos)
		if err != nil {
			return nil, fmt.Errorf("cxc: recibos ya registrados: %w", err)
		}
		for rows.Next() {
			var num, cons string
			if err := rows.Scan(&num, &cons); err != nil {
				rows.Close()
				return nil, fmt.Errorf("cxc: leer recibos: %w", err)
			}
			out["c:"+num+"|"+cons] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("cxc: recibos ya registrados: %w", err)
		}
	}
	return out, nil
}

func escribirCobros(ctx context.Context, tx pgx.Tx, empresaID, usuarioID string,
	filas []filaCobro) error {
	if len(filas) == 0 {
		return nil
	}
	n := len(filas)
	ids := make([]string, n)
	contratoIDs := make([]string, n)
	consecutivos := make([]string, n)
	fechas := make([]string, n)
	bancarias := make([]string, n)
	registros := make([]string, n)
	montos := make([]string, n)
	saldos := make([]string, n)
	formas := make([]string, n)
	asocs := make([]string, n)
	referencias := make([]string, n)
	conceptos := make([]string, n)
	origenes := make([]string, n)
	contratoOrigen := make([]string, n)
	estados := make([]string, n)
	llaves := make([]string, n)
	for i, f := range filas {
		ids[i] = f.id
		contratoIDs[i] = f.contratoID
		consecutivos[i] = f.consecutivo
		fechas[i] = f.in.FechaPago
		bancarias[i] = f.in.FechaBancaria
		registros[i] = f.in.FechaRegistro
		montos[i] = f.in.Monto.String()
		saldos[i] = f.saldoAFavor.String()
		formas[i] = f.formaID
		asocs[i] = f.asocID
		referencias[i] = f.in.Referencia
		conceptos[i] = f.in.Concepto
		origenes[i] = origenODefecto(f.in.Origen)
		contratoOrigen[i] = f.in.Contrato
		estados[i] = f.estado
		llaves[i] = f.in.IdempotencyKey
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO cobro_cxc (
			id, empresa_id, contrato_id, consecutivo, fecha_pago, fecha_bancaria,
			fecha_registro, monto, saldo_a_favor, forma_pago_id, asociacion_id, referencia,
			concepto_origen, origen, contrato_origen, estado, idempotency_key, creado_por)
		SELECT x.id::uuid, $1::uuid, NULLIF(x.contrato_id,'')::uuid, x.consecutivo,
		       x.fecha::date, NULLIF(x.bancaria,'')::date, NULLIF(x.registro,'')::date,
		       x.monto::numeric, x.saldo::numeric, NULLIF(x.forma,'')::uuid,
		       NULLIF(x.asoc,'')::uuid, x.referencia, x.concepto, x.origen,
		       x.contrato_origen, x.estado, NULLIF(x.llave,''), NULLIF($2,'')::uuid
		  FROM unnest($3::text[], $4::text[], $5::text[], $6::text[], $7::text[], $8::text[],
		              $9::text[], $10::text[], $11::text[], $12::text[], $13::text[],
		              $14::text[], $15::text[], $16::text[], $17::text[], $18::text[])
		    AS x(id, contrato_id, consecutivo, fecha, bancaria, registro, monto, saldo,
		         forma, asoc, referencia, concepto, origen, contrato_origen, estado, llave)`,
		empresaID, usuarioID, ids, contratoIDs, consecutivos, fechas, bancarias, registros,
		montos, saldos, formas, asocs, referencias, conceptos, origenes, contratoOrigen,
		estados, llaves)
	if err != nil {
		return fmt.Errorf("cxc: insertar cobros del lote: %w", err)
	}
	return nil
}

func escribirAplicaciones(ctx context.Context, tx pgx.Tx, empresaID string, filas []filaCobro) error {
	cobroIDs, cargoIDs, montos := []string{}, []string{}, []string{}
	parciales := []bool{}
	for _, f := range filas {
		for _, a := range f.aplicaciones {
			cobroIDs = append(cobroIDs, f.id)
			cargoIDs = append(cargoIDs, a.CargoID)
			montos = append(montos, a.Monto.String())
			parciales = append(parciales, a.Parcial)
		}
	}
	if len(cobroIDs) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO cobro_aplicacion (empresa_id, cobro_id, cargo_id, monto, parcial)
		SELECT $1::uuid, x.cobro::uuid, x.cargo::uuid, x.monto::numeric, x.parcial
		  FROM unnest($2::text[], $3::text[], $4::text[], $5::bool[])
		    AS x(cobro, cargo, monto, parcial)`,
		empresaID, cobroIDs, cargoIDs, montos, parciales); err != nil {
		return fmt.Errorf("cxc: insertar aplicaciones del lote: %w", err)
	}

	// El estado sale de los montos con la MISMA regla que el camino de a uno, para que ir y
	// volver llegue al mismo lugar. Se suma por cargo porque dos cobros del lote pueden haber
	// tocado el mismo.
	if _, err := tx.Exec(ctx, `
		UPDATE cargo_cxc c
		   SET monto_aplicado = c.monto_aplicado + s.suma,
		       estado = CASE
		           WHEN c.monto_aplicado + s.suma >= c.monto THEN 'SALDADO'
		           WHEN c.monto_aplicado + s.suma > 0 THEN 'PARCIAL'
		           ELSE 'ABIERTO' END,
		       actualizado_en = now()
		  FROM (SELECT cargo::uuid AS id, sum(monto::numeric) AS suma
		          FROM unnest($2::text[], $3::text[]) AS x(cargo, monto)
		         GROUP BY 1) s
		 WHERE c.empresa_id = $1::uuid AND c.id = s.id`,
		empresaID, cargoIDs, montos); err != nil {
		return fmt.Errorf("cxc: actualizar cargos del lote: %w", err)
	}
	return nil
}

// unicos saca los valores distintos y no vacíos de un campo.
func unicos(entradas []CobroInput, de func(CobroInput) string) []string {
	visto := map[string]bool{}
	out := []string{}
	for _, in := range entradas {
		v := de(in)
		if v == "" || visto[v] {
			continue
		}
		visto[v] = true
		out = append(out, v)
	}
	return out
}

func valoresDe(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
