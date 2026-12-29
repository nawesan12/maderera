/**
 * El mensaje que una pantalla deja escrito para una charla de la bandeja
 * («Avisarle por WhatsApp» de Cobranzas, al acreditar el comprobante que
 * llegó por acá).
 *
 * Viaja por sessionStorage, con clave por charla, y se lee una sola vez
 * (revisión de seguridad del 29/12). Antes iba en la dirección
 * (`?texto=`): cualquiera que le mandara un enlace al personal le dejaba
 * escrito un mensaje en la charla, listo para tocar «Enviar».
 */
const MAX = 4096;
const clave = (conversacion: string) => `whatsapp:borrador:${conversacion}`;

export function dejarBorrador(conversacion: string, texto: string): void {
  try {
    sessionStorage.setItem(clave(conversacion), texto.slice(0, MAX));
  } catch {
    // Sin almacenamiento (ventana privada, bloqueado): la charla abre vacía.
  }
}

/** Lo que quedó escrito para la charla, y lo borra: una sola lectura. */
export function tomarBorrador(conversacion: string): string {
  try {
    const k = clave(conversacion);
    const texto = sessionStorage.getItem(k);
    sessionStorage.removeItem(k);
    return (texto ?? "").slice(0, MAX);
  } catch {
    return "";
  }
}
