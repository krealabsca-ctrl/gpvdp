/**
 * La tijera del año: resultado acumulado, y las dos formas de terminarlo.
 *
 * El idioma visual es el mismo que el de la senda del mes, para que no haya que aprenderlo dos
 * veces: lo que de verdad pasó va SÓLIDO, lo proyectado PUNTEADO y la meta en DORADO. De ahí
 * salen los colores — el ritmo es la prolongación literal de lo real («seguimos como vamos»),
 * así que lleva su mismo color punteado; el plan es una meta, así que lleva el dorado.
 */

import {
  CartesianGrid,
  Line,
  LineChart,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";

import { formatMoneda } from "@/lib/format";
import type { EscenarioOutlook, MesDelAnio } from "@/api/bancos";
import { useChartColors } from "@/features/bancos/components/chartColors";
import { armarSenda, escalaDelEje, etiquetaDelMes, topeDeLaSenda, type PuntoDelAnio } from "@/features/bancos/sendaDelAnio";

export function CierreDelAnioChart({
  meses,
  plan,
  ritmo,
  soloGasto,
}: {
  meses: MesDelAnio[];
  plan: EscenarioOutlook;
  ritmo: EscenarioOutlook;
  /** Recortado a un área la curva es de GASTO acumulado: ahí no hay ingreso que restar. */
  soloGasto?: boolean;
}) {
  const c = useChartColors();
  const s = armarSenda(meses, plan, ritmo, soloGasto);
  const { divisor, sufijo } = escalaDelEje(topeDeLaSenda(s.puntos));
  // La curva de un área es de gasto: llamarla «lo que va» dejaría al lector creyendo que mira
  // un resultado, que es el error que todo este modo existe para evitar.
  const etiquetaReal = s.soloGasto ? "Lo que lleva gastado" : "Lo que va";

  return (
    <div className="flex flex-col gap-3">
      {/* LA BRECHA, EN PALABRAS. El gráfico la muestra como un ancho; acá va el monto, porque
          un ancho no se puede llevar a una junta. */}
      {s.hayPlan && s.hayRitmo && (
        <p className="text-sm text-content-muted">
          Entre un escenario y otro hay{" "}
          <span className="font-semibold tabular-nums text-content">
            {formatMoneda(String(Math.abs(s.brecha)))}
          </span>
          {textoDeLaBrecha(s.brecha, s.soloGasto)}
        </p>
      )}

      <div style={{ width: "100%", height: 300 }}>
        <ResponsiveContainer>
          <LineChart data={s.puntos} margin={{ top: 10, right: 16, bottom: 0, left: 4 }}>
            <CartesianGrid stroke={c.grid} vertical={false} />
            <XAxis
              dataKey="etiqueta"
              tick={{ fontSize: 10.5, fill: c.tick }}
              axisLine={{ stroke: c.grid }}
              tickLine={false}
            />
            <YAxis
              tick={{ fontSize: 10.5, fill: c.tick }}
              tickFormatter={(v: number) => `${Math.round(v / divisor)}${sufijo}`}
              axisLine={false}
              tickLine={false}
              width={52}
            />
            {/* El cero se marca aparte: con resultados negativos, saber de qué lado está la
                curva es el dato, y una marca más del enrejado no lo dice. */}
            <ReferenceLine y={0} stroke={c.tick} strokeWidth={1} />
            {s.bifurca && (
              <ReferenceLine
                x={etiquetaDelMes(s.bifurca)}
                stroke={c.tick}
                strokeDasharray="2 3"
                label={{ value: "hoy", position: "top", fontSize: 9.5, fill: c.tick }}
              />
            )}
            <Tooltip content={<TooltipCierre etiquetaReal={etiquetaReal} />} cursor={{ stroke: c.tick, strokeDasharray: "3 3" }} />
            {s.hayPlan && (
              <Line
                type="monotone"
                dataKey="plan"
                name="Si se cumple el plan"
                stroke={c.oro}
                strokeWidth={2}
                strokeDasharray="5 4"
                dot={false}
                activeDot={{ r: 4, strokeWidth: 2 }}
              />
            )}
            {s.hayRitmo && (
              <Line
                type="monotone"
                dataKey="ritmo"
                name="Si seguimos como vamos"
                stroke={c.ingreso}
                strokeWidth={2}
                strokeDasharray="5 4"
                dot={false}
                activeDot={{ r: 4, strokeWidth: 2 }}
              />
            )}
            <Line
              type="monotone"
              dataKey="real"
              name={etiquetaReal}
              stroke={c.ingreso}
              strokeWidth={2.5}
              dot={false}
              activeDot={{ r: 4.5, strokeWidth: 2 }}
            />
          </LineChart>
        </ResponsiveContainer>
      </div>

      <Leyenda c={c} hayPlan={s.hayPlan} hayRitmo={s.hayRitmo} etiquetaReal={etiquetaReal} />
    </div>
  );
}

function Leyenda({
  c,
  hayPlan,
  hayRitmo,
  etiquetaReal,
}: {
  c: ReturnType<typeof useChartColors>;
  hayPlan: boolean;
  hayRitmo: boolean;
  etiquetaReal: string;
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-xs text-content-muted">
      <Marca color={c.ingreso} solida label={etiquetaReal} />
      {hayPlan && <Marca color={c.oro} label="Si se cumple el plan" />}
      {hayRitmo && <Marca color={c.ingreso} label="Si seguimos como vamos" />}
    </div>
  );
}

function Marca({ color, label, solida }: { color: string; label: string; solida?: boolean }) {
  return (
    <span className="flex items-center gap-1.5">
      <svg width="20" height="8" aria-hidden="true">
        <line
          x1="0"
          y1="4"
          x2="20"
          y2="4"
          stroke={color}
          strokeWidth={solida ? 2.5 : 2}
          strokeDasharray={solida ? undefined : "5 4"}
        />
      </svg>
      {label}
    </span>
  );
}

function TooltipCierre({
  active,
  payload,
  etiquetaReal,
}: {
  active?: boolean;
  payload?: ReadonlyArray<{ payload: PuntoDelAnio }>;
  etiquetaReal?: string;
}) {
  const p = payload?.[0]?.payload;
  if (!active || !p) return null;
  return (
    <div className="rounded-lg border border-border bg-surface-raised px-3 py-2 text-xs shadow-lifted">
      <p className="mb-1 font-bold">{p.etiqueta}</p>
      {p.real !== null && <Fila etiqueta={etiquetaReal ?? "Acumulado"} valor={p.real} />}
      {p.real === null && p.plan !== null && <Fila etiqueta="Si se cumple el plan" valor={p.plan} />}
      {p.real === null && p.ritmo !== null && <Fila etiqueta="Si seguimos como vamos" valor={p.ritmo} />}
    </div>
  );
}

function Fila({ etiqueta, valor }: { etiqueta: string; valor: number }) {
  return (
    <p className="flex justify-between gap-6">
      <span className="text-content-muted">{etiqueta}</span>
      <span className="font-semibold tabular-nums">{formatMoneda(String(valor))}</span>
    </p>
  );
}

/**
 * Qué significa la brecha, que NO es lo mismo en la empresa que en un área.
 *
 * Para la empresa la brecha es de resultado y un ritmo por encima del plan es una buena noticia.
 * Para un área es de gasto y la lectura se da vuelta: gastar por encima de lo presupuestado es
 * exactamente lo contrario. Con el texto del total, el área que más se pasa sería la felicitada.
 */
function textoDeLaBrecha(brecha: number, soloGasto: boolean): string {
  if (brecha === 0) return ".";
  if (soloGasto) {
    // brecha = gasto del plan − gasto del ritmo. Negativa: el ritmo gasta más que el plan.
    return brecha < 0
      ? " — al ritmo actual el área termina gastando más de lo presupuestado."
      : " — al ritmo actual el área termina gastando menos de lo presupuestado.";
  }
  return brecha > 0
    ? " — el plan promete más de lo que da el ritmo actual."
    : " — el ritmo actual va por encima de lo planeado.";
}
