# Casos del mostrador y la caja

El vendedor (y la dueña cuando atiende) frente al mostrador: la cola del sábado, el cambio de turno, la plata que no cierra, el PIN que hace falta cuando la dueña no está. Ya hay mucho resuelto en `casos-*.md`, `objeciones-del-sabado.md` (S-01 a S-11) y `objeciones-de-los-empleados.md` (E-01 a E-07, E-13): la factura A después de la B (41), el pago partido en dos (22, E-03), anular una venta (13), el faltante de $ 5.000 (14), la seña (26), el corte de internet (35, E-07), la impresora (E-05), la sesión que se cierra (E-06) y el «¿se cobró?» (S-04) no se repiten. Estos son 25 casos que no estaban.

Cada caso lleva qué pasa, qué hace hoy el sistema (leído en el código y probado con tests) y su estado:

- **Bien**: ya funciona como tiene que funcionar.
- **Arreglado en esta tanda**: no funcionaba y se arregló, con su prueba.
- **Depende de un tercero**: no se resuelve con código (el banco, la clienta, el contador).

---

## A. La cola y el turno

### 1. Sábado, cola de seis, y el de adelante fue a buscar la plata al auto

- **Qué pasa:** la venta está cargada (cliente, doce renglones, un corte) y el cliente sale «ya vuelvo». Atrás esperan cinco.
- **Qué hacía:** había que hacer esperar a todos o vaciar la venta y tipearla de nuevo cuando volviera. La venta en curso sobrevivía a una recarga, pero era una sola.
- **Qué se cambió:** **Alt + E** (o **Poner en espera**, abajo de los productos) aparta la venta entera —cliente, renglones, corte, pago, descuento— y la pantalla queda para el siguiente. Arriba aparece **En espera** con el nombre, el total y hace cuánto; tocarla (o Alt + E con la venta vacía) la retoma, y si había otra cargada, esa pasa a esperar. Vive en el navegador de la caja, como la venta en curso: hasta seis, doce horas. No reserva stock ni congela precios: al cobrar, Go pone los de ese momento. `lib/mostrador/ventas-en-espera.ts`, `app/mostrador/en-espera.tsx`. Prueba: `tests/casos-del-mostrador.test.ts` (la tecla, el orden, el tope y el vencimiento).
- **Estado:** arreglado en esta tanda.

### 2. Se reinicia la compu con una venta a medio cargar

- **Qué pasa:** Windows actualiza solo, o alguien cierra la pestaña sin querer, con veinte renglones cargados.
- **Qué hace hoy:** la venta en curso se guarda en el navegador en cada cambio (`lib/mostrador/venta-en-curso.ts`) con el cliente, el papel, el descuento, la tarjeta, el cheque y el pago partido, y vuelve al abrir el mostrador (doce horas; la de ayer no, porque los precios pueden ser otros). La clave de la venta vuelve con ella: si el cobro había llegado antes del corte, Go la reconoce y no cobra dos veces. Las ventas en espera (caso 1) también sobreviven.
- **Estado:** bien.

### 3. Cambio de turno con la caja a medio contar

- **Qué pasa:** a las 14 la de la mañana cuenta el cajón y el de la tarde ya atiende y cobra en efectivo.
- **Qué hacía:** el cierre sumaba «Debería haber» en el servidor al momento de cerrar. La venta que entraba mientras se contaba aparecía como faltante, y la explicación escrita era para otra cifra.
- **Qué se cambió:** el cierre manda lo que la pantalla decía mientras se contaba. Si el turno se movió en el medio, no cierra: «Mientras contabas entraron $ 1.500 en efectivo: ahora debería haber $ 2.500. Contá de nuevo y cerrá.», y la pantalla trae la cifra nueva. `mostrador.CerrarCaja` (`esperadoVisto`). Prueba: `TestCasoCierreMientrasOtraCobra` y `TestMensajeDelTurnoQueSeMovio`.
- **Estado:** arreglado en esta tanda.

### 4. La caja no cierra por $ 1.200

- **Qué pasa:** contado $ 418.800, debería haber $ 420.000.
- **Qué hace hoy:** arriba de $ 1 de tolerancia (`caja.ToleranciaArqueo`) dice «faltante de $ 1.200» con la palabra y no cierra sin escribir qué pasó. Para buscarlo: el Z por medio, los movimientos del turno y, ahora, las tarjetas por lote (caso 22), que es donde suele estar (una venta cobrada en efectivo que era con débito, caso 5). Si después se descubre que se contó mal, la apertura siguiente tiene **Se contó mal** y corrige el conteo sin inventar un retiro. La dueña ve las diferencias por vendedor (manual: «Descuentos por vendedor»). Prueba: `TestCajaArqueoYMovimientos`, `TestElTurnoArrancaConLoContado`.
- **Estado:** bien.

