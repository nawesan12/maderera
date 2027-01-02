import type { NextConfig } from "next";
import { redireccionesParaNext } from "./lib/sitio-viejo";
import { sitioIndexable } from "./lib/seo";

/*
 * Un identificador que cambia con cada build.
 *
 * Lo usa el ayudante del mostrador: se registra como `/sw.js?v=<esto>`, y sin
 * eso el archivo nunca cambia byte a byte, no se reinstala nunca y el punto de
 * venta se queda con el shell del día que se instaló.
 *
 * Sale del commit: en el servidor propio lo pasa `scripts/desplegar.sh` como
 * `GIT_SHA` —adentro del build de Docker no hay `.git` del que leerlo—, y en
 * Vercel lo pone la plataforma. En local, de la hora del build.
 *
 * En `next dev`, fijo: cada vez que se vuelve a leer esta configuración la
 * hora es otra, y con ella `NEXT_PUBLIC_BUILD_ID`, que va adentro del código
 * del navegador. En desarrollo no hay nada que reinstalar (mes 23, la
 * instancia que recargaba la página sola).
 */
const idDeBuild =
  (process.env.GIT_SHA || process.env.VERCEL_GIT_COMMIT_SHA)?.slice(0, 12) ||
  (process.env.NODE_ENV === "development" ? "dev" : `local-${Date.now()}`);

/*
 * Qué puede cargar el navegador, y de dónde.
 *
 * Lo que cierra: un script inyectado no puede mandar datos a otro servidor
 * (`connect-src 'self'`), ni traer código de afuera, ni meter `<object>`,
 * ni cambiar la base de los enlaces relativos, ni el sitio puede ir adentro
 * del iframe de otro.
 *
 * Lo que no cierra, a propósito:
 * - `'unsafe-inline'` en scripts: Next escribe sus propios scripts en línea.
 *   Sacarlo pide un nonce por pedido, y un nonce vuelve dinámica cada página,
 *   incluido lo público que hoy sale armado de antemano.
 * - Imágenes de cualquier `https:`: las fotos vienen de Unsplash, de Vercel
 *   Blob y de lo que se cargue mañana; una imagen no ejecuta nada.
 * - Sin `form-action`: pagar es una server action que redirige a Mercado
 *   Pago, y sin JavaScript eso es un formulario que termina en otro dominio.
 *   Chrome aplica `form-action` también a esa redirección.
 *
 * Solo en producción: el modo desarrollo de Next necesita `eval`.
 */
const CSP = [
  "default-src 'self'",
  "script-src 'self' 'unsafe-inline'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob: https:",
  "font-src 'self' data:",
  "connect-src 'self'",
  // El mapa de la ficha de cada sucursal y los videos de las crónicas de
  // eventos (solo el dominio sin cookies de YouTube).
  "frame-src 'self' https://www.google.com https://maps.google.com https://www.youtube-nocookie.com",
  "worker-src 'self'",
  "manifest-src 'self'",
  "media-src 'self' blob:",
  "object-src 'none'",
  "base-uri 'self'",
  "frame-ancestors 'self'",
].join("; ");

