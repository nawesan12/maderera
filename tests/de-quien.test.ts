import { describe, expect, it } from "vitest";
import { descripcionDeLasPasadas } from "@/lib/cortes/renglon-del-corte";
import {
  deQuienEsElRecorte,
  fraccionesDelPlano,
  queSeHaceConLaPlaca,
  resumenDeFracciones,
  sobraDelCliente,
} from "@/lib/cortes/de-quien";

// Coherencia del 17/12/2026: el plano del taller y del mostrador decían «Se
// cobra el corte» de una placa cuyo material se vendió en una fracción.
describe("la fracción vendida en el plano", () => {
  const q = { fracciones: ["entera", "1/4-cruz"] };

  it("cada placa dice qué se vende de ella", () => {
    expect(queSeHaceConLaPlaca(false, q, 0)).toBe("Se vende entera");
    expect(queSeHaceConLaPlaca(false, q, 1)).toBe("Se vende ¼ en cruz");
    expect(queSeHaceConLaPlaca(false, { fracciones: ["1/2-largo"] }, 0)).toBe("Se vende ½ a lo largo");
  });

  it("sin la fracción, lo de siempre", () => {
    expect(queSeHaceConLaPlaca(false, {})).toBe("Se cobra el corte");
    expect(queSeHaceConLaPlaca(true, { media: true })).toBe("Se vende la media");
  });

  it("la reposición y la placa del cliente mandan sobre la fracción", () => {
    expect(queSeHaceConLaPlaca(false, { ...q, sinCargo: true }, 1)).toBe("Sin cargo");
    expect(sobraDelCliente(false, { ...q, sinCargo: true }, 1)).toBe(false);
    expect(queSeHaceConLaPlaca(false, { ...q, placaDelCliente: true }, 1)).toBe("Placa del cliente");
  });

  it("lo que sobra de una fracción es del cliente; el resto, al stock", () => {
    expect(sobraDelCliente(false, q, 1)).toBe(true);
    expect(deQuienEsElRecorte(false, q, 1)).toBe(
      "lo que sobra de la fracción es del cliente; el resto de la placa vuelve al stock",
    );
    expect(deQuienEsElRecorte(false, q, 0)).toBe("el recorte se lo lleva el cliente");
    expect(deQuienEsElRecorte(false, {}, 0)).toBe("el recorte queda en la maderera");
  });

  it("solo si son tantas como las placas del plano", () => {
    expect(fraccionesDelPlano(["entera"], 2)).toBeNull();
    expect(fraccionesDelPlano(null, 1)).toBeNull();
    expect(fraccionesDelPlano(["entera", "1/4-cruz"], 2)).toEqual(["entera", "1/4-cruz"]);
  });

  it("el resumen de la tarjeta del taller", () => {
    expect(resumenDeFracciones(["entera", "1/4-cruz", "1/4-cruz"])).toBe("1 entera · 2 × ¼ en cruz");
    expect(resumenDeFracciones(["entera", "entera"])).toBe("2 enteras");
    expect(resumenDeFracciones(null)).toBeNull();
  });
});

describe("el renglón de las pasadas", () => {
  it("se llama igual en el carrito y en el mostrador (como Go)", () => {
    expect(descripcionDeLasPasadas(6)).toBe("Corte a medida · 6 piezas");
    expect(descripcionDeLasPasadas(1)).toBe("Corte a medida · 1 pieza");
    expect(descripcionDeLasPasadas(3, "CRT-5")).toBe("Corte a medida CRT-5 · 3 piezas");
  });
});
