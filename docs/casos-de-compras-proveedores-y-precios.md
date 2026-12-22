# Casos de compras, proveedores y precios

La dueña, del lado de la compra: lo que manda cada proveedor (listas en Excel, en PDF, en dólares, por caja), a quién conviene pedirle, lo que llega distinto de lo pedido, cómo se le paga y cuánto se le debe, y qué pasa con lo comprado contra lo vendido.

Son 25 casos. Antes se leyeron `casos-*.md` y `objeciones-*.md` para no repetir lo ya resuelto: el aumento por rubro con redondeo (dueña 1), el aumento programado (56), la lista del proveedor en Excel con su deshacer (58), el margen negativo y el aviso de la compra más cara (47), la orden que se arma sola por stock mínimo (79), el cambio de proveedor (97), cuánto se les debe (99), la orden que llega en dos entregas (segunda 23, D-02) y las recepciones del depósito (casos del depósito 1 a 4). Cuando un caso toca uno de esos, se nombra dónde está.

Cada caso lleva qué pasa, qué hace hoy el sistema (leído en el código y probado con tests) y su estado:

- **Bien**: ya funciona como tiene que funcionar.
- **Arreglado en esta tanda**: no funcionaba y se arregló, con su prueba.
- **Espera al contador**: es una decisión contable, no de programación. Se dice cuál es la pregunta.

---

## A. La lista del proveedor

### 1. La lista nueva llega en PDF

- **Qué pasa:** Maderas del Sur manda la lista de diciembre con un 8 % de aumento, en PDF. No tiene Excel.
- **Qué hacía:** la lista se subía solo en CSV o Excel. Con un PDF decía «Hace falta un Excel» y había que tipear la lista entera en una planilla.
- **Qué se cambió:** en la lista del proveedor, **Cómo vino la lista** tiene **Excel o CSV** y **PDF: copiar y pegar**. Se copia la tabla desde el visor del PDF y se pega. De cada renglón se toma la primera palabra como código, el último número como precio y lo del medio como descripción (`planilla.GrillaDeTextoPegado`). Los títulos y el «Página 1 de 3» no tienen precio y no entran, o quedan sin aparear sin tocar nada. La vista previa es la misma de siempre, con el 8 % renglón por renglón, el margen de cada producto mantenido y lo que baja destildado. Lo pegado no pisa las columnas del Excel que ya estaban guardadas para ese proveedor. Pruebas: `TestGrillaDeTextoPegado`, `TestListaPegadaDesdeUnPdf`.
- **Estado:** arreglado en esta tanda. El PDF no se lee como archivo a propósito: sacar una tabla de un PDF es adivinar. Copiar y pegar deja ver cada renglón antes de aplicar.

### 2. La lista viene en dólares

- **Qué pasa:** el proveedor de herrajes importados pasa los precios en US$. La bisagra cazoleta sale US$ 12,50.
- **Qué hacía:** no había moneda. O se convertía el Excel a mano, o el costo quedaba en $ 12,50 y el precio sugerido bajaba un 99 %.
- **Qué se cambió:** **Moneda de la lista: Pesos / Dólares**. Con dólares se pide **Dólar de hoy**, y sin él no se lee la lista («Escribí a cuánto está el dólar hoy»). Cada renglón muestra el precio en dólares y el costo ya en pesos, y el margen de cada producto se mantiene. El perfil del proveedor recuerda la moneda. La lista aplicada guarda el dólar que se usó, y el historial de precios lo dice: «Lista de … en dólares (US$ 1 = $ 1.180,5)». Migración 01030. Prueba: `TestListaDelProveedorEnDolares`.
- **Estado:** arreglado en esta tanda. La factura de compra en dólares es otra cosa: caso 22.

### 3. El proveedor trae un producto nuevo

- **Qué pasa:** en la lista aparece «MS-0921 Melamina Roble Kendal 18 mm», que antes no traía. La dueña ya lo dio de alta en Productos (dueña 6).
- **Qué hacía:** la lista aparea por el código guardado del proveedor o por nuestro SKU. El código guardado solo nacía de la migración de ISIS, así que cada producto nuevo quedaba en «No está en el catálogo» en todas las listas, para siempre. Su costo de reposición no se cargaba nunca y la orden de compra no lo sugería.
- **Qué se cambió:** cada renglón de **No están en el catálogo** tiene **Es…**: se busca el nuestro por nombre, medida o código y se toca. El código queda guardado para ese proveedor, y la vista previa se vuelve a leer sola y ya lo trae con su costo. Si son cinco o menos, la lista se abre sola. Una medida dada de baja no se aparea («volvé a ponerla a la venta»). El vendedor no puede. Queda en la bitácora. Prueba: `TestAparearUnCodigoDelProveedor`.
- **Estado:** arreglado en esta tanda.

