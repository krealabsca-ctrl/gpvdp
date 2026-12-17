package cxp

import (
	"go.uber.org/zap"

	"context"
	"errors"
	"strings"
	"testing"
)

// Los guardarraíles de la anulación. Son el único punto del módulo donde un clic borra una deuda
// con un proveedor, así que lo que se prueba es que NO anule cuando no debe.

// anularEnGrupoDe arma un servicio cuyo grupo tiene los ids dados y pide anular `cual`.
func anularEnGrupoDe(t *testing.T, ids []string, cual string) (Documento, error) {
	t.Helper()
	repo := &fakeRepo{idsDelGrupo: ids}
	svc := NewService(repo, nil, zap.NewNop())
	return svc.AnularRepetida(context.Background(), "emp", GrupoRef{
		ProveedorID: "prov", Total: "1000.00", Moneda: "CRC", FechaEmision: "2026-07-14",
	}, cual, "", "usr")
}

func TestNoSeAnulaUnaFacturaQueNoEsDelGrupo(t *testing.T) {
	// El id viene de la pantalla; si llega uno de otro proveedor y el servicio lo anula, se le
	// borra la deuda a quien sí entregó. Por eso se comprueba contra la base, no contra el envío.
	_, err := anularEnGrupoDe(t, []string{"a", "b"}, "ajena")
	if !errors.Is(err, ErrDocumentoNoEsDelGrupo) {
		t.Fatalf("anuló una factura que no era del grupo: err = %v", err)
	}
}

func TestNoSeAnulaLaUltimaDelGrupo(t *testing.T) {
	// Un grupo repetido significa que SOBRA una, no que sobren todas: el proveedor entregó algo.
	// Con una sola viva, anularla deja la entrega sin pagar y nadie se entera.
	_, err := anularEnGrupoDe(t, []string{"a"}, "a")
	if !errors.Is(err, ErrUltimaDelGrupo) {
		t.Fatalf("anuló la última factura viva del grupo: err = %v", err)
	}
}

func TestElGrupoQueYaSeResolvioNoEsUnErrorDelUsuario(t *testing.T) {
	// Alguien resolvió el grupo mientras la pantalla lo mostraba. No es culpa de quien hizo clic:
	// tiene que decirlo con un mensaje que se entienda, no reventar.
	_, err := anularEnGrupoDe(t, nil, "a")
	if !errors.Is(err, ErrGrupoRepetidoNoExiste) {
		t.Fatalf("esperaba ErrGrupoRepetidoNoExiste, obtuve %v", err)
	}
}

func TestElMotivoDeLaAnulacionDiceCuantasEranYDeCuanto(t *testing.T) {
	// El motivo se guarda en el documento porque dentro de un mes nadie va a recordar por qué
	// esta factura está anulada, y el expediente es lo que se mira. Sin el monto y la cantidad,
	// «repetida» no se puede verificar contra nada.
	repo := &fakeRepo{idsDelGrupo: []string{"a", "b", "c"}}
	svc := NewService(repo, nil, zap.NewNop())
	_, _ = svc.AnularRepetida(context.Background(), "emp", GrupoRef{
		ProveedorID: "prov", Total: "30815004.74", Moneda: "CRC", FechaEmision: "2026-07-14",
	}, "a", "se queda la 001176", "usr")
	// La anulación en sí falla con el fake (no hay documento), pero el motivo se arma antes.
	// Lo que se comprueba es la frase, que es lo que lee la persona.
	motivo := motivoDeRepetida("se queda la 001176", 3, "CRC", "30815004.74", "2026-07-14")
	for _, quiero := range []string{"se queda la 001176", "3 facturas", "30815004.74", "2026-07-14"} {
		if !strings.Contains(motivo, quiero) {
			t.Errorf("el motivo no dice %q: %s", quiero, motivo)
		}
	}
}

func TestSinNotaElMotivoIgualExplicaQuePaso(t *testing.T) {
	// Nadie escribe la nota cuando va de prisa. El motivo por defecto tiene que bastar para que
	// quien lo lea después entienda, sin preguntarle a quien hizo clic.
	motivo := motivoDeRepetida("", 2, "CRC", "82482.79", "2026-01-31")
	if !strings.Contains(motivo, "mismo monto el mismo día") {
		t.Errorf("el motivo por defecto no explica nada: %s", motivo)
	}
}

func TestNoSeMarcaRevisadoUnGrupoQueYaNoEstaRepetido(t *testing.T) {
	// Esconder un grupo que ya no existe deja una fila que taparía un repetido FUTURO del mismo
	// proveedor, monto y fecha sin que nadie lo haya mirado.
	repo := &fakeRepo{idsDelGrupo: []string{"a"}}
	svc := NewService(repo, nil, zap.NewNop())
	err := svc.MarcarRepetidoRevisado(context.Background(), "emp", GrupoRef{
		ProveedorID: "prov", Total: "1000.00", Moneda: "CRC", FechaEmision: "2026-07-14",
	}, "está bien", "usr")
	if !errors.Is(err, ErrGrupoRepetidoNoExiste) {
		t.Fatalf("esperaba ErrGrupoRepetidoNoExiste, obtuve %v", err)
	}
	if repo.revisadoLlamado {
		t.Error("escribió el descarte de un grupo que ya no está repetido")
	}
}

func TestElDescarteGuardaCuantasEranParaQueVuelvaSiCrece(t *testing.T) {
	// Es lo que hace que el descarte no sea para siempre: si llega una factura MÁS, el grupo
	// vuelve a la lista, porque esa de más es justo la que nadie revisó.
	repo := &fakeRepo{idsDelGrupo: []string{"a", "b"}}
	svc := NewService(repo, nil, zap.NewNop())
	if err := svc.MarcarRepetidoRevisado(context.Background(), "emp", GrupoRef{
		ProveedorID: "prov", Total: "118650.00", Moneda: "CRC", FechaEmision: "2026-01-02",
	}, "ROCA ETERNA factura un servicio por factura", "usr"); err != nil {
		t.Fatalf("no pudo marcar revisado: %v", err)
	}
	if repo.revisadoDocumentos != 2 {
		t.Errorf("guardó %d documentos, quería 2: sin esto el grupo nunca vuelve al crecer",
			repo.revisadoDocumentos)
	}
	if repo.revisadoNota == "" {
		t.Error("perdió la nota de quien revisó")
	}
}
