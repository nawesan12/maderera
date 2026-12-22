# Accesibilidad del panel (22/12/2026)

Recorrido de las pantallas más usadas del panel, el mostrador y el taller con el
navegador de verdad: `next dev` + el api de Go contra la base de desarrollo,
entrando como admin. Cada pantalla se midió en claro y en oscuro, a 375 px
(teléfono) y a 1280 px (compu), con `prefers-reduced-motion` activado.

Qué se midió, y cómo:

- **axe-core 4.11** inyectado con Playwright (reglas WCAG 2.0/2.1/2.2 A y AA y
  buenas prácticas).
- **Contraste propio**, porque axe no entiende los colores `lab()` que emite
  Tailwind 4: daba falsos positivos en el menú lateral (1,13:1, cuando el menú
  es oscuro y pasa) y podía tapar casos reales. Se calcula con los colores
  computados de cada texto visible, componiendo las transparencias del fondo.
- **Letra chica**: todo texto visible de menos de 14 px.
- **Objetivos táctiles**: todo lo que se toca de menos de 44 px a 375.
- **Teclado**: 60 Tab por pantalla anotando qué toma el foco y si se ve; un
  diálogo abierto con Enter, Tab adentro, Escape y adónde vuelve el foco.

Capturas en `.playwright-mcp/accesibilidad/` (no se suben al repo):
`antes-<ruta>-<tema>-<ancho>.png` y `despues-<ruta>-<tema>-<ancho>.png`, por
ejemplo `antes-admin-productos-claro-375.png` → `despues-admin-productos-claro-375.png`.
Las del foco: `despues-foco-presupuestos.png`, `despues-foco-mostrador.png`,
`despues-dialogo-cobrar.png`.

Pantallas: Inicio, Mostrador, Pedidos, Presupuestos, Clientes, Cortes,
WhatsApp, Caja, Cobros (pagos), Cheques, Stock, Productos, Precios, Compras,
Proveedores, Reparto, Reportes, Configuración y Taller.

## Resultado

| | Antes | Después |
|---|---|---|
| Violaciones de axe (sin el falso positivo del menú) | 9 tipos en 8 pantallas | 0 |
| Textos por debajo de AA (medición propia, sumando las 4 variantes) | 127 en 4 pantallas | 0 |
| Pares de tokens por debajo de AA | 6 | 0 (87 pares medidos) |
| Textos de menos de 14 px (sumando las 4 variantes) | 356 | solo «PANEL»/«TALLER» bajo el logo |
| Botones solo-ícono sin nombre | 1 (el logo) | 0 |
| Mensajes de error sin anunciarse | 42 | 0 |

## Lo que se arregló en el sistema

Casi todo se resolvió en los tokens del tema y en los componentes compartidos,
no pantalla por pantalla.

### Contraste (`app/globals.css`)

| Token | Antes | Después | Por qué |
|---|---|---|---|
| `--ring` (claro) | naranja de marca, 2,6–2,9:1 | el de `--accion`, ≥4,1:1 | el anillo del foco tiene que llegar a 3:1 contra el fondo |
| `--acento-texto` (claro) | oklch 0.55 → 4,47:1 sobre el hundido | 0.54 → 4,6:1 | enlaces y cifras naranjas sobre la barra de filtros |
| `--texto-3`, `--muted-foreground` (oscuro) | 0.62 → 4,39:1 sobre el chip | 0.645 → 4,6:1 | los grises de los chips en oscuro |
| `--color-brand-orange-dark` | oklch(0.52 0.18 40), fuera de gama → #b83300, 4,4:1 | #a83200, 4,9:1 | el chip de cantidad sobre el hundido |
| `text-brand-orange` como letra | 3,1:1 sobre blanco, 2,6:1 sobre el hundido | reemplazado por `text-acento-texto` en 115 lugares | «Lista $ 123.456» en Precios, stock en cero |
| Inicio, bajada de la tarjeta naranja | blanco al 85 %, 3,7:1 | blanco pleno, 4,6:1 | «Abre el mostrador», «Para mandar por WhatsApp» |

El naranja de marca no cambió: sigue en el logo, el menú lateral (oscuro en los
dos temas, ahí se lee) y los fondos. Solo se dejó de usar como letra sobre fondo
claro.

Un aviso para quien toque colores: un oklch con mucho croma puede caer fuera de
la gama de la pantalla, y el navegador lo recorta. Bajar la luminosidad de
`--color-brand-orange-dark` no cambiaba nada en la pantalla por eso. Si un tono
de texto no llega, medirlo en el navegador, no solo en el test.

