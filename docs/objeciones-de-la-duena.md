# Objeciones de la dueña: su primera semana

Lo que Lole diría, o por lo que llamaría al desarrollador, en su primera semana con el sistema. Ella no es técnica, usa casi siempre el celular y quiere «control total de todo». Para encontrarlas, la semana se hizo entera en una copia local de la base (21/12/2026), con Playwright y siempre con la cuenta de administración nueva:

- **Día 1:** el primer ingreso, cambiar la contraseña, el inicio, el menú, «¿Qué buscás?», la ayuda, la campana y dar de alta al equipo (vendedora, depósito, aserradero y contador), mirando también lo que ve cada uno.
- **Día 2:** el sitio desde el celular: textos y fotos, teléfonos y horarios, cierres, Nosotros, carrusel y promociones.
- **Día 3:** precios, stock y productos.
- **Día 4:** los números: inicio, reportes, caja, cheques y deudores.
- **Día 5:** un presupuesto, un pedido de mostrador, la devolución y la anulación.

Casi todo se recorrió a 375 px. Algunas pantallas se vieron también a 1024 y 1440 px, en modo claro y oscuro.

Cada objeción lleva sus palabras, el porqué, qué se cambió y cómo se verificó. Están agrupadas por tema.

---

## 1. Lo que no se entiende (jerga, datos crudos, palabras que no dicen qué)

| # | Ella diría | Por qué | Qué se cambió | Verificado |
|---|---|---|---|---|
| 1 | «Hoy es lunes. ¿Qué es el 21/11 y por qué me lo compara con eso?» | En Inicio, «Hoy» se comparaba con el mismo número del mes pasado, y el 21/11 había sido un sábado de mostrador lleno. | «Hoy» se compara con el mismo día de la semana pasada hasta la misma hora, y lo dice así: «el lunes pasado a esta hora». Reportes con período «Hoy» da la misma cifra. Commits 9f148aaf y ae803465. | Prueba de Go `TestTramosYSuAnterior` y `TestVentasDelDueno` (con el jueves pasado). Captura del inicio con «Sin ventas el lunes pasado a esta hora». |
| 2 | «¿Qué es "/subidas/sitio-c3f5…jpg → —"?» | La bitácora mostraba la ruta del archivo al cambiar una foto del sitio. Al sacar una foto decía «Cambió un texto». | Ahora dice «Puso una foto nueva», «Cambió la foto» o «Sacó la foto (vuelve la original)», y anota que fue una foto aunque se haya sacado. Commit 9ff6d618. | `tests/bitacora-sitio.test.ts`; bitácora recorrida a 375 px. |
| 3 | «"Dio de alta a Rubén en el personal (deposito)". ¿Deposito?» | Go anotaba la clave del puesto en vez del nombre que se ve en la pantalla. | Ahora anota «(Depósito)», «a Ventas», etc. Un texto del sitio que vuelve al original se lee «Hola → el texto original» y ya no «Hola → —». Commit e8105ebd. | `go test ./internal/clientes/` en verde y prueba de vitest nueva. |
| 4 | «¿Qué es un "link con origen"? ¿"Sin costo"?» | Era jerga de marketing y de contabilidad. | «Armar un link para Instagram o una campaña» (en Reportes, en Visitas y en el manual) y «sin costo cargado». Commit fd33d077. | Texto de las pantallas y `tests/manual.test.ts`. |
| 5 | «¿Qué son esos asteriscos?» | El párrafo de Nosotros guarda «**negrita**», y en el campo se veía «\*\*Maderera Juan B. Justo\*\*». | Debajo del campo, que queda transparente, va una copia con las marcas apenas visibles y lo marcado en negrita. La negrita es una sombra, así que el ancho de las letras no cambia y el cursor cae donde corresponde. Commit 9a13f03c. | Escrito y borrado en el teléfono, en claro y en oscuro. Capturas: no se ve doble y el cursor queda alineado. |
| 6 | «¿"Volvió" o "Se la llevó" qué? ¿La plata?» | En «Anular venta», los dos botones no tenían rótulo. | Se agregó «¿Y la mercadería?» arriba de los botones. Commit d3e85c6a. | Diálogo abierto a 375 px. |
| 7 | «Esos tres dibujitos, ¿qué hacen?» | En Precios y en Stock, en el teléfono, los botones eran solo íconos. | Ahora llevan una palabra: «Planilla», «PDF» y «Subir» en Precios; «Reponer», «Etiquetas» y «Excel» en Stock. Commits be13ee7b y 429feb94. | Capturas a 375 px, sin desborde. |
| 8 | «¿"::1"? ¿"127.0.0.1"?» | En «Mi cuenta», cada sesión abierta mostraba la IP. | La IP quedó solo al pasar el mouse. Commit 5bb57cc4. | Captura. |

