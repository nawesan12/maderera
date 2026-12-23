# Casos fiscales de ARCA

La facturación electrónica va contra ARCA por el servicio de factura electrónica (WSFEv1), con el certificado de la maderera. Todavía no está el certificado de producción. Estos casos se probaron contra el simulador de ARCA (`backend/internal/fiscal/simulador`, `cmd/simulador-arca`), que controla lo mismo que ARCA: numeración, fechas, importes, documento del receptor, comprobante asociado y el monto desde el que hay que identificar al consumidor final.

Son 20 casos de facturación del día a día de la maderera. Antes se leyeron `casos-*.md` y `CONTADOR-SIN-CAE.md` para no repetir lo resuelto. Cuando un caso ya tenía respuesta, se dice dónde está. Lo que es criterio del contador no se decide acá: se deja la pregunta.

Cada caso lleva qué pasa, qué hace hoy el sistema (leído en el código y probado con tests) y su estado:

- **Bien**: ya funciona como tiene que funcionar.
- **Arreglado en esta tanda**: no funcionaba y se arregló, con su prueba.
- **Depende de un tercero**: no se resuelve con código (ARCA, el certificado, la homologación).
- **Espera al contador**: es una decisión contable o de lectura de la norma. Se dice cuál es la pregunta.

Las pruebas nuevas están en `backend/internal/facturacion/casos_fiscales_test.go` y `backend/internal/fiscal/redondeo_test.go`.

---

## El receptor y la letra

### 1. Factura B a consumidor final desde el monto que pide identificarlo

- **Qué pasa:** un particular compra el techo de un galpón por $12.000.000. Desde $10.000.000 (RG 5700/2025, vigente desde el 29/5/2025 y confirmado en diciembre de 2026) la factura B a consumidor final tiene que llevar el DNI o el CUIT del comprador. Si no lo lleva, ARCA la rechaza y el número rechazado traba la serie.
- **Qué hacía:** la emisión frenaba bien la B sin documento antes de numerarla, y el mostrador pedía el documento antes de cobrar (`TestLaBDesdeElUmbral`, `TestUmbralDelConsumidorFinalEditable`). Pero la **factura manual** y **Corregir los datos del cliente** solo aceptaban un CUIT. Con el DNI respondían «El CUIT tiene que tener 11 dígitos», aunque la pantalla de corregir dice «CUIT o DNI». Así, la B grande a alguien sin CUIT no se podía hacer a mano, y una B rechazada por falta de documento no se podía corregir con el DNI.
- **Qué se cambió:** las dos aceptan el DNI, con o sin puntos («30.123.456»). El verificador lo sigue mirando la lectura del documento, y un DNI como «1111111» no pasa. A ARCA le llega con DocTipo 96. La etiqueta del formulario dice «CUIT o DNI». El monto vigente se cambia sin programador en **ARCA e impuestos › Configuración**. Pruebas: `TestLaBGrandeConDNIEnLaFacturaManual`, `TestElRechazadoSeCorrigeConElDNI`.
- **Estado:** arreglado en esta tanda. **Pregunta para el contador:** el sistema pide el documento cuando el total es **igual o mayor** a $10.000.000. ¿La resolución dice «igual o superior», o solo «superior»?

### 2. Un CUIT con el verificador mal en una factura B

- **Qué pasa:** una ficha vieja, o un pedido que entra por la API interna, trae un CUIT con el último número mal o un documento de nueve números.
- **Qué hacía:** a la A la frenaba antes de numerarla. A la B no: iba a ARCA con DocTipo 80, ARCA la rechazaba (10015) y el número quedaba tomado. Un documento de nueve o diez números salía como consumidor final sin documento: en el papel figuraba un número que ARCA no tenía.
- **Qué se cambió:** en cualquier letra, si el documento no es un CUIT válido ni un DNI, la emisión frena antes de numerar y dice «El documento del cliente no sirve para facturar» con el motivo. En el mostrador, la venta queda registrada y avisa que el comprobante no se creó, como con cualquier otro dato que falta. Prueba: `TestElDocumentoMalNoSeNumera`.
- **Corrección del 23/12:** el chequeo también frenaba la nota de crédito o débito de una B emitida antes, con un documento de nueve o diez números: la factura quedaba sin cómo anularse. La nota lleva el documento del original y a ARCA le llega igual que le llegó el original (el mismo DocTipo y DocNro), sin el chequeo nuevo. Prueba: `TestLaNotaDeUnaFacturaViejaConDocumentoRaro`.
- **Estado:** arreglado en esta tanda.

