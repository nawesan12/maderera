import { describe, expect, it } from "vitest";
import { problemaDeLaFoto } from "@/lib/imagenes/preparar";

const MB = 1024 * 1024;

describe("problemaDeLaFoto (casos del contenido, 3)", () => {
  it("una JPG o una WebP preparadas pasan", () => {
    expect(problemaDeLaFoto({ type: "image/jpeg", size: 3 * MB, name: "IMG_1.jpg" })).toBeNull();
    expect(problemaDeLaFoto({ type: "image/webp", size: 1 * MB, name: "IMG_1.webp" })).toBeNull();
  });
  it("una HEIC que el navegador no pudo abrir dice qué hacer", () => {
    expect(problemaDeLaFoto({ type: "image/heic", size: 12 * MB, name: "IMG_1.HEIC" })).toMatch(/iPhone/);
    // Windows no siempre declara el tipo: se reconoce por el nombre.
    expect(problemaDeLaFoto({ type: "", size: 4 * MB, name: "IMG_2.heic" })).toMatch(/iPhone/);
  });
  it("lo que no es una foto, no", () => {
    expect(problemaDeLaFoto({ type: "application/pdf", size: MB, name: "promo.pdf" })).toMatch(/no es una foto/);
  });
  it("una que no se pudo achicar y pasa de 8 MB, no", () => {
    expect(problemaDeLaFoto({ type: "image/png", size: 9 * MB, name: "gigante.png" })).toMatch(/pesada/);
  });
});
