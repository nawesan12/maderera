import { AVISOS } from "./avisos";
import { PAGINA_ACCESO } from "./acceso";
import { PAGINA_ASISTENTE } from "./asistente";
import { PAGINA_BAJA } from "./varios";
import { PAGINA_CARRITO } from "./carrito";
import { PAGINAS_DEL_CATALOGO } from "./catalogo";
import { PAGINA_COMPRA, PAGINA_CUENTA } from "./compra";
import { MENU, NEGOCIO, PIE } from "./general";
import { PORTADA } from "./portada";
import { PAGINAS_DE_CONTENIDO } from "./paginas";
import type { CampoEditable, PaginaEditable } from "./tipos";

/**
 * Todo lo editable del sitio, por página y sección, en el orden en que lo
 * muestra el panel (Tienda y contenido › Textos y fotos del sitio). Cada
 * página tiene su archivo en esta carpeta.
 */
export const PAGINAS_EDITABLES: PaginaEditable[] = [
  PORTADA,
  ...PAGINAS_DEL_CATALOGO,
  PAGINA_CARRITO,
  PAGINA_COMPRA,
  PAGINA_CUENTA,
  PAGINA_ACCESO,
  ...PAGINAS_DE_CONTENIDO,
  MENU,
  PIE,
  NEGOCIO,
  AVISOS,
  PAGINA_ASISTENTE,
  PAGINA_BAJA,
];

/** Cada campo por su clave. */
export const CAMPOS: ReadonlyMap<string, CampoEditable> = new Map(
  PAGINAS_EDITABLES.flatMap((p) => p.secciones.flatMap((s) => s.campos.map((c) => [c.clave, c] as const))),
);
