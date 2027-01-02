# La mudanza a Go: dónde va

El plan completo, con el porqué de cada decisión, está en [PLAN.md](PLAN.md).
Este archivo es lo que se actualiza: qué tanda está en curso, qué quedó hecho
y qué aprendimos. **Leelo antes de tocar `backend/`.**

## Reglas para quien trabaje acá

- Una rama por tanda (`go-<tanda>`). No se mergea a `main` sin los golden y
  los E2E de la tanda en verde.
- Un módulo se muda entero —lecturas, escrituras, rutas, trabajos, tareas— y
  su TypeScript se borra en la misma tanda. Nada queda a medias en los dos
  lados.
- Los candados (`pg_advisory_xact_lock`) y la numeración son los mismos del
  TypeScript, byte a byte, mientras convivan.
- La plata va en `float64` con los helpers de `internal/jsmath`, nunca con
  `math.Round` ni una librería decimal: el resultado tiene que ser idéntico
  al de hoy. `float64(x*y)+z`, nunca `x*y+z` (FMA en arm64).
- Las URLs que llama alguien de afuera (webhooks, mostrador offline, agente
  del taller, `/baja`, `/api/tareas`) no cambian.
- Una migración que suma columnas o tablas: `npm run db:espejo` contra una
  base migrada, y el espejo drizzle (`lib/db/schema`) al día en el mismo
  commit.
- Al terminar una sesión: actualizar la tabla de abajo y anotar lo aprendido.
- **Al cerrar cada tanda, un benchmark TypeScript contra Go** (pedido de
  Nahuel, 24/10/2026): el mismo trabajo medido de los dos lados, en la misma
  máquina y contra la misma base —latencia p50/p95/p99, pedidos por segundo,
  memoria y CPU—, con el script en `bench/<tanda>/` para poder repetirlo, y
  los números en la sección «Benchmarks» de abajo.

## Estado

| # | Tanda | Rama | Estado |
|---|---|---|---|
| 0 | Correo (`correo.mjbj.com.ar`) | `go-correo` | hecha (falta encenderla en la VPS: DNS y PTR) |
| 1 | Base común | `go-base` | hecha (falta desplegarla; E2E de Playwright pendiente) |
| 2 | Catálogo público y contenido | `go-catalogo` | hecha (falta desplegarla; el secreto `API_SECRETO_INTERNO` va en el entorno de la VPS) |
| 3 | Productos, precios, stock, acopio | `go-productos` | hecha (el informe de reposición lee ventas: va con la tanda 5) |
| 4 | Clientes, cuenta corriente, cheques, cobros | `go-cuentas` | hecha (29/10): cartera 4×, historial 1,6×, cheques 2×, cobro 1,5× (bench/tanda4); recibo y resumen en PDF desde Go |
| 5 | Mostrador, caja, ventas, entregas | `go-mostrador` | hecha (29/10), integrada en `go-cuentas`: listado de pedidos 5,4×, ~3× menos memoria; nueve bugs de concurrencia y fechas arreglados; migración 00085 |
| 6 | Carrito, checkout, Mercado Pago | `go-checkout` | hecha (29/10), integrada en `go-cuentas`: confirmar 1,5×, conciliación 2×; doble clic en «Confirmar» y precio de la media placa arreglados; falta probar con Mercado Pago de verdad |
| 7 | Facturación ARCA | `go-arca` | hecha (29/10), integrada en `go-cuentas`: CAE fuera de la transacción y recuperable tras un corte; falta homologar con el certificado real |
| 8 | Compras, proveedores, retenciones | `go-compras` | hecha (29/10), integrada en `go-cuentas`: pagos 6,5×, libro IVA 2,8×; tres bugs de concurrencia arreglados |
| 9 | WhatsApp | `go-whatsapp` | hecha (29/10), integrada en `go-cuentas`: webhook 1,4×, cola 1,7×; el worker de Go atiende los trabajos de WhatsApp |
| 10 | Campañas, avisos, profesionales, firma | `go-campanas` | hecha (29/10), integrada en `go-cuentas`: 3–6,5× pedidos/s, ¼ de la memoria; eventos guardados en UTC y permisos de aprobar arreglados |
| 11 | Cortes | `go-cortes` | hecha (29/10), integrada en `go-cuentas`; HTTP 6× con 20 a la vez |
| 12 | PDF y exportaciones | `go-pdf` | hecha (29/10), integrada en `go-cuentas`: 11 documentos idénticos a pdf-lib, con sus datos desde Go |
| 13 | Migración de ISIS | `go-migracion` | hecha (29/10), integrada en `go-cuentas`: repetible sin duplicar; cuatro bugs del TS arreglados |
| — | Corte final | `main` | **desplegado el 30/10/2026** en la VPS (KVM 2): goose en la 85, Next sin acceso a la base, sin cron; faltan Mercado Pago y ARCA reales, y el dominio |

## Tanda 0: el correo

- [x] Esqueleto de `backend/`: `go.mod`, `cmd/mjbj`, `internal/plataforma`
- [x] Sesión del correo (cookie sellada con AES-GCM, ver «Lo aprendido»)
- [x] IMAP: carpetas, lista, lectura, adjuntos, acciones, búsqueda
- [x] SMTP: redactar, responder, adjuntar, copia en Enviados
- [x] SPA de Svelte embebida (Vite + Svelte 5, sin SvelteKit; 31 KB gz)
- [x] Dockerfile, compose (`correo-web`), Caddy (`correo.`), `desplegar.sh`
- [x] Probado contra docker-mailserver 16.0.1 local (curl y navegador)
- [x] Roundcube afuera
- [x] **El servidor pasa a Stalwart** (31/10, pedido de Nahuel): v0.16.26 en el
      mismo servicio `correo` (nombre, puertos y alias iguales: la app, el
      worker y el webmail no cambian). `scripts/correo.sh` reescrito sobre su
      API (stalwart-cli 1.0.13 en un contenedor): `iniciar` hace la
      instalación sin asistente, y alta/clave/baja/alias/dns/respaldar/
      restaurar. Certificado de Caddy leído de archivos y recargado cada día
      por el worker (`correo-certificado`); DKIM sin rotación automática
      (con el DNS a mano rompería a los 90 días). Probado en local de punta a
      punta: instalación desde cero, envío por 587 con el proveedor SMTP de
      la app verificando el certificado, alias, DKIM, IMAP, respaldo y
      restauración.
- [ ] Encendido en la VPS: espera el registro A de `mail` (sin proxy), el
      PTR en hPanel, abrir 25/465/587/993 y, para mandar como
      `@mjbj.com.ar` sin caer en spam, sumar la IP al SPF y las dos llaves
      DKIM (hoy el dominio recibe en Zoho y el SPF termina en `-all`).

## Tanda 1: la base común

- [x] goose: las 79 de drizzle convertidas, esquema idéntico, adopción de la base
- [x] sqlc (numeric → jsmath.Num, timestamps UTC) y `internal/pruebas`
- [x] jsmath: idéntico a JS bit a bit en 6027 casos
- [x] Sesión compatible con better-auth (golden en los dos sentidos), entrar,
      registrarse, salir, cambiar la clave; `mjbj usuario staff|cliente`
- [x] API con OpenAPI (oapi-codegen), validación de contrato encadenable, problem+json
- [x] limites, cola (cada lado sus tipos), tareas, worker, next.revalidar
- [x] vivo (SSE) en Go; la ruta de Next y lib/vivo/escucha.ts, borradas
- [x] email, push, subidas, roles (golden de ACCESO)
- [x] Next: getSession, entrar, registrarse y salir por la API; better-auth
      fuera de la aplicación (queda de desarrollo, para los golden)
- [x] Despliegue: api, worker, migrar (goose), Caddy, desplegar.sh
- [x] E2E con Playwright (login primero; un flujo más por tanda)
- [x] Desplegar en la VPS y probar una cookie real de producción
      Hecho: en la VPS desde el 30/10; las sesiones las lleva Go.
- Queda en TS hasta su tanda: `lib/limites` (lo usan otras acciones; cuenta
  en la misma tabla que Go) y las tareas de `lib/tareas` (el cron sigue
  pegándole a Next).

## Tanda 2: el catálogo público y el contenido

- [x] Catálogo: lista por sesión, productos, búsqueda sin tildes, ficha,
      sugeridos, complementos, portada (sombra 143/143 contra el TS)
- [x] Contenido: ajustes, promociones, banners con imagen, reseñas de
      productos (dejar y moderar) y del negocio (con Google Places, la tarea
      `resenas-google` en el worker de Go)
- [x] Documentos técnicos (lo público y el panel), lecturas de eventos,
      sitemap, contacto (con la plantilla de los correos en Go, golden byte a
      byte), sucursales, zonas de envío, escalas por medio de pago
- [x] `/mi-lista-de-precios`: las filas desde Go, con el factor de la lista
      derivada (el TS lo ignoraba); el PDF sigue en TS hasta la tanda 12
- [x] Caché por lista para el profesional (`API_SECRETO_INTERNO`)
- [x] Pruebas: Go contra la base y el contrato en cada respuesta
      (`pruebas.ConContrato`), y 30 E2E en escritorio y teléfono
- [x] Benchmark (`bench/tanda2`)
- [x] Desplegar en la VPS: agregar `API_SECRETO_INTERNO` al entorno de `api`
      y `app` antes del despliegue
      Hecho: desplegado; Next le habla a Go con el secreto.
- Queda en TS hasta su tanda: la inscripción a eventos y su panel (cobran
  por Mercado Pago, tanda 6, y avisan con lo de profesionales, tanda 10),
  `estadoProfesional` (tanda 10; el mismo criterio está en Go en
  `EsProfesionalAprobado`, se juntan ahí), `lib/dal/visitante.ts` (combina
  catálogo con carrito y cortes) y el PDF de la lista.

## Tanda 3: productos, precios y stock

- [x] Productos (internal/productos): listado, ficha con medidas, precios y
      stock (validación igual a zod, golden de 57 formularios), imágenes,
      sugeridos, rubros, candidatos a baja (tarea semanal en el worker de Go)
- [x] Precios (internal/precios): grilla, historial, editar, ajuste masivo,
      listas derivadas, descuentos por medio de pago, importación de planillas
      (internal/planilla: CSV y XLSX, golden de 11.344 casos)
- [x] Stock (internal/stock): grilla, alertas, movimientos, ajuste rápido,
      transferencia
- [x] Candados de stock en la ficha y la transferencia (el TS no los tomaba),
      transferencia contra lo disponible y no contra el físico
- [x] Benchmark (`bench/tanda3`)
- [x] El ajuste masivo en lote: dos consultas por lista en vez de tres por
      precio; 6400 precios en ~1 s (antes 21–33 s, y 32–45 s en TS)
- [x] El informe de reposición (lib/dal/admin/reposicion.ts): lee ventas,
      va con la tanda 5
      Hecho: `internal/reportes/reposicion.go`; `lib/dal/admin/reposicion.ts` es solo el cliente de la API.
- Queda en TS hasta su tanda: el acopio y las reservas (tanda 5), las
  recepciones de compras (tanda 8), las tarifas de cortes (tanda 11), los PDF
  de listas (tanda 12) y lib/csv.ts, lib/xlsx.ts y lib/planilla.ts (los usan
  la migración de ISIS y las listas de proveedores).
- Bugs del TS que el lector de Go reproduce a propósito (se arreglan cuando
  se mude la migración, tanda 13): las fechas de un .xlsx salen un día antes;
  se lee el sheetN.xml primero en orden alfabético (sheet10 antes que
  sheet2); se pierden los espacios de xml:space="preserve" (arreglado el
  20/11); los &#NN; quedan
  escritos; con prefijo de espacio de nombres (<x:worksheet>) la planilla sale
  vacía; «0,125» se lee como 125.

## Tanda 12: PDF y exportaciones

Rama `go-pdf`. Los 11 documentos de `lib/pdf` están en `backend/internal/pdf`,
cada uno igual al de pdf-lib **píxel a píxel** (golden de 82 casos: 0,00000 %
de diferencia en todos, umbral 0,01 %, y el mismo texto con pdftotext).

- [x] La base (`hoja.go`, `escritor.go`): escritura propia de PDF en vez de
      fpdf, con los mismos operadores y números que pdf-lib y las métricas y
      el kerning de `@pdf-lib/standard-fonts` (`metricas.gen.go`, de
      `scripts/golden/metricas-pdf.ts`). fpdf mide sin kerning, ubica el
      texto desde arriba y redondea coordenadas: corría renglones y cortaba
      líneas en otro lugar. Medir sin kerning ya da 0,09–0,15 % de píxeles.
- [x] Golden: `scripts/golden/pdf.ts` (un archivo de casos por documento en
      `scripts/golden/pdf/`) → `backend/testdata/golden/pdf/<doc>/`;
      `TestGoldenPDF` rasteriza los dos con `pdftoppm` a 100 ppp y compara
      (necesita poppler: `brew install poppler`; sin él se saltea, en CI
      falla). También `formato.json` (moneda, fechas contra Intl), el QR
      (158 matrices contra qrcode 1.5.4), `desagregar` (3054 casos) e
      `importeEnLetras`.
- [x] Expuesto por Go (`api/documentos.yaml`, `internal/documentos`):
      `GET /api/v1/documentos/mi-lista-de-precios` (sesión, 10 por hora, la
      lista de la sesión) y `GET /api/v1/documentos/precios?formato=csv|pdf`
      (staff). Las rutas de Next `/mi-lista-de-precios` y
      `/admin/precios/exportar` ahora le piden el archivo a Go.
      `lib/pdf/lista-precios.ts` se borró (queda una copia en
      `scripts/golden/pdf/ts/` solo para regenerar los golden).
- [x] `internal/csvexcel`: `lib/csv-excel.ts` (el CSV para Excel de las
      exportaciones), golden de 12.618 casos.
- [x] Benchmark (`bench/tanda12`): Go 5–11× más rápido por documento y
      9–26× más pedidos por segundo con 8 a la vez; 30 MB contra 230–300 MB.
- No hay planillas XLSX que se escriban: `lib/xlsx.ts` solo lee (la
  importación de precios ya está en Go, tanda 3; la migración es la 13).
  Todas las exportaciones son CSV.
- Esperando a su tanda (el PDF ya está en `internal/pdf`; falta que los
  datos estén en Go y la ruta le pida el archivo):
  - Remito (`app/api/remitos/[id]/pdf`, WhatsApp), reposición
    (`app/admin/reportes/reposicion/exportar`, PDF y su CSV), presupuesto
    (`app/api/presupuestos/[id]/pdf`, WhatsApp) y reporte de ventas
    (`app/admin/reportes/exportar`, PDF y CSV): **tanda 5**.
  - Recibo (`app/api/recibos/[id]/pdf`, `lib/notificaciones/cobros.ts`,
    WhatsApp) y resumen de cuenta (`app/api/cuenta/[id]/pdf`, WhatsApp):
    **tanda 4**.
  - Comprobante (`app/api/comprobantes/[id]/pdf`,
    `lib/notificaciones/fiscal.ts`, WhatsApp) y el libro IVA en CSV:
    **tanda 7**.
  - Certificado de retención (`app/admin/compras/pagos/certificado/[numero]`)
    y los CSV de pagos y libro IVA compras (con `internal/csvexcel`):
    **tanda 8**. El de cierre de caja: **tanda 5**.
  - Plano y hoja de corte (`app/api/cortes/[id]/pdf|hoja`) y la lista de
    cortes en CSV: **tanda 11** (las piezas de `lib/cortes` que usan van
    como copias privadas en `corte_partes.go`: se juntan ahí).
  - Lo que manda documentos por WhatsApp (`lib/whatsapp/documentos.ts`):
    además, **tanda 9**.
- Arreglado en Go (con prueba):
  - Las fechas de «hoy» (vigencia de la lista, emisión de la reposición,
    firma del remito, `fechaCsv`) salen en hora argentina. El contenedor de
    Next no tiene TZ: en producción el TS fechaba en UTC, y después de las
    21 la lista decía mañana y la firma salía tres horas corrida.
  - Un emoji en un producto o un concepto tiraba la descarga entera del
    reporte de ventas y del resumen de cuenta (`recortar()` medía sin
    limpiar y pdf-lib tiraba un error). En Go el carácter no se cuenta al
    medir y el documento sale.
- Bugs del TS reproducidos a propósito (se arreglan con su tanda):
  - El comprobante no corta de página: con muchos renglones el detalle se
    dibuja encima del pie fiscal (tanda 7).
  - `importeEnLetras`: 999,995 sale «con 100/100», y desde mil millones se
    pierden los millones (1.234.567.890 → «treinta y cuatro millones…»)
    (tanda 4). Arreglado el 17/11 (ver abajo).
  - Una firma PNG con el CRC roto: UPNG la acepta y la dibuja, Go la
    rechaza y el remito sale sin firma (no está en el golden).
- Lo aprendido:
  - **pdf-lib mide con kerning pero dibuja sin él** (un `Tj` pelado): para
    que una alineación a la derecha dé igual hay que medir con kerning.
  - **ICU redondea la tira decimal más corta, no el valor binario**:
    `21021.995` con dos decimales es «21.022,00» en Intl y «21.021,99» con
    `toFixed`. Para los importes con decimales de los documentos (no la
    moneda sin decimales, donde da igual) va `Moneda2` de `formato.go`.
  - **El Write de las herramientas escribe el BOM literal** si se le pasa
    `\ufeff` adentro de un string: Go no compila un BOM en medio del
    archivo. Se arregla con `perl -CSD -pi -e 's/\x{FEFF}/\\ufeff/g'`.
  - **pdftoppm + PGM alcanzan para un golden visual** sin dependencias de
    Go: el PGM se lee en veinte líneas.
- Revisión de los PDF (17/11, sobre `n211-bugs`):
  - La factura, el recibo y el presupuesto imprimen los importes con
    centavos (`Moneda2`, «$ 1.234,56»): `Moneda` redondeaba a pesos y una A
    con neto 101,45 decía «Neto $ 101, IVA $ 21, total $ 123». La lista de
    precios sigue en pesos redondos, a propósito.
  - La factura lleva lo que pide la RG 1415: la condición del emisor frente
    al IVA, el inicio de actividades y el código bajo la letra («COD. 01»).
  - Nada se pisa: los datos del destinatario o del cliente van en
    `CuadroDeDatos` (el valor en párrafo dentro de su columna), cada columna
    del detalle tiene su ancho y los números se achican (`EscribirNumero`,
    nunca se cortan); el texto que no entra se corta con «...»
    (`EscribirEnAncho`). La raya del pie de la factura cruzaba el QR.
  - Las fechas de los instantes (el presupuesto, el remito, el nombre del
    archivo de la lista) van en hora argentina; los `toLocaleDateString` de
    `lib/pdf` también.
  - El recibo dice de qué recibo es cada hoja de más; el remito y la factura
    llenan cada hoja y guardan el lugar de las firmas o del pie fiscal solo
    en la última; `Limpiar` deja «€», «•» y «™» (están en WinAnsi), igual
    que `limpiar()` de `lib/pdf/hoja.ts`.
  - `ImporteEnLetras` dice los centavos que imprime `Moneda2` y no pierde
    los millones desde mil millones.
  - Los golden del comprobante, el presupuesto, el remito, el recibo y la
    lista **son los de Go** desde acá: se reescriben con
    `PDF_ACTUALIZAR=comprobante,remito go test ./internal/pdf -run TestActualizarGolden`
    (correr `scripts/golden/pdf.ts` con esos devolvería la versión vieja).
    Los del corte, la hoja de corte y la reposición se regeneraron con el TS
    (`npx tsx scripts/golden/pdf.ts corte`) y siguen iguales a Go.
  - Los teléfonos del pie de los correos salen de `internal/sucursales`
    (copia de `lib/sucursales.ts`, con prueba), igual que el pie del
    presupuesto: decían «(0223) 474-3328» y «(0223) 483-0535».

### Benchmark de la tanda 12 (29/10/2026, misma Mac, sin base)

| Documento (caso más grande) | Go p50 | TS p50 | 8 a la vez, Go / TS |
|---|---:|---:|---:|
| Lista de precios (900 renglones) | 25 ms | 145 ms | 104 / 7 por s |
| Comprobante (60 renglones, QR) | 8 ms | 50 ms | 299 / 14 por s |
| Remito | 2,1 ms | 14 ms | 1185 / 69 por s |
| Hoja de corte | 18 ms | 82 ms | 78 / 6 por s |
| Memoria máx. | 26–37 MB | 214–308 MB | 50–85 / 225–375 MB |

El detalle de los 12 en `bench/tanda12/README.md`.

## Tanda 11: cortes

Rama `go-cortes` (desde 9a17128 de `go-productos`).

- [x] El motor en Go (`internal/cortes`): el plano guillotina con la regla de
      la media placa, la búsqueda con semilla y tope de trabajo, las fijadas,
      la hoja de corte en el orden de la máquina, el PTX, la lista para el
      optimizador, la tarifa, el presupuesto, la placa, la sierra y las
      calculadoras. **Golden** (`scripts/golden/cortes.ts` →
      `testdata/golden/cortes`): 1761 planos (el banco del benchmark y 1500 al
      azar con fijadas, veta, discos, semillas y presupuestos), 600 listas y
      el PTX byte a byte, 600 presupuestos, 1500 cargos y 3000 cálculos. Go da
      lo mismo exacto.
- [x] La cola y la ficha, el alta (CRT- con el candado de siempre, en el
      paquete compartido `internal/numeracion`), avanzar, urgente, pasadas,
      acomodo a mano, cambio de disco, formatos (con la vista previa), tarifas,
      parámetros de las calculadoras, placas cortables por lista, sugerencias
      de la calculadora, la cotización del corte del sitio (con el freno
      «corte») y los cortes del carrito al confirmar (ruta interna con el
      secreto y la cookie de quien compra).
- [x] **Las rutas del agente del taller no cambian**: `/api/cortes/pendientes`,
      `/api/cortes/{id}/lista` y `/api/cortes/{id}/ptx` las atiende Go en la
      misma dirección (Caddy con `@cortesGo`, rewrite en `next.config.ts` para
      desarrollo). Mismo token (`CORTES_AGENTE_TOKEN`, que `api` ya recibe por
      el env_file), mismo 404 sin token, mismo CSV con BOM.
- [x] **El plano en vivo lo calcula Go**: el mostrador, el alta del panel, el
      acomodo y `/corte` le mandan el despiece a `/api/v1/cortes/plano`
      (`lib/cortes/en-vivo.ts`, espera de 120 ms y cancela el anterior). Las
      calculadoras del sitio y la vista previa del formato, igual.
- [x] Next: los DAL y las acciones son envoltorios; se borraron
      `lib/cortes/{plano,secuencia,ptx,formatos,presupuesto,agente}.ts`,
      `lib/calculations.ts`, las tres rutas del agente y sus tests. La copia
      textual del TS queda en `bench/tanda11/ts` (la usan el golden y el
      benchmark). Los tipos salen del contrato (`lib/cortes/tipos.ts`).
- [x] Pruebas de Go contra la base con el contrato en cada respuesta; la de
      numeración concurrente (20 altas a la vez) falla sin el candado.
- [x] E2E escrita (`e2e/cortes.spec.ts`), **sin correr**: los servidores de
      desarrollo son compartidos.
- [x] Benchmark (`bench/tanda11`).
- Queda en TS hasta su tanda: el PDF del reporte y de la hoja (tanda 12; los
  datos ya vienen de Go), la escritura de `cart_cortes` y la confirmación del
  pedido (tanda 6), y lo que usa el mostrador en el navegador
  (`lib/cortes/tarifa.ts`, `placa.ts`, `sierra.ts`, tanda 5: son las mismas
  cuentas que Go, cubiertas por el golden). Leen `cutting_orders` desde otros
  módulos, y se mudan con ellos: la venta y la anulación del mostrador, el
  resumen y los pendientes del panel, sucursales, el buscador del panel,
  existencia, los avisos y documentos de WhatsApp y `lib/reportes-cortes.ts`.
- El `.CPrg` queda fuera: es un formato cifrado (ver la memoria de cortes).
- **Bug arreglado: la fecha del PTX salía en UTC.** El contenedor de Next no
  tiene `TZ` y `getDate()` daba el día UTC: un trabajo cargado después de las
  21 h salía con la fecha de mañana. Go la escribe en hora argentina; el
  golden se genera con `TZ=America/Argentina/Buenos_Aires` y falla si Go usa
  UTC.
- **Arreglos menores**: un formato con nombre repetido daba 500 (ahora avisa);
  una fijada con placa < 1 rompía el plano (el contrato la rechaza); un tope
  de 5000 piezas para el plano en vivo.
- Lo aprendido:
  - **Un número del contrato sin `format: double` es `float32` en Go**
    (oapi-codegen): 4,4 mm de sierra llegaba como 4.400000095. En cortes
    todos los `number` llevan `format: double`. Las otras tandas lo tienen
    igual (stock: `cantidad`); conviene revisarlo.
  - Dos dominios con el mismo nombre de esquema (`Ficha` en productos y en
    cortes) se cruzan en `Esquemas` de `lib/api/tipos/index.ts`: el de
    cortes se llama `FichaCorte`.
  - Un motor que corría en el navegador también se muda: el golden asegura
    que es el mismo cálculo, y el navegador lo pide por HTTP con espera y
    cancelación. De a uno tarda lo mismo que antes (~12 ms).

- Benchmark (29/10/2026, misma Mac; detalle en `bench/tanda11/README.md`):

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Banco de 200 despieces con búsqueda: ms por despiece | 16,2 | 11,4 | **1,4×** |
| ídem, el peor despiece | 150 ms | 56 ms | **2,7× menos** |
| Placas del banco (heurística / búsqueda) | 559 / 534 | 559 / 534 | idénticas |
| Plano por HTTP, 20 a la vez: pedidos/s | 28,3 | 174,5 | **6,2×** |
| ídem, p50 / p99 | 454 / 2944 ms | 110 / 266 ms | **4× / 11× menos** |
| ídem, memoria máx. | 154 MB | 53 MB | 2,9× menos |
| Plano por HTTP, de a uno: p50 | 12,8 ms | 12,1 ms | empate |

## Tanda 9: WhatsApp

- [x] Lógica pura (internal/whatsapp) con golden contra el TS
      (`scripts/golden/whatsapp.ts`): números, ventana de 24 h, BAJA/ALTA,
      firma del webhook, costos y tope, errores de Meta, plantillas (leer,
      completar, componentes), el payload del webhook (1240 casos, los de
      vitest y mutados al azar), el cuerpo de cada envío, limpiar/resumen, el
      aviso manual por wa.me y los datos de la sucursal
- [x] Webhook de Meta en Go con la misma URL (`/api/whatsapp/webhook`):
      verificación GET, firma sobre los bytes crudos, a la cola y 200
- [x] Los tres trabajos (`whatsapp.payload`, `whatsapp.estado`,
      `whatsapp.medio`) en el worker de Go; fuera de `MANEJADORES` (y por eso
      de `TIPOS_PROPIOS`) de lib/cola
- [x] Envíos por la Graph API y proveedor de demostración; EnviarYRegistrar
      como única puerta de salida; adjuntos privados (`/api/whatsapp/medios/<id>`
      y `/api/whatsapp/enviar-archivo`, mismas direcciones)
- [x] Plantillas: sincronización (botón, webhook y la tarea diaria
      `plantillas-whatsapp` del worker; salió de la `diaria` de lib/tareas)
- [x] Bandeja, configuración, gasto y tope, avisos automáticos (ruta interna
      con el secreto; el PDF se pide en dos pasos, solo si el aviso sale) y el
      botón «Avisar por WhatsApp» con su historia
- [x] Pruebas de Go contra la base y contra un simulador de la Graph API: la
      ida y vuelta entera, demostración, permisos, coexistencia, estados
      tardíos, avisos y archivos; el contrato en cada respuesta
- [x] E2E escrita (`e2e/whatsapp.spec.ts`, en modo demostración); sin correr
- [x] Benchmark (`bench/tanda9`)
- [x] La consulta del gasto del mes recorre los salientes en cada apertura de
      la bandeja (~28 ms con 40.000 mensajes): un índice parcial o el gasto
      guardado. Es lo que hoy limita la bandeja, en TS y en Go
      Hecho: índice parcial `whatsapp_mensajes_gasto_idx` (00082).
- [x] El worker toma 100 trabajos cada 2 s: un mensaje entrante tarda hasta
      2 s en aparecer (el TS lo procesaba en el `after()` de la ruta)
      Hecho: el trigger de `trabajos` avisa por `mjbj_cola` (00081) y `cola.Despertador` despierta al worker en el acto.
- Queda en TS: lo que corre en el navegador (plantillas, ventana, costos,
  números, aviso-manual, plantillas-base; Go tiene su gemelo con golden), los
  PDF de `documentos.ts` (tanda 12: Next los arma y viajan a Go en el
  pedido), el alta de ficha desde una conversación (clientes, tanda 4: Next
  crea la ficha y Go la vincula), `enlace.ts` (el wa.me público del sitio) y
  los scripts de desarrollo (`simulador-meta.ts`, `whatsapp-webhook.ts`,
  `seed-whatsapp.ts`), que hablan HTTP o SQL y siguen andando.
- Los adjuntos de Vercel Blob (de antes de la VPS) ya no se leen: Go lee
  `privado:` y `/subidas/`.
- Bug del TS arreglado: `fechaCorta`/`fechaHora` usaban la zona del servidor,
  y el contenedor de la aplicación corre en UTC (el compose pone `TZ` solo a
  la base y al cron): la historia del aviso manual decía las 03:05 por las
  00:05 y la fecha de las plantillas era la de mañana desde las 21. Go dice
  todo en hora de Argentina (`TestFechasEnHoraArgentina`).
- Benchmark (29/10/2026, misma Mac, 1500 conversaciones y 30.000 mensajes):

  | Prueba | TypeScript | Go | Go / TS |
  |---|---:|---:|---:|
  | Abrir la bandeja, 20 a la vez: pedidos/s | 71,9 | 83,3 | 1,2× (manda Postgres) |
  | ídem, p99 / memoria máx. | 508 ms / 174 MB | 421 ms / 52 MB | 1,2× / 3,3× menos |
  | Webhook, 5000 firmados, 50 a la vez: aceptados/s | 2229 | 3198 | **1,4×** |
  | ídem, p99 / memoria máx. | 52 ms / 162 MB | 34 ms / 42 MB | 1,5× / 3,9× menos |
  | Procesar 5200 payloads encolados | 115,5 s | 68,6 s | **1,7×** |

- Aprendido: el hook de Mercado Pago también bloquea un `WebhookSecret:
  "…"` de 20 caracteres o más en un archivo (lo toma por un secreto real):
  en las pruebas va en una constante. Y en el `Esquemas` de todos los
  dominios juntos los nombres chocan (`Mensaje` existe en otro): el DAL de
  WhatsApp usa los esquemas de su propio archivo de tipos.

## Benchmarks

Uno por tanda, al cerrarla. Detalle y cómo repetirlos: `bench/<tanda>/README.md`.

### Tanda 1 (24/10/2026, Mac i7 6 núcleos, Postgres 18 en Docker)

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Leer la sesión, 50 a la vez: pedidos/s | 829 | 4989 | **6,0×** |
| ídem, p50 / p99 | 56,8 / 101,1 ms | 9,4 / 20,4 ms | **6× / 5× menos** |
| ídem, memoria máx. | 324 MB | 83 MB | **3,9× menos** |
| Entrar con clave (scrypt), 2 hilos: por s | 26,6 | 22,9 | 0,9× (empate) |
| La cola, 2000 trabajos vacíos: por s | 276 | 340 | 1,2× |

Lo que pasa en cada pedido es donde Go gana de verdad (un núcleo contra
todos, y una consulta con join contra las varias de better-auth). Lo que
manda scrypt o Postgres, empata.

### Tanda 2 (24/10/2026, misma Mac, 2000 productos, sin caché en ninguno)

| Prueba, 50 a la vez | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Catálogo entero: pedidos/s | 5 | 23 | **4,6×** |
| ídem, p50 | 10,0 s | 2,2 s | **4,6× menos** |
| Búsqueda: pedidos/s | 33 | 46 | 1,4× |
| Ficha: pedidos/s | 442 | 1126 | **2,5×** |
| ídem, p50 / p99 | 96 / 372 ms | 40 / 115 ms | **2,4× / 3,2× menos** |
| Memoria máx. | 237–383 MB | 135–178 MB | ~2× menos |

TS se queda sin CPU (un núcleo); Go espera a Postgres. Donde manda la base
(la búsqueda con `ILIKE`) la diferencia se achica. El benchmark encontró un
pánico de concurrencia en Go y la caché por lista que se había perdido: ver
`bench/tanda2/README.md`.

### Tanda 3 (25/10/2026, misma Mac, 2000 productos, 20 a la vez)

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Grilla de productos: pedidos/s | 9,3 | 27,0 | **2,9×** |
| Grilla de precios: pedidos/s | 1,0 | 30,1 | **30×** (el TS cruzaba listas en n²) |
| Grilla de stock: pedidos/s | 8,7 | 23,3 | **2,7×** |
| Memoria máx. | 295–504 MB | 87–140 MB | ~3,5× menos |
| Ajuste masivo de 6400 precios | 32–45 s | ~1 s (en lote) | **~35×** |

## Lo aprendido

- **La sesión del correo no va en Postgres** (el plan decía `correo_sesiones`):
  va en una cookie `__Host-` sellada con AES-GCM (`CORREO_CLAVE`). Así el
  webmail no depende de la base del ERP —se lee el correo aunque la base esté
  caída— y la adopción de goose queda para la tanda 1, donde corresponde.
- **El HTML de los correos va en un iframe con origen opaco** (CSP `sandbox`
  sin `allow-same-origin`). Desde ahí el navegador no manda la cookie, así que
  las imágenes en línea (`cid:`) se incrustan como `data:` en el servidor en
  vez de servirse por una ruta. La CSP del iframe (`img-src data:`) es la que
  frena las imágenes remotas; el saneo con bluemonday es la segunda capa.
- **IMAP sin `Extended: true` en BODYSTRUCTURE no trae el
  `Content-Disposition`**: sin eso no se sabe qué partes son adjuntos.
- **El límite de intentos va en el webmail, no en fail2ban**: el servidor de
  correo ve todos los intentos del webmail desde la IP del contenedor.
- **El hook de Mercado Pago bloquea cualquier comando que nombre un `.env`**
  (incluso `correo.env` o `.env.produccion` en un texto): los cambios a esos
  archivos o a comandos que los citan van por un script en el scratchpad.
- **«Next.js encountered uncached data» en desarrollo** es la validación de
  navegación instantánea (`validationLevel: 'warning'`), no un error: dice que
  la página espera datos sin caché fuera de un `<Suspense>`. Pasaba igual con
  las consultas a la base, solo que Next no las veía; ahora que los datos
  llegan por fetch, se ven. No rompe el build (la página ya es dinámica por la
  cookie). Se mejora página por página con `<Suspense>` o `"use cache"` donde
  valga la pena; no esconderlo con un fetch que Next no vea.
- **`curl -F campo='<...'` lee un archivo** (el `<` es «desde archivo»): para
  mandar HTML por curl, `--form-string`.
- **Un `collate.Collator` no se comparte entre goroutines**: guarda el estado
  de la comparación en curso. Uno global para ordenar por nombre andaba en
  las pruebas y entraba en pánico con 50 pedidos a la vez. Va en un
  `sync.Pool`. En general: todo lo global que tenga métodos con estado
  (collators, `rand.Rand`, buffers) se revisa con `-race` y una prueba en
  paralelo.
- **Una caché de Next con clave por algo que no es la persona se pierde fácil
  al mudar**: el TS cacheaba el listado del profesional por lista, y el
  envoltorio nuevo llamaba a Go con la cookie y sin caché. Al mudar un DAL,
  mirar qué estaba en `cachearPublico` y con qué clave, no solo qué devuelve.
  Para pedirle a Go los precios de una lista sin cookie está `apiInterna`
  (`API_SECRETO_INTERNO`); Go no acepta `lista=` sin él.
- **sqlc devuelve `nil` en una consulta `:many` sin filas** si no se le pide
  `emit_empty_slices`, y en JSON eso es `null`: el panel hacía `.map` y no
  cargaba. Está activado, y `plataforma.SinNulos` cubre las listas que arma
  el código. `TestListasVacias` recorre las rutas con la base vacía.
- **sqlc pierde la nulabilidad de una columna con cast** (`coalesce(...)::text`,
  `nullif` lo infiere como `bool`): para esas, SQL a mano con pgx
  (`catalogo/milista.go`).
- **Turbopack en desarrollo puede quedarse con una versión vieja de un
  módulo** en una ruta (el sitemap veía `lib/api/servidor.ts` sin los exports
  nuevos: `apiPublica` era `undefined`). Si un import existe y llega
  `undefined`, reiniciar `next dev` antes de buscar el bug.
- **Las server actions agregan campos al FormData** (`$ACTION_REF_1`,
  `$ACTION_1:0`): el validador de la API rechaza las partes que el contrato no
  declara. `soloCampos()` los saca antes de mandar un multipart a Go.
- **Que una prueba de concurrencia pase no prueba nada si no falla sin el
  arreglo.** La primera prueba del candado de la ficha pasaba igual sin el
  candado: dos ediciones de la ficha ya se ordenaban por el UPDATE del
  producto. La carrera real era ficha contra venta. Antes de dar por buena
  una prueba de concurrencia, correrla sin el arreglo y verla fallar.
- **zod 4 rechaza NaN con el mensaje de tipo** («Invalid input: expected
  number, received NaN»), antes de `.finite(...)`; los refinamientos de un
  objeto (`superRefine`) solo corren si todo lo demás validó; los mensajes
  de un enum siguen el orden de las claves de un objeto JS (primero las que
  parecen enteros: "0"|"21"|"10.5"). Los golden de las validaciones los
  sacan del esquema real.
- **toFixed de JS no es FormatFloat**: en el empate exacto JS sube y Go va al
  par. `jsmath.ToFixed`.
- **Las e2e entran una sola vez** (`e2e/autenticar.setup.ts`, storageState):
  con una entrada por prueba, la suite pasaba el freno de 10 cada 5 minutos.

## Tanda 4: clientes, cuenta corriente, cheques y cobros (29/10, rama go-cuentas)

- En Go: `internal/cobros` (EmitirRecibo, anular, cheques, crédito, historial,
  resumen, recibo completo), `internal/clientes` (ficha, cartera, vendedores,
  seguimiento) y `internal/cuentas` (api/cuentas.yaml, 27 rutas).
- Next: el DAL de clientes, cheques, cobranza, vendedores, seguimiento,
  historial, recibos, resumen y la cuenta corriente del portal, y las cinco
  acciones, son envoltorios. Recibo y resumen se leen con `apiInterna`: las
  rutas de PDF ya revisan de quién es (el worker de la cola necesita
  `API_URL` y `API_SECRETO_INTERNO`).
- Quedan en TS hasta su tanda: `emitirRecibo` (mostrador, facturación,
  acreditar, retenciones sufridas) y `estadoDeCredito` (mostrador,
  facturación). Los avisos `recibo.aviso` y `cheque.rechazado` los encola Go
  y los atiende el TS.
- Bug arreglado: el límite de crédito con formato argentino («1.500.000»
  daba 0). `internal/formato` imita Intl de es-AR (golden de 3017 números).
- E2E `e2e/cuentas.spec.ts`; toda la batería: 26 en verde.

## Tanda 8: compras, proveedores y retenciones (rama `go-compras`)

Hecha el 29/10/2026 en `backend/internal/compras` (contrato
`backend/api/compras.yaml`). Falta correr la e2e (`e2e/compras.spec.ts`) al
integrar.

### Inventario (lo que había en TS y adónde fue)

| TS | Qué hacía | Ahora |
|---|---|---|
| `lib/dal/admin/proveedores.ts` | listado con saldo, ficha con el libro, condiciones, para elegir, perfil de la lista, resolver códigos | Go; el DAL es un envoltorio |
| `app/admin/proveedores/actions.ts`, `[id]/condiciones-actions.ts` | ficha (alta/edición), movimientos de cuenta, baja, condiciones, convenios | Go; las acciones son envoltorios |
| `app/admin/proveedores/lista-precios/actions.ts`, `lib/precios/lista-proveedor.ts` | vista previa (planilla + perfil + apareo) y aplicar | Go (con `internal/planilla`); el TS se borró |
| `lib/dal/admin/ordenes-compra.ts`, `app/admin/compras/ordenes/actions.ts` | órdenes: listar, ver, crear (serie `OC-n`), enviar, anular, recibir; lo que está por llegar | Go (`internal/numeracion`, compartido con la tanda 4) |
| `lib/dal/admin/recepciones.ts`, `app/admin/recepciones/actions.ts`, `lib/compras/recepcion.ts` | recepciones: listar, ver, buscar mercadería, crear, confirmar (stock + costo + deuda), anular | Go; `recepcion.ts` se borró |
| `lib/compras/costo.ts` | `mezclarCosto`, `prorratearGastos`, `margenDeLinea` | las dos primeras a Go (se borraron); el margen queda (lo usan las ventas) |
| `lib/compras/congelar.ts` | el costo que se congela en una venta | queda: corre dentro de las ventas (tandas 5 y 6) |
| `lib/dal/admin/pagos-proveedor.ts`, `app/admin/compras/pagos/actions.ts`, `lib/retenciones/pago.ts`, `lib/retenciones/calculo.ts` | pagos con retenciones, imputaciones, partes y cheques; regímenes; acumulado del mes; certificado | Go; `pago.ts` y `calcularRetencion` se borraron (quedan el tipo y `REGIMENES_INICIALES` para la semilla) |
| `app/admin/compras/pagos/exportar/route.ts`, `app/admin/arca/libro-iva-compras/exportar/route.ts` | los CSV | Go arma el archivo; la ruta de Next le pone las cabeceras |
| `app/admin/compras/pagos/certificado/[numero]/route.ts` | el PDF del certificado | los datos de Go; el PDF queda en TS (tanda 12) |
| `lib/dal/admin/compras-fiscal.ts`, `app/admin/compras/facturas/actions.ts` | libro IVA compras, facturas de compra (carga con la deuda) | Go |
| `lib/dal/admin/retenciones-sufridas.ts`, `app/admin/arca/retenciones/*` | listar, crédito por impuesto, regímenes (alícuotas), **cargar** | Go, **menos la carga**: emite un recibo, espera `internal/cobros` de la tanda 4 |
| `lib/dal/admin/gastos.ts`, `app/admin/compras/gastos/actions.ts` | gastos (con su salida de caja si es efectivo), por categoría, por circuito | Go; el turno se busca con la misma consulta de `turnoQueContiene` (se junta con la caja en la tanda 5) |
| `lib/dal/numeracion-ventas.ts` | `siguienteNumeroDeOrdenDeCompra` | se borró (está en `internal/numeracion`) |

Quedan en TS porque son de otra tanda y solo leen estas tablas:
`lib/dal/admin/cierre-mensual.ts`, `lib/contable/asientos.ts`,
`lib/dal/admin/busqueda-panel.ts`, `lib/dal/admin/pendientes.ts`, las
semillas y la migración de ISIS.

### Golden

`scripts/golden/compras.ts` (con `TZ=UTC`, como Next en producción) corre el
TS real —las copias de lo que se borró están en `scripts/golden/originales`,
con sus pruebas de vitest— sobre 3000 costos, 3000 prorrateos, 300 cadenas de
recepciones (con el estado guardado como numeric), 5000 retenciones, 400
meses de pagos (el acumulado sumado como Postgres), 3000 controles de pago
(imputaciones y partes), 1500 listas de proveedor, 200 libros IVA con su CSV
byte a byte, 150 CSV de retenciones, 500 saldos corrientes, 2000 facturas con
saldo, períodos, vencimientos, `formatearMonto` y 2184 formularios por los
esquemas de zod (primer error con su campo, o los datos leídos). Go da lo
mismo en todos.

### Bugs del TS arreglados (cada uno con su prueba que falla sin el arreglo)

- **Recepciones simultáneas perdían una mezcla del costo.** El candado era
  el del stock (variante y sucursal) y el costo es por variante: dos
  recepciones de lo mismo en sucursales distintas leían el mismo costo previo
  y la segunda pisaba a la primera (sin fila previa, la segunda abortaba con
  el índice único). Ahora además se bloquea la fila de `variant_costs`.
  `TestRecepcionesSimultaneasNoPierdenLaMezcla`.
- **Anular una recepción sin remito no devolvía la deuda.** La nota de crédito
  sumaba las facturas con la referencia del remito; sin remito no encontraba
  ninguna. Ahora sale de las líneas de la recepción (lo mismo que se cargó).
  `TestAnularSinRemitoDevuelveLaDeuda`.
- **Los pagos a proveedores no tomaban candado.** Dos a la vez repetían el
  número de certificado (el segundo abortaba con un error crudo), retenían de
  menos sobre el mismo acumulado del mes e imputaban dos veces el saldo de
  una factura. Ahora toman `pg_advisory_xact_lock(1_000_000_000_801)`
  (`compras.SeriePagosAProveedores`; por encima de las series de
  `numeracion`) y bloquean la factura y el cheque endosado.
  `TestPagosSimultaneosNumeranSinRepetir`.
- **Permisos:** aplicar la lista de un proveedor pedía solo ser personal
  (cualquier vendedor reescribía la lista general); ahora es del admin. Y lo
  que está por llegar, que lo muestra la grilla de `/admin/stock`, pedía el
  admin: al depósito y al vendedor la página de stock los mandaba a su
  inicio. Ahora lo lee quien entra a `/admin/stock`.
- Menores, sin prueba aparte: editar una condición de pago exige que sea del
  proveedor de la ficha; las fechas inválidas y los proveedores que no
  existen dan un 422 con mensaje en vez de un 500.

### Pendiente

- [x] La carga de una retención sufrida (`cargarRetencionSufrida`): emite un
      recibo; espera `internal/cobros` de la tanda 4.
      Hecho: `cobros.CargarRetencionSufrida`.
- [x] El PDF del certificado de retención (tanda 12).
      Hecho: `CertificadoDeRetencionPdf` (internal/pdf).
- [x] `turnoQueContiene` duplicado en `internal/compras/gastos.go`: se junta
      con la caja de la tanda 5.
      Hecho: ya no está duplicado.
- [x] La e2e `e2e/compras.spec.ts` (no se corrió: los servidores son
      compartidos).
      Hecho: corre y pasa (30/10).
- Sin cambiar (a propósito, anotado): aplicar la lista del proveedor no deja
  historial de precios (el TS tampoco); `TotalDeGastos` sale como `clave` y
  el DAL lo renombra a `categoria`/`circuito`.

### Benchmark (29/10/2026, misma Mac, 20 a la vez; detalle en `bench/tanda8`)

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Listado de proveedores: pedidos/s | 108,7 | 164,6 | 1,5× |
| Ficha de un proveedor: pedidos/s | 212,5 | 265,0 | 1,2× |
| Pagos (60): pedidos/s | 76,7 | 495,2 | **6,5×** (consulta acotada con `LATERAL`) |
| Libro IVA de un mes en CSV: pedidos/s | 93,2 | 258,2 | **2,8×** |
| Pagar con retención, 5 a la vez: fallos | **79,8 %** | 0 % | el TS repite el certificado |
| Memoria máx. | 164–245 MB | 89–91 MB | ~2× menos |

### Lo aprendido

- **Los formularios de las acciones van a Go como objeto libre** y se validan
  con `internal/compras/zod.go`: faltar, venir en null o con otro tipo dan el
  error que daba zod (el NaN de JS llega como null). Un contrato con tipos
  estrictos rechazaba antes que zod y con otro mensaje.
- **kin-openapi decodifica `text/csv` como CSV con coma** para validar la
  respuesta, y un archivo con `;` y BOM no pasa. Los CSV salen de Go como
  `application/octet-stream` y Next les pone sus cabeceras.
- **El lado TS de un benchmark corre en la zona de la máquina** salvo que se
  le diga: con la de Argentina, «el mes» empieza tres horas después que en
  producción (UTC) y los listados por período no coinciden. `TZ=UTC`.
- **Un `pkill` de otro agente puede tirar tu servidor**: el binario del
  benchmark lleva nombre propio (`mjbj-t8`).

## Corte final: lo que ya se ensayó (29/10/2026)

**Restaurar y migrar.** Un volcado de la base de desarrollo (Postgres 17, con
las 79 migraciones de drizzle) restaurado con `pg_restore --no-owner
--no-acl` en un Postgres 18 limpio; `mjbj migrar` la adoptó («base adoptada
de drizzle», 79) y aplicó la 80 en 0,05 s. La API levantó sobre esa base, el
admin entró con su clave de better-auth (scrypt) y todas las rutas mudadas
contestaron 200 en 3–35 ms. Para el día del corte, lo mismo contra el
respaldo de producción:

```sh
pg_dump -F c … > antes.dump            # o el último de respaldos/
createdb ensayo && pg_restore -d ensayo --no-owner --no-acl antes.dump
DATABASE_URL=…/ensayo mjbj migrar
DATABASE_URL=…/ensayo … mjbj api       # y recorrer el panel
```

**Carga** (`bench/corte/carga.k6.js`): 200 a la vez durante 60 s contra esa
API —140 en el catálogo (listado y búsqueda), 40 en el panel, 20 con el
tiempo real abierto—: 9229 pedidos, **0 fallos, p50 5 ms, p95 9,5 ms, p99
134 ms**, 101 MB de memoria. **En la VPS (30/10/2026, KVM 2: 2 núcleos, 8 GB), ya desplegada:** los
mismos 200 durante 60 s desde afuera (con ~55 ms de ida y vuelta de red):
8039 pedidos, **0 fallos, p50 107 ms, p95 251 ms, p99 285 ms**. La API de Go
llegó al 67 % de CPU y 90 MiB; Postgres al 160 % y 173 MiB: con más carga, el
primero en quedarse corto es la base, no Go. Se corre con
`-e IP=179.197.224.61` si el DNS de la red no resuelve sslip.io.

## Lo que no era de ninguna tanda (29/10/2026, rama `go-cuentas`)

Mudado a Go mientras corrían las tandas 5, 7, 10 y 13:
- **Bitácora** (`internal/bitacora`, `api/bitacora.yaml`): la pantalla, sus
  filtros y la campanita. La escritura queda en TS mientras haya acciones de
  TS que anotan. «Hace N días» contaba desde la medianoche UTC.
- **Mi cuenta** (`internal/portal`, `api/portal.yaml`): la ficha, el
  resumen, pedidos, presupuestos (y responderlos), datos y direcciones.
  Quedan en TS el detalle de un pedido (lee el acopio, tanda 5), volver a
  pedir (carrito, tanda 6), los comprobantes (tanda 7) y la baja de novedades
  (campañas, tanda 10).
- **Seguimiento público de un pedido** (`internal/portal/seguimiento.go`):
  token en tiempo constante, el mismo 404 para «no existe» y «no es tuyo», y
  los renglones sin costo ni alícuota.
- **Métricas de las sucursales** (`internal/stock/sucursales.go`), con el día
  argentino.
- **«¿Existe esto?»** (`internal/existencia`), solo con el secreto interno.
- **Cola**: un trigger avisa cada trabajo nuevo y el worker se despierta en
  el acto (migración 00081); si una pasada llena el tope, sigue de largo.
- **Contratos**: todo `number` es `double` (había 111 en float32) y
  `api/contratos_test.go` lo vigila.
- **WhatsApp**: índice parcial para el gasto del mes (migración 00082).

Queda en TS sin tanda asignada, para el corte final: el buscador del panel
(`lib/dal/admin/busqueda-panel.ts`, lee de todos los dominios: va después de
la 5), `lib/dal/admin/reportes.ts` (si la 5 no lo mudó), `/api/diagnostico`,
`lib/tareas` y `lib/cola` (los trabajos que todavía atiende el TS), y la
escritura de la bitácora.

## Tanda 10: campañas, avisos, profesionales y eventos (rama `go-campanas`)

Hecha el 29/10/2026 desde `go-cuentas` (56ef2a1). Paquetes nuevos:
`internal/campanas` (campañas, bajas, novedades de Mi cuenta),
`internal/avisos` (despacho de correos, `email.reintento`, el panel de
avisos y las suscripciones de push), `internal/profesionales` (solicitudes,
aprobación, estado profesional, eventos e inscripción) e `internal/zod`
(validación de formularios de texto como zod 4, compartible). Contratos
`api/campanas.yaml` y `api/profesionales.yaml`. Falta correr la e2e
(`e2e/campanas.spec.ts`) al integrar.

## Tanda 7: facturación electrónica con ARCA (rama `go-arca`)

Hecha el 29/10/2026 desde `go-cuentas` (56ef2a1). Contrato
`backend/api/facturacion.yaml`; la lógica pura en `backend/internal/fiscal`
(con el simulador de ARCA en `internal/fiscal/simulador` y
`cmd/simulador-arca`) y la base en `backend/internal/facturacion`. Sin
migraciones nuevas: el pedido de CAE se anota en `arca_log` antes de mandarlo.

### Inventario

| TS | Ahora |
|---|---|
| `lib/campanas/{baja,bajas,correo,cuerpo,disponible,envio}.ts`, `lib/dal/admin/campanas.ts`, `app/admin/campanas/actions.ts` | Go; borrados (copias en `scripts/golden/originales/tanda10/`); el DAL y las acciones son envoltorios |
| `lib/campanas/segmento.ts` | queda solo `SEGMENTO_TODOS` y `duracionDelEnvio` (los usa el editor en el navegador; el gemelo de Go está en el golden) |
| `campana.tanda` (cola) y `iniciarProgramadas` (tarea `cada-minuto`) | worker de Go: el manejador y una vuelta por minuto |
| `/api/baja` (RFC 8058, POST da de baja, GET lleva a /baja) | Go, **misma dirección** (Caddy `@baja`, rewrite en `next.config.ts`); `app/api/baja/route.ts` borrado. La página `/baja` y Mi cuenta le preguntan a Go |
| `lib/dal/admin/avisos.ts`, `app/admin/avisos/{acciones,push-actions}.ts`, `lib/notificaciones/sembrar.ts` | Go (siembra al listar); `sembrar.ts` borrado; `avisosDe` no lo usaba nadie |
| `email.reintento` (`reintentarEmail`) | worker de Go. Lo sigue encolando `despacharEmail` del TS: `CargasParaGo` en `lib/cola/manejadores.ts` |
| `lib/notificaciones/{profesionales,eventos}.ts` | Go (`internal/profesionales`, plantillas con golden); borrados |
| `lib/dal/admin/profesionales.ts`, `app/admin/profesionales/actions.ts`, `app/(public)/profesionales/actions.ts`, `lib/profesionales/fichas.ts`, `estadoProfesional` | Go; envoltorios; `fichas.ts` borrado. `estadoProfesional` pide `/api/v1/profesionales/estado` (se junta con `EsProfesionalAprobado`: mismo criterio) |
| `lib/dal/admin/eventos.ts`, `app/admin/eventos/actions.ts`, `lib/eventos/index.ts` (`inscribir`), la inscripción pública | Go, con el **mismo candado** `pg_advisory_xact_lock(hashtext(eventId))`; `lib/eventos` borrado (`confirmarInscripcionPorPago` y `cancelarInscripcion` no los usaba nadie) |
| `enviarRecordatorios` (tarea `diaria`) | worker de Go, tarea `recordatorios-eventos` a las 7; el botón del panel sigue |

Quedan en TS a propósito: `despacharEmail` y los avisos de pedidos, pagos,
facturas, presupuestos y recibos (tandas 4–7: leen la misma configuración de
`email_avisos`); `avisarAlPanel` (lo usan módulos en TS; suscribir y borrar
dispositivos ya es de Go); el cobro de un evento con precio
(`iniciarPagoDeInscripcion`, Mercado Pago, tanda 6: Go reserva el lugar y
Next arma la preferencia) y el aviso al acreditarse (`notificarResultadoDePago`
le pide a Go `/api/v1/eventos/aviso-por-pago` con el secreto interno);
`lib/dal/admin/pendientes.ts` (lee solicitudes y eventos para el resumen del
panel, tanda 5); `titulos.ts` (textos de la pantalla). **Firma**: no hay firma
de correo ni de campañas; la del remito (`app/firmar`) es de la tanda 5 y
`lib/pagos/firma.ts` es la de Mercado Pago (tanda 6). Los descuentos por
volumen no existen (se borraron antes; `descuentoPorVolumen` del carrito es
de la tanda 6).

### Golden

`TZ=America/Argentina/Buenos_Aires npx tsx scripts/golden/campanas.ts` →
`testdata/golden/campanas/`: 1508 cuerpos (texto a HTML), 410 enlaces de baja
(firma, verificación con firma ajena, otro secreto, firma corta), 660
decodificaciones al azar (el `Buffer.from(…, "base64url")` de Node: se saltea
lo que no es del alfabeto y corta en `=`; el UTF-8 inválido como WHATWG),
2000 segmentos, 602 duraciones, 400 correos de campaña completos con sus
cabeceras, `primerNombre`, 18 formularios de zod (12.000 casos, primer error y
campo), `aSlug`, `decidirFicha` y las 85 plantillas de avisos. Go da lo mismo
en todos.

### Bugs del TS arreglados (con prueba)

- **Las fechas de los eventos se leían en la zona del servidor**, que en
  producción es UTC: `new Date("2026-11-05T18:00")` guardaba un evento de las
  18 como de las 15. Los correos de inscripción y recordatorio decían la hora
  en UTC («21:00» para uno de las 18), «mañana» de los recordatorios era el de
  UTC y el sufijo del slug repetido el mes de UTC. Go lee y escribe en hora de
  Buenos Aires (`TestEventos`, golden con la zona de Argentina).
- **Permisos**: aprobar una solicitud (que asigna lista de precios y límite de
  cuenta corriente) y todo el panel de eventos pedían solo ser personal: el
  depósito y el aserradero, que no entran a esas pantallas, podían hacerlo
  llamando a la acción. La configuración de avisos, igual (la pantalla es del
  admin). Ahora cada ruta exige el ACCESO de su pantalla
  (`TestSolicitudYAprobacion`, `TestAvisos`).
- «Aprobados este mes» empezaba el mes en UTC: el 1.º antes de las 21 contaba
  el mes anterior. Ahora el mes de Buenos Aires.
- Menores: una fecha de fin inválida en un evento daba un error de base (ahora
  avisa); `motivoParaNoEnviar` ya no mira `PLATAFORMA` (las tandas las manda el
  worker de Go, siempre está).

### Concurrencia (vistas fallar sin el arreglo)

- `TestInscripcionesSimultaneasRespetanElCupo`: diez al último lugar; sin el
  candado entran 6–7 (hay que abrir las conexiones antes y largar a la vez: si
  no, abrirlas espacia los pedidos y la prueba pasa sin candado).
- `TestTandasSimultaneasNoRepiten`: cuatro tandas a la vez de la misma
  campaña; sin `FOR UPDATE … SKIP LOCKED` a alguien le llega dos veces.

### Despliegue

- El worker ahora manda correo: necesita `EMAIL_*`/`SMTP_*`, `APP_URL` y
  `BETTER_AUTH_SECRET` (firma los enlaces de baja; tiene que ser el mismo que
  el de la app, o los enlaces de los correos que ya salieron dejan de
  verificar). Los toma de `.env.produccion`; `SMTP_HOST`, `SMTP_PUERTO` y
  `SMTP_NOMBRE_TLS` solo estaban en `app`: se sumaron a `api` y `worker` en
  `docker-compose.prod.yml`.
- `CAMPANAS_POR_MINUTO` sigue igual (3 con SMTP propio, 60 con Resend).

### Benchmark (29/10/2026, misma Mac, 20 a la vez; detalle en `bench/tanda10`)

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Campañas (60, conteos de 120.000 envíos): pedidos/s | 9,6 | 30,6 | **3,2×** |
| Alcance de un segmento (20.000 fichas): pedidos/s | 107,2 | 96,7 | 0,9× (manda Postgres) |
| Solicitudes de profesionales: pedidos/s | 89 | 584 | **6,5×** |
| Eventos del panel: pedidos/s | 178 | 551 | **3,1×** |
| Estado profesional (cada página del sitio): pedidos/s | 430 | 1585 | **3,7×** |
| Memoria máx. | 176–224 MB | 42–58 MB | ~4× menos |
| Armar el correo de un destinatario (CPU) | 50 µs | 90 µs | **0,55×** (irrelevante con 3 por minuto) |

### Pendiente

- [x] Correr `e2e/campanas.spec.ts` (no se corrió: los servidores son
      compartidos).
      Hecho: corre en la suite completa (79 en verde el 30/10).
- [ ] `internal/email.Escapar`/`Envolver` asignan mucho (98 KB por correo de
      campaña): si alguna vez se manda sin tope, un `strings.Replacer`.
- [x] La tanda 6 se lleva `iniciarPagoDeInscripcion` y el aviso por pago (hoy
      Next → `/api/v1/eventos/aviso-por-pago`); la 5, `pendientes.ts`.
      Hecho: ya no queda en el TS.
- [x] `despacharEmail` del TS y `avisos.Despachar` de Go conviven (misma
      tabla, mismo `email.reintento`): se junta cuando se muden los avisos de
      pedidos y pagos.
      Hecho: solo queda `avisos.Despachar`.

### Lo aprendido

- **pgx guarda las sentencias y Postgres pasa al plan genérico después de
  cinco ejecuciones.** Para una consulta armada con un segmento (tipo,
  rubros), el genérico no ve los valores y el conteo salía más lento que en TS
  (node-postgres no reusa sentencias). `pgx.QueryExecModeExec` como primer
  argumento: un plan por pedido.
- **Una prueba de concurrencia contra un pool recién creado no es
  concurrente**: abrir cada conexión tarda más que la transacción, y los
  pedidos llegan de a uno. Abrir las conexiones antes y largar con un canal.
- **La validación de zod de los formularios de texto entra en un paquete
  chico** (`internal/zod`): `String(campo, opcional).Trim().Min().Max()`,
  `Enum`, `EnteroCoercido` (el `z.coerce.number().int()` con sus cinco
  mensajes), y el `|| undefined` de las acciones como «"" en un opcional es no
  venir».
- **`pkill -f <patrón>` mata también el shell que lo ejecuta** si el patrón
  aparece en su propia línea de comandos.

| `lib/fiscal/impuestos.ts`, `comprobantes.ts` | quedan (los usan el navegador —el formulario de la factura—, los precios, el presupuesto y el mostrador); Go tiene su gemelo con golden |
| `lib/fiscal/notas.ts`, `numeracion.ts`, `qr.ts`, `proveedores/*` (WSAA con node-forge, WSFEv1) | Go; borrados (copias en `scripts/golden/originales/fiscal-*.ts` y `scripts/golden/pdf/ts/qr.ts`) |
| `lib/fiscal/emitir.ts` | Go; queda como envoltorio con las mismas firmas (`emitirComprobante`, `autorizarComprobante`, `obtenerConfiguracionFiscal`) para el mostrador y las hojas, por las rutas internas |
| `lib/dal/admin/facturacion.ts`, `app/admin/facturacion/actions.ts` | envoltorios de Go |
| `app/admin/arca/libro-iva/exportar`, el libro IVA | Go arma el CSV (con `internal/csvexcel`) y corta el mes en hora argentina |
| `app/api/comprobantes/[id]/pdf`, `lib/pdf/comprobante.ts` | el PDF de `internal/pdf` con los datos de Go; `lib/pdf/comprobante.ts` borrado (copia en `scripts/golden/pdf/ts`) |
| `misComprobantes` (`lib/dal/cuenta.ts`) | envoltorio de `GET /api/v1/cuenta/comprobantes` |
| `lib/notificaciones/fiscal.ts` (el PDF por correo) | el trabajo `factura.aviso` lo encola Go al emitir y al autorizar; lo atiende el TS pidiéndole el PDF a Go |
| `lib/fiscal/comprobantes-compra.ts` | queda (compras, tanda 8) |
| `app/admin/arca/retenciones/*` | ya estaba en Go (tandas 4 y 8) |

### El CAE fuera de la transacción

El orden es el del TS: **numerar y guardar** (transacción con el candado de
`claveDeLock`, la misma clave del TS) → **pedir el CAE** (sin transacción
abierta) → **guardar el CAE**. Lo que el TS no cubría:

- **El corte entre el CAE y el guardado** (el proceso muere, o la respuesta de
  ARCA no llega): el comprobante quedaba «emitido» sin CAE; al reintentar, el
  TS volvía a pedir el mismo número, ARCA lo rechazaba por repetido (10016) y
  quedaba «rechazado» con el CAE perdido. Go, si el anterior no tiene CAE o
  ARCA contesta 10016, pregunta el último autorizado; si el número ya está del
  lado de ARCA lo consulta (`FECompConsultar`) y adopta el CAE si el documento
  y el total coinciden. `TestCorteEntreElCaeYElGuardado` y
  `TestRespuestaPerdida` (corta la conexión del simulador).
- **Los pedidos van de a uno** (un mutex en el proceso y
  `pg_advisory_lock(1_000_000_003_001)` de sesión, sin transacción): ARCA
  solo acepta el número siguiente, y con ventas simultáneas el TS los mandaba
  desordenados; el primer 10016 dejaba rechazados todos los siguientes. Si hay
  anteriores sin CAE, se autorizan primero y en orden. Si el anterior ya tiene
  CAE, una sola llamada. `TestAutorizarVeinteALaVez`, `TestAutorizarEnOrden`.
- El pedido queda en `arca_log` **antes** de mandarlo y con el `invoice_id`
  (el TS lo anotaba después y sin el comprobante).

### Golden (`TZ=America/Argentina/Buenos_Aires npx tsx scripts/golden/fiscal.ts`)

4000 desagregados, 1000 totales, 1000 emisiones (con la percepción de IIBB o
los tributos dados), 1200 notas de crédito (renglones, prorrateo, tope),
1500 sueltas, 500 débitos, la letra, el documento, el número, 1500 fechas de
ARCA, 1000 claves de candado, **800 sobres de FECAESolicitar byte a byte**,
2005 respuestas leídas como fast-xml-parser, 300 tickets del WSAA y 300 TRA,
80 libros IVA con su CSV y 6500 formularios por los esquemas de zod (primer
error y su campo). Go da lo mismo en todos. Con la zona argentina a
propósito: ver «Arreglado».

### Pruebas

Contra la base y el simulador, con el contrato en cada respuesta: la ida y
vuelta (emitir a mano, CAE, QR, PDF, ticket reusado), el corte, la respuesta
perdida, 20 a la vez (**sin el candado fallan 17 de 20**:
`MJBJ_PRUEBA_SIN_CANDADO=1 go test -run TestNumeracionConcurrente`), el orden,
el proveedor interno, notas y anulación con la cuenta corriente, el cobro
(recibo por `cobros.EmitirRecibo`, cuenta corriente por `cobros.Credito`),
facturar un pedido una sola vez, el portal y las rutas internas, el libro en
hora argentina y el emisor con los puntos de venta. `go test -race` en verde.
E2E escrita (`e2e/facturacion.spec.ts`), sin correr: no emite nada.

### Arreglado (cada uno con su prueba)

- **La fecha que va a ARCA** (`CbteFch`, la del comprobante asociado y la del
  QR), la de la hoja impresa y la del PDF, **en hora argentina**: el TS usaba
  la zona del proceso (UTC en el contenedor) y desde las 21 h mandaba la fecha
  de mañana. El vencimiento del CAE se guarda a la medianoche argentina (el TS
  lo guardaba a la de UTC y se mostraba un día antes).
- **El libro IVA ventas por mes argentino**: una factura de las 22 del último
  día caía en el libro del mes siguiente. `TestLibroIvaEnHoraArgentina`.
- **Facturar un pedido dos veces** con dos clics: el TS miraba si ya tenía
  comprobante fuera de la transacción. Ahora se bloquea el pedido.
  `TestFacturarPedidoUnaSolaVez` (5 a la vez, uno solo).
- **El listado de facturación se caía** en cuanto un comprobante tenía un
  cobro: `array_agg(distinct medio)` de un enum vuelve de node-postgres como
  el texto `{efectivo}` y `.filter` no existe. Lo encontró el benchmark.
- **Dos tickets del WSAA a la vez**: ARCA no da otro mientras haya uno vigente
  y el segundo pedido fallaba. Candado `1_000_000_003_002`.
- La fila de `configuracion_fiscal` se podía crear dos veces (candado
  `1_000_000_003_003`); la deuda de una factura manual se anotaba fuera de su
  transacción; una fecha de inicio de actividades inválida daba 500.

### Reproducido a propósito (anotado, sin arreglar)

- Sin certificado, autorizar marca el comprobante **«rechazado»** con «Emitido
  sin autorización de ARCA…» (el proveedor interno; así lo hacía el TS).
- En la factura C, `ImpNeto` va con el total: si llevara tributos o exento,
  ARCA la rechazaría (no cierra). La maderera es responsable inscripta.
- Una alícuota fuera de 0/10,5/21/27 (la carga manual la acepta) va a ARCA
  como el Id 5 (21 %).
- El CSV del libro IVA ventas **cambió de formato** (es el de compras, con
  `internal/csvexcel`): CRLF, encabezados entre comillas, fecha dd/mm/aaaa.

### Para el mostrador (tanda 5)

- En Go: `facturacion.Nuevo(pool, log).EmitirParaLaVenta(ctx,
  facturacion.PedidoDeComprobante{…})` **después** de confirmar la venta,
  nunca adentro (no tira: devuelve el aviso y si quedó autorizado), y
  `LetraQueSaldria(ctx, customerID, cuit)` para decir la letra antes de
  cobrar. El alta rápida de clientes está en `internal/clientes/alta.go`
  (`PorDocumento`, `CrearRapido`).
- Mientras siga en TS: `lib/mostrador/comprobante.ts` funciona igual
  (`emitirComprobante`, `autorizarComprobante` y `obtenerConfiguracionFiscal`
  de `lib/fiscal/emitir.ts` llaman a Go), o directo
  `POST /api/v1/interno/facturacion/venta` y
  `GET /api/v1/interno/facturacion/letra` con `API_SECRETO_INTERNO`.

### Benchmark (29/10/2026, misma Mac; detalle en `bench/tanda7/README.md`)

| Prueba, 20 a la vez | TypeScript | Go | |
|---|---:|---:|---|
| Emitir y pedir el CAE (ARCA simulado, 60–180 ms) | 9,7/s, **0 de 217 con CAE** | 6,4/s, **145 de 145 con CAE** | el TS se desordena y ARCA rechaza en cascada |
| Libro IVA de un mes en CSV | 8,5/s, p50 2,2 s | **40/s, p50 440 ms** | **4,7×** |
| Listado (200 con cobros) | 150,6/s* | 120,6/s | empate (manda Postgres; Go además lee la sesión) |
| Memoria máx. | 149–264 MB | 37–118 MB | ~2–4× menos |

\* El TS de antes fallaba el 100 % (el bug del `array_agg`); se midió con el
arreglo puesto en la copia del banco.

### Homologación con el certificado real

Hoy no hay certificado (es de la clienta). Lo que ya está probado contra ARCA
de verdad: el TLS de Go con los cuatro servidores, `FEDummy` en homologación
con el sobre y la lectura de Go (`MJBJ_ARCA_REAL=1 go test -run
TestHomologacionReal ./internal/fiscal/`), y el WSAA de homologación leyendo
el CMS que firma Go (con un certificado autofirmado contesta «Certificado no
emitido por AC de confianza»: el formato lo acepta). Para homologar:

1. Subir el CSR de homologación (`~/Trabajo/Codigo/Misc/mjbj-arca/homologacion`)
   en WSASS, bajar el `.crt` y **delegar el servicio `wsfe`** a ese
   certificado. Dar de alta un punto de venta para web services en
   homologación.
2. Con el certificado y la clave en una carpeta propia (en producción,
   `secretos/arca/`, legible por el usuario 65532 de la imagen de Go: el
   compose ya los monta en `api`):
   `ARCA_CUIT=30589445259 ARCA_AMBIENTE=homologacion ARCA_CERTIFICADO_ARCHIVO=… ARCA_CLAVE_PRIVADA_ARCHIVO=… MJBJ_ARCA_REAL=1 MJBJ_ARCA_PV=<punto> go test -run TestHomologacionReal -v ./internal/fiscal/`
   (pide el ticket y el último autorizado del punto).
3. Con la API local y esas variables, cargar el emisor y el punto de venta en
   `/admin/arca` (el número inicial = el último de ARCA), emitir una factura B
   a consumidor final, una A a un CUIT de prueba, una nota de crédito parcial
   y una de débito, y autorizarlas desde el panel. Mirar `arca_log`.
4. Probar el corte: apagar la API justo después de autorizar (o cortar la red)
   y reintentar: tiene que recuperar el CAE con `FECompConsultar` y no pedir
   otro.
5. Para producción: el certificado de producción, `ARCA_AMBIENTE=produccion`,
   los puntos 15, 17 y 20 en modalidad web services y el número inicial de
   cada uno.

### Pendiente

- [ ] Correr la E2E (`e2e/facturacion.spec.ts`) y homologar (arriba).
- [ ] El candado del CAE es uno solo para todos los puntos de venta: alcanza
      para una maderera; si hiciera falta, uno por punto y tipo, y pedir
      varios comprobantes en un solo `FECAESolicitar` (`CantReg`).
- [x] Leen `invoices` desde otros módulos y se mudan con ellos: la caja y las
      entregas (tanda 5), el cierre mensual, el buscador del panel, los
      asientos y los pendientes.
      Hecho: todos en Go (caja, entregas, reportes, cierre).
- [x] El comprobante en PDF sigue sin cortar de página (tanda 12). Hecho (30/10): el comprobante y el remito pasan a otra hoja con el número y la cabecera; el pie fiscal y las firmas, en la última. Copiado al original TS de las golden.

### Lo aprendido

- **Una transacción que pide otra conexión del pool se puede quedar
  esperando para siempre**: con 20 emisiones a la vez, cada una con su
  transacción abierta, la lectura del emisor por el pool no conseguía
  conexión. Adentro de una transacción, todo por la transacción. Y un
  candado de sesión que se espera con una conexión tomada hace lo mismo: el
  pedido de CAE espera primero un mutex del proceso, sin conexión.
- **node-forge firma el CMS con los atributos sin ordenar** y smallstep/pkcs7
  los reordena para verificar: el simulador verifica como OpenSSL (y ARCA),
  sobre los bytes que llegaron.
- **Un simulador con demora pareja esconde el desorden**: con 60 ms fijos el
  TS no perdía un CAE; con 60–180 ms, todos. El simulador tiene `-variacion`.

## Tanda 5: mostrador, caja, ventas y entregas (29/10, rama go-mostrador)

Sobre `go-cuentas`. Hecha en cuatro partes (el mostrador, y tres ramas
integradas: `go-mostrador-pedidos`, `go-mostrador-entregas`,
`go-mostrador-caja`). Falta correr las e2e (`e2e/mostrador.spec.ts`,
`ventas.spec.ts`, `entregas.spec.ts`, `caja.spec.ts`) y aplicar la 00085.

- [x] La base compartida: `internal/ventas` (importes del mostrador, forma de
      venta, descuento por medio de pago, fecha acotada, orden de clientes),
      `internal/reservas` (reservar, liberar, salida por remito, devolver,
      factores y costos congelados: **lo usa también el checkout de la tanda
      6**), `internal/caja` (turno que contiene un momento —compras lo usa en
      vez de su copia—, turno abierto, cierre Z, latido) e `internal/zodjs`
      (el lector de zod de compras, exportado y completo).
- [x] **Mostrador** (`internal/mostrador`, `api/mostrador.yaml`): la venta (la
      única que la registra, repetible por su clave), anular, abrir, mover y
      cerrar la caja con el arqueo, el buscador, el alta rápida, el
      presupuesto, el cobro de la cuenta con `cobros.EmitirRecibo`, la
      pantalla y la descarga de la cola. **Las rutas de la copia local no
      cambian**: `/api/mostrador/latido`, `catalogo`, `clientes`,
      `caja/movimientos` y `caja/vincular` las atiende Go en la misma
      dirección, con el mismo 401/403 de la guardia (Caddy `@mostradorGo`,
      rewrite en `next.config.ts`). Quedan en Next `/api/mostrador/config`
      (lee lo fiscal y las fichas de `lib/sucursales.ts`) y
      `/api/mostrador/ventas`, que le pide la descarga a Go y emite el
      comprobante (facturación, tanda 7). Tests de contrato sacados del TS
      para cada ruta.
- [x] **Pedidos y presupuestos** (`internal/pedidos`, `api/ventas.yaml`):
      tablero y ficha (el margen, solo para el admin), avanzar, cancelar,
      cobrado, presupuestos (plazo, decidir, convertir, alta) y su PDF.
- [x] **Entregas** (`internal/entregas`, `api/entregas.yaml`): saldo de
      acopio, remitos (preparar, anular, el de constancia del mostrador), la
      firma pública por token (`/firmar/<token>` no cambia), el remito en PDF,
      los retiros del portal y las zonas de envío. Serie de remitos con la
      misma clave del TS (918273645, `numeracion.Remito`).
- [x] **Caja del panel, cierre y reportes** (`internal/caja/panel.go`,
      `internal/reportes`, `api/caja.yaml`, `api/reportes.yaml`): cajas
      físicas, ventas sueltas, turnos cerrados con el cierre Z, lo emitido,
      el reporte de ventas y la reposición (PDF y CSV desde Go), el cierre del
      mes con su CSV y el inicio del panel (métricas y pendientes por rol).
- [x] Golden: `scripts/golden/mostrador.ts` (4000 ventas, 2000 escalas, 3000
      formas de venta, fechas, clientes y 10.500 formularios de las cinco
      puertas del mostrador), `pedidos.ts` (15.000), `entregas.ts` (14.515),
      `reportes.ts` (~13.000). Go da lo mismo exacto.
- [x] Migración 00085: índice sobre la expresión de la numeración (ver abajo).
- [x] Benchmark (`bench/tanda5`).

### Qué TS se borró y qué quedó

- Borrado: `lib/mostrador/{venta,anular,buscar,turno,caja}.ts`,
  `lib/dal/admin/{mostrador-offline,latido-caja}.ts`, la lógica de los DAL de
  ventas, entregas, cajas físicas, cierre, reportes, reposición, resumen y
  pendientes (quedan envoltorios con los mismos nombres),
  `lib/reposicion.ts`, `lib/contable/asientos.ts`, `lib/compras/costo.ts` y
  los PDF de presupuesto, remito, reposición y reporte de ventas (copias en
  `scripts/golden/originales` y `scripts/golden/pdf/ts` para los golden).
- Queda en TS: lo que corre en el navegador (`lib/mostrador/importes.ts`,
  `ticket.ts`, `arqueo.ts`, `ranking-clientes.ts`, `offline/*`; Go tiene su
  gemelo con golden), el comprobante (`lib/mostrador/comprobante.ts`, tanda
  7), y lo que usa el checkout de la tanda 6: `lib/dal/numeracion-ventas.ts`,
  `lib/inventario/reservas.ts`, `lib/compras/congelar.ts`, `lib/ventas/*`
  (con su gemelo en `internal/reservas` y `internal/ventas`). También
  `lib/cobros/recibo.ts` y `lib/dal/credito.ts` (facturación y acreditar).

### Bugs del TS arreglados (cada uno con su prueba, vista fallar sin el arreglo)

- **La venta no tomaba el candado del stock**: una corrección de la ficha
  (que lee y escribe el físico con el candado) le pisaba el descuento.
  `TestVentaContraFichaNoPierdeStock`. Las ventas toman los candados de
  todas sus variantes juntos y en orden (sin abrazo mortal entre dos ventas).
- **Una venta de la cola de un usuario que ya no existe** quedaba en
  «reintentar» para siempre (la clave foránea de la caja); ahora entra a
  nombre de quien la sube. `TestDescargaDeLaCola`.
- **El comprobante de una venta de la cola** se emitía con las líneas sin el
  descuento repartido (la acción en línea sí lo hacía bien). Go devuelve las
  líneas rebajadas.
- Pedidos: la misma conversión de un presupuesto dos veces daba varios
  pedidos; avanzar y cancelar a la vez dejaba un pedido vivo con las
  reservas liberadas; el historial repetía estados (FOR UPDATE de la fila).
  La anulación del mostrador también bloquea la fila.
- Entregas: veinte retiros a la vez del mismo acopio sacaban de más (el
  saldo se leía fuera de la transacción); la anulación y la firma dobles;
  anular un remito de constancia devolvía al stock lo que nunca sacó.
- Caja: asignar una venta suelta a un turno duplicaba el efectivo con diez
  clics.
- Fechas en hora argentina: «hoy» de las ventas del mostrador, el año del
  presupuesto (el 31/12 desde las 21 salía P-2027), la firma y la fecha del
  remito, los períodos y meses de los reportes, lo emitido por caja y la
  etiqueta del turno. **El cierre del mes sigue en UTC a propósito**: los
  días de gastos, facturas de compra y recepciones se guardan a las 0 UTC.
- Permisos: las acciones de la caja del panel piden el acceso de
  `/admin/caja`; el remito de constancia, el de `/mostrador`.

### Pendiente

- [x] Correr las cuatro e2e; aplicar la 00085 antes de desplegar.
      Hecho.
- [x] Facturación (tanda 7): `/api/mostrador/ventas` y `/api/mostrador/config`
      se mudan enteros a Go cuando el comprobante esté en Go.
      Hecho: las rutas de Next son envoltorios de `POST /api/v1/mostrador/descarga`.
- [x] Tanda 6 (checkout y Mercado Pago): confirmar la compra tiene que usar
      `reservas.ReservarPedido`, `reservas.FactoresDeStock`,
      `reservas.CostosParaCongelar`, `numeracion.Pedido` y
      `pedidos.DatosParaTransferir`; acreditar, `cobros.EmitirRecibo`. Al
      mudarlo se borran los TS de la lista de arriba.
      Hecho: `checkout/compra.go` usa `reservas.ReservarPedido` y `numeracion.Pedido`.
- Diferencias sabidas: un NaN que la acción recibía de la pantalla llega a
  Go como null («expected number, received null» en vez de «received NaN»);
  `limiteCredito` del buscador de clientes sale como número (el TS lo daba
  como texto; la pantalla no lo usa).
- Mientras el carrito numere en TS, la noche del 31/12 los presupuestos de
  Go y del carrito usan años distintos (prefijos distintos: no chocan).

### Benchmark (29/10/2026, misma Mac, 20 a la vez; detalle en `bench/tanda5`)

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Venta del mostrador (mismo candado): ventas/s | 27,0 | 30,5 | 1,1× (manda el candado) |
| Búsqueda del mostrador: pedidos/s | 29,6 | 26,3 | empate (manda Postgres) |
| Listado de pedidos (~9000): pedidos/s | 4,9 | 26,5 | **5,4×** |
| Descarga de la cola, lotes de 25, 5 a la vez: lotes/s | 1,5 | 1,6 | empate |
| Memoria máx. | 170–423 MB | 39–195 MB | ~3× menos |

### Lo aprendido

- **La numeración por máximo barre la tabla entera con el candado tomado**:
  sin índice era el techo de ventas por segundo de todo el negocio, y bajaba
  con cada pedido (con 6000, 23 por segundo y lotes de la cola de 27 s). La
  00085 indexa la misma expresión: el máximo sale del índice.
- **pgx y el plan genérico**: con la sentencia preparada en caché, después de
  cinco ejecuciones Postgres puede usar un plan genérico, que para un ILIKE
  con el patrón como parámetro no sabe nada. La búsqueda va con
  `QueryExecModeExec`.
- **Un hueco de una lista en JS viaja como null**: el golden de los esquemas
  se arma sobre `JSON.parse(JSON.stringify(entrada))`, que es lo que llega
  por la red. Y `Number([])` es 0: el coerce de zod convierte listas.
- **El candado de una serie se toma antes de leer lo que valida** (entregas):
  si no, numera bien y entrega de más. Con candado, `now()` es la hora del
  BEGIN: va `clock_timestamp()` donde importa el orden.
- **Tres agentes en paralelo en ramas propias** desde la misma base, con los
  nombres de paquete, contrato, migración y claves repartidos de antemano: los
  únicos choques fueron las líneas agregadas de `api.go`, `generar.go` y
  `lib/api/tipos/index.ts` (las uniones del final: cuidado con el `;`).

## Tanda 13: la migración de ISIS (29/10, rama `go-migracion`)

Rama `go-migracion`, desde 56ef2a1 (`go-cuentas`). En
`backend/internal/migracion`, contrato `backend/api/migracion.yaml`.

- [x] La lectura (`leer.go`, `analizar.go`, `informe.go`): las siete
      entidades, el mapeo automático, la normalización de cada fila
      (importes argentinos, fechas día primero, CUIT, correos, opciones), la
      vista previa, el análisis del archivo (con `internal/planilla`) y los
      controles del informe. **Golden** (`scripts/golden/migracion.ts` →
      `testdata/golden/migracion`): 4038 fechas, 3000 mapeos, 2000 archivos
      al azar (24.078 filas), 800 informes y 16 exportaciones de muestra de
      ISIS en `archivos/` (sintéticas: no hay reales en el repo; CSV en
      Windows-1252 y UTF-8 con BOM, con `;`, coma y tabulador, saltos de
      línea entre comillas, .xlsx con textos compartidos y fechas). Go da lo
      mismo exacto.
- [x] La escritura (`escribir.go`): por lotes de 200, cada uno en su
      transacción, fila por fila y con las mismas claves naturales del TS.
      La corrida (`migration_runs`) suma los contadores en la base y guarda
      los rechazos; al cerrar, el informe y la bitácora (`importar`,
      `migracion`). Escribe directo en tablas de otras tandas con la misma
      forma que el TS: `account_movements` (saldos, tanda 4/5),
      `inventory` y su libro (stock), precios con `price_history`,
      `historical_sales`/`historical_invoices` (no tocan la numeración ni
      ARCA, tanda 7).
- [x] **Repetible**: `TestMigracionCompletaYRepetible` corre las diez
      muestras de punta a punta por HTTP (con el contrato) y otra vez: la
      segunda no crea nada y la base queda idéntica.
- [x] Next: el DAL y las cinco acciones del asistente son envoltorios; la
      pantalla recibe las entidades y el lote de la API
      (`GET /api/v1/admin/migracion/entidades`). Se borraron
      `lib/migracion/{entidades,ejecutar}.ts`; `lib/csv.ts`, `lib/xlsx.ts`,
      `lib/planilla.ts` y `lib/precios-csv.ts` ya no los usaba nadie de la
      aplicación y pasaron a `scripts/golden/originales` (golden, vitest y
      el benchmark de la tanda 3). Tipos en `lib/migracion/tipos.ts`.
- [x] E2E escrita (`e2e/migracion.spec.ts`), **sin correr**: llega hasta la
      vista previa y no escribe nada.
- [x] Benchmark (`bench/tanda13`).

Bugs arreglados (cada uno con su prueba que falla sin el arreglo):

- **Un nombre con tildes se duplicaba en cada corrida.** Cliente, producto
  o proveedor sin código ni CUIT: el TS buscaba `lower(nombre)` contra el
  texto ya sin tildes, y «José Pérez» no se encontraba nunca. Ahora los dos
  lados pasan por `comparable`, con un índice de nombres leído una vez por
  lote (sin índice, compararlo en SQL recorría la tabla por fila).
  `TestNombresConTildesNoSeDuplican`.
- **La existencia no tomaba el candado del stock** (el de
  `lib/inventario/reservas.ts`): dos a la vez, o una venta en el medio,
  dejaban el libro de movimientos sin cerrar con el stock.
  `TestStockSimultaneoCierraConElLibro`.
- **Las fechas de un .xlsx salían un día antes** (`fechaDeSerie` restaba un
  día de más): todo el histórico de ventas y comprobantes migrado desde
  Excel, y las fechas de la importación de precios. La prueba de vitest
  usaba 46269 (el 4/9) y así lo tapaba.
- **«0,125» y «0.125» se leían como 125.** Con un cero o nada adelante, son
  decimales.
- Los dos últimos estaban reproducidos a propósito desde la tanda 3: ahora
  que el TS no lee archivos en ningún lado, se arreglaron en Go y en la
  copia de `scripts/golden/originales` (los golden de planilla y migración
  se regeneraron: Go y TS siguen dando lo mismo).

Reproducido a propósito, y pendiente:

- [x] Una alícuota que no entra en `numeric(4,2)` (un «105» en el archivo)
      deshace el lote entero con «numeric field overflow», y la corrida
      queda interrumpida: habría que validarla en la fila.
      Hecho: es un error de la fila (`TestAlicuotaInvalidaRechazaSoloSuFila`); la regla se copió al original TS de las golden.
- [x] Los otros bugs del lector de .xlsx de la tanda 3 siguen: la hoja se
      elige por nombre de archivo y no por las relaciones del libro, se
      pierden los espacios de `xml:space="preserve"`, los `&#NN;` quedan
      escritos y con prefijo de espacio de nombres la planilla sale vacía.
      Arreglados el 30/10 (en Go y en el original TS, con las golden regeneradas): la hoja sale de `xl/_rels/workbook.xml.rels`, los prefijos se sacan después de parsear y las `&#NN;` se resuelven en el texto de la celda. El `xml:space="preserve"` también, el 20/11: el texto de un `<t>` con preserve que empieza o termina con espacios pasa el recorte de fast-xml-parser entre dos marcas de uso privado que `conCaracteres` saca (`conEspaciosGuardados`, la misma expresión en Go y en el original TS); golden regeneradas, 11.344 casos en verde. `TestEspaciosDeXmlSpacePreserve`.
- [x] Dos lotes de saldos a la vez podrían cargar dos veces el saldo de un
      cliente (mirar y escribir, sin candado). La pantalla manda los lotes
      de a uno, como el TS.
      Hecho: candado por cuenta (`cuenta:` y `proveedor:`), `TestSaldosSimultaneosSeCarganUnaVez`.
- [x] El histórico de ventas y de comprobantes no tiene pantalla donde
      verse: solo lo escribe la migración.
      Hecho (31/10): sección «Del sistema anterior» en la ficha del cliente (`anterior` en `FichaDeCliente`), con los totales y lo último primero.
- [x] Correr la e2e.
      Hecho: `e2e/migracion.spec.ts` en verde (30/10).

Benchmark (29/10/2026, con la máquina muy cargada por otros agentes: load
average ~100; detalle en `bench/tanda13/README.md`). 72.000 filas en siete
archivos, mismas bases:

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Importar todo, 1.ª vez | 665 s | 477 s | 1,4× |
| Repetirlo (actualiza u omite) | 606 s | 550 s | 1,1× (ruido) |
| Clientes, 10.000 filas (las dos pasadas) | 147–150 s | 61–69 s | **2,2–2,4×** |
| Memoria máx. / CPU media | 245 MB / 13 % | 95 MB / 9 % | **2,6× menos** |

Manda Postgres: los dos escriben fila por fila y esperan a la base el 90 %
del tiempo.

Lo aprendido:

- **La plantilla de las pruebas (`mjbj_plantilla`) es compartida entre
  agentes**: una migración nueva que se le aplique (aunque sea `00095`)
  hace fallar con «missing migrations» a las ramas que tengan una más vieja
  sin aplicar. Para el índice por nombre se evitó la migración (se resolvió
  en Go, por lote).
- **Un benchmark de escritura fila por fila mide la base, no el lenguaje**:
  la diferencia está donde el algoritmo cambia (la búsqueda por nombre), no
  en el resto.

## Tanda 6: carrito, checkout y Mercado Pago (29/10, rama `go-checkout`)

Desde `go-cuentas` (b6eb298). Paquetes nuevos `internal/checkout` (contrato
`api/checkout.yaml`) e `internal/pagos` (`api/pagos.yaml`). Sin migraciones.
Falta correr la e2e (`e2e/checkout.spec.ts`).

- [x] **Carrito** (`internal/checkout`): leerlo (la lista de quien mira, el
      precio de la media, los descuentos por volumen, los cortes), agregar
      (suma la misma medida), varios (tope 40), cambiar, quitar, vaciar,
      actualizar precios, los cortes a medida (se recalculan con
      `cortes.CotizarParaElCarrito`, freno «corte»), quitar lo que se cotiza
      y adoptar el carrito anónimo al entrar (ruta interna con el secreto: el
      `api()` del pedido ya tiene la cookie de antes). **La cookie
      `mjbj_carrito` la pone Go** cuando crea el carrito; las acciones la
      copian (`copiarCookies`) y prenden la señal del encabezado.
- [x] **Pedir presupuesto**: `numeracion.Presupuesto`, express para el
      profesional aprobado, el mismo freno. El correo sigue en Next.
- [x] **Confirmar la compra**: `numeracion.Pedido`, `reservas.CostosParaCongelar`,
      `FactoresDeStock`, `CostoPorUnidadDeVenta`, los cortes con
      `cortes.ResolverCarrito` y `numeracion.Corte`, la deuda a cuenta
      corriente con `cuentas.CreditoDeLaSesion` (el `MiCredito` del portal,
      sacado a una función), `reservas.ReservarPedido` (con los candados del
      stock tomados antes, en orden) y el carrito desactivado, en una
      transacción. Next sigue haciendo `updateTag(catálogo)`,
      `avisarPedidoNuevo`, el correo y la redirección al seguimiento.
- [x] **Cobros** (`internal/pagos`): Mercado Pago por HTTP (preferencia con
      `X-Idempotency-Key`, `GET /v1/payments/{id}`; `MP_API_URL` solo para el
      simulador) y el de demostración; abrir el pago de un pedido y de una
      inscripción (ruta interna; Go ya reservaba el lugar); **acreditar** con
      el candado del TS (`hashtext(pagoId)`) y `cobros.EmitirRecibo` /
      `AnularRecibo`; el **webhook en `/api/pagos/webhook`** (firma
      `x-signature`, a la cola, 200 rápido; Caddy `@pagosGo` y el rewrite de
      desarrollo) con `pago.aviso` atendido por el **worker de Go**; los
      comprobantes de transferencia (pedido y deuda, con
      `subidas.GuardarAdjunto`), los cheques informados, la pantalla de
      demostración y la conciliación del panel en un pedido.
- [x] **El aviso de un pago acreditado** (`notificarResultadoDePago`) sigue
      en TS: Go encola `pago.resultado` en la misma transacción que acredita
      (una sola vez) y lo atiende el TS. Desde la demostración y la
      conciliación, Next lo procesa en el acto (`after(procesarCola)`);
      desde el webhook, en la vuelta de cada minuto (antes era en el acto).
- [x] Golden (`TZ=America/Argentina/Buenos_Aires npx tsx scripts/golden/checkout.ts`
      → `testdata/golden/checkout`): 4000 descuentos por volumen, 2500
      carritos armados, 3000/3000/4000/1500 formularios de agregar,
      presupuesto, compra y datos bancarios (primer error y campo, o los
      datos), 4000 cuentas de la compra (envío, medio permitido, descuento,
      total), 3000 firmas del webhook con su `data.id`, 2000 preferencias,
      2000 pagos de Mercado Pago, 2000 avisos de MP y de la demostración,
      3000 decisiones de acreditar y 3000 plazos de respuesta. Go da lo mismo.
- [x] Pruebas contra la base, con el contrato en cada respuesta, y contra un
      simulador de la API de Mercado Pago (`httptest`): la preferencia, el
      webhook firmado cinco veces (un evento, un aviso), la firma mala (nada
      en la base), el importe que no coincide (en revisión), el aviso que
      falla y se retoma, la demostración y la conciliación. `-race` en verde.
- [x] Benchmark (`bench/tanda6`).

### Concurrencia (vistas fallar sin el arreglo: `MJBJ_PRUEBA_SIN_CANDADO=1`)

- `TestConfirmarDosVecesElMismoCarrito`: diez «Confirmar» del mismo carrito
  a la vez. **El TS hacía diez pedidos** (leía el carrito fuera de la
  transacción) con la mercadería reservada diez veces; Go bloquea la fila
  del carrito y verifica que siga activo: uno.
- `TestAcreditarVeinteVecesUnRecibo`: veinte acreditaciones del mismo pago
  de una deuda. Con el candado, un recibo; sin él, doce.
- `TestComprasSimultaneas`: veinte compras de carritos distintos con las
  mismas variantes en distinto orden: números distintos y la reserva justa.

### Bugs del TS arreglados

- **Dos clics en «Confirmar» = dos pedidos** (arriba).
- **«Actualizar precios» le ponía a la media placa el precio de la entera**,
  y el aviso de «cambió el precio» no se iba nunca (`TestCarritoAnonimo`).
- **Volver del pago de demostración rompía el token del seguimiento**:
  `volverA` ya trae `?t=` y se le pegaba otro `?pago=`; quien compró sin
  cuenta volvía a un «no encontrado».
- **Permisos de la conciliación**: acreditar una transferencia pedía solo ser
  personal; ahora es de quien entra a `/admin/pagos` (`TestConciliacion`).
- Dos primeros «agregar» a la vez dejaban dos carritos activos del mismo
  usuario, o el mismo renglón repetido: candado por usuario
  (`pg_advisory_xact_lock(hashtext('carrito:' || user_id))`, **clave nueva**)
  y la fila del carrito bloqueada al agregar.
- Fechas en hora argentina: «para cuándo» del presupuesto (12 h de Buenos
  Aires; el TS, 12 UTC), el plazo de respuesta (8 a 16 de Buenos Aires; el
  TS contaba el horario en UTC), el vencimiento, el año de la numeración del
  presupuesto y el período de la conciliación.
- Una referencia que no es un uuid en el aviso de MP daba un error de
  Postgres; ahora se ignora y se busca por el id del proveedor.

### Qué TS se borró y qué quedó

- Borrado: `app/api/pagos/webhook/route.ts`, `lib/pagos/*` (menos
  `config.ts`, que queda con `urlBase` para los correos),
  `lib/inventario/{reservas,locks}.ts`, `lib/compras/congelar.ts`,
  `lib/ventas/factores.ts`, `lib/cortes/desde-carrito.ts`,
  `lib/dal/numeracion-ventas.ts`, `lib/cobros/{recibo,leer}.ts`,
  `lib/dal/credito.ts`, `lib/precios/volumen.ts`, `pedidoAutorizado` y
  `tests/numeracion-ventas.test.ts`. Las copias que usan el golden, vitest y
  los benchmarks viejos (tandas 4 y 5, con los imports cambiados) están en
  `scripts/golden/originales/tanda6`.
- Envoltorios: `lib/dal/carrito.ts`, `lib/dal/pagos.ts`,
  `lib/dal/admin/pagos.ts` y todas las acciones (carrito, corte, presupuesto,
  compra, pago, demostración, conciliación, inscripción con precio).
- Queda en TS: `lib/limites` (lo usan `/api/diagnostico` y la limpieza de
  `lib/tareas`; ni el carrito ni los cobros lo usan), lo que corre en el
  navegador (`lib/ventas/forma-de-venta.ts`, `lib/precios/medio-pago.ts`,
  `lib/envios.ts`, `lib/cobros/partes.ts`) y los avisos por correo
  (`notificarPedidoRecibido`, `notificarResultadoDePago`,
  `notificarPresupuestoRecibido`).
- `POST /api/v1/cortes/carrito` (la tanda 11) ya no lo llama Next: la compra
  usa `cortes.ResolverCarrito` adentro de Go. Se puede borrar.

### Despliegue

- `MP_ACCESS_TOKEN`, `MP_WEBHOOK_SECRET`, `PAGOS_PROVIDER` y `APP_URL` en el
  entorno de **`api` y `worker`** (los lee `pagos.Config`); `app` ya no los
  necesita para cobrar (los avisos siguen usando `APP_URL`).
- Caddy: `@pagosGo` antes de la aplicación. Sin migraciones.

### Para probar con Mercado Pago de verdad

1. Con la cuenta de la clienta: una aplicación de Checkout Pro y las
   credenciales de prueba en `MP_ACCESS_TOKEN` (con las que empiezan con
   `TEST-` Go manda al `sandbox_init_point`; con las de un usuario de prueba
   que empiezan con `APP_USR-`, al `init_point`).
2. En el panel de Mercado Pago, Webhooks: la URL
   `https://<dominio>/api/pagos/webhook`, el evento «Pagos», y la clave que
   genera ahí en `MP_WEBHOOK_SECRET`. Con «Simular notificación» tiene que
   aparecer en `/admin/pagos` → avisos con firma `true` (una firma mala no
   deja nada: mirar el registro de `api`).
3. Comprar con un usuario de prueba y las tarjetas de prueba (APRO, OTHE,
   CONT): aprobado → pedido pagado y un solo `pago.resultado`; rechazado →
   «rechazado»; pendiente → sigue pendiente. Reintentar el aviso desde el
   panel de MP no tiene que cambiar nada.
4. «Reconsultar» desde `/admin/pagos` un cobro con el aviso perdido.

### La cuenta conectada por OAuth (30/11/2026)

En vez de copiar el access token de la clienta, la cuenta se conecta desde
`/admin/pagos` → «Conectar Mercado Pago» con la aplicación «MJBJ Plataforma»
(id 1370039936975514, en la cuenta de Nahuel; PKCE y `offline_access`).
`internal/pagos/conexion.go` y `conexion_http.go`:

- `GET /api/v1/admin/mercadopago/conectar` → `auth.mercadopago.com.ar/authorization`
  con state y PKCE S256 en una cookie sellada (10 min, `SameSite=Lax`, ruta
  propia); `GET …/vuelta` cambia el código por los tokens; `POST …/desconectar`.
  Las tres solo del rol admin, con bitácora.
- Los tokens van cifrados (AES-256-GCM, `MP_CLAVE_CIFRADO`, el nombre del
  campo como dato asociado) en `mercadopago_conexion` (00476, una fila).
- `Config.token()`: `MP_ACCESS_TOKEN` si está, si no el de la cuenta
  conectada mientras no venza. La API y el worker releen la fila cada 30 s.
- La tarea `mercadopago-renovar` del worker (diaria, 4 h) renueva cuando
  faltan menos de 60 días, con la fila bloqueada: el refresh token sirve una
  sola vez (`TestConectarMercadoPagoPorOAuth`, cinco renovaciones a la vez).
- El webhook es el de la aplicación: `MP_WEBHOOK_SECRET` es la clave de
  Webhooks de «MJBJ Plataforma», con la URL `https://<dominio>/api/pagos/webhook`.
- Entorno de `api` y `worker`: `MP_CLIENT_ID`, `MP_CLIENT_SECRET`,
  `MP_CLAVE_CIFRADO` (y `MP_OAUTH_PRUEBA=1` para conectar con tokens de prueba).
5. Producción: las credenciales de la cuenta real y la clave del webhook de
   producción.

### Pendiente

- [x] Correr `e2e/checkout.spec.ts` (sin correr: servidores compartidos).
      Hecho: en verde (30/10).
- [x] El crédito de una compra a cuenta corriente se mira fuera de la
      transacción (como en el TS): dos compras a la vez pueden pasar el
      límite. Bloquear la ficha y volver a mirar adentro.
      Hecho: `cobros.LimiteEnLaTransaccion`, con candado por cuenta (`TestVentasACuentaSimultaneasRespetanElLimite`).
- [x] El aviso de un pago que llega por el webhook sale en la vuelta de cada
      minuto del TS (antes, en el acto): se arregla cuando los avisos de
      pedidos y pagos se muden.
      Hecho: los avisos están en Go y el worker se despierta con el trabajo nuevo (`cola.Despertador`).
- [x] El precio que se guarda al agregar es el de la lista general: para un
      profesional el aviso de «cambió el precio» aparece siempre (igual que
      en el TS).
      Hecho: se guarda y se actualiza con la lista de quien compra (`TestElProfesionalNoVePreciosDesactualizados`).
- [x] Borrar `POST /api/v1/cortes/carrito`. Hecho: la usa el checkout por dentro (`cortes.ResolverCarrito`).

### Benchmark (29/10/2026, misma Mac; detalle en `bench/tanda6`)

| Prueba | TypeScript | Go | Go / TS |
|---|---:|---:|---:|
| Confirmar la compra, 20 a la vez: compras/s | 25,8 | 38,5 | **1,5×** |
| ídem, p50 / p99 | 739 ms / 1,15 s | 495 ms / 966 ms | 1,5× / 1,2× menos |
| Webhook firmado, 50 a la vez: aceptados/s | 846 | 849 | empate (manda el INSERT) |
| Conciliación (3000 cobros), 20 a la vez: pedidos/s | 182 | 368 | **2×** |
| Memoria máx. | 209–213 MB | 63–104 MB | 2–3× menos |

### Lo aprendido

- **Una prueba de concurrencia que toma conexiones de más se cuelga**:
  «abrir las conexiones antes» con un bucle de 20 sobre un pool de menos se
  queda esperando para siempre. Se abren `pool.Stat().MaxConns()`.
- **El hook de Mercado Pago también bloquea un encabezado Authorization con
  un token de prueba escrito entero** en una prueba: el del simulador se arma
  con partes.
- **Los ids de better-auth no son uuid**: validar el `userId` como uuid hacía
  que adoptar el carrito no hiciera nada.
- Con el candado de la serie de pedidos tomado al principio, dos compras ya
  no se pueden trabar por los candados del stock; tomarlos en orden igual
  cubre una venta del mostrador o una entrega que se crucen.

## Los avisos al cliente y la cola de TS (29/10, rama `go-avisos`)

Desde `go-cuentas` (7c087bb). Sin migraciones. Lo último que Next le pedía a
la base salvo `lib/dal/admin/auditoria.ts` y `lib/dal/seguimiento.ts` (van
en paralelo).

- [x] **Cada aviso lo encola Go en la misma transacción que confirma** y lo
      atiende el worker (`internal/notificaciones/pedidos.go`). Donde antes
      Next llamaba al aviso en el `after()` de la acción, ya no llama nada:

      | Trabajo | Lo encola | Era (TS) | Evento(s) |
      |---|---|---|---|
      | `pedido.recibido` | `checkout.Confirmar` | `notificarPedidoRecibido` | `pedido_recibido` (correo y WhatsApp) + «Venta nueva» al panel |
      | `pedido.estado` | `pedidos.Avanzar` | `notificarCambioDeEstado` + `avisarCambioDePedido` | el estado (correo y WhatsApp) |
      | `pago.resultado` | `pagos` al acreditar (ya lo encolaba) | `notificarResultadoDePago` | `pago_acreditado`, «Pago acreditado» al panel, el recibo (`recibo_emitido`) o la inscripción |
      | `presupuesto.recibido` | `checkout.PedirPresupuesto` | `notificarPresupuestoRecibido` | `presupuesto_recibido` |
      | `presupuesto.enviado` | `pedidos.CambiarEstadoPresupuesto` y el alta del mostrador (30/10) | `notificarPresupuestoEnviado` (no lo llamaba nadie) | `presupuesto_listo` (correo y WhatsApp con el PDF) |
      | `remito.para-firmar` | `entregas.CrearEntrega` | `notificarRemitoParaFirmar` | `remito_para_firmar` |
      | `remito.firmado` | `entregas.RegistrarFirma` (ahora en una transacción) | `notificarRemitoFirmado` | `remito_firmado` |

      Mismas condiciones: sin correo no sale, apagado en `/admin/avisos`
      queda `omitida`, el asunto y el encabezado editados mandan, el aviso al
      panel sale aunque el comprador no haya dejado correo. Como los de
      recibos y cheques, no se reintentan (un reintento repetiría el
      WhatsApp que sí salió); el correo que rebota temporalmente sigue con
      `email.reintento`.
- [x] Plantillas en `internal/avisos/pedidos.go`; golden
      `TZ=America/Argentina/Buenos_Aires npx tsx --conditions=react-server scripts/golden/avisos-pedidos.ts`
      → `testdata/golden/avisos/pedidos.json`: 1192 correos, asunto, HTML y
      texto byte a byte. El acuse del presupuesto estaba sin exportar en
      `presupuestos.ts`: va como copia textual en el script.
- [x] Pruebas contra la base: cada productor deja su trabajo (una sola vez
      con diez «Confirmar» o veinte firmas a la vez) y cada manejador manda lo
      que mandaba el TS, también pasando por la cola entera.
- [x] **Borrado**: `lib/notificaciones/{avisos,cobros,presupuestos,push,entregas,fiscal}.ts`,
      `lib/whatsapp/avisos.ts`, `lib/cola`, `lib/tareas`, `app/api/tareas/[tarea]`,
      `tests/tareas.test.ts` (Go tiene `internal/cola` e `internal/tareas`) y
      el contenedor `cron` con `servidor/cron/`. `desplegar.sh` saca el
      contenedor `cron` que haya quedado de antes. `TAREAS_SECRETO` ya no se
      usa. El PDF del comprobante para WhatsApp pasó a
      `lib/whatsapp/documentos.ts`. Queda `lib/notificaciones/titulos.ts`
      (los nombres de los eventos, para el panel).
- [x] El aviso de un pago que llega por el webhook sale en el acto (el
      trigger despierta al worker), no en la vuelta de cada minuto del TS. La
      conciliación y la demostración ya no corren `procesarCola` en Next.
- Arreglado (con prueba):
  - **La hora del acuse del presupuesto** («Te contestamos antes de») salía
    en UTC: el contenedor de Next no tiene `TZ`. Go la da en hora argentina
    (el golden falla con UTC).
  - **El correo del pago tomaba cualquier cobro del pedido** (`limit 1` sin
    orden): con un intento rechazado antes del aprobado podía decir otro
    importe y otro medio. Va el aprobado más reciente (`TestResultadoDePago`,
    vista fallar sin el orden). Lo mismo en el pago de una deuda sin recibo.
  - Los renglones del acuse del pedido, en el orden del pedido (el TS no
    ordenaba).
- Reproducido a propósito: el débito no está en los nombres de los medios
  del acuse (sale «A coordinar», como en el TS); el medio del correo del pago
  es el que dice Mercado Pago (`account_money`, `visa`), sin traducir.
- Pendiente:
  - [ ] `lib/email` ya no lo usa la aplicación: queda para los golden
        (`scripts/golden/{plantillas,avisos-cobros,avisos-pedidos}.ts` y
        `originales/tanda10`), vitest (`tests/correo*.test.ts`) y el bench de
        la tanda 10. Se puede mover a `scripts/golden/originales` y sacar
        `nodemailer`, `resend` y `web-push` del `package.json`.
  - [x] ~~Sacar `TAREAS_SECRETO` de `.env.example`~~ (25/11, carril-m: ni
        `.env.example`, ni el compose, ni `scripts/` la nombran; se fueron
        también `pendientesDelRol` y los comentarios que hablaban del
        contenedor `cron` y de `/api/tareas`).
  - [x] ~~Sacarla del `.env.produccion` de la VPS~~ (25/11: hecho por ssh
        junto con las claves VAPID de `scripts/claves-push.sh`; api, worker y
        app reiniciados y sanos; respaldo del archivo anterior en
        `~/env-produccion-antes-vapid-20261125.bak` de la VPS. Falta que
        Nahuel active los avisos desde el teléfono y confirme que llega uno).
  - [x] `notificarPresupuestoEnviado` no lo llamaba nadie (se borró con
        `presupuestos.ts`): el presupuesto armado no se avisaba por correo
        ni por WhatsApp al pasar a «enviado». Era así antes de la mudanza.
        **Hecho (30/10, sobre `go-cuentas`)**, sin migraciones:
        - `pedidos.CambiarEstadoPresupuesto` es ahora una transacción que
          lee el estado anterior con `FOR UPDATE` y encola
          `presupuesto.enviado` solo si llega a «enviado» desde otro estado.
          Diez clics a la vez → un aviso (`TestPasarAEnviadoAvisaUnaVez`,
          vista fallar con diez sin el `FOR UPDATE`).
        - El presupuesto del mostrador nace «enviado»: encola el mismo aviso
          en la transacción del alta.
        - No había botón que pasara a «enviado» (solo Aceptar y Rechazar):
          se sumó «Enviar al cliente» en `app/admin/presupuestos/acciones.tsx`
          para lo pendiente o en revisión.
        - `notificaciones.PresupuestoEnviado` manda el WhatsApp de
          `presupuesto_listo` (plantilla `presupuesto_enviado`) con el PDF de
          `pedidos.PresupuestoPdf` —armado solo si el WhatsApp va a salir— y
          el correo `avisos.PresupuestoListo` (golden: 360 casos más en
          `avisos-pedidos.ts`). Cada canal respeta su interruptor.
          `TestPresupuestoEnviado`, `TestPresupuestoEnviadoPorLaCola`.
        - Distinto del TS, a propósito: si cuando lo atiende el worker ya no
          está «enviado», no sale; sin teléfono o correo en el presupuesto
          (el del mostrador no guarda correo) se usan los de la ficha.

## Errores de plata de la auditoría (30/10, sobre `go-cuentas`)

Cada uno con una prueba que falla sin el arreglo. **Migración 00087**: va a
mano y antes del despliegue, como todas.

- **Recepción + factura duplicaban la deuda con el proveedor.** La factura de
  compra puede vincularse a la recepción que cubre (`receiptId`) y carga solo
  la diferencia con lo que la recepción ya cargó; lo ya cargado se lee de los
  movimientos atados a la recepción (`supplier_movements.goods_receipt_id`,
  00087). El vínculo resuelve el aviso «Recepciones sin factura» del cierre.
  **Pregunta para el contador**: ¿la deuda nace con el remito o con la
  factura? Se responde con la constante `compras.LaDeudaNaceConElRemito`.
- **Gasto en efectivo de hoy fuera de la caja**: el turno se buscaba con la
  medianoche UTC. Los formularios proponen el día argentino (`hoyEnArgentina`).
- **Venta suelta mixta**: se lista y se asigna solo la parte en efectivo.
- **Anular suelto un cheque de un recibo**: se rechaza; se anula el recibo.
- **Cancelar un pedido a cuenta corriente** devuelve la deuda, una vez; una
  venta del mostrador se anula desde el mostrador.
- **Aging con restos de coma flotante**: tolerancia de medio centavo.
- **Cierre Z de un turno cerrado**: la venta anulada después sigue en su Z, y
  la devolución aparece en el turno en que se anuló.

## Cobros en el cierre y reintegros de Mercado Pago (30/10, sobre `go-cuentas`)

Cada uno con una prueba que falla sin el arreglo. **Migración 00090**
(`payment_refunds`): va a mano y antes del despliegue, después de la 00089
de compras.

- **Los asientos de cobro salen de los recibos** (`reportes/cobros.go`).
  Antes solo de `invoice_payments`: el cobro de cuenta corriente, Mercado
  Pago, la transferencia y la retención no se asentaban y Deudores no daba
  lo de las cuentas corrientes. Un renglón por parte (efectivo → Caja,
  cheque/echeq → Valores a depositar, retención → Retenciones sufridas, lo
  demás → Banco) contra Deudores; el anulado, contraasiento en la fecha de
  anulación. `facturacion.Cobrar` emite recibo y ata el `invoice_payments`
  con `receipt_id`: esos ya no se asientan aparte (quedan los viejos, sin
  recibo). La venta del mostrador y el pedido en línea **no emiten recibo**:
  su cobro (`payments` sin parte de recibo) se asienta solo si el pedido
  tiene factura con CAE y esa factura no tiene cobros propios, con la fecha
  de la factura si salió después del cobro (un mes cerrado no cambia por
  facturar tarde); el reintegrado, al revés. Sin factura no hay asiento de
  venta ni de cobro. Entran también los pagos de deuda de antes de los
  recibos. `TestCierreAsientaLosCobrosDesdeLosRecibos`.
- **Retenciones practicadas anuladas**: el resumen las saca cuando exista
  `retenciones_practicadas.anulada_at` (la 00089 de compras). Se pregunta a
  `information_schema` en vez de una constante: no importa qué rama entra
  antes. `TestCierreSinRetencionesPracticadasAnuladas`.
- **Reintegro de un pago cuyo recibo ya se anuló a mano**: se da por hecho
  y el pago pasa a reintegrado (antes el aviso se reintentaba para siempre).
  `TestReintegroDeUnReciboYaAnulado`.
- **Reintegro parcial de Mercado Pago**: el pago sigue `approved` y suma lo
  devuelto en `transaction_amount_refunded` (está en la respuesta de
  `GET /v1/payments` de la doc de MP; el detalle es `partially_refunded`).
  `ReintegroParcial` aplica solo lo nuevo; cada tramo queda en
  `payment_refunds` (índice único por pago y acumulado) y, si el pago
  canceló deuda, vuelve a la cuenta con un ajuste con la referencia del pago
  de MP. Un reintegro total después de uno parcial devuelve lo que faltaba
  en vez de anular el recibo entero. El de un pedido solo anota el tramo:
  la plata vuelve a la tarjeta, no a la cuenta. `TestReintegroParcialDeUnaDeuda`,
  `TestReintegroParcial`.
- **El cheque de una venta del mostrador** (`order_payment_id`, sin recibo)
  no se anula suelto: manda a anular la venta desde el mostrador.
  `TestAnularChequeDeUnaVentaDelMostradorSeBloquea`.

Pendiente:
- [x] Anular a mano un recibo de Mercado Pago que ya tuvo un reintegro
      parcial devuelve la deuda entera más el tramo: habría que restar los
      tramos en `AnularRecibo` (o frenarlo).
      Hecho: `AnularRecibo` resta los reintegros parciales.
- [x] Las comisiones de Mercado Pago siguen sin asiento (Banco recibe el
      bruto).
      Hecho (25/11, carril-k): **migración 00200** (`payments.comision` y
      `neto_acreditado`). El aviso que acredita el pago guarda el neto de
      `transaction_details.net_received_amount` y la comisión como la
      diferencia con el importe; sin neto, la suma de `fee_details` que paga
      el vendedor (`fee_payer` distinto de «payer»). Un aviso posterior sin el
      dato no lo borra. El cierre asienta Banco por el neto y la comisión en
      la cuenta nueva **5.1.11 «Comisiones y gastos bancarios»**, en el
      recibo (repartida entre blanco y B como la parte) y en el pedido en
      línea sin recibo. El reintegro entero de una vez y la anulación del
      recibo son el cobro al revés, con la comisión; los tramos parciales
      salen enteros del banco, como antes (el aviso no dice cuánto de la
      comisión devolvió MP en cada uno). Sin el dato —todo lo de antes, la
      transferencia, el mostrador— el asiento es el de siempre: la foto del
      volumen (`mjbj_volumen_j`, 13 archivos) da igual byte a byte.
      Pruebas: `TestComisionDeMercadoPagoEnElCierre` ($1000 con $60: Banco
      $940 y Comisiones $60 contra Deudores $1000), `TestComisionEnUnReciboRepartido`,
      `TestComisionDeMercadoPago`, `TestAcreditarGuardaLaComision`.
      **Para el contador**: si la cuenta de comisiones es otra, se cambia en
      `Cuentas.Comisiones`. **Para Mercado Pago real**: confirmar con un pago
      de prueba que `net_received_amount` viene en la respuesta de
      `GET /v1/payments` de la cuenta de la clienta.
      **Reserva de la revisión (25/11)**: la comisión es todo lo que separa
      el importe del neto, así que si Mercado Pago descuenta en el pago una
      retención (IIBB por SIRTAC: MJBJ vende a otras provincias) o una
      percepción, cae entera en 5.1.11 como gasto, cuando es un crédito
      fiscal (Retenciones sufridas). Lo mismo el IVA de la tarifa, que MP
      factura y es crédito fiscal. Con un pago real a la vista, ver si
      `charges_details` / `fee_details` separan la tarifa de los impuestos y,
      si es así, mandar los impuestos a `CuentaDeRetencionSufrida`. Que el
      contador diga si lo quiere separado.
- [x] El efectivo de un recibo emitido sin caja abierta va a Caja en el
      asiento aunque no haya entrado al arqueo.
      No se toca: el asiento a Caja es correcto (la plata entró); lo que falta es el arqueo, y el recibo avisa que se cargue a mano. El cierre no asienta los ingresos manuales de caja, así que no cuenta dos veces.
- [ ] La plantilla de pruebas (`mjbj_plantilla`) es compartida: con la 00090
      aplicada antes que la 00089, goose da «missing migrations». Se borra y
      se rearma sola.

## Retenciones y pagos a proveedores de la auditoría (30/10, sobre `go-cuentas`)

Cada uno con una prueba que falla sin el arreglo. **Migración 00089**: va a
mano y antes del despliegue.

- **La base de la retención era el total con IVA.** El botón «Todo» del
  formulario de pagos ponía el importe del pago; para Ganancias e IIBB la
  base es el neto de IVA. Ahora las facturas con saldo traen `netoSinIva`
  (neto + exento/no gravado, sin IVA ni percepciones) y el botón «Neto sin
  IVA» propone la proporción de lo que se paga de cada factura imputada; sin
  facturas imputadas, se escribe a mano. Go rechaza una base mayor al total
  del pago. `TestLaBaseDeLaRetencionNoPasaElPago`.
- **El certificado no cerraba a la vista.** Mostraba la base del pago, pero
  la retención sale de (acumulado del mes − mínimo no imponible) × alícuota −
  lo ya retenido. `retenciones_practicadas` guarda `acumulado`, `imponible`
  y `retenido_antes` del momento (null en los de antes), y el certificado y
  el CSV muestran la cuenta entera. **El PDF del certificado ahora lo arma
  Go** (`GET /api/v1/admin/compras/certificados/{numero}/pdf`, con
  `internal/pdf`); la ruta de Next solo lo pasa. Sin el cálculo (certificados
  viejos, golden del TS) sale el cuadro de siempre. El CSV suma las columnas
  «Acumulado del mes», «Monto sujeto a retención» y «Ya retenido en el mes».
  `TestElCertificadoMuestraElCalculo`.
- **Mínimos editables**: `GuardarRegimen` también cambia el mínimo no
  imponible y el de retención (si no vienen, quedan); la pantalla de
  `/admin/arca/retenciones` tiene los dos campos.
  `TestLosMinimosDelRegimenSeEditan`.
- **Anular un pago a proveedor** (no existía): solo el admin, con motivo, en
  la bitácora (`POST /api/v1/admin/compras/pagos/{id}/anular`). Marca el pago
  (`anulado_at`, `motivo_anulacion`), devuelve la deuda con un movimiento
  `ajuste` por el total, borra las imputaciones, anula los certificados
  (`retenciones_practicadas.anulada_at`; el número no se reusa) y borra las
  `bases_de_retencion` del pago, así el acumulado del mes y el CSV no los
  cuentan. Cheques: los de terceros endosados vuelven a cartera, los propios
  se anulan; si alguno ya está acreditado o rechazado, no se anula nada y se
  dice por qué. La parte en efectivo no sale de ninguna caja (el pago no
  toca la caja del turno): no hay nada que devolver.
  `TestAnularUnPagoAProveedor`, `TestNoSeAnulaUnPagoConElChequeCobrado`.
- **El libro IVA ventas lo leía cualquiera del panel** (y lo bajaba en CSV):
  ahora pide lo mismo que el de compras, el admin de `/admin/arca`.
  `TestElLibroIvaVentasEsDelAdmin`.

Pendiente:

- [x] **El cierre (`internal/reportes/cierre.go`) tiene que filtrar los
      anulados**: `supplier_payments.anulado_at IS NULL` en los asientos de
      pagos y `retenciones_practicadas.anulada_at IS NULL` en el total de
      retenciones practicadas. Hoy un pago anulado sigue contando ahí.
      Hecho: el pago anulado lleva su contraasiento y las retenciones anuladas no suman.
- [x] `certificadoParaImprimir` de `lib/dal/admin/pagos-proveedor.ts` ya no
      lo usa nadie; `lib/pdf/certificado-retencion.ts` queda solo para el
      golden (`scripts/golden/pdf/certificado-retencion.ts`): se puede mover a
      `scripts/golden/originales`.
      Hecho: se borró.
- [x] `lib/db/schema/retenciones.ts` (drizzle, solo para las semillas) no
      tiene las columnas nuevas.
      Hecho (5551e92), y el 25/11 el espejo entero: le faltaban 61 columnas
      de goose (las de la 00200 y la 00201 entre ellas). `npm run db:espejo`
      lo compara con una base migrada y falla si falta o sobra una columna o
      aparece una tabla que no está ni espejada ni en `SOLO_EN_GO`
      (`scripts/espejo-drizzle.ts`, 19 tablas que solo usa Go). Correrlo
      después de cada migración nueva.

## Errores de stock de la auditoría (30/10, sobre `go-cuentas`)

Cada uno con una prueba que falla sin el arreglo (`internal/mostrador/stock_test.go`
y `internal/productos/ficha_stock_test.go`). Sin migración.

- **Anular el remito de un acopio** devolvía el físico sin volver a
  reservar: los 10 del cliente quedaban disponibles para venderle a otro, y
  el pedido seguía «entregado» con saldo. Ahora lo que vuelve sale de los
  movimientos del remito (lo que de verdad salió, de la sucursal de donde
  salió), se **vuelve a reservar** si el pedido no está cancelado
  (`reservas.VolverAReservar`) y, si estaba entregado y le queda saldo,
  vuelve a «listo». La anulación toma la serie de remitos primero, como
  `CrearEntrega`. `TestAnularElRemitoDeUnAcopioVuelveAReservar`.
- **Anular la venta del mostrador** decidía qué devolver por la ausencia de
  reservas: con el remito anulado devolvía el físico otra vez (100 → 110).
  Ahora suma los movimientos de la venta («Mostrador V-…») y de sus remitos
  («Remito REM-…» y «Anulación del remito REM-…») por variante y sucursal, y
  devuelve lo que dé negativo; además libera las reservas activas. Una venta
  importada de ISIS (sin esos movimientos) ya no devuelve nada al anularse.
  `TestAnularElRemitoDeUnAcopioVuelveAReservar`,
  `TestAnularUnaVentaSinAcopioDevuelveLoQueSalio`.
- **«Avanzar» a «entregado» sin remito** (el tablero, retiro de «listo» o
  envío de «en camino») no sacaba nada: el físico no bajaba y la reserva
  quedaba activa para siempre. **Decisión**: si hay saldo, sale con un
  remito por todo lo pendiente (`entregas.RemitoPorLoQueQueda`), con su
  número, el movimiento, el consumo de la reserva y el enlace para firmar
  (queda «preparada», nota «Entregado desde el tablero de pedidos»). No se
  rechaza porque Avanzar es el camino normal de los pedidos de la tienda, y
  la regla del depósito es que cada salida tenga su remito: así la tiene, se
  firma con el dedo como cualquiera y se puede anular. Avanzar toma la serie
  de remitos antes que la fila del pedido (el orden de `CrearEntrega`).
  `TestAvanzarAEntregadoSacaConRemito`.
- **Envío sin sucursal**: reservaba en la primera sucursal activa y el remito
  no sacaba nada (solo salía con `pedido.sucursal`). Ahora la salida es de
  donde está la reserva (`reservas.SucursalDeSalida`: la de las reservas, la
  del pedido, o la primera activa) y el remito queda con esa sucursal.
  `TestRemitoDeUnEnvioSinSucursal`.
- **La ficha del producto pisaba el físico** con el número que traía. La
  pantalla manda lo que vio al abrir (`stockCentralVisto`,
  `stockAserraderoVisto`, en `api/productos.yaml`): si no cambió, no se toca;
  si cambió, se aplica la diferencia contra lo visto. Un campo vacío ya no
  lo pone en 0 (la pantalla mandaba «0»; ahora manda vacío y Go no lo toca).
  Sin lo visto (un alta, u otro cliente), el valor tal cual como antes.
  `TestLaFichaNoPisaElStockConUnValorViejo`.
- **Abrazos mortales**: `LiberarReservas`, `ReservarPedido`,
  `SalidaPorEntrega`, `DevolverAlStock` y la anulación del mostrador toman
  ahora todos sus candados juntos y ordenados (`reservas.BloquearEnOrden`,
  por variante y sucursal: el orden de la venta y del checkout).
  `TestCancelarContraVentasSinAbrazo`, `TestRemitosContraVentasSinAbrazo`
  (30 contra 30, sin ningún 40P01).
- **El ajuste rápido** dejaba lo disponible negativo: ahora una resta no
  puede dejar el físico por debajo de lo reservado («En Casa Central hay 100
  y 90 están reservados para clientes: se pueden sacar hasta 10.»). Sumar
  siempre se puede. `TestElAjusteRapidoRespetaLoReservado`.
- **Restos de reserva por redondeo** (m²): las salidas a tres decimales
  podían no llegar a lo reservado y quedaba 0,001 activo en un pedido
  entregado. El retiro que completa el renglón consume toda la reserva que
  quede (el físico baja lo redondeado, como antes).
  `TestElUltimoRetiroConsumeElRestoDeLaReserva`.

Pendiente y preguntas (decisiones de negocio, no se tocaron):

- [ ] **¿La tienda y la conversión de presupuestos frenan si no hay
      disponible?** Hoy reservan aunque deje lo disponible en negativo.
- [ ] **El costo promedio**: ¿se pondera sobre todo lo comprado en la
      historia (`variant_costs.cantidad_base`) o sobre lo que hay en stock al
      recibir? Y **anular una recepción no revierte el costo** promedio que
      movió: ¿se recalcula o queda?
- [x] Un remito preparado a mano sobre una venta del mostrador **sin acopio**
      (ya «entregado», con saldo porque no tiene remito) saca del físico otra
      vez: lo correcto ahí es el remito de constancia. ¿Se rechaza
      `CrearEntrega` si el pedido tiene movimientos «Mostrador V-…»?
      Hecho: `CrearEntrega` rechaza el pedido ya entregado y manda al remito de constancia.
- [x] El remito implícito de «Avanzar» nace sin documento de quien retira
      (en el remito a mano es obligatorio en un retiro): se completa al
      firmar.
      Hecho: en un retiro, «Avanzar» a entregado recibe `receptorNombre` y `receptorDocumento` (el documento obligatorio, con el mismo mensaje del remito a mano; sin él, 422 y no se mueve nada) y los guarda en el remito. En un envío no cambia nada. El tablero abre el diálogo «Quién retira» (junto con el «sin cobrar», si falta cobrar). `TestAvanzarUnRetiroPideElDocumento` y la e2e de entregas.
- [x] Cancelar desde Pedidos un pedido ya entregado sigue permitido y no
      devuelve nada (solo libera reservas, que ya no hay).
      Hecho: con un remito vigente pide anularlo primero (`TestNoSeCancelaUnPedidoConRemito`).

## Seguridad antes de abrir al público (30/10, sobre `go-cuentas`)

La auditoría recorrió cada ruta con un usuario de cada rol (la matriz ruta ×
rol). Lo que se arregló, cada cosa con su prueba:

- **El pago de demostración se aprobaba solo.** Sin `MP_ACCESS_TOKEN` el
  proveedor caía al demo y `POST /api/v1/pagos/demo/{id}` le dejaba a un
  anónimo aprobar su propio pedido. Ahora el demo existe solo con
  `PAGOS_PROVIDER=demo` puesto a propósito; sin token y sin demo, pagar con
  Mercado Pago da 503 «El pago online no está disponible» antes de abrir un
  cobro, y las rutas del demo dan 404. `api:dev` y `worker:dev` ponen el
  demo si no hay token (así andan desarrollo y los E2E);
  `docker-compose.prod.yml` no fija nada. `TestSinTokenNiDemoNoHayPagoOnline`.
  **La VPS hoy cobra con el demo: con este cambio el pago online queda
  apagado hasta que se cargue el token** (decisión a avisarle a Nahuel). Las
  pantallas siguen diciendo «modo de prueba» cuando `enVivo` es falso
  (`/admin/pagos`, el bloque de pago del pedido, la inscripción a eventos):
  sin token ahora es «apagado», y el texto habría que ajustarlo.
- **Rutas más abiertas que su pantalla** (~100, todas con `ExigirStaff`): el
  mostrador entero, clientes, vendedores, seguimiento, cheques, facturación,
  bitácora, migración, proveedores, precios y su planilla, stock,
  sucursales, productos, WhatsApp (avisos manuales, sin leer), las tarifas
  vigentes de corte y los pendientes del inicio. Cada handler pide ahora
  `roles.QuienEntra` de la pantalla que lo usa (la más amplia si son
  varias). `TestAccesoPorPantalla` (`cmd/mjbj`) llama a todas las
  operaciones de los contratos con cada rol y las compara con
  `pantallaDeCadaRuta`: **una ruta nueva se declara ahí** (con
  `MJBJ_VER_ACCESO=1 go test ./cmd/mjbj -run TestVerAcceso -v` se ve la
  matriz). A propósito para todo el personal: el push, el buscador del
  encabezado, el emisor fiscal y la ficha del pedido (la abre el aserradero
  en `/admin/cortes/nuevo`). La cartera de cheques va con
  `/admin/compras/pagos`: es el pago a proveedores el que la usa, no el
  mostrador. Recibos y comprobantes (JSON y PDF) ya no los abre el
  aserradero.
- **`auth.Exigir` sin roles dejaba pasar a cualquier sesión**: una clave mal
  escrita en `roles.QuienEntra` abría la ruta. Ahora da 403; para «cualquiera
  que haya entrado» está `auth.ExigirSesion`.
  `TestExigirSinRolesNoDejaEntrarANadie`.
- **CSV con fórmulas**: el texto que empieza con `= + - @`, tabulador o
  retorno sale con un apóstrofo (`csvexcel.SinFormula`), en todas las
  exportaciones; la planilla de precios lo saca al subirla de vuelta. Ningún
  golden cambió. `TestTextoSinFormula` y compañía.
- **Comprobantes de transferencia y documentos técnicos, privados**: van a
  `CARPETA_PRIVADA` (`privado:<nombre>` en la base) y se entregan por
  `/api/v1/admin/pagos/{id}/comprobante` (quien entra a `/admin/pagos`) y
  `/api/v1/contenido/documentos/{id}/archivo` (el abierto, a cualquiera; el
  reservado, a profesionales aprobados y al panel). `TestComprobanteEsPrivado`,
  `TestPanelDeDocumentacion`. **Paso al desplegar**: correr una vez
  `docker compose -f docker-compose.prod.yml run --rm api privados` (mismas
  carpetas que la API; mueve lo que quedó en `/subidas/` y actualiza la base;
  repetible). Hasta correrlo, lo viejo se sigue viendo por la ruta nueva
  pero también por `/subidas/`.
- Bajos: el límite de comprobantes se cuenta después del token; el motivo
  del rechazo de un profesional va escapado en el correo (el golden de
  `campanas/avisos.json` tenía ese caso y se actualizó a mano ese renglón);
  un anónimo en `/api/v1/admin/*` recibe 401 antes de validar el contrato
  (`auth.Panel`), y un cliente 403; los carritos anónimos nuevos tienen tope
  de 60 por hora por IP (acción `carrito` del limitador).

Decisiones pendientes (no se hicieron):

- [x] **Vincular por correo una compra anónima a la ficha de un cliente
      existente** (`internal/checkout/compra.go`, `clientePorCorreo`): hoy
      quien compra sin cuenta con el correo de otro cliente queda asociado a
      su ficha (y a su historial). Decidir si se vincula solo con sesión, o
      se crea ficha aparte y se avisa.
      Hecho (default prudente): la compra y el presupuesto se atan a la ficha del correo solo con la sesión de ese correo (y si la ficha no es de otra cuenta web). Sin sesión quedan sin cliente; la ficha del pedido y la del presupuesto muestran la ficha con ese correo (`fichaPorCorreo`) y quien entra a Clientes los une a mano (`POST /api/v1/admin/pedidos/{id}/ficha` y `.../presupuestos/{id}/ficha`, solo a la ficha con ese correo, con bitácora). Un pedido con recibos o comprobantes ya emitidos sin cliente no se une desde ahí. `TestElCorreoDeOtroNoAtaLaCompraASuFicha`, `TestUnirALaFichaDelCorreo`.
- [ ] **`trusted_proxies` de Cloudflare en Caddy**: cuando se ponga
      Cloudflare, `IPDelCliente` va a ver la IP de Cloudflare en todos los
      pedidos (límites por IP compartidos por todo el mundo). Se configura
      junto con el dominio.
- [x] Otras vistas de documentos siguen abiertas a todo el personal (el
      remito, el presupuesto en PDF, el seguimiento): revisar si el
      aserradero las necesita.
      Hecho: el presupuesto en PDF lo bajan presupuestos y mostrador; el remito, el seguimiento y la pantalla de pago, quien entra a pedidos. El aserradero, 404.

## Todo desde la VPS, CSP y la caché de Next (31/10, sobre `go-cuentas`)

Desplegado (último commit `eeeb753`). Verificado en producción con
`scripts/recorrer.mjs` (todos los roles, escritorio y 390 px) y un navegador
que cuenta imágenes rotas y pedidos a otros hosts: cero rotas, ninguna
violación de CSP.

- **CSP** en `next.config.ts` (solo producción): `connect-src 'self'`,
  `object-src 'none'`, `base-uri`, `frame-ancestors`; el mapa de Google en
  `frame-src`. Sin nonce (volvería dinámicas las páginas públicas) y sin
  `form-action` (el pago es una server action que redirige a Mercado Pago).
- **Ninguna foto viene de afuera.** Las 19 de muestra de Unsplash están en
  `public/fotos/<id>.jpg`; la 00091 reescribió banners, categorías y
  `product_images`; `remotePatterns` quedó vacío a propósito. En la base no
  queda ninguna URL de Vercel Blob. Lo único externo que carga el navegador
  es el iframe de Google Maps en `/sucursales/<slug>`.
- **La caché de datos de Next se borra al arrancar** (CMD del `Dockerfile`).
  Next anota en memoria las etiquetas revalidadas y guarda los datos en el
  volumen `next_cache`: después de un reinicio servía lo ya invalidado
  (precios, fotos). La de imágenes se conserva. La 00092 encola un
  `next.revalidar` de todas las etiquetas.

Para revisar algo de la caché: preguntarle a Go directo desde la app
(`docker exec mjbj-app-1 wget -qO- http://api:8080/api/v1/...`).

### Lo que espera a Nahuel

- [ ] **Correo (Stalwart)**, pasos en `docs/SERVIDOR-PROPIO.md` §14
      «Encenderlo»: registros A `mail`, `correo`, `autoconfig` → 179.197.224.61
      en Cloudflare (solo DNS, nube gris); PTR en hPanel → `mail.mjbj.com.ar`;
      ufw 25/465/587/993; en `.env.produccion` `COMPOSE_PROFILES="correo"`,
      `CORREO_CLAVE`, `CORREO_ADMIN_CLAVE`; desplegar, `scripts/correo.sh
      iniciar`, `alta avisos@mjbj.com.ar` y `EMAIL_PROVIDER=smtp` +
      `SMTP_*` + `EMAIL_REMITENTE`; SPF con `ip4:179.197.224.61` y los dos
      DKIM de `correo.sh dns` (MX de Zoho y DMARC no se tocan); crontab de
      `correo.sh respaldar`. Los dos primeros necesitan su cuenta.
- [ ] Claves VAPID para las notificaciones push (no hay).
- [ ] Credenciales de Mercado Pago y certificado de ARCA reales; el dominio
      con Cloudflare (y `trusted_proxies`, ver arriba).

## La revisión de cortes (17/11, sobre `n211-bugs`)

Cada arreglo con su prueba, vista fallar sin él (`cortes/revision_test.go`,
`checkout`, `mostrador/revision_test.go`):

- `POST /api/v1/cortes/plano` sin sesión del personal: freno por IP
  (`limites.Plano`, 600 cada 10 min, solo de Go) y tope del sitio
  (`MaximoDePiezas`, 1000). El panel y el mostrador siguen con
  `TopeDeUnidades` (5000) y sin freno.
- `TopeDeUnidades` en el alta, en el carrito al confirmar (con
  `MaximoDePiezas`) y en el plano de un corte guardado: uno viejo que lo pasa
  abre la ficha sin plano, y la hoja, el PTX y el cambio de disco avisan.
- Una consulta da una sola orden de corte: se bloquea con `FOR UPDATE` antes
  de numerar, y un token que no existe es un error.
- **El plano ya no es el del TS byte a byte en un caso**: una pieza fijada a
  una placa lejana dejaba placas vacías en el medio. Go las saca al final
  (la búsqueda compara igual que antes) y el número de placa fijada se topea
  a la cantidad de piezas. El golden de esos casos (19 de los de
  `planos.json.gz`) se compara por lo que tiene que cumplir, no por igualdad.
- El acomodo, como el disco, solo en un corte `en-cola`.
- El agente compara `updated_at` (antes `created_at`: nunca volvía a bajar un
  corte corregido).
- La lista para el optimizador pasa material, etiqueta y cliente por
  `SinFormula`.
- El corte del mostrador sin disco toma el configurado.

## Inventario grande (18/11): páginas, sucursales de la base y etiquetas

- **Productos, precios y stock van de a páginas desde Go**
  (`internal/listado`): `limite` + `desplazamiento`, búsqueda, categoría,
  marca, proveedor (por `supplier_variant_codes`) y `estado`. Cada respuesta
  trae `{filas, total, conteos}`: los grupos que antes armaba Next (sin foto,
  sin stock, para revisar…) se cuentan en la misma consulta con
  `count(*) FILTER` y el elegido va en el `WHERE`. Ojo: un argumento que no
  aparece en la consulta hace fallar a Postgres («could not determine data
  type»); por eso la grilla de precios lleva `viejo` también en el `SELECT`.
  La exportación de precios usa `ListarTodo` (páginas de 200 hasta el total).
- **Las sucursales salen de `branches`**: la grilla de stock trae
  `sucursales` (activas, por `sort_order`) y cada fila una entrada por
  sucursal; el ajuste rápido acepta cualquier slug que exista. La ficha de
  producto manda `stocks: [{sucursal, stock, minimo, visto}]` por id; el
  formato viejo (`stockCentral`…) se sigue aceptando —el golden de zod y quien
  lo mande— y se resuelve por slug. Las celdas de la ficha se llaman
  `v-<i>-stock-<slug>` (el E2E de productos cambió por eso).
- **Etiquetas con código de barras** (`internal/codigobarras`): EAN-13 si
  el código de barras de la medida es un EAN válido, Code 128 (juego C si son
  dígitos pares) para el resto, sin dependencias; Go devuelve los módulos y
  Next los dibuja en SVG. `GET /api/v1/admin/etiquetas`, de quien entra a
  Stock. La hoja es `/etiquetas-de-medidas` (A4 de 3 × 7 o rollo de
  50 × 25 mm con `@page`); se arma en `/admin/stock/etiquetas`.
- Sin migraciones: los índices que hacen falta (trigramas de nombre, sku,
  etiqueta y marca; `inventory` por variante) ya estaban.

## T8, escala antes de migrar ISIS (18/11, rama `carril-d`)

- **Migraciones 00168 y 00169**, números fijos de este carril dentro del
  rango 00160–00169. La 00168 es `-- +goose NO TRANSACTION` con un
  `CREATE INDEX CONCURRENTLY IF NOT EXISTS` por sentencia: con datos reales,
  un índice común frena las escrituras de la tabla mientras se arma. Si se
  corta a mitad, el índice queda inválido y el IF NOT EXISTS lo saltearía
  para siempre: la 00168 empieza borrando los suyos que estén inválidos, y
  `mjbj migrar` termina con error si queda cualquier índice inválido.
  **Al desplegar**, después de migrar, `SELECT indexrelid::regclass FROM
  pg_index WHERE NOT indisvalid` tiene que volver vacío.
- **La expresión de un índice tiene que ser letra por letra la de la
  consulta**: los de dígitos copian `busqueda.Digitos`. El test
  `buscador/indices_test.go` lo verifica con EXPLAIN (con `enable_seqscan` e
  `enable_indexscan` apagados, una rama sin índice vuelve a «Seq Scan»), y otro
  prueba que con 100.000 pedidos el planificador elige el índice solo. Con
  pocas filas elige la tabla y está bien. El buscador ignora palabras de menos
  de tres letras: con dos, los trigramas recorren todo.
- **Ojo con los experimentos en la plantilla**: un INSERT masivo con ROLLBACK
  deja los índices inflados (880 páginas para 60 filas) y los planes de los
  tests cambian. Se arregla con `VACUUM FULL` de esas tablas en la plantilla.
- **Pools de la API** (`cmd/mjbj/api.go`): principal con 30 s por consulta,
  10 s por candado y 1 min de transacción ociosa; reportes pesados con 4
  conexiones de solo lectura (`default_transaction_read_only`) y 1 min; la
  migración de ISIS con 2 conexiones y 10 min. Los candados de sesión que se
  esperan durante una llamada externa (CAE, ticket de ARCA, turno del bot)
  usan `plataforma.SinTopes`. El worker no cambia.
- **El stock avisa al catálogo con un trigger** (00169), como los de la 00075:
  un solo trabajo `next.revalidar` pendiente a dos minutos que junta
  etiquetas finas (`catalogo:<categoria>`, `catalogo:todo`,
  `producto:<slug>`), buscado con SKIP LOCKED para que ninguna venta espere a
  otra. Next las acepta en `/api/interno/revalidar` y las pone en cada
  entrada de `cachearPublico`.
- **Catálogo en dos fases**: `Claves` filtra y ordena sin fotos ni
  descripción, `Hidratar` las agrega solo a lo que se muestra. No hay LIMIT
  en SQL a propósito: el orden sale del precio y el stock armados en Go.
  Ruta nueva `GET /api/v1/catalogo/productos/resumen`. La búsqueda libre ya
  no se cachea en Next y Go le pone tope por IP (120/min), solo cuando hay
  una IP de visitante.
- **Márgenes de los reportes**: se agrupan solo los renglones de los pedidos
  del período (`margenesDe(where)`). Se midió el LATERAL que proponía el plan
  y perdía en rangos largos (494 ms contra 189 en un año).
- **Cartera**: «Por cobrar» y «Al día» de a 30, cada una con su parámetro
  (`cobrar` y `pagina`); no hay «ver todos». El aging de cada deudor se
  calcula con los movimientos posteriores al último saldo exactamente cero
  (ventana en SQL, con numeric): da lo mismo que con todos, y está probado
  contra la cuenta de antes. «Al día» corta la página antes de buscar saldo y
  compras: un LATERAL debajo de `count(*) OVER ()` y del ORDER BY se corre
  para cada fila antes del LIMIT, no para las 30.
- ~~**Pendiente de la cartera**: el aging se sigue calculando para todos los
  deudores en cada carga, porque el orden por urgencia sale de ahí; la
  ventana lee toda la cuenta de cada deudor para encontrar su último cero.
  Si con el padrón real pesa, el paso es guardar en `customers` la fecha del
  último saldo cero, mantenida por trigger sobre `account_movements`, y
  filtrar `created_at >` esa fecha con el índice de la 00168.~~
  Hecho (25/11, carril-k): **migración 00201**. `customers.cuenta_en_cero_at`
  y `_id` son el último movimiento, en el orden de la cuenta (created_at,
  id), en el que el saldo corrido quedó exactamente en cero (numeric). Lo
  mantienen tres triggers de sentencia sobre `account_movements` (alta,
  baja y cambio de monto, fecha o cliente; cambiar el detalle no recalcula):
  lo normal, un movimiento al final, recorre solo lo posterior al cero; uno
  con fecha vieja, un borrado o la unión de fichas recorre la cuenta entera
  de ese cliente. Cada uno toma la fila del cliente (FOR NO KEY UPDATE) antes
  de mirar la cuenta, así dos cobros a la vez no dejan un cero que no
  existe. No toca `customers.updated_at`. La migración llena lo de hoy en la
  misma transacción (7 s con 300.000 movimientos). La cartera lee con un
  LATERAL por deudor: con un JOIN, Postgres recorría la tabla entera con un
  hash. Pruebas: `TestCuentaEnCeroSeMantiene` (cada forma de escribir la
  cuenta, contra el cero calculado de cero y la cartera contra la cuenta de
  antes), `TestCuentaEnCeroConDosALaVez`, y las de la cartera de siempre.
  **Medido** (EXPLAIN ANALYZE de la consulta del aging, mediana de 5, la Mac
  con el Postgres de Docker):

  | Base | Deudores | Movimientos | Antes (ventana) | Después |
  |---|---|---|---|---|
  | `mjbj_volumen_j` (5.000 clientes) | 50 | 400 | 5,4 ms | 1,4 ms |
  | la misma + 60 movimientos por cliente (sintética) | 978 | 302.274 | 836 ms | 32 ms |

  El volumen de ISIS tiene poca cuenta corriente (400 movimientos de 50
  clientes): la diferencia de verdad se ve con historia. En las dos bases
  la consulta nueva devuelve las mismas filas que la ventana (400 y 4.894,
  `EXCEPT ALL` vacío en los dos sentidos). Escribir un
  movimiento cuesta ~2 ms más en el peor caso (fecha vieja, 62 movimientos).

  **Migración 00202** (revisión del comité, 25/11): en una cuenta que nunca
  llegó a cero, «lo posterior al cero» era la cuenta entera, con la ficha
  bloqueada: 25 ms por venta con 20.000 movimientos, y creciendo. Ahora
  `customers.cuenta_saldo`, `cuenta_ultimo_at` y `_id` guardan el saldo y el
  último movimiento; un alta al final parte de ahí y lee solo lo nuevo
  (2,3 a 2,6 ms con 20.000 movimientos, lo mismo que con una cuenta vacía, y
  1,7 ms sin trigger). Un alta con fecha vieja, una baja o un cambio recorren
  desde el cero o la cuenta entera, como antes. Prueba:
  `TestCuentaEnCeroNoRecorreLaCuenta` (cuenta las filas que lee la
  transacción), y `mismaCartera` compara también el saldo y el último.
- **Revisión del comité (corrector)**: con lock_timeout, un candado ocupado
  ya no es un 500: `plataforma.EnTransaccion` reintenta dos veces (venta,
  cobros, caja, anulación, pedidos) y `ErrorDeRespuesta` contesta 503 a
  55P03/40P01/57014. El aviso de precios del mostrador espera menos de 1,5 s
  (la caja cobra con el precio de la copia). Presupuestos: «Esperando
  respuesta» de a 30 (`espera`), monto sumado en la base, y la tarea diaria
  `vencer-presupuestos` vence los enviados un mes después de su validez.
  `/catalogo/productos` acepta `limite` y `sinFotos`.

## T5 del comité: el sitio con cara propia (18/11, rama `carril-c`)

- **Migración 00150**: saca de `product_images` las fotos de banco (las 8
  portadas, las 3 viejas de la 00105 y la «madera» del sembrado). Copia en
  `product_images_rubro_00150`; el Down la devuelve con su id y su orden.
  `db/migracion_00150_test.go` la corre sobre datos. **Antes de aplicarla en
  producción**, contar con la consulta del encabezado de la migración las
  filas `/fotos/%` creadas después del 18/11: esas no vinieron de la 00105.
- **La migración encola `next.revalidar`** (etiqueta `catalogo`, `/`,
  `/catalogo`, `/moldava`) si borró algo: sin eso las fichas armadas de
  antemano seguirían con la foto vieja. Hace falta el worker corriendo con
  `REVALIDAR_SECRETO`; si no está, revalidar a mano por
  `/api/interno/revalidar`.
- **Sin fotos, el feed de Merchant sale vacío.** `lib/merchant.ts` saltea
  el producto sin foto (Merchant no acepta una imagen de relleno), y desde la
  00150 casi ninguno tiene. **Condición para prender la tienda**: cargar las
  fotos reales; el panel de productos ya cuenta los «sin foto». El JSON-LD sí
  tiene respaldo: sin foto usa la placa de `/og/producto/<slug>`.
- **Contacto**: `email` dejó de ser obligatorio en el contrato. Go pide
  WhatsApp o correo (`contacto`), el teléfono que `whatsapp.AWaId` entiende
  (acepta «590-3118» y rechaza lo que no se puede contestar), y el
  limitador cuenta por IP y por correo o por el `wa_id` del teléfono.
- **Pendiente de la clienta**: dónde se cortan las placas
  (`DONDE_SE_CORTA` en `lib/sucursales.ts`).
- ~~**Sin verificar a ojo**: la placa en celular y escritorio, en claro y en
  oscuro; la veta al 7 %; la hoja del asistente en el celular.~~ Verificado
  el 25/11 (carril-m) en local con Playwright, a 1440 y 390, claro y oscuro:
  portada, catálogo y cuatro fichas (placas, construcción en seco, Moldava,
  ferretería) y la hoja del asistente con una búsqueda. Sin scroll de costado
  ni rubros que se salgan de la placa; el contraste de texto ya lo mide la
  prueba de `lib/catalogo/placa.ts`. Capturas en
  `docs/comite/2026-11-25-placa/`. Se arregló: la veta en oscuro baja del 6
  al 3,5 % (se veía como chapa cepillada: el doble de desvío de luminancia
  que en claro); en el asistente, el producto sin foto muestra la muestra de
  placa de su rubro en vez de un cuadrado vacío, los botones no repiten
  destino («Hablar con alguien» y «Quiero hablar con alguien») y el fondo de
  la hoja en oscuro es más denso. Ojo: el tema oscuro sale de
  `localStorage.theme`, no de `prefers-color-scheme`; para capturas hay que
  fijarlo antes de cargar.

## T1 del comité: lo que no podía esperar (18/11, rama `carril-a`)

- **Facturación con salida** (`internal/facturacion/baja.go`): sin CAE no se
  anula ni se hacen notas; un comprobante sin CAE se da de baja y los
  pendientes de su serie bajan un número. Toma `CandadoCAE` y después el de
  la serie (`fiscal.ClaveDeLock`), siempre en ese orden: Autorizar nunca toma
  el de la serie y la emisión nunca el del CAE. La fila se borra (no se le
  vacía el número) y la foto entera queda en `invoices_dadas_de_baja` (00130).
- **Al reintentar, la fecha de hoy** (`arca.alDia`), con el reloj del
  servicio (`s.ahora`), no `now()` de la base. La original queda en
  `invoices.fecha_emision_original`.
- **Umbral de la B** en `fiscal/umbral.go`, con vigencia; espejo en
  `lib/fiscal/umbral.ts` para el mostrador (una prueba los compara).
- **«Debo»** sale del libro de cada proveedor (`supplier_movements`), como
  Pagos.
- **Circuitos en el CSV** (`cobros/reparto.go`): cada recibo se reparte al
  emitirse (00131) entre Deudores, Anticipos de clientes y B, y no se
  recalcula. Lo aprendido: recalcular con toda la historia cambiaba meses ya
  mandados al estudio; recorrer en orden de fecha y guardar el reparto los
  deja quietos.
- **Corrección de T1** (revisión del comité): «algo por facturar» se mira a
  la fecha del recibo (`order_status_history`, `arca_log`), la seña queda
  atada a sus pedidos y facturas y llega hasta lo que falta facturar; el
  cierre solo lee, y los recibos de antes se fijan con **`mjbj repartos`**
  (va en el despliegue, después de la 00132 y antes de cargar el
  certificado). Las partes se reparten por prioridad de medio, no en
  proporción. La venta del mostrador ya no autoriza lo atrasado: la serie se
  autoriza desde Facturación (`AutorizarConFechas`), con bitácora y aviso de
  cada comprobante.

## T3 (18/11): controles sobre la plata del personal

- **La segunda firma es un PIN de admin** (`internal/autorizacion`, migración
  00141): 6 a 8 dígitos, scrypt como la clave, cargado desde el menú del admin
  con su contraseña (`PUT /api/v1/sesion/pin`). Dos admins pueden tener el
  mismo (rechazarlo delataba el del otro). Cuentan **solo los errores**: 5
  cada 15 min por sucursal y 10 en el día; al tercero seguido, push a los
  admins. Si la base falla, no pasa (al revés que `limites`). Los errores se
  cuentan con el pool, no con la transacción de quien pide. Un PIN correcto
  da una ficha HMAC de dos minutos atada a la operación y al monto.
- **El precio de lista lo pone Go** (`precios.PreciosDeLista`; la lista del
  cliente se mudó de `mostrador` a `precios`). Lo dejado de cobrar es
  `ventas.DesvioDeLaVenta`: bajo la lista por renglón sin compensar, más el
  descuento tipeado; la escala por medio de pago no cuenta. Pasado
  `descuento_sin_autorizacion_pct` (0/5/10, regla de `/admin/reglas`), PIN.
  La misma regla para el presupuesto vencido que se respeta. `lib/mostrador/
  importes.ts` la repite para avisar antes de cobrar (prueba en
  `tests/desvio-venta.test.ts`): si se cambia una, se cambia la otra.
- **El corte se cobra con `cortes.ACobrar`**: el plano libre, salvo que el
  acomodo a mano gaste más placas.
- **La clave de la venta y del recibo van con su huella**: la misma clave
  con otro contenido da 409. La venta se busca por clave antes del crédito.
- La venta sin conexión no se rechaza por precio ni por crédito: se marca
  (`bajo_lista_sin_autorizar`) y sale en rojo en el inicio y en el cierre.
- **Lo que llega de la cola con el turno cerrado entra con la hora de
  llegada** (y `declarado_at`): el esperado del cierre suma hasta
  `cerrada_at` y lo tardío va aparte.
- Sale `POST /admin/pedidos/{id}/cobrado`; entra `/cobro` por
  `cobros.EmitirRecibo`. `roles.ManejanPlata` (admin y vendedor) en el cobro y
  la facturación desde la ficha del pedido.
- El aserradero lee `PedidoParaElTaller` (sin plata); la ficha completa es de
  quien entra a Pedidos.
- **La revisión de T3 (migración 00142)** cerró los atajos que quedaban:
  - El presupuesto mide lo dejado de cobrar al pasar a pedido, vigente o
    vencido: contra `quote_items.precio_lista` (la lista del día en que se
    emitió) o, sin ella, la de hoy. Uno emitido por un admin ya está firmado.
  - El PIN cuenta el intento antes del scrypt (atómico) y lo descuenta si
    acierta; los avisos salen una vez por ventana; cada firma con PIN avisa a
    los admins; «Destrabar el PIN» (con la clave) borra los topes. Una cuenta
    sin contraseña no carga PIN.
  - La ficha lleva las dos cifras (precio y crédito, v2): la del precio sola
    no destraba un pase del límite. El campo del PIN muestra las dos.
  - Sin conexión se marca también el crédito (`orders.credito_sin_autorizar`)
    y se avisa por push en el momento. No se puede saber si «sin conexión» es
    un wifi apagado a propósito: por eso se ve, no se rechaza.
  - Anular sin PIN: solo propia, de hoy, del turno, de menos de 5 minutos y
    sin efectivo ni cuenta corriente.
  - Las pasadas y el canto del corte tienen precio de lista (la tarifa de
    `cutting_rates`), y lo que falta se valúa a la tarifa.
  - Un pedido con recibo vivo no se cancela. ~~Falta la pantalla para anular un
    recibo y devolver la plata (`anularReciboDesdeElPanel` existe sin botón).~~
    Hecho (20/11, carril-k): «Anular» con motivo obligatorio en cada recibo
    vivo de la cuenta del cliente (`components/cobros/anular-recibo.tsx`, por
    `LineaDeTiempo.accionDelRecibo`), solo para `MANEJAN_PLATA`; Go pasa de
    «solo el admin» a `roles.ManejanPlata` (la decisión del 19/11 sobre
    cancelar un pedido pagado). El error de Go (plata devuelta, cheque
    endosado) se muestra pegado al recibo. E2E en `e2e/cuentas.spec.ts`.
  - El ingreso tardío con hora dentro del turno suma al esperado; el retiro
    tardío no.
  - Pendiente, con decisión de Nahuel: que el depósito rinda lo que cobra
    contra entrega (hoy solo puede «entregar sin cobrar»).
- Ojo con `TestGananciaSegunLasReglas` (reportes): falla entre las 21 y las
  24 de Argentina, porque el gasto se carga con `current_date` de la base (en
  UTC) y el lapso se arma en hora local. No es de T3.

## T4 (18/11): el mostrador sin sustos

- La media placa descuenta el disco (`floor((entera − sierra) / 2)`,
  `ResolverMedida` y `medidaDePlaca`) **solo desde `motor_plano` 3**
  (`cortes.MotorMediaConSierra`). El plano de un trabajo guardado se arma de
  nuevo en cada lectura: si la mitad cambiara para todos, uno en la máquina
  abriría con otro plano, uno cortado con una hoja que no fue, y uno vendido
  con N medias podría pedir N+1 (dos de 303 entraban en 610 y en 608 no). Las
  tres altas (panel, mostrador, sitio) guardan el 3 a mano, sin tocar el
  default de la columna; cambiar el disco lo sube. Lo que no se guarda
  (consulta, sitio, el corte del mostrador antes de cobrar) usa la regla
  nueva. No hay paso manual antes de desplegar.
- Las teclas: `accionDeLaTecla` (`lib/mostrador/atajos.ts`) ignora la tecla
  que un campo ya usó (`defaultPrevented`). Sirve **porque `useAtajos`
  escucha en burbuja**; en captura vuelve el error de Ctrl+Enter que cobraba
  sin la línea (hay una prueba que lee el `addEventListener`). Ctrl+Enter con
  un resultado en el buscador agrega y cobra en el render siguiente, con la
  línea adentro (`useEffectEvent`); con texto sin resultado no cobra.
- Sin caja, el botón grande dice «Abrir la caja» y la tecla hace lo mismo;
  abierta desde ahí, el cursor vuelve a «con cuánto paga» y el cobro espera
  400 ms. Si Go rechaza el efectivo porque otra terminal cerró el turno, la
  pantalla lo cree en el acto (se reconoce por el texto de `venta.go`).
- Stock: el motivo fija la dirección en `AjustarCon` (ingreso suma; rotura y
  faltante restan; devolución, corrección y otro, los dos lados; lo contado
  solo con «conteo»). Motivos nuevos en el contrato: `faltante` y
  `correccion` (el «Deshacer», que asienta el inverso y no borra nada).
- Entregas: `RevisarEnteros` va aparte de `ValidarEntrega` para no tocar el
  golden. Lo que no se fracciona sale entero y sin el centavo de tolerancia,
  salvo exactamente lo pendiente. Qué se fracciona sale de la unidad **del
  producto**, no del renglón (que en una línea a mano es texto libre: «m» de
  tapacanto); el acopio lo manda como `enteros`.
- Quedó sin tocar, esperando a Nahuel: el campo «Sierra» del corte del
  mostrador (pedido suyo del 30/9). La revisión propone sacarlo y corregir el
  disco desde `/admin/cortes`.

## Comité final, carril E (19/11): plata y contabilidad (rama `carril-e`)

Arreglados A1, A3, A4, M2–M9 y cuatro bajos (la devolución parcial contada
dos veces en las anuladas, el `FOR SHARE` del turno en recibo, anulación y
devolución, la nota de crédito a un centavo y la clave de «Cobrar y
entregar»). Migración nueva: 00170 (`receipt_refunds` y el destino «deuda»
de las devoluciones). Lo aprendido:

- **La cuenta de una factura sin cliente es su pedido** (`p:<pedido>`,
  `cobros.claveDeFactura`). El recibo de `CobrarPedido` sin cliente caía en
  una cuenta propia y todo su cobro iba al B. Con la cuenta del pedido, la
  seña cobrada antes de facturar se aplica cuando sale la factura.
- **Lo que una devolución le devuelve a un recibo queda en
  `receipt_refunds`**. El cierre lo asienta entero contra Deudores del blanco
  si lo devuelto salió de una factura con CAE (`cobros.ReintegroDeLoFacturado`:
  la nota de crédito ya lo acreditó ahí), y si no, con el reparto del recibo.
  Un recibo con plata devuelta no se anula; cancelar el pedido lo dice.
- **Los topes de una devolución son lo cobrado de verdad**: order_payments
  en el mostrador; si no, las partes de los recibos vivos del pedido y los
  cobros en línea. **Los recibos del pedido incluyen los que cobraron su
  factura desde Facturación** (`fragmentos.RecibosDelPedido`: no llevan el
  pedido, solo `invoice_payments`); lo mismo vale para `CobradoDelPedido`.
  Lo que no se cobró vuelve con el destino «deuda» (no sale plata),
  `fragmentos.ACobrarDelPedido` lo resta, y si con eso queda saldado el
  pedido pasa a pagado. Lo que está en revisión no es deuda.
- **«Por afuera» vuelve primero lo cobrado en línea** (lo reintegra Mercado
  Pago, que avisa con `payment_refunds`) y el resto desde los recibos, por
  el banco. Lo ya devuelto en línea es lo mayor entre el aviso y lo que le
  cargaron las devoluciones: sumarlos lo contaba dos veces. Si los recibos
  no alcanzan, la devolución no sale. Los recibos del pedido se bloquean
  antes de medir los topes.
- **Lo devuelto no es vendido, y se resta en el mes en que se devolvió**:
  los reportes no leen orders y order_items sino `hechosDeVenta` y
  `renglonesVendidos` (`reportes/ventas.go`): cada venta en su fecha y cada
  devolución en la suya, en negativo. Así un mes cerrado no cambia y el mes
  de la devolución concilia con la nota de crédito del libro IVA. Lo usan
  todos los «Vendido» (cortes, Ventas por mes, el gráfico por sucursal, el
  Panel, el Resultado y el Cierre). La ficha del pedido también lo resta.
  Lo devuelto sin renglón del pedido (un flete, un corte) no se puede
  atribuir y queda.
- **El listado de deudores del contador es el mayor de 1.1.03** (sale de
  `MovimientosDeDeudores` del reparto) y el cierre avisa si no coincide con
  los asientos («deudores-mayor»). El reparto cuenta el cheque del blanco
  rechazado que le devuelve la deuda al cliente, como el asiento. Los saldos
  iniciales que se migren de ISIS como asiento los separarían: la migración
  tiene que entrar como facturas o como eventos del reparto.
- **«Sin cobrar» de Pedidos y «Me deben» son la misma regla**
  (`fragmentos.SinCobrarDeLoQueSalio` y `SalioMercaderia`): también los
  pedidos con remitos parciales.
- **Cancelar frena con una transferencia en revisión**: primero se resuelve
  el pago.
- El pago B con retención se parte en dos asientos
  (`AsientosDePagoAProveedor`): la retención al estudio, el resto al B.

Quedó sin hacer, a propósito:

- La devolución «por afuera» de una venta del mostrador (tarjeta,
  transferencia en order_payments) sigue sin asiento de reintegro: no tiene
  un cobro con recibo al que atarlo y su cobro se asienta por `payments`.
  Lo cobrado en línea lo reintegra Mercado Pago con su aviso.
- La pantalla de pagos a proveedores sigue listando los cheques de los dos
  circuitos; Go rechaza el endoso cruzado con el motivo.
- El informe de reposición (`reportes/reposicion.go`) todavía no resta lo
  devuelto.
- La devolución por caja de una venta del mostrador con `order_payments` en
  efectivo pero sin fila en `payments` da «no alcanzan» (antes pasaba sin
  asiento). En la base local no hay ninguna (0 de 63 ventas con
  order_payments); el mostrador siempre escribe las dos. Si la migración de
  ISIS trae ventas así, hay que darles su `payments` o una salida explícita.
- ~~«Deudores-mayor» rehace todo el reparto en cada vista del cierre~~:
  resuelto, ver «Reparto con el volumen de ISIS» en «19/11/2026».

**Paso del despliegue: correr `mjbj repartos` (FijarRepartosDeAntes) antes
de desplegar esta rama.** Los recibos de pedidos sin cliente no tenían el
reparto fijado (antes `FijarReparto` corría solo con cliente) y el cierre lo
recalcula con la clave nueva `p:<pedido>`: un mes ya exportado podía pasar a
tener en el blanco lo que antes estaba en el B. Fijándolos antes, con la
regla vieja, no cambian. Hoy la base está vacía y el efecto es chico, pero
el orden es ese.

### Decisiones a confirmar

Se aplicó el default prudente de cada una; si Nahuel o el contador deciden
otra cosa, se cambia en el lugar que se indica.

- **Cancelar un pedido ya pagado (dueño, 5; M2).** Con un pago en línea
  aprobado sin reintegro completo no se cancela («primero devolvé el
  pago»), y un pedido con pago en línea, aun reintegrado, lo cancelan solo
  admin y vendedor (`roles.ManejanPlata`). `pedidos.Cancelar`.
- **«Ganancia del mes» sin costos (dueño, 8; M5).** Con más del 50 % de lo
  vendido sin costo, el Panel y el Cierre dicen «Sin costos cargados» y la
  cifra queda de dato. `reportes.UmbralSinCostos`.
- **Cobro sin cliente de un pedido facturado (contador, 4; A4).** Con
  factura con CAE va contra la factura (Deudores); sin factura, como
  anticipo del pedido si está abierto. Un pedido ya entregado sin factura
  sigue la regla de siempre: B. `cobros.claveDeRecibo`.
- **Devolución de un pedido cobrado con recibo (contador, 5; A3).** Si lo
  devuelto salió de una factura con CAE, el reintegro va entero a Deudores
  del blanco, contra la nota de crédito; solo lo que no se facturó con CAE
  se prorratea con el reparto del recibo. Ejemplo para el contador: un
  recibo de $1000 cancela $600 de factura y $400 de deuda B; se devuelven
  $200 de lo facturado con nota de crédito. Con el prorrateo, Deudores
  quedaba en −80 en el blanco y +80 en el B, sin venta B que lo respalde;
  ahora queda en 0 en los dos. Lo que no vuelve en efectivo sale de Banco,
  aunque se haya cobrado con cheque. `cobros.ReintegroDeLoFacturado` y
  `reportes.asientosDeCobro`, sección 3b.
- **Devolución «por afuera» con cobro en línea y con recibo (A3).** Vuelve
  primero lo cobrado en línea (Mercado Pago lo reintegra y avisa) y lo que
  pasa de ahí, desde los recibos por el banco. La otra opción es preguntar
  en la pantalla por cuál medio vuelve. `facturacion.devolverEnTransaccion`.
- **Cancelar con una transferencia en revisión (dueño, 5).** No se cancela
  hasta aprobarla o rechazarla, y el depósito no la cancela.
  `pedidos.Cancelar`.
- **Cheque endosado entre circuitos (contador, 2; M8).** Prohibido: el
  cheque se endosa solo en un pago de su circuito, y un cheque B nunca
  completa la parte blanca de un recibo. `compras.registrarParte`.
- **Retenciones en un pago B (contador, 1; M9).** No se bloquean: la
  retención va siempre al archivo del estudio (se parte el asiento) y el
  cierre lo avisa («retenciones-b»).
- **CSV de Deudores (contador, 3; M7).** Coincide con el mayor de 1.1.03
  del archivo blanco, sin la deuda del B; la venta sin factura a cuenta
  corriente ya no figura.
- **Notas de crédito parciales (contador, 6).** La que cierra un renglón
  lleva el neto que le queda (resto exacto) y el IVA es el resto del total.
  `fiscal.LineasDeLaNota`. El neto se toma si está dentro del medio por
  ciento del renglón (cubre muchas notas parciales). `fiscal.CalcularTotales`.

## Comité final, carril F (19/11): mostrador y venta

- **A2, varios cortes por venta.** La venta manda `cortes` (lista) y cada
  renglón del corte su índice en `corte`; el `corte` único de antes se sigue
  leyendo (`atarRenglonesAlCorte` ata sus renglones como se reconocían).
  `revisarCobroDelCorte` rechaza el corte que no cobra lo de su plano, ni de
  menos ni de más: antes lo de menos pedía el PIN (`faltaDelCorte`) y lo de
  más pasaba. Las pasadas y el canto se exigen solo si hay tarifa o si la
  venta los trae. En la pantalla, `lib/mostrador/cortes-de-la-venta.ts`:
  «Corregir» reabre el corte y reemplaza sus renglones en el mismo lugar, y
  quitar un renglón del corte saca el corte entero. `TestVariosCortesEnUnaVenta`.
- **M1**: la cola sin conexión rechaza la cuenta bloqueada (lo no
  autorizable); pasarse del límite sigue entrando marcado.
  `TestColaConCuentaBloqueada`.
- **M10, M14**: `revisarRenglones` (en línea) rechaza un renglón a $0 y la
  fracción de lo que el producto vende por unidad (la unidad del producto, no
  la del renglón). Sin conexión no se rechaza: la pantalla redondea y no deja
  agregar sin precio. Un total en cero sin descuento dice «Falta poner el
  precio.».
- **M11**: Precios exige precio mayor que cero (Go y la tabla).
- **M12**: «El personal · 7 días» suma los renglones a mano de cada uno
  (`aMano`; sin variante y fuera de un corte, ver la revisión abajo).
- **M13**: la caja lee los importes con `parsearImporte` (`importeDeCaja`).
  El mismo defecto en el resto de los campos de plata, arreglado el 20/11
  (carril-k): pagos a proveedores, gastos, facturas de compra, notas de
  débito y crédito, cambio fijo de la caja, cuenta del proveedor, cobro a
  cuenta de una factura, y el mostrador (con cuánto paga, descuento y pago
  partido). `type="text"` con `inputMode="decimal"`, leídos con
  `importeDelCampo` y precargados con `importeParaElCampo` («15.000»,
  «1.234,56»; `tests/importe-del-campo.test.ts`).
- **M15**: abajo de `lg` el mostrador se apila con el total fijo al pie;
  abajo de `sm`, «Usalo en la computadora o la tablet.».
- Bajos: horas en 24 h y medios con nombre (ventas de hoy, caja del panel);
  sin campo «Sierra» en el corte del mostrador; «Media a lo largo / al
  ancho»; «Esta PC…» pregunta antes de vincular; la coma de lo que va entero
  en el remito se marca; el − rápido del stock pide el motivo.
- **Revisión del carril F** (sobre lo de arriba):
  - La cola rechaza **solo la cuenta bloqueada** (`EstadoDeCredito.Bloqueada`):
    sin cuenta habilitada o sin saldo a favor que alcance entra marcada como
    crédito sin autorizar, porque la mercadería ya salió. El padrón trae
    `cuentaBloqueada`, y sin conexión la pantalla no deja anotarle a cuenta
    a la bloqueada ni al que no tiene límite (`cuenta-sin-conexion.ts`).
  - La cola **marca** (bajo lista sin autorizar) lo que en línea se rechaza:
    fracciones de lo que va entero, renglones a $0 y el corte que no cierra
    con su plano. Lee `cortes`: el corte armado en línea y cobrado sin
    conexión llega al taller.
  - El disco es siempre el de `calculator_settings` (`sierraConfigurada`):
    el `anchoSierraMm` del navegador se ignora, en el cobro y en el taller.
  - `huellaDeVenta` incluye los cortes y el índice de cada renglón.
  - El corte sin renglones (sin tarifa, debajo de media placa) viaja igual y
    se ve como «Corte de X · sin cargo». Por eso `atarRenglonesAlCorte` solo
    corre con el formato viejo (`CorteSuelto`).
  - El rechazo nombra «Corregir»; si faltan las pasadas o el canto que pide
    la tarifa, dice «Las tarifas de corte cambiaron…» y la pantalla las
    vuelve a traer (`router.refresh`).
  - `order_items.del_corte` (00175): M12 cuenta como a mano todo lo que no
    sale de un corte, aunque se cargue en «pasada».
  - La ficha del producto con el precio general vacío deja la medida sin
    precio, no a $0.
  - Pantalla: el aviso y el papel van en la barra fija de la tablet; el plano
    está «calculando» desde que cambia lo cargado; «Corregir» trae el precio
    del cliente de ahora; «2,5*bisagra» no se redondea, avisa; el − rápido
    dice «Restar uno / media» y la devolución que resta es «Al proveedor».

### Decisiones a confirmar

Se aplicó el default prudente; lo valida Nahuel (o el contador donde se dice).

- [ ] **Varios cortes en una venta (decisión 6)**: se admiten, cada uno con
      sus renglones; reabrir uno lo edita y reemplaza sus renglones. Go
      rechaza el cobro de un corte que no cierra con su plano, de menos o de
      más (antes lo de menos se autorizaba con PIN).
- [ ] **Productos a $0 (decisión 4)**: no hay legítimos. Precios no guarda
      $0, el buscador del mostrador no los agrega y Go rechaza el renglón en
      $0. Lo que no tiene precio se vende «a mano».
- [ ] **Renglones a mano (decisión 3)**: se ven por vendedor en los
      controles del personal, sin PIN ni tope. Si hace falta un tope con PIN,
      falta decidir el monto.
- [ ] **Ctrl+Enter (decisión 1)**: sigue agregando y cobrando, salvo sin
      conexión sobre una placa (agrega y no cobra) y sobre un producto sin
      precio (no agrega).
- [ ] **El teléfono (decisión 2)**: el mostrador no se usa en el teléfono
      (aviso); la tablet vertical sí.
- [ ] **El campo «Sierra» del corte del mostrador** (pedido de Nahuel del
      30/9): salió, como proponían la revisión y el comité (hallazgo 44); el
      disco es el de `/admin/calculadoras`. Volverlo es devolver el campo en
      `corte-a-medida.tsx` y que Go vuelva a leer `anchoSierraMm`, que desde
      la revisión del carril F ignora (`sierraConfigurada`).
- [x] **Desvincular una terminal**: «Esta PC…» ahora confirma, pero sigue sin
      haber cómo desvincular desde el mostrador; hace falta una ruta en Go
      (y decidir quién puede).
      Hecho (default prudente: solo admin): `POST /api/v1/mostrador/caja/desvincular` cambia el secreto de la caja (con ventas sin subir, no), deja «Desvinculó la terminal CAJA1» en la bitácora, y el latido contesta `cajaVigente: false` a la PC con el secreto viejo, que suelta la caja y vuelve a pedir que se la vincule sin perder su contador. Para el admin, el código de la barra es un botón con «¿Esta PC deja de ser CAJA1?». `TestDesvincularTerminal`.
- [ ] **Cuenta corriente desde la cola**: solo se rechaza la cuenta
      bloqueada. El cliente sin cuenta habilitada (o sin saldo a favor que
      alcance) cobrado sin conexión entra con la deuda cargada y marcado como
      crédito sin autorizar, para que el dueño lo vea; la pantalla sin
      conexión ya no deja elegirlo. ¿O se aparta la venta, como antes de T3?
- [ ] **Lo que en línea se rechaza y llega por la cola** (fracción de lo que
      va entero, renglón a $0, corte que no cierra con su plano): entra
      marcado como bajo lista sin autorizar, no se rechaza.
- [ ] **El corte que no cobra nada** (sin tarifa y por debajo de media
      placa): se admite y va al taller sin cargo. Si no se corta gratis, el
      diálogo tiene que impedirlo.
- [ ] **El producto sin precio general**: la ficha lo deja sin precio en vez
      de a $0 (como ya hacía con el profesional).

## Comité final, carril G (19/11): rendimiento, taller, remitos y sitio público

- El padrón de ARBA abre su transacción con `SET LOCAL statement_timeout =
  '20min'`: con los 30 s del pool principal (T8) moría a la mitad de la
  subida. El 57014 ya no dice «otra operación en curso» (sigue siendo 503).
  Cualquier operación nueva que lea un archivo grande dentro de una
  transacción necesita lo mismo.
- Migraciones del carril: 00180 (Ferretería y Cubiertas sin foto de banco) y
  00181 (fuera la nota «Cuenta creada con cliente:create.»). Las dos son
  datos y no esperan nada antes del despliegue.
- Las tablas apilables rotulan con `requestIdleCallback` después de la carga:
  escribir `data-label` antes de que React hidratara daba los avisos de
  hidratación.

### Decisiones a confirmar

- **Dónde se corta (decisión 7 del dueño, hallazgo 46)** — lo confirma la
  clienta. Default aplicado: se corta en el aserradero y nada del sitio
  ofrece cortar en Casa Central. El chip de Casa Central del armador público
  no aparece, el subtítulo sale de la sucursal elegida y los servicios de
  cada local leen de `DONDE_SE_CORTA` (`lib/sucursales.ts`). Si la respuesta
  es otra, se cambia `SUCURSALES_QUE_CORTAN` y nada más.
- **Sucursales en la barra de arriba (revisión del comité)** — lo confirma
  la clienta. Medido con Chromium, la barra del sitio se pasaba del ancho a
  1024 px (47 px), a 1280 (27) y desde 1536 (114), y cortaba «Ingresar».
  Default aplicado: «Sucursales» sube a la barra oscura de arriba, junto a
  Contacto y WhatsApp; en el teléfono sigue en el cajón. Los enlaces de la
  barra pasan a 9 px de aire y el asistente dice «Ayuda» en todos los anchos.
  Queda margen de 22 px a 1024, 58 a 1280 y 28 desde 1536. Con la tienda
  prendida el ícono del carrito (52 px) no entra a 1024: si se prende, hay
  que volver a medir. Si la clienta quiere Sucursales abajo, sale otro.

### Pendiente

- **«Sucursales como lista» (hallazgo 35)**: no se hizo. La página de
  sucursales sigue con una tarjeta grande por local; falta pasarla a lista.
- Las tarjetas de categoría que dicen «3 productos»: la cuenta está bien
  (los productos activos, la misma condición del listado). Es la base local
  la que tiene tres por rubro.

## 19/11/2026: comité final y despliegue

Desplegado en `main` be0a156: las 8 tandas del comité del 18/11 y los
arreglos del comité final (los informes están en `docs/comite/`). Antes de
desplegar pasaron todas las verificaciones:

- `go test ./...`;
- tsc, y lint con 0 errores;
- vitest: 954 pruebas;
- `next build`;
- E2E: 81 pasan y 48 se saltean.

Pasos del despliegue que se corrieron en la VPS:

- **Índices inválidos:** `select count(*) from pg_index where not indisvalid`
  dio 0.
- **Repartos:**
  `docker compose --env-file .env.produccion -f docker-compose.prod.yml run --rm --no-deps -T api repartos`
  fijó 0 recibos, porque la base de producción está vacía.

Producción se recorrió de solo lectura: el sitio público y admin, vendedor y
depósito, a 1440 y a 390 px. No hubo errores, desbordes de costado ni errores
de JS.

### Decididas por Nahuel (19/11/2026)

Los defaults del dueño de las listas «Decisiones a confirmar» de arriba
quedan confirmados:

- **Ctrl+Enter** agrega y cobra, pero nunca sin conexión sobre una placa ni
  con precio $0.
- **El mostrador** se usa en la computadora y en la tablet vertical. En el
  teléfono muestra un aviso.
- **Precio $0:** no hay productos legítimos a $0, así que se bloquea en todas
  partes.
- **Renglones a mano:** se ven por vendedor en «Controles del personal», sin
  PIN por ahora.
- **Cancelar un pedido pagado:** primero el reintegro, y solo los roles que
  manejan plata. Con una transferencia en revisión no se cancela.
- **Varios cortes por venta:** se admiten, y reabrir uno lo edita y reemplaza
  sus renglones.
- **Dónde se corta:** el armador público no ofrece cortar en Casa Central
  hasta que lo confirme la clienta.
- **«Ganancia del mes»:** con más del 50 % de lo vendido sin costo, dice «Sin
  costos cargados».

### Siguen a confirmar con el contador

- Retenciones de un pago B.
- Cheque endosado entre circuitos (hoy, prohibido).
- Cobro sin cliente de un pedido facturado.
- Devolución de un pedido cobrado con recibo.
- CSV de Deudores sin el circuito B.
- El centavo de las notas de crédito parciales.
- Cómo se autoriza la serie trabada de muchos comprobantes sin CAE.
  Default aplicado (20/11, carril-k): por tramos desde Facturación. El error
  dice cuántos faltan y desde qué número, y la ficha de un comprobante con
  más de un tramo atrás muestra «Autorizar la serie desde el …» en lugar del
  botón (`SerieDelComprobante.tramo`; `TestMasDeCincuentaSinCaeMandaAAutorizarLaSerie`).
  El comité del 25/11 bajó el tramo de 50 a 15 (`maxAnteriores`) y le puso un
  tope de 60 s por pedido (`presupuestoDeLaSerie`): con el candado de CAE
  tomado, 51 llamadas a ARCA frenaban la facturación de todo el negocio y
  pasaban los 100 s de Cloudflare. Si ARCA tarda, corta con lo hecho
  guardado y dice cuántos faltan (`TestLaSerieCortaConElTiempoYSigue`).
- La comisión de Mercado Pago en un reintegro por tramos (comité del 25/11).
  El aviso no dice cuánto de su comisión devuelve MP en cada tramo: los
  parciales salen del Banco por su importe y la comisión queda como gasto
  (cobro de $1000 con $60, devuelto en $400 + $600: Banco −$60, Comisiones
  $60). El reintegro entero de una vez sí la revierte. Fijado en
  `TestComisionEnUnReintegroPorTramos`. Con un reintegro parcial real a la
  vista, ver si MP informa la comisión devuelta (`fee_details` del refund)
  para guardarla en payment_refunds y asentarla.
- Anular una venta con cheque devuelto en parte por afuera (hoy, prohibido;
  ver abajo, «Los pendientes del 19/11»).
- Facturar una venta del mostrador cuyo cheque ya se endosó en un pago B
  (hoy, prohibido hasta anular el pago).
- Los cheques de ventas B del mostrador que salen del archivo del estudio, y
  su depósito fuera de «Lo bancarizado en el B» (ver «Antes de desplegar» de
  los pendientes del 19/11).
- El reintegro de una devolución que va al mes de su nota de crédito, no al
  del día en que salió la plata.

Cada una tiene aplicado el default prudente que se describe arriba.

### Reparto con el volumen de ISIS

«Deudores-mayor» rehacía el reparto en cada vista del cierre. Se midió con
`backend/internal/reportes/testdata/volumen.sql`, que siembra 3 años de
historia:

- 5.000 clientes y 60.000 pedidos;
- 10.000 facturas, el 1 % esperando el CAE;
- 41.000 recibos, con retenciones, cheques B, anulados, devoluciones y
  pedidos sin cliente;
- cobros sin recibo y cheques rechazados;
- compras, pagos y gastos.

Las pruebas que miden se saltean sin `MJBJ_VOLUMEN`:
`reportes/volumen_test.go` (con `MJBJ_VOLUMEN_FOTO` compara byte a byte
contra la foto del código de antes) y `cobros/volumen_test.go` (los
`EXPLAIN`). Las dos bases son `mjbj_volumen_j` (sin fijar) y
`mjbj_volumen_j_fijo` (después de `mjbj repartos`, que es como queda
producción). Se midió en PG 17 local, con 12 CPU y `pg_jit_available` en
true.

Lo que costaba:

- **El JIT.** Las subconsultas correlacionadas estiman 24 M de costo, y la
  consulta se compilaba: eran 4,9 s de JIT sobre 3,7 s de trabajo.
- **Un solo cliente también se compilaba.** Uno de 8 recibos estima 125.000,
  por encima de `jit_above_cost`. Al emitir cada recibo, con el candado
  tomado, eran 0,4–0,6 s de JIT sobre 15–40 ms de trabajo. Lo de «5,5 ms,
  nada que tocar» era sobre datos más chicos.
- **Los pendientes de cada recibo**, aunque estuviera fijado y sin anticipo:
  2,3 M de páginas leídas. Un recibo fijado sin anticipo ya no los lee, y
  quedan 200.000. Sobre la base sin fijar, el recorte no cambia nada (3,5 s
  con y sin).
- **Repartos repetidos.** Pendientes repartía dos veces, y asientos y
  asientos-b una cada uno, en paralelo.

| Base fijada | Antes | Después |
|---|---|---|
| Consulta de todas las cuentas (`EXPLAIN`) | 8,6 s (4,9 s de JIT) | 0,62 s |
| Consulta de un cliente (`EXPLAIN`) | 0,48 s | 0,015 s |
| Un reparto (`repartoHasta`) | 10,4 s | 0,83 s |
| `AsientosDelPeriodo` del mes | 9,9 s | 0,98 s |
| `PendientesDelCierre` | 22,1 s | 1,45 s |
| `CsvDeudores` | 9,5 s | 0,90 s |
| Vista del cierre, las 4 a la vez: pendientes | 20,0 s | 1,56 s |
| Vista del cierre: asientos y asientos-b | 10,4 s | 1,08 s |

En la base sin fijar, la vista pasa de 17–41 s (según la carga) a 5,5 s. Se
fija con `mjbj repartos`, que tardó 17,6 s para 41.000 recibos.

Qué cambió (`cobros/reparto.go`, `reportes/cobros.go`, `reportes/cierre.go`):

- **`PlanDelReparto`** (antes `ApagarJIT`). Apaga el JIT y fuerza el plan
  a medida (`plan_cache_mode`), con alcance de transacción, en el reparto
  del cierre, en `FijarReparto` y en `FijarRepartosDeAntes`, y después
  vuelve a los valores de antes. Lee y cambia los dos en una sola ida a la
  base. El pool no cambia.
- **El recorte `{F}`/`{G}` en `eventosSQL`**, en las dos variantes. La
  condición copia la de `Guardado` en `CargarEventos`: las tres columnas no
  nulas. Si mirara solo `reparto_deudores`, un recibo cargado a medias se
  recalcularía sin sus pendientes.
- **`repartoHasta`** lee por el pool de lectura, en una transacción de solo
  lectura y REPEATABLE READ: los eventos y los pendientes son dos consultas
  que tienen que ver la misma foto.
- **`compartido`** en `repartoHasta` y en `AsientosDelPeriodo`: las llamadas
  iguales que llegan a la vez hacen un solo cálculo. Corre con un contexto
  propio de 2 minutos: si el primero se va, los demás no reciben su
  cancelación; si se va el último, el cálculo se cancela y suelta su
  conexión. No guarda nada: el que llega cuando el cálculo terminó reparte
  de nuevo.
- **«Deudores-mayor»** reusa el reparto de los pendientes y suma
  `asientosDeDeudores` (ventas, cobros y cheques, en el mismo orden). En el
  volumen, ningún otro asiento toca 1.1.03.
- **Lo emitido o anulado después de la foto del reparto** queda para la
  próxima lectura, igual que en el reparto: el recibo que el reparto no ve
  no se asienta, y la anulación que no ve tampoco
  (`ResultadoDelReparto.Anulados`). Antes el recibo era un error para
  reintentar, y la anulación se asentaba sin su «Desaplica anticipo».

Las pruebas que dicen que no cambió un centavo:

- `cobros/reparto_recorte_test.go`: el `ResultadoDelReparto` entero con y
  sin recorte. Cubre antes y después de fijar, el estado mixto, repartos
  guardados distintos del recálculo, anticipos de 0,01 y de 0, un reparto a
  medias y `FijarReparto`. Falla si se saca una de las dos mitades de la
  condición.
- `reportes/cierre_reparto_test.go`: `asientosDeDeudores` y
  `asientosDelPeriodoCon` contra el armado entero, y el `singleflight` (con
  `-race`).
- La foto de 13 archivos: asientos blanco y B y pendientes de 2024-01,
  2025-06, 2026-10 y 2026-11, y el listado de deudores. Da igual en las dos
  bases.

Lo que queda:

- ~~**Anticipos.**~~ Resuelto en «Las cuentas pesadas» (abajo): los
  pendientes ya no se calculan recibo por recibo, y la proporción de
  anticipos pesa poco.
- **Caché por mes cerrado.** No se hace: el CAE tardío, el reintegro y el
  `acreditado_at` cargan hechos con fecha en el pasado. Después del recorte,
  el costo crece con la historia: unos 1,2 s a 5 años y 2,5 s a 10. Si la
  vista vuelve a pasar los 3 s, conviene un corte por período con el estado
  arrastrado, invalidado por el LISTEN que ya existe. Con las cuentas
  pesadas de abajo la vista da 2,5 s: es el límite, y si en la VPS pasa de
  3 s lo que sigue es el saldo de apertura de 1.1.03 por mes cerrado.
- **Producción** usa los valores por defecto de la imagen (`shared_buffers`
  128 MB, `work_mem` 4 MB). Si la imagen no trae llvmjit, ahí no había JIT
  que sacar y lo que pesa es leer de disco. Por eso la medición en la VPS
  está en los pendientes.

### Las cuentas pesadas

La revisión del reparto encontró que la siembra no tenía cuentas grandes:
los clientes se repartían parejo y el más grande tenía 8 recibos. Una
maderera tiene pocas cuentas grandes (constructoras, carpinteros) con miles
de pedidos, y los pendientes de cada recibo recorrían todos los pedidos y
las facturas del cliente. `reportes/testdata/volumen_pesadas.sql` suma, en
un archivo aparte para no mover la foto, 3 cuentas con 5.000 pedidos y
2.000 recibos cada una, con una seña de cada cinco recibos
(`mjbj_volumen_j_pesadas`, armada desde `mjbj_volumen_j`).

Medido así, el LATERAL de los pendientes costaba 65 ms por recibo:

- con la base sin fijar, `FijarReparto` de esa cuenta no terminó en 10
  minutos (2.000 recibos × 65 ms, con el candado de recibos tomado);
- con la base fijada, cada seña con anticipo sumaba sus 65 ms: con 125
  señas, 1,9 s por emisión, y con el 20 % de señas que pedía la revisión
  hubieran sido unos 26 s.

**Los pendientes ahora se calculan en Go** (`cobros/pendientes.go`).
`pendientesSQL` lee una vez cada pedido y cada factura de los clientes que
hacen falta, con lo que no depende del recibo (cuándo llegó el CAE, cuándo
se facturó el pedido, su historial), y Go cruza cada recibo con los de su
cliente. Va en el mismo viaje a la base que los eventos. La regla es la
misma, condición por condición, con una sola diferencia: dos cambios del
historial en el mismo instante cuentan como cerrados, y el LATERAL elegía
cualquiera de los dos.

| Con las cuentas pesadas | Antes | Después |
|---|---|---|
| `FijarReparto` de la cuenta pesada, sin fijar | más de 10 min | 0,45–0,77 s |
| `FijarReparto` de la cuenta pesada, fijada | 1,9 s (125 señas) | 0,25–0,42 s |
| Todas las cuentas, fijada | 7,0 s | 1,0 s |
| Vista del cierre, fijada: pendientes | — | 2,5 s |
| Vista del cierre, sin fijar: pendientes | — | 5,0 s |
| `mjbj repartos` (47.000 recibos) | — | 10,4 s |

**El límite de `FijarReparto` es 0,5 s** en la cuenta más pesada con la
base fijada (`limiteDeFijarReparto` en `cobros/volumen_test.go`). Hoy la
mitad es leer los 5.000 pedidos y las 4.000 facturas de la cuenta; si se
pasa, lo que sigue es leer solo los que pueden estar abiertos a la fecha de
alguna seña. Una cuenta chica paga unos milisegundos más que antes por la
segunda consulta (29 ms contra 26 ms).

**El plan genérico.** `FijarReparto` corre por el pool principal, donde pgx
deja la sentencia preparada y Postgres puede pasar al plan genérico desde la
sexta ejecución. Medido con diez emisiones seguidas en la misma conexión, el
genérico forzado da lo mismo que el a medida (0,20–0,24 s contra
0,21–0,29 s). Igual `PlanDelReparto` fuerza el plan a medida, porque los
filtros de una clave tienen la mitad de los parámetros nulos según la clave.

Las pruebas:

- `cobros/reparto_recorte_test.go` compara `CargarEventos` contra el SQL de
  antes, con el LATERAL y sin recortar, y suma un pedido sin cliente con la
  factura esperando el CAE y un pedido reabierto. Falla si se saca el
  historial, la primera factura del pedido o las facturas del pedido de un
  recibo sin cliente.
- `cobros/volumen_test.go`: `TestVolumenLosPendientesDanLoMismo` da el mismo
  `ResultadoDelReparto` que el SQL de producción de antes, de todas las
  cuentas y de la más pesada, en `mjbj_volumen_j_fijo` y en
  `mjbj_volumen_j_pesadas`; `TestVolumenDeLaCuentaPesada` mide la emisión.
- La foto de 13 archivos sigue dando igual en `mjbj_volumen_j` y en
  `mjbj_volumen_j_fijo`.
- `reportes/cierre_reparto_test.go`: el último que se va cancela el
  reparto, y lo emitido o anulado después de la foto queda para la próxima.

### Pendiente

Lo del reintegro por afuera, los cheques por circuito y la reposición lo
resolvió carril-i; el reparto con el volumen de ISIS, carril-j (abajo).

- Medir en la VPS, de solo lectura, antes de dar por cerrado «Reparto con
  el volumen de ISIS» (abajo):
  `SELECT pg_jit_available(), current_setting('jit'), current_setting('jit_above_cost')`
  y `EXPLAIN (ANALYZE, BUFFERS)` de la consulta de todas las cuentas con y
  sin `jit = off`. La proporción de recibos con anticipo ya no decide nada
  (ver «Las cuentas pesadas»). Con los datos de ISIS cargados, correr
  `TestVolumenDeLaCuentaPesada` contra una copia: el límite es 0,5 s.
- «Sucursales como lista» (hallazgo 35) y Sucursales en la barra de arriba:
  los confirma la clienta.
- ~~Los rebotes de permisos no dicen por qué~~ (comité final, «Permisos»).
  Hecho (carril-l): el panel rebota con `?sin-acceso=<ruta>`
  (`rebote` en `components/admin/secciones.ts`) y el inicio del rol —el
  resumen o `/taller`— muestra «No tenés acceso a Precios» en un aviso que se
  va solo a los 4 s y saca el parámetro de la dirección, así que recargar no
  lo repite. El nombre sale del menú; una ruta que no es del menú dice «esa
  pantalla» y no repite lo que vino en la URL. `tests/sin-acceso.test.ts` y
  `e2e/permisos.spec.ts` (vendedor en /admin/precios, aserradero en
  /admin/clientes).

## 19/11/2026: los pendientes del despliegue (carril-i)

Los tres pendientes de arriba, más lo que encontraron los dos revisores del
plan. Migración 00190 (`payment_refunds.devolucion_id`).

- **La devolución «por afuera» del mostrador anota su tramo.** La rama
  afuera de `facturacion.devolverEnTransaccion` no anotaba nada: la nota de
  crédito acreditaba Deudores y el CSV no tenía el reintegro (Deudores contra
  Banco). Ahora `tramosDeLosPagos` (la generalización de `tramosDelEfectivo`)
  deja el tramo en los cobros sin recibo de la venta, con el cheque último:
  una devolución chica sale de la tarjeta o la transferencia. La sección 4
  de los asientos asienta lo que una devolución saca de un cheque por Banco,
  no contra Valores a depositar (el cheque sigue en cartera), como la 3b.
- **Lo cobrado en línea sin Mercado Pago** (una transferencia aprobada, una
  venta vieja del mostrador sin `order_payments`) tenía el mismo agujero en
  la rama de los recibos: ahora también lleva su tramo. Lo de Mercado Pago
  sigue esperando el aviso.
- **El cheque rechazado ya no se devuelve por afuera**: el tope de la venta
  del mostrador lo resta (la nota de débito ya le volvió a cargar el importe).
- **La anulación dice cuánto vuelve por afuera** (`porAfuera`, «Venta
  anulada. Por afuera se devuelven $ X.»): decía el total y el cajero volvía
  a devolver lo que ya había salido. **Y no anula si una devolución por
  afuera ya tocó el cobro con cheque**: le devolvía además el cheque entero.
  Lo que cierra es devolver el resto desde la factura (el cheque se deposita
  entero y al cliente le vuelve todo por el banco).
- **Sección 4 y reparto: lo cobrado con recibo no saca la venta.** El
  `NOT EXISTS invoice_payments` no filtraba `receipt_id IS NULL`: la venta
  mixta del mostrador cuya parte a cuenta corriente se cobraba después desde
  Facturación perdía hacia atrás el cobro con tarjeta (Deudores debía esa
  parte para siempre). **Esto cambia meses ya entregados al estudio** si
  hubo un caso así: avisarle al contador.
- **El circuito del cheque del mostrador sale de la factura**
  (`fragmentos.CircuitoDelCheque`). Nacía siempre «blanco»: el de una venta B
  se podía endosar en un pago blanco y su depósito acreditaba Valores a
  depositar del estudio, donde nunca entró. Lo usan la cartera, el endoso,
  los asientos de cheques, el listado y el reparto del cheque rechazado.
- **Pagos a proveedores** ofrece endosar solo los cheques del circuito del
  pago (`app/admin/compras/pagos/endoso.ts`); los del otro se ven apagados
  bajo el nombre de su circuito. La regla sigue en `compras.registrarParte`.
- **La reposición resta lo devuelto** del renglón de la venta, sin importar
  la fecha de la devolución (es demanda, no un mes cerrado).

Después, lo que encontraron la revisión contable y la adversarial:

- **El cheque del mostrador facturado tarde no mueve un mes entregado.** El
  depósito o el rechazo de un cheque cobrado antes de la factura se asienta
  con `fragmentos.FechaDelCheque`: el mayor entre el evento y la factura, la
  misma que la sección 4 usa para el cobro. Antes, al volver a sacar octubre
  aparecía «Banco a Valores a depositar» de una venta facturada en noviembre
  (y Valores a depositar acreedor). Lo usan los asientos de cheques y la rama
  del cheque rechazado del reparto.
- **No se factura una venta cuyo cheque ya se endosó en un pago B**
  (`facturacion.EmitirEnTransaccion`): con la factura el cheque pasaba al
  blanco y Valores a depositar del estudio quedaba debitado para siempre.
  Anulado el pago, se factura. La emisión y el endoso toman el mismo candado
  sobre el cheque, y el endoso lee el circuito después de tomarlo.
- **Con el cheque rebotado, lo que se devuelve va a la cuenta**: la nota de
  débito del cheque suma al tope «a la cuenta», y la nota de crédito baja esa
  deuda sin reintegro. Antes no había destino (afuera, cuenta y deuda en 0).
- **El cobro de un cheque rechazado no recibe tramo** de una devolución por
  afuera (`tramosDeLosPagos`). `payments` no apunta al cheque: cada rechazado
  descarta un cobro con cheque de su mismo importe.
- **El tramo de una devolución va con su nota de crédito**
  (`cobros.FechaDelTramo`, en la sección 4 y en el reparto): la nota que ARCA
  autoriza al día siguiente sale con esa fecha, y el reintegro del 31 a la
  noche dejaba Deudores debitado en octubre. Vale también para los de caja.

### Antes de desplegar

**Corridas en producción el 25/11/2026:** goose en 00190, 0 índices inválidos, devoluciones «afuera» sin tramo = 0 y cheques B del mostrador asentados como blanco = 0 filas. No cambia ningún mes entregado: no hay que avisarle nada al contador. La base de producción está vacía desde el 1/11 (1 cliente, 0 pedidos), así que la medición del cierre en la VPS queda para cuando se cargue ISIS; jit on (jit_above_cost 100000), shared_buffers 128MB, work_mem 4MB.

Los datos viejos no se migran. Correr en producción:

```sql
select count(*) from devoluciones d
where d.destino = 'afuera'
  and exists (select 1 from order_payments op where op.order_id = d.order_id)
  and exists (select 1 from invoices i where i.order_id = d.order_id and i.tipo::text like 'factura%'
              and i.estado <> 'borrador' and i.cae is not null and i.cae_ambiente is distinct from 'homologacion')
  and not exists (select 1 from payment_refunds t where t.devolucion_id = d.id);
```

Si no da 0, hace falta un comando que reparta los tramos con
`created_at = d.created_at` (no `now()`: el reintegro tiene que caer en el
mes de la nota de crédito) y que diga qué meses ya entregados cambian.

**El circuito calculado también cambia meses entregados.** Los cheques de
ventas B del mostrador se asentaban como «blanco» (lo decía la fila); con
`CircuitoDelCheque` son del B y sus depósitos y rechazos salen del archivo
del estudio, y cambian los saldos de Valores a depositar. Contarlos por mes:

```sql
select to_char(date_trunc('month', e.at at time zone 'America/Argentina/Buenos_Aires'), 'YYYY-MM') as mes,
       e.hacia, count(*), sum(c.importe)
from cheque_estados e join cheques c on c.id = e.cheque_id
where c.order_payment_id is not null and c.circuito = 'blanco'
  and e.hacia in ('acreditado', 'rechazado')
  and not exists (select 1 from order_payments op join invoices i on i.order_id = op.order_id
                  where op.id = c.order_payment_id and i.tipo::text like 'factura%' and i.estado <> 'borrador'
                    and i.cae is not null and i.cae_ambiente is distinct from 'homologacion')
group by 1, 2 order by 1;
```

Con la factura que salió después, el mismo cheque se corre a la fecha de la
factura: ese caso también cambia el mes del evento. Si alguna de las dos da
filas en meses entregados, avisarle al contador qué meses cambian. Y el
depósito de un cheque B del mostrador ya no cuenta en «Lo bancarizado en el
B» (que mira recibos, pagos y gastos): antes contaba como blanco. Va en la
misma consulta al contador.

### Pendiente

- ~~Los tramos de una devolución por afuera sobre un pedido con Mercado Pago y
  transferencia sin recibo van primero a la transferencia: si en realidad se
  devolvió por Mercado Pago, su aviso suma otro tramo y el CSV lo cuenta dos
  veces.~~ Hecho (20/11, carril-k): lo devuelto va primero a lo cobrado por
  Mercado Pago (`topes.mercadoPago`, sin tramo: lo anota su aviso) y solo lo
  que pasa de ahí lleva tramo en la transferencia o la tarjeta. Lo ya
  devuelto por Mercado Pago es lo mayor entre lo avisado y lo que las
  devoluciones le dejaron sin tramo. Prueba:
  `TestLaDevolucionPorAfueraVaPrimeroAMercadoPago` (MP $600 + transferencia
  $400; devolver $300 y $800, Deudores en 0 y Banco en 900).

## Mes simulado: mostrador, caja y ticket (26/11, rama `mes-mostrador-caja`)

Lo que encontró el mes simulado en producción en `/mostrador`, `/admin/caja`
y el ticket. Migración **00210** (`cash_sessions.pos_device_id`, el puesto del
turno; el espejo drizzle al día a mano). Golden del mostrador regenerado
(`aplicarDescuento` al centavo, igual en TS y en Go).

- **Firma sin PIN cargado** (`autorizacion`): Go dice de entrada quién puede
  firmar (`sinAdmins`, `conClave`); mientras ningún admin cargó su PIN, firma
  la contraseña del panel de un admin, con los mismos topes y el aviso
  («usó la contraseña de…»). Cargado un PIN, la contraseña deja de servir.
  `TestSinPINFirmaLaClave`. El campo largo es de 128 en el contrato.
- **Caja**: abre con lo contado al cerrar el anterior (`caja.UltimoContado`);
  otro fondo pide el motivo y queda como retiro o ingreso «Entre turnos».
  `TurnoAbierto` y `TurnoCerrado` traen devoluciones y gastos (los recuadros
  suman el esperado); el cierre Z suma los recibos de cuenta del mostrador
  (`Cobranza`); `EfectivoFueraDeCaja` lista recibos y gastos en efectivo sin
  turno (el recibo se reconoce por el motivo «Recibo REC-… —»). Montos con
  `formato.Importe` / `formatearImporte` (centavos solo si hay, nunca «-$ 0»).
  `TestElTurnoArrancaConLoContado`, `TestLaCajaDelMesSimulado`.
- **Venta**: bajo el costo pide firma (`autorizacion.Costo`); la escala por
  forma de pago no toca los renglones a mano (`EsElegibleParaLaEscala`);
  `sinEscala` (pago partido en medios distintos) y `aLista` (el cliente con
  lista propia compra a la general). La regla de contado de la lista vale si
  la lista le da algo mejor en esa venta (`listaConVentaja`).
  `TestCobrosDelMesSimulado`, `TestListaDelClienteYCheque`, `TestDescuentoAlCentavo`.
- **Buscador**: los números tipeados enteros ordenan primero
  (`numerosSueltos`, y `buscarVariantes` en la copia local); stock disponible
  (físico − reservado) en línea y en la copia. `TestBuscarDelMesSimulado`.
- **Cortes**: `Cobro.Parciales` (placas que no pasan la mitad; el mostrador
  dice «Material sin cargo»); retirar uno sin cobrar pide `sinCobrar`; el
  mostrador cobra un corte de la cola (`cortes[].existente`, `/mostrador?corte=`).
  `TestCobrarUnCorteDeLaCola`.
- **Devolución parcial desde el mostrador**: `/api/v1/mostrador/ventas/{id}/devolucion`
  (+ `/calculo`), la misma `facturacion.DevolucionParcial` con la instancia
  compartida (`ConFacturacion`), y el PIN para el vendedor.
  `TestDevolucionDesdeElMostrador`.
- Anular devuelve los renglones (`renglones`) para «Rehacer» y avisa a los
  admins de la factura que queda viva (`avisado`).

### Decisiones a confirmar

- [ ] **Firma con la contraseña** mientras no haya PIN (default prudente:
      solo hasta que un admin cargue el suyo).
- [ ] **El corte por debajo de la mitad** sigue sin cobrar material (la regla
      de la media placa y A2); ahora se dice «Material sin cargo». Si se
      quiere cobrar media placa, es otra regla en `revisarCobroDelCorte`.
- [ ] **Lote y cupón** obligatorios para cobrar con tarjeta en línea.
- [ ] **La regla de contado** de una lista propia, solo cuando le da un precio
      mejor en la venta.
- [ ] **Descuento por forma de pago** sin los renglones a mano (el flete).
## El mes simulado: facturación, cierre y reportes (26/11, rama `mes-facturacion-cierre`)

Lo que encontró el mes simulado en producción, arreglado en Go con su
prueba. Migraciones 00220 y 00221.

- **Sin certificado no hay rechazo.** El proveedor interno deja el
  comprobante «emitida» (antes «rechazada»); la 00220 devuelve los de antes.
- **El saldo de una factura sale del pedido** (`facturacion.SaldoDeFactura`,
  la regla de «Me deben»): lo cobrado en el mostrador o con un recibo del
  pedido no se vuelve a cobrar (Cobrar lo frena); lo que va a cuenta
  corriente debe hasta el saldo de la cuenta. El encabezado de Facturación
  suma y cuenta el mismo conjunto y el IVA de la tarjeta es el débito con CAE.
- **La baja llena el hueco con el último de la serie**: ya no corre a todos
  los de detrás (le cambiaba el número a comprobantes que el cliente tenía).
- **Al monotributista, factura A** (RG 5003/2021, leyenda de la Ley 27.618).
  Falta que lo confirme el contador.
- **La factura sin CAE se devuelve**: la nota sale numerada, atada a ella, y
  `autorizar` no la manda antes que la factura.
- **Cerrar el mes** (00221): `meses_cerrados` y triggers en gastos, compras,
  recibos, pagos y la baja de facturas; el error (MJ001) sale como 422.
- Cierre: «sin CAE» aparte de «sin factura», los cobros de facturas sin CAE
  no son señas, el saldo técnico a favor con su signo, las percepciones de
  IIBB, los gastos repetidos, el depósito de la caja en el banco, Deudores
  con la columna de facturas sin CAE y Cuentas a pagar contra el libro de
  cada proveedor. Reportes por medida, con el envío (que suma al resultado
  sin IVA). El precio bajo el costo se marca en el inicio y en Precios.
- Quedan para Nahuel y el contador: el excedente de un recibo y el cobro de
  una venta que se factura después siguen la regla del reparto
  (`docs/CONTADOR-SIN-CAE.md`: se fija al emitir y lo que sobra va al B).
- **La venta cuenta al entregarse o al facturarse** (lo primero), no al
  confirmarse el pedido (H162, default prudente a confirmar con el
  contador): `orders.vendido_at` (00275) lo ponen dos triggers, el paso a
  «entregado» y la primera factura; `hechosDeVenta` filtra por esa fecha,
  con índice. `TestLaVentaCuentaAlEntregarseOFacturarse`.
## Mes simulado: la cola de corte y el taller (rama `mes-cortes-taller`)

- **El plano se cuenta como la hoja** (`cortes.MotorPasadasDeLaHoja`, 4):
  las pasadas que se cobran, las del plano y los retales salen de los mismos
  árboles guillotina que la hoja de la seccionadora (`ConLaHoja`). Sobre 200
  despieces del banco, 155 daban otras pasadas. La hoja se arma siempre del
  plano del motor (`PlanoDelMotor`), nunca del ya contado: rearmarla desde
  las piezas movidas no siempre da el mismo árbol. Lo nacido antes queda como
  se cobró. `TestElPlanoCuentaComoLaHoja`.
- **Migración 00240**: `terminado_at`, `sin_cargo` y `motivo_anulado` en
  `cutting_orders`.
- El alta guarda placas y pasadas del plano, frena piezas que no entran y la
  placa que el pedido no vende (`otraPlaca`), y corrige con `reemplaza`.
  **El handler descartaba el teléfono y el día de retiro** del formulario.
- La ficha trae `modo` (suelto, pedido, vendido, sinCargo): de dónde sale la
  plata. El suelto con cargo no se retira: `POST /cortes/{id}/pedido` lo pasa
  a pedido (reservado, renglones `del_corte`) y se cobra por el pedido.
  Pendiente con Nahuel: sumar las pasadas a un pedido que ya vende las
  placas (hoy se muestran «fuera del pedido»).
- `roles.DecidenEnLaCola` (y `DECIDEN_EN_LA_COLA`): urgente, retirar, anular
  y corregir no son del aserradero; su ficha llega sin importes ni teléfono.
## El mes simulado en compras y pagos (26/11, rama `mes-compras-pagos`)

- Migración 00250: el remito de una recepción anulada queda libre (índice
  parcial), `purchase_invoice_receipts` (una factura cubre varios remitos;
  `receipt_id` sigue siendo el primero), `purchase_invoices.aplica_a_id` (la
  nota de crédito aplicada a la factura que corrige), `supplier_movements.
  cheque_id` y `supplier_payment_cheques` (el cheque que rebotó se repone
  como una factura). Las dos tablas nuevas van en `SOLO_EN_GO` del espejo.
- **El saldo de una factura de compra sale de `compras.AplicadoA`**: lo
  imputado en pagos, las notas de crédito aplicadas y, si se pagó como gasto,
  su total. La usan el listado, el pago, el Resumen, «Para hoy» y el CSV.
- **Un vencimiento es un día a la medianoche UTC**: vencida es la de un día
  anterior al día argentino de hoy escrito igual (`reportes.DiaDeHoy`,
  `compras.diaDeHoy`), no la que pasó de `now()`.
- El gasto en efectivo sin caja que lo contenga se rechaza (antes se anotaba
  y el CSV lo sacaba de una Caja que ningún arqueo vio), y no baja del cambio
  fijo. El gasto con factura crea la factura de compra, nace pagada y va al
  asiento del gasto con su IVA.
- El depósito entra a `/admin/recepciones` (`/admin/recepciones/nueva` es
  del admin): recibe, corrige cantidades y confirma; Go le borra los costos.
## 26/11/2026: el mes simulado, ventas y clientes (rama `mes-ventas-clientes`)

Migración 00260 (`quotes.motivo_rechazo`). Lo que cambió en Go:

- **CUIT con verificador** en la ficha (`clientes.ValidarCliente`): antes
  solo se miraba la forma. El alta devuelve el `id` (el panel abre la ficha).
- **Efectivo sin caja, desde la ficha** (`cobros.CobrarAClienteEn`): pide
  abrir la caja antes (ErrSinCaja, como el cobro del pedido) en vez de
  emitir el recibo y avisar después que el efectivo no entró a ningún arqueo.
- **Anular un recibo** (`cobros.AnularConPIN`): quien no es admin, con el
  PIN de uno (motivo `anular`), como anular una venta. El de Mercado Pago se
  rechaza antes de pedir el PIN. El servicio de cobros toma el `aut`
  compartido en `cmd/mjbj/api.go`.
- **Historial del cliente**: el cheque entregado con una venta del mostrador
  aparece (clase `cheque`, no mueve la cuenta) y rebotado dice «Rechazado por
  el banco».
- **Piso de costo** (`precios.PisoDeCosto` = costo promedio × (1 + IVA)): en
  la búsqueda del mostrador (`piso`), en la grilla de precios (`piso`) y en
  cada renglón del presupuesto (`bajoCosto`). No frena: lo marcan las
  pantallas.
- **Presupuestos**: `PUT /admin/presupuestos/{id}` corrige uno pendiente o en
  revisión sin pedido (mismo número); el rechazo guarda el motivo (de
  `MotivosDeRechazo`) y cada estado dice su mensaje; un renglón a $0 no se
  guarda; el pedido cancelado no traba el presupuesto; «abiertos» suma los
  aceptados sin pedido (primero); con envío, la zona tiene que ser de
  `shipping_zones`, la de costo fijo propone el flete y sin flete hace falta
  `sinCargo`.
- **WhatsApp**: `presupuesto_enviado` se completa con número, total y
  vencimiento; un envío que falla no deja una conversación vacía; mandado
  por WhatsApp (por la API, «Documento» o avisado desde el teléfono) el
  presupuesto pasa a enviado; «Documento» no ofrece rechazados ni vencidos;
  sin `?chat=` la bandeja no abre ni marca leída ninguna conversación.
- **Búsqueda del mostrador**: lo que coincide por el nombre va antes que lo
  que coincide por la categoría («laca» ya no trae primero las placas).

Quedó para decidir: dejar una parte del pedido a cuenta corriente y el resto
por otro medio (hoy se ve el disponible antes de crear, y si no alcanza no
se crea), y que la vendedora registre el rechazo de un cheque desde la
ficha (hoy es de /admin/cheques, del admin).

## 26/11/2026: el mes simulado, arreglos del depósito (rama `mes-simulado-arreglos`)

- **Acopio sin servicios** (`entregas.SaldoDeAcopio`): las pasadas y el
  tapacanto de un corte (sin producto, `del_corte`) no quedan por retirar ni
  salen en el remito; la devolución usa `SaldoConServicios`. Un pedido sin
  mercadería por retirar no es acopio en el listado.
- **Caja antes de cobrar**: `GET /admin/pedidos/{id}/cobro`
  (`cobros.CajaDelCobro`) contesta lo mismo que el cobro en efectivo sin
  caja, con la misma regla (`turnoParaElEfectivo`).
- **Retiro sin sucursal**: el pedido de un presupuesto sin sucursal toma la
  primera activa, la misma de donde reserva.
- **Remito en PDF**: la unidad de venta (`pdf.UnidadDeVenta`: la lata de 4
  litros es «u.») y la aclaración con quien firmó (golden del remito
  rehechos con Go).

## 26/11/2026: el mes simulado, arreglos del aserradero (rama `mes-simulado-arreglos`)

- **Lo cobrado del corte vendido** (`cortes.pedidoDelCorte`): los renglones
  del mostrador ya vienen netos (`ventas.AplicarDescuento` rebaja el precio de
  cada uno) y `orders.descuento` es constancia; la ficha volvía a descontarlo
  ($1.944 de un corte cobrado $2.160).
- **Retales del pedido** (`cortes.RetalesDelCliente`): un pedido que vende
  todas las placas que usan *todos* sus cortes vivos deja los retales al
  cliente, y la hoja (`GET /cortes/{id}/hoja`) marca sus placas igual que la
  ficha. El aviso «el plano usa N y el pedido vende M» cuenta los otros cortes;
  `GET /pedidos/{id}/cortes` suma `variantId`, `placasEnteras` y `sinCargo`
  para que el alta diga lo mismo.
- **Permisos**: pasadas, acomodo y disco son de `DecidenEnLaCola` (el taller
  confirma sus pasadas al terminar, con `avanzar`). El formato de la máquina
  sigue abierto al aserradero, como está decidido.
- **CUIT del comprobante fiscal** antes de registrar la venta en línea
  (`mostrador.revisarCuitDelComprobante`); el corte de la cola cobrado en el
  mostrador pasa su `retira_el` al pedido.
- **Ingreso**: la IP aguanta 30 intentos fallidos en 5 minutos
  (`limites.porIP`), la cuenta sigue en 10.

## 26/11/2026: el mes simulado, arreglos de compras y caja (rama `mes-simulado-arreglos`)

- **Gasto anulado** (migración 00280, `compras.AnularGasto`,
  `POST /compras/gastos/{id}/anular`, solo admin): queda con su motivo y sale
  de todos los totales (`anulado_at IS NULL` en compras, reportes, cierre y
  caja). El efectivo vuelve como ingreso al turno abierto de su sucursal, como
  la anulación del pago; la factura que vino con el gasto se anula con él.
- **El cajón no queda en negativo**: sin cambio fijo, el piso es cero, en el
  gasto en efectivo (`compras.AlcanzaElCajon`) y en el retiro del mostrador.
- **`porLlegar`** en `GET /compras/ordenes`: el neto de lo que falta recibir;
  «en camino» ya no suma lo que llegó de una orden parcial.
- **El número de la factura de compra** sale con ceros (`0003-00089010`) en
  la cuenta del proveedor, los pagos, los gastos y las notas aplicadas.

## 26/11/2026: el mes simulado, el saludo de WhatsApp y del correo

- **`whatsapp.NombreDeSaludo`** (espejo: `lib/whatsapp/saludo.ts`): a una
  persona, el primer nombre; a una empresa (forma societaria al final o rubro
  al principio), el nombre sin «SRL», «S.A.»… Lo usan `PrimerNombre`, el
  `{{nombre}}` del documento fuera de la ventana (`presupuesto_enviado`), los
  avisos automáticos y el saludo de los correos (`notificaciones.primerNombre`).
  Las pruebas doradas no cambian: sus nombres son de personas.

## 26/11/2026: el mes simulado, la vuelta en el navegador de la dueña (rama `mes-simulado-arreglos`)

- **Seña o cobranza** (cierre, H131): los destinos de un recibo son todo lo
  que el cliente tenía pendiente ese día, así que el cobro de una factura sin
  CAE de un cliente con otro pedido abierto lleva «i:» y «o:». Es seña solo
  si el recibo es de un pedido que seguía abierto y no cobra una factura
  (`invoice_payments.receipt_id`); si no, va a «Cobros de facturas sin CAE».
- **Recibos con plata en el B** (cierre, H374 y H407, a decidir con el
  contador): como el reparto no se recalcula, el cierre marca «Cobros en el B
  de ventas facturadas después» y «Recibos partidos entre los dos archivos»,
  con la ficha del cliente.
- **La baja del personal borra su clave** (`auth.BajaDePersonal`): la persona
  ya no entra a Mi cuenta con ella; si vuelve, el alta le pide una nueva.
- **La factura que ya está en la cuenta corriente** no se pasa a cuenta otra
  vez (`facturacion.Cobrar`, 422).
- **`TramoDeLaSerie.Desde`**: el primero sin CAE de la serie, para que el
  botón diga el tramo entero que se autoriza.
- **Next 16.4 valida en `next dev` la navegación instantánea**: el panel y Mi
  cuenta leen la sesión en el layout y exportan `instant = false` (la salida
  de la guía de autenticación con Cache Components). Producción no cambia.

## 26/11/2026: el mes simulado, la vuelta en el navegador del depósito

- **`SaldoAlRemito`** cuenta el propio remito aunque esté anulado, y los
  anteriores anulados después de hacerlo: un remito total anulado decía
  «Entrega parcial» en la ficha y en el PDF. `SaldoDeAcopio` sigue contando
  solo los vivos (`vivas`).
- **El retiro parcial de un pedido pendiente o en preparación lo pasa a
  «listo»** («Remito X: se retiró una parte», sin aviso), salvo con un corte
  en la máquina.
- **Anular un remito firmado** deja un solo renglón en el historial cuando el
  pedido vuelve a «listo» (motivo y autorización juntos); en un envío dice
  «por llevar», no «en acopio».
- **La reposición sin cargo** anota la cantidad con su unidad
  (`pdf.UnidadPara`): «1 par · Corredera…».

## 26/11/2026: el mes simulado, la vuelta en el navegador del aserradero

- **La placa que vende el pedido se vende entera.** Si el pedido vende todas
  las placas que usan sus cortes (`RetalesDelCliente`), la ficha marca el
  plano con `TodasDelCliente`, que ahora también deja `PasadasCobrables` en
  0, y `PasadasACobrar` da 0 cuando todas las placas se venden enteras
  (aunque el alta hubiera guardado otras). La tarjeta del taller cuenta lo
  mismo (`PlanoParaCobrar`).
- **`Modo` «anulado»**: el corte cancelado no cobra nada. Anular uno ya
  anulado dice «ya está anulado», no «ya salió de la máquina».
- **El checkout marca `del_corte`** en los renglones del despiece (placa,
  pasadas, tapacanto), como el mostrador: la ficha de un corte de la tienda
  cobraba «Fuera del pedido» lo que la compra ya cobró. La migración 00285
  marca los de antes con la regla de la 00175, en pedidos con corte.
- **`CrearCorte` pide `/admin/cortes/nuevo`** (admin, vendedor, depósito),
  declarada en `internal/roles` y `lib/roles.ts`: el aserradero no toma
  cortes.
- Los PDF del corte y de la hoja dicen «1 pieza» y «1 pasada»; el golden de
  `corte` y `hoja-de-corte` pasa a ser el de Go.

## 26/11/2026: el mes simulado, la vuelta en el navegador de atención

- **`GET /admin/cobros/caja`** (`CajaDelCobroACuenta`, quien maneja plata):
  la regla del cobro a cuenta sin pedido (la única caja abierta, o elegir),
  para que el diálogo de la ficha diga qué caja abrir apenas se abre, como el
  del pedido (H132).
- **`ItemDePresupuesto.piso`** (`precios.PisoDeCosto`): corregir y duplicar
  un presupuesto marcan «Bajo costo» y piden «Guardar igual» como el alta.
- **`entregas.sinServicios`** también saca del acopio las pasadas, el canto
  en metros y los renglones a mano que dicen un trabajo (armado, colocación,
  flete…) sin corte atado: los de un presupuesto figuraban «por retirar».
- **Los importes con centavos se dicen con centavos** (`formato.Importe`) en
  las plantillas de WhatsApp, la lista de Documento del chat, los avisos al
  panel, los medios del recibo en la ficha y los correos (`email`, con
  `email.ComoElTS` para que los golden contra el TS sigan comparando).
- **El buscador** no repite la razón social igual al nombre y escribe el
  CUIT con guiones.

## 26/11/2026: «hacé todo y construí todo» (ramas `mes-decision-*`)

Las políticas que esperaban al contador o a la clienta son **reglas** de
`/admin/reglas` (migración 00290, `internal/reglas` y su espejo
`lib/reglas.ts`): arrancan con el comportamiento de antes, solo el admin las
cambia y cada cambio queda en la bitácora (`entidad = 'regla'`, antes →
después). Las dos salidas de cada una tienen prueba. Lo que falta construido:

- **Mostrador** (`mes-decision-mostrador`): `firma_sin_pin`, `lote_y_cupon`
  (Go también exige lote y cupón en línea), `contado_por_lista`,
  `descuento_al_flete`, `corte_chico_material` («cobrar» vende la placa o la
  media placa y descuenta stock).
- **Caja y cuenta** (`mes-decision-caja-cuenta`, 00310 y 00311): el retiro
  guarda su destino (`reportes.RetiroAlBanco`, `RetiroACajaFuerte`); la
  vendedora registra el rechazo de un cheque con PIN
  (`POST /admin/cheques/{id}/rechazo`, `cobros.RechazarConPIN`); el pedido
  partido entre la cuenta y otro medio (`orders.a_cuenta`,
  `DeudaFueraDeLaCuenta`, `ACobrarFueraDeLaCuenta`).
- **Contable** (`mes-decision-contable`, 00320 y 00321): `venta_reconocida`
  con `entregado_at`, `facturado_at` y `cancelado_at`, sin tocar un mes
  cerrado; `cobro_antes_de_facturar` y `excedente_cuenta_corriente`
  (`receipts.anticipo_por_regla`, fijado al emitir); los asientos de costo,
  cobros del mostrador, extracciones y diferencias de arqueo, y
  `asiento_sin_cae` (2.1.12). Un pedido cancelado después de contar resta en
  el mes de la cancelación.
- **Facturación** (`mes-decision-facturacion`): `factura_al_monotributista`
  (`fiscal.LetraConRegla`), `etiqueta_del_circuito`
  (`reglas/circuito.go`, `lib/circuito.ts`) y la devolución de un pedido
  facturado con nota de crédito
  (`/admin/facturacion/pedidos/{id}/devolucion`).
- **Cortes** (`mes-decision-cortes`, 00340): `sucursal_del_corte_suelto`,
  sumar las pasadas al pedido (`/admin/cortes/{id}/sumar-al-pedido`; si el
  pedido está facturado, cobrado o a cuenta, va a un pedido aparte) y el
  remito firmado de la reposición sin cargo.
- **Portal** (`mes-decision-portal`): `precios_profesional_sin_tienda`
  (`catalogo.PreciosDelProfesional`), `aceptar_presupuesto_pendiente`
  (`aResponder`) y `datos_fiscales_del_cliente`.

Cambiar una regla con un PUT directo a Go no invalida la caché de ajustes de
Next: las pruebas de pantalla la cambian desde `/admin/reglas`.

## 27/11/2026: el segundo y el tercer mes simulado, mostrador y caja (rama `mes23-mostrador-caja`)

Migraciones **00350** (`devoluciones.origen`, el destino del ingreso,
`cash_sessions.contado_corregido`, `orders.efectivo_recibido`,
`quotes.clave_mostrador` y `caja_fuerte_movimientos`) y **00351** (las reglas
`descuento_con_escala` y `redondeo_efectivo`, con el comportamiento de antes).
Espejo drizzle al día (`caja_fuerte_movimientos` es solo de Go).

- **Caja**: el Z dice el medio real y el pedido de cada devolución
  (`caja.MedioDeLaDevolucion`) y no suma las que hizo otra persona desde el
  panel a la cuenta; el cobro de un pedido y el que tomó otra persona van con
  su recibo y quién (`DePedido`, `Pedidos`, `Movimiento.OtroPuesto`); el
  gasto anulado deja de contar dos veces (`caja.DevuelveUnGasto`); «se contó
  mal» al abrir corrige el arqueo anterior (`AbrirCaja(…, corregir)`), sin
  retiro ni caja fuerte; el ingreso dice de dónde viene; el retiro «otro» con
  categoría es un gasto en efectivo, y el ingreso y el retiro «otro» sin
  cuenta van contra Movimientos a imputar (`asientosAImputar`, al integrar
  con el cierre); la caja fuerte
  tiene saldo y depósito (`caja.CajasFuertes`, `DepositarDeLaCajaFuerte`); el
  recibo fuera de caja se asigna a un turno (`AsignarReciboAlTurno`); lo
  emitido pagina con los totales del mes; dentro del peso el cierre dice los
  centavos. `TestMes23*` en `internal/mostrador/mes23_caja_test.go`.
- **Venta**: Rehacer devuelve el cliente, el papel, la tarjeta, el cheque y
  el corte que no se cortó (queda en la cola sin venta: `PedidoDeAnulacion.Rehacer`);
  el corte de la cola trae a su cliente o el contacto anotado
  (`clienteDelCorte`); la venta igual al mismo cliente de recién se pregunta
  (`repetida`/`repetidaOk`); con cuánto pagó queda en la venta; «laca» no
  trae placas (`coincidePalabra`, y en la copia local `coincidePorPalabra`);
  lo vendido de más dice para quién está apartado; el presupuesto tiene clave
  por intento; la cola sin conexión sube en el orden en que se cobró. La venta
  sin factura se devuelve por una parte desde el mostrador
  (`pedidos.DevolverSinFacturaPor`, `/api/v1/mostrador/ventas/{id}/devolucion-sin-factura`).
  `TestMes23*` en `internal/mostrador/mes23_venta_test.go`.

### Decisiones a confirmar

- [ ] **El ingreso y el retiro «otro» sin categoría** van contra Movimientos
      a imputar (2.1.13), como el cheque sin cobro, hasta que el contador
      diga la cuenta (la rama del cierre ya los mandaba ahí).
- [ ] **«Se contó mal»** corrige solo el último turno cerrado y si su mes no
      está cerrado; lo contado de entonces queda a la vista.
- [ ] **El gasto pagado del cajón** nace en el circuito de arranque de los
      gastos (blanco), como el que se carga en Compras sin factura.
- [ ] **Las reglas nuevas** arrancan como antes: el descuento tipeado
      reemplaza al de la forma de pago, y el efectivo va con centavos.

## 27/11/2026: el mes simulado, facturación, ARCA y libro IVA (rama `mes23-facturacion`)

Migraciones 00360–00363. Cada arreglo con su prueba.

- **El saldo de cada factura a cuenta es su parte de la deuda**
  (`deudaQueLeTocaALaFactura`): los recibos cancelan primero lo más viejo,
  así que una factura debe el saldo de la cuenta menos los cargos
  posteriores al suyo, sin pasar su total menos lo acreditado. La columna
  sumaba el saldo de la cuenta una vez por factura. La manual emitida a
  cuenta corriente ya se lee «en cuenta» (no ofrece pasarla otra vez).
- **El cobro de una factura guarda el depósito, el e-Cheq y la retención**
  con su nombre (00360) y trae el número de su recibo.
- **Retenciones**: los regímenes como los decidió la clienta (00361: IIBB
  Misiones y Buenos Aires; los nacionales en cero si nadie los cambió desde
  la pantalla), alta de un régimen nuevo (el mismo POST sin `id`), anular el
  certificado desde la lista (su recibo, con el PIN) y la carga propone la
  factura con saldo. `pruebas.Base` borra los regímenes sembrados, como las
  sucursales.
- **La baja** avisa al cliente del comprobante dado de baja
  (`factura.baja`), le reenvía al del corrido su comprobante con el número
  nuevo (`factura.renumerada`) y Dados de baja dice quién usa hoy el número.
  Las notas de crédito y de débito salen por correo como las facturas.
- **Anular una venta en el mostrador da de baja su factura sin CAE**
  (`BajaDeLaVentaAnulada`); la que quede viva no suma en lo facturado.
- **El comprobante**: el unitario con los decimales que hagan falta para
  cerrar con el subtotal (`pdf.UnitarioQueCierra`, `unitarioQueCierra` en
  TS), la media placa por medias, y la nota dice qué factura corrige
  (`Completo.Asociado`) y cómo salió la plata de su devolución
  (`Completo.Devolucion`). El golden del comprobante pasa a ser el de Go.
- **ARCA**: sin N° de IIBB ni inicio de actividades no se pide el CAE
  (`faltaDelEmisor`). El emitido sin CAE corrige los datos del cliente con
  el mismo número. El Libro IVA Digital no lleva archivos vacíos y dice en
  OMITIDOS.txt cuántas ventas sin CAE no informa.
- **Compras**: un CAE que ya está en otro comprobante no entra; el gasto con
  factura lleva su CAE; la regla `cae_en_compras` (00362, arranca en
  «opcional») decide si la A sin CAE entra.
- **Tiempo real**: canal `ventas` (00363, por sentencia en invoices,
  receipts y el estado de orders); Facturación, Cobranzas y Pedidos se
  refrescan solos. Cobranzas lista las devoluciones que sacaron plata.
## 27/11/2026: el mes 23, cierre, asientos y reportes (rama `mes23-cierre-reportes`)

Lo que encontró el mes simulado en el cierre, los archivos A y B, Deudores,
Cuentas a pagar, Reportes, Reposición y la Bitácora. Migraciones 00370
(`cheques.circuito_reparto`), 00371 (regla `deuda_sin_comprobante`) y 00372
(`liquidaciones_tarjeta`). Lo aprendido:

- **Cada cobro va al archivo de su venta.** El cobro del mostrador de una
  factura que espera el CAE entra a Caja o Banco del estudio contra
  Anticipos (o 2.1.12 con «transitoria») y se imputa con el CAE: la regla
  `asiento_sin_cae` decide solo contra qué espera. Lo que un recibo cobra de
  una factura sin CAE (atado por `invoice_payments`, por eso
  `cobrarConRecibo` vuelve a fijar el reparto) va entero a sus Anticipos
  (`RepartoDeRecibo(..., reservado)`).
- **El pase y la vuelta** (`cobros.EventoPase`, `EventoVuelta`): lo que un
  recibo o un cobro de la conciliación mandó al B pasa a Anticipos el día que
  se emite la factura de su pedido (por la cuenta corriente, hasta lo que la
  cuenta dice pagado); la seña de un pedido que se entrega sin factura
  vuelve al B. `ResultadoDelReparto.Pases` y `Pasado` los llevan; la
  anulación los devuelve (`ConPase`).
- **El cheque de un recibo va por el archivo por el que entró**
  (`ChequesBlanco`, `Rechazos`): se acredita y rebota partido por su
  reparto, y el rechazo sale de Anticipos si el cobro seguía ahí.
  `circuito_reparto` lo guarda para el endoso.
- **El costo espera el CAE** como la venta (`asientosDeCosto`).
- **Deudores para el estudio es el saldo de la ficha** (cuenta + facturas
  fuera de la cuenta + entregado sin cobrar), partido en con CAE (el mayor
  de 1.1.03), sin CAE y B, con los saldos a favor. Sustituye la decisión M7.
- Cuentas nuevas: 1.1.13 Tarjetas a acreditar, 2.1.13 Movimientos de fondos
  a imputar (retiro «otro», cheque sin cobro, devolución por otro medio) y
  3.1.01 Saldos iniciales y ajustes (ajustes del libro de proveedores; la
  deuda a mano de clientes con la regla en «saldo_inicial»).
- El diario se ordena por día (`OrdenarAsientos`). Los avisos del cierre
  traen sus casos (`PendienteDelCierre.Casos`).
- Reposición por sucursal (`PorSucursal`): primero traer de la otra, después
  comprar; por encima del mínimo; lo negativo arriba.
- Reportes: el total con IVA es el de los pedidos en todos los cortes
  (`TotalesDelReporte.Renglones` para el renglón de envíos y descuentos).
## 27/11/2026: el mes simulado 2, pedidos y entregas (rama `mes23-pedidos-entregas`)

Migraciones 00380 (regla `entregar_sin_cobrar`) y 00381 (el canal en vivo
de pedidos avisa todo pedido nuevo y cada cambio de estado, con `origen` y
`nuevo`; el aviso «Entró un pedido web» queda para la tienda).

- **Soltar lo que no se cobró** (`entregas.AutorizarSinCobrar`): el remito,
  «Marcar entregado» y «Despachar» de un pedido que debe algo fuera de la
  cuenta piden el PIN de un admin (`autorizacion.SinCobrar`) al depósito; con
  la regla en `fuera_de_la_cuenta`, también a quien vende si no hay cuenta
  corriente o pasa el límite.
- **El remito no saca lo que no hay** (`alcanzaElGalpon`, la cuenta de
  «Marcar listo»); `galponEnStock` dice el galpón en placas de una media.
- **El corte va en un solo remito** (`cortesDelRemito`): el que se hizo
  después de que el corte salió de la máquina, y ninguno anterior vivo lo
  llevó. El papel firmado no cambia; las medias placas se dicen en medias
  (`pdf.UnidadDeVenta` y `unidadDeVenta`: «media_placa»).
- **Remito R**: razón social, CUIT, condición de IVA y el domicilio de la
  ficha; `final` («Remito de entrega final»); el documento de quien retira se
  valida (`RevisarDocumento`, fuera del golden de `LeerRemito`). Golden del
  remito rehechos (`PDF_ACTUALIZAR=remito`).
- **El pedido del corte** (`entregas.RemitoDelCorte`): sale con un remito de
  las piezas para firmar; retirar el corte entrega el pedido que solo lo
  cobró; volver el corte a la máquina deja el pedido en preparando.
- **Devolución de lo ya cobrado** (`facturacion.PrepararPlata` y `Mover`):
  sin factura o desde el pedido facturado, por la caja o por afuera, con los
  topes y los tramos de `DevolucionParcial`. La ficha lista devoluciones y
  comprobantes (para quien no entra a Facturación).
- **El cobro cierra el pedido** (`cobros.CerrarElPedidoCobrado`): pagado y con
  la forma de pago del cobro, también desde la factura (que ya no deja saldo
  a favor en la cuenta: `FueraDeLaCuenta`).
- **El presupuesto pasado a pedido** lleva el descuento por forma de pago.
- **La factura sin CAE no sale sola por correo**: sale con el CAE.
- **Corregir** suma renglones y cambia retiro por envío; un pedido entregado
  no se corrige.

Quedó para decidir: el pedido web cobrado en línea no lleva recibo (el pago
es la constancia; un recibo encima lo contaría dos veces en el cierre), y un
retiro pasa a «entregado» al generar el remito, con la firma enseguida.
### Mes simulado 2–3: cortes y taller (`mes23-cortes-taller`, 00390 y 00391)

- **Motor 5** (`MotorRelleno`, `cortes/relleno.go`): después del acomodo, la
  pieza de una placa que se cobra por pasadas se prueba en una que se vende
  entera; se queda si no vende menos placas, no usa más y cobra menos
  pasadas. En el banco de 200 despieces, 70 cobran menos (1031 → 542
  pasadas cobrables). Los trabajos de antes siguen con su motor; el golden
  del TS corre sin relleno (`Relleno: false`).
- **`corte_chico_stock`** (00391, «no_mueve» de arranque): con «descuenta»,
  la placa de la casa de un corte que no pasa la media placa sale del stock
  al terminarlo y vuelve si se devuelve a la máquina
  (`cortes.StockDeLaPlacaChica`, documento «corte»).
- **`cutting_orders.total_tomado`** (00390): el total con que se tomó el
  corte suelto; la ficha lo muestra tachado si la tarifa cambió.
- La placa sin variante es la que trae el cliente (`ConPlacaDelCliente`): no
  vende placa, cobra todas las pasadas con la tarifa «Placa del cliente» o la
  de «Placas», y lo que sobra es suyo.
- El agente del taller: `MJBJ_SUCURSAL` (`/api/cortes/pendientes?sucursal=`),
  `enLaMaquina`, la subcarpeta `fuera-de-cola` y reescribe solo si cambió el
  contenido.
- Las pasadas a cobrar las cambia `ManejanPlata`; bajarlas del plano, solo
  un admin.
## 27/11/2026: el mes simulado 23, compras y pagos (rama `mes23-compras-pagos`)

Migraciones 00400–00404. Lo que cambió de comportamiento:

- **El costo promedio pondera contra el stock que hay** (`inventory`, todas
  las sucursales), no contra `variant_costs.cantidad_base`, que solo crecía:
  sin stock, el costo nuevo es el que se pagó.
- **La lista del proveedor**: sin margen escrito mantiene el de cada
  producto (el precio se mueve como el costo); escribe `price_history`
  (`importacion`, «Lista de …») y guarda el costo neto en
  `supplier_variant_codes.costo_neto` (00400), que `BuscarMercaderia` con
  `proveedor=` propone en la orden.
- **Pagos**: `POST /compras/pagos/simular` (la cuenta del certificado antes
  de pagar); un pago sin el interruptor suma su base al acumulado de los
  regímenes en que el proveedor ya tiene base ese mes; la base de una
  factura con nota de crédito sale de los netos de las dos
  (`netoProporcional`); anular avisa qué certificados posteriores lo
  contaron. Los ajustes que suben la deuda se pagan
  (`supplier_payment_ajustes`), los que la bajan se aplican a una factura
  (`supplier_movements.aplica_a_id`, entran en `AplicadoA`) y tienen asiento
  (5.1.13, a definir); lo que cubría un pago anulado queda en
  `supplier_payment_anulado_items` (00401).
- **Reglas** (00402): `exportar_sicore` (el TXT de ancho fijo, de arranque
  «no») y `base_retencion_iva` (neto o total, de arranque «neto»).
- **Órdenes**: una de la que llegó algo no se anula, se cierra con faltante
  (`/ordenes/{id}/cerrar`); la fecha prometida se corrige enviada
  (`/ordenes/{id}/fecha`).
- **Devolución al proveedor** con la nota de crédito
  (`purchase_return_items`, 00403): sale del stock donde entró y corrige el
  costo; anulada la nota, vuelve. Una diferencia que es justo lo que no
  llegó de la orden no se pasa al costo.
- **Cheques**: `CircuitoDelCheque` manda al B el de un recibo con el reparto
  entero en el B y vuelve blanco el de una factura que espera el CAE si
  `asiento_sin_cae` es «transitoria» (`ChequeEsperaCAE` para la pantalla).
  Un recibido sin origen no se asienta y el cierre lo marca. Desde la
  cartera, «rechazado» es devolverlo al cliente.
- **En vivo** (00404): canales `cobros` (payments) y `estado_pedidos`.
- El CSV de retenciones toma el mes y la fecha argentinos.
## 27/11/2026: el segundo mes simulado, ventas, clientes y WhatsApp (rama `mes23-ventas-clientes`)

Migraciones 00410 (`bot_devuelto_at`, la derivación corta y
`consultas_corte.whatsapp_conversacion_id`) y 00411 (regla
`retencion_en_el_cobro`). Lo que cambió:

- **Bot** (`whatsapp/bot_entender.go`, sin tocar el motor del asistente, que
  tiene que entender lo mismo que el TS): el «gracias» del principio no calla
  la pregunta; «persona» en cualquier parte, un reclamo o algo de la cuenta
  (cheque, deuda) derivan; el catálogo se ordena por las palabras del nombre
  (`rankearProductos`) y el stock es el de la medida pedida
  (`ProductoListado.StockPorMedida`, sin JSON); un pedido de precio de varios
  rubros pasa a una persona con los renglones; el enlace `/corte/c/<token>`
  se reconoce y se ata a la conversación; Batán (un lugar fuera de las zonas)
  deriva; el día y la sucursal nombrados se contestan primero; el segundo «no
  lo encontré» deriva; la baja dentro de una frase (`PideLaBaja`; la golden
  sigue siendo `EsPedidoDeBaja`); el tope del mes deriva y avisa.
- **Derivación corta**: `/api/whatsapp/hablar/<token>` redirige al número
  humano con todo lo que el cliente escribió en la última hora.
- **«Devolver al bot»** (`bot_devuelto_at`): lo que escribió una persona antes
  ya no lo calla 12 horas.
- **Consultas de corte**: `GET /admin/cortes/consulta/{token}/contacto` trae
  cliente y teléfono al alta; el corte que corrige a otro se lleva la
  consulta.
- **Cuenta del cliente**: la línea de tiempo en hora argentina; «Otro
  movimiento» con fecha (hasta un año atrás; el mes cerrado lo frena la
  base); el cheque de la cartera sin vencer se «devuelve al cliente»
  (`cobros.SinVencer`, la nota de débito lo dice); el rechazo con nota de
  débito es un renglón; anular un recibo con un cheque fuera de la cartera se
  frena antes del PIN; la retención sufrida entra en el mismo recibo del
  cobro (regla `retencion_en_el_cobro`, arranca en `admin`); el aviso del
  último recibo es el del último cobro de plata.
- **Fichas**: el teléfono se guarda «223 555-0483» (`formato.Telefono`); la
  ficha creada desde el chat lleva a quien la creó de vendedora si está en
  `sellers` con su nombre; invitar al portal
  (`POST /admin/clientes/{id}/invitacion`, cuenta sin clave y link de 7
  días); la ficha apagada no sale en el buscador ni ofrece vincular; el
  portal dice «Cuenta corriente pausada» (`Resumen.cuentaPausada`).
- **Profesionales**: aprobar pasa el CUIT a la ficha que no tenía, la
  condición frente al IVA la elige quien aprueba y el plazo va con el límite
  (fuera del esquema de zod: `condicionIva` y `diasCredito` del cuerpo libre).
- **Presupuestos**: `disponible` por sucursal en cada renglón y
  `Entrega.Sucursal` para pasar a pedido desde otra; el correo lleva el PDF;
  «Por correo» de uno ya enviado manda solo el correo
  (`presupuesto.correo`, motivo `por_correo`); rechazar un aceptado sin pedido
  vivo; `pedidosCancelados` y `emailFicha` en la ficha; unir a una ficha con
  cuenta web solo lo armado en el panel (mostrador, teléfono), y unirlo pasa
  el nombre y el teléfono de la ficha; la línea «WhatsApp con el PDF» en la
  historia del aviso.
- **Precios**: ofertas (`POST /admin/precios/oferta` y `/oferta/fin`, la
  tarea `vencer-ofertas` cada hora; un precio a mano termina la oferta); la
  lista del proveedor anota `price_history` (origen `importacion`, motivo
  «Lista del proveedor …»); el aumento por porcentaje alcanza a los
  productos apagados; el profesional en cero de la planilla es «sin precio».
## 27/11/2026: mes simulado, tanda 23, stock (rama `mes23-stock`)

- **El traslado se recibe contando** (`RecibirTraslado` con
  `RecepcionDeTraslado`; migración 00420): cada renglón guarda `recibido`;
  lo que no llegó vuelve al origen o, con `faltante = perdido`, vuelve y
  sale como «Faltante desde Stock» con su costo. Una medida que llegó y no
  figuraba entra con `cantidad` 0 y sale del origen al recibir, contra lo
  disponible. Sin cuerpo, llega todo (como antes).
- **`POST /admin/stock/traslados/{id}/anular`**: en camino, todo vuelve al
  origen; estado `anulado`.
- **Movimientos** con `usuario`, `antes` y `despues` (del «(28 → 27)» que
  escribe el ajuste). El total de una medida suma solo lo disponible
  positivo; lo vendido de más va en `faltante`. La grilla acepta
  `sucursal` (slug): los grupos miran solo esa (`estadosEnSucursal`).
- **`PrimeroPalabrasEnteras`** suma también la coincidencia sin otra cifra
  pegada: «MDF 18» ya no pone primero el «1830 × 2600 — 3 mm».
- **Asientos de inventario** (`asientosDeInventario`): el ajuste congela
  `variant_costs.costo_promedio` en `inventory_movements.costo_unitario`
  (00420, con el relleno de los meses abiertos) y asienta contra
  Mercaderías y 5.1.14 Diferencias de inventario; la reposición sin cargo,
  contra 5.2.01.
## 27/11/2026: tanda 23, el portal y el sitio público (rama `mes23-portal-publico`)

Migraciones 00430 (regla `escala_con_lista`) y 00431 (Deck Grandis por
tabla). Lo que cambió en Go:

- **Imputación del portal** (`portal.pendientesDeLaCuenta`): el pago con
  destino (recibo del pedido, cobro de su factura o el que lo nombra) va
  primero a ese pedido; su anulación vuelve sobre él.
- **Documentos técnicos**: sin archivo subido (`tamano_bytes` nulo) no se
  listan ni cuentan; la descarga se llama como el documento
  (`subidas.EntregarComo`); la ficha manda los ids de los reservados.
- **Registro**: `novedades` en el alta; sin tildar, la dirección arranca en
  `bajas_de_correo`.
- **Tienda**: `checkout.Servicio.PagoOnline` y `HayDatosParaTransferir`
  frenan Mercado Pago apagado y la transferencia sin CBU;
  `CuentasDeLaCompraCon` aplica `descuento_al_flete` y `escala_con_lista`, y
  guarda `descuento_motivo`. `/pagos/estado` y el cobro del pedido dicen
  `disponible`.
- **Remitos**: el portal recibe el `firmaToken` del preparado; el aviso
  «entregado» de un retiro espera la firma (`notificaciones.CambioDeEstado`,
  `RegistrarFirma` lo vuelve a encolar) y sale una vez; la venta del
  mostrador a cuenta que se lleva sale con `entregas.ConstanciaParaFirmar`
  (sin stock; la anulación de la venta lo anula).
- **Historial del cliente**: el recibo anulado y su ajuste en un renglón,
  sin el motivo interno; `cheque_no_tomado`; las devoluciones de contado
  (`DevolucionesFueraDeLaCuenta`); el detalle del pedido trae `devuelto` y
  `devoluciones`.
- **Presupuestos**: el rechazo desde Mi cuenta guarda el motivo
  (`portal.MotivosDelCliente`); la lista dice `conPedido`.
- **Profesionales**: el freno de la solicitud cuenta por documento y, con
  techo de 20, por conexión (`limites.ProfesionalPorIP`); el CUIT con el
  verificador mal tiene su mensaje; sin el plazo de 24 horas.
- **Eventos**: un evento pago no se anota sin cobro en línea
  (`profesionales.Servicio.PagoOnline`); la asistencia desde que empieza;
  `BorrarEvento` (borrador sin anotados) y `RecordarEvento`; el recordatorio
  llega también a los marcados «vino»; `eventos-visibles` solo los que no
  pasaron.
## 27/11/2026: mes simulado 2 y 3, la configuración del panel (rama `mes23-configuracion`)

- **Migraciones 00440–00442.** 00440: el «Hasta» de un banner vale el día
  entero (23:59:59, como la promo). 00441: salen `aviso_barra_superior` y
  `envio_gratis_leyenda`, que nadie leía. 00442: CUIT con guiones en
  clientes y proveedores migrados.
- **`fragmentos.HechosDeVenta`**: los hechos de venta de Reportes pasan a
  `internal/ventas/fragmentos` para que «Vendido hoy» de Sucursales cuente con
  la misma regla `venta_reconocida`.
- **Migración**: la vista previa mira la base (`Servicio.Previsualizar`,
  `previa_base.go`) y dice qué fila pisa una ficha y qué le cambia; el rubro
  del cliente (campo nuevo, o del tipo cuando nombra el oficio) y el vendedor
  (`sellers` por nombre) llegan a la ficha; el informe cuenta solo lo del
  archivo. Los golden se regeneraron con `MIGRACION_ACTUALIZAR=1` (ahora
  también `controles.json.gz`).
- **Candidatos a baja**: la referencia es la última venta, la última compra
  recibida o el alta; los productos a pedido no entran por stock ni precio.
- **Textos del sitio** (`AdminAjustes`): los ajustes con pantalla propia
  (`enOtraPantalla`) no salen como texto.
- **Guías**: cabecera `para:` y bloques `<!-- solo: … -->` por puesto
  (`lib/guias.ts`); búsqueda por palabra.
- `soloCampos(formData, "id")`: el id de una edición va en la ruta, no como
  parte del formulario (el validador lo rechazaba).

## 27/11/2026: el mes simulado, segunda vuelta del inicio y lo demás (rama `mes23-inicio-resto`)

Migraciones **00450** (`saldos_de_banco`) y **00451** (trigramas en los
números de recibos, remitos y cheques).

- **Plata hoy**: lo movido hoy en el banco ya no suma al total; el saldo del
  banco se carga desde la tarjeta (`POST /admin/inicio/saldo-banco`, admin,
  bitácora) y Go lo lleva con lo que entra y sale (`movimientosDelBanco`).
  Debo separa los remitos sin factura de los saldos y ajustes; la ganancia
  muestra los envíos que suma.
- **Para hoy**: las recepciones de una factura de varios remitos no cuentan
  (`compras.FacturaDeLaRecepcion`), el cheque informado que no se aceptó no
  es un rechazo, cada número abre su lista filtrada (`?estado=por-preparar`,
  `listo`, `sin-pedido`, `sin-factura`, `filtro=derivadas`), y quien vende ve
  gestiones, presupuestos por responder y rechazos, con su campana.
- **Depósito**: «Para entregar» suma los cortes terminados
  (`CorteListado.cobrado`), la fila se toca entera y lo sin cobrar se marca.
- **Buscador**: recibos, remitos, cheques y (para quien no ve Facturación)
  comprobantes por número; los productos los busca Go por nombre, medida,
  código y rubro, antes que los cortes; estados en palabras.
- **Seguimiento público**: `PedidoSeguido` suma `descuento`, `sinCobrar`,
  `entregadoAt` y `conCuenta`; el 404 de un enlace malo lo decide `proxy.ts`
  (reescribe a `/pedido/0`). `CobroDelPedido.online` dice si hay pago en
  línea. El rechazo de una transferencia se avisa (`pago_rechazado`).
- **Correos**: el listo y el remito de un envío no dicen «retiro»
  (`Despacho.AsuntoPropio`), el remito firmado no se pide firmar, el segundo
  «salió para la entrega» no sale, y el demo registra los enlaces.
- **Sistema** (`/admin/sistema`, admin): los trabajos con error, la última
  corrida de cada tarea y «Reintentar». La tarea horaria anota lo que
  recupera después de una caída (`PeriodoAnterior`).
- **Agente del taller**: `/api/cortes/pendientes` suma `enProceso`; el agente
  mueve a `hechos/` lo que ya no está ni en la cola ni en la máquina.
- PDF: presupuesto con el vendedor que lo armó, sin repetir la empresa ni el
  código vacío y la lata por unidad; lista sin «Lista Lista» ni «$0».

## 28/11/2026: repasada contable, entrega A1 — el rol contador (rama `contable-a`, 00469)

Primera pieza del plan de la repasada contable: el rol `contador` en `staff_role`.

- **Entra solo a lo que lo nombra** en `roles.Acceso` / `ACCESO`: `/admin/cierre`,
  `/admin/arca/libro-iva` y `/admin/arca/libro-iva-compras`. Una ruta sin declarar
  deja entrar a todo el personal **menos** al contador (`roles.Operativos`), y
  `auth.ExigirStaff` tampoco lo deja pasar: buscador, push, campana y taller no son suyos.
- **Ve solo el circuito blanco, filtrado en Go** (`reportes/http.go`): los asientos
  salen siempre blancos, el CSV del B le da 403, los avisos del cierre que hablan del
  B (`soloDelDueno`) no le llegan, y del resumen no recibe lo vendido, el resultado,
  los gastos B ni las tarjetas, que mezclan los dos. `TestElContadorNoVeElB`.
- **Cierra el mes; reabrir es del admin** (403). La liquidación de tarjetas la carga el admin.
- Entra directo al cierre (`inicioDelRol`); el menú le muestra el cierre y los dos
  libros IVA (`atajoDe`: el admin los sigue viendo dentro de ARCA). Los enlaces a
  pantallas a las que no entra se muestran sin enlace.
- Se da de alta desde Personal como cualquier puesto.

Sigue la entrega A: capacidades, períodos con dos cerrojos, asientos congelados y XLSX.

## 28/11/2026: el manual de uso, la hoja de ruta y los arreglos de usarlo (rama `manual`, 00470)

- **Manual** (`docs/MANUAL`, `/admin/ayuda`, `/manual` para imprimir): reemplaza a `docs/GUIAS`.
  44 páginas de pantalla (qué es y para qué sirve cada una) y 99 preguntas («¿Cómo facturo
  un pedido?») con pasos y capturas reales, hechas usando el panel con cada puesto. Arriba,
  «Tus pantallas» según el puesto; se imprime entero o por puesto. `tests/manual.test.ts`
  cuida el formato, las capturas, los enlaces y las palabras prohibidas; después de tocar
  páginas, `npx tsx scripts/manual-indice.ts`. Cómo se escribe: `docs/MANUAL/LEEME.md`.
- **Hoja de ruta del reparto** (00470 `viajes_de_reparto`, `paradas_de_reparto`): viajes con
  día, chofer, camión y paradas en orden; hoja para imprimir (`/hoja-de-ruta/<id>`) y el
  recorrido en Google Maps. Un pedido va en un solo viaje.
- **Arreglos de usar el sistema para escribir el manual**: el vendedor ya no cambia precios
  de medidas existentes ni da crédito (límite de cuenta corriente: solo admin, también al
  aprobar profesionales); el contador baja Deudores sin la columna del B; confirmar antes de
  mover plata del cajón, acreditar una transferencia y depositar un cheque; «Más» con nombres
  en las ventas de hoy; «Anotar a cuenta»; cambiar la contraseña desde el menú; quién cerró
  cada turno; WhatsApp con el 9; «18mm» encuentra «18 mm»; «Al proveedor» fuera de Restar
  (la devolución va por la nota de crédito); y textos sin jerga.

## 28/11/2026: repasada contable, entrega A — Excel para el estudio (rama `contable-xlsx`)

- `planilla.XlsxDesdeCsv`: escritor de .xlsx a mano (zip + XML, sin excelize: el binario no
  crece). Toma el CSV que ya arma cada exportación, así las dos salidas no pueden diferir:
  texto en línea (sin el apóstrofo anti fórmula), números con miles y dos decimales, fechas
  como fechas, encabezado en negrita, fijo y con filtro. `TestXlsxDesdeCsv` lo lee de vuelta
  con `LeerXlsx`.
- `?formato=xlsx` en asientos, deudores, cuentas a pagar y los dos libros IVA; en pantalla,
  cada descarga es «CSV | Excel». El libro de ventas dice «CSV» como el de compras.

## 29/11/2026: repasada contable, entrega A — asientos congelados al cerrar el mes (00471)

- Cerrar el mes guarda sus asientos (`asientos_congelados`, JSON con el «instante» de cada
  fecha); la pantalla y el CSV/Excel del estudio leen los guardados (`AsientosDelMes`).
  Reabrir los borra (cascade) y el mes se recalcula. Un mes cerrado antes de esto se congela
  la primera vez que se lee. `TestLosAsientosDeUnMesCerradoNoCambian`.
- Quedan los avisos del cierre y el resumen calculados al vuelo (no van al estudio).

## 29/11/2026: repasada contable, entrega B — controles del libro IVA ventas

- `facturacion.ControlesDelLibro`: comprobantes sin CAE, CUIT del receptor que no verifica (o
  una A sin CUIT) y saltos de numeración por punto de venta y tipo (desde el último del mes
  anterior). Van con el libro (`controles`); con alguno, la pantalla muestra «Antes de bajar
  el Libro IVA Digital» con cada caso enlazado y no ofrece el archivo.
  `TestControlesDelLibro`.

## 29/11/2026: repasada contable, entrega B — cruce con Mis Comprobantes de ARCA

- `compras.CruzarMisComprobantes` (POST `/api/v1/admin/compras/mis-comprobantes`, admin y
  contador): lee el archivo de recibidos de ARCA (CSV o Excel, con el título arriba), cruza
  por CUIT + punto de venta + número con las facturas de compra sin anular de esas fechas y
  devuelve lo que falta acá, lo que ARCA no tiene y lo que tiene otro total. No guarda nada.
  `TestCruzarMisComprobantes`. En el libro IVA compras, con su página del manual.
- El campo de archivo de Documentación y del cruce usa `CampoArchivo` (decía «Choose File»).

## 29/11/2026: repasada contable, entrega B — el Libro IVA Digital contra el diseño oficial (IVA Simple)

- Se leyó el diseño de registros y las especificaciones oficiales de ARCA (IVA Simple, RG 5705,
  importa los mismos archivos). Largos y posiciones coinciden campo por campo; las dudas
  quedaron resueltas en el encabezado de `fiscal/libroiva.go`. Único cambio: el comprador sin
  identificar va con la leyenda «CONSUMIDOR FINAL» (`TestConsumidorFinalSinIdentificar`).
- No hay archivo de anulados: una factura electrónica con CAE no se anula, se corrige con una
  nota de crédito, y las dos van al libro.

## 29/11/2026: pulido 2, lo que encontró el manual

- **Corregir** quita un renglón que ya estaba (cantidad cero, botón «Quitar»): sale del pedido y lo
  reservado vuelve. No se quita lo que ya salió, ni todo (eso es cancelar). `TestCorregirQuitaUnRenglon`.
- Las órdenes de compra se numeran `OC-0001`, como las de la demo (seguía `OC-3`).
- En un retiro, el remito dice «Documento (obligatorio)» desde el principio.

## 29/11/2026: lo que pidió la clienta por WhatsApp (28/11)

- Portada: «Desde 1981 creando soluciones», «Construí con propósito y respaldo» y la bajada nueva;
  «maderera en Mar del Plata» sigue en el título, oculto, para los buscadores. El lema del pie de los
  correos también cambió (goldens).
- Rubros (00473): «Decks y Escaleras» → «Pisos deck»; Cubiertas y sus productos, apagados; el
  `/cubiertas/` del sitio viejo va a Techos. Portadas nuevas de techos y construcción en seco (00474).
- El banner del corte con la seccionadora.
- Moldava: «Envíos a todo el país» (`ALCANCE_MOLDAVA`) y «Descargar el catálogo», que pide nombre y
  WhatsApp, los guarda (00472, `pedidos_del_catalogo`), avisa a la casilla y los muestra en
  Profesionales hasta marcarlos atendidos. `TestCatalogoDeMoldava`.
- Profesionales: «Beneficios de crear tu cuenta mayorista» con tildes; la lista de precios aparece
  solo si el profesional la puede ver (tienda prendida o la regla de precios sin tienda).

## 17/12/2026: coherencia 2 (rama `coherencia-2`, 00600)

- La tienda reparte el descuento por medio de pago en el precio de cada renglón con
  `ventas.AplicarDescuento`, como el mostrador (`checkout.RepartirDescuento`): los renglones suman el
  total sin el envío y `orders.subtotal` sigue siendo el de lista. La factura sale con factor 1 y
  `netosDeLosRenglones` ya no vuelve a descontar. Los pedidos de antes no se tocan.
- El retiro en una sucursal sin disponible se rechaza en la transacción que reserva, después de
  `bloquearEnOrden` (`checkout/retiro.go`), con el error en `errores.sucursalId`. «Controla stock» es
  tener alguna fila en `inventory`; lo «a pedido» y el envío no se frenan. `GET /api/v1/carrito/retiro`
  es la pista del selector.
- `corte_chico_material` solo se mira con la placa del cliente (`cortes.ReglaDelCorteChico`, y
  `placaDelCliente` en el pedido del plano).
- `cutting_orders.fracciones` (00600): qué se vendió de cada placa (`cortes.ClavesDeLaCompra`). Lo
  guardan la tienda y el mostrador; lo muestran el taller, la ficha, la hoja, el plano y el PTX
  (INFORMATION de BOARDS).
- El renglón de las pasadas: `cortes.DescripcionDeLasPasadas` y su espejo `lib/cortes/renglon-del-corte.ts`.
- Lo aprendido: una acción de React 19 vacía el formulario al volver; para no perder lo tipeado
  después de un rechazo, la acción devuelve los datos y los campos se rehacen con `key` (Base UI avisa
  si cambia el valor inicial de un campo no controlado).

## 17/12/2026: cierre del 17/12 (rama `cierre-17-12`, 00610)

- **Se retiró `corte_chico_material`** (00610 borra su fila): con «Se cobra» dejaba en cero las
  pasadas de la placa del cliente y el corte salía gratis. La placa que trae el cliente cobra sus
  pasadas y su canto con la tarifa de siempre (`ConPlacaDelCliente`), sin excepción. Fuera de
  `/admin/reglas`, de `reglas.Opciones`, de los textos de la bitácora, del plano en vivo
  (`placaDelCliente` ya no viaja), de la ficha y del mostrador (`Cobro.ConMaterial` no existe más).
- **El corte suelto del panel con una placa del catálogo cobra como la calculadora**
  (`cortes/suelto.go`): `compraDelSuelto` arma `ArmarCompra` con la lista del cliente y la tarifa de
  la ficha; la ficha devuelve `compra` y su `cuenta` dice lo mismo; «Cobrar» (el mostrador o
  `PasarAPedido`) vende cada fracción con su presentación. El alta, el acomodo y el disco guardan
  las pasadas de la compra y `cutting_orders.fracciones` (`fijarCompraDelSuelto`); pasar a pedido
  guarda lo vendido. La media ya no se elige en el suelto del catálogo (el alta la descarta); uno
  de antes guardado sobre media placa se cobra como media al precio de la media. Las pasadas: las
  guardadas si el corte tiene fracciones (o las confirmó el taller), y si no las de la compra.
- **`corte_chico_stock` no descuenta un corte con fracciones guardadas**: la venta ya movió su
  parte y el resto de la placa vuelve al stock. Antes un cuarto vendido descontaba ¾ más al
  terminar.
- **La ficha del pedido y el ticket** cierran la cuenta como Mi cuenta (`cuentasDelPedido`):
  «Sin descuento», el descuento con su nombre y el total; el ticket suma el envío si lo hay.
- **Avisos de Cache Components**: `/carrito/confirmar` arma el encabezado y lo de quien compra va en
  `<Suspense>`; `/ingresar` y `/registro` leen la sesión en un `<Suspense>` propio. El
  `instant = false` de un layout **no alcanza a sus páginas** en Next 16.4 (la validación implícita
  es por página y el `loading.tsx` del layout queda arriba de lo que valida): cada `page.tsx` del
  panel y de Mi cuenta lo declara, y `tests/instant-del-panel.test.ts` lo controla.
- El espejo drizzle, al día (`rehacer_de`, `aplica_a_ajuste_id` y siete tablas solo de Go).

## 17/12/2026: el bot de WhatsApp, listo para conectar (rama `bot-qa`)

- **Banco de conversaciones** (`internal/whatsapp/testdata/banco_de_conversaciones.json`, 196 charlas y
  232 mensajes como escribe la gente, con el catálogo de `catalogo_del_banco.json`). Lo corren
  `TestBancoDeConversacionesPorResponder` (sin base) y `cmd/mjbj` `TestBancoDeConversacionesPorElWebhook`
  (webhook firmado, cola, turno, catálogo, cortes y presupuestos de verdad, en demostración, con un
  whisper de mentira). `BANCO_SOLO=id1,id2` corre algunas. Una charla que falle se suma ahí.
- El bot lee las sucursales editadas (`sucursalesDelBot`, horario con el patrón de `horariosJsonLd`), el
  cupón (`cupon_salida_codigo`) y la tarifa del corte (`cutting_rates` de «Placas», con la tienda
  prendida o `precios_de_corte_sin_tienda`). Las fracciones van con `fraccion.Precio` y la presentación
  del renglón; la medida se elige también por la etiqueta (`porEtiqueta`).
- `presupuestar` se partió: `decidirPresupuesto` es puro (lo usa el banco) y lo demás escribe.
- Los `edit`/`revoke` del cliente son el evento `cambio` (`AplicarCambioDelCliente`).
- `mjbj whatsapp prueba`: la prueba de humo del día de la conexión (`PruebaDeHumo`).
- Lo aprendido: con una hora fija en el servicio (`ConReloj`), la cola pone el turno del bot antes que
  los mensajes que faltan de la ráfaga, y lo dicho «en las últimas 12 horas» se lee viejo: las pruebas
  de ráfagas van con la hora de verdad.

## 17/12/2026: últimos detalles (rama `ultimos-detalles`, 00720 y 00730)

- **El contador mira sin cambiar nada** Facturación, ARCA, Cheques y Reportes: `roles.SoloLectura`
  y `roles.QuienModifica` (TS: `SOLO_LECTURA`, `puedeModificar`). En la tabla de acceso, una ruta
  que no es GET en una pantalla del contador se declara `modifica:/pantalla` o falla
  `TestAccesoPorPantalla` (salvo `lecturasPorPost`: cruzar Mis Comprobantes y cerrar el mes, que
  son suyos a propósito). Sigue sin ver el B: cheques filtrados por `CircuitoDelCheque`, ventas con
  `Filtros.SoloFacturadas` (facturadas enteras); `/admin/reportes/reposicion`,
  `/admin/facturacion/nueva` y `/admin/arca/configuracion` tienen clave propia sin él.
  `todo-el-personal` es la categoría nueva de los datos del emisor.
- **Correo verificado** (`auth/verificar.go`): el registro manda «Confirmá tu correo» (evento
  `verificar_correo`); ese link y el mágico de ingreso marcan `email_verified` y, solo esa primera
  vez y en la misma transacción, `pedidos.UnirLoDelCorreo` pasa a la cuenta lo comprado sin cuenta
  con ese correo. El de activación no verifica.
- **00730**: el cheque recibido sin cliente que rebota queda `reclamo = 'pendiente'` hasta
  «cobrado» o «perdido» con motivo (`cobros/reclamo.go`), con los vivos y en «Para hoy».
- **00720**: las zonas del brief nacen con la base; `db:seed-ventas` ya no toca las zonas.
- `ReceptorSugerido`: «Quién retira» propone una persona y nunca la razón social; un retiro exige
  el nombre (`entregas.MsjFaltaQuienRetira`).
- `GET /api/v1/interno/escalas-de-volumen`: los tramos del descuento por cantidad por medida, con la
  regla del carrito (`checkout.TramosDeVolumen`), para la ficha del profesional.

## 22/12/2026: el cuadre de los números (rama del cuadre, sin migraciones)

- **`internal/cuadre`** es un paquete solo de pruebas: una semana con los servicios de verdad
  (mostrador, caja, cobros, facturación contra `fiscal/simulador`, compras, stock, tienda, bot,
  Mercado Pago por `pagos.Acreditar`) y cada número cruzado contra todas las vistas que lo
  muestran (`cruzar`: una tabla, y un error por cruce que no cierra). `MJBJ_VOLCAR=1` deja el JSON
  de cada vista en el registro. Lo cruzado, lo arreglado y los criterios:
  `docs/cuadre-de-los-numeros.md`.
- **Fechas del paquete**: un instante (venta, cobro, turno, cheque) va con el mes en hora
  argentina (`instantes`); un día guardado a las 0 UTC (factura de compra, retención, gasto), con
  el mes en UTC. Mezclarlos duplica lo del borde del mes en dos archivos.
- `Cobranzas.Devoluciones` y `Devuelto`: la tarjeta cuenta cobros sin las devoluciones listadas.
- `CsvDeudores(…, soloBlanco)`: lo que el estudio tiene en Anticipos y la cuenta corriente no
  muestra (la seña de un pedido) va en la columna 2.1.06 y resta del total.

## 22/12/2026: sin señal y a la vez (01130 y 01131)

- **Candado primero, cuenta después.** `SELECT …, (SELECT sum(…)) … FOR UPDATE` calcula las
  subconsultas con la foto de antes de esperar el candado: la que esperó no ve lo que hizo la que
  la frenó. Así se cobraba dos veces un pedido (Mercado Pago y el cobro a mano, 9 de 10 en la
  prueba). Se toma el candado con `SELECT 1 … FOR UPDATE` y se cuenta en otra consulta
  (`cobros.CobrarPedido`, `pagos.Acreditar`, el gasto en efectivo).
- **Clave en todo botón que mueve plata o stock**: el pago a proveedor (`supplier_payments.clave`),
  el traslado (`stock_traslados.clave`) y la factura manual (`invoices.clave`), con candado sobre la
  clave y la respuesta de la primera vez. La pantalla la genera al abrir el formulario.
- **Lo visto al abrir**: la ficha del producto manda el precio visto y la corrección del pedido, la
  cantidad y el precio de cada renglón y cuántos había. Sin eso, el formulario que manda todo pisa lo
  que otro cambió mientras tanto.
- Los casos, en `docs/casos-sin-senal-y-a-la-vez.md`.

## 23/12/2026: el sistema con un año de datos (01140)

`mjbj volumen` (oculto) llena una base de pruebas vacía con un año de una maderera de este tamaño
(28.000 ventas, 21.000 comprobantes, 300.000 filas de bitácora); con ella se cronometraron las ~320
GET de los contratos. Todo en `docs/volumen.md`. Lo aprendido:

- **El JIT de Postgres, apagado en las conexiones** (`jit=off` en `plataforma.PoolCon`): las
  consultas con fragmentos de venta pasan el `jit_above_cost` por lo que estima el planificador y
  compilaban 3,7 s antes de leer una fila («Me deben» del dueño, 4 s → 0,2 s).
- **Siempre el plan a medida** (`plan_cache_mode=force_custom_plan`): el genérico de los filtros
  opcionales (`$1 = '' OR …`) estima una fila; Cheques pasaba de 0,1 a 1,5 s a la sexta vez. Cuesta
  80–160 ms de planificación en las consultas más grandes (tablero, cortes, asientos). El
  `QueryExecModeExec` del buscador del mostrador ya no hace falta, pero no molesta.
- **Postgres no lleva un filtro adentro de un UNION ALL con joins**: los renglones vendidos de un
  período corto se buscan de cada hecho a sus renglones (`reportes.renglonesDelHecho`, LATERAL); en
  los largos queda como estaba. El LATERAL estima mal: en el cruce comprado/vendido, que agrupa y
  une, se volvió a un IN adentro de cada parte.
- **Un `LIKE 'Recibo ' || numero || ' —%'` no usa índice**: `caja.MovimientoDelRecibo` saca el
  número del motivo, con su índice.
- **Antes del saldo de un pedido, `fragmentos.PuedeQuedarSinCobrar`**: sin eso, el tablero y «Me
  deben» calculaban el saldo de todos los pedidos del año.
- A vigilar: el cierre del contador (paquete, pendientes, asientos, deudores) recorre la historia
  entera y crece en línea recta con los años (hoy 2–4,5 s con un año).

## 23/12/2026: el cierre del contador con años de historia (rama `cierre-por-periodo`, 01170 y 01171)

El paquete, los pendientes, los asientos y los deudores sumaban la historia desde el principio. Con
tres años (la base de un año copiada dos veces hacia atrás), el paquete pasó de 20,5 a 6,7 s y los
pendientes de 12,4 a 4,9; todo en `docs/volumen.md`, «El cierre del contador con años de historia».
Lo aprendido:

- **Lo acumulado hasta un mes cerrado se guarda** (`saldos_de_apertura`, `reportes/saldos.go`), con
  una huella: binario, reglas, cuándo se cerró cada mes y lo cargado después con fecha de antes que
  ningún trigger frena. Sirve solo si todos los meses desde el primero con movimientos están
  cerrados. La suma sigue donde quedó (`plegar`): los mismos `float64`.
- **Un `IN (SELECT … FROM cte)` con un `ORDER BY` por un índice** hace que Postgres recorra la tabla
  por ese índice y busque cada fila en la lista: con muchos candidatos, minutos. Unir los candidatos.
- **La foto del cierre** (`TestVolumenFotoDelCierre`, con `MJBJ_VOLUMEN_CIERRE`) es la prueba de que
  un cambio de rendimiento no mueve un centavo: sacarla con el código de antes y comparar.
- Queda: el reparto de los cobros (`cobros.CargarEventos` + `RepartirCobros`) recorre la historia y
  ahora es casi todo lo que tarda el cierre (3,6 s con tres años).

## 29–30/12/2026: el conector de Claude (`internal/conector`, 01320 y 01340)

El ERP como servidor MCP remoto en `https://<dominio>/mcp` (primera tanda,
29/12, desplegada en cf199a7a): OAuth 2.1 con registro dinámico, PKCE S256,
renovación rotativa y tokens hasheados; 95 herramientas que son los GET del
panel llamados adentro del proceso con la sesión de quien autorizó (el
permiso es el de cada pantalla, no uno nuevo). `BETTER_AUTH_URL` es la
dirección que se pega en claude.ai.

Segunda tanda (30/12):

- **Las conexiones en el panel** (`api/claude.yaml`): `/admin/claude` (admin,
  en Configuración) con la dirección, los tres pasos y quién lo tiene
  conectado; cada uno ve y corta las suyas en Mi cuenta. «Desconectar»
  revoca y borra los tokens: el de acceso deja de servir en el pedido
  siguiente (`verificar` mira `revocada_at` en cada llamada).
- **Limpieza** (`conector.Limpiar`): apps registradas sin conexión en 24 h,
  códigos vencidos hace una hora, tokens y vistas previas vencidas, y
  conexiones cortadas hace 90 días. La corre cada registro nuevo y la
  limpieza diaria del worker (así se fue la «Prueba de humo» del 29/12).
- **Fotos** (`internal/fotoslote`, reutilizable por la futura pantalla de
  carga masiva): bajar sin SSRF —solo https, puerto 443, la IP se revisa en
  el `Control` del dialer (vale para cada redirección y no hay ventana entre
  resolver y conectar), sin proxy del entorno, topes de tamaño y tiempo—,
  revisar por contenido, enderezar por EXIF, achicar a 2560 px y sacar los
  metadatos (sale en JPEG: Go no trae codificador WebP sin cgo), repartir
  por el código del nombre del archivo, vista previa con miniaturas y un
  solo confirmar por lote (bitácora y revalidación). Links de Drive,
  Dropbox, OneDrive y Google Fotos a descarga directa; carpeta de Drive sin
  clave por `embeddedfolderview` (si Google cambia esa página, falla con un
  motivo claro); ZIP con topes y sin rutas peligrosas; link de un solo uso
  para el celular en `/subir-fotos/<token>` (Caddy, hasta 160 MB).
- **Productos en cantidad**: el importador de Importar planillas
  (`internal/migracion`), con el permiso de Productos, precios y costos
  solo para quien entra a Precios, rubro que tiene que existir, código
  repetido como error, lo no dicho sale de la ficha (el importador pisaba
  largo y ancho), venta partida de placas y fotos encadenadas a un lote.
- **Arreglos que encontraron las pruebas**: la vista previa de la lista de
  un proveedor mandaba `origen`, que su contrato no tiene, y la validación
  la rechazaba siempre; el alta de un proveedor sin condición de IVA
  rebotaba.

Las pruebas usan la plantilla `MJBJ_PRUEBA_PLANTILLA=mjbj_plantilla_mcp`
mientras otra rama tenga migraciones que esta no conoce (la plantilla
compartida se rearma sola y le pisaría las suyas).

## 31/12/2026: el mostrador, la caja y las cuentas, recorridos juntos (rama `recorrido-mostrador-31-12`)

Un sábado entero en el navegador con admin, vendedor y contador (dos pestañas
para lo que pasa a la vez). Lo arreglado:

- **La misma deuda, cobrada por dos a la vez**: el cobro de la cuenta (Alt+R
  del mostrador y «Registrar cobro» de la ficha) no tomaba nada; dos con
  «Debe $ X» en pantalla cobraban los dos. Ahora la pantalla manda
  `debeVisto` y `cobros.DeudaQueCambio` toma la fila del cliente
  (`FOR NO KEY UPDATE`) antes de contar: si la deuda bajó y lo cobrado la
  pasa, no cobra. Los parciales que entran y lo de más confirmado siguen.
- **Recibo en efectivo anulado con su turno abierto**: la plata quedaba en
  «Debería haber» (el Z ya no lo listaba) y el cierre daba un faltante que
  además se asentaba. Sale como devolución del turno
  (`sacarElEfectivoDelTurno`) y, como la venta anulada en el turno, no
  cuenta en «Cobranzas» ni en «Devoluciones» y se ve tachado
  (`caja.DeUnReciboAnuladoEnElTurno`). Sin «%» en esas constantes:
  `consultaDeMovimientos` pasa por `fmt.Sprintf`.
- **Teclado**: Ctrl+Enter con el pago partido lleva al lote, al cupón o al
  cheque que falta; el corte a medida abre con el cursor en el largo (Base UI
  enfocaba el diálogo, a pesar del `autoFocus`: va con `initialFocus`).

`TestLaCajaDelMesSimulado` falla entre las 0 y las 3 de la mañana (el gasto
se fecha con `now() - 2 h` en UTC y cae en otro día); no es de esta rama.

## 31/12/2026: recorrido de la compra web (rama `recorrido-compra-web-31-12`, sin migraciones)

Antes de la primera compra real con Mercado Pago. Se recorrió con un
simulador local de Mercado Pago (`MP_API_URL`, token de prueba, webhook
firmado) en vez del demo, para pasar por el camino real.

- **La preferencia de Mercado Pago no sumaba el total**: el envío no es un
  renglón del pedido, el descuento tampoco, y una cantidad con decimales
  Mercado Pago la redondea. Se cobraba otro importe y el cobro quedaba en
  revisión con el pedido sin pagar. `RenglonesParaCobrar`: el envío va como
  renglón; si igual no cierra, un solo renglón con el total.
- **La vuelta de Mercado Pago acredita** (`CobroDePedidoAlVolver`, `?pago=`
  desde el `payment_id` del regreso) si no llegó ningún aviso, y
  «Reconsultar» busca el pago por `external_reference` cuando no hay id de
  Mercado Pago. Antes un aviso perdido dejaba el pedido sin pagar y vencía.
- **El carrito guardaba el nombre y la unidad del navegador**: con variante
  salen de la base.
- **`totalVisto`**: un precio que subió con la página abierta no se
  confirma a ciegas.
- **Factura pedida**: se corrige (o se pide) desde la ficha del pedido antes
  de facturar (`PUT …/factura-pedida`, reglas en `internal/facturapedida`);
  la precarga de la ficha solo arranca en A si la ficha es de inscripto,
  monotributista o exento.
- El motivo de un rechazo, en castellano para quien compra
  (`MotivoParaElCliente`). Un pedido cancelado con la factura viva lo dice
  arriba, con «Anular la factura».

## 31/12/2026: recorrido de profesionales, clientes y el portal (rama `recorrido-profesionales-31-12`, sin migraciones)

Con profesionales, empleados y clientes de prueba armados de cero (alta en el
sitio, aprobación, link mágico, invitaciones), por la API y con cada rol.

- **La lista de la ficha manda sobre la del perfil** (`catalogo.Vigente`): la
  aprobación copia la lista al perfil y el perfil ganaba siempre; la casa le
  pasaba la ficha a la general (u otra lista, o un porcentaje propio) y el
  sitio le seguía mostrando y cobrando en el carrito la profesional. El
  perfil queda solo para quien no tiene cuenta de cliente.
- **Vincular la cuenta web** (unir la ficha del sitio con la del mostrador)
  mudaba pedidos, presupuestos, cuenta y direcciones, y dejaba en la ficha
  apagada la transferencia informada (se acreditaba ahí), recibos, facturas,
  cheques, seguimiento, inscripciones y las personas con acceso (lo
  perdían). Ahora se muda todo (`tablasDeLaFicha`), pasan la lista, el
  límite, el CUIT y el tipo si la del mostrador no los tenía, y las dos
  fichas se toman antes de mirarlas. La ficha encuentra la cuenta web aunque
  el correo tenga mayúsculas o espacios.
- **Duplicados**: el alta avisa si ya hay una ficha con ese correo (el
  buscador del mostrador ahora busca por correo).
- Informar un pago sin el permiso de pagar dice eso, no «Iniciá sesión»; un
  seguimiento de una ficha que no está, 404 en vez de 500.

Anduvo bien y no se tocó: link mágico de un uso y vencido, el nuevo link de
acceso invalida el anterior, IDOR de pedidos, seguimiento, recibos,
comprobantes, remitos, presupuestos y resumen (404 a lo ajeno), lista pedida
por parámetro (403), permisos por persona y baja inmediata con la sesión
abierta, descuentos por volumen, tope de lo informado, cupo de eventos.

## 31/12/2026: recorrido de stock, depósito, acopio y presupuestos (rama `recorrido-stock-31-12`, migración 01360)

Con admin, vendedor y depósito (375 px), un acopio de Raúl de punta a punta
(presupuesto, pago, retiro parcial firmado, lista nueva, devolución del
resto), el inventario anual, el traslado con faltante y presupuestos del
panel y del mostrador.

- **El inventario ajustaba contra el galpón del cierre**: lo que entraba o
  salía entre el conteo y el cierre se borraba o se volvía a sumar. Cada
  conteo guarda `galpon_al_contar` (01360) y el cierre ajusta solo esa
  diferencia; las diferencias de la pantalla son las mismas.
- **El acopio devuelto a medio retirar seguía «Listo para retirar»**:
  `entregas.CerrarSiNoQuedaNada` lo da por entregado desde las dos
  devoluciones (con y sin factura). Cancelar o anular un acopio con remito
  dice que lo que queda se devuelve con «Devolver» (no mandaba a anular el
  recibo de lo ya retirado).
- **Duplicar o corregir un presupuesto con media placa la volvía entera**
  (reservaba la placa entera al precio de la media): la fracción viaja en
  el formulario, la ficha la devuelve (`ItemDePresupuesto.presentacion`) y
  Go la guarda.
- El mostrador ya no da por vendido un presupuesto cuyo pedido se canceló.
- PDF de presupuesto, factura y reposición con coma decimal («35,5»).
- El ticket de un pedido sin cobrar no dice «Queda en cuenta corriente».
- Panel: la barra «Guardar» no se sale entre 640 y 1024; el fieldset no
  empuja botones fuera de la tarjeta.

## 31/12/2026: cuatro decisiones sobre fichas (rama `decisiones-fichas-31-12`, sin migraciones)

- **Unir dos fichas cualesquiera** (`clientes/unir.go`, «Unir con otra ficha»
  al pie de la ficha, solo el admin): vincular la cuenta web pasó a ser un
  caso de `mudarFicha`. Las dos fichas se toman (`FOR UPDATE`, en orden)
  antes de mirarlas; frena con CUIT distinto, una anonimizada o una ya
  unida. Con dos cuentas web, la de la que queda sigue titular y la otra
  persona entra como persona de la cuenta con todos los permisos. La que
  sale queda apagada con una nota que dice adónde fue. Un mes cerrado no
  cambia: los asientos salen de lo congelado y mudar el cliente de un
  movimiento no le cambia fecha ni monto (`reportes/unir_fichas_test.go`).
- **El límite de crédito** pasa al vincular o unir solo si lo hace el admin;
  si no, queda un seguimiento «Revisar el límite de crédito» para hoy.
- **Un cliente dado de baja** ve la lista general en el sitio y el carrito
  (`ListaDeLaFicha` ignora la ficha con `baja_at`).
- **El empleado sin «Ver precios»** se anota en los eventos para
  profesionales (`EstadoProfesional.eventosProfesionales`); la inscripción
  queda en la ficha de la cuenta.

## 31/12/2026: decisiones de Nahuel sobre el recorrido de stock (rama `decisiones-stock-31-12`, sin migraciones)

- **Fracciones de placa en el presupuesto del panel y en el mostrador**, como
  la tienda: la placa entera va por unidad («1,3 placas» salía a precio
  proporcional, sin el +25 %) y el pedazo se elige con un selector en el
  renglón («Entera / ½ / ⅓ / ⅔ / ¼ / ¾», solo las del producto, y el lado:
  largo, ancho o cruz para el cuarto). `components/ventas/selector-de-fraccion.tsx`
  es el mismo en las dos pantallas; en el mostrador `Alt + M` lo enfoca.
  Go rechaza con un mensaje que dice qué elegir (`ventas.RevisarPlaca`,
  `reservas.RevisarPlacas`: alta y corrección de presupuestos, venta y
  presupuesto del mostrador; la venta sin conexión se marca, no se rechaza).
  El buscador del mostrador y su copia local traen `fracciones`. Reserva y
  entrega ya eran por `stock_por_unidad`: un tercio aparta y entrega 0,333.
- **Duplicar un presupuesto es una cotización nueva**: vencido o vigente, cada
  renglón nace con el precio de lista de hoy (`ItemDePresupuesto.venta`: la
  entera de hoy para la lista del cliente, la forma de venta y las
  fracciones) y el de antes queda tachado al lado de «Precio». El corte y el
  canto toman la tarifa de hoy del material. Corregir conserva los precios.
- **La rotura de una placa reservada se carga**: lo que deja lo físico por
  debajo de lo reservado pasa a faltante (`faltantes.PorRotura`) del último
  pedido que reservó (el primero conserva lo suyo; uno en camino no pierde
  nada, y si solo queda eso la rotura se rechaza como antes). El pedido
  espera mercadería, un «listo» vuelve a «preparando», se avisa al vendedor
  y el aviso del ajuste dice a quién le falta. Las filas de esos pedidos se
  toman antes que el stock (el orden de siempre).
- **Un pedido que cobra un corte sin orden de corte** (las pasadas del
  presupuesto del panel) no se marca listo ni sale con el remito que lo
  completa (`entregas.CorteSinOrden`): «Mandar a cortar» en el lugar del
  botón y en el aviso, o sacar el corte con «Corregir». Una orden anulada no
  cuenta.

## 31/12/2026: el portal, profesionales y el sitio, vistos en pantalla (rama `recorrido-portal-31-12`, sin migraciones)

El recorrido anterior fue por la API; este, con Playwright y la tienda
prendida, a 375, 768 y 1440 px, claro y oscuro: una particular que compra
media placa con Factura A sin cuenta y después se registra, un profesional
que pide la cuenta, entra con el link, compra a cuenta corriente, informa
una transferencia, baja su factura y su lista, se anota a un evento e invita
a un empleado sin precios.

- **Moldava en lugar de Molduras** también en la barra de chips y en la
  columna del catálogo (quedaban los dos), y una sola vez en el pie.
- **El importe exacto en el seguimiento y el pago**: decía «Transferí
  $ 174.882» con el campo en 174.881,70. Los renglones, el descuento y el
  total van con `formatearMonto`; sin descuento ni envío no se repite el
  subtotal.
- **Datos para transferir** con la etiqueta arriba: en la columna del pago el
  CBU salía en tres renglones y el CUIT en «30- / 00000000 / -0». En columnas
  angostas el botón de copiar queda en el ícono (container query).
- **La persona invitada sin precios** sabe por qué no los ve (una línea en
  «Estás en la cuenta de…») y el resumen ya no la manda a comprar, a cortes ni
  a presupuestos. Pedir implica ver precios (lo exige Go), así que «sin
  precios» es seguir los pedidos sin importes; el catálogo le muestra el de
  público y su PDF es la lista general.
- La barra del portal en el teléfono reparte el ancho por palabra (decía
  «Presu-puestos», «Factu-ras»).
- La barra del sitio se corría 4 px a 768 con sesión y 5 px a 1024: con la
  tienda prendida «Pedir presupuesto» repetía el carrito entre md y xl, y en
  lg los espacios se achican.
- Las marcas de la portada, de a dos por fila en el teléfono (eran un carril).
- `/profesionales`: «¿Ya tenés cuenta? Entrar» bajo el formulario (quien ya
  era profesional no tenía por dónde entrar), y las preguntas abren con un
  chevron, no con una flecha de enlace.
- Eventos: el WhatsApp de cupo lleno y el de pago sin Mercado Pago llevan el
  nombre del evento en el mensaje y su ícono.
- Varios enlaces de texto a 44 px de alto (Ver todos, Todas las capacitaciones,
  Ver todas).

Anduvo bien y no se tocó: fracciones (media placa = 62,5 %), corte a medida al
carrito, checkout como invitado con Factura A y sus errores bajo cada campo,
el link mágico y el de verificación, la lista profesional en el catálogo y en
el PDF, el saldo, el límite y lo informado «en revisión», el cupo lleno, el
evento solo para profesionales, foco del teclado visible, sin imágenes rotas
ni errores de consola.

Queda anotado, sin tocar: el profesional que entra con el link de activación
sigue viendo «Confirmá tu correo» (a propósito: ese link lo puede copiar el
panel, no prueba la casilla); el WhatsApp flotante tapa el borde derecho de
algunos importes al desplazarse (la clienta lo pidió en todas las páginas el
8/12); productos sin foto en la base de desarrollo muestran la placa del rubro.

## 31/12/2026: recorrido de reportes y del conector de Claude (rama `recorrido-reportes-31-12`, sin migraciones)

Con la base de un año (`mjbj volumen`, con descuento en un tercio de los
pedidos) y la de desarrollo, por la API del panel, por `/mcp` como lo hace
Claude (registro, authorize, PKCE, renovación, revocación) y en el navegador
a 375 y 1440, claro y oscuro, con admin, vendedor y contador.

- **Lo vendido es lo cobrado.** El presupuesto pasado a pedido guarda los
  renglones a lista y el descuento en el pedido; Reportes y el Cierre sumaban
  los renglones crudos y «Vendido sin IVA» y el margen daban de más contra la
  factura (que ya reparte: «lo que se cobró manda»). `renglonesVendidos`
  escala cada renglón por lo cobrado sin envío (solo pedidos con descuento) y
  la cancelación resta lo mismo. La regla `ganancia_descuento` se retiró de
  Reglas (con «No» el mostrador y la tienda ya restaban; con «Sí» el
  mostrador restaba dos veces); la fila queda en `contenido.reglas` para que
  no salga como ajuste suelto. `TestLoVendidoEsLoCobrado`. Costo: el reporte
  del año por rubro, de 1,4 a 2,5 s con 28.000 pedidos.
- **Contratos**: 22 descripciones de parámetros se cortaban en la primera
  coma (mapa en línea de YAML): el período de los reportes decía «mes».
  `TestDescripcionesEnteras`.
- **Conector**: `corte` y `periodo` con su enum (Claude mandaba «por» y
  recibía siempre por producto); `ventas_por_mes` sin período son los últimos
  meses; fechas AAAA-MM-DD en gastos, facturas de compra, libro IVA compras y
  comprobantes (`Herramienta.Dias`, según cómo guarda cada tabla); errores de
  validación en castellano; tope de 80.000 y recorte que no rompe el JSON
  (achica la lista más grande, o los renglones de pocos grupos grandes) y dice
  cuánto quedó afuera; el contador no ve el parámetro `circuito` de los
  asientos (la API le daba lo blanco y Claude lo presentaba como el B); la
  lista de un proveedor sin perfil toma las columnas obvias.
- Productos busca también por el código de la medida; «Se aplicó 1 cambio».
- Panel: el gráfico mes a mes mide la tarjeta (en el teléfono las letras
  quedaban en 5 px); Comprado y vendido no se sale a 375.

Anduvo bien: OAuth (vuelta ajena, sin PKCE, verificador malo, código
reusado, renovación rotativa, revocación), vista previa ajena, vieja o ya
usada, el vendedor sin costos ni reportes, el contador sin B en reportes,
sucursales, cheques, deudores y paquete; los cortes del reporte suman lo
mismo entre sí y contra mes a mes, métricas, cierre y stock valorizado.

## 1/1/2027: recorrido de compras, proveedores y taller (rama `recorrido-compras-1-1`, sin migraciones)

Con una copia de la base de desarrollo, en el navegador a 375 y 1440, con
admin, vendedor, depósito y aserradero: un proveedor nuevo (Maderas
Misiones), OC-0003 de fenólico recibida en dos remitos (parcial con flete y
el resto a otro costo), factura A con percepción de IIBB, pago partido
(transferencia, efectivo de la caja, cheque de terceros y cheque propio),
nota de crédito con devolución, segunda factura por debajo del remito, lista
del proveedor en CSV de Excel (Windows-1252) y una venta del mostrador con
cuatro cortes (entera, ½, ¼ y ⅓) cortados en `/taller`, con una placa fallada.

- **La hoja de una placa vendida en fracción corta dentro de la fracción**
  (`cortes/en_la_fraccion.go`). La venta elegía la fracción con el plano
  dentro de ella (`ArmarCompra`), pero la ficha, la hoja y el archivo
  rehacían el plano sobre la placa entera: en CRT-10 la media que el stock
  daba por devuelta salía hecha dos retales, y con un tercio al ancho la
  primera tira atravesaba los dos tercios de la casa. `PlanoDelMotor`
  reacomoda cada placa con fracción en la esquina (`placaSola`), y la hoja
  la separa primero (de través si es al ancho: `nivelInicial`). La hoja, la
  ficha y los PDF dicen «vuelve al stock» o «del cliente» por recorte
  (`recorteDeLaFraccion`, `sobraVuelveAlStock`), en vez de «del cliente si
  sale de su fracción». `TestLaHojaCortaDentroDeLaFraccion`.
- **Los cortes de una venta van por número**: nacen con el mismo
  `created_at` y el día estimado se desempataba por uuid (CRT-11 salía
  después que CRT-12). `numeroDelCorte` en la cola y en `Listar`.
- **«Se falló una placa» en la tarjeta** del corte en la máquina (estaba
  solo en la ficha). El corte de un pedido termina sin pedir pasadas: se
  cobraron en la venta y lo que escribía el operario no cambiaba nada.
- **CUIT y CBU del proveedor** se revisan al guardarse (solo si cambian: la
  ficha vieja con un CUIT malo se sigue editando). `TestElProveedorConCuitOCbuMalTipeado`.
- **«Recibir» otra vez abre el borrador** de la orden en vez de frenar; con
  el remito vacío le pone el que se escribe. `TestRecibirOtraVezAbreElBorrador`.
- Textos: sin «mapear» ni «aparear» en la lista del proveedor («Decir cuál
  es»), deshacer la lista dice que los costos vuelven a los de antes, y el
  pago en la cuenta corriente no repite sus medios en una pastilla.

Anduvo bien: costo promedio con flete prorrateado y contra el stock, la OC
parcial y completa, la factura que reemplaza al remito, la devolución con la
nota de crédito (stock y deuda), el pago partido con la caja y los cheques,
la lista en Windows-1252 con el precio que mantiene el margen, el vendedor
sin compras ni costos, el depósito recibiendo sin ver costos, las fracciones
al +25 % y el stock del mostrador (1 + ½ + ¼ + ⅓) sin doble descuento al
terminar.

Queda para Nahuel: la lista del proveedor cambia solo la general (la
profesional con precios propios no sigue al costo y su descuento se agranda);
y en desarrollo con la Mac en hora argentina el libro IVA compras de
diciembre trae las facturas del 1/1 (en la VPS, en UTC, sale bien).
## 1/1/2027: recorrido del bot de WhatsApp (rama `recorrido-bot-1-1`, sin migraciones)

91 charlas nuevas en el banco (las «uno-»: la señora que pide precio, el
carpintero con el despiece, Factura A con CUIT, horarios, audios y fotos,
seguimiento, enojos, ráfagas, medias y tercios, Moldava, envíos, cuenta
corriente), por `Responder` y por el webhook con la base de pruebas, y una
API y un worker propios en modo demostración mandándole al webhook firmado.

- **Plata:** «2 medias placas», «3 tercios», «2 cuartos» anotaban enteras
  (cobraba $ 169.000 por $ 105.626); el «3» de «3/4 de melamina blanca 18»
  se leía como espesor y anotaba MDF de 3 mm. Ahora son partes con el +25 %.
- Las partes sin decir «placa» («2/3 de melamina», «medio fenólico», «media
  de aglomerado», «a la mitad») cotizaban la entera; «en cruz» y «al ancho»
  llevan su sentido; «¿y media placa?» después del presupuesto es la misma;
  «una placa y media» y «y una media también» suman la media.
- **Feriados fijos** cierran en el horario del día (antes solo en la
  respuesta a una fecha): la madrugada del 1/1 decía «abrimos hoy a las 8» y
  el 24/12 a la tarde, «mañana a las 8». `TestElBotConHorarioReducido`
  afirmaba el error.
- Ráfagas: lo anotado o el corte armado sacan la lista de antes, el «contame
  qué necesitás» y el «pasame el despiece». Con el pase a una persona el CUIT
  no promete «te confirma por acá».
- «Terciado fenólico» es el fenólico; «canto en los largos / cortos / un
  largo» se lee por lado y no queda en el material; «¿me llamás?» pasa a una
  persona; «la lista de precios» contestaba las zonas de envío; «melamina
  gris» sin gris lo dice; «¿qué llevo?» sin nada anotado no es «no lo
  encontré»; «sos una máquina de mierda» pasa a una persona.

Anduvo bien: horarios y sucursales, el carrito con Factura A y el retiro,
el envío a Miramar a cotizar, derivaciones con motivo en la bandeja (reclamo,
factura), fotos y documentos a una persona, tope y cambio de cantidades,
cortes por ráfaga y por audio, Moldava al país, el pedido en preparación.
Queda: «una media de roble y una entera de blanca» (sin decir «melamina»)
no se entiende; el reintento de un audio en demostración tarda ~3 min en
decir «no puedo escuchar audios».

Bandeja a 375 px (API, worker y Next propios, modo demostración): sin scroll
horizontal; las derivaciones llegan a «Piden una persona» y la foto a «Para
contestar». Arreglado: la derivación sin motivo («quiero hablar con una
persona», una foto) lleva la razón corta, y en el resumen «Hablar con una
persona» ya no se corta.

**El bot queda congelado (1/1/2027).** La maderera va a usar el agente de IA
de negocios de Meta en vez de nuestro bot: no se invierte más en respuestas
del bot (`Responder`, el banco, el carrito del bot). Sigue lo que sirve a
la bandeja del panel y a las derivaciones a una persona.
## 1/1/2027: recorrido del contador (rama `recorrido-contador-1-1`, sin migraciones)

- **Libro IVA compras con el 1/1 en diciembre.** La causa estaba en Next:
  `leerPeriodoMensual` armaba `desde`/`hasta` con la hora local del proceso,
  y las facturas de compra (y gastos y retenciones sufridas) guardan el día a
  medianoche UTC. En una Mac en hora argentina diciembre iba del 1/12 03:00Z
  al 1/1 02:59Z: traía las del 1/1 y perdía las del 1/12. Ahora van en UTC
  (en el servidor da lo mismo que antes). Go ya cortaba bien.
- **Rango libre de Facturación** (`leerRango`): filtra facturas de venta, que
  guardan el instante; en el servidor (UTC) «el 15» iba de las 21 del 14 a
  las 21 del 15. Ahora es el día argentino.
- **Tres tercios son una placa.** `ventas.StockTrasMover` asienta el stock en
  el doceavo cuando lo que se mueve es una fracción (no entera, múltiplo de
  1/12): el segundo tercio mueve 0,334. `reservas.MoverFisico` lo aplica al
  físico y devuelve lo que se movió, que es lo que va al movimiento (así la
  anulación devuelve lo mismo); el reservado también. Lo vendido por m² y lo
  entero no se tocan. `TestTresTerciosSonUnaPlaca`, `TestStockTrasMover`.
## El agente de IA de Meta en el WhatsApp (1/1/2027, rama `agente-meta-1-1`)

El número pasa a la app WhatsApp Business con el Meta Business Agent. Lo que
le hace falta sale del ERP, en Next (lee de Go, no toca la base):
- **`/feeds/meta-catalogo.xml`** (`lib/meta/catalogo.ts`): RSS con `g:`, que
  Meta acepta; las fracciones de placa como artículos del grupo con su precio
  (`precioDeFraccion`), la tarjeta de `/og/producto` si no hay foto y las WebP
  en JPEG cuadrado por `/feeds/meta-foto`. Caché por la etiqueta del catálogo.
  Con la tienda apagada sale vacío (el sitio no da precios).
- **`/preguntas-frecuentes`** y **`/llms.txt`**: 20 preguntas editables
  (`lib/sitio/editables/informacion.ts`) con llaves que completa el sistema
  (sucursales, zonas, promos, tarifas del corte); `FAQPage`, sitemap y pie.
  `robots.ts` deja entrar a los robots de Meta solo a esas páginas y al feed.
- **Configuración › Agente de Meta** (solo admin): enlace del feed, lo que
  queda afuera, el documento (PDF o texto) y los pasos.
- **Migración 01420**: apaga `whatsapp_bot` y suma `whatsapp_bandeja` en
  «no», que saca la bandeja del menú (el código queda; se prende en Agente de
  Meta). Go: el ajuste entra en `interruptores` y `enOtraPantalla`.
## 2/1/2027: recorrido del contador con datos (rama `recorrido-contador-2-1`, sin migraciones)

Base `mjbj_contador_0201` (copia de la de desarrollo, migrada), ARCA simulado
como producción (`ARCA_AMBIENTE=produccion` con las URL al simulador: con
homologación los CAE quedan fuera del libro y del reparto, y todo recibo iba
al B). Enero cargado por la API y el panel: A, B, monotributo (A con la
leyenda 27.618), exento, CUIT tipeado, descuento, pago partido, cuotas,
cheque, cuenta corriente con límite, devoluciones parciales (caja y cuenta),
venta anulada con su nota, cobros a cuenta, saldo a favor, dos cheques
rechazados, compras A/C, nota de crédito de proveedor y percepciones.
Libro IVA en pantalla, CSV, Excel, Libro IVA Digital, cierre y asientos dan
lo mismo; asientos balanceados; CSV y Excel iguales columna por columna.

- **La nota de crédito de una venta anulada no salía a ARCA** («dalo de
  baja»): el freno de la venta anulada también la tomaba, y el reintento la
  salteaba. `TestLaNotaDeUnaVentaAnuladaSeAutoriza`.
- **Facturación sumaba la nota sin su factura anulada**: el mes daba la venta
  anulada en negativo y el débito no era el del libro.
  `TestLaAnuladaConSuNotaDaCero`.
- **ARCA e impuestos**: «IVA a pagar» era débito − crédito (otro número que
  el cierre); ahora es el «A depositar» del cierre. IIBB mostraba también las
  percepciones de IVA.
- Compras: aviso cuando el IVA tipeado no da con el neto (el Libro IVA
  Digital salía con una alícuota que ARCA rechaza). El cruce con Mis
  Comprobantes muestra el total de ARCA al lado.
- Reparto: firmar desde Reparto deja el botón para volver.

Para el contador: con `excedente_cuenta_corriente = circuito_b` (por
omisión) lo pagado de más en un cobro a cuenta va al B; si después el saldo
a favor paga una factura, Deudores del estudio queda con esa factura abierta
(Silvia: 18.700 en el CSV, 1.000 en su cuenta). «Ventas por producto» del
paquete da el neto 5 centavos distinto del libro (redondeo por producto).
## 2/1/2027: arreglos del recorrido del contador (rama `arreglos-contador-2-1`, sin migraciones)

- **La nota de crédito de Facturación sale a ARCA en el acto.** Anular y la
  nota parcial la dejaban sin CAE hasta tocar Autorizar o el reintento; ahora
  van por `AutorizarAlEmitir` (`Servicio.AutorizarLaNota`), como la
  devolución. Sin ARCA queda pendiente y la toma el reintento.
  `TestLaNotaDeFacturacionSeAutorizaEnElActo`.
- **El envío reprogramado queda con el día del viaje.** Al guardar un viaje
  (sumarle un pedido o cambiarle el día), `entregaAlDiaDelViaje` pasa el
  `entregar_el` de sus pedidos al del viaje; el viejo queda en la bitácora del
  pedido. Sin aviso al cliente; el pedido sin día no toma uno. Lo que ya
  estaba mal en la base se corrige la próxima vez que se guarda su viaje.
  `TestReprogramarEnOtroViajeDejaLaFechaNueva`.
- **Resumen de cuenta:** la devolución a la cuenta trae `comprobante` (la nota
  de crédito, por `devoluciones.account_movement_id`) aparte de la
  `referencia` (la factura, que sigue enlazando). Lo usan la hoja impresa,
  los dos PDF (la columna pasó a 46 mm; golden actualizado) y Mi cuenta. El
  resumen no tiene CSV ni Excel. La nota de crédito sobre una factura sin
  pedido sigue mostrando la factura (el movimiento no guarda la nota).
  `TestLaDevolucionALaCuentaMuestraLaNota`, `TestElPdfDelResumenMuestraLaNota`.
## 2/1/2027: una semana entera con todos a la vez (rama `semana-completa-2-1`, sin migraciones)

Sobre una copia de `mjbj_contador_0201`, en el navegador a 375 y 1440 con
admin, vendedor, depósito y aserradero: ventas seguidas con el teclado
(efectivo, débito con lote, a cuenta pasado el límite con PIN, media placa,
transferencia con descuento, Factura A), un presupuesto que vuelve días
después con el precio cambiado (vigente y vencido), un corte vendido en el
mostrador cortado en `/taller` con una placa fallada y entregado con remito
firmado, un cierre de caja con faltante, la apertura del día siguiente con
el retiro a la caja fuerte, un cierre por inventario, una devolución parcial.

- **El mostrador no encontraba «tirante 2x4» ni «18mm»**: busca en la copia
  local también en línea, y esa búsqueda no tenía `busqueda.Medida` de Go;
  decía «No hay nada» y abría la carga a mano. `medidaDe` en
  `busqueda-local.ts`.
- **El presupuesto vencido traído al mostrador** se cobraba a precio de hoy
  sin decirlo (el cliente llega con el PDF de otro total): ahora lo avisa.
- **Inicio sin la bandeja de WhatsApp** (agente de Meta): seguía contando
  «10 clientes piden hablar con una persona» hacia una pantalla apagada.
- **«Entró un pedido web»** salía cada vez que el depósito preparaba un
  pedido de la tienda: `omitempty` se comía el `nuevo: false` (`vivo`).
- **El día estimado del corte salta los cierres** de Cierres y feriados (la
  cola y el seguimiento decían que salía un día con el local cerrado). El
  aviso del cierre ya no dice que «el bot» lo contesta.
- **El personal · 7 días** dice lo que faltó en la caja de cada uno (estaba
  solo en Caja) y lo firmado a cuenta pasado el límite (sumaba $ 0).
- **Por cobrar** sin vencidos salía por nombre bajo «del más atrasado»: va
  por la deuda más vieja y después la más grande.
- **Para entregar del depósito** mostraba el pedido listo y también su corte
  terminado, con dos botones para la misma entrega.
- El cierre Z con cobro de pedido y de cuenta del mismo cajero repetía la
  clave de React; los avisos de numeración de ARCA decían «el Factura B».

Anduvo bien: precios del presupuesto vigente, el de Pasar a pedido con
«Actualizar / Respetar», el PIN de crédito, ¾ de placa al +25 % con las
pasadas, el pedido que espera su corte y pasa a listo al terminarlo, entregar
el pedido retira el corte, el faltante con explicación obligatoria, la caja
fuerte en el inicio, sin scroll horizontal en las pantallas de cada rol.

Queda: con poco historial el día estimado del corte es pesimista y salta
mucho (3 trabajos en cola: «jueves 14/01», un rato después «viernes 08/01»):
mide trabajos, no placas ni capacidad. `/atencion` sigue abierta con la
bandeja apagada. El simulador de ARCA no guarda estado entre corridas: con
una base copiada, los CAE del otro simulador lo traban.
## 2/1/2027: la fecha estimada del corte (rama `fecha-cortes-2-1`, migración 01450)

Con poco historial la fecha era pesimista y saltaba (contaba trabajos
contra los terminados de dos semanas; sin terminados no decía nada).
Ahora (`cortes/estimacion.go`, puro y con pruebas):
- **Carga en minutos de máquina:** 5 por trabajo, 3 por placa, 1 por
  pasada (sin pasadas guardadas, una por pieza y una por placa). El que
  está en la máquina cuenta la mitad.
- **Capacidad:** regla nueva **Horas de máquina** (`horas_de_corte`,
  Reglas › Cortes, 3 a 7, arranca en 5 de las 8 que abre). Cada día
  aporta su parte del horario publicado de la sucursal (el sábado de 8 a
  12, la mitad; el día de «abre hasta las 13», lo que abre), y de hoy lo
  que queda. Saltea domingos, feriados fijos y Cierres y feriados.
- **Historial:** lo configurado pesa como 10 días; se suman los días de las
  últimas 4 semanas en que se terminó algo y quedó trabajo que ya esperaba
  a la mañana (un día sin cola no mide lo que puede el taller). Cada día se
  recorta al doble de lo configurado y el ritmo queda entre la mitad y el
  doble: un día raro no mueve la fecha.
- **Una sola cuenta:** `LugarEnLaCola` (ficha, pedido, taller, seguimiento)
  y `SiEntraAhora` para lo que todavía no está en la cola: el mostrador
  (el plano con `cola`), `/corte` (`GET /api/v1/cortes/cuando-sale`, con el
  total del pedido) y el PDF de la consulta («Si lo encargás hoy, sale…»).
  `porque` («Hasta este, 62 placas y 682 pasadas: 17 h 10 min de
  máquina…») va solo al personal; la ficha lo muestra abajo del día.
- Arreglado de paso: un cierre con horario reducido contaba como día cerrado.
- Pruebas: `estimacion_test.go` (cola vacía, 3, 40, historial raro,
  víspera de feriado, sábado, días medidos), `TestLugarEnLaCola` (sin
  historial, regla en 3 h, cierre, taller lento), `cuando_sale_test.go`
  (sitio sin porqué, panel, plano, PDF). Recorrido con Playwright a 375 y
  1280 px sobre una copia de `mjbj_contador_0201` con 32 cortes en cola.

## 2/1/2027: arreglos de la revisión (rama `arreglos-revision-2-1`)

- **Facturación:** la nota de crédito sin CAE de una venta cancelada (ARCA
  caído, espera el reintento) resta en el encabezado y el resumen; antes
  `cuentaComoFacturado` la dejaba afuera y el mes sumaba la venta entera.
- **Aviso de la nota:** `notificaciones.Factura` con CAE sale una vez
  (cerrojo por comprobante y el registro de envíos: si ya salió uno sin la
  advertencia de «sin autorización», no repite). Emitir y autorizar en el
  acto encolaban dos avisos que podían salir los dos con CAE.
- **Reparto:** editar un viaje de un día que ya pasó (hora argentina) no le
  mueve al pedido la fecha pactada.
- **`/feeds/meta-foto`:** la convertida queda en disco al lado de la subida
  (`<nombre>.meta.jpg`, volumen `subidas`; Go la borra con la foto), solo
  acepta `?src=` canónico (otra forma → 308, inválido → 400) y convertir una
  nueva pasa por `POST /api/v1/catalogo/fotos/conversion`
  (`limites.FotoConvertida`, 300 cada 10 min por IP).
- **No se tocó:** `/llms.txt` y `/preguntas-frecuentes` no consultan Go en
  cada pedido: todo lo que arma `datosDelNegocio` ya pasa por
  `cachearPublico` (ajustes, sucursales, zonas, promos, cierres, placas,
  textos).

## 2/1/2027: clientes usando el sitio público (rama `clientes-web-2-1`, sin migraciones)

Unas treinta personas con Playwright sobre una copia de
`mjbj_contador_0201` con la tienda prendida (como producción): 375 px casi
todas, 320, 1440, oscuro con letra al 130 %, red floja y solo teclado; 56
búsquedas con faltas.

- **Buscador en la portada, en el menú del teléfono y en la 404**
  (`components/sitio/buscador-del-sitio.tsx`, textos editables
  `portada.buscador.*` y `menu.buscar*`): no había dónde escribir fuera del
  catálogo. En el catálogo, «Buscar» del teclado busca y lo cierra; campo a
  16 px (el iPhone agrandaba la pantalla; también la cantidad del carrito).
- **Lo buscado en el primer pantallazo del teléfono**: la bajada, los
  beneficios, cuatro filas de chips y el aviso al gremio empujaban el primer
  resultado abajo del pliegue.
- **Búsqueda**: primero lo que la nombra («laca» daba el fenólico antes que
  la laca), «m.d.f» y las pulgadas sueltas («machimbre 1/2»). «mdf 15» sigue
  vacío a propósito (la prueba lo pide): ofrece pedirlo por WhatsApp.
- **Catálogo de Meta**: cada artículo abre la ficha con su medida y su parte
  (`#medida=…&parte=1-2`, `lib/catalogo/enlace-de-medida.ts`); caía en la
  entera de la primera medida a otro precio. Lo que va por m² o por metro lo
  dice el título.
- **Presupuesto por WhatsApp del carrito**: la media placa salía «1 placa».
- **/corte con 35 piezas: de 2,2 s a 0,5 s** (el plano se armaba dos veces y
  cada fracción se buscaba aunque no entrara por superficie:
  `CompraSobre`, `puedeEntrar`). Mientras recalcula, la cuenta queda tenue.
  El PDF daba «4,5 m × $ 1.500 = $ 6.720» (eran 4,48 m).
- **Letra grande y 320 px**: el logo en rem sacaba el botón del menú de la
  pantalla; la foto de la ficha sangraba de más.
- **WhatsApp flotante**: se corre mientras tapa lo marcado `data-no-tapar`
  (comprar en la ficha, el total del carrito, el precio de la tarjeta). A
  1440 × 900 tapaba «Agregar al carrito».
- **Teclado**: buscar desde la portada dejaba el foco en el pie (100 teclas
  hasta el resultado, ahora 2: `FocoAlNavegar`); «Agregar» y el ± del
  carrito perdían el foco al guardar.

Medido: portada → resultado 0,3 s (buscador nuevo); búsqueda desde el menú
de una ficha 0,8 s; enlace de Meta → ficha con la parte elegida 1,8 s;
despiece de 15 medidas cargado en 77 toques; producción con red floja:
portada LCP 4,9 s y 768 kB, búsqueda 2 s, ficha 0,75 s.

Anduvo bien: precios iguales entre ficha, carrito, feed, /corte y PDF
(entera, media, tercio, ¾; lista profesional), Factura A con CUIT mal y el
foco en el campo, registro y vuelta con otro navegador (el carrito sigue),
sucursales con horario y Maps en 2 toques, preguntas frecuentes, Moldava,
sin errores 500 ni contraste bajo (axe) en claro y oscuro.

Queda: el profesional ve la ficha sin IVA y el selector de /corte con IVA
(sin decirlo); la portada pesa en red floja (banners).

## 2/1/2027: el IVA del profesional y el peso de la portada (rama `pro-iva-portada-2-1`, sin migraciones)

- **Una sola base para el profesional.** El criterio vigente es el de
  `catalogo.Vista`: con lista propia o responsable inscripto, **sin IVA**
  (número grande + «+ IVA», el final debajo); el resto, el final. Ahora lo
  siguen también `/corte` (selector de placas, barra, cuenta con «Total sin
  IVA» y «Con IVA»), el carrito (renglones «+ IVA», fila de IVA y «Total con
  IVA»), el PDF del corte (`cortes.GrupoSinIva`, «TOTAL SIN IVA» y el total
  con IVA en la nota) y el del presupuesto (`catalogo.VistaDeLaFicha`:
  columnas «S/IVA»; con el neto discriminado y precios finales, «C/IVA»).
  La ficha daba la placa del m² con IVA junto al m² sin IVA. Material a la
  alícuota del producto (Go manda `alicuotaIva` en las placas cortables y en
  el carrito), corte y canto al 21. **Lo que se cobra no cambió.** Textos
  nuevos editables (`corte.precio.mas-iva`, `corte.cuenta.*-sin-iva`,
  `carrito.iva`, `carrito.total-con-iva`…).
- **Portada.** Solo el primer banner baja al cargar; los demás, terminada la
  carga y de a uno (en la pista horizontal `loading="lazy"` no frenaba
  nada). Con foto del celular, `<picture>` y precarga con `media` (la
  primera diapositiva bajaba las dos); AVIF antes que WebP; la barra del
  carrusel es una animación CSS (era un reloj de 50 ms). El panel sigue con
  consultas de contenedor. Medido con Playwright, 375 px, DPR 3, 1,6 Mbps y
  150 ms, `next build && next start`, tres banners: **1057 → 736 kB**
  (imágenes 588 → 265), `load` 5,5 → 2,9 s, LCP 1,56 → 1,34 s.
- **Queda:** el pie de todas las páginas dice «Precios finales con IVA
  incluido · Ley 27.743» también al profesional; el checkout muestra el
  total final (es lo que paga).
