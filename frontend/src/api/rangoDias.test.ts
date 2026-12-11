import { beforeEach, describe, expect, it, vi } from "vitest";

/**
 * LA GUARDA DE LA VENTANA DE DÍAS, donde de verdad está: en la capa que arma la consulta.
 *
 * El control de la pantalla también la mira —para decidir qué columnas esconder—, pero esta es la
 * que decide si el filtro VIAJA, y es la que importa: el servidor rechaza media ventana con un
 * 400, así que una pantalla nueva que pasara un rango a medio escribir rompería sola. Las pruebas
 * de pantalla no pueden verla porque mockean `bancosApi` entero.
 */

vi.mock("@/api/client", () => ({ apiFetch: vi.fn().mockResolvedValue({}) }));

import { apiFetch } from "@/api/client";
import { bancosApi } from "@/api/bancos";

/** Los parámetros con que salió la última llamada. */
function ultimaConsulta(): Record<string, unknown> {
  const llamadas = vi.mocked(apiFetch).mock.calls;
  const ultima = llamadas[llamadas.length - 1];
  return (ultima?.[1] as { query?: Record<string, unknown> } | undefined)?.query ?? {};
}

describe("El rango de días en la consulta", () => {
  beforeEach(() => vi.mocked(apiFetch).mockClear());

  it("manda las dos puntas cuando el rango está completo", async () => {
    await bancosApi.miIngresoMeses("2026-01", "2026-11", { desde: "15", hasta: "20" });
    expect(ultimaConsulta()).toMatchObject({ dia_desde: "15", dia_hasta: "20" });
  });

  // LO QUE NO VIAJA. Cada caso es uno que el servidor rechazaría con un 400.
  const invalidos: [string, { desde: string; hasta: string }][] = [
    ["sin nada", { desde: "", hasta: "" }],
    ["solo el primero", { desde: "15", hasta: "" }],
    ["solo el segundo", { desde: "", hasta: "20" }],
    // «Del 28 al 3» sería un tramo que cruza de un mes al otro: otra cosa, y nadie la pidió.
    ["al revés", { desde: "28", hasta: "3" }],
    ["día 0", { desde: "0", hasta: "20" }],
    ["día 32", { desde: "15", hasta: "32" }],
    ["no es número", { desde: "quince", hasta: "20" }],
    // Un `type="number"` acepta decimales: «15,5 de cada mes» no existe.
    ["con decimales", { desde: "15.5", hasta: "20" }],
  ];
  it.each(invalidos)("no manda el filtro cuando el rango es %s", async (_, dia) => {
    await bancosApi.miIngresoMeses("2026-01", "2026-11", dia);
    const q = ultimaConsulta();
    expect(q.dia_desde).toBeUndefined();
    expect(q.dia_hasta).toBeUndefined();
    // Y el rango de MESES sigue viajando: sin ventana la pantalla no se queda sin datos.
    expect(q).toMatchObject({ desde: "2026-01", hasta: "2026-11" });
  });

  // Las cuatro consultas de «mis pantallas» pasan por la misma guarda.
  it("vale para las cuatro consultas de mis pantallas", async () => {
    const malo = { desde: "28", hasta: "3" };
    await bancosApi.miPresupuestoMeses("2026-01", "2026-11", "d1", malo);
    expect(ultimaConsulta().dia_desde).toBeUndefined();
    await bancosApi.misPartidasDeArea("2026-01", "2026-11", "d1", malo);
    expect(ultimaConsulta().dia_desde).toBeUndefined();
    await bancosApi.miSerieDeIngreso("2026-01", "2026-11", malo);
    expect(ultimaConsulta().dia_desde).toBeUndefined();

    const bueno = { desde: "27", hasta: "31" };
    await bancosApi.miPresupuestoMeses("2026-01", "2026-11", "d1", bueno);
    expect(ultimaConsulta()).toMatchObject({ dia_desde: "27", dia_hasta: "31" });
    await bancosApi.misPartidasDeArea("2026-01", "2026-11", "d1", bueno);
    expect(ultimaConsulta()).toMatchObject({ dia_desde: "27", dia_hasta: "31" });
    await bancosApi.miSerieDeIngreso("2026-01", "2026-11", bueno);
    expect(ultimaConsulta()).toMatchObject({ dia_desde: "27", dia_hasta: "31" });
  });
});
