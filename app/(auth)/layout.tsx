/**
 * Ingresar y registrarse miran la sesión antes de dibujar nada: con la sesión
 * abierta, mandan a donde corresponda. Con Cache Components, `next dev`
 * valida que cada navegación sea instantánea y las marcaba («encountered
 * uncached data during prerendering», con el aviso rojo encima). Es la misma
 * salida que `app/(public)/mi-cuenta/layout.tsx`: este segmento puede
 * esperar a la sesión, y mientras tanto se ve su `loading.tsx`. No cambia
 * producción: la validación corre solo en desarrollo.
 */
export const instant = false;

export default function AccesoLayout({ children }: { children: React.ReactNode }) {
  return children;
}
