-- 0138 · Cargar el presupuesto deja de ser un «ajuste de la empresa».
--
-- ── EL PROBLEMA ─────────────────────────────────────────────────────────────────────────────
--
-- `bancos.ajustes` abría dos cosas que no tienen ninguna relación:
--
--   · La TOLERANCIA DE TRASLADO: con cuánta diferencia entre sus dos patas se da por emparejado
--     un traslado. Un parámetro técnico de conciliación, trabajo de operación.
--   · El PRESUPUESTO DEL AÑO: cuánto puede gastar cada área durante doce meses, y las metas de
--     ingreso. Una decisión de Finanzas o de la Dirección sobre el dinero de toda la empresa.
--
-- Y la etiqueta del permiso decía «Tolerancia de traslado y parámetros», sin mencionar el
-- presupuesto. Así que quien repartía permisos NO PODÍA SABER LO QUE ESTABA DANDO: tildarlo para
-- que un auxiliar ajustara la tolerancia le entregaba de paso el poder de reescribir —y de
-- borrar— el presupuesto del año entero. Un permiso cuya etiqueta no nombra la mitad de lo que
-- abre no es una matriz de accesos, es una sorpresa esperando a que alguien la encuentre.
--
-- ── QUÉ CAMBIA Y QUÉ NO ─────────────────────────────────────────────────────────────────────
--
-- NADIE GANA NI PIERDE ACCESO con esta migración. El permiso nuevo se le da exactamente a quien
-- hoy tiene `bancos.ajustes`, que es quien hoy puede cargar presupuesto. Lo que cambia es que a
-- partir de ahora los dos se pueden tildar por separado, y que la etiqueta dice la verdad.
--
-- Es el mismo camino de la migración 0130 cuando separó las gerencias y los umbrales.

INSERT INTO permiso (codigo, modulo, nombre, descripcion) VALUES
    ('bancos.cargar_presupuesto',
     'Presupuestos',
     'Cargar el presupuesto',
     'Declarar y borrar el presupuesto de gasto por área y las metas de ingreso, por mes o por un año entero. Define cuánto puede gastar cada área durante el año.')
ON CONFLICT (codigo) DO NOTHING;

-- Quien hoy puede cargar presupuesto sigue pudiendo. `DISTINCT` porque un rol puede tener la
-- fila en varias empresas y cada una va por su lado: la matriz es por permiso × rol × empresa.
INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id)
SELECT DISTINCT rp.empresa_id, rp.rol_id, p.id
FROM rol_permiso rp
JOIN permiso base ON base.id = rp.permiso_id AND base.codigo = 'bancos.ajustes'
CROSS JOIN permiso p
WHERE p.codigo = 'bancos.cargar_presupuesto'
ON CONFLICT DO NOTHING;

-- Y la etiqueta vieja pasa a decir lo que de verdad queda del permiso.
UPDATE permiso
   SET nombre      = 'Editar la tolerancia de traslado',
       descripcion = 'Con cuánta diferencia entre sus dos patas el sistema da por emparejado un traslado. NO incluye cargar el presupuesto: eso es «Cargar el presupuesto».'
 WHERE codigo = 'bancos.ajustes';
