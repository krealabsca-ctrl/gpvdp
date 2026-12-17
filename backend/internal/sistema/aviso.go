package sistema

// EL AVISO POR CORREO CUANDO EL SISTEMA SE CAE (2-dic-2026).
//
// Es lo que faltaba del punto 4 de la revisión comercial. Hasta hoy el ERP no avisaba NADA por
// ningún canal: la campanita de la barra de arriba era un adorno con el texto escrito a mano —se
// quitó el 2-dic— y por correo no salía nada. Un panic a las dos de la mañana se descubría cuando
// alguien entraba y no podía trabajar.
//
// ── LAS DOS REGLAS (decisión del usuario, 2-dic-2026) ────────────────────────────────────────
//
//  1. UN PANIC AVISA SIEMPRE. No es «un error»: es el proceso rompiéndose mientras atendía a
//     alguien, y el estado de lo que estaba haciendo quedó a medias.
//
//  2. UNA RACHA AVISA: 5 errores internos en 10 minutos. El umbral se calibró contra el historial
//     REAL de la instalación —8 incidentes en 5 semanas, máximo 3 en un día, cero panics—: con
//     estos números no habría sonado ni una sola vez por ruido. Eso es justo lo que se le pide a
//     una alarma; la que suena de más se deja de leer, y entonces da igual tenerla.
//
// ── Y UN FRENO, QUE NO SE PIDIÓ PERO SIN ÉL LA ALARMA SE VUELVE EN CONTRA ────────────────────
//
// Un proceso en bucle de panic manda un correo por vuelta y entierra la bandeja de quien tiene
// que reaccionar —y de paso la hace ver como spam ante el proveedor de correo—. Después del
// primer aviso hay media hora de silencio: el problema ya se avisó, y lo que falta no es otro
// correo sino que alguien abra la pantalla de incidentes.
//
// ── LO QUE EL CORREO NO LLEVA ────────────────────────────────────────────────────────────────
//
// NI EL DETALLE NI LA TRAZA. Es la misma regla con la que nació este paquete: la traza de un error
// de este sistema lleva montos, cédulas y nombres de proveedores, y eso no sale del servidor del
// cliente. El correo lleva la REFERENCIA; el detalle se mira adentro, que además es donde está
// quien puede hacer algo con él.

import (
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	// avisoRacha y avisoVentana: 5 errores internos en 10 minutos.
	avisoRacha   = 5
	avisoVentana = 10 * time.Minute
	// avisoSilencio: después de avisar, media hora sin volver a hacerlo.
	avisoSilencio = 30 * time.Minute
)

// EnviarCorreo manda el aviso. Se inyecta para que esta lógica se pruebe sin servidor de correo
// —y para que el paquete `sistema` no dependa del de correo—.
type EnviarCorreo func(asunto, cuerpo string) error

// Aviso decide cuándo un incidente amerita un correo, y lo manda.
//
// Guarda el estado EN MEMORIA a propósito: la ventana y el silencio son de este proceso, y un
// reinicio los limpia. Eso es lo correcto —después de reiniciar, la primera caída nueva vuelve a
// avisar— y además evita escribir en la base justo cuando lo que puede estar fallando es la base.
type Aviso struct {
	mu        sync.Mutex
	recientes []time.Time
	ultimo    time.Time

	para   string
	enviar EnviarCorreo
	log    *zap.Logger
	// ahora se inyecta en las pruebas: una alarma que se prueba durmiendo 10 minutos no se prueba.
	ahora func() time.Time
}

// NewAviso construye el avisador. Con `para` vacío o sin `enviar`, queda apagado y `Considerar`
// no hace nada: es el estado por defecto de una instalación que no configuró la dirección.
func NewAviso(para string, enviar EnviarCorreo, log *zap.Logger) *Aviso {
	return &Aviso{para: para, enviar: enviar, log: log, ahora: time.Now}
}

// Considerar mira un incidente y manda el correo si toca.
//
// Es SÍNCRONA y el que llama decide si la corre aparte; así se prueba sin esperar a nada. En el
// servicio va en una goroutine, porque un SMTP lento no puede quedar colgado del camino de una
// petición que ya falló.
func (a *Aviso) Considerar(in Incidente) {
	if a == nil || a.para == "" || a.enviar == nil {
		return
	}
	motivo, hay := a.decidir(in)
	if !hay {
		return
	}
	asunto, cuerpo := a.redactar(in, motivo)
	if err := a.enviar(asunto, cuerpo); err != nil && a.log != nil {
		// SOLO AL LOG. Si este fallo se registrara como incidente, un servidor de correo caído
		// generaría un incidente por cada incidente: el aviso se convertiría en la avería.
		a.log.Error("sistema: no se pudo mandar el aviso de incidente",
			zap.String("ref", in.Referencia), zap.String("para", a.para), zap.Error(err))
	}
}

// decidir aplica las dos reglas y el freno. Devuelve el motivo en palabras, que es lo que va en
// el asunto del correo.
func (a *Aviso) decidir(in Incidente) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	ahora := a.ahora()
	// Se descartan los que ya salieron de la ventana. El filtro es en sitio: la lista nunca crece
	// más allá de lo que entra en 10 minutos.
	corte := ahora.Add(-avisoVentana)
	vivos := a.recientes[:0]
	for _, t := range a.recientes {
		if t.After(corte) {
			vivos = append(vivos, t)
		}
	}
	a.recientes = append(vivos, ahora)

	var motivo string
	switch {
	case in.Panico:
		motivo = "un panic"
	case len(a.recientes) >= avisoRacha:
		motivo = fmt.Sprintf("%d errores en %d minutos", len(a.recientes), int(avisoVentana.Minutes()))
	default:
		return "", false
	}

	// El freno va DESPUÉS de decidir que había motivo, no antes: así el reloj del silencio se
	// cuenta desde el último correo mandado y no desde el último error ocurrido.
	if !a.ultimo.IsZero() && ahora.Sub(a.ultimo) < avisoSilencio {
		return "", false
	}
	a.ultimo = ahora
	return motivo, true
}

// redactar arma el correo. Sin detalle y sin traza (ver el encabezado del archivo).
func (a *Aviso) redactar(in Incidente, motivo string) (string, string) {
	ruta := in.Metodo + " " + in.Ruta
	asunto := fmt.Sprintf("[GPVDP] %s en %s", motivo, ruta)
	cuerpo := fmt.Sprintf(`El sistema registró %s.

  Referencia: %s
  Cuándo:     %s
  Dónde:      %s

Entre a Configuración › Errores del sistema y busque esa referencia para ver qué pasó.

El detalle no viaja por correo a propósito: lleva montos, cédulas y nombres de proveedores.`,
		motivo, in.Referencia, a.ahora().Format("02/01/2006 15:04"), ruta)
	return asunto, cuerpo
}
