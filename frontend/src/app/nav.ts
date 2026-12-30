/**
 * Registro de navegación del ERP — FUENTE ÚNICA de módulos y páginas.
 *
 * Arquitectura de información: Empresa (contexto) → Módulo → Página. El riel de
 * módulos y la sidebar contextual se generan desde aquí. Para agregar un módulo
 * nuevo, solo se añade una entrada (con `disponible: true` y sus páginas). Los
 * módulos futuros se listan con `disponible: false` para mostrar el mapa completo.
 */

import type { LucideIcon } from "lucide-react";
import {
  AlertTriangle,
  TableProperties,
  Copy as CopyIcon,
  Scale as ScaleIcon,
  Banknote,
  BarChart3,
  BellRing,
  BookOpen,
  Boxes,
  Building,
  Building2,
  Calculator,
  CalendarDays,
  ClipboardCheck,
  Coins,
  Download,
  FileSearch,
  Gauge,
  GitCompare,
  HandCoins,
  Handshake,
  Inbox,
  Landmark,
  LayoutDashboard,
  LineChart,
  Mail,
  Palette,
  PhoneCall,
  PiggyBank,
  Receipt,
  Send,
  Settings,
  ShieldCheck,
  SlidersHorizontal,
  ShoppingBag,
  ShoppingCart,
  Tags,
  CalendarRange,
  Timer,
  TrendingUp,
  CopyX,
  FileCheck,
  Upload,
  Users,
  Wallet,
  Waves,
  Mailbox,
  KeyRound,
  Paperclip,
  CalendarCheck,
  Award,
  Target,
  UserCheck,} from "lucide-react";

export interface NavPage {
  label: string;
  descripcion: string;
  to: string;
  icon: LucideIcon;
  /** Activo solo con coincidencia exacta (rutas índice como "/"). */
  end?: boolean;
  /** Si se define, la página solo se muestra a quien tenga este permiso (RBAC). */
  permiso?: string;
  /**
   * Pantalla de trabajo ancho: tablas de muchas columnas donde los 240 px de la sidebar estorban.
   * La primera vez que el usuario entra se le PROPONE colapsarla. Si él la abre, su decisión manda
   * de ahí en adelante y esta marca deja de tener efecto: propone un valor por defecto sensato,
   * no impone.
   */
  anchoCompleto?: boolean;
}

export interface NavModule {
  id: string;
  label: string;
  icon: LucideIcon;
  /** Página por defecto al entrar al módulo. */
  to: string;
  disponible: boolean;
  /** Permiso base de lectura del módulo; las páginas sin `permiso` propio lo heredan. */
  permiso?: string;
  pages: NavPage[];
}

