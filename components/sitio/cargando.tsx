/**
 * Lo que se ve mientras una página del sitio trae sus datos.
 *
 * Sin esto, al tocar un enlace del menú no pasa nada visible hasta que el
 * servidor termina: la página anterior queda quieta y quien mira no sabe si el
 * toque se registró. En el mostrador con la conexión del local eso es un
 * segundo; desde un celular en la obra, varios.
 *
 * Es la silueta de una página cualquiera —título, bajada y una grilla— y no una
 * ruedita: ocupa el lugar que va a ocupar el contenido, así que al llegar no
 * salta. El encabezado y el pie no están acá porque los dibuja el layout, que
 * no se vuelve a armar en cada navegación.
 *
 * **Va ruta por ruta y no en un `loading.tsx` del grupo `(public)`.** Con Cache
 * Components, un `loading` envuelve la página en `<Suspense>`: el esqueleto se
 * manda primero y con él el código 200. Una ficha de producto o de evento que
 * no existe respondía 200 en lugar de 404 —un «soft 404» para Google—. Por eso
 * las fichas indexables no lo llevan: resuelven si existen desde la caché y
 * llaman a `notFound()` antes de mandar nada.
 */
export function CargandoSitio() {
  return (
    <div className="contenedor py-12" aria-label="Cargando la página" aria-busy="true">
      <div className="h-4 w-40 animate-pulse rounded bg-hundida" />

      <div className="mt-7 space-y-3">
        <div className="h-9 w-72 max-w-full animate-pulse rounded-lg bg-hundida" />
        <div className="h-5 w-[28rem] max-w-full animate-pulse rounded-lg bg-hundida" />
      </div>

      <div className="mt-10 grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
        {Array.from({ length: 8 }).map((_, i) => (
          <div
            key={i}
            className="overflow-hidden rounded-[14px] superficie"
          >
            <div className="aspect-[4/3] animate-pulse bg-hundida" />
            <div className="space-y-2.5 p-4">
              <div className="h-4 w-3/4 animate-pulse rounded bg-hundida" />
              <div className="h-6 w-1/2 animate-pulse rounded bg-hundida" />
              <div className="h-10 w-full animate-pulse rounded-lg bg-hundida" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * Lo mismo para una página que no es una grilla: el pago, el seguimiento de
 * un pedido, el carrito, la baja, la ficha de un evento. Con la grilla de
 * ocho productos, el pago de demostración parecía cargar el catálogo durante
 * un segundo antes de mostrar dos botones.
 */
export function CargandoDocumento() {
  return (
    <div className="contenedor py-12" aria-label="Cargando la página" aria-busy="true">
      <div className="mx-auto max-w-2xl">
        <div className="mx-auto h-9 w-72 max-w-full animate-pulse rounded-lg bg-hundida" />
        <div className="mx-auto mt-3 h-5 w-96 max-w-full animate-pulse rounded-lg bg-hundida" />
        <div className="mt-10 space-y-4 rounded-[14px] superficie p-6">
          {Array.from({ length: 4 }).map((_, i) => (
            <div key={i} className="flex items-center justify-between gap-6">
              <div className="h-4 w-2/3 animate-pulse rounded bg-hundida" />
              <div className="h-4 w-20 animate-pulse rounded bg-hundida" />
            </div>
          ))}
          <div className="h-12 w-full animate-pulse rounded-[10px] bg-hundida" />
        </div>
      </div>
    </div>
  );
}
