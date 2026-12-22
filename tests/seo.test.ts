import { describe, expect, it } from "vitest";
import {
  disponibilidadJsonLd,
  horariosJsonLd,
  productoJsonLd,
  productoConMarcado,
  sucursalJsonLd,
} from "@/lib/seo";

/**
 * Los datos estructurados se prueban porque nadie los mira.
 *
 * Salen del HTML hacia Google y de ahí a la ficha del costado de la búsqueda:
 * si un horario queda mal, no rompe ninguna pantalla y nadie se entera hasta
 * que alguien llega al local un sábado a la tarde.
 */

describe("horarios de sucursal", () => {
  it("lee el formato que escribe el cliente en el panel", () => {
    const tramos = horariosJsonLd("Lun a Vie 8:00-16:00 · Sáb 8:00-12:00");

    expect(tramos).toHaveLength(2);
    expect(tramos[0]).toMatchObject({
      dayOfWeek: ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday"],
      opens: "08:00",
      closes: "16:00",
    });
    expect(tramos[1]).toMatchObject({ dayOfWeek: ["Saturday"], closes: "12:00" });
  });

  it("aguanta las variantes de escritura", () => {
    for (const texto of [
      "LUNES A VIERNES 8:00 A 16:00",
      "lun-vie 8.00-16.00",
      "Lun a Vie de 08:00 hasta 16:00",
    ]) {
      const [tramo] = horariosJsonLd(texto);
      expect(tramo, texto).toMatchObject({ opens: "08:00", closes: "16:00" });
    }
  });

  it("prefiere no declarar horario antes que declarar uno inventado", () => {
    // Si el texto no se puede interpretar, no se marca nada: un horario
    // equivocado en el marcado manda gente al local con el local cerrado.
    expect(horariosJsonLd("Consultar por WhatsApp")).toEqual([]);
    expect(horariosJsonLd(null)).toEqual([]);
  });
});

describe("ficha de sucursal", () => {
  const base = {
    slug: "casa-central",
    name: "Casa Central",
    address: "Av. Juan B. Justo 4153, Mar del Plata",
    phone: "(0223) 474-3328",
    email: "info@mjbj.com.ar",
    hours: "Lun a Vie 8:00-16:00",
    whatsapp: "+542235903118",
  };

  it("parte la dirección en calle y localidad", () => {
    const ficha = sucursalJsonLd(base) as Record<string, Record<string, string>>;

    expect(ficha.address.streetAddress).toBe("Av. Juan B. Justo 4153");
    expect(ficha.address.addressLocality).toBe("Mar del Plata");
  });

  it("cae a Mar del Plata cuando la dirección viene sin coma", () => {
    const ficha = sucursalJsonLd({
      ...base,
      address: "Canosa 61",
    }) as Record<string, Record<string, string>>;

    expect(ficha.address.streetAddress).toBe("Canosa 61");
    expect(ficha.address.addressLocality).toBe("Mar del Plata");
  });

  it("omite los campos que no están en vez de mandarlos vacíos", () => {
    const ficha = sucursalJsonLd({ ...base, phone: null, email: null, hours: null });

    expect(ficha).not.toHaveProperty("telephone");
    expect(ficha).not.toHaveProperty("email");
    expect(ficha).not.toHaveProperty("openingHoursSpecification");
  });
});

