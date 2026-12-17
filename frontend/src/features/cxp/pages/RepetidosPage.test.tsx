import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";

/**
 * La pantalla de facturas repetidas.
 *
 * LO QUE SE PRUEBA ACÁ es que la pantalla NO presente una coincidencia como si fuera un hallazgo.
 * Es el riesgo de esta pantalla entera: de los 137 grupos reales, 53 son de proveedores que
 * facturan por tarifa fija y repiten por diseño. Si los cuatro se dibujan igual, quien revisa
 * aprende a ignorar la pantalla y el grupo de ₡30,8 M que SÍ importa pasa de largo con el resto.
 *
 * El cálculo del orden está probado en el servidor; lo que se prueba acá es el último tramo: que
 * lo que llega ordenado se LEA ordenado, y que la diferencia entre hecho y sospecha se vea.
 */

vi.mock("@/features/bancos/useEmpresaId", () => ({ useEmpresaId: () => "e1" }));

import { cxpApi, type GrupoRepetido } from "@/api/cxp";
import { ToastProvider } from "@/components/ui";
import { RepetidosPage } from "@/features/cxp/pages/RepetidosPage";

vi.mock("@/api/cxp", async (original) => {
  const mod = await original<typeof import("@/api/cxp")>();
  return {
    ...mod,
    cxpApi: {
      ...mod.cxpApi,
      repetidos: vi.fn(),
      anularRepetida: vi.fn(),
      marcarRepetidoRevisado: vi.fn(),
    },
  };
});

function pintar() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <MemoryRouter>
      <QueryClientProvider client={qc}>
        <ToastProvider>
          <RepetidosPage />
        </ToastProvider>
      </QueryClientProvider>
    </MemoryRouter>,
  );
}

/** El caso real: SANCHEZ GOMEZ, dos facturas de ₡30.815.004,74 y la nota del mismo día. */
const CON_NOTA: GrupoRepetido = {
  proveedor_id: "p1",
  proveedor: "SANCHEZ GOMEZ INGENIERIA S.A.",
  total: "30815004.74",
  moneda: "CRC",
  fecha_emision: "2026-07-14",
  clase: 1,
  nota_credito: "00100001030000000106",
  nota_credito_id: "nc1",
  de_mas: "30815004.74",
  documentos: [
    { id: "d1", consecutivo: "00100001010000000872", estado: "RECIBIDO", descripcion: "", bloqueado_para_pago: false },
    { id: "d2", consecutivo: "00100001010000000873", estado: "RECIBIDO", descripcion: "", bloqueado_para_pago: false },
  ],
};

/** El otro caso real: ROCA ETERNA, tarifa fija, un servicio por factura. */
const TARIFA_FIJA: GrupoRepetido = {
  proveedor_id: "p2",
  proveedor: "FUNERALES ROCA ETERNA",
  total: "118650.00",
  moneda: "CRC",
  fecha_emision: "2026-01-02",
  clase: 4,
  de_mas: "118650.00",
  documentos: [
    { id: "d3", consecutivo: "00100001010000001193", estado: "RECIBIDO", descripcion: "", bloqueado_para_pago: false },
    { id: "d4", consecutivo: "00100001010000001194", estado: "RECIBIDO", descripcion: "", bloqueado_para_pago: false },
  ],
};

describe("Facturas repetidas", () => {
  it("separa lo que el proveedor reconoció de lo que solo coincide", async () => {
    // Las dos cifras del encabezado tienen que ser distintas y estar las dos. La grande sola
    // engaña: dice ₡30,9 M «de más» cuando solo ₡30,8 M tienen un hecho detrás.
    vi.mocked(cxpApi.repetidos).mockResolvedValue([CON_NOTA, TARIFA_FIJA]);
    pintar();
    await screen.findByText("SANCHEZ GOMEZ INGENIERIA S.A.");
    expect(screen.getByText("Con nota de crédito del proveedor")).toBeInTheDocument();
    expect(screen.getByText(/1 grupos · es lo único con un hecho detrás/)).toBeInTheDocument();
  });

  it("al de tarifa fija NO lo presenta como un error", async () => {
    // Es el corazón del diseño: 53 de los 137 grupos reales son de proveedores así. Decirle
    // «repetida» a lo que es la forma normal de facturar de alguien es lo que vacía la pantalla
    // de sentido.
    vi.mocked(cxpApi.repetidos).mockResolvedValue([TARIFA_FIJA]);
    pintar();
    await screen.findByText("FUNERALES ROCA ETERNA");
    expect(screen.getByText(/Este proveedor factura por tarifa fija/)).toBeInTheDocument();
    expect(screen.queryByText(/Tiene nota de crédito/)).not.toBeInTheDocument();
  });

  it("cuando hay nota de crédito ofrece aplicarla en vez de anular", async () => {
    // Aplicar la nota salda la factura sin anular nada, y deja al proveedor cobrando lo que sí
    // entregó. Si la pantalla no lo dice, el único camino visible es el destructivo.
    vi.mocked(cxpApi.repetidos).mockResolvedValue([CON_NOTA]);
    pintar();
    await userEvent.click(await screen.findByText("SANCHEZ GOMEZ INGENIERIA S.A."));
    expect(screen.getByText(/Nota de crédito 00100001030000000106/)).toBeInTheDocument();
    expect(screen.getByText(/queda saldada, sin anular nada/)).toBeInTheDocument();
  });

  it("el motivo que se escribe viaja con la anulación", async () => {
    // El motivo queda EN el expediente. Si la pantalla no lo manda, el campo es decorativo y
    // dentro de un mes nadie sabe por qué esa factura está anulada.
    vi.mocked(cxpApi.repetidos).mockResolvedValue([CON_NOTA]);
    vi.mocked(cxpApi.anularRepetida).mockResolvedValue({});
    pintar();
    await userEvent.click(await screen.findByText("SANCHEZ GOMEZ INGENIERIA S.A."));
    await userEvent.type(screen.getByLabelText(/Por qué/), "se queda la 872");
    const botones = screen.getAllByRole("button", { name: "Anular esta" });
    await userEvent.click(botones[1]!);
    await waitFor(() => expect(cxpApi.anularRepetida).toHaveBeenCalled());
    const [grupo, docId, nota] = vi.mocked(cxpApi.anularRepetida).mock.calls[0]!;
    expect(grupo).toEqual({
      proveedor_id: "p1",
      total: "30815004.74",
      moneda: "CRC",
      fecha_emision: "2026-07-14",
    });
    expect(docId).toBe("d2");
    expect(nota).toBe("se queda la 872");
  });

  it("darlo por bueno dice que vuelve si le llega otra factura", async () => {
    // Si se lee como «esconder para siempre», nadie lo usa, la lista no baja nunca y la pantalla
    // muere. Lo que lo hace seguro —que vuelve al crecer— tiene que estar escrito.
    vi.mocked(cxpApi.repetidos).mockResolvedValue([TARIFA_FIJA]);
    pintar();
    await userEvent.click(await screen.findByText("FUNERALES ROCA ETERNA"));
    expect(screen.getByText(/Vuelve solo si le llega otra factura igual/)).toBeInTheDocument();
  });

  it("sin repetidas no deja la pantalla en blanco", async () => {
    vi.mocked(cxpApi.repetidos).mockResolvedValue([]);
    pintar();
    expect(await screen.findByText(/Ninguna factura repetida/)).toBeInTheDocument();
  });
});
