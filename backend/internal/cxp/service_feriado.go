package cxp

import (
	"context"
	"strings"
	"time"
)

// El calendario de días hábiles: leer, agregar y quitar feriados (migración 0143).

// CalendarioHabil arma el calendario con todo lo cargado para esta empresa.
//
// Se vuelve a leer en cada apertura de mes en vez de guardarse en memoria: son dos docenas de
// filas, y un calendario cacheado se queda viejo justo el día en que alguien corrige un feriado
// —que es el día en que la corrección importa—.
func (s *Service) CalendarioHabil(ctx context.Context, empresaID string) (CalendarioHabil, error) {
	feriados, err := s.repo.ListarFeriados(ctx, empresaID, "", "")
	if err != nil {
		return CalendarioHabil{}, err
	}
	anios, err := s.repo.AniosConFeriados(ctx, empresaID)
	if err != nil {
		return CalendarioHabil{}, err
	}
	return NuevoCalendarioHabil(feriados, anios), nil
}

// EstadoDelCalendario es lo que la pantalla necesita para no mentir: los feriados y hasta qué año
// llega el calendario.
type EstadoDelCalendario struct {
	Feriados []Feriado `json:"feriados"`
	Anios    []int     `json:"anios"`
	// HastaAnio es el último año cargado. La pantalla avisa cuando el año que viene no está:
	// sin ese aviso, el primer enero sin feriados pasa inadvertido y las fechas dejan de correrse
	// en silencio, que es la peor forma de fallar.
	HastaAnio int `json:"hasta_anio"`
	// FaltaElProximoAnio compara contra el año en curso, no contra una constante.
	FaltaElProximoAnio bool `json:"falta_el_proximo_anio"`
}

// Feriados devuelve el calendario completo con su estado.
func (s *Service) Feriados(ctx context.Context, empresaID string) (EstadoDelCalendario, error) {
	feriados, err := s.repo.ListarFeriados(ctx, empresaID, "", "")
	if err != nil {
		return EstadoDelCalendario{}, err
	}
	anios, err := s.repo.AniosConFeriados(ctx, empresaID)
	if err != nil {
		return EstadoDelCalendario{}, err
	}
	e := EstadoDelCalendario{Feriados: feriados, Anios: anios}
	for _, a := range anios {
		if a > e.HastaAnio {
			e.HastaAnio = a
		}
	}
	proximo := time.Now().Year() + 1
	e.FaltaElProximoAnio = e.HastaAnio < proximo
	return e, nil
}

// AgregarFeriado suma un día al calendario.
func (s *Service) AgregarFeriado(ctx context.Context, empresaID string, in FeriadoInput, usuarioID string) (string, error) {
	in.Nombre = strings.TrimSpace(in.Nombre)
	if in.Nombre == "" {
		return "", ErrFeriadoSinNombre
	}
	if _, err := time.Parse("2006-01-02", in.Fecha); err != nil {
		return "", ErrFeriadoFechaInvalida
	}
	return s.repo.CrearFeriado(ctx, empresaID, in, usuarioID)
}

// QuitarFeriado saca un día del calendario.
func (s *Service) QuitarFeriado(ctx context.Context, empresaID, id string) error {
	return s.repo.EliminarFeriado(ctx, empresaID, id)
}
