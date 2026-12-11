package bancos

// El catálogo de gerencias y la política de umbrales, contra la base.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// GerenciasDeLaEmpresa lista el catálogo con cuántos departamentos le suben a cada una.
//
// Se ordena por `orden` y no por nombre: el GG lee su papel en un orden propio —la Gerencia
// General primero, las de apoyo al final— y alfabetizarlo le cambia la lectura.
func (r *pgRepository) GerenciasDeLaEmpresa(ctx context.Context, empresaID string, soloActivas bool) ([]Gerencia, error) {
	q := `SELECT g.id::text, g.nombre, COALESCE(g.codigo, ''), g.orden, g.activo,
	             (SELECT count(*) FROM departamento d WHERE d.gerencia_id = g.id)
	      FROM gerencia g
	      WHERE g.empresa_id = $1::uuid`
	if soloActivas {
		q += ` AND g.activo`
	}
	q += ` ORDER BY g.orden, g.nombre`

	filas, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("bancos: listar gerencias: %w", err)
	}
	defer filas.Close()

	gerencias := []Gerencia{}
	for filas.Next() {
		var g Gerencia
		if err := filas.Scan(&g.ID, &g.Nombre, &g.Codigo, &g.Orden, &g.Activo, &g.Departamentos); err != nil {
			return nil, fmt.Errorf("bancos: leer gerencia: %w", err)
		}
		gerencias = append(gerencias, g)
	}
	return gerencias, filas.Err()
}

// CrearGerencia agrega una gerencia al final del orden actual.
func (r *pgRepository) CrearGerencia(ctx context.Context, empresaID, nombre, codigo string) (Gerencia, error) {
	const q = `INSERT INTO gerencia (empresa_id, nombre, codigo, orden)
	           VALUES ($1::uuid, $2, NULLIF($3, ''),
	                   COALESCE((SELECT MAX(orden) + 1 FROM gerencia WHERE empresa_id = $1::uuid), 0))
	           RETURNING id::text, nombre, COALESCE(codigo, ''), orden, activo`
	var g Gerencia
	err := r.pool.QueryRow(ctx, q, empresaID, nombre, codigo).
		Scan(&g.ID, &g.Nombre, &g.Codigo, &g.Orden, &g.Activo)
	if esViolacionUnica(err) {
		return Gerencia{}, ErrCatalogoDuplicado
	}
	if err != nil {
		return Gerencia{}, fmt.Errorf("bancos: crear gerencia: %w", err)
	}
	return g, nil
}

