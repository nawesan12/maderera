# Casos del depósito, el aserradero y el contador

Los 100 casos de la dueña y las objeciones miran el sistema desde el mostrador y desde la dueña. Acá están los otros tres puestos, en su día a día: el que baja el camión y cuenta placas, el que corta frente a la seccionadora con guantes y ruido, y el contador que cierra el mes (y en nueve días, el año).

Son 30 casos: 10 por puesto. Antes se leyeron `casos-*.md`, `objeciones-*.md` y las pantallas de cada rol (`lib/roles.ts`, `components/admin/secciones.ts`), para no repetir lo que ya está resuelto. Cuando un caso ya tenía respuesta, se nombra dónde está.

Cada caso lleva qué pasa, qué hace hoy el sistema (leído en el código y probado con tests) y su estado:

- **Bien**: ya funciona como tiene que funcionar.
- **Arreglado en esta tanda**: no funcionaba y se arregló, con su prueba.
- **Depende de un tercero**: no se resuelve con código.
- **Espera al contador**: es una decisión contable, no de programación. Se dice cuál es la pregunta.

---

## Depósito

### 1. El camión trae menos de lo pedido

- **Qué pasa:** la orden decía 120 placas de fenólico y bajaron 100.
- **Qué hace hoy:** en **Recepciones › Por recibir**, el depósito toca **Recibir** y corrige **Vino**. Al lado dice «faltan 20», y antes de confirmar avisa que lo que falta queda esperando en la orden. La orden queda **parcial** (D-02, caso 23). El depósito no ve costos (H097).
- **Estado:** bien.

### 2. El camión llega sin remito

- **Qué pasa:** el chofer se olvidó el remito, o el proveedor lo manda por correo a la tarde.
- **Qué hacía:** se podía recibir sin número, pero después no había dónde escribirlo. La recepción quedaba «Sin remito» para siempre. Cuando llegaba la factura, el admin tenía que adivinar cuál de los «Sin remito» era.
- **Qué se cambió:** la recepción en borrador tiene **N.º de remito**, y el depósito lo escribe cuando aparece. Si otra recepción del mismo proveedor ya tiene ese número, lo dice («Ya hay una recepción con ese remito para este proveedor»). Queda en la bitácora. Si el campo no se manda, el remito que ya estaba no se borra. Prueba: `TestElDepositoAnotaElRemitoYLoQuePaso`.
- **Estado:** arreglado en esta tanda.

### 3. Llegan placas rotas

- **Qué pasa:** dos placas de melamina llegaron con las esquinas golpeadas, y el chofer se las lleva de vuelta.
- **Qué hacía:** en **Vino** se ponía solo lo sano y la diferencia quedaba pendiente en la orden, que es lo correcto. Pero no quedaba escrito por qué faltaban: para el admin era un faltante igual a cualquier otro, y al reclamar no sabía que eran roturas.
- **Qué se cambió:** al lado del remito, **Qué pasó** («2 placas rotas, volvieron con el chofer»). Lo escribe quien recibe, sin ver precios, y se ve en la recepción confirmada. Si lo roto se quedó en el galpón, se devuelve al proveedor desde Compras (manual: «Devolver al proveedor»). Misma prueba que el caso 2.
- **Estado:** arreglado en esta tanda.

### 4. Llega un camión sin orden de compra

- **Qué pasa:** el proveedor de siempre manda mercadería que se pidió por teléfono.
- **Qué hace hoy:** la recepción suelta (**Nueva recepción**) es del admin, porque pide el costo neto de cada renglón, y el costo promedio que mezcla no se puede deshacer. El depósito descarga y le avisa al admin, que la carga con el remito (manual: «¿Cómo cargo un camión que llegó sin orden de compra?»).
- **Estado:** bien. Es a propósito: el depósito no ve ni carga costos.

### 5. El stock del sistema no coincide con el galpón

