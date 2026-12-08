import { describe, expect, it } from "vitest";
import { elegirPorAtributo, gruposDeEleccion, type VarianteElegible } from "@/lib/catalogo/elegir";

const placa = (id: string, largoMm: number, anchoMm: number, espesorMm: number, color: string, agotada = false): VarianteElegible => ({
  id,
  valores: { largoMm, anchoMm, espesorMm, color },
  agotada,
});

// Dos medidas por dos espesores en blanco, y el negro solo en 2600 × 1830 de 18.
const melamina = [
  placa("a", 2600, 1830, 18, "Blanco"),
  placa("b", 2600, 1830, 15, "Blanco", true),
  placa("c", 2440, 1220, 18, "Blanco"),
  placa("d", 2440, 1220, 15, "Blanco"),
  placa("e", 2600, 1830, 18, "Negro"),
];
const atributos = ["medida", "espesor", "color"];

describe("elegir la variante por atributo", () => {
  it("arma un grupo por atributo que cambia, con las medidas en metros y ordenadas", () => {
    const g = gruposDeEleccion(atributos, null, melamina, melamina[0])!;
    expect(g.map((x) => x.nombre)).toEqual(["Medida", "Espesor", "Color"]);
    expect(g[0].opciones.map((o) => o.texto)).toEqual(["2,44 × 1,22 m", "2,60 × 1,83 m"]);
    expect(g[1].opciones.map((o) => o.texto)).toEqual(["15 mm", "18 mm"]);
  });

  it("marca lo que no viene con lo elegido y lo que no tiene stock", () => {
    // Elegida la de 2440 × 1220 de 15: el negro no viene en esa medida.
    const g = gruposDeEleccion(atributos, null, melamina, melamina[3])!;
    const color = g[2].opciones;
    expect(color.find((o) => o.valor === "Negro")?.combina).toBe(false);
    // Elegida la de 2600 × 1830 de 18 blanca: la de 15 (b) está agotada.
    const g2 = gruposDeEleccion(atributos, null, melamina, melamina[0])!;
    expect(g2[1].opciones.find((o) => o.valor === "15 mm")).toMatchObject({ combina: true, agotada: true });
  });

  it("al elegir algo que no combina, salta a la que conserva más cosas", () => {
    // Desde la 2440 × 1220 de 15 blanca, «Negro» lleva a la única negra.
    expect(elegirPorAtributo(atributos, melamina, melamina[3], "color", "Negro").id).toBe("e");
    // Desde la negra, «2440 × 1220» conserva el 18 y pasa a blanca.
    expect(elegirPorAtributo(atributos, melamina, melamina[4], "medida", "2440 x 1220 mm").id).toBe("c");
    // Y lo que combina, conserva todo lo demás.
    expect(elegirPorAtributo(atributos, melamina, melamina[0], "espesor", "15 mm").id).toBe("b");
  });

  it("vuelve a la lista de etiquetas cuando no se puede elegir por atributo", () => {
    expect(gruposDeEleccion(atributos, null, [melamina[0]], melamina[0])).toBeNull();
    expect(gruposDeEleccion([], null, melamina, melamina[0])).toBeNull();
    // Solo por medida, varias quedan iguales: no se sabría cuál es cuál.
    expect(gruposDeEleccion(["medida"], null, melamina, melamina[0])).toBeNull();
    // Lo que no cambia no arma grupo: dos blancas, solo por color, no se eligen.
    expect(gruposDeEleccion(["color"], null, melamina.slice(0, 2), melamina[0])).toBeNull();
    // Una sin el valor de un atributo que cambia.
    const sinColor = [...melamina, placa("f", 2440, 1220, 18, "")];
    expect(gruposDeEleccion(atributos, null, sinColor, melamina[0])).toBeNull();
  });

  it("titula el libre con su nombre", () => {
    const latas = [
      { id: "1", valores: { libre: "1 litro" }, agotada: false },
      { id: "4", valores: { libre: "4 litros" }, agotada: false },
    ];
    expect(gruposDeEleccion(["libre"], "Presentación", latas, latas[0])![0].nombre).toBe("Presentación");
  });
});
