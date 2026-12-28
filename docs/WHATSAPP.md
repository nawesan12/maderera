# WhatsApp: conectar el número de la maderera

Cómo pasar la bandeja de WhatsApp del modo demostración a la Cloud API de Meta,
qué se decide antes, qué cuesta, y cómo probar todo sin Meta. Revisado contra
la documentación oficial de Meta el **14/10/2026**
(`developers.facebook.com/documentation/business-messaging/whatsapp`).

## Qué hace la plataforma con WhatsApp

- **Bandeja** (`/admin/whatsapp`, y `/atencion` a pantalla completa): las
  conversaciones con la ficha del cliente al costado (saldo, últimos pedidos),
  asignar a alguien, marcar resuelta, crear la ficha desde la conversación,
  responder citando, reaccionar, mandar fotos, archivos y **los PDF de la
  plataforma** (presupuesto, factura, remito, recibo, resumen de cuenta, plano
  de corte). En el VPS se actualiza en vivo (`lib/vivo`); en Vercel consulta
  cada 10 segundos.
- **Recibe** todo tipo de mensaje: texto, foto, documento, audio, video,
  sticker, ubicación, contactos, respuestas a botones y listas, reacciones,
  mensajes citados; lo que WhatsApp no deja ver entra igual con un aviso. Los
  adjuntos se bajan apenas llegan (la dirección de Meta vence a los 5 minutos)
  y se guardan **fuera de lo público**: solo los ve el personal de la bandeja.
- **Estados** de cada mensaje que sale: enviado, entregado, leído, o «no se
  envió» con el motivo en castellano y un botón para reintentar. Un mensaje
  que Meta rechaza no se pierde.
- **Ventana de 24 h**: fuera de ella la bandeja lo dice y ofrece las plantillas.
- **Avisos automáticos** (pedido recibido, preparando, listo, en camino,
  entregado, presupuesto, recibo, cheque rechazado): nacen apagados y se
  prenden uno por uno en `/admin/whatsapp/configuracion`.
- **Bajas**: quien escribe BAJA deja de recibir avisos (se registra y se le
  confirma); con ALTA vuelve. También se carga desde la conversación.
- **Configuración** (solo admin): chequeo real contra Meta, mensaje de prueba,
  gasto del mes contra el tope, estado de cada plantilla y lista de bajas.
- **Botón «Avisar por WhatsApp» (gratis)** en pedidos, cortes, cheques,
  presupuestos, facturas, remitos y la ficha del cliente: abre la app del
  teléfono con el mensaje escrito (ver «Qué cuesta»).

El código: `backend/internal/whatsapp` (webhook, cola, envíos, adjuntos,
plantillas, ventana, bot) y `backend/internal/asistente` (el motor que
entiende lo que escriben), en Go desde la mudanza; en Next quedan las
pantallas (`app/admin/whatsapp/`) y las plantillas de texto
(`lib/whatsapp/plantillas-base.ts`).

## El día de la conexión (la lista corta)

Lo que hay que hacer, en orden, el día que Meta deja agregar el número del bot
(+54 9 223 636-3531, ver «El trámite» más abajo para el detalle de cada paso).
Todo lo del servidor se hace en la VPS, en la carpeta del proyecto.

1. **Número** (WhatsApp Manager → Teléfonos → Agregar): nombre visible
   «Maderera Juan B. Justo», verificar por SMS y **registrarlo con un PIN**
   de seis dígitos (anotarlo):
   `curl -X POST "https://graph.facebook.com/v26.0/<PHONE_NUMBER_ID>/register" -H "Authorization: Bearer <TOKEN>" -H "Content-Type: application/json" -d '{"messaging_product":"whatsapp","pin":"<PIN>"}'`
2. **Medio de pago** en WhatsApp Manager → Configuración de pago (sin él no
   sale ni una respuesta).
3. **Token permanente**: Configuración del negocio → Usuarios del sistema →
   (admin) → Asignar la app y la cuenta de WhatsApp con control total →
   Generar token, vencimiento **Nunca**, permisos
   `whatsapp_business_messaging`, `whatsapp_business_management` y
   `business_management`.
4. **Variables** en `.env.produccion`: `WHATSAPP_PHONE_NUMBER_ID`,
   `WHATSAPP_ACCESS_TOKEN`, `WHATSAPP_BUSINESS_ACCOUNT_ID`,
   `WHATSAPP_APP_SECRET` (la app → Configuración → Básica),
   `WHATSAPP_WEBHOOK_SECRET` (`openssl rand -hex 24`) y
   `WHATSAPP_BUSINESS_PHONE="+54 9 223 636-3531"`. Sin `WHATSAPP_PROVIDER`.
   Desplegar: `./scripts/desplegar.sh`.
5. **Webhook** (la app → WhatsApp → Configuración): URL
   `<APP_URL>/api/whatsapp/webhook` (hoy `https://mjbj.iamnaw.dev/api/whatsapp/webhook`),
   el mismo `WHATSAPP_WEBHOOK_SECRET` como token de verificación, y los campos
   `messages`, `message_template_status_update` y
   `phone_number_quality_update`.
6. **Suscribir la app a la cuenta** (el paso que más se olvida):
   `curl -X POST "https://graph.facebook.com/v26.0/<WABA_ID>/subscribed_apps" -H "Authorization: Bearer <TOKEN>"`
7. **Publicar la app** (arriba, «Sin publicar» → «Publicada»): sin eso Meta
   solo entrega los avisos de los números de prueba.
8. **Prueba de humo**:
   `docker compose --env-file .env.produccion -f docker-compose.prod.yml exec api /mjbj whatsapp prueba`.
   Revisa el token, que el número esté **registrado** y en la Cloud API, que
   sea de la cuenta, que la app esté suscripta, que la URL pública conteste el
   alta de Meta con el token de verificación, que acepte la firma del secreto
   de la app (y rechace otra), y que el bot esté prendido con el número
   humano. Sale con error y dice qué falta. No manda mensajes.
9. **Bot**: en WhatsApp → Configuración, prender **Respuestas automáticas**,
   cargar el número humano (hoy 223 590-3118) y revisar el tope del mes.
10. **Con un celular**: escribir «hola» y «cuánto sale el fenólico de 18» al
    número. Tiene que aparecer en la bandeja al instante, el bot tiene que
    contestar en unos 10 segundos (espera la ráfaga) y el presupuesto tiene
    que quedar en Presupuestos → En revisión. Escribir «persona» tiene que
    devolver el enlace al número humano. En la configuración, «Último aviso
    de Meta» tiene que tener la hora.

Si algo no anda, la prueba de humo dice qué. Lo más común: el token temporal
de 24 h en vez del permanente, la app sin suscribir, el número sin registrar
y el `WHATSAPP_APP_SECRET` de otra app (todo lo que llega da 401).

