/**
 * El recorrido del reparto en Google Maps: las paradas en el orden del
 * viaje, la última como destino y las demás de paso. Lo abren el botón del
 * viaje y el QR de la hoja de ruta impresa (casos del equipo, 27).
 */
export function recorridoEnMaps(direcciones: string[]): string | null {
  const ds = direcciones.map((d) => d.trim()).filter(Boolean);
  if (ds.length === 0) return null;
  const destino = `destination=${encodeURIComponent(ds[ds.length - 1])}`;
  const dePaso = ds.length > 1 ? `&waypoints=${encodeURIComponent(ds.slice(0, -1).join("|"))}` : "";
  return `https://www.google.com/maps/dir/?api=1&travelmode=driving&${destino}${dePaso}`;
}

/** Cómo llegar a una sola dirección, desde donde está el teléfono. */
export function comoLlegar(direccion: string): string {
  return `https://www.google.com/maps/dir/?api=1&travelmode=driving&destination=${encodeURIComponent(direccion.trim())}`;
}
