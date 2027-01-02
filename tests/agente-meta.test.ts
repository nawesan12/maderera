import { describe, expect, it } from "vitest";
import { armarCatalogoMeta, imagenParaMeta, sinFormato, type ProductoParaMeta } from "@/lib/meta/catalogo";
import { armarPreguntas, ejemploDeFracciones, preguntasJsonLd, RECARGO_DE_FRACCION, type DatosDelNegocio } from "@/lib/meta/informacion";
import { CAMPOS } from "@/lib/sitio/editables";
import { eleccionDelEnlace } from "@/lib/catalogo/enlace-de-medida";

const ORIGEN = { urlSitio: "https://mjbj.test", nombreTienda: "Maderera Juan B. Justo", stockVisible: true };

const melamina: ProductoParaMeta = {
  slug: "melamina-blanca",
  nombre: "Melamina blanca",
  descripcion: "Placa de **melamina** de [Faplac](https://faplac.com).",
  usos: "- Muebles de cocina\n- Placares",
  marca: "Faplac",
  categoria: "Placas",
  rubro: "Melamina",
  imagenes: ["/subidas/producto-1.webp"],
  aPedido: false,
  unidad: "placa",
  formaDeVenta: "entera_o_media",
  precioMediaPct: 62.5,
  fracciones: ["1/3", "1/4"],
  variantes: [
    { sku: "MEL18", medida: "18 mm", precio: "10000", disponibilidad: "alto", largoMm: 2750, anchoMm: 1830, espesorMm: 18 },
    { sku: "MEL15", medida: "15 mm", precio: null, disponibilidad: "alto", largoMm: 2750, anchoMm: 1830, espesorMm: 15 },
  ],
};

const clavos: ProductoParaMeta = {
  slug: "clavos",
  nombre: "Clavos punta París",
  descripcion: "",
  marca: null,
  categoria: "Ferretería",
  rubro: null,
  imagenes: [],
  aPedido: true,
  unidad: "unidad",
  formaDeVenta: "entera",
  precioMediaPct: 62.5,
  variantes: [{ sku: "CLA", medida: "", precio: "1500.5", disponibilidad: "sin-stock" }],
};

function items(xml: string) {
  return [...xml.matchAll(/<item>([\s\S]*?)<\/item>/g)].map((m) => {
    const campos: Record<string, string[]> = {};
    for (const c of m[1]!.matchAll(/<g:(\w+)>([\s\S]*?)<\/g:\1>/g)) (campos[c[1]!] ??= []).push(c[2]!);
    return campos;
  });
}

