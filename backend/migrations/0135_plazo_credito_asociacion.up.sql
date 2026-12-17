-- El crédito de las asociaciones solidaristas.
--
-- EL PROBLEMA QUE RESUELVE. Una asociación deduce la cuota de la planilla de su afiliado y le
-- paga a la empresa DESPUÉS, a crédito. Hasta hoy el sistema no sabía nada de ese plazo: el cargo
-- vencía el día de pago del contrato y, como 3.565 de los 4.004 contratos de asociación de
-- Coopeprofa tienen día de pago 1, esa cartera —₡15,2 millones al mes, ₡182 millones al año—
-- habría aparecido en mora 29 de cada 30 días sin que nadie debiera nada. Eso contamina la mora,
-- el aging, la cola de cobro y los indicadores de cada gestor.
--
-- POR QUÉ EN LA FICHA DE LA ASOCIACIÓN Y NO EN UN PARÁMETRO DE LA EMPRESA. Son 35 asociaciones y
-- el plazo lo negocia cada una. Es el mismo patrón que ya usa Cuentas por pagar con los
-- proveedores (`proveedor.plazo_credito_dias`, mig 0017): el plazo vive con el tercero que lo
-- concedió.
--
-- ARRANCA EN 30 porque es el plazo que la Jefatura declaró como el habitual. Cero es válido y
-- significa «paga de contado»: la asociación sin crédito vence el día del contrato, como antes.
ALTER TABLE cxc_asociacion
    ADD COLUMN IF NOT EXISTS plazo_credito_dias int NOT NULL DEFAULT 30;

ALTER TABLE cxc_asociacion
    ADD CONSTRAINT cxc_asociacion_plazo_credito_check
    CHECK (plazo_credito_dias >= 0 AND plazo_credito_dias <= 180);

COMMENT ON COLUMN cxc_asociacion.plazo_credito_dias IS
    'Días de crédito de la asociación, contados DESDE EL CIERRE DEL PERÍODO cobrado (fin de mes, '
    'o fin de quincena en los contratos quincenales), no desde el día de pago del contrato. '
    '0 = paga de contado.';
