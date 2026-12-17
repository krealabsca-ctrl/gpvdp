package cxp

// Un corte en BORRADOR no está en el banco (16-dic-2026).
//
// ── LO QUE SE VIO ────────────────────────────────────────────────────────────────────────────
//
// La pestaña «En banco» de la Bandeja mostraba el corte #44 —2 facturas, ₡84.500,00— con el
// rótulo EN BANCO en cada fila, el aviso «subió la macro al banco» arriba y los botones «Pagada»
// y «Rebotó» al lado. El corte estaba ABIERTO: nadie lo había mandado a aprobar, la gerencia no
// lo había visto, y la macro ni se podía bajar (la mig 0123 lo impide). Nada de eso había pasado
// y la pantalla decía que sí.
//
// La causa era una condición de una línea: la fase miraba si la factura TENÍA corte, y armar un
// corte no lo manda a ninguna parte. Medido el mismo día en Valle de Paz: 3 de las 6 facturas de
// esa pestaña (₡102.500,00) estaban en cortes ABIERTOS.
//
// ── LO QUE ESTAS PRUEBAS PROTEGEN ───────────────────────────────────────────────────────────
//
//  1. Que la fase la decida el ESTADO DEL CORTE y no el `lote_id`, en las DOS consultas: la que
//     cuenta el encabezado y la que trae las filas. Si una cambia sin la otra, el número de la
//     pestaña y lo que se abre al hacerle clic vuelven a discrepar.
//  2. Que un corte aprobado se pueda CERRAR. Sin esto el arreglo de arriba deja las facturas
//     en «En banco» para siempre, porque cerrar solo funcionaba desde ABIERTO.
//  3. Que el archivo del banco no salga por las otras dos puertas —por fecha y por lista de
//     ids— cuando la factura está en un corte sin aprobar.
//
// Contra Postgres de verdad porque lo que hay que proteger es SQL: un doble del repositorio
// repetiría mi idea de la consulta en vez de la consulta.

import (
	"context"
	"testing"
)

// faseDe devuelve la fase que el ENCABEZADO le asigna a una factura, y cuántas cuenta.
func faseDe(t *testing.T, r *pgRepository, fase string) (int, string) {
	t.Helper()
	filas, err := r.ResumenBandeja(context.Background(), empresaLote, nil)
	if err != nil {
		t.Fatalf("resumen de la bandeja: %v", err)
	}
	for _, f := range filas {
		if f.Fase == fase {
			return f.Cantidad, f.Monto
		}
	}
	return 0, "0"
}

// filasDe devuelve cuántas filas trae el LISTADO de esa pestaña (la otra consulta).
func filasDe(t *testing.T, r *pgRepository, fase string) int {
	t.Helper()
	lista, err := r.ListarDocumentos(context.Background(), empresaLote, FiltrosDocumentos{
		Fase: fase, Page: 1, PageSize: 100,
	})
	if err != nil {
		t.Fatalf("listar la fase %q: %v", fase, err)
	}
	return len(lista.Items)
}

