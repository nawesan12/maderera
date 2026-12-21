import { describe, expect, it } from "vitest";
import { PANTALLAS_ADENTRO, pantallasQueCoinciden } from "@/lib/busqueda-pantallas";
import { secciones } from "@/components/admin/secciones";
import { puedeEntrar } from "@/lib/roles";
import { diaDicho, textoDelCierre } from "@/lib/sitio/cierres";
import { deSiempre } from "@/lib/sitio/editables/avisos";

/** Como el buscador del panel, con las pantallas de adentro. */
const delAdmin = [
  ...secciones.flatMap((s) => s.items.map((i) => ({ href: i.href, label: i.label }))),
  ...PANTALLAS_ADENTRO,
].filter((p) => puedeEntrar(p.href.split("?")[0], "admin"));

/** Casos de la dueña, A: lo que escribe en ⌘K la lleva a la pantalla. */
describe("el ⌘K con las palabras de la dueña", () => {
  const primera = (texto: string) => pantallasQueCoinciden(texto, delAdmin).map((p) => p.href);
  it.each([
    ["subir precios", "/admin/precios"],
    ["aumento", "/admin/precios"],
    ["sin stock", "/admin/stock?estado=reponer"],
    ["reponer", "/admin/stock?estado=reponer"],
    ["promo banco", "/admin/contenido/promociones"],
    ["cambiar el whatsapp", "/admin/contenido/contacto"],
    ["horario", "/admin/contenido/contacto"],
    ["vacaciones", "/admin/contenido/cierres"],
    ["feriado", "/admin/contenido/cierres"],
    ["producto nuevo", "/admin/productos/nuevo"],
    ["banner", "/admin/contenido/carrusel"],
    ["día del padre", "/admin/contenido/carrusel"],
  ])("«%s» → %s", (texto, href) => {
    expect(primera(texto)).toContain(href);
  });
});

describe("cómo se dice un cierre del local", () => {
  const plantillas = {
    durante: deSiempre("avisos.cierre.durante"),
    antes: deSiempre("avisos.cierre.antes"),
    unDia: deSiempre("avisos.cierre.un-dia"),
    reducido: deSiempre("avisos.cierre.reducido"),
    reducidoVarios: deSiempre("avisos.cierre.reducido-varios"),
  };
  it("con el día de la semana, sin depender de la hora de nadie", () => {
    expect(diaDicho("2026-12-24")).toBe("jueves 24/12");
    expect(diaDicho("2027-01-04")).toBe("lunes 4/1");
  });
  it("antes, durante y de un solo día", () => {
    const base = { desde: "2026-12-24", hasta: "2026-12-27", vuelta: "2026-12-28", sucursalNombre: null, motivo: "por vacaciones" };
    expect(textoDelCierre({ ...base, fase: "antes" }, plantillas)).toBe(
      "Cerramos por vacaciones del jueves 24/12 al domingo 27/12. Volvemos el lunes 28/12.",
    );
    expect(textoDelCierre({ ...base, fase: "durante" }, plantillas)).toBe(
      "Estamos cerrados por vacaciones hasta el domingo 27/12. Volvemos el lunes 28/12.",
    );
    expect(
      textoDelCierre({ ...base, hasta: "2026-12-24", motivo: "", sucursalNombre: "Aserradero", fase: "antes" }, plantillas),
    ).toBe("Aserradero: el jueves 24/12 cerramos.");
  });
  it("el horario reducido de las fiestas (quinta tanda, 83)", () => {
    const base = { desde: "2026-12-24", hasta: "2026-12-24", vuelta: "2026-12-25", sucursalNombre: null, fase: "antes" as const };
    expect(textoDelCierre({ ...base, motivo: "por Nochebuena", cierraA: "13:00" }, plantillas)).toBe(
      "El jueves 24/12 abrimos hasta las 13 por Nochebuena.",
    );
    expect(textoDelCierre({ ...base, hasta: "2026-12-31", motivo: "", cierraA: "13:30" }, plantillas)).toBe(
      "Del jueves 24/12 al jueves 31/12 abrimos hasta las 13:30.",
    );
  });
});