## El bot (respuestas automáticas)

Desde el 10/11/2026 la plataforma puede contestar sola, sin IA, con el mismo motor que el asistente del sitio (`backend/internal/asistente`). Se prende en **WhatsApp → Configuración → Respuestas automáticas**, y ahí mismo se carga el número de la persona a la que se derivan las consultas.

- **Contesta solo:** horarios y sucursales (y si ahora está abierto, y los cierres de **Cierres y feriados**), envíos, formas de pago y las promociones bancarias cargadas, qué hay en el catálogo y en qué medidas, Moldava, documentación, factura A o B, capacitaciones, y el corte armado desde un despiece («4 de 600x400 en melamina con canto» devuelve el link al cortador).
- **Presupuestos:** si preguntan el precio de un producto, arma el presupuesto con la lista general, en estado *En revisión* y con origen *Por WhatsApp*. Al cliente no le pasa ningún precio. Al panel le llega el aviso y el presupuesto se manda con el botón de siempre. Si el producto tiene varias medidas, pregunta cuál.
- **Carrito y pedido (22/12/2026):** si lo pide con cantidad, lo suma a un carrito con el precio y, cuando dice «listo», crea el pedido y le manda el enlace para pagarlo (ver «El carrito del bot» más abajo).
- **Audios:** los transcribe whisper.cpp en el mismo servidor (servicio `whisper`). La transcripción se lee en la bandeja debajo del audio y el bot la contesta.
- **Deriva a una persona:** si se lo piden, en temas de acopio, si no entiende dos veces o si el producto no tiene precio cargado. Le manda al cliente un `wa.me` al número de la persona con la consulta ya escrita. A partir de ahí no contesta más en esa conversación, hasta que alguien toque **Devolver al bot** en la bandeja. Si en las últimas 12 horas contestó una persona, tampoco se mete. Cada derivación queda en `whatsapp_derivaciones` (01240) con el porqué, si fue por la bandeja o con el enlace, y cuándo la tomó una persona o terminó: de ahí salen «pidieron una persona» y sus motivos en «¿Qué hizo el bot hoy?», y la línea de la ficha.
- **Costo:** cada respuesta es un mensaje que Meta cobra y entra en el tope de gasto del mes.

### Lo que se probó y se ajustó antes de conectar (17/12/2026)

Un banco de 196 conversaciones escritas como escribe la gente (sin tildes,
con tipeos, abreviado, con medidas en mm, cm y m, audios y mensajes raros)
corre en cada `go test`: por `Responder` (`internal/whatsapp/bot_banco_test.go`)
y por el webhook entero en modo demostración (`cmd/mjbj/bot_banco_test.go`).
Está en `backend/internal/whatsapp/testdata/banco_de_conversaciones.json`:
una conversación nueva que falle se suma ahí. Lo que cambió:

- **Sucursales editadas**: la dirección, el teléfono, el nombre y el horario
  salen de lo que la clienta cambia en el panel (`sucursal.<slug>.*`), y
  «ahora estamos cerrados» sigue ese horario. También los avisos de pedido
  listo y de corte listo.
- **Cupón**: quien manda el código del aviso «No te vayas» (el que esté
  cargado, hoy MADERERA2026) o pregunta por un código de descuento pasa a una
  persona, con el código en el resumen para que aplique el descuento.
- **Precios**: no da el precio de ningún producto (arma el presupuesto en
  revisión). Sí dice la tarifa del corte (la pasada y el metro de canto, y la
  profesional) cuando la calculadora del sitio la muestra: con la tienda
  prendida o con la regla `precios_de_corte_sin_tienda`.
- **Presupuestos**: con la cantidad dicha («quiero 3 placas de…») ya es un
  pedido; entiende la medida como está en la etiqueta («el de 2x4», «2,15»,
  «los de 3 pulgadas»); la media placa y las demás fracciones van con el
  precio de la regla única (`fraccion.Precio`), o a una persona si el
  producto no se vende así; los metros de algo que se vende por tira (Moldava)
  se pasan a tiras enteras; un solo presupuesto por ráfaga; si la medida no
  queda clara después de preguntarla, pasa a una persona.
- **Cortes** en centímetros («60x40») y en metros («1,20 x 0,45»).
- **No contesta** insultos sueltos, publicidad ni cadenas con enlaces, ni los
  elogios («gracias genio»). Un mensaje que el cliente edita o borra cambia la
  burbuja y no es una consulta nueva.
- **Deriva** también los reclamos dichos con bronca («nadie me contesta»), la
  pregunta por un pedido suyo, el pedido de una factura o un remito, el
  asesoramiento y «¿sos un bot?».

### La segunda vuelta del banco (21/12/2026)

El banco pasó a 408 conversaciones (207 nuevas, con los prefijos `pz` precios,
`ct` cortes, `sk` stock, `hc` horarios y cierres, `ent` entregas, `pgo` pagos,
`fx` facturas, `pd` pedidos, `md` Moldava, `pro` profesionales, `fu` lo que no
es de la maderera, `sg` lo que no puede pasar nunca y `mz` charlas de varios
turnos, y `aud-real`/`aud-var`: diez audios reales con la transcripción
textual del whisper de producción y variantes con sus errores). Un caso puede traer `cierres` y `promos` además de `ahora`, `ajustes`
y `textos`. Lo que cambió:

- **Horario de hoy**: a «¿están abiertos?» contesta si ahora sí (hasta qué
  hora) o cuándo abre; entiende «¿abren mañana?». Con un cierre de las dos
  sucursales corriendo, lo dice al final de cualquier respuesta. Los cierres
  se leen con el reloj del servicio, no el de la base.
- **Promociones**: las de **Promociones bancarias** que están al aire y las
  que empiezan en la semana, con sus fechas; si no hay, lo dice y pasa los
  medios de pago (que ahora nombran Mercado Pago).
- **Charlas de varios turnos**: después de un presupuesto entiende «perdón,
  era 18», «mejor 3», «son 4 placas», «y en 15?» y «y la negra?» (arma el
  presupuesto corregido); «¿cuánto sale?» después de hablar de un producto es
  ese producto; si en la misma ráfaga pregunta y contesta la medida, no le
  pregunta; «ah no, dejá» no se contesta.
- **Cortes**: las piezas mandadas en varios mensajes («2 de 1200x500» / «4 de
  500x300» / «con canto») son un solo corte; «me cortás…» suma el cortador.
- **Audios**: lo que whisper escribe distinto se pasa a como se tipea antes
  de entenderlo: números en palabras («diez placas de dieciocho»), «50 por
  30», «milímetros», «eme de efe» y «o ese be», «empiezas» por «en piezas»,
  «envío satandil», y el CUIT dictado en pedazos («30, 71, 2, 3…»), que se
  valida con el dígito verificador.
