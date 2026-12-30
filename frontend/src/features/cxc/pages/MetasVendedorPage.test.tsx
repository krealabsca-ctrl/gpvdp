import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";

import type { CategoriaVendedor } from "@/api/cxc";

import { useComisionesAsociaciones } from "@/features/cxc/hooks";
import { MetasVendedorPage } from "./MetasVendedorPage";

const guardar = vi.fn();
const enLote = vi.fn();
const crear = vi.fn();
const regla = vi.fn();

vi.mock("@/features/cxc/hooks", () => ({
  useCategoriasVendedor: vi.fn(() => mockCategorias()),
  useIndicadoresVendedor: vi.fn(() => ({
    data: { items: indicadores, magnitudes: MAGNITUDES, metas },
    isPending: false, isError: false, error: null,
  })),
  useGuardarMetaVendedor: vi.fn(() => ({
    mutate: guardar, isPending: false, isError: false, error: null,
  })),
  useCrearIndicador: vi.fn(() => ({
    mutate: crearInd, isPending: false, isError: false, error: null,
  })),
  useActualizarIndicador: vi.fn(() => ({
    mutate: actualizarInd, isPending: false, isError: false, error: null,
  })),
  useBorrarIndicador: vi.fn(() => ({
    mutate: borrarInd, isPending: false, isError: false, error: null,
  })),
  useMarcarSalidaVendedor: vi.fn(() => ({
    mutate: marcarSalida, isPending: false, isError: false, error: null,
  })),
  useReactivarVendedor: vi.fn(() => ({
    mutate: reactivar, isPending: false, isError: false, error: null,
  })),
  useCrearCategoriaVendedor: vi.fn(() => ({
    mutate: crear, isPending: false, isError: false, error: null,
  })),
  useGuardarReglaCategoria: vi.fn(() => ({
    mutate: regla, isPending: false, isError: false, error: null,
  })),
  useCatalogoVendedores: vi.fn(() => ({
    data: { items: CATALOGO }, isPending: false, isError: false, error: null,
  })),
  useAsignarCategoriaEnLote: vi.fn(() => ({
    mutate: enLote, isPending: false, isError: false, isSuccess: false, error: null, data: null,
  })),
  useConfigCxc: vi.fn(() => ({
    data: { formas_pago: FORMAS }, isPending: false, isError: false, error: null,
  })),
  useActualizarFormaPago: vi.fn(() => ({
    mutate: cambiarCanal, isPending: false, isError: false, error: null,
  })),
  useComisionesAsociaciones: vi.fn(() => ({
    data: { items: ASOCIACIONES }, isPending: false, isError: false, error: null,
  })),
  useGuardarComisionAsociacion: vi.fn(() => ({
    mutate: guardarAso, isPending: false, isError: false, error: null,
  })),
}));

const guardarAso = vi.fn();
const crearInd = vi.fn();
const actualizarInd = vi.fn();
const borrarInd = vi.fn();
const marcarSalida = vi.fn();
const reactivar = vi.fn();

// LAS MAGNITUDES en pequeño: una que acumula, una que no, y una de días donde menos es mejor.
const MAGNITUDES = [
  { clave: "colocados", nombre: "Contratos colocados", que: "Cuántas ventas cerró.",
    unidad: "NUMERO" as const, acumula: true, direccion: "MAS_ES_MEJOR" as const, tope: 0 },
  { clave: "arrancaron", nombre: "Ventas que arrancaron", que: "Cuántas pagaron su primera cuota.",
    unidad: "NUMERO" as const, acumula: true, direccion: "MAS_ES_MEJOR" as const, tope: 0 },
  { clave: "recaudado", nombre: "Recaudado del período", que: "Lo que entró en el período.",
    unidad: "DINERO" as const, acumula: true, direccion: "MAS_ES_MEJOR" as const, tope: 0 },
  { clave: "pct_arranque", nombre: "Efectividad de arranque", que: "Qué parte arrancó a pagar.",
    unidad: "PORCENTAJE" as const, acumula: false, direccion: "MAS_ES_MEJOR" as const, tope: 100 },
  { clave: "pmc_dias", nombre: "Días en arrancar (PMC)", que: "Días hasta la primera cuota.",
    unidad: "DIAS" as const, acumula: false, direccion: "MENOS_ES_MEJOR" as const, tope: 0 },
];

const IND_VENTAS = {
  id: "i1", clave: "ventas_mes", nombre: "Ventas / mes", descripcion: "",
  magnitud: "colocados", entre: "", direccion: "MAS_ES_MEJOR" as const,
  orden: 1, activo: true, de_fabrica: true,
};
const IND_PROPIO = {
  id: "i2", clave: "recaudo", nombre: "Recaudo del mes", descripcion: "Lo que entró.",
  magnitud: "recaudado", entre: "", direccion: "MAS_ES_MEJOR" as const,
  orden: 2, activo: true, de_fabrica: false,
};

