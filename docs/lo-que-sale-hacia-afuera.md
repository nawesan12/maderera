# Lo que sale hacia afuera

Todo lo que el sistema le manda a alguien de afuera —correos, plantillas de
WhatsApp, PDF y avisos al teléfono—, mirado como lo recibe la persona: un
cliente de 60 años, un carpintero apurado, la dueña. Revisado el 22/12/2026
con datos de verdad, sin mandar nada.

## Cómo se revisa (y cómo repetirlo)

Tres pruebas arman todo lo que sale y fallan si algo se rompe:

| Prueba | Qué arma | Falla si |
|---|---|---|
| `backend/cmd/mjbj/salientes_test.go` (`TestLoQueSaleHaciaAfuera`) | Los 51 correos, cada variante (retiro y envío, con saldo y en cero, con CAE y sin, etc.) | queda `{{…}}`, `%s`, `undefined`, `null`, `NaN`; un «Hola Hola» o «Hola ¿…?,»; un importe «A consultar»; un nombre interno («FACTURA_B»); un enlace a una pantalla que no existe en `app/`, sin su token, sin https o con un correo en la URL; un enlace del HTML que falta en el texto plano; el pie sin las sucursales |
| `backend/internal/whatsapp/salientes_test.go` | Las 12 plantillas base con los valores que les pone el sistema | no cumplen las reglas de Meta (variable al principio o al final, dos seguidas, sin ejemplo, ejemplo con salto, categoría que no es UTILITY, más de 1024 caracteres), el sistema no llena alguna variable, o el mensaje queda con `{{`, `-$` o `null`; el texto común de un aviso usa una variable que su plantilla no tiene |
| `backend/internal/pdf/salientes_test.go` | Todos los casos golden de PDF más el presupuesto de corte y la orden de pago | el texto del PDF trae algo sin reemplazar, `$ -` o un acento roto (`Ã`, `Â`, `�`) |

Para mirarlos:

```sh
cd backend
MJBJ_SALIENTES=/tmp/salientes nice go test -p 1 -count=1 -run TestLoQueSaleHaciaAfuera ./cmd/mjbj/
MJBJ_SALIENTES=/tmp/salientes nice go test -p 1 -count=1 -run TestLasPlantillasCumplenConMeta ./internal/whatsapp/
MJBJ_SALIENTES=/tmp/salientes nice go test -p 1 -count=1 -run TestLosPapelesNoTraenNadaRoto ./internal/pdf/
```

Deja cada correo en `.html` y `.txt` (con el asunto arriba), un `indice.tsv`,
cada plantilla de WhatsApp en `whatsapp-<nombre>.txt` y cada PDF. Los correos
se miraron con Playwright a 375 y 640 px en tres modos: claro, oscuro
(`prefers-color-scheme: dark`) e **invertido** (lo que hacen Gmail y Outlook
al forzar el modo oscuro: `filter: invert(1) hue-rotate(180deg)` sobre todo
menos las fotos). Los PDF, con `pdftoppm` a 70 ppp.

Las capturas quedan en `.playwright-mcp/salientes/` (no se versiona):
`antes/` y `despues/` con `<correo>-<ancho>-<modo>.png`, `despues-gmail/` con
la inversión forzada aunque el correo pida no invertirse, y `pdf/`.

## Inventario

### Correos al cliente

Salen por `avisos.Despachar` (quedan en `notifications_log`, se apagan y se
les cambia el asunto en **/admin/avisos**, un rebote temporal se reintenta a
los 2 minutos). Los que no tienen fila en /admin/avisos (o la tienen vacía)
salen con el asunto propio del aviso, que ya trae el número («Pedido PED-1207
recibido»). Remitente: `EMAIL_REMITENTE` («Maderera Juan B. Justo»), con
la dirección del usuario SMTP.