- **El aserradero** es también una sucursal: «¿tienen fenólico en el
  aserradero?» es stock y «¿cómo llego al aserradero?» la dirección.
- **Pasa a una persona**, con el porqué en la bandeja: el CBU o el alias
  (nunca los inventa), los retazos, el precio por pie, un descuento o mejor
  precio, el pedido mínimo mayorista, un consejo de qué material usar, que le
  recomienden un carpintero, cancelar un pedido, la factura que salió mal,
  quien busca trabajo, un proveedor, quien escribe en inglés, borrar sus
  datos y pedir datos de otro cliente. Quien compra para revender recibe la
  cuenta mayorista.

Para correrlo:

```bash
cd backend
go test ./internal/whatsapp/ -run BancoDeConversacionesPorResponder -v
MJBJ_PRUEBA_BASE=postgres://… go test ./cmd/mjbj/ -run BancoDeConversacionesPorElWebhook -v
BANCO_SOLO=pz-19,ct-06 MJBJ_PRUEBA_BASE=postgres://… go test ./cmd/mjbj/ -run BancoDeConversacionesPorElWebhook -v
```

Sin `MJBJ_PRUEBA_BASE` el del webhook se saltea: tiene que aparecer la línea
«banco por el webhook: N conversaciones». Tarda unos 2 segundos por
conversación.

### El carrito del bot: pedir y pagar sin pasar por una persona (22/12/2026)

Pedido de Nahuel: «que el mismo bot también pueda armar carritos y que la
persona solo tenga que entrar al link y pagar», y que el link salga apenas
el cliente dice que no quiere nada más. El código está en
`backend/internal/whatsapp/carrito_bot.go` (lo que se entiende y se
contesta, sin base), `pedido_del_bot.go` (crea el pedido) y
`backend/internal/checkout/bot.go` (el pedido en la base). El carrito vive en
`whatsapp_conversaciones.bot_carrito` (migración 01000).

- **Qué va al carrito:** lo que se pide **con cantidad** y con la medida
  clara («quiero 3 placas de melamina blanca de 18», «dame 10», «2 de MDF 18
  y 10 tirantes de 2x4»), con el precio de la lista general, IVA incluido (el
  mismo del presupuesto del bot; la media placa y las fracciones, con la regla
  única). Con el carrito abierto, todo lo que pida con la medida clara también
  va. La pregunta de precio **sin cantidad** («¿cuánto sale el fenólico de
  18?») y la de stock («¿tienen 30 placas de OSB?») siguen siendo el
  presupuesto en revisión de siempre; con el carrito abierto, la de precio
  dice el precio y pregunta cuántas («dame 2» lo suma), sin anotar nada solo.
  «Un par» son dos, «una docena» doce y «media docena» seis; «3 placas y
  media» son tres enteras y una media (si la media no se vende, lo arma una
  persona).
- **Cada respuesta** dice el renglón con su subtotal, el carrito con el
  total, y «¿Algo más? Si ya está, decime *listo* y te paso el link para
  pagar». Se corrige («mejor 12», «no perdón, la melamina de 15», «del MDF
  poné 2», «mejor la de 18, no la de 15», «no perdón, negra», «sumale 2 más
  de OSB»), se saca («sacá el MDF», «sacame uno de los tirantes»), se mira
  («¿qué llevo?», «¿cuánto me va dando todo?») y se vacía («vaciá el
  carrito»).
- **El CUIT con el carrito abierto** (23/12/2026) se valida y se anota en el
  carrito, y la compra sigue: va a las notas del pedido («Factura A: CUIT …»)
  y al aviso del panel, y a la ficha si no tenía. Si no dijo la condición
  frente al IVA, se la pregunta. Antes pasaba a una persona y el bot dejaba de
  contestar a mitad de la compra.
- **El cierre:** con «listo», «nada más», «eso es todo», «no, gracias» o
  «pasame el link», pregunta lo mínimo: si lo retira (y en qué sucursal) o se
  lo envían (la localidad o el barrio, y la dirección), y el nombre solo si no
  lo tiene (la ficha del cliente o el perfil de WhatsApp). Si en el medio
  pregunta otra cosa («¿a qué hora abren?»), contesta y vuelve a preguntar.
  Si dice la dirección con la zona («mandámelo a Alem 3200, Mar del Plata»)
  no se la vuelve a pedir, y si dijo «retiro» y después «mejor mandámelo»,
  pasa al envío.
- **El pedido** se crea solo, como la compra del sitio: precios de la base,
  costo congelado, la mercadería reservada y, si retira, la sucursal tiene que
  tener lo que lleva (si no, se lo dice y le pregunta otra sucursal o el
  envío). Queda en **Pedidos** con origen tienda, sin cobrar, con el medio en
  Mercado Pago, y la nota «Lo armó el bot de WhatsApp». Al cliente le llega el
  detalle, el total y el enlace con el token (`/pedido/<número>?t=…`), que
  anda con la tienda apagada: ahí paga con Mercado Pago si está conectado o,
  si no, ve los datos para transferir y sube el comprobante. Al panel le llega
  el aviso **Pedido por WhatsApp · PED-…**. El mensaje dice el plazo para
  pagarlo: sin pagar, se cancela solo a las `PEDIDOS_VENCEN_HORAS` (48 h,
  `pedidos.VencerSinPagar`); el bot lee la misma variable.
- **Pasa a una persona**, con el motivo y lo que tenía en el carrito: un
  producto sin precio, una fracción que no se vende, un corte, un envío a una
  zona que se cotiza (o que no está entre las zonas), y todo lo que ya pasaba
  antes. Al devolverle la charla al bot, el carrito se suelta.
- **El freno contra otro contestador** es más alto con el carrito abierto (14
  respuestas en diez minutos y 30 en la hora): cerrar un pedido son seis o
  siete idas y vueltas.
- **En el simulador** (`bot.iamnaw.dev`) el carrito se arma igual y con
  «listo» sale el texto que se mandaría, con un pedido y un enlace de ejemplo
  (`PED-EJEMPLO`): no se crea nada. El detalle de cada turno muestra el
  carrito.
- **En el banco**, las `car-` (`car-01` a `car-13`) y las `car2-` (`car2-01`
  a `car2-21`, 23/12/2026): armar, corregir, sacar,
  vaciar, retirar, el envío con flete y el que se cotiza, el ítem sin precio y
  la sucursal sin stock (`car-10`, solo por el webhook: `soloWebhook`). Las
  esperas nuevas son `carrito` (el renglón está en el carrito) y `pedido` (se
  creó y salió el enlace).
