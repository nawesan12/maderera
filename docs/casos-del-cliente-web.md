# 25 casos del cliente que entra al sitio

Los casos de la dueña, las objeciones de los empleados y el bot ya se cubrieron. Esto es el otro lado del mostrador: la persona que entra al sitio público desde el celular. Puede ser un carpintero, un particular que arregla la casa, una arquitecta, un profesional con cuenta o alguien que vio un aviso.

Cada caso dice quién es, qué quiere hacer, qué le pasaba en el sitio y qué se cambió. Un caso está cubierto si se resuelve desde el teléfono (375 px), en modo claro y oscuro, sin pasar por textos explicativos. Todo texto nuevo se edita en **Textos y fotos del sitio**.

La tienda puede estar apagada. En ese caso el sitio vende por presupuesto y WhatsApp, y cada caso respeta eso: nada de lo nuevo muestra un precio o un carrito que la tienda apagada esconde.

---

## A. Buscar y encontrar

### 1. «Fibrofácil» con mayúscula y tilde
**Quién:** un carpintero que escribe desde el celular, y el teclado le pone la mayúscula y la tilde.
**Hoy:** el buscador ya lo pasa a minúsculas y le saca las tildes antes de buscar (`NormalizarBusqueda`). «Fibrofácil» es el MDF, «multilaminado» el fenólico y «durlock» la placa de yeso.
**Cambio:** ninguno. La prueba `TestBusquedasDelCliente` ya cubre «Fenólicos», «fibrofacil» y «durlock».

### 2. «Placa de fibrofácil», «plancha de chapadur»
**Quién:** un particular que nombra la forma además del material.
**Hoy:** cada palabra tiene que aparecer en el producto. «Plancha» no figura en ningún lado, así que la búsqueda daba cero aunque el material existiera.
**Cambio:** en la segunda vuelta (la que corre solo si la primera no encontró nada), «placa», «plancha» y «tablero» no frenan si al lado hay otra palabra. Solo se toca la búsqueda del sitio: el bot no usa esa vuelta.

### 3. Busca algo que no hay
**Quién:** alguien que busca un producto que la maderera no trabaja.
**Hoy:** la grilla vacía ofrece «Preguntar por WhatsApp», con el mensaje «Busco … y no lo encontré en el sitio» ya armado, y «Pedinos que lo consigamos».
**Cambio:** ninguno.

### 4. ¿Hay en la sucursal cerca de casa?
**Quién:** un particular que quiere retirar hoy.
**Hoy:** con el stock a la vista, la ficha dice «Hay», «Quedan pocas» o «Sin stock» por sucursal. Para saber dónde queda la sucursal había que salir y buscarla.
**Cambio:** el nombre de cada sucursal en la ficha lleva a su página, con la dirección, el horario y cómo llegar. Con el stock oculto, la lista no se muestra y `/stock` vuelve al catálogo, igual que antes.

### 5. Qué placa sirve para el baño o para afuera
**Quién:** alguien que arregla el baño y no sabe qué placa aguanta la humedad.
**Hoy:** la ficha muestra **Usos** y **Cuidados** tal como los cargó la maderera, sin consejos inventados. El buscador no miraba esos campos, así que «melamina baño» no encontraba nada.
**Cambio:** en la segunda vuelta, el buscador también mira **Usos**. «Melamina baño» o «fenólico exterior» encuentran lo que la maderera cargó para ese uso. Si nadie lo cargó, no aparece.

### 6. Compara dos placas
**Quién:** una arquitecta que duda entre melamina y MDF para un placard.
**Hoy:** no hay un comparador lado a lado. Se compara con la grilla ordenada por precio, con la ficha técnica (todas las medidas con su espesor, material y terminación) y con «Otras de la categoría», que trae la ficha.
**Cambio:** ninguno. Un comparador es una pantalla nueva y no se hizo en esta tanda.

## B. Precios, cuenta y profesional

### 7. Precio con IVA para factura A
**Quién:** un carpintero que compra a nombre de su taller.
**Hoy:** el precio grande es el final con IVA, y debajo dice «Sin impuestos nacionales» (ley 27.743), que sale de la misma cuenta que la factura. En el presupuesto por escrito no había dónde decir que lo necesitaba con factura A.
**Cambio:** el presupuesto por escrito suma el motivo «Necesito factura A (el CUIT va en las notas)», y quien cotiza lo lee como «Factura A». Los cinco motivos se editan desde Textos y fotos del sitio.

### 8. El profesional no ve su precio porque no entró
**Quién:** un profesional con lista propia que llega a una ficha desde Google.
**Hoy:** el cartel «Estos son los precios de público. Si tenés cuenta, entrá…» ya estaba, pero al entrar lo mandaba a Mi cuenta y tenía que buscar el producto otra vez.
**Cambio:** el enlace del cartel lleva `volver` y, después de entrar, lo devuelve a la misma ficha con su precio.

