import { PAGINAS_EDITABLES } from "./index";
import { tipoDe } from "./tipos";

/**
 * Dónde está un texto del sitio, como lo dice la pantalla de Textos y fotos:
 * «Portada › Banda de abajo › Título».
 */
const DONDE: ReadonlyMap<string, string> = new Map(
  PAGINAS_EDITABLES.flatMap((p) =>
    p.secciones.flatMap((s) => s.campos.map((c) => [c.clave, `${p.titulo} › ${s.titulo} › ${c.etiqueta}`] as const)),
  ),
);

/**
 * La bitácora anota los cambios del sitio con la clave del campo («Sitio:
 * contacto.atajos.corte.enlace», «Sitio: foto de moldava.proceso.imagen»),
 * que es como lo guarda Go. En pantalla se lee dónde está (panel sin
 * objeciones, 17/12/2026); una clave que ya no existe queda como vino.
 */
export function textoDelSitioLegible(descripcion: string): string {
  const m = descripcion.match(/^Sitio: (foto de )?([a-z0-9_.-]+)$/i);
  if (!m) return descripcion;
  const donde = DONDE.get(m[2]);
  if (!donde) return descripcion;
  // Sacar una foto se guarda como texto vacío: sin «foto de» en la clave,
  // pero la clave dice que es una foto (objeciones de la dueña, 21/12).
  const esFoto = m[1] || tipoDe(m[2]) === "imagen";
  return esFoto ? `Cambió una foto del sitio: ${donde}` : `Cambió un texto del sitio: ${donde}`;
}
