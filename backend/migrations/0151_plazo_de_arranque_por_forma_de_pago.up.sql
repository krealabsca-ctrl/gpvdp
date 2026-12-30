-- ════════════════════════════════════════════════════════════════════════════════════════════
-- EL PLAZO DE ARRANQUE NO ES UNO SOLO: DEPENDE DE CÓMO SE COBRA
--
-- Para medir a un vendedor hay que saber cuándo una venta suya ya se puede juzgar. El reporte
-- usaba 90 días para todas, y la Jefatura corrigió (23-dic-2026), textual:
--
--     «hay formas de pagos que tienen sus excepciones, porque hay otros que solo 1 día es»
--
-- Y antes había explicado por qué:
--
--     «en asociaciones cambia porque el período medio de cobro inicial a veces llega hasta
--      90 días desde el momento que se colocó la venta»
--
-- Tiene sentido: un débito automático se cobra de una vez, mientras que una venta por descuento
-- solidarista espera a que la asociación mande su planilla, y eso puede tardar un trimestre.
-- Con un plazo único, el vendedor de asociaciones aparecería fracasando durante tres meses por
-- algo que no depende de él.
--
-- Por eso el plazo sale del código y pasa a ser un dato de cada forma de pago, editable.
-- ════════════════════════════════════════════════════════════════════════════════════════════

ALTER TABLE cxc_forma_pago
    ADD COLUMN IF NOT EXISTS dias_arranque_esperado int NOT NULL DEFAULT 1;

COMMENT ON COLUMN cxc_forma_pago.dias_arranque_esperado IS
    'Días que se le dan a una venta de este canal para que entre su primera cuota. Antes de ese plazo la venta no se juzga: un 0 % diría que el vendedor fracasó cuando todavía no ha tenido oportunidad de cobrar.';

-- Un plazo negativo no significa nada, y uno enorme esconde el problema para siempre.
ALTER TABLE cxc_forma_pago
    DROP CONSTRAINT IF EXISTS cxc_forma_pago_dias_arranque_ck;
ALTER TABLE cxc_forma_pago
    ADD CONSTRAINT cxc_forma_pago_dias_arranque_ck
    CHECK (dias_arranque_esperado >= 0 AND dias_arranque_esperado <= 365);

-- VALORES INICIALES: los dos que la Jefatura dio en palabras. No son una regla descubierta por
-- el sistema sino el punto de partida que ella fijó, y se cambian desde la pantalla.
UPDATE cxc_forma_pago SET dias_arranque_esperado = 90 WHERE es_asociacion = true;