### 9. Se olvidó la contraseña o le venció el link
**Quién:** una clienta que entra una vez cada tanto.
**Hoy:** «¿Te la olvidaste?» abre el link al correo. El link vence a los 15 minutos, y uno vencido muestra «Pedir un link nuevo», que lleva al formulario ya abierto.
**Cambio:** ninguno.

### 10. Ver la cuenta corriente y bajar las facturas
**Quién:** una constructora con cuenta corriente.
**Hoy:** Mi cuenta muestra el saldo y cada movimiento con su recibo en PDF, y en Comprobantes está cada factura con su PDF.
**Cambio:** ninguno.

### 11. Repetir el pedido de la vez pasada
**Quién:** un carpintero que compra siempre lo mismo.
**Hoy:** el detalle del pedido, en Mi cuenta, tiene «Volver a pedir».
**Cambio:** ninguno.

### 12. Arrepentirse de un presupuesto
**Quién:** alguien que pidió un presupuesto y ya compró en otro lado.
**Hoy:** en Mi cuenta, el presupuesto se rechaza con un motivo, en dos toques para que no se rechace por error. Quien no tiene cuenta contesta el correo de acuse. Un pedido que todavía no salió se cancela desde su enlace de seguimiento.
**Cambio:** ninguno.

## C. El corte a medida

### 13. Armar el corte con dedos gordos
**Quién:** un carpintero en el taller, con el celular en la mano.
**Hoy:** los campos de medida abren el teclado numérico y miden 44 px, igual que los botones de canto y de veta. «Entendido», en la explicación de la veta, medía 36 px.
**Cambio:** «Entendido» pasa a 44 px.

### 14. El despiece en foto o en PDF
**Quién:** alguien con el despiece escrito en un papel, o el PDF que le mandó el arquitecto.
**Hoy:** la única forma era tipear pieza por pieza.
**Cambio:** debajo del armador dice «¿Tenés el despiece en una foto o un PDF?» y tiene el botón «Mandalo por WhatsApp», que abre el chat con el mensaje armado para que adjunte el archivo. El texto, el botón y el mensaje se editan.

## D. Después de comprar

### 15. ¿Cuándo me llega?
**Quién:** una clienta que compró con envío.
**Hoy:** el seguimiento decía en qué estaba el pedido, pero no qué día salía, aunque el reparto ya lo tuviera en un viaje.
**Cambio:** con envío y ya en un viaje, el seguimiento dice «Sale en el reparto del mar 22/12» arriba de la dirección. Cuando el pedido se entrega o se cancela, deja de aparecer. Go lo manda en `repartoEl` y la prueba `TestSeguimientoDiceElDiaDelReparto` lo cubre.

## E. Llegar desde afuera

### 16. Desde Instagram a una ficha sin foto
**Quién:** alguien que tocó un enlace en una historia.
**Hoy:** una ficha sin foto muestra la placa del rubro en lugar de una imagen rota, y la tarjeta para compartir (`/og/producto`) usa la misma placa.
**Cambio:** ninguno.

### 17. Vio un aviso de Moldava y no entiende «la tira»
**Quién:** alguien que quiere zócalo para un living y compara con el precio por metro de otro corralón.
**Hoy:** la ficha decía «por tira», sin el largo ni el precio por metro.
**Cambio:** lo que se vende por tira dice «Tira de 2,74 m · $ … el metro», con la tienda prendida o apagada, siempre que haya precio. El texto se edita.

### 18. Un taller con cupo, solo para profesionales
**Quién:** un profesional con cuenta que vio el evento y no entró.
**Hoy:** veía solo «Pedir acceso», que lleva a pedir una cuenta que ya tiene. En la tarjeta, «N lugares» estaba fijo en el código.
**Cambio:** sin sesión aparece también «Ya tengo cuenta», que entra y vuelve al evento. «Queda 1 lugar» y «{n} lugares» se editan.

### 19. La arquitecta que pide la ficha técnica
**Quién:** una arquitecta que especifica materiales para una obra.
**Hoy:** la ficha trae la tabla de medidas, los documentos y los reservados para profesionales. El presupuesto por escrito tiene el motivo «Obra completa».
**Cambio:** ninguno.

## F. Cómo y cuándo entra

### 20. Sin señal en la obra
**Quién:** un carpintero en una obra con mala señal.
**Hoy:** si se cortaba la conexión, la pantalla de error decía «Se nos rompió algo» y había que tocar «Probar de nuevo».
**Cambio:** sin conexión, la pantalla dice «Sin conexión. Se cortó la señal. Cuando vuelva, la página se carga sola», y cuando vuelve la señal reintenta sola. Los dos textos se editan en Error.

### 21. Con la letra grande del teléfono
**Quién:** un cliente mayor con la letra del teléfono en grande.
**Hoy:** el sitio deja hacer zoom (no fija `maximumScale` ni bloquea `text-size-adjust`). Los campos y botones miden al menos 44 px y los textos largos se acomodan en varias líneas.
**Cambio:** ninguno. No se probó en un teléfono real con la letra en grande.

