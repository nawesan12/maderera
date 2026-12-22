"use client";

import { useRef, useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ChevronRight, FolderTree, ImagePlus, Images, LayoutGrid, Loader2, Type, Users } from "lucide-react";
import { toast } from "sonner";
import { cambiarFotoDeCategoria } from "./actions";
import { prepararImagen, problemaDeLaFoto } from "@/lib/imagenes/preparar";
import { esVersionVieja, recargarUnaVez } from "@/lib/version-nueva";

export interface CategoriaConFoto {
  id: string;
  name: string;
  image: string | null;
}

/**
 * Lo primero que se ve del sitio, junto: el carrusel y las fotos de las
 * categorías (8/12/2026, pedido de la clienta en la revisión). El carrusel
 * se edita en su pantalla; las fotos, acá mismo, con un toque: elegir la
 * imagen ya la sube.
 */
export function Portada({
  diapositivas,
  vencidas = 0,
  miniaturas,
  categorias,
}: {
  /** Cuántos banners del carrusel están al aire. */
  diapositivas: number;
  /** Prendidas con la fecha de fin pasada: ya no salen. */
  vencidas?: number;
  miniaturas: string[];
  categorias: CategoriaConFoto[];
}) {
  return (
    <section className="tarjeta space-y-5 p-5">
      <h2 className="text-base font-semibold">Portada</h2>

      <Link
        href="/admin/contenido/carrusel"
        className="tarjeta-hundida group flex items-center gap-4 rounded-xl p-4 transition-colors hover:bg-muted/60"
      >
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-naranja-claro text-acento-sobre-claro">
          <Images className="h-6 w-6" aria-hidden />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-base font-semibold">Carrusel principal</span>
          <span className="block text-sm text-muted-foreground">
            {diapositivas === 0
              ? "Sin imágenes: se ve la del galpón"
              : diapositivas === 1
                ? "1 imagen al aire"
                : `${diapositivas} imágenes al aire`}
          </span>
          {vencidas > 0 && (
            <span className="mt-0.5 block text-sm font-semibold text-destructive">
              {vencidas === 1 ? "1 vencida: ya no sale" : `${vencidas} vencidas: ya no salen`}
            </span>
          )}
        </span>
        <span className="hidden gap-1.5 sm:flex" aria-hidden>
          {miniaturas.slice(0, 4).map((src) => (
            // eslint-disable-next-line @next/next/no-img-element
            <img key={src} src={src} alt="" className="h-10 w-[96px] rounded-md bg-muted object-cover" />
          ))}
        </span>
        <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" aria-hidden />
      </Link>

      {/* Todo lo demás que dice y muestra el sitio (17/12/2026). */}
      <Link
        href="/admin/contenido/textos"
        className="tarjeta-hundida group flex items-center gap-4 rounded-xl p-4 transition-colors hover:bg-muted/60"
      >
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-naranja-claro text-acento-sobre-claro">
          <Type className="h-6 w-6" aria-hidden />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-base font-semibold">Textos y fotos del sitio</span>
          <span className="block text-sm text-muted-foreground">Títulos, textos, botones, enlaces y fotos de cada página</span>
        </span>
        <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" aria-hidden />
      </Link>

      {/* La página «Quiénes somos» y las marcas con las que trabaja la
          maderera, editables enteras (17/12/2026). */}
      <Link
        href="/admin/contenido/nosotros"
        className="tarjeta-hundida group flex items-center gap-4 rounded-xl p-4 transition-colors hover:bg-muted/60"
      >
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-naranja-claro text-acento-sobre-claro">
          <Users className="h-6 w-6" aria-hidden />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-base font-semibold">Nosotros y marcas</span>
          <span className="block text-sm text-muted-foreground">El texto y las fotos de «Quiénes somos», y las marcas con las que trabajamos</span>
        </span>
        <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" aria-hidden />
      </Link>

      {/* Las subcategorías son el filtro de cada categoría en el sitio: la
          clienta las buscaba acá, junto a las fotos (8/12/2026). */}
      <Link
        href="/admin/productos/rubros"
        className="tarjeta-hundida group flex items-center gap-4 rounded-xl p-4 transition-colors hover:bg-muted/60"
      >
        <span className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-naranja-claro text-acento-sobre-claro">
          <FolderTree className="h-6 w-6" aria-hidden />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-base font-semibold">Categorías y subcategorías</span>
          <span className="block text-sm text-muted-foreground">
            {categorias.length === 1 ? "1 categoría" : `${categorias.length} categorías`} · nombres, orden y filtros del sitio
          </span>
        </span>
        <ChevronRight className="h-5 w-5 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" aria-hidden />
      </Link>

      <div>
        <h3 className="flex items-center gap-2 text-base font-medium">
          <LayoutGrid className="h-5 w-5 text-muted-foreground" aria-hidden />
          Fotos de las categorías
        </h3>
        <ul className="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-4">
          {categorias.map((c) => (
            <FotoDeCategoria key={c.id} categoria={c} />
          ))}
        </ul>
      </div>
    </section>
  );
}

