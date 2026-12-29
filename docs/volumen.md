# El sistema con un año de datos

Hasta diciembre de 2026 ninguna pantalla se había visto con volumen real: la
base de producción casi no tiene datos. `mjbj volumen` arma, en una base de
pruebas, un año de una maderera de este tamaño, y con esa base se midió cada
pantalla del panel. Este documento dice cómo repetirlo, qué se encontró, qué
se arregló y qué conviene vigilar.

## Cómo generar la base

Es un subcomando oculto del binario (`backend/cmd/mjbj/volumen.go` y
`volumen.sql`). Solo corre sobre una base **vacía** cuyo nombre diga
«volumen»: un `DATABASE_URL` equivocado no le mete 28.000 pedidos a nadie.

```sh
# El Postgres de pruebas (contenedor mjbj-pruebas, puerto 55480).
CLAVE=$(docker inspect mjbj-pruebas --format '{{range .Config.Env}}{{println .}}{{end}}' | grep ^POSTGRES_PASSWORD= | cut -d= -f2-)
BASE=postgres://postgres:$CLAVE@127.0.0.1:55480
psql $BASE/postgres -c 'create database mjbj_volumen'
cd backend && go build -o /tmp/mjbj ./cmd/mjbj
DATABASE_URL="$BASE/mjbj_volumen?sslmode=disable" nice /tmp/mjbj volumen
```

Migra la base, da de alta siete usuarios del personal
(`volumen-admin@prueba.local`, `volumen-vendedor1..3`, `-deposito`,
`-aserradero`, `-contador`, todos con la clave `Volumen123`) y corre las
etapas de `volumen.sql`, cada una en su transacción, las grandes en tandas y
con una pausa entre tandas. Tarda unos dos minutos. Al terminar:
`drop database mjbj_volumen`.

Lo que queda, con fechas repartidas en los últimos 360 días (sin domingos,
de 8 a 18) y colgadas de `now()`, así «hoy», «el mes» y «Para hoy» siempre
tienen qué mostrar:

| Qué | Cuánto |
|---|---|
| Ventas del mostrador (con su clave, 3–4 renglones) | 25.000 |
| Pedidos (teléfono, tienda, presupuesto; los de las últimas dos semanas en curso) | 3.000 |
| Renglones de venta | 98.000 |
| Comprobantes (A a los inscriptos, B al resto, 440 notas de crédito) | 21.000 |
| Clientes (300 con cuenta corriente: buenos, regulares y morosos) | 1.500 |
| Productos / medidas | 1.000 / 4.000 |
| Recibos (cobros de la cuenta por quincena y señas de pedidos) | 7.600 |
| Cheques (cartera, depositados, acreditados, endosados, rechazados) | 2.000 |
| Cortes (con su despiece) | 1.500 |
| Facturas de proveedores (y sus pagos) | 600 |
| Movimientos de stock | 155.000 |
| Mensajes de WhatsApp (en 3.000 conversaciones) | 60.000 |
| Filas de bitácora | 300.000 |
| Turnos de caja (uno por día y sucursal; el de hoy abierto) | 620 |

Coherente donde importa: los saldos de la cuenta corriente los lleva el
disparador de `account_movements`, como en producción (el saldo de cada
cliente es la suma de sus movimientos), el arqueo de cada turno es el fondo
más el efectivo de ventas y recibos menos el retiro, cada factura suma sus
renglones con el IVA discriminado, y los números (pedidos, recibos, cortes,
remitos, presupuestos, facturas por tipo) van en orden de fecha. Todo sale de
`random()` con semilla fija: dos corridas dan los mismos datos.

## Cómo se midió

1. La API levantada contra `mjbj_volumen` en el puerto 8480, con la sesión
   de cada rol.
2. Un script que pide **todas las GET de los contratos** (`backend/api/*.yaml`,
   unas 280 que se pueden pedir sin datos de un formulario), con ids reales en
   las rutas, más 36 variantes con los parámetros que usan las pantallas
   (el tablero de Pedidos, el historial página 1 y 200, una búsqueda, el
   reporte del año y de hoy…). Cada una cuatro veces; vale la mediana de las
   tres últimas.
3. `auto_explain` (con `log_analyze` y `log_buffers`) en esa base sola, para
   ver el plan de toda consulta de más de 30–100 ms, y `EXPLAIN (ANALYZE,
   BUFFERS)` a mano para probar cada arreglo.

«Antes» es `main` antes de esta tanda; «después», con los arreglos. La
columna «con JIT» es la primera medición, con el JIT de Postgres prendido
como viene en la imagen (y en producción).

## Lo que se encontró y se arregló

### 1. El JIT de Postgres (lo más grande)

`postgres:18-alpine` trae el JIT prendido. Las consultas que arman los
fragmentos de venta (`fragmentos.SinCobrarDeLoQueSalio` y compañía) tienen un
costo estimado de millones por el tamaño de la expresión, pasan el
`jit_above_cost`, y Postgres compila con LLVM cientos de funciones antes de
leer una fila: «Me deben» del inicio del dueño tardaba 4 s, de los cuales 3,7
eran de compilar. **Las conexiones de la API y el worker van sin JIT**
(`plataforma.PoolCon`, `jit=off`). Es el arreglo que más pantallas tocó.

### 2. El plan genérico de las sentencias preparadas

pgx prepara cada consulta, y desde la sexta vez en una conexión Postgres
puede pasar a un plan genérico. Con los filtros opcionales que se usan en
todos lados (`$1 = '' OR ch.estado = $1`) el genérico estima una fila y arma
bucles anidados: la planilla de cheques pasaba de 100 ms a 1,8 s a la cuarta
descarga. Las conexiones van con
`plan_cache_mode=force_custom_plan`: cada consulta se planifica con sus
parámetros. Medido con diez vueltas por pantalla (el genérico aparece desde
la sexta), sin y con el ajuste:

| Pantalla | Plan genérico | Siempre a medida |
|---|---:|---:|
| `/admin/cheques` (Cheques) | 1.502 | 99 |
| `/admin/cheques/planilla` | 1.510 | 92 |
| `/admin/reportes/compras-y-ventas` | 918 | 87 |
| `/admin/cierre/paquete` | 9.134 | 5.879 |
| `/admin/pedidos?vista=tablero` | 88 | 248 |
| `/admin/cortes` | 126 | 211 |
| `/admin/cierre/asientos` | 2.046 | 2.775 |

Tiene su costo: planificar las consultas más grandes (el tablero de Pedidos,
la cola de cortes, los asientos) lleva de 80 a 160 ms cada vez, que con el
plan genérico se ahorraban. Se eligió igual: el genérico malo multiplica por
quince y aparece de golpe, a la sexta vez, sin que nadie lo vea en una
prueba; el costo de planificar es parejo y chico. Si alguna de esas
consultas grandes pesa, se la puede adelgazar (menos fragmentos repetidos) o
dejarle el plan cacheado a ella sola.

### 3. Consultas que recorrían el año entero

| Pantalla | Qué pasaba | Arreglo |
|---|---|---|
| Caja → turnos cerrados | Por cada turno de la página, cuatro recorridas de `orders` (ventas bajo lista, fiadas sin autorizar) y el cruce de **todos** los recibos del año con cada turno por un `LIKE 'Recibo ' \|\| numero` | Índices parciales; el recibo se busca por el número sacado del motivo, con índice (`caja.MovimientoDelRecibo`); las ventas del puesto por caja y hora |
| Caja → efectivo fuera de caja | El mismo `LIKE` por cada recibo del mes | El mismo índice |
| Inicio del dueño → ventas, Reportes de hoy/semana/mes | El neto y el costo de cada venta agrupaban los 100.000 renglones del año (Postgres no lleva el filtro de afuera dentro del `UNION ALL` de los renglones vendidos) | En períodos de hasta cien días, de cada hecho a sus renglones por índice (`reportes.renglonesDelHecho`); en los largos, como estaba |
| Pedidos (tablero y búsqueda), «Me deben», deuda del contador | El saldo sin cobrar se calculaba para los 28.000 pedidos | `fragmentos.PuedeQuedarSinCobrar` antes del saldo, con su índice |
| Pedidos (búsqueda del tablero) | Sin tope: «PED-2» devolvía 11.000 pedidos y 7 MB; sin búsqueda, 19 MB | Los 300 más nuevos (`pedidos.TopeSinVista`); el historial sigue por páginas |
| Bitácora → filtros | `SELECT DISTINCT entidad` sobre 300.000 filas | Salteando por el índice (CTE recursiva) |
| Productos → candidatos de baja | La última venta de cada producto, buscada de a un producto por todos sus renglones | Una pasada materializada |

Los índices van en la migración **01140** (`01140_indices_del_volumen.sql`):
ninguno cambia lo que devuelve una consulta, y ninguno toca columnas, así que
el espejo drizzle no cambia.

## Los tiempos

En milisegundos, la mediana de cada pantalla, con la base de un año. Están
las que pasaban de ~120 ms en alguna de las dos mediciones; el resto
(clientes, ficha con cuenta corriente, cheques en cartera, libro IVA del mes,
bandeja de WhatsApp, buscador del mostrador, pantalla del mostrador, stock,
bitácora, facturación) ya andaba por debajo de 100 ms y sigue igual.

| Pantalla (ruta de la API) | Con JIT | Antes | Después | Respuesta |
|---|---:|---:|---:|---:|
| `/admin/cierre/paquete` | 21749 | 9942 | 4223 | 1048 KB |
| `/admin/cierre/pendientes` | 9162 | 8821 | 4558 | 194 KB |
| `/admin/caja/turnos-cerrados` | 5665 | 6142 | 179 | 313 KB |
| `/admin/caja/turnos-cerrados?periodo=anio` | — | 4389 | 179 | 313 KB |
| `/admin/cierre/asientos-csv` | 3549 | 2576 | 2144 | 1317 KB |
| `/admin/cheques/planilla` | 1756 | 2548 | 94 | 255 KB |
| `/admin/cierre/asientos` | 3674 | 2522 | 2062 | 1509 KB |
| `/admin/contador/deudores-csv` | 12390 | 1936 | 1474 | 146 KB |
| `/admin/reportes/ventas?periodo=anio` | — | 1537 | 1565 | 13 KB |
| `/admin/facturacion/comprobantes/pagina?desplazamiento=10000` | — | 1190 | 1080 | 18 KB |
| `/admin/inicio/ventas` | 773 | 1095 | 359 | 3 KB |
| `/admin/pedidos` (sin vista: antes todo, 19 MB) | 1748 | 827 | 81 | 204 KB |
| `/admin/productos-candidatos` | 842 | 646 | 201 | 0 KB |
| `/admin/reportes/productos` | 2781 | 634 | 275 | 24 KB |
| `/admin/reportes/productos?periodo=anio` | — | 506 | 276 | 24 KB |
| `/admin/pedidos?busqueda=PED-2` | — | 455 | 96 | 204 KB |
| `/admin/reportes/reposicion/archivo` | 353 | 446 | 262 | 459 KB |
| `/admin/inicio/pendientes` | 418 | 437 | 226 | 3 KB |
| `/admin/reportes/ventas?periodo=hoy` | — | 412 | 32 | 13 KB |
| `/admin/reportes/ventas/archivo` | 793 | 397 | 196 | 6 KB |
| `/admin/cierre/resumen` | 515 | 397 | 241 | 1 KB |
| `/admin/reportes/ventas` | 796 | 383 | 184 | 13 KB |
| `/admin/bitacora/opciones` | 350 | 378 | 5 | 1 KB |
| `/admin/inicio/dueno` | 4080 | 355 | 184 | 1 KB |
| `/admin/reportes/reposicion` | 276 | 338 | 281 | 1990 KB |
| `/admin/precios` | 947 | 334 | 219 | 24 KB |
| `/documentos/precios` | 1077 | 327 | 314 | 320 KB |
| `/admin/reportes/sucursales/archivo` | 175 | 303 | 123 | 1 KB |
| `/admin/reportes/compras-y-ventas` | 250 | 297 | 93 | 40 KB |
| `/admin/caja/fuera-de-caja` | 224 | 255 | 9 | 10 KB |
| `/admin/reportes/sucursales` | 164 | 250 | 130 | 2 KB |
| `/admin/reportes/clientes-sin-comprar` | 224 | 231 | 245 | 65 KB |
| `/admin/pedidos?vista=tablero` (ver el plan genérico, arriba) | — | 171 | 245 | 422 KB |
| `/admin/stock?busqueda=placa` | — | 230 | 213 | 23 KB |
| `/admin/cortes` (ídem) | 130 | 148 | 215 | 87 KB |
| `/admin/precios?busqueda=roble` | — | 189 | 149 | 24 KB |
| `/admin/pedidos?busqueda=gonzalez` | — | 182 | 127 | 210 KB |
| `/admin/pedidos?vista=historial&pagina=200` | — | 179 | 131 | 34 KB |
| `/admin/bitacora?buscar=pedido` | — | 179 | 158 | 20 KB |
| `/mostrador/buscar?q=779000000&sucursal=…` | — | 162 | 146 | 0 KB |