### 4. El proveedor cambió el código de un producto

- **Qué pasa:** el fenólico de 18 era «FEN18» y ahora es «F-18-122244».
- **Qué hacía:** lo mismo que el caso 3: el código nuevo quedaba sin aparear y el fenólico dejaba de actualizarse sin que nadie lo notara.
- **Qué se cambió:** se aparea con **Es…**, igual que el caso 3. Si el proveedor reusa un código viejo para otro producto, se reaparea y el costo que traía no se arrastra a la otra medida. La bitácora dice «antes era …». Prueba: `TestAparearUnCodigoDelProveedor`.
- **Estado:** arreglado en esta tanda.

### 5. La lista trae precios que bajan

- **Qué pasa:** con el aumento, un par de renglones vienen más baratos. Casi siempre es una columna mal leída.
- **Qué hace hoy:** en la vista previa lo que baja va en rojo con flecha para abajo y arranca destildado: hay que tildarlo a propósito. El cartel de confirmar dice «Hay precios que bajan» (M2S1-001, M2S1-003).
- **Estado:** bien.

### 6. El proveedor lista la caja y nosotros vendemos suelto

- **Qué pasa:** el tornillo 6x40 viene en caja de 100 a $ 12.000 neto, y en el mostrador se vende por unidad.
- **Qué hacía:** el costo de la caja quedaba como costo del tornillo. El precio sugerido salía cien veces más alto, o había que dividir a mano en el Excel.
- **Qué se cambió:** al aparear con **Es…** se escribe **Cada uno trae** (100). Desde ahí la vista previa divide: el tornillo cuesta $ 120 y, con el margen de hoy, el precio sugerido es el de un tornillo. El renglón dice «trae 100: costo por unidad». Migración 01031. Prueba: `TestLaCajaDeCienSeVendeSuelta`.
- **Estado:** arreglado en esta tanda.

## B. Comprar

### 7. ¿A cuánto lo compré la última vez, y a quién?

- **Qué pasa:** el corredor de Aglomerados Norte ofrece el MDF de 18. La dueña quiere comparar con lo que pagó.
- **Qué hacía:** el costo promedio estaba en Precios. El costo de cada proveedor solo se veía al armar una orden, de a una medida y eligiendo antes el proveedor. Las compras anteriores había que buscarlas recepción por recepción.
- **Qué se cambió:** la ficha del producto tiene **Compras**. En **Lo que piden hoy** va la última lista de cada proveedor activo, del más barato al más caro. En **Últimas compras** van las últimas 8, con fecha, proveedor, cantidad y costo sin IVA, y cada una abre su recepción. Lleva costos, así que solo la ve quien entra a Compras. Prueba: `TestLasComprasDelProducto`.
- **Estado:** arreglado en esta tanda.

### 8. Dos proveedores traen lo mismo a distinto costo

- **Qué pasa:** el fenólico de 18 lo traen Maderas del Sur ($ 17.640) y Aglomerados Norte ($ 15.000).
- **Qué hacía:** **Armar órdenes** (caso 79) agrupa por el proveedor habitual, que es el de la última compra. Que otro lo tuviera más barato no se veía en ningún lado.
- **Qué se cambió:** en **Armar órdenes**, si otro proveedor activo lo trae al menos 1 % más barato en su última lista, el renglón dice «Aglomerados Norte lo tiene a $ 15.000 (15 % menos que $ 17.640)», con **Pedírselo a Aglomerados Norte**. Ese botón abre la orden a ese proveedor con esa medida y esa cantidad. Un proveedor dado de baja no cuenta. Prueba: `TestReponerAvisaQuienLoTieneMasBarato`.
- **Estado:** arreglado en esta tanda.

### 9. El único proveedor de un producto cerró

- **Qué pasa:** el que traía el machimbre dejó de trabajar y se lo dio de baja.
- **Qué hace hoy:** **Armar órdenes** busca el proveedor habitual solo entre los activos. Lo de un proveedor dado de baja va a **Sin proveedor habitual** y se elige otro al armar la orden (caso 97). Lo comprado y su cuenta quedan.
- **Estado:** bien.