### 3. Factura A a un responsable inscripto con CUIT inválido, inexistente o dado de baja

- **Qué pasa:** el cliente dicta su CUIT y se tipea mal, o el CUIT existe pero la empresa está dada de baja en ARCA.
- **Qué hace hoy:** el CUIT con el verificador mal no se guarda en la ficha ni pasa en la factura manual. La A sin un CUIT válido no se numera (`TestFacturaASoloConCuitValido`). Si ARCA igual la rechaza por el receptor, se corrige el dato y se reenvía con el mismo número (`TestRechazadoSeCorrigeYDestraba`). Lo que el sistema no puede saber solo es si un CUIT bien formado **existe** y está **activo**. Eso lo dice el padrón de ARCA (el servicio de constancia de inscripción), que pide asociar ese servicio al certificado de la maderera.
- **Estado:** bien en lo que se puede controlar sin ARCA. La consulta al padrón **depende de un tercero:** el certificado de producción, con el servicio de constancia de inscripción habilitado. Con eso se puede traer la razón social y la condición frente al IVA al cargar el CUIT.

### 4. El cliente pide factura A pero es monotributista

- **Qué pasa:** un carpintero monotributista pide «factura A».
- **Qué hace hoy:** el sistema elige la letra por la condición frente al IVA de la ficha, no por lo que se pide. Al monotributista le sale A con la leyenda de la Ley 27.618 (RG 5003/2021). La regla **Al monotributista**, en Reglas del negocio, la cambia a B si el contador lo prefiere (`TestFacturaAlMonotributistaSegunLaRegla`). Una B ya emitida a alguien que después resulta inscripto se rehace como A (`TestRehacerComoA`).
- **Estado:** bien. Espera al contador con una pregunta que ya está en `CONTADOR-SIN-CAE.md`: ¿al monotributista, A con la leyenda o B?

### 5. El cliente pide factura A pero es consumidor final

- **Qué pasa:** un particular con CUIT de persona (20-, 27-) pide «A», o alguien carga su ficha como responsable inscripto «para que le salga A».
- **Qué hace hoy:** la letra sale de la condición de la ficha. Con consumidor final sale B siempre, aunque tenga CUIT. Para que salga A hay que cambiar la condición a inscripto, y eso exige un CUIT válido. Nada controla que la condición cargada sea la real: lo dice el padrón de ARCA (caso 3). Con la condición frente al IVA del receptor obligatoria (RG 5616), ARCA puede rechazar una condición que no le cierra, y el rechazo se corrige desde la factura.
- **Estado:** bien en lo que decide el sistema. Comprobar la condición contra el padrón **depende de un tercero** (caso 3).

### 6. Cliente exento

- **Qué pasa:** una cooperativa o una entidad exenta de IVA compra madera.
- **Qué hace hoy:** como el emisor es responsable inscripto, le sale B, con la condición frente al IVA 4 (exento). No se le percibe Ingresos Brutos. Hoy el sistema no le exige CUIT, a diferencia de la A.
- **Estado:** depende de un tercero y espera al contador. **Para la homologación:** ver si ARCA rechaza una B a un exento sin CUIT (DocTipo 99). Si la rechaza, se exige el CUIT como en la A. **Pregunta para el contador:** ¿a un exento se le percibe Ingresos Brutos si figura en el padrón de ARBA con alícuota? Hoy no se le percibe nunca.

### 7. El consumidor final que pide la factura con su CUIT para deducirla

- **Qué pasa:** un particular quiere la B con su CUIT para deducirla en Ganancias. Según la prensa, desde julio de 2026 (RG 5866/2026) va con CUIT por cualquier monto en ese caso. El texto oficial no se pudo leer.
- **Qué hace hoy:** una B a consumidor final con CUIT sale con DocTipo 80 y el CUIT, por cualquier monto. Sin documento, solo hasta el umbral.
- **Estado:** bien. **Pregunta para el contador:** ¿la RG 5866/2026 cambia algo más de la B a consumidor final (leyendas, datos que se imprimen)?

## Notas de crédito y anulaciones

### 8. Nota de crédito de una factura de otro mes, y por un importe parcial

