package cxc

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
)

// ─────────────────────────────────────────────────────────────────────────────────────────────
// LO QUE HABRÍA QUE PAGAR DEL MES.
//
// Pedido por la Jefatura el 28-dic-2026: «si tuviera que pagar comisiones de noviembre bajo la
// lógica que le mencioné, cuánto pagaría».
//
// La lógica es la del arrastre, y acá NO se vuelve a escribir: se llama a la misma función que
// dibuja el detalle de cada vendedor. Una segunda fórmula para la misma plata daría dos cifras
// distintas para lo mismo en dos pantallas, y la primera pregunta sería cuál de las dos se paga.
//
// ─────────────────────────────── LO QUE SE PUEDE PAGAR Y LO QUE NO ───────────────────────────
//
// Van DOS totales, y la diferencia no es un detalle:
//
//   · «Le toca» es todo lo que la regla reconoce.
//   · «Se puede pagar» deja fuera las cosechas INCIERTAS: ventas anteriores al primer cobro
//     cargado y sin «hasta cuándo pagó», donde el sistema no sabe cuántas de las cuatro cuotas
//     ya se habían pagado antes. Reconocerlas otra vez sería pagar dos veces la misma venta.
//
// Una planilla se arma con la segunda. La primera es el techo.
// ─────────────────────────────────────────────────────────────────────────────────────────────

// ComisionDeVendedor: lo que le tocaría a una persona por el período.
type ComisionDeVendedor struct {
	VendedorID string `json:"vendedor_id"`
	Nombre     string `json:"nombre"`

	// La regla con la que se calculó, para que la cifra se pueda explicar sin abrir el código.
	ParticipacionPct  string `json:"participacion_pct"`
	CuotasReconocidas int    `json:"cuotas_reconocidas"`
	DeDondeSale       string `json:"de_donde_sale"`

	Entro       decimal.Decimal `json:"entro"`
	Reconocible decimal.Decimal `json:"reconocible"`
	Descontado  decimal.Decimal `json:"descontado"`
	LeToca      decimal.Decimal `json:"le_toca"`
	// LeTocaCierto: la parte que se puede pagar sin revisar nada más.
	LeTocaCierto decimal.Decimal `json:"le_toca_cierto"`
	// PorRevisar: la diferencia entre las dos. Se nombra aparte porque un cero acá es lo que
	// autoriza a pagar la planilla completa, y hay que poder verlo de un vistazo.
	PorRevisar decimal.Decimal `json:"por_revisar"`
}

// ComisionesDelPeriodo: la planilla del mes, con el total que de verdad se puede pagar.
type ComisionesDelPeriodo struct {
	Desde string `json:"desde"`
	Hasta string `json:"hasta"`

	Vendedores []ComisionDeVendedor `json:"vendedores"`

	TotalEntro       decimal.Decimal `json:"total_entro"`
	TotalReconocible decimal.Decimal `json:"total_reconocible"`
	TotalDescontado  decimal.Decimal `json:"total_descontado"`
	TotalLeToca      decimal.Decimal `json:"total_le_toca"`
	TotalCierto      decimal.Decimal `json:"total_cierto"`
	TotalPorRevisar  decimal.Decimal `json:"total_por_revisar"`

	// DesdeCuandoHayCobros: antes de esta fecha el sistema no sabe qué se pagó. Es la razón de
	// que exista «por revisar», así que viaja con la cifra y no en una nota aparte.
	DesdeCuandoHayCobros string `json:"desde_cuando_hay_cobros"`
}

