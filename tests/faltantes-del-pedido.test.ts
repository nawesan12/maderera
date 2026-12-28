import { describe, expect, it } from "vitest";
import { loQueSeLlevo, porPreparar, propuestaDeFaltante, seLlevoAlgo } from "@/lib/pedidos/faltantes";

/*
 * El faltante desde el pedido (la jornada del depósito, 27/12/2026): «Falta
 * algo» es antes de que salga (lo que queda por preparar) y «Le faltó algo»
 * después (lo que se llevó). Las dos cuentas no se pisan.
 */

const items = [
  { id: "a", variantId: "v-a", descripcion: "MDF 18 mm", cantidad: 8, devuelto: 0 },
  { id: "b", variantId: null, descripcion: "Flete", cantidad: 1, devuelto: 0 },
];

describe("Le faltó algo: lo que se llevó", () => {
  it("con el único remito anulado, no salió nada", () => {
    expect(seLlevoAlgo("preparando", [{ estado: "anulada" }])).toBe(false);
    expect(seLlevoAlgo("preparando", [{ estado: "anulada" }, { estado: "firmada" }])).toBe(true);
    expect(seLlevoAlgo("entregado", [])).toBe(true);
  });

  it("con un remito de 3 sobre 8, se llevó 3 (no 8)", () => {
    expect(loQueSeLlevo(items, [{ orderItemId: "a", pendiente: 5 }])).toEqual([
      { variantId: "v-a", descripcion: "MDF 18 mm", cantidad: 3 },
    ]);
  });

  it("lo devuelto se resta y los renglones en cero no aparecen", () => {
    // 1 devuelta del acopio: quedan 4 por entregar, se llevó 3.
    expect(loQueSeLlevo([{ ...items[0], devuelto: 1 }], [{ orderItemId: "a", pendiente: 4 }])[0].cantidad).toBe(3);
    // Nada salió todavía.
    expect(loQueSeLlevo(items, [{ orderItemId: "a", pendiente: 8 }])).toEqual([]);
  });

  it("la venta del mostrador que se llevó en el momento salió entera", () => {
    expect(loQueSeLlevo(items, [{ orderItemId: "a", pendiente: 8 }], true)[0].cantidad).toBe(8);
  });
});

describe("Falta algo: lo que queda por preparar", () => {
  it("lo ya anotado no puede faltar otra vez", () => {
    expect(porPreparar(5, 2)).toBe(3);
    expect(porPreparar(2, 2)).toBe(0);
  });

  it("si el galpón no alcanza, propone la diferencia y «se vendió sin stock»", () => {
    expect(propuestaDeFaltante(135, 55)).toEqual({ cantidad: 80, motivo: "sin_stock" });
    expect(propuestaDeFaltante(3, -2)).toEqual({ cantidad: 3, motivo: "sin_stock" });
  });

  it("si alcanza, propone una y que elija por qué", () => {
    expect(propuestaDeFaltante(5, 10)).toEqual({ cantidad: 1, motivo: null });
    expect(propuestaDeFaltante(0.5, null)).toEqual({ cantidad: 0.5, motivo: null });
  });
});
