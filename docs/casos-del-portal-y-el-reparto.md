# 25 casos del cliente con cuenta y del reparto

Los casos del cliente que entra al sitio ya se cubrieron (`casos-del-cliente-web.md`), igual que la hoja de ruta (segunda tanda, 27), la firma sin señal (E-14 y E-15), el cambio de dirección o la cancelación desde el seguimiento (segunda tanda, 30) y el día del reparto en el seguimiento (cliente web, 15). Esto sigue después: el carpintero o la arquitecta con lista propia y cuenta corriente, el particular que compró una vez, y lo que pasa con el pedido arriba del camión.

Cada caso dice quién es, qué pasa, qué hacía el sistema (leído en el código y probado) y en qué quedó: **bien**, **arreglado en esta tanda** o **depende de un tercero**. Lo nuevo se ve a 375 px, en claro y en oscuro, con botones de 44 px o más. Los textos nuevos del sitio se editan en **Textos y fotos del sitio**.

El portal lo usan clientes de afuera. Cada lectura nueva filtra por la ficha de la sesión o por el token del enlace, nunca por un id del navegador, y a quien no le toca se le contesta 404.

---

## A. Entrar y la cuenta

### 1. Abre el link mágico y el correo ya lo había abierto
**Quién:** una arquitecta que pide «mandame un link» desde el celular. Su correo del estudio pasa los enlaces por un antivirus antes de mostrarlos.
**Qué pasa:** el antivirus abre el enlace antes que ella. Si abrirlo gastara el link, a ella le llegaría uno ya usado.
**Hoy:** abrir `/entrar/<token>` no gasta nada: se entra con el botón **Entrar** (`app/(auth)/entrar/[token]`). El token se guarda con hash, es de un solo uso y vence a los 15 minutos. Si venció, la pantalla dice **Pedir un link nuevo** (cliente web, 9).
**Estado:** bien.

### 2. Acepta un presupuesto vencido desde una pestaña vieja
**Quién:** un carpintero que dejó abierto el presupuesto de hace un mes y lo acepta hoy.
**Qué pasa:** acepta los precios de un mes atrás.
**Hoy:** la ficha del presupuesto escondía **Aceptar** cuando la validez había vencido. Pero el inicio de Mi cuenta lo seguía contando «a responder», con su botón, y Go lo aceptaba igual. El presupuesto pasa a «vencido» recién 30 días después de la fecha de validez.
**Arreglo:** Go no acepta un presupuesto vencido. La fecha es la del día argentino, igual que la pantalla, y el que vence hoy todavía vale. El cliente lee «Este presupuesto ya venció. Escribinos y lo actualizamos con los precios de hoy». Rechazarlo sí se puede, porque dice por qué se cayó. El resumen, la lista y la ficha ya no lo cuentan «a responder». Prueba: `TestPresupuestoVencidoNoSeAcepta`.
**Estado:** arreglado en esta tanda.

### 3. Quiere pagar solo una parte de lo que debe
**Quién:** una constructora con cuenta corriente que cobró una obra y paga un pedido, no todo.
**Hoy:** en **Cuenta corriente** paga por transferencia, depósito o cheques, y el importe se edita (propone lo que debe menos lo que está en revisión). El pago se imputa a la deuda más vieja, y cada pedido dice cuánto le falta (`TestImputarALaDeudaMasVieja`). No se paga online porque así lo pidió la clienta (30/9).
**Estado:** bien.

### 4. La lista de precios en PDF que bajó hace un mes
**Quién:** un carpintero que cotiza con el PDF guardado en el teléfono.
**Hoy:** el PDF se arma al bajarlo, con su lista, y nunca queda en caché (`no-store`). Arriba dice «Vigente al <fecha>» (`internal/pdf/lista.go`), así que el viejo muestra su fecha. El precio del sitio sale de la misma función (`Vigente`).
**Estado:** bien.

### 5. Tiene dos obras y no sabe qué pedido es de cuál
**Quién:** un arquitecto con pedidos para la obra de Alem y para la de Colón.
**Hoy:** en **Pedidos**, cada tarjeta decía «Envío» y nada más. Para saber a dónde iba cada pedido había que abrirlos uno por uno.
**Arreglo:** cada pedido con envío dice a qué dirección va, en la tarjeta grande y en la chica. Con envíos a más de una dirección, arriba aparecen botones para filtrar por dirección («Todas las direcciones», «Obra Alem 1234»…), y el encabezado suma solo esa obra. Go manda `direccionEntrega` en la lista, solo de los pedidos del cliente de la sesión. Prueba: `TestMisPedidosDicenADondeVan`.
**Estado:** arreglado en esta tanda.