- **Qué pasa:** el sistema dice 14 placas de MDF de 18 y en el estante hay 11.
- **Qué hace hoy:** en **Stock**, **Contar** deja el número contado y anota la diferencia como «Conteo», con quién y cuándo (caso 38). Lo que está en un camión en reparto no se cuenta como faltante (H166). Si lo contado queda por debajo de lo reservado, se acepta igual y el faltante queda a la vista (H218).
- **Estado:** bien.

### 6. El inventario de fin de año, por sectores

- **Qué pasa:** el 30/12 se cierra temprano para contar todo, entre tres personas.
- **Qué hace hoy:** **Inventario** se abre por sectores, cada uno cuenta el suyo y, sin señal, lo tipeado no se pierde (caso 57, E-19). El valor al costo al 31/12 va en el paquete del contador (caso 85).
- **Estado:** bien.

### 7. Mandar placas de Casa Central al Aserradero

- **Qué pasa:** el aserradero se quedó sin fenólico de 18 y Casa Central tiene.
- **Qué hace hoy:** **Trasladar** arma un remito interno (TRA-) con varios renglones. El origen baja al salir y el destino sube cuando alguien confirma que llegó. Si llegaron 38 de 40, se anota renglón por renglón, y lo que faltó vuelve al origen o sale como faltante con su costo (H009, H112, M2S4-021). No se puede mandar lo que está reservado para clientes.
- **Estado:** bien.

### 8. Preparar los pedidos para el reparto

- **Qué pasa:** a las 7 hay que armar lo que sale en la camioneta.
- **Qué hace hoy:** el inicio del depósito tiene **Preparar pedidos** («El más viejo primero»), **Recibir mercadería**, **Salir a repartir** y **Corregir el stock**. Cada pedido tiene **Preparar remito**, y la hoja de ruta del reparto ordena las paradas (casos 27 y 67).
- **Estado:** bien.

### 9. Un retazo que alguien pide

- **Qué pasa:** un carpintero pregunta si hay un pedazo de melamina blanca de 60 × 40.
- **Qué hace hoy:** **Retazos** (`/admin/retazos`) lo ven el depósito y el aserradero. Cada sobrante se guarda con un toque desde la ficha del corte, lleva su código (R-12) y su etiqueta, y se busca por medida (casos 25 y 60, E-24).
- **Estado:** bien.

### 10. El cliente retira y firma con el dedo

- **Qué pasa:** un albañil retira 40 bolsas y firma el remito en la tablet del depósito.
- **Qué hace hoy:** la firma pide el trazo, el nombre y el DNI. Sin señal, la firma queda dibujada y el DNI no se borra (E-15). En un retiro, la firma y el DNI son obligatorios a propósito, porque son la constancia de que la mercadería salió. Se firma con el nudillo o con una lapicera, y el remito impreso tiene lugar para firmar en papel (E-16).
- **Estado:** bien.

---

## Aserradero (pantalla `/taller`, en la tablet)

### 11. La cola de la mañana

- **Qué pasa:** Lucas llega, prende la tablet y tiene que saber qué corta primero.
- **Qué hace hoy:** la cola va numerada: primero lo urgente y después lo más viejo (`ORDER BY urgente DESC, created_at`). Solo el primero lleva el botón naranja lleno (M4-091). Cada tarjeta dice el espesor primero, placas, piezas y m², y trae **Hoja de corte** y **Archivo** a un toque. Los botones miden 44 px (T-01), la pantalla no se apaga (E-09) y la letra es la de Mi cuenta (E-10).
- **Estado:** bien.

### 12. Un corte urgente se mete primero

- **Qué pasa:** el mostrador vende un corte para un cliente que espera en el auto.
- **Qué hace hoy:** quien vende lo marca **Urgente** y la tarjeta sube primera, con la llama y el color de destacado. El taller la ve sin recargar (`RefrescarEnVivo`, canal «taller»). El aserradero no puede marcar urgencias, solo empezar y terminar (`DECIDEN_EN_LA_COLA`, H115): la prioridad la decide quien habla con el cliente. La fecha que ve el cliente se corre sola en los demás (caso 55).
- **Estado:** bien.

