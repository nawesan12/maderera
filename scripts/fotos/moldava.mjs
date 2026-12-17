#!/usr/bin/env node
/**
 * La foto de cada perfil Moldava, sacada del catálogo PDF.
 *
 *   node scripts/fotos/moldava.mjs <salida>
 *
 * El catálogo no trae fotos de los perfiles: trae su dibujo en negro, a
 * escala (pág. 7 a 24). Ese dibujo es lo que la clienta pidió mostrar
 * (17/12/2026: «usar las fotos del catálogo»). Por cada código de
 * `moldava-recortes.mjs` se renderiza solo esa caja de la página, a la
 * resolución que deja la silueta de unos 1150 px por el lado largo —es
 * vector, así que sale nítida aunque en la página mida dos centímetros—, y se
 * apoya centrada en un cuadrado de 1600 px (la regla de la biblioteca) con el
 * color de la marca sobre el fondo madera claro del sitio.
 *
 * Sale `<código>.webp`, sin metadatos, listo para `mjbj fotos cargar`.
 */
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import sharp from "sharp";
import { RECORTES } from "./moldava-recortes.mjs";

const PDF = "public/moldava/catalogo-moldava-2026.pdf";
const LADO = 1600;
const SILUETA = 1150;
const FONDO = { r: 246, g: 241, b: 234 };
const TINTA = { r: 44, g: 38, b: 33 };
const MARGEN = 6; // px a 300 dpi alrededor de la caja, para no comer el borde

const [salida] = process.argv.slice(2);
if (!salida) {
  console.error("Uso: node scripts/fotos/moldava.mjs <salida>");
  process.exit(2);
}
mkdirSync(salida, { recursive: true });
const temporal = mkdtempSync(join(tmpdir(), "mjbj-moldava-"));

for (const [codigo, { pagina, caja }] of Object.entries(RECORTES)) {
  const [x, y, w, h] = caja;
  const dpi = Math.round((300 * SILUETA) / Math.max(w, h));
  const k = dpi / 300;
  const base = join(temporal, codigo);
  execFileSync("pdftoppm", [
    "-r", String(dpi), "-gray", "-png", "-singlefile",
    "-f", String(pagina), "-l", String(pagina),
    "-x", String(Math.round((x - MARGEN) * k)), "-y", String(Math.round((y - MARGEN) * k)),
    "-W", String(Math.round((w + 2 * MARGEN) * k)), "-H", String(Math.round((h + 2 * MARGEN) * k)),
    PDF, base,
  ]);
  // El gris es la máscara: negro = tinta, blanco = fondo. Se tiñe en vez de
  // pegar el negro del PDF, que sobre la madera clara se veía duro.
  const { data, info } = await sharp(readFileSync(`${base}.png`)).greyscale().raw().toBuffer({ resolveWithObject: true });
  const rgba = Buffer.alloc(info.width * info.height * 4);
  for (let i = 0; i < info.width * info.height; i++) {
    rgba[i * 4] = TINTA.r;
    rgba[i * 4 + 1] = TINTA.g;
    rgba[i * 4 + 2] = TINTA.b;
    rgba[i * 4 + 3] = 255 - data[i];
  }
  const silueta = await sharp(rgba, { raw: { width: info.width, height: info.height, channels: 4 } })
    .trim({ threshold: 10 })
    .png()
    .toBuffer();
  const meta = await sharp(silueta).metadata();
  const escala = Math.min(1, SILUETA / Math.max(meta.width, meta.height));
  const ajustada = await sharp(silueta).resize(Math.round(meta.width * escala), Math.round(meta.height * escala)).toBuffer();
  await sharp({ create: { width: LADO, height: LADO, channels: 3, background: FONDO } })
    .composite([{ input: ajustada, gravity: "center" }])
    .webp({ quality: 90 })
    .toFile(join(salida, `${codigo}.webp`));
}
rmSync(temporal, { recursive: true, force: true });
console.log(`${Object.keys(RECORTES).length} perfiles en ${salida}`);
