# Casos de la primera semana

La dueña y sus empleados, el primer lunes con el sistema nuevo. La base de producción está vacía y todo viene de **ISIS ERP Manager**: las planillas que exporta (Excel o CSV, con columnas que se llaman como quieren, clientes repetidos, CUIT mal cargados, números con coma), el stock de cada sucursal, los saldos de cuenta corriente y los proveedores. Después, cada uno entra por primera vez, se configura lo fiscal, se abre y cierra la primera caja, sale la primera factura y llega el primer pedido. Y una semana conviviendo con ISIS.

Son 25 casos. Antes se leyeron `casos-*.md` y `objeciones-*.md` para no repetir: la contraseña olvidada y el cambio de contraseña (dueña 17), el inventario anual entre varios (tercera tanda 57), la lista del proveedor en Excel (tercera 58, compras 1 a 6), Rubén y el teclado del ISIS (empleados E-01), el PIN pedido al celular (mostrador y caja), el punto de venta nuevo y llevarse los datos (cuarta tanda 75). Cuando un caso toca uno de esos, se nombra dónde está.

Cada caso lleva qué pasa, qué hace hoy el sistema (leído en el código y probado con tests) y su estado:

- **Bien**: ya funciona como tiene que funcionar.
- **Arreglado en esta tanda**: no funcionaba y se arregló, con su prueba.
- **Depende de un tercero**: lo que falta no se resuelve con código. Se dice de quién.

---

## A. Traer los datos de ISIS

### 1. Los productos, con las columnas como las llama ISIS

- **Qué pasa:** la dueña exporta «Artículos» de ISIS. Las columnas dicen «Cód. Artículo», «Descripción», «Rubro», «Unidad Medida», «Precio Lista», «% IVA».
- **Qué hace hoy:** **Importar planillas** (Configuración › Datos y sistema) lee Excel y CSV, adivina la codificación y propone qué columna es cada dato con los alias de cada campo (`migracion.Automapear`): «Cód. Artículo» es el código, «Rubro» la categoría, «UN» la unidad. Lo que no reconoce se elige a mano y lo obligatorio va marcado. Dos renglones con el mismo nombre y rubro quedan como medidas de un mismo producto. La vista previa dice cuántas filas entran, cuáles con aviso y cuáles no, y no escribe nada. Pruebas: `TestGoldenArchivosDeMuestra` (con `articulos-isis.csv` y `.xlsx`), `TestMigracionCompletaYRepetible`.
- **Estado:** bien.

### 2. El mismo cliente dos veces en la planilla

- **Qué pasa:** en ISIS, «Pérez Juan» está con el código 00012 y otra vez con el 00450, dado de alta de nuevo hace años con el mismo CUIT. En la de existencias, el mismo artículo aparece dos veces en Casa Central.
- **Qué hacía:** la vista previa decía «Entran 2» sin avisar que la segunda pisaba a la primera. En el stock, quedaba la última cantidad sin que nadie lo supiera; en los saldos, la primera.
- **Qué se cambió:** cada fila que repite a una anterior lleva su aviso, con la línea: «El código 00012 ya está en la línea 2: la ficha queda con los datos de esta línea», «El CUIT 20123456786 ya está en la línea 3: se toma como el mismo cliente y la ficha queda con los datos y el código de esta línea», «queda la existencia de esta línea, no se suman», y en saldos «Si son comprobantes, juntalos en una línea por cliente». Vale para clientes, proveedores, productos, stock (código y sucursal) y saldos (`migracion.avisarRepetidas`). Prueba: `TestFilasRepetidasAvisan`.
- **Estado:** arreglado en esta tanda.

### 3. Existencias y precios con coma

