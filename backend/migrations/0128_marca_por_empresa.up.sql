-- Marca por empresa: color y logotipo, configurables (18-nov-2026).
--
-- ── QUÉ ESTABA MAL ──────────────────────────────────────────────────────────────────────────
--
-- El «tema por empresa» existía desde julio pero decidía el color leyendo el NOMBRE de la
-- empresa en el frontend: `if (nombre.includes("coopeprofa")) → azul`. Tres colores escritos a
-- mano en `index.css` para tres empresas conocidas, y una empresa nueva caía al verde de Valle
-- de Paz. El logotipo era un SVG dibujado en código, el mismo para las tres.
--
-- Agregar una empresa con su marca exigía un programador. Ahora la marca es un dato de la
-- empresa y se administra desde la pantalla.
--
-- ── POR QUÉ EL LOGO VA EN LA BASE Y NO EN DISCO ─────────────────────────────────────────────
--
-- Es lo que ya hace el sistema con todo archivo que guarda: `comprobante_pago.contenido`,
-- `cxp_recepcion.pdf`, `importacion.archivo`. Ponerlo en disco agregaría un volumen que respaldar
-- aparte, y el respaldo de la base dejaría de ser suficiente para reinstalar — que es justamente
-- lo que el instalador promete. El tamaño se acota en el servidor (512 KB).
--
-- ── UN SOLO COLOR ───────────────────────────────────────────────────────────────────────────
--
-- Se guarda UN color de marca. La variante para modo oscuro y el color del texto encima se
-- derivan en el frontend según la luminancia: así nadie puede dejar un botón ilegible eligiendo
-- un amarillo claro, que es lo que pasa cuando se piden tres colores y se confía en que quien los
-- carga entienda de contraste.

ALTER TABLE empresa
    -- Hex «#RRGGBB». NULL = sin marca propia: usa el verde del grupo.
    ADD COLUMN IF NOT EXISTS color_marca text,
    ADD COLUMN IF NOT EXISTS logo        bytea,
    -- Tipo MIME del logo. Viaja porque la respuesta tiene que declararlo y adivinarlo por los
    -- bytes es exactamente lo que `X-Content-Type-Options: nosniff` existe para impedir.
    ADD COLUMN IF NOT EXISTS logo_tipo   text,
    ADD COLUMN IF NOT EXISTS logo_nombre text,
    ADD COLUMN IF NOT EXISTS marca_actualizada_en timestamptz;

-- El color se valida acá además de en el servidor: una fila escrita a mano con «verde» en vez de
-- «#0F6E4E» rompería el estilo de toda la aplicación, y el error aparecería en el navegador de
-- otra persona, lejos de quien lo escribió.
ALTER TABLE empresa
    DROP CONSTRAINT IF EXISTS empresa_color_marca_check;
ALTER TABLE empresa
    ADD CONSTRAINT empresa_color_marca_check
    CHECK (color_marca IS NULL OR color_marca ~ '^#[0-9A-Fa-f]{6}$');

-- Logo y tipo van juntos o no van: unos bytes sin su MIME no se pueden servir, y un MIME sin
-- bytes haría creer a la pantalla que hay logo cuando no lo hay.
ALTER TABLE empresa
    DROP CONSTRAINT IF EXISTS empresa_logo_completo_check;
ALTER TABLE empresa
    ADD CONSTRAINT empresa_logo_completo_check
    CHECK ((logo IS NULL AND logo_tipo IS NULL) OR (logo IS NOT NULL AND logo_tipo IS NOT NULL));

COMMENT ON COLUMN empresa.color_marca IS
    'Color de marca «#RRGGBB». NULL = usa el verde del grupo. La variante oscura y el color del texto encima se derivan.';
COMMENT ON COLUMN empresa.logo IS
    'Logotipo de la empresa. Reemplaza la insignia del grupo en la barra y el selector; el nombre se mantiene al lado.';
