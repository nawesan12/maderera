import Form from "next/form";
import { Search } from "lucide-react";

/**
 * Un buscador que lleva al catálogo con lo escrito (`/catalogo?buscar=`).
 *
 * En el sitio no había dónde escribir «machimbre» hasta entrar al catálogo:
 * ni la portada ni el menú del teléfono tenían un campo, y quien no sabe en
 * qué rubro está lo que busca se perdía entre las categorías (clientes del
 * sitio, 2/1/2027). Es un formulario GET: anda sin JavaScript, y con él
 * `next/form` navega sin recargar.
 */
export function BuscadorDelSitio({
  texto,
  boton,
  tono = "claro",
  className = "",
  alBuscar,
}: {
  /** El texto del campo (placeholder y nombre accesible). */
  texto: string;
  boton: string;
  tono?: "claro" | "oscuro";
  className?: string;
  /** Para cerrar el cajón del menú al buscar. */
  alBuscar?: () => void;
}) {
  const oscuro = tono === "oscuro";
  return (
    <Form action="/catalogo" role="search" className={`flex gap-2 ${className}`} onSubmit={alBuscar}>
      <label className="relative min-w-0 flex-1">
        <span className="sr-only">{texto}</span>
        <Search
          aria-hidden="true"
          className={`pointer-events-none absolute left-3.5 top-1/2 h-[18px] w-[18px] -translate-y-1/2 ${oscuro ? "text-white/60" : "text-texto-3"}`}
        />
        <input
          type="search"
          name="buscar"
          required
          enterKeyHint="search"
          autoComplete="off"
          placeholder={texto}
          className={`h-12 w-full rounded-[11px] pl-10 pr-3 text-[16px] outline-none focus-visible:ring-2 focus-visible:ring-accion ${
            oscuro ? "bg-white/10 text-white placeholder:text-white/60" : "border border-linea bg-card text-foreground placeholder:text-texto-3"
          }`}
        />
      </label>
      <button
        type="submit"
        className="inline-flex h-12 shrink-0 items-center rounded-[11px] bg-accion px-5 text-[15px] font-semibold text-white transition-colors hover:bg-accion-hover"
      >
        {boton}
      </button>
    </Form>
  );
}