- **Qué pasa:** ISIS exporta las existencias con tres decimales: «2,500» metros de zócalo, «1,250» kilos de clavos. Los precios vienen «12.345,67».
- **Qué hacía:** «12.345,67», «(1.500,00)» y «$ 1.234» ya se leían bien. Pero «2,500» solo, sin otra pista, se leía como dos mil quinientos: el stock del zócalo entraba mil veces más grande.
- **Qué se cambió:** se mira la columna entera. Si algún valor usa la coma como decimal sin dudas («10,75», «0,750», «1.234,50») y ninguno usa el punto, la columna es criolla y «2,500» es dos y medio. Lo decide el análisis, que ve el archivo entero, y viaja en el mapeo (`coma:<columna>`): cada lote de 200 filas lee lo mismo que la vista previa aunque solo traiga «1,500». Una columna «1,500.25» sigue leyendo «1,500» como mil quinientos. Prueba: `TestNumerosConComaSeLeenPorColumna`; el golden se regeneró y los únicos números que cambiaron son los «1,234» de columnas con coma decimal.
- **Estado:** arreglado en esta tanda.

### 4. CUIT mal cargados

- **Qué pasa:** en ISIS hay CUIT con un dígito cambiado, con puntos («20.123.456») o un DNI.
- **Qué hace hoy:** la fila entra igual, con el aviso «El CUIT … no verifica. Se migra igual, pero hay que corregirlo antes de facturar»: perder un cliente por un dígito es peor. Las fichas cargadas a mano con guiones se encuentran igual (`cuit.Variantes`). El informe del final cuenta las fichas sin CUIT. Al facturar, el control de Facturación marca toda factura con un CUIT de 11 cifras que no verifica (`facturacion/controles.go`), y una A sin CUIT no sale.
- **Estado:** bien.

### 5. La planilla con los acentos rotos

- **Qué pasa:** el CSV que exporta ISIS sale en la codificación vieja de Windows: «Ñandú» aparece como «Ã‘andÃº» en otros programas.
- **Qué hace hoy:** `planilla.LeerPlanilla` detecta la codificación (UTF-8, con o sin BOM, o Windows-1252) y la dice en la pantalla. «Construcciones Ñandú SRL» entra bien. Prueba: `TestGoldenArchivosDeMuestra` con `saldos-isis.csv` en Windows-1252.
- **Estado:** bien.

### 6. Los saldos de cuenta corriente

- **Qué pasa:** la planilla de saldos trae lo que debe cada cliente el día del corte. Algunos tienen saldo a favor, entre paréntesis.
- **Qué hace hoy:** se sube después de los clientes. Positivo es deuda, negativo o entre paréntesis es a favor. Cada saldo es un ajuste «Saldo inicial migrado del sistema anterior» con su asiento contra Saldos iniciales. El que no encuentra ficha queda en el listado de rechazos, que se baja. El informe compara la suma del archivo contra la de las cuentas: si no da, la diferencia es deuda de alguien. Prueba: `TestInformeDeIntegridad`, `TestSaldosSimultaneosSeCarganUnaVez`.
- **Estado:** bien.

### 7. El stock inicial de cada sucursal

- **Qué pasa:** el sábado antes de arrancar cuentan Casa Central y el aserradero.
- **Qué hace hoy:** dos caminos. Con la planilla de existencias de ISIS, cada medida queda en el número del archivo (volver a subirlo no suma) y deja su movimiento en el libro. Con lo contado, **Stock › Inventario** por sucursal y sectores, entre varios (tercera tanda 57). Prueba: `TestStockSimultaneoCierraConElLibro`.
- **Estado:** bien.

### 8. Una sucursal que no existe

- **Qué pasa:** en las existencias de ISIS aparece «Depósito Norte», que ya no está.
- **Qué hace hoy:** la fila no entra: «No existe la sucursal "Depósito Norte". Creala en Sucursales o corregí el archivo». El resto sí entra, y el rechazo queda en el listado que se baja.
- **Estado:** bien.

### 9. La planilla de ventas de diez años

