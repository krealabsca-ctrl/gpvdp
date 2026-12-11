package bancos

// El fake de las gerencias y de la política de umbrales (migración 0130).
//
// Guarda lo que recibió, no solo devuelve algo: las pruebas de servicio comprueban QUÉ se le pidió
// al repositorio —si el servicio normalizó los umbrales, si pasó la gerencia vacía al desatribuir—
// y eso no se puede verificar contra un fake que descarta sus argumentos.

import "context"

func (f *fakeRepo) GerenciasDeLaEmpresa(_ context.Context, _ string, soloActivas bool) ([]Gerencia, error) {
	f.pidioSoloActivas = soloActivas
	return f.gerencias, nil
}

func (f *fakeRepo) CrearGerencia(_ context.Context, _, nombre, codigo string) (Gerencia, error) {
	g := Gerencia{ID: "ger-" + nombre, Nombre: nombre, Codigo: codigo, Activo: true}
	f.gerencias = append(f.gerencias, g)
	return g, nil
}

func (f *fakeRepo) ActualizarGerencia(_ context.Context, _, _, nombre, _ string, orden int) error {
	f.gerenciaNombre = nombre
	f.gerenciaOrden = orden
	return nil
}

func (f *fakeRepo) CambiarActivoGerencia(_ context.Context, _, _ string, activo bool) error {
	f.gerenciaActiva = activo
	return nil
}

func (f *fakeRepo) DepartamentosDeGerencia(context.Context, string, string) (int, error) {
	return f.deptosDeGerencia, nil
}

func (f *fakeRepo) EliminarGerencia(context.Context, string, string) error {
	f.gerenciaEliminada = true
	return nil
}

func (f *fakeRepo) AtribuirDepartamento(_ context.Context, _, deptoID, gerenciaID string) error {
	f.atribuyoDepto = deptoID
	f.atribuyoGerencia = gerenciaID
	return nil
}

func (f *fakeRepo) PoliticaDePresupuesto(context.Context, string) (PoliticaPresupuesto, error) {
	// Sin política declarada se devuelve la de fábrica, igual que el repositorio real: si el fake
	// devolviera el cero de Go, las pruebas correrían contra un umbral que la base nunca produce.
	if f.politica.Aviso == "" {
		return PoliticaPresupuesto{
			Aviso: UmbralAvisoPorDefecto, Critico: UmbralCriticoPorDefecto, PorDefecto: true,
		}, nil
	}
	return f.politica, nil
}

func (f *fakeRepo) GuardarPoliticaDePresupuesto(_ context.Context, _, aviso, critico, nota, _ string) error {
	f.guardoAviso = aviso
	f.guardoCritico = critico
	f.guardoNota = nota
	f.politica = PoliticaPresupuesto{Aviso: aviso, Critico: critico, Nota: nota}
	return nil
}

func (f *fakeRepo) GerenciaDeCadaDepartamento(context.Context, string) (map[string]GerenciaBreve, error) {
	return f.deQuienCuelga, nil
}
