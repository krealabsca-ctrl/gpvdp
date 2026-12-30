-- Vuelve las metas de fila a columna, SIN PERDER LO DECLARADO: las tres que tienen columna se
-- copian de regreso antes de borrar nada. Las metas de indicadores propios y las de persona no
-- tienen dónde volver —no existía esa forma antes— y se pierden; es la consecuencia inevitable
-- de desandar el cambio, no un descuido.

ALTER TABLE cxc_categoria_vendedor
    ADD COLUMN IF NOT EXISTS meta_ventas_mes      numeric(12,2),
    ADD COLUMN IF NOT EXISTS meta_cuota_mes       numeric(14,2),
    ADD COLUMN IF NOT EXISTS meta_efectividad_pct numeric(5,2);

UPDATE cxc_categoria_vendedor c
   SET meta_ventas_mes = m.valor
  FROM cxc_meta_vendedor m
  JOIN cxc_indicador_vendedor i ON i.id = m.indicador_id AND i.clave = 'ventas_mes'
 WHERE m.categoria_id = c.id;

UPDATE cxc_categoria_vendedor c
   SET meta_cuota_mes = m.valor
  FROM cxc_meta_vendedor m
  JOIN cxc_indicador_vendedor i ON i.id = m.indicador_id AND i.clave = 'cuota_mes'
 WHERE m.categoria_id = c.id;

UPDATE cxc_categoria_vendedor c
   SET meta_efectividad_pct = m.valor
  FROM cxc_meta_vendedor m
  JOIN cxc_indicador_vendedor i ON i.id = m.indicador_id AND i.clave = 'efectividad'
 WHERE m.categoria_id = c.id;

ALTER TABLE cxc_categoria_vendedor
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_efectividad_ck;
ALTER TABLE cxc_categoria_vendedor
    ADD CONSTRAINT cxc_categoria_vendedor_efectividad_ck
        CHECK (meta_efectividad_pct IS NULL
               OR (meta_efectividad_pct >= 0 AND meta_efectividad_pct <= 100));
ALTER TABLE cxc_categoria_vendedor
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_ventas_ck;
ALTER TABLE cxc_categoria_vendedor
    ADD CONSTRAINT cxc_categoria_vendedor_ventas_ck
        CHECK (meta_ventas_mes IS NULL OR meta_ventas_mes >= 0);
ALTER TABLE cxc_categoria_vendedor
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_cuota_ck;
ALTER TABLE cxc_categoria_vendedor
    ADD CONSTRAINT cxc_categoria_vendedor_cuota_ck
        CHECK (meta_cuota_mes IS NULL OR meta_cuota_mes >= 0);

DROP TABLE IF EXISTS cxc_meta_vendedor;
DROP TABLE IF EXISTS cxc_indicador_vendedor;

-- La salida vuelve atrás, y con ella todo inactivo vuelve a estar activo: es el único estado
-- que la tabla sabe representar sin la columna de fecha.
ALTER TABLE cxc_vendedor DROP CONSTRAINT IF EXISTS cxc_vendedor_salida_ck;
UPDATE cxc_vendedor SET activo = true WHERE activo = false;
DROP INDEX IF EXISTS idx_cxc_vendedor_salida;
ALTER TABLE cxc_vendedor DROP COLUMN IF EXISTS fecha_salida;