- **Qué pasa:** el histórico de ventas de ISIS pesa 40 MB.
- **Qué hace hoy:** el tope es 8 MB y 100.000 filas por archivo, y el mensaje dice cómo partirlo: «Exportalo en partes —por rubro, por letra, o por año si son ventas— y subilas de a una». Se escribe en lotes de 200, cada uno en su transacción: un corte deja la mitad adentro y volver a subir completa sin duplicar.
- **Estado:** bien.

### 10. Las ventas y facturas viejas

- **Qué pasa:** el contador quiere poder ver lo que facturó ISIS.
- **Qué hace hoy:** **Histórico de ventas** y **Comprobantes emitidos** van a un archivo de solo lectura: no mueven stock, no entran en ninguna cola y no tocan la numeración nueva. Se reconocen por número de comprobante, así que se pueden subir de a años.
- **Estado:** bien.

## B. Las personas

### 11. Dar de alta a cada empleado

- **Qué pasa:** Marina en el mostrador, Rubén en el depósito, el del aserradero y el contador.
- **Qué hace hoy:** **Personal** (Configuración › Personas): el alta va arriba, con correo, nombre, puesto y una contraseña que la dueña le da. Cada puesto ve solo su menú. El de temporada lleva fecha de baja (cuarta tanda). Manual: `usuario-nuevo`, `puesto-o-baja`, `empleado-de-temporada`.
- **Estado:** bien.

### 12. Que cada uno entre por primera vez

- **Qué pasa:** el lunes a las 8 Marina no se acuerda la contraseña que le dieron el viernes.
- **Qué hace hoy:** en el ingreso, **¿Te la olvidaste?** manda un link al correo (dueña 17). Si el correo no le llega, la dueña le pone una nueva desde **Personal** (manual `olvido-la-contrasena`). Después del primer ingreso, cada uno la cambia en **Mi contraseña**. La dueña carga su PIN desde su nombre, arriba a la derecha, y **Para hoy** se lo pide hasta que lo tenga.
- **Estado:** bien.

## C. Cuando algo entró mal

### 13. Un saldo entró mal

- **Qué pasa:** el miércoles, el corralón de Juan dice que no debía $ 10.000 sino $ 12.000. En ISIS había una nota de débito sin pasar.
- **Qué hacía:** la planilla de saldos se podía correr «una sola vez»: si el cliente ya tenía saldo inicial, la fila se omitía. Corregido en el Excel y vuelto a subir, no cambiaba nada, y había que hacer un ajuste a mano en la cuenta.
- **Qué se cambió:** volver a subir los saldos corregidos deja la diferencia como corrección: un ajuste de $ 2.000 con el detalle «Corrección del saldo inicial migrado: era $ 10.000,00, queda $ 12.000,00», con el mismo asiento de saldo inicial. La vista previa lo dice antes de tocar: «Saldo inicial: $ 10.000,00 → $ 12.000,00». El mismo archivo otra vez no cambia nada, el candado de la cuenta sigue frenando dos lotes a la vez, y el informe cuenta clientes y no movimientos. Solo mira los saldos iniciales: lo vendido o cobrado en el sistema nuevo no se toca (caso 16). Prueba: `TestElSaldoMalMigradoSeCorrigeVolviendoASubir`.
- **Estado:** arreglado en esta tanda.

### 14. Volver a subir los proveedores borraba datos

- **Qué pasa:** la dueña sube los proveedores con todas las columnas. El jueves los vuelve a subir con otra exportación de ISIS que solo trae código, nombre y saldo.
- **Qué hacía:** cada proveedor quedaba sin correo, sin teléfono, sin domicilio y sin CUIT, y los exentos pasaban a responsable inscripto. La vista previa decía que lo que no viene no se pisa: con clientes era cierto, con proveedores no. El saldo inicial tampoco se podía corregir.
- **Qué se cambió:** lo que la planilla no trae no borra lo que la ficha tenía, igual que en clientes, y la condición que no se reconoce no cambia la que había. El saldo, si viene, queda en el número del archivo con una corrección como en el caso 13; si no viene, no se toca. Prueba: `TestProveedoresReMigrarNoBorraYCorrigeElSaldo`.
- **Estado:** arreglado en esta tanda.

