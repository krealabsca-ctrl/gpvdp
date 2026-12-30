/**
 * De dónde sale la comisión de un vendedor, contrato por contrato.
 *
 * Pedido por la Jefatura el 28-dic-2026 sobre un caso concreto: «hagamos el ejercicio con ella,
 * cómo hago para validar que las comisiones sean las correctas, tanto cuanto es para nuevas
 * ventas cobradas y las que son ya de los otros siguientes meses».
 *
 * EL CUADRO DA UN NÚMERO; ESTO DICE POR QUÉ ESE Y NO OTRO. Medido con Karla Arce en diciembre:
 * de ₡1.935.000 que entraron en 295 contratos suyos, solo ₡584.500 comisionan — 189 contratos
 * ya habían agotado sus cuatro cuotas y esa plata es flujo de la empresa.
 */
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { Button, EmptyState, ErrorState, LoadingState } from "@/components/ui";
import { cxcApi } from "@/api/cxc";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";
import { formatMoneda } from "@/lib/format";

/**
 * En la tabla los montos van SIN DECIMALES y las fechas abreviadas.
 *
 * Con ocho columnas en el ancho que queda, «₡40 000,00» no cabe en una línea y la celda se
 * parte en dos: medido, 848 celdas de 295 filas quedaban a doble altura, y una tabla así se
 * lee mucho peor de lo que un decimal ayuda. Las tres cifras de arriba sí llevan el monto
 * completo, y el archivo descargable lleva el número exacto, que es donde se cuadra al céntimo.
 */
function corto(v: string): string {
  const n = Number(v || 0);
  return "₡" + Math.round(n).toLocaleString("es-CR");
}

/** 2026-12-07 → 07/12/26: la fecha completa parte la celda y el año de cuatro cifras no aporta. */
function fechaCorta(iso: string): string {
  const [a, m, d] = iso.split("-");
  return a && m && d ? `${d}/${m}/${a.slice(2)}` : iso;
}

/** El rótulo de cada motivo, en las palabras que se usan al revisar la planilla. */
const MOTIVO: Record<string, { texto: string; clase: string }> = {
  VENTA_NUEVA: { texto: "Venta nueva", clase: "text-exito" },
  CRUZA_EL_TOPE: { texto: "Cruza el tope", clase: "text-pendiente" },
  YA_ES_FLUJO: { texto: "Ya es flujo", clase: "text-content-muted" },
};

