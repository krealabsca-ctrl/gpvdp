/**
 * Facturas repetidas: el mismo proveedor, el mismo monto y el mismo día, más de una vez.
 *
 * ── LO QUE ESTA PANTALLA NO HACE ────────────────────────────────────────────────────────────
 *
 * No decide. Pone la coincidencia delante de alguien y le da con qué decidir, porque la
 * coincidencia sola NO es evidencia de nada. Medido el 16-dic-2026 sobre datos reales: 137
 * grupos vivos, 319 facturas, ₡56.424.627,01 de más si se pagaran todas — y la mayoría son
 * legítimos.
 *
 * El caso que obliga a este diseño: FUNERALES ROCA ETERNA tiene 85 facturas vivas con solo 4
 * montos distintos y consecutivos correlativos (001175, 001176, 001177 el mismo día). Es tarifa
 * fija, un servicio por factura. Trece de los 137 grupos son suyos y ninguno es un error. Una
 * pantalla que los grite todos por igual enseña a ignorarla, y entonces el que sí importa pasa
 * de largo con el resto.
 *
 * ── POR QUÉ EL ORDEN ES CASI TODO EL VALOR ──────────────────────────────────────────────────
 *
 * Arriba van los grupos donde el PROVEEDOR reconoció el error emitiendo una nota de crédito por
 * ese monto, casi siempre el mismo día. Eso es un hecho. Son 16 grupos y concentran
 * ₡36.090.372,83: el 64 % del dinero en el 12 % de los grupos. El mayor es SANCHEZ GOMEZ
 * INGENIERIA, con dos facturas de ₡30.815.004,74 del 14 de julio y su nota del mismo día.
 *
 * Debajo, los demás, ordenados por cuánto se apartan de la forma de facturar de ESE proveedor.
 * Son sospecha y la pantalla lo dice con esas palabras. Presentar una sospecha como un hallazgo
 * es cómo se pierde la confianza en una alerta.
 *
 * ── LAS DOS SALIDAS, Y POR QUÉ HAY DOS ──────────────────────────────────────────────────────
 *
 * · Anular la que sobra, con el motivo escrito EN el expediente (no solo en el log): dentro de
 *   un mes nadie va a recordar por qué está anulada, y el expediente es lo que se mira.
 * · Darlo por bueno, que es lo que hace que la lista baje. Sin esta salida los 53 grupos de
 *   tarifa fija se quedan para siempre y la pantalla deja de mirarse. El descarte NO es para
 *   siempre: si al grupo le llega una factura más, vuelve, porque esa de más es justo la que
 *   nadie revisó.
 *
 * El servidor no deja anular la ÚLTIMA viva del grupo: lo repetido es que SOBRE una, no que
 * sobren todas, y el proveedor entregó algo que se le debe.
 */

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Check, Copy, FileCheck2 } from "lucide-react";
import { Link } from "react-router-dom";

import { Badge, Button, Card, EmptyState, Input, PageHeader, Spinner, useToast } from "@/components/ui";
import { cxpApi, type GrupoRef, type GrupoRepetido } from "@/api/cxp";
import { queryKeys } from "@/api/queryKeys";
import { useEmpresaId } from "@/features/bancos/useEmpresaId";
import { mensajeError } from "@/lib/apiError";
import { formatMoneda, toNumber } from "@/lib/format";

/**
 * Cómo se presenta cada clase. El texto importa tanto como el orden: `evidencia` separa el único
 * caso con un hecho detrás de los tres que solo son sospecha.
 */
const CLASES: Record<1 | 2 | 3 | 4, { titulo: string; detalle: string; evidencia: boolean }> = {
  1: {
    titulo: "El proveedor emitió una nota de crédito por este monto",
    detalle:
      "Casi siempre la emite el mismo día: es él reconociendo que una de estas facturas no va. " +
      "Se puede resolver aplicando la nota a una de ellas, sin preguntarle a nadie.",
    evidencia: true,
  },
  2: {
    titulo: "Este proveedor casi nunca repite un monto",
    detalle: "Que coincidan el monto y el día es raro en él. Es una sospecha, no un hallazgo.",
    evidencia: false,
  },
  3: {
    titulo: "Este proveedor repite montos a veces",
    detalle: "Puede ser normal o no. Hay que mirarlo.",
    evidencia: false,
  },
  4: {
    titulo: "Este proveedor factura por tarifa fija",
    detalle:
      "Repetir el mismo monto el mismo día es su forma normal de trabajar: un servicio, una " +
      "factura. Que esté en esta lista no quiere decir que esté mal.",
    evidencia: false,
  },
};

