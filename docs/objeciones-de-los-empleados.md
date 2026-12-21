# Las objeciones de los empleados

La dueña eligió el sistema. Ellos no: lo usan ocho horas por día y lo comparan con lo de antes. Acá están las 25 objeciones que diría cada puesto, escritas en primera persona: el vendedor del mostrador con veinte años de oficio, el chico del aserradero con guantes y las manos sucias, el repartidor en la camioneta con mala señal y el contador que vive en Excel.

Para no repetir, antes se leyeron las objeciones de la dueña (`objeciones-de-la-duena.md`), las del sábado (`objeciones-del-sabado.md`) y los 80 casos (`casos-*.md`). Cada objeción sale de una pantalla real del código: `app/mostrador`, `app/taller`, `app/admin/reparto/viaje/[id]`, `app/firmar/[token]`, `app/admin/stock/inventario`, `app/admin/cheques`, y los roles de `lib/roles.ts`.

Cada una lleva quién la dice, qué dice, si tiene razón y qué se cambió.

---

## Mostrador (vendedor)

### E-01. «Con el sistema viejo lo hacía en tres teclas»

- **Quién:** Rubén, en el mostrador desde 2005. Usaba el ISIS con el teclado y nunca tocaba el mouse.
- **¿Tiene razón?** Ya no. El mostrador se hizo para usarlo sin mouse («el mostrador sin mouse», objeciones del sábado S-02 a S-11). Alt más la inicial elige cliente, cobro y caja, y Alt+1 a Alt+5 eligen el medio de pago. F2 cambia la cantidad, «3*tirante» suma tres, Ctrl+Enter cobra y Enter avanza en el corte y en el pago partido. Lo que le falta es costumbre, no teclas.
- **Qué se cambió:** nada. Las cuatro teclas más usadas se ven siempre al pie del mostrador y el resto se despliega desde ahí; también están en el manual impreso del puesto (caso 71).

### E-02. «El código no lo sé. Sé el nombre que le dicen los carpinteros»

- **Quién:** Rubén, con un carpintero que pide «fibrofácil de 18» o «multilaminado».
- **¿Tiene razón?** Sí. En el catálogo esos productos se llaman MDF, Fenólico y Placa de Yeso. El sitio público ya entendía los sinónimos (caso 32), pero el buscador del mostrador no: escribir «fibrofacil 18» no traía nada, ni en Go ni en la copia local del navegador.
- **Qué se cambió:** una tabla con los nombres del galpón (fibrofácil, fibro, multilaminado, terciado, compensado, durlock, machiembre, eucalipto, sinusoidal, tapacanto), escrita igual en `lib/mostrador/nombres-del-galpon.ts` y en `backend/internal/mostrador/galpon.go`. Solo se usa cuando lo escrito no trae nada, así que un producto que se llame «Terciado» se sigue encontrando por su nombre. Pruebas: `TestConNombresDelCatalogo` y `tests/objeciones-empleados.test.ts`.

### E-03. «El cliente quiere pagar mitad efectivo y mitad tarjeta»

- **Quién:** Marina, en el mostrador, con una venta de $ 248.566 y el cliente apurado.
- **¿Tiene razón?** En parte. El pago partido ya existía (caso 22) y Enter completaba el segundo renglón con lo que faltaba (S-03), pero «la mitad» había que calcularla de cabeza con el cliente adelante.
- **Qué se cambió:** con dos medios aparece **Mitad y mitad**. La primera mitad va en pesos redondos, que es la que se cuenta en billetes, y la segunda lleva lo que falta con los centavos. Está en el manual («¿Cómo cobro con dos formas de pago a la vez?»).

### E-04. «Me equivoqué de cliente en la factura»

