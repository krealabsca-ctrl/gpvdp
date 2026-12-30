-- LA HUELLA DE LAS REAPERTURAS (17 de diciembre de 2026).
--
-- EL PROBLEMA, MEDIDO EN EL CÓDIGO. Reabrir un mes ya existía y ya exigía motivo escrito, pero ese
-- motivo era IMPOSIBLE DE LEER:
--   1. `ReabrirPeriodo` hacía `motivo=$3`, o sea que PISABA el motivo anterior. Reabrir un mes que
--      estaba en «no aplica» borraba la explicación de por qué no aplicaba, y reabrir dos veces
--      dejaba solo el último texto.
--   2. La pantalla solo muestra `motivo` cuando el estado es NO_APLICA — y un mes reabierto queda
--      PENDIENTE. Así que el texto se guardaba y no se mostraba en ninguna parte.
--   3. `auditoria_evento` registra la ACCIÓN (REABRIR_PERIODO) con su usuario, pero `Registrar`
--      manda entidad/id/acción/usuario y NUNCA el texto del motivo.
-- El diálogo le promete a la persona «queda registrado quién lo reabrió Y POR QUÉ». El quién era
-- cierto; el porqué no lo podía leer nadie.
--
-- Y UN MES REABIERTO SE VEÍA IDÉNTICO A UNO QUE NUNCA SE CERRÓ: no había forma de mirar el mes y
-- saber que ahí hubo un ida y vuelta. Es el mismo defecto que ya se corrigió en Bancos, donde un
-- movimiento revertido se veía igual que uno vivo.
--
-- LA FORMA. Una línea por cada vez que el mes cambió de manos, que no se pisa ni se borra: es como
-- se corrige un movimiento en una contabilidad —se agrega un asiento, no se altera el anterior— y
-- es lo que recomienda la práctica de tesorería para una reversión.
--
-- POR QUÉ NO ALCANZABA CON COLUMNAS EN `responsabilidad_periodo` (`reabierto_por`, `reabierto_en`,
-- `motivo_reapertura`): guardarían solo la ÚLTIMA vez. Un mes que se cerró, se reabrió, se volvió a
-- cerrar y se volvió a reabrir es exactamente el caso donde hace falta ver la secuencia completa.

CREATE TABLE responsabilidad_periodo_bitacora (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  empresa_id uuid NOT NULL REFERENCES empresa(id) ON DELETE CASCADE,
  periodo_id uuid NOT NULL REFERENCES responsabilidad_periodo(id) ON DELETE CASCADE,

  -- Qué pasó. Se guardan las TRES, no solo la reapertura: una reapertura sin el cierre que la
  -- precede no se entiende, y es justo lo que alguien va a querer leer («¿con qué se había
  -- cerrado esto que ahora dice pendiente?»).
  accion text NOT NULL CHECK (accion IN ('CUMPLIDA','NO_APLICA','REABIERTA')),

  -- Con qué se había cerrado, copiado acá a propósito: la fila del período lo borra al reabrir, y
  -- si esto fuera una referencia la línea quedaría muda justo cuando hace falta.
  cumplida_con text CHECK (cumplida_con IN ('FACTURA','MOVIMIENTO','ACUSE')),

  motivo text NOT NULL DEFAULT '',

  usuario_id uuid REFERENCES usuario(id),
  ts         timestamptz NOT NULL DEFAULT now(),

  -- Reabrir sin decir por qué es el botón de tapar un error en silencio. El service ya lo frena;
  -- acá queda garantizado aunque mañana lo llame otro camino.
  CONSTRAINT bitacora_reapertura_con_motivo
    CHECK (accion <> 'REABIERTA' OR btrim(motivo) <> ''),
  -- Y al revés: una reapertura no arrastra la prueba de nada, porque justamente la quita.
  CONSTRAINT bitacora_reapertura_sin_prueba
    CHECK (accion <> 'REABIERTA' OR cumplida_con IS NULL)
);

-- El orden de lectura es siempre el mismo: la historia de UN período, de lo más nuevo a lo más
-- viejo. Y el conteo de reaperturas que marca la fila sale de este mismo índice.
CREATE INDEX idx_bitacora_periodo ON responsabilidad_periodo_bitacora (periodo_id, ts DESC);
CREATE INDEX idx_bitacora_empresa ON responsabilidad_periodo_bitacora (empresa_id, ts DESC);

-- NOTA SOBRE EL PASADO: nace vacía a propósito. Los cierres anteriores a hoy no se pueden
-- reconstruir —su motivo nunca se guardó en ninguna parte legible—, e inventarles una línea sería
-- escribir un historial que nadie vivió. Lo de antes queda como está; lo de acá en adelante, con
-- su huella.
