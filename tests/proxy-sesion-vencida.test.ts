import { describe, expect, it } from "vitest";
import { NextRequest } from "next/server";
import { proxy } from "@/proxy";

/**
 * La sesión que vence con la pantalla abierta (recorrido de stock, 17/12): el
 * + del stock mandaba la acción, el proxy contestaba un 307 al ingreso y el
 * panel mostraba «Esta pantalla no cargó». A una acción se le contesta con la
 * redirección que entiende Next.
 */
describe("la sesión vencida en una acción del panel", () => {
  it("la acción sin sesión navega al ingreso y vuelve a la pantalla", async () => {
    const r = new NextRequest(new URL("/admin/stock", "http://localhost"), {
      method: "POST",
      headers: { "next-action": "abc123" },
    });
    const salida = await proxy(r);
    expect(salida.status).toBe(200);
    expect(salida.headers.get("location")).toBeNull();
    expect(salida.headers.get("x-action-redirect")).toBe("/ingresar?volver=%2Fadmin%2Fstock;replace");
  });

  it("la navegación sin sesión sigue siendo un 307", async () => {
    const salida = await proxy(new NextRequest(new URL("/admin/stock", "http://localhost")));
    expect(salida.status).toBe(307);
    expect(salida.headers.get("location")).toContain("/ingresar?volver=%2Fadmin%2Fstock");
  });
});
