# Las objeciones del sábado a la mañana

Sábado, 9:30, cola en el mostrador. Lo que el personal le diría a la dueña
si algo lo frena, recorriendo cada puesto como lo usaría una persona: el
mostrador con teclado y en la tablet (1024 px), el taller en el teléfono
(375 px) y en la tablet, el depósito en el teléfono y el reparto. Sobre una
copia de la base local, con el usuario de cada rol (vendedor, depósito,
aserradero) y datos cargados como en un día real: consumidor final, una
empresa responsable inscripta en cuenta corriente, un carpintero con la
lista profesional, un código de barras en el MDF de 18.

Cada objeción: **lo que diría**, por qué pasaba, qué se cambió y cómo se
comprobó. Los tiempos son de la instancia de desarrollo (Next en modo dev,
Go compilado), así que en producción son iguales o menores.

## Mostrador

### S-01. «Busco pino y me salen doce listones sin precio»

- **Por qué:** la búsqueda del navegador (la copia local, la que anda sin
  internet) no tenía el escalón del medio que sí tiene Go: «tiene una palabra
  del nombre que empieza así». Todo lo que no *empezaba* con «pino» quedaba
  igual, y desempataba el orden del catálogo: los listones (pino en la
  categoría) tapaban al «Tirante Pino Tratado». Y lo sin precio, que no se
  puede vender, salía primero y el Enter decía «no tiene precio».
- **Cambio:** el mismo orden que Go en los dos lados (código, números
  sueltos, nombre en tres escalones) y, a igual relevancia, lo que tiene
  precio antes.
- **Comprobado:** «pino» trae primero los tirantes y el machimbre con
  precio. Prueba en Go (`TestBuscarPoneLoVendibleAntes`) y en vitest
  (`tests/objeciones-sabado.test.ts`).

### S-02. «Escribí las medidas del corte y me hizo nueve renglones vacíos»

- **Por qué:** en el corte a medida, Enter era «otra medida» desde
  cualquier campo. «600 Enter 400 Enter 4 Enter», como en el resto del
  mostrador, dejaba cada número en un renglón nuevo, solo con el largo.
- **Cambio:** Enter avanza largo → ancho → cantidad; desde la cantidad,
  con la pieza completa, abre la medida siguiente (y no duplica un renglón
  vacío). La pieza que no entra en la placa se marca en rojo en su renglón;
  el aviso estaba solo en la otra columna. Quitar y Veta, de 44 px.
- **Comprobado:** tres piezas cargadas solo con teclado: el foco recorre
  ancho, cantidad, largo de la siguiente; quedan 3 renglones + 1 vacío; la
  de 3000 × 500 queda marcada.

### S-03. «Para partir el pago tengo que ir con el mouse al segundo»

- **Por qué:** en el pago partido, Enter en el importe del primer medio no
  hacía nada; el segundo se completaba con lo que falta solo al tocarlo.
- **Cambio:** Enter pasa al importe siguiente, que ya trae el resto.
- **Comprobado:** «100000 Enter» deja el foco en el medio 2 con 148.566.

### S-04. «¿Se cobró o no?»

- **Por qué:** el aviso decía «Venta PED-1121 registrada.» para todo:
  efectivo, transferencia y cuenta corriente. «Registrada» no dice si entró
  plata, cuánta ni por dónde, y es lo que se mira con el cliente delante.
- **Cambio:** «PED-1125 cobrada: $ 400.100 en efectivo + transferencia.» o
  «PED-1122 anotada a la cuenta de Pérez Construcciones: $ 123.450.», con el
  total que guardó Go. El reintento dice «No se cobró dos veces».
- **Comprobado:** venta partida y a cuenta en la pantalla; tres
  Ctrl+Enter seguidos hacen una sola venta (una fila en la base).

### S-05. «El cheque es el único que no tiene tecla»

- **Por qué:** Alt+1 a Alt+4 eligen el medio por su lugar; el cheque es el
  quinto.
- **Cambio:** Alt+5. La ayuda dice «Alt + 1 a 5».
- **Comprobado:** Alt+5 marca «Cheque en papel».

### S-06. «Pasé un código que no estaba y se me llenó un cartel de números»

- **Por qué:** un código de barras sin producto abría «Cargar a mano», y los
  siguientes códigos que tiraba el lector se pegaban en «Qué es»:
  «779123…7791234…».
- **Cambio:** solo dígitos (8 a 14) y sin resultado: avisa «El código … no
  está cargado en ningún producto» y limpia el buscador. Lo demás sigue
  abriendo la carga a mano.
- **Comprobado:** tres pasadas seguidas del código cargado suman 3 al mismo
  renglón; el desconocido avisa y no abre nada.

### S-07. «Se me cerró y me mandó a la página de los clientes»

- **Por qué:** con la sesión vencida, el cobro llevaba a `/ingresar`, que
  dice «Para seguir pedidos, presupuestos y tu cuenta corriente» y ofrece
  crear una cuenta.