export const MODULES: NavModule[] = [
  {
    id: "bancos",
    label: "Bancos",
    icon: Landmark,
    to: "/",
    disponible: true,
    // `bancos.ver` es la ENTRADA al módulo (los catálogos de referencia), no un pase a todo.
    // Cada página declara su propio permiso de lectura: así se le puede dar a la tesorera la
    // captura de saldos sin mostrarle el EBITDA, el presupuesto ni las proyecciones de la empresa,
    // que era imposible cuando «Ver Bancos» abría las diez pantallas de una vez.
    //
    // El riel muestra el módulo si el usuario puede ver AL MENOS UNA página, y `PermisoGate`
    // aterriza a cada uno en la primera que sí puede abrir.
    permiso: "bancos.ver",
    pages: [
      // Va PRIMERA a propósito: para los roles de consulta por segmento es la única página del
      // módulo, y `primeraRutaAccesible` recorre esta lista en orden para aterrizarlos. Si
      // estuviera al final, el equipo de Asociaciones entraría a «Sin acceso» y de ahí se iría.
      { label: "Mi partida", descripcion: "Lo que entró en su segmento", to: "/mi-segmento", icon: Landmark, permiso: "bancos.ver_mi_segmento" },
      { label: "Dashboard", descripcion: "KPIs del período", to: "/", end: true, icon: LayoutDashboard, permiso: "bancos.ver_dashboard" },
      { label: "Clasificar", descripcion: "Bandeja: motor, traslados y reglas", to: "/clasificar", icon: ClipboardCheck, permiso: "bancos.ver_clasificar", anchoCompleto: true },
      // El Importador no tiene nada que LEER: es el formulario de carga. Su permiso de lectura es
      // el mismo de la acción, porque verlo sin poder subir nada no sirve de nada.
      { label: "Importador", descripcion: "Subir estados de cuenta", to: "/importador", icon: Upload, permiso: "bancos.importar" },
      // Va pegado al Importador porque es la respuesta a «mi banco no se reconoce», que es
      // donde aparece el problema. Permiso propio: define CÓMO se leen las columnas de dinero.
      { label: "Formatos de banco", descripcion: "Agregar un banco que no se reconoce", to: "/formatos", icon: TableProperties, permiso: "bancos.formatos" },
      // Va PEGADO al importador y no en Conciliación: es una carga de archivo, el mismo gesto y el
      // mismo permiso. Quien sube estados de cuenta es quien tiene el reporte del sistema viejo.
      { label: "Pagos del sistema anterior", descripcion: "Qué salidas ya estaban aplicadas", to: "/pagos-externos", icon: FileCheck, permiso: "bancos.importar" },
      // Va con el permiso de LEER y no con el de excluir: plata fuera de los libros que solo puede
      // mirar quien la sacó no es auditable. El botón de sacar sí pide `bancos.excluir_movimiento`.
      { label: "Duplicados y exclusiones", descripcion: "Lo que el banco cargó dos veces", to: "/duplicados", icon: CopyX, permiso: "bancos.ver_clasificar" },
      // La PANTALLA de catálogo es de administración: crea, renombra, fusiona y elimina. Por eso
      // pide `bancos.catalogo` y no el permiso base. `bancos.ver` sigue dejando LEER conceptos y
      // clasificaciones —lo que necesitan los selectores de las otras pantallas—, pero no abre esta.
      //
      // La diferencia se vio probando: con solo `bancos.ver` + saldos, la tesorera aterrizaba bien
      // en Saldos diarios pero también le aparecía el Catálogo, que no es su trabajo.
      { label: "Exportar", descripcion: "Salidas y reportes", to: "/exportar", icon: Download, permiso: "bancos.exportar", anchoCompleto: true },
      { label: "Ajustes", descripcion: "Parámetros de la empresa", to: "/ajustes", icon: Settings, permiso: "bancos.ajustes" },
    ],
  },
  // ── TESORERÍA ────────────────────────────────────────────────────────────────────────────
  //
  // El trabajo del día del dinero: cuánto hay, que cuadre, y a qué tipo de cambio. Las tres
  // páginas vivían en Bancos, que había acumulado 22 y se había vuelto el cajón de todo.
  {
    id: "tesoreria",
    label: "Tesorería",
    icon: Banknote,
    to: "/saldos-diarios",
    disponible: true,
    pages: [
      { label: "Saldos diarios", descripcion: "Saldo del día y disponible", to: "/saldos-diarios", icon: Banknote, permiso: "bancos.ver_saldos", anchoCompleto: true },
      { label: "Actas de conciliación", descripcion: "Una por cuenta y mes", to: "/conciliacion", icon: GitCompare, permiso: "bancos.ver_conciliacion" },
    ],
  },
  // ── CATÁLOGOS ────────────────────────────────────────────────────────────────────────────
  //
  // Los datos maestros que usan VARIOS módulos. Antes cada uno vivía donde se usó primero, que
  // es la razón por la que había que entrar a CxP para arreglar un departamento del presupuesto.
  //
  // El criterio para que algo entre acá: lo referencian dos o más módulos. «Departamentos» lo
  // usan 9 tablas de Bancos, CxP, RRHH y Presupuestos. «Proveedores» NO entra, aunque sea un
  // maestro: solo lo usa CxP, y moverlo sería alejarlo de quien trabaja con él.
  {
    id: "catalogos",
    label: "Catálogos",
    icon: BookOpen,
    to: "/catalogo",
    disponible: true,
    pages: [
      { label: "Conceptos y partidas", descripcion: "El catálogo de clasificación", to: "/catalogo", icon: BookOpen, permiso: "bancos.catalogo" },
      // Lo usan CxP, nómina y contabilidad; quien lo CARGA es tesorería, pero el dato es de todos.
      { label: "Tipo de cambio", descripcion: "Cotizaciones", to: "/tipo-cambio", icon: Coins, permiso: "bancos.ver_tc" },
      // Vivía en CxP, donde se usó primero. Pero gobierna el presupuesto por área, la validación
      // de facturas, la jefatura de RRHH y la caja chica.
      { label: "Departamentos", descripcion: "Áreas / centros de costo", to: "/cxp/departamentos", icon: Building, permiso: "cxp.departamentos" },
    ],
  },
  // ── PRESUPUESTOS ─────────────────────────────────────────────────────────────────────────
  //
  // Lo que se planeó contra lo que pasó. «Mi presupuesto» y «Mi ingreso» van PRIMERO por la
  // misma razón que «Mi partida» en Bancos: para un jefe de área son la única página del módulo
  // y `primeraRutaAccesible` recorre esta lista en orden para aterrizarlo.
  {
    id: "presupuestos",
    label: "Presupuestos",
    icon: PiggyBank,
    to: "/mi-presupuesto",
    disponible: true,
    pages: [
      // El alcance acá es por USUARIO (`departamento_validador`), no por rol.
      { label: "Mi presupuesto", descripcion: "Ejecución del presupuesto de su área", to: "/mi-presupuesto", icon: Landmark, permiso: "bancos.ver_mi_presupuesto" },
      // Hermana de la de arriba, con PERMISO PROPIO: «en algunos casos aplica solo para gastos,
      // pero en otras ingresos también». Pantalla aparte porque el eje es la PARTIDA y no el
      // área: las partidas de ingreso son canales de cobro y ninguna tiene departamento.
      { label: "Mi ingreso", descripcion: "Ingreso por sus partidas, contra la meta", to: "/mi-ingreso", icon: Landmark, permiso: "bancos.ver_mi_ingreso" },
      {
        label: "Control y presupuesto",
        descripcion: "Gasto por departamento y sede",
        to: "/control",
        icon: PiggyBank,
        permiso: "bancos.ver_control",
      },
      // Pegada al control y con su mismo permiso: es la misma pregunta vista a doce meses en vez
      // de a un rango. «¿Cómo cerramos el año?» no cabe en una pantalla de rango mensual.
      {
        label: "Cómo cierra el año",
        descripcion: "Presupuesto, lo que va y el cierre proyectado",
        to: "/outlook",
        icon: CalendarRange,
        permiso: "bancos.ver_control",
      },
      // Última del grupo, y con el permiso de CARGAR y no el de ver (mig 0138).
      //
      // Iba con `bancos.ver_control` por herencia de cuando el formulario vivía al pie del
      // control, y eso le ofrecía la pantalla a todo el que pudiera LEER el presupuesto:
      // Supervisor, Auxiliar, Gerencia General y Auditor entraban a un formulario cuyo botón
      // de guardar el servidor les iba a rechazar. Una pantalla que existe para cargar no se
      // le ofrece a quien no puede cargar.
      {
        label: "Cargar presupuesto",
        descripcion: "Montos, gerencias y áreas",
        to: "/presupuesto/administrar",
        icon: PiggyBank,
        permiso: "bancos.cargar_presupuesto",
      },
      { label: "Proyecciones", descripcion: "Cierre de mes", to: "/proyecciones", icon: TrendingUp, permiso: "bancos.ver_proyecciones" },
    ],
  },
  // ── FLUJO DE CAJA ────────────────────────────────────────────────────────────────────────
  //
  // Hacia adelante: con cuánto se va a contar y cuánto tarda el dinero en volver.
  {
    id: "flujo",
    label: "Flujo de caja",
    icon: Waves,
    to: "/flujo-caja",
    disponible: true,
    pages: [
      {
        label: "Flujo de caja",
        descripcion: "Saldo del banco a 13 semanas",
        to: "/flujo-caja",
        icon: Wallet,
        permiso: "bancos.ver_proyecciones",
      },
      // Cruza CxC y CxP, y por eso tiene permiso PROPIO: quien ve el banco no necesariamente ve
      // la cartera.
      {
        label: "Ciclo de efectivo",
        descripcion: "DSO, DPO y cuánto financia usted",
        to: "/ratios",
        icon: Timer,
        permiso: "ratios.ver",
      },
    ],
  },
  // ── REPORTES ─────────────────────────────────────────────────────────────────────────────
  //
  // Mirar el negocio, no operarlo: agregados y tendencias, sin detalle de ningún contrato ni
  // factura.
  {
    id: "bi",
    label: "Reportes",
    icon: BarChart3,
    to: "/analisis",
    disponible: true,
    pages: [
      {
        label: "Análisis y tendencias",
        descripcion: "Cada partida contra su historia",
        to: "/analisis",
        icon: LineChart,
        permiso: "bancos.ver_analisis",
      },
      {
        label: "Drivers del negocio",
        descripcion: "Contratos, mix y ticket recurrente",
        to: "/drivers",
        icon: Users,
        permiso: "ratios.ver",
      },
    ],
  },
  {
    id: "cxp",
    label: "Cuentas por pagar",
    icon: Wallet,
    to: "/cxp/bandeja",
    disponible: true,
    permiso: "cxp.ver",
    pages: [
      { label: "Bandeja", descripcion: "El trabajo, por fases", to: "/cxp/bandeja", icon: Inbox, anchoCompleto: true },
      { label: "Dashboard", descripcion: "Cartera, vencimientos y cola", to: "/cxp/dashboard", icon: LayoutDashboard, permiso: "cxp.dashboard" },
      // El nombre ES parte de la función: «Arqueo» es la palabra que usa quien lo necesita, y la
      // descripción nombra la pregunta exacta —no «conciliación», que acá ya significa otra cosa
      // (el acta mensual de Bancos)—. Va con `cxp.ver` y no con un permiso de tesorería: es una
      // cifra de cuadre y tiene que alcanzarla quien audita, no solo quien paga.
      { label: "Arqueo de pagos", descripcion: "Lo que dice que se pagó y el banco no debitó", to: "/cxp/arqueo", icon: ScaleIcon },
      { label: "Facturas repetidas", descripcion: "Mismo proveedor, monto y día", to: "/cxp/repetidos", icon: CopyIcon },
      // Va PEGADO al Dashboard porque son las dos preguntas grandes y se confunden: el Dashboard
      // mira cómo va el PROCESO (qué debemos, qué vence, qué está trabado) y esto mira EN QUÉ SE
      // VA LA PLATA. El subtítulo nombra el ítem y el precio, que es lo que no está en ningún otro
      // lado del sistema: el resto de CxP trabaja con el total de la factura.
      { label: "Gasto por ítem", descripcion: "Qué compramos y a qué precio", to: "/cxp/gasto", icon: Tags, permiso: "cxp.gasto", anchoCompleto: true },
      { label: "Importar", descripcion: "Excel o XML de facturación", to: "/cxp/importar", icon: Upload, permiso: "cxp.importar" },
      // La recepción por correo va JUNTO a Importar: son las dos puertas de lo mismo —una a mano y
      // otra sola—, y ponerlas separadas haría que nadie encuentre la automática.
      { label: "Recepción", descripcion: "Lo que llega del correo", to: "/cxp/recepcion", icon: Mailbox, permiso: "cxp.recepcion" },
      { label: "Buzones", descripcion: "Correo y credencial por empresa", to: "/cxp/fuentes", icon: KeyRound, permiso: "cxp.fuentes" },
      // La OTRA punta del expediente: Importar y Recepción son lo que llega del proveedor;
      // Comprobantes es lo que vuelve del banco después de pagar. El subtítulo dice «por corrida»
      // porque ahí está la diferencia con adjuntar de a uno —que ya existía y nadie usaba—.
      { label: "Comprobantes", descripcion: "Los recibos del banco, por corrida", to: "/cxp/comprobantes", icon: Paperclip, permiso: "cxp.comprobante" },
      // El nombre ES parte de la función: ya nos costó una vez que horas extra y vacaciones
      // existieran y nadie las hallara porque el menú decía «Ausencias». «Compromisos» suena a
      // contabilidad y «Obligaciones» suena a legal; «Responsabilidades» es la palabra que usa la
      // gente, y el subtítulo dice exactamente qué hay adentro.
      { label: "Responsabilidades", descripcion: "Lo que se paga todos los meses", to: "/cxp/responsabilidades", icon: CalendarCheck, permiso: "cxp.responsabilidades.ver" },
      // Sin permiso a propósito: lo que te asignaron, lo ves. Es la puerta de quien NO vive en
      // CxP, y negarle a alguien la lista de lo que él mismo tiene que cumplir no protege nada.
      // Quien además tenga «ver solo las mías» llega a la pantalla completa desde un enlace ahí
      // adentro: el menú admite un permiso por página, no una lista.
      { label: "Lo mío del mes", descripcion: "Solo mis responsabilidades", to: "/cxp/mis-responsabilidades", icon: UserCheck },
      { label: "Proveedores", descripcion: "Maestro", to: "/cxp/proveedores", icon: Building2, permiso: "cxp.ver_todo" },
      { label: "Anticipos", descripcion: "Saldos a favor del proveedor", to: "/cxp/anticipos", icon: Coins, permiso: "cxp.anticipos" },
      { label: "Caja chica", descripcion: "Fondos fijos y vales", to: "/cxp/cajas", icon: PiggyBank, permiso: "cxp.caja_ver" },
      // «Departamentos» se fue a Catálogos el 18-nov-2026: lo referencian 9 tablas de cuatro
      // módulos, y tenerlo acá obligaba a entrar a CxP para arreglar un área del presupuesto.
      // La SEGUNDA PUERTA del catálogo de gasto (el mismo de Bancos, con alcance recortado): sin
      // esto, una factura de un gasto que nadie abrió todavía no se puede clasificar y queda
      // trancada esperando a alguien con `bancos.catalogo`.
      { label: "Catálogo de gasto", descripcion: "Abrir rubros para clasificar", to: "/cxp/catalogo", icon: BookOpen, permiso: "cxp.catalogo" },
      // Las excepciones de validación de área tienen que estar a la vista en una pantalla: si solo
      // se pueden consultar abriendo proveedor por proveedor, nadie las audita.
      { label: "De Contabilidad", descripcion: "Gasto sin validación de área", to: "/cxp/contabilidad", icon: Receipt, permiso: "cxp.marcar_contabilidad" },
      // Los umbrales deciden cuánto gasto se paga sin revisión humana: permiso propio y a la vista.
      { label: "Validación por riesgo", descripcion: "Desde qué monto valida el área", to: "/cxp/validacion", icon: ShieldCheck, permiso: "cxp.parametros" },
    ],
  },
  {
    // Cuentas por cobrar. Va junto a Cuentas por pagar y no al final: el riel sigue el flujo
    // del dinero (el banco, lo que se paga, lo que se cobra, la planilla) y agrupa TODO lo
    // disponible antes del roadmap.
    //
    // El alcance de datos del operador es su SEDE: sin cxc.ver_todas_sedes solo ve la cartera
    // que le asignaron, y eso lo verifica el servidor, no esta pantalla.
    id: "cxc",
    label: "Cuentas por cobrar",
    icon: HandCoins,
    to: "/cxc/cola",
    disponible: true,
    permiso: "cxc.ver",
    pages: [
      // La cola va PRIMERA: es donde se trabaja todos los días. La cartera es la consulta.
      { label: "Cola de cobro", descripcion: "A quién llamar hoy, por valor esperado", to: "/cxc/cola", icon: PhoneCall },
      // Lista aparte y con permiso propio: llamar a quien todavía no debe nada es otra
      // actividad que cobrar, y el negocio lo pidió separado.
      {
        label: "Contacto preventivo",
        descripcion: "Avisar antes de que la cuota se venza",
        to: "/cxc/preventivo",
        icon: BellRing,
        permiso: "cxc.preventivo",
      },
      { label: "Mi cartera", descripcion: "Los contratos que me toca cobrar", to: "/cxc/cartera?mio=1", icon: UserCheck },
      { label: "Cartera", descripcion: "Contratos, cargos y saldo", to: "/cxc/cartera", icon: HandCoins, anchoCompleto: true },
      { label: "Gestores", descripcion: "Quién cobra qué, y quién no tiene dueño", to: "/cxc/gestores", icon: UserCheck },
      { label: "Efectividad", descripcion: "Cuánto cobró cada gestor en el mes", to: "/cxc/efectividad", icon: Target },
      { label: "Vendedores", descripcion: "Qué colocó cada quien y si eso arrancó a pagar", to: "/cxc/vendedores", icon: TrendingUp },
      { label: "Metas del vendedor", descripcion: "Qué se le exige a cada equipo", to: "/cxc/metas-vendedor", icon: Award, permiso: "cxc.parametros" },
      { label: "Comisiones", descripcion: "Cuánto pagarle a cada vendedor y gestor", to: "/cxc/comisiones", icon: Award, permiso: "cxc.ver" },
      { label: "Cobros", descripcion: "Lo que entró y a qué se aplicó", to: "/cxc/cobros", icon: Coins },
      { label: "Arreglos de pago", descripcion: "Planes pactados y cartera morosa", to: "/cxc/arreglos", icon: Handshake, permiso: "cxc.arreglos" },
      { label: "Asociaciones", descripcion: "Planillas solidaristas: esperado vs cobrado", to: "/cxc/asociaciones", icon: Building2 },
      { label: "Importar", descripcion: "Cartera y pagos del origen", to: "/cxc/importar", icon: Upload, permiso: "cxc.importar" },
      { label: "Parámetros", descripcion: "Tramos, factores, sedes y accesos", to: "/cxc/parametros", icon: SlidersHorizontal },
    ],
  },
  {
    // Calculadora de precios: el costeo primero porque es lo que se consulta a diario; el
    // catálogo después porque se alimenta una vez y se corrige de a poco.
    id: "precios",
    label: "Calculadora de precios",
    icon: Calculator,
    to: "/precios",
    disponible: true,
    permiso: "precios.ver",
    pages: [
      { label: "Costeo del plan", descripcion: "Qué lleva, cuánto cuesta y el piso de precio", to: "/precios", icon: Calculator, end: true, anchoCompleto: true },
      { label: "Catálogo de insumos", descripcion: "El costo de cada cosa, contra lo que se pagó", to: "/precios/insumos", icon: BookOpen },
      { label: "Reparto de indirectos", descripcion: "Cada gasto por lo que lo causa", to: "/precios/reparto", icon: GitCompare },
      { label: "Comisiones", descripcion: "Por plan y vendedor, con su carga social", to: "/precios/comisiones", icon: Coins },
      { label: "Importar", descripcion: "Cargar el catálogo desde el archivo de costeo", to: "/precios/importar", icon: Upload, permiso: "precios.editar" },
    ],
  },
  {
    // Inventario (Fase 1): el orden de las páginas es el del trabajo diario, no el del modelo de
    // datos. Existencias primero porque es la consulta; el catálogo último porque se toca una vez.
    id: "inventario",
    label: "Inventario",
    icon: Boxes,
    to: "/inventario",
    disponible: true,
    permiso: "inventario.ver",
    pages: [
      { label: "Existencias", descripcion: "Qué hay y en qué sede", to: "/inventario", icon: Boxes, end: true, anchoCompleto: true },
      { label: "Entradas", descripcion: "Lo que llegó del proveedor", to: "/inventario/entradas", icon: Upload, permiso: "inventario.entrada" },
      // El servicio prestado es lo que descarga el stock: sin esta pantalla el módulo no se sostiene.
      { label: "Servicios prestados", descripcion: "El funeral y qué consumió", to: "/inventario/servicios", icon: ClipboardCheck, permiso: "inventario.servicio" },
      { label: "Traslados", descripcion: "Entre sedes, con lo que va en camino", to: "/inventario/traslados", icon: GitCompare, permiso: "inventario.traslado" },
      // El conteo va antes de la reposición: primero se sabe qué hay de verdad, después qué pedir.
      { label: "Conteo", descripcion: "Contar por partes y explicar las diferencias", to: "/inventario/conteo", icon: ClipboardCheck, permiso: "inventario.conteo" },
      // Consignación con permiso de VER y no el de facturar: saber qué se le debe al proveedor es
      // lectura, y esconder la pantalla a quien no puede facturar dejaría el número invisible.
      { label: "Consignación", descripcion: "Lo del proveedor que salió y hay que pagarle", to: "/inventario/consignacion", icon: Handshake, permiso: "inventario.ver" },
      { label: "Reposición", descripcion: "Qué pedir esta semana", to: "/inventario/reposicion", icon: ShoppingCart },
      { label: "Rotación", descripcion: "Qué se mueve y qué está parado", to: "/inventario/rotacion", icon: TrendingUp },
      { label: "Catálogo", descripcion: "Artículos, categorías y mínimos", to: "/inventario/catalogo", icon: BookOpen, permiso: "inventario.catalogo" },
    ],
  },
  {
    // RRHH / Nómina (Fase 3 — Etapa 1). Dato sensible (salarios): gate rrhh.ver.
    id: "rrhh",
    label: "Recursos Humanos",
    icon: Users,
    to: "/rrhh",
    disponible: true,
    permiso: "rrhh.ver",
    pages: [
      { label: "Dashboard", descripcion: "Costo real del mes y ciclo", to: "/rrhh", icon: LayoutDashboard, end: true },
      { label: "Costo de planilla", descripcion: "Por persona y departamento, y los derechos que acumula", to: "/rrhh/costo-planilla", icon: Calculator },
      { label: "Empleados", descripcion: "Fichas, salarios y deducciones", to: "/rrhh/empleados", icon: Users },
      { label: "Corridas", descripcion: "Pago del período + horas extra y bonos", to: "/rrhh/corridas", icon: Calculator },
      { label: "Vacaciones e incapacidades", descripcion: "Registrar días disfrutados y boletas de la CCSS", to: "/rrhh/ausencias", icon: CalendarDays },
      // Las dos puertas del autoservicio (mig 0092). Llevan SU PROPIO permiso, no `rrhh.ver`: esa
      // es toda la función. Y el nombre es parte de ella —ya nos costó una vez que horas extra y
      // vacaciones existieran y nadie las hallara porque el menú decía «Ausencias»—, así que acá
      // dice textualmente lo que la persona viene a hacer.
      { label: "Pedir mis vacaciones", descripcion: "Su saldo y sus solicitudes", to: "/rrhh/mis-vacaciones", icon: CalendarDays, permiso: "rrhh.vacaciones.mias" },
      { label: "Vacaciones del equipo", descripcion: "Aprobar los días de su gente", to: "/rrhh/vacaciones-equipo", icon: UserCheck, permiso: "rrhh.vacaciones.equipo" },
      { label: "Finiquitos", descripcion: "Cese conforme al CT + provisiones", to: "/rrhh/finiquitos", icon: HandCoins },
      { label: "Parámetros", descripcion: "Cargas, renta y conceptos", to: "/rrhh/parametros", icon: SlidersHorizontal },
    ],
  },
  {
    // Grupo: la ÚNICA superficie que cruza empresas, y solo lee.
    //
    // Va después de los módulos operativos y antes de Configuración porque no es donde se trabaja:
    // se entra a mirar el número del grupo, no a registrar nada. El permiso `grupo.ver` se concede
    // por empresa, así que quien no lo tenga no ve ni el módulo en el riel.
    id: "grupo",
    label: "Grupo",
    icon: Building2,
    to: "/grupo",
    disponible: true,
    permiso: "grupo.ver",
    pages: [
      {
        label: "Consolidado",
        descripcion: "Las empresas que puede ver, sumadas",
        to: "/grupo",
        icon: Building2,
        end: true,
      },
    ],
  },
  {
    // Contabilidad · Fase 1 (mig 0109). Sale de la lista de módulos futuros y pasa a disponible
    // con UNA sola página: el plan de cuentas. Todavía no se contabiliza nada, y la pantalla lo
    // dice al entrar — dejarlo en gris sería mentir en el otro sentido, porque ya se puede usar.
    id: "contabilidad",
    label: "Contabilidad",
    icon: Calculator,
    to: "/conta/plan",
    disponible: true,
    permiso: "conta.plan_cuentas",
    pages: [
      {
        label: "Plan de cuentas",
        descripcion: "El catálogo contable del grupo",
        to: "/conta/plan",
        icon: Calculator,
        permiso: "conta.plan_cuentas",
      },
      {
        // Fase 2 (mig 0110). Permiso propio: armar el plan lo hace el contador una vez, y mapear
        // las 332 partidas con movimiento lo hace quien conoce la operación.
        label: "Mapeo contable",
        descripcion: "A qué cuenta va cada partida del sistema",
        to: "/conta/mapeo",
        icon: Calculator,
        permiso: "conta.mapeo",
      },
      {
        // Fase 3A (mig 0111). Es la otra mitad del asiento: el mapeo dice a qué cuenta va la
        // partida y esto dice cuál es la cuenta del banco.
        label: "Cuentas bancarias",
        descripcion: "Qué cuenta contable es cada cuenta del banco",
        to: "/conta/bancos",
        icon: Calculator,
        permiso: "conta.bancos",
      },
      {
        // Fase 3B (mig 0112). Va ANTES de Libros porque es lo que los llena: entrar a un diario
        // vacío sin saber que hay que generarlo es el camino a creer que el módulo no sirve.
        label: "Generar asientos",
        descripcion: "Convertir los movimientos del banco en asientos",
        to: "/conta/generar",
        icon: Calculator,
        permiso: "conta.generar",
      },
      {
        // `conta.libros` es el único permiso NO crítico del módulo: un auditor interno necesita
        // leer el diario y no debe poder escribir nada.
        // Fase 4 (mig 0113). Va DESPUÉS de Libros: primero se mira lo que hay, después se
        // comprueba que cuadre y se cierra.
        label: "Balance y cierre",
        descripcion: "La prueba de que el libro cuadra, y el candado del mes",
        to: "/conta/cierre",
        icon: Calculator,
        permiso: "conta.libros",
      },
      {
        label: "Libros",
        descripcion: "El diario y el mayor por cuenta",
        to: "/conta/libros",
        icon: Calculator,
        permiso: "conta.libros",
      },
    ],
  },
  {
    // Administración: usuarios y roles. Solo para quien administra (admin.roles).
    id: "config",
    label: "Configuración",
    icon: Settings,
    to: "/usuarios",
    disponible: true,
    permiso: "admin.roles",
    pages: [
      { label: "Usuarios", descripcion: "Personas y accesos", to: "/usuarios", icon: Users },
      { label: "Seguridad", descripcion: "Roles y permisos", to: "/seguridad", icon: ShieldCheck },
      // La identidad de la empresa: su color y su logotipo. Vivía dentro de Bancos › Ajustes, que
      // es donde están los parámetros de CONCILIACIÓN (tolerancia de traslado, cierre de
      // período). Pero la marca se ve en TODAS las pantallas, no solo en Bancos, así que buscarla
      // ahí no se le ocurre a nadie.
      {
        label: "Marca",
        descripcion: "Color y logotipo de la empresa",
        to: "/marca",
        icon: Palette,
        permiso: "admin.marca",
      },
      {
        label: "Notificaciones",
        descripcion: "Texto de los correos que envía el sistema",
        to: "/notificaciones",
        icon: Mail,
        permiso: "admin.plantillas",
      },
      // El SOBRE, no la carta: desde qué buzón sale el correo de esta empresa. Va pegado a
      // Notificaciones porque es la otra mitad de lo mismo, pero con permiso propio y mucho más
      // angosto (`admin.correo`, hoy solo Dirección Financiera): acá se guarda una CREDENCIAL del
      // correo corporativo, mientras que en Notificaciones se edita texto.
      {
        label: "Correo saliente",
        descripcion: "Desde qué buzón manda esta empresa",
        to: "/correo-saliente",
        icon: Send,
        permiso: "admin.correo",
      },
      // Donde se canjea la referencia que el usuario vio en el mensaje de error por la causa
      // exacta (mig 0107). Permiso propio y crítico: muestra rutas internas, nombres de tablas y
      // fragmentos de SQL, que es justo lo que el mensaje de error le oculta al usuario.
      {
        label: "Errores del sistema",
        descripcion: "Canjear la referencia de un error por su causa",
        to: "/incidentes",
        icon: AlertTriangle,
        permiso: "admin.incidentes",
      },
      // La otra mitad de «el sistema anda mal»: no un error, sino lentitud (mig 0120). Va al lado
      // de los errores porque se abren por el mismo motivo —alguien reporta que algo no va— y
      // lleva su propio permiso crítico por lo mismo: muestra el SQL del sistema por dentro.
      {
        label: "Consultas lentas",
        descripcion: "Ver qué se lleva el tiempo del servidor",
        to: "/consultas-lentas",
        icon: Gauge,
        permiso: "admin.rendimiento",
      },
    ],
  },
  // ── Roadmap: módulos aún sin construir. Se muestran atenuados y DESPUÉS de todo lo
  //    disponible, nunca intercalados. Un módulo terminado en medio de los grises se lee
  //    como si tampoco funcionara (le pasó a Cuentas por cobrar).
  // Tesorería, Presupuestos, Flujo de caja y Reportes SALIERON de esta lista el 18-nov-2026: ya
  // tienen páginas y están arriba, disponibles. Estaban declarados acá mientras sus pantallas
  // vivían dentro de Bancos, que había juntado 22.
  //
  // «Conciliación bancaria» se queda gris a propósito: su única pantalla de hoy —las actas— se
  // fue a Tesorería, que es donde se trabaja el cuadre del mes. Este módulo es para la
  // conciliación contra el libro contable, que todavía no existe.
  { id: "conciliacion", label: "Conciliación bancaria", icon: GitCompare, to: "#", disponible: false, pages: [] },
  { id: "compras", label: "Compras", icon: ShoppingCart, to: "#", disponible: false, pages: [] },
  { id: "ventas", label: "Ventas", icon: ShoppingBag, to: "#", disponible: false, pages: [] },
  { id: "facturacion", label: "Facturación", icon: Receipt, to: "#", disponible: false, pages: [] },
  { id: "activos", label: "Activos", icon: Building, to: "#", disponible: false, pages: [] },
  { id: "ejecutivo", label: "Dashboard Ejecutivo", icon: Gauge, to: "#", disponible: false, pages: [] },
  { id: "auditoria", label: "Auditoría", icon: FileSearch, to: "#", disponible: false, pages: [] },
];

