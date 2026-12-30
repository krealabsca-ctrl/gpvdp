package cxc

// Quién cobra cada contrato (mig 0132).
//
// POR QUÉ ES UN CATÁLOGO Y NO EL USUARIO. Medido el 11-12-2026: Coopeprofa tiene UN usuario en el
// ERP y 12.231 contratos; la tabla que reparte por sede (`cxc_usuario_sede`) está vacía. Si la
// cartera se asignara directo a un usuario, no habría a quién asignarle nada. El gestor es un
// nombre que el archivo trae y el supervisor corrige; `usuario_id` es el puente opcional que hace
// funcionar «mi cartera» el día que esa persona tenga cuenta.

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Gestor es una persona que cobra cartera, con cuánta tiene encima.
type Gestor struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Activo bool   `json:"activo"`
	// UsuarioID vacío = no entra al sistema; recibe cartera igual, pero no puede verla él mismo.
	UsuarioID     string `json:"usuario_id"`
	UsuarioNombre string `json:"usuario_nombre"`
	// Contratos y Saldo: su cartera de hoy, derivada. No se guarda.
	Contratos int    `json:"contratos"`
	Saldo     string `json:"saldo"`
	// Vencido y PctVencido: la parte de SU cartera que ya se pasó de la fecha. El porcentaje es
	// lo que deja comparar a dos gestores con carteras de distinto tamaño —la Jefatura fue
	// explícita en que una persona puede llevar 100 contratos y otra 10.000—, así que el monto
	// solo no sirve para medir a nadie.
	Vencido    string `json:"vencido"`
	PctVencido string `json:"pct_vencido"`
	// MoraMasVieja: días del cargo vencido más antiguo que sigue sin pagarse. Es el que delata
	// la cartera abandonada: un vencido chico pero de 400 días es peor que uno grande de 20.
	MoraMasVieja int `json:"mora_mas_vieja"`
	// Recuperado y Cobros: lo que entró en el período por contratos SUYOS.
	//
	// SE ATRIBUYE AL GESTOR DE HOY, no al que tenía el contrato el día del pago: el sistema no
	// guarda esa historia y no se puede reconstruir hacia atrás. En la práctica pesa poco —las
	// reasignaciones son excepcionales y solo las hace el supervisor—, pero quien reasigne una
	// cartera grande a mitad de mes tiene que saber que el recuperado del mes se mueve con ella.
	Recuperado string `json:"recuperado"`
	// PctRecuperado: el Recuperado comparable entre carteras de 100 y de 10.000 contratos.
	// Mide sobre lo que estaba vencido antes de cobrar, no sobre el vencido que quedó.
	PctRecuperado string `json:"pct_recuperado"`
	Cobros        int    `json:"cobros"`
	// --- Actividad: lo que se TRABAJÓ de su cartera, no solo lo que entró de plata ---
	//
	// OJO CON QUÉ MIDEN: se miden por la CARTERA (contratos cuyo gestor es este), no por quién
	// registró la gestión. Dos razones: `gestion_cxc` guarda `usuario_id`, así que medir por
	// persona dejaría fuera a todo gestor sin usuario del ERP —hoy, todos—; y la pregunta del
	// supervisor es «¿esta cartera se está trabajando?», que es justamente lo que esto contesta.
	// Si alguien gestiona contratos de la cartera de otro, cuenta para el dueño de la cartera.
	Gestionados int `json:"gestionados"`
	// PctCobertura: qué parte de su cartera se tocó en el período. Como el % de vencido, es lo
	// que permite comparar a quien lleva 100 contratos con quien lleva 10.000.
	PctCobertura string `json:"pct_cobertura"`
	// Promesas del período y cuántas se cumplieron. PromesasJuzgables son las que YA se pueden
	// juzgar (su fecha más la tolerancia ya pasó, o ya se cumplieron): una promesa para dentro
	// de diez días no es un incumplimiento todavía, y meterla en el denominador haría que el
	// porcentaje bajara solo por prometer. Ese error ya se cometió en este proyecto —dividir el
	// gasto de nueve meses entre el presupuesto de tres— y no se repite.
	Promesas          int    `json:"promesas"`
	PromesasJuzgables int    `json:"promesas_juzgables"`
	PromesasCumplidas int    `json:"promesas_cumplidas"`
	PctPromesas       string `json:"pct_promesas"`

	// Contactos efectivos: de los INTENTOS del período, cuántos llegaron a la persona. Qué cuenta
	// como contacto lo dice el catálogo de resultados (`es_contacto`), no esta consulta.
	Gestiones    int    `json:"gestiones"`
	Contactos    int    `json:"contactos"`
	PctContactos string `json:"pct_contactos"`

	// Promesas obtenidas: de sus CONTACTOS, cuántos terminaron en compromiso. El denominador son
	// los contactos y no los intentos: a quien no contestan no se le puede pedir nada.
	ContactosConPromesa  int    `json:"contactos_con_promesa"`
	PctPromesasObtenidas string `json:"pct_promesas_obtenidas"`

	// Cartera abandonada HOY: contratos con vencido que nadie tocó en DIAS_SIN_GESTIONAR días.
	// No depende del período de la pantalla: es una foto del estado de la cartera.
	Exigibles       int    `json:"exigibles"`
	SinGestionar    int    `json:"sin_gestionar"`
	PctSinGestionar string `json:"pct_sin_gestionar"`

	// Datos corregidos: de los datos que marcó como malos, cuántos CAMBIARON después. No verifica
	// que el dato nuevo sirva, y la pantalla lo rotula así.
	DatosMarcados      int    `json:"datos_marcados"`
	DatosCambiados     int    `json:"datos_cambiados"`
	PctDatosCorregidos string `json:"pct_datos_corregidos"`
}

