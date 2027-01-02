import type { Metadata } from "next";
import { numeroWhatsapp } from "@/lib/whatsapp/enlace";
import { ProductCard } from "@/components/product-card";
import { complementosDelCarrito } from "@/lib/dal/catalog";
import { vistaDePrecio } from "@/lib/dal/precios-sesion";
import { obtenerCarrito } from "@/lib/dal/carrito";
import { CarritoProvider } from "@/lib/carrito-context";
import { getSession } from "@/lib/dal/session";
import { clienteDeLaSesion } from "@/lib/dal/cuenta";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { estadoProfesional } from "@/lib/dal/profesionales";
import { redirect } from "next/navigation";
import { tienda } from "@/lib/dal/contenido";
import { textos } from "@/lib/sitio/textos";
import { resolver } from "@/lib/sitio/editables/catalogo";
import { CARRITO, PEDIR_PRESUPUESTO } from "@/lib/sitio/editables/carrito";
import { VistaDelCarrito } from "./vista";

export async function generateMetadata(): Promise<Metadata> {
  const tx = await textos();
  return { title: tx.t("carrito.titulo"), description: tx.t("carrito.seo.descripcion.parrafo") };
}

/**
 * El carrito.
 *
 * La pantalla es de cliente —cantidades que suben y bajan al instante—, así que
 * acá solo se resuelve lo que necesita del servidor: las sucursales, los datos
 * de quien está mirando para no hacerle tipear lo que ya sabemos, y si le
 * corresponde la cola express.
 */
export default async function CarritoPage({
  searchParams,
}: {
  searchParams: Promise<{ presupuesto?: string }>;
}) {
  // Sin tienda no hay carrito: los precios no salen de la API y nada se
  // puede agregar. Quien llega por un enlace viejo va al catálogo.
  if (!(await tienda()).activa) redirect("/catalogo");

  const [sucursales, sesion, cliente, profesional, carrito, whatsapp, vista, tx] =
    await Promise.all([
      listarSucursalesPublicas(),
      getSession(),
      clienteDeLaSesion(),
      estadoProfesional(),
      obtenerCarrito(),
      numeroWhatsapp(),
      vistaDePrecio(),
      textos(),
    ]);

  const complementos = await complementosDelCarrito(
    carrito.items
      .map((i) => i.variantId)
      .filter((id): id is string => id !== null),
  );

  return (
    // Esta pantalla sí necesita el carrito entero y resuelto: es lo único que
    // muestra. Es dinámica por eso mismo, así que lo lee del servidor y lo baja
    // por su cuenta, en vez de esperar a que el navegador lo traiga como hace
    // el resto del sitio.
    <CarritoProvider carrito={carrito}>
      <VistaDelCarrito
        presupuestoPedido={(await searchParams).presupuesto?.slice(0, 20)}
        sucursales={sucursales.map((s) => ({ id: s.id, nombre: s.nombre }))}
        cortes={carrito.cortes}
        contacto={{
          nombre: cliente?.nombre ?? sesion?.name,
          email: cliente?.email ?? sesion?.email,
          telefono: cliente?.telefono,
        }}
        esProfesional={profesional.aprobado}
        whatsapp={whatsapp}
        vista={vista}
        textos={resolver(tx.t, CARRITO)}
        textosPedir={resolver(tx.t, PEDIR_PRESUPUESTO)}
      />

      {complementos.length > 0 && tx.muestra("carrito.complementos.mostrar") && (
        <section className="contenedor pb-16">
          <div className="mb-5">
            <h2 className="text-xl font-bold">{tx.t("carrito.complementos")}</h2>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            {complementos.map((p) => (
              <ProductCard key={p.id} product={p} whatsapp={whatsapp} vista={vista} />
            ))}
          </div>
        </section>
      )}
    </CarritoProvider>
  );
}
