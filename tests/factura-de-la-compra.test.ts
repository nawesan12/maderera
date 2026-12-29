import { describe, expect, it } from "vitest";
import {
  FACTURA_VACIA,
  MENSAJES_DE_FACTURA as M,
  camposDeFactura,
  cuitMientrasSeEscribe,
  problemaDelCuit,
  validarFactura,
  type DatosDeFactura,
} from "@/lib/checkout/factura";
import { primerError, validarCompra } from "@/lib/checkout/validar";

const bien: DatosDeFactura = {
  tipo: "cuit",
  cuit: "30-71234567-1",
  razonSocial: "Carpintería Don Ernesto S.R.L.",
  condicionIva: "responsable_inscripto",
  calle: "Av. Colón 1234",
  localidad: "Mar del Plata",
  provincia: "Buenos Aires",
  codigoPostal: "7600",
  email: "",
};

describe("la factura de la compra", () => {
  it("consumidor final no pide nada y viaja como tal", () => {
    expect(validarFactura({ ...FACTURA_VACIA, cuit: "basura" })).toEqual({});
    expect(camposDeFactura(FACTURA_VACIA)).toEqual({ factura: "consumidor_final" });
  });

  it("con todo bien no marca nada", () => {
    expect(validarFactura(bien)).toEqual({});
    expect(validarFactura({ ...bien, codigoPostal: "B7600ABC", email: "facturas@ernesto.com.ar" })).toEqual({});
  });

  it("el CUIT, con los mismos mensajes que Go", () => {
    expect(problemaDelCuit("")).toBe(M.cuit);
    expect(problemaDelCuit("30-71234567-2")).toBe(M.cuitMal);
    expect(problemaDelCuit("3071234567")).toBe(M.cuitLargo);
    expect(problemaDelCuit("30712345a71")).toBe(M.cuitLargo);
    expect(problemaDelCuit("20.123.456")).toBe(M.conDni);
    expect(problemaDelCuit("30 71234567 1")).toBeNull();
  });

  it("marca cada campo que falta, en el orden de la pantalla", () => {
    const e = validarFactura({ ...bien, cuit: "", razonSocial: " ", calle: "", localidad: "", provincia: "Narnia", codigoPostal: "76", email: "x@" });
    expect(e).toEqual({
      facturaCuit: M.cuit,
      facturaRazonSocial: M.razon,
      facturaCalle: M.calle,
      facturaLocalidad: M.localidad,
      facturaProvincia: M.provincia,
      facturaCodigoPostal: M.codigo,
      facturaEmail: M.correo,
    });
    const compra = validarCompra(
      { nombre: "Lucía", telefono: "223 555-1234", email: "lucia@ejemplo.com", entrega: "retiro", sucursalId: "s1", zonaId: "", direccion: "", medioPago: "" },
      { faltaMedio: "Elegí cómo pagás." },
      { ...bien, cuit: "1" },
    );
    expect(primerError(compra)).toBe("facturaCuit");
  });

  it("los guiones del CUIT van solos mientras se escribe", () => {
    expect(cuitMientrasSeEscribe("30")).toBe("30");
    expect(cuitMientrasSeEscribe("307123")).toBe("30-7123");
    expect(cuitMientrasSeEscribe("30712345671")).toBe("30-71234567-1");
    expect(cuitMientrasSeEscribe("30-71234567-19")).toBe("30-71234567-1");
  });

  it("viaja con los nombres de Go", () => {
    expect(camposDeFactura(bien)).toMatchObject({ factura: "cuit", facturaCuit: "30-71234567-1", facturaProvincia: "Buenos Aires" });
  });
});
