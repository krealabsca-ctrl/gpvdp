-- EL VENDEDOR DEL CONTRATO: la puerta para el dato que el reporte maestro ya trae.
--
-- Hasta hoy ningún contrato guardaba quién lo vendió. La comisión por plan y canal existe desde
-- hace rato en Calculadora de precios, pero no hay forma de decir qué cartera colocó cada
-- vendedor, así que no se puede medir si lo que vende se paga.
--
-- La Jefatura avisó el 23-dic-2026 que el reporte maestro ya trae la columna y va a mandarlo
-- actualizado. Esta migración deja la puerta abierta para que ese archivo entre: cuando llegue,
-- el vendedor se lee como se lee el gestor desde la mig 0131, sin tocar nada más.
--
-- ES EL MISMO PATRÓN QUE EL GESTOR, a propósito:
--   · `vendedor_origen` guarda lo que dice el archivo, tal cual, aunque no se reconozca. Un
--     nombre que el catálogo no tiene no se pierde: queda escrito y se ve.
--   · `vendedor_id` apunta al catálogo, que se llena solo con los nombres del archivo.
-- Esa separación es la que permitió, con el gestor, reasignar cartera sin que la siguiente
-- importación pisara lo asignado a mano.
--
-- QUÉ NO HACE: no mide nada todavía. Qué se le exige a un vendedor —si la calidad de lo que
-- coloca, su volumen, o las dos— es una decisión de la Jefatura que aún no está tomada, y una
-- meta que se pueda poner sin que nadie la lea es peor que no tenerla.

CREATE TABLE IF NOT EXISTS cxc_vendedor (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id     uuid NOT NULL REFERENCES empresa(id),
    nombre         text NOT NULL,
    activo         boolean NOT NULL DEFAULT true,
    creado_en      timestamptz NOT NULL DEFAULT now(),
    actualizado_en timestamptz NOT NULL DEFAULT now(),
    UNIQUE (empresa_id, nombre)
);

ALTER TABLE contrato_cxc
    ADD COLUMN IF NOT EXISTS vendedor_origen text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS vendedor_id uuid REFERENCES cxc_vendedor(id);

CREATE INDEX IF NOT EXISTS idx_contrato_cxc_vendedor
    ON contrato_cxc (empresa_id, vendedor_id);

-- Parcial: la inmensa mayoría de los contratos no traerá vendedor hasta que llegue el archivo
-- nuevo, y un índice sobre miles de cadenas vacías no sirve para buscar a nadie.
CREATE INDEX IF NOT EXISTS idx_contrato_cxc_vendedor_origen
    ON contrato_cxc (empresa_id, vendedor_origen)
    WHERE vendedor_origen <> '';
