# La tarde de la dueña, con un año de datos

El 27/12/2026 (un domingo) se hicieron, como las haría Lole, once tareas de
punta a punta en el panel, en el teléfono (375 px) y en la compu (1280 px),
en claro, con un año de datos. Para cada una: cuántos toques y pantallas
lleva, dónde dudaría, si hay jerga, si sobra texto y qué pasa si se
equivoca. Lo que se encontró se arregló en los componentes compartidos, el
inicio de administración y los textos; nada se arregló agregando
explicaciones.

## Cómo se hizo

- La base: `mjbj volumen` sobre `mjbj_volumen_duena` del Postgres de pruebas
  ([volumen.md](volumen.md)), con `volumen-admin@prueba.local`.
- La API de Go en el 9180 (`PAGOS_PROVIDER`, `EMAIL_PROVIDER` y
  `WHATSAPP_PROVIDER` en `demo`: nada sale) y `next dev` en el 3800.
- Para las tareas que el generador no arma, a mano por SQL: un pedido de
  autorización de un vendedor (`autorizaciones_a_distancia`) y una
  conversación que pidió una persona (`bot_estado = 'derivada'`).
- Capturas en `.playwright-mcp/duena/antes/` y `.playwright-mcp/duena/despues/`
  (no se versionan): `<tarea>-<qué>-<ancho>.jpg`; las del inicio,
  `inicio-375.jpg` e `inicio-1280.jpg`, de página entera.
- Los toques cuentan desde el Inicio ya abierto; «bajar» es desplazarse sin
  tocar nada.

## El cambio que más mueve: el inicio de la dueña

Con un año de datos, «Necesita tu decisión» tenía **16 tarjetas rojas**
antes de las ventas: en el teléfono «Ventas» arrancaba a 2.300 px y «¿Qué
querés hacer?» a 3.500 (`antes/inicio-375.jpg`). Y los cuatro botones de
administración eran «Nueva venta», «Nuevo presupuesto», «Cargar una compra»
y «Ver cómo va el mes»: ninguna de las tareas de esta tarde tenía un botón.

Ahora (`app/admin/page.tsx`, `despues/inicio-375.jpg` y `-1280.jpg`):

1. **Ventas** primero (hoy, semana y mes), debajo del buscador: a 280 px.
2. **Necesita tu decisión** muestra seis (Go ya pone lo vencido y lo grande
   primero) y «Ver 10 más» abre el resto en el lugar.
3. **¿Qué querés hacer?** de administración: Nueva venta (solo en la compu),
   Nuevo presupuesto, **Quién me debe**, **Cheques**, **La caja**,
   **WhatsApp**, **Precios** y **Cerrar el mes**, cada uno con lo que hace
   en una línea («Llamar y cobrar», «Cuánta plata hay»…).
4. Las pastillas de abajo suman **Alta o baja de un empleado**, **Horarios
   y teléfonos** y **Fotos y textos del sitio** (estaban solo dentro de
   Configuración) y «Cargar factura de compra», que salió de los botones.

El vendedor y el depósito siguen con su inicio de siempre.

## Las tareas

### 1. ¿Cuánto vendimos hoy y este mes, y cuánto ganamos?

| | Teléfono | Compu |
|---|---|---|
| Antes | 0 toques, bajar 2.300 px hasta «Ventas»; la ganancia, 3.600 px | 0 toques, bajar 900 px |
| Después | 0 toques, «Ventas» a 280 px; la ganancia en «Los números» | 0 toques, a la vista al abrir |

**Encontrado:** las ventas enterradas (arriba). A 1280, «$ 1.126.876.650»
de «Este mes» se salía de su tarjeta (`antes/inicio-1280.jpg`) y «Por
vendedor» se partía en dos renglones. **Arreglado:** la cifra va con
`CifraGrande` (`components/admin/ventas-del-dia.tsx`) y los dos botones
se apilan cuando la columna es angosta.

**Dudaría:** «¿cuánto ganamos hoy?» no tiene respuesta: la ganancia es del
mes (en «Los números» y en Cierre). «Ver cómo va el mes» llevaba a Reportes
por producto, que no dice ganancia arriba: se sacó.

