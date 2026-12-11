package bancos

// Administrar gerencias y fijar los umbrales con los que se juzga el presupuesto.

import (
	"context"
	"fmt"
	"strings"

	"github.com/gpvdp/erp/internal/shared"
	"github.com/shopspring/decimal"
)

// Gerencias lista el catálogo de la empresa.
func (s *Service) Gerencias(ctx context.Context, empresaID string, soloActivas bool) ([]Gerencia, error) {
	return s.repo.GerenciasDeLaEmpresa(ctx, empresaID, soloActivas)
}

// CrearGerencia agrega una gerencia.
func (s *Service) CrearGerencia(ctx context.Context, empresaID, nombre, codigo, usuarioID string) (Gerencia, error) {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return Gerencia{}, ErrNombreRequerido
	}
	g, err := s.repo.CrearGerencia(ctx, empresaID, nombre, strings.TrimSpace(codigo))
	if err != nil {
		return Gerencia{}, err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "gerencia", EntidadID: &g.ID,
		Accion: "CREAR_GERENCIA", UsuarioID: &usuarioID,
		ValorNuevo: map[string]string{"nombre": nombre, "codigo": codigo},
	})
	return g, nil
}

// ActualizarGerencia la renombra o la reordena.
func (s *Service) ActualizarGerencia(ctx context.Context, empresaID, gerenciaID, nombre, codigo string, orden int, usuarioID string) error {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" {
		return ErrNombreRequerido
	}
	if err := s.repo.ActualizarGerencia(ctx, empresaID, gerenciaID, nombre, strings.TrimSpace(codigo), orden); err != nil {
		return err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "gerencia", EntidadID: &gerenciaID,
		Accion: "ACTUALIZAR_GERENCIA", UsuarioID: &usuarioID,
		ValorNuevo: map[string]string{"nombre": nombre, "codigo": codigo},
	})
	return nil
}

// CambiarActivoGerencia la da de baja o la revive sin tocar sus departamentos.
func (s *Service) CambiarActivoGerencia(ctx context.Context, empresaID, gerenciaID string, activo bool, usuarioID string) error {
	if err := s.repo.CambiarActivoGerencia(ctx, empresaID, gerenciaID, activo); err != nil {
		return err
	}
	accion := "DESACTIVAR_GERENCIA"
	if activo {
		accion = "ACTIVAR_GERENCIA"
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "gerencia", EntidadID: &gerenciaID,
		Accion: accion, UsuarioID: &usuarioID,
	})
	return nil
}

// EliminarGerencia borra una gerencia a la que no le sube ningún departamento.
//
// Con departamentos atribuidos NO se borra: hacerlo los dejaría sin gerencia en silencio y el
// gasto desaparecería de la lectura del GG sin que nadie lo pidiera. El camino es desatribuirlos
// a propósito —uno por uno, viendo cuáles son— o desactivar la gerencia.
func (s *Service) EliminarGerencia(ctx context.Context, empresaID, gerenciaID, usuarioID string) error {
	n, err := s.repo.DepartamentosDeGerencia(ctx, empresaID, gerenciaID)
	if err != nil {
		return err
	}
	if n > 0 {
		return &CatalogoEnUsoError{Detalle: fmt.Sprintf(
			"%d departamento(s) suben a esta gerencia — desactivala, o cambiales la gerencia primero", n)}
	}
	if err := s.repo.EliminarGerencia(ctx, empresaID, gerenciaID); err != nil {
		return err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "gerencia", EntidadID: &gerenciaID,
		Accion: "ELIMINAR_GERENCIA", UsuarioID: &usuarioID,
	})
	return nil
}

// AtribuirDepartamento decide a qué gerencia sube un departamento. Con gerenciaID vacío lo deja
// sin atribuir, que es un estado legítimo y visible, no un error.
func (s *Service) AtribuirDepartamento(ctx context.Context, empresaID, deptoID, gerenciaID, usuarioID string) error {
	gerenciaID = strings.TrimSpace(gerenciaID)
	if err := s.repo.AtribuirDepartamento(ctx, empresaID, deptoID, gerenciaID); err != nil {
		return err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "departamento", EntidadID: &deptoID,
		Accion: "ATRIBUIR_GERENCIA", UsuarioID: &usuarioID,
		ValorNuevo: map[string]string{"gerencia_id": gerenciaID},
	})
	return nil
}

// PoliticaDePresupuesto devuelve los umbrales vigentes de la empresa.
func (s *Service) PoliticaDePresupuesto(ctx context.Context, empresaID string) (PoliticaPresupuesto, error) {
	return s.repo.PoliticaDePresupuesto(ctx, empresaID)
}

// GuardarPoliticaDePresupuesto valida y fija los umbrales.
//
// Se valida acá ADEMÁS de en la base. La base es la que garantiza que nunca entre un par inválido
// —vale también para quien escriba por SQL—; esta validación existe para que la pantalla reciba una
// frase que explique qué está mal, en vez del nombre de un CHECK.
func (s *Service) GuardarPoliticaDePresupuesto(ctx context.Context, empresaID, aviso, critico, nota, usuarioID string) (PoliticaPresupuesto, error) {
	a, err := decimal.NewFromString(strings.TrimSpace(aviso))
	if err != nil {
		return PoliticaPresupuesto{}, ErrUmbralesInvalidos
	}
	c, err := decimal.NewFromString(strings.TrimSpace(critico))
	if err != nil {
		return PoliticaPresupuesto{}, ErrUmbralesInvalidos
	}
	uno, mil := decimal.NewFromInt(1), decimal.NewFromInt(1000)
	if a.LessThan(uno) || a.GreaterThan(mil) || c.LessThan(uno) || c.GreaterThan(mil) {
		return PoliticaPresupuesto{}, ErrUmbralesInvalidos
	}
	// Avisar después de dar el área por perdida no sirve de nada.
	if a.GreaterThan(c) {
		return PoliticaPresupuesto{}, ErrUmbralesInvalidos
	}

	if err := s.repo.GuardarPoliticaDePresupuesto(ctx, empresaID, a.String(), c.String(), strings.TrimSpace(nota), usuarioID); err != nil {
		return PoliticaPresupuesto{}, err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "politica_presupuesto", EntidadID: &empresaID,
		Accion: "FIJAR_UMBRALES", UsuarioID: &usuarioID,
		ValorNuevo: map[string]string{"aviso": a.String(), "critico": c.String()},
	})
	return s.repo.PoliticaDePresupuesto(ctx, empresaID)
}
