import { readdirSync, statSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { PAGINAS_EDITABLES } from "@/lib/sitio/editables";
import { EN_TODAS, edicionDe, enlaceATextos } from "@/lib/sitio/editar";
import { puedeEditarElSitio } from "@/lib/roles";

const ids = new Set(PAGINAS_EDITABLES.map((p) => p.id));

/** Las rutas de las páginas públicas, sacadas de las carpetas de app/(public). */
function rutasPublicas(dir = "app/(public)", base = ""): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = path.join(dir, n);
    if (!statSync(p).isDirectory()) return n === "page.tsx" ? [base || "/"] : [];
    const tramo = n.startsWith("[...") ? "algo/mas" : n.startsWith("[") ? "un-slug" : n;
    return rutasPublicas(p, `${base}/${tramo}`);
  });
}

describe("«Editar esta página»", () => {
  it("cada página pública lleva a una página que existe en Textos y fotos", () => {
    for (const ruta of rutasPublicas()) {
      expect(ids.has(edicionDe(ruta).seccion), ruta).toBe(true);
    }
  });

  it("lleva a la página que corresponde", () => {
    expect(edicionDe("/").seccion).toBe("portada");
    expect(edicionDe("/catalogo").seccion).toBe("catalogo");
    expect(edicionDe("/catalogo?cat=placas").seccion).toBe("catalogo");
    expect(edicionDe("/catalogo/melamina-blanca-18mm").seccion).toBe("ficha");
    expect(edicionDe("/carrito").seccion).toBe("carrito");
    expect(edicionDe("/carrito/confirmar").seccion).toBe("compra");
    expect(edicionDe("/mi-cuenta/pedidos/PED-1").seccion).toBe("cuenta");
    expect(edicionDe("/sucursales/casa-central").seccion).toBe("sucursales");
    expect(edicionDe("/eventos/charla?vista=calendario").seccion).toBe("eventos");
    expect(edicionDe("/no-existe-esto").seccion).toBe("no-encontrada");
    // Sin confundir un prefijo de texto con uno de ruta.
    expect(edicionDe("/catalogos").seccion).toBe("no-encontrada");
  });

  it("lo de todas las páginas apunta a páginas que existen", () => {
    for (const d of EN_TODAS) {
      const seccion = new URL(d.href, "http://x").searchParams.get("seccion");
      expect(ids.has(seccion ?? ""), d.href).toBe(true);
    }
    expect(enlaceATextos("portada")).toBe("/admin/contenido/textos?seccion=portada");
  });

  it("lo ve solo quien puede entrar a Textos y fotos", () => {
    expect(puedeEditarElSitio("admin")).toBe(true);
    expect(puedeEditarElSitio("vendedor")).toBe(false);
    expect(puedeEditarElSitio("deposito")).toBe(false);
    expect(puedeEditarElSitio("contador")).toBe(false);
    expect(puedeEditarElSitio(null)).toBe(false);
  });
});
