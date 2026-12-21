"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ChevronDown } from "lucide-react";
import type { RolStaff } from "@/lib/roles";
import { pestanasPara } from "./secciones";

/**
 * Las pantallas hermanas de la sección, arriba de todo: el menú lateral tiene
 * once entradas y adentro de «Cobrar y facturar» se pasa de Cobranzas a Caja
 * desde acá (menú corto, 30/11/2026).
 *
 * Solo en la pantalla de lista, no en la ficha de un pedido, y con más de una
 * pestaña. Se parten en renglones en vez de correrse de costado: en el panel
 * no hay scroll horizontal (ver «El panel en el celular»).
 */
export function PestanasDeSeccion({ rol }: { rol: RolStaff | null }) {
  const ruta = usePathname();
  const pestanas = pestanasPara(rol, ruta);
  if (pestanas.length === 0) return null;
  const pildoras = pestanas.map((p) => (
    <Link
      key={p.href}
      href={p.href}
      aria-current={p.activa ? "page" : undefined}
      // Las que no están elegidas también tienen que verse tocables: en
      // oscuro, `bg-card` sobre el fondo del panel no se distinguía y las
      // pestañas parecían texto suelto.
      className={`inline-flex min-h-11 items-center rounded-full px-4 text-base transition-colors ${
        p.activa
          ? "bg-foreground font-semibold text-background"
          : "bg-card font-medium text-foreground shadow-[var(--relieve-suave)] hover:bg-hundida dark:bg-white/[0.09] dark:hover:bg-white/[0.14]"
      }`}
    >
      {p.label}
    </Link>
  ));
  /*
   * En el teléfono, con muchas hermanas (Stock y productos tiene diez), las
   * píldoras ocupaban cinco renglones y la pantalla empezaba recién abajo
   * («¿dónde está lo que toqué?», objeciones de la dueña, 21/12). Ahí van
   * plegadas detrás de la que está abierta; se despliegan con un toque.
   * La `key` las vuelve a plegar al cambiar de pantalla.
   */
  const actual = pestanas.find((p) => p.activa);
  if (pestanas.length > 4 && actual) {
    return (
      <nav aria-label="Pantallas de esta sección" className="mb-6">
        <details key={ruta} className="group sm:hidden">
          <summary className="inline-flex min-h-11 cursor-pointer list-none items-center gap-2 rounded-full bg-card px-4 text-base font-semibold shadow-[var(--relieve-suave)] dark:bg-white/[0.09] [&::-webkit-details-marker]:hidden">
            {actual.label}
            <span className="text-texto-2 font-normal">· {pestanas.length - 1} más</span>
            <ChevronDown className="h-4 w-4 text-texto-2 transition-transform group-open:rotate-180" aria-hidden />
          </summary>
          <div className="mt-3 flex flex-wrap gap-2">{pildoras}</div>
        </details>
        <div className="hidden flex-wrap gap-2 sm:flex">{pildoras}</div>
      </nav>
    );
  }
  return (
    <nav aria-label="Pantallas de esta sección" className="mb-6 flex flex-wrap gap-2">
      {pildoras}
    </nav>
  );
}
