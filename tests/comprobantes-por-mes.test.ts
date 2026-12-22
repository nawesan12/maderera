import { describe, expect, it } from "vitest";
import { comprobantesPorMes } from "@/lib/cuenta/portal";

describe("comprobantes por mes (casos del portal y el reparto, 11)", () => {
  const c = (
    fecha: string,
    total: number,
    extra: Partial<{ tipo: string; estado: string; cae: string | null; ventaAnulada: boolean }> = {},
  ) => ({
    tipo: "factura_a",
    estado: "emitida",
    cae: "123",
    ventaAnulada: false,
    total,
    fechaEmision: new Date(fecha),
    ...extra,
  });

  it("agrupa por el mes argentino, con lo facturado neto", () => {
    const meses = comprobantesPorMes([
      c("2026-12-02T15:00:00Z", 1000),
      // 30/11 a las 23 en Buenos Aires es 1/12 en UTC: va a noviembre.
      c("2026-12-01T02:00:00Z", 500),
      c("2026-11-20T15:00:00Z", 200, { tipo: "nota_credito_a" }),
      c("2026-11-10T15:00:00Z", 999, { estado: "anulada" }),
    ]);
    expect(meses.map((m) => [m.titulo, m.comprobantes.length, m.total])).toEqual([
      ["Diciembre 2026", 1, 1000],
      ["Noviembre 2026", 3, 300],
    ]);
  });
});
