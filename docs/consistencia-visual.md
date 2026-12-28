# Consistencia visual (28/12/2026)

El sistema creció pantalla por pantalla y con muchas manos. Esta pasada buscó
lo que se ve distinto sin motivo y lo llevó a piezas compartidas, no pantalla
por pantalla. No cambia la identidad: marca, tipografías y el naranja quedan
como estaban. Lo que se hizo fue unificar todo hacia lo que ya era el estándar
del panel.

Una prueba lo cuida: `tests/consistencia-visual.test.ts` (abajo).

## El sistema: qué pieza para qué

### Botones: `boton()` (`components/ui/boton.ts`)

Son clases y no un componente, porque el mismo aspecto lo llevan un `<button>`,
un `<Link>` y un `<a>` de descarga.

```tsx
<button className={boton()}>Guardar</button>                               // principal, 40 px
<Link href="…" className={boton({ tono: "secundario" })}>Ver todos</Link>
<button className={boton({ tono: "peligro", tamano: "grande" })}>Anular</button>
<button className={boton({ tamano: "grande" }, "w-full sm:w-auto")}>Cobrar</button>
```

| Tono | Para qué |
|---|---|
| `principal` | La acción de la pantalla o del diálogo, en naranja e inflada. Una por lugar. |
| `secundario` | Las demás acciones: relieve leve, sin color. |
| `peligro` | Lo que no tiene vuelta (anular, borrar): rojo lleno, inflado como el naranja. |
| `fantasma` | Una acción menor dentro de un renglón, sin superficie. |

| Tamaño | Alto | Dónde |
|---|---|---|
| `chico` | 36 | dentro de un renglón |
| `normal` | 40 | el de siempre |
| `grande` | 44 | el que cierra un formulario o un diálogo |
| `enorme` | 56 | el mostrador |

En el teléfono y en las pantallas táctiles todo sube a 44 px (el taller, a 56)
por las reglas de `globals.css`. El relieve no vive en `boton()`: lo pone
`globals.css` por la clase de color (`.bg-accion`, `.bg-destructive`) y por
`.border` más la altura, así que un botón hecho con la función se infla solo.

El segundo argumento es para la **ubicación** (`w-full`, `mt-3`, `flex-1`),
no para el aspecto. Si un botón necesita otro color, es otro tono.

`Button` de `components/ui/button.tsx` (shadcn) sigue para lo que lo usa por
dentro de los componentes de Base UI (disparadores de menús y diálogos, el
interruptor de tema). Lo nuevo va con `boton()`.

### Selectores: el carril

Un grupo de opciones donde una está elegida («Todas / Casa Central /
Aserradero», «En curso / Historial», «Contado / Cuenta corriente») es un
carril hundido con la opción elegida en relieve. El naranja queda para las
acciones. Sale solo, sin clases, de:

- `role="group"` con botones `aria-pressed`, o
- `role="group"` con enlaces y `aria-current` en el elegido (los que cambian la dirección).

Las pestañas de sección (`PestanasDeSeccion`: «Pedidos / Presupuestos /
Consultas») son navegación entre pantallas hermanas y siguen siendo pastillas.

### Estados: `EtiquetaEstado` y `pastilla()` (`components/admin/etiqueta-estado.tsx`)

- `<EtiquetaEstado estado="listo" />` para un estado del mapa `ESTADOS`. El mapa
  es la única fuente: la misma palabra con el mismo color en todas las pantallas.
- `pastilla("espera")` (clases) para lo que no es un estado del mapa: «Recién
  hecho», «Sin CAE», «Vence en 3 días». Seis familias: `espera`, `info`,
  `marca`, `ok`, `problema`, `cerrado`.
- Una franja de aviso (no una pastilla) es la familia sola:
  `estado-espera rounded-xl bg-[var(--estado-fondo)] … text-[var(--estado-tinta)]`.

### Títulos

| Nivel | Cómo |
|---|---|
| Título de la pantalla | `<h1>` dentro de `main` (o `EncabezadoPanel`): la regla global le pone los 26/32 px y la raya naranja. |
| Sección dentro de la pantalla | `.titulo-seccion` (19 px, negrita, en rem). En el Inicio lleva además la veta (`wood-divider`). |
| Título de una tarjeta | `text-base font-semibold`, en la `tarjeta-cabecera` cuando la tarjeta tiene encabezado. |

### Superficies

