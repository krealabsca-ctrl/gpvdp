import { beforeEach, describe, expect, it } from "vitest";

import { abrirReporteLoteImprimible } from "./ReporteLoteImprimible";
import type { ReporteLote } from "@/api/cxp";

/**
 * El documento que se imprime, PARSEADO como lo parsea un navegador.
 *
 * Existe porque un `</style>` que faltaba dejó el documento **completamente en blanco** —el parser
 * no cerraba el head y se tragaba el cuerpo entero— y nada lo detectó: la función no lanzaba, el
 * TypeScript compilaba, las pruebas del monto en letras seguían verdes. Solo se vio abriendo el
 * documento en el navegador. Un HTML armado por concatenación se rompe en silencio, así que acá se
 * arma de verdad y se revisa el DOM resultante, no el texto.
 */

/** Genera el documento y devuelve el DOM que produciría el navegador. */
function documentoDe(r: ReporteLote, empresa = "Valle de Paz"): Document {
  let html = "";
  const original = window.open;
  // @ts-expect-error doble mínimo: solo interesa lo que la función escribiría en la ventana.
  window.open = () => ({ document: { write: (h: string) => { html = h; }, close: () => {} } });
  const ok = abrirReporteLoteImprimible(r, empresa);
  window.open = original;
  expect(ok, "la función dijo que el navegador bloqueó la ventana").toBe(true);
  return new DOMParser().parseFromString(html, "text/html");
}

const UNA_LINEA = {
  // Viaja en el dato pero NO en el papel: el documento que se imprime elige sus columnas una por
  // una, y hay una prueba más abajo que exige que el id no aparezca.
  documento_id: "11111111-2222-4333-8444-555555555555",
  consecutivo: "00300001010000336700",
  gasto: "Gastos · Agua",
  fecha_emision: "2026-01-13",
  fecha_vencimiento: "2026-02-13",
  moneda: "CRC",
  total_crc: "628007.00",
  anticipos_crc: "0",
  neto_crc: "628007.00",
};

function reporte(extra: Partial<ReporteLote> = {}): ReporteLote {
  return {
    lote_id: "l1",
    lote_numero: 36,
    fecha_corte: "2026-10-09",
    modo_pago: "PROVEEDOR",
    facturas: 2,
    transferencias: 1,
    totales: [{ moneda: "CRC", total: "903007.00" }],
    sin_iban: 0,
    pagos: [
      {
        referencia: "REM 0036-01",
        huella: "CXPR-C8D2EE9B80F4",
        lote_numero: 36,
        fecha_corte: "2026-10-09",
        proveedor: "INVERSIONES DEL PACIFICO JSM, S.A.",
        proveedor_id: "p1",
        iban: "cr12345678987456321023",
        moneda: "CRC",
        total_crc: "903007.00",
        lineas: [UNA_LINEA, { ...UNA_LINEA, consecutivo: "00300001010000340610", anticipos_crc: "20000.00", neto_crc: "275000.00", total_crc: "295000.00" }],
      },
    ],
    ...extra,
  } as unknown as ReporteLote;
}

