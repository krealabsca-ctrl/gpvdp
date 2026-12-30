package bancos

// Servicio de las dimensiones del gasto (departamento y sede) y del presupuesto por departamento.
//
// La pregunta que contesta esta pantalla es «¿este departamento se está gastando de más?», y para
// que la respuesta sea confiable hacen falta dos cosas que acá se hacen explícitas:
//
//  1. **El gasto sin dueño se muestra, no se reparte.** Lo que no tiene departamento asignado va en
//     su propia fila «(sin asignar)». Repartirlo o esconderlo haría que los departamentos con dueño
//     parecieran más chicos de lo que son.
//  2. **Un mes a medio clasificar consume menos presupuesto del que consumió.** Es el mismo
//     guardarraíl del análisis de partidas: si el mes está al 40 % clasificado, el «consumido» está
//     subestimado y presentarlo como verdad invita a gastar sobre un presupuesto ya agotado. Se dice
//     en la misma respuesta, no en una nota al pie.

import (
	"context"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/gpvdp/erp/internal/shared"
)

var (
	// ErrSedeNoEncontrada indica que la sede no existe o no es de la empresa.
	ErrSedeNoEncontrada = errors.New("bancos: sede no encontrada")
	// ErrPresupuestoNoEncontrado indica que no había presupuesto para ese departamento y mes.
	ErrPresupuestoNoEncontrado = errors.New("bancos: no hay presupuesto para ese departamento en ese mes")
	// ErrDimensionInvalida indica que se pidió agrupar por algo que no es una dimensión.
	ErrDimensionInvalida = errors.New("bancos: solo se puede agrupar por departamento o por sede")
	// ErrPresupuestoNegativo indica un monto imposible.
	ErrPresupuestoNegativo = errors.New("bancos: el presupuesto no puede ser negativo")
	// ErrNombreRequerido indica que falta el nombre de una entrada de catálogo.
	ErrNombreRequerido = errors.New("bancos: el nombre es obligatorio")
	// ErrDepartamentoNoEncontrado indica que el departamento no existe o no es de la empresa.
	ErrDepartamentoNoEncontrado = errors.New("bancos: departamento no encontrado")
)

// Cómo se puede agrupar el gasto.
const (
	AgruparPorDepartamento = "departamento"
	AgruparPorSede         = "sede"
	// AgruparPorGerencia NO es una tercera consulta: se calcula por departamento y se pliega
	// hacia arriba (ver `plegarEnGerencias`). Una consulta paralela podría dar un total de
	// gerencia distinto de la suma de sus departamentos, y entonces ninguna de las dos se usa.
	AgruparPorGerencia = "gerencia"
)

// Sede es un lugar físico del negocio (sucursal, camposanto, plaza).
type Sede struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Codigo string `json:"codigo"`
	Activo bool   `json:"activo"`
}

// Departamento es un área de la empresa. La tabla es UNA (migración 0026, llegó con CxP) y se
// administra desde los dos módulos: no hay dos catálogos que puedan contradecirse, solo dos puertas.
type Departamento struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Codigo string `json:"codigo"`
	Activo bool   `json:"activo"`
	// GerenciaID / Gerencia: a qué gerencia sube (mig 0130). Vacío = sin atribuir, que es un
	// estado legítimo. Viajan en el catálogo para que la pantalla que reparte departamentos
	// pueda mostrar la atribución actual sin una segunda consulta.
	GerenciaID string `json:"gerencia_id"`
	Gerencia   string `json:"gerencia"`
}

// GastoDimension es el gasto de un departamento (o sede) en el rango.
type GastoDimension struct {
	// ID vacío = la fila «(sin asignar)».
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Movs   int    `json:"movs"`
	Gasto  string `json:"gasto"`
}

// GastoDimensionMes es el gasto de una dimensión en UN mes.
//
// Hace falta para comparar lo comparable: el presupuesto se carga mes a mes y puede cubrir solo
// parte del rango, así que el semáforo tiene que mirar el gasto de ESOS meses y no el de todos.
type GastoDimensionMes struct {
	ID      string `json:"id"`
	Periodo string `json:"periodo"`
	Movs    int    `json:"movs"`
	Gasto   string `json:"gasto"`
}

// GastoPartidaDimension es en qué partida gastó un departamento, y de dónde salió esa atribución.
type GastoPartidaDimension struct {
	// ClasificacionID vacío = el gasto sin clasificar. Viaja para poder asignarle dimensiones o
	// subpresupuesto sin tener que adivinar la partida por su nombre.
	ClasificacionID string `json:"clasificacion_id"`
	Concepto        string `json:"concepto"`
	Clasificacion   string `json:"clasificacion"`
	Movs            int    `json:"movs"`
	Gasto           string `json:"gasto"`
	// Origen: MOVIMIENTO | FACTURA | PARTIDA | SIN_ASIGNAR. Sin esto no se sabe dónde corregir.
	Origen        string `json:"origen"`
	OrigenLegible string `json:"origen_legible"`
	// Subpresupuesto autorizado para esta partida en el rango. "0.00" = no se definió ninguno.
	Subpresupuesto string `json:"subpresupuesto"`
	// Disponible y ConsumidoPct quedan vacíos si no hay subpresupuesto: sin monto autorizado, un
	// porcentaje de consumo no significa nada.
	Disponible   string `json:"disponible"`
	ConsumidoPct string `json:"consumido_pct"`
	// Estado: SIN_PRESUPUESTO | EN_RANGO | ALERTA | EXCEDIDO (los mismos del departamento).
	Estado string `json:"estado"`

	// ── El default ACTUAL de la partida, para poder corregirlo ─────────────
	//
	// No es lo mismo que el departamento de la fila: la fila muestra el departamento EFECTIVO
	// (que puede venir del movimiento o de la factura), y esto es lo que tiene escrito la
	// clasificación. Viaja porque la pantalla necesita los DOS para reasignar: el UPDATE escribe
	// `departamento_id` y `sede_id` juntos, así que mandar el departamento con la sede vacía le
	// BORRARÍA la sede a la partida sin que nadie lo pidiera.
	PartidaDepartamentoID string `json:"partida_departamento_id"`
	PartidaSedeID         string `json:"partida_sede_id"`

	// ── Cuándo se gastó ────────────────────────────────────────────────────
	//
	// El rango puede ser de hasta 12 meses y la fila traía UN solo número. Con eso, «¿en qué partida
	// se fue la plata?» se contestaba y «¿en qué mes?» no: un trimestre donde el gas cayó de 1,7 M a
	// 294 K se veía idéntico a uno parejo. Las dos preguntas se hacen juntas al mirar un gasto.
	//
	// Solo los meses CON movimiento, en orden. Un mes sin gasto no viaja: acá «cero» y «no hubo
	// nada» son lo mismo.
	Meses []GastoMes `json:"meses"`
	// MesPico es el mes que concentró más gasto, derivado de Meses. Va resuelto desde el servidor
	// para que la tabla lo muestre sin abrir la fila y sin que cada pantalla lo recalcule distinto.
	// Vacío cuando el rango es de un solo mes: ahí «el mes más alto» no dice nada.
	MesPico string `json:"mes_pico,omitempty"`
}

