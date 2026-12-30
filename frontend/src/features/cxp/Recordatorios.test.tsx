import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * LOS RECORDATORIOS, EN PANTALLA (mig 0144).
 *
 * LO QUE SE PROTEGE. Un módulo de avisos falla de dos maneras y las dos son silenciosas: no
 * manda nada y nadie se entera, o manda de más y la gente lo filtra. Esta pantalla es el único
 * lugar donde esas dos cosas se ven, así que acá se prueba que:
 *
 *   · el estado APAGADO se vea como tal (si dijera «encendido» sin estarlo, nadie revisaría por
 *     qué no llegan los correos);
 *   · un aviso que NO salió se muestre con su motivo, y no como una fila más del historial;
 *   · y que quien no tiene el permiso no vea los botones que mandan correos de verdad.
 */

vi.mock("@/features/cxp/hooks", () => ({
  useRecordatorios: vi.fn(),
  useEncenderRecordatorios: vi.fn(),
  useCorrerRecordatorios: vi.fn(),
  useAperturaAutomatica: vi.fn(),
  useEncenderApertura: vi.fn(),
  useCorrerApertura: vi.fn(),
}));

import {
  useRecordatorios,
  useEncenderRecordatorios,
  useCorrerRecordatorios,
  useAperturaAutomatica,
  useEncenderApertura,
  useCorrerApertura,
} from "@/features/cxp/hooks";
import type { EstadoApertura, EstadoRecordatorios } from "@/api/cxp";
import { ToastProvider } from "@/components/ui";
import { TabRecordatorios } from "@/features/cxp/components/TabRecordatorios";

const consulta = (data: unknown) =>
  ({ data, isPending: false, isLoading: false, isError: false }) as never;
const mutacion = (fn: unknown) => ({ mutate: fn, isPending: false }) as never;

const APAGADO: EstadoRecordatorios = { encendido: false, historial: [] };

const CON_HISTORIAL: EstadoRecordatorios = {
  encendido: true,
  historial: [
    {
      id: "r1",
      clase: "VENCIDA",
      usuario: "Fernando Rodríguez",
      email: "fernando@vdp.cr",
      dia: "2026-11-14",
      cuantas: 2,
      enviado_en: "2026-11-14 08:02",
    },
    {
      id: "r2",
      clase: "SEMANAL",
      usuario: "Ana Rojas",
      email: "ana@vdp.cr",
      dia: "2026-11-16",
      cuantas: 5,
      error: "conexión rechazada",
      enviado_en: "2026-11-16 07:31",
    },
  ],
};

function envolver(children: ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return (
    <MemoryRouter>
      <QueryClientProvider client={qc}>
        <ToastProvider>{children}</ToastProvider>
      </QueryClientProvider>
    </MemoryRouter>
  );
}

const APERTURA_ENCENDIDA: EstadoApertura = {
  encendido: true,
  historial: [{ periodo: "2026-12", cuantas: 7, abierto_en: "2026-12-01 07:03" }],
};

describe("Recordatorios de responsabilidades", () => {
  beforeEach(() => {
    vi.mocked(useEncenderRecordatorios).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useCorrerRecordatorios).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useAperturaAutomatica).mockReturnValue(consulta(APERTURA_ENCENDIDA));
    vi.mocked(useEncenderApertura).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useCorrerApertura).mockReturnValue(mutacion(vi.fn()));
  });

  it("dice APAGADOS cuando nadie los encendió", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(APAGADO));
    render(envolver(<TabRecordatorios puedeEditar />));

    // Si esto dijera «encendidos» sin estarlo, nadie investigaría por qué no llegan los correos.
    expect(screen.getByText("Apagados")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Encender los avisos/i })).toBeInTheDocument();
  });

  it("explica los tres momentos en que escribe", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(APAGADO));
    render(envolver(<TabRecordatorios puedeEditar />));

    expect(screen.getByText(/primer día hábil de la semana/i)).toBeInTheDocument();
    expect(screen.getByText(/Tres días antes/i)).toBeInTheDocument();
    expect(screen.getByText(/El día después de vencer/i)).toBeInTheDocument();
    // Y que es UN correo por persona, que es lo que lo separa de ser spam.
    expect(screen.getByText(/un solo correo/i)).toBeInTheDocument();
  });

  it("muestra el motivo de un aviso que NO salió", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(CON_HISTORIAL));
    render(envolver(<TabRecordatorios puedeEditar />));

    // Un recordatorio que nunca se mandó es indistinguible de uno que no hacía falta: esta
    // celda es la única diferencia visible.
    expect(screen.getByText(/No salió: conexión rechazada/i)).toBeInTheDocument();
    expect(screen.getByText(/Enviado 2026-11-14 08:02/i)).toBeInTheDocument();
  });

  it("nombra la clase de cada aviso en palabras, no en códigos", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(CON_HISTORIAL));
    render(envolver(<TabRecordatorios puedeEditar />));

    expect(screen.getByText("Venció ayer")).toBeInTheDocument();
    expect(screen.getByText("Resumen de la semana")).toBeInTheDocument();
    expect(screen.queryByText("VENCIDA")).not.toBeInTheDocument();
  });

  it("dice a quién le llegó y cuántas obligaciones traía", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(CON_HISTORIAL));
    render(envolver(<TabRecordatorios puedeEditar />));

    expect(screen.getByText("Fernando Rodríguez")).toBeInTheDocument();
    expect(screen.getByText("fernando@vdp.cr")).toBeInTheDocument();
    expect(screen.getByText("5")).toBeInTheDocument();
  });

  it("sin permiso no se ven los botones que mandan correos", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(APAGADO));
    render(envolver(<TabRecordatorios puedeEditar={false} />));

    expect(screen.queryByRole("button", { name: /Encender los avisos/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Correr ahora/i })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Abrir ahora el mes/i })).not.toBeInTheDocument();
    // Pero el estado SÍ se ve: saber si el sistema avisa no es un privilegio.
    expect(screen.getByText("Apagados")).toBeInTheDocument();
    expect(screen.getByText("Encendida")).toBeInTheDocument();
  });

  it("encender y apagar llaman a la mutación con el valor contrario", async () => {
    const encender = vi.fn();
    vi.mocked(useEncenderRecordatorios).mockReturnValue(mutacion(encender));
    vi.mocked(useRecordatorios).mockReturnValue(consulta(APAGADO));
    render(envolver(<TabRecordatorios puedeEditar />));

    await userEvent.click(screen.getByRole("button", { name: /Encender los avisos/i }));
    expect(encender).toHaveBeenCalledWith(true, expect.anything());
  });

  it("«Correr ahora» dispara la corrida", async () => {
    const correr = vi.fn();
    vi.mocked(useCorrerRecordatorios).mockReturnValue(mutacion(correr));
    vi.mocked(useRecordatorios).mockReturnValue(consulta(CON_HISTORIAL));
    render(envolver(<TabRecordatorios puedeEditar />));

    await userEvent.click(screen.getByRole("button", { name: /Correr ahora/i }));
    expect(correr).toHaveBeenCalled();
  });

  it("cuando no ha salido nada lo dice, en vez de mostrar una tabla vacía", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(APAGADO));
    render(envolver(<TabRecordatorios puedeEditar />));

    expect(screen.getByText(/Todavía no ha salido ningún recordatorio/i)).toBeInTheDocument();
  });
});

