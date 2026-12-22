import { describe, expect, it } from "vitest";
import { avisoDeLargo } from "@/lib/sitio/editables/largo";

describe("avisoDeLargo (casos del contenido, 13)", () => {
  it("no avisa un título parecido al original", () => {
    expect(avisoDeLargo("Cortes a medida", "Cortes a medida en el día", "texto")).toBeNull();
  });
  it("avisa un título que pasó a ser una oración", () => {
    expect(
      avisoDeLargo("Cortes a medida", "Cortamos tus placas a medida en el día y te las llevamos a tu casa", "texto"),
    ).toMatch(/celular/);
  });
  it("un título corto nunca avisa, aunque crezca mucho en proporción", () => {
    expect(avisoDeLargo("Ver", "Ver todo el catálogo", "texto")).toBeNull();
  });
  it("un párrafo avisa recién al doble y con más de 400 letras", () => {
    const original = "a".repeat(300);
    expect(avisoDeLargo(original, "a".repeat(500), "parrafo")).toBeNull();
    expect(avisoDeLargo(original, "a".repeat(650), "parrafo")).toMatch(/doble/);
  });
  it("los enlaces, las fotos y los interruptores no se miden", () => {
    expect(avisoDeLargo("/catalogo", "/catalogo?buscar=" + "x".repeat(200), "enlace")).toBeNull();
  });
});
