DELETE FROM permiso WHERE codigo = 'admin.feriados';
ALTER TABLE responsabilidad_periodo DROP COLUMN IF EXISTS vence_nominal;
ALTER TABLE responsabilidad_cxp DROP COLUMN IF EXISTS convencion_dia_habil;
DROP TABLE IF EXISTS feriado;
