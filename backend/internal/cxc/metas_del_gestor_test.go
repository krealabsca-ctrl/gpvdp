package cxc

import "testing"

// CENTINELA DE LAS METAS DEL GESTOR.
//
// La pantalla «Medición del gestor» (Parámetros de cobro) ofrece una casilla por cada una de
// estas claves, con su explicación escrita a mano: qué mide, de qué se divide y si es piso o
// techo. Si alguien agrega un indicador acá y no allá, la Jefatura no puede ponerle meta y el
// indicador sale sin juzgar para siempre. Si lo agrega allá y no acá, pone una meta que no mide
// nada, que es peor.
//
// Esta prueba no comprueba que la pantalla esté bien: comprueba que nadie cambie esta lista sin
// enterarse de que hay una pantalla que actualizar.
func TestLasMetasDelGestorSonLasQueLaPantallaOfrece(t *testing.T) {
	const enLaPantalla = 7
	if len(ClavesDeMeta) != enLaPantalla {
		t.Fatalf("hay %d metas y la pantalla ofrece %d: actualice "+
			"frontend/src/features/cxc/components/MedicionDelGestor.tsx "+
			"(y su prueba) antes de cambiar este número",
			len(ClavesDeMeta), enLaPantalla)
	}
	// Los destinos son las claves del mapa `metas` que lee la pantalla de Gestores: si dos
	// indicadores apuntaran al mismo, uno pisaría al otro sin aviso.
	vistos := map[string]string{}
	for clave, destino := range ClavesDeMeta {
		if otra, repetido := vistos[destino]; repetido {
			t.Errorf("%q y %q escriben en el mismo destino %q", clave, otra, destino)
		}
		vistos[destino] = clave
	}
}

// Vacío NO es cero: borrar una meta tiene que leerse como «no se evalúa» y no como «exija 0 %».
func TestUnaMetaVaciaNoEsUnaMetaDeCero(t *testing.T) {
	if _, hay := metaDe(""); hay {
		t.Error("una meta vacía se tomó como meta puesta")
	}
	if _, hay := metaDe("   "); hay {
		t.Error("una meta con espacios se tomó como meta puesta")
	}
	n, hay := metaDe("0")
	if !hay || n != 0 {
		t.Errorf("una meta de 0 %% es una meta: dio (%d, %v)", n, hay)
	}
}
