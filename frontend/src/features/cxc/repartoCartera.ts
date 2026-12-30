/**
 * Las dos decisiones del recuadro que reparte cartera, fuera de la pantalla para poder probarlas.
 *
 * Nacieron de lo que reportó la Jefatura el 23-dic-2026: «ya asigné un gestor, pero necesito
 * reasignar parte de esa cartera, no contaba con un botón para reasignar». El sistema SÍ podía
 * pisar al dueño anterior; lo que no hacía era decirlo ni llamarlo por su nombre.
 */

/** A quién se le quita. El número manda; el nombre solo aparece si el filtro lo deja claro. */
export function aQuienSeLeQuita(p: {
  /** Cuántos contratos marcó el usuario a mano. Con marcas, el lote no entra. */
  marcados: number;
  /** Cuántos de los filtrados ya tienen gestor (viene del resumen del servidor). */
  conGestor: number;
  /** El gestor por el que está filtrando, si filtró por uno. */
  nombreDelFiltro?: string;
}): { cuantos: number; nombre: string; esReasignar: boolean } {
  // Con contratos marcados a mano no se sabe cuáles de ESOS tienen dueño: el resumen mide todo
  // el filtro, no la selección. Antes que decir un número que no corresponde, no se dice.
  const cuantos = p.marcados > 0 ? 0 : p.conGestor;
  return { cuantos, nombre: cuantos > 0 ? (p.nombreDelFiltro ?? "") : "", esReasignar: cuantos > 0 };
}

/** El texto del botón. «Reasignar» cuando lo que se mueve ya es de alguien. */
export function textoDelBoton(p: {
  mutando: boolean;
  confirmando: boolean;
  marcados: number;
  total: number;
  esReasignar: boolean;
}): string {
  const n = (x: number) => x.toLocaleString("es-CR");
  const verbo = p.esReasignar ? "Reasignar" : "Asignar";
  if (p.mutando) return p.esReasignar ? "Reasignando…" : "Asignando…";
  // El segundo clic de los lotes grandes no cambia de verbo: lo que confirma es el número.
  if (p.confirmando) return `Sí, pasarle los ${n(p.marcados > 0 ? p.marcados : p.total)}`;
  if (p.marcados > 0) return `${verbo} ${n(p.marcados)} marcado${p.marcados === 1 ? "" : "s"}`;
  return `${verbo} ${n(p.total)} contrato${p.total === 1 ? "" : "s"}`;
}
