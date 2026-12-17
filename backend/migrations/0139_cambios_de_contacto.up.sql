-- «Datos corregidos»: el último de los diez indicadores de 6.5.
--
-- DECISIÓN DE LA JEFATURA (14-dic): que se mida solo, sin pedirle al cobrador que declare nada.
-- Se descartó la alternativa —que el gestor marque la corrección— justamente porque le agregaba
-- un paso diario.
--
-- LO QUE ESTO MIDE DE VERDAD, Y HAY QUE DECIRLO EN LA PANTALLA: que el teléfono o el correo del
-- contrato CAMBIÓ después de una gestión marcada con dato malo. No que el dato nuevo sirva. Si
-- alguien teclea un número igual de equivocado, cuenta como mérito. La Jefatura eligió sabiendo
-- esto; el rótulo del indicador lo dice para que nadie lo lea como «correcciones verificadas».
--
-- POR QUÉ UNA TABLA Y NO `contrato_cxc.actualizado_en`: esa columna se mueve con CUALQUIER cambio
-- del contrato —el saldo, el gestor, la sede—, así que mediría «el contrato se tocó», no «el dato
-- de contacto cambió», que es otra cosa y mucho más floja. Se registra el cambio puntual.
CREATE TABLE IF NOT EXISTS cxc_cambio_contacto (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id  uuid NOT NULL REFERENCES empresa(id) ON DELETE CASCADE,
    contrato_id uuid NOT NULL REFERENCES contrato_cxc(id) ON DELETE CASCADE,
    campo       text NOT NULL CHECK (campo IN ('telefonos','correos')),
    antes       text NOT NULL DEFAULT '',
    despues     text NOT NULL DEFAULT '',
    cambiado_en timestamptz NOT NULL DEFAULT now()
);

COMMENT ON TABLE cxc_cambio_contacto IS
 'Cuándo cambió el teléfono o el correo de un contrato. Alimenta el indicador «datos corregidos»: '
 'un cambio POSTERIOR a una gestión marcada con dato malo se cuenta como corrección. No verifica '
 'que el dato nuevo sea bueno.';

CREATE INDEX IF NOT EXISTS idx_cxc_cambio_contacto_contrato
    ON cxc_cambio_contacto (empresa_id, contrato_id, cambiado_en);

-- El disparador: solo escribe cuando el valor REALMENTE cambia. `IS DISTINCT FROM` y no `<>`
-- porque con NULL de por medio `<>` no es cierto ni falso, y el cambio se perdería en silencio.
CREATE OR REPLACE FUNCTION cxc_registrar_cambio_contacto() RETURNS trigger AS $$
BEGIN
    IF NEW.telefonos IS DISTINCT FROM OLD.telefonos THEN
        INSERT INTO cxc_cambio_contacto (empresa_id, contrato_id, campo, antes, despues)
        VALUES (NEW.empresa_id, NEW.id, 'telefonos',
                COALESCE(OLD.telefonos,''), COALESCE(NEW.telefonos,''));
    END IF;
    IF NEW.correos IS DISTINCT FROM OLD.correos THEN
        INSERT INTO cxc_cambio_contacto (empresa_id, contrato_id, campo, antes, despues)
        VALUES (NEW.empresa_id, NEW.id, 'correos',
                COALESCE(OLD.correos,''), COALESCE(NEW.correos,''));
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_cxc_cambio_contacto ON contrato_cxc;
CREATE TRIGGER trg_cxc_cambio_contacto
    AFTER UPDATE ON contrato_cxc
    FOR EACH ROW
    WHEN (OLD.telefonos IS DISTINCT FROM NEW.telefonos
       OR OLD.correos   IS DISTINCT FROM NEW.correos)
    EXECUTE FUNCTION cxc_registrar_cambio_contacto();

-- La meta, vacía como las otras. Acá MÁS es mejor: es un piso, no un techo.
INSERT INTO cxc_parametro (empresa_id, clave, valor, descripcion)
SELECT e.id, 'META_DATOS_CORREGIDOS', '',
       'Meta de datos corregidos: % de los datos que el gestor marcó como malos cuyo teléfono o correo cambió después. No verifica que el dato nuevo sirva. Vacío = el indicador se muestra pero no se evalúa.'
  FROM empresa e
 ON CONFLICT (empresa_id, clave) DO NOTHING;
