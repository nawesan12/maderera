import type { Metadata } from "next";
import Link from "next/link";
import {
  Banknote,
  Bot,
  ChevronRight,
  Building2,
  CreditCard,
  DatabaseZap,
  Download,
  History,
  IdCard,
  Landmark,
  Mail,
  MailSearch,
  MapPin,
  Megaphone,
  MessageCircle,
  Newspaper,
  PlugZap,
  Scissors,
  ServerCog,
  SlidersHorizontal,
  Type,
  UserCog,
  Users,
  Wallet,
  Share2,
  Sparkles,
  type LucideIcon,
} from "lucide-react";
import { EncabezadoPanel } from "@/components/admin/encabezado";
import { requireStaffRole } from "@/lib/dal/session";
import { puedeEntrar } from "@/lib/roles";
import { puestaEnMarcha, type PuestaEnMarcha } from "@/lib/dal/admin/migracion";
import { ParaArrancar } from "./para-arrancar";

/* Espera la sesión y los datos de quien pide: ver `instant` en app/admin/layout.tsx. */
export const instant = false;

export const metadata: Metadata = { title: "Configuración" };

/**
 * Lo que se arregla una vez y se toca poco, en tarjetas (menú corto,
 * 30/11/2026). Estas pantallas ocupaban doce renglones del menú lateral y
 * empujaban Proveedores fuera de la vista; acá están agrupadas por tema y con
 * una línea que dice para qué sirve cada una.
 *
 * Cada tarjeta pregunta lo mismo que la página a la que lleva: si mañana una
 * se abre al vendedor, aparece sola.
 */
const GRUPOS: { titulo: string; items: { href: string; icon: LucideIcon; label: string; texto: string }[] }[] = [
  {
    titulo: "La tienda y el sitio",
    items: [
      { href: "/admin/contenido", icon: Newspaper, label: "Tienda y contenido", texto: "Portada, carrusel, promociones y reseñas" },
      // Estaban en el menú del grupo pero sin tarjeta: Configuración no lleva
      // pestañas, así que solo se llegaba buscándolas (panel sin objeciones,
      // 17/12/2026).
      { href: "/admin/contenido/textos", icon: Type, label: "Textos y fotos del sitio", texto: "Todo lo que dice y muestra el sitio" },
      { href: "/admin/contenido/compartir", icon: Share2, label: "Cómo se ve al compartir", texto: "En Google y en WhatsApp" },
      { href: "/admin/contenido/nosotros", icon: Users, label: "Nosotros y marcas", texto: "La historia y las marcas que trabajan" },
      { href: "/admin/envios", icon: MapPin, label: "Zonas de envío", texto: "A dónde y cuánto cuesta" },
      { href: "/admin/avisos", icon: Mail, label: "Avisos por correo", texto: "Pedido recibido, listo y pagado" },
      { href: "/admin/campanas", icon: Megaphone, label: "Campañas", texto: "Correos a muchos clientes" },
    ],
  },
  {
    titulo: "El negocio",
    items: [
      { href: "/admin/reglas", icon: SlidersHorizontal, label: "Reglas del negocio", texto: "Descuentos, plazos y topes" },
      { href: "/admin/precios/formas-de-pago", icon: CreditCard, label: "Formas de pago", texto: "Recargos y promociones" },
      { href: "/admin/cortes/tarifas", icon: Scissors, label: "Tarifas de corte", texto: "Cuánto se cobra cada pasada" },
      { href: "/admin/sucursales", icon: Building2, label: "Sucursales", texto: "Horarios y puntos de venta" },
      // Lo que se configura una vez y vivía solo dentro de otras pantallas.
      { href: "/admin/arca/configuracion", icon: Landmark, label: "ARCA", texto: "Datos fiscales y puntos de venta" },
      { href: "/admin/pagos", icon: Wallet, label: "Mercado Pago y banco", texto: "La cuenta que cobra y los datos para transferir" },
      { href: "/admin/caja#cajas", icon: Banknote, label: "Cajas del mostrador", texto: "Las computadoras que cobran" },
      { href: "/admin/whatsapp/configuracion", icon: MessageCircle, label: "WhatsApp", texto: "Mensajes automáticos y el bot" },
      { href: "/admin/agente-meta", icon: Sparkles, label: "Agente de Meta", texto: "El catálogo y el documento para la IA del WhatsApp" },
    ],
  },
  {
    titulo: "Personas",
    items: [
      { href: "/admin/personal", icon: IdCard, label: "Personal", texto: "Usuarios, puestos, contraseñas y PIN" },
      { href: "/admin/clientes/vendedores", icon: UserCog, label: "Vendedores", texto: "Los nombres para las comisiones" },
    ],
  },
  {
    titulo: "Datos y sistema",
    items: [
      { href: "/admin/bitacora", icon: History, label: "Bitácora", texto: "Quién hizo qué y cuándo" },
      { href: "/admin/migracion", icon: DatabaseZap, label: "Importar planillas", texto: "Del sistema viejo" },
      { href: "/admin/sistema", icon: ServerCog, label: "Sistema", texto: "Las tareas automáticas y lo que falló" },
      { href: "/admin/conexiones", icon: PlugZap, label: "Conexiones", texto: "Mercado Pago, WhatsApp, correo y ARCA" },
      { href: "/admin/claude", icon: Bot, label: "Claude", texto: "Conectarlo y ver quién lo usa" },
      { href: "/admin/correos", icon: MailSearch, label: "Correos enviados", texto: "Si salió, si rebotó y reenviarlo" },
      { href: "/admin/exportar", icon: Download, label: "Llevarse los datos", texto: "Todo en Excel o CSV" },
    ],
  },
];

export default async function ConfiguracionPage() {
  const { staffRole } = await requireStaffRole("admin");
  const grupos = GRUPOS.map((g) => ({
    ...g,
    items: g.items.filter((i) => puedeEntrar(i.href, staffRole)),
  })).filter((g) => g.items.length > 0);
  // La guía no puede tumbar la pantalla: sin ella quedan las tarjetas.
  const puesta: PuestaEnMarcha | null = await puestaEnMarcha().catch(() => null);

  return (
    <div className="space-y-9">
      <EncabezadoPanel titulo="Configuración" />
      {puesta && <ParaArrancar puesta={puesta} />}
      {grupos.map((g) => (
        <section key={g.titulo} aria-labelledby={`g-${g.titulo}`}>
          <h2 id={`g-${g.titulo}`} className="mb-3.5 flex items-center gap-2.5 titulo-seccion">
            <span className="wood-divider w-8 shrink-0" aria-hidden="true" />
            {g.titulo}
          </h2>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            {g.items.map((i) => (
              <Link
                key={i.href}
                href={i.href}
                className="tarjeta group flex min-h-[88px] items-center gap-4 p-5 transition-colors hover:bg-hundida/60"
              >
                <i.icon className="h-7 w-7 shrink-0 text-acento-texto" aria-hidden="true" />
                <span className="flex min-w-0 flex-col gap-1">
                  <span className="text-lg font-semibold leading-tight group-hover:underline">{i.label}</span>
                  <span className="text-base text-texto-2">{i.texto}</span>
                </span>
                {/* La flecha dice «esto lleva a otra pantalla»: sin ella la
                    tarjeta se leía como un cartel. */}
                <ChevronRight
                  className="ml-auto h-6 w-6 shrink-0 text-texto-3 transition-transform group-hover:translate-x-0.5 group-hover:text-acento-texto"
                  aria-hidden="true"
                />
              </Link>
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}