### Foco visible

- Un contorno de 3 px del color `--ring` en todo lo enfocable, fuera de capa.
  El relieve de los botones inflados (`bg-accion`, `boton-accion`…) y de los
  botones con borde pinta con `box-shadow` fuera de capa y le ganaba al anillo
  de Tailwind: en «Nuevo presupuesto», en los selectores de mes de Caja y
  Reportes y en el buscador del mostrador, Tab no mostraba dónde se estaba.
- Quien dibuja su foco de otra forma lo declara con `data-foco-propio`: el
  enlace estirado de las tarjetas de «Números del negocio» (marca la tarjeta) y
  los campos sin borde del mostrador (marcan su caja con `focus-within`).
- Los anillos de `components/ui` dejan el 50 % de opacidad: al 50 % el naranja
  no llegaba a 3:1.

### Letra

- En el panel, `text-xs` pasa de 12 a 14 px y `text-sm` de 14 a 15 px. Va en
  `html:has(.panel)` para alcanzar también a los diálogos y menús, que cuelgan
  del `body`. El sitio público no cambia.
- Los campos van a `1rem`: estaban en 15 px fijos, y en el iPhone un campo de
  menos de 16 px hace que la página se agrande sola al tocarlo. Además ahora
  crecen con la «letra más grande» de Mi cuenta.
- El código estampado (PED-1067) de 13,5 a 15 px, en rem.
- Fuera los `text-[11px]`, `[12px]`, `[12.5px]` y `[13px]` del panel: tarjetas
  de indicadores, chips de cantidad de grupos y del tablero, etiquetas del
  formulario de producto, teclas del mostrador.

### Objetivos táctiles

- Campos y selectores a 44 px en el teléfono y en toda pantalla táctil
  (`pointer: coarse`: las tablets del depósito y el aserradero, con guantes).
- El nombre del producto en Stock y Productos medía 22 px de alto; ahora ~38 px
  (y la foto, que es otro blanco grande al mismo lugar, sigue tocándose).

### Movimiento

Con `prefers-reduced-motion` no queda ninguna animación ni transición: había
reglas sueltas, pero los diálogos entraban con zoom, los avisos se deslizaban y
el salto a una sección era suave. La rueda de «cargando» sigue girando, lenta:
es la que dice que algo pasa.

### Zoom

El mostrador bloqueaba el zoom (`user-scalable=no`, WCAG 1.4.4). Lo que se
quería evitar era el doble toque que agranda sin querer en la tablet; eso lo
frena `touch-action: manipulation` en `.panel`, que deja el pellizco.

### Lector de pantalla

- **Mostrador**: no tenía región principal ni título a 375; la venta es
  `<main>` y el aviso del teléfono es un `<h1>`.
- **Menú lateral** con nombre («Menú del panel») y el logo dice «Inicio del
  panel» (se leía solo «Panel»).
- **Paginadores**: dos en la misma pantalla se llamaban «Páginas»; ahora dicen
  de qué lista son (Clientes, Presupuestos, Caja).
- **Stock, Precios, Productos**: la foto era un segundo enlace sin nombre al
  mismo producto (19 en Stock, 50 en Precios). Queda fuera del Tab y del
  lector; el oculto y el destacado se anuncian en el nombre. La columna de la
  foto en Precios tiene encabezado.
- **Errores y avisos**: 42 mensajes de error que aparecen después de tocar algo
  no tenían `role` y el lector no los decía; llevan `role="alert"`. 21 avisos
  de resultado llevan `role="status"`.
- **Plano de corte a pantalla completa** (`components/cortes/ampliable.tsx`):
  no movía el foco. Ahora va a «Cerrar», Tab no se escapa y al cerrar vuelve al
  dibujo.
- Los diálogos de Base UI (Cobrar, por ejemplo) ya atrapaban el foco, cerraban
  con Escape y volvían al botón que los abrió: verificado.

### Textos

- Cuando la API no manda detalle, el título del error es el estado HTTP en
  inglés (Go usa `http.StatusText`) y la pantalla decía «Conflict» o «Internal
  Server Error». `mensajeDe` lo cambia por una frase por estado con qué hacer
  («Alguien lo cambió recién. Recargá la pantalla y probá de nuevo.»).
