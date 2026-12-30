import { describe, it, expect } from "vitest";
import { queryKeys } from "./queryKeys";

/**
 * El guardarraíl de la invalidación.
 *
 * TanStack Query calza las claves por PREFIJO: `invalidateQueries({queryKey: ["cxp", empresaId]})`
 * solo alcanza a las claves que EMPIEZAN por esos dos elementos. Si una clave pone el recurso
 * segundo (`["cxp","lotes",empresaId]`), la raíz no la toca y la invalidación **no falla: miente**.
 * La pantalla se queda con el dato viejo y el usuario aprende a darle F5.
 *
 * Eso pasó de verdad: el 18-dic-2026, desde el servidor de la oficina, aprobar un corte dejaba el
 * lote diciendo «esperando a la gerencia» hasta recargar. Las 41 claves de CxP tenían el recurso
 * segundo, así que las 12 mutaciones que invalidaban `cxp.raiz` no refrescaban absolutamente nada.
 *
 * Esta prueba recorre el catálogo entero y exige que la raíz de cada módulo sea prefijo de todas
 * sus claves. No hay forma de escribir una clave nueva en el orden malo sin que esto se ponga rojo.
 */

const EMPRESA = "11111111-1111-1111-1111-111111111111";

/**
 * Ya no queda deuda: CxP el 18-dic por la mañana, y Bancos (53 claves) y RRHH (20) esa misma
 * tarde, a pedido del usuario. Se deja el mapa vacío a propósito, con esta nota: si algún día
 * hay que meter un módulo acá, que sea una decisión visible y con número, no una excepción
 * silenciosa. El número es un TRINQUETE: no puede subir, y cuando baja se actualiza o se borra.
 */
const DEUDA_CONOCIDA: Record<string, number> = {};

/**
 * Un comodín para los argumentos de más (id, período, filtros, banderas, listas).
 *
 * Varias claves llaman métodos sobre lo que reciben (`clasifs.join(",")`), así que un string
 * pelado como relleno LANZA y deja el módulo entero sin revisar —fue lo que escondió el defecto
 * de bancos la primera vez que corrí esto—. Este objeto responde a cualquier método devolviéndose
 * a sí mismo, así que ninguna clave puede romperlo. Solo se usa de la posición 2 en adelante; el
 * prefijo que se compara son las posiciones 0 y 1, que son el módulo y la empresa de verdad.
 */
const comodin: unknown = new Proxy(function () {} as unknown as object, {
  get: (_t, prop) => {
    if (prop === Symbol.toPrimitive || prop === "toString" || prop === "valueOf") return () => "zzz";
    return () => comodin;
  },
  apply: () => comodin,
});
const RELLENO = [comodin, comodin, comodin, comodin];

type Fn = (...args: unknown[]) => readonly unknown[];

function esPrefijo(prefijo: readonly unknown[], clave: readonly unknown[]): boolean {
  return prefijo.every((parte, i) => clave[i] === parte);
}

/** Los módulos del catálogo que declaran una raíz por empresa. */
function modulosConRaiz(): [string, Record<string, unknown>][] {
  return Object.entries(queryKeys).filter(
    ([, valor]) =>
      typeof valor === "object" && valor !== null && typeof (valor as Record<string, unknown>)["raiz"] === "function",
  ) as [string, Record<string, unknown>][];
}

describe("Las claves de consulta", () => {
  it("hay módulos con raíz que revisar (si esto falla, la prueba dejó de mirar nada)", () => {
    const nombres = modulosConRaiz().map(([n]) => n);
    expect(nombres.length).toBeGreaterThanOrEqual(5);
    expect(nombres).toContain("cxp");
    expect(nombres).toContain("cxc");
  });

  for (const [modulo, catalogo] of modulosConRaiz()) {
    describe(`módulo ${modulo}`, () => {
      const raiz = (catalogo["raiz"] as Fn)(EMPRESA);

      it("la raíz es el módulo y la empresa, en ese orden", () => {
        expect(raiz).toEqual([modulo, EMPRESA]);
      });

      it("la raíz es prefijo de TODAS las claves del módulo", () => {
        const rotas: string[] = [];
        const noRevisadas: string[] = [];
        // Recursivo a propósito: varios módulos agrupan claves en sub-objetos, y una revisión
        // de un solo nivel los pasaría por alto —un guardarraíl que no mira todo miente igual
        // que la invalidación que viene a cazar—.
        const revisar = (obj: Record<string, unknown>, ruta: string) => {
          for (const [nombre, valor] of Object.entries(obj)) {
            if (ruta === "" && nombre === "raiz") continue;
            if (typeof valor === "function") {
              let clave: readonly unknown[];
              try {
                clave = (valor as Fn)(EMPRESA, ...RELLENO);
              } catch (e) {
                // Nada se da por bueno sin mirarlo: una clave que no se puede construir acá es
                // una clave que esta prueba NO está vigilando, y eso se dice, no se silencia.
                noRevisadas.push(`${modulo}${ruta}.${nombre} (${String(e)})`);
                continue;
              }
              if (!Array.isArray(clave)) continue;
              if (!esPrefijo(raiz, clave)) {
                rotas.push(`${modulo}${ruta}.${nombre} → ${JSON.stringify(clave.slice(0, 3))}`);
              }
            } else if (typeof valor === "object" && valor !== null) {
              revisar(valor as Record<string, unknown>, `${ruta}.${nombre}`);
            }
          }
        };
        revisar(catalogo, "");
        expect(noRevisadas).toEqual([]);

        const deuda = DEUDA_CONOCIDA[modulo];
        if (deuda !== undefined) {
          // El trinquete: el número no puede subir, y si baja hay que actualizarlo acá.
          expect(rotas.length, `${modulo}: la deuda cambió. ${rotas.slice(0, 4).join(" · ")}`).toBe(
            deuda,
          );
          return;
        }
        // Si esto sale rojo: la empresa va SEGUNDA, siempre. `["cxp", empresaId, "lotes", …]`.
        expect(rotas).toEqual([]);
      });
    });
  }
});
