-- Revertir «descartar un corte».
--
-- Los cortes que ya se descartaron vuelven a ABIERTO antes de restaurar el CHECK: si quedara
-- alguno en DESCARTADO, la restricción no se podría crear y la bajada fallaría a la mitad.
-- Quedan abiertos y sin facturas, que es lo más parecido a lo que eran.

UPDATE lote_pago SET estado = 'ABIERTO' WHERE estado = 'DESCARTADO';

ALTER TABLE lote_pago DROP CONSTRAINT IF EXISTS lote_pago_estado_check;
ALTER TABLE lote_pago ADD CONSTRAINT lote_pago_estado_check
    CHECK (estado IN ('ABIERTO', 'EN_APROBACION', 'APROBADO', 'CERRADO'));

ALTER TABLE lote_pago
    DROP COLUMN IF EXISTS descartado_por,
    DROP COLUMN IF EXISTS descartado_en,
    DROP COLUMN IF EXISTS descarte_motivo;
