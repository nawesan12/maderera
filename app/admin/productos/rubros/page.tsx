import { FolderTree } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { Vacio } from "@/components/admin/vacio";
import { rubrosPorCategoria } from "@/lib/dal/admin/products";
import { plural } from "@/lib/formato";
import { ListaDeRubros } from "./lista";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata = { title: "Categorías y subcategorías" };

/**
 * Las categorías del catálogo y sus subcategorías (en el código, «rubros»).
 *
 * La clienta trajo los 43 rubros con los que la ferretería ya trabajaba en el
 * sitio anterior. Antes de esto la subcategoría era un campo de texto en cada
 * producto: no se podía filtrar por ella desde el sitio, y bastaba una tilde
 * de diferencia para partir un rubro en dos.
 *
 * El 8/12/2026 pidió poder manejarlas «en todos lados, más fácil»: desde acá
 * se crean, se renombran, se ordenan, se pasan de categoría y se borran, sin
 * ir a otra pantalla. Se llega desde Productos y desde Tienda y contenido.
 */
export default async function RubrosPage() {
  const categorias = await rubrosPorCategoria();
  const subcategorias = categorias.reduce((n, c) => n + c.rubros.length, 0);

  return (
    <div>
      <EncabezadoPanel
        titulo="Categorías y subcategorías"
        resumen={`${plural(categorias.length, "categoría")} · ${plural(subcategorias, "subcategoría")}`}
      />

      {categorias.length === 0 ? (
        <Vacio icono={FolderTree} titulo="Todavía no hay categorías" />
      ) : null}

      <ListaDeRubros categorias={categorias} />
    </div>
  );
}