- **Quién:** Marina, que facturó a nombre de Pérez una venta de Pereyra.
- **¿Tiene razón?** No hacía falta cambiar nada. Si es del día, «Anular la venta» tiene **Anular y rehacer** (Alt+R): vuelven los renglones, el papel y el pago, se elige otro cliente y el stock sale una sola vez (H269). Si la factura ya tiene CAE, se hace una nota de crédito y otra factura, como pide ARCA (caso 41, «Rehacer como A»). Si ARCA la rechazó por un dato del cliente, «Corregir el receptor» la manda de nuevo con el mismo número.
- **Qué se cambió:** nada.

### E-05. «La impresora no imprime»

- **Quién:** Rubén, con el cliente esperando el ticket y la térmica trabada.
- **¿Tiene razón?** La impresora es de afuera: papel, driver o cable. Lo que sí es del sistema es volver a sacar el papel cuando la impresora vuelve. Eso se hace desde «Ventas de hoy», y el ícono medía 32 px, sin nada que dijera para qué servía.
- **Qué se cambió:** el reimprimir de cada venta de hoy mide 44 px y, al pasar el mouse, dice «Imprimir PED-… de nuevo». Mientras tanto, el diálogo de imprimir del navegador permite «Guardar como PDF».

### E-06. «Se me cerró la sesión con el cliente adelante»

- **Quién:** Marina, un lunes después de las vacaciones.
- **¿Tiene razón?** Solo después de un mes sin entrar. La sesión dura 30 días y se renueva sola cada día que se usa (`backend/internal/auth/sesion.go`). Si igual se cierra (porque cambió la contraseña o porque la dueña cerró las otras sesiones), el mostrador lleva a «Se cerró la sesión. Entrá de nuevo y seguís donde estabas» y la venta queda intacta (S-07).
- **Qué se cambió:** nada.

### E-07. «Se cortó internet»

- **Quién:** Rubén, un sábado de tormenta.
- **¿Tiene razón?** En el mostrador ya está resuelto (caso 35). La barra dice «Sin conexión», el buscador usa la copia local, el cobro queda en cola con número provisorio y ticket propio, y se sube solo cuando vuelve la conexión. Las demás pantallas no estaban preparadas: ver E-08, E-14, E-15 y E-19.
- **Qué se cambió:** nada en el mostrador.

### E-13. «No sé si se cobró»

- **Quién:** Marina, que tocó Cobrar dos veces porque la pantalla tardó.
- **¿Tiene razón?** Ya no. El aviso dice «PED-1125 cobrada: $ 400.100 en efectivo + transferencia» o «anotada a la cuenta de…» con el total que guardó Go, y un segundo Ctrl+Enter no cobra dos veces (S-04).
- **Qué se cambió:** nada.

---

## Taller (aserradero)

### E-08. «Toco Terminado, el wifi no llega y me sale una pantalla de error»

- **Quién:** Lucas, frente a la seccionadora, en la punta de la nave donde el wifi va y viene.
- **¿Tiene razón?** Sí. Una acción que no llegaba al servidor tiraba un error en el navegador, y la pantalla entera pasaba a «Algo salió mal». No se sabía si el corte había quedado terminado.
- **Qué se cambió:** `lib/sin-senal.ts`. Cuando el pedido no sale, el aviso dice «No hay señal y no se guardó. Volvé a tocar cuando vuelva.» y la cola queda como estaba. Vale para Empezar, Terminado, Deshacer, Volver a la cola y Entregar sin cargo (`app/admin/cortes/acciones.tsx`). Un error de verdad del servidor sigue mostrándose como siempre.

### E-09. «La tablet se apaga sola y con guantes no la desbloqueo»

- **Quién:** Lucas.
- **¿Tiene razón?** Sí. La tablet se apagaba al minuto, y para desbloquearla había que sacarse un guante.
- **Qué se cambió:** `components/pantalla-prendida.tsx` le pide al navegador que no apague la pantalla mientras el taller está abierto y a la vista (Wake Lock). Al volver de otra pestaña lo pide de nuevo. Donde el navegador no lo permite, queda como antes. Se usa también en la gira del camión.

### E-10. «Puse letra grande y en el taller sigue chiquita»

