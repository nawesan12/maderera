import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

/**
 * Los avisos del cierre los leen la dueña y el contador: «Clientes con
 * Deudores en negativo» se leía raro (jornada del contador, 2). Los títulos y
 * detalles de `pendiente(...)` en Go van en castellano llano; las claves no
 * cambian.
 */
describe("los avisos del cierre, sin jerga", () => {
  const go = readFileSync("backend/internal/reportes/cierre.go", "utf8");
  // La clave, el título y lo que sigue (el detalle suele ir en el renglón
  // de abajo).
  const llamadas = [...go.matchAll(/pendiente\("([^"]+)",\s*"([^"]*)",\s*([^\n]*\n?[^\n]*)/g)];

  it("encuentra los avisos", () => {
    expect(llamadas.length).toBeGreaterThan(20);
  });

  it.each([
    "Deudores en negativo",
    "no da el mayor",
    "no dan el mayor",
    "DDJJ",
    "IIBB",
    "factura viva",
    "Comprobantes sin CAE",
    "en negro",
    "a imputar a",
    "conciliar",
    "sin arquear",
  ])("ningún título ni detalle dice «%s»", (jerga) => {
    for (const [, , titulo, resto] of llamadas) {
      expect(titulo).not.toContain(jerga);
      expect(resto).not.toContain(jerga);
    }
  });

  it("las claves siguen siendo las de siempre", () => {
    const claves = llamadas.map((m) => m[1]);
    for (const clave of ["deudores", "deudores-mayor", "sin-cae", "iva-arranque", "cae-tarde", "anticipos-sin-aplicar", "recibos-partidos"]) {
      expect(claves).toContain(clave);
    }
  });
});
