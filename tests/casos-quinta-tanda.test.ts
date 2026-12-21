import { describe, expect, it } from "vitest";
import { PANTALLAS_ADENTRO, pantallasQueCoinciden } from "@/lib/busqueda-pantallas";
import { secciones } from "@/components/admin/secciones";
import { puedeEntrar } from "@/lib/roles";
import { leerPeriodo, resolverPeriodo } from "@/lib/periodos";

/** Como el buscador del panel, con las pantallas de adentro. */
const delAdmin = [
  ...secciones.flatMap((s) => s.items.map((i) => ({ href: i.href, label: i.label }))),
  ...PANTALLAS_ADENTRO,
].filter((p) => puedeEntrar(p.href.split("?")[0], "admin"));

/** Casos de la quinta tanda (81 a 100): lo que escribe en ⌘K la lleva a la pantalla. */
describe("el ⌘K con las palabras de fin de año", () => {
  const resultados = (texto: string) => pantallasQueCoinciden(texto, delAdmin).map((p) => p.href);
  it.each([
    ["comparar con el año pasado", "/admin/reportes"],
    ["mejores clientes", "/admin/reportes"],
    ["horario de nochebuena", "/admin/contenido/cierres"],
    ["fiestas", "/admin/contenido/cierres"],
    ["aguinaldo", "/admin/compras/gastos"],
    ["sueldos", "/admin/compras/gastos"],
    ["cuánto vale el stock", "/admin/cierre"],
    ["balance", "/admin/cierre"],
    ["fin de año", "/admin/cierre"],
    ["cerrar el año", "/admin/cierre"],
    ["vuelve un empleado", "/admin/personal"],
    ["pasar clientes del vendedor", "/admin/clientes/vendedores"],
    ["falleció", "/admin/clientes"],
    ["cerró", "/admin/clientes"],
    ["cheque rebotó", "/admin/cheques"],
    ["fiado", "/admin/clientes"],
    ["roturas", "/admin/stock/perdidas"],
    ["robo", "/admin/stock/perdidas"],
    ["merma", "/admin/stock/perdidas"],
    ["cambiar de proveedor", "/admin/proveedores"],
    ["cartel de precios", "/admin/precios"],
    ["qué le debemos a los proveedores", "/admin/compras/pagos"],
    ["saludo de fin de año", "/admin/campanas"],
  ])("«%s» → %s", (texto, href) => {
    expect(resultados(texto)).toContain(href);
  });
});

describe("«El año pasado» entero en Reportes (quinta tanda, 82)", () => {
  it("se lee de la dirección y va del 1/1 al 1/1", () => {
    expect(leerPeriodo("anio-pasado")).toBe("anio-pasado");
    const p = resolverPeriodo("anio-pasado", new Date(2027, 0, 2, 10));
    expect(p.etiqueta).toBe("El año pasado");
    expect(p.desde?.getFullYear()).toBe(2026);
    expect(p.hasta?.getFullYear()).toBe(2027);
    expect(p.anterior?.desde.getFullYear()).toBe(2025);
  });
});
