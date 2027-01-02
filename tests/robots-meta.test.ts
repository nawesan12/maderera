import { afterEach, describe, expect, it, vi } from "vitest";
import robots from "@/app/robots";

// Con el sitio sin indexar (el dominio provisorio), los buscadores quedan
// afuera pero el agente de Meta del WhatsApp igual lee las preguntas
// frecuentes y el feed.
describe("robots con el sitio sin indexar", () => {
  afterEach(() => vi.unstubAllEnvs());

  it("deja entrar a Meta a lo que lee su agente y a nadie más", () => {
    vi.stubEnv("SEO_INDEXAR", "no");
    const reglas = [robots().rules].flat();
    const todos = reglas.find((r) => r.userAgent === "*");
    expect(todos?.disallow).toBe("/");
    const meta = reglas.find((r) => Array.isArray(r.userAgent) && r.userAgent.includes("Meta-ExternalAgent"));
    expect(meta?.allow).toContain("/preguntas-frecuentes");
    expect(meta?.allow).toContain("/feeds/");
    expect(meta?.disallow).toBe("/");
  });
});