describe("el documento de la relación de pagos", () => {
  beforeEach(() => {
    // Cada prueba instala su propio doble; esto solo garantiza que exista algo que reemplazar.
    if (!window.open) window.open = (() => null) as typeof window.open;
  });

  // LA prueba: el cuerpo tiene que existir. Es la que habría atrapado el `</style>` perdido.
  it("el cuerpo del documento no queda vacío", () => {
    const doc = documentoDe(reporte());
    expect(doc.body.textContent?.trim().length, "el <body> salió vacío: el head se tragó el documento").toBeGreaterThan(200);
    expect(doc.head.querySelector("style"), "el documento perdió sus estilos").not.toBeNull();
  });

  it("lleva las partes que lo hacen un documento y no una pantalla", () => {
    const doc = documentoDe(reporte());
    // Identificación: empresa y folio del lote.
    expect(doc.querySelector(".banda .emp")?.textContent).toBe("Valle de Paz");
    expect(doc.querySelector(".folio .v")?.textContent).toContain("36");
    // El total, en números y en letras.
    expect(doc.querySelector(".granTotal .v")?.textContent).toContain("903");
    expect(doc.querySelector(".granTotal .letras")?.textContent?.toLowerCase()).toContain("colones");
    // Las tres firmas, en orden.
    expect([...doc.querySelectorAll(".firma .rol")].map((e) => e.textContent)).toEqual([
      "Preparado por",
      "Revisado por",
      "Autorizado por",
    ]);
    // El sello de emisión: un lote abierto cambia, y sin esto dos impresiones no se pueden ordenar.
    expect(doc.querySelector(".datos")?.textContent).toContain("Emitido");
  });

  it("una transferencia muestra su referencia, su código y el IBAN en mayúsculas", () => {
    const doc = documentoDe(reporte());
    const cab = doc.querySelector(".pago .cab")?.textContent ?? "";
    expect(cab).toContain("REM 0036-01");
    expect(cab).toContain("CXPR-C8D2EE9B80F4");
    // Cargado en minúscula, impreso en mayúscula: es contra este papel que se coteja la cuenta.
    expect(cab).toContain("CR12345678987456321023");
    expect(cab).not.toContain("cr12345678987456321023");
  });

  it("el subtotal aparece solo cuando el pago cubre más de una factura", () => {
    const dos = documentoDe(reporte());
    expect(dos.querySelectorAll("tr.sub")).toHaveLength(1);

    const una = reporte();
    una.pagos[0]!.lineas = [UNA_LINEA];
    // Con una sola factura, repetir el mismo número abajo no agrega nada.
    expect(documentoDe(una).querySelectorAll("tr.sub")).toHaveLength(0);
  });

  /**
   * EL ID INTERNO NO SALE EN EL PAPEL (7-dic-2026).
   *
   * `documento_id` se agregó a la línea para que la pantalla del corte pueda quitar o excluir esa
   * factura. Pero este mismo dato arma el documento que se imprime y que se le manda al proveedor,
   * y un UUID impreso en una relación de pagos no le dice nada a nadie: es ruido en un papel que
   * alguien firma.
   */
  it("no imprime el id interno de la factura", () => {
    const html = documentoDe(reporte()).documentElement.outerHTML;
    expect(html).not.toContain("11111111-2222-4333-8444-555555555555");
    // Y sí imprime lo que el proveedor reconoce.
    expect(html).toContain("00300001010000336700");
  });

  it("avisa de las transferencias sin IBAN y las marca una por una", () => {
    const sinIban = reporte({ sin_iban: 1 });
    sinIban.pagos[0]!.iban = "";
    const doc = documentoDe(sinIban);
    expect(doc.querySelector(".aviso")?.textContent).toContain("1 transferencia(s) sin cuenta IBAN");
    expect(doc.querySelectorAll(".chip.mal")).toHaveLength(1);
    expect(doc.querySelector(".pago .cab")?.textContent).toContain("cuenta no registrada");
  });

  it("sin problemas de IBAN no aparece ninguna alerta: un aviso que sale siempre deja de leerse", () => {
    const doc = documentoDe(reporte());
    expect(doc.querySelector(".aviso")).toBeNull();
    expect(doc.querySelectorAll(".chip.mal")).toHaveLength(0);
  });

  it("dice cómo se cortó el lote, que cambia cuánta plata sale por transferencia", () => {
    expect(documentoDe(reporte()).querySelector(".banda .sub")?.textContent).toContain("agrupado por proveedor");
    expect(
      documentoDe(reporte({ modo_pago: "FACTURA" as ReporteLote["modo_pago"] })).querySelector(".banda .sub")?.textContent,
    ).toContain("una transferencia por factura");
  });

  it("un corte sin transferencias lo dice en vez de mostrar una hoja muda", () => {
    const vacio = reporte({ pagos: [], facturas: 0, transferencias: 0, totales: [] });
    const doc = documentoDe(vacio);
    expect(doc.querySelectorAll(".pago")).toHaveLength(0);
    expect(doc.body.textContent).toContain("no tiene ninguna transferencia");
  });

  it("escapa el texto que viene de la base: un nombre no puede inyectar marcado", () => {
    const raro = reporte();
    raro.pagos[0]!.proveedor = '<script>alert(1)</script> & "COMILLAS" S.A.';
    const doc = documentoDe(raro);
    expect(doc.querySelectorAll("script")).toHaveLength(0);
    expect(doc.querySelector(".pago .prov")?.textContent).toContain('& "COMILLAS" S.A.');
  });
});