function FotoDeCategoria({ categoria }: { categoria: CategoriaConFoto }) {
  const router = useRouter();
  const entrada = useRef<HTMLInputElement>(null);
  const [subiendo, empezar] = useTransition();
  // La elegida se ve al instante, antes de que termine de subir.
  const [vista, setVista] = useState<string | null>(null);
  const foto = vista ?? categoria.image;

  function subir(original: File) {
    const local = URL.createObjectURL(original);
    setVista(local);
    empezar(async () => {
      // Achicada y en un formato que Go acepta (lib/imagenes/preparar.ts).
      const lista = await prepararImagen(original);
      const mal = problemaDeLaFoto(lista);
      if (mal) {
        toast.error(mal);
        setVista(null);
        return;
      }
      const datos = new FormData();
      datos.append("archivo", lista);
      let r: Awaited<ReturnType<typeof cambiarFotoDeCategoria>>;
      try {
        r = await cambiarFotoDeCategoria(categoria.id, datos);
      } catch (e) {
        if (esVersionVieja(e)) {
          toast.message("Hay una versión nueva del panel. Recargando…");
          recargarUnaVez();
          return;
        }
        r = { error: "No se pudo subir. Probá de nuevo." };
      }
      if (r.error) {
        toast.error(r.error);
        setVista(null);
      } else {
        toast.success(`Foto de ${categoria.name} cambiada.`);
        router.refresh();
      }
      URL.revokeObjectURL(local);
      if (entrada.current) entrada.current.value = "";
    });
  }

  return (
    <li>
      <label
        className={`group relative block aspect-[4/3] cursor-pointer overflow-hidden rounded-xl bg-muted focus-within:ring-2 focus-within:ring-ring ${
          subiendo ? "pointer-events-none" : ""
        }`}
      >
        {foto && (
          // Una vista previa local (blob:) no pasa por el optimizador de Next.
          // eslint-disable-next-line @next/next/no-img-element
          <img src={foto} alt="" className="absolute inset-0 h-full w-full object-cover" />
        )}
        <span className="absolute inset-0 bg-[linear-gradient(to_top,rgb(28_25_22_/_0.85)_0%,rgb(28_25_22_/_0.2)_55%,transparent_100%)]" aria-hidden />
        <span className="absolute inset-x-3 bottom-2.5 flex items-end justify-between gap-2 text-white">
          <span className="min-w-0 truncate text-base font-semibold">{categoria.name}</span>
          <span className="inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg bg-black/35 px-2.5 text-sm font-medium backdrop-blur-sm transition-colors group-hover:bg-black/50">
            {subiendo ? (
              <Loader2 className="h-4 w-4 animate-spin" aria-hidden />
            ) : (
              <ImagePlus className="h-4 w-4" aria-hidden />
            )}
            {/* En el teléfono la pastilla queda en el ícono: con la palabra,
                el nombre de la categoría se cortaba en una letra («T.»). */}
            <span className="max-sm:sr-only">{subiendo ? "Subiendo" : "Cambiar"}</span>
          </span>
        </span>
        <input
          ref={entrada}
          type="file"
          accept="image/jpeg,image/png,image/webp,image/avif"
          aria-label={`Cambiar la foto de ${categoria.name}`}
          className="sr-only"
          onChange={(e) => {
            const archivo = e.currentTarget.files?.[0];
            if (archivo) subir(archivo);
          }}
        />
      </label>
    </li>
  );
}
