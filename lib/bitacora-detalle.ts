import { formatearImporte } from "@/lib/formato";

/**
 * Los renglones de «antes → después» que guarda el detalle de una entrada de
 * la bitácora. La lista del proveedor anota cada SKU con su precio de antes
 * y el nuevo, y la pantalla no lo mostraba: el cambio quedaba invisible
 * (mes 23). Solo esas formas; el resto del detalle sigue sin mostrarse.
 */
export function renglonesDelDetalle(detalle: string | null, entidad?: string): string[] {
  if (!detalle) return [];
  // Una regla guarda sus claves («5» → «0») y el título ya lo dice con las
  // palabras de la pantalla: «Hasta 5 % → Ninguno». Abajo salía «$ 5 → 0»
  // (recorrido, M4-053).
  if (entidad === "regla") return [];
  let d: unknown;
  try {
    d = JSON.parse(detalle);
  } catch {
    return [];
  }
  if (!d || typeof d !== "object") return [];
  const o = d as Record<string, unknown>;
  const valor = (v: unknown) => {
    if (v === null || v === undefined || v === "") return "—";
    const n = typeof v === "number" ? v : typeof v === "string" && /^-?\d+(\.\d+)?$/.test(v) ? Number(v) : NaN;
    return Number.isFinite(n) && n > 0 ? formatearImporte(n) : String(v);
  };
  if (Array.isArray(o.cambios)) {
    return o.cambios
      .filter((c): c is Record<string, unknown> => !!c && typeof c === "object")
      .map((c) => `${c.sku ? `${String(c.sku)}: ` : ""}${valor(c.antes)} → ${valor(c.despues)}`);
  }
  // Una foto del sitio guardaba «/subidas/sitio-c3f5…jpg → —»: la ruta del
  // archivo no le dice nada a nadie (objeciones de la dueña, 21/12).
  const foto = (v: unknown) => typeof v === "string" && /^(\/|https?:\/\/).*\.(jpe?g|png|webp|gif|avif|svg)(\?.*)?$/i.test(v);
  if ("antes" in o && "despues" in o && (foto(o.antes) || foto(o.despues))) {
    if (!foto(o.antes)) return ["Puso una foto nueva"];
    if (!foto(o.despues)) return ["Sacó la foto (vuelve la original)"];
    return ["Cambió la foto"];
  }
  // Un texto del sitio que se borra vuelve al de siempre: «… → —» parecía
  // que había quedado vacío.
  if (entidad === "texto_del_sitio" && "antes" in o && "despues" in o && (o.despues === "" || o.despues == null)) {
    return [`${valor(o.antes)} → el texto original`];
  }
  if ("antes" in o && ("despues" in o || "oferta" in o)) {
    return [`${valor(o.antes)} → ${valor(o.despues ?? o.oferta)}`];
  }
  return [];
}
