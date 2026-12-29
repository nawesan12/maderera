import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { cabeceraDeLosAvisos } from "@/app/admin/cierre/avisos";

/**
 * El bloque de avisos del cierre, cuando todos son notas, decía «N notas del
 * cierre» con el color de advertencia (recorrido del 29/12/2026). Una nota no
 * pide nada: va con el estilo de nota, como las de arriba.
 */
describe("la cabecera de los avisos del cierre", () => {
  it("todas notas: «N notas del cierre», con estilo de nota", () => {
    expect(cabeceraDeLosAvisos({ total: 1, cuentan: 0, cerrado: true })).toEqual({ titulo: "1 nota del cierre", soloNotas: true });
    expect(cabeceraDeLosAvisos({ total: 3, cuentan: 0, cerrado: false })).toEqual({ titulo: "3 notas del cierre", soloNotas: true });
  });

  it("con algún aviso, la advertencia de siempre", () => {
    expect(cabeceraDeLosAvisos({ total: 3, cuentan: 1, cerrado: false })).toEqual({ titulo: "1 aviso antes de cerrar", soloNotas: false });
    expect(cabeceraDeLosAvisos({ total: 3, cuentan: 2, cerrado: false })).toEqual({ titulo: "2 avisos antes de cerrar", soloNotas: false });
    expect(cabeceraDeLosAvisos({ total: 3, cuentan: 1, cerrado: true })).toEqual({ titulo: "1 aviso quedó al cerrar", soloNotas: false });
    expect(cabeceraDeLosAvisos({ total: 3, cuentan: 2, cerrado: true })).toEqual({ titulo: "2 avisos quedaron al cerrar", soloNotas: false });
  });

  it("la pantalla saca el color de espera cuando son solo notas", () => {
    const pagina = readFileSync("app/admin/cierre/page.tsx", "utf8");
    expect(pagina).toContain('cabecera.soloNotas ? "" : "estado-espera bg-[var(--estado-fondo)]"');
    expect(pagina).toContain('cabecera.soloNotas ? "" : "border-[var(--estado-borde)]"');
    // Ya no queda la franja de espera fija en el resumen del bloque.
    expect(pagina).not.toContain('<summary className="estado-espera');
  });
});
