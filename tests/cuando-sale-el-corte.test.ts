import { describe, expect, it } from "vitest";
import { cuandoSale, diaCorto } from "@/lib/cortes/cola";

// El día lo calcula Go (cortes/estimacion.go); acá solo se dice. Lunes
// 4/1/2027 a las 10, hora argentina.
const AHORA = new Date("2027-01-04T13:00:00Z");
const PALABRAS = { hoy: "hoy", manana: "mañana" };

describe("cuándo sale el corte", () => {
  it("dice hoy, mañana o el día", () => {
    expect(cuandoSale({ antes: 0, saleAprox: "2027-01-04" }, AHORA)).toBe("Sale hoy, más o menos");
    expect(cuandoSale({ antes: 2, saleAprox: "2027-01-05" }, AHORA)).toBe("Sale mañana, más o menos");
    expect(cuandoSale({ antes: 9, saleAprox: "2027-01-07" }, AHORA)).toBe("Sale el jueves 07/01, más o menos");
    expect(cuandoSale({ antes: 0, saleAprox: null }, AHORA)).toBeNull();
  });

  it("en corto, para la cifra de /corte", () => {
    expect(diaCorto({ antes: 0, saleAprox: "2027-01-04" }, PALABRAS, AHORA)).toBe("hoy");
    expect(diaCorto({ antes: 0, saleAprox: "2027-01-05" }, PALABRAS, AHORA)).toBe("mañana");
    expect(diaCorto({ antes: 0, saleAprox: "2027-01-09" }, PALABRAS, AHORA)).toBe("sáb 09/01");
    expect(diaCorto(null, PALABRAS, AHORA)).toBeNull();
  });
});
