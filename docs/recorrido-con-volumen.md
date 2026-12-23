# El panel recorrido como cada persona, con un año de datos

Hasta diciembre de 2026 las pantallas se habían mirado con la base local
casi vacía. [docs/volumen.md](volumen.md) midió la API con un año de datos;
este recorrido (23/12/2026) miró **lo que ve cada persona**: el panel en el
navegador, a 375 px y a 1280 px (el aserradero, en la tablet de 820 × 1180),
en claro y en oscuro, con una acción real por rol.

## Cómo se hizo

- La base: `mjbj volumen` sobre `mjbj_volumen_roles` (como en
  [volumen.md](volumen.md)), más tres casos extremos que el generador no
  arma: un cliente con razón social de 57 letras y **$ 49 millones** de
  deuda, un pedido en preparación de **38 renglones** con descripciones
  largas, y un producto con **28 medidas** y nombre largo.
- La API de Go en el 8880 contra esa base y `next dev` en el 3500. Las
  medidas son de `next dev`: compila en la primera visita (se descartó) y
  arma cada página más lento que `next build`, así que los tiempos sirven
  para comparar el antes y el después, no como los de producción.
- Un script de Playwright por rol (fuera del repo) que abre cada pantalla en
  los cuatro modos y anota el tiempo hasta que la red queda quieta, si hay
  scroll lateral, lo que se sale por el costado sin un contenedor que lo
  recorte, el texto cortado con «…», los nodos y el alto de la página, y los
  errores de la página, de la consola y de la API. Para el peso, el HTML
  pedido con la sesión de cada rol.
- Las capturas: `.playwright-mcp/volumen-roles/antes/<rol>/`,
  `.playwright-mcp/volumen-roles/despues/<rol>/` (página entera, en cada
  ancho y tema: `<ruta>-<ancho>-<tema>.jpg`) y
  `.playwright-mcp/volumen-roles/acciones/` (las acciones, paso a paso).
  La carpeta no se versiona.

## Lo que se arregló, en una tabla

| Pantalla | Antes | Después |
|---|---|---|
| Inicio de la dueña a 1280 | scroll lateral: «$ 320.393.234,10» se salía de «Me deben»; «437» se montaba sobre «cheques pasados de fecha» | sin scroll; la cifra entra entera |
| ARCA e impuestos a 1280 (contador) | scroll lateral: la tercera tarjeta, fuera de la pantalla | entra |
| Caja | 5,4 s · 2,5 MB · 11.700 nodos | 2,2–2,8 s · 1,5 MB |
| Cheques | 4,0 s · 2 MB · 88.000 px de alto en el teléfono | 1,5–2,1 s · 740 KB · 21.000 px |
| Cortes (vendedor) | 4,7 s · 825 KB | 1,0–1,6 s · 347 KB |
| Pantalla del taller (tablet) | 2,5 s | 0,9–1,4 s |
| Cortes (depósito) | 2,7 s | 0,9–1,5 s |
| Cierre del mes (contador) | 6,0–6,3 s · 6.700 nodos | 3,5–4,5 s (casi todo, la API) |
| Avisos de WhatsApp de un tablero (API) | 1.990 ms | 450 ms |

## Por rol

### La dueña (admin)

**Recorrido:** Inicio, Pedidos, la ficha del pedido de 38 renglones,
Clientes, la ficha del cliente de $ 49 millones, la del producto de 28
medidas, Caja, Cheques, Reportes, WhatsApp, Stock y Facturación.
**Acción:** un cobro de $ 5.000.000 por transferencia a ese cliente, desde
el teléfono: el recibo REC-7630 salió, el saldo bajó a $ 44.211.512,10 en la
ficha y «Me deben» del inicio y el total de Clientes dicen lo mismo
($ 315.393.234,10). Capturas: `acciones/cobro-1-dialogo-375.jpg` a
`cobro-3-hecho-375.jpg`.

**Encontrado y arreglado:**

