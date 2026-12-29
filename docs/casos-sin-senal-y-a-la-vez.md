# 20 casos sin señal y a la vez

Lo que pasa cuando la señal se corta en el peor momento, cuando dos personas tocan lo mismo y cuando un botón que mueve plata o stock se toca dos veces. Ya estaban cubiertos el mostrador sin conexión (caso 35 de la tercera tanda, E-07), el taller y la ruta sin señal (E-08, E-14, E-15, E-19), el doble Ctrl+Enter del cobro (S-04, E-13) y la sesión que se cierra en el mostrador (S-07): no se repiten, salvo donde esta pasada encontró algo nuevo.

Cada caso dice qué pasa, qué hacía el sistema (leído en el código y probado con goroutines contra la base de pruebas, o con vitest) y en qué quedó: **bien**, **arreglado** o **depende de un tercero**.

**Lo que se aprendió**, para el que siga:

- **Botón que mueve plata o stock, con clave.** La señal se corta *después* de que Go guardó: la pantalla dice que no salió y el segundo toque lo hace otra vez. Deshabilitar el botón mientras espera no alcanza. La pantalla genera la clave al abrir el formulario, Go toma un candado sobre la clave y devuelve lo que ya hizo. Ya la tenían la venta, el recibo, la devolución y los movimientos de caja; en esta pasada se sumaron el pago a proveedor, el traslado y la factura manual (migraciones 01130 y 01131).
- **Primero el candado, después la cuenta.** `SELECT …, (SELECT sum(…)) FROM t WHERE id = $1 FOR UPDATE` lee la suma con la foto de *antes* de esperar el candado: la transacción que esperó no ve lo que hizo la que la frenó. Hay que tomar el candado en una consulta y contar en otra. Así se cobraba dos veces un pedido (caso 13).
- **El formulario que manda todo pisa lo del otro.** La ficha del producto y la corrección del pedido mandan todos los valores, también los que no se tocaron. Con lo que se vio al abrir, Go sabe qué cambió de verdad.
- **Sin señal, `useActionState` tira la pantalla entera.** La acción que no llega al servidor tira una excepción y la pantalla pasa a «Algo salió mal». Para los formularios largos está `accionConSenal` (`lib/sin-senal.ts`).

---

## A. Sin señal o con la señal que va y viene

### 1. El chofer firma el remito sin datos y vuelve a tocar
**Quién:** Walter, en una obra de Batán donde la señal entra y sale.
**Qué pasa:** el cliente firma con el dedo y Walter toca **Confirmar la entrega**. La firma llega al servidor, pero la respuesta no. Cuando vuelve la señal, Walter toca otra vez.
**Hacía:** desde E-15, la firma no se pierde: el trazo, el nombre y el DNI quedan en pantalla. Pero el segundo toque decía «Este remito ya está firmado o el link venció. Pedile uno nuevo a la maderera», y Walter creía que se había perdido todo.
**Ahora:** el mismo trazo ya guardado en ese remito se toma como el reintento. Contesta como firmado y no hace nada más (ni otro aviso ni otra constancia). Otra firma sobre un remito ya firmado se sigue rechazando (`entregas.RegistrarFirma`).
**Pruebas:** `TestFirmasALaVez` (20 a la vez: una sola firma y una sola constancia) y `TestRetiroParcialFirmaYAnulacion` (la misma firma otra vez, 200; otra firma, 409).
**Estado:** arreglado.

### 2. El vendedor cobra y se corta internet a mitad
**Quién:** Marina, en el mostrador, un sábado de tormenta.
**Qué pasa:** toca **Cobrar** y se corta. ¿Quedó la venta? ¿Cobra dos veces si reintenta?
**Hoy:** con la PC elegida como caja, el cobro queda en la cola con número provisorio y se sube solo (caso 35). Cada venta lleva su clave: la misma clave veinte veces es una venta, también cuando la cola y el reintento llegan juntos.
**Pruebas:** `TestMismaClaveVeinteVecesEsUnaVenta`, `TestDescargaConcurrenteMismaClave`, `TestDescargaDeLaCola`.
**Estado:** bien.

