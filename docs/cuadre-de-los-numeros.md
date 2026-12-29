# Que los números cierren entre pantallas

22/12/2026. Una semana de la maderera simulada de punta a punta con los
servicios de verdad, y cada número cruzado contra todas las pantallas que lo
muestran. La prueba es `backend/internal/cuadre` (paquete solo de pruebas):

```
MJBJ_PRUEBA_BASE=… MJBJ_PRUEBA_PLANTILLA=… nice go test -p 1 -count=1 ./internal/cuadre/
MJBJ_VOLCAR=1 … -run Semana -v      # además deja en el registro lo que muestra cada pantalla
```

Cada cruce falla con todas las vistas y su valor: «X no cierra: lo que pasó =
… · Reportes = … · Inicio = …». Con `-v`, al final sale la tabla entera.

## La semana

Todo con las funciones que usan las pantallas (`mostrador.Cobrar` y después
`facturacion.EmitirParaLaVenta`, como `app/mostrador/actions.ts`;
`cobros.CobrarACliente`, `compras.PagarAProveedor`, `stock.CrearTraslado`…).
Los inserts a mano son solo el punto de partida: sucursales, catálogo, lista
de precios, clientes y el 5 % por efectivo. ARCA es el simulador
(`fiscal/simulador`), que da CAE de verdad.

| Día | Qué pasa |
|---|---|
| Lunes | Llegan 120 placas y 2.000 tornillos con su Factura A ($ 3.823.600). Abre Casa Central (Ana, $ 20.000). Ventas: efectivo con Factura B (5 % de descuento), débito con B, transferencia sin factura, pago partido efectivo + débito con B, cuenta corriente de Constructora Sur con Factura A. $ 80.000 a la caja fuerte. Cierra con $ 500 de menos. |
| Martes | Traslado de 30 placas y 500 tornillos al Aserradero. Abren las dos cajas. Beto vende en el Aserradero con B y sin factura. Ana Gómez se lleva una placa a cuenta, sin factura. Vuelve la clienta del lunes con una placa: nota de crédito B y la plata sale de la caja. Obra Norte compra 6 placas en acopio con Factura A y retira 2. Ana Gómez encarga 8 placas por teléfono y deja una seña de $ 100.000. |
| Miércoles | Constructora Sur paga $ 500.000 (transferencia + cheque). Gómez paga su placa con un cheque que rebota. Se rompe una placa. |
| Jueves | Pago de $ 1.000.000 al proveedor con un e-cheq. Un pedido del sitio y uno del bot pagados con Mercado Pago (el aviso, por `pagos.Acreditar`). Uno del sitio que nadie paga vence a las 48 h. |
| Viernes | Gómez paga el saldo por transferencia, se le factura (B, autorizada desde la ficha del comprobante) y retira. Obra Norte retira 2 más del acopio. Cierran las dos cajas, justas. |

## Lo que se cruzó

Todo cierra después de los arreglos de abajo. «=» son las vistas que dan
el mismo número.

