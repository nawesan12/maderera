import Image from "next/image";
import { textos } from "@/lib/sitio/textos";

export interface MarcaDelSitio {
  id: string;
  nombre: string;
  logoUrl: string | null;
  enlace: string | null;
}

/**
 * Las marcas con las que trabaja la maderera (notas de la clienta,
 * 17/12/2026). Se cargan y ordenan desde el panel (Tienda y contenido ›
 * Nosotros).
 *
 * Cada logo va en su ficha blanca, también en modo oscuro: son logos de
 * otros, de colores y con fondo propio, y sobre el oscuro se perdían. Una
 * marca sin logo va con su nombre en la misma ficha, así la franja no queda
 * con huecos. En el teléfono es una fila que se desliza.
 */
export async function MarcasPartners({ marcas, titulo }: { marcas: MarcaDelSitio[]; titulo?: string }) {
  if (marcas.length === 0) return null;
  // Sin título propio, el del panel (Textos y fotos del sitio › Portada).
  const encabezado = titulo ?? (await textos()).t("portada.marcas.titulo");
  // Filas parejas en la computadora: con 15 marcas, 7 + 7 + 1 dejaba una
  // sola abajo. Se elige cuántas van por fila para que la última quede
  // llena o con una menos, y el ancho de la lista sale de eso.
  const n = marcas.length;
  const porFila = [7, 6, 5, 4].find((c) => n <= c || n % c === 0 || n % c >= c - 1) ?? 7;
  const ancho = porFila * 168 + (porFila - 1) * 12;
  return (
    <section aria-labelledby="marcas-partners" className="contenedor py-14">
      <h2 id="marcas-partners" className="text-center text-[13px] font-bold uppercase tracking-[0.16em] text-texto-3">
        {encabezado}
      </h2>
      {/* En el teléfono la fila se desliza de costado: tiene que poder
          enfocarse para moverla con las flechas. */}
      <ul
        tabIndex={0}
        aria-labelledby="marcas-partners"
        style={{ maxWidth: ancho }}
        className="-mx-4 mt-6 flex snap-x snap-mandatory gap-3 overflow-x-auto px-4 pb-2 [scrollbar-width:none] sm:mx-auto sm:flex-wrap sm:justify-center sm:overflow-visible sm:px-0 [&::-webkit-scrollbar]:hidden">
        {marcas.map((m) => {
          const ficha = (
            <span className="flex h-[88px] w-[168px] items-center justify-center rounded-2xl bg-white px-5 py-4 shadow-[0_1px_2px_rgb(60_50_40/0.08),0_8px_24px_-12px_rgb(60_50_40/0.25)] ring-1 ring-black/5 transition-transform duration-200 group-hover:-translate-y-0.5">
              {m.logoUrl ? (
                <Image
                  src={m.logoUrl}
                  alt={m.nombre}
                  width={160}
                  height={64}
                  className="h-auto max-h-14 w-auto max-w-full object-contain"
                />
              ) : (
                <span className="text-balance text-center text-[15px] font-bold leading-tight tracking-[-0.01em] text-[#2c2621]">
                  {m.nombre}
                </span>
              )}
            </span>
          );
          return (
            <li key={m.id} className="shrink-0 snap-start">
              {m.enlace ? (
                <a href={m.enlace} target="_blank" rel="noopener noreferrer" className="group block rounded-2xl" aria-label={`${m.nombre} (abre su sitio)`}>
                  {ficha}
                </a>
              ) : (
                <span className="group block">{ficha}</span>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
