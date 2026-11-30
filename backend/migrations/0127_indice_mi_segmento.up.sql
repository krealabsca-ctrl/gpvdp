-- Indice para acelerar "Mi segmento" / resumen de cuentas por clasificacion.
-- La consulta filtra movimiento_bancario por (empresa_id, clasificacion_id) sobre
-- filas incluidas y devuelve cuenta_bancaria_id; sin este indice hacia un seq scan
-- de ~190k filas. Indice parcial (solo incluido) y cubriendo cuenta_bancaria_id.
CREATE INDEX IF NOT EXISTS idx_mov_clasif
  ON movimiento_bancario (empresa_id, clasificacion_id, cuenta_bancaria_id)
  WHERE incluido;
