-- El gestor encargado de cada asociación.
--
-- LA REGLA DEL NEGOCIO (Jefatura, 11-dic): «toda venta nueva que entre por una asociación se
-- configura automáticamente al gestor que tiene encargada esa asociación». Sin esto, cada venta
-- nueva de las 35 asociaciones nace sin dueño y hay que repartirla a mano, una por una.
--
-- PRECEDENCIA, también decidida: manda el archivo y el encargado LLENA LOS VACÍOS. Si el reporte
-- del sistema de origen nombra un gestor para el contrato, se respeta —ahí puede haber una
-- reasignación que alguien ya hizo—; si viene vacío, queda el encargado de su asociación.
--
-- ON DELETE SET NULL: dar de baja a un gestor no deja la asociación apuntando a nadie ni borra
-- la asociación. Los contratos que ya se le asignaron tampoco se mueven: eso lo decide una
-- persona, no una baja de catálogo.
ALTER TABLE cxc_asociacion
    ADD COLUMN IF NOT EXISTS gestor_id uuid REFERENCES cxc_gestor(id) ON DELETE SET NULL;

COMMENT ON COLUMN cxc_asociacion.gestor_id IS
    'Gestor encargado de esta asociación. Las ventas nuevas que entren por ella y no traigan '
    'gestor en el archivo quedan a su nombre. No pisa lo que el archivo o una persona ya asignó.';

CREATE INDEX IF NOT EXISTS idx_cxc_asociacion_gestor
    ON cxc_asociacion (empresa_id, gestor_id) WHERE gestor_id IS NOT NULL;
