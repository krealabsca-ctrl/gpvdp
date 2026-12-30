package cxp

// Los datos de la apertura automática (migración 0145).

import (
	"context"
	"fmt"
)

// AnotarAperturaDelMes deja constancia de que el SISTEMA abrió ese mes.
//
// Hace falta una tabla y no basta la auditoría: medido el 17-dic-2026, `auditoria_evento` guarda
// el ABRIR_MES_RESPONSABILIDADES con `entidad_id` VACÍO, porque esa columna es uuid y el período
// es «2026-12». La auditoría puede decir que alguien abrió un mes, pero no cuál.
func (r *pgRepository) AnotarAperturaDelMes(ctx context.Context, empresaID, periodo string, cuantas int) error {
	const q = `
		INSERT INTO apertura_automatica_mes (empresa_id, periodo, cuantas)
		VALUES ($1::uuid, $2, $3)
		ON CONFLICT (empresa_id, periodo) DO UPDATE SET cuantas = apertura_automatica_mes.cuantas + EXCLUDED.cuantas`
	if _, err := r.pool.Exec(ctx, q, empresaID, periodo, cuantas); err != nil {
		return fmt.Errorf("cxp: anotar la apertura del mes: %w", err)
	}
	return nil
}

// AperturasAutomaticas lista los meses que abrió el sistema, lo último primero.
func (r *pgRepository) AperturasAutomaticas(ctx context.Context, empresaID string, limite int) ([]AperturaDelMes, error) {
	if limite <= 0 || limite > 200 {
		limite = 24
	}
	const q = `
		SELECT periodo, cuantas,
		       to_char(abierto_en AT TIME ZONE 'America/Costa_Rica', 'YYYY-MM-DD HH24:MI')
		FROM apertura_automatica_mes
		WHERE empresa_id = $1::uuid
		ORDER BY periodo DESC
		LIMIT $2`
	rows, err := r.pool.Query(ctx, q, empresaID, limite)
	if err != nil {
		return nil, fmt.Errorf("cxp: aperturas automáticas: %w", err)
	}
	defer rows.Close()
	out := []AperturaDelMes{}
	for rows.Next() {
		var a AperturaDelMes
		if err := rows.Scan(&a.Periodo, &a.Cuantas, &a.AbiertoEn); err != nil {
			return nil, fmt.Errorf("cxp: scan apertura automática: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// EmpresasConApertura lista las empresas que tienen la apertura automática encendida.
func (r *pgRepository) EmpresasConApertura(ctx context.Context) ([]string, error) {
	const q = `
		SELECT e.id::text
		FROM empresa e
		JOIN cxp_parametro p ON p.empresa_id = e.id AND p.clave = 'APERTURA_AUTOMATICA_MES'
		WHERE e.activo = true AND lower(p.valor) IN ('true', '1', 'si', 'sí')
		ORDER BY e.nombre`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("cxp: empresas con apertura automática: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("cxp: scan empresa con apertura: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
