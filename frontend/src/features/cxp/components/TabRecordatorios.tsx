/**
 * CxP — Lo que el sistema hace solo con las responsabilidades (migraciones 0144 y 0145).
 *
 * Son DOS cosas distintas y por eso van en dos tarjetas con su propio interruptor:
 *
 *   · ABRIR EL MES (0145), que no le escribe a nadie y nace ENCENDIDO;
 *   · LOS AVISOS POR CORREO (0144), que salen a nombre de la empresa y nacen APAGADOS.
 *
 * Juntarlas en un solo interruptor obligaría a elegir el más restrictivo de los dos, y entonces
 * el olvido del mes —que es el problema más grave— quedaría sin resolver esperando a que alguien
 * encienda algo que manda correos.
 *
 * ── Los recordatorios (migración 0144) ──
 *
 * POR QUÉ EXISTE. Hasta hoy esta pantalla había que abrirla, y lo decía al pie con todas sus
 * letras: el sistema no mandaba un solo aviso. Un calendario que solo sirve si alguien se
 * acuerda de mirarlo no es un calendario, es una lista.
 *
 * QUÉ MANDA (lo eligió el usuario el 17-dic-2026, las dos cosas juntas):
 *   · el RESUMEN del primer día hábil de la semana, con todo lo que le toca a esa persona;
 *   · y los PUNTUALES: tres días antes de cada vencimiento, y el día después si sigue abierto.
 *
 * POR QUÉ NACE APAGADO. Encenderlo hace que el sistema empiece a escribirle a gente a nombre de
 * la empresa. Esa es una decisión de alguien, no el efecto de instalar una actualización.
 */

import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  ErrorState,
  LoadingState,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
  useToast,
} from "@/components/ui";
import { mensajeError } from "@/lib/apiError";
import {
  useAperturaAutomatica,
  useCorrerApertura,
  useCorrerRecordatorios,
  useEncenderApertura,
  useEncenderRecordatorios,
  useRecordatorios,
} from "@/features/cxp/hooks";
import type { ClaseRecordatorio, RecordatorioEnviado } from "@/api/cxp";

const ETIQUETA: Record<ClaseRecordatorio, string> = {
  SEMANAL: "Resumen de la semana",
  POR_VENCER: "Vence en 3 días",
  VENCIDA: "Venció ayer",
};

const TONO: Record<ClaseRecordatorio, "neutral" | "pendiente" | "negativo"> = {
  SEMANAL: "neutral",
  POR_VENCER: "pendiente",
  VENCIDA: "negativo",
};