// GastoMes es lo que una partida gastó en UN mes.
type GastoMes struct {
	// Periodo en YYYY-MM.
	Periodo string `json:"periodo"`
	Movs    int    `json:"movs"`
	Gasto   string `json:"gasto"`
}

// PresupuestoLinea es un monto autorizado en un mes: del departamento completo o de una de sus
// partidas.
type PresupuestoLinea struct {
	DepartamentoID string `json:"departamento_id"`
	Departamento   string `json:"departamento"`
	Periodo        string `json:"periodo"`
	Monto          string `json:"monto"`
	Nota           string `json:"nota"`
	// ClasificacionID vacío = es el TOTAL del departamento. Con valor = subpresupuesto de esa partida.
	ClasificacionID string `json:"clasificacion_id"`
	Clasificacion   string `json:"clasificacion"`
	Concepto        string `json:"concepto"`
}

// EsTotalDepartamento distingue la línea del total de un subpresupuesto. Sumar las dos clases
// contaría el mismo dinero dos veces, así que quien suma tiene que elegir.
func (l PresupuestoLinea) EsTotalDepartamento() bool { return l.ClasificacionID == "" }

// UsoDepartamento cuenta de qué cuelga una entrada del catálogo. Es lo que decide si se puede
// borrar de verdad o solo desactivar.
type UsoDepartamento struct {
	Facturas          int `json:"facturas"`
	Empleados         int `json:"empleados"`
	Fondos            int `json:"fondos"`
	Validadores       int `json:"validadores"`
	Partidas          int `json:"partidas"`
	Movimientos       int `json:"movimientos"`
	LineasPresupuesto int `json:"lineas_presupuesto"`
}

// Total es cuántas cosas cuelgan en total. Cero = se puede borrar físicamente.
func (u UsoDepartamento) Total() int {
	return u.Facturas + u.Empleados + u.Fondos + u.Validadores +
		u.Partidas + u.Movimientos + u.LineasPresupuesto
}

// Detalle arma la frase que explica por qué no se puede borrar, nombrando solo lo que sí tiene.
func (u UsoDepartamento) Detalle() string {
	var partes []string
	agregar := func(n int, singular, plural string) {
		if n == 1 {
			partes = append(partes, fmt.Sprintf("1 %s", singular))
		} else if n > 1 {
			partes = append(partes, fmt.Sprintf("%d %s", n, plural))
		}
	}
	agregar(u.Facturas, "factura", "facturas")
	agregar(u.Empleados, "empleado", "empleados")
	agregar(u.Fondos, "fondo de caja chica", "fondos de caja chica")
	agregar(u.Validadores, "validador asignado", "validadores asignados")
	agregar(u.Partidas, "partida", "partidas")
	agregar(u.Movimientos, "movimiento bancario", "movimientos bancarios")
	agregar(u.LineasPresupuesto, "línea de presupuesto", "líneas de presupuesto")
	if len(partes) == 0 {
		return ""
	}
	return joinConComas(partes)
}

func joinConComas(partes []string) string {
	switch len(partes) {
	case 1:
		return partes[0]
	default:
		out := ""
		for i, p := range partes {
			switch {
			case i == 0:
				out = p
			case i == len(partes)-1:
				out += " y " + p
			default:
				out += ", " + p
			}
		}
		return out
	}
}

// FilaControl es un departamento con su presupuesto y su gasto real, ya comparados.
type FilaControl struct {
	DepartamentoID string `json:"departamento_id"`
	Departamento   string `json:"departamento"`
	// GerenciaID / Gerencia: a qué gerencia sube este departamento (mig 0130). Vacío = todavía no
	// está atribuido, que es un estado visible y no un error.
	//
	// Agrupando POR gerencia, estos dos campos son la fila misma y `DepartamentoID` queda vacío.
	GerenciaID string `json:"gerencia_id"`
	Gerencia   string `json:"gerencia"`
	// Presupuesto del rango (la suma de los meses pedidos). Vacío si no se definió ninguno.
	Presupuesto string `json:"presupuesto"`
	// MesesConPresupuesto: sobre cuántos meses del rango hay monto definido. Con 0, el «disponible»
	// no significa nada y la pantalla no debe pintar un semáforo.
	MesesConPresupuesto int `json:"meses_con_presupuesto"`
	// Gasto del rango COMPLETO: lo que de verdad se gastó. No se toca, porque por sí solo no
	// miente; lo que mentía era compararlo con un presupuesto que cubre menos meses.
	Gasto string `json:"gasto"`
	Movs  int    `json:"movs"`

	// ── Lo COMPARABLE: solo los meses que tienen presupuesto (17-nov-2026) ──
	//
	// El semáforo dividía el gasto de TODO el rango entre el presupuesto de los meses cargados.
	// Con Logística —₡1.000.000 mensual en 3 de 11 meses— salía «658 %, se pasó», que no es un
	// exceso sino una división entre períodos distintos: mes contra su propio mes, se pasó en
	// julio y agosto y se CORRIGIÓ en setiembre. `Disponible`, `ConsumidoPct` y `Estado` se
	// calculan sobre esto. Cuando el presupuesto cubre el rango entero, es idéntico a `Gasto`.
	GastoComparable string `json:"gasto_comparable"`
	// MesesSinPresupuesto y GastoSinPresupuesto: lo que queda FUERA de la comparación. Va aparte
	// para que no desaparezca; las dos partes suman `Gasto`.
	MesesSinPresupuesto int    `json:"meses_sin_presupuesto"`
	GastoSinPresupuesto string `json:"gasto_sin_presupuesto"`

	// Disponible = presupuesto − gasto COMPARABLE. Negativo = se pasó.
	Disponible string `json:"disponible"`
	// ConsumidoPct del gasto comparable sobre el presupuesto (vacío si no hay presupuesto).
	ConsumidoPct string `json:"consumido_pct"`
	// Estado: SIN_PRESUPUESTO | EN_RANGO | ALERTA | EXCEDIDO.
	Estado string `json:"estado"`
	// Subpresupuestos: cuántas partidas de este departamento tienen monto propio definido.
	Subpresupuestos int `json:"subpresupuestos"`
	// SumaSubpresupuestos es lo repartido por partida. Vacío si no hay ninguna.
	SumaSubpresupuestos string `json:"suma_subpresupuestos"`
	// SinRepartir = presupuesto del departamento − suma de sus subpresupuestos. NEGATIVO significa
	// que el desglose reparte MÁS de lo autorizado, que es el error que hay que ver.
	SinRepartir string `json:"sin_repartir"`

	// Hijos son los departamentos de adentro, y solo vienen agrupando por GERENCIA. Es lo que el
	// GG pidió: el global de la gerencia y su detalle en una sola lectura, sin una segunda vuelta
	// al servidor que pudiera traer otro total.
	Hijos []FilaControl `json:"hijos,omitempty"`
}

