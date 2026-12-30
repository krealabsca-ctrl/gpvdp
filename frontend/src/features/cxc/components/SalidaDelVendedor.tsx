import { useState } from "react";

import type { VendedorDelCatalogo } from "@/api/cxc";
import { Button, Input } from "@/components/ui";
import { useMarcarSalidaVendedor, useReactivarVendedor } from "@/features/cxc/hooks";
import { mensajeError } from "@/lib/apiError";

/**
 * EL VENDEDOR QUE YA NO ESTÁ.
 *
 * «Por data existen vendedores que existen pero ya no son operativos en la empresa» (Jefatura,
 * 29-dic-2026). De los 88 del catálogo, 61 no venden desde antes de 2026 y el más viejo desde
 * abril de 2017.
 *
 * LA FECHA NO ES UN ADORNO, ES LA REGLA DE PAGO. La Jefatura eligió que quien se va comisiona
 * lo que entró hasta ese día, ni un colón después. Sin la fecha, el sistema tendría que elegir
 * entre pagarle todo o no pagarle nada, y las dos son decisiones de plata que nadie tomó. Por
 * eso el campo es obligatorio y por eso lo que se dice al pedirla es qué va a pasar con su
 * comisión, no «marcar como inactivo».
 *
 * Y SE PUEDE DESHACER. Desactivar algo sin forma de volver atrás ya pasó en este ERP con los
 * departamentos; acá reactivar está en el mismo lugar donde se marcó la salida.
 *
 * VA PARTIDO EN DOS A PROPÓSITO: en la celda solo el botón, y el editor de la fecha en una
 * fila propia debajo. Metido en la celda, el campo más los dos botones estiraban la tabla de
 * 1094 px a 1321 y el «Confirmar» quedaba fuera de la ventana: la tabla no se veía rota, se
 * escondía tras la barra de arrastre, que es como este ERP ha perdido botones antes.
 */
export function SalidaDelVendedor({
  v,
  pidiendo,
  onPedir,
}: {
  v: VendedorDelCatalogo;
  pidiendo: boolean;
  onPedir: (abrir: boolean) => void;
}) {
  const reactivar = useReactivarVendedor();

  if (!v.activo) {
    return (
      <div className="flex flex-col items-end gap-1">
        <span className="whitespace-nowrap text-xs text-content-muted">
          Salió el {fechaCorta(v.fecha_salida)}
        </span>
        <Button
          variant="ghost"
          size="sm"
          disabled={reactivar.isPending}
          onClick={() => reactivar.mutate(v.id)}
        >
          Volvió
        </Button>
        {reactivar.isError && (
          <span className="text-xs text-danger">{mensajeError(reactivar.error)}</span>
        )}
      </div>
    );
  }

  if (pidiendo) {
    return (
      <span className="whitespace-nowrap text-xs text-content-muted">Escriba la fecha ↓</span>
    );
  }
  return (
    <Button variant="ghost" size="sm" onClick={() => onPedir(true)}>
      Ya no está
    </Button>
  );
}

/**
 * El editor de la fecha, pensado para vivir en una fila aparte: ahí tiene el ancho de la tabla
 * entera y nada se sale.
 */
export function EditorDeSalida({
  v,
  onListo,
}: {
  v: VendedorDelCatalogo;
  onListo: () => void;
}) {
  const marcar = useMarcarSalidaVendedor();
  const [fecha, setFecha] = useState("");

  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm">
          ¿Hasta qué día estuvo <b>{v.nombre}</b> en la empresa?
        </span>
        <Input
          type="date"
          value={fecha}
          onChange={(e) => setFecha(e.target.value)}
          aria-label={`Fecha de salida de ${v.nombre}`}
          style={{ width: "10rem" }}
        />
        <Button
          size="sm"
          disabled={!fecha || marcar.isPending}
          onClick={() => {
            marcar.mutate({ id: v.id, fechaSalida: fecha }, { onSuccess: onListo });
          }}
        >
          Confirmar
        </Button>
        <Button variant="ghost" size="sm" onClick={onListo}>
          Cancelar
        </Button>
      </div>
      <span className="text-xs text-content-muted">
        Comisiona lo que entró hasta ese día. Sus ventas y su historia se conservan.
      </span>
      {marcar.isError && <span className="text-xs text-danger">{mensajeError(marcar.error)}</span>}
    </div>
  );
}

/** AAAA-MM-DD a DD/MM/AAAA. Una fecha en formato de base de datos se lee como un código. */
function fechaCorta(iso: string): string {
  const [a, m, d] = iso.split("-");
  return a && m && d ? `${d}/${m}/${a}` : iso || "—";
}
