/**
 * CÓMO SE MIDE AL GESTOR DE COBROS — la pantalla donde se declara.
 *
 * Las siete metas existían desde el día uno, pero solo se podían tocar en la parrilla técnica de
 * parámetros, como `META_COBERTURA_GESTION` en letra de máquina junto a treinta claves más. La
 * Jefatura de Cobros no tiene por qué saber el nombre interno de una clave para decir qué le
 * exige a su equipo (pedido el 23-dic-2026).
 *
 * Acá cada indicador se declara en el idioma del negocio: qué mide, cómo se calcula, si es piso
 * o techo, y dónde se va a leer el número. La meta es un campo; lo demás es lo que hace falta
 * saber para ponerla con criterio.
 *
 * NO inventa ninguna medición: los siete indicadores y las cuatro reglas son los que el motor ya
 * lee (`metasDelGestor` en el servicio). Esta pantalla no agrega indicadores, los explica.
 *
 * Y guarda por el mismo endpoint en lote que la parrilla técnica: si una clave va mal, no se
 * guarda ninguna.
 */
import { useEffect, useState, type FormEvent } from "react";
import {
  Button,
  Card,
  CardContent,
  Input,
  useToast,
} from "@/components/ui";
import { mensajeError } from "@/lib/apiError";
import { useGuardarParametrosCxc } from "@/features/cxc/hooks";
import type { ParametroCxc } from "@/api/cxc";

/** Un indicador del gestor: la clave que lo guarda y lo que hay que saber para ponerle meta. */
type Indicador = {
  clave: string;
  nombre: string;
  /** Qué mide, en una frase. */
  mide: string;
  /** La fórmula en palabras: sobre qué se divide. El denominador es lo que casi siempre se
   *  malinterpreta, así que se dice entero. */
  formula: string;
  /** `piso`: cumplir es llegar o pasar. `techo`: cumplir es NO pasarse. */
  sentido: "piso" | "techo";
  donde: string;
};

/**
 * Los siete, en el orden en que se leen en la pantalla de Gestores.
 *
 * El texto sale de lo que el motor hace de verdad, no de lo que debería hacer: «Datos» dice que
 * no comprueba que el dato nuevo sirva, porque no lo comprueba.
 */
const INDICADORES: Indicador[] = [
  {
    clave: "META_RECUPERADO",
    nombre: "Recuperado",
    mide: "De la plata que estaba vencida en su cartera, cuánta entró en el período.",
    formula: "cobros del período ÷ lo que estaba vencido al empezar el período",
    sentido: "piso",
    donde: "Gestores y Efectividad del gestor",
  },
  {
    clave: "META_COBERTURA_GESTION",
    nombre: "Trabajado (cobertura)",
    mide:
      "Cuántos contratos distintos de su cartera tocó. Son contratos, no llamadas: llamar diez " +
      "veces al mismo cliente no es haber trabajado diez.",
    formula: "contratos suyos con alguna gestión en el período ÷ contratos de su cartera",
    sentido: "piso",
    donde: "Gestores",
  },
  {
    clave: "META_CUMPLIMIENTO_PROMESAS",
    nombre: "Promesas cumplidas",
    mide:
      "De lo que le prometieron, cuánto se pagó. El denominador son solo las promesas que YA se " +
      "pueden juzgar: una promesa para dentro de diez días no es un incumplimiento.",
    formula: "promesas pagadas ÷ promesas ya vencidas (más los días de gracia)",
    sentido: "piso",
    donde: "Gestores",
  },
  {
    clave: "META_CONTACTOS_EFECTIVOS",
    nombre: "Contactos efectivos",
    mide:
      "De los intentos que hizo, cuántos llegaron a la persona. Qué cuenta como contacto lo " +
      "decide el catálogo de resultados de gestión, no esta pantalla.",
    formula: "gestiones con resultado de contacto ÷ gestiones intentadas",
    sentido: "piso",
    donde: "Gestores",
  },
  {
    clave: "META_PROMESAS_OBTENIDAS",
    nombre: "Cierre",
    mide:
      "De las veces que sí habló con alguien, en cuántas consiguió un compromiso de pago. Se " +
      "mide sobre los contactos y no sobre los intentos: a quien no contesta no se le puede " +
      "pedir una promesa.",
    formula: "contactos que terminaron en promesa ÷ contactos efectivos",
    sentido: "piso",
    donde: "Gestores",
  },
  {
    clave: "META_SIN_GESTIONAR",
    nombre: "Cartera sin gestionar",
    mide:
      "Qué parte de su cartera vencida nadie tocó. Mira a hoy y hacia atrás, no al período de " +
      "la pantalla.",
    formula: "contratos vencidos sin gestión reciente ÷ contratos vencidos de su cartera",
    sentido: "techo",
    donde: "Gestores",
  },
  {
    clave: "META_DATOS_CORREGIDOS",
    nombre: "Datos corregidos",
    mide:
      "De los contratos que marcó con dato malo, en cuántos cambió después el teléfono o el " +
      "correo. NO comprueba que el dato nuevo sirva: un número equivocado sustituido por otro " +
      "también cuenta.",
    formula: "contratos con el dato cambiado ÷ contratos que marcó con dato malo",
    sentido: "piso",
    donde: "Gestores",
  },
];

