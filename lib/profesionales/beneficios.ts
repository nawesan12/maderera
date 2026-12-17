/**
 * Lo que la página de profesionales promete, según el interruptor de la
 * tienda (hallazgo 28 del comité, 18/11/2026). Sin «Documentación técnica»
 * desde el 8/12/2026 (la clienta).
 *
 * Con la tienda apagada nadie ve precios, ni de público ni de lista: «Precios
 * de gremio» era una promesa que el sitio no podía cumplir. Se muestra lo que
 * sí funciona, y el presupuesto va a WhatsApp con el pedido ya escrito.
 *
 * **El presupuesto va sin plazo** con la tienda apagada: «en 24 h» era una
 * promesa a nombre de la clienta que nadie confirmó, y apagada pasa a ser la
 * oferta principal de la página. Con la tienda encendida queda como estaba.
 *
 * Los íconos los pone la página (`clave`): esto se prueba sin React.
 */
export interface Beneficio {
  clave: "precios" | "cuenta" | "presupuesto";
  titulo: string;
  detalle: string;
  /** A dónde lleva la tarjeta: hoy solo el presupuesto, a WhatsApp. */
  aWhatsapp?: boolean;
}

/** El texto con el que se abre WhatsApp desde «Presupuesto por WhatsApp». */
export const TEXTO_PRESUPUESTO_PROFESIONAL =
  "Hola! Soy profesional y quería pedir presupuesto para una obra. Les paso la lista:";

export function beneficiosDelProfesional(tiendaActiva: boolean): Beneficio[] {
  if (tiendaActiva) {
    return [
      { clave: "precios", titulo: "Precios de gremio", detalle: "Tu propia lista de precios." },
      { clave: "cuenta", titulo: "Cuenta corriente", detalle: "Comprás ahora y pagás después." },
      { clave: "presupuesto", titulo: "Presupuesto en 24 h", detalle: "Mandás la lista de la obra y te contestamos." },
    ];
  }
  return [
    {
      clave: "presupuesto",
      titulo: "Presupuesto por WhatsApp",
      detalle: "Mandás la lista de la obra y te la cotizamos.",
      aWhatsapp: true,
    },
    { clave: "cuenta", titulo: "Cuenta corriente", detalle: "Comprás ahora y pagás después." },
  ];
}

/** La bajada del encabezado, con la misma regla. */
export function bajadaDelProfesional(tiendaActiva: boolean): string {
  return tiendaActiva
    ? "Precios de gremio, cuenta corriente y presupuestos para la obra."
    : "Cuenta corriente y presupuestos para la obra.";
}

/**
 * El bloque de profesionales de la portada, con la misma regla (corrección
 * de T5). La portada es la página más vista: si ahí seguía «Precios de
 * gremio», el profesional se anotaba por una promesa que /profesionales ya no
 * hacía.
 */
export function bannerDelProfesional(tiendaActiva: boolean): { titulo: string; bajada: string } {
  return tiendaActiva
    ? { titulo: "Tu propia lista de precios", bajada: "Precios de gremio y cuenta corriente." }
    : { titulo: "Cuenta corriente para tu obra", bajada: bajadaDelProfesional(false) };
}

/**
 * Lo que dice el asistente de la cuenta profesional, en el guion y en la
 * respuesta escrita a mano.
 *
 * Neutro a propósito: el guion es una constante y no sabe si la tienda está
 * prendida, así que dice solo lo que vale en los dos casos. Los «descuentos por
 * cantidad» salieron porque la maderera no trabaja así (ver BannerProfesionales
 * en la portada).
 */
export const CUENTA_PROFESIONAL_EN_EL_ASISTENTE =
  "Si trabajás del rubro —carpintería, construcción, arquitectura— podés pedir la cuenta profesional: cuenta corriente y presupuestos para la obra. Se pide desde el portal y lo aprobamos nosotros.";

/**
 * «Beneficios de crear tu cuenta mayorista», la lista con tildes que pidió la
 * clienta (28/11/2026) en lugar de las tarjetas.
 *
 * La lista de precios va **solo si se cumple**: con la tienda prendida, o con
 * la regla «precios para profesionales sin tienda» en sí (`/admin/reglas`).
 * Apagadas las dos, el profesional aprobado no ve ningún precio, y prometerlo
 * es la promesa que el hallazgo 28 sacó.
 */
export function beneficiosDeLaCuenta(
  conPrecios: boolean,
  // Los textos editables de /profesionales (profesionales.beneficios.*); la
  // regla de cuándo va la lista sigue siendo esta.
  textos: { precios: string; cuenta: string; eventos: string } = {
    precios: "Listas de precios mayoristas vigentes",
    cuenta: "Cuenta corriente",
    eventos: "Eventos exclusivos",
  },
): string[] {
  return [...(conPrecios ? [textos.precios] : []), textos.cuenta, textos.eventos].filter(Boolean);
}