/** La clave con la que se identifica un grupo en la pantalla (y en el servidor). */
function claveDe(g: GrupoRepetido | GrupoRef): string {
  return [g.proveedor_id, g.total, g.moneda, g.fecha_emision].join("|");
}

function refDe(g: GrupoRepetido): GrupoRef {
  return {
    proveedor_id: g.proveedor_id,
    total: g.total,
    moneda: g.moneda,
    fecha_emision: g.fecha_emision,
  };
}

export function RepetidosPage() {
  const empresaId = useEmpresaId();
  const toast = useToast();
  const qc = useQueryClient();
  const [abierto, setAbierto] = useState<string | null>(null);
  const [nota, setNota] = useState("");
  const [soloEvidencia, setSoloEvidencia] = useState(false);

  const lista = useQuery({
    queryKey: queryKeys.cxp.repetidos(empresaId),
    queryFn: () => cxpApi.repetidos(),
  });

  const refrescar = () => {
    void qc.invalidateQueries({ queryKey: queryKeys.cxp.repetidos(empresaId) });
    void qc.invalidateQueries({ queryKey: ["cxp", "documentos", empresaId] });
    setAbierto(null);
    setNota("");
  };

  const anular = useMutation({
    mutationFn: (v: { grupo: GrupoRef; documentoId: string; nota: string }) =>
      cxpApi.anularRepetida(v.grupo, v.documentoId, v.nota),
    onSuccess: () => {
      toast.success("Factura anulada. El motivo quedó en su expediente.");
      refrescar();
    },
    onError: (e) => toast.error(mensajeError(e)),
  });

  const darPorBueno = useMutation({
    mutationFn: (v: { grupo: GrupoRef; nota: string }) =>
      cxpApi.marcarRepetidoRevisado(v.grupo, v.nota),
    onSuccess: () => {
      toast.success("Listo. Vuelve a aparecer solo si le llega otra factura igual.");
      refrescar();
    },
    onError: (e) => toast.error(mensajeError(e)),
  });

  const grupos = lista.data ?? [];
  const conEvidencia = grupos.filter((g) => g.clase === 1);
  const visibles = soloEvidencia ? conEvidencia : grupos;
  const deMasTotal = grupos.reduce((a, g) => a + toNumber(g.de_mas), 0);
  const deMasEvidencia = conEvidencia.reduce((a, g) => a + toNumber(g.de_mas), 0);

  return (
    <div className="space-y-4">
      <PageHeader
        title="Facturas repetidas"
        description="El mismo proveedor, el mismo monto y el mismo día, más de una vez. No todas son errores: la lista empieza por las que el proveedor ya reconoció."
      />

      {lista.isLoading ? (
        <Spinner />
      ) : grupos.length === 0 ? (
        <EmptyState message="Ninguna factura repetida: no hay facturas vivas que coincidan en proveedor, monto y día." />
      ) : (
        <>
          {/*
            El encabezado dice las dos cifras porque la grande sola engaña: de los ₡56,4 M solo
            ₡36,1 M tienen un hecho detrás, y el resto todavía hay que mirarlo uno por uno.
          */}
          <Card className="p-4">
            <div className="grid gap-4 sm:grid-cols-3">
              <div>
                <p className="text-xs uppercase tracking-wide text-muted-foreground">
                  Grupos por revisar
                </p>
                <p className="text-2xl font-semibold">{grupos.length}</p>
                <p className="text-xs text-muted-foreground">
                  {grupos.reduce((a, g) => a + g.documentos.length, 0)} facturas
                </p>
              </div>
              <div>
                <p className="text-xs uppercase tracking-wide text-muted-foreground">
                  Se pagaría de más si salieran todas
                </p>
                <p className="text-2xl font-semibold">{formatMoneda(String(deMasTotal), "CRC")}</p>
                <p className="text-xs text-muted-foreground">el total del grupo menos una</p>
              </div>
              <div>
                <p className="text-xs uppercase tracking-wide text-muted-foreground">
                  Con nota de crédito del proveedor
                </p>
                <p className="text-2xl font-semibold text-amber-700 dark:text-amber-400">
                  {formatMoneda(String(deMasEvidencia), "CRC")}
                </p>
                <p className="text-xs text-muted-foreground">
                  {conEvidencia.length} grupos · es lo único con un hecho detrás
                </p>
              </div>
            </div>
            {conEvidencia.length > 0 && (
              <div className="mt-4 border-t pt-3">
                <Button
                  variant={soloEvidencia ? "primary" : "secondary"}
                  size="sm"
                  onClick={() => setSoloEvidencia((v) => !v)}
                >
                  {soloEvidencia
                    ? `Ver los ${grupos.length} grupos`
                    : `Ver solo los ${conEvidencia.length} con nota de crédito`}
                </Button>
              </div>
            )}
          </Card>

          <div className="space-y-3">
            {visibles.map((g) => {
              const clave = claveDe(g);
              const clase = CLASES[g.clase];
              const estaAbierto = abierto === clave;
              return (
                <Card key={clave} className="overflow-hidden">
                  <button
                    type="button"
                    className="flex w-full items-start justify-between gap-4 p-4 text-left hover:bg-muted/50"
                    onClick={() => {
                      setAbierto(estaAbierto ? null : clave);
                      setNota("");
                    }}
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium">{g.proveedor || "(sin proveedor)"}</span>
                        {clase.evidencia ? (
                          <Badge tone="pendiente">
                            <FileCheck2 className="mr-1 h-3 w-3" />
                            Tiene nota de crédito
                          </Badge>
                        ) : (
                          <Badge tone="neutral">
                            <Copy className="mr-1 h-3 w-3" />
                            {g.documentos.length} facturas iguales
                          </Badge>
                        )}
                      </div>
                      <p className="mt-1 text-sm text-muted-foreground">
                        {clase.titulo}
                      </p>
                      <p className="mt-0.5 text-xs text-muted-foreground">
                        {g.fecha_emision} · {g.documentos.length} facturas de{" "}
                        {formatMoneda(g.total, g.moneda as "CRC" | "USD")}
                      </p>
                    </div>
                    <div className="shrink-0 text-right">
                      <p className="text-xs uppercase tracking-wide text-muted-foreground">
                        De más
                      </p>
                      <p className="text-lg font-semibold">
                        {formatMoneda(g.de_mas, "CRC")}
                      </p>
                    </div>
                  </button>

                  {estaAbierto && (
                    <div className="border-t bg-muted/30 p-4 space-y-4">
                      <p className="text-sm">{clase.detalle}</p>

                      {g.nota_credito && (
                        <p className="rounded-md bg-amber-50 p-3 text-sm dark:bg-amber-950/40">
                          <strong>Nota de crédito {g.nota_credito}.</strong> Se puede aplicar a
                          una de estas facturas desde su expediente y queda saldada, sin anular
                          nada.
                        </p>
                      )}

                      <div className="space-y-2">
                        {g.documentos.map((d) => (
                          <div
                            key={d.id}
                            className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-background p-3"
                          >
                            <div className="min-w-0">
                              <Link
                                to={`/cxp/documentos/${d.id}`}
                                className="font-mono text-sm underline-offset-2 hover:underline"
                              >
                                {d.consecutivo || "(sin consecutivo)"}
                              </Link>
                              <p className="truncate text-xs text-muted-foreground">
                                {d.estado}
                                {d.bloqueado_para_pago ? " · bloqueada para pago" : ""}
                                {d.descripcion ? ` · ${d.descripcion}` : ""}
                              </p>
                            </div>
                            <Button
                              variant="secondary"
                              size="sm"
                              className="text-negativo"
                              disabled={anular.isPending || g.documentos.length < 2}
                              onClick={() =>
                                anular.mutate({
                                  grupo: refDe(g),
                                  documentoId: d.id,
                                  nota,
                                })
                              }
                            >
                              Anular esta
                            </Button>
                          </div>
                        ))}
                      </div>

                      <div className="space-y-2">
                        <label className="text-xs text-muted-foreground" htmlFor={`nota-${clave}`}>
                          Por qué (queda escrito en el expediente de la factura)
                        </label>
                        <Input
                          id={`nota-${clave}`}
                          value={nota}
                          onChange={(e) => setNota(e.target.value)}
                          placeholder="Ej.: el proveedor la volvió a enviar; se queda la 001176"
                        />
                      </div>

                      <div className="flex flex-wrap items-center gap-2 border-t pt-3">
                        <Button
                          variant="secondary"
                          size="sm"
                          disabled={darPorBueno.isPending}
                          onClick={() => darPorBueno.mutate({ grupo: refDe(g), nota })}
                        >
                          <Check className="mr-1 h-4 w-4" />
                          Las dos van: darlo por bueno
                        </Button>
                        <span className="text-xs text-muted-foreground">
                          Deja de aparecer. Vuelve solo si le llega otra factura igual.
                        </span>
                      </div>

                      {g.documentos.length < 2 && (
                        <p className="flex items-center gap-2 text-xs text-muted-foreground">
                          <AlertTriangle className="h-4 w-4" />
                          Queda una sola viva: no se puede anular, porque el proveedor entregó algo
                          que se le debe.
                        </p>
                      )}
                    </div>
                  )}
                </Card>
              );
            })}
          </div>
        </>
      )}
    </div>
  );
}
