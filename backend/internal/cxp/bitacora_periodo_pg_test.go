package cxp

// LA HUELLA DE LAS REAPERTURAS (17-dic-2026, migración 0142).
//
// QUÉ SE PROTEGE. Reabrir un mes ya existía y ya exigía motivo, pero ese motivo era ILEGIBLE:
// el UPDATE hacía `motivo=$3` —pisando el del «no aplica» anterior y, al reabrir dos veces,
// dejando solo el último texto—, la pantalla solo muestra `motivo` cuando el estado es NO_APLICA
// (y un mes reabierto queda PENDIENTE), y `auditoria_evento` guarda la acción pero NUNCA el texto.
//
// Va contra Postgres de verdad porque lo que se protege ES el SQL: que el hecho y su línea de
// bitácora entren en la MISMA transacción, que el motivo del período se limpie en vez de pisarse,
// que dos reaperturas dejen DOS líneas (lo que un puñado de columnas `reabierto_por`/`_en`/
// `_motivo` no puede), y que el conteo que marca la fila salga del listado. Nada de eso lo puede
// ejercitar un repositorio falso.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var tablasBitacora = []string{
	"empresa", "usuario", "responsabilidad_cxp", "responsabilidad_responsable",
	"responsabilidad_periodo", "responsabilidad_periodo_bitacora",
}

const (
	empBit  = "b1b1b1b1-c1c1-4a1a-8b1b-d1d1d1d1d1d1"
	usrBit  = "b2b2b2b2-c2c2-4a2a-8b2b-d2d2d2d2d2d2"
	otroBit = "b3b3b3b3-c3c3-4a3a-8b3b-d3d3d3d3d3d3"
	respBit = "b4b4b4b4-c4c4-4a4a-8b4b-d4d4d4d4d4d4"
	perBit  = "b5b5b5b5-c5c5-4a5a-8b5b-d5d5d5d5d5d5"
)