### 13. La placa sale fallada a mitad del corte

- **Qué pasa:** en la tercera pasada la melamina salta, o la placa tenía una veta abierta que no se veía.
- **Qué hacía:** el aserradero no entra a Stock, así que la placa rota no tenía cómo salir del sistema. Bajaba otra y seguía, y el stock quedaba con una placa de más que nadie encontraba al contar. En Pérdidas no aparecía.
- **Qué se cambió:** en la ficha del corte, en cola o en la máquina, **Se falló una placa** (con «Sí, anotar»). Baja una del stock de la sucursal del corte, con el costo del día, y el libro de movimientos dice «Rotura en el taller · CRT-12». Cuenta como rotura en Pérdidas, con el corte de detalle, y en el corte queda la nota «Placa fallada 22/12 10:15 · Lucas», que se ve en su tarjeta. El plano no cambia: se baja otra y se sigue. Sin señal, el aviso lo dice y no se pierde nada (E-08). No se ofrece si la placa la trajo el cliente. Si el sistema dice que no queda ninguna, el aviso dice que llame al depósito para contar. Pruebas: `TestPlacaFallada`, `TestRoturaEnElTaller`, `TestConceptoDe`; el permiso del aserradero está en `TestAccesoPorPantalla`.
- **Estado:** arreglado en esta tanda.

### 14. El despiece no entra en la placa

- **Qué pasa:** el cliente pidió una pieza de 2800 mm y la placa mide 2750.
- **Qué hace hoy:** no llega al taller. Al cargarlo, el mostrador ve «Una pieza no entra en la placa» al lado del botón, y Go lo frena con las medidas («… (2800 × 600 mm). Corregí las medidas o elegí otra placa»). Si en la máquina el operario ve que el plano no le cierra, toca **Volver a la cola** y el mostrador lo corrige: el corte corregido conserva su lugar en la cola (M2S2-104).
- **Estado:** bien.

### 15. La máquina se para

- **Qué pasa:** se corta la correa de la seccionadora a media mañana.
- **Qué hace hoy:** lo que estaba en la máquina vuelve con **Volver a la cola** y conserva su orden. **Mantenimiento** (desde la llave del taller) anota lo que se hizo, y los avisos de sierra «cerca» o «vencida» aparecen arriba de la cola (caso 78). La fecha que se le dice al cliente sale del ritmo de las últimas dos semanas: un día parado la corre sola, sin que nadie tenga que tocar nada (caso 55).
- **Estado:** bien.

### 16. El cliente cambia el corte cuando ya está en la máquina

- **Qué pasa:** llama el carpintero: una de las piezas era de 580 y no de 600.
- **Qué hace hoy:** mientras está en cola o en la máquina, el mostrador toca **Corregir**. El corte viejo se anula y el nuevo ocupa su lugar en la cola, con la misma hora. En el taller, la tarjeta sale de «En la máquina» y vuelve a la cola corregida, sin recargar.
- **Estado:** bien.

### 17. El cliente cambia el corte cuando ya está cortado

- **Qué pasa:** lo mismo, pero el trabajo ya está terminado.
- **Qué hace hoy:** un corte terminado no se corrige («ya salió de la máquina»), porque lo cortado no vuelve a ser placa. El mostrador carga un corte nuevo, que se cobra, y lo que sobra del anterior se guarda como retazo desde su ficha. Si el error fue de la maderera, la reposición sale **sin cargo**, con su remito para firmar (H321).
- **Estado:** bien.

### 18. Terminar el día con cortes pendientes

- **Qué pasa:** a las 18 quedan cuatro trabajos en la cola.
- **Qué hace hoy:** quedan como están, en el mismo orden, para la mañana. Lo que lleva más de tres días se marca en rojo en la tarjeta. Cada tarjeta dice qué día sale, el mismo que ve el cliente. El número del encabezado («4 por hacer») no depende de lo que se busque (H119).
- **Estado:** bien.

### 19. El archivo para la máquina

