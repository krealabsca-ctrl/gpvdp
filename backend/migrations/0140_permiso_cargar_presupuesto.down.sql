-- Vuelve a juntar las dos cosas bajo `bancos.ajustes`.
--
-- Se le devuelve `bancos.ajustes` a quien tuviera SOLO el permiso nuevo: sin esto, un rol al que
-- se le hubiera dado cargar presupuesto sin la tolerancia perdería la carga al revertir, que es
-- justo lo que una vuelta atrás no debe hacer.
INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id)
SELECT DISTINCT rp.empresa_id, rp.rol_id, p.id
FROM rol_permiso rp
JOIN permiso nuevo ON nuevo.id = rp.permiso_id AND nuevo.codigo = 'bancos.cargar_presupuesto'
CROSS JOIN permiso p
WHERE p.codigo = 'bancos.ajustes'
ON CONFLICT DO NOTHING;

UPDATE permiso
   SET nombre      = 'Editar ajustes de la empresa',
       descripcion = 'Tolerancia de traslado y parámetros'
 WHERE codigo = 'bancos.ajustes';

DELETE FROM rol_permiso WHERE permiso_id IN (
    SELECT id FROM permiso WHERE codigo = 'bancos.cargar_presupuesto');
DELETE FROM permiso WHERE codigo = 'bancos.cargar_presupuesto';