let indicadores: typeof IND_VENTAS[] = [];
let metas: { indicador_id: string; categoria_id: string; vendedor_id: string; valor: string }[] = [];

// LAS ASOCIACIONES como vienen de Coopeprofa: la grande con comisión propia, una que hereda la
// de su canal, y una declarada en CERO —que no es lo mismo que sin declarar—.
const ASOCIACIONES = [
  { id: "a1", nombre: "COOPELESCA", comision_pct: "5.00", contratos: 1005, hereda_de: "0.00", activa: true },
  { id: "a2", nombre: "CCSS", comision_pct: "", contratos: 610, hereda_de: "2.00", activa: true },
  { id: "a3", nombre: "ASOIREX", comision_pct: "0.00", contratos: 67, hereda_de: "2.00", activa: true },
];

const cambiarCanal = vi.fn();

// LAS FORMAS DE PAGO como están en Coopeprofa: una que no descuenta nada y una asociación que
// sí. Las cinco reales estaban en 0,00 porque no había cómo cambiarlas.
const FORMAS = [
  {
    id: "f1", nombre: "Pago en Oficina", factor_recuperacion: "1.00", descuento_pct: "0.00",
    dias_arranque_esperado: 1, es_asociacion: false, es_domiciliado: false, activa: true,
    contratos: 120,
  },
  {
    id: "f2", nombre: "Descuento por Asociación Solidarista", factor_recuperacion: "1.00",
    descuento_pct: "3.00", dias_arranque_esperado: 90, es_asociacion: true,
    es_domiciliado: false, activa: true, contratos: 4748,
  },
];

// EL CATÁLOGO REAL EN PEQUEÑO: alguien que vende hoy, alguien que dejó de vender en 2017 y
// alguien que nunca colocó. Los tres tienen que poder recibir equipo.
const CATALOGO = [
  {
    id: "v1", nombre: "DANOL GERMAN MUÑOZ", categoria_id: "c1", categoria_nombre: "Premium",
    contratos: 112, ultima_venta: "2026-11-28", activo: true, fecha_salida: "",
  },
  {
    id: "v2", nombre: "BERTA LA DE ANTES", categoria_id: "", categoria_nombre: "",
    contratos: 3, ultima_venta: "2017-04-07", activo: true, fecha_salida: "",
  },
  {
    id: "v3", nombre: "CARLOS SIN VENTAS", categoria_id: "", categoria_nombre: "",
    contratos: 0, ultima_venta: "", activo: true, fecha_salida: "",
  },
  // El que ya no está. Sigue en el catálogo porque sus ventas y su comisión hasta la fecha de
  // salida son suyas: borrarlo se llevaría por delante la historia de 40 contratos.
  {
    id: "v4", nombre: "ESTEBAN EL QUE SE FUE", categoria_id: "", categoria_nombre: "",
    contratos: 40, ultima_venta: "2017-12-20", activo: false, fecha_salida: "2018-01-31",
  },
];

let categorias: CategoriaVendedor[] = [];
function mockCategorias() {
  return { data: { items: categorias }, isPending: false, isError: false, error: null };
}

const VACIA: CategoriaVendedor = {
  id: "c1", nombre: "Premium", orden: 1, metas: 0,
  participacion_pct: null, cuotas_reconocidas: null,
  activa: true, vendedores: 4,
};

function montar(
  items: CategoriaVendedor[],
  inds: typeof IND_VENTAS[] = [IND_VENTAS],
  declaradas: typeof metas = [],
) {
  categorias = items;
  indicadores = inds;
  metas = declaradas;
  guardar.mockClear();
  crear.mockClear();
  regla.mockClear();
  crearInd.mockClear();
  actualizarInd.mockClear();
  borrarInd.mockClear();
  marcarSalida.mockClear();
  reactivar.mockClear();
  return render(
    <MemoryRouter>
      <MetasVendedorPage />
    </MemoryRouter>,
  );
}

/**
 * El panel que lleva ese título, acotado a su propia tabla.
 *
 * Hace falta porque los mismos nombres salen en dos sitios —la matriz de metas y el catálogo
 * de mediciones; la tabla de reparto y el desplegable de excepciones— y eso no es un defecto:
 * son dos lugares que hablan de lo mismo. Una búsqueda suelta encuentra los dos.
 */
