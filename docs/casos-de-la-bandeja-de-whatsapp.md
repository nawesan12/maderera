# 20 casos de la bandeja de WhatsApp: quien atiende lo que le pasa el bot

El bot ya se probó solo: 510 conversaciones del banco (`backend/internal/whatsapp/testdata/banco_de_conversaciones.json`) y 50 clientes simulados. Esta tanda mira el otro lado, el de las **personas** que atienden desde la bandeja del panel (`/admin/whatsapp` y `/atencion`): Lole, la dueña, con sus sesenta y pico y poca paciencia para la tecnología, y los vendedores del mostrador, que la tienen abierta en la compu o en el celular mientras atienden gente.

Se mide con la misma vara que [la quinta tanda](casos-quinta-tanda.md). Un caso está cubierto si:
- se encuentra fácil y se hace en pocos toques, sin jerga;
- deja claro qué pasó y quién tiene que hacer qué;
- anda a 375 px, en claro y en oscuro;
- si algo falla, el cliente no queda sin respuesta y nadie paga de más.

Cada caso dice qué pasa, qué hace el sistema (leído en el código y probado con las pruebas que se nombran) y en qué estado queda: **bien**, **arreglado en esta tanda** o **depende de un tercero (Meta)**.

Las pruebas nuevas están en `backend/internal/whatsapp/bandeja_casos_test.go` y `tests/bandeja-whatsapp.test.ts`.

---

## A. A la mañana

### 1. El bot derivó a las 21 y a la mañana hay quince conversaciones
**Pasa:** Lole abre la bandeja a las 8. Durante la noche el bot pasó a una persona un reclamo, dos pedidos de factura A, un «quiero hablar con alguien» y un corte. Entre las quince abiertas no sabe por cuál empezar.
**Hacía:** la pastilla roja «Para contestar» marcaba cada fila, pero el porqué de la derivación (`bot_motivo`) estaba solo adentro de la conversación: había que abrirlas de a una. El filtro «Derivadas» mostraba solo las sin asignar y no decía cuántas eran.
**Ahora:** el filtro **Para contestar** va segundo, con su número en rojo: trae las que esperan a una persona, **la que más esperó primero**. Debajo de cada nombre va el motivo («Factura A: CUIT 30-71234567-1, responsable inscripto», «Se llegó al tope de WhatsApp del mes»), en rojo si espera respuesta.
**Pruebas:** `TestBandejaParaContestarConMotivo`, `TestParaContestar`, `TestFiltroDerivadas`.
**Estado:** arreglado en esta tanda.

### 2. El presupuesto que armó el bot está «en revisión»
**Pasa:** un cliente sin ficha pidió precio de tres fenólicos. El bot armó el presupuesto, le dijo «una persona lo revisa y te lo manda» y avisó al teléfono. El vendedor quiere mirarlo y mandarlo sin salir de la conversación.
**Hacía:** el presupuesto quedaba con el teléfono del cliente y sin ficha, y la bandeja buscaba los papeles solo por ficha: en la conversación no aparecía, y «Documento» decía «Vinculá la conversación con un cliente». Había que ir a Presupuestos, encontrarlo y mandarlo desde ahí.
**Ahora:** arriba de los mensajes, **Presupuesto para revisar**, con el total y lo que lleva («3 × Fenólico 18 mm»). **Ver** lo abre para revisarlo o corregirlo; **Mandar** le manda el PDF al cliente (con el mensaje preparado si pasaron las 24 h) y el presupuesto queda «Enviado»; la franja se va sola. «Documento» también lo ofrece, aunque no haya ficha. Con el tope del mes pasado, pregunta antes de cobrar.
**Pruebas:** `TestBandejaPresupuestoDelBotEnRevision`, `TestElPresupuestoPorWhatsapp`. Manual: «¿Cómo mando el presupuesto que armó el bot?».
**Estado:** arreglado en esta tanda.

### 3. El bot armó un corte (o el cliente mandó el suyo desde el sitio)
**Pasa:** «necesito 6 piezas de 600×400 en MDF de 18». El bot armó el despiece, le mandó el enlace del plano y dijo que una persona confirma precio y entrega.
**Hacía:** la consulta quedaba atada a la conversación, pero en la bandeja el enlace era texto suelto dentro de la burbuja del bot: había que copiarlo a mano o buscar el aviso del teléfono.
**Ahora:** **Corte para revisar** arriba de los mensajes («6 piezas en MDF 18 mm») con **Ver el plano**, que lleva a donde se le pone precio o se pasa a corte. Se va cuando se cotiza o se pasa a corte. Además, cualquier enlace de un mensaje (el plano, la publicación que pegó el cliente) se abre con un toque.
**Pruebas:** `TestBandejaCorteEnRevision`; «enlaces en la burbuja» en `tests/bandeja-whatsapp.test.ts`.
**Estado:** arreglado en esta tanda.

