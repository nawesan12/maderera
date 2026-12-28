/**
 * Los mensajes de validación, en castellano y con el nombre del campo.
 *
 * La validación de Go copia la de zod del TypeScript para dar las mismas
 * respuestas, y con ella sus mensajes: «Invalid input: expected number,
 * received NaN», sin decir de qué campo. Llegaban así a la pantalla del panel.
 * Se traducen acá, en el único lugar por donde pasan todos los errores hacia
 * la pantalla (`mensajeDe`). Un mensaje que ya está en castellano pasa igual.
 */

const NOMBRES: Record<string, string> = {
  name: "Nombre",
  nombre: "Nombre",
  slug: "Dirección web",
  description: "Descripción",
  brand: "Marca",
  unit: "Unidad",
  sku: "Código",
  label: "Medida",
  precioMediaPct: "Precio de la media placa",
  recargoElaboracionPct: "Recargo por elaboración",
  alicuotaIva: "IVA",
  imputacion: "Imputación contable",
  precioGeneral: "Precio de lista",
  precioProfesional: "Precio profesional",
  largoMm: "Largo",
  anchoMm: "Ancho",
  espesorMm: "Espesor",
  cantidad: "Cantidad",
  variantId: "Placa",
  anchoSierraMm: "Ancho de sierra",
  email: "Correo",
  correo: "Correo",
  telefono: "Teléfono",
  cuit: "CUIT",
  precioPorPasada: "Precio por pasada",
  precioPorMetroCanto: "Precio por metro de canto",
  material: "Material",
  titulo: "Título",
  monto: "Monto",
  importe: "Importe",
  fecha: "Fecha",
  codigoRegimen: "Régimen",
  fechaPago: "Fecha de pago del cheque",
};

/** «precioPorPasada» → «Precio por pasada», si no está en la lista. */
function nombreDeCampo(clave: string): string {
  if (NOMBRES[clave]) return NOMBRES[clave];
  const palabras = clave
    .replace(/\[\d+\]/g, "")
    .split(".")
    .pop()!
    .replace(/([a-z])([A-Z])/g, "$1 $2")
    .toLowerCase();
  return palabras.charAt(0).toUpperCase() + palabras.slice(1);
}

const REGLAS: [RegExp, (m: RegExpMatchArray) => string][] = [
  [/^Invalid input: expected number, received NaN$/, () => "tiene que ser un número"],
  [/^Too small: expected number to be >=?(-?[\d.]+)$/, (m) => `tiene que ser ${m[1].replace(".", ",")} o más`],
  [/^Too small: expected number to be >(-?[\d.]+)$/, (m) => `tiene que ser mayor a ${m[1].replace(".", ",")}`],
  [/^Too big: expected number to be <=?(-?[\d.]+)$/, (m) => `no puede pasar de ${m[1].replace(".", ",")}`],
  [/^Too small: expected string to have >=1 characters?$/, () => "no puede quedar vacío"],
  [/^Too small: expected string to have >=(\d+) characters?$/, (m) => `tiene que tener al menos ${m[1]} letras`],
  [/^Too big: expected string to have <=(\d+) characters?$/, (m) => `no puede pasar de ${m[1]} letras`],
  [/^Too big: expected array to have <=(\d+) items?$/, (m) => `son demasiados (el máximo es ${m[1]})`],
  [/^Too small: expected array to have >=1 items?$/, () => "falta cargar al menos uno"],
  [/^Invalid UUID$/, () => "no es válido"],
  [/^Invalid input: expected \w+, received \w+$/, () => "falta o no es válido"],
  [/^Invalid (email address|input)$/, () => "no es válido"],
];

/**
 * El mensaje de un campo, traducido si hace falta. `campo` es la clave del
 * error (`errores` del problema); también se lee del texto cuando Go lo
 * antepone («anchoSierraMm: Más de 10 mm…»).
 */
