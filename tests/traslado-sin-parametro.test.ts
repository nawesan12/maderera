import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { urlSinParametro } from "@/lib/url-sin-parametro";

describe("el traslado abierto desde el inicio no se reabre al recargar", () => {
  it("saca ?trasladar y deja el resto", () => {
    expect(urlSinParametro("https://x.test/admin/stock?trasladar=1", "trasladar")).toBe("/admin/stock");
    expect(urlSinParametro("https://x.test/admin/stock?q=mdf&trasladar=1#a", "trasladar")).toBe("/admin/stock?q=mdf#a");
    expect(urlSinParametro("https://x.test/admin/stock?q=mdf", "trasladar")).toBeNull();
  });

  it("el diálogo lo limpia al abrirse", () => {
    const fuente = readFileSync("app/admin/stock/dialogo-traslado.tsx", "utf8");
    expect(fuente).toContain('urlSinParametro(window.location.href, "trasladar")');
    expect(fuente).toContain("window.history.replaceState");
  });
});
