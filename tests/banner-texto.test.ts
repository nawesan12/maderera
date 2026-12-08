import { describe, expect, it } from "vitest";
import {
  POSICIONES,
  esEnlaceExterno,
  nombreDePosicion,
  normalizarEnlace,
  posicionDe,
} from "@/lib/banner-texto";

/*
 * El enlace del banner lo valida Go; el panel avisa antes con la misma regla.
 * Si una de las dos se corre, el panel deja pasar algo que Go rechaza (o al
 * revés), y la clienta ve un error que no entiende.
 */
describe("enlace del banner", () => {
  it("acepta direcciones del sitio y completas de afuera", () => {
    expect(normalizarEnlace("/catalogo?cat=placas")).toBe("/catalogo?cat=placas");
    expect(normalizarEnlace("https://www.bna.com.ar/promo")).toBe("https://www.bna.com.ar/promo");
    expect(normalizarEnlace("  ")).toBe("");
  });

  it("completa «www.» con https", () => {
    expect(normalizarEnlace("www.modo.com.ar")).toBe("https://www.modo.com.ar");
  });

  it("rechaza lo que el navegador leería como otra cosa", () => {
    for (const malo of [
      "javascript:alert(1)",
      "//otro.sitio/x",
      "/\\otro.sitio",
      "catalogo",
      "https://",
      "ftp://a.com/x",
      "https://a b.com",
      "https://usuario:clave@a.com",
    ]) {
      expect(normalizarEnlace(malo), malo).toBeNull();
    }
  });

  it("sabe cuál sale del sitio", () => {
    expect(esEnlaceExterno("https://modo.com.ar")).toBe(true);
    expect(esEnlaceExterno("/catalogo")).toBe(false);
    expect(esEnlaceExterno(null)).toBe(false);
  });
});

describe("posición del texto", () => {
  it("son nueve, fila por fila", () => {
    expect(POSICIONES).toHaveLength(9);
    expect(POSICIONES[0]).toBe("izquierda-arriba");
    expect(POSICIONES[4]).toBe("centro-medio");
    expect(POSICIONES[8]).toBe("derecha-abajo");
  });

  it("lo que no reconoce vuelve al lugar de siempre", () => {
    expect(posicionDe("derecha-abajo")).toBe("derecha-abajo");
    expect(posicionDe("afuera")).toBe("izquierda-medio");
    expect(posicionDe(undefined)).toBe("izquierda-medio");
  });

  it("tiene nombre para el lector de pantalla", () => {
    expect(nombreDePosicion("derecha-arriba")).toBe("Arriba, a la derecha");
  });
});
