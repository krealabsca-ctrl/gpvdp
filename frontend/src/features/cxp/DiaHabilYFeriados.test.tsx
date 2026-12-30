import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * EL CALENDARIO DE DÍAS HÁBILES, EN PANTALLA (mig 0143).
 *
 * LO QUE SE PROTEGE. Hasta hoy el sistema no sabía qué es un feriado: lo que vencía «el 15»
 * vencía el 15 aunque fuera domingo. Ahora la fecha se puede correr, y correr una fecha sin
 * explicarlo es peor que no correrla —la fila diría «vence el viernes 13» mientras el acuerdo
 * dice «el 15», y nadie sabría si el sistema se equivocó o si alguien cambió el acuerdo—.
 *
 * Y el aviso del año sin cargar, que es el que evita el fallo silencioso: sin feriados de 2028
 * ninguna fecha de 2028 se corre, y eso TIENE que verse.
 */

vi.mock("@/features/cxp/hooks", () => ({
  useMisResponsabilidades: vi.fn(),
  useBitacoraDelPeriodo: vi.fn(),
  useFeriados: vi.fn(),
  useCrearFeriado: vi.fn(),
  useEliminarFeriado: vi.fn(),
}));
vi.mock("@/features/auth/permisos", () => ({ useTienePermiso: vi.fn() }));

import {
  useMisResponsabilidades,
  useBitacoraDelPeriodo,
  useFeriados,
  useCrearFeriado,
  useEliminarFeriado,
} from "@/features/cxp/hooks";
import type { EstadoDelCalendario, PeriodoResponsabilidad } from "@/api/cxp";
import { useTienePermiso } from "@/features/auth/permisos";
import { ToastProvider } from "@/components/ui";
import { MisResponsabilidadesPage } from "@/features/cxp/pages/MisResponsabilidadesPage";
import { TabDiasHabiles } from "@/features/cxp/components/TabDiasHabiles";

const consulta = (data: unknown) => ({ data, isPending: false, isLoading: false, isError: false }) as never;
const mutacion = (fn: unknown) => ({ mutate: fn, isPending: false }) as never;

function mes(over: Partial<PeriodoResponsabilidad> = {}): PeriodoResponsabilidad {
  return {
    id: "p1",
    responsabilidad_id: "r1",
    nombre: "CCSS",
    contraparte: "Caja Costarricense de Seguro Social",
    periodo: "2026-11",
    vence_en: "2026-11-15",
    vence_nominal: "2026-11-15",
    monto_esperado: "1000000.00",
    moneda: "CRC",
    monto_tipo: "FIJO",
    estado: "PENDIENTE",
    deducible: true,
    respaldo_tipo: "NINGUNO",
    semaforo: "POR_VENCER",
    dias_de_atraso: 0,
    veces_reabierto: 0,
    ...over,
  } as PeriodoResponsabilidad;
}

const CALENDARIO: EstadoDelCalendario = {
  feriados: [
    { id: "f1", fecha: "2026-12-25", nombre: "Navidad", bancario: true, del_pais: true, dia_semana: "viernes" },
    { id: "f2", fecha: "2026-12-01", nombre: "Abolición del Ejército", bancario: false, del_pais: true, dia_semana: "martes" },
    { id: "f3", fecha: "2027-01-01", nombre: "Año Nuevo", bancario: true, del_pais: true, dia_semana: "viernes" },
    { id: "f4", fecha: "2026-10-09", nombre: "Aniversario", bancario: true, del_pais: false, empresa_id: "e1", dia_semana: "viernes" },
  ],
  anios: [2026, 2027],
  hasta_anio: 2027,
  falta_el_proximo_anio: false,
};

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
  vi.mocked(useBitacoraDelPeriodo).mockReturnValue(consulta([]));
  vi.mocked(useFeriados).mockReturnValue(consulta(CALENDARIO));
  vi.mocked(useCrearFeriado).mockReturnValue(mutacion(vi.fn()));
  vi.mocked(useEliminarFeriado).mockReturnValue(mutacion(vi.fn()));
});