function panelDe(titulo: string): HTMLElement {
  let el: HTMLElement | null = screen.getByText(titulo);
  while (el && !el.querySelector("table")) el = el.parentElement;
  if (!el) throw new Error(`el panel «${titulo}» no tiene tabla`);
  return el;
}

function tablaDelReparto(): HTMLElement {
  return panelDe("Repartir vendedores en equipos");
}

function filaDelReparto(nombre: string): HTMLElement {
  return within(tablaDelReparto()).getByText(nombre).closest("tr")!;
}

function catalogoDeMediciones(): HTMLElement {
  return panelDe("Qué se puede medir");
}

describe("Las metas del vendedor", () => {
  it("dice con todas las letras que nadie se está midiendo todavía", () => {
    // Sin esta línea, una matriz de casillas vacías parece una pantalla rota en vez de lo que
    // es: la Jefatura eligió «ver primero, medir después» y nadie ha decidido qué exigir.
    montar([VACIA]);
    expect(screen.getByText(/Nadie tiene metas todavía/)).toBeInTheDocument();
  });

  it("cuenta cuántas mediciones tienen meta cuando ya hay alguna", () => {
    montar([VACIA], [IND_VENTAS, IND_PROPIO], [
      { indicador_id: "i1", categoria_id: "c1", vendedor_id: "", valor: "40" },
    ]);
    expect(screen.getByText(/1 de 2 mediciones tienen una meta puesta/)).toBeInTheDocument();
  });

  it("pone las mediciones en FILAS y los equipos en columnas", () => {
    // ESTE ES EL DISEÑO QUE HACE QUE LA PANTALLA DURE. Al revés —un equipo por fila y una
    // medición por columna— declarar la cuarta medición agrega una columna, y con media
    // docena la tabla se pasa del ancho útil y se esconde tras la barra de arrastre sin que
    // nadie avise. Girada, una medición nueva agrega una fila, que es gratis.
    montar([VACIA, { ...VACIA, id: "c2", nombre: "Junior" }], [IND_VENTAS, IND_PROPIO]);
    const encabezados = screen.getAllByRole("columnheader").map((h) => h.textContent);
    expect(encabezados).toContain("Premium");
    expect(encabezados).toContain("Junior");
    expect(encabezados).not.toContain("Ventas / mes");
    // Y las mediciones están, pero como filas.
    expect(screen.getByLabelText("Ventas / mes de Premium")).toBeInTheDocument();
    expect(screen.getByLabelText("Recaudo del mes de Junior")).toBeInTheDocument();
  });

  it("una casilla vacía no finge un cero", () => {
    // Un cero sería una meta legítima («a los brokers no les exijo colocación») y confundirlo
    // con «sin definir» haría que todo el mundo apareciera cumpliendo el 100 % de nada.
    montar([VACIA]);
    const casilla = screen.getByLabelText("Ventas / mes de Premium") as HTMLInputElement;
    expect(casilla.value).toBe("");
  });

  it("el botón de guardar sale solo cuando algo cambió", () => {
    montar([VACIA]);
    expect(screen.queryByText("Guardar")).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Ventas / mes de Premium"), {
      target: { value: "40" },
    });
    expect(screen.getByText("Guardar")).toBeInTheDocument();
  });

  it("guarda SOLO la celda que cambió, no la fila entera", () => {
    // Mandar la fila completa reescribiría metas que nadie tocó y pondría una fecha de cambio
    // nueva en la auditoría de todas: quien lea después no sabría cuál se decidió hoy.
    montar([VACIA, { ...VACIA, id: "c2", nombre: "Junior" }], [IND_VENTAS], [
      { indicador_id: "i1", categoria_id: "c2", vendedor_id: "", valor: "10" },
    ]);
    fireEvent.change(screen.getByLabelText("Ventas / mes de Premium"), {
      target: { value: "40" },
    });
    fireEvent.click(screen.getByText("Guardar"));
    expect(guardar).toHaveBeenCalledTimes(1);
    expect(guardar).toHaveBeenCalledWith({
      indicador_id: "i1", categoria_id: "c1", vendedor_id: "", valor: "40",
    });
  });

  it("vaciar una casilla manda la cadena vacía, que es lo que apaga la meta", () => {
    montar([VACIA], [IND_VENTAS], [
      { indicador_id: "i1", categoria_id: "c1", vendedor_id: "", valor: "40" },
    ]);
    fireEvent.change(screen.getByLabelText("Ventas / mes de Premium"), {
      target: { value: "" },
    });
    fireEvent.click(screen.getByText("Guardar"));
    expect(guardar).toHaveBeenCalledWith({
      indicador_id: "i1", categoria_id: "c1", vendedor_id: "", valor: "",
    });
  });

  it("sin ninguna medición encendida lo dice en vez de mostrar una tabla vacía", () => {
    montar([VACIA], []);
    expect(screen.getByText(/No hay ninguna medición encendida/)).toBeInTheDocument();
  });

  it("un equipo sin nadie adentro lo dice: no mide nada", () => {
    montar([{ ...VACIA, vendedores: 0 }]);
    expect(
      screen.getByTitle("Sin nadie adentro, este equipo no mide nada"),
    ).toBeInTheDocument();
  });

  it("la participación vacía dice «de la empresa», no cero", () => {
    // Vacía = use el valor de la empresa. Cero = a este equipo no se le reconoce nada. Son dos
    // cosas distintas y confundirlas repartiría plata que nadie decidió repartir.
    montar([VACIA]);
    const casilla = screen.getByLabelText("Participación de Premium") as HTMLInputElement;
    expect(casilla.value).toBe("");
    expect(casilla.placeholder).toBe("de la empresa");
  });

  it("guarda la regla de pago, que va aparte de las metas", () => {
    montar([VACIA]);
    fireEvent.change(screen.getByLabelText("Participación de Premium"), {
      target: { value: "60" },
    });
    fireEvent.change(screen.getByLabelText("Cuotas reconocidas de Premium"), {
      target: { value: "6" },
    });
    fireEvent.click(screen.getByText("Guardar"));
    expect(regla).toHaveBeenCalledWith({
      id: "c1",
      regla: { participacion_pct: "60", cuotas_reconocidas: "6" },
    });
    // Y NO tocó ninguna meta: son dos decisiones distintas sobre el mismo equipo.
    expect(guardar).not.toHaveBeenCalled();
  });

  it("separa lo que se exige de lo que se paga, con todas las letras", () => {
    montar([VACIA]);
    expect(screen.getByText("Lo que se le paga a cada equipo")).toBeInTheDocument();
    expect(screen.getByText(/no es una meta/)).toBeInTheDocument();
  });

  it("crea un equipo nuevo al final de la escala", () => {
    montar([VACIA]);
    fireEvent.change(screen.getByLabelText("Agregar un equipo"), {
      target: { value: "Telemarketing" },
    });
    fireEvent.click(screen.getByText("Agregar"));
    expect(crear).toHaveBeenCalledWith(
      { nombre: "Telemarketing", orden: 2 },
      expect.anything(),
    );
  });
});

