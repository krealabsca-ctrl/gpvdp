package cxp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Acceso al calendario de días hábiles (migración 0143).
//
// `feriado` es la única tabla del módulo que a propósito NO filtra solo por empresa: los feriados
// del país llevan `empresa_id` nulo y los ven las tres empresas de la instalación. No es una
// fuga: el 25 de diciembre no es información de nadie, y el modelo es UNA INSTALACIÓN POR CLIENTE
// (ver CLAUDE.md), así que adentro de la caja el calendario nacional es compartido por
// definición. Lo que sí queda acotado es lo propio: un feriado con empresa solo lo ve esa.

// ErrFeriadoRepetido sale cuando ya hay un feriado en esa fecha y ese ámbito.
var ErrFeriadoRepetido = errors.New("cxp: ya hay un feriado en esa fecha")

// ErrFeriadoSinNombre sale cuando llega un feriado sin nombre.
var ErrFeriadoSinNombre = errors.New("cxp: el feriado necesita un nombre")

// ErrFeriadoNoEncontrado sale cuando se quiere quitar un feriado que no está.
var ErrFeriadoNoEncontrado = errors.New("cxp: ese feriado no existe")

// ErrFeriadoFechaInvalida sale cuando la fecha no se entiende.
var ErrFeriadoFechaInvalida = errors.New("cxp: la fecha del feriado no se entiende")

// FeriadoInput es lo que llega a crear un feriado.
type FeriadoInput struct {
	Fecha  string
	Nombre string
	// SoloEstaEmpresa lo hace propio de la empresa en vez de nacional.
	SoloEstaEmpresa bool
	Bancario        bool
}

// ListarFeriados trae los feriados del país y los propios de la empresa, ordenados por fecha.
func (r *pgRepository) ListarFeriados(ctx context.Context, empresaID string, desde, hasta string) ([]Feriado, error) {
	args := []any{empresaID}
	conds := []string{"(f.empresa_id IS NULL OR f.empresa_id = $1::uuid)"}
	if desde != "" {
		args = append(args, desde)
		conds = append(conds, fmt.Sprintf("f.fecha >= $%d::date", len(args)))
	}
	if hasta != "" {
		args = append(args, hasta)
		conds = append(conds, fmt.Sprintf("f.fecha <= $%d::date", len(args)))
	}
	rows, err := r.pool.Query(ctx, `
		SELECT f.id::text, COALESCE(f.empresa_id::text,''), to_char(f.fecha,'YYYY-MM-DD'),
		       f.nombre, f.bancario
		  FROM feriado f
		 WHERE `+strings.Join(conds, " AND ")+`
		 ORDER BY f.fecha`, args...)
	if err != nil {
		return nil, fmt.Errorf("cxp: listar feriados: %w", err)
	}
	defer rows.Close()

	out := []Feriado{}
	for rows.Next() {
		var f Feriado
		if err := rows.Scan(&f.ID, &f.EmpresaID, &f.Fecha, &f.Nombre, &f.Bancario); err != nil {
			return nil, fmt.Errorf("cxp: leer feriado: %w", err)
		}
		f.DelPais = f.EmpresaID == ""
		if t, err := time.Parse("2006-01-02", f.Fecha); err == nil {
			f.DiaSemana = NombreDelDia(t)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// AniosConFeriados dice de qué años hay feriados cargados.
//
// Es la pregunta que hace honesto al cálculo: sin esto, un año sin cargar se vería igual que un
// año sin feriados, y el sistema correría fechas de 2028 como si no existiera la Semana Santa.
func (r *pgRepository) AniosConFeriados(ctx context.Context, empresaID string) ([]int, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT extract(year FROM f.fecha)::int AS anio
		  FROM feriado f
		 WHERE f.empresa_id IS NULL OR f.empresa_id = $1::uuid
		 ORDER BY anio`, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxp: años con feriados: %w", err)
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var a int
		if err := rows.Scan(&a); err != nil {
			return nil, fmt.Errorf("cxp: leer año con feriados: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// CrearFeriado agrega un día al calendario.
func (r *pgRepository) CrearFeriado(ctx context.Context, empresaID string, in FeriadoInput, usuarioID string) (string, error) {
	if strings.TrimSpace(in.Nombre) == "" {
		return "", ErrFeriadoSinNombre
	}
	duenio := any(nil)
	if in.SoloEstaEmpresa {
		duenio = empresaID
	}
	var id string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO feriado (empresa_id, fecha, nombre, bancario, creado_por)
		VALUES ($1::uuid, $2::date, $3, $4, NULLIF($5,'')::uuid)
		RETURNING id::text`,
		duenio, in.Fecha, strings.TrimSpace(in.Nombre), in.Bancario, usuarioID).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", ErrFeriadoRepetido
		}
		if errors.As(err, &pgErr) && pgErr.Code == "23514" {
			return "", ErrFeriadoSinNombre
		}
		return "", fmt.Errorf("cxp: crear feriado: %w", err)
	}
	return id, nil
}

// EliminarFeriado quita un día del calendario.
//
// Borrado FÍSICO, y está bien: `feriado` no es una tabla financiera —no respalda ningún asiento
// ni ningún pago—, es un catálogo de fechas. Lo que sí queda congelado es su efecto: los meses ya
// abiertos guardan su `vence_en` calculado, así que quitar un feriado no recorre hacia atrás
// ninguna fecha que alguien ya vio.
func (r *pgRepository) EliminarFeriado(ctx context.Context, empresaID, id string) error {
	ct, err := r.pool.Exec(ctx, `
		DELETE FROM feriado
		 WHERE id = $1::uuid AND (empresa_id IS NULL OR empresa_id = $2::uuid)`, id, empresaID)
	if err != nil {
		if esIDInvalido(err) {
			return ErrFeriadoNoEncontrado
		}
		return fmt.Errorf("cxp: eliminar feriado: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrFeriadoNoEncontrado
	}
	return nil
}