### 2. ¿Quién me debe? Llamar al que más debe y anotar que pagó una parte

| | Pasos | Pantallas |
|---|---|---|
| Antes | Bajar hasta «81 clientes con deuda vencida» o «Me deben» → tarjeta → ficha → bajar hasta «Datos» y **marcar el número a mano** → Registrar cobro → importe → medio → caja → Registrar y emitir recibo: 7 toques | 3 |
| Después | **Quién me debe** → **Llamar** en la tarjeta (llama) → tarjeta → Registrar cobro → importe → medio → Registrar: 6 toques, y la llamada sin salir de la lista | 3 |

**Encontrado y arreglado:**

- La tarjeta decía «Llamar hoy $ 5.464.190 vencidos» pero **el teléfono no
  estaba en la lista ni arriba de la ficha**: en «Datos», dos pantallas más
  abajo, como texto. Ahora la tarjeta del que debe lleva **Llamar** (encima
  del enlace que cubre la tarjeta), el menú «…» de cada cliente tiene
  «Llamar al 11 4106-9065» y la ficha muestra **Llamar 11 4106-9065** al
  lado de WhatsApp (con el número a la vista: en la compu no marca, pero se
  lee). El teléfono de «Datos» también se toca
  (`app/admin/clientes/page.tsx`, `[id]/page.tsx`;
  `despues/2-clientes-375.jpg`, `2-ficha-375.jpg`).
- En el cobro, un domingo sin caja abierta: con efectivo dice «Abrí la caja
  para cobrar en efectivo» y ofrece abrirla ahí mismo (bien). Pero al pasar
  a **Transferencia** el error y el cuadro de abrir la caja **quedaban
  colgados**. Ya no (`components/cobros/dialogo-cobro.tsx`).
- El cobro de $ 1.000.000 por transferencia bajó la deuda de Jorge Martínez
  135 de $ 5.576.150 a $ 4.576.150 en la ficha.

**Dudaría:** la lista va «del más atrasado al menos», no del que más debe:
el primero (Raúl Álvarez, $ 5,46 M, 98 días) no es el de mayor deuda (Jorge
Martínez, $ 5,58 M). Es el orden que pidió la clienta («que el sistema
indique a quién darle prioridad»); no se cambió.

### 3. ¿Qué cheques vencen esta semana? Depositar uno

| | Pasos | Pantallas |
|---|---|---|
| Antes | Una de las tres tarjetas de cheques del inicio → bajar hasta «Esta semana» → Depositar → Sí, lo deposité: 3 toques | 1 |
| Después | **Cheques** → Depositar → Sí, lo deposité: 3 toques | 1 |

**Encontrado y arreglado:** al depositar, el aviso decía **«Estado
actualizado.»**: ni qué cheque ni qué pasó. Ahora: «El cheque 10000278
quedó depositado. Falta que el banco lo acredite.»
(`backend/internal/cobros/servicio.go`; `despues/3-depositado-375.jpg`).

**Si se equivoca:** pide confirmar («Depositar el cheque 10000163 por
$ 1.271.010»). Depositado no vuelve a la cartera (solo pasa a acreditado o
rechazado): está bien que lo pregunte.

**Quedó:** el inicio tiene tres tarjetas de cheques («pasados de fecha»,
«vencen esta semana», «vencen en 48 horas») que llevan a la misma pantalla
sin filtro, y sus cifras no coinciden con los grupos de Cheques (ya anotado
en [recorrido-con-volumen.md](recorrido-con-volumen.md); es de
`internal/reportes`). Las tarjetas del cheque muestran el chip «Circuito B»:
es la palabra que eligió la administración en Reglas (`etiqueta_del_circuito`)
y no se tocó.

### 4. Subir el precio de toda una marca un 8 %

