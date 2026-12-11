package cxp

// Consultas de la aprobación del corte (mig 0123). El porqué está en lote_aprobacion.go.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// EstadoDelLote devuelve el estado actual, o false si el lote no existe o es de otra empresa.
//
// Se consulta DESPUÉS de un UPDATE que no movió nada, para distinguir «no existe» de «estaba en
// otro estado». Sin esto, las dos cosas darían el mismo error y quien lo recibe no sabría si el
// corte se le perdió o si alguien ya lo aprobó.
func (r *pgRepository) EstadoDelLote(ctx context.Context, empresaID, loteID string) (string, bool, error) {
	var estado string
	err := r.pool.QueryRow(ctx,
		`SELECT estado FROM lote_pago WHERE empresa_id = $1::uuid AND id = $2::uuid`,
		empresaID, loteID).Scan(&estado)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("cxp: estado del corte: %w", err)
	}
	return estado, true, nil
}

// MandarAAprobar pasa ABIERTO → EN_APROBACION.
func (r *pgRepository) MandarAAprobar(ctx context.Context, empresaID, loteID, usuarioID string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE lote_pago
		   SET estado = 'EN_APROBACION',
		       enviado_aprobacion_por = $3::uuid, enviado_aprobacion_en = now()
		 WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado = 'ABIERTO'`,
		empresaID, loteID, usuarioID)
	if err != nil {
		return 0, fmt.Errorf("cxp: mandar el corte a aprobar: %w", err)
	}
	return tag.RowsAffected(), nil
}

// AprobarLote pasa EN_APROBACION → APROBADO.
//
// NO se borran `devuelto_por`/`devuelto_en`: que el corte haya sido devuelto antes de aprobarse
// es parte de lo que hay que poder reconstruir. Lo que el lote informa después de esto es «se
// devolvió el día X y se aprobó el día Y», que es la verdad.
func (r *pgRepository) AprobarLote(ctx context.Context, empresaID, loteID, usuarioID string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE lote_pago
		   SET estado = 'APROBADO', aprobado_por = $3::uuid, aprobado_en = now()
		 WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado = 'EN_APROBACION'`,
		empresaID, loteID, usuarioID)
	if err != nil {
		return 0, fmt.Errorf("cxp: aprobar el corte: %w", err)
	}
	return tag.RowsAffected(), nil
}

// DevolverLote pasa EN_APROBACION → ABIERTO dejando el motivo.
//
// Vuelve a ABIERTO y no a un estado propio: devolver es decir «arreglalo y mandámelo de nuevo»,
// así que el corte tiene que quedar exactamente donde tesorería puede trabajarlo. Un estado
// «DEVUELTO» aparte solo agregaría una casilla que hace lo mismo que ABIERTO.
func (r *pgRepository) DevolverLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE lote_pago
		   SET estado = 'ABIERTO', devuelto_por = $3::uuid, devuelto_en = now(),
		       devolucion_motivo = $4
		 WHERE empresa_id = $1::uuid AND id = $2::uuid AND estado = 'EN_APROBACION'`,
		empresaID, loteID, usuarioID, motivo)
	if err != nil {
		return 0, fmt.Errorf("cxp: devolver el corte: %w", err)
	}
	return tag.RowsAffected(), nil
}

// ExcluirDelLote saca UNA factura del corte y la devuelve a la bandeja.
//
// NO TOCA `estado`. Las facturas entran al lote ya estando en PROGRAMADO —`CrearLote` solo les
// pone `lote_id`— así que quitarles el lote las deja en PROGRAMADO, con su aprobación y su
// validación de área intactas, listas para el próximo corte. Eso es lo que evita el reproceso:
// excluir no es denegar.
//
// El número del corte se guarda ANTES de soltar el `lote_id`, en el mismo UPDATE: después de
// soltarlo ya no hay desde dónde leerlo, y una factura que volvió a la bandeja sin poder decir de
// qué corte salió no explica por qué no se pagó el viernes.
func (r *pgRepository) ExcluirDelLote(ctx context.Context, empresaID, loteID, documentoID, usuarioID, motivo string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE documento_cxp d
		   SET lote_id = NULL,
		       excluido_lote_por = $4::uuid, excluido_lote_en = now(),
		       excluido_lote_motivo = $5,
		       excluido_lote_numero = (SELECT l.numero FROM lote_pago l WHERE l.id = $2::uuid),
		       actualizado_en = now()
		 WHERE d.empresa_id = $1::uuid AND d.lote_id = $2::uuid AND d.id = $3::uuid`,
		empresaID, loteID, documentoID, usuarioID, motivo)
	if err != nil {
		return 0, fmt.Errorf("cxp: sacar la factura del corte: %w", err)
	}
	return tag.RowsAffected(), nil
}

