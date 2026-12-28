/**
 * Estados del sistema, en un solo lugar.
 *
 * Cada estado tiene una etiqueta y una familia de color. La etiqueta se lee; el
 * acento se escanea: es una franja al costado de la fila que permite ver de un
 * vistazo cuánto hay pendiente sin leer una sola palabra.
 *
 * Que el mismo estado se vea igual en todas las pantallas es lo que hace que el
 * color signifique algo. Si "listo" fuera verde en Pedidos y azul en el Resumen,
 * habría que leer siempre.
 *
 * **Las familias son seis y están definidas en `globals.css`.** Acá vive solo el
 * mapeo de estado a familia, que es la decisión de negocio: qué cuenta como
 * "espera acción" y qué como "cerrado" no es una elección de color.
 *
 * El color nunca va solo: siempre lo acompaña la etiqueta escrita. Por eso la
 * franja de las familias que no piden atención es deliberadamente tenue.
 */

export type Familia =
  /** Alguien tiene que hacer algo. */
  | "espera"
  /** Está avanzando y no hace falta intervenir. */
  | "info"
  /** En curso, con el color de la marca. */
  | "marca"
  /** Se resolvió bien. */
  | "ok"
  /** Algo salió mal y hay que mirarlo. */
  | "problema"
  /** Terminado o dado de baja: no tiene que llamar la atención. */
  | "cerrado";

export interface Estilo {
  etiqueta: string;
  familia: Familia;
  /** Si el estado todavía espera que alguien haga algo. */
  abierto: boolean;
}

export const ESTADOS: Readonly<Record<string, Estilo>> = {
  // Presupuestos
  pendiente: { etiqueta: "Pendiente", familia: "espera", abierto: true },
  revision: { etiqueta: "En revisión", familia: "info", abierto: true },
  enviado: { etiqueta: "Enviado", familia: "marca", abierto: true },
  aceptado: { etiqueta: "Aceptado", familia: "ok", abierto: false },
  rechazado: { etiqueta: "Rechazado", familia: "cerrado", abierto: false },
  vencido: { etiqueta: "Vencido", familia: "cerrado", abierto: false },

  // Pedidos
  preparando: { etiqueta: "Preparando", familia: "espera", abierto: true },
  listo: { etiqueta: "Listo", familia: "ok", abierto: true },
  // Lo que ve el cliente de un retiro que se llevó y no firmó (lib/cuenta/portal).
  "por-firmar": { etiqueta: "Para firmar", familia: "espera", abierto: true },
  "en-camino": { etiqueta: "En camino", familia: "info", abierto: true },
  entregado: { etiqueta: "Entregado", familia: "cerrado", abierto: false },
  cancelado: { etiqueta: "Cancelado", familia: "cerrado", abierto: false },

  // Cortes
  "en-cola": { etiqueta: "En cola", familia: "espera", abierto: true },
  "en-proceso": { etiqueta: "En la máquina", familia: "marca", abierto: true },
  terminado: { etiqueta: "Terminado", familia: "ok", abierto: true },
  retirado: { etiqueta: "Retirado", familia: "cerrado", abierto: false },

  // Clientes
  activo: { etiqueta: "Activo", familia: "ok", abierto: false },
  moroso: { etiqueta: "Moroso", familia: "problema", abierto: true },
  inactivo: { etiqueta: "Inactivo", familia: "cerrado", abierto: false },

  // Comprobantes. «emitida» es la que se numeró pero no tiene CAE: decía
  // «Emitida» y se leía como lista para entregar, cuando para ARCA todavía
  // no existe. Solo la usan los comprobantes.
  emitida: { etiqueta: "Sin autorizar", familia: "espera", abierto: true },
  autorizada: { etiqueta: "Autorizada", familia: "ok", abierto: false },
  // El traslado entre sucursales, ya en el destino.
  recibido: { etiqueta: "Recibido", familia: "ok", abierto: false },
  anulada: { etiqueta: "Anulada", familia: "cerrado", abierto: false },
  rechazada: { etiqueta: "Rechazada por ARCA", familia: "problema", abierto: true },
  borrador: { etiqueta: "Borrador", familia: "espera", abierto: true },
  // Campañas de correo
  programada: { etiqueta: "Programada", familia: "info", abierto: true },
  enviando: { etiqueta: "Enviando", familia: "marca", abierto: true },
  campana_enviada: { etiqueta: "Enviada", familia: "ok", abierto: false },
  cancelada: { etiqueta: "Cancelada", familia: "cerrado", abierto: false },

  // Pagos y cuenta corriente
  pagado: { etiqueta: "Pagado", familia: "ok", abierto: false },
  parcial: { etiqueta: "Pago parcial", familia: "espera", abierto: true },
  compra: { etiqueta: "Compra", familia: "cerrado", abierto: false },
  pago: { etiqueta: "Pago", familia: "ok", abierto: false },
  nota_credito: { etiqueta: "Nota de crédito", familia: "info", abierto: false },
  nota_debito: { etiqueta: "Nota de débito", familia: "espera", abierto: false },
  ajuste: { etiqueta: "Ajuste", familia: "cerrado", abierto: false },

  // Cobros. "Iniciado" es el carrito abandonado: se generó el link y nadie
  // volvió. Se distingue del rechazo porque no hay nada que resolver.
  iniciado: { etiqueta: "Sin pagar", familia: "cerrado", abierto: false },
  en_revision: { etiqueta: "A verificar", familia: "espera", abierto: true },
  aprobado: { etiqueta: "Acreditado", familia: "ok", abierto: false },
  reintegrado: { etiqueta: "Reintegrado", familia: "info", abierto: false },

  // Banners y promociones del sitio: si hoy se ven.
  al_aire: { etiqueta: "Al aire", familia: "ok", abierto: false },
  // Lo que todavía no empezó no es lo vencido: uno va a salir solo (M4-009).
  banner_programado: { etiqueta: "Programado", familia: "info", abierto: false },
  fuera_de_fecha: { etiqueta: "Vencido", familia: "cerrado", abierto: false },
  apagado: { etiqueta: "Apagado", familia: "cerrado", abierto: false },

  // Reseñas de producto.
  publicada: { etiqueta: "Publicada", familia: "ok", abierto: false },
  // «rechazada» a secas es la de ARCA.
  resena_rechazada: { etiqueta: "Rechazada", familia: "cerrado", abierto: false },

  // Eventos. «Publicado» salía en gris, como si estuviera cerrado.
  publicado: { etiqueta: "Publicado", familia: "ok", abierto: true },
  cerrado: { etiqueta: "Cerrado", familia: "cerrado", abierto: false },

  // Cheques, en los dos sentidos.
  informado: { etiqueta: "Por recibir", familia: "espera", abierto: true },
  cartera: { etiqueta: "En cartera", familia: "espera", abierto: true },
  depositado: { etiqueta: "Depositado", familia: "info", abierto: true },
  acreditado: { etiqueta: "Acreditado", familia: "ok", abierto: false },
  anulado: { etiqueta: "Anulado", familia: "cerrado", abierto: false },

  // Remitos y envíos.
  preparada: { etiqueta: "Preparada", familia: "espera", abierto: true },
  entregada: { etiqueta: "Entregada", familia: "cerrado", abierto: false },
  despachado: { etiqueta: "Despachado", familia: "marca", abierto: true },
  en_transito: { etiqueta: "En viaje", familia: "marca", abierto: true },
  devuelto: { etiqueta: "Devuelto", familia: "problema", abierto: true },

  // Órdenes de compra y recepciones.
  enviada: { etiqueta: "Enviada al proveedor", familia: "marca", abierto: true },
  completa: { etiqueta: "Completa", familia: "ok", abierto: false },
  confirmada: { etiqueta: "Confirmada", familia: "ok", abierto: false },
};

