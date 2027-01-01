import { describe, expect, it } from "vitest";
import { descripcionDeLasPasadas } from "@/lib/cortes/renglon-del-corte";
import {
  deQuienEsElRecorte,
  fraccionesDelPlano,
  medidaDeLaFraccion,
  queSeHaceConLaPlaca,
  recorteDeLaFraccion,
  resumenDeFracciones,
  sobraDelCliente,
  sobraVuelveAlStock,
} from "@/lib/cortes/de-quien";

// Recorrido del taller del 1/1/2027: de una fracción, cada recorte dice si es
// del cliente (adentro de la fracción) o vuelve al stock (el resto de la
// placa), con la misma medida que usa Go.
describe("de quién es cada recorte de una fracción", () => {
  const plano = { placaLargo: 2600, placaAncho: 1830, anchoSierra: 5 };
  it("mide la fracción como Go", () => {
    expect(medidaDeLaFraccion("1/2-largo", 2600, 1830, 5)).toEqual({ largo: 2600, ancho: 912 });
    expect(medidaDeLaFraccion("1/3-ancho", 2600, 1830, 5)).toEqual({ largo: 863, ancho: 1830 });
    expect(medidaDeLaFraccion("2/3-ancho", 2600, 1830, 5)).toEqual({ largo: 1732, ancho: 1830 });
    expect(medidaDeLaFraccion("1/4-cruz", 2600, 1830, 5)).toEqual({ largo: 1297, ancho: 912 });
    expect(medidaDeLaFraccion("entera", 2600, 1830, 5)).toBeNull();
  });
  it("CRT-10: la media que queda vuelve al stock y la punta es del cliente", () => {
    expect(recorteDeLaFraccion({ x: 0, y: 905, ancho: 2600, alto: 925 }, "1/2-largo", plano)).toBe("stock");
    expect(recorteDeLaFraccion({ x: 2410, y: 0, ancho: 190, alto: 900 }, "1/2-largo", plano)).toBe("cliente");
    expect(recorteDeLaFraccion({ x: 0, y: 0, ancho: 10, alto: 10 }, "entera", plano)).toBeNull();
  });
  it("en la hoja, lo que deja el primer corte vuelve al stock", () => {
    expect(sobraVuelveAlStock({ delPaso: null, nivel: 2 }, "1/3-ancho")).toBe(true);
    expect(sobraVuelveAlStock({ delPaso: 1, nivel: 3 }, "1/3-ancho")).toBe(false);
    expect(sobraVuelveAlStock({ delPaso: 1, nivel: 2 }, "1/4-cruz")).toBe(true);
    expect(sobraVuelveAlStock({ delPaso: 1, nivel: 2 }, "1/2-largo")).toBe(false);
  });
});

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
