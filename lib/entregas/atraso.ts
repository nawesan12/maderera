import { hoyEnArgentina } from "@/lib/formato";
import { nombreDeSaludo } from "@/lib/whatsapp/saludo";

/**
 * Un pedido atrasado: sin entregar ni cancelar, con el día comprometido
 * (`entregarEl`, AAAA-MM-DD) ya pasado en hora argentina. El mismo criterio
 * que cuenta «pedidos atrasados» en el inicio (`otrosPendientes` en
 * backend/internal/reportes/inicio.go), para que el número del inicio y el
 * filtro del tablero digan lo mismo.
 */
export function estaAtrasado(
  pedido: { estado: string; entregarEl: string | null },
  hoy: string = hoyEnArgentina(),
): boolean {
  return pedido.entregarEl != null && pedido.entregarEl < hoy && !["entregado", "cancelado"].includes(pedido.estado);
}

/** «24/12» de «2026-12-24». */
export function diaCortoDeEntrega(entregarEl: string): string {
  const [, mes, dia] = entregarEl.split("-");
  return `${Number(dia)}/${Number(mes)}`;
}

/**
 * Lo que se le escribe al cliente cuando su pedido viene con demora: corto,
 * con el número para que lo encuentre, y sin prometer otra fecha (la
 * cambia quien atiende, en el pedido, cuando la sabe).
 */
export function mensajeDeDemora(cliente: string, numero: string, retiro: boolean): string {
  const nombre = nombreDeSaludo(cliente);
  return `Hola${nombre ? ` ${nombre}` : ""}, te escribimos de Maderera Juan B. Justo. Tu pedido ${numero} viene con demora y todavía no está ${
    retiro ? "listo para retirar" : "en camino"
  }. Te avisamos apenas esté. Disculpá la espera.`;
}
