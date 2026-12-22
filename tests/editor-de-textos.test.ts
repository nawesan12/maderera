import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { PAGINAS_EDITABLES, CAMPOS } from "@/lib/sitio/editables";
import { PAGINAS_FIJAS, esDeAfuera, nombreDeAfuera, nombreDelDestino } from "@/lib/sitio/editables/destinos";
import { PAGINAS_CON_GUIA, dondeDeLaSeccion, medidaRecomendada, paginasAgrupadas, recorteDe } from "@/lib/sitio/editables/guia";
import { tipoDe } from "@/lib/sitio/editables/tipos";
import { enlaceATextos } from "@/lib/sitio/editar";
import { buscadorDe, clave, coincide, esLaFoto, mismaDireccion, renglonesDe } from "@/lib/sitio/vista-previa";

/*
 * El editor de Textos y fotos con la página al lado (22/12/2026). Lo que se
 * prueba sin navegador: cómo se encuentra cada cosa en la página, qué dice
 * dónde está cada sección y a dónde puede llevar un botón.
 */

describe("encontrar un texto en la página", () => {
  it("compara sin espacios: un título con salto de línea sale con <br>", () => {
    expect(clave("Cortes a medida\ny pegado de tapacantos")).toBe(clave("Cortes a mediday pegado de tapacantos"));
    expect(clave("  Hola mundo ")).toBe("Holamundo");
  });

  it("un {marcador} vale cualquier cosa, pero uno solo no encuentra todo", () => {
    const b = buscadorDe("Más de {anios} años construyendo confianza")!;
    expect(coincide(clave("Más de 45 años construyendo confianza"), b)).toBe(true);
    expect(coincide(clave("Más de años"), b)).toBe(false);
    expect(buscadorDe("{nombre}")).toBeNull();
    expect(buscadorDe("   ")).toBeNull();
  });

  it("un párrafo de varios renglones se busca renglón por renglón; un enlace o una foto, no", () => {
    expect(renglonesDe("x.texto.parrafo", "Uno\n\n Dos ")).toEqual(["Uno", "Dos"]);
    expect(renglonesDe("x.titulo", "Uno\nDos")).toEqual(["Uno\nDos"]);
    expect(renglonesDe("x.enlace", "/catalogo")).toEqual([]);
    expect(renglonesDe("x.imagen", "/a.webp")).toEqual([]);
  });

  it("la foto se reconoce aunque pase por el optimizador de Next", () => {
    const src = "/_next/image?url=%2F_next%2Fstatic%2Fmedia%2Fgalpon.2b1c3.webp&w=1920&q=75";
    expect(esLaFoto(src, "/_next/static/media/galpon.2b1c3.webp")).toBe(true);
    expect(esLaFoto(src, "/subidas/otra.webp")).toBe(false);
    expect(esLaFoto("/subidas/sitio-1.webp", "/subidas/sitio-1.webp")).toBe(true);
    expect(esLaFoto(src, "")).toBe(false);
  });

  it("un enlace se reconoce con o sin el dominio y la barra del final", () => {
    expect(mismaDireccion("https://mjbj.iamnaw.dev/moldava/", "/moldava", "https://mjbj.iamnaw.dev")).toBe(true);
    expect(mismaDireccion("/Catalogo", "/catalogo", "")).toBe(true);
    expect(mismaDireccion("/corte", "/catalogo", "")).toBe(false);
    expect(mismaDireccion("/corte", "", "")).toBe(false);
  });
});

describe("dónde está cada cosa", () => {
  it("cada sección de las páginas más usadas dice dónde está", () => {
    const faltan = PAGINAS_EDITABLES.filter((p) => PAGINAS_CON_GUIA.includes(p.id)).flatMap((p) =>
      p.secciones.filter((s) => !dondeDeLaSeccion(p, s)).map((s) => `${p.id}.${s.id}`),
    );
    expect(faltan).toEqual([]);
  });

  it("lo de Google dice que no se ve en la página", () => {
    const portada = PAGINAS_EDITABLES.find((p) => p.id === "portada")!;
    expect(dondeDeLaSeccion(portada, portada.secciones.find((s) => s.id === "buscadores")!)).toMatch(/No se ve/);
  });

  it("cada recorte es de una foto que existe y da una medida razonable", () => {
    for (const c of CAMPOS.values()) {
      const r = recorteDe(c.clave);
      if (!r) continue;
      expect(tipoDe(c.clave), c.clave).toBe("imagen");
      expect(medidaRecomendada(r)).toMatch(/^\d{3,4} × \d{2,4} px$/);
    }
    expect(medidaRecomendada({ compu: 2, celular: 1, ancho: 600 })).toBe("1200 × 600 px");
  });

  it("el índice tiene cada página una sola vez, lo más usado primero", () => {
    const grupos = paginasAgrupadas(PAGINAS_EDITABLES);
    const ids = grupos.flatMap((g) => g.paginas.map((p) => p.id));
    expect(ids.sort()).toEqual(PAGINAS_EDITABLES.map((p) => p.id).sort());
    expect(grupos[0]!.paginas[0]!.id).toBe("portada");
  });
});

describe("a dónde lleva un botón", () => {
  it("las páginas de la lista son las que Go acepta al guardar", () => {
    const go = readFileSync("backend/internal/contenido/enlaces.go", "utf8");
    const lista = go.slice(go.indexOf("var paginasDelSitio"), go.indexOf("}", go.indexOf("var paginasDelSitio")));
    for (const d of PAGINAS_FIJAS) {
      const ruta = d.ruta.split("?")[0]!;
      expect(lista, d.ruta).toContain(`"${ruta}"`);
    }
  });

  it("nombra una dirección conocida y reconoce una de afuera", () => {
    expect(nombreDelDestino("/moldava/")?.nombre).toBe("Moldava");
    expect(nombreDelDestino("/catalogo?cat=placas", [{ nombre: "Placas", ruta: "/catalogo?cat=placas", grupo: "Categorías" }])?.nombre).toBe(
      "Placas",
    );
    expect(nombreDelDestino("https://wa.me/54")).toBeNull();
    expect(esDeAfuera("https://wa.me/54")).toBe(true);
    expect(esDeAfuera("/contacto")).toBe(false);
  });

  it("una de afuera se nombra: Google Maps, WhatsApp o el dominio", () => {
    expect(nombreDeAfuera("https://www.google.com/maps/search/?api=1&query=x")).toBe("Google Maps");
    expect(nombreDeAfuera("https://wa.me/5492235903118")).toBe("WhatsApp");
    expect(nombreDeAfuera("https://www.moldava.com.ar/catalogo")).toBe("moldava.com.ar");
    expect(nombreDeAfuera("mailto:info@mjbj.com.ar")).toBe("Un correo");
  });
});

describe("«Editar esta página» abre el editor en la página exacta", () => {
  it("lleva la dirección de donde se viene, y nunca una de afuera", () => {
    expect(enlaceATextos("ficha", "/catalogo/fenolico")).toBe("/admin/contenido/textos?seccion=ficha&ver=%2Fcatalogo%2Ffenolico");
    expect(enlaceATextos("portada", "//otro.com")).toBe("/admin/contenido/textos?seccion=portada");
    expect(enlaceATextos("portada")).toBe("/admin/contenido/textos?seccion=portada");
  });
});