- **Cambio:** volviendo al mostrador, el taller o el panel, la pantalla dice
  «Se cerró la sesión. Entrá de nuevo y seguís donde estabas.» y no ofrece
  crear cuenta.
- **Comprobado:** borrando la sesión con la venta cargada: al entrar de
  nuevo vuelve al mostrador con la venta intacta y sin cobrar (ninguna
  fila nueva).

### S-08. «En la tablet no veo quién está logueado»

- **Por qué:** a 1024 px la barra de arriba no partía hasta `lg` y, con el
  desplegable de la terminal del ancho de su opción más larga, el nombre de
  quien vende quedaba cortado afuera.
- **Cambio:** el desplegable con ancho fijo; Panel, sucursales, terminal y
  caja de 44 px.
- **Comprobado:** a 1024 y 1280 la barra no desborda (scrollWidth = ancho).

### S-09. «Para cerrar la caja tengo que ir con el mouse»

- **Por qué:** en el arqueo, Enter en «Contá el efectivo» no hacía nada; y
  recién cerrada, arriba seguía diciendo «contá la plata y cerrala» al lado
  de «Caja cerrada».
- **Cambio:** Enter va de lo contado a las notas y de las notas al botón
  (sin apretarlo: cerrar es a propósito). La línea de «abierta desde» se va
  apenas se cierra.
- **Comprobado:** cierre con faltante solo con teclado, 169 ms.

### S-11. «Abrí la caja y me quedó el cartel abierto»

- **Por qué:** abierta desde la barra (lo primero del día), el panel de la
  caja quedaba abierto y sin foco: el primer cliente esperaba un Esc. Solo
  se cerraba si se había abierto desde «Cobrar».
- **Cambio:** abierta la caja, el panel se cierra, dice «Caja abierta.» al
  lado del total y el cursor vuelve al buscador.
- **Comprobado:** Alt+K, Enter: sin diálogo y con el foco en el buscador.

## Taller

### T-01. «Toqué Empezar en el que no era y no le acierto al Deshacer»

- **Por qué:** el «Deshacer» del aviso medía 24 px de alto: con guantes no
  se le acierta.
- **Cambio:** los botones de los avisos miden 44 px en todo el sistema.

### T-02. «Los botones de la sucursal son chiquitos»

- **Por qué:** Todas / Casa Central / Aserradero y el nombre de cada corte
  (que abre la ficha) medían 40 px.
- **Cambio:** 44 px; los filtros son el componente compartido del panel.
- **Comprobado:** a 1024 y 375, ningún botón ni enlace del taller por debajo
  de 44 px.

## Depósito

### D-01. «Vino 40 de 40… ¿de qué?»

- **Por qué:** la recepción de una orden cuyo producto se borró del
  catálogo mostraba los renglones sin nombre (el nombre salía solo del
  catálogo). Go ya frenaba la confirmación, pero recién al final.
- **Cambio:** el renglón usa la descripción de la orden y dice «Ya no está
  en el catálogo» desde el principio.
- **Comprobado:** `TestRecepcionDeUnProductoQueYaNoEsta`.

### D-02. «Vinieron 100 de 120: ¿los otros 20 quedan pedidos?»

- **Por qué:** al corregir «Vino» la pantalla seguía diciendo «de 120» sin
  más, y la confirmación no decía qué pasaba con lo que faltó.
- **Cambio:** al lado dice «faltan 20» (o «5 de más»), y antes de confirmar:
  «Lo que falta queda pendiente en la orden: 20 de Tirante…».
- **Comprobado:** a 375 px, recibir con faltante: 466 ms abrir, 569 ms
  confirmar; la orden queda parcial.

## Tiempos medidos

| Acción | Tiempo |
|---|---|
| Buscar con la copia local | instantáneo (antes del siguiente cuadro) |
| Cobrar (efectivo, partido, cuenta corriente) | 232–335 ms |
| Abrir el corte a medida / agregarlo a la venta | 74 ms / 66 ms |
| Recibir el camión / confirmar | 466 ms / 569 ms |
| Cerrar la caja | 169 ms |
| Empezar un corte en el taller | 138 ms (1,26 s en modo dev) |
| Abrir el mostrador / el taller (build de producción) | 1,07 s / 1,14 s |

## Lo que se miró y está bien

El doble Ctrl+Enter no cobra dos veces; el foco vuelve al buscador después
de cada renglón, del corte y del cobro; F2 cambia la cantidad del último;
«3*tirante» suma tres; la media placa con Mayús/Alt+Enter; la cuenta
corriente con su límite y Factura A sola para el responsable inscripto; la
venta sin stock avisa lo que falta; la anulación pide la clave de un admin;
el arqueo dice falta/sobra con la palabra; la recepción pide un segundo
toque porque no se deshace.

## Lo que depende de afuera

- Toda venta con factura dice «el comprobante no se pudo crear: no hay
  punto de venta» en la copia local: es el certificado de ARCA, pendiente.