`.tarjeta` (contenido, se levanta), `.tarjeta-hundida` (auxiliar, se hunde),
`.tarjeta-atencion` (pide una decisión, borde de acento). Las `Card` de shadcn
dentro del panel se ven como `.tarjeta`.

### Vacío, carga y error

- Vacío: `<Vacio titulo="…" accion={{ texto, href }} />` (`components/admin/vacio.tsx`), un renglón hundido con la acción adentro.
- Carga: `<Skeleton className="h-… w-… rounded-lg" />` (`components/ui/skeleton.tsx`), hundido. El `loading.tsx` del panel es la silueta de un listado de tarjetas.
- Error: `error.tsx` de cada zona; los mensajes de la API salen de `mensajeDe` (`lib/api/servidor.ts`).

### Plata, números y fechas: `lib/formato.ts` y `lib/mes.ts`

| Qué | Función |
|---|---|
| Un importe para leer (con centavos solo si los hay) | `formatearMonto` |
| La plata de la caja | `formatearImporte` |
| Un importe contable, siempre con centavos (libros, ARCA, recibos) | `formatearMontoContable` |
| El eje de un gráfico («$ 9,2 M», «$ 450 mil») | `montoAbreviado` |
| Un precio del catálogo (0 = «A consultar») | `formatearPrecio` |
| La cifra grande de una tarjeta, que entra siempre | `<CifraGrande>` (`components/admin/cifra-grande.tsx`) |
| Un porcentaje / un decimal con coma | `formatearPorcentaje` / `formatearDecimal` |
| 28/12/26 · 28/12 · 28 de diciembre de 2026 | `fechaCorta` · `diaCorto` · `fechaLarga` |
| 28/12, 14:05 · 14:05 · «hace 3 días» | `fechaHora` · `hora` · `haceCuanto` |
| «diciembre de 2026» · «diciembre» | `nombreDelMesDe(anio, mes)` · `soloElMes(anio, mes)` (o `nombreDelMes("2026-12")`) |

Todas leen un día guardado como día en UTC y un instante en hora argentina:
la causa de la mitad de los «ayer» que eran «hoy». Las cifras van con la clase
`.tabular`; los números de comprobante, con `.codigo`.

### Colores

Siempre tokens: `accion`, `acento-texto`, `texto-2`, `texto-3`, `hundida`,
`linea`, `saldo-debe` / `saldo-favor`, las familias `estado-*`. Nada de
hexadecimales ni de colores numerados de Tailwind en el panel ni en el portal:
no tienen variante oscura. Las únicas excepciones son las vistas previas que
imitan otra aplicación (la burbuja de WhatsApp, el resultado de Google) y los
logos de marcas, que van siempre sobre blanco.

### Letra

En el panel `text-xs` mide 14 px y `text-sm` 15 px, en rem: crecen con la
«letra más grande» de Mi cuenta. Un `text-[15px]` es el mismo tamaño pero fijo,
y no crece. Va `text-sm`.

## Lo que estaba distinto y cómo quedó

| Pieza | Antes | Después |
|---|---|---|
| Botones | 307 escritos a mano (68 principales, 220 secundarios, 19 de peligro): de 36, 40, 44 y 48 px; esquinas de 6, 8, 9, 10 y 12 px; peso medio, seminegrita o negrita; al pasar el mouse, `brand-orange-dark`, `accion-hover`, una opacidad o nada; deshabilitados al 40, 50 o 60 % | `boton()` con cuatro tonos y cuatro tamaños; el «¿Seguro?» (`Confirmar`) también |
| Botón de peligro | Rojo plano al lado de un naranja inflado | Inflado como el naranja |
| Selectores en Pedidos | Tres formas en la misma pantalla: «En curso / Historial» en rectángulo negro, las sucursales en carril hundido, los filtros del historial en pastillas negras | Carril para los tres; también la caja por persona y la bandeja de WhatsApp |
| Pastillas de estado | 32 a mano, con otro alto (`py-0.5` contra `py-1`) y otro peso: «Sin cobrar» se veía más gorda en el pedido que en el tablero | `pastilla()`; `EtiquetaEstado` la usa |
| «Anulado / Anulada» | En rojo en Caja, Cobros y la cuenta del cliente, en gris en los comprobantes | En gris (`cerrado`), como dice el mapa |
| Formatos de plata | Nueve formateadores propios: los libros de IVA y ARCA (sin cuidar el «-$ 0,00»), anular un recibo, rechazar un cheque, los dos gráficos («$9,2 M» sin espacio), el asistente, el cheque a anular (redondeaba los centavos); dólares con `toFixed` | Todo en `lib/formato` |
| Meses | Cinco pantallas (Cierre, ARCA, Libro IVA compras, Gastos, Retenciones) con `new Date(anio, mes - 1, 1).toLocaleDateString`, que depende de la zona de la máquina | `nombreDelMesDe` / `soloElMes` |
| Días | Pedidos, Caja, Proveedor, Personal, Reparto, Promociones, Banners y Reseñas con su `toLocaleDateString`: unos 28/12/2026 y otros 28/12/26 para la misma clase de dato | `fechaCorta`, `diaCorto`, `fechaLarga` |
| Colores sueltos | Ámbar, amarillo y azul de Tailwind en las barras de tope, el nivel de stock, el «leído» de WhatsApp, el stock público y los avisos del carrito y del pago de prueba (en oscuro, una caja clara con letra oscura); `#2c2621` y `#ec7d38` en el editor de contenido | Familias de estado, `oscuro-marca`, `marca-naranja` |
| Letra fija | 60 `text-[15px]` en el panel, el mostrador y el taller | `text-sm` |
| Títulos de sección | 30 `text-[19px] font-bold tracking-tight` escritos a mano | `.titulo-seccion` |
| Títulos de tarjeta | La mitad en peso medio, la otra mitad en seminegrita | Seminegrita |
| Siluetas de carga | Seis a mano en `bg-hundida` y el componente en `bg-muted` | `<Skeleton>`, hundido |