### 6. Su empleado le pide acceso a la cuenta
**Quién:** el dueño de una carpintería cuyo empleado retira y quiere seguir los pedidos.
**Antes:** había una cuenta web por ficha. Darle la clave al empleado le mostraba la cuenta corriente, los precios y los datos fiscales; la salida era el enlace de **Compartir el seguimiento** de cada pedido.
**Hoy:** una cuenta de cliente tiene personas con acceso (migración 01040). En **Mi cuenta → Personas con acceso** el titular invita por correo (el celular queda para avisarle por WhatsApp desde su teléfono) y elige con cuatro interruptores qué puede hacer cada una: **Ver precios** (de la lista de la cuenta; sin esto ve los del público), **Hacer pedidos y presupuestos** (implica ver precios), **Ver la cuenta y las facturas** y **Pagar** (implica ver la cuenta). Por defecto: precios y pedidos, sin la plata. Los pedidos los ven todas. Al empleado le llega un link mágico de 7 días **solo a su correo** (el titular nunca lo ve: con él se entra como esa persona); si no tenía usuario se le crea uno sin clave y sin ficha propia.
- **Todo en Go** (`backend/internal/auth/cuenta.go`): cada lectura del portal resuelve «la cuenta para la que actúa la sesión» contra la base en cada pedido, con su permiso. Sin el permiso, Go no manda el dato (el saldo, la deuda de un pedido, el límite, las facturas, el pago): no es solo esconder botones. Los datos fiscales, **Mis datos**, el pedido de borrar datos y las personas son solo del titular.
- **Quien ya es cliente con su propia cuenta** se suma sin mezclar: una persona puede estar en varias cuentas, ve la suya por defecto y elige la otra con **Cambiar de cuenta** (queda en su sesión, `session.cuenta_id`). Lo que pide ahí es de esa cuenta.
- **Sacar el acceso** (el titular, o la dueña desde la ficha del cliente en el panel) borra la fila y cierra las sesiones que miraban esa cuenta: deja de ver la cuenta en el momento, aunque tuviera la página abierta. Si no le queda otra cuenta, se cierran todas sus sesiones y su link sin usar.
- **Quién lo hizo:** pedidos, presupuestos y pagos guardan a la persona (`persona_user_id`), y el presupuesto, quién lo respondió. Se lee «Pedido por Juan» en Mi cuenta, en la ficha del pedido y del presupuesto del panel y en la lista de la ficha del cliente. Invitar, cambiar permisos y sacar el acceso quedan en la bitácora del cliente.
- Topes: 20 personas por cuenta y 10 invitaciones por día (cada una manda un correo).
**Estado:** arreglado en esta tanda. Pruebas en Go (`backend/internal/portal/personas_test.go`): el empleado sin «ver la cuenta» no recibe la deuda por la API, el dado de baja pierde el acceso y la sesión, no ve otra cuenta, y quien ya era cliente elige sin mezclar.

### 7. Cambia el CUIT o la razón social
**Quién:** un monotributista que pasa a responsable inscripto y arma una SRL.
**Hoy:** si nunca facturó, lo cambia en **Mis datos**. El CUIT se valida con el dígito verificador y el cambio queda en la bitácora. Si ya facturó o mueve cuenta corriente, lo fiscal lo cambia la casa, porque decide si la factura sale A o B. El botón abre WhatsApp con «Quiero cambiar mis datos para facturar» (`TestMisDatosFiscales`).
**Estado:** bien.

### 8. Se anotó a un evento y no va a poder ir
**Quién:** una carpintera anotada a un taller con cupo, y otra que espera un lugar.
**Hoy:** el correo de confirmación y la ficha decían «Si no vas a poder venir, avisanos», pero no había dónde avisar. El lugar seguía ocupado hasta que alguien leyera el correo.
**Arreglo:** si se anotó con su cuenta, la ficha del evento tiene **No voy a poder ir**. Se toca dos veces para no liberarlo sin querer, y el lugar queda libre en el acto. Usa el mismo candado que la inscripción, así el lugar liberado no se cuenta a mitad de otra. No se puede si el evento ya empezó ni si lo pagó: la devolución la hace una persona («Ya pagaste la inscripción: escribinos y vemos la devolución»). Otra cuenta no puede cancelar la suya. Los textos se editan. Prueba: `TestNoVoyLiberaElLugar`.
**Estado:** arreglado en esta tanda.

