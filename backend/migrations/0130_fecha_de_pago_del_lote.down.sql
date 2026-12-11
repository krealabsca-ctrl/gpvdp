-- Quita la fecha de pago del corte. Se pierde en qué día debitó el banco cada lote cerrado: no
-- hay otra copia de ese dato, así que conviene respaldar antes de bajar esta migración.

ALTER TABLE lote_pago DROP COLUMN IF EXISTS fecha_pago;
