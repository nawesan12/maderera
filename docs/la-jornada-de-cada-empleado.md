# La jornada de cada empleado, con un año de datos

El 27/12/2026 se hizo, como la haría cada uno en su puesto, una jornada de
punta a punta con un año de datos: el **vendedor de mostrador** en la compu
y con teclado, el **depósito** en el teléfono (375 px), el **aserradero** en
la tablet (820 × 1180) y el **contador** en la compu. Es el mismo método que
[la tarde de la dueña](la-tarde-de-la-duena.md): para cada tarea, cuántas
teclas o toques y pantallas lleva, dónde duda, y qué se arregló. Lo
encontrado se arregló en el sistema (atajos, foco, el inicio de cada rol,
textos, tamaños del taller), sin sumar explicaciones.

## Cómo se hizo

- La base: `mjbj volumen` sobre `mjbj_volumen_jornada` del Postgres de
  pruebas ([volumen.md](volumen.md)), con `volumen-vendedor1`, `-deposito`,
  `-aserradero` y `-contador@prueba.local`. Para recibir un camión, una orden
  de compra hecha como admin (OC-0001, 20 placas, enviada); para el cruce con
  ARCA, un archivo de Mis Comprobantes armado con las 45 compras de noviembre,
  con tres diferencias sembradas (una que falta acá, una que ARCA no tiene,
  una con otro total).
- La API de Go en el 9280 (`PAGOS_PROVIDER`, `EMAIL_PROVIDER` y
  `WHATSAPP_PROVIDER` en `demo`) y `next dev` en el 3900. Las autorizaciones
  a distancia las aprobó un admin desde otro navegador, a 375.
- Capturas en `.playwright-mcp/jornada/antes/` y `.playwright-mcp/jornada/despues/`
  (no se versionan): `<rol>-<tarea>-<qué>-<ancho>.jpg`.
- En el mostrador se cuentan **teclas** (una combinación como Alt + D es una);
  en el resto, **toques**. «Escribir» no cuenta.

## Lo que más mueve

1. **El presupuesto se manda desde el mostrador.** Alt + U lo emitía y para
   mandarlo había que ir al panel y buscarlo entre 546. Ahora el aviso trae
   **Avisar por WhatsApp** (Alt + W) con el mensaje y el enlace al PDF.
2. **El número de una venta en el buscador del mostrador la abre.** El
   cliente que vuelve con el ticket «PED-28994» para devolver algo: decía «No
   hay nada en el catálogo» y ofrecía cargarlo a mano.
3. **«¿Hay en la otra sucursal?» sin salir del mostrador.** Cada resultado
   dice «114 disponibles acá · 112 en Aserradero».
4. **El taller a 56 px fuera de /taller.** La ficha del corte (placa fallada,
   terminar), su confirmación y la hoja de corte con los pasos medían 44–48.
5. **El cruce con ARCA dejaba afuera el último día** y daba como «falta
   cargar acá» facturas que estaban cargadas.

## Vendedor de mostrador (compu, teclado)

### 1. Abrir la caja

| | Teclas | Pantallas |
|---|---|---|
| Antes y después | Ctrl + Enter (abre el panel de caja con el fondo de ayer puesto) → Enter: **2** | 1 |

Bien resuelto: el botón grande dice «Abrir la caja» cuando no hay turno, y el
fondo viene cargado con lo que quedó al cerrar.

**Encontrado:** el aviso verde «Caja abierta.» queda hasta la primera venta
y ocupa la franja de abajo; al cargar la primera línea se va. Se dejó.

### 2. Particular, en efectivo, con descuento

| | Teclas | Pantallas |
|---|---|---|
| Antes | «mdf 18» Enter → F2 2 Enter → Alt + D 10 → Tab motivo → Ctrl + Enter → (pide autorización) **Tab Tab Enter** «Pedirlo al celular»: **9** | 1 |
| Después | igual hasta Ctrl + Enter → **Enter**: **7** | 1 |

