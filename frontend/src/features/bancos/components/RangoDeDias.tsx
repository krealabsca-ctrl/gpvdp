/**
 * El rango de DÍAS DEL MES, al lado del rango de meses (8-dic-2026).
 *
 * EL PEDIDO (Director Financiero): «a pesar de estar viendo un rango de meses, también ahora puedo
 * agregar un rango de días, ese rango me dice por ejemplo cómo estuve en gastos del 15 al 20 de
 * cada mes, o bien cuántos ingresos entraron del 27 al 31 en los últimos meses».
 *
 * ── NO ES UN TERCER Y CUARTO MES: SE APLICA ADENTRO DE CADA UNO ─────────────────────────────
 *
 * «Del 15 al 20» sobre enero-abril son CUATRO tramos, uno por mes, no un tramo del 15 de enero al
 * 20 de abril. Por eso el rótulo dice «de cada mes» y no una fecha: es la única palabra que separa
 * las dos lecturas, y la de un tramo corrido es la que se asume por costumbre.
 *
 * ── LAS DOS PUNTAS O NINGUNA ────────────────────────────────────────────────────────────────
 *
 * El servidor rechaza media ventana, así que la pantalla no la manda: mientras falta una punta el
 * control avisa y las consultas siguen trayendo el mes entero. Media ventana escrita no es «del 15
 * en adelante», es un campo a medio llenar, y mostrar el mes completo bajo un rótulo que dice «del
 * 15» sería peor que no tener el filtro.
 */
import { Input } from "@/components/ui";
import type { RangoDias } from "@/api/bancos";

/** El rango vacío: sin filtro. Vive acá, con el control, y no en la capa de API: las pruebas de
 * pantalla mockean `@/api/bancos` entero, y un VALOR importado de ahí se les cae. */
export const SIN_RANGO_DE_DIAS: RangoDias = { desde: "", hasta: "" };

/**
 * true si las dos puntas están puestas y son un rango válido.
 *
 * La MISMA regla que aplica `diasEnLaConsulta` en la capa de API, y a propósito en los dos lados:
 * allá decide si el filtro VIAJA, acá si la pantalla esconde las columnas de meta. Si solo una de
 * las dos mirara, habría un estado en que se pide el mes entero y se dibuja como si fuera recortado.
 */
export function rangoCompleto(r: RangoDias): boolean {
  const d = Number(r.desde);
  const h = Number(r.hasta);
  return (
    r.desde !== "" &&
    r.hasta !== "" &&
    Number.isInteger(d) &&
    Number.isInteger(h) &&
    d >= 1 &&
    h <= 31 &&
    d <= h
  );
}

/** El reparo a mostrar debajo del control, vacío si no hay ninguno. */
export function reparoDelRango(r: RangoDias): string {
  if (r.desde === "" && r.hasta === "") return "";
  if (r.desde === "" || r.hasta === "") {
    return "Ponga los dos días para filtrar; con uno solo se sigue viendo el mes completo.";
  }
  const d = Number(r.desde);
  const h = Number(r.hasta);
  if (!Number.isInteger(d) || !Number.isInteger(h) || d < 1 || h > 31) {
    return "Los días van del 1 al 31.";
  }
  // «Del 28 al 3» sería un tramo que cruza de un mes al otro: otra cosa, y nadie la pidió.
  if (d > h) return "El primer día no puede ser mayor que el segundo.";
  return "";
}

export function RangoDeDias({
  valor,
  onChange,
}: {
  valor: RangoDias;
  onChange: (r: RangoDias) => void;
}) {
  const reparo = reparoDelRango(valor);
  return (
    <div className="flex flex-col gap-1">
      <div className="flex flex-wrap items-end gap-3">
        <Input
          label="Día desde"
          type="number"
          min={1}
          max={31}
          placeholder="—"
          value={valor.desde}
          onChange={(e) => onChange({ ...valor, desde: e.target.value })}
          className="w-28"
        />
        <Input
          label="Día hasta"
          type="number"
          min={1}
          max={31}
          placeholder="—"
          value={valor.hasta}
          onChange={(e) => onChange({ ...valor, hasta: e.target.value })}
          className="w-28"
        />
        {(valor.desde !== "" || valor.hasta !== "") && (
          <button
            type="button"
            onClick={() => onChange(SIN_RANGO_DE_DIAS)}
            className="pb-2 text-sm text-accent hover:underline"
          >
            Quitar
          </button>
        )}
      </div>
      {reparo ? (
        <p className="text-xs text-pendiente">{reparo}</p>
      ) : (
        // El rótulo en gris: dice «de cada mes» incluso con el filtro puesto, que es lo que evita
        // leerlo como un tramo corrido entre el primer mes y el último.
        <p className="text-xs text-content-muted">
          {rangoCompleto(valor)
            ? `Mirando solo del ${valor.desde} al ${valor.hasta} de cada mes del rango.`
            : "Opcional: recorta cada mes a unos días (p. ej. del 15 al 20)."}
        </p>
      )}
    </div>
  );
}
