import { describe, expect, it } from "vitest";
import { conPasoASeguir, tituloDelProblema } from "@/lib/api/mensajes";

/*
 * Un error en pantalla dice qué pasó y qué hacer. «Conflict» (el estado HTTP
 * que manda Go cuando no hay detalle) o «No se pudo guardar.» a secas no le
 * sirven a la dueña ni al mostrador.
 */
describe("mensajes de error con un paso a seguir", () => {
  it("nunca muestra el estado HTTP en inglés", () => {
    expect(tituloDelProblema("Conflict", 409, "No se pudo guardar.")).toBe(
      "Alguien lo cambió recién. Recargá la pantalla y probá de nuevo.",
    );
    expect(tituloDelProblema("Internal Server Error", 500, "No se pudo guardar.")).toBe(
      "No se pudo guardar. Probá de nuevo en un momento; si sigue igual, avisale a quien administra el panel.",
    );
    expect(tituloDelProblema("Forbidden", 403, "x")).toMatch(/permiso/);
  });

  it("respeta el título que ya está en castellano", () => {
    expect(tituloDelProblema("Revisá los datos", 400, "x")).toBe("Revisá los datos");
  });

  it("no le agrega nada a lo que ya dice qué hacer", () => {
    expect(conPasoASeguir("Algo falló. Probá de nuevo en un momento.")).toBe("Algo falló. Probá de nuevo en un momento.");
    expect(conPasoASeguir("Elegí un cliente.")).toBe("Elegí un cliente.");
  });
});
