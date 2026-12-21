import { describe, expect, it } from "vitest";
import { formatearMonto } from "@/lib/formato";
import { avisoDeVentaHecha } from "@/lib/mostrador/aviso-de-venta";
import { ATAJOS, enterDelBuscador } from "@/lib/mostrador/atajos";
import { buscarVariantes, type VarianteLocal } from "@/lib/mostrador/offline/busqueda-local";

/*
 * Las objeciones del sábado a la mañana (docs/objeciones-del-sabado.md): lo
 * que se calcula en el navegador, con su prueba.
 */

describe("S-04 · el aviso dice si se cobró, cuánto y por dónde", () => {
  it("contado en efectivo", () => {
    expect(
      avisoDeVentaHecha({ numero: "PED-1", total: 102051, nueva: true, pagos: [{ medio: "efectivo", importe: 102051 }], cliente: "Consumidor final" }),
    ).toBe(`PED-1 cobrada: ${formatearMonto(102051)} en efectivo.`);
  });

  it("partido en dos medios", () => {
    expect(
      avisoDeVentaHecha({
        numero: "PED-2",
        total: 248566,
        nueva: true,
        pagos: [
          { medio: "efectivo", importe: 100000 },
          { medio: "transferencia", importe: 148566 },
        ],
        cliente: "Ramos",
      }),
    ).toBe(`PED-2 cobrada: ${formatearMonto(248566)} en efectivo + transferencia.`);
  });

  it("a cuenta corriente no dice cobrada", () => {
    const t = avisoDeVentaHecha({ numero: "PED-3", total: 123450, nueva: true, pagos: [{ medio: "cuenta_corriente", importe: 123450 }], cliente: "Pérez Construcciones" });
    expect(t).toBe(`PED-3 anotada a la cuenta de Pérez Construcciones: ${formatearMonto(123450)}.`);
    expect(t).not.toMatch(/cobrada/);
  });

  it("el reintento dice que no se cobró dos veces", () => {
    expect(avisoDeVentaHecha({ numero: "PED-4", total: 1, nueva: false, pagos: [], cliente: "x" })).toMatch(/PED-4.*No se cobró dos veces/);
  });
});

describe("S-06 · el código de barras que no está no abre la carga a mano", () => {
  const base = { ctrl: false, shift: false, alt: false, hayResultado: false, seCorta: false, resuelto: true };
  it("13 dígitos sin resultado: avisa y limpia", () => {
    expect(enterDelBuscador({ ...base, texto: "7790000000001" })).toEqual({ que: "codigoDesconocido" });
  });
  it("texto que no está: sigue abriendo la carga a mano", () => {
    expect(enterDelBuscador({ ...base, texto: "flete centro" })).toEqual({ que: "aMano" });
    expect(enterDelBuscador({ ...base, texto: "1234" })).toEqual({ que: "aMano" });
  });
  it("el código que sí está se agrega", () => {
    expect(enterDelBuscador({ ...base, texto: "7791234567890", hayResultado: true })).toMatchObject({ que: "agregar" });
  });
});

describe("S-01 · el buscador pone primero lo que se vende", () => {
  const v = (id: string, producto: string, busqueda: string, sortOrder: number): VarianteLocal => ({
    variantId: id,
    sku: id,
    producto,
    medida: "",
    unidad: "unidad",
    busqueda,
    sortOrder,
  });
  const indice = [
    ...Array.from({ length: 12 }, (_, i) => v(`LIS-${i}`, "Listón 9x20", "liston 9x20 molduras de pino", i)),
    v("TIR-0", "Tirante Pino", "tirante pino 2x3", 0),
    v("TIR-1", "Tirante Pino", "tirante pino 2x4", 50),
  ];
  it("la palabra en el nombre gana a la categoría, y lo que tiene precio va antes", () => {
    const r = buscarVariantes(indice, "pino", 12, (x) => x.variantId !== "TIR-1");
    expect(r.slice(0, 2).map((x) => x.variantId)).toEqual(["TIR-1", "TIR-0"]);
  });
});

describe("S-05 · el cheque tiene tecla", () => {
  it("Alt + 5", () => {
    expect(ATAJOS.some((a) => a.accion === "medio5" && a.teclas === "Alt + 5")).toBe(true);
  });
});
