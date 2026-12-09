import { describe, expect, it } from "vitest";
import { medidaPrincipal } from "@/lib/catalogo/medida";

describe("medida principal de la tarjeta", () => {
  it("sin medidas no hay nada", () => {
    expect(medidaPrincipal([])).toBeNull();
    expect(medidaPrincipal(["", "  ", null, undefined])).toBeNull();
  });

  it("una sola, sin contador, en metros para el cliente", () => {
    expect(medidaPrincipal(["1220 × 2440 mm — 18 mm"])).toEqual({
      texto: "1,22 × 2,44 m — 18 mm",
      partes: ["1,22 × 2,44 m", "18 mm"],
      resto: 0,
    });
    // La que arman los atributos (00490) se parte en el «·».
    expect(medidaPrincipal(["2600 x 1830 mm · 18 mm · Blanco"])?.partes).toEqual(["2,60 × 1,83 m", "18 mm", "Blanco"]);
  });

  it("varias: la primera y el resto como contador", () => {
    const m = medidaPrincipal(["1220 × 2440 mm — 18 mm", "1220 × 2440 mm — 15 mm", "1830 × 2600 mm — 18 mm"]);
    expect(m?.texto).toBe("1,22 × 2,44 m — 18 mm");
    expect(m?.resto).toBe(2);
  });

  it("las vacías no cuentan y los espacios de más se limpian", () => {
    const m = medidaPrincipal(["  ", "  3,05 m  ", "", "3,66 m"]);
    expect(m).toEqual({ texto: "3,05 m", partes: ["3,05 m"], resto: 1 });
  });

  it("una etiqueta que no es medida se muestra igual", () => {
    expect(medidaPrincipal(["Rojo teja"])?.partes).toEqual(["Rojo teja"]);
    expect(medidaPrincipal(["A medida — consultar"])?.partes).toEqual(["A medida", "consultar"]);
  });

  it("no parte en un guion pegado ni en el «×»", () => {
    expect(medidaPrincipal(["2x4 — 3,05 m"])?.partes).toEqual(["2x4", "3,05 m"]);
    expect(medidaPrincipal(["finger-joint 70 mm"])?.partes).toEqual(["finger-joint 70 mm"]);
  });

  // Moldava (la clienta, 8/12/2026): las tiras de un perfil solo cambian de
  // largo, y la tarjeta dice los dos en vez de «+1».
  it("las tiras de un perfil van juntas", () => {
    expect(medidaPrincipal(["Tira de 3,05 m"])).toEqual({ texto: "Tira de 3,05 m", partes: ["Tira de 3,05 m"], resto: 0 });
    expect(medidaPrincipal(["Tira de 3,05 m", "Tira de 2,15 m"])).toEqual({
      texto: "Tira de 3,05 o 2,15 m",
      partes: ["Tira de 3,05 o 2,15 m"],
      resto: 0,
    });
    expect(medidaPrincipal(["Tira de 3,05 m", "Tira de 2,44 m", "Tira de 2,15 m"])?.texto).toBe("Tira de 3,05, 2,44 o 2,15 m");
    // Una tira y otra cosa no se mezclan.
    expect(medidaPrincipal(["Tira de 3,05 m", "A medida"])?.resto).toBe(1);
  });
});
