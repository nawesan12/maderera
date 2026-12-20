"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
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
  return (
    <nav aria-label="Pantallas de esta sección" className="mb-6 flex flex-wrap gap-2">
      {pestanas.map((p) => (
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
      ))}
    </nav>
  );
}
