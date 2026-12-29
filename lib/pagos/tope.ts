/**
 * Lo más que el cliente puede informar que transfirió para un pedido, desde
 * el portal: el doble de lo que falta o lo que falta más $ 500.000, lo que
 * sea menor. Es el espejo de `pagos.TopeDeLoInformado` en Go
 * (backend/internal/pagos/acciones.go), que es el que manda: esto es para
 * avisarlo antes de subir el archivo. Lo que pasa lo carga la casa, por
 * WhatsApp (revisión de seguridad del 29/12: el cliente elegía el monto sin
 * tope y lo de más le quedaba a favor).
 */
export const DE_MAS_QUE_SE_INFORMA = 500_000;

export function topeDeLoInformado(falta: number): number {
  return Math.round(Math.min(falta * 2, falta + DE_MAS_QUE_SE_INFORMA) * 100) / 100;
}
