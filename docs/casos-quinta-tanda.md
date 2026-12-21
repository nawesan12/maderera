# 20 casos más: fin de año, la gente que se va, lo que sale mal y el galpón

Esta tanda sigue a [la dueña](casos-de-la-duena.md), [la segunda](casos-segunda-tanda.md), [la tercera](casos-tercera-tanda.md) y [la cuarta](casos-cuarta-tanda.md), y se mide con la misma vara. Un caso está cubierto si:
- se encuentra fácil y se hace en pocos pasos, sin jerga;
- deja claro qué pasó;
- anda a 375 px;
- si algo falla, nadie pierde plata ni datos.

No repite lo que ya está: el aumento del 1.º programado (56), el inventario anual (57), el empleado que se va (15) y el de temporada (54), la devolución parcial (60), «le cobramos de más» (9), el precio con un cero de más (39), lo quieto hace 90 días (46), los deudores (10) y el cierre por vacaciones (5).

---

## P. Fin de año

### 81. Este diciembre contra el anterior
**Necesita:** saber si este diciembre viene mejor o peor que el del año pasado, sin hacer cuentas.
**Cubierto si:**
- el inicio dice lo del mismo mes del año pasado hasta el mismo día y hora, con el porcentaje;
- en enero, Reportes con **Mes pasado** muestra diciembre contra el diciembre anterior, con los mismos filtros.

### 82. El año entero, en enero
**Necesita:** el 2 de enero, ver cómo fue el año que terminó: por mes, por producto, por cliente.
**Cubierto si:**
- Reportes tiene **El año pasado** (del 1/1 al 31/12), con el gráfico mes a mes y todos los cortes;
- se baja en Excel o PDF con el año en el nombre.

### 83. El 24 y el 31 hasta las 13
**Necesita:** avisar que en Nochebuena y fin de año se abre hasta el mediodía, en el sitio y en el bot.
**Cubierto si:**
- en Cierres y feriados se carga «abre hasta las 13», no solo «cerrado»;
- el sitio lo anuncia arriba, Sucursales lo dice y el bot contesta el horario de ese día y no dice «abierto» a las 14;
- los textos se cambian en Textos y fotos del sitio.

### 84. Los sueldos y el aguinaldo
**Necesita:** anotar lo que se pagó de sueldos y de aguinaldo para que salga en la ganancia del mes.
**Cubierto si:**
- en Gastos hay una categoría para sueldos, que va a su cuenta en los asientos;
- se carga desde Gastos o desde la caja si se pagó en efectivo;
- ⌘K «aguinaldo» lleva ahí.

### 85. Lo que vale el galpón al 31/12
**Necesita:** el contador pide las existencias al cierre del ejercicio, valorizadas.
**Cubierto si:**
- el paquete del mes para el contador trae una planilla con cada medida en cada sucursal, la cantidad al último día del mes y su valor al costo, con el total;
- vale para diciembre aunque se baje en enero.

### 86. Cerrar el año sin nada colgado
**Necesita:** el 31 a la noche, saber si quedó algo abierto antes de cerrar el mes y el año.
**Cubierto si:**
- Cierre del mes muestra los avisos antes de cerrar (cajas sin cerrar, recepciones en borrador, sin factura de compra, ventas anuladas con factura viva, comprobantes sin autorizar), cada uno con su enlace;
- ⌘K «fin de año» o «cerrar el año» lleva ahí.

---

## Q. La gente

### 87. Se va el vendedor de calle
**Necesita:** el vendedor se va; sus clientes pasan a otro y lo que vendió queda a su nombre.
**Cubierto si:**
- en Vendedores, **Pasar sus clientes** a otro activo, en un paso;
- los pedidos y lo vendido siguen a nombre del que se fue (Reportes por vendedor no cambia hacia atrás);
- queda en la bitácora.

### 88. Vuelve el de la temporada pasada
**Necesita:** el empleado de temporada vuelve en diciembre y tiene que entrar de nuevo, con su historia.
**Cubierto si:**
- en Personal, el dado de baja tiene **Volver a dar de alta**, con el mismo usuario;
- lo que hizo antes sigue en «Ver lo que hizo».

---

## R. Los clientes

