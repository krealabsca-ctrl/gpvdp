/**
 * Quién cobra ESTE contrato, y cómo cambiarlo sin salir de la ficha.
 *
 * Antes solo se podía repartir en lote desde la Cartera (filtrar hasta dejar uno y usar «Pasarle
 * lo filtrado a»). Para mover un contrato de manos —que es lo que pasa cuando alguien renuncia,
 * entra de vacaciones o el cliente pide otro trato— eso era dar un rodeo entero.
 *
 * Recibe todo por props, hooks incluidos, para poder probarlo sin montar el árbol de consultas.
 */
import { Select } from "@/components/ui";

/** Lo mínimo que hace falta de un gestor: el catálogo trae bastante más. */
export interface OpcionGestor {
  id: string;
  nombre: string;
  activo: boolean;
}

export function GestorDelContrato({
  gestorId,
  gestor,
  gestorOrigen,
  gestores,
  puedeAsignar,
  guardando = false,
  error = "",
  onAsignar,
}: {
  gestorId: string;
  gestor: string;
  gestorOrigen: string;
  gestores: OpcionGestor[];
  puedeAsignar: boolean;
  guardando?: boolean;
  error?: string;
  onAsignar: (gestorId: string) => void;
}) {
  // Un gestor inactivo que YA tiene este contrato sigue en la lista: si no, el desplegable
  // mostraría otro nombre y parecería que el contrato cambió de manos solo.
  const opciones = [
    { value: "", label: "Sin asignar" },
    ...gestores
      .filter((g) => g.activo || g.id === gestorId)
      .map((g) => ({ value: g.id, label: g.activo ? g.nombre : `${g.nombre} (inactivo)` })),
  ];

  return (
    <div className="flex flex-wrap items-end justify-between gap-3 rounded-xl border border-border bg-surface-raised px-4 py-3">
      <div className="text-sm">
        <span className="text-xs uppercase tracking-wide text-content-muted">Quién lo cobra</span>
        <div className="font-medium">
          {gestor || <span className="text-content-muted">Sin asignar</span>}
        </div>
        {/* El del archivo solo cuando no coincide: repetirlo sería ruido, y esconderlo taparía
            justo la diferencia que importa durante la corrida en paralelo. */}
        {gestorOrigen && gestorOrigen !== gestor && (
          <div className="text-xs text-content-muted">En el archivo del origen: {gestorOrigen}</div>
        )}
      </div>

      {puedeAsignar && (
        <div className="flex items-end gap-2">
          <Select
            label="Pasárselo a"
            value={gestorId}
            disabled={guardando}
            onChange={(e) => onAsignar(e.target.value)}
            options={opciones}
            className="min-w-56"
          />
          {guardando && <span className="pb-2 text-xs text-content-muted">Guardando…</span>}
          {!guardando && error && <span className="pb-2 text-xs text-negativo">{error}</span>}
        </div>
      )}
    </div>
  );
}
