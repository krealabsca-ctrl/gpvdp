/**
 * Marcar contratos sueltos en la lista de cartera para pasarlos a un gestor.
 *
 * Vive aparte de la pantalla para poder probarlo: lo que se marca decide a quién se le cambia
 * el dueño, y equivocarse ahí no se nota hasta que la cartera aparece mal repartida.
 *
 * La selección guarda NÚMEROS de contrato, que es lo que el servidor espera y lo que el usuario
 * ve en pantalla; un id interno no se puede contrastar a ojo contra la lista.
 */

/** Marca el contrato si no estaba, lo desmarca si estaba. */
export function alternar(marcados: readonly string[], numero: string): string[] {
  return marcados.includes(numero) ? marcados.filter((n) => n !== numero) : [...marcados, numero];
}

/** Añade los de la página sin perder lo que ya estaba marcado ni repetir. */
export function marcarLaPagina(marcados: readonly string[], numeros: readonly string[]): string[] {
  const faltan = numeros.filter((n) => !marcados.includes(n));
  return [...marcados, ...faltan];
}

/** Quita los de la página y deja intacto lo demás. */
export function quitarLaPagina(marcados: readonly string[], numeros: readonly string[]): string[] {
  return marcados.filter((n) => !numeros.includes(n));
}

/**
 * La casilla del encabezado. Una página vacía NO está marcada: si devolviera `true`, la casilla
 * saldría activa sin que haya nada seleccionado.
 */
export function laPaginaEstaMarcada(marcados: readonly string[], numeros: readonly string[]): boolean {
  return numeros.length > 0 && numeros.every((n) => marcados.includes(n));
}