func baseDeBitacora(t *testing.T) *pgRepository {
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
	esquema := fmt.Sprintf("prueba_bitacora_%d", time.Now().UnixNano())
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
	for _, tabla := range tablasBitacora {
		if _, err := admin.Exec(ctx,
			fmt.Sprintf(`CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)`, esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("dsn: %v", err)
	}
	// El esquema se fija en la CONEXIÓN, nunca con un ALTER ROLE: eso envenenaría a todo paquete
	// que corra en paralelo y el síntoma saldría en otro módulo.
	cfg.ConnConfig.RuntimeParams["search_path"] = esquema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)

	for _, q := range []string{
		`INSERT INTO empresa (id, nombre) VALUES ('` + empBit + `', 'Valle de Paz')`,
		`INSERT INTO usuario (id, nombre, email, password_hash) VALUES ('` + usrBit + `', 'Ana Rojas', 'ana@vdp.cr', 'x')`,
		`INSERT INTO usuario (id, nombre, email, password_hash) VALUES ('` + otroBit + `', 'Bruno Mora', 'bruno@vdp.cr', 'x')`,
		`INSERT INTO responsabilidad_cxp (id, empresa_id, nombre, contraparte, dia_vencimiento, deducible)
		 VALUES ('` + respBit + `', '` + empBit + `', 'Alquiler Alajuela', 'Inmobiliaria del Oeste', 5, false)`,
		`INSERT INTO responsabilidad_periodo (id, empresa_id, responsabilidad_id, periodo, vence_en, vence_nominal, monto_esperado)
		 VALUES ('` + perBit + `', '` + empBit + `', '` + respBit + `', '2026-11', '2026-11-05', '2026-11-05', 735000)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("sembrar: %v (%s)", err, q)
		}
	}
	return &pgRepository{pool: pool}
}

/** lineas lee la bitácora cruda, sin pasar por el filtro de alcance. */
func lineasCrudas(t *testing.T, r *pgRepository) []LineaDeBitacora {
	t.Helper()
	out, err := r.BitacoraDelPeriodo(context.Background(), empBit, perBit, Alcance{Todo: true})
	if err != nil {
		t.Fatalf("leer bitácora: %v", err)
	}
	return out
}

func TestCerrarDejaSuLineaEnLaBitacora(t *testing.T) {
	r := baseDeBitacora(t)
	ctx := context.Background()

	err := r.CerrarPeriodo(ctx, empBit, perBit, CierrePeriodo{
		Estado: PerCumplida, CumplidaCon: PruebaAcuse, AcuseArchivo: "recibo-noviembre.pdf",
	}, usrBit)
	if err != nil {
		t.Fatalf("cerrar: %v", err)
	}

	l := lineasCrudas(t, r)
	if len(l) != 1 {
		t.Fatalf("esperaba 1 línea, hay %d", len(l))
	}
	if l[0].Accion != BitCumplida {
		t.Errorf("acción = %q, esperaba %q", l[0].Accion, BitCumplida)
	}
	// CON QUÉ se cerró se copia a la línea a propósito: al reabrir, la fila del período lo borra,
	// y entonces la historia sería la única que lo sabe.
	if l[0].CumplidaCon != PruebaAcuse {
		t.Errorf("cumplida_con = %q, esperaba %q", l[0].CumplidaCon, PruebaAcuse)
	}
	if l[0].UsuarioNombre != "Ana Rojas" {
		t.Errorf("usuario = %q, esperaba a quien cerró", l[0].UsuarioNombre)
	}
}

func TestReabrirLimpiaElMotivoDelPeriodoYLoGuardaEnLaBitacora(t *testing.T) {
	r := baseDeBitacora(t)
	ctx := context.Background()

	// El mes se marca «no aplica» CON su explicación…
	if err := r.CerrarPeriodo(ctx, empBit, perBit, CierrePeriodo{
		Estado: PerNoAplica, Motivo: "la sede estuvo cerrada todo noviembre",
	}, usrBit); err != nil {
		t.Fatalf("cerrar: %v", err)
	}
	// …y después alguien se da cuenta de que sí correspondía.
	if err := r.ReabrirPeriodo(ctx, empBit, perBit, "la sede abrió el 12; sí hay que pagarlo", usrBit); err != nil {
		t.Fatalf("reabrir: %v", err)
	}

	// ANTES DE LA 0142 el motivo de la reapertura se escribía ENCIMA del «no aplica», así que la
	// explicación original desaparecía. Ahora el período queda limpio y las dos viven en la
	// bitácora.
	var motivo, estado string
	if err := r.pool.QueryRow(ctx,
		`SELECT motivo, estado FROM responsabilidad_periodo WHERE id=$1::uuid`, perBit).Scan(&motivo, &estado); err != nil {
		t.Fatalf("leer período: %v", err)
	}
	if estado != PerPendiente {
		t.Errorf("estado = %q, esperaba PENDIENTE", estado)
	}
	if motivo != "" {
		t.Errorf("motivo del período = %q, esperaba vacío: el porqué vive en la bitácora", motivo)
	}

	l := lineasCrudas(t, r)
	if len(l) != 2 {
		t.Fatalf("esperaba 2 líneas (el no-aplica y la reapertura), hay %d", len(l))
	}
	// Más nueva primero: la historia se lee como se mira un extracto.
	if l[0].Accion != BitReabierta || l[0].Motivo != "la sede abrió el 12; sí hay que pagarlo" {
		t.Errorf("la primera línea debía ser la reapertura con su motivo, es %+v", l[0])
	}
	if l[1].Accion != BitNoAplica || l[1].Motivo != "la sede estuvo cerrada todo noviembre" {
		t.Errorf("la explicación del «no aplica» se perdió: %+v", l[1])
	}
}

func TestDosReaperturasDejanDosLineasYSeCuentanEnLaFila(t *testing.T) {
	r := baseDeBitacora(t)
	ctx := context.Background()

	for i, motivo := range []string{"el acuse era de otro mes", "me volví a equivocar de mes"} {
		if err := r.CerrarPeriodo(ctx, empBit, perBit, CierrePeriodo{
			Estado: PerCumplida, CumplidaCon: PruebaAcuse, AcuseArchivo: fmt.Sprintf("acuse-%d.pdf", i),
		}, usrBit); err != nil {
			t.Fatalf("cerrar %d: %v", i, err)
		}
		if err := r.ReabrirPeriodo(ctx, empBit, perBit, motivo, usrBit); err != nil {
			t.Fatalf("reabrir %d: %v", i, err)
		}
	}

	// ESTO es lo que un puñado de columnas en el período no puede: la secuencia completa.
	l := lineasCrudas(t, r)
	if len(l) != 4 {
		t.Fatalf("esperaba 4 líneas (2 cierres + 2 reaperturas), hay %d", len(l))
	}
	var reaperturas int
	for _, x := range l {
		if x.Accion == BitReabierta {
			reaperturas++
		}
	}
	if reaperturas != 2 {
		t.Errorf("reaperturas = %d, esperaba 2", reaperturas)
	}

	// Y el conteo tiene que llegar a la FILA, que es lo que la hace verse distinta de una intacta.
	filas, err := r.ListarPeriodos(ctx, empBit, FiltrosPeriodo{Periodo: "2026-11", Alcance: Alcance{Todo: true}})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if len(filas) != 1 {
		t.Fatalf("esperaba 1 fila, hay %d", len(filas))
	}
	if filas[0].VecesReabierto != 2 {
		t.Errorf("veces_reabierto = %d, esperaba 2", filas[0].VecesReabierto)
	}
}

func TestUnMesIntactoNoDiceQueFueReabierto(t *testing.T) {
	r := baseDeBitacora(t)
	filas, err := r.ListarPeriodos(context.Background(), empBit,
		FiltrosPeriodo{Periodo: "2026-11", Alcance: Alcance{Todo: true}})
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	// El LEFT JOIN del conteo no puede inventar un 1 donde no hubo nada: sin esto, TODA fila
	// aparecería marcada y la marca dejaría de significar algo.
	if filas[0].VecesReabierto != 0 {
		t.Errorf("veces_reabierto = %d en un mes que nadie tocó", filas[0].VecesReabierto)
	}
}

func TestLaBaseFrenaUnaReaperturaSinMotivo(t *testing.T) {
	r := baseDeBitacora(t)
	ctx := context.Background()
	if err := r.CerrarPeriodo(ctx, empBit, perBit, CierrePeriodo{
		Estado: PerCumplida, CumplidaCon: PruebaAcuse, AcuseArchivo: "acuse.pdf",
	}, usrBit); err != nil {
		t.Fatalf("cerrar: %v", err)
	}
	// El service ya lo frena, pero el candado tiene que estar ABAJO: reabrir sin decir por qué es
	// tapar un error en silencio, y mañana esto lo puede llamar otro camino.
	err := r.ReabrirPeriodo(ctx, empBit, perBit, "   ", usrBit)
	if err == nil {
		t.Fatal("la base aceptó una reapertura sin motivo")
	}
	// Y como falló la línea, el UPDATE tampoco quedó: el hecho y su huella son lo mismo.
	var estado string
	if err := r.pool.QueryRow(ctx,
		`SELECT estado FROM responsabilidad_periodo WHERE id=$1::uuid`, perBit).Scan(&estado); err != nil {
		t.Fatalf("leer período: %v", err)
	}
	if estado != PerCumplida {
		t.Errorf("estado = %q: la reapertura se deshizo a medias", estado)
	}
}

func TestLaBitacoraRespetaElAlcance(t *testing.T) {
	r := baseDeBitacora(t)
	ctx := context.Background()
	if err := r.CerrarPeriodo(ctx, empBit, perBit, CierrePeriodo{
		Estado: PerNoAplica, Motivo: "dato que no le toca ver a cualquiera",
	}, usrBit); err != nil {
		t.Fatalf("cerrar: %v", err)
	}

	// Alguien que no es titular ni suplente y no tiene la partida: no ve NADA. Sin esta
	// comprobación en el detalle, bastaría con adivinar un id para leer los motivos escritos de
	// una responsabilidad ajena.
	ajeno, err := r.BitacoraDelPeriodo(ctx, empBit, perBit, Alcance{UsuarioID: otroBit})
	if err != nil {
		t.Fatalf("leer como ajeno: %v", err)
	}
	if len(ajeno) != 0 {
		t.Fatalf("un ajeno leyó %d línea(s) de la historia", len(ajeno))
	}

	// Y el titular sí.
	if _, err := r.pool.Exec(ctx,
		`INSERT INTO responsabilidad_responsable (empresa_id, responsabilidad_id, usuario_id, papel)
		 VALUES ($1::uuid, $2::uuid, $3::uuid, 'TITULAR')`, empBit, respBit, otroBit); err != nil {
		t.Fatalf("asignar titular: %v", err)
	}
	suyas, err := r.BitacoraDelPeriodo(ctx, empBit, perBit, Alcance{UsuarioID: otroBit})
	if err != nil {
		t.Fatalf("leer como titular: %v", err)
	}
	if len(suyas) != 1 {
		t.Fatalf("el titular leyó %d línea(s), esperaba 1", len(suyas))
	}
}
