/**
 * El aviso «No te vayas» (migración 00520 del backend, pedido de la clienta
 * del 8/12/2026): cuando la persona está por irse, un código de descuento
 * para usar por WhatsApp durante unas horas.
 *
 * **El descuento lo aplica quien atiende.** La tienda está apagada y la venta
 * va por WhatsApp, así que no hay cupón en el carrito: el código viaja escrito
 * en el mensaje y quien contesta lo reconoce. Este archivo es la parte que no
 * depende del navegador —leer los ajustes, armar los textos, contar el
 * tiempo— para poder probarla sin dibujar nada (tests/cupon-de-salida.test.ts).
 * Lo dibuja `components/sitio/cupon-de-salida.tsx`, y Go lo valida al
 * guardar (`backend/internal/contenido/cupon.go`).
 */

export interface CuponDeSalida {
  activo: boolean;
  titulo: string;
  /** Acepta {codigo}, {porcentaje} y {horas}. */
  texto: string;
  codigo: string;
  porcentaje: number;
  /** Cuánto dura el beneficio desde que la persona ve el aviso. */
  horas: number;
  /** Con qué se abre WhatsApp. Acepta las mismas marcas que el texto. */
  mensaje: string;
  /** El texto del botón principal (00973). */
  boton: string;
  /** Adónde lleva el botón: WhatsApp con el mensaje, o una página. */
  destino: DestinoDelCupon;
  /** La página, si lleva a una: «/catalogo» o «https://…». */
  enlace: string;
  /** El texto del botón para cerrar. */
  cerrar: string;
}

export type DestinoDelCupon = "whatsapp" | "pagina";

/** Lo que siembra la 00520: lo que pidió la clienta. */
export const CUPON_POR_DEFECTO: CuponDeSalida = {
  activo: true,
  titulo: "No te vayas",
  texto: "¿Dudas? ¿Consultas? Tenés un beneficio activo por {horas} horas: usá este código de descuento.",
  codigo: "MADERERA2026",
  porcentaje: 20,
  horas: 24,
  mensaje: "Hola! Tengo el código {codigo} ({porcentaje} % off) y quiero consultar por…",
  boton: "Usar el código en WhatsApp",
  destino: "whatsapp",
  enlace: "",
  cerrar: "Ahora no",
};

/** Las claves de `site_settings`, en el orden de la tarjeta del panel. */
export const CLAVES_DEL_CUPON = {
  activo: "cupon_salida_activo",
  titulo: "cupon_salida_titulo",
  texto: "cupon_salida_texto",
  codigo: "cupon_salida_codigo",
  porcentaje: "cupon_salida_porcentaje",
  horas: "cupon_salida_horas",
  mensaje: "cupon_salida_mensaje",
  boton: "cupon_salida_boton",
  destino: "cupon_salida_destino",
  enlace: "cupon_salida_enlace",
  cerrar: "cupon_salida_cerrar",
} as const satisfies Record<keyof CuponDeSalida, string>;

function entero(v: string | undefined, min: number, max: number, porDefecto: number): number {
  const n = Number(v);
  return Number.isInteger(n) && n >= min && n <= max ? n : porDefecto;
}

/**
 * Lee el aviso de los ajustes del sitio. **Sin la 00520 queda apagado**, no
 * con los valores del pedido: un descuento que nadie cargó no lo ofrece el
 * sitio por su cuenta. Un campo vacío o fuera de rango toma el del pedido,
 * que es lo que Go no deja guardar.
 */
export function leerCuponDeSalida(ajustes: Record<string, string>): CuponDeSalida {
  const k = CLAVES_DEL_CUPON;
  const texto = (clave: string, porDefecto: string) => ajustes[clave]?.trim() || porDefecto;
  const d = CUPON_POR_DEFECTO;
  return {
    activo: ajustes[k.activo] === "si",
    titulo: texto(k.titulo, d.titulo),
    texto: texto(k.texto, d.texto),
    codigo: texto(k.codigo, d.codigo).toUpperCase(),
    porcentaje: entero(ajustes[k.porcentaje], 1, 90, d.porcentaje),
    horas: entero(ajustes[k.horas], 1, 168, d.horas),
    mensaje: texto(k.mensaje, d.mensaje),
    boton: texto(k.boton, d.boton),
    destino: ajustes[k.destino] === "pagina" ? "pagina" : "whatsapp",
    enlace: ajustes[k.enlace]?.trim() ?? "",
    cerrar: texto(k.cerrar, d.cerrar),
  };
}

/** Cambia {codigo}, {porcentaje} y {horas} por lo que dice el aviso. */
export function rellenar(plantilla: string, c: Pick<CuponDeSalida, "codigo" | "porcentaje" | "horas">): string {
  return plantilla
    .replaceAll("{codigo}", c.codigo)
    .replaceAll("{porcentaje}", String(c.porcentaje))
    .replaceAll("{horas}", String(c.horas));
}

