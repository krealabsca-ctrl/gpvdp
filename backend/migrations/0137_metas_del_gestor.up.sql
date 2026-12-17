-- Las metas de los indicadores del gestor.
--
-- Decisión 8 de la Jefatura: «las metas se configuran por pantalla, no por código». Esto es lo
-- que faltaba de la pregunta C del diagnóstico —«¿qué se le mide al gestor?»—, y se resuelve sin
-- que nadie tenga que decidirlo de antemano:
--
--   META VACÍA  = el indicador es INFORMATIVO (se muestra, no se juzga).
--   META PUESTA = el indicador EVALÚA (se pinta contra su meta).
--
-- Así la «lista de arranque» que faltaba la define Cobranza llenando o vaciando estas tres
-- casillas, no un programador. Nacen VACÍAS a propósito: una meta de cobranza es una decisión de
-- negocio y el ERP no la inventa.
--
-- Van en PORCENTAJE porque no hay tope de cartera (decisión 4): con carteras de 100 y de 10.000
-- contratos, una meta en montos compararía tamaños de cartera, no trabajo.
--
-- Solo se siembran metas de indicadores QUE YA SE CALCULAN. Un parámetro que nadie lee sale
-- bloqueado en la pantalla de Parámetros y no se puede editar, así que sembrarlo antes del
-- cálculo es sembrar una casilla muerta.
INSERT INTO cxc_parametro (empresa_id, clave, valor, descripcion)
SELECT e.id, p.clave, p.valor, p.descripcion
FROM empresa e
CROSS JOIN (VALUES
    ('META_COBERTURA_GESTION', '', 'Meta de cobertura de gestión: % de la cartera vencida que el gestor debe tocar en el período. Vacío = el indicador se muestra pero no se evalúa.'),
    ('META_CUMPLIMIENTO_PROMESAS', '', 'Meta de cumplimiento de promesas: % de lo prometido que debe pagarse. Vacío = el indicador se muestra pero no se evalúa.'),
    ('META_RECUPERADO', '', 'Meta de recuperación: % del vencido de su cartera que debe entrar en el período. Vacío = el indicador se muestra pero no se evalúa.')
) AS p(clave, valor, descripcion)
ON CONFLICT DO NOTHING;
