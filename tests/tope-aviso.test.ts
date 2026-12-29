import { describe, expect, it } from "vitest";
import { fueraDelTope } from "@/lib/pagos/tope-aviso";

const textos = {
  tope: "Si transferiste más de {monto}, avisanos por WhatsApp y lo cargamos nosotros.",
  topeMensaje: "Hola! Transferí {monto} por el pedido {numero}. Les mando el comprobante.",
};

describe("lo que pasa el tope de lo informado", () => {
  it("hasta el tope no avisa nada", () => {
    expect(fueraDelTope("200000", 100_000, { numero: "PED-1", whatsapp: "549", textos })).toBeNull();
    expect(fueraDelTope("", 100_000, { numero: "PED-1", whatsapp: "549", textos })).toBeNull();
  });

  it("más que el tope: el aviso y el WhatsApp con lo que escribió y el pedido", () => {
    const r = fueraDelTope("300.000", 100_000, { numero: "PED-1137", whatsapp: "5492235903118", textos });
    expect(r?.aviso).toContain("200.000");
    const texto = decodeURIComponent(r!.enlace!.split("?text=")[1]);
    expect(texto).toBe("Hola! Transferí $ 300.000 por el pedido PED-1137. Les mando el comprobante.");
    expect(r!.enlace).toMatch(/^https:\/\/wa\.me\/5492235903118\?text=/);
  });

  it("sin número de WhatsApp, el aviso igual", () => {
    expect(fueraDelTope("999999", 1000, { numero: "PED-1", whatsapp: null, textos })?.enlace).toBeNull();
  });
});