### 10. La factura trae un precio distinto del de la orden

- **Qué pasa:** se pidieron 100 placas a $ 20.800 y la factura dice $ 21.300.
- **Qué hace hoy:** al cargar la factura sobre su remito, la diferencia se ve. Si quien la carga la acepta, pasa al costo de la mercadería, y el costo promedio queda con lo facturado. Si la factura es más cara, avisa qué productos quedan con poco margen (caso 47). Prueba: `TestLaDiferenciaDeLaFacturaPasaAlCosto`.
- **Estado:** bien.

### 11. La factura cobra más cantidad que la que llegó

- **Qué pasa:** la orden era de 20 correderas, llegaron 16 y la factura cobra 20.
- **Qué hace hoy:** si la diferencia es justo lo que de la orden no llegó, no se pasa al costo: «La diferencia es mercadería que no llegó». Se le reclama al proveedor, o se compensa con su nota de crédito. Prueba: `TestDiferenciaPorCantidadNoPasaAlCosto`.
- **Estado:** bien.

### 12. El flete del proveedor viene en el remito

- **Qué pasa:** el remito de 40 placas trae $ 60.000 de flete.
- **Qué hace hoy:** la recepción tiene **Flete y otros gastos, netos**. El flete se reparte en el costo de cada renglón según su importe, con los mismos resultados que el TypeScript, al centavo (`TestCostoComoTS`, `TestDeudaDeRecepcionSinCentavosSueltos`). El flete que paga la maderera en el viaje de reparto es otra cosa (caso 80).
- **Estado:** bien.

### 13. Mercadería fallada: el proveedor manda nota de crédito

- **Qué pasa:** cinco placas vinieron con la cara rayada. Se las lleva el proveedor y manda la nota de crédito.
- **Qué hace hoy:** se carga la nota de crédito con **Devuelve mercadería**. Lo devuelto sale del stock con su costo, el costo promedio se recalcula y la nota queda a favor, aplicable a una factura. Prueba: `TestNotaDeCreditoConDevolucion`, `TestNotaDeCreditoAplicadaALaFactura`. Lo que el depósito anota cuando llegan rotas está en los casos del depósito, 3.
- **Estado:** bien.

## C. Pagar

### 14. Pagarle con dos e-Cheqs a 30 y 60 días

- **Qué pasa:** se le pagan $ 200.000 a Maderas del Sur con dos e-Cheqs propios de $ 100.000, uno a 30 días y otro a 60.
- **Qué hace hoy:** el pago se parte en dos renglones e-Cheq, cada uno con su número y su fecha. Cada cheque nace **Entregado**, con su fecha de pago, y el pago dice los dos. Un e-Cheq no sale por el circuito B, porque queda registrado en el banco. Prueba nueva: `TestPagoConDosEcheqsA30Y60`. Ya estaban `TestPagoConRetencionesYCheques` y `TestElEndosoNoCruzaDeCircuito`.
- **Estado:** bien.

### 15. ¿Qué cheques propios debitan esta semana?

- **Qué pasa:** el lunes la dueña quiere saber cuánta plata tiene que tener en el banco hasta el domingo.
- **Qué hace hoy:** **Cheques** separa **A cobrar** de **A cubrir**: los propios entregados, que debitan de la cuenta. Los ya pasados de fecha dicen «puede debitar ya». El inicio suma los de los próximos siete días con los vencidos (`reportes.ChequesDeLaSemana`). Cuando el banco debita, se marca **Debitó**. Los cheques recibidos que vencen están en el caso 11 de la dueña.
- **Estado:** bien.

### 16. Un cheque propio rebotó

- **Qué pasa:** el proveedor deposita el cheque y el banco lo rechaza.
- **Qué hace hoy:** al marcarlo rechazado, la deuda vuelve a la cuenta del proveedor y se paga como una factura más, con otro medio. El pago original ya no se puede anular: «La deuda ya volvió a la cuenta del proveedor con el rechazo». Prueba: `TestChequeRechazadoSePagaComoUnaFactura`.
- **Estado:** bien.

### 17. Un adelanto antes de que llegue la factura

- **Qué pasa:** el proveedor pide la mitad por adelantado para cargar el camión.
- **Qué hace hoy:** el pago sin facturas tildadas queda **A cuenta, sin aplicar**. Cuando llega la factura, ese saldo a favor la cancela. Prueba: `TestElEndosoNoCruzaDeCircuito`, que paga sin imputar.
- **Estado:** bien.

