import { describe, expect, it } from "vitest";
import { renglonParaWhatsapp } from "@/lib/carrito-mensaje";

describe("el presupuesto por WhatsApp del carrito", () => {
  it("dice la parte de la placa, no «1 placa»", () => {
    expect(
      renglonParaWhatsapp({ descripcion: "Melamina Blanca — 15 mm", cantidad: 1, unidad: "placa", presentacion: "media_largo" }),
    ).toBe("· Melamina Blanca — 15 mm — Media placa, al largo: 1");
    expect(
      renglonParaWhatsapp({ descripcion: "MDF — 18 mm", cantidad: 2, unidad: "placa", presentacion: "1/3-ancho" }),
    ).toBe("· MDF — 18 mm — Un tercio de placa, al ancho: 2");
  });

  it("lo entero sigue con su unidad", () => {
    expect(renglonParaWhatsapp({ descripcion: "Fenólico — 18 mm", cantidad: 3, unidad: "placa", presentacion: null })).toBe(
      "· Fenólico — 18 mm: 3 placas",
    );
  });
});