- **Qué pasa:** en diciembre el cliente devuelve una parte de lo que se le facturó en noviembre.
- **Qué hace hoy:** la nota lleva la letra de la factura que corrige (A con A, B con B) y va asociada a ella, con su tipo, punto de venta, número y fecha (CbtesAsoc). Sale con la fecha del día, así que su IVA es del mes de la nota. Se puede hacer por renglones y cantidades. Lo que ya devolvieron otras notas no se puede volver a devolver, y la suma de las notas cierra con el original al centavo, también con percepción (`TestNotaParcialRespetaLoQueQueda`, `TestDosParcialesSumanElOriginal`, `TestMuchasNotasParcialesSumanElOriginal`, `TestDosParcialesConPercepcionSumanExacto`, `TestNotasSobreNotas`). La nota de una factura que todavía no tiene CAE espera a esa factura, porque ARCA rechaza un asociado que no conoce.
- **Estado:** bien.

### 9. Anular una venta ya facturada

- **Qué pasa:** el cliente se arrepiente después de que salió la factura.
- **Qué hace hoy:** una factura con CAE no se borra ni se da de baja: se anula con una nota de crédito, que devuelve stock y plata por la **Devolución** (`TestNotasYAnulacion`, `TestDevolucionDeUnPedidoFacturado`, `TestDevolucionDeUnPedidoFacturadoACuenta`). Solo se da de baja un comprobante **sin CAE**, que ARCA nunca vio, y su número se ocupa sin dejar huecos (`TestSinCAENoSeAnulaNiLlevaNotas`, `TestLaVentaAnuladaNoSeAutoriza`, `TestBajaDelTerceroDeCinco`). Un pedido cancelado no se factura (`TestPedidoCanceladoNoSeFactura`).
- **Estado:** bien.

## Cuando ARCA falla

### 10. ARCA no responde a mitad del pedido del CAE

- **Qué pasa:** se corta internet o ARCA tarda, justo después de mandar el pedido. No se sabe si ARCA autorizó o no.
- **Qué hace hoy:** el comprobante se numera y se guarda antes de hablar con ARCA, y el pedido del CAE va afuera de esa transacción. Al reintentar, primero se pregunta el último autorizado (FECompUltimoAutorizado). Si ARCA ya tiene ese número, se consulta (FECompConsultar) y se adopta su CAE si el documento y el total coinciden. Nunca se pide un número nuevo ni se duplica (`TestCorteEntreElCaeYElGuardado`, `TestRespuestaPerdida`, `TestElCAERecuperadoConservaLaFecha`). Mientras ARCA no contesta, la venta queda hecha y el worker reintenta solo cada diez minutos (`TestARCACaidoSeAutorizaSolo`). Un solo pedido de CAE a la vez, con un candado, aunque haya veinte ventas juntas (`TestAutorizarVeinteALaVez`, `TestAutorizarEnOrden`).
- **Estado:** bien.

### 11. ARCA rechaza, o contesta con errores del pedido

- **Qué pasa:** ARCA puede contestar de dos formas que no son un CAE. Puede **rechazar el comprobante**, con observaciones sobre un dato. O puede devolver **errores del pedido** sin mirar el comprobante: su base de datos caída (501, 502), el permiso del certificado vencido o un token que no vale (600).
- **Qué hacía:** el rechazo se guardaba con su motivo traducido a qué hacer, se corregía el receptor y se reenviaba con el mismo número (`TestRechazadoSeCorrigeYDestraba`). Una autorización con observaciones guarda las observaciones junto al CAE. Pero los errores del pedido también dejaban la factura **rechazada**. Así quedaba afuera del reintento automático, que solo toma las emitidas, y la pantalla pedía corregir los datos del cliente, que estaban bien.
- **Qué se cambió:** cuando ARCA contesta con errores y sin el detalle del comprobante, la factura sigue **emitida**, con el número y el motivo a la vista («ARCA tuvo un problema de su lado»). El reintento solo la vuelve a mandar. Un rechazo de verdad sigue siendo rechazo. Prueba: `TestARCASinProcesarNoEsUnRechazo`.
- **Estado:** arreglado en esta tanda.

### 12. El punto de venta mal configurado

