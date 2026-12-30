-- Devuelve el reparto en lote a `cxc.asignar_gestor`: quien tenga el permiso nuevo conserva el
-- viejo, para no dejar a nadie sin poder repartir al revertir.
INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id)
SELECT DISTINCT rp.empresa_id, rp.rol_id, p.id
FROM rol_permiso rp
JOIN permiso base ON base.id = rp.permiso_id AND base.codigo = 'cxc.repartir_cartera'
CROSS JOIN permiso p
WHERE p.codigo = 'cxc.asignar_gestor'
ON CONFLICT DO NOTHING;

UPDATE permiso
   SET nombre      = 'Repartir la cartera entre gestores',
       descripcion = 'Asignar y reasignar contratos a un gestor de cobro, uno por uno o por filtro. Solo el supervisor: con este permiso se mueve la cartera de otros'
 WHERE codigo = 'cxc.asignar_gestor';

DELETE FROM rol_permiso WHERE permiso_id IN (
    SELECT id FROM permiso WHERE codigo = 'cxc.repartir_cartera');
DELETE FROM permiso WHERE codigo = 'cxc.repartir_cartera';
