import { describe, expect, it } from "vitest";
import {
  buscarClientesLocal,
  buscarVariantes,
  coincideLocal,
  normalizar,
  raiz,
  terminosDe,
  type ClienteLocal,
  type VarianteLocal,
} from "@/lib/mostrador/offline/busqueda-local";
import {
  anteriorLocal,
  clavePrecio,
  precioLocal,
  type OfertasLocales,
  type PreciosLocales,
} from "@/lib/mostrador/offline/precio-local";
import { proximoAlVincular } from "@/lib/mostrador/offline/use-caja";

/**
 * El riesgo de tener dos búsquedas —la de la base y la del navegador— es que
 * devuelvan cosas distintas sin que nadie se entere: alguien busca offline, no
 * encuentra lo que sí está, y le dice al cliente que no hay. Estos casos fijan
 * el acuerdo.
 */
describe("normalizar", () => {
  it("saca acentos y mayúsculas, como f_unaccent en la base", () => {
    expect(normalizar("Fenólico")).toBe("fenolico");
    expect(normalizar("MELAMÍNICA")).toBe("melaminica");
    expect(normalizar("Ñandubay")).toBe("nandubay");
    expect(normalizar("  dos   espacios  ")).toBe("dos espacios");
  });

  it("no toca los números ni la equis de las medidas", () => {
    expect(normalizar("1220x2440mm — 18mm")).toBe("1220x2440mm — 18mm");
  });
});

describe("términos", () => {
  it("corta en seis, igual que el SQL", () => {
    expect(terminosDe("a b c d e f g h")).toHaveLength(6);
  });

  it("un texto vacío no da términos", () => {
    expect(terminosDe("   ")).toEqual([]);
  });
});

describe("coincidencia", () => {
  const heno = "fenolico 1220x2440mm 18mm pla-fen-018 fenolicos placas";

  it("agregar palabras afina, no amplía", () => {
    expect(coincideLocal(["fenolico"], heno)).toBe(true);
    expect(coincideLocal(["fenolico", "18mm"], heno)).toBe(true);
    // "roble" no está: con Y entre términos, la coincidencia se cae.
    expect(coincideLocal(["fenolico", "roble"], heno)).toBe(false);
  });
});

const variantes: VarianteLocal[] = [
  {
    variantId: "1", sku: "PLA-FEN-018", producto: "Fenólico",
    medida: "1220 x 2440mm — 18mm", unidad: "unidad", sortOrder: 2,
    busqueda: normalizar("Fenólico 1220 x 2440mm — 18mm PLA-FEN-018 Placas"),
  },
  {
    variantId: "2", sku: "PLA-FEN-015", producto: "Fenólico",
    medida: "1220 x 2440mm — 15mm", unidad: "unidad", sortOrder: 1,
    busqueda: normalizar("Fenólico 1220 x 2440mm — 15mm PLA-FEN-015 Placas"),
  },
  {
    variantId: "3", sku: "PLA-MEL-BLA-18", producto: "Melamina Blanca",
    medida: "1830 x 2600mm — 18mm", unidad: "unidad", sortOrder: 3,
    busqueda: normalizar("Melamina Blanca 1830 x 2600mm — 18mm PLA-MEL-BLA-18 Placas"),
  },
];

describe("buscar variantes", () => {
  it("encuentra sin acentos y con las palabras en cualquier orden", () => {
    expect(buscarVariantes(variantes, "fenolico").map((v) => v.variantId))
      .toEqual(["2", "1"]);
    expect(buscarVariantes(variantes, "18mm fenolico").map((v) => v.variantId))
      .toEqual(["1"]);
  });

  it("el código exacto va primero", () => {
    // Quien pasa un código de barras espera eso arriba, no un producto que lo
    // contiene en el medio.
    const r = buscarVariantes(variantes, "PLA-MEL-BLA-18");
    expect(r[0].variantId).toBe("3");
  });

  it("empata por sortOrder, como el orden del servidor", () => {
    const r = buscarVariantes(variantes, "placas");
    expect(r.map((v) => v.sortOrder)).toEqual([1, 2, 3]);
  });

  it("respeta el tope", () => {
    expect(buscarVariantes(variantes, "placas", 2)).toHaveLength(2);
  });

  it("sin texto no devuelve el catálogo entero", () => {
    // Devolver todo con la caja vacía es cómo una lista de 8.000 filas termina
    // dibujándose en un teléfono.
    expect(buscarVariantes(variantes, "")).toEqual([]);
    expect(buscarVariantes(variantes, "   ")).toEqual([]);
  });
});

describe("buscar clientes", () => {
  const clientes: ClienteLocal[] = [
    {
      id: "a", nombre: "Roberto Fernández", razonSocial: "RF Construcciones SRL",
      cuit: "30712345678", condicionIva: "responsable_inscripto", priceListId: "pro",
      busqueda: normalizar("Roberto Fernández RF Construcciones SRL 30712345678"),
    },
    {
      id: "b", nombre: "Ana Torres", razonSocial: null, cuit: null,
      condicionIva: "consumidor_final", priceListId: null,
      busqueda: normalizar("Ana Torres"),
    },
  ];

  it("busca por nombre, razón social y CUIT", () => {
    expect(buscarClientesLocal(clientes, "roberto")[0].id).toBe("a");
    expect(buscarClientesLocal(clientes, "construcciones")[0].id).toBe("a");
    expect(buscarClientesLocal(clientes, "30712345678")[0].id).toBe("a");
  });

  it("devuelve todos los que coinciden y deja el orden para `ordenarClientes`", () => {
    // Antes ordenaba alfabéticamente y recortaba a ocho: con muchos
    // parecidos, el cliente exacto quedaba afuera antes de que nadie lo
    // ordenara. El orden ahora es uno solo, en `lib/mostrador/ranking-clientes`.
    expect(buscarClientesLocal(clientes, "a").map((c) => c.id).sort()).toEqual(["a", "b"]);
  });
});

