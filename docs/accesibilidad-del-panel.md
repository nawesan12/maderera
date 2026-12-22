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
- ~~**No se recorrieron** con el mismo detalle las pantallas de ficha, Contenido
  del sitio ni el portal del cliente.~~ Recorridas en la segunda pasada (abajo).
  «El sistema les llega igual» resultó no ser cierto para los campos: la
  regla de 44 px no se aplicaba en ninguna pantalla.
- `app/admin/pagos/mercadopago.tsx` tiene dos errores de eslint previos
  (`<a>` a la ruta de la API de Mercado Pago, que es a propósito).

---

# Segunda pasada: fichas, Contenido, el portal y el taller (22/12/2026)

Lo que la primera pasada no recorrió, con el mismo método (axe-core 4.11 por
Playwright, contraste propio sobre colores computados, letra < 14 px,
objetivos táctiles, 60 Tab por pantalla) y dos controles más: **diálogos**
(se abren con el teclado, se mira adónde va el foco, si Tab se queda adentro,
si Escape cierra y adónde vuelve) y **desborde** a 375 (nada corre la
pantalla de costado). Cada pantalla en claro y oscuro, a 375 y 1280 (el
taller a 820×1180 y 1180×820), con `prefers-reduced-motion`.

Capturas en `.playwright-mcp/accesibilidad-2/` (no se suben):
`antes-<pantalla>-<tema>-<ancho>.png` → `despues-<pantalla>-<tema>-<ancho>.png`,
por ejemplo `antes-contenido-claro-375.png` → `despues-contenido-claro-375.png`
(los nombres de las categorías), `antes-portal-part-datos-claro-375.png`,
`antes-hoja-de-corte-claro-375.png`, `antes-whatsapp-chat-claro-375.png`,
`despues-taller-guantes-820.png`. Las del primer lote de «antes» (fichas y
Contenido) son anteriores a todo arreglo; las del segundo (factura, cheques,
caja, diálogos) ya tenían los arreglos de sistema de los campos y los
`<summary>`.

Un aviso para quien mida diálogos con Playwright: Base UI devuelve el foco
desde su guarda en el cuadro siguiente. Mirando el foco enseguida de cada Tab
parece que se escapa del diálogo; con 100 ms de espera se ve que no.

## Cómo se entró como cliente en local

El portal entra con link mágico. En local no hay correo, así que el link se
fabrica igual que `auth.NuevoEnlace` (`backend/internal/auth/enlace.go`): un
token al azar, y en `verification` el **sha256 del token**, nunca el token.

```sh
TOKEN=$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=\n')
HASH=$(printf '%s' "$TOKEN" | shasum -a 256 | cut -d' ' -f1)
psql "$DATABASE_URL" -c "insert into verification (id, identifier, value, expires_at, created_at, updated_at)
  values (gen_random_uuid()::text, 'enlace:$HASH', 'ingreso:<user_id>', (now() at time zone 'utc') + interval '15 minutes', now(), now())"
# y se abre http://localhost:3300/entrar/$TOKEN → «Entrar»
```

Con eso se recorrió como **particular** (`prueba.clave@ejemplo.test`, con
tres pedidos y dos presupuestos prestados) y como **profesional con personas
a cargo** (`lucia.prueba@ejemplo.test`, con dos pedidos, dos presupuestos y
dos personas: una que ya entró y una invitación sin aceptar). Para las fichas
sin datos en la base de desarrollo se cargaron cuatro cheques (cartera,
vencido, depositado, rechazado) y una factura B con su nota de crédito en el
punto de venta 99, que no existe (no toca la numeración). Todo se deshizo al
terminar: pedidos y presupuestos sin cliente como estaban, fuera las
personas, los cheques, las facturas, las sesiones y los límites de la lista
de precios que el recorrido gastó.

Pantallas: pedido (pendiente, preparando, entregado, cancelado), presupuesto
(en revisión, aceptado, rechazado), cliente (particular y profesional con
personas), corte, hoja de corte y plano, producto (con variantes y con foto),
proveedor, orden de compra, caja del turno (el diálogo del mostrador),
cheques (lista, menú «⋯», «Cargar cheque»), factura y nota de crédito, la
bandeja de WhatsApp con dos conversaciones abiertas; Tienda y contenido,
Textos y fotos, Avisos, Promociones, Carrusel, Cierres, Nosotros y marcas,
Contacto, Reseñas, Compartir; Mi cuenta entera (resumen, pedidos, un pedido,
presupuestos, un presupuesto, datos, direcciones, comprobantes, cuenta
corriente, movimientos, reseñas, personas, Moldava) y el seguimiento
`/pedido/{n}`; el taller. Diálogos: cobrar y cancelar un pedido, movimiento
de cuenta y precio del cliente, cargar un cheque, la caja del turno.

