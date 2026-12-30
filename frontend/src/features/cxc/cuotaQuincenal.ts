/**
 * La cuota del archivo es MENSUAL, aunque el cobro sea quincenal.
 *
 * «Son dos cobros al mes, pero la cuota viene mensual, esa es la diferencia» (Jefatura de
 * Cobros, 22-dic-2026). Un contrato quincenal con cuota ₡20.000 se cobra ₡10.000 el día 15 y
 * ₡10.000 el 30. Mostrar «₡20.000 · Quincenal» a secas se lee como ₡20.000 cada quincena, que
 * es el doble de lo que se le cobra al cliente, y era justamente la confusión que hizo que la
 * deuda de estos contratos saliera duplicada.
 *
 * El generador parte la cuota igual que esto, con el resto en la segunda quincena.
 */
import { toNumber } from "@/lib/format";

/** La modalidad cobra dos veces al mes. El catálogo lo dice por nombre; no hay otro dato en la lista. */
export function esQuincenal(modalidad: string | null | undefined): boolean {
  return (modalidad || "").trim().toLocaleLowerCase("es-CR") === "quincenal";
}

/**
 * Lo que lleva CADA cobro. Para todo lo que no es quincenal, la cuota entera.
 *
 * Devuelve texto y no número porque es lo que `formatMoneda` consume, y porque el dinero no
 * viaja en punto flotante por el resto del sistema.
 */
export function montoPorCobro(cuota: string, modalidad: string | null | undefined): string {
  if (!esQuincenal(modalidad)) return cuota;
  // La primera quincena: la mitad redondeada a céntimos, igual que el generador.
  return (Math.round((toNumber(cuota) / 2) * 100) / 100).toFixed(2);
}