describe("una fecha que se movió lo dice en la fila", () => {
  it("si no se movió, no dice nada", () => {
    vi.mocked(useMisResponsabilidades).mockReturnValue(consulta([mes()]));
    render(envolver(<MisResponsabilidadesPage />));
    expect(screen.queryByText(/adelantado del|corrido del/)).not.toBeInTheDocument();
  });

  it("adelantada: la fila dice de qué día viene", () => {
    // El 15-nov-2026 cae domingo; la CCSS se adelanta al viernes 13.
    vi.mocked(useMisResponsabilidades).mockReturnValue(
      consulta([mes({ vence_en: "2026-11-13", vence_nominal: "2026-11-15" })]),
    );
    render(envolver(<MisResponsabilidadesPage />));
    expect(screen.getByText(/adelantado del domingo/)).toBeInTheDocument();
  });

  it("corrida hacia adelante: lo dice con la otra palabra", () => {
    vi.mocked(useMisResponsabilidades).mockReturnValue(
      consulta([mes({ vence_en: "2026-11-16", vence_nominal: "2026-11-15" })]),
    );
    render(envolver(<MisResponsabilidadesPage />));
    expect(screen.getByText(/corrido del domingo/)).toBeInTheDocument();
  });
});

describe("el calendario de días hábiles", () => {
  it("agrupa por año y dice cuántos días tiene cada uno", () => {
    render(envolver(<TabDiasHabiles puedeEditar={false} />));
    expect(screen.getByText("2026 · 3 días")).toBeInTheDocument();
    expect(screen.getByText("2027 · 1 días")).toBeInTheDocument();
  });

  it("distingue el feriado que cierra bancos del que no: solo uno mueve fechas", () => {
    render(envolver(<TabDiasHabiles puedeEditar={false} />));
    expect(screen.getAllByText("Cierran").length).toBe(3);
    expect(screen.getAllByText("Abren").length).toBe(1);
  });

  it("distingue el feriado del país del propio de la empresa", () => {
    render(envolver(<TabDiasHabiles puedeEditar={false} />));
    expect(screen.getAllByText("Todo el país").length).toBe(3);
    expect(screen.getByText("Solo esta empresa")).toBeInTheDocument();
  });

  it("sin permiso no hay formulario ni botón de quitar", () => {
    render(envolver(<TabDiasHabiles puedeEditar={false} />));
    expect(screen.queryByText("Agregar al calendario")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Quitar" })).not.toBeInTheDocument();
  });

  it("con permiso se puede agregar un día, y viaja completo", async () => {
    const crear = vi.fn();
    vi.mocked(useCrearFeriado).mockReturnValue(mutacion(crear));
    render(envolver(<TabDiasHabiles puedeEditar />));

    await userEvent.type(screen.getByLabelText("Fecha"), "2028-01-01");
    await userEvent.type(screen.getByLabelText("Cómo se llama"), "Año Nuevo");
    await userEvent.click(screen.getByText("Agregar al calendario"));

    expect(crear).toHaveBeenCalledWith(
      expect.objectContaining({ fecha: "2028-01-01", nombre: "Año Nuevo", bancario: true, solo_esta_empresa: false }),
      expect.anything(),
    );
  });

  // EL AVISO QUE EVITA EL FALLO SILENCIOSO. Sin feriados del año que viene ninguna fecha de ese
  // año se corre, y eso no se nota: las fechas simplemente dejan de moverse.
  it("avisa cuando el calendario no llega al año siguiente", () => {
    vi.mocked(useFeriados).mockReturnValue(
      consulta({ ...CALENDARIO, hasta_anio: 2026, falta_el_proximo_anio: true }),
    );
    render(envolver(<TabDiasHabiles puedeEditar={false} />));
    expect(screen.getByText(/El calendario llega hasta 2026/)).toBeInTheDocument();
    expect(screen.getByText(/ninguna fecha de ese año se va a correr/)).toBeInTheDocument();
  });

  it("y cuando está al día no molesta con el aviso", () => {
    render(envolver(<TabDiasHabiles puedeEditar={false} />));
    expect(screen.queryByText(/El calendario llega hasta/)).not.toBeInTheDocument();
  });

  it("un calendario vacío dice qué significa estar vacío", () => {
    vi.mocked(useFeriados).mockReturnValue(
      consulta({ feriados: [], anios: [], hasta_anio: 0, falta_el_proximo_anio: true }),
    );
    render(envolver(<TabDiasHabiles puedeEditar={false} />));
    expect(screen.getByText(/ninguna fecha de vencimiento se corre/)).toBeInTheDocument();
  });
});
