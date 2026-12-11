-- Descartar un corte (3-dic-2026).
--
-- POR QUÉ. La mig 0123 le puso a la macro la puerta de la aprobación, pero dejó el corte sin
-- salida de emergencia: hay reabrir, excluir y devolver, y ninguno sirve para «este corte no va».
-- Medido ese día en Valle de Paz: 41 cortes ABIERTOS y CERO en aprobación, aprobado o cerrado.
-- Armar un corte para mirarlo —que es justo lo que hay que hacer antes de mandarlo a la gerencia—
-- dejaba un corte abierto para siempre, y por eso se habían juntado 41.
--
-- NO SE BORRA NADA. El corte descartado conserva su número, su fecha y sus firmas; lo que se
-- suelta son las facturas. Un número que desaparece de la secuencia obliga a explicar el hueco
-- cada vez que alguien audita la numeración.
--
-- LAS FACTURAS VUELVEN A «POR PAGAR» ENTERAS: se les quita el `lote_id` y nada más. Siguen en
-- PROGRAMADO con su aprobación y su validación de área, igual que al excluir.
--
-- Y NO se les escribe la huella `excluido_lote_*`: esa dice «la gerencia me sacó de un corte», y
-- es otra historia. Acá el corte entero nunca existió como propuesta; el rastro va en el corte.

ALTER TABLE lote_pago DROP CONSTRAINT IF EXISTS lote_pago_estado_check;
ALTER TABLE lote_pago ADD CONSTRAINT lote_pago_estado_check
    CHECK (estado IN ('ABIERTO', 'EN_APROBACION', 'APROBADO', 'CERRADO', 'DESCARTADO'));

ALTER TABLE lote_pago
    ADD COLUMN IF NOT EXISTS descartado_por uuid REFERENCES usuario (id),
    ADD COLUMN IF NOT EXISTS descartado_en  timestamptz,
    ADD COLUMN IF NOT EXISTS descarte_motivo text NOT NULL DEFAULT '';

COMMENT ON COLUMN lote_pago.descarte_motivo IS
    'Por qué se botó el corte. Obligatorio, como el de devolver y el de reabrir: el número queda en la secuencia y alguien va a preguntar qué pasó con el 248.';