// Estados de una fila de control presupuestario.
const (
	CtrlSinPresupuesto = "SIN_PRESUPUESTO"
	CtrlEnRango        = "EN_RANGO"
	CtrlAlerta         = "ALERTA"
	CtrlExcedido       = "EXCEDIDO"
)

// ControlPresupuestario es la respuesta completa de la pantalla.
type ControlPresupuestario struct {
	Desde      string `json:"desde"`
	Hasta      string `json:"hasta"`
	AgruparPor string `json:"agrupar_por"`
	// UmbralAlertaPct / UmbralCriticoPct: los dos cortes del semáforo, ya resueltos. Los fija
	// Finanzas o el GG para TODA la empresa (mig 0130); antes eran un campo de pantalla que cada
	// quien movía y se perdía al salir, así que dos personas leían la misma empresa con criterios
	// distintos sin saberlo.
	UmbralAlertaPct  string `json:"umbral_alerta_pct"`
	UmbralCriticoPct string `json:"umbral_critico_pct"`
	// Politica se devuelve entera para que la pantalla pueda decir si son los de fábrica o los que
	// alguien declaró, y mostrar la nota que dejó.
	Politica PoliticaPresupuesto `json:"politica"`
	Filas    []FilaControl       `json:"filas"`
	// Totales del rango.
	TotalPresupuesto string `json:"total_presupuesto"`
	TotalGasto       string `json:"total_gasto"`
	// SinAsignar: el gasto que no tiene departamento. Va aparte y NO se reparte.
	SinAsignar     string `json:"sin_asignar"`
	SinAsignarMovs int    `json:"sin_asignar_movs"`
	// Meses del rango con su salud de clasificación: un mes a medio clasificar consume menos
	// presupuesto del que consumió.
	Meses []SaludMes `json:"meses"`
	// Aviso explica en una frase por qué el control puede no ser confiable (vacío = está bien).
	Aviso string `json:"aviso"`
}

// dimensionValida deja pasar solo las dos dimensiones reales. El valor llega del cliente y se
// concatena en el SQL: validarlo acá es lo que impide que se pueda inyectar algo por ese camino.
func dimensionValida(v string) bool {
	return v == AgruparPorDepartamento || v == AgruparPorSede || v == AgruparPorGerencia
}

// Sedes devuelve el catálogo de sedes de la empresa.
func (s *Service) Sedes(ctx context.Context, empresaID string, incluirInactivas bool) ([]Sede, error) {
	return s.repo.ListarSedes(ctx, empresaID, incluirInactivas)
}

// DepartamentosDeLaEmpresa devuelve el catálogo de departamentos (administrado en CxP).
func (s *Service) DepartamentosDeLaEmpresa(ctx context.Context, empresaID string, incluirInactivos bool) ([]Departamento, error) {
	return s.repo.DepartamentosActivos(ctx, empresaID, incluirInactivos)
}

// CrearSede agrega una sede al catálogo.
func (s *Service) CrearSede(ctx context.Context, empresaID, nombre, codigo, usuarioID string) (Sede, error) {
	if nombre == "" {
		return Sede{}, ErrNombreRequerido
	}
	sd, err := s.repo.CrearSede(ctx, empresaID, nombre, codigo)
	if err != nil {
		return Sede{}, err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "sede", EntidadID: &sd.ID,
		Accion: "CREAR_SEDE", UsuarioID: &usuarioID,
		ValorNuevo: map[string]string{"nombre": nombre, "codigo": codigo},
	})
	return sd, nil
}

// ActualizarSede renombra una sede.
func (s *Service) ActualizarSede(ctx context.Context, empresaID, sedeID, nombre, codigo, usuarioID string) error {
	if nombre == "" {
		return ErrNombreRequerido
	}
	if err := s.repo.ActualizarSede(ctx, empresaID, sedeID, nombre, codigo); err != nil {
		return err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "sede", EntidadID: &sedeID,
		Accion: "ACTUALIZAR_SEDE", UsuarioID: &usuarioID,
		ValorNuevo: map[string]string{"nombre": nombre, "codigo": codigo},
	})
	return nil
}

// CambiarActivoSede da de baja o revive una sede.
func (s *Service) CambiarActivoSede(ctx context.Context, empresaID, sedeID string, activo bool, usuarioID string) error {
	if err := s.repo.CambiarActivoSede(ctx, empresaID, sedeID, activo); err != nil {
		return err
	}
	accion := "DESACTIVAR_SEDE"
	if activo {
		accion = "ACTIVAR_SEDE"
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "sede", EntidadID: &sedeID,
		Accion: accion, UsuarioID: &usuarioID,
	})
	return nil
}

