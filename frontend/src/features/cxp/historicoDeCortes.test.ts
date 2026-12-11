import { describe, expect, it } from "vitest";
import { seVaciaLaPestanaDeBanco } from "./dominio";

/**
 * EL DEFECTO (Director Financiero, 19-oct-2026): «en el flujo bancos no están apareciendo las
 * macros que hemos pagado en producción, como si desaparecen o se ocultan».
 *
 * La pestaña «En banco» mostraba «En banco: 0 · ₡0,00 — Nada pendiente en esta fase ✓», y el
 * histórico de cortes —con la macro de cada uno— vive DENTRO de esa pestaña. Como el estado vacío
 * reemplazaba la pestaña entera, marcar la última factura como pagada dejaba 64 cortes de
 * producción sin ninguna puerta en la aplicación.
 *
 * Y pasa justo cuando más se necesita: la macro se vuelve a bajar DESPUÉS de pagar, para respaldar
 * o para rehacer un envío al banco.
 */

describe("seVaciaLaPestanaDeBanco", () => {
  it("con cortes y sin pendientes, la pestaña NO se vacía: ahí están las macros", () => {
    expect(seVaciaLaPestanaDeBanco({ fase: "bco", items: 0, lotes: 36, hayFiltros: false })).toBe(false);
  });

  it("sin cortes y sin pendientes sí se vacía: no hay nada que mostrar", () => {
    expect(seVaciaLaPestanaDeBanco({ fase: "bco", items: 0, lotes: 0, hayFiltros: false })).toBe(true);
  });

  it("con FILTROS que no dan resultados, gana «sin resultados»", () => {
    // La causa del vacío es el filtro, no el estado del trabajo: mostrar el histórico ahí haría
    // creer que el filtro no se aplicó.
    expect(seVaciaLaPestanaDeBanco({ fase: "bco", items: 0, lotes: 36, hayFiltros: true })).toBe(true);
  });

  it("las demás pestañas no cambian de comportamiento", () => {
    // «En banco» y «Por pagar» son las dos que tienen contenido propio además de la lista. En las
    // otras, cero facturas es cero y punto — y en «Por pagar» también, mientras no haya borrador.
    for (const fase of ["rec", "val", "apr", "pag", "pgd", "arc"]) {
      expect(seVaciaLaPestanaDeBanco({ fase, items: 0, lotes: 36, hayFiltros: false })).toBe(true);
    }
  });

  /**
   * EL MISMO DEFECTO EN «POR PAGAR» (7-dic-2026).
   *
   * Desde que el corte en borrador se ve y se trabaja desde «Por pagar», esa pestaña también tiene
   * contenido propio. Y el vacío llega CON CERTEZA: al agregar la última factura marcada al
   * borrador, la lista queda en cero —las facturas pasaron al corte— y la pestaña se reemplazaba
   * justo después de armarlo. El borrador se quedaba sin puerta: ni verlo, ni mandarlo a aprobar,
   * ni descartarlo.
   *
   * Visto en pantalla el 7-dic: «Por pagar 10» pasó a «0» al agregar las diez, y la franja de
   * cortes desapareció con ella.
   */
  describe("«Por pagar» con un borrador armado", () => {
    it("no se vacía: el borrador es la única puerta al corte", () => {
      expect(
        seVaciaLaPestanaDeBanco({ fase: "pag", items: 0, lotes: 41, borradores: 1, hayFiltros: false }),
      ).toBe(false);
    });

    it("sin borradores sí se vacía, aunque haya 41 cortes ya pagados", () => {
      // Los cortes viejos viven en «En banco»; traerlos acá sería mostrar dos veces lo mismo.
      expect(
        seVaciaLaPestanaDeBanco({ fase: "pag", items: 0, lotes: 41, borradores: 0, hayFiltros: false }),
      ).toBe(true);
    });

    it("con filtros puestos gana «sin resultados», igual que en banco", () => {
      expect(
        seVaciaLaPestanaDeBanco({ fase: "pag", items: 0, lotes: 41, borradores: 2, hayFiltros: true }),
      ).toBe(true);
    });
  });

  it("con pendientes nunca se vacía, haya cortes o no", () => {
    expect(seVaciaLaPestanaDeBanco({ fase: "bco", items: 3, lotes: 0, hayFiltros: false })).toBe(false);
    expect(seVaciaLaPestanaDeBanco({ fase: "pgd", items: 5, lotes: 0, hayFiltros: true })).toBe(false);
  });
});
