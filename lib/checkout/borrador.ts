/**
 * Lo elegido y lo tipeado en la compra, en el navegador mientras dura la
 * pestaña: volver del carrito, recargar o ir y venir de Mercado Pago no lo
 * borra (el rediseño del checkout, 26/12/2026). Nada de esto es plata ni sale
 * de acá: Go vuelve a leer todo del carrito al confirmar.
 *
 * Es de una sola persona: lleva el id de quien lo escribió («anon» sin
 * sesión) y vence a las 24 horas. En una compu compartida —el mostrador— el
 * siguiente que entraba terminaba comprando con el correo y el teléfono del
 * anterior (revisión del 26/12/2026). Se olvida cuando el pedido queda hecho
 * (el seguimiento), al cerrar la sesión y al entrar.
 */
export const GUARDADO = "mjbj.compra.v2";
/** La versión anterior, sin dueño: se borra en cuanto se la ve. */
const VIEJO = "mjbj.compra.v1";
/** Cuánto vale lo guardado. */
export const VENCE_MS = 24 * 60 * 60 * 1000;
/** El dueño de un borrador sin sesión. */
export const ANONIMO = "anon";

export interface Borrador {
  entrega: "retiro" | "envio";
  sucursalId: string;
  zonaId: string;
  direccionId: string;
  direccion: string;
  medioPago: string;
  nombre: string;
  telefono: string;
  email: string;
  notas: string;
}

interface Guardado {
  duenio: string;
  guardadoEn: number;
  datos: Partial<Borrador>;
}

function almacen(): Storage | null {
  try {
    return typeof sessionStorage === "undefined" ? null : sessionStorage;
  } catch {
    return null;
  }
}

/**
 * Lo guardado por `duenio`, si no venció. Lo de otra persona, lo vencido o
 * lo ilegible se borra y no vuelve.
 */
export function leerBorrador(duenio: string, ahora: number = Date.now()): Partial<Borrador> {
  const s = almacen();
  if (!s) return {};
  try {
    s.removeItem(VIEJO);
    const crudo = s.getItem(GUARDADO);
    if (!crudo) return {};
    const g = JSON.parse(crudo) as Partial<Guardado>;
    const vigente =
      g.duenio === duenio &&
      typeof g.guardadoEn === "number" &&
      ahora - g.guardadoEn >= 0 &&
      ahora - g.guardadoEn < VENCE_MS &&
      g.datos !== null &&
      typeof g.datos === "object";
    if (!vigente) {
      s.removeItem(GUARDADO);
      return {};
    }
    return g.datos as Partial<Borrador>;
  } catch {
    try {
      s.removeItem(GUARDADO);
    } catch {
      // Nada que hacer.
    }
    return {};
  }
}

export function guardarBorrador(b: Borrador, duenio: string, ahora: number = Date.now()) {
  try {
    almacen()?.setItem(GUARDADO, JSON.stringify({ duenio, guardadoEn: ahora, datos: b } satisfies Guardado));
  } catch {
    // Navegación privada o sin lugar: se sigue sin guardar.
  }
}

export function olvidarBorrador() {
  try {
    const s = almacen();
    s?.removeItem(GUARDADO);
    s?.removeItem(VIEJO);
  } catch {
    // Idem.
  }
}

/** Lo que el formulario ofrece hoy: lo guardado que ya no está, no vuelve. */
export interface LoQueSeOfrece {
  sucursales: string[];
  zonas: string[];
  /** Las direcciones guardadas, con el texto que se manda por cada una. */
  direcciones: { id: string; texto: string }[];
  /** Los medios de pago a la vista (la cuenta corriente incluida si se ofrece). */
  medios: string[];
  /** Lo que la sesión ya sabe de quien compra: eso manda sobre lo guardado. */
  sesion: { nombre: string; telefono: string; email: string };
}

/**
 * Lo guardado encima de lo de arranque, solo en lo que sigue valiendo: una
 * sucursal, una zona, una dirección o un medio que ya no se ofrece no se
 * restauran (un «efectivo» apagado quedaba elegido, con su descuento en el
 * resumen). El nombre, el teléfono y el correo que trae la sesión nunca se
 * pisan con lo guardado.
 */
export function restaurarBorrador(inicial: Borrador, g: Partial<Borrador>, o: LoQueSeOfrece): Borrador {
  const b = { ...inicial };
  if (g.entrega === "retiro" || g.entrega === "envio") b.entrega = g.entrega;
  if (g.sucursalId && o.sucursales.includes(g.sucursalId)) b.sucursalId = g.sucursalId;
  if (g.zonaId && o.zonas.includes(g.zonaId)) b.zonaId = g.zonaId;
  if (g.direccionId === "") {
    b.direccionId = "";
    b.direccion = typeof g.direccion === "string" ? g.direccion : "";
  } else if (g.direccionId) {
    // El texto sale de la dirección guardada de hoy, no del borrador.
    const d = o.direcciones.find((x) => x.id === g.direccionId);
    if (d) {
      b.direccionId = d.id;
      b.direccion = d.texto;
    }
  } else if (g.direccion && o.direcciones.length === 0) {
    b.direccion = g.direccion;
  }
  if (g.medioPago && o.medios.includes(g.medioPago)) b.medioPago = g.medioPago;
  for (const k of ["nombre", "telefono", "email"] as const) {
    if (!o.sesion[k].trim() && typeof g[k] === "string" && g[k]) b[k] = g[k];
  }
  if (typeof g.notas === "string" && g.notas) b.notas = g.notas;
  return b;
}

/** El tope de Go para la dirección (LeerDatosDeCompra, Max: 240). */
export const MAX_DIRECCION = 240;

/**
 * La dirección guardada como se manda en la compra: calle, localidad y la
 * nota si entra. Nunca pasa el tope de Go: con una nota larga el pedido se
 * rechazaba sobre un campo que no se ve.
 */
export function textoDeDireccion(d: { calle: string; localidad: string; notas: string | null }): string {
  const base = `${d.calle.trim()}, ${d.localidad.trim()}`;
  const conNota = d.notas?.trim() ? `${base} (${d.notas.trim()})` : base;
  if (conNota.length <= MAX_DIRECCION) return conNota;
  if (base.length <= MAX_DIRECCION) return base;
  return base.slice(0, MAX_DIRECCION - 1).trimEnd() + "…";
}