### 15. Hay que volver a correr toda la migración

- **Qué pasa:** se dieron cuenta de que la categoría de las molduras vino mal, o de que faltaban los precios de profesional.
- **Qué hace hoy:** todo es repetible: cada cosa se reconoce por su clave del sistema viejo (código, CUIT, código de medida, sucursal, número de comprobante). Volver a subir actualiza y no duplica; lo que no viene no pisa (el límite de crédito, la condición, el tipo de cliente). La vista previa pone primero lo que cae sobre algo que ya existe y dice qué le cambia. Manual nuevo: `corregir-lo-importado`. Prueba: `TestMigracionCompletaYRepetible` (la segunda pasada deja la base igual), `TestMes23ReMigrarNoBorraElLimite`.
- **Estado:** bien.

### 16. Una semana con los dos sistemas

- **Qué pasa:** la dueña no se anima a apagar ISIS el lunes. Una semana cargan las ventas en los dos.
- **Qué hace hoy:** las planillas se sacan de ISIS el día del corte. Lo vendido en el sistema nuevo mueve el stock y la cuenta del cliente acá. El riesgo está en volver a subir saldos sacados de ISIS después del corte: ya incluyen las ventas de esa semana, que también están acá. **Se cambió**: la vista previa de saldos avisa en cada cliente cuya cuenta ya se movió en el sistema nuevo: «La cuenta ya tiene movimientos en el sistema nuevo: este archivo solo cambia el saldo inicial. Si el saldo del sistema viejo ya incluye esas ventas o cobros, se cuentan dos veces». Facturar desde los dos con el mismo punto de venta hace chocar la numeración: ARCA rechaza y el sistema dice «alguien facturó con este punto de venta desde otro sistema» (`facturacion/autorizar.go`); el manual nuevo `primera-semana-con-el-programa-viejo` dice que facture uno solo, o el viejo con otro punto de venta. Si el stock no da al final de la semana, se cuenta en Inventario.
- **Estado:** arreglado en esta tanda (el aviso y el manual).

## D. Lo fiscal y la caja

### 17. Los datos fiscales y el punto de venta

- **Qué pasa:** antes de la primera factura, el CUIT de la maderera, Ingresos Brutos, el inicio de actividades y el punto de venta de ARCA.
- **Qué hace hoy:** **ARCA** (Configuración › El negocio): datos de la empresa y puntos de venta. El punto de venta pide «Último número emitido en el sistema anterior» sin valor por defecto: el primer comprobante sale con el siguiente y no con el 1. Sin Ingresos Brutos o sin inicio de actividades no se emite: «Falta … en Configuración de ARCA: van impresos en el comprobante». Se corrigió un comentario que decía que el número salía de «Quality Software»: sale de ISIS.
- **Estado:** bien.

### 18. La primera factura

- **Qué pasa:** el lunes a las 9, la primera factura A a un carpintero.
- **Qué hace hoy:** la numeración sigue desde el último número de ISIS, sin huecos. Si ARCA no contesta, la factura queda sin autorizar y se autoriza después (manual `arca-no-responde`); si ARCA ya tiene ese número, el sistema lo detecta y recupera o avisa. Todo eso está probado contra el simulador de ARCA, no contra ARCA de verdad: falta el certificado de producción, que se tramita con la clave fiscal de la clienta (manual `renovar-certificado-arca`).
- **Estado:** depende de un tercero (el certificado de ARCA a nombre de la maderera).

### 19. El primer turno y el primer cierre de caja

- **Qué pasa:** nunca se cerró una caja en el sistema nuevo. ¿Con cuánto abre Marina?
- **Qué hace hoy:** desde el segundo día, el turno abre con lo contado en el último cierre de la sucursal y, si no coincide, pide adónde fue la diferencia. El primero no tiene cierre anterior: abre con lo que cuenta Marina, sin pedirle explicaciones, y avisa si es menos que el cambio fijo de la sucursal (`mostrador.AbrirCaja`, `caja.UltimoContado`, `caja.FondoBase`). El cierre pide contar y dice la diferencia en palabras, sobrante o faltante (`caja.NombreDeLaDiferencia`). Manual: `abrir-caja`, `cerrar-caja`, `falta-o-sobra`, `cambio-fijo`.
- **Estado:** bien.

