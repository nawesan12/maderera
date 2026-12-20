# 20 casos más: el equipo, los clientes y cuando algo sale mal

Esta es la continuación de [los casos de la dueña](casos-de-la-duena.md). Ahora la mirada es la de:
- los empleados en el día a día;
- los clientes del sitio y de WhatsApp;
- los días en que algo falla.

Un caso está **cubierto** si:
- se encuentra fácil;
- se hace en pocos pasos y sin jerga;
- deja claro qué pasó;
- anda a 375 px;
- y, si algo falla, nadie pierde plata ni datos y se sabe qué hacer.

---

## D. El equipo en el día a día

### 21. Presupuesto por teléfono que se acepta días después
**Necesita:** el vendedor arma un presupuesto mientras habla con el cliente y se lo manda en PDF por WhatsApp. Tres días después el cliente dice «dale»: el presupuesto pasa a pedido sin volver a cargar nada.
**Cubierto si:**
- desde el presupuesto hay «Mandar por WhatsApp» con el PDF o el link;
- con «Aceptado → Hacer pedido» se arma el pedido;
- si los precios cambiaron en el medio, el sistema lo avisa y deja elegir.

### 22. Paga una parte en efectivo y otra con tarjeta
**Necesita:** cobrar en el mostrador con dos o tres formas de pago en la misma venta.
**Cubierto si:**
- se suman formas de pago hasta completar el total, y se ve lo que falta;
- cada forma va a su lugar: el efectivo a la caja y la tarjeta al posnet.

### 23. El proveedor mandó de menos
**Necesita:** el depósito recibe mercadería contra la orden de compra y faltan cosas o vino otra medida.
**Cubierto si:**
- la recepción se carga contra la orden, renglón por renglón, con lo que llegó;
- la diferencia queda pendiente en la orden;
- el stock sube solo con lo recibido.

### 24. Mandar mercadería de una sucursal a la otra
**Necesita:** pasar stock de Casa Central al Aserradero y ver qué está en camino.
**Cubierto si:**
- se crea el traslado y queda «en camino»;
- la otra sucursal lo recibe con un toque;
- mientras viaja, no aparece disponible en ninguna de las dos;
- una diferencia al recibir queda registrada.

### 25. El cliente trae su placa y sobra un retal
**Necesita:** el aserradero corta una placa que trae el cliente, o una propia, y el retal que sobra se guarda para venderlo.
**Cubierto si:**
- la placa del cliente cobra solo las pasadas;
- el retal útil se puede cargar como stock de retazos con su medida;
- el retal aparece al buscar esa medida.

### 26. Seña y retiro en dos semanas
**Necesita:** el cliente deja una seña y la mercadería le queda reservada (acopio) hasta que la retira.
**Cubierto si:**
- la venta se cobra en parte;
- la mercadería queda reservada y no se le vende a otro;
- se ve cuánto falta cobrar;
- al retirar se cobra el resto y se entrega con remito.

### 27. La hoja de ruta del reparto
**Necesita:** armar las entregas del día por zona y que el chofer marque «entregado» con la firma en el teléfono.
**Cubierto si:**
- hay una hoja de ruta del día con las direcciones, en orden, y un link a Maps;
- el chofer, desde el teléfono, marca entregado con la firma o la foto;
- el pedido pasa a entregado.

---

## E. Los clientes

### 28. El profesional quiere su cuenta y sus facturas
**Necesita:** el cliente con cuenta corriente entra al sitio, ve cuánto debe y qué compró, y descarga sus facturas.
**Cubierto si:**
- en Mi cuenta ve su saldo, los movimientos y las facturas en PDF;
- puede pagar el saldo o avisar que transfirió.

### 29. Pidió un corte en /corte y quiere saber por dónde va
**Necesita:** un cliente sin cuenta mandó un despiece y quiere saber si se lo cotizaron y cuándo está.
**Cubierto si:**
- recibe un link de seguimiento por correo o WhatsApp;
- en ese link ve el estado (recibido, cotizado, en el taller, listo);
- puede aceptar la cotización desde ahí.

### 30. Quiere cambiar la dirección o cancelar
**Necesita:** el cliente compró online y quiere cambiar la dirección de entrega o cancelar el pedido, que ya está pagado.
**Cubierto si:**
- desde el seguimiento puede pedir el cambio o la cancelación mientras el pedido no salió;
- al personal le llega el aviso;
- la cancelación de algo pagado sigue el camino de devolución, con registro.

### 31. Factura A por WhatsApp
**Necesita:** un cliente pide por audio el precio de 10 placas y después pide factura A con su CUIT.
**Cubierto si:**
- el bot entiende el audio y arma el presupuesto;
- toma el CUIT y la condición frente al IVA y los deja en el presupuesto, o pasa con una persona;
- la factura sale A con los datos validados.