| Número | Vistas | Valor |
|---|---|---|
| Vendido en la semana (con IVA) | lo que pasó = Reportes por producto, cliente, sucursal, vendedor, canal y rubro (total y Σ de filas) = Inicio: ventas del mes = Inicio: vendido hoy / este mes = Comparar sucursales | 1.955.360 |
| Vendido por sucursal | Reportes por sucursal = Inicio por sucursal = Sucursales: vendido hoy = Comparar sucursales | 1.679.480 / 275.880 |
| Vendido por vendedor | Reportes por vendedor = Inicio por vendedor | 1.679.480 / 275.880 |
| Vendido por cliente | Reportes por cliente = Clientes: total comprado | 580.800 / 435.600 |
| Placas vendidas | Reportes por producto = Comprado y vendido | 37 |
| Vendido sin IVA | Reportes = Ganancia del mes = Inicio: ganancia = Comprado y vendido = Cierre: vendido = Cierre: facturado + sin CAE + interno + sin factura; repartido igual en cada corte | 1.616.000 |
| Costo de lo vendido | Reportes (y Σ de cada corte) = Ganancia del mes = Asientos: CMV de los dos circuitos | 985.000 |
| Margen | Reportes = Ganancia del mes = Inicio | 631.000 |
| Facturado con IVA, neto de notas de crédito | Facturación (encabezado y suma del listado) = Libro IVA ventas = Libro IVA digital = Cierre del mes = Reportes «solo facturadas» = Paquete: ventas por producto = Paquete: libro IVA | 1.715.780 |
| Facturado sin IVA | Libro IVA = Reportes «solo facturadas» = Asientos: Ventas | 1.418.000 |
| IVA débito | Libro IVA = Facturación = Posición de IVA = Asientos | 297.780 |
| Sin autorizar en ARCA | Facturación = Para hoy | 0 |
| Compras con IVA / IVA crédito | Libro IVA compras = Paquete = Cierre del mes; crédito = Posición de IVA = Asientos | 3.823.600 / 663.600 |
| Cuenta de Constructora Sur | Ficha: saldo = Σ movimientos de la ficha = Clientes: por cobrar = Paquete: deudores = Asientos: Deudores | 80.800 |
| Cuenta de Ana Gómez | Ficha = Σ movimientos = Clientes | 48.400 |
| Me deben | Inicio = Clientes: deuda total = Σ por cobrar | 129.200 |
| Le debemos al proveedor | Inicio: debo = Ficha del proveedor = Facturas de compra: impago = Paquete: cuentas a pagar = Asientos: Proveedores | 2.823.600 |
| Transferencias | Cobranzas = Inicio: entró al banco | 1.022.800 |
| Mercado Pago | Cobranzas = Inicio | 145.200 |
| Banco + Mercado Pago | Asientos: Banco de los dos circuitos | 1.168.000 |
| Débito | Cobranzas = Inicio: tarjetas = Tarjetas sin liquidar = Cierre = Asientos: Tarjetas a acreditar = Caja: cierre del lunes | 131.500 |
| Cheques en cartera | Cobranzas = Inicio = Cheques = Asientos: Valores a depositar | 200.000 |
| Cheque rechazado | Cheques = Paquete: cheques; Para hoy (1) | 48.400 |
| E-cheq al proveedor | Cheques: entregados = Asientos: Cheques diferidos | 1.000.000 |
| Efectivo (cajones + caja fuerte) | Inicio = Cobranzas en efectivo + fondos − devolución − faltante = Asientos: Caja de los dos circuitos | 501.360 |
| Caja fuerte | Caja = Inicio | 80.000 |
| Faltante | Caja: Σ diferencias de los turnos = Caja: diferencias por persona = Paquete: cajas = Asientos: Diferencias de caja | −500 |
| Turno abierto del lunes | Mostrador: arqueo = Caja: sucursales = Inicio: plata hoy = Σ movimientos; débito = cierre por medio = Inicio | 141.960 / 131.500 |
| Devuelto por la caja | Cobranzas (aparte) = Caja: devoluciones del turno = Inicio: devoluciones | 45.980 |
| Cobros listados | Cobranzas: renglones de cobro = «N cobros» de la tarjeta | 6 |
| Placas en Casa Central | Stock: físico = Paquete: existencias | 59 (5 reservadas) |
| Placas en el Aserradero | Stock = Paquete: existencias | 25 |
| Placas en el galpón / disponibles | Comprado y vendido: «hoy hay» (84) · Stock: «disponibles» (79) | 84 / 79 |
| Rotura | Stock: pérdidas del año = Asientos: Diferencias de inventario | 25.000 |
| Mercadería al costo | Asientos: Mercaderías de los dos circuitos = Paquete: existencias − acopio sin retirar | 2.150.000 |
| Anticipos con una seña sin entregar (martes) | Asientos: Anticipos de clientes = Paquete: deudores, columna 2.1.06 | −100.000 |
| Pedidos sin entregar | Inicio = Para hoy (por preparar + listos) = Sucursales | 3 |

## Lo que no cerraba, y cómo quedó

1. **El paquete del contador cortaba el mes en UTC** (`reportes/paquete.go`).
   Las ventas por producto, los cheques y las cajas usaban el mes desde las 0
   UTC del 1° (las 21 del último día del mes anterior): la venta de las 22
   del último día salía en las ventas de los dos meses, y el turno que
   cerró a esa hora, en las cajas del mes siguiente, mientras el libro IVA
   y los asientos del mismo paquete la ponían en el suyo. Ahora el mes en
   hora argentina, como los asientos. Prueba:
   `TestElPaqueteCortaElMesEnHoraArgentina`.
