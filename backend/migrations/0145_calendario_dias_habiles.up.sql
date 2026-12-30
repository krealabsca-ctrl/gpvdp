-- 0143 · El calendario de días hábiles.
--
-- ── EL PROBLEMA ─────────────────────────────────────────────────────────────────────────────
--
-- Hasta hoy el sistema no sabía qué es un día feriado. En TODO el sistema: ni backend, ni
-- frontend, ni las 142 migraciones anteriores. Una responsabilidad que vence «el 15 de cada
-- mes» vencía el 15 aunque fuera domingo, y quien la tenía a cargo se enteraba el lunes 16 con
-- la pantalla diciéndole VENCIDA.
--
-- No es un detalle de calendario: en 2027 hay 12 feriados en Costa Rica y CINCO de los nueve de
-- pago obligatorio caen sábado o domingo. Un mes con dos feriados corridos mueve la fecha real
-- de pago varios días.
--
-- ── POR QUÉ UNA TABLA Y NO UNA FÓRMULA ──────────────────────────────────────────────────────
--
-- Tentador: calcularlos. Mala idea. La ley 9875 trasladaba los feriados al lunes y RIGIÓ SOLO DE
-- 2020 A 2024; hoy no se trasladan, y hay un proyecto de ley sin aprobar que volvería a hacerlo.
-- Semana Santa se mueve con la Pascua. Un feriado nuevo se crea por ley cuando la Asamblea
-- quiera. Una fórmula en el código obliga a un programador y a una actualización cada vez que
-- el país cambia de opinión; una tabla la edita quien administra el sistema, el mismo día.
--
-- `empresa_id` NULO = feriado del país, lo ven las tres empresas. Con empresa = día no laborable
-- de esa empresa nada más (un aniversario, un cierre por inventario).
--
-- `bancario` separa dos preguntas que no son la misma: «¿se trabaja?» y «¿se puede mover plata?».
-- Los tres feriados de pago NO obligatorio (2 de agosto, 31 de agosto, 1 de diciembre) nacen con
-- `bancario = false` porque los bancos abren; si en la práctica alguno cierra, se tilda y listo.
--
-- ── LA CONVENCIÓN VA POR RESPONSABILIDAD ────────────────────────────────────────────────────
--
-- Decisión del usuario (17-dic-2026): no hay una regla única. La CCSS y Hacienda se ADELANTAN
-- (el plazo legal no se corre por el fin de semana y llegar tarde cuesta multa); un alquiler
-- puede correrse al lunes sin consecuencia. Así que cada acuerdo declara la suya.
--
-- Lo YA DECLARADO nace en `NINGUNA` y no se mueve de fecha: nadie va a encontrarse mañana con un
-- vencimiento distinto al que escribió. El valor de fábrica `ANTERIOR` es solo para lo que se
-- declare de ahora en adelante.

CREATE TABLE feriado (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    empresa_id uuid REFERENCES empresa(id) ON DELETE CASCADE,
    fecha      date NOT NULL,
    nombre     text NOT NULL,
    bancario   boolean NOT NULL DEFAULT true,
    creado_por uuid REFERENCES usuario(id),
    creado_en  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT feriado_con_nombre CHECK (btrim(nombre) <> '')
);

-- Dos índices y no uno: un feriado del país y uno propio de una empresa pueden caer el mismo
-- día sin estorbarse, pero ninguno de los dos se repite dentro de su ámbito.
CREATE UNIQUE INDEX uq_feriado_pais    ON feriado (fecha) WHERE empresa_id IS NULL;
CREATE UNIQUE INDEX uq_feriado_empresa ON feriado (empresa_id, fecha) WHERE empresa_id IS NOT NULL;
CREATE INDEX idx_feriado_fecha ON feriado (fecha);