describe("Qué se puede medir", () => {
  it("declara una medición nueva escogiendo de lo que el sistema sabe calcular", () => {
    // EL PEDIDO ENTERO EN UNA PRUEBA: exigir algo que antes necesitaba una migración.
    montar([VACIA]);
    fireEvent.click(screen.getByText("Agregar una medición"));
    fireEvent.change(screen.getByLabelText("Cómo se llama"), {
      target: { value: "Recaudo del mes" },
    });
    fireEvent.change(screen.getByLabelText("Qué mira"), { target: { value: "recaudado" } });
    fireEvent.click(
      within(catalogoDeMediciones()).getByRole("button", { name: "Agregar" }),
    );
    expect(crearInd).toHaveBeenCalledWith(
      {
        nombre: "Recaudo del mes", descripcion: "", magnitud: "recaudado", entre: "",
        direccion: "MAS_ES_MEJOR",
      },
      expect.anything(),
    );
  });

  it("al escoger una magnitud de tiempo propone sola que MENOS es mejor", () => {
    // Nadie tiene que acordarse de que en el PMC menos es mejor. Si saliera al revés, el
    // vendedor más rápido de la empresa aparecería como el que peor cumple.
    montar([VACIA]);
    fireEvent.click(screen.getByText("Agregar una medición"));
    fireEvent.change(screen.getByLabelText("Qué mira"), { target: { value: "pmc_dias" } });
    const dir = screen.getByLabelText("Qué es mejor") as HTMLSelectElement;
    expect(dir.value).toBe("MENOS_ES_MEJOR");
  });

  it("dice qué va a pasar ANTES de guardar, no después", () => {
    montar([VACIA]);
    fireEvent.click(screen.getByText("Agregar una medición"));
    fireEvent.change(screen.getByLabelText("Qué mira"), { target: { value: "recaudado" } });
    expect(screen.getByText(/La meta se declara/)).toBeInTheDocument();
    // Y al dividir entre otra cosa, avisa que pasa a ser porcentaje y deja de escalarse.
    fireEvent.change(screen.getByLabelText("Qué mira"), { target: { value: "arrancaron" } });
    fireEvent.change(screen.getByLabelText("Dividido entre (opcional)"), {
      target: { value: "colocados" },
    });
    expect(screen.getByText("porcentaje")).toBeInTheDocument();
  });

  it("avisa cuando la división NO da un porcentaje", () => {
    // Dividir plata entre contratos da colones por contrato. Prometer un porcentaje ahí sería
    // mentir sobre el número que va a salir en el reporte.
    montar([VACIA]);
    fireEvent.click(screen.getByText("Agregar una medición"));
    fireEvent.change(screen.getByLabelText("Qué mira"), { target: { value: "recaudado" } });
    fireEvent.change(screen.getByLabelText("Dividido entre (opcional)"), {
      target: { value: "colocados" },
    });
    expect(screen.getByText(/con unidad propia/)).toBeInTheDocument();
  });

  it("una medición del sistema se apaga, pero no ofrece borrarla", () => {
    // Borrarla se llevaría por delante las metas que la empresa ya declaró. Apagarla logra lo
    // mismo que se quería y es reversible.
    montar([VACIA], [IND_VENTAS]);
    const fila = within(catalogoDeMediciones()).getByText("Ventas / mes").closest("tr")!;
    expect(within(fila).getByText("Apagar")).toBeInTheDocument();
    expect(within(fila).queryByText("Borrar")).not.toBeInTheDocument();
  });

  it("una medición propia sí se puede borrar", () => {
    montar([VACIA], [IND_PROPIO]);
    const fila = within(catalogoDeMediciones()).getByText("Recaudo del mes").closest("tr")!;
    expect(within(fila).getByText("Borrar")).toBeInTheDocument();
  });

  it("una medición apagada sigue en la lista, o nadie podría encenderla", () => {
    // Ese defecto ya se cometió en este ERP con los departamentos: el botón de reactivar
    // existía y la lista de donde salía filtraba a los inactivos, así que no se dibujaba nunca.
    montar([VACIA], [{ ...IND_PROPIO, activo: false }]);
    const catalogo = catalogoDeMediciones();
    expect(within(catalogo).getByText("Recaudo del mes")).toBeInTheDocument();
    expect(screen.getByText("Apagada")).toBeInTheDocument();
    const fila = within(catalogo).getByText("Recaudo del mes").closest("tr")!;
    fireEvent.click(within(fila).getByText("Encender"));
    expect(actualizarInd).toHaveBeenCalledWith(
      expect.objectContaining({ id: "i2", activo: true }),
    );
  });

  it("una medición apagada no aparece en la matriz de metas", () => {
    montar([VACIA], [{ ...IND_PROPIO, activo: false }]);
    expect(screen.queryByLabelText("Recaudo del mes de Premium")).not.toBeInTheDocument();
  });
});

