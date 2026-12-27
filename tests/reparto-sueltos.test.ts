import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { agruparSueltos } from "@/lib/reparto/sueltos";

describe("Sumar un pedido al viaje", () => {
  it("pone primero los listos para cargar, por día de entrega", () => {
    const g = agruparSueltos([
      { numero: "PED-3", estado: "pendiente", entregarEl: "2026-12-28" },
      { numero: "PED-10", estado: "listo", entregarEl: null },
      { numero: "PED-2", estado: "listo", entregarEl: "2026-12-29" },
      { numero: "PED-1", estado: "preparando", entregarEl: null },
      { numero: "PED-9", estado: "listo", entregarEl: "2026-12-28" },
    ]);
    expect(g.listos.map((p) => p.numero)).toEqual(["PED-9", "PED-2", "PED-10"]);
    expect(g.resto.map((p) => p.numero)).toEqual(["PED-3", "PED-1"]);
  });

  it("la lista los marca y separa", () => {
    const fuente = readFileSync("app/admin/reparto/viajes.tsx", "utf8");
    expect(fuente).toContain('<optgroup label="Listos para cargar">');
    expect(fuente).toContain("listos para cargar)");
  });
});
