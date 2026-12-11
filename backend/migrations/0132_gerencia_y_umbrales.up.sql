-- 0130 · La gerencia: el nivel con el que lee la Gerencia General, y los umbrales de aviso.
--
-- ── POR QUÉ ESTA TABLA EXISTE ───────────────────────────────────────────────────────────────
--
-- El control de presupuesto se construyó sobre `departamento`, que es con lo que trabaja quien
-- clasifica: Logística, Mercadeo, Tecnología, Servicio / Sala. Son 14 y son los correctos para
-- atribuir una factura.
--
-- Pero la Gerencia General no lee por departamento. Lee por GERENCIA: Operacional, Ventas,
-- Financiero, Organizacional, Sucursales, Cobro, Contabilidad, Gerencia General. Son 8, y no
-- son los mismos nombres ni la misma cantidad: una gerencia agrupa varios departamentos.
--
-- Por eso la gerencia va ARRIBA y no en lugar del departamento. Renombrar los departamentos
-- habría obligado a remapear lo ya clasificado en nueve tablas —facturas de CxP, empleados,
-- fondos de caja chica, validadores, responsabilidades— y habría dejado al que clasifica sin
-- el nivel con el que realmente trabaja. Acá cada quien lee en su propio nivel y los dos miran
-- el mismo gasto.
--
-- `departamento.gerencia_id` queda OPCIONAL a propósito: un departamento recién creado todavía
-- no tiene gerencia, y lo que no está atribuido tiene que poder verse como tal —igual que el
-- gasto sin departamento— en vez de desaparecer de la lectura del GG.

CREATE TABLE gerencia (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid NOT NULL REFERENCES empresa(id),

    nombre text NOT NULL CHECK (btrim(nombre) <> ''),
    codigo text,

    -- El orden con que se listan en la pantalla del GG. No es alfabético: la Gerencia General
    -- va primero y las de apoyo al final, como en el papel con el que ya se trabaja.
    orden  integer NOT NULL DEFAULT 0,
    activo boolean NOT NULL DEFAULT true,

    creado_en      timestamptz NOT NULL DEFAULT now(),
    actualizado_en timestamptz NOT NULL DEFAULT now(),

    -- Dos gerencias con el mismo nombre en una empresa harían ambigua la lectura consolidada.
    UNIQUE (empresa_id, nombre)
);

CREATE INDEX ix_gerencia_empresa ON gerencia (empresa_id);

COMMENT ON TABLE gerencia IS
    'El nivel con el que lee la Gerencia General. Agrupa departamentos: una gerencia tiene varios, un departamento pertenece a una sola (o a ninguna, mientras no se le asigne).';

ALTER TABLE departamento
    ADD COLUMN gerencia_id uuid REFERENCES gerencia(id);

CREATE INDEX ix_departamento_gerencia ON departamento (gerencia_id);

COMMENT ON COLUMN departamento.gerencia_id IS
    'A qué gerencia sube este departamento. NULL = todavía sin atribuir: se lee aparte, no se esconde.';

-- ── Los umbrales ────────────────────────────────────────────────────────────────────────────
--
-- Hasta ahora el umbral de aviso era un campo de pantalla con 90 % escrito en el código: cada
-- quien lo movía, se perdía al salir, y dos personas miraban la misma empresa con criterios
-- distintos sin saberlo. Un umbral que no se guarda no es una política, es una preferencia.
--
-- Son DOS, porque son dos conversaciones distintas: el de AVISO es «vigilá esto», y el CRÍTICO
-- es «esto hay que detenerlo». El sistema no bloquea nada —se decidió que solo avise—, así que
-- el crítico no impide aprobar ni pagar: marca el área en rojo en las dos pantallas.
CREATE TABLE politica_presupuesto (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid NOT NULL REFERENCES empresa(id),

    umbral_aviso   numeric(5,2) NOT NULL DEFAULT 80  CHECK (umbral_aviso   > 0 AND umbral_aviso   <= 1000),
    umbral_critico numeric(5,2) NOT NULL DEFAULT 100 CHECK (umbral_critico > 0 AND umbral_critico <= 1000),

    nota text NOT NULL DEFAULT '',

    actualizado_por uuid REFERENCES usuario(id),
    actualizado_en  timestamptz NOT NULL DEFAULT now(),
    creado_en       timestamptz NOT NULL DEFAULT now(),

    -- Avisar DESPUÉS de dar por perdida el área no sirve de nada: el aviso tiene que llegar
    -- antes que el crítico. La base lo sostiene para que ninguna pantalla pueda invertirlos.
    CHECK (umbral_aviso <= umbral_critico),

    -- Una política por empresa: es la regla de la casa, no la preferencia de quien mira.
    UNIQUE (empresa_id)
);

CREATE INDEX ix_politica_presupuesto_empresa ON politica_presupuesto (empresa_id);

COMMENT ON TABLE politica_presupuesto IS
    'A qué porcentaje del presupuesto se avisa y a cuál se marca como crítico. Una por empresa: la fija Finanzas o la Gerencia General y rige para todas las áreas.';

-- ── Los permisos ────────────────────────────────────────────────────────────────────────────
INSERT INTO permiso (codigo, modulo, nombre, descripcion) VALUES
    ('bancos.gerencias',
     'Bancos',
     'Administrar gerencias',
     'Crear gerencias y decidir qué departamentos sube cada una. Cambia cómo se agrupa el gasto en la lectura de la Gerencia General.'),
    ('bancos.politica_presupuesto',
     'Bancos',
     'Fijar los umbrales de presupuesto',
     'Definir a qué porcentaje del presupuesto consumido se avisa y a cuál se marca como crítico. Rige para todas las áreas de la empresa.')
ON CONFLICT (codigo) DO NOTHING;

-- Quien ya define presupuestos define las gerencias y los umbrales: es la misma decisión.
INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id)
SELECT DISTINCT rp.empresa_id, rp.rol_id, p.id
FROM rol_permiso rp
JOIN permiso base ON base.id = rp.permiso_id AND base.codigo = 'bancos.ajustes'
CROSS JOIN permiso p
WHERE p.codigo IN ('bancos.gerencias', 'bancos.politica_presupuesto')
ON CONFLICT DO NOTHING;