2. **Las retenciones del paquete al revés** (mismo archivo). Su fecha es un
   día guardado a las 0 UTC, y el paquete las cortaba con el fin del mes en
   hora argentina: la del 1° del mes siguiente salía en los dos. Ahora el
   mes en UTC, como el cierre. Prueba: `TestElPaqueteTomaLasRetencionesPorSuDia`
   (falla con el código de antes).
3. **El archivo de deudores no tenía la seña** (`reportes/contador.go`). Con
   una seña cobrada y el pedido sin entregar ni facturar, los asientos del
   paquete tenían Anticipos de clientes en $ 100.000 y el archivo de
   deudores nada: el recibo es del pedido y la cuenta corriente no lo
   muestra como saldo a favor. Ahora, en el archivo del contador, va en la
   columna de 2.1.06 y resta del total del cliente; el listado entero
   (`CsvDeudores` sin `soloBlanco`) sigue con el saldo de la ficha. Prueba:
   el cruce «Anticipos con una seña sin entregar».
4. **«7 cobros» eran 6 y una devolución** (Cobranzas, `/admin/pagos`). La
   tarjeta de lo cobrado contaba todos los renglones de la lista. Ahora
   cuenta los cobros y dice aparte cuántas devoluciones hubo y por cuánto
   (`devoluciones` y `devuelto` en el contrato). Prueba: el cruce «Cobros
   listados».
5. **«Hoy hay 84 placas»** en Compras y ventas al lado de Stock, que dice
   «79 disponibles». Era el físico: ahora dice «en el galpón».

Lo que parecía un error y era de la prueba, no del sistema: la factura de un
pedido (`FacturarPedido`) no pide el CAE sola, se autoriza desde la ficha del
comprobante; y el cobro de Mercado Pago de demostración no cuenta como plata
en ningún lado (los cobros del sitio y del bot se acreditan como lo hace el
aviso de Mercado Pago, con el medio de pago que manda).

## Criterios: qué vista cuenta qué, y por qué

No son errores: cada pantalla responde una pregunta distinta. Donde podía
confundir, la pantalla lo dice.

- **Vendido, facturado, emitido.** Reportes, Inicio, Sucursales y la Ganancia
  cuentan la venta reconocida (regla «venta_reconocida»: al entregar o al
  facturar, lo primero), en su fecha, y la devolución en negativo en la
  suya. Facturación y los libros cuentan comprobantes con CAE, la nota de
  crédito restando. «Emitido en el mostrador» (Caja) son los tickets del
  mostrador tal como salieron, por la fecha en que se tomaron: no resta las
  devoluciones ni incluye lo vendido por teléfono. En la semana:
  vendido 1.955.360, facturado 1.715.780, emitido en el mostrador 1.614.140.
- **Lo pagado y no entregado no es vendido.** El pedido del sitio y el del
  bot, pagados con Mercado Pago, están en Cobranzas, en Plata hoy y en la
  plata de los asientos, pero no en lo vendido hasta que se entregan o se
  facturan. Sucursales separa «Vendido hoy» (reconocido) de «Pedidos hoy»
  (tomados: 10 en Casa Central, con 8 ventas reconocidas).
- **Cobrado no resta las devoluciones.** Es lo que entró. La devolución se
  lista en negativo y la tarjeta la dice aparte. El cheque que rebotó no
  suma.
- **Con IVA y sin IVA.** Reportes muestra los dos (total y «sin IVA»); la
  Ganancia, el Cierre y Comprado y vendido son sin IVA; Inicio, Sucursales,
  Cobranzas, cuentas corrientes y cajas, con IVA (son plata).
- **Stock: físico, reservado, disponible.** Stock muestra el físico de cada
  sucursal, lo reservado y el total disponible (79). Comprado y vendido, el
  Paquete (existencias) y «Stock a precio de lista» de Sucursales usan el
  físico (84): incluye lo reservado para pedidos sin entregar y el acopio.
