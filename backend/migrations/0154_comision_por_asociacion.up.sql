-- 0152 — La comisión que cobra cada asociación.
--
-- La Jefatura, 28-dic-2026, al preguntársele si las 35 asociaciones cobran lo mismo:
-- «varía por asociación».
--
-- Hasta la 0151 el descuento del canal vivía en `cxc_forma_pago.descuento_pct`: UN número para
-- «Descuento por Asociación Solidarista», compartido por las 36 asociaciones y sus 4.772
-- contratos. Con comisiones distintas, ese número no puede ser cierto para todas: o infla lo
-- que se le paga a unos vendedores o se lo recorta a otros.
--
-- QUEDA NULL A PROPÓSITO, NO EN CERO. Son cosas distintas:
--   NULL  = «esta asociación no tiene comisión declarada» → cae al valor de su forma de pago.
--   0.00  = «esta asociación no cobra nada» → declarado, y no hereda.
-- Un DEFAULT 0 habría dicho que las 36 no cobran nada, que es una afirmación que nadie hizo.

ALTER TABLE cxc_asociacion
    ADD COLUMN IF NOT EXISTS comision_pct numeric(5,2);

-- El mismo rango que la comisión del canal: 100 % es legítimo (esa asociación se lo lleva
-- todo), por encima dejaría lo reconocible en negativo y le restaría comisión al vendedor por
-- sus OTRAS ventas.
ALTER TABLE cxc_asociacion
    DROP CONSTRAINT IF EXISTS cxc_asociacion_comision_pct_rango;
ALTER TABLE cxc_asociacion
    ADD CONSTRAINT cxc_asociacion_comision_pct_rango
    CHECK (comision_pct IS NULL OR (comision_pct >= 0 AND comision_pct <= 100));

COMMENT ON COLUMN cxc_asociacion.comision_pct IS
    'Lo que esta asociación cobra por recaudar, en porcentaje. Sale del monto ANTES de repartirle al vendedor. NULL = sin declarar: hereda el descuento de su forma de pago. Cero = declarado, no cobra.';
