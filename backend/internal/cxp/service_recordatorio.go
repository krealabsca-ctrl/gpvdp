package cxp

// La orquesta de los recordatorios (migración 0144): decide, reserva, arma el texto y manda.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gpvdp/erp/internal/plantillas"
	"github.com/gpvdp/erp/internal/shared"
)

// ZonaCR es la hora de Costa Rica. Se fija en -6 y no se lee de la máquina a propósito: el
// servidor puede estar en UTC, y «ayer» a las 23:00 UTC todavía es hoy en San José. Un aviso que
// se corre un día según dónde esté instalado el servidor no es un recordatorio, es una lotería.
// Costa Rica no tiene horario de verano, así que el desplazamiento fijo es correcto todo el año.
var ZonaCR = time.FixedZone("CR", -6*60*60)

// HoyEnCR es el día de hoy en San José.
func HoyEnCR(ahora time.Time) time.Time {
	return soloElDia(ahora.In(ZonaCR))
}

// ResultadoRecordatorios es lo que dejó una corrida. Se devuelve entero —y no solo un número—
// porque la pantalla tiene que poder mostrar los dos silencios: a cuántos no se les escribió por
// no tener correo, y cuántos avisos ya habían salido hoy.
type ResultadoRecordatorios struct {
	Dia       string      `json:"dia"`
	Enviados  int         `json:"enviados"`
	Omitidos  int         `json:"omitidos"`
	Fallidos  int         `json:"fallidos"`
	SinCorreo []SinCorreo `json:"sin_correo"`
	Resumen   bool        `json:"resumen"`
}

// CorrerRecordatorios manda los avisos que corresponden a ese día.
//
// Es idempotente por diseño: llamarla cuatro veces el mismo día manda los correos UNA vez (ver
// ReservarRecordatorio). Por eso el proceso programado puede despertar cada seis horas sin
// llevar ninguna cuenta propia, y por eso el botón «correr ahora» de la pantalla es inofensivo.
func (s *Service) CorrerRecordatorios(ctx context.Context, empresaID string, ahora time.Time) (ResultadoRecordatorios, error) {
	hoy := HoyEnCR(ahora)
	res := ResultadoRecordatorios{Dia: hoy.Format("2006-01-02"), SinCorreo: []SinCorreo{}}

	cal, err := s.CalendarioHabil(ctx, empresaID)
	if err != nil {
		return res, err
	}
	res.Resumen = EsDiaDeResumenSemanal(cal, hoy)

	// La ventana: el mes en curso entero (que es lo que lleva el resumen semanal) más los días
	// que necesitan los avisos puntuales, que en el día 1 o el último del mes se salen del mes.
	inicioMes := time.Date(hoy.Year(), hoy.Month(), 1, 0, 0, 0, 0, time.UTC)
	finMes := inicioMes.AddDate(0, 1, -1)
	desde, hasta := inicioMes, finMes
	if d := hoy.AddDate(0, 0, -1); d.Before(desde) {
		desde = d
	}
	if h := hoy.AddDate(0, 0, DiasAntesDelAviso); h.After(hasta) {
		hasta = h
	}

	pendientes, err := s.repo.PendientesParaRecordar(ctx, empresaID, desde, hasta)
	if err != nil {
		return res, err
	}
	avisos, sinCorreo := AvisosDelDia(hoy, pendientes, res.Resumen)
	res.SinCorreo = sinCorreo

	for _, a := range avisos {
		id, err := s.repo.ReservarRecordatorio(ctx, empresaID, a.Clase, a.UsuarioID, hoy, len(a.Filas))
		if errors.Is(err, ErrRecordatorioYaEnviado) {
			res.Omitidos++
			continue
		}
		if err != nil {
			return res, err
		}
		asunto, cuerpo := s.textoDelRecordatorio(ctx, empresaID, a)
		if s.mailer == nil {
			res.Fallidos++
			_ = s.repo.AnotarFalloRecordatorio(ctx, id, "el correo saliente no está configurado")
			continue
		}
		if _, _, err := s.mailer.EnviarConAdjunto(ctx, empresaID, shared.Sobre{
			Para: a.Email, Asunto: asunto, Cuerpo: cuerpo,
		}); err != nil {
			res.Fallidos++
			s.logWarn("cxp: no se pudo mandar el recordatorio a "+a.Email, err)
			// El motivo se guarda recortado: la pantalla lo muestra en una celda, y un error de
			// SMTP de tres líneas la rompe sin decir nada más que la primera.
			_ = s.repo.AnotarFalloRecordatorio(ctx, id, recortar(err.Error(), 200))
			continue
		}
		res.Enviados++
	}
	return res, nil
}