### 5. Cobré en efectivo y pagó con débito

- **Qué pasa:** se tocó Alt + 1 en vez de Alt + 2. La caja va a dar un sobrante y el posnet, un cupón de más.
- **Qué hacía:** se arregla con **Anular y rehacer**, pero anular algo cobrado en efectivo pide el PIN de un admin siempre (es el robo clásico). Sin la dueña, la venta quedaba mal hasta el día siguiente.
- **Qué se cambió:** la anulación también se pide al celular de un admin (caso 9): autorizada, se anula sola y los renglones vuelven para cobrarlos con el medio correcto. Prueba: `TestCasoAnularADistancia`.
- **Estado:** arreglado en esta tanda.

### 6. Mucho efectivo en el cajón a media tarde

- **Qué pasa:** un sábado bueno, a las 16 hay $ 2.000.000 en el cajón.
- **Qué hace hoy:** **Ingreso o retiro** › **A la caja fuerte** saca la plata sin escribir motivo, queda en el turno y suma en la caja fuerte. No deja bajar del fondo de cambio («Podés retirar hasta…»). Prueba: `TestCajaArqueoYMovimientos`.
- **Estado:** bien.

### 7. La caja quedó abierta desde el sábado

- **Qué pasa:** el lunes el botón de la caja está verde con lo del sábado.
- **Qué hace hoy:** el botón se pone ámbar con «desde el 20/12», y el panel dice «Abierta desde el … por …: contá la plata y cerrala». Se cierra contando, y la apertura del lunes arranca con lo contado.
- **Estado:** bien.

## B. Clientes, cuenta corriente y el PIN

### 8. «Vengo de parte de Pérez Construcciones, a cuenta»

- **Qué pasa:** un chico que nadie conoce pide llevar 20 placas a la cuenta de una empresa.
- **Qué hacía:** la dueña anotaba en la ficha quiénes retiran («a cuenta retiran Juan Gómez y Carlos Ruiz»), pero esa nota se veía solo en el panel. En el mostrador, nada.
- **Qué se cambió:** al elegir al cliente, debajo del nombre aparece **Nota de la ficha** con lo que tenga escrito. La nota se carga desde **Clientes** › editar. Prueba: `TestCasoNotasDeLaFichaEnElMostrador`.
- **Estado:** arreglado en esta tanda.

### 9. Un descuento que la dueña autoriza por teléfono

- **Qué pasa:** el cliente pide 12 % y lo libre es 5 %. La dueña está en el banco y dice «dáselo».
- **Qué hacía:** el campo pedía el PIN de un admin. La única salida era que la dueña lo dictara por teléfono, delante del cliente, y un PIN dictado deja de ser suyo.
- **Qué se cambió:** debajo del PIN, **Pedirlo al celular de un admin**. A los admins les llega «Autorización pedida: Marina pide autorizar $ 10.001 abajo del precio», y en su **Inicio**, arriba de todo, la tarjeta con la cifra, quién, la sucursal y la venta, con **Autorizar** y **No**. Autorizada, Go le da al mostrador una ficha como la de un PIN correcto —del mismo motivo, atada a la clave de esa venta y a esos montos, cinco minutos— y la venta se cobra sola. Si la venta cambió, la ficha no la cubre. En la bitácora: «Autorizó a distancia lo que pidió…» y la venta dice quién autorizó. El pedido vence a los diez minutos, una sola respuesta, solo admins. `autorizacion/distancia.go`, migración 01010. Prueba: `TestCasoAutorizacionADistancia`.
- **Estado:** arreglado en esta tanda.

### 10. Cliente de cuenta corriente pasado del límite un sábado sin la dueña

- **Qué pasa:** Wood Frame debe $ 1.800.000 de $ 2.000.000 y quiere llevar $ 400.000.
- **Qué hace hoy:** «A cuenta, pasado el límite» pide el PIN (o la contraseña de un admin, si nadie cargó PIN). Ahora también se pide a distancia (caso 9): la tarjeta de la dueña dice las dos cifras si además hay descuento. La cuenta bloqueada no se autoriza de ninguna forma. Prueba: `TestLimiteDeCreditoConPIN`, `TestCasoAutorizacionADistancia`.
- **Estado:** arreglado en esta tanda.

