DELETE FROM rol_permiso WHERE permiso_id IN (
    SELECT id FROM permiso WHERE codigo IN ('bancos.gerencias', 'bancos.politica_presupuesto'));
DELETE FROM permiso WHERE codigo IN ('bancos.gerencias', 'bancos.politica_presupuesto');

DROP INDEX IF EXISTS ix_politica_presupuesto_empresa;
DROP TABLE IF EXISTS politica_presupuesto;

DROP INDEX IF EXISTS ix_departamento_gerencia;
ALTER TABLE departamento DROP COLUMN IF EXISTS gerencia_id;

DROP INDEX IF EXISTS ix_gerencia_empresa;
DROP TABLE IF EXISTS gerencia;
