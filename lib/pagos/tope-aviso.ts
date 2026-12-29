import { formatearPrecio, importeDelCampo } from "@/lib/formato";
import { rellenar } from "@/lib/sitio/editables/rellenar";
import { topeDeLoInformado } from "@/lib/pagos/tope";

/** Lo que el portal muestra cuando el cliente informa más que el tope. */
export interface FueraDelTope {
  /** «Si transferiste más de $ X, avisanos por WhatsApp…» (`pago.tope`). */
  aviso: string;
  /** El wa.me con el mensaje escrito (`pago.tope-mensaje`), si hay número. */
  enlace: string | null;
}

/**
 * Si lo escrito en «¿Cuánto transferiste?» pasa el tope, el aviso y el
 * enlace para avisar por WhatsApp; si no, null. El aviso solo decía
 * «avisanos por WhatsApp» y el botón quedaba lejos, debajo del formulario
 * (o no estaba): el cliente tenía que encontrarlo solo (recorrido del 29/12).
 */
export function fueraDelTope(
  escrito: string,
  falta: number,
  {
    numero,
    whatsapp,
    textos,
  }: { numero: string; whatsapp: string | null; textos: { tope: string; topeMensaje: string } },
): FueraDelTope | null {
  const tope = topeDeLoInformado(falta);
  const informado = importeDelCampo(escrito);
  if (!(informado > tope + 0.005)) return null;
  // Con espacio común: el duro de formatearPrecio llega a WhatsApp como «%C2%A0».
  const mensaje = rellenar(textos.topeMensaje, { monto: formatearPrecio(informado).replace(/\u00a0/g, " "), numero });
  return {
    aviso: rellenar(textos.tope, { monto: formatearPrecio(tope) }),
    enlace: whatsapp ? `https://wa.me/${whatsapp}?text=${encodeURIComponent(mensaje)}` : null,
  };
}