### 11. Paga con tres medios y el efectivo con un billete grande

- **Qué pasa:** $ 15.000: $ 8.000 por transferencia, $ 5.000 con débito y el resto en efectivo, con un billete de $ 5.000.
- **Qué hacía:** el pago partido aceptaba hasta cuatro medios, pero **Con cuánto paga** solo estaba con todo en efectivo: el vuelto se sacaba con la calculadora y el ticket no lo decía. Peor: si se había tipeado antes de partir, el vuelto se calculaba contra el total.
- **Qué se cambió:** con una parte en efectivo, aparece «Con cuánto paga los $ 2.000 en efectivo», el vuelto es contra esa parte, «Faltan» si no alcanza, y el ticket dice «Recibido en efectivo» y el vuelto. Prueba: `TestCasoTresMediosConVuelto`.
- **Estado:** arreglado en esta tanda.

### 12. Un billete falso

- **Qué pasa:** al contar aparece un billete de $ 10.000 falso.
- **Qué hace hoy:** se separa, se cuenta sin él y el cierre da un faltante de $ 10.000 con «Billete falso» escrito; la dueña lo ve. En el paquete del contador, el faltante va a «Diferencias de caja (a definir)».
- **Estado:** bien. A qué cuenta va la pérdida espera al contador (es la pregunta de siempre sobre Diferencias de caja).

### 13. La transferencia que «ya te mandé» no llegó

- **Qué pasa:** el cliente muestra la captura, se va con la mercadería y a la noche la plata no está.
- **Qué hace hoy:** la venta queda cobrada por transferencia. Si el cliente tiene ficha, se arregla con **Anular y rehacer** a cuenta corriente: queda la deuda a su nombre (el PIN, o ahora a distancia). Con consumidor final no hay a quién anotársela.
- **Estado:** depende de un tercero: ver la acreditación en el momento necesita una conexión con el banco que hoy no hay. Mientras tanto, la transferencia se mira en la cuenta antes de entregar.

### 14. El precio de la góndola es otro

- **Qué pasa:** la etiqueta dice $ 38.000 y el sistema $ 41.500: el aumento del 1.º no se reimprimió.
- **Qué hacía:** el sistema cobra el de hoy; respetar el de la etiqueta es un descuento (con PIN si pasa lo libre). Pero nada en la etiqueta decía de cuándo era.
- **Qué se cambió:** la etiqueta con precio (Stock › Etiquetas) dice «al 22/12» debajo del precio: la vieja se reconoce, se le explica al cliente y se sabe cuál reimprimir. El cartel del mostrador ya tenía la fecha (caso 98).
- **Estado:** arreglado en esta tanda.

### 15. El sistema dice 0 y la placa está en el estante

- **Qué pasa:** el MDF de 18 figura sin stock, pero hay tres.
- **Qué hace hoy:** se vende igual; el aviso dice «Se vendió más de lo que hay: …» y lo vendido de más queda a la vista para contarlo (H218, caso 38). Prueba: `TestLaVentaAvisaLoVendidoDeMas`.
- **Estado:** bien.

## C. El puesto

### 16. El vendedor se va y deja la sesión abierta

- **Qué pasa:** Marina se va a almorzar; Lucas vende, anula y cobra con la sesión de ella.
- **Qué hacía:** la sesión dura 30 días (E-06). El nombre era un texto gris; no había cómo cambiar de persona sin ir al panel.
- **Qué se cambió:** arriba a la derecha, el nombre con **Cambiar**: cierra la sesión y vuelve al ingreso («Entrá con tu usuario: lo que vendas sale a tu nombre») con el mostrador como destino. La venta a medio cargar y las que esperan siguen ahí, porque son de la caja.
- **Estado:** arreglado en esta tanda.

### 17. El mostrador en la tablet, sin teclado

- **Qué pasa:** en la tablet vertical no hay Alt ni F2.
- **Qué hace hoy:** todo lo que tiene tecla tiene botón (medios, papel, partir, presupuesto, caja, cobrar), de 44 px (S-08). Lo nuevo también: **Poner en espera**, **Cambiar** y **Pedirlo al celular de un admin** son botones.
- **Estado:** bien (con lo de esta tanda).

### 18. Un corte y unos tornillos en la misma venta

- **Qué pasa:** el carpintero pide 8 piezas de melamina y una caja de tornillos.
- **Qué hace hoy:** se cobra todo junto. El pedido queda «Preparando» hasta que el corte sale de la máquina; el stock de los tornillos baja al cobrar y el remito del retiro no lo vuelve a sacar. Si el corte ya estaba terminado, nace listo para entregar. Prueba: `TestCobrarUnCorteDeLaCola`, `TestElRemitoDeUnaVentaYaEntregadaNoDescuentaDosVeces`.
- **Estado:** bien.

