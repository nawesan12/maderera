import { readdirSync, readFileSync, statSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

/**
 * Cada pantalla del panel y de Mi cuenta espera la sesión y los datos de
 * quien pide, y Next 16.4 valida la navegación de una pantalla a otra
 * página por página: el `instant = false` del layout no alcanza a sus
 * páginas (cierre del 17/12/2026, ver app/admin/layout.tsx). Una página
 * nueva sin su `instant` vuelve a tirar «encountered uncached data» en la
 * consola de `next dev`.
 */
function paginas(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = path.join(dir, n);
    if (statSync(p).isDirectory()) return paginas(p);
    return n === "page.tsx" ? [p] : [];
  });
}

/** Las que no leen nada antes de dibujar (o redirigen sin leer). */
const SIN_ESPERA = new Set([
  "app/admin/page.tsx",
  "app/admin/compras/page.tsx",
  "app/admin/[...resto]/page.tsx",
]);

describe("las páginas del panel y de Mi cuenta", () => {
  it("declaran `instant = false`", () => {
    const faltan = [...paginas("app/admin"), ...paginas("app/(public)/mi-cuenta")]
      .filter((p) => !SIN_ESPERA.has(p))
      .filter((p) => !/^export const instant = false;$/m.test(readFileSync(p, "utf8")));
    expect(faltan).toEqual([]);
  });
});
