-- La fecha en que el banco debitó el corte (19-nov-2026).
--
-- ── EL PROBLEMA ─────────────────────────────────────────────────────────────────────────────
--
-- El sistema no guardaba en qué fecha salió la plata. Medido el 19-nov-2026: los 68 documentos
-- pagados estaban en 22 lotes, los 22 en estado ABIERTO y con `cerrado_en` vacío. La única fecha
-- disponible era `fecha_corte` —para cuándo se PROGRAMÓ pagar—, y la pantalla de Recepción tenía
-- que rotularla «corte del …» en vez de «pagada el …», que es lo que de verdad se necesita para
-- responderle a un proveedor.
--
-- ── POR QUÉ UNA COLUMNA Y NO `cerrado_en` ───────────────────────────────────────────────────
--
-- `cerrado_en` es CUÁNDO SE REGISTRÓ el cierre en el sistema, y eso casi nunca cae el mismo día:
-- el banco aplica el viernes y alguien cierra el lunes. Usarla como fecha de pago metería dos o
-- tres días de error en cada factura, de forma invisible. `fecha_pago` la confirma quien cierra,
-- con el día de hoy propuesto por defecto: un clic cuando coincide, editable cuando no.
--
-- Es DATE y no timestamp a propósito: lo que el banco informa —y lo que un proveedor pregunta—
-- es el día, no la hora.

ALTER TABLE lote_pago
    ADD COLUMN IF NOT EXISTS fecha_pago date;

COMMENT ON COLUMN lote_pago.fecha_pago IS
    'Día en que el banco debitó el corte. La confirma quien cierra el lote; NULL mientras el lote siga abierto. Distinta de fecha_corte (para cuándo se programó) y de cerrado_en (cuándo se registró el cierre).';

-- Los 22 lotes de hoy quedan en NULL a propósito: nadie sabe hoy en qué fecha se pagaron, y
-- rellenarlos con `fecha_corte` sería inventar el dato que esta migración existe para dejar de
-- inventar. La pantalla sigue mostrando «corte del …» en esos, que es la verdad disponible.
