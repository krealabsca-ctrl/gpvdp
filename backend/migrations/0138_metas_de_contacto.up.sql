-- Metas de los tres indicadores de 6.5 que pasaron a calcularse: contactos efectivos, promesas
-- obtenidas y cartera sin gestionar.
--
-- Nacen VACÍAS, como las de la migración 0135: una meta de cobranza es una decisión de negocio y
-- el sistema no la inventa. Vacío = el indicador se muestra y no se juzga.
--
-- OJO CON LA DIRECCIÓN, que no es la misma en las tres. En contactos y promesas, MÁS ES MEJOR:
-- la meta es un piso y se cumple al alcanzarla. En cartera sin gestionar, MENOS ES MEJOR: la meta
-- es un TECHO, lo máximo que la Jefatura tolera de cartera abandonada, y se incumple al pasarse.
-- Pintar un techo como si fuera un piso diría «excelente» justo cuando se abandonó más cartera,
-- así que la dirección va declarada con el indicador y no se deduce del número.
INSERT INTO cxc_parametro (empresa_id, clave, valor, descripcion)
SELECT e.id, v.clave, '', v.descripcion
  FROM empresa e
 CROSS JOIN (VALUES
    ('META_CONTACTOS_EFECTIVOS',
     'Meta de contactos efectivos: % de los intentos del gestor que debe llegar a la persona. Vacío = el indicador se muestra pero no se evalúa.'),
    ('META_PROMESAS_OBTENIDAS',
     'Meta de promesas obtenidas: % de sus contactos efectivos que debe terminar en compromiso. Vacío = el indicador se muestra pero no se evalúa.'),
    ('META_SIN_GESTIONAR',
     'Techo de cartera sin gestionar: % MÁXIMO de su cartera vencida que puede quedar sin tocar. Acá menos es mejor: pasarse de este número es lo que incumple. Vacío = el indicador se muestra pero no se evalúa.')
 ) AS v(clave, descripcion)
 ON CONFLICT (empresa_id, clave) DO NOTHING;
