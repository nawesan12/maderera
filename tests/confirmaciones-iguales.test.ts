import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { conPasoASeguir } from "@/lib/api/mensajes";
import { NO_SE_PUEDE_DESHACER, VOLVER, comoPregunta, conIrreversible, hecho, pregunta } from "@/lib/confirmacion";
import { ATAJOS, accionDeLaTecla, type Tecla } from "@/lib/mostrador/atajos";
import { enviaConCtrlEnter } from "@/lib/teclado/avance";

/**
 * Las mismas acciones se comportan igual en todas las pantallas
 * (docs/glosario.md, «Cómo se pregunta y cómo se avisa»).
 *
 * Antes cada diálogo tenía su redacción y su botón de no hacer nada («Mejor
 * no», «Cancelar», «No anular», «Todavía no»), dos pantallas usaban el
 * `confirm` del navegador y los errores de respaldo decían «No se pudo
 * guardar.» sin decir qué hacer.
 */

function archivos(dir: string, out: string[] = []): string[] {
  for (const n of readdirSync(dir)) {
    const p = join(dir, n);
    if (statSync(p).isDirectory()) archivos(p, out);
    else if (/\.tsx?$/.test(n) && !/\.test\./.test(n)) out.push(p);
  }
  return out;
}

const fuentes = ["app", "components", "lib"].flatMap((d) => archivos(d)).map((f) => ({ f, src: readFileSync(f, "utf8") }));

/** Los bloques `<Confirmar … />`, con su archivo. */
const bloques = fuentes.flatMap(({ f, src }) =>
  [...src.matchAll(/<Confirmar\b[\s\S]*?(?:\/>|\n\s*>\n)/g)].map((m) => ({ f, b: m[0] })),
);

