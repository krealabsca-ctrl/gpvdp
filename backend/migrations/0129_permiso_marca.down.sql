-- Devuelve la administración de la marca a `bancos.ajustes`.
--
-- Borra primero las concesiones y después el permiso: al revés, la llave foránea lo impide.

DELETE FROM rol_permiso
 WHERE permiso_id IN (SELECT id FROM permiso WHERE codigo = 'admin.marca');

DELETE FROM permiso WHERE codigo = 'admin.marca';
