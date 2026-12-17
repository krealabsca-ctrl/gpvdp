import { describe, expect, it } from "vitest";

import { FASES } from "@/features/cxp/pages/BandejaPage";
import { motivoNoCortable, sePuedeCortar } from "@/features/cxp/dominio";

/**
 * Un corte en BORRADOR no está en el banco (16-dic-2026).
 *
 * La pestaña «En banco» mostraba el corte #44 —2 facturas, ₡84.500,00— con cada fila rotulada EN
 * BANCO, el aviso de que la macro ya se subió y los botones «Pagada» y «Rebotó» al lado. El corte
 * estaba ABIERTO: nadie lo mandó a aprobar y la macro ni se puede bajar (mig 0123).
 *
 * La regla de la cola vive en el backend (ver `fase_bandeja.go` y su prueba contra Postgres). Lo
 * que estas pruebas fijan es la mitad de la pantalla:
 *
 *   1. Que las dos pestañas del ciclo de pago pidan su cola POR FASE. Pedían `lote: sin` / `lote:
 *      con`, que daba lo mismo mientras tener corte y estar en el banco fueran la misma cosa.
 *      Ahora no lo son, y una pestaña que siga preguntando por `lote` traería filas distintas de
 *      las que cuenta su propio encabezado.
 *   2. Que la factura de un corte en borrador —que desde hoy se ve en «Por pagar»— no ofrezca un
 *      tilde que el servidor va a rechazar, y diga por qué.
 */
describe("las pestañas del ciclo de pago piden por fase", () => {
  const porClave = (k: string) => FASES.find((f) => f.k === k)!;

  it("«Por pagar» y «En banco» se piden por fase", () => {
    expect(porClave("pag").usaFase).toBe(true);
    expect(porClave("bco").usaFase).toBe(true);
  });

  it("ninguna pestaña filtra por `lote`: esa pregunta ya no distingue las dos colas", () => {
    // El campo se quitó del tipo. Si alguien lo repone, esta prueba lo dice antes de que el
    // encabezado y las filas vuelvan a discrepar.
    for (const f of FASES) {
      expect(Object.keys(f)).not.toContain("lote");
    }
  });

  it("las dos siguen declarando sus estados, que es lo que alimenta el selector de la pestaña", () => {
    expect(porClave("pag").estados).toBe("APROBADO,PROGRAMADO");
    expect(porClave("bco").estados).toBe("PROGRAMADO,REBOTADA");
  });
});

describe("la factura que ya está en un corte", () => {
  it("no se puede marcar para otro corte", () => {
    expect(sePuedeCortar({ lote_numero: "44" })).toBe(false);
  });

  it("y dice en cuál está", () => {
    expect(motivoNoCortable({ proveedor: "TICAFLOR", lote_numero: "44" })).toBe(
      "TICAFLOR ya está en el corte #44; se paga desde ahí",
    );
  });

  it("el bloqueo manda sobre el corte: es el motivo que hay que resolver", () => {
    const d = { proveedor: "TICAFLOR", bloqueado_para_pago: true, bloqueo_motivo: "viático ya liquidado", lote_numero: "44" };
    expect(motivoNoCortable(d)).toContain("viático ya liquidado");
  });

  it("la suelta sí se marca, y sin motivo que mostrar", () => {
    expect(sePuedeCortar({ lote_numero: "" })).toBe(true);
    expect(motivoNoCortable({ proveedor: "TICAFLOR" })).toBeNull();
  });

  it("separa las dos cuentas del pie: lo trancado y lo ya cortado", () => {
    // El pie dice «🔒 N no se pagan por banco» y «📋 N ya están en un corte». Son dos problemas
    // distintos —uno hay que resolverlo, el otro es trabajo hecho— y sumarlos diría que hay tres
    // facturas trancadas cuando dos esperan la firma de la gerencia en el corte de al lado.
    const items = [
      { id: "a" },
      { id: "b", bloqueado_para_pago: true },
      { id: "c", lote_numero: "44" },
      { id: "d", lote_numero: "45" },
    ];
    const cortables = items.filter(sePuedeCortar);
    const bloqueadas = items.filter((d) => d.bloqueado_para_pago).length;
    expect(cortables.map((d) => d.id)).toEqual(["a"]);
    expect(bloqueadas).toBe(1);
    expect(items.length - cortables.length - bloqueadas).toBe(2);
  });
});
