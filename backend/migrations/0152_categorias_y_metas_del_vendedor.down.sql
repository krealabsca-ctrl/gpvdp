ALTER TABLE cxc_forma_pago DROP CONSTRAINT IF EXISTS cxc_forma_pago_descuento_ck;
ALTER TABLE cxc_forma_pago DROP COLUMN IF EXISTS descuento_pct;
DROP INDEX IF EXISTS idx_cxc_vendedor_categoria;
ALTER TABLE cxc_vendedor DROP COLUMN IF EXISTS categoria_id;
DROP TABLE IF EXISTS cxc_categoria_vendedor;
