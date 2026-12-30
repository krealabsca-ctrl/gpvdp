-- Comisión del gestor de cobros: un % de lo que recuperó.
--
-- Confirmado por la Jefatura el 28-dic-2026 al pedir «el cuadro de cuánto le corresponde pagar
-- a cada vendedor y gestor». Hasta hoy el gestor tenía 7 metas (migración 0135) pero ninguna
-- forma de convertirlas en plata: se medía su trabajo y no se calculaba su pago.
--
-- NACE VACÍO A PROPÓSITO, como las metas. Un porcentaje inventado por omisión produciría una
-- planilla con cifras que nadie declaró y que alguien podría pagar.
INSERT INTO cxc_parametro (empresa_id, clave, valor, descripcion)
SELECT e.id, p.clave, p.valor, p.descripcion
FROM empresa e
CROSS JOIN (VALUES
    ('COMISION_GESTOR_PCT', '', 'Comisión del gestor de cobros: % de lo que entró en el período en los contratos de su cartera. Vacío = no se calcula comisión de gestores.'),
    -- Los días en que se paga la comisión. En Coopeprofa son el 8 y el 22; en las demás
    -- empresas del grupo es una vez al mes. Se guarda como lista separada por comas para que
    -- la pantalla ofrezca los cortes correctos sin que nadie los escriba a mano cada vez.
    ('DIAS_PAGO_COMISION', '', 'Días del mes en que se pagan comisiones, separados por coma (ejemplo: 8,22). Vacío = una vez al mes.')
) AS p(clave, valor, descripcion)
ON CONFLICT DO NOTHING;
