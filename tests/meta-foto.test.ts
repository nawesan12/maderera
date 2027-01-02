import { mkdtemp, readdir, readFile, rm, unlink, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import sharp from "sharp";
import { describe, expect, it, vi } from "vitest";
import { direccionCanonica, leerPedidoDeFoto } from "@/app/feeds/meta-foto/parametros";
import { imagenParaMeta } from "@/lib/meta/catalogo";

/**
 * `/feeds/meta-foto` acepta una sola forma: `?src=` con una subida, escrita
 * como la arma el catálogo. Cada variante era otra entrada del CDN y otra
 * conversión de sharp (revisión, 2/1/2027).
 */
const pedir = (q: string) => leerPedidoDeFoto(new URL(`https://mjbj.test/feeds/meta-foto${q}`));
const foto = "/subidas/producto-3f2a9c1e-5b7d-4e8a-9c0f-1a2b3c4d5e6f.webp";

describe("los parámetros de meta-foto", () => {
  it("la dirección que arma el catálogo pasa tal cual", () => {
    const enElCatalogo = imagenParaMeta({ urlSitio: "https://mjbj.test", nombreTienda: "MJBJ", stockVisible: true }, "placa", foto);
    expect(enElCatalogo).toBe(`https://mjbj.test${direccionCanonica(foto)}`);
    expect(leerPedidoDeFoto(new URL(enElCatalogo))).toEqual({ tipo: "foto", src: foto });
  });

  it("otro parámetro, el src repetido o sin codificar: a la canónica", () => {
    const canonica = { tipo: "redirigir", a: direccionCanonica(foto) };
    expect(pedir(`?src=${encodeURIComponent(foto)}&v=2`)).toEqual(canonica);
    expect(pedir(`?v=2&src=${encodeURIComponent(foto)}`)).toEqual(canonica);
    expect(pedir(`?src=${encodeURIComponent(foto)}&src=${encodeURIComponent(foto)}`)).toEqual(canonica);
    expect(pedir(`?src=${foto}`)).toEqual(canonica);
  });

  it("sin src o con algo que no es una subida: inválido", () => {
    for (const q of [
      "",
      "?v=2",
      "?src=",
      `?src=${encodeURIComponent("https://otro.test/x.webp")}`,
      `?src=${encodeURIComponent("/subidas/../../etc/passwd")}`,
      `?src=${encodeURIComponent("/subidas/a/b.webp")}`,
      `?src=${encodeURIComponent("/og/producto/placa")}`,
      // Lo ya convertido no se vuelve a convertir.
      `?src=${encodeURIComponent(`${foto}.meta.jpg`)}`,
    ]) {
      expect(pedir(q), q).toEqual({ tipo: "invalido" });
    }
  });
});

describe("la foto convertida queda en disco", () => {
  it("convierte una vez, pregunta al freno solo entonces y se sirve de disco", async () => {
    const carpeta = await mkdtemp(path.join(tmpdir(), "meta-foto-"));
    process.env.CARPETA_SUBIDAS = carpeta;
    vi.resetModules();
    const { fotoCuadrada } = await import("@/app/og/recorte");
    const nombre = "producto-1a2b3c4d-0000-4000-8000-000000000001.webp";
    await writeFile(
      path.join(carpeta, nombre),
      await sharp({ create: { width: 40, height: 20, channels: 3, background: "#a0522d" } }).webp().toBuffer(),
    );
    let preguntas = 0;
    const permitir = async () => (preguntas++, true);

    // Dos a la vez: una sola conversión.
    const [a, b] = await Promise.all([fotoCuadrada(`/subidas/${nombre}`, permitir), fotoCuadrada(`/subidas/${nombre}`, permitir)]);
    expect(a.tipo).toBe("foto");
    expect(b.tipo).toBe("foto");
    expect(preguntas).toBe(1);
    const guardada = await readFile(path.join(carpeta, `${nombre}.meta.jpg`));
    expect(await sharp(guardada).metadata()).toMatchObject({ format: "jpeg", width: 1080, height: 1080 });
    expect((await readdir(carpeta)).sort()).toEqual([nombre, `${nombre}.meta.jpg`]);

    // Ya en disco: no pregunta, aunque el freno diga que no.
    expect((await fotoCuadrada(`/subidas/${nombre}`, async () => false)).tipo).toBe("foto");
    expect(preguntas).toBe(1);

    // Otra foto con el freno puesto: frenada, sin convertir.
    const otra = "producto-1a2b3c4d-0000-4000-8000-000000000002.webp";
    await writeFile(path.join(carpeta, otra), await readFile(path.join(carpeta, nombre)));
    expect(await fotoCuadrada(`/subidas/${otra}`, async () => false)).toEqual({ tipo: "frenada" });

    // Lo que no existe no llega al freno; borrada la subida, lo convertido ya no se sirve.
    expect(await fotoCuadrada("/subidas/no-esta.webp", async () => { throw new Error("preguntó"); })).toEqual({ tipo: "no-existe" });
    await unlink(path.join(carpeta, nombre));
    expect(await fotoCuadrada(`/subidas/${nombre}`, permitir)).toEqual({ tipo: "no-existe" });
    await rm(carpeta, { recursive: true, force: true });
  });
});
