import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  combinaciones,
  deducirAtributos,
  etiquetaDeAtributos,
  normalizarAtributos,
  numeroDelCampo,
  numeroParaElCampo,
  type ValoresDeVariante,
} from "@/lib/catalogo/atributos";

/** Los mismos casos que backend/internal/atributos: la pantalla y Go arman la misma etiqueta. */
const casos = JSON.parse(readFileSync(new URL("../backend/testdata/atributos/casos.json", import.meta.url), "utf8")) as {
  etiquetas: { atributos: string[]; v: ValoresDeVariante; etiqueta: string }[];
  deducir: { unidad: string; vs: ValoresDeVariante[]; atributos: string[] }[];
};

describe("atributos de variante", () => {
  it.each(casos.etiquetas)("etiqueta de $atributos", (c) => {
    expect(etiquetaDeAtributos(c.atributos, c.v)).toBe(c.etiqueta);
  });

  it.each(casos.deducir)("deduce los de $unidad", (c) => {
    expect(deducirAtributos(c.unidad, c.vs)).toEqual(c.atributos);
  });

  it("normaliza: con la medida, largo y ancho sobran", () => {
    expect(normalizarAtributos(["color", "medida", "largo", "x"])).toEqual(["medida", "color"]);
  });

  it("combina 2 medidas × 2 espesores × 2 colores en 8", () => {
    const c = combinaciones([["2600x1830", "2440x1220"], [15, 18], ["Blanco", "Negro"], []]);
    expect(c).toHaveLength(8);
    expect(c[0]).toEqual(["2600x1830", 15, "Blanco"]);
    expect(c[7]).toEqual(["2440x1220", 18, "Negro"]);
    expect(combinaciones([])).toEqual([[]]);
  });
});

describe("números con coma en los campos de la ficha", () => {
  it.each([
    ["2,15", 2.15],
    ["18,5", 18.5],
    ["0,75", 0.75],
    ["12.5", 12.5],
    ["1.830", 1830],
    ["1.250,5", 1250.5],
    ["2600", 2600],
    [" 3,05 ", 3.05],
  ])("«%s» es %s", (texto, n) => {
    expect(numeroDelCampo(texto)).toBe(n);
  });

  it("vacío es null e ilegible es NaN", () => {
    expect(numeroDelCampo("")).toBeNull();
    expect(numeroDelCampo("  ")).toBeNull();
    expect(numeroDelCampo("12,5,3")).toBeNaN();
    expect(numeroDelCampo("abc")).toBeNaN();
  });

  it("precarga con coma y sin puntos de miles", () => {
    expect(numeroParaElCampo(12.5)).toBe("12,5");
    expect(numeroParaElCampo(2600)).toBe("2600");
    expect(numeroParaElCampo(null)).toBe("");
  });
});
