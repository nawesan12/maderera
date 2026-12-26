# La tienda encendida

Recorrido del 26/12/2026 de todo el lado del cliente con `tienda_activa = si` y
`stock_visible = si`, en una base de pruebas, como lo usarían personas reales,
a 375 px y 1280 px, en claro y oscuro. Lo encontrado se arregló en la misma
tanda; abajo queda lo que depende de la clienta para prenderla en producción.

Las capturas están en `.playwright-mcp/tienda/` (fuera del repo: la carpeta
está en `.gitignore`), y las del rediseño de la compra, antes y después, en
`.playwright-mcp/tienda/checkout/`.

## Cómo se levanta para probar

1. Una base nueva en el Postgres de pruebas (`mjbj-pruebas`, puerto 55480):
   `create database mjbj_cliente`, y `mjbj migrar` con `DATABASE_URL` apuntando
   ahí.
2. Sembrado: `lib/db/seed.ts`, `seed-negocio.ts`, `seed-contenido.ts`,
   `seed-ventas.ts` y `seed-demo.ts` (con `npx tsx`, el mismo `DATABASE_URL`).
   Dejan catálogo con precios, stock en las dos sucursales, tres zonas de envío
   (todas «a cotizar»), las listas profesional y constructora y dos eventos.
3. Usuarios: `mjbj usuario staff --email … --role admin` y
   `mjbj usuario cliente --email …`.
4. Prender la tienda en esa base:
   `insert into site_settings(clave, valor) values ('tienda_activa','si'), ('stock_visible','si') on conflict (clave) do update set valor = excluded.valor`.
5. La API (`mjbj api`, `API_ESCUCHAR=:8980`) y el worker (`mjbj worker`) con
   `PAGOS_PROVIDER=demo`, `EMAIL_PROVIDER=demo` y `WHATSAPP_PROVIDER=demo`, y
   Next con `API_URL=http://localhost:8980` (`nice npx next dev -p 3600`).
   Siempre `localhost`, no `127.0.0.1`.

**El link mágico en desarrollo.** Con `EMAIL_PROVIDER=demo` no sale ningún
correo: el proveedor de demostración deja en el registro de la API (los de
sesión: confirmar el correo, invitaciones, «mandame un link») o del worker
(los de la cola: pedido recibido, pago acreditado) una línea `email.demo` con
`para`, `asunto` y `enlaces`. El link de entrar es el `…/entrar/<token>` de
esa línea. Los correos completos (HTML y texto) quedan además en
`notifications_log.reenvio` de la base.

## Lo recorrido, por persona

### Particular sin cuenta

Busca «fenolico» sin tilde (aparece), filtra por rubro, abre la ficha, elige
el espesor, lo agrega; arma un corte a medida en `/corte` (4 piezas de
0,60 × 0,40 en melamina) y lo suma al carrito; confirma con retiro y Mercado
Pago (simulado: rechazado, pendiente y aprobado); vuelve al seguimiento por el
link. Otra compra con envío a una zona «a cotizar», una dirección rara
(«Calle 12 bis Nº 4.567, Barrio "Los Ñandúes" — portón verde 🚪»), efectivo y
doble clic en confirmar.

- **Arreglado — el seguimiento decía «Listo, recibimos tu pedido» con el tilde
  verde a un pago rechazado o todavía sin pagar**, y el botón de pagar quedaba
  abajo del detalle. Ahora dice «Falta el pago» o «El pago no se aprobó» y el
  pago va arriba (`09-rechazado-375.png` antes,
  `checkout/despues-pedido-falta-pagar-375-oscuro.png` después).
- **Arreglado — el correo del pedido decía «Corte a medida · 4 piezas (5
  pasada)»**: la unidad ahora concuerda («5 cortes», «3 placas»).
- **Arreglado — una placa con fracciones cargadas pero que se vende «solo
  entera»**: `/corte` cotizaba un cuarto y el carrito cobraba la entera. La
  calculadora ya no ofrece fracciones de una placa que no se vende partida.
- Bien: doble clic hace un solo pedido; la dirección rara se guarda tal cual;
  el corte del carrito cobra la fracción (¼ de placa + pasadas) igual que la
  calculadora; el descuento del 10 % en efectivo se ve y se cobra; la
  reserva de stock queda en la sucursal elegida.

### Particular que crea cuenta

Desde el seguimiento toca «Crear cuenta», se registra, abre el link de
confirmar el correo (del registro `email.demo`), y el pedido sin cuenta pasa a
su cuenta. Con el pedido entregado deja una reseña desde «Mi cuenta ›
Reseñas».

- **Arreglado — el botón decía «Publicar reseña»** y la reseña queda para
  revisar antes de publicarse: ahora «Enviar reseña», como el estado
  «Enviada».
- Bien: el pedido aparece en «Mis pedidos», la reseña entra pendiente al
  panel.

### Profesional

Pide la cuenta en `/profesionales` (tres pasos, valida el CUIT), el admin la
habilita con la lista profesional y $ 300.000 de límite, ve sus precios «+
IVA», el −5 % llevando 10 o más (escala de la lista), compra a cuenta
corriente dentro del límite, intenta pasarse (la opción se ve apagada con el
motivo y el disponible), e invita a una persona.

- **Arreglado — el correo de invitación decía «Carlos Carpintero te invitó a
  la cuenta de Carlos Carpintero»**: con el titular persona dice «a su
  cuenta».