| Evento | Cuándo sale | Asunto que llega (el de /admin/avisos + el número) | Botón → |
|---|---|---|---|
| `pedido_recibido` | Entra un pedido del sitio | Recibimos tu pedido · PED-1207 | `/pedido/<n>?t=<token>` |
| `preparando`, `listo`, `en-camino`, `entregado`, `cancelado` (y «vencido») | El pedido cambia de estado; el «listo» de un envío dice «sale para la entrega» | Tu pedido está listo para retirar · PED-1207 (envío: Tu pedido está listo · PED-1207) | `/pedido/<n>?t=` |
| `pago_acreditado` | Se acredita el pago de un pedido o de deuda sin recibo | Recibimos tu pago · PED-1207 | el pedido o `/mi-cuenta/cuenta-corriente` |
| `pago_rechazado` | La transferencia informada de un pedido no está | No pudimos acreditar tu pago · PED-1207 | `/pedido/<n>?t=` |
| `transferencia_rechazada` | La de la cuenta corriente no se acredita | No pudimos acreditar tu transferencia | `/mi-cuenta/movimientos` |
| `presupuesto_recibido` | Pide un presupuesto en el sitio (express si es profesional) | Recibimos tu pedido de presupuesto · P-388 | — |
| `presupuesto_listo` | El presupuesto pasa a «enviado» (con el PDF) | Tu presupuesto está listo · P-388 | `/mi-cuenta/presupuestos` |
| `remito_para_firmar` | Sale un remito para firmar con el dedo (retiro o envío) | Firmá el remito de tu retiro · REM-0043 (envío: Firmá el remito de tu entrega) | `/firmar/<token>` |
| `remito_firmado` | Se firma el remito: la constancia, sin precios | Constancia de entrega · REM-0043 | `/pedido/<n>?t=` |
| `recibo_emitido` | Se registra un cobro (con el PDF) | Tu recibo de pago · REC-0042 | `/mi-cuenta/movimientos` |
| `cheque_rechazado` | Un cheque no se toma, lo rechaza el banco o se devuelve | No pudimos tomar tu cheque · … / Un cheque tuyo fue rechazado · Cheque Banco … N° … / Te devolvimos un cheque · … | `/mi-cuenta/movimientos` |
| `factura_emitida` | Se autoriza el comprobante en ARCA (con el PDF) | Tu comprobante · Factura B 0003-00001234 | `/mi-cuenta/comprobantes` |
| `comprobante_renumerado`, `comprobante_dado_de_baja` | Un comprobante sin CAE cambia de número o se da de baja | Tu comprobante X ahora es Y / El comprobante X quedó sin efecto | `/mi-cuenta/comprobantes` |
| `resena_pedida` | A los días de entregado, una vez, con baja | ¿Qué te pareció tu compra? | `/pedido/<n>?t=#opinar` |
| `enlace_ingreso`, `verificar_correo`, `clave_personal` | Pide entrar sin contraseña, se registra, el personal olvidó la clave | Tu link para entrar / Confirmá tu correo / Elegí una contraseña nueva | `/entrar/<token>`, `/entrar/clave/<token>` |
| `invitacion_portal`, `invitacion_cuenta`, `clave_personal` (alta) | El panel le abre la cuenta a un cliente; el titular invita a alguien; alta del personal | Tu cuenta en la maderera / Julián te invitó a la cuenta de … / Elegí tu contraseña | `/entrar/…` |
| `solicitud_profesional`, `profesional_aprobado`, `profesional_rechazado` | La solicitud de acceso profesional y su respuesta | Recibimos tu solicitud… / Tu acceso profesional está activo / Sobre tu solicitud… | `/catalogo` o `/entrar/<token>` |
| `inscripcion_evento`, `recordatorio_evento` | Se anota a un evento; el día anterior | Quedaste anotado / Mañana te esperamos | `/eventos/<slug>` |
| `lista_moldava` | Desde la ficha del cliente mayorista (con el PDF) | Lista de precios de Moldava al 22/12/2026 | — |
| campaña | La manda el panel (con `List-Unsubscribe` de un clic) | El de la campaña | el que elijan; baja en `/baja` |

### Correos a la maderera

| Qué | A quién | Cuándo |
|---|---|---|
| Consulta desde `/contacto` | La casilla (`CONTACTO_CASILLA`), Responder-A quien escribió | Al mandar el formulario |
| «¿Me lo consiguen?» | La casilla | Alguien buscó algo que no hay |
| Bajaron el catálogo de Moldava (uno por descarga y el informe semanal) | Los mails del informe, o la casilla | Cada descarga; los lunes |
| Certificado de ARCA por vencer o vencido | Los admins | A 30, 7 y 1 día, y el día |
| El vigía (respaldo, correo, WhatsApp… caídos o de vuelta) | Los admins y `VIGIA_CORREOS` | Cuando cambia el estado |

