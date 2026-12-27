import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

/**
 * La hoja de corte no tenía «Volver al taller»: el aserradero volvía
 * cerrando la pestaña (jornada del aserradero, 3).
 */
describe("la hoja de corte vuelve al taller", () => {
  it("la página se lo pasa al aserradero", () => {
    const pagina = readFileSync("app/(impresion)/hoja-de-corte/[id]/page.tsx", "utf8");
    expect(pagina).toContain('usuario.staffRole === "aserradero" ? { href: "/taller", texto: "Volver al taller" }');
  });

  it("la hoja lo muestra, fuera de lo que se imprime", () => {
    const hoja = readFileSync("components/cortes/hoja-de-corte.tsx", "utf8");
    const acciones = hoja.slice(hoja.indexOf('className="no-imprimir hc-acciones"'));
    expect(acciones.slice(0, 300)).toContain("volver.texto");
  });

  it("en el tablero del aserradero se abre en la misma pestaña", () => {
    const vista = readFileSync("app/admin/cortes/vista.tsx", "utf8");
    expect(vista).toContain('target={soloMaquina ? undefined : "_blank"}');
  });
});
