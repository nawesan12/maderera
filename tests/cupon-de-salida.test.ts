import { describe, expect, it } from "vitest";
import {
  CUPON_POR_DEFECTO,
  abreAparte,
  enlaceDelCupon,
  enlaceValido,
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

  it("sin la 00973, los botones dicen lo de siempre y van a WhatsApp", () => {
    const c = leerCuponDeSalida(sembrado);
    expect(c).toMatchObject({ boton: "Usar el código en WhatsApp", destino: "whatsapp", enlace: "", cerrar: "Ahora no" });
    expect(leerCuponDeSalida({ ...sembrado, cupon_salida_destino: "otra-cosa" }).destino).toBe("whatsapp");
  });

  it("los textos de los botones salen de su tarjeta", () => {
    const c = leerCuponDeSalida({ ...sembrado, cupon_salida_boton: " Ver el catálogo ", cupon_salida_cerrar: "Después" });
    expect(c.boton).toBe("Ver el catálogo");
    expect(c.cerrar).toBe("Después");
  });

  it("a una página, el botón lleva ahí y no a WhatsApp", () => {
    const c = leerCuponDeSalida({ ...sembrado, cupon_salida_destino: "pagina", cupon_salida_enlace: "/catalogo?cat=seco" });
    const url = enlaceDelCupon("https://wa.me/5492235903118", c);
    expect(url).toBe("/catalogo?cat=seco");
    expect(abreAparte(url)).toBe(false);
    const afuera = enlaceDelCupon("https://wa.me/5492235903118", { ...c, enlace: "https://mjbj.com.ar/moldava" });
    expect(afuera).toBe("https://mjbj.com.ar/moldava");
    expect(abreAparte(afuera)).toBe(true);
  });

  it("con WhatsApp elegido, el enlace guardado no se usa", () => {
    const c = leerCuponDeSalida({ ...sembrado, cupon_salida_destino: "whatsapp", cupon_salida_enlace: "/catalogo" });
    const url = enlaceDelCupon("https://wa.me/5492235903118", c);
    expect(url.startsWith("https://wa.me/5492235903118?text=")).toBe(true);
    expect(abreAparte(url)).toBe(true);
  });

  it("un enlace que no sirve vuelve a WhatsApp en vez de ejecutarse o llevar a otro sitio", () => {
    for (const enlace of ["", "javascript:alert(1)", "//otro.sitio", "/\\otro.sitio", "http://mjbj.com.ar", "data:text/html,x", "catalogo", "/con espacio"]) {
      expect(enlaceValido(enlace), enlace).toBe(false);
      const c = leerCuponDeSalida({ ...sembrado, cupon_salida_destino: "pagina", cupon_salida_enlace: enlace });
      expect(enlaceDelCupon("https://wa.me/549", c).startsWith("https://wa.me/549?text="), enlace).toBe(true);
    }
    for (const enlace of ["/catalogo", "/corte", "https://mjbj.com.ar/moldava"]) expect(enlaceValido(enlace), enlace).toBe(true);
  });
});