### 4. El cliente pide factura A por WhatsApp
**Pasa:** «necesito factura A, CUIT 30-71234567-1, somos responsables inscriptos».
**Hace:** el bot reconoce el CUIT y verifica el dígito (si está mal, lo pide de nuevo), lo anota en el último presupuesto de esa conversación y, si la ficha no tenía CUIT, en la ficha con su condición; una ficha que ya tenía CUIT no se pisa. Deriva con el motivo «Factura A: CUIT …, responsable inscripto»: ahora se lee desde la lista (caso 1).
**Pruebas:** `TestCuitEnTexto`, `TestElCuitQuedaEnElPresupuesto`.
**Estado:** bien.

---

## B. Con el bot

### 5. El vendedor contesta y el bot también
**Pasa:** Rubén le contesta al cliente desde el panel y, un minuto después, el cliente pregunta otra cosa. ¿Le contesta el bot encima?
**Hace:** no. Mientras alguien le haya escrito desde el panel, el teléfono o un aviso en las últimas 12 horas, o la conversación esté asignada o derivada, el bot calla (`botPuedeHablar`) y la fila queda **Para contestar**. Los mensajes que entran juntos se esperan como una ráfaga antes de que el bot decida, así que una respuesta del vendedor en ese rato también lo frena.
**Pruebas:** `TestParaContestar`, `TestAtiendoYoCallaAlBot`, `TestBotJuntaLasRafagas`.
**Estado:** bien.

### 6. Quiere devolverle la conversación al bot
**Pasa:** Marina le contestó a la mañana; a la tarde el cliente pregunta el horario y ella quiere que conteste el bot.
**Hacía:** la franja de arriba decía **Contesta el bot** con el botón «Atiendo yo», aunque el bot callaba por la respuesta de Marina (12 horas) o porque estaba asignada. No había cómo devolvérsela y la franja mentía.
**Ahora:** dice **Contesta una persona** y por qué («el bot vuelve solo a las 22:10», «la tiene Marina»), con **Devolver al bot**, que lo prende al instante y suelta la asignación.
**Pruebas:** `TestBandejaPorQueCallaElBot`, `TestAtiendoYoCallaAlBot`.
**Estado:** arreglado en esta tanda.

### 7. El bot se trabó en un bucle con un contestador automático
**Pasa:** escribe un número de una empresa con respuesta automática: «Gracias por comunicarte, en breve te contestamos». Si el bot le contesta, el otro le contesta al bot, y así.
**Hace:** los textos típicos de contestador y los «ok gracias» no se contestan; lo que repite lo que dijo el bot (un eco) tampoco. Si igual pasa del tope por conversación (por hora o en diez minutos), el bot se frena, la pasa a una persona con el motivo «El bot contestó demasiadas veces seguidas» y avisa al teléfono.
**Pruebas:** `TestBotNoContestaAcusesNiContestadores`, `TestBotNoRepite`, y la del tope por hora y por diez minutos en `bot_test.go`.
**Estado:** bien.

### 8. El cliente manda un audio y la transcripción está mal
**Pasa:** «tenés placa de melamina blanca de 18» quedó escrito como «tenés plata de melamina blanca de 18».
**Hacía:** se veían el reproductor y el texto entre comillas, sin decir de dónde salía ese texto.
**Ahora:** arriba del texto dice **Transcripción automática**: se entiende que es lo que entendió la máquina (y lo que leyó el bot) y que el audio está ahí para escucharlo. Si el audio no se pudo bajar, el bot le pide al cliente que lo escriba; no se queda esperando para siempre.
**Pruebas:** `TestBotEscuchaAudios`, `TestBotNoEsperaPorSiempreUnAudio`, `TestBotAudioQueNoBaja`.
**Estado:** arreglado en esta tanda (el rótulo).

### 9. El cliente manda una foto
**Pasa:** la foto de un mueble con las medidas anotadas a mano.
**Hace:** la foto se baja de Meta y se ve en la burbuja; con un toque se abre grande. Si no se pudo bajar, lo dice y tiene **Volver a intentar**. El bot no adivina lo que dice una foto: la pasa a una persona.
**Pruebas:** `TestBotConLoQueNoEsTexto`, el detalle con la foto en `whatsapp_test.go`.
**Estado:** bien.

