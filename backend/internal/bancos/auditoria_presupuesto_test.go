package bancos

// La auditoría del presupuesto, leída.
//
// Lo que estas pruebas protegen no es el formato de una fila: es que la pantalla NO AFIRME cosas
// que el dato no dice. Son tres mentiras posibles, y cada una tiene su prueba:
//
//  1. Decir «no había presupuesto» cuando lo que pasa es que no se registró (todo evento anterior
//     al 15-dic-2026). Eso convertiría cada cambio viejo en un alta.
//  2. Poner un monto anterior cuando el acto pisó varios meses con montos distintos. Sería cierto
//     para uno de esos meses y falso para los demás.
//  3. Decir «Cargado» donde hubo un reemplazo, que es exactamente la diferencia que se busca
//     cuando alguien pregunta quién le movió el número.

import (
	"context"
	"strings"
	"testing"
)

// UN EVENTO VIEJO NO SE PUEDE LEER COMO UN ALTA.
//
// Hasta el 15-dic-2026 el valor anterior no se guardaba: la columna existía y nadie la escribía
// (26 eventos de presupuesto en la base, cero con valor anterior). Si el vacío y la ausencia se
// vieran iguales, los 26 dirían «Cargado» y ninguno sería necesariamente cierto.
func TestEventoViejoDiceQueNoSeRegistro(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-10-06 14:22", Entidad: "presupuesto_departamento",
		Accion: "GUARDAR_PRESUPUESTO", Usuario: "Ana", Area: "Operaciones",
		ValorAnterior: "", // así están TODOS los eventos de antes del 15-dic-2026
		ValorNuevo:    `{"periodo":"2026-08","monto":"1000000.00","nota":"","clasificacion_id":""}`,
	})
	if !m.AnteriorSinRegistrar {
		t.Error("un evento sin valor anterior tiene que quedar marcado como no registrado")
	}
	if m.MontoAnterior != "" {
		t.Errorf("monto anterior inventado: %q", m.MontoAnterior)
	}
	if m.Movimiento != "Guardado" {
		t.Errorf("movimiento = %q; sin el valor anterior no se puede decir si cargó o reemplazó", m.Movimiento)
	}
}

// Y UN ALTA DE VERDAD SE DISTINGUE DE ESE VIEJO: el valor anterior está, con el monto vacío.
func TestAltaNuevaSeDistingueDeLaFaltaDeRegistro(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-12-15 09:00", Accion: "GUARDAR_PRESUPUESTO", Usuario: "Ana", Area: "Operaciones",
		ValorAnterior: `{"periodo":"2027-01","monto":""}`,
		ValorNuevo:    `{"periodo":"2027-01","monto":"2000000.00","nota":"","clasificacion_id":""}`,
	})
	if m.AnteriorSinRegistrar {
		t.Error("este evento SÍ registró el valor anterior; no se puede marcar como no registrado")
	}
	if m.Movimiento != "Cargado" {
		t.Errorf("movimiento = %q, se esperaba Cargado", m.Movimiento)
	}
	if m.MontoNuevo != "2000000.00" {
		t.Errorf("monto nuevo = %q", m.MontoNuevo)
	}
}

// REEMPLAZAR NO ES CARGAR. Es la diferencia que se busca cuando alguien pregunta quién le movió
// el presupuesto: el monto de antes es la mitad de la respuesta.
func TestReemplazoLlevaElMontoDeAntes(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-12-15 10:30", Accion: "GUARDAR_PRESUPUESTO", Usuario: "ana@vdp.cr", Area: "Logística",
		ValorAnterior: `{"periodo":"2026-03","monto":"5000000.00"}`,
		ValorNuevo:    `{"periodo":"2026-03","monto":"3000000.00","nota":"recorte","clasificacion_id":""}`,
	})
	if m.Movimiento != "Reemplazado" {
		t.Errorf("movimiento = %q, se esperaba Reemplazado", m.Movimiento)
	}
	if m.MontoAnterior != "5000000.00" || m.MontoNuevo != "3000000.00" {
		t.Errorf("de %q a %q; se esperaba de 5000000.00 a 3000000.00", m.MontoAnterior, m.MontoNuevo)
	}
	if m.Nota != "recorte" {
		t.Errorf("la nota se perdió: %q", m.Nota)
	}
}

