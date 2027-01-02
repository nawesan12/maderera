"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { ArrowLeft } from "lucide-react";

/**
 * «Volver al pedido», cuando la firma se abrió desde el panel (`?volver=`).
 *
 * Va en la pizarra recién firmada y en la constancia: al firmar, la página se
 * vuelve a armar en el servidor por la rama firmada y la pizarra, que era la
 * que tenía el enlace, desaparecía (mes simulado, H225). Solo una ruta del
 * panel, nunca una dirección de afuera.
 */
export function VolverAlPedido() {
  const volver = useSearchParams().get("volver");
  // También la ficha del corte: la reposición sin cargo se firma desde ahí
  // (H321). Y la gira del camión: el chofer firmaba y quedaba en la
  // constancia sin botón para ir a la parada siguiente (la jornada del
  // depósito, 27/12). Y la pantalla de Reparto, que manda a firmar con
  // `?volver=/admin/reparto` y quedaba sin botón (recorrido del 2/1/2027).
  const volverA =
    volver &&
    (volver === "/admin/reparto" || /^\/admin\/(pedidos|cortes|reparto\/viaje)\/[0-9a-f-]{36}$/.test(volver))
      ? volver
      : null;
  if (!volverA) return null;
  const texto = volverA.startsWith("/admin/cortes/")
    ? "Volver al corte"
    : volverA === "/admin/reparto"
      ? "Volver al reparto"
      : volverA.startsWith("/admin/reparto/")
        ? "Volver a la gira"
        : "Volver al pedido";
  return (
    <Link
      href={volverA}
      className="boton-accion mt-5 inline-flex h-12 w-full items-center justify-center gap-2 rounded-lg text-base font-medium"
    >
      <ArrowLeft className="h-5 w-5" aria-hidden="true" />
      {texto}
    </Link>
  );
}
