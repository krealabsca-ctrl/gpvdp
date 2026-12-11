/**
 * Logotipo de marca de Finance Group VDP.
 *
 * Marca (SVG, sin assets externos): insignia verde con un "valle" y un sol
 * dorado — evoca Valle de Paz (jardines/memorial) y unifica al grupo. Usa los
 * tokens de color (fill-accent / fill-accent-fg / fill-brand-gold), así que se
 * adapta a claro/oscuro y a un futuro color por empresa sin tocar el SVG.
 *
 * Si más adelante hay un logo oficial en archivo, se reemplaza <BrandMark/> por
 * un <img src="/logo.svg"> y listo.
 */

import { cn } from "@/lib/cn";
import { useLogoDeEmpresa, useMarcaDeEmpresa } from "@/features/bancos/hooks";

interface BrandLogoProps {
  className?: string;
  /**
   * Muestra el subtítulo de marca.
   *
   * **No enumera empresas.** Antes decía «Valle de Paz · Coopeprofa · Memorial Pets», y en la
   * pantalla de login —donde todavía no se sabe quién está entrando— eso se leía como la lista de
   * empresas a las que la persona tiene acceso: un supervisor creado en una sola empresa parecía
   * tener las tres. Las empresas de cada usuario se muestran DESPUÉS de identificarse, en el
   * selector, y ahí salen de sus membresías reales.
   */
  tagline?: boolean;
  /** Tamaño de la insignia en px (por defecto 32). */
  size?: number;
}

export function BrandLogo({ className, tagline = false, size = 32 }: BrandLogoProps) {
  return (
    <span className={cn("flex items-center gap-2.5", className)}>
      <LogoDeLaEmpresa size={size} />
      <span className="flex flex-col leading-tight">
        <span className="text-base font-semibold tracking-tight text-content">Finance Group VDP</span>
        {tagline && (
          <span className="text-[11px] font-medium uppercase tracking-wider text-content-muted">
            Sistema de registro financiero
          </span>
        )}
      </span>
    </span>
  );
}

/**
 * El logotipo de la empresa activa, o la insignia del grupo si no tiene uno cargado (mig 0126).
 *
 * ── SIEMPRE DENTRO DE UN <img> ───────────────────────────────────────────────────────────────
 *
 * El logotipo puede ser un .svg subido por una persona, y un SVG es XML que puede traer
 * `<script>`. Dentro de un <img> el navegador NO ejecuta scripts; incrustarlo en línea (por
 * ejemplo con `dangerouslySetInnerHTML` para poder re-tintarlo) sí los ejecutaría. Es uno de los
 * tres candados —los otros dos son encabezados del servidor— y el único que vive en la pantalla.
 *
 * ── EL NOMBRE DEL SISTEMA SE QUEDA ───────────────────────────────────────────────────────────
 *
 * Decisión del Director Financiero (18-nov-2026): el logo reemplaza la insignia, no el nombre.
 * Cada empresa se ve como ella misma sin perder de vista en qué sistema está.
 */
function LogoDeLaEmpresa({ size }: { size: number }) {
  const { data: marca } = useMarcaDeEmpresa();
  // El logotipo se baja con el cliente autenticado: el endpoint exige el token y un <img> no
  // manda encabezados, así que una URL directa devolvería 401.
  const url = useLogoDeEmpresa();

  // Sin logotipo —o mientras se baja— va la insignia del grupo. Es el estado normal de cualquier
  // empresa recién instalada, no un error, y evita el hueco en blanco en la barra.
  if (!url) {
    return <BrandMark size={size} />;
  }
  return (
    <img
      src={url}
      alt={marca?.empresa ?? ""}
      width={size}
      height={size}
      // `object-contain` y no `cover`: un logotipo recortado dejaría de ser el logotipo.
      className="shrink-0 rounded-lg object-contain"
      style={{ width: size, height: size }}
    />
  );
}

function BrandMark({ size }: { size: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 32 32"
      fill="none"
      aria-hidden="true"
      className="shrink-0"
    >
      <rect x="0.5" y="0.5" width="31" height="31" rx="8" className="fill-accent" />
      {/* Sol dorado */}
      <circle cx="22" cy="9.5" r="2.4" className="fill-brand-gold" />
      {/* Valle / picos */}
      <path
        d="M5 22 L12 12.5 L16.5 18 L21 11 L27 22 Z"
        className="fill-accent-fg"
        opacity="0.95"
      />
    </svg>
  );
}
