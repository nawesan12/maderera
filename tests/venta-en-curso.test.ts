import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  guardarVentaEnCurso,
  latirVentaEnCurso,
  leerVentaEnCurso,
  soltarVentaEnCurso,
} from "@/lib/mostrador/venta-en-curso";

/**
 * La venta a medio cargar del mostrador, una por pestaña (casos sin señal y a
 * la vez, 17).
 *
 * Se prueba porque con una sola por sucursal la segunda pestaña arrancaba con
 * la venta de la primera, con su misma clave, y cobrar en las dos era cobrar
 * la misma venta dos veces con renglones distintos.
 */

class Almacen {
  private m = new Map<string, string>();
  get length() {
    return this.m.size;
  }
  key(i: number) {
    return [...this.m.keys()][i] ?? null;
  }
  getItem(k: string) {
    return this.m.get(k) ?? null;
  }
  setItem(k: string, v: string) {
    this.m.set(k, v);
  }
  removeItem(k: string) {
    this.m.delete(k);
  }
}

const local = new Almacen();
/** Cada pestaña tiene su sessionStorage; el localStorage es uno solo. */
const pestanas = { a: new Almacen(), b: new Almacen() };
function en(p: keyof typeof pestanas) {
  vi.stubGlobal("window", { localStorage: local, sessionStorage: pestanas[p] });
}

describe("la venta en curso, por pestaña", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-22T15:00:00Z"));
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("la segunda pestaña no arranca con la venta de la primera", () => {
    en("a");
    guardarVentaEnCurso("central", { cliente: "Gómez", clave: "k1" });
    en("b");
    expect(leerVentaEnCurso("central")).toBeNull();
    guardarVentaEnCurso("central", { cliente: "Pérez", clave: "k2" });
    // Cada una recarga y encuentra la suya.
    en("a");
    expect(leerVentaEnCurso("central")).toEqual({ cliente: "Gómez", clave: "k1" });
    en("b");
    expect(leerVentaEnCurso("central")).toEqual({ cliente: "Pérez", clave: "k2" });
  });

  it("la pestaña que se cerró deja su venta para la próxima", () => {
    pestanas.b = new Almacen();
    en("a");
    guardarVentaEnCurso("aserradero", { cliente: "Ruiz" });
    soltarVentaEnCurso("aserradero");
    en("b");
    expect(leerVentaEnCurso("aserradero")).toEqual({ cliente: "Ruiz" });
    // Ya es de b: a, si volviera, no la encuentra.
    en("a");
    expect(leerVentaEnCurso("aserradero")).toBeNull();
  });

  it("una pestaña en segundo plano que sigue latiendo no se la deja sacar", () => {
    pestanas.a = new Almacen();
    pestanas.b = new Almacen();
    en("a");
    guardarVentaEnCurso("moldava", { cliente: "Sosa" });
    vi.advanceTimersByTime(60_000);
    latirVentaEnCurso("moldava");
    vi.advanceTimersByTime(60_000);
    en("b");
    expect(leerVentaEnCurso("moldava")).toBeNull();
    // Sin latir tres minutos (se colgó el navegador), es huérfana.
    vi.advanceTimersByTime(3 * 60_000);
    expect(leerVentaEnCurso("moldava")).toEqual({ cliente: "Sosa" });
  });

  it("la guardada como antes (una por sucursal) se adopta", () => {
    pestanas.a = new Almacen();
    local.setItem("mjbj:mostrador:venta:vieja", JSON.stringify({ at: Date.now() - 10 * 60_000, venta: { cliente: "Díaz" } }));
    en("a");
    expect(leerVentaEnCurso("vieja")).toEqual({ cliente: "Díaz" });
    expect(local.getItem("mjbj:mostrador:venta:vieja")).toBeNull();
  });

  it("la pestaña duplicada no comparte la venta de la original", () => {
    // «Duplicar pestaña» copia el sessionStorage, con el número de pestaña.
    const original = new Almacen();
    pestanas.a = original;
    en("a");
    guardarVentaEnCurso("dup", { cliente: "Gómez", clave: "k1" });
    const copia = new Almacen();
    for (let i = 0; i < original.length; i++) {
      const k = original.key(i)!;
      copia.setItem(k, original.getItem(k)!);
    }
    pestanas.b = copia;
    en("b");
    vi.stubGlobal("performance", { getEntriesByType: () => [{ type: "back_forward" }] });
    expect(leerVentaEnCurso("dup")).toBeNull();
    guardarVentaEnCurso("dup", { cliente: "Pérez", clave: "k2" });
    vi.stubGlobal("performance", { getEntriesByType: () => [{ type: "reload" }] });
    en("a");
    expect(leerVentaEnCurso("dup")).toEqual({ cliente: "Gómez", clave: "k1" });
    en("b");
    expect(leerVentaEnCurso("dup")).toEqual({ cliente: "Pérez", clave: "k2" });
  });

  it("la misma pestaña que vuelve con «Atrás» recupera su venta", () => {
    pestanas.a = new Almacen();
    en("a");
    guardarVentaEnCurso("atras", { cliente: "Ruiz" });
    soltarVentaEnCurso("atras");
    // Mismo sessionStorage, documento nuevo que llega por el historial.
    const misma = new Almacen();
    misma.setItem("mjbj:mostrador:pestana", pestanas.a.getItem("mjbj:mostrador:pestana")!);
    pestanas.a = misma;
    en("a");
    vi.stubGlobal("performance", { getEntriesByType: () => [{ type: "back_forward" }] });
    expect(leerVentaEnCurso("atras")).toEqual({ cliente: "Ruiz" });
  });

  it("la de ayer no vuelve", () => {
    pestanas.a = new Almacen();
    en("a");
    guardarVentaEnCurso("ayer", { cliente: "Luna" });
    vi.advanceTimersByTime(13 * 60 * 60_000);
    expect(leerVentaEnCurso("ayer")).toBeNull();
  });
});
