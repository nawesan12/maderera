import { describe, expect, it } from "vitest";
import { mismaDireccionQue } from "@/lib/reparto/misma-direccion";

describe("dos pedidos a la misma dirección (casos del portal y el reparto, 20)", () => {
  it("marca la parada que repite la dirección de una anterior", () => {
    expect(
      mismaDireccionQue(["Alem 1234, Mar del Plata", "Colón 50", "alem 1234 mar del plata", "ALEM  1234. Mar del Plata"]),
    ).toEqual([null, null, 1, 1]);
  });

  it("sin dirección no se junta con nada", () => {
    expect(mismaDireccionQue([null, "", null, "Colón 50"])).toEqual([null, null, null, null]);
  });

  it("las tildes no separan", () => {
    expect(mismaDireccionQue(["Güemes 300", "Guemes 300"])).toEqual([null, 1]);
  });
});