const nextConfig: NextConfig = {
  /**
   * La versión desplegada (8/12/2026): con ella Next se da cuenta de que una
   * pestaña quedó de antes del despliegue y recarga al navegar, en vez de
   * llamar a acciones que ya no existen («la pantalla no cargó»). La pone
   * `scripts/desplegar.sh` (GIT_SHA); en desarrollo no hay.
   */
  deploymentId: process.env.GIT_SHA || undefined,
  // Sin la cabecera `x-powered-by: Next.js`: no le dice a nadie qué corre.
  poweredByHeader: false,
  // Sin el distintivo del modo desarrollo: tapaba contenido en las capturas
  // de las pruebas a 375 px. Los errores de compilación y de ejecución
  // siguen saliendo igual.
  devIndicators: false,
  cacheComponents: true,
  /**
   * El prefetch de siempre, por enlace.
   *
   * Desde 16.3 Next avisa si no se elige: con `true` prefetchea un solo
   * «esqueleto» por ruta en vez de cada enlace. Se deja en `false` para que la
   * actualización a 16.4 —que trajo el arreglo de las páginas 404, ver
   * `lib/dal/existencia.ts`— no cambie además cómo navega el sitio. Pasar a
   * `true` es una decisión aparte, para probar con el panel y el mostrador.
   */
  partialPrefetching: false,
  /**
   * Lo que puede pesar lo que se manda por una server action.
   *
   * De fábrica es 1 MB, y por server actions pasan los documentos técnicos
   * (el catálogo de Moldava, unos 5 MB), las fotos de producto (el panel dice
   * «hasta 8 MB») y la planilla del importador de ISIS, que con el catálogo
   * entero pasa del mega: todo eso daba 413 sin explicación. 20 MB cubre el
   * tope de cada uno (16 MB el de adjuntos en Go) con margen, y queda abajo de
   * los 25 MB de Caddy. `proxyClientMaxBodySize` es el mismo tope para lo que
   * pasa por `proxy.ts` (todo /admin), que de fábrica corta a 10 MB.
   */
  experimental: {
    serverActions: { bodySizeLimit: "20mb" },
    proxyClientMaxBodySize: "20mb",
    // La validación de navegación instantánea (dev) queda la de fábrica:
    // con «manual-warning» cada ruta tiraba «unstable value Date.now()
    // while prerendering» (ver fa44919c, y otra vez en el mes 23). El globo
    // que tapaba la barra de guardar del alta se apaga en esa página con
    // `instant = false`.
  },
  /**
   * Empaquetado para servidor propio.
   *
   * `standalone` deja en `.next/standalone` un servidor con solo las
   * dependencias que se usan, en vez de arrastrar `node_modules` entero: la
   * imagen de Docker pasa de cientos de megas a unas decenas, y eso es lo que
   * permite reconstruirla y desplegarla en una máquina chica sin que tarde una
   * eternidad.
   *
   * Vercel lo ignora —arma su propio empaquetado—, así que tenerlo acá no
   * cambia nada mientras el proyecto siga ahí.
   */
  output: "standalone",

  generateBuildId: () => idDeBuild,
  env: { NEXT_PUBLIC_BUILD_ID: idDeBuild },

  /**
   * El manual del panel (docs/MANUAL) se lee del disco en tiempo de pedido. Sin esto, el
   * empaquetado no las incluye —nada las importa, así que el rastreo de
   * dependencias no las ve— y `/admin/ayuda` sale vacía en producción.
   */
  outputFileTracingIncludes: {
    "/admin/ayuda": ["./docs/MANUAL/**/*"],
    "/admin/ayuda/[slug]": ["./docs/MANUAL/**/*"],
    "/manual": ["./docs/MANUAL/**/*"],
  },
  /**
   * El ayudante del mostrador no se cachea nunca.
   *
   * Si el navegador guarda `/sw.js`, una corrección puede tardar días en
   * llegar a la máquina del local: el worker viejo sigue sirviendo el shell
   * viejo y no hay forma de forzarlo desde afuera. `Service-Worker-Allowed`
   * es lo que le permite controlar todo el sitio aunque el archivo esté en la
   * raíz de `public`.
   */
  /**
   * Redirecciones de rutas que dejaron de existir.
   *
   * **El blog** salió del sitio el 7/9/2026, por pedido de la clienta. Las seis
   * notas estaban en el sitemap y pueden estar indexadas, además de compartidas
   * por WhatsApp. Un 404 pierde ese tráfico y deja un enlace roto en cualquier
   * lado donde alguien lo haya pegado; un 301 lo manda a la portada, que es lo
   * más cerca que quedó de lo que la persona buscaba.
   *
   * **El carrito** dejó de llamarse «presupuesto» y «checkout»: eran dos
   * nombres para el mismo paso y ninguno de los dos es el que usa la gente —la
   * barra de arriba siempre dijo «Carrito»—. Las dos rutas viejas están
   * indexadas y, sobre todo, pegadas en conversaciones de WhatsApp, así que van
   * por 308 a las nuevas en vez de romperse.
   */
  async redirects() {
    return [
      { source: "/blog", destination: "/", permanent: true },
      { source: "/blog/:slug", destination: "/", permanent: true },
      { source: "/presupuesto", destination: "/carrito", permanent: true },
      // Las calculadoras salieron el 9/11/2026: el corte a medida queda solo.
      { source: "/calculadora", destination: "/corte", permanent: true },
      {
        source: "/checkout",
        destination: "/carrito/confirmar",
        permanent: true,
      },

      /*
       * **El sitio viejo** (`mjbj.ar`, un WordPress). Caddy ya manda cada
       * dirección vieja a su destino de un salto cuando el pedido entra por
       * `mjbj.ar`; estas reglas son la red para la que llegue directo a este
       * dominio. La lista y sus motivos, en `lib/sitio-viejo.ts`.
       */
      ...redireccionesParaNext(),

      // El buscador de WordPress (`/?s=fenolico`) al del catálogo. No va en
      // Caddy porque la palabra buscada tiene que viajar bien escapada, y eso
      // lo resuelve Next.
      {
        source: "/",
        has: [{ type: "query", key: "s", value: "(?<busqueda>.+)" }],
        destination: "/catalogo?buscar=:busqueda",
        permanent: true,
      },
    ];
  },

  /**
   * Los archivos subidos que no están en `public/`.
   *
   * En el servidor propio viven en un volumen (`CARPETA_SUBIDAS`). Al navegador
   * se los da Caddy, pero `next/image` se los pide a la propia aplicación y
   * por adentro, sin pasar por Caddy; ver `app/api/subidas/[archivo]/route.ts`.
   *
   * Va en `afterFiles`: un archivo que sí está en `public/subidas` —el caso de
   * desarrollo— lo sigue sirviendo Next como siempre, y la ruta solo atiende
   * lo que no encontró.
   */
  async rewrites() {
    return {
      /*
       * La API de Go (backend/, docs/go/PLAN.md). En el servidor Caddy manda
       * /api/v1 derecho a Go y esto no se usa; en desarrollo, sin Caddy, es lo
       * que hace que el navegador llegue a la API por el mismo origen (con la
       * misma cookie).
       */
      beforeFiles: [
        { source: "/api/v1/:ruta*", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/v1/:ruta*` },
        // El tiempo real del panel también es de Go (backend/internal/vivo).
        { source: "/api/vivo", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/vivo` },
        // Las rutas de siempre del agente del taller y la lista/PTX del panel,
        // ahora de Go (backend/internal/cortes); el PDF y la hoja siguen en Next.
        { source: "/api/cortes/pendientes", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/cortes/pendientes` },
        { source: "/api/cortes/:id/lista", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/cortes/:id/lista` },
        { source: "/api/cortes/:id/ptx", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/cortes/:id/ptx` },
        // Los errores de hidratación del navegador los anota Go.
        { source: "/api/diagnostico", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/diagnostico` },
        // WhatsApp también: el webhook de Meta, los adjuntos y el envío de archivos.
        { source: "/api/whatsapp/:ruta*", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/whatsapp/:ruta*` },
        // La baja con un clic de las campañas (RFC 8058), de Go (backend/internal/campanas).
        { source: "/api/baja", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/baja` },
        // La copia local del mostrador (backend/internal/mostrador): las rutas de
        // siempre, con su forma de siempre. /config y /ventas siguen en Next.
        { source: "/api/mostrador/latido", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/mostrador/latido` },
        { source: "/api/mostrador/catalogo", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/mostrador/catalogo` },
        { source: "/api/mostrador/clientes", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/mostrador/clientes` },
        { source: "/api/mostrador/caja/:ruta*", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/mostrador/caja/:ruta*` },
        // El webhook de Mercado Pago (backend/internal/pagos, tanda 6), en su dirección de siempre.
        { source: "/api/pagos/webhook", destination: `${process.env.API_URL ?? "http://127.0.0.1:8080"}/api/pagos/webhook` },
      ],
      /*
       * En `afterFiles` y no en `fallback` (22/12/2026): el comodín
       * `app/(public)/[...resto]` atrapaba `/subidas/…` antes del fallback, y
       * toda foto subida desde el panel salía rota en `next/image` (el banner,
       * la categoría). `afterFiles` corre después de `public/` —en desarrollo
       * lo sigue sirviendo Next— y antes de las rutas dinámicas.
       */
      afterFiles: [
        { source: "/subidas/:archivo", destination: "/api/subidas/:archivo" },
      ],
      fallback: [],
    };
  },

  async headers() {
    return [
      {
        source: "/sw.js",
        headers: [
          { key: "Cache-Control", value: "no-cache, no-store, must-revalidate" },
          { key: "Content-Type", value: "application/javascript; charset=utf-8" },
          { key: "Service-Worker-Allowed", value: "/" },
        ],
      },

      /*
       * **El catálogo y la consulta de stock ya no llevan cabeceras de caché
       * pública, y no deben volver a llevarlas.**
       *
       * Las tuvieron mientras el sitio vivió en Vercel: el HTML era el mismo
       * para todo el mundo —el precio del profesional lo corregía el
       * navegador— y la red lo guardaba cinco minutos. Desde Cache Components
       * la respuesta trae, en el mismo HTML, el precio y el saludo de quien
       * mira (`components/product-card.tsx`): una red que la guardara le
       * serviría a cualquiera el precio de un profesional. Next ya le pone a
       * estas respuestas `private, no-store`, y nada de acá tiene que pisarlo.
       *
       * Tampoco hace falta: sin CDN delante, el catálogo y el stock se arman en
       * cada pedido —que es lo que la propuesta promete, el stock real— y lo
       * que lo hace barato está abajo: las consultas salen de `unstable_cache`
       * con etiqueta (`lib/cache-publico.ts`), así que armar la página no
       * vuelve a la base.
       */

      /*
       * Las cabeceras de seguridad, para todo el sitio.
       *
       * No había ninguna. Son cuatro líneas que no cambian nada de lo que se
       * ve y cierran las cosas de siempre:
       *
       * - `X-Content-Type-Options`: que el navegador no adivine el tipo de un
       *   archivo. Acá se suben comprobantes y fotos, y adivinar es cómo una
       *   imagen termina ejecutándose como script.
       * - `Referrer-Policy`: al salir del sitio se manda el dominio, no la
       *   dirección completa. Un enlace desde `/pedido/1234?token=…` no tiene
       *   por qué contarle a nadie el token.
       * - `X-Frame-Options`: que nadie meta el panel adentro de un iframe suyo
       *   para hacer clickjacking.
       * - `Permissions-Policy`: el sitio no usa cámara, micrófono ni ubicación;
       *   decirlo explícitamente es que tampoco los pueda pedir un script que
       *   entre por donde sea.
       * - `Strict-Transport-Security`: que el navegador no vuelva a intentar por
       *   `http://`. Vercel la ponía sola en sus dominios; en el servidor propio
       *   nadie la pone si no está acá. Va sin `includeSubDomains` a propósito:
       *   no sabemos qué otros subdominios tiene el dominio de la empresa —un
       *   correo, un sistema viejo— y esa opción los obligaría a todos a HTTPS
       *   por dos años. En `http://localhost` el navegador la ignora.
       *
       * **Viven solo acá**, también en el servidor propio: Caddy no agrega
       * ninguna. Tenerlas en dos lados es la forma de que un día digan cosas
       * distintas y nadie sepa cuál gana.
       */
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
          {
            key: "Permissions-Policy",
            value: "camera=(), microphone=(), geolocation=(), payment=()",
          },
          { key: "Strict-Transport-Security", value: "max-age=63072000" },
          ...(process.env.NODE_ENV === "production"
            ? [{ key: "Content-Security-Policy", value: CSP }]
            : []),
        ],
      },
      /*
       * La cámara, solo en el mostrador y el inventario, y para el propio sitio: escanear el
       * código de barras con el teléfono (casos de la cuarta tanda, 76). Con
       * la misma clave, la regla de después pisa la de arriba.
       */
      ...["/mostrador", "/mostrador/:path*", "/admin/stock/inventario/:path*"].map((source) => ({
        source,
        headers: [{ key: "Permissions-Policy", value: "camera=(self), microphone=(), geolocation=(), payment=()" }],
      })),

      /*
       * **Fuera de producción, nada se indexa: tampoco las imágenes ni el
       * feed.** `robots.txt` prohíbe rastrear y cada página lleva `noindex`,
       * pero un PNG o un XML no tienen dónde llevar una etiqueta: la cabecera
       * es lo único que los alcanza. Se decide en el build, como `robots.txt`
       * (ver `sitioIndexable()`).
       */
      ...(sitioIndexable()
        ? []
        : [
            {
              source: "/:path*",
              headers: [{ key: "X-Robots-Tag", value: "noindex, nofollow" }],
            },
          ]),
    ];
  },
  images: {
    /**
     * Cada ancho y cada calidad distintos son **una transformación aparte**, y
     * la plataforma las cobra por unidad. Con los valores de fábrica —ocho
     * anchos de pantalla, siete de bloque— una sola foto de producto puede
     * generar quince archivos, y el catálogo tiene una foto por producto.
     *
     * Acá se recorta a los anchos que este diseño realmente pide: la grilla del
     * catálogo es de cuatro columnas en escritorio y de una en teléfono, así
     * que entre 640 y 1920 está todo cubierto. `imageSizes` queda con los tres
     * tamaños que usan los avatares y las miniaturas.
     *
     * `minimumCacheTTL` sube de cuatro horas a treinta días: las URLs de las
     * fotos son inmutables —las subidas llevan nombre único y las de muestra
     * no cambian—, así que revalidar seguido no descubre nada
     * nuevo y vuelve a pagar la transformación.
     */
    deviceSizes: [640, 828, 1200, 1920],
    /*
     * AVIF primero y WebP para el navegador que no lo lee (2/1/2027): el
     * banner de la portada en el teléfono pesa alrededor de un tercio menos
     * a la misma calidad, que con red floja es lo que tarda en verse. Cuesta
     * codificarla la primera vez; después sale de la caché de 30 días.
     */
    formats: ["image/avif", "image/webp"],
    imageSizes: [96, 256, 384],
    // 60 para las fotos de fondo de los encabezados (van bajo un velo y
    // eran lo más pesado de la página en el teléfono); 75 para el resto.
    qualities: [60, 75],
    minimumCacheTTL: 2592000,
    /*
     * Ninguna foto se sirve desde otro servidor (31/10/2026). Las de muestra,
     * que eran de Unsplash, están en `public/fotos/`; lo que se sube desde el
     * panel va a `/subidas/`, y lo que quedó en Vercel Blob ya se mudó. Que la
     * lista esté vacía es lo que impide que vuelva a aparecer una dependencia
     * de afuera: `next/image` rechaza cualquier host que no esté acá.
     */
    remotePatterns: [],
  },
};

export default nextConfig;