### WhatsApp (plantillas que van a Meta)

Doce, todas **UTILITY**, `es_AR`, variables con nombre, pie «Maderera Juan B.
Justo». El texto vive en `lib/whatsapp/plantillas-base.ts`
(`backend/internal/whatsapp/plantillas_base.json` lo copia). Los avisos
automáticos nacen apagados; dentro de las 24 h sale el texto común del aviso.

| Plantilla | Cuándo | PDF |
|---|---|---|
| `pedido_recibido`, `pedido_preparando`, `pedido_listo`, `pedido_en_camino`, `pedido_entregado` | El pedido cambia de estado (o a mano desde la bandeja) | — |
| `corte_listo` | El aserradero termina un corte | — |
| `presupuesto_enviado` | Se manda un presupuesto | sí |
| `documento_adjunto` | Factura, remito, recibo, resumen o plano, a mano | sí |
| `recibo_emitido` | Se registra un pago | sí |
| `cheque_rechazado` | El banco rechaza un cheque (el no aceptado va solo por correo) | — |
| `recordatorio_saldo` | A mano, el saldo de la cuenta corriente | — |
| `retomar_conversacion` | Contestar pasadas las 24 h | — |

Todas cumplen las reglas de Meta (la prueba lo verifica). Sin botones.

### PDF

| Documento | A quién | Por dónde |
|---|---|---|
| Comprobante (factura, NC, ND, con QR y CAE) | Cliente | Correo, WhatsApp, Mi cuenta |
| Presupuesto | Cliente | Correo, WhatsApp, Mi cuenta |
| Presupuesto de corte | Quien arma un corte en el sitio | Descarga |
| Remito (con la firma) | Cliente | WhatsApp, panel |
| Recibo | Cliente | Correo, WhatsApp, Mi cuenta |
| Resumen de cuenta | Cliente | WhatsApp, panel |
| Lista de precios (y la de Moldava) | Profesional, mayorista | Mi cuenta, correo |
| Plano de corte | Cliente | WhatsApp, `/corte/c/<token>` |
| Orden de pago, certificado de retención | Proveedor | Panel (imprime o manda) |
| Hoja de corte, cartel de precios, reporte de ventas, reposición | Adentro | Panel |

### Avisos al teléfono (push)

Solo al personal (el panel instalado), nunca a clientes: 42 avisos (venta
nueva, pago acreditado, presupuesto aceptado, consultas, WhatsApp que pasa a
una persona, topes de WhatsApp, certificado, vigía, campaña que no salió…).
Llevan título, cuerpo y una pantalla del panel; todas las pantallas a las que
llevan existen.

## Lo encontrado y arreglado

