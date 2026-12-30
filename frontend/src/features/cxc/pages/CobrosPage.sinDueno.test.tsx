import { describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";

/**
 * POR QUÉ EL DINERO QUE ENTRÓ NO TIENE DUEÑO.
 *
 * La bandeja de «sin identificar» ya listaba los 660 cobros y ya decía, en cada uno, «no está
 * en la cartera». Lo que no decía era el conjunto ni el porqué, y eso convierte la bandeja en
 * una trampa: son 273 casos, no 660, y NINGUNO se puede identificar desde ahí porque el
 * contrato al que habría que enlazarlo no existe en el sistema.
 *
 * La causa la planteó la Jefatura —«contratos que se inactivaron, y en los nuevos listados no
 * aparecieron debido a eso»— y la evidencia la sostiene: el archivo maestro es una foto del
 * presente, así que un contrato cancelado ya no sale, pero sus pagos sí llegan.
 */

const diagMock = vi.fn();
vi.mock("@/features/cxc/hooks", () => ({
  useCatalogosCxc: () => ({ data: { asociaciones: [] } }),
  useCobros: () => ({ isPending: false, isError: false, isFetching: false, data: {
    items: [], total: 0, page: 1, page_size: 50,
    resumen: { cobros: 0, monto: "0", aplicado: "0", saldo_a_favor: "0", sin_identificar: 0, reversados: 0 },
  } }),
  useDiagnosticoSinIdentificar: () => diagMock(),
  useIdentificarCobro: () => ({ mutate: vi.fn(), isPending: false }),
  useReversarCobro: () => ({ mutate: vi.fn(), isPending: false }),
}));
vi.mock("@/features/auth/permisos", () => ({ useTienePermiso: () => () => true }));

import { ToastProvider } from "@/components/ui";
import { CobrosPage } from "./CobrosPage";

const DIAGNOSTICO = {
  cobros: 660,
  monto: "5411960.00",
  contratos: 273,
  con_vecinos_vivos: 183,
  series: [
    { prefijo: "CO", contratos: 14070, desde: "8137", hasta: "27074" },
    { prefijo: "OP-", contratos: 368, desde: "336", hasta: "9201" },
  ],
  grupos: [
    { causa: "SALIO_DE_LA_CARTERA", etiqueta: "El contrato salió de la cartera",
      contratos: 271, cobros: 624, monto: "3691960.00" },
    { causa: "SIN_NUMERO", etiqueta: "El archivo no trajo el número de contrato",
      contratos: 1, cobros: 25, monto: "1665000.00" },
  ],
  lista: [
    { numero: "CO13199", cobros: 8, monto: "100000.00", desde: "2026-01-01", hasta: "2026-07-14",
      causa: "SALIO_DE_LA_CARTERA", vecinos_vivos: true, canal: "Débito Automático", asociacion: "" },
    { numero: "", cobros: 25, monto: "1665000.00", desde: "2026-01-12", hasta: "2026-10-10",
      causa: "SIN_NUMERO", vecinos_vivos: false,
      canal: "Descuento por Asociación Solidarista", asociacion: "COOPELESCA" },
  ],
};

function montar(data: unknown = DIAGNOSTICO) {
  diagMock.mockReturnValue({ isPending: false, isError: false, data });
  render(
    <MemoryRouter>
      <ToastProvider>
        <CobrosPage />
      </ToastProvider>
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole("tab", { name: /sin identificar/i }));
}

describe("Por qué el dinero sin identificar no tiene dueño", () => {
  it("dice que 660 cobros son 273 casos, no 660 problemas", () => {
    // El número que cambia el trabajo: nadie revisa 660 líneas de una en una, y verlas
    // agrupadas por contrato es lo que hace la bandeja abordable.
    montar();
    expect(screen.getByText(/660 cobros son/)).toBeInTheDocument();
    expect(screen.getAllByText(/273/).length).toBeGreaterThan(0);
    expect(screen.getByText(/El contrato salió de la cartera/)).toBeInTheDocument();
  });

  it("separa el que no trae número de los que salieron de la cartera", () => {
    // Son problemas distintos con soluciones distintas: uno se resuelve pidiendo los contratos
    // inactivos, el otro pidiendo el número que faltó. Mezclarlos manda a buscar al lugar
    // equivocado, y en Coopeprofa el segundo se lleva ₡1.665.000 de los ₡5.411.960.
    montar();
    expect(screen.getByText(/El archivo no trajo el número de contrato/)).toBeInTheDocument();
  });

  it("muestra la evidencia, no solo la conjetura", () => {
    // 183 números caen entre dos contratos vivos: son huecos en una numeración continua. Eso
    // es lo que convierte «probablemente se inactivaron» en un hecho verificable, y por eso
    // la pantalla también dice entre qué números va la cartera.
    montar();
    expect(screen.getByText(/183/)).toBeInTheDocument();
    expect(screen.getByText(/8137/)).toBeInTheDocument();
  });

  it("avisa que desde acá no se pueden identificar", () => {
    // LO MÁS IMPORTANTE. Sin esta frase el operador abre la bandeja, intenta identificar uno
    // por uno y fracasa las 660 veces: el contrato no está en el sistema.
    montar();
    expect(screen.getByText(/no se identifican desde acá/i)).toBeInTheDocument();
  });

  it("no dibuja nada cuando no hay dinero sin dueño", () => {
    // Una cartera sana no debe mostrar una sección vacía que parezca un problema.
    montar({ ...DIAGNOSTICO, contratos: 0, cobros: 0, grupos: [], lista: [] });
    expect(screen.queryByText(/Por qué no tienen dueño/)).not.toBeInTheDocument();
  });

  it("la lista se abre y se puede descargar", () => {
    // Llevarla al origen es la ÚNICA acción posible con estos cobros, así que el botón vive
    // junto a la lista y no escondido en otra pantalla.
    montar();
    fireEvent.click(screen.getByText(/Ver los 273 casos/));
    expect(screen.getByText("CO13199")).toBeInTheDocument();
    expect(screen.getByText(/Descargar la lista/)).toBeInTheDocument();
    // El que no trae número se dibuja como tal, no como un contrato llamado «».
    expect(screen.getByText("(sin número)")).toBeInTheDocument();
  });
});
