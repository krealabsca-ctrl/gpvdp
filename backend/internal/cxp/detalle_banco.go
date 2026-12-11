package cxp

// EL DETALLE QUE EL PROVEEDOR LEE EN SU ESTADO DE CUENTA (8-dic-2026).
//
// ── EL PEDIDO ────────────────────────────────────────────────────────────────────────────────
//
// «Los proveedores se han quejado que el código interno de nosotros no les permite identificar
// qué se está pagando o qué se les pagó para las conciliaciones bancarias.»
//
// La línea del banco salía así en los pagos agrupados:
//
//	REM 024801 CXPR4B929A5AEC54
//
// Las dos mitades son NUESTRAS: el número de remesa y la huella de conciliación. El proveedor no
// tiene cómo saber qué factura suya se pagó. Ahora va primero el código que él sí reconoce:
//
//	FC000671 FC000672 +6 CXPR4B929A5AEC54
//
// ── POR QUÉ LA HUELLA SE QUEDA (y la medición que lo decidió) ────────────────────────────────
//
// Se evaluó reemplazarla por el FC, apoyándose en que dos facturas con el mismo código el mismo
// día y por el mismo monto es improbable. Medido sobre las 4.532 facturas de la base: hay 3.999
// códigos distintos, o sea **918 facturas comparten código con otra** (385 códigos repetidos, 384
// de ellos entre proveedores DISTINTOS, y una peor marca de 7 facturas con el mismo código). El FC
// son los últimos 6 dígitos del consecutivo del proveedor, y los proveedores chicos empiezan todos
// en 000001.
//
// El monto no salva el caso que importa: **en el pago agrupado el débito trae la SUMA de varias
// facturas**, así que no coincide con el monto de ninguna. Justo el caso del que viene la queja.
//
// Por eso la huella va ÚLTIMA y entra siempre: es la llave del emparejamiento automático
// Bancos↔CxP. Si el banco truncara el campo, lo que se pierde es un FC —que se lee igual en el
// comprobante— y no el automatismo sobre ~4.500 facturas.
//
// ── EL PRESUPUESTO ───────────────────────────────────────────────────────────────────────────
//
// `MaxDetalleBanco` es una SUPOSICIÓN, no un dato: el formato de la macro no documenta el largo
// del campo en ninguna parte. Lo que se sabe es que hoy salen líneas de 27-30 caracteres y el
// banco las acepta. 40 deja lugar para dos códigos, el «+N» y la huella.
//
// ESTÁ EN UN SOLO LUGAR A PROPÓSITO: si el banco rebota el archivo, se cambia este número y nada
// más. Antes de tocarlo, mirar `TestElDetalleNuncaPasaDelPresupuesto`.

import (
	"sort"
	"strconv"
	"strings"
)

// MaxDetalleBanco: cuántos caracteres puede llevar el campo de detalle de la macro. Ver arriba.
const MaxDetalleBanco = 40

// CodigoFC arma el código que el proveedor reconoce: «FC» + los 6 últimos dígitos del
// consecutivo, con los ceros de la izquierda (la factura 651 se paga como «FC000651»).
//
// SIN ESPACIO entre «FC» y el número, a pedido del usuario: con varias facturas en una sola
// transferencia, un espacio por código es lo que decide si entra uno más. Se sigue leyendo al
// revés igual —`clavePagoFC` separa las letras de los dígitos—, así que quien copie «FC000671»
// del estado de cuenta y lo pegue en la Bandeja encuentra su factura.
func CodigoFC(consecutivo string) string {
	n := soloDigitos(consecutivo)
	if n == "" {
		return ""
	}
	if len(n) > 6 {
		n = n[len(n)-6:]
	}
	for len(n) < 6 {
		n = "0" + n
	}
	return "FC" + n
}

