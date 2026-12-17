import { describe, expect, it } from "vitest";
import { sinMarcasDeWhatsapp, tramosDeWhatsapp } from "@/app/admin/whatsapp/formato-wa";

// El bot escribe los productos en negrita, como WhatsApp (*así*), y la
// bandeja mostraba los asteriscos (banco de conversaciones, 17/12/2026).
describe("la negrita de WhatsApp en la bandeja", () => {
  it("parte el mensaje en tramos", () => {
    expect(tramosDeWhatsapp("Listo: te armo el presupuesto de *1 × Fenólico 18 mm*. Una persona lo revisa.")).toEqual([
      { texto: "Listo: te armo el presupuesto de ", negrita: false },
      { texto: "1 × Fenólico 18 mm", negrita: true },
      { texto: ". Una persona lo revisa.", negrita: false },
    ]);
  });

  it("no toma un asterisco suelto ni uno con espacio", () => {
    expect(tramosDeWhatsapp("2 * 3 = 6")).toEqual([{ texto: "2 * 3 = 6", negrita: false }]);
    expect(tramosDeWhatsapp("* hola *")).toEqual([{ texto: "* hola *", negrita: false }]);
    expect(tramosDeWhatsapp("")).toEqual([]);
  });

  it("la vista previa va sin marcas", () => {
    expect(sinMarcasDeWhatsapp("¿En qué medida querés el *MDF Crudo*?")).toBe("¿En qué medida querés el MDF Crudo?");
  });
});
