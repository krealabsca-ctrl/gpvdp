package cxc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// condicionesContratos arma el WHERE de la cartera. Igual que en la hoja de trabajo de
// Bancos, lo comparten la LISTA y su RESUMEN: si cada uno armara su filtro, el encabezado
// terminaría diciendo un número y la tabla mostrando otro.
//
// El alcance por sede llega en f.SedeIDs y NO es negociable desde el cliente: lo inyecta
// el servicio según el permiso.
func condicionesContratos(empresaID string, f FiltrosContratos) (string, []any) {
	conds := []string{"c.empresa_id = $1::uuid"}
	args := []any{empresaID}
	add := func(v any) int { args = append(args, v); return len(args) }

	if f.SedeIDs != nil {
		// Lista vacía = no ve nada. Un `IN ()` vacío es inválido en SQL, así que se
		// fuerza el falso explícito en vez de dejar pasar todo por descuido.
		if len(f.SedeIDs) == 0 {
			conds = append(conds, "false")
		} else {
			conds = append(conds, fmt.Sprintf("c.sede_id = ANY($%d::uuid[])", add(f.SedeIDs)))
		}
	}
	if f.SedeID != "" {
		conds = append(conds, fmt.Sprintf("c.sede_id = $%d::uuid", add(f.SedeID)))
	}
	if f.ModalidadID != "" {
		conds = append(conds, fmt.Sprintf("c.modalidad_id = $%d::uuid", add(f.ModalidadID)))
	}
	if f.FormaPagoID != "" {
		conds = append(conds, fmt.Sprintf("c.forma_pago_id = $%d::uuid", add(f.FormaPagoID)))
	}
	if f.AsociacionID != "" {
		conds = append(conds, fmt.Sprintf("c.asociacion_id = $%d::uuid", add(f.AsociacionID)))
	}
	if f.Estado != "" {
		conds = append(conds, fmt.Sprintf("c.estado = $%d", add(f.Estado)))
	}
	if f.SinGestor {
		conds = append(conds, "c.gestor_id IS NULL")
	} else if f.GestorID != "" {
		conds = append(conds, fmt.Sprintf("c.gestor_id = $%d::uuid", add(f.GestorID)))
	}
	if f.EnRevision {
		conds = append(conds, "c.revision_pendiente = true")
	}
	if f.TipoServicio != "" {
		conds = append(conds, fmt.Sprintf("c.tipo_servicio = $%d", add(f.TipoServicio)))
	}
	// HASTA CUÁNDO ESTÁ PAGADO. Año y mes van sueltos a propósito: «los que no pagan desde
	// 2024» se contesta con el año solo, y para repartir carteras eso es lo que se pide.
	if f.ProximoPagoAnio > 0 {
		conds = append(conds, fmt.Sprintf(
			"EXTRACT(year FROM c.fecha_proximo_pago) = $%d", add(f.ProximoPagoAnio)))
	}
	if f.ProximoPagoMes > 0 {
		conds = append(conds, fmt.Sprintf(
			"EXTRACT(month FROM c.fecha_proximo_pago) = $%d", add(f.ProximoPagoMes)))
	}
	if f.Q != "" {
		// Busca por número, cédula o nombre. El nombre va con ILIKE %…% porque la gente
		// busca «vargas mora», no el prefijo (el índice trigram sostiene eso).
		n := add("%" + f.Q + "%")
		conds = append(conds, fmt.Sprintf(
			"(c.numero ILIKE $%d OR c.documento ILIKE $%d OR c.cliente_nombre ILIKE $%d)", n, n, n))
	}
	return strings.Join(conds, " AND "), args
}

// saldoPorContrato es la subconsulta que DERIVA el estado de cobro de cada contrato a
// partir de sus cargos abiertos. No se guarda nada: el saldo de un contrato es siempre la
// suma de lo que le falta a sus cargos, y los días de mora los del más viejo sin pagar.
// exprHoyCR es el día de operación de Costa Rica, en SQL. Vive aquí porque lo usan el saldo,
// los días de mora y el filtro de tramo, y los tres TIENEN que medir contra el mismo día.
// (Se llama así y no `hoyCR` porque ese nombre ya es la función de Go que da la misma fecha.)
const exprHoyCR = "(now() AT TIME ZONE 'America/Costa_Rica')::date"

