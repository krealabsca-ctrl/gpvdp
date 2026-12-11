package cxp

// Cerrar y reabrir el corte de pago (mig 0104). El porqué está en lote_cierre.go.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gpvdp/erp/internal/shared"
)

// ErrFechaDePagoFutura: el corte no se pudo debitar mañana.
var ErrFechaDePagoFutura = errors.New("cxp: la fecha de pago no puede ser futura: el banco no debitó todavía")

// ErrFechaDePagoInvalida: vino algo que no es una fecha.
var ErrFechaDePagoInvalida = errors.New("cxp: la fecha de pago debe venir como AAAA-MM-DD")

// NormalizarFechaDePago deja la fecha en «YYYY-MM-DD», con HOY por defecto.
//
// Vacío = hoy porque el caso normal es cerrar el mismo día que el banco aplicó; pedir la fecha
// siempre sería fricción para nada. Pero una fecha FUTURA se rechaza: haría que una factura
// informe un pago que todavía no ocurrió, y esa pantalla se usa para responderle a un proveedor.
//
// No hay piso: un corte puede cerrarse semanas después y su fecha real sigue siendo la vieja.
func NormalizarFechaDePago(v string, hoy time.Time) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return hoy.Format("2006-01-02"), nil
	}
	f, err := time.Parse("2006-01-02", v)
	if err != nil {
		return "", ErrFechaDePagoInvalida
	}
	// Se compara por DÍA: la hora del reloj no tiene nada que ver con el día que debitó el banco.
	if f.After(time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, time.UTC)) {
		return "", ErrFechaDePagoFutura
	}
	return f.Format("2006-01-02"), nil
}

// CerrarLote da el corte: congela el contenido del lote.
//
// Devuelve además el respaldo bancario del lote —qué facturas suyas siguen sin débito—, porque el
// cierre es el momento natural para preguntarlo: es la misma consulta del hallazgo 3.1 y es la
// única vez que alguien está mirando ese lote con la intención de darlo por terminado. Cerrar NO
// se bloquea por eso: el banco puede ir atrasado y el corte sigue siendo correcto. Se informa.
// `fechaPago` es el día en que el banco debitó, en «YYYY-MM-DD». Vacío = hoy: el caso normal es
// cerrar el mismo día, y obligar a escribir la fecha siempre sería fricción para nada. Lo que NO
// se acepta es una fecha FUTURA: un corte no se pudo debitar mañana, y si se cuela, la factura
// queda informando un pago que todavía no ocurrió.
func (s *Service) CerrarLote(ctx context.Context, empresaID, loteID, usuarioID, fechaPago string) (LotePago, RespaldoDelLote, error) {
	fechaPago, err := NormalizarFechaDePago(fechaPago, time.Now().UTC().Add(offsetCR))
	if err != nil {
		return LotePago{}, RespaldoDelLote{}, err
	}
	n, err := s.repo.CerrarLote(ctx, empresaID, loteID, usuarioID, fechaPago)
	if err != nil {
		return LotePago{}, RespaldoDelLote{}, err
	}
	if n == 0 {
		existe, cerrado, err := s.repo.LoteEstaCerrado(ctx, empresaID, loteID)
		if err != nil {
			return LotePago{}, RespaldoDelLote{}, err
		}
		if !existe {
			return LotePago{}, RespaldoDelLote{}, ErrLoteNoEncontrado
		}
		if cerrado {
			return LotePago{}, RespaldoDelLote{}, ErrLoteYaCerrado
		}
		return LotePago{}, RespaldoDelLote{}, ErrLoteNoEncontrado
	}
	s.auditarLote(ctx, empresaID, loteID, "CERRAR_LOTE", usuarioID, "")

	respaldo, err := s.RespaldoBancarioDelLote(ctx, empresaID, loteID)
	if err != nil {
		return LotePago{}, RespaldoDelLote{}, err
	}
	lote, err := s.lotePorID(ctx, empresaID, loteID)
	return lote, respaldo, err
}

