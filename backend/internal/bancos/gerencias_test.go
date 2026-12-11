package bancos

// Pruebas de las gerencias y de los umbrales del presupuesto (migración 0130).

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
)

func svcDePrueba(repo *fakeRepo) *Service {
	return NewService(repo, nil, zap.NewNop(), false)
}

// LOS UMBRALES AL REVÉS NO ENTRAN. Avisar DESPUÉS de dar el área por perdida no sirve de nada, así
// que el aviso tiene que llegar antes que el crítico. La base también lo sostiene (CHECK), pero acá
// se rechaza para poder devolver una frase que diga qué está mal en vez del nombre del CHECK.
func TestLosUmbralesAlRevesNoEntran(t *testing.T) {
	repo := &fakeRepo{}
	_, err := svcDePrueba(repo).GuardarPoliticaDePresupuesto(context.Background(), "e1", "100", "80", "", "u1")
	if !errors.Is(err, ErrUmbralesInvalidos) {
		t.Fatalf("se esperaba ErrUmbralesInvalidos y vino: %v", err)
	}
	if repo.guardoAviso != "" {
		t.Fatalf("no tenía que llegar al repositorio, y guardó aviso=%q", repo.guardoAviso)
	}
}

// Los valores fuera de rango y los que no son número tampoco. Un «noventa» escrito a mano llegaría
// como 0 a la base si no se valida, y 0 es un umbral que avisa siempre.
func TestUmbralesQueNoSeAceptan(t *testing.T) {
	casos := []struct {
		nombre         string
		aviso, critico string
	}{
		{"aviso en cero", "0", "100"},
		{"crítico en cero", "80", "0"},
		{"aviso negativo", "-10", "100"},
		{"más de mil", "80", "1001"},
		{"aviso no numérico", "noventa", "100"},
		{"crítico no numérico", "80", "cien"},
		{"aviso vacío", "", "100"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			repo := &fakeRepo{}
			_, err := svcDePrueba(repo).GuardarPoliticaDePresupuesto(context.Background(), "e1", c.aviso, c.critico, "", "u1")
			if !errors.Is(err, ErrUmbralesInvalidos) {
				t.Fatalf("se esperaba ErrUmbralesInvalidos y vino: %v", err)
			}
			if repo.guardoAviso != "" || repo.guardoCritico != "" {
				t.Fatalf("no tenía que guardar nada: aviso=%q critico=%q", repo.guardoAviso, repo.guardoCritico)
			}
		})
	}
}

// Un par válido SÍ entra, y llega al repositorio normalizado.
func TestUnParValidoSeGuarda(t *testing.T) {
	repo := &fakeRepo{}
	p, err := svcDePrueba(repo).GuardarPoliticaDePresupuesto(context.Background(), "e1", " 85 ", " 110 ", " ojo ", "u1")
	if err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if repo.guardoAviso != "85" || repo.guardoCritico != "110" {
		t.Fatalf("llegó sin normalizar: aviso=%q critico=%q", repo.guardoAviso, repo.guardoCritico)
	}
	if repo.guardoNota != "ojo" {
		t.Fatalf("la nota llegó sin recortar: %q", repo.guardoNota)
	}
	if p.Aviso != "85" || p.Critico != "110" {
		t.Fatalf("se devolvió otra cosa: %+v", p)
	}
}

// Aviso IGUAL a crítico se acepta: es la empresa que solo quiere el rojo, sin aviso previo.
func TestAvisoIgualACriticoSeAcepta(t *testing.T) {
	repo := &fakeRepo{}
	if _, err := svcDePrueba(repo).GuardarPoliticaDePresupuesto(context.Background(), "e1", "100", "100", "", "u1"); err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if repo.guardoAviso != "100" {
		t.Fatalf("no se guardó: %q", repo.guardoAviso)
	}
}