### 9. Pide que borren sus datos (Ley 25.326)
**Quién:** un particular que compró una vez y no quiere figurar más.
**Hoy:** el panel ya sabía anonimizar una ficha (casos de la dueña, 20). El cliente no tenía dónde pedirlo: escribía por WhatsApp y el pedido se perdía entre los presupuestos.
**Arreglo:** en **Mis datos**, **Pedir que borren mis datos**, con dos toques. Queda la fecha en la ficha (columna `borrar_datos_pedido_at`, migración 01020) y en la bitácora, y le llega un aviso al panel. Pedirlo de nuevo no cambia la fecha. El cliente lee que se borran en cinco días hábiles y que las facturas se guardan por ley. En el panel, la ficha lo dice arriba con la fecha, y el administrador lo hace con **Borrar datos personales**, que exige la cuenta en cero y nada en curso. El manual (`borrar-datos-de-un-cliente`) se actualizó. Prueba: `TestPedirBorrarMisDatos`.
**Estado:** arreglado en esta tanda.

### 10. Compró sin cuenta y después se registra
**Quién:** un particular que compró por la web como invitado y a la semana crea su cuenta.
**Hoy:** al confirmar el correo, los pedidos hechos con ese correo pasan a su cuenta (`pedidos/unir_correo.go`). La pantalla lo dice: «si hiciste pedidos sin cuenta con ese correo, pasan a tu cuenta». Si la ficha ya existía en el mostrador, el local se la vincula (`TestFichaVinculadaDespues`).
**Estado:** bien.

### 11. El contador le pide las facturas de noviembre
**Quién:** una constructora cuyo contador pide los comprobantes del mes.
**Hoy:** **Comprobantes** tenía cada factura con su PDF, pero en una sola lista de todos los meses, con el total de siempre.
**Arreglo:** los comprobantes van agrupados por mes («Noviembre 2026 · 12 comprobantes · $ …»), según el día argentino. Lo facturado de cada mes descuenta las notas de crédito y deja afuera las anuladas, con la misma regla que el total. Prueba: `tests/comprobantes-por-mes.test.ts`.
**Estado:** arreglado en esta tanda.

### 12. Prueba con el número de pedido de otro
**Quién:** alguien que cambia `PED-0042` por `PED-0043` en la dirección.
**Hoy:** el detalle de Mi cuenta busca por número y dueño juntos. El seguimiento público exige el token del enlace o la sesión del dueño. Los PDF de factura, remito, recibo y resumen contestan 404 a quien no es dueño, para no confirmar que existen (`TestSeguimientoDelPedido`, `TestMiCuenta`). Lo nuevo de esta tanda sigue la misma regla: la dirección y las paradas antes salen solo del pedido que se puede ver, borrar datos y «No voy» usan la ficha o el usuario de la sesión, y «No se entregó» pide el rol del reparto.
**Estado:** bien.

## B. El reparto

### 13. ¿Ya salió el camión?
**Quién:** una clienta que espera en la obra.
**Hoy:** al despachar el pedido le sale el aviso «Tu pedido está en camino» una sola vez (`notificaciones/pedidos.go`). El seguimiento dice el día del reparto.
**Estado:** bien.

### 14. «¿A qué hora llega?»
**Quién:** un carpintero que tiene que estar en la obra para recibir.
**Hoy:** el seguimiento decía el día del viaje, pero no cuánto faltaba.
**Arreglo:** con el pedido en camino, el seguimiento dice «El camión tiene 2 paradas antes de la tuya» o «Sos la próxima parada del camión». Cuenta las paradas anteriores del mismo viaje que todavía no se entregaron. La hora no se promete, porque el tránsito y la descarga no se saben. Fuera de un viaje o ya entregado, no dice nada. Los dos textos se editan. Prueba: `TestSeguimientoDiceElDiaDelReparto`.
**Estado:** arreglado en esta tanda.

### 15. No había nadie en la casa
**Quién:** Walter, el chofer, en una casa de Batán con el portón cerrado.
**Hoy:** la gira no tenía cómo decirlo. El remito quedaba en la calle, el pedido «en camino» para siempre y el viaje lo retenía (un pedido va en un solo viaje), así que no se podía sumar al de mañana. Había que entrar al pedido, anular el remito y editar el viaje.
**Arreglo:** cada parada tiene **No se entregó**, con los motivos en botones grandes («No había nadie», «La dirección estaba mal», «No llegamos a tiempo») u otro escrito. Anula el remito del camión que nadie firmó: la mercadería vuelve al depósito, apartada para el cliente, y el pedido vuelve a como estaba antes de salir. El pedido sale del viaje, y su historial dice «No se entregó en el viaje del 22/12: No había nadie». Sin señal, el aviso lo dice y no se pierde nada. Prueba: `TestLoQueVuelveEnElCamion`.
**Estado:** arreglado en esta tanda.