### 3. El aserradero marca un paso del corte en la tablet sin wifi
**Quién:** Lucas, en la punta de la nave.
**Hoy:** sin señal, el aviso dice «No hay señal y no se guardó» y la cola queda como estaba (E-08). Si en realidad llegó y vuelve a tocar, el paso va con el estado que vio (`?desde=en-cola`): el segundo **Empezar** contesta «ya estaba en la máquina» y no lo da por terminado.
**Pruebas:** `TestAltaColaYFicha` (el mismo `desde` dos veces: 409 «ya estaba en la máquina»).
**Estado:** bien.

### 4. El panel abierto toda la noche
**Quién:** la dueña, que deja abierta la ficha de un producto a medio cargar y sigue a la mañana.
**Qué pasa:** la sesión dura 30 días y se renueva sola con el uso, así que a la mañana sigue valiendo. Pero si se cerró mientras tanto (cambió la contraseña, o cerró las otras sesiones desde Mi cuenta), **Guardar** llega a Go sin sesión.
**Hacía:** el aviso decía «Tenés que entrar para hacer esto.», sin decir que la sesión se había cerrado; quien entraba de nuevo en esa pestaña perdía lo cargado.
**Ahora:** «Se cerró la sesión. Entrá de nuevo en otra pestaña y volvé a tocar acá, sin recargar esta.» La cookie nueva sirve en la pestaña vieja y lo cargado sigue en pantalla (`lib/api/mensajes.ts`: `SESION_CERRADA`). El manual lo dice en «La pantalla no carga».
**Queda:** si la cookie misma venció en el navegador (30 días sin usar el panel), Next lleva al ingreso antes de llegar a Go y vuelve a la pantalla, pero sin lo cargado.
**Pruebas:** `tests/sin-senal.test.ts`.
**Estado:** arreglado.

### 5. El formulario largo que falla al guardar
**Quién:** quien carga un producto de veinte campos y le marca un precio mal tipeado.
**Hoy:** `sinReiniciar` (`components/admin/formulario.tsx`) manda el formulario sin vaciarlo, y el error se marca en su campo y su pestaña.
**Estado:** bien.

### 6. El mismo formulario largo, sin señal al guardar
**Quién:** la misma persona, con el wifi de la oficina caído.
**Hacía:** la acción de `useActionState` que no llega al servidor tiraba una excepción y la pantalla entera pasaba a «Algo salió mal»: se perdían el producto, el presupuesto o el corte.
**Ahora:** `accionConSenal` (`lib/sin-senal.ts`) devuelve el estado anterior con «No hay señal y no se guardó» y el formulario queda como estaba. Va en el producto, el presupuesto (nuevo y corregido), el corte nuevo y la factura manual. Un error de verdad o una redirección de Next siguen su camino.
**Pruebas:** `tests/sin-senal.test.ts`.
**Estado:** arreglado.

### 7. El pago a un proveedor con la señal que se corta
**Quién:** la administración, pagando a Maderas del Sur con retención de Ingresos Brutos.
**Qué pasa:** toca **Transferir**, se corta, la pantalla dice que no salió, vuelve a tocar.
**Hacía:** el botón se deshabilitaba mientras esperaba, pero un reintento después de un corte era otro pago, otro certificado de retención y otra baja de la deuda.
**Ahora:** el formulario lleva su clave (migración 01130, `supplier_payments.clave`). La misma clave devuelve el pago que ya se registró, con sus certificados: «Ese pago ya estaba registrado por $ …: no se pagó dos veces». Sin señal, el aviso dice «No hay señal y no sabemos si llegó. Volvé a tocar cuando vuelva: no se hace dos veces.»
**Pruebas:** `TestElMismoPagoCincoVecesEsUnPago` (cinco a la vez: un pago, un certificado, un movimiento; sin clave, como antes, dos).
**Estado:** arreglado.

### 8. El traslado entre sucursales desde el fondo del galpón
**Quién:** Rubén, mandando placas a Moldava.
**Hacía:** igual que el pago: el reintento era otro traslado y el origen bajaba dos veces.
**Ahora:** el diálogo lleva su clave (migración 01130, `stock_traslados.clave`). La misma clave devuelve el traslado que ya salió; con otro origen o destino, se rechaza. Sin señal, el aviso en vez de la pantalla de error.
**Pruebas:** `TestElMismoTrasladoCincoVecesEsUnTraslado`.
**Estado:** arreglado.

---

## B. Dos personas a la vez

