/**
 * La previsualización de la importación avisa de las PERSONAS que va a crear (23-dic-2026).
 *
 * El tipo de esta pantalla dice, textual: «El reporte que se muestra ANTES de confirmar: nada
 * entra en silencio». Pero gestores y vendedores sí entraban: el servidor los mandaba desde la
 * mig 0131 y la 0148, y la pantalla solo pintaba sedes y asociaciones. Con un maestro completo
 * eso significa crear decenas de personas en el catálogo sin que nadie las vea pasar.
 */

import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { avisoDePersonas, resumirNombres } from "./ImportarCxcPage";

describe("Las personas nuevas del archivo", () => {
  it("dice cuántos vendedores se van a crear y nombra a los primeros", () => {
    render(avisoDePersonas([], ["ANA SOTO", "BEATRIZ MORA", "CARLOS RUIZ", "DIANA VEGA"]));
    expect(screen.getByText(/4 vendedores/)).toBeInTheDocument();
    expect(screen.getByText(/ANA SOTO, BEATRIZ MORA, CARLOS RUIZ y 1 más/)).toBeInTheDocument();
  });

  it("con pocos nombres los dice todos", () => {
    expect(resumirNombres(["ANA", "BEA"])).toBe("ANA, BEA");
  });

  it("con muchos resume, para que cuarenta nombres no tapen el reporte", () => {
    const muchos = Array.from({ length: 40 }, (_, i) => `VENDEDOR ${i + 1}`);
    const r = resumirNombres(muchos);
    expect(r).toContain("y 37 más");
    expect(r).not.toContain("VENDEDOR 10");
  });

  it("distingue el singular, que es el caso de una carga pequeña", () => {
    render(avisoDePersonas([], ["ANA SOTO"]));
    expect(screen.getByText(/1 vendedor \(/)).toBeInTheDocument();
    expect(screen.queryByText(/vendedores/)).not.toBeInTheDocument();
  });

  it("no dibuja nada cuando el archivo no trae personas nuevas", () => {
    const { container } = render(<>{avisoDePersonas([], [])}</>);
    expect(container.textContent).toBe("");
  });

  it("muestra gestores y vendedores juntos cuando vienen los dos", () => {
    render(avisoDePersonas(["TATIANA YESCAS"], ["ANA SOTO"]));
    expect(screen.getByText(/1 gestor \(/)).toBeInTheDocument();
    expect(screen.getByText(/1 vendedor \(/)).toBeInTheDocument();
  });
});