## 2. «¿Dónde está…?»: lo que no encuentra

| # | Ella diría | Por qué | Qué se cambió | Verificado |
|---|---|---|---|---|
| 9 | «¿Dónde cambio mi contraseña?» | En «Mi cuenta» estaba abajo de todo, después de las sesiones y de la letra. | Va primero. Tiene un botón para ver lo que se escribe (en el teléfono una letra mal tocada no se ve) y el mínimo «8 o más caracteres» a la vista, que antes recién avisaba el navegador al fallar. El avatar «L» tiene nombre accesible. Commit 5bb57cc4. El manual se ajustó en 34c287fb. | Contraseña equivocada, nuevas distintas y nueva correcta, con sus mensajes; captura. |
| 10 | «Puse "agregar un empleado" y no me trajo Personal» | El buscador no tenía «agregar», «contador», «vendedor», «depósito» ni «usuario» entre las palabras de Personal. | Se sumaron esas palabras. Commit d1335f6d. | Probado: «agregar un empleado» y «usuario para el contador». Otras 18 frases suyas ya andaban. |
| 11 | «Di de alta a Graciela, ¿dónde quedó?» | La lista seguía el orden alfabético y la persona nueva quedaba en el medio. | Primero va ella misma, después los que todavía no eligieron contraseña y después el resto. Commit d1335f6d. | Altas de cuatro puestos desde la pantalla y puesto comprobado en la base. |
| 12 | «En el celular toco Precios y tengo que bajar media pantalla para ver los precios» | Stock y productos tiene diez pantallas hermanas, y las píldoras ocupaban cinco renglones antes del título. | En el teléfono, con más de cuatro, van plegadas detrás de la abierta («Precios · 9 más ▾») y se despliegan con un toque. En la computadora no cambia nada. El manual del celular lo explica. Commits 1593dccb y a068273a. | Capturas a 375 px en Precios, Stock, Clientes y Caja (esta tiene cuatro y queda igual). |
| 13 | «Tengo cinco pestañas abiertas y todas dicen "Maderera Juan B. Justo \| Desde 1981"» | Inicio, Clientes, Pedidos, Presupuestos, Cortes, Precios, Productos, Stock, sus fichas, Producto nuevo y Etiquetas no tenían título propio. | Cada una tiene el suyo. Commits e4d1868e y be13ee7b. | El recorrido lee el `<title>` de cada pantalla. |
| 14 | «Toqué "Mostrador" en el menú y me dijo que use la computadora» | El mostrador no anda en el teléfono, a propósito, pero el menú lo ofrecía igual. | En el teléfono el menú ya no lo muestra (en el inicio, «Nueva venta» ya estaba oculto). Commit 43abd772. | Captura del menú. |

## 3. «Se ve feo en el celu»