Con un 10 % el descuento pasa el que el vendedor puede dar solo y pide la
contraseña de un admin; el total ya lo avisa en naranja mientras se carga
(«$ 10.350 abajo del precio · PIN admin»). El vendedor no la sabe: el botón
**Pedirlo al celular de un admin** quedaba a dos Tab.

**Arreglado:** con el campo vacío, **Enter lo pide al celular**, y el botón
lo muestra (`components/autorizacion/campo-pin.tsx`;
`antes/vendedor-2-pin-1280.jpg` → `despues/vendedor-2-pin-1280.jpg`). La
dueña toca **Autorizar** en su inicio y la venta se cobra sola (PED-29001).

### 3. Cliente con cuenta corriente pasado de límite

| | Teclas | Pantallas |
|---|---|---|
| Antes | Alt + C «bernal 41» Enter → producto Enter → Alt + O (cuenta corriente) → Alt + F (comprobante) → Ctrl + Enter → Tab Tab Enter: **9** | 1 |
| Después | lo mismo con Enter en vez de Tab Tab Enter: **7** | 1 |

**Encontrado y arreglado:** al lado de «Debe $ 4.466.490» decía «pasa
$ 3.918.240 · PIN», y se leía como que la deuda pasaba algo. Ahora
«**$ 3.918.240 sobre el límite** · PIN» (`app/mostrador/cuenta-del-cliente.tsx`).
El pedido de la dueña dice «$ 51.750 a cuenta, pasado el límite» con el
cliente y lo que lleva (`antes/vendedor-3-pedido-admin-375.jpg`): bien.

**Dudaría:** el cliente RI de la base tenía el CUIT con el dígito mal y la
venta arrancaba en «Factura A» con «El CUIT de la ficha no es válido»; era
del generador de la base y se arregló ahí (ver «La base»).

### 4. Pago partido

| | Teclas | Pantallas |
|---|---|---|
| Antes y después | producto → F2 3 Enter → Alt + P → 50000 (el débito se completa solo con el resto) → Ctrl + Enter → lote Tab cupón → Ctrl + Enter: **6** | 1 |

Bien: el segundo medio toma el resto solo. Ctrl + Enter sin lote ni cupón
lleva el cursor al lote, con el borde rojo. **Dudaría** porque no dice por
qué; con el cursor ahí se entiende. Se dejó.

### 5. Un corte a medida, cobrado

| | Teclas | Pantallas |
|---|---|---|
| Antes y después | «mdf 18» **Ctrl + Enter** (abre el corte) → largo Tab ancho Tab cant. Enter (otra medida) … → Ctrl + Enter (a la venta) → Ctrl + Enter (cobrar): **5** + las medidas | 1 + el corte |

El corte entra sin mouse y el plano se arma mientras se tipea.

**Arreglado:** cobrado, el aviso decía solo «PED-29004 cobrada: $ 51.750 en
efectivo» y el vendedor no sabía qué número de corte darle al cliente. Ahora
suma «**El corte CRT-1482 quedó en la cola del taller.**»
(`app/mostrador/actions.ts`; `despues/vendedor-5-cobrado-1280.jpg`).

### 6. Un presupuesto, por WhatsApp

| | Pasos | Pantallas |
|---|---|---|
| Antes | Alt + C cliente → producto → Alt + U (sale el PDF) → **Panel → Pedidos y presupuestos → Presupuestos → buscar el número entre 546 → abrirlo** → Alt + W: 4 teclas y 5 clics | 4 |
| Después | Alt + C cliente → producto → Alt + U → **Alt + W**: **4 teclas** | 1 |