- **Qué pasa:** el operario quiere cargar el plano en la seccionadora sin tipear las medidas.
- **Qué hace hoy:** cada tarjeta tiene **Archivo** (el CSV con largo, ancho, cantidad, veta y cantos, en el formato que se arma en Formato para la máquina), el PTX en prueba y la **Hoja de corte** en papel (caso 77). El `.CPrg` que lee la SCM no se puede generar: los archivos reales están cifrados con una clave del programa de SCM, y no hay especificación publicada (`docs/PTX.md`).
- **Estado:** depende de un tercero (SCM y el relevamiento en el taller, `docs/RELEVAMIENTO-TALLER.md`).

### 20. Las pasadas que de verdad se hicieron

- **Qué pasa:** el plano decía 14 pasadas y por la veta hicieron 16.
- **Qué hace hoy:** al tocar **Marcar terminado**, el taller confirma las pasadas con más y menos, y eso es lo que se cobra. Si se deshace, vuelven las que había (M4-089). La reposición sin cargo termina con un toque, sin pasadas (M3S1-038).
- **Estado:** bien.

---

## Contador

### 21. El paquete del mes

- **Qué pasa:** el 5 de cada mes el estudio pide todo el mes anterior.
- **Qué hace hoy:** **Cierre del mes** baja un `.zip` de planillas de Excel con los libros IVA de ventas y de compras, cheques, cajas, asientos, deudores, cuentas a pagar, retenciones sufridas y las existencias valorizadas. Lleva solo el circuito blanco: el filtro está en Go y tiene su prueba (`TestElContadorNoVeElB`). El contador entra directo ahí (`inicioDelRol`).
- **Estado:** bien.

### 22. El libro IVA

- **Qué pasa:** el contador arma la DDJJ con el libro de ventas y el de compras.
- **Qué hace hoy:** los dos libros bajan en CSV y Excel, con importes como números y fechas como fechas (E-22). El de ventas muestra los controles que traban el Libro IVA Digital: sin CAE, CUIT mal y saltos de numeración. El de compras se cruza con Mis Comprobantes de ARCA. El formato se revisó contra el diseño de registros oficial.
- **Estado:** bien. Lo que no tiene CAE no tiene valor fiscal hasta que esté el certificado de ARCA (E-25): eso **depende de un tercero**.

### 23. Las notas de crédito del mes

- **Qué pasa:** el contador quiere revisar solo las notas de crédito: cuántas, a quién y por qué montos.
- **Qué hacía:** Facturación las mezclaba con las facturas y no se podía filtrar por tipo. El buscador encuentra por número, CUIT o nombre, no por clase de comprobante. Había que recorrer el mes entero.
- **Qué se cambió:** el filtro **Comprobante: Todos · Facturas · Notas de crédito**, que se suma al período, a la búsqueda y a la forma de cobro. El encabezado dice «solo notas de crédito» y el total suma en negativo, como restan. Se mantiene al pasar de página. Lo filtra Go (`clase=notas`), y el contador lo usa con su cuenta de solo lectura. Prueba: `TestListadoDeAPaginas`.
- **Estado:** arreglado en esta tanda.

### 24. Los cheques en cartera

- **Qué pasa:** el contador lleva los cheques en su planilla.
- **Qué hace hoy:** **Cheques** baja la cartera entera en CSV y Excel, una fila por cheque, con el estado como lo dice la pantalla (E-21). El contador ve solo los del circuito blanco y no puede cambiar nada.
- **Estado:** bien.

### 25. El 31/12 está cerca: cerrar el año

- **Qué pasa:** el estudio quiere que el año quede cerrado y que nadie toque diciembre después.
- **Qué hace hoy:** un mes se cierra recién cuando terminó («Un mes se cierra cuando terminó»): diciembre se puede cerrar desde el 1/1. Antes de cerrar, **Cierre del mes** muestra lo que quedó colgado, cada cosa con su enlace: cajas sin cerrar, recepciones en borrador, compras sin factura, comprobantes sin autorizar y ventas anuladas con factura viva (caso 86). Cerrado, los asientos quedan congelados. Lo cierra el contador o el admin, y lo reabre solo el admin. El año entero sale en enero (caso 82) y las existencias al 31/12 van en el paquete (caso 85).
- **Estado:** bien.