describe("el catálogo para Meta", () => {
  const { xml, resumen } = armarCatalogoMeta([melamina, clavos], ORIGEN, { tiendaActiva: true, hoy: new Date("2027-01-01T12:00:00Z") });
  const todos = items(xml);

  it("la placa sale entera y en cada fracción que vende, en el mismo grupo y con su precio", () => {
    const placa = todos.filter((i) => i.item_group_id?.[0] === "melamina-blanca");
    expect(placa.map((i) => [i.id![0], i.price![0]])).toEqual([
      ["MEL18", "10000.00 ARS"],
      ["MEL18-1-2", "6250.00 ARS"],
      ["MEL18-1-3", "4167.00 ARS"],
      ["MEL18-1-4", "3125.00 ARS"],
    ]);
    // Todas con los mismos campos de variante (lo exige Meta).
    for (const i of placa) {
      expect(i.size).toEqual(["18 mm"]);
      expect(i.additional_variant_attribute?.[0]).toMatch(/^Presentación:/);
    }
    expect(placa[1]!.title![0]).toBe("Melamina blanca 18 mm — Media placa");
  });

  it("cada artículo lleva a la ficha con su medida y su parte elegidas", () => {
    const placa = todos.filter((i) => i.item_group_id?.[0] === "melamina-blanca");
    expect(placa[0]!.link![0]).toBe("https://mjbj.test/catalogo/melamina-blanca#medida=MEL18");
    expect(placa[1]!.link![0]).toBe("https://mjbj.test/catalogo/melamina-blanca#medida=MEL18&amp;parte=1-2");
    // Un producto de una sola medida, sin hash.
    expect(todos.find((i) => i.id?.[0] === "CLA")!.link![0]).toBe("https://mjbj.test/catalogo/clavos");
    // La ficha entiende lo que arma el catálogo.
    const elegido = eleccionDelEnlace("#medida=MEL18&parte=1-3", melamina.variantes);
    expect(elegido.medida?.sku).toBe("MEL18");
    expect(elegido.presentacion).toBe("1/3-largo");
    expect(eleccionDelEnlace("#medida=NO&parte=9-9", melamina.variantes)).toEqual({ medida: null, presentacion: null });
  });

  it("lo que se vende por metro lo dice en el título y la descripción", () => {
    const machimbre: ProductoParaMeta = { ...clavos, slug: "machimbre", nombre: "Machimbre Pino", unidad: "metro_cuadrado", variantes: [{ sku: "MAC", medida: '1/2" x 4"', precio: "18700", disponibilidad: "alto" }] };
    const [m] = items(armarCatalogoMeta([machimbre], ORIGEN, { tiendaActiva: true }).xml);
    expect(m!.title![0]).toBe("Machimbre Pino 1/2&quot; x 4&quot; (por m²)");
    expect(m!.description![0]).toContain("Precio final por m², con IVA incluido");
  });

  it("la medida sin precio queda afuera y se cuenta", () => {
    expect(todos.some((i) => i.id?.[0]?.startsWith("MEL15"))).toBe(false);
    expect(resumen.sinPrecio).toEqual([{ slug: "melamina-blanca", nombre: "Melamina blanca", medidas: ["15 mm"] }]);
  });

  it("sin foto sale con la tarjeta del producto; la WebP pasa a JPEG", () => {
    const c = todos.find((i) => i.id?.[0] === "CLA")!;
    expect(c.image_link![0]).toBe("https://mjbj.test/og/producto/clavos");
    expect(resumen.sinFoto).toEqual([{ slug: "clavos", nombre: "Clavos punta París" }]);
    expect(todos[0]!.image_link![0]).toBe("https://mjbj.test/feeds/meta-foto?src=%2Fsubidas%2Fproducto-1.webp");
    expect(imagenParaMeta(ORIGEN, "x", "/biblioteca/a.jpg")).toBe("https://mjbj.test/biblioteca/a.jpg");
  });

  it("los campos que pide Meta, con su vocabulario", () => {
    for (const i of todos) {
      for (const k of ["id", "title", "description", "availability", "condition", "price", "link", "image_link", "brand"]) {
        expect(i[k]?.[0], k).toBeTruthy();
      }
      expect(["in stock", "out of stock"]).toContain(i.availability![0]);
      expect(i.description![0]!.length).toBeLessThanOrEqual(9999);
      expect(i.title![0]!.length).toBeLessThanOrEqual(200);
    }
    // A pedido y sin stock: se vende igual.
    expect(todos.find((i) => i.id?.[0] === "CLA")!.availability![0]).toBe("in stock");
    expect(todos.find((i) => i.id?.[0] === "CLA")!.price![0]).toBe("1500.50 ARS");
    expect(todos.find((i) => i.id?.[0] === "CLA")!.brand![0]).toBe("Maderera Juan B. Justo");
    expect(resumen).toMatchObject({ articulos: 5, productos: 2, fracciones: 3, tiendaApagada: false });
  });

  it("la descripción es para una IA: medidas, marca, rubro y usos, sin enlaces ni formato", () => {
    const d = todos[0]!.description![0]!;
    expect(d).toContain("2750 × 1830 mm, 18 mm de espesor");
    expect(d).toContain("Marca Faplac");
    expect(d).toContain("Placas › Melamina");
    expect(d).toContain("Usos: Muebles de cocina Placares.");
    expect(d).toContain("un tercio de placa");
    expect(d).not.toMatch(/https?:|\*\*|\]\(/);
    expect(sinFormato("**Hola** [acá](https://x.y) https://z.w")).toBe("Hola acá");
  });

  it("con el stock escondido no dice «sin stock»", () => {
    const { xml } = armarCatalogoMeta([{ ...clavos, aPedido: false }], { ...ORIGEN, stockVisible: false }, { tiendaActiva: true });
    expect(items(xml)[0]!.availability).toEqual(["in stock"]);
  });

  it("con la tienda apagada sale vacío y dice por qué", () => {
    const apagada = armarCatalogoMeta([melamina], ORIGEN, { tiendaActiva: false });
    expect(items(apagada.xml)).toHaveLength(0);
    expect(apagada.xml).toContain("la tienda online está apagada");
    expect(apagada.resumen).toMatchObject({ articulos: 0, tiendaApagada: true, sinPrecio: [] });
  });

  it("es XML bien formado aunque los textos traigan caracteres raros", () => {
    const { xml } = armarCatalogoMeta([{ ...clavos, nombre: "Tornillos <6> & \"tuercas\"" }], ORIGEN, { tiendaActiva: true });
    expect(xml).toContain("Tornillos &lt;6&gt; &amp; &quot;tuercas&quot;");
    expect(xml.match(/<!--([\s\S]*?)-->/)![1]).not.toContain("--");
  });
});

