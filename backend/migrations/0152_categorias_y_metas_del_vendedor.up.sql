-- LAS METAS DEL VENDEDOR, declaradas por pantalla y por categoría.
--
-- Decisión de la Jefatura (24-dic-2026): «la meta cambia por equipo de vendedores: premium,
-- senior, junior, broker, corporativo». Una meta plana en `cxc_parametro` —como la del gestor,
-- mig 0135— no alcanza: ahí cada clave tiene UN valor por empresa, y acá el mismo indicador
-- vale distinto según a quién se le mida.
--
-- SE HEREDA LO QUE YA FUNCIONÓ CON EL GESTOR:
--
--   META VACÍA  = el indicador es INFORMATIVO (se muestra, no se juzga).
--   META PUESTA = el indicador EVALÚA (se pinta contra su meta).
--
-- Por eso las cinco categorías nacen con las TRES metas en NULL. Es deliberado: la Jefatura
-- eligió «ver primero, medir después», y los números que la pantalla de Vendedores ya muestra
-- —un vendedor con 68 % de arranque y otro con 3,5 % sobre carteras del mismo tamaño— son la
-- conversación que hay que tener ANTES de ponerle una meta a nadie. Un ERP que inventa la meta
-- obliga a discutir contra su invento en vez de contra el negocio.
--
-- Y LOS VENDEDORES NACEN SIN CATEGORÍA, también a propósito. Hoy hay 88 nombres en el catálogo
-- y uno de ellos es «COOPEPROFA COOPERATIVA AUTOGESTIONARIA DE PROTECCION FAMILIAR», con 514
-- contratos: no es una persona, son las ventas que el sistema de origen dejó sin vendedor. Si
-- todos nacieran en una categoría, ese registro aparecería evaluado como si fuera alguien.
--
--   SIN CATEGORÍA = no se juzga. Se ve, se suma, pero no se le exige nada.

CREATE TABLE IF NOT EXISTS cxc_categoria_vendedor (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid NOT NULL REFERENCES empresa(id),
    nombre     text NOT NULL,
    orden      int  NOT NULL DEFAULT 0,

    -- LAS DOS CARAS DE LA COLOCACIÓN. La Jefatura pidió las dos casillas y llenar la que use:
    -- 40 ventas de ₡5.000 no son 40 ventas de ₡50.000, y cuál de las dos pesa es decisión de
    -- ella, no del sistema. Cada una se juzga sola; la que quede vacía no se juzga.
    meta_ventas_mes numeric(12,2),  -- cuántos contratos al mes
    meta_cuota_mes  numeric(14,2),  -- cuánta cuota colocada al mes, en la moneda de la empresa

    -- LA CALIDAD DE LO COLOCADO: qué porcentaje de lo que vende tiene que arrancar a pagar.
    -- «Una venta efectiva es la que pagó su primera cuota» (Jefatura, 23-dic). Se mide sobre
    -- los contratos que YA se pueden juzgar: los que siguen dentro del plazo de arranque de su
    -- forma de pago (mig 0149) quedan fuera del cálculo, no cuentan como fracaso.
    meta_efectividad_pct numeric(5,2),

    activa         boolean NOT NULL DEFAULT true,
    creado_en      timestamptz NOT NULL DEFAULT now(),
    actualizado_en timestamptz NOT NULL DEFAULT now(),

    UNIQUE (empresa_id, nombre),

    -- Un porcentaje de efectividad por encima de 100 no existe: no se puede cobrar más ventas
    -- de las que se colocaron. Y una meta negativa no es una meta.
    CONSTRAINT cxc_categoria_vendedor_efectividad_ck
        CHECK (meta_efectividad_pct IS NULL
               OR (meta_efectividad_pct >= 0 AND meta_efectividad_pct <= 100)),
    CONSTRAINT cxc_categoria_vendedor_ventas_ck
        CHECK (meta_ventas_mes IS NULL OR meta_ventas_mes >= 0),
    CONSTRAINT cxc_categoria_vendedor_cuota_ck
        CHECK (meta_cuota_mes IS NULL OR meta_cuota_mes >= 0)
);

CREATE INDEX IF NOT EXISTS idx_cxc_categoria_vendedor_empresa
    ON cxc_categoria_vendedor (empresa_id);

-- ON DELETE SET NULL: si alguien borra una categoría, sus vendedores vuelven a «sin categoría»
-- —que es el estado honesto: ya no se les puede exigir nada— en vez de bloquear el borrado o,
-- peor, llevarse los vendedores por delante.
ALTER TABLE cxc_vendedor
    ADD COLUMN IF NOT EXISTS categoria_id uuid
        REFERENCES cxc_categoria_vendedor(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_cxc_vendedor_categoria
    ON cxc_vendedor (empresa_id, categoria_id)
    WHERE categoria_id IS NOT NULL;

-- EL DESCUENTO POR FORMA DE PAGO. La Jefatura: «hay márgenes que no se reconocen, como el IVA y
-- las comisiones bancarias», y eligió declararlo como «un porcentaje por forma de pago».
--
-- NACE EN CERO, y cero significa «no se descuenta nada», no «no está configurado». Es la
-- diferencia con las metas, que nacen NULL: una meta sin poner no debe juzgar a nadie, pero un
-- descuento sin poner sí tiene una respuesta correcta y es no descontar. Inventar un 13 % de
-- IVA aquí sería moverle la plata a alguien sin que nadie lo haya decidido.
ALTER TABLE cxc_forma_pago
    ADD COLUMN IF NOT EXISTS descuento_pct numeric(5,2) NOT NULL DEFAULT 0;

ALTER TABLE cxc_forma_pago
    DROP CONSTRAINT IF EXISTS cxc_forma_pago_descuento_ck;
ALTER TABLE cxc_forma_pago
    ADD CONSTRAINT cxc_forma_pago_descuento_ck
    CHECK (descuento_pct >= 0 AND descuento_pct <= 100);

-- Las cinco categorías que la Jefatura nombró, con las tres metas VACÍAS. El orden es el que
-- usó al nombrarlas y es el que la pantalla respeta: no es alfabético porque «broker» entre
-- «premium» y «senior» no dice nada de la escala.
INSERT INTO cxc_categoria_vendedor (empresa_id, nombre, orden)
SELECT e.id, c.nombre, c.orden
FROM empresa e
CROSS JOIN (VALUES
    ('Premium', 1),
    ('Senior', 2),
    ('Junior', 3),
    ('Broker', 4),
    ('Corporativo', 5)
) AS c(nombre, orden)
ON CONFLICT (empresa_id, nombre) DO NOTHING;