---

## C. Entre compañeros

### 10. Dos vendedores abren la misma conversación
**Pasa:** Rubén y Marina ven «Para contestar» en la misma fila y los dos le contestan al cliente, cada uno a su manera.
**Hacía:** el selector de arriba decía a quién estaba asignada, pero si nadie la había tomado, nada avisaba que el otro acababa de contestar.
**Ahora:** arriba del campo de respuesta, en ámbar: **Marina le contestó hace 5 min** (durante media hora) o **La atiende Marina** si está asignada a ella. Lo que mandó uno aparece en la pantalla del otro en vivo.
**Pruebas:** «otra persona atendiendo» en `tests/bandeja-whatsapp.test.ts`.
**Estado:** arreglado en esta tanda.

### 11. Marcar una conversación como resuelta
**Pasa:** Lole le mandó el presupuesto, el cliente dijo «gracias», y quiere sacarla de la vista.
**Hacía:** **Resuelta** la sacaba de las abiertas, pero si el bot la había derivado (o alguien la tenía asignada) quedaba así para siempre: el mismo cliente escribía un mes después «¿tienen tirantes de 3 m?» y el bot callaba, esperando a una persona.
**Ahora:** al resolverla vuelve al bot y se suelta la asignación. Lo que alguien le contestó en las últimas 12 horas lo sigue cubriendo: el «dale, lo quiero» que responde al presupuesto lo ve una persona, no el bot. Un mensaje nuevo la reabre sola.
**Pruebas:** `TestBandejaResueltaVuelveAlBot`, `TestDemostracion`.
**Estado:** arreglado en esta tanda.

### 12. Buscar una conversación vieja por nombre o teléfono
**Pasa:** «el de la carpintería Ruiz que preguntó por machimbre en octubre».
**Hacía:** el buscador filtraba solo las 150 conversaciones que ya estaban en pantalla, y solo las abiertas: la de octubre, resuelta, no aparecía.
**Ahora:** filtra al instante lo que está en pantalla y, un momento después, busca entre **todas**, también las resueltas, por nombre del cliente, razón social, nombre de WhatsApp, una parte del teléfono (de la conversación o de la ficha) o lo último que se dijo. Las resueltas llevan la pastilla **Resuelta**. Tocar un filtro borra la búsqueda.
**Pruebas:** `TestBandejaBuscaEntreTodas` (también por `GET /bandeja?q=`).
**Estado:** arreglado en esta tanda.

### 13. La conversación es de un cliente que ya tiene ficha
**Pasa:** escribe un número nuevo y es el arquitecto de siempre, que cambió de celular.
**Hace:** la conversación dice **sin ficha**; desde el cliente (el ícono de la tarjeta en el celular, la columna de la derecha en pantallas grandes) se busca por nombre, CUIT o teléfono y se vincula. Desde ahí se ven su saldo, sus pedidos y sus papeles para mandar.
**Estado:** bien.

---

## D. Meta, el tope y lo que no sale

### 14. El vendedor contesta pasadas las 24 horas
**Pasa:** el cliente escribió el viernes a la noche y el lunes le quieren contestar.
**Hace:** la conversación avisa que pasaron más de 24 horas y el compositor cambia solo a **mensaje preparado** (plantilla): no deja escribir algo que Meta va a rechazar. Los papeles salen pegados al mensaje preparado «documento adjunto». Gratis y sin ventana: **Teléfono** abre el chat en WhatsApp Business con lo escrito.
**Pruebas:** `TestDemostracion` (responder sin ventana pide plantilla).
**Estado:** depende de un tercero (Meta): las plantillas tienen que estar aprobadas en la cuenta de Meta del número real. Mientras no lo estén, la bandeja lo dice y ofrece el teléfono.

### 15. Se llega al tope de mensajes del mes
**Pasa:** a fin de mes se llegó al tope que puso la dueña.
**Hace:** desde el 80 % el bot contesta lo justo (la lista lo dice: «bot en ahorro»). Con el tope, el bot y los avisos automáticos no mandan más: cada conversación nueva pasa a una persona con el motivo «Se llegó al tope de WhatsApp del mes», que ahora se ve en la lista. Lo que manda una persona desde el panel pregunta antes («Mandar igual (se cobra)») y ofrece el teléfono gratis. Dos envíos a la vez no pasan el tope.
**Pruebas:** `TestBotTopeDeMensajes`, `TestBotEnModoAhorro`, `TestBotCerradoConTopeEnDolares`, `TestTopeConEnviosALaVez`.
**Estado:** bien.

