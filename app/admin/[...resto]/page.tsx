import { notFound } from "next/navigation";

/**
 * Una dirección del panel que no existe (/admin/zzz): la 404 del panel, con
 * el menú y «Volver al panel», y no la del sitio con «Ir al sitio» (manual,
 * 28/11/2026). Las rutas que existen ganan siempre a esta.
 */
export default function NoExisteEnElPanel() {
  notFound();
}
