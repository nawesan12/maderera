import { describe, expect, it } from "vitest";
import { enlaceATextos, rutaDelSitio } from "@/lib/sitio/editar";

/**
 * La dirección que abre la vista previa del editor de textos (`?ver=`) es
 * siempre del sitio (revisión de seguridad, 22/12/2026): `/\t/malo.com`
 * pasaba el control viejo, y el navegador saca el tabulador y abre
 * `//malo.com`.
 */
describe("rutaDelSitio", () => {
  it("deja pasar las direcciones del sitio", () => {
    expect(rutaDelSitio("/")).toBe("/");
    expect(rutaDelSitio("/catalogo/placa-mdf-18?color=blanco#fotos")).toBe("/catalogo/placa-mdf-18?color=blanco#fotos");
    expect(rutaDelSitio("/sucursales/aserradero")).toBe("/sucursales/aserradero");
  });

  it("rechaza lo que sale del origen", () => {
    for (const mala of [
      "/\t/malo.com",
      "/\n/malo.com",
      "/\r/malo.com",
      "/\u0000/malo.com",
      "//malo.com",
      "/\\malo.com",
      "/\\/malo.com",
      "\\/malo.com",
      "https://malo.com",
      "javascript:alert(1)",
      " /malo",
      "",
    ]) {
      expect(rutaDelSitio(mala), JSON.stringify(mala)).toBeUndefined();
    }
    expect(rutaDelSitio(undefined)).toBeUndefined();
    expect(rutaDelSitio(null)).toBeUndefined();
  });

  it("el enlace de «Editar esta página» solo lleva una del sitio en ?ver=", () => {
    expect(enlaceATextos("portada", "/catalogo")).toBe("/admin/contenido/textos?seccion=portada&ver=%2Fcatalogo");
    expect(enlaceATextos("portada", "/\t/malo.com")).toBe("/admin/contenido/textos?seccion=portada");
    expect(enlaceATextos("portada", "//malo.com")).toBe("/admin/contenido/textos?seccion=portada");
  });
});