**Arreglado:** el aviso «Presupuesto P-2026-2002 emitido.» trae **Avisar por
WhatsApp** (gratis, Alt + W) y «PDF para adjuntar»: abre el chat del cliente
con el mensaje y el enlace al PDF, y queda anotado que se avisó
(`app/mostrador/actions.ts`, `cobro.tsx`, `vista.tsx`;
`antes/vendedor-6-lista-1280.jpg` → `despues/vendedor-6-presupuesto-1280.jpg`).

**Dudaría:** en la lista de Presupuestos el recién hecho no aparece arriba:
van primero los «Aceptado» (es el orden de «por atender»). Con el botón en el
mostrador ya no hace falta buscarlo. La ficha del presupuesto dice
«Teléfono —» en Contacto aunque el WhatsApp sí usa el del cliente: queda.

### 7. ¿Hay stock en la otra sucursal?

| | Pasos | Pantallas |
|---|---|---|
| Antes | Panel → **¿Hay stock?** → esperar (6 s en `next dev`) → filtrar → mirar las dos sucursales: 3 clics y salir del mostrador | 2 |
| Después | en el mostrador, «mdf 18»: **0 teclas** | 1 |

**Arreglado:** cada resultado del buscador dice «114 disponibles acá · **112
en Aserradero**» (solo donde hay, sin lo reservado). Go lo trae en la
búsqueda (`enOtras`, `internal/mostrador/buscar.go`, prueba
`buscar_otras_test.go`) y la copia local del mostrador lo saca de su stock
por sucursal (`lib/mostrador/offline/use-copia-local.ts`;
`despues/vendedor-7-otra-sucursal-1280.jpg`).

### 8. Devolver algo de una venta de ayer

| | Pasos | Pantallas |
|---|---|---|
| Antes | «PED-28994» en el buscador → «No hay nada en el catálogo… Cargarlo a mano» → Panel → Pedidos → buscar → abrir → Devolver → 1 → Tab×3 → motivo → Tab Enter («De la caja») → Devolver: 9 | 3 |
| Después | «PED-28994» → **Enter** (abre la venta) → Devolver → … → Devolver: **6** | 2 |

**Arreglado:** el número de una venta (PED-…, con o sin guion) se reconoce
mientras se tipea: «**PED-28994 · María López 873** — Abrir para devolver o
anular · Entregado · 26/12/2026», y Enter abre la venta, con Devolver y
Anular (`app/mostrador/buscador.tsx`, `ventaPorNumero` en `actions.ts`;
`antes/vendedor-8-buscar-ped-1280.jpg` → `despues/vendedor-8-buscar-ped-1280.jpg`).

La devolución salió con su nota de crédito B y la caja bajó $ 1.640
(`antes/vendedor-8-devuelto-1280.jpg`). **Dudaría:** el aviso dice solo
«Devolución registrada.» (con «Ver la nota»); queda.

### 9. Cobrar una deuda con cheque

| | Teclas | Pantallas |
|---|---|---|
| Antes | Alt + C cliente Enter → Alt + R → elegir Cheque → Tab importe → Tab banco → Tab número → Tab fecha → **Enter en el último campo** (Ctrl + Enter no hacía nada): 8 | 1 |
| Después | igual, y **Ctrl + Enter cobra desde cualquier campo**; el botón lo dice | 1 |

**Arreglado** (`app/mostrador/cuenta-del-cliente.tsx`): como en la venta y en
el corte, Ctrl + Enter es cobrar. Si falta la fecha del cheque, lo dice el
campo (`despues/vendedor-9-recibo-1280.jpg`). REC-7648 por $ 500.000 y la
deuda de Jorge Martínez bajó de $ 5.576.150 a $ 5.076.150.

### 10. Cerrar la caja con una diferencia

| | Teclas | Pantallas |
|---|---|---|
| Antes y después | Alt + K → Tab Tab → contado → Enter → «qué pasó» → Enter → Enter («Cerrar el turno»): **6** | 1 |

Bien: «Falta $ 420» aparece al tipear y pide qué pasó antes de cerrar; el
cierre queda con su papel para imprimir.