### 89. Un cliente cerró o falleció
**Necesita:** sacarlo del medio sin perder su historia: que no le lleguen campañas, que no se le venda a cuenta, y que si debe, siga a la vista.
**Cubierto si:**
- en la ficha, **Dar de baja** con **Cerró**, **Falleció** o **No compra más**;
- sus compras, facturas y cuenta quedan; sale de Al día, de las campañas y de «Dejaron de comprar», y se le bloquea la cuenta corriente;
- si debe, sigue en Por cobrar; buscándolo por nombre aparece;
- **Volver a activar** lo deja como estaba (con el bloqueo de antes, si tenía).

### 90. El cheque de un cliente rebotó
**Necesita:** el banco devolvió un cheque: la deuda vuelve al cliente y hay que reclamarle.
**Cubierto si:**
- en Cheques, **Rebotó** con el motivo; la deuda vuelve a su cuenta y el cliente se entera;
- el gasto del banco se le carga con una nota de débito desde su ficha;
- ⌘K «cheque rebotó» lleva a Cheques.

### 91. No fiarle más al que no paga
**Necesita:** que el mostrador no le venda más a cuenta a un moroso.
**Cubierto si:**
- en la ficha, **Bloquear** la cuenta corriente con el motivo;
- el mostrador no le deja vender a cuenta y dice por qué;
- ⌘K «fiado» lleva a Clientes.

### 92. Los mejores clientes del año
**Necesita:** saber quiénes compraron más en el año, por ejemplo para el regalo de fin de año.
**Cubierto si:**
- Reportes **Por cliente** con **Este año** o **El año pasado**, del que más compró al que menos;
- se baja en Excel.

---

## S. Lo vendido que hay que corregir

### 93. El precio estaba mal y ya se vendió
**Necesita:** se cargó mal un precio y antes de corregirlo se vendió: ¿a quién?
**Cubierto si:**
- desde Últimos cambios de Precios, **A quién se vendió** lista cada venta de esa medida mientras rigió ese precio, con el pedido, el cliente, la cantidad y el precio;
- de ahí se va al pedido (Devolver, Anular venta) o a la ficha del cliente, y se vuelve al precio de antes.

### 94. Una bonificación después de facturar
**Necesita:** a un cliente grande se le hace un descuento por el año, sobre lo ya facturado, sin que devuelva nada.
**Cubierto si:**
- se emite la nota de crédito por el importe, enlazada a su factura, y le queda a favor en la cuenta.

---

## T. El galpón

### 95. Roturas y merma: cuánto se perdió
**Necesita:** saber cuánto se perdió en el año por roturas, faltantes y diferencias de inventario.
**Cubierto si:**
- hay una pantalla con lo perdido en el año al costo, por motivo, mes a mes y renglón por renglón (quién y cuándo);
- se elige el año y la sucursal;
- la ve solo quien ve costos.

### 96. Nos robaron
**Necesita:** anotar un robo aparte de una rotura, con el número de denuncia.
**Cubierto si:**
- al restar en Stock hay **Robo**, que pide la denuncia si la hay;
- queda en el libro como robo, con la denuncia, y suma en Roturas y robos.

### 97. Cambiamos de proveedor
**Necesita:** se deja de comprarle a uno y se pasa a otro: que las órdenes nuevas vayan al nuevo.
**Cubierto si:**
- con la lista del nuevo cargada y el viejo dado de baja, «Armar orden de compra» y Reposición agrupan al nuevo;
- lo comprado al viejo y su cuenta quedan.

### 98. La lista para colgar en el mostrador
**Necesita:** imprimir los precios en letra grande para la pared del mostrador.
**Cubierto si:**
- en Precios, **Cartel para el mostrador** arma un PDF en letra grande, sin códigos, con la fecha y por categoría;
- sale con lo filtrado (una categoría, una marca) y sin lo que no tiene precio.

---

## U. Con los de afuera

### 99. ¿Qué les debemos a los proveedores?
**Necesita:** antes de fin de año, saber a quién se le debe y cuánto, para pagar.
**Cubierto si:**
- Pagos a proveedores dice cuánto se debe y a cuántos, con cada uno y su saldo;
- ⌘K «qué le debemos a los proveedores» lleva ahí.

### 100. El saludo de fin de año
**Necesita:** mandarles a los clientes un saludo de fiestas con el horario.
**Cubierto si:**
- Campañas arma el correo, elige a quiénes y muestra la vista previa; los dados de baja y los que cerraron no lo reciben;
- ⌘K «saludo de fin de año» lleva ahí.

---

## Estado

