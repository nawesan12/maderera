import type { Metadata } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import { TooltipProvider } from "@/components/ui/tooltip";
import { Toaster } from "@/components/ui/sonner";
import { sitioIndexable, urlSitio } from "@/lib/seo";
import { ANIO_FUNDACION } from "@/lib/empresa";
import { anioEnCurso } from "@/lib/reloj";
import { textos } from "@/lib/sitio/textos";
import "./globals.css";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

/*
 * El título, las descripciones y el nombre del negocio los edita la clienta
 * desde el panel («Datos del negocio y sucursales»); sus valores de siempre
 * están en `lib/sitio/editables/general.ts`. Sale de la caché pública de los
 * textos, así que no le agrega un viaje a la API a ninguna página.
 */
export async function generateMetadata(): Promise<Metadata> {
  // El año pasa por `anioEnCurso` (caché de un día): leer el reloj acá es un
  // error del build con Cache Components.
  const [tx, anio] = await Promise.all([textos(), anioEnCurso()]);
  const nombre = tx.t("negocio.nombre");
  const titulo = tx.t("negocio.titulo");
  const anios = anio - ANIO_FUNDACION;
  return {
    title: {
      default: titulo,
      template: `%s | ${nombre}`,
    },
    description: tx.t("negocio.descripcion.parrafo"),
    keywords: [
      "maderera mar del plata",
      "madera mar del plata",
      "maderera juan b justo",
      "placas melamina mar del plata",
      "molduras moldava",
      "tirantes pino",
      "machimbre",
      "fenólicos",
      "construcción en seco",
      "decks mar del plata",
      "presupuesto madera",
    ],
    authors: [{ name: nombre }],
    creator: nombre,
    /*
     * Sale de `urlSitio()` y no de una constante.
     *
     * Estaba fijo en `https://mjbj.ar`, que es el dominio al que el sitio va a
     * mudarse pero que todavía no está publicado. Mientras tanto, todo lo que
     * Next resuelve contra esta base —la tarjeta de vista previa al compartir el
     * enlace por WhatsApp, la URL canónica, la imagen de OpenGraph— apuntaba a un
     * dominio que no contesta. `lib/seo.ts` ya resolvía esto bien para el sitemap
     * y el marcado; acá quedaba la última copia escrita a mano.
     */
    metadataBase: new URL(urlSitio()),
    /*
     * **Sin canónica acá.** Estaba `alternates: { canonical: "/" }`, y Next la
     * hereda en toda página que no declare la suya: `/corte` y `/stock` le
     * decían a Google que eran copias de la portada. Cada página declara la suya
     * con `metadatosDePagina()` (`lib/seo.ts`); la de la portada está en su
     * página.
     */
    openGraph: {
      type: "website",
      locale: "es_AR",
      url: urlSitio(),
      siteName: nombre,
      title: titulo,
      description: tx.con("negocio.compartir.parrafo", { anios }),
      // La imagen la genera `app/opengraph-image.tsx`: Next la resuelve sola y
      // declararla acá a mano la pisaría con el favicon.
    },
    twitter: {
      card: "summary_large_image",
      title: titulo,
      description: tx.con("negocio.compartir-x.parrafo", { anios }),
    },
    // Fuera de producción, `noindex` también en cada página y no solo en
    // `robots.txt`: una vista previa enlazada desde algún lado igual puede
    // terminar en el índice si solo se le prohíbe el rastreo.
    robots: sitioIndexable()
      ? { index: true, follow: true, "max-image-preview": "large" }
      : { index: false, follow: false },
    // Del isotipo en vectores (scripts/marca/iconos.mjs): el círculo de la guía
    // para la pestaña y el cuadrado lleno para el celular, que redondea solo.
    icons: {
      icon: [
        { url: "/icono.svg", type: "image/svg+xml" },
        { url: "/favicon.ico", sizes: "48x48" },
      ],
      apple: "/apple-icon.png",
    },
  };
}

/**
 * Aplica el tema guardado antes del primer pintado.
 *
 * Va como script bloqueante en el `<head>` y no en un efecto de React a
 * propósito: un efecto corre después de que el navegador ya dibujó, así que
 * quien eligió modo oscuro veía un destello blanco en cada navegación. Es la
 * única excepción a "nada de scripts inline", y la paga bien.
 *
 * Sin una elección guardada manda el sistema (comité del 25/11): un teléfono
 * en oscuro que llegaba por primera vez desde WhatsApp veía todo en claro. Y
 * mientras nadie elija, sigue al sistema si cambia (el teléfono que pasa a
 * oscuro a la noche). El interruptor guarda solo la elección explícita.
 */
const APLICAR_TEMA = `try{var d=document.documentElement,m=window.matchMedia("(prefers-color-scheme: dark)"),e=function(){var t=null;try{t=localStorage.getItem("theme")}catch(x){}return t==="dark"||t==="light"?t:null},a=function(){var t=e();d.classList.toggle("dark",t?t==="dark":m.matches)};a();m.addEventListener("change",function(){if(!e())a()})}catch(x){}`;

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="es-AR"
      className={`${geistSans.variable} ${geistMono.variable} h-full antialiased`}
      // El scroll suave es para los «#ancla»: al pasar de pantalla, Next lo
      // apaga y la página nueva no se desliza sola desde abajo.
      data-scroll-behavior="smooth"
      suppressHydrationWarning
    >
      <head>
        <script dangerouslySetInnerHTML={{ __html: APLICAR_TEMA }} />
      </head>
      <body className="min-h-full flex flex-col overflow-x-hidden">
        <TooltipProvider>
          {children}
          <Toaster />
        </TooltipProvider>
      </body>
    </html>
  );
}