// AsignarDimensionesClasificacion define el departamento y la sede POR DEFECTO de una partida, y
// devuelve cuántos movimientos quedan atribuidos por ese solo cambio.
//
// Queda en auditoría porque mueve la atribución de toda la historia de esa partida: si mañana un
// departamento aparece gastando el doble, este evento explica por qué.
func (s *Service) AsignarDimensionesClasificacion(ctx context.Context, empresaID, clasifID, deptoID, sedeID, usuarioID string) (int, error) {
	n, err := s.repo.AsignarDimensionesClasificacion(ctx, empresaID, clasifID, deptoID, sedeID)
	if err != nil {
		return 0, err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "clasificacion", EntidadID: &clasifID,
		Accion: "ASIGNAR_DIMENSIONES_PARTIDA", UsuarioID: &usuarioID,
		ValorNuevo: map[string]any{
			"departamento_id": deptoID, "sede_id": sedeID, "movimientos_afectados": n,
		},
	})
	return n, nil
}

// AsignarDimensionesMovimiento escribe la excepción de un movimiento puntual.
func (s *Service) AsignarDimensionesMovimiento(ctx context.Context, empresaID, movID, deptoID, sedeID, usuarioID string) error {
	if err := s.repo.AsignarDimensionesMovimiento(ctx, empresaID, movID, deptoID, sedeID); err != nil {
		return err
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "movimiento_bancario", EntidadID: &movID,
		Accion: "ASIGNAR_DIMENSIONES_MOVIMIENTO", UsuarioID: &usuarioID,
		ValorNuevo: map[string]string{"departamento_id": deptoID, "sede_id": sedeID},
	})
	return nil
}

// PartidasDeDimension dice en qué partidas gastó un departamento (o sede). `dimID` vacío pide
// justamente el gasto SIN dimensión asignada, que es donde arranca el trabajo de atribuirlo.
//
// `ventana` recorta a unos días del mes (ver `ventana_dias.go`); vacía = el mes entero, que es lo
// que pide Finanzas. OJO: el subpresupuesto que trae cada fila NO se recorta —se declara por mes—,
// así que con la ventana puesta ese número no es comparable contra el gasto. Quien la usa es
// responsable de no mostrarlos juntos; «Mi presupuesto» lo resuelve escondiendo la columna.
func (s *Service) PartidasDeDimension(ctx context.Context, empresaID, desde, hasta, agruparPor, dimID string, ventana VentanaDeDias) ([]GastoPartidaDimension, error) {
	if !dimensionValida(agruparPor) {
		return nil, ErrDimensionInvalida
	}
	// GERENCIA no es un destino válido acá, y rechazarlo importa: la consulta de abajo solo
	// distingue sede de departamento, así que un `agrupar_por=gerencia` caería en la rama de
	// departamento y, con el id de una gerencia, no filtraría nada — devolviendo las partidas de
	// TODA la empresa como si fueran las de esa gerencia. Se entra al detalle por departamento,
	// que es el nivel donde el gasto tiene dueño.
	if agruparPor == AgruparPorGerencia {
		return nil, ErrDimensionInvalida
	}
	filas, err := s.repo.PartidasDeDimension(ctx, empresaID, desde, hasta, agruparPor, dimID, ventana)
	if err != nil {
		return nil, err
	}
	// El semáforo sale de la política de la empresa, no de un campo de pantalla (mig 0130).
	politica, err := s.repo.PoliticaDePresupuesto(ctx, empresaID)
	if err != nil {
		return nil, err
	}
	u := UmbralesDe(politica)
	for i := range filas {
		filas[i].OrigenLegible = EtiquetaOrigenDimension(filas[i].Origen)
		filas[i].Estado = CtrlSinPresupuesto
		filas[i].MesPico = mesPico(filas[i].Meses, desde == hasta)

		// Vacío se lee como «no hay subpresupuesto», igual que el cero: es lo mismo para el usuario y
		// no vale un 500. El SQL manda "0.00" por COALESCE, pero la ausencia no puede depender de eso.
		sub := decimal.Zero
		if filas[i].Subpresupuesto != "" {
			var err error
			if sub, err = decimal.NewFromString(filas[i].Subpresupuesto); err != nil {
				return nil, fmt.Errorf("bancos: subpresupuesto de %s: %w", filas[i].Clasificacion, err)
			}
		}
		gasto, err := decimal.NewFromString(filas[i].Gasto)
		if err != nil {
			return nil, fmt.Errorf("bancos: gasto de %s: %w", filas[i].Clasificacion, err)
		}
		if !sub.IsPositive() {
			// Sin monto autorizado no hay semáforo: el "0.00" que llega del SQL no es un presupuesto
			// de cero, es la ausencia de uno.
			filas[i].Subpresupuesto = ""
			continue
		}
		filas[i].Subpresupuesto = sub.StringFixed(2)
		filas[i].Disponible = sub.Sub(gasto).StringFixed(2)
		consumido := gasto.Div(sub).Mul(decimal.NewFromInt(100))
		filas[i].ConsumidoPct = consumido.StringFixed(1)
		filas[i].Estado = estadoDeConsumo(consumido, u)
	}
	return filas, nil
}

// mesPico devuelve el período con más gasto de la lista.
//
// `rangoDeUnMes` dice si lo que se pidió fue un mes solo: ahí NINGUNA fila nombra un pico, porque
// la columna entera repetiría el mes que ya está en el selector.
//
// LA DISTINCIÓN IMPORTA, y no estaba (corregido el 15-dic-2026). La regla era `len(meses) < 2`, que
// mezcla dos casos muy distintos:
//
//   - El RANGO es de un mes  → decir «el más alto es agosto» no informa. Correcto callarlo.
//   - La PARTIDA tuvo un solo mes DENTRO de un rango largo → decir «agosto» informa muchísimo:
//     esos ₡2,7 M no se repartieron en el año, cayeron todos de una. La columna le ponía «—»,
//     que se lee «no se sabe», y mandaba a la persona a abrir el desglose para encontrar una
//     línea sola que repetía la fila de arriba.
//
// Ante un empate gana el más RECIENTE: si dos meses gastaron igual, el que importa para decidir es
// el último, no el primero.
func mesPico(meses []GastoMes, rangoDeUnMes bool) string {
	if len(meses) == 0 || rangoDeUnMes {
		return ""
	}
	pico, mayor := "", decimal.Zero
	for _, m := range meses {
		v, err := decimal.NewFromString(m.Gasto)
		if err != nil {
			continue // un mes ilegible no puede tumbar la fila entera; simplemente no compite
		}
		if pico == "" || v.GreaterThanOrEqual(mayor) {
			pico, mayor = m.Periodo, v
		}
	}
	return pico
}