/**
 * ¿Sirve para el botón? Una página del sitio («/catalogo») o una dirección
 * con https. Es la regla con la que Go guarda (`EnlaceDelBoton` en
 * cupon.go), repetida acá por si una fila se escribió a mano: «//otro.sitio»
 * el navegador lo lee como otro dominio, y «javascript:» se ejecuta.
 */
export function enlaceValido(v: string): boolean {
  if (!v || /[\s\p{Cc}]/u.test(v)) return false;
  if (v.startsWith("/")) return !v.startsWith("//") && !v.startsWith("/\\");
  try {
    const u = new URL(v);
    return u.protocol === "https:" && !u.username && u.hostname.includes(".");
  } catch {
    return false;
  }
}

/**
 * Adónde lleva el botón principal. `base` es el WhatsApp del sitio
 * (`enlaceWhatsapp()`, del ajuste `whatsapp_principal`), sin texto: si el
 * botón va a WhatsApp, con el mensaje ya escrito. Si va a una página con un
 * enlace que no sirve, vuelve a WhatsApp: un botón que no lleva a ningún
 * lado es peor que el de siempre.
 */
export function enlaceDelCupon(base: string, c: CuponDeSalida): string {
  if (c.destino === "pagina" && enlaceValido(c.enlace)) return c.enlace;
  return `${base}?text=${encodeURIComponent(rellenar(c.mensaje, c))}`;
}

/**
 * ¿Se abre en otra pestaña? WhatsApp y las direcciones completas sí; una
 * página del sitio, no: la persona sigue navegando el mismo sitio.
 */
export function abreAparte(enlace: string): boolean {
  return !enlace.startsWith("/");
}

/** Lo que queda, dicho para leer: «23 h 41 min», «41 min», «menos de un minuto». */
export function tiempoRestante(ms: number): string {
  if (ms < 60_000) return "menos de un minuto";
  const min = Math.floor(ms / 60_000);
  const h = Math.floor(min / 60);
  const m = min % 60;
  if (h === 0) return `${m} min`;
  return m === 0 ? `${h} h` : `${h} h ${m} min`;
}

// ---- La marca del visitante --------------------------------------------

/** Dónde recuerda el navegador desde cuándo corre el beneficio. */
export const CLAVE_DEL_VISITANTE = "mjbj-cupon-salida";

/**
 * Lo que se guarda en `localStorage`: el momento en que la persona vio el
 * aviso por primera vez. Las horas se cuentan desde ahí, y mientras corren el
 * aviso no vuelve a saltar: queda la píldora para verlo de nuevo.
 */
export interface MarcaDelVisitante {
  desde: number;
}

export function leerMarca(crudo: string | null): MarcaDelVisitante | null {
  if (!crudo) return null;
  try {
    const v = JSON.parse(crudo) as unknown;
    if (v && typeof v === "object" && "desde" in v && typeof v.desde === "number" && Number.isFinite(v.desde)) {
      return { desde: v.desde };
    }
  } catch {
    // Escrita por otra versión o a mano: como si no hubiera.
  }
  return null;
}

/**
 * Cuánto le queda al beneficio, en milisegundos; 0 si venció o nunca empezó.
 * Una marca del futuro (el reloj del teléfono atrasado y después corregido)
 * se toma como recién vista, sin pasar de las horas del aviso.
 */
export function restante(marca: MarcaDelVisitante | null, horas: number, ahora: number): number {
  if (!marca) return 0;
  const dura = horas * 3_600_000;
  const desde = Math.min(marca.desde, ahora);
  return Math.max(0, desde + dura - ahora);
}

// ---- Cuándo salta ------------------------------------------------------

/** Las pantallas donde no se interrumpe: se está trabajando o comprando. */
const SIN_AVISO = [
  "/admin",
  "/mostrador",
  "/taller",
  "/ingresar",
  "/entrar",
  "/registro",
  "/carrito",
  "/pago-demo",
  "/pedido",
];

export function rutaSinAviso(ruta: string): boolean {
  return SIN_AVISO.some((r) => ruta === r || ruta.startsWith(`${r}/`));
}

/** Cuánto tiene que estar la persona en el sitio antes de que pueda saltar. */
export const ESPERA_MINIMA_MS = 6_000;

/**
 * La señal del teléfono, que no tiene puntero que se vaya por arriba: un
 * tirón hacia arriba después de haber bajado bastante. Es el gesto de quien
 * vuelve a la barra del navegador para irse o cambiar de pestaña; leyendo
 * nadie sube más de media pantalla en medio segundo.
 *
 * - `bajo`: lo más abajo que llegó, en px.
 * - `subio`: cuánto subió en la ventana de tiempo, en px.
 * - `alto`: el alto de la pantalla.
 */
export function esTironHaciaArriba(bajo: number, subio: number, alto: number): boolean {
  return bajo >= alto * 1.5 && subio >= alto * 0.5;
}

/** La ventana de tiempo del tirón. */
export const VENTANA_DEL_TIRON_MS = 500;
