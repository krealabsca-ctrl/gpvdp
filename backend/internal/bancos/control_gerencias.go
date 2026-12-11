package bancos

// Plegar el control por departamento hacia arriba, a gerencias.
//
// ── Por qué se pliega y no se consulta aparte ────────────────────────────────
//
// La gerencia NO tiene presupuesto propio: su presupuesto ES la suma del de sus departamentos.
// Podría haberse escrito una consulta que agrupe por gerencia desde el SQL, pero entonces habría
// DOS caminos para el mismo número —el de la pantalla por departamento y el de la pantalla por
// gerencia— y bastaría una diferencia de redondeo, de cobertura de meses o de filtro para que el
// total de una gerencia no cuadre con la suma de sus áreas. Cuando eso pasa, el GG deja de creerle
// a las dos pantallas.
//
// Plegando, el total de la gerencia es por construcción la suma de sus departamentos, incluido el
// recorte a los meses comparables, que es la parte más fácil de hacer distinta sin notarlo.

import (
	"context"

	"github.com/shopspring/decimal"
)

// plegarEnGerencias convierte las filas por departamento en filas por gerencia, dejando cada
// departamento adentro como hijo.
//
// Los departamentos sin gerencia NO se descartan ni se reparten: van a una fila propia, al final.
// Descartarlos haría que la suma de las gerencias fuera menor que el gasto real sin que nada lo
// diga, que es exactamente la clase de número en el que después nadie confía.
func plegarEnGerencias(filas []FilaControl, deQuienCuelga map[string]GerenciaBreve, u Umbrales) []FilaControl {
	orden := []string{}
	porGerencia := map[string][]FilaControl{}
	nombre := map[string]string{}

	for _, f := range filas {
		g := deQuienCuelga[f.DepartamentoID]
		clave := g.ID
		if clave == "" {
			// Clave reservada: no puede chocar con un uuid de gerencia.
			clave = "(sin-gerencia)"
			nombre[clave] = RotuloSinGerencia
		} else {
			nombre[clave] = g.Nombre
		}
		if _, visto := porGerencia[clave]; !visto {
			orden = append(orden, clave)
		}
		// El hijo conserva su gerencia real, para que el detalle pueda rotularse solo. Si no tiene,
		// quedan vacíos: el rótulo «Departamentos sin gerencia asignada» es de la fila madre, y
		// copiarlo al hijo lo haría parecer el NOMBRE de una gerencia que no existe.
		f.GerenciaID, f.Gerencia = g.ID, g.Nombre
		porGerencia[clave] = append(porGerencia[clave], f)
	}

	// La fila de «sin gerencia» va al final: es lo que hay que configurar, no una gerencia más.
	orden = alFinal(orden, "(sin-gerencia)")

	out := make([]FilaControl, 0, len(orden))
	for _, clave := range orden {
		out = append(out, sumarGerencia(clave, nombre[clave], porGerencia[clave], u))
	}
	return out
}

// alFinal mueve una clave al último lugar, si está.
func alFinal(orden []string, clave string) []string {
	out := make([]string, 0, len(orden))
	hay := false
	for _, c := range orden {
		if c == clave {
			hay = true
			continue
		}
		out = append(out, c)
	}
	if hay {
		out = append(out, clave)
	}
	return out
}

// sumarGerencia arma la fila de una gerencia a partir de sus departamentos.
func sumarGerencia(gerenciaID, gerencia string, hijos []FilaControl, u Umbrales) FilaControl {
	fila := FilaControl{
		Gerencia: gerencia,
		Hijos:    hijos,
		Estado:   CtrlSinPresupuesto,
	}
	if gerenciaID != "(sin-gerencia)" {
		fila.GerenciaID = gerenciaID
	}

	presu, gasto, comparable, sinPresup, sub := decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
	mesesCon, mesesSin, subN := 0, 0, 0
	for _, h := range hijos {
		presu = presu.Add(aDecimal(h.Presupuesto))
		gasto = gasto.Add(aDecimal(h.Gasto))
		comparable = comparable.Add(aDecimal(h.GastoComparable))
		sinPresup = sinPresup.Add(aDecimal(h.GastoSinPresupuesto))
		sub = sub.Add(aDecimal(h.SumaSubpresupuestos))
		subN += h.Subpresupuestos
		fila.Movs += h.Movs
		// Meses: se toma el MÁXIMO de los hijos, no la suma. Sumarlos daría «24 meses con
		// presupuesto» en un rango de 12 porque dos departamentos cubren los mismos meses. El
		// máximo responde la pregunta real: de los meses del rango, ¿hasta cuántos están cubiertos
		// en esta gerencia?
		if h.MesesConPresupuesto > mesesCon {
			mesesCon = h.MesesConPresupuesto
		}
		if h.MesesSinPresupuesto > mesesSin {
			mesesSin = h.MesesSinPresupuesto
		}
	}

	fila.Gasto = gasto.StringFixed(2)
	fila.MesesConPresupuesto = mesesCon
	fila.MesesSinPresupuesto = mesesSin
	fila.Subpresupuestos = subN
	if subN > 0 {
		fila.SumaSubpresupuestos = sub.StringFixed(2)
	}

	// Sin presupuesto en NINGÚN departamento, la gerencia no tiene contra qué compararse. Se deja
	// el semáforo apagado en vez de pintar un 0 % que se leería como «va perfecto».
	if !presu.IsPositive() {
		return fila
	}
	fila.Presupuesto = presu.StringFixed(2)
	fila.GastoComparable = comparable.StringFixed(2)
	fila.GastoSinPresupuesto = sinPresup.StringFixed(2)
	fila.Disponible = presu.Sub(comparable).StringFixed(2)
	consumido := comparable.Div(presu).Mul(decimal.NewFromInt(100))
	fila.ConsumidoPct = consumido.StringFixed(1)
	fila.Estado = estadoDeConsumo(consumido, u)
	if subN > 0 {
		fila.SinRepartir = presu.Sub(sub).StringFixed(2)
	}
	return fila
}

// aDecimal lee un monto que puede venir vacío. El vacío es cero: una fila sin presupuesto escribe
// "" y no "0.00", y sumarlo como cero es exactamente lo correcto.
func aDecimal(s string) decimal.Decimal {
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

// controlPorGerencia arma la vista del GG: una fila por gerencia, con sus departamentos adentro.
//
// Reusa `ControlPresupuestario` por departamento entero —consulta, cobertura de meses, salud de
// clasificación, avisos— y solo pliega el resultado. Lo único que se recalcula es el semáforo de
// cada gerencia, que no se puede heredar de ningún hijo.
func (s *Service) controlPorGerencia(ctx context.Context, empresaID, desde, hasta string) (ControlPresupuestario, error) {
	base, err := s.ControlPresupuestario(ctx, empresaID, desde, hasta, AgruparPorDepartamento)
	if err != nil {
		return ControlPresupuestario{}, err
	}
	deQuienCuelga, err := s.repo.GerenciaDeCadaDepartamento(ctx, empresaID)
	if err != nil {
		return ControlPresupuestario{}, err
	}

	base.AgruparPor = AgruparPorGerencia
	base.Filas = plegarEnGerencias(base.Filas, deQuienCuelga, UmbralesDe(base.Politica))
	// Los totales y el gasto sin departamento NO se recalculan: son los mismos de la vista por
	// departamento. Volver a sumarlos acá sería una segunda forma de llegar al mismo número, que
	// es justamente lo que este archivo evita.
	base.Aviso = avisoControl(base, base.Meses)
	return base, nil
}