**Arreglado:** cerrada la caja, el cursor quedaba en **el fondo del turno
nuevo**, y el Enter de costumbre volvía a abrir la caja a la noche. Ahora va
a **Imprimir el cierre** (`app/mostrador/caja.tsx`;
`antes/vendedor-10-confirmar-1280.jpg` → `despues/vendedor-10-cerrada-1280.jpg`).

**Dudaría:** Alt + K abre el panel con el cursor en «Ingreso o retiro»;
para cerrar son dos Tab. Se dejó: durante el día se usa más el retiro.

## Depósito (teléfono, 375 px)

El inicio del depósito: **Preparar pedidos**, **Recibir mercadería**, **Salir
a repartir** y **Corregir el stock**, y abajo lo que hay para entregar y
preparar (`antes/deposito-inicio-375.jpg`).

### 1. Ver qué hay para preparar hoy

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Preparar pedidos**: 1 | 1 |

Bien: los atrasados dicen «Atrasado · era para el 25/12».

### 2. Preparar un pedido

| | Toques | Pantallas |
|---|---|---|
| Antes y después | el pedido → **Preparar** → (juntar) → **Marcar listo**: 3 | 2 |

**Encontrado y arreglado** (`app/admin/pedidos/[id]/page.tsx`):

- «Qué lleva» mostraba el unitario y el subtotal de cada renglón: en el
  teléfono, tres líneas por renglón con plata que el depósito no maneja.
  Para quien no maneja plata ahora es **qué y cuánto**, con la cantidad
  grande; el total y el cobro siguen (el chofer cobra contra entrega)
  (`antes/deposito-2-pedido-375.jpg` → `despues/deposito-2-pedido-375.jpg`).
- **«Le faltó algo» aparecía en un pedido sin preparar**, con «se llevó 8»
  (`antes/deposito-3-le-falto-375.jpg`). Es para reponer sin cargo lo que el
  cliente reclama después de llevarse; el depósito, buscando cómo anotar un
  faltante, lo habría repuesto. Ahora aparece solo si algo ya salió (en
  camino, entregado o con remito).

### 3. Un faltante

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Corregir el stock** → filtrar → abrir la medida → **Cargar** → **Restar** → cantidad → **Faltante**: 5 | 2 |

**Arreglado:** al tocar **Restar** el cursor quedaba en el botón y lo tipeado
no entraba en ningún lado; ahora vuelve a la cantidad
(`app/admin/stock/ajuste-rapido.tsx`).

**Después:** se hizo «Falta algo» desde el pedido mismo (ver «Hecho después:
el faltante desde el pedido», abajo).

### 4. Un pedido para envío y la hoja de ruta

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Salir a repartir** → **Armar un viaje** → chofer y camión → **Sumar un pedido…** → **Imprimir la hoja de ruta**: 5 | 2 |

Bien: el viaje se guarda solo, la hoja de ruta sale con QR del recorrido,
casillas por renglón, firma y lo que hay que cobrar (`antes/deposito-4-hoja-de-ruta.jpg`).

**Dudaría:** «Sumar un pedido…» lista todos los envíos, listos o no, sin
decir cuáles están listos; en la parada sí lo dice («Listo para cargar» /
«Sin preparar»). Todos los envíos de la base caen en «Sin zona» (es de la
base de prueba).

### 5. Entregar con firma en el remito

| | Toques | Pantallas |
|---|---|---|
| Antes | **Abrir la gira** → **Despachar** → **Marcar entregado** → **Firmar el remito** → nombre, DNI, firma → **Confirmar la entrega** → **sin botón para volver**: atrás del navegador | 3 |
| Después | igual, y **Volver a la gira** | 3 |

**Arreglado:** la firma se abre con `?volver=` a la gira, pero el enlace solo
aceptaba pedidos y cortes: el chofer quedaba en la constancia sin cómo ir a
la parada siguiente (`app/firmar/[token]/volver.tsx`;
`despues/deposito-5-constancia-375.jpg`).

