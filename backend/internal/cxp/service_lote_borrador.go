package cxp

// Trabajar el corte mientras es un borrador. El porqué está en `lote_borrador.go`.

import (
	"context"
	"fmt"
	"strings"
)

// AgregarAlLote suma facturas a un corte abierto.
//
// Devuelve el lote ya actualizado y CUÁNTAS entraron, que no siempre son todas: una factura que
// ya está en otro corte, o que no está programada, no califica. Quien llama necesita el número
// para poder decirlo —callar que de 12 entraron 9 es cómo se paga de menos sin que nadie lo note—.
func (s *Service) AgregarAlLote(ctx context.Context, empresaID, loteID string, ids []string, usuarioID string) (LotePago, int, error) {
	if len(ids) == 0 {
		return LotePago{}, 0, ErrSinFacturasQueAgregar
	}
	estado, existe, err := s.repo.EstadoDelLote(ctx, empresaID, loteID)
	if err != nil {
		return LotePago{}, 0, err
	}
	if !existe {
		return LotePago{}, 0, ErrLoteNoEncontrado
	}
	if estado != LoteAbierto {
		return LotePago{}, 0, ErrLoteNoEsBorrador
	}
	// Las APROBADAS se programan con la fecha del corte antes de entrar, igual que al crearlo: si
	// no, «aprobada» nunca podría sumarse a un corte ya armado y habría que rehacerlo.
	lote, err := s.lotePorID(ctx, empresaID, loteID)
	if err != nil {
		return LotePago{}, 0, err
	}
	if _, err := s.repo.ProgramarAprobados(ctx, empresaID, ids, lote.FechaCorte); err != nil {
		return LotePago{}, 0, err
	}
	n, err := s.repo.AgregarAlLote(ctx, empresaID, loteID, ids)
	if err != nil {
		return LotePago{}, 0, err
	}
	if n == 0 {
		return LotePago{}, 0, ErrSinFacturasQueAgregar
	}
	s.auditarLote(ctx, empresaID, loteID, "AGREGAR_AL_LOTE", usuarioID,
		fmt.Sprintf("%d factura(s)", n))
	actualizado, err := s.lotePorID(ctx, empresaID, loteID)
	return actualizado, int(n), err
}

// QuitarDelLote saca una factura del borrador. No es excluir: ver `lote_borrador.go`.
func (s *Service) QuitarDelLote(ctx context.Context, empresaID, loteID, documentoID, usuarioID string) (LotePago, error) {
	estado, existe, err := s.repo.EstadoDelLote(ctx, empresaID, loteID)
	if err != nil {
		return LotePago{}, err
	}
	if !existe {
		return LotePago{}, ErrLoteNoEncontrado
	}
	if estado != LoteAbierto {
		return LotePago{}, ErrLoteNoEsBorrador
	}
	n, err := s.repo.QuitarDelLote(ctx, empresaID, loteID, documentoID)
	if err != nil {
		return LotePago{}, err
	}
	if n == 0 {
		return LotePago{}, ErrFacturaNoEstaEnElBorrador
	}
	// La auditoría cuelga de la FACTURA, igual que al excluir: es un hecho de esa factura —salió
	// del corte— y es en su expediente donde alguien va a preguntar por qué no se pagó el viernes.
	s.auditarConNota(ctx, empresaID, "documento_cxp", documentoID, "QUITAR_DEL_BORRADOR", usuarioID, "")
	return s.lotePorID(ctx, empresaID, loteID)
}

// CambiarFechaDeCorte mueve la fecha del borrador y reprograma sus facturas.
//
// Usa `FechaISOValida`, el mismo verificador de forma del resto del módulo, para no tener dos
// ideas de qué es una fecha en el mismo paquete.
func (s *Service) CambiarFechaDeCorte(ctx context.Context, empresaID, loteID, fecha, usuarioID string) (LotePago, error) {
	fecha = strings.TrimSpace(fecha)
	if !FechaISOValida(fecha) {
		return LotePago{}, ErrFechaDeCorteInvalida
	}
	estado, existe, err := s.repo.EstadoDelLote(ctx, empresaID, loteID)
	if err != nil {
		return LotePago{}, err
	}
	if !existe {
		return LotePago{}, ErrLoteNoEncontrado
	}
	if estado != LoteAbierto {
		return LotePago{}, ErrLoteNoEsBorrador
	}
	n, err := s.repo.CambiarFechaDeCorte(ctx, empresaID, loteID, fecha)
	if err != nil {
		return LotePago{}, err
	}
	if n == 0 {
		return LotePago{}, ErrLoteNoEsBorrador
	}
	s.auditarLote(ctx, empresaID, loteID, "CAMBIAR_FECHA_DE_CORTE", usuarioID, fecha)
	return s.lotePorID(ctx, empresaID, loteID)
}
