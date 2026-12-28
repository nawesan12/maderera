import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

/**
 * El glosario (`docs/glosario.md`): una palabra por cosa en todo el sistema.
 *
 * Una dueña que lee «Tarjeta de débito» en el recibo, «Débito» en la caja y
 * «débito» en el bot cree que son tres cosas. Esta prueba falla si una de las
 * palabras descartadas vuelve a aparecer en lo que ve alguien: la pantalla
 * (app, components, lib), los mensajes de Go (sin las pruebas) y el manual.
 *
 * Se leen los archivos sin los comentarios: lo que se escribe para el que
 * programa no cuenta. Las plantillas aprobadas en Meta no se tocan
 * (`lib/whatsapp/plantillas-base.ts` y su espejo en Go quedan afuera).
 */

const DESCARTADOS: { palabra: RegExp; usar: string }[] = [
  { palabra: /Tarjeta de d[eé]bito|tarjeta de d[eé]bito/, usar: "Débito" },
  { palabra: /Tarjeta de cr[eé]dito|tarjeta de cr[eé]dito/, usar: "Crédito" },
  { palabra: /[Tt]ransferencia bancaria/, usar: "Transferencia" },
  { palabra: /\beCheq\b|\bE-?cheq\b/, usar: "e-Cheq" },
  // Dentro de un texto entre comillas: `MercadoPago` como nombre de campo no cuenta.
  { palabra: /"[^"\n]*(\bMercadoPago\b|\bMP\b)[^"\n]*"/, usar: "Mercado Pago" },
  { palabra: /[Pp]edir (la )?cotizaci[oó]n|te pasamos la cotizaci[oó]n/, usar: "presupuesto" },
  { palabra: /Retira en el local|Qué local|[Dd]os locales|\d+\} locales|[Ll]os locales|[Cc]ada local\b/, usar: "sucursal" },
  { palabra: /"Central"|>Central <|de Central"|Comprar en Central|Traer al Central/, usar: "Casa Central" },
  { palabra: /circuito blanco|pago blanco|como blanco|en el blanco/, usar: "con factura" },
  { palabra: /\ben negro\b|«negro»/, usar: "el nombre del circuito (lib/circuito.ts)" },
  { palabra: /del comprador/, usar: "del cliente" },
  { palabra: /\btesoro\b|\bb[oó]veda\b/i, usar: "caja fuerte" },
  { palabra: /\b[AD]e? caja fuerte\b/, usar: "a la caja fuerte / de la caja fuerte" },
  { palabra: /Mejor no\b|No anular\b/, usar: "Volver" },
  { palabra: /Esta venta (no lleva|ya tiene su remito)/, usar: "Este pedido" },
  { palabra: /Vendido a cuenta\b|"A cuenta · "/, usar: "Cuenta corriente" },
  { palabra: /\bCta\.? ?cte\b/i, usar: "Cuenta corriente" },
];

/** Las plantillas aprobadas en Meta: no se cambian desde acá. */
const AFUERA = [
  // El recibo en PDF sigue con «Tarjeta de débito» hasta rehacer su golden
  // (ver el comentario en el archivo).
  "backend/internal/pdf/recibo_partes.go",
  // La guía de cómo se escribe el manual nombra lo que no se dice.
  "docs/MANUAL/LEEME.md",
  "lib/whatsapp/plantillas-base.ts",
  "backend/internal/whatsapp/plantillas_base.json",
  "lib/api/tipos",
  "lib/db",
  "lib/migracion",
  "backend/internal/sqlc",
  "backend/internal/api",
  "backend/internal/pruebas",
  "backend/internal/migrar",
  "backend/internal/migracion",
];

function archivos(dir: string, ext: RegExp, out: string[] = []): string[] {
  for (const n of readdirSync(dir)) {
    const p = join(dir, n);
    if (AFUERA.some((a) => p.startsWith(a))) continue;
    if (statSync(p).isDirectory()) {
      if (n === "node_modules" || n === "testdata") continue;
      archivos(p, ext, out);
    } else if (ext.test(n) && !/(_test\.go|\.test\.tsx?|\.gen\.go)$/.test(n)) out.push(p);
  }
  return out;
}

/** El archivo sin comentarios, con los renglones en su lugar. */
function sinComentarios(fuente: string): string {
  return fuente
    .replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, " "))
    .split("\n")
    .map((l) => (/^\s*\/\//.test(l) ? "" : l.replace(/\s\/\/\s.*$/, "")))
    .join("\n");
}

function hallazgos(lista: string[]) {
  const out: string[] = [];
  for (const f of lista) {
    const renglones = sinComentarios(readFileSync(f, "utf8")).split("\n");
    renglones.forEach((r, i) => {
      for (const { palabra, usar } of DESCARTADOS) {
        if (palabra.test(r)) out.push(`${f}:${i + 1}: «${r.trim().slice(0, 120)}» → ${usar}`);
      }
    });
  }
  return out;
}

describe("el glosario, en todo el sistema", () => {
  it("la pantalla no usa palabras descartadas", () => {
    const lista = ["app", "components", "lib"].flatMap((d) => archivos(d, /\.tsx?$/));
    expect(lista.length).toBeGreaterThan(300);
    expect(hallazgos(lista)).toEqual([]);
  });

  it("los mensajes de Go tampoco", () => {
    const lista = archivos("backend/internal", /\.go$/);
    expect(lista.length).toBeGreaterThan(200);
    expect(hallazgos(lista)).toEqual([]);
  });

  it("ni el manual", () => {
    const lista = archivos("docs/MANUAL", /\.md$/);
    expect(hallazgos(lista)).toEqual([]);
  });

  it("el glosario dice qué se eligió", () => {
    const glosario = readFileSync("docs/glosario.md", "utf8");
    for (const palabra of ["Presupuesto", "Pedido", "Sucursal", "Casa Central", "Débito", "Mercado Pago", "Caja fuerte", "Nota de crédito", "Volver"]) {
      expect(glosario).toContain(palabra);
    }
  });
});
