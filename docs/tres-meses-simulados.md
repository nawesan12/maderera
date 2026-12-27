# Tres meses simulados

26/12/2026. Noventa y un días de la maderera, del lunes 31 de agosto al
domingo 29 de noviembre de 2026, más el cierre de noviembre el 1, 2 y 3 de
diciembre, hechos con los servicios de verdad y cruzados todos los días.
Sigue a [la semana](cuadre-de-los-numeros.md) y a
[«Un mes cerrado no cambia»](volumen.md).

```
MJBJ_TRES_MESES=1 MJBJ_PRUEBA_BASE=… MJBJ_PRUEBA_PLANTILLA=… \
  nice go test -p 1 -count=1 -run TresMeses -timeout 60m ./internal/cuadre/
MJBJ_TRES_MESES_DIAS=20   # solo los primeros días
MJBJ_SEGUIR=1             # no cortar en el primer día que no cierra
```

Sin `MJBJ_TRES_MESES` (y con `-short`) se saltea: tarda unos 10 minutos.
Los archivos son `backend/internal/cuadre/tres_meses_test.go` (el día),
`tres_meses_dia_test.go` (lo demás del día y el cierre del contador),
`tres_meses_control_test.go` (los cruces) y `reloj_test.go`.

## El reloj

Cada cosa pasa con su fecha: la venta de las 10:12 del martes 15 de
septiembre queda con esa hora en cada tabla. `reloj_test.go` deja la base
de la prueba con un `now()` y un `clock_timestamp()` en `public` que suman un
desfase guardado en `reloj_de_prueba`, `search_path = public, pg_catalog`
(así ganan los de `public`) y los valores por omisión de las 198 columnas
con hora reescritos con el de `public`; los triggers de plpgsql resuelven
`now()` al correr y toman el mismo. Del lado de Go, los servicios con
`ConReloj` (sumado en compras, cobros, caja, reportes, pedidos, checkout y
pagos; ya estaba en mostrador y facturación) y el simulador de ARCA usan la
misma hora. Las consultas son las de producción, sin tocar.

Lo que usaba la hora de la máquina para fechar algo (el gasto o el pago que
cae en un turno ya arqueado, la fecha de la retención sufrida, el depósito
de un cheque, la caja fuerte que recibe un recibo) ahora usa la del
servicio; el recibo controla la fecha de sus cheques con la de la base, la
misma que lo fecha.

## Qué se simuló

Semilla fija (`rand.NewPCG(20260901, 1)`). La corrida no es idéntica byte a
byte cada vez (algunas decisiones dependen de lo que el sistema contesta
según el reloj de verdad, que avanza unos milisegundos distinto): salen dos o
tres recorridos parecidos. Las cantidades son las de la última:

| | |
|---|---|
| Días | 94 (79 hábiles: lunes a sábado, sin el 12/10 y el 23/11) |
| Turnos de caja | 158 (Casa Central con Ana y Carla, el Aserradero con Beto); 11 con diferencia |
| Ventas de mostrador | 1.920: efectivo 525, débito 222, crédito en 1, 3 y 6 cuotas 197, transferencia 331, cheque 87, pago partido efectivo + débito 148, cuenta corriente 353, cortes 44, sin conexión 13 |
| Comprobantes | Facturas A 455, B 1.036, sin factura 528; 76 sin CAE al emitir (ARCA caído de 11 a 13 uno de cada doce días, y uno de cada tres de esos hasta el día siguiente), los 76 recuperados por el reintento del worker |
| Devoluciones con nota de crédito | 23, la plata por la caja |
| Señas | 38 pedidos por teléfono con seña en efectivo o transferencia, que se pagan, facturan y retiran días después |
| Acopios | 56, retirados en 211 veces |
| Cortes | 44, por la cola del taller (en cola → en proceso → terminado con sus pasadas → retirado) |
| Sitio y bot | 55 y 26 pedidos con Mercado Pago (7 avisos repetidos, 10 al otro día); 6 vencidos sin pagar |
| Ventas sin conexión | 13: 12 llegan esa noche o al otro día con la caja ya arqueada, y la del último día hábil de cada mes llega el 6 del mes siguiente, con el mes ya cerrado |
| Cobranzas | 119 recibos de cuenta corriente (transferencia, efectivo en la caja, cheques) |
| Cheques | 132 recibidos: 70 acreditados, 13 rechazados, 19 endosados a proveedores; los e-cheqs propios se debitan a su fecha |
| Compras | 73 recepciones con su factura A (una de cada siete llega días después; el Aserradero Misiones percibe IIBB) |
| Pagos a proveedores | 35, con retención de IIBB (la maderera es agente), transferencia, e-cheq (21) y cheques endosados, sin pasar lo que hay en el banco |
| Stock | 9 roturas, 6 conteos, 14 traslados al Aserradero |
| Caja | 16 gastos del cajón (alguno cargado al otro día), 201 retiros a la caja fuerte, 26 depósitos al banco, 10 liquidaciones de tarjeta |
| Cierres del contador | agosto, septiembre, octubre y noviembre, el tercer día hábil del mes siguiente: carga las facturas de compra que faltaban, reintenta los CAE, mira los pendientes, cierra y exporta el paquete |

