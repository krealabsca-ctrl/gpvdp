package bancos

// LA VENTANA DE DÍAS, CONTRA LA BASE DE VERDAD (8-dic-2026).
//
// Va contra PostgreSQL y no contra un doble porque el recorte VIVE EN EL SQL: las dos pantallas
// reusan el cálculo de Finanzas, que devuelve la serie ya agregada por mes, y a esa altura el día
// del movimiento se perdió. Un fake que devuelve lo que le sembraron no puede demostrar nada sobre
// un `EXTRACT(DAY FROM …)` que nunca corre.
//
// Los montos son `día × 1.000` a propósito: así la SUMA identifica exactamente qué días entraron.
// Contar movimientos no alcanzaría —tres días cualesquiera dan 3— y un corrimiento de un día en
// cualquiera de las dos puntas pasaría desapercibido.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

const (
	empVent    = "b1b1b1b1-c1c1-4d1d-9e1e-f1f1f1f1f1f1"
	bancoVent  = "b2b2b2b2-c2c2-4d2d-9e2e-f2f2f2f2f2f2"
	cuentaVent = "b3b3b3b3-c3c3-4d3d-9e3e-f3f3f3f3f3f3"
	impVent    = "b4b4b4b4-c4c4-4d4d-9e4e-f4f4f4f4f4f4"
	conIngVent = "b5b5b5b5-c5c5-4d5d-9e5e-f5f5f5f5f5f5"
	claIngVent = "b6b6b6b6-c6c6-4d6d-9e6e-f6f6f6f6f6f6"
)

// baseDeVentana siembra un ingreso por día en tres meses de LARGOS DISTINTOS: enero (31), febrero
// (28 en 2026) y abril (30). Esa mezcla es la que hace que el caso «del 27 al 31» signifique algo.
func baseDeVentana(t *testing.T) (*Service, *pgRepository) {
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
	esquema := fmt.Sprintf("prueba_vent_%d", time.Now().UnixNano())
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
	for _, tabla := range tablasProyeccion {
		if _, err := admin.Exec(ctx,
			fmt.Sprintf(`CREATE TABLE %s.%s (LIKE public.%s INCLUDING ALL)`, esquema, tabla, tabla)); err != nil {
			t.Fatalf("copiar %s: %v", tabla, err)
		}
	}
	// El search_path se fija EN EL POOL: un `ALTER ROLE` envenena a todo paquete que corra en
	// paralelo contra la misma base.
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

	repo := &pgRepository{pool: pool}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("sembrar: %v\n%s", err, sql)
		}
	}
	exec(`INSERT INTO empresa (id, nombre) VALUES ($1::uuid,'Valle de Paz')`, empVent)
	exec(`INSERT INTO banco (id, empresa_id, nombre) VALUES ($1::uuid,$2::uuid,'BCR')`, bancoVent, empVent)
	exec(`INSERT INTO cuenta_bancaria (id, empresa_id, banco_id, moneda, alias)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'CRC','BCR Religiosa')`, cuentaVent, empVent, bancoVent)
	exec(`INSERT INTO importacion (id, empresa_id, cuenta_bancaria_id, source_file_hash,
	        nombre_archivo, estado)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'hash-vent','bcr.xlsx','CONFIRMADA')`,
		impVent, empVent, cuentaVent)
	exec(`INSERT INTO concepto (id, empresa_id, nombre, naturaleza, naturaleza_declarada)
	      VALUES ($1::uuid,$2::uuid,'Ingresos','INGRESO',true)`, conIngVent, empVent)
	exec(`INSERT INTO clasificacion (id, empresa_id, concepto_id, nombre)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'Datafonos')`, claIngVent, empVent, conIngVent)

	// Un movimiento por día, de `día × 1.000`.
	diasPorMes := map[string][]int{
		"2026-01": {3, 15, 17, 20, 25, 31}, // 31 días
		"2026-02": {15, 20, 27, 28},        // 28 días: el 31 no existe
		"2026-04": {15, 20, 27, 30},        // 30 días: el 31 tampoco
	}
	for mes, dias := range diasPorMes {
		for _, d := range dias {
			sembrarDiaVent(t, repo, fmt.Sprintf("%s-%02d", mes, d), d*1000)
		}
	}
	return NewService(repo, nil, zap.NewNop(), false), repo
}