| # | Qué | Quién lo veía | Arreglo | Capturas |
|---|---|---|---|---|
| 1 | La lista de Moldava decía **«Hola Hola Marta,,»** | Cliente mayorista | El saludo va solo con el nombre | `antes/lista-moldava-375-claro.png` → `despues/…` |
| 2 | La consulta del sitio decía **«Hola Pedido de presupuesto,»**; «¿Me lo consiguen?», **«Hola ¿Me consiguen…?,»**; el catálogo, **«Hola Pidió el catálogo de Moldava,»** | La maderera | Sin saludo; el motivo va al título y a los datos | `antes/casilla-consulta-640-claro.png`, `antes/casilla-conseguir-375-claro.png` → `despues/…` |
| 3 | La factura llegaba como **«Tu comprobante FACTURA_B 0003-00001234»** | Cliente | «Factura B 0003-00001234», como el renumerado y la baja | `antes/factura-emitida-375-claro.png` → `despues/…` |
| 4 | Recibo de una cuenta saldada: **«Saldo de tu cuenta: A consultar»** | Cliente | `email.Monto`: «$ 0» | `antes/recibo-saldo-cero-375-claro.png` → `despues/…` |
| 5 | Los importes de recibos, pagos, cheques y comprobantes se redondeaban a pesos: el recibo de $ 150.000,50 decía «$ 150.001» (el PDF dice lo otro) | Cliente | Con centavos, como el PDF | `despues/recibo-con-saldo-375-claro.png` |
| 6 | Pago acreditado: **«Medio: account_money»** (o «mercado_pago», «credit_card»: la clave de la base o de Mercado Pago) | Cliente | «Mercado Pago», «Tarjeta de crédito»… | — |
| 7 | La constancia de entrega llevaba a `/mi-cuenta/pedidos/<n>`: a quien compró sin cuenta lo mandaba a ingresar | Cliente del mostrador | Lleva al seguimiento con el token del pedido | `despues/remito-firmado-parcial-*.png` |
| 8 | Los asuntos sembrados en /admin/avisos no llevan número: **todos los pedidos llegaban como «Recibimos tu pedido»** (Gmail los junta en una sola conversación), los recibos «Tu recibo de pago», las facturas «Tu comprobante» | Cliente | El asunto de /admin/avisos (sembrado o editado) suma el número: «Recibimos tu pedido · PED-1207», «Tu comprobante · Factura B …» | — |
| 9 | El botón: blanco sobre el naranja de marca, **3,1:1** (no llega a AA para 15 px) | Todos | El naranja de acción del sitio (`--accion`, #CF4700): 4,6:1 | `antes/pedido-recibido-375-claro.png` → `despues/…` |
| 10 | En modo oscuro, Apple Mail y Outlook invertían el correo: la franja de la marca pasaba a gris claro y el botón quedaba con letras negras | Todos | `color-scheme: light only` (meta y CSS). Gmail no lo lee e invierte igual: se sigue leyendo (ver `despues-gmail/`) | `antes/pedido-recibido-375-invertido.png` → `despues/…` |
| 11 | El certificado de ARCA ya vencido decía «**vence** el 20/12/2026» | Admins | «venció el» | `despues/admin-certificado-vencido-*.png` |
| 12 | El recordatorio del evento: «Te esperamos 14 de enero…» | Profesional | «Te esperamos el 14 de enero…» | — |
| 13 | WhatsApp `recibo_emitido` con saldo a favor: **«Tu saldo quedó en -$ 37.600»** (se lee como deuda) | Cliente | El valor dice «$ 37.600 a tu favor» (cambia el valor, no la plantilla) | `whatsapp-recibo_emitido.txt` |
| 14 | WhatsApp `documento_adjunto` de una nota de crédito: «te mandamos **la factura** 0003-…» | Cliente | «la nota de crédito B 0003-…» | — |
| 15 | Presupuesto de corte: «traé este presupuesto **a Aserradero** (Diagonal Canosa 61, Mar del Plata)», sin teléfono | Quien arma un corte | «al Aserradero (Diagonal Canosa 61, Mar del Plata · 223 506-0817)» | `pdf/presupuesto-de-corte-antes-1.png` → `pdf/presupuesto-de-corte-despues-1.png` |
| 16 | `docs/WHATSAPP.md` tenía otro texto de `documento_adjunto` que el código («…de tu compra en la maderera.») | Quien carga las plantillas en Meta | El documento dice lo del código | — |

Los golden contra el TS siguen comparando byte a byte: `email.ComoElTS`
vuelve al naranja de marca, sin el meta del modo oscuro y con los importes
redondeados mientras dura la prueba.

## Plantillas de WhatsApp que hay que volver a aprobar en Meta

**Ninguna.** No cambió el texto de ninguna plantilla: los arreglos 13 y 14
cambian los valores que se mandan, no lo aprobado.

Una a verificar: si la clienta cargó `documento_adjunto` copiándola de
`docs/WHATSAPP.md` antes de este cambio, en Meta dice «te mandamos
{{documento}} **de tu compra en la maderera**.». El envío sale igual (Meta
arma el texto con lo que aprobó; el sistema solo manda los valores), pero la
vista previa del panel no va a coincidir con lo que lee el cliente. Mirar en
**Configuración de WhatsApp → Traer de Meta** cuál quedó; si es la vieja,
alcanza con dejarla (no hace falta volver a aprobar nada) o cambiar
`plantillas-base.ts` para que la vista previa coincida.

## Lo que quedó como está (y por qué)

- **El enlace de baja lleva el correo en base64** (`/baja?e=<correo>&t=<firma>`):
  es reversible, o sea un dato personal en la URL. Está firmado (nadie da de
  baja a otro) y es la URL de afuera que no cambia (los correos ya mandados
  la tienen, y `List-Unsubscribe` la usa). Pasarlo a un token opaco pide
  guardar los tokens y mantener la vieja; queda anotado.
- **El horario del «listo» por correo está escrito en la plantilla** («lunes a
  viernes de 8 a 16, sábados de 8 a 12»): si la clienta lo cambia en
  Teléfonos y horarios, el WhatsApp lo toma y el correo no.
- **El horario en WhatsApp sale como está cargado** («Lun a Vie 8:00-16:00 ·
  Sáb 8:00-12:00»): se entiende, pero «de lunes a viernes de 8 a 16» se lee
  mejor. Cambiarlo toca el golden contra el TS de `DatosDeSucursal`.
- **La unidad no se pluraliza en los renglones** del correo («18 corte»):
  viene así de la base.
- El panel de **/admin/avisos** muestra el asunto sin el número («Recibimos tu
  pedido»); al cliente le llega con el número al final.

## Lo que no se pudo ver

- **El ticket del mostrador** (`/ticket/[id]`, 80 mm): se revisó el 23/12, ver
  «Lo que se imprime» abajo.
- **Cómo lo muestran los clientes de correo de verdad** (Gmail, Outlook, Mail
  del iPhone): se simuló con Playwright; no se mandó nada.
- **El estado real de las plantillas en Meta**: `plantillas_base.json` las da
  por aprobadas y sin `metaId`; el número de producción es el de prueba.
- **Los PDF con el emisor real**: los casos golden usan un emisor de prueba
  (Av. Juan B. Justo 5678, CABA); el real sale de la configuración.

## Lo que se imprime

Lo que sale por la impresora desde el navegador, revisado el 23/12/2026 con
`next dev` y la API locales y datos de prueba realistas: una venta de mostrador
con 6 renglones de nombres largos, descuento, pago partido (efectivo con
vuelto, débito con lote y cupón, cuenta corriente) y acopio; un corte de 25
piezas en 3 placas; un remito parcial; un viaje de reparto con dos paradas;
una factura A del simulador (punto de venta 9999) y una cuenta corriente con
seis movimientos. Cada hoja se armó con `page.pdf()` de Playwright con
`emulateMedia({ media: 'print' })` y `preferCSSPageSize` (lo que hace el
diálogo de Chrome: el `@page` manda), y el ticket además a 58 mm y en A4 sin
`@page`, como lo haría una impresora que lo ignora.

### Inventario

| Hoja | Ruta | Papel | Quién la abre |
|---|---|---|---|
| Ticket del mostrador | `/ticket/[id]` (redirige a la factura si la venta tiene una viva) | Rollo térmico 80 mm (o 58): columna de 72 mm como mucho, sin `size` | Quien entra a Pedidos |
| Ticket sin conexión | `/ticket/local?clave=` (IndexedDB) | El mismo componente (`components/impresion/ticket.tsx`) | El mostrador sin internet |
| Cierre de caja | `.cierre-impreso` dentro de `/mostrador` (caja) | Rollo térmico, misma página que el ticket | Caja |
| Comprobante (factura, NC, ND) | `/comprobante/[id]` | A4, 12 mm (página `hoja-a4`) | Personal y el cliente, el suyo |
| Remito | `/remito/[id]` | A4, 12 mm | Personal (no el aserradero) y el cliente |
| Resumen de cuenta | `/cuenta/[id]` | A4, 12 mm | Personal y el cliente |
| Hoja de corte (la secuencia para la seccionadora) | `/hoja-de-corte/[id]` | A4, 10 mm (`components/cortes/hoja-de-corte.tsx`) | Personal |
| Plano de corte | `/plano/[id]` | A4, 10 mm (`components/cortes/plano-impreso.tsx`) | Personal |
| Etiquetas de las piezas del corte | `/etiquetas/[id]` | Grilla sobre A4 | Personal |
| Etiquetas de medidas (góndola, con código de barras y precio al día) | `/etiquetas-de-medidas?m=…&formato=a4\|rollo` | Plancha A4 3 × 7 (63,5 × 38,1) o rollo 50 × 25 mm | Stock |
| Etiquetas de retazos | `/etiquetas-de-retazos?ids=…` | Igual que las de medidas | Stock |
| Hoja de ruta del chofer (con QR del recorrido en Maps) | `/hoja-de-ruta/[id]` | A4, 12 mm | Reparto |
| Planilla de carga | `/hoja-de-carga/[id]` | A4, 12 mm | Reparto |
| Traslado entre sucursales | `/admin/stock/traslados/[id]` (`.hoja-sola`) | La hoja del panel sin menú | Stock |
| Manual de uso | `/manual` (y por puesto) | A4 | Todos |

El cartel de precios, la lista de precios, el presupuesto, el recibo y el resto
de los PDF los arma Go (sección «PDF», arriba); no se imprimen desde HTML.

### Lo encontrado y arreglado

| # | Qué | Arreglo | Capturas (`.playwright-mcp/impresiones/`) |
|---|---|---|---|
| 1 | **El ticket salía en A4.** `globals.css` (que se carga en todas las pantallas) tenía dos `@page` sueltos: el de la factura (`size: A4; margin: 12mm`) y el del ticket (`size: 80mm auto`, que no es CSS válido: Chrome lo descartaba). Quedaba la A4 para todo; con una térmica, Chrome manda la A4 y el driver la achica a un tercio. | Páginas con nombre puestas en el `body` (`body:has(.ticket-hoja) { page: ticket }`): la del ticket sin `size` (el papel lo pone el driver, 80 o 58 mm) y 4 mm de margen; el cierre de caja usa la misma | `antes/ticket-80mm-1.png` (PDF de 210 mm) → `despues/ticket-80mm-1.png` (80 mm) |
| 2 | **La factura, el remito y el resumen salían con 4 mm de margen** (el del ticket, que venía después en el CSS, le ganaba al de 12 mm): muchas láser no imprimen a menos de 5 mm del borde | Página `hoja-a4` (A4, 12 mm) | `antes/comprobante-1.png` → `despues/comprobante-1.png` |
| 3 | Con la página con nombre en la hoja y no en el `body`, lo que Next pone después (anunciador de rutas, avisos) caía en otra página: **una hoja en blanco al final** (se vio en la primera versión del arreglo) | El nombre va en el `body` | — |
| 4 | Ticket: **la leyenda «Documento no válido como factura» y el WhatsApp a 10 px (7,5 pt)**, lo más chico del papel | 12 px (9 pt) | `despues/tickets.png` |
| 5 | Ticket: el detalle de cada renglón en **gris #555** y los separadores en **#999**: la térmica los trama o no los marca | Negro (#1a1a1a); el detalle se distingue por ir sin negrita | idem |
| 6 | Ticket a 58 mm: **el «−» del descuento en un renglón y el número en otro**; el importe del renglón pegado a la descripción | Los importes no se parten; 2 mm entre descripción e importe; el nombre del cliente sí se parte | `antes/ticket-58mm-1.png` → `despues/ticket-58mm-1.png` |
| 7 | Ticket: **sin CUIT ni condición frente al IVA** de quien vende (el tipo los tenía; el papel no los imprimía y la página pasaba `cuit: null`) | Razón social, CUIT y condición de la configuración fiscal (la fuente de la factura). Si no contesta, sale sin esa línea | idem |
| 8 | **El plano de corte imprimía «Imprimir» y «Hoja de corte»**: el contenedor llevaba `display: flex` en línea, que le ganaba al `.no-imprimir` | Clase propia y `display: none !important` en papel | `antes/chico/hc-b.png` (página 1 del plano) → `despues/plano-1.png` |
| 9 | **Remito: «8 .5 m2»** en lo que queda en acopio (el número crudo, con punto) | Con coma, como la tabla de arriba | `antes/remito-1.png` → `despues/remito-1.png` |
| 10 | **Resumen de cuenta desarmado**: el título «Resumen de cuenta» caía en la columna del medio de una grilla de tres pensada para la letra de la factura; el cliente salía alineado a la derecha como parte del encabezado; «Antigüedad de la deuda» pegado al saldo | Cabecera de dos columnas, el cliente en su recuadro y aire antes de la antigüedad | `antes-cuenta/cuenta-1.png` → `despues/cuenta-1.png` |
| 11 | Factura: la cantidad **«18,5 m2» en dos renglones** | Sin cortar | `despues/comprobante-1.png` |
| 12 | Planilla de carga: **«1 10 m2»** (paradas y total pegados) | Aire entre las columnas | `antes/chico/c.png` → `despues/hoja-de-carga-1.png` |
| 13 | El fondo crema del sitio quedaba debajo del ticket, del cierre y de la última hoja del corte y del plano (con «gráficos de fondo» encendido) | Blanco en papel | `despues/tickets.png`, `despues/hoja-de-corte-10.png` |
| 14 | El plano de corte no tenía `@page` propio: vivía del margen de 4 mm que se colaba del ticket, y sin él el dibujo iba de borde a borde | A4 con 10 mm, como la hoja de corte | `despues/plano-1.png` |

La prueba `tests/lo-que-se-imprime.test.ts` lee `globals.css` y los
componentes: falla si vuelve un `@page` sin nombre, un `size` inválido, una
página con nombre que no se usa o que no va en el `body`, la barra del ticket
en el papel, un tamaño de letra del ticket bajo 12 px, un gris en su texto o
sus líneas, o un `.no-imprimir` con el `display` en línea.

### Lo que se miró y está bien

- **Ticket**: «Documento no válido como factura» y «Precios finales con IVA
  incluido · Ley 27.743»; fecha en hora argentina (`22/12/26, 20:47` para una
  venta de las 23:47 UTC); montos con formato argentino; ANULADA grande
  arriba; número provisorio; pago partido renglón por renglón con lote y
  cupón; recibido y vuelto contra la parte en efectivo; «Quedan $ … en
  cuenta corriente»; acopio; el corte con sus piezas. No imprime la barra ni
  el botón.
- **Factura A** (simulador): razón social, domicilio, CUIT, condición frente al
  IVA, letra con código, punto de venta y número, fecha, receptor con CUIT y
  condición, neto e IVA discriminados, CAE y vencimiento, QR. Los ingresos
  brutos y el inicio de actividades salen cuando están cargados en /admin/arca
  (en la base de desarrollo están vacíos).
- **Remito parcial**: «Remito de entrega parcial», lo que sale y lo que queda en
  acopio, la condición de pago sin precios, la firma con aclaración y
  documento en blanco para el papel, «Documento no válido como factura».
- **Hoja de corte**: cada placa con su dibujo arriba y la secuencia después;
  ningún paso partido entre dos hojas (`break-inside: avoid`). 3 placas, 10
  hojas: la secuencia de cada placa empieza en hoja nueva.
- **Etiquetas**: las de las piezas marcan con línea gruesa los lados con canto;
  las de medidas, A4 3 × 7 y rollo 50 × 25 (una por página, tamaño exacto), con
  precio, «al 23/12» y el código de barras completo dentro de la etiqueta.
- **Hoja de ruta y planilla de carga**: A4, cada parada entera en una hoja, QR,
  lugar para firma, aclaración y hora.
- Ninguna hoja imprime el menú ni botones (salvo el plano, arreglado).

### Lo que no se pudo ver

- **Una térmica de verdad.** Se simuló con PDF de 80 y 58 mm. El papel lo
  pone el driver: hay que elegir en la impresora un tamaño de rollo (80 × 297 o
  «continuo») y, en Chrome, márgenes «predeterminados» y sin encabezados ni
  pies de página. Con un papel de 80 × 297 un ticket largo (6 renglones con
  nombres largos) puede pasar a una segunda hoja; la leyenda y el WhatsApp
  quedan juntos.
- **Que un lector lea el código de barras** de las etiquetas impresas (se ve
  completo y con margen, pero no se escaneó). Las etiquetas de retazos no se
  imprimieron: la base de desarrollo no tiene retazos (usan el mismo formato
  que las de medidas).
- **El ticket sin conexión** (`/ticket/local`): sale con el mismo componente,
  pero sin CUIT (la caja no tiene la configuración fiscal guardada).
- **El traslado entre sucursales**: no hay traslados en la base de desarrollo;
  sus reglas de impresión (`.hoja-sola`) no cambiaron.
- **Impresoras que ignoran `@page`**: el ticket queda en una columna de 72 mm
  arriba a la izquierda de la A4 (`antes/ticket-a4-1.png`, `despues/` igual).
