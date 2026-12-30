package cxp

// QUE EL MES SE ABRA SOLO (17-dic-2026, migración 0145).
//
// Lo que se protege acá es el modo de falla más peligroso de todo el módulo: si el mes no se
// abre, NO HAY FILAS, y sin filas no hay nada vencido ni nada por vencer. El tablero queda en
// cero y todo parece en orden. El silencio se ve exactamente igual que el éxito.
//
// Y el contrario: que abrir solo no se convierta en abrir de más.

import (
	"context"
	"testing"
	"time"

	"go.uber.org/zap"
)

const empApertura = "99999999-8888-4777-8666-555555555555"

// servicioQueAbre arma el servicio con una responsabilidad activa y el interruptor en el valor
// que se le pida.
func servicioQueAbre(encendida bool, yaTienenFila bool) (*Service, *fakeRepo) {
	valor := "false"
	if encendida {
		valor = "true"
	}
	repo := &fakeRepo{
		parametros: []ParametroCxP{{Clave: ClaveAperturaAutomatica, Valor: valor}},
		respActivas: []Responsabilidad{{
			ID: "r1", Nombre: "Alquiler", Periodicidad: "MENSUAL", DiaVencimiento: 13,
			Moneda: "CRC", MontoEsperado: "850000.00", MontoTipo: "FIJO", Estado: RespActiva,
			ConvencionDiaHabil: ConvencionNinguna,
		}},
		abrirMesCreadas: -1, // -1 = crea todas las que se le pasen
	}
	if yaTienenFila {
		repo.conFilaEnElMes = map[string]bool{"r1": true}
	}
	return NewService(repo, nil, zap.NewNop()), repo
}

func TestApagadaNoAbreNada(t *testing.T) {
	svc, repo := servicioQueAbre(false, false)

	res, err := svc.AbrirElMesSolo(context.Background(), empApertura, time.Now())
	if err != nil {
		t.Fatalf("apagada no puede fallar: %v", err)
	}
	if !res.Apagada || res.Creadas != 0 {
		t.Fatalf("apagada abrió cosas: %+v", res)
	}
	// Ni siquiera se llamó a abrir: apagado significa apagado.
	if repo.capAbrirMesSet {
		t.Error("se llamó a AbrirMes con la apertura apagada")
	}
}

func TestEncendidaAbreElMesEnCursoYDejaConstancia(t *testing.T) {
	svc, repo := servicioQueAbre(true, false)
	ahora := time.Date(2026, 11, 10, 9, 0, 0, 0, ZonaCR)

	res, err := svc.AbrirElMesSolo(context.Background(), empApertura, ahora)
	if err != nil {
		t.Fatalf("abrir: %v", err)
	}
	if res.Periodo != "2026-11" {
		t.Errorf("abrió el período %q, se esperaba 2026-11", res.Periodo)
	}
	if res.Creadas != 1 {
		t.Fatalf("creó %d filas, se esperaba 1", res.Creadas)
	}
	// La constancia es lo que distingue «lo abrió el sistema» de «lo abrió alguien»: la
	// auditoría no puede decirlo, porque guarda el período en una columna uuid y lo pierde.
	if repo.capAperturaPeriodo != "2026-11" || repo.capAperturaCuantas != 1 {
		t.Errorf("no quedó constancia de la apertura: %q / %d", repo.capAperturaPeriodo, repo.capAperturaCuantas)
	}
}

func TestElMesEnCursoSeTomaEnHoraDeCostaRica(t *testing.T) {
	svc, _ := servicioQueAbre(true, false)
	// 02:00 UTC del 1 de enero es todavía el 31 de DICIEMBRE en San José. Con el reloj del
	// servidor, el sistema abriría enero durante las primeras seis horas de cada mes —y dejaría
	// diciembre sin abrir justo el día en que alguien lo iba a necesitar—.
	ahora := time.Date(2027, 1, 1, 2, 0, 0, 0, time.UTC)

	res, err := svc.AbrirElMesSolo(context.Background(), empApertura, ahora)
	if err != nil {
		t.Fatalf("abrir: %v", err)
	}
	if res.Periodo != "2026-12" {
		t.Errorf("abrió %q; a las 02:00 UTC del 1 de enero en San José todavía es diciembre", res.Periodo)
	}
}

func TestSiElMesYaEstabaAbiertoNoCreaNiAnotaNada(t *testing.T) {
	svc, repo := servicioQueAbre(true, true) // la responsabilidad ya tiene su fila
	ahora := time.Date(2026, 11, 10, 9, 0, 0, 0, ZonaCR)

	res, err := svc.AbrirElMesSolo(context.Background(), empApertura, ahora)
	if err != nil {
		t.Fatalf("abrir: %v", err)
	}
	if !res.YaEstaba || res.Creadas != 0 {
		t.Fatalf("creó filas de un mes ya abierto: %+v", res)
	}
	// Y NO deja una línea de «abrí cero»: el proceso despierta cuatro veces al día, y un rastro
	// que se escribe siempre deja de ser un rastro y pasa a ser ruido.
	if repo.capAperturaPeriodo != "" {
		t.Errorf("anotó una apertura que no ocurrió: %q", repo.capAperturaPeriodo)
	}
}

func TestSinElParametroNoSeAbreNada(t *testing.T) {
	// Una empresa creada antes de la migración y nunca sembrada. Inventar filas en una empresa
	// que nadie configuró es peor que no abrirlas.
	repo := &fakeRepo{parametros: []ParametroCxP{}, abrirMesCreadas: -1}
	svc := NewService(repo, nil, zap.NewNop())

	res, err := svc.AbrirElMesSolo(context.Background(), empApertura, time.Now())
	if err != nil {
		t.Fatalf("sin parámetro no puede fallar: %v", err)
	}
	if !res.Apagada || repo.capAbrirMesSet {
		t.Fatalf("sin el parámetro se abrió algo: %+v", res)
	}
}

func TestLaAperturaAutomaticaUsaElMismoCaminoQueElBoton(t *testing.T) {
	svc, repo := servicioQueAbre(true, false)
	ahora := time.Date(2026, 11, 10, 9, 0, 0, 0, ZonaCR)

	if _, err := svc.AbrirElMesSolo(context.Background(), empApertura, ahora); err != nil {
		t.Fatalf("abrir: %v", err)
	}
	// Las filas que se mandan a crear tienen que traer lo mismo que trae el botón: período,
	// fecha corrida y fecha nominal. Una segunda implementación «para el automático» se
	// desincronizaría de la pantalla en la primera regla que cambiara.
	if len(repo.capAbrirMes) != 1 {
		t.Fatalf("se mandaron %d filas, se esperaba 1", len(repo.capAbrirMes))
	}
	f := repo.capAbrirMes[0]
	if f.Periodo != "2026-11" || f.VenceEn != "2026-11-13" || f.VenceNominal != "2026-11-13" {
		t.Errorf("la fila no salió como la del botón: %+v", f)
	}
}
