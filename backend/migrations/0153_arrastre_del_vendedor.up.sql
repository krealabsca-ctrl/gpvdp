-- EL ARRASTRE: lo que una venta le sigue pagando al vendedor después del mes en que la colocó.
--
-- La Jefatura, 24-dic-2026: «en enero menganito colocó 100 ventas, en febrero, marzo y abril
-- también (…) como a ellos se les paga por arrastre, el vendedor tiene que ver en esa medición
-- hasta que el cliente pague efectivamente su 4ta cuota».
--
-- QUÉ CAMBIA ESTO. Hasta hoy el reporte miraba «qué colocó en el período». El arrastre invierte
-- la pregunta: lo que se mide es EL DINERO QUE ENTRÓ en el período, venga de la cosecha que
-- venga. Una venta de enero le sigue pagando en febrero, marzo y abril.
--
-- LAS CUATRO REGLAS, tal como quedaron decididas:
--
--   1. EL TOPE SE MIDE EN DINERO, no en cobros: 4 × la cuota del contrato. Es lo que resuelve
--      solo los tres casos que el negocio ya tiene: el cobro QUINCENAL (dos cobros de media
--      cuota cada mes —si se contaran cobros, las 4 se agotarían en la mitad del tiempo—), el
--      ABONO PARCIAL, y el cliente que ADELANTA las cuatro de una vez. La Jefatura: «hay unos
--      por ejemplo Danol que él cobra desde el momento de la venta las 4 cuotas, entonces desde
--      el mes 1 gana su participación».
--
--   2. EL CORTE ES POR CUOTAS, NO POR TIEMPO. Un contrato colocado en enero cuya primera cuota
--      entra en junio sigue contando. Cortar a los 4 meses dejaría casi sin participación a
--      quien vende por asociación solidarista, donde el arranque espera la planilla y puede
--      tardar 90 días (mig 0149). «Ya el mes 5 es para la empresa» se cumple solo: para el mes
--      5 las cuatro cuotas ya se agotaron.
--
--   3. EL PORCENTAJE LO DA LA PERSONA, en cascada, y gana el más específico:
--
--          excepción del vendedor  →  su categoría  →  el valor de la empresa
--
--      Así subir a alguien de equipo le cambia la participación, y una excepción individual no
--      obliga a inventar una categoría de una sola persona.
--
--   4. LA FORMA DE PAGO NO DA OTRO PORCENTAJE: descuenta de la base lo que la empresa no
--      reconoce —IVA, comisión bancaria— con `descuento_pct` (mig 0150). Son dos cosas
--      distintas y mezclarlas haría imposible explicarle a nadie de dónde salió su cifra.

-- ── El valor de la empresa ────────────────────────────────────────────────────────────────
--
-- Estos DOS SÍ NACEN CON VALOR, al revés que las metas de la mig 0150, y la asimetría es el
-- punto: una meta es una decisión que nadie ha tomado, pero el 50 % y las 4 cuotas los declaró
-- la Jefatura en sus propias palabras («el 50 % es para la empresa y el 50 % al vendedor»,
-- «hasta que el cliente pague efectivamente su 4ta cuota»). Sembrarlos no es inventar una
-- regla: es escribir la que ya existe. Quien quiera otra, la cambia por pantalla.
INSERT INTO cxc_parametro (empresa_id, clave, valor, descripcion)
SELECT e.id, p.clave, p.valor, p.descripcion
FROM empresa e
CROSS JOIN (VALUES
    ('PARTICIPACION_VENDEDOR_PCT', '50',
     'Qué porcentaje de lo que paga el cliente se le reconoce al vendedor, mientras el contrato no agote sus cuotas reconocidas. Lo puede cambiar la categoría del vendedor, o una excepción suya.'),
    ('CUOTAS_RECONOCIDAS', '4',
     'Cuántas cuotas del contrato generan participación. El tope se mide en dinero (cuotas × cuota del contrato), no en número de cobros: un cobro quincenal trae media cuota.')
) AS p(clave, valor, descripcion)
ON CONFLICT DO NOTHING;

-- ── Por categoría ─────────────────────────────────────────────────────────────────────────
--
-- NULL = «use el de la empresa». No es lo mismo que cero, que sería «a este equipo no se le
-- reconoce nada» y es una decisión legítima que alguien puede querer tomar.
ALTER TABLE cxc_categoria_vendedor
    ADD COLUMN IF NOT EXISTS participacion_pct   numeric(5,2),
    ADD COLUMN IF NOT EXISTS cuotas_reconocidas  int;

ALTER TABLE cxc_categoria_vendedor
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_participacion_ck;
ALTER TABLE cxc_categoria_vendedor
    ADD CONSTRAINT cxc_categoria_vendedor_participacion_ck
    CHECK (participacion_pct IS NULL
           OR (participacion_pct >= 0 AND participacion_pct <= 100));

ALTER TABLE cxc_categoria_vendedor
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_cuotas_ck;
ALTER TABLE cxc_categoria_vendedor
    ADD CONSTRAINT cxc_categoria_vendedor_cuotas_ck
    CHECK (cuotas_reconocidas IS NULL
           OR (cuotas_reconocidas >= 0 AND cuotas_reconocidas <= 120));

-- ── La excepción individual ───────────────────────────────────────────────────────────────
--
-- Para el caso que siempre aparece: alguien con un trato distinto al de su equipo. Sin esto,
-- la única salida sería crear una categoría de una sola persona, y el catálogo se llenaría de
-- equipos que no son equipos.
ALTER TABLE cxc_vendedor
    ADD COLUMN IF NOT EXISTS participacion_pct numeric(5,2);

ALTER TABLE cxc_vendedor
    DROP CONSTRAINT IF EXISTS cxc_vendedor_participacion_ck;
ALTER TABLE cxc_vendedor
    ADD CONSTRAINT cxc_vendedor_participacion_ck
    CHECK (participacion_pct IS NULL
           OR (participacion_pct >= 0 AND participacion_pct <= 100));

-- El arrastre pregunta «qué cobros entraron en este rango», no «de qué contrato»: sin este
-- índice cada período recorrería los 5.481 cobros de la empresa entera.
CREATE INDEX IF NOT EXISTS idx_cobro_cxc_empresa_fecha
    ON cobro_cxc (empresa_id, fecha_pago);
