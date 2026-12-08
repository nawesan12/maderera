import { describe, expect, it } from "vitest";
import { fichaTecnicaPublicada } from "@/lib/reglas";
import { responderLocal, type Entendido } from "@/lib/asistente/respuestas";

/**
 * La ficha técnica en el sitio (la clienta, 8/12/2026): una regla de
 * /admin/reglas que arranca apagada y gobierna la tabla de medidas, los
 * documentos, /documentacion, el menú, el sitemap y lo que dice el asistente.
 */
describe("ficha técnica", () => {
  it("arranca apagada y solo «si» la prende", () => {
    expect(fichaTecnicaPublicada({})).toBe(false);
    expect(fichaTecnicaPublicada({ ficha_tecnica: "no" })).toBe(false);
    expect(fichaTecnicaPublicada({ ficha_tecnica: "sí" })).toBe(false);
    expect(fichaTecnicaPublicada({ ficha_tecnica: "si" })).toBe(true);
  });

  it("el asistente no manda a /documentacion si está apagada", () => {
    const leido = { intencion: "documentacion" } as Entendido;
    const vacio = { sucursales: [], envios: [], pagos: [] };
    const apagada = responderLocal(leido, vacio);
    expect(apagada?.enlace).toBeUndefined();
    expect(apagada?.aPersona).toBe(true);
    expect(responderLocal(leido, { ...vacio, documentacion: true })?.enlace?.href).toBe("/documentacion");
  });
});