**Encontrado:** el aviso verde «quedó en camino… REM-1267» se queda abajo
tapando **Marcar entregado** mientras el dedo (o el mouse) está encima; en el
teléfono se va solo a los segundos. Se dejó.

### 6. Recibir mercadería contra la orden de compra

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Recibir mercadería** → N.º de remito → **Recibir** → corregir «Vino» → «Qué pasó» → **Confirmar la recepción** → **Sí, confirmar**: 4 | 2 |

Bien: «18 placas de 20 · faltan 2» y lo que falta queda esperando en la
orden (Stock dice «+2 en camino · 30/12»).

**Arreglado:** sin órdenes enviadas, «Recibir mercadería» llevaba a una
pantalla vacía que decía «Todavía no se cargó ninguna recepción» y nada más.
Ahora «**No se espera ningún camión.** Si llegó uno sin orden, avisale a
administración.» (`app/admin/recepciones/page.tsx`).

### 7. Un traslado a la otra sucursal

| | Toques | Pantallas |
|---|---|---|
| Antes | **Corregir el stock** → **Trasladar** → buscar → la medida → **tocar el campo** de la cantidad → cantidad → nota → **Mandar**: 6 | 2 |
| Después | **Pasar a la otra sucursal** (inicio, abre el traslado) → buscar → la medida → cantidad → nota → **Mandar**: 4 | 2 |

**Arreglado** (`app/admin/page.tsx`, `app/admin/stock/page.tsx`,
`dialogo-traslado.tsx`): la pastilla **Pasar a la otra sucursal** en el
inicio (para quien entra a Stock) abre el traslado con `?trasladar=1`; y
elegida la medida, el cursor va a su cantidad (se iba al diálogo). TRA-0001
quedó «En camino» con su comprobante (`despues/deposito-7-traslado-375.jpg`).

### 8. Marcar una rotura

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Corregir el stock** → filtrar → **Ver el detalle** → **Cargar** → **Restar** → 1 → **Rotura**: 5 | 2 |

Con el cursor de vuelta en la cantidad al tocar Restar (tarea 3). El aviso
dice «Casa Central: 115 → 114» con **Deshacer**.

**Dudaría:** en el teléfono la tarjeta de la medida viene plegada y −, + y
**Cargar** aparecen recién con «Ver el detalle»; el manual dice «tocá
Cargar». Se dejó.

## Aserradero (tablet 820 × 1180, con guantes)

### 1. Ver la cola del día

| | Toques | Pantallas |
|---|---|---|
| Antes y después | entra directo a **/taller**: 0 | 1 |

Bien: «En la máquina», «En cola» numerada con el primero en naranja,
«Terminados» plegados; todo a 56 px.

### 2. Empezar un corte

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Empezar** (el primero, naranja): 1, con Deshacer | 1 |

### 3. Marcar los pasos

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Hoja de corte** (otra pestaña) → tildar cada paso | 2 |

**Arreglado:** la hoja de corte es la que tilda pasos con guantes y medía
**44 px** (casillas y botones de arriba). En pantalla ahora 56, como el
taller; en papel no cambia (`components/cortes/hoja-de-corte.tsx`;
`antes/aserradero-3-hoja-820.jpg` → `despues/aserradero-3-hoja-820.jpg`).

**Dudaría:** la hoja se abre en otra pestaña y no tiene «Volver al taller»;
se vuelve cerrándola.

### 4. Placa fallada

| | Toques | Pantallas |
|---|---|---|
| Antes y después | el nombre del corte (abre la ficha) → **Se falló una placa** → **Sí, anotar**: 3 | 2 |

