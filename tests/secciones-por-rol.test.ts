import { describe, expect, it } from "vitest";
import { menuPara, pestanasPara, secciones, seccionesPara } from "@/components/admin/secciones";
import { puedeEntrar, type RolStaff } from "@/lib/roles";

/**
 * El menú pregunta lo mismo que la página (hallazgo 31, T7).
 *
 * El menú filtraba por la clave exacta de `ACCESO` y la página por prefijo:
 * Vendedores y Seguimiento, sin clave propia, le aparecían al depósito y al
 * tocarlas rebotaba.
 */
const ROLES: RolStaff[] = ["admin", "vendedor", "deposito", "aserradero", "contador"];
const hrefs = (rol: RolStaff) => seccionesPara(rol).flatMap((s) => s.items.map((i) => i.href));

describe("el menú de cada rol", () => {
  for (const rol of ROLES) {
    it(`${rol}: muestra exactamente lo que puede abrir`, () => {
      const suyos = hrefs(rol);
      for (const href of suyos) expect(puedeEntrar(href, rol), href).toBe(true);
      // Un atajo (los libros IVA dentro de ARCA) no aparece para quien ya
      // entra a la sección que lo contiene.
      const todos = secciones
        .flatMap((s) => s.items)
        .filter((i) => !(i.atajoDe && puedeEntrar(i.atajoDe, rol)))
        .map((i) => i.href);
      for (const href of todos.filter((h) => puedeEntrar(h, rol))) {
        expect(suyos, href).toContain(href);
      }
    });
  }

  it("el depósito no ve Vendedores ni Seguimiento; el vendedor ve Seguimiento", () => {
    expect(hrefs("deposito")).not.toContain("/admin/clientes/vendedores");
    expect(hrefs("deposito")).not.toContain("/admin/clientes/seguimiento");
    expect(hrefs("vendedor")).toContain("/admin/clientes/seguimiento");
  });

  // Desde el 17/12/2026 mira también Facturación, Cheques, Reportes y ARCA
  // (sin cambiar nada); los libros IVA los abre desde ARCA, como el admin.
  // Las sucursales lado a lado, con lo facturado entero (casos, 50).
  it("el contador ve lo fiscal y el cierre, y nada más", () => {
    expect(hrefs("contador")).toEqual([
      "/admin/facturacion",
      "/admin/cheques",
      "/admin/reportes",
      "/admin/reportes/sucursales",
      "/admin/cierre",
      "/admin/arca",
    ]);
    expect(hrefs("admin")).not.toContain("/admin/arca/libro-iva");
  });

  it("sin rol resuelto devuelve todo: el servidor vuelve a chequear", () => {
    expect(seccionesPara(null).flatMap((s) => s.items)).toHaveLength(
      secciones.flatMap((s) => s.items).length,
    );
  });
});

/**
 * El menú corto (30/11/2026): once grupos y pestañas adentro. Cada grupo
 * lleva a una pantalla que el rol puede abrir y ninguna pantalla del catálogo
 * queda sin grupo: lo que sale del menú tiene que poder encontrarse.
 */
describe("el menú corto", () => {
  for (const rol of ROLES) {
    it(`${rol}: cada grupo lleva a algo que puede abrir, y no se pierde ninguna pantalla`, () => {
      const grupos = menuPara(rol);
      for (const g of grupos) expect(puedeEntrar(g.href, rol), g.href).toBe(true);
      const enGrupos = new Set(grupos.flatMap((g) => g.hrefs));
      for (const href of hrefs(rol)) expect(enGrupos.has(href), href).toBe(true);
    });
  }

  it("el admin ve once entradas; el depósito, las suyas", () => {
    expect(menuPara("admin")).toHaveLength(11);
    expect(menuPara("deposito").map((g) => g.label)).toEqual([
      "Inicio",
      "Pedidos y presupuestos",
      "Cortes",
      "Stock y productos",
    ]);
    expect(menuPara("contador").map((g) => g.label)).toEqual(["Cobrar y facturar", "Números del negocio"]);
  });

  it("las pestañas: solo en la pantalla de lista y con hermanas", () => {
    expect(pestanasPara("admin", "/admin/caja").map((p) => p.label)).toEqual([
      "Cobranzas",
      "Facturación",
      "Caja",
      "Cheques",
    ]);
    expect(pestanasPara("admin", "/admin/pedidos/123")).toEqual([]);
    expect(pestanasPara("admin", "/admin/cortes")).toEqual([]);
    expect(pestanasPara("admin", "/admin/reglas")).toEqual([]);
    // El vendedor no ve Precios entre las pestañas de Stock.
    expect(pestanasPara("vendedor", "/admin/stock").map((p) => p.href)).not.toContain("/admin/precios");
  });
});