- Los mensajes de reserva que solo decían «No se pudo guardar.» suman «Probá de
  nuevo en un momento; si sigue igual, avisale a quien administra el panel».
- No apareció jerga de programador en las pantallas recorridas.

### Un error de verdad que apareció recorriendo

El mostrador pedía los clientes recientes y la API contestaba 500 en cada carga:
la consulta partía la lista de columnas por comas y `nullif(btrim(notas), '')`
quedaba cortado. Arreglado en `backend/internal/mostrador/buscar.go`.

## Por pantalla

| Pantalla | Antes | Después |
|---|---|---|
| Inicio | bajada blanca al 85 % sobre naranja (3,7:1); logo «Panel» | blanco pleno; «Inicio del panel» |
| Mostrador | sin `<main>` ni `<h1>` a 375; zoom bloqueado; buscador y cliente sin foco visible; clientes recientes en 500 | región principal y título; zoom permitido; foco en la caja; recientes andan |
| Pedidos | chips de grupo y montos del tablero a 13 px | 15 px |
| Presupuestos | «Nuevo presupuesto» sin foco visible; dos «Páginas»; códigos a 13,5 px | foco visible; paginadores con nombre; 15 px |
| Clientes | dos paginadores «Páginas» | «Páginas de por cobrar» / «de al día» |
| Caja | selector de mes sin foco visible; dos «Páginas» | foco; «Páginas de emitidos» |
| Stock | 19 enlaces de foto sin nombre; nombre de 22 px de alto; chip de cantidad 4,4:1 | foto fuera del lector; ~38 px; 4,9:1 |
| Productos | stock en cero en naranja de marca (3,1:1); chips 4,4:1; tarjeta oculta al 70 % (texto bajo AA); foto con el nombre repetido | acento legible; 4,9:1; se apaga solo la foto; nombre una sola vez |
| Precios | «Lista $ 123.456» 2,6:1; 50 fotos-enlace sin nombre; columna sin encabezado | 4,6:1+; fuera del lector; «Foto» para el lector |
| Reportes | selector de período sin foco y de 40 px a 375 | foco; 44 px táctil |
| Cortes | plano ampliado sin manejo de foco | foco a «Cerrar», trampa y regreso |
| WhatsApp, Cobros, Cheques, Compras, Proveedores, Reparto, Configuración, Taller | errores sin anunciarse; campos de 40 px | `role="alert"`; 44 px táctil |

## Tests que evitan volver atrás

- `tests/contraste-de-los-tokens.test.ts`: lee `app/globals.css` y mide 87
  pares texto/fondo que el panel usa de verdad (grises y naranja sobre cada
  superficie, blanco sobre los botones llenos, saldos, menú lateral, anillo del
  foco, las seis familias de estado), en claro y en oscuro.
- `tests/botones-con-nombre.test.ts`: lee el código del panel, el mostrador y
  el taller y falla si un botón o enlace lleva solo un ícono sin `aria-label`,
  `title` ni texto `sr-only`.
- `tests/colores-del-tema.test.ts`: suma que el naranja de marca no vuelva como
  letra en el panel.
- `tests/mensaje-con-paso-a-seguir.test.ts`: ningún error en inglés y todo
  mensaje de reserva con un paso a seguir.

## Lo que queda

- **«PANEL» y «TALLER» bajo el logo** van a 10,5 px: son parte del logotipo, no
  un dato. Si se quiere, 12 px no rompe el dibujo.
- **Objetivos de 38–42 px**: los nombres de producto y algunos enlaces en
  renglón pasan el mínimo de WCAG 2.2 AA (24 px), no los 44 del criterio del
  proyecto. Llegar a 44 pide rediseñar la tarjeta.
- **El test de tokens calcula oklch sin el recorte de gama** del navegador: un
  token con mucho croma puede pasar el test y dar menos en la pantalla (le pasó
  a `--color-brand-orange-dark`). Medir en el navegador al tocar un naranja.
- **axe en el menú lateral**: sigue marcando 1,13:1 en claro a 1280 por no
  entender `lab()`. Es falso: el menú es oscuro y da más de 12:1.
- **No se recorrieron** con el mismo detalle las pantallas de ficha (un pedido,
  un cliente, un corte por dentro), Contenido del sitio ni el portal del
  cliente. El sistema (foco, letra, contraste) les llega igual.
- `app/admin/pagos/mercadopago.tsx` tiene dos errores de eslint previos
  (`<a>` a la ruta de la API de Mercado Pago, que es a propósito).