- **Quién:** Don Héctor, que corta hace treinta años y no usa anteojos para trabajar.
- **¿Tiene razón?** Sí. La letra de Mi cuenta (caso 70) la aplica el layout del panel, y `/taller` vive fuera del panel, así que no la tomaba.
- **Qué se cambió:** el taller lee la letra de quien entró y la aplica igual que el panel (`data-letra`, que además oscurece el gris secundario).

### E-11. «Con guantes no le acierto a nada»

- **Quién:** Lucas.
- **¿Tiene razón?** Ya no. Desde las objeciones del sábado (T-01 y T-02), todos los botones del taller y los de los avisos miden 44 px.
- **Qué se cambió:** nada.

### E-12. «Toqué Empezar en el que no era»

- **Quién:** Lucas.
- **¿Tiene razón?** Ya está resuelto. El aviso trae **Deshacer** (H116) y en la ficha está **Volver a la cola**. Desde este cambio, también funcionan sin señal (E-08).
- **Qué se cambió:** nada más.

### E-24. «No voy a escribir los retazos con las manos llenas de aserrín»

- **Quién:** Lucas, cuando le piden que anote lo que sobra.
- **¿Tiene razón?** No hace falta escribir. La ficha del corte lista los sobrantes del plano, y cada uno se guarda con un toque; el sistema da el código que se escribe en el pedazo (casos del equipo, 25).
- **Qué se cambió:** nada.

---

## Depósito y reparto

### E-14. «En la ruta no hay señal: toco Entregado y no sé si quedó»

- **Quién:** Walter, el chofer, en una obra de Batán.
- **¿Tiene razón?** Sí. Es el mismo problema que en el taller: sin señal, «Marcar entregado» o «Despachar» llevaban a la pantalla de error.
- **Qué se cambió:** las acciones del pedido (`app/admin/pedidos/acciones.tsx`), incluida la cancelación, pasan por `conSenal`. Sin señal, el aviso lo dice, el diálogo queda abierto con lo escrito y no se intenta recargar la página (sin red, eso terminaba en la página del navegador sin conexión).

### E-15. «El cliente firmó en la vereda, no había señal y se perdió la firma»

- **Quién:** Walter.
- **¿Tiene razón?** Sí, y era lo peor de todo: el cliente firmaba, el envío fallaba, la pantalla pasaba a la de error y había que pedirle que firmara otra vez.
- **Qué se cambió:** la firma (`app/firmar/[token]/pizarra.tsx`) dice «No hay señal y la firma no se guardó. Quedó dibujada: tocá «Confirmar la entrega» cuando vuelva.». El trazo, el nombre y el DNI quedan en pantalla. El DNI pasó a ser un campo controlado, porque el formulario se vacía después de cada envío y antes el número tipeado se borraba.

### E-16. «No firma porque no tiene el dedo limpio»

- **Quién:** Walter, con un albañil que acaba de descargar cemento.
- **¿Tiene razón?** En parte. La firma se puede hacer con el nudillo, con la punta de una lapicera o con el mouse; no hace falta el dedo. En un envío, si igual no se puede firmar, ya existe **Entregar sin firma**, y en el remito queda quién recibió y cuándo. En un retiro la firma y el DNI son obligatorios a propósito: son la constancia de que la mercadería salió. Sacar ese requisito dejaría salir mercadería sin prueba. Además, el remito impreso tiene el lugar para firmar en papel.
- **Qué se cambió:** nada.

### E-17. «Al sol no leo la dirección»

- **Quién:** Walter, con el teléfono en el soporte de la camioneta a las dos de la tarde.
- **¿Tiene razón?** Sí. En la gira, la dirección iba en gris claro y chica, en la misma línea que el número del pedido.
- **Qué se cambió:** en `app/admin/reparto/viaje/[id]` la dirección va en su propio renglón, más grande y en el color del texto. El número de pedido queda en gris debajo, y «Cobrar $ …» va más grande y en negrita. Lo ya entregado sigue en gris.

### E-18. «¿Ese dibujito llama?»

