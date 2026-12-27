import { describe, expect, it } from "vitest";
import { diaCortoDeEntrega, estaAtrasado, mensajeDeDemora } from "@/lib/entregas/atraso";

/**
 * «31 pedidos atrasados» del inicio abre el tablero con los mismos 31: el
 * criterio de Go (`otrosPendientes`), el día comprometido ya pasado y el
 * pedido sin entregar ni cancelar (docs/la-tarde-de-la-duena.md).
 */
describe("un pedido atrasado", () => {
  const hoy = "2026-12-27";

  it("es el que tenía un día que ya pasó y sigue sin entregar", () => {
    expect(estaAtrasado({ estado: "pendiente", entregarEl: "2026-12-24" }, hoy)).toBe(true);
    expect(estaAtrasado({ estado: "listo", entregarEl: "2026-12-26" }, hoy)).toBe(true);
  });

  it("para hoy, sin día, entregado o cancelado no lo está", () => {
    expect(estaAtrasado({ estado: "pendiente", entregarEl: hoy }, hoy)).toBe(false);
    expect(estaAtrasado({ estado: "pendiente", entregarEl: null }, hoy)).toBe(false);
    expect(estaAtrasado({ estado: "entregado", entregarEl: "2026-12-01" }, hoy)).toBe(false);
    expect(estaAtrasado({ estado: "cancelado", entregarEl: "2026-12-01" }, hoy)).toBe(false);
  });

  it("dice el día corto y el aviso lleva el número", () => {
    expect(diaCortoDeEntrega("2026-12-04")).toBe("4/12");
    const m = mensajeDeDemora("Ana Gómez", "PED-28912", true);
    expect(m).toContain("PED-28912");
    expect(m).toContain("listo para retirar");
    expect(mensajeDeDemora("Ana Gómez", "PED-1", false)).toContain("en camino");
  });
});
