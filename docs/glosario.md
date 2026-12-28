# Glosario: una palabra por cosa

Cada cosa del negocio se llama igual en el panel, el mostrador, el taller, el
portal, el sitio, los correos, el WhatsApp, los PDF, el bot, los mensajes de Go
y el manual. Se eligió la palabra que ya dominaba y que usa la dueña.

`tests/glosario.test.ts` falla si vuelve una palabra descartada (sin contar
comentarios ni pruebas). Si hace falta una palabra nueva, va acá primero.

## Los documentos

| Se dice | No se dice | Notas |
|---|---|---|
| **Presupuesto** | cotización, «Pedir cotización» | «cotizar» y «A cotizar» siguen como verbo: ponerle precio a algo (un flete, un producto sin precio). En los cortes, el paso «Cotizado» es del corte. «Cotización» solo es la del dólar. |
| **Pedido** | orden, «esta venta» en el pedido | «Venta» es la del mostrador («Nueva venta», «Anular la venta») y los «avisos de venta» del teléfono, que es como los pidió la clienta. «Orden» es solo la **orden de compra** al proveedor. |
| **Remito** | constancia | El remito firmado es «el remito firmado». |
| **Retiro en sucursal** | «Retira en el local» | Con la sucursal elegida: «Retira en Casa Central». |
| **Envío** | — | «Envío a domicilio» en el papel. |
| **Sin cargo** | sin costo | |
| **Nota de crédito** | NC | «Devolución» es la operación (devolver mercadería o plata), no el papel. El libro IVA compras sigue con «NC A» / «ND A», que es como lo lee el contador. |
| **Recibo** | — | |
| **Corte** | orden de corte | |

## Los números

Siempre el número entero, como lo arma Go (`backend/internal/numeracion`):

| Documento | Formato |
|---|---|
| Pedido | `PED-1234` |
| Presupuesto | `P-2026-0001` |
| Corte | `CRT-1234` |
| Remito | `REM-0045` |
| Recibo | `REC-0012` |
| Orden de compra | `OC-0007` |
| Inventario | `INV-0003` |
| Traslado | `TRA-0009` |
| Retazo | `R-12` |
| Factura, nota de crédito | `Factura A 0003-00000127` (`numeroFormateado` en TS, `fiscal.NumeroFormateado` en Go) |
| Cheque | `N° 00412345` |

Nunca «pedido 1234» sin el `PED-` (las fichas del correo lo cortaban), ni `#123`.

## La gente y los lugares

| Se dice | No se dice | Notas |
|---|---|---|
| **Cliente** | comprador | «Profesional» es el tipo de cuenta (**cuenta profesional**), no otra palabra para cliente. «Mayorista» es la lista de Moldava. |
| **Sucursal** | local | «El local» como «el negocio» en una frase del sitio puede quedar; para elegir o nombrar una sucursal, «sucursal». |
| **Casa Central** | Central | |
| **Aserradero** | — | Es la sucursal y el puesto. «Taller» es la pantalla y el área de corte (`/taller`, «En el taller»). |

## La plata

| Se dice | No se dice |
|---|---|
| **Efectivo** | |
| **Débito** | tarjeta de débito |
| **Crédito** | tarjeta de crédito (con la tarjeta y las cuotas: «Crédito · Naranja · 6 cuotas») |
| **Transferencia** | transferencia bancaria |
| **Depósito bancario** | depósito (a secas, como medio) |
| **Cheque**, **e-Cheq** | eCheq |
| **Mercado Pago** | MP, MercadoPago |
| **Cuenta corriente** | «A cuenta» como etiqueta, Cta. cte., CC |
| **Saldo a favor** / «le queda a favor» | crédito a favor, plata a cuenta |
| **Caja fuerte** («a la caja fuerte», «de la caja fuerte») | tesoro, bóveda, «a caja fuerte» |

«Vender a cuenta» y el botón **Anotar a cuenta** del mostrador quedan: son el
verbo, no el nombre del medio.

## Los dos circuitos

Lo facturado es **con factura** (en las pantallas, «Facturas»). Lo otro se
llama como diga la regla «El circuito sin factura se llama»: **B** (de
arranque), **Sin factura** o **Interno** (`lib/circuito.ts`,
`backend/internal/reglas/circuito.go`). Nunca «blanco» ni «negro». En el
manual no se nombra.

## Los estados

Los del panel están en `components/admin/etiqueta-estado.tsx`; el buscador de
Go (`backend/internal/buscador`) y las planillas usan los mismos.

