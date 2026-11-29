import { existsSync, readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it, vi } from "vitest";

vi.mock("server-only", () => ({}));
const { manualPara, buscarEnElManual, leerPagina } = await import("@/lib/manual");
const { PARA_DE_CADA_PREGUNTA, preguntaVisible } = await import("@/lib/manual-indice");

/**
 * El manual (docs/MANUAL) se escribe para gente que no es técnica: estas
 * pruebas cuidan que cada página siga el formato y que no se cuelen palabras
 * del sistema ni nada que no debe leer cualquiera.
 */
const PROHIBIDAS = [
  /\bcircuito\b/i, /\ben negro\b/i, /\bCAE\b/, /\bAPI\b/, /sincroniz/i, /\bmódulo/i,
  /\bconcili/i, /\bbackend\b/i, /\bbase de datos\b/i, /\bURL\b/,
];

describe("el manual", async () => {
  const secciones = await manualPara(null);
  const paginas = secciones.flatMap((s) => s.paginas);

  it("tiene preguntas", () => {
    expect(paginas.length).toBeGreaterThan(40);
  });

  it("cada pantalla dice para qué sirve, con su captura y sus partes", () => {
    for (const p of paginas.filter((x) => x.tipo === "pantalla")) {
      expect(p.ruta, p.slug).toMatch(/^\//);
      expect(p.descripcion, p.slug).toBeTruthy();
      expect(p.imagen, p.slug).toBeTruthy();
      expect(p.partes.length, p.slug).toBeGreaterThan(0);
      expect(p.partes.length, p.slug).toBeLessThanOrEqual(7);
    }
  });

  it("cada pregunta es una pregunta, con 1 a 8 pasos cortos", () => {
    for (const p of paginas.filter((x) => x.tipo === "pregunta")) {
      expect(p.pregunta, p.slug).toMatch(/^¿.+\?$/);
      expect(p.pasos.length, p.slug).toBeGreaterThan(0);
      expect(p.pasos.length, p.slug).toBeLessThanOrEqual(8);
      for (const paso of p.pasos) expect(paso.texto.split(/\s+/).length, `${p.slug}: ${paso.texto}`).toBeLessThanOrEqual(40);
    }
  });

  it("los slugs no se repiten", () => {
    const slugs = paginas.map((p) => p.slug);
    expect(new Set(slugs).size).toBe(slugs.length);
  });

  it("cada captura existe y cada «Ver también» lleva a una pregunta", () => {
    const slugs = new Set(paginas.map((p) => p.slug));
    for (const p of paginas) {
      if (p.imagen) expect(existsSync(path.join(process.cwd(), "public", p.imagen)), `${p.slug}: ${p.imagen}`).toBe(true);
      for (const paso of p.pasos) {
        if (paso.imagen) expect(existsSync(path.join(process.cwd(), "public", paso.imagen)), `${p.slug}: ${paso.imagen}`).toBe(true);
      }
      for (const v of p.verTambien) expect(slugs.has(v.slug), `${p.slug} → ${v.slug}`).toBe(true);
    }
  });

  it("sin palabras técnicas ni nada que no debe leer cualquiera", () => {
    for (const p of paginas) {
      const texto = [p.pregunta, p.descripcion ?? "", ...p.partes, ...p.pasos.map((x) => x.texto), p.ojo ?? ""].join(" ");
      for (const re of PROHIBIDAS) expect(re.test(texto), `${p.slug}: ${re}`).toBe(false);
    }
  });

  it("los puestos de cada pregunta existen", () => {
    const roles = new Set(["admin", "vendedor", "deposito", "aserradero", "contador"]);
    for (const p of paginas) for (const r of p.para ?? []) expect(roles.has(r), `${p.slug}: ${r}`).toBe(true);
  });

  it("cada puesto ve lo suyo; el admin, todo", async () => {
    const delAdmin = (await manualPara("admin")).flatMap((s) => s.paginas).length;
    expect(delAdmin).toBe(paginas.length);
    const delAserradero = (await manualPara("aserradero")).flatMap((s) => s.paginas);
    expect(delAserradero.length).toBeLessThan(paginas.length);
    for (const p of delAserradero) expect(p.para === null || p.para.includes("aserradero"), p.slug).toBe(true);
  });

  it("el índice del Proxy está al día (npx tsx scripts/manual-indice.ts)", () => {
    expect(Object.keys(PARA_DE_CADA_PREGUNTA).sort()).toEqual(paginas.map((p) => p.slug).sort());
    for (const p of paginas) {
      for (const rol of ["vendedor", "deposito", "aserradero", "contador"] as const) {
        expect(preguntaVisible(p.slug, rol), `${p.slug} · ${rol}`).toBe(p.para === null || p.para.includes(rol));
      }
    }
  });

  it("las capturas que nadie usa no quedan en el repo", () => {
    const usadas = new Set(paginas.flatMap((p) => [p.imagen, ...p.pasos.map((x) => x.imagen)]).filter(Boolean));
    const sobran = readdirSync(path.join(process.cwd(), "public", "manual")).filter((a) => !usadas.has(`/manual/${a}`));
    expect(sobran).toEqual([]);
  });

  it("la búsqueda encuentra por la raíz de la palabra", async () => {
    const r = await buscarEnElManual("facturar", "admin");
    expect(r[0]?.pregunta).toMatch(/factur/i);
  });
});

describe("leerPagina", () => {
  it("lee pasos, capturas, el «Ojo» y «Ver también»", () => {
    const p = leerPagina(
      readFileSync(path.join(process.cwd(), "tests", "fixtures", "pregunta-del-manual.md"), "utf8"),
      "facturar-un-pedido",
      "facturar",
      1,
    );
    expect(p.pregunta).toBe("¿Cómo facturo un pedido?");
    expect(p.para).toEqual(["admin", "vendedor"]);
    expect(p.pasos).toEqual([
      { texto: "Abrí el pedido y tocá **Facturar**.", imagen: "/manual/facturar-pedido-1.jpg" },
      { texto: "Tocá **Emitir factura**.", imagen: null },
    ]);
    expect(p.ojo).toBe("Una factura emitida no se borra.");
    expect(p.verTambien).toEqual([{ texto: "¿Cómo hago una nota de crédito?", slug: "nota-de-credito" }]);
  });
});
