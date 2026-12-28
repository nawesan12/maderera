import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, it } from "vitest";
import { ESTADOS } from "@/components/admin/etiqueta-estado";

/*
 * Que todo el sistema se vea y se arme igual (docs/consistencia-visual.md).
 *
 * El panel creció pantalla por pantalla y cada una escribía a mano su botón,
 * su pastilla de estado, su formato de plata y su gris. Estas pruebas leen el
 * código y fallan cuando vuelve a aparecer una pieza hecha a mano donde ya
 * hay una compartida: lo que no se prueba, se vuelve a separar.
 */

const RAIZ = join(__dirname, "..");

function archivos(...carpetas: string[]): string[] {
  const salida: string[] = [];
  const recorrer = (dir: string) => {
    for (const nombre of readdirSync(dir)) {
      const ruta = join(dir, nombre);
      if (statSync(ruta).isDirectory()) recorrer(ruta);
      else if (/\.tsx?$/.test(nombre) && !/\.test\.tsx?$/.test(nombre)) salida.push(ruta);
    }
  };
  for (const c of carpetas) recorrer(join(RAIZ, c));
  return salida;
}

/** Las pantallas del personal y del cliente (no el sitio de venta). */
const PANEL = [
  "app/admin",
  "app/mostrador",
  "app/taller",
  "app/(public)/mi-cuenta",
  "components/admin",
  "components/cobros",
  "components/cortes",
  "components/entregas",
  "components/pedidos",
  "components/fiscal",
  "components/autorizacion",
  "components/whatsapp",
  "components/cuenta",
  "components/mostrador",
];

/** `className="..."` estáticos de un archivo, con el tag que los lleva. */
function clasesEstaticas(fuente: string): { tag: string; clases: string[]; linea: number }[] {
  const salida: { tag: string; clases: string[]; linea: number }[] = [];
  for (const m of fuente.matchAll(/className="([^"]*)"/g)) {
    const antes = fuente.slice(Math.max(0, m.index - 1500), m.index);
    let inicio = -1;
    for (const t of antes.matchAll(/<([A-Za-z][A-Za-z.]*)\b/g)) inicio = t.index;
    if (inicio < 0 || /[^=]>/.test(antes.slice(inicio).replace(/=>/g, ""))) continue;
    const tag = /^<([A-Za-z]+)/.exec(antes.slice(inicio))?.[1] ?? "";
    salida.push({ tag, clases: m[1].trim().split(/\s+/), linea: fuente.slice(0, m.index).split("\n").length });
  }
  return salida;
}

function donde(ruta: string, linea?: number) {
  return `${relative(RAIZ, ruta)}${linea ? `:${linea}` : ""}`;
}

