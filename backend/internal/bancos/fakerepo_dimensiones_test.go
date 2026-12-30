package bancos

import (
	"context"

	"github.com/shopspring/decimal"
)

// Stubs de fakeRepo para las dimensiones del gasto y el presupuesto. Devuelven lo que el test siembre.

func (f *fakeRepo) ListarSedes(context.Context, string, bool) ([]Sede, error) {
	return f.sedes, nil
}

func (f *fakeRepo) CrearSede(_ context.Context, _, nombre, codigo string) (Sede, error) {
	s := Sede{ID: "sede-" + nombre, Nombre: nombre, Codigo: codigo, Activo: true}
	f.sedes = append(f.sedes, s)
	return s, nil
}

func (f *fakeRepo) ActualizarSede(context.Context, string, string, string, string) error { return nil }

func (f *fakeRepo) CambiarActivoSede(context.Context, string, string, bool) error { return nil }

func (f *fakeRepo) DepartamentosActivos(context.Context, string, bool) ([]Departamento, error) {
	return f.departamentos, nil
}

func (f *fakeRepo) AsignarDimensionesClasificacion(_ context.Context, _, clasifID, deptoID, sedeID string) (int, error) {
	f.dimClasif = [3]string{clasifID, deptoID, sedeID}
	return f.movsDeClasif, nil
}

func (f *fakeRepo) AsignarDimensionesMovimiento(_ context.Context, _, movID, deptoID, sedeID string) error {
	f.dimMov = [3]string{movID, deptoID, sedeID}
	return nil
}

func (f *fakeRepo) GastoPorDimension(_ context.Context, _, _, _, agruparPor string) ([]GastoDimension, error) {
	f.agrupoPor = agruparPor
	return f.gastoDim, nil
}

// El mismo gasto abierto por mes. Nil por defecto: con eso `partirGastoPorCobertura` conserva el
// total, que es el comportamiento anterior, y las pruebas viejas de control siguen midiendo lo
// que medían. Las que prueban la cobertura parcial siembran este campo a propósito.
func (f *fakeRepo) GastoPorDimensionYMes(context.Context, string, string, string, string) ([]GastoDimensionMes, error) {
	return f.gastoDimMes, nil
}

// Guarda la VENTANA pedida además del id: el recorte por días del mes se aplica en el SQL, así que
// lo único que se puede probar sin base es que el service se la pase al repositorio —y que la
// apague cuando no corresponde—.
func (f *fakeRepo) PartidasDeDimension(_ context.Context, _, _, _, _, dimID string, ventana VentanaDeDias) ([]GastoPartidaDimension, error) {
	f.pidioDimID = dimID
	f.pidioVentana = ventana
	return f.partidasDim, nil
}

func (f *fakeRepo) PresupuestoDelRango(context.Context, string, string, string) ([]PresupuestoLinea, error) {
	return f.presupuesto, nil
}

func (f *fakeRepo) GuardarPresupuesto(_ context.Context, _, deptoID, clasifID, periodo, monto, _, _ string) error {
	f.presuGuardado = [3]string{deptoID, periodo, monto}
	f.presuClasifID = clasifID
	return nil
}

func (f *fakeRepo) GuardarPresupuestoEnMeses(_ context.Context, _, deptoID, clasifID string, periodos []string, monto, _, _ string) (int, int, error) {
	f.presuMeses = periodos
	f.presuClasifID = clasifID
	// Se guarda también en presuGuardado, con el PRIMER mes, para que una prueba pueda comprobar
	// que el monto y el departamento llegaron bien sin tener que mirar dos campos.
	if len(periodos) > 0 {
		f.presuGuardado = [3]string{deptoID, periodos[0], monto}
	}
	return f.presuCreados, f.presuReemplazados, nil
}

func (f *fakeRepo) BorrarPresupuesto(_ context.Context, _, _, clasifID, _ string) error {
	f.presuClasifID = clasifID
	return nil
}

// ── Administración del catálogo de departamentos ─────────────────────────────

