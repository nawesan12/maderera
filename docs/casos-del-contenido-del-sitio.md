# 20 casos del contenido del sitio

[Los casos de la dueña](casos-de-la-duena.md) miraban el negocio y [los del cliente web](casos-del-cliente-web.md) miraban el sitio desde afuera. Estos son el medio: Lole manejando lo que el sitio dice y muestra desde **Tienda y contenido**. Eso es el carrusel, los avisos y promociones, las promociones bancarias, las reseñas, Nosotros y marcas, **Textos y fotos del sitio** y el aviso «No te vayas».

Esta tanda salió de dos cosas que pasaron el 22/12/2026:
- **Cuatro de los seis banners de la portada estaban vencidos desde el 6/10.** La fecha de fin la había puesto la carga inicial, la portada mostraba uno solo y nadie se enteró. El panel los marcaba «fuera de fecha» en su lista, pero esa lista solo se abre para cambiar algo.
- **Las fotos subidas desde el panel salían rotas en el sitio.** Ya está arreglado (`next.config.ts`, `afterFiles`), pero nadie lo vio hasta mirar producción.

Las dos dicen lo mismo: lo que se rompe o se apaga solo tiene que avisarse donde Lole ya mira, que es el **Inicio**.

Un caso está cubierto si:
- se hace desde el teléfono (375 px), en modo claro y oscuro, sin leer explicaciones;
- si algo no sale como ella esperaba, el panel se lo dice antes que un cliente;
- un error se deshace sin llamar a nadie.

---

## A. Lo que se apaga solo

### 1. El banner vence y la portada queda con uno solo
**Qué le pasa:** cargó seis banners con fecha de fin. Pasa la fecha, cuatro dejan de salir y la portada queda con uno. Ella no entra al carrusel porque no tiene nada para cambiar.
**Antes:** solo la lista del carrusel lo decía, con la etiqueta «Vencida». El Inicio no decía nada.
**Ahora:**
- El **Inicio** dice «4 avisos del sitio vencidos · Ya no salen en la portada» en **Para hoy**. Si son todos del carrusel, el renglón lleva al editor del carrusel; si no, a Avisos y promociones (`reportes/inicio_sitio.go`).
- En **Tienda y contenido**, la tarjeta del carrusel dice en rojo «4 vencidas: ya no salen». El encabezado del carrusel suma «· 4 vencidas».
- Al elegir una diapositiva vencida aparece el botón **Que vuelva a salir**. Le saca la fecha de fin y vuelve a la portada.
- Apagarla o borrarla también saca el renglón del Inicio: apagarla quiere decir «ya sé». No hay ventana de días, porque con una de 30 el caso real (77 días) no se habría visto.
- La portada nunca queda vacía: sin ningún banner al aire se ve la foto del galpón (`portadaDeRespaldo`).

**Estado:** arreglado en esta tanda. Prueba `TestPendientesDelSitio`.

### 2. Que avise antes de que venza
**Qué quiere:** renovar la promo de fin de mes antes de que se apague, no después.
**Ahora:** el Inicio dice «1 aviso del sitio vence en 3 días», en **Pendientes** y no en **Para hoy**, porque todavía no se apagó.
**Estado:** arreglado en esta tanda. Misma prueba.

### 3. La promoción bancaria que el banco renueva cada mes
**Qué le pasa:** MODO o el banco le renuevan la promo todos los meses. La del mes pasado vence y la página de pagos deja de mostrarla.
**Antes:** desaparecía del sitio y del inicio sin aviso.
**Ahora:** el Inicio dice «promoción bancaria vencida» o «vence en 3 días» y lleva a **Promociones bancarias**. Una apagada no cuenta.
**Estado:** arreglado en esta tanda. Misma prueba.

### 4. El banner de Navidad que empiece y termine solo
**Qué quiere:** dejar armado el 15/12 un banner que salga del 20 al 26 y después se vaya.
**Hoy:** en **Cuándo sale** se eligen **Empieza** y **Termina**, o los atajos 7 días, 15 días y Fin de mes. Debajo lo dice en una frase: «Sale del 20/12 al 26/12 y después se apaga sola». Hasta el 20 figura **Programada**. Las fechas son días de Buenos Aires: empieza a las 00:00 y termina a las 23:59, igual en Go (`fechaDelFormulario`) y en el panel (`estadoDe`).
**Estado:** bien.

