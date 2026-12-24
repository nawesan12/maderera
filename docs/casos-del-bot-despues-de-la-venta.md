# El bot después de la venta: 20 casos

Desde el 22/12/2026 el bot de WhatsApp arma el carrito y, con «listo», crea
el pedido y manda el enlace `/pedido/{número}?t=…` para pagarlo. El cliente
vuelve a escribir sobre ese pedido. Estos son los 20 casos y lo que hace el
bot con cada uno. Están en el banco como `post-01` a `post-20`
(`backend/internal/whatsapp/testdata/banco_de_conversaciones.json`) y pasan
por `Responder` y por el webhook. El código: `backend/internal/whatsapp/postventa.go`.

## Las reglas

- **El pedido de la conversación.** Es el que armó el bot en esa
  conversación (`orders.bot_conversacion_id`, migración 01080) o el que la
  bandeja vinculó (`whatsapp_conversaciones.order_id`: el pedido abierto del
  cliente, o uno del que se le mandó un aviso). Además tiene que ser de ese
  teléfono o de la ficha de esa conversación. Si nombra un número
  («PED-1234»), vale cualquiera de ese teléfono de los últimos 60 días.
- **Nunca un pedido ajeno.** Si nombra un número que no es de ese teléfono,
  el bot no dice nada de ese pedido ni del suyo: sigue el camino de siempre,
  que pasa a una persona sin dar datos.
- **Lo que se lee, lo dice el bot.** El pago, el estado, el total, el enlace
  y quién puede retirarlo.
- **Lo que cambia el pedido pasa a una persona,** por este mismo número, con
  el motivo y el pedido en una línea («PED-1234 (sin pagar, $ 231.000, retira
  en Casa Central)»): sumar, sacar, la dirección, la forma de pago y
  cancelarlo. Si el pedido está sin pagar, le pide que no lo pague todavía.
- **Por qué sumar al pedido no rehace el enlace.** Rehacerlo es cancelar un
  pedido con la mercadería reservada y quizás con el pago en camino (Mercado
  Pago acredita unos minutos después). Si el pago entra sobre el pedido
  cancelado, hay que devolverlo; si se cancela y no se reserva el nuevo, se
  pierde la mercadería. Una persona ve el pago antes de tocar nada. Es lo más
  simple y lo más seguro.
- **Un pedido del bot por vez.** Con un pedido del bot sin pagar (de la
  conversación o del teléfono), el bot no arma otro. Le vuelve a mandar el
  enlace, y lo que armó ahora pasa a una persona, que lo suma o lo
  reemplaza. Así nadie puede reservar todo el stock con pedidos sin pagar.
  `checkout.PedidoPorWhatsapp` lo vuelve a mirar dentro de la transacción,
  con un candado por conversación.

## Los casos