// ErrGestorNoEncontrado: el gestor no existe en ESTA empresa.
var ErrGestorNoEncontrado = errors.New("cxc: el gestor no existe")

// ListarGestores devuelve el catálogo con la cartera que tiene cada uno encima, y de último
// una fila especial con los contratos SIN asignar: son la lista de trabajo del supervisor y
// tienen que verse al lado de los demás, no escondidos detrás de un filtro.
func (r *pgRepository) ListarGestores(ctx context.Context, empresaID, desde, hasta string, tolPromesa, diasSinGestionar int) ([]Gestor, int, error) {
	// La cartera se mide con la MISMA definición que la pantalla de Cartera (`saldoPorContrato`):
	// cargos ABIERTO/PARCIAL, saldo = monto − aplicado, vencido = los de fecha pasada. Si acá se
	// midiera distinto, los dos totales no cuadrarían y ninguna de las dos sería creíble.
	//
	// Y el cumplimiento de una promesa NO se vuelve a definir acá: se reusan al pie de la letra
	// `sqlPromesaCumplida` y `sqlPromesaPasada`, las mismas expresiones que usan la Cola de cobro
	// y los arreglos. Calzan porque esta consulta nombra sus alias igual —`prb` la promesa, `c`
	// el contrato—, a propósito. Una segunda definición de «cumplida» sería una segunda verdad.
	hoy := "(now() AT TIME ZONE 'America/Costa_Rica')::date"
	rep := func(s string) string {
		s = strings.ReplaceAll(s, "$HOY", hoy)
		return strings.ReplaceAll(s, "$TOL", fmt.Sprint(tolPromesa))
	}
	q := fmt.Sprintf(`
		WITH hoy AS (SELECT %[1]s AS d),
		cartera AS (
		    SELECT contrato_id,
		           sum(monto - monto_aplicado) AS saldo,
		           sum(CASE WHEN vence_en < (SELECT d FROM hoy) THEN monto - monto_aplicado ELSE 0 END) AS vencido,
		           min(CASE WHEN vence_en < (SELECT d FROM hoy) THEN vence_en END) AS mas_viejo
		      FROM cargo_cxc
		     WHERE empresa_id = $1::uuid AND estado IN ('ABIERTO','PARCIAL')
		     GROUP BY contrato_id
		),
		recuperado AS (
		    SELECT contrato_id, sum(monto) AS cobrado, count(*)::int AS cobros
		      FROM cobro_cxc
		     WHERE empresa_id = $1::uuid AND estado <> 'REVERSADO' AND contrato_id IS NOT NULL
		       AND fecha_pago >= $2::date AND fecha_pago <= $3::date
		     GROUP BY contrato_id
		),
		trabajados AS (
		    SELECT DISTINCT contrato_id
		      FROM gestion_cxc
		     WHERE empresa_id = $1::uuid
		       AND gestionada_en >= $2::date AND gestionada_en < ($3::date + 1)
		),
		promesas AS (
		    SELECT c.gestor_id,
		           count(*)::int AS hechas,
		           count(*) FILTER (WHERE %[2]s OR %[3]s)::int AS juzgables,
		           count(*) FILTER (WHERE %[3]s)::int AS cumplidas
		      FROM promesa_pago_cxc prb
		      JOIN contrato_cxc c ON c.id = prb.contrato_id
		     WHERE prb.empresa_id = $1::uuid
		       AND prb.fecha_promesa >= $2::date AND prb.fecha_promesa <= $3::date
		       AND c.gestor_id IS NOT NULL
		     GROUP BY c.gestor_id
		),
		-- Contactos efectivos y promesas obtenidas. Se cuentan INTENTOS (gestiones), no contratos:
		-- la pregunta de 6.5 es «de lo que marcó, cuánto llegó a la persona», y un contrato llamado
		-- cinco veces son cinco intentos. Qué cuenta como contacto NO se decide acá: lo dice el
		-- catálogo de resultados (la columna es_contacto), que es donde Cobranza ya lo tenía declarado.
		intentos AS (
		    SELECT c.gestor_id,
		           count(*)::int AS gestiones,
		           count(*) FILTER (WHERE r.es_contacto)::int AS contactos,
		           count(*) FILTER (WHERE r.es_contacto AND EXISTS (
		               SELECT 1 FROM promesa_pago_cxc p WHERE p.gestion_id = gst.id))::int AS con_promesa
		      FROM gestion_cxc gst
		      JOIN contrato_cxc c ON c.id = gst.contrato_id
		      LEFT JOIN cxc_resultado_gestion r ON r.id = gst.resultado_id
		     WHERE gst.empresa_id = $1::uuid
		       AND gst.gestionada_en >= $2::date AND gst.gestionada_en < ($3::date + 1)
		       AND c.gestor_id IS NOT NULL
		     GROUP BY c.gestor_id
		),
		-- Cartera abandonada: contratos CON VENCIDO que nadie tocó en los últimos $4 días.
		--
		-- El denominador son los exigibles, no toda la cartera: un contrato al día no necesita
		-- gestión y meterlo abajo diluiría el abandono justo donde más cartera hay. Y la ventana
		-- es la del parámetro DIAS_SIN_GESTIONAR, la MISMA que usa la Cola de cobro para priorizar,
		-- porque dos definiciones de «abandonado» serían dos verdades.
		--
		-- Ojo: esto mira HOY y hacia atrás, no el período de la pantalla. Es una foto del estado
		-- actual de la cartera, no un recuento de lo que se hizo en el mes.
		-- «Datos corregidos» (decisión de la Jefatura del 14-dic: que se mida solo).
		--
		-- Denominador: las gestiones del período cuyo resultado está marcado como dato malo —o sea
		-- donde el gestor topó con un número equivocado o sin datos—. Numerador: aquellas en las que
		-- el teléfono o el correo del contrato CAMBIÓ después.
		--
		-- OJO CON LO QUE ESTO NO ES: no verifica que el dato nuevo sirva. Si alguien teclea un
		-- número igual de malo, cuenta igual. La pantalla lo rotula así a propósito.
		--
		-- El «después» no tiene tope: si el dato se arregló tres meses más tarde, se arregló. Esto
		-- mide el resultado, no la velocidad.
		corregidos AS (
		    SELECT c.gestor_id,
		           count(*)::int AS marcados,
		           count(*) FILTER (WHERE EXISTS (
		               SELECT 1 FROM cxc_cambio_contacto cc
		                WHERE cc.contrato_id = gst.contrato_id
		                  AND cc.cambiado_en > gst.gestionada_en))::int AS arreglados
		      FROM gestion_cxc gst
		      JOIN contrato_cxc c ON c.id = gst.contrato_id
		      JOIN cxc_resultado_gestion r ON r.id = gst.resultado_id
		     WHERE gst.empresa_id = $1::uuid AND r.dato_malo
		       AND gst.gestionada_en >= $2::date AND gst.gestionada_en < ($3::date + 1)
		       AND c.gestor_id IS NOT NULL
		     GROUP BY c.gestor_id
		),
		abandonados AS (
		    SELECT c.gestor_id,
		           count(*)::int AS exigibles,
		           count(*) FILTER (WHERE NOT EXISTS (
		               SELECT 1 FROM gestion_cxc g2
		                WHERE g2.contrato_id = c.id
		                  AND g2.gestionada_en > (SELECT d FROM hoy) - $4::int))::int AS sin_tocar
		      FROM contrato_cxc c
		      JOIN cartera k2 ON k2.contrato_id = c.id
		     WHERE c.empresa_id = $1::uuid AND c.gestor_id IS NOT NULL AND k2.vencido > 0
		     GROUP BY c.gestor_id
		)
		SELECT g.id::text, g.nombre, g.activo, COALESCE(g.usuario_id::text,''), COALESCE(u.nombre,''),
		       count(c.id)::int,
		       COALESCE(sum(s.saldo),0)::text,
		       COALESCE(sum(s.vencido),0)::text,
		       COALESCE(round(100.0 * sum(s.vencido) / NULLIF(sum(s.saldo),0), 1), 0)::text,
		       COALESCE((SELECT d FROM hoy) - min(s.mas_viejo), 0)::int,
		       COALESCE(sum(k.cobrado),0)::text,
		       -- PctRecuperado: «qué parte del vencido de su cartera entró en el período» (6.5 del
		       -- diagnóstico). El denominador es «vencido HOY + lo cobrado», o sea lo que estaba
		       -- vencido ANTES de cobrar: el vencido de hoy ya viene descontado de esos pagos, y
		       -- dividir entre él pasaría de cien por ciento a quien cobró bien. No hay fotos del saldo
		       -- al inicio del período —cure y roll rate esperan por lo mismo—, así que se
		       -- reconstruye; cuando existan, el denominador pasa a ser la foto.
		       COALESCE(round(100.0 * sum(k.cobrado) /
		                NULLIF(sum(s.vencido) + sum(k.cobrado), 0), 1), 0)::text,
		       COALESCE(sum(k.cobros),0)::int,
		       count(t.contrato_id)::int,
		       COALESCE(round(100.0 * count(t.contrato_id) / NULLIF(count(c.id),0), 1), 0)::text,
		       COALESCE(max(p.hechas),0)::int,
		       COALESCE(max(p.juzgables),0)::int,
		       COALESCE(max(p.cumplidas),0)::int,
		       COALESCE(round(100.0 * max(p.cumplidas) / NULLIF(max(p.juzgables),0), 1), 0)::text,
		       COALESCE(max(i.gestiones),0)::int,
		       COALESCE(max(i.contactos),0)::int,
		       COALESCE(round(100.0 * max(i.contactos) / NULLIF(max(i.gestiones),0), 1), 0)::text,
		       COALESCE(max(i.con_promesa),0)::int,
		       -- Promesas obtenidas: sobre los CONTACTOS, no sobre los intentos. A quien no contestan
		       -- no se le puede pedir un compromiso, así que meter esos intentos en el denominador
		       -- mediría la suerte de encontrar a la gente, no la habilidad de cerrar.
		       COALESCE(round(100.0 * max(i.con_promesa) / NULLIF(max(i.contactos),0), 1), 0)::text,
		       COALESCE(max(a.exigibles),0)::int,
		       COALESCE(max(a.sin_tocar),0)::int,
		       COALESCE(round(100.0 * max(a.sin_tocar) / NULLIF(max(a.exigibles),0), 1), 0)::text,
		       COALESCE(max(d.marcados),0)::int,
		       COALESCE(max(d.arreglados),0)::int,
		       COALESCE(round(100.0 * max(d.arreglados) / NULLIF(max(d.marcados),0), 1), 0)::text
		  FROM cxc_gestor g
		  LEFT JOIN usuario u ON u.id = g.usuario_id
		  LEFT JOIN contrato_cxc c ON c.gestor_id = g.id AND c.empresa_id = g.empresa_id
		  LEFT JOIN cartera s ON s.contrato_id = c.id
		  LEFT JOIN recuperado k ON k.contrato_id = c.id
		  LEFT JOIN trabajados t ON t.contrato_id = c.id
		  LEFT JOIN promesas p ON p.gestor_id = g.id
		  LEFT JOIN intentos i ON i.gestor_id = g.id
		  LEFT JOIN abandonados a ON a.gestor_id = g.id
		  LEFT JOIN corregidos d ON d.gestor_id = g.id
		 WHERE g.empresa_id = $1::uuid
		 GROUP BY g.id, g.nombre, g.activo, g.usuario_id, u.nombre
		 ORDER BY g.activo DESC, g.nombre`,
		hoy, rep(sqlPromesaPasada), rep(sqlPromesaCumplida))
	rows, err := r.pool.Query(ctx, q, empresaID, desde, hasta, diasSinGestionar)
	if err != nil {
		return nil, 0, fmt.Errorf("cxc: listar gestores: %w", err)
	}
	defer rows.Close()
	out := []Gestor{}
	for rows.Next() {
		var g Gestor
		if err := rows.Scan(&g.ID, &g.Nombre, &g.Activo, &g.UsuarioID, &g.UsuarioNombre,
			&g.Contratos, &g.Saldo, &g.Vencido, &g.PctVencido, &g.MoraMasVieja,
			&g.Recuperado, &g.PctRecuperado, &g.Cobros, &g.Gestionados, &g.PctCobertura,
			&g.Promesas, &g.PromesasJuzgables, &g.PromesasCumplidas, &g.PctPromesas,
			&g.Gestiones, &g.Contactos, &g.PctContactos,
			&g.ContactosConPromesa, &g.PctPromesasObtenidas,
			&g.Exigibles, &g.SinGestionar, &g.PctSinGestionar,
			&g.DatosMarcados, &g.DatosCambiados, &g.PctDatosCorregidos); err != nil {
			return nil, 0, fmt.Errorf("cxc: scan gestor: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var sinAsignar int
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*)::int FROM contrato_cxc WHERE empresa_id = $1::uuid AND gestor_id IS NULL`,
		empresaID).Scan(&sinAsignar); err != nil {
		return nil, 0, fmt.Errorf("cxc: contar sin asignar: %w", err)
	}
	return out, sinAsignar, nil
}

// HayCobrosEnElPeriodo dice si la EMPRESA registró algún cobro en el rango.
//
// Existe para no mentir con un cero. Un gestor con «recuperado ₡0» parece alguien que no cobró
// nada; si en realidad el sistema todavía no tiene NINGÚN cobro cargado, el cero no habla del
// gestor sino del dato que falta, y la pantalla tiene que decirlo en vez de dejar que se lea
// como desempeño.
func (r *pgRepository) HayCobrosEnElPeriodo(ctx context.Context, empresaID, desde, hasta string) (bool, error) {
	var hay bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM cobro_cxc
		     WHERE empresa_id = $1::uuid AND estado <> 'REVERSADO'
		       AND fecha_pago >= $2::date AND fecha_pago <= $3::date)`,
		empresaID, desde, hasta).Scan(&hay)
	if err != nil {
		return false, fmt.Errorf("cxc: hay cobros en el período: %w", err)
	}
	return hay, nil
}

// AsignarGestorPorFiltro le pone dueño a TODO lo que calza con el filtro que el supervisor tiene
// a la vista. Es el camino para los miles: la pantalla ya dice cuántos son antes de apretar.
//
// Devuelve cuántos contratos cambiaron de verdad. Marca quién lo hizo, y eso es lo que después
// impide que la importación lo pise.
func (r *pgRepository) AsignarGestorPorFiltro(ctx context.Context, empresaID string, f FiltrosContratos,
	gestorID, usuarioID string) (int, error) {
	if err := r.verificarGestor(ctx, empresaID, gestorID); err != nil {
		return 0, err
	}
	// EL MISMO FILTRO QUE LA PANTALLA, sin atajos: `condicionesContratos` + el JOIN del saldo +
	// `condicionesDeSaldo`, igual que `ListarContratos`. Si acá se usara una versión recortada,
	// «asignar los 340 vencidos» tomaría los 12.231 de la empresa y nadie lo notaría hasta que la
	// cartera de todos apareciera a nombre de una sola persona.
	where, args := condicionesContratos(empresaID, f)
	hoy := "(now() AT TIME ZONE 'America/Costa_Rica')::date"
	join := strings.ReplaceAll(saldoPorContrato, "$HOY", hoy)
	where, args = condicionesDeSaldo(where, f, args)

	args = append(args, gestorID, usuarioID)
	nG, nU := len(args)-1, len(args)
	q := fmt.Sprintf(`
		UPDATE contrato_cxc
		   SET gestor_id = $%d::uuid, gestor_asignado_por = $%d::uuid,
		       gestor_asignado_en = now(), actualizado_en = now()
		 WHERE id IN (SELECT c.id FROM contrato_cxc c%s WHERE %s)
		   -- Los que YA son de esa persona no se tocan: así el número que se devuelve es
		   -- cuántos cambiaron de verdad, no cuántos se miraron.
		   AND gestor_id IS DISTINCT FROM $%d::uuid`, nG, nU, join, where, nG)
	tag, err := r.pool.Exec(ctx, q, args...)
	if err != nil {
		return 0, fmt.Errorf("cxc: asignar gestor por filtro: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// AsignarGestorAContratos es el mismo trabajo para una selección a mano. `numeros` son los
// números de contrato tal como los ve el usuario.
//
// Con gestorID vacío, DESASIGNA: el contrato vuelve a la lista de los que no tienen dueño y deja
// de estar congelado contra el archivo.
func (r *pgRepository) AsignarGestorAContratos(ctx context.Context, empresaID string, numeros []string,
	gestorID, usuarioID string) (int, error) {
	if len(numeros) == 0 {
		return 0, nil
	}
	if gestorID != "" {
		if err := r.verificarGestor(ctx, empresaID, gestorID); err != nil {
			return 0, err
		}
	}
	// Desasignar también limpia quién lo había asignado: si no, el contrato quedaría sin gestor
	// Y bloqueado contra el archivo, que es el peor de los dos mundos.
	q := `
		UPDATE contrato_cxc
		   SET gestor_id = NULLIF($2,'')::uuid,
		       gestor_asignado_por = CASE WHEN $2 = '' THEN NULL ELSE $3::uuid END,
		       gestor_asignado_en  = CASE WHEN $2 = '' THEN NULL ELSE now() END,
		       actualizado_en = now()
		 WHERE empresa_id = $1::uuid AND numero = ANY($4::text[])`
	tag, err := r.pool.Exec(ctx, q, empresaID, gestorID, usuarioID, numeros)
	if err != nil {
		return 0, fmt.Errorf("cxc: asignar gestor: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// GuardarGestor crea o renombra un gestor y lo vincula (o lo desvincula) de un usuario del ERP.
// Ese vínculo es lo único que hace que «mi cartera» le muestre algo a esa persona.
func (r *pgRepository) GuardarGestor(ctx context.Context, empresaID, id, nombre, usuarioID string,
	activo bool) (Gestor, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return Gestor{}, errors.New("cxc: el nombre del gestor es obligatorio")
	}
	var g Gestor
	var err error
	if id == "" {
		err = r.pool.QueryRow(ctx, `
			INSERT INTO cxc_gestor (empresa_id, nombre, usuario_id, activo)
			VALUES ($1::uuid, $2, NULLIF($3,'')::uuid, $4)
			ON CONFLICT (empresa_id, nombre) DO UPDATE SET
				usuario_id = EXCLUDED.usuario_id, activo = EXCLUDED.activo, actualizado_en = now()
			RETURNING id::text, nombre, activo, COALESCE(usuario_id::text,'')`,
			empresaID, nombre, usuarioID, activo).Scan(&g.ID, &g.Nombre, &g.Activo, &g.UsuarioID)
	} else {
		err = r.pool.QueryRow(ctx, `
			UPDATE cxc_gestor SET nombre = $3, usuario_id = NULLIF($4,'')::uuid, activo = $5,
			       actualizado_en = now()
			 WHERE empresa_id = $1::uuid AND id = $2::uuid
			RETURNING id::text, nombre, activo, COALESCE(usuario_id::text,'')`,
			empresaID, id, nombre, usuarioID, activo).Scan(&g.ID, &g.Nombre, &g.Activo, &g.UsuarioID)
	}
	if err != nil {
		return Gestor{}, fmt.Errorf("cxc: guardar gestor: %w", err)
	}
	return g, nil
}

// GestorDelUsuario dice qué gestor es la persona conectada, para «mi cartera». Vacío si esa
// persona no es gestor en esta empresa.
func (r *pgRepository) GestorDelUsuario(ctx context.Context, empresaID, usuarioID string) (string, error) {
	var id string
	err := r.pool.QueryRow(ctx,
		`SELECT id::text FROM cxc_gestor WHERE empresa_id = $1::uuid AND usuario_id = $2::uuid`,
		empresaID, usuarioID).Scan(&id)
	if err != nil {
		// Sin fila no es un error: simplemente no es gestor.
		return "", nil
	}
	return id, nil
}

// verificarGestor: que exista y que sea de ESTA empresa. Sin esto, un id de otra empresa
// asignaría cartera cruzada y nadie lo notaría.
func (r *pgRepository) verificarGestor(ctx context.Context, empresaID, gestorID string) error {
	if gestorID == "" {
		return ErrGestorNoEncontrado
	}
	var existe bool
	if err := r.pool.QueryRow(ctx,
		`SELECT true FROM cxc_gestor WHERE empresa_id = $1::uuid AND id = $2::uuid`,
		empresaID, gestorID).Scan(&existe); err != nil {
		return ErrGestorNoEncontrado
	}
	return nil
}

// UsuarioRef es lo mínimo para poder elegir a alguien en una lista: quién es y cómo se llama.
type UsuarioRef struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
}

// UsuariosDeLaEmpresa son los candidatos a vincular con un gestor.
//
// VA CON `cxc.asignar_gestor`, NO con el permiso de administrar usuarios: el supervisor de cobros
// tiene que poder decir «Tatiana es este usuario» sin que eso le abra la administración de cuentas
// de toda la empresa. Es el mismo camino que ya abrió CxP para asignar departamentos.
//
// Devuelve el nombre y nada más. El correo no hace falta para elegir de una lista, y es un dato
// personal que esta pantalla no tiene por qué mostrar.
func (r *pgRepository) UsuariosDeLaEmpresa(ctx context.Context, empresaID string) ([]UsuarioRef, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT u.id::text, u.nombre
		  FROM usuario u
		  JOIN usuario_empresa_rol uer ON uer.usuario_id = u.id
		 WHERE uer.empresa_id = $1::uuid AND u.activo
		 ORDER BY u.nombre`, empresaID)
	if err != nil {
		return nil, fmt.Errorf("cxc: usuarios de la empresa: %w", err)
	}
	defer rows.Close()
	out := []UsuarioRef{}
	for rows.Next() {
		var u UsuarioRef
		if err := rows.Scan(&u.ID, &u.Nombre); err != nil {
			return nil, fmt.Errorf("cxc: scan usuario: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// HayGestionesEnElPeriodo dice si la EMPRESA registró alguna gestión en el rango.
//
// Misma razón que HayCobrosEnElPeriodo: «cobertura 0 %» se lee como que nadie trabajó su cartera,
// y si lo que pasa es que todavía nadie registra gestiones en el ERP, eso no es desempeño de
// ningún gestor. Hoy es el caso real: cero gestiones en las tres empresas.
func (r *pgRepository) HayGestionesEnElPeriodo(ctx context.Context, empresaID, desde, hasta string) (bool, error) {
	var hay bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM gestion_cxc
		     WHERE empresa_id = $1::uuid
		       AND gestionada_en >= $2::date AND gestionada_en < ($3::date + 1))`,
		empresaID, desde, hasta).Scan(&hay)
	if err != nil {
		return false, fmt.Errorf("cxc: hay gestiones en el período: %w", err)
	}
	return hay, nil
}

// GuardarPlazoCredito cambia los días de crédito de una asociación.
//
// Va acotado a UN campo a propósito: las asociaciones se crean solas al importar la cartera (como
// las sedes), así que no hay —ni hace falta— un alta manual. Lo único que el negocio necesita
// ajustar es el plazo que cada una negoció.
func (r *pgRepository) GuardarPlazoCredito(ctx context.Context, empresaID, asociacionID string, dias int) error {
	ct, err := r.pool.Exec(ctx, `
		UPDATE cxc_asociacion SET plazo_credito_dias = $3, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, asociacionID, dias)
	if err != nil {
		return fmt.Errorf("cxc: guardar plazo de crédito: %w", err)
	}
	// Cero filas = la asociación no es de esta empresa. No se dice «no existe» sin más: el
	// filtro por empresa es justamente lo que impide tocar el catálogo de otra.
	if ct.RowsAffected() == 0 {
		return ErrAsociacionNoEncontrada
	}
	return nil
}

// GuardarEncargadoDeAsociacion nombra al gestor de una asociación y le pasa sus contratos
// HUÉRFANOS, devolviendo cuántos adoptó.
//
// «Huérfanos» es `gestor_id IS NULL` y nada más: lo que el archivo o una persona ya asignó no se
// toca, aunque sea de esta asociación. Nombrar un encargado es decir quién se hace cargo de lo que
// no tiene dueño, no reclamar la cartera de los demás.
//
// Las dos operaciones van en UNA transacción: si el UPDATE de los contratos falla, la asociación
// no queda con un encargado que nadie le aplicó.
func (r *pgRepository) GuardarEncargadoDeAsociacion(ctx context.Context, empresaID, asociacionID, gestorID string) (int, error) {
	if gestorID != "" {
		if err := r.verificarGestor(ctx, empresaID, gestorID); err != nil {
			return 0, err
		}
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("cxc: encargado de asociación: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ct, err := tx.Exec(ctx, `
		UPDATE cxc_asociacion SET gestor_id = NULLIF($3,'')::uuid, actualizado_en = now()
		 WHERE id = $2::uuid AND empresa_id = $1::uuid`, empresaID, asociacionID, gestorID)
	if err != nil {
		return 0, fmt.Errorf("cxc: guardar encargado: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return 0, ErrAsociacionNoEncontrada
	}
	var adoptados int64
	if gestorID != "" {
		ct, err := tx.Exec(ctx, `
			UPDATE contrato_cxc
			   SET gestor_id = $3::uuid, actualizado_en = now()
			 WHERE empresa_id = $1::uuid AND asociacion_id = $2::uuid AND gestor_id IS NULL`,
			empresaID, asociacionID, gestorID)
		if err != nil {
			return 0, fmt.Errorf("cxc: pasar contratos al encargado: %w", err)
		}
		adoptados = ct.RowsAffected()
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("cxc: encargado de asociación: %w", err)
	}
	return int(adoptados), nil
}
