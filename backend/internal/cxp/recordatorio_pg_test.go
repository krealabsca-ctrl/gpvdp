package cxp

// LOS RECORDATORIOS CONTRA LA BASE (17-dic-2026, migración 0144).
//
// La aritmética y la orquesta ya están probadas sin base. Lo que se prueba ACÁ es lo único que
// un repositorio falso no puede ejercitar, y es justo lo que sostiene todo lo demás:
//
//   · que el UNIQUE sea de verdad el candado contra el correo repetido —si lo escribiera la
//     aplicación en vez de la base, dos procesos despertando a la vez mandarían dos correos—;
//   · que la consulta de pendientes respete el aislamiento por empresa y no le mande a nadie
//     una lista con obligaciones de otra;
//   · y que el interruptor nazca APAGADO, que es lo que impide que instalar una actualización
//     empiece a escribirle a gente.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	empRec   = "a1a1a1a1-b1b1-4c1c-8d1d-e1e1e1e1e1e1"
	otraRec  = "a2a2a2a2-b2b2-4c2c-8d2d-e2e2e2e2e2e2"
	titRec   = "a3a3a3a3-b3b3-4c3c-8d3d-e3e3e3e3e3e3"
	supRec   = "a4a4a4a4-b4b4-4c4c-8d4d-e4e4e4e4e4e4"
	idaRec   = "a5a5a5a5-b5b5-4c5c-8d5d-e5e5e5e5e5e5" // responsabilidad
	periRec  = "a6a6a6a6-b6b6-4c6c-8d6d-e6e6e6e6e6e6" // su período
	fueraRec = "a7a7a7a7-b7b7-4c7c-8d7d-e7e7e7e7e7e7" // usuario inactivo
)