describe("botones", () => {
  it("ningún botón del panel se arma a mano: se usa boton() de components/ui/boton", () => {
    const hallados: string[] = [];
    for (const ruta of archivos(...PANEL)) {
      for (const { tag, clases, linea } of clasesEstaticas(readFileSync(ruta, "utf8"))) {
        if (!["button", "a", "Link"].includes(tag)) continue;
        const alto = clases.some((c) => /^h-(9|10|11|12|14)$/.test(c));
        const conRelleno = clases.some((c) => /^px-/.test(c));
        const llenos = (clases.includes("bg-accion") || clases.includes("bg-destructive")) && clases.includes("text-white");
        const forma = clases.some((c) => /^(absolute|rounded-full|min-h-|size-)$|^min-h-/.test(c));
        if (alto && conRelleno && llenos && !forma) hallados.push(donde(ruta, linea));
      }
    }
    expect(hallados).toEqual([]);
  });

  it("los botones llenos de peligro se inflan como los de acción", () => {
    const css = readFileSync(join(RAIZ, "app/globals.css"), "utf8");
    expect(css).toMatch(/:is\(button, a\):is\(\.bg-accion, \.boton-accion, \.bg-destructive,/);
  });
});

describe("estados", () => {
  it("ninguna pastilla de estado se arma a mano: se usa pastilla() o EtiquetaEstado", () => {
    const hallados: string[] = [];
    for (const ruta of archivos(...PANEL)) {
      if (ruta.endsWith("etiqueta-estado.tsx")) continue;
      for (const { clases, linea } of clasesEstaticas(readFileSync(ruta, "utf8"))) {
        if (clases.includes("rounded-full") && clases.includes("bg-[var(--estado-fondo)]")) {
          if (clases.some((c) => /^(h-|w-|size-|absolute$|p-)/.test(c))) continue; // puntos y numeritos
          hallados.push(donde(ruta, linea));
        }
      }
    }
    expect(hallados).toEqual([]);
  });

  it("un estado del mapa se pinta siempre con su familia, también escrito a mano", () => {
    // «Listo» en verde en Pedidos y en azul en otra pantalla haría que el
    // color dejara de significar algo. Se busca la etiqueta de un estado
    // escrita junto a una familia puesta a mano.
    const familiasDe = new Map<string, Set<string>>();
    for (const e of Object.values(ESTADOS)) {
      const clave = e.etiqueta.toLowerCase();
      familiasDe.set(clave, (familiasDe.get(clave) ?? new Set()).add(e.familia));
    }
    const hallados: string[] = [];
    const patron = /(?:estado-|pastilla\(")(espera|info|marca|ok|problema|cerrado)\b[^>]*>\s*([^<{}\n]+?)\s*</g;
    for (const ruta of archivos(...PANEL)) {
      const fuente = readFileSync(ruta, "utf8");
      for (const m of fuente.matchAll(patron)) {
        const familias = familiasDe.get(m[2].toLowerCase());
        if (familias && !familias.has(m[1])) {
          hallados.push(`${donde(ruta, fuente.slice(0, m.index).split("\n").length)}: «${m[2]}» en ${m[1]}`);
        }
      }
    }
    expect(hallados).toEqual([]);
  });

  it("los estados de un pedido tienen la familia que espera el tablero", () => {
    const familia = (e: string) => ESTADOS[e]?.familia;
    expect(["pendiente", "preparando", "listo", "en-camino", "entregado", "cancelado"].map(familia)).toEqual([
      "espera",
      "espera",
      "ok",
      "info",
      "cerrado",
      "cerrado",
    ]);
  });
});

describe("montos y fechas", () => {
  const TODO = ["app/admin", "app/mostrador", "app/taller", "app/(public)", "components"];

  it("la plata se formatea solo en lib/formato", () => {
    const hallados: string[] = [];
    for (const ruta of archivos(...TODO)) {
      const fuente = readFileSync(ruta, "utf8");
      if (/currency:\s*"ARS"/.test(fuente)) hallados.push(donde(ruta));
    }
    expect(hallados).toEqual([]);
  });

  it("ningún número se muestra con toFixed (pone punto decimal)", () => {
    const hallados = archivos(...TODO)
      .filter((ruta) => ruta.endsWith(".tsx"))
      .filter((ruta) => /\.toFixed\(\d\)\.replace\("\.", ","\)/.test(readFileSync(ruta, "utf8")))
      .map((ruta) => donde(ruta));
    expect(hallados).toEqual([]);
  });

  it("los nombres de los meses salen de lib/mes", () => {
    const hallados = archivos("app/admin", "components/admin")
      .filter((ruta) => /new Date\([^)]*\)\.toLocaleDateString\(\s*"es-AR",\s*\{\s*month: "long"/.test(readFileSync(ruta, "utf8")))
      .map((ruta) => donde(ruta));
    expect(hallados).toEqual([]);
  });
});

describe("colores y letra", () => {
  /* Imitan otra aplicación (la burbuja de WhatsApp, el resultado de Google) o
     marcan un error sobre una foto: ahí el color es del dibujo, no del tema. */
  const IMITAN_OTRA_COSA = [
    "app/admin/contenido/compartir/page.tsx",
    "app/admin/contenido/cupon.tsx",
    "app/admin/contenido/carrusel/texto-editable.tsx",
  ];

  it("ningún color hexadecimal suelto en las clases del panel", () => {
    const hallados: string[] = [];
    for (const ruta of archivos(...PANEL)) {
      if (IMITAN_OTRA_COSA.some((p) => ruta.endsWith(p))) continue;
      const fuente = readFileSync(ruta, "utf8");
      for (const m of fuente.matchAll(/\b(?:bg|text|border|ring|fill|stroke|outline|from|to|via|shadow)-\[#[0-9a-fA-F]{3,8}\]/g)) {
        hallados.push(`${donde(ruta, fuente.slice(0, m.index).split("\n").length)} ${m[0]}`);
      }
    }
    expect(hallados).toEqual([]);
  });

  it("ningún color numerado de Tailwind en el panel ni en el portal: van los tokens", () => {
    const hallados: string[] = [];
    for (const ruta of archivos(...PANEL, "app/(public)/carrito", "app/(public)/pago-demo")) {
      // Los logos de las marcas van siempre sobre blanco, en los dos temas.
      if (ruta.endsWith("contenido/nosotros/editor.tsx")) continue;
      const fuente = readFileSync(ruta, "utf8");
      for (const m of fuente.matchAll(
        /\b(?:bg|text|border|ring|fill|stroke)-(?:red|green|emerald|amber|yellow|orange|blue|sky|indigo|violet|purple|pink|rose|lime|teal|cyan|slate|gray|zinc|neutral|stone)-\d{2,3}\b/g,
      )) {
        hallados.push(`${donde(ruta, fuente.slice(0, m.index).split("\n").length)} ${m[0]}`);
      }
    }
    expect(hallados).toEqual([]);
  });

  it("la letra de 15 px es text-sm (crece con la letra grande), salvo las vistas previas", () => {
    const VISTAS_PREVIAS = /contenido\/(cupon|compartir\/page|banners\/vista-previa|carrusel\/escenario|textos\/vista-previa)\.tsx$/;
    const hallados = archivos("app/admin", "app/mostrador", "app/taller", "components/admin")
      .filter((ruta) => !VISTAS_PREVIAS.test(ruta))
      .filter((ruta) => readFileSync(ruta, "utf8").includes("text-[15px]"))
      .map((ruta) => donde(ruta));
    expect(hallados).toEqual([]);
  });

  it("los títulos de sección usan .titulo-seccion", () => {
    const hallados = archivos("app/admin", "components/admin")
      .filter((ruta) => readFileSync(ruta, "utf8").includes("text-[19px] font-bold tracking-tight"))
      .map((ruta) => donde(ruta));
    expect(hallados).toEqual([]);
    expect(readFileSync(join(RAIZ, "app/globals.css"), "utf8")).toMatch(/\.titulo-seccion \{/);
  });

  it("las siluetas de carga del panel son <Skeleton>, hundidas", () => {
    const hallados = archivos("app/admin", "components/admin")
      .filter((ruta) => /className="[^"]*\banimate-pulse\b/.test(readFileSync(ruta, "utf8")))
      .map((ruta) => donde(ruta));
    expect(hallados).toEqual([]);
    expect(readFileSync(join(RAIZ, "components/ui/skeleton.tsx"), "utf8")).toContain("bg-hundida");
  });
});
