package cxp

// EL CORTE ABIERTO ES UN BORRADOR, Y SE PUEDE TRABAJAR (7-dic-2026).
//
// ── LO QUE ESTABA MAL ────────────────────────────────────────────────────────────────────────
//
// El corte nacía CONGELADO para quien lo armó. Medido antes de construir esto:
//
//   · NO existía forma de agregarle una factura. Si faltaba una, había que botar el corte y
//     rehacerlo entero eligiendo de nuevo.
//   · SACAR una factura exigía `cxp.aprobar_lote`, el permiso de la GERENCIA. Tesorería no podía
//     sacar una factura de su propio borrador: tenía que pedirle a la gerencia que se la sacara
//     de algo que todavía no le había mandado.
//   · LA FECHA DE CORTE no se podía cambiar. Nunca. Equivocarse de viernes costaba rehacerlo.
//
// En la práctica eso convertía «armar el corte» en un disparo único: se elegía, se generaba y lo
// que saliera era lo que había. El usuario lo dijo en una frase: «se generan solas y no es
// modificable».
//
// ── LAS TRES REGLAS ──────────────────────────────────────────────────────────────────────────
//
//  1. SOLO MIENTRAS ESTÉ ABIERTO. En aprobación lo tiene la gerencia y editarlo por debajo le
//     cambiaría el papel que está mirando; aprobado, la firma dejaría de describir el conjunto
//     que se firmó. Para los dos casos ya hay camino: la gerencia devuelve, y recién entonces se
//     trabaja.
//  2. QUITAR DEL BORRADOR NO ES EXCLUIR. Son dos hechos distintos con dos actores distintos:
//     excluir es la gerencia diciendo «esta no», y queda en el informe de control con su motivo;
//     quitar es tesorería ordenando su borrador antes de que nadie lo haya visto. Por eso quitar
//     NO escribe la huella `excluido_lote_*` ni pide motivo — la auditoría igual lo registra.
//  3. CAMBIAR LA FECHA REPROGRAMA LAS FACTURAS. Si no, el papel diría «corte del 11» y las
//     facturas seguirían programadas para el 4: dos fechas para el mismo pago, y la Recepción le
//     contaría al proveedor la vieja.
//
// ── LO QUE NO SE TOCA ────────────────────────────────────────────────────────────────────────
//
// La factura que se agrega tiene que estar PROGRAMADA y SIN LOTE, la misma guarda con que nace el
// corte. Así, agregar nunca le roba una factura a otro corte — ni siquiera a uno cerrado.
//
// Y la que se quita se queda en PROGRAMADO, con su aprobación y su validación de área intactas:
// vuelve a «Por pagar» lista para el próximo corte, igual que al excluir y al descartar.

import "errors"

var (
	// ErrLoteNoEsBorrador: se quiso trabajar un corte que ya salió de tesorería.
	ErrLoteNoEsBorrador = errors.New("cxp: solo se puede modificar un corte abierto; si ya se mandó a aprobar, la gerencia tiene que devolverlo primero")

	// ErrSinFacturasQueAgregar: ninguna de las facturas pedidas se pudo agregar. Pasa cuando ya
	// están en otro corte o no están programadas, y decirlo es la diferencia entre «no se agregó
	// nada» y «se agregaron todas».
	ErrSinFacturasQueAgregar = errors.New("cxp: ninguna de esas facturas se puede agregar al corte: tienen que estar programadas y sin corte asignado")

	// ErrFacturaNoEstaEnElBorrador: se quiso quitar una factura que no está en ese corte.
	ErrFacturaNoEstaEnElBorrador = errors.New("cxp: esa factura no está en este corte")

	// ErrFechaDeCorteInvalida: la fecha nueva no tiene forma de fecha. Es propia y no la del
	// cierre (`ErrFechaDePagoInvalida`) porque son dos momentos distintos y quien lee el error
	// tiene que saber cuál de las dos fechas está mal.
	//
	// NO se valida que sea futura, al revés que la del cierre: un corte se programa para el
	// viernes que viene, y también se arma tarde para uno que ya pasó.
	ErrFechaDeCorteInvalida = errors.New("cxp: la fecha del corte debe venir como AAAA-MM-DD")
)