export function traducirMensaje(mensaje: string, campo?: string): string {
  let clave = campo;
  let texto = mensaje.trim();
  const prefijo = texto.match(/^([a-zA-Z][\w.[\]]*): (.+)$/);
  if (prefijo) {
    clave = prefijo[1];
    texto = prefijo[2];
  }
  for (const [patron, armar] of REGLAS) {
    const m = texto.match(patron);
    if (m) return clave && clave !== "form" ? `${nombreDeCampo(clave)}: ${armar(m)}.` : `${armar(m)}.`.replace(/^./, (c) => c.toUpperCase());
  }
  // Ya en castellano: si venía con la clave adelante, se cambia por su nombre.
  return prefijo && clave ? `${nombreDeCampo(clave)}: ${texto}` : mensaje;
}

/*
 * Cuando la API no manda un detalle, el título del problema es el estado HTTP
 * en inglés (Go usa `http.StatusText`): la pantalla decía «Conflict» o
 * «Internal Server Error». Se cambia por qué pasó y qué hacer, según el
 * estado. Y todo mensaje de reserva termina con un paso a seguir: «No se pudo
 * guardar.» solo no le dice a nadie qué hacer después.
 */
const ESTADOS_EN_INGLES =
  /^(Bad Request|Unauthorized|Payment Required|Forbidden|Not Found|Method Not Allowed|Conflict|Gone|Precondition Failed|Request Entity Too Large|Content Too Large|Unprocessable Entity|Locked|Too Many Requests|Internal Server Error|Not Implemented|Bad Gateway|Service Unavailable|Gateway Timeout)$/;

/**
 * La sesión que se cerró con la pantalla abierta (casos sin señal y a la vez,
 * 4): el panel abierto toda la noche y, a la mañana, «Guardar». Go contesta
 * «Tenés que entrar para hacer esto.», que no decía que la sesión se había
 * cerrado, y quien volvía a entrar en esa misma pestaña perdía lo que tenía
 * cargado. Entrando en otra, la cookie nueva sirve acá y lo cargado sigue en
 * pantalla (en los formularios largos, que no se vacían al mandar).
 */
export const SESION_CERRADA =
  "Se cerró la sesión. Entrá de nuevo en otra pestaña y volvé a tocar acá, sin recargar esta.";

/** ¿Es el 401 de una sesión que se cerró (y no otro rechazo con su propio texto)? */
export function esSesionCerrada(estado: number | undefined, detalle: string | undefined): boolean {
  return estado === 401 && (!detalle || detalle === "Tenés que entrar para hacer esto.");
}

const POR_ESTADO: Record<number, string> = {
  401: SESION_CERRADA,
  403: "Tu usuario no tiene permiso para esto. Pedíselo a quien administra el panel.",
  404: "No se encontró: puede que lo hayan borrado. Volvé a la lista y buscalo de nuevo.",
  409: "Alguien lo cambió recién. Recargá la pantalla y probá de nuevo.",
  413: "El archivo es demasiado grande. Probá con uno más chico.",
  429: "Demasiados intentos seguidos. Esperá un minuto y probá de nuevo.",
};

/** Le suma «probá de nuevo» a un mensaje que no dice qué hacer. */
export function conPasoASeguir(texto: string): string {
  if (
    /prob[áa]|intent[áa]|toc[áa]|sub[íi]|solt[áa]|arrastr[áa]|revis[áa]|avis[áa]|volv[ée]|esper[áa]|recarg[áa]|ped[íi]|eleg[íi]|carg[áa]|cambi[áa]|llam[áa]|entr[áa]|abr[íi]|complet[áa]|agreg[áa]|sac[áa]|pon[ée]|us[áa]|ingres[áa]|escrib[íi]|fijate|tiene que|no puede/i.test(
      texto,
    )
  ) {
    return texto;
  }
  const t = texto.trim().replace(/\.*$/, "");
  return `${t}. Probá de nuevo en un momento; si sigue igual, avisale a quien administra el panel.`;
}

/** El título de un problema, en castellano y con qué hacer. */
export function tituloDelProblema(titulo: string | undefined, estado: number | undefined, porDefecto: string): string {
  if (titulo && !ESTADOS_EN_INGLES.test(titulo.trim())) return titulo;
  return (estado && POR_ESTADO[estado]) || conPasoASeguir(porDefecto);
}
