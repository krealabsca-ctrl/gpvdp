package bancos

// EL CICLO COMPLETO DE LA AUDITORÍA DEL PRESUPUESTO, CONTRA POSTGRESQL DE VERDAD (15-dic-2026).
//
// Un doble no puede demostrar lo que acá importa, por dos razones concretas:
//
//  1. `auditoria_evento.entidad_id` es de tipo uuid. Esa sola cosa hacía que los eventos de la meta
//     de ingreso (cuyo id era «2026-01») fallaran al insertarse, y como la auditoría es
//     best-effort, se perdían en silencio: el sistema creía que auditaba y no auditaba. Un doble en
//     memoria acepta cualquier cadena y la prueba pasaría mientras en producción no se guarda nada.
//  2. El valor anterior se lee de la base ANTES de pisarlo o borrarlo. Si esa lectura ocurriera
//     después, o mirara la fila equivocada, el evento guardaría el monto nuevo como si fuera el
//     viejo —y diría que nada cambió—. Solo una base real ordena esas dos escrituras.

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"github.com/gpvdp/erp/internal/shared"
)

const (
	empAud    = "a1a1a1a1-b1b1-4c1c-9d1d-e1e1e1e1e1e1"
	usrAud    = "a2a2a2a2-b2b2-4c2c-9d2d-e2e2e2e2e2e2"
	deptoAud  = "a3a3a3a3-b3b3-4c3c-9d3d-e3e3e3e3e3e3"
	concAud   = "a4a4a4a4-b4b4-4c4c-9d4d-e4e4e4e4e4e4"
	clasifAud = "a5a5a5a5-b5b5-4c5c-9d5d-e5e5e5e5e5e5"
)

var tablasAuditoria = []string{
	"empresa", "usuario", "departamento", "concepto", "clasificacion",
	"presupuesto_departamento", "auditoria_evento",
}

// baseDeAuditoria arma un esquema propio con las tablas que el presupuesto toca.
func baseDeAuditoria(t *testing.T) (*Service, *pgxpool.Pool) {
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
	esquema := fmt.Sprintf("prueba_aud_%d", time.Now().UnixNano())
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
	for _, tabla := range tablasAuditoria {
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

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("sembrar (%s): %v", sql, err)
		}
	}
	exec(`INSERT INTO empresa (id, nombre) VALUES ($1::uuid, 'Prueba')`, empAud)
	exec(`INSERT INTO usuario (id, nombre, email, password_hash) VALUES ($1::uuid, 'Ana Jiménez', 'ana@prueba.local', 'x')`, usrAud)
	exec(`INSERT INTO departamento (id, empresa_id, nombre) VALUES ($1::uuid, $2::uuid, 'Operaciones')`, deptoAud, empAud)
	exec(`INSERT INTO concepto (id, empresa_id, nombre) VALUES ($1::uuid, $2::uuid, 'Gastos')`, concAud, empAud)
	exec(`INSERT INTO clasificacion (id, empresa_id, concepto_id, nombre) VALUES ($1::uuid, $2::uuid, $3::uuid, 'Combustible')`,
		clasifAud, empAud, concAud)

	svc := NewService(&pgRepository{pool: pool}, shared.NewAudit(pool, zap.NewNop()), zap.NewNop(), false)
	return svc, pool
}

