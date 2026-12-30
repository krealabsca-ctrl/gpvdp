DROP INDEX IF EXISTS idx_cobro_cxc_empresa_fecha;
ALTER TABLE cxc_vendedor DROP CONSTRAINT IF EXISTS cxc_vendedor_participacion_ck;
ALTER TABLE cxc_vendedor DROP COLUMN IF EXISTS participacion_pct;
ALTER TABLE cxc_categoria_vendedor DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_participacion_ck;
ALTER TABLE cxc_categoria_vendedor DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_cuotas_ck;
ALTER TABLE cxc_categoria_vendedor
    DROP COLUMN IF EXISTS participacion_pct,
    DROP COLUMN IF EXISTS cuotas_reconocidas;
DELETE FROM cxc_parametro WHERE clave IN ('PARTICIPACION_VENDEDOR_PCT', 'CUOTAS_RECONOCIDAS');
