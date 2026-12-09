import { describe, expect, it } from "vitest";
import {
  diapositivaDe,
  estadoDe,
  finDeMes,
  mover,
  nombreDe,
  problemasDe,
  sumarDias,
  vigencia,
  type Diapositiva,
} from "@/app/admin/contenido/carrusel/diapositiva";

/*
 * El editor del carrusel decide solo qué guardar (lo que no tiene problemas)
 * y cómo nombrar el estado de cada diapositiva. Si eso se corre de lo que
 * hace Go, el editor manda algo que Go rechaza —«No se guardó»— o dice «Al
 * aire» de una que no sale.
 */

const base: Diapositiva = {
  id: "a",
  modo: "texto",
  etiqueta: "",
  titulo: "Fenólicos",
  bajada: "",
  enlace: "",
  textoEnlace: "",
  imagenUrl: null,
  imagenMovilUrl: null,
  posicionTexto: "izquierda-medio",
  desde: "",
  hasta: "",
  orden: 0,
  activo: true,
};

describe("estado de una diapositiva", () => {
  const hoy = "2026-12-09";

  it("apagada manda sobre las fechas", () => {
    expect(estadoDe({ ...base, activo: false, desde: "2026-12-01" }, hoy)).toBe("apagada");
  });

  it("el día de inicio y el de fin ya están al aire", () => {
    expect(estadoDe({ ...base, desde: hoy }, hoy)).toBe("al_aire");
    expect(estadoDe({ ...base, hasta: hoy }, hoy)).toBe("al_aire");
  });

  it("programada antes de empezar, vencida después de terminar", () => {
    expect(estadoDe({ ...base, desde: "2026-12-10" }, hoy)).toBe("programada");
    expect(estadoDe({ ...base, hasta: "2026-12-08" }, hoy)).toBe("vencida");
  });
});

describe("qué impide guardar", () => {
  it("con texto pide el título; solo imagen, la imagen", () => {
    expect(problemasDe({ ...base, titulo: " a " }, false).titulo).toBeTruthy();
    expect(problemasDe({ ...base, modo: "imagen", titulo: "" }, false).imagen).toBeTruthy();
    expect(problemasDe({ ...base, modo: "imagen", titulo: "" }, true)).toEqual({});
  });

  it("un enlace que Go rechaza, y fechas al revés", () => {
    expect(problemasDe({ ...base, enlace: "javascript:alert(1)" }, false).enlace).toBeTruthy();
    expect(problemasDe({ ...base, enlace: "/catalogo" }, false)).toEqual({});
    expect(problemasDe({ ...base, desde: "2026-12-10", hasta: "2026-12-09" }, false).hasta).toBeTruthy();
    expect(problemasDe({ ...base, desde: "2026-12-10", hasta: "2026-12-10" }, false)).toEqual({});
  });
});

describe("lo que llega de Go", () => {
  it("sin título y con imagen es la imagen sola", () => {
    const d = diapositivaDe({
      ...base,
      titulo: "",
      enlace: null,
      imagenUrl: "/subidas/banner-1.webp",
      posicionTexto: "cualquier-cosa",
    });
    expect(d.modo).toBe("imagen");
    expect(d.enlace).toBe("");
    expect(d.posicionTexto).toBe("izquierda-medio");
  });
});

describe("textos de la tira", () => {
  it("las fechas, cortas", () => {
    expect(vigencia({ desde: "2026-12-12", hasta: "2026-12-31" })).toBe("12/12 al 31/12");
    expect(vigencia({ desde: "", hasta: "2026-12-31" })).toBe("hasta el 31/12");
    expect(vigencia({ desde: "", hasta: "" })).toBe("Sin fechas");
  });

  it("una imagen sola se nombra por lo que dice, o por su lugar", () => {
    expect(nombreDe({ modo: "imagen", titulo: "", bajada: "15% en placas" }, 0)).toBe("15% en placas");
    expect(nombreDe({ modo: "imagen", titulo: "", bajada: "" }, 2)).toBe("Imagen 3");
  });
});

describe("fechas y orden", () => {
  it("los atajos cruzan meses y años", () => {
    expect(sumarDias("2026-12-28", 6)).toBe("2027-01-03");
    expect(finDeMes("2026-02-10")).toBe("2026-02-28");
    expect(finDeMes("2028-02-10")).toBe("2028-02-29");
  });

  it("mover corre a los del medio", () => {
    expect(mover(["a", "b", "c", "d"], 3, 0)).toEqual(["d", "a", "b", "c"]);
    expect(mover(["a", "b", "c", "d"], 0, 2)).toEqual(["b", "c", "a", "d"]);
  });
});
