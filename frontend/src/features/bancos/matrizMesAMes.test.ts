import { describe, expect, it } from "vitest";

import {
  filasDeMiIngreso,
  filasDeMiPresupuesto,
  montoConSigno,
  porMonto,
  serieEnElEje,
  sumarMontos,
  totalPorMes,
  type FilaDeMatriz,
} from "@/features/bancos/matrizMesAMes";

const EJE = ["2026-07", "2026-08", "2026-09"];

function mesGasto(over: Partial<Parameters<typeof filasDeMiPresupuesto>[0][number]> = {}) {
  return {
    periodo: "2026-08",
    presupuesto: "5000000.00",
    gasto: "36871034.60",
    movs: 12,
    disponible: "-31871034.60",
    estado: "EXCEDIDO",
    ...over,
  };
}

function mesIngreso(over: Partial<Parameters<typeof filasDeMiIngreso>[0][number]> = {}) {
  return {
    periodo: "2026-08",
    meta: "30000000.00",
    real: "34219014.99",
    movs: 500,
    diferencia: "4219014.99",
    estado: "CUMPLIDO",
    ...over,
  };
}

describe("la serie sobre el eje de meses", () => {
  /**
   * EL HUECO NO ES CERO. Las series del servidor traen solo los meses con movimiento. Rellenar
   * con cero diría que la partida gastó ₡0,00 en julio, cuando lo que pasa es que de julio no
   * hay registro. Es la distinción que la lista vertical hacía con su guion y que una matriz
   * mal armada borra de un plumazo.
   */
  it("deja en hueco los meses que la serie no trae", () => {
    const out = serieEnElEje(EJE, [{ periodo: "2026-08", monto: "100.00" }]);
    expect(out).toEqual(["", "100.00", ""]);
  });

  it("respeta el orden del eje, no el de la serie", () => {
    const out = serieEnElEje(EJE, [
      { periodo: "2026-09", monto: "9.00" },
      { periodo: "2026-07", monto: "7.00" },
    ]);
    expect(out).toEqual(["7.00", "", "9.00"]);
  });

  /**
   * EL CERO TAMBIÉN ES HUECO. Los dos endpoints no hablan igual: el del gasto manda solo los
   * meses con movimiento, el del ingreso manda los doce con 0,00 donde no pasó nada. Dibujados
   * distinto, la misma realidad se leería de dos formas en dos pantallas hermanas —y seis
   * columnas de «0» son el ruido que la matriz vino a quitar.
   */
  it("el cero de una partida se dibuja como hueco, igual que el mes que no viene", () => {
    expect(serieEnElEje(EJE, [
      { periodo: "2026-07", monto: "0.00" },
      { periodo: "2026-08", monto: "100.00" },
    ])).toEqual(["", "100.00", ""]);
  });

  it("un mes repetido en la serie no duplica columnas", () => {
    const out = serieEnElEje(["2026-08"], [
      { periodo: "2026-08", monto: "1.00" },
      { periodo: "2026-08", monto: "2.00" },
    ]);
    expect(out).toHaveLength(1);
  });
});

