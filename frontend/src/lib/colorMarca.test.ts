import { describe, expect, it } from "vitest";

import { hexARgb, luminancia, paletaDeMarca, textoEncimaDe } from "./colorMarca";

/**
 * La derivación del acento desde UN color de marca (mig 0126).
 *
 * LO QUE ESTO EVITA: que quien carga la marca de una empresa —que tiene el hex de su logotipo, no
 * una teoría del contraste— deje ilegibles los botones de todo el sistema. Por eso el color del
 * texto encima no se elige, se calcula.
 */

describe("hexARgb", () => {
  it("lee el hex con y sin almohadilla, en cualquier caja", () => {
    expect(hexARgb("#0F6E4E")).toEqual({ r: 15, g: 110, b: 78 });
    expect(hexARgb("0f6e4e")).toEqual({ r: 15, g: 110, b: 78 });
  });

  it("devuelve null con un hex que no sirve", () => {
    for (const malo of ["", "#GGGGGG", "#12345", "#1234567", "verde"]) {
      expect(hexARgb(malo)).toBeNull();
    }
  });
});

describe("luminancia", () => {
  // LA CORRECCIÓN GAMMA NO ES UN ADORNO.
  //
  // Promediando R, G y B, el verde puro da (0+255+0)/3 = 85 sobre 255 = 0,33: «oscuro», y le
  // tocaría texto blanco. Con la fórmula de WCAG da 0,72: es de los colores más luminosos que
  // hay y pide texto negro. Esta prueba es la que separa las dos cuentas.
  it("el verde puro es CLARO, no oscuro", () => {
    const verde = luminancia({ r: 0, g: 255, b: 0 });
    expect(verde).toBeGreaterThan(0.6);
    expect(textoEncimaDe({ r: 0, g: 255, b: 0 })).toBe("15 23 42"); // negro
  });

  it("el azul puro es OSCURO", () => {
    expect(luminancia({ r: 0, g: 0, b: 255 })).toBeLessThan(0.1);
    expect(textoEncimaDe({ r: 0, g: 0, b: 255 })).toBe("255 255 255"); // blanco
  });

  it("los extremos dan 0 y 1", () => {
    expect(luminancia({ r: 0, g: 0, b: 0 })).toBe(0);
    expect(luminancia({ r: 255, g: 255, b: 255 })).toBeCloseTo(1, 5);
  });
});