describe("marcado de producto", () => {
  const producto = {
    slug: "fenolico",
    name: "Fenólico",
    description: "Placa fenólica para encofrado.",
    brand: "Moldava",
    categoryName: "Placas",
    imagenes: ["/fotos/fenolico.jpg"],
  };

  it("con varias medidas arma un grupo con una variante por medida", () => {
    const marcado = productoJsonLd({
      ...producto,
      variantes: [
        { sku: "F-18", label: "18mm", precio: "96500.00", disponibilidad: "alto" },
        { sku: "F-12", label: "12mm", precio: "72000.00", disponibilidad: "sin-stock" },
      ],
    }) as Record<string, unknown> & { hasVariant: Record<string, Record<string, string>>[] };

    expect(marcado["@type"]).toBe("ProductGroup");
    expect(marcado.variesBy).toEqual(["https://schema.org/size"]);
    expect(marcado.hasVariant).toHaveLength(2);
    expect(marcado.hasVariant[0].offers.price).toBe("96500.00");
    expect(marcado.hasVariant[0].offers.priceCurrency).toBe("ARS");
    expect(marcado.hasVariant[1].offers.availability).toContain("OutOfStock");
    // Cada variante lleva su SKU y su medida.
    expect(marcado.hasVariant[1]).toMatchObject({ sku: "F-12", size: "12mm" });
  });

  it("declara condición nueva y hasta cuándo vale el precio", () => {
    const hoy = new Date("2026-10-14T12:00:00Z");
    const marcado = productoJsonLd(
      {
        ...producto,
        variantes: [
          { sku: "F-18", label: "18mm", precio: "96500.00", disponibilidad: "alto" },
        ],
      },
      hoy,
    ) as Record<string, Record<string, unknown>>;

    expect(marcado.offers.itemCondition).toBe("https://schema.org/NewCondition");
    expect(marcado.offers.priceValidUntil).toBe("2026-10-21");
  });

  it("lo que se fabrica a pedido no figura agotado", () => {
    const marcado = productoJsonLd({
      ...producto,
      aPedido: true,
      variantes: [
        { sku: "F-18", label: "18mm", precio: "96500.00", disponibilidad: "sin-stock" },
      ],
    }) as Record<string, Record<string, unknown>>;

    expect(marcado.offers.availability).toBe("https://schema.org/MadeToOrder");
  });

  it("usa una oferta suelta cuando hay una sola medida", () => {
    const marcado = productoJsonLd({
      ...producto,
      variantes: [
        { sku: "F-18", label: "18mm", precio: "96500.00", disponibilidad: "alto" },
      ],
    }) as Record<string, Record<string, unknown>>;

    expect(marcado["@type"]).toBe("Product");
    expect(marcado.offers["@type"]).toBe("Offer");
    expect(marcado.offers.price).toBe("96500.00");
  });

  it("deja afuera las medidas sin precio", () => {
    // Una oferta sin precio es una advertencia en Search Console y no le sirve
    // a nadie: el producto se publica igual, pero sin esa medida.
    const marcado = productoJsonLd({
      ...producto,
      variantes: [
        { sku: "F-18", label: "18mm", precio: "96500.00", disponibilidad: "alto" },
        { sku: "F-05", label: "5.5mm", precio: null, disponibilidad: "alto" },
        { sku: "F-09", label: "9mm", precio: "0", disponibilidad: "alto" },
      ],
    }) as Record<string, Record<string, unknown>>;

    expect(marcado.offers["@type"]).toBe("Offer");
    expect(marcado.offers.sku).toBe("F-18");
  });

  it("no publica ofertas cuando ningún precio está cargado", () => {
    const marcado = productoJsonLd({
      ...producto,
      variantes: [
        { sku: "F-18", label: "18mm", precio: null, disponibilidad: "alto" },
      ],
    });

    expect(marcado).not.toHaveProperty("offers");
    expect(marcado.name).toBe("Fenólico");
  });

  it("hace absolutas las rutas de las fotos", () => {
    const marcado = productoJsonLd({
      ...producto,
      variantes: [],
    }) as Record<string, string[]>;

    expect(marcado.image[0]).toMatch(/^https?:\/\/.+\/fotos\/fenolico\.jpg$/);
  });

  it("sin foto propia usa la placa del rubro, que Google pide una imagen", () => {
    const marcado = productoJsonLd({ ...producto, imagenes: [], variantes: [] }) as Record<string, string[]>;
    expect(marcado.image).toHaveLength(1);
    expect(marcado.image[0]).toMatch(new RegExp(`^https?://.+/og/producto/${producto.slug}$`));
  });
});

describe("disponibilidad", () => {
  it("solo marca sin stock lo que realmente no está", () => {
    // "bajo" y "medio" son cantidades chicas, no falta de mercadería.
    expect(disponibilidadJsonLd("alto")).toContain("InStock");
    expect(disponibilidadJsonLd("medio")).toContain("InStock");
    expect(disponibilidadJsonLd("bajo")).toContain("InStock");
    expect(disponibilidadJsonLd("sin-stock")).toContain("OutOfStock");
  });
});

describe("productoConMarcado", () => {
  it("sin precio ni reseñas no se publica el Product (Google lo marca no válido)", () => {
    expect(productoConMarcado([{ precio: null }, { precio: "0" }], null)).toBe(false);
  });
  it("con un precio o con reseñas, sí", () => {
    expect(productoConMarcado([{ precio: null }, { precio: "1200" }])).toBe(true);
    expect(productoConMarcado([{ precio: null }], { cantidad: 2 })).toBe(true);
  });
});
