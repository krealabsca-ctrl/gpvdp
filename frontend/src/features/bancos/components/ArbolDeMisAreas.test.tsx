import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";

/**
 * EL ÁRBOL DE «MI PRESUPUESTO»: lo que tiene que seguir siendo cierto.
 *
 * Las tres primeras pruebas cubren el pedido del usuario (16-dic-2026): ver las áreas juntas
 * —hasta ahora había que elegir UNA en un desplegable— y bajar a las partidas solo donde
 * interesa, sin pedirlas antes de que alguien las mire.
 *
 * La cuarta cubre algo que apareció al verificar en pantalla y que NO se habría visto en una
 * prueba escrita de antemano: el área Operaciones muestra ₡48 115 442,42 gastados contra
 * ₡5 000 000 de presupuesto y un consumo de 737 %. Esa división da 962 %, no 737. El 737 está
 * bien —el presupuesto está cargado en un solo mes y el consumo compara solo contra ese mes—,
 * pero la fila mezclaba dos reglas sin decirlo. El aviso es lo que las separa.
 */

vi.mock("@/features/bancos/hooks", () => ({ useMisPartidasDeArea: vi.fn() }));

import { useMisPartidasDeArea } from "@/features/bancos/hooks";
import { ArbolDeMisAreas } from "./ArbolDeMisAreas";
import type { FilaControl, GastoPartidaDimension } from "@/api/bancos";

function area(over: Partial<FilaControl>): FilaControl {
  return {
    departamento_id: "d1",
    departamento: "Finanzas",
    gerencia_id: "",
    gerencia: "",
    presupuesto: "",
    meses_con_presupuesto: 0,
    gasto_comparable: "",
    meses_sin_presupuesto: 0,
    gasto_sin_presupuesto: "0.00",
    gasto: "119414681.08",
    movs: 239,
    disponible: "",
    consumido_pct: "",
    estado: "SIN_PRESUPUESTO",
    ...over,
  } as FilaControl;
}

function partida(over: Partial<GastoPartidaDimension>): GastoPartidaDimension {
  return {
    clasificacion_id: "c1",
    concepto: "Gastos",
    clasificacion: "Planilla",
    movs: 128,
    gasto: "68950979.01",
    origen: "PARTIDA",
    origen_legible: "heredado de la partida",
    subpresupuesto: "",
    disponible: "",
    consumido_pct: "",
    estado: "SIN_PRESUPUESTO",
    partida_departamento_id: "",
    partida_sede_id: "",
    meses: [],
    mes_pico: "",
    ...over,
  } as GastoPartidaDimension;
}

function conPartidas(filas: GastoPartidaDimension[], isLoading = false) {
  vi.mocked(useMisPartidasDeArea).mockReturnValue({
    isLoading,
    isError: false,
    data: filas,
  } as unknown as ReturnType<typeof useMisPartidasDeArea>);
}

function dibujar(filas: FilaControl[]) {
  return render(<ArbolDeMisAreas filas={filas} desde="2026-01" hasta="2026-12" />);
}