// UN BORRADO ES LA ÚNICA OPORTUNIDAD DE DEJAR CONSTANCIA DEL MONTO: la fila deja de existir, y
// después no hay dónde leerlo. Antes el evento solo decía que alguien borró el mes tal.
func TestBorradoDiceCuantoEra(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-12-15 11:00", Accion: "BORRAR_PRESUPUESTO", Usuario: "Ana", Area: "Mercadeo",
		ValorAnterior: `{"periodo":"2026-05","monto":"750000.00"}`,
		ValorNuevo:    `{"periodo":"2026-05","clasificacion_id":""}`,
	})
	if m.Movimiento != "Borrado" {
		t.Errorf("movimiento = %q, se esperaba Borrado", m.Movimiento)
	}
	if m.MontoAnterior != "750000.00" {
		t.Errorf("monto borrado = %q, se esperaba 750000.00", m.MontoAnterior)
	}
	if m.MontoNuevo != "" {
		t.Errorf("un borrado no deja monto nuevo; quedó %q", m.MontoNuevo)
	}
}

// DECLARAR EL AÑO ENCIMA DE MESES CON MONTOS DISTINTOS NO PONE NINGUNO DE ESOS MONTOS.
//
// Es el caso que destapa la mentira más fácil de cometer: mostrar «antes: ₡1.000.000» cuando lo
// pisado fueron un mes de ₡1.000.000 y otro de ₡4.000.000 sería cierto para uno de los dos. Lo que
// se muestra es cuántos meses se pisaron y que no valían lo mismo.
func TestRangoConMontosDistintosNoEligeUno(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-12-15 12:00", Accion: "GUARDAR_PRESUPUESTO_RANGO", Usuario: "Ana", Area: "Ventas",
		ValorAnterior: `{"desde":"2026-01","hasta":"2026-12","meses_con_monto":"2",` +
			`"montos":{"2026-01":"1000000.00","2026-07":"4000000.00"}}`,
		ValorNuevo: `{"desde":"2026-01","hasta":"2026-12","meses":"12","monto":"2000000.00",` +
			`"nota":"","clasificacion_id":"","creados":"10","reemplazados":"2"}`,
	})
	if m.MontoAnterior != "" {
		t.Errorf("eligió un monto anterior entre dos distintos: %q", m.MontoAnterior)
	}
	if !strings.Contains(m.Detalle, "montos distintos") {
		t.Errorf("el detalle no explica por qué no hay monto anterior: %q", m.Detalle)
	}
	if !strings.Contains(m.Detalle, "2026-01") || !strings.Contains(m.Detalle, "2026-07") {
		t.Errorf("el detalle no dice qué meses se pisaron: %q", m.Detalle)
	}
	if m.Periodo != "2026-01 a 2026-12" {
		t.Errorf("periodo = %q, se esperaba el rango", m.Periodo)
	}
	if !strings.Contains(m.Detalle, "10 nuevos, 2 reemplazados") {
		t.Errorf("el detalle no dice qué hizo la declaración: %q", m.Detalle)
	}
}

// CUANDO LOS MESES PISADOS SÍ VALÍAN LO MISMO, ESE MONTO SE MUESTRA: no hay ambigüedad que evitar.
func TestRangoConMontosIgualesSiMuestraElMonto(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-12-15 12:30", Accion: "GUARDAR_PRESUPUESTO_RANGO", Usuario: "Ana", Area: "Ventas",
		ValorAnterior: `{"desde":"2026-01","hasta":"2026-02","meses_con_monto":"2",` +
			`"montos":{"2026-01":"1000000.00","2026-02":"1000000.00"}}`,
		ValorNuevo: `{"desde":"2026-01","hasta":"2026-02","meses":"2","monto":"2000000.00",` +
			`"nota":"","clasificacion_id":"","creados":"0","reemplazados":"2"}`,
	})
	if m.MontoAnterior != "1000000.00" {
		t.Errorf("monto anterior = %q, se esperaba 1000000.00", m.MontoAnterior)
	}
	if m.Movimiento != "Reemplazado" {
		t.Errorf("movimiento = %q: pisó dos meses que tenían monto", m.Movimiento)
	}
}

// UNA DECLARACIÓN QUE NO PISÓ NADA ES UN ALTA, aunque sea de doce meses.
func TestRangoQueNoPisoNadaEsUnAlta(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-12-15 13:00", Accion: "GUARDAR_PRESUPUESTO_RANGO", Usuario: "Ana", Area: "Ventas",
		ValorAnterior: `{"desde":"2027-01","hasta":"2027-12","meses_con_monto":"0","montos":{}}`,
		ValorNuevo: `{"desde":"2027-01","hasta":"2027-12","meses":"12","monto":"500000.00",` +
			`"nota":"","clasificacion_id":"","creados":"12","reemplazados":"0"}`,
	})
	if m.Movimiento != "Cargado" {
		t.Errorf("movimiento = %q, se esperaba Cargado", m.Movimiento)
	}
	if m.MontoAnterior != "" {
		t.Errorf("no había nada antes; quedó %q", m.MontoAnterior)
	}
}