Los inicios de cada rol, después: vendedor 68 ms, depósito 44, aserradero 6
(el del admin, arriba). La pantalla del mostrador, 35 ms; su buscador, 80.

## Lo que no se pudo medir

- **Next**: se midió la API, que es donde está la base. El render de cada
  página y el tamaño de lo que viaja al navegador no (no se levantó
  `next dev` ni `next build`, por la temperatura de la máquina). Las
  respuestas grandes de la tabla (el tablero de Pedidos con 420 KB, la
  reposición con 2 MB, los cheques con 1,2 MB) pesan también ahí.
- **Escrituras**: vender, cobrar, cerrar la caja y facturar con la base llena
  no se cronometraron una por una (los tests de concurrencia de cada paquete
  corren contra bases chicas). Lo que una venta lee para validar (precios,
  stock, cuenta del cliente) está indexado.
- **Concurrencia**: todo se midió de a una pantalla. Con el mostrador, la caja
  y el panel a la vez, lo que tarda segundos (el cierre del contador) ocupa
  una de las cuatro conexiones del pool de reportes durante ese tiempo.
- **El espejo drizzle** (`scripts/espejo-drizzle.ts`) no se corrió desde esta
  copia (no tiene `node_modules`); la 01140 solo suma índices, que el espejo
  no mira.

## Lo que conviene vigilar

- **El cierre del contador** ya no recorre la historia salvo en el reparto
  de los cobros (ver «El cierre del contador con años de historia», abajo):
  con tres años, el paquete tarda 6,7 s y no 20, y casi todo es el reparto.
- **El reporte de ventas del año** (1,6 s) y el de lo más vendido del año
  agrupan cien mil renglones; es lo esperable, y crece con el volumen del
  año, no con la historia.
- **Saltar muy adelante en Facturación** (`desplazamiento=10000`, la página
  200) tarda 1 s: el saldo de cada comprobante se calcula para todos los que
  se saltean. Nadie llega ahí a mano; si aparece, paginar primero por id y
  calcular el saldo después.
- **Lo que depende del catálogo y no del año**: el control de márgenes del
  inicio (`/admin/inicio/pendientes`, 230 ms), la grilla de precios (220 ms) y
  el buscador del mostrador sin resultados (150 ms, prueba tres variantes)
  recorren las 4.000 medidas. Con un catálogo de 10.000 se duplican.
- **Respuestas grandes**: las tres que viajaban enteras (cheques,
  reposición, cortes cerrados) se paginaron (ver «Las respuestas que crecían»,
  abajo). Las que quedan grandes lo son por diseño y tienen su techo: el
  libro IVA (524 KB) y los asientos (1,5 MB) son de un mes; los turnos
  cerrados (307 KB) van de a 30; «Para reponer» de Compras (216 KB) y la
  grilla de precios crecen con el catálogo, no con los años. Si un listado
  nuevo devuelve un arreglo sin `limite`, medirlo con esta base antes de
  darlo por bueno.
- **Una consulta nueva con fragmentos de venta**: si arma la expresión de
  saldos tres veces (como `SinCobrarDeLoQueSalio`), conviene filtrar antes
  con `PuedeQuedarSinCobrar`, y revisar su plan con un año de datos: el
  costo estimado enorme despista al planificador (el tablero recorría los
  1.500 clientes por cada pedido hasta que el cliente se buscó por su clave).

## Las respuestas que crecían (23/12/2026)

Con la base de un año se pidieron las 149 GET del panel sin datos en la ruta
y se miró el tamaño de cada respuesta. Tres viajaban enteras y crecían sin
techo (cada cheque, cada medida y cada corte retirado de la historia), y se
cortaron del lado de Go sin cambiar lo que se ve primero. Medido como
arriba (API en el puerto 8580 contra `mjbj_volumen_pag`, mediana de tres
después de una de calentamiento):

| Respuesta | Antes | Después |
|---|---:|---:|
| `/admin/cheques` (sin estado: era todo) | 160 ms · 1176 KB | 118 ms · 192 KB |
| `/admin/cheques?estado=vivos` → `al-dia` (lo que abre la pantalla) | 136 ms · 366 KB | 91 ms · 192 KB |
| `/admin/cheques/terminados` → `/buscar?grupo=terminados` | 111 ms · 17 KB | 105 ms · 17 KB |
| `/admin/cheques/buscar?grupo=quietos` (nuevo) | — | 88 ms · 18 KB |
| `/admin/cheques/buscar?busqueda=galicia` (nuevo) | — | 94 ms · 17 KB |
| `/admin/cheques/buscar?mes=2026-11` (nuevo) | — | 92 ms · 18 KB |
| `/admin/cheques/planilla` (la cartera entera) | 134 ms · 254 KB | 145 ms · 254 KB |
| `/admin/cheques/planilla?mes=2026-11` (nuevo) | — | 73 ms · 17 KB |
| Cheques informados de un cliente, al abrir un cobro | 136 ms · 366 KB | 8 ms · 0 KB |
| `/admin/reportes/reposicion` | 430 ms · 1989 KB | 455 ms · 38 KB |
| `/admin/reportes/reposicion?dias=90` | 528 ms · 1991 KB | 537 ms · 38 KB |
| `/admin/reportes/reposicion?busqueda=fenolico` (nuevo) | — | 355 ms · 55 KB |
| `/admin/cortes?estado=retirado` | 58 ms · 660 KB | 13 ms · 26 KB |
| `/admin/cortes?busqueda=CRT` | 449 ms · 788 KB | 332 ms · 116 KB |
| `/admin/cortes` (el tablero, sin cambios) | 422 ms · 89 KB | 361 ms · 89 KB |

