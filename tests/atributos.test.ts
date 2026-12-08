import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  combinaciones,
  deducirAtributos,
  etiquetaDeAtributos,
  etiquetaPublica,
  normalizarAtributos,
  numeroDelCampo,
  numeroParaElCampo,
  type ValoresDeVariante,
} from "@/lib/catalogo/atributos";
import { medidaEnMetros, medidasEnMetros, metros } from "@/lib/formato";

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
    const c = combinaciones<string | number>([["2600x1830", "2440x1220"], [15, 18], ["Blanco", "Negro"], []]);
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

describe("las medidas en metros para el cliente (8/12/2026)", () => {
  it.each([
    [2600, "2,60"],
    [1830, "1,83"],
    [3050, "3,05"],
    [610, "0,61"],
    [3000, "3"],
    [2155, "2,155"],
    [44, "0,044"],
  ])("%s mm son %s m", (mm, m) => {
    expect(metros(mm)).toBe(m);
  });

  it("arma la medida de una placa y la de una tira", () => {
    expect(medidaEnMetros(2600, 1830)).toBe("2,60 × 1,83 m");
    expect(medidaEnMetros(3050, null)).toBe("3,05 m");
    expect(medidaEnMetros(null, null)).toBe("");
  });

  it("pasa a metros lo escrito en mm y deja los espesores", () => {
    expect(medidasEnMetros("2600 x 1830 mm · 18 mm")).toBe("2,60 × 1,83 m · 18 mm");
    expect(medidasEnMetros("Estándar 1200 x 2400mm — 12.5mm")).toBe("Estándar 1,20 × 2,40 m — 12.5mm");
    expect(medidasEnMetros("Tira de 3,05 m")).toBe("Tira de 3,05 m");
    expect(medidasEnMetros("2,60 m · 450 mm")).toBe("2,60 m · 0,45 m");
  });

  it("la etiqueta de los atributos se vuelve a armar en metros; la escrita a mano, se convierte", () => {
    const v = { largoMm: 2600, anchoMm: 1830, espesorMm: 18, color: "Blanco" };
    const a = ["medida", "espesor", "color"];
    expect(etiquetaPublica("2600 x 1830 mm · 18 mm · Blanco", a, v)).toBe("2,60 × 1,83 m · 18 mm · Blanco");
    expect(etiquetaPublica("Tira de 3,05 m", ["largo"], { largoMm: 3050 })).toBe("Tira de 3,05 m");
    expect(etiquetaPublica("2,40 m · 70 mm · Blanco", ["largo", "ancho", "color"], { largoMm: 2400, anchoMm: 70, color: "Blanco" })).toBe(
      "2,40 m · 0,07 m · Blanco",
    );
  });
});
