"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, useTransition } from "react";
import { Search } from "lucide-react";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

/**
 * Filtros del consultor de stock. Como en el catálogo, escriben en la URL.
 * Los dos textos se editan en el panel (Textos y fotos del sitio › Stock).
 */
export function FiltrosStock({
  categorias,
  categoriaActual,
  busquedaActual,
  buscar,
  todas,
}: {
  buscar: string;
  todas: string;
  categorias: { slug: string; name: string }[];
  categoriaActual: string;
  busquedaActual: string;
}) {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [, startTransition] = useTransition();
  const [texto, setTexto] = useState(busquedaActual);

  // Si la búsqueda cambia desde afuera —el botón de atrás, un enlace—, el campo
  // la sigue. Durante el render y no en un efecto, que la dibujaba dos veces.
  const [busquedaPrevia, setBusquedaPrevia] = useState(busquedaActual);
  if (busquedaPrevia !== busquedaActual) {
    setBusquedaPrevia(busquedaActual);
    setTexto(busquedaActual);
  }

  function actualizar(cambios: Record<string, string | null>) {
    const params = new URLSearchParams(searchParams.toString());
    for (const [clave, valor] of Object.entries(cambios)) {
      if (!valor || valor === "todos") params.delete(clave);
      else params.set(clave, valor);
    }
    startTransition(() => {
      router.replace(params.size > 0 ? `/stock?${params}` : "/stock", {
        scroll: false,
      });
    });
  }

  useEffect(() => {
    if (texto === busquedaActual) return;
    const timer = setTimeout(() => actualizar({ buscar: texto }), 350);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [texto]);

  return (
    // A 375 el buscador va a lo ancho y la categoría abajo: lado a lado, el
    // campo quedaba en «Buscar prc» (mes simulado, M2S4-029).
    <div className="mb-6 flex flex-col gap-3 sm:flex-row">
      <div className="relative min-w-0 flex-1">
        <Search className="absolute left-3 top-1/2 -translate-y-1/2 h-4 w-4 text-muted-foreground" />
        <Input
          placeholder={buscar}
          value={texto}
          onChange={(e) => setTexto(e.target.value)}
          className="pl-10"
          aria-label="Buscar producto"
        />
      </div>
      <Select
        value={categoriaActual}
        onValueChange={(v) => v && actualizar({ cat: v })}
        items={{
          todos: todas,
          ...Object.fromEntries(categorias.map((c) => [c.slug, c.name])),
        }}
      >
        <SelectTrigger className="w-full sm:w-48" aria-label="Categoría">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="todos">{todas}</SelectItem>
          {categorias.map((cat) => (
            <SelectItem key={cat.slug} value={cat.slug}>
              {cat.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}