export function TabRecordatorios({ puedeEditar }: { puedeEditar: boolean }) {
  const q = useRecordatorios();
  const encender = useEncenderRecordatorios();
  const correr = useCorrerRecordatorios();
  const toast = useToast();

  if (q.isLoading) return <LoadingState />;
  if (q.isError) return <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />;

  const estado = q.data;
  const encendido = estado?.encendido ?? false;
  const historial = estado?.historial ?? [];

  const cambiar = (valor: boolean) => {
    encender.mutate(valor, {
      onSuccess: () =>
        toast.success(
          valor
            ? "Los recordatorios quedaron encendidos."
            : "Los recordatorios quedaron apagados: el sistema no va a avisar nada.",
        ),
      onError: (e) => toast.error(mensajeError(e)),
    });
  };

  const correrAhora = () => {
    correr.mutate(undefined, {
      onSuccess: (r) => {
        const partes: string[] = [];
        if (r.enviados > 0) partes.push(`${r.enviados} correo(s) enviado(s)`);
        if (r.omitidos > 0) partes.push(`${r.omitidos} ya habían salido hoy`);
        if (r.fallidos > 0) partes.push(`${r.fallidos} falló/fallaron`);
        if (r.sin_correo.length > 0) partes.push(`${r.sin_correo.length} sin correo en su ficha`);
        if (partes.length === 0) {
          toast.info("Hoy no corresponde ningún aviso. No se mandó nada.");
          return;
        }
        if (r.fallidos > 0) toast.error(partes.join(" · "));
        else toast.success(partes.join(" · "));
      },
      onError: (e) => toast.error(mensajeError(e)),
    });
  };

  return (
    <div className="space-y-4">
      <TarjetaApertura puedeEditar={puedeEditar} />

      <Card>
        <CardHeader>
          <CardTitle>Avisos por correo</CardTitle>
        </CardHeader>
        <CardContent className="space-y-4 text-sm">
          <div className="flex flex-wrap items-center gap-3">
            <Badge tone={encendido ? "positivo" : "neutral"}>
              {encendido ? "Encendidos" : "Apagados"}
            </Badge>
            {puedeEditar && (
              <>
                <Button
                  variant={encendido ? "secondary" : "primary"}
                  onClick={() => cambiar(!encendido)}
                  disabled={encender.isPending}
                >
                  {encendido ? "Apagar los avisos" : "Encender los avisos"}
                </Button>
                <Button variant="secondary" onClick={correrAhora} disabled={correr.isPending}>
                  {correr.isPending ? "Mandando…" : "Correr ahora"}
                </Button>
              </>
            )}
          </div>

          <p className="text-content-muted">
            El sistema le escribe a quien tiene cada responsabilidad a su cargo:
          </p>
          <ul className="ml-5 list-disc space-y-1 text-content-muted">
            <li>
              <b>El primer día hábil de la semana</b>, un resumen con todo lo que le toca y sigue
              abierto. Si el lunes es feriado, sale el martes.
            </li>
            <li>
              <b>Tres días antes</b> de cada vencimiento, solo al titular. Tres días es lo que toma
              gestionar una transferencia sin correr.
            </li>
            <li>
              <b>El día después de vencer</b>, si el mes sigue abierto: al titular <b>y al
              suplente</b>, que para eso está.
            </li>
          </ul>
          <p className="text-content-muted">
            Cada persona recibe <b>un solo correo</b> por aviso con todas sus obligaciones juntas,
            nunca uno por cada una. El texto se edita en Configuración › Plantillas de correo.
          </p>
          <p className="text-content-muted">
            Si no está seguro de que el correo saliente funcione, use <b>Correr ahora</b>: manda lo
            que corresponda a hoy y le dice exactamente qué pasó. No puede duplicar nada —lo que ya
            salió hoy queda como «ya habían salido»— y si hoy no toca aviso, no inventa ninguno.
          </p>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>Lo que se ha mandado</CardTitle>
        </CardHeader>
        <CardContent>
          {historial.length === 0 ? (
            <EmptyState message="Todavía no ha salido ningún recordatorio." />
          ) : (
            <TableContainer>
              <Table>
                <THead>
                  <TR>
                    <TH>Día</TH>
                    <TH>Aviso</TH>
                    <TH>A quién</TH>
                    <TH className="text-right">Obligaciones</TH>
                    <TH>Resultado</TH>
                  </TR>
                </THead>
                <TBody>
                  {historial.map((r) => (
                    <FilaEnviado key={r.id} r={r} />
                  ))}
                </TBody>
              </Table>
            </TableContainer>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function FilaEnviado({ r }: { r: RecordatorioEnviado }) {
  return (
    <TR>
      <TD>{r.dia}</TD>
      <TD>
        <Badge tone={TONO[r.clase]}>{ETIQUETA[r.clase]}</Badge>
      </TD>
      <TD>
        <div>{r.usuario || "—"}</div>
        {r.email && <div className="text-xs text-content-muted">{r.email}</div>}
      </TD>
      <TD className="text-right">{r.cuantas}</TD>
      <TD>
        {r.error ? (
          /* El fallo se muestra entero y no se esconde tras un ícono: un recordatorio que no
             salió es indistinguible de uno que no hacía falta, y esta celda es la única
             diferencia visible. */
          <span className="text-negativo">No salió: {r.error}</span>
        ) : (
          <span className="text-content-muted">Enviado {r.enviado_en}</span>
        )}
      </TD>
    </TR>
  );
}

/**
 * Abrir el mes solo (migración 0145).
 *
 * EL OLVIDO DEL OLVIDO: si nadie abre el mes no hay filas, y sin filas no hay nada vencido ni
 * nada por vencer. El tablero queda en cero y todo parece en orden — el silencio se ve igual
 * que el éxito. Por eso esto nace encendido: no manda nada afuera, hace lo mismo que el botón.
 */
function TarjetaApertura({ puedeEditar }: { puedeEditar: boolean }) {
  const q = useAperturaAutomatica();
  const encender = useEncenderApertura();
  const correr = useCorrerApertura();
  const toast = useToast();

  // Si la consulta falla NO se dibuja el interruptor: un badge que dice «Apagada» porque no se
  // pudo leer el estado es peor que no mostrar nada —alguien lo encendería creyendo que estaba
  // apagado, o se quedaría tranquilo creyendo que no abre nada—.
  if (q.isError) {
    return (
      <Card>
        <CardHeader>
          <CardTitle>Abrir el mes solo</CardTitle>
        </CardHeader>
        <CardContent>
          <ErrorState message={mensajeError(q.error)} onRetry={() => void q.refetch()} />
        </CardContent>
      </Card>
    );
  }

  const encendido = q.data?.encendido ?? false;
  const historial = q.data?.historial ?? [];

  const cambiar = (valor: boolean) =>
    encender.mutate(valor, {
      onSuccess: () =>
        toast.success(
          valor
            ? "El mes se va a abrir solo."
            : "Apagado: el mes vuelve a depender de que alguien lo abra.",
        ),
      onError: (e) => toast.error(mensajeError(e)),
    });

  const correrAhora = () =>
    correr.mutate(undefined, {
      onSuccess: (r) => {
        if (r.apagada) toast.info("La apertura automática está apagada.");
        else if (r.creadas > 0)
          toast.success(`Se abrieron ${r.creadas} responsabilidad(es) de ${r.periodo}.`);
        else toast.info(`${r.periodo} ya estaba abierto. No se creó nada.`);
      },
      onError: (e) => toast.error(mensajeError(e)),
    });

  return (
    <Card>
      <CardHeader>
        <CardTitle>Abrir el mes solo</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4 text-sm">
        <div className="flex flex-wrap items-center gap-3">
          <Badge tone={encendido ? "positivo" : "neutral"}>
            {encendido ? "Encendida" : "Apagada"}
          </Badge>
          {puedeEditar && (
            <>
              <Button
                variant={encendido ? "secondary" : "primary"}
                onClick={() => cambiar(!encendido)}
                disabled={encender.isPending}
              >
                {encendido ? "Apagar" : "Encender"}
              </Button>
              <Button variant="secondary" onClick={correrAhora} disabled={correr.isPending}>
                {correr.isPending ? "Abriendo…" : "Abrir ahora el mes"}
              </Button>
            </>
          )}
        </div>

        <p className="text-content-muted">
          Si nadie abre el mes no hay filas, y sin filas <b>nada aparece vencido y todo parece en
          orden</b>. Con esto encendido el sistema abre el mes en curso aunque nadie se acuerde:
          crea lo mismo que el botón «Abrir el mes», con las mismas fechas corridas al día hábil.
        </p>
        <p className="text-content-muted">
          <b>Nunca abre meses pasados.</b> Si falta un mes viejo, se abre a mano mirándolo: abrir
          hacia atrás llenaría la pantalla de obligaciones vencidas que ya nadie puede resolver.
        </p>

        {historial.length > 0 && (
          <div>
            <p className="mb-2 text-content-muted">Meses que abrió el sistema:</p>
            <TableContainer>
              <Table>
                <THead>
                  <TR>
                    <TH>Mes</TH>
                    <TH className="text-right">Responsabilidades</TH>
                    <TH>Cuándo</TH>
                  </TR>
                </THead>
                <TBody>
                  {historial.map((a) => (
                    <TR key={a.periodo}>
                      <TD>{a.periodo}</TD>
                      <TD className="text-right">{a.cuantas}</TD>
                      <TD className="text-content-muted">{a.abierto_en}</TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            </TableContainer>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
