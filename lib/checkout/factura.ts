import { cuitValido, soloDigitos } from "@/lib/cuit";

/**
 * «¿Qué factura necesitás?» en la compra (29/12/2026). Go decide
 * (backend/internal/checkout/factura.go): esto repite sus reglas y sus
 * mensajes para marcar el campo antes del viaje.
 */

export type TipoDeFactura = "consumidor_final" | "cuit";

/** Las condiciones que se ofrecen para facturar a un CUIT (fiscal.CondicionesConCuit). */
export const CONDICIONES_CON_CUIT = ["responsable_inscripto", "monotributista", "exento"] as const;
export type CondicionConCuit = (typeof CONDICIONES_CON_CUIT)[number];

/** Las 24 jurisdicciones (fiscal.Provincias): las mismas, en el mismo orden. */
export const PROVINCIAS = [
  "Buenos Aires",
  "Ciudad Autónoma de Buenos Aires",
  "Catamarca",
  "Chaco",
  "Chubut",
  "Córdoba",
  "Corrientes",
  "Entre Ríos",
  "Formosa",
  "Jujuy",
  "La Pampa",
  "La Rioja",
  "Mendoza",
  "Misiones",
  "Neuquén",
  "Río Negro",
  "Salta",
  "San Juan",
  "San Luis",
  "Santa Cruz",
  "Santa Fe",
  "Santiago del Estero",
  "Tierra del Fuego",
  "Tucumán",
] as const;

export interface DatosDeFactura {
  tipo: TipoDeFactura;
  cuit: string;
  razonSocial: string;
  condicionIva: CondicionConCuit | "";
  calle: string;
  localidad: string;
  provincia: string;
  codigoPostal: string;
  email: string;
}

export const FACTURA_VACIA: DatosDeFactura = {
  tipo: "consumidor_final",
  cuit: "",
  razonSocial: "",
  condicionIva: "responsable_inscripto",
  calle: "",
  localidad: "",
  provincia: "Buenos Aires",
  codigoPostal: "",
  email: "",
};

export type CampoDeFactura =
  | "facturaCuit"
  | "facturaRazonSocial"
  | "facturaCondicionIva"
  | "facturaCalle"
  | "facturaLocalidad"
  | "facturaProvincia"
  | "facturaCodigoPostal"
  | "facturaEmail";

/** El orden en pantalla (y el de Go). */
export const CAMPOS_DE_FACTURA: CampoDeFactura[] = [
  "facturaCuit",
  "facturaRazonSocial",
  "facturaCondicionIva",
  "facturaCalle",
  "facturaLocalidad",
  "facturaProvincia",
  "facturaCodigoPostal",
  "facturaEmail",
];

/** Los mensajes de Go (checkout.MsjFactura*), tal cual. */
export const MENSAJES_DE_FACTURA = {
  cuit: "Escribí el CUIT, con o sin guiones.",
  cuitLargo: "El CUIT tiene 11 números.",
  cuitMal: "Ese CUIT no es válido: revisá los números.",
  conDni: "Para facturar a un CUIT hace falta un CUIT, no un DNI.",
  razon: "Escribí la razón social.",
  condicion: "Elegí la condición frente al IVA.",
  calle: "Escribí la calle y el número.",
  localidad: "Escribí la localidad.",
  provincia: "Elegí la provincia.",
  codigo: "Revisá el código postal.",
  correo: "Revisá el correo para la factura.",
} as const;

const CODIGO_POSTAL = /^(?:\d{4}|[A-Za-z]\d{4}[A-Za-z]{3})$/;
const CORREO = /^[^\s@]+@[^\s@]+\.[^\s@]{2,}$/;

/** El problema del CUIT tipeado, o null. */
export function problemaDelCuit(crudo: string): string | null {
  const t = crudo.trim();
  const d = soloDigitos(t);
  if (!t) return MENSAJES_DE_FACTURA.cuit;
  if (/[^0-9\-. ]/.test(t)) return MENSAJES_DE_FACTURA.cuitLargo;
  if (d.length === 7 || d.length === 8) return MENSAJES_DE_FACTURA.conDni;
  if (d.length !== 11) return MENSAJES_DE_FACTURA.cuitLargo;
  if (!cuitValido(d)) return MENSAJES_DE_FACTURA.cuitMal;
  return null;
}

export function validarFactura(f: DatosDeFactura): Partial<Record<CampoDeFactura, string>> {
  if (f.tipo !== "cuit") return {};
  const e: Partial<Record<CampoDeFactura, string>> = {};
  const cuit = problemaDelCuit(f.cuit);
  if (cuit) e.facturaCuit = cuit;
  if (f.razonSocial.trim().length < 2) e.facturaRazonSocial = MENSAJES_DE_FACTURA.razon;
  if (!CONDICIONES_CON_CUIT.includes(f.condicionIva as CondicionConCuit)) e.facturaCondicionIva = MENSAJES_DE_FACTURA.condicion;
  if (f.calle.trim().length < 3) e.facturaCalle = MENSAJES_DE_FACTURA.calle;
  if (f.localidad.trim().length < 2) e.facturaLocalidad = MENSAJES_DE_FACTURA.localidad;
  if (!(PROVINCIAS as readonly string[]).includes(f.provincia)) e.facturaProvincia = MENSAJES_DE_FACTURA.provincia;
  if (!CODIGO_POSTAL.test(f.codigoPostal.trim())) e.facturaCodigoPostal = MENSAJES_DE_FACTURA.codigo;
  if (f.email.trim() && !CORREO.test(f.email.trim())) e.facturaEmail = MENSAJES_DE_FACTURA.correo;
  return e;
}

/** Lo que viaja a Go (los nombres de LeerDatosDeCompra). */
export function camposDeFactura(f: DatosDeFactura): Record<string, string> {
  if (f.tipo !== "cuit") return { factura: "consumidor_final" };
  return {
    factura: "cuit",
    facturaCuit: f.cuit,
    facturaRazonSocial: f.razonSocial,
    facturaCondicionIva: f.condicionIva,
    facturaCalle: f.calle,
    facturaLocalidad: f.localidad,
    facturaProvincia: f.provincia,
    facturaCodigoPostal: f.codigoPostal,
    facturaEmail: f.email,
  };
}

/** «30-71234567-1» mientras se escribe: los guiones van solos. */
export function cuitMientrasSeEscribe(crudo: string): string {
  const d = soloDigitos(crudo).slice(0, 11);
  if (/[^0-9\-. ]/.test(crudo)) return crudo.slice(0, 20);
  if (d.length <= 2) return d;
  if (d.length <= 10) return `${d.slice(0, 2)}-${d.slice(2)}`;
  return `${d.slice(0, 2)}-${d.slice(2, 10)}-${d.slice(10)}`;
}
