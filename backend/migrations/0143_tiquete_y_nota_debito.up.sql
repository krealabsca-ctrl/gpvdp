-- Mig 0143 (dev 0141) · Tiquete (04) y nota de debito (02).
--
-- PARCIALMENTE NEUTRALIZADA por decision del usuario (17-dic-2026): se conserva SOLO el cambio de
-- estructura (ampliar el CHECK de tipo para admitir TIQUETE y NOTA_DEBITO), porque el sistema lo
-- necesita para tipificar bien los documentos NUEVOS de ahora en adelante. Los dos UPDATE que
-- reclasificaban y bloqueaban los documentos YA CARGADOS NO se aplican: el usuario pidio no tocar
-- la data cargada y revisar esos documentos a mano.
--
-- La lista de los documentos afectados en produccion al 17-dic y el SQL exacto para aplicar la
-- correccion mas adelante, si se decide, quedaron guardados en:
--   Documents\Apps viejas de Claude\GPVDP_correcciones_pendientes\

ALTER TABLE documento_cxp DROP CONSTRAINT IF EXISTS documento_cxp_tipo_check;
ALTER TABLE documento_cxp ADD CONSTRAINT documento_cxp_tipo_check
    CHECK (tipo = ANY (ARRAY['CXP', 'ANTICIPO', 'VIATICOS', 'REINTEGRO', 'INTERNO',
                             'NOTA_CREDITO', 'TIQUETE', 'NOTA_DEBITO']));

-- (Omitidos a proposito: los UPDATE documento_cxp que ponian tipo='TIQUETE' + bloqueo, y
--  tipo='NOTA_DEBITO', sobre los documentos existentes con codigo 04 y 02 en la clave.)