| # | Caso | Estado | Qué se hizo |
|---|------|--------|-------------|
| 81 | Este diciembre contra el anterior | hecho | El inicio comparaba el mes solo con el mes pasado. La tarjeta **Este mes** suma «Diciembre de 2025 a esta altura: $ … +12 %»: el mismo mes del año pasado cortado en el mismo día y hora (Go, `VentasDelDueno`, con la misma regla de Reportes). En Reportes con **Mes pasado**, arriba, ese mes contra el mismo del año anterior con los filtros puestos. Prueba de Go: octubre 2025 hasta el 15 a las 12 entra y lo de después no. |
| 82 | El año entero, en enero | hecho | Reportes no tenía el año que terminó («Este año» el 2/1 tenía dos días). Período nuevo **El año pasado** (`anio-pasado`, Go y TS), solo en Reportes: del 1/1 al 1/1, contra el año anterior, gráfico de doce meses y archivo con el año en el nombre. Prueba de Go y de vitest. |
| 83 | El 24 y el 31 hasta las 13 | hecho | Cierres y feriados solo cerraba el día entero. Ahora **Abre hasta más temprano** con la hora (migración 00970, `cierra_a`): el aviso del sitio («El jueves 24/12 abrimos hasta las 13 por Nochebuena.»), Sucursales y el bot, que a las 14 lo da por cerrado y dice la próxima apertura. Tres textos nuevos editables en Textos y fotos del sitio. La hora se valida (8 a 22). Pruebas de Go (bot y contenido) y vitest. |
| 84 | Los sueldos y el aguinaldo | hecho | Ya estaba: Gastos tiene **Sueldos** (cuenta 5.1.06 en los asientos) y la caja del mostrador también. Faltaba encontrarlo: ⌘K «aguinaldo», «sueldos», «bono» llevan a Gastos. |
| 85 | Lo que vale el galpón al 31/12 | hecho | El paquete del contador no traía existencias. Suma **10-existencias**: cada medida en cada sucursal con la cantidad al último día del mes (lo de hoy menos lo movido después, del libro de movimientos), el costo (el mismo que asienta las bajas) y el valor, con total. Prueba de Go: 10 hoy, 3 vendidas el 3/12 → 13 al 30/11, $ 1.300. Manual actualizado. |
| 86 | Cerrar el año sin nada colgado | hecho | Ya estaba: Cierre del mes muestra los avisos antes de cerrar (cajas, recepciones, facturas de compra, anuladas con factura viva, sin autorizar en ARCA, IVA de arranque, padrón). ⌘K «fin de año», «cerrar el año», «balance» llevan ahí. |
| 87 | Se va el vendedor de calle | hecho | Desactivar dejaba los clientes colgados de él. **Pasar sus clientes** en Vendedores: elige uno activo y pasan todos en un paso; los pedidos y Reportes por vendedor siguen con el que vendió; bitácora. No deja pasarlos a uno inactivo ni a él mismo. Prueba de Go. |
| 88 | Vuelve el de la temporada pasada | hecho | Ya estaba: **Volver a dar de alta** en Personal, con el mismo usuario y su historia. ⌘K «vuelve», «reincorporar», «temporada» llevan a Personal. |
| 89 | Un cliente cerró o falleció | hecho | No había cómo. **Dar de baja** al pie de la ficha (admin) con Cerró, Falleció o No compra más (migración 00971): estado inactivo (sale de campañas y de «Dejaron de comprar»), cuenta corriente bloqueada con «Dado de baja: …», fuera de Al día; si debe, sigue en Por cobrar; buscándolo, aparece; el mostrador lo marca «dado de baja». La ficha dice «Dado de baja el … · Cerró» con **Volver a activar**, que levanta solo el bloqueo de la baja. Prueba de Go. |
| 90 | El cheque de un cliente rebotó | hecho | Ya estaba: **Rebotó** con motivo en Cheques, la deuda vuelve a su cuenta y el cliente se entera (prueba de rechazo en cuentas); el gasto del banco, con **Nota de débito** desde la ficha. ⌘K «cheque rebotó», «sin fondos». |
| 91 | No fiarle más al que no paga | hecho | Ya estaba: **Bloquear** la cuenta corriente con motivo en la ficha; el mostrador no le vende a cuenta y dice por qué. ⌘K «fiado», «cortar la cuenta». |
| 92 | Los mejores clientes del año | hecho | Ya estaba Reportes **Por cliente** con Excel; con **El año pasado** (82) sale el año entero en enero. ⌘K «mejores clientes», «regalo». |
| 93 | El precio estaba mal y ya se vendió | hecho | No se sabía a quién. En Últimos cambios de Precios, **A quién se vendió** abre una pantalla con lo vendido de esa medida desde ese cambio hasta el siguiente (o hoy), cada pedido con cliente, cantidad y precio, enlazado al pedido (Devolver, Anular venta) y a la ficha, con **Volver a $ …** si sigue mal. Prueba de Go. |
| 94 | Una bonificación después de facturar | abierto | La factura de una venta solo acepta la devolución (con mercadería) o la nota de crédito parcial por cantidades; una nota por importe sin devolución no existe. Hoy se hace la bonificación en la cuenta del cliente con **Nota de crédito** desde la ficha, sin comprobante fiscal. Depende del contador: si la bonificación lleva nota de crédito fiscal, con qué IVA y a qué cuenta va (descuento sobre ventas o devolución). |
| 95 | Roturas y merma: cuánto se perdió | hecho | No había. Pantalla **Roturas y robos** (desde Stock y ⌘K; solo admin, que ve costos): lo perdido en el año al costo del día de cada baja, por motivo (rotura, robo, faltante, lo que faltó al contar y en el inventario), mes a mes y renglón por renglón con quién y el detalle; este año o el pasado, cada sucursal. Va dentro de Stock y no en el menú, como Etiquetas: le falta la captura para su página de pantalla del manual. Prueba de Go (el depósito recibe 403). |
| 96 | Nos robaron | hecho | No había motivo. **Robo** al restar en Stock, que pide el número de denuncia (opcional): «Robo desde Stock (10 → 7) · Denuncia 4512/26» en el libro y en la bitácora; suma en Roturas y robos. Pregunta nueva del manual. Prueba de Go y vitest. |
| 97 | Cambiamos de proveedor | hecho | El proveedor habitual salía de la última recepción aunque el proveedor estuviera dado de baja. Ahora el dado de baja no cuenta: con la lista del nuevo cargada, «Armar orden de compra» y Reposición van al nuevo. Prueba de Go. |
| 98 | La lista para colgar en el mostrador | hecho | El PDF de precios salía en letra de 8 puntos con códigos. **Cartel para el mostrador** en Precios: A4 en letra de 15 y precios de 17, sin códigos ni lo que no tiene precio, por categoría y con «Vigente al», con lo filtrado. Revisado el PDF de dos páginas. Prueba de Go. |
| 99 | ¿Qué les debemos a los proveedores? | hecho | Ya estaba: Pagos a proveedores dice «Se les deben $ … a N proveedores» con cada saldo, y el paquete del contador trae Cuentas a pagar. ⌘K «qué le debemos a los proveedores», «deuda». |
| 100 | El saludo de fin de año | hecho | Ya estaba: Campañas con segmento, vista previa y bajas; los clientes dados de baja (89) quedan afuera. ⌘K «saludo», «felices fiestas», «fin de año». |