- **Las cifras de ocho dígitos no entraban en su tarjeta.** «Me deben
  $ 320.393.234,10» en 34 px medía 360 px en una tarjeta de 230: se salía y
  daba scroll lateral a 1280 (`antes/admin/admin-1280-light.jpg`). Lo mismo
  «Debo», «Plata hoy» y el IVA de ARCA. Nuevo componente
  `components/admin/cifra-grande.tsx`: la letra de las cifras es
  monoespaciada, así que el ancho sale de contar caracteres, y con una
  consulta de contenedor la cifra va en su tamaño mientras entre y, si no,
  en el que la deja entera (`.cifra-grande` en `globals.css`). Se usa en
  las seis tarjetas que tenían la cifra a 34 px fijos: Inicio, ARCA,
  Cierre (resultado e IVA), Cheques y Cobranzas. Prueba:
  `tests/cifra-grande.test.ts` (también controla que ninguna tarjeta del
  panel vuelva a poner `tabular … text-[34px]`). Después:
  `despues/inicio-numeros-1280.jpg`.
- **«437» se montaba sobre «cheques pasados de fecha»** en «Necesita tu
  decisión»: la cifra se encogía con tres dígitos. Va con `shrink-0`
  (`despues/inicio-decision-1280.jpg`).
- **Caja: 2,5 MB de página.** Treinta turnos cerrados con sus «Ventas del
  turno» (de 40 a 140 cada uno) se armaban enteros adentro de un
  `<details>` cerrado: 1.500 enlaces. Ahora viajan los datos y los
  renglones se dibujan al abrir (`app/admin/caja/ventas-del-turno.tsx`).
- **Cheques: 300 tarjetas en una página.** La cartera viva eran seis grupos
  de 26 a 90 cheques, todos dibujados: 88.000 px de alto en el teléfono.
  Cada grupo dibuja 12 y abre el resto con «Ver N más» (`?ver=<grupo>`); el
  encabezado sigue diciendo cuántos son y cuánto suman. Se usaron
  `recortar` y `VerTodo` de `components/admin/ver-mas.tsx`, que existían sin
  usar, con un tope y una clave por grupo (`despues/cheques-375.jpg`).
- **«Librado por Ana González 188 · de Ana González 188»** en cada cheque
  del propio cliente: el chip ya dice «Del cliente». Ahora «De Ana González
  188» (`despues/cheques-tarjeta-375.jpg`).

**Visto y sin cambios:** la ficha del pedido de 38 renglones se apila bien a
375 (cada renglón en tres líneas: 13.000 px, largo pero legible); la ficha
del cliente con el nombre largo y la deuda grande entra a 375
(`antes/admin/v-ficha-cliente-375.jpg`); Clientes y Pedidos ya van de a 30;
en «Cerrados esta semana» el nombre y la razón social se cortan con «…» en
el teléfono, y es la misma persona dos veces.

### Quien atiende el mostrador (vendedor)

**Recorrido:** Inicio, Mostrador, Pedidos, Presupuestos, Clientes, una
ficha con cuenta corriente, Stock, Productos, WhatsApp y Cortes.
**Acción:** una venta en el mostrador a 1280: «placa», Enter, Cobrar.
PED-29001 quedó cobrada y la caja pasó de $ 15.299.520 a $ 15.313.370
(`acciones/venta-0-barra.jpg` a `venta-3-cobrada.jpg`).

**Encontrado y arreglado:**

- **La barra del mostrador se partía.** «Caja $ 15.299.520» y «+$ 10.482.560
  de Volumen vendedor2, Volumen vendedor3» partían el botón de la caja en dos
  renglones y el del vendedor quedaba en «Volumen vended… ·»
  (`antes/vendedor/v-mostrador-1280.jpg`). Va en una línea; con dos o más
  que cobraron dice «de 2 personas» y los nombres van en el título
  (`app/mostrador/barra-superior.tsx`, `quienesCortos`).