-- Feriados de Costa Rica 2026 y 2027 (MTSS). Semana Santa: Pascua cae el 5-abr-2026 y el
-- 28-mar-2027. Sin traslados al lunes: la ley que los trasladaba venció en 2024.
INSERT INTO feriado (empresa_id, fecha, nombre, bancario) VALUES
    (NULL, DATE '2026-01-01', 'Año Nuevo',                                            true),
    (NULL, DATE '2026-04-02', 'Jueves Santo',                                         true),
    (NULL, DATE '2026-04-03', 'Viernes Santo',                                        true),
    (NULL, DATE '2026-04-11', 'Juan Santamaría',                                      true),
    (NULL, DATE '2026-05-01', 'Día del Trabajo',                                      true),
    (NULL, DATE '2026-07-25', 'Anexión del Partido de Nicoya',                        true),
    (NULL, DATE '2026-08-02', 'Virgen de los Ángeles',                                false),
    (NULL, DATE '2026-08-15', 'Día de la Madre',                                      true),
    (NULL, DATE '2026-08-31', 'Día de la Persona Negra y la Cultura Afrocostarricense', false),
    (NULL, DATE '2026-09-15', 'Día de la Independencia',                              true),
    (NULL, DATE '2026-12-01', 'Abolición del Ejército',                               false),
    (NULL, DATE '2026-12-25', 'Navidad',                                              true),
    (NULL, DATE '2027-01-01', 'Año Nuevo',                                            true),
    (NULL, DATE '2027-03-25', 'Jueves Santo',                                         true),
    (NULL, DATE '2027-03-26', 'Viernes Santo',                                        true),
    (NULL, DATE '2027-04-11', 'Juan Santamaría',                                      true),
    (NULL, DATE '2027-05-01', 'Día del Trabajo',                                      true),
    (NULL, DATE '2027-07-25', 'Anexión del Partido de Nicoya',                        true),
    (NULL, DATE '2027-08-02', 'Virgen de los Ángeles',                                false),
    (NULL, DATE '2027-08-15', 'Día de la Madre',                                      true),
    (NULL, DATE '2027-08-31', 'Día de la Persona Negra y la Cultura Afrocostarricense', false),
    (NULL, DATE '2027-09-15', 'Día de la Independencia',                              true),
    (NULL, DATE '2027-12-01', 'Abolición del Ejército',                               false),
    (NULL, DATE '2027-12-25', 'Navidad',                                              true);

-- ── La convención de cada acuerdo ───────────────────────────────────────────────────────────

ALTER TABLE responsabilidad_cxp
    ADD COLUMN convencion_dia_habil text NOT NULL DEFAULT 'ANTERIOR'
        CHECK (convencion_dia_habil IN ('NINGUNA', 'ANTERIOR', 'SIGUIENTE'));

UPDATE responsabilidad_cxp SET convencion_dia_habil = 'NINGUNA';

-- ── La fecha que se declaró, al lado de la que quedó ────────────────────────────────────────
--
-- `vence_nominal` guarda el día tal como se escribió («el 15») y `vence_en` el día al que se
-- corrió («viernes 13»). Se guardan las dos porque si solo quedara la corrida, la pantalla no
-- podría explicar por qué la fecha no es la que alguien declaró; y recalcular la nominal hacia
-- atrás mentiría en cuanto alguien edite el día de vencimiento del acuerdo.
--
-- Los meses ya abiertos nacen con las dos iguales, que es exactamente lo que fueron: nunca se
-- corrió ninguna fecha, porque hasta hoy no había con qué.

ALTER TABLE responsabilidad_periodo ADD COLUMN vence_nominal date;
UPDATE responsabilidad_periodo SET vence_nominal = vence_en;
ALTER TABLE responsabilidad_periodo ALTER COLUMN vence_nominal SET NOT NULL;

-- ── Quién edita el calendario ───────────────────────────────────────────────────────────────
--
-- Ver los feriados no pide permiso: son públicos y el sistema los usa para explicar una fecha.
-- Editarlos sí, porque mover un feriado mueve vencimientos de toda la instalación.

INSERT INTO permiso (codigo, modulo, nombre, descripcion) VALUES
    ('admin.feriados',
     'Administración',
     'Editar los feriados',
     'Agregar, quitar y corregir los días feriados del calendario. Mueve la fecha real de vencimiento de las responsabilidades que piden correrse al día hábil. Verlos no pide permiso.')
ON CONFLICT (codigo) DO NOTHING;

-- Se lo damos a quien ya configura la instalación (el texto de los correos del sistema). Nadie
-- gana acceso a datos: gana la posibilidad de corregir un calendario público.
INSERT INTO rol_permiso (empresa_id, rol_id, permiso_id)
SELECT DISTINCT rp.empresa_id, rp.rol_id, p.id
FROM rol_permiso rp
JOIN permiso base ON base.id = rp.permiso_id AND base.codigo = 'admin.plantillas'
CROSS JOIN permiso p
WHERE p.codigo = 'admin.feriados'
ON CONFLICT DO NOTHING;