// estadoDeConsumo es el semáforo, en un solo lugar.
//
// Los dos cortes salen de la política de la empresa (migración 0130). Antes el «excedido» estaba
// clavado en `gasto > presupuesto`, o sea un crítico fijo en 100 %: una empresa que quiera dar por
// perdida un área recién al 110 % no podía decirlo.
//
// Un borde cambió a propósito: consumir EXACTAMENTE el 100 % ahora cuenta como excedido. Antes
// hacía falta pasarse («gasto > presupuesto»), así que un área que gastó su presupuesto al
// céntimo se mostraba en amarillo. Gastado entero es gastado.
func estadoDeConsumo(consumidoPct decimal.Decimal, u Umbrales) string {
	switch {
	case consumidoPct.GreaterThanOrEqual(u.Critico):
		return CtrlExcedido
	case consumidoPct.GreaterThanOrEqual(u.Aviso):
		return CtrlAlerta
	default:
		return CtrlEnRango
	}
}

// montosPrevios devuelve período→monto de lo que HAY CARGADO HOY para ese departamento y esa
// partida en el rango. Vacío si no hay nada.
//
// Se consulta antes de escribir o borrar para que el evento de auditoría pueda decir de cuánto a
// cuánto cambió el presupuesto. Sin esto, un evento dice «Ana puso ₡5.000.000» y no contesta la
// pregunta que se hace en la reunión —si eso fue subir, bajar o dejarlo igual—; y un borrado no
// deja constancia de cuánto era, porque la fila desaparece.
//
// Reusa la consulta del rango en vez de agregar un método al repositorio: es la misma que la
// pantalla de carga ya hace, y el rango acá es el de un acto (un mes, o el año que se declara).
func (s *Service) montosPrevios(ctx context.Context, empresaID, deptoID, clasifID, desde, hasta string) map[string]string {
	lineas, err := s.repo.PresupuestoDelRango(ctx, empresaID, desde, hasta)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, l := range lineas {
		if l.DepartamentoID == deptoID && l.ClasificacionID == clasifID {
			out[l.Periodo] = l.Monto
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// anteriorDeUnMes arma el valor_anterior de un acto sobre un solo mes.
//
// SE ESCRIBE AUNQUE NO HUBIERA NADA ANTES, con el monto vacío. Así `valor_anterior IS NULL`
// significa una sola cosa —que el evento es de antes de que esto se registrara (15-dic-2026)— y la
// pantalla puede decir «no se registró» sin confundirlo con «no había presupuesto». Si el vacío y
// la ausencia se vieran iguales, cada evento viejo parecería un alta nueva.
func anteriorDeUnMes(previos map[string]string, periodo string) any {
	return map[string]string{"periodo": periodo, "monto": previos[periodo]}
}

// anteriorDeUnRango arma el valor_anterior de una declaración de varios meses.
//
// Lleva el detalle mes a mes y no un solo monto porque los meses pisados no tienen por qué valer
// lo mismo: declarar el año encima de un presupuesto que se había corregido mes a mes borra esas
// correcciones, y el evento es el único lugar donde queda qué se borró.
func anteriorDeUnRango(previos map[string]string, desde, hasta string) any {
	if previos == nil {
		previos = map[string]string{}
	}
	return map[string]any{
		"desde": desde, "hasta": hasta,
		"meses_con_monto": itoa(len(previos)),
		"montos":          previos,
	}
}

// GuardarPresupuesto fija el monto autorizado en un mes. Con `clasifID` vacío es el TOTAL del
// departamento; con valor, el subpresupuesto de esa partida dentro del departamento.
//
// El cuadre entre el total y la suma de sus partidas NO se fuerza acá: bloquear a mitad de la carga
// obligaría a cargar el desglose en un orden concreto (o a subir el total antes de poder repartirlo).
// Se calcula y se muestra en el control, con el número exacto de lo que sobra o falta por repartir.
func (s *Service) GuardarPresupuesto(ctx context.Context, empresaID, deptoID, clasifID, periodo, monto, nota, usuarioID string) error {
	m, err := decimal.NewFromString(monto)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrPresupuestoNegativo, monto)
	}
	if m.IsNegative() {
		return ErrPresupuestoNegativo
	}
	previos := s.montosPrevios(ctx, empresaID, deptoID, clasifID, periodo, periodo)
	if err := s.repo.GuardarPresupuesto(ctx, empresaID, deptoID, clasifID, periodo, m.StringFixed(2), nota, usuarioID); err != nil {
		return err
	}
	accion := "GUARDAR_PRESUPUESTO"
	if clasifID != "" {
		accion = "GUARDAR_SUBPRESUPUESTO"
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "presupuesto_departamento", EntidadID: &deptoID,
		Accion: accion, UsuarioID: &usuarioID,
		ValorAnterior: anteriorDeUnMes(previos, periodo),
		ValorNuevo: map[string]string{
			"periodo": periodo, "monto": m.StringFixed(2), "nota": nota, "clasificacion_id": clasifID,
		},
	})
	return nil
}

