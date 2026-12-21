import { describe, expect, it } from "vitest";
import { planillaDeCarga } from "@/lib/reparto/carga";

describe("planillaDeCarga (casos, 67)", () => {
  it("suma lo mismo de varias paradas y cuenta en cuántas va", () => {
    const filas = planillaDeCarga([
      { aLlevar: [{ descripcion: "Contramarco 10 x 70 — 2,74 m", unidad: "unidad", pendiente: 40 }] },
      {
        aLlevar: [
          { descripcion: "Contramarco 10 x 70 — 2,74 m ", unidad: "unidad", pendiente: 25 },
          { descripcion: "Zócalo 15 x 70", unidad: "unidad", pendiente: 10 },
        ],
      },
      { aLlevar: [] },
      { aLlevar: null },
    ]);
    expect(filas).toEqual([
      { descripcion: "Contramarco 10 x 70 — 2,74 m", unidad: "unidad", cantidad: 65, paradas: 2 },
      { descripcion: "Zócalo 15 x 70", unidad: "unidad", cantidad: 10, paradas: 1 },
    ]);
  });

  it("no carga lo que ya salió ni mezcla unidades distintas", () => {
    const filas = planillaDeCarga([
      {
        aLlevar: [
          { descripcion: "Listón 2 x 2", unidad: "m", pendiente: 0 },
          { descripcion: "Listón 2 x 2", unidad: "unidad", pendiente: 3 },
          { descripcion: "Listón 2 x 2", unidad: "m", pendiente: 2.5 },
        ],
      },
    ]);
    expect(filas).toEqual([
      { descripcion: "Listón 2 x 2", unidad: "unidad", cantidad: 3, paradas: 1 },
      { descripcion: "Listón 2 x 2", unidad: "m", cantidad: 2.5, paradas: 1 },
    ]);
  });
});
