-- Revierte 0148. El orden importa: primero lo que apunta, después lo apuntado.
DROP INDEX IF EXISTS idx_contrato_cxc_vendedor_origen;
DROP INDEX IF EXISTS idx_contrato_cxc_vendedor;

ALTER TABLE contrato_cxc
    DROP COLUMN IF EXISTS vendedor_id,
    DROP COLUMN IF EXISTS vendedor_origen;

DROP TABLE IF EXISTS cxc_vendedor;
