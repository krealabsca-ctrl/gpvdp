-- 0132 · La cartera se reparte por PERSONA, no solo por sede.
--
-- DE DÓNDE SALE. La mig 0131 guardó el nombre del gestor que trae el archivo, pero un nombre no
-- reparte trabajo: sigue sin haber «mi cartera» ni forma de medir a nadie. Hoy la cola de cobro
-- solo recorta por SEDE (`cxc_usuario_sede`), y esa tabla está VACÍA —0 filas, medido el
-- 11-dic-2026—, así que en los hechos todos ven todo.
--
-- POR QUÉ UN CATÁLOGO Y NO EL USUARIO DIRECTO. Medido el mismo día: Coopeprofa tiene UN solo
-- usuario en el ERP (el administrador) y la cartera son 12.231 contratos. Los gestores no tienen
-- cuenta. Si la asignación apuntara directo a `usuario`, no habría a quién asignarle nada hasta
-- crear una cuenta por gestor, y la pantalla nacería inservible.
--
-- Por eso el gestor es un CATÁLOGO, como la sede o la asociación: se puede repartir y medir desde
-- el primer día aunque nadie tenga cuenta. `usuario_id` es OPCIONAL y es el puente: el día que esa
-- persona reciba su usuario, se le pega acá y «mi cartera» le funciona sin mover un contrato.
CREATE TABLE IF NOT EXISTS cxc_gestor (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid NOT NULL REFERENCES empresa(id) ON DELETE CASCADE,
    -- El nombre como lo escribe el negocio; también es por donde empata el archivo.
    nombre     text NOT NULL,
    -- OPCIONAL a propósito: un gestor puede existir sin cuenta en el sistema. Cuando la tiene,
    -- este vínculo es lo que hace que «mi cartera» muestre lo suyo.
    --
    -- ON DELETE SET NULL y no CASCADE: dar de baja al usuario NO puede borrar al gestor ni soltar
    -- su cartera. El contrato sigue asignado y el supervisor decide a quién pasa.
    usuario_id uuid REFERENCES usuario(id) ON DELETE SET NULL,
    activo     boolean NOT NULL DEFAULT true,
    creado_en      timestamptz NOT NULL DEFAULT now(),
    actualizado_en timestamptz NOT NULL DEFAULT now(),
    UNIQUE (empresa_id, nombre)
);

COMMENT ON TABLE cxc_gestor IS
  'Quiénes cobran la cartera. Catálogo por empresa, como cxc_sede: el archivo lo alimenta con la '
  'columna «Gestor» y el supervisor lo corrige. usuario_id es opcional; sin él el gestor igual '
  'recibe cartera, pero no puede entrar a verla.';

-- UN USUARIO ES UN SOLO GESTOR. Sin esto, dos gestores podrían apuntar a la misma persona y «mi
-- cartera» mostraría dos carteras pegadas sin que nadie entienda por qué.
CREATE UNIQUE INDEX IF NOT EXISTS idx_cxc_gestor_usuario
    ON cxc_gestor (empresa_id, usuario_id)
    WHERE usuario_id IS NOT NULL;

ALTER TABLE contrato_cxc
    ADD COLUMN IF NOT EXISTS gestor_id uuid REFERENCES cxc_gestor(id) ON DELETE SET NULL,
    -- QUIÉN LO ASIGNÓ ES LO QUE DECIDE SI EL ARCHIVO PUEDE PISARLO.
    --
    -- Decisión de la Jefatura: la reasignación la hace el supervisor y el archivo no la pisa.
    -- Con esta columna la regla se cumple sola: si hay alguien acá, la importación NO toca el
    -- gestor de ese contrato; si está vacía, el archivo manda. No hace falta una bandera aparte
    -- que alguien pueda olvidar de poner.
    ADD COLUMN IF NOT EXISTS gestor_asignado_por uuid REFERENCES usuario(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS gestor_asignado_en  timestamptz;

COMMENT ON COLUMN contrato_cxc.gestor_id IS
  'A quién le toca cobrar este contrato. NULL = sin asignar, que es la lista de trabajo del '
  'supervisor. Lo llena la importación desde gestor_origen, o una persona desde la pantalla.';
COMMENT ON COLUMN contrato_cxc.gestor_asignado_por IS
  'Quién lo asignó A MANO. Si tiene valor, la importación ya no cambia el gestor de este '
  'contrato: lo decidió una persona y el archivo no manda sobre eso.';

-- «Mi cartera» y el reparto por gestor recorren esto en cada pantalla de la cola.
CREATE INDEX IF NOT EXISTS idx_contrato_cxc_gestor
    ON contrato_cxc (empresa_id, gestor_id);
