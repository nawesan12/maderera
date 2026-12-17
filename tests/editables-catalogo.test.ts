import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { CAMPOS } from "@/lib/sitio/editables";
import {
  CORTE,
  PAGINAS_DEL_CATALOGO,
  TARJETA,
  claveDeRubro,
  clavesDeCategoria,
  porDefectoDe,
  resolver,
} from "@/lib/sitio/editables/catalogo";
import { partes, rellenar, renglones } from "@/lib/sitio/editables/rellenar";
import { TEXTOS_DE_CATEGORIA, TEXTOS_DE_RUBRO } from "@/lib/textos-categorias";

describe("lo editable del catálogo, la ficha, el corte y el stock", () => {
  it("están en el registro que lee el panel", () => {
    for (const p of PAGINAS_DEL_CATALOGO)
      for (const s of p.secciones) for (const c of s.campos) expect(CAMPOS.get(c.clave), c.clave).toBe(c);
  });

  it("cada categoría y cada rubro con texto se puede editar, con el texto de siempre", () => {
    for (const [slug, texto] of Object.entries(TEXTOS_DE_CATEGORIA)) {
      const k = clavesDeCategoria(slug);
      expect(CAMPOS.get(k.titulo)?.porDefecto).toBe(texto.titulo);
      expect(renglones(String(CAMPOS.get(k.parrafos)?.porDefecto))).toEqual(texto.parrafos);
      expect(renglones(String(CAMPOS.get(k.incluye)?.porDefecto))).toEqual(texto.incluye);
    }
    for (const [slug, texto] of Object.entries(TEXTOS_DE_RUBRO)) expect(CAMPOS.get(claveDeRubro(slug))?.porDefecto).toBe(texto);
  });

  it("un grupo se resuelve entero, con lo cambiado o lo de siempre", () => {
    const deSiempre = porDefectoDe(TARJETA);
    expect(deSiempre.agregar).toBe("Agregar");
    const cambiado = resolver((clave) => (clave === TARJETA.agregar.clave ? "Sumar" : String(CAMPOS.get(clave)!.porDefecto)), TARJETA);
    expect(cambiado).toEqual({ ...deSiempre, agregar: "Sumar" });
    expect(porDefectoDe(CORTE).titulo).toBe("Corte de placas a medida");
  });

  it("los marcadores se completan, y uno sin valor queda a la vista", () => {
    expect(rellenar("Hola! Quería consultar por {producto}.", { producto: "MDF" })).toBe("Hola! Quería consultar por MDF.");
    expect(rellenar("{n} lados {otro}", { n: 3 })).toBe("3 lados {otro}");
    expect(partes("Si tenés cuenta, {entrar} para ver.")).toEqual(["Si tenés cuenta, ", { marcador: "entrar" }, " para ver."]);
    expect(renglones("uno\n\n  dos \n")).toEqual(["uno", "dos"]);
  });

  it("los componentes del navegador no se traen el registro entero", () => {
    // Con un import de valor, los valores de siempre de todo el catálogo
    // viajarían al navegador: los textos llegan por props y acá van solo los tipos.
    const deCliente = [
      "components/catalogo/aviso-gremio.tsx",
      "components/catalogo/filtros.tsx",
      "components/catalogo/selector-variante.tsx",
      "components/catalogo/tarjeta-de-producto.tsx",
      "app/(public)/corte/vista.tsx",
    ];
    for (const f of deCliente) {
      const s = readFileSync(f, "utf8");
      expect(s.startsWith('"use client"'), f).toBe(true);
      for (const m of s.matchAll(/^import (type )?[^;]*from "@\/lib\/sitio\/editables\/catalogo";$/gm)) expect(m[1], f).toBe("type ");
    }
  });
});