- **Cheques.** La pantalla pedía los vivos enteros: con un año, 616, de los
  que 316 eran depositados o endosados con la fecha de pago de hace más de
  90 días que nadie marcó como acreditados (`cobros.Quietos`). Ahora abre
  con el resto (`estado=al-dia`: lo informado, la cartera entera, lo que
  espera un reclamo y lo depositado o entregado de los últimos 90 días),
  con los quietos plegados y de a 30, como los terminados. Un buscador y un
  selector de mes de pago preguntan a la base (`/admin/cheques/buscar`:
  número, banco, librador, cliente, proveedor o recibo; el mes en hora
  argentina) y muestran lo que coincide, vivo o terminado, con la suma: es
  como mira el contador, por mes. Con un mes elegido, el CSV baja ese mes
  (`planilla?mes=`). `/admin/cheques` sin estado ya no devuelve todo
  (era 1,2 MB): devuelve lo de `al-dia`. El cobro pedía la cartera viva para
  contar los cheques informados de un cliente: ahora pide `estado=informado`.
- **Reposición.** La cuenta es la misma y el archivo (Excel y PDF) sigue
  llevando todo, pero a la pantalla le va solo lo que muestra
  (`reportes.PantallaReposicion`): «Para comprar» de a 30 (911 medidas con
  un año), los 40 que más se venden, cuántas no se vendieron y una orden de
  compra por proveedor armada en Go con todo lo que hay que comprar (antes,
  en Next, con las 4.000 filas). El buscador busca en todas las medidas y,
  buscando, muestra también las que no se vendieron. El tiempo no baja: es
  armar el reporte (dos consultas sobre 4.000 medidas y los renglones del
  período); lo que baja es lo que viaja y lo que Next renderiza.
- **Cortes.** El tablero ya traía de lo cerrado solo lo de hoy. Buscando o
  filtrando por retirado o cancelado, trae de lo cerrado los 50 que
  cambiaron último (`cortes.TopeDeCerrados`); lo que está en la cola o
  terminado sale siempre entero. Con la columna llena, dice «los más
  recientes». Un corte viejo se encuentra por su número.

No hizo falta ninguna migración: los filtros nuevos van por índices que ya
estaban (`cheques_estado_idx`, `cheques_fecha_pago_idx`) o sobre pocas
filas. Lo visual (las tres pantallas a 375 px) no se miró con el navegador:
esta tanda no levantó `next dev`.

Para volver a medir: generar la base como arriba, levantar la API contra
ella y recorrer las pantallas; `ALTER DATABASE mjbj_volumen SET
session_preload_libraries = 'auto_explain'` (con `auto_explain.log_analyze`)
deja en el log del contenedor el plan de cada consulta lenta.

## El cierre del contador con años de historia (23/12/2026)

Con un año, el paquete del contador, los pendientes, los asientos y los
deudores tardaban de 1,5 a 4,5 s, y sumaban la historia desde el principio:
cada año más los hacía crecer en línea recta. Se midió cada etapa, se
arregló lo que dependía de los años y se dejó dicho lo que todavía depende.

### Cómo se midió

- La base de un año (`mjbj volumen` sobre `mjbj_volumen_cierre`) y una de
  **tres**: la misma, copiada dos veces hacia atrás (364 y 728 días, el
  mismo día de la semana) con ids nuevos, números de pedido, recibo y
  factura corridos y las referencias entre ellos reescritas (84.000 ventas,
  63.000 comprobantes, 23.000 recibos). La copia se hizo con un script de
  una vez, fuera del repo: no hace falta para repetir lo de un año.
- `internal/reportes/volumen_cierre_test.go` (solo con `MJBJ_VOLUMEN_CIERRE`,
  la URL de la base): cada etapa cronometrada (`TestVolumenDelCierrePorEtapa`),
  las partes de los asientos del mes y de la historia, y con
  `MJBJ_VOLUMEN_EXPLICAR=<ms>` el plan de cada consulta lenta en el registro
  del contenedor (auto_explain).
- Los tiempos son de Go llamando a cada función, con el pool como el de la
  API (sin JIT, plan a medida), segunda vuelta, en la misma máquina para el
  antes y el después. Son más altos que los de la API de arriba (la máquina
  estaba más cargada); lo que vale es la comparación.

### Los tiempos

En segundos. «Meses cerrados»: todos menos los dos últimos (en la de tres
años, también con un mes abierto en el medio: ver abajo).

| | 1 año, antes | 1 año, después | 3 años, antes | 3 años, después | 3 años con meses cerrados, antes | después |
|---|---:|---:|---:|---:|---:|---:|
| Paquete del mes (noviembre) | 6,6 | 2,8 | 20,5 | 6,8 | 27,0 | 6,7 |
| Pendientes del cierre | 5,2 | 2,9 | 12,4 | 8,4 | 16,5 | 4,9 |
| Asientos del mes | 2,4 | 1,4 | 5,5 | 4,0 | 7,3 | 4,3 |
| Deudores (CSV) | 1,7 | 1,3 | 4,1 | 4,1 | 5,3 | 4,2 |
| · el reparto de los cobros, adentro de cada uno | 1,4 | 1,1 | 3,6 | 3,6 | 3,8 | 3,8 |
| · las existencias al cierre (en el paquete) | 0,7 | 0,1 | 10,0 | 0,1 | 12,8 | 0,1 |