const DATOS: DatosDelNegocio = {
  tiendaActiva: true,
  sucursales: [{ titulo: "Casa Central", detalle: "Av. J. B. Justo 1 · Lunes a viernes 8 a 18" }],
  cierres: [],
  whatsapp: "223 590-3118",
  zonas: [{ titulo: "Mar del Plata", detalle: "Flete $ 5.000" }],
  pagos: [{ titulo: "Efectivo", detalle: "Al retirar" }],
  promos: [],
  pasada: 1320,
  canto: 1320,
  dondeSeCorta: "en el aserradero",
};

/** Los textos de siempre, como los lee el sitio sin nada cambiado. */
const deSiempre = (cambiados: Record<string, string> = {}) => ({
  t: (c: string) => cambiados[c] ?? (CAMPOS.get(c)!.porDefecto as string),
  muestra: (c: string) => (cambiados[c] ?? (CAMPOS.get(c)!.porDefecto as string)) !== "no",
});

describe("las preguntas frecuentes", () => {
  it("completan los datos del sistema", () => {
    const grupos = armarPreguntas(DATOS, deSiempre());
    const todas = grupos.flatMap((g) => g.preguntas);
    const de = (id: string) => todas.find((p) => p.id === id)!.respuesta.replace(/\u00a0/g, " ");
    expect(de("donde")).toContain("**Casa Central**: Av. J. B. Justo 1");
    expect(de("tarifas")).toContain("$ 1.320");
    expect(de("fracciones")).toContain(RECARGO_DE_FRACCION);
    expect(RECARGO_DE_FRACCION).toBe("25 %");
    expect(ejemploDeFracciones().replace(/\u00a0/g, " ")).toBe("placa de $ 10.000: media $ 6.250, tercio $ 4.167, cuarto $ 3.125, dos tercios $ 8.333 y tres cuartos $ 9.375");
    expect(de("promos")).toContain("no hay promociones");
    // Ninguna llave sin completar.
    for (const p of todas) expect(p.respuesta, p.id).not.toMatch(/\{\w+\}/);
  });

  it("con la tienda apagada cambian las que dependen de ella", () => {
    const todas = armarPreguntas({ ...DATOS, tiendaActiva: false }, deSiempre()).flatMap((g) => g.preguntas);
    expect(todas.find((p) => p.id === "web")!.respuesta).toContain("no vendemos por la web");
  });

  it("una pregunta apagada no sale, ni en el marcado", () => {
    const grupos = armarPreguntas(DATOS, deSiempre({ "informacion.factura.mostrar": "no" }));
    const ld = preguntasJsonLd(grupos) as { mainEntity: { name: string; acceptedAnswer: { text: string } }[] };
    expect(ld.mainEntity.some((q) => q.name.includes("Factura A"))).toBe(false);
    expect(ld.mainEntity.every((q) => !q.acceptedAnswer.text.includes("**"))).toBe(true);
  });
});
