import { describe, expect, it } from "vitest";
import { accionConSenal, conClave, conSenal, SIN_SENAL, SIN_SENAL_CON_CLAVE } from "@/lib/sin-senal";
import { esSesionCerrada, SESION_CERRADA, tituloDelProblema } from "@/lib/api/mensajes";

/**
 * Cuando el pedido no llega al servidor (casos sin señal y a la vez, 6 a 8).
 *
 * Se prueba porque de esto depende que el formulario largo no se pierda: la
 * acción de `useActionState` que tira una excepción manda la pantalla entera
 * a «Algo salió mal» y los veinte campos del producto se van con ella.
 */
describe("sin señal", () => {
  const sinRed = () => Promise.reject(new TypeError("Failed to fetch"));

  it("conSenal devuelve el aviso en vez de tirar", async () => {
    expect(await conSenal(sinRed)).toEqual({ error: SIN_SENAL });
    expect(await conSenal(sinRed, SIN_SENAL_CON_CLAVE)).toEqual({ error: SIN_SENAL_CON_CLAVE });
  });

  it("un error de verdad sigue su camino", async () => {
    await expect(conSenal(() => Promise.reject(new Error("la base")))).rejects.toThrow("la base");
  });

  it("la acción del formulario vuelve al estado anterior con el aviso", async () => {
    type Estado = { error?: string; campo?: string; ok?: string };
    const guardar = accionConSenal<Estado, [FormData]>(() => Promise.reject(new TypeError("Load failed")));
    expect(await guardar({ campo: "sku" }, new FormData())).toEqual({ campo: "sku", error: SIN_SENAL });
  });

  it("con señal, lo que contesta la acción, tal cual", async () => {
    const guardar = accionConSenal(async (_: { ok?: string; error?: string }, n: number) => ({ ok: `guardado ${n}` }));
    expect(await guardar({}, 3)).toEqual({ ok: "guardado 3" });
  });

  it("una redirección de Next no es falta de señal", async () => {
    const redireccion = Object.assign(new Error("NEXT_REDIRECT"), { digest: "NEXT_REDIRECT;replace;/admin;307;" });
    const guardar = accionConSenal<{ error?: string }, []>(() => Promise.reject(redireccion));
    await expect(guardar({})).rejects.toBe(redireccion);
  });
});

describe("la clave del formulario que crea algo", () => {
  type Estado = { error?: string };
  function armar(respuestas: Estado[]) {
    const claves: string[] = [];
    let n = 0;
    const accion = conClave<Estado>(
      async (_previo, datos) => {
        claves.push(String(datos.get("clave")));
        return respuestas.shift() ?? {};
      },
      () => `clave-${++n}`,
    );
    return { accion, claves };
  }
  const datos = (nombre: string) => {
    const f = new FormData();
    f.set("nombre", nombre);
    return f;
  };

  it("sin señal, el reintento lleva la misma aunque se corrija un dato", async () => {
    const { accion, claves } = armar([{ error: SIN_SENAL_CON_CLAVE }, {}]);
    await accion({}, datos("Juan"));
    await accion({}, datos("Juan Pérez"));
    expect(claves).toEqual(["clave-1", "clave-1"]);
  });

  it("si Go contestó, lo mismo va con la misma y lo cambiado con otra", async () => {
    const { accion, claves } = armar([{ error: "Esa factura ya salió como Factura B 0003-00000001 con otros datos." }, { error: "x" }, {}]);
    await accion({}, datos("Ana"));
    await accion({}, datos("Ana"));
    await accion({}, datos("Ana Gómez"));
    expect(claves).toEqual(["clave-1", "clave-1", "clave-2"]);
  });

  it("la clave que trae el formulario no cuenta para la huella", async () => {
    const { accion, claves } = armar([{ error: "x" }, {}]);
    const a = datos("Ana");
    a.set("clave", "vieja");
    await accion({}, a);
    await accion({}, datos("Ana"));
    expect(claves).toEqual(["clave-1", "clave-1"]);
  });
});

describe("la sesión que se cerró con la pantalla abierta", () => {
  it("el 401 de Go dice que se cerró y cómo seguir sin perder lo cargado", () => {
    expect(esSesionCerrada(401, "Tenés que entrar para hacer esto.")).toBe(true);
    expect(esSesionCerrada(401, undefined)).toBe(true);
    expect(tituloDelProblema("Unauthorized", 401, "No se pudo guardar.")).toBe(SESION_CERRADA);
  });
  it("otro rechazo con su texto no se confunde", () => {
    expect(esSesionCerrada(401, "La clave de la casilla cambió. Volvé a entrar.")).toBe(false);
    expect(esSesionCerrada(403, undefined)).toBe(false);
  });
});
