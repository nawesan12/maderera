import { cva } from "class-variance-authority";
import { cn } from "@/lib/utils";

/**
 * Las clases de un botón del panel, del mostrador, del taller y del portal.
 *
 * Existe porque el panel creció pantalla por pantalla y cada una escribía su
 * botón a mano (consistencia visual, 28/12/2026): el mismo «Guardar» naranja
 * salía de 36, 40, 44 o 48 px, con esquinas de 6, 8 o 12, en peso medio o
 * seminegrita, y al pasar el mouse se oscurecía con tres colores distintos
 * (`brand-orange-dark`, `accion-hover`, una opacidad) o con ninguno. Eran 300
 * renglones de clases repetidas que se iban separando.
 *
 * Son clases y no un componente porque el mismo aspecto lo llevan un
 * `<button>`, un `<Link>` y un `<a>` de descarga. El relieve (inflado el
 * principal, leve el secundario) no vive acá: lo pone `globals.css` por
 * `.bg-accion` / `.bg-destructive` y por `.border` + la altura, así que un
 * botón hecho con esta función se infla solo.
 *
 * - **principal**: la acción de la pantalla o del diálogo. Una por lugar.
 * - **secundario**: las demás acciones, con relieve leve y sin color.
 * - **peligro**: lo que no tiene vuelta (anular, borrar), lleno de rojo.
 * - **fantasma**: una acción menor dentro de un renglón, sin superficie.
 *
 * Tamaños: `chico` (36) dentro de un renglón, `normal` (40) el de siempre,
 * `grande` (44) el que cierra un formulario o un diálogo, `enorme` (56) el
 * del mostrador. En el teléfono y en pantallas táctiles todo sube a 44 por la
 * regla de `globals.css`; el taller, a 56.
 *
 * `extra` es para la ubicación (`w-full`, `mt-3`, `flex-1`), no para cambiar
 * el aspecto: si un botón necesita otro color, es otro tono y va acá.
 */
const variantes = cva(
  "inline-flex shrink-0 items-center justify-center gap-2 rounded-lg transition-colors disabled:pointer-events-none disabled:opacity-50 [&_svg]:shrink-0",
  {
    variants: {
      tono: {
        principal: "bg-accion font-semibold text-white hover:bg-accion-hover",
        secundario: "border border-linea bg-card font-medium hover:bg-muted",
        peligro: "bg-destructive font-semibold text-white hover:bg-destructive/90",
        fantasma: "font-medium text-texto-2 hover:bg-muted hover:text-foreground",
      },
      tamano: {
        chico: "h-9 px-3 text-sm",
        normal: "h-10 px-4 text-base",
        grande: "h-11 px-4 text-base",
        enorme: "h-14 rounded-xl px-6 text-lg font-bold",
      },
    },
    defaultVariants: { tono: "principal", tamano: "normal" },
  },
);

export type TonoDeBoton = "principal" | "secundario" | "peligro" | "fantasma";
export type TamanoDeBoton = "chico" | "normal" | "grande" | "enorme";

export function boton(
  { tono = "principal", tamano = "normal" }: { tono?: TonoDeBoton; tamano?: TamanoDeBoton } = {},
  extra?: string,
): string {
  return cn(variantes({ tono, tamano }), extra);
}
