import { describe, expect, it } from "vitest";
import { otraPersonaAtendiendo, primerNombre } from "@/app/admin/whatsapp/formato-wa";

// Casos de la bandeja, 7: dos vendedores con la misma conversación. Arriba
// del campo se dice si otra persona le contestó hace un rato o la tiene.
describe("otra persona atendiendo", () => {
  const personal = [
    { id: "yo", nombre: "Rubén Díaz" },
    { id: "m", nombre: "Marina López" },
  ];
  const ahora = new Date("2026-12-22T13:00:00Z").getTime();
  const hace = (min: number) => new Date(ahora - min * 60_000).toISOString();
  const saliente = (enviadoPor: string | null, min: number, origen: string | null = "panel") => ({
    direccion: "saliente",
    origen,
    enviadoPor,
    ocurridoAt: hace(min),
  });
  const entrante = (min: number) => ({ direccion: "entrante", origen: "cliente", enviadoPor: null, ocurridoAt: hace(min) });

  it("Marina contestó hace 5 minutos", () => {
    const d = { asignadoAUserId: null, mensajes: [entrante(10), saliente("Marina López", 5), entrante(2)] };
    expect(otraPersonaAtendiendo(d, personal, "yo", ahora)).toBe("Marina le contestó hace 5 min");
  });

  it("recién", () => {
    const d = { asignadoAUserId: null, mensajes: [saliente("Marina López", 0)] };
    expect(otraPersonaAtendiendo(d, personal, "yo", ahora)).toBe("Marina le contestó recién");
  });

  it("si lo último lo mandé yo, o pasó más de media hora, nada", () => {
    expect(otraPersonaAtendiendo({ asignadoAUserId: null, mensajes: [saliente("Marina López", 10), saliente("Rubén Díaz", 3)] }, personal, "yo", ahora)).toBeNull();
    expect(otraPersonaAtendiendo({ asignadoAUserId: null, mensajes: [saliente("Marina López", 45)] }, personal, "yo", ahora)).toBeNull();
  });

  it("el bot y los avisos no cuentan como persona", () => {
    const d = { asignadoAUserId: null, mensajes: [saliente(null, 1, "bot"), saliente(null, 1, "aviso")] };
    expect(otraPersonaAtendiendo(d, personal, "yo", ahora)).toBeNull();
  });

  it("asignada a otra persona", () => {
    expect(otraPersonaAtendiendo({ asignadoAUserId: "m", mensajes: [] }, personal, "yo", ahora)).toBe("La atiende Marina");
    expect(otraPersonaAtendiendo({ asignadoAUserId: "yo", mensajes: [] }, personal, "yo", ahora)).toBeNull();
  });

  it("el nombre de pila", () => {
    expect(primerNombre("  Marina   López ")).toBe("Marina");
    expect(primerNombre("Lole")).toBe("Lole");
  });
});
