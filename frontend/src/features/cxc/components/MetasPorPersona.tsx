import { useState } from "react";

import type {
  IndicadorVendedor,
  MetaDeclarada,
  VendedorDelCatalogo,
} from "@/api/cxc";
import {
  Badge,
  Button,
  Card,
  Input,
  Select,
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
 * LA EXCEPCIÓN DE UNA PERSONA.
 *
 * «Equipo, con excepciones» (Jefatura, 29-dic-2026). Sin esto, la única forma de exigirle algo
 * distinto a alguien sería inventarle un equipo de una sola persona, y el catálogo se llenaría
 * de equipos de uno.
 *
 * LA META DEL EQUIPO SE MUESTRA AL LADO, Y ES LA MITAD DEL VALOR DE ESTA PANTALLA: una
 * excepción solo se entiende contra lo que reemplaza. Ver «su equipo: 40, lo suyo: 10» dice en
 * un vistazo lo que una casilla suelta esconde.
 */
export function MetasPorPersona({
  indicadores,
  metas,
  vendedores,
}: {
  indicadores: IndicadorVendedor[];
  metas: MetaDeclarada[];
  vendedores: VendedorDelCatalogo[];
}) {
  const [quien, setQuien] = useState("");
  const encendidos = indicadores.filter((i) => i.activo);
  const persona = vendedores.find((v) => v.id === quien);

  // Cuántas personas tienen hoy alguna meta propia. Sin este número, nadie sabría que existen
  // excepciones hasta tropezarse con una.
  const conExcepcion = new Set(metas.filter((m) => m.vendedor_id).map((m) => m.vendedor_id));

  return (
    <Card className="mt-6">
      <div className="border-b border-border px-4 py-3">
        <h2 className="text-sm font-semibold text-content">Exigirle algo distinto a una persona</h2>
        <p className="mt-1 text-xs text-content-muted">
          Lo que se escriba acá manda sobre la meta de su equipo. Borrarlo la devuelve a medirse
          como los demás.{" "}
          {conExcepcion.size === 0
            ? "Hoy nadie tiene una meta propia."
            : `Hoy ${conExcepcion.size} ${conExcepcion.size === 1 ? "persona tiene" : "personas tienen"} meta propia.`}
        </p>
      </div>

      <div className="flex flex-wrap items-end gap-3 px-4 py-3">
        <div className="flex flex-col gap-1">
          <label htmlFor="mp-quien" className="text-xs font-medium text-content-muted">
            A quién
          </label>
          <Select
            id="mp-quien"
            value={quien}
            onChange={(e) => setQuien(e.target.value)}
            options={vendedores.map((v) => ({
              value: v.id,
              label:
                v.nombre +
                (conExcepcion.has(v.id) ? " ·" : "") +
                (v.activo ? "" : " (ya no está)"),
            }))}
            placeholder="Escoja a una persona"
            style={{ width: "22rem" }}
          />
        </div>
        {persona && (
          <p className="text-xs text-content-muted">
            {persona.categoria_nombre
              ? `Su equipo es ${persona.categoria_nombre}.`
              : "No tiene equipo, así que hoy no se le exige nada: lo que se escriba acá será lo único que se le mida."}
          </p>
        )}
      </div>

      {persona && encendidos.length > 0 && (
        <TableContainer>
          <Table>
            <THead>
              <TR>
                <TH>Qué se mide</TH>
                <TH className="text-right">Su equipo</TH>
                <TH className="text-right">Lo suyo</TH>
                <TH />
              </TR>
            </THead>
            <TBody>
              {encendidos.map((i) => (
                <FilaDePersona key={i.id} indicador={i} persona={persona} metas={metas} />
              ))}
            </TBody>
          </Table>
        </TableContainer>
      )}
    </Card>
  );
}

function FilaDePersona({
  indicador,
  persona,
  metas,
}: {
  indicador: IndicadorVendedor;
  persona: VendedorDelCatalogo;
  metas: MetaDeclarada[];
}) {
  const guardar = useGuardarMetaVendedor();
  const delEquipo = metas.find(
    (m) => m.indicador_id === indicador.id && m.categoria_id === persona.categoria_id,
  );
  const suya = metas.find(
    (m) => m.indicador_id === indicador.id && m.vendedor_id === persona.id,
  );
  const original = suya ? suya.valor : "";
  const [valor, setValor] = useState(original);

  return (
    <TR>
      <TD>
        <div className="font-medium">{indicador.nombre}</div>
        <div className="text-xs text-content-muted">
          {indicador.entre ? "porcentaje · no se escala" : "la meta es mensual"}
        </div>
      </TD>
      <TD className="text-right tabular-nums text-content-muted">
        {delEquipo ? delEquipo.valor : "—"}
      </TD>
      <TD className="text-right">
        <div className="flex items-center justify-end gap-2">
          {valor !== "" && delEquipo && <Badge tone="accent">manda esta</Badge>}
          <Input
            value={valor}
            onChange={(e) => setValor(e.target.value)}
            placeholder="como su equipo"
            aria-label={`${indicador.nombre} de ${persona.nombre}`}
            className="text-right"
            style={{ width: "8rem", display: "inline-block" }}
          />
        </div>
      </TD>
      <TD className="whitespace-nowrap text-right">
        {valor !== original && (
          <Button
            variant="secondary"
            disabled={guardar.isPending}
            onClick={() => {
              guardar.mutate({
                indicador_id: indicador.id,
                categoria_id: "",
                vendedor_id: persona.id,
                valor,
              });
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