/** Permiso efectivo de una página: el propio, o el del módulo si no tiene uno más específico. */
export function permisoDePagina(m: NavModule, p: NavPage): string | undefined {
  return p.permiso ?? m.permiso;
}

/** Módulo dueño de una ruta (para resaltar el riel y poblar la sidebar contextual). */
export function moduloActivo(pathname: string): NavModule {
  const byId = (id: string) => MODULES.find((m) => m.id === id)!;

  // EL REGISTRO MANDA, y va PRIMERO que los prefijos. Así una página puede vivir en un módulo
  // aunque su ruta tenga el prefijo de otro: `/cxp/departamentos` se administra en Catálogos
  // —lo referencian 9 tablas de cuatro módulos— pero conserva su ruta para no romper enlaces
  // guardados. Con los prefijos primero, esa página abría la sidebar de CxP.
  //
  // Y por eso mismo no hace falta tocar esta función al agregar una página: basta declararla.
  // (Así se rompió /notificaciones, que abría la sidebar de Bancos porque nadie la agregó acá.)
  const dueño = MODULES.find(
    (m) =>
      m.disponible &&
      m.id !== "bancos" &&
      m.pages.some((p) => p.to !== "/" && (pathname === p.to || pathname.startsWith(p.to + "/"))),
  );
  if (dueño) return dueño;

  // Los prefijos son el RESPALDO: cubren las rutas de detalle que no están en el registro
  // (`/cxp/documentos/:id`, `/rrhh/empleados/:id`), que si no caerían en Bancos.
  if (pathname.startsWith("/cxp")) return byId("cxp");
  if (pathname.startsWith("/cxc")) return byId("cxc");
  if (pathname.startsWith("/rrhh")) return byId("rrhh");

  // Bancos es el módulo raíz: se queda con "/" y con lo que no reclame nadie.
  return byId("bancos");
}

