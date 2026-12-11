/**
 * Aplica el color de marca de la EMPRESA activa a las variables CSS de acento (mig 0126).
 *
 * ── QUÉ CAMBIÓ ───────────────────────────────────────────────────────────────────────────────
 *
 * Antes esto seteaba `data-empresa` en <html> y el color salía de tres bloques escritos a mano en
 * `index.css`, elegidos leyendo el NOMBRE de la empresa: `if (nombre.includes("coopeprofa"))`.
 * Una empresa nueva no tenía forma de tener su color sin que un programador tocara el CSS.
 *
 * Ahora el color es un dato de la empresa y se escribe en las variables directamente. Los bloques
 * `[data-empresa]` del CSS quedaron como RESPALDO: siguen aplicándose mientras la respuesta del
 * servidor no llega, así que las tres empresas conocidas no parpadean en verde al entrar.
 *
 * ── EL ORDEN IMPORTA ─────────────────────────────────────────────────────────────────────────
 *
 * Las variables se escriben en el elemento <html> (estilo en línea), que gana sobre cualquier
 * regla del CSS. Por eso hay que LIMPIARLAS cuando la empresa no tiene color propio: si solo se
 * escribieran, al cambiar de una empresa con marca a otra sin marca quedaría pegado el color de
 * la anterior.
 */

import { useEffect } from "react";
import { useAuth } from "@/features/auth/AuthContext";
import { useMarcaDeEmpresa } from "@/features/bancos/hooks";
import { paletaDeMarca } from "@/lib/colorMarca";

/** Deriva el slug de respaldo desde el nombre. Solo cubre el parpadeo inicial. */
function empresaSlug(nombre: string | null | undefined): string {
  const n = (nombre ?? "").toLowerCase();
  if (n.includes("coopeprofa")) return "coopeprofa";
  if (n.includes("memorial")) return "memorialpets";
  return "vdp";
}

/** Las variables que esta capa gobierna. Se limpian juntas o no se limpia ninguna. */
const VARS = ["--accent", "--accent-hover", "--accent-fg"] as const;

export function EmpresaTheme() {
  const { empresaActiva } = useAuth();
  const { data: marca } = useMarcaDeEmpresa();

  // El slug de respaldo, para que no parpadee mientras llega la marca de verdad.
  useEffect(() => {
    document.documentElement.dataset.empresa = empresaSlug(empresaActiva?.nombre);
  }, [empresaActiva?.nombre]);

  useEffect(() => {
    const raiz = document.documentElement;
    const paleta = marca?.color_marca ? paletaDeMarca(marca.color_marca) : null;

    // Sin color propio (o con un hex ilegible) se limpian las variables y manda el CSS: el verde
    // del grupo, o el respaldo por `data-empresa`. Un color roto NO puede dejar la aplicación sin
    // acento.
    if (!paleta) {
      for (const v of VARS) raiz.style.removeProperty(v);
      return;
    }

    // El modo oscuro se mira en vivo: la clase `dark` la pone el ThemeToggle sobre el mismo
    // elemento, así que hay que volver a escribir las variables cuando cambia.
    const aplicar = () => {
      const oscuro = raiz.classList.contains("dark");
      raiz.style.setProperty("--accent", oscuro ? paleta.oscuro : paleta.claro);
      raiz.style.setProperty("--accent-hover", oscuro ? paleta.oscuroHover : paleta.claroHover);
      raiz.style.setProperty("--accent-fg", oscuro ? paleta.oscuroFg : paleta.claroFg);
    };
    aplicar();

    const obs = new MutationObserver(aplicar);
    obs.observe(raiz, { attributes: true, attributeFilter: ["class"] });
    return () => obs.disconnect();
  }, [marca?.color_marca]);

  return null;
}