### 26. La factura del proveedor llega cuando el mes ya está cerrado

- **Qué pasa:** el 10 de enero llega una factura de compra con fecha 28/12, y diciembre ya está cerrado.
- **Qué hace hoy:** el mes cerrado no deja cargar nada con esa fecha. Para destrabarlo, el admin tiene que reabrirlo.
- **Estado:** espera al contador. **La pregunta:** una factura de compra que llega tarde, ¿se imputa al mes de su fecha (y se rectifica la DDJJ) o al mes en que se recibe? Hoy el libro, los asientos y la posición de IVA leen la fecha de emisión. Hasta que el estudio decida, no se agrega el segundo cerrojo (el que dejaría entrar lo fiscal a un mes cerrado).

### 27. ¿La deuda con el proveedor nace con el remito o con la factura?

- **Qué pasa:** el contador ve una deuda con el proveedor que todavía no tiene factura.
- **Qué hace hoy:** la deuda nace cuando el depósito confirma la recepción (`LaDeudaNaceConElRemito = true`, `backend/internal/compras/recepciones.go`). Cuando llega la factura, se ata a esa recepción y no duplica la deuda.
- **Estado:** espera al contador. **La pregunta:** ¿la cuenta a pagar se registra con el remito (pasivo devengado al recibir) o recién con la factura? El cambio es una constante. Está anotada en el código como pregunta para el estudio.

### 28. Lo facturado contra lo cobrado

- **Qué pasa:** «facturaron $ 12 M en noviembre y entraron $ 9 M: ¿dónde está la diferencia?».
- **Qué hace hoy:** **Deudores** (CSV y Excel, desde Cierre del mes) lista cada factura con su saldo. Facturación muestra el saldo de cada una y separa **De contado** de **En cuenta corriente**. Cierre del mes separa lo vendido con CAE de lo facturado neto. Lo cobrado de más sin factura se reparte al emitir el recibo entre deudores, anticipos de clientes (2.1.06) y el circuito B, que el contador no ve (`docs/CONTADOR-SIN-CAE.md`).
- **Estado:** bien. Los recibos de antes del reparto se fijan una sola vez antes del primer cierre que se le mande: lo que **espera al contador** es que confirme la regla de anticipos de ese documento.

### 29. El Excel que pide

- **Qué pasa:** «el CSV me lo abre todo en una columna».
- **Qué hace hoy:** todo lo que baja el contador tiene **CSV | Excel**. El CSV va con punto y coma, coma decimal y BOM, que es lo que abre bien Excel en castellano. El `.xlsx` lleva números, fechas reales, el encabezado fijo y filtro (E-21, E-22).
- **Estado:** bien.

### 30. Qué puede ver y qué no

- **Qué pasa:** el contador entra con su usuario y pregunta por qué no ve la caja ni los precios.
- **Qué hace hoy:** entra a Cierre del mes, Facturación, ARCA, los dos libros IVA, Cheques, Reportes (solo lo facturado entero) y Sucursales lado a lado. Mira y no cambia nada (`SOLO_LECTURA`): no hay botón que emita, anule, cobre o guarde, y Go lo exige ruta por ruta (`roles.QuienModifica`). No ve precios, caja, compras, pérdidas, reposición ni el circuito B. Si quiere corregir una fecha, lo hace el admin y queda en la bitácora con su nombre (E-23). La lista está en `lib/roles.ts` y la controla `TestAccesoPorPantalla` contra cada ruta de Go.
- **Estado:** bien.

---

## Cómo se verificó