// ReabrirLote vuelve a abrir un corte cerrado, dejando el motivo.
func (s *Service) ReabrirLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (LotePago, error) {
	motivo = strings.TrimSpace(motivo)
	if !MotivoReaperturaValido(motivo) {
		return LotePago{}, ErrMotivoReaperturaRequerido
	}
	n, err := s.repo.ReabrirLote(ctx, empresaID, loteID, usuarioID, motivo)
	if err != nil {
		return LotePago{}, err
	}
	if n == 0 {
		existe, cerrado, err := s.repo.LoteEstaCerrado(ctx, empresaID, loteID)
		if err != nil {
			return LotePago{}, err
		}
		if !existe {
			return LotePago{}, ErrLoteNoEncontrado
		}
		if !cerrado {
			return LotePago{}, ErrLoteNoEstaCerrado
		}
		return LotePago{}, ErrLoteNoEncontrado
	}
	s.auditarLote(ctx, empresaID, loteID, "REABRIR_LOTE", usuarioID, motivo)
	return s.lotePorID(ctx, empresaID, loteID)
}

// DescartarLote bota un corte que todavía no salió de tesorería (mig 0129).
//
// Es el verbo que le faltaba a quien ARMA el corte. La gerencia tenía dos —excluir una factura y
// devolver el corte entero—; tesorería no tenía ninguno, y por eso armar un corte para mirarlo
// dejaba un corte abierto para siempre. El porqué completo está en `lote_descarte.go`.
//
// El estado se consulta ANTES para poder decir qué pasó —«está en aprobación», «ya se cerró»— en
// vez de un «no se pudo» a secas. El UPDATE vuelve a exigir ABIERTO por su cuenta: entre una cosa
// y la otra alguien pudo mandarlo a aprobar.
func (s *Service) DescartarLote(ctx context.Context, empresaID, loteID, usuarioID, motivo string) (LotePago, error) {
	motivo = strings.TrimSpace(motivo)
	if !MotivoDescarteValido(motivo) {
		return LotePago{}, ErrMotivoDescarteRequerido
	}
	estado, existe, err := s.repo.EstadoDelLote(ctx, empresaID, loteID)
	if err != nil {
		return LotePago{}, err
	}
	if !existe {
		return LotePago{}, ErrLoteNoEncontrado
	}
	if estado != LoteAbierto {
		return LotePago{}, ErrLoteNoSeDescartaAprobado
	}
	n, err := s.repo.DescartarLote(ctx, empresaID, loteID, usuarioID, motivo)
	if err != nil {
		return LotePago{}, err
	}
	if n == 0 {
		// Se lo movieron entre la consulta y el UPDATE.
		return LotePago{}, ErrLoteNoSeDescartaAprobado
	}
	s.auditarLote(ctx, empresaID, loteID, "DESCARTAR_LOTE", usuarioID, motivo)
	return s.lotePorID(ctx, empresaID, loteID)
}

// lotePorID devuelve un lote del listado por su id.
//
// Se reusa `ListarLotes` en vez de escribir otra consulta: el lote que devuelve cerrar y reabrir
// tiene que traer exactamente los mismos campos calculados que ve la pantalla —cantidad, total,
// pagadas, rebotadas— o la fila se actualizaría con menos datos de los que tenía.
func (s *Service) lotePorID(ctx context.Context, empresaID, loteID string) (LotePago, error) {
	lotes, err := s.repo.ListarLotes(ctx, empresaID)
	if err != nil {
		return LotePago{}, err
	}
	for _, l := range lotes {
		if l.ID == loteID {
			return l, nil
		}
	}
	return LotePago{}, ErrLoteNoEncontrado
}

// auditarLote registra el evento sobre la entidad `lote_pago`, con el motivo cuando lo hay.
//
// Entidad propia y no `documento_cxp`: cerrar un corte no es un hecho de ninguna factura en
// particular, y colgarlo de una las dejaría a las otras sin rastro.
func (s *Service) auditarLote(ctx context.Context, empresaID, loteID, accion, usuarioID, motivo string) {
	if s.audit == nil {
		return
	}
	ev := shared.Evento{
		EmpresaID: &empresaID, Entidad: "lote_pago", EntidadID: &loteID, Accion: accion, UsuarioID: &usuarioID,
	}
	if strings.TrimSpace(motivo) != "" {
		ev.ValorNuevo = map[string]string{"nota": strings.TrimSpace(motivo)}
	}
	s.audit.Registrar(ctx, ev)
}