| | Pasos | Pantallas |
|---|---|---|
| Antes | **Precios** (menú: Stock y productos → Precios) → Ajustar precios → 8 → **escribir la marca exacta** (el campo no sugería ninguna) → Ver cómo quedan → Subir: 3 pantallas de menú, 6 toques | 2 |
| Después | **Precios** (inicio) → Ajustar precios → 8 → **Qué marca: elegir Masisa** → Ver cómo quedan → Subir 8 % a 1224 precios: 6 toques | 2 |

**Encontrado y arreglado:** «Qué marca» era un campo de texto con
sugerencias, y la pantalla **no le pasaba las marcas**: no sugería ninguna
y había que saber cómo estaba escrita. Ahora es una lista con las marcas
cargadas, y arranca con la del filtro de la pantalla
(`app/admin/precios/dialogo-ajuste.tsx`; `despues/4-marca-lista-375.jpg`,
`4-vista-375.jpg`).

**Si se equivoca:** «Ver cómo quedan» muestra cuántos precios cambian y
cómo quedan algunos antes de hacerlo, y después está **Deshacer el último
ajuste**.

### 5. Ver por qué un pedido está demorado y avisarle al cliente

| | Pasos | Pantallas |
|---|---|---|
| Antes | «31 pedidos atrasados» → **el tablero entero, 85 pedidos, sin marcar cuáles** → adivinar → ficha → bajar hasta «Se entrega el · atrasado» → escribir el WhatsApp a mano (el aviso de arriba ofrecía «pedido recibido») | 2, y no se encuentra |
| Después | «31 pedidos atrasados» → los 31, cada uno con «Atrasado · era para el 24/12» → ficha: arriba «Atrasado: era para el 24/12 · Sigue Sin preparar» → **Avisarle la demora** (WhatsApp con el mensaje escrito): 3 toques | 2 |

**Arreglado** (`app/admin/pedidos/page.tsx`, `[id]/page.tsx`,
`lib/entregas/atraso.ts`):

- `/admin/pedidos?estado=atrasados` deja solos los atrasados, con el mismo
  criterio que el número del inicio (día comprometido pasado, sin entregar
  ni cancelar): 31 y 31. La tarjeta del inicio lleva ahí (un renglón en
  `backend/internal/reportes/inicio.go`).
- Cada tarjeta del tablero dice «Para el 28/12» o, en rojo, «Atrasado · era
  para el 24/12».
- La ficha pone el atraso arriba: qué lo frena (la etapa y el corte que
  espera) y tres botones: **Avisarle la demora** (WhatsApp gratis desde el
  teléfono, con «Tu pedido PED-28638 viene con demora…»), **Llamar** y
  **Cambiar el día**. Sin preparar, el «Avisarle: pedido recibido» ya no se
  ofrece al lado.
- Prueba: `tests/atraso.test.ts`.

Capturas: `antes/5-pedidos-375.jpg`, `5-pedido-375.jpg`;
`despues/5-atrasados-375.jpg`, `5-pedido-375.jpg` (y a 1280).

**Quedó:** Go cuenta como atrasado también el pedido sin día propio cuyo
presupuesto decía «lo necesito para»; la lista del tablero trae solo el día
del pedido. En esta base son 0 de 31; si aparecen, el filtro mostraría
menos que el número.

### 6. Autorizar un descuento que pide un vendedor desde el mostrador

| | Pasos | Pantallas |
|---|---|---|
| Antes y después | Arriba del inicio, «Pide autorización · $ 48.500 abajo del precio · Volumen vendedor1 · Aserradero» → **Autorizar**: 1 toque | 1 |

Bien resuelto: es lo primero que se ve, con «No» y «Autorizar» grandes. Lo
único: después quedaba «Autorizado.» para siempre, sin decir cuál. Ahora
dice «Autorizado: $ 48.500 abajo del precio · Volumen vendedor1» y se va
solo (`components/admin/autorizaciones-pedidas.tsx`).

### 7. Dar de alta un empleado con su rol, y dar de baja a otro

| | Pasos | Pantallas |
|---|---|---|
| Antes | Menú → Configuración → Personal → nombre, correo, puesto → Dar de alta; para la baja, «…» de la persona → Dar de baja → Sí, dar de baja: 9 toques | 3 |
| Después | **Alta o baja de un empleado** (pastilla del inicio) → lo mismo: 7 toques | 2 |

