import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { listarListasDePrecios } from "@/lib/dal/admin/precios";
import { listarCategoriasAdmin } from "@/lib/dal/admin/products";
import { api, datos } from "@/lib/api/servidor";
import { EscalasDeLista } from "./escalas";
import { requireStaffRole } from "@/lib/dal/session";
import { EditorDeLista } from "./editor";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Listas de precios" };

/**
 * Las listas de precios y su porcentaje sobre la general.
 *
 * Es el pedido de la clienta: "agregar precio constructora, y manejo global de
 * precios especiales por porcentaje ajustable". Una lista derivada vale
 * "general ± N %" en todo el catálogo de una vez; el precio propio cargado a
 * mano para un producto la pisa, que es la excepción puntual.
 */
export default async function ListasDePreciosPage() {
  await requireStaffRole("admin");

  const [listas, escalas, categorias] = await Promise.all([
    listarListasDePrecios(),
    (async () => datos(await (await api()).GET("/api/v1/admin/precios/escalas")))(),
    listarCategoriasAdmin(),
  ]);
  const filas = listas
    .filter((l) => l.active)
    .sort((a, b) => a.createdAt.getTime() - b.createdAt.getTime())
    .map((l) => ({
      id: l.id,
      nombre: l.name,
      isDefault: l.isDefault,
      porcentaje: l.porcentajeSobreGeneral,
      itemsPropios: l.itemsPropios,
    }));

  const general = filas.find((l) => l.isDefault);
  const derivables = filas.filter((l) => !l.isDefault);

  return (
    <div className="space-y-6">
      <Link
        href="/admin/precios"
        className="inline-flex min-h-11 items-center gap-2 text-base font-medium text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="h-5 w-5" />
        Volver a precios
      </Link>

      <EncabezadoPanel
        titulo="Listas de precios"
      />

      {/* Cada producto resuelve su precio en este orden: el precio propio de la
          lista si está cargado, si no la general ± el porcentaje de acá, y sin
          porcentaje, la general tal cual. Cambiar el porcentaje impacta en todo
          el catálogo de esa lista al instante. */}

      {general && (
        <section className="tarjeta-hundida p-5">
          <p className="text-base font-semibold">{general.nombre}</p>
          <p className="text-sm text-muted-foreground">
            Base de los porcentajes
          </p>
        </section>
      )}

      {derivables.map((lista) => (
        <section key={lista.id} className="tarjeta space-y-4 p-5">
          <EditorDeLista
            lista={{
              id: lista.id,
              nombre: lista.nombre,
              porcentaje: lista.porcentaje,
              itemsPropios: lista.itemsPropios,
            }}
          />
          <EscalasDeLista
            listaId={lista.id}
            escalas={escalas.filter((e) => e.listaId === lista.id)}
            categorias={categorias.map((c) => ({ id: c.id, nombre: c.name }))}
          />
        </section>
      ))}
    </div>
  );
}
