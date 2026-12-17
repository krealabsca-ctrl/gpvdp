-- Mig 0140 · Dejar constancia de que un grupo repetido ya se miró (16-dic-2026)
--
-- ── POR QUÉ HACE FALTA UNA TABLA ────────────────────────────────────────────────────────────
--
-- La pantalla de repetidos lista grupos de facturas con el MISMO proveedor, monto y fecha. Medido
-- el 16-dic: 137 grupos vivos, 319 documentos, ₡56.424.627,01 de más si se pagaran todos.
--
-- Pero la mayoría NO son errores, y esto es lo que decide el diseño: hay proveedores que facturan
-- así por su forma de trabajar. FUNERALES ROCA ETERNA tiene 85 facturas vivas con solo 4 montos
-- distintos y consecutivos correlativos (001175, 001176, 001177): es tarifa fija, un servicio por
-- factura. Son 13 grupos suyos, todos legítimos.
--
-- Sin un lugar donde anotar «este grupo lo miré y está bien», esos 53 grupos de tarifa fija se
-- quedan en la lista para siempre, la lista no baja nunca y la pantalla deja de mirarse. Es el
-- mismo error que ya se cometió en el arqueo de excepción: proponer de más no es ayudar.
--
-- ── POR QUÉ LA CLAVE LLEVA LA CANTIDAD ──────────────────────────────────────────────────────
--
-- Un grupo se identifica por (empresa, proveedor, monto, moneda, fecha). Si se guardara solo eso,
-- un grupo descartado con 2 facturas seguiría escondido cuando llegue una TERCERA — y esa tercera
-- es justamente la que nadie revisó. Por eso se guarda también cuántas tenía cuando se miró: el
-- descarte solo tapa el grupo mientras no crezca.
--
-- No se usa una lista de ids de documento porque el grupo no es sus documentos: es la coincidencia.

CREATE TABLE IF NOT EXISTS cxp_repetido_revisado (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id     uuid NOT NULL REFERENCES empresa(id),
    proveedor_id   uuid NOT NULL REFERENCES proveedor(id),
    total          numeric(18,2) NOT NULL,
    moneda         text NOT NULL,
    fecha_emision  date NOT NULL,
    -- Cuántos documentos tenía el grupo cuando se revisó (ver arriba).
    documentos     integer NOT NULL CHECK (documentos > 1),
    nota           text,
    revisado_por   uuid NOT NULL REFERENCES usuario(id),
    revisado_en    timestamptz NOT NULL DEFAULT now()
);

-- Un grupo se revisa una vez; volver a revisarlo actualiza la fila (ON CONFLICT en el repositorio).
CREATE UNIQUE INDEX IF NOT EXISTS cxp_repetido_revisado_grupo_uk
    ON cxp_repetido_revisado (empresa_id, proveedor_id, total, moneda, fecha_emision);