| # | El cliente escribe | Qué hace el bot |
|---|---|---|
| 01 | «hola, ¿les llegó el pago?» (sin pagar) | Contesta que todavía no figura: si pagó con Mercado Pago se acredita en unos minutos y, si transfirió, que mande el comprobante. Le manda el enlace. |
| 02 | «ya pagué por mercado pago, ¿les llegó?» (pagado) | «Sí, el pago está acreditado», y en qué está: preparándolo, y que le avisan cuando esté listo para retirar. |
| 03 | «ya transferí, te mando el comprobante» y después la foto | Al texto: «Dale, mandalo por acá», con el número del pedido. A la foto: «Lo recibimos… Si es el comprobante del pedido PED-…, lo revisan y te confirmamos el pago». Pasa a una persona con el motivo «puede ser el comprobante del pedido PED-… (sin pagar, $ …)». Debajo de la foto, la persona toca **Es el comprobante del pedido PED-…**: queda en revisión en el pedido y, si quiere, le contesta «Recibimos el comprobante…» (ver abajo). |
| 04 | «¿cuándo lo puedo retirar?» (sin pagar) | Se prepara cuando se acredita el pago, y le avisan cuando esté listo en la sucursal (dirección y horario). Le manda el enlace para pagarlo. |
| 05 | «quiero agregar 2 placas más al pedido» (sin pagar) | Pasa a una persona («Quiere sumar al pedido») y le pide que no lo pague todavía: le mandan el enlace con el total nuevo. |
| 06 | «sacá el MDF» (con el carrito ya cerrado) | Lo mismo: el cambio lo hace una persona, que le confirma el total nuevo. |
| 07 | «me equivoqué de dirección, es Alem 3400» | Pasa a una persona («Pide un cambio de entrega») y le pide la dirección completa. |
| 08 | «cancelalo» (sin pagar) | «No lo pagues: alguien del mostrador da de baja el pedido». Si ya estaba pago, le dice que le contestan con la devolución. Si ya estaba entregado, es una devolución. |
| 09 | «el link no me anda, ¿se venció?» | Le manda de nuevo el enlace, le dice que es el mismo y que, sin pagar, el pedido se cancela solo a las 48 h (`PEDIDOS_VENCEN_HORAS`; hasta el 23/12/2026 decía «no vence», y vence desde el 22/12), y que si no abre lo copie entero en el navegador o escriba *persona*. |
| 10 | «¿me hacen factura A?» y después el CUIT | Le pide el CUIT y la condición frente al IVA. Con el CUIT, lo anota (como siempre) y pasa a una persona con el pedido en el motivo. Con el carrito todavía abierto (antes del «listo»), el CUIT se anota en el carrito y va a las notas del pedido, sin cortar la compra. |
| 11 | «lo va a retirar mi hermano» | Sí: que diga el número del pedido en la sucursal (dirección y horario) y firme el retiro. Si falta pagarlo, le manda el enlace. Con envío, lo puede recibir otra persona. |
| 12 | «¿puedo pagar en efectivo cuando lo retiro?» | Sí, se puede pagar en el mostrador. Pasa a una persona, que le cambia la forma de pago y le confirma el total, porque con otro medio puede cambiar. |
| 13 | «¿cuánto era?» | Los renglones, el total y, si falta pagarlo, el enlace. |
| 14 | «perdí el link para pagar» | El enlace de nuevo. |
| 15 | Arma otro carrito y dice «listo» con el primero sin pagar | No crea otro pedido: «Ya tenés el pedido PED-… sin pagar» con su enlace, y lo nuevo pasa a una persona con el carrito en el motivo. |
| 16 | «¿ya está listo mi pedido?» (pagado y listo) | «¡Sí! Está listo: lo retirás en…», con la dirección y el horario. |
| 17 | «me llegó una placa rayada» (entregado) | «Lamento lo que pasó», y pasa el reclamo a una persona con el pedido. Le pide una foto. |
| 18 | «¿cómo va el pedido PED-7119?» (de otro teléfono) | No dice nada del pedido: pasa a una persona como siempre, sin datos de ese pedido ni del suyo. |
| 19 | «les mandé el comprobante por la página, ¿lo vieron?» | El comprobante está en revisión: lo están verificando y le avisan cuando se acredite. Lo mismo si lo mandó por acá y alguien de la bandeja ya lo cargó en el pedido. |
| 20 | «¿cuándo me lo traen?» (envío en camino) | «Salió para la entrega: va en camino a Alem 3200». Si el pedido ya tiene reparto, dice el día. |

## El comprobante que llega por WhatsApp

Desde el 22/12/2026, la foto o el PDF que manda el cliente se carga en el
pedido con un toque desde la bandeja (`backend/internal/whatsapp/comprobante.go`,
`pagos.CargarComprobanteRecibido`, migración 01100):

- **El botón.** Debajo de una imagen o un PDF del cliente, si la
  conversación tiene un pedido con algo para pagar por transferencia: «Es el
  comprobante del pedido PED-…» (el de la conversación) o «Es el comprobante
  de un pedido» (sin pedido vinculado, elige entre los suyos).
- **Solo pedidos de ese teléfono o de la ficha de la conversación**, sin
  cancelar, sin pagar y fuera de la cuenta corriente. Nunca uno de otro
  teléfono, aunque se mande su id a mano.
- **El mismo camino que el portal.** Queda una transferencia en revisión,
  con una copia privada del archivo, y la acredita o la rechaza quien
  concilia en Cobros. Ahí dice «Llegó por WhatsApp», con quién la cargó.
- **El importe lo confirma la persona.** Viene puesto lo que falta pagar
  (sin lo que ya está en revisión) y no puede ser más. Si es menos y se
  acredita, el pedido sigue sin pagar por el resto.
- **Una vez por mensaje.** `payments.whatsapp_mensaje_id` es único: dos
  personas que tocan a la vez no lo cargan dos veces. La burbuja queda
  marcada «Comprobante del pedido PED-…, en revisión».
- **La respuesta al cliente es opcional**, con el texto listo («Recibimos el
  comprobante del pedido PED-…. Te avisamos por acá cuando se acredite»).
  Sale por el envío de siempre: dentro de las 24 h, y con el tope del mes
  pasado pregunta antes de cargar nada. Fuera de la ventana, el comprobante
  se carga igual y no se le escribe.
- **Lo hace quien cobra** (admin y vendedor, `roles.ManejanPlata`).

## En el simulador

En `bot.iamnaw.dev` no hay pedidos de verdad. En **Ajustes → Pedido de
ejemplo** se elige uno: sin pagar, comprobante en revisión, pagado y
preparando, listo para retirar, envío en camino o entregado. Es el
`PED-EJEMPLO`, con dos renglones de muestra y el enlace `?t=ejemplo`. El que
se arma con «listo» también queda como el pedido de la conversación.
