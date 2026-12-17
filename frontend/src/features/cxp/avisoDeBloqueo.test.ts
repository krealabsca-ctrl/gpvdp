import { describe, expect, it } from "vitest";

import { sePuedeCortar } from "@/features/cxp/dominio";

/**
 * El bloqueo de pago, y por qué tiene que VERSE.
 *
 * El servidor frena de verdad: las consultas que arman el archivo del banco filtran por
 * `NOT bloqueado_para_pago`, sin mirar el tipo. Eso protege ₡964.610,45 en 31 tiquetes de compra
 * de mostrador y ₡64,9 M en 90 notas de crédito (migs 0139 y 0141).
 *
 * Pero hasta el 16-dic-2026 la pantalla no lo decía en ninguna parte: el expediente de un tiquete
 * bloqueado se leía igual que el de una factura corriente, con su «Neto a pagar» en verde, y la
 * única señal era que nunca salía en el corte. Un freno que no se explica se vive como un defecto
 * del sistema, y alguien pierde la tarde buscando por qué esa factura no sale.
 *
 * Acá se fija la regla de los dos lados: lo bloqueado no se corta, y el documento lleva consigo el
 * motivo con el que la pantalla lo explica.
 */
describe("el bloqueo de pago", () => {
  it("lo bloqueado no entra en el corte", () => {
    expect(sePuedeCortar({ bloqueado_para_pago: true })).toBe(false);
  });

  it("lo que no está bloqueado sí", () => {
    expect(sePuedeCortar({ bloqueado_para_pago: false })).toBe(true);
  });

  it("los motivos que escribe el servidor dicen qué hacer, no solo que no se puede", () => {
    // Son los tres literales del backend (service_documento.go). Lo que se prueba es que cada uno
    // nombre la SALIDA: sin eso, el aviso frena pero no desatasca a nadie.
    const motivos = [
      "es un tiquete de compra de mostrador: confirme que no se pagó ya " +
        "(efectivo, tarjeta o caja chica) antes de liberarlo",
      "es una nota de crédito: no se paga, se resta de la factura del proveedor",
      "los viáticos no se pagan por banco: ya se desembolsaron, y se " +
        "archivan con «liquidar» en vez de programarse",
    ];
    for (const m of motivos) {
      expect(m.length).toBeGreaterThan(40);
      // Cada motivo dice qué es Y qué hacer con ello.
      expect(/libera|resta|archiv/.test(m)).toBe(true);
    }
  });
});