// ComisionesDelPeriodoDe arma la planilla de un rango, vendedor por vendedor.
//
// Va UNA CONSULTA POR VENDEDOR a propósito, llamando al mismo arrastre de la pantalla. Cada
// persona puede tener su propio porcentaje y su propio tope de cuotas —excepción suya, su
// categoría, o el valor de la empresa—, así que no hay una sola cifra que sirva para todos; y
// resolver eso dentro de una consulta única obligaría a reescribir la fórmula acá.
func (r *pgRepository) ComisionesDelPeriodoDe(
	ctx context.Context, empresaID, desde, hasta string,
) (ComisionesDelPeriodo, error) {
	out := ComisionesDelPeriodo{Desde: desde, Hasta: hasta, Vendedores: []ComisionDeVendedor{}}

	// Los vendedores con algo que mostrar en el período: o entró plata de sus ventas, o
	// colocaron en él. Quien no tiene ni lo uno ni lo otro no va en la planilla.
	const q = `
		SELECT DISTINCT v.id, v.nombre
		  FROM cxc_vendedor v
		 WHERE v.empresa_id = $1::uuid
		   AND (
		     EXISTS (SELECT 1 FROM contrato_cxc c
		              JOIN cobro_cxc k ON k.contrato_id = c.id
		             WHERE c.vendedor_id = v.id AND c.empresa_id = $1::uuid
		               AND k.fecha_pago BETWEEN $2::date AND $3::date)
		     OR EXISTS (SELECT 1 FROM contrato_cxc c
		                 WHERE c.vendedor_id = v.id AND c.empresa_id = $1::uuid
		                   AND c.fecha_inicial BETWEEN $2::date AND $3::date)
		   )
		 ORDER BY v.nombre`

	filas, err := r.pool.Query(ctx, q, empresaID, desde, hasta)
	if err != nil {
		return out, fmt.Errorf("cxc: vendedores del período: %w", err)
	}

	type quien struct{ id, nombre string }
	var gente []quien
	for filas.Next() {
		var g quien
		if err := filas.Scan(&g.id, &g.nombre); err != nil {
			filas.Close()
			return out, fmt.Errorf("cxc: leer vendedor: %w", err)
		}
		gente = append(gente, g)
	}
	filas.Close()
	if err := filas.Err(); err != nil {
		return out, fmt.Errorf("cxc: recorrer vendedores: %w", err)
	}

	for _, g := range gente {
		pct, cuotas, deDonde, err := r.ReglaDelVendedor(ctx, empresaID, g.id)
		if err != nil {
			return out, err
		}
		arr, err := r.ArrastreDeVendedor(ctx, empresaID, g.id, desde, hasta, pct, cuotas)
		if err != nil {
			return out, err
		}
		// Quien no movió un colón en el período no va en la planilla, aunque haya colocado:
		// una línea en cero por persona convierte la lista en ruido y esconde a los que sí
		// tienen algo que cobrar.
		if arr.Entro.IsZero() && arr.LeTocaTotal().IsZero() {
			continue
		}

		c := ComisionDeVendedor{
			VendedorID:        g.id,
			Nombre:            g.nombre,
			ParticipacionPct:  arr.ParticipacionPct,
			CuotasReconocidas: arr.CuotasReconocidas,
			DeDondeSale:       deDonde,
			Entro:             arr.Entro,
			Reconocible:       arr.Reconocible,
			Descontado:        arr.Descontado,
			LeToca:            arr.Participacion,
			LeTocaCierto:      arr.ParticipacionCierta,
			PorRevisar:        arr.Participacion.Sub(arr.ParticipacionCierta),
		}
		out.Vendedores = append(out.Vendedores, c)

		out.TotalEntro = out.TotalEntro.Add(c.Entro)
		out.TotalReconocible = out.TotalReconocible.Add(c.Reconocible)
		out.TotalDescontado = out.TotalDescontado.Add(c.Descontado)
		out.TotalLeToca = out.TotalLeToca.Add(c.LeToca)
		out.TotalCierto = out.TotalCierto.Add(c.LeTocaCierto)
		out.TotalPorRevisar = out.TotalPorRevisar.Add(c.PorRevisar)
		if out.DesdeCuandoHayCobros == "" {
			out.DesdeCuandoHayCobros = arr.DesdeCuandoHayCobros
		}
	}
	return out, nil
}

// LeTocaTotal: la participación del período. Existe para que el filtro de «no movió nada» se
// lea igual que la cifra que se paga.
func (a ArrastreDelVendedor) LeTocaTotal() decimal.Decimal { return a.Participacion }
