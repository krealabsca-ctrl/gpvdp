-- 0147 · Descargar la cartera para revisarla fuera del sistema: permiso propio.
--
-- ── POR QUÉ NO BASTA CON «VER» ──────────────────────────────────────────────────────────────
--
-- Pedido por la Jefatura el 23-dic-2026, cuadrando la efectividad contra su Excel: «debería
-- haber una parte para descargar la cartera, pero solo con permisos, para determinar y revisar
-- cualquier pormenor».
--
-- Ver la cartera en pantalla y llevársela en un archivo no son el mismo acto. El archivo sale
-- del sistema: ya no hay bitácora, ni alcance por gestor, ni empresa que lo acote. Lleva
-- nombre del cliente, contrato, cuota, saldo y mora de hasta 14.404 personas — datos personales
-- de clientes, como dice el guardarraíl del módulo. Quien pueda abrir una pantalla filtrada no
-- necesariamente debe poder llevarse la lista entera en un archivo que se reenvía solo.
--
-- Por eso es un permiso aparte y NO se le da a nadie automáticamente, al revés que la 0146: ahí
-- se repartía un poder que ya existía, acá se abre uno nuevo. Que lo tilde quien corresponda en
-- Configuración › Seguridad, empresa por empresa.

INSERT INTO permiso (codigo, modulo, nombre, descripcion) VALUES
    ('cxc.exportar_cartera',
     'Cuentas por cobrar',
     'Descargar la cartera en un archivo',
     'Bajar a un archivo la cartera medida de un mes: una fila por contrato, con cliente, gestor, cuota, si era cobrable, el tramo en que arrancó el mes, lo que pagó y su saldo. El archivo sale del sistema y contiene datos personales de clientes: quien lo tenga puede llevarse la lista completa.')
ON CONFLICT (codigo) DO NOTHING;