Con un mes abierto en el medio de los cerrados, los pendientes suman desde
ese mes: 7,5 s en vez de 4,9.

### Qué se hizo

1. **Los asientos de un mes leen el mes** (01170). Los cobros sin recibo
   eran los 23.000 del año con sus subconsultas, para decidir en Go cuáles
   caían en el mes: ahora solo los que tienen alguna fecha desde el
   principio del período (`reportes.pagosConAlgoDesde`, una rama por fecha,
   cada una con su índice), unidos a `payments` (con un `IN` en el `WHERE`,
   un mes viejo con tres años pasaba los dos minutos). El costo de lo vendido
   de un mes va de cada hecho a sus renglones por índice, como los reportes
   de un período corto. Los cheques que no son del mostrador filtran el
   principio del mes por el índice del cambio de estado.
2. **Los avisos del cierre suman desde el último mes cerrado** (01171,
   `reportes/saldos.go`). El mayor de Deudores contra el listado, la Caja,
   el Banco y los Valores en negativo, y la Caja de antes del mes con la regla
   «deposito_de_efectivo» en «lo_que_hay», sumaban los asientos desde el año
   2000: los pendientes armaban la historia dos veces y, con «lo_que_hay»,
   cada mes la armaba otra vez. Ahora se arma una vez (los de Deudores salen
   de la misma pasada) y lo acumulado hasta el fin de un mes cerrado queda en
   `saldos_de_apertura`.
3. **El paquete lee los hechos de las cuentas una vez** (`loteDeEventos`):
   repartía hasta el fin del mes para los asientos y hasta ahora para los
   deudores, cada vez leyendo todo.
4. **Las existencias al cierre** suman de una vez lo movido desde el cierre,
   en vez de restar por cada fila de stock todos los movimientos de su
   medida: era lo que más crecía (de 0,7 s a 10 s con tres años).

### Por qué los números son los mismos

- **La foto del cierre** (`TestVolumenFotoDelCierre`): con el código de
  antes se sacó todo lo que el cierre le da al estudio —asientos guardados y
  calculados de los dos circuitos, pendientes, cada planilla del paquete,
  deudores de los dos listados— para cinco meses (el primero, uno con
  historia y meses cerrados antes, uno cerrado después de un hueco, el último
  cerrado y el en curso), y el código nuevo da lo mismo byte a byte. En la
  base de un año, cuatro escenarios: sin meses cerrados, con «lo_que_hay»,
  con meses cerrados y un hueco, y las dos cosas; en la de tres, sin y con
  meses cerrados. Dos diferencias que no son números: los asientos empatados
  en el mismo día e instante del mes en curso salen en otro orden (los cobros
  sin recibo salían en el orden físico de la tabla, que cambia con cada
  UPDATE; ahora van por `created_at, id`), y los deudores empatados ya
  salían en otro orden de una corrida a otra con el código de antes (vienen
  de un mapa).
- **Lo acumulado sigue la misma suma**: `plegar` sigue la de
  `SaldoDeCuenta` donde quedó, con los mismos `float64` en el mismo orden (los
  asientos de un mes van todos antes que los del siguiente en el diario).
  `TestSaldosDeAperturaDanLoMismo` lo compara con `==` contra sumar desde el
  principio: sin meses cerrados, con un hueco, el mes guardado, uno con
  historia previa, el mes en curso, una liquidación de tarjeta cargada después
  con fecha vieja, un mes reabierto con un gasto nuevo y vuelto a cerrar, y la
  regla cambiada; y que lo guardado de verdad se usa.
- **El lote reparte igual**: `TestElLoteReparteIgual` (y su versión con un
  año) compara campo por campo el reparto del lote con el leído de nuevo.
- `internal/cuadre`, `internal/reportes` y `internal/cobros` pasan enteras.

### Cuándo lo guardado deja de servir

Solo se guarda hasta un mes cerrado y solo si **todos** los meses desde el
primero con movimientos están cerrados: lo de un mes cerrado no se puede
cargar, cambiar ni anular (los triggers de la 00221). La huella lleva el
binario (otro despliegue lo vuelve a armar una vez), todas las reglas
(`site_settings`), cuándo se cerró cada mes (reabrir borra lo de ese mes por
el cascade; reabrir y volver a cerrar otro anterior cambia la huella) y lo
que se puede cargar después con fecha de antes sin que ningún trigger lo
frene: la liquidación de la tarjeta (su fecha la elige quien la carga), el
cobro que Mercado Pago acredita con fecha anterior y una factura o un cobro
de factura con fecha vieja. Si algo cambia, se vuelve a sumar y se guarda de
nuevo.

Lo que la huella no ve: un asiento de un mes cerrado que cambie por algo
posterior. Los asientos se arman con el reparto hasta el fin del período que
se mira, y el reparto mira cada recibo con lo que pasó hasta su fecha: con
la base de un año, los doce meses dan lo mismo con el reparto hasta su fin
que con el de hoy (`TestVolumenAsientosYHastaDelReparto`). Si eso cambiara
algún día, lo guardado seguiría siendo lo que sumaba el cierre al guardarlo.

### Lo que queda

- **El reparto de los cobros sigue recorriendo la historia** (1,1 s con un
  año, 3,6 s con tres): es el FIFO de cada cuenta desde el primer hecho, y
  todo lo del cierre lo usa (los asientos del mes, los pendientes, los
  deudores). Ahora es casi todo lo que tardan. Para que dependa del período
  habría que guardar el estado de cada cuenta al cierre de un mes (las
  señas abiertas de cada recibo, lo pasado del B, los movimientos de
  Deudores) y repartir desde ahí; o, más simple, guardar el resultado de las
  cuentas que no se movieron desde el último mes cerrado. Su SQL
  (`cobros.CargarEventos`) es el 80 %: la rama de los cobros sin recibo y la
  del pase al facturar, con una subconsulta por fila.