// EL ESTADO SALE DE LA POLÍTICA DE LA EMPRESA, no de un 90 % escrito en el código. Con 85/110,
// un 100 % consumido NO es crítico —esa empresa lo declaró así— aunque se haya pasado del 100.
func TestElEstadoUsaLaPoliticaDeLaEmpresa(t *testing.T) {
	p := PoliticaPresupuesto{Aviso: "85", Critico: "110"}
	casos := []struct {
		consumido string
		esperado  string
	}{
		{"50", CtrlEnRango},
		{"84.99", CtrlEnRango},
		{"85", CtrlAlerta}, // justo en el umbral: avisa
		{"109.99", CtrlAlerta},
		{"110", CtrlExcedido}, // justo en el umbral: crítico
		{"737.4", CtrlExcedido},
		{"100", CtrlAlerta}, // con crítico en 110, pasarse del 100 todavía no es rojo
	}
	for _, c := range casos {
		got := estadoDeConsumo(decimal.RequireFromString(c.consumido), UmbralesDe(p))
		if got != c.esperado {
			t.Errorf("consumido %s%%: se esperaba %s y vino %s", c.consumido, c.esperado, got)
		}
	}
}

// Si la política viene ilegible, el estado NO explota ni manda todo a verde: cae a 80/100, que es
// lo de fábrica. Un estado en blanco en la pantalla del GG se lee como «está bien».
func TestPoliticaIlegibleCaeEnLoDeFabrica(t *testing.T) {
	p := PoliticaPresupuesto{Aviso: "", Critico: "no es un número"}
	if got := estadoDeConsumo(decimal.RequireFromString("95"), UmbralesDe(p)); got != CtrlAlerta {
		t.Fatalf("con la política rota, 95%% tenía que caer en EN_AVISO (80 de fábrica) y vino %s", got)
	}
	if got := estadoDeConsumo(decimal.RequireFromString("120"), UmbralesDe(p)); got != CtrlExcedido {
		t.Fatalf("con la política rota, 120%% tenía que ser CRITICO (100 de fábrica) y vino %s", got)
	}
}

// Una gerencia con departamentos NO se borra: hacerlo los dejaría sin gerencia en silencio y el
// gasto desaparecería de la lectura del GG sin que nadie lo pidiera.
func TestNoSeBorraUnaGerenciaConDepartamentos(t *testing.T) {
	repo := &fakeRepo{deptosDeGerencia: 3}
	err := svcDePrueba(repo).EliminarGerencia(context.Background(), "e1", "g1", "u1")
	var enUso *CatalogoEnUsoError
	if !errors.As(err, &enUso) {
		t.Fatalf("se esperaba CatalogoEnUsoError y vino: %v", err)
	}
	if repo.gerenciaEliminada {
		t.Fatal("no tenía que borrarse")
	}
	// El error dice CUÁNTOS cuelgan: un «no se puede» sin número obliga a ir a buscarlos a mano.
	if !strings.Contains(enUso.Detalle, "3 departamento") {
		t.Fatalf("el error no dice cuántos cuelgan: %q", enUso.Detalle)
	}
}

// Sin departamentos sí se borra.
func TestUnaGerenciaVaciaSeBorra(t *testing.T) {
	repo := &fakeRepo{deptosDeGerencia: 0}
	if err := svcDePrueba(repo).EliminarGerencia(context.Background(), "e1", "g1", "u1"); err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if !repo.gerenciaEliminada {
		t.Fatal("tenía que borrarse")
	}
}

// Desatribuir es pasar la gerencia VACÍA, no un error: un departamento sin gerencia es un estado
// legítimo que la pantalla muestra aparte.
func TestDesatribuirPasaLaGerenciaVacia(t *testing.T) {
	repo := &fakeRepo{}
	if err := svcDePrueba(repo).AtribuirDepartamento(context.Background(), "e1", "d1", "   ", "u1"); err != nil {
		t.Fatalf("no se esperaba error: %v", err)
	}
	if repo.atribuyoDepto != "d1" || repo.atribuyoGerencia != "" {
		t.Fatalf("llegó mal al repositorio: depto=%q gerencia=%q", repo.atribuyoDepto, repo.atribuyoGerencia)
	}
}

// Una gerencia sin nombre no se crea.
func TestLaGerenciaSinNombreNoSeCrea(t *testing.T) {
	repo := &fakeRepo{}
	if _, err := svcDePrueba(repo).CrearGerencia(context.Background(), "e1", "   ", "", "u1"); !errors.Is(err, ErrNombreRequerido) {
		t.Fatalf("se esperaba ErrNombreRequerido y vino: %v", err)
	}
	if len(repo.gerencias) != 0 {
		t.Fatal("no tenía que crearse")
	}
}
