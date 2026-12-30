package cxc

// LAS CATEGORÍAS DE VENDEDOR Y SUS METAS (mig 0150, 24-dic-2026).
//
// «La meta cambia por equipo de vendedores: premium, senior, junior, broker, corporativo»
// (Jefatura). Acá vive el catálogo de esos equipos y las tres metas de cada uno.
//
// LA REGLA QUE ORDENA TODO, heredada de las metas del gestor (mig 0135):
//
//	META VACÍA  = informativo. Se muestra, no se juzga.
//	META PUESTA = evalúa. Se pinta contra su meta.
//
// Por eso cada meta es un *decimal.Decimal y no un decimal.Decimal con cero: cero es una meta
// legítima («no le exijo colocación a los brokers»), y confundirlo con «sin definir» haría que
// todo el mundo apareciera cumpliendo el 100 % de nada.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// CategoriaVendedor: un equipo de vendedores con lo que se le exige.
type CategoriaVendedor struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Orden  int    `json:"orden"`

	// Metas: cuántos indicadores juzgan a este equipo (mig 0154). Antes eran tres columnas
	// fijas acá; ahora las metas viven en cxc_meta_vendedor y la empresa decide cuáles y
	// cuántas. Lo que no cambió: cero metas = el equipo es una etiqueta, no se le exige nada.
	Metas int `json:"metas"`

	// LA REGLA DE PAGO (mig 0151), que es otra cosa que las metas de arriba: aquellas dicen
	// qué se le EXIGE al vendedor, estas dicen qué se le PAGA. Mezclarlas haría que subir una
	// meta le cambiara el sueldo a alguien.
	//
	// Nula = use el valor de la empresa. Cero = a este equipo no se le reconoce nada. Son
	// cosas distintas, por eso van como puntero y no como número con cero por defecto.
	ParticipacionPct  *decimal.Decimal `json:"participacion_pct"`
	CuotasReconocidas *int             `json:"cuotas_reconocidas"`

	Activa bool `json:"activa"`
	// Vendedores: cuántos tiene asignados. Una categoría con metas y sin nadie adentro no mide
	// nada, y eso no se ve si no se dice.
	Vendedores int `json:"vendedores"`
}

// TieneMeta dice si esta categoría juzga algo. Sin ninguna, es solo una etiqueta.
func (c CategoriaVendedor) TieneMeta() bool { return c.Metas > 0 }

