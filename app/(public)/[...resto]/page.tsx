import type { Metadata } from "next";
import { notFound } from "next/navigation";

// El de `not-found.tsx` sale en el HTML; este es el que queda en la pestaña
// cuando el navegador termina de armar la página.
export const metadata: Metadata = { title: "Página no encontrada" };

/**
 * Una dirección del sitio que no existe (/melaminas, un enlace mal copiado):
 * la 404 del sitio, con el menú, el buscador y el pie, y no la de raíz, que
 * es un callejón con un solo botón. Es la 404 más común —la que se tipea o
 * llega de un enlace viejo—, y también la que abre el panel para previsualizar
 * los textos de «Página no encontrada» (`/no-existe`): sin esto se editaban y
 * no se veían en ningún lado. Las rutas que existen ganan siempre a esta,
 * como en `app/admin/[...resto]`.
 */
export default function NoExisteEnElSitio() {
  notFound();
}