- **Qué pasa:** en ARCA el punto de venta se dio de alta como «Factura en línea» y no como web service, se cargó con otro número, o está bloqueado o dado de baja.
- **Qué hacía:** no se notaba hasta la primera venta. ARCA no autorizaba nada de ese punto, y cada comprobante emitido ahí quedaba numerado y sin CAE.
- **Qué se cambió:** el estado de ARCA, arriba de **ARCA e impuestos › Configuración**, compara los puntos de venta activos con los que ARCA tiene dados de alta para web service (FEParamGetPtosVenta). Dice cuál falta y cuál está bloqueado o dado de baja. Solo en producción, porque en homologación ARCA no tiene puntos. El simulador contesta ese método. Prueba: `TestElPuntoDeVentaQueArcaNoTiene`. El manual (`punto-de-venta-nuevo`) dice que hay que mirarlo. Desde el 23/12, lo que contestó ARCA se guarda cinco minutos (antes se pedían el ticket y los puntos cada vez que se abría la pantalla): con un punto que se activa o desactiva se pregunta de nuevo, y lo que se arregla del lado de ARCA tarda hasta cinco minutos en verse. Prueba: `TestElEstadoDeArcaNoPreguntaCadaVez`.
- **Estado:** arreglado en esta tanda. Falta comprobar contra ARCA de producción cómo contesta un punto «Factura en línea». **Depende del certificado.**

### 13. La fecha del comprobante fuera de lo que ARCA acepta

- **Qué pasa:** en la venta de bienes, ARCA acepta hasta cinco días para atrás o para adelante, y nunca una fecha anterior al último autorizado de la serie. Lo emitido sin certificado, o rechazado y reenviado una semana después, quedaría trabado.
- **Qué hace hoy:** lo de los últimos cinco días y del mismo mes sale con su fecha (el ARCA caído del sábado que vuelve el lunes). Lo más viejo, o de un mes cerrado, no lo mueve el sistema solo. Lo autoriza alguien desde Facturación con la fecha de hoy, la fecha original queda guardada y en la bitácora, y el cierre lo marca «Autorizados fuera de su mes» (`TestReintentoConLaFechaDeHoy`, `TestElReintentoRespetaLaFecha`, `TestLaVentaNoArrastraLoAtrasado`). Las fechas van en hora argentina (`TestLibroIvaEnHoraArgentina`).
- **Estado:** bien. La decisión sobre lo atrasado ya está en `CONTADOR-SIN-CAE.md` (autorizar con fecha de hoy o dar de baja y reemitir).

## Importes e impuestos

### 14. IVA 21 % y 10,5 % en el mismo comprobante

- **Qué pasa:** en la misma factura van fenólicos al 21 % y algo con alícuota reducida.
- **Qué hace hoy:** cada producto tiene su alícuota (0, 10,5, 21 o 27 %). La factura toma la de cada renglón del pedido, informa a ARCA un AlicIva por alícuota y discrimina las dos en la A. Lo exento va solo en ImpOpEx. Una alícuota que no está en la lista no se factura (`TestLaAlicuotaSaleDelRenglonDelPedido`, `TestAlicuotaFueraDeLaLista`, `TestExentoNoVaAlNeto`).
- **Estado:** bien en lo técnico. **Pregunta para el contador:** ¿hay algún producto de la maderera que vaya al 10,5 % (por ejemplo, madera en bruto o rollizos) o exento? Hoy todos nacen al 21 % y la alícuota se cambia en la ficha del producto.

### 15. Redondeos entre los renglones y el total

- **Qué pasa:** los precios son finales, con IVA. Cada renglón se desagrega por su lado, y los centavos podrían no cerrar contra el total.
- **Qué hace hoy:** el neto de cada renglón es el precio sobre (1 + alícuota) y el IVA es la diferencia, así que cada renglón suma su total exacto. La prueba nueva arma 5.000 comprobantes al azar, con 21, 10,5, 27 y exento mezclados, cantidades con decimales y percepción. En todos cierran las tres cuentas que controla ARCA (ImpTotal = neto + IVA + tributos + exento, la suma de los AlicIva = ImpIVA y la de las bases = ImpNeto), y el total facturado es lo cobrado. Prueba: `TestLosRedondeosCierranComoLosPideARCA`, además de los golden contra el TypeScript.
- **Estado:** bien.

### 16. Percepción de Ingresos Brutos (padrón de ARBA)