describe("las sumas", () => {
  // DOCE MESES DE PUNTO FLOTANTE ACUMULAN EL ARRASTRE DOCE VECES.
  it("suma en céntimos enteros", () => {
    expect(sumarMontos(["0.10", "0.20"])).toBe("0.30");
  });

  it("los huecos no suman, y no son cero", () => {
    expect(sumarMontos(["", "5.00", ""])).toBe("5.00");
  });

  /**
   * TODO EN HUECO DA HUECO. Se vio en pantalla: la fila «Presupuesto» de un área sin nada
   * cargado cerraba el año con un 0 debajo de doce guiones. El guion dice «no hay nada cargado»
   * y el cero dice «se autorizó que no gaste».
   */
  it("una fila entera en hueco no cierra en cero", () => {
    expect(sumarMontos(["", "", ""])).toBe("");
    // Y un cero declarado SÍ es cero.
    expect(sumarMontos(["0.00"])).toBe("0.00");
  });

  it("una columna entera en hueco se queda en hueco, no en ₡0,00", () => {
    const filas: FilaDeMatriz[] = [
      { clave: "a", etiqueta: "A", montos: ["", "1.00"], total: "1.00", papel: "detalle" },
      { clave: "b", etiqueta: "B", montos: ["", "2.00"], total: "2.00", papel: "detalle" },
    ];
    expect(totalPorMes(filas, 2)).toEqual(["", "3.00"]);
  });

  /**
   * EL TOTAL POR MES SUMA SOLO EL DETALLE. «Gastado» es la suma de las partidas, no una partida
   * más: contarla daría el doble. Es el mismo cuidado que la matriz de carga toma con los
   * desgloses por partida.
   */
  it("las medidas no entran en el total de la columna", () => {
    const filas: FilaDeMatriz[] = [
      { clave: "a", etiqueta: "A", montos: ["100.00"], total: "100.00", papel: "detalle" },
      { clave: "m", etiqueta: "Presupuesto", montos: ["999.00"], total: "999.00", papel: "medida" },
    ];
    expect(totalPorMes(filas, 1)).toEqual(["100.00"]);
  });

  it("ordena de mayor a menor: lo que explica la plata va arriba", () => {
    const filas: FilaDeMatriz[] = [
      { clave: "chica", etiqueta: "Cargo", montos: [], total: "7279.01", papel: "detalle" },
      { clave: "grande", etiqueta: "Asociaciones", montos: [], total: "250000000.00", papel: "detalle" },
    ];
    expect(porMonto(filas).map((f) => f.clave)).toEqual(["grande", "chica"]);
  });
});

/**
 * EL SIGNO NO ES DECORACIÓN.
 *
 * `montoDeCelda` descansa en `montoACentimos`, que limpia el texto con `[^\d.,]` y **se come el
 * menos**. Para la matriz de carga da igual —un presupuesto no es negativo— pero acá hay dos
 * filas que viven de serlo. Una celda roja que dice «12 217 851,39» afirma lo contrario de lo
 * que pasó, y el rojo solo no lo salva: es el mismo defecto que dejó a un área pasada 737 %
 * diciendo que tenía ₡31,8 M disponibles.
 */
describe("el signo del monto", () => {
  it("conserva el menos", () => {
    expect(montoConSigno("-12217851.39")).toBe("-12 217 851,39".replace(/ /g, "\u00a0"));
  });

  it("y no se lo inventa a un positivo", () => {
    expect(montoConSigno("12217851.39").startsWith("-")).toBe(false);
  });

  it("esconde los decimales solo cuando no los hay", () => {
    expect(montoConSigno("-5000000.00")).toBe("-5\u00a0000\u00a0000");
  });
});

describe("las filas de «Mi presupuesto»", () => {
  it("una fila por partida, con su serie repartida en el eje", () => {
    const filas = filasDeMiPresupuesto(
      [mesGasto({ periodo: "2026-07" }), mesGasto()],
      [
        {
          clasificacion_id: "c1",
          clasificacion: "Planilla",
          concepto: "Gastos",
          gasto: "68950979.01",
          meses: [{ periodo: "2026-08", gasto: "68950979.01" }],
        },
      ],
      false,
    );
    const planilla = filas.find((f) => f.etiqueta === "Planilla")!;
    expect(planilla.montos).toEqual(["", "68950979.01"]);
    expect(planilla.papel).toBe("detalle");
    // LA FILA CIERRA SOLA: el total es la suma de sus celdas, no otro cálculo.
    expect(planilla.total).toBe("68950979.01");
  });

  /**
   * UN MES SIN PRESUPUESTO DEJA HUECO, NO CERO. Nadie autorizó ₡0,00: es que nadie autorizó
   * nada. Poner cero convertiría «falta cargarlo» en «se decidió que no gaste».
   */
  it("el mes sin presupuesto queda en hueco", () => {
    const filas = filasDeMiPresupuesto(
      [mesGasto({ estado: "SIN_PRESUPUESTO", presupuesto: "", disponible: "" }), mesGasto()],
      [],
      false,
    );
    expect(filas.find((f) => f.etiqueta === "Presupuesto")!.montos).toEqual(["", "5000000.00"]);
  });

  it("el disponible se pinta en contra cuando es negativo", () => {
    const filas = filasDeMiPresupuesto([mesGasto()], [], false);
    expect(filas.find((f) => f.etiqueta === "Disponible")!.rojoSiNegativo).toBe(true);
  });

  /**
   * CON LA VENTANA DE DÍAS NO HAY PRESUPUESTO QUE COMPARAR. Se autoriza por MES COMPLETO, así
   * que medirlo contra seis días diría «en rango» siempre y con un rango largo «se pasó» sin que
   * nadie se haya pasado: el mismo error del «658 %».
   */
  it("con la ventana puesta no se dibujan presupuesto ni disponible", () => {
    const filas = filasDeMiPresupuesto([mesGasto()], [], true);
    expect(filas.map((f) => f.etiqueta)).not.toContain("Presupuesto");
    expect(filas.map((f) => f.etiqueta)).not.toContain("Disponible");
  });

  // …PERO LOS MOVIMIENTOS SÍ: es lo que dice cuánto cabe en esos días.
  it("con la ventana puesta los movimientos siguen", () => {
    const filas = filasDeMiPresupuesto([mesGasto()], [], true);
    const movs = filas.find((f) => f.etiqueta === "Movimientos")!;
    expect(movs.montos).toEqual(["12"]);
    expect(movs.esConteo).toBe(true);
  });
});

