package cxc

// EL SERVICIO DEL MOTOR DE MEDICIÓN (mig 0154).
//
// Todo lo que cambia una regla de medición queda AUDITADO. No es burocracia: la meta de un
// equipo y la fecha de salida de una persona deciden cuánta plata se le paga a alguien, y una
// cifra que cambia sin dejar rastro es una cifra que nadie puede defender después.

import (
	"context"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
)

// Indicadores: el catálogo completo de la empresa, apagados incluidos.
//
// APAGADOS INCLUIDOS, a propósito: la pantalla de configuración tiene que poder volver a
// encender lo que se apagó. Una lista que esconde a los inactivos convierte el apagado en un
// camino de ida, y ese defecto ya se cometió en este ERP con los departamentos.
func (s *Service) Indicadores(ctx context.Context, empresaID string) ([]Indicador, error) {
	return s.repo.IndicadoresDe(ctx, empresaID, false)
}

// MetasDeclaradas: todas las metas de la empresa, aplanadas para la pantalla.
func (s *Service) MetasDeclaradas(ctx context.Context, empresaID string) ([]MetaDeclarada, error) {
	m, err := s.repo.MetasDeclaradasDe(ctx, empresaID)
	if err != nil {
		return nil, err
	}
	out := []MetaDeclarada{}
	for ind, porCat := range m.PorCategoria {
		for cat, v := range porCat {
			out = append(out, MetaDeclarada{IndicadorID: ind, CategoriaID: cat, Valor: v.String()})
		}
	}
	for ind, porVen := range m.PorVendedor {
		for ven, v := range porVen {
			out = append(out, MetaDeclarada{IndicadorID: ind, VendedorID: ven, Valor: v.String()})
		}
	}
	return out, nil
}

func (s *Service) CrearIndicador(ctx context.Context, empresaID, usuarioID string, i Indicador) (
	string, error) {

	id, err := s.repo.CrearIndicador(ctx, empresaID, i)
	if err != nil {
		return "", err
	}
	s.auditar(ctx, empresaID, "CREAR_INDICADOR_VENDEDOR", usuarioID, map[string]any{
		"indicador_id": id, "nombre": i.Nombre, "magnitud": i.Magnitud,
		"entre": i.Entre, "direccion": i.Direccion,
	})
	return id, nil
}

func (s *Service) ActualizarIndicador(ctx context.Context, empresaID, usuarioID, id string,
	i Indicador) error {

	if strings.TrimSpace(id) == "" {
		return errors.New("falta el indicador")
	}
	if err := s.repo.ActualizarIndicador(ctx, empresaID, id, i); err != nil {
		return err
	}
	s.auditar(ctx, empresaID, "ACTUALIZAR_INDICADOR_VENDEDOR", usuarioID, map[string]any{
		"indicador_id": id, "nombre": i.Nombre, "magnitud": i.Magnitud,
		"entre": i.Entre, "direccion": i.Direccion, "activo": i.Activo,
	})
	return nil
}

func (s *Service) BorrarIndicador(ctx context.Context, empresaID, usuarioID, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("falta el indicador")
	}
	if err := s.repo.BorrarIndicador(ctx, empresaID, id); err != nil {
		return err
	}
	s.auditar(ctx, empresaID, "BORRAR_INDICADOR_VENDEDOR", usuarioID, map[string]any{
		"indicador_id": id,
	})
	return nil
}

// GuardarMetaVendedor: un nil retira la meta y devuelve el indicador a informativo.
func (s *Service) GuardarMetaVendedor(ctx context.Context, empresaID, usuarioID,
	indicadorID, categoriaID, vendedorID string, valor *decimal.Decimal) error {

	if strings.TrimSpace(indicadorID) == "" {
		return errors.New("falta el indicador")
	}
	if err := s.repo.GuardarMeta(ctx, empresaID, indicadorID, categoriaID, vendedorID, valor); err != nil {
		return err
	}
	// EL RETIRO SE AUDITA IGUAL QUE EL ALTA. Quitar una meta deja de juzgar a alguien, y eso
	// es tan decisión como ponerla: sin rastro, «acá antes había una meta» sería palabra
	// contra palabra.
	detalle := map[string]any{
		"indicador_id": indicadorID, "categoria_id": categoriaID, "vendedor_id": vendedorID,
	}
	accion := "RETIRAR_META_VENDEDOR"
	if valor != nil {
		accion = "GUARDAR_META_VENDEDOR"
		detalle["valor"] = valor.String()
	}
	s.auditar(ctx, empresaID, accion, usuarioID, detalle)
	return nil
}

// MarcarSalidaVendedor lo saca de la operación. La fecha decide hasta cuándo comisiona.
func (s *Service) MarcarSalidaVendedor(ctx context.Context, empresaID, usuarioID,
	vendedorID, fecha string) error {

	if strings.TrimSpace(vendedorID) == "" {
		return errors.New("falta el vendedor")
	}
	if err := s.repo.MarcarSalidaVendedor(ctx, empresaID, vendedorID, fecha); err != nil {
		return err
	}
	s.auditar(ctx, empresaID, "MARCAR_SALIDA_VENDEDOR", usuarioID, map[string]any{
		"vendedor_id": vendedorID, "fecha_salida": fecha,
	})
	return nil
}

func (s *Service) ReactivarVendedor(ctx context.Context, empresaID, usuarioID,
	vendedorID string) error {

	if strings.TrimSpace(vendedorID) == "" {
		return errors.New("falta el vendedor")
	}
	if err := s.repo.ReactivarVendedor(ctx, empresaID, vendedorID); err != nil {
		return err
	}
	s.auditar(ctx, empresaID, "REACTIVAR_VENDEDOR", usuarioID, map[string]any{
		"vendedor_id": vendedorID,
	})
	return nil
}