// QuienesApruebanCortes devuelve a quién avisarle que hay un corte esperando (7-dic-2026).
//
// ── SALE DEL PERMISO, NO DE UNA LISTA DE CORREOS ─────────────────────────────────────────────
//
// Quien puede aprobar es quien tiene `cxp.aprobar_lote` en ESTA empresa, por su rol. Una lista de
// destinatarios aparte se desactualiza el día que alguien cambia de puesto, y entonces el aviso le
// sigue llegando a quien ya no decide — o deja de llegarle a quien sí.
//
// SOLO ACTIVOS y SOLO CON CORREO: a una cuenta dada de baja no se le avisa (ver el filtro de
// validadores del 30-nov), y una fila sin correo haría fallar el envío de las demás.
//
// ── EL ADMIN SÍ ENTRA, Y ESTO SE CORRIGIÓ EL 8-DIC ───────────────────────────────────────────
//
// Esta consulta nació dejando afuera al ADMIN con el argumento de que avisarle de cada corte a
// quien administra el sistema es ruido, y que «si tiene que aprobar, se le da el rol».
// LAS DOS MITADES DE ESE ARGUMENTO ESTABAN MAL:
//
//  1. ESE CAMINO NO EXISTE. `rbac.SetPermisosDeRol` rechaza el rol ADMIN con
//     `ErrRolBaseProtegido` —«ADMIN es superusuario; su matriz no se edita»—. No hay forma, ni por
//     pantalla ni por API, de darle `cxp.aprobar_lote` explícito. La salida que el comentario
//     ofrecía estaba cerrada con llave.
//  2. ACÁ EL ADMIN NO ES UN INFORMÁTICO. El modelo es UNA INSTALACIÓN POR CLIENTE: el admin es la
//     persona de finanzas del cliente. Dejarla afuera no le quita ruido, le quita el aviso.
//
// Y el defecto de fondo: quien PUEDE aprobar y a quien SE LE AVISA tienen que ser la misma lista.
// `rbac.Tiene` devuelve true para ADMIN por bypass, así que el admin podía aprobar un corte y no
// enterarse nunca de que lo había. Con cero usuarios con el rol, eso era TODO el flujo parado.
//
// Por eso la condición es un OR y no un join: «su rol trae el permiso» O «su rol es ADMIN». El
// EXISTS evita el DISTINCT —un join contra `rol_permiso` podía repetir la fila—, y `uer` ya es
// única por (empresa, usuario).
func (r *pgRepository) QuienesApruebanCortes(ctx context.Context, empresaID string) ([]UsuarioRef, error) {
	const q = `
		SELECT u.id::text, u.nombre, u.email
		  FROM usuario_empresa_rol uer
		  JOIN rol r ON r.id = uer.rol_id
		  JOIN usuario u ON u.id = uer.usuario_id
		 WHERE uer.empresa_id = $1::uuid
		   AND u.activo AND COALESCE(TRIM(u.email), '') <> ''
		   AND (
		         r.codigo = 'ADMIN'
		         OR EXISTS (
		              SELECT 1 FROM rol_permiso rp
		                JOIN permiso p ON p.id = rp.permiso_id AND p.codigo = 'cxp.aprobar_lote'
		               WHERE rp.rol_id = uer.rol_id AND rp.empresa_id = uer.empresa_id)
		       )
		 ORDER BY u.nombre`
	rows, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxp: quiénes aprueban cortes: %w", err)
	}
	defer rows.Close()
	out := make([]UsuarioRef, 0)
	for rows.Next() {
		var u UsuarioRef
		if err := rows.Scan(&u.ID, &u.Nombre, &u.Email); err != nil {
			return nil, fmt.Errorf("cxp: scan aprobador: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ExcluidasDelLote lista lo que la gerencia sacó de un corte.
//
// Se busca por `excluido_lote_numero` y no por `lote_id` —que ya es NULL— porque la pregunta es
// del CORTE: qué salió de él. Es lo que va en el cronograma aprobado para poder comparar después
// lo que se aprobó contra lo que se pagó.
func (r *pgRepository) ExcluidasDelLote(ctx context.Context, empresaID, loteID string) ([]FacturaExcluida, error) {
	const q = `
		SELECT d.id::text, COALESCE(d.consecutivo, ''), COALESCE(p.nombre, ''),
		       COALESCE(d.total_crc, 0)::text, COALESCE(d.excluido_lote_motivo, ''),
		       COALESCE(u.nombre, ''), COALESCE(to_char(d.excluido_lote_en, 'YYYY-MM-DD HH24:MI'), ''),
		       COALESCE(d.excluido_lote_numero, 0)
		  FROM documento_cxp d
		  JOIN lote_pago l ON l.id = $2::uuid AND l.empresa_id = $1::uuid
		  LEFT JOIN proveedor p ON p.id = d.proveedor_id
		  LEFT JOIN usuario u ON u.id = d.excluido_lote_por
		 WHERE d.empresa_id = $1::uuid
		   AND d.excluido_lote_numero = l.numero
		   AND d.excluido_lote_en IS NOT NULL
		 ORDER BY d.excluido_lote_en DESC`
	rows, err := r.pool.Query(ctx, q, empresaID, loteID)
	if err != nil {
		return nil, fmt.Errorf("cxp: excluidas del corte: %w", err)
	}
	defer rows.Close()

	out := make([]FacturaExcluida, 0, 8)
	for rows.Next() {
		var f FacturaExcluida
		if err := rows.Scan(&f.DocumentoID, &f.Consecutivo, &f.Proveedor, &f.MontoCRC,
			&f.Motivo, &f.ExcluidoPor, &f.ExcluidoEn, &f.LoteNumero); err != nil {
			return nil, fmt.Errorf("cxp: scan excluida: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
