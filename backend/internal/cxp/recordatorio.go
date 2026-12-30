package cxp

// Los recordatorios de las responsabilidades (migración 0144).
//
// Este archivo es ARITMÉTICA PURA: no toca base de datos ni manda correo. Decide, dado un día y
// la lista de lo pendiente, QUÉ avisos corresponden y A QUIÉN. Esa separación es lo que permite
// probar el calendario de avisos —el lunes de un feriado, el mes que no vence nunca, la persona
// sin correo— sin levantar Postgres ni un servidor SMTP.
//
// Lo que pidió el usuario (17-dic-2026) fueron las dos cosas juntas:
//
//   · el RESUMEN SEMANAL, que es el panorama: todo lo que le toca a esa persona en el mes;
//   · y los AVISOS PUNTUALES: 3 días antes de cada vencimiento y el día después si sigue abierto.

import (
	"sort"
	"strings"
	"time"
)

// Clases de aviso. Son las tres que el usuario eligió, y son también los tres valores del CHECK
// de `recordatorio_responsabilidad`.
const (
	// RecSemanal es el panorama del primer día hábil de la semana.
	RecSemanal = "SEMANAL"
	// RecPorVencer sale DiasAntesDelAviso días antes de la fecha.
	RecPorVencer = "POR_VENCER"
	// RecVencida sale el día después de la fecha, si el mes sigue sin resolverse.
	RecVencida = "VENCIDA"
)

// DiasAntesDelAviso es cuántos días antes del vencimiento sale el aviso puntual.
//
// Son 3 y no 7 (los DiasPorVencer del semáforo) a propósito: el semáforo pinta una ventana ancha
// para que la pantalla muestre lo que se viene, y un correo con una semana de anticipación se
// archiva y se olvida. Tres días es el plazo en que todavía se puede hacer una transferencia sin
// correr.
const DiasAntesDelAviso = 3

// PendienteParaAvisar es un mes sin resolver con las dos personas que lo cubren.
//
// El correo del titular y el del suplente vienen ADENTRO y no se buscan después: sin eso, armar
// un aviso de diez filas serían diez viajes a la base por el mismo dato.
type PendienteParaAvisar struct {
	PeriodoID         string
	ResponsabilidadID string
	Nombre            string
	Contraparte       string
	// VenceEn es la fecha YA CORRIDA al día hábil (migración 0143): es el día en que de verdad
	// hay que pagar, que es sobre el que se avisa.
	VenceEn       time.Time
	MontoEsperado string
	Moneda        string
	MontoTipo     string

	TitularID      string
	TitularNombre  string
	TitularEmail   string
	SuplenteID     string
	SuplenteNombre string
	SuplenteEmail  string
}

// AvisoDeRecordatorio es UN correo: una persona, una clase, y todo lo que le toca.
//
// Se agrupa por persona y no por responsabilidad por una razón concreta: quien tiene ocho
// obligaciones vencidas no necesita ocho correos, necesita uno con las ocho. Mandar uno por fila
// es la forma más rápida de que una regla de bandeja los mande a una carpeta que nadie abre, y
// con ellos se va el aviso que sí importaba.
type AvisoDeRecordatorio struct {
	Clase     string
	UsuarioID string
	Nombre    string
	Email     string
	// EsSuplente dice que esta persona recibe el aviso por cubrir a otra, no por ser la dueña.
	// El texto cambia: a un suplente hay que decirle de quién es la responsabilidad.
	EsSuplente bool
	Titular    string
	Filas      []PendienteParaAvisar
}

// SinCorreo es alguien a quien le tocaba un aviso y no se le pudo mandar porque su ficha no
// tiene correo. NO es un error del sistema, es un dato que falta — y queda a la vista en la
// pantalla en vez de perderse, porque un recordatorio que nunca sale es indistinguible de uno
// que no hacía falta.
type SinCorreo struct {
	Clase     string
	UsuarioID string
	Nombre    string
	Cuantas   int
}