const PREDETERMINADO: Estilo = {
  etiqueta: "",
  familia: "cerrado",
  abierto: false,
};

/**
 * La pastilla de un estado: el fondo y la tinta de la familia, redondeada.
 *
 * Es la forma de `EtiquetaEstado` para lo que no es un estado del mapa
 * («Recién hecho», «Sin CAE», «Vencido hace 3 días»). Había 55 escritas a
 * mano, con dos altos (py-0.5 y py-1) y dos pesos: la misma «Sin cobrar» se
 * veía más gorda en el pedido que en el tablero (consistencia visual,
 * 28/12/2026). `extra` es para la ubicación, no para el aspecto.
 */
export function pastilla(familia: Familia, extra = ""): string {
  return `estado-${familia} inline-flex shrink-0 items-center gap-1 rounded-full bg-[var(--estado-fondo)] px-2.5 py-1 text-sm font-medium text-[var(--estado-tinta)]${extra ? ` ${extra}` : ""}`;
}

/** Clase que define las tres variables de color de la familia. */
export function claseDeFamilia(estado: string): string {
  return `estado-${estiloDeEstado(estado).familia}`;
}

export function estiloDeEstado(estado: string): Estilo {
  const encontrado = ESTADOS[estado];
  if (encontrado) return encontrado;

  // Un estado que no está en la tabla sale legible igual —"en_transito" se ve
  // "En transito"— pero eso es un respaldo, no la forma de nombrar nada: lo que
  // corresponde es agregarlo arriba. Sin esto, un enum nuevo se filtraba a la
  // pantalla escrito como lo guarda la base, sin tildes y en minúscula.
  return {
    ...PREDETERMINADO,
    etiqueta:
      estado.charAt(0).toUpperCase() + estado.slice(1).replace(/[-_]/g, " "),
  };
}

/**
 * «Pendiente» es de tres cosas distintas: un presupuesto que espera respuesta,
 * un pedido sin preparar y un cobro sin hacer. El tablero de pedidos decía
 * «Sin preparar» y la ficha «Pendiente» para el mismo pedido. Con el contexto,
 * cada uno se nombra igual en todas las pantallas.
 */
const EN_CONTEXTO: Record<string, Record<string, string>> = {
  pedido: { pendiente: "Sin preparar" },
  pago: { pendiente: "Sin cobrar" },
  // Un corte cargado mal se anula (el botón dice «Anular el corte» y Go,
  // «CRT-12 quedó anulado»); el estado se guarda como `cancelado`.
  corte: { cancelado: "Anulado" },
};

export function EtiquetaEstado({
  estado,
  contexto,
  retiro = false,
}: {
  estado: string;
  contexto?: "pedido" | "pago" | "corte";
  /** Un retiro entregado dice «Retirado», como su paso (M4-070, M4-081). */
  retiro?: boolean;
}) {
  const etiqueta =
    retiro && estado === "entregado"
      ? "Retirado"
      : retiro && estado === "listo"
        ? // Como el paso del pedido, el aviso al cliente y el manual.
          "Listo para retirar"
        : ((contexto && EN_CONTEXTO[contexto][estado]) ?? estiloDeEstado(estado).etiqueta);

  return (
    <span
      className={pastilla(estiloDeEstado(estado).familia)}
    >
      {etiqueta}
    </span>
  );
}

/**
 * Franja de color al costado de una fila.
 * Va dentro de un contenedor con `relative` y `overflow-hidden`.
 */
export function AcentoEstado({ estado }: { estado: string }) {
  return (
    <span
      className={`${claseDeFamilia(estado)} absolute inset-y-0 left-0 w-1 bg-[var(--estado-acento)]`}
      aria-hidden="true"
    />
  );
}
