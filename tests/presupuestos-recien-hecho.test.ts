import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { esRecienHecho, MINUTOS_DE_RECIEN_HECHO } from "@/lib/formato";

describe("presupuesto recién hecho", () => {
  const ahora = Date.parse("2026-12-27T15:00:00Z");
  it("marca lo de la última media hora", () => {
    expect(esRecienHecho(new Date(ahora - 10_000), ahora)).toBe(true);
    expect(esRecienHecho(new Date(ahora - 29 * 60_000), ahora)).toBe(true);
    expect(esRecienHecho(new Date(ahora - 31 * 60_000), ahora)).toBe(false);
    expect(esRecienHecho(null, ahora)).toBe(false);
  });

  it("usa los mismos minutos que Go", () => {
    const go = readFileSync("backend/internal/pedidos/lecturas.go", "utf8");
    expect(go).toContain(`const MinutosDeRecienHecho = ${MINUTOS_DE_RECIEN_HECHO}`);
  });

  it("la lista lo marca", () => {
    const pagina = readFileSync("app/admin/presupuestos/page.tsx", "utf8");
    expect(pagina).toContain("esRecienHecho(p.createdAt)");
    expect(pagina).toContain("Recién hecho");
  });
});