describe("las filas de «Mi ingreso»", () => {
  it("una fila por partida, ordenadas por monto", () => {
    const filas = filasDeMiIngreso(
      [mesIngreso()],
      [
        { clasificacion_id: "chica", clasificacion: "Cargo", concepto: "Ingresos", total: "7279.01", serie: [] },
        {
          clasificacion_id: "grande",
          clasificacion: "Asociaciones",
          concepto: "Ingresos",
          total: "250000000.00",
          serie: [{ periodo: "2026-08", monto: "250000000.00" }],
        },
      ],
      false,
    );
    expect(filas.filter((f) => f.papel === "detalle").map((f) => f.clave)).toEqual(["grande", "chica"]);
  });

  /**
   * EL TOTAL SALE DE LA SERIE, NO DEL CAMPO `total`.
   *
   * El endpoint del ingreso reusa el cálculo de Análisis: su `total` es de tendencia y llega en
   * cero. Visto en pantalla el 16-dic-2026: «Asociaciones / Cooperativas» mostraba 24,8 M + 165,3
   * M + 60,5 M y cerraba el año en **0**.
   */
  it("el total de la partida es la suma de sus meses, no el que trae la serie", () => {
    const filas = filasDeMiIngreso(
      [mesIngreso({ periodo: "2026-07" }), mesIngreso()],
      [
        {
          clasificacion_id: "aso",
          clasificacion: "Asociaciones / Cooperativas",
          concepto: "Ingresos",
          total: "0",
          serie: [
            { periodo: "2026-07", monto: "24811622.35" },
            { periodo: "2026-08", monto: "165317356.13" },
          ],
        },
      ],
      false,
    );
    expect(filas.find((f) => f.clave === "aso")!.total).toBe("190128978.48");
  });

  /**
   * EL INGRESO SE MIDE AL REVÉS QUE EL GASTO: pasarse de la meta es la buena noticia. Por eso la
   * diferencia se pinta a favor cuando es positiva, y en contra solo cuando quedó corta.
   */
  it("la diferencia se pinta a favor cuando es positiva", () => {
    const filas = filasDeMiIngreso([mesIngreso()], [], false);
    const dif = filas.find((f) => f.etiqueta === "Diferencia")!;
    expect(dif.favorSiPositivo).toBe(true);
    expect(dif.rojoSiNegativo).toBe(true);
  });

  it("el mes sin meta queda en hueco, en la meta y en la diferencia", () => {
    const filas = filasDeMiIngreso(
      [mesIngreso({ estado: "SIN_META", meta: "", diferencia: "" }), mesIngreso()],
      [],
      false,
    );
    expect(filas.find((f) => f.etiqueta === "Meta")!.montos).toEqual(["", "30000000.00"]);
    expect(filas.find((f) => f.etiqueta === "Diferencia")!.montos).toEqual(["", "4219014.99"]);
  });

  it("con la ventana puesta no se mide contra la meta, pero los movimientos siguen", () => {
    const filas = filasDeMiIngreso([mesIngreso()], [], true);
    expect(filas.map((f) => f.etiqueta)).not.toContain("Meta");
    expect(filas.find((f) => f.etiqueta === "Movimientos")!.montos).toEqual(["500"]);
  });
});

