DROP TRIGGER IF EXISTS trg_cxc_cambio_contacto ON contrato_cxc;
DROP FUNCTION IF EXISTS cxc_registrar_cambio_contacto();
DROP TABLE IF EXISTS cxc_cambio_contacto;
DELETE FROM cxc_parametro WHERE clave = 'META_DATOS_CORREGIDOS';