La regla «deposito_de_efectivo» va en «lo_que_hay» desde el principio: con
«estudio», el efectivo de las ventas sin factura que va al banco deja la Caja
del archivo del estudio en negativo y el cierre lo avisa (es lo que le toca
elegir a la maderera, ver la pregunta 4).

## Qué se controla

Después de cada uno de los 94 días, con el reloj a las 21:

- **Los cruces de la semana, para el mes en curso**: vendido (Reportes por
  cada corte = Inicio = Comparar sucursales; y hoy = Sucursales), sin IVA,
  costo, margen menos gastos, el cierre, facturado (Facturación = libro IVA
  = libro digital = paquete = cierre = Reportes solo facturadas), IVA débito
  y crédito contra la posición y los asientos, compras, lo sin autorizar,
  me deben, debo, por sucursal y por vendedor.
- **La plata**: Caja de los libros (los dos circuitos, desde el principio)
  = lo contado en los cajones + las cajas fuertes = Plata hoy; tarjetas sin
  liquidar = cierre = asientos; cheques en cartera y depositados = Inicio =
  Valores a depositar; diferencias de caja del paquete = asientos.
- **Cada cliente**: el saldo de la ficha = la suma de sus movimientos =
  Clientes; lo comprado de la cartera = Reportes (con todo entregado).
  Deudores de los libros = el listado de deudores del contador.
- **Los proveedores**: las fichas = Inicio = paquete; sin las recepciones
  sin factura = facturas de compra impagas = Proveedores de los libros.
- **El stock de cada medida en cada sucursal**: lo que la prueba sabe que
  pasó = la tabla = la suma del libro de movimientos = la grilla; nunca
  negativo, lo reservado entre cero y el físico.
- **Ningún pendiente raro** en el cierre del mes: los libros que no dan el
  mayor de deudores o de proveedores, cantidades imposibles.
- **Los meses cerrados**: los asientos de los dos circuitos, armados de
  nuevo, son los congelados al cierre (byte a byte), y el atajo de los
  saldos da lo mismo que sumar desde el principio, para cada mes cerrado y
  el abierto. Al final, además, el paquete entero de cada mes cerrado es el
  que se exportó ese día.

Resultado de la última corrida: `--- PASS: TestTresMesesDeLaMadereraCierran
(562.46s)` (y `(564.24s)` en el otro recorrido, con 1.933 ventas). Los 94 días cierran todos los cruces, los cuatro meses cerrados
no cambiaron y el paquete de cada uno es el exportado.

## Lo que no cerraba, y cómo quedó

1. **El Cierre y el libro de compras abrían en el mes siguiente** de 21 a 24
   del último día del mes (`reportes.PeriodoDelCierre`,
   `compras.LeerPeriodoMensual`): sin mes elegido tomaban el de hoy en UTC.
   La Ganancia, la posición de IVA y el cierre daban cero y Facturación el
   mes de hoy. Ahora, el mes argentino. Pruebas:
   `TestElCierreAbreEnElMesDeHoy`, `TestElLibroDeComprasAbreEnElMesDeHoy`.
2. **Plata hoy dejaba los cajones en $ 0** el domingo o el lunes antes de
   abrir (`reportes.PlataHoy`): contaba solo el cierre de hoy, y el fondo que
   quedó en el cajón no estaba. La plata del Inicio no daba la Caja de los
   libros. Ahora, lo contado en el último cierre de cada sucursal (lo
   corregido, si lo hay). Prueba: `TestPlataHoyConLasCajasCerradasDesdeAyer`.