### 16. El camión se rompe a mitad del recorrido
**Quién:** Walter, con el camión parado y cuatro paradas por delante.
**Hoy:** había que repetir lo del caso 15 en cada pedido.
**Arreglo:** arriba de la gira, **Volver con lo que falta** hace lo mismo con todas las paradas sin entregar y no toca las entregadas. Queda en la bitácora del viaje. El manual tiene la página nueva «¿Qué hago si el camión vuelve con un pedido?». Prueba: `TestLoQueVuelveEnElCamion`.
**Estado:** arreglado en esta tanda.

### 17. Faltó una placa en el camión
**Quién:** el chofer descarga y ve que el remito dice 10 placas y en el camión había 9.
**Hoy:** desde el pedido, en el teléfono, se anula el remito sin firmar y se prepara uno con lo que bajó. Al firmarlo, el pedido vuelve a «listo» con «falta llevar el resto», y lo que falta sale en el próximo viaje (`TestEnvioEnDosViajes`, `TestAnularElRemitoDelCamion`). El depósito tiene permiso para las dos cosas.
**Estado:** bien.

### 18. El cliente rechaza una placa rota
**Quién:** una arquitecta que no recibe un fenólico con la esquina partida.
**Hoy:** es el mismo camino del caso 17: el remito nuevo lleva solo lo que recibió y la placa rota vuelve al depósito. La rotura se anota como merma (quinta tanda, 95), y la reposición sale en otro viaje.
**Estado:** bien.

### 19. Cambia la dirección a último momento
**Quién:** un cliente que, la mañana del reparto, pide desde el seguimiento que lo lleven a la otra obra.
**Hoy:** el pedido del cliente le llegaba a la ficha del pedido y al Inicio, pero no a la gira. El chofer salía con la dirección vieja.
**Arreglo:** en la gira, la parada muestra un cartel naranja: «El cliente pidió llevarlo a Colón 50» o «El cliente pidió cancelarlo», que lleva al pedido para resolverlo. Al aplicar la dirección, la gira y **Cómo llegar** usan la nueva. Si el pedido ya salió, el cliente no puede pedirlo desde el enlace y escribe por WhatsApp.
**Estado:** arreglado en esta tanda.

### 20. Dos pedidos a la misma dirección
**Quién:** un carpintero con dos pedidos para la misma obra, o dos vecinos del mismo edificio.
**Hoy:** eran dos paradas sueltas. El chofer descargaba una, seguía viaje y volvía.
**Arreglo:** la segunda dice «Misma dirección que la parada 1». La comparación ignora mayúsculas, tildes, puntos y espacios. Prueba: `tests/misma-direccion.test.ts`.
**Estado:** arreglado en esta tanda.

### 21. Firma alguien que no se identifica
**Quién:** el portero de un edificio que recibe por el dueño.
**Hoy:** en un envío, la firma pide el nombre de quien recibe y guarda la firma, la hora y desde dónde se firmó. El DNI es opcional. En un retiro, el DNI es obligatorio a propósito (E-16). El remito firmado le llega al cliente por correo.
**Estado:** bien.

### 22. El chofer abre la gira sin señal
**Quién:** Walter, en un barrio sin cobertura.
**Hoy:** la gira carga con señal. Para la ruta está **Imprimir la hoja de ruta**, con lo que lleva cada parada, el QR del recorrido y lugar para firmar en papel. Lo que se toca en la gira sin señal avisa y no se pierde (E-14 y E-15), y eso incluye **No se entregó**.
**Estado:** bien.

### 23. «A mí no me llegó»
**Quién:** un cliente que dice que no recibió, con el pedido entregado.
**Hoy:** el remito firmado guarda la firma, el nombre de quien recibió, la hora y la IP. El PDF lo baja el personal, y el cliente lo ve en su pedido. La constancia ya le había llegado por correo.
**Estado:** bien.

### 24. ¿Cuánto le pago al chofer?
**Quién:** una clienta que paga contra entrega.
**Hoy:** el seguimiento dice lo que falta pagar, con la misma regla que «Me deben». La gira le dice al chofer «Cobrar $ 85.000 en efectivo» (E-20).
**Estado:** bien.

