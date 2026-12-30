DELETE FROM rol_permiso WHERE permiso_id IN (SELECT id FROM permiso WHERE codigo = 'cxc.exportar_cartera');
DELETE FROM permiso WHERE codigo = 'cxc.exportar_cartera';