/**
 * El precio es lo que más caro sale equivocar: mostrar el de público a un
 * profesional pierde la venta, y el profesional a cualquiera regala margen.
 */
describe("precio local", () => {
  const precios: PreciosLocales = new Map([
    [clavePrecio("general", "v1"), 100],
    [clavePrecio("pro", "v1"), 85],
    [clavePrecio("general", "v2"), 200],
    // v2 no tiene precio en la lista profesional
  ]);

  it("con lista propia usa la propia", () => {
    expect(precioLocal(precios, "v1", "pro", "general")).toBe(85);
  });

  it("sin lista propia usa la general", () => {
    expect(precioLocal(precios, "v1", null, "general")).toBe(100);
  });

  it("cae a la general cuando la propia no tiene ese artículo", () => {
    // Media lista sin precio es peor que el precio de público: es la misma
    // regla que ya aplica el servidor.
    expect(precioLocal(precios, "v2", "pro", "general")).toBe(200);
  });

  it("sin ningún precio devuelve cero, que la pantalla lee como a consultar", () => {
    expect(precioLocal(precios, "v9", "pro", "general")).toBe(0);
  });
});

describe("oferta en la copia local (M2S2-030)", () => {
  const ahora = Date.parse("2026-11-27T15:00:00Z");
  const precios: PreciosLocales = new Map([
    [clavePrecio("general", "v1"), 5500],
    [clavePrecio("pro", "v1"), 5000],
    [clavePrecio("general", "v2"), 300],
  ]);
  const ofertas: OfertasLocales = new Map([
    [clavePrecio("general", "v1"), { anterior: 6200, hasta: ahora + 3_600_000 }],
    [clavePrecio("general", "v2"), { anterior: 400, hasta: ahora - 1 }],
  ]);

  it("tacha el de antes de la lista que dio el precio", () => {
    expect(anteriorLocal(precios, ofertas, "v1", null, "general", ahora)).toBe(6200);
  });

  it("con precio propio, la oferta de la general no cuenta", () => {
    expect(anteriorLocal(precios, ofertas, "v1", "pro", "general", ahora)).toBeNull();
  });

  it("una oferta vencida no se tacha", () => {
    expect(anteriorLocal(precios, ofertas, "v2", null, "general", ahora)).toBeNull();
  });
});

describe("proximoAlVincular: desvincular no reinicia la numeración", () => {
  it("una PC nueva arranca en 1", () => {
    expect(proximoAlVincular("CAJA1", null, null)).toBe(1);
  });
  it("re-vincular la misma caja sigue con su contador", () => {
    expect(proximoAlVincular("CAJA1", { codigo: "CAJA1", proximoNumero: 17 }, null)).toBe(17);
  });
  it("después de desvincular, la misma caja sigue desde lo guardado", () => {
    expect(proximoAlVincular("CAJA1", null, { CAJA1: 17 })).toBe(17);
  });
  it("otra caja arranca en lo suyo, no en lo de la anterior", () => {
    expect(proximoAlVincular("CAJA2", { codigo: "CAJA1", proximoNumero: 17 }, { CAJA1: 17 })).toBe(1);
  });
  it("una PC nueva sigue desde lo que numeró la anterior (lo dice el servidor)", () => {
    expect(proximoAlVincular("CAJA1", null, null, 24)).toBe(24);
  });
  it("si esta PC ya iba más adelante, gana la PC", () => {
    expect(proximoAlVincular("CAJA1", { codigo: "CAJA1", proximoNumero: 30 }, null, 24)).toBe(30);
  });
  it("sin dato del servidor, como antes", () => {
    expect(proximoAlVincular("CAJA1", null, null, undefined)).toBe(1);
    expect(proximoAlVincular("CAJA1", null, null, Number.NaN)).toBe(1);
  });
});

describe("búsqueda por atributos (8/12/2026)", () => {
  const variante = (sku: string, medida: string, busqueda: string): VarianteLocal => ({
    variantId: sku,
    sku,
    producto: "Melamina",
    medida,
    unidad: "placa",
    busqueda: normalizar(busqueda),
    sortOrder: 0,
  });
  // El campo `busqueda` lo arma Go con los atributos (atributos.Buscable).
  const indice = [
    variante("MEL-18-BL", "2600 x 1830 mm · 18 mm", "Melamina 2600 x 1830 mm · 18 mm MEL-18-BL Placas 18 mm Blanco"),
    variante("MEL-18-NE", "2600 x 1830 mm · 18 mm", "Melamina 2600 x 1830 mm · 18 mm MEL-18-NE Placas 18 mm Negro"),
    variante("MEL-15-BL", "2600 x 1830 mm · 15 mm", "Melamina 2600 x 1830 mm · 15 mm MEL-15-BL Placas 15 mm Blanco"),
  ];

  it("«melamina 18 blanca» trae primero la blanca de 18, aunque el color sea Blanco, y no la negra", () => {
    // La de 15 también aparece (el 18 está en el 1830), pero después: el 18
    // entero va primero, como en buscar.go.
    expect(buscarVariantes(indice, "melamina 18 blanca").map((v) => v.sku)).toEqual(["MEL-18-BL", "MEL-15-BL"]);
  });

  it("la raíz saca el género y el número, y deja las palabras cortas", () => {
    expect(["blanca", "blancos", "negras", "pino", "laca", "gris", "18"].map(raiz)).toEqual([
      "blanc",
      "blanc",
      "negr",
      "pino",
      "laca",
      "gris",
      "18",
    ]);
  });
});
