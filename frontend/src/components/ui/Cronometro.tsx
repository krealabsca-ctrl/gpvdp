import { useEffect, useState } from "react";

/**
 * Cronómetro de una espera larga.
 *
 * NACIÓ DE UN DEFECTO REAL: registrar 53.880 cobros tarda 3 m 51 s. El botón mostraba su
 * giratorio todo ese rato y nada más, así que el usuario dio la carga por colgada y la repitió
 * — sobre un proceso que estaba trabajando bien. Un giratorio dice «espere»; no dice «sigo
 * vivo». Los segundos corriendo sí, y son la diferencia entre esperar y volver a empezar.
 */
export function Cronometro({ desde }: { desde: number }) {
  const [ahora, setAhora] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setAhora(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  const seg = Math.max(0, Math.floor((ahora - desde) / 1000));
  const m = Math.floor(seg / 60);
  return (
    <span aria-live="polite">
      {m > 0 ? `${m} m ${String(seg % 60).padStart(2, "0")} s` : `${seg} s`}
    </span>
  );
}
