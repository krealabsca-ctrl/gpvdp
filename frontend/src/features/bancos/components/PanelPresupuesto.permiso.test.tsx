import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";

/**
 * EL PANEL RESPETA EL PERMISO DE CARGAR (mig 0138).
 *
 * Hasta acá el formulario de carga se le mostraba a cualquiera que entrara a la pantalla, y el
 * botón «Guardar» lo rechazaba el servidor con un 403. El panel de metas de ingreso, al lado, sí
 * comprobaba el permiso: el principal no.
 *
 * Lo que se prueba es lo que alguien SIN el permiso ve: la matriz y la lista, que son lectura, y
 * ningún control de escritura. No se prueba que el servidor corte —eso lo cubre el router, que
 * es la única barrera real—, sino que la pantalla no ofrezca lo que va a ser rechazado.
 */

vi.mock("@/features/bancos/hooks", () => ({
  useDepartamentosDeBancos: vi.fn(),
  usePresupuesto: vi.fn(),
  useGuardarPresupuestoEnRango: vi.fn(),
  useBorrarPresupuesto: vi.fn(),
}));
vi.mock("@/features/auth/permisos", () => ({ useTienePermiso: vi.fn() }));

import {
  useBorrarPresupuesto,
  useDepartamentosDeBancos,
  useGuardarPresupuestoEnRango,
  usePresupuesto,
} from "@/features/bancos/hooks";
import { useTienePermiso } from "@/features/auth/permisos";
import { ToastProvider } from "@/components/ui";
import { PanelPresupuesto } from "./PanelPresupuesto";

function dibujar() {
  return render(
    <ToastProvider>
      <PanelPresupuesto desde="2026-01" hasta="2026-12" />
    </ToastProvider>,
  );
}

const LINEA = {
  departamento_id: "d1",
  departamento: "Mercadeo",
  clasificacion_id: "",
  clasificacion: "",
  concepto: "",
  periodo: "2026-03",
  monto: "5875000.00",
  nota: "",
};

function conPermiso(tiene: boolean) {
  vi.mocked(useTienePermiso).mockReturnValue((p: string) =>
    p === "bancos.cargar_presupuesto" ? tiene : false,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(useDepartamentosDeBancos).mockReturnValue({
    data: [{ id: "d1", nombre: "Mercadeo" }],
  } as unknown as ReturnType<typeof useDepartamentosDeBancos>);
  vi.mocked(usePresupuesto).mockReturnValue({
    data: [LINEA],
  } as unknown as ReturnType<typeof usePresupuesto>);
  vi.mocked(useGuardarPresupuestoEnRango).mockReturnValue({
    mutate: vi.fn(),
    isPending: false,
  } as unknown as ReturnType<typeof useGuardarPresupuestoEnRango>);
  vi.mocked(useBorrarPresupuesto).mockReturnValue({
    mutate: vi.fn(),
  } as unknown as ReturnType<typeof useBorrarPresupuesto>);
});

describe("PanelPresupuesto y el permiso de cargar", () => {
  it("CON el permiso, el formulario está", () => {
    conPermiso(true);
    dibujar();
    expect(screen.getByRole("button", { name: "Guardar" })).toBeInTheDocument();
    expect(screen.getByLabelText(/Monto por mes/)).toBeInTheDocument();
    expect(screen.queryByText(/hace falta el permiso/)).not.toBeInTheDocument();
  });

  it("SIN el permiso no se ofrece un botón que el servidor va a rechazar", () => {
    conPermiso(false);
    dibujar();
    expect(screen.queryByRole("button", { name: "Guardar" })).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Monto por mes/)).not.toBeInTheDocument();
    expect(screen.getByText(/hace falta el permiso/)).toBeInTheDocument();
  });

  it("SIN el permiso tampoco se puede quitar una línea", () => {
    // Hay que PASARSE A LA LISTA: la vista que abre por defecto es la matriz, que no dibuja el
    // botón de quitar para nadie. Sin este clic la prueba pasaba sin probar nada.
    conPermiso(false);
    dibujar();
    fireEvent.click(screen.getByRole("button", { name: "Lista" }));
    expect(screen.getByText("total del depto.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Quitar" })).not.toBeInTheDocument();
  });

  it("CON el permiso, la lista sí trae el botón de quitar", () => {
    conPermiso(true);
    dibujar();
    fireEvent.click(screen.getByRole("button", { name: "Lista" }));
    expect(screen.getByRole("button", { name: "Quitar" })).toBeInTheDocument();
  });

  it("SIN el permiso se sigue VIENDO el presupuesto cargado", () => {
    // El corte es entre leer y escribir. Quien no puede cargar no por eso deja de poder mirar:
    // esconderle la matriz sería quitarle un acceso que sí tiene.
    conPermiso(false);
    dibujar();
    expect(screen.getByRole("button", { name: "Matriz" })).toBeInTheDocument();
    expect(screen.getAllByText("Mercadeo").length).toBeGreaterThan(0);
  });
});