describe("Abrir el mes solo", () => {
  beforeEach(() => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(APAGADO));
    vi.mocked(useEncenderRecordatorios).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useCorrerRecordatorios).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useEncenderApertura).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useCorrerApertura).mockReturnValue(mutacion(vi.fn()));
  });

  it("explica por qué existe: sin filas, todo parece en orden", () => {
    vi.mocked(useAperturaAutomatica).mockReturnValue(consulta(APERTURA_ENCENDIDA));
    render(envolver(<TabRecordatorios puedeEditar />));

    // Es el modo de falla más peligroso del módulo y tiene que estar dicho donde se lee.
    expect(screen.getByText(/nada aparece vencido y todo parece en orden/i)).toBeInTheDocument();
    expect(screen.getByText(/Nunca abre meses pasados/i)).toBeInTheDocument();
  });

  it("muestra los meses que abrió el sistema, con cuántas y cuándo", () => {
    vi.mocked(useAperturaAutomatica).mockReturnValue(consulta(APERTURA_ENCENDIDA));
    render(envolver(<TabRecordatorios puedeEditar />));

    // Esto es lo que distingue «lo abrió el sistema» de «lo abrió alguien»: la auditoría no
    // puede decirlo, porque guarda el período en una columna uuid y lo pierde.
    expect(screen.getByText("2026-12")).toBeInTheDocument();
    expect(screen.getByText("7")).toBeInTheDocument();
    expect(screen.getByText("2026-12-01 07:03")).toBeInTheDocument();
  });

  it("cuando está apagada lo dice", () => {
    vi.mocked(useAperturaAutomatica).mockReturnValue(
      consulta({ encendido: false, historial: [] } satisfies EstadoApertura),
    );
    render(envolver(<TabRecordatorios puedeEditar />));

    expect(screen.getByText("Apagada")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Encender$/ })).toBeInTheDocument();
  });

  it("«Abrir ahora el mes» dispara la apertura", async () => {
    const correr = vi.fn();
    vi.mocked(useAperturaAutomatica).mockReturnValue(consulta(APERTURA_ENCENDIDA));
    vi.mocked(useCorrerApertura).mockReturnValue(mutacion(correr));
    render(envolver(<TabRecordatorios puedeEditar />));

    await userEvent.click(screen.getByRole("button", { name: /Abrir ahora el mes/i }));
    expect(correr).toHaveBeenCalled();
  });
});

describe("Cuando no se puede leer el estado", () => {
  it("la apertura no dice «Apagada» si la consulta falló", () => {
    vi.mocked(useRecordatorios).mockReturnValue(consulta(APAGADO));
    vi.mocked(useEncenderRecordatorios).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useCorrerRecordatorios).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useEncenderApertura).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useCorrerApertura).mockReturnValue(mutacion(vi.fn()));
    vi.mocked(useAperturaAutomatica).mockReturnValue({
      data: undefined,
      isPending: false,
      isLoading: false,
      isError: true,
      error: new Error("sin conexión"),
      refetch: vi.fn(),
    } as never);

    render(envolver(<TabRecordatorios puedeEditar />));

    // Decir «Apagada» cuando no se pudo leer el estado haría que alguien la encendiera creyendo
    // que estaba apagada —o se quedara tranquilo creyendo que no abre nada—.
    expect(screen.queryByText("Apagada")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Abrir ahora el mes/i })).not.toBeInTheDocument();
  });
});
