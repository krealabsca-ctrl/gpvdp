package cxc

// EL CATÁLOGO DE INDICADORES Y SUS METAS (mig 0154).
//
// Lo que antes era una columna de tabla acá es un registro que alguien declara por pantalla.
// Toda la validación vive en este archivo y no en el handler, porque es la única puerta: un
// indicador que apunta a una magnitud inexistente no mediría nada y nadie se enteraría —se
// vería una columna llena de rayas— así que se rechaza al entrar.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// IndicadoresDe: el catálogo de la empresa, en el orden en que se dibuja.
//
// `soloActivos` separa las dos preguntas distintas que se le hacen a esta tabla: el reporte
// quiere los que miden, y la pantalla de configuración quiere TODOS —incluidos los apagados—
// porque si no, apagar uno sería de una sola dirección y no habría forma de encenderlo de
// vuelta. Ese defecto ya se cometió con los departamentos.
func (r *pgRepository) IndicadoresDe(ctx context.Context, empresaID string, soloActivos bool) (
	[]Indicador, error) {

	q := `
		SELECT id::text, clave, nombre, descripcion, magnitud, entre, direccion, orden,
		       activo, de_fabrica
		  FROM cxc_indicador_vendedor
		 WHERE empresa_id = $1::uuid`
	if soloActivos {
		q += ` AND activo = true`
	}
	q += ` ORDER BY orden, nombre`

	filas, err := r.pool.Query(ctx, q, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: indicadores del vendedor: %w", err)
	}
	defer filas.Close()

	out := []Indicador{}
	for filas.Next() {
		var i Indicador
		if err := filas.Scan(&i.ID, &i.Clave, &i.Nombre, &i.Descripcion, &i.Magnitud,
			&i.Entre, &i.Direccion, &i.Orden, &i.Activo, &i.DeFabrica); err != nil {
			return nil, fmt.Errorf("cxc: leer indicador: %w", err)
		}
		out = append(out, i)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("cxc: recorrer indicadores: %w", err)
	}
	return out, nil
}

// validarIndicador: las reglas que ningún indicador puede romper, estén donde estén.
func validarIndicador(i Indicador) error {
	if strings.TrimSpace(i.Nombre) == "" {
		return errors.New("el indicador necesita un nombre")
	}
	if _, ok := MagnitudPorClave(i.Magnitud); !ok {
		return fmt.Errorf("«%s» no es algo que el sistema sepa medir", i.Magnitud)
	}
	if i.Entre != "" {
		if _, ok := MagnitudPorClave(i.Entre); !ok {
			return fmt.Errorf("«%s» no es algo que el sistema sepa medir", i.Entre)
		}
		// Una magnitud dividida entre ella misma da 100 % siempre: no mide nada, y la pantalla
		// mostraría una columna de cienes que parecería un cumplimiento perfecto.
		if i.Entre == i.Magnitud {
			return errors.New("dividir algo entre sí mismo siempre da 100 %: escoja otra cosa abajo")
		}
	}
	if i.Direccion != MasEsMejor && i.Direccion != MenosEsMejor {
		return errors.New("hay que decir si más es mejor o menos es mejor")
	}
	return nil
}