- **Quién:** Walter.
- **¿Tiene razón?** Sí. Al lado de «Cómo llegar», el teléfono era solo un ícono.
- **Qué se cambió:** ahora dice **Llamar**. Además, el teléfono no se apaga mientras la gira está abierta (E-09). Se actualizó el manual («¿Cómo armo la gira del camión de Moldava?»).

### E-19. «Cuento el stock en el fondo y se corta el wifi»

- **Quién:** Rubén (depósito), contando placas en el inventario anual.
- **¿Tiene razón?** Sí. «Anotar» y «Terminé este sector» llevaban a la pantalla de error, y el conteo tipeado se perdía.
- **Qué se cambió:** `app/admin/stock/inventario/[id]/[sector]/contar.tsx`. Sin señal, el aviso lo dice y la cantidad tipeada queda en el campo para volver a tocar.

### E-20. «¿Cobro yo en la obra? Yo no manejo plata»

- **Quién:** Walter, que entra con usuario de depósito.
- **¿Tiene razón?** Sí, y así está pensado. La gira le muestra cuánto cobrar y en qué medio («Cobrar $ 85.000 en efectivo»), pero el botón de cobro lo ve solo quien maneja plata (`MANEJAN_PLATA`, T3). La plata la rinde a la vuelta y la anota quien tiene la caja. Un chofer que además cobra se da de alta con rol de ventas.
- **Qué se cambió:** nada.

---

## Contador

### E-21. «Necesito el Excel como siempre»

- **Quién:** el contador del estudio, que lleva la cartera de cheques en su planilla.
- **¿Tiene razón?** Sí. Libro IVA, deudores, cuentas a pagar, asientos y reportes tenían CSV y Excel. Cheques era la única de sus pantallas sin descarga, y la copiaba a mano.
- **Qué se cambió:** **CSV** y **Excel** en Cheques. Bajan la cartera entera, con los cheques vivos y los terminados, en una fila por cheque: sentido, tipo, número, banco, librador, cliente o proveedor, fecha de pago, importe, estado como lo dice la pantalla, recibo y notas, con el total al final. Lo arma Go (`cobros.PlanillaDeCheques`, ruta `GET /api/v1/admin/cheques/planilla`) y el contador ve solo el circuito blanco, como en la pantalla. Prueba: `TestPlanillaDeCheques`.

### E-22. «Me llega todo como texto y no puedo sumar»

- **Quién:** el contador.
- **¿Tiene razón?** No con el Excel. El `.xlsx` (`planilla.XlsxDesdeCsv`) escribe los importes como números con separador de miles y las fechas como fechas, con el encabezado fijo y filtro. El CSV va con punto y coma, coma decimal y BOM, que es lo que Excel en castellano abre bien.
- **Qué se cambió:** nada.

### E-23. «Quiero corregir yo una fecha mal cargada»

- **Quién:** el contador, que ve un cheque con la fecha de pago equivocada.
- **¿Tiene razón?** No. Entra para mirar (`SOLO_LECTURA`) a propósito: lo que cambia plata o comprobantes lo hace el admin, y queda en la bitácora con su nombre. Lo de un mes cerrado pide la clave de un admin (caso 43).
- **Qué se cambió:** nada.

### E-25. «El libro IVA dice que no tiene valor fiscal»

- **Quién:** el contador.
- **¿Tiene razón?** Sí, pero no depende del código. Los comprobantes no tienen CAE hasta que estén el certificado de ARCA y el punto de venta de la maderera.
- **Qué se cambió:** nada. Queda **abierto**: depende de ARCA y de la clienta.

---

## Cómo se verificó