### 22. Con lector de pantalla
**Quién:** una persona ciega que usa VoiceOver o TalkBack.
**Hoy:** el sitio tiene «Saltar al contenido», un `main` con id, botones con nombre («Quitar uno», «Agregar uno», «Abrir el menú») y la disponibilidad dicha con texto, no solo con color. Una ficha sin foto es una imagen con el nombre del producto, y la tabla técnica es una región con nombre.
**Cambio:** ninguno. Lo nuevo de esta tanda son enlaces y botones con texto visible.

### 23. A las 23 h, que lo llamen mañana
**Quién:** alguien que decide la compra de noche y prefiere hablar.
**Hoy:** el formulario de Contacto no tenía la opción de que lo llamaran.
**Cambio:** el motivo «Que me llamen» llega a la bandeja de consultas como cualquier otro. Los siete motivos se editan desde Textos y fotos del sitio.

### 24. El horario de las fiestas
**Quién:** alguien que quiere pasar el 24 a la tarde.
**Hoy:** en **Cierres y feriados** la dueña carga el período. El sitio lo avisa en una franja, Sucursales lo pone en el horario y el bot lo contesta. Al terminar, todo vuelve solo.
**Cambio:** ninguno.

### 25. Con la tienda apagada
**Quién:** alguien que quiere comprar ya.
**Hoy:** la ficha no muestra el carrito. En su lugar muestra lo que define la medida, y el botón de WhatsApp lleva el producto, la medida y el código. Retiro y envío dicen cómo se coordina sin tienda, y el cartel de precios de profesional no aparece porque no hay precio a la vista.
**Cambio:** ninguno. Lo nuevo de esta tanda respeta la tienda apagada: el precio por metro de la tira sale solo si hay precio, y el despiece y «Que me llamen» van por WhatsApp o por consulta.

---

## Estado

| # | Caso | Estado | Qué se hizo |
|---|------|--------|-------------|
| 1 | «Fibrofácil» con mayúscula y tilde | cubierto | Ya se normalizaba y había sinónimos con prueba. |
| 2 | «Placa de…», «plancha de…» | cubierto con cambios | En la segunda vuelta, placa, plancha y tablero no frenan. Prueba en Go. |
| 3 | Busca algo que no hay | cubierto | Grilla vacía con WhatsApp y «Pedinos que lo consigamos». |
| 4 | Stock en la sucursal cercana | cubierto con cambios | La sucursal en la ficha lleva a su página. |
| 5 | Placa para baño o exterior | cubierto con cambios | El buscador mira **Usos** en la segunda vuelta; nada inventado. Prueba en Go. |
| 6 | Comparar dos placas | cubierto en parte | Sin comparador lado a lado: grilla por precio, ficha técnica y «Otras de la categoría». |
| 7 | Precio con IVA, factura A | cubierto con cambios | Motivo «Necesito factura A» en el presupuesto; los cinco motivos se editan. |
| 8 | Profesional sin sesión | cubierto con cambios | Entra y vuelve a la misma ficha. |
| 9 | Contraseña olvidada, link vencido | cubierto | Link de 15 minutos y «Pedir un link nuevo». |
| 10 | Cuenta corriente y facturas | cubierto | Saldo, movimientos, recibos y facturas en PDF. |
| 11 | Repetir el pedido | cubierto | «Volver a pedir». |
| 12 | Arrepentirse de un presupuesto | cubierto | Rechazar con motivo en Mi cuenta; sin cuenta, contestando el correo. |
| 13 | Corte con dedos gordos | cubierto con cambios | «Entendido» a 44 px; el resto ya medía 44. |
| 14 | Despiece en foto o PDF | cubierto con cambios | «Mandalo por WhatsApp» debajo del armador, editable. |
| 15 | ¿Cuándo me llega? | cubierto con cambios | «Sale en el reparto del …» (`repartoEl`). Prueba en Go. |
| 16 | Desde Instagram, sin foto | cubierto | Placa del rubro en la ficha y en la tarjeta para compartir. |
| 17 | Moldava y la tira | cubierto con cambios | «Tira de X m · $ … el metro», editable. |
| 18 | Evento con cupo, profesional | cubierto con cambios | «Ya tengo cuenta» sin sesión; lugares editables. |
| 19 | Arquitecta y ficha técnica | cubierto | Medidas, documentos, reservados y «Obra completa». |
| 20 | Sin señal | cubierto con cambios | «Sin conexión» y reintento solo al volver la señal. |
| 21 | Letra grande | cubierto | Zoom permitido, 44 px. No se probó en un teléfono real. |
| 22 | Lector de pantalla | cubierto | Revisado en el código; no se probó con VoiceOver. |
| 23 | Que lo llamen mañana | cubierto con cambios | Motivo «Que me llamen»; los motivos se editan. |
| 24 | Horario de fiestas | cubierto | Cierres y feriados (casos de la dueña, 5). |
| 25 | Tienda apagada | cubierto | WhatsApp con producto, medida y código; lo nuevo lo respeta. |