### 18. Dejar de trabajar con un proveedor (y volver)

- **Qué pasa:** se deja de comprarle a un proveedor que todavía tiene una orden enviada, o un remito sin factura. Tres meses después se le vuelve a comprar.
- **Qué hacía:** **Dar de baja** lo pasaba a inactivo sin mirar nada. Sale del selector de facturas y de órdenes, así que la factura de la mercadería ya recibida no tenía dónde cargarse. Y no había vuelta atrás: ninguna pantalla lo volvía a activar.
- **Qué se cambió:** con una orden sin recibir o un remito sin factura, la baja no se hace y dice qué falta: «tiene 1 orden sin recibir: recibí lo que falta, o cerrá la orden…». La deuda no traba la baja, porque se le sigue pagando desde Pagos. Dado de baja, la ficha tiene **Volver a activarlo**, que deja rastro en la bitácora. Prueba: `TestBajaYAltaDelProveedor`.
- **Estado:** arreglado en esta tanda.

### 19. ¿Qué facturas de proveedores vencen esta semana?

- **Qué pasa:** para juntar la plata del viernes.
- **Qué hace hoy:** **Facturas de compra** por pagar se ordena por vencimiento, la que vence primero arriba. Cada una dice su fecha, «Vence hoy» o, en rojo, «hace N días», y arriba van lo impago y lo vencido. Una que vence hoy no está vencida (`TestFacturaQueVenceHoyNoEstaVencida`). Cuánto se le debe a cada uno está en el caso 99.
- **Estado:** bien.

### 20. Descuento por pago anticipado

- **Qué pasa:** el proveedor da 5 % pagando de contado a 10 días. Está cargado en sus **Condiciones de pago** (`bonificacionPct`).
- **Qué hace hoy:** la condición queda escrita en la ficha, pero el pago no descuenta nada solo. Si el proveedor manda la nota de crédito por el descuento, se carga y se aplica a la factura (caso 13). Si no la manda, hoy la diferencia queda como deuda, salvo un ajuste en su cuenta.
- **Estado:** espera al contador. **La pregunta:** el descuento por pronto pago que no viene con nota de crédito del proveedor, ¿se registra como un ajuste de la cuenta (descuento obtenido, resultado financiero) o se le exige siempre la nota de crédito, que ajusta el crédito fiscal del IVA? Según la respuesta, el pago ofrece «aplicar la bonificación» o no.

## D. Con los de afuera

### 21. El proveedor también es cliente

- **Qué pasa:** el aserradero de la vuelta le vende tablas a la maderera y le compra placas. Quiere «cruzar» lo que se deben.
- **Qué hace hoy:** son dos fichas, la del proveedor y la del cliente, cada una con su cuenta. Se cobra con un recibo y se paga con un pago, y nada las cruza.
- **Estado:** espera al contador. **La pregunta:** ¿la compensación se documenta como un pago y un cobro por el mismo importe en la misma fecha (cada uno en su libro), o con un acta de compensación que cancela los dos saldos sin movimiento de fondos? Con la respuesta se suma «Compensar» en las dos fichas.

### 22. La factura del proveedor viene en dólares

- **Qué pasa:** el importador factura en US$ con el tipo de cambio del día.
- **Qué hace hoy:** la factura de compra se carga en pesos, con lo que dice el papel en pesos. La lista en dólares (caso 2) es solo para costos.
- **Estado:** espera al contador. **La pregunta:** con una factura en dólares, ¿la deuda se lleva en dólares y la diferencia de cambio al pagar va a resultados, o se registra en pesos al cambio de la factura y se paga ese importe? ARCA pide la moneda y la cotización en el libro IVA compras digital: ¿se informan?

## E. Productos y números

### 23. Un producto que ya no se consigue

- **Qué pasa:** el proveedor discontinuó la melamina Gris Humo.
- **Qué hace hoy:** **Se vende / Consultar / Oculto** desde la ficha (dueña 2) y las medidas que se sacan quedan en **Medidas sacadas**, con **Volver a poner**. Nada se borra. Los pedidos, las facturas y los reportes siguen mostrando lo vendido. **Armar órdenes** no la propone y la lista del proveedor no se le aparea (caso 3). **Candidatos a baja** sugiere lo que hace meses que no se vende.
- **Estado:** bien.

### 24. Lo comprado contra lo vendido del mes

