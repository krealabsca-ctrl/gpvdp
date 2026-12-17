package bancos

// El control presupuestario, exportado a Excel.
//
// ── POR QUÉ EXISTE ──────────────────────────────────────────────────────────────────────────
//
// De las cuatro pantallas del presupuesto, ninguna se podía bajar a un archivo. La ejecución del
// presupuesto es justamente lo que se lleva a una reunión de gerencia, así que quien la preparaba
// volvía a teclear el cuadro en una hoja aparte —y una hoja tecleada a mano deja de cuadrar con
// el sistema el mismo día en que se clasifica un movimiento más—.
//
// ── POR QUÉ UNA SOLA HOJA, Y SOLO LAS FILAS QUE SE VEN ──────────────────────────────────────
//
// Agrupando por gerencia, cada fila trae ADEMÁS sus departamentos (`Hijos`). Meterlos en la misma
// hoja haría que la fila de total del cierre contara el mismo gasto dos veces: una en la gerencia
// y otra en cada departamento de adentro. El archivo trae exactamente las filas de la tabla, que
// son las que suman al total, y quien quiera el detalle cambia el agrupador y exporta de nuevo —
// que es como funciona la pantalla—.
//
// ── LO QUE VIAJA CON EL ARCHIVO ─────────────────────────────────────────────────────────────
//
// Un .xlsx se reenvía y se abre semanas después, sin la pantalla al lado. Por eso van arriba, en
// el recuadro de avisos: el criterio del semáforo (un «excedido» no se puede discutir sin saber
// desde qué porcentaje lo es) y la advertencia de confiabilidad del rango (un mes a medio
// clasificar hace que las áreas se lean con menos gasto del que tuvieron). Si se quedan en la
// pantalla, el archivo miente solo.

import (
	"context"
	"fmt"
	"strings"
)

// etiquetaEstadoPresupuesto es la contraparte en Go de `ETIQUETA_ESTADO` de
// `frontend/src/features/bancos/presupuestoTextos.ts`. Las dos listas DEBEN decir lo mismo: el
// archivo que baja un gerente y la fila que mira en la pantalla son el mismo dato, y si una lista
// cambia sin la otra, dos personas discuten sobre la misma gerencia con dos palabras distintas.
// `TestEtiquetasDeEstadoCoincidenConLaPantalla` fija estos cuatro valores para que el cambio no
// pase callado.
var etiquetaEstadoPresupuesto = map[string]string{
	"SIN_PRESUPUESTO": "Sin presupuesto",
	"EN_RANGO":        "Dentro del presupuesto",
	"ALERTA":          "Próximo al límite",
	"EXCEDIDO":        "Presupuesto excedido",
}

var tituloDeAgrupacion = map[string]string{
	"gerencia":     "Gerencias",
	"departamento": "Departamentos",
	"sede":         "Sedes",
}

// ExportarControl arma el .xlsx del control presupuestario.
//
// `busca` y `estado` son los mismos dos filtros de la pantalla, y se aplican acá con el mismo
// criterio (texto sin tildes y en minúsculas sobre el nombre de la fila; estado exacto). Se
// replican y no se ignoran porque un archivo que trae otra cosa que lo que se está mirando es
// peor que no tener archivo.
func (s *Service) ExportarControl(ctx context.Context, empresaID, desde, hasta, agruparPor, busca, estado, usuarioID string) ([]byte, string, error) {
	res, err := s.ControlPresupuestario(ctx, empresaID, desde, hasta, agruparPor)
	if err != nil {
		return nil, "", err
	}
	filas := filtrarFilasControl(res.Filas, res.AgruparPor, busca, estado)
	// El gasto sin dueño NO es una fila más: no se reparte entre las demás y por eso tampoco se
	// filtra por nombre ni por estado. Va al pie, y solo cuando existe y no hay filtro puesto:
	// con un filtro, aparecería junto a tres gerencias buscadas como si fuera una de ellas.
	sinFiltro := strings.TrimSpace(busca) == "" && estado == ""
	if len(filas) == 0 && !(sinFiltro && res.SinAsignarMovs > 0) {
		return nil, "", ErrExportacionVacia
	}

	empresa, detalleEmpresa, usuario, err := s.repo.EncabezadoReporte(ctx, empresaID, usuarioID)
	if err != nil {
		return nil, "", err
	}

	periodo := etiquetaPeriodo(desde)
	if desde != hasta {
		periodo = etiquetaPeriodo(desde) + " a " + etiquetaPeriodo(hasta)
	}

	avisos := []string{fmt.Sprintf(
		"Criterio del semáforo: «Próximo al límite» desde el %s %% de consumo, «Presupuesto excedido» desde el %s %%.",
		res.UmbralAlertaPct, res.UmbralCriticoPct)}
	avisos = append(avisos,
		"El «disponible» y el «consumido» se calculan sobre el gasto COMPARABLE: solo los meses del rango que tienen presupuesto cargado. El gasto de los meses sin presupuesto va en su propia columna y no entra en la comparación.")
	if res.Aviso != "" {
		avisos = append(avisos, res.Aviso)
	}

	meta := MetaReporte{
		Empresa: empresa, EmpresaDetalle: detalleEmpresa,
		Titulo: "Control presupuestario", Periodo: periodo,
		Filtros:     filtrosDelControl(res.AgruparPor, busca, estado),
		GeneradoPor: usuario, GeneradoEn: AhoraCR(), Avisos: avisos,
	}

	buf, err := ConstruirLibro([]HojaReporte{hojaControl(meta, res, filas, sinFiltro)})
	if err != nil {
		return nil, "", err
	}
	s.auditarExport(ctx, empresaID, usuarioID, "control", desde+" a "+hasta, len(filas))
	return buf, fmt.Sprintf("Control presupuestario %s %s a %s.xlsx", empresa, desde, hasta), nil
}