### 20. Las computadoras que cobran

- **Qué pasa:** la caja del mostrador y la del aserradero tienen que quedar atadas a su sucursal.
- **Qué hace hoy:** **Cajas del mostrador** (Configuración › El negocio) y el manual `vincular-terminal`: se hace una vez por computadora y queda el nombre arriba. Es uno de los pasos de **Para arrancar** (caso 25).
- **Estado:** bien.

## E. El primer día de verdad

### 21. El primer pedido del sitio o del bot

- **Qué pasa:** el martes entra una consulta por el sitio y alguien escribe al WhatsApp.
- **Qué hace hoy:** con la tienda apagada (el interruptor de Go), el sitio toma consultas y pedidos de presupuesto, que caen en **Presupuestos** y en **Para hoy** como «presupuesto por responder». El bot de WhatsApp está construido y probado con charlas simuladas, pero contesta recién cuando Meta habilite el número.
- **Estado:** bien el sitio; el bot depende de un tercero (que Meta verifique el número y la empresa).

### 22. El manual impreso para cada puesto

- **Qué pasa:** la dueña quiere dejar en el mostrador lo que le toca a Marina, y en el depósito lo de Rubén.
- **Qué hace hoy:** **Manual › Imprimir el de este puesto**, una pregunta por hoja, en A4 (manual `imprimir-el-manual`). Se sumaron tres preguntas: `para-arrancar`, `corregir-lo-importado` y `primera-semana-con-el-programa-viejo`, y el índice se regeneró (`scripts/manual-indice.ts`).
- **Estado:** bien.

### 23. Los avisos del primer día no la tienen que abrumar

- **Qué pasa:** con 2.000 medidas recién importadas, sin fotos y la mitad bajo el mínimo, ¿qué ve la dueña el lunes?
- **Qué hace hoy:** **Para hoy** es una lista de tarjetas con un número cada una, no un aviso por medida. Lo urgente va arriba; la carga del catálogo («medidas sin foto», «sin precio», «sin stock») va siempre al final aunque sea el número más grande (`reportes.OrdenarPendientes`), y a quien vende ni se la muestra. Al teléfono llegan las ventas de la web, los pedidos de PIN y el parte del día, no un aviso por medida. La deuda importada no aparece como vencida el primer día: vence según los días de crédito de cada cliente contados desde el saldo inicial (`reportes.deudaDeClientes`). Lo nuevo de esta tanda (la tarjeta de **Para arrancar**) entra sin apuro, abajo de lo del día. Prueba: `TestParaHoyDelMesSimulado`.
- **Estado:** bien.

### 24. Mercado Pago

- **Qué pasa:** la dueña quiere cobrar con Mercado Pago desde el primer día.
- **Qué hace hoy:** **Mercado Pago y banco** tiene el botón **Conectar** (OAuth, ya en producción); falta que la dueña lo toque con su cuenta. **Conexiones** dice qué está conectado y qué no.
- **Estado:** depende de un tercero (que la clienta conecte su cuenta).

### 25. La guía de configuración: ¿existe? ¿se entiende?

