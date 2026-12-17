import { describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));
const { manualPara } = await import("@/lib/manual");
const { menu, secciones } = await import("@/components/admin/secciones");

/**
 * Cada pantalla a la que lleva el menú tiene su página en el manual (panel
 * sin objeciones, 17/12/2026): Configuración, Catálogo Moldava y Textos y
 * fotos del sitio estaban en el menú y el manual no las nombraba.
 */
describe("el manual cubre el menú", async () => {
  const paginas = (await manualPara(null)).flatMap((s) => s.paginas);
  const rutas = new Set(paginas.filter((p) => p.tipo === "pantalla").map((p) => p.ruta));

  it("cada pantalla del menú tiene su página", () => {
    const delMenu = new Set([
      ...menu.flatMap((g) => g.hrefs),
      ...secciones.flatMap((s) => s.items.map((i) => i.href)),
    ]);
    const faltan = [...delMenu].filter((href) => !rutas.has(href));
    expect(faltan).toEqual([]);
  });
});
