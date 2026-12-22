import type { Metadata } from "next";
import Link from "next/link";
import { Landmark, Megaphone, Settings2, Star, Users } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { listarAjustes, listarBannersDelPanel, listarResenas } from "@/lib/dal/admin/contenido";
import { listarCategoriasAdmin } from "@/lib/dal/admin/products";
import { Portada } from "./portada";
import { Ajustes } from "./secciones";
import { Resenas } from "./resenas";
import { InterruptoresDeTienda } from "./tienda";
import { leerTienda } from "@/lib/tienda";
import { ajustesDelPanel } from "@/lib/dal/contenido";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { leerCuponDeSalida } from "@/lib/cupon-de-salida";
import { TarjetaCuponDeSalida } from "./cupon";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Contenido" };

/**
 * Contenido del sitio: avisos, testimonios, reseñas y textos.
 *
 * **El blog salió del sitio el 7/9/2026, por pedido de la clienta.** Las seis
 * notas que había las había escrito el prototipo y estaban publicadas con el
 * nombre de la maderera como autor; el brief dejaba en "a definir" quién
 * escribía los textos, y la decisión terminó siendo no tener blog. El
 * contenido quedó respaldado fuera del repo antes de borrarlo.
 *
 * Lo que sí se edita acá es lo que el sitio afirma en voz alta y cambia sin
 * necesitar un programador.
 */
export default async function ContenidoPage() {
  const [resenas, ajustes, banners, categorias, delSitio, whatsapp] = await Promise.all([
    listarResenas(),
    listarAjustes(),
    listarBannersDelPanel(),
    listarCategoriasAdmin(),
    // El aviso «No te vayas» no viene en `listarAjustes` (tiene su tarjeta,
    // ver `enOtraPantalla` en Go): se lee como lo lee el sitio.
    ajustesDelPanel(),
    enlaceWhatsapp(),
  ]);
  const ahora = new Date();
  const carrusel = banners.filter(
    (b) =>
      b.ubicacion === "portada" &&
      b.activo &&
      (!b.desde || b.desde <= ahora) &&
      (!b.hasta || b.hasta >= ahora),
  );
  // Prendidas y con la fecha de fin pasada: ya no salen, y nadie se enteraba
  // (cuatro de seis, del 6/10 al 22/12/2026).
  const vencidas = banners.filter((b) => b.ubicacion === "portada" && b.activo && b.hasta && b.hasta < ahora).length;
  // Los interruptores tienen su propia tarjeta: en la lista de textos
  // aparecían como un campo donde escribir «si» o «no».
  const tienda = leerTienda(Object.fromEntries(ajustes.map((a) => [a.clave, a.valor])));
  const textos = ajustes.filter((a) => a.clave !== "tienda_activa" && a.clave !== "stock_visible");

  return (
    <div className="space-y-6">
      <EncabezadoPanel
        titulo="Tienda y contenido"
      >
        <Link
          href="/admin/contenido/banners"
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Megaphone className="h-5 w-5" />
          Avisos y promociones
        </Link>
        <Link
          href="/admin/contenido/promociones"
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Landmark className="h-5 w-5" />
          Promociones bancarias
        </Link>
        {/* Las del negocio, distintas de las de producto que se moderan más
            abajo: éstas hablan de la atención y son las que van en la
            portada. */}
        <Link
          href="/admin/contenido/resenas-negocio"
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Star className="h-5 w-5" />
          Reseñas del negocio
        </Link>
        {/* La página «Quiénes somos», editable entera, y las marcas con las
            que trabaja la maderera (17/12/2026). */}
        <Link
          href="/admin/contenido/nosotros"
          className="inline-flex h-10 items-center gap-2 rounded-lg border px-3.5 text-base font-medium transition-colors hover:bg-muted"
        >
          <Users className="h-5 w-5" />
          Nosotros y marcas
        </Link>
      </EncabezadoPanel>

      <InterruptoresDeTienda tienda={tienda} />

      <TarjetaCuponDeSalida cupon={leerCuponDeSalida(delSitio)} whatsapp={whatsapp} />

      <Portada
        diapositivas={carrusel.length}
        vencidas={vencidas}
        miniaturas={carrusel.flatMap((b) => (b.imagenUrl ? [b.imagenUrl] : []))}
        categorias={categorias.map((c) => ({ id: c.id, name: c.name, image: c.image ?? null }))}
      />

      <Resenas resenas={resenas} />

      <section className="tarjeta p-5">
        <h2 className="flex items-center gap-2 text-base font-medium">
          <Settings2 className="h-5 w-5 text-muted-foreground" />
          {/* Se llamaba «Textos del sitio», igual que la pantalla de textos y
              fotos, y lo que hay acá son el WhatsApp y los mails de aviso. */}
          Contacto y avisos
        </h2>

        <div className="mt-4">
          <Ajustes ajustes={textos} />
        </div>
      </section>
    </div>
  );
}
