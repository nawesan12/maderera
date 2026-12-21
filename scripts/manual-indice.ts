/**
 * Escribe lib/manual-indice.ts: para quién es cada pregunta del manual
 * (docs/MANUAL), sin leer el disco, para que el Proxy conteste un 404 de
 * verdad a la que no existe o es de otro puesto. tests/manual.test.ts
 * revisa que esté al día.
 *
 *   npx tsx scripts/manual-indice.ts
 */
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";

const carpeta = path.join(process.cwd(), "docs", "MANUAL");
const filas: string[] = [];
// La pantalla del manual de cada dirección del panel (casos, 69): el botón
// de ayuda del encabezado abre la de la pantalla en la que se está.
const rutas: string[] = [];
for (const seccion of readdirSync(carpeta, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name).sort()) {
  for (const archivo of readdirSync(path.join(carpeta, seccion)).filter((a) => a.endsWith(".md")).sort()) {
    const slug = archivo.replace(/^\d+-/, "").replace(/\.md$/, "");
    const texto = readFileSync(path.join(carpeta, seccion, archivo), "utf8");
    const para = texto.match(/^para:\s*(.+)$/m)?.[1];
    const ruta = texto.match(/^ruta:\s*(\S+)\s*$/m)?.[1];
    if (ruta && /^pantalla:/m.test(texto)) rutas.push(`  ${JSON.stringify(ruta)}: ${JSON.stringify(slug)},`);
    const roles = para ? para.split(",").map((r) => r.trim()).filter(Boolean) : null;
    filas.push(`  ${JSON.stringify(slug)}: ${roles ? JSON.stringify(roles) : "null"},`);
  }
}
writeFileSync(
  path.join(process.cwd(), "lib", "manual-indice.ts"),
  `import type { RolStaff } from "@/lib/roles";

/**
 * Para quién es cada pregunta del manual (la cabecera \`para:\`), sin leer el
 * disco: lo usa el Proxy para contestar un 404 de verdad. Lo escribe
 * scripts/manual-indice.ts; no se edita a mano.
 */
export const PARA_DE_CADA_PREGUNTA: Record<string, readonly RolStaff[] | null> = {
${filas.join("\n")}
};

/** Si ese puesto abre esa pregunta. El admin las abre todas. */
export function preguntaVisible(slug: string, rol: RolStaff | null): boolean {
  if (!Object.hasOwn(PARA_DE_CADA_PREGUNTA, slug)) return false;
  const para = PARA_DE_CADA_PREGUNTA[slug];
  return para === null || rol === "admin" || (rol !== null && para.includes(rol));
}
`,
);
writeFileSync(
  path.join(process.cwd(), "lib", "manual-rutas.ts"),
  `/**
 * La pantalla del manual de cada dirección del panel (la cabecera \`ruta:\`
 * de docs/MANUAL/00-pantallas), para el botón de ayuda del encabezado
 * (components/admin/boton-ayuda.tsx). Lo escribe scripts/manual-indice.ts;
 * no se edita a mano.
 */
export const PANTALLA_DE_CADA_RUTA: Record<string, string> = {
${rutas.sort().join("\n")}
};

/** La pantalla del manual de una dirección: la de la ruta más larga que la contiene. */
export function pantallaDelManual(ruta: string): string | null {
  let mejor: string | null = null;
  for (const r of Object.keys(PANTALLA_DE_CADA_RUTA)) {
    const contiene = r === "/admin" ? ruta === "/admin" : ruta === r || ruta.startsWith(r + "/");
    if (contiene && (!mejor || r.length > mejor.length)) mejor = r;
  }
  return mejor ? PANTALLA_DE_CADA_RUTA[mejor] : null;
}
`,
);
console.log(`${filas.length} preguntas, ${rutas.length} pantallas con dirección`);
