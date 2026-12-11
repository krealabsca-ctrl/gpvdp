package bancos

// La gerencia: el nivel con el que lee la Gerencia General.
//
// Existe porque el GG no lee por departamento. El departamento (Logística, Mercadeo, Servicio /
// Sala) es con lo que trabaja quien clasifica una factura; la gerencia (Operacional, Ventas,
// Financiero) es con lo que se toman las decisiones de presupuesto. Son dos niveles del mismo
// gasto, no dos formas de llamar a lo mismo: una gerencia agrupa varios departamentos.
//
// Ver la migración 0130 para por qué va ARRIBA del departamento y no en su lugar.

import (
	"errors"

	"github.com/shopspring/decimal"
)

var (
	// ErrGerenciaNoEncontrada: la gerencia no existe en ESA empresa. Nunca se distingue de «no
	// existe en ninguna»: decir «existe pero no es tuya» ya filtra que existe en otra empresa.
	ErrGerenciaNoEncontrada = errors.New("bancos: la gerencia no existe en esta empresa")

	// ErrUmbralesInvalidos agrupa lo que la base también rechaza. Se valida acá además de en la
	// base para poder decir en palabras QUÉ está mal, en vez de devolver el nombre de un CHECK.
	ErrUmbralesInvalidos = errors.New(
		"bancos: los umbrales van entre 1 y 1000, y el de aviso no puede ser mayor que el crítico")
)

// Gerencia es una fila del catálogo, con cuántos departamentos le suben.
type Gerencia struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Codigo string `json:"codigo"`
	Orden  int    `json:"orden"`
	Activo bool   `json:"activo"`

	// Departamentos es cuántos departamentos tiene atribuidos. Va en la lista porque una gerencia
	// sin departamentos no mide nada, y eso hay que verlo al administrarla y no al leer el reporte.
	Departamentos int `json:"departamentos"`
}

// PoliticaPresupuesto son los dos porcentajes con los que se juzga a todas las áreas.
//
// Hasta la migración 0130 el umbral era un campo de pantalla con 90 % en el código: cada quien lo
// movía y se perdía al salir, así que dos personas miraban la misma empresa con criterios distintos
// sin saberlo. Un umbral que no se guarda es una preferencia, no una política.
type PoliticaPresupuesto struct {
	// Aviso: «vigilá esto». Critico: «esto hay que detenerlo».
	//
	// El sistema NO bloquea: se decidió que solo avise. El crítico no impide aprobar ni pagar;
	// marca el área en rojo en la pantalla del área y en la del GG.
	Aviso   string `json:"umbral_aviso"`
	Critico string `json:"umbral_critico"`
	Nota    string `json:"nota"`

	// PorDefecto dice si la empresa todavía no declaró su política y se está leyendo la de fábrica.
	// La pantalla lo necesita para no mostrar 80/100 como si alguien los hubiera decidido.
	PorDefecto bool `json:"por_defecto"`
}

// Umbrales de fábrica, mientras la empresa no declare los suyos. Son los mismos DEFAULT de la
// migración 0130: si cambian allá, cambian acá.
const (
	UmbralAvisoPorDefecto   = "80"
	UmbralCriticoPorDefecto = "100"
)

// EtiquetaEstado es el texto formal que se muestra. No se arma en el frontend para que el reporte
// exportado y la pantalla digan exactamente lo mismo.
//
// Los estados son los que YA usa el control (CtrlAlerta, CtrlExcedido…). No se inventa un segundo
// juego de nombres: dos vocabularios para el mismo semáforo terminan en dos colores distintos para
// el mismo número según qué pantalla lo pinte.
func EtiquetaEstado(estado string) string {
	switch estado {
	case CtrlSinPresupuesto:
		return "Sin presupuesto asignado"
	case CtrlEnRango:
		return "Dentro del presupuesto"
	case CtrlAlerta:
		return "Próximo al límite"
	case CtrlExcedido:
		return "Presupuesto excedido"
	default:
		return "Sin determinar"
	}
}

// Umbrales son los dos porcentajes ya convertidos a número, listos para comparar.
//
// Viajan juntos a propósito. Antes viajaba uno solo (`umbralPct`) y el «excedido» estaba clavado en
// «gasto > presupuesto»: o sea, el crítico era 100 % y no se podía mover. Separarlos es lo que
// permite que una empresa avise al 80 y dé por perdida al 100, y otra al 90 y al 95.
type Umbrales struct {
	Aviso   decimal.Decimal
	Critico decimal.Decimal
}

// UmbralesDe convierte la política guardada en números. Lo ilegible cae en los de fábrica: un
// umbral en cero avisaría siempre, y un error al leerlo dejaría todo en verde, que es peor.
func UmbralesDe(p PoliticaPresupuesto) Umbrales {
	u := Umbrales{
		Aviso:   decimal.NewFromInt(80),
		Critico: decimal.NewFromInt(100),
	}
	if v, err := decimal.NewFromString(p.Aviso); err == nil && v.IsPositive() {
		u.Aviso = v
	}
	if v, err := decimal.NewFromString(p.Critico); err == nil && v.IsPositive() {
		u.Critico = v
	}
	return u
}

// GerenciaBreve es lo mínimo para rotular una fila: id y nombre.
type GerenciaBreve struct {
	ID     string
	Nombre string
}

// Rótulos de las dos filas que agrupan lo que no sube a ninguna gerencia. Son estados distintos y
// NO se mezclan: un gasto sin departamento es un problema de clasificación —hay que ir a Clasificar
// y asignarle partida o departamento—, y un departamento sin gerencia es un problema de
// configuración —hay que ir al catálogo y atribuirlo—. Juntarlos manda a corregir al lugar
// equivocado, así que la pantalla los muestra separados.
const (
	RotuloSinGerencia     = "Departamentos sin gerencia asignada"
	RotuloSinDepartamento = "Gasto sin departamento asignado"
)
