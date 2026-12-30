-- 0144 · Los recordatorios de las responsabilidades.
--
-- ── EL PROBLEMA ─────────────────────────────────────────────────────────────────────────────
--
-- La pantalla de responsabilidades lo admitía al pie, con todas sus letras: «por ahora esta
-- pantalla hay que abrirla: el sistema todavía no manda avisos por correo». Un calendario que
-- solo sirve si alguien se acuerda de mirarlo no es un calendario, es una lista.
--
-- ── LO QUE PIDIÓ EL USUARIO (17-dic-2026) ───────────────────────────────────────────────────
--
-- Las dos cosas juntas, no una ni la otra:
--
--   · UN RESUMEN SEMANAL con todo lo que le toca a esa persona en el mes. Es el panorama: se lee
--     el lunes y se planifica la semana.
--   · Y AVISOS PUNTUALES: 3 días antes de cada vencimiento, y el día después si sigue sin
--     resolverse. El primero es el recordatorio real; el segundo es el que rescata lo olvidado,
--     que hoy no lo ve nadie hasta fin de mes.
--
-- El vencido escala AL SUPLENTE, que existe justamente para cubrir al titular cuando no está —que
-- es cuando las cosas se olvidan—. Los avisos previos van solo al titular: duplicar correos por
-- algo que todavía va en fecha es la forma más rápida de que la gente los filtre.
--
-- ── POR QUÉ UNA TABLA DE LO ENVIADO ─────────────────────────────────────────────────────────
--
-- El proceso despierta cada 6 horas. Sin esta tabla, el aviso de «vence en 3 días» saldría
-- CUATRO VECES el mismo día, y un sistema que manda el mismo correo cuatro veces se gana que lo
-- manden a spam —y con él, el aviso que sí importaba—. El UNIQUE de abajo ES la idempotencia:
-- no es un registro para consultar, es el candado.
--
-- Y la fila se escribe ANTES de enviar, no después. Es deliberado: si el servidor de correo
-- falla a mitad, el riesgo de duplicar un correo ya entregado es peor que perder un aviso, y el
-- fallo queda escrito en `error` para que alguien lo vea en vez de desaparecer.

CREATE TABLE recordatorio_responsabilidad (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid NOT NULL REFERENCES empresa(id) ON DELETE CASCADE,
    -- SEMANAL: el panorama del lunes. POR_VENCER: faltan 3 días. VENCIDA: venció ayer.
    clase      text NOT NULL CHECK (clase IN ('SEMANAL', 'POR_VENCER', 'VENCIDA')),
    usuario_id uuid NOT NULL REFERENCES usuario(id) ON DELETE CASCADE,
    -- `dia` es el día al que corresponde el aviso, no la hora en que salió: es lo que hace que el
    -- candado funcione aunque el proceso despierte cuatro veces.
    dia        date NOT NULL,
    cuantas    integer NOT NULL DEFAULT 0,
    -- Vacío = salió bien. Con texto = se intentó y falló; ese día ya no se reintenta.
    error      text NOT NULL DEFAULT '',
    enviado_en timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT uq_recordatorio_del_dia UNIQUE (empresa_id, clase, usuario_id, dia)
);

CREATE INDEX idx_recordatorio_empresa_dia ON recordatorio_responsabilidad (empresa_id, dia DESC);

-- ── El interruptor ──────────────────────────────────────────────────────────────────────────
--
-- Nace APAGADO en toda empresa, y no es por prudencia genérica: hoy `correo_saliente` está vacía
-- en esta instalación y el correo caería al buzón global del proceso. Encenderlo sin que nadie lo
-- haya decidido significaría mandar correos reales a nombre de la empresa desde una dirección que
-- nadie eligió. Se enciende desde la pantalla, cuando el correo esté configurado y revisado.

INSERT INTO cxp_parametro (empresa_id, clave, valor, descripcion)
SELECT e.id, 'RECORDATORIOS_RESPONSABILIDADES', 'false',
       'Si el sistema manda por correo el resumen semanal y los avisos de 3 días antes y del día después de vencer. Nace apagado: enciéndalo cuando el correo saliente esté configurado y probado.'
FROM empresa e
ON CONFLICT (empresa_id, clave) DO NOTHING;
