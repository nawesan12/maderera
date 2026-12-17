import Link from "next/link";

export interface CategoriaDelRail {
  slug: string;
  name: string;
  productCount: number;
}

/**
 * La barra de categorías, arriba del catálogo.
 *
 * **Existe para que el catálogo no se sienta otro sitio.** La portada abre con
 * las ocho categorías en tarjetas grandes; después, al entrar a una, esa
 * navegación desaparecía y quedaba una grilla con un panel lateral que en el
 * teléfono ni siquiera se ve. Se sentía como haber salido de la tienda y
 * entrado a un listado.
 *
 * Acá la navegación **sigue estando y muestra dónde está parado**: la
 * categoría activa queda marcada y las otras siete a un toque. Es la misma
 * lista de la portada, en la forma que corresponde a una pantalla donde el
 * protagonista son los productos.
 *
 * Se desplaza de costado en el teléfono, con anclaje, y envuelve en pantalla
 * grande: ocho chips no entran en 375 px sin apilarse en cuatro filas.
 */
export function RailDeCategorias({
  categorias,
  activa,
  cantidadMoldava = null,
  todoElCatalogo,
}: {
  categorias: CategoriaDelRail[];
  /** Slug de la categoría actual, o "todos". */
  activa: string;
  /** Los productos de Moldava, como en la columna de pantalla grande (mes 23). */
  cantidadMoldava?: number | null;
  /** El primer chip, «Todo el catálogo»: se edita en el panel. */
  todoElCatalogo: string;
}) {
  // Moldava, la línea propia, va al lado de Molduras como un rubro más
  // (notas del 9/11/2026), aunque es una marca y lleva a su página.
  const todas: (CategoriaDelRail & { href?: string })[] = [
    { slug: "todos", name: todoElCatalogo, productCount: 0 },
    ...categorias.flatMap((c) =>
      c.slug === "molduras" ? [c, { slug: "moldava", name: "Moldava", productCount: cantidadMoldava ?? 0, href: "/moldava" }] : [c],
    ),
  ];

  return (
    <nav
      aria-label="Categorías"
      className="mb-5"
    >
      {/* Bajan de fila en vez de correrse de costado (Nahuel, 18/11: «que no
          haya que hacer scroll horizontal»). */}
      <ul className="flex flex-wrap gap-2">
        {todas.map((categoria) => {
          const esActiva = categoria.slug === activa;

          return (
            <li key={categoria.slug}>
              <Link
                href={
                  categoria.href ??
                  (categoria.slug === "todos" ? "/catalogo" : `/catalogo?cat=${categoria.slug}`)
                }
                aria-current={esActiva ? "page" : undefined}
                className={`inline-flex h-10 items-center gap-1.5 whitespace-nowrap rounded-full border px-4 text-[14.5px] font-medium transition-colors ${
                  esActiva
                    ? "border-accion bg-accion text-white"
                    : "border-linea bg-card text-texto-2 hover:bg-muted"
                }`}
              >
                {categoria.name}
                {categoria.productCount > 0 && (
                  <span
                    className={`tabular text-[12.5px] ${
                      esActiva ? "text-white/70" : "text-texto-3"
                    }`}
                  >
                    {categoria.productCount}
                  </span>
                )}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
