/**
 * La marca de la empresa: su color y su logotipo (mig 0126).
 *
 * EL PEDIDO (Director Financiero, 17-nov-2026): «tema por empresa, pero nada genérico y debe
 * permitir incorporar el logo personalizable».
 *
 * ── UN SOLO COLOR ────────────────────────────────────────────────────────────────────────────
 *
 * Se pide el color de marca y nada más. La variante para modo oscuro y el color del texto encima
 * se derivan según el contraste: si se pidieran tres, tarde o temprano alguien pone un amarillo
 * con texto blanco y deja ilegibles los botones de todo el sistema.
 *
 * ── LA MUESTRA ES EL CONTROL ─────────────────────────────────────────────────────────────────
 *
 * Un hex no se puede evaluar mirándolo. La vista previa muestra el botón real en claro y en
 * oscuro ANTES de guardar, con el texto encima ya derivado, así que se ve si se lee o no.
 */
import { useEffect, useRef, useState } from "react";

import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  useToast,
} from "@/components/ui";
import { useGuardarMarca, useLogoDeEmpresa, useMarcaDeEmpresa } from "@/features/bancos/hooks";
import { mensajeError } from "@/lib/apiError";
import { paletaDeMarca } from "@/lib/colorMarca";

/** Cómo se verá el acento, en los dos modos, antes de guardar. */
function Muestra({ color }: { color: string }) {
  const paleta = paletaDeMarca(color);
  if (!paleta) {
    return (
      <p className="text-sm text-content-muted">
        Escribí un color en formato <code>#RRGGBB</code> para ver cómo queda.
      </p>
    );
  }
  const boton = (fondo: string, texto: string) => ({
    backgroundColor: `rgb(${fondo})`,
    color: `rgb(${texto})`,
  });
  return (
    <div className="flex flex-wrap gap-6">
      {/* El fondo de cada muestra imita el de la aplicación en ese modo, porque un color se lee
          distinto sobre blanco que sobre casi negro: es justamente lo que hay que ver. */}
      <div className="rounded-xl border border-border bg-white p-4">
        <p className="mb-2 text-[11px] font-medium uppercase tracking-wider text-slate-500">
          Modo claro
        </p>
        <span
          className="inline-block rounded-lg px-4 py-2 text-sm font-medium"
          style={boton(paleta.claro, paleta.claroFg)}
        >
          Guardar
        </span>
      </div>
      <div className="rounded-xl border border-border bg-slate-900 p-4">
        <p className="mb-2 text-[11px] font-medium uppercase tracking-wider text-slate-400">
          Modo oscuro
        </p>
        <span
          className="inline-block rounded-lg px-4 py-2 text-sm font-medium"
          style={boton(paleta.oscuro, paleta.oscuroFg)}
        >
          Guardar
        </span>
      </div>
    </div>
  );
}

