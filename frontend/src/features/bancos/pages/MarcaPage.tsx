/**
 * Configuración › Marca: el color y el logotipo de la empresa (mig 0126).
 *
 * ── POR QUÉ NO ESTÁ EN BANCOS ────────────────────────────────────────────────────────────────
 *
 * Nació dentro de Bancos › Ajustes, que es donde viven los parámetros de CONCILIACIÓN —la
 * tolerancia de traslado y el cierre de período—. Pero la marca se ve en TODAS las pantallas del
 * sistema, no solo en Bancos, así que buscarla ahí no se le ocurre a nadie. El 18-nov-2026 el
 * usuario lo dijo: «todo lo estás metiendo en Bancos, cuando hay ajustes o partes que deben ir en
 * otro apartado».
 *
 * El panel es el mismo componente; lo único que cambió es dónde se monta y con qué permiso
 * (`admin.marca` en vez de `bancos.ajustes`).
 */
import { PageHeader } from "@/components/ui";
import { MarcaDeEmpresaPanel } from "@/features/bancos/components/MarcaDeEmpresaPanel";

export function MarcaPage() {
  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Marca"
        description="El color y el logotipo con que se ve el sistema para esta empresa."
      />
      <MarcaDeEmpresaPanel />
    </div>
  );
}
