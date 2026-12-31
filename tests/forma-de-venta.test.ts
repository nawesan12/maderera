import { describe, expect, it } from "vitest";
import {
  admiteMedia,
  descripcionConPresentacion,
  factorDeStock,
  precioDeLinea,
  precioDeMedia,
  presentacionDeMitad,
  unidadDeLinea,
  unidadesDeStock,
  nombreDePresentacion,
  precioDeFraccion,
  presentacionDeClave,
  presentacionesDe,
  baseDe,
  descripcionSinPresentacion,
  fraccionesQueVende,
  orientacionDe,
  presentacionDe,
  type Presentacion,
  type ProductoQueSeVende,
} from "@/lib/ventas/forma-de-venta";
import { fraccionDePlaca } from "@/lib/cortes/placa";

const mdf: ProductoQueSeVende = {
  unit: "placa",
  formaDeVenta: "entera_o_media",
  precioMediaPct: 55,
  largoMm: 2750,
  anchoMm: 1830,
};

const fenolico: ProductoQueSeVende = { ...mdf, formaDeVenta: "entera" };
const porM2: ProductoQueSeVende = { ...mdf, formaDeVenta: "metro_cuadrado" };

/**
 * La nota de la clienta del 30/9/2026: hay placas que se venden solo enteras,
 * otras enteras o por la mitad, y otras por metro cuadrado.
 *
 * Lo que se cuida acá es que el precio y el stock no se crucen: la media vale
 * su porcentaje —editable por producto— pero descuenta siempre media placa.
 */
describe("media placa", () => {
  it("vale el porcentaje cargado en el producto, redondeado al peso", () => {
    expect(precioDeMedia(100_000, 55)).toBe(55_000);
    expect(precioDeMedia(99_999, 50)).toBe(50_000);
    expect(precioDeLinea(100_000, mdf, "media_largo")).toBe(55_000);
  });

  it("descuenta media placa del stock, valga lo que valga", () => {
    expect(factorDeStock(mdf, "media_ancho")).toBe(0.5);
    expect(unidadesDeStock(3, factorDeStock(mdf, "media_largo"))).toBe(1.5);
  });

  it("no existe en una placa que se vende solo entera", () => {
    expect(admiteMedia(fenolico)).toBe(false);
    // Si igual llega una media, la línea se cobra y descuenta como entera.
    expect(precioDeLinea(100_000, fenolico, "media_largo")).toBe(100_000);
    expect(factorDeStock(fenolico, "media_largo")).toBe(1);
  });

  it("solo aplica a las placas", () => {
    const zocalo: ProductoQueSeVende = { ...mdf, unit: "metro_lineal" };
    expect(admiteMedia(zocalo)).toBe(false);
    expect(factorDeStock(zocalo, "media_largo")).toBe(1);
  });

  it("se nombra en el renglón", () => {
    expect(descripcionConPresentacion("MDF 18 mm — 2,75 × 1,83", "media_largo")).toBe(
      "MDF 18 mm — 2,75 × 1,83 — Media placa, al largo",
    );
    expect(descripcionConPresentacion("MDF 18 mm", null)).toBe("MDF 18 mm");
  });

  it("el corte sobre media placa cobra el mismo porcentaje que la venta suelta", () => {
    expect(fraccionDePlaca("largo", 55)).toBe(0.55);
    expect(fraccionDePlaca(null, 55)).toBe(1);
    // Sin porcentaje, la mitad: lo que hacía siempre.
    expect(fraccionDePlaca("ancho")).toBe(0.5);
    expect(presentacionDeMitad("ancho")).toBe("media_ancho");
    expect(presentacionDeMitad(null)).toBe(null);
  });
});

