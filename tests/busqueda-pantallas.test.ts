import { describe, expect, it } from "vitest";
import { pantallasQueCoinciden } from "@/lib/busqueda-pantallas";
import { secciones } from "@/components/admin/secciones";
import { puedeEntrar, type RolStaff } from "@/lib/roles";

/** Como el buscador: todo el catálogo, filtrado por `puedeEntrar`. */
const de = (rol: RolStaff) =>
  secciones.flatMap((s) => s.items.map((i) => ({ href: i.href, label: i.label }))).filter((p) => puedeEntrar(p.href, rol));

/** El ⌘K encuentra pantallas por su nombre o por como se las llama. */
describe("pantallas en el buscador", () => {
  it("por el nombre, sin tildes ni mayúsculas", () => {
    expect(pantallasQueCoinciden("reglas", de("admin")).map((p) => p.href)).toEqual(["/admin/reglas"]);
    expect(pantallasQueCoinciden("Bitacora", de("admin"))[0]?.href).toBe("/admin/bitacora");
    expect(pantallasQueCoinciden("libro iva", de("admin")).map((p) => p.href)).toEqual([
      "/admin/arca/libro-iva",
      "/admin/arca/libro-iva-compras",
    ]);
  });

  it("por otras palabras", () => {
    expect(pantallasQueCoinciden("usuarios", de("admin"))[0]?.href).toBe("/admin/personal");
    expect(pantallasQueCoinciden("contraseñas", de("admin"))[0]?.href).toBe("/admin/personal");
  });

  it("con las palabras de la dueña (casos 15–20)", () => {
    const primera = (q: string) => pantallasQueCoinciden(q, de("admin"))[0]?.href;
    expect(primera("se fue un empleado")).toBe("/admin/personal");
    expect(primera("dar de baja")).toBe("/admin/personal");
    expect(primera("empleado nuevo")).toBe("/admin/personal");
    expect(primera("apagar el bot")).toBe("/admin/whatsapp");
    expect(primera("atiendo yo")).toBe("/admin/whatsapp");
    expect(primera("excel del mes para el contador")).toBe("/admin/cierre");
    expect(primera("borrar datos de un cliente")).toBe("/admin/clientes");
    expect(primera("qué hizo")).toBe("/admin/bitacora");
  });

  it("solo las que el rol puede abrir", () => {
    expect(pantallasQueCoinciden("reglas", de("vendedor"))).toEqual([]);
    expect(pantallasQueCoinciden("stock", de("deposito"))[0]?.href).toBe("/admin/stock");
  });

  it("con las palabras de la dueña (casos 8 a 14)", () => {
    const primera = (t: string) => pantallasQueCoinciden(t, [...de("admin"), { href: "/admin", label: "Inicio" }])[0]?.href;
    const todas = (t: string) => pantallasQueCoinciden(t, de("admin")).map((p) => p.href);
    expect(todas("¿Cuánto vendimos hoy?")).toContain("/admin/reportes");
    expect(primera("cuánto vendimos hoy")).toBe("/admin");
    expect(primera("¿Quién nos debe plata?")).toBe("/admin/clientes");
    expect(primera("deudores")).toBe("/admin/clientes");
    expect(primera("¿qué cheques vencen esta semana?")).toBe("/admin/cheques");
    expect(primera("precio especial")).toBe("/admin/clientes");
    expect(primera("anular venta")).toBe("/admin/pedidos");
    expect(primera("le cobramos de más")).toBe("/admin/pedidos");
    expect(primera("al cerrar la caja faltan $5.000")).toBe("/admin/caja");
    expect(primera("diferencia de caja")).toBe("/admin/caja");
  });

  it("cuando algo sale mal (casos 35 a 40)", () => {
    const primera = (q: string) => pantallasQueCoinciden(q, de("admin"))[0]?.href;
    expect(primera("ARCA no responde")).toBe("/admin/facturacion");
    expect(primera("facturas pendientes de autorizar")).toBe("/admin/facturacion");
    expect(primera("pago repetido")).toBe("/admin/pagos");
    expect(primera("el stock no coincide con el galpón")).toBe("/admin/stock");
    expect(primera("precio con un cero de más")).toBe("/admin/precios");
    expect(primera("borré una foto sin querer")).toBe("/admin/productos");
    expect(primera("volver a abrir un presupuesto")).toBe("/admin/presupuestos");
  });

  it("una letra suelta o nada no trae pantallas", () => {
    expect(pantallasQueCoinciden("a", de("admin"))).toEqual([]);
    expect(pantallasQueCoinciden("   ", de("admin"))).toEqual([]);
  });
});