// GuardarPresupuestoEnRango fija el MISMO monto mensual en todos los meses del rango.
//
// No reemplaza a GuardarPresupuesto: ese sigue siendo el camino para corregir UN mes, que es lo
// que se hace cuando un mes se sale del patrón. Este es el de declarar el año completo. El porqué
// y el tope están en presupuesto_rango.go.
//
// UN SOLO EVENTO DE AUDITORÍA, NO UNO POR MES. Lo que la persona hizo fue UNA declaración —«el
// presupuesto de Logística para 2027 es ₡1 M por mes»—; partirla en doce eventos idénticos
// enterraría esa decisión entre doce líneas que dicen lo mismo, y el día que alguien audite por
// qué un área tiene ese monto va a encontrar ruido en vez del acto. El evento lleva el rango, el
// monto y cuántas filas se pisaron, que es lo que reconstruye la operación entera.
func (s *Service) GuardarPresupuestoEnRango(ctx context.Context, empresaID, deptoID, clasifID, desde, hasta, monto, nota, usuarioID string) (ResumenPresupuestoGuardado, error) {
	// El monto se valida ANTES de expandir el rango: si viene negativo, no tiene sentido averiguar
	// en cuántos meses no se va a escribir.
	m, err := decimal.NewFromString(monto)
	if err != nil {
		return ResumenPresupuestoGuardado{}, fmt.Errorf("%w: %q", ErrPresupuestoNegativo, monto)
	}
	if m.IsNegative() {
		return ResumenPresupuestoGuardado{}, ErrPresupuestoNegativo
	}
	meses, err := MesesDelPresupuesto(desde, hasta)
	if err != nil {
		return ResumenPresupuestoGuardado{}, err
	}
	previos := s.montosPrevios(ctx, empresaID, deptoID, clasifID, desde, hasta)
	creados, reemplazados, err := s.repo.GuardarPresupuestoEnMeses(
		ctx, empresaID, deptoID, clasifID, meses, m.StringFixed(2), nota, usuarioID)
	if err != nil {
		return ResumenPresupuestoGuardado{}, err
	}
	accion := "GUARDAR_PRESUPUESTO_RANGO"
	if clasifID != "" {
		accion = "GUARDAR_SUBPRESUPUESTO_RANGO"
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "presupuesto_departamento", EntidadID: &deptoID,
		Accion: accion, UsuarioID: &usuarioID,
		ValorAnterior: anteriorDeUnRango(previos, desde, hasta),
		ValorNuevo: map[string]string{
			"desde": desde, "hasta": hasta, "meses": itoa(len(meses)),
			"monto": m.StringFixed(2), "nota": nota, "clasificacion_id": clasifID,
			"creados": itoa(creados), "reemplazados": itoa(reemplazados),
		},
	})
	return ResumenPresupuestoGuardado{
		Desde: desde, Hasta: hasta, Meses: len(meses),
		Creados: creados, Reemplazados: reemplazados,
	}, nil
}

// BorrarPresupuesto quita un monto autorizado. Con `clasifID` vacío borra el total del departamento;
// los subpresupuestos de sus partidas quedan, y el control los muestra como «repartido sin total».
func (s *Service) BorrarPresupuesto(ctx context.Context, empresaID, deptoID, clasifID, periodo, usuarioID string) error {
	// EL MONTO SE LEE ANTES DE BORRARLO: después ya no existe. Este es el único momento en que se
	// puede dejar constancia de cuánto era lo que se quitó.
	previos := s.montosPrevios(ctx, empresaID, deptoID, clasifID, periodo, periodo)
	if err := s.repo.BorrarPresupuesto(ctx, empresaID, deptoID, clasifID, periodo); err != nil {
		return err
	}
	accion := "BORRAR_PRESUPUESTO"
	if clasifID != "" {
		accion = "BORRAR_SUBPRESUPUESTO"
	}
	s.audit.Registrar(ctx, shared.Evento{
		EmpresaID: &empresaID, Entidad: "presupuesto_departamento", EntidadID: &deptoID,
		Accion: accion, UsuarioID: &usuarioID,
		ValorAnterior: anteriorDeUnMes(previos, periodo),
		ValorNuevo:    map[string]string{"periodo": periodo, "clasificacion_id": clasifID},
	})
	return nil
}

// PresupuestoDelRango devuelve las líneas de presupuesto cargadas en el rango.
func (s *Service) PresupuestoDelRango(ctx context.Context, empresaID, desde, hasta string) ([]PresupuestoLinea, error) {
	return s.repo.PresupuestoDelRango(ctx, empresaID, desde, hasta)
}