- **Un pedido del bot por vez, y nunca dos por el mismo mensaje** (revisión
  de seguridad, 22/12/2026): el pedido queda atado a la conversación y al
  mensaje que lo cerró (`orders.bot_conversacion_id` y `bot_entrante_id`,
  migración 01080, este último único). Si el turno se reintenta, vuelve el
  mismo pedido. Con uno del bot sin pagar de la conversación o del teléfono,
  no se arma otro (ver «Después de la venta»). `checkout.PedidoPorWhatsapp`
  lo mira dentro de la transacción, con un candado por conversación, y
  rechaza cantidades en cero, con decimales donde se vende por unidad, o por
  encima del tope.
- **El tope por renglón** es sobre lo sumado en toda la charla: 200 unidades o
  placas, 2000 m, m² o kilos. Antes era por mensaje, y «150 placas» dos veces
  sumaba 300. Lo que pasa el tope va a una persona.

### Después de la venta (22/12/2026)

El cliente que pidió por el bot vuelve a escribir sobre su pedido. Los 20
casos están en [casos-del-bot-despues-de-la-venta.md](casos-del-bot-despues-de-la-venta.md),
y en el banco como `post-01` a `post-20`; los de `post2-01` a `post2-19`
(23/12/2026) suman el pedido de otra persona, el vencido, el reparto, la
factura de un pedido viejo y el audio con varias preguntas. El código está en
`backend/internal/whatsapp/postventa.go`.

- **De qué pedido habla:** el de la conversación. Es el que armó el bot, o el
  que vinculó la bandeja (`whatsapp_conversaciones.order_id`), y siempre de
  ese teléfono o de la ficha. Si nombra un número que no es suyo, no se dice
  nada de ese pedido. Si pregunta por el pedido de otra persona («el de
  Ricardo Fernández», «el de mi marido»), tampoco se contesta con el suyo:
  pasa a una persona.
- **Lo contesta el bot:** si llegó el pago (acreditado, comprobante en
  revisión, rechazado o todavía no), en qué está y cuándo lo retira o se lo
  llevan (con el día del reparto si ya tiene), el total con los renglones,
  el enlace de nuevo (el mismo, con el plazo para pagarlo antes de que se
  cancele solo), quién puede retirarlo y la factura (le pide el CUIT). Si el
  pedido venció sin pagar, se lo dice y le ofrece armar otro. Si pregunta
  varias cosas a la vez (un audio largo), contesta cada una, con el enlace
  una sola vez.
- **Pasa a una persona por este número,** con el motivo y el pedido en una
  línea: sumar o sacar algo, la dirección o la sucursal, pagar en efectivo al
  retirar o por transferencia (si no hay datos bancarios cargados; si hay, se
  le dice que la elija en el enlace), cancelarlo, por qué se canceló (si no
  venció), la factura de un pedido ya pago y los reclamos («me llegaron 2 y
  eran 3»). Si está sin pagar, le pide que no lo pague
  todavía. No se rehace el enlace: cancelar un pedido con la mercadería
  reservada y el pago quizás en camino lo tiene que ver alguien.
- **La foto con un pedido sin pagar** pasa a una persona como siempre, con el
  motivo «puede ser el comprobante del pedido PED-…», y al cliente se le dice
  que se lo confirman por acá. En la bandeja, debajo de la foto o el PDF,
  **Es el comprobante del pedido PED-…** lo carga en el pedido como una
  transferencia en revisión (el mismo camino que el portal, migración
  01100), con el importe que confirma quien cobra y, si quiere, un «lo
  recibimos» al cliente. Detalle en `docs/casos-del-bot-despues-de-la-venta.md`.
- **Lo que pasa a una persona** por el pedido, una factura o un CUIT lleva el
  pedido en el motivo.
- **En el simulador,** en Ajustes → **Pedido de ejemplo** se elige el estado
  del `PED-EJEMPLO`. El que se arma con «listo» también queda.

### El simulador, protegido (22/12/2026)

Es público y sin login. Tiene tope por IP, y las IPv6 cuentan por su red
/64. Los audios llegan hasta 30 segundos: el navegador corta ahí, y el
servidor rechaza los archivos más grandes y los Ogg que dicen durar más.
Además hay un tope de 120 audios por hora entre todos, porque whisper es el
mismo de los clientes de verdad. Lo que el bot recuerda viaja en cada pedido,
así que el servidor lo limpia: solo pasan slugs con forma de slug, la ficha
trae solo productos activos con la lista general, y el único pedido posible
es el de ejemplo.

### Cómo ahorra mensajes (18/11/2026)

El tope es de **1000 mensajes por mes** entre el bot y las personas (lo que sale de la app del teléfono no cuenta). Se cambia en **WhatsApp → Configuración → Mensajes del mes** (ajuste `whatsapp_tope_mensajes`).

- **Una respuesta por ráfaga:** espera 8 segundos sin mensajes nuevos y contesta todo junto («hola» / «tenés fenólico?» / «hacen envíos?» es un solo mensaje).
- **No contesta** acuses («ok», «gracias», «👍», «jaja»), stickers, reacciones ni las respuestas automáticas de otros negocios.
- **No repite:** lo que ya le dijo a esa persona en las últimas 12 horas no sale de nuevo.
- **Fotos, ubicaciones y contactos:** avisa que lo mira una persona y pasa la conversación a la bandeja.
- **Fuera de horario**, en una conversación que atiende una persona: un aviso de cerrado por noche, nunca por un «ok».
- **Al 80 %** pasa a modo ahorro: no saluda, deriva a la primera que no entiende y no manda el aviso de cerrado. **Al 100 %** ni el bot ni los avisos automáticos mandan nada; la bandeja pide confirmación. Al admin le llega un aviso en cada umbral.
- **Contra bucles:** si contesta 5 veces en 10 minutos o 15 en una hora, se frena y pasa a una persona. Si el cliente le repite su propio mensaje, no contesta.
- **Si Meta no lo toma** por un problema pasajero, lo reintenta hasta 3 veces sobre el mismo mensaje.

## Antes de empezar: ¿el mismo número o uno nuevo?

Es la decisión que más importa, y la tiene que tomar la clienta.

**Hoy el número `+54 9 223 590-3118` está en la app WhatsApp Business del
teléfono.** Hay tres caminos:

1. **Pasar ese número a la Cloud API (sin coexistencia).** Es lo que se puede
   hacer directo. Meta lo dice así: para usarlo con la Cloud API hay que
   borrar la cuenta de la app, y *«el historial de mensajes se pierde y el
   número no se puede volver a usar en la app de WhatsApp Business»* mientras
   esté en la Cloud API. Desde ese día se atiende solo por la plataforma
   (`/atencion`, que anda en el celular).