- **«Cobrar» no hacía nada visible.** La primera venta no salió y la
  pantalla no dijo por qué: Go contestaba «No hay caja abierta en esta
  sucursal», el mostrador refrescaba y, como la pantalla seguía viendo la
  caja abierta, quedaba igual. Ahora también muestra el motivo
  (`app/mostrador/vista.tsx`). La causa de fondo era de la base de prueba:
  el turno de hoy abría a las 7:55 y la base se generó a las 4 de la
  mañana, con las ventas de hoy antes de esa hora. `volumen.sql` abre el
  turno de hoy a las 7:55 o diez minutos antes de ahora.
- **Cortes: 4,7 s y 825 KB.** Con 149 cortes terminados sin retirar, el
  tablero armaba las 149 tarjetas (cada una con su «Avisar por WhatsApp»)
  para mostrar seis: `ColumnaTablero` pliega en el navegador, pero lo
  plegado viaja igual. Ahora viajan los 30 más recientes
  (`terminadosQueSeVen`, `app/admin/cortes/vista.tsx`), la página pide el
  aviso solo de esos, y la columna dice al final «Se ven los 30 más
  recientes. Los otros 119, con el buscador.» Prueba:
  `tests/cortes-terminados-tope.test.ts`.
- **El aviso de WhatsApp de cada tarjeta recorría todos los mensajes.** Para
  decir «WhatsApp con el PDF: …» buscaba el documento entre los 60.000
  mensajes salientes (12 ms por tarjeta). Índice por el documento (migración
  **01175**) y lo común a todas las tarjetas (si el automático está prendido,
  lo que cuesta) leído una vez por tablero
  (`whatsapp.AvisosManualesDe`): de 1.990 a 450 ms. Toca también Pedidos y
  Cheques, que arman avisos igual.

**Visto y sin cambios:** el buscador del mostrador contesta en ~100 ms con
4.000 medidas; Presupuestos y Productos van paginados.

### El depósito

**Recorrido:** Inicio, Pedidos por preparar, el pedido de 38 renglones,
Stock, Cortes, Recepciones y Reparto, a 375 y a 1280.
**Acción:** «Marcar listo» de PED-27791 desde el inicio, en el teléfono: el
aviso «PED-27791 quedó listo para retirar» y «Para preparar» pasó de 45 a
44, el mismo número que «pedidos por preparar» del inicio de la dueña
(`acciones/preparar-deposito-1-antes.jpg` y `-2-despues.jpg`).

**Encontrado y arreglado:**

- **«Para entregar · 183» y «Ver los 183» llevaba a una pantalla con 34.**
  La cifra suma los pedidos listos (34) y los cortes terminados (149);
  el enlace iba a Pedidos. Con los dos, cada uno tiene su enlace: «34
  pedidos» y «149 cortes» (`components/admin/inicio-deposito.tsx`;
  `despues/deposito-inicio-375.jpg`).
- Cortes, como el vendedor: de 2,7 s a 0,9–1,5 s.

**Visto y sin cambios:** Reparto lista los 40 envíos en curso (22.000 px a
375): es lo que hay que cargar, no una lista histórica.

### El aserradero (tablet 820 × 1180)

**Recorrido:** la pantalla del taller, la ficha de un corte en la máquina y
la búsqueda «CRT-1».
**Acción:** «Marcar terminado» de CRT-1456 en la tablet: pasó a terminado
(`acciones/corte-taller-1-antes.jpg` y `-2-despues.jpg`).

**Encontrado y arreglado:** la pantalla tardaba 2,5 s por lo mismo que
Cortes (149 terminados armados para mostrar 3): 0,9–1,4 s.

**Visto y sin cambios:** a 820 la pantalla va en una columna (la cola, la
máquina y los terminados plegados a 3), legible con el dedo. Los seis
cortes «en la máquina» a la vez son de la base de prueba, no de la
pantalla.

### El contador

**Recorrido:** Cierre del mes, Facturación, Reportes, Sucursales lado a
lado, ARCA e impuestos y Cheques, a 375 y a 1280. **Acción:** mirar el
cierre de noviembre con sus avisos.

**Encontrado y arreglado:**