export function DetalleDeComision({
  vendedorId, desde, hasta, onCerrar,
}: {
  vendedorId: string;
  desde: string;
  hasta: string;
  onCerrar: () => void;
}) {
  const empresaId = useEmpresaId();
  const [bajando, setBajando] = useState(false);
  // Por omisión se ocultan los que no comisionan: son la mayoría de las filas (189 de 295 en
  // el caso medido) y empujan fuera de la pantalla justo lo que se vino a revisar.
  const [verFlujo, setVerFlujo] = useState(false);

  const q = useQuery({
    queryKey: ["cxc", empresaId, "comision-detalle", vendedorId, desde, hasta],
    queryFn: () => cxcApi.comisionDetallada(vendedorId, desde, hasta),
    enabled: !!empresaId && !!vendedorId,
  });

  async function descargar() {
    setBajando(true);
    try {
      const blob = await cxcApi.descargarComisionDetallada(vendedorId, desde, hasta);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `comision-${q.data?.nombre ?? vendedorId}-${desde}-a-${hasta}.csv`;
      a.click();
      URL.revokeObjectURL(url);
    } finally {
      setBajando(false);
    }
  }

  if (q.isLoading) return <LoadingState label="Buscando de dónde sale…" />;
  if (q.isError) return <ErrorState message="No se pudo abrir el detalle." />;
  const d = q.data;
  if (!d) return null;

  const visibles = verFlujo ? d.filas : d.filas.filter((f) => f.por_que !== "YA_ES_FLUJO");
  const ocultas = d.filas.length - visibles.length;

  return (
    <div className="mt-2 rounded-lg border border-border bg-surface-raised px-3 py-3">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <p className="text-sm font-medium">{d.nombre}</p>
          <p className="text-xs text-content-muted">
            {d.filas.length.toLocaleString("es-CR")} contratos suyos pagaron entre el {d.desde} y
            el {d.hasta}. Se le reconoce el {d.participacion_pct} % de las primeras{" "}
            {d.cuotas_reconocidas} cuotas de cada venta.
          </p>
        </div>
        <div className="flex gap-1.5">
          <Button variant="secondary" onClick={() => void descargar()} loading={bajando}>
            Descargar
          </Button>
          <Button variant="ghost" onClick={onCerrar}>
            Cerrar
          </Button>
        </div>
      </div>

      {/* LAS TRES CIFRAS QUE CONTESTAN LA PREGUNTA, antes de la tabla: entró, de eso cuánto
          cuenta, y —la que se venía a buscar— cuánto ya no comisiona. */}
      <div className="mt-3 grid gap-2 sm:grid-cols-3">
        <div className="rounded border border-border px-2 py-1.5">
          <p className="text-xs text-content-muted">Entró en el período</p>
          <p className="text-sm font-medium tabular-nums">{formatMoneda(d.total_entro)}</p>
        </div>
        <div className="rounded border border-border px-2 py-1.5">
          <p className="text-xs text-content-muted">De eso, cuenta para comisión</p>
          <p className="text-sm font-medium tabular-nums">{formatMoneda(d.total_cuenta)}</p>
        </div>
        <div className="rounded border border-border px-2 py-1.5">
          <p className="text-xs text-content-muted">Ya es flujo de la empresa</p>
          <p className="text-sm font-medium tabular-nums text-content-muted">
            {formatMoneda(d.total_flujo)}
          </p>
        </div>
      </div>

      <p className="mt-2 text-xs">
        Le toca <b className="tabular-nums">{formatMoneda(d.total_le_toca)}</b>.
      </p>

      {d.filas.length === 0 ? (
        <EmptyState message="Ningún contrato suyo pagó en este período." />
      ) : (
        <>
          <div className="mt-3 overflow-x-auto">
            <table className="w-full text-xs">
              <thead>
                <tr className="border-b border-border text-left text-content-muted">
                  <th className="py-1 pr-2 font-medium">Contrato</th>
                  <th className="py-1 pr-2 font-medium">Vendido</th>
                  <th className="py-1 pr-2 text-right font-medium">Cuota</th>
                  <th className="py-1 pr-2 text-right font-medium">Tope</th>
                  <th className="py-1 pr-2 text-right font-medium">Ya llevaba</th>
                  <th className="py-1 pr-2 text-right font-medium">Entró</th>
                  <th className="py-1 pr-2 text-right font-medium">Cuenta</th>
                  <th className="py-1 pr-2 font-medium">Por qué</th>
                </tr>
              </thead>
              <tbody>
                {visibles.map((f) => {
                  const m = MOTIVO[f.por_que] ?? { texto: f.por_que, clase: "" };
                  return (
                    <tr key={f.numero} className="border-b border-border/50">
                      <td className="py-1 pr-2 whitespace-nowrap">{f.numero}</td>
                      <td className="py-1 pr-2 whitespace-nowrap text-content-muted">
                        {fechaCorta(f.fecha_inicial)}
                      </td>
                      <td className="py-1 pr-2 text-right tabular-nums">{corto(f.cuota)}</td>
                      <td className="py-1 pr-2 text-right tabular-nums text-content-muted">
                        {corto(f.tope)}
                      </td>
                      <td className="py-1 pr-2 text-right tabular-nums text-content-muted">
                        {corto(f.ya_llevaba)}
                      </td>
                      <td className="py-1 pr-2 text-right tabular-nums">{corto(f.entro)}</td>
                      <td className="py-1 pr-2 text-right font-medium tabular-nums">
                        {corto(f.cuenta)}
                      </td>
                      <td className={"py-1 pr-2 whitespace-nowrap " + m.clase}>{m.texto}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>

          {ocultas > 0 && (
            <button
              type="button"
              onClick={() => setVerFlujo(true)}
              className="mt-2 text-xs text-accent hover:underline"
            >
              Ver también los {ocultas.toLocaleString("es-CR")} contratos que ya son flujo
            </button>
          )}
          {verFlujo && (
            <button
              type="button"
              onClick={() => setVerFlujo(false)}
              className="mt-2 text-xs text-accent hover:underline"
            >
              Ocultar los que ya son flujo
            </button>
          )}
        </>
      )}
    </div>
  );
}
