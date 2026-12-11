-- La marca sale de Bancos y pasa a Configuración (18-nov-2026).
--
-- ── POR QUÉ ─────────────────────────────────────────────────────────────────────────────────
--
-- El color y el logotipo se administraban con `bancos.ajustes`, el permiso de los parámetros de
-- CONCILIACIÓN (tolerancia de traslado, cierre de período). Pero la marca se ve en TODAS las
-- pantallas del sistema, no solo en Bancos, así que ni la pantalla ni el permiso estaban donde
-- alguien los buscaría. Es parte del reacomodo de módulos: Bancos había juntado 22 páginas.
--
-- ── EL CÓDIGO DE LOS DEMÁS PERMISOS NO SE TOCA ──────────────────────────────────────────────
--
-- Varios permisos cambian de MÓDULO en la matriz (`bancos.ver_saldos` pasa a «Tesorería»,
-- `bancos.ver_control` a «Presupuestos»…), pero eso lo hace `rbac.EnsureDefaults` en cada
-- arranque, que ya actualiza la etiqueta. Acá no se renombra ningún código: un permiso renombrado
-- deja de coincidir con las filas de `rol_permiso` y le quita el acceso a todos los que ya lo
-- tenían, sin aviso.

INSERT INTO permiso (codigo, modulo, nombre, descripcion, critico, orden)
VALUES ('admin.marca', 'Administración', 'Marca de la empresa',
        'Cambiar el color y el logotipo con que se ve el sistema para esta empresa', false, 0)
ON CONFLICT (codigo) DO UPDATE
SET modulo = EXCLUDED.modulo, nombre = EXCLUDED.nombre, descripcion = EXCLUDED.descripcion;

-- Se reparte a quien YA administraba la marca: quien tiene `bancos.ajustes`. Así nadie pierde
-- algo que podía hacer ayer, que es la única forma de mover un permiso sin romper a nadie.
INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id)
SELECT rp.empresa_id, rp.rol_id, nuevo.id
  FROM rol_permiso rp
  JOIN permiso viejo ON viejo.id = rp.permiso_id AND viejo.codigo = 'bancos.ajustes'
 CROSS JOIN (SELECT id FROM permiso WHERE codigo = 'admin.marca') AS nuevo
ON CONFLICT DO NOTHING;
