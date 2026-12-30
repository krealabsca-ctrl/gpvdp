import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

/**
 * LA PARRILLA DE GESTORES: qué se dibuja y qué NO.
 *
 * Reportado el 23-dic-2026: «esto no se ve ni limpio ni ordenado; es mejor una matriz así pero
 * limpia y ordenada que un montón de cosas sin comprensión». Eran TRECE columnas —1.717 px
 * metidos en 639 visibles— y CINCO de ellas repetían «sin medir» en cada fila porque el período
 * no tenía cobros ni gestiones cargadas.
 *
 * La regla que fija esta prueba: una columna donde nadie tiene nada que mostrar no se dibuja en
 * gris; no se dibuja. Lo que falta se dice una vez, en una frase, al pie.
 */

vi.mock("@/features/cxc/hooks", () => ({
  useGestores: vi.fn(),
  useGuardarGestor: vi.fn(() => ({ mutate: vi.fn(), isPending: false })),
}));
const puedeMock = vi.fn(() => true);
vi.mock("@/features/auth/permisos", () => ({ useTienePermiso: () => puedeMock }));

import { useGestores } from "@/features/cxc/hooks";
import { ToastProvider } from "@/components/ui";
import { GestoresPage } from "./GestoresPage";
import type { GestorCxc } from "@/api/cxc";

const BASE: GestorCxc = {
  id: "g1", nombre: "Tatiana Yescas", activo: true,
  usuario_id: "", usuario_nombre: "",
  contratos: 6234, saldo: "15974500.00", vencido: "11043700.00", pct_vencido: "69.1",
  mora_mas_vieja: 89,
  recuperado: "0.00", pct_recuperado: "0",
  gestiones: 0, contactos: 0, pct_contactos: "0",
  contactos_con_promesa: 0, pct_promesas_obtenidas: "0",
  exigibles: 1128, sin_gestionar: 1128, pct_sin_gestionar: "100.0",
  datos_marcados: 0, datos_cambiados: 0, pct_datos_corregidos: "0",
  cobros: 0, gestionados: 0, pct_cobertura: "0",
  promesas: 0, promesas_juzgables: 0, promesas_cumplidas: 0, pct_promesas: "0",
};

function montar(opciones: { hayCobros?: boolean; hayGestiones?: boolean; items?: GestorCxc[] } = {}) {
  const data = {
    items: opciones.items ?? [BASE],
    candidatos: [{ id: "u1", nombre: "Ana Soto" }],
    sin_asignar: 1,
    mi_gestor_id: "",
    hay_cobros: opciones.hayCobros ?? false,
    hay_gestiones: opciones.hayGestiones ?? false,
  };
  vi.mocked(useGestores).mockImplementation((() => ({
    data, isPending: false, isError: false, error: null, refetch: vi.fn(),
  })) as unknown as typeof useGestores);
  return render(
    <MemoryRouter>
      <ToastProvider>
        <GestoresPage />
      </ToastProvider>
    </MemoryRouter>,
  );
}

function cabeceras(): string[][] {
  return screen.getAllByRole("table").map((t) =>
    [...t.querySelectorAll("thead th")].map((h) => h.textContent?.trim() ?? ""),
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  puedeMock.mockReturnValue(true);
});

describe("La parrilla de gestores", () => {
  it("sin cobros ni gestiones dibuja UNA tabla, la de la cartera", () => {
    montar();
    const tablas = cabeceras();
    expect(tablas).toHaveLength(1);
    expect(tablas[0]).toEqual([
      "Gestor", "Contratos", "Cartera", "Vencido", "Mora más vieja", "Sin gestionar",
      "Tamaño y estado",
    ]);
  });

  it("no deja ni un «sin medir» en la pantalla", () => {
    montar();
    // Era lo que llenaba cinco columnas enteras, fila por fila.
    expect(screen.queryByText(/sin medir/i)).not.toBeInTheDocument();
  });

  it("dice una sola vez qué falta, en vez de repetirlo en cada celda", () => {
    montar();
    expect(screen.getByText(/no hay cobros registrados/i)).toBeInTheDocument();
    expect(screen.getByText(/el dato no ha entrado/i)).toBeInTheDocument();
  });

  it("con cobros aparece la segunda tabla, y solo con las columnas que tienen dato", () => {
    montar({ hayCobros: true });
    const tablas = cabeceras();
    expect(tablas).toHaveLength(2);
    // Hay cobros pero no gestiones: entra «Recuperado» y no «Trabajado» ni «Contactos».
    expect(tablas[1]).toEqual([
      "Gestor", "Recuperado", "% del vencido", "Cuánto entró, comparado",
    ]);
    expect(screen.getByText("Qué hizo cada quien en el período")).toBeInTheDocument();
  });

  it("con gestiones y contactos aparecen sus columnas", () => {
    montar({
      hayCobros: true,
      hayGestiones: true,
      items: [{ ...BASE, gestiones: 40, contactos: 12, promesas: 3, gestionados: 25 }],
    });
    expect(cabeceras()[1]).toEqual([
      "Gestor", "Recuperado", "% del vencido", "Trabajado", "Promesas", "Contactos",
      "Cierre", "Cuánto entró, comparado",
    ]);
  });

  it("cuando hay cobros, la frase de las gestiones no empieza con «Tampoco»", () => {
    montar({ hayCobros: true });
    // Decía «Tampoco hay gestiones» sin que nada lo precediera.
    expect(screen.queryByText(/Tampoco hay gestiones/)).not.toBeInTheDocument();
    expect(screen.getByText(/No hay gestiones registradas en este período/)).toBeInTheDocument();
  });
});