// TestElCorteEnBorradorNoCuentaComoEnBanco recorre el corte entero y mira dónde cae su factura
// en cada estado. El recorrido completo es el punto: el defecto no era «ABIERTO sale mal», era
// que el estado del corte no se miraba nunca.
func TestElCorteEnBorradorNoCuentaComoEnBanco(t *testing.T) {
	repo := baseDeLotes(t)
	svc := servicioDeLotes(t, repo)
	ctx := context.Background()
	loteID, _ := corteConFactura(t, repo)

	// ABIERTO: el corte está sobre el escritorio de tesorería. La factura se trabaja en «Por
	// pagar», que es la pantalla donde el borrador se arma, se revisa y se manda a aprobar.
	if n, monto := faseDe(t, repo, "bco"); n != 0 {
		t.Fatalf("con el corte ABIERTO el encabezado contó %d factura(s) (%s) en «En banco»; "+
			"ese corte no se mandó a ninguna parte", n, monto)
	}
	if n, _ := faseDe(t, repo, "pag"); n != 1 {
		t.Fatalf("con el corte ABIERTO el encabezado contó %d en «Por pagar»; tenía que ser 1", n)
	}
	// Las dos consultas tienen que decir lo mismo: el encabezado cuenta con una, las filas salen
	// de la otra, y hasta hoy coincidían por casualidad (las condiciones eran equivalentes).
	if n := filasDe(t, repo, "bco"); n != 0 {
		t.Errorf("el listado de «En banco» trajo %d fila(s) de un corte ABIERTO", n)
	}
	if n := filasDe(t, repo, "pag"); n != 1 {
		t.Errorf("el listado de «Por pagar» trajo %d fila(s); tenía que traer la del borrador", n)
	}

	// EN_APROBACION: tampoco. La gerencia lo está mirando; el banco sigue sin saber nada.
	if _, _, err := svc.MandarLoteAAprobar(ctx, empresaLote, loteID, usuarioLote); err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if n, _ := faseDe(t, repo, "bco"); n != 0 {
		t.Errorf("con el corte EN APROBACIÓN el encabezado contó %d en «En banco»", n)
	}
	if n := filasDe(t, repo, "pag"); n != 1 {
		t.Errorf("con el corte EN APROBACIÓN el listado de «Por pagar» trajo %d fila(s)", n)
	}

	// APROBADO: acá sí. Es el estado en que la macro puede salir, y por eso es el mismo corte que
	// guarda `MacroLote` — si los dos dejaran de coincidir, la pestaña y la puerta del archivo
	// dirían cosas distintas del mismo corte.
	if _, err := svc.AprobarLote(ctx, empresaLote, loteID, usuarioLote); err != nil {
		t.Fatalf("aprobar: %v", err)
	}
	if n, _ := faseDe(t, repo, "bco"); n != 1 {
		t.Errorf("con el corte APROBADO el encabezado contó %d en «En banco»; tenía que ser 1", n)
	}
	if n := filasDe(t, repo, "bco"); n != 1 {
		t.Errorf("con el corte APROBADO el listado de «En banco» trajo %d fila(s); tenía que ser 1", n)
	}
	if n, _ := faseDe(t, repo, "pag"); n != 0 {
		t.Errorf("con el corte APROBADO quedaron %d en «Por pagar»; ya salió de ahí", n)
	}
}

// TestUnCorteAprobadoSePuedeCerrar es la consecuencia del arreglo de arriba: si «En banco» exige
// el corte aprobado, el cierre tiene que funcionar desde ahí o la factura no sale nunca más.
//
// Antes de hoy esto devolvía «lote no encontrado» sobre un lote que existía: el UPDATE pedía
// ABIERTO, 0 filas, y el servicio traduce 0 filas a «no encontrado».
func TestUnCorteAprobadoSePuedeCerrar(t *testing.T) {
	repo := baseDeLotes(t)
	svc := servicioDeLotes(t, repo)
	ctx := context.Background()
	loteID, _ := corteConFactura(t, repo)

	if _, _, err := svc.MandarLoteAAprobar(ctx, empresaLote, loteID, usuarioLote); err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if _, err := svc.AprobarLote(ctx, empresaLote, loteID, usuarioLote); err != nil {
		t.Fatalf("aprobar: %v", err)
	}
	lote, _, err := svc.CerrarLote(ctx, empresaLote, loteID, usuarioLote, "2026-12-16")
	if err != nil {
		t.Fatalf("cerrar un corte APROBADO dio %v; es el camino normal desde la mig 0123", err)
	}
	if lote.Estado != LoteCerrado {
		t.Errorf("el corte quedó en %q; tenía que quedar CERRADO", lote.Estado)
	}
	// Y cerrado sigue contando como «En banco»: la macro se vuelve a bajar después de pagar.
	if n, _ := faseDe(t, repo, "bco"); n != 1 {
		t.Errorf("con el corte CERRADO el encabezado contó %d en «En banco»; tenía que ser 1", n)
	}
}

