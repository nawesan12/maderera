import {
  Banknote,
  BookOpen,
  CalendarCheck,
  ClipboardList,
  Factory,
  FileText,
  HandCoins,
  LifeBuoy,
  MessageCircle,
  Package,
  Scissors,
  Settings,
  Store,
  Tags,
  Users,
  type LucideIcon,
} from "lucide-react";

/** El ícono de cada sección del manual (las del menú, donde hay). */
export const ICONO_DE_SECCION: Record<string, LucideIcon> = {
  empezar: BookOpen,
  mostrador: Store,
  "presupuestos-y-pedidos": ClipboardList,
  cortes: Scissors,
  facturar: FileText,
  cobrar: HandCoins,
  caja: Banknote,
  clientes: Users,
  stock: Package,
  compras: Factory,
  "precios-y-productos": Tags,
  whatsapp: MessageCircle,
  "fin-de-mes": CalendarCheck,
  administrar: Settings,
  "si-algo-sale-mal": LifeBuoy,
};

/**
 * El texto de un paso, con sus **negritas** (el nombre de cada botón). Se arma
 * con elementos y no con HTML: el texto viene de un archivo, pero así no hay
 * nada que escapar.
 */
export function TextoDelPaso({ texto }: { texto: string }) {
  const partes = texto.split(/\*\*([^*]+)\*\*/g);
  return (
    <>
      {partes.map((parte, i) =>
        i % 2 === 1 ? (
          <strong key={i} className="font-semibold text-foreground">
            {parte}
          </strong>
        ) : (
          parte
        ),
      )}
    </>
  );
}
