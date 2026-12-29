import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { dondeSeAnulanLosRecibos, RECIBOS_DEL_PEDIDO, seAnulanEnElPedido } from "@/lib/pedidos/recibos";

/**
 * Cancelar un pedido sin cliente que tiene un recibo vivo (recorrido del
 * 29/12/2026): el diálogo decía «primero anulalo» con «Ir a la ficha del
 * cliente», y un pedido sin cliente no tiene ficha. Ahora el recibo se anula
 * desde la ficha del pedido y el diálogo lleva ahí.
 */
describe("dónde se anula el recibo que frena la cancelación", () => {
  it("con cliente, en su ficha (también para quien no maneja plata: es un enlace)", () => {
    expect(dondeSeAnulanLosRecibos({ customerId: "c-1", manejaPlata: true })).toEqual({ en: "cliente", href: "/admin/clientes/c-1" });
    expect(dondeSeAnulanLosRecibos({ customerId: "c-1", manejaPlata: false })).toEqual({ en: "cliente", href: "/admin/clientes/c-1" });
    expect(seAnulanEnElPedido({ customerId: "c-1", manejaPlata: true })).toBe(false);
  });

  it("sin cliente, en la ficha del pedido, para quien maneja plata", () => {
    expect(dondeSeAnulanLosRecibos({ customerId: null, manejaPlata: true })).toEqual({ en: "pedido" });
    expect(seAnulanEnElPedido({ customerId: null, manejaPlata: true })).toBe(true);
  });

  it("sin cliente y sin manejar plata, ningún botón", () => {
    expect(dondeSeAnulanLosRecibos({ customerId: null, manejaPlata: false })).toBeNull();
    expect(seAnulanEnElPedido({ customerId: undefined, manejaPlata: false })).toBe(false);
  });
});

describe("la ficha del pedido y el diálogo de cancelar", () => {
  const ficha = readFileSync("app/admin/pedidos/[id]/page.tsx", "utf8");
  const acciones = readFileSync("app/admin/pedidos/acciones.tsx", "utf8");

  it("la ficha ofrece el mismo «Anular» que la del cliente, en el bloque de recibos", () => {
    expect(ficha).toContain('import { AnularRecibo } from "@/components/cobros/anular-recibo"');
    expect(ficha).toContain("id={RECIBOS_DEL_PEDIDO}");
    expect(ficha).toMatch(/anulaRecibos && r\.estado !== "anulado" && \(\s*<AnularRecibo/);
    expect(ficha).toContain("manejaPlata={manejaPlata}");
  });

  it("el diálogo no ofrece la ficha del cliente sin cliente, y lleva a los recibos", () => {
    expect(acciones).toContain('anulaEn?.en === "cliente"');
    expect(acciones).toContain('anulaEn?.en === "pedido"');
    expect(acciones).not.toMatch(/recibos\.length > 0 && customerId &&/);
    expect(acciones).toContain("#${RECIBOS_DEL_PEDIDO} [data-anular-recibo]");
    expect(readFileSync("components/cobros/anular-recibo.tsx", "utf8")).toContain("data-anular-recibo");
    expect(RECIBOS_DEL_PEDIDO).toBe("recibos-del-pedido");
  });
});
