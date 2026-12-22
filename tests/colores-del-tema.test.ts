import { execSync } from "node:child_process";
import { describe, expect, it } from "vitest";

/*
 * Los rojos y verdes de Tailwind con número (text-green-900, bg-red-700…) no
 * tienen variante oscura: en oscuro, «Autorizada por ARCA · CAE» quedaba a
 * 1,69:1 y el error al anular un recibo a 3,1:1 (comité del 25/11). Van los
 * tokens del tema, que sí la tienen: text-saldo-debe y text-saldo-favor,
 * bg-destructive, o una familia .estado-* que pinta el texto por su cuenta.
 */
describe("los colores de estado salen del tema", () => {
  it("no quedan rojos ni verdes de Tailwind con número en app/ ni components/", () => {
    let salida = "";
    try {
      salida = execSync(
        `grep -rnE "\\b(text|bg|border|ring|fill|stroke)-(green|red)-[0-9]{2,3}\\b" app components`,
        { encoding: "utf8" },
      );
    } catch {
      salida = ""; // grep sin coincidencias sale con 1
    }
    expect(salida.trim()).toBe("");
  });

  /*
   * El naranja de marca como letra da 3,1:1 sobre blanco y 2,6:1 sobre el
   * fondo hundido: en «Lista $ 123.456» de Precios no se leía (22/12). Como
   * texto va `text-acento-texto`, el mismo naranja un escalón más hondo. Solo
   * el menú lateral, que es oscuro en los dos temas, lo usa tal cual.
   */
  it("el naranja de marca no se usa como letra en el panel", () => {
    let salida = "";
    try {
      salida = execSync(
        `grep -rnE "text-brand-orange([^-a-zA-Z0-9/]|$)" app/admin app/mostrador app/taller components/admin components/ui | grep -v "components/admin/sidebar.tsx"`,
        { encoding: "utf8" },
      );
    } catch {
      salida = "";
    }
    expect(salida.trim()).toBe("");
  });

  /*
   * Lo mismo con el verde de marca: como letra da 3,8:1 sobre su propio fondo
   * claro («Encendido», «Cliente» en WhatsApp) y 3,5:1 en oscuro. Como texto
   * va `text-verde-texto`. Un ícono suelto (un tilde) sí puede ir en
   * `text-brand-green`: le alcanza 3:1. Panel, mostrador, taller y el portal
   * del cliente (segunda pasada, 22/12).
   */
  it("el verde de marca no se usa como letra en el panel ni en el portal", () => {
    let salida = "";
    try {
      salida = execSync(
        `grep -rnE "text-brand-green([^-a-zA-Z0-9/]|$)" app/admin app/mostrador app/taller "app/(public)/mi-cuenta" components/admin components/ui components/whatsapp components/cuenta`,
        { encoding: "utf8" },
      );
    } catch {
      salida = "";
    }
    // Un componente de ícono de lucide (<Check className=… />) no es letra.
    const conLetra = salida
      .split("\n")
      .filter((l) => l.trim() && !/<[A-Z][A-Za-z0-9]* className="[^"]*text-brand-green/.test(l));
    expect(conLetra).toEqual([]);
  });
});