El alta deja el link para que elija su contraseña («Copiar link», «Mandar
por WhatsApp») y la baja pide confirmar, dice qué pasa y se deshace desde
«Dados de baja» → «Volver a dar de alta». **Dudaría:** «Dar de baja» está
dentro del «…» de cada persona; es lo destructivo y está confirmado, se
dejó así.

### 8. Ver cuánta plata hay en cada caja y en la caja fuerte

| | Pasos | Pantallas |
|---|---|---|
| Antes | Menú → Cobrar y facturar → Caja: 2 toques; un domingo, «Sin turno abierto» y **ninguna cifra**; la caja fuerte en cero no aparecía | 1 |
| Después | **La caja** (inicio): 1 toque; «$ 54.160 al cerrar el 26/12» y «Caja fuerte $ 0» en cada sucursal | 1 |

**Arreglado:** sin turno abierto, cada sucursal dice lo que se contó al
cerrar su último turno del mes, y la caja fuerte se ve siempre, también en
cero (`app/admin/caja/page.tsx`, `caja-fuerte.tsx`;
`antes/8-caja-375.jpg` → `despues/8-caja-375.jpg`).

### 9. Cambiar el horario de una sucursal y una foto del sitio

| | Pasos | Pantallas |
|---|---|---|
| Antes | Menú → Configuración → Teléfonos y horarios → escribir → Guardar (barra de abajo, «1 cambio»): 4 toques; la foto: Configuración → Textos y fotos del sitio → «Cambiar la foto» | 2 + 2 |
| Después | **Horarios y teléfonos** / **Fotos y textos del sitio** (pastillas del inicio): un toque menos cada una | 1 + 1 |

Bien: el aviso «Guardado. Ya se ve en todo el sitio y lo dice el bot.» y la
barra «1 cambio · Guardar» que no deja irse sin guardar. **Dudaría:** «Textos
y fotos del sitio» son 25.000 px en el teléfono (unos 800 campos); se llega
por la página («Portada») y cada campo tiene «Ver dónde está». No se tocó.

### 10. Ver qué pasó con el bot hoy y responder a quien pidió una persona

| | Pasos | Pantallas |
|---|---|---|
| Antes | WhatsApp → **«Derivadas»** → la conversación → escribir → Enviar → (tope alcanzado) «Mandar igual» o «Contestar desde el teléfono»: 5 toques | 1 |
| Después | **WhatsApp** (inicio) o la tarjeta «clientes piden hablar con una persona» → **Piden una persona** → lo mismo | 1 |

**Arreglado** (`app/admin/whatsapp/bandeja.tsx`, un texto en
`reportes/inicio.go`):

- «Derivadas» era la palabra del bot: el filtro dice **Piden una persona** y
  la tarjeta del inicio «cliente pide hablar con una persona».
- «**Meta** este mes: USD 55,56 de USD 10,00» se leía como un objetivo: dice
  «WhatsApp cobró este mes USD 55,56 de USD 10,00».

Bien: con el tope alcanzado, antes de mandar avisa que se cobra y ofrece
«Contestar desde el teléfono (gratis)».

**Hecho después (27/12):** «¿qué pasó con el bot hoy?» tiene respuesta:
`internal/whatsapp/resumen_del_bot.go` (GET `/api/v1/admin/whatsapp/resumen-del-bot`)
cuenta, en hora argentina, cuántas personas escribieron, cuántas resolvió el
bot solo, cuántas pidieron una persona y cuántas esperan («Para contestar»),
los presupuestos, carritos, links de pago y lo cobrado, y los temas más
preguntados; con los últimos siete días para comparar. Va en una tarjeta del
inicio de administración (solo con el bot prendido, con «Contestar a los N
que esperan») y en una franja arriba de la bandeja. El chip «Ventana
abierta» ahora dice «Se le puede escribir hasta las 18:40» (o «hasta mañana
a las …»).

