import { describe, expect, it } from "vitest";
import { textoDelSitioLegible } from "@/lib/sitio/editables/en-la-bitacora";
import { CAMPOS } from "@/lib/sitio/editables";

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
