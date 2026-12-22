import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

/*
 * El contraste de los tokens del tema, medido con la fórmula de WCAG 2.
 *
 * Cada par de este archivo es una combinación que el panel usa de verdad
 * —texto secundario sobre la tarjeta, el naranja como texto sobre el fondo
 * hundido, el blanco del botón sobre `--accion`— en claro y en oscuro. Los
 * valores se leen de `app/globals.css`, así que si alguien aclara un gris
 * «porque se ve más lindo», esto falla y dice cuánto da.
 *
 * Los umbrales son los de AA: 4,5:1 para texto y 3:1 para lo que no es texto
 * (el anillo del foco, el borde de un control, un ícono suelto).
 */

const css = readFileSync(new URL("../app/globals.css", import.meta.url), "utf8");

/** Las declaraciones `--x: valor;` de todos los bloques con ese selector exacto
 *  (`:root` aparece varias veces: cada sección del archivo suma los suyos). */
function bloque(selector: string): Record<string, string> {
  const re = new RegExp(`(^|\\n)${selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s*\\{`, "g");
  const vars: Record<string, string> = {};
  let hay = false;
  for (const m of css.matchAll(re)) {
    hay = true;
    let i = m.index + m[0].length;
    let nivel = 1;
    const inicio = i;
    while (nivel > 0 && i < css.length) {
      if (css[i] === "{") nivel++;
      else if (css[i] === "}") nivel--;
      i++;
    }
    const cuerpo = css.slice(inicio, i - 1).replace(/\/\*[\s\S]*?\*\//g, "");
    for (const d of cuerpo.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)) vars[d[1]] = d[2].trim();
  }
  if (!hay) throw new Error(`No está el bloque ${selector} en globals.css`);
  return vars;
}

type RGBA = [number, number, number, number];

function oklchARgb(l: number, c: number, h: number): [number, number, number] {
  const hr = (h * Math.PI) / 180;
  const a = c * Math.cos(hr);
  const b = c * Math.sin(hr);
  const l_ = l + 0.3963377774 * a + 0.2158037573 * b;
  const m_ = l - 0.1055613458 * a - 0.0638541728 * b;
  const s_ = l - 0.0894841775 * a - 1.291485548 * b;
  const [L, M, S] = [l_ ** 3, m_ ** 3, s_ ** 3];
  const lin = [
    4.0767416621 * L - 3.3077115913 * M + 0.2309699292 * S,
    -1.2684380046 * L + 2.6097574011 * M - 0.3413193965 * S,
    -0.0041960863 * L - 0.7034186147 * M + 1.707614701 * S,
  ];
  // A sRGB con gamma y recortado a la gama, como lo pinta el navegador.
  return lin.map((v) => {
    const x = Math.min(1, Math.max(0, v));
    return (x <= 0.0031308 ? 12.92 * x : 1.055 * x ** (1 / 2.4) - 0.055) * 255;
  }) as [number, number, number];
}

function color(valor: string, vars: Record<string, string>): RGBA {
  const v = valor.trim();
  const ref = /^var\((--[\w-]+)(?:,\s*([^)]+))?\)$/.exec(v);
  if (ref) {
    const r = vars[ref[1]] ?? ref[2];
    if (!r) throw new Error(`Token sin valor: ${ref[1]}`);
    return color(r, vars);
  }
  let m = /^#([0-9a-f]{6})$/i.exec(v);
  if (m) {
    const n = parseInt(m[1], 16);
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255, 1];
  }
  m = /^oklch\(\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)\s*(?:\/\s*([\d.]+)(%?))?\s*\)$/.exec(v);
  if (m) {
    const alfa = m[4] === undefined ? 1 : Number(m[4]) / (m[5] ? 100 : 1);
    return [...oklchARgb(Number(m[1]), Number(m[2]), Number(m[3])), alfa];
  }
  m = /^rgb\(\s*(\d+)\s+(\d+)\s+(\d+)\s*(?:\/\s*([\d.]+))?\s*\)$/.exec(v);
  if (m) return [Number(m[1]), Number(m[2]), Number(m[3]), m[4] ? Number(m[4]) : 1];
  throw new Error(`No sé leer el color «${v}»`);
}

/** Un color con transparencia, pintado sobre otro opaco. */
function sobre(arriba: RGBA, abajo: RGBA): RGBA {
  const a = arriba[3];
  return [0, 1, 2].map((i) => arriba[i] * a + abajo[i] * (1 - a)).concat(1) as RGBA;
}

