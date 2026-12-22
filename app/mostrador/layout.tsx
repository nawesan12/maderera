import type { Metadata, Viewport } from "next";
import { RegistroDelAyudante } from "@/components/mostrador/registro-sw";

/**
 * El punto de venta se instala como aplicación.
 *
 * El manifiesto se declara **acá y no en el layout raíz**: si estuviera arriba,
 * el sitio público le ofrecería a cualquier cliente instalarse el mostrador.
 */
export const metadata: Metadata = {
  manifest: "/mostrador/app.webmanifest",
  appleWebApp: {
    capable: true,
    title: "Mostrador",
    statusBarStyle: "default",
  },
  icons: {
    apple: "/mostrador/apple-touch-180.png",
  },
  robots: { index: false, follow: false },
};

export const viewport: Viewport = {
  themeColor: "#b4530f",
  // El zoom queda permitido (WCAG 1.4.4): bloquearlo dejaba a quien no ve de
  // cerca sin forma de agrandar un precio. Lo que molestaba en la pantalla
  // táctil era el doble toque que agranda sin querer mientras se carga una
  // venta, y eso lo frena `touch-action: manipulation` en `.panel` (globals),
  // que deja el pellizco a propósito y saca solo el doble toque.
};

export default function MostradorLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <>
      {children}
      <RegistroDelAyudante />
    </>
  );
}