### 9. Dos vendedores venden la última placa
**Quién:** Marina y Rubén, en dos cajas, con una sola placa libre (lo demás está apartado para un pedido).
**Hoy:** el mostrador vende a pedido a propósito (H218), así que las dos ventas pasan. Con el candado de la medida, una ve la placa y la otra sale con «Se vendió más de lo que hay: … faltan 1», para que alguien la pida.
**Pruebas:** `TestDosVendedoresYLaUltimaPlaca` (diez vueltas, dos a la vez: siempre avisa exactamente una).
**Estado:** bien.

### 10. Dos personas y el mismo precio
**Quién:** la dueña con la ficha del fenólico abierta a las diez ($ 84.500); a las diez y cuarto alguien sube la lista desde **Precios** a $ 92.000.
**Hacía:** a las diez y media la dueña cambia la descripción y guarda: la ficha mandaba el precio que mostraba al abrirse y el aumento volvía atrás sin que nadie se enterara. Al vendedor, que no cambia precios, el mismo guardado le decía «El precio de una medida que ya existe lo cambia administración».
**Ahora:** la ficha manda el precio que vio (`precioGeneralVisto`, `precioProfesionalVisto`), como ya hacía con el stock. El precio que no se tocó no se escribe; el que se tocó gana, y queda en el historial con el de antes.
**Pruebas:** `TestLaFichaNoPisaElPrecioQueCambioOtro`.
**Estado:** arreglado.

### 11. Dos personas y el mismo stock
**Hoy:** la ficha corrige el stock por diferencia contra lo que vio (auditoría del 30/10): una venta hecha mientras tanto no se pisa.
**Pruebas:** `TestLaFichaNoPisaElStockConUnValorViejo`.
**Estado:** bien.

### 12. Dos personas corrigen el mismo pedido
**Quién:** Marina sube la cantidad de 1 a 3; Rubén, con **Corregir** abierto desde antes, baja el precio.
**Hacía:** el diálogo manda todos los renglones con su cantidad: lo de Rubén volvía la cantidad a 1. Y una corrección que se volvía a mandar porque se cortó la señal sumaba otra vez los renglones nuevos.
**Ahora:** el diálogo manda lo que vio (`cantidadVista`, `precioVisto`, `renglonesVistos`). Si el pedido ya no es ese, Go contesta «Mientras corregías, PED-… cambió (o esta corrección ya se guardó). Cerrá, mirá cómo quedó y volvé a corregir», y la ficha se recarga. El manual lo dice en «¿Cómo cambio algo de un pedido?».
**Pruebas:** `TestDosCorreccionesDelMismoPedido` (en orden, el reintento y cuatro a la vez: pasa una).
**Estado:** arreglado.

### 13. Mercado Pago aprueba mientras alguien lo cobra a mano
**Quién:** un cliente paga el pedido en Mercado Pago mientras Marina se lo cobra en el mostrador.
**Hacía:** pasaban los dos. El aviso de Mercado Pago no miraba lo ya cobrado, y el cobro a mano calculaba el saldo en la misma consulta del `FOR UPDATE`: el que esperaba no veía el pago que acababa de entrar (9 de 10 dobles en la prueba).
**Ahora:** los dos bloquean el pedido y recién después cuentan. Si el recibo llegó primero, el pago queda en **A verificar** con «Se aprobó con el pedido PED-… ya cobrado de otra forma: devolvé el pago desde Mercado Pago», no sale el «tu pago se acreditó» y no se puede acreditar a mano. Si llegó primero Mercado Pago, el recibo dice «ya está cobrado». El aviso repetido de Mercado Pago ya era un solo cobro.
**Pruebas:** `TestMercadoPagoYElCobroAManoALaVez`, `TestAcreditarVeinteVecesUnRecibo`, `TestAvisoTardioDeUnPedidoVivo`.
**Estado:** arreglado.

### 14. Se cierra la caja mientras otra cobra en ella
**Hoy:** el cierre bloquea el turno y compara con la cifra que vio quien contaba; la venta en efectivo comparte el turno. O la venta entra y el cierre dice «Mientras contabas entraron $ …», o el cierre pasa y la venta no cae en el turno cerrado.
**Pruebas:** `TestCasoCierreMientrasOtraCobra` (en orden), `TestCierreYVentaEnEfectivoALaVez` (diez veces, a la vez), `TestElReciboNoEntraAUnTurnoQueSeCierra`.
**Estado:** bien.

