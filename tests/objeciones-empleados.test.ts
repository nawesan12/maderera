import { afterEach, describe, expect, it, vi } from "vitest";
import { buscarVariantes, normalizar, type VarianteLocal } from "@/lib/mostrador/offline/busqueda-local";
import { conNombresDelCatalogo } from "@/lib/mostrador/nombres-del-galpon";
import { mitadYMitad } from "@/lib/mostrador/importes";
import { conSenal, esFallaDeRed, SIN_SENAL } from "@/lib/sin-senal";

// docs/objeciones-de-los-empleados.md

const variante = (id: string, producto: string, medida: string, orden: number): VarianteLocal => ({
  variantId: id,
  sku: id,
  producto,
  medida,
  unidad: "placa",
  sortOrder: orden,
  busqueda: normalizar(`${producto} ${medida} ${id} Placas`),
});

describe("E-02: el nombre que le dicen los carpinteros", () => {
  const indice = [
    variante("MDF-18", "MDF", "1830 x 2600mm 18mm", 1),
    variante("FEN-18", "Fenólico", "1220 x 2440mm 18mm", 2),
    variante("YESO", "Placa de Yeso", "1200 x 2400mm 12,5mm", 3),
  ];

  it("cambia la palabra del galpón por la del catálogo, con o sin tilde ni plural", () => {
    expect(conNombresDelCatalogo("fibrofácil 18")).toBe("mdf 18");
    expect(conNombresDelCatalogo("Multilaminado 18mm")).toBe("fenolico 18mm");
    expect(conNombresDelCatalogo("terciados")).toBe("fenolico");
    expect(conNombresDelCatalogo("placa de durlock")).toBe("placa de yeso");
    expect(conNombresDelCatalogo("melamina blanca")).toBeNull();
  });

  it("el mostrador encuentra «fibrofacil 18» y «multilaminado» sin saber el código", () => {
    expect(buscarVariantes(indice, "fibrofacil 18", 12, undefined, conNombresDelCatalogo).map((v) => v.variantId)).toEqual(["MDF-18"]);
    expect(buscarVariantes(indice, "multilaminado", 12, undefined, conNombresDelCatalogo).map((v) => v.variantId)).toEqual(["FEN-18"]);
    expect(buscarVariantes(indice, "durlock", 12, undefined, conNombresDelCatalogo).map((v) => v.variantId)).toEqual(["YESO"]);
  });

  it("si lo escrito ya encuentra algo, no se cambia nada", () => {
    const conTerciado = [...indice, variante("TER-9", "Terciado", "9mm", 4)];
    expect(buscarVariantes(conTerciado, "terciado", 12, undefined, conNombresDelCatalogo).map((v) => v.variantId)).toEqual(["TER-9"]);
  });
});

describe("E-03: mitad y mitad", () => {
  it("la primera mitad en pesos redondos y la segunda con los centavos", () => {
    expect(mitadYMitad(248566)).toEqual([124283, 124283]);
    expect(mitadYMitad(100001)).toEqual([50001, 50000]);
    expect(mitadYMitad(1234.5)).toEqual([617, 617.5]);
    expect(mitadYMitad(0)).toEqual([0, 0]);
  });
});

describe("E-08, E-14, E-15, E-19: sin señal", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("la falla de red vuelve como un error con palabras, no como la página de error", async () => {
    const r = await conSenal<{ ok?: string; error?: string }>(() => Promise.reject(new TypeError("Failed to fetch")));
    expect(r).toEqual({ error: SIN_SENAL });
    expect(esFallaDeRed(new TypeError("Load failed"))).toBe(true);
  });

  it("sin conexión, cualquier falla es de red", () => {
    vi.stubGlobal("navigator", { onLine: false });
    expect(esFallaDeRed(new Error("lo que sea"))).toBe(true);
  });

  it("un error de verdad sigue su camino y lo que contesta el servidor pasa tal cual", async () => {
    await expect(conSenal(() => Promise.reject(new Error("se rompió")))).rejects.toThrow("se rompió");
    expect(await conSenal<{ ok?: string; error?: string }>(() => Promise.resolve({ ok: "Listo." }))).toEqual({ ok: "Listo." });
  });
});