- `go build ./...` y `go vet` de `compras`, `cortes`, `stock`, `facturacion` y `cmd/mjbj`.
- `go test` contra la base de prueba, solo de lo tocado: `TestElDepositoAnotaElRemitoYLoQuePaso`, `TestRecibirOtraMedidaQueNoEstabaEnLaOrden` y `TestRecibirDeLaOrdenLoQueVinoDeMenos` (compras); `TestPlacaFallada` y `TestMantenimientoPorMetros` (cortes); `TestRoturaEnElTaller`, `TestRoboYRoturasDelAnio` y `TestConceptoDe` (stock); `TestListadoDeAPaginas` (facturación); `TestAccesoPorPantalla` (cmd/mjbj, con la ruta nueva).
- `npx tsc --noEmit`, eslint de lo tocado y vitest de `tests/manual.test.ts` y `tests/manual-del-menu.test.ts`.
- Contratos regenerados (`npm run api:gen`). No hay migraciones.
- **No se recorrió en el navegador.** Las tres pantallas tocadas (la recepción en borrador, la ficha del corte y el filtro de Facturación) no se probaron a 375 px ni en la tablet, ni en claro y oscuro. Usan las mismas piezas que el resto (campos de 44 px, `BotonesDeFiltro`, `Confirmar`, tokens de color), pero falta mirarlas.

## Estado

| # | Puesto | Caso | Estado |
|---|---|---|---|
| 1 | Depósito | Llega menos de lo pedido | Bien (D-02, caso 23) |
| 2 | Depósito | Llega sin remito | Arreglado: N.º de remito en el borrador |
| 3 | Depósito | Llegan placas rotas | Arreglado: «Qué pasó» en el borrador; lo roto queda pendiente |
| 4 | Depósito | Camión sin orden de compra | Bien: lo carga el admin, con costos |
| 5 | Depósito | El stock no coincide | Bien: Contar (caso 38, H166, H218) |
| 6 | Depósito | Inventario de fin de año | Bien (casos 57 y 85, E-19) |
| 7 | Depósito | Traslado entre sucursales | Bien: remito interno, recibir renglón por renglón |
| 8 | Depósito | Preparar pedidos para el reparto | Bien: inicio del depósito y hoja de ruta |
| 9 | Depósito | Un retazo que alguien pide | Bien: Retazos (casos 25 y 60) |
| 10 | Depósito | Retira y firma con el dedo | Bien (E-15, E-16) |
| 11 | Taller | La cola de la mañana | Bien |
| 12 | Taller | Un urgente se mete primero | Bien: lo marca el mostrador y sube solo |
| 13 | Taller | Placa fallada a mitad del corte | Arreglado: «Se falló una placa» |
| 14 | Taller | El despiece no entra | Bien: se frena al cargar |
| 15 | Taller | La máquina se para | Bien: Volver a la cola y Mantenimiento |
| 16 | Taller | El cliente cambia el corte en la máquina | Bien: Corregir conserva el lugar |
| 17 | Taller | El cliente cambia el corte ya cortado | Bien: corte nuevo; retazo; sin cargo si fue error propio |
| 18 | Taller | Terminar el día con pendientes | Bien |
| 19 | Taller | El archivo para la máquina | Depende de un tercero: el `.CPrg` de SCM |
| 20 | Taller | Las pasadas de verdad | Bien |
| 21 | Contador | El paquete del mes | Bien |
| 22 | Contador | El libro IVA | Bien; sin CAE depende de ARCA |
| 23 | Contador | Las notas de crédito del mes | Arreglado: filtro «Notas de crédito» |
| 24 | Contador | Los cheques | Bien (E-21) |
| 25 | Contador | Cerrar el año | Bien (casos 82, 85 y 86) |
| 26 | Contador | La factura de compra que llega a un mes cerrado | Espera al contador: ¿mes de la factura o de la recepción? |
| 27 | Contador | La deuda nace con el remito o con la factura | Espera al contador |
| 28 | Contador | Lo facturado contra lo cobrado | Bien; la regla de anticipos espera al contador |
| 29 | Contador | El Excel que pide | Bien (E-21, E-22) |
| 30 | Contador | Qué puede ver y qué no | Bien (`SOLO_LECTURA`, `TestAccesoPorPantalla`) |
