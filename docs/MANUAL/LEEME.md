# El manual de uso — cómo se escribe cada página

Es el manual que se le entrega a la maderera (Maderera Juan B. Justo). Lo leen la dueña,
quien atiende el mostrador, el depósito y el aserradero: gente que no es técnica y no
va a leer texto chico. **Cada página contesta UNA pregunta directa** («¿Cómo facturo un
pedido?») con pasos numerados y capturas reales.

## Dónde va cada cosa

- Las páginas: `docs/MANUAL/<NN-sección>/<NN-pregunta>.md`. El número ordena; el nombre
  de la carpeta sin número es la sección (sus títulos están en `lib/manual.ts`).
- Las capturas: `public/manual/<pregunta>-<n>.jpg`, a 1280 px, con lo que hay que tocar
  marcado con un recuadro naranja.
- Después de agregar, borrar o cambiar el `para:` de una página:
  `npx tsx scripts/manual-indice.ts` (el índice que usa el Proxy). `tests/manual.test.ts`
  controla el formato, las capturas, los enlaces y las palabras prohibidas.
- Se lee en el panel en `/admin/ayuda` y entero para imprimir en `/manual`.

## El formato de una página

```markdown
---
pregunta: ¿Cómo facturo un pedido?
para: admin, vendedor
---

1. Abrí el pedido y tocá **Facturar**.

   ![](/manual/facturar-pedido-1.jpg)

2. Revisá el cliente y tocá **Emitir factura**.

   ![](/manual/facturar-pedido-2.jpg)

3. Listo: la factura queda en el pedido y se puede imprimir.

> Ojo: una factura emitida no se borra. Si salió mal, se hace una nota de crédito.

Ver también: [¿Cómo hago una nota de crédito?](nota-de-credito)
```

- `para:` los puestos que la usan (admin, vendedor, deposito, aserradero, contador). Ponelo
  según quién de verdad ve esa pantalla en el menú (si un rol no la puede abrir, no va).
- **De 2 a 7 pasos.** Cada paso es UNA acción, en una oración corta (idealmente menos de 12
  palabras), con voseo («Tocá», «Elegí», «Escribí», «Contá»).
- **El nombre de cada botón o campo, en negrita y exactamente como dice la pantalla.**
- Captura debajo del paso cuando ayuda a encontrar algo (casi siempre). Marcá con `marcar`
  lo que hay que tocar en ESE paso. Si el recorte ayuda a leer (un formulario, un cuadro),
  usá `zona`; si no, la pantalla entera a 1280. Una captura por paso como máximo.
- Como mucho **una** línea `> Ojo:` con lo que de verdad puede salir mal. Sin explicaciones
  de por qué el sistema hace algo.
- Como mucho una línea `Ver también:` con 1 a 3 enlaces a otras preguntas (el enlace es el
  slug sin número).
- Nada más: sin títulos `##`, sin tablas, sin párrafos de introducción.

## Cómo se escribe

- Como se lo explicarías a alguien parado al lado del mostrador. Directo al grano.
- **Sin palabras técnicas**: nada de «sistema», «módulo», «registro», «estado», «sincronizar»,
  «API», «circuito», «conciliar», «CAE» (decí «la autorización de ARCA»), «stock físico/
  disponible» (decí «lo que hay» y «lo que se puede vender»). Si la pantalla usa una palabra
  rara, nombrá el botón tal cual en negrita pero explicá con palabras comunes.
- Sin ambigüedades: siempre dónde se toca y qué aparece después.
- Nunca menciones el «circuito B», el «negro», ni nada parecido: el manual lo puede leer
  cualquiera.
- Español rioplatense, con tildes.

## Cuándo se actualiza

Cada vez que cambia una pantalla que aparece en el manual: se rehace la tarea en la
pantalla real, se cambian los pasos y se vuelven a sacar las capturas. Un manual con
botones que ya no existen es peor que ninguno.