describe("Exigirle algo distinto a una persona", () => {
  it("avisa cuando nadie tiene meta propia", () => {
    montar([VACIA]);
    expect(screen.getByText(/Hoy nadie tiene una meta propia/)).toBeInTheDocument();
  });

  it("muestra la meta del equipo al lado de la suya", () => {
    // UNA EXCEPCIÓN SOLO SE ENTIENDE CONTRA LO QUE REEMPLAZA: ver «su equipo: 40, lo suyo: 10»
    // dice en un vistazo lo que una casilla suelta esconde.
    montar([VACIA], [IND_VENTAS], [
      { indicador_id: "i1", categoria_id: "c1", vendedor_id: "", valor: "40" },
      { indicador_id: "i1", categoria_id: "", vendedor_id: "v1", valor: "10" },
    ]);
    fireEvent.change(screen.getByLabelText("A quién"), { target: { value: "v1" } });
    const fila = screen.getByLabelText("Ventas / mes de DANOL GERMAN MUÑOZ").closest("tr")!;
    expect(within(fila).getByText("40")).toBeInTheDocument();
    expect(within(fila).getByText("manda esta")).toBeInTheDocument();
  });

  it("guarda la meta contra la persona, no contra el equipo", () => {
    montar([VACIA], [IND_VENTAS]);
    fireEvent.change(screen.getByLabelText("A quién"), { target: { value: "v1" } });
    fireEvent.change(screen.getByLabelText("Ventas / mes de DANOL GERMAN MUÑOZ"), {
      target: { value: "10" },
    });
    const fila = screen.getByLabelText("Ventas / mes de DANOL GERMAN MUÑOZ").closest("tr")!;
    fireEvent.click(within(fila).getByText("Guardar"));
    expect(guardar).toHaveBeenCalledWith({
      indicador_id: "i1", categoria_id: "", vendedor_id: "v1", valor: "10",
    });
  });

  it("a quien no tiene equipo le dice que esto será lo único que se le mida", () => {
    montar([VACIA], [IND_VENTAS]);
    fireEvent.change(screen.getByLabelText("A quién"), { target: { value: "v3" } });
    expect(screen.getByText(/será lo único que se le mida/)).toBeInTheDocument();
  });
});

