-- Revierte la marca por empresa. Borra los logotipos cargados: no hay otra copia, así que
-- conviene respaldar antes de bajar esta migración.

ALTER TABLE empresa DROP CONSTRAINT IF EXISTS empresa_logo_completo_check;
ALTER TABLE empresa DROP CONSTRAINT IF EXISTS empresa_color_marca_check;

ALTER TABLE empresa
    DROP COLUMN IF EXISTS marca_actualizada_en,
    DROP COLUMN IF EXISTS logo_nombre,
    DROP COLUMN IF EXISTS logo_tipo,
    DROP COLUMN IF EXISTS logo,
    DROP COLUMN IF EXISTS color_marca;
