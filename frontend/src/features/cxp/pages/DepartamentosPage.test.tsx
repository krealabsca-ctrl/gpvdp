import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { ToastProvider } from "@/components/ui";

/**
 * DESACTIVAR UN DEPARTAMENTO NO PUEDE SER UNA PUERTA DE UNA SOLA DIRECCIÓN.
 *
 * Lo que pasó en producción el 23-dic-2026: la empresa desactivó departamentos para rehacerlos
 * ordenados y esta pantalla no ofrecía nada para volver a activarlos —el botón solo se dibujaba
 * si el departamento estaba activo—, mientras el nombre seguía ocupado y no dejaba recrearlos.
 */

vi.mock("@/features/cxp/hooks", () => ({
  useDepartamentos: vi.fn(),
  useCrearDepartamento: vi.fn(() => ({ mutate: vi.fn(), isPending: false })),
  useActualizarDepartamento: vi.fn(() => ({ mutate: vi.fn(), isPending: false })),
  useDesactivarDepartamento: vi.fn(),
  useReactivarDepartamento: vi.fn(),
  useAsignarValidador: vi.fn(() => ({ mutate: vi.fn(), isPending: false })),
  useQuitarValidador: vi.fn(() => ({ mutate: vi.fn(), isPending: false })),
  useUsuariosEmpresa: vi.fn(() => ({ data: [], isPending: false })),
  useValidadores: vi.fn(() => ({ data: [], isPending: false })),
}));

import {
  useDepartamentos,
  useDesactivarDepartamento,
  useReactivarDepartamento,
} from "@/features/cxp/hooks";
import { DepartamentosPage } from "./DepartamentosPage";

const reactivar = vi.fn();
const desactivar = vi.fn();

function montar() {
  vi.mocked(useDepartamentos).mockImplementation((() => ({
    data: [
      { id: "d1", nombre: "Cobros", codigo: "COB", centro_costo: "", activo: true },
      { id: "d2", nombre: "Ingenieria", codigo: "ING", centro_costo: "", activo: false },
    ],
    isPending: false,
    isError: false,
    error: null,
  })) as unknown as typeof useDepartamentos);
  vi.mocked(useDesactivarDepartamento).mockImplementation((() => ({
    mutate: desactivar,
    isPending: false,
  })) as unknown as typeof useDesactivarDepartamento);
  vi.mocked(useReactivarDepartamento).mockImplementation((() => ({
    mutate: reactivar,
    isPending: false,
  })) as unknown as typeof useReactivarDepartamento);
  return render(
    <MemoryRouter>
      <ToastProvider>
        <DepartamentosPage />
      </ToastProvider>
    </MemoryRouter>,
  );
}

beforeEach(() => vi.clearAllMocks());

describe("Departamentos", () => {
  it("un departamento inactivo ofrece ACTIVAR", () => {
    montar();
    const fila = screen.getByText("Ingenieria").closest("tr");
    expect(fila).not.toBeNull();
    expect(within(fila!).getByRole("button", { name: "Activar" })).toBeInTheDocument();
  });

  it("y al pulsarlo lo manda a reactivar", () => {
    montar();
    const fila = screen.getByText("Ingenieria").closest("tr")!;
    fireEvent.click(within(fila).getByRole("button", { name: "Activar" }));
    expect(reactivar).toHaveBeenCalledWith("d2", expect.anything());
  });

  it("uno activo sigue ofreciendo DESACTIVAR, y no activar", () => {
    montar();
    const fila = screen.getByText("Cobros").closest("tr")!;
    expect(within(fila).getByRole("button", { name: "Desactivar" })).toBeInTheDocument();
    expect(within(fila).queryByRole("button", { name: "Activar" })).toBeNull();
  });
});