// ListarCategoriasVendedor devuelve las categorías de la empresa, en el orden que la Jefatura
// les dio —no alfabético: «Broker» entre «Premium» y «Senior» no diría nada de la escala—.
func (r *pgRepository) ListarCategoriasVendedor(ctx context.Context, empresaID string) ([]CategoriaVendedor, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT cat.id::text, cat.nombre, cat.orden,
		       -- Cuántos indicadores juzgan a este equipo. Solo cuentan los ENCENDIDOS: una
		       -- meta sobre un indicador apagado está guardada pero no mide a nadie, y
		       -- contarla haría que la pantalla dijera «mide contra 3» sobre un equipo al que
		       -- no se le está exigiendo nada.
		       (SELECT count(*) FROM cxc_meta_vendedor m
		          JOIN cxc_indicador_vendedor i ON i.id = m.indicador_id AND i.activo
		         WHERE m.categoria_id = cat.id)::int,
		       -- La regla de pago (mig 0151). Faltaban acá: la pantalla las recibía vacías,
		       -- escribía «undefined» en la casilla y lo mandaba de vuelta al guardar.
		       cat.participacion_pct, cat.cuotas_reconocidas,
		       cat.activa,
		       (SELECT count(*) FROM cxc_vendedor v
		         WHERE v.categoria_id = cat.id AND v.activo)::int
		FROM cxc_categoria_vendedor cat
		WHERE cat.empresa_id = $1::uuid
		ORDER BY cat.orden, cat.nombre`, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: listar categorías de vendedor: %w", err)
	}
	defer rows.Close()

	var out []CategoriaVendedor
	for rows.Next() {
		var c CategoriaVendedor
		if err := rows.Scan(&c.ID, &c.Nombre, &c.Orden, &c.Metas,
			&c.ParticipacionPct, &c.CuotasReconocidas,
			&c.Activa, &c.Vendedores); err != nil {
			return nil, fmt.Errorf("cxc: scan categoría: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CrearCategoriaVendedor agrega un equipo que la Jefatura no había nombrado. Nace SIN METAS,
// igual que las cinco sembradas: una categoría recién creada no juzga a nadie hasta que se
// decida qué se le exige.
func (r *pgRepository) CrearCategoriaVendedor(ctx context.Context, empresaID, nombre string, orden int) (string, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return "", errors.New("la categoría necesita un nombre")
	}
	var id string
	err := r.pool.QueryRow(ctx, `
		INSERT INTO cxc_categoria_vendedor (empresa_id, nombre, orden)
		VALUES ($1::uuid, $2, $3)
		ON CONFLICT (empresa_id, nombre) DO NOTHING
		RETURNING id::text`, empresaID, nombre, orden).Scan(&id)
	if err != nil {
		// Sin filas devueltas: el ON CONFLICT la frenó porque ya existe con ese nombre.
		return "", fmt.Errorf("cxc: crear categoría: ya existe una categoría llamada %q", nombre)
	}
	return id, nil
}

// AsignarCategoria le pone categoría a un vendedor, o se la quita con catID vacío.
//
// QUITARLA ES UNA OPERACIÓN VÁLIDA Y NECESARIA. En el catálogo hay 88 nombres y uno es
// «COOPEPROFA COOPERATIVA AUTOGESTIONARIA DE PROTECCION FAMILIAR» con 514 contratos: no es una
// persona, son las ventas que el origen dejó sin vendedor. Sin categoría, se ve y se suma pero
// no se le exige nada.
func (r *pgRepository) AsignarCategoria(ctx context.Context, empresaID, vendedorID, catID string) error {
	var cat any
	if strings.TrimSpace(catID) != "" {
		// Que la categoría sea de ESTA empresa lo garantiza el subselect, no la confianza en
		// quien llama: un id de otra empresa deja el campo en NULL en vez de cruzar datos.
		var existe bool
		if err := r.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM cxc_categoria_vendedor
			                WHERE id = $2::uuid AND empresa_id = $1::uuid)`,
			empresaID, catID).Scan(&existe); err != nil {
			return fmt.Errorf("cxc: validar categoría: %w", err)
		}
		if !existe {
			return errors.New("esa categoría no existe en esta empresa")
		}
		cat = catID
	}

	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_vendedor SET categoria_id = $3::uuid, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, vendedorID, cat)
	if err != nil {
		return fmt.Errorf("cxc: asignar categoría: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errors.New("ese vendedor no existe en esta empresa")
	}
	return nil
}

// GuardarReglaCategoria pone el porcentaje de participación y las cuotas de un equipo.
//
// NIL NO ES CERO. Un nil dice «use el valor de la empresa»; un cero dice «a este equipo no se
// le reconoce nada», que es una decisión legítima que alguien puede querer tomar. Confundirlos
// haría imposible apagar una excepción sin apagar también la regla.
func (r *pgRepository) GuardarReglaCategoria(ctx context.Context, empresaID, catID string,
	pct *decimal.Decimal, cuotas *int) error {

	if pct != nil && (pct.IsNegative() || pct.GreaterThan(decimal.NewFromInt(100))) {
		return errors.New("el porcentaje de participación va entre 0 y 100")
	}
	if cuotas != nil && (*cuotas < 0 || *cuotas > 120) {
		return errors.New("las cuotas reconocidas van entre 0 y 120")
	}
	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_categoria_vendedor
		   SET participacion_pct = $3, cuotas_reconocidas = $4, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, catID, pct, cuotas)
	if err != nil {
		return fmt.Errorf("cxc: guardar regla de categoría: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errors.New("esa categoría no existe en esta empresa")
	}
	return nil
}

// GuardarExcepcionVendedor: el trato distinto de una persona concreta.
//
// Existe para no tener que inventar una categoría de una sola persona cada vez que alguien
// tiene un acuerdo propio. Un nil la devuelve a lo que diga su categoría.
func (r *pgRepository) GuardarExcepcionVendedor(ctx context.Context, empresaID, vendedorID string,
	pct *decimal.Decimal) error {

	if pct != nil && (pct.IsNegative() || pct.GreaterThan(decimal.NewFromInt(100))) {
		return errors.New("el porcentaje de participación va entre 0 y 100")
	}
	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_vendedor SET participacion_pct = $3, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, vendedorID, pct)
	if err != nil {
		return fmt.Errorf("cxc: guardar excepción del vendedor: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errors.New("ese vendedor no existe en esta empresa")
	}
	return nil
}
