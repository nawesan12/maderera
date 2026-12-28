/**
 * Enter pasa al campo siguiente.
 *
 * Lo pidió la clienta: «manejar todo con el teclado, cosa de pasar por los
 * inputs con el enter». En una pantalla de carga —un gasto, una factura, un
 * despiece— la mano no debería salir del teclado: Tab existe, pero nadie lo usa
 * cuando viene de un sistema donde Enter avanzaba, y menos con gente esperando
 * del otro lado del mostrador.
 *
 * Acá vive la decisión, que es lo que se puede probar sin un navegador: **qué
 * campos avanzan con Enter y cuál es el siguiente**. El enganche con el DOM está
 * en `components/admin/enter-avanza.tsx`.
 */

/**
 * Los campos por los que Enter pasa de largo.
 *
 * - En un `textarea`, Enter escribe un renglón. Es el único lugar donde la
 *   tecla ya significa otra cosa y esa otra cosa es irremplazable.
 * - En un botón, Enter lo aprieta.
 * - En una casilla o un radio, Enter envía el formulario —comportamiento del
 *   navegador— y eso es lo que espera quien ya marcó lo que tenía que marcar.
 * - En un `select`, Enter elige la opción.
 */
const TIPOS_QUE_NO_AVANZAN = new Set([
  "submit",
  "button",
  "reset",
  "checkbox",
  "radio",
  "file",
  "image",
]);

export function avanzaConEnter(campo: {
  etiqueta: string;
  tipo?: string | null;
  /** `data-enter="enviar"` deja el Enter como estaba en ese campo. */
  comportamiento?: string | null;
}): boolean {
  if (campo.comportamiento === "enviar") return false;

  const etiqueta = campo.etiqueta.toLowerCase();

  if (etiqueta !== "input") return false;

  return !TIPOS_QUE_NO_AVANZAN.has((campo.tipo ?? "text").toLowerCase());
}

/**
 * Cuál es el campo siguiente.
 *
 * Devuelve `null` en el último a propósito: ahí Enter tiene que enviar el
 * formulario, que es lo que quien carga espera después del último dato. Un
 * avance circular —volver al primero— dejaría el formulario sin forma de
 * enviarse con el teclado.
 */
export function siguienteCampo<T>(campos: T[], actual: T): T | null {
  const i = campos.indexOf(actual);
  if (i === -1) return null;
  return campos[i + 1] ?? null;
}

/**
 * Qué hace Enter en un buscador que elige de una lista traída del servidor
 * (el del cliente, `components/admin/elegir-cliente.tsx`).
 *
 * Quien viene de ISIS escribe «gomez» y aprieta Enter enseguida, antes de
 * que lleguen los resultados. Si la tecla seguía de largo, el avance del
 * panel la tomaba y el foco caía en el campo siguiente sin cliente elegido,
 * con el botón deshabilitado y nada que dijera por qué.
 *
 * - `elegir`: hay un resultado marcado, se elige ese.
 * - `al-llegar`: todavía se está buscando; se elige el primero cuando lleguen.
 * - `quedarse`: hay texto pero nada que elegir (ninguno, falló o es muy
 *   corto): la tecla no hace nada, el foco no se va.
 * - `seguir`: el campo está vacío; Enter avanza como en cualquier otro (el
 *   cliente puede ser opcional).
 */
export type EnterEnBuscador = "elegir" | "al-llegar" | "quedarse" | "seguir";

export function enterEnBuscador(estado: {
  texto: string;
  buscando: boolean;
  hayMarcado: boolean;
}): EnterEnBuscador {
  if (estado.hayMarcado) return "elegir";
  if (estado.buscando) return "al-llegar";
  return estado.texto.trim() ? "quedarse" : "seguir";
}

/**
 * Ctrl + Enter (Cmd + Enter en Mac) hace lo principal, como en el mostrador.
 *
 * En el mostrador cobra desde cualquier campo; en el panel no hacía nada,
 * salvo en un par de pantallas que lo tenían por su cuenta (el traslado, la
 * cuenta del cliente). Ahora envía el formulario donde está el foco, también
 * desde un `textarea`, donde Enter solo escribe un renglón.
 *
 * Con Alt o Mayús encima no: en el mostrador son las teclas de la media placa,
 * y la misma mano no puede aprender dos cosas para la misma tecla. Si un campo
 * ya usó la tecla (`defaultPrevented`), es de él.
 */
export function enviaConCtrlEnter(tecla: {
  key: string;
  ctrlKey: boolean;
  metaKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
  defaultPrevented: boolean;
}): boolean {
  return (
    tecla.key === "Enter" &&
    (tecla.ctrlKey || tecla.metaKey) &&
    !tecla.altKey &&
    !tecla.shiftKey &&
    !tecla.defaultPrevented
  );
}
