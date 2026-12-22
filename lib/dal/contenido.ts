import "server-only";

import { cache } from "react";
import { cachearPublico, ETIQUETAS } from "@/lib/cache-publico";
import { api, apiPublica, datos } from "@/lib/api/servidor";
import { leerTienda, type Tienda } from "@/lib/tienda";
import { fichaTecnicaPublicada } from "@/lib/reglas";

/**
 * Los textos editables del sitio.
 *
 * Este archivo tenía además el blog y los testimonios. **Los dos salieron el
 * 7/9/2026 por pedido de la clienta**: las seis notas las había escrito el
 * prototipo y los cuatro testimonios eran personas inventadas, ya ocultas. Lo
 * que dice la gente sobre los productos ahora sale de las reseñas de compra
 * verificada (`lib/dal/resenas.ts`), que es la misma información sin el
 * problema de tener que conseguir a alguien que la firme.
 *
 * Lo que queda son los ajustes, y quedan porque los lee todo el sitio: el
 * número de WhatsApp del pie, las leyendas de la barra superior y lo que
 * imprime el ticket del mostrador.
 */

/**
 * Ajustes del sitio, todos juntos.
 *
 * Se traen de una y memoizados por request: son media docena de filas y varias
 * pantallas consultan dos o tres, así que una consulta por ajuste sería
 * gratuito de escribir y caro de correr.
 */
/*
 * Doble memoización a propósito: `cache()` de React evita repetirla dentro de
 * una misma request, y `cachearPublico` la comparte entre visitas. Es la
 * consulta que corre en absolutamente toda página del sitio.
 */
export const ajustesDelSitio = cache(
  cachearPublico(
    async (): Promise<Record<string, string>> => datos(await apiPublica.GET("/api/v1/contenido/ajustes")),
    ["ajustes-del-sitio"],
    ETIQUETAS.ajustes,
  ),
);

/**
 * Si el formulario de contacto manda de verdad (hay correo conectado). Sin
 * eso, Contacto ofrece WhatsApp como lo principal en vez de dejar escribir
 * todo para avisar al final que no iba a llegar (mes simulado, H211). Cambia
 * solo con el entorno de la API, así que se comparte como los ajustes.
 */
export const correoDelContacto = cache(
  cachearPublico(
    async (): Promise<boolean> => datos(await apiPublica.GET("/api/v1/contenido/contacto")).correo,
    ["correo-del-contacto"],
    ETIQUETAS.ajustes,
  ),
);

/**
 * Todos los ajustes, para las pantallas del personal: las reglas del negocio,
 * el circuito, los topes. La consulta pública (`ajustesDelSitio`) devuelve
 * solo lo que el sitio usa (backend/internal/contenido/ajustes_publicos.go).
 * Con la sesión de quien mira y sin caché compartida: memoizado por request.
 */
export const ajustesDelPanel = cache(
  async (): Promise<Record<string, string>> => datos(await (await api()).GET("/api/v1/panel/ajustes")),
);

/** Un ajuste del panel (con sesión), con su valor por defecto. */
export async function ajusteDelPanel(clave: string, porDefecto = ""): Promise<string> {
  const ajustes = await ajustesDelPanel();
  return ajustes[clave] || porDefecto;
}

/** Un ajuste del sitio: solo los públicos (ver `ajustesDelPanel`). */
export async function ajuste(clave: string, porDefecto = ""): Promise<string> {
  const ajustes = await ajustesDelSitio();
  return ajustes[clave] || porDefecto;
}

/**
 * Si el sitio muestra la ficha técnica y la documentación: la regla
 * «ficha_tecnica» de /admin/reglas (ver `lib/reglas.ts`).
 */
export async function fichaTecnica(): Promise<boolean> {
  return fichaTecnicaPublicada(await ajustesDelSitio());
}

/** Los interruptores de la tienda (ver `lib/tienda.ts`). */
export async function tienda(): Promise<Tienda> {
  return leerTienda(await ajustesDelSitio());
}

export interface PromoVigente {
  id: string;
  medio: string;
  titulo: string;
  detalle: string;
  dias: string;
  /** Ya formateada para mostrar. Vacía es "hasta nuevo aviso". */
  vigenciaHasta: string;
  /**
   * Quién pone la plata: el banco o la maderera.
   *
   * Lo necesita el mostrador para no descontar lo que paga otro. Ver
   * `quienPagaPromo` en el esquema.
   */
  quienPaga: "banco" | "nosotros";
  /** El logo del banco o de la billetera. Vacío muestra solo el nombre. */
  imagenUrl: string | null;
  /** Lo que descuenta la que pone la maderera; el mostrador la aplica de un toque. */
  porcentaje: number | null;
}

/**
 * Las promociones bancarias que están vigentes.
 *
 * **La vigencia se resuelve en la consulta**, igual que en los banners: una
 * promo vencida que se filtra en pantalla igual viajó al navegador y con caché
 * de por medio puede sobrevivir a su fecha. Acá no sale de la base, así que el
 * "15 % de reintegro" desaparece de la portada solo el día que vence.
 */
export const promosVigentes = cachearPublico(
  async (): Promise<PromoVigente[]> => datos(await apiPublica.GET("/api/v1/contenido/promos")),
  ["promos-bancarias"],
  ETIQUETAS.contenido,
);

/** Un cierre del local (vacaciones, feriado), como lo manda Go. */
export interface CierreDelLocal {
  id: string;
  /** «2026-12-24»: días de acá, los dos cerrados. */
  desde: string;
  hasta: string;
  /** El día que se vuelve a abrir. */
  vuelta: string;
  sucursal: string | null;
  sucursalNombre: string | null;
  motivo: string;
  fase: "antes" | "durante" | "pasado";
  /** Horario reducido («13:00»); nulo es cerrado el día entero. */
  cierraA: string | null;
}

/**
 * Los cierres que el sitio anuncia hoy: los que corren y los de la semana
 * que viene. La fase la decide Go con la fecha de acá; la tarea
 * «vencer-portada» invalida `contenido` cada hora, así que el aviso aparece y
 * se va solo.
 */
export const cierresParaAvisar = cachearPublico(
  async (): Promise<CierreDelLocal[]> => datos(await apiPublica.GET("/api/v1/contenido/cierres")),
  ["cierres-del-local"],
  ETIQUETAS.contenido,
);

/**
 * La página «Nosotros» (17/12/2026: se edita desde el panel): el encabezado,
 * el relato publicado y las marcas prendidas. Se comparte entre visitas como
 * el resto del contenido y se invalida al guardar.
 */
export const paginaNosotros = cachearPublico(
  async () => datos(await apiPublica.GET("/api/v1/contenido/nosotros")),
  ["pagina-nosotros"],
  ETIQUETAS.contenido,
);
