/**
 * Dos pedidos a la misma dirección (casos del portal y el reparto, 20): un
 * carpintero con dos pedidos para la misma obra, o dos vecinos del mismo
 * edificio. En la gira eran dos paradas sueltas, con «Cómo llegar» dos
 * veces, y el chofer descargaba una, se iba y volvía por la otra.
 *
 * Para cada parada, el número (desde 1) de la primera parada anterior con la
 * misma dirección, o null. Se comparan sin mayúsculas, tildes, puntos ni
 * espacios de más: «Alem 1234, Mar del Plata» y «alem 1234 mar del plata» son
 * la misma puerta.
 */
export function mismaDireccionQue(direcciones: (string | null | undefined)[]): (number | null)[] {
  const vistas = new Map<string, number>();
  return direcciones.map((d, i) => {
    const clave = claveDeDireccion(d);
    if (!clave) return null;
    const antes = vistas.get(clave);
    if (antes !== undefined) return antes;
    vistas.set(clave, i + 1);
    return null;
  });
}

function claveDeDireccion(d: string | null | undefined): string {
  return (d ?? "")
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[.,;#°º]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}