/**
 * Permiso requerido para ver una ruta (según su módulo/página). undefined = sin gate.
 *
 * Gana la coincidencia MÁS LARGA, no la primera del registro. Con la primera, una página cuya ruta
 * es prefijo de otra le prestaba su permiso a la más específica: `/inventario/entradas` se gateaba
 * con el `inventario.ver` de `/inventario`, así que cualquiera que pudiera ver existencias abría
 * también la pantalla de entradas —y ahí se topaba con los 403 del servidor, que es donde el
 * problema aparecía sin que nadie lo relacionara con el orden de una lista—.
 */
export function permisoDeRuta(pathname: string): string | undefined {
  const { modulo, page } = paginaActiva(pathname);
  return page ? permisoDePagina(modulo, page) : modulo.permiso;
}

/**
 * Módulo y página a los que pertenece una ruta.
 *
 * Gana la coincidencia MÁS LARGA, por la misma razón que en `permisoDeRuta`: con la primera del
 * registro, una ruta que es prefijo de otra se queda con la página equivocada.
 *
 * Es la fuente de las migas de pan y del auto-colapso, para que ninguna de las dos necesite una
 * lista a mano que haya que recordar actualizar al agregar una pantalla.
 */
export function paginaActiva(pathname: string): { modulo: NavModule; page?: NavPage } {
  const modulo = moduloActivo(pathname);
  let page: NavPage | undefined;
  for (const p of modulo.pages) {
    if (p.end ? pathname !== p.to : !pathname.startsWith(p.to)) continue;
    if (!page || p.to.length > page.to.length) page = p;
  }
  return { modulo, page };
}

