import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  ANONIMO,
  GUARDADO,
  MAX_DIRECCION,
  VENCE_MS,
  guardarBorrador,
  leerBorrador,
  olvidarBorrador,
  restaurarBorrador,
  textoDeDireccion,
  type Borrador,
} from "@/lib/checkout/borrador";

/** Un sessionStorage de mentira, como el de una pestaña. */
function pestana() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
    claves: () => [...m.keys()],
  };
}

const deA: Borrador = {
  entrega: "envio",
  sucursalId: "s1",
  zonaId: "z1",
  direccionId: "",
  direccion: "Av. Colón 3200, Mar del Plata",
  medioPago: "efectivo",
  nombre: "Ana A",
  telefono: "2235550000",
  email: "ana@prueba.test",
  notas: "Tocar timbre",
};

const vacio: Borrador = {
  entrega: "retiro",
  sucursalId: "s1",
  zonaId: "z1",
  direccionId: "",
  direccion: "",
  medioPago: "",
  nombre: "",
  telefono: "",
  email: "",
  notas: "",
};

const ofrece = {
  sucursales: ["s1", "s2"],
  zonas: ["z1"],
  direcciones: [],
  medios: ["transferencia", "debito", "efectivo"],
  sesion: { nombre: "", telefono: "", email: "" },
};

/**
 * El borrador de la compra vive en la pestaña (revisión del 26/12/2026): en
 * la compu del mostrador, B terminaba comprando con el correo de A.
 */
describe("el borrador de la compra", () => {
  let s: ReturnType<typeof pestana>;
  beforeEach(() => {
    s = pestana();
    vi.stubGlobal("sessionStorage", s);
  });
  afterEach(() => vi.unstubAllGlobals());

  it("vuelve para la misma persona", () => {
    guardarBorrador(deA, "usuario-a", 1000);
    expect(leerBorrador("usuario-a", 2000)).toEqual(deA);
  });

  it("no pasa a otra persona, ni del anónimo a una sesión, y se borra", () => {
    guardarBorrador(deA, "usuario-a", 1000);
    expect(leerBorrador("usuario-b", 2000)).toEqual({});
    expect(s.getItem(GUARDADO)).toBeNull();

    guardarBorrador(deA, ANONIMO, 1000);
    expect(leerBorrador("usuario-b", 2000)).toEqual({});
  });

  it("vence a las 24 horas", () => {
    guardarBorrador(deA, "usuario-a", 1000);
    expect(leerBorrador("usuario-a", 1000 + VENCE_MS)).toEqual({});
    expect(s.getItem(GUARDADO)).toBeNull();
  });

  it("el de la versión vieja, sin dueño, no vuelve", () => {
    s.setItem("mjbj.compra.v1", JSON.stringify(deA));
    expect(leerBorrador(ANONIMO)).toEqual({});
    expect(s.claves()).toEqual([]);
  });

  it("lo ilegible no rompe y se borra", () => {
    s.setItem(GUARDADO, "{no es json");
    expect(leerBorrador(ANONIMO)).toEqual({});
    expect(s.getItem(GUARDADO)).toBeNull();
  });

  it("olvidar lo borra (al cerrar la sesión y al entrar)", () => {
    guardarBorrador(deA, "usuario-a");
    olvidarBorrador();
    expect(s.claves()).toEqual([]);
  });

  it("sin sessionStorage (navegación privada) sigue sin guardar", () => {
    vi.stubGlobal("sessionStorage", {
      getItem: () => {
        throw new Error("bloqueado");
      },
      setItem: () => {
        throw new Error("bloqueado");
      },
      removeItem: () => {
        throw new Error("bloqueado");
      },
    });
    expect(() => guardarBorrador(deA, ANONIMO)).not.toThrow();
    expect(leerBorrador(ANONIMO)).toEqual({});
    expect(() => olvidarBorrador()).not.toThrow();
  });
});

describe("restaurar lo guardado", () => {
  it("vuelve lo que sigue valiendo", () => {
    expect(restaurarBorrador(vacio, deA, ofrece)).toEqual(deA);
  });

  it("nunca pisa el nombre, el teléfono ni el correo que trae la sesión", () => {
    const sesion = { nombre: "Beto B", telefono: "2235551111", email: "beto@prueba.test" };
    const inicial = { ...vacio, ...sesion };
    const b = restaurarBorrador(inicial, deA, { ...ofrece, sesion });
    expect([b.nombre, b.telefono, b.email]).toEqual([sesion.nombre, sesion.telefono, sesion.email]);
    // Lo que la sesión no sabe sí vuelve (la misma persona lo tipeó).
    const sinTel = restaurarBorrador({ ...inicial, telefono: "" }, deA, { ...ofrece, sesion: { ...sesion, telefono: "" } });
    expect(sinTel.telefono).toBe(deA.telefono);
  });

  it("un medio que ya no se ofrece no vuelve (su descuento tampoco)", () => {
    const b = restaurarBorrador(vacio, deA, { ...ofrece, medios: ["transferencia", "debito"] });
    expect(b.medioPago).toBe("");
  });

  it("la cuenta corriente vuelve solo si se ofrece", () => {
    const cc = { ...deA, medioPago: "cuenta_corriente" };
    expect(restaurarBorrador(vacio, cc, ofrece).medioPago).toBe("");
    expect(restaurarBorrador(vacio, cc, { ...ofrece, medios: [...ofrece.medios, "cuenta_corriente"] }).medioPago).toBe(
      "cuenta_corriente",
    );
  });

  it("una sucursal o una zona que ya no está no vuelve", () => {
    const b = restaurarBorrador(vacio, { ...deA, sucursalId: "s9", zonaId: "z9" }, ofrece);
    expect([b.sucursalId, b.zonaId]).toEqual(["s1", "z1"]);
  });

  it("una dirección guardada vuelve con su texto de hoy; una borrada, no", () => {
    const dirs = { ...ofrece, direcciones: [{ id: "d1", texto: "Brown 123, Mar del Plata" }] };
    const b = restaurarBorrador(vacio, { ...deA, direccionId: "d1", direccion: "texto viejo" }, dirs);
    expect([b.direccionId, b.direccion]).toEqual(["d1", "Brown 123, Mar del Plata"]);
    const borrada = restaurarBorrador({ ...vacio, direccionId: "d1", direccion: "Brown 123, Mar del Plata" }, { ...deA, direccionId: "d7" }, dirs);
    expect(borrada.direccionId).toBe("d1");
  });
});

describe("el texto de una dirección guardada", () => {
  const d = { calle: "Brown 123", localidad: "Mar del Plata", notas: null };

  it("con la nota si entra", () => {
    expect(textoDeDireccion({ ...d, notas: "Portón verde" })).toBe("Brown 123, Mar del Plata (Portón verde)");
  });

  it("nunca pasa el tope de Go: sin la nota, o recortado", () => {
    const larga = textoDeDireccion({ ...d, notas: "x".repeat(300) });
    expect(larga).toBe("Brown 123, Mar del Plata");
    const calleLarga = textoDeDireccion({ calle: "y".repeat(400), localidad: "Mar del Plata", notas: null });
    expect(calleLarga.length).toBeLessThanOrEqual(MAX_DIRECCION);
  });
});