2. **Coexistencia: el mismo número en la app y en la plataforma a la vez.**
   Existe y funciona en Argentina, pero **Meta solo la habilita a través de un
   Solution Partner o Tech Provider** (el alta va por *Embedded Signup*): un
   negocio que se integra directo, como este, no la puede activar solo. Lo que
   trae: se sincronizan los chats de los últimos 6 meses y los contactos; lo
   que se escribe desde el teléfono llega a la bandeja (ver «Coexistencia: lo
   que llega del teléfono» más abajo); la velocidad queda fija en 20
   mensajes por segundo (de sobra). Lo que se pierde en la app: mensajes
   temporales, «ver una vez», ubicación en tiempo real y crear listas de
   difusión (las que hay quedan de solo lectura). Si el teléfono no abre la app
   durante unos **14 días**, Meta corta la coexistencia. Requiere la app 2.24.17
   o más nueva.
3. **Un número nuevo para la plataforma** y dejar el actual en el teléfono.
   No corta nada, pero la gente sigue escribiendo al número de siempre: el
   botón del sitio (`whatsapp_principal`) y los avisos pasarían a salir del
   nuevo.

Para empezar a probar con clientes reales sin tocar el número de siempre, el 3
es el más seguro; el 2 es el mejor resultado si se consigue un partner a un
costo razonable.

## Qué cuesta (Argentina, vigente desde el 1/10/2026)

Meta cobra **por mensaje entregado por la Cloud API**, según la categoría, en
dólares (hoja de precios oficial de Meta, y
`developers.facebook.com/documentation/business-messaging/whatsapp/pricing/non-template-messages`):

| Qué | USD por mensaje |
|---|---|
| Plantilla de **utilidad** (avisos de pedido, recibo, presupuesto) | 0,026 |
| Plantilla de **marketing** (promociones) | 0,0618 |
| Plantilla de autenticación | 0,026 |
| **Respuesta dentro de las 24 h** (servicio), texto o archivo | 0,026 |

**Cambió el 1/10/2026:** hasta septiembre contestar dentro de las 24 h era
gratis; desde octubre cuesta lo mismo que una plantilla de utilidad. Lo único
que sigue sin cobrarse por la API es lo que llega desde un anuncio de Facebook
o Instagram que abre WhatsApp, durante esa ventana.

Terceros mencionan **«1.000 respuestas gratis por mes»**: no está en la página
oficial de precios de Meta (revisada el 14/10/2026), así que la plataforma no lo
cuenta. Y aunque existiera, no cubriría las plantillas, que es lo que usan los
avisos.

**Hay que cargar un medio de pago en Meta**: sin él, Meta dejó de entregar
incluso las respuestas desde el 1/10/2026.

### Lo que es gratis

- **Todo lo que se manda desde la app WhatsApp Business** (el teléfono, o
  WhatsApp Desktop / Web con el número de la maderera). Con coexistencia o sin
  ninguna API. Meta lo dice así en la guía de coexistencia: *«los mensajes que
  el negocio manda desde la app de WhatsApp Business siguen siendo gratis»*, y
  no abren, no estiran ni afectan la ventana de 24 h de la API.
- **El correo** (los avisos salen siempre también por correo, por la casilla
  propia).
- **El botón «Avisar por WhatsApp»** de la plataforma: abre
  `https://wa.me/<número del cliente>?text=<mensaje>` en otra pestaña, con el
  texto ya escrito, y la persona solo toca enviar en su WhatsApp. No pasa por
  Meta, así que anda aunque no haya nada conectado. Está en:
  - el pedido y su tarjeta del tablero (recibido, preparando, **listo**, **en
    camino**, entregado), con el enlace de seguimiento con token
    (`/pedido/<número>?t=…`, el mismo del correo);
  - el corte **terminado** (ficha y tablero de `/admin/cortes`; en `/taller` no);
  - el **cheque rechazado** (`/admin/cheques`);
  - el presupuesto, la factura, el remito (con el enlace para firmarlo, si está
    sin firmar), el resumen de cuenta, el **recordatorio de saldo** y el recibo
    recién hecho (ficha del cliente).

  El texto sale de las mismas plantillas (`lib/whatsapp/plantillas-base.ts`),
  rellenado con los datos reales: el cliente lee lo mismo salga por donde
  salga. **Un PDF no viaja por wa.me**: salvo el pedido (que tiene su enlace con
  token), los papeles no tienen una dirección pública y no se inventa una; el
  botón ofrece «PDF para adjuntar» y avisa que hay que adjuntarlo en el chat.
  Cada uso queda en la bitácora de avisos con el canal `whatsapp_manual` y quién
  lo mandó; el botón pasa a «Volver a avisar» y **el aviso automático no manda
  el mismo evento si ya se avisó a mano**. Atajo: `Alt + W` en las fichas.
  Lo ven los roles de la bandeja (admin y vendedor); depósito y aserradero no.
- **«Contestar desde el teléfono (gratis)»** en la bandeja: abre el chat del
  cliente en WhatsApp Business con lo que se haya escrito en el campo (`Alt +
  W`). Desde la app no hay ventana de 24 h ni plantilla que aprobar. En el
  compositor de plantillas está «Mandarlo desde el teléfono (gratis)» con el
  texto completo.

### Cuánto sale por mes, según qué avisos automáticos se prendan

Ejemplo con 300 pedidos por mes (100 con envío), 150 pagos y 100 presupuestos,
a USD 0,026 cada mensaje:

| Avisos automáticos prendidos | Mensajes | USD por mes |
|---|---|---|
| Ninguno (botón gratis + correo) | 0 | **0** |
| Solo «listo» | 300 | 7,80 |
| «Listo» y «en camino» | 400 | 10,40 |
| Recibido, preparando, listo y entregado | 1.200 | 31,20 |
| Los cinco de pedido, más recibo y presupuesto | 1.550 | 40,30 |
| Además, contestar 600 consultas por la bandeja (API) | +600 | +15,60 |

Más impuestos. Contestar desde el teléfono no suma nada.

### La recomendación

1. **Coexistencia**: el número sigue en la app del teléfono y además en la
   plataforma. La atención del día a día se hace desde el teléfono (gratis), y
   lo que se escribe ahí aparece igual en la bandeja (ver más abajo).
2. **Botón gratis** para los avisos: el vendedor marca el pedido listo y toca
   «Avisar por WhatsApp».
3. **Avisos automáticos apagados**, y el **correo** prendido (es gratis).
4. **Un tope de gasto** por si alguien prende algo.

### El tope de gasto

En `/admin/whatsapp/configuracion` (solo admin), «Lo que va del mes»:

- **Tope por mes en USD** (por omisión 10) y **las tarifas por categoría**
  (utilidad, servicio y autenticación 0,026; marketing 0,0618), editables
  porque Meta las cambia cada trimestre. Un tope de 0 es «por la API, ningún
  aviso automático».
- El gasto sale de los mensajes que Meta informa como cobrables en cada estado
  (`pricing.billable`), más una estimación de lo que acaba de salir y Meta
  todavía no informó. El mes es el de Argentina (empieza a las 00:00 del día 1,
  hora de Buenos Aires, aunque el servidor esté en UTC). Barra de gastado/tope.
- **Al llegar al tope**: los avisos automáticos **dejan de salir por WhatsApp**
  hasta el mes siguiente y quedan en la bitácora como omitidos («Tope mensual de
  WhatsApp alcanzado»); **el correo sale igual**. La configuración lista los que
  no salieron, si le llegó el correo («No tiene correo: avisale a mano») y el
  enlace a donde está el botón gratis. La ficha del pedido también lo dice.
- **Lo que se manda desde la bandeja por la API no se bloquea en silencio**:
  con el tope pasado, pide confirmación («Mandar igual por la API (se cobra)») y
  ofrece contestar desde el teléfono. La confirmación de una BAJA sale siempre.
- **Aviso al teléfono del admin** (push) al 80 % y al 100 %, una sola vez por
  umbral y por mes. Cambiar el tope vuelve a habilitar esos avisos.
- La bandeja muestra, chico, «Meta este mes: USD x de USD y».

## El trámite, paso a paso

Lo que dice «la clienta» lo hace el titular (o quien tenga acceso de
administrador a la empresa en Meta); lo que dice «sistema», quien mantiene la
plataforma.

### 1. Portafolio comercial de Meta (la clienta)

En `business.facebook.com`, crear (o usar) el portafolio comercial de
«Maderera Juan B. Justo S.R.L.», con el correo de la empresa. Agregar a quien
mantiene el sistema como administrador.

### 2. Verificar el negocio (la clienta)

Configuración del negocio → Centro de seguridad → Verificación. Pide la razón
social, el CUIT (30-58944525-9), un domicilio y un documento que los muestre
(constancia de inscripción de ARCA) y un teléfono o un correo del dominio
(`@mjbj.com.ar`). Tarda de días a un par de semanas.

**Se puede empezar sin esto**, pero sin verificar Meta deja escribirle primero
(con plantilla) a **250 personas distintas por día**; verificado sube a 2.000.

### 3. La app de Meta (sistema)

En `developers.facebook.com` → Mis apps → Crear app → tipo **Business**,
asociada al portafolio. Agregarle el producto **WhatsApp**. Eso crea la cuenta
de WhatsApp Business (WABA).

- De **Configuración → Básica** se copia el **secreto de la app** →
  `WHATSAPP_APP_SECRET`.
- De **WhatsApp → Configuración de la API**, el **id de la cuenta de WhatsApp
  Business** → `WHATSAPP_BUSINESS_ACCOUNT_ID`.

### 4. El número (la clienta y sistema)

Según lo que se haya decidido arriba:

- **Número nuevo o migrado**: WhatsApp Manager → Teléfonos → Agregar. Se pide
  el **nombre visible** («Maderera Juan B. Justo»; Meta lo revisa), se verifica
  el número por SMS o llamada, y después hay que **registrarlo** con un PIN de
  seis dígitos (verificación en dos pasos), que hay que anotar:

  ```bash
  curl -X POST "https://graph.facebook.com/v26.0/<PHONE_NUMBER_ID>/register" \
    -H "Authorization: Bearer <TOKEN>" -H "Content-Type: application/json" \
    -d '{"messaging_product":"whatsapp","pin":"<6 dígitos>"}'
  ```

  Si el número estaba en la app del teléfono, antes hay que borrar la cuenta
  desde la app (Ajustes → Cuenta → Eliminar cuenta). **Ver el camino 1 de
  arriba: se pierde el historial.**
- **Coexistencia**: lo hace el partner con su Embedded Signup, escaneando un QR
  desde la app del teléfono. Después hay que pedirle el `PHONE_NUMBER_ID` y la
  WABA, y que suscriba también los webhooks `smb_message_echoes`, `history` y
  `smb_app_state_sync`.

El **id del número** (no es el teléfono) → `WHATSAPP_PHONE_NUMBER_ID`.

### 5. Medio de pago (la clienta)

WhatsApp Manager → Configuración de pago: una tarjeta del portafolio. Sin esto
no sale ni una plantilla y, desde octubre de 2026, tampoco las respuestas.

### 6. Token permanente (sistema)

Configuración del negocio → **Usuarios del sistema** → Agregar (rol
administrador) → Asignar activos: la app (control total) y la cuenta de
WhatsApp (control total) → **Generar token**, con vencimiento **Nunca** y los
permisos `whatsapp_business_messaging`, `whatsapp_business_management` y
`business_management` → `WHATSAPP_ACCESS_TOKEN`.

El token temporal que muestra la página de la app **vence en 24 horas**: no
sirve para trabajar.

### 7. El webhook (sistema)

En la app → WhatsApp → Configuración → Webhook:

- URL de devolución: `https://mjbj.com.ar/api/whatsapp/webhook`
- Token de verificación: una clave inventada (`openssl rand -hex 24`), la misma
  que va en `WHATSAPP_WEBHOOK_SECRET`.
- Campos: **`messages`** y **`message_template_status_update`** (además,
  `phone_number_quality_update` para enterarse si baja la calidad, y con
  coexistencia `smb_message_echoes`, `history`, `smb_app_state_sync` y
  `account_update`).

Meta llama a la URL para verificarla: la plataforma ya tiene que estar
desplegada con `WHATSAPP_WEBHOOK_SECRET`. Después hay que **suscribir la app a
la cuenta**, que es el paso que más se olvida (sin esto Meta no manda nada):

```bash
curl -X POST "https://graph.facebook.com/v26.0/<WABA_ID>/subscribed_apps" \
  -H "Authorization: Bearer <TOKEN>"
```

### 8. Variables y despliegue (sistema)

En `.env.produccion` (están explicadas en `.env.example`):

```
WHATSAPP_PHONE_NUMBER_ID="…"
WHATSAPP_ACCESS_TOKEN="…"
WHATSAPP_BUSINESS_ACCOUNT_ID="…"
WHATSAPP_APP_SECRET="…"
WHATSAPP_WEBHOOK_SECRET="…"
WHATSAPP_BUSINESS_PHONE="+54 9 223 590-3118"
```

`./scripts/desplegar.sh`. La migración `0077_whatsapp_completo` tiene que estar
aplicada (el script migra antes de construir).

### 9. Probar (sistema, con la clienta)