### 32. Busca «fenolico 18mm» o «multilaminado»
**Necesita:** el cliente busca en el catálogo con faltas de ortografía, sin tildes, con «mm» o con sinónimos, y encuentra lo que busca.
**Cubierto si:**
- las búsquedas típicas encuentran el producto: sin tildes, «18mm» o «18 mm», plurales y sinónimos del rubro como multilaminado o fenólico;
- si no encuentra nada, ofrece WhatsApp con lo buscado ya escrito.

### 33. Mercado Pago quedó pendiente o rechazado
**Necesita:** el cliente pagó desde el celular y el pago quedó pendiente o fue rechazado. Hay que saber qué ve él y qué hace.
**Cubierto si:**
- el pedido muestra el estado del pago con palabras claras;
- si el pago fue rechazado, puede reintentar o elegir otra forma de pago sin rehacer el pedido;
- un pendiente que se acredita tarde se actualiza solo.

### 34. Se da de baja de las novedades / la reseña después de comprar
**Necesita:** el cliente se da de baja con un toque. Además, después de recibir la compra, se le pide una reseña una sola vez.
**Cubierto si:**
- el link de baja funciona sin iniciar sesión y la baja se respeta;
- el pedido de reseña sale una vez después de la entrega;
- la reseña llega al panel para aprobarla.

---

## F. Cuando algo sale mal

### 35. Se corta internet en medio de una venta
**Necesita:** el mostrador se queda sin conexión con una venta a medias.
**Cubierto si:**
- la venta no se pierde;
- se puede seguir vendiendo o el sistema avisa con claridad qué no se puede hacer;
- al volver la conexión se sincroniza sin duplicar nada.

### 36. ARCA no responde al facturar
**Necesita:** al emitir una factura, ARCA está caído.
**Cubierto si:**
- la venta queda hecha;
- la factura queda «pendiente de autorizar» y se reintenta sola;
- la dueña ve cuáles están pendientes;
- nunca se saltea un número.

### 37. Mercado Pago avisa tarde o dos veces
**Necesita:** el aviso del pago llega horas después, o llega repetido.
**Cubierto si:**
- un aviso repetido no cobra dos veces;
- uno tardío actualiza el pedido;
- en el panel se ve el pago con su estado real.

### 38. El stock del sistema no coincide con el galpón
**Necesita:** al contar, hay más o menos de lo que dice el sistema.
**Cubierto si:**
- hay un ajuste por conteo con motivo, por sucursal y renglón por renglón;
- deja registro de quién lo hizo y la diferencia;
- se puede hacer desde el teléfono.

### 39. Un precio quedó en $0 o con un cero de más
**Necesita:** alguien cargó mal un precio.
**Cubierto si:**
- el sistema avisa antes de guardar un precio en 0 o un cambio enorme (por ejemplo, más del 200 %);
- no deja vender en 0 en el sitio;
- la dueña puede ver los últimos cambios de precio y volverlos atrás.

### 40. Alguien borró algo sin querer
**Necesita:** un empleado borró un producto, un cliente o un presupuesto por error.
**Cubierto si:**
- lo que tiene historia (ventas, facturas) no se puede borrar, solo dar de baja;
- lo que se borra se puede recuperar por un tiempo («Deshacer» o papelera);
- todo queda en la bitácora.

---

## Estado

