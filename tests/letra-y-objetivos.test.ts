import { execSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

/*
 * Letra de 14 px o más y objetivos que se aciertan con el dedo, en el panel,
 * el mostrador, el taller y el portal del cliente (segunda pasada de
 * accesibilidad, 22/12/2026).
 *
 * Lo que se mide en el navegador está en docs/accesibilidad-del-panel.md;
 * esto evita las dos formas en que volvió a pasar: un tamaño de letra fijo
 * escrito a mano y una regla de CSS que está escrita pero pierde.
 */

const css = readFileSync(new URL("../app/globals.css", import.meta.url), "utf8");

describe("letra de 14 px o más", () => {
  /*
   * `text-[12px]`, `text-[13px]`, `text-[10.5px]`… saltean la escala del tema
   * (que en el panel y el portal sube `text-xs` a 14). Aparecieron en el
   * carrusel, en «Nosotros y marcas», en la barra de Mi cuenta y en los
   * contadores. Solo queda, a propósito, el «TALLER» del logotipo.
   */
  it("no hay tamaños fijos de menos de 14 px", () => {
    let salida = "";
    try {
      salida = execSync(
        `grep -rnE "text-\\[(([0-9]|1[0-3])(\\.[0-9]+)?px|0\\.[0-8][0-9]*rem)\\]" app/admin app/mostrador app/taller "app/(public)/mi-cuenta" "app/(public)/pedido" components/admin components/cortes components/whatsapp components/cuenta components/pedidos components/mostrador`,
        { encoding: "utf8" },
      );
    } catch {
      salida = "";
    }
    const permitidos = [/app\/taller\/page\.tsx:.*text-\[10\.5px\][^"]*">Taller</];
    const sobran = salida.split("\n").filter((l) => l.trim() && !permitidos.some((p) => p.test(l)));
    expect(sobran).toEqual([]);
  });
});

/** Especificidad de un selector (a, b, c), con `:is`/`:not` tomando la de su
 *  argumento más pesado y `:where` sin peso. Alcanza para los selectores de
 *  globals.css; no es un parser completo. */
export function especificidad(sel: string): [number, number, number] {
  let a = 0;
  let b = 0;
  let c = 0;
  let s = sel;
  // Las pseudoclases con argumentos, de adentro hacia afuera.
  const conArgs = /:(is|not|where|has)\(([^()]*)\)/;
  for (let m = s.match(conArgs); m; m = s.match(conArgs)) {
    if (m[1] !== "where") {
      const pesos = m[2].split(",").map((x) => especificidad(x.trim()));
      const max = pesos.reduce((p, q) => (q[0] > p[0] || (q[0] === p[0] && (q[1] > p[1] || (q[1] === p[1] && q[2] > p[2]))) ? q : p), [0, 0, 0]);
      a += max[0];
      b += max[1];
      c += max[2];
    }
    s = s.replace(m[0], " ");
  }
  s = s.replace(/"[^"]*"/g, "");
  a += (s.match(/#[\w-]+/g) ?? []).length;
  b += (s.match(/\.[\w-]+|\[[^\]]*\]|:(?!:)[\w-]+/g) ?? []).length;
  c += (s.match(/(^|[\s>+~])[a-z][\w-]*/gi) ?? []).length + (s.match(/::[\w-]+/g) ?? []).length;
  return [a, b, c];
}

const pesa = (x: [number, number, number], y: [number, number, number]) =>
  x[0] !== y[0] ? x[0] - y[0] : x[1] !== y[1] ? x[1] - y[1] : x[2] - y[2];

/** El selector de la regla (fuera de @media) cuyo cuerpo trae esa declaración
 *  y cuyo selector contiene `marca`. */
function selectorDe(marca: string, declaracion: string): string {
  const sinComentarios = css.replace(/\/\*[\s\S]*?\*\//g, "");
  for (const m of sinComentarios.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    if (m[2].includes(declaracion) && m[1].includes(marca)) return m[1].trim();
  }
  throw new Error(`No está la regla con ${marca} y ${declaracion}`);
}

/** El primer selector de una lista, cortando solo en las comas de afuera. */
function primero(lista: string): string {
  let nivel = 0;
  for (let i = 0; i < lista.length; i++) {
    if (lista[i] === "(") nivel++;
    else if (lista[i] === ")") nivel--;
    else if (lista[i] === "," && nivel === 0) return lista.slice(0, i).trim();
  }
  return lista.trim();
}

describe("las reglas de tamaño táctil ganan", () => {
  /*
   * La de 44 px para campos en el teléfono estaba escrita desde la primera
   * pasada pero pesaba menos que la de 40 px (`:not(a, b)` en lista contra
   * `:not(a):not(b)` encadenado): los campos seguían en 40. Que no vuelva.
   */
  it("los 44 px de los campos en el teléfono pesan más que los 40 de siempre", () => {
    const de40 = primero(selectorDe(".panel :is(input, select, textarea)", "min-height: 2.5rem"));
    const de44 = selectorDe("[data-portal]", "min-height: 2.75rem");
    expect(pesa(especificidad(de44), especificidad(de40))).toBeGreaterThan(0);
    // La forma de antes, para que la cuenta no dé bien de casualidad: perdía.
    const deAntes = `:is(.panel, [data-slot="dialog-content"]) :is(input, select):not([type="checkbox"], [type="radio"])`;
    expect(especificidad(deAntes)).toEqual([0, 2, 1]);
    expect(especificidad(de40)).toEqual([0, 3, 1]);
  });

  it("el portal del cliente entra en las reglas de campos y de detalles", () => {
    expect(selectorDe("[data-portal]", "min-height: 2.75rem")).toMatch(/textarea/);
    expect(css).toMatch(/:where\([^)]*\[data-portal\][^)]*\) summary/);
  });

  it("el taller lleva todo lo que se toca a 56 px", () => {
    expect(selectorDe(".panel[data-taller]", "min-height: 3.5rem")).toMatch(/button/);
    expect(readFileSync(new URL("../app/taller/page.tsx", import.meta.url), "utf8")).toMatch(/data-taller/);
  });
});
