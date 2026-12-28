import { expect, test } from "@playwright/test";
import { interruptor } from "./molde";
import { SESION_ADMIN } from "./sesion-guardada";

/*
 * El contenido del sitio, de punta a punta: el admin carga un banner con
 * imagen en el panel, la API de Go lo guarda (backend/internal/contenido) y
 * la portada lo muestra; al borrarlo, desaparece.
 */

// Un PNG de 1×1.
const png = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==",
  "base64",
);


// El panel, con la sesión del admin que guardó autenticar.setup.ts.
test.use({ storageState: SESION_ADMIN });

// El carrusel de la portada se edita en su pantalla (9/12/2026): se crea una
// diapositiva, se escribe el título sobre la foto, se prende y sale.
test("una diapositiva cargada en el editor del carrusel sale en la portada, y al borrarla se va", async ({ page }) => {
  test.skip(test.info().project.name === "telefono", "el panel se prueba en escritorio");
  const titulo = `Prueba de banner ${Date.now()}`;
  await page.goto("/admin/contenido/carrusel");

  await page.getByRole("button", { name: "Con texto", exact: true }).first().click();
  // Nace con el título elegido sobre la foto: se escribe encima.
  const sobreLaFoto = page.getByRole("textbox", { name: "Título, sobre la vista previa" });
  await expect(sobreLaFoto).toBeFocused();
  await page.keyboard.type(titulo);
  const inspector = page.locator("aside[aria-labelledby=titulo-inspector]");
  await expect(inspector.getByLabel("Título")).toHaveValue(titulo);
  await inspector
    .getByLabel("Elegir la imagen de la computadora")
    .setInputFiles({ name: "banner.png", mimeType: "image/png", buffer: png });
  await expect(page.getByRole("status").filter({ hasText: "Guardado" })).toBeVisible({ timeout: 20_000 });
  // Nace apagada: se prende cuando está lista.
  const prendida = inspector.getByRole("switch", { name: "Prendida en la portada" });
  await expect(prendida).toHaveAttribute("aria-checked", "false");
  await prendida.click();
  await expect(prendida).toHaveAttribute("aria-checked", "true");
  await expect(page.getByRole("status").filter({ hasText: "Guardado" })).toBeVisible();

  // La primera visita después de guardar todavía puede recibir la portada en
  // caché (y dispara la regeneración); puede quedar en una diapositiva que no
  // es la primera. Se espera a que esté en el HTML.
  await expect.poll(async () => (await page.request.get("/").then((r) => r.text())).includes(titulo), { timeout: 20_000 }).toBe(true);
  await page.goto("/");
  const imagen = page.locator("img[src*='/subidas/banner-'], img[srcset*='banner-']").first();
  await expect(imagen).toBeAttached();

  await page.goto("/admin/contenido/carrusel");
  const tira = page.locator("section[aria-labelledby='titulo-tira'] ol > li");
  await tira.filter({ hasText: titulo }).locator("button").first().click();
  await page.locator("aside[aria-labelledby=titulo-inspector]").getByRole("button", { name: "Borrar" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Borrar la diapositiva" }).click();
  // Sale de la tira enseguida y queda «Deshacer» unos segundos; pasados, se
  // borra de verdad.
  await expect(tira.filter({ hasText: titulo })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Deshacer" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Deshacer" })).toHaveCount(0, { timeout: 15_000 });

  await expect.poll(async () => (await page.request.get("/").then((r) => r.text())).includes(titulo), { timeout: 20_000 }).toBe(false);
});

// La portada muestra las reseñas desde tres: con una sola, «5,0 sobre 1
// opinión» parecía un sitio sin terminar. Se cargan tres y se borran las tres.
test("las reseñas del negocio cargadas a mano salen en la portada, y al borrarlas se van", async ({ page }) => {
  test.skip(test.info().project.name === "telefono", "el panel se prueba en escritorio");
  const base = Date.now();
  const autores = [0, 1, 2].map((n) => `Prueba ${base + n}`);
  for (const autor of autores) {
    await page.goto("/admin/contenido/resenas-negocio");
    await page.locator("input[name=autor]").fill(autor);
    await page.locator("textarea[name=texto]").fill("Muy buena atención y la madera llegó a tiempo.");
    await interruptor(page, "Mostrarla en el sitio", true);
    await page.getByRole("button", { name: "Guardar", exact: true }).click();
    await expect(page.getByText("Publicada.").first()).toBeVisible();
  }

  // Ver la nota del banner: la portada puede tardar una visita en rehacerse.
  await expect.poll(async () => (await page.request.get("/").then((r) => r.text())).includes(autores[0]), { timeout: 20_000 }).toBe(true);

  for (const autor of autores) {
    await page.goto("/admin/contenido/resenas-negocio");
    await page.getByRole("button", { name: `Borrar la reseña de ${autor}` }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Borrar la reseña" }).click();
    await expect(page.getByRole("button", { name: `Borrar la reseña de ${autor}` })).toHaveCount(0);
  }
  await expect.poll(async () => (await page.request.get("/").then((r) => r.text())).includes(autores[0]), { timeout: 20_000 }).toBe(false);
});

test("un documento publicado sale en /documentacion, y dado de baja se va", async ({ page }) => {
  test.skip(test.info().project.name === "telefono", "el panel se prueba en escritorio");
  const titulo = `Prueba de documento ${Date.now()}`;
  await page.goto("/admin/documentacion");
  const subir = page.locator("form").filter({ has: page.locator("input[name=archivo]") });
  await subir.locator("input[name=titulo]").fill(titulo);
  await subir.locator("input[name=archivo]").setInputFiles({
    name: "ficha.pdf",
    mimeType: "application/pdf",
    buffer: Buffer.from("%PDF-1.4\n%%EOF\n"),
  });
  await interruptor(subir, "Solo lo ven los profesionales aprobados", false);
  await subir.getByRole("button", { name: "Publicar", exact: true }).click();
  await expect(page.getByText("Documento publicado.")).toBeVisible();

  await page.goto("/documentacion");
  await expect(page.getByText(titulo)).toBeVisible();

  await page.goto("/admin/documentacion");
  const fila = page
    .locator("li, tr, article, div")
    .filter({ hasText: titulo })
    .filter({ has: page.getByRole("button", { name: "Dar de baja" }) })
    .last();
  await fila.getByRole("button", { name: "Dar de baja" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Dar de baja" }).click();

  // La pantalla no confirma la baja con un texto; se ve en el sitio.
  await expect
    .poll(async () => (await page.request.get("/documentacion").then((r) => r.text())).includes(titulo), {
      timeout: 15_000,
    })
    .toBe(false);
});
