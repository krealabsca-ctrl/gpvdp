-- EL MOTOR DE MEDICIÓN DEL VENDEDOR, configurable sin programador.
--
-- Pedido de la Jefatura, 29-dic-2026: «por data existen vendedores que existen pero ya no son
-- operativos en la empresa. Además que creo que debe permitirme aplicar nuevos parámetros de
-- medición, por lo cual incorpora en este umbral la mayor tecnología y medición para que se
-- vuelva un motor configurable sin importar los parámetros de la empresa».
--
-- Son dos problemas distintos y los dos tienen la misma raíz: HAY COSAS QUE SOLO UN PROGRAMADOR
-- PODÍA CAMBIAR.
--
-- ══════════════════════════════════════════════════════════════════════════════════════════
-- PROBLEMA 1: LA META ERA UNA COLUMNA DE TABLA
-- ══════════════════════════════════════════════════════════════════════════════════════════
--
-- La mig 0150 puso tres metas: `meta_ventas_mes`, `meta_cuota_mes`, `meta_efectividad_pct`.
-- Funcionan, pero son COLUMNAS: exigir una cuarta cosa —«que recaude ₡5 M al mes», «que su
-- cartera no tarde más de 45 días en pagar»— obligaba a una migración, a tocar el reporte, la
-- pantalla y las pruebas. Y el reporte de Vendedores ya calcula TRECE magnitudes por persona;
-- solo tres podían medirse. Las otras diez se miran y no se juzgan, no porque el negocio lo
-- haya decidido así, sino porque nadie les hizo columna.
--
-- Acá la meta pasa de columna a FILA, y el indicador pasa a ser un registro que alguien declara
-- por pantalla: qué magnitud mira, si se divide entre otra, y hacia dónde es mejor.
--
-- LO QUE ESTE MOTOR NO ES. No es un lenguaje de fórmulas: nadie va a escribir aritmética en una
-- casilla. Mide lo que el sistema SABE medir —las trece magnitudes del reporte— solas o una
-- entre otra. Esa frontera es a propósito: una casilla donde se escribe una fórmula libre es
-- una casilla donde se escribe una fórmula equivocada, y el error sale en la planilla de
-- comisiones de alguien. Cuando el reporte aprenda a calcular una magnitud nueva, se agrega al
-- catálogo de Go y queda disponible para todos sin tocar esta tabla.
--
-- ══════════════════════════════════════════════════════════════════════════════════════════
-- PROBLEMA 2: `activo` ESTABA MUERTO
-- ══════════════════════════════════════════════════════════════════════════════════════════
--
-- `cxc_vendedor.activo` existe desde la mig 0148, el catálogo lo lee y lo devuelve... y NINGÚN
-- endpoint ni pantalla lo escribe nunca. Los 88 vendedores están activos porque nacieron así y
-- no hay forma de cambiarlo. Es el mismo defecto que tuvieron los departamentos: un estado que
-- se puede leer pero no fijar no es un estado, es un adorno.
--
-- Y de los 88, SESENTA Y UNO tienen su última venta antes de 2026 —el más viejo, abril de
-- 2017—. Ensucian cada selector, cada reparto y cada lista de metas con gente que no trabaja
-- acá desde hace años.
--
-- LA FECHA DE SALIDA, Y POR QUÉ ES OBLIGATORIA. La Jefatura eligió (29-dic-2026) que el
-- vendedor que se va «comisiona lo que entró hasta ese día, ni un colón después». Esa regla
-- NECESITA la fecha: sin ella el sistema tendría que elegir entre pagarle todo o no pagarle
-- nada, y las dos son decisiones de plata que nadie tomó. Por eso el CHECK de abajo hace
-- imposible el estado ambiguo: o está activo y sin fecha, o está fuera y con fecha.

-- ── 1. LA SALIDA DEL VENDEDOR ─────────────────────────────────────────────────────────────

ALTER TABLE cxc_vendedor
    ADD COLUMN IF NOT EXISTS fecha_salida date;

-- Los dos campos se atan: un inactivo sin fecha no puede existir, y un activo con fecha
-- tampoco. Si el estado pudiera quedar a medias, el motor de comisiones tendría que adivinar.
ALTER TABLE cxc_vendedor
    DROP CONSTRAINT IF EXISTS cxc_vendedor_salida_ck;
ALTER TABLE cxc_vendedor
    ADD CONSTRAINT cxc_vendedor_salida_ck
    CHECK ((activo = true  AND fecha_salida IS NULL)
        OR (activo = false AND fecha_salida IS NOT NULL));

-- Parcial: la inmensa mayoría sigue activa, y un índice sobre miles de NULL no sirve.
CREATE INDEX IF NOT EXISTS idx_cxc_vendedor_salida
    ON cxc_vendedor (empresa_id, fecha_salida)
    WHERE fecha_salida IS NOT NULL;

