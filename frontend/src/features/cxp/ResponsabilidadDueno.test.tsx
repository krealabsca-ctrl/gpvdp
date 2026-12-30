import { describe, expect, it, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * QUIÉN LLEVA UNA RESPONSABILIDAD (mig 0082, campo agregado el 17-dic-2026).
 *
 * LO QUE SE PROTEGE. La base guardaba titular y suplente desde el primer día, la API los recibía
 * y los devolvía, y la tabla ya pintaba «sin dueño» en rojo — pero el formulario no tenía los dos
 * campos, así que el dato no se podía poner. Resultado medido antes del arreglo: 1 responsabilidad
 * declarada y 0 con dueño, y «Mis responsabilidades» vacía para todo el mundo.
 *
 * Y el suplente cubre AL TITULAR: la misma persona en los dos papeles sería suplente de sí misma y
 * no cubriría nada. La base lo frena con un UNIQUE; acá se prueba que la pantalla ni siquiera deja
 * armar ese estado, que es mejor que explicarlo con un error después del clic.
 */

vi.mock("@/features/cxp/hooks", () => ({
  useAbrirMes: vi.fn(),
  useCambiarEstadoResponsabilidad: vi.fn(),
  useCerrarPeriodo: vi.fn(),
  useCrearResponsabilidad: vi.fn(),
  useActualizarResponsabilidad: vi.fn(),
  useMesDeResponsabilidades: vi.fn(),
  usePlanDelMes: vi.fn(),
  useReabrirPeriodo: vi.fn(),
  useResponsabilidades: vi.fn(),
  useDepartamentos: vi.fn(),
  useUsuariosEmpresa: vi.fn(),
}));
vi.mock("@/features/bancos/hooks", () => ({ useClasificaciones: vi.fn() }));
vi.mock("@/features/auth/permisos", () => ({ useTienePermiso: vi.fn() }));

import {
  useAbrirMes,
  useCambiarEstadoResponsabilidad,
  useCerrarPeriodo,
  useCrearResponsabilidad,
  useActualizarResponsabilidad,
  useMesDeResponsabilidades,
  usePlanDelMes,
  useReabrirPeriodo,
  useResponsabilidades,
  useDepartamentos,
  useUsuariosEmpresa,
} from "@/features/cxp/hooks";
import { useClasificaciones } from "@/features/bancos/hooks";
import { useTienePermiso } from "@/features/auth/permisos";
import { ToastProvider } from "@/components/ui";
import { ResponsabilidadesPage } from "@/features/cxp/pages/ResponsabilidadesPage";

const crear = vi.fn();

/** Las tres personas de la empresa en la prueba. */
const USUARIOS = [
  { id: "u1", nombre: "Ana Rojas", email: "ana@vdp.cr" },
  { id: "u2", nombre: "Bruno Mora", email: "bruno@vdp.cr" },
  { id: "u3", nombre: "Caro Díaz", email: "caro@vdp.cr" },
];

const consulta = (data: unknown) => ({ data, isPending: false, isError: false }) as never;
const mutacion = (fn: unknown) => ({ mutate: fn, isPending: false }) as never;

function envolver(children: ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return (
    <QueryClientProvider client={qc}>
      {/* El encabezado de la página monta el botón «?», que lee la ruta actual. */}
      <MemoryRouter>
        <ToastProvider>{children}</ToastProvider>
      </MemoryRouter>
    </QueryClientProvider>
  );
}

/** Abre «Los acuerdos» y el formulario de declarar. */
async function abrirElFormulario() {
  const u = userEvent.setup();
  render(envolver(<ResponsabilidadesPage />));
  await u.click(screen.getByRole("button", { name: "Los acuerdos" }));
  await u.click(screen.getByRole("button", { name: /Declarar/ }));
  return u;
}

/** Lo mínimo para poder apretar «Declarar» sin que salte otra validación. */
async function llenarLoObligatorio(u: ReturnType<typeof userEvent.setup>) {
  await u.type(screen.getByLabelText("Nombre"), "Alquiler sede Alajuela");
  await u.type(screen.getByLabelText("Contraparte"), "Inmobiliaria del Oeste");
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(useTienePermiso).mockReturnValue((p: string) => p === "cxp.responsabilidades.declarar");
  vi.mocked(useResponsabilidades).mockReturnValue(consulta([]));
  vi.mocked(useUsuariosEmpresa).mockReturnValue(consulta(USUARIOS));
  vi.mocked(useDepartamentos).mockReturnValue(consulta([]));
  vi.mocked(useClasificaciones).mockReturnValue(consulta([]));
  vi.mocked(useCrearResponsabilidad).mockReturnValue(mutacion(crear));
  vi.mocked(useActualizarResponsabilidad).mockReturnValue(mutacion(vi.fn()));
  vi.mocked(useCambiarEstadoResponsabilidad).mockReturnValue(mutacion(vi.fn()));
  vi.mocked(useCerrarPeriodo).mockReturnValue(mutacion(vi.fn()));
  vi.mocked(useReabrirPeriodo).mockReturnValue(mutacion(vi.fn()));
  vi.mocked(useAbrirMes).mockReturnValue(mutacion(vi.fn()));
  vi.mocked(useMesDeResponsabilidades).mockReturnValue(consulta(undefined));
  vi.mocked(usePlanDelMes).mockReturnValue(consulta(undefined));
});