export function MarcaDeEmpresaPanel() {
  const toast = useToast();
  const q = useMarcaDeEmpresa();
  const logoUrl = useLogoDeEmpresa();
  const guardar = useGuardarMarca();
  const archivoRef = useRef<HTMLInputElement>(null);

  const [color, setColor] = useState("");
  useEffect(() => {
    if (q.data) setColor(q.data.color_marca);
  }, [q.data]);

  const marca = q.data;

  function onGuardarColor() {
    guardar.color.mutate(color, {
      onSuccess: () => toast.success("Color de marca guardado."),
      onError: (e) => toast.error(mensajeError(e)),
    });
  }

  function onElegirArchivo(e: React.ChangeEvent<HTMLInputElement>) {
    const f = e.target.files?.[0];
    // El input se limpia SIEMPRE: si no, elegir el mismo archivo dos veces seguidas (porque la
    // primera falló) no dispara el evento y parece que el botón no hace nada.
    e.target.value = "";
    if (!f) return;
    guardar.subirLogo.mutate(f, {
      onSuccess: () => toast.success("Logotipo cargado."),
      onError: (err) => toast.error(mensajeError(err)),
    });
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Marca de la empresa</CardTitle>
        <p className="mt-1 text-sm text-content-muted">
          El color y el logotipo de {marca?.empresa ?? "esta empresa"}. Se aplican a toda la
          aplicación para quien tenga esta empresa activa; las demás no cambian.
        </p>
      </CardHeader>

      <CardContent className="flex flex-col gap-6">
        {/* ── COLOR ────────────────────────────────────────────────────── */}
        <section className="flex flex-col gap-3">
          <h3 className="font-medium">Color</h3>
          <div className="flex flex-wrap items-end gap-3">
            {/* El selector nativo y el campo de texto escriben lo mismo: el primero para elegir
                a ojo, el segundo para pegar el hex exacto del manual de marca. */}
            <label className="flex flex-col gap-1.5">
              <span className="text-sm font-medium text-content">Elegir</span>
              <input
                type="color"
                aria-label="Elegir color de marca"
                value={/^#[0-9A-Fa-f]{6}$/.test(color) ? color : "#0F6E4E"}
                onChange={(e) => setColor(e.target.value.toUpperCase())}
                className="h-10 w-16 cursor-pointer rounded-lg border border-border bg-surface p-1"
              />
            </label>
            <Input
              label="Código"
              placeholder="#0F6E4E"
              value={color}
              onChange={(e) => setColor(e.target.value)}
              className="w-40"
            />
            <Button onClick={onGuardarColor} loading={guardar.color.isPending}>
              Guardar color
            </Button>
            {color !== "" && (
              <Button
                variant="ghost"
                onClick={() => {
                  setColor("");
                  guardar.color.mutate("", {
                    onSuccess: () => toast.success("Se quitó el color propio."),
                    onError: (e) => toast.error(mensajeError(e)),
                  });
                }}
              >
                Quitar
              </Button>
            )}
          </div>

          <Muestra color={color} />

          <p className="rounded-lg border border-border bg-surface-muted px-3 py-2 text-sm">
            Se carga <b>un solo color</b>. El tono para modo oscuro y el color del texto encima se
            calculan solos, para que ningún botón quede ilegible. Sin color propio, la empresa usa
            el verde del grupo.
          </p>
        </section>

        <hr className="border-border" />

        {/* ── LOGOTIPO ─────────────────────────────────────────────────── */}
        <section className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <h3 className="font-medium">Logotipo</h3>
            {marca?.tiene_logo ? (
              <Badge tone="positivo">cargado</Badge>
            ) : (
              <Badge tone="neutral">sin logotipo</Badge>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-4">
            {/* La muestra va sobre los DOS fondos: un logotipo con letras oscuras desaparece en
                modo oscuro, y eso hay que verlo acá y no descubrirlo después. */}
            {logoUrl && (
              <>
                <div className="rounded-xl border border-border bg-white p-3">
                  <img
                    src={logoUrl}
                    alt={`Logotipo de ${marca?.empresa ?? "la empresa"}`}
                    className="h-12 w-12 object-contain"
                  />
                </div>
                <div className="rounded-xl border border-border bg-slate-900 p-3">
                  <img
                    src={logoUrl}
                    alt={`Logotipo de ${marca?.empresa ?? "la empresa"} sobre fondo oscuro`}
                    className="h-12 w-12 object-contain"
                  />
                </div>
              </>
            )}

            <input
              ref={archivoRef}
              type="file"
              accept=".png,.jpg,.jpeg,.webp,.svg"
              onChange={onElegirArchivo}
              className="hidden"
            />
            <Button
              variant="secondary"
              onClick={() => archivoRef.current?.click()}
              loading={guardar.subirLogo.isPending}
            >
              {marca?.tiene_logo ? "Reemplazar" : "Subir logotipo"}
            </Button>
            {marca?.tiene_logo && (
              <Button
                variant="ghost"
                className="text-negativo"
                onClick={() =>
                  guardar.quitarLogo.mutate(undefined, {
                    onSuccess: () => toast.success("Se quitó el logotipo."),
                    onError: (e) => toast.error(mensajeError(e)),
                  })
                }
                loading={guardar.quitarLogo.isPending}
              >
                Quitar
              </Button>
            )}
          </div>

          <p className="rounded-lg border border-border bg-surface-muted px-3 py-2 text-sm">
            PNG, JPG, WEBP o SVG, hasta 512 KB. Reemplaza la insignia verde en la barra y en el
            selector de empresa; el nombre del sistema se mantiene al lado. Conviene un logotipo
            <b> cuadrado y con fondo transparente</b>: se dibuja en 28 px.
          </p>
        </section>
      </CardContent>
    </Card>
  );
}
