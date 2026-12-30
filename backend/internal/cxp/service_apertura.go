package cxp

// Que el mes se abra solo (migración 0145).
//
// EL OLVIDO DEL OLVIDO: si nadie pulsa «Abrir el mes» no hay filas, y sin filas no hay nada
// vencido ni nada por vencer. El tablero queda en cero y todo parece en orden. Un módulo que
// falla así es peor que no tenerlo, porque el silencio se ve igual que el éxito.

import (
	"context"
	"time"
)

// ClaveAperturaAutomatica es el parámetro que la enciende, por empresa.
const ClaveAperturaAutomatica = "APERTURA_AUTOMATICA_MES"

// AperturaDelMes es una vez que el sistema abrió un mes.
type AperturaDelMes struct {
	Periodo   string `json:"periodo"`
	Cuantas   int    `json:"cuantas"`
	AbiertoEn string `json:"abierto_en"`
}

// EstadoApertura es lo que muestra la pantalla.
type EstadoApertura struct {
	Encendido bool             `json:"encendido"`
	Historial []AperturaDelMes `json:"historial"`
}

// ResultadoApertura es lo que dejó una corrida.
type ResultadoApertura struct {
	Periodo string `json:"periodo"`
	Creadas int    `json:"creadas"`
	// YaEstaba dice que el mes ya tenía todas sus filas. No es un fallo: es el caso normal
	// desde el segundo despertar del día.
	YaEstaba bool `json:"ya_estaba"`
	Apagada  bool `json:"apagada"`
}

// AbrirElMesSolo abre el mes EN CURSO si falta.
//
// El mes se toma en hora de Costa Rica: a las 02:00 UTC del día 1 todavía es el último día del
// mes anterior en San José, y abrir «el mes en curso» con el reloj del servidor abriría el mes
// equivocado durante seis horas cada mes.
//
// Nunca abre meses pasados. La primera corrida en una instalación con historia crearía si no
// doce meses de obligaciones vencidas que nadie declaró y que ya no se pueden resolver.
func (s *Service) AbrirElMesSolo(ctx context.Context, empresaID string, ahora time.Time) (ResultadoApertura, error) {
	periodo := HoyEnCR(ahora).Format("2006-01")
	res := ResultadoApertura{Periodo: periodo}

	encendida, err := s.aperturaEncendida(ctx, empresaID)
	if err != nil {
		return res, err
	}
	if !encendida {
		res.Apagada = true
		return res, nil
	}

	// `esperadas = -1` salta la comprobación de «el plan cambió desde que lo viste», que existe
	// para proteger a una PERSONA de confirmar un plan viejo. Acá no hay nadie mirando: lo que
	// haya en el momento de correr es lo correcto.
	//
	// Y se llama al MISMO camino que el botón —mismas responsabilidades activas, mismo
	// calendario, mismas fechas corridas—. Una segunda implementación «para el automático» se
	// desincronizaría de la de la pantalla en la primera regla que cambiara.
	plan, err := s.AbrirMes(ctx, empresaID, periodo, -1, "")
	if err != nil {
		return res, err
	}
	res.Creadas = plan.VaACrear
	res.YaEstaba = plan.VaACrear == 0

	// El registro va DESPUÉS de abrir, al revés que los recordatorios (migración 0144). Allá la
	// fila se escribe antes porque un correo repetido no se puede deshacer; acá la operación ya
	// es idempotente por sí misma —`UNIQUE (responsabilidad_id, periodo)` impide duplicar filas—
	// así que si el registro falla, el próximo ciclo vuelve a intentar sin crear nada de más.
	if res.Creadas > 0 {
		if err := s.repo.AnotarAperturaDelMes(ctx, empresaID, periodo, res.Creadas); err != nil {
			s.logWarn("cxp: el mes se abrió pero no se pudo dejar constancia", err)
		}
	}
	return res, nil
}

// EstadoDeLaApertura dice si está encendida y qué meses abrió el sistema.
func (s *Service) EstadoDeLaApertura(ctx context.Context, empresaID string) (EstadoApertura, error) {
	out := EstadoApertura{Historial: []AperturaDelMes{}}
	encendida, err := s.aperturaEncendida(ctx, empresaID)
	if err != nil {
		return out, err
	}
	out.Encendido = encendida
	hist, err := s.repo.AperturasAutomaticas(ctx, empresaID, 24)
	if err != nil {
		return out, err
	}
	out.Historial = hist
	return out, nil
}

// EncenderApertura prende o apaga la apertura automática de esa empresa.
func (s *Service) EncenderApertura(ctx context.Context, empresaID string, encendido bool, usuarioID string) error {
	valor := "false"
	if encendido {
		valor = "true"
	}
	filas, err := s.repo.GuardarParametroValidacion(ctx, empresaID, ClaveAperturaAutomatica, valor, usuarioID)
	if err != nil {
		return err
	}
	if filas == 0 {
		return ErrParametroInvalido
	}
	// Apagarlo devuelve el sistema al estado en que el mes depende de que alguien se acuerde, y
	// de eso hay que poder decir quién y cuándo.
	s.auditarEntidad(ctx, empresaID, "cxp_parametro", empresaID, "CAMBIAR_APERTURA_AUTOMATICA", usuarioID)
	return nil
}

// EmpresasConApertura son las que la tienen encendida (lo usa el proceso programado).
func (s *Service) EmpresasConApertura(ctx context.Context) ([]string, error) {
	return s.repo.EmpresasConApertura(ctx)
}

// aperturaEncendida lee el parámetro con la misma tolerancia que la consulta del proceso.
func (s *Service) aperturaEncendida(ctx context.Context, empresaID string) (bool, error) {
	params, err := s.repo.ParametrosValidacion(ctx, empresaID)
	if err != nil {
		return false, err
	}
	for _, p := range params {
		if p.Clave == ClaveAperturaAutomatica {
			return esSi(p.Valor), nil
		}
	}
	// Sin el parámetro —una empresa creada antes de la migración y nunca sembrada— se elige NO
	// abrir: inventar filas en una empresa que nadie configuró es peor que no abrirlas.
	return false, nil
}