- **Arreglado — una persona invitada sin permiso de hacer pedidos llenaba
  todo el formulario y recién al confirmar leía «El titular no te dio permiso
  para esto»** (`42-persona-sin-permisos-error-375.png`). Ahora la compra se
  lo dice antes de pedirle nada (`checkout/despues-persona-sin-permiso-375.png`).
- **Arreglado — a la persona invitada el formulario le ponía el nombre del
  titular**; ahora el suyo.
- A propósito, no es un error: con la lista diferenciada no se ofrece Mercado
  Pago (el precio mayorista es de contado), y «pedir» arrastra «ver precios».

### Eventos

Se anota a un taller con cupo (solo profesionales), el cupo se llena, quien
no es profesional ve «Sin lugares disponibles», se da de baja y el lugar
vuelve. El evento con precio pasa por el cobro.

- Bien en todo. Quedó para pulir: tras darse de baja no hay un «Liberaste tu
  lugar», el formulario aparece de nuevo sin aviso.

### Bordes

- **Producto sin stock**: ahora la sucursal dice «No tiene todo lo que
  pediste · Falta: MDF» **antes** de confirmar
  (`checkout/despues-sin-stock-375.png`); antes se enteraba al tocar
  confirmar. Go lo vuelve a mirar con el candado.
- **Precio que cambia**: el carrito avisa «El precio de un producto cambió»
  y muestra el nuevo; se cobra el de la base.
- **Link de pago vencido (48 h)** — **arreglado, era el más caro**: un pedido
  vencido por el worker seguía aceptando el pago desde el link viejo; el
  pago quedaba «en revisión» para devolver y el cliente leía «No se acreditó
  el pago a tiempo». Ahora la preferencia de Mercado Pago vence con el pedido
  (`expiration_date_to` y `date_of_expiration`, que también corta los cupones
  de Rapipago y Pago Fácil), un pedido cancelado no abre un cobro nuevo, y si
  igual llega un pago tarde el seguimiento dice que se le devuelve.
- **Botón de pagar tocado dos veces**: un pedido (lo frena la pantalla y Go
  bloquea el carrito).
- **Volver atrás o recargar en la compra**: ahora no se pierde nada (lo
  elegido queda en la pestaña hasta que el pedido sale).
- **Dos pestañas**: la segunda que confirma recibe «ya confirmado» (Go
  bloquea el carrito); no se recorrió a fondo.
- **Sesión vencida a mitad**: no se recorrió.

### Del lado del panel

Cada compra aparece en Pedidos con su estado de cobro (pagada sin «Sin
cobrar», efectivo con «Cobrar»), la mercadería reservada en la sucursal, el
aviso «Venta nueva» al panel (push, omitido en local) y los correos al
cliente en la cola (pedido recibido, pago acreditado). Quedó anotado para el
panel, sin tocar: un pedido con envío «a cotizar» no se distingue en la
lista de uno con flete ya fijado.

## El rediseño de la compra

Pedido de Nahuel, en commits `[Checkout]`. Antes y después en
`.playwright-mcp/tienda/checkout/` (`antes-*` y `despues-*`, 375 y 1280,
claro y oscuro).

- En el orden en que se piensa: **cómo lo recibís → tus datos → cómo pagás**,
  en una sola página con un solo botón.
- Retiro o envío en dos tarjetas grandes; cada sucursal con dirección,
  horario y si tiene todo; el envío con la zona y el «a cotizar» explicado en
  una línea.
- El resumen siempre a la vista (a la derecha en la compu; en el teléfono, el
  total y el botón fijos abajo con el detalle desplegable), el total que
  cambia con la entrega y el medio, el descuento de cada medio en su opción,
  el ahorro por cantidad y **cuándo se puede retirar** («Listo hoy desde las
  14 h»; con un corte, «te avisamos cuando esté»).
- Errores al lado del campo, con el foco en el primero; los de Go vuelven
  con su campo.
- Con sesión, los datos en un renglón con «Cambiar»; la nota, a pedido.
- Radios de verdad (teclado y lector de pantalla), 44 px, sin scroll lateral
  a 375.
- El carrito, con el total y «Continuar» fijos abajo en el teléfono.
- Todos los textos nuevos nacen editables en «Textos y fotos del sitio ›
  Compra y pedido» y «Seguimiento del pedido».

## Lo que hace falta para prenderla en producción

Depende de la clienta (o de Nahuel con ella):

1. **Mercado Pago conectado**: tocar «Conectar» en `/admin/pagos` (la app y el
   webhook ya están en la VPS). Sin eso la compra no ofrece Mercado Pago.
2. **Precios cargados** en la lista general para todo lo que se vende online
   (lo que no tiene precio se ofrece «a cotizar» por WhatsApp).
3. **Stock real cargado** antes de `stock_visible = si` (en producción está en
   cero); si no, todo se ve «sin stock».
4. **Las fracciones por producto**: qué placas se venden partidas
   (`Productos › Forma de venta: entera o fracciones`). Sin eso el corte cobra
   la placa entera.
5. **Zonas de envío**: hoy todas son «a cotizar»; si alguna tiene tarifa
   fija, cargarla en el panel.
6. **Datos para transferir**, si se quiere ofrecer transferencia (sin ellos
   no se ofrece).
7. **Correo saliendo** (Stalwart o el proveedor elegido) para los avisos del
   pedido y el link mágico.
8. Recién entonces `tienda_activa = si` y `stock_visible = si` desde
   Configuración.