/** Las reglas que deciden QUÉ cuenta. Cambiarlas mueve los indicadores de arriba. */
const REGLAS: { clave: string; nombre: string; explica: string; unidad: string }[] = [
  {
    clave: "DIAS_SIN_GESTIONAR",
    nombre: "Cuándo un contrato queda «sin gestionar»",
    explica:
      "Días sin ninguna gestión para que un contrato vencido cuente como abandonado. Bajarlo " +
      "sube el porcentaje de cartera sin gestionar de todo el equipo.",
    unidad: "días",
  },
  {
    clave: "PROMESA_TOLERANCIA_DIAS",
    nombre: "Gracia de una promesa",
    explica:
      "Días después de la fecha prometida antes de darla por incumplida. Mientras corre la " +
      "gracia, la promesa no entra en el denominador de «Promesas cumplidas».",
    unidad: "días",
  },
  {
    clave: "DIAS_PROMESA_VIGENTE",
    nombre: "Vigencia de una promesa",
    explica: "Cuánto tiempo sigue viva una promesa de pago antes de considerarse vencida.",
    unidad: "días",
  },
  {
    clave: "DIAS_CONTACTO_PREVENTIVO",
    nombre: "Aviso antes del vencimiento",
    explica:
      "Cuántos días antes de que venza la cuota entra un contrato al día a la lista de contacto " +
      "preventivo.",
    unidad: "días",
  },
];

