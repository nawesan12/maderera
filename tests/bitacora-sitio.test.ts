import { describe, expect, it } from "vitest";
import { textoDelSitioLegible } from "@/lib/sitio/editables/en-la-bitacora";
import { CAMPOS } from "@/lib/sitio/editables";
import { renglonesDelDetalle } from "@/lib/bitacora-detalle";

/** La bitácora dice dónde está el texto del sitio, no su clave. */
describe("textos del sitio en la bitácora", () => {
  const [clave] = [...CAMPOS.keys()];

  it("un texto y una foto, con su página", () => {
    expect(textoDelSitioLegible(`Sitio: ${clave}`)).toMatch(/^Cambió un texto del sitio: .+ › .+ › .+$/);
    expect(textoDelSitioLegible(`Sitio: foto de ${clave}`)).toMatch(/^Cambió una foto del sitio: /);
  });

  it("lo demás queda como vino", () => {
    expect(textoDelSitioLegible("Sitio: una.clave.que.no.existe")).toBe("Sitio: una.clave.que.no.existe");
    expect(textoDelSitioLegible("Dio de alta a Ana")).toBe("Dio de alta a Ana");
  });
});

/** Objeciones de la dueña (21/12): ni rutas de archivos ni «→ —». */
describe("el antes y después de un cambio del sitio", () => {
  const foto = "/subidas/sitio-c3f5f949-090f-46f8-86a0-40f68f9667da.jpg";
  it("una foto se dice en palabras", () => {
    expect(renglonesDelDetalle(JSON.stringify({ antes: "", despues: foto }), "texto_del_sitio")).toEqual(["Puso una foto nueva"]);
    expect(renglonesDelDetalle(JSON.stringify({ antes: foto, despues: "" }), "texto_del_sitio")).toEqual(["Sacó la foto (vuelve la original)"]);
    expect(renglonesDelDetalle(JSON.stringify({ antes: foto, despues: "/subidas/otra.webp" }), "texto_del_sitio")).toEqual(["Cambió la foto"]);
  });
  it("un texto borrado vuelve al original", () => {
    expect(renglonesDelDetalle(JSON.stringify({ antes: "Hola", despues: "" }), "texto_del_sitio")).toEqual(["Hola → el texto original"]);
  });
  it("una foto que se saca dice que es una foto", () => {
    const deFoto = [...CAMPOS.keys()].find((c) => c.endsWith(".imagen"));
    expect(deFoto).toBeTruthy();
    expect(textoDelSitioLegible(`Sitio: ${deFoto}`)).toMatch(/^Cambió una foto del sitio: /);
  });
});
