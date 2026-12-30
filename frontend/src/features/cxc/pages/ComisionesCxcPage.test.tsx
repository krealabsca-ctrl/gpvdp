import { describe, expect, it, vi, beforeEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

import { ComisionesCxcPage } from "./ComisionesCxcPage";

const cargar = vi.fn();
const comVend = vi.fn();
const comGest = vi.fn();
const bajarVend = vi.fn();
const bajarGest = vi.fn();

vi.mock("@/api/cxc", () => ({
  configCxcApi: { cargar: () => cargar() },
  cxcApi: {
    comisionesVendedoresRango: (d: string, h: string) => comVend(d, h),
    comisionesGestores: (d: string, h: string) => comGest(d, h),
    descargarComisionesVendedores: (d: string, h: string) => bajarVend(d, h),
    descargarComisionesGestores: (d: string, h: string) => bajarGest(d, h),
  },
}));
vi.mock("@/features/bancos/useEmpresaId", () => ({ useEmpresaId: () => "e1" }));

const VEND = {
  desde: "2026-12-16", hasta: "2026-12-31",
  vendedores: [
    { vendedor_id: "v1", nombre: "ANA", participacion_pct: "50", cuotas_reconocidas: 4,
      de_donde_sale: "categoría", entro: "100000", reconocible: "100000",
      descontado: "3000", le_toca: "48500", le_toca_cierto: "48500", por_revisar: "0" },
  ],
  total_entro: "100000", total_reconocible: "100000", total_descontado: "3000",
  total_le_toca: "48500", total_cierto: "48500", total_por_revisar: "0",
  desde_cuando_hay_cobros: "2026-01-01",
};
const GEST = {
  desde: "2026-12-16", hasta: "2026-12-31", pct: "3",
  gestores: [
    { gestor_id: "g1", nombre: "LUIS", contratos: 1200, cobros: 80,
      recuperado: "2000000", del_vencido: "1500000", pct: "3", le_toca: "60000" },
  ],
  total_recuperado: "2000000", total_del_vencido: "1500000", total_le_toca: "60000",
  sin_gestor: "0",
};

function montar() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>
        <ComisionesCxcPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  cargar.mockResolvedValue({
    parametros: [{ clave: "DIAS_PAGO_COMISION", valor: "8,22", descripcion: "", actualizado_en: "",
      actualizado_por: "", editable: true, leido_por: "" }],
    tramos: [], formas_pago: [], sedes: [], usuarios: [],
  });
  comVend.mockResolvedValue(VEND);
  comGest.mockResolvedValue(GEST);
  bajarVend.mockResolvedValue(new Blob(["x"]));
  bajarGest.mockResolvedValue(new Blob(["x"]));
});

describe("El cuadro de comisiones", () => {
  it("una empresa que paga el 8 y el 22 ve quincenas, no meses", async () => {
    // El mes no sirve como unidad donde hay dos planillas por mes.
    montar();
    // Seis botones: dos quincenas por cada uno de los tres meses que se ofrecen.
    expect(await screen.findAllByText(/quincena de/i)).toHaveLength(6);
    expect(screen.getByText(/paga comisiones el 8,22/i)).toBeInTheDocument();
  });

  it("muestra a cada vendedor con lo que le toca", async () => {
    montar();
    expect(await screen.findByText("ANA")).toBeInTheDocument();
    expect(screen.getAllByText((s) => /48\D?500/.test(s)).length).toBeGreaterThan(0);
  });

  it("muestra a cada gestor con lo que recuperó y lo que le toca", async () => {
    montar();
    expect(await screen.findByText("LUIS")).toBeInTheDocument();
    expect(screen.getAllByText((s) => /60\D?000/.test(s)).length).toBeGreaterThan(0);
  });

  it("sin porcentaje declarado avisa y no inventa cifras", async () => {
    // Una planilla que muestra ceros sin explicar por qué se lee como «nadie cobró nada».
    comGest.mockResolvedValue({ ...GEST, pct: "", total_le_toca: "0",
      gestores: [{ ...GEST.gestores[0], pct: "", le_toca: "0" }] });
    montar();
    expect(await screen.findByText(/No hay un porcentaje declarado/i)).toBeInTheDocument();
    // La columna muestra una raya, no un cero que parezca una cifra calculada.
    expect(screen.getAllByText("—").length).toBeGreaterThan(0);
  });

  it("la plata sin gestor se dice y queda fuera del total", async () => {
    // Si se callara, quien cuadre contra caja no entendería por qué la suma no da.
    comGest.mockResolvedValue({ ...GEST, sin_gestor: "450000" });
    montar();
    expect(await screen.findByText(/en contratos sin gestor asignado/i)).toBeInTheDocument();
  });

  it("avisa que mide por la cartera de hoy", async () => {
    // El sistema no guarda quién tenía cada contrato en cada fecha: callarlo sería lo grave.
    montar();
    expect(await screen.findByText(/no guarda quién la tenía en cada fecha/i)).toBeInTheDocument();
  });

  it("cambiar de quincena vuelve a pedir ambos cuadros con el rango nuevo", async () => {
    montar();
    await screen.findByText("ANA");
    // La primera quincena del mes en curso: hay una por cada mes ofrecido.
    const quincenas = screen.getAllByRole("button", { name: /1\.ª quincena/i });
    fireEvent.click(quincenas[0]!);
    await waitFor(() => {
      const ultima = comGest.mock.calls[comGest.mock.calls.length - 1];
      expect(ultima?.[1]).toMatch(/-15$/);
    });
  });

  it("descarga el archivo del rango que se está viendo", async () => {
    // Bajar un archivo de otro rango que el de la pantalla pagaría el período equivocado.
    globalThis.URL.createObjectURL = vi.fn(() => "blob:x");
    globalThis.URL.revokeObjectURL = vi.fn();
    montar();
    await screen.findByText("LUIS");
    const botones = screen.getAllByRole("button", { name: "Descargar" });
    fireEvent.click(botones[1]!);
    await waitFor(() => expect(bajarGest).toHaveBeenCalledWith("2026-12-16", "2026-12-31"));
  });
});
