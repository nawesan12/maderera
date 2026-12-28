import { describe, expect, it } from "vitest";
import { cobroDelPedido } from "@/app/admin/pedidos/cobro";

// Lo de más queda a favor solo en el pedido a cuenta corriente con cliente:
// su recibo va a la cuenta (Go, topeDelCobro). El de contado no lo cobra, y
// el diálogo ofrecía «Dejar $ X a favor» igual (revisión del 28/12).
describe("cobroDelPedido: lo de más", () => {
  it("a cuenta corriente y con cliente, queda a favor", () => {
    const c = cobroDelPedido({ numero: "PED-1", total: 100000, sinCobrar: null, customerId: "c1", saldoCliente: 150000 });
    expect(c.aFavor).toBe(true);
    expect(c.aCobrar).toBe(100000);
  });
  it("de contado, no", () => {
    expect(cobroDelPedido({ numero: "PED-2", total: 100000, sinCobrar: 60000, customerId: "c1" }).aFavor).toBe(false);
  });
  it("el partido, no", () => {
    expect(cobroDelPedido({ numero: "PED-3", total: 100000, sinCobrar: null, aCuenta: 40000, customerId: "c1" }).aFavor).toBe(
      false,
    );
  });
  it("sin cliente, no", () => {
    expect(cobroDelPedido({ numero: "PED-4", total: 100000, sinCobrar: null }).aFavor).toBe(false);
  });
});
