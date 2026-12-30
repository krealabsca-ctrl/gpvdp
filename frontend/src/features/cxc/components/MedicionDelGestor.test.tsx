import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

/**
 * LA PANTALLA DONDE SE DECLARA CÓMO SE MIDE AL GESTOR (pedida el 23-dic-2026).
 *
 * Lo que estas pruebas cuidan no es el formulario: es que la pantalla NO invente mediciones.
 * Los siete indicadores que ofrece tienen que ser exactamente los siete que el motor lee
 * (`metasDelGestor` en el servicio). Si alguien agrega una meta acá sin agregarla allá, la
 * Jefatura la pondría y no mediría nada.
 */

const mutate = vi.fn();
vi.mock("@/features/cxc/hooks", () => ({
  useGuardarParametrosCxc: () => ({ mutate, isPending: false }),
}));

import { ToastProvider } from "@/components/ui";
import { MedicionDelGestor } from "./MedicionDelGestor";
import type { ParametroCxc } from "@/api/cxc";

/** Las siete claves que el backend lee en `metasDelGestor`, más las cuatro reglas. */
const CLAVES_DEL_MOTOR = [
  "META_RECUPERADO",
  "META_COBERTURA_GESTION",
  "META_CUMPLIMIENTO_PROMESAS",
  "META_CONTACTOS_EFECTIVOS",
  "META_PROMESAS_OBTENIDAS",
  "META_SIN_GESTIONAR",
  "META_DATOS_CORREGIDOS",
];
const REGLAS = [
  "DIAS_SIN_GESTIONAR",
  "PROMESA_TOLERANCIA_DIAS",
  "DIAS_PROMESA_VIGENTE",
  "DIAS_CONTACTO_PREVENTIVO",
];

function parametro(clave: string, valor: string): ParametroCxc {
  return {
    clave, valor, descripcion: "", actualizado_en: "", actualizado_por: "",
    editable: true, leido_por: "", nota: "",
    // Las metas y las reglas son porcentajes y días: enteros, no listas de opciones.
    tipo: "entero", opciones: null,
  };
}

const PARAMETROS = [...CLAVES_DEL_MOTOR, ...REGLAS].map((k) =>
  parametro(k, k.startsWith("META") ? "" : "30"),
);

function montar(puedeEditar = true, parametros = PARAMETROS) {
  return render(
    <ToastProvider>
      <MedicionDelGestor parametros={parametros} puedeEditar={puedeEditar} />
    </ToastProvider>,
  );
}

beforeEach(() => vi.clearAllMocks());

describe("Cómo se mide al gestor", () => {
  it("ofrece exactamente las metas que el motor lee, ni una más", () => {
    montar();
    for (const k of CLAVES_DEL_MOTOR) {
      expect(screen.getByLabelText(k)).toBeInTheDocument();
    }
    // Una meta de más sería una que la Jefatura pone y nadie mide.
    const campos = screen.getAllByRole("spinbutton");
    expect(campos).toHaveLength(CLAVES_DEL_MOTOR.length + REGLAS.length);
  });

  it("dice que una meta vacía no es una meta de cero", () => {
    montar();
    // Confundir las dos cosas haría que borrar una meta se leyera como exigir cero.
    expect(screen.getByText(/no es una meta de cero/i)).toBeInTheDocument();
  });

  it("marca como techo el único indicador donde menos es mejor", () => {
    montar();
    const techos = screen.getAllByText(/techo: menos es mejor/i);
    expect(techos).toHaveLength(1);
    // Es la cartera sin gestionar: pasarse de ese número es lo que incumple.
    expect(screen.getByText("Cartera sin gestionar")).toBeInTheDocument();
  });

  it("explica de qué se divide cada indicador", () => {
    montar();
    // El denominador es lo que se malinterpreta: «de lo vencido» no es «de su cartera».
    expect(screen.getAllByText(/Se calcula:/)).toHaveLength(CLAVES_DEL_MOTOR.length);
  });

  it("guarda solo lo que cambió", async () => {
    const user = userEvent.setup();
    montar();
    await user.type(screen.getByLabelText("META_RECUPERADO"), "60");
    await user.click(screen.getByRole("button", { name: "Guardar" }));
    expect(mutate).toHaveBeenCalledTimes(1);
    expect(mutate.mock.calls[0]?.[0]).toEqual({ META_RECUPERADO: "60" });
  });

  it("no manda nada si no se tocó nada", async () => {
    const user = userEvent.setup();
    montar();
    const boton = screen.getByRole("button", { name: "Guardar" });
    expect(boton).toBeDisabled();
    await user.click(boton);
    expect(mutate).not.toHaveBeenCalled();
  });

  it("sin permiso se puede leer la regla pero no cambiarla", () => {
    montar(false);
    // Saber cómo lo miden a uno no es lo mismo que poder cambiarlo.
    expect(screen.getByText("Cartera sin gestionar")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Guardar" })).not.toBeInTheDocument();
    expect(screen.getByLabelText("META_RECUPERADO")).toBeDisabled();
  });

  it("si una clave no existe en la empresa, lo dice en vez de fingir un campo", () => {
    montar(true, PARAMETROS.filter((p) => p.clave !== "META_SIN_GESTIONAR"));
    expect(screen.getByText("no configurable")).toBeInTheDocument();
  });
});