- **Los deudores** son la deuda de hoy: dependen de las cuentas abiertas, no
  del período. Fuera del reparto tardan 0,2–0,4 s.
- **Un mes viejo** cuesta más que uno reciente (1,8 s los asientos de un mes
  de hace tres años): los cobros candidatos son los que tienen alguna fecha
  desde el principio del mes, y de un mes viejo son casi todos.
- **Con «lo_que_hay», la Caja de antes del mes deja afuera el último día del
  mes anterior** (suma hasta el día anterior al primero, a las 0): los
  depósitos del mes salen de una Caja sin lo cobrado ese día. Ya era así; no
  se tocó para no mover un número. Hay que decidir si se arregla (cambiaría
  los asientos de los meses abiertos con esa regla).

## Un mes cerrado no cambia (23/12/2026)

Lo guardado hasta el último mes cerrado (`saldos_de_apertura`, arriba) solo
vale si lo de un mes cerrado no cambia. Una revisión probó que sí cambiaba:
escrituras que llegan después del cierre con fecha de ese mes, o fechas de
asiento que salían de columnas que cambian después. El atajo se apagó, se
arreglaron los caminos (01180 y 01181) y se volvió a prender.

La regla es la de la 00320 con la venta: **lo que llega tarde va al primer
mes abierto, y lo que ya cayó en un mes cerrado se queda ahí**. Contablemente
es el ajuste en el período siguiente: el estudio ya presentó el mes, y lo que
falta tiene que aparecer en algún archivo (antes no estaba en ninguno: ni en
el congelado del mes cerrado ni en el del siguiente).

### Cada camino

| Camino | Qué pasaba | Qué hace ahora |
|---|---|---|
| Venta sin conexión que sincroniza después del cierre (`mostrador/venta.go`) | El pedido, su historial y la caja con la hora del mostrador (hasta 7 días atrás) y el cobro con `cobrada_at` (sin acotar): el cobro caía en el mes cerrado y la venta (00320) en el abierto | El pedido y su historial van al primer instante del primer mes abierto; `cobrada_at` guarda la hora de verdad (la caja la usa para el turno). El cobro tiene su fecha de asiento guardada (`payments.asentado_at`, ver abajo) |
| CAE recuperado de ARCA con la fecha original (`facturacion.recuperar` → `fechaDeArca` → `guardarCAE`) | La factura del mes cerrado recibía CAE con fecha de ese mes y entraba a sus asientos | `invoices.fecha_asiento` (trigger): la de ARCA, salvo el comprobante que recibe el CAE con su mes ya cerrado, que va al primer mes abierto. `fecha_emision` no se toca (libro IVA, QR, PDF). El cierre del mes abierto avisa **Autorizados después del cierre** («Hay un comprobante del mes cerrado que recibió el CAE después: revisalo») |
| Nota de crédito que recibe el CAE más tarde (`alDia` la pasa a hoy; `cobros.FechaDelTramo`) | El tramo devuelto se asentaba con la fecha de la nota y se mudaba del mes cerrado | `payment_refunds.asentado_at`: cuando la nota cambia de fecha (o se da de baja) con el tramo en un mes cerrado, el tramo se queda; si caería en uno cerrado, va al primer abierto |
| Reintegro entero fechado con `payments.updated_at` (lo tocan `pedidos/unir.go` y `unir_correo.go`) | Unir un pedido a una ficha mudaba el reintegro a hoy | `payments.reintegrado_at`: la primera vez que pasa a reintegrado (de `updated_at` para lo que ya estaba) |
| Cobro sin recibo: su fecha salía de `acreditado_at`, `cobrada_at`/`created_at` del pedido, `conciliado_at` o `created_at` | El aviso tardío de Mercado Pago con una acreditación vieja caía en el mes cerrado; una acreditación nueva de un pago ya asentado lo sacaba | `payments.asentado_at` (trigger, y el de `orders` si cambia la fecha del pedido): la misma fórmula, fijada; la de un pago ya asentado en un mes cerrado no se mueve, la que caería en uno cerrado va al primer abierto |
| Mercado Pago que reaplica un pago reintegrado o rechaza uno aprobado de un mes cerrado (`pagos.Acreditar`, `Decidir`) | El cobro o el reintegro desaparecía del mes cerrado | Frena con el candado del mes (MJ001): es un hecho de hoy que el sistema no sabe asentar, y alguien lo mira |
| Movimientos de caja de un turno ya arqueado (`venta.go`, `MovimientoDiferido`, `AsignarReciboAlTurno`, `AsignarVentaAlTurno`) | Entraban con la hora de entonces (`created_at` o `declarado_at`) y cambiaban el sobrante o faltante del arqueo de un mes cerrado | `created_at` y `declarado_at` guardan la hora de verdad (la pantalla de Caja muestra el turno como se contó). Si esa hora cae en un mes cerrado, `cash_movements.asentado_at` (trigger, 01190) es el primer instante abierto: el arqueo del turno no lo cuenta en los asientos (queda como se mandó) y en esa fecha va un **Ajuste del arqueo de un mes cerrado** por lo que el movimiento explica del sobrante o faltante (`reportes.asientosDeCaja`). Los asientos que salen de un movimiento (el retiro al banco, la extracción, lo de Movimientos a imputar) van con `coalesce(asentado_at, created_at)` |
| Liquidación de la tarjeta con fecha elegida (`CargarLiquidacion`) | Entraba con fecha del mes cerrado (la huella la detectaba y descartaba lo guardado, pero el mes cambiaba) | No entra (MJ001), como un gasto |
| Movimiento manual de la cuenta de un cliente con fecha (`clientes.MovimientoManual`, hasta un año atrás) | El comentario decía que lo frenaba la 00221; no había trigger | No entra (MJ001) |
| Cheque del mostrador: su cambio de estado se asienta con la fecha de la primera factura del pedido y su circuito pasa al blanco cuando se factura (`fragmentos.FechaDelCheque`, `CircuitoDelCheque`) | Facturar hoy una venta del mes cerrado mudaba el rechazo o la acreditación de su cheque de fecha y de archivo | Al cerrar un mes se fijan la fecha y el circuito de cada cambio de estado que **hoy cae en ese mes** (`cheque_estados.asentado_at`, `asentado_circuito`); lo que cae después (su factura es de un mes abierto) sigue vivo, y su fecha de hoy nunca cae en un mes cerrado (`FechaDelChequeSinFijar` la corre al primer instante abierto: la factura sin CAE que se da de baja la devolvía al mes cerrado). Si hoy da otro circuito, `asientosDeCheques` asienta en la fecha de hoy lo fijado al revés y lo de hoy: «Ajuste del mes cerrado». Al cerrar el mes de ese ajuste, queda fijado (`cheque_estados.ajustes_fijados`) y el próximo sale del último. Reabrir un mes suelta lo fijado en él |
| Reintegro: `payments.reintegrado_at` se fijaba la primera vez y no se borraba al volver a aprobado | El pago reintegrado, reaplicado y reintegrado de nuevo quedaba con la fecha del primero, de un mes ya cerrado | Al salir de reintegrado se borra; al entrar se fija de nuevo, en el primer mes abierto (01190) |
| El paquete de un mes cerrado, armado de nuevo (`paquete.chequesDelMes`) | Listaba los cheques con el circuito y el estado de hoy: la venta facturada después metía su cheque en el listado del mes cerrado | Lista los cheques como estaban al terminar el mes: el circuito con las facturas emitidas hasta entonces (`fragmentos.CircuitoDelChequeAl`), el estado del último cambio de antes y solo los que ya existían |