- **Existencias y Mercaderías.** Las existencias del paquete son lo que hay
  en el galpón, al costo. Los asientos sacan de Mercaderías lo vendido el
  día que se vende, aunque quede en acopio: la diferencia es lo vendido sin
  retirar (2 placas, $ 50.000 en la semana). Ver la primera pregunta.
- **La Ganancia del mes no descuenta la rotura ni el faltante de caja.** Es
  ventas sin IVA − costo de lo vendido − gastos. La rotura está en Stock →
  Pérdidas y en los asientos (Diferencias de inventario); el faltante, en
  Caja y en los asientos (Diferencias de caja).
- **Banco y Mercado Pago.** Plata hoy los muestra separados; los asientos
  no tienen una cuenta para Mercado Pago y lo cobrado por ahí va a Banco.
- **Deudores.** El total de cada cliente es el de su ficha más lo que debe
  fuera de la cuenta (facturas con saldo, lo entregado sin cobrar). En el
  archivo del contador, además, lo que el estudio tiene en Anticipos y la
  cuenta no muestra (la seña de un pedido) resta del total (arreglo 3).

Para Nahuel (no va al contador): en el circuito B la venta sin factura se
asienta cuando se cobra («Ventas sin factura» contra la plata), pero el
costo de lo vendido se asienta al entregar. La placa que Gómez se llevó a
cuenta y no pagó tiene su costo en el B y no su venta: el resultado del B de
un mes con ventas sin factura a cuenta da peor de lo que fue. Y lo cobrado
por Mercado Pago de un pedido del sitio que todavía no se facturó va al B
(regla «cobro_antes_de_facturar», de arranque «circuito_b»); con
«anticipos», iría a Anticipos de clientes hasta la factura.

## Un mes cerrado no cambia, aunque cambie el sistema

29/12/2026. El motor del reparto cambió (el cobro sin recibo va antes que
la factura del mismo instante) y un mes ya cerrado se armaba distinto en
silencio: los asientos del paquete seguían congelados, pero lo acumulado de
los meses cerrados (la huella llevaba el sha del binario) y los deudores del
paquete se recalculaban. Con un saldo a favor de 30.000, un pedido de
100.000 pagado sin recibo y facturado el 20/10, y una factura de 50.000 el
10/11, octubre había cerrado con «aplica 30.000» y noviembre la volvía a
aplicar: dos veces en el libro del estudio. Ahora (`reportes/lo_cerrado.go`,
migración 01290):

| Qué | De dónde sale en un mes cerrado |
|---|---|
| Asientos | Congelados al cerrar (`asientos_congelados`, como desde la 00471) |
| Paquete entero (deudores con sus anticipos sin aplicar, cuentas a pagar, cheques, cajas…) | Congelado al cerrar (`paquetes_congelados`); el del mes cerrado antes de la 01290, armado cada vez y marcado (ver abajo) |
| Lo acumulado hasta el último cerrado (Deudores, Caja, Banco, Valores, la Caja de los depósitos) | La suma de los asientos congelados (`saldos_de_apertura`, con la huella de los cierres y no del binario) |
| Los avisos del reparto (Deudores contra el listado, fondos en negativo, señas, anticipos y saldos a favor, banco en el B) | Congelados al cerrar con el paquete (`paquetes_congelados.avisos`, 01300) |
| Los demás avisos del cierre de ese mes, Ganancia, IVA, reportes | Recalculados, como siempre |

- **El mes abierto empieza desde lo congelado.** Si esta versión calcula
  distinto algún mes cerrado, la diferencia entra como un asiento **Ajuste
  de lo cerrado** el primer día del primer mes abierto: ese mes termina
  donde terminaría recalculando todo, y lo que tiene el estudio no se
  reescribe. Al cerrarlo, el ajuste queda congelado con él; el mes
  siguiente no lo repite.
- **El aviso.** El cierre compara cada mes cerrado armado de nuevo con lo
  congelado, cuenta por cuenta, y si difiere muestra «El mes de octubre de
  2026 cerró distinto de cómo lo calcula esta versión: revisalo con el
  contador», con la diferencia de cada cuenta (lo recalculado menos lo
  cerrado). El del circuito B lo ve solo la dueña. No frena el cierre.
  Armar de nuevo cada mes cerrado es caro: queda guardado
  (`revision_de_cerrados`) con la huella del binario, las reglas, los
  cierres y lo cargado después con fecha de antes.
