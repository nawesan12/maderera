import { readdirSync, readFileSync, statSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { CAMPOS, PAGINAS_EDITABLES } from "@/lib/sitio/editables";
import { tipoDe } from "@/lib/sitio/editables/tipos";

/** Los archivos del sitio público y sus componentes. */
function archivos(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = path.join(dir, n);
    if (statSync(p).isDirectory()) return n === "node_modules" ? [] : archivos(p);
    return /\.tsx?$/.test(n) ? [p] : [];
  });
}

describe("lo editable del sitio", () => {
  const claves = PAGINAS_EDITABLES.flatMap((p) => p.secciones.flatMap((s) => s.campos.map((c) => c.clave)));

  it("cada clave es única y tiene la forma que acepta la base", () => {
    expect(new Set(claves).size).toBe(claves.length);
    for (const c of claves) expect(c).toMatch(/^[a-z0-9]+([._-][a-z0-9]+)*$/);
  });

  it("cada sección tiene un id único dentro de su página (es la clave y el ancla del panel)", () => {
    for (const p of PAGINAS_EDITABLES) {
      const ids = p.secciones.map((s) => s.id);
      expect(new Set(ids).size, p.id).toBe(ids.length);
    }
    const paginas = PAGINAS_EDITABLES.map((p) => p.id);
    expect(new Set(paginas).size).toBe(paginas.length);
  });

  it("cada foto tiene una foto de siempre y cada texto, un texto", () => {
    for (const c of CAMPOS.values()) {
      if (tipoDe(c.clave) === "imagen") expect(typeof c.porDefecto === "string" ? c.porDefecto : c.porDefecto.src).toBeTruthy();
      else expect(typeof c.porDefecto).toBe("string");
    }
  });

  it("toda clave que usa el sitio está en la lista (si no, la página se rompe)", () => {
    const usadas = new Set<string>();
    for (const f of [...archivos("app/(public)"), ...archivos("components"), ...archivos("app")]) {
      const s = readFileSync(f, "utf8");
      for (const m of s.matchAll(/\b(?:t|imagen|con|muestra)\(\s*"([a-z0-9._-]+)"/g)) {
        if (m[1].includes(".")) usadas.add(m[1]);
      }
    }
    const faltan = [...usadas].filter((c) => !CAMPOS.has(c) && /^[a-z]/.test(c));
    expect(faltan).toEqual([]);
  });
});
