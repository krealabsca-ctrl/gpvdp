package cxp

// AVISARLE A LA GERENCIA QUE HAY UN CORTE ESPERANDO (7-dic-2026).
//
// ── POR QUÉ ──────────────────────────────────────────────────────────────────────────────────
//
// `MandarLoteAAprobar` cambiaba el estado y no le avisaba a nadie. En un flujo de aprobación de
// pagos eso significa que alguien tiene que acordarse de decirlo por teléfono, y el corte duerme
// hasta que alguien pregunta. La aprobación existía desde la mig 0123 y el paso no se recorría:
// el 3-dic había 41 cortes abiertos y CERO aprobados.
//
// ── TRES DECISIONES ──────────────────────────────────────────────────────────────────────────
//
//  1. EL AVISO NO PUEDE TUMBAR LA TRANSICIÓN. El corte ya pasó a EN_APROBACION cuando esto corre;
//     si el servidor de correo está caído, el corte sigue mandado y el error va al log. Lo
//     contrario —fallar el envío y dejar el corte abierto— convertiría una caída del correo en una
//     caída del proceso de pago.
//
//  2. PERO SÍ SE DICE A CUÁNTOS SE LES AVISÓ. Se devuelve el número y la pantalla lo muestra.
//     Hoy el sistema tiene CERO usuarios activos con `cxp.aprobar_lote` —solo el admin, por
//     bypass—, así que lo más probable es que el primer intento avise a nadie. Un «listo» mudo
//     dejaría a tesorería creyendo que la gerencia ya sabe.
//
//  3. EL TEXTO ES UNA PLANTILLA editable en Configuración › Notificaciones, como los otros tres
//     correos del sistema. Quien redacta no tiene que pedir un cambio de código para ajustar una
//     frase.

import (
	"context"
	"strconv"
	"time"

	"github.com/gpvdp/erp/internal/plantillas"
	"github.com/gpvdp/erp/internal/shared"
	"go.uber.org/zap"
)

// fechaLegible pasa «2026-12-11» a «11/12/2026». Lo que no parsea sale tal cual: un aviso con la
// fecha en otro formato se entiende igual; uno con la fecha en blanco, no.
func fechaLegible(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.Format("02/01/2006")
}

// ValoresDelCorteAAprobar llena las variables de la plantilla.
//
// Los montos y las fechas van YA FORMATEADOS para que los lea una persona: «₡15 879 378,90» y
// «11/12/2026», no «15879378.90» y «2026-12-11».
func ValoresDelCorteAAprobar(l LotePago, rep ReporteLote, solicitante string) map[string]string {
	return map[string]string{
		"NUMERO_CORTE":   strconv.FormatInt(l.Numero, 10),
		"FECHA_CORTE":    fechaLegible(l.FechaCorte),
		"FACTURAS":       strconv.Itoa(rep.Facturas),
		"TRANSFERENCIAS": strconv.Itoa(rep.Transferencias),
		// El total va POR MONEDA. Antes decía «₡…» pasara lo que pasara, así que un corte con
		// dólares le anunciaba a la gerencia un número en colones que el banco nunca iba a debitar.
		"TOTAL":       TotalesLegibles(rep.Totales),
		"SOLICITANTE": solicitante,
	}
}

// avisarCorteAAprobar manda el aviso y devuelve a cuántos les llegó.
//
// Nunca devuelve error: quien llama ya movió el corte y no puede deshacerlo por un correo. Todo
// fallo queda en el log, con a quién no se le pudo avisar.
func (s *Service) avisarCorteAAprobar(ctx context.Context, empresaID string, lote LotePago, solicitante string) int {
	if s.mailer == nil {
		return 0
	}
	destinos, err := s.repo.QuienesApruebanCortes(ctx, empresaID)
	if err != nil {
		s.logWarn("cxp: no se pudo buscar a quién avisarle del corte", err)
		return 0
	}
	if len(destinos) == 0 {
		// No es un error del sistema: es que nadie tiene el permiso. Se dice en el log porque la
		// causa —y el arreglo— están en la pantalla de Usuarios, no acá.
		s.logWarn("cxp: no hay a quién avisarle del corte: nadie activo tiene cxp.aprobar_lote", nil)
		return 0
	}
	// El reporte da las cifras que el aviso nombra. Si falla, se avisa igual con lo que hay: un
	// correo sin el total es peor que uno completo, y mucho mejor que ninguno.
	rep, err := s.ReporteDeLote(ctx, empresaID, lote.ID)
	if err != nil {
		s.logWarn("cxp: no se pudo armar el detalle del corte para el aviso", err)
	}
	asunto, cuerpo := s.textoCorteAAprobar(ctx, empresaID, lote, rep, solicitante)

	avisados := 0
	for _, d := range destinos {
		if _, _, err := s.mailer.EnviarConAdjunto(ctx, empresaID, shared.Sobre{
			Para: d.Email, Asunto: asunto, Cuerpo: cuerpo,
		}); err != nil {
			s.logWarn("cxp: no se le pudo avisar del corte a "+d.Email, err)
			continue
		}
		avisados++
	}
	return avisados
}

// textoCorteAAprobar arma el correo desde la plantilla, con el texto de fábrica como respaldo.
func (s *Service) textoCorteAAprobar(ctx context.Context, empresaID string, l LotePago, rep ReporteLote, solicitante string) (string, string) {
	valores := ValoresDelCorteAAprobar(l, rep, solicitante)
	if s.plantillas != nil {
		if asunto, cuerpo, err := s.plantillas.Armar(ctx, empresaID, plantillas.ClaveCxPCorteAAprobar, valores); err == nil {
			return asunto, cuerpo
		}
	}
	t, _ := plantillas.TipoPorClave(plantillas.ClaveCxPCorteAAprobar)
	return plantillas.Render(t.AsuntoDefault, valores), plantillas.Render(t.CuerpoDefault, valores)
}

// logWarn deja constancia sin tumbar nada. `err` puede venir nil cuando lo que hay que anotar no
// es una falla sino una condición —«nadie tiene el permiso»—.
func (s *Service) logWarn(msg string, err error) {
	if s.log == nil {
		return
	}
	if err != nil {
		s.log.Warn(msg, zap.Error(err))
		return
	}
	s.log.Warn(msg)
}