### 15. Dos gastos en efectivo a la vez
**Quién:** dos personas anotan un flete desde el panel con el cajón justo.
**Hoy:** el gasto no deja el cajón por debajo del cambio fijo. La suma iba en la misma consulta del candado del turno (lo del caso 13); se pasó a candado primero y cuenta después.
**Pruebas:** `TestGastosALaVezNoBajanDelCambioFijo` (ocho a la vez: sale uno). Ya pasaba por HTTP antes del cambio, así que el cambio es preventivo.
**Estado:** arreglado (preventivo).

### 16. El cliente paga online un pedido que el vendedor acaba de cambiar
**Quién:** un cliente abre Mercado Pago con el pedido en $ 204.732; mientras paga, el vendedor lo corrige a $ 224.732.
**Hacía:** Mercado Pago cobra lo que se le pidió al abrir ($ 204.732) y el pedido quedaba **Pagado** con $ 20.000 sin cobrar. La corrección se frena con un cobro o un pago en revisión, pero no con un pago recién abierto (si lo frenara, un cliente que abrió Mercado Pago y se fue trabaría el pedido para siempre).
**Ahora:** el pago se acredita por lo que pagó, el pedido queda **Pendiente** y el historial dice «Cobro $ 204.732 · Mercado Pago · falta cobrar $ 20.000: el pedido cambió después de abrir el pago». Era así solo para las transferencias. El manual lo dice en «Mercado Pago avisa un pago tarde o dos veces».
**Pruebas:** `TestElPagoOnlineConElPrecioDeAntes`.
**Estado:** arreglado.

### 17. Dos pestañas del mismo usuario en el mostrador
**Quién:** Marina abre el mostrador en otra pestaña para mirar un precio sin perder la venta que tiene cargada.
**Hacía:** la venta a medio cargar se guardaba una por sucursal: la segunda pestaña arrancaba con la venta de la primera, con su misma clave, y cada una pisaba lo guardado de la otra.
**Ahora:** una por pestaña (`lib/mostrador/venta-en-curso.ts`). La pestaña viva late cada 20 segundos; al cerrarse suelta su venta, y la próxima que abre la adopta (como antes, si se cerró el navegador sin querer).
**Pruebas:** `tests/venta-en-curso.test.ts`.
**Estado:** arreglado.

### 18. Se anula un pedido mientras el depósito lo prepara
**Hoy:** avanzar y cancelar bloquean el pedido: gana uno, y la mercadería se libera una sola vez. Un pedido con remito no se cancela.
**Pruebas:** `TestAvanzarYCancelarALaVez`, `TestCancelarDosVecesLiberaUnaSola`, `TestNoSeCancelaUnPedidoConRemito`.
**Estado:** bien.

---

## C. Doble clic o doble envío

### 19. Los botones que mueven plata o stock
| Botón | Cómo se frena el segundo | Prueba | Estado |
|---|---|---|---|
| Cobrar en el mostrador | clave de la venta | `TestMismaClaveVeinteVecesEsUnaVenta` | bien |
| Cobrar la cuenta corriente | clave del diálogo | `TestElMismoCobroDiezVecesEsUnRecibo` | bien (prueba nueva) |
| Facturar un pedido | una factura por pedido | `TestFacturarPedidoUnaSolaVez` | bien |
| Factura manual | clave del formulario (01131) y huella (01160) | `TestLaMismaFacturaManualCincoVecesEsUna`, `TestLaMismaClaveConOtrosDatosNoDevuelveLaVieja` | **arreglado** |
| Pago a proveedor | clave del formulario (01130) | `TestElMismoPagoCincoVecesEsUnPago` | **arreglado** (caso 7) |
| Traslado de stock | clave del diálogo (01130) y huella (01160) | `TestElMismoTrasladoCincoVecesEsUnTraslado` | **arreglado** (caso 8) |
| Presupuesto, corte y producto nuevos | clave y huella del formulario (01161) | `TestElMismoPresupuestoCincoVecesEsUno`, `TestElMismoCorteCincoVecesEsUno`, `TestElMismoProductoCincoVecesEsUno` | **arreglado** (23/12) |
| Devolución | clave | `TestDevolucionConLaMismaClave`, `TestDosDevolucionesALaVez` | bien |
| Comprar en el sitio | el carrito, una vez | `TestConfirmarDosVecesElMismoCarrito` | bien |
| Retiro de caja, caja fuerte | clave del movimiento | `TestMovimientoDiferidoRepetible` | bien |

