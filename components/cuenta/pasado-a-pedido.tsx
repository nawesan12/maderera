
import { pastilla } from "@/components/admin/etiqueta-estado";/**
 * El estado de un presupuesto que ya se pasó a pedido. Decía «Aceptado»
 * aunque lo hubiera pasado el vendedor sin respuesta del cliente (mes
 * simulado, M3S1-045). La misma familia que «Aceptado».
 */
export function PasadoAPedido() {
  return (
    <span className={pastilla("ok")}>
      Pasado a pedido
    </span>
  );
}
