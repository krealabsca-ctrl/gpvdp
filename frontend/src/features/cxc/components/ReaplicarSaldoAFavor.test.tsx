import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

import { ReaplicarSaldoAFavor } from "./ReaplicarSaldoAFavor";

const planReaplicacion = vi.fn();
const reaplicar = vi.fn();

vi.mock("@/api/cxc", () => ({
  cxcApi: {
    planReaplicacion: () => planReaplicacion(),
    reaplicarSaldoAFavor: (n: number) => reaplicar(n),
  },
}));
vi.mock("@/features/bancos/useEmpresaId", () => ({ useEmpresaId: () => "e1" }));

const toast = { success: vi.fn(), error: vi.fn() };
vi.mock("@/components/ui", async () => {
  const real = await vi.importActual<typeof import("@/components/ui")>("@/components/ui");
  return { ...real, useToast: () => toast };
});

function montar() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <ReaplicarSaldoAFavor />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  planReaplicacion.mockResolvedValue({
    contratos: 756, a_favor: "37651132", deuda: "13757253", se_aplicaria: "8817678",
  });
  reaplicar.mockResolvedValue({
    hecho: { contratos: 756, cobros: 1348, cargos: 1677, aplicado: "8817678" },
  });
});

describe("Reaplicar el saldo a favor", () => {
  it("no se pinta cuando no hay nada que repartir", async () => {
    // Un bloque con ceros en una pantalla que ya tiene tres pasos es ruido.
    planReaplicacion.mockResolvedValue({
      contratos: 0, a_favor: "0", deuda: "0", se_aplicaria: "0",
    });
    montar();
    await waitFor(() => expect(planReaplicacion).toHaveBeenCalled());
    expect(screen.queryByText(/pagos que no se aplicaron/i)).not.toBeInTheDocument();
  });

  it("dice cuántos contratos tienen plata y deuda a la vez", async () => {
    montar();
    expect(await screen.findByText(/pagos que no se aplicaron a ninguna deuda/i)).toBeInTheDocument();
    expect(screen.getByText(/756/)).toBeInTheDocument();
  });

  it("el botón ofrece lo que SE APLICARÍA, no lo que hay a favor", async () => {
    // No se puede aplicar más plata de la que hay ni más de lo que se debe: ofrecer los
    // ₡37,6 M a favor prometería un efecto cuatro veces mayor que el real.
    montar();
    const boton = await screen.findByRole("button", { name: /Aplicar/ });
    expect(boton.textContent).toMatch(/8[\s.,]?817[\s.,]?678/);
    expect(boton.textContent).not.toMatch(/37[\s.,]?651/);
  });

  it("confirma antes de tocar la plata y manda el número del plan", async () => {
    montar();
    fireEvent.click(await screen.findByRole("button", { name: /Aplicar/ }));
    // El diálogo dice qué pasa y qué no.
    expect(await screen.findByText(/No entra ni sale plata/i)).toBeInTheDocument();
    expect(screen.getByText(/pagos reversados no se tocan/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Aplicar" }));
    await waitFor(() => expect(reaplicar).toHaveBeenCalledWith(756));
  });

  it("si el plan cambió mientras se confirmaba, lo vuelve a pedir", async () => {
    // El servidor contesta que el número ya no vale y no toca nada: la pantalla tiene que
    // mostrar el de ahora, no el que se quedó viejo.
    reaplicar.mockRejectedValue(new Error("el plan son 755 contratos y se confirmaron 756"));
    montar();
    fireEvent.click(await screen.findByRole("button", { name: /Aplicar/ }));
    fireEvent.click(screen.getByRole("button", { name: "Aplicar" }));
    await waitFor(() => expect(toast.error).toHaveBeenCalled());
    await waitFor(() => expect(planReaplicacion).toHaveBeenCalledTimes(2));
  });
});