/**
 * DOS FILAS DE LA MISMA PARTIDA (heredado de «En qué se fue», que se quitó el 17-dic-2026).
 *
 * El usuario reportó el 15-dic sobre «Mi presupuesto» que había partidas que «no las despegaba o
 * mostraba las de otro». Una de las dos causas era la clave: el servidor agrupa el gasto por
 * clasificación, CONCEPTO y ORIGEN (ver `PartidasDeDimension`), así que una misma partida vuelve
 * en dos filas cuando a un movimiento le escribieron el departamento a mano y otro lo heredó.
 * Con la clave corta las dos valían lo mismo.
 *
 * En el desglose eso abría las dos a la vez. En la matriz es peor y más callado: React dibuja
 * **una sola fila** y el gasto de la otra desaparece de la pantalla sin dejar rastro.
 */
describe("dos filas de la misma partida", () => {
  function dosOrigenes() {
    return filasDeMiPresupuesto(
      [mesGasto({ periodo: "2026-07" }), mesGasto()],
      [
        {
          clasificacion_id: "c1",
          clasificacion: "Comisiones",
          concepto: "Gastos",
          origen: "MOVIMIENTO",
          gasto: "300.00",
          meses: [{ periodo: "2026-07", gasto: "300.00" }],
        },
        {
          clasificacion_id: "c1",
          clasificacion: "Comisiones",
          concepto: "Gastos",
          origen: "PARTIDA",
          gasto: "700.00",
          meses: [{ periodo: "2026-08", gasto: "700.00" }],
        },
      ],
      false,
    );
  }

  it("son dos filas, con claves distintas", () => {
    const detalle = dosOrigenes().filter((f) => f.papel === "detalle");
    expect(detalle).toHaveLength(2);
    expect(new Set(detalle.map((f) => f.clave)).size).toBe(2);
  });

  it("y las dos suman al total de la columna: no se pierde ninguna", () => {
    const filas = dosOrigenes();
    expect(totalPorMes(filas, 2)).toEqual(["300.00", "700.00"]);
  });
});

/**
 * LOS MOVIMIENTOS Y LA META VIAJAN CON LA FILA.
 *
 * Eran las columnas «Movs.» y «Meta» de las dos tablas que se quitaron. La matriz no las decía:
 * ₡5 175 150 en un movimiento y en cuarenta son dos cosas distintas, y la meta del conjunto no
 * dice cuál canal de cobro es el que va atrás.
 */
describe("lo que traían las tablas que se quitaron", () => {
  it("el gasto lleva los movimientos de su partida", () => {
    const filas = filasDeMiPresupuesto(
      [mesGasto()],
      [
        {
          clasificacion_id: "c1",
          clasificacion: "Planilla",
          concepto: "Gastos",
          movs: 128,
          gasto: "100.00",
          meses: [{ periodo: "2026-08", gasto: "100.00" }],
        },
      ],
      false,
    );
    expect(filas.find((f) => f.etiqueta === "Planilla")!.movs).toBe(128);
  });

  it("el ingreso los suma de su serie, que es de donde salen", () => {
    const filas = filasDeMiIngreso(
      [mesIngreso({ periodo: "2026-07" }), mesIngreso()],
      [
        {
          clasificacion_id: "dat",
          clasificacion: "Datafonos",
          concepto: "Ingresos",
          total: "0",
          serie: [
            { periodo: "2026-07", monto: "10.00", movs: 400 },
            { periodo: "2026-08", monto: "20.00", movs: 997 },
          ],
        },
      ],
      false,
    );
    expect(filas.find((f) => f.clave === "dat")!.movs).toBe(1397);
  });

  it("la meta de la partida viaja cuando la hay", () => {
    const filas = filasDeMiIngreso(
      [mesIngreso()],
      [{ clasificacion_id: "dat", clasificacion: "Datafonos", concepto: "Ingresos", total: "0", serie: [] }],
      false,
      new Map([["dat", "30000000.00"]]),
    );
    expect(filas.find((f) => f.clave === "dat")!.meta).toBe("30000000.00");
  });

  // Y con la ventana de días NO, por lo mismo que la fila del pie: se autoriza por mes completo.
  it("pero no con la ventana de días puesta", () => {
    const filas = filasDeMiIngreso(
      [mesIngreso()],
      [{ clasificacion_id: "dat", clasificacion: "Datafonos", concepto: "Ingresos", total: "0", serie: [] }],
      true,
      new Map([["dat", "30000000.00"]]),
    );
    expect(filas.find((f) => f.clave === "dat")!.meta).toBeUndefined();
  });
});