// LA META DE INGRESO NO TIENE ÁREA, Y SU PERÍODO VIVE EN EL VALOR.
//
// El ingreso se mide por PARTIDA porque los canales de cobro no cuelgan de un departamento. Y el
// período no puede ir en `entidad_id` —es de tipo uuid—, que fue justamente lo que hacía que estos
// eventos no se guardaran nunca.
func TestMetaDeIngresoSeLeeSinArea(t *testing.T) {
	m := interpretarEvento(EventoAuditoriaCrudo{
		TS: "2026-12-15 14:00", Entidad: "presupuesto_ingreso",
		Accion: "GUARDAR_META_INGRESO", Usuario: "Ana", Area: "", Partida: "Ventas de contado",
		ValorAnterior: `{"periodo":"2026-04","clasificacion_id":"c1","monto":"800000.00"}`,
		ValorNuevo:    `{"periodo":"2026-04","clasificacion_id":"c1","monto":"900000.00"}`,
	})
	if m.Que != "Meta de ingreso" {
		t.Errorf("que = %q", m.Que)
	}
	if m.Periodo != "2026-04" {
		t.Errorf("periodo = %q, se esperaba 2026-04", m.Periodo)
	}
	if m.Area != "" {
		t.Errorf("el ingreso no se mide por área; quedó %q", m.Area)
	}
	if m.Partida != "Ventas de contado" || m.MontoAnterior != "800000.00" {
		t.Errorf("partida=%q anterior=%q", m.Partida, m.MontoAnterior)
	}
}

// UN SUBPRESUPUESTO SE DISTINGUE DEL TOTAL DEL ÁREA: son dos vistas del mismo dinero y confundirlas
// haría parecer que el presupuesto del área cambió cuando lo que cambió fue el reparto adentro.
func TestSubpresupuestoNoSeConfundeConElTotalDelArea(t *testing.T) {
	total := interpretarEvento(EventoAuditoriaCrudo{
		Accion: "GUARDAR_PRESUPUESTO", Area: "Operaciones",
		ValorNuevo: `{"periodo":"2026-03","monto":"100","nota":"","clasificacion_id":""}`,
	})
	parte := interpretarEvento(EventoAuditoriaCrudo{
		Accion: "GUARDAR_SUBPRESUPUESTO", Area: "Operaciones", Partida: "Combustible",
		ValorNuevo: `{"periodo":"2026-03","monto":"40","nota":"","clasificacion_id":"c9"}`,
	})
	if total.Que == parte.Que {
		t.Errorf("el total del área y el de una partida se leen igual: %q", total.Que)
	}
	if parte.Partida != "Combustible" {
		t.Errorf("la partida se perdió: %q", parte.Partida)
	}
}

// EL TOPE Y EL FILTRO LLEGAN HASTA LA CONSULTA.
//
// Sin tope, una pantalla podría pedir la tabla entera de auditoría —que crece para siempre, porque
// es append-only— y traérsela al navegador.
func TestElTopeYElFiltroLleganAlRepositorio(t *testing.T) {
	casos := []struct {
		nombre   string
		pedido   int
		esperado int
	}{
		{"sin límite se usa el de por defecto", 0, LimiteAuditoriaPresupuesto},
		{"un límite negativo no pide todo", -5, LimiteAuditoriaPresupuesto},
		{"el pedido razonable se respeta", 120, 120},
		{"pedir la tabla entera se acota", 99999, topeAuditoriaPresupuesto},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			repo := &fakeRepo{}
			svc := NewService(repo, nil, nil, false)
			if _, err := svc.AuditoriaDePresupuesto(context.Background(), "e1", "d7", c.pedido); err != nil {
				t.Fatalf("auditoría: %v", err)
			}
			if repo.pidioAuditoriaLimite != c.esperado {
				t.Errorf("límite = %d, se esperaba %d", repo.pidioAuditoriaLimite, c.esperado)
			}
			if repo.pidioAuditoriaDepto != "d7" {
				t.Errorf("el filtro por área no llegó: %q", repo.pidioAuditoriaDepto)
			}
		})
	}
}
