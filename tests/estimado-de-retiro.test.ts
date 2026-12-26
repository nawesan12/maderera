import { describe, expect, it } from "vitest";
import { listoParaRetirar, nombreDelDia } from "@/lib/checkout/estimado";

// 2026-12-28 es lunes.
const el = (dia: number, hora: number, min = 0) => new Date(2026, 11, dia, hora, min);

describe("cuándo se puede retirar lo comprado", () => {
  it("a la mañana, el mismo día dos horas después", () => {
    const e = listoParaRetirar(el(28, 9, 30));
    expect(e).toMatchObject({ dias: 0, hora: 12 });
    expect(nombreDelDia(e)).toBe("hoy");
  });
  it("antes de abrir, a las 10", () => {
    expect(listoParaRetirar(el(28, 6))).toMatchObject({ dias: 0, hora: 10 });
  });
  it("sobre el cierre, al otro día", () => {
    const e = listoParaRetirar(el(28, 14, 30));
    expect(e).toMatchObject({ dias: 1, hora: 10 });
    expect(nombreDelDia(e)).toBe("mañana");
  });
  it("el sábado se cierra a las 12, y el domingo no se abre", () => {
    expect(listoParaRetirar(el(26, 9))).toMatchObject({ dias: 0, hora: 11 });
    const e = listoParaRetirar(el(26, 11));
    expect(e).toMatchObject({ dias: 2, hora: 10 });
    expect(nombreDelDia(e)).toBe("el lunes");
  });
});