3. **El mes cerrado cambiaba sin que nada cambiara** (`reportes/cierre.go`):
   los gastos y las facturas de compra se ordenaban por su fecha, que es el
   día; dos del mismo día salían en cualquier orden, sus asientos cambiaban
   de número y el CSV ya no era el congelado. Ahora dentro del día por cómo
   se cargaron (y las ventas y los pagos, desempatados). Prueba:
   `TestLosGastosDelMismoDiaVanEnElOrdenEnQueSeCargaron`.
4. **La planilla de cajas no daba Diferencias de caja** del mismo paquete
   (`reportes/paquete.go`): tenía el faltante como se contó, y los asientos
   llevan solo lo que no explica lo que llegó después (el gasto cargado al
   otro día con la fecha del turno). Suma la columna «En los libros» y los
   renglones de esos ajustes; su total es la cuenta. Prueba: al final de
   `TestElGastoTardioNoCambiaElArqueo`.
5. **El paquete de un mes cerrado, armado de nuevo, cambiaba**: los deudores
   y las cuentas a pagar eran los del día en que se bajaba (con las ventas y
   las facturas de los meses siguientes). Ahora al cierre del mes
   (`CsvDeudores` con la fecha, `CsvCuentasAPagarAl`). El archivo suelto de
   Cuentas a pagar sigue al día. Pruebas:
   `TestElPaqueteDeUnMesTerminadoLlevaLosDeudoresAlCierre`,
   `TestElPaqueteDeUnMesTerminadoLlevaLasCuentasAPagarAlCierre`.

6. **La planilla de cajas de un mes cerrado cambiaba con la venta de la
   cola** que llega después del cierre: el sobrante salía del esperado del
   panel, que la suma con la hora del turno. Ahora cada turno lleva lo que el
   arqueo cuenta sin lo que llegó con el mes cerrado, como los asientos.
   Prueba: en `TestUnMesCerradoNoCambia`, la planilla de cajas antes y
   después (falla con el código de antes).
7. **Los deudores al cierre sumaban facturas hechas después**: la factura
   del 2/12 con fecha del 28/11 (un pedido de noviembre, esperando el CAE)
   entraba a los deudores y a la columna sin CAE del paquete de noviembre,
   armado de nuevo. Ahora solo las que ya existían. Prueba:
   `TestElPaqueteDeUnMesTerminadoLlevaLosDeudoresAlCierre`.
8. **Las cuentas a pagar del mismo día** salían en cualquier orden (mismo
   caso que el 3).

Una revisión del paquete del contador (27/12/2026) encontró que el arreglo
del 5 y el 7 cortaba por cuándo se cargó cada cosa, y no por su fecha:

9. **La deuda de un pedido a cuenta facturado después desaparecía**
   (`reportes/contador.go`): el pedido a cuenta del 20/11 sin entregar, que
   el 2/12 se facturaba con fecha del 28/11 (o se entregaba en diciembre),
   salía del paquete de noviembre: la factura no existía al fin del mes y el
   pedido, mirado con el estado de hoy, ya no estaba «sin entregar ni
   facturar». Ahora todo va por la fecha del documento (`CorteDelMes`): la
   factura y la entrega, si eran de hasta el fin del mes; lo sin CAE, si a
   esa fecha no estaba en Deudores por ventas (`fecha_asiento`); y del mes
   cerrado, solo lo cargado hasta el cierre (después los triggers no dejan
   cargar nada con fecha del mes). Prueba:
   `TestElPaqueteDeUnMesTerminadoNoPierdeElPedidoACuenta`.
10. **Las cuentas a pagar no daban los asientos del mismo paquete**: el pago
    con fecha 30/11 cargado el 2/12 y la factura del 25/11 que el contador
    carga en el cierre estaban en los asientos y en el libro IVA compras y no
    en las cuentas a pagar. Ahora cada movimiento del libro va por la fecha
    de su documento (la emisión de la factura o la nota, la del pago, la del
    remito; lo demás, cuando se cargó). Prueba:
    `TestLasCuentasAPagarDelPaqueteDanLosAsientos`; y en la simulación,
    cada cierre: «Con CAE» de los deudores = Deudores (1.1.03) y las cuentas
    a pagar = Proveedores (2.1.01) más los remitos sin factura.