func (f *fakeRepo) CrearDepartamento(_ context.Context, _, nombre, codigo string) (Departamento, error) {
	d := Departamento{ID: "dep-" + nombre, Nombre: nombre, Codigo: codigo, Activo: true}
	f.departamentos = append(f.departamentos, d)
	return d, nil
}

func (f *fakeRepo) ActualizarDepartamento(context.Context, string, string, string, string) error {
	return nil
}

func (f *fakeRepo) CambiarActivoDepartamento(_ context.Context, _, _ string, activo bool) error {
	f.deptoActivo = activo
	return nil
}

func (f *fakeRepo) UsoDeDepartamento(context.Context, string, string) (UsoDepartamento, error) {
	return f.usoDepto, nil
}

func (f *fakeRepo) EliminarDepartamento(context.Context, string, string) error {
	f.deptoEliminado = true
	return nil
}

func (f *fakeRepo) UsoDeSede(context.Context, string, string) (UsoDepartamento, error) {
	return f.usoDepto, nil
}

func (f *fakeRepo) EliminarSede(context.Context, string, string) error {
	f.sedeEliminada = true
	return nil
}

// ── Presupuesto de INGRESO (mig 0116) ───────────────────────────────────────────────────────
//
// Los stubs devuelven lo que el test siembre. La lógica que de verdad importa —la asimetría del
// semáforo y el resultado presupuestado— es PURA y se prueba sin repositorio, en
// presupuesto_ingreso_test.go.

func (f *fakeRepo) MetasDeIngreso(context.Context, string, string, string) ([]MetaIngreso, error) {
	return f.metasIngreso, nil
}

func (f *fakeRepo) GuardarMetaIngreso(_ context.Context, _, clasifID, periodo, monto, _, _ string) error {
	f.metaGuardada = [3]string{clasifID, periodo, monto}
	return nil
}

func (f *fakeRepo) BorrarMetaIngreso(_ context.Context, _, clasifID, periodo string) error {
	f.metaBorrada = [2]string{clasifID, periodo}
	return nil
}

func (f *fakeRepo) IngresoRealPorLinea(context.Context, string, string, string) ([]FilaIngreso, error) {
	return f.ingresoReal, nil
}

func (f *fakeRepo) IngresoYGastoReal(context.Context, string, string, string) (decimal.Decimal, decimal.Decimal, error) {
	return f.ingresoTotal, f.gastoTotal, nil
}

func (f *fakeRepo) IngresoHistorico(context.Context, string, string, string) ([]FilaIngreso, error) {
	return f.ingresoHistorico, nil
}

func (f *fakeRepo) NaturalezaDeClasificacion(context.Context, string, string) (string, error) {
	if f.naturalezaClasif == "" {
		return NaturalezaIngreso, nil
	}
	return f.naturalezaClasif, nil
}

func (f *fakeRepo) RealPorMesDelAnio(_ context.Context, _ string, _ int, amb AmbitoOutlook) (map[string][2]decimal.Decimal, error) {
	f.ambitosPedidos = append(f.ambitosPedidos, amb)
	if amb.Hay() && f.realPorMesAmbito != nil {
		return f.realPorMesAmbito, nil
	}
	return f.realPorMes, nil
}

func (f *fakeRepo) MetasPorMesDelAnio(_ context.Context, _ string, _ int, amb AmbitoOutlook) (map[string][2]decimal.Decimal, error) {
	if amb.Hay() && f.metasPorMesAmbito != nil {
		return f.metasPorMesAmbito, nil
	}
	return f.metasPorMes, nil
}

func (f *fakeRepo) NombreDelAmbito(context.Context, string, AmbitoOutlook) (string, error) {
	return f.nombreAmbito, f.errNombreAmbito
}

// El alcance de «Mi presupuesto» (mig 0124). `areasDelUsuario` es nil por defecto, que es el caso
// que importa: un doble que devolviera áreas por accidente haría pasar una prueba de recorte que
// en realidad no recorta nada.
func (f *fakeRepo) AreasDelUsuario(context.Context, string, string) ([]AreaDelUsuario, error) {
	return f.areasDelUsuario, nil
}