func sembrarDiaVent(t *testing.T, r *pgRepository, fecha string, monto int) {
	t.Helper()
	_, err := r.pool.Exec(context.Background(), `
		INSERT INTO movimiento_bancario
			(empresa_id, cuenta_bancaria_id, importacion_id, fecha, documento, descripcion,
			 debito, credito, monto_crc, incluido, natural_key, concepto_id, clasificacion_id)
		VALUES ($1::uuid,$2::uuid,$3::uuid,$4::date,$5,$5,0,$6::numeric,$6::numeric,true,
		        $4 || '|' || $5, $7::uuid, $8::uuid)`,
		empVent, cuentaVent, impVent, fecha, "mov-"+fecha, monto, conIngVent, claIngVent)
	if err != nil {
		t.Fatalf("sembrar %s: %v", fecha, err)
	}
}

// totalPorMes suma la serie de todas las partidas, por período.
func totalPorMes(t *testing.T, series []TendenciaPartida) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	for _, s := range series {
		for _, p := range s.Serie {
			var v int64
			if _, err := fmt.Sscanf(p.Monto, "%d", &v); err != nil {
				t.Fatalf("monto ilegible %q: %v", p.Monto, err)
			}
			out[p.Periodo] += v
		}
	}
	return out
}

// ── LO QUE PIDIÓ EL USUARIO ─────────────────────────────────────────────────────────────────

// «Cuántos ingresos entraron del 15 al 20 en los últimos meses»: la ventana se aplica DENTRO de
// cada mes y siguen saliendo todos los meses del rango.
func TestLaVentanaRecortaDentroDeCadaMes(t *testing.T) {
	_, repo := baseDeVentana(t)

	series, err := repo.SeriePorPartida(context.Background(), empVent, "2026-01", "2026-04",
		VentanaDeDias{Desde: 15, Hasta: 20})
	if err != nil {
		t.Fatalf("serie: %v", err)
	}
	got := totalPorMes(t, series)

	// enero: 15+17+20 = 52 · febrero: 15+20 = 35 · marzo: nada · abril: 15+20 = 35
	quiere := map[string]int64{"2026-01": 52000, "2026-02": 35000, "2026-03": 0, "2026-04": 35000}
	for mes, q := range quiere {
		if got[mes] != q {
			t.Errorf("%s = %d, quiere %d", mes, got[mes], q)
		}
	}
	// Y marzo SIGUE SALIENDO aunque no tenga nada: un mes que desaparece de la tabla no se
	// distingue de uno en cero, y «ese mes no entró nada» es justamente lo que hay que poder ver.
	if _, hay := got["2026-03"]; !hay {
		t.Error("marzo no salió en la tabla: un mes vacío tiene que verse como vacío, no faltar")
	}
}

// LAS DOS PUNTAS ENTRAN. Si alguna fuera exclusiva, enero daría 17.000 (solo el 17) o 32.000.
func TestLaVentanaIncluyeLosDosExtremos(t *testing.T) {
	_, repo := baseDeVentana(t)

	series, err := repo.SeriePorPartida(context.Background(), empVent, "2026-01", "2026-01",
		VentanaDeDias{Desde: 15, Hasta: 15})
	if err != nil {
		t.Fatalf("serie: %v", err)
	}
	if got := totalPorMes(t, series)["2026-01"]; got != 15000 {
		t.Errorf("la ventana del 15 al 15 dio %d, quiere 15000 (el día 15 y nada más)", got)
	}
}

// «DEL 27 AL 31» EN MESES QUE NO TIENEN 31. No hay que recortar la ventana contra el largo del
// mes: el predicado compara contra el día que el movimiento TIENE, y los días que no existen no
// tienen movimientos.
func TestElTreintaYUnoEnUnMesQueNoLoTiene(t *testing.T) {
	_, repo := baseDeVentana(t)

	series, err := repo.SeriePorPartida(context.Background(), empVent, "2026-01", "2026-04",
		VentanaDeDias{Desde: 27, Hasta: 31})
	if err != nil {
		t.Fatalf("serie: %v", err)
	}
	got := totalPorMes(t, series)

	// enero tiene 31 → 31. Febrero llega al 28 → 27+28 = 55. Abril llega al 30 → 27+30 = 57.
	quiere := map[string]int64{"2026-01": 31000, "2026-02": 55000, "2026-04": 57000}
	for mes, q := range quiere {
		if got[mes] != q {
			t.Errorf("%s = %d, quiere %d", mes, got[mes], q)
		}
	}
}

