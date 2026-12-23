import { describe, expect, it } from "vitest";
import { TARJETAS_DE_CERRADOS, terminadosQueSeVen } from "@/app/admin/cortes/vista";
import type { CorteListado } from "@/lib/dal/admin/cortes";

/**
 * Con un año de datos quedaban 149 cortes terminados sin retirar: el tablero
 * armaba las 149 tarjetas (y sus 149 avisos de WhatsApp) para mostrar tres.
 * Viajan los 30 más recientes; la página pide el aviso solo de esos.
 */
const corte = (i: number, estado = "terminado"): CorteListado =>
  ({ id: `c${i}`, estado, createdAt: new Date(2026, 0, 1), salioAt: new Date(2026, 0, 1, 0, i) }) as unknown as CorteListado;

describe("los terminados del tablero de cortes", () => {
  it("van los más recientes, hasta el tope", () => {
    const cortes = [...Array.from({ length: 149 }, (_, i) => corte(i)), corte(500, "en-cola")];
    const vistos = terminadosQueSeVen(cortes);
    expect(vistos).toHaveLength(TARJETAS_DE_CERRADOS);
    expect(vistos[0].id).toBe("c148");
    expect(vistos.every((c) => c.estado === "terminado")).toBe(true);
  });

  it("con pocos, van todos", () => {
    expect(terminadosQueSeVen([corte(1), corte(2)]).map((c) => c.id)).toEqual(["c2", "c1"]);
  });
});