## B. Fotos

### 5. La foto gigante del celular (HEIC, 12 MB, vertical)
**Qué le pasa:** saca la foto con el iPhone y la sube a un banner.
**Hoy:** antes de subirla, el navegador la achica a 2560 px y la pasa a WebP (`lib/imagenes/preparar.ts`). Safari abre la HEIC, así que desde el iPhone o la Mac sube bien. Una vertical en el carrusel se recorta al centro, y la vista previa del editor lo muestra en computadora y en celular.
**Lo que faltaba:**
- Los avisos de la franja y del catálogo y las promociones usan `ElegirImagen`, que no aceptaba HEIC: en la Mac la foto salía gris en el selector. Ahora la acepta.
- En una compu con Windows el navegador no abre la HEIC: no se achicaba y Go la rechazaba recién al guardar, con «Subí una imagen en JPG, PNG, WebP o AVIF». Ahora, al elegirla, dice «Esta computadora no abre fotos del iPhone (HEIC). Mandátela por WhatsApp a la compu y subí esa, o subila desde el celular.». Pasa lo mismo en los avisos, el carrusel, las fotos de las categorías y los textos del sitio (`problemaDeLaFoto`).

**Estado:** arreglado en esta tanda. Prueba `tests/preparar-imagen-problema.test.ts`.

### 6. Sube la foto de la compu y no la del celular
**Hoy:** en el teléfono se usa la de la compu, recortada al alto del carrusel. El editor la muestra así con el botón de celular, para ver si lo importante queda afuera. Si queda afuera, sube una aparte en la foto de **Celular**, y quitarla vuelve a usar la de la compu.
**Estado:** bien.

### 7. Sube una foto y en el sitio sale rota
**Qué pasó:** el comodín `app/(public)/[...resto]` atrapaba `/subidas/…` antes del `fallback`, así que toda foto subida desde el panel daba 404 en `next/image`.
**Hoy:** la regla va en `afterFiles`. Además, en el panel una foto que no se encuentra se ve como «No se encuentra» en lugar de un hueco (`ElegirImagen`).
**Estado:** arreglado el 22/12, en el commit anterior a esta tanda. No se verificó acá en un navegador.

### 8. Cambia la foto de una categoría desde el celular
**Hoy:** en **Tienda y contenido**, en **Fotos de las categorías**, se toca la foto, se elige otra y ya sube. Se ve al instante, antes de terminar. Si es una foto que no se puede subir, ahora lo dice en lugar de fallar en el servidor (caso 5).
**Estado:** bien.

## C. Textos y datos

### 9. Cambia el teléfono o el horario y tiene que cambiar en todos lados
**Hoy:** el teléfono, el WhatsApp, la dirección y el horario de cada local se cambian en una sola pantalla, **Contacto y sucursales**. El sitio y el bot los leen de ahí y ningún texto los tiene escritos (casos de la dueña, 4).
**Estado:** bien.

### 10. Se equivoca y quiere deshacer
**Qué le pasa:** cambió el título de la portada, se guardó solo al salir del campo y no le gusta. El de antes no era el original: lo había escrito ella la semana pasada.
**Antes:** solo estaba **Volver al original**, que vuelve al texto de fábrica. El de la semana pasada se perdía (quedaba en la bitácora, con el antes y el después, pero desde ahí no se recupera).
**Ahora:** al lado del texto recién guardado aparece **Deshacer**, que lo deja como estaba antes de ese cambio. Las fotos no lo tienen, porque la anterior se borra del disco al cambiarla: para esas está **Volver al original**. En el carrusel, borrar una diapositiva ya tenía **Deshacer**.
**Estado:** arreglado en esta tanda. No hay prueba automática de la pantalla: es estado del navegador.

### 11. Quiere ver cómo queda antes de publicar
**Hoy:**
- **El carrusel** se edita mirándolo, con la misma letra y el mismo lugar que en el sitio, en computadora y en celular. Una diapositiva nueva nace apagada: se arma tranquila y sale al prenderla.
- **Los textos del sitio** salen apenas se guardan. **Ver en el sitio** abre la página y, si no gusta, **Deshacer** (caso 10).

