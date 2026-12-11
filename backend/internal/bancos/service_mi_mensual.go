package bancos

// El mes a mes del área, del lado del negocio. El porqué está en mi_mensual.go.

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

// MiPresupuestoMesAMes arma la tabla mes a mes de un área de la persona.
//
// Mismas guardas que el desglose: sin alcance corta, y el área pedida tiene que ser suya.
//
// El gasto sale de `PartidasDeDimension` —el mismo cálculo de Finanzas, que ya trae la serie
// mensual por partida— sumado por mes. Pedir el gasto por otro camino daría un segundo número
// para la misma pregunta.
// LA VENTANA DE DÍAS APAGA LA COMPARACIÓN, y por eso el presupuesto no se consulta siquiera: se
// declara por mes completo, así que medirlo contra seis días daría «se pasó» o «no llegó» en todos
// los meses —el mismo error del «658 %» de arriba, con el denominador cubriendo otra cosa que el
// numerador—. Con la ventana puesta la tabla informa lo gastado y nada más, y el aviso lo dice.
func (s *Service) MiPresupuestoMesAMes(ctx context.Context, empresaID, usuarioID, desde, hasta, departamentoID string, ventana VentanaDeDias) (MiPresupuestoMensual, error) {
	areas, err := s.repo.AreasDelUsuario(ctx, empresaID, usuarioID)
	if err != nil {
		return MiPresupuestoMensual{}, err
	}
	if len(areas) == 0 {
		return MiPresupuestoMensual{}, ErrSinAlcanceDePresupuesto
	}
	if !EsAreaDeLaPersona(areas, departamentoID) {
		return MiPresupuestoMensual{}, ErrAreaFueraDeMiAlcance
	}

	partidas, err := s.PartidasDeDimension(ctx, empresaID, desde, hasta, "departamento", departamentoID, ventana)
	if err != nil {
		return MiPresupuestoMensual{}, err
	}
	gastos, movs := gastoPorMes(partidas)

	// Sin ventana: el presupuesto de cada mes. Con ventana: ninguno, que es como `ConstruirMesesDeArea`
	// ya sabe comportarse —informa el gasto y no calcula consumido—. El aviso se reemplaza abajo,
	// porque el de «no hay presupuesto cargado» sería falso: lo hay, no es comparable.
	var presupuestos map[string]decimal.Decimal
	if !ventana.Activa() {
		lineas, err := s.repo.PresupuestoDelRango(ctx, empresaID, desde, hasta)
		if err != nil {
			return MiPresupuestoMensual{}, err
		}
		presupuestos = presupuestoPorMes(lineas, departamentoID)
	}

	salud, err := s.repo.SaludMeses(ctx, empresaID, desde, hasta)
	if err != nil {
		return MiPresupuestoMensual{}, err
	}

	// Los umbrales del mes a mes son los MISMOS de la empresa: si el semáforo del rango dice
	// «excedido» al 100 %, el del mes no puede decirlo al 90.
	politica, err := s.repo.PoliticaDePresupuesto(ctx, empresaID)
	if err != nil {
		return MiPresupuestoMensual{}, err
	}

	res := ConstruirMesesDeArea(time.Now(), desde, hasta, presupuestos, gastos, movs,
		saludPorPeriodo(salud), UmbralesDe(politica))
	if ventana.Activa() {
		res.Ventana = &ventana
		res.Aviso = AvisoDeVentana(ventana, false)
	}
	res.DepartamentoID = departamentoID
	for _, a := range areas {
		if a.DepartamentoID == departamentoID {
			res.Departamento = a.Departamento
			break
		}
	}
	return res, nil
}

// gastoPorMes suma las series de todas las partidas del área.
func gastoPorMes(partidas []GastoPartidaDimension) (map[string]decimal.Decimal, map[string]int) {
	gastos := make(map[string]decimal.Decimal, 24)
	movs := make(map[string]int, 24)
	for _, p := range partidas {
		for _, m := range p.Meses {
			g, err := decimal.NewFromString(m.Gasto)
			if err != nil {
				// Un monto ilegible es un mes que no se puede sumar; se omite en vez de contaminar
				// el total con un cero que se leería como «no se gastó».
				continue
			}
			gastos[m.Periodo] = gastos[m.Periodo].Add(g)
			movs[m.Periodo] += m.Movs
		}
	}
	return gastos, movs
}

