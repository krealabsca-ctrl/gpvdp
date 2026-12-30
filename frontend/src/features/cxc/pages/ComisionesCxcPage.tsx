/**
 * El cuadro de comisiones: cuánto hay que pagarle a cada vendedor y a cada gestor.
 *
 * Pedido por la Jefatura el 28-dic-2026: «el cuadro de comisiones de cuánto le corresponde
 * pagar a cada vendedor y gestor de cobros, y que también tenga el exportable».
 *
 * ── POR QUÉ RANGO Y NO MES ──────────────────────────────────────────────────────────────────
 * «En toda otra empresa se hace una vez al mes, pero en la coope se paga los 8 y 22». El mes no
 * sirve como unidad: en Coopeprofa hay dos planillas de comisión por mes. Los atajos de arriba
 * salen del parámetro DIAS_PAGO_COMISION, y las fechas quedan editables para el caso que no
 * calce con ninguno.
 */
import { Fragment, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { Button, Card, EmptyState, ErrorState, LoadingState } from "@/components/ui";
import { configCxcApi, cxcApi } from "@/api/cxc";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";
import { formatMoneda } from "@/lib/format";
import { cortesSugeridos, esQuincenal, type Corte } from "@/features/cxc/cortesDeComision";
import { DetalleDeComision } from "@/features/cxc/components/DetalleDeComision";

function bajar(blob: Blob, nombre: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = nombre;
  a.click();
  URL.revokeObjectURL(url);
}

export function ComisionesCxcPage() {
  const empresaId = useEmpresaId();

  const parametros = useQuery({
    queryKey: ["cxc", empresaId, "parametros"],
    queryFn: () => configCxcApi.cargar(),
    enabled: !!empresaId,
  });
  // Los parámetros vienen como lista; la pantalla solo necesita uno.
  const diasPago = parametros.data?.parametros.find((p) => p.clave === "DIAS_PAGO_COMISION")?.valor;
  const quincenal = esQuincenal(diasPago);
  const cortes = useMemo(() => cortesSugeridos(new Date(), quincenal), [quincenal]);

  const [rango, setRango] = useState<Corte | null>(null);
  const activo = rango ?? cortes[0] ?? { etiqueta: "", desde: "", hasta: "" };

  const vendedores = useQuery({
    queryKey: ["cxc", empresaId, "comisiones-vendedores", activo.desde, activo.hasta],
    queryFn: () => cxcApi.comisionesVendedoresRango(activo.desde, activo.hasta),
    enabled: !!empresaId && !!activo.desde,
  });
  const gestores = useQuery({
    queryKey: ["cxc", empresaId, "comisiones-gestores", activo.desde, activo.hasta],
    queryFn: () => cxcApi.comisionesGestores(activo.desde, activo.hasta),
    enabled: !!empresaId && !!activo.desde,
  });

  // Quién tiene el detalle abierto. Vive acá porque el rango también: abrir a alguien y
  // cambiar de quincena tiene que mover las dos cosas juntas.
  const [abierto, setAbierto] = useState("");
  const [bajando, setBajando] = useState("");
  async function descargar(quien: "vendedores" | "gestores") {
    setBajando(quien);
    try {
      const blob =
        quien === "vendedores"
          ? await cxcApi.descargarComisionesVendedores(activo.desde, activo.hasta)
          : await cxcApi.descargarComisionesGestores(activo.desde, activo.hasta);
      bajar(blob, `comisiones-${quien}-${activo.desde}-a-${activo.hasta}.csv`);
    } finally {
      setBajando("");
    }
  }

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold">Comisiones</h1>
        <p className="text-sm text-content-muted">
          Cuánto hay que pagarle a cada vendedor y a cada gestor por lo que entró en el período.
        </p>
      </div>

      {/* EL PERÍODO VA PRIMERO porque de él depende todo lo demás: una planilla del rango
          equivocado se paga igual de bien que la correcta. */}
      <Card className="px-3 py-3">
        <p className="text-xs font-medium text-content-muted">Período que se paga</p>
        <div className="mt-2 flex flex-wrap gap-1.5">
          {cortes.map((c) => (
            <button
              key={`${c.desde}-${c.hasta}`}
              type="button"
              onClick={() => setRango(c)}
              className={
                "rounded border px-2 py-1 text-xs " +
                (c.desde === activo.desde && c.hasta === activo.hasta
                  ? "border-accent bg-accent/10 font-medium"
                  : "border-border hover:bg-surface-raised")
              }
            >
              {c.etiqueta}
            </button>
          ))}
        </div>
        <div className="mt-2 flex flex-wrap items-center gap-2 text-xs">
          <span className="text-content-muted">o del</span>
          <input
            type="date"
            aria-label="Desde"
            value={activo.desde}
            onChange={(e) => setRango({ etiqueta: "", desde: e.target.value, hasta: activo.hasta })}
            className="rounded border border-border bg-surface px-1.5 py-1"
          />
          <span className="text-content-muted">al</span>
          <input
            type="date"
            aria-label="Hasta"
            value={activo.hasta}
            onChange={(e) => setRango({ etiqueta: "", desde: activo.desde, hasta: e.target.value })}
            className="rounded border border-border bg-surface px-1.5 py-1"
          />
        </div>
        {quincenal && (
          <p className="mt-2 text-xs text-content-muted">
            Esta empresa paga comisiones el {diasPago} de cada mes, así que los atajos vienen
            por quincena.
          </p>
        )}
      </Card>

      <CuadroVendedores
        datos={vendedores}
        onDescargar={() => void descargar("vendedores")}
        bajando={bajando === "vendedores"}
        abierto={abierto}
        onAbrir={(id) => setAbierto((a) => (a === id ? "" : id))}
        desde={activo.desde}
        hasta={activo.hasta}
      />
      <CuadroGestores
        datos={gestores}
        onDescargar={() => void descargar("gestores")}
        bajando={bajando === "gestores"}
      />
    </div>
  );
}