// CARGAR, PISAR Y BORRAR UN PRESUPUESTO DEJA TRES EVENTOS LEGIBLES, EN ESE ORDEN.
//
// Es la historia que una gerencia pide cuando su número cambió: qué había, qué quedó y quién lo
// hizo. El monto del borrado es el caso que no se puede reconstruir después de ocurrido.
func TestLaHistoriaDeUnPresupuestoSeLeeEntera(t *testing.T) {
	svc, _ := baseDeAuditoria(t)
	ctx := context.Background()

	if err := svc.GuardarPresupuesto(ctx, empAud, deptoAud, "", "2026-03", "1000000", "inicial", usrAud); err != nil {
		t.Fatalf("cargar: %v", err)
	}
	if err := svc.GuardarPresupuesto(ctx, empAud, deptoAud, "", "2026-03", "700000", "recorte", usrAud); err != nil {
		t.Fatalf("pisar: %v", err)
	}
	if err := svc.BorrarPresupuesto(ctx, empAud, deptoAud, "", "2026-03", usrAud); err != nil {
		t.Fatalf("borrar: %v", err)
	}

	movs, err := svc.AuditoriaDePresupuesto(ctx, empAud, "", 0)
	if err != nil {
		t.Fatalf("leer la auditoría: %v", err)
	}
	if len(movs) != 3 {
		t.Fatalf("se guardaron %d eventos, se esperaban 3: %+v", len(movs), movs)
	}
	// Del más reciente al más viejo: borrado, reemplazo, alta.
	borrado, reemplazo, alta := movs[0], movs[1], movs[2]

	if borrado.Movimiento != "Borrado" || borrado.MontoAnterior != "700000.00" {
		t.Errorf("borrado: movimiento=%q monto anterior=%q; se esperaba Borrado y 700000.00",
			borrado.Movimiento, borrado.MontoAnterior)
	}
	if reemplazo.Movimiento != "Reemplazado" ||
		reemplazo.MontoAnterior != "1000000.00" || reemplazo.MontoNuevo != "700000.00" {
		t.Errorf("reemplazo: %q de %q a %q; se esperaba Reemplazado de 1000000.00 a 700000.00",
			reemplazo.Movimiento, reemplazo.MontoAnterior, reemplazo.MontoNuevo)
	}
	if alta.Movimiento != "Cargado" || alta.MontoAnterior != "" {
		t.Errorf("alta: %q con anterior %q; se esperaba Cargado sin monto anterior",
			alta.Movimiento, alta.MontoAnterior)
	}
	for _, m := range movs {
		if m.Usuario != "Ana Jiménez" {
			t.Errorf("el autor se perdió en %s: %q", m.Accion, m.Usuario)
		}
		if m.Area != "Operaciones" {
			t.Errorf("el área se perdió en %s: %q", m.Accion, m.Area)
		}
		if m.AnteriorSinRegistrar {
			t.Errorf("%s quedó marcado como «sin registrar» y sí se registró", m.Accion)
		}
	}
	if reemplazo.Nota != "recorte" {
		t.Errorf("la nota del reemplazo: %q", reemplazo.Nota)
	}
}

// LA DECLARACIÓN POR RANGO REGISTRA LO QUE PISÓ, MES A MES.
//
// Declarar el año encima de meses corregidos a mano borra esas correcciones, y el evento es el
// único lugar donde queda qué se borró: la fila nueva ya no las tiene.
func TestLaDeclaracionDelAnioRegistraLoQuePiso(t *testing.T) {
	svc, _ := baseDeAuditoria(t)
	ctx := context.Background()

	// Dos meses cargados a mano, con montos DISTINTOS.
	if err := svc.GuardarPresupuesto(ctx, empAud, deptoAud, "", "2026-01", "1000000", "", usrAud); err != nil {
		t.Fatalf("enero: %v", err)
	}
	if err := svc.GuardarPresupuesto(ctx, empAud, deptoAud, "", "2026-07", "4000000", "", usrAud); err != nil {
		t.Fatalf("julio: %v", err)
	}
	// Y encima, el año entero a un solo monto.
	if _, err := svc.GuardarPresupuestoEnRango(ctx, empAud, deptoAud, "", "2026-01", "2026-12",
		"2000000", "plan 2026", usrAud); err != nil {
		t.Fatalf("declarar el año: %v", err)
	}

	movs, err := svc.AuditoriaDePresupuesto(ctx, empAud, "", 0)
	if err != nil {
		t.Fatalf("leer la auditoría: %v", err)
	}
	decl := movs[0]
	if decl.Periodo != "2026-01 a 2026-12" {
		t.Errorf("periodo = %q", decl.Periodo)
	}
	if decl.MontoAnterior != "" {
		t.Errorf("pisó montos distintos y eligió uno: %q", decl.MontoAnterior)
	}
	if decl.Movimiento != "Reemplazado" {
		t.Errorf("movimiento = %q: pisó dos meses con monto", decl.Movimiento)
	}
	for _, esperado := range []string{"12 meses", "10 nuevos, 2 reemplazados", "montos distintos"} {
		if !strings.Contains(decl.Detalle, esperado) {
			t.Errorf("el detalle no dice %q: %q", esperado, decl.Detalle)
		}
	}
}