describe("declarar quién lleva una responsabilidad", () => {
  it("el formulario ofrece a la gente de la empresa como titular", async () => {
    await abrirElFormulario();
    const titular = screen.getByLabelText("Quién la lleva (titular)");
    expect(titular).toBeInTheDocument();
    // Con nombre Y correo: dos personas pueden llamarse igual y el correo es lo que las separa.
    expect(screen.getAllByRole("option", { name: "Ana Rojas (ana@vdp.cr)" }).length).toBeGreaterThan(0);
  });

  it("el titular y el suplente viajan al guardar", async () => {
    const u = await abrirElFormulario();
    await llenarLoObligatorio(u);
    await u.selectOptions(screen.getByLabelText("Quién la lleva (titular)"), "u2");
    await u.selectOptions(screen.getByLabelText("Quién la cubre (suplente)"), "u3");
    await u.click(screen.getByRole("button", { name: "Declarar" }));

    expect(crear).toHaveBeenCalledTimes(1);
    expect(crear).toHaveBeenCalledWith(
      expect.objectContaining({ titular_id: "u2", suplente_id: "u3" }),
      expect.anything(),
    );
  });

  it("el suplente NO ofrece a quien ya es titular", async () => {
    const u = await abrirElFormulario();
    await u.selectOptions(screen.getByLabelText("Quién la lleva (titular)"), "u2");

    const suplente = screen.getByLabelText("Quién la cubre (suplente)") as HTMLSelectElement;
    const ofrecidos = [...suplente.options].map((o) => o.value);
    expect(ofrecidos).not.toContain("u2");
    expect(ofrecidos).toContain("u1");
    expect(ofrecidos).toContain("u3");
  });

  it("ascender al suplente a titular lo deja sin suplente, no duplicado", async () => {
    const u = await abrirElFormulario();
    await llenarLoObligatorio(u);
    await u.selectOptions(screen.getByLabelText("Quién la lleva (titular)"), "u2");
    await u.selectOptions(screen.getByLabelText("Quién la cubre (suplente)"), "u3");
    // Caro pasa a llevarla ella: deja de ser la suplente de Bruno y no queda como las dos cosas.
    await u.selectOptions(screen.getByLabelText("Quién la lleva (titular)"), "u3");
    await u.click(screen.getByRole("button", { name: "Declarar" }));

    expect(crear).toHaveBeenCalledWith(
      expect.objectContaining({ titular_id: "u3", suplente_id: "" }),
      expect.anything(),
    );
  });

  it("sin titular no se puede elegir suplente: no hay a quién cubrir", async () => {
    await abrirElFormulario();
    expect(screen.getByLabelText("Quién la cubre (suplente)")).toBeDisabled();
  });
});
