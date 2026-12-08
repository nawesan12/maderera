import { describe, expect, it } from "vitest";
import { destinoDeLinea, enlaceDeMolduras, LINEAS_PRINCIPALES } from "@/lib/catalogo/moldava";

/**
 * Las líneas principales de /moldava (la clienta, 8/12/2026): cada bloque
 * lleva a un listado, nunca a una ficha, y nunca a un rubro que no existe.
 */
const linea = (clave: string) => LINEAS_PRINCIPALES.find((l) => l.clave === clave)!;

describe("líneas principales de Moldava", () => {
  // Lo que hay hoy en producción: Zócalos, Marcos y Cornisas.
  const rubros = [
    { slug: "zocalos", productCount: 4 },
    { slug: "marcos", productCount: 2 },
    { slug: "cornisas", productCount: 1 },
  ];

  it("son contramarcos, zócalos y listonería, en ese orden", () => {
    expect(LINEAS_PRINCIPALES.map((l) => l.nombre)).toEqual(["Contramarcos", "Zócalos", "Listonería"]);
  });

  it("una línea con rubro lleva al listado del rubro", () => {
    expect(destinoDeLinea(linea("zocalos"), rubros)).toEqual({
      href: "/catalogo?cat=molduras&rubro=zocalos",
      rubro: "zocalos",
      cantidad: 4,
    });
  });

  it("contramarcos usa «Marcos» mientras no haya un rubro propio, y el propio gana", () => {
    expect(destinoDeLinea(linea("contramarcos"), rubros).href).toBe("/catalogo?cat=molduras&rubro=marcos");
    const conPropio = [...rubros, { slug: "contramarcos", productCount: 3 }];
    expect(destinoDeLinea(linea("contramarcos"), conPropio).href).toBe(
      "/catalogo?cat=molduras&rubro=contramarcos",
    );
  });

  it("sin rubro (o con el rubro vacío) lleva a toda la categoría, no a un listado vacío", () => {
    expect(destinoDeLinea(linea("listoneria"), rubros)).toEqual({
      href: "/catalogo?cat=molduras",
      rubro: null,
      cantidad: null,
    });
    expect(destinoDeLinea(linea("listoneria"), [{ slug: "listoneria", productCount: 0 }]).href).toBe(
      "/catalogo?cat=molduras",
    );
  });

  it("ningún enlace es la ficha de un producto", () => {
    for (const l of LINEAS_PRINCIPALES) {
      expect(destinoDeLinea(l, rubros).href).toMatch(/^\/catalogo\?cat=/);
    }
    expect(enlaceDeMolduras("zocalos")).toMatch(/^\/catalogo\?cat=molduras&rubro=/);
  });
});