**La factura manual (arreglado):** la señal se cortaba después de que Go numeró la factura de contado; el segundo **Emitir** sacaba la siguiente, con otra deuda en la cuenta u otro recibo y otro ingreso a la caja. Una factura emitida solo se anula con nota de crédito. Ahora el formulario lleva su clave (migración 01131, `invoices.clave`) y la misma clave devuelve la que ya salió.

### 20. Mercado Pago avisa dos veces el mismo pago
**Hoy:** cada aviso se guarda una vez por evento, y la acreditación toma un candado por pago: veinte a la vez son un recibo. El aviso que llega tarde con el pedido cancelado queda en revisión (casos, 37).
**Pruebas:** `TestAcreditarVeinteVecesUnRecibo`, `TestAvisoTardioDeUnPedidoVivo`, `TestAvisoTardioDeUnPedidoCancelado`.
**Queda:** probarlo con Mercado Pago de verdad, que depende de que la clienta conecte su cuenta (**depende de un tercero**).
**Estado:** bien.

---

## La revisión del 23/12

Una revisión de solo lectura de lo de arriba encontró huecos. Lo que se arregló:

- **La clave no comparaba los datos.** La factura manual y el traslado devolvían lo que ya había salido aunque el reintento trajera otro receptor, otros renglones u otra caja. Ahora guardan la huella de lo que se mandó (migración 01160, `invoices.huella` y `stock_traslados.huella`, como `orders.huella_mostrador`): con otra huella dicen «Esa factura ya salió como … con otros datos. Revisala antes de hacer otra.» o «Ese traslado ya salió como TRA-… con otros datos». Pruebas: `TestLaMismaClaveConOtrosDatosNoDevuelveLaVieja`, `TestElMismoTrasladoCincoVecesEsUnTraslado`.
- **Las pantallas no sabían cuándo renovar la clave.** `conClave` (`lib/sin-senal.ts`) la deja igual sin señal (no se sabe si llegó) y saca otra si Go ya contestó y los datos cambiaron. El diálogo del traslado saca una nueva al abrirse, salvo que el último envío se haya quedado sin señal: antes quedaba trabado en «otros datos» hasta recargar. Pruebas: `tests/sin-senal.test.ts`.
- **Presupuesto, corte y producto nuevos (caso 6) decían «no se guardó» aunque pudo haber llegado:** un corte duplicado en la cola del taller. Ahora llevan clave y huella de punta a punta (migración 01161, `quotes`, `cutting_orders` y `products`), y sin señal dicen `SIN_SENAL_CON_CLAVE`. El código armado de una medida sin código sale de la clave, así el reintento manda el mismo. Pruebas: `TestElMismoPresupuestoCincoVecesEsUno`, `TestElMismoCorteCincoVecesEsUno`, `TestElMismoProductoCincoVecesEsUno`.
- **La transferencia «ya cobrada» (caso 13)** decía «devolvele la plata al cliente» cuando casi siempre es la misma transferencia que el vendedor ya cobró con un recibo. Ahora nombra el recibo y pide fijarse primero. Prueba: `TestLaTransferenciaYaCobradaNombraElRecibo`.
- **La pestaña duplicada (caso 17).** «Duplicar pestaña» copia el sessionStorage y las dos compartían la venta. La copia arranca como navegación del historial (`back_forward`): ahí la pestaña saca número nuevo. La original sigue latiendo, así que la copia arranca vacía; la misma pestaña que vuelve con «Atrás» soltó la suya al irse y la adopta. **Queda:** un navegador que no marque la copia como `back_forward` (Chrome y Edge sí; Safari y Firefox sin probar). Ahí lo sigue frenando la huella del cobro. Pruebas: `tests/venta-en-curso.test.ts`.

Además, fuera de estos casos: el enlace de firma vencido daba 200 con «no encontrado» detrás del Suspense (la existencia no miraba `firmado_at`); la búsqueda de pedidos cortaba en 300 sin avisar; el respaldo por hora podía dejar el de ayer con el nombre de hoy (ahora `por-hora/AAAA-MM-DD-HH.dump` y despierta en punto), y el estado de ARCA pedía ticket y puntos de venta cada vez que se abría la pantalla.

## La revisión del 27/12

El 26/12 la fila de `orders` pasó de `FOR UPDATE` a `FOR NO KEY UPDATE` (para que `faltantes.Reponer` no se trabe). Eso deja de frenar la clave foránea de un hijo del pedido, y había caminos que cobraban sin tomar el pedido y dependían de ese freno de rebote:

- **El cobro a cuenta atado a un pedido** (`CobrarAClienteEn` con pedido) leía el pedido sin candado y no miraba lo cobrado: con el cobro desde el pedido salían dos recibos por el total; con Mercado Pago, el pago aprobado y el recibo. Ahora toma el pedido, lee en otra consulta y no cobra lo ya cobrado ni más de lo que falta. `EmitirRecibo` toma el pedido siempre que el cobro lleva uno. Prueba: `TestElCobroACuentaDelPedidoALaVez` (también la transferencia conciliada más el resto a cuenta, que queda pagado).
- **La factura de un pedido cobrada desde Facturación** leía el saldo antes de la transacción: con el cobro del pedido, o la misma factura dos veces a la vez, dos recibos (8 de 8). Ahora toma el pedido y la factura y relee. Prueba: `TestLaFacturaYElPedidoCobradosALaVez`.
- **El comprobante del portal** no tomaba el pedido: con el de WhatsApp a la vez, dos transferencias en revisión. Ahora lo toma, ve la otra y va por lo que falta. Prueba: `TestDosComprobantesDelMismoPedidoALaVez`.
- Los demás hijos que mueven plata o stock ya toman el pedido antes (el recibo del pedido, Mercado Pago, el comprobante de WhatsApp, la devolución, la factura, el remito, la caja, la anulación). El pago «iniciado» de Mercado Pago no es plata: la toma `Acreditar`. Historial, reseñas, paradas y solicitudes no mueven plata.
- **Los reintentos** de `EnTransaccion` arrancan de cero también en el alta del producto (el id del primer intento rompía el reintento con 23503, `TestElAltaDeUnProductoSobreviveAlReintento`), el ajuste por conteo, el traslado recibido y el faltante.

## La revisión del 28/12

Que el freno del 27/12 no trabe lo legítimo:

- **Lo de más.** El diálogo ofrecía «Dejar $ X a favor» desde un pedido y el pedido lo rechazaba siempre (desde T3; desde el 27/12, también el cobro de la cuenta atado a un pedido). Ahora un solo tope (`topeDelCobro`): el pedido **a cuenta corriente** con cliente cobra de más, y lo de más queda a favor o paga una deuda vieja; el **de contado** lo sigue frenando (su recibo no toca la cuenta: lo de más no quedaría en ningún lado), con qué hacer, y el diálogo no lo ofrece. Prueba: `TestElClienteQuePagaDeMas`.
- **El comprobante del portal** va por lo que falta; una transferencia rechazada antes no lo frena. Prueba: en `TestDosComprobantesDelMismoPedidoALaVez`.
- **El corte de un pedido que se cancela a la vez** quedaba en la cola: el alta ahora toma el pedido. Prueba: `TestElCorteDeUnPedidoQueSeCancela`.

## Lo que quedó abierto el 28/12, cerrado con «lo de más queda a favor»

- **El cheque por más de lo que falta de un pedido de contado.** El cheque es uno solo y el pedido rechazaba lo de más: no había forma de cobrarlo. Ahora, con cliente y con lo que no se parte (cheque, e-Cheq, transferencia, depósito), el recibo es uno, por el cheque entero, y lo de más va a la cuenta como saldo a favor con un movimiento atado al recibo (`Cobro.AFavor`). Un recibo y no dos porque el cheque es uno: un recibo por cheque en la cartera, en el reparto y en el rechazo. Anular el recibo revierte el movimiento y no el total (la cuenta queda en cero y el pedido vuelve a deber); el rechazo del banco carga el cheque entero y la cuenta queda debiendo lo que faltaba del pedido. Sin cliente: «El cheque es por $ X más que lo que falta y el pedido no tiene cliente: lo de más no quedaría en ningún lado. Cobrá lo que falta con otro medio.». El efectivo de más sigue siendo vuelto y la tarjeta se pasa por lo que falta. Pruebas: `TestElChequeDeMasDeUnPedidoDeContado`, `TestElClienteQuePagaDeMas`.
- **La transferencia del portal por más de lo que falta.** Iba siempre por lo que faltaba, y lo de más no quedaba en ningún lado; la de WhatsApp no se podía cargar. Ahora el cliente dice cuánto transfirió (por defecto, lo que falta) y al acreditarla el pago del pedido queda por lo que falta: lo de más, a favor con un recibo aparte (el pago del pedido no lleva recibo y el cierre lo cuenta solo; el recibo cuenta lo de más), o, sin cliente, la conciliación avisa «devolvele $ X». Lo mismo si mientras esperaba se cobró otra parte del pedido, que antes lo dejaba cobrado de más. Prueba: `TestLaTransferenciaDeMasDeUnPedido`.
- **Cancelar un pedido con su corte en la cola.** `Cancelar` no miraba los cortes y el taller cortaba la placa de un pedido cancelado. Ahora el corte en la cola se anula con el pedido («Se canceló el pedido PED-…»; la placa es un renglón del pedido y su reserva se libera con él; el taller lo ve en vivo), y uno en la máquina, terminado o retirado frena la cancelación. A la vez con el taller que lo empieza gana uno: el corte se toma con `FOR UPDATE`. Pruebas: `TestCancelarUnPedidoConSuCorte`, `TestElCorteDeUnPedidoQueSeCancela`.