describe("El usuario con el que entra un gestor", () => {
  it("no gasta ni una palabra de la fila: va en el rótulo del ícono", () => {
    montar({ items: [{ ...BASE, usuario_id: "u1", usuario_nombre: "Ana Soto" }] });
    // Empezó como columna de 248 px, luego fue un renglón de texto, y era una línea de letra
    // por fila en una tabla que ya se leía como un muro.
    expect(cabeceras()[0]).not.toContain("Entra al sistema como");
    expect(screen.getByLabelText(/Entra al sistema como Ana Soto/)).toBeInTheDocument();
  });

  it("avisa, en cambio, cuando alguien NO puede entrar a ver su cartera", () => {
    montar({ items: [{ ...BASE, nombre: "Tatiana Yescas", usuario_id: "", usuario_nombre: "" }] });
    // Eso sí hay que verlo sin pasar el mouse: es lo que está mal.
    expect(screen.getByLabelText(/Tatiana Yescas no tiene usuario/)).toBeInTheDocument();
  });

  it("sin permiso no ofrece cambiarlo, y a quien sí tiene usuario no le dibuja nada", () => {
    puedeMock.mockReturnValue(false);
    montar({ items: [{ ...BASE, usuario_id: "u1", usuario_nombre: "Ana Soto" }] });
    expect(screen.queryByRole("button", { name: /Entra al sistema como/ })).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Entra al sistema como Ana Soto/)).not.toBeInTheDocument();
  });

  it("sin permiso igual se ve el aviso de quien no puede entrar", () => {
    puedeMock.mockReturnValue(false);
    montar({ items: [{ ...BASE, nombre: "Tatiana Yescas", usuario_id: "", usuario_nombre: "" }] });
    // Saber que esa persona no puede entrar no es lo mismo que poder arreglarlo.
    expect(screen.getByLabelText(/Tatiana Yescas no tiene usuario/)).toBeInTheDocument();
  });
});

/**
 * LAS BARRAS: el espacio sobrante tenía que informar, no quedarse en blanco.
 *
 * Con pocas columnas la tabla se encogía y dejaba media pantalla vacía —«se malogra la info
 * visual», 23-dic-2026—. La columna de barras se lleva ese sobrante y muestra lo que las cifras
 * obligan a comparar de memoria: quién carga la cartera más grande y qué parte está vencida.
 */
describe("Las barras de cartera", () => {
  it("compara las carteras entre sí y no cada una contra sí misma", () => {
    montar({
      items: [
        { ...BASE, id: "g1", nombre: "Grande", saldo: "200000000.00", pct_vencido: "90.0" },
        { ...BASE, id: "g2", nombre: "Chica", saldo: "20000000.00", pct_vencido: "50.0" },
      ],
    });
    const barras = document.querySelectorAll<HTMLElement>("[title$='% vencido']");
    expect(barras).toHaveLength(2);
    // La chica tiene la décima parte de la plata: su barra mide la décima parte.
    expect(barras[0]?.style.width).toBe("100%");
    expect(barras[1]?.style.width).toBe("10%");
    // Y dentro de cada una, lo vencido va en su proporción, no en la de la mayor.
    expect(barras[1]?.firstElementChild?.getAttribute("style")).toContain("50%");
  });

  it("una cartera minúscula deja un hilo visible en vez de desaparecer", () => {
    montar({
      items: [
        { ...BASE, id: "g1", nombre: "Grande", saldo: "200000000.00" },
        { ...BASE, id: "g2", nombre: "Mínima", saldo: "1000.00" },
      ],
    });
    const barras = document.querySelectorAll<HTMLElement>("[title$='% vencido']");
    // Sin piso sería 0,0005 %: invisible, y parecería que no tiene cartera.
    expect(barras[1]?.style.width).toBe("2%");
  });

  it("dice qué significan los colores en vez de dejarlos a la adivinanza", () => {
    montar();
    expect(screen.getByText("vencido")).toBeInTheDocument();
    expect(screen.getByText("al día")).toBeInTheDocument();
    expect(screen.getByText(/compara el tamaño de una cartera contra la mayor/)).toBeInTheDocument();
  });
});