// ClaveDesde arma una clave estable a partir del nombre que escribió el usuario.
//
// La clave es el nombre con el que el indicador viaja en el JSON y con el que lo busca una
// prueba; el nombre visible se puede cambiar cuando se quiera sin romper nada. Por eso se
// calcula UNA VEZ, al crear, y no se vuelve a tocar.
func ClaveDesde(nombre string, usadas []string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(nombre)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == 'á' || r == 'à' || r == 'ä' || r == 'â':
			b.WriteRune('a')
		case r == 'é' || r == 'è' || r == 'ë' || r == 'ê':
			b.WriteRune('e')
		case r == 'í' || r == 'ì' || r == 'ï' || r == 'î':
			b.WriteRune('i')
		case r == 'ó' || r == 'ò' || r == 'ö' || r == 'ô':
			b.WriteRune('o')
		case r == 'ú' || r == 'ù' || r == 'ü' || r == 'û':
			b.WriteRune('u')
		case r == 'ñ':
			b.WriteRune('n')
		default:
			b.WriteRune('_')
		}
	}
	base := strings.Trim(b.String(), "_")
	for strings.Contains(base, "__") {
		base = strings.ReplaceAll(base, "__", "_")
	}
	if base == "" {
		base = "indicador"
	}

	ocupada := func(c string) bool {
		for _, u := range usadas {
			if u == c {
				return true
			}
		}
		return false
	}
	if !ocupada(base) {
		return base
	}
	// Dos indicadores llamados igual son posibles y no es un error del usuario: se desempatan
	// con un número en vez de rechazarle el nombre que quiso poner.
	for n := 2; n < 1000; n++ {
		c := fmt.Sprintf("%s_%d", base, n)
		if !ocupada(c) {
			return c
		}
	}
	return base
}

// CrearIndicador declara una medición nueva. Devuelve su id.
func (r *pgRepository) CrearIndicador(ctx context.Context, empresaID string, i Indicador) (
	string, error) {

	if err := validarIndicador(i); err != nil {
		return "", err
	}

	yaHay, err := r.IndicadoresDe(ctx, empresaID, false)
	if err != nil {
		return "", err
	}
	usadas := make([]string, 0, len(yaHay))
	orden := 0
	for _, x := range yaHay {
		usadas = append(usadas, x.Clave)
		if x.Orden > orden {
			orden = x.Orden
		}
	}

	var id string
	err = r.pool.QueryRow(ctx, `
		INSERT INTO cxc_indicador_vendedor
		       (empresa_id, clave, nombre, descripcion, magnitud, entre, direccion, orden, activo)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, true)
		RETURNING id::text`,
		empresaID, ClaveDesde(i.Nombre, usadas), strings.TrimSpace(i.Nombre),
		strings.TrimSpace(i.Descripcion), i.Magnitud, i.Entre, i.Direccion, orden+1).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("cxc: crear indicador: %w", err)
	}
	return id, nil
}

// ActualizarIndicador cambia lo que un indicador mide, cómo se llama o si está encendido.
//
// LA CLAVE NO SE TOCA. Cambiarle el nombre a un indicador es cosmético; cambiarle la clave
// rompería cualquier cosa que lo haya guardado por ella.
func (r *pgRepository) ActualizarIndicador(ctx context.Context, empresaID, id string,
	i Indicador) error {

	if err := validarIndicador(i); err != nil {
		return err
	}
	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_indicador_vendedor
		   SET nombre = $3, descripcion = $4, magnitud = $5, entre = $6, direccion = $7,
		       activo = $8, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`,
		empresaID, id, strings.TrimSpace(i.Nombre), strings.TrimSpace(i.Descripcion),
		i.Magnitud, i.Entre, i.Direccion, i.Activo)
	if err != nil {
		return fmt.Errorf("cxc: actualizar indicador: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return errors.New("ese indicador no existe en esta empresa")
	}
	return nil
}

// BorrarIndicador lo elimina junto con sus metas (ON DELETE CASCADE).
//
// LOS DE FÁBRICA NO SE BORRAN, SE APAGAN. No es un capricho: sus metas son las que la empresa
// ya declaró, y un borrado se las llevaría por delante sin que nadie lo pida. Apagarlo logra
// lo mismo que se quería —dejar de verlo— y es reversible.
func (r *pgRepository) BorrarIndicador(ctx context.Context, empresaID, id string) error {
	var deFabrica bool
	err := r.pool.QueryRow(ctx,
		`SELECT de_fabrica FROM cxc_indicador_vendedor
		  WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, id).Scan(&deFabrica)
	if err != nil {
		return errors.New("ese indicador no existe en esta empresa")
	}
	if deFabrica {
		return errors.New("este indicador vino con el sistema: apáguelo en vez de borrarlo, así sus metas no se pierden")
	}
	if _, err := r.pool.Exec(ctx,
		`DELETE FROM cxc_indicador_vendedor WHERE id = $2::uuid AND empresa_id = $1::uuid`,
		empresaID, id); err != nil {
		return fmt.Errorf("cxc: borrar indicador: %w", err)
	}
	return nil
}

