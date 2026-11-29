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

import { seccionesPara } from "./secciones";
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
}: {
  whatsappSinLeer?: number;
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
  const visibles = seccionesPara(rol);
  const elActivo =
    pathname === "/admin"
      ? "/admin"
      : visibles
          .flatMap((sec) => sec.items.map((it) => it.href))
          .filter((href) => href !== "/admin" && (pathname === href || pathname.startsWith(href + "/")))
          .sort((a, b) => b.length - a.length)[0];

  const contenido = (
    <>
      <Link
        href={inicioDelRol(rol ?? null)}
        className="flex items-center gap-2.5 px-[18px] pb-4 pt-[18px]"
        onClick={() => setAbierto(false)}
      >
        <Marca tamano="panel" tono="oscuro" etiqueta="Panel" />
      </Link>

      {/* Abajo se desvanece: a 1280×900 «Proveedores» quedaba cortado contra
          «Ayuda» y Comprar parecía vacía (mes simulado, H075). El relleno de
          abajo deja que el último renglón suba por encima del desvanecido. */}
      <nav className="flex min-h-0 flex-1 flex-col gap-[18px] overflow-y-auto px-2.5 pb-10 pt-1 [mask-image:linear-gradient(to_bottom,#000_calc(100%-2.5rem),transparent)]">
        {visibles.map((seccion) => (
          <div key={seccion.titulo}>
            {/* Activo, solo el de dirección más larga: en Seguimiento
                (/admin/clientes/seguimiento) se marcaba también Clientes. */}
            <p className="px-2 pb-1.5 text-xs font-semibold uppercase tracking-[0.09em] text-sidebar-foreground/50">
              {seccion.titulo}
            </p>
            <div className="flex flex-col gap-0.5">
              {seccion.items.map((item) => {
                const activo = item.href === elActivo;

                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    onClick={() => setAbierto(false)}
                    aria-current={activo ? "page" : undefined}
                    className={`flex items-center gap-2.5 rounded-lg px-2.5 py-2.5 text-[15px] transition-colors ${
                      activo
                        ? "nav-activa bg-sidebar-accent font-medium text-sidebar-accent-foreground"
                        : "text-sidebar-foreground/70 hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
                    }`}
                  >
                    <item.icon
                      className={`h-5 w-5 ${activo ? "text-brand-orange" : ""}`}
                    />
                    {item.label}
                    {"contador" in item &&
                      item.contador === "whatsapp" &&
                      whatsappSinLeer > 0 && (
                        <span
                          className="tabular ml-auto flex h-[22px] min-w-[22px] items-center justify-center rounded-full bg-verde-whatsapp px-1.5 text-[13px] font-semibold text-white"
                          aria-label={`${whatsappSinLeer} conversaciones sin leer`}
                        >
                          {whatsappSinLeer}
                        </span>
                      )}
                  </Link>
                );
              })}
            </div>
          </div>
        ))}
      </nav>

      {/* La ayuda va al pie y separada del resto: no es una sección del
          negocio, es a dónde se va cuando algo no se entiende: el manual. */}
      {(!rol || puedeEntrar("/admin/ayuda", rol)) && (
        <Link
          href="/admin/ayuda"
          onClick={() => setAbierto(false)}
          aria-current={pathname.startsWith("/admin/ayuda") ? "page" : undefined}
          className={`mx-2.5 mb-1 flex items-center gap-2.5 rounded-lg px-2.5 py-2.5 text-[15px] transition-colors ${
            pathname.startsWith("/admin/ayuda")
              ? "nav-activa bg-sidebar-accent font-medium text-sidebar-accent-foreground"
              : "text-sidebar-foreground/70 hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
          }`}
        >
          <CircleQuestionMark
            className={`h-5 w-5 ${pathname.startsWith("/admin/ayuda") ? "text-brand-orange" : ""}`}
          />
          Manual
        </Link>
      )}

      <Link
        href="/"
        target="_blank"
        className="mx-2.5 mb-3 flex items-center justify-between rounded-lg px-2.5 py-2.5 text-sm text-sidebar-foreground/70 transition-colors hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
      >
        Ver el sitio público
        <ArrowUpRight className="h-4 w-4" />
      </Link>
    </>
  );

  return (
    <>
      {/* Escritorio */}
      <aside className="textura sticky top-0 hidden h-screen w-[244px] shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground lg:flex">
        {contenido}
      </aside>

      {/* Móvil */}
      <button
        onClick={() => setAbierto(true)}
        className="fixed left-4 top-3.5 z-40 rounded-lg p-2 text-muted-foreground transition-colors hover:bg-muted lg:hidden"
        aria-label="Abrir menú"
      >
        <Menu className="h-5 w-5" />
      </button>

      {abierto && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <button
            className="absolute inset-0 bg-foreground/20"
            onClick={() => setAbierto(false)}
            aria-label="Cerrar menú"
          />
          <aside className="textura relative flex h-full w-[244px] flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground">
            <button
              onClick={() => setAbierto(false)}
              className="absolute right-3 top-4 rounded-lg p-1.5 text-sidebar-foreground/70 hover:bg-sidebar-accent/60 hover:text-sidebar-foreground"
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