describe("paletaDeMarca", () => {
  // UN COLOR ROTO NO PUEDE DEJAR LA APLICACIÓN SIN ACENTO: devuelve null y quien llama deja los
  // tokens como están, con el verde del grupo.
  it("devuelve null con un color inválido", () => {
    expect(paletaDeMarca("")).toBeNull();
    expect(paletaDeMarca("verde")).toBeNull();
  });

  // EL CASO QUE JUSTIFICA TODO: un amarillo brillante.
  //
  // Sobre fondo blanco desaparece. El sistema lo oscurece para el modo claro.
  it("un amarillo brillante se oscurece para verse sobre blanco", () => {
    const p = paletaDeMarca("#FFE600")!;
    const [r, g, b] = p.claro.split(" ").map(Number);
    expect(luminancia({ r: r!, g: g!, b: b! })).toBeLessThan(luminancia({ r: 255, g: 230, b: 0 }));
  });

  // ── LO QUE DE VERDAD HAY QUE GARANTIZAR: que el texto SE LEA ────────────────────────────
  //
  // No importa si el sistema elige blanco o negro; importa que contraste. Se mide con la razón
  // de contraste de WCAG, no se estima: el mínimo para texto normal es 4,5:1.
  //
  // Esta prueba es la que haría fallar cualquier futuro «ajuste» del umbral que deje un botón
  // ilegible, sin tener que adivinar de antemano qué color va a salir.
  it("el texto sobre el acento siempre contrasta, en los dos modos", () => {
    const contraste = (a: string, b: string) => {
      const [ar, ag, ab] = a.split(" ").map(Number);
      const [br, bg, bb] = b.split(" ").map(Number);
      const la = luminancia({ r: ar!, g: ag!, b: ab! });
      const lb = luminancia({ r: br!, g: bg!, b: bb! });
      const [claro, oscuro] = la > lb ? [la, lb] : [lb, la];
      return (claro + 0.05) / (oscuro + 0.05);
    };

    const colores = [
      "#FFE600", // amarillo brillante: el caso difícil
      "#0F6E4E", // verde Valle de Paz
      "#1B4F9C", // azul Coopeprofa
      "#0E7490", // teal Memorial Pets
      "#000000",
      "#FFFFFF",
      "#FF0000",
      "#00FF00", // verde puro: el que la cuenta ingenua clasifica mal
      "#7F7F7F", // gris medio: el peor caso para cualquier umbral
    ];
    for (const hex of colores) {
      const p = paletaDeMarca(hex)!;
      expect(contraste(p.claro, p.claroFg), `modo claro con ${hex}`).toBeGreaterThanOrEqual(4.5);
      expect(contraste(p.oscuro, p.oscuroFg), `modo oscuro con ${hex}`).toBeGreaterThanOrEqual(4.5);
    }
  });

  // UN AZUL OSCURO ES EL CASO INVERSO: se pierde sobre fondo casi negro, así que la variante
  // oscura se aclara.
  it("un azul oscuro se aclara para el modo oscuro", () => {
    const p = paletaDeMarca("#1B4F9C")!;
    const claro = p.claro.split(" ").map(Number);
    const oscuro = p.oscuro.split(" ").map(Number);

    expect(luminancia({ r: oscuro[0]!, g: oscuro[1]!, b: oscuro[2]! })).toBeGreaterThan(
      luminancia({ r: claro[0]!, g: claro[1]!, b: claro[2]! }),
    );
    // Y sobre un azul oscuro el texto va blanco.
    expect(p.claroFg).toBe("255 255 255");
  });

  // EL VERDE DE LA CASA sale tal cual: no se toca lo que ya está bien.
  it("el verde de Valle de Paz no se altera en modo claro", () => {
    const p = paletaDeMarca("#0F6E4E")!;
    expect(p.claro).toBe("15 110 78");
    expect(p.claroFg).toBe("255 255 255");
  });

  // EL FORMATO ES EL QUE ESPERAN LAS VARIABLES CSS DE ESTE PROYECTO: «r g b», sin comas ni
  // rgb(). Con cualquier otro, el color simplemente no se aplica y nadie ve un error.
  it("devuelve los colores como «r g b»", () => {
    const p = paletaDeMarca("#0F6E4E")!;
    for (const v of [p.claro, p.claroHover, p.claroFg, p.oscuro, p.oscuroHover, p.oscuroFg]) {
      expect(v).toMatch(/^\d{1,3} \d{1,3} \d{1,3}$/);
    }
  });

  // EL HOVER SE DISTINGUE DEL BASE: si fueran iguales, pasar el mouse no daría ninguna señal.
  it("el hover es distinto del acento", () => {
    const p = paletaDeMarca("#0F6E4E")!;
    expect(p.claroHover).not.toBe(p.claro);
    expect(p.oscuroHover).not.toBe(p.oscuro);
  });

  // NINGÚN CANAL SE SALE DE 0-255 en los extremos: un 256 haría que el navegador descarte la
  // variable entera y la pantalla quedaría sin acento.
  it("no se sale del rango con blanco ni con negro", () => {
    for (const hex of ["#FFFFFF", "#000000"]) {
      const p = paletaDeMarca(hex)!;
      for (const v of [p.claro, p.claroHover, p.oscuro, p.oscuroHover]) {
        for (const canal of v.split(" ").map(Number)) {
          expect(canal).toBeGreaterThanOrEqual(0);
          expect(canal).toBeLessThanOrEqual(255);
        }
      }
    }
  });
});
