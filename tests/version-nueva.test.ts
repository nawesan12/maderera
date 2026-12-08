import { describe, expect, it } from "vitest";
import { esVersionVieja } from "@/lib/version-nueva";

describe("la pestaña de antes de un despliegue (8/12/2026)", () => {
  it("reconoce la acción del servidor que ya no existe y los archivos que faltan", () => {
    for (const m of [
      'Failed to find Server Action "40f35cbc6a8868c176eb351e4587f7714f8087eb4a". This request might be from an older or newer deployment.',
      'Server Action "abc" was not found on the server.',
      "Loading chunk 4521 failed.",
      "Failed to fetch dynamically imported module: https://mjbj.iamnaw.dev/_next/static/chunks/x.js",
    ]) {
      expect(esVersionVieja(new Error(m))).toBe(true);
    }
    const chunk = new Error("x");
    chunk.name = "ChunkLoadError";
    expect(esVersionVieja(chunk)).toBe(true);
  });

  it("no confunde un error común con una versión vieja", () => {
    expect(esVersionVieja(new Error("Cannot read properties of undefined (reading 'id')"))).toBe(false);
    expect(esVersionVieja(undefined)).toBe(false);
  });
});
