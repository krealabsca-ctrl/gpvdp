import { useState } from "react";

import type {
  CategoriaVendedor,
  IndicadorVendedor,
  MagnitudVendedor,
  MetaDeclarada,
} from "@/api/cxc";
import { razonEsPorcentaje } from "@/api/cxc";
import {
  Button,
  Card,
  EmptyState,
  Input,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui";
import { useGuardarMetaVendedor } from "@/features/cxc/hooks";
import { mensajeError } from "@/lib/apiError";

/**
 * QUÉ SE LE EXIGE A CADA EQUIPO: la matriz de metas.
 *
 * LA MATRIZ VA GIRADA, y es la decisión que la hace durar. Lo natural sería poner un equipo por
 * fila y una meta por columna —así estaba cuando las metas eran tres columnas de tabla—, pero
 * entonces declarar una medición nueva AGREGA UNA COLUMNA, y con media docena la tabla se pasa
 * del ancho útil de la pantalla y se esconde tras la barra de arrastre sin que nadie avise.
 *
 * Girada, un indicador nuevo agrega una FILA, que es gratis. Los equipos son pocos y cambian
 * poco; las mediciones son justo lo que esta pantalla existe para multiplicar.
 *
 * LA REGLA DE SIEMPRE, que no cambia:
 *
 *   CASILLA VACÍA = el indicador es INFORMATIVO. Se muestra, no se juzga.
 *   CASILLA LLENA = el indicador EVALÚA.
 */
export function MatrizDeMetas({
  indicadores,
  categorias,
  metas,
  magnitudes,
}: {
  indicadores: IndicadorVendedor[];
  categorias: CategoriaVendedor[];
  metas: MetaDeclarada[];
  magnitudes: MagnitudVendedor[];
}) {
  const encendidos = indicadores.filter((i) => i.activo);

  if (encendidos.length === 0) {
    return (
      <EmptyState message="No hay ninguna medición encendida, así que a nadie se le exige nada. Encienda una abajo, en «Qué se puede medir»." />
    );
  }
  if (categorias.length === 0) {
    return <EmptyState message="No hay equipos todavía. Cree el primero abajo." />;
  }

  return (
    <TableContainer>
      <Table>
        <THead>
          <TR>
            <TH style={PEGADA_ENCABEZADO}>Qué se mide</TH>
            {categorias.map((c) => (
              <TH key={c.id} className="text-right">
                {c.nombre}
              </TH>
            ))}
            <TH />
          </TR>
        </THead>
        <TBody>
          {encendidos.map((i) => (
            <FilaDeIndicador
              key={i.id}
              indicador={i}
              categorias={categorias}
              metas={metas}
              magnitudes={magnitudes}
            />
          ))}
        </TBody>
      </Table>
    </TableContainer>
  );
}

/**
 * La primera columna se queda quieta mientras las de equipos se arrastran.
 *
 * Con seis equipos la tabla ya se pasa del ancho útil en una pantalla de 1024, y el ERP tiene
 * la costumbre de esconder eso tras una barra de arrastre que nadie ve. Pegada, da igual
 * cuántos equipos haya: siempre se sabe de qué es el número que se está escribiendo.
 */
const PEGADA = {
  position: "sticky" as const,
  left: 0,
  zIndex: 1,
  minWidth: "11rem",
};
const PEGADA_ENCABEZADO = { ...PEGADA, zIndex: 2 };

/** El valor declarado para este indicador y este equipo, o vacío si no hay. */
function metaDe(metas: MetaDeclarada[], indicadorID: string, categoriaID: string): string {
  const m = metas.find(
    (x) => x.indicador_id === indicadorID && x.categoria_id === categoriaID && !x.vendedor_id,
  );
  return m ? m.valor : "";
}

/**
 * Cómo se escribe la meta, según lo que mida el indicador. Es solo una pista en la casilla,
 * pero evita la pregunta de siempre: «¿esto son colones o por ciento?».
 */
export function pistaDeUnidad(unidad: string): string {
  switch (unidad) {
    case "DINERO":
      return "₡";
    case "PORCENTAJE":
      return "%";
    case "DIAS":
      return "días";
    default:
      return "";
  }
}

function FilaDeIndicador({
  indicador,
  categorias,
  metas,
  magnitudes,
}: {
  indicador: IndicadorVendedor;
  categorias: CategoriaVendedor[];
  metas: MetaDeclarada[];
  magnitudes: MagnitudVendedor[];
}) {
  const guardar = useGuardarMetaVendedor();
  const original: Record<string, string> = {};
  for (const c of categorias) original[c.id] = metaDe(metas, indicador.id, c.id);

  const [valores, setValores] = useState<Record<string, string>>(original);
  const cambiadas = categorias.filter((c) => (valores[c.id] ?? "") !== (original[c.id] ?? ""));

  // La unidad sale del indicador y no de la magnitud: una razón de plata entre plata es un
  // porcentaje, no colones. Una de plata entre contratos sí tiene unidad propia.
  const esPct = razonEsPorcentaje(magnitudes, indicador.magnitud, indicador.entre);
  const unidad = esPct ? "PORCENTAJE" : "";

  return (
    <TR>
      <TD style={PEGADA} className="bg-surface">
        <div className="font-medium">{indicador.nombre}</div>
        <div className="text-xs text-content-muted">
          {indicador.entre
            ? (esPct ? "porcentaje" : "razón") + " · no se escala"
            : "la meta es mensual"}
          {indicador.direccion === "MENOS_ES_MEJOR" ? " · menos es mejor" : ""}
        </div>
      </TD>
      {categorias.map((c) => (
        <TD key={c.id} className="text-right">
          <Input
            value={valores[c.id] ?? ""}
            onChange={(e) => setValores({ ...valores, [c.id]: e.target.value })}
            placeholder={pistaDeUnidad(unidad) || "—"}
            aria-label={`${indicador.nombre} de ${c.nombre}`}
            className="text-right"
            style={{ width: "5.5rem", display: "inline-block" }}
          />
        </TD>
      ))}
      <TD className="whitespace-nowrap text-right">
        {cambiadas.length > 0 && (
          <Button
            variant="secondary"
            disabled={guardar.isPending}
            onClick={() => {
              // SOLO LAS CELDAS QUE CAMBIARON. Mandar la fila entera reescribiría metas que
              // nadie tocó y pondría una fecha de cambio nueva en la auditoría de todas.
              for (const c of cambiadas) {
                guardar.mutate({
                  indicador_id: indicador.id,
                  categoria_id: c.id,
                  vendedor_id: "",
                  valor: valores[c.id] ?? "",
                });
              }
            }}
          >
            Guardar
          </Button>
        )}
        {guardar.isError && (
          <span className="text-xs text-danger">{mensajeError(guardar.error)}</span>
        )}
      </TD>
    </TR>
  );
}

/**
 * LO QUE SE LE PAGA A CADA EQUIPO, separado de lo que se le exige.
 *
 * Van en tablas distintas a propósito. Antes compartían una, separadas por una línea, y la línea
 * no alcanzaba: alguien que sube una meta no le está cambiando el sueldo a nadie, y verlas en
 * la misma fila invita justo a esa confusión.
 */
export function ReglaDePagoPorEquipo({
  categorias,
  onGuardar,
  guardando,
  error,
}: {
  categorias: CategoriaVendedor[];
  onGuardar: (id: string, participacion: string, cuotas: string) => void;
  guardando: boolean;
  error: unknown;
}) {
  return (
    <Card className="mt-6">
      <div className="border-b border-border px-4 py-3">
        <h2 className="text-sm font-semibold text-content">Lo que se le paga a cada equipo</h2>
        <p className="mt-1 text-xs text-content-muted">
          Esto no es una meta: es el porcentaje de las primeras cuotas de cada venta que le toca
          al vendedor. Vacío usa el valor de la empresa; <b>cero</b> significa que a ese equipo
          no se le reconoce nada.
        </p>
      </div>
      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Equipo</TH>
              <TH className="text-right" title="Cuántos vendedores activos tiene adentro">
                Personas
              </TH>
              <TH className="text-right">Participación</TH>
              <TH className="text-right" title="Cuántas cuotas de cada venta generan participación">
                Cuotas
              </TH>
              <TH />
            </TR>
          </THead>
          <TBody>
            {categorias.map((c) => (
              <FilaDePago
                key={c.id}
                categoria={c}
                onGuardar={onGuardar}
                guardando={guardando}
                error={error}
              />
            ))}
          </TBody>
        </Table>
      </TableContainer>
    </Card>
  );
}

function textoDe(v: number | string | null | undefined): string {
  return v === null || v === undefined ? "" : String(v);
}

function FilaDePago({
  categoria,
  onGuardar,
  guardando,
  error,
}: {
  categoria: CategoriaVendedor;
  onGuardar: (id: string, participacion: string, cuotas: string) => void;
  guardando: boolean;
  error: unknown;
}) {
  const [part, setPart] = useState(categoria.participacion_pct ?? "");
  const [cuotas, setCuotas] = useState(textoDe(categoria.cuotas_reconocidas));
  const cambio =
    part !== (categoria.participacion_pct ?? "") ||
    cuotas !== textoDe(categoria.cuotas_reconocidas);

  return (
    <TR>
      <TD className="font-medium">{categoria.nombre}</TD>
      <TD
        className="text-right tabular-nums"
        title={categoria.vendedores === 0 ? "Sin nadie adentro, este equipo no mide nada" : undefined}
      >
        {categoria.vendedores === 0 ? (
          <span className="text-content-muted">—</span>
        ) : (
          categoria.vendedores
        )}
      </TD>
      <TD className="text-right">
        <Input
          value={part}
          onChange={(e) => setPart(e.target.value)}
          placeholder="de la empresa"
          aria-label={`Participación de ${categoria.nombre}`}
          className="text-right"
          style={{ width: "8rem", display: "inline-block" }}
        />
      </TD>
      <TD className="text-right">
        <Input
          value={cuotas}
          onChange={(e) => setCuotas(e.target.value)}
          placeholder="de la empresa"
          aria-label={`Cuotas reconocidas de ${categoria.nombre}`}
          className="text-right"
          style={{ width: "8rem", display: "inline-block" }}
        />
      </TD>
      <TD className="whitespace-nowrap text-right">
        {cambio && (
          <Button
            variant="secondary"
            disabled={guardando}
            onClick={() => onGuardar(categoria.id, part, cuotas)}
          >
            Guardar
          </Button>
        )}
        {error != null && <span className="text-xs text-danger">{mensajeError(error)}</span>}
      </TD>
    </TR>
  );
}
