package cxc

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

// cuantosCobrosMedir: cuántos cobros usa el banco de pruebas. Se sube con la variable de
// entorno para medir de verdad (COBROS_BANCO=20000 go test -run Banco -v).
func cuantosCobrosMedir() int {
	if v := os.Getenv("COBROS_BANCO"); v != "" {
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil && n > 0 {
			return n
		}
	}
	return 1500
}

// baseConContratos deja N contratos con un cargo abierto cada uno, listos para recibir cobros.
func baseConContratos(t *testing.T, cuantos int) (*pgRepository, string, []string) {
	t.Helper()
	repo, empresaID := baseDeCartera(t)
	ctx := context.Background()

	var canalID string
	if err := repo.pool.QueryRow(ctx,
		`INSERT INTO cxc_forma_pago (empresa_id, nombre) VALUES ($1::uuid, 'Pago en Oficina')
		 RETURNING id::text`, empresaID).Scan(&canalID); err != nil {
		t.Fatalf("canal: %v", err)
	}

	filas := make([]FilaContrato, 0, cuantos)
	for i := 0; i < cuantos; i++ {
		filas = append(filas, FilaContrato{
			Numero: fmt.Sprintf("BM%06d", i), Cliente: fmt.Sprintf("Cliente %d", i),
			Cuota: decimal.NewFromInt(5000), FechaInicial: "2026-01-10",
			FormaPago: "Pago en Oficina",
		})
	}
	if _, err := repo.GuardarContratos(ctx, empresaID, filas, Resolucion{
		Sedes: map[string]string{}, Modalidades: map[string]string{},
		FormasPago:   map[string]string{"Pago en Oficina": canalID},
		Asociaciones: map[string]string{}, Vendedores: map[string]string{},
	}); err != nil {
		t.Fatalf("contratos: %v", err)
	}

	rows, err := repo.pool.Query(ctx,
		`SELECT numero FROM contrato_cxc WHERE empresa_id = $1::uuid ORDER BY numero`, empresaID)
	if err != nil {
		t.Fatalf("leer contratos: %v", err)
	}
	defer rows.Close()
	numeros := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("scan: %v", err)
		}
		numeros = append(numeros, n)
	}

	// Un cargo abierto por contrato, para que la aplicación FIFO tenga trabajo real: medir sin
	// cargos mediría un camino que en producción casi no se toma.
	if _, err := repo.pool.Exec(ctx, `
		INSERT INTO cargo_cxc (empresa_id, contrato_id, periodo, vence_en, monto, estado)
		SELECT empresa_id, id, '2026-02', '2026-02-10'::date, 5000, 'ABIERTO'
		  FROM contrato_cxc WHERE empresa_id = $1::uuid`, empresaID); err != nil {
		t.Fatalf("cargos: %v", err)
	}
	return repo, empresaID, numeros
}

// TestBancoDeCargaDeCobros mide el camino de importación.
//
// POR QUÉ EXISTE: cargar los pagos de un año de Coopeprofa (53.880 filas) tardó 3 m 51 s, y
// Valle de Paz mueve mucho más volumen — se pidió que aguante hasta cien veces eso, o sea unos
// cinco millones de filas. Al ritmo de partida eso serían seis horas y media, así que el número
// no es un detalle: decide si la carga es posible o no.
//
// No falla por lentitud (la máquina que corre las pruebas no es la de producción): imprime el
// ritmo para poder comparar antes y después de cada cambio.
func TestBancoDeCargaDeCobros(t *testing.T) {
	cuantos := cuantosCobrosMedir()
	repo, empresaID, numeros := baseConContratos(t, cuantos)
	ctx := context.Background()

	entradas := make([]CobroInput, 0, cuantos)
	for i := 0; i < cuantos; i++ {
		entradas = append(entradas, CobroInput{
			Contrato: numeros[i%len(numeros)], Consecutivo: fmt.Sprintf("R%07d", i),
			FechaPago: "2026-02-15", Monto: decimal.NewFromInt(5000),
			FormaPago: "Pago en Oficina", Origen: "ARCHIVO",
			IdempotencyKey: fmt.Sprintf("banco-%d", i),
		})
	}

	arranque := time.Now()
	for _, in := range entradas {
		if _, err := repo.RegistrarCobro(ctx, empresaID, in, ""); err != nil {
			t.Fatalf("registrar: %v", err)
		}
	}
	tardo := time.Since(arranque)

	porFila := tardo.Seconds() / float64(cuantos)
	t.Logf("UNO POR UNO: %d cobros en %s → %.1f filas/s · %.2f ms por fila",
		cuantos, tardo.Round(time.Millisecond), float64(cuantos)/tardo.Seconds(), porFila*1000)
	t.Logf("   a ese ritmo, 5.400.000 filas tardarían %s",
		(time.Duration(porFila*5_400_000) * time.Second).Round(time.Minute))

	var n int
	if err := repo.pool.QueryRow(ctx,
		`SELECT count(*) FROM cobro_cxc WHERE empresa_id = $1::uuid`, empresaID).Scan(&n); err != nil {
		t.Fatalf("contar: %v", err)
	}
	if n != cuantos {
		t.Fatalf("se esperaban %d cobros y hay %d", cuantos, n)
	}
}

// TestBancoDeCargaEnLote mide el camino nuevo con el mismo trabajo que el banco de a uno, para
// que los dos números se puedan poner uno al lado del otro.
func TestBancoDeCargaEnLote(t *testing.T) {
	cuantos := cuantosCobrosMedir()
	repo, empresaID, numeros := baseConContratos(t, cuantos)
	ctx := context.Background()

	entradas := make([]CobroInput, 0, cuantos)
	for i := 0; i < cuantos; i++ {
		entradas = append(entradas, CobroInput{
			Contrato: numeros[i%len(numeros)], Consecutivo: fmt.Sprintf("R%07d", i),
			FechaPago: "2026-02-15", Monto: decimal.NewFromInt(5000),
			FormaPago: "Pago en Oficina", Origen: "ARCHIVO",
			IdempotencyKey: fmt.Sprintf("banco-%d", i),
		})
	}

	arranque := time.Now()
	res, err := repo.RegistrarCobrosEnLote(ctx, empresaID, entradas, "")
	if err != nil {
		t.Fatalf("lote: %v", err)
	}
	tardo := time.Since(arranque)

	porFila := tardo.Seconds() / float64(cuantos)
	t.Logf("EN LOTE: %d cobros en %s → %.1f filas/s · %.2f ms por fila",
		cuantos, tardo.Round(time.Millisecond), float64(cuantos)/tardo.Seconds(), porFila*1000)
	t.Logf("   a ese ritmo, 5.400.000 filas tardarían %s",
		(time.Duration(porFila*5_400_000) * time.Second).Round(time.Minute))

	if res.Registrados != cuantos {
		t.Errorf("se esperaban %d registrados y dio %d", cuantos, res.Registrados)
	}
	var n int
	if err := repo.pool.QueryRow(ctx,
		`SELECT count(*) FROM cobro_cxc WHERE empresa_id = $1::uuid`, empresaID).Scan(&n); err != nil {
		t.Fatalf("contar: %v", err)
	}
	if n != cuantos {
		t.Fatalf("se esperaban %d cobros en la base y hay %d", cuantos, n)
	}
}
