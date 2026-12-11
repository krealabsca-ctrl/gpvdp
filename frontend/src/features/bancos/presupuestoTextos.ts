/**
 * El vocabulario del control presupuestario, en UN solo lugar.
 *
 * ── Por qué existe este archivo ──────────────────────────────────────────────
 *
 * Los mismos cuatro estados se rotulaban por separado en el control de Finanzas y en «Mi
 * presupuesto»: dos listas con los mismos valores, copiadas. Mientras digan lo mismo nadie lo
 * nota; en cuanto una cambia, el jefe de área y el gerente financiero leen la misma fila con dos
 * palabras distintas y discuten sobre cuál es la buena.
 *
 * ── Por qué cambió el tono ───────────────────────────────────────────────────
 *
 * Los rótulos eran de taller: «se pasó», «cerca del tope», «no se le cobran a nadie». La Gerencia
 * General los lee en reuniones y frente a terceros, y pidió que el sistema hable como un reporte
 * financiero. No es cosmética: «se pasó» no dice si se pasó del presupuesto del mes o del rango,
 * mientras que «presupuesto excedido» nombra contra qué se excedió.
 */

/** Los cuatro estados que devuelve el servidor. */
export type EstadoPresupuesto = "SIN_PRESUPUESTO" | "EN_RANGO" | "ALERTA" | "EXCEDIDO";

/** El rótulo formal de cada estado. Es el que se muestra en pantalla y en lo exportado. */
export const ETIQUETA_ESTADO: Record<EstadoPresupuesto, string> = {
  SIN_PRESUPUESTO: "Sin presupuesto",
  EN_RANGO: "Dentro del presupuesto",
  ALERTA: "Próximo al límite",
  EXCEDIDO: "Presupuesto excedido",
};

/** La versión corta, para cuando el ancho no alcanza (chips de una tabla densa). */
export const ETIQUETA_ESTADO_CORTA: Record<EstadoPresupuesto, string> = {
  SIN_PRESUPUESTO: "Sin presupuesto",
  EN_RANGO: "En rango",
  ALERTA: "Próximo al límite",
  EXCEDIDO: "Excedido",
};

/** El tono visual de cada estado, para que los dos tableros pinten igual. */
export const TONO_ESTADO: Record<EstadoPresupuesto, "neutral" | "positivo" | "pendiente" | "negativo"> = {
  SIN_PRESUPUESTO: "neutral",
  EN_RANGO: "positivo",
  ALERTA: "pendiente",
  EXCEDIDO: "negativo",
};

/** Las opciones del filtro por estado, en el orden en que importan: primero lo que urge. */
export const FILTROS_ESTADO: { id: string; label: string }[] = [
  { id: "", label: "Todos los estados" },
  { id: "EXCEDIDO", label: "Presupuesto excedido" },
  { id: "ALERTA", label: "Próximo al límite" },
  { id: "EN_RANGO", label: "Dentro del presupuesto" },
  { id: "SIN_PRESUPUESTO", label: "Sin presupuesto" },
];

/**
 * La frase que explica contra qué se está juzgando a un área.
 *
 * Va siempre visible: un semáforo sin el criterio al lado es un color que nadie puede discutir.
 * Cuando la empresa no declaró su política, se dice —no se muestran 80 y 100 como si alguien los
 * hubiera decidido—.
 */
export function textoDeLaPolitica(aviso: string, critico: string, porDefecto: boolean): string {
  const base = `Se avisa al ${aviso} % de consumo y se marca como excedido al ${critico} %.`;
  return porDefecto ? `${base} Valores predeterminados: la empresa aún no fijó los suyos.` : base;
}

/** El rótulo de cada forma de agrupar, en singular y plural para los encabezados. */
export const AGRUPAR_POR: { id: "gerencia" | "departamento" | "sede"; label: string; titulo: string }[] = [
  { id: "gerencia", label: "Gerencia", titulo: "Gerencias" },
  { id: "departamento", label: "Departamento", titulo: "Departamentos" },
  { id: "sede", label: "Sede", titulo: "Sedes" },
];
