package rbac

import (
	"strings"
	"testing"
)

// La matriz por defecto y los permisos del rol nuevo solo pueden referenciar
// códigos que existan en el catálogo (atrapa typos que romperían el seed).
func TestMatrizDefaultReferenciaCatalogoValido(t *testing.T) {
	valido := map[string]bool{}
	for _, p := range Catalogo {
		valido[p.Codigo] = true
	}
	for rol, permisos := range MatrizDefault {
		for _, code := range permisos {
			if !valido[code] {
				t.Errorf("MatrizDefault[%s] referencia permiso inexistente: %q", rol, code)
			}
		}
	}
	for _, code := range PermisosRolNuevo {
		if !valido[code] {
			t.Errorf("PermisosRolNuevo referencia permiso inexistente: %q", code)
		}
	}
}

func TestCatalogoSinDuplicados(t *testing.T) {
	visto := map[string]bool{}
	for _, p := range Catalogo {
		if visto[p.Codigo] {
			t.Errorf("código de permiso duplicado: %q", p.Codigo)
		}
		visto[p.Codigo] = true
	}
	// El total va fijo a propósito: agregar un permiso obliga a pasar por acá, y eso es lo que
	// recuerda que también hay que sumarlo a MatrizDefault (si no, el permiso queda congelado y
	// ninguna empresa nueva lo recibe). 55 → 61 con Inventario (Fase 1), → 62 con el conteo cíclico,
	// → 63 con la consignación (facturar al proveedor lo que se usó de su mercadería),
	// → 64 con la vista consolidada del grupo (la única que cruza empresas),
	// → 72 al partir la lectura de Bancos en una por pantalla (8 nuevas),
	// → 73 con `cxp.catalogo` (Contabilidad abre sus propios rubros de gasto),
	// → 74 con `bancos.ver_mi_segmento` (el equipo de una partida consulta SUS créditos).
	//
	// `bancos.ver_mi_segmento` es el primero que a propósito NO va a ningún rol de la matriz: es la
	// única pantalla de los roles de consulta que el negocio crea a mano (Cobros Asociaciones,
	// Servicio / Sala, Emergencias), y los roles financieros ya leen el módulo por su propio
	// permiso. DIRECTOR_FINANCIERO lo recibe igual porque su fila es `codigos()`, y ahí es
	// inofensivo: con el alcance vacío la pantalla no muestra ni una fila.
	// → 76 al pasar las acciones en lote de CxP de código de rol a permiso (mig 0079): `cxp.anular`
	// y `cxp.resultado_pago` existen porque su recorte vivía SOLO en una lista de roles escrita a
	// mano, y por eso ningún rol a medida podía denegar, anular ni rebotar.
	// → 78 con la recepción de facturas por buzón de correo (mig 0081): `cxp.recepcion` abre la
	// bandeja de lo que llega por correo y la cola de errores, y `cxp.fuentes` da de alta los
	// buzones. `cxp.fuentes` es SENSIBLE porque crear una fuente crea una credencial y decide de
	// qué empresa son las facturas que entran.
	// → 79 con el correo saliente por empresa (mig 0084): `admin.correo` configura desde qué buzón
	// envía cada empresa. Es SENSIBLE porque guarda la contraseña de ese buzón, así que nace solo
	// con quien ya decide el texto de esos correos (`admin.plantillas` = Director Financiero).
	// Reenviar el comprobante y leer la bitácora de envíos NO estrenan permiso: reenviar es el mismo
	// acto que enviar (`cxp.comprobante`) y la bitácora es el expediente de la factura (`cxp.ver`).
	// → 80 con la reversa de una carga de banco (mig 0085): `bancos.revertir_importacion` saca de
	// los libros TODOS los movimientos que trajo una importación equivocada. Va aparte de
	// `bancos.importar` porque importar es el trabajo diario de la auxiliar y sacar millones de los
	// libros no lo es: decisión del Director Financiero, «solo el Admin o el Financiero». Listar las
	// cargas NO estrena permiso —es el historial de lo que ya se puede hacer con `bancos.importar`—.
	// → 85 con el calendario de responsabilidades (5-oct-2026). Los cinco NO son nuevos: existían
	// en la tabla `permiso` desde su migración y el router los exigía en nueve rutas; lo que faltaba
	// era nombrarlos acá, que es de donde se dibuja la matriz de Seguridad. Sin eso no había check
	// que marcar y la función quedaba apagada para todo rol que no fuera ADMIN.
	// → 87 con el autoservicio de vacaciones (8-oct-2026). `rrhh.vacaciones.mias` y
	// `rrhh.vacaciones.equipo` existen para que pedir o aprobar días libres no obligue a dar
	// `rrhh.ver`, que abre quince rutas e incluye salarios, deducciones, finiquitos e
	// incapacidades. Es el mismo problema que tenía «Ver Bancos» antes de la migración 0074.
	// → 90 con el análisis de gasto por ítem (9-oct-2026). `cxp.gasto` abre la pantalla que lee el
	// detalle (CABYS, cantidad, precio unitario) del XML de cada factura. Va aparte de
	// `cxp.dashboard` porque son dos preguntas distintas —cómo va el PROCESO contra en qué se va
	// la plata— aunque hoy lo reciban los mismos roles.
	// → 93 con la Calculadora de Precios (14-oct-2026). `precios.ver` y `precios.editar` van
	// separados porque consultar el costeo lo necesita cualquiera que cotice, mientras que
	// cambiarlo mueve el precio de todo lo que se vende: son dos decisiones distintas sobre quién
	// puede qué, y juntarlas obligaría a dar la segunda para conceder la primera.
	// → 94 con el corte del lote de pago (20-oct-2026, mig 0104). `cxp.reabrir_lote` va aparte de
	// `cxp.tesoreria` —que es con lo que se CIERRA— por el mismo criterio que `cxp.liberar_pago`:
	// cerrar es ejercer el control y reabrir es levantarlo, y quién puede lo segundo tiene que ser
	// una decisión separada de quién arma el corte.
	// → 95 con el pago parcial (20-oct-2026, mig 0105). `cxp.cobrar_saldo` va aparte de
	// `cxp.tesoreria` —con el que se REGISTRA lo que entró— porque decir «entró esto» y decir «el
	// resto se sigue debiendo» no son la misma afirmación: la segunda, si la diferencia era una
	// nota de crédito, le paga de más al proveedor.
	// → 96 con los errores del sistema (22-oct-2026, mig 0107). `admin.incidentes` es propio y no
	// se cuelga de `admin.roles` porque lo que muestra no se parece a ninguna otra pantalla: rutas
	// internas, nombres de tablas y fragmentos de SQL. Eso describe el sistema por dentro, que es
	// exactamente lo que el mensaje de error le oculta al usuario a propósito.
	// → 97 con los formatos de banco configurables (22-oct-2026, mig 0108). `bancos.formatos` va
	// aparte de `bancos.importar` porque importar es la tarea diaria de quien carga los estados de
	// cuenta, y esto decide en qué columna viene el débito de todos los archivos que vengan
	// después: un formato con los montos cambiados ensucia la contabilidad entera.
	// → 98 con el plan de cuentas (23-oct-2026, mig 0109). Estrena el módulo «Contabilidad» y es
	// `critico` por una razón distinta a la del catálogo de Bancos: una clasificación mal puesta
	// se corrige reclasificando, pero una cuenta contable mal clasificada ya viajó a todos los
	// asientos que se generaron con ella.
	// → 99 con el mapeo contable (26-oct-2026, mig 0110). `conta.mapeo` va aparte del plan de
	// cuentas porque son dos trabajos distintos: armar el catálogo lo hace el contador una vez,
	// y decir a qué cuenta va cada una de las 332 partidas con movimiento lo hace quien conoce
	// la operación.
	// → 102 con el asiento contable (27-oct-2026, mig 0111). Entran tres de una porque son tres
	// responsabilidades distintas: configurar los bancos, LEER los libros (lo único no `critico`
	// del módulo: un auditor interno lo necesita y no debe poder escribir) y escribir asientos a
	// mano, que mueve plata sin documento que lo respalde.
	// → 103 con el generador de asientos (28-oct-2026, mig 0112). Va aparte de `conta.asientos`
	// porque escribir UN asiento a mano y generar los de un mes entero —y poder revertirlos—
	// son facultades de distinto tamaño.
	// → 104 con el cierre de período (29-oct-2026, mig 0113). Cerrar un mes congela los estados
	// financieros para toda la empresa; reabrirlo los descongela y queda registrado con motivo.
	// → 106 con los ratios del ciclo de efectivo (2-nov-2026, mig 0115). Cruzan CxC y CxP y los
	// mira dirección: pedir `cxc.ver` o `cxp.ver` daría el detalle de un módulo entero para ver
	// tres agregados.
	// → 105 con la política de caja (30-oct-2026, mig 0114). Declarar cuánto se destina por
	// semana a pagar cartera atrasada ES la decisión de tesorería: produce la curva del flujo a
	// 13 semanas, así que ver esa curva y mover su supuesto son facultades distintas.
	// → 107 con las consultas lentas (11-nov-2026, mig 0120). Ver qué se lleva el tiempo del
	// servidor muestra el SQL del sistema por dentro —nombres de tablas y cómo se cruzan—, que es
	// lo mismo que `admin.incidentes` oculta al usuario común: por eso lleva permiso propio y
	// crítico, y no viaja con el resto de Administración.
	// → 108 con la aprobación del corte (13-nov-2026, mig 0123). Va SEPARADO de `cxp.tesoreria`
	// porque la segregación de funciones es la razón de ser de ese paso: quien arma el corte no
	// puede aprobarlo, y con un solo permiso para las dos cosas el control no existe. Es el mismo
	// criterio por el que `cxp.liberar_pago` no viaja con `cxp.aprobar`.
	// → 109 con «Mi presupuesto» (16-nov-2026, mig 0124). Alcance por USUARIO y no por rol, que
	// es lo que lo distingue de `bancos.ver_mi_segmento`: lo pidió así el Director Financiero
	// porque un jefe de área es una persona, no un perfil.
	// → 110 con la mitad de INGRESO de «Mi presupuesto» (16-nov-2026, mig 0125). Va separado del
	// de gasto porque «en algunos casos aplica solo para gastos, en otras ingresos también»: con
	// un permiso único no habría forma de dar uno sin el otro.
	// → 113 con las gerencias y los umbrales del presupuesto (11-dic-2026, mig 0130). Son DOS y
	// no uno: armar el organigrama es administración, mientras que fijar a partir de qué
	// porcentaje se da por excedida un área es una decisión de Finanzas o del GG. El GG puede
	// querer mover el umbral sin poder tocar quién cuelga de quién.
	// → 114 con el reparto de la cartera entre gestores (11-dic-2026, mig 0132). Va aparte de
	// «cxc.ver» porque con él se mueve la cartera de OTROS: la Jefatura pidió que reasignar sea
	// del supervisor, no de cualquiera que vea la cola.
	// → 115 con la carga del presupuesto (15-dic-2026, mig 0138). Vivía bajo `bancos.ajustes`, el
	// permiso de la tolerancia de traslado, cuya etiqueta ni nombraba el presupuesto: quien
	// repartía accesos no podía saber que estaba entregando el poder de reescribir y borrar el
	// presupuesto del año de toda la empresa.
	// → 116 con los feriados (17-dic-2026, mig 0143). VER el calendario no pide permiso —el 25 de
	// diciembre no es información de nadie—, pero editarlo sí: agregar o quitar un feriado mueve
	// la fecha real de vencimiento de las responsabilidades de toda la instalación.
	// → 118 con el reparto de cartera en lote (23-dic-2026, mig 0146). Salió de
	// `cxc.asignar_gestor`, que mezclaba cambiarle el gestor a UN contrato con pasarle a alguien
	// de un clic todo lo que un filtro muestra. Lo segundo movió 9.655 contratos en dos clics el
	// 22-dic, y el sistema no guarda el dueño anterior: no se devuelve solo.
	if len(Catalogo) != 118 {
		t.Errorf("catálogo tiene %d permisos, se esperaban 118", len(Catalogo))
	}
}

