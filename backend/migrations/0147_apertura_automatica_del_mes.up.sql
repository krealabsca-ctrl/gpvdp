-- 0145 · Que el mes se abra solo.
--
-- ── EL PROBLEMA: EL OLVIDO DEL OLVIDO ───────────────────────────────────────────────────────
--
-- Hasta hoy, si nadie pulsaba «Abrir el mes» no había filas. Y sin filas no hay nada vencido,
-- nada por vencer y nada sin dato: el tablero queda en CERO y todo parece en orden. Es el peor
-- modo de falla posible para un módulo cuya razón de existir es que ≈₡28 M mensuales salen del
-- banco sin registro — porque el silencio se ve exactamente igual que el éxito.
--
-- El semáforo SIN_ABRIR existe justamente para denunciarlo, pero también hay que entrar a verlo.
-- Esto cierra el círculo: el mes se abre solo, y la lista existe aunque nadie se haya acordado.
--
-- ── POR QUÉ NACE ENCENDIDO (al revés que los recordatorios de la 0144) ───────────────────────
--
-- Los recordatorios nacen apagados porque mandan correos a nombre de la empresa, hacia afuera, a
-- personas. Esto no manda nada: hace EXACTAMENTE lo que haría alguien pulsando el botón —las
-- mismas responsabilidades activas, el mismo mes, las mismas fechas corridas por el calendario—
-- y nada de eso sale del sistema. Dejarlo apagado sería dejar el problema sin resolver a la
-- espera de que alguien se acuerde de encender la solución al olvido.
--
-- ── POR QUÉ SOLO EL MES EN CURSO ────────────────────────────────────────────────────────────
--
-- El proceso abre el mes en el que está, nunca uno pasado. Si abriera hacia atrás, la primera
-- vez que corra en una instalación con un año de historia crearía doce meses de obligaciones
-- vencidas que nadie declaró ni puede ya resolver, y la pantalla quedaría inservible el día uno.
-- Un mes viejo que falta se abre a mano, mirándolo.

CREATE TABLE apertura_automatica_mes (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid NOT NULL REFERENCES empresa(id) ON DELETE CASCADE,
    periodo    text NOT NULL,
    cuantas    integer NOT NULL DEFAULT 0,
    abierto_en timestamptz NOT NULL DEFAULT now(),
    -- Un mes se abre una vez. El UNIQUE no es el candado de la apertura —ese ya lo pone
    -- `UNIQUE (responsabilidad_id, periodo)` en responsabilidad_periodo, que es lo que hace que
    -- abrir dos veces no duplique nada— sino el de ESTE REGISTRO: sin él, cada despertar del
    -- proceso dejaría una línea diciendo que abrió cero filas, y el rastro se volvería ruido.
    CONSTRAINT uq_apertura_del_mes UNIQUE (empresa_id, periodo)
);

-- ── Por qué una tabla y no la auditoría ─────────────────────────────────────────────────────
--
-- Medido el 17-dic-2026: `auditoria_evento` SÍ guarda el ABRIR_MES_RESPONSABILIDADES, pero con
-- `entidad_id` VACÍO, porque esa columna es uuid y el período es «2026-12». O sea que la
-- auditoría puede decir que alguien abrió un mes, pero no CUÁL. Para distinguir «lo abrió el
-- sistema el día 1» de «lo abrió alguien el día 14» hace falta el período, así que vive acá.

INSERT INTO cxp_parametro (empresa_id, clave, valor, descripcion)
SELECT e.id, 'APERTURA_AUTOMATICA_MES', 'true',
       'Si el sistema abre solo el mes en curso de las responsabilidades. No manda correos ni toca nada fuera del sistema: hace lo mismo que el botón «Abrir el mes». Nunca abre meses pasados.'
FROM empresa e
ON CONFLICT (empresa_id, clave) DO NOTHING;