- **Solo con los meses cerrados en orden.** Lo congelado vale desde el
  primer mes con movimientos y sin huecos: con agosto abierto, cerrar
  octubre congela sus asientos y su paquete, pero lo acumulado se arma de
  nuevo y el aviso de arriba no aparece. Desde el 29/12/2026 el cierre lo
  dice primero, a la vista y con el enlace a cada mes: «Agosto de 2026
  sigue abierto» (`avisoDeMesesAbiertos`, clave `meses-abiertos`; lo ve
  también el contador). Los dos avisos de otros meses van arriba, fuera de
  «antes de cerrar», y no cuentan en «Cerrar con N avisos».
- Lo mismo pasa con una regla cambiada después de cerrar (la de los
  depósitos de efectivo): lo cerrado no cambia y la diferencia va al
  primer mes abierto.

Una revisión del mismo 29/12 encontró siete cosas, arregladas así:

- **El paquete de un mes cerrado antes de la 01290** no tenía paquete
  guardado y se congelaba en la primera descarga, con el motor de ese día:
  «6-asientos» (congelado al cerrar) aplicaba 30.000 a Deudores y
  «7-deudores» daba 0 con Anticipos −30.000. Ahora no se congela: se arma
  cada vez, con un `0-LEEME-armado-con-la-version-actual.txt` primero en el
  .zip, el nombre `mes-AAAA-MM-para-el-contador-armado-con-la-version-actual.zip`
  y una nota en el cierre de ese mes («El paquete de este mes se arma con la
  versión actual»): puede no coincidir con lo que tiene el estudio.
- **Los avisos del reparto de un mes cerrado** salían recalculados y se
  pisaban con «cerró distinto» (Deudores no coincide, saldos a favor que el
  paquete no tenía). Ahora salen de lo congelado al cerrar. Del mes cerrado
  antes de la 01300, que no los tiene: si esta versión lo calcula distinto
  se callan (el aviso «cerró distinto» lo dice); si no, son los mismos.
- **Cerrar el mes es todo o nada.** Eran tres escrituras sueltas (el mes,
  los asientos, el paquete); si fallaba una, el mes quedaba cerrado a
  medias. Ahora se arma todo antes, en memoria, y se escribe en una sola
  transacción que no se corta si se cancela el pedido
  (`TestCerrarElMesEsTodoONada`). Queda una ventana: lo cargado con fecha
  del mes mientras se arma (unos segundos) no entra en lo congelado, y la
  revisión lo muestra como «cerró distinto».
- **El ajuste que toca IVA o resultado** se avisa aparte en el mes abierto
  que lo lleva: «El ajuste de lo cerrado toca IVA o resultado: consultalo
  con el contador antes de cerrar». El sistema no elige cuenta (pregunta 4,
  abajo).
- **La revisión se hace una vez.** Corría unas tres veces por pedido de
  pendientes, la página pide pendientes y asientos a la vez (dos recálculos
  completos con la revisión fría) y la huella se invalidaba con cualquier
  cambio de `site_settings`. Ahora va con un memo por pedido y una sola a la
  vez por proceso, la huella mira solo las reglas que mueven asientos y la
  API la arma en segundo plano al arrancar. Con doce meses cerrados
  (`TestLaRevisionDeLoCerradoSeHaceUnaVez`): los pendientes en caliente
  bajaron de 122 a 87 consultas, los dos pedidos juntos en frío de 875 a
  ~530 (cada mes se arma una vez, no dos) y tocar la tienda dejó de
  rearmar los doce meses (de 518 consultas y 390 ms a 87 y 60 ms).
- **El concepto del ajuste** nombra los meses que difieren en su circuito:
  el del estudio nombraba también los que solo diferían en el B.
- **«Cerró distinto» deja de contar** cuando la diferencia ya quedó
  absorbida por un ajuste congelado en un mes cerrado: sigue a la vista
  como nota y no suma a «Cerrar con N avisos».