// ControlPresupuestario cruza el gasto real con el presupuesto del rango.
//
// El presupuesto solo existe por DEPARTAMENTO (decisión del usuario: se empieza por ahí). Cuando se
// agrupa por sede, las columnas de presupuesto quedan vacías y la pantalla lo dice: es mejor que
// inventar un presupuesto por sede que nadie autorizó.
func (s *Service) ControlPresupuestario(ctx context.Context, empresaID, desde, hasta, agruparPor string) (ControlPresupuestario, error) {
	if !dimensionValida(agruparPor) {
		return ControlPresupuestario{}, ErrDimensionInvalida
	}
	// Agrupar por GERENCIA es calcular por departamento y plegar hacia arriba. Así el total de
	// una gerencia es por construcción la suma de sus áreas (ver control_gerencias.go).
	if agruparPor == AgruparPorGerencia {
		return s.controlPorGerencia(ctx, empresaID, desde, hasta)
	}
	// El semáforo sale de la política de la empresa, no de un campo de pantalla (mig 0130).
	politica, err := s.repo.PoliticaDePresupuesto(ctx, empresaID)
	if err != nil {
		return ControlPresupuestario{}, err
	}
	u := UmbralesDe(politica)

	gasto, err := s.repo.GastoPorDimension(ctx, empresaID, desde, hasta, agruparPor)
	if err != nil {
		return ControlPresupuestario{}, err
	}
	// El mismo gasto, abierto por mes: es lo que permite comparar contra el presupuesto SOLO en
	// los meses que lo tienen cargado, en vez de dividir once meses de gasto entre tres de
	// presupuesto.
	gastoMensual, err := s.repo.GastoPorDimensionYMes(ctx, empresaID, desde, hasta, agruparPor)
	if err != nil {
		return ControlPresupuestario{}, err
	}
	porDimYMes := map[string]map[string]GastoDimensionMes{}
	for _, g := range gastoMensual {
		if porDimYMes[g.ID] == nil {
			porDimYMes[g.ID] = map[string]GastoDimensionMes{}
		}
		porDimYMes[g.ID][g.Periodo] = g
	}
	salud, err := s.repo.SaludMeses(ctx, empresaID, desde, hasta)
	if err != nil {
		return ControlPresupuestario{}, err
	}
	for i := range salud {
		pct, _ := decimal.NewFromString(salud[i].PctClasificado)
		salud[i].Comparable = salud[i].Movs > 0 &&
			pct.GreaterThanOrEqual(decimal.NewFromFloat(umbralClasificadoComparable))
	}

	// El presupuesto solo aplica agrupando por departamento.
	//
	// Las líneas vienen de dos clases y se acumulan SEPARADAS: el total del departamento
	// (clasificacion_id vacío) y el desglose por partida. Sumarlas juntas duplicaría el mismo dinero y
	// haría aparecer presupuesto que nadie autorizó.
	presu := map[string]decimal.Decimal{}
	meses := map[string]int{}
	// mesesDe: QUÉ meses tiene presupuestados cada departamento, no solo cuántos. Es lo que
	// permite sumar el gasto de esos meses y comparar lo comparable.
	mesesDe := map[string]map[string]bool{}
	sub := map[string]decimal.Decimal{}
	subN := map[string]int{}
	var lineas []PresupuestoLinea
	if agruparPor == AgruparPorDepartamento {
		var err error
		lineas, err = s.repo.PresupuestoDelRango(ctx, empresaID, desde, hasta)
		if err != nil {
			return ControlPresupuestario{}, err
		}
		partidasVistas := map[string]bool{}
		for _, l := range lineas {
			m, err := decimal.NewFromString(l.Monto)
			if err != nil {
				return ControlPresupuestario{}, fmt.Errorf("bancos: monto de presupuesto de %s en %s: %w", l.Departamento, l.Periodo, err)
			}
			if l.EsTotalDepartamento() {
				presu[l.DepartamentoID] = presu[l.DepartamentoID].Add(m)
				meses[l.DepartamentoID]++
				if mesesDe[l.DepartamentoID] == nil {
					mesesDe[l.DepartamentoID] = map[string]bool{}
				}
				mesesDe[l.DepartamentoID][l.Periodo] = true
				continue
			}
			sub[l.DepartamentoID] = sub[l.DepartamentoID].Add(m)
			// Se cuentan PARTIDAS distintas, no líneas: la misma partida con monto en tres meses del
			// rango es un subpresupuesto, no tres.
			if k := l.DepartamentoID + "|" + l.ClasificacionID; !partidasVistas[k] {
				partidasVistas[k] = true
				subN[l.DepartamentoID]++
			}
		}
	}

	// Filas arranca como slice VACÍO y no nil: un slice nil de Go se serializa como `null`, y en el
	// navegador `null.map()` rompe la pantalla entera. Pasó de verdad al abrir esta pantalla con cero
	// departamentos atribuidos, que es justamente el estado inicial de cualquier empresa.
	out := ControlPresupuestario{
		Desde: desde, Hasta: hasta, AgruparPor: agruparPor,
		UmbralAlertaPct: u.Aviso.StringFixed(0), UmbralCriticoPct: u.Critico.StringFixed(0),
		Politica: politica, Meses: salud,
		Filas: []FilaControl{},
	}
	totalPresu, totalGasto := decimal.Zero, decimal.Zero

	for _, g := range gasto {
		gastoDec, err := decimal.NewFromString(g.Gasto)
		if err != nil {
			return ControlPresupuestario{}, fmt.Errorf("bancos: gasto de %s: %w", g.Nombre, err)
		}
		totalGasto = totalGasto.Add(gastoDec)

		// El gasto sin dueño va aparte y NO se reparte entre los departamentos.
		if g.ID == "" {
			out.SinAsignar = gastoDec.StringFixed(2)
			out.SinAsignarMovs = g.Movs
			continue
		}

		fila := FilaControl{
			DepartamentoID: g.ID, Departamento: g.Nombre,
			Gasto: gastoDec.StringFixed(2), Movs: g.Movs,
			MesesConPresupuesto: meses[g.ID],
			Estado:              CtrlSinPresupuesto,
			Presupuesto:         "",
			Disponible:          "",
			ConsumidoPct:        "",
		}
		if p, hay := presu[g.ID]; hay && p.IsPositive() {
			totalPresu = totalPresu.Add(p)
			// SOLO el gasto de los meses presupuestados. Lo demás se informa aparte: comparar el
			// gasto de once meses contra el presupuesto de tres no da un exceso, da un número sin
			// significado (así salía «658 %»).
			comparable, sinPresup, mesesSin := partirGastoPorCobertura(
				porDimYMes[g.ID], mesesDe[g.ID], gastoDec)

			fila.Presupuesto = p.StringFixed(2)
			fila.GastoComparable = comparable.StringFixed(2)
			fila.GastoSinPresupuesto = sinPresup.StringFixed(2)
			fila.MesesSinPresupuesto = mesesSin
			fila.Disponible = p.Sub(comparable).StringFixed(2)
			consumido := comparable.Div(p).Mul(decimal.NewFromInt(100))
			fila.ConsumidoPct = consumido.StringFixed(1)
			fila.Estado = estadoDeConsumo(consumido, u)
		}
		ponerSubpresupuesto(&fila, presu[g.ID], sub[g.ID], subN[g.ID])
		out.Filas = append(out.Filas, fila)
	}

	// Los departamentos con presupuesto y CERO gasto no aparecen en el gasto real, y son justamente
	// los que hay que ver: tienen plata autorizada sin usar. Se agregan con gasto en cero.
	if agruparPor == AgruparPorDepartamento {
		vistos := map[string]bool{}
		for _, f := range out.Filas {
			vistos[f.DepartamentoID] = true
		}
		agregados := map[string]bool{}
		for _, l := range lineas {
			if vistos[l.DepartamentoID] || agregados[l.DepartamentoID] {
				continue
			}
			p := presu[l.DepartamentoID]
			if !p.IsPositive() {
				continue
			}
			totalPresu = totalPresu.Add(p)
			agregados[l.DepartamentoID] = true
			fila := FilaControl{
				DepartamentoID: l.DepartamentoID, Departamento: l.Departamento,
				Presupuesto: p.StringFixed(2), MesesConPresupuesto: meses[l.DepartamentoID],
				Gasto: "0.00", Movs: 0,
				// Sin un solo movimiento, lo comparable también es cero y no hay nada fuera.
				GastoComparable: "0.00", GastoSinPresupuesto: "0.00",
				Disponible: p.StringFixed(2), ConsumidoPct: "0.0", Estado: CtrlEnRango,
			}
			ponerSubpresupuesto(&fila, p, sub[l.DepartamentoID], subN[l.DepartamentoID])
			out.Filas = append(out.Filas, fila)
		}
	}

	out.TotalPresupuesto = totalPresu.StringFixed(2)
	out.TotalGasto = totalGasto.StringFixed(2)
	out.Aviso = avisoControl(out, salud)
	return out, nil
}

