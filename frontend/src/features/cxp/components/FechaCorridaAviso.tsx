/**
 * CxP — «No es el día que usted escribió, y acá está el porqué» (migración 0143).
 *
 * Una fila que dice «vence el viernes 13» cuando el acuerdo dice «el 15 de cada mes» es una
 * contradicción a la vista, y quien la encuentra no tiene cómo saber si el sistema se equivocó o
 * si alguien cambió el acuerdo. Esta línea responde esa pregunta en el mismo lugar donde aparece.
 *
 * Vive aparte porque la usan las dos pantallas del mes: la lista completa y «Lo mío del mes».
 */

import { formatFecha } from "@/lib/format";

/**
 * El día de la semana en español. Se calcula acá y no en el servidor porque la fila ya trae las
 * dos fechas; `T12:00:00` evita que la zona horaria la corra un día, que es el error clásico de
 * construir una fecha desde `YYYY-MM-DD` en el navegador.
 */
function diaDeLaSemana(iso: string): string {
  const d = new Date(`${iso}T12:00:00`);
  const dias = ["domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"];
  return dias[d.getDay()] ?? "";
}

export function FechaCorridaAviso({ venceEn, venceNominal }: { venceEn: string; venceNominal: string }) {
  if (!venceNominal || venceNominal === venceEn) return null;
  const adelantada = venceEn < venceNominal;
  return (
    <span
      className="mt-0.5 block text-xs text-content-muted"
      title={`El acuerdo dice el día ${venceNominal.slice(8)}, que este mes cae ${diaDeLaSemana(venceNominal)}. La fecha se movió al día hábil porque así se declaró la responsabilidad.`}
    >
      {adelantada ? "adelantado" : "corrido"} del {diaDeLaSemana(venceNominal)} {formatFecha(venceNominal)}
    </span>
  );
}
