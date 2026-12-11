package bancos

// La marca de cada empresa, del lado del negocio. El porqué está en marca.go.

import "context"

// MarcaDeEmpresaActiva devuelve la marca para pintar la aplicación.
func (s *Service) MarcaDeEmpresaActiva(ctx context.Context, empresaID string) (MarcaDeEmpresa, error) {
	return s.repo.MarcaDeLaEmpresa(ctx, empresaID)
}

// LogoDeEmpresaActiva devuelve los bytes del logotipo.
func (s *Service) LogoDeEmpresaActiva(ctx context.Context, empresaID string) (LogoDeEmpresa, error) {
	return s.repo.LogoDeLaEmpresa(ctx, empresaID)
}

// GuardarColorDeMarca valida y guarda el color de la empresa.
func (s *Service) GuardarColorDeMarca(ctx context.Context, empresaID, color string) (MarcaDeEmpresa, error) {
	limpio, err := NormalizarColorMarca(color)
	if err != nil {
		return MarcaDeEmpresa{}, err
	}
	if err := s.repo.GuardarColorMarca(ctx, empresaID, limpio); err != nil {
		return MarcaDeEmpresa{}, err
	}
	return s.repo.MarcaDeLaEmpresa(ctx, empresaID)
}

// GuardarLogoDeMarca valida el archivo y lo guarda.
//
// El tipo sale del NOMBRE del archivo, no de lo que declaró el navegador: el `Content-Type` de un
// multipart lo pone quien sube.
func (s *Service) GuardarLogoDeMarca(ctx context.Context, empresaID, nombre string, contenido []byte) (MarcaDeEmpresa, error) {
	tipo, err := ValidarLogo(nombre, contenido)
	if err != nil {
		return MarcaDeEmpresa{}, err
	}
	if err := s.repo.GuardarLogo(ctx, empresaID, tipo, nombre, contenido); err != nil {
		return MarcaDeEmpresa{}, err
	}
	return s.repo.MarcaDeLaEmpresa(ctx, empresaID)
}

// QuitarLogoDeMarca borra el logotipo; la empresa vuelve a la insignia del grupo.
func (s *Service) QuitarLogoDeMarca(ctx context.Context, empresaID string) (MarcaDeEmpresa, error) {
	if err := s.repo.BorrarLogo(ctx, empresaID); err != nil {
		return MarcaDeEmpresa{}, err
	}
	return s.repo.MarcaDeLaEmpresa(ctx, empresaID)
}