type Q<T> = { isLoading: boolean; isError: boolean; data?: T };

function CuadroVendedores({
  datos, onDescargar, bajando, abierto, onAbrir, desde, hasta,
}: {
  datos: Q<Awaited<ReturnType<typeof cxcApi.comisionesVendedoresRango>>>;
  onDescargar: () => void;
  bajando: boolean;
  abierto: string;
  onAbrir: (id: string) => void;
  desde: string;
  hasta: string;
}) {
  if (datos.isLoading) return <LoadingState label="Calculando lo de los vendedores…" />;
  if (datos.isError) return <ErrorState message="No se pudo calcular la comisión de los vendedores." />;
  const d = datos.data;
  if (!d) return null;

  return (
    <Card className="px-3 py-3">
      <div className="flex items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">Vendedores</h2>
          <p className="text-xs text-content-muted">
            La mitad de lo que pagaron sus ventas nuevas, menos lo que se lleva el canal.
          </p>
        </div>
        <Button variant="secondary" onClick={onDescargar} loading={bajando}>
          Descargar
        </Button>
      </div>

      {d.vendedores.length === 0 ? (
        <EmptyState message="Nadie tiene comisión en este período." />
      ) : (
        <div className="mt-2 overflow-x-auto">
          <table className="w-full text-xs">
            <thead>
              <tr className="border-b border-border text-left text-content-muted">
                <th className="py-1 pr-2 font-medium">Vendedor</th>
                <th className="py-1 pr-2 text-right font-medium">Entró</th>
                <th className="py-1 pr-2 text-right font-medium">Descontado</th>
                <th className="py-1 pr-2 text-right font-medium">Le toca</th>
              </tr>
            </thead>
            <tbody>
              {d.vendedores.map((v) => (
                <Fragment key={v.vendedor_id}>
                  <tr className="border-b border-border/50">
                    <td className="py-1 pr-2">
                      {/* La fila se abre: es la respuesta a «cómo valido que esto esté bien». */}
                      <button
                        type="button"
                        onClick={() => onAbrir(v.vendedor_id)}
                        className="text-left hover:underline"
                      >
                        <span className="mr-1 text-content-muted">
                          {abierto === v.vendedor_id ? "−" : "+"}
                        </span>
                        {v.nombre}
                      </button>
                    </td>
                    <td className="py-1 pr-2 text-right tabular-nums">{formatMoneda(v.entro)}</td>
                    <td className="py-1 pr-2 text-right tabular-nums text-content-muted">
                      {formatMoneda(v.descontado)}
                    </td>
                    <td className="py-1 pr-2 text-right font-medium tabular-nums">
                      {formatMoneda(v.le_toca)}
                    </td>
                  </tr>
                  {abierto === v.vendedor_id && (
                    <tr>
                      <td colSpan={4} className="pb-2">
                        <DetalleDeComision
                          vendedorId={v.vendedor_id}
                          desde={desde}
                          hasta={hasta}
                          onCerrar={() => onAbrir(v.vendedor_id)}
                        />
                      </td>
                    </tr>
                  )}
                </Fragment>
              ))}
              <tr className="font-medium">
                <td className="py-1 pr-2">Total</td>
                <td className="py-1 pr-2 text-right tabular-nums">{formatMoneda(d.total_entro)}</td>
                <td className="py-1 pr-2 text-right tabular-nums">{formatMoneda(d.total_descontado)}</td>
                <td className="py-1 pr-2 text-right tabular-nums">{formatMoneda(d.total_le_toca)}</td>
              </tr>
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}

function CuadroGestores({
  datos, onDescargar, bajando,
}: {
  datos: Q<Awaited<ReturnType<typeof cxcApi.comisionesGestores>>>;
  onDescargar: () => void;
  bajando: boolean;
}) {
  if (datos.isLoading) return <LoadingState label="Calculando lo de los gestores…" />;
  if (datos.isError) return <ErrorState message="No se pudo calcular la comisión de los gestores." />;
  const d = datos.data;
  if (!d) return null;

  return (
    <Card className="px-3 py-3">
      <div className="flex items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">Gestores de cobros</h2>
          <p className="text-xs text-content-muted">
            Un porcentaje de lo que entró en la cartera de cada uno.
          </p>
        </div>
        <Button variant="secondary" onClick={onDescargar} loading={bajando}>
          Descargar
        </Button>
      </div>

      {/* SIN PORCENTAJE DECLARADO EL CUADRO INFORMA Y NO PAGA, y lo dice. Una planilla que
          muestra ceros sin explicar por qué se lee como «nadie cobró nada». */}
      {d.pct === "" && (
        <p className="mt-2 rounded border border-pendiente/40 bg-pendiente/10 px-2 py-1.5 text-xs">
          No hay un porcentaje declarado, así que abajo se ve lo que recuperó cada uno pero no se
          calcula cuánto cobrar. Se declara en Parámetros, en «Comisión del gestor».
        </p>
      )}

      {d.gestores.length === 0 ? (
        <EmptyState message="Nadie tiene cartera ni recuperó nada en este período." />
      ) : (
        <div className="mt-2 overflow-x-auto">
          <table className="w-full text-xs">
            <thead>
              <tr className="border-b border-border text-left text-content-muted">
                <th className="py-1 pr-2 font-medium">Gestor</th>
                <th className="py-1 pr-2 text-right font-medium">Contratos</th>
                <th className="py-1 pr-2 text-right font-medium">Recuperó</th>
                <th className="py-1 pr-2 text-right font-medium">De eso, vencido</th>
                <th className="py-1 pr-2 text-right font-medium">Le toca</th>
              </tr>
            </thead>
            <tbody>
              {d.gestores.map((g) => (
                <tr key={g.gestor_id} className="border-b border-border/50">
                  <td className="py-1 pr-2">{g.nombre}</td>
                  <td className="py-1 pr-2 text-right tabular-nums">
                    {g.contratos.toLocaleString("es-CR")}
                  </td>
                  <td className="py-1 pr-2 text-right tabular-nums">{formatMoneda(g.recuperado)}</td>
                  <td className="py-1 pr-2 text-right tabular-nums text-content-muted">
                    {formatMoneda(g.del_vencido)}
                  </td>
                  <td className="py-1 pr-2 text-right font-medium tabular-nums">
                    {d.pct === "" ? "—" : formatMoneda(g.le_toca)}
                  </td>
                </tr>
              ))}
              <tr className="font-medium">
                <td className="py-1 pr-2">Total</td>
                <td className="py-1 pr-2" />
                <td className="py-1 pr-2 text-right tabular-nums">{formatMoneda(d.total_recuperado)}</td>
                <td className="py-1 pr-2 text-right tabular-nums">{formatMoneda(d.total_del_vencido)}</td>
                <td className="py-1 pr-2 text-right tabular-nums">
                  {d.pct === "" ? "—" : formatMoneda(d.total_le_toca)}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      )}

      {/* LA PLATA SIN DUEÑO VA FUERA DEL TOTAL y se dice: si se callara, quien cuadre esto
          contra caja no entendería por qué la suma no da. */}
      {d.sin_gestor !== "0" && d.sin_gestor !== "" && (
        <p className="mt-2 text-xs text-content-muted">
          Entraron {formatMoneda(d.sin_gestor)} en contratos sin gestor asignado. No comisionan a
          nadie y por eso no están en el total.
        </p>
      )}

      {/* LO QUE ESTE CÁLCULO NO PUEDE SABER, dicho donde se lee la cifra y no en un manual. */}
      <p className="mt-2 text-xs text-content-muted">
        Se mide por la cartera que cada gestor tiene <b>hoy</b>: el sistema no guarda quién la
        tenía en cada fecha. Si se reparte la cartera, los períodos ya pagados cambian de dueño.
      </p>
    </Card>
  );
}
