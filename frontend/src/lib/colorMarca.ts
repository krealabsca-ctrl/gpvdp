/**
 * Deriva la paleta de acento a partir de UN color de marca (mig 0126).
 *
 * ── POR QUÉ UN SOLO COLOR ────────────────────────────────────────────────────────────────────
 *
 * Quien carga la marca de una empresa tiene el hex de su logotipo, no una teoría del contraste.
 * Si se le pidieran tres colores —claro, oscuro y el del texto encima— tarde o temprano alguien
 * pone un amarillo con texto blanco y deja ilegible la mitad de los botones del sistema, y el
 * problema aparece en la pantalla de otra persona.
 *
 * Así que se pide uno y acá se derivan:
 *
 *   · el acento para modo CLARO: el color tal cual, oscurecido si es tan claro que se perdería
 *     sobre el fondo blanco de la aplicación;
 *   · el acento para modo OSCURO: una versión aclarada, porque el color de un logotipo suele
 *     estar pensado sobre papel blanco y sobre fondo negro queda apagado;
 *   · el color del TEXTO encima: blanco o negro, el que contraste.
 *
 * ── EL CONTRASTE SE MIDE, NO SE ESTIMA ───────────────────────────────────────────────────────
 *
 * La luminancia relativa es la de WCAG, con su corrección gamma. La cuenta ingenua —promediar
 * R, G y B— da que un verde puro (#00FF00) es «oscuro» y le pone texto blanco encima, cuando en
 * realidad es de los colores más luminosos que hay y pide texto negro.
 */

/** Un color en RGB, 0-255. */
interface RGB {
  r: number;
  g: number;
  b: number;
}

