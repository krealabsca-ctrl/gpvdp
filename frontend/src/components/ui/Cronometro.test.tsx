import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, act } from "@testing-library/react";
import { Cronometro } from "./Cronometro";
import { ConfirmDialog } from "./ConfirmDialog";

afterEach(() => vi.useRealTimers());

describe("Cronometro", () => {
  it("cuenta los segundos de la espera", () => {
    vi.useFakeTimers();
    const t0 = Date.now();
    render(<Cronometro desde={t0} />);
    expect(screen.getByText("0 s")).toBeInTheDocument();
    act(() => void vi.advanceTimersByTime(3000));
    expect(screen.getByText("3 s")).toBeInTheDocument();
  });

  it("pasa a minutos, que es cuando de verdad importa", () => {
    // El caso real: 53.880 cobros tardaron 3 m 51 s y el usuario dio la carga por colgada.
    vi.useFakeTimers();
    const t0 = Date.now();
    render(<Cronometro desde={t0} />);
    act(() => void vi.advanceTimersByTime(95_000));
    expect(screen.getByText("1 m 35 s")).toBeInTheDocument();
  });

  it("no cuenta hacia atrás si todavía no arrancó", () => {
    // `desde` empieza en 0 hasta que la operación arranca: sin el piso saldrían 57 años.
    render(<Cronometro desde={Date.now() + 10_000} />);
    expect(screen.getByText("0 s")).toBeInTheDocument();
  });
});

describe("ConfirmDialog mientras espera", () => {
  it("muestra la señal de vida solo cuando está corriendo", () => {
    const { rerender } = render(
      <ConfirmDialog
        titulo="Registrar 53880 cobros"
        pendiente={false}
        mientrasEspera={<span>sigo trabajando</span>}
        onConfirmar={() => {}}
        onCancelar={() => {}}
      />,
    );
    // Antes de confirmar no hay nada que informar: sería ruido.
    expect(screen.queryByText("sigo trabajando")).not.toBeInTheDocument();

    rerender(
      <ConfirmDialog
        titulo="Registrar 53880 cobros"
        pendiente={true}
        mientrasEspera={<span>sigo trabajando</span>}
        onConfirmar={() => {}}
        onCancelar={() => {}}
      />,
    );
    expect(screen.getByText("sigo trabajando")).toBeInTheDocument();
  });
});
