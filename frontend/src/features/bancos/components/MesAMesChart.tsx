/**
 * Ingreso (o gasto) mes a mes: barras de lo que pasó, línea de lo que se había prometido.
 *
 * ── POR QUÉ DOS GRÁFICOS Y NO UNO CON LAS DOS SERIES ────────────────────────────────────────
 *
 * Porque ingreso y gasto no son del mismo tamaño. En Valle de Paz el ingreso es varias veces el
 * gasto: compartiendo eje, las barras de gasto quedan pegadas al suelo y su desvío contra el
 * presupuesto —que es justo lo que un gerente de área viene a ver— deja de poder leerse. Cada
 * serie con su propia escala muestra las dos variaciones.
 */

import {
  Bar,
  CartesianGrid,
  Cell,
  ComposedChart,
  Line,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";

import { formatMoneda } from "@/lib/format";
import type { MesDelAnio } from "@/api/bancos";
import { useChartColors } from "@/features/bancos/components/chartColors";
import { barrasDelAnio, escalaDelEje, topeDeLasBarras, type BarraDelMes } from "@/features/bancos/sendaDelAnio";

export function MesAMesChart({
  meses,
  serie,
  titulo,
}: {
  meses: MesDelAnio[];
  serie: "INGRESO" | "GASTO";
  titulo: string;
}) {
  const c = useChartColors();
  const datos = barrasDelAnio(meses, serie);
  const { divisor, sufijo } = escalaDelEje(topeDeLasBarras(datos));
  const color = serie === "INGRESO" ? c.ingreso : c.gasto;
  const etiquetaMeta = serie === "INGRESO" ? "Meta" : "Presupuesto";

  return (
    <div className="flex flex-col gap-2">
      <p className="text-sm font-medium text-content">{titulo}</p>
      <div style={{ width: "100%", height: 220 }}>
        <ResponsiveContainer>
          <ComposedChart data={datos} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid stroke={c.grid} vertical={false} />
            <XAxis
              dataKey="etiqueta"
              tick={{ fontSize: 10, fill: c.tick }}
              axisLine={{ stroke: c.grid }}
              tickLine={false}
              interval={0}
            />
            <YAxis
              tick={{ fontSize: 10, fill: c.tick }}
              tickFormatter={(v: number) => `${Math.round(v / divisor)}${sufijo}`}
              axisLine={false}
              tickLine={false}
              width={46}
            />
            <Tooltip
              content={<TooltipMes etiquetaMeta={etiquetaMeta} />}
              cursor={{ fill: c.grid, fillOpacity: 0.35 }}
            />
            <Bar dataKey="real" name="Real" fill={color} radius={[2, 2, 0, 0]} maxBarSize={26}>
              {/* El mes en curso va a medio transcurrir: su barra es más baja que las demás por
                  los días que faltan, no por el desempeño. Se dibuja traslúcida para que no se
                  lea como una caída, y el tooltip dice a cuánto llegaría completo. */}
              {datos.map((d) => (
                <Cell key={d.periodo} fillOpacity={d.enCurso ? 0.45 : 1} />
              ))}
            </Bar>
            <Line
              type="monotone"
              dataKey="meta"
              name={etiquetaMeta}
              stroke={c.oro}
              strokeWidth={2}
              dot={{ r: 2 }}
              activeDot={{ r: 4 }}
              connectNulls={false}
            />
          </ComposedChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}

function TooltipMes({
  active,
  payload,
  etiquetaMeta,
}: {
  active?: boolean;
  payload?: ReadonlyArray<{ payload: BarraDelMes }>;
  etiquetaMeta?: string;
}) {
  const p = payload?.[0]?.payload;
  if (!active || !p) return null;
  return (
    <div className="rounded-lg border border-border bg-surface-raised px-3 py-2 text-xs shadow-lifted">
      <p className="mb-1 font-bold">{p.etiqueta}</p>
      {p.real === null ? (
        <p className="text-content-muted">Mes por venir</p>
      ) : (
        <Fila etiqueta={p.enCurso ? "Lo que va del mes" : "Real"} valor={p.real} />
      )}
      {p.proyectado !== null && <Fila etiqueta="Proyecta al cierre" valor={p.proyectado} />}
      {p.meta !== null && <Fila etiqueta={etiquetaMeta ?? "Meta"} valor={p.meta} />}
      {p.meta === null && p.real !== null && <p className="text-content-muted">Sin {(etiquetaMeta ?? "meta").toLowerCase()} declarado</p>}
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