// textoDelRecordatorio arma el correo desde la plantilla de la empresa, con el texto de fábrica
// como respaldo. Es el mismo patrón del aviso de corte: si la empresa no editó el texto, igual
// sale uno completo.
func (s *Service) textoDelRecordatorio(ctx context.Context, empresaID string, a AvisoDeRecordatorio) (string, string) {
	clave := map[string]string{
		RecSemanal:   plantillas.ClaveCxPRespSemanal,
		RecPorVencer: plantillas.ClaveCxPRespPorVencer,
		RecVencida:   plantillas.ClaveCxPRespVencida,
	}[a.Clase]
	valores := ValoresDelRecordatorio(a)
	if s.plantillas != nil {
		if asunto, cuerpo, err := s.plantillas.Armar(ctx, empresaID, clave, valores); err == nil {
			return asunto, cuerpo
		}
	}
	t, _ := plantillas.TipoPorClave(clave)
	return plantillas.Render(t.AsuntoDefault, valores), plantillas.Render(t.CuerpoDefault, valores)
}

// ValoresDelRecordatorio llena las variables de la plantilla.
//
// La lista va YA ARMADA en una sola variable y no como una tabla: el correo es texto plano, y
// cada línea trae lo único que se necesita para decidir —qué es, cuándo vence y cuánto—.
func ValoresDelRecordatorio(a AvisoDeRecordatorio) map[string]string {
	verbo := "vence el"
	if a.Clase == RecVencida {
		verbo = "venció el"
	}
	lineas := make([]string, 0, len(a.Filas))
	for _, f := range a.Filas {
		monto := shared.MontoConMoneda(f.MontoEsperado, f.Moneda)
		if f.MontoTipo != "FIJO" {
			// Un monto variable anunciado como exacto hace que alguien transfiera la cifra del
			// correo en vez de mirar la factura.
			monto += " aprox."
		}
		linea := fmt.Sprintf("  · %s — %s %s — %s", f.Nombre, verbo, f.VenceEn.Format("02/01/2006"), monto)
		if strings.TrimSpace(f.Contraparte) != "" {
			linea += " — " + f.Contraparte
		}
		lineas = append(lineas, linea)
	}
	nota := ""
	if a.EsSuplente {
		nota = "Usted figura como suplente"
		if strings.TrimSpace(a.Titular) != "" {
			nota += " de " + a.Titular
		}
		nota += " en estas obligaciones."
	}
	return map[string]string{
		"NOMBRE_PERSONA": a.Nombre,
		"CUANTAS":        strconv.Itoa(len(a.Filas)),
		"LISTA":          strings.Join(lineas, "\n"),
		"NOTA_SUPLENTE":  nota,
	}
}

// RecordatoriosEnviados es el historial para la pantalla.
func (s *Service) RecordatoriosEnviados(ctx context.Context, empresaID string, limite int) ([]RecordatorioEnviado, error) {
	return s.repo.RecordatoriosEnviados(ctx, empresaID, limite)
}

// EmpresasConRecordatorios son las que lo tienen encendido (lo usa el proceso programado).
func (s *Service) EmpresasConRecordatorios(ctx context.Context) ([]string, error) {
	return s.repo.EmpresasConRecordatorios(ctx)
}

// recortar corta un texto largo sin partir una runa por la mitad.
func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ── El interruptor ───────────────────────────────────────────────────────────────────────────

// ClaveRecordatorios es el parámetro que enciende los avisos, por empresa.
const ClaveRecordatorios = "RECORDATORIOS_RESPONSABILIDADES"

// EstadoRecordatorios es lo que muestra la pantalla.
type EstadoRecordatorios struct {
	Encendido bool                  `json:"encendido"`
	Historial []RecordatorioEnviado `json:"historial"`
}

// EstadoDeLosRecordatorios dice si están encendidos y qué salió últimamente.
func (s *Service) EstadoDeLosRecordatorios(ctx context.Context, empresaID string) (EstadoRecordatorios, error) {
	out := EstadoRecordatorios{Historial: []RecordatorioEnviado{}}
	params, err := s.repo.ParametrosValidacion(ctx, empresaID)
	if err != nil {
		return out, err
	}
	for _, p := range params {
		if p.Clave == ClaveRecordatorios {
			out.Encendido = esSi(p.Valor)
		}
	}
	hist, err := s.repo.RecordatoriosEnviados(ctx, empresaID, 100)
	if err != nil {
		return out, err
	}
	out.Historial = hist
	return out, nil
}

// EncenderRecordatorios prende o apaga los avisos de esa empresa.
//
// Queda en auditoría: encenderlo hace que el sistema empiece a escribirle a gente a nombre de la
// empresa, y apagarlo hace que deje de avisar sin que nadie lo note. Las dos cosas son
// decisiones de las que después hay que poder decir quién y cuándo.
func (s *Service) EncenderRecordatorios(ctx context.Context, empresaID string, encendido bool, usuarioID string) error {
	valor := "false"
	if encendido {
		valor = "true"
	}
	filas, err := s.repo.GuardarParametroValidacion(ctx, empresaID, ClaveRecordatorios, valor, usuarioID)
	if err != nil {
		return err
	}
	if filas == 0 {
		return ErrParametroInvalido
	}
	s.auditarEntidad(ctx, empresaID, "cxp_parametro", empresaID, "CAMBIAR_RECORDATORIOS", usuarioID)
	return nil
}

// esSi lee el valor de texto del parámetro con la misma tolerancia que la consulta SQL del
// proceso programado: si las dos no coinciden, la pantalla diría «encendido» mientras el proceso
// no manda nada.
func esSi(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "1", "si", "sí":
		return true
	}
	return false
}
