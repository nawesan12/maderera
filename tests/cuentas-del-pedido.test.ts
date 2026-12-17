import { describe, expect, it } from "vitest";
import { cuentasDelPedido, nombreDelDescuento } from "@/lib/cuenta/cuentas-del-pedido";

describe("cuentasDelPedido (H209)", () => {
  it("con el descuento repartido en los renglones, el subtotal es el de antes del descuento (M2S2-116)", () => {
    // PED-1216: 40 × 26.010 + 60 × 7.740 + 10 × 83.430. Subtotal − descuento = total.
    const c = cuentasDelPedido({ sumaRenglones: 2_339_100, descuento: 259_900, costoEnvio: 0, total: 2_339_100 });
    expect(c).toEqual({ subtotal: 2_599_000, ahorro: 259_900, restaElAhorro: true, enLosPrecios: true });
  });
  it("si los números no cierran, no resta", () => {
    const c = cuentasDelPedido({ sumaRenglones: 1_000, descuento: 100, costoEnvio: 0, total: 950 });
    expect(c).toEqual({ subtotal: 1_000, ahorro: 100, restaElAhorro: false, enLosPrecios: false });
  });
  it("con el descuento sobre el total lo resta en su línea", () => {
    const c = cuentasDelPedido({ sumaRenglones: 18_000, descuento: 1_800, costoEnvio: 500, total: 16_700 });
    expect(c).toEqual({ subtotal: 18_000, ahorro: 1_800, restaElAhorro: true, enLosPrecios: false });
  });
  it("sin descuento", () => {
    expect(cuentasDelPedido({ sumaRenglones: 100, descuento: 0, costoEnvio: 0, total: 100 })).toEqual({
      subtotal: 100,
      ahorro: 0,
      restaElAhorro: false,
      enLosPrecios: false,
    });
  });
  it("la tienda desde el 17/12/2026: el 10 % por efectivo en los precios y el envío aparte", () => {
    // 2 × 28.328,40 = 56.656,80 cobrados; sin el descuento eran 62.952.
    const c = cuentasDelPedido({ sumaRenglones: 56_656.8, descuento: 6_295.2, costoEnvio: 5_000, total: 61_656.8 });
    expect(c).toEqual({ subtotal: 62_952, ahorro: 6_295.2, restaElAhorro: true, enLosPrecios: true });
  });
  it("el renglón del descuento dice cuál es", () => {
    expect(nombreDelDescuento("10% por transferencia")).toBe("10% por transferencia");
    expect(nombreDelDescuento(null)).toBe("Descuento");
  });
});
