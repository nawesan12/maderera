import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";

/**
 * En la gira, el aviso verde de «Despachar» salía abajo en el teléfono y
 * tapaba «Marcar entregado» mientras el dedo estaba encima (sonner no lo
 * cierra mientras se lo toca). Los avisos de avance van arriba.
 */
describe("el aviso de la gira no tapa el botón que sigue", () => {
  it.each([
    "app/admin/pedidos/acciones.tsx",
    "app/admin/reparto/viaje/[id]/no-se-entrego.tsx",
  ])("%s", (archivo) => {
    const fuente = readFileSync(archivo, "utf8");
    expect(fuente).toMatch(/toast\.success\(resultado\.ok \?\? "Listo\.", \{ position: "top-center" \}\)|toast\.success\(r\.ok \?\? "Listo\.", \{ position: "top-center" \}\)/);
  });
});
