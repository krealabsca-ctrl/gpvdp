package cxp

// Las guardas del descarte (mig 0129), sin base de datos.
//
// Lo que se protege acá es QUÉ LE LLEGA AL REPOSITORIO: que no se escriba nada cuando el motivo no
// alcanza o el corte ya salió de tesorería. La transacción en sí se prueba contra Postgres, en
// `descartar_lote_pg_test.go`.

import (
	"context"
	"strings"
	"testing"

	"go.uber.org/zap"
)

func servicioConLote(estado string) (*Service, *fakeRepo) {
	repo := &fakeRepo{estadoLoteFake: estado}
	return NewService(repo, nil, zap.NewNop()), repo
}

// SIN MOTIVO NO SE TOCA NADA. El número del corte queda en la secuencia, así que el hueco se
// explica ahora o no se explica nunca.
func TestDescartarSinMotivoNoLlegaALaBase(t *testing.T) {
	for _, motivo := range []string{"", "   ", "no va", "ya no"} {
		svc, repo := servicioConLote(LoteAbierto)
		_, err := svc.DescartarLote(context.Background(), "emp", "lote", "u1", motivo)
		if err != ErrMotivoDescarteRequerido {
			t.Errorf("motivo %q => %v; se esperaba ErrMotivoDescarteRequerido", motivo, err)
		}
		if repo.descartoLote != "" {
			t.Errorf("motivo %q llegó al repositorio: %q", motivo, repo.descartoLote)
		}
	}
}

// SOLO DESDE ABIERTO, y el mensaje dice qué hacer: si ya se mandó a la gerencia, la gerencia lo
// devuelve. Decir «no se pudo» mandaría a tesorería a buscar el botón que no existe.
func TestDescartarExigeQueElCorteSigaEnTesoreria(t *testing.T) {
	for _, estado := range []string{LoteEnAprobacion, LoteAprobado, LoteCerrado} {
		svc, repo := servicioConLote(estado)
		_, err := svc.DescartarLote(context.Background(), "emp", "lote", "u1",
			"el corte se armó con la fecha equivocada")
		if err != ErrLoteNoSeDescartaAprobado {
			t.Errorf("estado %s => %v; se esperaba ErrLoteNoSeDescartaAprobado", estado, err)
		}
		if repo.descartoLote != "" {
			t.Errorf("estado %s: se escribió igual", estado)
		}
	}
	if !strings.Contains(ErrLoteNoSeDescartaAprobado.Error(), "devolverlo") {
		t.Errorf("el error no dice cuál es la salida: %v", ErrLoteNoSeDescartaAprobado)
	}
}

// EL MOTIVO LLEGA LIMPIO: lo que se guarda es lo que alguien va a leer en seis meses.
func TestElMotivoDelDescarteLlegaSinEspaciosDeMas(t *testing.T) {
	repo := &fakeRepo{
		estadoLoteFake: LoteAbierto,
		// El servicio devuelve el lote ya movido, y lo busca en el listado: sin esta fila, el
		// camino feliz termina en «no se encontró el lote».
		lotesFake: []LotePago{{ID: "lote", Numero: 248, Estado: LoteDescartado}},
	}
	svc := NewService(repo, nil, zap.NewNop())
	if _, err := svc.DescartarLote(context.Background(), "emp", "lote", "u1",
		"   se armó con el banco de origen equivocado   "); err != nil {
		t.Fatalf("descartar: %v", err)
	}
	if repo.descartoLote != "se armó con el banco de origen equivocado" {
		t.Errorf("motivo guardado = %q", repo.descartoLote)
	}
}

// LA CARRERA: entre que el servicio mira el estado y el UPDATE escribe, alguien mandó el corte a
// aprobar. El UPDATE no mueve nada y eso NO puede salir como «listo».
func TestSiAlguienMueveElCorteEnElCaminoNoSeDaPorDescartado(t *testing.T) {
	repo := &fakeRepo{estadoLoteFake: LoteAbierto, descarteNoMueveNada: true}
	svc := NewService(repo, nil, zap.NewNop())
	_, err := svc.DescartarLote(context.Background(), "emp", "lote", "u1",
		"se descarta porque la fecha de corte estaba mal")
	if err != ErrLoteNoSeDescartaAprobado {
		t.Errorf("=> %v; un UPDATE que no movió nada tiene que salir como conflicto", err)
	}
}