// ActualizarGerencia renombra, cambia el código o reordena.
func (r *pgRepository) ActualizarGerencia(ctx context.Context, empresaID, gerenciaID, nombre, codigo string, orden int) error {
	const q = `UPDATE gerencia SET nombre = $3, codigo = NULLIF($4, ''), orden = $5, actualizado_en = now()
	           WHERE empresa_id = $1::uuid AND id = $2::uuid`
	tag, err := r.pool.Exec(ctx, q, empresaID, gerenciaID, nombre, codigo, orden)
	if esViolacionUnica(err) {
		return ErrCatalogoDuplicado
	}
	if err != nil {
		return fmt.Errorf("bancos: actualizar gerencia: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrGerenciaNoEncontrada
	}
	return nil
}

// CambiarActivoGerencia da de baja o revive una gerencia.
//
// Dar de baja NO desatribuye los departamentos: el gasto histórico tiene que seguir subiendo a la
// gerencia que lo recibió. Deja de ofrecerse para elegir, nada más.
func (r *pgRepository) CambiarActivoGerencia(ctx context.Context, empresaID, gerenciaID string, activo bool) error {
	const q = `UPDATE gerencia SET activo = $3, actualizado_en = now()
	           WHERE empresa_id = $1::uuid AND id = $2::uuid`
	tag, err := r.pool.Exec(ctx, q, empresaID, gerenciaID, activo)
	if err != nil {
		return fmt.Errorf("bancos: cambiar activo de gerencia: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrGerenciaNoEncontrada
	}
	return nil
}

// EliminarGerencia la borra. Solo se llama cuando no le sube ningún departamento: el servicio lo
// comprueba antes, igual que con departamentos y sedes.
func (r *pgRepository) EliminarGerencia(ctx context.Context, empresaID, gerenciaID string) error {
	const q = `DELETE FROM gerencia WHERE empresa_id = $1::uuid AND id = $2::uuid`
	tag, err := r.pool.Exec(ctx, q, empresaID, gerenciaID)
	if err != nil {
		return fmt.Errorf("bancos: eliminar gerencia: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrGerenciaNoEncontrada
	}
	return nil
}

// DepartamentosDeGerencia cuenta cuántos departamentos le suben, para decidir si se puede borrar.
func (r *pgRepository) DepartamentosDeGerencia(ctx context.Context, empresaID, gerenciaID string) (int, error) {
	const q = `SELECT count(*) FROM departamento
	           WHERE empresa_id = $1::uuid AND gerencia_id = $2::uuid`
	var n int
	if err := r.pool.QueryRow(ctx, q, empresaID, gerenciaID).Scan(&n); err != nil {
		return 0, fmt.Errorf("bancos: contar departamentos de la gerencia: %w", err)
	}
	return n, nil
}

// AtribuirDepartamento pone (o quita, con gerenciaID vacío) la gerencia de un departamento.
//
// La gerencia se verifica contra la MISMA empresa en el propio UPDATE. Sin ese `EXISTS`, un id de
// otra empresa pasaría la clave foránea —que no sabe de empresas— y dejaría un departamento
// colgando de una gerencia ajena.
func (r *pgRepository) AtribuirDepartamento(ctx context.Context, empresaID, deptoID, gerenciaID string) error {
	if gerenciaID == "" {
		const q = `UPDATE departamento SET gerencia_id = NULL, actualizado_en = now()
		           WHERE empresa_id = $1::uuid AND id = $2::uuid`
		tag, err := r.pool.Exec(ctx, q, empresaID, deptoID)
		if err != nil {
			return fmt.Errorf("bancos: quitar la gerencia del departamento: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrDepartamentoNoEncontrado
		}
		return nil
	}

	const q = `UPDATE departamento SET gerencia_id = $3::uuid, actualizado_en = now()
	           WHERE empresa_id = $1::uuid AND id = $2::uuid
	             AND EXISTS (SELECT 1 FROM gerencia g WHERE g.id = $3::uuid AND g.empresa_id = $1::uuid)`
	tag, err := r.pool.Exec(ctx, q, empresaID, deptoID, gerenciaID)
	if err != nil {
		return fmt.Errorf("bancos: atribuir el departamento a la gerencia: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// No se distingue «el departamento no existe» de «la gerencia no es de esta empresa»: las
		// dos son el mismo error para quien llama, y separarlas filtraría qué ids existen afuera.
		return ErrGerenciaNoEncontrada
	}
	return nil
}

// PoliticaDePresupuesto devuelve los umbrales de la empresa, o los de fábrica si no los declaró.
func (r *pgRepository) PoliticaDePresupuesto(ctx context.Context, empresaID string) (PoliticaPresupuesto, error) {
	// `trim_scale` quita los ceros de la escala: la columna es numeric(5,2) y «85» vuelve como
	// «85.00», que en una frase se lee «se avisa al 85.00 % de consumo». Los decimales se
	// conservan cuando existen de verdad (87,5 sigue siendo 87.5).
	const q = `SELECT trim_scale(umbral_aviso)::text, trim_scale(umbral_critico)::text, nota
	           FROM politica_presupuesto WHERE empresa_id = $1::uuid`
	var p PoliticaPresupuesto
	err := r.pool.QueryRow(ctx, q, empresaID).Scan(&p.Aviso, &p.Critico, &p.Nota)
	if errors.Is(err, pgx.ErrNoRows) {
		return PoliticaPresupuesto{
			Aviso: UmbralAvisoPorDefecto, Critico: UmbralCriticoPorDefecto, PorDefecto: true,
		}, nil
	}
	if err != nil {
		return PoliticaPresupuesto{}, fmt.Errorf("bancos: leer la política de presupuesto: %w", err)
	}
	return p, nil
}

// GuardarPoliticaDePresupuesto la crea o la reemplaza. Una por empresa: cambiarla es reemplazarla.
func (r *pgRepository) GuardarPoliticaDePresupuesto(ctx context.Context, empresaID, aviso, critico, nota, usuarioID string) error {
	const q = `INSERT INTO politica_presupuesto (empresa_id, umbral_aviso, umbral_critico, nota, actualizado_por)
	           VALUES ($1::uuid, $2::numeric, $3::numeric, $4, NULLIF($5, '')::uuid)
	           ON CONFLICT (empresa_id) DO UPDATE
	             SET umbral_aviso = EXCLUDED.umbral_aviso,
	                 umbral_critico = EXCLUDED.umbral_critico,
	                 nota = EXCLUDED.nota,
	                 actualizado_por = EXCLUDED.actualizado_por,
	                 actualizado_en = now()`
	if _, err := r.pool.Exec(ctx, q, empresaID, aviso, critico, nota, usuarioID); err != nil {
		return fmt.Errorf("bancos: guardar la política de presupuesto: %w", err)
	}
	return nil
}

// GerenciaDeCadaDepartamento dice a qué gerencia sube cada departamento de la empresa.
//
// Devuelve TODOS los departamentos, también los que no tienen gerencia (con los dos valores
// vacíos): el control los necesita para poder mostrarlos aparte en vez de perderlos.
func (r *pgRepository) GerenciaDeCadaDepartamento(ctx context.Context, empresaID string) (map[string]GerenciaBreve, error) {
	const q = `SELECT d.id::text, COALESCE(g.id::text, ''), COALESCE(g.nombre, '')
	           FROM departamento d
	           LEFT JOIN gerencia g ON g.id = d.gerencia_id
	           WHERE d.empresa_id = $1::uuid`
	filas, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("bancos: gerencia de cada departamento: %w", err)
	}
	defer filas.Close()

	out := map[string]GerenciaBreve{}
	for filas.Next() {
		var deptoID string
		var g GerenciaBreve
		if err := filas.Scan(&deptoID, &g.ID, &g.Nombre); err != nil {
			return nil, fmt.Errorf("bancos: leer gerencia del departamento: %w", err)
		}
		out[deptoID] = g
	}
	return out, filas.Err()
}