### 16. Un mensaje no salió
**Pasa:** se cortó Internet o Meta rechazó el envío.
**Hace:** la burbuja queda en rojo con el motivo en castellano y **Reintentar**, que manda lo mismo sin duplicarlo. Lo que no se sabe si salió no se reintenta solo.
**Pruebas:** `TestBotNoReintentaLoQueQuedoEnDuda`, `TestReintentosALaVezNoDuplican`, el reintento en `whatsapp_test.go`.
**Estado:** bien.

### 17. El cliente prefiere hablar con una persona por otro número
**Pasa:** «quiero hablar con alguien» y el bot le pasa el enlace al número humano.
**Hace:** el enlace corto (`/api/whatsapp/hablar/<token>`) abre el WhatsApp del número humano con todo lo que el cliente escribió en la última hora, también lo de sus audios. En la bandeja queda **Para contestar** con el motivo.
**Estado:** depende de un tercero: falta cargar el número humano en la configuración (dato de la clienta). Sin número, el enlace lleva al sitio.

### 18. Los mensajes preparados todavía no están aprobados
**Pasa:** el primer día con el número real, ninguna plantilla pasó la revisión de Meta.
**Hace:** el compositor ofrece solo las aprobadas; si no hay, lo dice y ofrece el teléfono. Administración las sincroniza desde la configuración.
**Estado:** depende de un tercero (Meta).

---

## E. El puesto

### 19. La vendedora atiende desde el celular (375 px)
**Pasa:** Marina contesta desde el teléfono, parada en el depósito.
**Hace:** una sola columna: la lista o la conversación, con la flecha para volver. Los filtros son pastillas de 40 px que bajan de renglón en vez de correrse de costado. En la conversación, el nombre va solo en su renglón, la asignación y **Resuelta** bajan a otro, «Enviar» queda al lado del texto, y los datos del cliente se abren con el ícono de la tarjeta. Las franjas nuevas (presupuesto y corte para revisar) apilan sus botones a lo ancho, de 44 px de alto. Los colores salen de las variables de estado, que tienen su versión oscura.
**Estado:** bien, leído en el código (`bandeja.tsx`, `hilo.tsx`). No se recorrió en el navegador en esta tanda (ver «Lo que falta verificar»).

### 20. Le escribió un número equivocado
**Pasa:** alguien buscaba otra maderera, o un número que manda cadenas.
**Hace:** **Resuelta** la saca de la vista. Desde el cliente, **No mandarle más avisos** da de baja el número para los avisos automáticos (queda en la bitácora quién lo hizo) y la fila lleva **Sin avisos**; si el que escribe manda «BAJA», se da de baja solo. Si vuelve a escribir, la conversación se reabre y la atiende el bot.
**Pruebas:** `TestDemostracion` (resolver, asignar y la baja con su bitácora).
**Estado:** bien.

---

## Lo que cambió en el código

- `backend/internal/whatsapp/bandeja.go`: filtro y contador **para-contestar** (la condición de `botPuedeHablar`, en `paraContestarSQL`), el motivo en cada fila, `BuscarConversaciones`, y en el detalle `botCalla`/`botVuelveAt`, `enRevision`, `cortesEnRevision` y los presupuestos de un número sin ficha.
- `backend/internal/whatsapp/acciones.go`: **Resuelta** devuelve la conversación al bot y suelta la asignación.
- `backend/api/whatsapp.yaml`: `?q=` en la bandeja y los campos nuevos (con `go generate ./api` y `lib/api/tipos/whatsapp.ts`).
- `app/admin/whatsapp/bandeja.tsx`, `hilo.tsx`, `formato-wa.ts`: lo que se ve.
- Manual: la pantalla de WhatsApp, «¿Cómo tomo una consulta que dejó el bot?» y la pregunta nueva «¿Cómo mando el presupuesto que armó el bot?».

No hubo migraciones: todo se apoya en columnas que ya estaban.

## Lo que falta verificar

- El recorrido en el navegador a 375 px y en oscuro de las franjas nuevas (presupuesto y corte para revisar, «Marina le contestó…»): en esta tanda no se levantó la app para no recalentar la máquina.
- Con el número real: que las plantillas estén aprobadas (14, 18) y el número humano cargado (17).
