package cxp

// EL CALENDARIO DE DÍAS HÁBILES CONTRA LA BASE (17-dic-2026, migración 0143).
//
// La aritmética ya está probada sin base en feriado_test.go. Lo que se prueba ACÁ es lo único
// que un repositorio falso no puede ejercitar: que `feriado` sea la primera tabla del módulo con
// `empresa_id` NULO a propósito y que eso NO se convierta en una fuga. Un feriado del país lo
// tienen que ver las tres empresas; uno propio de una empresa, solo ella. Entre esas dos frases
// hay un `OR` en el SQL, y un `OR` mal puesto en una condición de empresa es exactamente la clase
// de error que el CLAUDE.md prohíbe.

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
	empFer  = "f1f1f1f1-c1c1-4a1a-8b1b-d1d1d1d1d1d1"
	otraFer = "f2f2f2f2-c2c2-4a2a-8b2b-d2d2d2d2d2d2"
	usrFer  = "f3f3f3f3-c3c3-4a3a-8b3b-d3d3d3d3d3d3"
)

func baseDeFeriados(t *testing.T) *pgRepository {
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
	esquema := fmt.Sprintf("prueba_feriado_%d", time.Now().UnixNano())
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
	// `INCLUDING ALL` copia los CHECK y los índices —los dos UNIQUE parciales incluidos, que son
	// justamente lo que se prueba— pero NO las claves foráneas.
	for _, tabla := range []string{
		"empresa", "usuario", "feriado",
		"proveedor", "clasificacion", "departamento",
		"responsabilidad_cxp", "responsabilidad_responsable",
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
		`INSERT INTO empresa (id, nombre) VALUES ('` + empFer + `', 'Valle de Paz')`,
		`INSERT INTO empresa (id, nombre) VALUES ('` + otraFer + `', 'Memorial Pets')`,
		`INSERT INTO usuario (id, nombre, email, password_hash) VALUES ('` + usrFer + `', 'Ana Rojas', 'ana@vdp.cr', 'x')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("sembrar: %v (%s)", err, q)
		}
	}
	return &pgRepository{pool: pool}
}

// El feriado del país lo ven las dos empresas; el propio, solo la suya. Las dos mitades importan:
// si solo se probara la primera, un SQL que devolviera TODO pasaría la prueba.
func TestElFeriadoDelPaisLoVenTodasYElPropioNo(t *testing.T) {
	r := baseDeFeriados(t)
	ctx := context.Background()

	if _, err := r.CrearFeriado(ctx, empFer, FeriadoInput{Fecha: "2026-12-25", Nombre: "Navidad", Bancario: true}, usrFer); err != nil {
		t.Fatalf("crear el feriado del país: %v", err)
	}
	if _, err := r.CrearFeriado(ctx, empFer, FeriadoInput{Fecha: "2026-10-09", Nombre: "Aniversario de Valle de Paz", SoloEstaEmpresa: true, Bancario: true}, usrFer); err != nil {
		t.Fatalf("crear el feriado propio: %v", err)
	}

	mios, err := r.ListarFeriados(ctx, empFer, "", "")
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if len(mios) != 2 {
		t.Fatalf("Valle de Paz tenía que ver los dos, vio %d", len(mios))
	}

	ajenos, err := r.ListarFeriados(ctx, otraFer, "", "")
	if err != nil {
		t.Fatalf("listar de la otra: %v", err)
	}
	if len(ajenos) != 1 {
		t.Fatalf("Memorial Pets solo tenía que ver la Navidad, vio %d: %+v", len(ajenos), ajenos)
	}
	if ajenos[0].Nombre != "Navidad" {
		t.Fatalf("y el que ve tiene que ser el del país, vio %q", ajenos[0].Nombre)
	}
	if !ajenos[0].DelPais {
		t.Error("el feriado sin empresa tiene que venir marcado como del país")
	}
	if ajenos[0].DiaSemana != "viernes" {
		t.Errorf("el 25-dic-2026 es viernes, dijo %q", ajenos[0].DiaSemana)
	}
}

// Dos feriados nacionales el mismo día serían una fila duplicada en la pantalla y un nombre que
// manda sobre el otro sin razón. El índice parcial lo impide y el repositorio lo traduce.
func TestNoSePuedeRepetirUnFeriadoNacional(t *testing.T) {
	r := baseDeFeriados(t)
	ctx := context.Background()
	if _, err := r.CrearFeriado(ctx, empFer, FeriadoInput{Fecha: "2026-12-25", Nombre: "Navidad", Bancario: true}, usrFer); err != nil {
		t.Fatalf("el primero: %v", err)
	}
	_, err := r.CrearFeriado(ctx, empFer, FeriadoInput{Fecha: "2026-12-25", Nombre: "Navidad otra vez", Bancario: true}, usrFer)
	if !errors.Is(err, ErrFeriadoRepetido) {
		t.Fatalf("tenía que rebotar como repetido, dio %v", err)
	}
}

// Pero el propio de una empresa SÍ puede caer el mismo día que uno nacional: son dos ámbitos.
func TestUnFeriadoPropioPuedeCaerElMismoDiaQueUnoNacional(t *testing.T) {
	r := baseDeFeriados(t)
	ctx := context.Background()
	if _, err := r.CrearFeriado(ctx, empFer, FeriadoInput{Fecha: "2026-12-25", Nombre: "Navidad", Bancario: true}, usrFer); err != nil {
		t.Fatalf("el nacional: %v", err)
	}
	if _, err := r.CrearFeriado(ctx, empFer, FeriadoInput{Fecha: "2026-12-25", Nombre: "Cierre de planta", SoloEstaEmpresa: true, Bancario: false}, usrFer); err != nil {
		t.Fatalf("el propio tenía que entrar: %v", err)
	}
}

// Los años cargados son lo que hace honesto al cálculo. Si esta consulta se equivoca, el sistema
// corre fechas de años que no conoce.
func TestLosAniosSalenDeLoQueDeVerdadHayCargado(t *testing.T) {
	r := baseDeFeriados(t)
	ctx := context.Background()
	for _, f := range []FeriadoInput{
		{Fecha: "2026-12-25", Nombre: "Navidad", Bancario: true},
		{Fecha: "2026-01-01", Nombre: "Año Nuevo", Bancario: true},
		{Fecha: "2027-01-01", Nombre: "Año Nuevo", Bancario: true},
	} {
		if _, err := r.CrearFeriado(ctx, empFer, f, usrFer); err != nil {
			t.Fatalf("sembrar %s: %v", f.Fecha, err)
		}
	}
	anios, err := r.AniosConFeriados(ctx, empFer)
	if err != nil {
		t.Fatalf("años: %v", err)
	}
	if len(anios) != 2 || anios[0] != 2026 || anios[1] != 2027 {
		t.Fatalf("esperaba [2026 2027], dio %v", anios)
	}
}

// Quitar un feriado de otra empresa tiene que ser un «no existe», no un borrado silencioso.
func TestNoSePuedeBorrarElFeriadoPropioDeOtraEmpresa(t *testing.T) {
	r := baseDeFeriados(t)
	ctx := context.Background()
	id, err := r.CrearFeriado(ctx, otraFer, FeriadoInput{Fecha: "2026-10-09", Nombre: "Aniversario de Memorial Pets", SoloEstaEmpresa: true, Bancario: true}, usrFer)
	if err != nil {
		t.Fatalf("crear: %v", err)
	}
	if err := r.EliminarFeriado(ctx, empFer, id); !errors.Is(err, ErrFeriadoNoEncontrado) {
		t.Fatalf("desde otra empresa tenía que ser «no existe», dio %v", err)
	}
	if err := r.EliminarFeriado(ctx, otraFer, id); err != nil {
		t.Fatalf("desde la suya tenía que borrarse: %v", err)
	}
}

// Un feriado sin nombre deja una fila que la pantalla no puede explicar. Lo frena la base, no
// solo el formulario: por eso se prueba contra Postgres.
func TestLaBaseFrenaUnFeriadoSinNombre(t *testing.T) {
	r := baseDeFeriados(t)
	_, err := r.CrearFeriado(context.Background(), empFer, FeriadoInput{Fecha: "2026-12-25", Nombre: "   ", Bancario: true}, usrFer)
	if !errors.Is(err, ErrFeriadoSinNombre) {
		t.Fatalf("tenía que rebotar por falta de nombre, dio %v", err)
	}
}

// ── LA CONVENCIÓN DE CADA ACUERDO ──────────────────────────────────────────────────────────────
//
// Esto se prueba contra la base porque el valor que NO llega es el que hace daño: una convención
// vacía la rechaza el CHECK con un 500, y una convención vacía tratada como «ANTERIOR» le
// cambiaría la regla de fecha a un acuerdo que nadie tocó. Las dos cosas pasaron de verdad: el
// campo se agregó a la base, al dominio, al repositorio y al formulario, pero NO al request del
// handler, así que el primer intento de guardar desde la pantalla devolvió 500.

func crearAcuerdo(t *testing.T, r *pgRepository, in ResponsabilidadInput) Responsabilidad {
	t.Helper()
	in.Nombre = "Telefonía"
	in.Contraparte = "ICE"
	if in.DiaVencimiento == 0 {
		in.DiaVencimiento = 15
	}
	if in.Periodicidad == "" {
		in.Periodicidad = "MENSUAL"
	}
	if in.MontoEsperado == "" {
		in.MontoEsperado = "15000"
	}
	if in.Moneda == "" {
		in.Moneda = "CRC"
	}
	if in.MontoTipo == "" {
		in.MontoTipo = "FIJO"
	}
	if in.Tipo == "" {
		in.Tipo = "PAGO"
	}
	if in.RespaldoTipo == "" {
		in.RespaldoTipo = "NINGUNO"
	}
	out, err := r.CrearResponsabilidad(context.Background(), empFer, in, usrFer)
	if err != nil {
		t.Fatalf("crear acuerdo: %v", err)
	}
	return out
}

// Un acuerdo nuevo SIN convención declarada nace con el valor de fábrica, no con una cadena vacía
// que el CHECK rechace.
func TestUnAcuerdoSinConvencionNaceConLaDeFabrica(t *testing.T) {
	r := baseDeFeriados(t)
	out := crearAcuerdo(t, r, ResponsabilidadInput{})
	if out.ConvencionDiaHabil != ConvencionAnterior {
		t.Fatalf("esperaba %q, quedó %q", ConvencionAnterior, out.ConvencionDiaHabil)
	}
}

func TestLaConvencionDeclaradaSeGuarda(t *testing.T) {
	r := baseDeFeriados(t)
	out := crearAcuerdo(t, r, ResponsabilidadInput{ConvencionDiaHabil: ConvencionSiguiente})
	if out.ConvencionDiaHabil != ConvencionSiguiente {
		t.Fatalf("esperaba %q, quedó %q", ConvencionSiguiente, out.ConvencionDiaHabil)
	}
}

// Y editar SIN mandar el campo no le cambia la regla a un acuerdo que ya la tenía. Es la promesa
// de la migración: lo declarado antes no se mueve de fecha hasta que alguien lo toque.
func TestEditarSinMandarLaConvencionNoLaPisa(t *testing.T) {
	r := baseDeFeriados(t)
	out := crearAcuerdo(t, r, ResponsabilidadInput{ConvencionDiaHabil: ConvencionNinguna})

	editado, err := r.ActualizarResponsabilidad(context.Background(), empFer, out.ID, ResponsabilidadInput{
		Nombre: "Telefonía", Contraparte: "ICE", DiaVencimiento: 20, Periodicidad: "MENSUAL",
		MontoEsperado: "16000", Moneda: "CRC", MontoTipo: "FIJO", Tipo: "PAGO", RespaldoTipo: "NINGUNO",
	})
	if err != nil {
		t.Fatalf("editar: %v", err)
	}
	if editado.DiaVencimiento != 20 {
		t.Fatalf("el resto del acuerdo sí tenía que cambiar: día %d", editado.DiaVencimiento)
	}
	if editado.ConvencionDiaHabil != ConvencionNinguna {
		t.Fatalf("la convención se pisó: esperaba %q, quedó %q", ConvencionNinguna, editado.ConvencionDiaHabil)
	}
}

func TestEditarConUnaConvencionNuevaSiLaCambia(t *testing.T) {
	r := baseDeFeriados(t)
	out := crearAcuerdo(t, r, ResponsabilidadInput{ConvencionDiaHabil: ConvencionNinguna})

	editado, err := r.ActualizarResponsabilidad(context.Background(), empFer, out.ID, ResponsabilidadInput{
		Nombre: "Telefonía", Contraparte: "ICE", DiaVencimiento: 15, Periodicidad: "MENSUAL",
		MontoEsperado: "15000", Moneda: "CRC", MontoTipo: "FIJO", Tipo: "PAGO", RespaldoTipo: "NINGUNO",
		ConvencionDiaHabil: ConvencionAnterior,
	})
	if err != nil {
		t.Fatalf("editar: %v", err)
	}
	if editado.ConvencionDiaHabil != ConvencionAnterior {
		t.Fatalf("esperaba %q, quedó %q", ConvencionAnterior, editado.ConvencionDiaHabil)
	}
}