### 25. Pagó el evento y no va
**Quién:** un profesional que pagó la inscripción a un curso por Mercado Pago y no puede ir.
**Hoy:** **No voy a poder ir** no suelta una inscripción pagada (caso 8): le dice que escriba, y la devolución la hace una persona desde Mercado Pago. Para que el sitio cobre y devuelva con la cuenta real de la maderera, la clienta tiene que tocar **Conectar** en la app de Mercado Pago (30/11).
**Estado:** depende de un tercero (la conexión de Mercado Pago de la clienta).

---

## Estado

| # | Caso | Estado | Qué se hizo |
|---|------|--------|-------------|
| 1 | Link mágico abierto por el antivirus | bien | Abrir no gasta; se entra con el botón. |
| 2 | Presupuesto vencido aceptado | arreglado | Go no lo acepta y no lo cuenta «a responder». Prueba en Go. |
| 3 | Pagar una parte de la deuda | bien | Importe editable; se imputa a lo más viejo. |
| 4 | Lista en PDF vieja | bien | «Vigente al …», armada en el momento. |
| 5 | Dos obras | arreglado | Dirección en cada pedido y filtro por obra. Prueba en Go. |
| 6 | El empleado pide acceso | arreglado | Personas con acceso por cuenta, con permisos en Go, «Pedido por» y baja desde el panel (01040). Prueba en Go. |
| 7 | Cambia CUIT o razón social | bien | Sin facturar, él; con facturas, la casa por WhatsApp. |
| 8 | Anotado a un evento y no va | arreglado | **No voy a poder ir**, con candado; lo pagado no. Prueba en Go. |
| 9 | Borrar sus datos | arreglado | Pedido desde Mis datos, fecha en la ficha (01020). Prueba en Go. |
| 10 | Compró sin cuenta | bien | Los pedidos con su correo pasan a la cuenta. |
| 11 | Facturas del mes para el contador | arreglado | Comprobantes por mes con lo facturado. Prueba en vitest. |
| 12 | Número de pedido ajeno | bien | Número y dueño juntos; token; 404. |
| 13 | ¿Ya salió el camión? | bien | Aviso «en camino». |
| 14 | ¿A qué hora llega? | arreglado | «El camión tiene N paradas antes de la tuya». Prueba en Go. |
| 15 | No había nadie | arreglado | **No se entregó**: remito anulado, mercadería apartada, fuera del viaje. Prueba en Go. |
| 16 | El camión se rompe | arreglado | **Volver con lo que falta**. Prueba en Go. |
| 17 | Faltó una placa | bien | Anular y rehacer el remito con lo que bajó. |
| 18 | Rechaza una placa rota | bien | Igual que 17, y la merma. |
| 19 | Cambia la dirección a último momento | arreglado | Cartel en la parada de la gira. |
| 20 | Dos pedidos a la misma dirección | arreglado | «Misma dirección que la parada N». Prueba en vitest. |
| 21 | Firma sin identificarse | bien | Nombre en el envío; DNI en el retiro. |
| 22 | La gira sin señal | bien | Hoja de ruta impresa; lo tocado no se pierde. |
| 23 | «No me llegó» | bien | Firma, nombre, hora e IP en el remito. |
| 24 | ¿Cuánto le pago al chofer? | bien | Lo que falta, en el seguimiento y en la gira. |
| 25 | Devolver lo pagado de un evento | depende de un tercero | La conexión de Mercado Pago de la clienta. |

## Lo que no se vio en un navegador

Las pantallas nuevas (la gira con **No se entregó**, **Volver con lo que falta** y los carteles; **No voy a poder ir**; **Pedir que borren mis datos**; los pedidos por dirección y los comprobantes por mes) se revisaron en el código, con `tsc`, eslint y las pruebas de Go y de vitest. Siguen las clases de las pantallas vecinas (botones de 44 px o más, colores por variables para claro y oscuro). No se abrieron en un teléfono porque en esta tanda no se levantó `next dev`.

**Personas con acceso (caso 6), 22/12:** **Personas con acceso**, **Cambiar de cuenta**, el aviso «Estás en la cuenta de…», las pantallas de plata para quien no tiene el permiso y la lista de personas en la ficha del cliente del panel tampoco se abrieron en un navegador: se revisaron con `tsc`, eslint, vitest y las pruebas de Go de punta a punta por la API (invitar, entrar con el link, ver, no ver, elegir cuenta, sacar el acceso). Los textos nuevos de Mi cuenta están en **Textos y fotos del sitio → Personas con acceso**; los de la tarjeta del pedido («por Juan») y los del panel van fijos.