/**
 * EL PAPEL DICE EN QUÉ MONEDA SE PAGA (16-dic-2026).
 *
 * El corte #265 mostraba «₡1 130,00» en el encabezado, en la línea y en el neto, y dos bloques
 * más abajo la misma pantalla pedía el tipo de cambio «porque este corte tiene pagos en dólares».
 * Las dos cosas no podían ser ciertas a la vez: las cifras salen de `d.total` y del neto «en la
 * moneda de la factura» —es lo que el banco debita, y la macro ya baja un archivo por moneda—,
 * pero el papel las pintaba con ₡ fijo. Una factura de USD 1.130,00 se leía quinientas veces
 * más barata en el documento que alguien firma.
 */
describe("la moneda en la relación de pagos", () => {
  /** El mismo corte, en dólares. */
  function enDolares(): ReporteLote {
    const r = reporte();
    r.totales = [{ moneda: "USD", total: "903007.00" }];
    r.pagos[0]!.moneda = "USD";
    r.pagos[0]!.lineas = r.pagos[0]!.lineas.map((l) => ({ ...l, moneda: "USD" }));
    return r;
  }

  it("un corte en dólares no se escribe en colones", () => {
    const doc = documentoDe(enDolares());
    const total = doc.querySelector(".granTotal .v")?.textContent ?? "";
    expect(total, "el total del corte en dólares salió con el símbolo de colones").not.toContain("₡");
    expect(total).toContain("USD");
  });

  it("y las letras, que son lo que fija el monto, dicen dólares", () => {
    const letras = documentoDe(enDolares()).querySelector(".granTotal .letras")?.textContent?.toLowerCase() ?? "";
    expect(letras).toContain("dólares");
    expect(letras).not.toContain("colones");
  });

  it("las filas de la factura también: total, anticipos y neto", () => {
    const celdas = [...documentoDe(enDolares()).querySelectorAll(".pago tbody td.r")].map((e) => e.textContent ?? "");
    expect(celdas.some((c) => c.includes("USD")), "ninguna cifra de la tabla salió en dólares").toBe(true);
    expect(celdas.some((c) => c.includes("₡")), "alguna cifra de un corte en dólares salió en colones").toBe(false);
  });

  it("un corte con las dos monedas lleva un total por cada una, no una suma", () => {
    const r = reporte();
    r.totales = [
      { moneda: "CRC", total: "84500.00" },
      { moneda: "USD", total: "120.00" },
    ];
    const doc = documentoDe(r);
    const totales = [...doc.querySelectorAll(".granTotal .v")].map((e) => e.textContent ?? "");
    expect(totales).toHaveLength(2);
    expect(totales[0]).toContain("₡");
    expect(totales[1]).toContain("USD");
    // Y cada caja dice de cuál moneda es: dos cajas rotuladas igual se leen como un número partido.
    const rotulos = [...doc.querySelectorAll(".granTotal .k")].map((e) => e.textContent ?? "");
    expect(rotulos[0]).toContain("CRC");
    expect(rotulos[1]).toContain("USD");
  });

  it("con una sola moneda el rótulo se queda como estaba: «Total a pagar», sin apellido", () => {
    expect(documentoDe(reporte()).querySelector(".granTotal .k")?.textContent).toBe("Total a pagar");
  });
});