## Resultado

Sumando todas las variantes (251 combinaciones de pantalla, tema y ancho),
sin contar el encabezado y el pie del sitio público:

| | Antes | Después |
|---|---|---|
| Violaciones de axe | 117 (definition-list, dlitem, landmark-one-main, region, nested-interactive, heading-order) | 0 |
| Textos por debajo de AA (medición propia) | 64 | 0 |
| Textos de menos de 14 px | 350 | 0 (queda la vista previa del carrusel, ver abajo) |
| Objetivos de menos de 44 px a 375 | 286 | 0 (salvo un código dentro de una oración, que WCAG exceptúa) |
| Objetivos del taller | 44–48 px | 56 px |
| Diálogos que pierden el foco | 0 | 0 |

## El hallazgo que importa: una regla escrita que no se aplicaba

La primera pasada dejó escrito que los campos van a 44 px en el teléfono y en
las pantallas táctiles. **No se aplicaba**: la regla usaba
`:not([type="checkbox"], [type="radio"], …)` (una lista, que pesa como un
solo atributo) y la de los 40 px de siempre `:not(…):not(…)` encadenado.
Perdía por especificidad y los campos seguían en 40 en todas partes, también
en las pantallas que la primera pasada dio por buenas. Ahora los `:not` van
encadenados, la regla suma `textarea` y el portal, y
`tests/letra-y-objetivos.test.ts` calcula la especificidad de las dos para
que no vuelva a perder en silencio.

## Lo que se arregló en el sistema

- **`--color-verde-texto`** (`text-verde-texto`): el verde de marca como
  letra daba 3,8:1 sobre su fondo claro («Encendido», «Cliente») y 3,5:1 en
  oscuro. Es el verde de los saldos a favor, con nombre de uso, como
  `acento-texto` para el naranja. 19 lugares; los íconos sueltos siguen con
  el de marca (les alcanza 3:1).
- **`<summary>` de 44 px** en el panel, los diálogos y el portal, sin perder
  el triángulo (relleno calculado con `1lh`, en `@layer base` para que los
  que traen forma propia manden). Eran 22–24 px: «Ver el mensaje», «Editar la
  ficha», «Anular esta orden».
- **Íconos de 44 de ancho** en el teléfono también para `w-8`, `w-9`,
  `size-8` y `size-9` (con `[class~=…]`, la clase entera); antes solo `w-10`.
  Y los renglones de los menús «⋯» a 44.
- **Foco en los campos de fecha**: reparten el foco entre día, mes y año y
  `:focus-visible` no prendía en el campo. Se marca el campo entero.
- **Rojo de los menús en oscuro**: el «Anular» de un menú daba 2,8:1; usa el
  mismo rojo aclarado que `text-destructive`.
- **Portal (`data-portal`)**: entra en las reglas de campos y de `<summary>`,
  y `text-xs` sube a 14 como en el panel (solo `text-xs`: el sitio que lo
  rodea no cambia).
- **Taller (`data-taller`)**: todo lo que se toca a 56 px de alto, y de ancho
  los de solo ícono, también en los diálogos que abre.
- **Hojas para imprimir**: el layout de `(impresion)` es un `<main>`; en
  pantalla nada baja de 14 px (en papel siguen los pt).

## Por pantalla

