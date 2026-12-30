import { useState } from "react";

import type { IndicadorVendedor, MagnitudVendedor } from "@/api/cxc";
import { razonEsPorcentaje } from "@/api/cxc";
import {
  Badge,
  Button,
  Card,
  ConfirmDialog,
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
import {
  useActualizarIndicador,
  useBorrarIndicador,
  useCrearIndicador,
} from "@/features/cxc/hooks";
import { mensajeError } from "@/lib/apiError";

/**
 * QUÉ SE PUEDE MEDIR: el catálogo de indicadores.
 *
 * Acá es donde esta pantalla deja de ser una lista de tres casillas y pasa a ser un motor. Una
 * medición nueva —«que recaude ₡5 M al mes», «que su cartera no tarde más de 45 días en
 * arrancar»— se declara acá y aparece sola en la matriz de arriba y en el reporte de
 * Vendedores. Antes cada una era una migración, un cambio en el reporte y una pantalla.
 *
 * LO QUE NO SE PUEDE HACER, y es a propósito: escribir una fórmula. Se ESCOGE de lo que el
 * sistema ya sabe calcular, solo o dividido entre otra cosa. Una casilla donde se escribe
 * aritmética libre es una casilla donde se escribe aritmética equivocada, y el resultado sale
 * en la medición de una persona.
 */
export function CatalogoDeIndicadores({
  indicadores,
  magnitudes,
}: {
  indicadores: IndicadorVendedor[];
  magnitudes: MagnitudVendedor[];
}) {
  const [creando, setCreando] = useState(false);
  const [editando, setEditando] = useState("");

  const apagados = indicadores.filter((i) => !i.activo).length;

  return (
    <Card className="mt-6">
      <div className="flex flex-wrap items-start justify-between gap-2 border-b border-border px-4 py-3">
        <div>
          <h2 className="text-sm font-semibold text-content">Qué se puede medir</h2>
          <p className="mt-1 text-xs text-content-muted">
            Cada medición de acá aparece como una fila en la matriz de arriba y como una columna
            en el detalle de cada vendedor. {indicadores.length - apagados} encendida
            {indicadores.length - apagados === 1 ? "" : "s"}
            {apagados > 0 ? `, ${apagados} apagada${apagados === 1 ? "" : "s"}` : ""}.
          </p>
        </div>
        <Button variant="secondary" onClick={() => setCreando((v) => !v)}>
          {creando ? "Cancelar" : "Agregar una medición"}
        </Button>
      </div>

      {creando && (
        <FormularioIndicador
          magnitudes={magnitudes}
          onListo={() => setCreando(false)}
          onCancelar={() => setCreando(false)}
        />
      )}

      <TableContainer>
        <Table>
          <THead>
            <TR>
              <TH>Medición</TH>
              <TH>Qué mira</TH>
              <TH className="text-right">Mejor</TH>
              <TH />
            </TR>
          </THead>
          <TBody>
            {indicadores.map((i) =>
              editando === i.id ? (
                <TR key={i.id}>
                  <TD colSpan={4}>
                    <FormularioIndicador
                      magnitudes={magnitudes}
                      indicador={i}
                      onListo={() => setEditando("")}
                      onCancelar={() => setEditando("")}
                    />
                  </TD>
                </TR>
              ) : (
                <FilaIndicador
                  key={i.id}
                  indicador={i}
                  magnitudes={magnitudes}
                  onEditar={() => setEditando(i.id)}
                />
              ),
            )}
          </TBody>
        </Table>
      </TableContainer>
    </Card>
  );
}

/** El nombre legible de una magnitud, o su clave si el catálogo no la reconoce. */
function nombreDeMagnitud(magnitudes: MagnitudVendedor[], clave: string): string {
  return magnitudes.find((m) => m.clave === clave)?.nombre ?? clave;
}

function FilaIndicador({
  indicador,
  magnitudes,
  onEditar,
}: {
  indicador: IndicadorVendedor;
  magnitudes: MagnitudVendedor[];
  onEditar: () => void;
}) {
  const actualizar = useActualizarIndicador();
  const borrar = useBorrarIndicador();
  const [confirmando, setConfirmando] = useState(false);

  const cambiarEncendido = () => {
    actualizar.mutate({
      id: indicador.id,
      nombre: indicador.nombre,
      descripcion: indicador.descripcion,
      magnitud: indicador.magnitud,
      entre: indicador.entre,
      direccion: indicador.direccion,
      activo: !indicador.activo,
    });
  };

  return (
    <TR className={indicador.activo ? undefined : "opacity-60"}>
      <TD style={{ whiteSpace: "normal", width: "24rem" }}>
        <div className="flex items-center gap-2">
          <span className="font-medium">{indicador.nombre}</span>
          {!indicador.activo && <Badge tone="neutral">Apagada</Badge>}
          {indicador.de_fabrica && <Badge tone="accent">Del sistema</Badge>}
        </div>
        {indicador.descripcion && (
          <div className="text-xs text-content-muted">{indicador.descripcion}</div>
        )}
      </TD>
      <TD className="text-sm" style={{ whiteSpace: "normal" }}>
        {nombreDeMagnitud(magnitudes, indicador.magnitud)}
        {indicador.entre && (
          <span className="text-content-muted">
            {" "}
            ÷ {nombreDeMagnitud(magnitudes, indicador.entre)}
            {razonEsPorcentaje(magnitudes, indicador.magnitud, indicador.entre) ? " × 100" : ""}
          </span>
        )}
      </TD>
      <TD className="whitespace-nowrap text-right text-sm">
        {indicador.direccion === "MENOS_ES_MEJOR" ? "menos" : "más"}
      </TD>
      <TD className="whitespace-nowrap text-right">
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onEditar}>
            Cambiar
          </Button>
          <Button variant="ghost" onClick={cambiarEncendido} disabled={actualizar.isPending}>
            {indicador.activo ? "Apagar" : "Encender"}
          </Button>
          {/* LOS DEL SISTEMA NO SE BORRAN: sus metas son las que la empresa ya declaró y un
              borrado se las llevaría por delante. Apagarlos logra lo mismo y es reversible. */}
          {!indicador.de_fabrica && (
            <Button variant="ghost" onClick={() => setConfirmando(true)}>
              Borrar
            </Button>
          )}
        </div>
        {(actualizar.isError || borrar.isError) && (
          <div className="text-xs text-danger">
            {mensajeError(actualizar.error ?? borrar.error)}
          </div>
        )}
        {confirmando && (
          <ConfirmDialog
            titulo={`Borrar «${indicador.nombre}»`}
            descripcion="Se borra la medición y, con ella, las metas que se le hayan puesto a cada equipo y a cada persona."
            impacto={[
              "Si solo quiere dejar de verla, apáguela: eso conserva las metas",
              "Los vendedores dejan de medirse contra esto en el reporte",
            ]}
            textoConfirmar="Borrar"
            tono="peligro"
            pendiente={borrar.isPending}
            onConfirmar={() => {
              borrar.mutate(indicador.id, { onSuccess: () => setConfirmando(false) });
            }}
            onCancelar={() => setConfirmando(false)}
          />
        )}
      </TD>
    </TR>
  );
}

