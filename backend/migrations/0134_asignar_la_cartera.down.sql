DROP INDEX IF EXISTS idx_contrato_cxc_gestor;
ALTER TABLE contrato_cxc
    DROP COLUMN IF EXISTS gestor_asignado_en,
    DROP COLUMN IF EXISTS gestor_asignado_por,
    DROP COLUMN IF EXISTS gestor_id;
DROP INDEX IF EXISTS idx_cxc_gestor_usuario;
DROP TABLE IF EXISTS cxc_gestor;