`/admin/whatsapp/configuracion` → **Probar la conexión**. Tiene que dar todo en
verde: token, número (registrado y en la Cloud API), cuenta, webhook
suscripto. Desde el servidor, `mjbj whatsapp prueba` además prueba la URL
pública del webhook (ver «El día de la conexión»). Después:

1. Desde un celular, escribirle al número. Tiene que aparecer en la bandeja en
   un segundo y «Último aviso de Meta» tiene que tener la hora.
2. Contestar desde la bandeja: en el celular tienen que llegar el mensaje, y en
   la bandeja los dos tildes y después los azules.
3. **Mandar mensaje de prueba** a otro número que no escribió: sale con la
   plantilla `hello_world` que Meta crea en toda cuenta nueva.

### 10. Plantillas (la clienta carga, Meta aprueba)

Las plantillas se cargan en **WhatsApp Manager → Plantillas de mensajes →
Crear**, una por una, con:

- **Categoría: Utilidad** (*Utility*). Si Meta decide que es promoción, la
  aprueba como Marketing —más cara— y lo avisa; se puede apelar.
- **Nombre**: exactamente el de abajo, en minúsculas y con guion bajo.
- **Idioma: Español (ARG)** (`es_AR`).
- **Tipo de variable: Nombre** (*Name*), no número: el texto lleva
  `{{nombre}}`, `{{pedido}}`, y cada una pide un ejemplo, que va al lado.
- **Encabezado: Documento** en las que dicen «con el PDF» (se sube cualquier
  PDF de ejemplo).
- **Pie**: `Maderera Juan B. Justo`.

Después, en la configuración de la plataforma, **Traer de Meta**: muestra el
estado de cada una (en revisión, aprobada, rechazada con el motivo). La tarea
diaria y el webhook las mantienen al día solas.

| Nombre | Para qué | Texto | Ejemplos |
|---|---|---|---|
| `pedido_recibido` | Entra un pedido por la web | Hola {{nombre}}, recibimos tu pedido {{pedido}}. Te avisamos por acá cuando esté listo. Si tenés alguna duda, respondé este mensaje. | nombre: Marta · pedido: PED-1207 |
| `pedido_preparando` | El pedido pasa a Preparando | Hola {{nombre}}, ya estamos preparando tu pedido {{pedido}}. Te escribimos apenas esté listo. | nombre: Marta · pedido: PED-1207 |
| `pedido_listo` | Listo para retirar | Hola {{nombre}}, tu pedido {{pedido}} ya está listo para retirar en {{sucursal}}. El horario es {{horario}}. Si lo retira otra persona, avisanos por acá. | nombre: Marta · pedido: PED-1207 · sucursal: Casa Central, Av. Juan B. Justo 4153 · horario: de lunes a viernes de 8 a 16 y los sábados de 8 a 12 |
| `pedido_en_camino` | Sale el flete | Hola {{nombre}}, tu pedido {{pedido}} salió para la dirección de entrega. Si necesitás coordinar algo con el flete, respondé este mensaje. | nombre: Marta · pedido: PED-1207 |
| `pedido_entregado` | Se entregó | Hola {{nombre}}, entregamos tu pedido {{pedido}}. Si algo no llegó como esperabas, contanos por acá y lo resolvemos. | nombre: Marta · pedido: PED-1207 |
| `corte_listo` | Terminó un corte | Hola {{nombre}}, tu trabajo de corte {{corte}} está terminado y listo para retirar en {{sucursal}}. Cualquier consulta, respondé este mensaje. | nombre: Marta · corte: COR-0412 · sucursal: Aserradero |
| `presupuesto_enviado` (con el PDF) | Mandar un presupuesto pedido | Hola {{nombre}}, te mandamos el presupuesto {{presupuesto}} por {{total}} que nos pediste. Vale hasta el {{vence}}. Para confirmarlo o cambiar algo, respondé este mensaje. | nombre: Marta · presupuesto: PRE-0388 · total: $ 412.500 · vence: 24/10/2026 |
| `documento_adjunto` (con el PDF) | Factura, remito, recibo, resumen o plano | Hola {{nombre}}, te mandamos {{documento}}. Si tenés alguna duda, respondé este mensaje. | nombre: Marta · documento: el remito REM-0043 |
| `recibo_emitido` (con el PDF) | Se registró un pago | Hola {{nombre}}, registramos tu pago de {{importe}} y te mandamos el recibo {{recibo}}. Tu saldo en cuenta corriente quedó en {{saldo}}. Gracias. | nombre: Marta · importe: $ 150.000 · recibo: REC-0042 · saldo: $ 0 |
| `cheque_rechazado` | Un cheque no se acreditó | Hola {{nombre}}, el cheque {{cheque}} por {{importe}} no se pudo acreditar ({{motivo}}). El importe volvió a tu cuenta corriente. Escribinos por acá para ver cómo lo resolvemos. | nombre: Marta · cheque: Banco Provincia N.º 00123456 · importe: $ 230.000 · motivo: sin fondos |
| `recordatorio_saldo` | Recordar el saldo de la cuenta | Hola {{nombre}}, te recordamos que tu cuenta corriente tiene un saldo de {{saldo}} al {{fecha}}. Si ya lo pagaste, no hace falta que hagas nada. Para cualquier consulta, respondé este mensaje. | nombre: Marta · saldo: $ 412.500 · fecha: 14/10/2026 |
| `retomar_conversacion` | Contestar pasadas las 24 h | Hola {{nombre}}, te escribimos por la consulta que nos hiciste. ¿Seguimos por acá? | nombre: Marta |

El texto exacto vive en `lib/whatsapp/plantillas-base.ts`, con tests que
comprueban las reglas de Meta (ninguna variable al principio ni al final, ni
dos seguidas, todas con su ejemplo). Si se cambia allá, hay que cambiarlo acá y
en Meta.

`retomar_conversacion` es la que más riesgo tiene de que Meta la pase a
marketing; si pasa, conviene apelar o reescribirla mencionando la consulta
concreta.

### 11. Prender los avisos (la clienta decide)

En la configuración, uno por uno. Lo recomendado es **dejarlos apagados** y usar
el botón gratis (ver «Qué cuesta»); si se prende alguno, que sea **«Cuando
queda listo»** (el que más llamadas evita), con el tope configurado. Si el
cliente escribió hace menos de 24 h sale el texto común (editable); si no, la
plantilla.

## Coexistencia: lo que llega del teléfono

Con el número en coexistencia Meta manda tres webhooks más (hay que pedirle al
partner que los suscriba). La forma está tomada de la referencia oficial
(`…/whatsapp/webhooks/reference/smb_message_echoes`, `history` y
`smb_app_state_sync`, y la guía «Onboarding WhatsApp Business app users»):