// MetasDeclaradasDe trae TODAS las metas de la empresa de una sola vez.
//
// De una sola vez y no por vendedor: el reporte mide hasta 88 personas contra cada indicador
// activo, y preguntar por cada par sería un ir y venir a la base por cada celda de la pantalla.
func (r *pgRepository) MetasDeclaradasDe(ctx context.Context, empresaID string) (
	MetasDeclaradas, error) {

	out := MetasDeclaradas{
		PorVendedor:  map[string]map[string]decimal.Decimal{},
		PorCategoria: map[string]map[string]decimal.Decimal{},
	}
	filas, err := r.pool.Query(ctx, `
		SELECT indicador_id::text,
		       COALESCE(categoria_id::text, ''),
		       COALESCE(vendedor_id::text, ''),
		       valor
		  FROM cxc_meta_vendedor
		 WHERE empresa_id = $1::uuid`, empresaID)
	if err != nil {
		return out, fmt.Errorf("cxc: metas declaradas: %w", err)
	}
	defer filas.Close()

	for filas.Next() {
		var ind, cat, vend string
		var valor decimal.Decimal
		if err := filas.Scan(&ind, &cat, &vend, &valor); err != nil {
			return out, fmt.Errorf("cxc: leer meta: %w", err)
		}
		if vend != "" {
			if out.PorVendedor[ind] == nil {
				out.PorVendedor[ind] = map[string]decimal.Decimal{}
			}
			out.PorVendedor[ind][vend] = valor
			continue
		}
		if cat != "" {
			if out.PorCategoria[ind] == nil {
				out.PorCategoria[ind] = map[string]decimal.Decimal{}
			}
			out.PorCategoria[ind][cat] = valor
		}
	}
	if err := filas.Err(); err != nil {
		return out, fmt.Errorf("cxc: recorrer metas: %w", err)
	}
	return out, nil
}