const saldoPorContrato = `
	LEFT JOIN (
		SELECT g.contrato_id,
		       count(*)::int                                   AS cargos,
		       sum(g.monto - g.monto_aplicado)                  AS saldo,
		       sum(CASE WHEN g.vence_en < $HOY THEN g.monto - g.monto_aplicado ELSE 0 END) AS vencido,
		       sum(CASE WHEN g.vence_en >= $HOY THEN g.monto - g.monto_aplicado ELSE 0 END) AS por_vencer,
		       min(g.vence_en)                                  AS mas_viejo
		FROM cargo_cxc g
		WHERE g.empresa_id = $1::uuid AND g.estado IN ('ABIERTO','PARCIAL')
		GROUP BY g.contrato_id
	) s ON s.contrato_id = c.id`

// condicionesDeSaldo son los dos filtros que miran el saldo DERIVADO, y por eso no caben en
// `condicionesContratos`: necesitan el JOIN de `saldoPorContrato`.
//
// Están en una función y no sueltos dentro del listado porque los usan el listado Y la
// asignación en lote. Sueltos, asignar «los vencidos sin gestor» habría tomado la cartera
// ENTERA sin avisar: el filtro que el supervisor ve en pantalla se habría ignorado en silencio.
func condicionesDeSaldo(where string, f FiltrosContratos, args []any) (string, []any) {
	if f.ConSaldo {
		where += " AND COALESCE(s.saldo,0) > 0"
	}
	// SOLO LO VENCIDO: la cartera de RECUPERACIÓN.
	//
	// «Todo lo que tiene fecha de próximo pago en noviembre ya no es parte de la cartera actual
	// de recuperación, pero lo anterior sí» (Director Financiero, 13-oct-2026). Un contrato cuya
	// próxima cuota todavía no venció no se gestiona: no se le llama, no entra en el reparto de
	// gestores, no cuenta en la mora.
	//
	// «Con saldo» no sirve para eso: incluye al que debe la cuota de noviembre que vence la
	// semana que viene. La diferencia es `vencido`, que ya se calcula contra el día de operación
	// de Costa Rica en la subconsulta de arriba.
	if f.SoloVencido {
		where += " AND COALESCE(s.vencido,0) > 0"
	}
	// Un colón de diferencia es redondeo, no desacuerdo: el mismo umbral que usa la pantalla
	// para decidir si pinta la línea del origen apagada o señalada.
	if f.NoCuadraConOrigen {
		where += " AND c.saldo_origen IS NOT NULL AND abs(COALESCE(s.saldo,0) - c.saldo_origen) >= 1"
	}
	// EL TRAMO DE MORA, con los rangos del catálogo de la empresa y no con números escritos
	// aquí: si mañana mueven «Crítico» de 91-180 a 61-150, el filtro se mueve con él.
	//
	// Exige cargos abiertos porque un contrato sin ellos no tiene tramo: en la pantalla sale
	// como «sin saldo», y sin esta línea los 4.661 que todavía no generan cuotas aparecerían
	// dentro de «Al día», que es exactamente lo contrario de lo que significan.
	if f.TramoCodigo != "" {
		args = append(args, f.TramoCodigo)
		n := len(args)
		dias := "CASE WHEN s.mas_viejo IS NULL THEN 0 ELSE (" + exprHoyCR + " - s.mas_viejo) END"
		where += fmt.Sprintf(` AND COALESCE(s.cargos,0) > 0 AND (%s) BETWEEN
			(SELECT t.dias_min FROM cxc_tramo t WHERE t.empresa_id = c.empresa_id AND t.codigo = $%d)
			AND (SELECT t.dias_max FROM cxc_tramo t WHERE t.empresa_id = c.empresa_id AND t.codigo = $%d)`,
			dias, n, n)
	}
	return where, args
}