11. **La planilla de cajas tenía dos columnas con el mismo número**:
    «Sobrante o faltante» es ahora la de la pantalla de Caja
    (`caja.DiferenciaDelTurno`), como se veía al cerrar el mes, y «En los
    libros» la de los asientos; los ajustes van con su concepto y su fecha en
    dos columnas nuevas a la derecha, sin ocupar «Abrió» ni «Cerró el».
    Prueba: `TestLaPlanillaDeCajasSeparaLosAjustes`.
12. **«Plata hoy» sumaba el último cierre de una sucursal dada de baja**, y
    **`PeriodoDelCierre` con un mes a medias** («2026», «2026-xx») completaba
    con el de UTC. Pruebas: `TestPlataHoySinLasSucursalesDadasDeBaja`,
    `TestElCierreAbreEnElMesDeHoy`.

Con los arreglos 9 a 12, la simulación entera: `ok mjbj/internal/cuadre
607.454s` (27/12/2026).

Lo que parecía un error y era de la simulación: la venta a cuenta pasada del
límite (o con deuda vencida) pide la contraseña de un administrador, y la
prueba la cobra por transferencia; el carrito del sitio frena muchas compras
seguidas desde la misma IP; un gasto no puede dejar el cajón sin el cambio
fijo; el cierre de caja con sobrante pide una nota; el cheque del B no se
endosa en un pago del blanco; y la plata de la venta sin señal está en el
cajón cuando se cuenta (sobra hasta que la venta llega).

## Criterios (no son errores)

- **La deuda con el proveedor nace con el remito**
  (`compras.LaDeudaNaceConElRemito`): las fichas, el Inicio y el paquete la
  cuentan desde la recepción; las facturas de compra y los asientos, desde la
  factura. La diferencia son las recepciones sin factura, y el cierre las
  reclama una por una.
- **Lo comprado de la cartera de clientes** son los pedidos tomados (con lo
  pendiente de entregar); Reportes cuenta lo vendido. Dan lo mismo cuando el
  cliente no tiene pedidos abiertos.
- **Con comprobantes esperando el CAE**, Facturación, Reportes y la planilla
  de ventas por producto cuentan lo emitido, y el libro IVA, el cierre y los
  asientos (la venta y su costo) lo autorizado. El contador cierra después de
  que el reintento los autorizó.
- **El redondeo del costo**: el costo promedio tiene cuatro decimales; el
  asiento redondea el costo de cada venta al centavo y los reportes suman sin
  redondear. Se separan a lo sumo medio centavo por venta (unos pesos en un
  mes de 20 millones).
- **La Caja del estudio con «lo_que_hay»**: el depósito saca de la Caja del
  estudio todo lo que tiene, aunque en el cajón quede el fondo; un faltante o
  un gasto del blanco después del depósito la deja unos pesos en negativo, y
  el cierre lo avisa («Caja o Banco en negativo»). Ver la pregunta 4.

## Preguntas para el contador

1. **El costo de lo vendido, venta por venta o del mes.** Hoy cada venta
   lleva su asiento de costo redondeado al centavo. ¿Prefiere un asiento de
   costo por día o por mes (que daría el centavo exacto del reporte), o así
   está bien?
2. **Facturas a recibir.** La mercadería que llegó con remito y sin factura
   ya es deuda en la ficha del proveedor y en el archivo de cuentas a pagar,
   pero no en Proveedores de los asientos. ¿Quiere un asiento de
   «Proveedores – facturas a recibir» al cierre, o solo el listado?
3. **Deudores y cuentas a pagar del paquete.** Desde ahora salen al cierre
   del mes (antes, al día en que se bajaba). ¿Es lo que usa para el balance,
   o necesita además el listado al día del envío?
4. **El efectivo de las ventas sin factura que va al banco.** Con
   «lo_que_hay», el depósito sale de la Caja del estudio hasta lo que tiene y
   el resto de la del B, contra Movimientos a imputar. Los faltantes de caja y
   los gastos en efectivo se asientan en el estudio: después de un depósito,
   esa Caja puede quedar unos pesos en negativo. ¿Los faltantes y los gastos
   del cajón van al estudio o se reparten como el efectivo?