**El registro de derivaciones (27/12):** cada vez que el bot pasa una charla
a una persona queda una fila en `whatsapp_derivaciones` (migración 01240,
`internal/whatsapp/derivaciones.go`): cuándo, el motivo y la razón corta
(«pidió un descuento»), si siguió por la bandeja o con el enlace al WhatsApp
de la persona (y si lo abrió), cuándo la tomó alguien (escribió desde el
panel o el teléfono, «Atiendo yo», asignada) y cuándo terminó (resuelta o
devuelta al bot). Una sola función deriva (`pasarAPersona`).

- «Pidieron una persona» cuenta las conversaciones derivadas en el día por el
  registro: la que se resolvió sin escribirle ya no cuenta como del bot.
- «Esperan» son las de «Para contestar», que ahora también muestra la que el
  bot pasó a la bandeja y nadie tomó aunque lo último sea el pase del bot
  (con el enlace, la charla sigue en el otro teléfono y no espera acá).
- La franja suma **Por qué pidieron una persona** (las cinco razones más
  frecuentes, por persona) y la ficha de la conversación una línea con la
  última derivación y qué pasó después.
- La migración carga las que siguen derivadas de la última semana.

### 11. Cerrar el mes para el contador

| | Pasos | Pantallas |
|---|---|---|
| Antes | Menú → Números del negocio → Cierre del mes: abre **diciembre, que no se cierra**, con dos botones naranjas («Todo el mes para el contador» y «Asientos en CSV») → elegir noviembre en el selector → Cerrar noviembre → Cerrar con 8 avisos: 5 toques | 1 |
| Después | **Cerrar el mes** (inicio) → **Cerrar noviembre** (arriba, el único naranja) → Cerrar noviembre → Cerrar con 8 avisos: 4 toques; «Todo el mes para el contador» al lado | 1 |

**Arreglado** (`app/admin/cierre/page.tsx`):

- Si el mes anterior sigue abierto, la administración ve **Cerrar
  noviembre** primero (lleva a ese mes).
- Un solo botón naranja: «Cerrar <mes>» cuando se puede cerrar, si no «Todo
  el mes para el contador». «Asientos en CSV» queda siempre en segundo plano
  (el .zip ya los lleva).
- Con un año de datos, «Tarjetas a acreditar $ 3.981.616.620,00» se salía de
  la cuarta columna y **daba scroll lateral a 1280**; van con `CifraGrande`
  (también los importes por medio de Cobranzas, que se salían a 375).

**Si se equivoca:** cerrar pide confirmar y dice cuántos avisos quedan;
cerrado, se reabre con «Reabrir» y un motivo.

**Quedó:** el subtítulo dice «6043 asientos» y el resultado «con CAE»; es la
pantalla del contador también y no se tocó.

## Lo que quedó (documentado, no cambiado)

- **Las tres tarjetas de cheques del inicio** y sus cifras (tarea 3), de
  `internal/reportes`.
- **«Llamar al que más debe»**: la lista ordena por atraso, no por monto
  (tarea 2); un orden «más deuda primero» pide un parámetro nuevo en Go.
- **Las capturas del manual** de «¿Cómo cierro el mes?» y «¿Cuánto me debe un
  cliente?» siguen siendo las de antes para los pasos que no cambiaron; las
  nuevas (pedido atrasado, llamar) se sacaron a 1280 con esta base.

## Pruebas

- `nice npx tsc --noEmit`: sin errores.
- vitest puntual: `tests/atraso.test.ts` (nueva), `cifra-grande`, `manual`,
  `bandeja-whatsapp`, `acceso`, `panel-detalles` y otros: 72 pasan.
- Go: `go build` y `go vet` de `cobros` y `reportes`; `go test -p 1` de
  `cobros` (`-run 'Cheque|Rechaz|Cartera'`) y `reportes`
  (`-run 'Inicio|ParaHoy|Pendiente|Dueno'`): ok.
- Sin scroll lateral a 375 ni a 1280 en Inicio, Cierre, Cobranzas, Cheques,
  Precios, Personal, Teléfonos y horarios, Reportes, Caja, Pedidos y
  WhatsApp.
