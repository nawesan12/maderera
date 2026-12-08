/**
 * Antes escondía el WhatsApp flotante mientras esta zona estaba a la vista
 * (la ficha del producto, el catálogo, el pedido, profesionales). Desde el
 * 8/12/2026 el flotante va en todas las páginas, como pidió la clienta, así
 * que solo queda la envoltura: las páginas la siguen usando como contenedor.
 */
export function ZonaSinFlotante({
  className,
  children,
}: {
  className?: string;
  /** Ya no cambia nada: el flotante no se esconde en ningún lado. */
  soloEnCelular?: boolean;
  children: React.ReactNode;
}) {
  return <div className={className}>{children}</div>;
}