// partirGastoPorCobertura separa el gasto de un departamento en dos: el de los meses que tienen
// presupuesto cargado y el de los que no.
//
// Devuelve además cuántos meses CON GASTO quedaron fuera de la comparación. No cuenta los meses
// vacíos del rango: un mes sin gasto ni presupuesto no es información que nadie necesite ver.
//
// Si el presupuesto cubre todos los meses con gasto, `comparable` es el gasto entero y nada
// cambia respecto del cálculo anterior. El arreglo solo actúa donde había desajuste.
func partirGastoPorCobertura(
	porMes map[string]GastoDimensionMes,
	mesesConPresupuesto map[string]bool,
	gastoTotal decimal.Decimal,
) (comparable, sinPresupuesto decimal.Decimal, mesesSin int) {
	// Sin detalle mensual no se puede partir: se conserva el total, que es el comportamiento
	// anterior. Pasa si la consulta mensual no trajo filas para esta dimensión.
	if len(porMes) == 0 {
		return gastoTotal, decimal.Zero, 0
	}
	for periodo, g := range porMes {
		m, err := decimal.NewFromString(g.Gasto)
		if err != nil {
			continue
		}
		if mesesConPresupuesto[periodo] {
			comparable = comparable.Add(m)
			continue
		}
		sinPresupuesto = sinPresupuesto.Add(m)
		mesesSin++
	}
	return comparable, sinPresupuesto, mesesSin
}

// ponerSubpresupuesto llena el cuadre del desglose de una fila.
//
// `SinRepartir` negativo es el hallazgo que justifica todo esto: el desglose por partida reparte MÁS
// de lo que el departamento tiene autorizado, así que alguna partida va a quedar sin plata aunque el
// semáforo del departamento diga «en rango».
func ponerSubpresupuesto(fila *FilaControl, total, repartido decimal.Decimal, n int) {
	if n == 0 {
		return
	}
	fila.Subpresupuestos = n
	fila.SumaSubpresupuestos = repartido.StringFixed(2)
	fila.SinRepartir = total.Sub(repartido).StringFixed(2)
}

// avisoControl dice en una frase por qué el control puede no ser confiable.
func avisoControl(c ControlPresupuestario, salud []SaludMes) string {
	var partes []string

	// Lo más grave primero: un mes a medio clasificar consume MENOS presupuesto del que consumió, y
	// eso invita a seguir gastando sobre un presupuesto que en realidad ya está agotado.
	flojos := 0
	for _, m := range salud {
		if m.Movs > 0 && !m.Comparable {
			flojos++
		}
	}
	if flojos > 0 {
		partes = append(partes, fmt.Sprintf(
			"%d mes(es) del rango están parcialmente clasificados: el gasto mostrado es menor que el real y el consumo del presupuesto queda subestimado",
			flojos))
	}
	// El MONTO no se escribe en la frase: el backend no formatea moneda y un decimal crudo dentro de
	// una oración («141172906.75 en 720 movimientos») se lee peor que el número ya formateado que la
	// pantalla muestra al lado. Acá va el hecho; el monto es un campo aparte.
	if sa, _ := decimal.NewFromString(c.SinAsignar); sa.IsPositive() {
		partes = append(partes, fmt.Sprintf(
			"%d movimiento(s) de gasto no tienen departamento asignado y no se imputan a ningún área",
			c.SinAsignarMovs))
	}
	if c.AgruparPor == AgruparPorSede {
		partes = append(partes, "el presupuesto se define por departamento, no por sede: esta vista muestra únicamente el gasto real")
	}
	// Los departamentos sin gerencia. Se dice porque su gasto NO está dentro de ninguna gerencia:
	// quien lee solo las filas de gerencia ve un total menor que el de la empresa, y sin esta
	// frase lo natural es concluir que se gastó menos, no que falta configurar el organigrama.
	if c.AgruparPor == AgruparPorGerencia {
		for _, f := range c.Filas {
			if f.GerenciaID == "" && f.Gerencia == RotuloSinGerencia {
				partes = append(partes, fmt.Sprintf(
					"%d departamento(s) no están atribuidos a ninguna gerencia: su gasto se informa en una fila aparte y no suma a ninguna gerencia",
					len(f.Hijos)))
				break
			}
		}
	}
	// El desglose que reparte más de lo autorizado se dice acá aunque el semáforo del departamento
	// esté en verde: es un problema del presupuesto, no del gasto, y no se ve mirando el consumo.
	sobregirados := 0
	for _, f := range c.Filas {
		if f.SinRepartir == "" {
			continue
		}
		if sr, err := decimal.NewFromString(f.SinRepartir); err == nil && sr.IsNegative() {
			sobregirados++
		}
	}
	if sobregirados > 0 {
		partes = append(partes, fmt.Sprintf(
			"en %d departamento(s) los subpresupuestos por partida superan el monto autorizado al departamento",
			sobregirados))
	}
	// El presupuesto que no cubre el rango. Sin esta frase, un «192 %» calculado sobre tres meses
	// se lee como si fuera de los once que la persona eligió — que es el malentendido que producía
	// el «658 %» de antes de corregir el cálculo.
	parciales := 0
	for _, f := range c.Filas {
		if f.Presupuesto != "" && f.MesesSinPresupuesto > 0 {
			parciales++
		}
	}
	if parciales > 0 {
		partes = append(partes, fmt.Sprintf(
			"en %d departamento(s) el presupuesto no cubre todo el rango: el porcentaje compara únicamente los meses con presupuesto, y el gasto restante se informa por separado",
			parciales))
	}
	if len(partes) == 0 {
		return ""
	}
	return joinConPunto(partes)
}

func joinConPunto(partes []string) string {
	out := ""
	for i, p := range partes {
		if i > 0 {
			out += " · "
		}
		out += p
	}
	return out + "."
}