- **Qué pasa:** a un inscripto que figura en el padrón de ARBA hay que percibirle la alícuota del padrón. Al consumidor final, no.
- **Qué hace hoy:** el padrón mensual de ARBA se importa entero (`.txt` o `.zip`). La percepción sale de la fila vigente de cada CUIT, sobre el neto gravado, como tributo 02. Al consumidor final y al exento no se les percibe. Con el padrón vencido no se percibe la alícuota de «no figura» (`TestLaPercepcionSaleDelPadron`, `TestConElPadronVencido`, `TestElClienteNuevoFiguraEnElPadron`). Las retenciones que hace el cliente al pagar se cargan en el recibo y van a Deudores.
- **Estado:** bien. **Preguntas para el contador:** ¿qué alícuota se usa con quien no figura en el padrón? (hoy no se percibe hasta que la carguen). ¿Hay clientes de CABA o de convenio multilateral que pidan otro padrón?

## De dónde sale la venta

### 17. La factura del pedido del bot o del sitio

- **Qué pasa:** un pedido que entra por WhatsApp o por el sitio se paga por Mercado Pago o transferencia y se entrega días después.
- **Qué hace hoy:** el pedido no se factura solo ni al pagar ni al entregar. Se factura desde **Pedidos › Facturar**, una sola vez (`TestFacturarPedidoUnaSolaVez`), con el descuento cobrado y el envío como renglón (`TestFacturaDelPedidoConDescuento`). Lo cobrado antes de facturar va a Anticipos según la regla del contador. La venta del mostrador sí sale facturada al cobrar.
- **Estado:** espera al contador. **Pregunta:** el pedido pagado por adelantado, ¿se factura al cobrarlo o al entregarlo? Es la misma pregunta de la seña que ya está en `CONTADOR-SIN-CAE.md` (si el cobro congela el precio, el hecho imponible es el cobro). Si dicen «al cobrar», se puede hacer que el pago confirmado facture solo.

### 18. Facturar un acopio o una seña

- **Qué pasa:** el cliente paga hoy 40 placas y las va retirando en el mes (acopio), o deja una seña por un pedido que todavía no tiene precio cerrado.
- **Qué hace hoy:** la venta en acopio se factura entera al venderse, y la mercadería queda reservada. Los retiros no vuelven a facturar. La devolución sabe cuánto queda en el acopio (`TestDevolucionDeUnPedidoFacturado`). La seña entra como Anticipo de clientes y se aplica cuando sale la factura del pedido con CAE.
- **Estado:** acopio, bien. La seña **espera al contador** con una pregunta que ya está en `CONTADOR-SIN-CAE.md`: ¿las señas congelan precio? Si es así, hay que facturarlas al cobrarlas.

### 19. Moneda extranjera

- **Qué pasa:** un cliente quiere pagar o facturar en dólares.
- **Qué hace hoy:** todo comprobante va en pesos (MonId PES, cotización 1). El simulador rechaza otra moneda. No hay facturación en dólares.
- **Estado:** espera al contador. **Pregunta:** ¿se necesita facturar en moneda extranjera? Si es sí: ¿con qué cotización (la del BNA del día anterior, que pide ARCA) y cómo va al libro IVA?

### 20. Dos cajas facturan a la vez

- **Qué pasa:** el mostrador y el aserradero cobran en el mismo segundo.
- **Qué hace hoy:** cada punto de venta numera por su lado (`TestCadaSucursalConSuPuntoDeVenta`). El número se toma con un candado por punto de venta y tipo, dentro de la transacción que crea el comprobante: si algo falla, el número no se quema. Los pedidos de CAE van de a uno y en orden (`TestNumeracionConcurrente`, `TestAutorizarVeinteALaVez`). Un CAE de homologación queda marcado y fuera del libro IVA (`TestCaeDeHomologacion`).
- **Estado:** bien.

---

## Lo que falta y no es código

- **El certificado de producción** (casos 3, 5, 6 y 12): con él se homologa lo que el simulador no puede asegurar. Es cómo contesta ARCA un punto de venta «Factura en línea» y una B a un exento sin CUIT. Y es la consulta al padrón de constancia de inscripción, si se asocia ese servicio.
- **Las preguntas al contador:** casos 1 (igual o mayor al umbral), 6 (percepción al exento), 7 (RG 5866/2026), 14 (productos al 10,5 %), 16 (alícuota sin padrón, otras jurisdicciones), 17 y 18 (cuándo se factura lo cobrado por adelantado) y 19 (moneda extranjera). Las de los casos 4, 13 y 18 ya estaban en `CONTADOR-SIN-CAE.md`.
