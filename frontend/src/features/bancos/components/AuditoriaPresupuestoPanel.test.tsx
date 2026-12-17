import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";

/**
 * «QUIÉN TOCÓ EL PRESUPUESTO», dibujada con datos.
 *
 * Lo que se prueba acá no es el formato de una tabla: es que la pantalla NO afirme algo que el
 * dato no dice.
 *
 * Hasta el 15-dic-2026 el monto ANTERIOR no se guardaba —la columna existía y nadie la escribía—,
 * así que los 26 eventos que había en la base no pueden decir contra qué monto se cambió. Si esta
 * pantalla mostrara ahí un vacío, o la palabra «sin monto», cada uno de esos cambios se leería
 * como un alta: «Ana puso ₡1.000.000 donde no había nada», cuando pudo haber sido un recorte a la
 * mitad. Decirlo mal en una pantalla de auditoría es peor que no tenerla.
 */

vi.mock("@/features/bancos/hooks", () => ({
  useAuditoriaPresupuesto: vi.fn(),
  useDepartamentosDeBancos: vi.fn(),
}));

import {
  useAuditoriaPresupuesto,
  useDepartamentosDeBancos,
} from "@/features/bancos/hooks";
import { AuditoriaPresupuestoPanel } from "@/features/bancos/components/AuditoriaPresupuestoPanel";
import type { MovimientoPresupuesto } from "@/api/bancos";

function mov(p: Partial<MovimientoPresupuesto>): MovimientoPresupuesto {
  return {
    ts: "2026-12-15 10:30",
    usuario: "Ana Jiménez",
    accion: "GUARDAR_PRESUPUESTO",
    que: "Presupuesto del área",
    movimiento: "Reemplazado",
    area: "Operaciones",
    partida: "",
    periodo: "2026-03",
    monto_anterior: "1000000.00",
    monto_nuevo: "700000.00",
    detalle: "",
    nota: "",
    anterior_sin_registrar: false,
    ...p,
  };
}

/** El evento tal como quedaron los 26 que ya había en la base: sin valor anterior. */
const VIEJO = mov({
  ts: "2026-10-06 14:22",
  accion: "GUARDAR_PRESUPUESTO",
  movimiento: "Guardado",
  monto_anterior: "",
  monto_nuevo: "1000000.00",
  anterior_sin_registrar: true,
});

/** Un alta de verdad: el valor anterior SÍ se registró, y lo que dice es que no había nada. */
const ALTA = mov({
  movimiento: "Cargado",
  monto_anterior: "",
  monto_nuevo: "2000000.00",
  anterior_sin_registrar: false,
});

function dibujar(movs: MovimientoPresupuesto[]) {
  vi.mocked(useAuditoriaPresupuesto).mockImplementation((() => ({
    data: movs,
    isLoading: false,
    isError: false,
    isSuccess: true,
    error: null,
    refetch: vi.fn(),
  })) as unknown as typeof useAuditoriaPresupuesto);
  vi.mocked(useDepartamentosDeBancos).mockImplementation((() => ({
    data: [{ id: "d1", nombre: "Operaciones", activo: true, orden: 0 }],
    isLoading: false,
    isError: false,
  })) as unknown as typeof useDepartamentosDeBancos);
  return render(<AuditoriaPresupuestoPanel />);
}

/** La fila de la tabla que contiene ese texto. */
function filaCon(texto: string): HTMLElement {
  const celda = screen.getByText(texto);
  const fila = celda.closest("tr");
  if (!fila) throw new Error(`«${texto}» no está en una fila`);
  return fila;
}

describe("Quién tocó el presupuesto", () => {
  beforeEach(() => vi.clearAllMocks());

  it("no confunde «no se registró» con «no había presupuesto»", () => {
    dibujar([VIEJO, ALTA]);

    // El evento viejo dice que el dato no existe, no que el monto era cero ni que no había nada.
    const viejo = filaCon("2026-10-06 14:22");
    expect(within(viejo).getByText("no se registró")).toBeInTheDocument();
    expect(within(viejo).queryByText("sin monto")).not.toBeInTheDocument();

    // Y el alta —que SÍ registró el valor anterior— dice lo contrario: no había nada.
    const alta = filaCon("2026-12-15 10:30");
    expect(within(alta).getByText("sin monto")).toBeInTheDocument();
    expect(within(alta).queryByText("no se registró")).not.toBeInTheDocument();
  });

  it("explica una sola vez por qué faltan los montos anteriores viejos", () => {
    dibujar([VIEJO, ALTA]);
    expect(screen.getByText(/se empezó a guardar el 15 de diciembre de 2026/)).toBeInTheDocument();
  });

  it("no da la explicación cuando todos los movimientos sí registraron el valor anterior", () => {
    dibujar([ALTA]);
    expect(screen.queryByText(/se empezó a guardar el 15 de diciembre/)).not.toBeInTheDocument();
  });

  it("muestra de cuánto a cuánto cambió el monto", () => {
    dibujar([mov({})]);
    const fila = filaCon("2026-12-15 10:30");
    expect(within(fila).getByText(/1.000.000/)).toBeInTheDocument();
    expect(within(fila).getByText(/700.000/)).toBeInTheDocument();
    expect(within(fila).getByText("Reemplazado")).toBeInTheDocument();
  });

  it("un borrado deja constancia de cuánto era y no inventa un monto nuevo", () => {
    dibujar([
      mov({
        accion: "BORRAR_PRESUPUESTO",
        movimiento: "Borrado",
        monto_anterior: "750000.00",
        monto_nuevo: "",
      }),
    ]);
    const fila = filaCon("Borrado");
    expect(within(fila).getByText(/750.000/)).toBeInTheDocument();
    expect(within(fila).getByText("—")).toBeInTheDocument();
  });

  it("sin movimientos lo dice sin sugerir que algo falló", () => {
    dibujar([]);
    expect(
      screen.getByText(/Todavía nadie ha cargado ni cambiado un presupuesto/),
    ).toBeInTheDocument();
  });
});
