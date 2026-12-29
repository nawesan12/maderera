import { describe, expect, it, vi } from "vitest";
import { readFileSync } from "node:fs";
import { bajarArchivo, ERROR_DE_DESCARGA, nombreDeLaDescarga } from "@/lib/descarga";

/**
 * La descarga del paquete del contador no decía que estaba trabajando (la
 * jornada del contador, 29/12/2026): con un año de datos tardaba y el botón se
 * tocaba otra vez. Ahora se pide con `fetch` (el patrón del plano de corte del
 * mostrador), el botón dice «Armando el archivo…» y lo que falla vuelve al
 * cierre con el aviso.
 */
function respuesta(cuerpo: string, init: { status?: number; headers?: Record<string, string>; redirected?: boolean; url?: string }) {
  const r = new Response(cuerpo, { status: init.status ?? 200, headers: init.headers });
  Object.defineProperty(r, "redirected", { value: init.redirected ?? false });
  Object.defineProperty(r, "url", { value: init.url ?? "" });
  return r;
}

describe("el nombre del archivo", () => {
  it("lee filename y filename*", () => {
    expect(nombreDeLaDescarga('attachment; filename="mes-2026-11-para-el-contador.zip"', "x")).toBe("mes-2026-11-para-el-contador.zip");
    expect(nombreDeLaDescarga("attachment; filename*=UTF-8''asientos%20B.csv", "x")).toBe("asientos B.csv");
    expect(nombreDeLaDescarga("attachment; filename=deudores.csv", "x")).toBe("deudores.csv");
    expect(nombreDeLaDescarga(null, "paquete")).toBe("paquete");
  });
});

describe("bajarArchivo", () => {
  const origen = "https://mjbj.test";

  it("guarda el archivo con el nombre que manda la ruta", async () => {
    const guardar = vi.fn();
    const r = await bajarArchivo("/admin/cierre/paquete?periodo=2026-11", {
      origen,
      guardar,
      pedir: async () =>
        respuesta("zip", { headers: { "content-disposition": 'attachment; filename="mes-2026-11-para-el-contador.zip"' } }),
    });
    expect(r).toEqual({ ok: true });
    expect(guardar).toHaveBeenCalledOnce();
    expect(guardar.mock.calls[0][1]).toBe("mes-2026-11-para-el-contador.zip");
  });

  it("la ruta que falló y vuelve al cierre con el aviso: va ahí", async () => {
    const guardar = vi.fn();
    const r = await bajarArchivo("/admin/cierre/paquete?periodo=2026-11", {
      origen,
      guardar,
      pedir: async () =>
        respuesta("<html>", {
          headers: { "content-type": "text/html" },
          redirected: true,
          url: `${origen}/admin/cierre?periodo=2026-11&archivo=fallo`,
        }),
    });
    expect(r).toEqual({ ok: false, irA: "/admin/cierre?periodo=2026-11&archivo=fallo" });
    expect(guardar).not.toHaveBeenCalled();
  });

  it("la vuelta a la misma pantalla se avisa ahí, sin navegar", async () => {
    // Navegar armaba el cierre de nuevo: con la API caída, «Esta pantalla no
    // cargó»; andando, «no se pudo» quedaba en la dirección (29/12/2026).
    const r = await bajarArchivo("/admin/cierre/paquete?periodo=2026-11", {
      origen,
      pantalla: "/admin/cierre",
      guardar: vi.fn(),
      pedir: async () =>
        respuesta("<html>", {
          headers: { "content-type": "text/html" },
          redirected: true,
          url: `${origen}/admin/cierre?periodo=2026-11&archivo=fallo`,
        }),
    });
    expect(r).toEqual({ ok: false, error: ERROR_DE_DESCARGA });
    // La sesión vencida sí lleva a la entrada.
    const vencida = await bajarArchivo("/admin/cierre/paquete", {
      origen,
      pantalla: "/admin/cierre",
      pedir: async () => respuesta("<html>", { redirected: true, url: `${origen}/ingresar?volver=%2Fadmin%2Fcierre` }),
    });
    expect(vencida).toEqual({ ok: false, irA: "/ingresar?volver=%2Fadmin%2Fcierre" });
  });

  it("un error sin vuelta dice el texto de la ruta, y sin red el genérico", async () => {
    const r = await bajarArchivo("/admin/cierre/deudores", {
      origen,
      pedir: async () => respuesta("No se pudo armar el archivo.", { status: 403, headers: { "content-type": "text/plain;charset=UTF-8" } }),
    });
    expect(r).toEqual({ ok: false, error: "No se pudo armar el archivo." });
    const sinRed = await bajarArchivo("/admin/cierre/deudores", {
      origen,
      pedir: async () => {
        throw new TypeError("Failed to fetch");
      },
    });
    expect(sinRed).toEqual({ ok: false, error: ERROR_DE_DESCARGA });
  });

  it("una página que no es un archivo no se guarda", async () => {
    const guardar = vi.fn();
    const r = await bajarArchivo("/admin/cierre/exportar", {
      origen,
      guardar,
      pedir: async () => respuesta("<html>", { headers: { "content-type": "text/html" } }),
    });
    expect(r).toEqual({ ok: false, error: ERROR_DE_DESCARGA });
    expect(guardar).not.toHaveBeenCalled();
  });
});

describe("las descargas del cierre", () => {
  const pagina = readFileSync("app/admin/cierre/page.tsx", "utf8");

  it("ningún enlace de descarga suelto en la pantalla", () => {
    // Todo pasa por BotonDeDescarga, Descarga o ExportarAsientos.
    expect(pagina).not.toMatch(/<a\s[^>]*href=\{`\/admin\/(cierre|compras)\//);
    expect(pagina).not.toMatch(/<a\s[^>]*href=\{descarga\}/);
    expect(readFileSync("app/admin/cierre/acciones-del-mes.tsx", "utf8")).toMatch(
      /<BotonDeDescarga\s+href=\{`\/admin\/cierre\/paquete\?periodo=/,
    );
  });

  it("el botón dice que trabaja y no se toca dos veces", () => {
    const componente = readFileSync("components/admin/descarga.tsx", "utf8");
    expect(componente).toContain('ARMANDO_EL_ARCHIVO = "Armando el archivo…"');
    expect(componente).toContain("if (ocupado.current) return;");
    expect(componente).toContain("aria-disabled:pointer-events-none");
    expect(readFileSync("app/admin/cierre/exportar-asientos.tsx", "utf8")).toContain("useDescarga");
  });

  it("deudores y cuentas a pagar también vuelven al cierre con el aviso", () => {
    for (const ruta of ["app/admin/cierre/deudores/route.ts", "app/admin/cierre/cuentas-a-pagar/route.ts"]) {
      expect(readFileSync(ruta, "utf8")).toContain("volverAlCierre(request,");
    }
  });
});