// codigosFC pasa los consecutivos de una transferencia a códigos, sin vacíos y sin repetidos.
//
// Se quitan los repetidos porque el campo lista CÓDIGOS: dos facturas distintas pueden terminar en
// los mismos 6 dígitos, y «FC000671 FC000671» gasta lugar para decir lo mismo dos veces.
//
// ORDENA POR CONSECUTIVO, y acá y no en quien llama porque es lo que hace que los dos papeles del
// mismo pago coincidan: cuando no caben todos, los que se muestran son los PRIMEROS. La macro los
// trae de un `array_agg(DISTINCT …)` —ascendente— y el aviso al proveedor los trae ordenados por
// vencimiento; sin esto, el papel nombraría unas facturas y el estado de cuenta otras.
func codigosFC(consecutivos []string) []string {
	orden := append([]string(nil), consecutivos...)
	sort.Strings(orden)

	out := make([]string, 0, len(orden))
	visto := make(map[string]bool, len(orden))
	for _, c := range orden {
		fc := CodigoFC(c)
		if fc == "" || visto[fc] {
			continue
		}
		visto[fc] = true
		out = append(out, fc)
	}
	return out
}

// DetalleParaElBanco arma el detalle de UNA transferencia dentro del presupuesto.
//
// El orden es por lo que cada parte le sirve a quién:
//
//	[código A8/A9]  [FC…] [+N]  [huella]
//	     nuestro        del proveedor    de la conciliación
//
// Y el orden en que se CEDE lugar es el inverso de su valor: primero se dejan de mostrar códigos
// FC (que el «+N» declara), después el código A8/A9 —nomenclatura interna, justo lo que el
// proveedor no entiende—, y la huella nunca.
func DetalleParaElBanco(codigoPago string, consecutivos []string, referencia, huella string) string {
	h := ParaElBanco(huella)
	cod := NormalizarCodigoPago(codigoPago)

	fcs := codigosFC(consecutivos)
	if len(fcs) == 0 {
		// Sin consecutivo no hay código que mostrarle al proveedor: queda lo que había antes, que
		// es la referencia legible de la remesa («REM 0043-07») y la huella. Pasa con las facturas
		// internas, que no tienen comprobante electrónico.
		return unirDetalle(cod, ParaElBanco(referencia), h)
	}
	if s, ok := armarDetalle(cod, fcs, h); ok {
		return s
	}
	// No entró ni un FC junto al código interno: se cede el código interno.
	if s, ok := armarDetalle("", fcs, h); ok {
		return s
	}
	// Ni así. Manda la huella, que es lo único que no se puede perder.
	return h
}

// armarDetalle prueba con TODOS los códigos y va bajando hasta que la línea entra. Baja de a uno
// porque cada código que se deja de mostrar libera 9 caracteres y el «+N» cuesta 3: nunca crece.
func armarDetalle(prefijo string, fcs []string, huella string) (string, bool) {
	for k := len(fcs); k >= 1; k-- {
		partes := make([]string, 0, k+3)
		if prefijo != "" {
			partes = append(partes, prefijo)
		}
		partes = append(partes, fcs[:k]...)
		if sobran := len(fcs) - k; sobran > 0 {
			partes = append(partes, "+"+strconv.Itoa(sobran))
		}
		if huella != "" {
			partes = append(partes, huella)
		}
		s := strings.Join(partes, " ")
		if len(s) <= MaxDetalleBanco {
			return s, true
		}
	}
	return "", false
}

// DetalleSinHuella es el MISMO detalle, sin el código de conciliación del final.
//
// Es para el aviso de pago —el papel que el proveedor lee al lado de su estado de cuenta—, que
// muestra la huella en un campo aparte: repetirla acá la pondría dos veces en el mismo documento.
//
// Se recorta del resultado y no se arma sin la huella a propósito. La huella ocupa 17 de los 40
// caracteres, así que sin ella entran el doble de códigos: el aviso diría «FC000671 FC000672
// FC000675 FC000677 +4» mientras el banco muestra «FC000671 FC000672 +6». Los dos papeles
// nombrarían facturas distintas del mismo pago, que es exactamente lo que este cambio vino a
// evitar.
func DetalleSinHuella(codigoPago string, consecutivos []string, referencia, huella string) string {
	s := DetalleParaElBanco(codigoPago, consecutivos, referencia, huella)
	if h := ParaElBanco(huella); h != "" {
		s = strings.TrimSuffix(s, h)
	}
	return strings.TrimSpace(s)
}

// unirDetalle pega las partes no vacías con un espacio.
func unirDetalle(partes ...string) string {
	vivas := make([]string, 0, len(partes))
	for _, p := range partes {
		if p != "" {
			vivas = append(vivas, p)
		}
	}
	return strings.Join(vivas, " ")
}