func baseDeRecordatorios(t *testing.T) *pgRepository {
	t.Helper()
	dsn := os.Getenv("GPVDP_TEST_DSN")
	if dsn == "" {
		dsn = "postgres://gpvdp:localdev@127.0.0.1:5432/gpvdp?sslmode=disable"
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("sin base de datos (%v)", err)
	}
	if err := admin.Ping(ctx); err != nil {
		admin.Close()
		t.Skipf("sin base de datos (%v)", err)
	}
	esquema := fmt.Sprintf("prueba_recordatorio_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA `+esquema); err != nil {
		admin.Close()
		t.Fatalf("crear esquema: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), `DROP SCHEMA `+esquema+` CASCADE`); err != nil {
			t.Errorf("borrar esquema: %v", err)
		}
		admin.Close()
	})
	// INCLUDING ALL copia el UNIQUE (empresa, clase, usuario, día), que es lo que se prueba.
	for _, tabla := range []string{
		"empresa", "usuario", "cxp_parametro", "recordatorio_responsabilidad",
		"apertura_automatica_mes",
		"proveedor", "clasificacion", "departamento",
		"responsabilidad_cxp", "responsabilidad_responsable", "responsabilidad_periodo",
	} {
		if _, err := admin.Exec(ctx,
			fmt.Sprintf(`CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)`, esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("dsn: %v", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = esquema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, q := range []string{
		`INSERT INTO empresa (id, nombre) VALUES ('` + empRec + `', 'Valle de Paz')`,
		`INSERT INTO empresa (id, nombre) VALUES ('` + otraRec + `', 'Memorial Pets')`,
		`INSERT INTO usuario (id, nombre, email, password_hash) VALUES ('` + titRec + `', 'Fernando', 'fernando@vdp.cr', 'x')`,
		`INSERT INTO usuario (id, nombre, email, password_hash) VALUES ('` + supRec + `', 'Ana', 'ana@vdp.cr', 'x')`,
		// Un usuario que YA NO TRABAJA acá pero sigue puesto como titular de algo.
		`INSERT INTO usuario (id, nombre, email, password_hash, activo) VALUES ('` + fueraRec + `', 'Marta', 'marta@vdp.cr', 'x', false)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("sembrar: %v (%s)", err, q)
		}
	}
	return &pgRepository{pool: pool}
}

// sembrarResponsabilidad deja un acuerdo con su mes abierto y sus dos personas.
func sembrarResponsabilidad(t *testing.T, r *pgRepository, empresaID, titularID string, vence string) {
	t.Helper()
	ctx := context.Background()
	qs := []string{
		fmt.Sprintf(`INSERT INTO responsabilidad_cxp (id, empresa_id, nombre, contraparte, tipo, periodicidad, dia_vencimiento, moneda, monto_esperado, monto_tipo, respaldo_tipo, deducible, estado)
		             VALUES ('%s', '%s', 'Alquiler Oficina', 'Arrendante S.A.', 'PAGO', 'MENSUAL', 13, 'CRC', 850000, 'FIJO', 'NINGUNO', false, 'ACTIVA')`, idaRec, empresaID),
		fmt.Sprintf(`INSERT INTO responsabilidad_responsable (empresa_id, responsabilidad_id, usuario_id, papel) VALUES ('%s', '%s', '%s', 'TITULAR')`, empresaID, idaRec, titularID),
		fmt.Sprintf(`INSERT INTO responsabilidad_responsable (empresa_id, responsabilidad_id, usuario_id, papel) VALUES ('%s', '%s', '%s', 'SUPLENTE')`, empresaID, idaRec, supRec),
		fmt.Sprintf(`INSERT INTO responsabilidad_periodo (id, empresa_id, responsabilidad_id, periodo, vence_en, vence_nominal, monto_esperado, moneda, estado)
		             VALUES ('%s', '%s', '%s', '2026-11', '%s', '%s', 850000, 'CRC', 'PENDIENTE')`, periRec, empresaID, idaRec, vence, vence),
	}
	for _, q := range qs {
		if _, err := r.pool.Exec(ctx, q); err != nil {
			t.Fatalf("sembrar responsabilidad: %v (%s)", err, q)
		}
	}
}

func TestElMismoAvisoNoSePuedeReservarDosVecesElMismoDia(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	dia := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)

	if _, err := r.ReservarRecordatorio(ctx, empRec, RecPorVencer, titRec, dia, 1); err != nil {
		t.Fatalf("la primera reserva tenía que pasar: %v", err)
	}
	// ESTE es el candado. Sin él, el ticker de 6 horas manda el mismo correo cuatro veces.
	_, err := r.ReservarRecordatorio(ctx, empRec, RecPorVencer, titRec, dia, 1)
	if !errors.Is(err, ErrRecordatorioYaEnviado) {
		t.Fatalf("la segunda reserva del mismo día devolvió %v, se esperaba ErrRecordatorioYaEnviado", err)
	}

	// Pero AL DÍA SIGUIENTE sí se puede: el candado es por día, no para siempre.
	if _, err := r.ReservarRecordatorio(ctx, empRec, RecPorVencer, titRec, dia.AddDate(0, 0, 1), 1); err != nil {
		t.Fatalf("el día siguiente tenía que poder reservarse: %v", err)
	}
	// Y otra clase el mismo día también: el resumen semanal y el «vence en 3 días» son dos
	// correos distintos que pueden caer el mismo lunes.
	if _, err := r.ReservarRecordatorio(ctx, empRec, RecSemanal, titRec, dia, 3); err != nil {
		t.Fatalf("otra clase el mismo día tenía que poder reservarse: %v", err)
	}
}

func TestLoPendienteDeUnaEmpresaNoSeVeDesdeOtra(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	sembrarResponsabilidad(t, r, empRec, titRec, "2026-11-13")
	desde, hasta := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	mios, err := r.PendientesParaRecordar(ctx, empRec, desde, hasta)
	if err != nil {
		t.Fatalf("pendientes: %v", err)
	}
	if len(mios) != 1 {
		t.Fatalf("la empresa dueña vio %d pendientes, se esperaba 1", len(mios))
	}
	if mios[0].TitularEmail != "fernando@vdp.cr" || mios[0].SuplenteEmail != "ana@vdp.cr" {
		t.Errorf("los correos no vinieron en la misma consulta: %+v", mios[0])
	}

	ajenos, err := r.PendientesParaRecordar(ctx, otraRec, desde, hasta)
	if err != nil {
		t.Fatalf("pendientes de la otra: %v", err)
	}
	if len(ajenos) != 0 {
		t.Fatalf("la otra empresa vio %d pendientes ajenos; tenía que ver 0", len(ajenos))
	}
}

func TestAUnUsuarioInactivoNoSeLeEscribePeroSuNombreSeDice(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	sembrarResponsabilidad(t, r, empRec, fueraRec, "2026-11-13")

	pend, err := r.PendientesParaRecordar(ctx, empRec,
		time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("pendientes: %v", err)
	}
	if len(pend) != 1 {
		t.Fatalf("se esperaba 1 pendiente, vinieron %d", len(pend))
	}
	// A quien ya no trabaja acá no se le escribe...
	if pend[0].TitularEmail != "" {
		t.Errorf("se iba a escribir a un usuario inactivo: %q", pend[0].TitularEmail)
	}
	// ...pero su nombre sí viaja, para que la pantalla pueda decir que esa responsabilidad se
	// quedó sin quién la atienda. Sin el nombre, el silencio no se puede explicar.
	if pend[0].TitularNombre != "Marta" {
		t.Errorf("el nombre del titular inactivo se perdió: %q", pend[0].TitularNombre)
	}
}

func TestUnMesYaResueltoNoGeneraRecordatorios(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	sembrarResponsabilidad(t, r, empRec, titRec, "2026-11-13")
	if _, err := r.pool.Exec(ctx,
		`UPDATE responsabilidad_periodo SET estado = 'CUMPLIDA', cumplida_con = 'ACUSE', acuse_archivo = 'recibo.pdf' WHERE id = $1::uuid`, periRec); err != nil {
		t.Fatalf("cerrar el mes: %v", err)
	}

	pend, err := r.PendientesParaRecordar(ctx, empRec,
		time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("pendientes: %v", err)
	}
	if len(pend) != 0 {
		t.Fatalf("un mes ya resuelto generó %d recordatorios", len(pend))
	}
}

func TestUnAcuerdoSuspendidoDejaDePedirAtencion(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	sembrarResponsabilidad(t, r, empRec, titRec, "2026-11-13")
	if _, err := r.pool.Exec(ctx,
		`UPDATE responsabilidad_cxp SET estado = 'SUSPENDIDA', motivo_estado = 'el local se desocupó' WHERE id = $1::uuid`, idaRec); err != nil {
		t.Fatalf("suspender: %v", err)
	}

	pend, err := r.PendientesParaRecordar(ctx, empRec,
		time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("pendientes: %v", err)
	}
	// Si alguien lo suspendió fue justamente para que dejara de pedir atención.
	if len(pend) != 0 {
		t.Fatalf("un acuerdo suspendido generó %d recordatorios", len(pend))
	}
}

func TestLosRecordatoriosNacenApagados(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	// Se siembra el parámetro como lo hace la migración: en 'false'.
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO cxp_parametro (empresa_id, clave, valor) VALUES ($1::uuid, $2, 'false')`,
		empRec, ClaveRecordatorios); err != nil {
		t.Fatalf("sembrar el parámetro: %v", err)
	}

	encendidas, err := r.EmpresasConRecordatorios(ctx)
	if err != nil {
		t.Fatalf("empresas con recordatorios: %v", err)
	}
	// ESTE es el guardarraíl de la instalación: actualizar el sistema no puede empezar a
	// escribirle a gente a nombre de la empresa.
	if len(encendidas) != 0 {
		t.Fatalf("una empresa quedó encendida sin que nadie lo decidiera: %v", encendidas)
	}

	if _, err := r.pool.Exec(ctx,
		`UPDATE cxp_parametro SET valor = 'true' WHERE empresa_id = $1::uuid AND clave = $2`,
		empRec, ClaveRecordatorios); err != nil {
		t.Fatalf("encender: %v", err)
	}
	encendidas, err = r.EmpresasConRecordatorios(ctx)
	if err != nil {
		t.Fatalf("empresas con recordatorios: %v", err)
	}
	if len(encendidas) != 1 || encendidas[0] != empRec {
		t.Fatalf("al encenderlo tenía que aparecer la empresa: %v", encendidas)
	}
}

func TestElFalloQuedaEscritoEnLaFila(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	dia := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)

	id, err := r.ReservarRecordatorio(ctx, empRec, RecVencida, titRec, dia, 2)
	if err != nil {
		t.Fatalf("reservar: %v", err)
	}
	if err := r.AnotarFalloRecordatorio(ctx, id, "conexión rechazada"); err != nil {
		t.Fatalf("anotar el fallo: %v", err)
	}

	hist, err := r.RecordatoriosEnviados(ctx, empRec, 10)
	if err != nil {
		t.Fatalf("historial: %v", err)
	}
	if len(hist) != 1 {
		t.Fatalf("el historial trae %d filas, se esperaba 1", len(hist))
	}
	if hist[0].Error != "conexión rechazada" {
		t.Errorf("el fallo no quedó visible: %+v", hist[0])
	}
	if hist[0].Usuario != "Fernando" || hist[0].Cuantas != 2 {
		t.Errorf("el historial no dice a quién ni cuántas: %+v", hist[0])
	}
}

func TestLaHoraDelHistorialEsLaDeCostaRica(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	dia := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

	id, err := r.ReservarRecordatorio(ctx, empRec, RecVencida, titRec, dia, 1)
	if err != nil {
		t.Fatalf("reservar: %v", err)
	}
	// 02:01 UTC del 18 es todavía el 17 a las 20:01 en San José.
	if _, err := r.pool.Exec(ctx,
		"UPDATE recordatorio_responsabilidad SET enviado_en = '2026-12-18 02:01:00+00' WHERE id = $1::uuid", id); err != nil {
		t.Fatalf("fijar la hora: %v", err)
	}

	hist, err := r.RecordatoriosEnviados(ctx, empRec, 10)
	if err != nil {
		t.Fatalf("historial: %v", err)
	}
	// Sin la conversión, la fila se contradice sola: dice que el aviso del día 17 salió el 18.
	if hist[0].EnviadoEn != "2026-12-17 20:01" {
		t.Errorf("EnviadoEn = %q, se esperaba la hora de Costa Rica (2026-12-17 20:01)", hist[0].EnviadoEn)
	}
	if hist[0].Dia != "2026-12-17" {
		t.Errorf("Dia = %q, se esperaba 2026-12-17", hist[0].Dia)
	}
}

// ── La apertura automática del mes (migración 0145) ─────────────────────────────────────────

func TestLaAperturaAutomaticaNaceEncendida(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	// Se siembra como lo hace la migración: en 'true'. Al revés que los recordatorios, y la
	// diferencia es deliberada: abrir el mes no le escribe a nadie —hace lo mismo que el botón—
	// mientras que un correo sale a nombre de la empresa hacia una persona.
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO cxp_parametro (empresa_id, clave, valor) VALUES ($1::uuid, $2, 'true')`,
		empRec, ClaveAperturaAutomatica); err != nil {
		t.Fatalf("sembrar el parámetro: %v", err)
	}

	encendidas, err := r.EmpresasConApertura(ctx)
	if err != nil {
		t.Fatalf("empresas con apertura: %v", err)
	}
	if len(encendidas) != 1 || encendidas[0] != empRec {
		t.Fatalf("la empresa tenía que nacer con la apertura encendida: %v", encendidas)
	}
}

func TestElRastroDeLaAperturaNoSeDuplicaYSuma(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()

	if err := r.AnotarAperturaDelMes(ctx, empRec, "2026-12", 7); err != nil {
		t.Fatalf("anotar: %v", err)
	}
	// Si alguien declara una responsabilidad A MITAD DE MES, la siguiente corrida abre esa sola
	// y el rastro tiene que sumarla, no escribir una segunda línea del mismo mes ni perderla.
	if err := r.AnotarAperturaDelMes(ctx, empRec, "2026-12", 1); err != nil {
		t.Fatalf("anotar la segunda: %v", err)
	}

	hist, err := r.AperturasAutomaticas(ctx, empRec, 10)
	if err != nil {
		t.Fatalf("historial: %v", err)
	}
	if len(hist) != 1 {
		t.Fatalf("el mes salió en %d líneas, tenía que salir en 1", len(hist))
	}
	if hist[0].Periodo != "2026-12" || hist[0].Cuantas != 8 {
		t.Errorf("el rastro no sumó: %+v (se esperaban 8)", hist[0])
	}
}

func TestElRastroDeUnaEmpresaNoSeVeDesdeOtra(t *testing.T) {
	r := baseDeRecordatorios(t)
	ctx := context.Background()
	if err := r.AnotarAperturaDelMes(ctx, empRec, "2026-12", 7); err != nil {
		t.Fatalf("anotar: %v", err)
	}

	ajeno, err := r.AperturasAutomaticas(ctx, otraRec, 10)
	if err != nil {
		t.Fatalf("historial ajeno: %v", err)
	}
	if len(ajeno) != 0 {
		t.Fatalf("la otra empresa vio %d aperturas ajenas", len(ajeno))
	}
}
