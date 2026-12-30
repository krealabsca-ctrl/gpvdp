import { describe, expect, it } from "vitest";
import { alternar, laPaginaEstaMarcada, marcarLaPagina, quitarLaPagina } from "./seleccionContratos";

describe("Marcar contratos para asignarlos", () => {
  it("alternar marca y desmarca", () => {
    expect(alternar([], "CO1")).toEqual(["CO1"]);
    expect(alternar(["CO1", "CO2"], "CO1")).toEqual(["CO2"]);
  });

  it("marcar la página no repite ni pierde lo de otras páginas", () => {
    expect(marcarLaPagina(["CO9"], ["CO1", "CO9"])).toEqual(["CO9", "CO1"]);
  });

  it("quitar la página deja intacto lo demás", () => {
    expect(quitarLaPagina(["CO9", "CO1"], ["CO1"])).toEqual(["CO9"]);
  });

  it("la casilla del encabezado solo se activa si están todos", () => {
    expect(laPaginaEstaMarcada(["CO1", "CO2"], ["CO1", "CO2"])).toBe(true);
    expect(laPaginaEstaMarcada(["CO1"], ["CO1", "CO2"])).toBe(false);
  });

  it("una página vacía no cuenta como marcada", () => {
    // Si devolviera true, la casilla saldría activa sin que haya nada seleccionado.
    expect(laPaginaEstaMarcada([], [])).toBe(false);
  });
});