Lo que ya frenaba la 00221 sigue igual: gastos, facturas y pagos de
compras, la anulación de un recibo y la baja de una factura. Lo demás que se
revisó escribe con `now()` y no puede caer en un mes cerrado (el mes en curso
no se cierra): los recibos y su anulación, los cobros de factura, los
cambios de estado de los cheques, los ajustes de stock, los movimientos de
proveedores, las devoluciones y sus reintegros, la caja fuerte.

### Reabrir el mes

Reabrir un mes (`CerrarElMes` con `cerrar` en falso) es lo que hace el
contador para rectificarlo. Desde la 01190 devuelve lo que se corrió: las
facturas (`fecha_asiento`), los cobros sin recibo (`asentado_at`), los
tramos de las devoluciones y los movimientos de caja cuya fecha de verdad
cae en ese mes, y lo que se quedó en él con su fecha ya en otro, vuelven a
la fecha que tendrían sin el cierre (trigger `meses_cerrados_al_reabrir`,
con `mjbj.recalcular_asiento` para que los triggers de las fechas lo
dejen). Lo que ya cayó en otro mes cerrado se queda. Así las dos respuestas
del contador (rectificar el mes o asentar en el abierto) salen sin tocar la
base a mano.

### La garantía

`TestUnMesCerradoNoCambia` (`internal/cuadre/mes_cerrado_test.go`): una
semana de la maderera hecha con los servicios de verdad (ventas fiscales y
sin factura, a cuenta, con débito y con cheques, una anulada, un cobro a
cuenta con cheque, una devolución cuya nota queda sin CAE, cobros de
Mercado Pago aprobados y reintegrados, el arqueo con faltante, una factura
cuyo CAE se pierde en el camino), corrida entera al último día del mes
anterior. Se cierra ese mes y, después de cada escritura que llega tarde
(las de la tabla, más un cheque del mes que rebota hoy, un cobro, una venta
del mes cerrado que se factura hoy y el paquete del mes abierto):

- los asientos del mes cerrado armados de nuevo son los congelados, los dos
  circuitos, byte a byte (lo que se le mandó al estudio);
- lo acumulado hasta el fin del mes cerrado y hasta el fin del mes en curso,
  con lo guardado, es lo mismo que sumar desde el principio (`==`,
  `reportes.RevisarElAtajo`);
- el mes abierto cuadra con lo de verdad: la Caja de los libros (los dos
  circuitos, desde el principio) es lo contado en el cajón, y Deudores
  (1.1.03) es la columna «Con CAE» del listado de deudores del contador
  (`CsvDeudores`). Un mes cerrado quieto no alcanza: la 01180 lo dejaba
  quieto contando dos veces en el abierto el efectivo que llegaba tarde a un
  turno arqueado.

Desde la 01190 la semana también trae una venta de la cola sin turno, un
recibo en efectivo que no entró a ningún turno, un ingreso sin conexión, un
pago de Mercado Pago reintegrado y reaplicado ese día, y una venta con
cheque facturada sin CAE antes del cierre; después del cierre se asignan al
turno arqueado la venta y el recibo, el pago se reintegra de nuevo y la
factura sin CAE se da de baja. El paquete del mes cerrado armado de nuevo
tiene que listar los mismos cheques. Al final el contador reabre el mes
(lo corrido vuelve a su fecha), lo cierra otra vez y todo sigue igual.
Antes de la 01190 fallaba en la Caja del abierto ($ 45.980 de más con la
venta de la cola, $ 104.960 con las cuatro), en la pantalla de Caja (el
turno con un sobrante de $ 104.660 en vez del faltante de $ 300), en el
segundo reintegro (el mes cerrado cambiaba), en la baja de la factura sin
CAE (el ajuste del cheque entraba en el mes cerrado), en los cheques del
paquete y al reabrir.

Con las fechas de asiento neutralizadas (`mes_esta_cerrado` en falso y
`primer_instante_abierto` como identidad) la prueba falla en la venta sin
conexión (la Caja del mes cerrado se movía $ 45.980), en el CAE recuperado
(Deudores se movía $ 145.200) y en la nota con CAE tardío.

### Lo que cambia en los números

- **Meses abiertos: nada**, salvo lo que llega tarde, que ahora aparece en
  el primer mes abierto en vez de perderse. Las columnas nuevas se llenaron
  con la misma fórmula que se leía (`asentado_at`, `reintegrado_at` desde
  `updated_at`), así que lo que ya estaba da lo mismo.