### 19. Devuelve una placa que pagó con tarjeta

- **Qué pasa:** se llevó dos fenólicos con crédito y devuelve uno.
- **Qué hace hoy:** **Devolver una parte** en Ventas de hoy; con factura sale la nota de crédito, y lo que vuelve «por afuera» (posnet o banco) queda dicho con su cifra para hacer la devolución en el posnet. No sale del cajón. Prueba: `TestLaDevolucionPorAfueraConTarjetaTieneReintegro`.
- **Estado:** bien.

### 20. Quiere cambiar una cosa por otra

- **Qué pasa:** se llevó tirantes de 3 m y los quiere de 4 m.
- **Qué hace hoy:** **Devolver una parte** de lo que trae y venta nueva de lo que se lleva. La plata vuelve por donde se pagó (el cajón, su cuenta o por afuera) y la venta nueva entra aparte; con ficha y saldo a favor, la venta nueva puede ir a su cuenta y lo usa.
- **Estado:** bien.

### 21. Compra 40 placas y las retira de a 10

- **Qué pasa:** se cobra todo hoy y la obra retira en cuatro viajes.
- **Qué hace hoy:** **Acopio**: se cobra, el stock queda reservado y cada retiro sale con su remito desde la ficha del pedido; el último consume lo que quedaba de la reserva. Prueba: `TestElUltimoRetiroConsumeElRestoDeLaReserva`.
- **Estado:** bien.

### 22. El posnet cierra el lote y no coincide

- **Qué pasa:** el papel del cierre del posnet dice «Visa lote 12: 14 cupones, $ 1.234.000» y el Z dice «Débito $ 1.240.000».
- **Qué hacía:** el Z sumaba por medio, sin lote ni tarjeta: la diferencia de un cupón se buscaba con el dedo en la lista de ventas.
- **Qué se cambió:** el panel de la caja tiene **Tarjetas por lote**: débito y crédito por tarjeta y lote, con la cantidad de cupones y el total, sin las vendidas y anuladas en el turno. Lo cargado sin lote dice «sin lote». `caja.LotesDelTurno`. Prueba: `TestCasoLotesDelPosnet`.
- **Estado:** arreglado en esta tanda.

### 23. Tres cuotas «con recargo»

- **Qué pasa:** el cliente quiere 6 cuotas y el banco cobra interés; la dueña quiere pasárselo.
- **Qué hace hoy:** la tarjeta se cobra en cuotas por el total (las sin interés las financia el banco). Las escalas por medio de pago solo descuentan (0,5 a 50 %): no hay recargo.
- **Estado:** depende de la clienta y del contador. Preguntas: ¿se cobra recargo por cuotas, cuánto y desde cuántas? Y para el contador: ¿el recargo es más precio (va en la factura con IVA) o un interés aparte?

### 24. Quiere pagar en dólares

- **Qué pasa:** un cliente ofrece USD 300 en billetes.
- **Qué hace hoy:** no hay medio «dólares»: la caja es en pesos.
- **Estado:** depende de la clienta y del contador. Preguntas: ¿se aceptan dólares y a qué cotización? Y para el contador: ¿cómo se registra la moneda extranjera en la caja y la diferencia de cambio al venderlos?

### 25. Cinco PIN mal y el mostrador bloqueado

- **Qué pasa:** el encargado no se acuerda del PIN, prueba cinco veces y el mostrador queda bloqueado quince minutos con la cola esperando.
- **Qué hacía:** había que esperar, o que un admin entrara al panel a destrabarlo.
- **Qué se cambió:** la autorización a distancia (caso 9) no pasa por el tope de errores, porque no hay nada que adivinar: la dueña autoriza desde el celular y la venta sale. El bloqueo sigue frenando a quien prueba PIN. Prueba: `TestCasoPINBloqueadoSeDestrabaADistancia`.
- **Estado:** arreglado en esta tanda.

---

## Cómo se verificó