| Cosa | Estados |
|---|---|
| Pedido | Sin preparar · Preparando · Listo (si se retira: **Listo para retirar**) · En camino · Entregado (si se retiró: **Retirado**) · Cancelado |
| Presupuesto | Pendiente · En revisión · Enviado · Aceptado · Rechazado · Vencido |
| Pago del pedido | Sin cobrar · Pagado · Pago parcial · Rechazado · Reintegrado |
| Cobro online | Sin pagar · A verificar · Acreditado · Rechazado · Reintegrado · Cancelado |
| Cheque (panel) | Por recibir · En cartera · Entregado · Depositado · Acreditado · Rechazado · Anulado · Cancelado |
| Corte | En cola · En la máquina · Terminado · Retirado · Anulado (se guarda como `cancelado`) |
| Factura | Borrador · Sin autorizar · Autorizada · Anulada · Rechazada por ARCA |
| Remito | Preparado · Entregado · Anulado (en la ficha del pedido: Sin firmar · Firmado) |
| Recibo | Emitido · Anulado |

«Anular» es para lo que tiene número fiscal o de caja (factura, recibo, remito,
cheque, venta del mostrador, inventario, traslado, el corte cargado mal);
«Cancelar» es para lo que todavía no pasó (pedido, envío de una campaña,
ajuste programado).

Tres pares que parecen lo mismo y no lo son, a propósito:

- **Pagado** es el pedido (ya no debe nada); **Acreditado** es la plata que
  llegó (un cobro online, un cheque). Un pedido queda «Pagado» cuando su
  cobro queda «Acreditado».
- **Retirado** y **Entregado** cierran el pedido igual: «Retirado» si lo vino
  a buscar a la sucursal, «Entregado» si se lo llevamos. La pastilla, el paso
  y el aviso al cliente dicen lo mismo según el caso.
- **Sin cobrar** es lo que falta cobrar, en la pastilla y en el resumen
  («$ 120.000 sin cobrar»). La pantalla se llama **Cobranzas**, y en la caja
  el renglón también («Cobranzas»); el grupo del menú es **Cobrar y
  facturar**.

Lo que lee el cliente usa sus palabras, a propósito: «Aceptado» y «Endosado»
para sus cheques (no sabe qué es la cartera), «Estamos preparando tu pedido»,
«Tu corte está listo».

## Las plantillas de WhatsApp en Meta

No se cambian desde el código: un cambio va en `lib/whatsapp/plantillas-base.ts`,
en `docs/WHATSAPP.md` y en Meta a la vez, y Meta lo vuelve a revisar. Al 28/12
ninguna está confirmada como aprobada (el estado `APPROVED` del archivo es el
de arranque, `metaId` vacío; producción usa el número de prueba). Son 12:
`pedido_recibido`, `pedido_preparando`, `pedido_listo`, `pedido_en_camino`,
`pedido_entregado`, `corte_listo`, `presupuesto_enviado`, `documento_adjunto`,
`recibo_emitido`, `cheque_rechazado`, `recordatorio_saldo`,
`retomar_conversacion`. Ya usan las palabras de este glosario.

## Cómo se pregunta y cómo se avisa

Las reglas están en `lib/confirmacion.ts` y las cuida
`tests/confirmaciones-iguales.test.ts`.

- **Antes de lo que no tiene vuelta** (borrar, anular, cancelar, dar de baja),
  el diálogo `Confirmar` (`components/admin/confirmar.tsx`). El título pregunta
  nombrando la cosa: **«¿Anular PED-1234?»**. Si no se puede deshacer, el
  detalle termina en **«No se puede deshacer.»** y el botón va en rojo; si se
  puede, dice cómo.
- **Los botones del diálogo**: abajo a la derecha. **Volver** a la izquierda,
  la acción a la derecha, con un verbo («Anular», «Borrar»), nunca «Aceptar».
  Nunca «Mejor no» ni «Cancelar» para no hacer nada (al lado de «Cancelar el
  pedido» confundía).
- **Los formularios en la página**: abajo a la izquierda, primero la acción
  («Guardar») y al lado **Cancelar**, que descarta lo que se cambió.
- **El aviso de éxito** dice qué pasó y con qué número: **«PED-1234
  cancelado.»** (`hecho()` en `lib/confirmacion.ts`).
- **Deshacer**: el aviso trae el botón **Deshacer** donde se puede (fotos,
  retazos, stock, carrusel, ajustes de precios).
- **Los errores** dicen qué hacer (`conPasoASeguir` en `lib/api/mensajes.ts`).
- **Un botón apagado dice por qué**, al lado o al pasar el dedo.
- **Las teclas**: Enter pasa al campo siguiente y en el último envía.
  **Ctrl + Enter** hace lo principal en todo el sistema: cobra en el mostrador
  y envía el formulario en el panel. En el mostrador, Alt + letra (Alt+T está
  tomada por los avisos); en el panel, Ctrl + K busca y Alt + W manda por
  WhatsApp, igual que en el mostrador.