- **Lo que ya estaba mal en la base**: el comprobante cuyo CAE llegó
  (`arca_log`) después de cerrado su mes pasa a `fecha_asiento` del primer
  mes abierto, y el cheque del mostrador de un mes ya cerrado queda fijado
  como está hoy. En producción no hay CAE todavía (falta el certificado), así
  que no mueve nada.
- `TestSaldosDeAperturaDanLoMismo` cargaba una liquidación con fecha de un
  mes cerrado para ver la huella cambiar: ahora no entra.

### Lo que no se cubrió
- **Reabrir no devuelve la venta** de la cola que llegó con su mes cerrado:
  el pedido nace con `created_at` en el primer mes abierto (`venta.go`) y
  la regla de la 00320 no lo vuelve a mirar. Su cobro sí vuelve. Tampoco
  `payments.reintegrado_at`: la fecha de verdad del reintegro no se guarda
  aparte (es `now()`, que nunca cae en un mes cerrado).
- ~~**El retiro sin conexión de un turno ya arqueado**~~ (resuelto, ver
  abajo, «El retiro que llega con el turno ya contado»).

- **Rehacer una B como A** (`facturacion/rehacer.go`) pasa a la A los cobros
  de la B sin recibo (`invoice_payments`, los de antes de los recibos):
  el asiento de un mes cerrado cambia el nombre del comprobante en el
  concepto. No cambia importe, cuenta ni fecha: las sumas (y el atajo) dan
  igual.
- El cheque de un **recibo** (no del mostrador) no se fija al cerrar: su
  fecha es la del cambio de estado y su circuito el del reparto guardado, que
  no cambian.
- Una escritura nueva que deje una fecha en un mes cerrado sin pasar por
  esto. La revisión de lo cerrado (`revision_de_cerrados`, 01290) mira lo
  cargado después con fecha de antes como segunda línea y muestra el mes
  como «cerró distinto», y la prueba es donde se suma. Desde la 01290,
  `saldos_de_apertura` suma los asientos congelados: un motor nuevo no
  mueve lo cerrado, y lo que calcula distinto entra como ajuste en el
  primer mes abierto (docs/cuadre-de-los-numeros.md, «Un mes cerrado no
  cambia, aunque cambie el sistema»).

### El retiro que llega con el turno ya contado (23/12/2026, sin migración)

Una revisión lo anotó leyendo el código y la prueba lo confirmó
(`TestElRetiroTardioSeCuentaUnaVez`, `internal/cuadre/retiro_tardio_test.go`):
turno con fondo de $ 20.000 y una venta de $ 45.980 en efectivo, un retiro
de $ 30.000 sin conexión, el cierre contando $ 35.980 (lo que de verdad
quedó) y después la cola sincroniza el retiro. El arqueo no lo cuenta (T3,
hallazgo 9), así que su faltante de $ 30.000 es esa plata, y además:

| Destino | Caja de los libros | Lo de verdad | Diferencias de caja |
|---|---|---|---|
| Al banco | $ 5.980 (el faltante y el asiento Banco a Caja) | $ 35.980 | $ 30.000 de pérdida |
| A la caja fuerte | $ 35.980 (el faltante; la caja fuerte es la misma Caja) | $ 65.980 | $ 30.000 |
| Otro (Movimientos a imputar) | $ 5.980 | $ 35.980 | $ 30.000 |

La caja fuerte lo recibía bien, una vez. No dependía del cierre del mes.

Ahora, como el ingreso que llega tarde a un turno de un mes cerrado (01190),
el arqueo no cambia (la pantalla lo muestra como se contó) y
`reportes.asientosDeCaja` asienta un **Ajuste del arqueo: retiro que llegó
después de cerrar** por el retiro (Caja contra Diferencias de caja), en la
misma fecha que el asiento del retiro (`coalesce(asentado_at, created_at)`:
si el turno es de un mes cerrado, los dos van al primer mes abierto, y al
reabrirlo vuelven juntos). Lo reconoce `salioAntesDelArqueo`: monto
negativo, `created_at` después del cierre y `declarado_at` antes. La
pantalla de Caja dice **Llegó después de cerrar: retiro de $ 30.000**
(`Movimiento.llegoDespues`).

Los otros caminos que llegan tarde a un turno arqueado:

- **El gasto o el pago a un proveedor en efectivo cargado desde el panel
  con la fecha de un turno ya cerrado** (`compras.turnoDelGasto`): los
  libros cuadraban, pero entraba con la hora del turno y borraba el
  faltante de una caja ya contada (`TestElGastoTardioNoCambiaElArqueo`: el
  faltante de $ 12.000 pasaba a cero). Ahora entra como el retiro de la
  cola (`compras.horasEnElTurno`: la hora en que llega y la del turno en
  `declarado_at`), y el mismo ajuste lo cuenta una vez. Con el mes cerrado
  ya no entraba (MJ001).
- **El gasto sin conexión** no existe: la cola del mostrador solo manda
  ventas, ingresos y retiros (el retiro «otro» es lo de Movimientos a
  imputar).
- **El cambio de fondo** («entre turnos» al abrir) entra en el turno nuevo,
  abierto; **Se contó mal** corrige el contado del último turno y por eso
  cambia su arqueo a propósito (no se puede con su mes cerrado).
- El ingreso tardío y la venta de la cola ya los contaba el arqueo por su
  hora de verdad (01190).

### Preguntas para el contador

- El comprobante que ARCA autorizó con fecha de un mes que ya cerraron: el
  asiento va al mes abierto y el cierre lo avisa. ¿Rectifican el mes (libro
  IVA y DDJJ, que siguen la fecha de ARCA) o les sirve en el mes abierto?
- Lo que llega tarde (la venta sin conexión, el cobro que Mercado Pago avisa
  después, el cheque de una venta del mes cerrado que se factura ahora) va
  al primer mes abierto como ajuste. ¿Les sirve, o prefieren que se frene y
  se reabra el mes?
