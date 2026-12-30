package cxp

// Los datos de los recordatorios (migración 0144).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrRecordatorioYaEnviado indica que ese aviso ya salió hoy. No es una falla: es el candado
// funcionando. El proceso despierta cada 6 horas y esto es lo que impide que el mismo correo
// salga cuatro veces.
var ErrRecordatorioYaEnviado = errors.New("cxp: ese recordatorio ya salió hoy")

// RecordatorioEnviado es una línea del historial, para la pantalla.
type RecordatorioEnviado struct {
	ID        string `json:"id"`
	Clase     string `json:"clase"`
	Usuario   string `json:"usuario"`
	Email     string `json:"email,omitempty"`
	Dia       string `json:"dia"`
	Cuantas   int    `json:"cuantas"`
	Error     string `json:"error,omitempty"`
	EnviadoEn string `json:"enviado_en"`
}

// PendientesParaRecordar trae lo que sigue sin resolverse en una ventana de fechas, con el
// correo del titular y el del suplente adentro.
//
// Solo mira acuerdos ACTIVOS: uno suspendido o finalizado no debe generar correos a nadie —y si
// alguien lo suspendió fue justamente para que dejara de pedir atención—.
//
// El correo sale vacío cuando el usuario está INACTIVO, no solo cuando no tiene dirección: a
// alguien que ya no trabaja acá no se le escribe, pero su nombre sí viaja para que la pantalla
// pueda decir que esa responsabilidad se quedó sin quién la atienda.
func (r *pgRepository) PendientesParaRecordar(ctx context.Context, empresaID string, desde, hasta time.Time) ([]PendienteParaAvisar, error) {
	const q = `
		SELECT pe.id::text, re.id::text, re.nombre, re.contraparte, pe.vence_en,
		       pe.monto_esperado::text, pe.moneda, re.monto_tipo,
		       COALESCE(tit.usuario_id::text, ''), COALESCE(ut.nombre, ''),
		       CASE WHEN ut.activo THEN COALESCE(ut.email, '') ELSE '' END,
		       COALESCE(sup.usuario_id::text, ''), COALESCE(us.nombre, ''),
		       CASE WHEN us.activo THEN COALESCE(us.email, '') ELSE '' END
		FROM responsabilidad_periodo pe
		JOIN responsabilidad_cxp re ON re.id = pe.responsabilidad_id AND re.empresa_id = pe.empresa_id
		LEFT JOIN responsabilidad_responsable tit
		       ON tit.responsabilidad_id = re.id AND tit.papel = 'TITULAR'
		LEFT JOIN usuario ut ON ut.id = tit.usuario_id
		LEFT JOIN responsabilidad_responsable sup
		       ON sup.responsabilidad_id = re.id AND sup.papel = 'SUPLENTE'
		LEFT JOIN usuario us ON us.id = sup.usuario_id
		WHERE pe.empresa_id = $1::uuid
		  AND pe.estado = 'PENDIENTE'
		  AND re.estado = 'ACTIVA'
		  AND pe.vence_en BETWEEN $2::date AND $3::date
		ORDER BY pe.vence_en, re.nombre`
	rows, err := r.pool.Query(ctx, q, empresaID, desde.Format("2006-01-02"), hasta.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("cxp: pendientes para recordar: %w", err)
	}
	defer rows.Close()
	out := []PendienteParaAvisar{}
	for rows.Next() {
		var p PendienteParaAvisar
		if err := rows.Scan(&p.PeriodoID, &p.ResponsabilidadID, &p.Nombre, &p.Contraparte, &p.VenceEn,
			&p.MontoEsperado, &p.Moneda, &p.MontoTipo,
			&p.TitularID, &p.TitularNombre, &p.TitularEmail,
			&p.SuplenteID, &p.SuplenteNombre, &p.SuplenteEmail); err != nil {
			return nil, fmt.Errorf("cxp: scan pendiente para recordar: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReservarRecordatorio aparta el turno ANTES de mandar el correo.
//
// Devuelve ErrRecordatorioYaEnviado si ese aviso ya salió hoy, y ese error es el resultado
// NORMAL de la segunda corrida del día: el ON CONFLICT no inserta y RowsAffected queda en cero.
//
// Reservar antes y no después es deliberado. Si el servidor de correo falla a mitad del envío,
// la fila ya está escrita y ese día no se reintenta: se pierde un aviso. La alternativa —anotar
// después— repite un correo que quizá sí llegó, cuatro veces al día, y un sistema que hace eso
// se gana que lo filtren. Entre perder un aviso y quemar el canal, se elige perder el aviso, y
// el fallo queda escrito en `error` para que alguien lo vea.
func (r *pgRepository) ReservarRecordatorio(ctx context.Context, empresaID, clase, usuarioID string, dia time.Time, cuantas int) (string, error) {
	const q = `
		INSERT INTO recordatorio_responsabilidad (empresa_id, clase, usuario_id, dia, cuantas)
		VALUES ($1::uuid, $2, $3::uuid, $4::date, $5)
		ON CONFLICT (empresa_id, clase, usuario_id, dia) DO NOTHING
		RETURNING id::text`
	var id string
	err := r.pool.QueryRow(ctx, q, empresaID, clase, usuarioID, dia.Format("2006-01-02"), cuantas).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrRecordatorioYaEnviado
		}
		return "", fmt.Errorf("cxp: reservar recordatorio: %w", err)
	}
	return id, nil
}

// AnotarFalloRecordatorio deja escrito por qué no salió. La fila NO se borra: si se borrara, el
// próximo ciclo —seis horas después— lo reintentaría, y un servidor de correo mal configurado
// produciría cuatro intentos diarios indefinidamente sin que nadie se enterara.
func (r *pgRepository) AnotarFalloRecordatorio(ctx context.Context, id, motivo string) error {
	const q = `UPDATE recordatorio_responsabilidad SET error = $2 WHERE id = $1::uuid`
	if _, err := r.pool.Exec(ctx, q, id, motivo); err != nil {
		return fmt.Errorf("cxp: anotar fallo del recordatorio: %w", err)
	}
	return nil
}

// RecordatoriosEnviados es el historial que muestra la pantalla: lo último primero.
func (r *pgRepository) RecordatoriosEnviados(ctx context.Context, empresaID string, limite int) ([]RecordatorioEnviado, error) {
	if limite <= 0 || limite > 500 {
		limite = 100
	}
	const q = `
		SELECT rr.id::text, rr.clase, COALESCE(u.nombre, ''), COALESCE(u.email, ''),
		       to_char(rr.dia, 'YYYY-MM-DD'), rr.cuantas, rr.error,
		       to_char(rr.enviado_en AT TIME ZONE 'America/Costa_Rica', 'YYYY-MM-DD HH24:MI')
		FROM recordatorio_responsabilidad rr
		LEFT JOIN usuario u ON u.id = rr.usuario_id
		WHERE rr.empresa_id = $1::uuid
		ORDER BY rr.enviado_en DESC
		LIMIT $2`
	rows, err := r.pool.Query(ctx, q, empresaID, limite)
	if err != nil {
		return nil, fmt.Errorf("cxp: recordatorios enviados: %w", err)
	}
	defer rows.Close()
	out := []RecordatorioEnviado{}
	for rows.Next() {
		var e RecordatorioEnviado
		if err := rows.Scan(&e.ID, &e.Clase, &e.Usuario, &e.Email, &e.Dia, &e.Cuantas, &e.Error, &e.EnviadoEn); err != nil {
			return nil, fmt.Errorf("cxp: scan recordatorio enviado: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EmpresasConRecordatorios lista las empresas que tienen el aviso ENCENDIDO.
//
// Es la consulta que gobierna el proceso programado: si nadie lo encendió, el bucle no hace
// nada y no se manda un solo correo. El parámetro nace en 'false' en toda empresa (migración
// 0144) justamente para que encender esto sea una decisión de alguien y no un efecto de
// instalar una actualización.
func (r *pgRepository) EmpresasConRecordatorios(ctx context.Context) ([]string, error) {
	const q = `
		SELECT e.id::text
		FROM empresa e
		JOIN cxp_parametro p ON p.empresa_id = e.id AND p.clave = 'RECORDATORIOS_RESPONSABILIDADES'
		WHERE e.activo = true AND lower(p.valor) IN ('true', '1', 'si', 'sí')
		ORDER BY e.nombre`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("cxp: empresas con recordatorios: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("cxp: scan empresa con recordatorios: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
