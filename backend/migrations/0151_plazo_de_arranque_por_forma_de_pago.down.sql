ALTER TABLE cxc_forma_pago DROP CONSTRAINT IF EXISTS cxc_forma_pago_dias_arranque_ck;
ALTER TABLE cxc_forma_pago DROP COLUMN IF EXISTS dias_arranque_esperado;
