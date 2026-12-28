import { describe, expect, it } from "vitest";
import {
  armadoDelDia,
  fraseDeLaSemana,
  partesDelDia,
  titularDelDia,
  ventasDelDia,
  type CifrasDelBot,
} from "@/lib/whatsapp/resumen-del-bot";
import { contestarHasta } from "@/lib/whatsapp/ventana";

const cero: CifrasDelBot = {
  personas: 0,
  solo: 0,
  conPersona: 0,
  esperan: 0,
  presupuestos: 0,
  carritosAbiertos: 0,
  links: 0,
  pagados: 0,
  cobrado: 0,
};

// «¿Qué hizo el bot hoy?» (la tarde de la dueña, tarea 10).
describe("el resumen del bot, en palabras", () => {
  it("dice cuántas personas atendió y cuántas esperan", () => {
    const hoy = { ...cero, personas: 34, solo: 28, conPersona: 6, esperan: 2 };
    expect(titularDelDia(hoy)).toBe("Hoy el bot atendió 34 personas");
    expect(partesDelDia(hoy).map((p) => `${p.cantidad} ${p.texto}`)).toEqual([
      "28 las resolvió solo",
      "6 pidieron una persona",
      "2 en Para contestar",
    ]);
  });

  it("las que esperan nombran la lista: pueden ser más que las que pidieron una persona hoy", () => {
    // Pidieron ayer y escribieron hoy, o las tiene alguien asignadas.
    const hoy = { ...cero, personas: 5, solo: 1, conPersona: 1, esperan: 3 };
    expect(partesDelDia(hoy).map((p) => `${p.cantidad} ${p.texto}`)).toEqual([
      "1 la resolvió solo",
      "1 pidió una persona",
      "3 en Para contestar",
    ]);
  });

  it("concuerda en singular", () => {
    const hoy = { ...cero, personas: 1, solo: 0, conPersona: 1, esperan: 1 };
    expect(titularDelDia(hoy)).toBe("Hoy el bot atendió 1 persona");
    expect(partesDelDia(hoy).map((p) => p.texto)).toEqual(["las resolvió solo", "pidió una persona", "en Para contestar"]);
  });

  it("sin nadie lo dice y no muestra cifras; sin pedidos de una persona, no dice «0 esperan»", () => {
    expect(titularDelDia(cero)).toBe("Hoy todavía no escribió nadie");
    expect(partesDelDia(cero)).toEqual([]);
    expect(partesDelDia({ ...cero, personas: 3, solo: 3 }).map((p) => p.clave)).toEqual(["solo", "persona"]);
  });

  it("dice lo que vendió", () => {
    expect(ventasDelDia(cero)).toBeNull();
    expect(ventasDelDia({ ...cero, links: 3, pagados: 2, cobrado: 150000 })).toMatch(/^Mandó 3 links de pago: 2 pagados por \$\s150\.000$/);
    expect(ventasDelDia({ ...cero, links: 1 })).toBe("Mandó 1 link de pago: todavía sin pagar");
    expect(ventasDelDia({ ...cero, links: 2, pagados: 2, cobrado: 1000.5 })).toMatch(/^Mandó 2 links de pago: todos pagados por \$\s1\.000,50$/);
    expect(armadoDelDia({ ...cero, presupuestos: 2, carritosAbiertos: 1 })).toBe("Armó 2 presupuestos para revisar y 1 carrito sin terminar");
    expect(armadoDelDia({ ...cero, carritosAbiertos: 2 })).toBe("2 carritos sin terminar");
    expect(armadoDelDia(cero)).toBeNull();
  });

  it("compara con la semana", () => {
    expect(fraseDeLaSemana({ ...cero, personas: 180, solo: 150 })).toBe("En los últimos 7 días: 180 personas, 150 resueltas por el bot");
    expect(fraseDeLaSemana(cero)).toBeNull();
  });
});

// El chip «Ventana abierta» era jerga: dice hasta cuándo se le puede escribir.
describe("hasta cuándo se le puede escribir", () => {
  const ahora = Date.parse("2026-12-23T18:00:00Z"); // 15:00 en Buenos Aires
  it("con la hora argentina, hoy o mañana", () => {
    // Escribió ayer a las 18:40 de Buenos Aires: se cierra hoy a las 18:40.
    expect(contestarHasta("2026-12-22T21:40:00Z", ahora)).toBe("Se le puede escribir hasta las 18:40");
    // Escribió hoy a las 9:15: se cierra mañana a las 9:15, sin el cero.
    expect(contestarHasta("2026-12-23T12:15:00Z", ahora)).toBe("Se le puede escribir hasta mañana a las 9:15");
    // A la 1:05, no «a las 1:05».
    expect(contestarHasta("2026-12-23T04:05:00Z", ahora)).toBe("Se le puede escribir hasta mañana a la 1:05");
  });
  it("cerrada o sin mensajes del cliente, nada", () => {
    expect(contestarHasta("2026-12-22T17:00:00Z", ahora)).toBeNull();
    expect(contestarHasta(null, ahora)).toBeNull();
  });
});
