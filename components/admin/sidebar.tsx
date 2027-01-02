"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { inicioDelRol, puedeEntrar, type RolStaff } from "@/lib/roles";
import {
  ArrowUpRight,
  CircleQuestionMark,
  Menu,
  X,
} from "lucide-react";

import { grupoActivo, menuPara } from "./secciones";
import { Marca } from "@/components/marca";

/**
 * Navegación del panel.
 *
 * Casi sin contadores: los que había antes estaban escritos a mano y no se
 * correspondían con nada, y un número que no es cierto es peor que ningún
 * número porque se deja de mirar. Lo que hay que atender aparece dentro de cada
 * pantalla, donde además se puede resolver.
 *
 * La excepción es WhatsApp, y por un motivo concreto: un mensaje sin contestar
 * no se ve desde ninguna otra pantalla y el cliente está del otro lado
 * esperando. Ese contador sale de la base, no de una constante.
 *
 * Los destinos están en `secciones.ts`, del lado del servidor, porque el
 * resumen los usa también.
 */

export function AdminSidebar({
  whatsappSinLeer = 0,
  rol,
  ocultas = [],
}: {
  whatsappSinLeer?: number;
  /** Pantallas que no van en el menú hoy (la bandeja, con el número en la app). */
  ocultas?: string[];
  /** Qué secciones se muestran. Sin rol, se muestran todas. */
  rol?: RolStaff | null;
}) {
  const pathname = usePathname();
  const [abierto, setAbierto] = useState(false);

  /**
   * El menú se acota por rol.
   *
   * No reemplaza al control de acceso —cada acción sigue validando la sesión en
   * el servidor—, pero es lo que hace que quien opera la seccionadora no tenga
   * a la vista Cobros, Precios ni Migración. Un menú con veinte secciones de
   * las que solo tres son suyas no es un problema de permisos: es que no
   * encuentra la que necesita.
   */
  const grupos = menuPara(rol, ocultas);
  const activo = grupoActivo(grupos, pathname);

  const contenido = (
    <>
      <Link
        href={inicioDelRol(rol ?? null)}
        // El lector leía solo «Panel», la palabra chica debajo del logo.
        aria-label="Inicio del panel"
        className="flex items-center gap-2.5 px-[18px] pb-4 pt-[18px]"
        onClick={() => setAbierto(false)}
      >
        <Marca tamano="panel" tono="oscuro" etiqueta="Panel" />
      </Link>

      {/* Once entradas sueltas, sin títulos de grupo (30/11): adentro de
          cada una se pasa de pantalla con las pestañas. Letra de 17 px y
          renglones de 48: la usa gente grande. Abajo se sigue desvaneciendo
          por si una pantalla baja no llega a mostrar la última. */}
      <nav className="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto px-2.5 pb-10 pt-1 [mask-image:linear-gradient(to_bottom,#000_calc(100%-2.5rem),transparent)]">
        {grupos.map((g) => {
          const esActivo = g === activo;
          return (
            <Link
              key={g.label}
              href={g.href}
              onClick={() => setAbierto(false)}
              aria-current={esActivo ? "page" : undefined}
              // El mostrador no se usa en el teléfono (app/mostrador/vista.tsx):
              // en el menú del teléfono era una entrada que solo decía «usalo
              // en la computadora» (objeciones de la dueña, 21/12).
              className={`flex min-h-12 items-center gap-3 rounded-lg px-3 py-2 text-[17px] leading-tight transition-colors ${
                g.href === "/mostrador" ? "max-sm:hidden" : ""
              } ${
                esActivo
                  ? "nav-activa bg-sidebar-accent font-semibold text-sidebar-accent-foreground"
                  : "text-sidebar-foreground/80 hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
              }`}
            >
              <g.icon className={`h-[22px] w-[22px] shrink-0 ${esActivo ? "text-brand-orange" : ""}`} />
              {g.label}
              {g.contador === "whatsapp" && whatsappSinLeer > 0 && (
                <span
                  className="tabular ml-auto flex h-[24px] min-w-[24px] items-center justify-center rounded-full bg-verde-whatsapp px-1.5 text-[14px] font-semibold text-white"
                  aria-label={`${whatsappSinLeer} conversaciones sin leer`}
                >
                  {whatsappSinLeer}
                </span>
              )}
            </Link>
          );
        })}
      </nav>

      {/* La ayuda va al pie y separada del resto: no es una sección del
          negocio, es a dónde se va cuando algo no se entiende: el manual. */}
      {(!rol || puedeEntrar("/admin/ayuda", rol)) && (
        <Link
          href="/admin/ayuda"
          onClick={() => setAbierto(false)}
          aria-current={pathname.startsWith("/admin/ayuda") ? "page" : undefined}
          className={`mx-2.5 mb-1 flex min-h-12 items-center gap-3 rounded-lg px-3 py-2 text-[17px] transition-colors ${
            pathname.startsWith("/admin/ayuda")
              ? "nav-activa bg-sidebar-accent font-medium text-sidebar-accent-foreground"
              : "text-sidebar-foreground/70 hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
          }`}
        >
          <CircleQuestionMark
            className={`h-[22px] w-[22px] ${pathname.startsWith("/admin/ayuda") ? "text-brand-orange" : ""}`}
          />
          Manual
        </Link>
      )}

      <Link
        href="/"
        target="_blank"
        className="mx-2.5 mb-3 flex min-h-11 items-center justify-between rounded-lg px-3 text-sm text-sidebar-foreground/80 transition-colors hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
      >
        Ver el sitio público
        <ArrowUpRight className="h-[18px] w-[18px]" aria-hidden="true" />
      </Link>
    </>
  );

  return (
    <>
      {/* Escritorio */}
      <aside aria-label="Menú del panel" className="textura sticky top-0 hidden h-screen w-[260px] shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground lg:flex">
        {contenido}
      </aside>

      {/* Móvil */}
      <button
        onClick={() => setAbierto(true)}
        className="fixed left-2.5 top-2 z-40 inline-flex h-11 w-11 items-center justify-center rounded-lg text-foreground transition-colors hover:bg-muted lg:hidden"
        aria-label="Abrir menú"
      >
        <Menu className="h-6 w-6" />
      </button>

      {abierto && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <button
            className="absolute inset-0 bg-foreground/20"
            onClick={() => setAbierto(false)}
            aria-label="Cerrar menú"
          />
          <aside className="textura relative flex h-full w-[260px] flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground">
            <button
              onClick={() => setAbierto(false)}
              className="absolute right-2 top-2.5 inline-flex h-11 w-11 items-center justify-center rounded-lg text-sidebar-foreground/80 hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
              aria-label="Cerrar menú"
            >
              <X className="h-5 w-5" />
            </button>
            {contenido}
          </aside>
        </div>
      )}
    </>
  );
}
