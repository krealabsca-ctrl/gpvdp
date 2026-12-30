import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

import { DetalleDeComision } from "./DetalleDeComision";

const detalle = vi.fn();
const bajar = vi.fn();

vi.mock("@/api/cxc", () => ({
  cxcApi: {
    comisionDetallada: (v: string, d: string, h: string) => detalle(v, d, h),
    descargarComisionDetallada: (v: string, d: string, h: string) => bajar(v, d, h),
  },
}));
vi.mock("@/features/bancos/useEmpresaId", () => ({ useEmpresaId: () => "e1" }));

// Las tres situaciones, con las cifras reales del caso de Karla Arce en diciembre.
const DATOS = {
  vendedor_id: "v1",
  nombre: "KARLA DE LOS ANGELES ARCE BENAVIDES",
  desde: "2026-12-01", hasta: "2026-12-31",
  participacion_pct: "50", cuotas_reconocidas: 4,
  filas: [
    { numero: "CO25064", cliente: "A", fecha_inicial: "2026-09-09", cuota: "8000",
      tope: "32000", ya_llevaba: "16000", entro: "16000", cuenta: "16000",
      le_toca: "8000", por_que: "VENTA_NUEVA" },
    { numero: "CO26884", cliente: "B", fecha_inicial: "2026-12-07", cuota: "5000",
      tope: "20000", ya_llevaba: "0", entro: "40000", cuenta: "20000",
      le_toca: "10000", por_que: "CRUZA_EL_TOPE" },
    { numero: "CO22622", cliente: "C", fecha_inicial: "2026-05-12", cuota: "5000",
      tope: "20000", ya_llevaba: "20000", entro: "140000", cuenta: "0",
      le_toca: "0", por_que: "YA_ES_FLUJO" },
  ],
  total_entro: "1935000", total_cuenta: "584500", total_le_toca: "292250",
  total_flujo: "1350500",
};

function montar() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <DetalleDeComision vendedorId="v1" desde="2026-12-01" hasta="2026-12-31" onCerrar={() => {}} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  detalle.mockResolvedValue(DATOS);
  bajar.mockResolvedValue(new Blob(["x"]));
});

describe("De dónde sale la comisión", () => {
  it("contesta las tres cifras: lo que entró, lo que cuenta y lo que ya es flujo", async () => {
    // La tercera es la que se vino a buscar: por qué de ₡1,9 M solo comisionan ₡584.500.
    montar();
    expect(await screen.findByText(/Entró en el período/i)).toBeInTheDocument();
    expect(screen.getByText((s) => /1\D?935\D?000/.test(s))).toBeInTheDocument();
    expect(screen.getByText((s) => /584\D?500/.test(s))).toBeInTheDocument();
    expect(screen.getByText((s) => /1\D?350\D?500/.test(s))).toBeInTheDocument();
  });

  it("cada contrato dice por qué cuenta o por qué no", async () => {
    montar();
    expect(await screen.findByText("Venta nueva")).toBeInTheDocument();
    expect(screen.getByText("Cruza el tope")).toBeInTheDocument();
  });

  it("los que ya son flujo vienen ocultos y se pueden mostrar", async () => {
    // Son la mayoría de las filas (189 de 295 en el caso medido) y empujan fuera de pantalla
    // justo lo que se vino a revisar.
    montar();
    await screen.findByText("CO25064");
    expect(screen.queryByText("CO22622")).not.toBeInTheDocument();

    fireEvent.click(screen.getByText(/Ver también el 1 contrato|Ver también los/i));
    expect(await screen.findByText("CO22622")).toBeInTheDocument();
    expect(screen.getByText("Ya es flujo")).toBeInTheDocument();
  });

  it("el que cruza el tope muestra que entró más de lo que cuenta", async () => {
    // CO26884 pagó ₡40.000 de golpe en una venta nueva: solo ₡20.000 comisionan.
    montar();
    const fila = (await screen.findByText("CO26884")).closest("tr");
    expect(fila?.textContent).toMatch(/40\D?000/);
    expect(fila?.textContent).toMatch(/20\D?000/);
  });

  it("descarga el archivo del vendedor y del rango que se está viendo", async () => {
    globalThis.URL.createObjectURL = vi.fn(() => "blob:x");
    globalThis.URL.revokeObjectURL = vi.fn();
    montar();
    await screen.findByText("CO25064");
    fireEvent.click(screen.getByRole("button", { name: "Descargar" }));
    await waitFor(() => expect(bajar).toHaveBeenCalledWith("v1", "2026-12-01", "2026-12-31"));
  });

  it("dice la regla con la que se calculó, no solo el resultado", async () => {
    // Sin la regla a la vista, la cifra hay que creérsela.
    montar();
    expect(await screen.findByText(/50 % de las primeras 4 cuotas/i)).toBeInTheDocument();
  });
});
