/**
 * Primitivas de tabla densa (sin @tanstack/react-table: no está instalado y no
 * se pueden agregar deps en este entorno sin Node). Es una tabla HTML simple,
 * accesible, con scroll horizontal en contenedor propio para no romper el layout.
 *
 * Para columnas de montos usar la clase `.tabular-nums` y `text-right`.
 */

import type { HTMLAttributes, TdHTMLAttributes, ThHTMLAttributes } from "react";
import { cn } from "@/lib/cn";

/**
 * COLUMNAS QUE SE CAEN CUANDO NO CABEN.
 *
 * `TableContainer` tiene `overflow-x-auto`, así que una tabla ancha nunca rompe la página: se
 * esconde detrás de una barra de arrastre horizontal, que es peor, porque nada avisa de que
 * falta algo. Medido el 16-dic-2026 en «Mi presupuesto», ventana de 1024: la tabla mes a mes
 * pedía 905 px y el contenedor daba 590. Un tercio de las columnas, invisible.
 *
 * Con estas clases una columna se cae entera —encabezado y celdas— mientras no haya sitio. Se
 * usan SOLO en columnas que el lector puede reponer de cabeza (una resta) o que traen un dato
 * en una fila de doce; lo que contesta la pregunta de la pantalla se queda siempre.
 *
 * El corte sale del ancho útil medido: el contenedor es la ventana menos unos 434 px de menús,
 * así que a 1024 quedan 590 px y a 1280 quedan 846.
 */
export const COL_DESDE_XL = "hidden xl:table-cell";

/** Contenedor con overflow-x para que la tabla ancha no desborde la página. */
export function TableContainer({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        "w-full overflow-x-auto rounded-xl border border-border bg-surface-raised shadow-card",
        className,
      )}
      {...props}
    />
  );
}

export function Table({ className, ...props }: HTMLAttributes<HTMLTableElement>) {
  return <table className={cn("w-full border-collapse text-sm", className)} {...props} />;
}

export function THead({ className, ...props }: HTMLAttributes<HTMLTableSectionElement>) {
  return (
    <thead
      className={cn("border-b border-border bg-surface-muted/60", className)}
      {...props}
    />
  );
}

export function TBody({ className, ...props }: HTMLAttributes<HTMLTableSectionElement>) {
  return <tbody className={className} {...props} />;
}

export function TR({ className, ...props }: HTMLAttributes<HTMLTableRowElement>) {
  return (
    <tr
      className={cn("border-b border-border last:border-0 hover:bg-surface-muted/40", className)}
      {...props}
    />
  );
}

export function TH({ className, ...props }: ThHTMLAttributes<HTMLTableCellElement>) {
  return (
    <th
      scope="col"
      className={cn(
        "whitespace-nowrap px-3 py-2 text-left text-xs font-semibold uppercase tracking-wide text-content-muted",
        className,
      )}
      {...props}
    />
  );
}

export function TD({ className, ...props }: TdHTMLAttributes<HTMLTableCellElement>) {
  return (
    <td className={cn("whitespace-nowrap px-3 py-2 align-middle text-content", className)} {...props} />
  );
}
