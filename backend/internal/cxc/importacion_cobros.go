package cxc

import (
	"strings"

	"github.com/shopspring/decimal"
)

// Alias del archivo de pagos del sistema de origen (28 columnas en la muestra real).
var aliasCobro = map[string][]string{
	"contrato":     {"contrato", "no. contrato", "numero de contrato"},
	"documento":    {"cedula cliente", "documento", "cedula"},
	"cliente":      {"cliente id", "cliente", "nombre del cliente"},
	"sucursal":     {"sucursal contrato", "sucursal", "sede"},
	"consecutivo":  {"consecutivo", "recibo", "no. recibo"},
	"forma_pago":   {"forma pago", "forma de pago", "forma pago contrato"},
	"medio_pago":   {"medio de pago", "medio pago"},
	"asociacion":   {"asociacion"},
	"concepto":     {"concepto"},
	"valor":        {"valor", "monto", "monto pagado"},
	"fecha_pago":   {"fecha de pago", "fecha pago"},
	"fecha_banco":  {"fecha de pago bancario de la asociacion", "fecha bancaria", "fecha de pago bancario"},
	"fecha_creado": {"fecha creacion", "fecha de creacion"},
	"referencia":   {"pago referencia", "referencia"},
	"estado":       {"estado"},
	"observacion":  {"observaciones", "observacion"},
}

// AplicacionLeida es un tramo de la aplicación que el sistema de origen ya había hecho,
// leído del campo `Concepto`. La usa la migración para reconstruir la historia real en vez
// de aplicar FIFO a ciegas sobre cargos viejos.
type AplicacionLeida struct {
	Periodo string          `json:"periodo"`
	Monto   decimal.Decimal `json:"monto"`
	Parcial bool            `json:"parcial"`
}

// FilaCobro es una fila del archivo de pagos ya interpretada.
type FilaCobro struct {
	Linea int `json:"linea"`

	Contrato    string          `json:"contrato"`
	Documento   string          `json:"documento"`
	Cliente     string          `json:"cliente"`
	Consecutivo string          `json:"consecutivo"`
	FormaPago   string          `json:"forma_pago"`
	Asociacion  string          `json:"asociacion"`
	Referencia  string          `json:"referencia"`
	Monto       decimal.Decimal `json:"monto"`
	// Las TRES fechas del origen, cada una con su significado.
	FechaPago   string `json:"fecha_pago"`
	FechaBanco  string `json:"fecha_bancaria"`
	FechaCreado string `json:"fecha_registro"`
	Estado      string `json:"estado"`
	Concepto    string `json:"concepto"`
	Observacion string `json:"observacion"`
	// Aplicaciones que el propio origen ya había hecho, leídas del Concepto.
	Aplicaciones []AplicacionLeida `json:"aplicaciones"`
	Motivos      []string          `json:"motivos"`
}

// EnCuarentena indica si la fila entra marcada para revisión.
func (f FilaCobro) EnCuarentena() bool { return len(f.Motivos) > 0 }

// Anulado: el origen marca así los pagos que ya no valen. No se importan como cobros
// vivos; entran anotados para que el conteo cuadre con el sistema viejo.
func (f FilaCobro) Anulado() bool {
	return strings.EqualFold(strings.TrimSpace(f.Estado), "Anulado")
}

// ReglasCobros son los umbrales configurables del importador de cobros.
type ReglasCobros struct {
	CobroMaximo decimal.Decimal
}

