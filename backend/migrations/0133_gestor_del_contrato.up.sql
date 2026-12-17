-- 0131 · Quién es el gestor de cada contrato.
--
-- EL PROBLEMA. El archivo de cartera trae la columna «Gestor» —el nombre de la persona que cobra
-- ese contrato— y el lector NO la reconocía: no estaba en `aliasContrato`, así que la celda se
-- leía y se tiraba en cada carga. Medido sobre el extracto del 7-dic-2026: 3 de 5 contratos traían
-- gestor y los 5 entraron al sistema sin dueño.
--
-- Por eso hoy la cartera no se puede repartir. La cola de cobro solo recorta por SEDE
-- (`cxc_usuario_sede`), que es un reparto por lugar, no por persona: dos gestores de la misma sede
-- ven exactamente la misma cola y ninguno puede decir «esta es mi cartera».
--
-- QUÉ GUARDA Y QUÉ NO. `gestor_origen` es el nombre TAL COMO VIENE del archivo, con el mismo
-- criterio que las demás columnas `_origen` de esta tabla: es el dato del sistema viejo, se guarda
-- para poder verlo y compararlo, y no es la verdad del ERP. No lo empata contra los usuarios del
-- ERP, porque el archivo trae nombres escritos a mano («Tatiana Yescas») y adivinar a qué usuario
-- corresponde cada uno es justo lo que no se debe inventar: ese empate lo hará el supervisor
-- cuando exista la pantalla de asignación.
--
-- NO REPARTE NADA NI CAMBIA NINGUNA COLA. Agrega la columna y la llena en la próxima importación.
ALTER TABLE contrato_cxc
    ADD COLUMN IF NOT EXISTS gestor_origen text NOT NULL DEFAULT '';

COMMENT ON COLUMN contrato_cxc.gestor_origen IS
  'Nombre del gestor de cobro tal como lo trae el archivo de cartera (columna «Gestor»). Dato del '
  'sistema de origen, como las demás columnas _origen: informativo, no es la asignación del ERP. '
  'Vacío = el archivo no lo traía. La asignación real (gestor ⇢ usuario del ERP, reasignable por '
  'el supervisor) es una fase aparte y NO vive en esta columna.';

-- Para contar y filtrar la cartera por gestor sin recorrer los 33.000 contratos. Los vacíos
-- quedan fuera: son los que hay que asignar, y se piden por separado.
CREATE INDEX IF NOT EXISTS idx_contrato_cxc_gestor_origen
    ON contrato_cxc (empresa_id, gestor_origen)
    WHERE gestor_origen <> '';