// TestElArchivoDelBancoNoIncluyeUnCorteSinAprobar cierra las otras dos puertas por las que sale
// el mismo archivo. Ninguna pantalla las llama hoy, y eso no las cierra: la llave de la mig 0123
// estaba puesta en una sola de las tres.
func TestElArchivoDelBancoNoIncluyeUnCorteSinAprobar(t *testing.T) {
	repo := baseDeLotes(t)
	svc := servicioDeLotes(t, repo)
	ctx := context.Background()
	loteID, docID := corteConFactura(t, repo)

	porFecha, err := repo.DocumentosParaPago(ctx, empresaLote, "")
	if err != nil {
		t.Fatalf("archivo por fecha: %v", err)
	}
	if len(porFecha) != 0 {
		t.Errorf("el archivo por fecha trajo %d línea(s) de un corte ABIERTO", len(porFecha))
	}
	porID, err := repo.DocumentosParaPagoPorIDs(ctx, empresaLote, []string{docID})
	if err != nil {
		t.Fatalf("archivo por ids: %v", err)
	}
	if len(porID) != 0 {
		t.Errorf("el archivo por ids trajo %d línea(s) de un corte ABIERTO", len(porID))
	}

	// Aprobado, las tres puertas dan lo mismo: una línea.
	if _, _, err := svc.MandarLoteAAprobar(ctx, empresaLote, loteID, usuarioLote); err != nil {
		t.Fatalf("mandar a aprobar: %v", err)
	}
	if _, err := svc.AprobarLote(ctx, empresaLote, loteID, usuarioLote); err != nil {
		t.Fatalf("aprobar: %v", err)
	}
	porFecha, err = repo.DocumentosParaPago(ctx, empresaLote, "")
	if err != nil {
		t.Fatalf("archivo por fecha (aprobado): %v", err)
	}
	if len(porFecha) != 1 {
		t.Errorf("aprobado, el archivo por fecha trajo %d línea(s); tenía que traer 1", len(porFecha))
	}
	porID, err = repo.DocumentosParaPagoPorIDs(ctx, empresaLote, []string{docID})
	if err != nil {
		t.Fatalf("archivo por ids (aprobado): %v", err)
	}
	if len(porID) != 1 {
		t.Errorf("aprobado, el archivo por ids trajo %d línea(s); tenía que traer 1", len(porID))
	}
}

// TestLaFacturaSinCorteSigueEntrandoAlArchivo es el guardarraíl del guardarraíl: la condición
// nueva descarta lo que está en un corte sin aprobar, NO lo que no tiene corte. Si se pasara de
// estrecha, el archivo suelto —para el que existen esas dos puertas— saldría vacío.
func TestLaFacturaSinCorteSigueEntrandoAlArchivo(t *testing.T) {
	repo := baseDeLotes(t)
	ctx := context.Background()
	var docID string
	if err := repo.pool.QueryRow(ctx, `
		INSERT INTO documento_cxp
			(empresa_id, proveedor_id, clave, consecutivo, fecha_emision, estado, moneda,
			 total, total_crc, retencion)
		VALUES ($1::uuid, $2::uuid, 'c-' || gen_random_uuid(), '900', '2026-12-01', 'PROGRAMADO',
		        'CRC', 50000, 50000, 0)
		RETURNING id::text`, empresaLote, provLote).Scan(&docID); err != nil {
		t.Fatalf("sembrar factura suelta: %v", err)
	}

	filas, err := repo.DocumentosParaPago(ctx, empresaLote, "")
	if err != nil {
		t.Fatalf("archivo por fecha: %v", err)
	}
	if len(filas) != 1 {
		t.Fatalf("una factura PROGRAMADA sin corte dio %d línea(s) en el archivo; tenía que dar 1", len(filas))
	}
	// Y vive en «Por pagar», como siempre.
	if n, _ := faseDe(t, repo, "pag"); n != 1 {
		t.Errorf("la factura sin corte contó %d en «Por pagar»; tenía que ser 1", n)
	}
}