-- ── 2. EL CATÁLOGO DE INDICADORES ─────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS cxc_indicador_vendedor (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid NOT NULL REFERENCES empresa(id),

    -- `clave` es el nombre estable con el que viaja en el JSON y con el que lo buscan las
    -- pruebas; `nombre` es lo que el usuario escribe y puede cambiar cuando quiera sin que se
    -- rompa nada.
    clave       text NOT NULL,
    nombre      text NOT NULL,
    descripcion text NOT NULL DEFAULT '',

    -- QUÉ MIRA. Una de las magnitudes que el motor sabe calcular (catálogo en Go,
    -- magnitudes_vendedor.go). Se valida contra ese catálogo ANTES de guardar: una magnitud
    -- inventada acá daría un indicador que no mide nada y nadie se enteraría.
    magnitud text NOT NULL,

    -- ENTRE QUÉ, si es una razón. Vacío = el indicador es la magnitud a secas. Con valor, el
    -- indicador es `magnitud / entre × 100` y su unidad es forzosamente un porcentaje: así se
    -- declaran cosas como «qué parte de lo que colocó ya se recaudó» sin tocar código.
    entre text NOT NULL DEFAULT '',

    -- HACIA DÓNDE ES MEJOR. Se guarda y no se deduce porque en una razón depende del caso:
    -- recaudado/colocado, más es mejor; en-espera/colocado, menos. Para una magnitud sola la
    -- pantalla la propone y el usuario puede cambiarla.
    direccion text NOT NULL DEFAULT 'MAS_ES_MEJOR',

    orden  int     NOT NULL DEFAULT 0,
    activo boolean NOT NULL DEFAULT true,

    -- `de_fabrica` marca los tres que vinieron con el sistema. No es un candado: se pueden
    -- apagar y renombrar como cualquier otro. Solo impide BORRARLOS, porque sus metas son las
    -- que la empresa ya declaró y un borrado se las llevaría por delante sin aviso.
    de_fabrica boolean NOT NULL DEFAULT false,

    creado_en      timestamptz NOT NULL DEFAULT now(),
    actualizado_en timestamptz NOT NULL DEFAULT now(),

    UNIQUE (empresa_id, clave),
    CONSTRAINT cxc_indicador_vendedor_direccion_ck
        CHECK (direccion IN ('MAS_ES_MEJOR', 'MENOS_ES_MEJOR')),
    -- Una razón entre una magnitud y ella misma da 100 % siempre: no mide nada.
    CONSTRAINT cxc_indicador_vendedor_entre_ck
        CHECK (entre = '' OR entre <> magnitud)
);

CREATE INDEX IF NOT EXISTS idx_cxc_indicador_vendedor_empresa
    ON cxc_indicador_vendedor (empresa_id, orden);

-- ── 3. LAS METAS, EN FILAS ────────────────────────────────────────────────────────────────
--
-- La regla heredada del gestor y de la mig 0150 no cambia y es la que ordena todo:
--
--   NO HAY FILA  = el indicador es INFORMATIVO. Se muestra, no se juzga.
--   HAY FILA     = el indicador EVALÚA.
--
-- Y la cascada que la Jefatura eligió el 29-dic-2026 («equipo, con excepciones»):
--
--   meta de la persona  →  meta de su equipo  →  sin meta (no se juzga)
--
-- Es la misma forma que ya tiene la participación (mig 0151), y eso no es casualidad: quien
-- entendió una entiende la otra.
CREATE TABLE IF NOT EXISTS cxc_meta_vendedor (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id   uuid NOT NULL REFERENCES empresa(id),
    indicador_id uuid NOT NULL REFERENCES cxc_indicador_vendedor(id) ON DELETE CASCADE,

    -- EXACTAMENTE UNO DE LOS DOS. Una fila con los dos sería una meta que no se sabe a quién
    -- se le exige; una con ninguno, una meta de nadie.
    categoria_id uuid REFERENCES cxc_categoria_vendedor(id) ON DELETE CASCADE,
    vendedor_id  uuid REFERENCES cxc_vendedor(id) ON DELETE CASCADE,

    -- El valor va SIEMPRE en la unidad natural del indicador y en términos MENSUALES cuando la
    -- magnitud se acumula (ventas, plata). Escalar al período que se mire es trabajo del motor
    -- —MesesDelPeriodo, mig 0150— y no de quien escribe la casilla: ese reparto ya se equivocó
    -- una vez en presupuesto («658 % SE PASÓ») y no se repite acá.
    valor numeric(14,2) NOT NULL,

    creado_en      timestamptz NOT NULL DEFAULT now(),
    actualizado_en timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT cxc_meta_vendedor_a_quien_ck
        CHECK (num_nonnulls(categoria_id, vendedor_id) = 1),
    CONSTRAINT cxc_meta_vendedor_valor_ck
        CHECK (valor >= 0)
);