**Arreglado:** fuera de /taller el aserradero entra a la ficha del corte, y
ahí **Marcar terminado**, **Se falló una placa** y **Volver a la cola**
medían 48, la confirmación 44 y «Volver al taller» 44. El panel lleva
`data-taller` para ese rol: la misma regla de 56 px de /taller, también en
los diálogos (`app/admin/layout.tsx`; `antes/aserradero-5-fallada-820.jpg` →
`despues/aserradero-5-fallada-820.jpg`).

### 5. Terminar

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Marcar terminado** (en la tarjeta del taller o en la ficha): 1, con Deshacer | 1 |

### 6. Ver qué retazos quedaron

| | Toques | Pantallas |
|---|---|---|
| Antes y después | la ficha: «Lo que sobra», placa por placa | 1 |

**Quedó:** en un corte que se vende entero, los retales son del cliente y la
ficha lo dice. Guardar un retazo de la maderera es de quien entra a Retazos;
el aserradero no entra (es una decisión de roles, no se cambió).

### 7. El siguiente

| | Toques | Pantallas |
|---|---|---|
| Antes y después | **Volver al taller** → **Empezar** del primero de la cola: 2 | 1 |

## Contador (compu)

Entra directo a **Cierre del mes** en el mes a declarar (noviembre).

### 1. Ver el mes

| | Clics | Pantallas |
|---|---|---|
| Antes y después | 0: facturado neto, compras, IVA débito y crédito, a la vista | 1 |

### 2. Resolver los pendientes del cierre

| | Clics | Pantallas |
|---|---|---|
| Antes | **6 avisos antes de cerrar** → abrir cada uno: uno con **Resolver**, cinco sin nada | 1 |
| Después | lo mismo, y los cinco dicen **Lo arregla administración** | 1 |

El contador mira sin cambiar: los avisos llevan a pantallas donde no entra
(la configuración de ARCA, la ficha del cliente) y quedaban sin decir quién
los arregla (`app/admin/cierre/page.tsx`; `despues/contador-2-avisos-1280.jpg`).

**Quedó (es de `internal/reportes`, lo revisa otro agente):** «**Clientes con
Deudores en negativo**» se lee raro (es la cuenta del archivo del estudio);
«Saldos de IVA de arranque» lo carga administración en ARCA › configuración.

### 3. Bajar el paquete

| | Clics | Pantallas |
|---|---|---|
| Antes y después | **Todo el mes para el contador**: 1 (un .zip con 10 Excel, 1,2 MB, 4,7 s) | 1 |

### 4. Libro IVA ventas y compras

| | Clics | Pantallas |
|---|---|---|
| Antes y después | **ARCA e impuestos** → **Libro IVA ventas** → CSV / Excel / **Libro IVA Digital**: 3 | 2 |

**Encontrado:** con la base de prueba, el Libro IVA Digital estaba
**deshabilitado** por «CUIT del cliente que no es válido · 260»: el
generador inventaba el dígito verificador. Arreglado en el generador (abajo).
Con CUITs válidos, el .zip del Libro IVA Digital sale en 0,7 s.

### 5. El cruce con ARCA

| | Clics | Pantallas |
|---|---|---|
| Antes y después | **Libro IVA compras** → **Elegir archivo** → **Cruzar**: 3 | 1 |

**Encontrado y arreglado:** el cruce traía las facturas cargadas **hasta la
medianoche del último día** del archivo: las de ese día con hora quedaban
afuera y salían en «En ARCA, falta cargar acá» estando cargadas. Con las tres
diferencias sembradas, decía 3 faltantes; ahora dice las tres de verdad, una
en cada grupo, y 44 coinciden (`backend/internal/compras/mis_comprobantes.go`,
prueba `TestCruzarMisComprobantesIncluyeElUltimoDia`;
`antes/contador-5-cruce-1280.jpg` → `despues/contador-5-cruce-1280.jpg`).

### 6. Cerrar el mes

| | Clics | Pantallas |
|---|---|---|
| Antes y después | **Cerrar noviembre** → **Cerrar con 6 avisos**: 2 (unos 12 s con la rueda) | 1 |