// presupuestoPorMes toma SOLO el total del departamento, no los subpresupuestos por partida.
//
// `PresupuestoDelRango` devuelve las dos clases de fila mezcladas y avisa que sumarlas contaría
// doble: el total del depto lleva `ClasificacionID` vacío y el subpresupuesto lo lleva con valor.
func presupuestoPorMes(lineas []PresupuestoLinea, departamentoID string) map[string]decimal.Decimal {
	out := make(map[string]decimal.Decimal, 24)
	for _, l := range lineas {
		if l.DepartamentoID != departamentoID || l.ClasificacionID != "" {
			continue
		}
		m, err := decimal.NewFromString(l.Monto)
		if err != nil {
			continue
		}
		out[l.Periodo] = m
	}
	return out
}

// MiIngresoMesAMes arma la tabla mes a mes de las partidas de ingreso de la persona.
//
// Misma forma que la de gasto, con la meta en lugar del presupuesto. El signo NO se invierte acá:
// el estado de ingreso sale de `estadoDeIngreso`, que ya sabe que superar la meta es lo bueno.
// La ventana de días apaga la META por la misma razón que apaga el presupuesto del gasto: se
// declara por mes completo. Ver el comentario de `MiPresupuestoMesAMes`.
func (s *Service) MiIngresoMesAMes(ctx context.Context, empresaID, usuarioID, desde, hasta string, ventana VentanaDeDias) (MiIngresoMensual, error) {
	partidas, err := s.repo.PartidasDeIngresoDelUsuario(ctx, empresaID, usuarioID)
	if err != nil {
		return MiIngresoMensual{}, err
	}
	if len(partidas) == 0 {
		return MiIngresoMensual{}, ErrSinPartidasDeIngreso
	}

	series, err := s.repo.SeriePorPartida(ctx, empresaID, desde, hasta, ventana)
	if err != nil {
		return MiIngresoMensual{}, err
	}
	reales, movs := ingresoPorMes(RecortarSerieAMisPartidas(series, partidas))

	var metas map[string]decimal.Decimal
	if !ventana.Activa() {
		metasCrudas, err := s.repo.MetasDeIngreso(ctx, empresaID, desde, hasta)
		if err != nil {
			return MiIngresoMensual{}, err
		}
		metas = metaPorMes(metasCrudas, partidas)
	}

	salud, err := s.repo.SaludMeses(ctx, empresaID, desde, hasta)
	if err != nil {
		return MiIngresoMensual{}, err
	}

	res := ConstruirMesesDeIngreso(time.Now(), desde, hasta, metas, reales, movs, saludPorPeriodo(salud))
	if ventana.Activa() {
		res.Ventana = &ventana
		res.Aviso = AvisoDeVentana(ventana, true)
	}
	return res, nil
}

// saludPorPeriodo indexa la salud de clasificación por «YYYY-MM».
//
// La salud va DE LA EMPRESA ENTERA y no del área: lo sin clasificar no tiene departamento ni
// partida, así que no hay forma de preguntarle a quién le faltaba. Lo que NO viaja a la pantalla
// es el conteo: decirle «5.007 movimientos sin clasificar» a un jefe que ve 40 líneas suyas es el
// mismo error que ya se corrigió una vez en «Mi ingreso».
func saludPorPeriodo(salud []SaludMes) map[string]SaludMes {
	out := make(map[string]SaludMes, len(salud))
	for _, sm := range salud {
		out[sm.Periodo] = sm
	}
	return out
}

// ingresoPorMes suma las series de las partidas de la persona.
func ingresoPorMes(series []TendenciaPartida) (map[string]decimal.Decimal, map[string]int) {
	reales := make(map[string]decimal.Decimal, 24)
	movs := make(map[string]int, 24)
	for _, s := range series {
		for _, p := range s.Serie {
			m, err := decimal.NewFromString(p.Monto)
			if err != nil {
				continue
			}
			reales[p.Periodo] = reales[p.Periodo].Add(m)
			movs[p.Periodo] += p.Movs
		}
	}
	return reales, movs
}

// metaPorMes suma las metas de LAS PARTIDAS DE LA PERSONA, mes a mes.
//
// El recorte va acá y no en la consulta por la misma razón que en el resto de estas pantallas:
// se reusa el cálculo de Finanzas y se recorta después, en un solo lugar y a la vista.
func metaPorMes(metas []MetaIngreso, partidas []PartidaDelUsuario) map[string]decimal.Decimal {
	mias := make(map[string]bool, len(partidas))
	for _, p := range partidas {
		mias[p.ClasificacionID] = true
	}
	out := make(map[string]decimal.Decimal, 24)
	for _, m := range metas {
		if m.ClasificacionID == "" || !mias[m.ClasificacionID] {
			continue
		}
		v, err := decimal.NewFromString(m.Monto)
		if err != nil {
			continue
		}
		out[m.Periodo] = out[m.Periodo].Add(v)
	}
	return out
}
