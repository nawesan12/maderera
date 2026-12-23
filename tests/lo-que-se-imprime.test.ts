import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import postcss, { type AtRule, type Rule } from "postcss";
import { describe, expect, it } from "vitest";

/**
 * Lo que se imprime desde el navegador (revisión del 23/12/2026).
 *
 * `globals.css` se carga en todas las pantallas, así que un `@page` suelto ahí
 * se le impone a cualquier hoja: la A4 de la factura le ganaba al ticket de
 * 80 mm —la térmica lo achicaba a un tercio— y el margen de 4 mm del ticket se
 * lo quedaban la factura y el remito. Y el `size: 80mm auto` del ticket no es
 * CSS válido: Chrome lo descartaba sin avisar. Sin navegador acá, se mira el
 * CSS: las páginas van con nombre, cada nombre se usa y lo que dicen es válido.
 */
const raiz = join(__dirname, "..");
const css = postcss.parse(readFileSync(join(raiz, "app", "globals.css"), "utf8"));

const paginas: AtRule[] = [];
css.walkAtRules("page", (r) => {
  paginas.push(r);
});

/** Las reglas de un selector dentro de `@media print`. */
function reglasDeImpresion(): Rule[] {
  const out: Rule[] = [];
  css.walkAtRules("media", (m) => {
    if (!/\bprint\b/.test(m.params)) return;
    m.walkRules((r) => {
      out.push(r);
    });
  });
  return out;
}

function declaracion(regla: Rule, prop: string): string | undefined {
  let valor: string | undefined;
  regla.walkDecls(prop, (d) => {
    valor = d.value + (d.important ? " !important" : "");
  });
  return valor;
}

describe("las páginas de impresión de globals.css", () => {
  it("no hay ningún @page sin nombre: le cambiaría el papel a todas las hojas", () => {
    const sueltas = paginas.filter((p) => p.params.trim() === "");
    expect(sueltas.map((p) => p.toString())).toEqual([]);
  });

  it("cada `size` es CSS válido (un largo y `auto` no se mezclan)", () => {
    for (const p of paginas) {
      p.walkDecls("size", (d) => {
        const partes = d.value.trim().split(/\s+/);
        const largo = /^\d+(\.\d+)?(mm|cm|in|pt|px)$/;
        const nombre = /^(A[3-5]|B[45]|letter|legal|ledger)$/i;
        const orientacion = /^(portrait|landscape)$/;
        const valido =
          (partes.length === 1 && (partes[0] === "auto" || largo.test(partes[0]) || nombre.test(partes[0]) || orientacion.test(partes[0]))) ||
          (partes.length === 2 && largo.test(partes[0]) && largo.test(partes[1])) ||
          (partes.length === 2 && nombre.test(partes[0]) && orientacion.test(partes[1]));
        expect(valido, `@page ${p.params} { size: ${d.value} }`).toBe(true);
      });
    }
  });

  it("la factura, el remito y el resumen van en A4 con 12 mm; el ticket, sin papel impuesto", () => {
    const porNombre = new Map(paginas.map((p) => [p.params.trim(), p]));
    const a4 = porNombre.get("hoja-a4");
    const ticket = porNombre.get("ticket");
    expect(a4?.toString()).toMatch(/size:\s*A4/);
    expect(a4?.toString()).toMatch(/margin:\s*12mm/);
    expect(ticket).toBeDefined();
    // El papel lo pone la térmica (80 o 58 mm): decir uno acá obliga al otro.
    expect(ticket?.toString()).not.toMatch(/size:/);
  });

  it("cada página con nombre se usa, y se usa desde el body (sin hoja en blanco al final)", () => {
    const impresion = reglasDeImpresion();
    for (const p of paginas) {
      const nombre = p.params.trim();
      const usos = impresion.filter((r) => declaracion(r, "page") === nombre);
      expect(usos.length, `page: ${nombre}`).toBeGreaterThan(0);
      for (const r of usos) expect(r.selector).toMatch(/^body:has\(/);
    }
  });
});

describe("el ticket en la térmica", () => {
  const reglas: Rule[] = [];
  css.walkRules((r) => {
    if (r.selector.split(",").every((s) => s.trim().startsWith(".ticket-hoja"))) reglas.push(r);
  });
  // La barra con el botón es de la pantalla: en el papel no sale.
  const deLaPantalla = (r: Rule) => /\.barra|\.boton-imprimir/.test(r.selector);

  it("la barra con el botón no se imprime", () => {
    const barra = reglasDeImpresion().find((r) => r.selector === ".ticket-hoja .barra");
    expect(barra && declaracion(barra, "display")).toBe("none");
  });

  it("nada baja de 12 px (9 pt): es lo que la térmica deja leer", () => {
    for (const r of reglas.filter((r) => !deLaPantalla(r))) {
      const tam = declaracion(r, "font-size");
      if (!tam) continue;
      const px = Number.parseFloat(tam);
      expect(tam.endsWith("px") && px >= 12, `${r.selector} { font-size: ${tam} }`).toBe(true);
    }
  });

  it("sin grises en el texto ni en las líneas: la térmica imprime negro o nada", () => {
    for (const r of reglas.filter((r) => !deLaPantalla(r))) {
      r.walkDecls(/^(color|border(-top|-bottom)?(-color)?)$/, (d) => {
        const colores = d.value.match(/#[0-9a-f]{3,6}\b/gi) ?? [];
        for (const c of colores) {
          expect(["#1a1a1a", "#000", "#000000", "#fff", "#ffffff"], `${r.selector} { ${d.prop}: ${d.value} }`).toContain(c.toLowerCase());
        }
      });
    }
  });
});

/** Todos los .tsx de las hojas para imprimir y sus componentes. */
function fuentes(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const ruta = join(dir, n);
    if (statSync(ruta).isDirectory()) return fuentes(ruta);
    return ruta.endsWith(".tsx") ? [ruta] : [];
  });
}

describe("lo que no tiene que salir en el papel", () => {
  const archivos = [
    ...fuentes(join(raiz, "app", "(impresion)")),
    ...fuentes(join(raiz, "components", "cortes")),
    ...fuentes(join(raiz, "components", "impresion")),
    ...fuentes(join(raiz, "components", "fiscal")),
    ...fuentes(join(raiz, "components", "entregas")),
    ...fuentes(join(raiz, "components", "cuenta")),
  ];

  it("un .no-imprimir no lleva el display en línea (le gana a la regla de impresión)", () => {
    // Los botones del plano salían en el papel por esto.
    const malos: string[] = [];
    for (const archivo of archivos) {
      const texto = readFileSync(archivo, "utf8");
      for (const m of texto.matchAll(/<\w+[^>]*className="[^"]*\bno-imprimir\b[^"]*"[^>]*>/g)) {
        if (/style=\{\{[^}]*display/.test(m[0])) malos.push(`${archivo.replace(raiz, "")}: ${m[0]}`);
      }
    }
    expect(malos).toEqual([]);
  });
});
