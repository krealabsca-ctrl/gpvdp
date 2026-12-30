/**
 * El saldo que traía el archivo del sistema viejo, debajo del que calcula este sistema.
 *
 * POR QUÉ DEBAJO Y NO EN UNA COLUMNA NUEVA. La parrilla de la cartera ya se sale del ancho de la
 * ventana y se esconde tras la barra de arrastre horizontal; una columna más empuja a la derecha
 * algo que nadie va a ver. Debajo del saldo no cuesta ancho y queda justo al lado de lo que hay
 * que comparar.
 *
 * POR QUÉ NO ES UN ERROR CUANDO NO CUADRAN. Los dos números NO miden lo mismo: este sistema suma
 * las cuotas abiertas desde la fecha de próximo pago del contrato, y el origen arma su saldo con
 * otra regla que todavía no está escrita. Medido sobre Coopeprofa el 22-dic-2026: en el 91 % de
 * los contratos el saldo del origen es múltiplo exacto de la cuota y en el resto lo que sobra son
 * montos redondos, que parecen abonos parciales. Por eso la diferencia se SEÑALA para que alguien
 * la mire, y no se pinta de rojo como si fuera una falla.
 */
import { cn } from "@/lib/cn";
import { formatMoneda, toNumber } from "@/lib/format";

export function SaldoDelOrigen({ saldoOrigen, saldo }: { saldoOrigen: string | null; saldo: string }) {
  // Sin dato del origen no se dibuja nada: una línea que dice «—» solo gasta espacio.
  if (saldoOrigen === null || saldoOrigen === undefined || saldoOrigen === "") return null;

  const delOrigen = toNumber(saldoOrigen);
  const calculado = toNumber(saldo);
  const diferencia = delOrigen - calculado;
  // Un colón de diferencia es redondeo, no desacuerdo.
  const cuadra = Math.abs(diferencia) < 1;
  const signo = diferencia > 0 ? "+" : "−";

  return (
    <span
      className={cn("block text-[11px] font-normal", cuadra ? "text-content-muted" : "text-accent")}
      title={
        cuadra
          ? "Coincide con el saldo que traía el archivo del sistema de origen."
          : `El archivo del origen dice ${formatMoneda(saldoOrigen)}, ${signo}${formatMoneda(String(Math.abs(diferencia)))} contra lo que calcula este sistema. Los dos números no se arman igual: aquí se suman las cuotas abiertas desde la fecha de próximo pago.`
      }
    >
      origen {formatMoneda(saldoOrigen)}
    </span>
  );
}
