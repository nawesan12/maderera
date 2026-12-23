"use client";

import {
  CampoDeBusqueda,
  useFiltrosDeLista,
} from "@/components/admin/filtros-de-lista";

/**
 * Buscar una medida en la reposición. La pantalla trae «Para comprar» de a
 * páginas y solo los 40 que más se venden: la búsqueda la hace Go sobre todo
 * el catálogo, así que encuentra también lo que no está a la vista (y lo que
 * no se vendió, que sale debajo).
 */
export function BuscadorReposicion({ busquedaActual }: { busquedaActual: string }) {
  const { texto, setTexto } = useFiltrosDeLista({
    ruta: "/admin/reportes/reposicion",
    busquedaActual,
  });
  return (
    <CampoDeBusqueda
      className="max-w-xl"
      valor={texto}
      alEscribir={setTexto}
      placeholder="Producto, medida o código"
      etiqueta="Buscar en la reposición"
    />
  );
}