- **`smb_message_echoes`**: lo que el personal manda desde la app. Cada ítem de
  `message_echoes[]` trae `from` (el negocio), `to` (el cliente), `id`,
  `timestamp`, `type` y el contenido. Entra en la conversación como saliente
  «Desde el teléfono · gratis», **no se cobra** (no suma al gasto), **no abre ni
  estira la ventana de 24 h** (solo un mensaje del cliente la abre) y pone los no
  leídos en cero. Un eco repetido no entra dos veces (mismo índice único del id).
  Un eco sin destinatario o sin id se descarta. También llegan `edit` y
  `revoke`: la burbuja cambia o dice «Se eliminó este mensaje». Aparece en la
  bandeja en vivo, como los demás.
- **`history`**: hasta seis meses de chats, en partes (`phase` 0, 1 y 2;
  `chunk_order`; `progress` hasta 100), con `threads[]` por cliente. Quién
  escribió se sabe comparando `from` con el número del negocio. Se importa sin
  duplicar, marcado como «del historial» (`importado`), **sin avisos ni push**,
  sin no leídos y sin abrir la ventana. Los adjuntos llegan como
  `media_placeholder` y, si son de las últimas dos semanas, después llega otro
  `history` con el archivo, que se baja. Si el negocio no compartió el
  historial llega el error 2593109 y queda en el registro. Meta da **24 horas**
  desde el alta para sincronizar el historial.
- **`smb_app_state_sync`**: la agenda del teléfono. Se usa para ponerle el
  nombre agendado a una conversación que no tenía; la ficha del cliente se
  encuentra sola por el teléfono. Las bajas de la agenda se ignoran.
- **`account_update`** con `PARTNER_REMOVED` (`PRIMARY_INACTIVITY`): Meta cortó
  la coexistencia porque el teléfono no abrió la app en ~14 días. Avisa al
  teléfono del admin.

Para probarlo:

```bash
npm run whatsapp:webhook -- eco --de 5492235550123 --texto "Te lo dejo separado"
npm run whatsapp:webhook -- eco --repetir            # entra uno solo
npm run whatsapp:webhook -- eco --sin to             # se descarta
npm run whatsapp:webhook -- eco-editado --original <wamid> --texto "Mejor el lunes"
npm run whatsapp:webhook -- eco-borrado --original <wamid>
npm run whatsapp:webhook -- historial --de 5492235550123 --repetir
npm run whatsapp:webhook -- historial-medio --id wamid.HISTORIAL-3
npm run whatsapp:webhook -- historial-rechazado
npm run whatsapp:webhook -- agenda --de 5492235550123 --nombre "Marta (obra Alem)"
npm run whatsapp:webhook -- coexistencia-cortada
```

o con el simulador: `curl -X POST localhost:3199/_simulador/entrante -d
'{"tipo":"eco","de":"5492235550123","texto":"…"}'` (también `historial` y
`agenda`).

## Consentimiento

La política de WhatsApp pide que la persona haya aceptado recibir mensajes de
la empresa (puede ser un consentimiento general, no específico de WhatsApp) y
obliga a respetar cualquier pedido de no recibir más. Lo que hace la
plataforma: BAJA/ALTA por WhatsApp, la baja desde la conversación, y la lista
de bajas en la configuración. Lo que conviene sumar en el sitio (decisión de la
clienta): una línea en el checkout del tipo *«Te avisamos por WhatsApp cuando
tu pedido esté listo»*.

## Probar sin Meta

```bash
npm run whatsapp:simulador       # la Graph API de mentira, en el 3199
```

Y la aplicación con las variables del simulador (están comentadas en
`.env.example`). El simulador acepta envíos, subidas y descargas de archivos,
lista las plantillas de `plantillas-base.ts` (una «en revisión») y, después de
cada envío, **le manda a la aplicación los estados por el webhook, firmados**.
Para hacer fallar cosas:

```bash
curl -X POST localhost:3199/_simulador/error -d '{"codigo":131047}'          # fuera de la ventana
curl -X POST localhost:3199/_simulador/error -d '{"codigo":190}'             # token vencido
curl -X POST localhost:3199/_simulador/error -d '{"codigo":131026,"tarde":true}'  # sale y no llega
curl -X POST localhost:3199/_simulador/entrante -d '{"tipo":"imagen","de":"5492235550123"}'
```

Y para mandarle al webhook los payloads de la documentación, firmados:

```bash
npm run whatsapp:webhook -- verificar
npm run whatsapp:webhook -- texto --de 5492235550123 --texto "Hola" --repetir
npm run whatsapp:webhook -- texto --firma-mala      # 401
```

Los payloads están en `tests/fixtures/whatsapp/payloads.ts`, con la forma
exacta de Meta (incluido el BSUID de 2026, ver abajo), y los usan también los
tests.

## Cosas de Meta que conviene saber

- **Versión de la API**: la plataforma usa `v26.0` (la vigente; la v24 vive
  hasta febrero de 2028). Se cambia con `WHATSAPP_GRAPH_VERSION`.
- **Usuarios sin número (BSUID)**: desde abril de 2026 WhatsApp admite nombres
  de usuario, y Meta manda un identificador propio (`AR.…`). Si alguien con
  nombre de usuario escribe sin haber hablado con la maderera en los últimos
  30 días, **el webhook llega sin su teléfono**. La bandeja lo recibe igual
  («WhatsApp no comparte su número») y le contesta por ese identificador.
- **Límite de mensajes**: es del portafolio, no del número; cuenta personas
  distintas a las que se les escribe primero en 24 h (250 sin verificar, 2.000
  verificado, después 10.000, 100.000 e ilimitado). Contestar no cuenta.
- **Calidad del número**: si muchos clientes bloquean o marcan como spam, baja
  (verde → amarilla → roja) y Meta puede bajar el límite. La plataforma avisa
  al teléfono del admin si llega ese aviso.
- **Reintentos**: si el webhook no contesta, Meta reintenta durante 7 días. La
  plataforma contesta en milisegundos y procesa en la cola; un mensaje repetido
  no se duplica.
- **Adjuntos**: Meta acepta fotos JPG/PNG de hasta 5 MB, videos y audios de
  hasta 16 MB y documentos de hasta 100 MB (la plataforma limita a 25 MB, el
  tope de Caddy). Lo que llega se puede volver a pedir a Meta durante 7 días;
  la bandeja reintenta sola y tiene un botón.
- **El 9 de los celulares**: la bandeja guarda todo como `549` + característica
  + número, y reconoce la ficha aunque el teléfono esté cargado con 0, 15, +54
  o sin característica (asume 223). Ver `lib/whatsapp/numeros.ts`.
