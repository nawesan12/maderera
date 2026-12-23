import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { CifraGrande } from "@/components/admin/cifra-grande";

/**
 * Con un año de datos, «$ 320.393.234,10» en 34 px se salía de la tarjeta del
 * inicio y daba scroll lateral a 1280 (docs/recorrido-con-volumen.md). La
 * cifra grande de una tarjeta va por CifraGrande, que achica la letra solo
 * cuando no entra.
 */
const raiz = join(__dirname, "..");
const css = readFileSync(join(raiz, "app", "globals.css"), "utf8");

describe("la cifra grande de una tarjeta", () => {
  it("le dice al CSS cuántos caracteres tiene y su tamaño", () => {
    const html = renderToStaticMarkup(createElement(CifraGrande, { tope: 34, children: "$ 320.393.234,10" }));
    expect(html).toContain('class="cifra-grande"');
    expect(html).toContain("--cifra-largo:16");
    expect(html).toContain("--cifra-tope:34px");
    expect(html).toContain("$ 320.393.234,10");
  });

  it("el CSS la achica con el ancho de su contenedor, sin cortarla", () => {
    const regla = css.slice(css.indexOf(".cifra-grande > span {"), css.indexOf("}", css.indexOf(".cifra-grande > span {")));
    expect(css).toMatch(/\.cifra-grande \{[^}]*container-type: inline-size/);
    expect(regla).toMatch(/white-space: nowrap/);
    expect(regla).toMatch(/font-size: min\(var\(--cifra-tope, 34px\), 100cqi \/ \(var\(--cifra-largo, 10\) \* 0\.62\)\)/);
    expect(regla).not.toMatch(/text-overflow/);
  });

  it("ninguna tarjeta del panel vuelve a poner la cifra en 34 px fijos", () => {
    const archivos: string[] = [];
    const recorrer = (dir: string) => {
      for (const n of readdirSync(dir)) {
        const p = join(dir, n);
        if (statSync(p).isDirectory()) recorrer(p);
        else if (p.endsWith(".tsx")) archivos.push(p);
      }
    };
    recorrer(join(raiz, "app", "admin"));
    recorrer(join(raiz, "components", "admin"));
    const fijas = archivos.filter((f) => /tabular[^"`]*text-\[34px\]|text-\[34px\][^"`]*tabular/.test(readFileSync(f, "utf8")));
    expect(fijas.map((f) => f.slice(raiz.length + 1))).toEqual([]);
  });
});
