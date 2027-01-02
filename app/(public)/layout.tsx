import { ContarVisita } from "@/components/sitio/contar-visita";
import { SaltarAlContenido } from "@/components/saltar-al-contenido";
import { FocoAlNavegar } from "@/components/sitio/foco-al-navegar";
import { enlaceWhatsapp } from "@/lib/whatsapp/enlace";
import { Navbar } from "@/components/navbar";
import { Footer } from "@/components/footer";
import { WhatsAppButton } from "@/components/whatsapp-button";
import { PanelDelAsistente } from "@/components/asistente/panel";
import { ScrollToTop } from "@/components/scroll-to-top";
import { CarritoProvider } from "@/lib/carrito-context";
import { EstadoProvider } from "@/lib/estado-context";
import { ajustesDelSitio, cierresParaAvisar } from "@/lib/dal/contenido";
import { AvisoDeCierre } from "@/components/sitio/aviso-de-cierre";
import { bannersDe } from "@/lib/dal/banners";
import { AvisoModal } from "@/components/aviso-modal";
import { listarSucursalesPublicas } from "@/lib/dal/envios";
import { listarCategorias } from "@/lib/dal/catalog";
import { DatosEstructurados } from "@/components/datos-estructurados";
import { organizacionJsonLd, sitioWebJsonLd } from "@/lib/seo";
import { degradar } from "@/lib/degradar";
import { estadoDelVisitante } from "@/lib/dal/visitante";
import { textos } from "@/lib/sitio/textos";
import { textosDe } from "@/lib/sitio/textos-de";
import { MENU } from "@/lib/sitio/editables/general";
import { AVISOS } from "@/lib/sitio/editables/avisos";
import { PAGINA_ASISTENTE } from "@/lib/sitio/editables/asistente";
import { leerTienda } from "@/lib/tienda";
import { fichaTecnicaPublicada } from "@/lib/reglas";
import { TiendaProvider } from "@/lib/tienda-context";
import { leerCuponDeSalida } from "@/lib/cupon-de-salida";
import { CuponDeSalidaEnElSitio } from "@/components/sitio/cupon-de-salida";
import { EditarEstaPagina } from "@/components/sitio/editar-esta-pagina";
import { Suspense } from "react";

