import { describe, expect, it } from "vitest";
import { avisoDeCorteMandado } from "@/features/cxp/dominio";

/**
 * QUÉ SE LE DICE A TESORERÍA DESPUÉS DE MANDAR EL CORTE (7-dic-2026).
 *
 * El caso que importa es el CERO, y no es el raro: hoy, en la base de producción, ninguna cuenta
 * activa tiene `cxp.aprobar_lote` —solo el admin, por bypass—. O sea que el primer «mandar a
 * aprobar» de verdad le va a avisar a nadie, y un «listo» a secas dejaría a tesorería esperando
 * una respuesta que nadie pidió.
 */
describe("avisoDeCorteMandado", () => {
  it("con cero avisados dice que no se le avisó a nadie, y dónde se arregla", () => {
    const a = avisoDeCorteMandado(0);
    expect(a.texto).toMatch(/no se le avisó a nadie/i);
    // DÓNDE se arregla: el problema no está en esta pantalla sino en el permiso.
    expect(a.texto).toMatch(/Usuarios/);
    // No se canta victoria: el corte quedó mandado, pero falta la mitad del asunto.
    expect(a.tono).toBe("info");
  });

  it("con cero avisados NO deja de decir que el corte quedó mandado", () => {
    // La transición SÍ pasó. Si el mensaje solo hablara del correo, tesorería creería que el
    // corte no salió y lo volvería a mandar.
    expect(avisoDeCorteMandado(0).texto).toMatch(/quedó esperando a la gerencia/i);
  });

  it("con uno habla en singular", () => {
    const a = avisoDeCorteMandado(1);
    expect(a.texto).toContain("1 persona.");
    expect(a.texto).not.toContain("1 personas");
    expect(a.tono).toBe("success");
  });

  it("con varios dice cuántos", () => {
    const a = avisoDeCorteMandado(3);
    expect(a.texto).toContain("3 personas");
    expect(a.tono).toBe("success");
  });

  it("un número imposible se trata como cero y no como éxito", () => {
    // Defensa barata: el servidor nunca manda negativos, pero un «se le avisó a -1 personas»
    // sería peor que el mensaje de cero.
    expect(avisoDeCorteMandado(-1).tono).toBe("info");
  });
});