| # | Caso | Estado | Qué se hizo |
|---|------|--------|-------------|
| 21 | Presupuesto por teléfono aceptado días después | cubierto con cambios | Si la lista cambió desde que se armó (vigente, no solo vencido), la ficha dice «Cambiaron precios: con los de hoy sería…», marca el renglón con su precio de hoy y «Pasar a pedido» ofrece **Respetar** o **Actualizar**; Go actualiza solo los renglones cuya lista cambió. «Avisar por WhatsApp» (gratis) ahora lleva el enlace al PDF con un token del presupuesto (00800). Probado como vendedor a 375 y 1440: presupuesto por teléfono, aviso, suba del 8 % y pedido con los precios de hoy. |
| 22 | Paga una parte en efectivo y otra con tarjeta | cubierto | Ya estaba: **Partir el pago en más de un medio**, «Faltan $ …» hasta cerrar, **+ Otro pago** para un tercero; el efectivo suma a la caja del turno y la tarjeta queda con lote y cupón para el posnet. Probado a 1440 (el mostrador es de computadora o tableta: a 375 dice «Usalo en la computadora o la tablet»). ⌘K: «efectivo y tarjeta», «pagó con dos tarjetas». |
| 23 | El proveedor mandó de menos | cubierto con cambios | La recepción contra la orden, renglón por renglón, la diferencia pendiente en la orden y el stock con lo recibido ya andaban. Faltaba «vino otra medida»: el depósito deja en 0 lo que no llegó, toca **Vino otra cosa**, busca y escribe cuánto vino; entra con el costo del proveedor o el promedio (el depósito no ve costos) y no toca la orden. La confirmación ya no le muestra el neto en pesos. Probado como depósito a 375. |
| 24 | Mandar mercadería de una sucursal a la otra | cubierto | Ya estaba: **Trasladar** deja el traslado «En camino» (sale del origen y no entra al destino: no se vende en ninguna), **Recibir en …** en la otra, y una diferencia queda anotada («Lo que no llegó: se perdió» o vuelve al origen). Probado como depósito a 375 con 4 placas que llegaron 3. |
| 25 | El cliente trae su placa y sobra un retal | cubierto con cambios | La placa del cliente ya cobraba solo las pasadas. El retal decía «(al stock)» y no iba a ningún lado: ahora **Guardar como retazo** en «Lo que sobra» (también el aserradero) le da un código para el pedazo, y la pantalla nueva **Retazos** busca como se dice, «600 x 400 melamina»: salen los que sirven, girados, el más chico primero; **Se vendió** / **Se tiró** con Deshacer, y alta a mano. ⌘K entiende «retazo 600x400». Migración 00801. |
| 26 | Seña y retiro en dos semanas | cubierto con cambios | El camino ya andaba: presupuesto → pedido con «Lo retira el» (la mercadería queda reservada), **Cobrar** la seña (recibo, «Cobrado en parte», «Falta cobrar»), y al retirar **Preparar remito** → **Cobrar $ … y entregar**. Nadie lo encontraba: «seña» y «acopio» llevan a Pedidos y a la pregunta nueva del manual. Probado como vendedor a 375 de punta a punta. |
| 27 | La hoja de ruta del reparto | cubierto con cambios | Viaje con día, chofer, camión y paradas en orden, hoja impresa y «Ver el recorrido» ya estaban. En el teléfono la parada no llevaba al pedido y la entregada desaparecía: ahora la parada abre el pedido (**Marcar entregado** → **Firmar**, firma con el dedo) y tiene el alfiler a Maps; la entregada queda tildada; la hoja impresa trae un QR del recorrido; botones de 44 px. Probado como depósito a 375 hasta la constancia firmada. |
| 28 | El profesional quiere su cuenta y sus facturas | cubierto con cambios | Mi cuenta ya tenía saldo, límite, libro, Movimientos, Comprobantes en PDF y «Pagar tu cuenta» (transferencia, depósito o cheques, con comprobante). Ahora cada compra del libro trae su factura en PDF a un toque, «Facturas» está arriba de la cuenta corriente (en el teléfono quedaba en «Más») y los botones chicos (Ver, PDF, Copiar, Cerrar sesión, Ver movimientos) miden 44 px. Probado con un profesional con cuenta: compra a cuenta, factura A, PDF y transferencia informada. |
| 29 | Pidió un corte en /corte y quiere saber por dónde va | cubierto con cambios | El enlace del corte (/corte/c/…) dice en qué está: Recibido, Cotizado, En el taller (con el día estimado de la cola) y Listo. Quien atiende pone el precio ahí mismo (el del presupuesto o uno a mano) y le avisa por WhatsApp; el cliente lo acepta con un botón, le llega el aviso al panel y queda en Inicio para pasarlo a la cola. Después de mandarlo o bajar el PDF, el armador muestra «Seguir mi corte». Migración 00821; manual «¿Cómo le paso el precio a un corte que pidieron por el sitio?». |
| 30 | Quiere cambiar la dirección o cancelar | cubierto con cambios | En el seguimiento del pedido (y en Mi cuenta), mientras no salió: «Cambiar la dirección» y «Cancelar el pedido». Al local le llega el aviso (teléfono e Inicio) y la ficha lo muestra arriba con «Cambiar a esta dirección» o «No se puede»; la cancelación de algo pagado sigue pidiendo primero el reintegro (decisión del 19/11) y al cancelar la solicitud queda hecha sola. Todo a la bitácora. Migración 00820; manual «¿Qué hago si un cliente pide otra dirección o cancelar su pedido?». |
| 31 | Factura A por WhatsApp | cubierto con cambios | «¿Cuánto me salen 10 placas de fenólico de 18?» (escrito o por audio) contestaba la calculadora: ahora arma el presupuesto. Un CUIT en la charla se valida con el dígito verificador («no da» si está mal), se toma la condición frente al IVA, se anota en el presupuesto del bot y en la ficha si no tenía CUIT (no se pisa), y sigue una persona por el mismo número; si falta la condición, la pregunta. La factura toma la letra de la ficha. Cinco conversaciones nuevas en el banco. |
| 32 | Busca «fenolico 18mm» o «multilaminado» | cubierto con cambios | La búsqueda une «18 mm» a «18mm», busca en las medidas de cada producto, entiende plurales («melaminas», «tirantes»), sinónimos del rubro (multilaminado/terciado/compensado → fenólico, fibrofácil → MDF, durlock → placa de yeso, aglomerado ↔ MDP) y, si no encuentra nada, prueba con lo que se parece («fenolco»). Sin resultados, «Preguntar por WhatsApp» con lo buscado ya escrito (texto editable). |
| 33 | Mercado Pago quedó pendiente o rechazado | cubierto con cambios | Pendiente: decía «Pagar» otra vez (se podía pagar dos veces); ahora «Tu pago está pendiente» y la página se vuelve a pedir sola: probado con el aviso tardío, pasa a «Pago acreditado» sin tocar nada. Rechazado: reintentar o «Pagar con transferencia» con el comprobante, sin rehacer el pedido. En Mi cuenta, «Pago pendiente en Mercado Pago» o «Pago rechazado». La demo suma «Simular pago pendiente»; el webhook sigue idempotente (prueba de Go). |
| 34 | Se da de baja de las novedades / la reseña después de comprar | cubierto con cambios | La baja ya andaba sin sesión, con confirmación y «Me equivoqué» (ahora de 44 px). Nuevo: a los dos días de entregado, un correo pide la reseña una sola vez por pedido (nunca a quien se dio de baja; lleva su enlace de baja y se apaga en Avisos). Lleva al pedido, donde se opina sin cuenta; la reseña queda pendiente en Contenido para aprobarla. Migración 00822. |
| 35 | Se corta internet en medio de una venta | cubierto | Ya estaba (caja vinculada, cola con ticket, número CAJA1-00N, venta a medio cargar que sobrevive, subida sola y Go reconoce la clave). Probado de punta a punta cortando la red con la venta cargada: se cobró sin conexión, siguió vendiendo con «Sin conexión», al volver subieron PED-1120 y PED-1121 sin duplicar; con la respuesta perdida a mitad de camino, el reintento dijo «Esa venta ya estaba registrada como PED-1122». |
| 36 | ARCA no responde al facturar | cubierto con cambios | La venta quedaba hecha y la factura «Sin autorizar», pero nadie la reintentaba y el vendedor leía «ARCA respondió 503». Ahora el worker vuelve a pedir la autorización cada 10 minutos, en orden y sin saltear números, de lo de los últimos 5 días del mes (lo del sábado sale con su fecha) y le manda a cada cliente su factura; el vendedor lee «ARCA no responde: la factura queda pendiente y se autoriza sola». Facturación e Inicio dicen «sin autorizar en ARCA», sin pedir «Configurar ARCA». El worker monta el certificado. Probado con el simulador caído (`/sim/caido`). |
| 37 | Mercado Pago avisa tarde o dos veces | cubierto con cambios | El repetido ya cobraba una vez. El aviso tardío de un pedido cancelado dejaba el pedido «Pagado» y mandaba «tu pago se acreditó»: ahora queda «A verificar» con «devolvé el pago desde Mercado Pago», sin «Debe» ni «Acreditar» en Cobranzas, y la ficha del pedido muestra el pago con su estado; el reintegro lo deja «Reintegrado». Probado con avisos firmados repetidos y tardíos contra un Mercado Pago local. |
| 38 | El stock no coincide con el galpón | cubierto | Ya estaba: Stock → sucursal → Cargar → Contar, con «Queda en 7 · faltan 21», motivo (Conteo, Rotura, Faltante, Taller), el movimiento con quién y la diferencia, y la bitácora. Probado a 375 px con el depósito. ⌘K: «el stock no coincide con el galpón». |
| 39 | Un precio en $0 o con un cero de más | cubierto con cambios | El $0 ya se rechazaba y el sitio no vende sin precio. Ahora un precio que pasa a más del triple o a menos de un tercio pregunta «¿El precio es $ 1.340.000?» en Precios y en la ficha, y la planilla lo marca en la vista previa. El cambio desde la ficha queda en el historial (antes no) y «Últimos cambios» tiene «Volver a $ X» con bitácora. |
| 40 | Alguien borró algo sin querer | cubierto con cambios | Ventas, facturas, clientes y presupuestos ya no se borraban. La medida sacada reaparecía y el próximo «Guardar» la volvía a poner: ahora sale, queda en «Medidas sacadas» con «Volver a poner» y en la bitácora. La foto se borraba del disco: ahora queda 30 días con «Deshacer» y «Recuperar» (00840). El presupuesto rechazado tiene «Deshacer» y «Volver a abrir», al estado de antes y sin avisarle de nuevo al cliente. |