// Partir `bancos.ver` no puede quitarle acceso a nadie: todo rol que hoy lee Bancos tiene que
// seguir leyéndolo completo. Lo nuevo es poder DESTILDAR pantallas, no perderlas de golpe.
func TestRolesQueLeianBancosSiguenLeyendoTodo(t *testing.T) {
	for rol, permisos := range MatrizDefault {
		tiene := map[string]bool{}
		for _, p := range permisos {
			tiene[p] = true
		}
		if !tiene["bancos.ver"] {
			continue // no leía Bancos; no hay nada que preservar
		}
		for _, p := range LecturaBancosCompleta {
			if !tiene[p] {
				t.Errorf("%s tenía bancos.ver pero le falta %q: el cambio le quita acceso que hoy tiene", rol, p)
			}
		}
	}
}

// Los ocho permisos por pantalla tienen que estar en el catálogo, o la migración 0074 los inserta
// en la base y el código nunca los pide.
func TestLecturaBancosCompletaEstaEnElCatalogo(t *testing.T) {
	valido := map[string]bool{}
	for _, p := range Catalogo {
		valido[p.Codigo] = true
	}
	for _, p := range LecturaBancosCompleta {
		if !valido[p] {
			t.Errorf("LecturaBancosCompleta referencia %q, que no está en el catálogo", p)
		}
	}
	if len(LecturaBancosCompleta) != 9 {
		t.Errorf("LecturaBancosCompleta tiene %d permisos, se esperaban 9 (la base + 8 pantallas)",
			len(LecturaBancosCompleta))
	}
}