describe("placa por metro cuadrado", () => {
  it("se vende en m² con el precio de lista tal cual", () => {
    expect(unidadDeLinea(porM2)).toBe("metro_cuadrado");
    expect(precioDeLinea(9_800, porM2, null)).toBe(9_800);
  });

  it("descuenta del stock la fracción de placa que son esos m²", () => {
    // 2,75 × 1,83 = 5,0325 m²: diez m² son casi dos placas.
    expect(unidadesDeStock(10, factorDeStock(porM2, null))).toBe(1.987);
    // Una placa entera en m² descuenta exactamente una placa.
    expect(unidadesDeStock(5.0325, factorDeStock(porM2, null))).toBe(1);
  });

  it("sin medidas no se puede convertir y no se inventa", () => {
    expect(() =>
      factorDeStock({ ...porM2, largoMm: null, anchoMm: null }, null),
    ).toThrow(/largo y ancho/);
  });
});

/**
 * Las fracciones de la clienta (8/12/2026), con la misma tabla que
 * backend/internal/fraccion: la calculadora, el carrito, el mostrador y la
 * ficha cobran lo mismo por el mismo pedazo de placa.
 */
describe("fracciones de placa", () => {
  const melamina: ProductoQueSeVende = { ...mdf, precioMediaPct: 62.5 };

  it("cuestan su parte con un 25 % encima, al peso y nunca más que la entera", () => {
    const tabla: [Presentacion, number][] = [
      ["media_largo", 6250],
      ["1/3-largo", 4167],
      ["2/3-ancho", 8333],
      ["1/4-cruz", 3125],
      ["3/4-ancho", 9375],
    ];
    for (const [p, quiere] of tabla) expect(precioDeLinea(10_000, melamina, p)).toBe(quiere);
    expect(precioDeFraccion(10_000, 0.75, 90)).toBe(10_000);
    // El cuarto en cruz de una melamina de $ 96.500: $ 30.156 (Go, cortes.ArmarCompra).
    expect(precioDeLinea(96_500, melamina, "1/4-cruz")).toBe(30_156);
  });

  it("descuentan su parte del stock", () => {
    expect(factorDeStock(melamina, "1/3-ancho")).toBeCloseTo(1 / 3);
    expect(factorDeStock(melamina, "1/4-cruz")).toBe(0.25);
  });

  it("se ofrecen las que vende el producto, la media siempre", () => {
    expect(presentacionesDe(["1/2"])).toEqual(["media_largo", "media_ancho"]);
    expect(presentacionesDe(["1/2", "1/4"])).toEqual(["media_largo", "media_ancho", "1/4-largo", "1/4-ancho", "1/4-cruz"]);
    expect(presentacionDeClave("1/2-ancho")).toBe("media_ancho");
    expect(presentacionDeClave("1/4-cruz")).toBe("1/4-cruz");
    expect(presentacionDeClave("entera")).toBeNull();
    expect(nombreDePresentacion("2/3-largo")).toBe("Dos tercios de placa, a lo largo");
  });
});

/** El selector de fracción del renglón (31/12/2026). */
describe("el pedazo de la placa en el renglón", () => {
  it("ofrece la media siempre y las demás si el producto las tiene", () => {
    expect(fraccionesQueVende([])).toEqual(["1/2"]);
    expect(fraccionesQueVende(["3/4", "1/3"])).toEqual(["1/2", "1/3", "3/4"]);
  });
  it("arma la presentación con el lado, y la cruz solo para el cuarto", () => {
    expect(presentacionDe("1/2", "largo")).toBe("media_largo");
    expect(presentacionDe("1/2", "cruz")).toBe("media_largo");
    expect(presentacionDe("1/4", "cruz")).toBe("1/4-cruz");
    expect(presentacionDe("2/3", "ancho")).toBe("2/3-ancho");
    expect(presentacionDe(null, "ancho")).toBeNull();
    expect(baseDe("1/3-ancho")).toBe("1/3");
    expect(orientacionDe("media_ancho")).toBe("ancho");
  });
  it("cambia la fracción del final de la descripción", () => {
    expect(descripcionSinPresentacion("MDF 18 — Media placa, al largo")).toBe("MDF 18");
    expect(descripcionSinPresentacion("MDF 18")).toBe("MDF 18");
  });
});
