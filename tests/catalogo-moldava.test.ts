import { describe, expect, it } from "vitest";
import { atajosDelListado, esDia, leerDias, lunesDe, sumarDias } from "@/lib/catalogo-moldava";
import { etiquetaDeEntidad, rutaDeEntidad } from "@/lib/dal/admin/rutas-entidad";

/**
 * Las semanas del listado del catálogo de Moldava cortan igual que el
 * reporte de los lunes (de lunes a domingo), y la campana abre la semana
 * del reporte.
 */
describe("el listado del catálogo de Moldava", () => {
  it("encuentra el lunes de la semana, también desde el domingo", () => {
    expect(lunesDe("2026-12-07")).toBe("2026-12-07");
    expect(lunesDe("2026-12-08")).toBe("2026-12-07");
    expect(lunesDe("2026-12-06")).toBe("2026-11-30");
    expect(lunesDe("2027-01-03")).toBe("2026-12-28");
  });

  it("suma días cruzando meses y años", () => {
    expect(sumarDias("2026-11-30", 6)).toBe("2026-12-06");
    expect(sumarDias("2026-12-28", 6)).toBe("2027-01-03");
    expect(sumarDias("2026-03-01", -1)).toBe("2026-02-28");
  });

  it("la semana pasada es la del reporte del lunes", () => {
    const [estaSemana, pasada, treinta] = atajosDelListado("2026-12-08");
    expect(estaSemana).toMatchObject({ desde: "2026-12-07", hasta: "2026-12-08" });
    expect(pasada).toMatchObject({ desde: "2026-11-30", hasta: "2026-12-06" });
    expect(treinta).toMatchObject({ desde: "2026-11-09", hasta: "2026-12-08" });
  });

  it("lee las fechas de la URL: una sola es ese día, al revés se dan vuelta, lo raro no va", () => {
    expect(leerDias(undefined, undefined)).toEqual({});
    expect(leerDias("2026-12-01", undefined)).toEqual({ desde: "2026-12-01", hasta: "2026-12-01" });
    expect(leerDias("2026-12-07", "2026-12-01")).toEqual({ desde: "2026-12-01", hasta: "2026-12-07" });
    expect(leerDias("2026-02-30", "x")).toEqual({});
    expect(esDia("2026-02-28")).toBe(true);
    expect(esDia("2026-2-28")).toBe(false);
  });

  it("la campana lleva al listado de la semana del reporte", () => {
    expect(rutaDeEntidad("catalogo_moldava", "2026-11-30")).toBe(
      "/admin/catalogo-moldava?desde=2026-11-30&hasta=2026-12-06",
    );
    // La exportación no anota semana: va al listado.
    expect(rutaDeEntidad("catalogo_moldava", null)).toBe("/admin/catalogo-moldava");
    expect(etiquetaDeEntidad("catalogo_moldava")).toBe("Catálogo Moldava");
  });
});