| # | Ella diría | Por qué | Qué se cambió | Verificado |
|---|---|---|---|---|
| 15 | «¿Falta un botón ahí?» | En el inicio, sin el mostrador, quedaban tres botones grandes y el tercero solo, con un hueco al lado. | Si quedan impares, el último ocupa el renglón entero. Vale para todos los puestos. Commit 9f148aaf. | Capturas de administración y de ventas, con el estilo calculado. |
| 16 | «Buenas tardes, graciela» | El nombre salía en minúscula. | La primera letra va en mayúscula. Commit 9f148aaf. | Captura. |
| 17 | «No veo el horario entero» | «Lun a Vie 8:00-16:00 · Sáb 8:00-12:0…» quedaba cortado en un campo de un renglón. | El horario va en dos renglones y sigue guardándose como una sola línea. Los textos del cupón, las promociones y las reseñas crecen con lo que se escribe. Commit f94a771a. | Captura de «Teléfonos y horarios». |
| 18 | «"Buscar por nombre, empresa, CUIT o r"…» | Siete buscadores tenían el texto de ayuda cortado a 375 px. Se encontraron midiendo el texto contra el ancho del campo. | Textos más cortos: «Nombre, empresa o CUIT», «Número, cliente o dirección», etc. Pasa lo mismo en el sitio, con «Nombre (opcional)» en el corte, que sigue siendo editable. Commits 119871f3 y caaaf050. | Nueva barrida de 55 pantallas: no queda ninguno cortado. |
| 19 | «El título de la ventana se mete abajo de la cruz» | La cruz de cerrar (44 px) pisaba los títulos largos, como «Anular PED-1119 · $ 26.010». | El encabezado de todos los diálogos deja lugar a la cruz. Commit d3e85c6a. | Captura. |
| 20 | «Las llavecitas son chiquitas, no sé si están prendidas» | Los interruptores medían 32×18 px. | Ahora miden 44×24 px y el área de toque llega a 44 px. Commit f5eb264a. | Medido en el navegador. |
| 21 | «Dice "tocá Cambiar" y el botón dice "Elegir foto"; ¿"arrastrá"?» | Era la foto del encabezado de Nosotros: el botón tapaba el texto y en el teléfono no hay nada que arrastrar. | «Sin foto: va la del galpón.» El «Arrastrá…» solo aparece con mouse, también en las marcas. Commit b5633fa6. | Captura. |
| 22 | «Abro Portada y lo primero es "Buscadores (Google)"» | En «Textos y fotos del sitio» la sección de Google iba primero en cada página. Las ayudas tenían 12 px y «Volver al original» medía 16 px de alto. | Lo de Google va al final, las ayudas tienen 14 px y «Volver al original» es un botón de 36 px. El buscador dice «Buscar un texto del sitio», que antes salía cortado. Commit 0374c520. | Editado y devuelto al original desde el teléfono: «Guardado» y el número de cambios se ven. |

## 4. «Esto está repetido / esto no va»

| # | Ella diría | Por qué | Qué se cambió | Verificado |
|---|---|---|---|---|
| 23 | «¿Por qué "Ventas por sucursal" está dos veces?» | Con menos de tres meses de ventas, «Los números» repetía en cero lo que ya decía Ventas › Este mes › Por sucursal. | El bloque aparece recién cuando hay gráfico, desde los tres meses. Commit 38466c0d. | Inicio a 1440 y 375 px. |
| 24 | «¿Avisarle que se lo llevó? Si estaba acá» | Una venta de mostrador ya retirada ofrecía «Avisarle: pedido entregado» y decía que el consumidor final «no tiene teléfono cargado». | No se ofrece aviso cuando se lo llevó en el momento. Commit 6e9f1612. | Ficha del pedido PED-1119. |
| 25 | «Cerrar las otras sesiones, ¿es peligroso? Está en rojo» | «Cerrar todas las demás» era un botón rojo lleno, el más llamativo de la pantalla. | Ahora es un botón secundario con el texto en rojo. Commit 5bb57cc4. | Captura. |

Otro arreglo menor: al cambiar de pantalla, la página nueva ya no se desliza sola desde abajo. Next lo pedía y se agregó `data-scroll-behavior` en `app/layout.tsx` (commit caaaf050).

## Lo que se vio y no se tocó

- **El mostrador a 1024 px y «Caja» en el teléfono.** El encabezado del mostrador se sale a la derecha («Lo…» cortado) y la caja se aprieta. En el teléfono, Caja dice «Sin cerrar desde el 25/11: contá y cerrala» y solo ofrece «Ir al mostrador», que ahí no se usa. Lo revisa el agente que hace el sábado del mostrador y el taller.
- **«Hoy» comparado con la semana pasada.** El caso 8 de la dueña decía «contra el mes pasado» y lo comparaba con el mismo número del mes anterior. «Este mes» sigue igual. El cambio vale solo para «Hoy».
- **Datos de prueba de la base local** («Prueba e2e…», «Admin Demo», 161 trabajos en cola porque el worker no corre en local). No son de producción.
- **«Imprimir el manual de Mostrador y ventas»** aparece en la ayuda del Inicio cuando la mira la administración. Es lo que se decidió en el caso 71 (el admin imprime el del primer puesto que usa la página). Se puede revisar.

## Lo que depende de ella o de un tercero

- **El precio del profesional no sigue a la lista.** Si sube el precio de lista de una medida, el profesional queda fijo: «−10 %» pasa a «−13,7 %». Hay que preguntarle si la lista profesional tiene que ser siempre un porcentaje de la general (hoy existen las dos formas).
- **«No te vayas»:** en la copia local el aviso al irse del sitio está prendido, con 20 % y el código MADERERA2026. Hay que confirmar con ella si lo quiere así en producción.
- **Facturar de verdad:** «Los comprobantes todavía no tienen valor fiscal» sigue hasta que esté el certificado de ARCA y el punto de venta.
