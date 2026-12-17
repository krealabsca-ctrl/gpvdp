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
import { useLogoDeEmpresa, useMarcaDeEmpresa } from "@/features/bancos/hooks";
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

/** Lo que dice la pestaña cuando todavía no hay empresa: el login y el selector. */
const TITULO_DEL_GRUPO = "Finance Group VDP — ERP";
/** La insignia del grupo, el archivo de `index.html`. Es a donde se vuelve siempre. */
const ICONO_DEL_GRUPO = "/favicon.svg";

export function EmpresaTheme() {
  const { empresaActiva } = useAuth();
  const { data: marca } = useMarcaDeEmpresa();
  const logoUrl = useLogoDeEmpresa();

  // El slug de respaldo, para que no parpadee mientras llega la marca de verdad.
  useEffect(() => {
    document.documentElement.dataset.empresa = empresaSlug(empresaActiva?.nombre);
  }, [empresaActiva?.nombre]);

  // ── LA PESTAÑA DEL NAVEGADOR (14-dic-2026) ──────────────────────────────────────────────────
  //
  // Qué estaba mal: el <link rel="icon"> de `index.html` es un archivo fijo —la insignia verde
  // del grupo— y el <title> decía siempre lo mismo. Así que la ventana mostraba DOS marcas a la
  // vez: la barra con el logotipo de la empresa y, dos centímetros más arriba, la pestaña con la
  // insignia genérica. Y quien trabaja con dos empresas abiertas en dos pestañas las veía
  // idénticas, sin forma de saber cuál era cuál sin entrar a mirar.
  //
  // Por qué no se arregla en `index.html`: el logotipo se sirve desde un endpoint AUTENTICADO y
  // por empresa activa. Un <link> no manda encabezados, así que una URL directa daría 401. Hay
  // que apuntarlo al blob que el cliente ya bajó con el token, y eso solo se puede hacer desde
  // acá. La segunda descarga no existe: el endpoint responde `Cache-Control: private, max-age=300`
  // y el navegador la sirve de su caché.
  useEffect(() => {
    document.title = empresaActiva?.nombre
      ? `${empresaActiva.nombre} · ${TITULO_DEL_GRUPO}`
      : TITULO_DEL_GRUPO;
    return () => {
      document.title = TITULO_DEL_GRUPO;
    };
  }, [empresaActiva?.nombre]);

  // El ícono se copia a un `data:` en vez de apuntar al blob. El blob lo revoca su propio hook al
  // desmontarse o al cambiar de empresa, y una pestaña apuntando a una URL ya revocada no se queda
  // con el ícono anterior: se queda sin ninguno. Un `data:` no depende del ciclo de vida de nadie.
  // (El navegador trata el ícono como imagen, así que un SVG subido tampoco ejecuta nada acá.)
  useEffect(() => {
    const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
    if (!link) return;
    // Sin logotipo propio queda la insignia del grupo, que es el estado normal de una empresa
    // recién instalada, no un error.
    const alGrupo = () => {
      link.type = "image/svg+xml";
      link.href = ICONO_DEL_GRUPO;
    };
    if (!logoUrl) {
      alGrupo();
      return;
    }
    let vivo = true;
    void (async () => {
      try {
        const bytes = await fetch(logoUrl).then((r) => r.blob());
        const dato = await new Promise<string>((listo, falla) => {
          const lector = new FileReader();
          lector.onload = () => listo(String(lector.result));
          lector.onerror = () => falla(lector.error);
          lector.readAsDataURL(bytes);
        });
        if (!vivo) return;
        link.type = marca?.logo_tipo ?? "";
        link.href = dato;
      } catch {
        // Un logotipo que no se pudo leer deja la insignia del grupo, igual que si no hubiera.
        if (vivo) alGrupo();
      }
    })();
    return () => {
      vivo = false;
      alGrupo();
    };
  }, [logoUrl, marca?.logo_tipo]);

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