function FormularioIndicador({
  magnitudes,
  indicador,
  onListo,
  onCancelar,
}: {
  magnitudes: MagnitudVendedor[];
  indicador?: IndicadorVendedor;
  onListo: () => void;
  onCancelar: () => void;
}) {
  const crear = useCrearIndicador();
  const actualizar = useActualizarIndicador();

  const [nombre, setNombre] = useState(indicador?.nombre ?? "");
  const [descripcion, setDescripcion] = useState(indicador?.descripcion ?? "");
  const [magnitud, setMagnitud] = useState(indicador?.magnitud ?? "");
  const [entre, setEntre] = useState(indicador?.entre ?? "");
  const [direccion, setDireccion] = useState(indicador?.direccion ?? "MAS_ES_MEJOR");

  const elegida = magnitudes.find((m) => m.clave === magnitud);

  // AL ESCOGER QUÉ MIRAR, LA DIRECCIÓN SE PROPONE SOLA. Nadie tiene que acordarse de que en el
  // PMC menos es mejor; quien quiera otra cosa la cambia.
  const escogerMagnitud = (clave: string) => {
    setMagnitud(clave);
    const m = magnitudes.find((x) => x.clave === clave);
    if (m && !indicador) setDireccion(m.direccion);
  };

  const opciones = magnitudes.map((m) => ({ value: m.clave, label: m.nombre }));
  const guardando = crear.isPending || actualizar.isPending;
  const error = crear.error ?? actualizar.error;

  const guardar = () => {
    if (indicador) {
      actualizar.mutate(
        {
          id: indicador.id,
          nombre,
          descripcion,
          magnitud,
          entre,
          direccion,
          activo: indicador.activo,
        },
        { onSuccess: onListo },
      );
      return;
    }
    crear.mutate({ nombre, descripcion, magnitud, entre, direccion }, { onSuccess: onListo });
  };

  return (
    <div className="flex flex-col gap-3 border-b border-border bg-surface-muted px-4 py-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="flex flex-col gap-1">
          <label htmlFor="ind-nombre" className="text-xs font-medium text-content-muted">
            Cómo se llama
          </label>
          <Input
            id="ind-nombre"
            value={nombre}
            onChange={(e) => setNombre(e.target.value)}
            placeholder="Recaudo del mes"
            style={{ width: "16rem" }}
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="ind-magnitud" className="text-xs font-medium text-content-muted">
            Qué mira
          </label>
          <Select
            id="ind-magnitud"
            value={magnitud}
            onChange={(e) => escogerMagnitud(e.target.value)}
            options={opciones}
            placeholder="Escoja qué medir"
            style={{ width: "18rem" }}
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="ind-entre" className="text-xs font-medium text-content-muted">
            Dividido entre (opcional)
          </label>
          <Select
            id="ind-entre"
            value={entre}
            onChange={(e) => setEntre(e.target.value)}
            options={opciones.filter((o) => o.value !== magnitud)}
            placeholder="nada: se mide tal cual"
            style={{ width: "18rem" }}
          />
        </div>
        <div className="flex flex-col gap-1">
          <label htmlFor="ind-direccion" className="text-xs font-medium text-content-muted">
            Qué es mejor
          </label>
          <Select
            id="ind-direccion"
            value={direccion}
            onChange={(e) => setDireccion(e.target.value as "MAS_ES_MEJOR" | "MENOS_ES_MEJOR")}
            options={[
              { value: "MAS_ES_MEJOR", label: "Más es mejor" },
              { value: "MENOS_ES_MEJOR", label: "Menos es mejor" },
            ]}
            style={{ width: "11rem" }}
          />
        </div>
      </div>

      <div className="flex flex-col gap-1">
        <label htmlFor="ind-desc" className="text-xs font-medium text-content-muted">
          Explicación (opcional)
        </label>
        <Input
          id="ind-desc"
          value={descripcion}
          onChange={(e) => setDescripcion(e.target.value)}
          placeholder="Para quien lo lea dentro de seis meses"
          style={{ width: "100%" }}
        />
      </div>

      {/* QUÉ VA A PASAR, DICHO ANTES DE GUARDAR. Sin esta línea, la diferencia entre una
          magnitud sola y una razón solo se descubre viendo el resultado en el reporte. */}
      {elegida && (
        <p className="text-xs text-content-muted">
          {entre ? (
            <>
              {razonEsPorcentaje(magnitudes, magnitud, entre) ? (
                <>
                  Se medirá como un <b>porcentaje</b>:{" "}
                </>
              ) : (
                <>
                  Se medirá como una <b>razón</b> con unidad propia —no un porcentaje, porque
                  arriba y abajo no miden lo mismo—:{" "}
                </>
              )}
              {elegida.nombre.toLowerCase()} entre{" "}
              {(magnitudes.find((m) => m.clave === entre)?.nombre ?? entre).toLowerCase()}. La
              meta no se escala con el período.
            </>
          ) : (
            <>
              {elegida.que}{" "}
              {elegida.acumula ? (
                <>
                  La meta se declara <b>por mes</b> y se escala sola al período que se mire.
                </>
              ) : (
                <>Esta cifra no se acumula, así que la meta se compara tal cual.</>
              )}
            </>
          )}
        </p>
      )}

      <div className="flex items-center gap-2">
        <Button onClick={guardar} disabled={!nombre.trim() || !magnitud || guardando}>
          {indicador ? "Guardar" : "Agregar"}
        </Button>
        <Button variant="ghost" onClick={onCancelar}>
          Cancelar
        </Button>
        {error != null && <span className="text-xs text-danger">{mensajeError(error)}</span>}
      </div>
    </div>
  );
}