## Lo que depende de afuera (caso 94)

**La bonificación sobre lo ya facturado.** Para construirla hace falta que el contador diga:
1. Si una bonificación posterior lleva nota de crédito fiscal (por importe, con el IVA proporcional) o se resuelve con un descuento en la factura siguiente.
2. A qué cuenta va en los asientos (descuentos sobre ventas o devoluciones) y si baja la caja, la cuenta corriente o las dos.

## Para el que integra

- Migraciones nuevas: **00970** (`cierres_del_local.cierra_a`) y **00971** (`customers.baja_at`, `baja_motivo`).
- Ya regenerados: `go generate ./api`, `npm run api:gen`, `sqlc generate`, `npx tsx scripts/manual-indice.ts`, `npx tsx scripts/golden/roles.ts`. Si al integrar hay conflicto en esos archivos, se vuelven a correr.
- Ninguna pantalla nueva en el menú: **Roturas y robos** (`/admin/stock/perdidas`, admin) vive dentro de Stock y en ⌘K; **A quién se vendió** (`/admin/precios/cambio/[id]`) hereda el acceso de Precios.
- Sin capturas nuevas: las preguntas nuevas del manual no llevan imagen. Conviene sacar la de Roturas y robos con la instancia levantada y sumarla al menú de Stock con su página de pantalla.
