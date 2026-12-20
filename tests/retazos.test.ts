import { describe, expect, it } from "vitest";
import { leerMedida, medidaDeRetazo, pideRetazo } from "@/lib/retazos";

describe("leerMedida", () => {
  it("lee la medida como se dice, en milímetros y con el largo primero", () => {
    expect(leerMedida("600x400")).toEqual({ largo: 600, ancho: 400, resto: "" });
    expect(leerMedida("400 x 600")).toEqual({ largo: 600, ancho: 400, resto: "" });
    expect(leerMedida("60 × 40 cm")).toEqual({ largo: 600, ancho: 400, resto: "" });
    expect(leerMedida("1,2 por 0,33 m")).toEqual({ largo: 1200, ancho: 330, resto: "" });
  });
  it("separa el material de las palabras de retazo", () => {
    expect(leerMedida("retazo de melamina blanca 600x400")?.resto).toBe("melamina blanca");
    expect(leerMedida("fenolico 18 mm 900 x 500")?.resto).toBe("fenolico 18");
  });
  it("sin medida, nada", () => {
    expect(leerMedida("melamina blanca")).toBeNull();
    expect(leerMedida("0x400")).toBeNull();
  });
});

describe("pideRetazo", () => {
  it("con las palabras del mostrador", () => {
    expect(pideRetazo("retazo 600x400")).toBe(true);
    expect(pideRetazo("algún retal de mdf")).toBe(true);
    expect(pideRetazo("sobrantes")).toBe(true);
    expect(pideRetazo("fenolico 18")).toBe(false);
  });
});

describe("medidaDeRetazo", () => {
  it("con separador de miles", () => {
    expect(medidaDeRetazo(1200, 330)).toBe("1.200 × 330 mm");
  });
});