**Arreglado:** cerrado, el encabezado seguía diciendo «6 avisos **antes de
cerrar**»; ahora «6 avisos quedaron al cerrar».

## La base

`mjbj volumen` ahora da CUITs con su dígito verificador (clientes RI y
proveedores, con la regla de `internal/cuit`) y carga el CUIT del emisor
(`backend/cmd/mjbj/volumen.sql`). Antes, la venta con factura A al cliente
RI se trababa, la devolución decía «Falta cargar el CUIT de la empresa» y el
Libro IVA Digital no se bajaba. Probado con una base nueva.

## Arreglos de paso

- El tablero de Pedidos avisaba «new Date() while prerendering» en cada
  visita (de ayer): la hora se lee después de la sesión
  (`app/admin/pedidos/page.tsx`).

## Lo que quedó, y cómo se arregló (27/12)

- **«Sumar un pedido…» del viaje**: los listos para cargar van primero, con
  ✓, en su grupo; los demás dicen «Sin preparar» o «Preparando»
  (`lib/reparto/sueltos.ts`, `app/admin/reparto/viajes.tsx`).
- **El aviso verde que tapaba «Marcar entregado»** en la gira: los avisos de
  avance del pedido y de «No se entregó» salen arriba también en el teléfono
  (`app/admin/pedidos/acciones.tsx`, `no-se-entrego.tsx`).
- **La hoja de corte sin «Volver al taller»**: para el aserradero la hoja se
  abre en la misma pestaña y trae **← Volver al taller**
  (`components/cortes/hoja-de-corte.tsx`).
- **Los avisos del cierre**: títulos y detalles en castellano llano («Clientes
  con saldo negativo en el archivo del estudio», «Falta el IVA de la última
  declaración jurada», …), con las mismas claves (`internal/reportes/cierre.go`).
- **La lista de Presupuestos**: lo hecho en la última media hora va arriba de
  todo, marcado **Recién hecho** (`ListarPresupuestos`); la ficha toma el
  teléfono del cliente si el presupuesto no tiene.
- **«Devolución registrada.»**: ahora «Devolución registrada: $ 1.640 en
  efectivo de la caja, con la Nota de crédito B 0003-…», armado en Go
  (`facturacion.TextoDeLaDevolucion`), en el panel y en el mostrador.
- **El traslado desde el inicio**: abierto con `?trasladar=1`, el parámetro se
  saca de la dirección; recargar ya no lo vuelve a abrir.

### Hecho después: el faltante desde el pedido

No era un botón sobre lo que ya existía: lo que falta está **reservado para el
mismo pedido**, y el ajuste «Faltante» no deja bajar el físico por debajo de
lo reservado. Se construyó como un proceso (migración 01220,
`backend/internal/faltantes`):

1. **Falta algo**, en cada renglón de «Qué lleva» mientras se prepara: cuánto
   (− y + grandes) y por qué (rota, no está, se contó mal, se vendió sin
   stock). Una transacción baja juntos el físico y la reserva del renglón
   (lo vendido sin stock no baja el físico), deja el movimiento con su motivo
   (entra en «¿Cuánto se perdió?») y la bitácora.
2. El pedido queda **Espera mercadería**: uno listo vuelve a preparando; no se
   marca listo, el tablero no ofrece el botón y el remito no deja salir lo que
   falta (lo demás sí).
3. Aviso al teléfono de quien lo vendió y de administración, y en «Para hoy»;
   la ficha trae el WhatsApp para el cliente ya escrito. Nada sale solo.
4. Se resuelve solo cuando entra mercadería en esa sucursal (recepción,
   traslado, ajuste que suma, otro pedido que se cancela), el faltante más
   viejo primero, con aviso al depósito; o a mano: **Traer de** la otra
   sucursal (un traslado), **Cambiar o sacar** (la corrección) o **Sacar lo que
   falta** si ya estaba cobrado (la devolución, que devuelve la plata).
