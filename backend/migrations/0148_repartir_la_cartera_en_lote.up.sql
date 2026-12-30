-- 0146 · Repartir cartera EN LOTE deja de ser lo mismo que cambiarle el gestor a un contrato.
--
-- ── EL PROBLEMA ─────────────────────────────────────────────────────────────────────────────
--
-- `cxc.asignar_gestor` abría dos cosas de tamaño muy distinto:
--
--   · Cambiarle el gestor a UN contrato. Trabajo diario de un supervisor de cobros: este
--     cliente lo atiende mejor fulana, se lo paso.
--   · Repartir TODO LO FILTRADO de una vez. Con un filtro mal puesto, un clic le cambia el
--     dueño a la cartera entera, y el sistema NO guarda cuál era el gestor anterior de cada
--     contrato: deshacerlo a mano es imposible. El 22-dic-2026 pasaron 9.655 contratos a una
--     sola persona en dos clics.
--
-- Son el mismo verbo y no son el mismo poder. Lo pidió la Jefatura: «evidentemente este es un
-- permiso, para que no todo el mundo pueda reasignar masivo».
--
-- ── QUÉ CAMBIA Y QUÉ NO ─────────────────────────────────────────────────────────────────────
--
-- NADIE GANA NI PIERDE ACCESO HOY. El permiso nuevo se le da exactamente a quien ya tiene
-- `cxc.asignar_gestor` (Director Financiero y Supervisor Financiero). Lo que cambia es que a
-- partir de ahora se pueden tildar por separado en Configuración › Seguridad: quien se quede
-- solo con el viejo podrá seguir moviendo contratos de uno en uno, pero no cientos de un clic.
--
-- Mismo camino que la 0138 (cargar presupuesto) y la 0130 (gerencias y umbrales).

INSERT INTO permiso (codigo, modulo, nombre, descripcion) VALUES
    ('cxc.repartir_cartera',
     'Cuentas por cobrar',
     'Repartir cartera en lote',
     'Pasarle a un gestor TODOS los contratos que un filtro está mostrando, de un solo clic, incluidos los que ya son de otra persona. El sistema no guarda el dueño anterior: lo repartido no se puede devolver solo.')
ON CONFLICT (codigo) DO NOTHING;

-- Quien hoy reparte sigue repartiendo. `DISTINCT` porque un rol puede tener la fila en varias
-- empresas y cada una va por su lado: la matriz es por permiso × rol × empresa.
INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id)
SELECT DISTINCT rp.empresa_id, rp.rol_id, p.id
FROM rol_permiso rp
JOIN permiso base ON base.id = rp.permiso_id AND base.codigo = 'cxc.asignar_gestor'
CROSS JOIN permiso p
WHERE p.codigo = 'cxc.repartir_cartera'
ON CONFLICT DO NOTHING;

-- Y la etiqueta vieja pasa a decir lo que de verdad queda del permiso.
UPDATE permiso
   SET nombre      = 'Cambiarle el gestor a un contrato',
       descripcion = 'Asignar, reasignar o quitarle el gestor de cobro a contratos nombrados uno por uno, y mantener el catálogo de gestores. NO incluye repartir en lote lo que un filtro muestra: eso es «Repartir cartera en lote».'
 WHERE codigo = 'cxc.asignar_gestor';