describe("cómo se pregunta", () => {
  it("las reglas, en una función", () => {
    expect(pregunta("anular", "PED-1234")).toBe("¿Anular PED-1234?");
    expect(comoPregunta("Anular el pago de $ 120.000")).toBe("¿Anular el pago de $ 120.000?");
    expect(comoPregunta("¿Anular REC-0012?")).toBe("¿Anular REC-0012?");
    expect(conIrreversible("Sale del sitio.")).toBe("Sale del sitio. No se puede deshacer.");
    expect(conIrreversible("Sale del sitio")).toBe("Sale del sitio. No se puede deshacer.");
    expect(conIrreversible("")).toBe(NO_SE_PUEDE_DESHACER);
    expect(conIrreversible("No se puede deshacer.")).toBe(NO_SE_PUEDE_DESHACER);
    expect(VOLVER).toBe("Volver");
  });

  it("encuentra los diálogos", () => {
    expect(bloques.length).toBeGreaterThan(40);
  });

  it("el título pregunta: «¿Anular PED-1234?»", () => {
    const mal = bloques.flatMap(({ f, b }) => {
      // Solo los títulos escritos ahí: uno que llega en una variable se
      // revisa donde se arma.
      // Uno armado con `pregunta()` o `comoPregunta()` ya sale bien.
      const prop = b.match(/titulo=(?:"[^"]*"|\{[^\n]*\})/)?.[0] ?? "";
      if (/\b(comoPregunta|pregunta)\(/.test(prop)) return [];
      const literales = [...prop.matchAll(/"([^"]+)"|`([^`]+)`/g)];
      return literales
        .map((m) => m[1] ?? m[2])
        .filter((t) => t && !/^\$\{[^}]*\}$/.test(t) && !(t.startsWith("¿") && t.endsWith("?")))
        .map((t) => `${f}: ${t}`);
    });
    expect(mal).toEqual([]);
  });

  it("el botón de no hacer nada dice «Volver» (salvo «Corregir», que vuelve a escribir)", () => {
    const mal = bloques
      .map(({ f, b }) => ({ f, c: b.match(/cancelar="([^"]*)"/)?.[1] }))
      .filter(({ c }) => c !== undefined && c !== "Corregir");
    expect(mal).toEqual([]);
  });

  it("el botón que hace dice el verbo, sin «Sí,» ni «Aceptar»", () => {
    const mal = bloques.filter(({ b }) => /confirmar=(?:"|\{[^\n]*")(Sí,|Aceptar")/.test(b)).map(({ f }) => f);
    expect(mal).toEqual([]);
  });

  it("nadie usa el confirm del navegador", () => {
    // El de «Hay cambios sin guardar. ¿Salir igual?» del carrusel corre al
    // irse de la pantalla, donde no hay diálogo propio que mostrar.
    const mal = fuentes
      .filter(({ f, src }) => /window\.confirm\(/.test(src) && !f.endsWith("contenido/carrusel/editor.tsx") && !f.endsWith("whatsapp/hilo.tsx"))
      .map(({ f }) => f);
    expect(mal).toEqual([]);
  });

  it("los diálogos propios también preguntan al anular, borrar o dar de baja", () => {
    const mal = fuentes.flatMap(({ f, src }) =>
      [...src.matchAll(/<DialogTitle[^>]*>\s*([^<{]*)/g)]
        .map((m) => m[1].trim())
        .filter((t) => /^(Anular|Borrar|Eliminar|Dar de baja|Cancelar el|Quitar)\b/.test(t))
        .map((t) => `${f}: ${t}`),
    );
    expect(mal).toEqual([]);
  });
});

describe("cómo se avisa", () => {
  it("el éxito dice qué pasó y con qué número", () => {
    expect(hecho("PED-1234", "cancelado")).toBe("PED-1234 cancelado.");
    expect(hecho("REM-0045", "anulado", "La mercadería vuelve al stock.")).toBe("REM-0045 anulado. La mercadería vuelve al stock.");
  });

  it("los errores escritos en la pantalla dicen qué hacer", () => {
    // Las claves que leen otros programas, no personas.
    const CLAVES = new Set(["sesion", "cuerpo", "servidor", "Invalid UUID", "No autorizado.", "Calculando qué pasa si se anula…"]);
    // lib/clientes/documento.ts y lib/almacenamiento.ts tienen su espejo en
    // Go y su golden: se cambian juntos.
    const ESPEJO = /lib\/(clientes\/documento|almacenamiento)\.ts$/;
    const mal = fuentes
      .filter(({ f }) => !ESPEJO.test(f))
      .flatMap(({ f, src }) =>
        [...src.matchAll(/(?:error: |toast\.error\(|error \?\? |error \|\| )"([^"\n]{4,})"/g)]
          .map((m) => m[1])
          .filter((t) => !CLAVES.has(t) && conPasoASeguir(t) !== t)
          .map((t) => `${f}: ${t}`),
      );
    expect(mal).toEqual([]);
  });
});

describe("las teclas, iguales en el mostrador y el panel", () => {
  const tecla = (t: Partial<Tecla>): Tecla => ({
    code: "",
    altKey: false,
    ctrlKey: false,
    metaKey: false,
    shiftKey: false,
    defaultPrevented: false,
    ...t,
  });

  it("Ctrl + Enter hace lo principal en los dos", () => {
    expect(accionDeLaTecla(tecla({ code: "Enter", ctrlKey: true }), ATAJOS, () => false)).toBe("cobrar");
    const panel = { key: "Enter", ctrlKey: true, metaKey: false, altKey: false, shiftKey: false, defaultPrevented: false };
    expect(enviaConCtrlEnter(panel)).toBe(true);
    expect(enviaConCtrlEnter({ ...panel, ctrlKey: false, metaKey: true })).toBe(true);
  });

  it("con Mayús o Alt no, como en el mostrador; y lo que un campo ya usó, es del campo", () => {
    const panel = { key: "Enter", ctrlKey: true, metaKey: false, altKey: false, shiftKey: false, defaultPrevented: false };
    expect(enviaConCtrlEnter({ ...panel, shiftKey: true })).toBe(false);
    expect(enviaConCtrlEnter({ ...panel, altKey: true })).toBe(false);
    expect(enviaConCtrlEnter({ ...panel, defaultPrevented: true })).toBe(false);
    expect(enviaConCtrlEnter({ ...panel, ctrlKey: false })).toBe(false);
  });

  it("ninguna tecla del mostrador hace dos cosas, y Alt + T queda para los avisos", () => {
    const codigos = ["KeyA", "KeyB", "KeyC", "KeyD", "KeyE", "KeyF", "KeyI", "KeyK", "KeyO", "KeyP", "KeyR", "KeyT", "KeyU", "KeyW", "Digit1", "Digit5"];
    for (const code of codigos) {
      const quienes = ATAJOS.filter((a) => a.coincide(tecla({ code, altKey: true })));
      expect(quienes.length, code).toBeLessThanOrEqual(1);
    }
    expect(accionDeLaTecla(tecla({ code: "KeyT", altKey: true }), ATAJOS, () => false)).toBeNull();
  });

  it("las del panel (Ctrl + K busca, Alt + W manda por WhatsApp) no pisan las del mostrador", () => {
    expect(accionDeLaTecla(tecla({ code: "KeyK", ctrlKey: true }), ATAJOS, () => false)).toBeNull();
    expect(accionDeLaTecla(tecla({ code: "KeyW", altKey: true }), ATAJOS, () => false)).toBeNull();
  });
});
