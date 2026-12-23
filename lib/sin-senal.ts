/**
 * Cuando el pedido no llega al servidor (objeciones de los empleados, E-08,
 * E-14, E-15 y E-19).
 *
 * En el galpón el wifi no llega a todos lados y en la ruta la señal va y
 * viene. Una acción del servidor que no sale tira una excepción en el
 * navegador, y sin atajarla la pantalla entera pasaba a «Algo salió mal»:
 * quien tocó «Terminado», «Marcar entregado» o «Anotar» no sabía si había
 * quedado, y la firma que el cliente acababa de hacer se perdía.
 *
 * Con esto, la falla de red vuelve como un error más, con las palabras de
 * siempre, y lo que estaba en pantalla queda como estaba para volver a tocar.
 * Lo demás (una redirección de Next, un error de verdad) sigue su camino.
 */
export const SIN_SENAL = "No hay señal y no se guardó. Volvé a tocar cuando vuelva.";

/**
 * Para lo que lleva clave (un pago, un traslado): la señal pudo cortarse
 * después de que se guardó, así que no se puede decir «no se guardó». Volver
 * a tocar es seguro: la misma clave no lo hace dos veces (casos sin señal y
 * a la vez, 7 y 8).
 */
export const SIN_SENAL_CON_CLAVE =
  "No hay señal y no sabemos si llegó. Volvé a tocar cuando vuelva: no se hace dos veces.";

/** ¿Es una falla de red y no un error del servidor? */
export function esFallaDeRed(e: unknown): boolean {
  if (typeof navigator !== "undefined" && navigator.onLine === false) return true;
  // fetch tira TypeError cuando no hay red: «Failed to fetch» en Chrome,
  // «Load failed» en Safari, «NetworkError…» en Firefox.
  return e instanceof TypeError && /fetch|load failed|network/i.test(e.message);
}

/**
 * Corre la acción y, si no hubo señal, devuelve `{ error: SIN_SENAL }`. Las
 * acciones de estas pantallas ya contestan `{ ok?, error? }`, así que quien
 * llama trata la falta de señal como cualquier otro error.
 */
export async function conSenal<T extends { error?: string }>(
  fn: () => Promise<T>,
  mensaje: string = SIN_SENAL,
): Promise<T> {
  try {
    return await fn();
  } catch (e) {
    if (esFallaDeRed(e)) return { error: mensaje } as T;
    throw e;
  }
}

/**
 * La acción de un formulario largo (`useActionState`), sin que la falta de
 * señal tire la pantalla entera a «Algo salió mal» (casos sin señal y a la
 * vez, 6): el estado anterior vuelve con el aviso y lo tipeado queda en los
 * campos, como con cualquier otro error.
 */
export function accionConSenal<S extends { error?: string }, A extends unknown[]>(
  accion: (anterior: S, ...args: A) => Promise<S>,
  mensaje: string = SIN_SENAL,
): (anterior: S, ...args: A) => Promise<S> {
  return async (anterior, ...args) => {
    try {
      return await accion(anterior, ...args);
    } catch (e) {
      if (esFallaDeRed(e)) return { ...anterior, error: mensaje };
      throw e;
    }
  };
}

/**
 * La clave de idempotencia de un formulario que crea algo (una factura, un
 * presupuesto, un corte, un producto): la misma mientras se reintenta lo
 * mismo, así el envío que se repite porque se cortó la señal devuelve lo que
 * ya se hizo en vez de hacerlo otra vez.
 *
 * Se renueva cuando el servidor ya contestó y los datos cambiaron: Go
 * rechaza la misma clave con otros datos («ya salió con otros datos»), y
 * quien lo revisó y corrigió tiene que poder mandar lo nuevo. Sin señal no
 * se renueva: no se sabe si llegó, y la misma clave es la que lo frena.
 *
 * Se arma una vez por formulario (`useState(() => conClave(accion))`) y pone
 * el campo `clave` en lo que manda.
 */
export function conClave<S extends { error?: string }>(
  accion: (anterior: S, datos: FormData) => Promise<S>,
  nueva: () => string = () => crypto.randomUUID(),
): (anterior: S, datos: FormData) => Promise<S> {
  let clave = "";
  let enviado: { huella: string; respondio: boolean } | null = null;
  return async (anterior, datos) => {
    datos.delete("clave");
    const huella = huellaDeFormulario(datos);
    if (!clave || (enviado?.respondio && enviado.huella !== huella)) clave = nueva();
    datos.set("clave", clave);
    enviado = { huella, respondio: false };
    const r = await accion(anterior, datos);
    enviado = { huella, respondio: r.error !== SIN_SENAL_CON_CLAVE && r.error !== SIN_SENAL };
    return r;
  };
}

/** Lo que se manda, en un texto: dos envíos con los mismos campos dan lo mismo. */
export function huellaDeFormulario(datos: FormData): string {
  const partes: string[] = [];
  datos.forEach((v, k) => {
    partes.push(k, typeof v === "string" ? v : `${v.name}:${v.size}`);
  });
  return JSON.stringify(partes);
}