-- Una sola meta por indicador y por destinatario: sin esto, dos filas distintas para el mismo
-- equipo harían que la cifra dependiera del orden en que se leyeran.
CREATE UNIQUE INDEX IF NOT EXISTS uq_cxc_meta_vendedor_categoria
    ON cxc_meta_vendedor (indicador_id, categoria_id) WHERE categoria_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS uq_cxc_meta_vendedor_vendedor
    ON cxc_meta_vendedor (indicador_id, vendedor_id) WHERE vendedor_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_cxc_meta_vendedor_empresa
    ON cxc_meta_vendedor (empresa_id);

-- ── 4. LOS TRES DE FÁBRICA ────────────────────────────────────────────────────────────────
--
-- Son los mismos tres que la mig 0150 puso como columnas, con el mismo nombre y el mismo
-- sentido. Nacen ACTIVOS porque ya existían: apagarlos acá cambiaría en silencio lo que la
-- empresa ve hoy.
INSERT INTO cxc_indicador_vendedor (empresa_id, clave, nombre, descripcion, magnitud, direccion, orden, de_fabrica)
SELECT e.id, i.clave, i.nombre, i.descripcion, i.magnitud, i.direccion, i.orden, true
FROM empresa e
CROSS JOIN (VALUES
    ('ventas_mes', 'Ventas / mes',
     'Cuántos contratos coloca al mes.',
     'colocados', 'MAS_ES_MEJOR', 1),
    ('cuota_mes', 'Cuota / mes',
     'Cuánta cuota coloca al mes, sumando la de todos sus contratos nuevos.',
     'cuota_colocada', 'MAS_ES_MEJOR', 2),
    ('efectividad', 'Efectividad',
     'Qué porcentaje de lo que coloca arranca a pagar. Los contratos que siguen dentro de su plazo de arranque no cuentan como fracaso.',
     'pct_arranque', 'MAS_ES_MEJOR', 3)
) AS i(clave, nombre, descripcion, magnitud, direccion, orden)
ON CONFLICT (empresa_id, clave) DO NOTHING;

-- ── 5. LAS METAS QUE YA ESTABAN DECLARADAS ────────────────────────────────────────────────
--
-- Se mudan de columna a fila. Si alguien ya había declarado «40 ventas al mes» para Premium,
-- esa decisión sobrevive intacta: lo que cambia es dónde vive, no lo que dice.
INSERT INTO cxc_meta_vendedor (empresa_id, indicador_id, categoria_id, valor)
SELECT c.empresa_id, i.id, c.id, c.meta_ventas_mes
  FROM cxc_categoria_vendedor c
  JOIN cxc_indicador_vendedor i ON i.empresa_id = c.empresa_id AND i.clave = 'ventas_mes'
 WHERE c.meta_ventas_mes IS NOT NULL
ON CONFLICT DO NOTHING;

INSERT INTO cxc_meta_vendedor (empresa_id, indicador_id, categoria_id, valor)
SELECT c.empresa_id, i.id, c.id, c.meta_cuota_mes
  FROM cxc_categoria_vendedor c
  JOIN cxc_indicador_vendedor i ON i.empresa_id = c.empresa_id AND i.clave = 'cuota_mes'
 WHERE c.meta_cuota_mes IS NOT NULL
ON CONFLICT DO NOTHING;

INSERT INTO cxc_meta_vendedor (empresa_id, indicador_id, categoria_id, valor)
SELECT c.empresa_id, i.id, c.id, c.meta_efectividad_pct
  FROM cxc_categoria_vendedor c
  JOIN cxc_indicador_vendedor i ON i.empresa_id = c.empresa_id AND i.clave = 'efectividad'
 WHERE c.meta_efectividad_pct IS NOT NULL
ON CONFLICT DO NOTHING;

-- Y se van las columnas. NO se dejan «por si acaso»: una meta que vive en dos sitios es una
-- meta que puede decir dos cosas distintas, y el día que alguien escriba en la vieja nadie
-- sabrá cuál es la que paga. El `down` las reconstruye desde las filas.
ALTER TABLE cxc_categoria_vendedor
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_efectividad_ck,
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_ventas_ck,
    DROP CONSTRAINT IF EXISTS cxc_categoria_vendedor_cuota_ck;

ALTER TABLE cxc_categoria_vendedor
    DROP COLUMN IF EXISTS meta_ventas_mes,
    DROP COLUMN IF EXISTS meta_cuota_mes,
    DROP COLUMN IF EXISTS meta_efectividad_pct;