// LeerCobros interpreta el archivo de pagos. No escribe nada.
func LeerCobros(h Hoja, r ReglasCobros) ([]FilaCobro, error) {
	g := h.Valores
	if len(g) == 0 {
		return nil, ErrArchivoVacio
	}
	cols, encabezado := columnasPor(g, aliasCobro, "contrato")
	if cols == nil {
		return nil, ErrSinEncabezado
	}
	if encabezado+1 >= len(g) {
		return nil, ErrSinFilas
	}

	out := make([]FilaCobro, 0, len(g)-encabezado-1)
	for i := encabezado + 1; i < len(g); i++ {
		fila := g[i]
		contrato := celda(fila, cols["contrato"])
		consecutivo := celda(fila, cols["consecutivo"])
		if contrato == "" && consecutivo == "" {
			continue // fila de relleno
		}
		f := FilaCobro{
			Linea:       i + 1,
			Contrato:    contrato,
			Documento:   celda(fila, cols["documento"]),
			Cliente:     celda(fila, cols["cliente"]),
			Consecutivo: consecutivo,
			FormaPago:   primeroNoVacio(celda(fila, cols["forma_pago"]), celda(fila, cols["medio_pago"])),
			Asociacion:  celda(fila, cols["asociacion"]),
			Referencia:  celda(fila, cols["referencia"]),
			Estado:      celda(fila, cols["estado"]),
			Concepto:    celda(fila, cols["concepto"]),
			Observacion: celda(fila, cols["observacion"]),
		}
		// Las fechas salen del número de serie cuando la celda es una fecha de Excel, y del
		// texto (d/m/aaaa) cuando vino escrita así. Ver fechaDeCelda: leer solo el texto
		// formateado perdía la fecha entera.
		cruda := filaCruda(h.Crudos, i)
		fecha := func(col string) string {
			return fechaDeCelda(celda(fila, cols[col]), celda(cruda, cols[col]))
		}
		f.FechaPago = fecha("fecha_pago")
		// La fecha bancaria puede traer DOS valores separados por «|» cuando la planilla de
		// la asociación llegó en dos transferencias. `fechaDe` toma la primera; la segunda
		// se conserva en la planilla, que es donde la conciliación del lote la necesita.
		// Ese caso llega siempre como TEXTO —un número de serie no puede traer dos fechas—,
		// así que lo resuelve el camino del texto.
		f.FechaBanco = fecha("fecha_banco")
		f.FechaCreado = fecha("fecha_creado")

		monto, err := montoDe(celda(fila, cols["valor"]))
		switch {
		case err != nil:
			f.Motivos = append(f.Motivos, "monto ilegible: "+celda(fila, cols["valor"]))
		case monto.Sign() <= 0:
			f.Motivos = append(f.Motivos, "monto en cero o negativo")
		case r.CobroMaximo.Sign() > 0 && monto.GreaterThan(r.CobroMaximo):
			// El caso real del sistema viejo: cédulas pegadas en el campo del monto.
			f.Motivos = append(f.Motivos, "monto sobre el máximo razonable ("+r.CobroMaximo.StringFixed(2)+")")
		}
		f.Monto = monto

		if f.Contrato == "" {
			// Sin contrato no se puede aplicar: es un cobro SIN IDENTIFICAR, no un error.
			f.Motivos = append(f.Motivos, "sin contrato: entra como cobro sin identificar")
		}
		if f.FechaPago == "" {
			f.Motivos = append(f.Motivos, "sin fecha de pago legible")
		}

		// El año no viene en el Concepto: sale de la fecha del pago, eligiendo el que deja
		// el período más cerca de ese mes. El monto del pago va también porque es la única
		// restricción dura con que desambiguar un corte ambiguo («…24/75000.00»).
		f.Aplicaciones = LeerAplicacionesDelConcepto(f.Concepto, f.FechaPago, monto)
		// Si el origen decía a qué períodos iba y la suma no cuadra con el monto, hay que
		// mirarlo: no se corrige en silencio ni se descarta la información.
		if len(f.Aplicaciones) > 0 {
			suma := decimal.Zero
			for _, a := range f.Aplicaciones {
				suma = suma.Add(a.Monto)
			}
			if !suma.Equal(monto) {
				f.Motivos = append(f.Motivos,
					"el detalle del concepto suma "+suma.StringFixed(2)+" y el valor es "+monto.StringFixed(2))
			}
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, ErrSinFilas
	}
	return out, nil
}

// LeerAplicacionesDelConcepto parte el campo `Concepto` del sistema de origen en los
// períodos que pagó, con su monto.
//
// Los datos reales tienen esta forma (el monto va PEGADO al nombre del plan):
//
//	"M/JULIO - Ice Corporacion Brunca Zafiro5000.00"
//	"1Q/JULIO - Adepsa Zafiro2500.00, PAGO PARCIAL - 2Q/JULIO - … cuota250.00"
//	"PAGO TOTAL - M/NOVIEMBRE - MEMORIAL 24/75000.00"   ← el plan termina en dígito
//
// Es la pieza que permite reconstruir la historia de cargos en la migración: el sistema de
// origen YA sabía a qué período iba cada cobro, solo que lo guardaba en un texto donde
// nadie podía sumarlo ni auditarlo.
//
// `total` es el valor del pago y se usa para DESAMBIGUAR, no para corregir: cuando el plan
// termina en dígito («MEMORIAL 24/7» + «5000.00» = «…24/75000.00») el corte del monto tiene
// varias lecturas posibles, y la única restricción dura es que los tramos sumen el pago. Si
// exactamente una combinación suma el total, esa es. Si ninguna o más de una lo hacen, se
// deja la lectura directa y la fila queda con el aviso de descuadre: antes que adivinar un
// monto, se prefiere que una persona lo mire.
func LeerAplicacionesDelConcepto(concepto string, fechaRef string, total decimal.Decimal) []AplicacionLeida {
	if strings.TrimSpace(concepto) == "" {
		return nil
	}
	out := []AplicacionLeida{}
	candidatos := [][]decimal.Decimal{}
	// Cada tramo va separado por coma. La coma no aparece dentro de los montos del origen
	// (usan punto decimal), así que es un separador seguro.
	for _, tramo := range strings.Split(concepto, ",") {
		t := strings.TrimSpace(tramo)
		if t == "" {
			continue
		}
		parcial := strings.Contains(strings.ToUpper(t), "PAGO PARCIAL")
		// El período puede venir después de «PAGO PARCIAL - ».
		periodo, ok := PeriodoDesdeConcepto(quitarPrefijoParcial(t), fechaRef)
		if !ok {
			continue
		}
		lecturas := montosAlFinal(t)
		if len(lecturas) == 0 {
			continue
		}
		out = append(out, AplicacionLeida{Periodo: periodo, Monto: lecturas[0], Parcial: parcial})
		candidatos = append(candidatos, lecturas)
	}
	if len(out) == 0 {
		return nil
	}
	if montos, ok := combinacionQueSuma(candidatos, total); ok {
		for i := range out {
			out[i].Monto = montos[i]
		}
	}
	return out
}

// combinacionQueSuma devuelve la ÚNICA combinación de lecturas cuya suma es `total`.
// Con cero combinaciones, o con más de una, devuelve false: un empate es ambigüedad real
// y no se resuelve adivinando.
func combinacionQueSuma(candidatos [][]decimal.Decimal, total decimal.Decimal) ([]decimal.Decimal, bool) {
	// Sin total no hay nada contra qué contrastar, y con muchos tramos el recorrido deja de
	// ser barato. Los datos reales traen uno o dos.
	if total.Sign() <= 0 || len(candidatos) == 0 || len(candidatos) > 4 {
		return nil, false
	}
	// Un solo tramo cuyo único candidato ya es el total: nada que desambiguar.
	var unica []decimal.Decimal
	halladas := 0
	actual := make([]decimal.Decimal, len(candidatos))
	var buscar func(i int, suma decimal.Decimal)
	buscar = func(i int, suma decimal.Decimal) {
		if halladas > 1 {
			return
		}
		if i == len(candidatos) {
			if suma.Equal(total) {
				halladas++
				if halladas == 1 {
					unica = append([]decimal.Decimal(nil), actual...)
				}
			}
			return
		}
		for _, v := range candidatos[i] {
			// Poda: los montos son positivos, así que pasarse ya no tiene vuelta.
			if suma.Add(v).GreaterThan(total) {
				continue
			}
			actual[i] = v
			buscar(i+1, suma.Add(v))
		}
	}
	buscar(0, decimal.Zero)
	if halladas != 1 {
		return nil, false
	}
	return unica, true
}

// quitarPrefijoParcial deja el tramo empezando en el período: «PAGO PARCIAL - 2Q/JULIO …»
// se vuelve «2Q/JULIO …».
func quitarPrefijoParcial(t string) string {
	u := strings.ToUpper(t)
	if i := strings.Index(u, "PAGO PARCIAL"); i >= 0 {
		resto := t[i+len("PAGO PARCIAL"):]
		resto = strings.TrimLeft(resto, " -–")
		return resto
	}
	return t
}

// montosAlFinal devuelve las lecturas posibles del número pegado al final del texto, de la
// más larga a la más corta: «…Zafiro2500.00» solo puede ser 2500.00, pero «…24/75000.00»
// puede ser 75000.00 o 5000.00 porque el nombre del plan termina en dígito.
//
// La corrida se toma entera y se interpreta con `montoDe`, que ya sabe de puntos de miles y
// comas decimales. Es a propósito: una versión anterior leía de derecha a izquierda
// aceptando un solo separador y con «1.084.200,50» devolvía **200,50** —un monto aplicado
// 5 400 veces menor, en silencio—.
func montosAlFinal(t string) []decimal.Decimal {
	fin := len(t)
	// Un punto de cierre de oración no es parte del monto («…de cuota250.00.»).
	for fin > 0 && (t[fin-1] == ' ' || t[fin-1] == '.') {
		if t[fin-1] == '.' && fin >= 2 && esDigito(t[fin-2]) {
			break
		}
		fin--
	}
	i := fin
	for i > 0 {
		c := t[i-1]
		if esDigito(c) || c == '.' || c == ',' {
			i--
			continue
		}
		break
	}
	// La corrida tiene que empezar en un dígito: «.00» no es un monto.
	for i < fin && !esDigito(t[i]) {
		i++
	}
	out := []decimal.Decimal{}
	for ; i < fin; i++ {
		if !esDigito(t[i]) {
			break // un recorte no puede arrancar en un separador
		}
		v, err := montoDe(t[i:fin])
		if err != nil || v.Sign() <= 0 {
			continue
		}
		out = append(out, v)
	}
	return out
}

// montoAlFinal es la lectura directa: la corrida más larga. Se conserva porque es la que
// vale cuando no hay con qué desambiguar.
func montoAlFinal(t string) (decimal.Decimal, bool) {
	v := montosAlFinal(t)
	if len(v) == 0 {
		return decimal.Zero, false
	}
	return v[0], true
}
func esDigito(c byte) bool { return c >= '0' && c <= '9' }

func anioDe(fecha string) int {
	if len(fecha) < 4 {
		return 0
	}
	n := 0
	for i := 0; i < 4; i++ {
		if !esDigito(fecha[i]) {
			return 0
		}
		n = n*10 + int(fecha[i]-'0')
	}
	return n
}

func primeroNoVacio(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// columnasPor resuelve columnas por encabezado con alias, exigiendo que exista `obligatoria`.
// Lo comparten los dos importadores (cartera y cobros) para que agregar un alias sirva en
// los dos y para que ninguno vuelva a leer por posición.
func columnasPor(g Grid, alias map[string][]string, obligatoria string) (map[string]int, int) {
	limite := 10
	if len(g) < limite {
		limite = len(g)
	}
	for fila := 0; fila < limite; fila++ {
		cols := map[string]int{}
		for i, c := range g[fila] {
			enc := normalizarEncabezado(c)
			if enc == "" {
				continue
			}
			for campo, lista := range alias {
				if _, ya := cols[campo]; ya {
					continue
				}
				for _, a := range lista {
					// El alias se normaliza con la MISMA función que el encabezado. Si no,
					// un alias escrito con tilde o con guion bajo no puede calzar nunca:
					// queda en la lista, parece que cubre un caso, y no cubre ninguno.
					if enc == normalizarEncabezado(a) {
						cols[campo] = i
						break
					}
				}
			}
		}
		if _, ok := cols[obligatoria]; ok {
			for campo := range alias {
				if _, ok := cols[campo]; !ok {
					cols[campo] = -1
				}
			}
			return cols, fila
		}
	}
	return nil, 0
}