// El alcance de la mitad de ingreso (mig 0125). Nil por defecto, igual que el de gasto: un doble
// que devolviera partidas por accidente haría pasar una prueba de recorte que no recorta nada.
func (f *fakeRepo) PartidasDeIngresoDelUsuario(context.Context, string, string) ([]PartidaDelUsuario, error) {
	return f.partidasDeIngresoDelUsuario, nil
}

// El calendario real de la empresa. Nil por defecto: una empresa recién instalada no tiene nada
// cargado, y es el caso en que el selector tiene que seguir funcionando.
func (f *fakeRepo) PeriodosConMovimiento(context.Context, string) ([]string, error) {
	return f.periodosConMovimiento, nil
}

// ── El alcance por persona, desde la ficha del usuario ───────────────────────────────────────
//
// `usuarioDeLaEmpresa` arranca en FALSE a propósito: «esa persona no es de esta empresa» es el
// caso que hay que probar, y un doble que dijera que sí por omisión dejaría pasar una prueba de
// aislamiento que en realidad no aísla nada.

func (f *fakeRepo) UsuarioDeLaEmpresa(_ context.Context, empresaID, usuarioID string) (string, string, bool, error) {
	f.pidioUsuarioDeEmpresa = append(f.pidioUsuarioDeEmpresa, empresaID+"/"+usuarioID)
	if !f.usuarioDeLaEmpresa {
		return "", "", false, nil
	}
	return "Jefe de prueba", "jefe@prueba.local", true, nil
}

func (f *fakeRepo) PermisosDeAlcanceDelUsuario(context.Context, string, string) (bool, bool, error) {
	return f.puedeVerPresupuesto, f.puedeVerIngreso, nil
}

func (f *fakeRepo) GuardarAreasDelUsuario(_ context.Context, _, _ string, areas []AreaAsignada) error {
	f.areasGuardadas = areas
	return nil
}

func (f *fakeRepo) GuardarPartidasDeIngresoDelUsuario(_ context.Context, _, _ string, ids []string) error {
	f.partidasGuardadas = ids
	return nil
}

func (f *fakeRepo) NaturalezasDeClasificaciones(context.Context, string, []string) (map[string]string, error) {
	return f.naturalezas, nil
}

// ── La marca por empresa (mig 0126) ──────────────────────────────────────────────────────────

func (f *fakeRepo) MarcaDeLaEmpresa(context.Context, string) (MarcaDeEmpresa, error) {
	return f.marca, nil
}

// Sin logotipo por defecto: es el estado de cualquier empresa recién instalada, y el que la
// pantalla tiene que resolver cayendo a la insignia del grupo.
func (f *fakeRepo) LogoDeLaEmpresa(context.Context, string) (LogoDeEmpresa, error) {
	if f.logo.Contenido == nil {
		return LogoDeEmpresa{}, ErrSinLogo
	}
	return f.logo, nil
}

func (f *fakeRepo) GuardarColorMarca(_ context.Context, _, color string) error {
	f.colorGuardado = color
	f.marca.ColorMarca = color
	return nil
}

func (f *fakeRepo) GuardarLogo(_ context.Context, _, tipo, nombre string, contenido []byte) error {
	f.logo = LogoDeEmpresa{Contenido: contenido, Tipo: tipo, Nombre: nombre}
	f.marca.TieneLogo = true
	f.marca.LogoTipo = tipo
	return nil
}

func (f *fakeRepo) BorrarLogo(context.Context, string) error {
	f.logo = LogoDeEmpresa{}
	f.marca.TieneLogo = false
	f.marca.LogoTipo = ""
	return nil
}

func (f *fakeRepo) EventosDePresupuesto(_ context.Context, _, deptoID string, limite int) ([]EventoAuditoriaCrudo, error) {
	f.pidioAuditoriaDepto = deptoID
	f.pidioAuditoriaLimite = limite
	return f.eventosPresupuesto, nil
}