export default async function PublicLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  // **Este layout no espera ni la sesión ni el presupuesto, y es a propósito.**
  //
  // Esperarlos significaría leer cookies antes de dibujar nada, y entonces la
  // página entera dependería de quién mira: no se podría armar de antemano,
  // ni siquiera "Quiénes somos", igual para cualquiera, nada más que porque el
  // menú de arriba tenía que decir un nombre.
  //
  // Lo que se hace es **pedirlo sin esperarlo**: `estadoDelVisitante()` sale
  // como promesa hacia `EstadoProvider`, y solo el saludo y el contador la
  // esperan, cada uno detrás de su `<Suspense>`. Con Cache Components eso
  // llega en la misma respuesta, por streaming; antes lo completaba el
  // navegador después de cargar, y se veía el cambio. Lo que se espera acá es
  // lo que es igual para todo el mundo, cacheado entre visitas: los datos del
  // negocio, las sucursales y el número de WhatsApp.
  //
  // Todo va envuelto en `degradar`: un error acá adentro no lo agarra el
  // `error.tsx` de esta carpeta —sube hasta el global y reemplaza el documento
  // entero—, así que el teléfono de la barra no puede tener el poder de dejar
  // el sitio sin marca ni navegación.
  const [ajustes, sucursales, whatsapp, avisos, categorias, tx, cierres] = await Promise.all([
    degradar("los ajustes del sitio", ajustesDelSitio, {}),
    degradar("las sucursales", listarSucursalesPublicas, []),
    degradar("el enlace de WhatsApp", () => enlaceWhatsapp(), ""),
    // Si los avisos fallan, el sitio se sirve sin ellos: una promoción no
    // puede voltear el encabezado de todas las páginas.
    degradar("los avisos", () => bannersDe("franja"), []),
    // Cuántos productos tiene cada rubro, para que el menú lo diga. Es la
    // misma consulta cacheada que usa el catálogo: no agrega un viaje a la
    // base por visita.
    degradar("las categorías", listarCategorias, []),
    // Los textos del menú, el pie y los avisos que la clienta cambió. Si la
    // API no contesta, `textos()` ya sale con los de siempre.
    textos(),
    // Vacaciones y feriados (00752): la franja de arriba de todo.
    degradar("los cierres del local", cierresParaAvisar, []),
  ]);
  const textosDelMenu = textosDe(tx, MENU);
  const textosDeLosAvisos = textosDe(tx, AVISOS);

  // El teléfono y el horario de la barra superior salen de la primera sucursal
  // publicada —Casa Central por orden— y no de una constante. Es la misma
  // fuente que usa el pie y la página de contacto; tenerlos escritos a mano era
  // cómo el sitio seguía mostrando un teléfono ya corregido en el panel.
  const principal = sucursales[0] ?? null;

  // Si los ajustes no se pudieron leer, `degradar` devuelve {} y la tienda
  // queda encendida: los precios igual los controla la API, que no los manda
  // con la tienda apagada. Lo peor que pasa es un botón que no anda.
  const laTienda = leerTienda(ajustes);
  // El aviso «No te vayas» (00520): sin ajustes queda apagado, no con el
  // descuento del pedido. Un descuento lo ofrece la maderera, no el sitio.
  const cupon = leerCuponDeSalida(ajustes);

  // La organización va en todas las páginas y no solo en la portada: las
  // ofertas de cada producto y las fichas de cada sucursal apuntan a este nodo
  // por `@id`, y una referencia a un nodo que no está en la página es una
  // advertencia en Search Console.
  const marcado = [
    organizacionJsonLd({
      nombre: tx.t("negocio.nombre"),
      descripcion: tx.t("negocio.ficha.parrafo"),
      telefono: ajustes.whatsapp_principal ? `+${ajustes.whatsapp_principal}` : null,
      email: tx.t("negocio.email"),
      // Las cuentas reales (ver `lib/empresa.ts`, de donde salen sus valores
      // de siempre). Las de antes eran del prototipo y le decían a Google que
      // la maderera era otra cuenta.
      redes: [tx.t("negocio.facebook.enlace"), tx.t("negocio.instagram.enlace")],
      sucursales: sucursales.map((s) => s.slug),
    }),
    sitioWebJsonLd(tx.t("negocio.nombre")),
  ];

  return (
    <EstadoProvider estado={estadoDelVisitante()}>
    <TiendaProvider tienda={laTienda}>
    <CarritoProvider>
      <SaltarAlContenido />
      <DatosEstructurados datos={marcado} />
      {/* El aviso de promoción, como diálogo y no como franja: una línea
          arriba de todo se lee como parte del marco de la página y nadie la
          mira. Se muestra uno solo aunque haya varios cargados, y una sola vez
          por visita. Ver `components/aviso-modal.tsx`. */}
      {avisos[0] && (
        <AvisoModal
          banner={avisos[0]}
          clave={`${avisos[0].id}-${avisos[0].actualizado.getTime()}`}
          textos={textosDeLosAvisos}
        />
      )}
      <AvisoDeCierre
        cierres={cierres}
        plantillas={{
          durante: tx.t("avisos.cierre.durante"),
          antes: tx.t("avisos.cierre.antes"),
          unDia: tx.t("avisos.cierre.un-dia"),
          reducido: tx.t("avisos.cierre.reducido"),
          reducidoVarios: tx.t("avisos.cierre.reducido-varios"),
        }}
      />
      <Navbar
        telefono={principal?.telefono}
        horario={principal?.horario}
        whatsapp={whatsapp || null}
        documentacion={fichaTecnicaPublicada(ajustes)}
        textos={textosDelMenu}
        nombreDelAsistente={tx.t("asistente.titulo")}
        imagenMoldava={tx.imagen("menu.rubro.moldava.imagen")}
        rubros={Object.fromEntries(
          categorias.map((c) => [
            c.slug,
            { cantidad: c.productCount, imagen: c.image ?? null },
          ]),
        )}
      />
      <main id="contenido" className="flex-1">
        {children}
      </main>
      <Footer />
      <ScrollToTop />
      {/* Lee la ruta y la búsqueda: va detrás de su `<Suspense>`. */}
      <Suspense fallback={null}>
        <FocoAlNavegar />
      </Suspense>
      {/* Las visitas, contadas sin rastrear a nadie (casos, 64), y de qué
          link vino quien entra (63). Sale después de cargar. */}
      {/* Lee la ruta (usePathname): sin su `<Suspense>`, las páginas que se
          arman al pedirlas (/corte/c/[token]) no se podían prerenderizar. */}
      <Suspense fallback={null}>
        <ContarVisita />
      </Suspense>
      {/* Sin `<Suspense>`: ninguno de los dos espera nada. Lo tenían, y un
          límite que se resuelve en el build y pesa más de 500 bytes le roba
          a React el número de segmento que después reusa lo que se arma por
          pedido —ver `EnlaceDeSeccion` en `components/navbar.tsx`—. */}
      {/* El flotante y el cupón, en su región: un lector de pantalla los
          encuentra en la lista de regiones en vez de sueltos al final. */}
      <aside aria-label={tx.t("avisos.flotante.etiqueta")}>
      <WhatsAppButton
        enlace={`${whatsapp}?text=${encodeURIComponent(tx.t("avisos.flotante.mensaje"))}`}
        etiqueta={tx.t("avisos.flotante.etiqueta")}
        descripcion={tx.t("avisos.flotante.descripcion")}
      />
      {/* «No te vayas»: salta cuando la persona está por irse y deja una
          píldora al lado del flotante mientras el beneficio corre. Sin
          número de WhatsApp no tiene a dónde llevar. */}
      {whatsapp && <CuponDeSalidaEnElSitio cupon={cupon} whatsapp={whatsapp} textos={textosDeLosAvisos} />}
      </aside>

      {/* El asistente ya no flota (hallazgo 27): cerrado no dibuja nada y lo
          abren el buscador del catálogo, el menú del celular y la página de
          «no existe» (`lib/asistente/abrir.ts`). Vive acá, una sola vez, para
          que la conversación siga si se abre desde otro lado. */}
      {/* «Editar esta página», solo para quien edita el contenido. Espera la
          sesión en su propio límite, como el saludo del menú: las páginas se
          siguen armando iguales para todos. */}
      <Suspense fallback={null}>
        <EditarEstaPagina />
      </Suspense>

      <PanelDelAsistente
        enlaceWhatsapp={`${whatsapp}?text=${encodeURIComponent(tx.t("avisos.asistente.mensaje"))}`}
        textos={textosDe(tx, PAGINA_ASISTENTE)}
      />
    </CarritoProvider>
    </TiendaProvider>
    </EstadoProvider>
  );
}