// filtrarFilasControl repite el corte que la pantalla hace en el cliente (`filasVisibles` de
// `ControlPage.tsx`): texto normalizado sobre el nombre de la fila, y estado exacto.
func filtrarFilasControl(filas []FilaControl, agruparPor, busca, estado string) []FilaControl {
	t := norm(busca)
	if t == "" && estado == "" {
		return filas
	}
	out := make([]FilaControl, 0, len(filas))
	for _, f := range filas {
		if estado != "" && f.Estado != estado {
			continue
		}
		if t != "" && !strings.Contains(norm(nombreDeFila(f, agruparPor)), t) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// nombreDeFila: agrupando por gerencia la fila ES la gerencia; en los otros dos cortes el nombre
// viaja en `Departamento`, que es también donde el servidor pone el de la sede.
func nombreDeFila(f FilaControl, agruparPor string) string {
	if agruparPor == string(AgruparPorGerencia) {
		return f.Gerencia
	}
	return f.Departamento
}

func filtrosDelControl(agruparPor, busca, estado string) [][2]string {
	titulo, ok := tituloDeAgrupacion[agruparPor]
	if !ok {
		titulo = agruparPor
	}
	fs := [][2]string{{"Agrupado por", titulo}}
	if b := strings.TrimSpace(busca); b != "" {
		fs = append(fs, [2]string{"Buscar", b})
	}
	if estado != "" {
		if e, ok := etiquetaEstadoPresupuesto[estado]; ok {
			fs = append(fs, [2]string{"Estado", e})
		} else {
			fs = append(fs, [2]string{"Estado", estado})
		}
	}
	return fs
}

func hojaControl(meta MetaReporte, res ControlPresupuestario, filas []FilaControl, sinFiltro bool) HojaReporte {
	titulo, ok := tituloDeAgrupacion[res.AgruparPor]
	if !ok {
		titulo = "Áreas"
	}
	cols := []ColumnaReporte{
		{Titulo: strings.TrimSuffix(titulo, "s"), Ancho: 34, Tipo: "texto"},
		{Titulo: "Movs", Ancho: 9, Tipo: "entero"},
		{Titulo: "Presupuesto", Ancho: 16, Tipo: "monto"},
		{Titulo: "Gasto", Ancho: 16, Tipo: "monto"},
		{Titulo: "Gasto comparable", Ancho: 17, Tipo: "monto"},
		{Titulo: "Disponible", Ancho: 16, Tipo: "monto"},
		// Texto y no número: el cierre de la hoja suma las columnas numéricas, y la suma de los
		// porcentajes de consumo de ocho gerencias no significa nada.
		{Titulo: "Consumido", Ancho: 12, Tipo: "texto"},
		{Titulo: "Estado", Ancho: 22, Tipo: "texto"},
		// Igual: «3 de 12» dice de un vistazo si la comparación cubre el rango. Un entero acá
		// terminaría sumado al pie, como si los meses de las áreas se acumularan.
		{Titulo: "Meses con presupuesto", Ancho: 20, Tipo: "texto"},
	}

	mesesDelRango := len(res.Meses)
	out := make([]FilaReporte, 0, len(filas)+1)
	for _, f := range filas {
		estado, ok := etiquetaEstadoPresupuesto[f.Estado]
		if !ok {
			estado = f.Estado
		}
		consumido := "—"
		if f.ConsumidoPct != "" {
			consumido = f.ConsumidoPct + " %"
		}
		cobertura := fmt.Sprintf("%d de %d", f.MesesConPresupuesto, mesesDelRango)
		if f.MesesConPresupuesto == 0 {
			cobertura = "—"
		}
		out = append(out, FilaReporte{Valores: []any{
			nombreDeFila(f, res.AgruparPor), f.Movs, f.Presupuesto, f.Gasto,
			f.GastoComparable, f.Disponible, consumido, estado, cobertura,
		}})
	}
	// El gasto sin dueño va al pie y entra al total, igual que en la pantalla: repartirlo haría
	// que cada área pareciera más chica de lo que es, y esconderlo haría que el total del archivo
	// no cuadrara con el banco.
	if sinFiltro && res.SinAsignarMovs > 0 {
		out = append(out, FilaReporte{Valores: []any{
			// «Gasto sin gerencia» y no «Sin gerencia asignada»: el servidor ya manda una fila que se
			// llama «Departamentos sin gerencia asignada» —departamentos reales, con presupuesto—, y
			// dos renglones casi homónimos en un archivo que se abre sin la pantalla al lado se leen
			// como si fueran el mismo.
			"Gasto sin " + strings.ToLower(strings.TrimSuffix(titulo, "s")),
			res.SinAsignarMovs, "", res.SinAsignar, "", "", "—", "Falta atribuir", "—",
		}})
	}
	return HojaReporte{Nombre: "Control", Meta: meta, Cols: cols, Filas: out,
		UnidadDeFila: strings.ToLower(strings.TrimSuffix(titulo, "s"))}
}
