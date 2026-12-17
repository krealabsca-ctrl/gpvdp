/**
 * El riesgo de separar «Cargar presupuesto» de «Control presupuestario» (15-dic-2026) no es que la
 * pantalla nueva se vea mal: es que NO SE PUEDA LLEGAR A ELLA. Una página registrada en el router
 * y olvidada en el menú existe solo para quien teclee la URL, y el formulario de carga del
 * presupuesto se volvería invisible para todo el mundo.
 *
 * Por eso lo que se prueba acá es el camino, no el aspecto: que la entrada esté en el menú y que
 * apunte a la ruta que el router registra.
 *
 * El permiso que pide CAMBIÓ el 15-dic-2026 (mig 0138). Al separarla del control pedía
 * `bancos.ver_control`, por herencia de cuando el formulario vivía al pie de esa pantalla; eso le
 * ofrecía la pantalla a todo el que pudiera LEER el presupuesto —Supervisor, Auxiliar, Gerencia
 * General, Auditor— y ninguno de ellos podía guardar: el servidor les rechazaba el botón. Ahora
 * pide el permiso de CARGAR. Nadie pierde un acceso que tuviera: pierden una pantalla que no
 * podían usar.
 */
import { describe, expect, it } from "vitest";
import { MODULES } from "@/app/nav";
const paginas = MODULES.flatMap((g) => g.pages ?? []);
describe("el menú lleva a «Cargar presupuesto»", () => {
  it("la entrada existe y apunta a la ruta que registra el router", () => {
    const entrada = paginas.find((p) => p.to === "/presupuesto/administrar");
    expect(entrada, "la pantalla quedaría inalcanzable desde el menú").toBeDefined();
    expect(entrada?.label).toBe("Cargar presupuesto");
  });
  it("PIDE EL PERMISO DE CARGAR, NO EL DE VER", () => {
    const admin = paginas.find((p) => p.to === "/presupuesto/administrar");
    const control = paginas.find((p) => p.to === "/control");
    // Leer el presupuesto y declararlo son dos cosas distintas: con el permiso de leer, la
    // pantalla se le ofrecía a cuatro roles que no podían guardar nada en ella.
    expect(admin?.permiso).toBe("bancos.cargar_presupuesto");
    expect(control?.permiso).toBe("bancos.ver_control");
    expect(admin?.permiso).not.toBe(control?.permiso);
  });

  it("las pantallas de LECTURA siguen con el permiso de leer", () => {
    // El corte es entre leer y cargar, no entre pantallas: quien podía mirar el control y el
    // cierre del año los sigue mirando igual.
    for (const ruta of ["/control", "/outlook"]) {
      expect(paginas.find((p) => p.to === ruta)?.permiso, ruta).toBe("bancos.ver_control");
    }
  });
  it("queda en el mismo grupo que el control, no suelta en otro módulo", () => {
    const grupoAdmin = MODULES.find((g) =>
      (g.pages ?? []).some((p) => p.to === "/presupuesto/administrar"),
    );
    const grupoControl = MODULES.find((g) =>
      (g.pages ?? []).some((p) => p.to === "/control"),
    );
    expect(grupoAdmin?.id).toBe(grupoControl?.id);
  });
});