// UNA PARTIDA SIN NADA EN LA VENTANA NO SALE, en vez de salir con todos los meses en cero.
//
// El recorte va en LAS DOS CTE de la consulta —la que decide qué partidas existen y la que suma— y
// no solo en la segunda. Con el filtro en una sola, «del 27 al 31» listaría los canales que nunca
// cobran a fin de mes como filas de ceros, y la tabla pasaría a hablar de lo que NO pasó.
//
// Es la misma lectura que ya tenía la consulta sin ventana: las partidas son las que tuvieron
// movimiento en lo que se está mirando. Los MESES sí se generan todos (ver el caso de marzo
// arriba), porque un mes vacío dentro del rango elegido es justamente lo que hay que ver.
func TestUnaPartidaSinNadaEnLaVentanaNoSale(t *testing.T) {
	_, repo := baseDeVentana(t)
	ctx := context.Background()

	// Un segundo canal de cobro que solo mueve plata a principio de mes.
	const claSoloDia5 = "b7b7b7b7-c7c7-4d7d-9e7e-f7f7f7f7f7f7"
	if _, err := repo.pool.Exec(ctx, `INSERT INTO clasificacion (id, empresa_id, concepto_id, nombre)
	      VALUES ($1::uuid,$2::uuid,$3::uuid,'Cargo BAC')`, claSoloDia5, empVent, conIngVent); err != nil {
		t.Fatalf("sembrar partida: %v", err)
	}
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO movimiento_bancario
			(empresa_id, cuenta_bancaria_id, importacion_id, fecha, documento, descripcion,
			 debito, credito, monto_crc, incluido, natural_key, concepto_id, clasificacion_id)
		VALUES ($1::uuid,$2::uuid,$3::uuid,'2026-01-05','bac-5','bac-5',0,99000,99000,true,
		        'bac|5', $4::uuid, $5::uuid)`,
		empVent, cuentaVent, impVent, conIngVent, claSoloDia5); err != nil {
		t.Fatalf("sembrar movimiento: %v", err)
	}

	// Sin ventana aparece, que es lo que prueba que de verdad está sembrada.
	todas, err := repo.SeriePorPartida(ctx, empVent, "2026-01", "2026-04", VentanaDeDias{})
	if err != nil {
		t.Fatalf("serie sin ventana: %v", err)
	}
	if !tieneLaPartida(todas, "Cargo BAC") {
		t.Fatal("sin ventana la partida tampoco sale: la prueba no está midiendo lo que cree")
	}

	// Con la ventana del 15 al 20 no tiene nada, así que no sale.
	conVentana, err := repo.SeriePorPartida(ctx, empVent, "2026-01", "2026-04",
		VentanaDeDias{Desde: 15, Hasta: 20})
	if err != nil {
		t.Fatalf("serie con ventana: %v", err)
	}
	if tieneLaPartida(conVentana, "Cargo BAC") {
		t.Error("«Cargo BAC» salió en la ventana del 15 al 20, donde no tuvo un solo movimiento")
	}
	// Y la que sí tiene movimiento en la ventana sigue estando.
	if !tieneLaPartida(conVentana, "Datafonos") {
		t.Error("«Datafonos» desapareció: el recorte se llevó de más")
	}
}

func tieneLaPartida(series []TendenciaPartida, nombre string) bool {
	for _, s := range series {
		if s.Clasificacion == nombre {
			return true
		}
	}
	return false
}

// SIN VENTANA NO SE RECORTA NADA: es el caso de Finanzas y de la pantalla sin el filtro puesto.
func TestSinVentanaEntranTodosLosDias(t *testing.T) {
	_, repo := baseDeVentana(t)

	series, err := repo.SeriePorPartida(context.Background(), empVent, "2026-01", "2026-04", VentanaDeDias{})
	if err != nil {
		t.Fatalf("serie: %v", err)
	}
	got := totalPorMes(t, series)

	// enero 3+15+17+20+25+31 = 111 · febrero 15+20+27+28 = 90 · abril 15+20+27+30 = 92
	quiere := map[string]int64{"2026-01": 111000, "2026-02": 90000, "2026-04": 92000}
	for mes, q := range quiere {
		if got[mes] != q {
			t.Errorf("%s = %d, quiere %d", mes, got[mes], q)
		}
	}
}