// AvisosDelDia decide qué correos salen hoy.
//
// `hoy` se compara por DÍA, nunca por instante: todas las fechas se normalizan a medianoche UTC
// antes de restarse. Sin eso, «vence en 3 días» dependería de la hora a la que el proceso
// despertó, y el mismo aviso saldría o no según fuera antes o después del mediodía.
func AvisosDelDia(hoy time.Time, pendientes []PendienteParaAvisar, esDiaDeResumen bool) ([]AvisoDeRecordatorio, []SinCorreo) {
	hoy = soloElDia(hoy)
	// Por persona y clase: el mapa ES la agrupación.
	type llave struct {
		clase   string
		usuario string
	}
	juntos := map[llave]*AvisoDeRecordatorio{}
	faltantes := map[llave]*SinCorreo{}

	sumar := func(clase, usuarioID, nombre, email string, esSuplente bool, titular string, f PendienteParaAvisar) {
		if strings.TrimSpace(usuarioID) == "" {
			return // nadie a cargo: eso lo denuncia la pantalla, no un correo a nadie.
		}
		k := llave{clase, usuarioID}
		if strings.TrimSpace(email) == "" {
			if s, ok := faltantes[k]; ok {
				s.Cuantas++
			} else {
				faltantes[k] = &SinCorreo{Clase: clase, UsuarioID: usuarioID, Nombre: nombre, Cuantas: 1}
			}
			return
		}
		if a, ok := juntos[k]; ok {
			a.Filas = append(a.Filas, f)
			return
		}
		juntos[k] = &AvisoDeRecordatorio{Clase: clase, UsuarioID: usuarioID, Nombre: nombre,
			Email: email, EsSuplente: esSuplente, Titular: titular, Filas: []PendienteParaAvisar{f}}
	}

	for _, p := range pendientes {
		faltan := int(soloElDia(p.VenceEn).Sub(hoy).Hours() / 24)
		switch {
		case faltan == DiasAntesDelAviso:
			// Tres días antes: solo al titular. Copiar al suplente por algo que todavía va en
			// fecha es la forma de que el suplente deje de leer los correos del sistema, y
			// entonces tampoco lee el que le llega cuando de verdad hay que cubrir.
			sumar(RecPorVencer, p.TitularID, p.TitularNombre, p.TitularEmail, false, "", p)
		case faltan == -1:
			// Venció ayer y sigue abierto: acá sí entra el suplente, que es a lo que vino.
			sumar(RecVencida, p.TitularID, p.TitularNombre, p.TitularEmail, false, "", p)
			sumar(RecVencida, p.SuplenteID, p.SuplenteNombre, p.SuplenteEmail, true, p.TitularNombre, p)
		}
		if esDiaDeResumen {
			sumar(RecSemanal, p.TitularID, p.TitularNombre, p.TitularEmail, false, "", p)
		}
	}

	avisos := make([]AvisoDeRecordatorio, 0, len(juntos))
	for _, a := range juntos {
		// Dentro de un correo, lo que vence antes va primero: es el orden en que hay que
		// atenderlo.
		sort.SliceStable(a.Filas, func(i, j int) bool {
			if !a.Filas[i].VenceEn.Equal(a.Filas[j].VenceEn) {
				return a.Filas[i].VenceEn.Before(a.Filas[j].VenceEn)
			}
			return a.Filas[i].Nombre < a.Filas[j].Nombre
		})
		avisos = append(avisos, *a)
	}
	// Orden estable entre correos: sin esto, dos corridas del mismo día producen el mismo
	// resultado en distinto orden y ninguna prueba puede afirmar nada.
	sort.SliceStable(avisos, func(i, j int) bool {
		if avisos[i].Clase != avisos[j].Clase {
			return avisos[i].Clase < avisos[j].Clase
		}
		if avisos[i].Nombre != avisos[j].Nombre {
			return avisos[i].Nombre < avisos[j].Nombre
		}
		return avisos[i].UsuarioID < avisos[j].UsuarioID
	})

	sinCorreo := make([]SinCorreo, 0, len(faltantes))
	for _, s := range faltantes {
		sinCorreo = append(sinCorreo, *s)
	}
	sort.SliceStable(sinCorreo, func(i, j int) bool {
		if sinCorreo[i].Clase != sinCorreo[j].Clase {
			return sinCorreo[i].Clase < sinCorreo[j].Clase
		}
		return sinCorreo[i].Nombre < sinCorreo[j].Nombre
	})
	return avisos, sinCorreo
}

// EsDiaDeResumenSemanal dice si hoy sale el panorama de la semana.
//
// Es el PRIMER DÍA HÁBIL de la semana, no «el lunes»: con el calendario de la migración 0143 ya
// cargado, mandar el resumen un lunes feriado es mandarlo a una oficina cerrada, y para cuando
// alguien lo abre el martes ya tiene un día menos de margen. Si el calendario no cubre ese año,
// se cae al lunes —que es lo que se sabe sin inventar nada—.
func EsDiaDeResumenSemanal(cal CalendarioHabil, hoy time.Time) bool {
	hoy = soloElDia(hoy)
	if !cal.Cubre(hoy.Year()) {
		return hoy.Weekday() == time.Monday
	}
	if !cal.EsHabil(hoy) {
		return false
	}
	// Desde el lunes de esta semana hasta hoy: si hubo un hábil antes, el resumen ya salió.
	lunes := hoy.AddDate(0, 0, -diasDesdeElLunes(hoy))
	for d := lunes; d.Before(hoy); d = d.AddDate(0, 0, 1) {
		if cal.EsHabil(d) {
			return false
		}
	}
	return true
}

// diasDesdeElLunes cuenta cuántos días pasaron desde el lunes de esa semana. Go pone el domingo
// en 0, así que el domingo está a 6 días de SU lunes, no a -1.
func diasDesdeElLunes(t time.Time) int {
	if t.Weekday() == time.Sunday {
		return 6
	}
	return int(t.Weekday()) - 1
}

// soloElDia tira la hora y la zona: deja la medianoche UTC de ese día.
func soloElDia(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