No hay borrador de textos. Fue una decisión: cada cambio se guarda solo, y con ochocientos campos un «Publicar» aparte se olvida.
**Estado:** bien.

### 12. El texto largo que rompe el diseño en el celular
**Qué le pasa:** cambia «Cortes a medida» por «Cortamos tus placas a medida en el día y te las llevamos a tu casa». En la compu se ve bien. En el celular el botón se parte en dos renglones y empuja la foto.
**Antes:** cualquier largo de hasta 6000 letras, sin aviso. En el banner, una palabra larguísima (una dirección, «PROMOOOOO») se salía de la pantalla del teléfono.
**Ahora:**
- Debajo de un texto que quedó mucho más largo que el original aparece «Quedó mucho más largo que el original: mirá cómo se ve en el celular.». En un texto corto salta con más de 30 letras y bastante más largo que el original; en un párrafo, con el doble y más de 400. No se prohíbe, porque a veces hace falta (`lib/sitio/editables/largo.ts`).
- En el banner, el título y la bajada cortan la palabra que no entra.
- Go ya ponía topes al banner: 120 letras el título, 200 la bajada y 40 el botón.

**Estado:** arreglado en esta tanda. Prueba `tests/textos-del-sitio-largo.test.ts`.

### 13. El enlace de un banner a una página que no existe
**Qué le pasa:** escribe «/catalgo» o «/catalogo/fenolico-18» (el producto se llama distinto) y el botón del banner lleva a «Página no encontrada».
**Antes:** solo se miraba la forma (que fuera «/…» o «https://…»).
**Ahora:**
- Al guardar, Go mira que la página exista: las fijas del sitio, y para la de un producto, una sucursal o un evento las busca en la base. Si no existe, dice «Esa página no existe en el sitio. Abrila en el sitio y copiá la dirección de arriba.». Vale para los banners, los enlaces de **Textos y fotos del sitio** y el botón del «No te vayas» (`contenido/enlaces.go`). Las direcciones de afuera no se pueden controlar.
- Si el producto se apaga después, el Inicio dice «aviso lleva a un producto que ya no está».

**Estado:** arreglado en esta tanda. Pruebas `TestEnlaceAUnaPaginaQueNoExiste`, `TestRutaDelEnlace` y `TestPendientesDelSitio`.

### 14. Carga un feriado y quiere que el sitio lo diga
**Hoy:** en **Cierres y feriados** se carga el día, cerrado o con horario corto («abre hasta las 13»). El sitio lo anuncia arriba, Sucursales lo dice y el bot contesta el horario de ese día (casos de la dueña, 5; quinta tanda, 83).
**Estado:** bien.

## D. Reseñas y catálogo

### 15. Una reseña mala de un producto
**Hoy:** ninguna reseña de producto se publica sola. Esperan en **Tienda y contenido**, el Inicio dice «reseña sin moderar» y se publican o se rechazan con un motivo interno. Quien la escribió ve «No publicada» en **Mi cuenta › Reseñas**, sin el motivo.
**Estado:** bien.

### 16. Una reseña de Google mala en la portada
**Hoy:** las reseñas del negocio se publican o se sacan una por una en **Reseñas del negocio**. La portada muestra solo las publicadas.
**Estado:** bien. Contestarla en Google es en Google: depende de un tercero.

### 17. Sacar un producto del sitio sin borrarlo
**Hoy:** en la ficha del producto, **En el sitio › Oculto** lo saca («Fuera del sitio», con **Deshacer**), y el filtro **Ocultos** de Productos los junta. El historial, las ventas y el stock quedan.
**Lo que faltaba:** si un banner llevaba a ese producto, el botón daba «Página no encontrada». Ahora lo dice el Inicio (caso 13).
**Estado:** bien. El aviso del Inicio es de esta tanda.

## E. Orden, apagar y borrar

### 18. Cambiar el orden de los banners
**Hoy:** en la tira del carrusel se arrastran de la manija. Se guarda solo, con un candado por ubicación, para que dos pantallas abiertas no se pisen el orden (`OrdenarBanners`).
**Estado:** bien.

### 19. Sacar un banner un rato, o borrar uno sin querer
**Hoy:** el interruptor **Prendida** lo saca de la portada sin borrarlo. **Borrar** deja unos segundos de **Deshacer** antes de borrarlo de verdad. **Duplicar** sirve para armar el del mes que viene sobre el de este.
**Estado:** bien.

### 20. El aviso «No te vayas»: cambiar el descuento o apagarlo
**Hoy:** su tarjeta en **Tienda y contenido** tiene el interruptor, el porcentaje, el código, los dos botones y adónde lleva el principal (WhatsApp o una página). Si va a WhatsApp, Go exige que el mensaje lleve el código.
**Lo que faltaba:** el botón podía llevar a una página que no existe. Ahora se controla como en el caso 13.
**Estado:** bien, con el control del enlace de esta tanda.

---

## Estado

| # | Caso | Estado | Qué se hizo |
|---|------|--------|-------------|
| 1 | Banner vencido, portada con uno solo | arreglado | Inicio «avisos del sitio vencidos», rojo en Contenido y en el carrusel, botón **Que vuelva a salir**. Prueba en Go. |
| 2 | Avisar antes de que venza | arreglado | «Vence en 3 días» en Pendientes. Prueba en Go. |
| 3 | Promoción bancaria vencida | arreglado | Vencidas y por vencer en el Inicio. Prueba en Go. |
| 4 | Banner de Navidad programado | bien | Empieza, Termina, atajos y estado «Programada». |
| 5 | Foto HEIC de 12 MB | arreglado | `ElegirImagen` acepta HEIC; la que no se puede abrir lo dice al elegirla. Prueba en vitest. |
| 6 | Sin foto para el celular | bien | Usa la de la compu, recortada; el editor lo muestra en celular. |
| 7 | Foto subida que sale rota | arreglado (22/12, antes de esta tanda) | `afterFiles` en `next.config.ts`; «No se encuentra» en el panel. |
| 8 | Foto de categoría desde el celular | bien | Un toque y sube; ahora avisa la foto que no se puede subir. |
| 9 | Teléfono y horario en todos lados | bien | Una sola pantalla; el sitio y el bot leen de ahí. |
| 10 | Deshacer un texto | arreglado | **Deshacer** el último cambio, además de **Volver al original**. |
| 11 | Ver antes de publicar | bien | Carrusel con vista previa y que nace apagado; textos con Ver en el sitio y Deshacer. |
| 12 | Texto largo en el celular | arreglado | Aviso de largo; el banner corta palabras larguísimas. Prueba en vitest. |
| 13 | Enlace a una página que no existe | arreglado | Go lo controla al guardar (banner, textos, «No te vayas»); el Inicio avisa el producto apagado. Pruebas en Go. |
| 14 | Feriado en el sitio | bien | Cierres y feriados, en el sitio y el bot. |
| 15 | Reseña mala de producto | bien | Moderación con motivo; aviso en el Inicio. |
| 16 | Reseña mala de Google | bien / depende de un tercero | Se saca de la portada; contestarla es en Google. |
| 17 | Sacar un producto sin borrarlo | bien | **En el sitio** y filtro **Ocultos**; el banner roto avisa en el Inicio. |
| 18 | Orden de los banners | bien | Arrastrar, con candado. |
| 19 | Apagar o borrar sin querer | bien | Interruptor, **Deshacer** al borrar, **Duplicar**. |
| 20 | «No te vayas» | bien | Tarjeta propia; el enlace ahora se controla. |

## Lo que no se vio en un navegador

Todo lo de esta tanda se verificó leyendo el código, con pruebas en Go y en vitest, y con `tsc` y `eslint`. **No se abrió ninguna pantalla en un navegador.** No se vio a 375 px ni en modo oscuro:
- el renglón nuevo del Inicio;
- el rojo de la tarjeta del carrusel;
- **Que vuelva a salir**;
- **Deshacer** y el aviso de largo en Textos y fotos del sitio;
- el mensaje de la HEIC.

Usan los mismos componentes y colores que lo que ya estaba (`text-destructive`, `text-acento-texto`, el botón `--accion` del carrusel). Hay que mirarlas antes de desplegar.
