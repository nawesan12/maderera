import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { tonoDelPaquete } from "@/app/admin/cierre/principal";

/**
 * Al reabrir un mes cerrado se veían dos naranjas a la vez, «Todo el mes para
 * el contador» y «Reabrir …», mientras se escribía el motivo (recorrido del
 * 29/12/2026). El principal es uno por lugar (docs/consistencia-visual.md): el
 * de la acción en curso.
 */
describe("un solo naranja en la cabecera del cierre", () => {
  it("mes cerrado, sin nada en curso: el paquete es el principal", () => {
    expect(tonoDelPaquete({ otraAccionPrincipal: false, confirmando: false })).toBe("principal");
  });

  it("mientras se reabre (o se confirma el cierre), el paquete pasa a secundario", () => {
    expect(tonoDelPaquete({ otraAccionPrincipal: false, confirmando: true })).toBe("secundario");
  });

  it("con otro mes por cerrar o este cerrable, secundario como antes", () => {
    expect(tonoDelPaquete({ otraAccionPrincipal: true, confirmando: false })).toBe("secundario");
  });

  it("CerrarMes avisa el segundo paso, y su botón de confirmar es el principal", () => {
    const cerrar = readFileSync("app/admin/cierre/cerrar-mes.tsx", "utf8");
    expect(cerrar).toContain("alCambiarPaso?.(confirmando)");
    // El «Reabrir» del primer paso, con el mes cerrado, es secundario.
    expect(cerrar).toContain('boton({ tono: cerrado ? "secundario" : "principal", tamano: "grande" })');
    const acciones = readFileSync("app/admin/cierre/acciones-del-mes.tsx", "utf8");
    expect(acciones).toContain("alCambiarPaso={setConfirmando}");
    expect(acciones).toContain("tonoDelPaquete({ otraAccionPrincipal, confirmando })");
    expect(readFileSync("app/admin/cierre/page.tsx", "utf8")).not.toContain("<CerrarMes");
  });
});