| Pantalla | Antes | Después |
|---|---|---|
| Pedido | `<dl>` con `<div>` dentro de `<div>` (cobro en línea), un `<ul>` y los comprobantes sueltos; «Ver el mensaje» de 22 px; nombre del cliente y comprobantes de 21 px | pares dt/dd; 44 px |
| Presupuesto | nombre del cliente de 23 px a 375 | 44 |
| Cliente | «Precio» rompía el `<dl>`; en su diálogo, un radio con un campo adentro (`nested-interactive`); filtros «3 meses», «Un año» de 22 px en la compu | un solo par dt/dd; el campo solo, con nombre; 32 px |
| Corte | ancho de sierra de 40 px a 375 | 44 (la regla que no se aplicaba) |
| Hoja de corte | sin `<main>`; rótulos de 12,7 px; casillas «Paso N hecho» de 30 px | `<main>`; 14 px en pantalla; 44 px |
| Plano | sin `<main>`; rótulos de 10,7 px; h1 → h3 | `<main>`; 14 px; h2 |
| Producto | campos de 40 px a 375 (nombre, marca, imputación…) | 44 |
| Proveedor, orden de compra | «Editar la ficha», «Anular esta orden» de 24 px | 44 |
| Factura y nota de crédito | un `<p>` («IVA contenido») suelto en el `<dl>`; la nota de crédito, enlace de 21 px | par dt/dd; 44 |
| Cheques | nombre del cliente de 21 px; «Anular» del menú 2,8:1 en oscuro; renglones del menú de 40 | 44; AA; 44 |
| Caja del turno, Cobrar, Cancelar, Movimiento de cuenta, Precio, Cargar cheque | — | foco adentro al abrir, Tab no se escapa, Escape cierra y vuelve al botón (la caja vuelve al buscador del mostrador, a propósito) |
| WhatsApp | «se cobra» 3,8:1 sobre el verde; reacciones de 32 px de ancho y «Documento» de 42 a 375; «Simular un mensaje» de 40 | blanco pleno; 44 |
| Tienda y contenido | «Encendido» 3,8:1 (3,5 en oscuro); en el teléfono el nombre de cada categoría se cortaba en una letra («T.», «P.») detrás de «Cambiar»; campos de 40 | verde legible; la pastilla queda en el ícono y el nombre se lee; 44 |
| Carrusel | «Mover», «Cambiar», «Elegir», «La misma» a 12–13 px; «Mover» de 36 de alto; flechas de 36 de ancho | 14 px; 44 |
| Nosotros y marcas | «SIN LOGO» a 10 px; botones de bloque de 36 de ancho | 14 px; 44 |
| Compartir | dominio y pie de la vista previa de WhatsApp a 4,2:1 | AA |
| Cierres del local | Tab no mostraba el foco en las fechas | contorno en el campo |
| Mi cuenta | campos de 32 px a 375; barra de abajo a 12,5 px; «PROFESIONAL» a 11,5; «Pago», «Retiro en», «Compra» a 12; interruptor de novedades de 48×28; Movimientos saltaba de h1 a h3; contadores a 12 | 44; 14 px («Presupuestos» parte la palabra en vez de cortarse en «Presupue…»); área de 64×44; h2 para el lector |
| Seguimiento `/pedido/{n}` | — | sin problemas propios (ver lo del sitio público) |
| Taller | botones de 44–48 px, íconos del encabezado de 46 | 56 |

## Pruebas que se sumaron

- `tests/letra-y-objetivos.test.ts` (nueva): ningún `text-[13px]` o más chico
  en el panel, el mostrador, el taller ni el portal (salvo «TALLER» del
  logotipo); la regla de 44 px de los campos pesa más que la de 40 (calcula
  la especificidad, con la forma vieja como control); el portal y el taller
  siguen en sus reglas.
- `tests/colores-del-tema.test.ts`: el verde de marca no vuelve como letra en
  el panel ni en el portal (los íconos, sí).
- `tests/botones-con-nombre.test.ts`: suma Mi cuenta, el seguimiento del
  pedido, las hojas para imprimir y sus componentes.

## Lo que queda

- **El encabezado y el pie del sitio público** (los ve el portal arriba y
  abajo): la barra superior va a 12,5 px y sus enlaces miden 19 px de alto,
  los separadores «|» al 20 % dan 1,9:1, «AYUDA» va a 13 px
  (`components/navbar.tsx`), el «©» a 13 y el botón flotante de WhatsApp
  queda fuera de toda región. Es del sitio público, que mira otra persona; no
  se tocó.
- **La vista previa del carrusel** escribe «DESDE 1981» a 12 px porque es el
  texto de la diapositiva tal como sale en el sitio; se arregla en el sitio,
  no en el editor.
- **Los puntos del carrusel** («Ver la 2») miden 24 de ancho: pasan el mínimo
  de WCAG 2.2, no los 44 del proyecto.
- **El taller con un corte en curso** («Terminar», «Placa fallada») no se
  recorrió para no cambiar el estado de un corte de la base de desarrollo; la
  regla de 56 px los alcanza igual (es por contenedor).
- **Falsos positivos que conviene conocer**: el texto blanco sobre las fotos
  de las categorías (no hay color de fondo que medir), el espejo transparente
  del editor de párrafos de «Nosotros», los botones de WhatsApp que aparecen
  al pasar el mouse (opacidad 0 hasta el foco o el hover) y el interruptor de
  novedades, que agranda su área con `::after`. Medidos a mano, están bien.
- `/mi-cuenta/moldava` y un presupuesto en revisión dan «No encontramos esa
  página» a quien no corresponde: es lo esperado (el presupuesto en revisión
  todavía no es del cliente).
- La primera foto de «Fotos de las categorías» (Techos) no carga en la base de
  desarrollo: falta el archivo, no es del código.
