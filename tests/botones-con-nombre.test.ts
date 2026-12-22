import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, it } from "vitest";

/*
 * Un botón o enlace que solo lleva un ícono tiene que decir qué hace.
 *
 * El lector de pantalla anuncia «botón» y nada más si adentro hay solo un
 * `<X />` o un `<Trash2 />`: quien no ve el dibujo no sabe si cierra, borra o
 * imprime. Este test lee el código del panel (no lo dibuja) y busca botones y
 * enlaces cuyo único contenido es un ícono, sin `aria-label`,
 * `aria-labelledby`, `title` ni un texto `sr-only` al lado.
 */

const RAIZ = new URL("..", import.meta.url).pathname;
const CARPETAS = ["app/admin", "app/mostrador", "app/taller", "components/admin", "components/ui", "components/mostrador", "components/cortes", "components/whatsapp", "components/cobros", "components/pedidos", "app/(public)/mi-cuenta", "app/(public)/pedido", "app/(impresion)", "components/cuenta", "components/impresion", "components/entregas"];

function archivos(dir: string): string[] {
  let r: string[] = [];
  let entradas: string[] = [];
  try {
    entradas = readdirSync(dir);
  } catch {
    return r;
  }
  for (const e of entradas) {
    const p = join(dir, e);
    if (statSync(p).isDirectory()) r = r.concat(archivos(p));
    else if (p.endsWith(".tsx")) r.push(p);
  }
  return r;
}

/** El fin de una etiqueta JSX de apertura, saltando llaves y comillas. */
function finDeEtiqueta(src: string, desde: number): number {
  let llaves = 0;
  let comilla: string | null = null;
  for (let i = desde; i < src.length; i++) {
    const c = src[i];
    if (comilla) {
      if (c === comilla && src[i - 1] !== "\\") comilla = null;
      continue;
    }
    if (c === '"' || c === "'" || c === "`") comilla = c;
    else if (c === "{") llaves++;
    else if (c === "}") llaves--;
    else if (c === ">" && llaves === 0) return i;
  }
  return -1;
}

export function botonesSinNombre(src: string): { linea: number; codigo: string }[] {
  const hallados: { linea: number; codigo: string }[] = [];
  const apertura = /<(button|Button|Link|a)(?=[\s>])/g;
  for (const m of src.matchAll(apertura)) {
    const etiqueta = m[1];
    const fin = finDeEtiqueta(src, m.index! + m[0].length);
    if (fin < 0) continue;
    const atributos = src.slice(m.index!, fin + 1);
    if (atributos.endsWith("/>")) continue;
    const cierre = src.indexOf(`</${etiqueta}>`, fin);
    if (cierre < 0) continue;
    const adentro = src
      .slice(fin + 1, cierre)
      .replace(/\{\/\*[\s\S]*?\*\/\}/g, "")
      .trim();
    // Solo íconos: uno o más componentes con mayúscula que se cierran solos.
    const soloIconos = /^(<[A-Z][\w.]*(\s[^<>]*)?\/>\s*)+$/.test(adentro);
    if (!soloIconos) continue;
    if (/aria-label(ledby)?=|\btitle=|\{\.\.\./.test(atributos)) continue;
    hallados.push({
      linea: src.slice(0, m.index).split("\n").length,
      codigo: (atributos.slice(0, 80) + " … " + adentro.slice(0, 40)).replace(/\s+/g, " "),
    });
  }
  return hallados;
}

describe("botones solo-ícono con nombre accesible", () => {
  it("el detector encuentra el caso y respeta las salidas", () => {
    expect(botonesSinNombre(`<button onClick={x}>\n  <X className="h-4 w-4" />\n</button>`)).toHaveLength(1);
    expect(botonesSinNombre(`<button aria-label="Cerrar"><X /></button>`)).toHaveLength(0);
    expect(botonesSinNombre(`<Button title="Imprimir" onClick={() => a > b}><Printer /></Button>`)).toHaveLength(0);
    expect(botonesSinNombre(`<button><X /> Cerrar</button>`)).toHaveLength(0);
    expect(botonesSinNombre(`<button><X /><span className="sr-only">Cerrar</span></button>`)).toHaveLength(0);
  });

  it("ninguno en el panel, el mostrador ni el taller", () => {
    const faltan: string[] = [];
    for (const c of CARPETAS) {
      for (const f of archivos(join(RAIZ, c))) {
        for (const h of botonesSinNombre(readFileSync(f, "utf8"))) {
          faltan.push(`${relative(RAIZ, f)}:${h.linea}  ${h.codigo}`);
        }
      }
    }
    expect(faltan, faltan.join("\n")).toEqual([]);
  });
});
