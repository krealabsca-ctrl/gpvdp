import { describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

/**
 * Cambiar de dueño UN contrato (22-dic-2026). Antes solo existía el reparto en lote desde la
 * Cartera: para mover un contrato había que filtrar hasta dejarlo solo y usar el panel del lote.
 */

import { GestorDelContrato } from "./GestorDelContrato";

const gestores = [
  { id: "g1", nombre: "Tatiana Yescas", activo: true },
  { id: "g2", nombre: "Marvin Rojas", activo: true },
  { id: "g3", nombre: "Quien se fue", activo: false },
];

describe("Quién cobra el contrato", () => {
  it("enseña a quién está asignado", () => {
    render(
      <GestorDelContrato
        gestorId="g1" gestor="Tatiana Yescas" gestorOrigen="" gestores={gestores}
        puedeAsignar onAsignar={() => {}}
      />,
    );
    // El nombre sale dos veces a propósito: como texto y como opción elegida del desplegable.
    expect(screen.getAllByText("Tatiana Yescas").length).toBeGreaterThan(0);
    expect(screen.getByRole("combobox")).toHaveValue("g1");
  });

  it("dice «Sin asignar» cuando todavía no tiene dueño", () => {
    render(
      <GestorDelContrato
        gestorId="" gestor="" gestorOrigen="" gestores={gestores}
        puedeAsignar onAsignar={() => {}}
      />,
    );
    expect(screen.getAllByText("Sin asignar").length).toBeGreaterThan(0);
  });

  it("enseña el del archivo solo cuando no coincide con el asignado", () => {
    const { rerender } = render(
      <GestorDelContrato
        gestorId="g1" gestor="Tatiana Yescas" gestorOrigen="Marvin Rojas" gestores={gestores}
        puedeAsignar onAsignar={() => {}}
      />,
    );
    expect(screen.getByText(/En el archivo del origen: Marvin Rojas/)).toBeInTheDocument();

    rerender(
      <GestorDelContrato
        gestorId="g1" gestor="Tatiana Yescas" gestorOrigen="Tatiana Yescas" gestores={gestores}
        puedeAsignar onAsignar={() => {}}
      />,
    );
    expect(screen.queryByText(/En el archivo del origen/)).not.toBeInTheDocument();
  });

  it("sin permiso se ve a quién está asignado pero no se puede cambiar", () => {
    render(
      <GestorDelContrato
        gestorId="g1" gestor="Tatiana Yescas" gestorOrigen="" gestores={gestores}
        puedeAsignar={false} onAsignar={() => {}}
      />,
    );
    expect(screen.getByText("Tatiana Yescas")).toBeInTheDocument();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
  });

  it("al elegir a otro avisa con el id de esa persona", async () => {
    const onAsignar = vi.fn();
    render(
      <GestorDelContrato
        gestorId="g1" gestor="Tatiana Yescas" gestorOrigen="" gestores={gestores}
        puedeAsignar onAsignar={onAsignar}
      />,
    );
    await userEvent.selectOptions(screen.getByRole("combobox"), "g2");
    expect(onAsignar).toHaveBeenCalledWith("g2");
  });

  it("deja quitarle el dueño", async () => {
    const onAsignar = vi.fn();
    render(
      <GestorDelContrato
        gestorId="g1" gestor="Tatiana Yescas" gestorOrigen="" gestores={gestores}
        puedeAsignar onAsignar={onAsignar}
      />,
    );
    await userEvent.selectOptions(screen.getByRole("combobox"), "");
    expect(onAsignar).toHaveBeenCalledWith("");
  });

  it("un inactivo que ya tiene el contrato sigue en la lista", () => {
    // Si desapareciera, el desplegable mostraría otro nombre y parecería que el contrato
    // cambió de manos solo.
    render(
      <GestorDelContrato
        gestorId="g3" gestor="Quien se fue" gestorOrigen="" gestores={gestores}
        puedeAsignar onAsignar={() => {}}
      />,
    );
    expect(screen.getByRole("option", { name: /Quien se fue \(inactivo\)/ })).toBeInTheDocument();
  });

  it("un inactivo que NO tiene el contrato no se ofrece", () => {
    render(
      <GestorDelContrato
        gestorId="g1" gestor="Tatiana Yescas" gestorOrigen="" gestores={gestores}
        puedeAsignar onAsignar={() => {}}
      />,
    );
    expect(screen.queryByRole("option", { name: /Quien se fue/ })).not.toBeInTheDocument();
  });
});