- **Qué pasa:** «En noviembre compré 200 placas de fenólico. ¿Cuántas vendí?»
- **Qué hacía:** lo vendido estaba en Reportes y lo comprado en Recepciones, en dos pantallas, con dos períodos distintos y sin poder buscar un producto.
- **Qué se cambió:** **Reportes › Comprado y vendido** (también en el menú, en Números del negocio), por mes y con buscador. Por cada medida dice **Entró** (recepciones confirmadas al costo neto, menos lo devuelto al proveedor) y **Salió** (los mismos hechos que Reportes «Por producto», sin IVA, con lo devuelto por el cliente restando en su mes), cuánto hay hoy y si entró más de lo que salió o al revés. Arriba van los dos totales del mes. Una recepción del 30/9 a las 22 es de septiembre. Mezcla los dos circuitos, así que el contador no entra, igual que en Reposición. Prueba: `TestCompradoYVendidoDelMes`.
- **Estado:** arreglado en esta tanda.

### 25. El aumento llega también al precio de los profesionales

- **Qué pasa:** después de aplicar la lista del proveedor, ¿el carpintero sigue con su 10 % menos sobre el precio nuevo?
- **Qué hace hoy:** la lista de profesionales es un porcentaje sobre la general (**Precios › Listas**, `porcentaje_sobre_general`), así que se mueve sola con cada aumento, sea por rubro, programado o con la lista del proveedor. Lo que cambia es la general, con su renglón en Últimos cambios y su deshacer (caso 58). Lo único que no se mueve es una medida con precio propio cargado en la lista de profesionales: es a propósito, y se ajusta eligiendo esa lista en el aumento (dueña 1).
- **Estado:** bien.

---

## Estado

| # | Caso | Estado |
|---|---|---|
| 1 | La lista llega en PDF | arreglado (pegar desde el PDF) |
| 2 | La lista viene en dólares | arreglado (migración 01030) |
| 3 | El proveedor trae un producto nuevo | arreglado (**Es…**) |
| 4 | El proveedor cambió el código | arreglado |
| 5 | La lista trae precios que bajan | bien |
| 6 | La caja de 100 se vende suelta | arreglado (migración 01031) |
| 7 | ¿A cuánto lo compré y a quién? | arreglado (ficha del producto) |
| 8 | Dos proveedores, distinto costo | arreglado (Armar órdenes) |
| 9 | El único proveedor cerró | bien |
| 10 | Factura con otro precio | bien |
| 11 | Factura con más cantidad | bien |
| 12 | Flete en el remito | bien |
| 13 | Nota de crédito por fallada | bien |
| 14 | Dos e-Cheqs a 30 y 60 | bien (prueba nueva) |
| 15 | Cheques propios de la semana | bien |
| 16 | Cheque propio rechazado | bien |
| 17 | Adelanto al proveedor | bien |
| 18 | Baja y vuelta del proveedor | arreglado |
| 19 | Facturas que vencen | bien |
| 20 | Descuento por pronto pago | espera al contador |
| 21 | Proveedor que es cliente | espera al contador |
| 22 | Factura en dólares | espera al contador |
| 23 | Producto discontinuado | bien |
| 24 | Comprado contra vendido | arreglado (Reportes) |
| 25 | Profesionales con el aumento | bien |

## Lo que espera al contador

1. **Pronto pago sin nota de crédito (20).** ¿Ajuste de la cuenta del proveedor como descuento obtenido, o siempre con la nota de crédito del proveedor (que ajusta el IVA)?
2. **Compensar con quien es proveedor y cliente (21).** ¿Pago y cobro por el mismo importe, o un acta de compensación sin movimiento de fondos?
3. **Facturas de compra en dólares (22).** ¿Deuda en dólares con diferencia de cambio al pagar, o en pesos al cambio de la factura? ¿Se informa la moneda en el libro IVA compras digital?

## Lo que no se verificó

- Las pantallas nuevas y las cambiadas (lista del proveedor con moneda, pegado y **Es…**; **Armar órdenes** con el más barato; **Compras** en la ficha del producto; **Comprado y vendido**; **Volver a activarlo**) se revisaron con `tsc` y `eslint`, no en el navegador: en esta tanda no se levantó `next dev`. Falta recorrerlas a 375 px, en claro y en oscuro, y sacar sus capturas para el manual.
- El pegado se probó con un texto armado como el que deja un visor de PDF. Cada visor copia las tablas a su manera, así que falta probarlo con un PDF real de un proveedor.
