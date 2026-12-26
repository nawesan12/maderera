import { describe, expect, it } from "vitest";
import { primerError, validarCompra, type DatosDeLaCompra } from "@/lib/checkout/validar";

const bien: DatosDeLaCompra = {
  nombre: "Lucía Fernández",
  telefono: "223 555-1234",
  email: "lucia@ejemplo.com",
  entrega: "retiro",
  sucursalId: "s1",
  zonaId: "",
  direccion: "",
  medioPago: "efectivo",
};
const msj = { faltaMedio: "Elegí cómo pagás." };

describe("lo que la compra revisa antes de mandar", () => {
  it("con todo bien no marca nada", () => {
    expect(validarCompra(bien, msj)).toEqual({});
  });
  it("marca cada campo con el mensaje de Go", () => {
    const e = validarCompra({ ...bien, nombre: " ", telefono: "123", email: "lucia@", medioPago: "" }, msj);
    expect(e).toEqual({
      nombre: "Necesitamos tu nombre.",
      telefono: "Dejanos un teléfono para coordinar.",
      email: "Revisá el correo.",
      medioPago: "Elegí cómo pagás.",
    });
  });
  it("el envío pide zona y dirección; el retiro, la sucursal", () => {
    expect(validarCompra({ ...bien, entrega: "envio" }, msj)).toEqual({
      zonaId: "Elegí la zona del envío.",
      direccion: "Escribí la dirección de entrega.",
    });
    expect(validarCompra({ ...bien, sucursalId: "" }, msj)).toEqual({ sucursalId: "Elegí en qué sucursal lo vas a retirar." });
  });
  it("el foco va al primero en el orden de la pantalla", () => {
    expect(primerError({ medioPago: "x", nombre: "y", direccion: "z" })).toBe("direccion");
    expect(primerError({})).toBeNull();
  });
});
