import { describe, expect, it } from "vitest";
import { deLaSucursal, enlacesDeGoogle, haceCuanto, pestanasDeResenas, promedioEnTexto } from "@/lib/sitio/resenas";

const SUCURSALES = [
  { slug: "casa-central", nombre: "Casa Central" },
  { slug: "aserradero", nombre: "Aserradero" },
];

describe("las pestañas del bloque de reseñas", () => {
  it("con las dos sucursales: «todas» y una por local, en el orden de las sucursales", () => {
    const p = pestanasDeResenas(
      {
        promedio: 4.5,
        cuantas: 8,
        sucursales: [
          { sucursal: "aserradero", promedio: 4.7, cuantas: 3 },
          { sucursal: "casa-central", promedio: 4.3, cuantas: 4 },
        ],
        lugares: [],
      },
      SUCURSALES,
    );
    expect(p.map((x) => x.clave)).toEqual(["todas", "casa-central", "aserradero"]);
    expect(p[2]).toMatchObject({ nombre: "Aserradero", promedio: 4.7, cuantas: 3 });
  });

  it("con un solo local con reseñas, solo «todas»: las pestañas no suman nada", () => {
    const p = pestanasDeResenas(
      { promedio: 5, cuantas: 3, sucursales: [{ sucursal: "aserradero", promedio: 5, cuantas: 3 }], lugares: [] },
      SUCURSALES,
    );
    expect(p.map((x) => x.clave)).toEqual(["todas"]);
  });

  it("sin Place ID ni ficha no hay enlaces a Google", () => {
    const p = pestanasDeResenas(
      {
        promedio: 4,
        cuantas: 6,
        sucursales: [
          { sucursal: "casa-central", promedio: 4, cuantas: 3 },
          { sucursal: "aserradero", promedio: 4, cuantas: 3 },
        ],
        lugares: [],
      },
      SUCURSALES,
    );
    expect(p.every((x) => x.verEnGoogle === null && x.dejarResena === null)).toBe(true);
  });

  it("con los dos lugares, cada local tiene los suyos y «todas» ninguno (no hay uno solo adonde mandar)", () => {
    const p = pestanasDeResenas(
      {
        promedio: 4,
        cuantas: 6,
        sucursales: [
          { sucursal: "casa-central", promedio: 4, cuantas: 3 },
          { sucursal: "aserradero", promedio: 4, cuantas: 3 },
        ],
        lugares: [
          { sucursal: "casa-central", placeId: "A1" },
          { sucursal: "aserradero", placeId: "B2" },
        ],
      },
      SUCURSALES,
    );
    expect(p[0]).toMatchObject({ verEnGoogle: null, dejarResena: null });
    expect(p[1]!.dejarResena).toBe("https://search.google.com/local/writereview?placeid=A1");
    expect(p[2]!.verEnGoogle).toBe("https://search.google.com/local/reviews?placeid=B2");
  });

  it("con un solo lugar, «todas» manda a ese", () => {
    const p = pestanasDeResenas(
      { promedio: 4, cuantas: 3, sucursales: [], lugares: [{ sucursal: "casa-central", placeId: "A1" }] },
      SUCURSALES,
    );
    expect(p[0]!.dejarResena).toContain("placeid=A1");
  });
});

describe("enlacesDeGoogle", () => {
  it("la ficha manda sobre la lista armada con el Place ID; escribir va por el Place ID", () => {
    expect(enlacesDeGoogle("X", "https://g.page/r/abc")).toEqual({
      verEnGoogle: "https://g.page/r/abc",
      dejarResena: "https://search.google.com/local/writereview?placeid=X",
    });
  });
  it("solo con la ficha, los dos van a la ficha", () => {
    expect(enlacesDeGoogle(null, "https://g.page/r/abc")).toEqual({
      verEnGoogle: "https://g.page/r/abc",
      dejarResena: "https://g.page/r/abc",
    });
  });
});

describe("haceCuanto", () => {
  const hoy = new Date("2026-12-17T12:00:00-03:00");
  const antes = (dias: number) => new Date(hoy.getTime() - dias * 86_400_000);
  it.each([
    [0, "hoy"],
    [1, "ayer"],
    [4, "hace 4 días"],
    [8, "hace una semana"],
    [21, "hace 3 semanas"],
    [35, "hace un mes"],
    [200, "hace 6 meses"],
    [400, "hace un año"],
    [800, "hace 2 años"],
  ])("%i días → %s", (dias, texto) => {
    expect(haceCuanto(antes(dias), hoy)).toBe(texto);
  });
  it("una fecha que viene del futuro (relojes corridos) es «hoy»", () => {
    expect(haceCuanto(new Date(hoy.getTime() + 3_600_000), hoy)).toBe("hoy");
  });
});

it("el promedio va con un decimal y coma", () => {
  expect(promedioEnTexto(5)).toBe("5,0");
  expect(promedioEnTexto(4.66)).toBe("4,7");
});

it("«del Aserradero» y «de Casa Central»", () => {
  expect(deLaSucursal("aserradero", "Aserradero")).toBe("del Aserradero");
  expect(deLaSucursal("casa-central", "Casa Central")).toBe("de Casa Central");
});
