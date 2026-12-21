import { describe, expect, it } from "vitest";
import { buscarVariantes, normalizar, type VarianteLocal } from "@/lib/mostrador/offline/busqueda-local";
import { cuantoFalta, metros } from "@/lib/mantenimiento";

/* Casos de la cuarta tanda, O: el galpón y las máquinas. */

const variante = (id: string, sku: string, codigoBarras: string | null): VarianteLocal => ({
  variantId: id,
  sku,
  producto: "Fenólico",
  medida: "2440 x 1220 mm · 12 mm",
  unidad: "placa",
  sortOrder: 1,
  busqueda: normalizar(`Fenólico 2440 x 1220 mm 12 mm ${sku}`),
  codigoBarras,
});

describe("el lector de código de barras en el mostrador (76)", () => {
  it("el número de la caja encuentra esa medida con la copia local", () => {
    const indice = [variante("a", "FEN-12", "7791234567898"), variante("b", "FEN-18", null)];
    expect(buscarVariantes(indice, "7791234567898").map((v) => v.variantId)).toEqual(["a"]);
  });

  it("un número que no es de ninguna caja no encuentra nada", () => {
    expect(buscarVariantes([variante("a", "FEN-12", "7791234567898")], "7790000000000")).toEqual([]);
  });

  it("la copia vieja sin el código busca como siempre", () => {
    const indice = [variante("a", "FEN-12", null)];
    expect(buscarVariantes(indice, "fen-12").map((v) => v.variantId)).toEqual(["a"]);
  });
});

describe("cuánto le falta a la sierra (78)", () => {
  it("dice los metros que faltan o los que se pasó", () => {
    expect(cuantoFalta({ metros: 720, cadaMetros: 800 })).toBe("faltan 80 m");
    expect(cuantoFalta({ metros: 3.03, cadaMetros: 3 })).toBe("toca hoy");
    expect(cuantoFalta({ metros: 950, cadaMetros: 800 })).toBe("pasada por 150 m");
    expect(cuantoFalta({ metros: 0, cadaMetros: 20 })).toBe("faltan 20 m");
  });

  it("con decimales solo por debajo de 100", () => {
    expect(metros(12.46)).toBe("12,5 m");
    expect(metros(1234.6)).toBe("1.235 m");
  });
});
