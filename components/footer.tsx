import Link from "next/link";
import { telefonoParaMarcar, horarioParaLeer } from "@/lib/formato";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { anioEnCurso } from "@/lib/reloj";
import { Phone, Mail, MapPin, Clock } from "lucide-react";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { Separator } from "@/components/ui/separator";
import { textos } from "@/lib/sitio/textos";
import { NAVEGACION_DEL_PIE, PRODUCTOS_DEL_PIE } from "@/lib/sitio/editables/general";
import { ConSaltos } from "@/components/sitio/con-saltos";
import { tienda } from "@/lib/dal/contenido";
import { Marca } from "@/components/marca";

/**
 * El pie repite los datos de contacto, y por eso los lee de la base.
 *
 * Estaban escritos acá adentro: la dirección del aserradero decía "Canosa
 * N°61" y la página de sucursales "Canosa 61". Dos textos distintos para el
 * mismo local no es un detalle de estilo —Google los compara para decidir si
 * confía en la ficha del negocio— y además significa que cambiar un teléfono
 * exige buscarlo en cuatro archivos.
 *
 * El resto —el lema, los títulos, cada enlace de las listas y la última
 * línea— se edita desde el panel («Pie de página»).
 */
export async function Footer() {
  const [whatsapp, sucursales, anio, laTienda, tx] = await Promise.all([
    enlaceWhatsapp(),
    listarSucursalesPublicas(),
    anioEnCurso(),
    tienda(),
    textos(),
  ]);
  const principal = sucursales[0];
  // Cada enlace con su texto y su dirección; los apagados desde el panel no van.
  const lista = (grupo: string, ids: readonly string[]) =>
    ids
      .filter((id) => tx.muestra(`pie.${grupo}.${id}.mostrar`))
      .map((id) => ({ id, texto: tx.t(`pie.${grupo}.${id}`), enlace: tx.t(`pie.${grupo}.${id}.enlace`) }));
  const productos = lista("productos", PRODUCTOS_DEL_PIE.map((l) => l.id));
  // «Pedir Presupuesto» lleva al carrito: sin tienda, no hay.
  const navegacion = lista(
    "navegacion",
    NAVEGACION_DEL_PIE.map((l) => l.id)
      .filter((id) => id !== "presupuesto" || laTienda.activa)
      // Moldava ya está en «Productos»: dos veces en el mismo pie confundía.
      .filter((id) => id !== "moldava" || !productos.some((l) => l.enlace === "/moldava")),
  );
  return (
    <footer className="bg-oscuro-marca text-white/70">
      <div className="contenedor pb-7 pt-[58px]">
        <div className="grid grid-cols-1 gap-[38px] md:grid-cols-2 lg:grid-cols-[1.3fr_1fr_1fr_1.2fr]">
          {/* Brand */}
          <div>
            <Marca tamano="pie" tono="oscuro" />
            <p className="mt-4 text-sm leading-relaxed">
              <ConSaltos texto={tx.t("pie.lema.parrafo")} />
            </p>
            <div className="mt-4 flex gap-[9px]">
              <a href={tx.t("negocio.facebook.enlace")} aria-label="Facebook de Maderera Juan B. Justo" target="_blank" rel="noopener noreferrer" className="flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white transition-colors hover:bg-brand-orange">
                <svg className="h-4 w-4" fill="currentColor" viewBox="0 0 24 24"><path d="M18 2h-3a5 5 0 00-5 5v3H7v4h3v8h4v-8h3l1-4h-4V7a1 1 0 011-1h3z"/></svg>
              </a>
              <a href={tx.t("negocio.instagram.enlace")} aria-label="Instagram de Maderera Juan B. Justo" target="_blank" rel="noopener noreferrer" className="flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white transition-colors hover:bg-brand-orange">
                <svg className="h-4 w-4" fill="currentColor" viewBox="0 0 24 24"><path d="M12 2.163c3.204 0 3.584.012 4.85.07 3.252.148 4.771 1.691 4.919 4.919.058 1.265.069 1.645.069 4.849 0 3.205-.012 3.584-.069 4.849-.149 3.225-1.664 4.771-4.919 4.919-1.266.058-1.644.07-4.85.07-3.204 0-3.584-.012-4.849-.07-3.26-.149-4.771-1.699-4.919-4.92-.058-1.265-.07-1.644-.07-4.849 0-3.204.013-3.583.07-4.849.149-3.227 1.664-4.771 4.919-4.919 1.266-.057 1.645-.069 4.849-.069zm0-2.163c-3.259 0-3.667.014-4.947.072-4.358.2-6.78 2.618-6.98 6.98-.059 1.281-.073 1.689-.073 4.948 0 3.259.014 3.668.072 4.948.2 4.358 2.618 6.78 6.98 6.98 1.281.058 1.689.072 4.948.072 3.259 0 3.668-.014 4.948-.072 4.354-.2 6.782-2.618 6.979-6.98.059-1.28.073-1.689.073-4.948 0-3.259-.014-3.667-.072-4.947-.196-4.354-2.617-6.78-6.979-6.98-1.281-.059-1.69-.073-4.949-.073zm0 5.838c-3.403 0-6.162 2.759-6.162 6.162s2.759 6.163 6.162 6.163 6.162-2.759 6.162-6.163c0-3.403-2.759-6.162-6.162-6.162zm0 10.162c-2.209 0-4-1.79-4-4 0-2.209 1.791-4 4-4s4 1.791 4 4c0 2.21-1.791 4-4 4zm6.406-11.845c-.796 0-1.441.645-1.441 1.44s.645 1.44 1.441 1.44c.795 0 1.439-.645 1.439-1.44s-.644-1.44-1.439-1.44z"/></svg>
              </a>
              <a href={whatsapp} aria-label="WhatsApp de Maderera Juan B. Justo" target="_blank" rel="noopener noreferrer" className="flex h-11 w-11 items-center justify-center rounded-full bg-white/10 text-white transition-colors hover:bg-whatsapp-boton">
                <svg className="h-4 w-4" fill="currentColor" viewBox="0 0 24 24"><path d="M17.472 14.382c-.297-.149-1.758-.867-2.03-.967-.273-.099-.471-.148-.67.15-.197.297-.767.966-.94 1.164-.173.199-.347.223-.644.075-.297-.15-1.255-.463-2.39-1.475-.883-.788-1.48-1.761-1.653-2.059-.173-.297-.018-.458.13-.606.134-.133.298-.347.446-.52.149-.174.198-.298.298-.497.099-.198.05-.371-.025-.52-.075-.149-.669-1.612-.916-2.207-.242-.579-.487-.5-.669-.51-.173-.008-.371-.01-.57-.01-.198 0-.52.074-.792.372-.272.297-1.04 1.016-1.04 2.479 0 1.462 1.065 2.875 1.213 3.074.149.198 2.096 3.2 5.077 4.487.709.306 1.262.489 1.694.625.712.227 1.36.195 1.871.118.571-.085 1.758-.719 2.006-1.413.248-.694.248-1.289.173-1.413-.074-.124-.272-.198-.57-.347m-5.421 7.403h-.004a9.87 9.87 0 01-5.031-1.378l-.361-.214-3.741.982.998-3.648-.235-.374a9.86 9.86 0 01-1.51-5.26c.001-5.45 4.436-9.884 9.888-9.884 2.64 0 5.122 1.03 6.988 2.898a9.825 9.825 0 012.893 6.994c-.003 5.45-4.437 9.884-9.885 9.884m8.413-18.297A11.815 11.815 0 0012.05 0C5.495 0 .16 5.335.157 11.892c0 2.096.547 4.142 1.588 5.945L.057 24l6.305-1.654a11.882 11.882 0 005.683 1.448h.005c6.554 0 11.89-5.335 11.893-11.893a11.821 11.821 0 00-3.48-8.413z"/></svg>
              </a>
            </div>
          </div>

          {/* Products */}
          <div>
            <h2 className="mb-3.5 text-[15px] font-semibold text-white">{tx.t("pie.productos.titulo")}</h2>
            <ul className="flex flex-col text-[15px] md:gap-[9px] md:text-sm">
              {productos.map((l) => (
                <li key={l.id}>
                  <Link href={l.enlace} className="inline-flex min-h-11 items-center transition-colors hover:text-brand-orange-light md:min-h-0">
                    {l.texto}
                  </Link>
                </li>
              ))}
            </ul>
          </div>

          {/* Navigation */}
          <div>
            <h2 className="mb-3.5 text-[15px] font-semibold text-white">{tx.t("pie.navegacion.titulo")}</h2>
            <ul className="flex flex-col text-[15px] md:gap-[9px] md:text-sm">
              {navegacion.map((l) => (
                <li key={l.id}>
                  <Link href={l.enlace} className="inline-flex min-h-11 items-center transition-colors hover:text-brand-orange-light md:min-h-0">
                    {l.texto}
                  </Link>
                </li>
              ))}
            </ul>
          </div>

          {/* Contact */}
          <div>
            <h2 className="mb-3.5 text-[15px] font-semibold text-white">{tx.t("pie.contacto.titulo")}</h2>
            <ul className="flex flex-col gap-3 text-sm">
              {sucursales.map((sucursal) => (
                <li key={sucursal.id} className="flex items-start gap-2">
                  <MapPin className="mt-0.5 h-4 w-4 shrink-0 text-brand-orange" />
                  <div>
                    {/* Cada sucursal enlaza a su ficha: es la página que
                        Google une con el Perfil de Empresa de ese local. */}
                    <Link
                      href={`/sucursales/${sucursal.slug}`}
                      className="inline-flex min-h-11 items-center font-semibold text-white hover:text-brand-orange-light md:min-h-0"
                    >
                      {sucursal.nombre}
                    </Link>
                    <p>{sucursal.direccion}</p>
                  </div>
                </li>
              ))}
              {principal?.telefono && (
                <li className="flex items-center gap-2">
                  <Phone className="h-4 w-4 shrink-0 text-brand-orange" />
                  <a
                    href={`tel:${telefonoParaMarcar(principal.telefono)}`}
                    className="tabular inline-flex min-h-11 items-center hover:text-white md:min-h-0"
                  >
                    {principal.telefono}
                  </a>
                </li>
              )}
              {principal?.email && (
                <li className="flex items-center gap-2">
                  <Mail className="h-4 w-4 shrink-0 text-brand-orange" />
                  <a href={`mailto:${principal.email}`} className="inline-flex min-h-11 items-center hover:text-white md:min-h-0">
                    {principal.email}
                  </a>
                </li>
              )}
              {principal?.horario && (
                <li className="flex items-center gap-2">
                  <Clock className="h-4 w-4 shrink-0 text-brand-orange" />
                  {horarioParaLeer(principal.horario)}
                </li>
              )}
            </ul>
          </div>
        </div>

        <Separator className="mb-5 mt-[34px] bg-white/10" />

        <div className="flex flex-wrap items-center justify-between gap-3.5 text-[13px] text-white/50">
          <p>{tx.con("pie.copyright", { anio })}</p>
          {/* Obligación de la Ley 27.743, no un eslogan: el pie es el lugar donde
              se declara una vez para todo el sitio. */}
          {/* La leyenda de la Ley 27.743 acompaña precios: sin tienda el sitio no
              muestra ninguno. */}
          {laTienda.activa && <p>{tx.t("pie.iva")}</p>}
        </div>
      </div>
    </footer>
  );
}
