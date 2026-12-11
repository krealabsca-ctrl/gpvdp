package cxp

// Las guardas del borrador antes de llegar a la base. Lo que se protege acá es que NO se escriba
// cuando el corte ya salió de tesorería, y que «no entró ninguna» no salga como éxito.

import (
	"context"
	"testing"

	"go.uber.org/zap"
)

// NO SE ESCRIBE NADA si el corte ya salió de tesorería. El WHERE de la base también lo exige, pero
// esto corta antes y permite decir QUÉ pasa, en vez de un «no se pudo» sin arreglo.
func TestTrabajarUnCorteQueYaSalioNoLlegaALaBase(t *testing.T) {
	for _, estado := range []string{LoteEnAprobacion, LoteAprobado, LoteCerrado, LoteDescartado} {
		repo := &fakeRepo{estadoLoteFake: estado, entranAlLote: 1}
		svc := NewService(repo, nil, zap.NewNop())
		ctx := context.Background()

		if _, _, err := svc.AgregarAlLote(ctx, "emp", "lote", []string{"f1"}, "u1"); err != ErrLoteNoEsBorrador {
			t.Errorf("agregar en %s => %v", estado, err)
		}
		if _, err := svc.QuitarDelLote(ctx, "emp", "lote", "f1", "u1"); err != ErrLoteNoEsBorrador {
			t.Errorf("quitar en %s => %v", estado, err)
		}
		if _, err := svc.CambiarFechaDeCorte(ctx, "emp", "lote", "2026-12-11", "u1"); err != ErrLoteNoEsBorrador {
			t.Errorf("cambiar fecha en %s => %v", estado, err)
		}
		if repo.agregadasAlLote != nil || repo.quitadaDelLote != "" || repo.fechaDeCorteNueva != "" {
			t.Errorf("estado %s: algo llegó al repositorio igual", estado)
		}
	}
}

// «NO ENTRÓ NINGUNA» NO ES ÉXITO. Pasa cuando todas las pedidas ya están en otro corte o no están
// programadas, y devolver el lote sin cambios haría ver un corte igual que antes sin decir por qué.
func TestAgregarSinQueEntreNingunaEsError(t *testing.T) {
	repo := &fakeRepo{
		estadoLoteFake: LoteAbierto,
		entranAlLote:   0,
		lotesFake:      []LotePago{{ID: "lote", Numero: 42, Estado: LoteAbierto, FechaCorte: "2026-12-11"}},
	}
	svc := NewService(repo, nil, zap.NewNop())
	if _, _, err := svc.AgregarAlLote(context.Background(), "emp", "lote", []string{"f1", "f2"}, "u1"); err != ErrSinFacturasQueAgregar {
		t.Errorf("=> %v; se esperaba ErrSinFacturasQueAgregar", err)
	}
}

// Y SIN FACTURAS NO SE LLAMA A NADIE: una lista vacía es un error del que llama, no una operación.
func TestAgregarSinFacturasNoConsultaNada(t *testing.T) {
	repo := &fakeRepo{estadoLoteFake: LoteAbierto}
	svc := NewService(repo, nil, zap.NewNop())
	if _, _, err := svc.AgregarAlLote(context.Background(), "emp", "lote", nil, "u1"); err != ErrSinFacturasQueAgregar {
		t.Errorf("=> %v", err)
	}
	if repo.agregadasAlLote != nil {
		t.Error("llamó al repositorio con una lista vacía")
	}
}

// LA FECHA SE VALIDA EN LA FORMA, y el error nombra la fecha del CORTE —no la del pago—: son dos
// momentos distintos y quien lo lee tiene que saber cuál corregir.
func TestLaFechaDelCorteSeValida(t *testing.T) {
	repo := &fakeRepo{estadoLoteFake: LoteAbierto}
	svc := NewService(repo, nil, zap.NewNop())
	for _, mala := range []string{"", "11/12/2026", "2026-13-01", "mañana"} {
		if _, err := svc.CambiarFechaDeCorte(context.Background(), "emp", "lote", mala, "u1"); err != ErrFechaDeCorteInvalida {
			t.Errorf("fecha %q => %v", mala, err)
		}
	}
	if repo.fechaDeCorteNueva != "" {
		t.Error("una fecha inválida llegó a la base")
	}
}