- **Qué pasa:** la dueña entra a **Configuración** y ve veintidós tarjetas agrupadas. ¿Por cuál empieza? ¿Cuáles ya están?
- **Qué hacía:** no había ninguna guía. El manual tenía una pregunta por pantalla, pero nada decía el orden ni qué faltaba. Para hoy pedía el PIN y los avisos, y nada más.
- **Qué se cambió:** **Para arrancar**, arriba de Configuración: once pasos numerados en el orden en que conviene hacerlos (datos de la empresa, punto de venta, productos, stock, clientes, saldos, proveedores, empleados, PIN, avisos y cajas), cada uno una tarjeta grande que lleva a la pantalla donde se hace. Arriba, «7 de 11 listos» con su barra. Lo hecho queda plegado en «Ya están listos» y cuando está todo la sección desaparece. Lo que depende de otros (ARCA, Mercado Pago, WhatsApp) no es un paso: un link a **Conexiones**. Cada paso se tilda solo, mirando la base (`migracion.LeerPuestaEnMarcha`, `GET /api/v1/admin/migracion/puesta-en-marcha`, solo administración). **Para hoy** suma una sola tarjeta sin apuro, «4 pasos para terminar de configurar», sin contar el PIN y los avisos, que tienen la suya. Manual nuevo: `para-arrancar`. Pruebas: `TestPuestaEnMarcha`, `TestParaHoyDelMesSimulado`.
- **Estado:** arreglado en esta tanda.

---

## Estado

| # | Caso | Estado |
|---|---|---|
| 1 | Los productos con las columnas de ISIS | bien |
| 2 | El mismo cliente dos veces | arreglado (avisos de repetidas) |
| 3 | Existencias y precios con coma | arreglado (la columna decide) |
| 4 | CUIT mal cargados | bien |
| 5 | Acentos rotos | bien |
| 6 | Saldos de cuenta corriente | bien |
| 7 | Stock inicial por sucursal | bien |
| 8 | Una sucursal que no existe | bien |
| 9 | Una planilla muy grande | bien |
| 10 | Ventas y facturas viejas | bien |
| 11 | Alta de cada empleado | bien |
| 12 | Primer ingreso y contraseña olvidada | bien |
| 13 | Un saldo entró mal | arreglado (corrección al volver a subir) |
| 14 | Volver a subir proveedores borraba datos | arreglado |
| 15 | Volver a correr la migración | bien |
| 16 | Una semana con los dos sistemas | arreglado (aviso de doble carga y manual) |
| 17 | Datos fiscales y punto de venta | bien |
| 18 | La primera factura | depende de un tercero (certificado de ARCA) |
| 19 | Primer turno y cierre de caja | bien |
| 20 | Las computadoras que cobran | bien |
| 21 | Primer pedido del sitio o del bot | bien el sitio; el bot depende de Meta |
| 22 | El manual por puesto | bien |
| 23 | Los avisos del primer día | bien |
| 24 | Mercado Pago | depende de un tercero (la clienta conecta) |
| 25 | La guía de configuración | arreglado (**Para arrancar**) |

## Lo técnico

- Sin migraciones de base: todo se apoya en columnas que ya estaban. La corrección del saldo inicial usa la misma referencia (`SALDO-INICIAL`, `SALDO-INICIAL-PROV`), así que el asiento contable, el cierre y la exportación la tratan igual que al saldo original.
- Ruta nueva `GET /api/v1/admin/migracion/puesta-en-marcha`, declarada en `acceso_tabla_test.go` con la pantalla `/admin/migracion` (administración). Contratos regenerados (`go generate ./api`, `npm run api:gen`).
- El golden de la migración se regeneró (`MIGRACION_ACTUALIZAR=1`) y se revisó la diferencia: avisos de filas repetidas, las marcas `coma:<n>` del mapeo, los textos de saldos y proveedores, y los «1,234» de columnas con coma decimal que pasan a 1,23. Ningún otro dato cambió.

## Lo que no se verificó

- **Para arrancar** en Configuración y su tarjeta en Para hoy se revisaron con `tsc` y `eslint`, no en el navegador: en esta tanda no se levantó `next dev`. Usa las mismas tarjetas que el resto de Configuración, pero falta recorrerla a 375 px, en claro y en oscuro, y sacar las capturas para el manual (las tres preguntas nuevas van sin captura).
- Las planillas de ISIS se probaron con los archivos de muestra del repo y con planillas armadas en los tests. Falta probar con una exportación real de la clienta.
