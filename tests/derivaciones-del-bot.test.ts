import { describe, expect, it } from "vitest";
import { cuandoFue, fraseDeLaDerivacion, type Derivacion } from "@/lib/whatsapp/derivaciones";
import { conMayuscula } from "@/lib/whatsapp/resumen-del-bot";

// El martes 23/12/2026 a las 17:00 de Buenos Aires (20:00 UTC).
const ahora = new Date("2026-12-23T20:00:00Z");

const base: Derivacion = {
  at: "2026-12-23T18:20:00Z",
  razon: "pidió un descuento",
  via: "panel",
  motivo: "Pregunta por un cupón de descuento.",
  enlaceAbiertoAt: null,
  tomadaAt: null,
  tomadaPor: null,
  tomadaComo: null,
  terminadaAt: null,
  terminadaComo: null,
};

// La línea de la ficha (la tarde de la dueña, tarea 10).
describe("las derivaciones del bot, en una línea", () => {
  it("dice cuándo y por qué, y que nadie la tomó", () => {
    expect(fraseDeLaDerivacion(base, ahora)).toBe(
      "El bot la pasó a una persona a las 15:20: pidió un descuento · nadie la tomó todavía",
    );
  });

  it("dice quién le contestó y cómo terminó", () => {
    const d = { ...base, tomadaAt: "2026-12-23T18:31:00Z", tomadaPor: "Vera Ruiz", tomadaComo: "panel" as const };
    expect(fraseDeLaDerivacion(d, ahora)).toBe("El bot la pasó a una persona a las 15:20: pidió un descuento · le contestó Vera a las 15:31");
    const resuelta = { ...d, terminadaAt: "2026-12-23T19:00:00Z", terminadaComo: "resuelta" as const };
    expect(fraseDeLaDerivacion(resuelta, ahora)).toMatch(/· resuelta a las 16:00$/);
    const alBot = { ...base, terminadaAt: "2026-12-23T19:00:00Z", terminadaComo: "bot" as const };
    expect(fraseDeLaDerivacion(alBot, ahora)).toBe("El bot la pasó a una persona a las 15:20: pidió un descuento · volvió al bot a las 16:00");
  });

  it("con el enlace al WhatsApp de la persona, si lo abrió y si le contestaron desde el teléfono", () => {
    const d: Derivacion = {
      ...base,
      via: "enlace",
      razon: "hizo un reclamo",
      enlaceAbiertoAt: "2026-12-23T18:21:00Z",
      tomadaAt: "2026-12-23T18:40:00Z",
      tomadaComo: "telefono",
    };
    expect(fraseDeLaDerivacion(d, ahora)).toBe(
      "El bot la pasó al WhatsApp de la persona a las 15:20: hizo un reclamo · abrió el enlace a las 15:21 · le contestaron desde el teléfono a las 15:40",
    );
    // Sin abrir y sin tomar: no se dice «nadie la tomó» (sigue en el otro teléfono).
    expect(fraseDeLaDerivacion({ ...base, via: "enlace" }, ahora)).toBe("El bot la pasó al WhatsApp de la persona a las 15:20: pidió un descuento");
  });

  it("«Atiendo yo» y asignada", () => {
    const atiendo = { ...base, tomadaAt: "2026-12-23T18:25:00Z", tomadaPor: "Marta Gómez", tomadaComo: "atiendo" as const };
    expect(fraseDeLaDerivacion(atiendo, ahora)).toMatch(/· la tomó Marta a las 15:25$/);
    const asignada = { ...atiendo, tomadaComo: "asignada" as const };
    expect(fraseDeLaDerivacion(asignada, ahora)).toMatch(/· se la asignaron a Marta a las 15:25$/);
  });

  it("el día en hora argentina", () => {
    // 02:59 UTC del 23 son las 23:59 del 22 en Buenos Aires: ayer.
    expect(cuandoFue("2026-12-23T02:59:00Z", ahora)).toBe("ayer a las 23:59");
    expect(cuandoFue("2026-12-23T03:01:00Z", ahora)).toBe("a las 00:01");
    expect(cuandoFue("2026-12-20T15:00:00Z", ahora)).toBe("el 20/12 a las 12:00");
  });

  it("las razones del resumen empiezan con mayúscula", () => {
    expect(conMayuscula("pidió un descuento")).toBe("Pidió un descuento");
    expect(conMayuscula("")).toBe("");
  });
});
