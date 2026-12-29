import { CAMPOS_DE_FACTURA, validarFactura, type CampoDeFactura, type DatosDeFactura } from "@/lib/checkout/factura";

/**
 * Lo que la pantalla de la compra revisa antes de mandar, para marcar cada
 * campo al lado (el rediseño del checkout, 26/12/2026). Son las mismas reglas
 * y los mismos mensajes de Go (checkout.LeerDatosDeCompra), que es quien
 * decide: esto solo evita el viaje y dice dónde está el problema.
 */

export interface DatosDeLaCompra {
  nombre: string;
  telefono: string;
  email: string;
  entrega: "retiro" | "envio";
  sucursalId: string;
  zonaId: string;
  direccion: string;
  medioPago: string;
}

export type CampoDeLaCompra =
  | "nombre"
  | "telefono"
  | "email"
  | "sucursalId"
  | "zonaId"
  | "direccion"
  | "medioPago"
  | CampoDeFactura;

export type ErroresDeLaCompra = Partial<Record<CampoDeLaCompra, string>>;

/** El orden en que están en la pantalla: el primero con error recibe el foco. */
export const ORDEN_DE_LOS_CAMPOS: CampoDeLaCompra[] = [
  "sucursalId",
  "zonaId",
  "direccion",
  "nombre",
  "telefono",
  "email",
  ...CAMPOS_DE_FACTURA,
  "medioPago",
];

const CORREO = /^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/;

export function validarCompra(d: DatosDeLaCompra, msj: { faltaMedio: string }, factura?: DatosDeFactura): ErroresDeLaCompra {
  const e: ErroresDeLaCompra = factura ? validarFactura(factura) : {};
  if (d.entrega === "retiro" && !d.sucursalId) e.sucursalId = "Elegí en qué sucursal lo vas a retirar.";
  if (d.entrega === "envio") {
    if (!d.zonaId) e.zonaId = "Elegí la zona del envío.";
    if (!d.direccion.trim()) e.direccion = "Escribí la dirección de entrega.";
  }
  if (d.nombre.trim().length < 2) e.nombre = "Necesitamos tu nombre.";
  if (d.telefono.trim().length < 6) e.telefono = "Dejanos un teléfono para coordinar.";
  if (!CORREO.test(d.email.trim())) e.email = "Revisá el correo.";
  if (!d.medioPago) e.medioPago = msj.faltaMedio;
  return e;
}

/** El primer campo con error, en el orden de la pantalla. */
export function primerError(e: ErroresDeLaCompra): CampoDeLaCompra | null {
  return ORDEN_DE_LOS_CAMPOS.find((c) => e[c]) ?? null;
}
