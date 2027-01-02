import { describe, expect, it } from "vitest";
import { montoEnVista, presentarPrecio } from "@/lib/precios/vista";
import { cuentaEnVista } from "@/lib/cortes/sin-iva";

/*
 * El profesional ve la misma base en todos lados (2/1/2027): la ficha le
 * mostraba el precio sin IVA y el selector de placas de /corte, el carrito y
 * los PDF, con IVA y sin decirlo.
 */
describe("la misma base que la ficha", () => {
  it("el carrito y /corte dan el mismo neto que el número grande de la ficha", () => {
    for (const [final, alicuota] of [
      [48400, 21],
      [11050, 10.5],
      [12345.67, 21],
    ] as const) {
      const ficha = presentarPrecio(final, alicuota, "neto").principal;
      expect(montoEnVista(final, alicuota, "neto")).toBe(ficha);
      // Y al público, el final tal cual.
      expect(montoEnVista(final, alicuota, "final")).toBe(final);
    }
  });

  it("la cuenta del corte va sin IVA con la misma regla que el PDF", () => {
    const final = {
      subtotalMaterial: 48400,
      precioPorPasada: 1320,
      subtotalCorte: 5280,
      precioPorMetroCanto: 1210,
      subtotalCanto: 12100,
      total: 65780,
      pasadas: 4,
    };
    const neto = cuentaEnVista(final, 21, "neto");
    // Los mismos números que cortes.GrupoSinIva en Go (grupo_sin_iva_test.go).
    expect(neto).toMatchObject({
      subtotalMaterial: 40000,
      precioPorPasada: 1090.91,
      subtotalCorte: 4363.64,
      precioPorMetroCanto: 1000,
      subtotalCanto: 10000,
      total: 54363.64,
      pasadas: 4,
    });
    // Al público no le cambia nada.
    expect(cuentaEnVista(final, 21, "final")).toBe(final);
  });

  it("el material va a la alícuota de la placa; el corte, al 21", () => {
    const neto = cuentaEnVista(
      { subtotalMaterial: 11050, precioPorPasada: 1210, subtotalCorte: 1210, precioPorMetroCanto: 0, subtotalCanto: 0, total: 12260 },
      10.5,
      "neto",
    );
    expect(neto.subtotalMaterial).toBe(10000);
    expect(neto.subtotalCorte).toBe(1000);
    expect(neto.total).toBe(11000);
  });
});
