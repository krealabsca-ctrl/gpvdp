import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * LA HUELLA DE UNA REAPERTURA, EN PANTALLA (mig 0142).
 *
 * LO QUE SE PROTEGE. Un mes que se cerró y se volvió a abrir se veía IDÉNTICO a uno que nadie
 * tocó, y el motivo que la persona escribía al reabrir no se mostraba en ninguna parte: se
 * guardaba en una columna que la pantalla solo lee cuando el estado es NO_APLICA —y un reabierto
 * queda PENDIENTE—. El diálogo prometía «queda registrado quién lo reabrió y por qué».
 *
 * Se prueba sobre «Lo mío del mes» a propósito: el titular es quien primero tiene que enterarse de
 * que algo suyo se corrigió, y mandarlo a otra pantalla a averiguar por qué sería pedirle que se
 * dé por enterado a ciegas.
 */

vi.mock("@/features/cxp/hooks", () => ({
  useMisResponsabilidades: vi.fn(),
  useBitacoraDelPeriodo: vi.fn(),
}));
vi.mock("@/features/auth/permisos", () => ({ useTienePermiso: vi.fn() }));

import { useMisResponsabilidades, useBitacoraDelPeriodo } from "@/features/cxp/hooks";
import { useTienePermiso } from "@/features/auth/permisos";
import type { LineaDeBitacora, PeriodoResponsabilidad } from "@/api/cxp";
import { ToastProvider } from "@/components/ui";
import { MisResponsabilidadesPage } from "@/features/cxp/pages/MisResponsabilidadesPage";

const consulta = (data: unknown) => ({ data, isPending: false, isError: false }) as never;

function mes(over: Partial<PeriodoResponsabilidad> = {}): PeriodoResponsabilidad {
  return {
    id: "p1",
    responsabilidad_id: "r1",
    nombre: "Alquiler Alajuela",
    contraparte: "Inmobiliaria del Oeste",
    periodo: "2026-11",
    vence_en: "2026-11-05",
    monto_esperado: "735000.00",
    moneda: "CRC",
    monto_tipo: "FIJO",
    estado: "PENDIENTE",
    deducible: false,
    respaldo_tipo: "CONTRATO",
    semaforo: "VENCIDA",
    dias_de_atraso: 12,
    veces_reabierto: 0,
    ...over,
  } as PeriodoResponsabilidad;
}

const HISTORIA: LineaDeBitacora[] = [
  {
    id: "l2",
    accion: "REABIERTA",
    motivo: "el acuse era de octubre, no de noviembre",
    usuario_nombre: "Ana Rojas",
    cuando: "2026-12-01 09:14",
  },
  {
    id: "l1",
    accion: "CUMPLIDA",
    cumplida_con: "ACUSE",
    usuario_nombre: "Bruno Mora",
    cuando: "2026-11-28 16:02",
  },
];

function envolver(children: ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return (
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <ToastProvider>{children}</ToastProvider>
      </MemoryRouter>
    </QueryClientProvider>
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(useTienePermiso).mockReturnValue(() => false);
  vi.mocked(useBitacoraDelPeriodo).mockReturnValue(consulta(HISTORIA));
});

describe("un mes reabierto se ve distinto de uno intacto", () => {
  it("un mes que nadie tocó no dice nada", () => {
    vi.mocked(useMisResponsabilidades).mockReturnValue(consulta([mes()]));
    render(envolver(<MisResponsabilidadesPage />));
    // Si la marca saliera siempre, dejaría de significar algo.
    expect(screen.queryByText(/Reabierta/)).not.toBeInTheDocument();
  });

  it("una reapertura se anuncia en la fila", () => {
    vi.mocked(useMisResponsabilidades).mockReturnValue(consulta([mes({ veces_reabierto: 1 })]));
    render(envolver(<MisResponsabilidadesPage />));
    expect(screen.getByText("Reabierta una vez")).toBeInTheDocument();
  });

  it("dos reaperturas se cuentan: no es lo mismo una corrección que tres", () => {
    vi.mocked(useMisResponsabilidades).mockReturnValue(consulta([mes({ veces_reabierto: 3 })]));
    render(envolver(<MisResponsabilidadesPage />));
    expect(screen.getByText("Reabierta 3 veces")).toBeInTheDocument();
  });

  it("la marca abre la historia con el motivo, quién y cuándo", async () => {
    const u = userEvent.setup();
    vi.mocked(useMisResponsabilidades).mockReturnValue(consulta([mes({ veces_reabierto: 1 })]));
    render(envolver(<MisResponsabilidadesPage />));

    await u.click(screen.getByText("Reabierta una vez"));

    // EL PORQUÉ, que es lo que antes se guardaba y no se podía leer.
    expect(await screen.findByText("«el acuse era de octubre, no de noviembre»")).toBeInTheDocument();
    // Y el cierre que la precede: una reapertura sola no se entiende sin saber con qué se había
    // cerrado — justamente lo que la fila del período borra al reabrir.
    expect(screen.getByText("Se dio por cumplida con un acuse adjunto")).toBeInTheDocument();
    expect(screen.getByText(/Bruno Mora · 2026-11-28 16:02/)).toBeInTheDocument();
    expect(screen.getByText(/Ana Rojas · 2026-12-01 09:14/)).toBeInTheDocument();
  });

  it("sin historia lo dice, en vez de dejar pensando que se perdió algo", async () => {
    const u = userEvent.setup();
    vi.mocked(useMisResponsabilidades).mockReturnValue(consulta([mes({ veces_reabierto: 1 })]));
    vi.mocked(useBitacoraDelPeriodo).mockReturnValue(consulta([]));
    render(envolver(<MisResponsabilidadesPage />));

    await u.click(screen.getByText("Reabierta una vez"));
    expect(await screen.findByText(/todavía no tiene historia/)).toBeInTheDocument();
    expect(screen.getByText(/no quedó escrito/)).toBeInTheDocument();
  });
});