- `go build ./...` y `go vet` de `mostrador`, `cobros`, `cuentas` y `cmd/mjbj`.
- `go test` de `TestConNombresDelCatalogo` y `TestPlanillaDeCheques`, y de la tabla de acceso de `cmd/mjbj` con la ruta nueva.
- `npx tsc --noEmit`.
- vitest: `tests/objeciones-empleados.test.ts` (nombres del galpón, mitad y mitad, sin señal) y los del buscador del mostrador (`buscador-relevancia`, `mostrador-offline`, `objeciones-sabado`, `galpon-y-maquinas`, `mostrador-mes23`), además de `tests/manual`.
- eslint de lo tocado.
- **No se recorrió en el navegador.** Las pantallas no se probaron con Playwright a 375 px. Falta ver la gira al sol en un teléfono real y confirmar que el Wake Lock funciona en la tablet del taller (Chrome y Safari de iOS 16.4 en adelante lo tienen).

## Estado

| # | Quién | Objeción | Estado |
|---|---|---|---|
| E-01 | Mostrador | «Con el sistema viejo lo hacía en tres teclas» | No se cambia: el mostrador ya se usa sin mouse (S-02 a S-11) |
| E-02 | Mostrador | «Sé el nombre que le dicen los carpinteros» | Hecho: nombres del galpón en Go y en la copia local |
| E-03 | Mostrador | «Mitad efectivo y mitad tarjeta» | Hecho: botón «Mitad y mitad» |
| E-04 | Mostrador | «Me equivoqué de cliente en la factura» | No se cambia: Anular y rehacer, Rehacer como A, Corregir el receptor |
| E-05 | Mostrador | «La impresora no imprime» | Hecho: reimprimir de 44 px en Ventas de hoy; la impresora es de afuera |
| E-06 | Mostrador | «Se me cerró la sesión con el cliente adelante» | No se cambia: 30 días que se renuevan solos y vuelta con la venta intacta (S-07) |
| E-07 | Mostrador | «Se cortó internet» | No se cambia en el mostrador: cola sin conexión (caso 35) |
| E-08 | Taller | «Toco Terminado sin wifi y sale una pantalla de error» | Hecho: `conSenal` en las acciones del corte |
| E-09 | Taller y reparto | «La tablet se apaga sola» | Hecho: Wake Lock en el taller y la gira |
| E-10 | Taller | «Puse letra grande y en el taller sigue chiquita» | Hecho: el taller aplica la letra de Mi cuenta |
| E-11 | Taller | «Con guantes no le acierto» | No se cambia: 44 px desde T-01 y T-02 |
| E-12 | Taller | «Toqué Empezar en el que no era» | No se cambia: Deshacer y Volver a la cola (ahora también sin señal) |
| E-13 | Mostrador | «No sé si se cobró» | No se cambia: el aviso dice cuánto y por dónde (S-04) |
| E-14 | Reparto | «Sin señal toco Entregado y no sé si quedó» | Hecho: `conSenal` en las acciones del pedido |
| E-15 | Reparto | «Firmó sin señal y se perdió la firma» | Hecho: la firma queda dibujada y el DNI no se borra |
| E-16 | Reparto | «No firma porque no tiene el dedo limpio» | No se cambia: nudillo o lapicera, Entregar sin firma en envíos y firma en papel |
| E-17 | Reparto | «Al sol no leo la dirección» | Hecho: dirección grande y en negro |
| E-18 | Reparto | «¿Ese dibujito llama?» | Hecho: «Llamar» con su palabra |
| E-19 | Depósito | «Cuento el stock y se corta el wifi» | Hecho: el conteo queda escrito y se avisa |
| E-20 | Reparto | «¿Cobro yo? No manejo plata» | No se cambia: a propósito (`MANEJAN_PLATA`) |
| E-21 | Contador | «Necesito el Excel como siempre» | Hecho: Cheques en CSV y Excel |
| E-22 | Contador | «Me llega todo como texto» | No se cambia: el .xlsx ya tiene números y fechas reales |
| E-23 | Contador | «Quiero corregir yo una fecha» | No se cambia: solo lectura a propósito |
| E-24 | Taller | «No voy a escribir los retazos» | No se cambia: se guardan con un toque desde la ficha |
| E-25 | Contador | «El libro IVA no tiene valor fiscal» | Abierto: depende del certificado de ARCA (tercero) |