func (r *pgRepository) ListarContratos(ctx context.Context, empresaID string, f FiltrosContratos) (ListaContratos, error) {
	where, args := condicionesContratos(empresaID, f)
	// El «hoy» es el día de operación de Costa Rica, no el UTC del servidor: a las 6 p. m.
	// de un 31 en Costa Rica ya es día 1 en UTC y la mora saltaría un día.
	hoy := "(now() AT TIME ZONE 'America/Costa_Rica')::date"
	join := strings.ReplaceAll(saldoPorContrato, "$HOY", hoy)

	// Los filtros que miran el saldo DERIVADO se aplican ANTES del resumen, no después.
	//
	// EL DEFECTO (22-dic-2026): el encabezado promete «en el filtro» y «% de la selección», pero
	// se calculaba sin «Solo con saldo», «Solo en mora» ni «No cuadran con el origen». Marcando
	// el filtro nuevo, arriba decía 14.404 contratos y ₡403,7 M mientras la lista traía 8.793:
	// dos números que se contradicen en la misma pantalla, con la etiqueta jurando que el de
	// arriba era el del filtro.
	where, args = condicionesDeSaldo(where, f, args)

	// ── Resumen del filtro (sobre TODO el conjunto filtrado, no la página)
	var res ResumenCartera
	var saldo, vencido, porVencer decimal.Decimal
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)::int,
		       count(*) FILTER (WHERE COALESCE(s.saldo,0) > 0)::int,
		       COALESCE(sum(s.saldo),0), COALESCE(sum(s.vencido),0), COALESCE(sum(s.por_vencer),0),
		       COALESCE(sum(s.cargos),0)::int,
		       count(*) FILTER (WHERE c.gestor_id IS NOT NULL)::int
		FROM contrato_cxc c`+join+` WHERE `+where, args...).
		Scan(&res.Contratos, &res.ConSaldo, &saldo, &vencido, &porVencer, &res.Cargos, &res.ConGestor)
	if err != nil {
		return ListaContratos{}, fmt.Errorf("cxc: resumen de cartera: %w", err)
	}
	res.Saldo, res.Vencido, res.PorVencer = saldo.String(), vencido.String(), porVencer.String()

	pageSize := f.PageSize
	if pageSize <= 0 || pageSize > 500 {
		pageSize = 50
	}
	page := f.Page
	if page <= 0 {
		page = 1
	}
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*)::int FROM contrato_cxc c`+join+` WHERE `+where, args...).Scan(&total); err != nil {
		return ListaContratos{}, fmt.Errorf("cxc: contar contratos: %w", err)
	}

	args = append(args, pageSize, (page-1)*pageSize)
	q := `
		SELECT c.id::text, c.numero, COALESCE(c.sede_id::text,''), COALESCE(sd.nombre,''),
		       c.cliente_nombre, c.documento, c.telefonos, c.correos,
		       c.servicio, c.tipo_servicio, COALESCE(m.nombre,''), COALESCE(fp.nombre,''), COALESCE(a.nombre,''),
		       c.dia_pago, c.cuota_vigente, c.fecha_inicial, c.fecha_primer_cobro, c.fecha_proximo_pago, c.tarjeta_vence, c.estado,
		       COALESCE(s.cargos,0), COALESCE(s.saldo,0),
		       CASE WHEN s.mas_viejo IS NULL THEN 0 ELSE (` + hoy + ` - s.mas_viejo) END,
		       c.revision_pendiente, c.revision_motivo,
		       c.score_origen, c.morosidad_origen, c.dias_vencidos_origen, c.saldo_origen,
		       c.gestor_origen, COALESCE(c.gestor_id::text,''), COALESCE(gst.nombre,''),
		       c.vendedor_origen
		FROM contrato_cxc c` + join + `
		LEFT JOIN cxc_sede sd ON sd.id = c.sede_id
		LEFT JOIN cxc_modalidad m ON m.id = c.modalidad_id
		LEFT JOIN cxc_forma_pago fp ON fp.id = c.forma_pago_id
		LEFT JOIN cxc_asociacion a ON a.id = c.asociacion_id
		LEFT JOIN cxc_gestor gst ON gst.id = c.gestor_id
		WHERE ` + where + `
		ORDER BY ` + ordenContratos(f.Orden) + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return ListaContratos{}, fmt.Errorf("cxc: listar contratos: %w", err)
	}
	defer rows.Close()

	items := make([]Contrato, 0, pageSize)
	for rows.Next() {
		c, err := scanContrato(rows)
		if err != nil {
			return ListaContratos{}, err
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return ListaContratos{}, err
	}
	return ListaContratos{Resumen: res, Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func ordenContratos(orden string) string {
	switch orden {
	case "saldo_desc":
		return "COALESCE(s.saldo,0) DESC, c.numero"
	case "mora_desc":
		return "s.mas_viejo ASC NULLS LAST, c.numero"
	case "numero":
		return "c.numero"
	case "cliente":
		return "c.cliente_nombre, c.numero"
	default:
		// Por omisión, lo que más pesa primero: es la pantalla de trabajo de cobros.
		return "COALESCE(s.saldo,0) DESC, c.numero"
	}
}

func scanContrato(rows pgx.Rows) (Contrato, error) {
	var (
		c                       Contrato
		diaPago                 *int16
		cuota                   decimal.Decimal
		fIni, fPri, fProx, fTar *time.Time
		saldo                   decimal.Decimal
		saldoOrigen             *decimal.Decimal
	)
	if err := rows.Scan(&c.ID, &c.Numero, &c.SedeID, &c.Sede,
		&c.Cliente, &c.Documento, &c.Telefonos, &c.Correos,
		&c.Servicio, &c.TipoServicio, &c.Modalidad, &c.FormaPago, &c.Asociacion,
		&diaPago, &cuota, &fIni, &fPri, &fProx, &fTar, &c.Estado,
		&c.Cargos, &saldo, &c.DiasMoraMax,
		&c.RevisionPendiente, &c.RevisionMotivo,
		&c.ScoreOrigen, &c.MorosidadOrigen, &c.DiasVencidosOrigen, &saldoOrigen,
		&c.GestorOrigen, &c.GestorID, &c.Gestor,
		&c.VendedorOrigen); err != nil {
		return Contrato{}, fmt.Errorf("cxc: scan contrato: %w", err)
	}
	if diaPago != nil {
		n := int(*diaPago)
		c.DiaPago = &n
	}
	c.Cuota = cuota.String()
	c.Saldo = saldo.String()
	c.FechaInicial, c.PrimerCobro, c.TarjetaVence = fechaOVacio(fIni), fechaOVacio(fPri), fechaOVacio(fTar)
	c.ProximoPago = fechaOVacio(fProx)
	if saldoOrigen != nil {
		s := saldoOrigen.String()
		c.SaldoOrigen = &s
	}
	return c, nil
}

func fechaOVacio(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

func (r *pgRepository) ContratoPorNumero(ctx context.Context, empresaID, numero string) (Contrato, error) {
	l, err := r.ListarContratos(ctx, empresaID, FiltrosContratos{Q: numero, PageSize: 5})
	if err != nil {
		return Contrato{}, err
	}
	for _, c := range l.Items {
		if strings.EqualFold(c.Numero, numero) {
			return c, nil
		}
	}
	return Contrato{}, ErrContratoNoEncontrado
}

func (r *pgRepository) CargosDeContrato(ctx context.Context, empresaID, contratoID string, soloAbiertos bool) ([]Cargo, error) {
	cond := ""
	if soloAbiertos {
		cond = " AND g.estado IN ('ABIERTO','PARCIAL')"
	}
	// El tramo se resuelve en la misma consulta con un LATERAL contra el catálogo: así la
	// antigüedad y su etiqueta salen del mismo lugar que las de la cola.
	q := `
		SELECT g.id::text, g.periodo, g.vence_en, g.monto, g.monto_aplicado, g.estado, g.origen,
		       ((now() AT TIME ZONE 'America/Costa_Rica')::date - g.vence_en) AS dias,
		       COALESCE(t.codigo,''), COALESCE(t.etiqueta,'')
		FROM cargo_cxc g
		LEFT JOIN LATERAL (
			SELECT codigo, etiqueta FROM cxc_tramo
			WHERE empresa_id = g.empresa_id
			  AND ((now() AT TIME ZONE 'America/Costa_Rica')::date - g.vence_en) BETWEEN dias_min AND dias_max
			LIMIT 1
		) t ON true
		WHERE g.empresa_id = $1::uuid AND g.contrato_id = $2::uuid` + cond + `
		ORDER BY g.vence_en`
	rows, err := r.pool.Query(ctx, q, empresaID, contratoID)
	if err != nil {
		return nil, fmt.Errorf("cxc: cargos del contrato: %w", err)
	}
	defer rows.Close()
	out := []Cargo{}
	for rows.Next() {
		var (
			g            Cargo
			vence        time.Time
			monto, aplic decimal.Decimal
		)
		if err := rows.Scan(&g.ID, &g.Periodo, &vence, &monto, &aplic, &g.Estado, &g.Origen,
			&g.DiasMora, &g.Tramo, &g.Etiqueta); err != nil {
			return nil, fmt.Errorf("cxc: scan cargo: %w", err)
		}
		g.VenceEn = vence.Format("2006-01-02")
		g.Monto, g.Aplicado = monto.String(), aplic.String()
		g.Saldo = monto.Sub(aplic).String()
		out = append(out, g)
	}
	return out, rows.Err()
}

// sqlMotivoNoGenerable dice por qué un contrato no puede generar cargos, o ” si puede.
//
// Es UNA sola expresión y vive acá porque el orden importa: un contrato en revisión suele tener
// además la cuota en cero, y el motivo que hay que reportar es el primero —el que explica de dónde
// viene el problema (el dato del origen)—, no el síntoma.
//
// Las razones se escriben como se van a leer en pantalla: quien mire la vista previa tiene que
// entender qué hacer, y «cuota en cero» ya le dice dónde mirar.
const sqlMotivoNoGenerable = `
	CASE
	  WHEN c.revision_pendiente THEN 'en revisión: el dato del origen quedó incompleto'
	  ELSE (` + sqlMotivoDatoIncompleto + `)
	END`

// sqlMotivoDatoIncompleto es la parte OBJETIVA: qué le falta al contrato, mirando solo los datos.
//
// Va aparte de sqlMotivoNoGenerable porque tiene un segundo uso incompatible con la marca: cuando
// se corrige un contrato hay que volver a DERIVAR `revision_pendiente`, y si esa derivación mirara
// la marca actual sería circular —un contrato apartado quedaría apartado para siempre, por más que
// se le arregle la cuota—. Así hay una sola definición de «el dato está incompleto», y el generador
// le suma aparte el respeto por la marca que puso el importador.
//
// Requiere que la consulta tenga `m` (cxc_modalidad) en LEFT JOIN.
const sqlMotivoDatoIncompleto = `
	CASE
	  WHEN c.cuota_vigente <= 0 THEN 'la cuota está en cero'
	  WHEN c.modalidad_id IS NULL OR m.id IS NULL THEN 'sin modalidad de pago en el catálogo'
	  WHEN c.fecha_primer_cobro IS NULL THEN 'sin fecha de primer cobro'
	  ELSE ''
	END`

func (r *pgRepository) ContratosParaGenerar(ctx context.Context, empresaID string, sedeIDs []string) ([]ContratoGenerable, error) {
	// Solo el estado se filtra: un contrato inactivo no es una exclusión que haya que explicar, es
	// que no está vigente. Todo lo demás VIENE con su motivo para que el plan pueda confesarlo.
	conds := []string{
		"c.empresa_id = $1::uuid",
		"c.estado = 'ACTIVO'",
	}
	args := []any{empresaID}
	if sedeIDs != nil {
		if len(sedeIDs) == 0 {
			return []ContratoGenerable{}, nil
		}
		args = append(args, sedeIDs)
		conds = append(conds, fmt.Sprintf("c.sede_id = ANY($%d::uuid[])", len(args)))
	}
	// El JOIN a modalidad es LEFT: si fuera interno, un contrato con una modalidad que el catálogo
	// no tiene (el archivo de Coopeprofa trae «Semanal») desaparecería sin dejar rastro.
	q := `
		SELECT c.id::text, c.numero, c.fecha_primer_cobro, COALESCE(c.dia_pago,0), c.cuota_vigente,
		       c.fecha_proximo_pago,
		       COALESCE(m.meses_ciclo,0), COALESCE(m.quincenal,false), COALESCE(aso.plazo_credito_dias,0),
		       ` + sqlMotivoNoGenerable + `
		FROM contrato_cxc c
		LEFT JOIN cxc_modalidad m ON m.id = c.modalidad_id
		-- LEFT: un contrato sin asociación cobra de contado y su plazo es 0, no desaparece.
		LEFT JOIN cxc_asociacion aso ON aso.id = c.asociacion_id
		WHERE ` + strings.Join(conds, " AND ") + `
		ORDER BY c.numero`
	rows, err := r.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("cxc: contratos para generar: %w", err)
	}
	defer rows.Close()
	out := []ContratoGenerable{}
	for rows.Next() {
		var (
			g       ContratoGenerable
			primer  *time.Time // nullable: ahora vienen también los contratos sin fecha, con su motivo
			proximo *time.Time // nullable: el archivo puede no traerla
			dia     int16
			ciclo   int16
			cuota   decimal.Decimal
			quincen bool
			plazo   int32
		)
		if err := rows.Scan(&g.ID, &g.Numero, &primer, &dia, &cuota, &proximo, &ciclo, &quincen, &plazo, &g.Motivo); err != nil {
			return nil, fmt.Errorf("cxc: scan generable: %w", err)
		}
		g.PlazoCreditoDias = int(plazo)
		if primer != nil {
			g.PrimerCobro = primer.Format("2006-01-02")
		}
		if proximo != nil {
			g.ProximoPago = proximo.Format("2006-01-02")
		}
		g.DiaPago, g.Cuota, g.MesesCiclo, g.Quincenal = int(dia), cuota, int(ciclo), quincen
		out = append(out, g)
	}
	return out, rows.Err()
}

// InsertarCargos escribe los cargos en lote y devuelve cuántos entraron DE VERDAD.
// El ON CONFLICT DO NOTHING sobre (contrato_id, periodo) es lo que hace idempotente al
// generador: correrlo dos veces no duplica y el segundo pase reporta 0 nuevos.
func (r *pgRepository) InsertarCargos(ctx context.Context, empresaID string, cargos []CargoAInsertar) (int, error) {
	if len(cargos) == 0 {
		return 0, nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("cxc: begin cargos: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const lote = 1000
	insertados := 0
	for i := 0; i < len(cargos); i += lote {
		fin := i + lote
		if fin > len(cargos) {
			fin = len(cargos)
		}
		var sb strings.Builder
		sb.WriteString(`INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, origen) VALUES `)
		args := make([]any, 0, (fin-i)*5+1)
		args = append(args, empresaID)
		for j, c := range cargos[i:fin] {
			if j > 0 {
				sb.WriteString(", ")
			}
			b := len(args)
			args = append(args, c.ContratoID, c.Periodo, c.VenceEn, c.Monto.String(), c.Origen)
			fmt.Fprintf(&sb, "($1::uuid, $%d::uuid, $%d, $%d::date, $%d::numeric, $%d)",
				b+1, b+2, b+3, b+4, b+5)
		}
		sb.WriteString(" ON CONFLICT (contrato_id, periodo) DO NOTHING")
		tag, err := tx.Exec(ctx, sb.String(), args...)
		if err != nil {
			return 0, fmt.Errorf("cxc: insertar cargos: %w", err)
		}
		insertados += int(tag.RowsAffected())
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("cxc: commit cargos: %w", err)
	}
	return insertados, nil
}

var _ = errors.Is