describe("Repartir vendedores en equipos", () => {
  it("lista a todo el catálogo, no solo a quien vende hoy", () => {
    // LA RAZÓN DE QUE ESTA LISTA EXISTA: el selector de equipo vivía dentro de la fila del
    // reporte, y ese reporte solo muestra a quien colocó en el período. De los 88 vendedores
    // reales, 61 no venden desde antes de 2026 y no se llegaba a ellos por ninguna vía.
    montar([{ ...VACIA, vendedores: 1 }]);
    const tabla = tablaDelReparto();
    expect(within(tabla).getByText("DANOL GERMAN MUÑOZ")).toBeInTheDocument();
    expect(within(tabla).getByText("BERTA LA DE ANTES")).toBeInTheDocument();
    expect(within(tabla).getByText("CARLOS SIN VENTAS")).toBeInTheDocument();
    // Cuatro en el catálogo: el que ya no está sigue contando, porque su historia y su
    // comisión hasta la fecha de salida son suyas.
    expect(screen.getByText(/4 en el catálogo · 3 sin equipo/)).toBeInTheDocument();
  });

  it("muestra la última venta, que es lo que decide a quién clasificar", () => {
    // Con 61 inactivos, lo primero que hay que ver es a quién no vale la pena clasificar.
    montar([VACIA]);
    const tabla = tablaDelReparto();
    expect(within(tabla).getByText("2017-04-07")).toBeInTheDocument();
    expect(within(tabla).getByText("nunca")).toBeInTheDocument();
  });

  it("no deja aplicar sin marcar a nadie", () => {
    // Una lista vacía con equipo vacío se parece demasiado a «sacar a todos del equipo».
    montar([VACIA]);
    const aplicar = screen.getByRole("button", { name: "Aplicar" });
    expect(aplicar).toBeDisabled();
    expect(screen.getByText("Marque a quién mover")).toBeInTheDocument();
  });

  it("dice cuántos se van a mover ANTES de moverlos", () => {
    // Esto cambia la regla con que se le paga a la gente: «aplicar» sin número es a ciegas.
    montar([VACIA]);
    fireEvent.click(screen.getByLabelText("Marcar BERTA LA DE ANTES"));
    fireEvent.click(screen.getByLabelText("Marcar CARLOS SIN VENTAS"));
    expect(screen.getByText("2 marcados")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Aplicar" }));
    expect(enLote).toHaveBeenCalledWith(
      { categoriaID: "", vendedores: ["v2", "v3"] },
      expect.anything(),
    );
  });

  it("el filtro «solo sin equipo» esconde a los que ya tienen", () => {
    montar([VACIA]);
    fireEvent.click(screen.getByLabelText(/Solo sin equipo/));
    const tabla = tablaDelReparto();
    expect(within(tabla).queryByText("DANOL GERMAN MUÑOZ")).not.toBeInTheDocument();
    expect(within(tabla).getByText("BERTA LA DE ANTES")).toBeInTheDocument();
  });

  it("«marcar todos» marca solo lo que se está viendo, no el catálogo entero", () => {
    // Un «todos» que alcanza lo que el filtro esconde mueve gente que nadie miró. Con 88
    // personas y la regla que reparte dinero, eso no se nota hasta que se paga.
    montar([VACIA]);
    fireEvent.click(screen.getByLabelText(/Solo con ventas en 2026/));
    fireEvent.click(screen.getByLabelText("Marcar todos los que se ven"));
    expect(screen.getByText("1 marcado")).toBeInTheDocument();
  });
});


describe("El vendedor que ya no está", () => {
  it("esconde a los que se fueron PERO dice cuántos son, al lado de la casilla", () => {
    // Un filtro que los esconde sin decirlo convierte la salida en un camino de ida. Fue
    // exactamente lo que pasó con los departamentos inactivos de este mismo ERP.
    montar([VACIA]);
    expect(
      within(tablaDelReparto()).queryByText("ESTEBAN EL QUE SE FUE"),
    ).not.toBeInTheDocument();
    expect(screen.getByText(/4 en el catálogo/)).toBeInTheDocument();
    expect(screen.getByText(/Ver a los que ya no están \(1\)/)).toBeInTheDocument();
    expect(screen.getByText(/1 ya no están/)).toBeInTheDocument();
  });

  it("al marcar la casilla aparecen, con la fecha en que se fueron", () => {
    montar([VACIA]);
    fireEvent.click(screen.getByLabelText(/Ver a los que ya no están/));
    expect(within(tablaDelReparto()).getByText("ESTEBAN EL QUE SE FUE")).toBeInTheDocument();
    expect(screen.getByText("Salió el 31/01/2018")).toBeInTheDocument();
  });

  it("marcar la salida PIDE LA FECHA: sin ella no hay regla de pago", () => {
    // La Jefatura eligió que quien se va comisiona lo que entró hasta ese día. Sin la fecha,
    // el sistema tendría que elegir entre pagarle todo o nada, y nadie tomó esa decisión.
    montar([VACIA]);
    const fila = filaDelReparto("DANOL GERMAN MUÑOZ");
    fireEvent.click(within(fila).getByText("Ya no está"));
    // El editor NO vive en la celda sino en una fila aparte: metido en la celda estiraba la
    // tabla más allá de la ventana y el «Confirmar» quedaba tras la barra de arrastre.
    const tabla = tablaDelReparto();
    expect(within(tabla).getByText("Confirmar")).toBeDisabled();
    expect(screen.getByText(/Comisiona lo que entró hasta ese día/)).toBeInTheDocument();

    fireEvent.change(within(tabla).getByLabelText("Fecha de salida de DANOL GERMAN MUÑOZ"), {
      target: { value: "2026-11-30" },
    });
    fireEvent.click(within(tabla).getByText("Confirmar"));
    expect(marcarSalida).toHaveBeenCalledWith(
      { id: "v1", fechaSalida: "2026-11-30" },
      expect.anything(),
    );
  });

  it("al que volvió se le puede devolver, en el mismo sitio donde se marcó", () => {
    montar([VACIA]);
    fireEvent.click(screen.getByLabelText(/Ver a los que ya no están/));
    const fila = filaDelReparto("ESTEBAN EL QUE SE FUE");
    fireEvent.click(within(fila).getByText("Volvió"));
    expect(reactivar).toHaveBeenCalledWith("v4");
  });
});

describe("Lo que se lleva el canal", () => {
  it("muestra la comisión de cada forma de pago", () => {
    montar([VACIA]);
    expect(screen.getByText("Lo que se lleva el canal")).toBeInTheDocument();
    expect(screen.getByText("Descuento por Asociación Solidarista")).toBeInTheDocument();
    expect(screen.getByText("3 %")).toBeInTheDocument();
  });

  it("dice con un ejemplo cuánto le queda al vendedor", () => {
    // UN PORCENTAJE SUELTO NO SE VERIFICA. De ₡100.000 con 3 % de comisión quedan ₡97.000, y
    // la mitad del vendedor son ₡48.500. El ejemplo delata un número mal puesto de un vistazo.
    montar([VACIA]);
    expect(screen.getByText((s) => /48\D?500/.test(s))).toBeInTheDocument();
    // Y el canal que no descuenta nada deja los ₡50.000 completos.
    expect(screen.getByText((s) => /50\D?000/.test(s))).toBeInTheDocument();
  });

  it("avisa cuando ninguna forma de pago descuenta todavía", async () => {
    const { useConfigCxc } = await import("@/features/cxc/hooks");
    vi.mocked(useConfigCxc).mockReturnValueOnce({
      data: { formas_pago: [FORMAS[0]] }, isPending: false, isError: false, error: null,
    } as unknown as ReturnType<typeof useConfigCxc>);
    montar([VACIA]);
    expect(
      screen.getByText(/Ninguna forma de pago descuenta nada todavía/),
    ).toBeInTheDocument();
  });

  it("guarda la comisión que se escribe", () => {
    montar([VACIA]);
    const fila = screen.getByText("Pago en Oficina").closest("tr")!;
    fireEvent.click(within(fila).getByRole("button", { name: "Cambiar" }));
    fireEvent.change(within(fila).getByLabelText("Comisión de Pago en Oficina"), {
      target: { value: "2.5" },
    });
    fireEvent.click(within(fila).getByRole("button", { name: "Guardar" }));

    expect(cambiarCanal).toHaveBeenCalledWith(
      { id: "f1", cambio: { descuento_pct: "2.5" } },
      expect.anything(),
    );
  });

  it("una casilla vacía apaga la comisión en vez de dejarla a medias", () => {
    // Borrar lo escrito tiene que significar «este canal no descuenta», no un valor vacío que
    // el servidor rechace: el usuario esperaría que apague.
    montar([VACIA]);
    const fila = screen.getByText("Descuento por Asociación Solidarista").closest("tr")!;
    fireEvent.click(within(fila).getByRole("button", { name: "Cambiar" }));
    fireEvent.change(within(fila).getByLabelText(/Comisión de Descuento/), {
      target: { value: "" },
    });
    fireEvent.click(within(fila).getByRole("button", { name: "Guardar" }));

    expect(cambiarCanal).toHaveBeenCalledWith(
      { id: "f2", cambio: { descuento_pct: "0" } },
      expect.anything(),
    );
  });
});


describe("Lo que cobra cada asociación", () => {
  it("muestra la comisión propia de la que la tiene", () => {
    montar([VACIA]);
    const fila = screen.getByText("COOPELESCA").closest("tr")!;
    expect(within(fila).getByText("5 %")).toBeInTheDocument();
  });

  it("la que no la tiene dice de dónde la hereda, no «0»", () => {
    // SI DIJERA «0 %» SERÍA MENTIRA: a esa asociación se le descuenta el 2 % de su canal. El
    // vacío tiene que explicarse, no rellenarse.
    montar([VACIA]);
    const fila = screen.getByText("CCSS").closest("tr")!;
    expect(within(fila).getByText(/2 % de su canal/)).toBeInTheDocument();
  });

  it("distingue la declarada en cero de la que no se declaró", () => {
    // «No cobra nada» es una decisión; «no se ha declarado» es un vacío. ASOIREX está en cero
    // y su canal cobra 2 %: si se leyeran igual, se le descontaría al vendedor un 2 % que esa
    // asociación no cobra.
    montar([VACIA]);
    const cero = screen.getByText("ASOIREX").closest("tr")!;
    expect(within(cero).getByText("0 %")).toBeInTheDocument();
    expect(within(cero).queryByText(/de su canal/)).not.toBeInTheDocument();
  });

  it("no repite «0 %» cuando el canal tampoco descuenta", () => {
    // Hoy ningún canal descuenta: las 36 filas decían «0 % de su canal», que es cierto y no
    // aporta. Ese ruido tapa a las pocas que sí tendrán comisión.
    const sinNada = [{ ...ASOCIACIONES[1], hereda_de: "0.00" }];
    vi.mocked(useComisionesAsociaciones).mockReturnValueOnce({
      data: { items: sinNada }, isPending: false, isError: false, error: null,
    } as unknown as ReturnType<typeof useComisionesAsociaciones>);
    montar([VACIA]);
    expect(screen.getByText("no se le descuenta")).toBeInTheDocument();
    expect(screen.queryByText(/0 % de su canal/)).not.toBeInTheDocument();
  });

  it("dice cuántas tienen comisión propia", () => {
    montar([VACIA]);
    expect(screen.getByText(/2 de 3 asociaciones tienen comisión propia/)).toBeInTheDocument();
  });

  it("guarda la comisión que se escribe", () => {
    montar([VACIA]);
    const fila = screen.getByText("CCSS").closest("tr")!;
    fireEvent.click(within(fila).getByRole("button", { name: "Cambiar" }));
    fireEvent.change(within(fila).getByLabelText("Comisión de CCSS"), { target: { value: "3.5" } });
    fireEvent.click(within(fila).getByRole("button", { name: "Guardar" }));
    expect(guardarAso).toHaveBeenCalledWith(
      { id: "a2", comision: "3.5" },
      expect.anything(),
    );
  });

  it("borrar lo escrito manda vacío, que devuelve la asociación a su canal", () => {
    // Y NO un cero: escribir cero significaría «esta asociación no cobra», que es otra cosa.
    montar([VACIA]);
    const fila = screen.getByText("COOPELESCA").closest("tr")!;
    fireEvent.click(within(fila).getByRole("button", { name: "Cambiar" }));
    fireEvent.change(within(fila).getByLabelText("Comisión de COOPELESCA"), { target: { value: "" } });
    fireEvent.click(within(fila).getByRole("button", { name: "Guardar" }));
    expect(guardarAso).toHaveBeenCalledWith(
      { id: "a1", comision: "" },
      expect.anything(),
    );
  });

  it("el buscador deja ver solo la que se busca", () => {
    montar([VACIA]);
    fireEvent.change(screen.getByLabelText("Buscar asociación"), { target: { value: "coopel" } });
    expect(screen.getByText("COOPELESCA")).toBeInTheDocument();
    expect(screen.queryByText("CCSS")).not.toBeInTheDocument();
  });

  it("la fila del canal avisa que la asociación manda sobre ella", () => {
    // Sin ese aviso, alguien declararía un número en el canal creyendo que rige para las 36.
    montar([VACIA]);
    expect(
      screen.getByText(/solo donde la asociación no tenga la suya/),
    ).toBeInTheDocument();
  });
});