// `bancos.ver` ya no puede describirse como «ve todo el módulo»: es la entrada a los catálogos.
// Si alguien revierte la descripción, la matriz vuelve a mentirle a quien reparte permisos.
func TestBancosVerSeDescribeComoEntrada(t *testing.T) {
	for _, p := range Catalogo {
		if p.Codigo != "bancos.ver" {
			continue
		}
		if strings.Contains(p.Descripcion, "Dashboard") {
			t.Errorf("la descripción de bancos.ver sigue prometiendo el dashboard: %q", p.Descripcion)
		}
		return
	}
	t.Fatal("bancos.ver no está en el catálogo")
}

func TestDirectorFinancieroTieneTodo(t *testing.T) {
	// El DF administra la matriz: su default debe incluir admin.roles y todo el resto.
	if len(MatrizDefault["DIRECTOR_FINANCIERO"]) != len(Catalogo) {
		t.Errorf("DIRECTOR_FINANCIERO debería tener los %d permisos por defecto", len(Catalogo))
	}
}

func TestCodigoDesdeNombre(t *testing.T) {
	casos := map[string]string{
		"Solo Bancos":  "CUSTOM_SOLO_BANCOS",
		"Tesorería":    "CUSTOM_TESORERA", // la í no-ASCII se descarta
		"  Auditor 2 ": "CUSTOM_AUDITOR_2",
	}
	for in, want := range casos {
		if got := codigoDesdeNombre(in); got != want {
			t.Errorf("codigoDesdeNombre(%q) = %q, quiere %q", in, got, want)
		}
	}
}