5. Reponer dice «lo esperan N pedidos» y lo suma a lo que propone pedir.

Después (27/12): **todo lo que vuelve al galpón pasa por la misma
asignación** (`faltantes.Reponer`, en la transacción de cada uno): además de
la recepción, el traslado, el ajuste y la cancelación, ahora la devolución
con la mercadería al stock (del pedido sin factura, con factura y desde el
mostrador; también lo que deja de estar apartado en un acopio), la
corrección que baja una cantidad o saca un renglón, la anulación de la venta
del mostrador (que cierra sus propios faltantes), el remito anulado de un
pedido cancelado, la transferencia directa, el inventario que suma, la carga
en la ficha del producto, la existencia migrada de ISIS, la placa que vuelve
a la máquina y la nota de crédito del proveedor que se anula. Un pedido
**facturado y cobrado** tiene su **Sacar lo que falta** en la tarjeta
(antes había que ir a «Devolución» del encabezado y tipearlo): abre la
devolución sobre la factura con lo que falta ya cargado.

«Le faltó algo» (después de que salió) contaba lo pedido en vez de lo
llevado y tomaba un remito anulado como salida: con un remito de 3 sobre 8
ofrecía reponer 5 que no salieron. Ahora es lo pedido menos lo que queda por
entregar y lo devuelto (`lib/pedidos/faltantes.ts`). Los dos botones miran
cantidades distintas del mismo renglón y no se pisan.

Revisión del 27/12 (de solo lectura, comprobada con pruebas):

- **Lo libre de la sucursal se aparta en el acto**: físico 10, dos
  reservadas y una rota dejaba el pedido «esperando» con ocho en el estante
  y avisaba al vendedor. Ahora se da de baja la rota y se aparta otra; el
  faltante (y el aviso) es solo por lo que no hay.
- **El físico baja donde bajó la reserva** (cada sucursal lo suyo); lo del
  renglón sin reserva (lo que suma un corte) baja de la sucursal de salida.
- **La rotura no es costo de ventas**: el movimiento lleva documento
  «faltante» y el cierre lo asienta contra Diferencias de inventario con su
  texto («Rotura en el pedido PED-…»); la 01250 corrige los ya grabados.
- **Candados**: la fila del pedido se bloquea con `FOR NO KEY UPDATE` en
  todo el backend (con `FOR UPDATE`, Reponer —con el stock, escribiendo en
  el pedido que esperaba— y el remito, el faltante o la cancelación de ese
  pedido se trababan, 40P01); la cancelación y la anulación toman el stock
  de sus faltantes antes de cerrarlos; los que reponen reintentan
  (`plataforma.EnTransaccion`).
- **El remito toma el pedido antes de leer** lo que falta, y Reponer nunca
  aparta más que lo pendiente menos lo reservado.
- **El corte terminado y el retiro de una parte** no dejan «listo» (ni le
  avisan al cliente) un pedido que espera mercadería.
- **Traer de otra sucursal** manda el traslado a nombre del pedido (01251):
  al recibirlo, va a ese y no al más viejo de la medida.

## Pruebas

- `nice npx tsc --noEmit`: sin errores.
- eslint de lo tocado: sin avisos.
- vitest puntual: `acceso`, `atajos`, `casos-del-mostrador`,
  `mostrador-foco`, `mostrador-mes23`, `mostrador`, `presupuesto-mostrador`,
  `remito-firma`, `sin-acceso`, `taller-compras-clientes-mes23`,
  `cuentas-del-pedido`, `mostrador-offline`, `manual`: pasan.
- Go: `go build ./...`, `go vet` de `compras` y `mostrador`;
  `go test -p 1 -count=1` de `compras` (`-run MisComprobantes`) y
  `mostrador` (`-run Buscar`): ok.
- El generador, contra una base nueva: CUITs válidos y emisor cargado.
