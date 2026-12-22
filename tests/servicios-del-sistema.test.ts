import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import {
  AvisoDelSistema,
  TarjetaDeServicio,
  ordenarServicios,
  ultimaRevision,
  vigiaDetenida,
  type Servicio,
} from "@/components/admin/servicios-del-sistema";

/**
 * Las tarjetas de /admin/sistema y el aviso del inicio (casos de operación y
 * fallas): lo que no anda primero, con qué hacer y a dónde ir.
 */

const ahora = new Date("2026-12-22T12:00:00Z");

function servicio(clave: string, estado: Servicio["estado"], extra: Partial<Servicio> = {}): Servicio {
  return {
    clave,
    nombre: clave,
    estado,
    titulo: "",
    detalle: "",
    queHacer: "",
    href: "",
    desde: ahora.toISOString(),
    ultimoBienAt: null,
    chequeadoAt: ahora.toISOString(),
    avisadoAt: null,
    ...extra,
  };
}

const tokenVencido = servicio("whatsapp", "falla", {
  nombre: "WhatsApp",
  titulo: "El bot de WhatsApp no contesta",
  detalle: "El token de Meta venció o lo revocaron: no sale ningún mensaje.",
  queHacer: "Hay que generar uno nuevo y permanente en Meta.",
  href: "/admin/whatsapp/configuracion",
  ultimoBienAt: "2026-12-22T09:00:00Z",
});

describe("servicios del sistema", () => {
  it("ordena lo que no anda primero y respeta el orden de la vigía adentro", () => {
    const lista = [
      servicio("correo", "bien"),
      servicio("arca", "apagado"),
      servicio("disco", "atencion"),
      servicio("whatsapp", "falla"),
      servicio("cola", "bien"),
    ];
    expect(ordenarServicios(lista).map((s) => s.clave)).toEqual(["whatsapp", "disco", "correo", "cola", "arca"]);
  });

  it("la tarjeta de una falla dice qué pasa, qué hacer y lleva a arreglarlo", () => {
    const html = renderToStaticMarkup(createElement(TarjetaDeServicio, { s: tokenVencido }));
    expect(html).toContain("No anda");
    expect(html).toContain("El bot de WhatsApp no contesta");
    expect(html).toContain("Qué hacer: </span>Hay que generar uno nuevo");
    expect(html).toContain('href="/admin/whatsapp/configuracion"');
    expect(html).toContain("Anduvo bien por última vez");
  });

  it("la tarjeta de lo que anda no lleva botón ni título de problema", () => {
    const html = renderToStaticMarkup(
      createElement(TarjetaDeServicio, { s: servicio("correo", "bien", { nombre: "Correo", detalle: "Salen bien.", href: "/admin/correos" }) }),
    );
    expect(html).toContain("Anda");
    expect(html).toContain("Salen bien.");
    expect(html).not.toContain("href=");
    expect(html).toContain("Revisado");
  });

  it("el inicio muestra lo que no anda y no repite lo que ya está en los avisos de conexión", () => {
    const disco = servicio("disco", "falla", { titulo: "El disco del servidor está casi lleno", detalle: "96 % usado." });
    const nada = renderToStaticMarkup(createElement(AvisoDelSistema, { servicios: [tokenVencido], yaAvisados: ["whatsapp"] }));
    expect(nada).toBe("");
    const html = renderToStaticMarkup(
      createElement(AvisoDelSistema, { servicios: [tokenVencido, disco, servicio("cola", "atencion")], yaAvisados: [] }),
    );
    expect(html).toContain("El bot de WhatsApp no contesta");
    expect(html).toContain("Y 1 cosa más del sistema.");
    expect(html).toContain('href="/admin/sistema"');
  });

  it("se da cuenta de que la vigía dejó de revisar", () => {
    const revisado = ultimaRevision([servicio("correo", "bien", { chequeadoAt: "2026-12-22T11:50:00Z" })]);
    expect(vigiaDetenida(revisado, ahora)).toBe(false);
    expect(vigiaDetenida(revisado, new Date("2026-12-22T12:30:00Z"))).toBe(true);
    expect(vigiaDetenida(ultimaRevision([]), ahora)).toBe(false);
  });
});
