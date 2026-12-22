import { describe, expect, it } from "vitest";
import { CAMPOS } from "@/lib/sitio/editables";
import { deSiempre } from "@/lib/sitio/editables/avisos";
import { RUBROS_DEL_MENU } from "@/lib/sitio/editables/general";
import { SUCURSAL_DEL_WHATSAPP, SUCURSALES } from "@/lib/sucursales";

/** Lo editable de todas las páginas (menú, pie, negocio y avisos). */
describe("lo editable de todas las páginas", () => {
  const deSiempreDe = (clave: string) => {
    const c = CAMPOS.get(clave);
    if (!c) throw new Error(`Falta ${clave}`);
    return c.porDefecto;
  };

  it("cada sucursal sale, sin editar, igual que la constante", () => {
    for (const s of SUCURSALES) {
      const c = (campo: string) => deSiempreDe(`sucursal.${s.slug}.${campo}`);
      expect(c("nombre")).toBe(s.nombre);
      expect(c("direccion")).toBe(s.direccion);
      expect(c("telefono")).toBe(s.telefono);
      expect(c("email")).toBe(s.email);
      expect(c("horario")).toBe(s.horario);
      expect(c("mapa.enlace")).toBe(s.mapUrl);
      expect(c("foto.imagen")).toBe(s.foto?.ruta);
      expect(c("servicios.parrafo")).toBe(s.servicios);
      expect(c("destacados.parrafo")).toBe(s.destacados);
    }
  });

  it("el WhatsApp de Casa Central no se edita acá: lo pisa el principal de Ajustes", () => {
    expect(CAMPOS.has(`sucursal.${SUCURSAL_DEL_WHATSAPP}.whatsapp`)).toBe(false);
    for (const s of SUCURSALES.filter((x) => x.slug !== SUCURSAL_DEL_WHATSAPP)) {
      expect(deSiempreDe(`sucursal.${s.slug}.whatsapp`)).toBe(s.whatsapp);
    }
  });

  it("cada rubro del menú tiene su descripción", () => {
    for (const r of RUBROS_DEL_MENU) expect(CAMPOS.has(`menu.rubro.${r.slug}.descripcion`)).toBe(true);
  });

  it("las vistas previas del panel salen con los textos de siempre", () => {
    expect(deSiempre("avisos.aviso.ahora-no")).toBe("Ahora no");
    expect(deSiempre("avisos.cupon.descuento.parrafo")).toBe("de descuento\npor WhatsApp");
  });

  it("los botones del «No te vayas» se editan en su tarjeta, no en Textos del sitio", () => {
    // Un solo lugar (00973): en los dos, la dueña cambiaba uno que no mandaba.
    expect(CAMPOS.has("avisos.cupon.usar")).toBe(false);
    expect(CAMPOS.has("avisos.cupon.ahora-no")).toBe(false);
  });
});