/**
 * Migas de pan de una ruta: «Módulo › Pantalla».
 *
 * Derivadas del registro y no de una lista a mano. La versión anterior enumeraba 14 rutas y solo
 * cubría Bancos y parte de CxP: en Inventario, RRHH, CxC, Grupo y Configuración las migas salían
 * VACÍAS. Con la sidebar colapsable eso importa más, porque pasan a ser la única orientación.
 */
export function migasDeRuta(pathname: string): { modulo: string; pagina: string } {
  const { modulo, page } = paginaActiva(pathname);
  return { modulo: modulo.label, pagina: page?.label ?? "" };
}

/** Primera ruta que el usuario SÍ puede ver (para aterrizar a quien no tiene acceso al índice). */
export function primeraRutaAccesible(tienePermiso: (permiso: string) => boolean): string {
  for (const m of MODULES.filter((x) => x.disponible)) {
    for (const p of m.pages) {
      const perm = permisoDePagina(m, p);
      if (!perm || tienePermiso(perm)) return p.to;
    }
  }
  return "/";
}

/** Todas las páginas de módulos disponibles (para el command palette). */
export function todasLasPaginas(): Array<NavPage & { modulo: string; permisoEfectivo?: string }> {
  return MODULES.filter((m) => m.disponible).flatMap((m) =>
    m.pages.map((p) => ({ ...p, modulo: m.label, permisoEfectivo: permisoDePagina(m, p) })),
  );
}