function luminancia([r, g, b]: RGBA): number {
  const f = (x: number) => {
    const c = x / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
}

function contraste(texto: RGBA, fondo: RGBA): number {
  const t = sobre(texto, fondo);
  const [a, b] = [luminancia(t), luminancia(fondo)].sort((x, y) => y - x);
  return (a + 0.05) / (b + 0.05);
}

// Los tokens tal como los ve el panel en cada tema: la raíz, lo que pisa
// `.panel`, y en oscuro además `.dark` y `.dark .panel`.
const tema = bloque("@theme inline");
const claro = { ...tema, ...bloque(":root"), ...bloque(".panel") };
const oscuro: Record<string, string> = {
  ...tema,
  ...bloque(":root"),
  ...bloque(".dark"),
  ...bloque(".panel"),
  ...bloque(".dark .panel"),
};
// En oscuro, `text-brand-orange-dark` no pinta el naranja oscuro: globals lo
// pisa con `--acento-texto` (`.dark .text-brand-orange-dark`). Se mide eso, y
// se exige que la regla siga estando.
if (!/\.dark \.text-brand-orange-dark\s*\{\s*color:\s*var\(--acento-texto\)/.test(css)) {
  throw new Error("Falta `.dark .text-brand-orange-dark { color: var(--acento-texto) }` en globals.css");
}
oscuro["--color-brand-orange-dark"] = "var(--acento-texto)";
const BLANCO = "oklch(1 0 0)";

/** [texto, fondo, mínimo, fondo de abajo si el de arriba es translúcido] */
type Par = [string, string, number, string?];

const TEXTO = 4.5;
const NO_TEXTO = 3;

const superficies = ["var(--card)", "var(--background)", "var(--panel-fondo)", "var(--hundida)"];
const grises = ["var(--foreground)", "var(--muted-foreground)", "var(--texto-2)", "var(--texto-3)"];

const pares: Par[] = [
  // Texto sobre cada superficie del panel.
  ...grises.flatMap((g) => superficies.map((s): Par => [g, s, TEXTO])),
  ...grises.map((g): Par => [g, "var(--chip)", TEXTO]),
  // El naranja como texto (enlaces, cifras destacadas, «Ver ficha»).
  ...superficies.map((s): Par => ["var(--acento-texto)", s, TEXTO]),
  ["var(--acento-texto)", "var(--chip)", TEXTO],
  ["var(--acento-sobre-claro)", "var(--naranja-claro)", TEXTO],
  ["var(--color-brand-orange-dark)", "var(--card)", TEXTO],
  // El chip de cantidad: naranja oscuro sobre un 15 % de naranja.
  ["var(--color-brand-orange-dark)", "oklch(0.68 0.19 48 / 0.15)", TEXTO, "var(--card)"],
  ["var(--color-brand-orange-dark)", "oklch(0.68 0.19 48 / 0.15)", TEXTO, "var(--panel-fondo)"],
  ["var(--color-brand-orange-dark)", "oklch(0.68 0.19 48 / 0.15)", TEXTO, "var(--hundida)"],
  // Letra blanca sobre los botones llenos.
  [BLANCO, "var(--accion)", TEXTO],
  [BLANCO, "var(--accion-hover)", TEXTO],
  [BLANCO, "var(--whatsapp-boton)", TEXTO],
  [BLANCO, "var(--color-oscuro-marca, #26231f)", TEXTO],
  // Los saldos de cuenta corriente.
  ...["--saldo-debe", "--saldo-favor", "--saldo-cero"].map((t): Par => [`var(${t})`, "var(--card)", TEXTO]),
  // El menú lateral, oscuro en los dos temas.
  ["var(--sidebar-foreground)", "var(--sidebar)", TEXTO],
  ["var(--sidebar-accent-foreground)", "var(--sidebar-accent)", TEXTO],
  // El foco tiene que verse (WCAG 2.4.11/1.4.11): el anillo contra el fondo.
  ...superficies.map((s): Par => ["var(--ring)", s, NO_TEXTO]),
];

describe("contraste de los tokens del tema", () => {
  for (const [nombre, vars] of [
    ["claro", claro],
    ["oscuro", oscuro],
  ] as const) {
    describe(nombre, () => {
      for (const [texto, fondo, minimo, debajo] of pares) {
        it(`${texto} sobre ${fondo}${debajo ? ` (sobre ${debajo})` : ""} ≥ ${minimo}:1`, () => {
          const base = debajo ? color(debajo, vars) : ([255, 255, 255, 1] as RGBA);
          const f = sobre(color(fondo, vars), base);
          const c = contraste(color(texto, vars), f);
          expect(Number(c.toFixed(2)), `da ${c.toFixed(2)}:1`).toBeGreaterThanOrEqual(minimo);
        });
      }
    });
  }

  it("las seis familias de estado se leen en los dos temas", () => {
    const familias = ["espera", "info", "marca", "ok", "problema", "cerrado"];
    const lineas = css.split("\n");
    for (const f of familias) {
      const enClaro = lineas.find((l) => l.startsWith(`.estado-${f} `));
      const fondo = /--estado-fondo:\s*([^;]+);/.exec(enClaro ?? "")?.[1];
      const tinta = /--estado-tinta:\s*([^;]+);/.exec(enClaro ?? "")?.[1];
      expect(fondo && tinta, `.estado-${f}`).toBeTruthy();
      expect(contraste(color(tinta!, claro), color(fondo!, claro)), `.estado-${f} claro`).toBeGreaterThanOrEqual(TEXTO);
      const os = bloque(`.dark .estado-${f}`);
      expect(
        contraste(color(os["--estado-tinta"], oscuro), color(os["--estado-fondo"], oscuro)),
        `.estado-${f} oscuro`,
      ).toBeGreaterThanOrEqual(TEXTO);
    }
  });
});