// GuardarMeta declara —o retira— lo que se le exige a un equipo o a una persona.
//
// UN NIL BORRA LA FILA, y eso es lo que apaga el juicio. Es la misma regla de siempre: sin
// meta el indicador es informativo. Guardar un cero NO es lo mismo: un cero dice «a este
// equipo no se le exige colocación», que es una decisión legítima y distinta de no haberla
// tomado.
func (r *pgRepository) GuardarMeta(ctx context.Context, empresaID, indicadorID,
	categoriaID, vendedorID string, valor *decimal.Decimal) error {

	categoriaID = strings.TrimSpace(categoriaID)
	vendedorID = strings.TrimSpace(vendedorID)
	if (categoriaID == "") == (vendedorID == "") {
		return errors.New("una meta se le pone a un equipo o a una persona, no a los dos ni a ninguno")
	}
	if valor != nil && valor.IsNegative() {
		return errors.New("una meta negativa no es una meta")
	}

	// UNA META IMPOSIBLE SE RECHAZA AL ENTRAR. Exigir «120 % de efectividad» deja a un equipo
	// reprobado para siempre sin que nadie entienda por qué: no se pueden cobrar más ventas de
	// las que se colocaron. El tope sale del catálogo de magnitudes, no de un número escrito
	// acá, para que valga también para las que se agreguen después.
	if valor != nil {
		var ind Indicador
		if err := r.pool.QueryRow(ctx, `
			SELECT magnitud, entre FROM cxc_indicador_vendedor
			 WHERE id = $2::uuid AND empresa_id = $1::uuid`,
			empresaID, indicadorID).Scan(&ind.Magnitud, &ind.Entre); err != nil {
			return errors.New("ese indicador no existe en esta empresa")
		}
		if !ind.EsRazon() {
			if m, ok := MagnitudPorClave(ind.Magnitud); ok && m.Tope > 0 &&
				valor.GreaterThan(decimal.NewFromInt(int64(m.Tope))) {
				return fmt.Errorf("«%s» no puede pasar de %d: no se puede exigir más de lo que la cifra alcanza",
					m.Nombre, m.Tope)
			}
		}
	}

	// El indicador tiene que ser de ESTA empresa. Sin esta comprobación, un id de otra
	// empresa dejaría una meta colgando de un indicador ajeno que nadie puede ver ni borrar.
	var existe bool
	if err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM cxc_indicador_vendedor
		                WHERE id = $2::uuid AND empresa_id = $1::uuid)`,
		empresaID, indicadorID).Scan(&existe); err != nil {
		return fmt.Errorf("cxc: validar el indicador: %w", err)
	}
	if !existe {
		return errors.New("ese indicador no existe en esta empresa")
	}

	// Y el destinatario también. Una meta sobre un equipo de otra empresa se escribiría sin
	// error y no la vería nadie.
	var destinoOK bool
	if categoriaID != "" {
		if err := r.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM cxc_categoria_vendedor
			                WHERE id = $2::uuid AND empresa_id = $1::uuid)`,
			empresaID, categoriaID).Scan(&destinoOK); err != nil {
			return fmt.Errorf("cxc: validar el equipo: %w", err)
		}
		if !destinoOK {
			return errors.New("ese equipo no existe en esta empresa")
		}
	} else {
		if err := r.pool.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM cxc_vendedor
			                WHERE id = $2::uuid AND empresa_id = $1::uuid)`,
			empresaID, vendedorID).Scan(&destinoOK); err != nil {
			return fmt.Errorf("cxc: validar el vendedor: %w", err)
		}
		if !destinoOK {
			return errors.New("ese vendedor no existe en esta empresa")
		}
	}

	var cat, vend any
	if categoriaID != "" {
		cat = categoriaID
	}
	if vendedorID != "" {
		vend = vendedorID
	}

	if valor == nil {
		_, err := r.pool.Exec(ctx, `
			DELETE FROM cxc_meta_vendedor
			 WHERE empresa_id = $1::uuid AND indicador_id = $2::uuid
			   AND categoria_id IS NOT DISTINCT FROM $3::uuid
			   AND vendedor_id  IS NOT DISTINCT FROM $4::uuid`,
			empresaID, indicadorID, cat, vend)
		if err != nil {
			return fmt.Errorf("cxc: retirar la meta: %w", err)
		}
		return nil
	}

	// Los dos índices únicos son parciales (uno por categoría, otro por vendedor), así que el
	// ON CONFLICT nombra el que corresponde: con el otro, Postgres no encontraría el índice y
	// la segunda escritura sobre la misma celda fallaría en vez de actualizar.
	q := `
		INSERT INTO cxc_meta_vendedor (empresa_id, indicador_id, categoria_id, vendedor_id, valor)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5)
		ON CONFLICT (indicador_id, categoria_id) WHERE categoria_id IS NOT NULL
		DO UPDATE SET valor = EXCLUDED.valor, actualizado_en = now()`
	if vendedorID != "" {
		q = `
		INSERT INTO cxc_meta_vendedor (empresa_id, indicador_id, categoria_id, vendedor_id, valor)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5)
		ON CONFLICT (indicador_id, vendedor_id) WHERE vendedor_id IS NOT NULL
		DO UPDATE SET valor = EXCLUDED.valor, actualizado_en = now()`
	}
	if _, err := r.pool.Exec(ctx, q, empresaID, indicadorID, cat, vend, *valor); err != nil {
		return fmt.Errorf("cxc: guardar la meta: %w", err)
	}
	return nil
}