## La revisión del 29/12: lo de más, en los números

Una revisión de solo lectura de lo de arriba encontró que la plata quedaba bien en la cuenta del cliente pero no en el archivo del estudio, y dos caminos que trababan:

- **Lo de más de un pedido iba al circuito B** (alto). El reparto solo pasaba a Anticipos el saldo a favor bancarizado de los recibos sin pedido (`SaldoAFavorBancarizado`, M4-094): el cheque de $ 150.000 de un pedido de contado de $ 100.000 quedaba Anticipo 100.000 y B 50.000, y la venta con factura que después pagaba ese saldo quedaba abierta en Deudores. Igual en el pedido a cuenta corriente cobrado de más. Ahora el recibo guarda lo que dejó a favor (`receipts.a_favor`, migración 01280) y el reparto pasa lo de más bancarizado a Anticipos **sin destino** (`receipts.reparto_libre`, `LoQueQuedaAFavor`): la seña sigue siendo del pedido (y vuelve al B si se entrega sin factura) y lo de más espera la próxima factura del cliente. El tope de la devolución por afuera ya no cuenta lo de más, que está en la cuenta. Pruebas: `TestLoDeMasDelChequeDeUnPedidoDeContadoEsSaldoAFavor`, `TestLoDeMasDeUnPedidoACuentaEsSaldoAFavor`.
- **El recibo aparte de la transferencia de más era seña del pedido**, y la factura con CAE del pedido se cancelaba dos veces (la seña y el pago): Deudores en negativo. Ahora el recibo va marcado como saldo a favor sin destino (`Cobro.DejaAFavor`), y el motor cuenta el cobro sin recibo de una factura antes de aplicarle anticipos del mismo instante (`orden`). Prueba: `TestLoDeMasDeLaTransferenciaNoEsSenaDelPedido`.
- **La transferencia que llega con el pedido ya cobrado entero** quedaba en revisión con «devolvele» mientras el panel decía que le dejaba saldo a favor. Con cliente queda entera a favor (el pago en cero y un recibo por el total); sin cliente sigue «devolvele». El panel pregunta antes si es la misma transferencia con la que se cobró. Prueba: la misma.
- **El cheque rechazado de un recibo de pedido** seguía contando como plata del banco en el tope de la devolución. Ahora sale de «por afuera» y vuelve a la cuenta lo que cargó la nota de débito, menos lo de más. Prueba: `TestElChequeRechazadoDeUnReciboNoSeDevuelvePorAfuera`.
- **Cancelar y el pedido aparte del corte.** Cancelar el pedido del corte lo anulaba sin mirar el pedido aparte que lo cobra; ahora frena («primero cancelá PED-…»). Cancelar el aparte deja lo del corte otra vez sin cobrar. Prueba: `TestElCorteQueSeCobraEnUnPedidoAparte`.
- **El pedido con el corte terminado no se cancelaba por ningún camino** y la reserva quedaba para siempre. Ahora, confirmado en el diálogo, el corte se cierra: cada pieza queda como retazo y la placa de la casa sale del stock. Con el corte en la máquina, el mensaje dice volverlo a la cola. Prueba: `TestCancelarUnPedidoConSuCorte`.
- **El recibo, su PDF y el correo** dicen lo aplicado al pedido y lo que quedó a favor; el reintento ya no pierde el «Le quedan…». Pruebas: `TestElReciboDiceLoAplicadoYLoAFavor`, `TestElCorreoDelReciboDiceLoAplicadoYLoAFavor`, `TestElChequeDeMasDeUnPedidoDeContado`.

