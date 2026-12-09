import { describe, expect, it } from "vitest";
import { enlaceSeguro, estaVacio, fotosDelTexto, idDeYoutube, partirMarcas } from "@/lib/bloques/bloques";

/*
 * Lo que comparten el editor y la vista de bloques. La validación de verdad
 * está en Go (internal/bloques); esto es lo que la vista vuelve a mirar
 * porque también arma lo que todavía no se guardó.
 */

describe("partirMarcas", () => {
  it("arma negrita, cursiva y enlaces", () => {
    expect(partirMarcas("Vinieron **cuarenta** personas a _ver_ [el catálogo](/catalogo).")).toEqual([
      { texto: "Vinieron " },
      { texto: "cuarenta", negrita: true },
      { texto: " personas a " },
      { texto: "ver", cursiva: true },
      { texto: " " },
      { texto: "el catálogo", enlace: "/catalogo" },
      { texto: "." },
    ]);
  });

  it("un enlace que no es seguro queda como texto", () => {
    const t = partirMarcas("[clic](javascript:alert(1))");
    expect(t.every((x) => !x.enlace)).toBe(true);
    expect(t.map((x) => x.texto).join("")).toContain("clic");
  });

  it("un guion bajo dentro de una dirección no es cursiva", () => {
    expect(partirMarcas("[acá](https://ejemplo.com/un_archivo_largo)")).toEqual([
      { texto: "acá", enlace: "https://ejemplo.com/un_archivo_largo" },
    ]);
    expect(partirMarcas("snake_case_ok")).toEqual([{ texto: "snake_case_ok" }]);
  });
});

describe("enlaceSeguro", () => {
  it("acepta los del sitio y los completos, y completa www.", () => {
    expect(enlaceSeguro("/catalogo?cat=seco")).toBe("/catalogo?cat=seco");
    expect(enlaceSeguro("https://mjbj.com.ar")).toBe("https://mjbj.com.ar");
    expect(enlaceSeguro("www.mjbj.com.ar")).toBe("https://www.mjbj.com.ar");
  });

  it("rechaza lo demás", () => {
    for (const malo of ["javascript:alert(1)", "//otro.sitio", "/\\otro", "https://localhost", "con espacios", "mailto:a@b.com"]) {
      expect(enlaceSeguro(malo), malo).toBeNull();
    }
  });
});

describe("idDeYoutube", () => {
  it("saca el id de cualquier enlace de YouTube", () => {
    for (const v of [
      "dQw4w9WgXcQ",
      "https://youtu.be/dQw4w9WgXcQ",
      "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=1",
      "youtube.com/shorts/dQw4w9WgXcQ",
    ]) {
      expect(idDeYoutube(v), v).toBe("dQw4w9WgXcQ");
    }
    expect(idDeYoutube("https://vimeo.com/123")).toBeNull();
    expect(idDeYoutube("https://evil.com/watch?v=dQw4w9WgXcQ")).toBeNull();
  });
});

describe("estaVacio y fotosDelTexto", () => {
  it("dicen qué no se publica y qué fotos usa el texto", () => {
    expect(estaVacio({ id: "a", tipo: "parrafo", texto: "  " })).toBe(true);
    expect(estaVacio({ id: "a", tipo: "separador" })).toBe(false);
    expect(
      fotosDelTexto([
        { id: "a", tipo: "foto", url: "/subidas/1.webp" },
        { id: "b", tipo: "galeria", fotos: ["/subidas/1.webp", "/subidas/2.webp"] },
      ]),
    ).toEqual(["/subidas/1.webp", "/subidas/2.webp"]);
  });
});
