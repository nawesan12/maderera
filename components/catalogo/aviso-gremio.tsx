"use client";

import { Fragment, Suspense } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Tag } from "lucide-react";
import { useEstado } from "@/lib/estado-context";
import { useTienda } from "@/lib/tienda-context";
import { partes } from "@/lib/sitio/editables/rellenar";
import type { AVISO_GREMIO, TextosDe } from "@/lib/sitio/editables/catalogo";

/** Los textos del cartel, resueltos en el servidor (se editan en el panel). */
type TextosDelAviso = TextosDe<typeof AVISO_GREMIO>;

/**
 * "Si comprás por tu cuenta, entrá para ver tu precio."
 *
 * Sale de una respuesta textual del brief: *"a los clientes
 * mayoristas/gremio/constructoras debería aclarárseles que deben entrar con un
 * usuario para que les muestre su precio especial"*.
 *
 * El problema que resuelve es concreto y costaba ventas: un profesional con
 * lista propia que entra sin sesión ve el precio de público, lo compara con el
 * de otro corralón y se va. El precio diferenciado existía y funcionaba desde
 * la octava pasada, pero nada en la pantalla decía que estuviera ahí.
 *
 * **Solo se muestra a quien no inició sesión.** A alguien que ya está adentro
 * y ve su lista, este cartel le diría algo falso.
 *
 * El cartel queda en la página armada de antemano —que es lo correcto para el
 * 95 % de las visitas, de gente sin cuenta— y, para quien entró, el servidor lo
 * retira en la misma respuesta (`useEstado`). Antes lo decidía el navegador
 * mirando la señal, que se prende también con solo agregar algo al carrito:
 * a quien había agregado algo sin cuenta se le escondía justo el cartel que le
 * decía que podía tenerla.
 */
export function AvisoGremio({ className = "", textos }: { className?: string; textos: TextosDelAviso }) {
  // Habla de precios: con la tienda apagada no hay ninguno a la vista.
  const { activa } = useTienda();
  if (!activa) return null;
  return (
    <Suspense fallback={<Cartel className={className} textos={textos} />}>
      <CartelParaQuienMira className={className} textos={textos} />
    </Suspense>
  );
}

function CartelParaQuienMira({ className, textos }: { className: string; textos: TextosDelAviso }) {
  const { sesion } = useEstado();
  if (sesion) return null;
  return <Cartel className={className} textos={textos} />;
}

function Cartel({ className, textos }: { className: string; textos: TextosDelAviso }) {
  // Al entrar vuelve a la ficha donde estaba, ya con su precio (casos del
  // cliente web, 7): antes caía en Mi cuenta y tenía que buscar el producto
  // de nuevo.
  const ruta = usePathname();
  const entrar = ruta && ruta !== "/" ? `/ingresar?volver=${encodeURIComponent(ruta)}` : "/ingresar";
  // Los dos enlaces van donde la clienta dejó {entrar} y {pedir}.
  const enlaces: Record<string, React.ReactNode> = {
    entrar: (
      <Link href={entrar} className="font-semibold text-acento-texto underline underline-offset-2">
        {textos.entrar}
      </Link>
    ),
    pedir: (
      <Link href="/profesionales" className="font-semibold text-acento-texto underline underline-offset-2">
        {textos.pedir}
      </Link>
    ),
  };
  return (
    <aside
      /* El margen viene de afuera y no de un div que lo envuelva: cuando el
         cartel se retira tiene que irse también su espacio. */
      className={`rounded-[14px] border border-linea bg-chip px-5 py-4 ${className}`}
    >
      <p className="flex items-start gap-2.5 text-sm leading-[1.45] text-texto-2">
        <span className="mt-px flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-naranja-claro text-acento-texto">
          <Tag className="h-3.5 w-3.5" />
        </span>
        <span>
          <strong className="font-semibold text-foreground">{textos.titulo}</strong>{" "}
          {partes(textos.texto).map((p, i) =>
            typeof p === "string" ? p : <Fragment key={i}>{enlaces[p.marcador] ?? `{${p.marcador}}`}</Fragment>,
          )}
        </span>
      </p>
    </aside>
  );
}
