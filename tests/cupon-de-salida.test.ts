import { describe, expect, it } from "vitest";
import {
  CUPON_POR_DEFECTO,
  enlaceDelCupon,
  esTironHaciaArriba,
  leerCuponDeSalida,
  leerMarca,
  restante,
  rutaSinAviso,
  tiempoRestante,
} from "@/lib/cupon-de-salida";

const sembrado = {
  cupon_salida_activo: "si",
  cupon_salida_titulo: "No te vayas",
  cupon_salida_texto: "Beneficio por {horas} horas.",
  cupon_salida_codigo: "MADERERA2026",
  cupon_salida_porcentaje: "20",
  cupon_salida_horas: "24",
  cupon_salida_mensaje: "Hola! Tengo el código {codigo} ({porcentaje} % off) y quiero consultar por…",
};

describe("el aviso «No te vayas»", () => {
  it("lee lo que siembra la 00520", () => {
    const c = leerCuponDeSalida(sembrado);
    expect(c).toMatchObject({ activo: true, codigo: "MADERERA2026", porcentaje: 20, horas: 24 });
  });

  it("sin la migración queda apagado: el sitio no ofrece un descuento que nadie cargó", () => {
    expect(leerCuponDeSalida({}).activo).toBe(false);
  });

  it("un número fuera de rango toma el del pedido", () => {
    const c = leerCuponDeSalida({ ...sembrado, cupon_salida_porcentaje: "200", cupon_salida_horas: "abc" });
    expect(c.porcentaje).toBe(CUPON_POR_DEFECTO.porcentaje);
    expect(c.horas).toBe(CUPON_POR_DEFECTO.horas);
  });

  it("el enlace de WhatsApp lleva el código escrito", () => {
    const url = enlaceDelCupon("https://wa.me/5492235903118", leerCuponDeSalida(sembrado));
    expect(decodeURIComponent(url.split("?text=")[1])).toBe(
      "Hola! Tengo el código MADERERA2026 (20 % off) y quiero consultar por…",
    );
  });

  it("dice cuánto queda para leer", () => {
    expect(tiempoRestante(23 * 3_600_000 + 41 * 60_000 + 30_000)).toBe("23 h 41 min");
    expect(tiempoRestante(24 * 3_600_000)).toBe("24 h");
    expect(tiempoRestante(41 * 60_000)).toBe("41 min");
    expect(tiempoRestante(10_000)).toBe("menos de un minuto");
  });

  it("las horas corren desde que lo vio, y una marca del futuro no las estira", () => {
    const h = 3_600_000;
    expect(restante(null, 24, 0)).toBe(0);
    expect(restante({ desde: 0 }, 24, h)).toBe(23 * h);
    expect(restante({ desde: 0 }, 24, 25 * h)).toBe(0);
    expect(restante({ desde: 10 * h }, 24, 0)).toBe(24 * h);
  });

  it("una marca rota cuenta como que no lo vio", () => {
    expect(leerMarca("{rota")).toBeNull();
    expect(leerMarca('{"desde":"ayer"}')).toBeNull();
    expect(leerMarca('{"desde":5}')).toEqual({ desde: 5 });
  });

  it("no interrumpe donde se trabaja o se compra", () => {
    for (const r of ["/admin", "/admin/contenido", "/mostrador", "/taller/x", "/ingresar", "/carrito", "/carrito/confirmar"]) {
      expect(rutaSinAviso(r), r).toBe(true);
    }
    for (const r of ["/", "/catalogo", "/catalogo/placas", "/administracion-de-algo"]) {
      expect(rutaSinAviso(r), r).toBe(false);
    }
  });

  it("en el teléfono, un tirón hacia arriba después de haber bajado", () => {
    const alto = 800;
    expect(esTironHaciaArriba(1300, 450, alto)).toBe(true);
    expect(esTironHaciaArriba(500, 450, alto)).toBe(false); // no bajó bastante
    expect(esTironHaciaArriba(3000, 120, alto)).toBe(false); // subió leyendo
  });
});