## La prueba

`tests/consistencia-visual.test.ts` lee el código y falla si vuelve:

- un botón lleno (naranja o rojo) armado a mano en el panel o el portal;
- una pastilla de estado a mano;
- la etiqueta de un estado del mapa pintada con otra familia (así apareció lo de «Anulado»);
- un `currency: "ARS"` fuera de `lib/formato`, un `toFixed(n).replace(".", ",")`,
  o un mes armado con `new Date(…).toLocaleDateString`;
- un color hexadecimal o numerado de Tailwind en las clases del panel o el portal;
- un `text-[15px]` en el panel, el título de sección escrito a mano, o una silueta de carga que no sea `<Skeleton>`.

## Capturas

En `.playwright-mcp/consistencia/` (no se suben): `antes-<pantalla>-<tema>-<ancho>.png`
y `despues-<pantalla>-<tema>-<ancho>.png`, para Inicio, Pedidos, un pedido,
Presupuestos, Clientes (seguimiento), Caja, Cobros, Cheques, Stock,
Facturación, Órdenes de compra, Cortes, Libro IVA ventas, Mostrador y Taller,
en claro y oscuro, a 375 y 1280. Ninguna da scroll lateral, antes ni después.

## Lo que queda

- **Tres estilos de título de tarjeta.** Las fichas (pedido, presupuesto) titulan
  sus tarjetas con un rótulo en mayúsculas espaciadas («QUÉ LLEVA», «ENTREGA»,
  unos 40 lugares); el resto, en oración y seminegrita. Unificarlo cambia cómo
  se leen las fichas: lo decide Nahuel.
- **El mostrador elige en naranja** («Efectivo», «Comprobante», la sucursal,
  «%»), mientras «Contado / Cuenta corriente» ya es carril. Es la pantalla más
  rápida del sistema y el naranja ahí puede ser a propósito; no se tocó.
- **44 botones con clases armadas en una plantilla** (`${elegido ? … : …}`) o
  con forma propia (redondos, con `min-h`) no pasaron a `boton()`: los cuidan
  las reglas de relieve, no la función.
- **El sitio de venta** (portada, catálogo, carrito) tiene su propia escala de la
  banda de diseño (13,5 / 14,5 / 15,5 px, botones de 48 con esquinas de 10) y no
  se tocó. El portal (Mi cuenta) sí entró.
- **Cantidades**: unas 30 pantallas escriben `n.toLocaleString("es-AR", { maximumFractionDigits: 2 })`
  a mano. Da lo mismo en todas, pero merece un `formatearCantidad`.
- **Dos `formatearDecimal`** con distinto comportamiento: el de `lib/formato`
  (decimales fijos) y el de `lib/unidades` (hasta n, o fijos con `{ fijo: true }`).
- Campañas y ventas sueltas muestran fecha y hora con `dateStyle: "short"`
  («28/12/26, 14:05»): no hay en `lib/formato` un formato de día con año y hora.
- El mostrador y el taller muestran un texto mientras cargan, no una silueta.