En compras (revisión del 29/12, migración 01310): el candado de las
facturas de compra miraba solo la fecha, la anulación, el total y el neto,
y «Corregir» le cambiaba a una de octubre cerrado el tipo, el IVA de cada
alícuota, lo exento, las percepciones, el CAE o el número. Ahora frena
cualquier columna que lee el libro IVA, con «La factura es de octubre de
2026, que está cerrado: …» y el camino (una nota de crédito o de débito
de hoy); el vencimiento y las observaciones siguen libres. Los pagos suman
importe, proveedor y circuito al candado, y las retenciones practicadas
tienen el suyo (`TestLoFiscalDeUnaCompraCerradaNoCambia`).

La prueba es `TestUnCambioDelMotorNoReescribeUnMesCerrado`
(`internal/reportes`): cierra agosto con la regla de antes
(`cobros.OrdenAntesDel2912`), cambia el motor y comprueba que el paquete,
los asientos, lo acumulado y los avisos del reparto de agosto salen
iguales, que aparece el aviso, que septiembre lleva el ajuste una sola vez,
que en octubre «cerró distinto» ya es una nota, y que el paquete de agosto
sin guardar se arma cada vez, marcado.

## Preguntas para el contador

1. **Mercadería vendida en acopio.** Un cliente compra 6 placas, se le
   factura y retira 2. El sistema saca las 6 de Mercaderías (costo de lo
   vendido) el día de la factura, pero las 4 que siguen en el galpón
   aparecen en el archivo de existencias al cierre. ¿Las existencias para
   el balance van sin lo vendido y no retirado (mercadería de terceros en
   depósito), o con eso aparte en otra columna?
2. **Una cuenta para Mercado Pago.** Lo cobrado por Mercado Pago va hoy a
   Banco (1.1.02). ¿Prefiere una cuenta propia («Mercado Pago a acreditar» o
   similar) para conciliarla con el resumen de Mercado Pago, como se hace
   con las tarjetas?
3. **La rotura y el faltante de caja.** Hoy van a «Diferencias de
   inventario» y «Diferencias de caja», las dos «a definir». ¿A qué cuentas
   van, y entran en el resultado del mes que ve la dueña o solo en el
   balance?
4. **El ajuste de lo cerrado.** Cuando una versión nueva del sistema
   calcula distinto un mes ya cerrado, lo que tiene el estudio no se toca y
   la diferencia entra, cuenta por cuenta, en un asiento «Ajuste de lo
   cerrado» el primer día del primer mes abierto. Si toca IVA o ventas y
   gastos, el diario de ese mes deja de cruzar con su libro IVA y con su
   Ganancia (el cierre lo avisa). ¿Prefiere que esa parte vaya a una cuenta
   de ajustes de ejercicios anteriores (resultados no asignados), o que se
   corrija el mes cerrado en su sistema y el ajuste quede solo en las
   cuentas patrimoniales?
5. **La retención de un pago anulado en otro mes.** Un pago del 28/10 con
   retención de IIBB se anula el 3/11, con octubre todavía abierto. El
   certificado queda anulado y el archivo del SICORE (y el de ARBA) de
   octubre ya no lo trae: si octubre se presentó antes de anular, lo
   presentado y lo que arma el sistema dejan de coincidir. Los asientos,
   en cambio, dejan el pago y su retención en octubre y lo dan vuelta el
   3/11. ¿El certificado anulado en noviembre debe seguir en el archivo de
   octubre (y la anulación ir como rectificativa o en noviembre), o está
   bien que salga de octubre? Con octubre cerrado no pasa: el pago de un
   mes cerrado no se anula.
6. **El costo de una recepción mal cargada.** Anular una recepción saca
   las unidades del stock, pero no le devuelve al costo promedio lo que esa
   recepción le había mezclado: si llegaron 10 placas a $1.000 y se cargaron
   a $10.000, el promedio queda alto aunque se anule, y el costo de lo
   vendido de ahí en más también. Corregirlo hacia atrás cambiaría el costo
   de las ventas que pasaron en el medio. ¿Prefiere que el promedio vuelva
   a como estaba antes de esa recepción (con un ajuste de inventario por
   la diferencia en las ventas del medio), o que quede como está y se
   corrija con un ajuste de costo a mano?
