import { readFileSync } from "node:fs";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { dejarBorrador, tomarBorrador } from "@/lib/whatsapp/borrador";
import { DE_MAS_QUE_SE_INFORMA, topeDeLoInformado } from "@/lib/pagos/tope";
import { loQueQueda } from "@/lib/pagos/conciliar";

const leer = (ruta: string) => readFileSync(new URL(`../${ruta}`, import.meta.url), "utf8");

// Revisión de seguridad del 29/12, punto 4: `?texto=` en la dirección de la
// bandeja dejaba escrito un mensaje en la charla. Cualquiera que mandara un
// enlace al personal le ponía palabras en la boca. El borrador de «Avisarle
// por WhatsApp» viaja por sessionStorage, con clave por charla y una lectura.
describe("el borrador de «Avisarle por WhatsApp»", () => {
  beforeEach(() => {
    const datos = new Map<string, string>();
    vi.stubGlobal("sessionStorage", {
      getItem: (k: string) => datos.get(k) ?? null,
      setItem: (k: string, v: string) => void datos.set(k, v),
      removeItem: (k: string) => void datos.delete(k),
    });
  });
  afterEach(() => vi.unstubAllGlobals());

  it("se lee una sola vez y solo en su charla", () => {
    dejarBorrador("charla-1", "Se acreditó tu transferencia.");
    expect(tomarBorrador("charla-2")).toBe("");
    expect(tomarBorrador("charla-1")).toBe("Se acreditó tu transferencia.");
    expect(tomarBorrador("charla-1")).toBe("");
  });

  it("sin sessionStorage no rompe", () => {
    vi.stubGlobal("sessionStorage", {
      getItem: () => {
        throw new Error("bloqueado");
      },
      setItem: () => {
        throw new Error("bloqueado");
      },
      removeItem: () => {},
    });
    expect(() => dejarBorrador("c", "hola")).not.toThrow();
    expect(tomarBorrador("c")).toBe("");
  });

  it("la bandeja no lee `texto` de la dirección y Cobranzas no lo pone", () => {
    expect(leer("app/admin/whatsapp/hilo.tsx")).not.toMatch(/parametros\.(get|has)\("texto"\)/);
    expect(leer("app/admin/pagos/acciones.tsx")).not.toMatch(/[?&]texto=/);
  });
});

// Punto 1: el tope de lo que informa el cliente, el mismo que en Go.
describe("el tope de lo informado", () => {
  it("el doble de lo que falta o lo que falta más $ 500.000, lo que sea menor", () => {
    expect(topeDeLoInformado(204732)).toBe(409464);
    expect(topeDeLoInformado(2_000_000)).toBe(2_500_000);
  });

  it("es el mismo número que Go", () => {
    const go = leer("backend/internal/pagos/acciones.go");
    expect(go).toMatch(new RegExp(`DeMasQueSeInforma = ${DE_MAS_QUE_SE_INFORMA.toLocaleString("en-US").replaceAll(",", "_")}\\.0`));
    expect(go).toContain("math.Min(falta*2, float64(falta+DeMasQueSeInforma))");
  });
});

describe("lo que queda al acreditar lo que entró al banco", () => {
  it("de más, de menos y justo", () => {
    expect(loQueQueda(214732, 204732, { pedido: "PED-1", conCliente: true })).toBe("Le quedan $\u00a010.000 a favor en la cuenta corriente.");
    expect(loQueQueda(214732, 204732, { pedido: "PED-1", conCliente: false })).toBe(
      "Son $\u00a010.000 de más y el pedido no tiene cliente: hay que devolvérselos.",
    );
    expect(loQueQueda(100000, 204732, { pedido: "PED-1", conCliente: true })).toBe("PED-1 queda debiendo $\u00a0104.732.");
    expect(loQueQueda(204732, 204732, { pedido: "PED-1", conCliente: true })).toBe("PED-1 queda pagado.");
    expect(loQueQueda(100000, 204732, { pedido: null, conCliente: true })).toBe("Sigue debiendo $\u00a0104.732 en la cuenta corriente.");
    expect(loQueQueda(204732, 204732, { pedido: null, conCliente: true })).toBe("La cuenta corriente queda en cero.");
    // Sin deuda (saldo a favor), todo lo que entró es de más.
    expect(loQueQueda(5000, -3000, { pedido: null, conCliente: true })).toBe("Le quedan $\u00a05.000 a favor en la cuenta corriente.");
  });
});