/** «#RRGGBB» → {r,g,b}. Devuelve null si no es un hex de 6 dígitos. */
export function hexARgb(hex: string): RGB | null {
  const v = hex.trim().replace(/^#/, "");
  if (!/^[0-9a-fA-F]{6}$/.test(v)) return null;
  return {
    r: parseInt(v.slice(0, 2), 16),
    g: parseInt(v.slice(2, 4), 16),
    b: parseInt(v.slice(4, 6), 16),
  };
}

/**
 * Luminancia relativa (WCAG 2.1), 0 = negro, 1 = blanco.
 *
 * La corrección gamma no es un adorno: sin ella el verde puro se clasifica mal y termina con
 * texto blanco encima, que es exactamente lo que esta función existe para evitar.
 */
export function luminancia({ r, g, b }: RGB): number {
  const canal = (c: number) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * canal(r) + 0.7152 * canal(g) + 0.0722 * canal(b);
}

/** Mezcla hacia el blanco (`hacia` = 1) o hacia el negro (`hacia` = 0). `cuanto` entre 0 y 1. */
function mezclar({ r, g, b }: RGB, hacia: 0 | 1, cuanto: number): RGB {
  const destino = hacia === 1 ? 255 : 0;
  const m = (c: number) => Math.round(c + (destino - c) * cuanto);
  return { r: m(r), g: m(g), b: m(b) };
}

/** «r g b», que es el formato que esperan las variables CSS de este proyecto. */
function aTokenCSS({ r, g, b }: RGB): string {
  return `${r} ${g} ${b}`;
}

/** La paleta derivada, lista para escribir en las variables CSS. */
export interface PaletaDeMarca {
  /** Acento en modo claro, como «r g b». */
  claro: string;
  claroHover: string;
  /** Texto encima del acento en modo claro. */
  claroFg: string;
  /** Acento en modo oscuro. */
  oscuro: string;
  oscuroHover: string;
  oscuroFg: string;
}

/**
 * Deriva la paleta completa desde el color de marca.
 *
 * Devuelve null si el hex no es válido: quien llama entonces deja los tokens como están y la
 * aplicación usa el verde del grupo. Un color roto NO puede dejar la pantalla sin acento.
 */
export function paletaDeMarca(hex: string): PaletaDeMarca | null {
  const base = hexARgb(hex);
  if (!base) return null;

  const lum = luminancia(base);

  // ── MODO CLARO ──
  // Sobre fondo blanco, un color muy luminoso (amarillos, cian claros) desaparece: se oscurece
  // para que se vea. El umbral 0.5 es el punto donde un color deja de leerse sobre blanco.
  const claro = conContrasteSuficiente(lum > 0.5 ? mezclar(base, 0, (lum - 0.5) * 1.1) : base);
  // El hover va un paso más oscuro, que es lo que hace el resto del sistema.
  const claroHover = mezclar(claro, 0, 0.18);

  // ── MODO OSCURO ──
  // Sobre fondo casi negro pasa lo contrario: un color oscuro se pierde. Se aclara.
  const oscuro = conContrasteSuficiente(lum < 0.35 ? mezclar(base, 1, 0.45 - lum) : base);
  const oscuroHover = mezclar(oscuro, 1, 0.18);

  return {
    claro: aTokenCSS(claro),
    claroHover: aTokenCSS(claroHover),
    claroFg: textoEncimaDe(claro),
    oscuro: aTokenCSS(oscuro),
    oscuroHover: aTokenCSS(oscuroHover),
    oscuroFg: textoEncimaDe(oscuro),
  };
}

/** Razón de contraste WCAG entre dos colores. 1 = iguales, 21 = blanco contra negro. */
export function contrasteEntre(a: RGB, b: RGB): number {
  const la = luminancia(a);
  const lb = luminancia(b);
  const [alto, bajo] = la > lb ? [la, lb] : [lb, la];
  return (alto + 0.05) / (bajo + 0.05);
}

const BLANCO: RGB = { r: 255, g: 255, b: 255 };
/** El mismo slate-900 que usa el texto del sistema. */
const NEGRO: RGB = { r: 15, g: 23, b: 42 };

/** El mínimo de WCAG para texto normal. */
const CONTRASTE_MINIMO = 4.5;

/**
 * Empuja el color hasta que el texto encima se lea, y devuelve el color corregido.
 *
 * ── POR QUÉ NO ALCANZA CON ELEGIR BLANCO O NEGRO ─────────────────────────────────────────────
 *
 * Hay una franja de colores medios —un amarillo ya oscurecido, un gris 50 %— donde NINGUNO de los
 * dos llega a 4,5:1. Elegir «el mejor de los dos» ahí deja un botón con 2,7:1, que es ilegible.
 * Lo encontró la prueba de contraste con `#FFE600`, no la intuición: a ojo el color se veía bien.
 *
 * La salida es mover el FONDO, no el texto: se oscurece (o se aclara) de a poco hasta que alguno
 * de los dos textos llegue al mínimo. El color se aleja un poco del de marca, pero la alternativa
 * es un botón que no se puede leer.
 */
function conContrasteSuficiente(c: RGB): RGB {
  const mejor = (x: RGB) => Math.max(contrasteEntre(x, BLANCO), contrasteEntre(x, NEGRO));
  if (mejor(c) >= CONTRASTE_MINIMO) return c;

  // Se prueba en las dos direcciones y gana la que menos deforme el color: para un amarillo
  // conviene oscurecer, para un azul medio conviene aclarar.
  for (let paso = 0.05; paso <= 1; paso += 0.05) {
    const haciaNegro = mezclar(c, 0, paso);
    if (mejor(haciaNegro) >= CONTRASTE_MINIMO) return haciaNegro;
    const haciaBlanco = mezclar(c, 1, paso);
    if (mejor(haciaBlanco) >= CONTRASTE_MINIMO) return haciaBlanco;
  }
  return c;
}

/**
 * Blanco o el slate oscuro encima del color: el que MÁS contraste dé.
 *
 * Se compara el contraste real en vez de partir la luminancia por un umbral: un umbral acierta en
 * casi todos los colores y falla justo en la franja media, que es donde más se nota.
 */
export function textoEncimaDe(c: RGB): string {
  return contrasteEntre(c, NEGRO) >= contrasteEntre(c, BLANCO)
    ? aTokenCSS(NEGRO)
    : aTokenCSS(BLANCO);
}
