-- Reversa de la 0143 (version parcial): solo revierte el CHECK de tipo a su estado anterior.
-- No hay datos que deshacer (la up no cambia datos).
ALTER TABLE documento_cxp DROP CONSTRAINT IF EXISTS documento_cxp_tipo_check;
ALTER TABLE documento_cxp ADD CONSTRAINT documento_cxp_tipo_check
    CHECK (tipo = ANY (ARRAY['CXP', 'ANTICIPO', 'VIATICOS', 'REINTEGRO', 'INTERNO', 'NOTA_CREDITO']));
