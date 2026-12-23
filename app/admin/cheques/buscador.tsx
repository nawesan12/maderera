"use client";

import {
  CampoDeBusqueda,
  useFiltrosDeLista,
} from "@/components/admin/filtros-de-lista";
import { mesCorrido } from "@/components/admin/selector-de-mes";
import { nombreDelMes } from "@/lib/mes";

/**
 * Buscar un cheque en toda la cartera, y mirarla por mes de pago.
 *
 * La pantalla abre con lo que mueve plata ahora; un cheque de hace ocho meses
 * ya acreditado no está cargado, así que el buscador no filtra lo que se ve:
 * le pregunta a la base (número, banco, librador, cliente, proveedor o
 * recibo). El mes es el de la fecha de pago, que es como los mira el
 * contador; con un mes elegido, el CSV baja ese mes.
 */
export function BuscadorCheques({
  busquedaActual,
  mesActual,
}: {
  busquedaActual: string;
  mesActual: string;
}) {
  const { texto, setTexto, actualizar, pendiente } = useFiltrosDeLista({
    ruta: "/admin/cheques",
    busquedaActual,
    paginas: ["pagina", "quietos"],
  });
  // El mes corriente en Argentina, y los dos años anteriores.
  const hoy = new Intl.DateTimeFormat("en-CA", {
    timeZone: "America/Argentina/Buenos_Aires",
    year: "numeric",
    month: "2-digit",
  })
    .format(new Date())
    .slice(0, 7);
  const meses = Array.from({ length: 24 }, (_, i) => mesCorrido(hoy, -i));
  // Los diferidos llegan a 360 días: el mes que viene también se mira.
  meses.unshift(mesCorrido(hoy, 1));
  if (mesActual && !meses.includes(mesActual)) meses.push(mesActual);

  return (
    <div className="flex flex-wrap items-center gap-3" aria-busy={pendiente}>
      <CampoDeBusqueda
        className="max-w-xl"
        valor={texto}
        alEscribir={setTexto}
        placeholder="Número, banco, librador, cliente…"
        etiqueta="Buscar cheques"
      />
      <label className="w-full sm:w-auto">
        <span className="sr-only">Mes de pago</span>
        <select
          value={mesActual}
          onChange={(e) => actualizar({ mes: e.target.value })}
          className="h-11 w-full rounded-lg border border-linea bg-card px-3 text-base outline-none transition-colors focus:border-accion/50 sm:w-auto"
        >
          <option value="">Todos los meses</option>
          {meses.map((m) => (
            <option key={m} value={m}>
              Se pagan en {nombreDelMes(m)}
            </option>
          ))}
        </select>
      </label>
    </div>
  );
}