## La revisión de seguridad del 29/12: cuánto entró

- **El cliente elegía el monto sin tope** y el panel solo aceptaba o rechazaba: transfería $ 100.000, escribía 1.000.000 y, aprobada, le quedaban $ 900.000 a favor (un error de tipeo daba lo mismo). Ahora quien concilia pone **Lo que entró al banco** (precargado con lo informado) y Go acredita eso (`ConciliarPor`); lo de más se calcula con lo que entró, y si entró menos de lo que falta, el pedido queda debiendo el resto («PED-… queda debiendo $ X.»). Lo informado desde el portal tiene tope (`TopeDeLoInformado`: el doble de lo que falta o lo que falta más $ 500.000, lo que sea menor): pasado, «Si transferiste más de $ X, avisanos por WhatsApp y lo cargamos nosotros.» (texto editable `pago.tope`). Lo que carga la casa (WhatsApp, la conciliación) tiene techo (`TechoDeLoQueCargaLaCasa`) y frena NaN e infinito, que pasaban y rompían el insert; 1e10 daba 500. Pruebas: `TestElTopeDeLoQueInformaElCliente`, `TestLaConciliacionAcreditaLoQueEntroAlBanco`.
- **El depósito informaba transferencias** por el portal (entra a Pedidos): el personal que informa es el que cobra (`roles.ManejanPlata`). Prueba: `TestElDepositoNoInformaTransferencias`.
- **`?texto=` en la dirección de la bandeja** dejaba escrito un mensaje en la charla: el borrador de «Avisarle por WhatsApp» va por sessionStorage, por charla y una sola lectura (`lib/whatsapp/borrador.ts`). Prueba: `tests/revision-seguridad-29-12.test.ts`.

## En una línea

| # | Caso | Estado | Qué |
|---|---|---|---|
| 1 | La firma sin señal que se vuelve a mandar | arreglado | El mismo trazo es el reintento: queda firmado. |
| 2 | Cobro con internet cortado a mitad | bien | Cola con clave; una venta. |
| 3 | El paso del corte sin wifi | bien | Aviso y `desde`. |
| 4 | El panel abierto toda la noche | arreglado | «Se cerró la sesión. Entrá en otra pestaña…». |
| 5 | El formulario largo que falla | bien | No se vacía. |
| 6 | El formulario largo sin señal | arreglado | Aviso y campos intactos. |
| 7 | Pago a proveedor y la señal | arreglado | Clave: no paga dos veces. |
| 8 | Traslado y la señal | arreglado | Clave: el origen baja una vez. |
| 9 | La última placa, dos vendedores | bien | Una avisa «vendido de más». |
| 10 | El mismo precio, dos personas | arreglado | Lo no tocado no pisa. |
| 11 | El mismo stock, dos personas | bien | Por diferencia. |
| 12 | El mismo pedido, dos correcciones | arreglado | «Mientras corregías…». |
| 13 | Mercado Pago y el cobro a mano | arreglado | Gana uno; el otro a revisión o rechazado. |
| 14 | Cerrar la caja mientras otra cobra | bien | «Mientras contabas…». |
| 15 | Dos gastos en efectivo | arreglado (preventivo) | Candado y después la cuenta. |
| 16 | Paga el precio de antes | arreglado | Pendiente con «falta cobrar». |
| 17 | Dos pestañas del mostrador | arreglado | Una venta por pestaña. |
| 18 | Anular mientras se prepara | bien | Gana uno. |
| 19 | Doble envío en los botones de plata y stock | arreglado (factura manual) / bien | Tabla de arriba. |
| 20 | Mercado Pago avisa dos veces | bien (falta Mercado Pago real: tercero) | Un cobro. |

## Lo que no se vio en un navegador

Los cambios de pantalla (la clave y el aviso sin señal en el pago a proveedor, el traslado y la factura manual; el aviso sin señal en producto, presupuesto y corte; lo visto en **Corregir**; la venta por pestaña del mostrador) se revisaron con `tsc`, eslint, vitest y las pruebas de Go contra la base. No se abrieron en un teléfono porque en esta pasada no se levantó `next dev`. El corte de señal en el momento justo (después de que Go guardó y antes de que llegue la respuesta) se probó mandando la misma clave varias veces, no cortando el wifi de verdad.