// LA META DE INGRESO AHORA SÍ SE GUARDA.
//
// Antes el id del evento era el período («2026-04»), la columna es uuid y el INSERT fallaba
// entero: cero eventos de `presupuesto_ingreso` en una base con 26 de presupuesto de gasto. Esta
// prueba falla si alguien vuelve a poner una clave de negocio ahí.
func TestLaMetaDeIngresoDejaHuella(t *testing.T) {
	svc, pool := baseDeAuditoria(t)
	ctx := context.Background()

	// El repositorio de metas vive en otras tablas; lo que se prueba acá es el EVENTO, así que se
	// audita directo con la misma llamada que hace el servicio.
	svc.auditarMeta(ctx, empAud, usrAud, "GUARDAR_META_INGRESO", "2026-04", clasifAud, "800000.00", "900000.00")

	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM auditoria_evento WHERE entidad = 'presupuesto_ingreso'`).Scan(&n); err != nil {
		t.Fatalf("contar: %v", err)
	}
	if n != 1 {
		t.Fatalf("eventos de meta de ingreso guardados: %d, se esperaba 1", n)
	}

	movs, err := svc.AuditoriaDePresupuesto(ctx, empAud, "", 0)
	if err != nil {
		t.Fatalf("leer: %v", err)
	}
	if len(movs) != 1 {
		t.Fatalf("la auditoría devolvió %d movimientos", len(movs))
	}
	m := movs[0]
	if m.Que != "Meta de ingreso" || m.Periodo != "2026-04" {
		t.Errorf("que=%q periodo=%q", m.Que, m.Periodo)
	}
	if m.Partida != "Combustible" {
		t.Errorf("la partida no se resolvió desde el id de la entidad: %q", m.Partida)
	}
	if m.MontoAnterior != "800000.00" || m.MontoNuevo != "900000.00" {
		t.Errorf("de %q a %q", m.MontoAnterior, m.MontoNuevo)
	}
}

// EL FILTRO POR ÁREA NO TRAE LAS DE AL LADO.
//
// Una gerencia que abre la auditoría de su área no debería ver pasar los montos de las otras.
func TestElFiltroPorAreaRecortaDeVerdad(t *testing.T) {
	svc, pool := baseDeAuditoria(t)
	ctx := context.Background()
	const otro = "a6a6a6a6-b6b6-4c6c-9d6d-e6e6e6e6e6e6"
	if _, err := pool.Exec(ctx,
		`INSERT INTO departamento (id, empresa_id, nombre) VALUES ($1::uuid, $2::uuid, 'Mercadeo')`,
		otro, empAud); err != nil {
		t.Fatalf("sembrar el otro departamento: %v", err)
	}
	if err := svc.GuardarPresupuesto(ctx, empAud, deptoAud, "", "2026-03", "100000", "", usrAud); err != nil {
		t.Fatalf("operaciones: %v", err)
	}
	if err := svc.GuardarPresupuesto(ctx, empAud, otro, "", "2026-03", "200000", "", usrAud); err != nil {
		t.Fatalf("mercadeo: %v", err)
	}

	todos, err := svc.AuditoriaDePresupuesto(ctx, empAud, "", 0)
	if err != nil {
		t.Fatalf("sin filtro: %v", err)
	}
	if len(todos) != 2 {
		t.Fatalf("sin filtro se esperaban 2 movimientos, llegaron %d", len(todos))
	}
	solo, err := svc.AuditoriaDePresupuesto(ctx, empAud, deptoAud, 0)
	if err != nil {
		t.Fatalf("con filtro: %v", err)
	}
	if len(solo) != 1 || solo[0].Area != "Operaciones" {
		t.Fatalf("el filtro devolvió %d movimientos: %+v", len(solo), solo)
	}
}

// LA AUDITORÍA DE UNA EMPRESA NO SE VE DESDE OTRA.
func TestLaAuditoriaNoCruzaEmpresas(t *testing.T) {
	svc, pool := baseDeAuditoria(t)
	ctx := context.Background()
	const otraEmpresa = "a7a7a7a7-b7b7-4c7c-9d7d-e7e7e7e7e7e7"
	if _, err := pool.Exec(ctx,
		`INSERT INTO empresa (id, nombre) VALUES ($1::uuid, 'La otra')`, otraEmpresa); err != nil {
		t.Fatalf("sembrar la otra empresa: %v", err)
	}
	if err := svc.GuardarPresupuesto(ctx, empAud, deptoAud, "", "2026-03", "100000", "", usrAud); err != nil {
		t.Fatalf("guardar: %v", err)
	}
	movs, err := svc.AuditoriaDePresupuesto(ctx, otraEmpresa, "", 0)
	if err != nil {
		t.Fatalf("leer desde la otra empresa: %v", err)
	}
	if len(movs) != 0 {
		t.Fatalf("la otra empresa vio %d movimientos ajenos: %+v", len(movs), movs)
	}
}