export function MedicionDelGestor({
  parametros,
  puedeEditar,
}: {
  parametros: ParametroCxc[];
  puedeEditar: boolean;
}) {
  const toast = useToast();
  const guardar = useGuardarParametrosCxc();
  const [valores, setValores] = useState<Record<string, string>>({});

  // Al recargar la configuración se descartan los borradores: lo que se ve es lo guardado.
  useEffect(() => {
    setValores({});
  }, [parametros]);

  const porClave = new Map(parametros.map((p) => [p.clave, p]));
  const sucios = Object.entries(valores).filter(([k, v]) => {
    const p = porClave.get(k);
    return p !== undefined && v !== p.valor;
  });

  function onGuardar(e: FormEvent) {
    e.preventDefault();
    if (sucios.length === 0) return;
    guardar.mutate(Object.fromEntries(sucios), {
      onSuccess: (res) => {
        toast.success(
          res.cambiados === 0
            ? "No había nada que cambiar."
            : `${res.cambiados} cambio(s) guardado(s).`,
        );
        setValores({});
      },
      // Si una clave del lote está mal, el servidor rechaza TODO: media configuración es peor.
      onError: (err) => toast.error(mensajeError(err)),
    });
  }

  function campo(clave: string, sufijo: string, ancho: string) {
    const p = porClave.get(clave);
    if (!p) return <span className="text-xs text-content-muted">no configurable</span>;
    return (
      <div className="flex items-center gap-1">
        <Input
          type="number"
          min={0}
          value={valores[clave] ?? p.valor}
          onChange={(e) => setValores((v) => ({ ...v, [clave]: e.target.value }))}
          disabled={!puedeEditar}
          aria-label={clave}
          placeholder="—"
          className={ancho}
        />
        <span className="text-xs text-content-muted">{sufijo}</span>
      </div>
    );
  }

  return (
    <form onSubmit={onGuardar} className="flex flex-col gap-4">
      <Card>
        <CardContent className="py-4">
          <h3 className="text-sm font-semibold text-content">Qué se le exige a cada gestor</h3>
          <p className="mt-1 max-w-3xl text-xs text-content-muted">
            Una meta vacía no es una meta de cero: significa que el indicador{" "}
            <strong className="font-medium">se muestra pero no se juzga</strong>. Es la forma de
            decir «esto todavía no se le mide a nadie». Lo que ponga acá es lo que decide si un
            número sale en verde o en rojo en la pantalla de Gestores.
          </p>
          <div className="mt-4 flex flex-col gap-3">
            {INDICADORES.map((ind) => (
              <div
                key={ind.clave}
                className="flex flex-col gap-3 rounded-lg border border-border p-3 sm:flex-row sm:items-start sm:justify-between"
              >
                <div className="max-w-2xl">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-medium text-content">{ind.nombre}</span>
                    <span
                      className={
                        ind.sentido === "techo"
                          ? "rounded bg-warning/15 px-1.5 py-0.5 text-[11px] text-warning"
                          : "rounded bg-success/15 px-1.5 py-0.5 text-[11px] text-success"
                      }
                    >
                      {ind.sentido === "techo" ? "techo: menos es mejor" : "piso: más es mejor"}
                    </span>
                  </div>
                  <p className="mt-1 text-xs text-content-muted">{ind.mide}</p>
                  <p className="mt-1 text-xs text-content-muted">
                    <span className="font-medium">Se calcula:</span> {ind.formula}
                  </p>
                  <p className="mt-1 text-[11px] text-content-muted">Se lee en: {ind.donde}</p>
                </div>
                <div className="shrink-0">{campo(ind.clave, "%", "w-24")}</div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardContent className="py-4">
          <h3 className="text-sm font-semibold text-content">Qué cuenta y qué no</h3>
          <p className="mt-1 max-w-3xl text-xs text-content-muted">
            Estas cuatro reglas no son metas: deciden qué entra en los cálculos de arriba. Mover
            una cambia el resultado de todo el equipo, hacia atrás también, porque los
            indicadores se recalculan cada vez que se abre la pantalla.
          </p>
          <div className="mt-4 flex flex-col gap-3">
            {REGLAS.map((r) => (
              <div
                key={r.clave}
                className="flex flex-col gap-3 rounded-lg border border-border p-3 sm:flex-row sm:items-start sm:justify-between"
              >
                <div className="max-w-2xl">
                  <div className="text-sm font-medium text-content">{r.nombre}</div>
                  <p className="mt-1 text-xs text-content-muted">{r.explica}</p>
                </div>
                <div className="shrink-0">{campo(r.clave, r.unidad, "w-20")}</div>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      {puedeEditar && (
        <div className="flex items-center gap-3">
          <Button type="submit" disabled={sucios.length === 0 || guardar.isPending}>
            {guardar.isPending ? "Guardando…" : "Guardar"}
          </Button>
          <span className="text-xs text-content-muted">
            {sucios.length === 0
              ? "Sin cambios por guardar."
              : `${sucios.length} cambio(s) sin guardar.`}
          </span>
        </div>
      )}
      {!puedeEditar && (
        <p className="text-xs text-content-muted">
          Puede ver cómo se mide, pero no cambiarlo: eso lo decide quien tenga el permiso de
          parámetros de Cuentas por cobrar.
        </p>
      )}
    </form>
  );
}
