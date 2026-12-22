import { describe, expect, it } from "vitest";
import { ATAJOS, accionDeLaTecla, type Tecla } from "@/lib/mostrador/atajos";
import { MAXIMO, VIDA_MS, sacar, sumar, vigentes, type VentaEnEspera } from "@/lib/mostrador/ventas-en-espera";

// docs/casos-del-mostrador-y-la-caja.md

const tecla = (code: string, mods: Partial<Tecla> = {}): Tecla => ({
  code,
  altKey: false,
  ctrlKey: false,
  metaKey: false,
  shiftKey: false,
  defaultPrevented: false,
  ...mods,
});

describe("caso 1: la venta en espera", () => {
  it("Alt + E pone en espera (o retoma), y solo con Alt", () => {
    expect(accionDeLaTecla(tecla("KeyE", { altKey: true }), ATAJOS, () => false)).toBe("espera");
    expect(accionDeLaTecla(tecla("KeyE", { altKey: true, ctrlKey: true }), ATAJOS, () => false)).toBeNull();
    expect(accionDeLaTecla(tecla("KeyE"), ATAJOS, () => false)).toBeNull();
    // Con un diálogo encima, la tecla es del diálogo.
    expect(accionDeLaTecla(tecla("KeyE", { altKey: true }), ATAJOS, () => true)).toBeNull();
  });

  it("ninguna tecla de la tabla está repetida", () => {
    const codigos = ATAJOS.map((a) => a.teclas);
    expect(new Set(codigos).size).toBe(codigos.length);
  });

  const venta = (nombre: string) => ({ nombre, total: 1000, renglones: 2, venta: { lineas: [nombre] } });

  it("se apartan en orden y se retoma la que se elige", () => {
    let lista: VentaEnEspera<{ lineas: string[] }>[] = [];
    lista = sumar(lista, venta("Pérez"), 1_000, "a").lista;
    lista = sumar(lista, venta("Consumidor final"), 2_000, "b").lista;
    expect(lista.map((v) => v.nombre)).toEqual(["Pérez", "Consumidor final"]);
    const r = sacar(lista, "a");
    expect(r.venta?.venta.lineas).toEqual(["Pérez"]);
    expect(r.lista.map((v) => v.id)).toEqual(["b"]);
    expect(sacar(r.lista, "a").venta).toBeNull();
  });

  it("no se aparta más del máximo, y lo dice", () => {
    let lista: VentaEnEspera<{ lineas: string[] }>[] = [];
    for (let i = 0; i < MAXIMO; i++) lista = sumar(lista, venta(`V${i}`), 1_000 + i, `id${i}`).lista;
    const r = sumar(lista, venta("Una más"), 9_000, "x");
    expect(r.error).toMatch(/Ya hay 6 ventas en espera/);
    expect(r.lista).toHaveLength(MAXIMO);
  });

  it("la de ayer no vuelve", () => {
    const ahora = 10 * VIDA_MS;
    const lista = [
      { id: "vieja", at: ahora - VIDA_MS - 1, nombre: "Ayer", total: 1, renglones: 1, venta: {} },
      { id: "nueva", at: ahora - 60_000, nombre: "Hoy", total: 1, renglones: 1, venta: {} },
    ];
    expect(vigentes(lista, ahora).map((v) => v.id)).toEqual(["nueva"]);
  });
});