- `go build ./...` y `go vet` de `mostrador`, `autorizacion`, `caja` y `cmd/mjbj`.
- `go test` contra la base de prueba, solo de lo tocado: `TestCasoTresMediosConVuelto`, `TestCasoCierreMientrasOtraCobra`, `TestMensajeDelTurnoQueSeMovio`, `TestCasoLotesDelPosnet`, `TestCasoNotasDeLaFichaEnElMostrador`, `TestCasoAutorizacionADistancia`, `TestCasoAnularADistancia`, `TestCasoPINBloqueadoSeDestrabaADistancia` y los vecinos (`TestPrecioBajoLaLista`, `TestLimiteDeCreditoConPIN`, `TestElTurnoArrancaConLoContado`, `TestMes23ConCuantoPago`, `TestBuscadorYClientes`); todo `autorizacion`; `TestAccesoPorPantalla` (las cuatro rutas nuevas) y los contratos de `api`.
- `npx tsc --noEmit`, eslint de lo tocado y vitest de `tests/casos-del-mostrador.test.ts`, `tests/atajos.test.ts`, `tests/objeciones-sabado.test.ts`, `tests/mostrador-foco.test.ts`, `tests/rutas-entidad.test.ts`, `tests/manual.test.ts` y `tests/manual-del-menu.test.ts`.
- Contratos regenerados (`go generate ./api`, `npm run api:gen`), `sqlc generate` y el espejo de drizzle (la tabla nueva es solo de Go). Migración **01010** (`autorizaciones_a_distancia`).
- **No se recorrió en el navegador.** Lo nuevo (la fila **En espera** y **Poner en espera**, **Cambiar** en la barra, **Con cuánto paga** en el pago partido, **Tarjetas por lote**, la **Nota de la ficha**, el botón y la espera de **Pedirlo al celular**, la tarjeta **Pide autorización** del inicio a 375 px y la fecha de la etiqueta impresa) no se miró en la compu, la tablet ni el teléfono, ni en claro y oscuro. Usa las piezas de siempre (botones de 44 px, `tarjeta-atencion`, `estado-espera`, tokens de color), pero falta mirarlo.

## Estado

| # | Caso | Estado |
|---|---|---|
| 1 | El de adelante fue al auto: venta en espera | Arreglado: Alt + E y **En espera** |
| 2 | Se reinicia la compu con la venta a medio cargar | Bien: venta en curso guardada |
| 3 | Cambio de turno con la caja a medio contar | Arreglado: el cierre contra lo que se vio |
| 4 | La caja no cierra por $ 1.200 | Bien: diferencia con motivo, «Se contó mal» |
| 5 | Cobré en efectivo y pagó con débito | Arreglado: anular a distancia |
| 6 | Mucho efectivo a media tarde | Bien: retiro a la caja fuerte |
| 7 | La caja quedó abierta desde el sábado | Bien: ámbar con el día |
| 8 | «Vengo de parte de…» a cuenta | Arreglado: la nota de la ficha en el mostrador |
| 9 | Descuento autorizado por teléfono | Arreglado: autorización a distancia (01010) |
| 10 | Cuenta pasada del límite sin la dueña | Arreglado: a distancia |
| 11 | Tres medios y el billete grande | Arreglado: vuelto de la parte en efectivo |
| 12 | Billete falso | Bien; la cuenta de la pérdida espera al contador |
| 13 | La transferencia no llegó | Depende de un tercero: el banco |
| 14 | La góndola dice otro precio | Arreglado: la etiqueta con su día |
| 15 | Stock 0 y está en el estante | Bien (H218) |
| 16 | Sesión abierta de otro | Arreglado: **Cambiar** de vendedor |
| 17 | La tablet sin teclado | Bien: todo tiene botón, también lo nuevo |
| 18 | Corte y producto en la misma venta | Bien |
| 19 | Devolución pagada con tarjeta | Bien: por afuera, con su cifra |
| 20 | Cambiar una cosa por otra | Bien: devolución y venta nueva |
| 21 | Acopio retirado en partes | Bien |
| 22 | El lote del posnet no coincide | Arreglado: **Tarjetas por lote** |
| 23 | Cuotas con recargo | Depende de la clienta y del contador |
| 24 | Pagar en dólares | Depende de la clienta y del contador |
| 25 | PIN bloqueado con la cola esperando | Arreglado: a distancia no pasa por el tope |

## Preguntas para la clienta y el contador

- **Recargo por cuotas (23):** ¿se cobra, cuánto y desde cuántas cuotas? Para el contador: ¿es precio (con IVA, en la factura) o interés aparte?
- **Dólares (24):** ¿se aceptan y a qué cotización? Para el contador: ¿cómo va la moneda extranjera en la caja y la diferencia de cambio?
- **Diferencias de caja (12):** el faltante por un billete falso, ¿a qué cuenta? Es la misma cuenta «a definir» de todos los faltantes.
