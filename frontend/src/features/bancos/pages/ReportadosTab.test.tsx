import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";

/**
 * Corregir la partida desde la fila del aviso (26-nov-2026).
 *
 * Antes, cambiar la partida de un movimiento reportado costaba irse a «Por clasificar», buscarlo
 * entre miles, reclasificarlo y volver a cerrar el aviso. Ahora la celda es el clasificador y el
 * aviso se cierra en el mismo gesto.
 *
 * LO QUE ESTAS PRUEBAS PROTEGEN NO ES LA COMODIDAD, ES EL RASTRO. El aviso cerrado como
 * RECLASIFICADO es lo que el equipo que reportó ve en su pantalla: dice «esto ya se corrigió». Si
 * el cierre ocurriera sin que la clasificación se hubiera guardado, el sistema le estaría diciendo
 * al equipo una cosa que no pasó, y nadie volvería a mirar ese movimiento.
 */

vi.mock("@/features/bancos/hooks", () => ({
  useReportesSegmentacion: vi.fn(),
  useResolverReporte: vi.fn(),
  useClasificarMovimiento: vi.fn(),
}));

// El combo real abre un portal y consulta el catálogo entero. Acá se reemplaza por un botón: lo
// que se prueba es qué hace la pestaña CUANDO alguien elige una partida, no cómo se elige.
vi.mock("@/features/bancos/components/ClasifCombobox", () => ({
  ClasifCombobox: ({
    actual,
    placeholder,
    onElegir,
  }: {
    actual: string;
    placeholder?: string;
    onElegir: (c: { conceptoId: string; clasificacionId: string; ruta: string }) => void;
  }) => (
    <button
      type="button"
      onClick={() =>
        onElegir({ conceptoId: "c-1", clasificacionId: "k-1", ruta: "Gastos › Combustible" })
      }
    >
      {actual || placeholder}
    </button>
  ),
}));

import {
  useClasificarMovimiento,
  useReportesSegmentacion,
  useResolverReporte,
} from "@/features/bancos/hooks";
import { ReportadosTab } from "@/features/bancos/pages/ClasificarPage";
import { ToastProvider } from "@/components/ui";
import type { ReporteSegmentacion } from "@/api/bancos";

function reporte(p: Partial<ReporteSegmentacion> = {}): ReporteSegmentacion {
  return {
    id: "rep-1",
    motivo: "Esto no es depósito de clientes",
    usuario: "Melania Chacón",
    creado_en: "2026-11-02T10:00:00Z",
    movimiento_id: "mov-1",
    fecha: "2026-11-02",
    descripcion: "INTERNET TRANSF PLAN // PAGOS",
    monto_crc: "5104.40",
    banco: "BCR",
    cuenta: "BCR Religiosa",
    concepto: "Ingresos",
    clasificacion: "Deposito de Clientes",
    resolucion: "",
    respuesta: "",
    resuelto_por: "",
    resuelto_en: "",
    pendiente: true,
    es_faltante: false,
    fecha_esperada: "",
    monto_esperado: "",
    referencia: "",
    ...p,
  };
}

/** mutate falso que dispara onSuccess o onError según se le pida. */
function mutacion(resultado: "ok" | "falla") {
  return vi.fn((_vars: unknown, opts?: { onSuccess?: (d: unknown) => void; onError?: (e: unknown) => void }) => {
    if (resultado === "ok") opts?.onSuccess?.({});
    else opts?.onError?.(new Error("no se pudo guardar"));
  });
}

function montar(opciones: {
  reportes?: ReporteSegmentacion[];
  clasificar?: "ok" | "falla";
  resolver?: "ok" | "falla";
}) {
  const clasificarMutate = mutacion(opciones.clasificar ?? "ok");
  const resolverMutate = mutacion(opciones.resolver ?? "ok");

  vi.mocked(useReportesSegmentacion).mockReturnValue({
    data: { reportes: opciones.reportes ?? [reporte()] },
    isPending: false,
    isError: false,
    error: null,
  } as unknown as ReturnType<typeof useReportesSegmentacion>);
  vi.mocked(useResolverReporte).mockReturnValue({
    mutate: resolverMutate,
    isPending: false,
  } as unknown as ReturnType<typeof useResolverReporte>);
  vi.mocked(useClasificarMovimiento).mockReturnValue({
    mutate: clasificarMutate,
    isPending: false,
  } as unknown as ReturnType<typeof useClasificarMovimiento>);

  render(
    <MemoryRouter>
      <ToastProvider>
        <ReportadosTab />
      </ToastProvider>
    </MemoryRouter>,
  );
  return { clasificarMutate, resolverMutate };
}

beforeEach(() => vi.clearAllMocks());

describe("Reportados — corregir la partida en la fila", () => {
  it("clasifica el movimiento Y cierra el aviso como RECLASIFICADO, en un solo gesto", async () => {
    const { clasificarMutate, resolverMutate } = montar({});

    await userEvent.click(screen.getByRole("button", { name: /Ingresos › Deposito de Clientes/ }));

    expect(clasificarMutate).toHaveBeenCalledTimes(1);
    expect(clasificarMutate.mock.calls[0]?.[0]).toEqual({
      movimientoId: "mov-1",
      conceptoId: "c-1",
      clasificacionId: "k-1",
    });
    await waitFor(() => expect(resolverMutate).toHaveBeenCalledTimes(1));
    expect(resolverMutate.mock.calls[0]?.[0]).toEqual({
      reporteId: "rep-1",
      resolucion: "RECLASIFICADO",
      respuesta: "",
    });
  });

  // LA PRUEBA QUE IMPORTA. Si alguien invierte el orden —cerrar y después clasificar— o ignora el
  // fallo, el aviso queda cerrado diciendo «ya se corrigió» sobre un movimiento que sigue mal.
  it("si la clasificación falla, el aviso NO se cierra", async () => {
    const { clasificarMutate, resolverMutate } = montar({ clasificar: "falla" });

    await userEvent.click(screen.getByRole("button", { name: /Ingresos › Deposito de Clientes/ }));

    expect(clasificarMutate).toHaveBeenCalledTimes(1);
    expect(resolverMutate).not.toHaveBeenCalled();
  });

  // Un aviso de FALTANTE sin movimiento no tiene nada que clasificar: la plata no entró. Ofrecer
  // el combo ahí sería prometer una acción que no puede guardar nada.
  it("un aviso sin movimiento no ofrece clasificador", () => {
    montar({
      reportes: [
        reporte({
          id: "rep-2",
          movimiento_id: "",
          es_faltante: true,
          descripcion: "",
          concepto: "",
          clasificacion: "",
          fecha_esperada: "2026-11-10",
          monto_esperado: "250000.00",
          referencia: "SINPE 889",
        }),
      ],
    });

    expect(screen.getByText("No aparece en el banco")).toBeInTheDocument();
    expect(screen.getByText("— sin identificar")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /elegí la partida/i })).not.toBeInTheDocument();
  });

  // Un movimiento reportado que además está sin clasificar: el combo tiene que invitar, no mostrar
  // una ruta vacía.
  it("un movimiento sin clasificar muestra la invitación a elegir partida", () => {
    montar({ reportes: [reporte({ concepto: "", clasificacion: "" })] });

    expect(
      screen.getByRole("button", { name: /Sin clasificar — elegí la partida/ }),
    ).toBeInTheDocument();
  });
});