describe("el árbol de mis áreas", () => {
  it("muestra TODAS mis áreas juntas, que es el pedido: antes había que elegir una", () => {
    conPartidas([]);
    dibujar([
      area({ departamento_id: "d1", departamento: "Finanzas" }),
      area({ departamento_id: "d2", departamento: "Logística" }),
      area({ departamento_id: "d3", departamento: "Mercadeo" }),
    ]);
    expect(screen.getByText("Finanzas")).toBeInTheDocument();
    expect(screen.getByText("Logística")).toBeInTheDocument();
    expect(screen.getByText("Mercadeo")).toBeInTheDocument();
  });

  it("NO pide las partidas de un área hasta que alguien la abre", () => {
    conPartidas([partida({})]);
    dibujar([
      area({ departamento_id: "d1", departamento: "Finanzas" }),
      area({ departamento_id: "d2", departamento: "Logística" }),
    ]);
    // Con varias áreas todas arrancan cerradas: el hook se llama deshabilitado (área vacía).
    expect(screen.queryByText("Planilla")).not.toBeInTheDocument();

    fireEvent.click(screen.getByText("Finanzas"));
    expect(screen.getByText("Planilla")).toBeInTheDocument();
    // Y se pidió la del área que se abrió, no la otra.
    expect(vi.mocked(useMisPartidasDeArea)).toHaveBeenCalledWith("2026-01", "2026-12", "d1", undefined);
  });

  it("con UNA sola área se abre sola: un clic para ver lo único que hay es gratuito", () => {
    conPartidas([partida({})]);
    dibujar([area({ departamento_id: "d1", departamento: "Finanzas" })]);
    expect(screen.getByText("Planilla")).toBeInTheDocument();
  });

  it("avisa cuando el consumo mira menos meses que el gasto, o el 737 % parece un error", () => {
    conPartidas([]);
    dibujar([
      area({
        departamento: "Operaciones",
        presupuesto: "5000000.00",
        meses_con_presupuesto: 1,
        gasto: "48115442.42",
        gasto_comparable: "36871034.60",
        meses_sin_presupuesto: 1,
        gasto_sin_presupuesto: "11244407.82",
        consumido_pct: "737.4",
        estado: "EXCEDIDO",
      }),
    ]);
    expect(screen.getByText(/deja fuera/)).toHaveTextContent("1 mes sin presupuesto");
    expect(screen.getByText("737 %")).toBeInTheDocument();
  });

  it("el disponible en contra conserva su signo y no se parte en dos líneas", () => {
    // Visto en pantalla el 16-dic-2026: la celda de 136 px envolvía el «−» a la línea de arriba,
    // así que un área pasada 737 % parecía tener ₡31,8 M disponibles. El signo es parte del número.
    conPartidas([]);
    const { container } = dibujar([
      area({
        departamento: "Operaciones",
        presupuesto: "5000000.00",
        disponible: "-31871034.60",
        consumido_pct: "737.4",
        estado: "EXCEDIDO",
      }),
    ]);
    const celda = [...container.querySelectorAll("span")].find((e) =>
      /31.?871.?034/.test(e.textContent ?? ""),
    );
    expect(celda).toBeDefined();
    expect(celda!.textContent).toMatch(/^-/);
    expect(celda!.className).toContain("whitespace-nowrap");
    expect(celda!.className).toContain("text-negativo");
  });

  it("sin presupuesto no inventa un consumo: el guion dice que no hay contra qué comparar", () => {
    conPartidas([]);
    dibujar([area({ presupuesto: "", consumido_pct: "", gasto_sin_presupuesto: "0.00" })]);
    expect(screen.queryByText(/deja fuera/)).not.toBeInTheDocument();
    expect(screen.queryByText(/%/)).not.toBeInTheDocument();
  });

  it("agrupa por concepto, y con un solo concepto no cobra el clic del medio", () => {
    conPartidas([
      partida({ clasificacion_id: "c1", concepto: "Gastos", clasificacion: "Planilla" }),
      partida({ clasificacion_id: "c2", concepto: "Gastos", clasificacion: "CCSS" }),
    ]);
    dibujar([area({ departamento_id: "d1" })]);
    // Un solo concepto: las partidas se ven directo, sin una fila «Gastos» que abrir.
    expect(screen.getByText("Planilla")).toBeInTheDocument();
    expect(screen.getByText("CCSS")).toBeInTheDocument();
    expect(screen.queryByText("Gastos")).not.toBeInTheDocument();
  });

  it("con DOS conceptos sí aparece el nivel del medio, y agrupa debajo", () => {
    conPartidas([
      partida({ clasificacion_id: "c1", concepto: "Gastos", clasificacion: "Planilla" }),
      partida({ clasificacion_id: "c2", concepto: "Ingresos", clasificacion: "Datáfonos" }),
    ]);
    dibujar([area({ departamento_id: "d1" })]);
    expect(screen.getByText("Gastos")).toBeInTheDocument();
    expect(screen.getByText("Ingresos")).toBeInTheDocument();
    expect(screen.getByText("Planilla")).toBeInTheDocument();
  });
});