- **ARCA a 1280 con scroll lateral:** «$ 161.311.338,69» abría la columna y
  «IVA a pagar» quedaba fuera de la pantalla (`antes/contador/admin_arca-1280-light.jpg`;
  después, `despues/arca-1280.jpg`). Con `CifraGrande`.
- **El cierre tardaba 6 s en el navegador.** «Ventas sin facturar» traía
  1.400 casos y se dibujaban todos adentro del aviso plegado. Ahora van los
  primeros 30 y «Y 1.434 más.»: 3,5 s, que es lo que tarda
  `/admin/cierre/pendientes` en Go.

## Lo que quedó (documentado, no cambiado)

- **`internal/reportes` (lo revisa otro agente):**
  - **«Cheques de la semana» del inicio no coincide con Cheques.** El inicio
    dice $ 106.386.444,80 en 252 cheques; Cheques, «Ya se pueden cobrar»
    38 ($ 16,9 M) y «Esta semana» 42 ($ 19,8 M). `ChequesDeLaSemana`
    (`reportes/dueno.go`) suma todo lo recibido en cartera o depositado con
    fecha de pago hasta dentro de 7 días, **incluidos los quietos**
    (depositados hace más de 90 días que nadie marcó como acreditados, que
    Cheques pliega aparte). El enlace lleva a una pantalla con otra cifra.
    Conviene que cuente lo mismo que `estado=al-dia` hasta dentro de 7 días,
    y los quietos aparte. El «437 cheques pasados de fecha» de «Necesita tu
    decisión» probablemente tiene la misma raíz.
  - **Los pendientes del cierre tardan 3,5–3,7 s** y los asientos 2 s con un
    año: está en [volumen.md](volumen.md), «El cierre del contador».
- **Caja sigue en 1,5 MB en `next dev`.** Lo que queda es en buena parte la
  información de depuración de React del modo desarrollo; además, cada
  renglón de «Efectivo fuera de caja» lleva un selector con todos los
  turnos del mes (519 `<option>`). Con 30 recibos fuera de caja (los hay en
  la base de prueba porque el generador no los asigna a un turno) conviene
  un solo selector compartido.
- **El tablero de Pedidos (1,7 s)** y la API de Cortes (350 ms) son lo que
  dice [volumen.md](volumen.md) del plan a medida.
- **La ficha del producto a 375:** el nombre largo («Placa de MDF melamínico
  blanco texturado Faplac Nature 18 mm») va en 26 px al lado de la foto y
  ocupa seis renglones (`antes/admin/v-producto-28-375.jpg`). Legible; si
  molesta, la foto puede achicarse en el teléfono.
- **Errores de consola de `next dev`:** «Failed to execute 'measure' on
  'Performance': … negative time stamp» en las pantallas que redirigen (el
  aserradero entrando a `/admin` o a `/admin/cortes`) y «Could not validate
  `instant`». Son del modo desarrollo de Next 16 con las redirecciones, no
  de la página; no se vieron en las demás.
- **La base de prueba:** sin zonas de reparto (todo «Sin zona»), recibos en
  efectivo sin turno y seis cortes en la máquina a la vez. No son de las
  pantallas.

## Para repetirlo

1. Generar la base como dice [volumen.md](volumen.md) (con otro nombre que
   diga «volumen») y, si se quieren los casos extremos, un nombre de 57
   letras, una deuda de ocho cifras, un pedido con 30 o más renglones y un
   producto con 20 o más medidas, a mano por SQL.
2. La API en un puerto libre con `DATABASE_URL` a esa base, y
   `API_URL=http://127.0.0.1:<puerto> nice npx next dev -p <otro>`. Entrar
   por `localhost`, no por `127.0.0.1` (con la IP la página no hidrata).
3. Con cada usuario `volumen-<rol>@prueba.local` (clave `Volumen123`), abrir
   cada pantalla a 375 y 1280, en claro y en oscuro, y mirar:
   `document.documentElement.scrollWidth > innerWidth`, lo que pasa el borde
   derecho sin un contenedor con `overflow`, el peso del HTML y los nodos.
   Una lista que se pliega en el navegador igual viaja entera: medir el HTML,
   no lo que se ve.
